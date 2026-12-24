// Package app holds the business rules.
package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/kalfian/cinderseal/internal/store"
)

const (
	sessionTTL      = 7 * 24 * time.Hour
	tempPasswordTTL = 72 * time.Hour
	auditRetention  = 90 * 24 * time.Hour
	cleanupInterval = time.Minute
)

// BlobRemover deletes the ciphertext file of a seal. Removing a file that does
// not exist is not an error.
type BlobRemover interface {
	Remove(sealID string) error
}

// Options are the dependencies of App. The zero value is ready for production
// except for Blobs.
type Options struct {
	Now   func() time.Time
	Log   *slog.Logger
	Blobs BlobRemover // nil: there are no files to remove
	Argon ArgonParams // tests use cheap ones
}

type App struct {
	store  *store.Store
	now    func() time.Time
	log    *slog.Logger
	blobs  BlobRemover
	hasher *hasher
	// dummyHash is verified for unknown usernames, so they take as long as
	// known ones.
	dummyHash string

	setupMu   sync.Mutex
	setupHash []byte // hash of the setup token, nil when there is none
}

func New(st *store.Store, o Options) (*App, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Argon == (ArgonParams{}) {
		o.Argon = defaultArgon
	}
	a := &App{store: st, now: o.Now, log: o.Log, blobs: o.Blobs, hasher: newHasher(o.Argon)}
	var err error
	a.dummyHash, err = a.hasher.hash(context.Background(), "")
	return a, err
}

// Now is the app's clock.
func (a *App) Now() time.Time { return a.now() }

// CLIActor is the audit actor for commands. It cannot be a username.
const CLIActor = "(cli)"

func (a *App) audit(ctx context.Context, q store.Queries, actor, action, target, detail string) error {
	return q.AddAudit(ctx, store.AuditEntry{At: a.now(), Actor: actor, Action: action, Target: target, Detail: detail})
}

// removeBlobs deletes files after the rows pointing at them are gone. Failures
// are only logged: the cleanup job removes orphaned files.
func (a *App) removeBlobs(sealIDs []string) {
	if a.blobs == nil {
		return
	}
	for _, id := range sealIDs {
		if err := a.blobs.Remove(id); err != nil {
			a.log.Error("removing a blob failed; cleanup will retry", "err", err)
		}
	}
}

// Cleanup deletes data that is past its retention time.
func (a *App) Cleanup(ctx context.Context) error {
	now := a.now()
	return errors.Join(
		a.store.DeleteExpiredSessions(ctx, now),
		a.store.DeleteAuditBefore(ctx, now.Add(-auditRetention)),
		a.store.Checkpoint(ctx),
	)
}

// RunCleanup runs Cleanup now and then every minute until ctx ends.
func (a *App) RunCleanup(ctx context.Context) {
	tick := time.NewTicker(cleanupInterval)
	defer tick.Stop()
	for {
		if err := a.Cleanup(ctx); err != nil && ctx.Err() == nil {
			a.log.Error("cleanup failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
