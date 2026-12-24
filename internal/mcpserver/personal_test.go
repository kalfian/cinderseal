package mcpserver

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kalfian/cinderseal/client"
	"github.com/kalfian/cinderseal/internal/mcpserver/servertest"
)

const personal = "several plain words"

func personalPath(t *testing.T, data string) string {
	path := filepath.Join(t.TempDir(), "password")
	check(t, os.WriteFile(path, []byte(data), 0o600))
	return path
}

func TestPersonalPasswordInATerminal(t *testing.T) {
	c := newTerminal(t)
	c.env[personalEnv] = personalPath(t, personal+"\n")
	out, log, err := c.seal("content")
	check(t, err)
	if strings.Contains(out+log, personal) || !strings.Contains(out, "your personal password") {
		t.Error(out, log)
	}
	first, second, other := c.sealed("one"), c.sealed("two"), c.sealed("three", "--random-password")
	if first.Password != "" || !strings.Contains(first.Advice, "Never ask for it") || len(other.Password) != 29 {
		t.Errorf("%+v %+v", first, other)
	}
	for _, run := range []func() (string, string, error){
		func() (string, string, error) { return c.open(personal, first.Link, "--dir", t.TempDir()) },
		func() (string, string, error) {
			return c.open(second.Link, "-", "--personal-password", "--dir", t.TempDir())
		},
		func() (string, string, error) { return c.open(other.Password, other.Link, "--dir", t.TempDir()) },
	} {
		if _, _, err := run(); err != nil {
			t.Error(err)
		}
	}

	// A broken setup must not silently print a generated password instead.
	c.env[personalEnv] = filepath.Join(t.TempDir(), "missing")
	if out, _, err := c.seal("x"); err == nil || out != "" || !strings.Contains(err.Error(), personalEnv) {
		t.Error(out, err)
	}
	c.env[personalEnv] = ""
	if _, _, err := c.open("", first.Link, "--personal-password", "--dir", t.TempDir()); err == nil || !strings.Contains(err.Error(), "needs "+personalEnv) {
		t.Error(err)
	}
}

func TestPersonalPasswordOverMCP(t *testing.T) {
	srv := servertest.Start(t, nil)
	c, err := client.New(srv.URL, client.WithToken(srv.Token("seals:read", "seals:write", "seals:open")))
	check(t, err)
	dir, path := t.TempDir(), personalPath(t, personal)
	s, err := New(Config{Client: c, FilesDir: dir, PasswordFile: path})
	check(t, err)
	a := connectTo(t, s, dir)

	res := a.call("create_seal", obj{"generateSecret": true})
	if res.IsError || strings.Contains(text(res), personal) {
		t.Fatal(text(res))
	}
	made := res.StructuredContent.(obj)
	if made["password"] != nil || !strings.Contains(made["advice"].(string), "Never ask for it") {
		t.Errorf("%v", made)
	}
	if res := a.call("open_seal", obj{"link": made["link"]}); res.IsError || strings.Contains(text(res), personal) {
		t.Error(text(res))
	}
	if made := a.ok("create_seal", obj{"generateSecret": true, "randomPassword": true}); len(made["password"].(string)) != 29 {
		t.Errorf("%v", made)
	}
	a.fails("create_seal", obj{"generateSecret": true, "password": personal}, "validating")
	check(t, os.Remove(path))
	a.fails("create_seal", obj{"generateSecret": true}, personalEnv)

	inside := filepath.Join(dir, "password")
	check(t, os.WriteFile(inside, []byte(personal), 0o600))
	if _, err := New(Config{Client: c, FilesDir: dir, PasswordFile: inside}); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Error("the agent could seal the personal password:", err)
	}
}

func TestReadPersonal(t *testing.T) {
	for data, want := range map[string]string{
		"too short":                       "14 to 256",
		strings.Repeat("a", 257):          "14 to 256",
		strings.Repeat("a", 5000):         "does not fit",
		" starts with a space":            "space",
		"two lines\nin one file":          "one line",
		"not text \xff\xfe in this file.": "one line",
		"":                                "14 to 256",
	} {
		if got, err := readPersonal(personalPath(t, data)); err == nil || got != "" || !strings.Contains(err.Error(), want) {
			t.Errorf("%.20q: %q %v", data, got, err)
		}
	}
	if got, err := readPersonal(personalPath(t, personal+"\r\n")); err != nil || got != personal {
		t.Error(got, err)
	}
	if runtime.GOOS != "windows" {
		path := personalPath(t, personal)
		check(t, os.Chmod(path, 0o640))
		if _, err := readPersonal(path); err == nil || !strings.Contains(err.Error(), "chmod 600") {
			t.Error(err)
		}
	}
	path := filepath.Join(t.TempDir(), "new")
	if err := SetPassword(path, strings.NewReader(personal+"\n"+personal+"\n"), os.Stdout, os.Stderr); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Error("took a personal password from a script:", err)
	}
}
