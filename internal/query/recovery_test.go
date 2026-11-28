package query

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_SelectStatRecoveryQuery(t *testing.T) {
	const wantQuery = "SELECT 'Recovery' AS source, " +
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

	for _, version := range []int{0, PostgresV18, PostgresV19, PostgresV19 + 10000} {
		t.Run(fmt.Sprintf("version/%d", version), func(t *testing.T) {
			gotQuery, gotNcols, gotDiffIntvl := SelectStatRecoveryQuery(version)
			assert.Equal(t, wantQuery, gotQuery)
			assert.Equal(t, PgStatRecoveryPG19, gotQuery)
			assert.Equal(t, 10, gotNcols)
			assert.Equal(t, [2]int{0, 0}, gotDiffIntvl)
		})
	}
	assert.NotContains(t, strings.ToLower(PgStatRecoveryPG19), "coalesce")
}
