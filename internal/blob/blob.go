// Package blob stores ciphertext files.
package blob

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const tempSuffix = ".tmp"

// IDs become file names, so nothing else may pass.
var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

var errBadID = errors.New("blob: invalid ID")

// Store keeps one file per seal, named after the seal ID.
type Store struct {
	dir string

	mu      sync.Mutex
	writing map[string]bool // IDs with an open Writer
}

// Open uses (creating it if needed) the directory "blobs" in dataDir.
func Open(dataDir string) (*Store, error) {
	dir, err := filepath.Abs(filepath.Join(dataDir, "blobs"))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir, writing: map[string]bool{}}, os.Chmod(dir, 0o700)
}

func (s *Store) path(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", errBadID
	}
	return filepath.Join(s.dir, id), nil
}

// Writer writes a new blob to a temporary file. Until Close, Files does not
// list the blob, so cleanup leaves it alone; call Close only after the seal's
// row is stored.
type Writer struct {
	s    *Store
	id   string
	path string
	f    *os.File
}

func (s *Store) Create(id string) (*Writer, error) {
	path, err := s.path(id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(path+tempSuffix, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	s.writing[id] = true
	return &Writer{s: s, id: id, path: path, f: f}, nil
}

func (w *Writer) Write(p []byte) (int, error) { return w.f.Write(p) }

// Commit makes the blob durable under its final name.
func (w *Writer) Commit() error {
	err := errors.Join(w.f.Sync(), w.f.Close())
	w.f = nil
	if err == nil {
		err = os.Rename(w.path+tempSuffix, w.path)
	}
	if err != nil {
		return errors.Join(err, remove(w.path+tempSuffix))
	}
	return syncDir(w.s.dir)
}

// Close ends the upload. Without Commit it discards the data.
func (w *Writer) Close() error {
	var err error
	if w.f != nil {
		err = errors.Join(w.f.Close(), remove(w.path+tempSuffix))
		w.f = nil
	}
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	delete(w.s.writing, w.id)
	return err
}

// Open opens a blob for reading.
func (s *Store) Open(id string) (*os.File, error) {
	path, err := s.path(id)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	return f, withoutPath(err)
}

// withoutPath drops the path from an error, because errors are logged and seal
// IDs stay out of the log.
func withoutPath(err error) error {
	if e, ok := errors.AsType[*fs.PathError](err); ok {
		return fmt.Errorf("%s: %w", e.Op, e.Err)
	}
	return err
}

// Remove deletes a blob. A blob that does not exist is not an error.
func (s *Store) Remove(id string) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	return errors.Join(remove(path), remove(path+tempSuffix))
}

// Files lists the IDs of all files except those of open Writers. To find
// orphans, compare with rows read after this call: a listed upload has already
// stored its row or failed.
func (s *Store) Files() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	// Only after listing: an upload that ended in between is finished.
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for _, e := range entries {
		id := strings.TrimSuffix(e.Name(), tempSuffix)
		if idRe.MatchString(id) && !s.writing[id] {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func remove(path string) error {
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return withoutPath(err)
	}
	return nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
