package webui

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestBuilt(t *testing.T) {
	h := handler(fstest.MapFS{
		".gitkeep":             {Data: []byte("keep")},
		"index.html":           {Data: []byte("<title>app</title>")},
		"favicon.svg":          {Data: []byte("<svg/>")},
		"assets/app-1a2b.js":   {Data: []byte("js")},
		"assets/argon-3c.wasm": {Data: []byte("wasm")},
	})
	const immutable = "public, max-age=31536000, immutable"
	for _, c := range []struct {
		method, path string
		status       int
		ctype, cache string
		body         string
	}{
		{"GET", "/", 200, "text/html", "no-cache", "<title>app"},
		{"GET", "/index.html", 200, "text/html", "no-cache", "<title>app"},
		{"GET", "/s/abc_-123", 200, "text/html", "no-cache", "<title>app"},
		{"GET", "/admin/users/", 200, "text/html", "no-cache", "<title>app"},
		{"GET", "/favicon.svg", 200, "image/svg+xml", "no-cache", "<svg/>"},
		{"GET", "/assets/app-1a2b.js", 200, "text/javascript", immutable, "js"},
		{"GET", "/assets/argon-3c.wasm", 200, "application/wasm", immutable, "wasm"},
		{"GET", "/assets/old-9f.js", 404, "text/plain", "no-store", "not found"},
		{"GET", "/assets/old", 404, "text/plain", "no-store", "not found"},
		{"GET", "/assets", 200, "text/html", "no-cache", "<title>app"},
		{"GET", "/robots.txt", 404, "text/plain", "no-store", "not found"},
		{"GET", "/.gitkeep", 404, "text/plain", "no-store", "not found"},
		{"GET", "/x/../.gitkeep", 404, "text/plain", "no-store", "not found"},
		{"POST", "/", 405, "text/plain", "", "method"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		if w.Code != c.status || !strings.HasPrefix(w.Header().Get("Content-Type"), c.ctype) ||
			w.Header().Get("Cache-Control") != c.cache || !strings.HasPrefix(w.Body.String(), c.body) {
			t.Errorf("%s %s: %d %v %q", c.method, c.path, w.Code, w.Header(), w.Body)
		}
	}
}

func TestNotBuilt(t *testing.T) {
	h := handler(fstest.MapFS{".gitkeep": {}})
	for path, want := range map[string]int{"/": 503, "/s/abc": 503, "/.gitkeep": 404, "/assets/x.js": 404} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want || (want == 503) != strings.Contains(w.Body.String(), "not built") {
			t.Errorf("%s: %d %q", path, w.Code, w.Body)
		}
	}
}
