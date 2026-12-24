package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kalfian/cinderseal/client"
)

const remoteInstructions = `This CinderSeal endpoint manages the user's existing seals: it lists, shows, changes and burns them.
It cannot create or open seals, because CinderSeal is end-to-end encrypted and the server must never see contents, links or passwords.
For that, the user can run the local MCP server with "cinderseal mcp". Never send secrets, links or seal passwords here.`

const (
	maxRemoteBody  = 64 << 10
	maxRemoteCalls = 8 // at once for each user
)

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
		s.AddReceivingMiddleware(guard(log))
		AddSealTools(s, func(context.Context, *mcp.CallToolRequest) (SealManager, error) { return manager, nil })
		return s
	}
	handler := mcp.NewStreamableHTTPHandler(server, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, Logger: log,
		// It refuses requests from a reverse proxy on the same machine. DNS
		// rebinding gains nothing here, because a token is always required.
		DisableLocalhostProtection: true,
	})
	calls := callLimit{running: map[string]int{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := remoteClient(api, baseURL, r)
		var status client.Status
		if err == nil {
			status, err = c.Status(r.Context())
		}
		if err == nil && status.User == nil {
			err = errNoToken
		}
		if err != nil {
			refuse(w, err)
			return
		}
		if !calls.enter(status.User.ID) {
			w.Header().Set("Retry-After", "10")
			http.Error(w, "too many requests at once", http.StatusTooManyRequests)
			return
		}
		defer calls.leave(status.User.ID)

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRemoteBody))
		if err != nil {
			code := http.StatusBadRequest
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				code = http.StatusRequestEntityTooLarge
			}
			http.Error(w, "cannot read the request", code)
			return
		}
		// The SDK runs all calls of a batch at once and keeps every answer in
		// memory. Current protocol versions have no batches.
		if bytes.HasPrefix(bytes.TrimLeft(body, " \t\r\n"), []byte("[")) {
			http.Error(w, "batches are not supported", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), managerKey{}, SealManager(c))))
	})
}

// guard refuses streams that would stay open without ever carrying anything,
// and keeps a panic from ending the process: the SDK runs calls in goroutines
// of its own, where net/http does not recover.
func guard(log *slog.Logger) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (res mcp.Result, err error) {
			if method == "subscriptions/listen" {
				return nil, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "this server sends no notifications"}
			}
			defer func() {
				if p := recover(); p != nil {
					log.Error("panic in an MCP call", "method", method, "panic", p, "stack", string(debug.Stack()))
					res, err = nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "internal error"}
				}
			}()
			return next(ctx, method, req)
		}
	}
}

// callLimit bounds how many requests of each user run at once.
type callLimit struct {
	mu      sync.Mutex
	running map[string]int
}

func (l *callLimit) enter(user string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running[user] >= maxRemoteCalls {
		return false
	}
	l.running[user]++
	return true
}

func (l *callLimit) leave(user string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running[user]--; l.running[user] == 0 {
		delete(l.running, user)
	}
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
