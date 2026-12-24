package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"
)

// Who can open a seal. Both kinds need the link and the password.
const (
	AccessLogin  = "login"  // only signed-in users of the server
	AccessPublic = "public" // everybody
)

// DefaultExpiry applies when CreateOptions.ExpiresIn is zero.
const DefaultExpiry = 24 * time.Hour

// Seal is what the server knows about one of your own seals.
type Seal struct {
	ID         string     `json:"id"`
	Label      string     `json:"label"`
	Access     string     `json:"access"` // AccessLogin or AccessPublic
	Status     string     `json:"status"` // "active" or "burned"
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	SizeBytes  int64      `json:"sizeBytes"`
	ViewCount  int        `json:"viewCount"`
	MaxViews   *int       `json:"maxViews"` // nil: no limit
	BurnedAt   *time.Time `json:"burnedAt"`
	BurnReason *string    `json:"burnReason"` // "expired", "views", "owner" or "admin"
}

// SealList holds your own seals, newest first.
type SealList struct {
	Seals      []Seal `json:"seals"`
	UsedBytes  int64  `json:"usedBytes"`
	QuotaBytes int64  `json:"quotaBytes"`
}

// Event is an entry in the history of a seal.
type Event struct {
	At     time.Time `json:"at"`
	Type   string    `json:"type"`
	Detail string    `json:"detail"`
}

// Status describes the server and the owner of the token.
type Status struct {
	Version string `json:"version"`
	User    *User  `json:"user"` // nil without a token
	Limits  Limits `json:"limits"`
}

// User is an account on the server.
type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// Limits apply to new seals.
type Limits struct {
	MaxSealBytes     int64 `json:"maxSealBytes"` // text plus files
	UserQuotaBytes   int64 `json:"userQuotaBytes"`
	MaxFiles         int   `json:"maxFiles"`
	MaxExpirySeconds int64 `json:"maxExpirySeconds"`
	MaxViews         int   `json:"maxViews"`
}

// CreateOptions change the policy of a new seal. The server enforces it; it is
// not part of the encryption.
type CreateOptions struct {
	Label     string        // up to 100 characters, not encrypted
	Access    string        // default AccessLogin
	ExpiresIn time.Duration // 5 minutes to 30 days, default DefaultExpiry
	MaxViews  int           // 1 to 100, 0 for no limit
	Password  string        // at least 8 characters, generated if empty
}

// Created is a new seal. Link and Password cannot be recovered later. Send them
// through different channels: together they open the seal.
type Created struct {
	Seal     Seal
	Link     string
	Password string
}

// Update names the changes to a seal. Nil fields stay as they are.
type Update struct {
	Label           *string
	Access          *string
	MaxViews        *int // must be above the current view count
	RemoveViewLimit bool
	ExpiresAt       *time.Time // at most 30 days after creation
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func checkID(id string) error {
	if !idPattern.MatchString(id) { // not repeated: it may be a whole link
		return invalidArgument("this is not a seal ID")
	}
	return nil
}

// clean checks a seal from the server. Its values reach logs, terminals and AI
// agents, so a hostile server must not put arbitrary text there. Only the
// label is free text.
func (c *Client) clean(s *Seal) error {
	if checkID(s.ID) != nil {
		return ErrInvalidResponse
	}
	s.Label, s.Access, s.Status = c.cleanText(s.Label), known(s.Access), known(s.Status)
	if s.BurnReason != nil {
		*s.BurnReason = known(*s.BurnReason)
	}
	return nil
}

// known passes on a single word such as "login" or "view_limit".
func known(word string) string {
	if word != "" && (len(word) > 32 || !codePattern.MatchString(word)) {
		return "unknown"
	}
	return word
}

// Status returns the limits of the server and who the token belongs to.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var s Status
	return s, c.call(ctx, http.MethodGet, "/api/status", nil, &s)
}

// Create encrypts content and stores it as a new seal.
func (c *Client) Create(ctx context.Context, content Content, o CreateOptions) (Created, error) {
	if o.Access == "" {
		o.Access = AccessLogin
	}
	if o.ExpiresIn == 0 {
		o.ExpiresIn = DefaultExpiry
	}
	if o.Password == "" {
		o.Password = GeneratePassword()
	}
	if err := checkNewPassword(o.Password); err != nil {
		return Created{}, err
	}
	if o.ExpiresIn < 0 || o.MaxViews < 0 {
		return Created{}, invalidArgument("the expiry and the view limit must not be negative")
	}
	if utf8.RuneCountInString(o.Label) > 100 {
		return Created{}, invalidArgument("the label is longer than 100 characters")
	}
	if err := checkContent(content); err != nil {
		return Created{}, err
	}

	linkKey, salt := randomBytes(keyBytes), randomBytes(saltBytes)
	openToken, encKey, err := sealKeys(linkKey, o.Password, salt)
	if err != nil {
		return Created{}, err
	}
	blob, err := encrypt(content, encKey, salt, randomBytes(ivBytes))
	if err != nil {
		return Created{}, err
	}
	meta := map[string]any{
		"cryptoVersion": cryptoVersion, "label": o.Label, "access": o.Access, "maxViews": nil,
		"expiresInSeconds": int64(o.ExpiresIn / time.Second),
		"salt":             encode(salt), "linkProofHash": encode(hash(linkProof(linkKey))), "openTokenHash": encode(hash(openToken)),
	}
	if o.MaxViews > 0 {
		meta["maxViews"] = o.MaxViews
	}
	seal, err := c.upload(ctx, meta, blob)
	if err != nil {
		return Created{}, err
	}
	return Created{Seal: seal, Link: c.base + "/s/" + seal.ID + "#" + encode(linkKey), Password: o.Password}, nil
}

func (c *Client) upload(ctx context.Context, meta map[string]any, blob []byte) (Seal, error) {
	raw, err := json.Marshal(meta)
	if err != nil {
		return Seal{}, err
	}
	// The form is built around the blob, which stays a single copy in memory.
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	if err := w.WriteField("meta", string(raw)); err != nil {
		return Seal{}, err
	}
	if _, err := w.CreateFormFile("blob", "blob"); err != nil {
		return Seal{}, err
	}
	split := form.Len()
	if err := w.Close(); err != nil {
		return Seal{}, err
	}

	ctx, progress, stop := watch(ctx, c.idleTimeout)
	defer stop()
	body := io.MultiReader(bytes.NewReader(form.Bytes()[:split]), bytes.NewReader(blob), bytes.NewReader(form.Bytes()[split:]))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/seals", progressReader{body, progress})
	if err != nil {
		return Seal{}, err
	}
	req.ContentLength = int64(form.Len() + len(blob))
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := c.send(req)
	if err != nil {
		return Seal{}, err
	}
	defer res.Body.Close()
	var out struct{ Seal Seal }
	if err := readResult(res, &out); err != nil {
		return Seal{}, err
	}
	return out.Seal, c.clean(&out.Seal)
}

// List returns your own seals, including burned ones.
func (c *Client) List(ctx context.Context) (SealList, error) {
	var l SealList
	err := c.call(ctx, http.MethodGet, "/api/seals", nil, &l)
	for i := range l.Seals {
		err = errors.Join(err, c.clean(&l.Seals[i]))
	}
	if err != nil {
		return SealList{}, err
	}
	return l, nil
}

// Get returns one of your own seals and its history.
func (c *Client) Get(ctx context.Context, id string) (Seal, []Event, error) {
	if err := checkID(id); err != nil {
		return Seal{}, nil, err
	}
	var out struct {
		Seal   Seal
		Events []Event
	}
	if err := c.call(ctx, http.MethodGet, "/api/seals/"+id, nil, &out); err != nil {
		return Seal{}, nil, err
	}
	for i := range out.Events {
		e := &out.Events[i]
		e.Type, e.Detail = known(e.Type), c.cleanText(e.Detail)
	}
	return out.Seal, out.Events, c.clean(&out.Seal)
}

// Update changes one of your own seals.
func (c *Client) Update(ctx context.Context, id string, u Update) (Seal, error) {
	if err := checkID(id); err != nil {
		return Seal{}, err
	}
	patch := map[string]any{}
	if u.Label != nil {
		patch["label"] = *u.Label
	}
	if u.Access != nil {
		patch["access"] = *u.Access
	}
	if u.ExpiresAt != nil {
		patch["expiresAt"] = u.ExpiresAt.UTC()
	}
	if u.MaxViews != nil {
		patch["maxViews"] = *u.MaxViews
	}
	if u.RemoveViewLimit {
		if u.MaxViews != nil {
			return Seal{}, invalidArgument("set a view limit or remove it, not both")
		}
		patch["maxViews"] = nil
	}
	if len(patch) == 0 {
		return Seal{}, invalidArgument("there is nothing to change")
	}
	var out struct{ Seal Seal }
	if err := c.call(ctx, http.MethodPatch, "/api/seals/"+id, patch, &out); err != nil {
		return Seal{}, err
	}
	return out.Seal, c.clean(&out.Seal)
}

// Burn deletes the content of one of your own seals for good.
func (c *Client) Burn(ctx context.Context, id string) (Seal, error) {
	if err := checkID(id); err != nil {
		return Seal{}, err
	}
	var out struct{ Seal Seal }
	if err := c.call(ctx, http.MethodPost, "/api/seals/"+id+"/burn", nil, &out); err != nil {
		return Seal{}, err
	}
	return out.Seal, c.clean(&out.Seal)
}
