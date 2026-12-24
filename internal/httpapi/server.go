// Package httpapi maps HTTP to the app: routes, sessions, rate limits and
// security headers. docs/API.md is the contract.
package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
	"github.com/kalfian/cinderseal/internal/config"
)

const csp = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' data:; " +
	"font-src 'self'; connect-src 'self'; worker-src 'self'; manifest-src 'self'; base-uri 'none'; " +
	"form-action 'self'; frame-ancestors 'none'"

type Options struct {
	App     *app.App
	Config  config.Config
	Web     http.Handler // serves everything outside /api
	Version string
	Log     *slog.Logger
}

type Server struct {
	app     *app.App
	cfg     config.Config
	version string
	log     *slog.Logger
	mux     *http.ServeMux
	csrf    *http.CrossOriginProtection

	proxyWarning sync.Once

	loginByIP       *limiter
	loginByIPUser   *limiter
	loginBySite     *limiter
	loginDone       *limiter
	setupLimit      *limiter
	registerLimit   *limiter
	passwordLimit   *limiter
	unfinishedLimit *limiter
	openLimit       *limiter
	missLimit       *limiter
	tokenLimit      *limiter
	newTokenLimit   *limiter
	changeLimit     *limiter
	burnLimit       *limiter

	uploads   *gate
	downloads *gate
	stall     time.Duration // tests use a short one
}

func New(o Options) (*Server, error) {
	now := o.App.Now
	s := &Server{
		app: o.App, cfg: o.Config, version: o.Version, log: o.Log,
		mux:  http.NewServeMux(),
		csrf: http.NewCrossOriginProtection(),

		loginByIP:       newLimiter(50, 15*time.Minute, now),
		loginByIPUser:   newLimiter(10, 15*time.Minute, now),
		loginBySite:     newLimiter(500, 15*time.Minute, now), // IPv6 only
		loginDone:       newLimiter(30, 15*time.Minute, now),  // successful ones
		setupLimit:      newLimiter(10, 15*time.Minute, now),
		registerLimit:   newLimiter(10, time.Hour, now),
		passwordLimit:   newLimiter(10, 15*time.Minute, now),
		unfinishedLimit: newLimiter(10, 15*time.Minute, now), // uploads
		// Opening a seal takes three requests, and an office may share one address.
		openLimit:  newLimiter(900, 15*time.Minute, now),
		missLimit:  newLimiter(60, 15*time.Minute, now), // unknown seals and wrong link proofs
		tokenLimit: newLimiter(60, 15*time.Minute, now), // invalid API tokens
		// These three count per user.
		newTokenLimit: newLimiter(30, time.Hour, now),
		changeLimit:   newLimiter(300, time.Hour, now),
		burnLimit:     newLimiter(300, time.Hour, now),

		uploads:   newGate(maxUploadsPerClient),
		downloads: newGate(maxDownloadsPerClient),
		stall:     stallTimeout,
	}
	// Without Sec-Fetch-Site the check compares Origin with Host, which a
	// proxy may rewrite. The public origin is always ours.
	if err := s.csrf.AddTrustedOrigin(o.Config.BaseURL); err != nil {
		return nil, err
	}
	s.routes()
	s.mux.Handle("/", o.Web)
	return s, nil
}

func (s *Server) routes() {
	// Also catches wrong methods on known paths.
	notFound := s.wrap(func(http.ResponseWriter, *http.Request) error { return app.ErrNotFound })
	s.mux.Handle("/api", notFound)
	s.mux.Handle("/api/", notFound)

	s.handleTokens("GET /api/status", s.status)
	s.handle("POST /api/setup", s.setup)
	s.handle("POST /api/register", s.register)
	s.handle("POST /api/login", s.login)
	s.handle("POST /api/logout", s.logout)
	s.handle("POST /api/account/password", s.changePassword)

	s.handle("GET /api/tokens", s.user(s.tokens))
	s.handle("POST /api/tokens", s.user(s.createToken))
	s.handle("DELETE /api/tokens/{id}", s.user(s.revokeToken))

	s.handleTokens("GET /api/seals", s.scoped(app.ScopeSealsRead, s.seals))
	s.handleTokens("POST /api/seals", s.scoped(app.ScopeSealsWrite, s.createSeal))
	s.handleTokens("GET /api/seals/{id}", s.scoped(app.ScopeSealsRead, s.seal))
	s.handleTokens("PATCH /api/seals/{id}", s.scoped(app.ScopeSealsWrite, s.updateSeal))
	s.handleTokens("POST /api/seals/{id}/burn", s.scoped(app.ScopeSealsWrite, s.burnSeal))

	s.handleTokens("POST /api/open/{id}/info", s.openInfo)
	s.handleTokens("POST /api/open/{id}/unlock", s.unlock)
	s.handleTokens("GET /api/open/{id}/blob", s.openBlob)

	s.handle("GET /api/admin/users", s.admin(s.adminUsers))
	s.handle("POST /api/admin/users", s.admin(s.adminCreateUser))
	s.handle("POST /api/admin/users/{id}/reroll", s.admin(s.adminReroll))
	s.handle("PATCH /api/admin/users/{id}", s.admin(s.adminUpdateUser))
	s.handle("DELETE /api/admin/users/{id}", s.admin(s.adminDeleteUser))
	s.handle("GET /api/admin/seals", s.admin(s.adminSeals))
	s.handle("PATCH /api/admin/seals/{id}", s.admin(s.adminUpdateSeal))
	s.handle("POST /api/admin/seals/{id}/burn", s.admin(s.adminBurnSeal))
	s.handle("GET /api/admin/settings", s.admin(s.adminSettings))
	s.handle("PATCH /api/admin/settings", s.admin(s.adminUpdateSettings))
	s.handle("GET /api/admin/audit", s.admin(s.adminAudit))
}

// HandleMCP serves the MCP endpoint, which authenticates by itself, and the
// public instructions for agents.
func (s *Server) HandleMCP(h, guide http.Handler) {
	s.mux.Handle("GET /llms.txt", guide)
	s.mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
	// MCP clients look here for OAuth, which is not offered. The web app would
	// answer with its start page.
	s.mux.HandleFunc("/.well-known/", http.NotFound)
}

// handlerFunc is an HTTP handler whose error becomes the error response.
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

// callerHandler also gets the user of the session or API token.
type callerHandler func(w http.ResponseWriter, r *http.Request, c app.Caller) error

// handle adds a route that refuses API tokens.
func (s *Server) handle(pattern string, h handlerFunc) {
	s.handleTokens(pattern, func(w http.ResponseWriter, r *http.Request) error {
		if hasAuthorization(r) {
			return app.ErrTokenNotAllowed
		}
		return h(w, r)
	})
}

// handleTokens adds a route that accepts API tokens. h must check them, with
// scoped or identify or in the app.
func (s *Server) handleTokens(pattern string, h handlerFunc) { s.mux.Handle(pattern, s.wrap(h)) }

func (s *Server) wrap(h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			s.writeError(w, r, err)
		}
	})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", csp)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if s.cfg.HTTPS() {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		h.Set("Cache-Control", "no-store")
	}
	s.warnAboutProxy(r)
	if err := s.csrf.Check(r); err != nil {
		e := *app.ErrForbidden
		e.Message = "Cross-origin request rejected."
		s.writeError(w, r, &e)
		return
	}
	s.mux.ServeHTTP(w, r)
}

// HTTPServer returns a server with timeouts for small requests. Handlers that
// move blobs call startTransfer.
func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(s.log.Handler(), slog.LevelWarn),
	}
}
