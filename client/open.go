package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// link holds the parts of a seal link. Structs that users may print point to
// it, because fmt shows nested pointers as addresses.
type link struct {
	id  string
	key []byte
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
	return &link{id, key}, nil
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
	ticket       string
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
	out.link, out.salt = l, out.Salt
	return &out.Info, nil
}

// Unlock uses one view of an inspected seal. A seal that Info.Usable reports as
// unusable is refused without a request, and a wrong password uses no view but
// counts as an attempt.
func (c *Client) Unlock(ctx context.Context, info *Info, password string) (*Unlocked, error) {
	if err := info.Usable(); err != nil {
		return nil, err
	}
	salt, _ := decode(info.salt, saltBytes)
	openToken, encKey, err := sealKeys(info.link.key, password, salt)
	if err != nil {
		return nil, err
	}
	var out struct {
		Ticket          string
		TicketExpiresAt time.Time
	}
	err = c.call(ctx, http.MethodPost, info.link.path("unlock"),
		map[string]string{"linkProof": encode(linkProof(info.link.key)), "openToken": encode(openToken)}, &out)
	if err == nil && out.Ticket == "" {
		err = ErrInvalidResponse
	}
	if e, ok := errors.AsType[*Error](err); ok && e.Status < 500 || errors.Is(err, ErrRedirect) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnlockUncertain, err)
	}
	return &Unlocked{ExpiresAt: out.TicketExpiresAt, c: c,
		s: &unlockedSecrets{link: info.link, ticket: out.Ticket, encKey: encKey, salt: salt, size: info.SizeBytes}}, nil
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
		if ctx.Err() != nil || attempt == downloadAttempts || !worthRetrying(err) {
			return Content{}, err
		}
		wait := delay
		if e, ok := errors.AsType[*Error](err); ok {
			wait = max(wait, e.RetryAfter)
		}
		if time.Now().Add(wait).After(u.ExpiresAt) {
			return Content{}, err
		}
		select {
		case <-ctx.Done():
			return Content{}, err
		case <-time.After(wait):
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
// allow another download when this one fails.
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
