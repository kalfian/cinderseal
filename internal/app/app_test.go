package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kalfian/cinderseal/internal/blob"
	"github.com/kalfian/cinderseal/internal/store"
)

func newApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	blobs, err := blob.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(st, Options{Blobs: blobs, Argon: ArgonParams{8, 1, 1}})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func setup(t *testing.T, a *App) User {
	t.Helper()
	token, err := a.NewSetupToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	in, err := a.Setup(t.Context(), token, "admin", "admin-password")
	if err != nil {
		t.Fatal(err)
	}
	return in.User
}

func TestBackupRestore(t *testing.T) {
	ctx := t.Context()
	src := newApp(t)
	admin := setup(t, src)
	_, temp, err := src.CreateUser(ctx, admin, "alice", "user")
	if err != nil {
		t.Fatal(err)
	}
	quota := int64(7 << 20)
	open := true
	if _, err := src.UpdateSettings(ctx, admin, SettingsPatch{RegistrationOpen: &open, UserQuotaBytes: &quota}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := src.Backup(ctx, path); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
	if err := src.Backup(ctx, path); !errors.Is(err, os.ErrExist) {
		t.Errorf("overwrote a file: %v", err)
	}
	if err := src.Restore(ctx, path); err == nil {
		t.Error("restored over existing users")
	}

	dst := newApp(t)
	if err := dst.Restore(ctx, path); err != nil {
		t.Fatal(err)
	}
	want, _ := src.store.Users(ctx)
	got, _ := dst.store.Users(ctx)
	if len(got) != 2 {
		t.Fatalf("%d users", len(got))
	}
	for i := range want {
		w, g := want[i], got[i]
		sameTemp := (w.TempPasswordExpiresAt == nil) == (g.TempPasswordExpiresAt == nil) &&
			(w.TempPasswordExpiresAt == nil || w.TempPasswordExpiresAt.Equal(*g.TempPasswordExpiresAt))
		sameLogin := (w.LastLoginAt == nil) == (g.LastLoginAt == nil) && (w.LastLoginAt == nil || w.LastLoginAt.Equal(*g.LastLoginAt))
		if !sameTemp || !sameLogin || !w.CreatedAt.Equal(g.CreatedAt) {
			t.Errorf("times differ: %+v %+v", w, g)
		}
		w.TempPasswordExpiresAt, g.TempPasswordExpiresAt, w.LastLoginAt, g.LastLoginAt = nil, nil, nil, nil
		if w != g {
			t.Errorf("got %+v, want %+v", g, w)
		}
	}
	if s, _ := dst.Settings(ctx); !s.RegistrationOpen || s.UserQuotaBytes != quota {
		t.Errorf("settings %+v", s)
	}
	if _, err := dst.Login(ctx, "admin", "admin-password"); err != nil {
		t.Error(err)
	}
	if in, err := dst.Login(ctx, "alice", temp); err != nil || !in.User.MustChangePassword {
		t.Error(in, err)
	}

	raw, _ := os.ReadFile(path)
	for name, bad := range map[string]string{
		"not JSON":      "x",
		"version":       strings.Replace(string(raw), `"version": 1`, `"version": 2`, 1),
		"unknown field": strings.Replace(string(raw), `"version": 1`, `"version": 1, "x": 1`, 1),
		"no admin":      strings.Replace(string(raw), `"role": "admin"`, `"role": "user"`, 1),
		"role":          strings.Replace(string(raw), `"role": "user"`, `"role": "root"`, 1),
		"username":      strings.Replace(string(raw), `"alice"`, `"Al ice"`, 1),
		"duplicate":     strings.Replace(string(raw), `"alice"`, `"admin"`, 1),
		"hash cost":     strings.Replace(string(raw), "$m=8,", "$m=99999999,", 1),
		"settings":      strings.Replace(string(raw), `"maxSealBytes": 20971520`, `"maxSealBytes": 1`, 1),
		"trailing data": string(raw) + "{}",
	} {
		if bad == string(raw) {
			t.Fatalf("%s: replacement did not match", name)
		}
		p := filepath.Join(t.TempDir(), "bad.json")
		os.WriteFile(p, []byte(bad), 0o600)
		empty := newApp(t)
		if err := empty.Restore(ctx, p); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if n, _ := empty.store.CountUsers(ctx); n != 0 {
			t.Errorf("%s: left %d users", name, n)
		}
	}
}

func TestHashGate(t *testing.T) {
	h := newHasher(ArgonParams{8, 1, 1})
	h.wait = 10 * time.Millisecond
	phc, err := h.hash(context.Background(), "password")
	if err != nil {
		t.Fatal(err)
	}
	for range cap(h.slots) {
		h.slots <- struct{}{}
	}
	var e *Error
	if _, err := h.verify(context.Background(), "password", phc); !errors.As(err, &e) || e.Code != "rate_limited" {
		t.Fatalf("full gate: %v", err)
	}
	<-h.slots
	for password, want := range map[string]bool{"password": true, "Password": false} {
		if ok, err := h.verify(context.Background(), password, phc); ok != want || err != nil {
			t.Errorf("%s: %v %v", password, ok, err)
		}
	}
}

// Unknown users must cost the same hash as known ones.
func TestDummyHashUsesCurrentCost(t *testing.T) {
	a := newApp(t)
	p, _, _, err := parsePHC(a.dummyHash)
	if err != nil || p != a.hasher.params {
		t.Fatal(p, err)
	}
	for range cap(a.hasher.slots) {
		a.hasher.slots <- struct{}{}
	}
	a.hasher.wait = time.Millisecond
	var e *Error
	if _, err := a.Login(t.Context(), "nobody", "password"); !errors.As(err, &e) || e.Code != "rate_limited" {
		t.Fatalf("login of an unknown user skipped the hash: %v", err)
	}
}

func TestCleanupSessions(t *testing.T) {
	a := newApp(t)
	setup(t, a)
	in, err := a.Login(t.Context(), "admin", "admin-password")
	if err != nil {
		t.Fatal(err)
	}
	real := a.now
	a.now = func() time.Time { return real().Add(sessionTTL + time.Second) }
	if err := a.Cleanup(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.now = real
	if _, err := a.SessionUser(t.Context(), in.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("expired session row still there:", err)
	}
}

// The HTTP layer authenticates before the transaction starts; an admin who
// lost the role in between must not act on it any more.
func TestStaleAdmin(t *testing.T) {
	a := newApp(t)
	admin := setup(t, a)
	bob, _, err := a.CreateUser(t.Context(), admin, "bob", "admin")
	if err != nil {
		t.Fatal(err)
	}
	role, disabled := "user", true
	if _, err := a.UpdateUser(t.Context(), admin, bob.ID, &role, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.CreateUser(t.Context(), bob.User, "eve", "admin"); !errors.Is(err, ErrForbidden) {
		t.Errorf("demoted admin: %v", err)
	}
	role = "admin"
	if _, err := a.UpdateUser(t.Context(), admin, bob.ID, &role, &disabled); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DeleteUser(t.Context(), bob.User, admin.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("disabled admin: %v", err)
	}
}

// Holding every hash slot parks all callers between the first check and the
// transaction, so only the check inside the transaction can pick one winner.
func TestSetupHasOneWinner(t *testing.T) {
	a := newApp(t)
	token, err := a.NewSetupToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for range cap(a.hasher.slots) {
		a.hasher.slots <- struct{}{}
	}
	const n = 5
	results := make(chan error, n)
	for i := range n {
		go func() {
			_, err := a.Setup(t.Context(), token, "admin"+string(rune('a'+i)), "admin-password")
			results <- err
		}()
	}
	time.Sleep(100 * time.Millisecond)
	for range cap(a.hasher.slots) {
		<-a.hasher.slots
	}
	won := 0
	for range n {
		if err := <-results; err == nil {
			won++
		} else if !errors.Is(err, ErrSetupDone) {
			t.Error(err)
		}
	}
	if users, _ := a.store.CountUsers(t.Context()); won != 1 || users != 1 {
		t.Fatalf("%d winners, %d users", won, users)
	}
}
