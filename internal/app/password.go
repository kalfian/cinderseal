package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// ArgonParams are the Argon2id cost parameters for new password hashes.
type ArgonParams struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
}

var defaultArgon = ArgonParams{MemoryKiB: 19 * 1024, Time: 2, Threads: 1}

// hasher hashes passwords. Its gate bounds how many hashes run at once, so a
// flood of logins cannot exhaust memory.
type hasher struct {
	params ArgonParams
	slots  chan struct{}
	wait   time.Duration
}

func newHasher(p ArgonParams) *hasher {
	return &hasher{params: p, slots: make(chan struct{}, min(4, max(2, runtime.NumCPU()))), wait: 3 * time.Second}
}

func (h *hasher) acquire(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, h.wait)
	defer cancel()
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		e := RateLimited(time.Second)
		e.Message = "The server is busy. Try again in a moment."
		return e
	}
}

var b64 = base64.RawStdEncoding

// hash returns a PHC string.
func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-h.slots }()
	salt := make([]byte, 16)
	rand.Read(salt)
	p := h.params
	key := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.MemoryKiB, p.Time, p.Threads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

func (h *hasher) verify(ctx context.Context, password, phc string) (bool, error) {
	p, salt, want, err := parsePHC(phc)
	if err != nil {
		return false, err
	}
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-h.slots }()
	got := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func parsePHC(phc string) (p ArgonParams, salt, key []byte, err error) {
	bad := errors.New("malformed password hash")
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return p, nil, nil, bad
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.MemoryKiB, &p.Time, &p.Threads); err != nil {
		return p, nil, nil, bad
	}
	// The upper bounds stop a crafted backup from making logins exhaust memory.
	if p.MemoryKiB < 8 || p.MemoryKiB > 256*1024 || p.Time < 1 || p.Time > 16 || p.Threads < 1 || p.Threads > 16 {
		return p, nil, nil, bad
	}
	salt, err1 := b64.DecodeString(parts[4])
	key, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(salt) < 8 || len(key) != 32 {
		return p, nil, nil, bad
	}
	return p, salt, key, nil
}

// NewToken returns a 256-bit random token and the hash to store for it.
func NewToken() (token string, hash []byte) {
	b := make([]byte, 32)
	rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// NewID returns a 128-bit random identifier.
func NewID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// newTempPassword returns 100 random bits in base32, grouped for reading aloud.
func newTempPassword() string {
	s := rand.Text()
	return s[:5] + "-" + s[5:10] + "-" + s[10:15] + "-" + s[15:20]
}
