package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuide(t *testing.T) {
	open := false
	guide := Guide("https://seal.example.com", func(context.Context) (bool, error) { return open, nil })
	endpoint := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	get := func(method string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/mcp", nil)
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		GuideOr(guide, endpoint).ServeHTTP(w, r)
		return w
	}

	w := get("GET", "Accept", "text/html, */*")
	body := w.Body.String()
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	for _, want := range []string{"https://seal.example.com/mcp", "https://seal.example.com/account/api", "cinderseal login https://seal.example.com\n", "cs_YOUR_TOKEN"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, "{{") || strings.Contains(body, "/register") {
		t.Error("unfilled template or closed registration mentioned")
	}
	open = true
	if !strings.Contains(get("GET").Body.String(), "https://seal.example.com/register") {
		t.Error("open registration not mentioned")
	}

	// Everything an MCP client sends goes to the endpoint.
	for _, w := range []*httptest.ResponseRecorder{get("POST"), get("DELETE"), get("GET", "Accept", "text/event-stream"), get("GET", "Authorization", "Bearer x")} {
		if w.Code != http.StatusTeapot {
			t.Error("the guide answered an MCP client")
		}
	}
}

// Every tool must be in the guide, and the local ones must not be offered for
// the endpoint of the server.
func TestGuideNamesAllTools(t *testing.T) {
	remote, local, _ := strings.Cut(guideText, "## B. Local MCP server")
	remote = remote[strings.Index(remote, "## A."):]
	for _, name := range []string{"list_seals", "get_seal", "update_seal", "burn_seal"} {
		if !strings.Contains(remote, name) {
			t.Errorf("%s is missing", name)
		}
	}
	for _, name := range []string{"create_seal", "inspect_seal", "open_seal"} {
		if !strings.Contains(local, name) || strings.Contains(remote, name) {
			t.Errorf("%s is described in the wrong place", name)
		}
	}
}
