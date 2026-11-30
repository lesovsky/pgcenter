package query

// PgStatRecoveryPG19 defines the ten-column recovery snapshot for PostgreSQL 19.
const PgStatRecoveryPG19 = "SELECT 'Recovery' AS source, " +
	"pause_state AS pause_state, " +
	"promote_triggered::text AS promote_triggered, " +
	"last_replayed_read_lsn AS replayed_read, " +
	"last_replayed_end_lsn AS replayed_end, " +
	"last_replayed_tli AS replayed_tli, " +
	"replay_end_lsn AS replay_end, " +
	"replay_end_tli AS replay_end_tli, " +
	"date_trunc('seconds', now() - recovery_last_xact_time)::text AS last_xact_age, " +
	"date_trunc('seconds', now() - current_chunk_start_time)::text AS chunk_age " +
	"FROM pg_stat_recovery"

// SelectStatRecoveryQuery returns the recovery query, column count and no-diff interval.
func SelectStatRecoveryQuery(_ int) (string, int, [2]int) {
	return PgStatRecoveryPG19, 10, [2]int{0, 0}
}
