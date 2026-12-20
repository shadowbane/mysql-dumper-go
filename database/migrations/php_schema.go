package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createUsersTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "users"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
			table.ID()
			table.String("name")
			table.String("email").Unique()
			table.Timestamp("email_verified_at").Nullable()
			table.String("password")
			table.RememberToken()
			table.Timestamps()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "password_reset_tokens"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "password_reset_tokens", func(table *schema.Blueprint) {
			table.String("email").Primary()
			table.String("token")
			table.Timestamp("created_at").Nullable()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "sessions"); err != nil {
		return err
	} else if !exists {
		return schema.Create(ctx, "sessions", func(table *schema.Blueprint) {
			table.String("id").Primary()
			table.ForeignID("user_id").Nullable().Index()
			table.String("ip_address").Length(45).Nullable()
			table.Text("user_agent").Nullable()
			table.LongText("payload")
			table.Integer("last_activity").Index()
		})
	}
	return nil
}

func createCacheTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "cache"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "cache", func(table *schema.Blueprint) {
			table.String("key").Primary()
			table.MediumText("value")
			table.Integer("expiration")
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "cache_locks"); err != nil {
		return err
	} else if !exists {
		return schema.Create(ctx, "cache_locks", func(table *schema.Blueprint) {
			table.String("key").Primary()
			table.String("owner")
			table.Integer("expiration")
		})
	}
	return nil
}

func createPHPJobsTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "jobs"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "jobs", func(table *schema.Blueprint) {
			table.ID()
			table.String("queue").Index()
			table.LongText("payload")
			table.TinyInteger("attempts").Unsigned()
			table.Integer("reserved_at").Unsigned().Nullable()
			table.Integer("available_at").Unsigned()
			table.Integer("created_at").Unsigned()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "job_batches"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "job_batches", func(table *schema.Blueprint) {
			table.String("id").Primary()
			table.String("name")
			table.Integer("total_jobs")
			table.Integer("pending_jobs")
			table.Integer("failed_jobs")
			table.LongText("failed_job_ids")
			table.MediumText("options").Nullable()
			table.Integer("cancelled_at").Nullable()
			table.Integer("created_at")
			table.Integer("finished_at").Nullable()
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "failed_jobs"); err != nil {
		return err
	} else if !exists {
		return schema.Create(ctx, "failed_jobs", func(table *schema.Blueprint) {
			table.ID()
			table.String("uuid").Unique()
			table.Text("connection")
			table.Text("queue")
			table.LongText("payload")
			table.LongText("exception")
			table.Timestamp("failed_at").UseCurrent()
		})
	}
	return nil
}

func createFilesTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "files"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "files", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.String("filename")
		table.String("path")
		table.String("disk")
		table.String("label").Nullable()
		table.String("mime_type").Nullable()
		table.BigInteger("size_bytes").Unsigned()
		table.String("fileable_type").Nullable()
		table.String("fileable_id").Nullable()
		table.Boolean("is_public").Default(false)
		table.String("hash").Nullable()
		table.TimestampsTZ()
		table.SoftDeletesTZ()

		table.Index("fileable_type", "fileable_id")
	})
}

func createDataSourcesTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "data_sources"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "data_sources", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.String("name")
		table.String("host")
		table.Integer("port").Unsigned().Default(3306)
		table.String("database")
		table.String("username")
		table.Text("password")
		table.Boolean("is_active").Default(true)
		table.JSON("skipped_tables").Nullable()
		table.JSON("structure_only").Nullable()
		table.Timestamps()
	})
}

func createBackupLogsTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "backup_logs"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "backup_logs", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.ForeignULID("data_source_id")
		table.Char("status").Length(30)
		table.Char("type").Length(10)
		table.String("disk").Nullable()
		table.String("filename").Nullable()
		table.Text("file_path").Nullable()
		table.BigInteger("file_size").Unsigned().Nullable()
		table.JSON("warnings").Nullable()
		table.JSON("errors").Nullable()
		table.JSON("metadata").Nullable()
		table.Timestamp("started_at").Nullable()
		table.Timestamp("completed_at").Nullable()
		table.Timestamps()

		table.Foreign("data_source_id").References("data_sources").RestrictOnDelete()
		table.Index("data_source_id", "status")
		table.Index("completed_at")
	})
}

func createSchedulesTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "schedules"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "schedules", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.String("name")
		table.Text("description").Nullable()
		table.TinyInteger("hour").Unsigned()
		table.JSON("days_of_week")
		table.Boolean("is_active").Default(true)
		table.Timestamp("last_run_at").Nullable()
		table.Timestamps()

		table.Index("is_active", "hour")
		table.Index("last_run_at")
	})
}

func createScheduleDataSourcesTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "schedule_data_sources"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "schedule_data_sources", func(table *schema.Blueprint) {
		table.ForeignULID("schedule_id")
		table.ForeignULID("data_source_id")
		table.Timestamps()

		table.Primary("schedule_id", "data_source_id")
		table.Foreign("schedule_id").References("schedules").CascadeOnDelete()
		table.Foreign("data_source_id").References("data_sources").CascadeOnDelete()
	})
}

func addScheduleIDToBackupLogsTable(ctx context.Context) error {
	if has, err := schema.HasColumn(ctx, "backup_logs", "schedule_id"); err != nil {
		return err
	} else if has {
		return nil
	}
	return schema.Alter(ctx, "backup_logs", func(table *schema.Blueprint) {
		table.ForeignULID("schedule_id").Nullable()
		table.Foreign("schedule_id").References("schedules").NullOnDelete()
	})
}

func addFileDeletedAtToBackupLogsTable(ctx context.Context) error {
	if has, err := schema.HasColumn(ctx, "backup_logs", "file_deleted_at"); err != nil {
		return err
	} else if has {
		return nil
	}
	return schema.Alter(ctx, "backup_logs", func(table *schema.Blueprint) {
		table.Timestamp("file_deleted_at").Nullable()
	})
}

func createBackupLogTimelinesTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "backup_log_timelines"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "backup_log_timelines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignULID("backup_log_id")
		table.String("status")
		table.JSON("metadata").Nullable()
		table.Timestamps()

		table.Foreign("backup_log_id").References("backup_logs").CascadeOnDelete()
		table.Index("backup_log_id", "created_at")
	})
}

func addMinuteToSchedulesTable(ctx context.Context) error {
	if has, err := schema.HasColumn(ctx, "schedules", "minute"); err != nil {
		return err
	} else if has {
		return nil
	}
	return schema.Alter(ctx, "schedules", func(table *schema.Blueprint) {
		table.TinyInteger("minute").Unsigned().Default(0)
	})
}

func addLockToBackupLogsTable(ctx context.Context) error {
	if has, err := schema.HasColumn(ctx, "backup_logs", "locked"); err != nil {
		return err
	} else if has {
		return nil
	}
	return schema.Alter(ctx, "backup_logs", func(table *schema.Blueprint) {
		table.Boolean("locked").Default(false)
	})
}

func createRolesTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "roles"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "roles", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("slug").Unique()
		table.Text("description").Nullable()
		table.Timestamps()
	})
}

func createRoleUserTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "role_user"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "role_user", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id")
		table.ForeignID("role_id")
		table.Timestamps()

		table.Foreign("user_id").References("users").CascadeOnDelete()
		table.Foreign("role_id").References("roles").CascadeOnDelete()
		table.Unique("user_id", "role_id")
	})
}

func createDataSourceUserTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "data_source_user"); err != nil {
		return err
	} else if exists {
		return nil
	}
	return schema.Create(ctx, "data_source_user", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignULID("data_source_id")
		table.ForeignID("user_id")
		table.Timestamps()

		table.Foreign("data_source_id").References("data_sources").CascadeOnDelete()
		table.Foreign("user_id").References("users").CascadeOnDelete()
		table.Unique("data_source_id", "user_id")
	})
}
