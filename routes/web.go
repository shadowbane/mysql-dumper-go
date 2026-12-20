package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/adminsettings"
	authhandler "app/handlers/auth"
	"app/handlers/backuplogs"
	"app/handlers/dashboard"
	"app/handlers/datasources"
	"app/handlers/destinations"
	"app/handlers/menuitems"
	"app/handlers/queuemonitor"
	"app/handlers/roles"
	"app/handlers/schedules"
	"app/handlers/settings"
	"app/handlers/users"
)

func Web(route *routing.Router, _ *config.Config) {
	route.Get("/", func(r *web.Request) *web.Response {
		if auth.Check(r) {
			return web.Redirect("/dashboard")
		}
		return web.Redirect("/login")
	})

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(g *routing.Router) {
		g.Get("/login", authhandler.Create).Name("login")
		g.Post("/login", authhandler.RequestToken).Name("login.request")
		g.Post("/login/request-token", authhandler.RequestToken)
		g.Post("/login/resend-token", authhandler.ResendToken).Name("login.resend")
		g.Post("/login/reset-email", authhandler.ResetEmail).Name("login.reset")
		g.Post("/login/verify-token", authhandler.VerifyToken).Name("login.verify")
		g.Post("/login/passkey/options", authhandler.PasskeyLoginOptions).Name("login.passkey.options")
		g.Post("/login/passkey/verify", authhandler.PasskeyLoginVerify).Name("login.passkey.verify")
		g.Get("/two-factor-challenge", authhandler.ShowTwoFactorChallenge).Name("two-factor.login")
		g.Post("/two-factor-challenge", authhandler.VerifyTwoFactor)
	})

	route.Middleware(auth.Authenticate{}).Group(func(g *routing.Router) {

		g.Get("/dashboard", dashboard.Index).Name("dashboard")
		g.Post("/logout", authhandler.Destroy).Name("logout")
		g.Get("/logout", authhandler.Destroy)

		// Account settings & 2FA
		g.Get("/account-settings", func(*web.Request) *web.Response {
			return web.Redirect("/account-settings/profile")
		})
		g.Get("/account-settings/profile", settings.EditProfile).Name("profile.edit")
		g.Patch("/account-settings/profile", settings.UpdateProfile).Name("profile.update")
		g.Put("/account-settings/profile", settings.UpdateProfile)
		g.Delete("/account-settings/profile", settings.DeleteAccount).Name("profile.destroy")

		g.Get("/account-settings/password", settings.EditPassword).Name("user-password.edit")
		g.Put("/account-settings/password", settings.UpdatePassword).Name("user-password.update")
		g.Put("/account-settings/preferences", settings.UpdatePreferences).Name("preferences.update")

		// Passkeys (WebAuthn)
		g.Get("/account-settings/passkeys", settings.ShowPasskeys).Name("passkeys.index")
		g.Post("/account-settings/passkeys/options", settings.PasskeyRegisterOptions).Name("passkeys.options")
		g.Post("/account-settings/passkeys", settings.StorePasskey).Name("passkeys.store")
		g.Patch("/account-settings/passkeys/{passkey}", settings.RenamePasskey).Name("passkeys.update")
		g.Put("/account-settings/passkeys/{passkey}", settings.RenamePasskey)
		g.Delete("/account-settings/passkeys/{passkey}", settings.DestroyPasskey).Name("passkeys.destroy")

		g.Get("/account-settings/two-factor", settings.ShowTwoFactor).Name("two-factor.show")
		g.Post("/user/two-factor-authentication", settings.EnableTwoFactor).Name("two-factor.enable")
		g.Post("/user/confirmed-two-factor-authentication", settings.ConfirmTwoFactor).Name("two-factor.confirm")
		g.Delete("/user/two-factor-authentication", settings.DisableTwoFactor).Name("two-factor.disable")
		g.Get("/user/two-factor-qr-code", settings.TwoFactorQRCode).Name("two-factor.qr-code")
		g.Get("/user/two-factor-secret-key", settings.TwoFactorSecretKey).Name("two-factor.secret-key")
		g.Get("/user/two-factor-recovery-codes", settings.RecoveryCodes).Name("two-factor.recovery-codes")
		g.Post("/user/two-factor-recovery-codes", settings.RegenerateRecoveryCodes).Name("two-factor.regenerate-recovery-codes")

		// Data Sources
		g.Get("/data-sources", datasources.Index).Name("data-sources.index")
		g.Get("/data-sources/create", datasources.Create).Name("data-sources.create")
		g.Post("/data-sources", datasources.Store).Name("data-sources.store")
		g.Post("/data-sources/test-connection", datasources.TestConnectionData).Name("data-sources.test-connection")
		g.Get("/data-sources/{data_source}/edit", datasources.Edit).Name("data-sources.edit")
		g.Put("/data-sources/{data_source}", datasources.Update).Name("data-sources.update")
		g.Patch("/data-sources/{data_source}", datasources.Update)
		g.Delete("/data-sources/{data_source}", datasources.Destroy).Name("data-sources.destroy")
		g.Post("/data-sources/{data_source}/backup", datasources.BackupSingle).Name("data-sources.single-backup")
		g.Post("/data-sources/{data_source}/test-connection", datasources.TestConnection).Name("data-sources.test")

		// Schedules
		g.Get("/schedules", schedules.Index).Name("schedules.index")
		g.Get("/schedules/create", schedules.Create).Name("schedules.create")
		g.Post("/schedules", schedules.Store).Name("schedules.store")
		g.Get("/schedules/{schedule}", schedules.Show).Name("schedules.show")
		g.Get("/schedules/{schedule}/edit", schedules.Edit).Name("schedules.edit")
		g.Put("/schedules/{schedule}", schedules.Update).Name("schedules.update")
		g.Patch("/schedules/{schedule}", schedules.Update)
		g.Delete("/schedules/{schedule}", schedules.Destroy).Name("schedules.destroy")

		// Backup Logs
		g.Get("/backup-logs", backuplogs.Index).Name("backup-logs.index")
		g.Get("/backup-logs/{backup_log}", backuplogs.Show).Name("backup-logs.show")
		g.Post("/backup-logs/{backup_log}/lock", backuplogs.Lock).Name("backup-logs.lock")
		g.Post("/backup-logs/{backup_log}/retry", backuplogs.Retry).Name("backup-logs.retry")
		g.Get("/backup-logs/{backup_log}/files/{file}/download", backuplogs.DownloadFile).Name("backup-logs.files.download")
		g.Delete("/backup-logs/{backup_log}/files/{file}", backuplogs.DeleteFile).Name("backup-logs.files.delete")

		// Users & Impersonation
		g.Get("/user", users.Index).Name("user.index")
		g.Get("/user/create", users.Create).Name("user.create")
		g.Post("/user", users.Store).Name("user.store")
		g.Get("/user/{user}/edit", users.Edit).Name("user.edit")
		g.Put("/user/{user}", users.Update).Name("user.update")
		g.Patch("/user/{user}", users.Update)
		g.Delete("/user/{user}", users.Destroy).Name("user.destroy")
		g.Post("/user/{user}/impersonate", users.Impersonate).Name("user.impersonate")
		g.Post("/stop-impersonating", users.StopImpersonate).Name("user.stop-impersonate")

		// Roles
		g.Get("/role", roles.Index).Name("role.index")
		g.Get("/role/create", roles.Create).Name("role.create")
		g.Post("/role", roles.Store).Name("role.store")
		g.Get("/role/{role}/edit", roles.Edit).Name("role.edit")
		g.Put("/role/{role}", roles.Update).Name("role.update")
		g.Patch("/role/{role}", roles.Update)
		g.Delete("/role/{role}", roles.Destroy).Name("role.destroy")

		// Backup Destinations
		g.Get("/destinations", destinations.Index).Name("destinations.index")
		g.Get("/destinations/create", destinations.Create).Name("destinations.create")
		g.Post("/destinations", destinations.Store).Name("destinations.store")
		g.Post("/destinations/test", destinations.TestConnectionData).Name("destinations.test-data")
		g.Get("/destinations/{destination}/edit", destinations.Edit).Name("destinations.edit")
		g.Put("/destinations/{destination}", destinations.Update).Name("destinations.update")
		g.Patch("/destinations/{destination}", destinations.Update)
		g.Delete("/destinations/{destination}", destinations.Destroy).Name("destinations.destroy")
		g.Post("/destinations/{destination}/toggle", destinations.ToggleActive).Name("destinations.toggle")
		g.Post("/destinations/{destination}/test", destinations.TestConnection).Name("destinations.test")

		// System Settings
		g.Get("/settings", adminsettings.Index).Name("settings.index")
		g.Get("/settings/{setting}/edit", adminsettings.Edit).Name("settings.edit")
		g.Put("/settings/{setting}", adminsettings.Update).Name("settings.update")
		g.Patch("/settings/{setting}", adminsettings.Update)

		// Queue Status & Worker Control
		g.Get("/queue", queuemonitor.Index).Name("queue.index")
		g.Post("/queue/restart", queuemonitor.Restart).Name("queue.restart")
		g.Post("/queue/pause", queuemonitor.Pause).Name("queue.pause")
		g.Post("/queue/resume", queuemonitor.Resume).Name("queue.resume")
		g.Post("/queue/ping", queuemonitor.Ping).Name("queue.ping")
		g.Post("/queue/recover-workflows", queuemonitor.RecoverWorkflows).Name("queue.recover-workflows")
		g.Post("/queue/clear", queuemonitor.ClearQueue).Name("queue.clear")
		g.Post("/queue/failed/retry-all", queuemonitor.RetryAllFailed).Name("queue.failed.retry-all")
		g.Post("/queue/failed/{job}/retry", queuemonitor.RetryFailed).Name("queue.failed.retry")
		g.Delete("/queue/failed/{job}", queuemonitor.ForgetFailed).Name("queue.failed.forget")
		g.Delete("/queue/failed", queuemonitor.FlushFailed).Name("queue.failed.flush")

		// Menu Items & Reorder
		g.Get("/menu-item/reorder", menuitems.Reorder).Name("menu-item.reorder")
		g.Post("/menu-item/reorder", menuitems.SaveReorder).Name("menu-item.save-reorder")
		g.Get("/menu-item", menuitems.Index).Name("menu-item.index")
		g.Get("/menu-item/create", menuitems.Create).Name("menu-item.create")
		g.Post("/menu-item", menuitems.Store).Name("menu-item.store")
		g.Get("/menu-item/{menu_item}/edit", menuitems.Edit).Name("menu-item.edit")
		g.Put("/menu-item/{menu_item}", menuitems.Update).Name("menu-item.update")
		g.Patch("/menu-item/{menu_item}", menuitems.Update)
		g.Delete("/menu-item/{menu_item}", menuitems.Destroy).Name("menu-item.destroy")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
