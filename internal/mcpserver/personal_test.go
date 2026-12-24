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
	if _, _, err := c.open("", first.Link, "--personal-password", "--dir", t.TempDir()); err == nil || !strings.Contains(err.Error(), "cinderseal password") {
		t.Error(err)
	}
}

func TestPersonalPasswordOverMCP(t *testing.T) {
	srv := servertest.Start(t, nil)
	c, err := client.New(srv.URL, client.WithToken(srv.Token("seals:read", "seals:write", "seals:open")))
	check(t, err)
	dir, path := t.TempDir(), personalPath(t, personal)
	s, err := New(Config{Client: c, FilesDir: dir, Personal: personalFile{path: path}})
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
	other := a.ok("create_seal", obj{"generateSecret": true, "randomPassword": true})
	if msg := a.fails("open_seal", obj{"link": other["link"]}, "Never ask the user"); strings.Contains(msg, "ask the user\n") || strings.Contains(msg, personal) {
		t.Error(msg)
	}
	// Another name for the file does not let the agent seal it.
	if err := os.Link(path, filepath.Join(dir, "notes")); err != nil {
		t.Log("no hard links here:", err)
	} else {
		a.fails("create_seal", obj{"textFile": "notes", "randomPassword": true}, "never sealed")
	}
	check(t, os.Remove(path))
	a.fails("create_seal", obj{"generateSecret": true}, personalEnv)

	// The standard file: used from the moment it exists, then never missed
	// silently, and never created by the agent.
	home := t.TempDir()
	folder := filepath.Join(home, ".config", "cinderseal")
	check(t, os.MkdirAll(folder, 0o700))
	standard := findPersonal(func(k string) string { return map[string]string{"HOME": home}[k] })
	if _, err := New(Config{Client: c, FilesDir: folder, Personal: standard}); err == nil {
		t.Error("the agent could create the personal password")
	}
	check(t, os.WriteFile(standard.path, []byte(personal), 0o600))
	s, err = New(Config{Client: c, FilesDir: dir, Personal: standard})
	check(t, err)
	a = connectTo(t, s, dir)
	a.ok("create_seal", obj{"generateSecret": true})
	check(t, os.Remove(standard.path))
	a.fails("create_seal", obj{"generateSecret": true}, "cannot be used")

	inside := filepath.Join(dir, "password")
	check(t, os.WriteFile(inside, []byte(personal), 0o600))
	if _, err := New(Config{Client: c, FilesDir: dir, Personal: personalFile{path: inside}}); err == nil || !strings.Contains(err.Error(), "must not contain") {
		t.Error("the agent could seal the personal password:", err)
	}
}

func TestReadPersonal(t *testing.T) {
	for data, want := range map[string]string{
		"too short":                         "14 to 256",
		strings.Repeat("a", 257):            "14 to 256",
		strings.Repeat("a", 5000):           "14 to 256",
		" starts with a space":              "space",
		"two lines\nin one file":            "one line",
		"not text \xff\xfe in this file.":   "one line",
		"":                                  "14 to 256",
		"\ufeff" + "with a byte order mark": "one line",
		"with a tab\tin the middle":         "one line",
	} {
		if got, err := (personalFile{path: personalPath(t, data)}).read(); err == nil || got != "" || !strings.Contains(err.Error(), want) {
			t.Errorf("%.20q: %q %v", data, got, err)
		}
	}
	if got, err := (personalFile{path: personalPath(t, personal+"\r\n")}).read(); err != nil || got != personal {
		t.Error(got, err)
	}
	if runtime.GOOS != "windows" {
		path := personalPath(t, personal)
		check(t, os.Chmod(path, 0o640))
		if _, err := (personalFile{path: path}).read(); err == nil || !strings.Contains(err.Error(), "chmod 600") {
			t.Error(err)
		}
	}
	path := filepath.Join(t.TempDir(), "new")
	if err := SetPassword(t.Context(), []string{path}, os.Getenv, strings.NewReader(personal+"\n"+personal+"\n"), os.Stdout, os.Stderr); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Error("took a personal password from a script:", err)
	}
}

func TestStandardPersonalPassword(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses HOME")
	}
	c := newTerminal(t)
	home := t.TempDir()
	c.env["HOME"], c.env["XDG_CONFIG_HOME"] = home, t.TempDir()
	if made := c.sealed("x"); len(made.Password) != 29 {
		t.Errorf("%+v", made)
	}
	dir := filepath.Join(home, ".config", "cinderseal")
	check(t, os.MkdirAll(dir, 0o700))
	path := filepath.Join(dir, "password")
	check(t, os.WriteFile(path, []byte(personal), 0o600))
	if made := c.sealed("x"); made.Password != "" {
		t.Error("the standard file was ignored")
	}
	// A file that exists but cannot be used is an error, not a missing one.
	check(t, os.Chmod(path, 0o644))
	if out, _, err := c.seal("x"); err == nil || out != "" {
		t.Error(out)
	}
	check(t, os.Remove(path))
	check(t, os.Symlink(filepath.Join(home, "gone"), path))
	if out, _, err := c.seal("x"); err == nil || out != "" {
		t.Error(out)
	}
	c.env[personalEnv] = " "
	if out, _, err := c.seal("x"); err == nil || out != "" {
		t.Error("a blank variable counted as unset:", out)
	}
}
