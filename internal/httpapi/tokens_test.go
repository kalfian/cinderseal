package httpapi

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

var everyScope = []string{app.ScopeSealsRead, app.ScopeSealsWrite, app.ScopeSealsOpen}

type apiToken struct{ id, secret string }

func (c *client) token(name string, scopes ...string) apiToken {
	c.h.t.Helper()
	v := c.do("POST", "/api/tokens", obj{"name": name, "scopes": scopes, "expiresInDays": nil, "currentPassword": c.password}).ok(201)
	return apiToken{v["token"].(obj)["id"].(string), v["secret"].(string)}
}

// bearer is an integration, which has a token and no cookie.
func (h *harness) bearer(secret string) *client {
	c := h.client()
	c.header.Set("Authorization", "Bearer "+secret)
	return c
}

func (c *client) wantToken(valid bool) {
	c.h.t.Helper()
	if r := c.do("GET", "/api/status", nil); valid {
		if r.ok(200)["user"] == nil {
			c.h.t.Fatal("no user")
		}
	} else {
		r.fail(401, "invalid_token")
	}
}

func (c *client) tokens() []any {
	c.h.t.Helper()
	return c.do("GET", "/api/tokens", nil).ok(200)["tokens"].([]any)
}

func TestTokenLifecycle(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	if got := alice.do("GET", "/api/tokens", nil); string(got.body) != `{"tokens":[]}` {
		t.Errorf("%s", got.body)
	}
	v := alice.do("POST", "/api/tokens", obj{"name": " ci ", "scopes": []string{"seals:write", "seals:read", "seals:read"}, "expiresInDays": 2, "currentPassword": alice.password}).ok(201)
	secret, tok := v["secret"].(string), v["token"].(obj)
	if !regexp.MustCompile(`^cs_[A-Za-z0-9_-]{43}$`).MatchString(secret) {
		t.Error("secret format")
	}
	if len(tok) != 6 || tok["name"] != "ci" || fmt.Sprint(tok["scopes"]) != "[seals:read seals:write]" ||
		tok["createdAt"] != "2026-01-02T03:04:05Z" || tok["expiresAt"] != "2026-01-04T03:04:05Z" || tok["lastUsedAt"] != nil {
		t.Error(tok)
	}
	second := alice.token("second", app.ScopeSealsRead)
	list := alice.tokens()
	if len(list) != 2 || list[0].(obj)["id"] != second.id || fmt.Sprint(list[1]) != fmt.Sprint(tok) {
		t.Error(list)
	}
	bot := h.bearer(secret)
	if u := bot.do("GET", "/api/status", nil).ok(200)["user"].(obj); u["username"] != "admin" {
		t.Error(u)
	}
	alice.do("DELETE", "/api/tokens/"+second.id, nil).ok(204)
	alice.do("DELETE", "/api/tokens/"+second.id, nil).fail(404, "not_found")
	h.bearer(second.secret).wantToken(false)
	bot.do("GET", "/api/seals", nil).ok(200)

	audit := alice.do("GET", "/api/admin/audit", nil)
	var got []string
	for _, e := range audit.ok(200)["entries"].([]any) {
		e := e.(obj)
		got = append(got, fmt.Sprint(e["actor"], " ", e["action"], " ", e["target"], " ", e["detail"]))
	}
	if want := []string{"admin token_revoked admin second", "admin token_created admin second", "admin token_created admin ci",
		"admin setup_completed admin "}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}

	// The secret is shown once and stored only as a hash.
	h.exec("DROP TABLE seal_events") // makes a request fail and log
	bot.do("GET", "/api/seals/x", nil).fail(404, "not_found")
	k, meta := newMeta(nil)
	k.blob = random(1052)
	bot.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", k.blob}))).fail(500, "internal")
	if h.log.String() == "" {
		t.Error("nothing was logged")
	}
	for name, text := range map[string]string{"audit": string(audit.body), "log": h.log.String(),
		"list": string(alice.do("GET", "/api/tokens", nil).body)} {
		if strings.Contains(text, secret[3:]) || strings.Contains(text, second.secret[3:]) {
			t.Error("the secret is in the", name)
		}
	}
	var hash []byte
	if err := h.db.QueryRow("SELECT token_hash FROM api_tokens").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if want := sha256.Sum256([]byte(secret)); !bytes.Equal(hash, want[:]) {
		t.Error("stored hash")
	}

	h.clock.Advance(48*time.Hour - time.Millisecond)
	bot.wantToken(true)
	h.clock.Advance(time.Millisecond)
	bot.wantToken(false)
	bot.do("GET", "/api/seals", nil).fail(401, "invalid_token")
	if n := len(alice.tokens()); n != 0 {
		t.Error(n)
	}
	h.cleanup()
	var rows int
	if err := h.db.QueryRow("SELECT count(*) FROM api_tokens").Scan(&rows); err != nil || rows != 0 {
		t.Error(rows, err)
	}
}

func TestTokenValidation(t *testing.T) {
	h := newHarness(t)
	c := h.admin()
	ok := obj{"name": strings.Repeat("ä", 60), "scopes": everyScope, "expiresInDays": 365, "currentPassword": c.password}
	c.do("POST", "/api/tokens", ok).ok(201)
	for _, tc := range []struct {
		field string
		value any
	}{
		{"name", ""}, {"name", "  "}, {"name", strings.Repeat("a", 61)},
		{"scopes", []string{}}, {"scopes", nil}, {"scopes", []string{"seals:read", "admin"}}, {"scopes", []string{"seals:read seals:write"}},
		{"expiresInDays", 0}, {"expiresInDays", 366}, {"expiresInDays", -1}, {"currentPassword", ""},
	} {
		body := obj{"name": "x", "scopes": everyScope, "expiresInDays": nil, "currentPassword": c.password}
		body[tc.field] = tc.value
		if e := c.do("POST", "/api/tokens", body).fail(422, "validation"); e["field"] != tc.field {
			t.Error(tc, e)
		}
	}
	e := c.do("POST", "/api/tokens", obj{"name": "x", "scopes": everyScope, "currentPassword": c.password}).fail(422, "validation")
	if e["field"] != "expiresInDays" {
		t.Error(e)
	}
	h.client().do("GET", "/api/tokens", nil).fail(401, "unauthorized")
}

// tokenRoutes are the only routes that accept a token, with the scope.
var tokenRoutes = map[string]string{
	"GET /api/status":            "",
	"GET /api/seals":             app.ScopeSealsRead,
	"GET /api/seals/{id}":        app.ScopeSealsRead,
	"POST /api/seals":            app.ScopeSealsWrite,
	"PATCH /api/seals/{id}":      app.ScopeSealsWrite,
	"POST /api/seals/{id}/burn":  app.ScopeSealsWrite,
	"POST /api/open/{id}/info":   "",
	"POST /api/open/{id}/unlock": app.ScopeSealsOpen,
	"GET /api/open/{id}/blob":    app.ScopeSealsOpen,
}

// allRoutes reads the patterns from the source, so a new route is covered.
func allRoutes(t *testing.T) []string {
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range regexp.MustCompile(`"((?:GET|POST|PATCH|PUT|DELETE) /[^"]*)"`).FindAllStringSubmatch(string(src), -1) {
		out = append(out, m[1])
	}
	if len(out) < 28 {
		t.Fatal("found only", out)
	}
	return out
}

func TestTokensAreRefusedByDefault(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	tok := admin.token("all", everyScope...)
	refused := 0
	for _, route := range allRoutes(t) {
		if _, ok := tokenRoutes[route]; ok {
			continue
		}
		refused++
		if route == "GET /llms.txt" { // public text that never looks at credentials
			continue
		}
		method, path, _ := strings.Cut(strings.ReplaceAll(route, "{id}", tok.id), " ")
		// Neither the admin role nor a valid cookie changes anything.
		for _, authorization := range []string{"Bearer " + tok.secret, "bearer " + tok.secret, "Bearer wrong", "Basic YTpi", ""} {
			for _, cookie := range []*http.Cookie{nil, admin.cookie} {
				c := h.client()
				c.cookie = cookie
				c.header.Set("Authorization", authorization)
				c.do(method, path, obj{}).fail(403, "token_not_allowed")
			}
		}
	}
	if refused+len(tokenRoutes) != len(allRoutes(t)) {
		t.Error("tokenRoutes has unknown routes")
	}
	h.bearer(tok.secret).wantToken(true) // DELETE did nothing
	admin.wantToken(true)                // neither did logout
}

func TestScopes(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	owner, _ := h.user(admin, "alice", "user")
	for _, scopes := range [][]string{{app.ScopeSealsRead}, {app.ScopeSealsWrite}, {app.ScopeSealsOpen}, everyScope} {
		bot := h.bearer(owner.token("bot", scopes...).secret)
		for route, scope := range tokenRoutes {
			k := owner.create(1052, obj{"access": "login"})
			ticket := owner.unlock(k)
			method, path, _ := strings.Cut(strings.ReplaceAll(route, "{id}", k.id), " ")
			var r *response
			want := 200
			switch route {
			case "POST /api/seals":
				_, meta := newMeta(nil)
				r, want = bot.upload(bytes.NewReader(form(part{"meta", meta}, part{"blob", random(1052)}))), 201
			case "PATCH /api/seals/{id}":
				r = bot.do(method, path, obj{"label": "new"})
			case "POST /api/open/{id}/info":
				r = bot.do(method, path, obj{"linkProof": k.proof})
				if r.ok(200)["loginRequired"] != !slices.Contains(scopes, app.ScopeSealsOpen) {
					t.Errorf("%v: %s", scopes, r.body)
				}
			case "POST /api/open/{id}/unlock":
				r = bot.do(method, path, k.unlockBody())
			case "GET /api/open/{id}/blob":
				r = bot.download(k, ticket)
			default:
				r = bot.do(method, path, nil)
			}
			if scope != "" && !slices.Contains(scopes, scope) {
				r.fail(403, "insufficient_scope")
				owner.wantSeal(k, "active", nil, 1)
			} else if r.status != want {
				t.Errorf("%v %s: %d %s", scopes, route, r.status, r.body)
			}
		}
	}
}

func TestInvalidTokenNeverFallsBack(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	good := admin.token("good", everyScope...).secret
	public := admin.create(1052, nil)
	login := admin.create(1052, obj{"access": "login"})
	ticket := admin.unlock(public)
	for i, values := range [][]string{{""}, {"Bearer"}, {"Bearer "}, {"Basic YTpi"}, {good}, {"Bearer " + good[3:]}, {"Bearer " + good + "A"},
		{"Bearer cs_" + b64(random(32))}, {"Bearer " + good, "Bearer " + good}} {
		c := h.client()
		c.cookie, c.ip = admin.cookie, fmt.Sprintf("192.0.2.%d", i+10)
		c.header["Authorization"] = values
		c.do("GET", "/api/status", nil).fail(401, "invalid_token")
		c.do("GET", "/api/seals", nil).fail(401, "invalid_token")
		c.do("POST", "/api/seals/"+public.id+"/burn", nil).fail(401, "invalid_token")
		for _, k := range []sealKeys{public, login, {id: "unknown", proof: public.proof, token: public.token}} {
			c.do("POST", k.path("info"), obj{"linkProof": k.proof}).fail(401, "invalid_token")
			c.do("POST", k.path("unlock"), k.unlockBody()).fail(401, "invalid_token")
			c.do("POST", k.path("unlock"), k.wrongBody()).fail(401, "invalid_token")
			c.download(k, ticket).fail(401, "invalid_token")
		}
		// A token without the scope does not borrow the cookie's rights either.
		c.header.Set("Authorization", "Bearer "+admin.token("weak", app.ScopeSealsRead).secret)
		c.do("POST", login.path("unlock"), login.unlockBody()).fail(403, "insufficient_scope")
	}
	admin.wantSeal(public, "active", nil, 1)
	admin.wantSeal(login, "active", nil, 0)

	// Public seals open with any valid token.
	bot := h.bearer(admin.token("read", app.ScopeSealsRead).secret)
	bot.download(public, bot.unlock(public)).isBlob(public)
}

func TestTokensFollowTheAccount(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	alice, id := h.user(admin, "alice", "user")
	path := "/api/admin/users/" + id
	login := admin.create(1052, obj{"access": "login"})

	bot := h.bearer(alice.token("a", everyScope...).secret)
	alice.do("POST", "/api/account/password", obj{"currentPassword": userPassword, "newPassword": "another-password"}).ok(200)
	bot.wantToken(false)
	alice.password = "another-password"
	bot = h.bearer(alice.token("b", everyScope...).secret)

	admin.do("PATCH", path, obj{"disabled": true}).ok(200)
	bot.wantToken(false)
	bot.do("POST", login.path("unlock"), login.unlockBody()).fail(401, "invalid_token")
	admin.do("PATCH", path, obj{"disabled": false}).ok(200)
	ticket := bot.unlock(login)

	h.exec("UPDATE users SET must_change_password = 1 WHERE id = ?", id)
	bot.wantToken(false)
	bot.do("GET", "/api/seals", nil).fail(401, "invalid_token")
	bot.download(login, ticket).fail(401, "invalid_token")
	alice.cookie = nil
	alice.do("POST", "/api/login", creds("alice", "another-password")).ok(200)
	alice.do("GET", "/api/tokens", nil).fail(403, "password_change_required")
	alice.do("POST", "/api/tokens", obj{}).fail(403, "password_change_required")
	h.exec("UPDATE users SET must_change_password = 0 WHERE id = ?", id)
	bot.wantToken(true)

	// Reroll revokes for good, not only while the change is pending.
	signIn := func(temp string) {
		alice.password = userPassword
		alice.do("POST", "/api/login", creds("alice", temp)).ok(200)
		alice.do("POST", "/api/account/password", obj{"currentPassword": temp, "newPassword": userPassword}).ok(200)
		bot.wantToken(false)
		if n := len(alice.tokens()); n != 0 {
			t.Error(n, "tokens after a reroll")
		}
	}
	signIn(admin.do("POST", path+"/reroll", nil).ok(200)["temporaryPassword"].(string))
	bot = h.bearer(alice.token("b", everyScope...).secret)
	bot.wantToken(true)
	temp, err := h.app.RerollCLI(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	signIn(temp)

	bot = h.bearer(alice.token("c", everyScope...).secret)
	bot.wantToken(true)
	admin.do("DELETE", path, nil).ok(200)
	bot.wantToken(false)
	var rows int
	if err := h.db.QueryRow("SELECT count(*) FROM api_tokens").Scan(&rows); err != nil || rows != 0 {
		t.Error(rows, err)
	}
}

func TestTokenIsolation(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	alice, _ := h.user(admin, "alice", "user")
	tok := alice.token("alice", everyScope...)
	theirs := alice.create(1052, nil)
	if n := len(admin.tokens()); n != 0 {
		t.Error("another user's tokens are listed")
	}
	admin.do("DELETE", "/api/tokens/"+tok.id, nil).fail(404, "not_found")
	h.bearer(tok.secret).wantToken(true)

	bot := h.bearer(admin.token("admin", everyScope...).secret)
	if v := bot.do("GET", "/api/seals", nil).ok(200); len(v["seals"].([]any)) != 0 {
		t.Error(v)
	}
	bot.do("GET", "/api/seals/"+theirs.id, nil).fail(404, "not_found")
	bot.do("PATCH", "/api/seals/"+theirs.id, obj{"label": "x"}).fail(404, "not_found")
	bot.do("POST", "/api/seals/"+theirs.id+"/burn", nil).fail(404, "not_found")
}

// The token or account can go away while the request body is on its way.
func TestTokenEndsDuringRequest(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	alice, id := h.user(admin, "alice", "user")
	path := "/api/admin/users/" + id
	keep := alice.create(1052, nil)

	upload := func(end func(apiToken)) {
		t.Helper()
		tok := alice.token("bot", app.ScopeSealsWrite)
		k, meta := newMeta(nil)
		k.blob = random(100 << 10)
		up := h.bearer(tok.secret).startUpload(k, meta)
		end(tok)
		up.finish().fail(401, "invalid_token")
		h.wantFiles(keep.id)
	}
	upload(func(tok apiToken) { alice.do("DELETE", "/api/tokens/"+tok.id, nil).ok(204) })
	upload(func(apiToken) { admin.do("PATCH", path, obj{"disabled": true}).ok(200) })
	admin.do("PATCH", path, obj{"disabled": false}).ok(200)
	alice.do("POST", "/api/login", creds("alice", userPassword)).ok(200)
	upload(func(tok apiToken) {
		h.exec("UPDATE api_tokens SET expires_at = ? WHERE id = ?", h.clock.Now().UnixMilli(), tok.id)
	})

	// slow sends the body only after end ran.
	slow := func(c *client, method, path string, body obj, end func()) *response {
		pr, pw := io.Pipe()
		res := make(chan *response, 1)
		cp := *c
		go func() { res <- cp.do(method, path, pr) }()
		raw := mustJSON(body)
		pw.Write(raw[:1]) // returns when the handler reads, so after authentication
		end()
		pw.Write(raw[1:])
		pw.Close()
		return <-res
	}
	tok := alice.token("bot", app.ScopeSealsWrite)
	slow(h.bearer(tok.secret), "PATCH", "/api/seals/"+keep.id, obj{"access": "login"}, func() {
		alice.do("DELETE", "/api/tokens/"+tok.id, nil).ok(204)
	}).fail(401, "invalid_token")
	if s := alice.wantSeal(keep, "active", nil, 0); s["access"] != "public" {
		t.Error("changed with a revoked token")
	}

	// A session that was ended must not leave a token behind.
	stolen := *alice
	slow(&stolen, "POST", "/api/tokens", obj{"name": "x", "scopes": everyScope, "expiresInDays": nil, "currentPassword": alice.password}, func() {
		alice.do("POST", "/api/account/password", obj{"currentPassword": userPassword, "newPassword": "another-password"}).ok(200)
	}).fail(401, "unauthorized")
}

func TestTokenLimit(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	bob, _ := h.user(alice, "bob", "user")
	for range 3 {
		alice.do("POST", "/api/tokens", obj{"name": "short", "scopes": everyScope, "expiresInDays": 1, "currentPassword": alice.password}).ok(201)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	got := map[int]int{}
	for range 30 {
		wg.Go(func() {
			c := *alice
			r := c.do("POST", "/api/tokens", obj{"name": "x", "scopes": everyScope, "expiresInDays": nil, "currentPassword": c.password})
			mu.Lock()
			defer mu.Unlock()
			got[r.status]++
		})
	}
	wg.Wait()
	if got[201] > 17 || got[201]+got[409]+got[429] != 30 {
		t.Error(got)
	}
	h.clock.Advance(15 * time.Minute) // password checks are limited too
	for range 17 - got[201] {
		alice.token("x", everyScope...)
	}
	alice.do("POST", "/api/tokens", obj{"name": "x", "scopes": everyScope, "expiresInDays": nil, "currentPassword": alice.password}).fail(409, "token_limit")
	bob.token("bob", everyScope...)
	h.clock.Advance(24 * time.Hour) // expired ones do not count, even before the cleanup
	for range 3 {
		alice.token("x", everyScope...)
	}
	alice.do("POST", "/api/tokens", obj{"name": "x", "scopes": everyScope, "expiresInDays": nil, "currentPassword": alice.password}).fail(409, "token_limit")
}

func TestTokenLastUsed(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	bot := h.bearer(alice.token("bot", app.ScopeSealsRead, app.ScopeSealsOpen).secret)
	want := func(v any) {
		t.Helper()
		if got := alice.tokens()[0].(obj)["lastUsedAt"]; got != v {
			t.Errorf("lastUsedAt %v, want %v", got, v)
		}
	}
	want(nil)
	bot.do("GET", "/api/seals", nil).ok(200)
	want("2026-01-02T03:04:05Z")
	h.clock.Advance(59 * time.Second)
	bot.do("GET", "/api/seals", nil).ok(200)
	want("2026-01-02T03:04:05Z")
	h.clock.Advance(time.Second)
	k := alice.create(1052, obj{"access": "login"})
	ticket := bot.unlock(k)
	want("2026-01-02T03:05:05Z")
	h.clock.Advance(time.Minute)
	bot.do("POST", k.path("info"), obj{"linkProof": k.proof}).ok(200)
	want("2026-01-02T03:06:05Z")
	h.clock.Advance(time.Minute)
	bot.download(k, ticket).isBlob(k)
	want("2026-01-02T03:07:05Z")

	h.clock.Advance(time.Minute)
	h.exec("CREATE TRIGGER broken BEFORE UPDATE ON api_tokens BEGIN SELECT RAISE(ABORT, 'broken'); END")
	bot.do("GET", "/api/seals", nil).ok(200)
	bot.unlock(k)
	want("2026-01-02T03:07:05Z")
	if !strings.Contains(h.log.String(), "broken") {
		t.Error("the failure was not logged")
	}
}

func TestInvalidTokenLimit(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	good := h.bearer(alice.token("good", everyScope...).secret)
	bad := h.bearer("cs_" + b64(random(32)))
	k := alice.create(1052, nil)
	for range 30 {
		bad.do("GET", "/api/seals", nil).fail(401, "invalid_token")
		bad.do("POST", k.path("info"), obj{"linkProof": k.proof}).fail(401, "invalid_token")
	}
	if r := bad.do("GET", "/api/status", nil); r.header.Get("Retry-After") != "900" {
		t.Error(r.header)
	} else {
		r.fail(429, "rate_limited")
	}
	bad.do("POST", k.path("info"), obj{"linkProof": k.proof}).fail(429, "rate_limited")
	good.do("GET", "/api/seals", nil).ok(200)
	good.unlock(k)
	h.client().unlock(k)
	alice.do("GET", "/api/seals", nil).ok(200)
	h.clock.Advance(15 * time.Minute)
	bad.do("GET", "/api/seals", nil).fail(401, "invalid_token")
}

func TestSealCreationLimit(t *testing.T) {
	h := newHarness(t)
	alice := h.admin()
	bob, _ := h.user(alice, "bob", "user")
	at := h.clock.Now()
	// Burned records without a file, as after creating and burning.
	h.exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 298)
		INSERT INTO seals (id, owner_id, label, access, crypto_version, size_bytes, has_blob, created_at, expires_at, burned_at, burn_reason)
		SELECT 'old' || i, (SELECT id FROM users WHERE username = 'admin'), '', 'public', 1, 1052, 0, ?1, ?1 + 3600000, ?1, 'owner' FROM n`,
		at.UnixMilli())
	h.clock.Advance(10 * time.Minute)
	alice.create(1052, nil)

	// Two uploads compete for the last one.
	var ups []*slowUpload
	for range 2 {
		k, meta := newMeta(nil)
		k.blob = random(100 << 10)
		ups = append(ups, alice.startUpload(k, meta))
	}
	ups[0].finish().ok(201)
	ups[1].finish().fail(429, "rate_limited")
	if n := len(h.files()); n != 2 {
		t.Errorf("%d files", n)
	}
	// Known before the upload, and the same for tokens.
	bot := h.bearer(alice.token("bot", app.ScopeSealsWrite).secret)
	for _, c := range []*client{alice, bot} {
		body := &countingReader{r: strings.NewReader("")}
		r := c.upload(body)
		if r.fail(429, "rate_limited"); r.header.Get("Retry-After") != "3000" || body.reads > 0 {
			t.Error(r.header, body.reads)
		}
	}
	bob.create(1052, nil)
	h.clock.Advance(50 * time.Minute)
	alice.create(1052, nil)
}

func TestTokensAndThePassword(t *testing.T) {
	h := newHarness(t)
	alice, _ := h.user(h.admin(), "alice", "user")
	tok := alice.token("x", everyScope...)
	// A stolen session cannot make a token, and cannot guess without limit.
	guess := obj{"name": "x", "scopes": everyScope, "expiresInDays": nil, "currentPassword": "a wrong password"}
	for range 9 { // the forced change has counted once
		alice.do("POST", "/api/tokens", guess).fail(403, "wrong_password")
	}
	alice.ip = "198.51.100.9"
	alice.do("POST", "/api/tokens", guess).fail(429, "rate_limited")
	h.clock.Advance(15 * time.Minute)
	h.bearer(tok.secret).wantToken(true)
	alice.do("POST", "/api/account/password", obj{"currentPassword": userPassword, "newPassword": "another-password"}).ok(200)
	h.bearer(tok.secret).wantToken(false)
}

func TestSealsOfDisabledUsersStayClosed(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	alice, id := h.user(admin, "alice", "user")
	k, late := alice.create(1052, nil), alice.create(1052, nil)
	ticket := h.client().unlock(k)
	admin.do("PATCH", "/api/admin/users/"+id, obj{"disabled": true}).ok(200)
	h.client().do("POST", late.path("info"), obj{"linkProof": late.proof}).fail(404, "seal_unavailable")
	h.client().download(k, ticket).fail(404, "seal_unavailable")
	admin.do("PATCH", "/api/admin/users/"+id, obj{"disabled": false}).ok(200)
	h.client().do("POST", late.path("info"), obj{"linkProof": late.proof}).ok(200)
}
