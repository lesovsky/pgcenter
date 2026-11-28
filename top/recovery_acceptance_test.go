package top

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lesovsky/pgcenter/internal/query"
	"github.com/lesovsky/pgcenter/internal/stat"
	"github.com/lesovsky/pgcenter/internal/view"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAcceptanceRecoveryRender(t *testing.T) {
	fixture := os.Getenv("ACC019_RECOVERY_FIXTURE")
	if fixture == "" {
		t.Skip("ACC019_RECOVERY_FIXTURE is not set")
	}
	data, err := os.ReadFile(filepath.Clean(fixture))
	require.NoError(t, err)
	var result stat.PGresult
	require.NoError(t, json.Unmarshal(data, &result))

	columns := []string{
		"source", "pause_state", "promote_triggered", "replayed_read", "replayed_end",
		"replayed_tli", "replay_end", "replay_end_tli", "last_xact_age", "chunk_age",
	}
	require.Equal(t, columns, result.Cols)
	require.Equal(t, 10, result.Ncols)
	require.Equal(t, 9, result.Nrows)
	require.Len(t, result.Values, 9)
	assert.True(t, result.Valid)

	pauseStates := []string{"not paused", "pause requested", "paused", "not paused", "pause requested", "paused", "not paused", "pause requested", "paused"}
	booleans := []string{"false", "true", "false", "true", "false", "true", "false", "true", "false"}
	for rownum, row := range result.Values {
		require.Len(t, row, 10)
		assert.Equal(t, "Recovery", row[0].String)
		assert.Equal(t, pauseStates[rownum], row[1].String)
		assert.Equal(t, booleans[rownum], row[2].String)
		for column := 0; column < 10; column++ {
			wantNull := (rownum >= 1 && rownum <= 7 && column == rownum+2) || (rownum == 8 && column >= 3)
			if wantNull {
				assert.False(t, row[column].Valid, "row %d column %s must be NULL", rownum, columns[column])
				assert.Empty(t, row[column].String)
			} else {
				assert.True(t, row[column].Valid, "row %d column %s must be present", rownum, columns[column])
				assert.NotEmpty(t, row[column].String)
			}
		}
	}

	views := view.New()
	require.NoError(t, views.Configure(query.NewOptions(query.PostgresV19, "f", "off", 256, "public")))
	screen := views["recovery"]
	got, err := stat.Compare(result, result, 1, screen.DiffIntvl, screen.OrderKey, screen.OrderDesc, screen.UniqueKey)
	require.NoError(t, err, "every/all NULL recovery rows must bypass delta parsing")
	assert.Equal(t, result.Values, got.Values)

	cfg := &config{view: screen}
	alignViewToResult(cfg, got)
	var rendered bytes.Buffer
	require.NoError(t, renderDbstat(&rendered, cfg, stat.Stat{Pgstat: stat.Pgstat{Result: got}}, 10000))
	_, dataRows, found := strings.Cut(rendered.String(), "\n")
	require.True(t, found)

	var want strings.Builder
	for _, row := range result.Values {
		for column, cell := range row {
			_, err := fmt.Fprintf(&want, "%-*s", cfg.view.ColsWidth[column]+2, cell.String)
			require.NoError(t, err)
		}
		want.WriteByte('\n')
	}
	assert.Equal(t, want.String(), dataRows, "real renderer must emit empty NULL cells and exact pause/boolean text")
	assert.Contains(t, dataRows, "true")
	assert.Contains(t, dataRows, "false")
	t.Logf("validated recovery fixture: rows=9 individual_nulls=7 all_null=true booleans=true,false pause_states=3")
}
