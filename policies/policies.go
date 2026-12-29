package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
	"app/services"
)

func AdminOnly() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok, err := user.CheckAdmin(ctx)
		if err != nil {
			return err
		}
		return auth.Allow(ok)
	}
}

func ManageDataSources() auth.Ability[models.User]  { return AdminOnly() }
func ManageDestinations() auth.Ability[models.User] { return AdminOnly() }
func ManageSchedules() auth.Ability[models.User]    { return AdminOnly() }
func ManageSettings() auth.Ability[models.User]     { return AdminOnly() }
func ManageQueue() auth.Ability[models.User]        { return AdminOnly() }
func ManageUsers() auth.Ability[models.User]        { return AdminOnly() }
func ManageRoles() auth.Ability[models.User]        { return AdminOnly() }
func ManageMenuItems() auth.Ability[models.User]    { return AdminOnly() }
func ViewAuditLogs() auth.Ability[models.User]      { return AdminOnly() }
func ManageSystemUpdate() auth.Ability[models.User] { return AdminOnly() }

func ViewDataSource(dataSourceID string) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok, err := user.HasAccessToDataSource(ctx, dataSourceID)
		if err != nil {
			return err
		}
		return auth.Allow(ok)
	}
}

func ViewBackupLog(log *models.BackupLog) auth.Ability[models.User] {
	return ViewDataSource(log.DataSourceID)
}

func LockBackupLog(log *models.BackupLog) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		isAdmin, err := user.CheckAdmin(ctx)
		if err != nil {
			return err
		}
		if isAdmin {
			return nil
		}
		if !services.From(ctx).ResolveConfig(ctx).Members.CanLock {
			return auth.Deny("You are not allowed to lock backup logs.")
		}
		ok, err := user.HasAccessToDataSource(ctx, log.DataSourceID)
		if err != nil {
			return err
		}
		return auth.Allow(ok)
	}
}

func UnlockBackupLog(log *models.BackupLog) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		isAdmin, err := user.CheckAdmin(ctx)
		if err != nil {
			return err
		}
		if isAdmin {
			return nil
		}
		if !services.From(ctx).ResolveConfig(ctx).Members.CanUnlock {
			return auth.Deny("You are not allowed to unlock backup logs.")
		}
		ok, err := user.HasAccessToDataSource(ctx, log.DataSourceID)
		if err != nil {
			return err
		}
		return auth.Allow(ok)
	}
}

func DeleteBackupLog(_ *models.BackupLog) auth.Ability[models.User] {
	return AdminOnly()
}

func DeleteUser(target *models.User) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if user.ID == target.ID {
			return auth.Deny("You cannot delete your own account.")
		}
		ok, err := user.CheckAdmin(ctx)
		if err != nil {
			return err
		}
		return auth.Allow(ok)
	}
}
