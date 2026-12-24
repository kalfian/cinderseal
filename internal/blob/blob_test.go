package blob

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const id = "AAAAAAAAAAAAAAAAAAAA-_"

func TestLifecycle(t *testing.T) {
	data := t.TempDir()
	s, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	files := func(want ...string) {
		t.Helper()
		if got, err := s.Files(); err != nil || !slices.Equal(got, want) {
			t.Fatalf("files %v, %v; want %v", got, err, want)
		}
	}
	w, err := s.Create(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(id); err == nil {
		t.Error("created the same blob twice")
	}
	w.Write([]byte("data"))
	if _, err := s.Open(id); err == nil {
		t.Error("an unfinished blob is readable")
	}
	files()
	if err := w.Commit(); err != nil {
		t.Fatal(err)
	}
	files() // still hidden: the row does not exist yet
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	files(id)
	path := filepath.Join(data, "blobs", id)
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
		t.Error(st, err)
	}
	f, err := s.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := s.Remove(id); err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(f); err != nil || !bytes.Equal(b, []byte("data")) {
		t.Errorf("an open download broke: %q, %v", b, err)
	}
	if err := s.Remove(id); err != nil {
		t.Error("removing twice:", err)
	}

	w, _ = s.Create(id)
	w.Write([]byte("x"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	files()
	if _, err := os.Stat(path + tempSuffix); err == nil {
		t.Error("an aborted upload left its file")
	}

	// A crash leaves temporary files. Foreign files are not ours to touch.
	os.WriteFile(path+tempSuffix, nil, 0o600)
	os.WriteFile(filepath.Join(data, "blobs", "README"), nil, 0o600)
	files(id)
	if err := s.Remove(id); err != nil {
		t.Fatal(err)
	}
	files()
}

func TestBadIDs(t *testing.T) {
	data := t.TempDir()
	s, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", ".", "..", "../cinderseal.db", strings.Repeat("a", 21), strings.Repeat("a", 23),
		"../" + strings.Repeat("a", 19), strings.Repeat("a", 21) + "/", strings.Repeat("a", 22) + "\n", strings.Repeat("a", 21) + "\x00"} {
		_, createErr := s.Create(bad)
		_, openErr := s.Open(bad)
		if createErr != errBadID || openErr != errBadID || s.Remove(bad) != errBadID {
			t.Errorf("%q passed", bad)
		}
	}
}
