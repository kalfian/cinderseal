package mcpserver

import (
	"context"
	_ "embed"
	"io"
	"net/http"
	"strings"
	"text/template"
)

//go:embed guide.md
var guideText string

var guideTemplate = template.Must(template.New("guide").Parse(guideText))

// Guide serves setup instructions for AI agents and people. It is public, and
// plain text because agents usually do not run the web app's JavaScript.
func Guide(baseURL string, registrationOpen func(context.Context) (bool, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		open, err := registrationOpen(r.Context())
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		var text strings.Builder
		if err := guideTemplate.Execute(&text, struct {
			URL              string
			RegistrationOpen bool
		}{baseURL, open}); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		// Not text/markdown, which browsers download instead of showing.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		io.WriteString(w, text.String())
	})
}

// GuideOr shows guide to whoever just opens the endpoint's address, and leaves
// everything that an MCP client sends to endpoint.
func GuideOr(guide, endpoint http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reading := r.Method == http.MethodGet || r.Method == http.MethodHead
		if reading && r.Header.Get("Authorization") == "" && !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			guide.ServeHTTP(w, r)
			return
		}
		endpoint.ServeHTTP(w, r)
	})
}
