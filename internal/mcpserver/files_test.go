package mcpserver

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testDir(t *testing.T) (*fileDir, string) {
	t.Helper()
	parent := t.TempDir()
	dir := filepath.Join(parent, "files")
	check(t, os.Mkdir(dir, 0o700))
	check(t, os.WriteFile(filepath.Join(parent, "outside"), []byte("OUTSIDE"), 0o600))
	d, err := openFileDir(dir)
	check(t, err)
	t.Cleanup(func() { d.root.Close() })
	return d, dir
}

func TestReadStaysInside(t *testing.T) {
	d, dir := testDir(t)
	in := func(name string) string { return filepath.Join(dir, name) }
	check(t, os.Mkdir(in("sub"), 0o700))
	check(t, os.WriteFile(in("sub/a.txt"), []byte("hello"), 0o600))
	check(t, os.Symlink("sub/a.txt", in("inside-link")))
	check(t, os.Symlink("../outside", in("relative-link")))
	check(t, os.Symlink(filepath.Join(dir, "../outside"), in("absolute-link")))
	check(t, os.Symlink("..", in("dir-link")))
	check(t, os.Symlink("/dev/zero", in("device-link")))
	check(t, syscall.Mkfifo(in("fifo"), 0o600))
	socket, err := net.Listen("unix", in("socket"))
	check(t, err)
	defer socket.Close()

	for _, name := range []string{"sub/a.txt", "./sub/../sub/a.txt", "inside-link"} {
		f, err := d.read(name, 5)
		if err != nil || string(f.Data) != "hello" || f.Name != filepath.Base(name) {
			t.Errorf("%s: %+v, %v", name, f, err)
		}
	}
	if _, err := d.read("sub/a.txt", 4); err == nil {
		t.Error("read more than the limit")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, name := range []string{"", ".", "..", "sub", "missing", "../outside", "sub/../../outside", "../files/sub/a.txt",
			in("sub/a.txt"), "/etc/passwd", "relative-link", "absolute-link", "dir-link/outside", "device-link", "fifo", "socket"} {
			if f, err := d.read(name, 1<<20); err == nil {
				t.Errorf("read %q: %q", name, f.Data)
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("reading blocks")
	}
}

func TestSaveNeverReplaces(t *testing.T) {
	d, dir := testDir(t)
	in := func(name string) string { return filepath.Join(dir, name) }
	check(t, os.WriteFile(in("a.txt"), []byte("old"), 0o644))
	check(t, os.Symlink("../outside", in("a-2.txt")))
	check(t, os.Symlink("../planted", in("link")))
	for _, tc := range [][2]string{{"a.txt", "a-3.txt"}, {"a.txt", "a-4.txt"}, {"link", "link-2"}, {"../outside", "outside"}, {".envrc", "envrc"}} {
		name, err := d.save(tc[0], []byte("new"))
		if err != nil || name != tc[1] {
			t.Errorf("%s is saved as %q, %v", tc[0], name, err)
			continue
		}
		info, err := os.Lstat(in(name))
		check(t, err)
		if data, _ := os.ReadFile(in(name)); info.Mode() != 0o600 || string(data) != "new" {
			t.Errorf("%s: %v %q", name, info.Mode(), data)
		}
	}
	for path, want := range map[string]string{in("a.txt"): "old", filepath.Join(dir, "../outside"): "OUTSIDE"} {
		if data, _ := os.ReadFile(path); string(data) != want {
			t.Errorf("%s changed to %q", path, data)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "../planted")); err == nil {
		t.Error("wrote through a symbolic link")
	}
	before, _ := os.ReadDir(dir)
	check(t, d.checkWritable())
	if after, _ := os.ReadDir(dir); len(after) != len(before) {
		t.Error("checkWritable leaves a file behind")
	}
}

func TestDiskName(t *testing.T) {
	for in, want := range map[string]string{
		"r\u00e9sum\u00e9.pdf": "r\u00e9sum\u00e9.pdf", "..": "file", ".": "file", "": "file", "a/b\\c": "a_b_c", "a:b?.txt": "a_b_.txt", "--public": "public",
		"$(touch x)';`id`&.txt": "touch_x____id__.txt",
		"a\u200b\n.txt":         "a__.txt", ".git": "git", "a.txt. ": "a.txt",
	} {
		if got := diskName(in); got != want {
			t.Errorf("%q becomes %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{strings.Repeat("\u5c65", 251) + ".pdf", strings.Repeat("x", 255), "x." + strings.Repeat("\u5c65", 253)} {
		if got := diskName(in); len(got) > 80 || !utf8.ValidString(got) || strings.HasSuffix(in, ".pdf") != strings.HasSuffix(got, ".pdf") {
			t.Errorf("%q becomes %q", in, got)
		}
	}
}

func TestOpenFileDir(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	check(t, os.WriteFile(file, nil, 0o600))
	for _, path := range []string{".", "files", "~/files", file, file + "-missing"} {
		if _, err := openFileDir(path); err == nil {
			t.Error("accepted", path)
		}
	}
}
