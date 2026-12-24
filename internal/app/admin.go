package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/kalfian/cinderseal/internal/store"
)

const (
	pageSize = 100 // of the audit log and the seals of everyone

	minSealLimit = 1 << 20
	maxSealLimit = 100 << 20
	maxQuota     = 1 << 50 // stays exact in JavaScript numbers
)

type AdminUser struct {
	User
	Disabled                   bool       `json:"disabled"`
	CreatedAt                  time.Time  `json:"createdAt"`
	LastLoginAt                *time.Time `json:"lastLoginAt"`
	TemporaryPasswordExpiresAt *time.Time `json:"temporaryPasswordExpiresAt"`
	ActiveSeals                int64      `json:"activeSeals"`
	UsedBytes                  int64      `json:"usedBytes"`
}

func adminUser(u store.UserUsage) AdminUser {
	return AdminUser{
		User: publicUser(u.User), Disabled: u.Disabled, CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt,
		TemporaryPasswordExpiresAt: u.TempPasswordExpiresAt, ActiveSeals: u.ActiveSeals, UsedBytes: u.UsedBytes,
	}
}

func (a *App) adminUser(ctx context.Context, q store.Queries, id string) (AdminUser, error) {
	u, err := q.UserWithUsage(ctx, id, a.now())
	return adminUser(u), appErr(err)
}

func appErr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// adminTx runs fn in a transaction after checking that the session of actor is
// still valid and still that of an admin. See recheck.
func (a *App) adminTx(ctx context.Context, actor Caller, fn func(store.Queries) error) error {
	return a.store.Tx(ctx, func(q store.Queries) error {
		u, err := a.recheckSession(ctx, q, actor)
		if err != nil {
			return err
		}
		if u.Role != store.RoleAdmin {
			return ErrForbidden
		}
		return fn(q)
	})
}

func (a *App) Users(ctx context.Context) ([]AdminUser, error) {
	list, err := a.store.UsersWithUsage(ctx, a.now())
	out := make([]AdminUser, len(list))
	for i, u := range list {
		out[i] = adminUser(u)
	}
	return out, err
}

// CreateUser returns the new user and its temporary password.
func (a *App) CreateUser(ctx context.Context, actor Caller, username, role string) (created AdminUser, password string, err error) {
	if username, err = cleanUsername(username); err != nil {
		return created, "", err
	}
	if err = checkRole(role); err != nil {
		return created, "", err
	}
	password = newTempPassword()
	hash, err := a.hasher.hash(ctx, password)
	if err != nil {
		return created, "", err
	}
	now := a.now()
	expires := now.Add(tempPasswordTTL)
	u := store.User{ID: NewID(), Username: username, PasswordHash: hash, Role: role, MustChangePassword: true,
		TempPasswordExpiresAt: &expires, CreatedAt: now}
	err = a.adminTx(ctx, actor, func(q store.Queries) error {
		if err := insertUser(ctx, q, u); err != nil {
			return err
		}
		if err := a.audit(ctx, q, actor.Username, "user_created", username, role); err != nil {
			return err
		}
		created, err = a.adminUser(ctx, q, u.ID)
		return err
	})
	if err != nil {
		return AdminUser{}, "", err
	}
	return created, password, nil
}

func checkRole(role string) error {
	if role != store.RoleAdmin && role != store.RoleUser {
		return Invalid("role", `Role must be "admin" or "user".`)
	}
	return nil
}

// Reroll replaces a user's password with a temporary one, ends the user's
// sessions and revokes the user's API tokens.
func (a *App) Reroll(ctx context.Context, actor Caller, id string) (u AdminUser, password string, err error) {
	password = newTempPassword()
	hash, err := a.hasher.hash(ctx, password)
	if err != nil {
		return u, "", err
	}
	err = a.adminTx(ctx, actor, func(q store.Queries) error {
		target, err := q.UserByID(ctx, id)
		if err != nil {
			return appErr(err)
		}
		if err := a.setTempPassword(ctx, q, actor.Username, target, hash); err != nil {
			return err
		}
		u, err = a.adminUser(ctx, q, id)
		return err
	})
	if err != nil {
		return AdminUser{}, "", err
	}
	return u, password, nil
}

// RerollCLI is Reroll for the command line, where file access is the
// authorization.
func (a *App) RerollCLI(ctx context.Context, username string) (string, error) {
	password := newTempPassword()
	hash, err := a.hasher.hash(ctx, password)
	if err != nil {
		return "", err
	}
	err = a.store.Tx(ctx, func(q store.Queries) error {
		target, err := q.UserByName(ctx, strings.ToLower(username))
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no user named %q", username)
		}
		if err != nil {
			return err
		}
		return a.setTempPassword(ctx, q, CLIActor, target, hash)
	})
	if err != nil {
		return "", err
	}
	return password, nil
}

func (a *App) setTempPassword(ctx context.Context, q store.Queries, actor string, u store.User, hash string) error {
	expires := a.now().Add(tempPasswordTTL)
	u.PasswordHash, u.MustChangePassword, u.TempPasswordExpiresAt = hash, true, &expires
	if err := q.UpdateUser(ctx, u); err != nil {
		return err
	}
	if err := q.DeleteUserSessions(ctx, u.ID); err != nil {
		return err
	}
	if err := q.DeleteUserTokens(ctx, u.ID); err != nil {
		return err
	}
	return a.audit(ctx, q, actor, "password_rerolled", u.Username, "")
}

// checkRemovable guards actions that take an enabled admin away.
func checkRemovable(ctx context.Context, q store.Queries, u store.User) error {
	if u.Role != store.RoleAdmin || u.Disabled {
		return nil
	}
	n, err := q.CountEnabledAdmins(ctx)
	if err == nil && n <= 1 {
		return ErrLastAdmin
	}
	return err
}

// UpdateUser changes the role and/or disabled state; nil leaves it as it is.
func (a *App) UpdateUser(ctx context.Context, actor Caller, id string, role *string, disabled *bool) (out AdminUser, err error) {
	if role == nil && disabled == nil {
		return out, BadRequest("Send role or disabled.")
	}
	if role != nil {
		if err := checkRole(*role); err != nil {
			return out, err
		}
	}
	err = a.adminTx(ctx, actor, func(q store.Queries) error {
		u, err := q.UserByID(ctx, id)
		if err != nil {
			return appErr(err)
		}
		demote := role != nil && *role != u.Role && u.Role == store.RoleAdmin
		disable := disabled != nil && *disabled && !u.Disabled
		if demote || disable {
			if err := checkRemovable(ctx, q, u); err != nil {
				return err
			}
		}
		if disable && u.ID == actor.ID {
			return ErrModifySelf
		}
		if role != nil && *role != u.Role {
			u.Role = *role
			if err := a.audit(ctx, q, actor.Username, "role_changed", u.Username, u.Role); err != nil {
				return err
			}
		}
		if disabled != nil && *disabled != u.Disabled {
			u.Disabled = *disabled
			action := "user_enabled"
			if u.Disabled {
				action = "user_disabled"
				if err := q.DeleteUserSessions(ctx, u.ID); err != nil {
					return err
				}
			}
			if err := a.audit(ctx, q, actor.Username, action, u.Username, ""); err != nil {
				return err
			}
		}
		if err := q.UpdateUser(ctx, u); err != nil {
			return err
		}
		out, err = a.adminUser(ctx, q, id)
		return err
	})
	if err == nil && out.Disabled {
		if err := a.cutEndedDownloads(ctx); err != nil {
			a.log.Error("stopping downloads failed; cleanup will retry", "err", err)
		}
	}
	return out, err
}

// DeleteUser deletes an account with all its seals and returns how many of
// them were still active.
func (a *App) DeleteUser(ctx context.Context, actor Caller, id string) (burned int64, err error) {
	var blobs []string
	err = a.adminTx(ctx, actor, func(q store.Queries) error {
		u, err := q.UserWithUsage(ctx, id, a.now())
		if err != nil {
			return appErr(err)
		}
		if err := checkRemovable(ctx, q, u.User); err != nil {
			return err
		}
		if id == actor.ID {
			return ErrModifySelf
		}
		burned = u.ActiveSeals
		if blobs, err = q.OwnedBlobs(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteUser(ctx, id); err != nil {
			return err
		}
		return a.audit(ctx, q, actor.Username, "user_deleted", u.Username, fmt.Sprintf("burned seals: %d", burned))
	})
	if err != nil {
		return 0, err
	}
	if err := a.cutEndedDownloads(ctx); err != nil {
		a.log.Error("stopping downloads failed; cleanup will retry", "err", err)
	}
	a.removeBlobs(ctx, blobs...)
	return burned, nil
}

func (a *App) Settings(ctx context.Context) (store.Settings, error) { return a.store.Settings(ctx) }

// SettingsPatch holds the fields to change; nil leaves a field as it is.
type SettingsPatch struct {
	RegistrationOpen *bool  `json:"registrationOpen"`
	MaxSealBytes     *int64 `json:"maxSealBytes"`
	UserQuotaBytes   *int64 `json:"userQuotaBytes"`
	ServerQuotaBytes *int64 `json:"serverQuotaBytes"`
}

func checkSettings(s store.Settings) error {
	if s.MaxSealBytes < minSealLimit || s.MaxSealBytes > maxSealLimit {
		return Invalid("maxSealBytes", "The seal size limit must be 1 to 100 MiB.")
	}
	if s.UserQuotaBytes < minSealLimit || s.UserQuotaBytes > maxQuota {
		return Invalid("userQuotaBytes", "The quota must be at least 1 MiB and at most 1 PiB.")
	}
	if s.ServerQuotaBytes < minSealLimit || s.ServerQuotaBytes > maxQuota {
		return Invalid("serverQuotaBytes", "The quota must be at least 1 MiB and at most 1 PiB.")
	}
	return nil
}

func (a *App) UpdateSettings(ctx context.Context, actor Caller, p SettingsPatch) (s store.Settings, err error) {
	err = a.adminTx(ctx, actor, func(q store.Queries) error {
		if s, err = q.Settings(ctx); err != nil {
			return err
		}
		var changes []string
		change(&changes, "registrationOpen", &s.RegistrationOpen, p.RegistrationOpen)
		change(&changes, "maxSealBytes", &s.MaxSealBytes, p.MaxSealBytes)
		change(&changes, "userQuotaBytes", &s.UserQuotaBytes, p.UserQuotaBytes)
		change(&changes, "serverQuotaBytes", &s.ServerQuotaBytes, p.ServerQuotaBytes)
		if len(changes) == 0 {
			return nil
		}
		if err := checkSettings(s); err != nil {
			return err
		}
		if err := q.UpdateSettings(ctx, s); err != nil {
			return err
		}
		return a.audit(ctx, q, actor.Username, "settings_changed", "", strings.Join(changes, ", "))
	})
	return s, err
}

func change[T comparable](log *[]string, name string, field, value *T) {
	if value != nil && *value != *field {
		*field = *value
		*log = append(*log, fmt.Sprintf("%s=%v", name, *value))
	}
}

// Audit returns a page of the audit log and where the next one starts.
func (a *App) Audit(ctx context.Context, before string) (_ []store.AuditEntry, next *string, err error) {
	id := int64(math.MaxInt64)
	if before != "" {
		if id, err = strconv.ParseInt(before, 10, 64); err != nil {
			return nil, nil, errBadCursor
		}
	}
	list, err := a.store.AuditPage(ctx, id, pageSize+1)
	list, next = page(list, func(e store.AuditEntry) string { return strconv.FormatInt(e.ID, 10) })
	return list, next, err
}

var errBadCursor = Invalid("before", "Send the value of next from the previous page.")

// page cuts a list that was read with one row too many, and returns the cursor
// for the rest, if there is any.
func page[T any](list []T, cursor func(T) string) ([]T, *string) {
	if len(list) <= pageSize {
		return list, nil
	}
	next := cursor(list[pageSize-1])
	return list[:pageSize], &next
}
