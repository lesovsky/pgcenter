package query_test

import (
	"database/sql"
	"fmt"
	"strconv"
	"testing"

	"github.com/lesovsky/pgcenter/internal/postgres"
	"github.com/lesovsky/pgcenter/internal/query"
	"github.com/lesovsky/pgcenter/internal/stat"
	"github.com/lesovsky/pgcenter/internal/view"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAcceptanceReplicationSlots(t *testing.T) {
	t.Run("legacy_two_samples", testAcceptanceReplicationSlotsLegacyDelta)
	t.Run("pg19_two_samples", testAcceptanceReplicationSlotsPG19Delta)

	for _, version := range []int{140000, 150000, 160000, 170000, 180000, 190000} {
		t.Run(fmt.Sprintf("primary/%d", version), func(t *testing.T) {
			testAcceptanceReplicationSlotsLive(t, version)
		})
	}
}

func testAcceptanceReplicationSlotsLegacyDelta(t *testing.T) {
	configured := configureAcceptanceReplicationSlots(t, query.PostgresV14)
	columns := acceptanceReplicationSlotsColumns(query.PostgresV14)
	prevCounters := []int{10, 20, 30, 40, 50, 60, 70, 80}
	currCounters := []int{11, 22, 33, 44, 55, 66, 77, 88}
	prev := acceptanceReplicationSlotsResult(columns, [][]any{
		acceptanceReplicationSlotRow("legacy", "logical", 128, prevCounters, "00:00:01"),
	})
	curr := acceptanceReplicationSlotsResult(columns, [][]any{
		acceptanceReplicationSlotRow("legacy", "logical", 128, currCounters, "00:00:02"),
	})

	got, err := stat.Compare(curr, prev, 1, configured.DiffIntvl, configured.OrderKey, configured.OrderDesc, configured.UniqueKey)
	require.NoError(t, err, "legacy stats_age must remain outside the numeric diff interval")
	for i, want := range []int{1, 2, 3, 4, 5, 6, 7, 8} {
		assert.Equal(t, strconv.Itoa(want), got.Values[0][6+i].String, "legacy counter %d", 6+i)
	}
	assert.Equal(t, "00:00:02", got.Values[0][14].String)
}

func testAcceptanceReplicationSlotsPG19Delta(t *testing.T) {
	configured := configureAcceptanceReplicationSlots(t, query.PostgresV19)
	columns := acceptanceReplicationSlotsColumns(query.PostgresV19)
	zeroes := make([]int, 10)
	prevLogical := []int{100, 200, 300, 400, 500, 600, 700, 800, 900, 1000}
	currLogical := []int{111, 212, 313, 414, 515, 616, 717, 818, 919, 1020}
	prev := acceptanceReplicationSlotsResult(columns, [][]any{
		acceptanceReplicationSlotRow("physical", "physical", 4096, zeroes, nil, nil, nil),
		acceptanceReplicationSlotRow("logical", "logical", 2048, prevLogical, "00:00:10", "old_reason", "00:01:00"),
	})
	curr := acceptanceReplicationSlotsResult(columns, [][]any{
		acceptanceReplicationSlotRow("logical", "logical", 2048, currLogical, "00:00:11", "current_reason", "00:01:01"),
		acceptanceReplicationSlotRow("physical", "physical", 4096, zeroes, nil, nil, nil),
	})

	got, err := stat.Compare(curr, prev, 1, configured.DiffIntvl, configured.OrderKey, configured.OrderDesc, configured.UniqueKey)
	require.NoError(t, err)
	require.Len(t, got.Values, 2)
	assert.Equal(t, []string{"physical", "logical"}, []string{got.Values[0][0].String, got.Values[1][0].String},
		"rows must be paired by slot_name and sorted by retained WAL descending")

	for col := 6; col <= 15; col++ {
		assert.Equal(t, "0", got.Values[0][col].String, "physical counter %d", col)
	}
	for i, want := range []int{11, 12, 13, 14, 15, 16, 17, 18, 19, 20} {
		assert.Equal(t, strconv.Itoa(want), got.Values[1][6+i].String, "logical counter %d", 6+i)
	}
	for col := 16; col <= 18; col++ {
		assert.False(t, got.Values[0][col].Valid, "physical snapshot column %d must preserve NULL", col)
		assert.Empty(t, got.Values[0][col].String)
	}
	assert.Equal(t, "00:00:11", got.Values[1][16].String)
	assert.Equal(t, "current_reason", got.Values[1][17].String)
	assert.Equal(t, "00:01:01", got.Values[1][18].String)
}

func testAcceptanceReplicationSlotsLive(t *testing.T, version int) {
	const physicalSlot = "pgcenter_019_physical"
	const logicalSlot = "pgcenter_019_logical"

	configured := configureAcceptanceReplicationSlots(t, version)
	conn, err := postgres.NewTestConnectVersion(version)
	if err != nil {
		t.Skipf("postgres %d not available in test environment", version)
	}
	defer conn.Close()
	defer dropAcceptanceReplicationSlot(t, conn, physicalSlot)
	defer dropAcceptanceReplicationSlot(t, conn, logicalSlot)

	dropAcceptanceReplicationSlot(t, conn, physicalSlot)
	dropAcceptanceReplicationSlot(t, conn, logicalSlot)
	_, err = conn.Exec("SELECT pg_create_physical_replication_slot($1, true)", physicalSlot)
	require.NoError(t, err)
	_, err = conn.Exec("SELECT pg_switch_wal()")
	require.NoError(t, err)
	_, err = conn.Exec("SELECT pg_create_logical_replication_slot($1, 'test_decoding')", logicalSlot)
	require.NoError(t, err)

	first, err := stat.NewPGresultQuery(conn, configured.Query)
	require.NoError(t, err)
	second, err := stat.NewPGresultQuery(conn, configured.Query)
	require.NoError(t, err)
	wantColumns := acceptanceReplicationSlotsColumns(version)
	assert.Equal(t, wantColumns, second.Cols)
	assert.Len(t, second.Values, second.Nrows)

	physical := acceptanceFindSlot(second, physicalSlot)
	logical := acceptanceFindSlot(second, logicalSlot)
	require.NotNil(t, physical, "physical slot must be returned")
	require.NotNil(t, logical, "logical slot must be returned")
	require.Len(t, physical, len(wantColumns))
	require.Len(t, logical, len(wantColumns))
	assert.True(t, physical[4].Valid)
	assert.True(t, logical[4].Valid)
	physicalRetained, err := strconv.ParseInt(physical[4].String, 10, 64)
	require.NoError(t, err)
	logicalRetained, err := strconv.ParseInt(logical[4].String, 10, 64)
	require.NoError(t, err)
	assert.Greater(t, physicalRetained, logicalRetained,
		"the older physical slot must retain more WAL than the later logical slot")

	lastCounter := 13
	if version >= query.PostgresV19 {
		lastCounter = 15
	}
	for col := 6; col <= lastCounter; col++ {
		assert.Equal(t, "0", physical[col].String, "physical raw counter %d", col)
	}
	assert.False(t, physical[len(physical)-1].Valid, "physical stats_age must remain NULL")
	if version >= query.PostgresV19 {
		assert.False(t, physical[16].Valid, "physical skip_age must remain NULL")
		assert.False(t, physical[17].Valid, "physical skip_reason must remain NULL")
	}

	got, err := stat.Compare(second, first, 1, configured.DiffIntvl, configured.OrderKey, configured.OrderDesc, configured.UniqueKey)
	require.NoError(t, err)
	physicalIndex := acceptanceSlotIndex(got, physicalSlot)
	logicalIndex := acceptanceSlotIndex(got, logicalSlot)
	require.NotEqual(t, -1, physicalIndex)
	require.NotEqual(t, -1, logicalIndex)
	assert.Less(t, physicalIndex, logicalIndex, "retained WAL must sort descending")
	for col := 6; col <= lastCounter; col++ {
		assert.Equal(t, "0", got.Values[physicalIndex][col].String, "physical delta counter %d", col)
		assert.Equal(t, "0", got.Values[logicalIndex][col].String, "logical delta counter %d", col)
	}
	assert.False(t, got.Values[physicalIndex][len(wantColumns)-1].Valid)
	if version >= query.PostgresV19 {
		assert.False(t, got.Values[physicalIndex][16].Valid)
		assert.False(t, got.Values[physicalIndex][17].Valid)
	}
	t.Logf("PG%d replslots columns=%v zero_delta_counters=%d retained_KiB=%d>%d snapshots=NULL",
		version, second.Cols, lastCounter-5, physicalRetained, logicalRetained)
}

func configureAcceptanceReplicationSlots(t *testing.T, version int) view.View {
	t.Helper()
	views := view.New()
	require.NoError(t, views.Configure(query.NewOptions(version, "f", "off", 256, "public")))
	configured := views["replslots"]
	wantNcols := 15
	wantDiff := [2]int{6, 13}
	if version >= query.PostgresV19 {
		wantNcols = 19
		wantDiff = [2]int{6, 15}
	}
	assert.Equal(t, wantNcols, configured.Ncols)
	assert.Equal(t, wantDiff, configured.DiffIntvl)
	assert.Equal(t, 4, configured.OrderKey)
	assert.True(t, configured.OrderDesc)
	assert.Equal(t, 0, configured.UniqueKey)
	assert.NotEmpty(t, configured.Query)
	return configured
}

func acceptanceReplicationSlotsColumns(version int) []string {
	columns := []string{
		"slot_name", "slot_type", "active", "wal_status", "retained,KiB", "safe,KiB",
		"spill_txns", "spill_count", "spill,KiB", "stream_txns", "stream_count", "stream,KiB",
		"total_txns", "total,KiB",
	}
	if version >= query.PostgresV19 {
		columns = append(columns, "mem_exceeded", "slotsync_skips", "skip_age", "skip_reason")
	}
	return append(columns, "stats_age")
}

func acceptanceReplicationSlotRow(name, slotType string, retained int, counters []int, snapshots ...any) []any {
	row := []any{name, slotType, "true", "reserved", retained, 0}
	for _, counter := range counters {
		row = append(row, counter)
	}
	return append(row, snapshots...)
}

func acceptanceReplicationSlotsResult(columns []string, rows [][]any) stat.PGresult {
	result := stat.PGresult{
		Cols:  columns,
		Ncols: len(columns),
		Nrows: len(rows),
		Valid: true,
	}
	for _, input := range rows {
		values := make([]sql.NullString, len(input))
		for i, value := range input {
			if value != nil {
				values[i] = sql.NullString{String: fmt.Sprint(value), Valid: true}
			}
		}
		result.Values = append(result.Values, values)
	}
	return result
}

func acceptanceFindSlot(result stat.PGresult, name string) []sql.NullString {
	for _, row := range result.Values {
		if row[0].String == name {
			return row
		}
	}
	return nil
}

func acceptanceSlotIndex(result stat.PGresult, name string) int {
	for i, row := range result.Values {
		if row[0].String == name {
			return i
		}
	}
	return -1
}

func dropAcceptanceReplicationSlot(t *testing.T, conn *postgres.DB, name string) {
	t.Helper()
	var exists bool
	err := conn.QueryRow("SELECT EXISTS (SELECT 1 FROM pg_replication_slots WHERE slot_name = $1)", name).Scan(&exists)
	assert.NoError(t, err)
	if err != nil || !exists {
		return
	}
	_, err = conn.Exec("SELECT pg_drop_replication_slot($1)", name)
	assert.NoError(t, err)
}
