package mcpserver

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kalfian/cinderseal/internal/mcpserver/servertest"
)

// signedIn returns a terminal without variables, and the path of its account.
func signedIn(t *testing.T) (c terminal, path, token string) {
	if runtime.GOOS == "windows" {
		t.Skip("uses HOME")
	}
	srv := servertest.Start(t, nil)
	token = srv.Token("seals:read", "seals:write", "seals:open")
	c = terminal{t, map[string]string{"HOME": t.TempDir()}}
	var out bytes.Buffer
	check(t, login(t.Context(), srv.URL, token, c.getenv, &out))
	if strings.Contains(out.String(), token) || !strings.Contains(out.String(), "Signed in as") {
		t.Error("login printed", &out)
	}
	return c, filepath.Join(c.env["HOME"], ".config", "cinderseal", "account"), token
}

func (c terminal) getenv(k string) string { return c.env[k] }

func TestLogin(t *testing.T) {
	c, path, token := signedIn(t)
	for name, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700, filepath.Join(c.env["HOME"], "received"): 0o700} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != want {
			t.Error(name, info, err)
		}
	}
	made := c.sealed("content")
	if _, _, err := c.open(made.Password, made.Link, "--dir", t.TempDir()); err != nil {
		t.Error(err)
	}
	var out, log bytes.Buffer
	check(t, Run(t.Context(), c.getenv, io.NopCloser(strings.NewReader("")), &out, &log, "test"))

	// A refused token must not replace the working one.
	saved, err := settings(c.getenv)
	check(t, err)
	other := "cs_" + strings.Repeat("x", 43)
	if err := login(t.Context(), saved.URL, other, c.getenv, &out); err == nil || strings.Contains(err.Error(), other) {
		t.Error("accepted a wrong token:", err)
	}
	if again, err := settings(c.getenv); err != nil || again.Token != token {
		t.Error("the saved account changed:", err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".account-*")); len(left) > 0 {
		t.Error("left files behind:", left)
	}

	check(t, Logout(c.getenv, &out))
	if _, _, err := c.seal("x"); err == nil || !strings.Contains(err.Error(), "cinderseal login") {
		t.Error(err)
	}
	if err := Logout(c.getenv, &out); err == nil {
		t.Error("logged out twice")
	}
}

func TestStatus(t *testing.T) {
	c, _, token := signedIn(t)
	saved, err := settings(c.getenv)
	check(t, err)
	status := func(address string, env map[string]string) (string, error) {
		var out bytes.Buffer
		err := Status(t.Context(), address, func(k string) string { return env[k] }, &out, "1.2.3")
		if text := out.String() + fmt.Sprint(err); strings.Contains(text, token) {
			t.Error("status shows the token:", text)
		}
		return out.String(), err
	}
	for _, address := range []string{"", saved.URL, saved.URL + "/"} {
		if out, err := status(address, c.env); err != nil || !strings.HasPrefix(out, "CinderSeal 1.2.3\nSigned in to "+saved.URL+" as ") {
			t.Errorf("%q: %s %v", address, out, err)
		}
	}
	for name, tt := range map[string]struct {
		address, want string
		env           map[string]string
	}{
		"no account":    {saved.URL, "not signed in. The user runs this in their own terminal: cinderseal login " + saved.URL, map[string]string{"HOME": t.TempDir()}},
		"no address":    {"", "not signed in", map[string]string{"HOME": t.TempDir()}},
		"other server":  {"https://seal.example.com", "Ask the user before", c.env},
		"no token":      {saved.URL, "does not accept", map[string]string{"CINDERSEAL_URL": saved.URL}},
		"refused token": {saved.URL, "does not accept", map[string]string{"CINDERSEAL_URL": saved.URL, "CINDERSEAL_TOKEN": "cs_" + strings.Repeat("x", 43)}},
	} {
		if _, err := status(tt.address, tt.env); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoginChecksTheFilesDirectory(t *testing.T) {
	c, _, token := signedIn(t)
	saved, err := settings(c.getenv)
	check(t, err)
	home := t.TempDir()
	check(t, os.WriteFile(filepath.Join(home, "received"), nil, 0o600))
	getenv := func(k string) string { return map[string]string{"HOME": home}[k] }
	if err := login(t.Context(), saved.URL, token, getenv, io.Discard); err == nil || !strings.Contains(err.Error(), "cannot hold files") {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config")); err == nil {
		t.Error("saved something anyway")
	}
	// A variable that hides the saved account must not stay a riddle.
	var out bytes.Buffer
	c.env["CINDERSEAL_TOKEN"] = token
	check(t, login(t.Context(), saved.URL, token, c.getenv, &out))
	if !strings.Contains(out.String(), "CINDERSEAL_TOKEN is set") {
		t.Error(&out)
	}
}

func TestLoginNeedsATerminal(t *testing.T) {
	var out bytes.Buffer
	err := Login(t.Context(), "https://seal.example.com", os.Getenv, strings.NewReader("anything\n"), &out, &out)
	if err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Error("took a token from a script:", err)
	}
}

// The saved token belongs to one server and must never reach another.
func TestSavedTokenStaysWithItsServer(t *testing.T) {
	c, _, token := signedIn(t)
	stranger := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Authorization"), token) {
			t.Error("sent the saved token to another server")
		}
		w.Write([]byte(`{}`))
	}))
	defer stranger.Close()
	c.env["CINDERSEAL_URL"] = stranger.URL
	if _, _, err := c.seal("x"); err == nil {
		t.Error("sealed without a token")
	}
	delete(c.env, "CINDERSEAL_URL")
	c.env["CINDERSEAL_TOKEN"] = "cs_" + strings.Repeat("x", 43)
	if _, _, err := c.seal("x"); err == nil || !strings.Contains(err.Error(), "Set both") {
		t.Error("mixed a variable with the saved account:", err)
	}
}

func TestUnusableAccount(t *testing.T) {
	c, path, token := signedIn(t)
	refused := func(want string) {
		t.Helper()
		if out, _, err := c.seal("x"); err == nil || out != "" || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), token) {
			t.Error(out, err)
		}
	}
	check(t, os.Chmod(path, 0o644))
	refused("chmod 600")
	check(t, os.WriteFile(path, []byte(token), 0o600))
	check(t, os.Chmod(path, 0o600))
	refused("damaged")
	check(t, os.Remove(path))
	target := filepath.Join(t.TempDir(), "elsewhere")
	check(t, os.WriteFile(target, []byte(token), 0o600))
	check(t, os.Symlink(target, path))
	refused("symbolic link")
	if err := Logout(c.getenv, io.Discard); err == nil || !strings.Contains(err.Error(), "nothing was deleted") {
		t.Error("claimed to delete a token that is still in", target, err)
	}
}

func TestAccountIsNeverSealed(t *testing.T) {
	c, path, token := signedIn(t)
	saved, err := settings(c.getenv)
	check(t, err)
	check(t, os.Link(path, filepath.Join(saved.FilesDir, "harmless.txt")))
	cl, a, err := newClient(c.getenv)
	check(t, err)
	s, err := New(Config{Client: cl, FilesDir: a.FilesDir, Account: path})
	check(t, err)
	if got := connectTo(t, s, a.FilesDir).fails("create_seal", obj{"textFile": "harmless.txt"}, "never sealed"); strings.Contains(got, token) {
		t.Error(got)
	}
	for _, dir := range []string{c.env["HOME"], filepath.Dir(path)} {
		if _, err := New(Config{Client: cl, FilesDir: dir, Account: path}); err == nil || !strings.Contains(err.Error(), "must not contain") {
			t.Errorf("%s: %v", dir, err)
		}
	}
}
