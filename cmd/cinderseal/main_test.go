package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}
func (b *logBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }

func TestCLI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	env := func(k string) string {
		return map[string]string{"CINDERSEAL_DATA_DIR": dir, "CINDERSEAL_ADDR": addr}[k]
	}
	cli := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := run(t.Context(), args, env, &out, io.Discard)
		return strings.TrimSpace(out.String()), err
	}

	for _, args := range [][]string{{"nope"}, {"admin"}, {"admin", "reroll"}, {"admin", "x", "y"}, {"backup"}, {"serve", "x"}} {
		if _, err := cli(args...); !errors.Is(err, errUsage) {
			t.Errorf("%v: %v", args, err)
		}
	}
	if out, err := cli("version"); out != "dev" || err != nil {
		t.Error(out, err)
	}
	if _, err := cli("admin", "reroll", "admin"); err == nil {
		t.Error("reroll without a database")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("reroll created the data directory")
	}
	if _, err := cli("healthcheck"); err == nil {
		t.Error("healthy without a server")
	}

	log := &logBuffer{}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- run(ctx, nil, env, io.Discard, log) }()
	for i := 0; ; i++ {
		if _, err = cli("healthcheck"); err == nil {
			break
		}
		if i == 100 {
			t.Fatal(err, log)
		}
		time.Sleep(50 * time.Millisecond)
	}
	m := regexp.MustCompile(`setupToken=(\S+)`).FindStringSubmatch(log.String())
	if m == nil {
		t.Fatal("no setup token in the log", log)
	}
	res, err := http.Post("http://"+addr+"/api/setup", "application/json",
		strings.NewReader(`{"token":"`+m[1]+`","username":"admin","password":"admin-password"}`))
	if err != nil || res.StatusCode != http.StatusCreated {
		t.Fatal(res, err)
	}
	res.Body.Close()
	if out, err := cli("admin", "reroll", "admin"); err != nil || len(out) != 23 {
		t.Errorf("reroll while serving: %q, %v", out, err)
	}
	file := filepath.Join(t.TempDir(), "backup.json")
	if _, err := cli("backup", file); err != nil {
		t.Error(err)
	}
	if out, err := cli("backup", "-"); err != nil || !strings.Contains(out, `"users"`) {
		t.Errorf("backup to stdout: %q, %v", out, err)
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not stop")
	}

	dir = filepath.Join(t.TempDir(), "other")
	if _, err := cli("restore", file); err != nil {
		t.Error(err)
	}
	if _, err := cli("restore", file); err == nil {
		t.Error("second restore succeeded")
	}
}
