package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/kalfian/cinderseal/internal/store"
)

const (
	backupFormat  = "cinderseal-backup"
	backupVersion = 1
)

type backupFile struct {
	Format    string         `json:"format"`
	Version   int            `json:"version"`
	CreatedAt time.Time      `json:"createdAt"`
	Settings  store.Settings `json:"settings"`
	Users     []backupUser   `json:"users"`
}

type backupUser struct {
	ID                    string     `json:"id"`
	Username              string     `json:"username"`
	PasswordHash          string     `json:"passwordHash"`
	Role                  string     `json:"role"`
	Disabled              bool       `json:"disabled"`
	MustChangePassword    bool       `json:"mustChangePassword"`
	TempPasswordExpiresAt *time.Time `json:"temporaryPasswordExpiresAt"`
	CreatedAt             time.Time  `json:"createdAt"`
	LastLoginAt           *time.Time `json:"lastLoginAt"`
}

// WriteBackup writes accounts and settings.
func (a *App) WriteBackup(ctx context.Context, w io.Writer) error {
	b := backupFile{Format: backupFormat, Version: backupVersion, CreatedAt: a.now().UTC(), Users: []backupUser{}}
	err := a.store.Tx(ctx, func(q store.Queries) (err error) {
		if b.Settings, err = q.Settings(ctx); err != nil {
			return err
		}
		users, err := q.Users(ctx)
		for _, u := range users {
			b.Users = append(b.Users, backupUser(u))
		}
		return err
	})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(b)
}

// Backup is WriteBackup to a new file.
func (a *App) Backup(ctx context.Context, path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(a.WriteBackup(ctx, f), f.Sync(), f.Close()); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

// Restore loads a backup into an instance without users.
func (a *App) Restore(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var b backupFile
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return fmt.Errorf("not a valid backup file: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("not a valid backup file: unexpected data at the end")
	}
	if b.Format != backupFormat || b.Version != backupVersion {
		return fmt.Errorf("unsupported backup format %q version %d", b.Format, b.Version)
	}
	if err := checkSettings(b.Settings); err != nil {
		return err
	}
	admins := 0
	for _, u := range b.Users {
		if err := checkBackupUser(u); err != nil {
			return fmt.Errorf("user %q: %w", u.Username, err)
		}
		if u.Role == store.RoleAdmin && !u.Disabled {
			admins++
		}
	}
	if admins == 0 {
		return errors.New("the backup has no enabled administrator")
	}
	return a.store.Tx(ctx, func(q store.Queries) error {
		n, err := q.CountUsers(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return errors.New("this instance already has users; restore only works on an empty one")
		}
		for _, u := range b.Users {
			if err := insertUser(ctx, q, store.User(u)); err != nil {
				return fmt.Errorf("user %q: %w", u.Username, err)
			}
		}
		if err := q.UpdateSettings(ctx, b.Settings); err != nil {
			return err
		}
		return a.audit(ctx, q, CLIActor, "backup_restored", "", fmt.Sprintf("users: %d", len(b.Users)))
	})
}

func checkBackupUser(u backupUser) error {
	if u.ID == "" || !usernameRe.MatchString(u.Username) {
		return errors.New("invalid id or username")
	}
	if u.MustChangePassword != (u.TempPasswordExpiresAt != nil) {
		return errors.New("inconsistent temporary password state")
	}
	if _, _, _, err := parsePHC(u.PasswordHash); err != nil {
		return err
	}
	return checkRole(u.Role)
}
