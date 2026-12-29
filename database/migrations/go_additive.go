package migrations

import (
	"context"

	"go.laravel.com/schema"
	"go.laravel.com/workflow"
)

func createWorkflowTables(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "workflow_runs"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return workflow.CreateTables(ctx)
}

// createGoRuntimeTables creates isolated go_* tables matching go.laravel.com v0.4.0's
// TIMESTAMP-based cache, session, and queue schemas so both PHP and Go can share the
// exact same MySQL database without colliding with PHP's INT unix-timestamp tables.
func createGoRuntimeTables(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "go_cache"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "go_cache", func(table *schema.Blueprint) {
			table.String("key").Primary()
			table.MediumText("value")
			table.Timestamp("expiration").Index()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "go_cache_locks"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "go_cache_locks", func(table *schema.Blueprint) {
			table.String("key").Primary()
			table.String("owner")
			table.Timestamp("expiration").Index()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "go_sessions"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "go_sessions", func(table *schema.Blueprint) {
			table.String("id").Primary()
			table.ForeignID("user_id").Nullable().Index()
			table.String("ip_address").Length(45).Nullable()
			table.Text("user_agent").Nullable()
			table.LongText("payload")
			table.Timestamp("last_activity").Index()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "go_jobs"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "go_jobs", func(table *schema.Blueprint) {
			table.ID()
			table.String("queue")
			table.LongText("payload")
			table.Integer("attempts").Default(0)
			table.Timestamp("reserved_at").Nullable()
			table.Timestamp("available_at")
			table.Timestamp("created_at")

			table.Index("queue", "id")
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "go_failed_jobs"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "go_failed_jobs", func(table *schema.Blueprint) {
			table.ID()
			table.String("job_id").Length(36).Unique()
			table.String("connection")
			table.String("queue")
			table.LongText("payload")
			table.LongText("error")
			table.Timestamp("failed_at")

			table.Index("connection", "queue", "failed_at")
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "go_job_batches"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "go_job_batches", func(table *schema.Blueprint) {
			table.String("id").Length(36).Primary()
			table.String("name").Nullable()
			table.Integer("total_jobs")
			table.Integer("pending_jobs")
			table.Integer("failed_jobs")
			table.LongText("options")
			table.Timestamp("created_at")
			table.Timestamp("cancelled_at").Nullable()
			table.Timestamp("finished_at").Nullable()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "go_job_batch_jobs"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "go_job_batch_jobs", func(table *schema.Blueprint) {
			table.String("batch_id").Length(36)
			table.String("job_id").Length(36)
			table.String("status").Length(16)
			table.Primary("batch_id", "job_id")
		}); err != nil {
			return err
		}
	}

	return nil
}

func addRILTColumnsToUsersTable(ctx context.Context) error {
	if has, err := schema.HasColumn(ctx, "users", "settings"); err != nil {
		return err
	} else if !has {
		if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
			table.JSON("settings").Nullable()
		}); err != nil {
			return err
		}
	}

	if has, err := schema.HasColumn(ctx, "users", "two_factor_secret"); err != nil {
		return err
	} else if !has {
		if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
			table.Text("two_factor_secret").Nullable()
		}); err != nil {
			return err
		}
	}

	if has, err := schema.HasColumn(ctx, "users", "two_factor_recovery_codes"); err != nil {
		return err
	} else if !has {
		if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
			table.Text("two_factor_recovery_codes").Nullable()
		}); err != nil {
			return err
		}
	}

	if has, err := schema.HasColumn(ctx, "users", "two_factor_confirmed_at"); err != nil {
		return err
	} else if !has {
		if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
			table.Timestamp("two_factor_confirmed_at").Nullable()
		}); err != nil {
			return err
		}
	}

	return nil
}

func createMenuItemsTables(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "menu_items"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "menu_items", func(table *schema.Blueprint) {
			table.ID()
			table.String("name").Length(100)
			table.String("grouping").Nullable()
			table.String("type").Length(20).Nullable()
			table.String("link").Length(255).Nullable()
			table.BigInteger("parent_id").Unsigned().Nullable().Index()
			table.Integer("lft").Unsigned().Nullable()
			table.Integer("rgt").Unsigned().Nullable()
			table.Integer("depth").Unsigned().Nullable()
			table.String("icon").Nullable()
			table.Boolean("admin_route").Default(false)
			table.Timestamps()
			table.SoftDeletes()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "menu_item_role"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "menu_item_role", func(table *schema.Blueprint) {
			table.ForeignID("menu_item_id")
			table.ForeignID("role_id")

			table.Primary("menu_item_id", "role_id")
			table.Foreign("menu_item_id").References("menu_items").CascadeOnDelete()
			table.Foreign("role_id").References("roles").CascadeOnDelete()
		}); err != nil {
			return err
		}
	}

	return nil
}

func createSettingsAndDestinationsTables(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "settings"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "settings", func(table *schema.Blueprint) {
			table.ID()
			table.String("key").Unique()
			table.String("name")
			table.String("description").Nullable()
			table.Text("value").Nullable()
			table.Text("field")
			table.Boolean("is_active").Default(true)
			table.Boolean("is_open").Default(false)
			table.Timestamps()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "backup_destinations"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "backup_destinations", func(table *schema.Blueprint) {
			table.String("id").Length(26).Primary()
			table.String("name")
			table.String("driver").Length(20)
			table.String("disk").Length(100).Unique()
			table.String("path").Default("database-backups")
			table.Boolean("is_active").Default(true)
			table.JSON("config").Nullable()
			table.LongText("encrypted_secrets").Nullable()
			table.Timestamps()
		}); err != nil {
			return err
		}
	}

	return nil
}

func createPasswordlessAndPasskeysTables(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "login_tokens"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "login_tokens", func(table *schema.Blueprint) {
			table.String("id").Length(26).Primary()
			table.ForeignID("user_id")
			table.String("email")
			table.String("token_hash").Length(64).Unique()
			table.Integer("attempts").Default(0)
			table.Timestamp("expires_at")
			table.Timestamp("used_at").Nullable()
			table.Timestamp("created_at")

			table.Index("user_id")
			table.Index("email")
			table.Index("expires_at")
			table.Foreign("user_id").References("users").CascadeOnDelete()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "passkeys"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "passkeys", func(table *schema.Blueprint) {
			table.String("id").Length(26).Primary()
			table.ForeignID("user_id")
			table.String("name").Length(120)
			table.String("credential_id").Length(255).Unique()
			table.LongText("data")
			table.Boolean("backup_eligible").Default(false)
			table.Boolean("backup_state").Default(false)
			table.Timestamp("last_used_at").Nullable()
			table.Timestamps()

			table.Index("user_id")
			table.Foreign("user_id").References("users").CascadeOnDelete()
		}); err != nil {
			return err
		}
	}

	return nil
}

func createActivityLogAndUserLastLogin(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "activity_log"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "activity_log", func(table *schema.Blueprint) {
			table.ID()
			table.String("log_name").Length(100).Nullable().Index()
			table.Text("description")
			table.String("event").Length(64).Nullable().Index()
			table.String("subject_type").Length(120).Nullable()
			table.String("subject_id").Length(36).Nullable()
			table.String("causer_type").Length(120).Nullable()
			table.String("causer_id").Length(36).Nullable()
			table.String("ip").Length(45).Nullable()
			table.JSON("browser_detail").Nullable()
			table.JSON("properties").Nullable()
			table.String("batch_uuid").Length(36).Nullable().Index()
			table.Timestamps()

			table.Index("subject_type", "subject_id")
			table.Index("causer_type", "causer_id")
			table.Index("created_at")
		}); err != nil {
			return err
		}
	}

	if has, err := schema.HasColumn(ctx, "users", "last_login_at"); err != nil {
		return err
	} else if !has {
		if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
			table.Timestamp("last_login_at").Nullable().Index()
		}); err != nil {
			return err
		}
	}

	if has, err := schema.HasColumn(ctx, "users", "last_active_at"); err != nil {
		return err
	} else if !has {
		if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
			table.Timestamp("last_active_at").Nullable().Index()
		}); err != nil {
			return err
		}
	}

	return nil
}
