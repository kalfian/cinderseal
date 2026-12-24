package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kalfian/cinderseal/internal/store"
)

const (
	ScopeSealsRead  = "seals:read"
	ScopeSealsWrite = "seals:write"
	ScopeSealsOpen  = "seals:open"

	tokenPrefix      = "cs_"
	maxTokens        = 20
	maxTokenName     = 60
	maxTokenDays     = 365
	lastUsedAccuracy = time.Minute
)

var allScopes = []string{ScopeSealsRead, ScopeSealsWrite, ScopeSealsOpen}

// Credential is what a request identifies its user with: the secret of an API
// token if Token is set, otherwise that of a session. The zero value is an
// anonymous visitor.
type Credential struct {
	Token  bool
	Secret string
}

// Caller is the user of a request together with the proof, so that it can be
// checked again in a later transaction.
type Caller struct {
	User
	cred  Credential
	scope string
}

// Identify returns the user of a session or of an API token that has the
// scope; an empty scope accepts any valid token. A session user may still have
// to change the password.
func (a *App) Identify(ctx context.Context, cred Credential, scope string) (Caller, error) {
	if !cred.Token {
		u, err := a.SessionUser(ctx, cred.Secret)
		return Caller{u, cred, scope}, err
	}
	t, u, err := a.tokenUser(ctx, a.store.Queries, cred.Secret)
	if err != nil {
		return Caller{}, err
	}
	a.tokenUsed(ctx, t)
	return Caller{publicUser(u), cred, scope}, checkScope(t, scope)
}

func (a *App) tokenUser(ctx context.Context, q store.Queries, secret string) (store.APIToken, store.User, error) {
	random, ok := strings.CutPrefix(secret, tokenPrefix)
	if ok {
		_, ok = DecodeKey(random, 32)
	}
	if !ok {
		return store.APIToken{}, store.User{}, ErrInvalidToken
	}
	t, u, err := q.TokenUser(ctx, HashToken(secret), a.now())
	if errors.Is(err, store.ErrNotFound) {
		err = ErrInvalidToken
	}
	return t, u, err
}

func checkScope(t store.APIToken, scope string) error {
	if scope != "" && !slices.Contains(t.Scopes, scope) {
		return ErrInsufficientScope
	}
	return nil
}

// tokenUsed updates the time of last use about once a minute. It must not run
// inside a transaction, and never fails a request.
func (a *App) tokenUsed(ctx context.Context, t store.APIToken) {
	now := a.now()
	limit := now.Add(-lastUsedAccuracy)
	if t.LastUsedAt != nil && t.LastUsedAt.After(limit) {
		return
	}
	if err := a.store.TokenUsed(ctx, t.ID, now, limit); err != nil && ctx.Err() == nil {
		a.log.Error("recording the use of an API token failed", "err", err)
	}
}

// Every change repeats the check of the request inside its transaction, with
// one of the functions below. A request is let in before its body is read, and
// the sender decides how long that takes. By then the session or token may have
// ended, or the account may have changed.

// recheck accepts the session or API token of c.
func (a *App) recheck(ctx context.Context, q store.Queries, c Caller) error {
	if c.cred.Token {
		t, _, err := a.tokenUser(ctx, q, c.cred.Secret)
		if err != nil {
			return err
		}
		return checkScope(t, c.scope)
	}
	_, err := a.recheckSession(ctx, q, c)
	return err
}

// recheckSession accepts only a session, of a user without a pending password
// change.
func (a *App) recheckSession(ctx context.Context, q store.Queries, c Caller) (store.User, error) {
	u, err := a.sessionUser(ctx, q, c.cred)
	if err == nil && u.MustChangePassword {
		err = ErrPasswordChangeRequired
	}
	return u, err
}

func (a *App) sessionUser(ctx context.Context, q store.Queries, cred Credential) (store.User, error) {
	if cred.Token {
		return store.User{}, ErrTokenNotAllowed
	}
	u, err := q.SessionUser(ctx, HashToken(cred.Secret), a.now())
	if errors.Is(err, store.ErrNotFound) {
		err = ErrUnauthorized
	}
	return u, err
}

// APIToken is the owner's view of a token.
type APIToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

func apiToken(t store.APIToken) APIToken {
	return APIToken{t.ID, t.Name, t.Scopes, t.CreatedAt, t.ExpiresAt, t.LastUsedAt}
}

type NewAPIToken struct {
	Name          string
	Scopes        []string
	ExpiresInDays Optional[int64]

	// A token outlives the session, so a session alone must not create one.
	CurrentPassword string
}

func (n NewAPIToken) token(now time.Time) (t store.APIToken, err error) {
	t = store.APIToken{ID: NewID(), Name: strings.TrimSpace(n.Name), CreatedAt: now.UTC().Truncate(time.Millisecond)}
	if l := utf8.RuneCountInString(t.Name); l < 1 || l > maxTokenName {
		return t, Invalid("name", "Use 1 to 60 characters.")
	}
	for _, s := range n.Scopes {
		if !slices.Contains(allScopes, s) {
			return t, Invalid("scopes", "Unknown scope.")
		}
	}
	for _, s := range allScopes { // a fixed order without duplicates
		if slices.Contains(n.Scopes, s) {
			t.Scopes = append(t.Scopes, s)
		}
	}
	if len(t.Scopes) == 0 {
		return t, Invalid("scopes", "Choose at least one scope.")
	}
	if n.CurrentPassword == "" {
		return t, Invalid("currentPassword", "Enter your account password.")
	}
	days := n.ExpiresInDays
	if !days.Set || days.Value != nil && (*days.Value < 1 || *days.Value > maxTokenDays) {
		return t, Invalid("expiresInDays", "The expiry must be 1 to 365 days, or null for none.")
	}
	if days.Value != nil {
		expires := t.CreatedAt.Add(time.Duration(*days.Value) * 24 * time.Hour)
		t.ExpiresAt = &expires
	}
	return t, nil
}

// CreateToken returns a new token and its secret, which is not stored. allow is
// asked last and can refuse.
func (a *App) CreateToken(ctx context.Context, owner Caller, n NewAPIToken, allow func() error) (APIToken, string, error) {
	t, err := n.token(a.now())
	if err != nil {
		return APIToken{}, "", err
	}
	if err := a.CheckPassword(ctx, owner, n.CurrentPassword); err != nil {
		return APIToken{}, "", err
	}
	t.UserID = owner.ID
	random, _ := NewToken()
	secret := tokenPrefix + random
	err = a.store.Tx(ctx, func(q store.Queries) error {
		if _, err := a.recheckSession(ctx, q, owner); err != nil {
			return err
		}
		list, err := q.TokensOf(ctx, owner.ID, a.now())
		if err != nil {
			return err
		}
		if len(list) >= maxTokens {
			return ErrTokenLimit
		}
		if err := allow(); err != nil {
			return err
		}
		if err := q.InsertToken(ctx, t, HashToken(secret)); err != nil {
			return err
		}
		return a.audit(ctx, q, owner.Username, "token_created", owner.Username, t.Name)
	})
	if err != nil {
		return APIToken{}, "", err
	}
	return apiToken(t), secret, nil
}

func (a *App) Tokens(ctx context.Context, owner User) ([]APIToken, error) {
	list, err := a.store.TokensOf(ctx, owner.ID, a.now())
	out := make([]APIToken, len(list))
	for i, t := range list {
		out[i] = apiToken(t)
	}
	return out, err
}

func (a *App) RevokeToken(ctx context.Context, owner Caller, id string) error {
	return a.store.Tx(ctx, func(q store.Queries) error {
		if _, err := a.recheckSession(ctx, q, owner); err != nil {
			return err
		}
		name, err := q.DeleteToken(ctx, owner.ID, id)
		if err != nil {
			return appErr(err)
		}
		return a.audit(ctx, q, owner.Username, "token_revoked", owner.Username, name)
	})
}
