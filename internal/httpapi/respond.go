package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"

	"github.com/kalfian/cinderseal/internal/app"
)

const maxJSONBytes = 16 << 10

type obj = map[string]any

func writeJSON(w http.ResponseWriter, status int, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
	return nil
}

// readJSON decodes a request body strictly: one value, no unknown fields.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	return decodeJSON(http.MaxBytesReader(w, r.Body, maxJSONBytes), v)
}

func decodeJSON(body io.Reader, v any) error {
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if _, err = dec.Token(); err == io.EOF {
			return nil
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return app.ErrTooLarge
	}
	return app.BadRequest("The request body is not valid JSON for this endpoint.")
}

// writeError sends err to the client. Anything but an *app.Error is a bug or
// an outage: it is logged and hidden.
func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var e *app.Error
	if !errors.As(err, &e) {
		if r.Context().Err() == nil {
			// The pattern, not the path: paths can hold seal IDs.
			s.log.Error("request failed", "route", r.Pattern, "err", err)
		}
		e = &app.Error{Status: http.StatusInternalServerError, Code: "internal", Message: "Something went wrong on the server."}
	}
	body := obj{}
	for k, v := range e.Details {
		body[k] = v
	}
	body["code"], body["message"] = e.Code, e.Message
	if e.Field != "" {
		body["field"] = e.Field
	}
	if e.Status == http.StatusTooManyRequests {
		seconds := max(1, int(math.Ceil(e.RetryAfter.Seconds())))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
	}
	writeJSON(w, e.Status, obj{"error": body})
}
