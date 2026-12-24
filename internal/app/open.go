package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io/fs"
	"net/http"
	"time"

	"github.com/kalfian/cinderseal/internal/store"
)

const (
	ticketTTL   = 15 * time.Minute
	lockTime    = 15 * time.Minute
	maxAttempts = 10
)

// SealInfo is what a visitor with the link learns before unlocking.
type SealInfo struct {
	Access         string     `json:"access"`
	LoginRequired  bool       `json:"loginRequired"`
	CryptoVersion  int        `json:"cryptoVersion"`
	Salt           []byte     `json:"-"`
	SizeBytes      int64      `json:"sizeBytes"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	ViewsRemaining *int64     `json:"viewsRemaining"`
	LockedUntil    *time.Time `json:"lockedUntil"`
}

// noHash replaces the hashes of unknown seals, so they take the same path.
var noHash = make([]byte, sha256.Size)

func matches(secret, hash []byte) bool {
	got := sha256.Sum256(secret)
	return subtle.ConstantTimeCompare(got[:], hash) == 1
}

// openable finds an active seal for a visitor who has the link. Every other
// case is the same ErrSealUnavailable.
func (a *App) openable(ctx context.Context, q store.Queries, id string, linkProof []byte) (store.Seal, error) {
	s, err := q.SealByID(ctx, id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return s, err
	}
	found := err == nil && active(s, a.now()) && !s.OwnerDisabled
	hash := s.LinkProofHash
	if !found {
		hash = noHash
	}
	if !matches(linkProof, hash) || !found {
		return store.Seal{}, ErrSealUnavailable
	}
	return s, nil
}

// visitor is what a credential allows someone who has the link.
type visitor struct {
	token     *store.APIToken // nil without one
	loginOnly error           // why login-only seals stay closed, or nil
}

// visitor fails for an invalid API token, even if the seal needs none. Call it
// before looking at the seal, so that the error says nothing about the seal.
func (a *App) visitor(ctx context.Context, q store.Queries, cred Credential) (v visitor, err error) {
	if cred.Token {
		t, _, err := a.tokenUser(ctx, q, cred.Secret)
		if err != nil {
			return v, err
		}
		return visitor{&t, checkScope(t, ScopeSealsOpen)}, nil
	}
	if cred.Secret == "" {
		return visitor{loginOnly: ErrLoginRequired}, nil
	}
	u, err := q.SessionUser(ctx, HashToken(cred.Secret), a.now())
	if errors.Is(err, store.ErrNotFound) {
		return visitor{loginOnly: ErrLoginRequired}, nil
	}
	if err == nil && u.MustChangePassword {
		v.loginOnly = ErrPasswordChangeRequired
	}
	return v, err
}

func (v visitor) check(s store.Seal) error {
	if s.Access == store.AccessLogin {
		return v.loginOnly
	}
	return nil
}

// visited records the use of the visitor's API token after a transaction.
func (a *App) visited(ctx context.Context, v visitor) {
	if v.token != nil {
		a.tokenUsed(ctx, *v.token)
	}
}

func (a *App) SealInfo(ctx context.Context, id string, linkProof []byte, cred Credential) (SealInfo, error) {
	v, err := a.visitor(ctx, a.store.Queries, cred)
	if err != nil {
		return SealInfo{}, err
	}
	a.visited(ctx, v)
	s, err := a.openable(ctx, a.store.Queries, id, linkProof)
	if err != nil {
		return SealInfo{}, err
	}
	info := SealInfo{Access: s.Access, CryptoVersion: s.CryptoVersion, Salt: s.Salt, SizeBytes: s.SizeBytes, ExpiresAt: s.ExpiresAt,
		LoginRequired: v.check(s) != nil}
	if s.MaxViews != nil {
		left := *s.MaxViews - s.ViewCount
		info.ViewsRemaining = &left
	}
	if locked(s, a.now()) {
		info.LockedUntil = s.LockedUntil
	}
	return info, nil
}

func locked(s store.Seal, now time.Time) bool {
	return s.LockedUntil != nil && now.Before(*s.LockedUntil)
}

// Unlock checks the password proof, counts the view and makes the ticket of the
// client valid, all in one transaction, so parallel requests cannot exceed any
// limit. A client whose ticket is valid already repeats a request because the
// answer was lost: it gets the same answer without using another view.
func (a *App) Unlock(ctx context.Context, id string, linkProof, openToken []byte, ticket string, cred Credential) (expires time.Time, err error) {
	var refused error // unlike an error from the transaction, it keeps the counted attempt
	var v visitor
	err = a.store.Tx(ctx, func(q store.Queries) error {
		if v, err = a.visitor(ctx, q, cred); err != nil {
			return err
		}
		// The proofs may be gone with the last view, but the ticket alone
		// already gives access to the blob. Without a valid ticket for this
		// seal, the request is treated like any other.
		if expires, err = a.checkTicket(ctx, q, id, ticket, v); !errors.Is(err, ErrSealUnavailable) {
			return err
		}
		s, err := a.openable(ctx, q, id, linkProof)
		if err != nil {
			return err
		}
		if err := v.check(s); err != nil {
			return err
		}
		now := a.now()
		if locked(s, now) {
			return &Error{Status: http.StatusLocked, Code: "seal_locked", Message: "This seal is locked after too many wrong passwords.",
				Details: map[string]any{"lockedUntil": s.LockedUntil}}
		}
		if !matches(openToken, s.OpenTokenHash) {
			refused, err = a.countFailure(ctx, q, s, now)
			return err
		}
		expires, err = a.countView(ctx, q, s, ticket, now)
		return err
	})
	a.visited(ctx, v)
	if err == nil {
		err = refused
	}
	if err != nil {
		return time.Time{}, err
	}
	return expires, nil
}

func (a *App) countFailure(ctx context.Context, q store.Queries, s store.Seal, now time.Time) (refused, err error) {
	s.FailedAttempts++
	refused = &Error{Status: ErrWrongPassword.Status, Code: ErrWrongPassword.Code, Message: "The password is wrong.",
		Details: map[string]any{"attemptsRemaining": maxAttempts - s.FailedAttempts}}
	s.LockedUntil = nil
	if s.FailedAttempts >= maxAttempts {
		until := now.Add(lockTime)
		s.FailedAttempts, s.LockedUntil = 0, &until
		if err := q.AddSealEvent(ctx, s.ID, now, "locked", ""); err != nil {
			return nil, err
		}
	}
	return refused, q.UpdateSeal(ctx, s)
}

func (a *App) countView(ctx context.Context, q store.Queries, s store.Seal, ticket string, now time.Time) (expires time.Time, err error) {
	s.ViewCount++
	s.FailedAttempts, s.LockedUntil = 0, nil
	if err := q.UpdateSeal(ctx, s); err != nil {
		return expires, err
	}
	if err := q.AddSealEvent(ctx, s.ID, now, "opened", ""); err != nil {
		return expires, err
	}
	if s.MaxViews != nil && s.ViewCount >= *s.MaxViews {
		if err := q.BurnSeal(ctx, s.ID, now, store.BurnViews); err != nil {
			return expires, err
		}
		if err := q.AddSealEvent(ctx, s.ID, now, "burned", store.BurnViews); err != nil {
			return expires, err
		}
	}
	expires = now.Add(ticketTTL).UTC().Truncate(time.Millisecond) // the precision of the database
	if expires.After(s.ExpiresAt) {
		expires = s.ExpiresAt
	}
	err = q.InsertTicket(ctx, HashToken(ticket), s.ID, now, expires)
	if errors.Is(err, store.ErrNotFound) {
		err = ErrTicketUsed
	}
	return expires, err
}

// OpenBlob opens the ciphertext for the holder of a ticket. Close the download
// when done.
func (a *App) OpenBlob(ctx context.Context, id, ticket string, cred Credential) (d *Download, err error) {
	v, err := a.visitor(ctx, a.store.Queries, cred)
	if err != nil {
		return nil, err
	}
	a.visited(ctx, v)
	// Before the check: a burn that commits after it must find the download.
	d = a.downloads.start(id)
	defer func() {
		if err != nil {
			d.Close()
			d = nil
		}
	}()
	if _, err := a.checkTicket(ctx, a.store.Queries, id, ticket, v); err != nil {
		return d, err
	}
	d.File, err = a.blobs.Open(id)
	if errors.Is(err, fs.ErrNotExist) {
		// Usually the seal was burned a moment ago.
		if _, err := a.checkTicket(ctx, a.store.Queries, id, ticket, v); err != nil {
			return d, err
		}
	}
	return d, err
}

// checkTicket returns when a valid ticket for this seal expires, or
// ErrSealUnavailable for any other.
func (a *App) checkTicket(ctx context.Context, q store.Queries, id, ticket string, v visitor) (time.Time, error) {
	now := a.now()
	s, expires, err := q.TicketSeal(ctx, HashToken(ticket), id, now)
	// The expiry may have been shortened after the ticket was issued.
	if errors.Is(err, store.ErrNotFound) || err == nil && (expired(s, now) || s.OwnerDisabled) {
		return time.Time{}, ErrSealUnavailable
	}
	if err != nil {
		return time.Time{}, err
	}
	return expires, v.check(s)
}
