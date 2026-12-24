package mcpserver

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kalfian/cinderseal/internal/mcpserver/servertest"
)

type terminal struct {
	t   *testing.T
	env map[string]string
}

func (c terminal) seal(stdin string, args ...string) (stdout, stderr string, err error) {
	var out, log bytes.Buffer
	err = Seal(c.t.Context(), args, func(k string) string { return c.env[k] }, strings.NewReader(stdin), &out, &log)
	return out.String(), log.String(), err
}

func (c terminal) open(stdin string, args ...string) (stdout, stderr string, err error) {
	var out, log bytes.Buffer
	err = Open(c.t.Context(), args, func(k string) string { return c.env[k] }, strings.NewReader(stdin), &out, &log)
	return out.String(), log.String(), err
}

func (c terminal) sealed(stdin string, args ...string) createOut {
	c.t.Helper()
	out, _, err := c.seal(stdin, append(args, "--json")...)
	check(c.t, err)
	var made createOut
	check(c.t, json.Unmarshal([]byte(out), &made))
	return made
}

func newTerminal(t *testing.T) terminal {
	srv := servertest.Start(t, nil)
	return terminal{t, map[string]string{"CINDERSEAL_URL": srv.URL, "CINDERSEAL_TOKEN": srv.Token("seals:read", "seals:write", "seals:open")}}
}

func TestTerminalHandsOverAValue(t *testing.T) {
	c := newTerminal(t)
	const value = "example value from a pipe"
	out, log, err := c.seal(value + "\n")
	check(t, err)
	if strings.Contains(out+log, value) || !strings.Contains(out, "Opens 1 time(s) for users of this server") {
		t.Fatal(out, log)
	}
	var link, password string
	for line := range strings.Lines(out) {
		if v, ok := strings.CutPrefix(line, "Link:"); ok {
			link = strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(line, "Password:"); ok {
			password = strings.TrimSpace(v)
		}
	}
	if len(password) != 29 || strings.Contains(link, password) {
		t.Fatal(out)
	}
	dir := filepath.Join(t.TempDir(), "new")
	out, log, err = c.open(link+"\n"+password+"\n", "-", "--dir", dir)
	check(t, err)
	if strings.Contains(out+log, value) {
		t.Error("the content was printed")
	}
	if data, err := os.ReadFile(strings.TrimSpace(out)); err != nil || string(data) != value {
		t.Errorf("%q %v", data, err)
	}
	if _, _, err := c.open(password, "--dir", dir, link); err == nil {
		t.Error("the seal opened twice")
	}
}

func TestTerminalFilesAndOptions(t *testing.T) {
	c := newTerminal(t)
	src, dst := t.TempDir(), t.TempDir()
	path := filepath.Join(src, "app.conf")
	check(t, os.WriteFile(path, []byte("file data"), 0o600))
	linked := filepath.Join(t.TempDir(), "linked.conf")
	check(t, os.Symlink(path, linked))

	made := c.sealed("a note", path, linked, "-", "--views", "0", "--public", "--expires", "1h")
	if made.MaxViews != nil || made.Access != "public" {
		t.Errorf("%+v", made)
	}
	if _, _, err := c.open("", "--dir", dst, made.Link+"."+made.Password); err == nil || strings.Contains(err.Error(), made.Password) {
		t.Error("accepted a link that holds the password:", err)
	}
	out, log, err := c.open(made.Link+"\n"+made.Password+"\n", "--dir", dst, "-")
	check(t, err)
	paths := strings.Fields(out)
	if len(paths) != 3 || !strings.HasSuffix(paths[1], "app.conf") || !strings.HasSuffix(paths[2], "linked.conf") || log != "" {
		t.Fatalf("%q %q", out, log)
	}
	if data, err := os.ReadFile(paths[0]); err != nil || string(data) != "a note" {
		t.Errorf("%q %v", data, err)
	}

	saved := filepath.Join(dst, "generated")
	made = c.sealed("", "--generate", "--save", saved)
	secret, err := os.ReadFile(saved)
	check(t, err)
	out, _, err = c.open(made.Password, "--dir", dst, made.Link)
	check(t, err)
	if data, err := os.ReadFile(strings.TrimSpace(out)); err != nil || len(secret) != 29 || string(data) != string(secret) {
		t.Error("the saved and the sealed password differ")
	}
	if _, _, err := c.seal("", "--generate", "--save", saved); err == nil {
		t.Error("replaced a file")
	}
}

func TestTerminalRefusals(t *testing.T) {
	c := newTerminal(t)
	made := c.sealed("x")
	for name, run := range map[string]func() (string, string, error){
		"is empty":         func() (string, string, error) { return c.seal("\n") },
		"not text":         func() (string, string, error) { return c.seal("\xff\xfe") },
		"nothing was seal": func() (string, string, error) { return c.seal("", "missing-file") },
		"--generate":       func() (string, string, error) { return c.seal("x", "--save", "f") },
		"--views":          func() (string, string, error) { return c.seal("x", "--views", "101") },
		"--dir":            func() (string, string, error) { return c.open("x", made.Link) },
		"files cannot be saved": func() (string, string, error) {
			return c.open(made.Password, made.Link, "--dir", filepath.Join(t.TempDir(), "missing", "deeper"))
		},
		"wrong": func() (string, string, error) { return c.open("another one", made.Link, "--dir", t.TempDir()) },
	} {
		if out, _, err := run(); err == nil || out != "" || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %q %v", name, out, err)
		}
	}
	if out, _, err := c.open(made.Password, made.Link, "--dir", t.TempDir()); err != nil || !strings.HasSuffix(out, "received-text.txt\n") {
		t.Errorf("a refusal used the view: %q %v", out, err)
	}
	if _, help, err := c.seal("", "--help"); err != nil || !strings.Contains(help, "CINDERSEAL_URL") {
		t.Error(help, err)
	}
	c.env["CINDERSEAL_TOKEN"] = ""
	if _, _, err := c.seal("x"); err == nil || !strings.Contains(err.Error(), "CINDERSEAL_TOKEN") {
		t.Error(err)
	}
}
