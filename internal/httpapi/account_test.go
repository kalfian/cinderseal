package httpapi

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kalfian/cinderseal/internal/config"
)

func TestSetup(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	v := c.do("GET", "/api/status", nil).ok(200)
	if v["setupRequired"] != true || v["registrationOpen"] != false || v["user"] != nil || v["version"] != "test" || v["baseUrl"] != "https://seal.test" {
		t.Fatal(v)
	}
	want := obj{"maxSealBytes": 20.0 * (1 << 20), "userQuotaBytes": 500.0 * (1 << 20), "maxFiles": 10.0,
		"maxExpirySeconds": 2592000.0, "defaultExpirySeconds": 86400.0, "maxViews": 100.0}
	for k, x := range want {
		if got := v["limits"].(obj)[k]; got != x {
			t.Errorf("limits.%s = %v, want %v", k, got, x)
		}
	}

	body := obj{"token": "wrong", "username": "Boss", "password": adminPassword}
	c.do("POST", "/api/setup", body).fail(403, "invalid_setup_token")
	body["token"] = ""
	c.do("POST", "/api/setup", body).fail(403, "invalid_setup_token")
	body["token"] = h.setupToken
	body["password"] = "short"
	if e := c.do("POST", "/api/setup", body).fail(422, "validation"); e["field"] != "password" {
		t.Fatal(e)
	}
	body["password"] = adminPassword
	u := c.do("POST", "/api/setup", body).ok(201)["user"].(obj)
	if u["username"] != "boss" || u["role"] != "admin" || u["mustChangePassword"] != false || len(u) != 4 {
		t.Fatal(u)
	}
	v = c.do("GET", "/api/status", nil).ok(200)
	if v["setupRequired"] != false || v["user"].(obj)["username"] != "boss" {
		t.Fatal(v)
	}
	h.client().do("POST", "/api/setup", body).fail(409, "setup_done")
	if token, err := h.app.NewSetupToken(t.Context()); token != "" || err != nil {
		t.Fatal("setup token issued although users exist", err)
	}
}

func TestSetupRace(t *testing.T) {
	h := newHarness(t)
	const n = 8
	codes := make([]int, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			codes[i] = h.client().do("POST", "/api/setup",
				obj{"token": h.setupToken, "username": "admin" + string(rune('a'+i)), "password": adminPassword}).status
		})
	}
	close(start)
	wg.Wait()
	won := 0
	for _, code := range codes {
		if code == 201 {
			won++
		} else if code != 409 {
			t.Errorf("unexpected status %d", code)
		}
	}
	if users, _ := h.store.CountUsers(t.Context()); won != 1 || users != 1 {
		t.Fatalf("%d winners, %d users", won, users)
	}
}

func TestSetupLimit(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	body := obj{"token": "wrong", "username": "admin", "password": adminPassword}
	for range 10 {
		c.do("POST", "/api/setup", body).fail(403, "invalid_setup_token")
	}
	c.do("POST", "/api/setup", body).fail(429, "rate_limited")
	c.ip = "198.51.100.7"
	body["token"] = h.setupToken
	c.do("POST", "/api/setup", body).ok(201)
}

func TestLoginAndSession(t *testing.T) {
	h := newHarness(t)
	h.admin()
	c := h.client()
	for _, bad := range []obj{creds("admin", "wrong-password"), creds("nobody", adminPassword), creds("nobody", ""), creds("!", "x"), {}} {
		c.do("POST", "/api/login", bad).fail(401, "invalid_credentials")
	}
	r := c.do("POST", "/api/login", creds("ADMIN", adminPassword))
	r.ok(200)
	want := "__Host-cinderseal_session=" + c.cookie.Value + "; Path=/; Max-Age=604800; HttpOnly; Secure; SameSite=Strict"
	if got := r.header.Get("Set-Cookie"); got != want || len(c.cookie.Value) != 43 {
		t.Errorf("cookie %q", got)
	}
	c.do("GET", "/api/admin/users", nil).ok(200)

	// Absolute lifetime: use does not extend it.
	h.clock.Advance(7*24*time.Hour - time.Second)
	c.do("GET", "/api/admin/users", nil).ok(200)
	h.clock.Advance(time.Second)
	c.do("GET", "/api/admin/users", nil).fail(401, "unauthorized")

	// Logout ends the session on the server, not just in the browser.
	c.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
	old := *c.cookie
	c.do("POST", "/api/logout", nil).ok(204)
	if c.cookie != nil {
		t.Error("logout kept the cookie")
	}
	c.cookie = &old
	c.do("GET", "/api/admin/users", nil).fail(401, "unauthorized")
	h.client().do("POST", "/api/logout", nil).ok(204)
}

func TestLoginReplacesSession(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	old := *c.cookie
	c.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
	c.cookie = &old
	c.do("GET", "/api/admin/users", nil).fail(401, "unauthorized")
}

func TestPlainHTTPCookie(t *testing.T) {
	h := newHarness(t, func(c *config.Config) { c.BaseURL = "http://localhost:8080" })
	c := h.admin()
	if c.cookie.Name != "cinderseal_session" || c.cookie.Secure || !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie %+v", c.cookie)
	}
	if v := c.do("GET", "/api/status", nil).header.Get("Strict-Transport-Security"); v != "" {
		t.Errorf("HSTS over HTTP: %s", v)
	}
}

func TestLoginLimits(t *testing.T) {
	h := newHarness(t)
	h.admin()
	attacker, victim := h.client(), h.client()
	attacker.ip = "198.51.100.7"

	for range 10 {
		attacker.do("POST", "/api/login", creds("admin", "wrong-password")).fail(401, "invalid_credentials")
	}
	r := attacker.do("POST", "/api/login", creds("Admin", adminPassword))
	r.fail(429, "rate_limited")
	if r.header.Get("Retry-After") != "900" {
		t.Errorf("Retry-After %q", r.header.Get("Retry-After"))
	}
	victim.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)

	// Spraying many usernames from one address hits the address limit.
	for i := range 40 {
		attacker.do("POST", "/api/login", creds("user"+string(rune('a'+i%26))+string(rune('a'+i/26)), "wrong-password")).fail(401, "invalid_credentials")
	}
	attacker.do("POST", "/api/login", creds("fresh-name", "wrong-password")).fail(429, "rate_limited")
	victim.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)

	h.clock.Advance(15 * time.Minute)
	attacker.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
	// Successful logins have a limit of their own. Wrong passwords do not count
	// towards it, and it applies to one address only.
	for i := range 29 {
		if i < 9 {
			attacker.do("POST", "/api/login", creds("admin", "wrong-password")).fail(401, "invalid_credentials")
		}
		attacker.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
	}
	attacker.do("POST", "/api/login", creds("admin", adminPassword)).fail(429, "rate_limited")
	attacker.do("POST", "/api/login", creds("nobody", "wrong-password")).fail(401, "invalid_credentials")
	victim.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
}

func TestForcedPasswordChange(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, temp := h.createUser(admin, "second", "admin")
	c := h.client()
	u := c.do("POST", "/api/login", creds("second", temp)).ok(200)["user"].(obj)
	if u["mustChangePassword"] != true {
		t.Fatal(u)
	}
	c.do("GET", "/api/status", nil).ok(200)
	c.do("GET", "/api/admin/users", nil).fail(403, "password_change_required")
	c.do("PATCH", "/api/admin/settings", obj{"registrationOpen": true}).fail(403, "password_change_required")

	change := func(cur, next string) *response {
		return c.do("POST", "/api/account/password", obj{"currentPassword": cur, "newPassword": next})
	}
	change("wrong-password", userPassword).fail(403, "wrong_password")
	if e := change(temp, temp).fail(422, "validation"); e["field"] != "newPassword" {
		t.Fatal(e)
	}
	if e := change(temp, "short").fail(422, "validation"); e["field"] != "newPassword" {
		t.Fatal(e)
	}

	other := h.client()
	other.do("POST", "/api/login", creds("second", temp)).ok(200)
	if u := change(temp, userPassword).ok(200)["user"].(obj); u["mustChangePassword"] != false {
		t.Fatal(u)
	}
	if c.cookie.MaxAge != 7*24*60*60 {
		t.Errorf("session after the change lasts %d s", c.cookie.MaxAge)
	}
	c.do("GET", "/api/admin/users", nil).ok(200)
	if v := other.do("GET", "/api/status", nil).ok(200); v["user"] != nil {
		t.Error("the other session survived the password change")
	}
	c.do("POST", "/api/login", creds("second", temp)).fail(401, "invalid_credentials")
	h.client().do("POST", "/api/account/password", obj{"currentPassword": "x", "newPassword": userPassword}).fail(401, "unauthorized")
}

func TestPasswordChangeLimit(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	for range 10 {
		c.do("POST", "/api/account/password", obj{"currentPassword": "wrong", "newPassword": userPassword}).fail(403, "wrong_password")
	}
	c.do("POST", "/api/account/password", obj{"currentPassword": adminPassword, "newPassword": userPassword}).fail(429, "rate_limited")
	c.ip = "198.51.100.9" // a stolen session gets no more guesses from elsewhere
	c.do("POST", "/api/account/password", obj{"currentPassword": adminPassword, "newPassword": userPassword}).fail(429, "rate_limited")
	// It cannot keep the owner from ending it.
	owner := h.client()
	owner.do("POST", "/api/login", creds("admin", adminPassword)).ok(200)
	owner.do("POST", "/api/account/password", obj{"currentPassword": adminPassword, "newPassword": "another password"}).ok(200)
	owner.do("POST", "/api/account/password", obj{"currentPassword": "another password", "newPassword": adminPassword}).ok(200)
	c.do("GET", "/api/admin/users", nil).fail(401, "unauthorized")
	c = owner
	for range 20 { // refused before the slow check, so not counted
		c.do("POST", "/api/account/password", obj{"currentPassword": adminPassword, "newPassword": adminPassword}).fail(422, "validation")
	}
	c.do("POST", "/api/account/password", obj{"currentPassword": adminPassword, "newPassword": userPassword}).ok(200)
}

func TestTemporaryPasswordExpiry(t *testing.T) {
	h := newHarness(t)
	_, temp := h.createUser(h.admin(), "alice", "user")
	c := h.client()
	h.clock.Advance(72*time.Hour - time.Minute)
	c.do("POST", "/api/login", creds("alice", temp)).ok(200)
	if c.cookie.MaxAge != 60 {
		t.Errorf("session outlives the temporary password: %d s", c.cookie.MaxAge)
	}
	h.clock.Advance(time.Minute)
	c.do("POST", "/api/account/password", obj{"currentPassword": temp, "newPassword": userPassword}).fail(401, "unauthorized")
	c.do("POST", "/api/login", creds("alice", temp)).fail(403, "temporary_password_expired")
	c.do("POST", "/api/login", creds("alice", "wrong-password")).fail(401, "invalid_credentials")
}

func TestRegister(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	c := h.client()
	c.do("POST", "/api/register", creds("alice", userPassword)).fail(403, "registration_closed")
	admin.do("PATCH", "/api/admin/settings", obj{"registrationOpen": true}).ok(200)
	if v := c.do("GET", "/api/status", nil).ok(200); v["registrationOpen"] != true {
		t.Fatal(v)
	}
	if u := c.do("POST", "/api/register", creds("Alice", userPassword)).ok(201)["user"].(obj); u["role"] != "user" || u["username"] != "alice" {
		t.Fatal(u)
	}
	c.do("GET", "/api/admin/users", nil).fail(403, "forbidden")

	c = h.client()
	c.do("POST", "/api/register", creds("ALICE", userPassword)).fail(409, "username_taken")
	for name, password := range map[string]string{
		"al": userPassword, "-alice": userPassword, "al ice": userPassword, "ålice": userPassword, strings.Repeat("a", 33): userPassword, "alice\n": userPassword,
		"bob1": "1234567", "bob2": strings.Repeat("é", 257),
	} {
		c.do("POST", "/api/register", creds(name, password)).fail(422, "validation")
	}
	c.do("POST", "/api/register", creds("bob", strings.Repeat("é", 256))).ok(201)
	for range 5 { // with the four before and carol, the limit of 10
		c.do("POST", "/api/register", creds("alice", userPassword)).fail(409, "username_taken")
	}
	c.do("POST", "/api/register", creds("carol", userPassword)).ok(201)
	c.do("POST", "/api/register", creds("dave", userPassword)).fail(429, "rate_limited")
	admin.do("PATCH", "/api/admin/settings", obj{"registrationOpen": false}).ok(200)
	h.clock.Advance(time.Hour)
	c.do("POST", "/api/register", creds("dave", userPassword)).fail(403, "registration_closed")
}

func TestDisabledUserSessionIsRefused(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	h.exec("UPDATE users SET disabled = 1") // leaves the session row in place
	c.do("GET", "/api/admin/users", nil).fail(401, "unauthorized")
}
