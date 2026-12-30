package systemupdate

import (
	"fmt"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/policies"
	"app/services"
	"app/services/activitylog"
	"app/services/queuestatus"
	"app/services/updater"
)

func Show(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSystemUpdate()); err != nil {
		return web.Fail(err)
	}
	svc := services.From(r)
	q := r.URL.Query().Get("refresh")
	force := q == "1" || q == "true"

	status, err := svc.Updater.Check(r, force)
	if err != nil {
		return web.JSON(map[string]any{
			"error": err.Error(),
		}).WithStatus(http.StatusBadGateway)
	}
	if config.From(r).App.Env == config.Local {
		status.CanSelfUpdate = false
		status.UnsupportedReason = "Auto-update is disabled in the local development environment."
	}
	return web.JSON(status)
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSystemUpdate()); err != nil {
		return web.Fail(err)
	}
	if config.From(r).App.Env == config.Local {
		return web.JSON(map[string]any{
			"message": "Auto-update is disabled in the local development environment.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	res, err := services.From(r).Updater.Apply(r)
	if err != nil {
		return web.JSON(map[string]any{
			"message": err.Error(),
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	if res.ProcessManager == updater.ProcessManagerSystemd {
		_, _ = queuestatus.SignalRestart(r)
	}

	activitylog.Record(r, activitylog.Entry{
		LogName:     "system",
		Event:       "updated_binary",
		Description: fmt.Sprintf("Updated application from %s to %s", res.FromVersion, res.ToVersion),
		Properties: map[string]any{
			"from_version": res.FromVersion,
			"to_version":   res.ToVersion,
		},
	})

	return web.JSON(res)
}
