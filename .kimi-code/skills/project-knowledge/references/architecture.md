# pgcenter — Architecture

## Package Layout

```
cmd/
  pgcenter.go         # root cobra command
  top/, record/, report/, profile/, config/  # subcommands

internal/
  postgres/           # PG connection, query execution, test helpers
  query/              # SQL query templates per stats view (version-aware)
  stat/               # stats collection, diff computation, CPUStat etc.
  view/               # TUI view definitions (columns, sort, filters)
  align/              # column width alignment
  pretty/             # human-readable formatting (bytes, intervals)
  math/               # rate calculation utilities
  version/            # version string injected via ldflags

top/                  # top command implementation (TUI logic)
record/, report/      # record/report command implementations
profile/              # wait events profiler
config/               # config command implementation
```

## Data Flow (top command)

```
postgres connection
  → query/         version-aware SQL template → formatted query
  → stat/          collect → compute diff vs previous sample
  → view/          apply column layout, sort, filter
  → gocui TUI      render to terminal
```

## Per-process System Stats (procpidstat view)

The `"procpidstat"` view (`Shift+S`) is a hybrid: it runs a 7-column `pg_stat_activity` SQL query, then enriches each row with procfs metrics from `/proc/[pid]/stat` and `/proc/[pid]/io`, producing a **19-column** `PGresult`. This enrichment is local-only (procfs is not available over remote connections).

Columns: pid, datname, usename, state, wait_etype, wait_event (SQL), accumulated CPU (`all_total,s`, `us_total,s`, `sy_total,s`), accumulated IO (`read_total,KiB`, `write_total,KiB`), accumulated iodelay (`iodelay_total,s`), CPU rates (`%all`, `%us`, `%sy`), IO rates (`read,KiB/s`, `write,KiB/s`), iodelay rate (`%iodelay`), query (SQL).

**CollectExtra mechanism:** `view.View.CollectExtra int` carries a typed constant (`CollectProcPidStat = 6`) from the `switchViewToProcPidStat` handler through `viewCh` to `Collector.Update()`. The collector checks `view.CollectExtra` directly — not via `ToggleCollectExtra` — so `top/stat.go:collectStat()` maintains a separate `prevCollectExtra` variable to call `c.Reset()` on view switches.

**Availability probes** (both run once at `Shift+S`, stored in `view.View`):
- `stat.CheckIOAvailable(pid int)` — opens `/proc/[pid]/io` for a real PG backend PID. Must use an actual backend PID, not `/proc/self/io` (always readable by the owner, giving a false positive). Sets `v.IOAvailable`.
- `stat.CheckDelayAcctAvailable()` — reads `/proc/sys/kernel/task_delayacct` (4-byte bounded read). Returns true iff content is `"1"`. Sets `v.DelayAcctAvailable`. No PID needed — it's a kernel sysctl.

When a probe fails, the corresponding columns render as `""`. `switchViewToProcPidStat` uses a 4-branch `if/else` for `printCmdline` covering all combinations of IO × delayacct availability (mutual exclusion — exactly one call per code path).

**iodelay source:** `/proc/[pid]/stat` field 42 (`delayacct_blkio_ticks`, `suffix[39]` after stripping pid and comm). Requires `CONFIG_TASK_DELAY_ACCT=y`. `%iodelay` is NOT normalized by `runtime.NumCPU()` — it is wall-clock blocked time, not CPU utilization.

**MVC split (003-feat-procpidstat-record-report):** `buildProcPidResult` (exported: `BuildProcPidResult`) is composed of two private functions: `buildProcPidResultRaw` (assembles 19-col PGresult with raw float strings in cols 6–11: jiffies for CPU, bytes for IO, ticks for iodelay) and `formatProcPidResultForDisplay` (converts cols 6–11 to display strings: `HH:MM:SS`, KiB). The TUI uses `BuildProcPidResult` directly; the recorder stores the display-ready result. Also exported: `ReadProcPidStat`, `ReadProcPidIO`, `GetSysticksLocal` (calls `getconf CLK_TCK`), `SysInfo{Ticks float64, CPUCount int}`.

**procpidstat in record/report (003-feat-procpidstat-record-report):** The recorder enriches procpidstat per-tick using the same map-rotation protocol as `Collector.Update()`. `tarRecorder` is stateful: it holds `prevProcPidStats`, `currProcPidStats`, `prevProcPidIO`, `currProcPidIO` maps and `lastCollect` timestamp across ticks. Each tick produces one `procpidstat.TIMESTAMP.json` (19-col display PGresult) and one `sysinfo.TIMESTAMP.json` (`SysInfo` JSON). Local/remote gate lives in `record.app.setup()` via `db.Local` (`isLocalhost()` check in `postgres.Connect`): if remote, `procpidstat` is removed from views before recording and an INFO message is printed. Report uses `DiffIntvl=[0,0]` (pass-through, same pattern as `activity` view) — rates are pre-computed by the recorder. `report -N` (`--proc-stats`) flag activates procpidstat report; `-d -N` shows describe.

## PostgreSQL Version Handling

Stats views change between PG versions. Version detection at connect time via `SELECT version()`.

Version-specific query selectors in `internal/query/`:
- `SelectStatActivityQuery(version)` — branches at PG 9.6, PG 10 and PG 13. The PG 13 branch is an early return on `PostgresV13` above the historical switch (which therefore keeps covering PG 10–12 in its default case) and widens the screen 14 → 17 columns: `leader` (`coalesce(leader_pid, pid)`, so a parallel group collapses under one value), `backend_xid` (cast to text, no coalesce — an unwritten transaction renders blank) and `horizon_xacts` (`age(backend_xmin)`).
- `SelectStatReplicationQuery(version, track)` — branches at PG 10
- `SelectStatDatabaseGeneralQuery(version)` — branches at PG 12
- `SelectStatTablesQuery(version)` / `SelectStatIndexesQuery(version)` — branch at PG 19, appending nullable `stats_age` from the `pg_stat_*` relation's `stats_reset`. Tables widen 19 → 20 columns and indexes 6 → 7; their `DiffIntvl` values stay `{1,18}` and `{1,5}`, leaving the new tail column outside diffing.
- `SelectStatAutovacuumScoresQuery(_ int)` — one 11-column PG 19 layout over `pg_stat_autovacuum_scores`, with `DiffIntvl{0,0}`; the registry's `MinRequiredVersion` gates older servers rather than the selector changing the SQL.
- `SelectStatStatementsTimingQuery(version)` — branches at PG 13, PG 17
- `SelectStatWALQuery(version)` — branches at PG 18 (columns removed) and PG 19 (`fpi,KiB` from `wal_fpi_bytes` inserted right after the `fpi` counter, so 8 cols / `DiffIntvl{2,6}`; the new column lands *inside* the diffed range and pushes its upper bound out by one, while `stats_age` must stay outside it — a `date_trunc` text value inside the range aborts the whole sample in `ParseInt`)
- `SelectStatArchiverQuery(_ int)` — version-independent: `pg_stat_archiver` is schema-identical on PG 14–19, so one query serves all, returning `(query, 9, [2]int{0,0})`
- `SelectStatBgwriterQuery(version)` — branches at PG 17 (`pg_stat_checkpointer` split off `pg_stat_bgwriter`) and PG 18 (`slru_written` added). Returns `(query, Ncols, DiffIntvl)` — DiffIntvl also differs per version.
- `SelectStatReplicationSlotsQuery(version)` — PG 14–18 return the legacy 15 columns and `DiffIntvl{6,13}`; PG 19 returns 19 columns and `{6,15}`. Both use one hybrid `pg_replication_slots LEFT JOIN pg_stat_replication_slots` query with recovery-aware retained WAL.
- `SelectStatSubscriptionStatsQuery(version)` — PG 15–17 return 5 columns/`{2,3}`, PG 18 returns 12/`{2,10}`, and PG 19 returns 14/`{2,12}`. The conflict-counter boundary is PG 18, not PG 17.
- `SelectStatRecoveryQuery(_ int)` — one ten-column PG 19 `pg_stat_recovery` snapshot with `DiffIntvl{0,0}`; the registry's PG 19 version gate owns availability.
- `SelectStatProgressVacuumQuery(version)` / `SelectStatProgressAnalyzeQuery(version)` / `SelectStatProgressBasebackupQuery(version)` — branch at PG 19, which adds `started_by`+`mode` to the vacuum screen, `started_by` to analyze and `backup_type` to basebackup. All three return `(query, Ncols, DiffIntvl)`: the columns are inserted before `state`, so the diffed pairs shift (vacuum 13/`{10,11}` → 15/`{12,13}`; analyze 12 → 13, `DiffIntvl` stays `{0,0}`; basebackup 11/`{9,9}` → 12/`{10,10}`). `UniqueKey` stays 0 — `pid` remains column 0 in every layout, so the [007] 4-tuple is not needed.
- `SelectStatIOQuery(version)` — branches at PG 18 (`op_bytes` removed → native `read_bytes`/`write_bytes`/`extend_bytes`; `object='wal'` rows added), returns `(query, 16, [2]int{4,14})`. `SelectStatIOTimeQuery(_ int)` is version-independent (timing columns are identical PG 16–19), returns `(query, 10, [2]int{4,8})`. `internal/query/query.go` gained `PostgresV15/16/17/18` constants for these.

The `bgwriter` view (hotkey `b`, `internal/query/bgwriter.go`) is a single-row version-aware screen modeled on `pg_stat_wal`. Introduced as TUI-only in 0.11.0, it is now recordable: feature 008-feat-record-report-0-11-views cleared its `NotRecordable` flag and added `report -B` (replayed version-aware by the recording's PG version).

The `replslots` view (`internal/query/replication_slots.go`) is a recordable multi-row hybrid of
`pg_replication_slots` and `pg_stat_replication_slots`, with `OrderKey=4` (`retained,KiB` DESC). PG
14–18 preserve the 15-column query and eight-counter `{6,13}` diff. PG 19 has exactly `slot_name`,
`slot_type`, `active`, `wal_status`, `retained,KiB`, `safe,KiB`, `spill_txns`, `spill_count`,
`spill,KiB`, `stream_txns`, `stream_count`, `stream,KiB`, `total_txns`, `total,KiB`, `mem_exceeded`,
`slotsync_skips`, `skip_age`, `skip_reason`, `stats_age`. Indices 6–15 are ten zero-filled deltas;
indices 16–18 are absolute snapshots and preserve NULL. `mem_exceeded` and `slotsync_skips` come from
`pg_stat_replication_slots`; `skip_reason` deliberately comes from `pg_replication_slots`. All ten
numeric counters are coalesced because physical slots have no joined stats row; putting their NULLs
inside the diff interval would abort the whole sample.

The live-only `subscription` view (`internal/query/subscription.go`) emits `subname` first but uses
`subid` at index 1 as `UniqueKey`, so rename does not break row history. Its ordered layouts are:

- PG 15–17: `subname`, `subid`, `apply_errors`, `sync_table_errors`, `stats_age`;
- PG 18: `subname`, `subid`, `apply_errors`, `sync_table_errors`, `insert_exists`,
  `update_origin_differs`, `update_exists`, `update_missing`, `delete_origin_differs`,
  `delete_missing`, `multiple_unique_conflicts`, `stats_age`;
- PG 19: `subname`, `subid`, `apply_errors`, `sync_table_errors`, `sync_seq_errors`, `insert_exists`,
  `update_origin_differs`, `update_exists`, `update_missing`, `delete_origin_differs`,
  `delete_missing`, `multiple_unique_conflicts`, `update_deleted`, `stats_age`.

Only apply/sync/conflict counters are diffed; `stats_age` and identity columns are snapshots. Rows are
not suppressed at zero. Primary order is `apply_errors` DESC, and the opt-in secondary comparator
orders equal primary values by `subname` ASC for both raw initial frames and deltas. Other views keep
single-key sorting. Because counters are delta-only, a one-shot event is visible only in its interval;
no cumulative duplicate or history is retained by the screen.

The live-only `recovery` view (`internal/query/recovery.go`) selects at most one `Recovery` row with
exactly `source`, `pause_state`, `promote_triggered`, `replayed_read`, `replayed_end`, `replayed_tli`,
`replay_end`, `replay_end_tli`, `last_xact_age`, `chunk_age`, all outside diffing.
PostgreSQL itself returns zero rows on a primary or without `pg_read_all_stats`; this is a valid empty
result, not a capability-probe error. `pg_monitor` inherits the required privilege. Entering the view
uses the existing transient `View.Msg` caption `Show recovery statistics (visible in recovery with
pg_read_all_stats)` rather than a persistent empty-state renderer.

`o` opens `replslots` from unrelated views and cycles only `replslots` on PG 14,
`replslots ↔ subscription` on PG 15–18, and `replslots → subscription → recovery → replslots` on PG
19. `O` always shows three menu entries with explicit PG 15/PG 19 requirement suffixes; disabled
choices do not switch views or lift display pause. Both new views set `NotRecordable: true` and are
removed before version filtering/query attempts with sorted named INFO lines. `replslots` remains the
group name, tar prefix and `report -L` report type.

Replay accepts only the exact ordered legacy 15-name or new 19-name `replslots` layouts, with declared
`Ncols == len(Cols)`; the new layout also requires recorded PG 19+ metadata. Exact legacy columns
force 15/`{6,13}` even in an old-only PG 19 archive. A column-list/version boundary creates a fresh
baseline, resets headers/alignment/sort state, and re-resolves requested `-o` by name on the next
sample. Thus same-version old→new and new→old archives never produce cross-layout deltas, and
`stats_age` follows its name from index 14 to 18. This narrow compatibility guard does not implement
general malformed-archive validation [020].

The `pg_stat_io` screen (hotkey `j`/`J`, `internal/query/io.go`) is split into **two registered views** — `stat_io` (count) and `stat_io_time` (time) — for logical grouping of related counters (count vs latency), the same idiom `pg_stat_statements` uses for its sub-screens. `j` toggles between them via `statioNextView` (`top/config_view.go`), `J` opens `menuStatIO` (`top/menu.go`). Both were TUI-only in 0.11.0 and became recordable via feature 008 (`report -J c` → `stat_io`, `report -J t` → `stat_io_time`). Row identity is a composite (`backend_type × object × context`), but `view.UniqueKey` is a single column index, so the query emits a synthetic `left(md5(backend_type||object||context),10) AS io_key` as column 0 and points `UniqueKey` at it — the same trick `statements_io` uses for its `queryid`; `io_key` is displayed like the pgss `queryid`.

The `autovacuum_scores` screen (PG 19+) is an 11-column, no-diff view sorted by raw `score` descending while displaying two-decimal scores. Its `LEFT JOIN pg_stat_all_tables` supplies absolute `dead_total`; the outer scores row supplies `relation` and the schema predicate, so rows without a joined stats row survive. The `t` cycle uses `tablesNextView(current, version)`: on PG 19 it alternates `tables` ↔ `autovacuum_scores`, from another screen it opens `tables`, and below PG 19 it never enters the new screen. `T` opens `menuTables`; below PG 19 the second item remains visible with `— requires PostgreSQL 19`, and selecting it emits a NOTICE without sending a view change. The existing `,` toggle covers the new screen: user mode hides system schemas except rows with `for_wraparound=true`, while all mode removes that predicate.

> **Note (009-feat-horizontal-scroll):** the main stats table now *has* horizontal column scroll (see "Horizontal Column Scroll" below), so the historical "no horizontal scroll" framing in the [006-feat-pg-stat-io] / [007] ADRs no longer holds as a constraint. The two-screen `pg_stat_io` split, the seven `pg_stat_statements` sub-screens, and the synthetic `io_key` are kept deliberately — they are a product decision (logical grouping and isolation of related data), not a workaround for a missing feature. Scroll exists for narrow terminals; it is not meant to collapse the sub-screens into one wide view.

## WAL and Archiving Area (017-feat-wal-archiver)

The `archiver` view (`internal/query/archiver.go`) is a single-row screen over `pg_stat_archiver`
plus one privileged sub-select — the count of `.ready` entries from `pg_ls_archive_statusdir()`.

- **Nothing is diffed.** `DiffIntvl{0,0}` makes `calculateDelta` short-circuit before `diff()`, so
  the whole row passes through untouched. That is what makes the literal `'Archiver'` at column 0
  safe (it is never parsed) and what lets the four nullable columns — both WAL names and both ages —
  stay uncoalesced: a blank cell is the honest rendering of "this cluster has never archived", the
  same reasoning as `backend_xid` on the activity screen. Coalescing is required only *inside* a
  diffed range.
- **`MinRequiredVersion: PostgresV14` is load-bearing, not cosmetic.** There is no common version
  floor in the registry — it still serves down to PG 9.4 — so a zero value would offer the screen on
  PG ≤ 11, where `pg_ls_archive_statusdir()` (PG 12+) does not exist. The TUI would error every
  tick, and `pgcenter record` aborts the **entire** recording on the first failing view query.
- **The privileged call is unconditional and takes the whole screen down without `pg_monitor`** —
  deliberately, the same shape the `wal` screen already has with `pg_ls_waldir()`. See the ADR log
  for why a `has_function_privilege()` guard cannot work at all.
- **Navigation.** `w` cycles `wal` ↔ `archiver` through `walNextView` (`top/config_view.go`); `W`
  opens the two-item `menuWAL` (`top/menu.go`), whose branch calls `viewSwitchHandler` directly and
  therefore never passes through `switchViewTo`. This is the only cycle whose group name *is* a view
  name: `"wal"` cannot be renamed — it is the `report -W w` report type and the tar entry prefix in
  recorded archives — so the dispatch case carries a comment saying so. `walNextView`'s default arm
  returns `"wal"`, which is why `w` from any other screen behaves exactly as before the cycle existed.
- **record/report needed no recorder change** (the [008] pure-SQL rule). The CLI side is where the
  work was: `-W` became a string flag with a **closed** `w`/`a` whitelist and no default arm —
  `ReportType` is both the tar-entry filter in `isFilenameOK` and the key into the view map, so a
  leaked value would select a zero-value `view.View` and print a silently empty report instead of an
  error.

**The verbose panel's archiving backlog moved to `pg_ls_archive_statusdir()`** in the same pass
(`internal/query/overview.go`). Its predecessor `pg_ls_dir('pg_wal/archive_status')` has ACL
`{postgres}` — superuser only — while `pg_ls_waldir` and `pg_ls_archive_statusdir` are
`{postgres, pg_monitor}`, so the field was `n/a` for exactly the monitoring role the panel serves.
Output (bytes) and the degrade-to-`n/a` path are unchanged. Two consequences to know: the new
function is `missing_ok=true`, so a cluster whose `archive_status` directory is absent now shows a
confident `0` (a bare `0` — the size formatter's zero case returns the digit alone — not `0 B`);
and it stats every file instead of listing names, so the panel, which rides every screen, pays that
walk on every screen. Measured cost and why it is not throttled are in the ADR log.

## Horizontal Column Scroll (009-feat-horizontal-scroll)

The main stats table (the `dbstat` area, shared by every stat screen) scrolls horizontally by column. Hotkeys `]` (right) and `[` (left) move a sliding window over the columns; the first column is **frozen** (always rendered) so the row identifier — PID / database / table name — never scrolls off. Closes issue #14 (open since 2015). Scope is the main table only; side extra-panels (iostat/netdev/fsstats/logtail) and the record/report pipeline are untouched.

- **`config.scrollOffset int`** (`top/config.go`) — ephemeral scroll position, an index into the *scrollable* columns (`1..Ncols-1`). It lives on `top.config`, **not** on `view.View`: `viewSwitchHandler` deliberately persists per-view state (`OrderKey`, `Filters`, `ColsWidth`), but scroll must reset on every screen switch, so it is reset to 0 in both `viewSwitchHandler` and `switchViewToProcPidStat` (the second switch path that bypasses the handler). It survives auto-refresh ticks within a screen.
- **`visibleColumns` (pure function, `top/stat.go`)** — the single source of truth for the window. Given column count, per-column widths (`view.ColsWidth`), terminal width, and the current offset, it returns a `columnWindow` (visible scrollable range), the **clamped** offset, and `hiddenLeft`/`hiddenRight` flags. It re-clamps the offset on every call against the current `Ncols`/width, so a stale offset after a dataset shrinks (fewer columns on a refresh) self-corrects without handler involvement. Reads `ColsWidth` strictly over `[0,Ncols)` to avoid the map-zero-key pitfall (issue #99 class).
- **Partial last column.** A scrollable column enters the window when its *start* fits the budget; the last column may be shown partially (truncated at the edge). Without this, a deliberately wide trailing column (e.g. `query` on activity/statements) would vanish entirely once it could not fit whole. `hiddenRight` is false when nothing follows the partially-shown column. The marker-width reservation is resolved in a two-pass walk (forward and backward) so the last column stays reachable at `maxOffset` and `›` turns off there.
- **Windowed render.** `printStatHeader`/`printStatData` (`top/stat.go`) render column 0 (frozen) then iterate only the columns inside the window, indexing values by **absolute** column index. The header bolds the frozen column name (sort-column highlight takes priority on column 0) and draws `‹`/`›` edge markers near the edges when columns are hidden in that direction; the marker cells are budgeted into the width so header and data rows stay aligned. The print functions take an `io.Writer` and the precomputed `columnWindow` (instead of reading `v.Size()` internally) so they are unit-testable without a live gocui terminal; the window is computed once in `renderDbstat` and the clamped offset is written back to `config.scrollOffset`. Terminal width comes from `v.Size()`, which returns the true drawing width because the `dbstat` view is created with `Frame=false`.
- **Hotkeys** (`top/config_view.go`, `top/keybindings.go`): `scrollLeft`/`scrollRight` adjust `config.scrollOffset` and re-send `config.view` on `viewCh` only to retrigger an immediate re-render (the view itself is not mutated — unlike sort, which mutates `view.OrderKey`). Existing arrows (sort column / width), `<`, `/` are unchanged. Documented on the help screen (`top/help.go`).

## Verbose Top-Panel Mode (010-feat-overview-dashboard)

The `v` hotkey expands the two always-on summary panels — `sysstat` (left, +3 rows: iostat /
nicstat / filesyst) and `pgstat` (right, +5 rows: workload / databases / workers / replication /
bgwr-ckpt) — into an extended instance-health overview. It is a display **mode**, not a registered
view: it reuses the free-form `printSysstat`/`printPgstat` render path, registers no `view.View`, and
therefore has **zero view-count test impact** (no `TestNew`/`Test_filterViews` churn). It is gated by a
dedicated `view.View.Verbose bool` (rides `viewCh` to the collector) mirrored into `top.config.verbose`
(read by the renderer/layout) — see the patterns.md "Verbose display-mode toggle" pattern and ADR
[010] for why this is a separate boolean rather than an overloaded `CollectExtra`.

- **Pure geometry — `topBandLayout` (`top/layout.go:33`).** `topBandLayout(verbose, maxY)` returns the
  band/cmdline/dbstat y-coordinates plus an `expanded` flag; `layout()` (`top/ui.go`) feeds the result
  into the four `SetView` calls. Compact (and the height-guard fallback) reproduces the historical
  literals (`4/4/3/5/4`) byte-identically; verbose grows the panels asymmetrically (`sysstat` +3,
  `pgstat` +5) and shifts `cmdline`/`dbstat` down. The height-guard refuses to expand when the band +
  cmdline + table header + ≥1 data row would not fit (threshold `maxY ≥ 12` since 015-feat-tui-papercuts,
  which tied the verbose table top to the cmdline the way the compact branch always did), falling back to compact +
  a one-shot cmdline hint. Pure-function, gocui-free, table-tested — the [009] `visibleColumns` precedent.
- **All-three system collection branch (`internal/stat/stat.go:262`, `:401`).** When `view.Verbose` is
  set, `Collector.Update` runs a verbose-gated branch placed **after** the existing mutually-exclusive
  `switch c.config.collectExtra` (`stat.go:236`) that collects disk+net+fs **every tick** via the same
  `collectDiskstats`/`collectNetdevs`/`collectFsstats` readers the side panels use (same `%util` math →
  consistency). Each source is `== nil` guarded so a source already populated by an active side panel is
  not re-collected; a per-source error leaves that source `nil` (rendered `n/a`) without aborting the
  sample. The existing switch is untouched, so the side panels are unaffected.
- **`verboseCollectState` sub-struct (`internal/stat/stat.go:83`, field at `:138`).** A named sub-struct
  on `Collector` groups all verbose-specific collection state so it does not leak across the shared
  `Collector`. It carries the first-tick flag + re-arm fields (`verboseFirstTick = !prevVerboseActive` on
  every OFF→ON, so a first tick or a re-enable without a view change emits `n/a` for deltas) — bridged to
  the renderer via the public `System.VerboseFirstTick` (collector and renderer talk only through
  `stat.Stat` on `statCh`) — and the per-source latency guard for the one dear no-twin aggregate (DB
  sizes/growth): `dbSizeThrottled(threshold, budget, sinceLastRun)` (a pure function) throttles it to a
  cached **stale** value (not `n/a`) when its last query exceeded `latencyGuardThreshold(refresh) =
  max(refresh/4, 500ms)`, auto-resuming after a one-refresh cadence budget. System rows are never
  throttled (consistency with the full panels). The re-arm does **not** rely on `c.Reset()` —
  `toggleVerbose` never calls it (ADR [010]); `Reset()` clears the sub-struct in lockstep with prev/curr.
- **Aggregate queries (`internal/query/overview.go`).** New flat single-row aggregates for the pgstat
  verbose rows: `OverviewWorkload`/`OverviewDatabases`/`OverviewDatabasesSize`/`OverviewWorkers`/
  WAL-size/send-recv (static SQL) and recovery-aware `{{.WalFunction1/2}}` templates for
  replication-lag/slots; the archiving backlog reuses the `count(.ready) × wal_segment_size` idiom from
  `wal.go`; bgwr/ckpt reuses `SelectStatBgwriterQuery(version)` (no new SQL). `collectOverviewStat`
  (`internal/stat/postgres.go`) scans each aggregate as its own `QueryRow` (a privilege/feature failure
  degrades one field to `n/a` via `*Valid`/`sql.NullInt64` sentinels, never the raw PG error text), with
  Go-side rates vs a prev snapshot (tps = `(Δcommit+Δrollback)/itv`; `others` = interval delta, no `/s`;
  cache hit = per-interval `Δhit/Δ(hit+read)`). Four GUCs (`max_worker_processes`,
  `max_logical_replication_workers`, `max_parallel_workers`, `wal_segment_size`) and `data_directory`
  were added to `SelectCommonProperties` + `PostgresProperties` + the `GetPostgresProperties` `.Scan(...)`
  in lockstep.

View configuration happens in `internal/view/view.go: Configure(opts)` which calls these selectors and updates `QueryTmpl` plus the layout fields returned by each selector (`Ncols`, `DiffIntvl`, and `UniqueKey` where applicable) at connection time.

The `view.View.NotRecordable` field and the `record/record.go:filterViews()` branch that honors it remain in production use: `autovacuum_scores`, `subscription`, and `recovery` set the flag and are deliberately live-TUI-only. `filterViews` excludes them before version/extension filtering and prints sorted named INFO lines such as `recovery is not recordable (live TUI only)` rather than counting them as unsupported by the server or attempting their queries. The generic drop branch also retains its synthetic guard test (`record.TestFilterViews_dropsExplicitNotRecordable`).

## Display Pause (016-feat-pause-display)

`Space` freezes the displayed frame while collection continues. The pieces live in `top/pause.go`
(created by this feature), with the gate in `top/ui.go` and the shared render core in `top/stat.go`.

**The gate must keep receiving.** `statLoop` (`top/ui.go`, extracted from `doWork` for testability)
receives on `statCh` unconditionally; when paused it discards the frame and calls a repaint instead
of rendering it. Not receiving would park the collector — `collectStat` reaches its `viewCh` receive
only after a successful `statCh` send, and ~17 key handlers push on the unbuffered `viewCh`, so the
first keypress would block `MainLoop` with no way back. `statLoop` takes neither `*app` nor the store,
and its `repaint` parameter is a bare `func()`: from inside the gate there is nothing to race with.

**`frameStore` is owned by the gocui goroutine for reads as well as writes**, with no mutex. The
happens-before chain that makes this safe: collector's send → worker's receive → `g.Update(f)` →
`MainLoop`'s receive → `f(g)`. The logtail buffer is born inside the render closure while `stat.Stat`
arrives on the worker goroutine, so publishing from inside the closure is what puts both halves in
one goroutine. A read from the worker side would risk a torn frame (`Nrows` from one sample, `Values`
from another) — a slice-bounds panic inside a `g.Update` closure, which gocui does not recover.

**One render core, two paths.** `renderFrame` (`top/stat.go`) is shared by the live path and the
repaint path, which differ in four dimensions: error policy (propagate live, swallow-and-latch on
repaint), the render timestamp (fresh vs stored — this is what freezes the header clock), the logtail
source (file vs stored buffer, selected by `selectLogtail`), and whether the first-tick hint runs.
Only the live path publishes into the store, so a repaint cannot restamp the frame. A repaint error
is swallowed and reported once per no-failure → failure transition via a latch beside the store —
an error escaping a `g.Update` closure would tear down `MainLoop` and loop until `errorRate` kills
the process.

**Repaint entry points:** the paused gate (every discarded tick), the resize detector at the end of
`layout` (gocui delivers no resize event, so `layout`'s `app.ui.Size()` is the only observation
point; its zero value after a UI rebuild is also what restores the frame on return from a pager or
editor), and the filter dialog, which repaints rather than lifting because `setFilter` pushes nothing
on `viewCh`.

**Lifting** is explicit (`liftPause` / `liftPauseRefresh` in `top/pause.go`, 11 call sites), always
placed *below* a handler's early returns so an action that changed nothing leaves the freeze intact.
`liftPauseRefresh` uses `CompareAndSwap` and re-renders the cmdline only on a successful swap, so the
`[PAUSED]` marker never outlives the pause.

## PostgreSQL Driver

pgx/v5 (`github.com/jackc/pgx/v5`). Connection uses `QueryExecModeSimpleProtocol` for PgBouncer compatibility. Error types from `pgx/v5/pgconn`.

## Remote Monitoring Mode

When pgcenter runs against a remote PG, system stats (CPU, disk, network) are read via PL/Perl functions in the `pgcenter` schema — installed by `testing/fixtures.sql`. Requires `plperlu` + CPAN modules (`Linux::Ethtool::Settings`, `Filesys::Df`).

## Testing

Integration tests require a running PostgreSQL instance.
Test helpers in `internal/postgres/testing.go`:
- `NewTestConnect()` — connects to PG 17 (port 21917, default)
- `NewTestConnectVersion(version)` — connects to specific version; returns an error for a version with no port mapping (it used to fall back to the oldest cluster, which made a forgotten entry invisible) and for unavailable versions (callers use `t.Skipf`)
- `SetupTestRole(db, name, pgMonitor)` (017-feat-wal-archiver) — creates a `NOLOGIN` role idempotently, optionally grants `pg_monitor`, and does `SET ROLE`; used by tests that must prove a query's privilege behaviour in both directions. It returns an `error` and takes no `*testing.T` on purpose: `testing.go` carries no build tag, so it links into the release binary and must not import `testing`. The roles are never dropped (their reusability is the point) — correct for ephemeral CI containers, worth knowing on a long-lived cluster.
- `NewTestConnectStandby()` — connects to the separate PG 19 standby at `127.0.0.1:22919`, database `pgcenter_fixtures`. Callers may skip on an old local image, but a skip is never acceptance evidence; CI requires four named non-skipped standby tests. The standby binds container loopback only, so its clients must share that network namespace.

Primary port map: PG14=21914, PG15=21915, PG16=21916, PG17=21917, PG18=21918, PG19=21919; standby PG19=22919 (not part of the primary map).
EOL entries (PG 9.5–13) kept in map but connections will fail gracefully.

Run with: `make test` (race detector, timeout 300s).
