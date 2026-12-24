//go:build unix

package mcpserver

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// checkPrivate refuses a file that another user could have written or can read.
func checkPrivate(info fs.FileInfo) error {
	if info.Mode().Perm()&0o077 != 0 {
		return errors.New("other users can access the file: run chmod 600 on it")
	}
	if s, ok := info.Sys().(*syscall.Stat_t); !ok || int(s.Uid) != os.Geteuid() {
		return errors.New("the file belongs to another user")
	}
	return nil
}
