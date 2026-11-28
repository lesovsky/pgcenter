package view

import (
	"github.com/lesovsky/pgcenter/internal/query"
	"regexp"
	"time"
)

// View describes how stats received from Postgres should be displayed.
type View struct {
	Name                  string                 // View name
	MinRequiredVersion    int                    // Minimum required Postgres version
	QueryTmpl             string                 // Query template used for making particular query.
	Query                 string                 // Query based on template and runtime options.
	DiffIntvl             [2]int                 // Columns interval for diff
	Cols                  []string               // Columns names
	Ncols                 int                    // Number of columns returned by query, used as a right border for OrderKey
	OrderKey              int                    // Index of column used for order
	OrderDesc             bool                   // Order direction: descending (true) or ascending (false)
	OrderSecondaryEnabled bool                   // When true, equal primary keys are ordered by OrderSecondaryKey.
	OrderSecondaryKey     int                    // Index of the optional secondary sort column.
	OrderSecondaryDesc    bool                   // Secondary order direction: descending (true) or ascending (false).
	UniqueKey             int                    // index of column used as unique key when comparing rows during diffs, by default it's zero which is OK in almost all views
	ColsWidth             map[int]int            // Width used for columns and control an aligning
	Aligned               bool                   // Flag shows aligning is calculated or not
	Msg                   string                 // Show this text in Cmdline when switching to this view
	Filters               map[int]*regexp.Regexp // Filter patterns: key is the column index, value - regexp pattern
	Refresh               time.Duration          // Number of seconds between update view.
	ShowExtra             int                    // Specifies extra stats should be enabled on the view.
	CollectExtra          int                    // Specifies non-SQL enrichment kind for Collector.Update(); 0 means no enrichment.
	Verbose               bool                   // When true, the system/Postgres summary panels render in verbose mode. Rides viewCh to the collector; zero value (false) keeps the compact layout.
	IOAvailable           bool                   // True when /proc/[pid]/io is readable; carries the capability flag to the Collector.
	DelayAcctAvailable    bool                   // True when /proc/sys/kernel/task_delayacct == "1"; enables iodelay columns in procpidstat view.
	NotRecordable         bool                   // When true, record/record.go:filterViews() skips this view.
}

// Views is a list of all used context units.
type Views map[string]View

// New returns set of predefined views.
func New() Views {
	return map[string]View{
		"activity": {
			Name:      "activity",
			QueryTmpl: query.PgStatActivityDefault,
			DiffIntvl: [2]int{0, 0},
			Ncols:     14,
			OrderKey:  0,
			OrderDesc: true,
			ColsWidth: map[int]int{},
			Msg:       "Show activity statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"replication": {
			Name:      "replication",
			QueryTmpl: query.PgStatReplicationDefault,
			DiffIntvl: [2]int{6, 6},
			Ncols:     15,
			OrderKey:  0,
			OrderDesc: true,
			ColsWidth: map[int]int{},
			Msg:       "Show replication statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"databases_general": {
			Name:      "databases_general",
			QueryTmpl: query.PgStatDatabaseGeneralDefault,
			DiffIntvl: [2]int{2, 17},
			Ncols:     18,
			OrderKey:  0,
			OrderDesc: true,
			ColsWidth: map[int]int{},
			Msg:       "Show databases general statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"databases_sessions": {
			Name:               "databases_sessions",
			MinRequiredVersion: query.PostgresV14,
			QueryTmpl:          query.PgStatDatabaseSessionsDefault,
			DiffIntvl:          [2]int{5, 11},
			Ncols:              12,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show databases sessions statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"tables": {
			Name:      "tables",
			QueryTmpl: query.PgStatTablesDefault,
			DiffIntvl: [2]int{1, 18},
			Ncols:     19,
			OrderKey:  0,
			OrderDesc: true,
			ColsWidth: map[int]int{},
			Msg:       "Show tables statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"indexes": {
			Name:      "indexes",
			QueryTmpl: query.PgStatIndexesDefault,
			DiffIntvl: [2]int{1, 5},
			Ncols:     6,
			OrderKey:  0,
			OrderDesc: true,
			ColsWidth: map[int]int{},
			Msg:       "Show indexes statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"autovacuum_scores": {
			Name:               "autovacuum_scores",
			MinRequiredVersion: query.PostgresV19,
			QueryTmpl:          query.PgStatAutovacuumScoresDefault,
			DiffIntvl:          [2]int{0, 0},
			Ncols:              11,
			OrderKey:           1,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show autovacuum scores",
			Filters:            map[int]*regexp.Regexp{},
			NotRecordable:      true,
		},
		"sizes": {
			Name:      "sizes",
			QueryTmpl: query.PgTablesSizesDefault,
			DiffIntvl: [2]int{7, 11},
			Ncols:     12,
			OrderKey:  0,
			OrderDesc: true,
			ColsWidth: map[int]int{},
			Msg:       "Show tables sizes statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"functions": {
			Name:      "functions",
			QueryTmpl: query.PgStatFunctionsDefault,
			DiffIntvl: [2]int{3, 3},
			Ncols:     8,
			OrderKey:  0,
			OrderDesc: true,
			ColsWidth: map[int]int{},
			Msg:       "Show functions statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"wal": {
			Name:               "wal",
			MinRequiredVersion: query.PostgresV14,
			QueryTmpl:          query.PgStatWALPG14,
			DiffIntvl:          [2]int{2, 9},
			Ncols:              11,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show WAL statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"archiver": {
			Name:               "archiver",
			MinRequiredVersion: query.PostgresV14,
			QueryTmpl:          query.PgStatArchiverDefault,
			DiffIntvl:          [2]int{0, 0},
			Ncols:              9,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show archiver statistics (requires archive_mode=on)",
			Filters:            map[int]*regexp.Regexp{},
		},
		"bgwriter": {
			Name:               "bgwriter",
			MinRequiredVersion: query.PostgresV14,
			QueryTmpl:          query.PgStatBgwriterPG14,
			DiffIntvl:          [2]int{3, 10},
			Ncols:              12,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show bgwriter / checkpointer statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"replslots": {
			Name:               "replslots",
			MinRequiredVersion: query.PostgresV14,
			QueryTmpl:          query.PgStatReplicationSlots,
			DiffIntvl:          [2]int{6, 13},
			Ncols:              15,
			OrderKey:           4,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show replication slots statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"subscription": {
			Name:                  "subscription",
			MinRequiredVersion:    query.PostgresV15,
			QueryTmpl:             query.PgStatSubscriptionStatsPG15,
			DiffIntvl:             [2]int{2, 3},
			Ncols:                 5,
			OrderKey:              2,
			OrderDesc:             true,
			OrderSecondaryEnabled: true,
			OrderSecondaryKey:     0,
			OrderSecondaryDesc:    false,
			UniqueKey:             1,
			ColsWidth:             map[int]int{},
			Msg:                   "Show subscription statistics",
			Filters:               map[int]*regexp.Regexp{},
			NotRecordable:         true,
		},
		"recovery": {
			Name:               "recovery",
			MinRequiredVersion: query.PostgresV19,
			QueryTmpl:          query.PgStatRecoveryPG19,
			DiffIntvl:          [2]int{0, 0},
			Ncols:              10,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show recovery statistics (visible in recovery with pg_read_all_stats)",
			Filters:            map[int]*regexp.Regexp{},
			NotRecordable:      true,
		},
		"stat_io": {
			Name:               "stat_io",
			MinRequiredVersion: query.PostgresV16,
			QueryTmpl:          query.PgStatIOPG16,
			DiffIntvl:          [2]int{4, 14},
			Ncols:              16,
			OrderKey:           4,
			OrderDesc:          true,
			UniqueKey:          0,
			ColsWidth:          map[int]int{},
			Msg:                "Show pg_stat_io operations statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"stat_io_time": {
			Name:               "stat_io_time",
			MinRequiredVersion: query.PostgresV16,
			QueryTmpl:          query.PgStatIOTime,
			DiffIntvl:          [2]int{4, 8},
			Ncols:              10,
			OrderKey:           4,
			OrderDesc:          true,
			UniqueKey:          0,
			ColsWidth:          map[int]int{},
			Msg:                "Show pg_stat_io timings statistics (requires track_io_timing=on)",
			Filters:            map[int]*regexp.Regexp{},
		},
		"statements_timings": {
			Name:      "statements_timings",
			QueryTmpl: query.PgStatStatementsTimingPG13,
			DiffIntvl: [2]int{6, 10},
			Ncols:     13,
			OrderKey:  0,
			OrderDesc: true,
			UniqueKey: 11,
			ColsWidth: map[int]int{},
			Msg:       "Show statements timings statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"statements_general": {
			Name:      "statements_general",
			QueryTmpl: query.PgStatStatementsGeneralDefault,
			DiffIntvl: [2]int{4, 5},
			Ncols:     8,
			OrderKey:  0,
			OrderDesc: true,
			UniqueKey: 6,
			ColsWidth: map[int]int{},
			Msg:       "Show statements general statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"statements_io": {
			Name:      "statements_io",
			QueryTmpl: query.PgStatStatementsIoDefault,
			DiffIntvl: [2]int{6, 10},
			Ncols:     13,
			OrderKey:  0,
			OrderDesc: true,
			UniqueKey: 11,
			ColsWidth: map[int]int{},
			Msg:       "Show statements IO statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"statements_jit": {
			Name:               "statements_jit",
			MinRequiredVersion: query.PostgresV15,
			QueryTmpl:          query.PgStatStatementsJITPG15,
			DiffIntvl:          [2]int{6, 10},
			Ncols:              13,
			OrderKey:           2,
			OrderDesc:          true,
			UniqueKey:          11,
			ColsWidth:          map[int]int{},
			Msg:                "Show statements JIT compilation statistics (no rows when jit=off)",
			Filters:            map[int]*regexp.Regexp{},
		},
		"statements_temp": {
			Name:      "statements_temp",
			QueryTmpl: query.PgStatStatementsTempDefault,
			DiffIntvl: [2]int{4, 6},
			Ncols:     9,
			OrderKey:  0,
			OrderDesc: true,
			UniqueKey: 7,
			ColsWidth: map[int]int{},
			Msg:       "Show statements temp files statistics",
			Filters:   map[int]*regexp.Regexp{},
		},
		"statements_local": {
			Name:      "statements_local",
			QueryTmpl: query.PgStatStatementsLocalDefault,
			DiffIntvl: [2]int{6, 10},
			Ncols:     13,
			OrderKey:  0,
			OrderDesc: true,
			UniqueKey: 11,
			ColsWidth: map[int]int{},
			Msg:       "Show statements temp tables statistics (local IO)",
			Filters:   map[int]*regexp.Regexp{},
		},
		"statements_wal": {
			Name:               "statements_wal",
			MinRequiredVersion: query.PostgresV13,
			QueryTmpl:          query.PgStatStatementsWalDefault,
			DiffIntvl:          [2]int{3, 6},
			Ncols:              9,
			OrderKey:           0,
			OrderDesc:          true,
			UniqueKey:          7,
			ColsWidth:          map[int]int{},
			Msg:                "Show statements WAL statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"progress_vacuum": {
			Name:               "progress_vacuum",
			MinRequiredVersion: query.PostgresV96,
			QueryTmpl:          query.PgStatProgressVacuumDefault,
			DiffIntvl:          [2]int{10, 11},
			Ncols:              13,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show vacuum progress statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"progress_cluster": {
			Name:               "progress_cluster",
			MinRequiredVersion: query.PostgresV12,
			QueryTmpl:          query.PgStatProgressClusterDefault,
			DiffIntvl:          [2]int{10, 11},
			Ncols:              13,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show cluster/vacuum full progress statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"progress_copy": {
			Name:               "progress_copy",
			MinRequiredVersion: query.PostgresV14,
			QueryTmpl:          query.PgStatProgressCopyDefault,
			DiffIntvl:          [2]int{0, 0},
			Ncols:              14,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show COPY progress statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"progress_index": {
			Name:               "progress_index",
			MinRequiredVersion: query.PostgresV12,
			QueryTmpl:          query.PgStatProgressCreateIndexDefault,
			DiffIntvl:          [2]int{0, 0},
			Ncols:              14,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show create index/reindex progress statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"progress_analyze": {
			Name:               "progress_analyze",
			MinRequiredVersion: query.PostgresV13,
			QueryTmpl:          query.PgStatProgressAnalyzeDefault,
			DiffIntvl:          [2]int{0, 0},
			Ncols:              12,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show analyze progress statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"progress_basebackup": {
			Name:               "progress_basebackup",
			MinRequiredVersion: query.PostgresV13,
			QueryTmpl:          query.PgStatProgressBasebackupDefault,
			DiffIntvl:          [2]int{9, 9},
			Ncols:              11,
			OrderKey:           0,
			OrderDesc:          true,
			ColsWidth:          map[int]int{},
			Msg:                "Show basebackup progress statistics",
			Filters:            map[int]*regexp.Regexp{},
		},
		"procpidstat": {
			Name:      "procpidstat",
			QueryTmpl: query.PgStatActivityProcPidStat,
			DiffIntvl: [2]int{0, 0},
			Ncols:     19,
			OrderKey:  0,
			OrderDesc: false,
			ColsWidth: map[int]int{},
			Msg:       "Show per-process system stats",
			Filters:   map[int]*regexp.Regexp{},
		},
	}
}

// Configure performs adjusting of queries accordingly to Postgres version.
//
//	IN opts Options: struct with additional Postgres properties required for formatting necessary queries
//	IN gucTrackCommitTS string: value of track_commit_timestamp GUC (on/off)
func (v Views) Configure(opts query.Options) error {
	var track bool
	if opts.GucTrackCommitTS == "on" {
		track = true
	}
	for k, view := range v {
		switch k {
		case "activity":
			view.QueryTmpl, view.Ncols = query.SelectStatActivityQuery(opts.Version)
			v[k] = view
		case "replication":
			view.QueryTmpl, view.Ncols = query.SelectStatReplicationQuery(opts.Version, track)
			v[k] = view
		case "databases_general":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatDatabaseGeneralQuery(opts.Version)
			v[k] = view
		case "tables":
			// Load-bearing on PG 19: the static entry intentionally keeps the PG 18-and-older
			// layout, while the selector widens Ncols so the trailing stats_age stays sortable.
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatTablesQuery(opts.Version)
			v[k] = view
		case "indexes":
			// Load-bearing for the same PG 19 layout change as tables, not a drift-only guard.
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatIndexesQuery(opts.Version)
			v[k] = view
		case "autovacuum_scores":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatAutovacuumScoresQuery(opts.Version)
			v[k] = view
		case "statements_timings":
			view.QueryTmpl = query.SelectStatStatementsTimingQuery(opts.Version)
			v[k] = view
		case "statements_jit":
			view.QueryTmpl, view.Ncols, view.DiffIntvl, view.UniqueKey = query.SelectStatStatementsJITQuery(opts.Version)
			v[k] = view
		case "wal":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatWALQuery(opts.Version)
			v[k] = view
		case "archiver":
			// Version-independent today: the selector returns the same three values the static
			// entry carries, so this case is functionally a no-op. It is kept for symmetry with
			// stat_io_time (also version-independent) and so a future version branch stays
			// confined to query/archiver.go on the production side.
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatArchiverQuery(opts.Version)
			v[k] = view
		case "bgwriter":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatBgwriterQuery(opts.Version)
			v[k] = view
		case "replslots":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatReplicationSlotsQuery(opts.Version)
			v[k] = view
		case "subscription":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatSubscriptionStatsQuery(opts.Version)
			v[k] = view
		case "recovery":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatRecoveryQuery(opts.Version)
			v[k] = view
		case "stat_io":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatIOQuery(opts.Version)
			v[k] = view
		case "stat_io_time":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatIOTimeQuery(opts.Version)
			v[k] = view
		case "progress_vacuum":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatProgressVacuumQuery(opts.Version)
			v[k] = view
		case "progress_analyze":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatProgressAnalyzeQuery(opts.Version)
			v[k] = view
		case "progress_basebackup":
			view.QueryTmpl, view.Ncols, view.DiffIntvl = query.SelectStatProgressBasebackupQuery(opts.Version)
			v[k] = view
		}
	}

	// Build query texts based on templates.
	for k, view := range v {
		q, err := query.Format(view.QueryTmpl, opts)
		if err != nil {
			return err
		}
		view.Query = q
		v[k] = view
	}

	return nil
}

// VersionOK tests current version of Postgres is suitable for view.
func (v View) VersionOK(version int) bool {
	return version >= v.MinRequiredVersion
}
