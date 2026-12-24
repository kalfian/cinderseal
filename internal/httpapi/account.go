package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

const (
	maxFiles             = 10
	maxExpirySeconds     = 30 * 24 * 60 * 60
	defaultExpirySeconds = 24 * 60 * 60
	maxViews             = 100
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

// sessionUser returns the signed-in user, who may still have to change the
// password, or ErrUnauthorized.
func (s *Server) sessionUser(r *http.Request) (app.User, error) {
	token := s.sessionToken(r)
	if token == "" {
		return app.User{}, app.ErrUnauthorized
	}
	return s.app.SessionUser(r.Context(), token)
}

// activeUser returns the signed-in user, or ErrUnauthorized, or
// ErrPasswordChangeRequired.
func (s *Server) activeUser(r *http.Request) (app.User, error) {
	u, err := s.sessionUser(r)
	if err == nil && u.MustChangePassword {
		return app.User{}, app.ErrPasswordChangeRequired
	}
	return u, err
}

// user requires a signed-in user without a pending password change.
func (s *Server) user(h userHandler) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := s.activeUser(r)
		if err != nil {
			return err
		}
		return h(w, r, u)
	}
}

// admin is user for administrators only.
func (s *Server) admin(h userHandler) handlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request, u app.User) error {
		if !u.IsAdmin() {
			return app.ErrForbidden
		}
		return h(w, r, u)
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
	u, err := s.sessionUser(r)
	if err == nil {
		user = &u
	} else if !errors.Is(err, app.ErrUnauthorized) {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{
		"setupRequired":    setupRequired,
		"registrationOpen": set.RegistrationOpen,
		"version":          s.version,
		"user":             user,
		"limits": obj{
			"maxSealBytes": set.MaxSealBytes, "userQuotaBytes": set.UserQuotaBytes, "maxFiles": maxFiles,
			"maxExpirySeconds": maxExpirySeconds, "defaultExpirySeconds": defaultExpirySeconds, "maxViews": maxViews,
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
	ip := s.clientKey(r)
	name := strings.ToLower(in.Username)
	pair := ip + " " + name[:min(len(name), 33)] // longer names never exist; keep keys small
	if err := s.loginByIP.Take(ip); err != nil {
		return err
	}
	if err := s.loginByIPUser.Take(pair); err != nil {
		s.loginByIP.Refund(ip)
		return err
	}
	res, err := s.app.Login(r.Context(), in.Username, in.Password)
	if err != nil {
		if !errors.Is(err, app.ErrInvalidCredentials) {
			s.loginByIP.Refund(ip)
			s.loginByIPUser.Refund(pair)
		}
		return err
	}
	s.loginByIP.Refund(ip)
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
	u, err := s.sessionUser(r) // also with a pending password change
	if err != nil {
		return err
	}
	var in struct{ CurrentPassword, NewPassword string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	key := s.clientKey(r) + " " + u.ID
	if err := s.passwordLimit.Take(key); err != nil {
		return err
	}
	res, err := s.app.ChangePassword(r.Context(), u.ID, in.CurrentPassword, in.NewPassword)
	if err != nil {
		if !errors.Is(err, app.ErrWrongPassword) {
			s.passwordLimit.Refund(key)
		}
		return err
	}
	s.passwordLimit.Reset(key)
	return s.signedIn(w, r, http.StatusOK, res)
}
