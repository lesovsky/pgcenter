package query

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/lesovsky/pgcenter/internal/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	standbyMonitorRole         = "pgcenter_019_monitor"
	standbyPlainRole           = "pgcenter_019_plain"
	standbyMutationLockID      = int64(19006)
	standbyStateTimeout        = 10 * time.Second
	standbyPauseFailureEnv     = "PGCENTER_019_TEST_PAUSE_FAILURE"
	standbySlotFailureEnv      = "PGCENTER_019_TEST_SLOT_FAILURE"
	standbySlotCollisionEnv    = "PGCENTER_019_TEST_SLOT_COLLISION"
	standbyPauseFailureMarker  = "forced failure after successful pause"
	standbySlotFailureMarker   = "STANDBY_OWNED_SLOT="
	standbySlotCollisionMarker = "refuse to reuse a colliding slot name"
)

func connectStandbyFixture(t *testing.T) *postgres.DB {
	t.Helper()

	conn, err := postgres.NewTestConnectStandby()
	if err != nil {
		t.Skipf("PostgreSQL 19 standby not available in test environment: %v", err)
	}
	t.Cleanup(conn.Close)
	return conn
}

func lockStandbyMutation(t *testing.T, conn *postgres.DB) {
	t.Helper()

	_, err := conn.Exec("SELECT pg_advisory_lock($1)", standbyMutationLockID)
	require.NoError(t, err)
	t.Cleanup(func() {
		var unlocked bool
		err := conn.QueryRow("SELECT pg_advisory_unlock($1)", standbyMutationLockID).Scan(&unlocked)
		assert.NoError(t, err)
		assert.True(t, unlocked, "standby mutation advisory lock must be released")
	})
}

func queryStandbyRows(t *testing.T, conn *postgres.DB, query string, args ...any) [][]any {
	t.Helper()

	rows, err := conn.Query(query, args...)
	require.NoError(t, err)
	defer rows.Close()

	var result [][]any
	for rows.Next() {
		values, err := rows.Values()
		require.NoError(t, err)
		result = append(result, values)
	}
	require.NoError(t, rows.Err())
	return result
}

func waitStandbyPauseState(conn *postgres.DB, want string) error {
	deadline := time.Now().Add(standbyStateTimeout)
	var state string
	for {
		err := conn.QueryRow("SELECT pause_state FROM pg_stat_recovery").Scan(&state)
		if err == nil && state == want {
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("wait for recovery pause state %q: %w", want, err)
			}
			return fmt.Errorf("wait for recovery pause state %q timed out with %q", want, state)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func cleanupStandbyPause(t *testing.T, conn *postgres.DB, pauseAttempted bool) {
	t.Helper()

	_, err := conn.Exec("RESET ROLE")
	assert.NoError(t, err)
	if !pauseAttempted {
		return
	}
	_, err = conn.Exec("SELECT pg_wal_replay_resume()")
	assert.NoError(t, err)
	assert.NoError(t, waitStandbyPauseState(conn, "not paused"))
}

func standbySlotExists(t *testing.T, conn *postgres.DB, slotName string) bool {
	t.Helper()

	var exists bool
	err := conn.QueryRow("SELECT EXISTS (SELECT 1 FROM pg_replication_slots WHERE slot_name = $1)", slotName).Scan(&exists)
	require.NoError(t, err)
	return exists
}

func runStandbyExpectedFailure(t *testing.T, testName, envKey, envValue, marker string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+testName+"$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), envKey+"="+envValue)
	output, err := cmd.CombinedOutput()
	text := string(output)
	require.NoError(t, ctx.Err(), "standby control subprocess exceeded its supervision timeout: %s", text)
	require.Error(t, err, "standby control subprocess must fail after the forced condition: %s", text)
	require.Contains(t, text, marker, "standby control subprocess failed before reaching its forced condition")
	require.NotContains(t, text, "--- SKIP", "standby control subprocess must execute against the live fixture")
	t.Logf("supervised expected-failure control %s passed:\n%s", envKey, text)
	return text
}

func TestStandbyFixtureReady(t *testing.T) {
	conn := connectStandbyFixture(t)
	assert.Equal(t, "127.0.0.1", conn.Config.Config.Host)
	assert.Equal(t, 22919, int(conn.Config.Config.Port))

	var inRecovery bool
	var receivedLSN sql.NullString
	var version int
	err := conn.QueryRow(
		"SELECT pg_is_in_recovery(), pg_last_wal_receive_lsn()::text, current_setting('server_version_num')::int",
	).Scan(&inRecovery, &receivedLSN, &version)
	require.NoError(t, err)
	assert.True(t, inRecovery)
	assert.Equal(t, PostgresV19, version)
	assert.True(t, receivedLSN.Valid)
	assert.NotEmpty(t, receivedLSN.String)

	roleRows := queryStandbyRows(t, conn,
		"SELECT rolname, rolcanlogin::text FROM pg_roles WHERE rolname IN ($1, $2) ORDER BY rolname",
		standbyMonitorRole, standbyPlainRole,
	)
	require.Len(t, roleRows, 2)
	for _, role := range roleRows {
		require.Len(t, role, 2)
		assert.Equal(t, "false", role[1])
	}

	primaryPorts := []struct {
		version int
		port    int
	}{
		{PostgresV14, 21914},
		{PostgresV15, 21915},
		{PostgresV16, 21916},
		{PostgresV17, 21917},
		{PostgresV18, 21918},
		{PostgresV19, 21919},
	}
	for _, endpoint := range primaryPorts {
		primary, err := postgres.NewTestConnectVersion(endpoint.version)
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", primary.Config.Config.Host)
		assert.Equal(t, endpoint.port, int(primary.Config.Config.Port))
		var primaryInRecovery bool
		require.NoError(t, primary.QueryRow("SELECT pg_is_in_recovery()").Scan(&primaryInRecovery))
		assert.False(t, primaryInRecovery)
		primary.Close()
	}
}

func TestPgStatRecoveryStandby(t *testing.T) {
	if os.Getenv(standbyPauseFailureEnv) == "1" {
		testPgStatRecoveryStandby(t, true)
		return
	}

	conn := connectStandbyFixture(t)
	runStandbyExpectedFailure(t, "TestPgStatRecoveryStandby", standbyPauseFailureEnv, "1", standbyPauseFailureMarker)
	require.NoError(t, waitStandbyPauseState(conn, "not paused"), "failure-path pause cleanup must resume the standby")
	testPgStatRecoveryStandby(t, false)
}

func testPgStatRecoveryStandby(t *testing.T, failAfterPause bool) {
	conn := connectStandbyFixture(t)
	lockStandbyMutation(t, conn)

	pauseAttempted := false
	t.Cleanup(func() { cleanupStandbyPause(t, conn, pauseAttempted) })

	var initialState string
	require.NoError(t, conn.QueryRow("SELECT pause_state FROM pg_stat_recovery").Scan(&initialState))
	require.Equal(t, "not paused", initialState, "refuse to mutate an already-paused or transitioning standby")

	primary, err := postgres.NewTestConnectVersion(PostgresV19)
	require.NoError(t, err)
	assert.Empty(t, queryStandbyRows(t, primary, PgStatRecoveryPG19))
	primary.Close()

	_, err = conn.Exec("SET ROLE " + standbyMonitorRole)
	require.NoError(t, err)
	require.True(t, assertRestrictedSession(t, conn, standbyMonitorRole, true))
	monitorRows := queryStandbyRows(t, conn, PgStatRecoveryPG19)
	require.Len(t, monitorRows, 1)
	require.Len(t, monitorRows[0], 10)
	assert.Equal(t, "Recovery", monitorRows[0][0])
	_, err = conn.Exec("RESET ROLE")
	require.NoError(t, err)

	_, err = conn.Exec("SET ROLE " + standbyPlainRole)
	require.NoError(t, err)
	require.True(t, assertRestrictedSession(t, conn, standbyPlainRole, false))
	assert.Empty(t, queryStandbyRows(t, conn, PgStatRecoveryPG19))
	_, err = conn.Exec("RESET ROLE")
	require.NoError(t, err)

	pauseAttempted = true
	_, err = conn.Exec("SELECT pg_wal_replay_pause()")
	require.NoError(t, err)
	require.NoError(t, waitStandbyPauseState(conn, "paused"))
	pausedRows := queryStandbyRows(t, conn, PgStatRecoveryPG19)
	require.Len(t, pausedRows, 1)
	assert.Equal(t, "paused", pausedRows[0][1])
	if failAfterPause {
		t.Fatal(standbyPauseFailureMarker)
	}

	_, err = conn.Exec("SELECT pg_wal_replay_resume()")
	require.NoError(t, err)
	require.NoError(t, waitStandbyPauseState(conn, "not paused"))
	resumedRows := queryStandbyRows(t, conn, PgStatRecoveryPG19)
	require.Len(t, resumedRows, 1)
	assert.Equal(t, "not paused", resumedRows[0][1])
}

func TestReplicationSlotsStandby(t *testing.T) {
	if os.Getenv(standbySlotFailureEnv) == "1" {
		testReplicationSlotsStandby(t, true, "")
		return
	}
	if collision := os.Getenv(standbySlotCollisionEnv); collision != "" {
		testReplicationSlotsStandby(t, false, collision)
		return
	}

	conn := connectStandbyFixture(t)
	output := runStandbyExpectedFailure(t, "TestReplicationSlotsStandby", standbySlotFailureEnv, "1", standbySlotFailureMarker)
	ownedSlot := ""
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, standbySlotFailureMarker) {
			ownedSlot = strings.TrimSpace(strings.TrimPrefix(line, standbySlotFailureMarker))
		}
	}
	require.Regexp(t, `^pgcenter_019_standby_physical_[0-9]+$`, ownedSlot)
	require.False(t, standbySlotExists(t, conn, ownedSlot), "failure-path cleanup must drop the created slot")

	sentinel := fmt.Sprintf("pgcenter_019_standby_sentinel_%d", time.Now().UnixNano())
	_, err := conn.Exec("SELECT pg_create_physical_replication_slot($1, true)", sentinel)
	require.NoError(t, err)
	sentinelOwned := true
	t.Cleanup(func() {
		if sentinelOwned {
			_, err := conn.Exec("SELECT pg_drop_replication_slot($1)", sentinel)
			assert.NoError(t, err)
		}
	})
	var restartBefore string
	require.NoError(t, conn.QueryRow(
		"SELECT restart_lsn::text FROM pg_replication_slots WHERE slot_name = $1", sentinel,
	).Scan(&restartBefore))
	runStandbyExpectedFailure(t, "TestReplicationSlotsStandby", standbySlotCollisionEnv, sentinel, standbySlotCollisionMarker)
	require.True(t, standbySlotExists(t, conn, sentinel), "collision must not drop the unowned sentinel")
	var restartAfter string
	require.NoError(t, conn.QueryRow(
		"SELECT restart_lsn::text FROM pg_replication_slots WHERE slot_name = $1", sentinel,
	).Scan(&restartAfter))
	assert.Equal(t, restartBefore, restartAfter, "collision must not alter the unowned sentinel")
	_, err = conn.Exec("SELECT pg_drop_replication_slot($1)", sentinel)
	require.NoError(t, err)
	sentinelOwned = false
	require.False(t, standbySlotExists(t, conn, sentinel))

	testReplicationSlotsStandby(t, false, "")
}

func testReplicationSlotsStandby(t *testing.T, failAfterCreate bool, collision string) {
	conn := connectStandbyFixture(t)
	lockStandbyMutation(t, conn)

	slotName := collision
	if slotName == "" {
		slotName = fmt.Sprintf("pgcenter_019_standby_physical_%d", time.Now().UnixNano())
	}
	created := false
	t.Cleanup(func() {
		if !created {
			return
		}
		var exists bool
		err := conn.QueryRow("SELECT EXISTS (SELECT 1 FROM pg_replication_slots WHERE slot_name = $1)", slotName).Scan(&exists)
		assert.NoError(t, err)
		if exists {
			_, err = conn.Exec("SELECT pg_drop_replication_slot($1)", slotName)
			assert.NoError(t, err)
		}
		err = conn.QueryRow("SELECT EXISTS (SELECT 1 FROM pg_replication_slots WHERE slot_name = $1)", slotName).Scan(&exists)
		assert.NoError(t, err)
		assert.False(t, exists, "owned standby slot must be removed")
	})

	require.False(t, standbySlotExists(t, conn, slotName), "refuse to reuse a colliding slot name")
	_, err := conn.Exec("SELECT pg_create_physical_replication_slot($1, true)", slotName)
	created = err == nil
	require.NoError(t, err)
	if failAfterCreate {
		fmt.Printf("%s%s\n", standbySlotFailureMarker, slotName)
		t.Fatal("forced failure after slot creation")
	}

	var restartLSN sql.NullString
	require.NoError(t, conn.QueryRow(
		"SELECT restart_lsn::text FROM pg_replication_slots WHERE slot_name = $1", slotName,
	).Scan(&restartLSN))
	assert.True(t, restartLSN.Valid)
	assert.NotEmpty(t, restartLSN.String)

	tmpl, ncols, _ := SelectStatReplicationSlotsQuery(PostgresV19)
	formatted, err := Format(tmpl, NewOptions(PostgresV19, "t", "off", 256, "public"))
	require.NoError(t, err)
	values, found := findSlotRow(t, conn, formatted, slotName)
	require.True(t, found)
	require.Len(t, values, ncols)
	assert.NotNil(t, values[4], "standby retained WAL must be non-NULL")

	_, err = conn.Exec("SELECT pg_drop_replication_slot($1)", slotName)
	require.NoError(t, err)
	created = false
	assert.False(t, standbySlotExists(t, conn, slotName))
}

func TestOverviewReplicationStandby(t *testing.T) {
	conn := connectStandbyFixture(t)
	opts := NewOptions(PostgresV19, "t", "off", 0, "public")

	lagQuery, err := Format(OverviewReplicationLag, opts)
	require.NoError(t, err)
	var lag sql.NullInt64
	require.NoError(t, conn.QueryRow(lagQuery).Scan(&lag))

	slotsQuery, err := Format(OverviewReplicationSlots, opts)
	require.NoError(t, err)
	var slots int64
	var retained sql.NullInt64
	require.NoError(t, conn.QueryRow(slotsQuery).Scan(&slots, &retained))
	assert.GreaterOrEqual(t, slots, int64(0))
}
