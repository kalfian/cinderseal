// Package webui serves the embedded web build.
package webui

import (
	"bytes"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:dist
var embedded embed.FS

const notBuilt = `<!doctype html>
<html lang="en"><meta charset="utf-8"><title>CinderSeal</title>
<h1>Web app not built</h1>
<p>The API is running, but this binary was compiled without the web app. Build <code>web/</code> first, then the binary.</p>
</html>
`

// Handler serves the web build compiled into the binary.
func Handler() http.Handler {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err) // impossible: the path is a constant
	}
	return handler(dist)
}

func handler(dist fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		base := name[strings.LastIndex(name, "/")+1:]
		hashed := strings.HasPrefix(name, "assets/")
		if name != "" && !strings.HasPrefix(base, ".") {
			if body, err := fs.ReadFile(dist, name); err == nil {
				cache := "no-cache"
				if hashed {
					cache = "public, max-age=31536000, immutable"
				}
				serve(w, r, name, body, cache)
				return
			}
		}
		// Client routes have no file extension, so anything that has one is a
		// missing file, not a page.
		if hashed || strings.Contains(base, ".") {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		index, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(notBuilt))
			return
		}
		serve(w, r, "index.html", index, "no-cache")
	})
}

func serve(w http.ResponseWriter, r *http.Request, name string, body []byte, cache string) {
	ctype := mime.TypeByExtension(path.Ext(name))
	switch path.Ext(name) { // do not depend on the host's MIME tables
	case ".webmanifest":
		ctype = "application/manifest+json"
	case ".woff2":
		ctype = "font/woff2"
	case ".ico":
		ctype = "image/x-icon"
	case ".txt":
		ctype = "text/plain; charset=utf-8"
	case "":
		ctype = "application/octet-stream"
	}
	if ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
}
