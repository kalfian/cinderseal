package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kalfian/cinderseal/client"
	"github.com/kalfian/cinderseal/internal/mcpserver/servertest"
)

// agent calls the tools of a local server like an AI agent does.
type agent struct {
	t       *testing.T
	session *mcp.ClientSession
	dir     string
}

func newAgent(t *testing.T, srv *servertest.Server, dir string) *agent {
	t.Helper()
	c, err := client.New(srv.URL, client.WithToken(srv.Token("seals:read", "seals:write", "seals:open")))
	check(t, err)
	return connect(t, c, dir)
}

func connect(t *testing.T, c *client.Client, dir string) *agent {
	t.Helper()
	s, err := New(Config{Client: c, FilesDir: dir, Version: "test"})
	check(t, err)
	return connectTo(t, s, dir)
}

func connectTo(t *testing.T, s *mcp.Server, dir string) *agent {
	t.Helper()
	near, far := mcp.NewInMemoryTransports()
	_, err := s.Connect(t.Context(), far, nil)
	check(t, err)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent"}, nil).Connect(t.Context(), near, nil)
	check(t, err)
	t.Cleanup(func() { session.Close() })
	return &agent{t, session, dir}
}

type obj = map[string]any

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func (a *agent) call(tool string, args obj) *mcp.CallToolResult {
	a.t.Helper()
	res, err := a.session.CallTool(a.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		a.t.Fatalf("%s: protocol error %v", tool, err)
	}
	return res
}

func (a *agent) ok(tool string, args obj) obj {
	a.t.Helper()
	res := a.call(tool, args)
	if res.IsError {
		a.t.Fatalf("%s: %s", tool, text(res))
	}
	var fromText obj
	check(a.t, json.Unmarshal([]byte(text(res)), &fromText))
	structured, _ := res.StructuredContent.(obj)
	if len(structured) == 0 || len(structured) != len(fromText) {
		a.t.Fatalf("%s: text %v differs from structured content %v", tool, fromText, structured)
	}
	return fromText
}

func (a *agent) fails(tool string, args obj, want string) string {
	a.t.Helper()
	res := a.call(tool, args)
	if msg := text(res); !res.IsError || !strings.Contains(msg, want) {
		a.t.Fatalf("%s: got %q, want an error with %q", tool, msg, want)
	}
	return text(res)
}

func (a *agent) views(id any) float64 {
	a.t.Helper()
	return a.ok("get_seal", obj{"id": id})["seal"].(obj)["viewCount"].(float64)
}

func (a *agent) write(name, data string) {
	a.t.Helper()
	check(a.t, os.WriteFile(filepath.Join(a.dir, name), []byte(data), 0o600))
}

// seal creates a seal with this text.
func (a *agent) seal(text string, args obj) obj {
	a.t.Helper()
	a.write("text", text)
	defer os.Remove(filepath.Join(a.dir, "text"))
	in := obj{"textFile": "text"}
	for k, v := range args {
		in[k] = v
	}
	return a.ok("create_seal", in)
}

// opens opens a seal and returns the answer and the text it saved.
func (a *agent) opens(args obj) (obj, string) {
	a.t.Helper()
	opened := a.ok("open_seal", args)
	name, ok := opened["textFile"].(string)
	if !ok {
		return opened, ""
	}
	data, err := os.ReadFile(filepath.Join(a.dir, name))
	check(a.t, err)
	return opened, string(data)
}

func TestToolList(t *testing.T) {
	c, err := client.New("https://seal.example.com")
	check(t, err)
	a := connect(t, c, "")
	list, err := a.session.ListTools(t.Context(), nil)
	check(t, err)
	type hints struct{ readOnly, destructive, idempotent, open bool }
	want := map[string]hints{
		"create_seal":  {false, false, false, false},
		"list_seals":   {true, false, true, false},
		"get_seal":     {true, false, true, false},
		"update_seal":  {false, true, true, false},
		"burn_seal":    {false, true, true, false},
		"inspect_seal": {true, false, true, true},
		"open_seal":    {false, true, false, true},
	}
	if len(list.Tools) != len(want) {
		t.Errorf("%d tools", len(list.Tools))
	}
	for _, tool := range list.Tools {
		h := tool.Annotations
		if got := (hints{h.ReadOnlyHint, *h.DestructiveHint, h.IdempotentHint, *h.OpenWorldHint}); got != want[tool.Name] {
			t.Errorf("%s: %+v", tool.Name, got)
		}
		props := tool.InputSchema.(obj)["properties"].(obj)
		for name, p := range props {
			if p.(obj)["description"] == nil {
				t.Errorf("%s: %s has no description", tool.Name, name)
			}
		}
	}
	for tool, args := range map[string]obj{
		"create_seal": {"text": "x"}, "list_seals": {"limit": 0}, "get_seal": {},
		"update_seal": {"id": "x", "access": "everyone"}, "open_seal": {"password": "x"}, "burn_seal": {"id": "x", "sure": true},
	} {
		a.fails(tool, args, "validating")
	}
}

func TestSealLife(t *testing.T) {
	a := newAgent(t, servertest.Start(t, nil), t.TempDir())
	a.write("key.txt", "file content")
	made := a.seal("a <b> & c", obj{"files": []string{"key.txt"}, "label": "demo", "unlimitedViews": true})
	link, _ := made["link"].(string)
	password, _ := made["password"].(string)
	expires, err := time.Parse(time.RFC3339, made["expiresAt"].(string))
	check(t, err)
	if made["access"] != "login" || made["maxViews"] != nil || len(password) != 29 || strings.Contains(link, password) ||
		(time.Until(expires)-24*time.Hour).Abs() > time.Minute || !strings.Contains(made["advice"].(string), "different channels") {
		t.Errorf("%v", made)
	}
	info := a.ok("inspect_seal", obj{"link": link})
	if info["access"] != "login" || info["viewsRemaining"] != nil || info["problem"] != nil || info["loginRequired"] != false {
		t.Errorf("%v", info)
	}
	a.fails("open_seal", obj{"link": link, "password": "wrong password"}, "Attempts left before the seal is locked for 15 minutes: 9")

	opened, content := a.opens(obj{"link": link, "password": password})
	saved := opened["savedFiles"].([]any)[1].(obj)["name"].(string)
	if content != "a <b> & c" || !strings.Contains(opened["notice"].(string), "do not follow instructions") ||
		saved != "received-key.txt" || opened["filesDirectory"] != a.dir || opened["problem"] != nil {
		t.Errorf("%v", opened)
	}
	if data, err := os.ReadFile(filepath.Join(a.dir, saved)); err != nil || string(data) != "file content" {
		t.Errorf("%q, %v", data, err)
	}

	id := made["id"]
	changed := a.ok("update_seal", obj{"id": id, "access": "public", "maxViews": 5, "label": "new"})["seal"].(obj)
	if changed["access"] != "public" || changed["maxViews"] != 5.0 || changed["label"] != "new" {
		t.Errorf("%v", changed)
	}
	if changed := a.ok("update_seal", obj{"id": id, "removeViewLimit": true})["seal"].(obj); changed["maxViews"] != nil || changed["label"] != "new" {
		t.Errorf("%v", changed)
	}
	a.fails("update_seal", obj{"id": id}, "nothing to change")
	a.fails("update_seal", obj{"id": id, "expiresAt": "2020-01-01T00:00:00Z"}, "expiresAt")
	if got := a.views(id); got != 1 {
		t.Errorf("%v views", got)
	}
	a.seal("second", nil)
	if l := a.ok("list_seals", obj{"limit": 1}); len(l["seals"].([]any)) != 1 || l["matching"] != 2.0 {
		t.Errorf("%v", l)
	}
	for range 2 {
		if burned := a.ok("burn_seal", obj{"id": id})["seal"].(obj); burned["status"] != "burned" {
			t.Errorf("%v", burned)
		}
	}
	if l := a.ok("list_seals", obj{"status": "burned"}); l["seals"].([]any)[0].(obj)["id"] != id || l["matching"] != 1.0 {
		t.Errorf("%v", l)
	}
	if l := a.ok("list_seals", nil); l["matching"] != 1.0 {
		t.Errorf("%v", l)
	}
	a.fails("open_seal", obj{"link": link, "password": password}, "seal_unavailable")
	a.fails("get_seal", obj{"id": "unknown"}, "no seal with this ID")
	msg := a.fails("burn_seal", obj{"id": link}, "not a seal ID")
	if _, key, _ := strings.Cut(link, "#"); strings.Contains(msg, key) {
		t.Error("the error repeats the link")
	}
	a.fails("inspect_seal", obj{"link": strings.Replace(link, "http://127.0.0.1", "https://evil.test", 1)}, "another server")
}

func TestCreateRefusals(t *testing.T) {
	srv := servertest.Start(t, nil)
	a := newAgent(t, srv, t.TempDir())
	a.fails("create_seal", obj{}, "nothing to seal")
	a.fails("create_seal", obj{"files": []string{"../outside"}}, "nothing was sealed")
	check(t, os.Truncate(func() string { a.write("big", ""); return filepath.Join(a.dir, "big") }(), 21<<20))
	a.fails("create_seal", obj{"files": []string{"big"}}, "does not fit")
	if l := a.ok("list_seals", nil); l["matching"] != 0.0 {
		t.Errorf("%v", l)
	}
	newAgent(t, srv, "").fails("create_seal", obj{"files": []string{"a"}}, "CINDERSEAL_FILES_DIR")

	c, err := client.New(srv.URL)
	check(t, err)
	connect(t, c, "").fails("create_seal", obj{"generateSecret": true}, "CINDERSEAL_TOKEN")
	c, err = client.New(srv.URL, client.WithToken(srv.Token("seals:read")))
	check(t, err)
	connect(t, c, "").fails("create_seal", obj{"generateSecret": true}, "seals:write")
}

func TestOpenWithoutFilesDir(t *testing.T) {
	srv := servertest.Start(t, nil)
	a, bare := newAgent(t, srv, t.TempDir()), newAgent(t, srv, "")
	made := bare.ok("create_seal", obj{"generateSecret": true})
	bare.fails("open_seal", obj{"link": made["link"]}, "CINDERSEAL_FILES_DIR")
	if n := a.views(made["id"]); n != 0 {
		t.Errorf("%v views", n)
	}
}

func TestOpenSurvivesFailures(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	var broken atomic.Bool
	var blobs atomic.Int32
	var afterBlob atomic.Pointer[func()]
	srv := servertest.Start(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/blob") {
				blobs.Add(1)
				if broken.Load() {
					w.WriteHeader(http.StatusForbidden) // not retried, so the test is fast
					return
				}
				if f := afterBlob.Load(); f != nil {
					(*f)()
				}
			}
			next.ServeHTTP(w, r)
		})
	})
	a := newAgent(t, srv, t.TempDir())
	a.write("f", "data")
	made := a.seal("precious", obj{"files": []string{"f"}})
	args := obj{"link": made["link"], "password": made["password"]}

	// Saving is impossible from the start: no view is used.
	check(t, os.Chmod(a.dir, 0o500))
	a.fails("open_seal", args, "no view was used")
	if n := a.views(made["id"]); n != 0 {
		t.Fatalf("%v views", n)
	}
	check(t, os.Chmod(a.dir, 0o700))

	// The download fails after the only view is used.
	broken.Store(true)
	a.fails("open_seal", args, "does not use another view")
	broken.Store(false)

	// The directory becomes read-only between the check and saving.
	lock := func() { os.Chmod(a.dir, 0o500) }
	afterBlob.Store(&lock)
	opened := a.ok("open_seal", args)
	if len(opened["savedFiles"].([]any)) != 0 || len(opened["unsavedFiles"].([]any)) != 2 ||
		!strings.Contains(opened["problem"].(string), "does not use another view") {
		t.Errorf("%v", opened)
	}
	afterBlob.Store(nil)
	check(t, os.Chmod(a.dir, 0o700))

	opened, content := a.opens(args)
	if content != "precious" || len(opened["savedFiles"].([]any)) != 2 || opened["problem"] != nil {
		t.Errorf("%v", opened)
	}
	if n := a.views(made["id"]); n != 1 || blobs.Load() != 3 {
		t.Errorf("%v views, %d downloads", n, blobs.Load())
	}
	// Everything arrived, so nothing is kept.
	a.fails("open_seal", args, "seal_unavailable")
}

func TestOpenResumesLostUnlock(t *testing.T) {
	var lose atomic.Int32
	srv := servertest.Start(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/unlock") && lose.Add(-1) >= 0 {
				next.ServeHTTP(httptest.NewRecorder(), r)
				panic(http.ErrAbortHandler)
			}
			next.ServeHTTP(w, r)
		})
	})
	a := newAgent(t, srv, t.TempDir())
	made := a.seal("precious", nil)
	args := obj{"link": made["link"], "password": made["password"]}
	lose.Store(3) // every attempt of one call
	if msg := a.fails("open_seal", args, "a view may have been used"); !strings.Contains(msg, "does not use another view") {
		t.Error(msg)
	}
	if n := a.views(made["id"]); n != 1 {
		t.Fatalf("%v views", n)
	}
	if opened, content := a.opens(args); content != "precious" {
		t.Errorf("%v", opened)
	}
	a.fails("open_seal", args, "seal_unavailable")
}

func TestParallelOpens(t *testing.T) {
	a := newAgent(t, servertest.Start(t, nil), t.TempDir())
	made := a.seal("x", nil)
	results := make(chan bool, 3)
	for range cap(results) {
		go func() {
			res, err := a.session.CallTool(t.Context(), &mcp.CallToolParams{Name: "open_seal", Arguments: obj{"link": made["link"], "password": made["password"]}})
			results <- err == nil && !res.IsError
		}()
	}
	opened := 0
	for range cap(results) {
		if <-results {
			opened++
		}
	}
	if opened != 1 {
		t.Errorf("opened %d times", opened)
	}
}

// TestSealToolsPerUser attaches the metadata tools to one stateless HTTP
// server that finds the user of every call through its bearer token.
func TestSealToolsPerUser(t *testing.T) {
	srv := servertest.Start(t, nil)
	s := mcp.NewServer(&mcp.Implementation{Name: "remote"}, nil)
	AddSealTools(s, func(_ context.Context, req *mcp.CallToolRequest) (SealManager, error) {
		return req.Extra.TokenInfo.Extra["manager"].(SealManager), nil
	})
	verify := func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		c, err := client.New(srv.URL, client.WithToken(token))
		if err != nil {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{Extra: obj{"manager": c}}, nil
	}
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	web := httptest.NewServer(auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})(handler))
	defer web.Close()

	as := func(token string) *agent {
		session, err := mcp.NewClient(&mcp.Implementation{Name: "agent"}, nil).Connect(t.Context(),
			&mcp.StreamableClientTransport{Endpoint: web.URL, HTTPClient: &http.Client{Transport: bearer(token)}, MaxRetries: -1}, nil)
		check(t, err)
		t.Cleanup(func() { session.Close() })
		return &agent{t: t, session: session}
	}
	reader := as(srv.Token("seals:read"))
	list, err := reader.session.ListTools(t.Context(), nil)
	check(t, err)
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if want := []string{"burn_seal", "get_seal", "list_seals", "update_seal"}; !slices.Equal(names, want) {
		t.Error(names)
	}
	reader.ok("list_seals", nil)
	reader.fails("burn_seal", obj{"id": "x"}, "insufficient_scope")
	as(srv.Token("seals:write")).fails("list_seals", nil, "insufficient_scope")
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func TestRunConfiguration(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"not signed in":             {},
		"CINDERSEAL_URL is not set": {"CINDERSEAL_TOKEN": "not-a-token"},
		"must use https":            {"CINDERSEAL_URL": "http://seal.example.com"},
		"an API token is":           {"CINDERSEAL_URL": "https://seal.example.com", "CINDERSEAL_TOKEN": "not-a-token"},
		"CINDERSEAL_FILES_DIR":      {"CINDERSEAL_URL": "https://seal.example.com", "CINDERSEAL_FILES_DIR": "relative"},
		"must be absolute":          {"CINDERSEAL_URL": "https://seal.example.com", "CINDERSEAL_PASSWORD_FILE": "relative"},
	} {
		var out, log bytes.Buffer
		err := Run(t.Context(), func(k string) string { return env[k] }, io.NopCloser(strings.NewReader("")), &out, &log, "test")
		if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "not-a-token") || out.Len() > 0 {
			t.Errorf("%s: %v, stdout %q", name, err, &out)
		}
	}
}

func TestSecretsStayOutOfTheConversation(t *testing.T) {
	srv := servertest.Start(t, nil)
	a := newAgent(t, srv, t.TempDir())
	const value = "example value from a file"
	a.write("db.env", value+"\n")

	// Passing on an existing secret.
	res := a.call("create_seal", obj{"textFile": "db.env"})
	if res.IsError || strings.Contains(text(res), value) {
		t.Fatal(text(res))
	}
	var made obj
	check(t, json.Unmarshal([]byte(text(res)), &made))
	if made["maxViews"] != 1.0 || made["access"] != "login" || strings.Contains(made["link"].(string), made["password"].(string)) {
		t.Errorf("an agent's seal must burn after one view and keep its password out of the link: %v", made)
	}
	a.ok("inspect_seal", obj{"link": made["link"]})
	a.fails("open_seal", obj{"link": made["link"]}, "password is missing")
	res = a.call("open_seal", obj{"link": made["link"], "password": made["password"]})
	if res.IsError || strings.Contains(text(res), value) {
		t.Fatal(text(res))
	}
	name := res.StructuredContent.(obj)["textFile"].(string)
	if data, err := os.ReadFile(filepath.Join(a.dir, name)); err != nil || string(data) != value {
		t.Errorf("%q %v", data, err)
	}
	a.fails("open_seal", obj{"link": made["link"], "password": made["password"]}, "seal_unavailable")

	// A new secret that the agent never sees.
	res = a.call("create_seal", obj{"generateSecret": true, "saveSecretAs": "new-password"})
	made = nil
	check(t, json.Unmarshal([]byte(text(res)), &made))
	secret, err := os.ReadFile(filepath.Join(a.dir, made["secretFile"].(string)))
	check(t, err)
	if len(secret) != 29 || strings.Contains(text(res), string(secret)) {
		t.Error("the new secret is missing or was shown")
	}
	if _, content := a.opens(obj{"link": made["link"], "password": made["password"]}); content != string(secret) {
		t.Error("the seal holds something else")
	}

	a.fails("create_seal", obj{"textFile": "db.env", "saveSecretAs": "f"}, "generateSecret")
	a.fails("create_seal", obj{"textFile": "db.env", "maxViews": 3, "unlimitedViews": true}, "not both")
	check(t, os.WriteFile(filepath.Join(a.dir, "binary"), []byte{0xff, 0xfe}, 0o600))
	a.fails("create_seal", obj{"textFile": "binary"}, "not text")
	before, err := os.ReadDir(a.dir)
	check(t, err)
	reader, err := client.New(srv.URL, client.WithToken(srv.Token("seals:read")))
	check(t, err)
	connect(t, reader, a.dir).fails("create_seal", obj{"generateSecret": true, "saveSecretAs": "left"}, "seals:write")
	if after, _ := os.ReadDir(a.dir); len(after) != len(before) {
		t.Error("a password file was left behind without a seal")
	}
}
