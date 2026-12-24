package httpapi

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"

	"github.com/kalfian/cinderseal/internal/app"
)

// multipartOverhead is room for everything in the body except the blob.
const multipartOverhead = maxJSONBytes + 8<<10

func (s *Server) seals(w http.ResponseWriter, r *http.Request, c app.Caller) error {
	list, err := s.app.Seals(r.Context(), c.User)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) seal(w http.ResponseWriter, r *http.Request, c app.Caller) error {
	seal, events, err := s.app.Seal(r.Context(), c.User, r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"seal": seal, "events": events})
}

func (s *Server) updateSeal(w http.ResponseWriter, r *http.Request, c app.Caller) error {
	var in app.SealPatch
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	seal, err := s.app.UpdateSeal(r.Context(), c, r.PathValue("id"), in, func() error { return s.changeLimit.Take(c.ID) })
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"seal": seal})
}

func (s *Server) burnSeal(w http.ResponseWriter, r *http.Request, c app.Caller) error {
	// Counted apart from other changes, so that those never prevent a burn.
	seal, err := s.app.BurnSeal(r.Context(), c, r.PathValue("id"), func() error { return s.burnLimit.Take(c.ID) })
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"seal": seal})
}

func (s *Server) createSeal(w http.ResponseWriter, r *http.Request, c app.Caller) error {
	maxBlob, err := s.app.CheckUpload(r.Context(), c, max(0, r.ContentLength-multipartOverhead))
	if err != nil {
		return err
	}
	body := &uploadBody{ReadCloser: r.Body}
	r.Body = http.MaxBytesReader(w, body, maxBlob+multipartOverhead)
	form, err := r.MultipartReader()
	if err != nil {
		return app.BadRequest("Send a multipart form.")
	}
	part, err := nextPart(form, "meta")
	if err != nil {
		return err
	}
	var meta app.SealMeta
	if err := decodeJSON(http.MaxBytesReader(w, part, maxJSONBytes), &meta); err != nil {
		return err
	}
	// Slots are few, so a request gets one only now. Until here, the short
	// deadline for small requests applies.
	leave, err := s.uploads.enter(s.clientKey(r))
	if err != nil {
		return err
	}
	defer leave()
	up, err := s.app.StartUpload(c, meta, maxBlob)
	if err != nil {
		return err
	}
	defer up.Close()
	// Counted until it succeeds: otherwise a user could hold slots all the time
	// with uploads that never finish.
	if err := s.unfinishedLimit.Take(c.ID); err != nil {
		return err
	}
	if err := body.start(s.startTransfer(w)); err != nil {
		return err
	}
	if part, err = nextPart(form, "blob"); err != nil {
		return err
	}
	body.blob = true
	seal, err := up.Finish(r.Context(), &lastPart{form, part})
	if err != nil {
		return err
	}
	s.unfinishedLimit.Refund(c.ID)
	return writeJSON(w, http.StatusCreated, obj{"seal": seal})
}

func nextPart(form *multipart.Reader, name string) (*multipart.Part, error) {
	part, err := form.NextRawPart()
	if err != nil {
		return nil, uploadErr(err)
	}
	if part.FormName() != name {
		return nil, uploadErr(nil)
	}
	return part, nil
}

// uploadErr turns a failure to read the body into a client error.
func uploadErr(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return app.ErrTooLarge
	}
	if e, ok := errors.AsType[*app.Error](err); ok {
		return e
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return app.ErrUploadTooSlow
	}
	return app.BadRequest(`The upload must have exactly the parts "meta" and "blob", in this order.`)
}

// lastPart reads a part and fails at its end unless the form ends there too,
// so an incomplete or malformed upload never counts as a complete blob.
type lastPart struct {
	form *multipart.Reader
	part *multipart.Part
}

func (l *lastPart) Read(p []byte) (int, error) {
	n, err := l.part.Read(p)
	if err == nil {
		return n, nil
	}
	if err == io.EOF {
		// Not errors.Is: a body cut off here gives a wrapped io.EOF.
		if _, err = l.form.NextRawPart(); err == io.EOF {
			return n, io.EOF
		}
	}
	return n, uploadErr(err)
}
