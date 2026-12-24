package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/kalfian/cinderseal/internal/app"
)

func hasAuthorization(r *http.Request) bool { return len(r.Header.Values("Authorization")) > 0 }

// credential reads the API token or else the session cookie. Any
// Authorization header wins, even one that cannot be valid.
func (s *Server) credential(r *http.Request) app.Credential {
	if !hasAuthorization(r) {
		return app.Credential{Secret: s.sessionToken(r)}
	}
	cred := app.Credential{Token: true}
	if values := r.Header.Values("Authorization"); len(values) == 1 {
		if scheme, secret, _ := strings.Cut(values[0], " "); strings.EqualFold(scheme, "Bearer") {
			cred.Secret = strings.TrimSpace(secret)
		}
	}
	return cred
}

// identify is app.Identify for the credential of a request.
func (s *Server) identify(r *http.Request, scope string) (app.Caller, error) {
	c, err := s.app.Identify(r.Context(), s.credential(r), scope)
	return c, s.limitMisses(s.tokenLimit, r, app.ErrInvalidToken, err)
}

// limitMisses counts an err that is miss, and beyond the limit replaces it
// with rate_limited. Everything else passes, so that a client who guesses 256
// random bits, which is hopeless anyway, cannot block others at its address.
func (s *Server) limitMisses(l *limiter, r *http.Request, miss, err error) error {
	if errors.Is(err, miss) {
		if limited := l.Take(s.clientKey(r)); limited != nil {
			return limited
		}
	}
	return err
}

func (s *Server) tokens(w http.ResponseWriter, r *http.Request, c app.Caller) error {
	list, err := s.app.Tokens(r.Context(), c.User)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"tokens": list})
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request, c app.Caller) error {
	var in app.NewAPIToken
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	key := s.passwordKey(r)
	if err := s.passwordLimit.Take(key); err != nil {
		return err
	}
	token, secret, err := s.app.CreateToken(r.Context(), c, in, func() error { return s.newTokenLimit.Take(c.ID) })
	if err != nil {
		s.refundUnchecked(key, err)
		return err
	}
	s.passwordLimit.Refund(key) // newTokenLimit has counted it
	return writeJSON(w, http.StatusCreated, obj{"token": token, "secret": secret})
}

func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request, c app.Caller) error {
	if err := s.app.RevokeToken(r.Context(), c, r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
