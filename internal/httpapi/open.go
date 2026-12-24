package httpapi

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

const secretBytes = 32 // linkProof, openToken and ticket

// limitOpen runs fn under the rate limits for visitors. Misses, which
// are unknown seals, wrong link proofs and invalid API tokens, have much lower
// limits of their own.
func (s *Server) limitOpen(r *http.Request, fn func() error) error {
	if err := s.openLimit.Take(s.clientKey(r)); err != nil {
		return err
	}
	err := s.limitMisses(s.missLimit, r, app.ErrSealUnavailable, fn())
	return s.limitMisses(s.tokenLimit, r, app.ErrInvalidToken, err)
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
		info, err = s.app.SealInfo(r.Context(), r.PathValue("id"), proof, s.credential(r))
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
	var in struct{ LinkProof, OpenToken, Ticket string }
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
	if _, err := decodeSecret("ticket", in.Ticket); err != nil {
		return err
	}
	var expires time.Time
	err = s.limitOpen(r, func() (err error) {
		expires, err = s.app.Unlock(r.Context(), r.PathValue("id"), proof, token, in.Ticket, s.credential(r))
		return err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"ticketExpiresAt": expires})
}

func (s *Server) openBlob(w http.ResponseWriter, r *http.Request) error {
	var blob *app.Download
	err := s.limitOpen(r, func() (err error) {
		blob, err = s.app.OpenBlob(r.Context(), r.PathValue("id"), r.Header.Get("X-Seal-Ticket"), s.credential(r))
		return err
	})
	if err != nil {
		return err
	}
	defer blob.Close()
	leave, err := s.downloads.enter(s.clientKey(r))
	if err != nil {
		return err
	}
	defer leave()
	info, err := blob.Stat()
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", `attachment; filename="seal.bin"`)
	h.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	// The status is sent, so an error can only cut the connection, which the
	// server does when the body is shorter than announced.
	s.startTransfer(w).send(w, blob, blob.Cut)
	return nil
}
