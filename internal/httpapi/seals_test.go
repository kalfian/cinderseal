package httpapi

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

const (
	mib      = 1 << 20
	boundary = "test-boundary"
	secret   = "SECRET-LABEL"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func random(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func hash64(b []byte) string { h := sha256.Sum256(b); return b64(h[:]) }

// sealKeys is what a recipient derives from link and password.
type sealKeys struct {
	id, salt, proof, token string
	blob                   []byte
}

func (k sealKeys) path(action string) string { return "/api/open/" + k.id + "/" + action }

// unlockBody has a new ticket every time, so each one uses a view.
func (k sealKeys) unlockBody() obj {
	return obj{"linkProof": k.proof, "openToken": k.token, "ticket": b64(random(32))}
}

func (k sealKeys) wrongBody() obj {
	return obj{"linkProof": k.proof, "openToken": b64(random(32)), "ticket": b64(random(32))}
}

// newMeta returns keys and valid metadata for a new seal.
func newMeta(edits obj) (sealKeys, obj) {
	proof, token := random(32), random(32)
	k := sealKeys{salt: b64(random(16)), proof: b64(proof), token: b64(token)}
	meta := obj{"cryptoVersion": 1, "label": secret, "access": "public", "maxViews": nil, "expiresInSeconds": 3600,
		"salt": k.salt, "linkProofHash": hash64(proof), "openTokenHash": hash64(token)}
	maps.Copy(meta, edits)
	return k, meta
}

type part struct {
	name string
	body any // JSON unless []byte
}

func form(parts ...part) []byte {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	w.SetBoundary(boundary)
	for _, p := range parts {
		pw, _ := w.CreateFormFile(p.name, "blob")
		raw, ok := p.body.([]byte)
		if !ok {
			raw = mustJSON(p.body)
		}
		pw.Write(raw)
	}
	w.Close()
	return b.Bytes()
}

func (c *client) upload(body io.Reader) *response {
	c.h.t.Helper()
	up := *c
	up.header = c.header.Clone()
	up.header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	return up.do("POST", "/api/seals", body)
}

func (c *client) create(size int, edits obj) sealKeys {
	c.h.t.Helper()
	k, meta := newMeta(edits)
	k.blob = random(size)
	v := c.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", k.blob}))).ok(201)
	k.id = v["seal"].(obj)["id"].(string)
	return k
}

func (c *client) unlock(k sealKeys) string {
	c.h.t.Helper()
	body := k.unlockBody()
	c.do("POST", k.path("unlock"), body).ok(200)
	return body["ticket"].(string)
}

func (c *client) download(k sealKeys, ticket string) *response {
	c.h.t.Helper()
	d := *c
	d.header = c.header.Clone()
	d.header.Set("X-Seal-Ticket", ticket)
	return d.do("GET", k.path("blob"), nil)
}

func (r *response) isBlob(k sealKeys) {
	r.t.Helper()
	if r.status != 200 || !bytes.Equal(r.body, k.blob) {
		r.t.Fatalf("status %d, %d bytes; want the blob of %d bytes", r.status, len(r.body), len(k.blob))
	}
}

func (h *harness) files() []string {
	h.t.Helper()
	entries, err := os.ReadDir(h.blobDir)
	if err != nil {
		h.t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func (h *harness) wantFiles(want ...string) {
	h.t.Helper()
	slices.Sort(want)
	if got := h.files(); !slices.Equal(got, want) {
		h.t.Fatalf("files %v, want %v", got, want)
	}
}

func (h *harness) cleanup() {
	h.t.Helper()
	if err := h.app.Cleanup(h.t.Context()); err != nil {
		h.t.Fatal(err)
	}
}

// events returns "type detail" of each event.
func (c *client) events(k sealKeys) []string {
	c.h.t.Helper()
	var out []string
	for _, e := range c.do("GET", "/api/seals/"+k.id, nil).ok(200)["events"].([]any) {
		out = append(out, strings.TrimSpace(e.(obj)["type"].(string)+" "+e.(obj)["detail"].(string)))
	}
	return out
}

func (c *client) wantSeal(k sealKeys, status string, reason any, views float64) obj {
	c.h.t.Helper()
	s := c.do("GET", "/api/seals/"+k.id, nil).ok(200)["seal"].(obj)
	if s["status"] != status || s["burnReason"] != reason || s["viewCount"] != views || (s["burnedAt"] != nil) != (status == "burned") {
		c.h.t.Fatalf("seal %v, want %s/%v with %v views", s, status, reason, views)
	}
	return s
}

func TestSealFlow(t *testing.T) {
	h := newHarness(t)
	owner := h.admin()
	k := owner.create(5000, obj{"maxViews": 3})
	visitor := h.client()

	s := owner.wantSeal(k, "active", nil, 0)
	want := obj{"id": k.id, "label": secret, "access": "public", "status": "active", "createdAt": "2026-01-02T03:04:05Z",
		"expiresAt": "2026-01-02T04:04:05Z", "sizeBytes": 5000.0, "viewCount": 0.0, "maxViews": 3.0, "burnedAt": nil, "burnReason": nil}
	if !maps.Equal(s, want) {
		t.Errorf("seal %v", s)
	}
	list := owner.do("GET", "/api/seals", nil).ok(200)
	if !maps.Equal(list["seals"].([]any)[0].(obj), want) || list["usedBytes"] != 5000.0 || list["quotaBytes"] != 500.0*mib {
		t.Errorf("list %v", list)
	}

	info := visitor.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200)
	if !maps.Equal(info, obj{"access": "public", "loginRequired": false, "cryptoVersion": 1.0, "salt": k.salt, "sizeBytes": 5000.0,
		"expiresAt": "2026-01-02T04:04:05Z", "viewsRemaining": 3.0, "lockedUntil": nil}) {
		t.Errorf("info %v", info)
	}
	body := k.unlockBody()
	if r := visitor.do("POST", k.path("unlock"), body).ok(200); r["ticketExpiresAt"] != "2026-01-02T03:19:05Z" || len(r) != 1 {
		t.Errorf("ticket %v", r)
	}
	ticket := body["ticket"].(string)
	for range 2 { // repeatable
		d := visitor.download(k, ticket)
		d.isBlob(k)
		for name, v := range map[string]string{"Content-Length": "5000", "Content-Type": "application/octet-stream",
			"Content-Disposition": `attachment; filename="seal.bin"`, "Cache-Control": "no-store"} {
			if d.header.Get(name) != v {
				t.Errorf("%s: %q", name, d.header.Get(name))
			}
		}
	}
	owner.wantSeal(k, "active", nil, 1)
	if e := owner.events(k); !slices.Equal(e, []string{"created", "opened"}) {
		t.Errorf("events %v", e)
	}

	k2 := owner.create(1052, nil)
	h.clock.Advance(time.Second)
	k3 := owner.create(1052, obj{"label": strings.Repeat("é", 100), "access": "login"})
	seals := owner.do("GET", "/api/seals", nil).ok(200)["seals"].([]any)
	for i, id := range []string{k3.id, k2.id, k.id} {
		if seals[i].(obj)["id"] != id {
			t.Errorf("not newest first: %v", seals)
		}
	}
	for _, v := range []string{k.proof, k.token, ticket, secret} {
		if strings.Contains(h.log.String(), v) {
			t.Error("the log has a secret")
		}
	}
}

func TestTickets(t *testing.T) {
	h := newHarness(t)
	owner := h.admin()
	a, b := owner.create(2000, nil), owner.create(2000, obj{"expiresInSeconds": 300})
	c := h.client()
	ta, tb := c.unlock(a), c.unlock(b)
	c.download(b, ta).fail(404, "seal_unavailable")
	c.download(a, tb).fail(404, "seal_unavailable")
	c.download(a, "").fail(404, "seal_unavailable")
	c.download(a, a.token).fail(404, "seal_unavailable")
	h.clock.Advance(5*time.Minute - time.Millisecond)
	c.download(b, tb).isBlob(b)
	h.clock.Advance(time.Millisecond) // the seal expires before the usual 15 minutes
	c.download(b, tb).fail(404, "seal_unavailable")
	h.clock.Advance(10*time.Minute - time.Millisecond)
	c.download(a, ta).isBlob(a)
	h.clock.Advance(time.Millisecond)
	c.download(a, ta).fail(404, "seal_unavailable")
	h.cleanup()
	h.wantFiles(a.id)

	// A new expiry also limits tickets that were issued before.
	ta = c.unlock(a)
	owner.do("PATCH", "/api/seals/"+a.id, obj{"expiresAt": h.clock.Now().Add(time.Minute)}).ok(200)
	c.download(a, ta).isBlob(a)
	h.clock.Advance(time.Minute)
	c.download(a, ta).fail(404, "seal_unavailable")
}

func TestParallelUnlocksRespectViewLimit(t *testing.T) {
	h := newHarness(t)
	owner := h.admin()
	k := owner.create(2000, obj{"maxViews": 5})
	var mu sync.Mutex
	statuses, tickets := map[int]int{}, []string{}
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			body := k.unlockBody()
			r := h.client().do("POST", k.path("unlock"), body)
			mu.Lock()
			defer mu.Unlock()
			statuses[r.status]++
			if r.status == 200 {
				tickets = append(tickets, body["ticket"].(string))
			}
		})
	}
	wg.Wait()
	if !maps.Equal(statuses, map[int]int{200: 5, 404: 35}) {
		t.Fatalf("statuses %v", statuses)
	}

	// Burned at once, but the tickets work until they expire.
	owner.wantSeal(k, "burned", "views", 5)
	if e := owner.events(k); len(e) != 7 || e[6] != "burned views" {
		t.Errorf("events %v", e)
	}
	h.client().do("POST", k.path("info"), obj{"linkProof": k.proof}).fail(404, "seal_unavailable")
	h.clock.Advance(15*time.Minute - time.Millisecond)
	h.cleanup()
	for _, ticket := range tickets {
		h.client().download(k, ticket).isBlob(k)
	}
	if v := owner.do("GET", "/api/seals", nil).ok(200); v["usedBytes"] != 2000.0 {
		t.Error("a draining seal must use quota", v)
	}
	h.clock.Advance(time.Millisecond)
	h.client().download(k, tickets[0]).fail(404, "seal_unavailable")
	h.cleanup()
	h.wantFiles()
	if v := owner.do("GET", "/api/seals", nil).ok(200); v["usedBytes"] != 0.0 || len(v["seals"].([]any)) != 1 {
		t.Error(v)
	}
}

func TestLock(t *testing.T) {
	h := newHarness(t)
	owner := h.admin()
	k := owner.create(2000, nil)
	c := h.client()
	for i := range 9 {
		if e := c.do("POST", k.path("unlock"), k.wrongBody()).fail(403, "wrong_password"); e["attemptsRemaining"] != float64(9-i) {
			t.Fatal(e)
		}
	}
	c.unlock(k) // resets the counter
	// Without the link nobody can lock the seal.
	for range 15 {
		c.do("POST", k.path("unlock"), obj{"linkProof": b64(random(32)), "openToken": k.token, "ticket": b64(random(32))}).fail(404, "seal_unavailable")
	}

	for range 2 { // the counter starts again after each lock
		var mu sync.Mutex
		statuses := map[int]int{}
		var wg sync.WaitGroup
		for range 40 {
			wg.Go(func() {
				r := h.client().do("POST", k.path("unlock"), k.wrongBody())
				mu.Lock()
				defer mu.Unlock()
				statuses[r.status]++
			})
		}
		wg.Wait()
		if !maps.Equal(statuses, map[int]int{403: 10, 423: 30}) {
			t.Fatalf("statuses %v", statuses)
		}
		until := h.clock.Now().Add(15 * time.Minute).Format(time.RFC3339Nano)
		if e := c.do("POST", k.path("unlock"), k.unlockBody()).fail(423, "seal_locked"); e["lockedUntil"] != until {
			t.Error(e, until)
		}
		if v := c.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200); v["lockedUntil"] != until {
			t.Error(v)
		}
		h.clock.Advance(15*time.Minute - time.Millisecond)
		c.do("POST", k.path("unlock"), k.unlockBody()).fail(423, "seal_locked")
		h.clock.Advance(time.Millisecond)
		if v := c.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200); v["lockedUntil"] != nil {
			t.Error(v)
		}
	}
	c.unlock(k)
	owner.wantSeal(k, "active", nil, 2)
	if e := owner.events(k); !slices.Equal(e, []string{"created", "opened", "locked", "locked", "opened"}) {
		t.Errorf("events %v", e)
	}
}

func TestUnavailableIsUniform(t *testing.T) {
	h := newHarness(t)
	owner := h.admin()
	mk := func(edits obj) sealKeys { return owner.create(1052, edits) }
	expiredCleaned := mk(obj{"expiresInSeconds": 300})
	h.clock.Advance(5 * time.Minute)
	h.cleanup()
	expired, viewed, burned, adminBurned := mk(obj{"expiresInSeconds": 300}), mk(obj{"maxViews": 1, "expiresInSeconds": 7200}), mk(nil), mk(nil)
	h.client().unlock(viewed)
	owner.do("POST", "/api/seals/"+burned.id+"/burn", nil).ok(200)
	owner.do("POST", "/api/admin/seals/"+adminBurned.id+"/burn", nil).ok(200)
	h.clock.Advance(5 * time.Minute) // expired, without cleanup
	unproven, unprovenLogin := mk(nil), mk(obj{"access": "login"})
	unproven.proof, unprovenLogin.proof = b64(random(32)), b64(random(32))
	unknown := unproven
	unknown.id = app.NewID()

	var first *response
	for name, k := range map[string]sealKeys{"unknown": unknown, "expired": expired, "expired and cleaned": expiredCleaned, "views": viewed,
		"owner": burned, "admin": adminBurned, "wrong proof": unproven, "wrong proof, login": unprovenLogin} {
		c := h.client()
		for _, r := range []*response{c.do("POST", k.path("info"), obj{"linkProof": k.proof}), c.do("POST", k.path("unlock"), k.unlockBody()), c.download(k, "x")} {
			r.fail(404, "seal_unavailable")
			if first == nil {
				first = r
			}
			if !bytes.Equal(r.body, first.body) || !maps.EqualFunc(r.header, first.header, slices.Equal) {
				t.Errorf("%s differs: %s %v", name, r.body, r.header)
			}
		}
	}
	for _, bad := range []string{"", "x", unproven.proof + "=", unproven.proof + "\n", unproven.proof[:42]} {
		h.client().do("POST", unproven.path("info"), obj{"linkProof": bad}).fail(422, "validation")
		h.client().do("POST", unproven.path("unlock"), obj{"linkProof": unproven.proof, "openToken": bad, "ticket": unproven.token}).fail(422, "validation")
		h.client().do("POST", unproven.path("unlock"), obj{"linkProof": unproven.proof, "openToken": unproven.token, "ticket": bad}).fail(422, "validation")
	}
}

func TestOpenRateLimits(t *testing.T) {
	h := newHarness(t)
	owner := h.admin()
	k := owner.create(1052, nil)
	c := h.client()
	for range 200 {
		c.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200)
	}
	for range 60 {
		c.do("POST", k.path("info"), obj{"linkProof": k.token}).fail(404, "seal_unavailable")
	}
	if r := c.do("POST", k.path("info"), obj{"linkProof": k.token}); r.header.Get("Retry-After") != "900" {
		t.Error(r.header)
	} else {
		r.fail(429, "rate_limited")
	}
	c.do("POST", "/api/open/unknown/unlock", k.unlockBody()).fail(429, "rate_limited")
	c.download(k, "wrong").fail(429, "rate_limited")
	// Others behind the same address can still open their seals.
	c.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200)
	c.download(k, c.unlock(k)).isBlob(k)
	h.clock.Advance(15 * time.Minute)
	c.do("POST", k.path("info"), obj{"linkProof": k.token}).fail(404, "seal_unavailable")
	for range 899 {
		c.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200)
	}
	c.do("POST", k.path("info"), obj{"linkProof": k.proof}).fail(429, "rate_limited")
}

func TestBurnKillsTickets(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	owner, _ := h.user(admin, "alice", "user")
	c := h.client()
	for _, maxViews := range []any{nil, 1} { // active, and draining after the last view
		for by, burn := range map[string]func(sealKeys){
			"owner":   func(k sealKeys) { owner.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200) },
			"admin":   func(k sealKeys) { admin.do("POST", "/api/admin/seals/"+k.id+"/burn", nil).ok(200) },
			"expired": func(k sealKeys) { h.clock.Advance(5 * time.Minute) },
		} {
			k := owner.create(2000, obj{"maxViews": maxViews, "expiresInSeconds": 300})
			ticket := c.unlock(k)
			c.download(k, ticket).isBlob(k)
			burn(k)
			c.download(k, ticket).fail(404, "seal_unavailable")
			if by == "expired" {
				want := any("expired")
				if maxViews != nil {
					want = "views"
				}
				if s := owner.wantSeal(k, "burned", want, 1); maxViews == nil && s["burnedAt"] != s["expiresAt"] { // before cleanup
					t.Error(s)
				}
				h.cleanup()
			}
			h.wantFiles()
			reason, last := any(by), "burned "+by
			if maxViews != nil {
				reason = "views"
				if by == "expired" {
					last = "burned views"
				}
			}
			if by == "admin" {
				last = "admin_burned admin"
			}
			owner.wantSeal(k, "burned", reason, 1)
			events := owner.events(k)
			if events[len(events)-1] != last {
				t.Errorf("%s: events %v", by, events)
			}
			var secrets int
			if err := h.db.QueryRow(`SELECT count(*) FROM seals WHERE salt IS NOT NULL OR link_proof_hash IS NOT NULL
				OR open_token_hash IS NOT NULL OR has_blob = 1`).Scan(&secrets); err != nil || secrets != 0 {
				t.Errorf("%d rows keep secrets, %v", secrets, err)
			}
			// Idempotent: nothing changes and nothing is logged again.
			owner.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200)
			admin.do("POST", "/api/admin/seals/"+k.id+"/burn", nil).ok(200)
			owner.wantSeal(k, "burned", reason, 1)
			if again := owner.events(k); len(again) != len(events) {
				t.Errorf("events %v", again)
			}
		}
	}
	if n := strings.Count(string(admin.do("GET", "/api/admin/audit", nil).body), `"seal_burned"`); n != 2 {
		t.Errorf("%d audit entries", n)
	}
	// Burning a seal that expired but was not cleaned up yet.
	k := owner.create(2000, obj{"expiresInSeconds": 300})
	h.clock.Advance(6 * time.Minute)
	if v := owner.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200)["seal"].(obj); v["burnReason"] != "expired" || v["burnedAt"] != v["expiresAt"] {
		t.Error(v)
	}
	h.wantFiles()
}

func TestLoginOnly(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	bob, bobID := h.user(admin, "bob", "user")
	carol := h.client()
	_, temp := h.createUser(admin, "carol", "user")
	carol.do("POST", "/api/login", creds("carol", temp)).ok(200)
	k := admin.create(2000, obj{"access": "login", "maxViews": 5})
	guest := h.client()

	for c, want := range map[*client]bool{guest: true, carol: true, bob: false} {
		if v := c.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200); v["loginRequired"] != want || v["access"] != "login" {
			t.Error(v)
		}
	}
	for range 12 { // before the password, so not an attempt
		guest.do("POST", k.path("unlock"), k.wrongBody()).fail(401, "login_required")
	}
	carol.do("POST", k.path("unlock"), k.unlockBody()).fail(403, "password_change_required")
	if e := bob.do("POST", k.path("unlock"), k.wrongBody()).fail(403, "wrong_password"); e["attemptsRemaining"] != 9.0 {
		t.Error(e)
	}
	ticket := bob.unlock(k)
	bob.download(k, ticket).isBlob(k)
	guest.download(k, ticket).fail(401, "login_required")
	carol.download(k, ticket).fail(403, "password_change_required")

	// The access mode at the time of the download counts.
	admin.do("PATCH", "/api/seals/"+k.id, obj{"access": "public"}).ok(200)
	guest.download(k, ticket).isBlob(k)
	guestTicket := guest.unlock(k)
	admin.do("PATCH", "/api/admin/seals/"+k.id, obj{"access": "login"}).ok(200)
	guest.download(k, guestTicket).fail(401, "login_required")
	admin.wantSeal(k, "active", nil, 2)
	admin.do("PATCH", "/api/admin/users/"+bobID, obj{"disabled": true}).ok(200)
	bob.download(k, ticket).fail(401, "login_required")
}

func TestCreateValidation(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	good := random(1052)
	for _, e := range []struct {
		field string
		value any
	}{
		{"cryptoVersion", 2}, {"cryptoVersion", 0}, {"label", strings.Repeat("é", 101)}, {"access", "x"}, {"access", nil},
		{"maxViews", 0}, {"maxViews", 101}, {"maxViews", -1}, {"expiresInSeconds", 299}, {"expiresInSeconds", 2592001},
		{"salt", b64(random(15))}, {"salt", ""}, {"salt", b64(random(16))[:21] + "_"}, {"linkProofHash", b64(random(33))},
		{"openTokenHash", strings.Repeat("!", 43)}, {"openTokenHash", b64(random(32)) + "="},
	} {
		_, meta := newMeta(obj{e.field: e.value})
		if err := c.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", good}))).fail(422, "validation"); err["field"] != e.field {
			t.Errorf("%v: %v", e, err)
		}
	}
	_, meta := newMeta(nil)
	delete(meta, "maxViews")
	if e := c.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", good}))).fail(422, "validation"); e["field"] != "maxViews" {
		t.Error(e)
	}
	_, meta = newMeta(nil)
	if e := c.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", good[:1051]}))).fail(422, "validation"); e["field"] != "blob" {
		t.Error(e)
	}
	for _, edits := range []obj{{"maxViews": 1, "expiresInSeconds": 300}, {"maxViews": 100, "expiresInSeconds": 2592000}, {"label": ""}} {
		c.do("POST", "/api/seals/"+c.create(1052, edits).id+"/burn", nil).ok(200)
	}

	m, b := part{"meta", meta}, part{"blob", good}
	full := form(m, b)
	end := len("\r\n--" + boundary + "--\r\n")
	for name, body := range map[string][]byte{
		"empty": nil, "no parts": form(), "wrong order": form(b, m), "only meta": form(m), "only blob": form(b), "two metas": form(m, m, b),
		"extra part": form(m, b, part{"more", obj{}}), "extra blob": form(m, b, b), "unknown field": form(part{"meta", obj{"x": 1}}, b),
		"meta is no JSON": form(part{"meta", []byte("{")}, b), "meta twice in one": form(part{"meta", []byte("{} {}")}, b),
		"cut in the blob": full[:len(full)-end-10], "cut before the end marker": full[:len(full)-end],
		"cut in the end marker": full[:len(full)-4],
	} {
		h.clock.Advance(15 * time.Minute)                                                                // unfinished uploads are limited
		for _, body := range []io.Reader{bytes.NewReader(body), io.MultiReader(bytes.NewReader(body))} { // with and without Content-Length
			if r := c.upload(body); r.status != 400 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
	}
	if r := c.upload(bytes.NewReader(form(part{"meta", []byte(strings.Repeat(" ", maxJSONBytes+1))}, b))); r.status != 413 {
		t.Errorf("large meta: %d", r.status)
	}
	c.do("POST", "/api/seals", obj{}).fail(400, "bad_request") // no multipart
	h.client().upload(bytes.NewReader(full)).fail(401, "unauthorized")
	h.wantFiles()
}

func TestSizeLimit(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	c.do("PATCH", "/api/admin/settings", obj{"maxSealBytes": mib}).ok(200)
	c.create(mib+65536, nil)
	_, meta := newMeta(nil)
	for _, size := range []int{mib + 65537, 3 * mib} {
		body := form(part{"meta", meta}, part{"blob", random(size)})
		c.upload(bytes.NewReader(body)).fail(413, "too_large")
		c.upload(io.MultiReader(bytes.NewReader(body))).fail(413, "too_large")
	}
	unread := &countingReader{r: bytes.NewReader(nil)}
	r := httptest.NewRequest("POST", "/api/seals", unread)
	r.ContentLength = 3 * mib
	r.AddCookie(c.cookie)
	w := recorder{httptest.NewRecorder()}
	h.srv.ServeHTTP(w, r)
	if w.Code != 413 || unread.reads != 0 {
		t.Errorf("Content-Length not used: %d after %d reads", w.Code, unread.reads)
	}
	if n := len(h.files()); n != 1 {
		t.Errorf("%d files", n)
	}
}

type countingReader struct {
	r     io.Reader
	reads int
}

func (c *countingReader) Read(p []byte) (int, error) { c.reads++; return c.r.Read(p) }

// slowUpload is a request that waits in the middle of the blob.
type slowUpload struct {
	h    *harness
	pw   *io.PipeWriter
	rest []byte
	res  chan *response
}

func (c *client) startUpload(k sealKeys, meta obj) *slowUpload {
	c.h.t.Helper()
	before := len(c.h.files())
	body := form(part{"meta", meta}, part{"blob", k.blob})
	pr, pw := io.Pipe()
	u := &slowUpload{c.h, pw, body[len(body)/2:], make(chan *response, 1)}
	go func() {
		r := c.upload(pr)
		pr.Close()
		u.res <- r
	}()
	pw.Write(body[:len(body)/2])
	for range 500 {
		if len(c.h.files()) > before {
			return u
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.h.t.Fatal("the upload did not start")
	return nil
}

func (u *slowUpload) finish() *response {
	u.pw.Write(u.rest)
	u.pw.Close()
	return <-u.res
}

func TestParallelUploadsRespectQuotas(t *testing.T) {
	for _, quota := range []string{"user", "server"} {
		h := newHarness(t)
		a := h.admin()
		b := a
		if quota == "server" {
			b, _ = h.user(a, "bob", "user")
		}
		a.do("PATCH", "/api/admin/settings", obj{quota + "QuotaBytes": mib}).ok(200)
		var ups []*slowUpload
		for _, c := range []*client{a, b} {
			k, meta := newMeta(nil)
			k.blob = random(600 << 10)
			ups = append(ups, c.startUpload(k, meta))
		}
		ups[0].finish().ok(201)
		ups[1].finish().fail(409, quota+"_quota_exceeded")
		if n := len(h.files()); n != 1 {
			t.Errorf("%d files", n)
		}
		// Known sizes are refused before the upload.
		_, meta := newMeta(nil)
		b.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", random(600 << 10)}))).fail(409, quota+"_quota_exceeded")
		k := b.create(mib-600<<10, nil) // exactly full
		b.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", random(1052)}))).fail(409, quota+"_quota_exceeded")
		b.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200)
		b.create(1052, nil)
	}
}

func TestUploadSlots(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	var ups []*slowUpload
	for range 2 {
		k, meta := newMeta(nil)
		k.blob = random(100 << 10)
		ups = append(ups, alice.startUpload(k, meta))
	}
	_, meta := newMeta(nil)
	body := form(part{"meta", meta}, part{"blob", random(1052)})
	if r := alice.upload(bytes.NewReader(body)); r.header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	} else {
		r.fail(429, "rate_limited")
	}
	bob, bobID := h.user(alice, "bob", "user")
	bob.create(1052, nil)
	ups[0].finish().ok(201)
	alice.create(1052, nil)
	ups[1].pw.CloseWithError(io.ErrUnexpectedEOF)
	(<-ups[1].res).fail(400, "bad_request")
	if n := len(h.files()); n != 3 {
		t.Errorf("%d files", n)
	}

	// The account is deleted during the upload.
	k, meta := newMeta(nil)
	k.blob = random(100 << 10)
	up := bob.startUpload(k, meta)
	alice.do("DELETE", "/api/admin/users/"+bobID, nil).ok(200)
	up.finish().fail(401, "unauthorized")
	if n := len(h.files()); n != 2 {
		t.Errorf("%d files", n)
	}

	var all []*app.Upload
	for i := range 32 {
		var m app.SealMeta
		if err := json.Unmarshal(mustJSON(meta), &m); err != nil {
			t.Fatal(err)
		}
		u, err := h.app.StartUpload(app.Caller{User: app.User{ID: fmt.Sprint(i)}}, m, mib)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, u)
	}
	alice.upload(bytes.NewReader(body)).fail(429, "rate_limited")
	for _, u := range all {
		u.Close()
	}
	alice.create(1052, nil)
}

func TestUpdateSeal(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	k := c.create(1052, obj{"maxViews": 5})
	path := "/api/seals/" + k.id
	h.client().unlock(k)
	h.client().unlock(k)
	created := h.clock.Now()
	h.clock.Advance(time.Minute)
	now := h.clock.Now()
	for _, e := range []struct {
		field  string
		value  any
		status int
	}{
		{"label", strings.Repeat("x", 101), 422}, {"access", "x", 422}, {"maxViews", 2, 422}, {"maxViews", 0, 422}, {"maxViews", 101, 422},
		{"expiresAt", now, 422}, {"expiresAt", created.Add(30*24*time.Hour + time.Millisecond), 422}, {"expiresAt", "soon", 400},
		{"maxViews", "3", 400}, {"viewCount", 0, 400},
	} {
		r := c.do("PATCH", path, obj{e.field: e.value})
		if r.status != e.status || e.status == 422 && r.ok(422)["error"].(obj)["field"] != e.field {
			t.Errorf("%v: %d %s", e, r.status, r.body)
		}
	}
	c.do("PATCH", path, obj{"label": "changed", "maxViews": 1}).fail(422, "validation")
	c.do("PATCH", path, obj{}).fail(400, "bad_request")
	if s := c.wantSeal(k, "active", nil, 2); s["label"] != secret || s["maxViews"] != 5.0 {
		t.Error("a refused change was applied", s)
	}
	c.do("PATCH", path, obj{"label": secret, "access": "public", "maxViews": 5}).ok(200) // no change, no event
	if e := c.events(k); len(e) != 3 {
		t.Error(e)
	}

	if s := c.do("PATCH", path, obj{"maxViews": 3}).ok(200)["seal"].(obj); s["maxViews"] != 3.0 {
		t.Error(s)
	}
	if s := c.do("PATCH", path, obj{"maxViews": nil}).ok(200)["seal"].(obj); s["maxViews"] != nil {
		t.Error(s)
	}
	once := c.create(1052, obj{"maxViews": 1})
	for _, limit := range []any{2, nil} {
		c.do("PATCH", "/api/seals/"+once.id, obj{"maxViews": limit}).fail(422, "validation")
	}
	last := created.Add(30 * 24 * time.Hour)
	s := c.do("PATCH", path, obj{"label": "new", "access": "login", "expiresAt": last.In(time.FixedZone("", 3600))}).ok(200)["seal"].(obj)
	if s["label"] != "new" || s["access"] != "login" || s["expiresAt"] != last.Format(time.RFC3339) || s["maxViews"] != nil {
		t.Error(s)
	}
	if got := c.wantSeal(k, "active", nil, 2); !maps.Equal(got, s) {
		t.Errorf("stored %v, returned %v", got, s)
	}
	if e := c.events(k); !slices.Equal(e[3:], []string{"updated", "updated", "updated login"}) {
		t.Error(e)
	}
	c.do("PATCH", path, obj{"expiresAt": h.clock.Now().Add(time.Hour)}).ok(200)
	h.clock.Advance(time.Hour) // expired, without cleanup
	c.do("PATCH", path, obj{"expiresAt": created.Add(30 * 24 * time.Hour)}).fail(409, "seal_burned")
}

func TestOwnership(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	alice, _ := h.user(admin, "alice", "user")
	bob, _ := h.user(admin, "bob", "user")
	k := alice.create(1052, nil)
	path := "/api/seals/" + k.id
	for _, c := range []*client{bob, admin} { // administrators have their own endpoints
		c.do("GET", path, nil).fail(404, "not_found")
		c.do("PATCH", path, obj{"label": "x"}).fail(404, "not_found")
		c.do("POST", path+"/burn", nil).fail(404, "not_found")
		if v := c.do("GET", "/api/seals", nil).ok(200); len(v["seals"].([]any)) != 0 || v["usedBytes"] != 0.0 {
			t.Error(v)
		}
	}
	for _, r := range [][2]string{{"GET", ""}, {"PATCH", "/" + k.id}, {"POST", "/" + k.id + "/burn"}} {
		bob.do(r[0], "/api/admin/seals"+r[1], obj{}).fail(403, "forbidden")
		h.client().do(r[0], "/api/seals"+r[1], obj{}).fail(401, "unauthorized")
	}
	alice.wantSeal(k, "active", nil, 0)
}

func TestAdminSeals(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	alice, _ := h.user(admin, "alice", "user")
	k := alice.create(1052, nil)
	alice.do("PATCH", "/api/seals/"+k.id, obj{"label": secret + "2"}).ok(200)
	path := "/api/admin/seals/" + k.id
	list := admin.do("GET", "/api/admin/seals", nil)
	v := list.ok(200)
	s := v["seals"].([]any)[0].(obj)
	if s["owner"] != "alice" || s["id"] != k.id || len(s) != 11 || v["usedBytes"] != 1052.0 || v["quotaBytes"] != 10240.0*mib {
		t.Error(v)
	}
	admin.do("PATCH", path, obj{"access": "public"}).ok(200) // no change, no entries
	patched := admin.do("PATCH", path, obj{"access": "login"})
	if s := patched.ok(200)["seal"].(obj); s["access"] != "login" || s["owner"] != "alice" {
		t.Error(s)
	}
	admin.do("PATCH", path, obj{"access": "x"}).fail(422, "validation")
	admin.do("PATCH", path, obj{}).fail(422, "validation")
	refused := admin.do("PATCH", path, obj{"label": "x"})
	refused.fail(400, "bad_request")
	burned := admin.do("POST", path+"/burn", nil)
	if s := burned.ok(200)["seal"].(obj); s["status"] != "burned" || s["burnReason"] != "admin" {
		t.Error(s)
	}
	h.wantFiles()
	admin.do("PATCH", path, obj{"access": "public"}).fail(409, "seal_burned")
	admin.do("PATCH", "/api/admin/seals/nope", obj{"access": "public"}).fail(404, "not_found")
	admin.do("POST", "/api/admin/seals/nope/burn", nil).fail(404, "not_found")
	if e := alice.events(k); !slices.Equal(e, []string{"created", "updated", "admin_access_changed login", "admin_burned admin"}) {
		t.Error(e)
	}

	audit := admin.do("GET", "/api/admin/audit", nil)
	var got []string
	for _, x := range audit.ok(200)["entries"].([]any)[:2] {
		e := x.(obj)
		if e["target"] != k.id || e["actor"] != "admin" {
			t.Error(e)
		}
		got = append(got, e["action"].(string)+" "+e["detail"].(string))
	}
	if !slices.Equal(got, []string{"seal_burned owner: alice", "seal_access_changed owner: alice, access: login"}) {
		t.Error(got)
	}
	for _, r := range []*response{list, patched, refused, burned, audit, admin.do("GET", "/api/admin/seals", nil), admin.do("GET", "/api/admin/users", nil)} {
		if bytes.Contains(r.body, []byte(secret)) || bytes.Contains(r.body, []byte(`"label"`)) {
			t.Errorf("label in an admin response: %s", r.body)
		}
	}
}

func TestExpiryWithoutCleanup(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	k := c.create(1052, obj{"expiresInSeconds": 300})
	h.clock.Advance(5*time.Minute - time.Millisecond)
	c.wantSeal(k, "active", nil, 0)
	c.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200)
	h.clock.Advance(time.Millisecond)
	c.wantSeal(k, "burned", "expired", 0)
	for _, path := range []string{"/api/seals", "/api/admin/seals?status=burned"} {
		s := c.do("GET", path, nil).ok(200)["seals"].([]any)[0].(obj)
		if s["status"] != "burned" || s["burnReason"] != "expired" || s["burnedAt"] != s["expiresAt"] {
			t.Error(path, s)
		}
	}
	c.do("POST", k.path("unlock"), k.unlockBody()).fail(404, "seal_unavailable")
	c.do("PATCH", "/api/seals/"+k.id, obj{"label": "x"}).fail(409, "seal_burned")
	c.do("PATCH", "/api/admin/seals/"+k.id, obj{"access": "login"}).fail(409, "seal_burned")
	h.cleanup()
	h.wantFiles()
	c.wantSeal(k, "burned", "expired", 0)
	if e := c.events(k); !slices.Equal(e, []string{"created", "burned expired"}) {
		t.Error(e)
	}
}

func TestCleanupFiles(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	kept, burned := c.create(1052, nil), c.create(1052, nil)
	c.do("POST", "/api/seals/"+burned.id+"/burn", nil).ok(200)
	// Left over from crashes: before the rename, before the insert, and a
	// deletion that did not reach the disk.
	for _, name := range []string{app.NewID() + ".tmp", app.NewID(), burned.id} {
		if err := os.WriteFile(filepath.Join(h.blobDir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	k, meta := newMeta(nil)
	k.blob = random(200 << 10)
	up := c.startUpload(k, meta)
	h.cleanup()
	if files := h.files(); len(files) != 2 {
		t.Fatalf("files %v", files)
	}
	k.id = up.finish().ok(201)["seal"].(obj)["id"].(string)
	h.wantFiles(kept.id, k.id)
	c.download(k, c.unlock(k)).isBlob(k)

	// Cleanup at any moment of an upload.
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				if err := h.app.Cleanup(t.Context()); err != nil {
					t.Error(err)
				}
			}
		}
	}()
	for range 30 {
		k := c.create(1052, nil)
		c.download(k, c.unlock(k)).isBlob(k)
	}
	close(stop)
	<-done
}

func TestFailedDeletionIsRetried(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	alice, aliceID := h.user(admin, "alice", "user")
	// A directory with content cannot be removed like a file, even by root.
	block := func(k sealKeys) (unblock func()) {
		path := filepath.Join(h.blobDir, k.id)
		if err := os.Rename(path, path+"-moved"); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(path, "x"), 0o700); err != nil {
			t.Fatal(err)
		}
		return func() {
			os.RemoveAll(path)
			os.Rename(path+"-moved", path)
		}
	}
	k := alice.create(1052, nil)
	ticket := h.client().unlock(k)
	unblock := block(k)
	alice.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200)
	if !strings.Contains(h.log.String(), "cleanup will retry") {
		t.Error("the failure was not logged")
	}
	h.client().download(k, ticket).fail(404, "seal_unavailable")
	h.clock.Advance(31 * 24 * time.Hour)
	h.cleanup() // keeps the record, since the file still exists
	unblock()
	var n int
	if h.db.QueryRow("SELECT count(*) FROM seals WHERE has_blob = 1").Scan(&n); n != 1 {
		t.Errorf("%d blobs on record", n)
	}
	h.wantFiles(k.id)
	h.cleanup()
	h.wantFiles()

	admin.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
	alice.do("POST", "/api/login", creds("alice", userPassword)).ok(200)
	k = alice.create(1052, nil)
	unblock = block(k)
	admin.do("DELETE", "/api/admin/users/"+aliceID, nil).ok(200)
	unblock()
	h.wantFiles(k.id)
	h.cleanup()
	h.wantFiles()
}

func TestRecordRetention(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	k := c.create(1052, nil)
	c.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200)
	h.clock.Advance(24 * time.Hour)
	live := c.create(1052, obj{"expiresInSeconds": 2592000})
	for _, e := range []struct {
		wait time.Duration
		want int
	}{{29*24*time.Hour - time.Millisecond, 2}, {time.Millisecond, 1}} {
		h.clock.Advance(e.wait)
		h.cleanup()
		c.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
		if n := len(c.do("GET", "/api/seals", nil).ok(200)["seals"].([]any)); n != e.want {
			t.Errorf("%d records, want %d", n, e.want)
		}
	}
	c.do("GET", "/api/seals/"+k.id, nil).fail(404, "not_found")
	c.wantSeal(live, "active", nil, 0)
}

func TestUserSeals(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	alice, id := h.user(admin, "alice", "user")
	active, draining := alice.create(1052, nil), alice.create(1052, obj{"maxViews": 1})
	c := h.client()
	tickets := []string{c.unlock(active), c.unlock(draining)}
	admin.do("PATCH", "/api/admin/users/"+id, obj{"disabled": true}).ok(200)
	c.download(active, tickets[0]).fail(404, "seal_unavailable") // closed, but not burned
	if v := admin.do("DELETE", "/api/admin/users/"+id, nil).ok(200); v["burnedSeals"] != 1.0 {
		t.Error(v)
	}
	h.wantFiles()
	c.download(active, tickets[0]).fail(404, "seal_unavailable")
	c.download(draining, tickets[1]).fail(404, "seal_unavailable")
	c.do("POST", active.path("info"), obj{"linkProof": active.proof}).fail(404, "seal_unavailable")
}

// TestRealConnections covers what a recorder cannot: lost clients, and a burn
// in the middle of a download.
func TestRealConnections(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	ts := httptest.NewUnstartedServer(nil)
	ts.Config = h.srv.HTTPServer()
	ts.Start()
	defer ts.Close()

	k, meta := newMeta(nil)
	k.blob = random(4 * mib)
	body := form(part{"meta", meta}, part{"blob", k.blob})
	pr, pw := io.Pipe()
	req, _ := http.NewRequest("POST", ts.URL+"/api/seals", pr)
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	req.AddCookie(c.cookie)
	go func() {
		pw.Write(body[:2*mib])
		for len(h.files()) == 0 {
			time.Sleep(time.Millisecond)
		}
		pw.CloseWithError(io.ErrClosedPipe) // aborts the connection
	}()
	if res, err := http.DefaultClient.Do(req); err == nil {
		t.Fatal(res.Status)
	}
	for i := 0; len(h.files()) > 0; i++ {
		if i == 500 {
			t.Fatal("the lost upload left", h.files())
		}
		time.Sleep(10 * time.Millisecond)
	}

	k = c.create(8*mib, nil)
	req, _ = http.NewRequest("GET", ts.URL+k.path("blob"), nil)
	req.Header.Set("X-Seal-Ticket", c.unlock(k))
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 || res.ContentLength != 8*mib {
		t.Fatal(res, err)
	}
	defer res.Body.Close()
	first := make([]byte, 1000)
	if _, err := io.ReadFull(res.Body, first); err != nil {
		t.Fatal(err)
	}
	c.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200)
	h.wantFiles()
	rest, err := io.ReadAll(res.Body)
	if err == nil && !bytes.Equal(append(first, rest...), k.blob) {
		t.Error("the download finished with wrong data")
	}
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 404 {
		t.Error(res, err)
	}
}
