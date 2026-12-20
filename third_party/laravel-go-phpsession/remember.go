package phpsession

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/crypt"
	"go.laravel.com/web"
)

// goRememberCookie is Laravel Go's remember cookie (go.laravel.com/auth).
const goRememberCookie = "remember_web"

// recallerLifetime is PHP's SessionGuard::$rememberDuration (576000 minutes).
const recallerLifetime = 576000 * time.Minute

// recallerName is PHP's SessionGuard::getRecallerName():
// remember_<guard>_sha1(class).
func recallerName(guard string) string {
	sum := sha1.Sum([]byte(`Illuminate\Auth\SessionGuard`))

	return "remember_" + guard + "_" + hex.EncodeToString(sum[:])
}

// account is what remember-me needs to know about a user.
type account struct {
	found    bool
	password string
	token    string // users.remember_token
}

// goRemembered is the value of Laravel Go's remember cookie.
type goRemembered struct {
	ID          string `json:"id"`
	Token       string `json:"token"`
	Fingerprint string `json:"fingerprint"`
}

// parseRecaller splits PHP's recaller value "id|token|hash" the way
// Illuminate\Auth\Recaller does (explode with a limit of 3).
func parseRecaller(v string) (id, token, hash string, ok bool) {
	parts := strings.SplitN(v, "|", 3)
	if len(parts) != 3 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", "", "", false
	}

	return parts[0], parts[1], parts[2], true
}

// remember makes PHP's remember cookie the only one the browser holds, and
// translates it for Laravel Go's guard:
//
//   - Request: a remember_web cookie sent by the client is dropped. A valid
//     PHP recaller becomes the remember_web cookie Laravel Go's guard reads,
//     so the guard restores the user with its own checks.
//   - Response: a remember_web cookie the guard sets (login with remember) or
//     forgets (logout) is rewritten into PHP's recaller cookie.
//
// It must run before auth.Session: the package appends it to the web stack,
// and packages register their middleware before the application's own.
type remember struct {
	guard  string
	appKey string
	find   func(ctx context.Context, id string) (account, error)
}

// toGo returns the remember_web value for a PHP recaller, or "" when the
// recaller doesn't belong to a user whose token and password still match:
// then the guard never sees it, and never deletes it.
func (m remember) toGo(ctx context.Context, value string, keys [][]byte) (string, error) {
	id, token, hash, ok := parseRecaller(value)
	if !ok {
		return "", nil
	}
	a, err := m.find(ctx, id)
	if err != nil || !a.found || a.password == "" || a.token == "" {
		return "", err
	}
	if !hmac.Equal([]byte(a.token), []byte(token)) {
		return "", nil
	}
	if !hmac.Equal([]byte(hash), []byte(hmacHex([]byte(m.appKey), a.password))) && !hmac.Equal([]byte(hash), []byte(a.password)) {
		return "", nil
	}
	b, err := json.Marshal(goRemembered{ID: id, Token: token, Fingerprint: hmacHex(keys[0], a.password)})

	return string(b), err
}

// toPHP returns the PHP recaller value for a remember_web value, or "" when
// its user can't be found.
func (m remember) toPHP(ctx context.Context, value string) (string, error) {
	var g goRemembered
	if err := json.Unmarshal([]byte(value), &g); err != nil || g.ID == "" || g.Token == "" {
		return "", err
	}
	a, err := m.find(ctx, g.ID)
	if err != nil || !a.found || a.password == "" {
		return "", err
	}

	return g.ID + "|" + g.Token + "|" + hmacHex([]byte(m.appKey), a.password), nil
}

// sessionUserID returns the id of the user the session is signed in as, or "".
func sessionUserID(r *web.Request) string {
	switch id := r.Session().Get(goAuth + ".web.id").(type) {
	case string:
		return id
	case json.Number:
		return id.String()
	case float64:
		return strconv.FormatFloat(id, 'f', -1, 64)
	}

	return ""
}

func (m remember) Handle(r *web.Request, next web.Next) *web.Response {
	name := recallerName(m.guard)
	var kept []*http.Cookie
	var recaller *http.Cookie
	for _, c := range r.Cookies() {
		switch c.Name {
		case goRememberCookie:
			continue
		case name:
			recaller = c
		}
		kept = append(kept, c)
	}

	if recaller != nil {
		var value string
		if current := sessionUserID(r); current != "" {
			// The guard only uses the cookie to know there is one to
			// forget on logout: skip the user lookup. A recaller of
			// another user is not handed over, so Go never deletes it.
			id, token, _, ok := parseRecaller(recaller.Value)
			if ok && id == current {
				b, _ := json.Marshal(goRemembered{ID: id, Token: token})
				value = string(b)
			}
		} else {
			enc, err := crypt.From(r)
			if err != nil {
				return web.Fail(err)
			}
			if value, err = m.toGo(r.Context(), recaller.Value, enc.Keys()); err != nil {
				return web.Fail(err)
			}
		}
		if value != "" {
			kept = append(kept, &http.Cookie{Name: goRememberCookie, Value: value})
		}
	}
	r.SetCookies(kept)

	res := next(r)

	// Response.Cookies is the response's own slice: middleware may replace
	// its elements.
	cookies := res.Cookies()
	for i, c := range cookies {
		if c.Name != goRememberCookie {
			continue
		}
		if c.MaxAge < 0 || c.Value == "" {
			cookies[i] = cookie.Forget(name)

			continue
		}
		value, err := m.toPHP(r.Context(), c.Value)
		if err != nil {
			return web.Fail(err)
		}
		if value == "" {
			cookies[i] = cookie.Forget(goRememberCookie)

			continue
		}
		cookies[i] = cookie.New(name, value, recallerLifetime)
	}

	return res
}
