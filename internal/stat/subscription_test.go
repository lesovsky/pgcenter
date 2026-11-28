package stat

import (
	"database/sql"
	"fmt"
	"regexp"
	"testing"

	"github.com/lesovsky/pgcenter/internal/query"
	"github.com/lesovsky/pgcenter/internal/view"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAcceptanceSubscriptionSortFilter(t *testing.T) {
	views := view.New()
	require.NoError(t, views.Configure(query.NewOptions(query.PostgresV15, "f", "off", 256, "public")))
	screen := views["subscription"]
	secondary := secondarySort{
		enabled: screen.OrderSecondaryEnabled,
		key:     screen.OrderSecondaryKey,
		desc:    screen.OrderSecondaryDesc,
	}
	require.True(t, secondary.enabled)
	assert.Equal(t, 0, secondary.key)
	assert.False(t, secondary.desc)

	t.Run("equal deltas use subname ascending", func(t *testing.T) {
		prev := newSubscriptionResult(
			subscriptionRow("zeta", "1", "90", "7"),
			subscriptionRow("alpha", "2", "45", "3"),
		)
		curr := newSubscriptionResult(
			subscriptionRow("zeta", "1", "100", "10"),
			subscriptionRow("alpha", "2", "55", "7"),
		)

		got, err := calculateDelta(curr, prev, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey, secondary)
		require.NoError(t, err)
		assert.Equal(t, []string{"alpha", "zeta"}, subscriptionNames(got))
		assert.Equal(t, "10", got.Values[0][2].String)
		assert.Equal(t, "10", got.Values[1][2].String)
		assert.Equal(t, "4", got.Values[0][3].String)
		assert.Equal(t, "3", got.Values[1][3].String)

		screen.Filters[0] = regexp.MustCompile(`^alpha$`)
		var filtered []string
		for _, row := range got.Values {
			if screen.Filters[0].MatchString(row[0].String) {
				filtered = append(filtered, row[0].String)
			}
		}
		assert.Equal(t, []string{"alpha"}, filtered)
	})

	t.Run("unequal deltas keep apply errors descending", func(t *testing.T) {
		prev := newSubscriptionResult(
			subscriptionRow("zeta", "1", "90", "0"),
			subscriptionRow("alpha", "2", "45", "0"),
		)
		curr := newSubscriptionResult(
			subscriptionRow("zeta", "1", "110", "0"),
			subscriptionRow("alpha", "2", "55", "0"),
		)

		got, err := calculateDelta(curr, prev, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey, secondary)
		require.NoError(t, err)
		assert.Equal(t, []string{"zeta", "alpha"}, subscriptionNames(got))
	})

	t.Run("raw frame uses primary and secondary order", func(t *testing.T) {
		curr := newSubscriptionResult(
			subscriptionRow("zeta", "1", "100", "0"),
			subscriptionRow("alpha", "2", "100", "0"),
			subscriptionRow("beta", "3", "120", "0"),
		)

		got, err := calculateDelta(curr, PGresult{}, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey, secondary)
		require.NoError(t, err)
		assert.Equal(t, []string{"beta", "alpha", "zeta"}, subscriptionNames(got))
		assert.Equal(t, "120", got.Values[0][2].String)
	})

	t.Run("rename retains subid history", func(t *testing.T) {
		prev := newSubscriptionResult(subscriptionRow("before", "42", "90", "4"))
		curr := newSubscriptionResult(subscriptionRow("after", "42", "100", "9"))

		got, err := calculateDelta(curr, prev, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey, secondary)
		require.NoError(t, err)
		require.Equal(t, 1, got.Nrows)
		assert.Equal(t, "after", got.Values[0][0].String)
		assert.Equal(t, "10", got.Values[0][2].String)
		assert.Equal(t, "5", got.Values[0][3].String)
	})

	t.Run("secondary disabled preserves stable primary ties", func(t *testing.T) {
		prev := newSubscriptionResult(
			subscriptionRow("zeta", "1", "90", "0"),
			subscriptionRow("alpha", "2", "45", "0"),
		)
		curr := newSubscriptionResult(
			subscriptionRow("zeta", "1", "100", "0"),
			subscriptionRow("alpha", "2", "55", "0"),
		)

		got, err := calculateDelta(curr, prev, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey)
		require.NoError(t, err)
		assert.Equal(t, []string{"zeta", "alpha"}, subscriptionNames(got))
	})
}

func TestSubscriptionAllLayoutDeltas(t *testing.T) {
	testcases := []struct {
		version int
		cols    []string
	}{
		{
			version: query.PostgresV15,
			cols:    []string{"subname", "subid", "apply_errors", "sync_table_errors", "stats_age"},
		},
		{
			version: query.PostgresV18,
			cols: []string{
				"subname", "subid", "apply_errors", "sync_table_errors", "insert_exists",
				"update_origin_differs", "update_exists", "update_missing", "delete_origin_differs",
				"delete_missing", "multiple_unique_conflicts", "stats_age",
			},
		},
		{
			version: query.PostgresV19,
			cols: []string{
				"subname", "subid", "apply_errors", "sync_table_errors", "sync_seq_errors", "insert_exists",
				"update_origin_differs", "update_exists", "update_missing", "delete_origin_differs",
				"delete_missing", "multiple_unique_conflicts", "update_deleted", "stats_age",
			},
		},
	}

	for _, tc := range testcases {
		t.Run(fmt.Sprintf("PG%d", tc.version/10000), func(t *testing.T) {
			views := view.New()
			require.NoError(t, views.Configure(query.NewOptions(tc.version, "f", "off", 256, "public")))
			screen := views["subscription"]
			require.Len(t, tc.cols, screen.Ncols)
			prev := subscriptionLayoutResult(tc.cols, screen.DiffIntvl, 0)
			curr := subscriptionLayoutResult(tc.cols, screen.DiffIntvl, 1)

			got, err := calculateDelta(curr, prev, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey, secondarySort{
				enabled: screen.OrderSecondaryEnabled,
				key:     screen.OrderSecondaryKey,
				desc:    screen.OrderSecondaryDesc,
			})
			require.NoError(t, err)
			require.Equal(t, 1, got.Nrows)
			for column := screen.DiffIntvl[0]; column <= screen.DiffIntvl[1]; column++ {
				assert.Equal(t, fmt.Sprint(column), got.Values[0][column].String, "counter %s", got.Cols[column])
			}
			assert.False(t, got.Values[0][len(tc.cols)-1].Valid)
		})
	}
}

func subscriptionLayoutResult(cols []string, diff [2]int, delta int) PGresult {
	row := make([]sql.NullString, len(cols))
	row[0] = sql.NullString{String: "alpha", Valid: true}
	row[1] = sql.NullString{String: "42", Valid: true}
	for column := 2; column < len(cols)-1; column++ {
		value := column * 10
		if column >= diff[0] && column <= diff[1] {
			value += column * delta
		}
		row[column] = sql.NullString{String: fmt.Sprint(value), Valid: true}
	}
	return PGresult{Valid: true, Ncols: len(cols), Nrows: 1, Cols: cols, Values: [][]sql.NullString{row}}
}

func subscriptionRow(name, id, applyErrors, syncErrors string) []sql.NullString {
	return []sql.NullString{
		{String: name, Valid: true},
		{String: id, Valid: true},
		{String: applyErrors, Valid: true},
		{String: syncErrors, Valid: true},
		{String: "", Valid: false},
	}
}

func newSubscriptionResult(rows ...[]sql.NullString) PGresult {
	return PGresult{
		Valid:  true,
		Ncols:  5,
		Nrows:  len(rows),
		Cols:   []string{"subname", "subid", "apply_errors", "sync_table_errors", "stats_age"},
		Values: rows,
	}
}

func subscriptionNames(result PGresult) []string {
	names := make([]string, len(result.Values))
	for i, row := range result.Values {
		names[i] = row[0].String
	}
	return names
}
