package httpapi

import (
	"bytes"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

// Repeating an unlock with the same ticket is how a client recovers from a
// lost answer.
func TestUnlockIsResumable(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	c := h.client()
	unlock := func(c *client, k sealKeys, body obj) *response { return c.do("POST", k.path("unlock"), body) }

	for _, maxViews := range []any{nil, 1} {
		k := admin.create(1052, obj{"maxViews": maxViews})
		body := k.unlockBody()
		first := unlock(c, k, body)
		h.clock.Advance(15*time.Minute - time.Millisecond)
		if again := unlock(c, k, body); first.status != 200 || !bytes.Equal(first.body, again.body) {
			t.Errorf("%s then %s", first.body, again.body)
		}
		status, reason := "active", any(nil)
		if maxViews != nil {
			status, reason = "burned", "views"
			unlock(c, k, k.unlockBody()).fail(404, "seal_unavailable")
		}
		admin.wantSeal(k, status, reason, 1)
		// Holding a ticket for one seal says nothing about others.
		other := admin.create(1052, nil)
		wrong := other.unlockBody()
		wrong["ticket"] = body["ticket"]
		if e := unlock(c, other, wrong).fail(422, "validation"); e["field"] != "ticket" {
			t.Error(e)
		}
		wrong["openToken"] = k.token
		unlock(c, other, wrong).fail(403, "wrong_password")
		wrong["linkProof"] = k.proof
		unlock(c, other, wrong).fail(404, "seal_unavailable")
		unknown := other
		unknown.id = app.NewID()
		unlock(c, unknown, wrong).fail(404, "seal_unavailable")
		admin.wantSeal(other, "active", nil, 0)
		c.download(other, body["ticket"].(string)).fail(404, "seal_unavailable")

		h.clock.Advance(time.Millisecond) // the ticket is over, with and without cleanup
		if maxViews != nil {
			unlock(c, k, body).fail(404, "seal_unavailable")
		} else {
			unlock(c, k, body).ok(200)
			admin.wantSeal(k, "active", nil, 2)
		}
	}

	burns := map[string]func(sealKeys){
		"owner": func(k sealKeys) { admin.do("POST", "/api/seals/"+k.id+"/burn", nil).ok(200) },
		"admin": func(k sealKeys) { admin.do("POST", "/api/admin/seals/"+k.id+"/burn", nil).ok(200) },
		"expired": func(k sealKeys) {
			h.exec("UPDATE seals SET expires_at = ? WHERE id = ?", h.clock.Now().UnixMilli(), k.id)
		},
	}
	for name, burn := range burns {
		for _, maxViews := range []any{nil, 1} {
			k := admin.create(1052, obj{"maxViews": maxViews})
			body := k.unlockBody()
			unlock(c, k, body).ok(200)
			burn(k)
			if r := unlock(c, k, body); r.status != 404 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
	}

	// The session still counts for login-only seals.
	k := admin.create(1052, obj{"access": "login", "maxViews": 1})
	body := k.unlockBody()
	unlock(admin, k, body).ok(200)
	unlock(c, k, body).fail(401, "login_required")
	unlock(admin, k, body).ok(200)
	bot := h.bearer(admin.token("bot", app.ScopeSealsRead).secret)
	unlock(bot, k, body).fail(403, "insufficient_scope")
}

func TestParallelRetriesUseOneView(t *testing.T) {
	h := newHarness(t)
	owner := h.admin()
	for _, maxViews := range []any{1, nil} {
		k := owner.create(1052, obj{"maxViews": maxViews})
		body := k.unlockBody()
		var mu sync.Mutex
		var wg sync.WaitGroup
		answers := map[string]int{}
		for range 20 {
			wg.Go(func() {
				r := h.client().do("POST", k.path("unlock"), body)
				mu.Lock()
				defer mu.Unlock()
				answers[fmt.Sprint(r.status, string(r.body))]++
			})
		}
		wg.Wait()
		if len(answers) != 1 || slices.Collect(maps.Values(answers))[0] != 20 {
			t.Error(answers)
		}
		if s := owner.do("GET", "/api/seals/"+k.id, nil).ok(200)["seal"].(obj); s["viewCount"] != 1.0 {
			t.Error(s)
		}
	}
}

func TestChangeLimits(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	bob, _ := h.user(alice, "bob", "user")
	k := alice.create(1052, nil)
	path := "/api/seals/" + k.id
	bot := h.bearer(alice.token("bot", app.ScopeSealsWrite).secret)
	for i := range 300 {
		c := []*client{alice, bot}[i%2]
		c.do("PATCH", path, obj{"label": fmt.Sprint(i)}).ok(200)
		c.do("PATCH", path, obj{"label": fmt.Sprint(i)}).ok(200) // changes nothing
	}
	for _, c := range []*client{alice, bot} {
		if r := c.do("PATCH", path, obj{"label": "x"}); r.header.Get("Retry-After") != "3600" {
			t.Error(r.header)
		} else {
			r.fail(429, "rate_limited")
		}
	}
	if s := alice.wantSeal(k, "active", nil, 0); s["label"] != "299" {
		t.Error("a refused change was applied", s)
	}
	if n := len(alice.events(k)); n != 200 {
		t.Errorf("%d events", n)
	}
	bobs := bob.create(1052, nil)
	bob.do("PATCH", "/api/seals/"+bobs.id, obj{"label": "x"}).ok(200)

	// Burning has its own limit, and repeats are free.
	for range 301 {
		alice.do("POST", path+"/burn", nil).ok(200)
	}
	at := h.clock.Now().UnixMilli()
	h.insertSeals("admin", "live", 300, at, at+int64(time.Hour/time.Millisecond), 0)
	for i := range 299 {
		alice.do("POST", fmt.Sprintf("/api/seals/live%d/burn", i+1), nil).ok(200)
	}
	alice.do("POST", "/api/seals/live300/burn", nil).fail(429, "rate_limited")
	var active int
	if h.db.QueryRow("SELECT count(*) FROM seals WHERE id = 'live300' AND burned_at IS NULL").Scan(&active); active != 1 {
		t.Error("a refused burn was applied")
	}
	alice.do("POST", path+"/burn", nil).ok(200)
	h.clock.Advance(time.Hour - time.Millisecond)
	alice.do("POST", "/api/seals/live300/burn", nil).fail(429, "rate_limited")
}

// insertSeals adds n seals named prefix1, prefix2, ... that were created at the
// same moment. They are burned if burnedAt is not 0, and then have no file.
func (h *harness) insertSeals(owner, prefix string, n int, created, expires, burnedAt int64) {
	h.t.Helper()
	h.exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?1)
		INSERT INTO seals (id, owner_id, label, access, crypto_version, salt, link_proof_hash, open_token_hash,
			size_bytes, has_blob, created_at, expires_at, burned_at, burn_reason)
		SELECT ?2 || i, (SELECT id FROM users WHERE username = ?3), '', 'public', 1, iif(?6 = 0, x'00', NULL), iif(?6 = 0, x'00', NULL),
			iif(?6 = 0, x'00', NULL), 1, ?6 = 0, ?4, ?5, nullif(?6, 0), iif(?6 = 0, NULL, 'owner') FROM n`,
		n, prefix, owner, created, expires, burnedAt)
}

func TestNewTokenLimit(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	bob, _ := h.user(alice, "bob", "user")
	body := obj{"name": "x", "scopes": everyScope, "expiresInDays": nil, "currentPassword": alice.password}
	for range 30 {
		alice.do("POST", "/api/tokens", obj{"name": ""}).fail(422, "validation") // not counted
		alice.do("DELETE", "/api/tokens/"+alice.token("x", everyScope...).id, nil).ok(204)
	}
	alice.ip = "198.51.100.3" // per user, not per address
	alice.do("POST", "/api/tokens", body).fail(429, "rate_limited")
	body["currentPassword"] = bob.password
	bob.do("POST", "/api/tokens", body).ok(201)
	body["currentPassword"] = alice.password
	h.clock.Advance(time.Hour)
	alice.do("POST", "/api/tokens", body).ok(201)
}

func TestSessionLimit(t *testing.T) {
	h := newHarness(t)
	oldest := h.admin()
	var all []*client
	for range 20 {
		h.clock.Advance(time.Second)
		c := h.client()
		c.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
		all = append(all, c)
	}
	oldest.do("GET", "/api/seals", nil).fail(401, "unauthorized")
	for _, c := range all {
		c.do("GET", "/api/seals", nil).ok(200)
	}
	bob, _ := h.user(all[0], "bob", "user")
	bob.do("GET", "/api/seals", nil).ok(200)
}

func TestLoginLimitPerSite(t *testing.T) {
	h := newHarness(t)
	h.admin()
	from := func(ip string) *client { c := h.client(); c.ip = ip; return c }
	for i := range 500 {
		from(fmt.Sprintf("2001:db8:0:%x::1", i/50)).do("POST", "/api/login", creds(fmt.Sprintf("user%d", i), "wrong-password")).fail(401, "invalid_credentials")
	}
	from("2001:db8:0:ffff::1").do("POST", "/api/login", creds("admin", adminPassword)).fail(429, "rate_limited")
	from("2001:db8:1::1").do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
}

func TestActiveSealLimit(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	bob, _ := h.user(alice, "bob", "user")
	now := h.clock.Now().UnixMilli()
	old, later := now-2*time.Hour.Milliseconds(), now+time.Hour.Milliseconds()
	h.insertSeals("admin", "live", 998, old, later, 0)
	h.insertSeals("admin", "gone", 100, old, later, old)
	h.insertSeals("admin", "over", 100, old, now, 0) // expired, before cleanup
	last := alice.create(1052, nil)

	var ups []*slowUpload // compete for the last one
	for range 2 {
		k, meta := newMeta(nil)
		k.blob = random(100 << 10)
		ups = append(ups, alice.startUpload(k, meta))
	}
	ups[0].finish().ok(201)
	ups[1].finish().fail(409, "seal_limit")
	body := &countingReader{r: bytes.NewReader(nil)}
	if alice.upload(body).fail(409, "seal_limit"); body.reads > 0 {
		t.Error("read the body")
	}
	bob.create(1052, nil)
	alice.do("POST", "/api/seals/"+last.id+"/burn", nil).ok(200)
	alice.create(1052, nil)
}

func TestBurnedRecordLimit(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	bob, _ := h.user(alice, "bob", "user")
	now, hour := h.clock.Now().UnixMilli(), time.Hour.Milliseconds()
	h.insertSeals("admin", "older", 10, now-5*hour, now+hour, now-3*hour)
	h.exec("UPDATE seals SET has_blob = 1 WHERE id = 'older3'")
	h.exec("INSERT INTO tickets VALUES (x'01', 'older3', ?, ?)", now, now+hour) // still in use
	h.insertSeals("admin", "newer", 500, now-5*hour, now+hour, now-2*hour)
	h.insertSeals("bob", "bobs", 5, now-5*hour, now+hour, now-4*hour)
	h.insertSeals("admin", "fresh", 3, now-1, now+hour, now-4*hour) // counts for the hourly limit
	live := alice.create(1052, nil)
	usage := func() string {
		u := alice.do("GET", "/api/admin/users", nil).ok(200)["users"].([]any)[0].(obj)
		return fmt.Sprint(u["activeSeals"], u["usedBytes"])
	}
	before := usage()
	h.cleanup()
	if got := usage(); got != before || got != "1 1053" {
		t.Errorf("usage %s, before %s", got, before)
	}
	ids := map[string]int{}
	for _, s := range alice.do("GET", "/api/seals", nil).ok(200)["seals"].([]any) {
		ids[s.(obj)["id"].(string)]++
	}
	if len(ids) != 505 || ids["older3"]+ids[live.id]+ids["fresh1"] != 3 {
		t.Errorf("%d seals left", len(ids))
	}
	if n := len(bob.do("GET", "/api/seals", nil).ok(200)["seals"].([]any)); n != 5 {
		t.Errorf("%d seals of bob", n)
	}
	h.exec("UPDATE seals SET has_blob = 0 WHERE id = 'older3'") // the file is gone
	h.cleanup()
	alice.do("GET", "/api/seals/older3", nil).fail(404, "not_found")
}

func TestAdminPaging(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	now, hour := h.clock.Now().UnixMilli(), time.Hour.Milliseconds()
	h.insertSeals("admin", "live", 250, now, now+hour, 0) // all in one millisecond
	h.insertSeals("admin", "early", 40, now-1, now+hour, 0)
	h.insertSeals("admin", "gone", 99, now, now+hour, now)
	h.insertSeals("admin", "over", 1, now-hour, now, 0) // expired, before cleanup

	pages := func(path, list string, between func()) (ids []string, sizes []int) {
		t.Helper()
		before := ""
		for {
			v := admin.do("GET", path+"before="+url.QueryEscape(before), nil).ok(200)
			sizes = append(sizes, len(v[list].([]any)))
			for _, x := range v[list].([]any) {
				ids = append(ids, fmt.Sprint(x.(obj)["id"]))
			}
			if v["next"] == nil {
				return ids, sizes
			}
			before = v["next"].(string)
			between()
		}
	}
	unique := func(ids []string) int { return len(slices.Compact(slices.Sorted(slices.Values(ids)))) }
	// New and burned seals between two pages shift nothing.
	n := 0
	ids, sizes := pages("/api/admin/seals?", "seals", func() {
		n++
		h.insertSeals("admin", fmt.Sprintf("new%d-", n), 5, now+1, now+hour, 0)
		h.exec("DELETE FROM seals WHERE id = 'live250'")
	})
	if unique(ids) != 290 || len(ids) != 290 || !slices.Equal(sizes, []int{100, 100, 90}) || ids[289][:5] != "early" {
		t.Errorf("%d seals, %d different, pages %v", len(ids), unique(ids), sizes)
	}
	if ids, sizes := pages("/api/admin/seals?status=burned&", "seals", func() {}); unique(ids) != 100 || !slices.Equal(sizes, []int{100}) || ids[99] != "over1" {
		t.Error(ids, sizes)
	}
	for range 150 {
		h.exec("INSERT INTO audit (at, actor, action, target, detail) VALUES (?, 'x', 'x', '', '')", now)
	}
	if ids, sizes := pages("/api/admin/audit?", "entries", func() {}); unique(ids) != 151 || !slices.Equal(sizes, []int{100, 51}) || ids[150] != "1" {
		t.Error(ids, sizes)
	}
	for _, bad := range []string{"seals?status=all", "seals?before=x", "seals?before=1", "seals?before=x.y", "audit?before=x"} {
		admin.do("GET", "/api/admin/"+bad, nil).fail(422, "validation")
	}
}
