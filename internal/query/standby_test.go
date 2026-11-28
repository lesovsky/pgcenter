package query

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"regexp"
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
	standbySupervisorTimeout   = 30 * time.Second
	standbyWatchdogTimeout     = 3 * time.Second
	standbyChildModeEnv        = "PGCENTER_019_TEST_CHILD_MODE"
	standbySlotCollisionEnv    = "PGCENTER_019_TEST_SLOT_COLLISION"
	standbyPauseFailureMode    = "pause_failure"
	standbyPauseStallMode      = "pause_stall"
	standbySlotFailureMode     = "slot_failure"
	standbySlotStallMode       = "slot_stall"
	standbySlotCollisionMode   = "slot_collision"
	standbyPauseAttemptMarker  = "STANDBY_PAUSE_ATTEMPTED"
	standbyPauseFailureMarker  = "forced failure after successful pause"
	standbyPauseStallMarker    = "STANDBY_PAUSE_STALLED"
	standbySlotCreatedMarker   = "STANDBY_OWNED_SLOT="
	standbySlotFailureMarker   = "forced failure after slot creation"
	standbySlotStallMarker     = "STANDBY_SLOT_STALLED"
	standbySlotCollisionMarker = "refuse to reuse a colliding slot name"
)

var (
	standbyOwnedSlotNameRE = regexp.MustCompile(`^pgcenter_019_standby_physical_[0-9]+$`)
	standbySentinelNameRE  = regexp.MustCompile(`^pgcenter_019_standby_sentinel_[0-9]+$`)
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

func acquireStandbyMutation(t *testing.T, conn *postgres.DB) {
	t.Helper()

	deadline := time.Now().Add(standbyStateTimeout)
	for {
		var locked bool
		require.NoError(t, conn.QueryRow("SELECT pg_try_advisory_lock($1)", standbyMutationLockID).Scan(&locked))
		if locked {
			return
		}
		require.False(t, time.Now().After(deadline), "timed out acquiring standby mutation advisory lock")
		time.Sleep(10 * time.Millisecond)
	}
}

func releaseStandbyMutation(t *testing.T, conn *postgres.DB) {
	t.Helper()

	var unlocked bool
	require.NoError(t, conn.QueryRow("SELECT pg_advisory_unlock($1)", standbyMutationLockID).Scan(&unlocked))
	require.True(t, unlocked, "standby mutation advisory lock must be released")
}

func lockStandbyMutation(t *testing.T, conn *postgres.DB) {
	t.Helper()

	acquireStandbyMutation(t, conn)
	t.Cleanup(func() { releaseStandbyMutation(t, conn) })
}

func withStandbyMutationLock(t *testing.T, conn *postgres.DB, fn func()) {
	t.Helper()

	acquireStandbyMutation(t, conn)
	defer releaseStandbyMutation(t, conn)
	fn()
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

type standbyChildOwnership struct {
	pauseAttempted bool
	slotName       string
	invalidMarker  string
	cleaned        bool
}

type standbySupervisorResult struct {
	output               string
	err                  error
	timedOut             bool
	slotName             string
	invalidMarker        string
	preCleanupObserved   bool
	preCleanupPauseState string
	preCleanupSlotExists bool
}

func parseStandbyChildOwnership(output string, ownership *standbyChildOwnership) {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == standbyPauseAttemptMarker {
			ownership.pauseAttempted = true
			continue
		}
		if !strings.HasPrefix(line, standbySlotCreatedMarker) {
			continue
		}
		slotName := strings.TrimSpace(strings.TrimPrefix(line, standbySlotCreatedMarker))
		if !standbyOwnedSlotNameRE.MatchString(slotName) || (ownership.slotName != "" && ownership.slotName != slotName) {
			ownership.invalidMarker = line
			continue
		}
		ownership.slotName = slotName
	}
}

func observeStandbyChildBeforeCleanup(t *testing.T, ownership *standbyChildOwnership) (string, bool) {
	t.Helper()

	conn, err := postgres.NewTestConnectStandby()
	require.NoError(t, err)
	defer conn.Close()
	var pauseState string
	var slotExists bool
	withStandbyMutationLock(t, conn, func() {
		require.NoError(t, conn.QueryRow("SELECT pause_state FROM pg_stat_recovery").Scan(&pauseState))
		if ownership.slotName != "" {
			require.NoError(t, conn.QueryRow(
				"SELECT EXISTS (SELECT 1 FROM pg_replication_slots WHERE slot_name = $1)", ownership.slotName,
			).Scan(&slotExists))
		}
	})
	return pauseState, slotExists
}

func cleanupStandbyChild(t *testing.T, ownership *standbyChildOwnership) {
	t.Helper()
	if ownership.cleaned {
		return
	}
	ownership.cleaned = true

	conn, err := postgres.NewTestConnectStandby()
	require.NoError(t, err)
	defer conn.Close()
	withStandbyMutationLock(t, conn, func() {
		if ownership.pauseAttempted {
			_, err := conn.Exec("SELECT pg_wal_replay_resume()")
			require.NoError(t, err)
		}
		require.NoError(t, waitStandbyPauseState(conn, "not paused"), "supervisor must not resume an unmarked external pause")
		if ownership.slotName != "" {
			if standbySlotExists(t, conn, ownership.slotName) {
				_, err := conn.Exec("SELECT pg_drop_replication_slot($1)", ownership.slotName)
				require.NoError(t, err)
			}
			require.False(t, standbySlotExists(t, conn, ownership.slotName), "supervisor must remove the marked child-owned slot")
		}
	})
}

func standbySupervisedEnv(mode, collision string) []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if key == standbyChildModeEnv || key == standbySlotCollisionEnv {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, standbyChildModeEnv+"="+mode)
	if collision != "" {
		env = append(env, standbySlotCollisionEnv+"="+collision)
	}
	return env
}

func superviseStandbyChild(t *testing.T, testName, mode, collision string, timeout time.Duration, observeOrdinary bool) standbySupervisorResult {
	t.Helper()

	ownership := &standbyChildOwnership{}
	t.Cleanup(func() { cleanupStandbyChild(t, ownership) })
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+testName+"$", "-test.count=1", "-test.v")
	cmd.Env = standbySupervisedEnv(mode, collision)
	output, err := cmd.CombinedOutput()
	text := string(output)
	parseStandbyChildOwnership(text, ownership)
	timedOut := ctx.Err() == context.DeadlineExceeded
	result := standbySupervisorResult{
		output:        text,
		err:           err,
		timedOut:      timedOut,
		slotName:      ownership.slotName,
		invalidMarker: ownership.invalidMarker,
	}
	if observeOrdinary && !timedOut {
		result.preCleanupPauseState, result.preCleanupSlotExists = observeStandbyChildBeforeCleanup(t, ownership)
		result.preCleanupObserved = true
	}
	cleanupStandbyChild(t, ownership)
	return result
}

func runStandbyExpectedFailure(t *testing.T, testName, mode, collision, marker string) standbySupervisorResult {
	t.Helper()

	result := superviseStandbyChild(t, testName, mode, collision, standbySupervisorTimeout, true)
	require.Empty(t, result.invalidMarker, "child emitted an invalid or ambiguous ownership marker")
	require.False(t, result.timedOut, "ordinary expected-failure control must not hit its watchdog: %s", result.output)
	require.Error(t, result.err, "standby control subprocess must fail after the forced condition: %s", result.output)
	require.Contains(t, result.output, marker, "standby control subprocess failed before reaching its forced condition")
	require.NotContains(t, result.output, "--- SKIP", "standby control subprocess must execute against the live fixture")
	t.Logf("supervised expected-failure control %s passed:\n%s", mode, result.output)
	return result
}

func runStandbyWatchdog(t *testing.T, testName, mode string, markers ...string) standbySupervisorResult {
	t.Helper()

	result := superviseStandbyChild(t, testName, mode, "", standbyWatchdogTimeout, false)
	require.Empty(t, result.invalidMarker, "stalled child emitted an invalid or ambiguous ownership marker")
	require.True(t, result.timedOut, "stall control must be terminated by its watchdog: %s", result.output)
	require.Error(t, result.err, "watchdog must terminate the stalled child: %s", result.output)
	for _, marker := range markers {
		require.Contains(t, result.output, marker, "stalled child did not reach its required ownership/stall marker")
	}
	require.NotContains(t, result.output, "--- SKIP", "watchdog control subprocess must execute against the live fixture")
	t.Logf("supervised watchdog control %s passed after fresh-connection recovery:\n%s", mode, result.output)
	return result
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
	switch os.Getenv(standbyChildModeEnv) {
	case standbyPauseFailureMode:
		testPgStatRecoveryStandby(t, standbyPauseFailureMode)
		return
	case standbyPauseStallMode:
		testPgStatRecoveryStandby(t, standbyPauseStallMode)
		return
	case "":
	default:
		t.Fatalf("unknown standby supervised child mode %q", os.Getenv(standbyChildModeEnv))
	}

	conn := connectStandbyFixture(t)
	runStandbyWatchdog(t, "TestPgStatRecoveryStandby", standbyPauseStallMode, standbyPauseAttemptMarker, standbyPauseStallMarker)
	require.NoError(t, waitStandbyPauseState(conn, "not paused"), "watchdog recovery must resume only the marked child pause")
	ordinary := runStandbyExpectedFailure(t, "TestPgStatRecoveryStandby", standbyPauseFailureMode, "", standbyPauseFailureMarker)
	require.True(t, ordinary.preCleanupObserved)
	require.Equal(t, "not paused", ordinary.preCleanupPauseState, "ordinary child cleanup must finish not paused before supervisor recovery")
	t.Logf("ordinary child pre-cleanup pause_state=%q", ordinary.preCleanupPauseState)
	require.NoError(t, waitStandbyPauseState(conn, "not paused"), "supervisor recovery must leave the standby not paused")
	testPgStatRecoveryStandby(t, "")
}

func testPgStatRecoveryStandby(t *testing.T, action string) {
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
	fmt.Println(standbyPauseAttemptMarker)
	require.NoError(t, waitStandbyPauseState(conn, "paused"))
	pausedRows := queryStandbyRows(t, conn, PgStatRecoveryPG19)
	require.Len(t, pausedRows, 1)
	assert.Equal(t, "paused", pausedRows[0][1])
	switch action {
	case standbyPauseFailureMode:
		t.Fatal(standbyPauseFailureMarker)
	case standbyPauseStallMode:
		fmt.Println(standbyPauseStallMarker)
		time.Sleep(time.Minute)
	}

	_, err = conn.Exec("SELECT pg_wal_replay_resume()")
	require.NoError(t, err)
	require.NoError(t, waitStandbyPauseState(conn, "not paused"))
	resumedRows := queryStandbyRows(t, conn, PgStatRecoveryPG19)
	require.Len(t, resumedRows, 1)
	assert.Equal(t, "not paused", resumedRows[0][1])
}

func TestReplicationSlotsStandby(t *testing.T) {
	switch os.Getenv(standbyChildModeEnv) {
	case standbySlotFailureMode:
		testReplicationSlotsStandby(t, standbySlotFailureMode, "")
		return
	case standbySlotStallMode:
		testReplicationSlotsStandby(t, standbySlotStallMode, "")
		return
	case standbySlotCollisionMode:
		collision := os.Getenv(standbySlotCollisionEnv)
		require.Regexp(t, standbySentinelNameRE, collision, "collision child requires a validated sentinel name")
		testReplicationSlotsStandby(t, "", collision)
		return
	case "":
		if ambient := os.Getenv(standbySlotCollisionEnv); ambient != "" {
			t.Logf("ignoring ambient collision data %q without supervised child mode", ambient)
		}
	default:
		t.Fatalf("unknown standby supervised child mode %q", os.Getenv(standbyChildModeEnv))
	}

	conn := connectStandbyFixture(t)
	watchdog := runStandbyWatchdog(t, "TestReplicationSlotsStandby", standbySlotStallMode, standbySlotCreatedMarker, standbySlotStallMarker)
	require.NotEmpty(t, watchdog.slotName)
	require.False(t, standbySlotExists(t, conn, watchdog.slotName), "watchdog recovery must drop the marked child-owned slot")
	failure := runStandbyExpectedFailure(t, "TestReplicationSlotsStandby", standbySlotFailureMode, "", standbySlotFailureMarker)
	require.NotEmpty(t, failure.slotName)
	require.True(t, failure.preCleanupObserved)
	require.False(t, failure.preCleanupSlotExists, "ordinary child cleanup must remove the marked slot before supervisor recovery")
	t.Logf("ordinary child pre-cleanup marked slot %s exists=%t", failure.slotName, failure.preCleanupSlotExists)
	require.False(t, standbySlotExists(t, conn, failure.slotName), "supervisor recovery must leave the marked slot absent")

	sentinel := fmt.Sprintf("pgcenter_019_standby_sentinel_%d", time.Now().UnixNano())
	sentinelOwned := false
	t.Cleanup(func() {
		if !sentinelOwned {
			return
		}
		withStandbyMutationLock(t, conn, func() {
			if standbySlotExists(t, conn, sentinel) {
				_, err := conn.Exec("SELECT pg_drop_replication_slot($1)", sentinel)
				assert.NoError(t, err)
			}
		})
	})
	var restartBefore string
	withStandbyMutationLock(t, conn, func() {
		_, err := conn.Exec("SELECT pg_create_physical_replication_slot($1, true)", sentinel)
		require.NoError(t, err)
		sentinelOwned = true
		require.NoError(t, conn.QueryRow(
			"SELECT restart_lsn::text FROM pg_replication_slots WHERE slot_name = $1", sentinel,
		).Scan(&restartBefore))
	})
	runStandbyExpectedFailure(t, "TestReplicationSlotsStandby", standbySlotCollisionMode, sentinel, standbySlotCollisionMarker)
	var restartAfter string
	withStandbyMutationLock(t, conn, func() {
		require.True(t, standbySlotExists(t, conn, sentinel), "collision must not drop the unowned sentinel")
		require.NoError(t, conn.QueryRow(
			"SELECT restart_lsn::text FROM pg_replication_slots WHERE slot_name = $1", sentinel,
		).Scan(&restartAfter))
		assert.Equal(t, restartBefore, restartAfter, "collision must not alter the unowned sentinel")
		_, err := conn.Exec("SELECT pg_drop_replication_slot($1)", sentinel)
		require.NoError(t, err)
		sentinelOwned = false
		require.False(t, standbySlotExists(t, conn, sentinel))
	})

	testReplicationSlotsStandby(t, "", "")
}

func testReplicationSlotsStandby(t *testing.T, action string, collision string) {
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
	fmt.Printf("%s%s\n", standbySlotCreatedMarker, slotName)
	switch action {
	case standbySlotFailureMode:
		t.Fatal(standbySlotFailureMarker)
	case standbySlotStallMode:
		fmt.Println(standbySlotStallMarker)
		time.Sleep(time.Minute)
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
