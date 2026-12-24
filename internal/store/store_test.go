package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOpen(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "data ?#%") // must survive the DSN
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Hold several connections at once: each one needs the pragmas.
	for range 3 {
		c, err := s.sql.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		for pragma, want := range map[string]string{
			"journal_mode": "wal", "foreign_keys": "1", "busy_timeout": "5000", "secure_delete": "1", "synchronous": "2", "temp_store": "2",
		} {
			var got string
			if err := c.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(&got); err != nil || got != want {
				t.Errorf("%s = %q, %v; want %q", pragma, got, err, want)
			}
		}
	}

	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Errorf("data dir mode %v", st.Mode())
	}
	files, _ := os.ReadDir(dir)
	if len(files) < 2 {
		t.Errorf("expected database and WAL files, got %v", files)
	}
	for _, f := range files {
		if st, _ := f.Info(); st.Mode().Perm() != 0o600 {
			t.Errorf("%s mode %v", f.Name(), st.Mode())
		}
	}
}

// An instance from before API tokens keeps its data.
func TestMigrateFromVersion1(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	first, err := migrations.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(first) + `; INSERT INTO users (id, username, password_hash, role, created_at)
		VALUES ('u', 'alice', 'x', 'user', 1); PRAGMA user_version = 1`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if u, err := s.UserByID(ctx, "u"); err != nil || u.Username != "alice" {
		t.Error(u, err)
	}
	if err := s.InsertToken(ctx, APIToken{ID: "t", UserID: "u", Name: "n", Scopes: []string{"a", "b"}}, []byte{1}); err != nil {
		t.Error(err)
	}
}

// Sorting a long list would need temporary space.
func TestListsAreNotSorted(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for query, args := range map[string][]any{
		sealSelect + sealPage: {1, "", 1, 1, 1},
		sealSelect + "WHERE s.owner_id = ? ORDER BY s.created_at DESC, s.rowid DESC": {""},
		usageSelect + " ORDER BY u.username":                                         {1},
	} {
		rows, err := s.sql.QueryContext(ctx, "EXPLAIN QUERY PLAN "+query, args...)
		plan, err := collect(rows, err, func(r scanner) (line string, err error) {
			var skip int
			err = r.Scan(&skip, &skip, &skip, &line)
			return line, err
		})
		all := strings.Join(plan, "\n")
		if err != nil || strings.Contains(all, "TEMP B-TREE") || strings.Contains(all, "SCAN s") && !strings.Contains(all, "USING") {
			t.Errorf("%s\n%s, %v", query, all, err)
		}
	}
}

func TestSealEventsAreBounded(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.InsertUser(ctx, User{ID: "u", Username: "alice", Role: RoleUser}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if err := s.InsertSeal(ctx, Seal{ID: id, OwnerID: "u", Access: AccessPublic, Salt: []byte{1}, LinkProofHash: []byte{1}, OpenTokenHash: []byte{1}}); err != nil {
			t.Fatal(err)
		}
		if err := s.AddSealEvent(ctx, id, time.UnixMilli(0), "created", ""); err != nil {
			t.Fatal(err)
		}
	}
	for i := range maxSealEvents + 5 {
		if err := s.AddSealEvent(ctx, "a", time.UnixMilli(int64(i)), "updated", ""); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := s.SealEvents(ctx, "a")
	b, _ := s.SealEvents(ctx, "b")
	if len(a) != maxSealEvents || a[0].At.UnixMilli() != 5 || len(b) != 1 {
		t.Errorf("%d and %d events", len(a), len(b))
	}
}

func TestMigrateReopenAndNewerSchema(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	set, _ := s.Settings(ctx)
	if (set != Settings{false, 20 << 20, 500 << 20, 10 << 30}) {
		t.Errorf("defaults: %+v", set)
	}
	s.Close()

	if s, err = Open(ctx, dir); err != nil {
		t.Fatal("reopen:", err)
	}
	if _, err := s.sql.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err = Open(ctx, dir); err == nil {
		t.Fatal("opened a database from a newer version")
	}
}
