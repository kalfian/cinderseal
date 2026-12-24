package app

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/kalfian/cinderseal/internal/store"
)

const (
	blobOverhead = 65536          // docs/CRYPTO.md: manifest, padding, IV and tag
	minBlobBytes = 12 + 1024 + 16 // IV, one block of padded plaintext, tag

	// Running uploads are not part of the quotas yet, so their number bounds
	// the disk space they can take.
	maxUploads        = 32
	maxUploadsPerUser = 2

	// Burned seals keep a record but use no quota.
	maxSealsPerHour = 300
	maxActiveSeals  = 1000 // per user
)

// SealMeta describes a new seal. The server cannot check anything about the
// ciphertext except its size.
type SealMeta struct {
	CryptoVersion    int
	Label            string
	Access           string
	MaxViews         Optional[int64]
	ExpiresInSeconds int64
	Salt             string
	LinkProofHash    string
	OpenTokenHash    string
}

func (m SealMeta) seal() (s store.Seal, err error) {
	if m.CryptoVersion != cryptoVersion {
		return s, Invalid("cryptoVersion", "This crypto version is not supported.")
	}
	if err := errors.Join(checkLabel(m.Label), checkAccess(m.Access), checkMaxViews(m.MaxViews.Value)); err != nil {
		return s, err
	}
	if !m.MaxViews.Set {
		return s, Invalid("maxViews", "Send a view limit, or null for none.")
	}
	if m.ExpiresInSeconds < int64(minExpiry/time.Second) || m.ExpiresInSeconds > int64(MaxExpiry/time.Second) {
		return s, Invalid("expiresInSeconds", "The expiry must be 5 minutes to 30 days.")
	}
	s = store.Seal{Label: m.Label, Access: m.Access, CryptoVersion: m.CryptoVersion, MaxViews: m.MaxViews.Value}
	for _, f := range []struct {
		name, value string
		size        int
		dst         *[]byte
	}{
		{"salt", m.Salt, saltBytes, &s.Salt},
		{"linkProofHash", m.LinkProofHash, hashBytes, &s.LinkProofHash},
		{"openTokenHash", m.OpenTokenHash, hashBytes, &s.OpenTokenHash},
	} {
		b, ok := DecodeKey(f.value, f.size)
		if !ok {
			return s, Invalid(f.name, "The value must be unpadded base64url of the right length.")
		}
		*f.dst = b
	}
	return s, nil
}

// Upload is the permission to send one blob.
type Upload struct {
	a        *App
	owner    Caller
	seal     store.Seal
	lifetime time.Duration
	maxBlob  int64
}

// CheckUpload checks limits before any data is read, and returns how large the
// blob may be. blobBytes is a lower bound of its size, or 0.
func (a *App) CheckUpload(ctx context.Context, owner Caller, blobBytes int64) (maxBlob int64, err error) {
	set, err := a.store.Settings(ctx)
	if err != nil {
		return 0, err
	}
	maxBlob = set.MaxSealBytes + blobOverhead
	if blobBytes > maxBlob {
		return 0, ErrTooLarge
	}
	// Decided for good in Finish; this only avoids pointless uploads.
	return maxBlob, a.checkQuota(ctx, a.store.Queries, set, owner.ID, max(blobBytes, minBlobBytes))
}

// StartUpload checks the metadata and takes one of the few upload slots. Close
// the upload when done.
func (a *App) StartUpload(owner Caller, m SealMeta, maxBlob int64) (*Upload, error) {
	s, err := m.seal()
	if err != nil {
		return nil, err
	}
	s.ID, s.OwnerID = NewID(), owner.ID
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	running := 0
	for _, n := range a.uploads {
		running += n
	}
	if running >= maxUploads || a.uploads[owner.ID] >= maxUploadsPerUser {
		return nil, RateLimited(10 * time.Second)
	}
	a.uploads[owner.ID]++
	return &Upload{a, owner, s, time.Duration(m.ExpiresInSeconds) * time.Second, maxBlob}, nil
}

func (u *Upload) Close() {
	u.a.uploadMu.Lock()
	defer u.a.uploadMu.Unlock()
	if u.a.uploads[u.owner.ID]--; u.a.uploads[u.owner.ID] == 0 {
		delete(u.a.uploads, u.owner.ID)
	}
}

// checkQuota decides whether a user may add a seal of this size now.
func (a *App) checkQuota(ctx context.Context, q store.Queries, set store.Settings, ownerID string, add int64) error {
	now := a.now()
	oldest, err := q.NthLatestSeal(ctx, ownerID, maxSealsPerHour, now.Add(-time.Hour))
	if err == nil {
		return RateLimited(oldest.Add(time.Hour).Sub(now))
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	active, err := q.CountActiveSeals(ctx, ownerID, now)
	if err != nil {
		return err
	}
	if active >= maxActiveSeals {
		return ErrSealLimit
	}
	user, total, err := q.UsedBytes(ctx, ownerID)
	switch {
	case err != nil:
		return err
	case user+add > set.UserQuotaBytes:
		return ErrUserQuota
	case total+add > set.ServerQuotaBytes:
		return ErrServerQuota
	}
	return nil
}

// Finish stores the blob and then the seal. An *Error from blob is returned as
// it is.
func (u *Upload) Finish(ctx context.Context, blob io.Reader) (out Seal, err error) {
	a, s := u.a, u.seal
	w, err := a.blobs.Create(s.ID)
	if err != nil {
		return out, err
	}
	defer w.Close() // last, so cleanup cannot take the file for an orphan before the row exists
	if s.SizeBytes, err = io.Copy(w, io.LimitReader(blob, u.maxBlob+1)); err != nil {
		return out, err
	}
	if s.SizeBytes > u.maxBlob {
		return out, ErrTooLarge
	}
	if s.SizeBytes < minBlobBytes {
		return out, Invalid("blob", "The encrypted data is too short.")
	}
	if err = w.Commit(); err == nil {
		err = a.store.Tx(ctx, func(q store.Queries) error {
			out, err = a.insertSeal(ctx, q, u.owner, s, u.lifetime)
			return err
		})
	}
	if err != nil {
		// A commit that reports a failure can still have succeeded.
		if _, lookup := a.store.SealByID(context.WithoutCancel(ctx), s.ID); errors.Is(lookup, store.ErrNotFound) {
			a.removeBlobs(ctx, s.ID)
		}
		return Seal{}, err
	}
	return out, nil
}

func (a *App) insertSeal(ctx context.Context, q store.Queries, owner Caller, s store.Seal, lifetime time.Duration) (Seal, error) {
	if err := a.recheck(ctx, q, owner); err != nil {
		return Seal{}, err
	}
	set, err := q.Settings(ctx)
	if err != nil {
		return Seal{}, err
	}
	if err := a.checkQuota(ctx, q, set, s.OwnerID, s.SizeBytes); err != nil {
		return Seal{}, err
	}
	now := a.now()
	s.CreatedAt, s.ExpiresAt = now, now.Add(lifetime)
	if err := q.InsertSeal(ctx, s); err != nil {
		return Seal{}, err
	}
	if err := q.AddSealEvent(ctx, s.ID, now, "created", ""); err != nil {
		return Seal{}, err
	}
	s, err = q.SealByID(ctx, s.ID)
	return ownSeal(s, now), err
}
