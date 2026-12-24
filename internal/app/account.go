package app

import (
	"context"
	"crypto/subtle"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kalfian/cinderseal/internal/store"
)

// User is the public view of an account.
type User struct {
	ID                 string `json:"id"`
	Username           string `json:"username"`
	Role               string `json:"role"`
	MustChangePassword bool   `json:"mustChangePassword"`
}

func (u User) IsAdmin() bool { return u.Role == store.RoleAdmin }

func publicUser(u store.User) User {
	return User{ID: u.ID, Username: u.Username, Role: u.Role, MustChangePassword: u.MustChangePassword}
}

// SignIn is a new session. Token goes into the cookie and nowhere else.
type SignIn struct {
	User      User
	Token     string
	ExpiresAt time.Time
}

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,31}$`)

func cleanUsername(s string) (string, error) {
	s = strings.ToLower(s)
	if !usernameRe.MatchString(s) {
		return "", Invalid("username", "Use 3 to 32 characters: letters, digits, dot, underscore or hyphen, starting with a letter or digit.")
	}
	return s, nil
}

func checkPassword(field, s string) error {
	if n := utf8.RuneCountInString(s); n < 8 || n > 256 {
		return Invalid(field, "Use 8 to 256 characters.")
	}
	return nil
}

// startSession creates a session inside a transaction. A session opened with a
// temporary password ends when that password expires.
func (a *App) startSession(ctx context.Context, q store.Queries, u store.User) (SignIn, error) {
	now := a.now()
	expires := now.Add(sessionTTL)
	if u.TempPasswordExpiresAt != nil && u.TempPasswordExpiresAt.Before(expires) {
		expires = *u.TempPasswordExpiresAt
	}
	if err := q.DeleteOldSessions(ctx, u.ID, maxSessions-1); err != nil {
		return SignIn{}, err
	}
	token, hash := NewToken()
	return SignIn{User: publicUser(u), Token: token, ExpiresAt: expires}, q.InsertSession(ctx, hash, u.ID, now, expires)
}

// SessionUser returns the user of a session token, or ErrUnauthorized.
func (a *App) SessionUser(ctx context.Context, token string) (User, error) {
	u, err := a.store.SessionUser(ctx, HashToken(token), a.now())
	if errors.Is(err, store.ErrNotFound) {
		return User{}, ErrUnauthorized
	}
	return publicUser(u), err
}

func (a *App) Logout(ctx context.Context, token string) error {
	return a.store.DeleteSession(ctx, HashToken(token))
}

// NewSetupToken replaces the setup token and returns it, or returns "" when
// users exist. The token lives in memory only, so a restart makes a new one.
func (a *App) NewSetupToken(ctx context.Context) (string, error) {
	required, err := a.SetupRequired(ctx)
	if err != nil || !required {
		return "", err
	}
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	var token string
	token, a.setupHash = NewToken()
	return token, nil
}

func (a *App) SetupRequired(ctx context.Context) (bool, error) {
	n, err := a.store.CountUsers(ctx)
	return n == 0, err
}

func (a *App) setupTokenValid(token string) bool {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	return a.setupHash != nil && subtle.ConstantTimeCompare(HashToken(token), a.setupHash) == 1
}

// Setup creates the first admin.
func (a *App) Setup(ctx context.Context, token, username, password string) (SignIn, error) {
	required, err := a.SetupRequired(ctx)
	if err != nil {
		return SignIn{}, err
	}
	if !required {
		return SignIn{}, ErrSetupDone
	}
	if !a.setupTokenValid(token) {
		return SignIn{}, ErrInvalidSetupToken
	}
	return a.signUp(ctx, username, password, store.RoleAdmin, "setup_completed", func(q store.Queries) error {
		n, err := q.CountUsers(ctx)
		if err == nil && n > 0 {
			return ErrSetupDone
		}
		return err
	})
}

// Register creates a regular account while registration is open.
func (a *App) Register(ctx context.Context, username, password string) (SignIn, error) {
	open := func(q store.Queries) error {
		s, err := q.Settings(ctx)
		if err == nil && !s.RegistrationOpen {
			return ErrRegistrationClosed
		}
		return err
	}
	if err := open(a.store.Queries); err != nil {
		return SignIn{}, err
	}
	return a.signUp(ctx, username, password, store.RoleUser, "user_registered", open)
}

// signUp creates an account and signs it in. allowed runs in the transaction.
func (a *App) signUp(ctx context.Context, username, password, role, action string, allowed func(store.Queries) error) (in SignIn, err error) {
	if username, err = cleanUsername(username); err != nil {
		return in, err
	}
	if err = checkPassword("password", password); err != nil {
		return in, err
	}
	hash, err := a.hasher.hash(ctx, password)
	if err != nil {
		return in, err
	}
	now := a.now()
	u := store.User{ID: NewID(), Username: username, PasswordHash: hash, Role: role, CreatedAt: now, LastLoginAt: &now}
	err = a.store.Tx(ctx, func(q store.Queries) error {
		if err := allowed(q); err != nil {
			return err
		}
		if err := insertUser(ctx, q, u); err != nil {
			return err
		}
		if err := a.audit(ctx, q, username, action, username, ""); err != nil {
			return err
		}
		in, err = a.startSession(ctx, q, u)
		return err
	})
	return in, err
}

func insertUser(ctx context.Context, q store.Queries, u store.User) error {
	_, err := q.UserByName(ctx, u.Username)
	if err == nil {
		return ErrUsernameTaken
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return q.InsertUser(ctx, u)
}

func (a *App) Login(ctx context.Context, username, password string) (in SignIn, err error) {
	u, err := a.store.UserByName(ctx, strings.ToLower(username))
	known := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return in, err
	}
	if !known {
		u.PasswordHash = a.dummyHash
	}
	ok, err := a.hasher.verify(ctx, password, u.PasswordHash)
	if err != nil {
		return in, err
	}
	if !ok || !known {
		return in, ErrInvalidCredentials
	}
	err = a.store.Tx(ctx, func(q store.Queries) error {
		// The account may have changed while the password was being checked.
		cur, err := q.UserByID(ctx, u.ID)
		if errors.Is(err, store.ErrNotFound) || err == nil && (cur.Disabled || cur.PasswordHash != u.PasswordHash) {
			return ErrInvalidCredentials
		}
		if err != nil {
			return err
		}
		now := a.now()
		if cur.TempPasswordExpiresAt != nil && !now.Before(*cur.TempPasswordExpiresAt) {
			return ErrTempExpired
		}
		cur.LastLoginAt = &now
		if err := q.UpdateUser(ctx, cur); err != nil {
			return err
		}
		in, err = a.startSession(ctx, q, cur)
		return err
	})
	return in, err
}

// CheckPassword confirms that the user is at the keyboard, for actions that a
// stolen session alone must not allow.
func (a *App) CheckPassword(ctx context.Context, c Caller, password string) error {
	u, err := a.sessionUser(ctx, a.store.Queries, c.cred)
	if err != nil {
		return err
	}
	ok, err := a.hasher.verify(ctx, password, u.PasswordHash)
	if err == nil && !ok {
		err = ErrWrongPassword
	}
	return err
}

// ChangePassword ends all sessions of the user, revokes their API tokens and
// starts a new session. Validation errors come before any slow hashing.
func (a *App) ChangePassword(ctx context.Context, c Caller, current, next string) (in SignIn, err error) {
	if err := checkPassword("newPassword", next); err != nil {
		return in, err
	}
	if next == current {
		return in, Invalid("newPassword", "Choose a password different from the current one.")
	}
	if err := a.CheckPassword(ctx, c, current); err != nil {
		return in, err
	}
	hash, err := a.hasher.hash(ctx, next)
	if err != nil {
		return in, err
	}
	err = a.store.Tx(ctx, func(q store.Queries) error {
		// Also ended by a reroll, a change elsewhere or disabling meanwhile.
		cur, err := a.sessionUser(ctx, q, c.cred)
		if err != nil {
			return err
		}
		cur.PasswordHash, cur.MustChangePassword, cur.TempPasswordExpiresAt = hash, false, nil
		if err := q.UpdateUser(ctx, cur); err != nil {
			return err
		}
		if err := q.DeleteUserTokens(ctx, cur.ID); err != nil {
			return err
		}
		if err := q.DeleteUserSessions(ctx, cur.ID); err != nil {
			return err
		}
		in, err = a.startSession(ctx, q, cur)
		return err
	})
	return in, err
}
