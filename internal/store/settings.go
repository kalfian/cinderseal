package store

import (
	"context"
	"time"
)

type Settings struct {
	RegistrationOpen bool  `json:"registrationOpen"`
	MaxSealBytes     int64 `json:"maxSealBytes"`
	UserQuotaBytes   int64 `json:"userQuotaBytes"`
	ServerQuotaBytes int64 `json:"serverQuotaBytes"`
}

func (q Queries) Settings(ctx context.Context) (s Settings, err error) {
	err = q.db.QueryRowContext(ctx, `SELECT registration_open, max_seal_bytes, user_quota_bytes, server_quota_bytes
		FROM settings WHERE id = 1`).Scan(&s.RegistrationOpen, &s.MaxSealBytes, &s.UserQuotaBytes, &s.ServerQuotaBytes)
	return s, err
}

func (q Queries) UpdateSettings(ctx context.Context, s Settings) error {
	return affected(q.db.ExecContext(ctx, `UPDATE settings SET registration_open = ?, max_seal_bytes = ?,
		user_quota_bytes = ?, server_quota_bytes = ? WHERE id = 1`,
		s.RegistrationOpen, s.MaxSealBytes, s.UserQuotaBytes, s.ServerQuotaBytes))
}

type AuditEntry struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Detail string    `json:"detail"`
}

// AddAudit records an entry; e.ID is ignored.
func (q Queries) AddAudit(ctx context.Context, e AuditEntry) error {
	_, err := q.db.ExecContext(ctx, "INSERT INTO audit (at, actor, action, target, detail) VALUES (?,?,?,?,?)",
		ms(e.At), e.Actor, e.Action, e.Target, e.Detail)
	return err
}

// AuditPage lists the entries with an ID below before, newest first.
func (q Queries) AuditPage(ctx context.Context, before int64, limit int) ([]AuditEntry, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT id, at, actor, action, target, detail FROM audit
		WHERE id < ? ORDER BY id DESC LIMIT ?`, before, limit)
	return collect(rows, err, func(s scanner) (AuditEntry, error) {
		var e AuditEntry
		var at int64
		err := s.Scan(&e.ID, &at, &e.Actor, &e.Action, &e.Target, &e.Detail)
		e.At = fromMS(at)
		return e, err
	})
}

func (q Queries) DeleteAuditBefore(ctx context.Context, t time.Time) error {
	_, err := q.db.ExecContext(ctx, "DELETE FROM audit WHERE at < ?", ms(t))
	return err
}
