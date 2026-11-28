package query

const (
	// PgStatReplicationSlots defines query for replication slots statistics (PG 14-18).
	// It is a hybrid of pg_replication_slots (covers both physical and logical slots, plus retained
	// WAL and safe_wal_size) LEFT JOIN-ed with pg_stat_replication_slots (logical-decoding counters),
	// matched by slot_name. retained WAL is computed via the recovery-aware WAL-function template,
	// and byte columns are converted to KiB. The eight logical-decoding counters (spill/stream/total)
	// are wrapped in coalesce(..., 0): physical slots are absent from pg_stat_replication_slots, so the
	// LEFT JOIN yields NULL there, and these columns sit inside the diffed block - without coalesce a
	// physical row would diff an empty string and abort the sample (diffPair -> ParseInt("")).
	// Column layout (0-based): 0 slot_name, 1 slot_type, 2 active, 3 wal_status, 4 retained,KiB,
	// 5 safe,KiB, 6-13 the eight diffed counters, 14 stats_age.
	PgStatReplicationSlots = "SELECT s.slot_name AS slot_name, " +
		"s.slot_type AS slot_type, " +
		"s.active::text AS active, " +
		"s.wal_status AS wal_status, " +
		`({{.WalFunction1}}({{.WalFunction2}}(), s.restart_lsn) / 1024)::bigint AS "retained,KiB", ` +
		`(s.safe_wal_size / 1024)::bigint AS "safe,KiB", ` +
		"coalesce(ss.spill_txns, 0) AS spill_txns, " +
		"coalesce(ss.spill_count, 0) AS spill_count, " +
		`(coalesce(ss.spill_bytes, 0) / 1024)::bigint AS "spill,KiB", ` +
		"coalesce(ss.stream_txns, 0) AS stream_txns, " +
		"coalesce(ss.stream_count, 0) AS stream_count, " +
		`(coalesce(ss.stream_bytes, 0) / 1024)::bigint AS "stream,KiB", ` +
		"coalesce(ss.total_txns, 0) AS total_txns, " +
		`(coalesce(ss.total_bytes, 0) / 1024)::bigint AS "total,KiB", ` +
		"date_trunc('seconds', now() - ss.stats_reset)::text AS stats_age " +
		"FROM pg_replication_slots s " +
		"LEFT JOIN pg_stat_replication_slots ss ON s.slot_name = ss.slot_name " +
		`ORDER BY "retained,KiB" DESC NULLS LAST`

	// PgStatReplicationSlotsPG19 extends the numeric diff block with memory and slot-sync counters.
	// The trailing age/reason fields stay outside the diff interval and preserve NULLs.
	PgStatReplicationSlotsPG19 = "SELECT s.slot_name AS slot_name, " +
		"s.slot_type AS slot_type, " +
		"s.active::text AS active, " +
		"s.wal_status AS wal_status, " +
		`({{.WalFunction1}}({{.WalFunction2}}(), s.restart_lsn) / 1024)::bigint AS "retained,KiB", ` +
		`(s.safe_wal_size / 1024)::bigint AS "safe,KiB", ` +
		"coalesce(ss.spill_txns, 0) AS spill_txns, " +
		"coalesce(ss.spill_count, 0) AS spill_count, " +
		`(coalesce(ss.spill_bytes, 0) / 1024)::bigint AS "spill,KiB", ` +
		"coalesce(ss.stream_txns, 0) AS stream_txns, " +
		"coalesce(ss.stream_count, 0) AS stream_count, " +
		`(coalesce(ss.stream_bytes, 0) / 1024)::bigint AS "stream,KiB", ` +
		"coalesce(ss.total_txns, 0) AS total_txns, " +
		`(coalesce(ss.total_bytes, 0) / 1024)::bigint AS "total,KiB", ` +
		"coalesce(ss.mem_exceeded_count, 0) AS mem_exceeded, " +
		"coalesce(ss.slotsync_skip_count, 0) AS slotsync_skips, " +
		"date_trunc('seconds', now() - ss.slotsync_last_skip)::text AS skip_age, " +
		"s.slotsync_skip_reason AS skip_reason, " +
		"date_trunc('seconds', now() - ss.stats_reset)::text AS stats_age " +
		"FROM pg_replication_slots s " +
		"LEFT JOIN pg_stat_replication_slots ss ON s.slot_name = ss.slot_name " +
		`ORDER BY "retained,KiB" DESC NULLS LAST`
)

// SelectStatReplicationSlotsQuery returns the query, column count and diff interval for replication
// slots statistics. PG 14-18 retain the legacy 15-column layout; PG 19 adds two counters and three
// trailing snapshot fields, with stats_age remaining last.
func SelectStatReplicationSlotsQuery(version int) (string, int, [2]int) {
	if version >= PostgresV19 {
		return PgStatReplicationSlotsPG19, 19, [2]int{6, 15}
	}
	return PgStatReplicationSlots, 15, [2]int{6, 13}
}
