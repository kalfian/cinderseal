package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io/fs"
	"net/http"
	"os"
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

// Ticket allows downloading the blob of one seal.
type Ticket struct {
	Token     string    `json:"ticket"`
	ExpiresAt time.Time `json:"ticketExpiresAt"`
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
	found := err == nil && active(s, a.now())
	hash := s.LinkProofHash
	if !found {
		hash = noHash
	}
	if !matches(linkProof, hash) || !found {
		return store.Seal{}, ErrSealUnavailable
	}
	return s, nil
}

// checkVisitor enforces login-only access. session is the raw session token.
func (a *App) checkVisitor(ctx context.Context, q store.Queries, s store.Seal, session string) error {
	if s.Access != store.AccessLogin {
		return nil
	}
	u, err := q.SessionUser(ctx, HashToken(session), a.now())
	if errors.Is(err, store.ErrNotFound) {
		return ErrLoginRequired
	}
	if err == nil && u.MustChangePassword {
		return ErrPasswordChangeRequired
	}
	return err
}

func (a *App) SealInfo(ctx context.Context, id string, linkProof []byte, session string) (SealInfo, error) {
	s, err := a.openable(ctx, a.store.Queries, id, linkProof)
	if err != nil {
		return SealInfo{}, err
	}
	info := SealInfo{Access: s.Access, CryptoVersion: s.CryptoVersion, Salt: s.Salt, SizeBytes: s.SizeBytes, ExpiresAt: s.ExpiresAt}
	err = a.checkVisitor(ctx, a.store.Queries, s, session)
	if errors.Is(err, ErrLoginRequired) || errors.Is(err, ErrPasswordChangeRequired) {
		info.LoginRequired = true
	} else if err != nil {
		return SealInfo{}, err
	}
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

// Unlock checks the password proof, counts the view and issues a ticket, all
// in one transaction, so parallel requests cannot exceed any limit.
func (a *App) Unlock(ctx context.Context, id string, linkProof, openToken []byte, session string) (t Ticket, err error) {
	var refused error // unlike an error from the transaction, it keeps the counted attempt
	err = a.store.Tx(ctx, func(q store.Queries) error {
		s, err := a.openable(ctx, q, id, linkProof)
		if err != nil {
			return err
		}
		if err := a.checkVisitor(ctx, q, s, session); err != nil {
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
		t, err = a.countView(ctx, q, s, now)
		return err
	})
	if err == nil {
		err = refused
	}
	if err != nil {
		return Ticket{}, err
	}
	return t, nil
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

func (a *App) countView(ctx context.Context, q store.Queries, s store.Seal, now time.Time) (t Ticket, err error) {
	s.ViewCount++
	s.FailedAttempts, s.LockedUntil = 0, nil
	if err := q.UpdateSeal(ctx, s); err != nil {
		return t, err
	}
	if err := q.AddSealEvent(ctx, s.ID, now, "opened", ""); err != nil {
		return t, err
	}
	if s.MaxViews != nil && s.ViewCount >= *s.MaxViews {
		if err := q.BurnSeal(ctx, s.ID, now, store.BurnViews); err != nil {
			return t, err
		}
		if err := q.AddSealEvent(ctx, s.ID, now, "burned", store.BurnViews); err != nil {
			return t, err
		}
	}
	token, hash := NewToken()
	expires := now.Add(ticketTTL).UTC().Truncate(time.Millisecond) // the precision of the database
	if expires.After(s.ExpiresAt) {
		expires = s.ExpiresAt
	}
	return Ticket{token, expires}, q.InsertTicket(ctx, hash, s.ID, now, expires)
}

// OpenBlob opens the ciphertext for the holder of a ticket.
func (a *App) OpenBlob(ctx context.Context, id, ticket, session string) (*os.File, error) {
	if err := a.checkTicket(ctx, id, ticket, session); err != nil {
		return nil, err
	}
	f, err := a.blobs.Open(id)
	if errors.Is(err, fs.ErrNotExist) {
		// Usually the seal was burned a moment ago.
		if err := a.checkTicket(ctx, id, ticket, session); err != nil {
			return nil, err
		}
	}
	return f, err
}

func (a *App) checkTicket(ctx context.Context, id, ticket, session string) error {
	now := a.now()
	s, err := a.store.TicketSeal(ctx, HashToken(ticket), id, now)
	// The expiry may have been shortened after the ticket was issued.
	if errors.Is(err, store.ErrNotFound) || err == nil && expired(s, now) {
		return ErrSealUnavailable
	}
	if err != nil {
		return err
	}
	return a.checkVisitor(ctx, a.store.Queries, s, session)
}
