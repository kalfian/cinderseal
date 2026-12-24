package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

func TestHeaders(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	cross := h.client()
	cross.header.Set("Sec-Fetch-Site", "cross-site")
	for name, r := range map[string]*response{
		"api": c.do("GET", "/api/status", nil), "404": c.do("GET", "/api/nope", nil),
		"web": c.do("GET", "/s/abc", nil), "csrf": cross.do("POST", "/api/logout", nil),
	} {
		for k, want := range map[string]string{
			"Content-Security-Policy":      "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; worker-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'",
			"Referrer-Policy":              "no-referrer",
			"X-Content-Type-Options":       "nosniff",
			"Cross-Origin-Opener-Policy":   "same-origin",
			"Cross-Origin-Resource-Policy": "same-origin",
			"Permissions-Policy":           "camera=(), microphone=(), geolocation=()",
			"Strict-Transport-Security":    "max-age=31536000",
		} {
			if got := r.header.Get(k); got != want {
				t.Errorf("%s: %s = %q", name, k, got)
			}
		}
		if got := r.header.Get("Cache-Control"); (got == "no-store") != (name != "web") {
			t.Errorf("%s: Cache-Control %q", name, got)
		}
	}
}

func TestUnknownAPIPaths(t *testing.T) {
	c := newHarness(t).client()
	for _, route := range []string{"GET /api", "GET /api/", "GET /api/nope", "POST /api/nope/x", "GET /api/login", "PUT /api/status"} {
		method, path, _ := strings.Cut(route, " ")
		c.do(method, path, nil).fail(404, "not_found")
	}
	if r := c.do("GET", "/apix", nil); string(r.body) != "web app" {
		t.Errorf("%s", r.body)
	}
}

func TestCrossOrigin(t *testing.T) {
	h := newHarness(t)
	h.admin()
	for _, c := range []struct {
		site, origin string
		ok           bool
	}{
		{"same-origin", "https://seal.test", true},
		{"cross-site", "https://evil.test", false},
		{"same-site", "https://other.seal.test", false},
		{"", "https://evil.test", false},
		{"", "null", false},
		// The proxy forwards a different Host (httptest uses example.com).
		{"", "https://seal.test", true},
		{"", "", true}, // not a browser
	} {
		cl := h.client()
		if c.site != "" {
			cl.header.Set("Sec-Fetch-Site", c.site)
		}
		if c.origin != "" {
			cl.header.Set("Origin", c.origin)
		}
		r := cl.do("POST", "/api/login", creds("admin", adminPassword))
		if c.ok {
			r.ok(200)
		} else {
			r.fail(403, "forbidden")
		}
		cl.do("GET", "/api/status", nil).ok(200)
	}
}

func TestStrictJSON(t *testing.T) {
	c := newHarness(t).client()
	for _, body := range []string{"", "x", "[]", `{"username":"a","password":"b","extra":1}`, `{"username":1}`, `{} {}`, `{"username":"a"`} {
		c.do("POST", "/api/login", body).fail(400, "bad_request")
	}
	c.do("POST", "/api/login", `{"username":"`+strings.Repeat("a", maxJSONBytes)+`"}`).fail(413, "too_large")
	c.do("POST", "/api/login", `{}`+strings.Repeat(" ", maxJSONBytes)).fail(413, "too_large")
}

func TestInternalErrorsAreHidden(t *testing.T) {
	h := newHarness(t)
	h.store.Close()
	r := h.client().do("GET", "/api/status", nil)
	r.fail(500, "internal")
	if strings.Contains(string(r.body), "database") || !strings.Contains(h.log.String(), "GET /api/status") {
		t.Errorf("body %s, log %s", r.body, h.log)
	}
}

func TestErrorDetails(t *testing.T) {
	h := newHarness(t)
	w := httptest.NewRecorder()
	h.srv.writeError(w, httptest.NewRequest("GET", "/", nil),
		&app.Error{Status: 403, Code: "wrong_password", Message: "m", Details: map[string]any{"attemptsRemaining": 3}})
	if got := w.Body.String(); got != `{"error":{"attemptsRemaining":3,"code":"wrong_password","message":"m"}}` {
		t.Error(got)
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8")}
	for _, c := range []struct {
		remote string
		xff    []string
		want   string
	}{
		{"192.0.2.1:1", nil, "192.0.2.1"},
		{"192.0.2.1:1", []string{"203.0.113.9"}, "192.0.2.1"}, // untrusted peer
		{"10.0.0.1:1", nil, "10.0.0.1"},
		{"10.0.0.1:1", []string{"203.0.113.9"}, "203.0.113.9"},
		{"10.0.0.1:1", []string{"1.1.1.1, 203.0.113.9"}, "203.0.113.9"}, // spoofed left part
		{"10.0.0.1:1", []string{"1.1.1.1, 203.0.113.9, 10.9.9.9"}, "203.0.113.9"},
		{"10.0.0.1:1", []string{"1.1.1.1", "203.0.113.9"}, "203.0.113.9"}, // repeated header
		{"10.0.0.1:1", []string{"203.0.113.9:5555"}, "203.0.113.9"},
		{"10.0.0.1:1", []string{"203.0.113.9, garbage"}, "10.0.0.1"},
		{"10.0.0.1:1", []string{"10.0.0.7, 10.0.0.8"}, "10.0.0.7"},
		{"[::ffff:10.0.0.1]:1", []string{"::ffff:203.0.113.9"}, "203.0.113.9"},
		{"[fd00::1]:1", []string{"2001:db8::5"}, "2001:db8::5"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		for _, v := range c.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := clientIP(r, trusted); got.String() != c.want {
			t.Errorf("%s %q: got %s, want %s", c.remote, c.xff, got, c.want)
		}
	}
}

func TestLimitsBehindProxy(t *testing.T) {
	h := newHarness(t)
	h.admin()
	via := func(xff string) *client {
		c := h.client()
		c.ip = "10.0.0.1"
		c.header.Set("X-Forwarded-For", xff)
		return c
	}
	for i := range 10 { // the attacker rotates the spoofed part and the low IPv6 bits
		via(fmt.Sprintf("192.0.2.%d, 2001:db8::%d", i, i+1)).do("POST", "/api/login", creds("admin", "wrong-password")).fail(401, "invalid_credentials")
	}
	via("2001:db8::ff").do("POST", "/api/login", creds("admin", adminPassword)).fail(429, "rate_limited")
	via("2001:db8:0:1::1").do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
}

func TestLimiterIsBounded(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := newLimiter(1, time.Hour, c.Now)
	for i := range maxLimiterKeys + 100 {
		if err := l.Take(fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	if len(l.keys) != maxLimiterKeys {
		t.Errorf("%d keys", len(l.keys))
	}
	c.Advance(time.Hour)
	l.Take("new")
	if len(l.keys) != 1 {
		t.Errorf("%d keys after expiry", len(l.keys))
	}
}

func TestAllowSlowTransfer(t *testing.T) {
	h := newHarness(t)
	slowUpload := func(extend bool) (int64, error) {
		got := make(chan error, 1)
		var n int64
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var err error
			if extend {
				err = allowSlowTransfer(w)
			}
			if err == nil {
				n, err = io.Copy(io.Discard, r.Body)
			}
			got <- err
		}))
		srv.Config.ReadTimeout = 50 * time.Millisecond
		srv.Start()
		defer srv.Close()
		pr, pw := io.Pipe()
		go func() {
			pw.Write([]byte("first"))
			time.Sleep(150 * time.Millisecond)
			pw.Write([]byte("second"))
			pw.Close()
		}()
		if res, err := http.Post(srv.URL, "", pr); err == nil {
			res.Body.Close()
		}
		err := <-got
		return n, err
	}
	if n, err := slowUpload(true); n != 11 || err != nil {
		t.Errorf("extended: %d bytes, %v", n, err)
	}
	if _, err := slowUpload(false); err == nil {
		t.Error("the default deadline did not apply")
	}
	if s := h.srv.HTTPServer(); s.ReadHeaderTimeout == 0 || s.ReadTimeout == 0 || s.WriteTimeout == 0 || s.IdleTimeout == 0 {
		t.Error("missing server timeout")
	}
}
