// Package servertest runs a real CinderSeal server for tests of its clients.
package servertest

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/kalfian/cinderseal/internal/app"
	"github.com/kalfian/cinderseal/internal/blob"
	"github.com/kalfian/cinderseal/internal/config"
	"github.com/kalfian/cinderseal/internal/httpapi"
	"github.com/kalfian/cinderseal/internal/store"
)

// Server is a running server with one signed-in administrator.
type Server struct {
	URL string

	t    *testing.T
	http *http.Client // holds the session cookie
}

// Start runs a server on a temporary data directory until the test ends. wrap,
// unless it is nil, sits in front of it to watch or break requests.
func Start(t *testing.T, wrap func(http.Handler) http.Handler) *Server {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(t.Context(), dir)
	check(t, err)
	t.Cleanup(func() { st.Close() })
	blobs, err := blob.Open(dir)
	check(t, err)
	log := slog.New(slog.DiscardHandler)
	a, err := app.New(st, app.Options{Log: log, Blobs: blobs, Argon: app.ArgonParams{MemoryKiB: 8, Time: 1, Threads: 1}})
	check(t, err)

	srv := httptest.NewUnstartedServer(nil)
	url := "http://" + srv.Listener.Addr().String()
	api, err := httpapi.New(httpapi.Options{App: a, Config: config.Config{BaseURL: url}, Web: http.NotFoundHandler(), Version: "test", Log: log})
	check(t, err)
	srv.Config.Handler = api
	if wrap != nil {
		srv.Config.Handler = wrap(api)
	}
	srv.Start()
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	check(t, err)
	s := &Server{URL: url, t: t, http: &http.Client{Jar: jar}}
	setupToken, err := a.NewSetupToken(t.Context())
	check(t, err)
	s.post("/api/setup", map[string]any{"token": setupToken, "username": "admin", "password": "admin-password"}, nil)
	return s
}

// Token creates an API token with the given scopes.
func (s *Server) Token(scopes ...string) string {
	s.t.Helper()
	var out struct{ Secret string }
	s.post("/api/tokens", map[string]any{"name": "test", "scopes": scopes, "expiresInDays": 1, "currentPassword": "admin-password"}, &out)
	return out.Secret
}

func (s *Server) post(path string, in, out any) {
	s.t.Helper()
	raw, err := json.Marshal(in)
	check(s.t, err)
	res, err := s.http.Post(s.URL+path, "application/json", bytes.NewReader(raw))
	check(s.t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	check(s.t, err)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("%s: %s %s", path, res.Status, body)
	}
	if out != nil {
		check(s.t, json.Unmarshal(body, out))
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
