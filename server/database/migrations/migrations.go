package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_21_000000_add_admin_to_users_table", Run: addAdminToUsersTable},
	{Name: "2026_12_21_000001_create_user_identities_table", Run: createUserIdentitiesTable},
	{Name: "2026_12_21_000002_create_instance_settings_table", Run: createInstanceSettingsTable},
	{Name: "2026_12_21_000003_create_raw_records_table", Run: createRawRecordsTable},
	{Name: "2026_12_21_000004_create_imports_table", Run: createImportsTable},
	{Name: "2026_12_21_000005_create_raw_files_table", Run: createRawFilesTable},
	{Name: "2026_12_22_000000_create_oauth_tables", Run: createOAuthTables},
	{Name: "2026_12_22_000001_create_connections_table", Run: createConnectionsTable},
	{Name: "2026_12_22_000002_create_app_reports_table", Run: createAppReportsTable},
	{Name: "2026_12_28_000000_add_position_to_imports_table", Run: addPositionToImportsTable},
	{Name: "2026_12_28_000001_clear_raw_connection_errors", Run: clearRawConnectionErrors},
	{Name: "2026_12_29_000000_read_google_health_gaps_again", Run: readGoogleHealthGapsAgain},
	{Name: "2026_12_30_000000_create_measures_tables", Run: createMeasuresTables},
	{Name: "2026_12_30_000001_vacuum_raw_records_sooner", Run: vacuumRawRecordsSooner},
	{Name: "2026_12_31_000000_add_received_at_to_oauth_tokens_table", Run: addReceivedAtToOAuthTokensTable},
	{Name: "2027_01_01_000000_make_import_paths_unique", Run: makeImportPathsUnique},
}
