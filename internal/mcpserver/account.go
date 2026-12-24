package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/term"

	"github.com/kalfian/cinderseal/client"
)

// account is what "cinderseal login" saves, so that no agent needs the API
// token in its own configuration.
type account struct {
	URL      string `json:"url"`
	Token    string `json:"token"`
	FilesDir string `json:"filesDir"`
}

const maxAccount = 16 << 10

var errNotSignedIn = errors.New("not signed in: the user runs \"cinderseal login https://seal.example.com\" in a terminal, with the address of their server, or sets CINDERSEAL_URL")

// settings returns the server, token and files directory to use. Variables and
// the saved account are never mixed: a saved token must not reach another
// server that a variable names.
func settings(getenv func(string) string) (account, error) {
	env := account{
		URL:      strings.TrimSpace(getenv("CINDERSEAL_URL")),
		Token:    strings.TrimSpace(getenv("CINDERSEAL_TOKEN")),
		FilesDir: strings.TrimSpace(getenv("CINDERSEAL_FILES_DIR")),
	}
	if env.URL != "" {
		return env, nil
	}
	if env.Token != "" {
		return account{}, errors.New("CINDERSEAL_URL is not set, but CINDERSEAL_TOKEN is. Set both, or neither to use the account of \"cinderseal login\"")
	}
	path := standardFile(getenv, "account")
	if path != "" {
		if err := notALink(path); errors.Is(err, fs.ErrNotExist) {
			path = ""
		} else if err != nil {
			return account{}, fmt.Errorf("the saved account cannot be used: %w", err)
		}
	}
	if path == "" {
		return account{}, errNotSignedIn
	}
	data, err := readPrivate(path, maxAccount)
	if err != nil {
		return account{}, fmt.Errorf("the saved account (%s) cannot be used: %w", path, err)
	}
	var saved account
	if err := json.Unmarshal(data, &saved); err != nil || saved.URL == "" || saved.Token == "" {
		return account{}, fmt.Errorf("the saved account (%s) is damaged: run \"cinderseal login\" again", path)
	}
	if env.FilesDir != "" {
		saved.FilesDir = env.FilesDir
	}
	return saved, nil
}

// Login runs "cinderseal login <address>". It only reads from a
// terminal, so that the token does not pass through an agent.
func Login(ctx context.Context, address string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) error {
	f, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return errors.New("run this yourself in a terminal: an API token must not pass through an AI agent or a script")
	}
	if _, err := client.New(address); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "Create an API token at %s/account/api and paste it here.\n", strings.TrimRight(address, "/"))
	token, err := readStdin(ctx, f, stderr, "API token", 1<<10)
	if err != nil {
		return err
	}
	return login(ctx, address, strings.TrimSpace(token), getenv, stdout)
}

// login checks the token with the server before it replaces a saved account.
func login(ctx context.Context, address, token string, getenv func(string) string, stdout io.Writer) error {
	path := standardFile(getenv, "account")
	if path == "" {
		return errors.New("there is no home directory to save the account in: set CINDERSEAL_URL and CINDERSEAL_TOKEN instead")
	}
	c, err := client.New(address, client.WithToken(token))
	if err != nil {
		return err
	}
	status, err := c.Status(ctx)
	if err != nil {
		return fmt.Errorf("nothing was saved: %w", err)
	}
	if status.User == nil {
		return errors.New("nothing was saved: the server does not accept this token")
	}
	home := getenv("HOME")
	if runtime.GOOS == "windows" {
		home = getenv("USERPROFILE")
	}
	if !filepath.IsAbs(home) {
		return errors.New("nothing was saved: there is no home directory")
	}
	files := filepath.Join(home, "received")
	if err := os.Mkdir(files, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("nothing was saved: %w", err)
	}
	dir, err := openFileDir(files)
	if err == nil {
		err = errors.Join(dir.checkWritable(), dir.root.Close())
	}
	if err != nil {
		return fmt.Errorf("nothing was saved, because %s cannot hold files: %w", files, err)
	}
	if err := notALink(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("nothing was saved: %w", err)
	}
	data, err := json.MarshalIndent(account{URL: address, Token: token, FilesDir: files}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := replacePrivate(path, append(data, '\n')); err != nil {
		return fmt.Errorf("nothing was saved: %w", err)
	}
	fmt.Fprintf(stdout, "Signed in as %s. The token is saved in %s, which only your user can read.\n", status.User.Username, path)
	fmt.Fprintf(stdout, "Agents save received files in %s, and can seal files from there.\n", files)
	fmt.Fprintln(stdout, "Restart agents that are already connected, so that they use this account.")
	for _, name := range []string{"CINDERSEAL_URL", "CINDERSEAL_TOKEN"} {
		if strings.TrimSpace(getenv(name)) != "" {
			fmt.Fprintf(stdout, "Here %s is set, so the saved account is not used. Remove the variable to use it.\n", name)
		}
	}
	return nil
}

// Status runs "cinderseal status [address]". Agents use it to see what is left
// to set up, so it never shows the token, and fails unless this computer is
// signed in, to address if that is given.
func Status(ctx context.Context, address string, getenv func(string) string, stdout io.Writer, version string) error {
	fmt.Fprintf(stdout, "CinderSeal %s\n", version)
	next := ""
	if address != "" {
		if _, err := client.New(address); err != nil {
			return err
		}
		next = fmt.Sprintf(". The user runs this in their own terminal: cinderseal login %s", address)
	}
	cfg, err := settings(getenv)
	if errors.Is(err, errNotSignedIn) && address != "" {
		return errors.New("not signed in" + next)
	} else if err != nil {
		return err
	}
	var opts []client.Option
	if cfg.Token != "" {
		opts = append(opts, client.WithToken(cfg.Token))
	}
	c, err := client.New(cfg.URL, opts...)
	if err != nil {
		return err
	}
	if address != "" {
		if want, err := client.New(address); err != nil || want.String() != c.String() {
			return fmt.Errorf("signed in to another server, %s. Ask the user before you replace that account%s", cfg.URL, next)
		}
	}
	status, err := c.Status(ctx)
	if e, ok := errors.AsType[*client.Error](err); ok && e.Code == "invalid_token" || err == nil && status.User == nil {
		return errors.New("the server does not accept the saved token: it is missing, expired or revoked" + next)
	} else if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Signed in to %s as %s\n", cfg.URL, status.User.Username)
	return nil
}

// Logout runs "cinderseal logout". The server only lets a signed-in person
// revoke tokens, not the token itself.
func Logout(getenv func(string) string, stdout io.Writer) error {
	path := standardFile(getenv, "account")
	if path == "" {
		return errors.New("there is no home directory")
	}
	if err := notALink(path); errors.Is(err, fs.ErrNotExist) {
		return errors.New("not signed in")
	} else if err != nil {
		return fmt.Errorf("nothing was deleted: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Deleted the saved token. It stays valid on the server until you revoke it there, under Menu > API & integrations. Agents that are connected keep the token until they restart.")
	return nil
}

// notALink refuses a symbolic link: replacing or deleting it would leave the
// token in the file that it points to.
func notALink(path string) error {
	info, err := os.Lstat(path)
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symbolic link. Delete it and the file that it points to", path)
	}
	return err
}

// replacePrivate writes a file that only the user can read, all or nothing.
func replacePrivate(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".account-*") // mode 0600
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
