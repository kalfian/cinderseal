package mcpserver

import (
	"errors"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"syscall"
)

// standardFile is the place of a private file of the user. It ignores
// XDG_CONFIG_HOME, which not every process has: an agent must find what
// "cinderseal login" saved in a terminal.
func standardFile(getenv func(string) string, name string) string {
	dir := getenv("HOME")
	if runtime.GOOS == "windows" {
		dir = getenv("LocalAppData") // AppData can be copied to other computers
	}
	if !filepath.IsAbs(dir) {
		return ""
	}
	if runtime.GOOS != "windows" {
		dir = filepath.Join(dir, ".config")
	}
	return filepath.Join(dir, "cinderseal", name)
}

// WithHome adds HOME from the user database for processes without it, such as
// services.
func WithHome(getenv func(string) string) func(string) string {
	return func(name string) string {
		value := getenv(name)
		if name == "HOME" && value == "" {
			if u, err := user.Current(); err == nil {
				return u.HomeDir
			}
		}
		return value
	}
}

// readPrivate returns at most limit+1 bytes of a file that only the user can
// read.
func readPrivate(path string, limit int64) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("the path must be absolute")
	}
	// Checked before opening, because opening a device can have side effects.
	// The checks that count are on the opened file, which cannot be replaced.
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("it is not a regular file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err = f.Stat(); err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("it is not a regular file")
	}
	if err := checkPrivate(info); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(f, limit+1))
}
