package report

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var replslotsPG19Cols = []string{
	"slot_name", "slot_type", "active", "wal_status", "retained,KiB", "safe,KiB",
	"spill_txns", "spill_count", "spill,KiB",
	"stream_txns", "stream_count", "stream,KiB",
	"total_txns", "total,KiB",
	"mem_exceeded", "slotsync_skips", "skip_age", "skip_reason", "stats_age",
}

var replslotsReportTimestampRE = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}), rate: `)
var replslotsReportHeaderCellRE = regexp.MustCompile(`\x1b\[37;1m(.*?)\x1b\[0m`)

type replslotsReportSample struct {
	timestamp   string
	header      string
	headerCells []string
	rows        [][]string
}

func replslotsReplayDelta(column, row int) int {
	if column == 14 {
		return []int{190, 91}[row]
	}
	return (column-5)*10 + row
}

func replslotsReplayRow(layout string, tick, row int) []string {
	identities := []string{"task04_alpha", "task04_zulu"}
	values := []string{identities[row], "logical", "true", "reserved"}
	if layout == "old" {
		values = append(values, []string{"1024", "2048"}[row])
	} else {
		values = append(values, []string{"4096", "3072"}[row])
	}
	values = append(values, "0")

	lastCounter := 13
	if layout == "new" {
		lastCounter = 15
	}
	for column := 6; column <= lastCounter; column++ {
		cumulative := (row+1)*100000 + column*1000 + tick*replslotsReplayDelta(column, row)
		values = append(values, fmt.Sprintf("%d", cumulative))
	}
	if layout == "new" {
		values = append(values,
			fmt.Sprintf("00:00:%02d", 30+tick+row*10),
			fmt.Sprintf("%s_reason_%d", []string{"zulu", "alpha"}[row], tick),
		)
	}
	if layout == "old" {
		values = append(values, []string{
			fmt.Sprintf("1 day 00:00:%02d", 10+tick),
			fmt.Sprintf("00:00:%02d", 20+tick),
		}[row])
	} else {
		values = append(values, []string{
			fmt.Sprintf("00:00:%02d", 10+tick),
			fmt.Sprintf("1 day 00:00:%02d", 20+tick),
		}[row])
	}
	return values
}

func replslotsReplayTick(version, tick int, layout string) replayTick {
	cols := replslotsCols
	if layout == "new" {
		cols = replslotsPG19Cols
	}
	return replayTick{
		version: version,
		cols:    append([]string(nil), cols...),
		rows: [][]string{
			replslotsReplayRow(layout, tick, 0),
			replslotsReplayRow(layout, tick, 1),
		},
	}
}

func runReplslotsReplay(t *testing.T, ticks []replayTick, order string) string {
	t.Helper()
	config := replayConfig("replslots")
	config.OrderColName = order
	config.OrderDesc = true
	out, err := runProcessDataOnTar(t, config, buildReplayTar(t, "replslots", ticks))
	require.NoError(t, err)
	return out
}

func parseReplslotsReport(t *testing.T, out string) []replslotsReportSample {
	t.Helper()
	var samples []replslotsReportSample
	var header string
	var headerCells []string
	current := -1
	for _, line := range strings.Split(out, "\n") {
		matches := replslotsReportHeaderCellRE.FindAllStringSubmatch(line, -1)
		if len(matches) > 0 {
			header = stripANSI(line)
			headerCells = headerCells[:0]
			for _, match := range matches {
				headerCells = append(headerCells, match[1])
			}
			current = -1
			continue
		}
		if match := replslotsReportTimestampRE.FindStringSubmatch(line); match != nil {
			samples = append(samples, replslotsReportSample{
				timestamp: match[1], header: header, headerCells: append([]string(nil), headerCells...),
			})
			current = len(samples) - 1
			continue
		}
		if current >= 0 && strings.TrimSpace(line) != "" {
			starts := make([]int, len(samples[current].headerCells))
			position := 0
			for i, cell := range samples[current].headerCells {
				starts[i] = position
				position += len(cell)
			}
			fields := make([]string, len(starts))
			for i, start := range starts {
				end := len(line)
				if i+1 < len(starts) {
					end = starts[i+1]
				}
				if start < len(line) {
					if end > len(line) {
						end = len(line)
					}
					fields[i] = strings.TrimSpace(line[start:end])
				}
			}
			samples[current].rows = append(samples[current].rows, fields)
		}
	}
	return samples
}

func assertReplslotsSample(t *testing.T, sample replslotsReportSample, tick int, layout, order string) {
	t.Helper()
	cols := replslotsCols
	lastCounter := 13
	if layout == "new" {
		cols = replslotsPG19Cols
		lastCounter = 15
	}
	assert.Equal(t, replayTarBase.Add(time.Duration(tick)*time.Second).Format("2006/01/02 15:04:05"), sample.timestamp)
	assert.Equal(t, cols, strings.Fields(sample.header))
	require.Len(t, sample.headerCells, len(cols))
	assert.Len(t, sample.headerCells[len(cols)-1], 34, "stats_age width must be recomputed")
	if layout == "new" {
		assert.Len(t, sample.headerCells[14], 14, "mem_exceeded width must be recomputed")
	}
	require.Len(t, sample.rows, 2)

	rows := make(map[string][]string, len(sample.rows))
	for _, row := range sample.rows {
		rows[row[0]] = row
	}
	for rowIndex, identity := range []string{"task04_alpha", "task04_zulu"} {
		row := rows[identity]
		require.Len(t, row, len(cols))
		for column := 6; column <= lastCounter; column++ {
			assert.Equal(t, fmt.Sprintf("%d", replslotsReplayDelta(column, rowIndex)), row[column],
				"wrong delta at column %d for %s", column, identity)
		}
		if layout == "old" {
			assert.Equal(t, []string{"1024", "2048"}[rowIndex], row[4])
		} else {
			assert.Equal(t, []string{"4096", "3072"}[rowIndex], row[4])
			assert.Equal(t, fmt.Sprintf("00:00:%02d", 30+tick+rowIndex*10), row[16])
			assert.Equal(t, fmt.Sprintf("%s_reason_%d", []string{"zulu", "alpha"}[rowIndex], tick), row[17])
		}
		assert.Equal(t, replslotsReplayRow(layout, tick, rowIndex)[len(cols)-1], row[len(cols)-1])
	}

	var wantOrder []string
	switch {
	case order == "stats_age" && layout == "old":
		wantOrder = []string{"task04_alpha", "task04_zulu"}
	case order == "stats_age" && layout == "new":
		wantOrder = []string{"task04_zulu", "task04_alpha"}
	case layout == "old":
		wantOrder = []string{"task04_zulu", "task04_alpha"}
	default:
		wantOrder = []string{"task04_alpha", "task04_zulu"}
	}
	assert.Equal(t, wantOrder, []string{sample.rows[0][0], sample.rows[1][0]}, "wrong %s/%s row order", layout, order)
}

func assertReplslotsReplayGolden(t *testing.T, name, out string) {
	t.Helper()
	path := "testdata/" + name + ".golden"
	if *update {
		require.NoError(t, os.WriteFile(path, []byte(out), 0644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), out)
}

func Test_app_doReport_ReplSlotsPG19SameLayout(t *testing.T) {
	for _, layout := range []string{"old", "new"} {
		t.Run(layout, func(t *testing.T) {
			ticks := []replayTick{replslotsReplayTick(190000, 0, layout), replslotsReplayTick(190000, 1, layout)}
			out := runReplslotsReplay(t, ticks, "")
			samples := parseReplslotsReport(t, out)
			require.Len(t, samples, 1, "same-layout replay must suppress only its baseline")
			assertReplslotsSample(t, samples[0], 1, layout, "")
			assertReplslotsReplayGolden(t, "report_record_replslots_pg19_"+layout, out)
		})
	}
}

func Test_app_doReport_ReplSlotsPG19MixedSorts(t *testing.T) {
	for _, direction := range []string{"old-to-new", "new-to-old"} {
		for _, order := range []string{"mem_exceeded", "skip_reason", "stats_age"} {
			t.Run(direction+"/"+order, func(t *testing.T) {
				layouts := []string{"old", "old", "new", "new"}
				if direction == "new-to-old" {
					layouts = []string{"new", "new", "old", "old"}
				}
				ticks := make([]replayTick, len(layouts))
				for tick, layout := range layouts {
					ticks[tick] = replslotsReplayTick(190000, tick, layout)
				}
				out := runReplslotsReplay(t, ticks, order)
				samples := parseReplslotsReport(t, out)
				require.Len(t, samples, 2, "both first and boundary samples must be baselines")
				assertReplslotsSample(t, samples[0], 1, layouts[1], order)
				assertReplslotsSample(t, samples[1], 3, layouts[3], order)
				assertReplslotsReplayGolden(t, "report_record_replslots_pg19_mixed_"+direction+"_"+order, out)
			})
		}
	}
}

func Test_processData_ReplSlotsRejectsUnsupportedLayouts(t *testing.T) {
	for _, control := range []string{"near-miss-name", "near-miss-order", "ncols-inflated", "ncols-understated", "pg14-new", "pg18-new"} {
		t.Run(control, func(t *testing.T) {
			version := 190000
			if control == "pg14-new" {
				version = 140000
			} else if control == "pg18-new" {
				version = 180000
			}
			ticks := []replayTick{replslotsReplayTick(version, 0, "new"), replslotsReplayTick(version, 1, "new")}
			for i := range ticks {
				switch control {
				case "near-miss-name":
					ticks[i].cols[14] = "mem_exceeded_count"
				case "near-miss-order":
					ticks[i].cols[17], ticks[i].cols[18] = ticks[i].cols[18], ticks[i].cols[17]
				case "ncols-inflated":
					ticks[i].ncols = 20
				case "ncols-understated":
					ticks[i].ncols = 18
				}
			}
			config := replayConfig("replslots")
			out, err := runProcessDataOnTar(t, config, buildReplayTar(t, "replslots", ticks))
			require.Error(t, err)
			assert.Contains(t, err.Error(), "replslots")
			assert.NotContains(t, out, ", rate: ")
			assert.NotContains(t, out, "task04_alpha")
			assert.NotContains(t, out, "task04_zulu")
		})
	}
}

func Test_describeReplslotsPG19Fields(t *testing.T) {
	contracts := []struct {
		name, origin, semantics string
	}{
		{name: "mem_exceeded", origin: "mem_exceeded_count", semantics: `(?i)delta|per.interval|interval`},
		{name: "slotsync_skips", origin: "slotsync_skip_count", semantics: `(?i)delta|per.interval|interval`},
		{name: "skip_age", origin: "slotsync_last_skip", semantics: `(?i)snapshot|absolute|not.diff`},
		{name: "skip_reason", origin: "slotsync_skip_reason", semantics: `(?i)snapshot|absolute|not.diff`},
	}
	for _, contract := range contracts {
		t.Run(contract.name, func(t *testing.T) {
			_, row := describeRow(t, pgStatReplicationSlotsDescription, contract.name)
			fields := strings.Fields(row)
			require.Greater(t, len(fields), 3)
			assert.Equal(t, contract.origin, fields[2])
			assert.Regexp(t, contract.semantics, row)
		})
	}

	for _, reportType := range []string{"subscription", "recovery"} {
		t.Run("no_"+reportType+"_describe", func(t *testing.T) {
			var buf strings.Builder
			require.NoError(t, describeReport(&buf, reportType))
			assert.Equal(t, "unknown description requested", buf.String())
		})
	}
}
