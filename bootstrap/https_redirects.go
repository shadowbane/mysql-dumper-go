package bootstrap

import (
	"net/url"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

var redirectLocationHeaders = [...]string{
	"Location",
	"X-Inertia-Location",
	"X-Inertia-Redirect",
}

// upgradeHTTPSRedirects ensures same-host redirect headers use https:// when the
// request arrived over HTTPS, matches an https:// APP_URL, or carries an
// https:// Origin/Referer from the same host. This prevents Mixed Content errors
// when a reverse proxy's IP isn't in TRUSTED_PROXIES or a session already holds
// a stale http:// intended URL.
func upgradeHTTPSRedirects(cfg *config.Config) web.Middleware {
	appURL, _ := url.Parse(strings.TrimSpace(cfg.App.URL))

	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		res := next(r)
		if res == nil || !shouldUseHTTPS(r, appURL) {
			return res
		}

		for _, name := range redirectLocationHeaders {
			val := res.Header.Get(name)
			if val == "" {
				continue
			}
			if upgraded, ok := upgradeSameHostURL(val, r); ok {
				res.Header.Set(name, upgraded)
			}
		}

		return res
	})
}

func shouldUseHTTPS(r *web.Request, appURL *url.URL) bool {
	if r.IsSecure() {
		return true
	}
	if appURL != nil && strings.EqualFold(appURL.Scheme, "https") &&
		appURL.Hostname() != "" && strings.EqualFold(appURL.Hostname(), r.Hostname()) {
		return true
	}
	for _, h := range []string{"Origin", "Referer"} {
		if raw := strings.TrimSpace(r.Header.Get(h)); raw != "" {
			if u, err := url.Parse(raw); err == nil && strings.EqualFold(u.Scheme, "https") && sameRequestHost(u, r) {
				return true
			}
		}
	}
	return false
}

func sameRequestHost(u *url.URL, r *web.Request) bool {
	if u.Hostname() == "" || !strings.EqualFold(u.Hostname(), r.Hostname()) {
		return false
	}
	return strings.EqualFold(u.Host, r.Host) || u.Port() == "" || u.Port() == "80" || u.Port() == "443"
}

func upgradeSameHostURL(raw string, r *web.Request) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "http") {
		return "", false
	}
	if !strings.EqualFold(u.Hostname(), r.Hostname()) {
		return "", false
	}
	if !strings.EqualFold(u.Host, r.Host) && u.Port() != "" && u.Port() != "80" {
		return "", false
	}

	u.Scheme = "https"
	if u.Port() == "80" {
		if reqPort := requestPort(r.Host); reqPort != "" && reqPort != "80" && reqPort != "443" {
			u.Host = r.Host
		} else {
			u.Host = u.Hostname()
		}
	}

	return u.String(), true
}

func requestPort(host string) string {
	if u, err := url.Parse("//" + host); err == nil {
		return u.Port()
	}
	return ""
}
