package store

import (
	"context"
	"time"
)

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

type User struct {
	ID                    string
	Username              string
	PasswordHash          string
	Role                  string
	Disabled              bool
	MustChangePassword    bool
	TempPasswordExpiresAt *time.Time
	CreatedAt             time.Time
	LastLoginAt           *time.Time
}

// UserUsage is a user with the seal totals shown to admins.
type UserUsage struct {
	User
	ActiveSeals int64
	UsedBytes   int64
}

const userColumns = `u.id, u.username, u.password_hash, u.role, u.disabled, u.must_change_password,
	u.temp_password_expires_at, u.created_at, u.last_login_at`

func scanUser(row scanner, extra ...any) (User, error) {
	var u User
	var created int64
	var tempExpires, lastLogin *int64
	err := row.Scan(append([]any{&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.Disabled, &u.MustChangePassword,
		&tempExpires, &created, &lastLogin}, extra...)...)
	u.TempPasswordExpiresAt, u.CreatedAt, u.LastLoginAt = fromMSPtr(tempExpires), fromMS(created), fromMSPtr(lastLogin)
	return u, notFound(err)
}

func (q Queries) CountUsers(ctx context.Context) (n int, err error) {
	err = q.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&n)
	return n, err
}

func (q Queries) CountEnabledAdmins(ctx context.Context) (n int, err error) {
	err = q.db.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE role = 'admin' AND disabled = 0").Scan(&n)
	return n, err
}

func (q Queries) UserByID(ctx context.Context, id string) (User, error) {
	return scanUser(q.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users u WHERE u.id = ?", id))
}

func (q Queries) UserByName(ctx context.Context, username string) (User, error) {
	return scanUser(q.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users u WHERE u.username = ?", username))
}

func (q Queries) InsertUser(ctx context.Context, u User) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO users (id, username, password_hash, role, disabled,
		must_change_password, temp_password_expires_at, created_at, last_login_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		u.ID, u.Username, u.PasswordHash, u.Role, u.Disabled, u.MustChangePassword,
		msPtr(u.TempPasswordExpiresAt), ms(u.CreatedAt), msPtr(u.LastLoginAt))
	return err
}

// UpdateUser writes every mutable field of u.
func (q Queries) UpdateUser(ctx context.Context, u User) error {
	return affected(q.db.ExecContext(ctx, `UPDATE users SET password_hash = ?, role = ?, disabled = ?,
		must_change_password = ?, temp_password_expires_at = ?, last_login_at = ? WHERE id = ?`,
		u.PasswordHash, u.Role, u.Disabled, u.MustChangePassword,
		msPtr(u.TempPasswordExpiresAt), msPtr(u.LastLoginAt), u.ID))
}

// DeleteUser also deletes the user's sessions, API tokens, seals, events and tickets.
func (q Queries) DeleteUser(ctx context.Context, id string) error {
	return affected(q.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", id))
}

func (q Queries) Users(ctx context.Context) ([]User, error) {
	rows, err := q.db.QueryContext(ctx, "SELECT "+userColumns+" FROM users u ORDER BY u.username")
	return collect(rows, err, func(s scanner) (User, error) { return scanUser(s) })
}

const usageSelect = "SELECT " + userColumns + `,
	(SELECT count(*) FROM seals s WHERE s.owner_id = u.id AND s.burned_at IS NULL AND s.expires_at > ?),
	(SELECT coalesce(sum(s.size_bytes), 0) FROM seals s WHERE s.owner_id = u.id AND s.has_blob = 1)
	FROM users u`

func scanUsage(s scanner) (UserUsage, error) {
	var u UserUsage
	var err error
	u.User, err = scanUser(s, &u.ActiveSeals, &u.UsedBytes)
	return u, err
}

func (q Queries) UsersWithUsage(ctx context.Context, now time.Time) ([]UserUsage, error) {
	rows, err := q.db.QueryContext(ctx, usageSelect+" ORDER BY u.username", ms(now))
	return collect(rows, err, scanUsage)
}

func (q Queries) UserWithUsage(ctx context.Context, id string, now time.Time) (UserUsage, error) {
	return scanUsage(q.db.QueryRowContext(ctx, usageSelect+" WHERE u.id = ?", ms(now), id))
}

// OwnedBlobs lists the seals of a user whose ciphertext file still exists.
func (q Queries) OwnedBlobs(ctx context.Context, userID string) ([]string, error) {
	return q.ids(ctx, "SELECT id FROM seals WHERE owner_id = ? AND has_blob = 1", userID)
}

func (q Queries) InsertSession(ctx context.Context, tokenHash []byte, userID string, created, expires time.Time) error {
	_, err := q.db.ExecContext(ctx, "INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?,?,?,?)",
		tokenHash, userID, ms(created), ms(expires))
	return err
}

// DeleteOldSessions keeps only the newest sessions of a user.
func (q Queries) DeleteOldSessions(ctx context.Context, userID string, keep int) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash IN
		(SELECT token_hash FROM sessions WHERE user_id = ? ORDER BY created_at DESC LIMIT -1 OFFSET ?)`, userID, keep)
	return err
}

// SessionUser finds the enabled user of an unexpired session.
func (q Queries) SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (User, error) {
	return scanUser(q.db.QueryRowContext(ctx, "SELECT "+userColumns+`
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND u.disabled = 0`, tokenHash, ms(now)))
}

func (q Queries) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := q.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

func (q Queries) DeleteUserSessions(ctx context.Context, userID string) error {
	_, err := q.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", userID)
	return err
}

func (q Queries) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := q.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", ms(now))
	return err
}
