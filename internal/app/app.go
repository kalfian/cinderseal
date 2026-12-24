// Package app holds the business rules.
package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/kalfian/cinderseal/internal/blob"
	"github.com/kalfian/cinderseal/internal/store"
)

const (
	sessionTTL      = 7 * 24 * time.Hour
	maxSessions     = 20 // per user; the oldest end first
	tempPasswordTTL = 72 * time.Hour
	auditRetention  = 90 * 24 * time.Hour
	recordRetention = 30 * 24 * time.Hour
	maxRecords      = 500 // of burned seals per user
	cleanupInterval = time.Minute
)

// Options are the dependencies of App. Only Blobs has no default.
type Options struct {
	Now   func() time.Time
	Log   *slog.Logger
	Blobs *blob.Store
	Argon ArgonParams // tests use cheap ones
}

type App struct {
	store  *store.Store
	now    func() time.Time
	log    *slog.Logger
	blobs  *blob.Store
	hasher *hasher
	// dummyHash is verified for unknown usernames, so they take as long as
	// known ones.
	dummyHash string

	setupMu   sync.Mutex
	setupHash []byte // hash of the setup token, nil when there is none

	uploadMu sync.Mutex
	uploads  map[string]int // running uploads by user ID

	downloads downloads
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
	a := &App{store: st, now: o.Now, log: o.Log, blobs: o.Blobs, hasher: newHasher(o.Argon),
		uploads: map[string]int{}}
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

// removeBlobs deletes the files of seals that are already burned or gone in the
// database. Failures are only logged, because Cleanup retries.
func (a *App) removeBlobs(ctx context.Context, sealIDs ...string) {
	ctx = context.WithoutCancel(ctx) // finish even if the client leaves
	for _, id := range sealIDs {
		err := a.blobs.Remove(id)
		if err == nil {
			err = a.store.BlobRemoved(ctx, id)
		}
		if err != nil {
			a.log.Error("removing a blob failed; cleanup will retry", "err", err)
		}
	}
}

// Cleanup burns expired seals and deletes data that is no longer needed.
func (a *App) Cleanup(ctx context.Context) error {
	now := a.now()
	return errors.Join(
		a.store.DeleteExpiredSessions(ctx, now),
		a.store.DeleteExpiredTokens(ctx, now),
		a.store.DeleteAuditBefore(ctx, now.Add(-auditRetention)),
		a.burnExpired(ctx),
		a.cutEndedDownloads(ctx),
		a.store.DeleteExpiredTickets(ctx, now),
		a.removeUnusedBlobs(ctx),
		a.store.DeleteSealsBurnedBefore(ctx, now.Add(-recordRetention)),
		a.store.DeleteOldBurnedSeals(ctx, maxRecords, now.Add(-time.Hour)),
		a.store.Checkpoint(ctx),
	)
}

func (a *App) burnExpired(ctx context.Context) error {
	return a.store.Tx(ctx, func(q store.Queries) error {
		seals, err := q.ExpiredSeals(ctx, a.now())
		if err != nil {
			return err
		}
		for _, s := range seals {
			if err := a.expire(ctx, q, s); err != nil {
				return err
			}
		}
		return nil
	})
}

// removeUnusedBlobs deletes the files of burned seals without valid tickets,
// and files without a seal, which a crash can leave behind.
func (a *App) removeUnusedBlobs(ctx context.Context) error {
	burned, err := a.store.DisposableBlobs(ctx, a.now())
	if err != nil {
		return err
	}
	a.removeBlobs(ctx, burned...)

	files, err := a.blobs.Files() // before the query, see there
	if err != nil {
		return err
	}
	ids, err := a.store.BlobIDs(ctx)
	if err != nil {
		return err
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	for _, id := range files {
		if !wanted[id] {
			a.removeBlobs(ctx, id)
		}
	}
	return nil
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
