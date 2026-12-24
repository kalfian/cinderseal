package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kalfian/cinderseal/internal/mcpserver/servertest"
)

const testToken = "cs_0123456789012345678901234567890123456789012"

func newClient(t *testing.T, url string, opts ...Option) *Client {
	t.Helper()
	c, err := New(url, opts...)
	if err != nil {
		t.Fatal(err)
	}
	c.retryDelay = time.Millisecond
	return c
}

func code(t *testing.T, err error, want string) *Error {
	t.Helper()
	e, ok := errors.AsType[*Error](err)
	if !ok || e.Code != want {
		t.Fatalf("got %v, want code %s", err, want)
	}
	return e
}

func TestNew(t *testing.T) {
	for raw, want := range map[string]string{
		"https://Seal.Example.com:443/":  "https://seal.example.com",
		" https://seal.example.com:8443": "https://seal.example.com:8443",
		"http://localhost:8080":          "http://localhost:8080", "http://127.0.0.1:80": "http://127.0.0.1", "http://[::1]:1": "http://[::1]:1",
	} {
		if c, err := New(raw); err != nil || c.base != want {
			t.Errorf("%s: %v, %v", raw, c, err)
		}
	}
	for _, raw := range []string{"", "seal.example.com", "http://seal.example.com", "http://localhost.example.com", "ftp://localhost",
		"https://user:not-a-token@example.com", "https://example.com/not-a-token", "https://example.com?not-a-token", "https://example.com#not-a-token",
		"https://not-a-token\x7f"} {
		if _, err := New(raw); !errors.Is(err, ErrInvalidArgument) || strings.Contains(err.Error(), "not-a-token") {
			t.Errorf("%q: %v", raw, err)
		}
	}
	for _, token := range []string{"", "not-a-token", testToken + "0", testToken[:45] + "\n"} {
		if _, err := New("https://example.com", WithToken(token)); !errors.Is(err, ErrInvalidArgument) || strings.Contains(err.Error(), "not-a-token") {
			t.Errorf("%q: %v", token, err)
		}
	}
	c := newClient(t, "https://example.com", WithToken(testToken))
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if s := fmt.Sprintf(format, c); strings.Contains(s, testToken) {
			t.Error(format, "prints the token")
		}
	}
}

func TestLinks(t *testing.T) {
	c := newClient(t, "https://seal.example.com")
	const id = "AbC_-123"
	good := "https://seal.example.com/s/" + id + "#" + vectorLinkKey
	for _, raw := range []string{good, " " + good + "\n", strings.Replace(good, "seal.example.com", "SEAL.example.com:443", 1)} {
		if l, err := c.parseLink(raw); err != nil || l.id != id || encode(l.key) != vectorLinkKey {
			t.Errorf("%q: %v", raw, err)
		}
	}
	swap := func(old, new string) string { return strings.Replace(good, old, new, 1) }
	for raw, want := range map[string]error{
		"": ErrInvalidLink, "%zz": ErrInvalidLink,
		swap("#"+vectorLinkKey, ""):           ErrInvalidLink,
		good + "A":                            ErrInvalidLink,
		swap("/s/", "/x/"):                    ErrInvalidLink,
		swap("/s/", "/s/../s/"):               ErrInvalidLink,
		swap(id, "a%2Fb"):                     ErrInvalidLink,
		swap("#", "/#"):                       ErrInvalidLink,
		swap("#", "?x=1#"):                    ErrInvalidLink,
		swap("https://", "https://u@"):        ErrInvalidLink,
		swap("https://seal.example.com", ""):  ErrInvalidLink,
		swap("https", "http"):                 ErrOtherServer,
		swap("seal.example.com", "evil.test"): ErrOtherServer,
		swap(".com/", ".com:8443/"):           ErrOtherServer,
		swap(".com/", ".com.evil.test/"):      ErrOtherServer,
	} {
		if _, err := c.Inspect(t.Context(), raw); !errors.Is(err, want) || strings.Contains(err.Error(), vectorLinkKey) {
			t.Errorf("%q: %v", raw, err)
		}
	}
}

// recorder keeps everything that clients send.
type recorder struct {
	mu   sync.Mutex
	raw  bytes.Buffer
	seen []string
}

func (r *recorder) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
		r.mu.Lock()
		fmt.Fprintln(&r.raw, req.Method, req.RequestURI, req.Header)
		r.raw.Write(body)
		r.seen = append(r.seen, req.Method+" "+req.URL.Path)
		r.mu.Unlock()
		next.ServeHTTP(w, req)
	})
}

func (r *recorder) count(prefix string) (n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.seen {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

func TestRealServer(t *testing.T) {
	rec := &recorder{}
	srv := servertest.Start(t, rec.wrap)
	c := newClient(t, srv.URL, WithToken(srv.Token("seals:read", "seals:write", "seals:open")))
	ctx := t.Context()

	if s, err := c.Status(ctx); err != nil || s.User == nil || s.User.Username != "admin" || s.Limits.MaxSealBytes != 20<<20 {
		t.Fatalf("%+v, %v", s, err)
	}
	content := Content{Text: "PLAINTEXT-MARKER <&>", Files: []File{{Name: "NAME-MARKER.txt", Data: bytes.Repeat([]byte("DATA-MARKER"), 1000)}}}
	made, err := c.Create(ctx, content, CreateOptions{Label: "my label", MaxViews: 2, Password: "PASSWORD-MARKER"})
	if err != nil {
		t.Fatal(err)
	}
	if s := made.Seal; s.Access != AccessLogin || s.Label != "my label" || *s.MaxViews != 2 || s.ExpiresAt.Sub(s.CreatedAt) != DefaultExpiry {
		t.Errorf("%+v", s)
	}
	info, err := c.Inspect(ctx, made.Link)
	if err != nil || info.LoginRequired || *info.ViewsRemaining != 2 || info.SizeBytes != made.Seal.SizeBytes || info.Usable() != nil {
		t.Fatalf("%+v, %v", info, err)
	}
	_, err = c.Unlock(ctx, info, "PASSWORD-MARKER-2")
	if e := code(t, err, "wrong_password"); *e.AttemptsRemaining != 9 {
		t.Error(*e.AttemptsRemaining)
	}
	unlocked, err := c.Unlock(ctx, info, "PASSWORD-MARKER")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := unlocked.Download(ctx)
		if err != nil || got.Text != content.Text || got.Files[0].Name != "NAME-MARKER.txt" || !bytes.Equal(got.Files[0].Data, content.Files[0].Data) {
			t.Fatal("wrong content", err)
		}
	}
	key := made.Link[strings.Index(made.Link, "#")+1:]
	for _, v := range []any{info, *info, unlocked, *unlocked} {
		s := fmt.Sprintf("%+v %#v", v, v)
		raw, _ := decode(key, keyBytes)
		if strings.Contains(s, fmt.Sprint(raw)) || strings.Contains(s, unlocked.s.ticket) || strings.Contains(s, fmt.Sprint(unlocked.s.encKey)) {
			t.Errorf("%T prints secrets", v)
		}
	}

	// Signed-out clients can open public seals only.
	anonymous := newClient(t, srv.URL)
	info, err = anonymous.Inspect(ctx, made.Link)
	if err != nil || !info.LoginRequired {
		t.Fatalf("%+v, %v", info, err)
	}
	unlocks := rec.count("POST /api/open/" + made.Seal.ID + "/unlock")
	_, err = anonymous.Open(ctx, made.Link, "PASSWORD-MARKER")
	code(t, err, "login_required")
	if n := rec.count("POST /api/open/" + made.Seal.ID + "/unlock"); n != unlocks {
		t.Error("tried to unlock an unusable seal")
	}
	later := time.Now().Add(48 * time.Hour)
	seal, err := c.Update(ctx, made.Seal.ID, Update{Access: new(AccessPublic), Label: new(""), RemoveViewLimit: true, ExpiresAt: &later})
	if err != nil || seal.Access != AccessPublic || seal.Label != "" || seal.MaxViews != nil || seal.ExpiresAt.Sub(later).Abs() > time.Second {
		t.Errorf("%+v, %v", seal, err)
	}
	if got, err := anonymous.Open(ctx, made.Link, "PASSWORD-MARKER"); err != nil || got.Text != content.Text {
		t.Error(err)
	}
	for _, u := range []Update{{}, {MaxViews: new(3), RemoveViewLimit: true}} {
		if _, err := c.Update(ctx, made.Seal.ID, u); !errors.Is(err, ErrInvalidArgument) {
			t.Error(err)
		}
	}
	_, err = c.Update(ctx, made.Seal.ID, Update{MaxViews: new(1)})
	if e := code(t, err, "validation"); e.Field != "maxViews" {
		t.Error(e.Field)
	}
	if seal, events, err := c.Get(ctx, made.Seal.ID); err != nil || seal.ViewCount != 2 || len(events) == 0 {
		t.Errorf("%+v, %v, %v", seal, events, err)
	}
	if seal, err := c.Burn(ctx, made.Seal.ID); err != nil || seal.Status != "burned" || *seal.BurnReason != "owner" {
		t.Errorf("%+v, %v", seal, err)
	}
	if l, err := c.List(ctx); err != nil || len(l.Seals) != 1 || l.QuotaBytes == 0 {
		t.Errorf("%+v, %v", l, err)
	}
	_, err = c.Open(ctx, made.Link, "PASSWORD-MARKER")
	code(t, err, "seal_unavailable")
	for _, id := range []string{"", "../admin/users", made.Link} {
		if _, err := c.Burn(ctx, id); !errors.Is(err, ErrInvalidArgument) || strings.Contains(err.Error(), key) {
			t.Error(err)
		}
	}
	readOnly := newClient(t, srv.URL, WithToken(srv.Token("seals:read")))
	_, err = readOnly.Create(ctx, content, CreateOptions{})
	code(t, err, "insufficient_scope")
	_, err = newClient(t, srv.URL, WithToken(testToken)).List(ctx)
	code(t, err, "invalid_token")
	_, err = anonymous.List(ctx)
	code(t, err, "unauthorized")

	sent := rec.raw.String()
	for _, secret := range []string{key, "PASSWORD-MARKER", "PLAINTEXT-MARKER", "NAME-MARKER", "DATA-MARKER"} {
		if strings.Contains(sent, secret) {
			t.Errorf("the server received %s", secret)
		}
	}
}

func TestCreateChecksFirst(t *testing.T) {
	c := newClient(t, "https://unreachable.invalid")
	for _, o := range []CreateOptions{{ExpiresIn: -1}, {MaxViews: -1}, {Label: strings.Repeat("x", 101)}} {
		if _, err := c.Create(t.Context(), Content{}, o); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%+v: %v", o, err)
		}
	}
	if _, err := c.Create(t.Context(), Content{}, CreateOptions{Password: "short"}); !errors.Is(err, ErrInvalidPassword) {
		t.Error(err)
	}
}

// breakBlob breaks the first downloads of a real server.
type breakBlob struct {
	breaks []func(http.ResponseWriter)
	tries  atomic.Int32
	ticket sync.Map
}

func (b *breakBlob) tickets() (n int) {
	b.ticket.Range(func(any, any) bool { n++; return true })
	return n
}

func (b *breakBlob) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/blob") {
			n := int(b.tries.Add(1))
			b.ticket.Store(r.Header.Get("X-Seal-Ticket"), true)
			if n <= len(b.breaks) {
				b.breaks[n-1](w)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func hangUp(w http.ResponseWriter) { panic(http.ErrAbortHandler) }
func cutOff(w http.ResponseWriter) {
	w.Header().Set("Content-Length", "1052")
	w.Write(make([]byte, 100))
	http.NewResponseController(w).Flush()
	panic(http.ErrAbortHandler)
}
func tooShort(w http.ResponseWriter) { w.Write(make([]byte, 100)) }
func tooLong(w http.ResponseWriter) {
	w.Write(make([]byte, 5000))
	http.NewResponseController(w).Flush()
}
func answer(status int) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { w.WriteHeader(status) }
}

func TestDownloadRetries(t *testing.T) {
	type breaks = []func(http.ResponseWriter)
	for name, tc := range map[string]struct {
		breaks breaks
		tries  int
		ok     bool
	}{
		"dropped":      {breaks{hangUp, cutOff, tooShort}, 4, true},
		"server error": {breaks{answer(502), answer(429)}, 3, true},
		"gives up":     {breaks{answer(502), answer(502), answer(502), answer(502)}, 4, false},
		"gone":         {breaks{answer(404)}, 1, false},
		"redirect":     {breaks{answer(302)}, 1, false},
		"too long":     {breaks{tooLong}, 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			b := &breakBlob{breaks: tc.breaks}
			srv := servertest.Start(t, b.wrap)
			c := newClient(t, srv.URL, WithToken(srv.Token("seals:write", "seals:open")))
			made, err := c.Create(t.Context(), Content{Text: "x"}, CreateOptions{MaxViews: 1})
			if err != nil {
				t.Fatal(err)
			}
			info, err := c.Inspect(t.Context(), made.Link)
			if err != nil {
				t.Fatal(err)
			}
			u, err := c.Unlock(t.Context(), info, made.Password)
			if err != nil {
				t.Fatal(err)
			}
			got, err := u.Download(t.Context())
			if (err == nil) != tc.ok || int(b.tries.Load()) != tc.tries {
				t.Errorf("%d tries, %v", b.tries.Load(), err)
			}
			if !tc.ok { // the only view is used, but the ticket still works
				got, err = u.Download(t.Context())
			}
			if err != nil || got.Text != "x" || b.tickets() != 1 {
				t.Errorf("%q, %v, %d tickets", got.Text, err, b.tickets())
			}
		})
	}
}

// loseUnlock hides the first answers to unlock after the server handled it.
type loseUnlock struct {
	lose    []func(http.ResponseWriter)
	tries   atomic.Int32
	tickets sync.Map
}

func (l *loseUnlock) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/unlock") {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			var in struct{ Ticket string }
			json.Unmarshal(body, &in)
			l.tickets.Store(in.Ticket, true)
			if n := int(l.tries.Add(1)); n <= len(l.lose) {
				next.ServeHTTP(httptest.NewRecorder(), r)
				l.lose[n-1](w)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func TestUnlockRetries(t *testing.T) {
	type answers = []func(http.ResponseWriter)
	for name, tc := range map[string]struct {
		lose  answers
		tries int
		ok    bool
	}{
		"dropped":       {answers{hangUp, answer(502)}, 3, true},
		"gives up":      {answers{hangUp, hangUp, hangUp}, 3, false},
		"then limited":  {answers{hangUp, answer(429)}, 2, false},
		"redirect":      {answers{answer(502), answer(302)}, 2, false},
		"then no login": {answers{hangUp, answer(401)}, 2, false},
	} {
		t.Run(name, func(t *testing.T) {
			l := &loseUnlock{lose: tc.lose}
			srv := servertest.Start(t, l.wrap)
			c := newClient(t, srv.URL, WithToken(srv.Token("seals:read", "seals:write", "seals:open")))
			made, err := c.Create(t.Context(), Content{Text: "x"}, CreateOptions{MaxViews: 1})
			if err != nil {
				t.Fatal(err)
			}
			info, err := c.Inspect(t.Context(), made.Link)
			if err != nil {
				t.Fatal(err)
			}
			u, err := c.Unlock(t.Context(), info, made.Password)
			if (err == nil) != tc.ok || int(l.tries.Load()) != tc.tries {
				t.Fatalf("%d tries, %v", l.tries.Load(), err)
			}
			if !tc.ok { // the only view is used, but the same Info still works
				if !errors.Is(err, ErrUnlockUncertain) {
					t.Error(err)
				}
				if u, err = c.Unlock(t.Context(), info, made.Password); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := u.Download(t.Context()); err != nil || got.Text != "x" {
				t.Error(got.Text, err)
			}
			if s, _, err := c.Get(t.Context(), made.Seal.ID); err != nil || s.ViewCount != 1 {
				t.Error(s.ViewCount, err)
			}
			n := 0
			l.tickets.Range(func(any, any) bool { n++; return true })
			if n != 1 {
				t.Errorf("%d tickets", n)
			}
		})
	}

	t.Run("still no login on the next call", func(t *testing.T) {
		l := &loseUnlock{lose: answers{hangUp, answer(401), answer(401)}}
		srv := servertest.Start(t, l.wrap)
		c := newClient(t, srv.URL, WithToken(srv.Token("seals:write", "seals:open")))
		made, err := c.Create(t.Context(), Content{Text: "x"}, CreateOptions{MaxViews: 1})
		if err != nil {
			t.Fatal(err)
		}
		info, err := c.Inspect(t.Context(), made.Link)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := c.Unlock(t.Context(), info, made.Password); !errors.Is(err, ErrUnlockUncertain) {
				t.Error(err)
			}
		}
		if _, err := c.Unlock(t.Context(), info, made.Password); err != nil {
			t.Error(err)
		}
	})

	// A refusal is final, and a new Info means a new view.
	l := &loseUnlock{}
	srv := servertest.Start(t, l.wrap)
	c := newClient(t, srv.URL, WithToken(srv.Token("seals:read", "seals:write", "seals:open")))
	made, err := c.Create(t.Context(), Content{Text: "x"}, CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	info, err := c.Inspect(t.Context(), made.Link)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Unlock(t.Context(), info, "wrong password")
	if code(t, err, "wrong_password"); l.tries.Load() != 1 {
		t.Error("repeated a wrong password")
	}
	for range 2 {
		if _, err := c.Open(t.Context(), made.Link, made.Password); err != nil {
			t.Error(err)
		}
	}
	if s, _, err := c.Get(t.Context(), made.Seal.ID); err != nil || s.ViewCount != 2 {
		t.Error(s.ViewCount, err)
	}
}

func TestStalledDownload(t *testing.T) {
	stall := func(w http.ResponseWriter) {
		w.Header().Set("Content-Length", "1052")
		w.Write(make([]byte, 10))
		http.NewResponseController(w).Flush()
		time.Sleep(300 * time.Millisecond)
	}
	b := &breakBlob{breaks: []func(http.ResponseWriter){stall}}
	srv := servertest.Start(t, b.wrap)
	c := newClient(t, srv.URL, WithToken(srv.Token("seals:write", "seals:open")))
	made, err := c.Create(t.Context(), Content{Text: "x"}, CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	c.idleTimeout = 100 * time.Millisecond
	if got, err := c.Open(t.Context(), made.Link, made.Password); err != nil || got.Text != "x" || b.tries.Load() != 2 {
		t.Error(b.tries.Load(), err)
	}
}

func TestNoRedirects(t *testing.T) {
	var leaked []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = append(leaked, r.URL.Path) }))
	defer other.Close()
	for _, status := range []int{301, 302, 303, 307, 308} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+r.URL.Path, status)
		}))
		// The policy of a given client must not apply.
		c := newClient(t, srv.URL, WithToken(testToken), WithHTTPClient(&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return nil }}))
		if _, err := c.List(t.Context()); !errors.Is(err, ErrRedirect) {
			t.Error(status, err)
		}
		if _, err := c.Create(t.Context(), Content{}, CreateOptions{}); !errors.Is(err, ErrRedirect) {
			t.Error(status, err)
		}
		if _, err := c.Inspect(t.Context(), srv.URL+"/s/abc#"+vectorLinkKey); !errors.Is(err, ErrRedirect) {
			t.Error(status, err)
		}
		srv.Close()
	}
	if len(leaked) > 0 {
		t.Error("followed redirects to", leaked)
	}
}

func TestHostileServer(t *testing.T) {
	var handler atomic.Pointer[http.HandlerFunc]
	setReply := func(f http.HandlerFunc) { handler.Store(&f) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Errorf("Authorization is %q", got)
		}
		(*handler.Load())(w, r)
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, WithToken(testToken))
	ctx := t.Context()

	setReply(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "99999999")
		w.WriteHeader(429)
		fmt.Fprintf(w, `{"error":{"code":"rate_limited","message":"\u001b[2J\u202e%s %s"}}`, testToken, strings.Repeat("x", 9999))
	})
	_, err := c.List(ctx)
	e := code(t, err, "rate_limited")
	if e.RetryAfter != time.Hour || len(e.Message) != 200 || strings.ContainsAny(e.Message, "\x1b\u202e") || strings.Contains(err.Error(), testToken) {
		t.Errorf("%v %q", e.RetryAfter, e.Message)
	}
	setReply(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(502)
		io.WriteString(w, "<html>")
	})
	if _, err := c.List(ctx); code(t, err, "").Status != 502 || !strings.Contains(err.Error(), "502 Bad Gateway") {
		t.Error(err)
	}
	setReply(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<html>") })
	if _, err := c.List(ctx); !errors.Is(err, ErrInvalidResponse) {
		t.Error(err)
	}
	setReply(func(w http.ResponseWriter, r *http.Request) {
		for range 17 {
			if _, err := w.Write(bytes.Repeat([]byte(" "), 1<<20)); err != nil {
				return
			}
		}
		io.WriteString(w, "{}")
	})
	if _, err := c.List(ctx); !errors.Is(err, ErrInvalidResponse) {
		t.Error("too large:", err)
	}
	setReply(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, `{"seal":{"id":"../../evil"}}`)
	})
	if _, err := c.Create(ctx, Content{}, CreateOptions{}); !errors.Is(err, ErrInvalidResponse) {
		t.Error("bad ID:", err)
	}

	link := srv.URL + "/s/abc#" + vectorLinkKey
	info := func(version int, salt string, size int64) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/info") {
				t.Error("sent", r.URL.Path)
			}
			fmt.Fprintf(w, `{"cryptoVersion":%d,"salt":%q,"sizeBytes":%d}`, version, salt, size)
		}
	}
	for name, tc := range map[string]struct {
		reply func(http.ResponseWriter, *http.Request)
		want  error
	}{
		"version": {info(2, vectorSalt, 2000), ErrUnsupportedVersion},
		"salt":    {info(1, vectorSalt[1:], 2000), ErrInvalidResponse},
		"size":    {info(1, vectorSalt, 1<<40), ErrInvalidResponse},
	} {
		setReply(tc.reply)
		if _, err := c.Open(ctx, link, "password"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// Answers to unlock that are all lost are reported.
	var unlocks atomic.Int32
	setReply(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/unlock") {
			unlocks.Add(1)
			panic(http.ErrAbortHandler)
		}
		info(1, vectorSalt, 2000)(w, r)
	})
	_, err = c.Open(ctx, link, "password")
	if !errors.Is(err, ErrUnlockUncertain) || unlocks.Load() != unlockAttempts || strings.Contains(err.Error(), "abc") {
		t.Error(unlocks.Load(), err)
	}
	if _, err := c.Unlock(ctx, &Info{}, "password"); !errors.Is(err, ErrInvalidArgument) {
		t.Error(err)
	}

	srv.CloseClientConnections()
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Inspect(stopped, link); !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "abc") {
		t.Error(err)
	}
}
