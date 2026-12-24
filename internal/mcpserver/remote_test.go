package mcpserver

import (
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kalfian/cinderseal/client"
	"github.com/kalfian/cinderseal/internal/mcpserver/servertest"
)

func startRemote(t *testing.T) *servertest.Server {
	return servertest.Start(t, func(api http.Handler) http.Handler {
		mux := http.NewServeMux()
		mux.Handle("/", api)
		mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
			Remote(api, "http://"+r.Host, "test", slog.New(slog.DiscardHandler)).ServeHTTP(w, r)
		})
		return mux
	})
}

func connectRemote(t *testing.T, url, token string) *agent {
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent"}, nil).Connect(t.Context(),
		&mcp.StreamableClientTransport{Endpoint: url + "/mcp", HTTPClient: &http.Client{Transport: bearer(token)}, MaxRetries: -1}, nil)
	check(t, err)
	t.Cleanup(func() { session.Close() })
	return &agent{t: t, session: session}
}

func TestRemoteManagesSeals(t *testing.T) {
	srv := startRemote(t)
	c, err := client.New(srv.URL, client.WithToken(srv.Token("seals:write")))
	check(t, err)
	made, err := c.Create(t.Context(), client.Content{Text: "secret"}, client.CreateOptions{Label: "found me"})
	check(t, err)

	full := connectRemote(t, srv.URL, srv.Token("seals:read", "seals:write", "seals:open"))
	list, err := full.session.ListTools(t.Context(), nil)
	check(t, err)
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if want := []string{"burn_seal", "get_seal", "list_seals", "update_seal"}; !slices.Equal(names, want) {
		t.Fatalf("a remote server must not offer tools that handle secrets: %v", names)
	}
	full.ok("list_seals", nil)
	full.ok("get_seal", obj{"id": made.Seal.ID})
	full.ok("update_seal", obj{"id": made.Seal.ID, "label": "renamed"})

	reader := connectRemote(t, srv.URL, srv.Token("seals:read"))
	reader.fails("burn_seal", obj{"id": made.Seal.ID}, "insufficient_scope")

	full.ok("burn_seal", obj{"id": made.Seal.ID})
	own, err := client.New(srv.URL, client.WithToken(srv.Token("seals:read")))
	check(t, err)
	got, _, err := own.Get(t.Context(), made.Seal.ID)
	check(t, err)
	if got.Status != "burned" || got.Label != "renamed" {
		t.Errorf("%+v", got)
	}
}

func TestRemoteRefusesStrangers(t *testing.T) {
	srv := startRemote(t)
	post := func(auth string) (int, string) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		check(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		res, err := http.DefaultClient.Do(req)
		check(t, err)
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		check(t, err)
		return res.StatusCode, string(body)
	}
	unknown := "cs_" + strings.Repeat("A", 43)
	for _, auth := range []string{"", "Basic abc", "Bearer x", "Bearer " + unknown} {
		if status, body := post(auth); status != http.StatusUnauthorized || strings.Contains(body, "list_seals") || strings.Contains(body, unknown) {
			t.Errorf("%q: %d %s", auth, status, body)
		}
	}
	// Guessing counts against the caller's address, but a valid token still works.
	limited := false
	for range 70 {
		status, _ := post("Bearer " + unknown)
		limited = limited || status == http.StatusTooManyRequests
	}
	if !limited {
		t.Error("guessing tokens was not limited")
	}
	if status, body := post("Bearer " + srv.Token("seals:read")); status != http.StatusOK || !strings.Contains(body, "list_seals") {
		t.Errorf("valid token: %d %s", status, body)
	}
}
