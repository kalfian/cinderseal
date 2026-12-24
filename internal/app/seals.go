package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kalfian/cinderseal/internal/store"
)

const (
	MaxExpiry = 30 * 24 * time.Hour
	MaxViews  = 100

	minExpiry     = 5 * time.Minute
	maxLabel      = 100
	cryptoVersion = 1
	saltBytes     = 16
	hashBytes     = 32
)

// SealFacts is what both the owner and administrators see of a seal.
type SealFacts struct {
	ID         string     `json:"id"`
	Access     string     `json:"access"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	SizeBytes  int64      `json:"sizeBytes"`
	ViewCount  int64      `json:"viewCount"`
	MaxViews   *int64     `json:"maxViews"`
	BurnedAt   *time.Time `json:"burnedAt"`
	BurnReason *string    `json:"burnReason"`
}

type Seal struct {
	SealFacts
	Label string `json:"label"`
}

// AdminSeal has no label: administrators must not see it.
type AdminSeal struct {
	SealFacts
	Owner string `json:"owner"`
}

type SealList[T any] struct {
	Seals      []T   `json:"seals"`
	UsedBytes  int64 `json:"usedBytes"`
	QuotaBytes int64 `json:"quotaBytes"`
}

func expired(s store.Seal, now time.Time) bool { return !now.Before(s.ExpiresAt) }

func active(s store.Seal, now time.Time) bool { return s.BurnedAt == nil && !expired(s, now) }

func sealFacts(s store.Seal, now time.Time) SealFacts {
	f := SealFacts{ID: s.ID, Access: s.Access, Status: "active", CreatedAt: s.CreatedAt, ExpiresAt: s.ExpiresAt,
		SizeBytes: s.SizeBytes, ViewCount: s.ViewCount, MaxViews: s.MaxViews, BurnedAt: s.BurnedAt, BurnReason: s.BurnReason}
	if s.BurnedAt == nil && expired(s, now) { // cleanup has not run yet
		reason := store.BurnExpired
		f.BurnedAt, f.BurnReason = &s.ExpiresAt, &reason
	}
	if f.BurnedAt != nil {
		f.Status = "burned"
	}
	return f
}

func ownSeal(s store.Seal, now time.Time) Seal { return Seal{sealFacts(s, now), s.Label} }

func adminSeal(s store.Seal, now time.Time) AdminSeal { return AdminSeal{sealFacts(s, now), s.Owner} }

func mapSeals[T any](list []store.Seal, now time.Time, f func(store.Seal, time.Time) T) []T {
	out := make([]T, len(list))
	for i, s := range list {
		out[i] = f(s, now)
	}
	return out
}

func (a *App) Seals(ctx context.Context, owner User) (l SealList[Seal], err error) {
	set, err := a.store.Settings(ctx)
	if err != nil {
		return l, err
	}
	used, _, err := a.store.UsedBytes(ctx, owner.ID)
	if err != nil {
		return l, err
	}
	seals, err := a.store.SealsOf(ctx, owner.ID)
	return SealList[Seal]{mapSeals(seals, a.now(), ownSeal), used, set.UserQuotaBytes}, err
}

// AdminSealList is one page of the seals of everyone.
type AdminSealList struct {
	SealList[AdminSeal]
	Next *string `json:"next"`
}

// AllSeals returns the page after the cursor before, which is a creation time
// and an ID, because seals can be created in the same millisecond.
func (a *App) AllSeals(ctx context.Context, status, before string) (l AdminSealList, err error) {
	if status != "" && status != "active" && status != "burned" {
		return l, Invalid("status", `Status must be "active" or "burned".`)
	}
	created, id := int64(math.MaxInt64), ""
	if before != "" {
		at, rest, ok := strings.Cut(before, ".")
		if created, err = strconv.ParseInt(at, 10, 64); err != nil || !ok {
			return l, errBadCursor
		}
		id = rest
	}
	set, err := a.store.Settings(ctx)
	if err != nil {
		return l, err
	}
	_, used, err := a.store.UsedBytes(ctx, "")
	if err != nil {
		return l, err
	}
	now := a.now()
	seals, err := a.store.SealPage(ctx, status != "burned", now, time.UnixMilli(created), id, pageSize+1)
	seals, next := page(seals, func(s store.Seal) string { return fmt.Sprintf("%d.%s", s.CreatedAt.UnixMilli(), s.ID) })
	return AdminSealList{SealList[AdminSeal]{mapSeals(seals, now, adminSeal), used, set.ServerQuotaBytes}, next}, err
}

// ownedSeal hides the seals of other users.
func ownedSeal(ctx context.Context, q store.Queries, owner User, id string) (store.Seal, error) {
	s, err := q.SealByID(ctx, id)
	if err == nil && s.OwnerID != owner.ID {
		err = store.ErrNotFound
	}
	return s, appErr(err)
}

func (a *App) Seal(ctx context.Context, owner User, id string) (Seal, []store.SealEvent, error) {
	s, err := ownedSeal(ctx, a.store.Queries, owner, id)
	if err != nil {
		return Seal{}, nil, err
	}
	events, err := a.store.SealEvents(ctx, id)
	return ownSeal(s, a.now()), events, err
}

// Optional is a JSON field that tells null (Value is nil) from absent (Set is
// false).
type Optional[T any] struct {
	Set   bool
	Value *T
}

func (o *Optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.Value)
}

func checkLabel(s string) error {
	if utf8.RuneCountInString(s) > maxLabel {
		return Invalid("label", "Use at most 100 characters.")
	}
	return nil
}

func checkAccess(s string) error {
	if s != store.AccessPublic && s != store.AccessLogin {
		return Invalid("access", `Access must be "public" or "login".`)
	}
	return nil
}

func checkMaxViews(n *int64) error {
	if n != nil && (*n < 1 || *n > MaxViews) {
		return Invalid("maxViews", "The view limit must be 1 to 100, or null for none.")
	}
	return nil
}

// DecodeKey decodes a value of docs/CRYPTO.md: canonical, unpadded base64url
// of exactly n bytes.
func DecodeKey(s string, n int) ([]byte, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	// The decoder skips line breaks and accepts stray bits at the end.
	return b, err == nil && len(b) == n && base64.RawURLEncoding.EncodeToString(b) == s
}

// SealPatch holds the fields to change; nil leaves a field as it is.
type SealPatch struct {
	Label     *string
	Access    *string
	MaxViews  Optional[int64]
	ExpiresAt *time.Time
}

func (p SealPatch) check() error {
	if p.Label == nil && p.Access == nil && !p.MaxViews.Set && p.ExpiresAt == nil {
		return BadRequest("Send label, access, maxViews or expiresAt.")
	}
	if p.Label != nil {
		if err := checkLabel(*p.Label); err != nil {
			return err
		}
	}
	if p.Access != nil {
		if err := checkAccess(*p.Access); err != nil {
			return err
		}
	}
	return checkMaxViews(p.MaxViews.Value)
}

// apply changes s and reports whether anything is different.
func (p SealPatch) apply(s *store.Seal, now time.Time) (changed bool, err error) {
	if p.Label != nil && *p.Label != s.Label {
		s.Label, changed = *p.Label, true
	}
	if p.Access != nil && *p.Access != s.Access {
		s.Access, changed = *p.Access, true
	}
	if p.MaxViews.Set {
		old, limit := s.MaxViews, p.MaxViews.Value
		if limit != nil && *limit <= s.ViewCount {
			return false, Invalid("maxViews", "The view limit must be higher than the views already used.")
		}
		// Link and password may be in the same chat, and must stop working after the one view.
		if old != nil && *old == 1 && (limit == nil || *limit != 1) {
			return false, Invalid("maxViews", "A seal for one view keeps that limit. Create a new seal to allow more views.")
		}
		if (old == nil) != (limit == nil) || old != nil && *old != *limit {
			s.MaxViews, changed = limit, true
		}
	}
	if p.ExpiresAt != nil {
		t := p.ExpiresAt.Truncate(time.Millisecond) // the precision of the database
		if !t.After(now) || t.After(s.CreatedAt.Add(MaxExpiry)) {
			return false, Invalid("expiresAt", "The expiry must be in the future and at most 30 days after creation.")
		}
		if !t.Equal(s.ExpiresAt) {
			s.ExpiresAt, changed = t.UTC(), true
		}
	}
	return changed, nil
}

// UpdateSeal asks allow, which can refuse, only if there is something to change.
func (a *App) UpdateSeal(ctx context.Context, owner Caller, id string, p SealPatch, allow func() error) (out Seal, err error) {
	if err := p.check(); err != nil {
		return out, err
	}
	err = a.store.Tx(ctx, func(q store.Queries) error {
		if err := a.recheck(ctx, q, owner); err != nil {
			return err
		}
		s, err := ownedSeal(ctx, q, owner.User, id)
		if err != nil {
			return err
		}
		now := a.now()
		if !active(s, now) {
			return ErrSealBurned
		}
		oldAccess := s.Access
		changed, err := p.apply(&s, now)
		if err != nil {
			return err
		}
		out = ownSeal(s, now)
		if !changed {
			return nil
		}
		if err := allow(); err != nil {
			return err
		}
		if err := q.UpdateSeal(ctx, s); err != nil {
			return err
		}
		detail := ""
		if s.Access != oldAccess {
			detail = s.Access
		}
		return q.AddSealEvent(ctx, id, now, "updated", detail)
	})
	return out, err
}

// SetSealAccess is the only thing an administrator can change about a seal.
func (a *App) SetSealAccess(ctx context.Context, actor Caller, id, access string) (out AdminSeal, err error) {
	if err := checkAccess(access); err != nil {
		return out, err
	}
	err = a.adminTx(ctx, actor, func(q store.Queries) error {
		s, err := q.SealByID(ctx, id)
		if err != nil {
			return appErr(err)
		}
		now := a.now()
		if !active(s, now) {
			return ErrSealBurned
		}
		changed := s.Access != access
		s.Access = access
		out = adminSeal(s, now)
		if !changed {
			return nil
		}
		if err := q.UpdateSeal(ctx, s); err != nil {
			return err
		}
		if err := q.AddSealEvent(ctx, id, now, "admin_access_changed", access); err != nil {
			return err
		}
		return a.audit(ctx, q, actor.Username, "seal_access_changed", id, fmt.Sprintf("owner: %s, access: %s", s.Owner, access))
	})
	return out, err
}

// BurnSeal asks allow, which can refuse, only if there is something to burn.
func (a *App) BurnSeal(ctx context.Context, owner Caller, id string, allow func() error) (Seal, error) {
	var s store.Seal
	err := a.store.Tx(ctx, func(q store.Queries) (err error) {
		if err := a.recheck(ctx, q, owner); err != nil {
			return err
		}
		if s, err = ownedSeal(ctx, q, owner.User, id); err != nil {
			return err
		}
		var burned bool
		if s, burned, err = a.burn(ctx, q, s, store.BurnOwner, "burned"); err == nil && burned {
			err = allow()
		}
		return err
	})
	if err != nil {
		return Seal{}, err
	}
	a.downloads.cut(id)
	a.removeBlobs(ctx, id)
	return ownSeal(s, a.now()), nil
}

func (a *App) AdminBurnSeal(ctx context.Context, actor Caller, id string) (AdminSeal, error) {
	var s store.Seal
	err := a.adminTx(ctx, actor, func(q store.Queries) (err error) {
		if s, err = q.SealByID(ctx, id); err != nil {
			return appErr(err)
		}
		var burned bool
		s, burned, err = a.burn(ctx, q, s, store.BurnAdmin, "admin_burned")
		if err != nil || !burned {
			return err
		}
		return a.audit(ctx, q, actor.Username, "seal_burned", id, "owner: "+s.Owner)
	})
	if err != nil {
		return AdminSeal{}, err
	}
	a.downloads.cut(id)
	a.removeBlobs(ctx, id)
	return adminSeal(s, a.now()), nil
}

// burn ends a seal and all its tickets. The caller stops the downloads and
// removes the file after the commit. burned is false when nothing was left to end.
func (a *App) burn(ctx context.Context, q store.Queries, s store.Seal, reason, event string) (_ store.Seal, burned bool, err error) {
	now := a.now()
	if s.BurnedAt == nil && expired(s, now) {
		if err := a.expire(ctx, q, s); err != nil {
			return s, false, err
		}
		s, err = q.SealByID(ctx, s.ID)
		return s, false, err
	}
	// A seal whose views ran out is already burned, but may have valid tickets.
	tickets, err := q.DeleteTickets(ctx, s.ID, now)
	if err != nil {
		return s, false, err
	}
	if s.BurnedAt != nil && tickets == 0 {
		return s, false, nil
	}
	if s.BurnedAt == nil {
		if err := q.BurnSeal(ctx, s.ID, now, reason); err != nil {
			return s, false, err
		}
	}
	if err := q.AddSealEvent(ctx, s.ID, now, event, reason); err != nil {
		return s, false, err
	}
	s, err = q.SealByID(ctx, s.ID)
	return s, true, err
}

// expire burns a seal that is past its expiry, dated to that moment.
func (a *App) expire(ctx context.Context, q store.Queries, s store.Seal) error {
	_, err := q.DeleteTickets(ctx, s.ID, a.now())
	return errors.Join(err,
		q.BurnSeal(ctx, s.ID, s.ExpiresAt, store.BurnExpired),
		q.AddSealEvent(ctx, s.ID, s.ExpiresAt, "burned", store.BurnExpired))
}
