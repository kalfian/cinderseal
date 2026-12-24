package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
	"github.com/kalfian/cinderseal/internal/blob"
	"github.com/kalfian/cinderseal/internal/config"
	"github.com/kalfian/cinderseal/internal/store"
)

const (
	adminPassword = "admin-password"
	userPassword  = "user-password"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Advance(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.t = c.t.Add(d) }

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}
func (b *syncBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }

// harness is a complete server on a temporary database with a manual clock.
type harness struct {
	t          *testing.T
	srv        *Server
	app        *app.App
	store      *store.Store
	db         *sql.DB // for rows the API cannot create
	clock      *clock
	blobDir    string
	log        *syncBuffer
	setupToken string
}

func newHarness(t *testing.T, edit ...func(*config.Config)) *harness {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	db, err := sql.Open("sqlite", filepath.Join(dir, store.FileName)+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	blobs, err := blob.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, store: st, db: db, blobDir: filepath.Join(dir, "blobs"), log: &syncBuffer{},
		clock: &clock{t: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}}
	log := slog.New(slog.NewTextHandler(h.log, nil))
	h.app, err = app.New(st, app.Options{Now: h.clock.Now, Log: log, Blobs: blobs,
		Argon: app.ArgonParams{MemoryKiB: 8, Time: 1, Threads: 1}})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{BaseURL: "https://seal.test", TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	for _, f := range edit {
		f(&cfg)
	}
	web := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "web app") })
	h.srv, err = New(Options{App: h.app, Config: cfg, Web: web, Version: "test", Log: log})
	if err != nil {
		t.Fatal(err)
	}
	if h.setupToken, err = h.app.NewSetupToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *harness) exec(query string, args ...any) {
	h.t.Helper()
	if _, err := h.db.Exec(query, args...); err != nil {
		h.t.Fatal(err)
	}
}

// client is a browser: it has an address and keeps the session cookie.
type client struct {
	h      *harness
	ip     string
	cookie *http.Cookie
	header http.Header // extra request headers

	password string
}

func (h *harness) client() *client { return &client{h: h, ip: "192.0.2.1", header: http.Header{}} }

type response struct {
	t      *testing.T
	status int
	header http.Header
	body   []byte
}

// recorder accepts the deadlines that a real connection supports.
type recorder struct{ *httptest.ResponseRecorder }

func (recorder) SetReadDeadline(time.Time) error  { return nil }
func (recorder) SetWriteDeadline(time.Time) error { return nil }

// do sends body as is when it is a string or reader, as JSON otherwise.
func (c *client) do(method, path string, body any) *response {
	c.h.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case io.Reader:
		rd = b
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			c.h.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, path, rd)
	r.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(c.ip), 4711).String()
	for k, v := range c.header {
		r.Header[k] = v
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := recorder{httptest.NewRecorder()}
	c.h.srv.ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		if ck.MaxAge < 0 {
			c.cookie = nil
		} else {
			c.cookie = ck
		}
	}
	return &response{c.h.t, w.Code, w.Header(), w.Body.Bytes()}
}

// ok requires a status and decodes the body.
func (r *response) ok(status int) obj {
	r.t.Helper()
	if r.status != status {
		r.t.Fatalf("status %d, want %d: %s", r.status, status, r.body)
	}
	var v obj
	if len(r.body) > 0 {
		if err := json.Unmarshal(r.body, &v); err != nil {
			r.t.Fatalf("%v: %s", err, r.body)
		}
	}
	return v
}

// fail requires an error response and returns the error object.
func (r *response) fail(status int, code string) obj {
	r.t.Helper()
	e, _ := r.ok(status)["error"].(obj)
	if e["code"] != code || e["message"] == "" {
		r.t.Fatalf("error %v, want code %s", e, code)
	}
	return e
}

func creds(username, password string) obj { return obj{"username": username, "password": password} }

// admin completes the setup and returns the signed-in admin "admin".
func (h *harness) admin() *client {
	h.t.Helper()
	c := h.client()
	c.do("POST", "/api/setup", obj{"token": h.setupToken, "username": "admin", "password": adminPassword}).ok(201)
	c.password = adminPassword
	return c
}

// createUser has admin create a user and returns its ID and temporary password.
func (h *harness) createUser(admin *client, username, role string) (id, temp string) {
	h.t.Helper()
	v := admin.do("POST", "/api/admin/users", obj{"username": username, "role": role}).ok(201)
	return v["user"].(obj)["id"].(string), v["temporaryPassword"].(string)
}

// user creates a user, completes the password change and returns the signed-in
// client. The password is userPassword.
func (h *harness) user(admin *client, username, role string) (*client, string) {
	h.t.Helper()
	id, temp := h.createUser(admin, username, role)
	c := h.client()
	c.do("POST", "/api/login", creds(username, temp)).ok(200)
	c.do("POST", "/api/account/password", obj{"currentPassword": temp, "newPassword": userPassword}).ok(200)
	c.password = userPassword
	return c, id
}

func mustJSON(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}
