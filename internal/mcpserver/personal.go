package mcpserver

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

// readPersonal returns the personal password, or "" if no file is configured.
// Every problem is an error: falling back to a generated password would put
// one into the conversation that the user meant to keep out.
func readPersonal(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	password, err := func() (string, error) {
		if !filepath.IsAbs(path) {
			return "", errors.New("the path must be absolute")
		}
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
			return "", errors.New("other users can access the file: run chmod 600 on it")
		}
		file, err := readFile(path, 4*maxPersonal+2)
		if err != nil {
			return "", err
		}
		password := strings.TrimSuffix(strings.TrimSuffix(string(file.Data), "\n"), "\r")
		return password, checkPersonal(password)
	}()
	if err != nil {
		return "", fmt.Errorf("%s: %w", personalEnv, err)
	}
	return password, nil
}

func checkPersonal(password string) error {
	switch n := utf8.RuneCountInString(password); {
	case !utf8.ValidString(password) || strings.ContainsAny(password, "\r\n\x00"):
		return errors.New("the password must be one line of text")
	case strings.TrimSpace(password) != password:
		return errors.New("the password must not start or end with a space")
	case n < minPersonal || n > maxPersonal:
		return fmt.Errorf("the password must have %d to %d characters. Several random words are a good choice", minPersonal, maxPersonal)
	}
	return nil
}

// SetPassword runs "cinderseal password <file>". It only reads from a
// terminal, so that the password does not pass through an agent.
func SetPassword(path string, stdin io.Reader, stdout, stderr io.Writer) error {
	f, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return errors.New("run this yourself in a terminal: a personal password must not pass through an AI agent or a script")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s already exists. Delete it first to choose a new password", path)
	}
	fmt.Fprintln(stderr, "You will type this password whenever you open a seal from your agent. Do not use the password of an account.")
	password, err := readStdin(f, stderr, "New personal password", 4*maxPersonal)
	if err != nil {
		return err
	}
	if err := checkPersonal(password); err != nil {
		return err
	}
	again, err := readStdin(f, stderr, "Repeat it", 4*maxPersonal)
	if err != nil {
		return err
	}
	if again != password {
		return errors.New("the passwords differ, nothing was saved")
	}
	if _, err := writeNew(path, password); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Saved. Now set %s=%s for the agent.\n", personalEnv, path)
	return err
}
