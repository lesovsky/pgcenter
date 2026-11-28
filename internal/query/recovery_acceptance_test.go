package query_test

import (
	"database/sql"
	"testing"

	"github.com/lesovsky/pgcenter/internal/postgres"
	"github.com/lesovsky/pgcenter/internal/query"
	"github.com/lesovsky/pgcenter/internal/stat"
	"github.com/lesovsky/pgcenter/internal/view"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var acceptanceRecoveryColumns = []string{
	"source", "pause_state", "promote_triggered", "replayed_read", "replayed_end",
	"replayed_tli", "replay_end", "replay_end_tli", "last_xact_age", "chunk_age",
}

func TestAcceptanceRecoveryQuery(t *testing.T) {
	views := view.New()
	require.NoError(t, views.Configure(query.NewOptions(query.PostgresV19, "f", "off", 256, "public")))
	screen, ok := views["recovery"]
	require.True(t, ok)
	assert.Equal(t, acceptanceRecoveryColumns, recoveryScreenColumns(t, screen.Query))
	assert.Equal(t, 10, screen.Ncols)
	assert.Equal(t, [2]int{0, 0}, screen.DiffIntvl)
	assert.Equal(t, 0, screen.UniqueKey)

	t.Run("pg19_primary_is_empty_without_error", func(t *testing.T) {
		conn, err := postgres.NewTestConnectVersion(query.PostgresV19)
		if err != nil {
			t.Skipf("postgres 19 not available in test environment: %v", err)
		}
		defer conn.Close()

		result, err := stat.NewPGresultQuery(conn, screen.Query)
		require.NoError(t, err)
		assert.True(t, result.Valid)
		assert.Equal(t, acceptanceRecoveryColumns, result.Cols)
		assert.Equal(t, 10, result.Ncols)
		assert.Zero(t, result.Nrows)
		assert.Empty(t, result.Values)
	})

	t.Run("no_diff_preserves_nullable_fields", func(t *testing.T) {
		current := acceptanceRecoveryResult("paused", "true", false)
		previous := acceptanceRecoveryResult("not paused", "false", true)
		got, err := stat.Compare(current, previous, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey)
		require.NoError(t, err, "nullable recovery fields must never enter delta parsing")
		assert.Equal(t, current, got)
		for column := 3; column <= 9; column++ {
			assert.False(t, got.Values[0][column].Valid, "column %s must preserve NULL", got.Cols[column])
			assert.Empty(t, got.Values[0][column].String)
		}
	})
}

func recoveryScreenColumns(t *testing.T, queryText string) []string {
	t.Helper()
	conn, err := postgres.NewTestConnectVersion(query.PostgresV19)
	if err != nil {
		t.Skipf("postgres 19 not available in test environment: %v", err)
	}
	defer conn.Close()
	return screenCols(t, conn, queryText)
}

func acceptanceRecoveryResult(pauseState, promote string, nullableValid bool) stat.PGresult {
	row := []sql.NullString{
		{String: "Recovery", Valid: true},
		{String: pauseState, Valid: true},
		{String: promote, Valid: true},
	}
	for _, value := range []string{"0/100", "0/200", "1", "0/300", "1", "00:00:10", "00:00:20"} {
		if !nullableValid {
			value = ""
		}
		row = append(row, sql.NullString{String: value, Valid: nullableValid})
	}
	return stat.PGresult{
		Values: [][]sql.NullString{row},
		Cols:   append([]string(nil), acceptanceRecoveryColumns...),
		Ncols:  10,
		Nrows:  1,
		Valid:  true,
	}
}
