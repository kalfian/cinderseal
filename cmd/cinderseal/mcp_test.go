package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kalfian/cinderseal/internal/mcpserver/servertest"
)

// TestMCPBinary runs the built program as an agent does.
func TestMCPBinary(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "cinderseal")
	if out, err := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	srv := servertest.Start(t, nil)
	token := srv.Token("seals:read", "seals:write", "seals:open")
	command := func() (*exec.Cmd, *bytes.Buffer) {
		cmd := exec.Command(bin, "mcp")
		cmd.Env = []string{"CINDERSEAL_URL=" + srv.URL, "CINDERSEAL_TOKEN=" + token, "CINDERSEAL_FILES_DIR=" + t.TempDir()}
		var log bytes.Buffer
		cmd.Stderr = &log
		return cmd, &log
	}

	cmd, log := command()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent"}, nil).Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err, log)
	}
	call := func(tool string, args map[string]any) map[string]any {
		t.Helper()
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: %v %+v", tool, err, res)
		}
		return res.StructuredContent.(map[string]any)
	}
	made := call("create_seal", map[string]any{"generateSecret": true, "separatePassword": true})
	opened := call("open_seal", map[string]any{"link": made["link"], "password": made["password"]})
	if opened["textFile"] == nil {
		t.Errorf("%v", opened)
	}
	if err := session.Close(); err != nil {
		t.Error(err)
	}
	for _, secret := range []string{token, made["password"].(string), made["link"].(string)} {
		if strings.Contains(log.String(), secret) {
			t.Error("the log contains a secret")
		}
	}

	// Every line on stdout is a protocol message, bad input is no crash, and a
	// signal stops the program while stdin stays open.
	cmd, log = command()
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	io.WriteString(in, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"open_seal","arguments":{"link":"nonsense","password":"x"}}}
`)
	lines := bufio.NewScanner(out)
	for range 2 {
		var msg struct{ Result json.RawMessage }
		if !lines.Scan() || json.Unmarshal(lines.Bytes(), &msg) != nil || msg.Result == nil {
			t.Fatalf("stdout has %q; log %s", lines.Text(), log)
		}
	}
	if !strings.Contains(lines.Text(), `"isError":true`) {
		t.Error(lines.Text())
	}
	cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan error, 1)
	go func() {
		if lines.Scan() {
			t.Errorf("unexpected output %q", lines.Text())
		}
		done <- cmd.Wait()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err, log)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program ignores SIGTERM")
	}
}
