package report

import (
	"archive/tar"
	"encoding/json"
	"fmt"
	"github.com/lesovsky/pgcenter/internal/align"
	"github.com/lesovsky/pgcenter/internal/query"
	"github.com/lesovsky/pgcenter/internal/stat"
	"github.com/lesovsky/pgcenter/internal/view"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config contains application settings.
type Config struct {
	Describe      bool
	ReportType    string
	InputFile     string
	TsStart       time.Time
	TsEnd         time.Time
	OrderColName  string
	OrderDesc     bool
	FilterColName string
	FilterRE      *regexp.Regexp
	RowLimit      int
	TruncLimit    int
}

const (
	// repeatHeaderAfter defines number of lines after which header should be printed again.
	repeatHeaderAfter = 20
)

var replslotsLegacyReplayCols = []string{
	"slot_name", "slot_type", "active", "wal_status", "retained,KiB", "safe,KiB",
	"spill_txns", "spill_count", "spill,KiB", "stream_txns", "stream_count", "stream,KiB",
	"total_txns", "total,KiB", "stats_age",
}

var replslotsPG19ReplayCols = []string{
	"slot_name", "slot_type", "active", "wal_status", "retained,KiB", "safe,KiB",
	"spill_txns", "spill_count", "spill,KiB", "stream_txns", "stream_count", "stream,KiB",
	"total_txns", "total,KiB", "mem_exceeded", "slotsync_skips", "skip_age", "skip_reason", "stats_age",
}

// RunMain is the main entry point for 'pgcenter report' sub-command.
func RunMain(c Config) error {
	app := newApp(c)

	// Print report description if requested.
	if c.Describe {
		return describeReport(app.writer, c.ReportType)
	}

	// Open file with statistics.
	f, err := os.Open(c.InputFile)
	if err != nil {
		return err
	}

	defer func() {
		err := f.Close()
		if err != nil {
			fmt.Printf("close file descriptor failed: %s, ignore", err)
		}
	}()

	// Print report header.
	err = printReportHeader(app.writer, app.config)
	if err != nil {
		return err
	}

	// Initialize tar reader.
	tr := tar.NewReader(f)

	// Start printing report.
	return app.doReport(tr)
}

// app defines application container with runtime dependencies.
type app struct {
	config Config
	view   view.View
	writer io.Writer
}

// newApp creates new 'pgcenter record' app.
func newApp(config Config) *app {
	views := view.New()
	v := views[config.ReportType]

	return &app{
		config: config,
		view:   v,
		writer: os.Stdout,
	}
}

// metadata defines metadata of stats snapshot
type metadata struct {
	version  int     // version reflects Postgres version
	ticks    float64 // CLK_TCK captured at recording time (sourced from sysinfo.* tar entry); informational under Option B
	cpuCount int     // local CPU count captured at recording time (sourced from sysinfo.* tar entry); informational under Option B
}

// data defines unit of stats portion transmitted through channel from stats reader to stats processor.
type data struct {
	ts   time.Time
	res  stat.PGresult
	meta metadata
}

// Read statistics file and create a report based on report settings
func (app *app) doReport(r *tar.Reader) error {
	c := app.config
	v := app.view

	dataCh := make(chan data)
	doneCh := make(chan struct{})
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		err := readTar(r, c, dataCh, doneCh)
		if err != nil {
			fmt.Println(err)
		}
		wg.Done()
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		err := processData(app, v, c, dataCh, doneCh)
		if err == nil {
			return
		}
		fmt.Println(err)

		// processData gave up before completing the handshake with readTar, which is still
		// sending on dataCh and will send on doneCh from its defer. Both channels are
		// unbuffered, so with no receiver left readTar blocks forever and wg.Wait() never
		// returns — the command would hang silently instead of exiting. Drain until readTar
		// is finished. This covers every error path out of processData, not only the newest.
		for {
			select {
			case <-dataCh:
			case <-doneCh:
				return
			}
		}
	}()

	wg.Wait()
	return nil
}

// readTar reads stats and metadata from tar stream and send it to data channel.
func readTar(r *tar.Reader, config Config, dataCh chan data, doneCh chan struct{}) error {
	var metaOK, statOK bool
	var meta metadata
	var res stat.PGresult

	defer func() { doneCh <- struct{}{} }()

	for {
		hdr, err := r.Next()
		if err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("advance read position failed: %w", err)
		}

		// Check filename - it has valid format and corresponds to requested report type.
		err = isFilenameOK(hdr.Name, config.ReportType)
		if err != nil {
			continue
		}

		// Check timestamp in filename, is it correct and is in requested report interval.
		ts, err := isFilenameTimestampOK(hdr.Name, config.TsStart, config.TsEnd)
		if err != nil {
			continue
		}

		// Read metadata from file.
		switch {
		case strings.HasPrefix(hdr.Name, "meta."):
			res, err := stat.NewPGresultFile(r, hdr.Size)
			if err != nil {
				return err
			}

			m, err := readMeta(res)
			if err != nil {
				return err
			}

			// Preserve any sysinfo fields already merged into the running
			// meta (sysinfo entry may have been read before meta in the tar).
			m.ticks = meta.ticks
			m.cpuCount = meta.cpuCount

			metaOK, meta = true, m
		case strings.HasPrefix(hdr.Name, "sysinfo."):
			// Read sysinfo blob: small JSON with ticks and cpu_count. Merged
			// into the metadata struct; does not gate the data channel send
			// (metaOK is set only by the meta.* branch — sysinfo is
			// supplementary under Option B).
			// Cap hdr.Size against the same limit as the meta/stat branches.
			// This is defense-in-depth / consistency, not a pre-allocation fix:
			// io.ReadAll grows the buffer by the bytes actually read (bounded
			// here by io.LimitReader), so it is not an allocation sink. Compared
			// strictly in int64 to avoid lossy conversions (gosec G115).
			if hdr.Size < 0 || hdr.Size > stat.MaxResultFileSize {
				return fmt.Errorf("result file size %d exceeds limit %d bytes", hdr.Size, stat.MaxResultFileSize)
			}
			buf, err := io.ReadAll(io.LimitReader(r, hdr.Size))
			if err != nil {
				return fmt.Errorf("read sysinfo entry %s failed: %w", hdr.Name, err)
			}
			var si stat.SysInfo
			if err := json.Unmarshal(buf, &si); err != nil {
				return fmt.Errorf("decode sysinfo entry %s failed: %w", hdr.Name, err)
			}
			meta.ticks = si.Ticks
			meta.cpuCount = si.CPUCount
		default:
			// Read stats from file.
			res, err = stat.NewPGresultFile(r, hdr.Size)
			if err != nil {
				return err
			}
			statOK = true
		}

		if !metaOK || !statOK {
			continue
		}

		// Send stats and meta, and reset flags.
		dataCh <- data{ts: ts, res: res, meta: meta}

		metaOK, statOK = false, false

	} // end for

	return nil
}

func validateReplayLayout(reportType string, d data) error {
	if reportType != "replslots" {
		return nil
	}
	if d.res.Ncols != len(d.res.Cols) {
		return fmt.Errorf("replslots replay dimension mismatch: declared Ncols %d, column list has %d entries", d.res.Ncols, len(d.res.Cols))
	}
	if slices.Equal(d.res.Cols, replslotsLegacyReplayCols) {
		return nil
	}
	if slices.Equal(d.res.Cols, replslotsPG19ReplayCols) {
		if d.meta.version < query.PostgresV19 {
			return fmt.Errorf("replslots replay 19-column layout requires PostgreSQL 19+, recorded version is %d", d.meta.version)
		}
		return nil
	}
	return fmt.Errorf("replslots replay has an unsupported column layout")
}

// processData receives stats from data channel and print it.
func processData(app *app, v view.View, config Config, dataCh chan data, doneCh chan struct{}) error {
	var prevMeta metadata
	var prevStat stat.PGresult
	var prevTs time.Time
	linesPrinted := repeatHeaderAfter // initial value means print header at the beginning of all output
	orderConfigured := false          // flag tells about order is not configured.
	warningChecked := false           // one-shot guard for procpidstat IO/iodelay availability warnings
	anyDataPrinted := false           // tracks whether at least one data row was printed; used to emit no-data INFO for procpidstat

	// Screen's default sort key, taken while the view still carries the seed from
	// view.New(). Restored on a layout boundary: if the requested -o column is
	// absent from the new layout, getColumnIndex fails and re-arming the latch
	// alone would leave OrderKey pointing at an index resolved against the old one.
	seedOrderKey, seedOrderDesc := v.OrderKey, v.OrderDesc

	// waiting for stats, or message about reader is done
	for {
		select {
		case d := <-dataCh:
			if err := validateReplayLayout(config.ReportType, d); err != nil {
				return err
			}

			// If previous stats snapshot is not defined, copy current to previous.
			// Usually this occurs when reading first stat sample at startup.

			// A recorded server-version or column-layout change also discards previous.
			// The first sample merely has nothing to diff against, while a layout boundary
			// requires dropping every piece of state derived from the previous layout.
			layoutChanged := prevStat.Valid && (prevMeta.version != d.meta.version || !slices.Equal(prevStat.Cols, d.res.Cols))
			if !prevStat.Valid || layoutChanged {
				prevMeta = d.meta
				prevStat = d.res
				prevTs = d.ts

				views := view.Views{
					config.ReportType: v,
				}
				err := views.Configure(query.Options{
					Version: d.meta.version,
				})
				if err != nil {
					return err
				}

				v = views[config.ReportType]
				if config.ReportType == "replslots" && d.meta.version >= query.PostgresV19 && slices.Equal(d.res.Cols, replslotsLegacyReplayCols) {
					v.QueryTmpl = query.PgStatReplicationSlots
					v.Ncols = len(replslotsLegacyReplayCols)
					v.DiffIntvl = [2]int{6, 13}
				}

				// Configure rewrites the query, not the rendering state, so the
				// layout of the version just left behind would otherwise survive
				// into the samples of the new one.
				if layoutChanged {
					// Lowering Aligned is what forces the recompute: formatStatSample
					// then rewrites ColsWidth and Cols unconditionally. The stale pair is
					// cleared alongside it so nothing reading v between here and the next
					// sample can pick up the previous layout — hygiene, not a dependency
					// of any current caller.
					v.Aligned = false
					v.Cols = nil
					v.ColsWidth = nil

					// repeatHeaderAfter, not zero: the counter means "lines printed
					// since the last header", so the seed value asks for the header
					// immediately (see its initialisation above).
					linesPrinted = repeatHeaderAfter

					// Re-resolve -o against the new column list on the next sample, and
					// meanwhile fall back to the screen's default key: the requested
					// column may be absent from the new layout, in which case the latch
					// stays down and nothing else would displace the stale index.
					orderConfigured = false
					v.OrderKey = seedOrderKey
					v.OrderDesc = seedOrderDesc
				}

				continue
			}

			// One-shot WARNING check for procpidstat: inspect raw current
			// result (not the computed diff) for empty IO / iodelay columns.
			// The "" sentinel is the only signal that the recorder dropped
			// IO/iodelay readings due to permissions or kernel availability.
			if !warningChecked && config.ReportType == "procpidstat" {
				if err := emitProcPidStatAvailabilityWarnings(app.writer, d.res); err != nil {
					return err
				}
				warningChecked = true
			}

			// Calculate interval and rate.
			// Interval defines number of seconds used for calculating rate values.
			// Rate is not used in calculations and printed on info header.
			interval := d.ts.Sub(prevTs)
			var itv int
			var rate time.Duration
			if interval < time.Second {
				itv = 1
				rate = interval
			} else {
				itv = int(interval / time.Second)
				rate = time.Second
			}

			// When first data read, list of columns is known and it is possible to set up order.
			if config.OrderColName != "" && !orderConfigured {
				if idx, ok := getColumnIndex(d.res.Cols, config.OrderColName); ok {
					v.OrderKey = idx
					v.OrderDesc = config.OrderDesc
					orderConfigured = true
				}
			}

			// Calculate delta between current and previous stats snapshots.
			diffStat, err := countDiff(d.res, prevStat, itv, v)
			if err != nil {
				return err
			}

			// Format the stat
			formatStatSample(&diffStat, &v, config)

			// print header after every Nth lines
			linesPrinted, err = printStatHeader(app.writer, linesPrinted, v)
			if err != nil {
				return err
			}

			// print the stats - calculated delta between previous and current stats snapshots
			n, err := printStatSample(app.writer, &diffStat, v, config, d.ts, rate)
			if err != nil {
				return err
			}
			linesPrinted += n
			if n > 0 {
				anyDataPrinted = true
			}

			// Swap previous with current
			prevStat = d.res
			prevTs = d.ts
		case <-doneCh:
			close(dataCh)
			// When running `report -N` against a tar that contains no
			// procpidstat entries (older recordings, recorder ran in remote
			// mode, etc.), emit an INFO line so the user knows the archive
			// is valid but carries no procpidstat data. linesPrinted cannot
			// be used here — it is seeded with repeatHeaderAfter (20), not 0.
			if !anyDataPrinted && config.ReportType == "procpidstat" {
				if _, err := fmt.Fprint(app.writer, "INFO: no procpidstat data in this archive\n"); err != nil {
					return err
				}
			}
			return nil
		}
	}
}

// emitProcPidStatAvailabilityWarnings inspects the first procpidstat result
// for empty IO / iodelay columns and writes a WARNING line per affected
// column group. A column is considered "unavailable" when every row's value
// at the given index is an empty string with Valid=true — the sentinel the
// recorder stores when /proc/<pid>/io is unreadable or delayacct is off.
// Empty results (Nrows == 0) emit no warnings. Called at most once per
// report run.
func emitProcPidStatAvailabilityWarnings(w io.Writer, res stat.PGresult) error {
	if res.Nrows == 0 {
		return nil
	}
	if res.Ncols <= stat.ColIODelayTotalS {
		return nil
	}

	allEmpty := func(col int) bool {
		for _, row := range res.Values {
			if col >= len(row) {
				return false
			}
			cell := row[col]
			if !cell.Valid || cell.String != "" {
				return false
			}
		}
		return true
	}

	if allEmpty(stat.ColReadTotalKiB) || allEmpty(stat.ColWriteTotalKiB) {
		if _, err := fmt.Fprint(w, "WARNING: IO stats unavailable in recorded data\n"); err != nil {
			return err
		}
	}
	if allEmpty(stat.ColIODelayTotalS) {
		if _, err := fmt.Fprint(w, "WARNING: iodelay stats unavailable in recorded data\n"); err != nil {
			return err
		}
	}
	return nil
}

// readMeta creates metadata object from stat.PGresult.
// The metadata query SelectCommonProperties had 7 columns before cbfa0a4 (without
// shared_preload_libraries) and 8 columns after. Accept any result with at least 2
// columns so that tar files recorded with either version can be read.
func readMeta(res stat.PGresult) (metadata, error) {
	if res.Nrows != 1 || res.Ncols < 2 {
		return metadata{}, fmt.Errorf("invalid result")
	}

	version, err := strconv.ParseInt(res.Values[0][1].String, 10, 64)
	if err != nil {
		return metadata{}, err
	}

	return metadata{version: int(version)}, nil
}

// isFilenameOK checks filename format.
func isFilenameOK(name string, report string) error {
	s := strings.Split(name, ".")

	// File name should be in the format: 'report_type.timestamp.json'.
	if len(s) != 4 {
		return fmt.Errorf("bad file name format %s, skip", name)
	}

	// Check the filename corresponds to user-requested report or metadata.
	// "sysinfo" is treated as supplementary metadata under Option B and is
	// merged into the metadata struct alongside the meta.* version.
	if s[0] != report && s[0] != "meta" && s[0] != "sysinfo" {
		return fmt.Errorf("skip sample")
	}

	return nil
}

// isFilenameTimestampOK validates that timestamp in filename is valid and is in interval.
func isFilenameTimestampOK(name string, start, end time.Time) (time.Time, error) {
	s := strings.Split(name, ".")

	// File name should be in the format: 'report_type.timestamp.ms.json'
	if len(s) != 4 {
		return time.Time{}, fmt.Errorf("bad file name format %s, skip", name)
	}

	// Calculate timestamp when stats were recorded, parse timestamp considering it is in local timezone.
	ts, err := time.ParseInLocation("20060102T150405.000", s[1]+"."+s[2], time.Now().Location())
	if err != nil {
		return time.Time{}, err
	}

	// skip snapshots if they're outside of the requested time interval
	if ts.Before(start) || ts.After(end) {
		return time.Time{}, fmt.Errorf("out of the requested interval")
	}

	return ts, nil
}

// countDiff compares two stat samples and produce differential sample.
func countDiff(curr, prev stat.PGresult, interval int, v view.View) (stat.PGresult, error) {
	var diff stat.PGresult

	diff, err := stat.Compare(curr, prev, interval, v.DiffIntvl, v.OrderKey, v.OrderDesc, v.UniqueKey)
	if err != nil {
		return stat.PGresult{}, err
	}

	return diff, nil
}

// getColumnIndex return index of specified column in set of columns.
func getColumnIndex(cols []string, colname string) (int, bool) {
	if colname == "" {
		return -1, false
	}

	for i, val := range cols {
		if val == colname {
			return i, true
		}
	}
	return -1, false
}

// formatStatSample does formatting of stat sample.
func formatStatSample(d *stat.PGresult, view *view.View, c Config) {
	if view.Aligned {
		return
	}

	// align values for printing, use dynamic aligning
	widthes, cols := align.SetAlign(*d, c.TruncLimit, true)
	view.ColsWidth = widthes
	view.Cols = cols
	view.Aligned = true
}

// printReportHeader prints report header.
func printReportHeader(w io.Writer, c Config) error {
	tmpl := "INFO: reading from %s\n" +
		"INFO: report %s\n" +
		"INFO: start from: %s, to: %s\n"
	msg := fmt.Sprintf(tmpl,
		c.InputFile,
		c.ReportType,
		c.TsStart.Format("2006-01-02 15:04:05 MST"),
		c.TsEnd.Format("2006-01-02 15:04:05 MST"),
	)

	_, err := fmt.Fprint(w, msg)
	if err != nil {
		return err
	}
	return nil
}

// printStatHeader periodically prints names of stats columns
func printStatHeader(w io.Writer, printedNum int, v view.View) (int, error) {
	if printedNum < repeatHeaderAfter || !v.Aligned {
		return printedNum, nil
	}

	for i, name := range v.Cols {
		_, err := fmt.Fprintf(w, "\033[%d;%dm%-*s\033[0m", 37, 1, v.ColsWidth[i]+2, name)
		if err != nil {
			return 0, err
		}
	}

	_, err := fmt.Fprintf(w, "\n")
	if err != nil {
		return 0, err
	}
	return 0, nil
}

// printStatSample prints given stats
func printStatSample(w io.Writer, res *stat.PGresult, view view.View, c Config, ts time.Time, interval time.Duration) (int, error) {
	// print stats values
	var printFirst = true // every first line in the snapshot should begin with timestamp when stats were taken
	var linesPrinted int  // count lines printed per snapshot (for limiting purposes)
	var printedNum int

	// loop through the rows, check for filtered values and print if values are satisfied
	for colnum, rownum := 0, 0; rownum < res.Nrows; rownum, colnum = rownum+1, 0 {
		var doPrint = true // assume the filtering is disabled by default and row should be printed

		// if filtering (grep) is enabled, a target column should be found and check values
		// if value doesn't match, skip it and proceed to next row
		if c.FilterColName != "" {
			// if filter enabled, use pessimistic approach and considering the value will not match
			doPrint = false
			for idx, colname := range res.Cols {
				if colname == c.FilterColName {
					if c.FilterRE.MatchString(res.Values[rownum][idx].String) {
						doPrint = true // value matched, so print the whole row
						break
					}
				}
			}
		}

		// print the row
		if doPrint {
			header := fmt.Sprintf("%s, rate: %s\n", ts.Format("2006/01/02 15:04:05"), interval.String())
			if printFirst {
				_, err := fmt.Fprint(w, header)
				if err != nil {
					return 0, err
				}
				printFirst = false
			}

			for i := range res.Cols {
				// truncate values that longer than column width
				valuelen := len(res.Values[rownum][colnum].String)
				if valuelen > view.ColsWidth[i] {
					width := view.ColsWidth[i]
					// ColsWidth is a map, so a column the alignment never saw reads as 0
					// instead of failing. Mirror top/printDataCell: report the error and
					// leave the cell unprinted rather than slicing value[:-1].
					if width <= 0 {
						return 0, fmt.Errorf("zero or negative width, skip")
					}

					// truncate value up to column width and replace last character with '~' symbol
					res.Values[rownum][colnum].String = res.Values[rownum][colnum].String[:width-1] + "~"
				}

				// last col with no truncation of not specified otherwise
				if i != len(res.Cols)-1 {
					_, err := fmt.Fprintf(w, "%-*s", view.ColsWidth[i]+2, res.Values[rownum][colnum].String)
					if err != nil {
						return 0, err
					}
				} else {
					_, err := fmt.Fprintf(w, "%s", res.Values[rownum][colnum].String)
					if err != nil {
						return 0, err
					}
				}

				colnum++
			}

			_, err := fmt.Fprintf(w, "\n")
			if err != nil {
				return 0, err
			}
			printedNum++

			// check number of printed lines, if limit is reached skip remaining rows and proceed to a next stats file
			if linesPrinted++; c.RowLimit > 0 && linesPrinted >= c.RowLimit {
				break
			}
		} // end if
	} // end for

	return printedNum, nil
}

// doDescribe shows detailed description of the requested stats
func describeReport(w io.Writer, report string) error {
	m := map[string]string{
		"databases_general":   pgStatDatabaseGeneralDescription,
		"databases_sessions":  pgStatDatabaseSessionsDescription,
		"activity":            pgStatActivityDescription,
		"replication":         pgStatReplicationDescription,
		"tables":              pgStatTablesDescription,
		"indexes":             pgStatIndexesDescription,
		"functions":           pgStatFunctionsDescription,
		"wal":                 pgStatWALDescription,
		"archiver":            pgStatArchiverDescription,
		"sizes":               pgStatSizesDescription,
		"progress_vacuum":     pgStatProgressVacuumDescription,
		"progress_cluster":    pgStatProgressClusterDescription,
		"progress_index":      pgStatProgressCreateIndexDescription,
		"progress_analyze":    pgStatProgressAnalyzeDescription,
		"progress_basebackup": pgStatProgressBasebackupDescription,
		"progress_copy":       pgStatProgressCopyDescription,
		"statements_timings":  pgStatStatementsTimingsDescription,
		"statements_general":  pgStatStatementsGeneralDescription,
		"statements_io":       pgStatStatementsIODescription,
		"statements_local":    pgStatStatementsLocalDescription,
		"statements_temp":     pgStatStatementsTempDescription,
		"statements_wal":      pgStatStatementsWalDescription,
		"statements_jit":      pgStatStatementsJITDescription,
		"bgwriter":            pgStatBgwriterDescription,
		"replslots":           pgStatReplicationSlotsDescription,
		"stat_io":             pgStatIODescription,
		"stat_io_time":        pgStatIOTimeDescription,
		"procpidstat":         procPidStatDescription,
	}

	if description, ok := m[report]; ok {
		_, err := fmt.Fprint(w, description)
		if err != nil {
			return err
		}
	} else {
		_, err := fmt.Fprint(w, "unknown description requested")
		if err != nil {
			return err
		}
	}

	return nil
}
