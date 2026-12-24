package store

import (
	"context"
	"time"
)

const (
	AccessPublic = "public"
	AccessLogin  = "login"

	BurnExpired = "expired"
	BurnViews   = "views"
	BurnOwner   = "owner"
	BurnAdmin   = "admin"
)

type Seal struct {
	ID             string
	OwnerID        string
	Owner          string // username, read only
	Label          string
	Access         string
	CryptoVersion  int
	Salt           []byte // nil once burned, like the hashes
	LinkProofHash  []byte
	OpenTokenHash  []byte
	SizeBytes      int64
	CreatedAt      time.Time
	ExpiresAt      time.Time
	MaxViews       *int64
	ViewCount      int64
	FailedAttempts int64
	LockedUntil    *time.Time
	BurnedAt       *time.Time
	BurnReason     *string
	OwnerDisabled  bool // nobody can open the seal meanwhile
}

type SealEvent struct {
	At     time.Time `json:"at"`
	Type   string    `json:"type"`
	Detail string    `json:"detail"`
}

const sealColumns = `s.id, s.owner_id, o.username, s.label, s.access, s.crypto_version, s.salt, s.link_proof_hash,
	s.open_token_hash, s.size_bytes, s.created_at, s.expires_at, s.max_views, s.view_count, s.failed_attempts,
	s.locked_until, s.burned_at, s.burn_reason, o.disabled`

const sealFrom = " FROM seals s JOIN users o ON o.id = s.owner_id "

const sealSelect = "SELECT " + sealColumns + sealFrom

// maxSealEvents bounds the history of a seal.
const maxSealEvents = 200

func scanSeal(row scanner, extra ...any) (Seal, error) {
	var s Seal
	var created, expires int64
	var locked, burned *int64
	err := row.Scan(append([]any{&s.ID, &s.OwnerID, &s.Owner, &s.Label, &s.Access, &s.CryptoVersion, &s.Salt, &s.LinkProofHash,
		&s.OpenTokenHash, &s.SizeBytes, &created, &expires, &s.MaxViews, &s.ViewCount, &s.FailedAttempts,
		&locked, &burned, &s.BurnReason, &s.OwnerDisabled}, extra...)...)
	s.CreatedAt, s.ExpiresAt, s.LockedUntil, s.BurnedAt = fromMS(created), fromMS(expires), fromMSPtr(locked), fromMSPtr(burned)
	return s, notFound(err)
}

func (q Queries) seals(ctx context.Context, rest string, args ...any) ([]Seal, error) {
	rows, err := q.db.QueryContext(ctx, sealSelect+rest, args...)
	return collect(rows, err, func(s scanner) (Seal, error) { return scanSeal(s) })
}

func (q Queries) SealByID(ctx context.Context, id string) (Seal, error) {
	return scanSeal(q.db.QueryRowContext(ctx, sealSelect+"WHERE s.id = ?", id))
}

// SealsOf lists the seals of a user, newest first.
func (q Queries) SealsOf(ctx context.Context, ownerID string) ([]Seal, error) {
	return q.seals(ctx, "WHERE s.owner_id = ? ORDER BY s.created_at DESC, s.rowid DESC", ownerID)
}

// SealPage lists the active or the ended seals of everyone, newest first,
// starting after the seal with this creation time and ID.
func (q Queries) SealPage(ctx context.Context, active bool, now, created time.Time, id string, limit int) ([]Seal, error) {
	return q.seals(ctx, sealPage, ms(created), id, ms(now), active, limit)
}

const sealPage = `WHERE (s.created_at, s.id) < (?, ?) AND (s.burned_at IS NULL AND s.expires_at > ?) = ?
	ORDER BY s.created_at DESC, s.id DESC LIMIT ?`

// CountActiveSeals counts the seals of a user that can still be opened.
func (q Queries) CountActiveSeals(ctx context.Context, ownerID string, now time.Time) (n int, err error) {
	err = q.db.QueryRowContext(ctx, "SELECT count(*) FROM seals WHERE owner_id = ? AND burned_at IS NULL AND expires_at > ?",
		ownerID, ms(now)).Scan(&n)
	return n, err
}

// ExpiredSeals lists seals that are past their expiry but not burned yet.
func (q Queries) ExpiredSeals(ctx context.Context, now time.Time) ([]Seal, error) {
	return q.seals(ctx, "WHERE s.burned_at IS NULL AND s.expires_at <= ?", ms(now))
}

// NthLatestSeal returns when the nth latest seal of a user since then was
// created, or ErrNotFound when there are fewer.
func (q Queries) NthLatestSeal(ctx context.Context, ownerID string, n int, since time.Time) (time.Time, error) {
	var at int64
	err := q.db.QueryRowContext(ctx, `SELECT created_at FROM seals WHERE owner_id = ? AND created_at > ?
		ORDER BY created_at DESC LIMIT 1 OFFSET ?`, ownerID, ms(since), n-1).Scan(&at)
	return fromMS(at), notFound(err)
}

// UsedBytes sums the existing files of a user and of everyone.
func (q Queries) UsedBytes(ctx context.Context, ownerID string) (user, total int64, err error) {
	err = q.db.QueryRowContext(ctx, `SELECT coalesce(sum(size_bytes) FILTER (WHERE owner_id = ?), 0),
		coalesce(sum(size_bytes), 0) FROM seals WHERE has_blob = 1`, ownerID).Scan(&user, &total)
	return user, total, err
}

func (q Queries) InsertSeal(ctx context.Context, s Seal) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO seals (id, owner_id, label, access, crypto_version, salt,
		link_proof_hash, open_token_hash, size_bytes, created_at, expires_at, max_views)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.ID, s.OwnerID, s.Label, s.Access, s.CryptoVersion, s.Salt,
		s.LinkProofHash, s.OpenTokenHash, s.SizeBytes, ms(s.CreatedAt), ms(s.ExpiresAt), s.MaxViews)
	return err
}

// UpdateSeal writes the fields of s that can change while it is active.
func (q Queries) UpdateSeal(ctx context.Context, s Seal) error {
	return affected(q.db.ExecContext(ctx, `UPDATE seals SET label = ?, access = ?, expires_at = ?, max_views = ?,
		view_count = ?, failed_attempts = ?, locked_until = ? WHERE id = ? AND burned_at IS NULL`,
		s.Label, s.Access, ms(s.ExpiresAt), s.MaxViews, s.ViewCount, s.FailedAttempts, msPtr(s.LockedUntil), s.ID))
}

// BurnSeal marks an active seal as burned. The file and the tickets stay.
func (q Queries) BurnSeal(ctx context.Context, id string, at time.Time, reason string) error {
	return affected(q.db.ExecContext(ctx, `UPDATE seals SET burned_at = ?, burn_reason = ?, salt = NULL,
		link_proof_hash = NULL, open_token_hash = NULL, locked_until = NULL
		WHERE id = ? AND burned_at IS NULL`, ms(at), reason, id))
}

// DisposableBlobs lists burned seals whose file still exists although no
// ticket can use it any more.
func (q Queries) DisposableBlobs(ctx context.Context, now time.Time) ([]string, error) {
	return q.ids(ctx, `SELECT id FROM seals s WHERE burned_at IS NOT NULL AND has_blob = 1 AND (expires_at <= ?1
		OR NOT EXISTS (SELECT 1 FROM tickets t WHERE t.seal_id = s.id AND t.expires_at > ?1))`, ms(now))
}

// BlobIDs lists every seal that should have a file.
func (q Queries) BlobIDs(ctx context.Context) ([]string, error) {
	return q.ids(ctx, "SELECT id FROM seals WHERE has_blob = 1")
}

func (q Queries) ids(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, query, args...)
	return collect(rows, err, func(s scanner) (id string, err error) { err = s.Scan(&id); return })
}

// BlobRemoved records that the file of a burned seal is gone. The seal itself
// may be gone too.
func (q Queries) BlobRemoved(ctx context.Context, id string) error {
	_, err := q.db.ExecContext(ctx, "UPDATE seals SET has_blob = 0 WHERE id = ? AND burned_at IS NOT NULL", id)
	return err
}

// DeleteSealsBurnedBefore drops old records, except those whose file could not
// be removed yet.
func (q Queries) DeleteSealsBurnedBefore(ctx context.Context, t time.Time) error {
	_, err := q.db.ExecContext(ctx, "DELETE FROM seals WHERE burned_at <= ? AND has_blob = 0", ms(t))
	return err
}

// DeleteOldBurnedSeals keeps the newest records of each user. It spares those
// whose file could not be removed yet, and those created after recent, which
// NthLatestSeal counts.
func (q Queries) DeleteOldBurnedSeals(ctx context.Context, keep int, recent time.Time) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM seals WHERE has_blob = 0 AND created_at <= ? AND id IN (
		SELECT id FROM (SELECT id, row_number() OVER (PARTITION BY owner_id ORDER BY burned_at DESC, rowid DESC) AS n
			FROM seals WHERE burned_at IS NOT NULL) WHERE n > ?)`, ms(recent), keep)
	return err
}

// AddSealEvent adds to the history of a seal and drops the oldest events.
func (q Queries) AddSealEvent(ctx context.Context, sealID string, at time.Time, typ, detail string) error {
	_, err := q.db.ExecContext(ctx, "INSERT INTO seal_events (seal_id, at, type, detail) VALUES (?,?,?,?)",
		sealID, ms(at), typ, detail)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx, `DELETE FROM seal_events WHERE seal_id = ?1 AND id <=
		(SELECT id FROM seal_events WHERE seal_id = ?1 ORDER BY id DESC LIMIT 1 OFFSET ?2)`, sealID, maxSealEvents)
	return err
}

// SealEvents lists the events of a seal, oldest first.
func (q Queries) SealEvents(ctx context.Context, sealID string) ([]SealEvent, error) {
	rows, err := q.db.QueryContext(ctx, "SELECT at, type, detail FROM seal_events WHERE seal_id = ? ORDER BY id", sealID)
	return collect(rows, err, func(s scanner) (SealEvent, error) {
		var e SealEvent
		var at int64
		err := s.Scan(&at, &e.Type, &e.Detail)
		e.At = fromMS(at)
		return e, err
	})
}

// InsertTicket returns ErrNotFound if the ticket is in use. An expired one that
// was not deleted yet is replaced.
func (q Queries) InsertTicket(ctx context.Context, tokenHash []byte, sealID string, created, expires time.Time) error {
	return affected(q.db.ExecContext(ctx, `INSERT INTO tickets (token_hash, seal_id, created_at, expires_at) VALUES (?,?,?,?)
		ON CONFLICT (token_hash) DO UPDATE SET seal_id = excluded.seal_id, created_at = excluded.created_at,
		expires_at = excluded.expires_at WHERE tickets.expires_at <= excluded.created_at`,
		tokenHash, sealID, ms(created), ms(expires)))
}

// TicketSeal finds the seal of an unexpired ticket, only if it is sealID, and
// when the ticket expires.
func (q Queries) TicketSeal(ctx context.Context, tokenHash []byte, sealID string, now time.Time) (Seal, time.Time, error) {
	var expires int64
	s, err := scanSeal(q.db.QueryRowContext(ctx, "SELECT "+sealColumns+", t.expires_at"+sealFrom+`JOIN tickets t ON t.seal_id = s.id
		WHERE t.token_hash = ? AND s.id = ? AND t.expires_at > ?`, tokenHash, sealID, ms(now)), &expires)
	return s, fromMS(expires), err
}

// DeleteTickets revokes the tickets of a seal and returns how many were valid.
func (q Queries) DeleteTickets(ctx context.Context, sealID string, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, "DELETE FROM tickets WHERE seal_id = ? AND expires_at > ?", sealID, ms(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (q Queries) DeleteExpiredTickets(ctx context.Context, now time.Time) error {
	_, err := q.db.ExecContext(ctx, "DELETE FROM tickets WHERE expires_at <= ?", ms(now))
	return err
}
