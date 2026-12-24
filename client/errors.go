package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Failures found on this side. Check for them with errors.Is; the returned
// errors carry more detail but never a link, password or token.
var (
	// ErrInvalidArgument means that a call cannot work as given.
	ErrInvalidArgument = errors.New("invalid argument")
	// ErrInvalidLink means that a value is not a complete seal link.
	ErrInvalidLink = errors.New("this is not a complete seal link")
	// ErrOtherServer means that a link points to a server other than the
	// configured one. Nothing was sent to it.
	ErrOtherServer = errors.New("this link belongs to another server than the configured one")
	// ErrInvalidPassword means that a password is empty, too short or cannot be
	// normalized. A wrong password is an *Error with the code "wrong_password".
	ErrInvalidPassword = errors.New("unusable password")
	// ErrUnsupportedVersion means that a seal needs a newer client.
	ErrUnsupportedVersion = errors.New("this seal uses an unsupported crypto version")
	// ErrDecryptFailed means that the ciphertext does not match the keys.
	ErrDecryptFailed = errors.New("the seal cannot be decrypted, it may have been altered")
	// ErrInvalidContent means that content breaks the rules of the format.
	ErrInvalidContent = errors.New("invalid seal content")
	// ErrRedirect means that the server answered with a redirect. The client
	// follows none, because that could hand its token to someone else.
	ErrRedirect = errors.New("the server answered with a redirect, check the configured address")
	// ErrInvalidResponse means that the answer is not from the CinderSeal API.
	ErrInvalidResponse = errors.New("unexpected response, check the configured address")
	// ErrUnlockUncertain means that the answers to all attempts to unlock were
	// lost. The server may have counted one view. Calling Unlock again with the
	// same Info does not use another one.
	ErrUnlockUncertain = errors.New("the answer to the unlock request was lost, a view may have been used")
)

// Error is a refusal by the server. docs/API.md lists the codes.
type Error struct {
	Status  int    // HTTP status
	Code    string // such as "seal_unavailable"; empty if the server gave none
	Message string // English text chosen by the server
	Field   string // the rejected field, for "validation"

	RetryAfter        time.Duration // for "rate_limited"
	AttemptsRemaining *int          // for "wrong_password"
	LockedUntil       *time.Time    // for "seal_locked"
}

func (e *Error) Error() string {
	msg := e.Message
	if msg == "" {
		msg = "the server answered " + strconv.Itoa(e.Status) + " " + http.StatusText(e.Status)
	}
	if e.Code != "" {
		msg += " (" + e.Code + ")"
	}
	return msg
}

const maxRetryAfter = time.Hour

var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// responseError reads the error of a refused request. body may be anything,
// for example the HTML page of a proxy.
func (c *Client) responseError(res *http.Response, body []byte) *Error {
	var in struct {
		Error struct {
			Code, Message, Field string
			AttemptsRemaining    *int
			LockedUntil          *time.Time
		}
	}
	if json.Unmarshal(body, &in) != nil {
		in.Error.Code, in.Error.Message = "", ""
	}
	e := &Error{Status: res.StatusCode, Message: c.cleanText(in.Error.Message), Field: c.cleanText(in.Error.Field),
		AttemptsRemaining: in.Error.AttemptsRemaining, LockedUntil: in.Error.LockedUntil}
	if codePattern.MatchString(in.Error.Code) {
		e.Code = in.Error.Code
	}
	if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s > 0 {
		e.RetryAfter = time.Duration(min(s, int(maxRetryAfter/time.Second))) * time.Second
	}
	return e
}

// cleanText makes text from the server safe to log and to show.
func (c *Client) cleanText(s string) string {
	if c.token != "" {
		s = strings.ReplaceAll(s, c.token, "[token]")
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

func invalidContent(reason string) error  { return fmt.Errorf("%w: %s", ErrInvalidContent, reason) }
func invalidArgument(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidArgument, reason) }
