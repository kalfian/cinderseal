package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kalfian/cinderseal/client"
)

const remoteInstructions = `This CinderSeal endpoint manages the user's existing seals: it lists, shows, changes and burns them.
It cannot create or open seals, because CinderSeal is end-to-end encrypted and the server must never see contents, links or passwords.
For that, the user can run the local MCP server with "cinderseal mcp". Never send secrets, links or seal passwords here.`

const maxRemoteBody = 64 << 10

type managerKey struct{}

// Remote returns the MCP endpoint of the server itself. It offers only the
// tools of AddSealTools. Every call goes through api with the caller's API
// token, so scopes and limits are the same as for direct requests.
func Remote(api http.Handler, baseURL, version string, log *slog.Logger) http.Handler {
	// Created per request, because a stateless server has no other way to know the user.
	server := func(r *http.Request) *mcp.Server {
		s := mcp.NewServer(&mcp.Implementation{Name: "cinderseal", Title: "CinderSeal", Version: version},
			&mcp.ServerOptions{Instructions: remoteInstructions, Logger: log, Capabilities: &mcp.ServerCapabilities{}})
		manager := r.Context().Value(managerKey{}).(SealManager)
		AddSealTools(s, func(context.Context, *mcp.CallToolRequest) (SealManager, error) { return manager, nil })
		return s
	}
	handler := mcp.NewStreamableHTTPHandler(server, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, Logger: log,
		// It refuses requests from a reverse proxy on the same machine. DNS
		// rebinding gains nothing here, because a token is always required.
		DisableLocalhostProtection: true,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRemoteBody)
		c, err := remoteClient(api, baseURL, r)
		if err == nil {
			_, err = c.Status(r.Context())
		}
		if err != nil {
			refuse(w, err)
			return
		}
		handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), managerKey{}, SealManager(c))))
	})
}

var errNoToken = errors.New("send an API token as \"Authorization: Bearer cs_...\"")

func remoteClient(api http.Handler, baseURL string, r *http.Request) (*client.Client, error) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || len(r.Header.Values("Authorization")) != 1 {
		return nil, errNoToken
	}
	transport := inProcess{api, r.RemoteAddr, r.Header.Values("X-Forwarded-For")}
	c, err := client.New(baseURL, client.WithToken(strings.TrimSpace(token)), client.WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		return nil, errNoToken
	}
	return c, nil
}

func refuse(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "internal error"
	if e, ok := errors.AsType[*client.Error](err); ok && e.Status < 500 {
		status, message = e.Status, e.Error()
		if e.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(e.RetryAfter/time.Second)))
		}
	} else if errors.Is(err, errNoToken) {
		status, message = http.StatusUnauthorized, err.Error()
	}
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	http.Error(w, message, status)
}

// inProcess hands requests to a handler without a network. It passes on the
// caller's address, which the rate limits need.
type inProcess struct {
	handler      http.Handler
	remoteAddr   string
	forwardedFor []string
}

func (t inProcess) RoundTrip(r *http.Request) (*http.Response, error) {
	in := r.Clone(r.Context())
	in.RemoteAddr = t.remoteAddr
	in.RequestURI = r.URL.RequestURI()
	in.Host = r.URL.Host
	if in.Body == nil {
		in.Body = http.NoBody
	}
	defer in.Body.Close()
	if len(t.forwardedFor) > 0 {
		in.Header["X-Forwarded-For"] = t.forwardedFor
	}
	w := &memoryResponse{header: http.Header{}, status: http.StatusOK}
	t.handler.ServeHTTP(w, in)
	return &http.Response{Status: http.StatusText(w.status), StatusCode: w.status, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: w.header, Body: io.NopCloser(&w.body), ContentLength: int64(w.body.Len()), Request: r}, nil
}

type memoryResponse struct {
	header http.Header
	status int
	wrote  bool
	body   bytes.Buffer
}

func (w *memoryResponse) Header() http.Header { return w.header }

func (w *memoryResponse) WriteHeader(status int) {
	if !w.wrote {
		w.status, w.wrote = status, true
	}
}

func (w *memoryResponse) Write(p []byte) (int, error) {
	w.wrote = true
	return w.body.Write(p)
}
