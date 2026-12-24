package httpapi

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

const (
	maxFiles             = 10
	defaultExpirySeconds = 24 * 60 * 60
)

func (s *Server) cookieName() string {
	if s.cfg.HTTPS() {
		return "__Host-cinderseal_session"
	}
	return "cinderseal_session"
}

func (s *Server) sessionToken(r *http.Request) string {
	c, err := r.Cookie(s.cookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cfg.HTTPS(), SameSite: http.SameSiteStrictMode,
	})
}

// signedIn sets the session cookie, ends the session it replaces and responds
// with the user.
func (s *Server) signedIn(w http.ResponseWriter, r *http.Request, status int, in app.SignIn) error {
	if old := s.sessionToken(r); old != "" {
		if err := s.app.Logout(r.Context(), old); err != nil {
			return err
		}
	}
	s.setCookie(w, in.Token, max(1, int(in.ExpiresAt.Sub(s.app.Now())/time.Second)))
	return writeJSON(w, status, obj{"user": in.User})
}

// scoped requires a session, or an API token with the scope, of a user without
// a pending password change.
func (s *Server) scoped(scope string, h callerHandler) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		c, err := s.identify(r, scope)
		if err != nil {
			return err
		}
		if c.MustChangePassword {
			return app.ErrPasswordChangeRequired
		}
		return h(w, r, c)
	}
}

// user is scoped for routes that handle has closed to API tokens.
func (s *Server) user(h callerHandler) handlerFunc { return s.scoped("", h) }

// admin is user for administrators only.
func (s *Server) admin(h callerHandler) handlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request, c app.Caller) error {
		if !c.IsAdmin() {
			return app.ErrForbidden
		}
		return h(w, r, c)
	})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) error {
	setupRequired, err := s.app.SetupRequired(r.Context())
	if err != nil {
		return err
	}
	set, err := s.app.Settings(r.Context())
	if err != nil {
		return err
	}
	var user *app.User
	c, err := s.identify(r, "")
	if err == nil {
		user = &c.User
	} else if !errors.Is(err, app.ErrUnauthorized) {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{
		"baseUrl":          s.cfg.BaseURL,
		"setupRequired":    setupRequired,
		"registrationOpen": set.RegistrationOpen,
		"version":          s.version,
		"user":             user,
		"limits": obj{
			"maxSealBytes": set.MaxSealBytes, "userQuotaBytes": set.UserQuotaBytes, "maxFiles": maxFiles,
			"maxExpirySeconds": int(app.MaxExpiry.Seconds()), "defaultExpirySeconds": defaultExpirySeconds, "maxViews": app.MaxViews,
		},
	})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Token, Username, Password string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	key := s.clientKey(r)
	if err := s.setupLimit.Take(key); err != nil {
		return err
	}
	res, err := s.app.Setup(r.Context(), in.Token, in.Username, in.Password)
	if err != nil {
		if !errors.Is(err, app.ErrInvalidSetupToken) {
			s.setupLimit.Refund(key)
		}
		return err
	}
	return s.signedIn(w, r, http.StatusCreated, res)
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Username, Password string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	key := s.clientKey(r)
	if err := s.registerLimit.Take(key); err != nil {
		return err
	}
	res, err := s.app.Register(r.Context(), in.Username, in.Password)
	if err != nil {
		var e *app.Error
		if errors.As(err, &e) && e.Code == "validation" {
			s.registerLimit.Refund(key)
		}
		return err
	}
	return s.signedIn(w, r, http.StatusCreated, res)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Username, Password string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	// There is no limit per username alone: it would let anyone lock a user out.
	ip := clientIP(r, s.cfg.TrustedProxies)
	name := strings.ToLower(in.Username)
	pair := limitKey(ip, 64) + " " + name[:min(len(name), 33)] // longer names never exist; keep keys small
	failure := []attempt{{s.loginByIP, limitKey(ip, 64)}, {s.loginByIPUser, pair}}
	if ip.Is6() { // many get a whole /48, which is 65536 times a /64
		failure = append(failure, attempt{s.loginBySite, limitKey(ip, 48)})
	}
	success := []attempt{{s.loginDone, pair}}
	if err := takeAll(slices.Concat(failure, success)); err != nil {
		return err
	}
	res, err := s.app.Login(r.Context(), in.Username, in.Password)
	if err != nil {
		refundAll(success)
		if !errors.Is(err, app.ErrInvalidCredentials) {
			refundAll(failure)
		}
		return err
	}
	refundAll(failure)
	s.loginByIPUser.Reset(pair)
	return s.signedIn(w, r, http.StatusOK, res)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if token := s.sessionToken(r); token != "" {
		if err := s.app.Logout(r.Context(), token); err != nil {
			return err
		}
	}
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) error {
	u, err := s.identify(r, "") // also with a pending password change
	if err != nil {
		return err
	}
	var in struct{ CurrentPassword, NewPassword string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	key := s.passwordKey(r)
	if err := s.passwordLimit.Take(key); err != nil {
		return err
	}
	res, err := s.app.ChangePassword(r.Context(), u, in.CurrentPassword, in.NewPassword)
	if err != nil {
		s.refundUnchecked(key, err)
		return err
	}
	return s.signedIn(w, r, http.StatusOK, res)
}

// refundUnchecked gives back an attempt that failed before the password was
// looked at. All others count, because checking one is slow on purpose. A 429
// comes from a busy server before the check, or from a limit after a success.
func (s *Server) refundUnchecked(key string, err error) {
	if e, ok := errors.AsType[*app.Error](err); ok && (e.Status == http.StatusUnprocessableEntity || e.Status == http.StatusTooManyRequests) {
		s.passwordLimit.Refund(key)
	}
}

// passwordKey counts guesses of the current password per session. A stolen
// session gets no more of them from other addresses, and cannot use up those
// of the owner, who must be able to change the password. A new session needs
// the password.
func (s *Server) passwordKey(r *http.Request) string {
	sum := sha256.Sum256([]byte(s.credential(r).Secret))
	return string(sum[:])
}
