package store

import (
	"context"
	"strings"
	"time"
)

type APIToken struct {
	ID         string
	UserID     string
	Name       string
	Scopes     []string
	CreatedAt  time.Time
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
}

const tokenColumns = "t.id, t.user_id, t.name, t.scopes, t.created_at, t.expires_at, t.last_used_at"

// tokenRow receives tokenColumns.
type tokenRow struct {
	t                 APIToken
	scopes            string
	created           int64
	expires, lastUsed *int64
}

func (r *tokenRow) dest() []any {
	return []any{&r.t.ID, &r.t.UserID, &r.t.Name, &r.scopes, &r.created, &r.expires, &r.lastUsed}
}

func (r *tokenRow) token() APIToken {
	r.t.Scopes = strings.Fields(r.scopes)
	r.t.CreatedAt, r.t.ExpiresAt, r.t.LastUsedAt = fromMS(r.created), fromMSPtr(r.expires), fromMSPtr(r.lastUsed)
	return r.t
}

func (q Queries) InsertToken(ctx context.Context, t APIToken, tokenHash []byte) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO api_tokens (id, user_id, name, token_hash, scopes, created_at, expires_at)
		VALUES (?,?,?,?,?,?,?)`,
		t.ID, t.UserID, t.Name, tokenHash, strings.Join(t.Scopes, " "), ms(t.CreatedAt), msPtr(t.ExpiresAt))
	return err
}

// TokenUser finds an unexpired token and its user, who must be enabled and
// have no pending password change.
func (q Queries) TokenUser(ctx context.Context, tokenHash []byte, now time.Time) (APIToken, User, error) {
	var r tokenRow
	u, err := scanUser(q.db.QueryRowContext(ctx, "SELECT "+userColumns+", "+tokenColumns+`
		FROM api_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = ? AND (t.expires_at IS NULL OR t.expires_at > ?)
		AND u.disabled = 0 AND u.must_change_password = 0`, tokenHash, ms(now)), r.dest()...)
	return r.token(), u, err
}

// TokensOf lists the unexpired tokens of a user, newest first.
func (q Queries) TokensOf(ctx context.Context, userID string, now time.Time) ([]APIToken, error) {
	rows, err := q.db.QueryContext(ctx, "SELECT "+tokenColumns+` FROM api_tokens t
		WHERE t.user_id = ? AND (t.expires_at IS NULL OR t.expires_at > ?)
		ORDER BY t.created_at DESC, t.rowid DESC`, userID, ms(now))
	return collect(rows, err, func(s scanner) (APIToken, error) {
		var r tokenRow
		err := s.Scan(r.dest()...)
		return r.token(), err
	})
}

// TokenUsed records a use, unless one after notBefore is recorded already.
func (q Queries) TokenUsed(ctx context.Context, id string, at, notBefore time.Time) error {
	_, err := q.db.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ?
		WHERE id = ? AND (last_used_at IS NULL OR last_used_at <= ?)`, ms(at), id, ms(notBefore))
	return err
}

// DeleteToken deletes a token of a user and returns its name.
func (q Queries) DeleteToken(ctx context.Context, userID, id string) (name string, err error) {
	err = q.db.QueryRowContext(ctx, "DELETE FROM api_tokens WHERE id = ? AND user_id = ? RETURNING name", id, userID).Scan(&name)
	return name, notFound(err)
}

func (q Queries) DeleteUserTokens(ctx context.Context, userID string) error {
	_, err := q.db.ExecContext(ctx, "DELETE FROM api_tokens WHERE user_id = ?", userID)
	return err
}

func (q Queries) DeleteExpiredTokens(ctx context.Context, now time.Time) error {
	_, err := q.db.ExecContext(ctx, "DELETE FROM api_tokens WHERE expires_at <= ?", ms(now))
	return err
}
