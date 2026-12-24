package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/kalfian/cinderseal/client"
)

// Seal and Open are the terminal counterparts of create_seal and open_seal.
// Agents with a shell use them to move a secret without ever printing it.

const sealUsage = `Usage: <command> | cinderseal seal [options]
       cinderseal seal [options] <file>... [-]

Encrypts text from stdin, or files, and prints a link. Never prints the content.
The seal burns after one view unless told otherwise. With files, stdin is only
read if - is given.

Opening the seal needs a password too: the personal password that you chose with
"cinderseal password", or else a new one, which is printed.

`

const openUsage = `Usage: cinderseal open --dir <directory> '<link>' [< password]
       cinderseal open --dir <directory> - < file-with-link

Opens a seal, which uses one view, saves its text and files in the directory
and prints only their paths. The names start with "received-". The password is
read from stdin. --personal-password takes the one that you chose with
"cinderseal password". Quote the link, because it contains a #.

With - the link is the first line of stdin, and the password the second. Other
users of this computer can see arguments, but not stdin.

`

// Seal runs "cinderseal seal".
func Seal(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) error {
	f := newFlags("seal", sealUsage, stderr)
	views := f.Int("views", 1, "burn the seal after this many views, 0 for no limit")
	expires := f.Duration("expires", client.DefaultExpiry, "lifetime, from 5m to 720h")
	public := f.Bool("public", false, "let anyone with the link and password open it, not only users of the server")
	label := f.String("label", "", "a name to recognize the seal by. The server can read it")
	generate := f.Bool("generate", false, "seal a new random password, which is not printed")
	save := f.String("save", "", "with --generate: also write the password to this new file")
	random := f.Bool("random-password", false, "print a new seal password instead of using the personal one, for other recipients")
	asJSON := f.Bool("json", false, "print JSON")
	names, err := parse(f, args)
	if err != nil {
		return ignoreHelp(err)
	}
	if *save != "" && !*generate {
		return errors.New("--save needs --generate")
	}
	if *views < 0 || *views > 100 {
		return errors.New("--views must be from 0 to 100")
	}
	personal := ""
	if !*random {
		if personal, err = findPersonal(getenv).read(); err != nil {
			return fmt.Errorf("nothing was sealed: %w", err)
		}
	}
	c, _, err := newClient(getenv)
	if err != nil {
		return err
	}
	status, err := c.Status(ctx)
	if err != nil {
		return err
	}
	if status.User == nil {
		return errors.New("creating a seal needs an API token: run \"cinderseal login\", or set CINDERSEAL_TOKEN")
	}

	left := status.Limits.MaxSealBytes
	var content client.Content
	readText := len(names) == 0 && !*generate
	for _, name := range names {
		if name == "-" {
			readText = true
			continue
		}
		file, err := readFile(name, left)
		if err != nil {
			return fmt.Errorf("nothing was sealed: %w", err)
		}
		left -= int64(len(file.Data))
		content.Files = append(content.Files, file)
	}
	if readText {
		if content.Text, err = readStdin(ctx, stdin, stderr, "Text to seal, one line", left); err != nil {
			return fmt.Errorf("nothing was sealed: %w", err)
		}
	}
	undo := func() {}
	if *generate {
		secret := client.GeneratePassword()
		content.Text = joinText(content.Text, secret)
		if *save != "" {
			if undo, err = writeNew(*save, secret); err != nil {
				return fmt.Errorf("nothing was sealed: %w", err)
			}
		}
	}

	access := client.AccessLogin
	if *public {
		access = client.AccessPublic
	}
	made, err := c.Create(ctx, content, client.CreateOptions{Label: *label, Access: access, MaxViews: *views, ExpiresIn: *expires, Password: personal})
	if err != nil {
		undo()
		return err
	}
	result := created(made, personal != "")
	if *asJSON {
		return json.NewEncoder(stdout).Encode(result)
	}
	who, often := "users of this server", "any number of times"
	password := result.Password
	if personal != "" {
		password = "your personal password (not shown)"
	}
	if made.Seal.Access == client.AccessPublic {
		who = "anyone who has both"
	}
	if n := made.Seal.MaxViews; n != nil {
		often = fmt.Sprintf("%d time(s)", *n)
	}
	_, err = fmt.Fprintf(stdout, "Link:     %s\nPassword: %s\nOpens %s for %s, until %s\n",
		result.Link, password, often, who, made.Seal.ExpiresAt.UTC().Format(time.RFC3339))
	return err
}

// Open runs "cinderseal open".
func Open(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) error {
	f := newFlags("open", openUsage, stderr)
	dir := f.String("dir", "", "directory for the text and files (required)")
	usePersonal := f.Bool("personal-password", false, "open it with the personal password")
	links, err := parse(f, args)
	if err != nil {
		return ignoreHelp(err)
	}
	if len(links) != 1 || *dir == "" {
		f.Usage()
		return errors.New("open needs one link and --dir")
	}
	c, _, err := newClient(getenv)
	if err != nil {
		return err
	}
	path, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("the seal was not opened, because files cannot be saved: %w", err)
	}
	files, err := openFileDir(path)
	if err == nil {
		err = files.checkWritable()
	}
	if err != nil {
		return fmt.Errorf("the seal was not opened, because files cannot be saved: %w", err)
	}
	link, password := links[0], ""
	if *usePersonal {
		if password, err = findPersonal(getenv).read(); err == nil && password == "" {
			err = errors.New(`--personal-password needs a personal password: the user can choose one with "cinderseal password"`)
		}
		if err != nil {
			return fmt.Errorf("the seal was not opened: %w", err)
		}
	}
	if link == "-" {
		lines, err := readStdin(ctx, stdin, stderr, "Link", 8<<10)
		if err != nil {
			return fmt.Errorf("the seal was not opened: reading the link: %w", err)
		}
		first, second, _ := strings.Cut(lines, "\n")
		if link = first; password == "" {
			password = second
		}
	}
	info, err := c.Inspect(ctx, link)
	if err != nil {
		return err
	}
	if err := info.Usable(); err != nil {
		return err
	}
	if password == "" {
		if password, err = readStdin(ctx, stdin, stderr, "Seal password", 1<<10); err != nil {
			return fmt.Errorf("the seal was not opened: reading the password: %w", err)
		}
	}
	unlocked, err := c.Unlock(ctx, info, password)
	if err != nil {
		return err
	}
	content, err := unlocked.Download(ctx)
	if err != nil {
		return fmt.Errorf("a view was used, but the content did not arrive: %w", err)
	}

	if content.Text != "" {
		content.Files = append([]client.File{textAsFile(content.Text)}, content.Files...)
	}
	var failed error
	for _, file := range content.Files {
		name, err := files.save(receivedName(file.Name), file.Data)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("a view was used, but %q was not saved: %w", receivedName(file.Name), err))
			continue
		}
		fmt.Fprintln(stdout, filepath.Join(files.path, name))
	}
	return failed
}

func newFlags(name, usage string, stderr io.Writer) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() {
		fmt.Fprint(stderr, usage)
		f.PrintDefaults()
		fmt.Fprint(stderr, "\nUses the account of \"cinderseal login\", or CINDERSEAL_URL and CINDERSEAL_TOKEN.\n")
	}
	return f
}

// parse also accepts options after the other arguments.
func parse(f *flag.FlagSet, args []string) (rest []string, err error) {
	for {
		if err := f.Parse(args); err != nil {
			return nil, err
		}
		if f.NArg() == 0 {
			return rest, nil
		}
		rest, args = append(rest, f.Arg(0)), f.Args()[1:]
	}
}

func ignoreHelp(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

// readStdin returns text without the line break that commands put at the end.
// At a terminal it asks for one line, which stays hidden.
func readStdin(ctx context.Context, r io.Reader, stderr io.Writer, prompt string, limit int64) (string, error) {
	var data []byte
	var err error
	if f, ok := r.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(stderr, prompt+" (hidden): ")
		data, err = readHidden(ctx, int(f.Fd()))
		fmt.Fprintln(stderr)
	} else {
		data, err = io.ReadAll(io.LimitReader(r, limit+1))
	}
	if err != nil {
		return "", err
	}
	if int64(len(data)) > limit {
		return "", errors.New("the input is too long")
	}
	text := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if strings.TrimSpace(text) == "" {
		return "", errors.New("the input is empty") // often a command in the pipe that failed
	}
	if !utf8.ValidString(text) {
		return "", errors.New("the input is not text: seal it as a file")
	}
	return text, nil
}

// readHidden reads a line without showing it. The program catches Ctrl-C, so
// this must stop with ctx, and then show again what is typed.
func readHidden(ctx context.Context, fd int) ([]byte, error) {
	state, err := term.GetState(fd)
	if err != nil {
		return nil, err
	}
	type line struct {
		data []byte
		err  error
	}
	read := make(chan line, 1)
	go func() {
		data, err := term.ReadPassword(fd)
		read <- line{data, err}
	}()
	select {
	case l := <-read:
		return l.data, l.err
	case <-ctx.Done():
		return nil, errors.Join(ctx.Err(), term.Restore(fd, state))
	}
}

// readFile reads any file the user names, unlike the MCP tools.
func readFile(name string, limit int64) (client.File, error) {
	path, err := filepath.Abs(name)
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil {
		return client.File{}, err
	}
	dir, err := openFileDir(filepath.Dir(path))
	if err != nil {
		return client.File{}, err
	}
	defer dir.root.Close()
	f, err := dir.read(filepath.Base(path), min(limit, math.MaxInt32))
	f.Name = filepath.Base(name)
	return f, err
}

// writeNew writes a private file that must not exist yet.
func writeNew(path, data string) (undo func(), err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	undo = func() { os.Remove(path) }
	_, err = f.WriteString(data)
	if err = errors.Join(err, f.Close()); err != nil {
		undo()
		return nil, err
	}
	return undo, nil
}
