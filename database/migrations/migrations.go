package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	// Existing PHP Laravel migrations — exact names so they are skipped on a live
	// PHP MySQL database and guarded with schema.HasTable for fresh test databases.
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createPHPJobsTable},
	{Name: "2025_04_15_104009_create_files_table", Run: createFilesTable},
	{Name: "2025_08_12_000000_create_data_sources_table", Run: createDataSourcesTable},
	{Name: "2025_08_12_143048_create_backup_logs_table", Run: createBackupLogsTable},
	{Name: "2025_08_16_135555_create_schedules_table", Run: createSchedulesTable},
	{Name: "2025_08_16_135738_create_schedule_data_sources_table", Run: createScheduleDataSourcesTable},
	{Name: "2025_08_16_135824_add_schedule_id_to_backup_logs_table", Run: addScheduleIDToBackupLogsTable},
	{Name: "2025_08_16_add_file_deleted_at_to_backup_logs_table", Run: addFileDeletedAtToBackupLogsTable},
	{Name: "2025_08_16_create_backup_log_timelines_table", Run: createBackupLogTimelinesTable},
	{Name: "2025_08_24_134605_add_minute_to_schedules_table", Run: addMinuteToSchedulesTable},
	{Name: "2025_08_27_135053_add_lock_to_backup_logs_table", Run: addLockToBackupLogsTable},
	{Name: "2025_10_11_034506_create_roles_table", Run: createRolesTable},
	{Name: "2025_10_11_034534_create_role_user_table", Run: createRoleUserTable},
	{Name: "2025_10_11_034613_create_data_source_user_table", Run: createDataSourceUserTable},

	// Additive migrations for Laravel Go runtime tables, workflows, and full RILT UI.
	// Safe to run on the live PHP MySQL database (zero destructive changes).
	{Name: "2026_12_19_000001_create_workflow_tables", Run: createWorkflowTables},
	{Name: "2026_12_19_000002_create_go_runtime_tables", Run: createGoRuntimeTables},
	{Name: "2026_12_19_000003_add_rilt_columns_to_users_table", Run: addRILTColumnsToUsersTable},
	{Name: "2026_12_19_000004_create_menu_items_tables", Run: createMenuItemsTables},
	{Name: "2026_12_20_000005_create_settings_and_destinations_tables", Run: createSettingsAndDestinationsTables},
	{Name: "2026_12_20_000006_create_passwordless_and_passkeys_tables", Run: createPasswordlessAndPasskeysTables},
	{Name: "2026_12_29_000007_create_activity_log_and_user_last_login", Run: createActivityLogAndUserLastLogin},
}
