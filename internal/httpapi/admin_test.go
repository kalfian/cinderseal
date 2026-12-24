package httpapi

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAdminUsers(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	v := admin.do("POST", "/api/admin/users", obj{"username": "Alice", "role": "user"}).ok(201)
	u, temp := v["user"].(obj), v["temporaryPassword"].(string)
	want := obj{"username": "alice", "role": "user", "mustChangePassword": true, "disabled": false,
		"createdAt": "2026-01-02T03:04:05Z", "lastLoginAt": nil, "temporaryPasswordExpiresAt": "2026-01-05T03:04:05Z",
		"activeSeals": 0.0, "usedBytes": 0.0}
	for k, x := range want {
		if got, ok := u[k]; got != x || !ok {
			t.Errorf("%s = %v, want %v", k, got, x)
		}
	}
	if len(u) != len(want)+1 || !regexp.MustCompile(`^([A-Z2-7]{5}-){3}[A-Z2-7]{5}$`).MatchString(temp) {
		t.Errorf("%v %q", u, temp)
	}
	admin.do("POST", "/api/admin/users", obj{"username": "alice", "role": "user"}).fail(409, "username_taken")
	if e := admin.do("POST", "/api/admin/users", obj{"username": "bob", "role": "root"}).fail(422, "validation"); e["field"] != "role" {
		t.Error(e)
	}
	if l := admin.do("GET", "/api/admin/users", nil).ok(200)["users"].([]any); len(l) != 2 {
		t.Error(l)
	}
}

func TestAdminAuthorization(t *testing.T) {
	h := newHarness(t)
	user, id := h.user(h.admin(), "alice", "user")
	for _, route := range []string{"GET /api/admin/users", "POST /api/admin/users", "POST /api/admin/users/" + id + "/reroll",
		"PATCH /api/admin/users/" + id, "DELETE /api/admin/users/" + id, "GET /api/admin/settings", "PATCH /api/admin/settings", "GET /api/admin/audit"} {
		method, path, _ := strings.Cut(route, " ")
		user.do(method, path, obj{}).fail(403, "forbidden")
		h.client().do(method, path, obj{}).fail(401, "unauthorized")
	}
}

func TestReroll(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	user, id := h.user(admin, "alice", "user")
	v := admin.do("POST", "/api/admin/users/"+id+"/reroll", nil).ok(200)
	if v["user"].(obj)["mustChangePassword"] != true {
		t.Error(v)
	}
	if s := user.do("GET", "/api/status", nil).ok(200); s["user"] != nil {
		t.Error("session survived the reroll")
	}
	user.do("POST", "/api/login", creds("alice", userPassword)).fail(401, "invalid_credentials")
	user.do("POST", "/api/login", creds("alice", v["temporaryPassword"].(string))).ok(200)
	admin.do("GET", "/api/admin/users", nil).ok(200)
	admin.do("POST", "/api/admin/users/nope/reroll", nil).fail(404, "not_found")

	password, err := h.app.RerollCLI(t.Context(), "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if s := user.do("GET", "/api/status", nil).ok(200); s["user"] != nil {
		t.Error("session survived the CLI reroll")
	}
	user.do("POST", "/api/login", creds("alice", password)).ok(200)
	if _, err := h.app.RerollCLI(t.Context(), "nobody"); err == nil {
		t.Error("rerolled an unknown user")
	}
}

func TestLastAdminAndSelf(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	self := "/api/admin/users/" + admin.do("GET", "/api/status", nil).ok(200)["user"].(obj)["id"].(string)
	_, alice := h.user(admin, "alice", "user")

	admin.do("PATCH", self, obj{"role": "user"}).fail(409, "last_admin")
	admin.do("PATCH", self, obj{"disabled": true}).fail(409, "last_admin")
	admin.do("DELETE", self, nil).fail(409, "last_admin")
	admin.do("PATCH", self, obj{"role": "admin", "disabled": false}).ok(200)

	// A disabled admin does not count.
	bob, bobID := h.user(admin, "bob", "admin")
	admin.do("PATCH", "/api/admin/users/"+bobID, obj{"disabled": true}).ok(200)
	admin.do("PATCH", self, obj{"role": "user"}).fail(409, "last_admin")
	bob.do("GET", "/api/admin/users", nil).fail(401, "unauthorized")
	bob.do("POST", "/api/login", creds("bob", userPassword)).fail(401, "invalid_credentials")
	admin.do("PATCH", "/api/admin/users/"+bobID, obj{"disabled": false}).ok(200)
	bob.do("GET", "/api/admin/users", nil).fail(401, "unauthorized") // enabling does not revive sessions
	bob.do("POST", "/api/login", creds("bob", userPassword)).ok(200)

	admin.do("PATCH", self, obj{"disabled": true}).fail(409, "cannot_modify_self")
	admin.do("PATCH", self, obj{"role": "user", "disabled": true}).fail(409, "cannot_modify_self")
	admin.do("DELETE", self, nil).fail(409, "cannot_modify_self")
	admin.do("PATCH", self, obj{"role": "user"}).ok(200)
	admin.do("GET", "/api/admin/users", nil).fail(403, "forbidden")

	bob.do("PATCH", "/api/admin/users/"+alice, obj{}).fail(400, "bad_request")
	bob.do("PATCH", "/api/admin/users/"+alice, obj{"role": "owner"}).fail(422, "validation")
	bob.do("PATCH", "/api/admin/users/nope", obj{"role": "user"}).fail(404, "not_found")
	bob.do("DELETE", "/api/admin/users/nope", nil).fail(404, "not_found")
}

func TestAdminsDemoteEachOther(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	aID := a.do("GET", "/api/status", nil).ok(200)["user"].(obj)["id"].(string)
	b, bID := h.user(a, "bob", "admin")
	for range 10 {
		var wg sync.WaitGroup
		wg.Go(func() { a.do("PATCH", "/api/admin/users/"+bID, obj{"role": "user"}) })
		wg.Go(func() { b.do("PATCH", "/api/admin/users/"+aID, obj{"role": "user"}) })
		wg.Wait()
		if n, _ := h.store.CountEnabledAdmins(t.Context()); n != 1 {
			t.Fatalf("%d admins left", n)
		}
		if a.do("PATCH", "/api/admin/users/"+bID, obj{"role": "admin"}).status != 200 {
			b.do("PATCH", "/api/admin/users/"+aID, obj{"role": "admin"}).ok(200)
		}
	}
}

func TestSealUsageAndUserDeletion(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	user, id := h.user(admin, "alice", "user")
	now := h.clock.Now().UnixMilli()
	hour := time.Hour.Milliseconds()
	const active = `INSERT INTO seals (id, owner_id, label, access, crypto_version, salt, link_proof_hash, open_token_hash,
		size_bytes, created_at, expires_at) VALUES (?, ?, 'x', 'public', 1, x'00', x'00', x'00', ?, ?, ?)`
	const burned = `INSERT INTO seals (id, owner_id, label, access, crypto_version, size_bytes, has_blob, created_at,
		expires_at, burned_at, burn_reason) VALUES (?, ?, 'x', 'public', 1, ?, ?, ?, ?, ?, 'views')`
	name := func(s string) string { return s + strings.Repeat("_", 22-len(s)) }
	for _, s := range []string{"active", "expired", "draining"} {
		if err := os.WriteFile(filepath.Join(h.blobDir, name(s)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.exec(active, name("active"), id, 100, now, now+hour)
	h.exec(active, name("expired"), id, 10, now-hour, now)
	h.exec(burned, name("draining"), id, 1, 1, now, now+hour, now)
	h.exec(burned, name("gone"), id, 1000, 0, now, now+hour, now)
	h.exec("INSERT INTO seal_events (seal_id, at, type) VALUES (?, ?, 'created')", name("active"), now)
	h.exec("INSERT INTO tickets VALUES (x'01', ?, ?, ?)", name("draining"), now, now+hour)

	u := admin.do("GET", "/api/admin/users", nil).ok(200)["users"].([]any)[1].(obj)
	if u["activeSeals"] != 1.0 || u["usedBytes"] != 111.0 {
		t.Fatal(u)
	}
	if v := admin.do("DELETE", "/api/admin/users/"+id, nil).ok(200); v["burnedSeals"] != 1.0 {
		t.Fatal(v)
	}
	if files := h.files(); len(files) != 0 {
		t.Errorf("files left: %v", files)
	}
	var left int
	if err := h.db.QueryRow(`SELECT (SELECT count(*) FROM seals) + (SELECT count(*) FROM seal_events) +
		(SELECT count(*) FROM tickets)`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d rows left, %v", left, err)
	}
	user.do("POST", "/api/login", creds("alice", userPassword)).fail(401, "invalid_credentials")
}

func TestSettings(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	const mib = 1 << 20
	v := admin.do("GET", "/api/admin/settings", nil).ok(200)
	if v["registrationOpen"] != false || v["maxSealBytes"] != 20.0*mib || v["userQuotaBytes"] != 500.0*mib || v["serverQuotaBytes"] != 10240.0*mib || len(v) != 4 {
		t.Fatal(v)
	}
	for _, c := range []struct {
		field string
		value any
		ok    bool
	}{
		{"maxSealBytes", mib, true}, {"maxSealBytes", 100 * mib, true}, {"maxSealBytes", mib - 1, false}, {"maxSealBytes", 100*mib + 1, false},
		{"userQuotaBytes", 0, false}, {"userQuotaBytes", mib, true}, {"serverQuotaBytes", -1, false}, {"serverQuotaBytes", 1 << 50, true}, {"serverQuotaBytes", 1<<50 + 1, false},
	} {
		r := admin.do("PATCH", "/api/admin/settings", obj{c.field: c.value})
		if !c.ok {
			if e := r.fail(422, "validation"); e["field"] != c.field {
				t.Error(e)
			}
		} else if v := r.ok(200); v[c.field] != float64(c.value.(int)) || len(v) != 4 {
			t.Error(v)
		}
	}
	for _, body := range []string{`{"maxSealBytes":1.5}`, `{"registrationOpen":"yes"}`, `{"nope":1}`} {
		admin.do("PATCH", "/api/admin/settings", body).fail(400, "bad_request")
	}
	// One bad field changes nothing.
	admin.do("PATCH", "/api/admin/settings", obj{"registrationOpen": true, "maxSealBytes": 1}).fail(422, "validation")
	if v := admin.do("GET", "/api/admin/settings", nil).ok(200); v["registrationOpen"] != false || v["maxSealBytes"] != 100.0*mib {
		t.Error(v)
	}
}

func TestAudit(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	id, temp := h.createUser(admin, "alice", "user")
	path := "/api/admin/users/" + id
	temp2 := admin.do("POST", path+"/reroll", nil).ok(200)["temporaryPassword"].(string)
	admin.do("PATCH", path, obj{"role": "admin", "disabled": true}).ok(200)
	admin.do("PATCH", path, obj{"disabled": true}).ok(200) // no change, no entry
	admin.do("PATCH", path, obj{"disabled": false}).ok(200)
	admin.do("DELETE", path, nil).ok(200)
	admin.do("PATCH", "/api/admin/settings", obj{"registrationOpen": true}).ok(200)
	r := admin.do("GET", "/api/admin/audit", nil)
	var got []string
	for _, x := range r.ok(200)["entries"].([]any) {
		e := x.(obj)
		if e["actor"] != "admin" || e["at"] != "2026-01-02T03:04:05Z" || e["id"].(float64) < 1 {
			t.Error(e)
		}
		got = append(got, strings.TrimSpace(e["action"].(string)+" "+e["target"].(string)+" "+e["detail"].(string)))
	}
	want := []string{"settings_changed  registrationOpen=true", "user_deleted alice burned seals: 0", "user_enabled alice",
		"user_disabled alice", "role_changed alice admin", "password_rerolled alice", "user_created alice user", "setup_completed admin"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	for _, secret := range []string{temp, temp2, adminPassword, admin.cookie.Value, h.setupToken} {
		if strings.Contains(string(r.body), secret) || strings.Contains(h.log.String(), secret) {
			t.Error("a secret reached the audit log or the server log")
		}
	}

	for range 100 {
		admin.do("PATCH", "/api/admin/settings", obj{"registrationOpen": false}).ok(200)
		admin.do("PATCH", "/api/admin/settings", obj{"registrationOpen": true}).ok(200)
	}
	if n := len(admin.do("GET", "/api/admin/audit", nil).ok(200)["entries"].([]any)); n != 100 {
		t.Errorf("%d entries", n)
	}
	h.clock.Advance(90*24*time.Hour + time.Second)
	if err := h.app.Cleanup(t.Context()); err != nil {
		t.Fatal(err)
	}
	if e, _ := h.store.AuditPage(t.Context(), 1<<62, 1); len(e) != 0 {
		t.Error("old audit entries survived cleanup")
	}
}
