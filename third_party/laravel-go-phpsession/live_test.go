package phpsession_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	goredis "github.com/redis/go-redis/v9"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"github.com/shadowbane/laravel-go-phpsession"
)

// User maps the shared users table (ULID keys).
type User struct {
	ID            string
	Name          string
	Email         string
	Password      *string
	RememberToken *string
}

const (
	cookieName = "myapp_session"
	alice      = "01JDXZ6V8Q2W3E4R5T6Y7U8I9A"
	bob        = "01JDXZ6V8Q2W3E4R5T6Y7U8I9B"
	liveRedis  = "127.0.0.1:6399"
)

// The live test runs a PHP Laravel app (testdata/live/install.sh) and this
// package side by side against Valkey on 127.0.0.1:6399:
//
//	PHPSESSION_LIVE=1 PHPSESSION_LIVE_PHP=http://127.0.0.1:8013 \
//	PHPSESSION_LIVE_DB=/abs/users.sqlite PHPSESSION_LIVE_ENCRYPT=true go test -run Live -v .
func TestLiveSessionSharing(t *testing.T) {
	if os.Getenv("PHPSESSION_LIVE") != "1" {
		t.Skip("set PHPSESSION_LIVE=1 (see the comment above) to run")
	}
	phpURL := os.Getenv("PHPSESSION_LIVE_PHP")
	encrypt := os.Getenv("PHPSESSION_LIVE_ENCRYPT")
	for k, v := range map[string]string{
		"APP_ENV":               "local",
		"APP_KEY":               "base64:cGhwc2Vzc2lvbi1saXZlLXRlc3Qta2V5LTMyYnl0ZXM=",
		"DATABASE_URL":          "sqlite://" + os.Getenv("PHPSESSION_LIVE_DB"),
		"SESSION_DRIVER":        phpsession.Driver,
		"SESSION_COOKIE":        cookieName,
		"SESSION_ENCRYPT":       encrypt,
		"SESSION_SECURE_COOKIE": "false",
		"REDIS_URL":             "redis://" + liveRedis,
		"REDIS_DB":              "0",
		"REDIS_PREFIX":          "myapp_",
		"CACHE_PREFIX":          "",
		"CACHE_STORE":           "memory",
		"LOG_CHANNEL":           "stderr",
	} {
		t.Setenv(k, v)
	}

	app, err := laravel.New(laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{phpsession.New[User](nil)},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[User]{})
		},
		Routes: laravel.Routes{Web: goRoutes},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	goSrv := httptest.NewServer(app)
	defer goSrv.Close()

	rdb := goredis.NewClient(&goredis.Options{Addr: liveRedis})
	defer rdb.Close()
	ctx := context.Background()

	php := side{t: t, name: "php", base: phpURL}
	gol := side{t: t, name: "go", base: goSrv.URL}

	// 1. Log in on PHP, Go sees the user.
	c := php.get("/_t/login/"+alice, "").cookie
	if got := gol.get("/_t/whoami", c); got.json["id"] != alice {
		t.Fatalf("PHP login not seen by Go: %v", got.json)
	}

	// 2. A Go request that writes keeps PHP's own values (objects, Carbon).
	c = gol.get("/_t/touch", c).cookie
	who := php.get("/_t/whoami", c)
	if who.json["id"] != alice || who.json["php_carbon"] != true || !jsonEq(who.json["php_obj"], map[string]any{"a": 1.0}) {
		t.Fatalf("PHP state damaged by a Go write: %v", who.json)
	}

	// 2b. A Go login regenerates the session id; PHP's objects must survive it.
	c = gol.get("/_t/login/"+alice, c).cookie
	who = php.get("/_t/whoami", c)
	if who.json["id"] != alice || who.json["php_carbon"] != true || !jsonEq(who.json["php_obj"], map[string]any{"a": 1.0}) {
		t.Fatalf("PHP state lost after a Go login (regenerate): %v", who.json)
	}

	// 3. Flash data both ways, read exactly once.
	c = gol.get("/_t/flash", c).cookie
	if got := php.get("/_t/whoami", c); got.json["status"] != "from go" {
		t.Fatalf("Go flash not seen by PHP: %v", got.json)
	}
	if got := php.get("/_t/whoami", c); got.json["status"] != nil {
		t.Fatalf("Go flash seen twice: %v", got.json)
	}
	c = php.get("/_t/flash", c).cookie
	if got := gol.get("/_t/whoami", c); got.json["status"] != "from php" {
		t.Fatalf("PHP flash not seen by Go: %v", got.json)
	}
	if got := gol.get("/_t/whoami", c); got.json["status"] != nil {
		t.Fatalf("PHP flash seen twice: %v", got.json)
	}

	// 3b. Validation errors both ways: PHP views call $errors->first().
	c = gol.get("/_t/errors", c).cookie
	if got := php.get("/_t/whoami", c); got.json["error"] != "from go" {
		t.Fatalf("Go errors not seen by PHP: %v", got.json)
	}
	c = php.get("/_t/errors", c).cookie
	if got := gol.get("/_t/whoami", c); got.json["error"] != "from php" {
		t.Fatalf("PHP errors not seen by Go: %v", got.json)
	}

	// 4. One CSRF token: PHP's token passes Go's check and Go's passes PHP's.
	phpToken := php.get("/_t/whoami", c).json["token"].(string)
	goToken := gol.get("/_t/whoami", c).json["token"].(string)
	if phpToken != goToken {
		t.Fatalf("CSRF tokens differ: php %q go %q", phpToken, goToken)
	}
	if res := gol.post("/_t/post", c, phpToken); res.status != http.StatusOK {
		t.Fatalf("Go rejected PHP's CSRF token: %d %s", res.status, res.body)
	}
	if res := php.post("/_t/post", c, goToken); res.status != http.StatusOK {
		t.Fatalf("PHP rejected Go's CSRF token: %d", res.status)
	}

	// 4b. Inertia's session data and old input, both ways.
	c = gol.get("/_t/inertia", c).cookie
	who = php.get("/_t/whoami", c)
	if !jsonEq(who.json["inertia_flash"], map[string]any{"toast": map[string]any{"type": "go", "count": 1.0}}) ||
		who.json["clear_history"] != true || who.json["old_name"] != "from go" {
		t.Fatalf("Go's Inertia data not seen by PHP: %v", who.json)
	}
	c = php.get("/_t/inertia", c).cookie
	who = gol.get("/_t/whoami", c)
	if !jsonEq(who.json["inertia_flash"], map[string]any{"toast": `{"count":1,"type":"php"}`}) ||
		who.json["clear_history"] != true || who.json["old_name"] != "from php" {
		t.Fatalf("PHP's Inertia data not seen by Go: %v", who.json)
	}

	// 5. Log out on Go: PHP is logged out, the old session is gone.
	old := c
	c = gol.get("/_t/logout", c).cookie
	if got := php.get("/_t/whoami", c); got.json["id"] != nil {
		t.Fatalf("Go logout not seen by PHP: %v", got.json)
	}
	if got := php.get("/_t/whoami", old); got.json["id"] != nil {
		t.Fatalf("old session still logged in on PHP: %v", got.json)
	}

	// 6. Log in on Go, PHP sees the user and Go's session values.
	c = gol.get("/_t/login/"+bob, c).cookie
	if got := php.get("/_t/whoami", c); got.json["id"] != bob || got.json["go_value"] != "from go" {
		t.Fatalf("Go login not seen by PHP: %v", got.json)
	}

	// 7. Log out on PHP: Go is logged out.
	c = php.get("/_t/logout", c).cookie
	if got := gol.get("/_t/whoami", c); got.json["id"] != "" {
		t.Fatalf("PHP logout not seen by Go: %v", got.json)
	}

	// 8. A session Go can't read stays untouched, and Go treats it as a guest.
	// (The Valkey on :6399 is throwaway, so it is flushed to find the key.)
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	c = php.get("/_t/login/"+alice, "").cookie
	id := sessionID(t, rdb, ctx)
	if err := rdb.Set(ctx, "myapp_"+id, `s:9:"corrupted";`, 0).Err(); err != nil {
		t.Fatal(err)
	}
	if got := gol.get("/_t/touch", c); got.json["id"] != "" {
		t.Fatalf("Go read a corrupt session as %v", got.json)
	}
	if v, _ := rdb.Get(ctx, "myapp_"+id).Result(); v != `s:9:"corrupted";` {
		t.Fatalf("Go overwrote a session it can't read: %q", v)
	}
	// Logging in on Go regenerates the id; the unreadable session isn't deleted.
	gol.get("/_t/login/"+bob, c)
	if v, _ := rdb.Get(ctx, "myapp_"+id).Result(); v != `s:9:"corrupted";` {
		t.Fatalf("Go deleted a session it can't read: %q", v)
	}

	rememberSteps(t, php, gol)
}

// recaller is PHP's remember cookie: remember_web_ + sha1 of SessionGuard.
const recaller = "remember_web_59ba36addc2b2f9401580f014c7f58ea4e30989d"

// rememberSteps runs like a browser: one cookie jar for both apps. Both run
// on 127.0.0.1 and cookies ignore ports, so this is the same-domain setup;
// across subdomains the apps share cookies through SESSION_DOMAIN instead.
func rememberSteps(t *testing.T, php, gol side) {
	// 9. PHP login with remember: the browser holds PHP's recaller only.
	b := newBrowser(t)
	b.get(php, "/_t/login-remember/"+alice)
	rec := b.cookie(php, recaller)
	if rec == "" {
		t.Fatalf("PHP set no %s cookie: %v", recaller, b.names(php))
	}

	// 9a. Session gone (expired): Go restores the user from PHP's cookie.
	b = newBrowser(t, &http.Cookie{Name: recaller, Value: rec})
	if got := b.get(gol, "/_t/whoami"); got.json["id"] != alice {
		t.Fatalf("Go didn't restore from PHP's remember cookie: %v", got.json)
	}
	if b.cookie(gol, "remember_web") != "" {
		t.Fatal("Go's own remember_web cookie reached the browser")
	}
	// The new session carries PHP's login: PHP sees the user without the
	// recaller.
	if got := php.get("/_t/whoami", b.cookie(gol, cookieName)); got.json["id"] != alice {
		t.Fatalf("session from Go's remember login not signed in on PHP: %v", got.json)
	}

	// 9b. PHP logout cycles the token: the old recaller no longer works on Go,
	// and Go doesn't delete it either.
	b.get(php, "/_t/logout")
	b = newBrowser(t, &http.Cookie{Name: recaller, Value: rec})
	if got := b.get(gol, "/_t/whoami"); got.json["id"] != "" {
		t.Fatalf("stale PHP recaller still signs in on Go: %v", got.json)
	}
	if b.cookie(gol, recaller) == "" {
		t.Fatal("Go deleted a PHP recaller it didn't accept")
	}

	// 10. Go login with remember: the browser gets PHP's recaller, which PHP
	// accepts once the session is gone.
	b = newBrowser(t)
	b.get(gol, "/_t/login-remember/"+bob)
	rec = b.cookie(gol, recaller)
	if rec == "" || b.cookie(gol, "remember_web") != "" {
		t.Fatalf("Go remember login cookies: %v", b.names(gol))
	}
	b = newBrowser(t, &http.Cookie{Name: recaller, Value: rec})
	if got := b.get(php, "/_t/whoami"); got.json["id"] != bob {
		t.Fatalf("PHP didn't accept Go's remember cookie: %v", got.json)
	}

	// 10b. Go logout: the recaller is deleted and the token cycled, so a
	// copy of the old cookie no longer works on PHP.
	b = newBrowser(t, &http.Cookie{Name: recaller, Value: rec})
	if got := b.get(gol, "/_t/whoami"); got.json["id"] != bob {
		t.Fatalf("Go didn't restore from its own remember login: %v", got.json)
	}
	b.get(gol, "/_t/logout")
	if b.cookie(gol, recaller) != "" {
		t.Fatal("Go logout kept the remember cookie")
	}
	b = newBrowser(t, &http.Cookie{Name: recaller, Value: rec})
	if got := b.get(php, "/_t/whoami"); got.json["id"] != nil {
		t.Fatalf("old remember cookie still works on PHP after Go logout: %v", got.json)
	}

	// 11. The browser holds Alice's recaller while Bob signs in and out on
	// Go: Go must not delete a cookie that isn't Bob's.
	b = newBrowser(t)
	b.get(php, "/_t/login-remember/"+alice)
	rec = b.cookie(php, recaller)
	b.get(gol, "/_t/login/"+bob)
	b.get(gol, "/_t/logout")
	if got := b.cookie(gol, recaller); got != rec {
		t.Fatal("Go logout of another user deleted the remember cookie")
	}
}

// browser is an HTTP client with one cookie jar for both apps.
type browser struct {
	t      *testing.T
	client *http.Client
}

func newBrowser(t *testing.T, cookies ...*http.Cookie) browser {
	jar, _ := cookiejar.New(nil)
	if len(cookies) > 0 {
		u, _ := url.Parse("http://127.0.0.1/")
		jar.SetCookies(u, cookies)
	}

	return browser{t: t, client: &http.Client{Jar: jar, CheckRedirect: noRedirect.CheckRedirect}}
}

func (b browser) get(s side, path string) result {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, s.base+path, nil)
	req.Header.Set("Accept", "application/json")
	res, err := b.client.Do(req)
	if err != nil {
		b.t.Fatalf("%s %s: %v", s.name, path, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 500 {
		b.t.Fatalf("%s %s: %d %s", s.name, path, res.StatusCode, body)
	}
	out := result{status: res.StatusCode, body: string(body)}
	_ = json.Unmarshal(body, &out.json)

	return out
}

func (b browser) cookie(s side, name string) string {
	u, _ := url.Parse(s.base)
	for _, c := range b.client.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}

	return ""
}

func (b browser) names(s side) []string {
	u, _ := url.Parse(s.base)
	var out []string
	for _, c := range b.client.Jar.Cookies(u) {
		out = append(out, c.Name)
	}

	return out
}

// sessionID returns the id of the only myapp_ session key.
func sessionID(t *testing.T, rdb *goredis.Client, ctx context.Context) string {
	t.Helper()
	keys, err := rdb.Keys(ctx, "myapp_*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatalf("want one session key, got %v (%v)", keys, err)
	}

	return strings.TrimPrefix(keys[0], "myapp_")
}

func goRoutes(route *routing.Router, _ *config.Config) {
	route.Get("/_t/whoami", func(r *web.Request) *web.Response {
		oldName, _ := r.Session().OldInput("name")

		return web.JSON(map[string]any{
			"id":     auth.ID(r),
			"status": r.Session().Get("status"),
			"token":  r.Session().Token(),
			"error":  first(r.Session().Errors("").Messages("email")),
			// Inertia's session data and old input.
			"inertia_flash": r.Session().Get("inertia.flash_data"),
			"clear_history": r.Session().Get("inertia.clear_history"),
			"old_name":      oldName,
		})
	})
	route.Get("/_t/touch", func(r *web.Request) *web.Response {
		r.Session().Put("go_touch", 1)

		return web.JSON(map[string]any{"id": auth.ID(r)})
	})
	route.Get("/_t/login/{id}", func(r *web.Request) *web.Response {
		u, err := auth.ModelUsers[User]{}.Find(r, r.PathValue("id"))
		if err != nil || u == nil {
			return web.Fail(err)
		}
		if err := auth.Login(r, u, false); err != nil {
			return web.Fail(err)
		}
		r.Session().Put("go_value", "from go")

		return web.JSON(map[string]any{"id": auth.ID(r)})
	})
	route.Get("/_t/login-remember/{id}", func(r *web.Request) *web.Response {
		u, err := auth.ModelUsers[User]{}.Find(r, r.PathValue("id"))
		if err != nil || u == nil {
			return web.Fail(err)
		}
		if err := auth.Login(r, u, true); err != nil {
			return web.Fail(err)
		}

		return web.JSON(map[string]any{"id": auth.ID(r)})
	})
	route.Get("/_t/inertia", func(r *web.Request) *web.Response {
		inertia.Flash(r, "toast", map[string]any{"type": "go", "count": 1})
		inertia.ClearHistory(r)
		r.Session().FlashInput(map[string]any{"name": "from go"})

		return web.Text("ok")
	})
	route.Get("/_t/flash", func(r *web.Request) *web.Response {
		r.Session().Flash("status", "from go")

		return web.Text("ok")
	})
	route.Get("/_t/errors", func(r *web.Request) *web.Response {
		r.Session().FlashErrors("", validation.Errors{{Field: "email", Messages: []string{"from go"}}})

		return web.Text("ok")
	})
	route.Get("/_t/logout", func(r *web.Request) *web.Response {
		if err := auth.Logout(r); err != nil {
			return web.Fail(err)
		}

		return web.Text("ok")
	})
	route.Post("/_t/post", func(r *web.Request) *web.Response {
		return web.Text("posted")
	})
}

// side is one app under test. Cookies are passed by hand: the apps run on
// different ports, and only the session cookie matters.
type side struct {
	t    *testing.T
	name string
	base string
}

type result struct {
	status int
	body   string
	json   map[string]any
	cookie string
}

var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (s side) do(req *http.Request, cookie string) result {
	s.t.Helper()
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	res, err := noRedirect.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", s.name, req.URL.Path, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	out := result{status: res.StatusCode, body: string(body), cookie: cookie}
	for _, ck := range res.Cookies() {
		if ck.Name == cookieName {
			out.cookie = ck.Value
		}
	}
	_ = json.Unmarshal(body, &out.json)
	if res.StatusCode >= 500 {
		s.t.Fatalf("%s %s: %d %s", s.name, req.URL.Path, res.StatusCode, body)
	}

	return out
}

func (s side) get(path, cookie string) result {
	s.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, s.base+path, nil)
	req.Header.Set("Accept", "application/json")

	return s.do(req, cookie)
}

func (s side) post(path, cookie, token string) result {
	s.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, s.base+path, strings.NewReader(url.Values{"_token": {token}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return s.do(req, cookie)
}

func jsonEq(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)

	return string(x) == string(y)
}

func first(s []string) any {
	if len(s) == 0 {
		return nil
	}

	return s[0]
}
