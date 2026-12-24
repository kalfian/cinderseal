package httpapi

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/kalfian/cinderseal/internal/app"
)

const secretBytes = 32 // linkProof and openToken

// limitOpen runs fn under the rate limits for visitors. Failing to name an
// existing seal with its link counts against a much lower limit.
func (s *Server) limitOpen(r *http.Request, fn func() error) error {
	key := s.clientKey(r)
	if err := s.openLimit.Take(key); err != nil {
		return err
	}
	if err := s.missLimit.Take(key); err != nil {
		return err
	}
	err := fn()
	if !errors.Is(err, app.ErrSealUnavailable) {
		s.missLimit.Refund(key)
	}
	return err
}

func decodeSecret(field, v string) ([]byte, error) {
	b, ok := app.DecodeKey(v, secretBytes)
	if !ok {
		return nil, app.Invalid(field, "The value must be 32 bytes in unpadded base64url.")
	}
	return b, nil
}

func (s *Server) openInfo(w http.ResponseWriter, r *http.Request) error {
	var in struct{ LinkProof string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	proof, err := decodeSecret("linkProof", in.LinkProof)
	if err != nil {
		return err
	}
	var info app.SealInfo
	err = s.limitOpen(r, func() (err error) {
		info, err = s.app.SealInfo(r.Context(), r.PathValue("id"), proof, s.sessionToken(r))
		return err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		app.SealInfo
		Salt string `json:"salt"`
	}{info, base64.RawURLEncoding.EncodeToString(info.Salt)})
}

func (s *Server) unlock(w http.ResponseWriter, r *http.Request) error {
	var in struct{ LinkProof, OpenToken string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	proof, err := decodeSecret("linkProof", in.LinkProof)
	if err != nil {
		return err
	}
	token, err := decodeSecret("openToken", in.OpenToken)
	if err != nil {
		return err
	}
	var ticket app.Ticket
	err = s.limitOpen(r, func() (err error) {
		ticket, err = s.app.Unlock(r.Context(), r.PathValue("id"), proof, token, s.sessionToken(r))
		return err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, ticket)
}

func (s *Server) openBlob(w http.ResponseWriter, r *http.Request) error {
	var blob io.ReadCloser
	var size int64
	err := s.limitOpen(r, func() error {
		f, err := s.app.OpenBlob(r.Context(), r.PathValue("id"), r.Header.Get("X-Seal-Ticket"), s.sessionToken(r))
		if err != nil {
			return err
		}
		blob = f
		info, err := f.Stat()
		if err != nil {
			return errors.Join(err, f.Close())
		}
		size = info.Size()
		return nil
	})
	if err != nil {
		return err
	}
	defer blob.Close()
	if err := allowSlowTransfer(w); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", `attachment; filename="seal.bin"`)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	// The status is sent, so an error can only cut the connection, which the
	// server does when the body is shorter than announced.
	io.Copy(w, blob)
	return nil
}
