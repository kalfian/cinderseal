package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// link holds the parts of a seal link. Structs that users may print point to
// it, because fmt shows nested pointers as addresses.
type link struct {
	id     string
	key    []byte
	ticket string // chosen for one view, so that Unlock can repeat a request
	// uncertain is set once an answer was lost, so the ticket may have opened the seal.
	uncertain atomic.Bool
}

func (c *Client) parseLink(raw string) (*link, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil { // its text repeats the link
		return nil, ErrInvalidLink
	}
	id, isSeal := strings.CutPrefix(u.Path, "/s/")
	key, isKey := decode(u.Fragment, keyBytes)
	if u.Host == "" || u.User != nil || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.RawFragment != "" ||
		!isSeal || !isKey || checkID(id) != nil {
		return nil, ErrInvalidLink
	}
	if origin(u) != c.base {
		return nil, ErrOtherServer
	}
	return &link{id: id, key: key, ticket: encode(randomBytes(ticketBytes))}, nil
}

func (l *link) path(action string) string { return "/api/open/" + l.id + "/" + action }

// Info is what the holder of a link learns without using a view.
type Info struct {
	Access         string     `json:"access"`
	LoginRequired  bool       `json:"loginRequired"` // the seal needs a token that may open it
	CryptoVersion  int        `json:"cryptoVersion"`
	SizeBytes      int64      `json:"sizeBytes"` // of the ciphertext
	ExpiresAt      time.Time  `json:"expiresAt"`
	ViewsRemaining *int       `json:"viewsRemaining"` // nil: no limit
	LockedUntil    *time.Time `json:"lockedUntil"`

	link *link
	salt string
}

// Usable returns the reason why Unlock would fail whatever the password is, or
// nil.
func (i *Info) Usable() error {
	switch {
	case i.link == nil:
		return invalidArgument("the info must come from Inspect")
	case i.CryptoVersion != cryptoVersion:
		return ErrUnsupportedVersion
	case i.LoginRequired:
		return &Error{Status: http.StatusUnauthorized, Code: "login_required", Message: "This seal can only be opened with a login."}
	case i.LockedUntil != nil && time.Now().Before(*i.LockedUntil):
		return &Error{Status: http.StatusLocked, Code: "seal_locked", Message: "This seal is locked after too many wrong passwords.",
			LockedUntil: i.LockedUntil}
	case i.SizeBytes < ivBytes+tagBytes || i.SizeBytes > maxBlobBytes:
		return ErrInvalidResponse
	}
	if _, ok := decode(i.salt, saltBytes); !ok {
		return ErrInvalidResponse
	}
	return nil
}

// Unlocked is a seal whose view has been used. Download works until ExpiresAt,
// as often as needed.
type Unlocked struct {
	ExpiresAt time.Time

	c *Client
	s *unlockedSecrets
}

type unlockedSecrets struct {
	*link
	encKey, salt []byte
	size         int64
}

// Inspect looks up a seal by its link. It uses no view.
func (c *Client) Inspect(ctx context.Context, sealLink string) (*Info, error) {
	l, err := c.parseLink(sealLink)
	if err != nil {
		return nil, err
	}
	var out struct {
		Info
		Salt string
	}
	if err := c.call(ctx, http.MethodPost, l.path("info"), map[string]string{"linkProof": encode(linkProof(l.key))}, &out); err != nil {
		return nil, err
	}
	out.link, out.salt, out.Access = l, out.Salt, known(out.Access)
	return &out.Info, nil
}

const (
	ticketBytes    = 32
	unlockAttempts = 3
)

// Unlock uses one view of an inspected seal. A seal that Info.Usable reports as
// unusable is refused without a request, and a wrong password uses no view but
// counts as an attempt.
//
// An Info stands for one view: Unlock repeats a request whose answer was lost,
// and calling it again with the same Info uses no further view while the first
// one is valid, usually for 15 minutes. Inspect again to use another view.
// After ErrUnlockUncertain, keep the Info until it is clear what happened.
func (c *Client) Unlock(ctx context.Context, info *Info, password string) (*Unlocked, error) {
	if err := info.Usable(); err != nil {
		return nil, err
	}
	salt, _ := decode(info.salt, saltBytes)
	openToken, encKey, err := sealKeys(info.link.key, password, salt)
	if err != nil {
		return nil, err
	}
	expires, err := c.requestUnlock(ctx, info.link, openToken)
	if err != nil {
		return nil, err
	}
	return &Unlocked{ExpiresAt: expires, c: c,
		s: &unlockedSecrets{link: info.link, encKey: encKey, salt: salt, size: info.SizeBytes}}, nil
}

func (c *Client) requestUnlock(ctx context.Context, l *link, openToken []byte) (time.Time, error) {
	in := map[string]string{"linkProof": encode(linkProof(l.key)), "openToken": encode(openToken), "ticket": l.ticket}
	delay := c.retryDelay
	for attempt := 1; ; attempt++ {
		var out struct{ TicketExpiresAt time.Time }
		err := c.call(ctx, http.MethodPost, l.path("unlock"), in, &out)
		if err == nil && out.TicketExpiresAt.IsZero() {
			err = ErrInvalidResponse
		}
		if err == nil {
			return out.TicketExpiresAt, nil
		}
		e, answered := errors.AsType[*Error](err)
		refused := answered && e.Status < 500 || errors.Is(err, ErrRedirect)
		// With a valid ticket the server would not have given these answers.
		// Others, such as a missing login, say nothing about an earlier attempt.
		final := answered && (e.Code == "wrong_password" || e.Code == "seal_locked" || e.Code == "seal_unavailable")
		if final || refused && !l.uncertain.Load() {
			return time.Time{}, err
		}
		l.uncertain.Store(true)
		if refused || attempt == unlockAttempts || !worthRetrying(err) || !sleep(ctx, delay) {
			return time.Time{}, fmt.Errorf("%w: %w", ErrUnlockUncertain, err)
		}
		delay *= 2
	}
}

// sleep reports whether ctx is still alive afterwards.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

const downloadAttempts = 4

// Download fetches and decrypts the content. It retries dropped connections
// and can be called again after a failure; neither uses another view.
func (u *Unlocked) Download(ctx context.Context) (Content, error) {
	delay := u.c.retryDelay
	for attempt := 1; ; attempt++ {
		blob, err := u.fetch(ctx)
		if err == nil {
			return decrypt(blob, u.s.encKey, u.s.salt)
		}
		if attempt == downloadAttempts || !worthRetrying(err) {
			return Content{}, err
		}
		wait := delay
		if e, ok := errors.AsType[*Error](err); ok {
			wait = max(wait, e.RetryAfter)
		}
		if time.Now().Add(wait).After(u.ExpiresAt) || !sleep(ctx, wait) {
			return Content{}, err
		}
		delay *= 2
	}
}

func worthRetrying(err error) bool {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Status >= 500 || e.Status == http.StatusTooManyRequests
	}
	return !errors.Is(err, ErrRedirect) && !errors.Is(err, ErrInvalidResponse)
}

func (u *Unlocked) fetch(ctx context.Context) ([]byte, error) {
	ctx, progress, stop := watch(ctx, u.c.idleTimeout)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.c.base+u.s.path("blob"), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Seal-Ticket", u.s.ticket)
	res, err := u.c.send(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.ContentLength > u.s.size {
		return nil, ErrInvalidResponse
	}
	blob := make([]byte, u.s.size)
	body := progressReader{res.Body, progress}
	if _, err := io.ReadFull(body, blob); err != nil {
		return nil, connectionError(ctx, err)
	}
	// Any further byte means that this is not the announced blob.
	if n, _ := io.ReadFull(body, make([]byte, 1)); n > 0 {
		return nil, ErrInvalidResponse
	}
	return blob, nil
}

// Open inspects, unlocks and downloads a seal in one step. It uses one view. If
// the content must not be lost, use Inspect, Unlock and Unlocked.Download: they
// can be repeated when they fail.
func (c *Client) Open(ctx context.Context, sealLink, password string) (Content, error) {
	info, err := c.Inspect(ctx, sealLink)
	if err != nil {
		return Content{}, err
	}
	u, err := c.Unlock(ctx, info, password)
	if err != nil {
		return Content{}, err
	}
	return u.Download(ctx)
}
