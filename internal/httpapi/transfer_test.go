package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// listen serves h over TCP until the test ends and returns the address.
func (h *harness) listen(edit ...func(*http.Server)) string {
	ts := httptest.NewUnstartedServer(nil)
	ts.Config = h.srv.HTTPServer()
	for _, f := range edit {
		f(ts.Config)
	}
	ts.Start()
	h.t.Cleanup(func() { ts.CloseClientConnections(); ts.Close() })
	return ts.Listener.Addr().String()
}

// held is a request over TCP whose body the test sends in pieces.
type held struct {
	t    *testing.T
	conn net.Conn
	in   *bufio.Reader
}

// hold sends the header and returns when the handler starts to read the body,
// which is after it let the request in: only then the server asks for it.
func (c *client) hold(addr, method, path string, size int) *held {
	c.h.t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		c.h.t.Fatal(err)
	}
	c.h.t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: seal.test\r\nContent-Type: multipart/form-data; boundary=%s\r\nContent-Length: %d\r\n"+
		"Expect: 100-continue\r\nCookie: %s=%s\r\n\r\n", method, path, boundary, size, c.cookie.Name, c.cookie.Value)
	r := &held{c.h.t, conn, bufio.NewReader(conn)}
	if line, err := r.in.ReadString('\n'); err != nil || !strings.Contains(line, "100 Continue") {
		c.h.t.Fatalf("%s %s was not let in: %q, %v", method, path, line, err)
	}
	r.in.ReadString('\n')
	return r
}

func (r *held) send(b []byte) { r.conn.Write(b) }

func (r *held) response() *response {
	r.t.Helper()
	res, err := http.ReadResponse(r.in, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return &response{r.t, res.StatusCode, res.Header, body}
}

// Requests are let in before their body arrives. Holding the body back must
// not keep an ended session alive.
func TestSessionEndsDuringRequest(t *testing.T) {
	h := newHarness(t)
	root := h.admin()
	addr := h.listen()
	ends := map[string]struct {
		end    func(c *client, id string)
		status int
	}{
		"reroll":   {func(_ *client, id string) { root.do("POST", "/api/admin/users/"+id+"/reroll", nil).ok(200) }, 401},
		"disabled": {func(_ *client, id string) { root.do("PATCH", "/api/admin/users/"+id, obj{"disabled": true}).ok(200) }, 401},
		"password": {func(c *client, _ string) {
			other := *c
			other.do("POST", "/api/account/password", obj{"currentPassword": userPassword, "newPassword": "another-password"}).ok(200)
		}, 401},
		"logout": {func(c *client, _ string) { other := *c; other.do("POST", "/api/logout", nil).ok(204) }, 401},
		"demoted": {func(_ *client, id string) {
			root.do("PATCH", "/api/admin/users/"+id, obj{"role": "user"}).ok(200)
		}, 403},
	}
	n := 0
	for name, e := range ends {
		n++
		mallory, id := h.user(root, fmt.Sprintf("mallory%d", n), "admin")
		k := mallory.create(1052, nil)
		_, meta := newMeta(nil)
		var finish []func()
		for _, r := range []struct {
			method, path string
			body         []byte
			admin        bool
		}{
			{"POST", "/api/admin/users", mustJSON(obj{"username": "evil", "role": "admin"}), true},
			{"PATCH", "/api/admin/users/" + id, mustJSON(obj{"role": "admin", "disabled": false}), true},
			{"PATCH", "/api/admin/seals/" + k.id, mustJSON(obj{"access": "login"}), true},
			{"PATCH", "/api/admin/settings", mustJSON(obj{"registrationOpen": true}), true},
			{"POST", "/api/account/password", mustJSON(obj{"currentPassword": userPassword, "newPassword": "evil-password"}), false},
			{"PATCH", "/api/seals/" + k.id, mustJSON(obj{"label": "evil"}), false},
			{"POST", "/api/seals", form(part{"meta", meta}, part{"blob", random(1052)}), false},
			{"POST", "/api/tokens", mustJSON(obj{"name": "evil", "scopes": everyScope, "expiresInDays": nil, "currentPassword": userPassword}), false},
		} {
			if !r.admin && e.status == 403 {
				continue // users may do these
			}
			half := len(r.body) / 2
			req := mallory.hold(addr, r.method, r.path, len(r.body))
			req.send(r.body[:half])
			finish = append(finish, func() {
				req.send(r.body[half:])
				if res := req.response(); res.status != e.status {
					t.Errorf("%s, %s %s: %d %s", name, r.method, r.path, res.status, res.body)
				}
			})
		}
		e.end(mallory, id)
		for _, f := range finish {
			f()
		}
	}
}

func (g *gate) count() (n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, v := range g.running {
		n += v
	}
	return n
}

func (g *gate) wait(t *testing.T, want int, why string) {
	t.Helper()
	for range 300 {
		if g.count() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s: %d transfers, want %d", why, g.count(), want)
}

// slowReader starts a download over TCP and reads only the first bytes, so the
// server soon waits for it.
func (c *client) slowReader(addr string, k sealKeys, ticket string) *http.Response {
	c.h.t.Helper()
	req, _ := http.NewRequest("GET", "http://"+addr+k.path("blob"), nil)
	req.Header.Set("X-Seal-Ticket", ticket)
	res, err := (&http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err == nil {
			conn.(*net.TCPConn).SetReadBuffer(64 << 10)
		}
		return conn, err
	}}).RoundTrip(req)
	if err != nil || res.StatusCode != 200 {
		c.h.t.Fatal(res, err)
	}
	c.h.t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestBurnCutsDownloads(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	addr := h.listen()
	const size = 16 * mib // more than fits in socket buffers
	alice, aliceID := h.user(admin, "alice", "user")
	burn := func(k sealKeys) { alice.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200) }
	for _, tc := range []struct {
		name  string
		edits obj
		end   func(sealKeys)
		cut   bool
	}{
		{"owner", nil, burn, true},
		{"admin", nil, func(k sealKeys) { admin.do("POST", "/api/admin/seals/"+k.id+"/burn", nil).ok(200) }, true},
		{"owner after the last view", obj{"maxViews": 1}, burn, true},
		{"expiry", obj{"expiresInSeconds": 300}, func(sealKeys) { h.clock.Advance(5 * time.Minute); h.cleanup() }, true},
		{"earlier expiry", nil, func(k sealKeys) {
			alice.do("PATCH", "/api/seals/"+k.id, obj{"expiresAt": h.clock.Now().Add(time.Second)}).ok(200)
			h.clock.Advance(time.Second)
			h.cleanup()
		}, true},
		{"last view", obj{"maxViews": 2}, func(k sealKeys) { h.client().unlock(k); h.cleanup() }, false},
		{"last view, and the ticket expires", obj{"maxViews": 1}, func(k sealKeys) {
			h.clock.Advance(15 * time.Minute)
			h.cleanup()
			h.wantFiles()
		}, false},
		{"still active", nil, func(sealKeys) { h.cleanup() }, false},
		{"disabled owner", nil, func(sealKeys) {
			admin.do("PATCH", "/api/admin/users/"+aliceID, obj{"disabled": true}).ok(200)
			admin.do("PATCH", "/api/admin/users/"+aliceID, obj{"disabled": false}).ok(200)
			alice.do("POST", "/api/login", creds("alice", userPassword)).ok(200)
		}, true},
		{"user deletion", nil, func(sealKeys) { admin.do("DELETE", "/api/admin/users/"+aliceID, nil).ok(200) }, true},
	} {
		k := alice.create(size, tc.edits)
		res := h.client().slowReader(addr, k, h.client().unlock(k))
		h.srv.downloads.wait(t, 1, tc.name)
		time.Sleep(50 * time.Millisecond) // until the server waits for the reader
		tc.end(k)
		if tc.cut {
			// Before the reader goes on: the server must not wait for it.
			h.srv.downloads.wait(t, 0, tc.name)
		} else if n := h.srv.downloads.count(); n != 1 {
			t.Errorf("%s: %d downloads", tc.name, n)
		}
		got, err := io.ReadAll(res.Body)
		if tc.cut && (err == nil || len(got) >= size) {
			t.Errorf("%s: got %d bytes, %v", tc.name, len(got), err)
		}
		if !tc.cut && (err != nil || !bytes.Equal(got, k.blob)) {
			t.Errorf("%s: got %d bytes, %v", tc.name, len(got), err)
		}
		h.srv.downloads.wait(t, 0, tc.name)
	}
}

func TestStalledTransfers(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	h.srv.stall = 300 * time.Millisecond
	// Transfers that make progress may take longer than small requests.
	addr := h.listen(func(s *http.Server) { s.ReadTimeout, s.WriteTimeout = 400*time.Millisecond, 400*time.Millisecond })

	k, meta := newMeta(nil)
	k.blob = random(100 << 10)
	body := form(part{"meta", meta}, part{"blob", k.blob})
	up := c.hold(addr, "POST", "/api/seals", len(body))
	step := len(body)/10 + 1
	for i := 0; i < len(body); i += step {
		up.send(body[i:min(i+step, len(body))])
		time.Sleep(100 * time.Millisecond)
	}
	k.id = up.response().ok(201)["seal"].(obj)["id"].(string)

	stuck := c.hold(addr, "POST", "/api/seals", len(body))
	stuck.send(body[:len(body)/2])
	h.srv.uploads.wait(t, 1, "upload")
	stuck.response().fail(400, "upload_too_slow")
	h.srv.uploads.wait(t, 0, "stalled upload")
	h.wantFiles(k.id)

	// One byte now and then is not progress enough.
	drip := c.hold(addr, "POST", "/api/seals", len(body))
	drip.send(body[:len(body)/50])
	h.srv.uploads.wait(t, 1, "dripping upload")
	for i := range 20 {
		time.Sleep(50 * time.Millisecond)
		if h.srv.uploads.count() == 0 {
			break
		}
		drip.send(body[len(body)/50+i:][:1])
	}
	h.srv.uploads.wait(t, 0, "dripping upload")
	h.wantFiles(k.id)

	big := c.create(16*mib, nil)
	res := c.slowReader(addr, big, c.unlock(big))
	got := make([]byte, 0, 16*mib)
	for i := range 8 {
		piece := make([]byte, 2*mib)
		if _, err := io.ReadFull(res.Body, piece); err != nil {
			t.Fatalf("a slow download was cut after %d pieces: %v", i, err)
		}
		got = append(got, piece...)
		time.Sleep(100 * time.Millisecond)
	}
	if !bytes.Equal(got, big.blob) {
		t.Error("wrong data")
	}
	h.srv.downloads.wait(t, 0, "slow download")
	res = c.slowReader(addr, big, c.unlock(big))
	h.srv.downloads.wait(t, 1, "download")
	h.srv.downloads.wait(t, 0, "stalled download")
	if got, err := io.ReadAll(res.Body); err == nil {
		t.Errorf("a stalled download went on, %d bytes", len(got))
	}
}

// One byte at the end of the first wait must not buy a second one, and uploads
// that never finish are few.
func TestUploadsThatNeverFinish(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	h.srv.stall = 400 * time.Millisecond
	addr := h.listen()
	_, meta := newMeta(nil)
	blob := random(100 << 10)
	body := form(part{"meta", meta}, part{"blob", blob})
	off := bytes.Index(body, blob)
	up := c.hold(addr, "POST", "/api/seals", len(body))
	up.send(body[:off])
	h.srv.uploads.wait(t, 1, "slot")
	begin := time.Now()
	time.Sleep(350 * time.Millisecond)
	up.send(body[off:][:1])
	h.srv.uploads.wait(t, 0, "slot")
	if held := time.Since(begin); held > 600*time.Millisecond {
		t.Errorf("one byte held a slot for %v", held)
	}
	h.srv.stall = 10 * time.Millisecond
	for range 9 {
		up := c.hold(addr, "POST", "/api/seals", len(body))
		up.send(body[:off])
		up.response().fail(400, "upload_too_slow")
	}
	h.srv.stall = stallTimeout
	c.upload(bytes.NewReader(body)).fail(429, "rate_limited")
	h.clock.Advance(15 * time.Minute)
	for range 12 { // finished ones do not count
		_, meta := newMeta(nil)
		c.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", random(1052)}))).ok(201)
	}
}

// The multipart package alone keeps up to 10 MiB of headers in memory.
func TestHugePartHeaders(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	_, meta := newMeta(nil)
	whole := form(part{"meta", meta}, part{"blob", random(1052)})
	junk := append([]byte("X-Junk: "), bytes.Repeat([]byte("a"), 1<<20)...)
	for _, name := range []string{"meta", "blob"} {
		line := []byte("name=\"" + name + "\"")
		i := bytes.Index(whole, line)
		i += bytes.IndexByte(whole[i:], '\n') + 1
		body := slices.Concat(whole[:i], junk, []byte("\r\n"), whole[i:])
		c.upload(bytes.NewReader(body)).fail(413, "too_large")
	}
	h.wantFiles()
}

func TestSilentUploadsTakeNoSlot(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	addr := h.listen()
	_, meta := newMeta(nil)
	body := form(part{"meta", meta}, part{"blob", random(1052)})
	for range 20 {
		admin.hold(addr, "POST", "/api/seals", len(body)).send(body[:50])
	}
	if n := h.srv.uploads.count(); n != 0 {
		t.Errorf("%d slots taken", n)
	}
	admin.create(1052, nil)

	// Invalid metadata is refused without waiting for the blob.
	_, bad := newMeta(obj{"maxViews": 0})
	raw := form(part{"meta", bad}, part{"blob", nil})
	up := admin.hold(addr, "POST", "/api/seals", 1<<20)
	up.send(raw[:len(raw)-40])
	up.response().fail(422, "validation")
}

func TestTransfersPerClient(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	var users []*client
	for i := range 3 {
		u, _ := h.user(admin, fmt.Sprintf("user%d", i), "user")
		users = append(users, u)
	}
	var ups []*slowUpload
	for i := range 4 {
		k, meta := newMeta(nil)
		k.blob = random(100 << 10)
		ups = append(ups, users[i/2].startUpload(k, meta))
	}
	_, meta := newMeta(nil)
	body := form(part{"meta", meta}, part{"blob", random(1052)})
	users[2].upload(bytes.NewReader(body)).fail(429, "rate_limited")
	elsewhere := *users[2]
	elsewhere.ip = "198.51.100.1"
	elsewhere.upload(bytes.NewReader(body)).ok(201)
	for _, u := range ups {
		u.finish().ok(201)
	}
	users[2].upload(bytes.NewReader(body)).ok(201)

	k := admin.create(16*mib, nil)
	ticket := admin.unlock(k)
	addr := h.listen()
	local := h.client()
	local.ip = "127.0.0.1"
	var open []*http.Response
	for range maxDownloadsPerClient {
		open = append(open, admin.slowReader(addr, k, ticket))
	}
	h.srv.downloads.wait(t, maxDownloadsPerClient, "downloads")
	if r := local.download(k, ticket); r.header.Get("Retry-After") != "10" {
		t.Error(r.header)
	} else {
		r.fail(429, "rate_limited")
	}
	admin.download(k, ticket).isBlob(k) // another address
	for _, res := range open {
		res.Body.Close()
	}
	h.srv.downloads.wait(t, 0, "closed downloads")
	local.download(k, ticket).isBlob(k)
}

func TestProxyWarning(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.do("GET", "/api/status", nil).ok(200)
	c.header.Set("X-Forwarded-For", "203.0.113.9")
	c.ip = "10.0.0.1" // trusted
	c.do("GET", "/api/status", nil).ok(200)
	if s := h.log.String(); strings.Contains(s, "CINDERSEAL_TRUSTED_PROXIES") {
		t.Fatal(s)
	}
	for _, ip := range []string{"172.18.0.2", "172.18.0.2", "172.18.0.3"} {
		c.ip = ip
		c.do("GET", "/api/status", nil).ok(200)
	}
	if s := h.log.String(); strings.Count(s, "CINDERSEAL_TRUSTED_PROXIES") != 1 || !strings.Contains(s, "peer=172.18.0.2") || strings.Contains(s, "203.0.113.9") {
		t.Error(s)
	}
}
