# phpsession

Share login sessions between a **PHP Laravel** app and a **Laravel Go**
([go.laravel.com](https://laravel.com/go)) app.

A user who signs in on either app is signed in on both. Signing out,
"remember me", flash messages, validation errors and the CSRF token carry
across too. The PHP app needs no code changes.

```bash
go get github.com/shadowbane/laravel-go-phpsession
```

## Contents

- [Features](#features)
- [Requirements](#requirements)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [Domains and cookies](#domains-and-cookies)
- [How it works](#how-it-works)
- [Guarantees](#guarantees)
- [Sharing the users table](#sharing-the-users-table)
- [PHP login rules the Go app must enforce](#php-login-rules-the-go-app-must-enforce)
- [Limits](#limits)
- [Troubleshooting](#troubleshooting)
- [Testing](#testing)
- [Versioning](#versioning)
- [License](#license)

## Features

| Shared | PHP side | Laravel Go side |
|---|---|---|
| Session storage | `redis` session driver | `laravel-php` session driver from this package |
| Login | `login_web_<sha1>`, `password_hash_web` | `_auth.web.id`, `_auth.web.fingerprint` |
| Remember me | `remember_web_<sha1>` cookie | `remember_web`, translated by a middleware |
| Flash data | `_flash.old` / `_flash.new` | flash keys |
| Validation errors | `errors` (`ViewErrorBag`) | error bags |
| CSRF token | `_token` | session token |
| Old input | `_old_input` | `_old_input` |
| Inertia | `inertia.flash_data`, `inertia.clear_history` | the same keys (flash data converted) |
| Previous URL | `_previous.url` | previous URL |
| Other values | any `serialize()`d value | JSON values, or signed raw PHP values |

## Requirements

- **Go** 1.27 or newer, with **go.laravel.com** v0.2.0.
- **A PHP Laravel app** using:
  - the `redis` session driver;
  - `session.serialization = php` (see [Limits](#limits)).
- **One Redis or Valkey server** that both apps can reach.
- **One `users` table** that both apps can read. See
  [Sharing the users table](#sharing-the-users-table).
- **The same `APP_KEY`** in both apps.

## Quick start

### 1. Register the package

```go
import phpsession "github.com/shadowbane/laravel-go-phpsession"

laravel.Options{
    Packages: []laravel.Package{phpsession.New[models.User](models.Users{})},
    Users:    []laravel.UserProvider{laravel.Users[models.User](models.Users{})},
    Middleware: func(m *laravel.Middleware, cfg *config.Config) {
        m.Web.Append(auth.Session[models.User]{})
    },
}
```

- Pass the same user provider the app registers in `Users`, or `nil` to use
  `auth.ModelUsers[U]`.
- `U` needs `ID` and `Password` fields, as Laravel Go's auth already requires.
  Add a `RememberToken` field (`string` or `*string`) for remember-me.

### 2. Copy settings from the PHP app's `.env`

```dotenv
SESSION_DRIVER=laravel-php

APP_KEY=base64:...            # the PHP app's key
SESSION_COOKIE=myapp_session  # the PHP app's cookie name
SESSION_DOMAIN=.myapp.test    # see "Domains and cookies"
SESSION_LIFETIME=120
SESSION_ENCRYPT=false

REDIS_URL=redis://127.0.0.1:6379
REDIS_DB=0
REDIS_PREFIX=myapp_
CACHE_PREFIX=

BCRYPT_ROUNDS=12
```

### 3. Check that both apps see the same user

1. Sign in on the PHP app.
2. Open any Go page that prints `auth.ID(r)`. It shows the same user id.

## Configuration

All settings are read with Laravel's own names, so most values are copied
unchanged from the PHP app's `.env`.

| Variable | Required | Value |
|---|---|---|
| `SESSION_DRIVER` | yes | `laravel-php` |
| `APP_KEY` | yes | The PHP app's key, `base64:` prefix included |
| `APP_PREVIOUS_KEYS`, `APP_CIPHER` | if set in PHP | The PHP app's values |
| `SESSION_COOKIE` | yes | The PHP app's session cookie name |
| `SESSION_DOMAIN` | for subdomains | The shared parent domain, e.g. `.myapp.test` |
| `SESSION_LIFETIME` | no | The PHP app's value, in minutes |
| `SESSION_ENCRYPT` | no | The PHP app's value |
| `SESSION_SECURE_COOKIE`, `SESSION_SAME_SITE` | no | The PHP app's values |
| `SESSION_CONNECTION` | no | Laravel Go Redis connection name (default `default`) |
| `REDIS_URL`, `REDIS_DB` | yes | The PHP app's Redis server and database |
| `REDIS_PREFIX` | yes | The PHP app's value, e.g. `myapp_` |
| `CACHE_PREFIX` | if set in PHP | The PHP app's value (blank means empty) |
| `PHPSESSION_KEY_PREFIX` | no | The full session key prefix; overrides the two above |
| `AUTH_GUARD` | no | The PHP guard to share (default `web`) |
| `SESSION_SERIALIZATION` | no | Must be `php` if set |
| `BCRYPT_ROUNDS` | no | The PHP app's value |

### The session key prefix

PHP stores each session under `REDIS_PREFIX + CACHE_PREFIX + <session id>`.

- If the PHP app sets `CACHE_PREFIX`, even to blank, copy it.
- If the PHP app doesn't set `CACHE_PREFIX` at all, Laravel uses a default
  (`<app-name>-cache-` since Laravel 11). Laravel Go treats a blank variable as
  unset, so it can't tell the two cases apart. Set `PHPSESSION_KEY_PREFIX` to
  the full prefix instead (`REDIS_PREFIX` + that default).
- To find the prefix, sign in on PHP and list the keys:
  `redis-cli --scan --pattern '*' | head`.

### Startup checks

With `SESSION_DRIVER=laravel-php`, the app refuses to start when:

- `APP_KEY` is empty;
- `SESSION_COOKIE` is empty;
- neither `REDIS_PREFIX` nor `PHPSESSION_KEY_PREFIX` is set;
- `SESSION_SERIALIZATION` is set to anything other than `php`.

## Domains and cookies

Both apps must receive the same cookies.

| Setup | Works? | What to set |
|---|---|---|
| Same host, any port or path | Yes | Nothing: browsers don't separate cookies by port |
| Subdomains (`auth.myapp.test`, `app.myapp.test`) | Yes | `SESSION_DOMAIN=.myapp.test` on both apps |
| Different domains (`myapp.test`, `other.test`) | No | Browsers never send one site's cookies to another |

- `SESSION_SECURE_COOKIE` and `SESSION_SAME_SITE` should match on both apps.
  Otherwise one app's logout may not delete the other app's cookie.
- Both apps encrypt cookies the same way (Laravel's `EncryptCookies` format,
  with the `hmac_sha1(name.'v2')|` value prefix), so each can read the other's
  cookies.

## How it works

### Sessions

The package registers a session driver, `laravel-php`. It extends Laravel Go's
own Redis session store (`go.laravel.com/redis` `SessionStore`), which still
does the Redis work: key prefix, TTL, and `SET XX`. Around that store it
translates each session to and from PHP's format:

```text
serialize( SESSION_ENCRYPT ? encrypt(serialize($attributes)) : serialize($attributes) )
```

- **Read** decodes the PHP session, turns it into Laravel Go's payload, and
  keeps a snapshot of the PHP attributes in Go's session data
  (`_phpsession`).
- **Write** merges three versions of the session:
  1. the snapshot taken at read;
  2. Go's session now;
  3. what Redis holds now.

  Go applies only what it changed. Values Go left alone keep their original
  bytes, and changes PHP made in the meantime are kept.

### Login

| PHP session key | Laravel Go |
|---|---|
| `login_web_<sha1(SessionGuard)>` = user id | `_auth.web.id` |
| `password_hash_web` = `hmac_sha256(password hash, APP_KEY)` | `_auth.web.fingerprint` = `hmac_sha256(password hash, Go key)` |

- **PHP → Go:** Go accepts a PHP login only if the user exists and has a
  password. When the session carries `password_hash_web`, it must match the
  user's current hash (PHP's HMAC form, or the raw hash older Laravel stored).
  Otherwise the request is a guest on Go, and the PHP login keys are written
  back untouched.
- **Go → PHP:** a Go login writes both PHP keys, so PHP sees the user.
- **Logout** on either app removes both.

### Remember me

The browser only ever holds PHP's remember cookie:

```text
remember_web_<sha1(SessionGuard)> = encrypt( id | remember_token | hmac_sha256(password hash, APP_KEY) )
```

The package adds a web middleware that runs just before `auth.Session`:

- **Request:**
  - A `remember_web` cookie sent by the client is dropped.
  - When the session has no user, a valid PHP cookie becomes Laravel Go's
    `remember_web` cookie, and Laravel Go's guard restores the user from it.
    Valid means the user exists, the token matches `users.remember_token`,
    and the password hash matches.
  - When the session already has a user, the PHP cookie is passed on only if
    it belongs to that user, so a Go logout deletes it. A cookie of another
    user is left alone.
- **Response:**
  - When Go logs a user in with "remember me", the guard sets `remember_web`;
    the middleware turns it into PHP's cookie (400 days, as in PHP).
  - When Go logs out, the guard forgets `remember_web`; the middleware forgets
    PHP's cookie instead.

Both apps write a new `remember_token` on logout, so logging out on either app
ends remember-me on both.

### Flash data, errors and CSRF

- **Flash data** is moved between PHP's `_flash` lists and Go's flash keys. A
  flashed value is read once, whichever app reads it.
- **Validation errors** are converted between PHP's `ViewErrorBag` and Laravel
  Go's error bags, so `$errors->first('email')` works on PHP after a Go
  redirect, and the other way round.
- **Old input:** both apps flash it under `_old_input`, so `old('name')` on PHP
  shows what was posted to Go, and the other way round.
- **CSRF:** both apps use the session's `_token`, so a form rendered by one app
  can be posted to the other.

### Inertia

Both apps can use Inertia (PHP's `inertia-laravel` 2.x, Laravel Go's
`inertia` package). Everything Inertia keeps in the session is shared:

| Inertia feature | Session key | Notes |
|---|---|---|
| Validation errors (`props.errors`, error bags) | `errors` | Converted, as above |
| Flash props from the app (`success`, `status`…) | your own flash keys | Plain flash data |
| `Inertia::flash()` / `inertia.Flash()` | `inertia.flash_data` | Converted: PHP stores values, Go stores one JSON string per key |
| `Inertia::clearHistory()` / `inertia.ClearHistory()` | `inertia.clear_history` | Same format |
| Old input after a failed form | `_old_input` | Same format |

Each app still serves its own Inertia pages with its own asset version and
client. Navigation between the two apps must be a full page load: use a plain
`<a href>`, or `Inertia::location()` / `inertia.Location()` from a handler.
Don't point an Inertia `<Link>` at the other app: its page components aren't in this app's client bundle.

### PHP values Go has no type for

Objects, enums, Carbon dates and other values that JSON can't hold appear in Go
as a signed marker:

```json
{"__php": "<base64 of the serialized value>", "__sig": "<hmac>"}
```

Go writes a marker back as a PHP value only if its signature verifies. The
signature uses a key derived from `APP_KEY`. Anything else, including a marker
forged from user input, is stored as plain data.

## Guarantees

- **Go never destroys a PHP login.** A PHP login Go can't verify is treated as
  a guest on Go and written back untouched.
- **A session Go can't read is never overwritten or deleted.** Examples are a
  different `APP_KEY`, JSON serialization, or PHP references (`r:`/`R:`). Go
  logs a warning and treats the visitor as a guest.
- **PHP values survive Go requests byte for byte**, including a Go login that
  regenerates the session id. This covers objects, Carbon dates, enums, array
  key order and floats.
- **Changes PHP makes while a Go request runs are kept.** The exception is a
  PHP write landing between Go's read and write of the same session (see
  [Limits](#limits)).
- **Request data can't become a PHP object.** Only markers with a valid
  signature are written back as raw PHP values.
- **Go never deletes a PHP remember cookie it didn't accept.** That includes a
  stale cookie, and a cookie of another user than the one signed in.

## Sharing the users table

Both apps read the same `users` table. The PHP app owns it.

- **Never run Laravel Go's migrations or seeders** against the shared database.
- **Don't let Laravel Go rehash passwords.** Laravel Go rehashes on login when
  the bcrypt cost differs from `BCRYPT_ROUNDS`. Use a user provider whose
  `UpdatePassword` is a no-op.
- **Match soft deletes.** If the PHP model uses `SoftDeletes`, exclude deleted
  users, so a deleted user's session and remember cookie stop working on Go
  too.

```go
type Users struct {
    auth.ModelUsers[User]
}

func (Users) Find(ctx context.Context, id string) (*User, error) {
    user, err := model.Query[User]().WhereNull("deleted_at").Where("id", "=", id).First(ctx)

    return auth.Found(&user, err)
}

func (Users) FindForLogin(ctx context.Context, login string) (*User, error) {
    user, err := model.Query[User]().WhereNull("deleted_at").Where("email", "=", login).First(ctx)

    return auth.Found(&user, err)
}

// UpdatePassword is a no-op: the PHP app owns password hashes.
func (Users) UpdatePassword(context.Context, *User, string) error { return nil }
```

- **String keys:** ULID or UUID ids work. Declare `ID string`. Numeric ids are
  written to PHP as integers, as Eloquent does.

## PHP login rules the Go app must enforce

PHP writes its login into the session right after the password check. Steps
the PHP app runs after that are not checked by this package, for example:

- two-factor codes;
- email verification;
- tenant or account checks.

Go trusts the login as soon as it is in the session. The Go app must check
those rules itself.

**Example: two-factor auth with `pragmarx/google2fa`.** PHP sets
`google2fa.auth_passed` in the session once the code is entered. This
middleware, appended after `auth.Session`, treats a 2FA user as a guest until
then:

```go
type TwoFactor struct{}

func (TwoFactor) Handle(r *web.Request, next web.Next) *web.Response {
    user := auth.User[models.User](r)
    if user == nil {
        return next(r)
    }
    if passed, _ := r.Session().Get("google2fa.auth_passed").(bool); passed {
        return next(r)
    }
    twoFactor, err := models.TwoFactorEnabled(r, user.ID) // users.mfa_secret is set
    if err != nil {
        return web.Fail(err)
    }
    if !twoFactor {
        return next(r)
    }

    return next(r.WithContext(auth.WithUser[models.User](r.Context(), nil)))
}
```

A Go login page must apply the same rules, or send those users to the PHP
login.

## Limits

- **Serialization:** only `session.serialization = php`. This is the default up
  to Laravel 12. Laravel 13's skeleton sets `json`: change it back to `php`.
- **One guard:** `web` by default (`AUTH_GUARD`). Laravel Go has a single
  session guard.
- **No transaction around writes.** Each Go write reads the session first (one
  extra Redis `GET`), then writes it. A PHP write landing between the two is
  overwritten. That is the same last-writer-wins rule PHP's own handler
  follows.
- **Middleware order:** the remember-me middleware must run before
  `auth.Session`. Packages register their middleware before the application's
  own, so appending `auth.Session` in `Options.Middleware` is enough. Don't
  prepend it or add it from a package registered earlier.
- **Reserved session keys:** a PHP attribute named `_auth` or `_phpsession` is
  kept but never shown to Go.
- **Not shared:** sessions of other guards, and `DestroyOthers` (log out other
  devices).

## Troubleshooting

| Symptom | Likely cause | Check |
|---|---|---|
| Go always shows a guest | Wrong key prefix | Compare the Redis key PHP writes with `REDIS_PREFIX + CACHE_PREFIX` |
| Go always shows a guest, warning "can't read PHP session" | Different `APP_KEY`, or JSON serialization | Copy `APP_KEY` exactly; set serialization to `php` |
| Go shows a guest for one user only | Password hash changed, user soft-deleted, or a PHP rule the Go app enforces | Sign in again on PHP |
| Login works on one subdomain only | Cookie domain | `SESSION_DOMAIN=.myapp.test` on both apps |
| Logout on Go leaves the remember cookie | Cookie attributes differ | Same `SESSION_DOMAIN`, `SESSION_SECURE_COOKIE` and `SESSION_SAME_SITE` on both apps |
| App refuses to start | A required setting is missing | The error names it; see [Startup checks](#startup-checks) |

Warnings go to `slog.Default()`. To send them elsewhere, call `slog.SetDefault` at startup.

## Testing

### Unit tests

Offline, no services needed:

```bash
go test ./...
```

### Live test

The live test runs a real PHP Laravel app next to this package on a throwaway
Valkey. It covers:

- login and logout both ways;
- flash data, validation errors, old input and Inertia session data both
  ways;
- the shared CSRF token;
- PHP objects surviving Go writes and Go logins;
- sessions Go can't read;
- remember-me both ways. These steps use one cookie jar for both apps, as a
  browser does.

```bash
docker run -d --rm --name phpsession-valkey -p 127.0.0.1:6399:6379 valkey/valkey:8
testdata/live/install.sh /path/to/throwaway-laravel-app /tmp/users.sqlite true
(cd /path/to/throwaway-laravel-app && php artisan serve --port=8013) &
PHPSESSION_LIVE=1 PHPSESSION_LIVE_PHP=http://127.0.0.1:8013 \
PHPSESSION_LIVE_DB=/tmp/users.sqlite PHPSESSION_LIVE_ENCRYPT=true \
go test -run Live -v .
```

- `install.sh` overwrites the app's `.env` and adds test routes. Use it only on
  a throwaway copy.
- Run it once with `true` and once with `false` to cover `SESSION_ENCRYPT`.
- Never point it at a Redis that holds real sessions.

### Tested against

- Laravel 13.44.1 on PHP 8.5 with phpredis.
- go.laravel.com v0.2.0.
- `SESSION_ENCRYPT` on and off.

## Versioning

This package follows [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).
Tags look like `vX.Y.Z`. Changes are listed in
[CHANGELOG.md](CHANGELOG.md).

## License

MIT. See [LICENSE](LICENSE).
