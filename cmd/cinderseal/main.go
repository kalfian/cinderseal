// Command cinderseal is the server, its admin CLI, and the client for
// terminals and AI agents.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
	"github.com/kalfian/cinderseal/internal/blob"
	"github.com/kalfian/cinderseal/internal/config"
	"github.com/kalfian/cinderseal/internal/httpapi"
	"github.com/kalfian/cinderseal/internal/mcpserver"
	"github.com/kalfian/cinderseal/internal/store"
	"github.com/kalfian/cinderseal/internal/webui"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Usage: cinderseal <command>

  serve                    run the server (default)
  admin reroll <username>  print a new temporary password
  backup <file>            save accounts and settings (no seals) to a new file, or - for stdout
  restore <file>           load a backup into an instance without users
  login <address>          sign in with an API token, for you and your agents
  status [address]         show whether you are signed in, without the token
  logout                   delete the saved token
  seal [file...]           encrypt stdin or files and print a link and password
  open <link>              open a seal without showing its content
  mcp                      run the local MCP server for AI agents on stdin and stdout
  healthcheck              exit 0 when the local server answers
  version                  print the version

"seal --help" and "open --help" list their options.
The server is configured with CINDERSEAL_* environment variables.
`

var errUsage = errors.New("usage")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	if errors.Is(err, errUsage) {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "cinderseal:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	cmd, args := args[0], args[1:]
	getenv = mcpserver.WithHome(getenv)
	switch cmd {
	case "seal":
		return mcpserver.Seal(ctx, args, getenv, os.Stdin, stdout, stderr)
	case "open":
		return mcpserver.Open(ctx, args, getenv, os.Stdin, stdout, stderr)
	case "login":
		if len(args) != 1 || strings.HasPrefix(args[0], "-") {
			return errUsage
		}
		return mcpserver.Login(ctx, args[0], getenv, os.Stdin, stdout, stderr)
	case "status":
		if len(args) > 1 || len(args) == 1 && strings.HasPrefix(args[0], "-") {
			return errUsage
		}
		return mcpserver.Status(ctx, strings.Join(args, ""), getenv, stdout, version)
	case "logout":
		if len(args) > 0 {
			return errUsage
		}
		return mcpserver.Logout(getenv, stdout)
	}
	wantArgs, known := map[string]int{"serve": 0, "admin": 2, "backup": 1, "restore": 1, "healthcheck": 0, "mcp": 0,
		"version": 0, "help": 0, "--help": 0, "-h": 0}[cmd]
	if !known || len(args) != wantArgs || cmd == "admin" && args[0] != "reroll" {
		return errUsage
	}
	switch cmd {
	case "version":
		fmt.Fprintln(stdout, version)
		return nil
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return nil
	case "mcp":
		return mcpserver.Run(ctx, getenv, os.Stdin, stdout, stderr, version)
	}

	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	if cmd == "healthcheck" {
		return healthcheck(ctx, cfg.Addr)
	}
	if cmd == "admin" || cmd == "backup" {
		// Do not create an empty instance because of a wrong data directory.
		if _, err := os.Stat(filepath.Join(cfg.DataDir, store.FileName)); err != nil {
			return fmt.Errorf("no database in CINDERSEAL_DATA_DIR: %w", err)
		}
	}
	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	log := slog.New(slog.NewTextHandler(stderr, nil))
	blobs, err := blob.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	a, err := app.New(st, app.Options{Log: log, Blobs: blobs})
	if err != nil {
		return err
	}

	switch cmd {
	case "admin":
		password, err := a.RerollCLI(ctx, args[1])
		if err == nil {
			fmt.Fprintln(stdout, password)
		}
		return err
	case "backup":
		if args[0] == "-" {
			return a.WriteBackup(ctx, stdout)
		}
		return a.Backup(ctx, args[0])
	case "restore":
		return a.Restore(ctx, args[0])
	default:
		return serve(ctx, cfg, a, log)
	}
}

func serve(ctx context.Context, cfg config.Config, a *app.App, log *slog.Logger) error {
	api, err := httpapi.New(httpapi.Options{App: a, Config: cfg, Web: webui.Handler(), Version: version, Log: log})
	if err != nil {
		return err
	}
	guide := mcpserver.Guide(cfg.BaseURL, func(ctx context.Context) (bool, error) {
		set, err := a.Settings(ctx)
		return set.RegistrationOpen, err
	})
	api.HandleMCP(mcpserver.GuideOr(guide, mcpserver.Remote(api, cfg.BaseURL, version, log)), guide)
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	token, err := a.NewSetupToken(ctx)
	if err != nil {
		return err
	}
	log.Info("listening", "addr", ln.Addr().String(), "url", cfg.BaseURL, "version", version)
	if token != "" {
		log.Info("no users yet: open the URL and enter this one-time setup token", "setupToken", token)
	}

	ctx, cancel := context.WithCancel(ctx)
	cleanupDone := make(chan struct{})
	go func() { defer close(cleanupDone); a.RunCleanup(ctx) }()
	defer func() { cancel(); <-cleanupDone }()

	srv := api.HTTPServer()
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	stopCtx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	if err := srv.Shutdown(stopCtx); err != nil {
		log.Warn("closing connections that are still busy", "err", err)
		return srv.Close()
	}
	return nil
}

func healthcheck(ctx context.Context, addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if ip, err := netip.ParseAddr(host); host == "" || err == nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/api/status", nil)
	if err != nil {
		return err
	}
	res, err := (&http.Client{Transport: &http.Transport{}}).Do(req) // no proxy from the environment
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("server answered %s", res.Status)
	}
	return nil
}
