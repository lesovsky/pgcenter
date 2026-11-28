package query_test

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/lesovsky/pgcenter/internal/postgres"
	"github.com/lesovsky/pgcenter/internal/query"
	"github.com/lesovsky/pgcenter/internal/stat"
	"github.com/lesovsky/pgcenter/internal/view"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	subscriptionFixtureA        = "pgcenter_019_sub_a"
	subscriptionFixtureARenamed = "pgcenter_019_sub_a_renamed"
	subscriptionFixtureB        = "pgcenter_019_sub_b"
	subscriptionFixtureRole     = "pgcenter_019_subscription_plain"
)

func TestAcceptanceSubscriptionStats(t *testing.T) {
	testcases := []struct {
		version int
		cols    []string
		diff    [2]int
	}{
		{
			version: query.PostgresV15,
			cols:    []string{"subname", "subid", "apply_errors", "sync_table_errors", "stats_age"},
			diff:    [2]int{2, 3},
		},
		{
			version: query.PostgresV16,
			cols:    []string{"subname", "subid", "apply_errors", "sync_table_errors", "stats_age"},
			diff:    [2]int{2, 3},
		},
		{
			version: query.PostgresV17,
			cols:    []string{"subname", "subid", "apply_errors", "sync_table_errors", "stats_age"},
			diff:    [2]int{2, 3},
		},
		{
			version: query.PostgresV18,
			cols: []string{
				"subname", "subid", "apply_errors", "sync_table_errors", "insert_exists",
				"update_origin_differs", "update_exists", "update_missing", "delete_origin_differs",
				"delete_missing", "multiple_unique_conflicts", "stats_age",
			},
			diff: [2]int{2, 10},
		},
		{
			version: query.PostgresV19,
			cols: []string{
				"subname", "subid", "apply_errors", "sync_table_errors", "sync_seq_errors", "insert_exists",
				"update_origin_differs", "update_exists", "update_missing", "delete_origin_differs",
				"delete_missing", "multiple_unique_conflicts", "update_deleted", "stats_age",
			},
			diff: [2]int{2, 12},
		},
	}

	for _, tc := range testcases {
		t.Run(fmt.Sprintf("PG%d", tc.version/10000), func(t *testing.T) {
			conn, err := postgres.NewTestConnectVersion(tc.version)
			if err != nil {
				t.Skipf("postgres %d not available in test environment", tc.version)
			}

			createdA := false
			createdB := false
			currentAName := subscriptionFixtureA
			defer func() {
				_, err := conn.Exec("RESET ROLE")
				assert.NoError(t, err)
				if createdB {
					_, err = conn.Exec("DROP SUBSCRIPTION " + subscriptionFixtureB)
					assert.NoError(t, err)
				}
				if createdA {
					_, err = conn.Exec("DROP SUBSCRIPTION " + currentAName)
					assert.NoError(t, err)
				}
				conn.Close()
			}()

			var collisions int
			require.NoError(t, conn.QueryRow(
				"SELECT count(*) FROM pg_subscription WHERE subname IN ("+
					"'pgcenter_019_sub_a', 'pgcenter_019_sub_a_renamed', 'pgcenter_019_sub_b')",
			).Scan(&collisions))
			require.Zero(t, collisions, "feature-owned subscription fixture names must be unused")

			conninfo := fmt.Sprintf(
				"host=127.0.0.1 port=%d dbname=pgcenter_fixtures user=postgres connect_timeout=1",
				21900+tc.version/10000,
			)
			_, err = conn.Exec(fmt.Sprintf(
				"CREATE SUBSCRIPTION %s CONNECTION '%s' PUBLICATION pgcenter_019_pub WITH (connect=false, slot_name=NONE)",
				subscriptionFixtureA, conninfo,
			))
			require.NoError(t, err)
			createdA = true
			_, err = conn.Exec(fmt.Sprintf(
				"CREATE SUBSCRIPTION %s CONNECTION '%s' PUBLICATION pgcenter_019_pub WITH (connect=false, slot_name=NONE)",
				subscriptionFixtureB, conninfo,
			))
			require.NoError(t, err)
			createdB = true

			views := view.New()
			require.NoError(t, views.Configure(query.NewOptions(tc.version, "f", "off", 256, "public")))
			screen, ok := views["subscription"]
			require.True(t, ok)
			assert.Equal(t, tc.cols, screenCols(t, conn, screen.Query))
			assert.Equal(t, len(tc.cols), screen.Ncols)
			assert.Equal(t, tc.diff, screen.DiffIntvl)
			assert.Equal(t, 1, screen.UniqueKey)
			assert.Equal(t, 2, screen.OrderKey)
			assert.True(t, screen.OrderDesc)
			assert.False(t, screen.VersionOK(query.PostgresV14))

			first, err := stat.NewPGresultQuery(conn, screen.Query)
			require.NoError(t, err)
			assert.Equal(t, tc.cols, first.Cols)
			firstFixture := selectSubscriptionFixtures(first, subscriptionFixtureA, subscriptionFixtureB)
			require.Equal(t, 2, firstFixture.Nrows, "zero-activity subscriptions must remain visible")
			assertSubscriptionZeroActivity(t, firstFixture, tc.diff)

			var oidBefore string
			require.NoError(t, conn.QueryRow(
				"SELECT oid::text FROM pg_subscription WHERE subname = $1", subscriptionFixtureA,
			).Scan(&oidBefore))
			_, err = conn.Exec("ALTER SUBSCRIPTION " + subscriptionFixtureA + " RENAME TO " + subscriptionFixtureARenamed)
			require.NoError(t, err)
			currentAName = subscriptionFixtureARenamed
			var oidAfter string
			require.NoError(t, conn.QueryRow(
				"SELECT oid::text FROM pg_subscription WHERE subname = $1", subscriptionFixtureARenamed,
			).Scan(&oidAfter))
			assert.Equal(t, oidBefore, oidAfter)

			second, err := stat.NewPGresultQuery(conn, screen.Query)
			require.NoError(t, err)
			secondFixture := selectSubscriptionFixtures(second, subscriptionFixtureARenamed, subscriptionFixtureB)
			require.Equal(t, 2, secondFixture.Nrows)
			delta, err := stat.Compare(secondFixture, firstFixture, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey)
			require.NoError(t, err)
			assertSubscriptionZeroActivity(t, delta, tc.diff)
			renamedRow := subscriptionFixtureRow(t, delta, subscriptionFixtureARenamed)
			assert.Equal(t, oidBefore, renamedRow[1].String, "rename must retain subid history")

			require.NoError(t, postgres.SetupTestRole(conn, subscriptionFixtureRole, false))
			var currentUser string
			var isSuper bool
			var hasMonitor bool
			require.NoError(t, conn.QueryRow(
				"SELECT current_user::text, "+
					"(SELECT rolsuper FROM pg_roles WHERE rolname = current_user), "+
					"pg_has_role(current_user, 'pg_monitor', 'MEMBER')",
			).Scan(&currentUser, &isSuper, &hasMonitor))
			require.Equal(t, subscriptionFixtureRole, currentUser)
			require.False(t, isSuper)
			require.False(t, hasMonitor)

			ordinary, err := stat.NewPGresultQuery(conn, screen.Query)
			require.NoError(t, err, "ordinary role without pg_monitor must execute subscription query")
			assert.Equal(t, tc.cols, ordinary.Cols)
			ordinaryFixture := selectSubscriptionFixtures(ordinary, subscriptionFixtureARenamed, subscriptionFixtureB)
			assert.Equal(t, 2, ordinaryFixture.Nrows)
		})
	}
}

func screenCols(t *testing.T, conn *postgres.DB, queryText string) []string {
	t.Helper()
	rows, err := conn.Query(queryText)
	require.NoError(t, err)
	defer rows.Close()
	descriptions := rows.FieldDescriptions()
	cols := make([]string, len(descriptions))
	for i, description := range descriptions {
		cols[i] = string(description.Name)
	}
	return cols
}

func selectSubscriptionFixtures(result stat.PGresult, names ...string) stat.PGresult {
	selected := stat.PGresult{
		Valid: true,
		Ncols: result.Ncols,
		Cols:  append([]string(nil), result.Cols...),
	}
	for _, row := range result.Values {
		for _, name := range names {
			if row[0].String == name {
				selected.Values = append(selected.Values, row)
				break
			}
		}
	}
	selected.Nrows = len(selected.Values)
	return selected
}

func subscriptionFixtureRow(t *testing.T, result stat.PGresult, name string) []sql.NullString {
	t.Helper()
	for _, row := range result.Values {
		if row[0].String == name {
			return row
		}
	}
	require.FailNow(t, "subscription fixture row not found", name)
	return nil
}

func assertSubscriptionZeroActivity(t *testing.T, result stat.PGresult, diff [2]int) {
	t.Helper()
	for _, row := range result.Values {
		for column := diff[0]; column <= diff[1]; column++ {
			assert.Equal(t, "0", row[column].String, "subscription %s counter %s", row[0].String, result.Cols[column])
		}
		assert.False(t, row[len(row)-1].Valid, "fresh subscription stats_reset must remain NULL")
	}
}
