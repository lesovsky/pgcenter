package query

const (
	// PgStatSubscriptionStatsPG15 defines subscription statistics for PostgreSQL 15-17.
	PgStatSubscriptionStatsPG15 = "SELECT subname AS subname, " +
		"subid AS subid, " +
		"apply_error_count AS apply_errors, " +
		"sync_error_count AS sync_table_errors, " +
		"date_trunc('seconds', now() - stats_reset)::text AS stats_age " +
		"FROM pg_stat_subscription_stats " +
		"ORDER BY apply_error_count DESC, subname ASC"

	// PgStatSubscriptionStatsPG18 defines subscription statistics for PostgreSQL 18.
	PgStatSubscriptionStatsPG18 = "SELECT subname AS subname, " +
		"subid AS subid, " +
		"apply_error_count AS apply_errors, " +
		"sync_error_count AS sync_table_errors, " +
		"confl_insert_exists AS insert_exists, " +
		"confl_update_origin_differs AS update_origin_differs, " +
		"confl_update_exists AS update_exists, " +
		"confl_update_missing AS update_missing, " +
		"confl_delete_origin_differs AS delete_origin_differs, " +
		"confl_delete_missing AS delete_missing, " +
		"confl_multiple_unique_conflicts AS multiple_unique_conflicts, " +
		"date_trunc('seconds', now() - stats_reset)::text AS stats_age " +
		"FROM pg_stat_subscription_stats " +
		"ORDER BY apply_error_count DESC, subname ASC"

	// PgStatSubscriptionStatsPG19 defines subscription statistics for PostgreSQL 19.
	PgStatSubscriptionStatsPG19 = "SELECT subname AS subname, " +
		"subid AS subid, " +
		"apply_error_count AS apply_errors, " +
		"sync_table_error_count AS sync_table_errors, " +
		"sync_seq_error_count AS sync_seq_errors, " +
		"confl_insert_exists AS insert_exists, " +
		"confl_update_origin_differs AS update_origin_differs, " +
		"confl_update_exists AS update_exists, " +
		"confl_update_missing AS update_missing, " +
		"confl_delete_origin_differs AS delete_origin_differs, " +
		"confl_delete_missing AS delete_missing, " +
		"confl_multiple_unique_conflicts AS multiple_unique_conflicts, " +
		"confl_update_deleted AS update_deleted, " +
		"date_trunc('seconds', now() - stats_reset)::text AS stats_age " +
		"FROM pg_stat_subscription_stats " +
		"ORDER BY apply_error_count DESC, subname ASC"
)

// SelectStatSubscriptionStatsQuery returns the query, column count and diff interval for subscription statistics.
func SelectStatSubscriptionStatsQuery(version int) (string, int, [2]int) {
	switch {
	case version >= PostgresV19:
		return PgStatSubscriptionStatsPG19, 14, [2]int{2, 12}
	case version >= PostgresV18:
		return PgStatSubscriptionStatsPG18, 12, [2]int{2, 10}
	default:
		return PgStatSubscriptionStatsPG15, 5, [2]int{2, 3}
	}
}
