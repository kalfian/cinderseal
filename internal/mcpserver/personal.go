package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
)

// A personal password is a seal password that a person chose once and stored
// in a file on the computer of the agent. Seals made with it need no password
// in the conversation: the agent passes on the link, and the person knows the
// rest.

const (
	personalEnv = "CINDERSEAL_PASSWORD_FILE"
	// minPersonal is more than the 8 characters of other seal passwords,
	// because this one is chosen by hand and protects many seals.
	minPersonal = 14
	maxPersonal = 256
)

// personalFile is the place of the personal password.
type personalFile struct {
	path string // "": there is none
	// optional is set for the standard place, which may be empty. A file that
	// the user named must exist: falling back to a generated password would
	// put one into the conversation that the user meant to keep out.
	optional bool
}

// findPersonal returns the file that personalEnv names, or the standard one.
func findPersonal(getenv func(string) string) personalFile {
	if path := getenv(personalEnv); path != "" {
		return personalFile{path: path}
	}
	return personalFile{path: standardFile(getenv, "password"), optional: true}
}

// standardFile is the place of a private file of the user. It depends on as little as possible, because a program that
// looks elsewhere than "cinderseal password" would print generated passwords.
// So it ignores XDG_CONFIG_HOME, which not every process has.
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

// read returns the personal password, or "" if none is set up.
func (p personalFile) read() (string, error) {
	if p.path == "" {
		return "", nil
	}
	if p.optional {
		if _, err := os.Lstat(p.path); errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
	}
	data, err := p.load()
	if err != nil {
		return "", fmt.Errorf("the personal password (%s) cannot be used: %w", personalEnv, err)
	}
	return data, nil
}

func (p personalFile) load() (string, error) {
	data, err := readPrivate(p.path, 4*maxPersonal+2)
	if err != nil {
		return "", err
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	return password, checkPersonal(password)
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

func checkPersonal(password string) error {
	switch n := utf8.RuneCountInString(password); {
	case !utf8.ValidString(password) || strings.ContainsFunc(password, func(r rune) bool { return !unicode.IsPrint(r) }):
		return errors.New("the password must be one line of characters that can be typed")
	case strings.TrimSpace(password) != password:
		return errors.New("the password must not start or end with a space")
	case n < minPersonal || n > maxPersonal:
		return fmt.Errorf("the password must have %d to %d characters. Several random words are a good choice", minPersonal, maxPersonal)
	}
	return nil
}

// SetPassword runs "cinderseal password [file]". It only reads from a
// terminal, so that the password does not pass through an agent.
func SetPassword(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) error {
	f, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return errors.New("run this yourself in a terminal: a personal password must not pass through an AI agent or a script")
	}
	path := standardFile(getenv, "password")
	if len(args) > 0 {
		var err error
		if path, err = filepath.Abs(args[0]); err != nil {
			return err
		}
	} else if path == "" {
		return errors.New("there is no home directory: name a file")
	} else if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s already exists. Delete it first to choose a new password", path)
	}
	fmt.Fprintln(stderr, "You will type this password whenever you open a seal from your agent. Do not use the password of an account.")
	password, err := readStdin(ctx, f, stderr, "New personal password", 4*maxPersonal)
	if err != nil {
		return err
	}
	if err := checkPersonal(password); err != nil {
		return err
	}
	again, err := readStdin(ctx, f, stderr, "Repeat it", 4*maxPersonal)
	if err != nil {
		return err
	}
	if again != password {
		return errors.New("the passwords differ, nothing was saved")
	}
	if _, err := writeNew(path, password); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Saved in", path)
	if len(args) > 0 {
		fmt.Fprintf(stdout, "It only counts where %s holds this path.\n", personalEnv)
	} else if getenv(personalEnv) != "" {
		fmt.Fprintf(stdout, "Here %s names another file, which counts instead.\n", personalEnv)
	}
	return nil
}
