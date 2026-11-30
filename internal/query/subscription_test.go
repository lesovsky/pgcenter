package query

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_SelectStatSubscriptionStatsQuery(t *testing.T) {
	testcases := []struct {
		version       int
		wantQuery     string
		wantNcols     int
		wantDiffIntvl [2]int
	}{
		{version: 140000, wantQuery: PgStatSubscriptionStatsPG15, wantNcols: 5, wantDiffIntvl: [2]int{2, 3}},
		{version: 150000, wantQuery: PgStatSubscriptionStatsPG15, wantNcols: 5, wantDiffIntvl: [2]int{2, 3}},
		{version: 160000, wantQuery: PgStatSubscriptionStatsPG15, wantNcols: 5, wantDiffIntvl: [2]int{2, 3}},
		{version: 170000, wantQuery: PgStatSubscriptionStatsPG15, wantNcols: 5, wantDiffIntvl: [2]int{2, 3}},
		{version: 180000, wantQuery: PgStatSubscriptionStatsPG18, wantNcols: 12, wantDiffIntvl: [2]int{2, 10}},
		{version: 190000, wantQuery: PgStatSubscriptionStatsPG19, wantNcols: 14, wantDiffIntvl: [2]int{2, 12}},
	}

	for _, tc := range testcases {
		t.Run(fmt.Sprintf("version/%d", tc.version), func(t *testing.T) {
			gotQuery, gotNcols, gotDiffIntvl := SelectStatSubscriptionStatsQuery(tc.version)
			assert.Equal(t, tc.wantQuery, gotQuery)
			assert.Equal(t, tc.wantNcols, gotNcols)
			assert.Equal(t, tc.wantDiffIntvl, gotDiffIntvl)
		})
	}

	assert.Contains(t, PgStatSubscriptionStatsPG15, "sync_error_count AS sync_table_errors")
	assert.NotContains(t, PgStatSubscriptionStatsPG15, "confl_")
	assert.Contains(t, PgStatSubscriptionStatsPG18, "sync_error_count AS sync_table_errors")
	assert.Contains(t, PgStatSubscriptionStatsPG18, "confl_insert_exists AS insert_exists")
	assert.NotContains(t, PgStatSubscriptionStatsPG18, "sync_seq_error_count")
	assert.NotContains(t, PgStatSubscriptionStatsPG18, "confl_update_deleted")
	assert.Contains(t, PgStatSubscriptionStatsPG19, "sync_table_error_count AS sync_table_errors")
	assert.Contains(t, PgStatSubscriptionStatsPG19, "sync_seq_error_count AS sync_seq_errors")
	assert.Contains(t, PgStatSubscriptionStatsPG19, "confl_update_deleted AS update_deleted")
	for _, query := range []string{PgStatSubscriptionStatsPG15, PgStatSubscriptionStatsPG18, PgStatSubscriptionStatsPG19} {
		assert.Contains(t, query, "apply_error_count AS apply_errors")
		assert.Contains(t, query, "date_trunc('seconds', now() - stats_reset)::text AS stats_age")
		assert.Contains(t, query, "FROM pg_stat_subscription_stats ORDER BY apply_error_count DESC, subname ASC")
	}
}
