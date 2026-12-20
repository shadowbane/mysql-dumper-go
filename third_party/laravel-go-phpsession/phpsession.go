// Package phpsession shares login sessions between a PHP Laravel app and a
// Laravel Go (go.laravel.com) app.
//
// It registers a session driver, selected with SESSION_DRIVER=laravel-php,
// that reads and writes sessions in Redis exactly as the PHP app's redis
// session driver stores them. A user who signs in on either app is signed in
// on both, and signing out, flash data and the CSRF token carry across too.
//
//	laravel.Options{
//		Packages: []laravel.Package{phpsession.New[models.User](models.Users{})},
//	}
package phpsession

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
)

// Driver is the SESSION_DRIVER value that selects this package's store.
const Driver = "laravel-php"

// New returns the package. users finds signed-in users by id; pass the same
// provider the application registers in Options.Users, or nil for
// auth.ModelUsers[U]. U must have a Password field (string or *string), as
// Laravel Go's auth requires.
func New[U auth.Authenticatable](users auth.Users[U]) laravel.Package {
	if users == nil {
		users = auth.ModelUsers[U]{}
	}

	return &pkg[U]{users: users}
}

type pkg[U auth.Authenticatable] struct {
	users auth.Users[U]
}

// Register registers the laravel-php session store. When SESSION_DRIVER
// selects it, the settings it needs from the PHP app must be present.
func (p *pkg[U]) Register(app *laravel.Registrar) error {
	cfg, env := app.Config(), app.Env()

	store := &Store{
		Connection: cmp.Or(cfg.Session.Connection, "default"),
		Lifetime:   cfg.Session.Lifetime,
		Encrypt:    cfg.Session.Encrypt,
		Guard:      env.String("AUTH_GUARD", "web"),
		AppKey:     env.String("APP_KEY", ""),
		FindUser:   p.findUser,
	}
	prefix, prefixErr := keyPrefix(env.Lookup)
	store.KeyPrefix = prefix
	app.SessionStore(Driver, store)

	if !strings.EqualFold(cfg.Session.Driver, Driver) {
		return nil
	}
	var errs []error
	if prefixErr != nil {
		errs = append(errs, prefixErr)
	}
	if store.AppKey == "" {
		errs = append(errs, errors.New("APP_KEY is empty"))
	}
	if cfg.Session.Cookie == "" {
		errs = append(errs, errors.New("SESSION_COOKIE is empty"))
	}
	if ser := strings.ToLower(env.String("SESSION_SERIALIZATION", "php")); ser != "php" {
		errs = append(errs, fmt.Errorf("SESSION_SERIALIZATION=%s is not supported yet: the PHP app must use php", ser))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("phpsession: SESSION_DRIVER=%s: %w", Driver, err)
	}

	// Remember-me: PHP's recaller cookie works for both apps. Packages add
	// their middleware before the application's, so this runs before the
	// auth.Session middleware the application appends.
	rm := remember{guard: store.Guard, appKey: store.AppKey, find: p.findAccount}
	app.Middleware(func(m *laravel.Middleware) { m.Web.Append(rm) })

	return nil
}

// keyPrefix is the PHP app's Redis session key prefix: PHPSESSION_KEY_PREFIX
// if set, otherwise REDIS_PREFIX + CACHE_PREFIX.
//
// REDIS_PREFIX must be set: its PHP default derives from APP_NAME, which the
// two apps rarely share. A blank CACHE_PREFIX means an empty one (Laravel Go
// can't tell blank from unset); if the PHP app leaves CACHE_PREFIX unset and
// uses its default, set PHPSESSION_KEY_PREFIX instead.
func keyPrefix(lookup func(string) (string, bool)) (string, error) {
	if prefix, ok := lookup("PHPSESSION_KEY_PREFIX"); ok {
		return prefix, nil
	}
	redisPrefix, ok := lookup("REDIS_PREFIX")
	if !ok {
		return "", errors.New("set REDIS_PREFIX (and CACHE_PREFIX, if the PHP app sets one) to the PHP app's values, or PHPSESSION_KEY_PREFIX to the full session key prefix")
	}
	cachePrefix, _ := lookup("CACHE_PREFIX")

	return redisPrefix + cachePrefix, nil
}

func (p *pkg[U]) findUser(ctx context.Context, id string) (string, bool, error) {
	a, err := p.findAccount(ctx, id)

	return a.password, a.found, err
}

func (p *pkg[U]) findAccount(ctx context.Context, id string) (account, error) {
	u, err := p.users.Find(ctx, id)
	if err != nil || u == nil {
		return account{}, err
	}

	return account{found: true, password: stringField(u, "Password"), token: stringField(u, "RememberToken")}, nil
}

// stringField reads a string or *string field of U the way Laravel Go's auth
// reads Password and RememberToken.
func stringField[U any](u *U, name string) string {
	f := reflect.ValueOf(u).Elem().FieldByName(name)
	switch {
	case !f.IsValid():
		return ""
	case f.Kind() == reflect.String:
		return f.String()
	case f.Kind() == reflect.Pointer && f.Type().Elem().Kind() == reflect.String && !f.IsNil():
		return f.Elem().String()
	}

	return ""
}
