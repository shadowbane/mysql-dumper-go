package bootstrap

import (
	"context"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	gelf "github.com/shadowbane/laravel-go-gelf-logger"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	authhandler "app/handlers/auth"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/services/menu"
	"app/version"
	"app/workflows"
)

func Options() laravel.Options {
	return laravel.Options{
		Configure: ApplyPHPEnvBridge,
		Packages: []laravel.Package{
			gelf.New(),
		},
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			if proxies := ConfiguredTrustedProxies(); len(proxies) > 0 {
				m.TrustedProxies = proxies
			}
			m.Global.Prepend(upgradeHTTPSRedirects(cfg))
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{mysql.Driver, postgres.Driver, sqlite.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,
		Workflows: workflows.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	svc := services.From(r)
	bcfg := svc.ResolveConfig(r)
	user, loggedIn := models.CurrentUser(r)

	var authUser any
	canImpersonate := false
	sidebarOpen := true
	locale := bcfg.DefaultLocale

	if c := r.CookieValue("sidebar_state"); c != "" {
		sidebarOpen = c == "true"
	}
	if c := r.CookieValue("locale"); c == "en" || c == "id" {
		locale = c
	}

	if loggedIn && user != nil {
		u := *user
		_, _ = u.LoadRoles(r)
		canImpersonate = u.IsAdministrator
		u.CanLockBackup = u.IsAdministrator || bcfg.Members.CanLock
		u.CanUnlockBackup = u.IsAdministrator || bcfg.Members.CanUnlock
		sidebarOpen = u.PreferredSidebarOpen(sidebarOpen)
		locale = u.PreferredLang(locale)
		authUser = u
	}

	impActive := false
	var impTarget any
	if raw, ok := r.Session().Get(authhandler.SessionImpersonatorID).(string); ok && raw != "" && loggedIn && user != nil {
		if adminID, err := strconv.ParseInt(raw, 10, 64); err == nil {
			if _, err := model.Find[models.User](r, adminID); err == nil {
				impActive = true
				impTarget = map[string]any{
					"id":   user.ID,
					"name": user.Name,
				}
			}
		}
	}

	return inertia.Props{
		"name":       config.From(r).App.Name,
		"appName":    config.From(r).App.Name,
		"appVersion": version.Version,
		"auth": inertia.Props{
			"user": authUser,
		},
		"sidebarOpen":    sidebarOpen,
		"locale":         locale,
		"layoutStyle":    bcfg.LayoutStyle,
		"canImpersonate": canImpersonate,
		"impersonating": map[string]any{
			"active":     impActive,
			"targetUser": impTarget,
		},
		"sidebar": inertia.Optional(func(ctx context.Context) ([]menu.SidebarNode, error) {
			u, ok := models.CurrentUser(ctx)
			if !ok {
				return []menu.SidebarNode{}, nil
			}
			return menu.Tree(ctx, u)
		}),
		"flash": map[string]any{
			"success": r.Session().Get("success"),
			"error":   r.Session().Get("error"),
			"warning": r.Session().Get("warning"),
			"info":    r.Session().Get("info"),
		},
		"status": r.Session().Get("status"),
	}, nil
}
