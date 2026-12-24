// Package client creates, manages and opens CinderSeal seals from Go.
//
// Everything is encrypted and decrypted in this process, as docs/CRYPTO.md
// describes. The server never receives a text, file, file name, link key or
// password:
//
//	c, err := client.New("https://seal.example.com", client.WithToken(token))
//	made, err := c.Create(ctx, client.Content{Text: "hello"}, client.CreateOptions{})
//	// Send made.Link and made.Password through different channels.
//
//	content, err := c.Open(ctx, link, password) // uses one view
//
// A Client talks only to the server it was made for: it follows no redirects
// and refuses links to other servers. It is safe for concurrent use. Each
// Create and Unlock needs 64 MiB of memory for a moment, plus the content.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	callTimeout      = 30 * time.Second
	maxResponseBytes = 16 << 20
	maxErrorBytes    = 64 << 10
)

// Client accesses one CinderSeal server. Create it with New.
type Client struct {
	base  string // scheme://host, normalized
	token string
	http  *http.Client

	idleTimeout time.Duration // for uploads and downloads without progress
	retryDelay  time.Duration
}

// Option changes how New sets up a Client.
type Option func(*Client) error

var tokenPattern = regexp.MustCompile(`^cs_[A-Za-z0-9_-]{43}$`)

// WithToken authenticates with an API token. Public seals can be opened
// without one.
func WithToken(token string) Option {
	return func(c *Client) error {
		if !tokenPattern.MatchString(token) {
			return invalidArgument(`an API token is "cs_" followed by 43 characters`)
		}
		c.token = token
		return nil
	}
}

// WithHTTPClient uses the transport, cookies and timeout of h, for example to
// trust a private certificate authority. Its redirect policy is ignored: the
// client never follows redirects.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) error {
		own := *h
		c.http = &own
		return nil
	}
}

// New returns a client for the server at baseURL, such as
// "https://seal.example.com". Use the address that recipients use, because
// links start with it. Plain HTTP is accepted only for this computer.
func New(baseURL string, opts ...Option) (*Client, error) {
	base, err := parseBase(baseURL)
	if err != nil {
		return nil, err
	}
	c := &Client{base: base, http: &http.Client{}, idleTimeout: 2 * time.Minute, retryDelay: time.Second}
	for _, o := range opts {
		if err := o(c); err != nil {
			return nil, err
		}
	}
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c, nil
}

// String describes the client without its token.
func (c *Client) String() string { return "CinderSeal client for " + c.base }

// GoString is String, so that %#v does not print the token either.
func (c *Client) GoString() string { return c.String() }

func parseBase(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil { // its text repeats the input, which may hold credentials
		return "", invalidArgument("the server address is not a valid URL")
	}
	if u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http" {
		return "", invalidArgument("the server address must be an http or https URL")
	}
	if u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", invalidArgument("the server address must not have a path, query, fragment or credentials")
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return "", invalidArgument("the server address must use https unless it is localhost")
	}
	return origin(u), nil
}

// origin returns scheme://host in lower case without a default port.
func origin(u *url.URL) string {
	port := ":443"
	if u.Scheme == "http" {
		port = ":80"
	}
	return u.Scheme + "://" + strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(u.Host), port), ":")
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// call sends in as JSON, unless it is nil, and decodes the answer into out.
func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var body io.Reader
	header := http.Header{}
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
		header.Set("Content-Type", "application/json")
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header = header
	res, err := c.send(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return readResult(res, out)
}

// send returns only successful responses. Their body must be closed.
func (c *Client) send(req *http.Request) (*http.Response, error) {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("User-Agent", "cinderseal-client")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, connectionError(req.Context(), err)
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return nil, ErrRedirect
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBytes)) // the status says enough
	return nil, c.responseError(res, body)
}

func readResult(res *http.Response, out any) error {
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return connectionError(res.Request.Context(), err)
	}
	if len(body) > maxResponseBytes || json.Unmarshal(body, out) != nil {
		return ErrInvalidResponse
	}
	return nil
}

// connectionError drops the URL that net/http adds, because it names the seal.
func connectionError(ctx context.Context, err error) error {
	if e, ok := errors.AsType[*url.Error](err); ok {
		err = e.Err
	}
	if cause := context.Cause(ctx); cause != nil {
		err = cause
	}
	return fmt.Errorf("the connection to the server failed: %w", err)
}

var errStalled = errors.New("the transfer stalled")

// watch cancels the returned context after idle without a call to progress.
func watch(parent context.Context, idle time.Duration) (ctx context.Context, progress, stop func()) {
	ctx, cancel := context.WithCancelCause(parent)
	timer := time.AfterFunc(idle, func() { cancel(errStalled) })
	return ctx, func() { timer.Reset(idle) }, func() { timer.Stop(); cancel(nil) }
}

type progressReader struct {
	io.Reader
	progress func()
}

func (r progressReader) Read(p []byte) (int, error) {
	r.progress()
	return r.Reader.Read(p)
}
