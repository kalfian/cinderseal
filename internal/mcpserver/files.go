package mcpserver

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/kalfian/cinderseal/client"
)

// fileDir is the only directory that tools read from and write to. os.Root
// keeps every access inside, also through symbolic links.
type fileDir struct {
	path string
	root *os.Root
	// private holds the paths of the personal password and the saved account.
	// They are never read as files to seal, whatever name they have here.
	private []string
}

func openFileDir(path string) (*fileDir, error) {
	// The working directory of an MCP server depends on the agent.
	if !filepath.IsAbs(path) {
		return nil, errors.New("it must be an absolute path")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	return &fileDir{path: path, root: root}, nil
}

// contains reports whether the file at path is inside the directory.
func (d *fileDir) contains(path string) bool {
	dir, err := filepath.EvalSymlinks(d.path)
	if err != nil {
		return true
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return true
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// read loads a regular file of at most limit bytes.
func (d *fileDir) read(name string, limit int64) (client.File, error) {
	if !filepath.IsLocal(name) {
		return client.File{}, fmt.Errorf("%q is not a relative path inside the files directory", name)
	}
	// Checked before opening, because opening a device can have side effects,
	// and again afterwards, because the file may have been replaced.
	info, err := d.root.Stat(name)
	if err != nil {
		return client.File{}, err
	}
	if !info.Mode().IsRegular() {
		return client.File{}, fmt.Errorf("%q is not a regular file", name)
	}
	f, err := d.root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0) // never waits for the writer of a pipe
	if err != nil {
		return client.File{}, err
	}
	defer f.Close()
	if info, err = f.Stat(); err != nil {
		return client.File{}, err
	}
	if !info.Mode().IsRegular() {
		return client.File{}, fmt.Errorf("%q is not a regular file", name)
	}
	for _, path := range d.private {
		if own, err := os.Stat(path); err == nil && os.SameFile(own, info) {
			return client.File{}, fmt.Errorf("%q holds the personal password or API token of the user and is never sealed", name)
		}
	}
	if info.Size() > limit {
		return client.File{}, fmt.Errorf("%q does not fit: this server accepts less text and files per seal", name)
	}
	data := make([]byte, info.Size())
	if _, err := io.ReadFull(f, data); err != nil {
		return client.File{}, fmt.Errorf("reading %q: %w", name, err)
	}
	if n, _ := f.Read(make([]byte, 1)); n > 0 {
		return client.File{}, fmt.Errorf("%q changed while it was read", name)
	}
	return client.File{Name: filepath.Base(name), Data: data}, nil
}

// checkWritable proves that a file can be saved.
func (d *fileDir) checkWritable() error {
	name, err := d.save("cinderseal-write-test", []byte("test"))
	if err != nil {
		return err
	}
	return d.root.Remove(name)
}

// save writes a new private file and returns its name. It never replaces a
// file and leaves nothing behind when it fails.
func (d *fileDir) save(name string, data []byte) (string, error) {
	name = diskName(name)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		// O_EXCL also refuses an existing symbolic link.
		f, err := d.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			name = stem + "-" + strconv.Itoa(i) + ext
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			return "", errors.Join(err, d.root.Remove(name))
		}
		return name, nil
	}
	return "", errors.New("too many files with this name exist")
}

// receivedName names an opened file. The sender chose the name, and it can end
// up in a shell command, in the agent's conversation, or next to programs that
// give files such as Makefile or CLAUDE.md a meaning. The prefix takes that
// meaning away, and also keeps the name from being read as an option.
func receivedName(name string) string { return "received-" + diskName(name) }

// diskName reduces a name to letters, digits and "._-", which are safe on all
// systems and in shell commands.
func diskName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.L, unicode.M, unicode.Nd) || strings.ContainsRune("._-", r) {
			return r
		}
		return '_'
	}, name)
	// No hidden files: many of them configure programs, such as .envrc.
	if name = strings.Trim(name, "._-"); name == "" {
		return "file"
	}
	// Short, so that a name cannot carry much text to the agent.
	const maxName, maxExt = 80, 20
	ext := filepath.Ext(name)
	if len(ext) > maxExt {
		ext = ""
	}
	return cut(strings.TrimSuffix(name, ext), maxName-len(ext)) + ext
}

// cut shortens s to at most n bytes without splitting a character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
