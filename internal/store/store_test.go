package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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
			"journal_mode": "wal", "foreign_keys": "1", "busy_timeout": "5000", "secure_delete": "1", "synchronous": "2",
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
