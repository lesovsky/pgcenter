# Architecture Decision Log

Cross-feature log of key architectural decisions. Updated after each feature is finalized.
Used by tech-spec planning and code research to avoid repeating mistakes and re-litigating settled choices.

---

## [001-feat-per-process-system-stats] CollectExtra int on view.View for main-area enrichment

**Date:** 2026-05-19
**Feature:** 001-feat-per-process-system-stats
**Status:** Accepted

**Context:** The procpidstat view needed to signal `Collector.Update()` to run procfs enrichment after the SQL query. The existing `ShowExtra` mechanism triggers side-panel collection but also creates a side panel in the TUI — wrong for a main-area view.

**Decision:** Add `CollectExtra int` field to `view.View`. Set it to a typed constant (`CollectProcPidStat = 6`) in the switch handler and read it directly in `Collector.Update()`. Maintain a separate `prevCollectExtra` variable in `collectStat()` for change-detection and `Reset()` calls.

**Rationale:** `CollectExtra` reuses the `view.View` channel as a transport (same as `ShowExtra`) without triggering the side-panel creation. Avoids string-coupling (`view.Name == "procpidstat"`) between `internal/stat` and view names, which would violate package separation.

---

## [001-feat-per-process-system-stats] NotRecordable bool on view.View

**Date:** 2026-05-19
**Feature:** 001-feat-per-process-system-stats
**Status:** Superseded by [003-feat-procpidstat-record-report]

**Context:** The procpidstat view uses a hybrid data source (SQL + procfs). The recorder only collects SQL results and cannot capture the enriched 17-column result. Adding procpidstat to recording would produce misleading 7-column output.

**Decision:** Add `NotRecordable bool` field to `view.View` with zero-value `false` (all existing views remain recordable). Set `NotRecordable: true` on procpidstat. `record/record.go:filterViews()` skips views where `NotRecordable` is set.

**Rationale:** Go zero value makes this backwards-compatible — no existing view definitions need to change. Cleaner than checking by view name in the recorder.

**Superseded by:** [003-feat-procpidstat-record-report] — procpidstat recording is now supported via a stateful recorder. `NotRecordable: true` removed from procpidstat view; local/remote gate moved to `record.app.setup()` via `db.Local`.

---

## [001-feat-per-process-system-stats] IO probe uses real PG backend PID, not /proc/self/io

**Date:** 2026-05-19
**Feature:** 001-feat-per-process-system-stats
**Status:** Accepted

**Context:** Needed to detect at screen-open time whether `/proc/[pid]/io` is accessible for postgres backend processes. `/proc/self/io` is always readable by the process owner and gives a false-positive.

**Decision:** `stat.CheckIOAvailable(pid int)` receives a real backend PID queried from `pg_stat_activity` (first row, `pid != pg_backend_pid()`). Falls back to PID 1 if no backends are active.

**Rationale:** On Linux with `ptrace_scope=1`, cross-process `/proc/[pid]/io` access requires matching effective UID or `CAP_SYS_PTRACE`. Only probing a PID owned by a different OS user reveals whether the constraint applies.

---

## [001-feat-per-process-system-stats] CPU normalization 0–100% via runtime.NumCPU()

**Date:** 2026-05-19
**Feature:** 001-feat-per-process-system-stats
**Status:** Accepted

**Context:** Per-process CPU % can exceed 100% on multi-core systems (e.g., `htop`-style). DBA audience expects 0–100% range similar to `top` output.

**Decision:** Divide CPU rate by `runtime.NumCPU()` before display. Formula: `%cpu = (Δjiffies) / (refresh_seconds × ticks × cpuCount) × 100`.

**Rationale:** 0–100% is more intuitive for troubleshooting than N×100%. `runtime.NumCPU()` returns logical CPUs available to the process, which is the correct denominator for wall-clock CPU%.

---

## [001-feat-per-process-system-stats] iodelay (per-process iowait) deferred — requires Netlink taskstats

**Date:** 2026-05-19
**Feature:** 001-feat-per-process-system-stats
**Status:** Superseded by [002-feat-iodelay-procpidstat]

**Context:** Per-process iowait was planned but `/proc/[pid]/delays` does not exist in Linux. Delay accounting is only available via Netlink taskstats (`AF_NETLINK/NETLINK_GENERIC`), which is not in the codebase.

**Decision:** Defer iodelay to a separate future issue. v1 ships with CPU + IO bytes only.

**Rationale:** Implementing Netlink taskstats from scratch would significantly increase scope. The most valuable troubleshooting metrics (CPU%, IO throughput) are available without it.

**Superseded by:** [002-feat-iodelay-procpidstat] data source ADR — `delayacct_blkio_ticks` turned out to be available in `/proc/[pid]/stat` field 42, so Netlink was not required after all.

---

## [002-feat-iodelay-procpidstat] `/proc/[pid]/stat` field 42 instead of Netlink taskstats

**Date:** 2026-05-19
**Feature:** 002-feat-iodelay-procpidstat
**Status:** Accepted
**Supersedes:** [001-feat-per-process-system-stats] "iodelay (per-process iowait) deferred — requires Netlink taskstats"

**Context:** The prior ADR for [001-feat-per-process-system-stats] deferred iodelay on the assumption that delay accounting required the Netlink taskstats API. Re-investigation showed `delayacct_blkio_ticks` is exposed as field 42 of `/proc/[pid]/stat` (kernel-numbered from 1; `suffix[39]` after dropping `pid` and `comm`) — the same file already parsed each tick for CPU times.

**Decision:** Read `delayacct_blkio_ticks` from `suffix[39]` in `/proc/[pid]/stat`. Add `IODelay float64` to the existing `ProcPidStat` struct; no new collector maps or transport.

**Rationale:** No new dependencies (no Netlink socket, no `golang.org/x/sys/unix` package), minimal implementation delta (one extra field parsed from a file already opened each tick), and sufficient precision (clock ticks) for DBA troubleshooting.

**Alternatives considered:**
- Netlink taskstats (`AF_NETLINK/NETLINK_GENERIC`): nanosecond precision, but requires Generic Netlink socket, a new dependency, and significantly larger implementation scope. Rejected.

---

## [002-feat-iodelay-procpidstat] Availability probe via `/proc/sys/kernel/task_delayacct` sysctl

**Date:** 2026-05-19
**Feature:** 002-feat-iodelay-procpidstat
**Status:** Accepted

**Context:** The screen handler needs to decide at open time whether the iodelay columns can be populated. `delayacct_blkio_ticks` is always present in `/proc/[pid]/stat` but reads as `0` when delay accounting is disabled, so the field value itself is not a reliable signal.

**Decision:** `stat.CheckDelayAcctAvailable()` reads `/proc/sys/kernel/task_delayacct` and returns `true` iff the content is `"1"`. No PID argument needed. Called once in `switchViewToProcPidStat`; result is stored on the view.

**Rationale:** This sysctl is the authoritative runtime state of delay accounting — readable without root (`-rw-r--r-- 1 root root`). A single probe covers all cases: kernel built without `CONFIG_TASK_DELAY_ACCT` (file absent → read error → `false`), sysctl disabled (`"0"` → `false`), sysctl enabled (`"1"` → `true`).

**Alternatives considered:**
- Parse `/boot/config-$(uname -r)` for `CONFIG_TASK_DELAY_ACCT=y`: brittle, requires shell invocation, not authoritative for runtime state. Rejected.
- Check field 42 value after two ticks (non-zero = available): unreliable — zero is a valid accumulated value for a new or non-IO process. Rejected.

---

## [002-feat-iodelay-procpidstat] `%iodelay` not normalized by `cpuCount`

**Date:** 2026-05-19
**Feature:** 002-feat-iodelay-procpidstat
**Status:** Accepted

**Context:** CPU rate columns (`%all`, `%us`, `%sy`) in the procpidstat screen are normalized by `runtime.NumCPU()` to keep them in the 0–100% range — see ADR [001-feat-per-process-system-stats] "CPU normalization 0–100% via runtime.NumCPU()". The question for `%iodelay` was whether to apply the same normalization.

**Decision:** Formula `ΔIODelay / (itv × ticks) × 100` with no division by `cpuCount`. `%iodelay` may legitimately exceed 100% on multi-threaded blocking patterns; this is documented behavior, not a bug.

**Rationale:** `delayacct_blkio_ticks` counts wall-clock ticks the process spent blocked in D-state, regardless of CPU count. A single-threaded process can be 100% IO-blocked whether the machine has 1 or 64 cores. Normalizing by `cpuCount` would produce misleadingly small numbers (e.g., 1.56% on a 64-core machine for a fully IO-blocked process). The CPU-rate columns normalize correctly because CPU time is shared across cores; IO-blocked time is not.

---

## [003-feat-procpidstat-record-report] Option B: store display strings, DiffIntvl=[0,0] for procpidstat recording

**Date:** 2026-05-19
**Feature:** 003-feat-procpidstat-record-report
**Status:** Accepted

**Context:** procpidstat enrichment produces a 19-column PGresult where cols 6–11 contain display strings (`HH:MM:SS`, KiB) and cols 12–17 contain pre-computed rate strings. Two approaches were considered for what to store in the tar archive.

**Decision:** Recorder stores the display-ready 19-column PGresult (Option B). Report reads with `DiffIntvl=[0,0]` — pass-through, no column subtraction. Rate columns are pre-computed at recording time.

**Rationale:** Established pgcenter pattern for snapshot views (`activity`, `progress_*`). No report pipeline changes needed beyond sysinfo reading. Cols 6–11 contain `HH:MM:SS` strings that `diffPair` cannot parse — Option A (raw jiffies + DiffIntvl=[6,11]) would require a second formatter in the report pipeline.

**Alternatives considered:**
- Option A (store raw jiffies, recompute in report via DiffIntvl=[6,11]): rejected — `HH:MM:SS` strings in cols 6–11 are not parseable by `diffPair`. Would require additional formatter in report.

---

## [003-feat-procpidstat-record-report] isLocal propagated through tarConfig, not checked per-tick

**Date:** 2026-05-19
**Feature:** 003-feat-procpidstat-record-report
**Status:** Accepted

**Context:** `tarRecorder.collect()` opens a fresh DB connection per tick and has no access to the `app.db` struct (which doesn't exist — `app` only stores `dbConfig`). Need to know at collect time whether recording is local.

**Decision:** `db.Local` is captured in `app.setup()` before `db.Close()` and passed into `tarConfig.isLocal`, stored as `tarRecorder.isLocal`. The procfs enrichment branch in `collect()` gates on `c.isLocal`.

**Rationale:** `isLocalhost()` is a string test on `Config.Host` — re-checking per tick is wasteful and architecturally wrong (not a live probe). Struct fields on `tarRecorder` persist across ticks since the same instance is reused by the `record()` loop.

---

## [003-feat-procpidstat-record-report] sysinfo as separate tar entry, not merged into meta

**Date:** 2026-05-19
**Feature:** 003-feat-procpidstat-record-report
**Status:** Accepted

**Context:** `ticks` (CLK_TCK) and `cpuCount` are system properties needed to document the recording environment. The existing `meta.*` entry holds PostgreSQL properties (version, recovery status, etc.).

**Decision:** Write `sysinfo.TIMESTAMP.json` as a separate tar entry per tick containing `stat.SysInfo{Ticks float64, CPUCount int}`. Report reads it alongside `meta.*` and merges into `metadata` struct.

**Rationale:** System properties and PostgreSQL metadata are different bounded contexts. Keeping them separate avoids widening `SelectCommonProperties` SQL with non-PG values. Under Option B, sysinfo is informational — rates are pre-computed and absent sysinfo has no effect on report output.

---

## [003-feat-procpidstat-record-report] Local/remote gate in app.setup(), not in filterViews

**Date:** 2026-05-19
**Feature:** 003-feat-procpidstat-record-report
**Status:** Accepted

**Context:** After removing `NotRecordable: true` from procpidstat view, needed a runtime mechanism to skip procpidstat when recording against a remote PostgreSQL (where procfs is not available).

**Decision:** `app.setup()` removes `procpidstat` from `views` and prints INFO when `!db.Local`, before `filterViews()` is called. `filterViews()` handles only static unsuitability (PG version, missing extension).

**Rationale:** Local/remote is a runtime property, not a static view property. Keeps `filterViews()` focused on one concern. `db.Local` is already computed by `postgres.Connect()` via `isLocalhost()`.

---

## [004-feat-bgwriter-checkpointer] Per-version column sets, not NULL-padded unified columns

**Date:** 2026-06-21
**Feature:** 004-feat-bgwriter-checkpointer
**Status:** Accepted

**Context:** `pg_stat_bgwriter` changes shape across versions: PG 17 splits checkpoint metrics into `pg_stat_checkpointer`, drops `buffers_backend`/`buffers_backend_fsync`, and PG 18 adds `slru_written`. The bgwriter screen had to decide whether to present one unified column set (NULL-padding versions that lack a column) or version-specific sets.

**Decision:** Each version branch returns only the columns that exist on that version; shared columns keep identical headers and order. `Ncols`/`DiffIntvl` differ per version (PG 14–16: 12 cols / `[3,10]`; PG 17: 13 / `[6,11]`; PG 18: 14 / `[6,12]`).

**Rationale:** Follows the `wal.go` precedent, which already returns different `Ncols`/`DiffIntvl` per version. NULL-padding pre-17 with empty restartpoint columns would show misleading blank columns to a PG 15 DBA.

**Alternatives considered:** Unified header set with `NULL AS rstpt_*` placeholders on PG 14–16 — rejected: clutters the screen with always-empty columns and contradicts the wal precedent.

---

## [004-feat-bgwriter-checkpointer] Absolute event counters via DiffIntvl placement

**Date:** 2026-06-21
**Feature:** 004-feat-bgwriter-checkpointer
**Status:** Accepted

**Context:** Checkpoint/restartpoint event counters (`ckpt_timed`, `ckpt_req`, and PG 17+ `rstpt_timed/req/done`) must render as absolute cumulative values — the timed-vs-requested ratio is the signal, and a per-interval delta on a short refresh is almost always 0. The work/time/buffer columns must render as deltas.

**Decision:** Place the event counters in a contiguous block right after the `source` label, **outside** the `DiffIntvl` range; the diffed work/time/buffer columns form the single contiguous diff range; `stats_age` is last, also outside the range.

**Rationale:** `DiffIntvl` is a single contiguous `[lo,hi]` range (`internal/stat/postgres.go:diff()`), which copies out-of-range columns as-is and subtracts in-range ones. Keeping event counters outside the range is the only way to render them absolute without changing the diff machinery.

**Alternatives considered:** Diff everything (wal-style) — rejected for event counters; they would flicker between 0 and 1.

---

## [004-feat-bgwriter-checkpointer] NotRecordable: true for TUI-only scope

**Date:** 2026-06-21
**Feature:** 004-feat-bgwriter-checkpointer
**Status:** Accepted

**Context:** Supporting `record`/`report` for the bgwriter screen pulls in the storage format and the report pipeline — a separate layer that would roughly double the feature. The 0.11.0 roadmap mandates TUI-first for every new view.

**Decision:** Register the view with `NotRecordable: true`; `record/record.go:filterViews()` skips it. Record/report support is deferred to a backlog feature (`docs/roadmap-0.11.0.md`, "Out of scope / backlog").

**Rationale:** Keeps the feature size-M. Reuses the `NotRecordable` field whose lineage is in ADR [001-feat-per-process-system-stats] / [003-feat-procpidstat-record-report]; after procpidstat dropped the flag in feature 003, bgwriter is its sole live user.

**Alternatives considered:** Ship record/report in the same feature — rejected as scope creep.

---

## [004-feat-bgwriter-checkpointer] stats_age sourced from pg_stat_checkpointer on PG 17+

**Date:** 2026-06-21
**Feature:** 004-feat-bgwriter-checkpointer
**Status:** Accepted

**Context:** On PG 17+ there are two independent `stats_reset` timestamps — `pg_stat_bgwriter.stats_reset` and `pg_stat_checkpointer.stats_reset` — reset separately via `pg_stat_reset_shared('bgwriter'|'checkpointer')`. The single-column `stats_age` must derive from one of them.

**Decision:** On PG 17+ `stats_age` derives from `pg_stat_checkpointer.stats_reset`.

**Rationale:** The screen's primary content on modern versions is checkpoint data; one column is cleaner than two reset ages. Documented in the user-spec so an independently-reset bgwriter is not a surprise.

**Alternatives considered:** Show both reset ages, or the older of the two — rejected as needless column noise for a secondary signal.

---

## [004-feat-bgwriter-checkpointer] Go toolchain bump 1.25.10 → 1.25.11 in CI

**Date:** 2026-06-21
**Feature:** 004-feat-bgwriter-checkpointer
**Status:** Accepted

**Context:** `govulncheck` in CI flagged GO-2026-5037, a `crypto/x509` stdlib vulnerability fixed in Go 1.25.11. Surfaced during feature 004 execution; unrelated to the feature code.

**Decision:** Bump the Go toolchain from 1.25.10 to 1.25.11 in the CI workflows to close GO-2026-5037.

**Rationale:** Stdlib vuln in a transitive code path; the cheapest fix is the patch-version toolchain bump the CI gate requires.

---

## [005-feat-replication-slots] Hybrid pg_replication_slots ⟕ pg_stat_replication_slots, not the literal view

**Date:** 2026-06-21
**Feature:** 005-feat-replication-slots
**Status:** Accepted

**Context:** The roadmap line item named `pg_stat_replication_slots` but framed the value as retained-WAL / disk-fill triage. Retained WAL (`restart_lsn`, `wal_status`, `safe_wal_size`) lives in `pg_replication_slots`, and physical slots are absent from `pg_stat_replication_slots` entirely — so the literally-named view cannot deliver the stated value.

**Decision:** Source the screen from `pg_replication_slots s LEFT JOIN pg_stat_replication_slots ss ON s.slot_name = ss.slot_name` — one row per slot (physical + logical). State columns absolute; the eight logical-decoding counters diffed.

**Rationale:** Only the hybrid covers all slots plus retained WAL, which is the disk-fill signal the feature exists for.

**Alternatives considered:** Pure `pg_stat_replication_slots` (logical-only spill/stream, no retained WAL, no physical slots) — rejected: does not solve the disk-fill use case.

---

## [005-feat-replication-slots] coalesce(...,0) on the diffed counters for LEFT-JOIN-NULL safety

**Date:** 2026-06-21
**Feature:** 005-feat-replication-slots
**Status:** Accepted

**Context:** Physical slots are absent from `pg_stat_replication_slots`, so the LEFT JOIN yields NULL for the 8 counter columns. A physical slot matches itself across samples by `slot_name`, entering the diff branch; an empty-string NULL inside `DiffIntvl` reaches `diffPair` → `strconv.ParseInt("")` → error → the whole sample is aborted (`internal/stat/postgres.go`).

**Decision:** Wrap the 8 diffed counters in `coalesce(..., 0)` in SQL. Physical slots render `0`. Absolute columns (retained/safe/stats_age, outside `DiffIntvl`) stay nullable and render blank.

**Rationale:** Mandatory for correctness, verified live (a physical slot would otherwise blank the screen). Rendering `-`/blank for physical rows would need per-cell view logic pgcenter lacks; the adjacent `slot_type` column disambiguates the `0`.

**Alternatives considered:** Per-cell custom rendering of physical-slot counters — rejected as scope creep.

---

## [005-feat-replication-slots] Single query for PG 14–18, no version branching

**Date:** 2026-06-21
**Feature:** 005-feat-replication-slots
**Status:** Accepted

**Context:** `pg_replication_slots` gained `conflicting` (PG 16), `failover`/`synced` (PG 17), `invalidation_reason` (PG 18). Including any of them would force per-version query strings (the [004] ADR situation).

**Decision:** Use only the subset stable across PG 14–18 (`slot_name, slot_type, active, wal_status, restart_lsn, safe_wal_size` + the whole of `pg_stat_replication_slots`). `SelectStatReplicationSlotsQuery(_ int)` returns one query, `15`, `[2]int{6,13}` for all versions (param kept for signature symmetry / future branch point).

**Rationale:** Invalidation **state** is carried by `wal_status` (`lost`/`unreserved`); the finer **cause** columns are version-fragmented and a niche signal. One query keeps the feature size-M and avoids upgrade-surprise column shifts.

**Alternatives considered:** Add `invalidation_reason` (PG 18 branch) / `conflicting` (PG 16 branch) — rejected; deferrable if cause-attribution is ever requested.

---

## [005-feat-replication-slots] Default sort by retained,KiB desc (OrderKey=4), deviating from col-0

**Date:** 2026-06-21
**Feature:** 005-feat-replication-slots
**Status:** Accepted

**Context:** Every other multi-row view defaults `OrderKey=0`. The replslots feature exists for disk-fill triage, where the most relevant slot is the one holding the most WAL.

**Decision:** `OrderKey=4` (`retained,KiB`), `OrderDesc=true`; SQL `ORDER BY "retained,KiB" DESC NULLS LAST` for the first frame. Documented so it is not read as a bug.

**Rationale:** Incident-first ordering puts the offender on top without the DBA re-sorting. The Go-side `sort()` governs each subsequent frame.

**Alternatives considered:** `OrderKey=0` (slot_name) for consistency — rejected: buries the offender.

---

## [005-feat-replication-slots] Test image wal_level=logical + bump 0.0.10, decoupled by defensive t.Skipf

**Date:** 2026-06-21
**Feature:** 005-feat-replication-slots
**Status:** Accepted

**Context:** Exercising a real logical slot (`pg_create_logical_replication_slot(..., 'test_decoding')`) needs `wal_level=logical`, which the `pgcenter-testing` image did not set. The image build/push is a manual maintainer step (no CI image-build job).

**Decision:** Add `wal_level=logical` to `testing/prepare-test-environment.sh` and bump the image `0.0.9 → 0.0.10` (Dockerfile + both workflows + deployment.md). The tier-3 logical-slot test `t.Skipf`s unless `wal_level=logical`, so CI stays green on the old image until the maintainer publishes `0.0.10`.

**Rationale:** The defensive skip removes a fragile ordering dependency between the manual image push and the code merge. `test_decoding` ships in the PGDG `postgresql-NN` packages, so no extra package is needed. Verified live: tier-1/2 pass on `replica`, tier-3 passes on `logical` across PG 14–18.

**Alternatives considered:** Hard ordering (push image, then merge code that assumes `wal_level=logical`) — rejected: any gap leaves CI red on transient infra state.

---

## [006-feat-pg-stat-io] Split one wide stats view into two registered sub-views

**Date:** 2026-06-21
**Feature:** 006-feat-pg-stat-io
**Status:** Accepted

**Context:** `pg_stat_io` has ~20 counters. pgcenter has no horizontal column scroll — columns past the terminal width are silently cut. The same constraint is why `pg_stat_statements` is split into sub-screens.

**Decision:** Register two views, `stat_io` (count: operations + KiB) and `stat_io_time` (timings), navigated by a lowercase toggle (`j` → `statioNextView`) plus an uppercase menu (`J` → `menuStatIO`), mirroring the `databases`/`pgss` lowercase-switch / uppercase-menu idiom.

**Rationale:** Keeps each screen readable within a normal terminal without inventing a horizontal-scroll mechanism in the shared align/print path. A DBA's questions are sequential anyway ("how much IO" then "how slow"), so not seeing `reads` and `read_time` on one row is acceptable.

**Alternatives considered:** One wide table (columns cut — unreadable); aggregation by `backend_type` (loses the `object`/`context` breakdown, the core value); a reduced single-screen column set (kills the evictions/reuses and WAL-fsync stories). All rejected.

**Update (2026-06-23, [009-feat-horizontal-scroll]):** Horizontal column scroll was later implemented for the main table, so the "no horizontal scroll" premise no longer holds. The two-screen split is **kept deliberately** — it is a product decision (logical grouping of count vs latency, sequential DBA workflow), not a workaround for the missing mechanism. Scroll exists for narrow terminals; collapsing the sub-screens into one wide view is explicitly out of scope. The same applies to the [007] `pg_stat_statements` JIT sub-screen split and the synthetic `io_key`.

---

## [006-feat-pg-stat-io] Synthetic md5 io_key for composite row identity; column hiding is not available

**Date:** 2026-06-21
**Feature:** 006-feat-pg-stat-io
**Status:** Accepted

**Context:** `view.UniqueKey` is a single column index and `stat.diff()` matches rows across samples on exactly one column. `pg_stat_io` identity is composite (`backend_type × object × context`). The user-spec assumed the key column could be hidden.

**Decision:** Emit `left(md5(backend_type||object||context),10) AS io_key` as column 0 and point `UniqueKey` at it (the `statements_io` `queryid` precedent). Display it like the pgss `queryid`; keep the three dimensions as separate sortable/filterable columns.

**Rationale:** Collapsing the composite identity into one column is mandatory for correct cross-sample deltas (matching on `backend_type` alone would be a silent correctness bug). Column hiding is impossible without new code: `internal/align.SetAlign` floors every column at width 8 and `ColsWidth` is a runtime width cache, not a preset — a hide mechanism would touch the shared align/print path for every screen (scope creep).

**Alternatives considered:** `ColsWidth[0]=0` to hide the key (does not work — see above); a single readable `backend_type/object/context` concat column instead of separate dims (loses per-dimension filtering — `/vacuum` would match both `context=vacuum` and `autovacuum worker`). Rejected.

---

## [006-feat-pg-stat-io] Per-version query branch PG 16/17 vs PG 18; time selector version-independent

**Date:** 2026-06-21
**Feature:** 006-feat-pg-stat-io
**Status:** Accepted

**Context:** PG 18 removed `op_bytes` (always BLCKSZ) in favor of native `read_bytes`/`write_bytes`/`extend_bytes`, and added `object='wal'` rows. PG 16 and 17 expose an identical `pg_stat_io` column set.

**Decision:** `SelectStatIOQuery(version)` branches at `PostgresV18`: pre-18 derives KiB as `count*op_bytes/1024`, 18+ uses native `*_bytes/1024`; the logical column shape, `Ncols`, and `DiffIntvl` are identical across branches. `SelectStatIOTimeQuery` is version-independent (timing columns are identical PG 16–18). Both screens use the same count-based `WHERE sum(counters)>0` and `coalesce(...,0)` on every diffed column.

**Rationale:** Follows the [004] per-version-branch ADR (not NULL-padded). Identical headers keep the DBA's table stable across versions. `coalesce` is mandatory — `pg_stat_io` returns NULL pervasively (e.g. `fsyncs` for `temp relation`), and a NULL inside `DiffIntvl` aborts the whole sample ([005] lesson).

**Alternatives considered:** Single NULL-padded query across versions (rejected by [004]); a separate PG 17 branch (unnecessary — 16==17).

## [007-feat-pg-stat-statements-jit] JIT query selector returns a 4-tuple (query, Ncols, DiffIntvl, UniqueKey)

**Date:** 2026-06-22
**Feature:** 007-feat-pg-stat-statements-jit
**Status:** Accepted

**Context:** The JIT sub-screen's column COUNT differs across versions (PG 15/16 → 13 columns; PG 17+ → 15, adding `deform_total`/`deform,ms`). Because `UniqueKey` points at the trailing synthetic md5 `queryid`, its index shifts with the column count, and `DiffIntvl` shifts too. The existing `statements_timings` selector returns only a query string (its count is constant at 13 across versions), and the `pg_stat_io` selector returns `(string, int, [2]int)` (its `UniqueKey` is a fixed col 0).

**Decision:** `SelectStatStatementsJITQuery(version) (string, int, [2]int, int)` returns query + `Ncols` + `DiffIntvl` + `UniqueKey`; `view.Configure()` patches all four. Two-way branch: `>= PostgresV17` → (Default, 15, {7,12}, 13); else → (PG15, 13, {6,10}, 11). Gate `MinRequiredVersion: query.PostgresV15`.

**Rationale:** A trailing-key layout whose index moves with version forces the selector to carry the full layout — returning only the query (timings model) would leave stale `Ncols`/`DiffIntvl`/`UniqueKey`; returning a 3-tuple (io model) would leave a stale `UniqueKey`. Extending to a 4-tuple keeps the layout invariant explicit and unit-testable, and column hiding remains unavailable (`internal/align` floors width at 8, ADR [006]).

**Alternatives considered:** Compute `UniqueKey = Ncols-2` in `Configure()` (works, but hides a layout invariant in arithmetic). Hide `deform` columns on PG 15 (impossible per ADR [006]). Both rejected.

---

## [007-feat-pg-stat-statements-jit] JIT column layout: timings-style total+interval, drop the *_count phase counters

**Date:** 2026-06-22
**Feature:** 007-feat-pg-stat-statements-jit
**Status:** Accepted

**Context:** `pg_stat_statements` exposes 8 JIT metrics on PG 15/16 (4 counts + 4 times) and 10 on PG 17+. Mirroring `statements_io`'s total+interval doubling across all of them would be ~22–26 columns; pgcenter has no horizontal column scroll (ADR [006]).

**Decision:** Model the screen on `statements_timings`: cumulative `*_total` text durations + per-interval `*,ms` columns for the four (PG 17+: five) phase TIMES, plus a single `functions` counter. Drop the `inlining_count`/`optimization_count`/`emission_count` (and `deform_count`) metrics. Filter rows to `WHERE jit_functions > 0` (pg_stat_io zero-row precedent), surfacing the `jit=off` empty state via the view `Msg`.

**Rationale:** The per-phase TIME is the cost signal a DBA acts on; the phase counts are secondary and `jit_functions` already represents "how much JIT work". Dropping the counts keeps the screen at 13/15 columns — within terminal width. The `Msg`-as-hint reuses the existing `track_io_timing` note mechanism (no new GUC-detection code).

**Alternatives considered:** All counts+times with total+interval doubling (too wide). Splitting into count/time sub-screens like `pg_stat_io` (out of scope — JIT is the low-risk release closer, and the time-only set fits one screen). Both rejected.

---

## [008-feat-record-report-0-11-views] Lift NotRecordable only — pure-SQL views need no recorder change

**Date:** 2026-06-22
**Feature:** 008-feat-record-report-0-11-views
**Status:** Accepted
**Supersedes:** [004-feat-bgwriter-checkpointer] "NotRecordable: true for TUI-only scope" (and the equivalent NotRecordable scoping in [005]/[006]/[007])

**Context:** The four 0.11.0 screens (5 report types: bgwriter, replslots, stat_io, stat_io_time, statements_jit) shipped `NotRecordable: true` as a deliberate TUI-first scope cut. Enabling record/report could have been read as a large effort (the procpidstat [003] precedent needed a stateful recorder, sysinfo entries, local/remote gating).

**Decision:** These are pure-SQL views, so collection needed only the removal of `NotRecordable: true` from the 5 view definitions — `record/filterViews()` then keeps them and the existing SQL collect/write path records them like wal/tables. The recorder, the tar storage format, and the report replay engine are unchanged. report-time `view.Configure(query.Options{Version})` already selects the version-correct layout; the rebuilt SQL string is never executed in report, so passing only `Version` is sufficient.

**Rationale:** No procfs/derived data is involved, so the procpidstat stateful machinery does not apply. The procpidstat enrichment branch is keyed on the literal `"procpidstat"` view name and never fires for these views. After this feature, no production view sets `NotRecordable: true`; the field and `filterViews` drop-branch remain, guarded solely by the synthetic `TestFilterViews_dropsExplicitNotRecordable`.

**Alternatives considered:** A procpidstat-style stateful recorder path — rejected as dead complexity for pure-SQL views.

---

## [008-feat-record-report-0-11-views] report CLI: reuse -X for JIT, one string flag for the two IO screens

**Date:** 2026-06-22
**Feature:** 008-feat-record-report-0-11-views
**Status:** Accepted

**Context:** Five new report types needed CLI selectors in `cmd/report`. The existing idioms are bool flags for single screens (`-W` wal) and string sub-selector flags for screen families (`-X` statements, `-D` databases, `-P` progress).

**Decision:** `-B`/`--bgwriter` (bool), `-L`/`--replslots` (bool), `-J`/`--io` (string `c|t` → stat_io / stat_io_time), and extend the existing `-X`/`--statements` with value `j` → statements_jit. Short letters B/L/J were verified free.

**Rationale:** JIT is a pg_stat_statements sub-screen, so it belongs under `-X` like the TUI `x`-cycle rather than getting its own flag. The two pg_stat_io screens map to one string sub-selector (`-J c|t`), mirroring `-X`/`-D`/`-P`, instead of burning two bool flags.

**Alternatives considered:** Two bool flags for the IO screens (breaks the string-subselector idiom); a dedicated JIT flag (it is a statements sub-screen). Both rejected.

---

## [008-feat-record-report-0-11-views] Replay tests: synthetic in-memory tar + golden files, not the legacy fixture

**Date:** 2026-06-22
**Feature:** 008-feat-record-report-0-11-views
**Status:** Accepted

**Context:** The new screens' replay/diff logic needed test coverage, including the version-aware layout switch. The existing report golden tests are fed by one shared fixture `testdata/pgcenter.stat.golden.tar`.

**Decision:** Verify replay with golden files fed by a purpose-built synthetic in-memory tar (the `Test_app_doReport_procpidstat` pattern), one new `_test.go` file + its own goldens per screen. Version-aware screens (bgwriter, stat_io, statements_jit) get golden variants at recorded version 14/17/18, 16/18, 15/17 respectively; version-independent screens (replslots, stat_io_time) get one. No live PostgreSQL needed; the recording's meta version drives the report-time `Configure` layout switch.

**Rationale:** The legacy `pgcenter.stat.golden.tar` predates these views, is a ~PG13 recording that cannot hold modern-view data, and regenerating it would churn all ~30 existing goldens. Synthetic input is version-parametric for free. Separate per-screen test files + goldens keep the tasks conflict-free for parallel authoring.

**Alternatives considered:** A live PG14-18 record→report end-to-end harness (none exists; building one is disproportionate — the live record↔report seam is covered by a manual check); regenerating the shared fixture (mass golden churn). Both rejected.

---

## [009-feat-horizontal-scroll] Scroll offset on top.config, not on view.View

**Date:** 2026-06-23
**Feature:** 009-feat-horizontal-scroll
**Status:** Accepted

**Context:** The horizontal scroll position needs a home. `view.View` values are stored in `config.views`, and `viewSwitchHandler` deliberately persists per-view state (`OrderKey`, `Filters`, `ColsWidth`) into that map so it is restored when the user returns to a screen. But the user-spec requires the opposite for scroll — it must reset to 0 on every screen switch.

**Decision:** Store the offset as a new `scrollOffset int` field on `top.config`, not on `view.View`. It is ephemeral "current screen" UI state; `config` is already threaded into both the render path and the key handlers.

**Rationale:** Putting the offset on `view.View` would make it inherit the per-view persistence and survive switches — the wrong behavior. Persistence vs ephemerality is the deciding axis: per-view state belongs on the view, transient view-independent UI state belongs on `config`.

**Alternatives considered:** Field on `view.View` with explicit zeroing on load — fights the intentional persistence mechanism and needs zeroing in every load path. Rejected as conceptually wrong (offset is not part of a view's definition).

---

## [009-feat-horizontal-scroll] Manual column window, not gocui viewport scroll

**Date:** 2026-06-23
**Feature:** 009-feat-horizontal-scroll
**Status:** Accepted

**Context:** Freezing the first column (the row identifier) while scrolling the rest is the core requirement. gocui offers a built-in horizontal viewport shift (`SetOrigin`/origin-x).

**Decision:** Compute the visible column window in a pure function (`visibleColumns`) and render the frozen column + window manually inside `printStatHeader`/`printStatData`. Do not use gocui's viewport scroll.

**Rationale:** gocui's viewport-x shift moves the *entire* buffered row, which cannot keep the first column fixed. The print functions already iterate columns, so manual windowing fits the existing structure, and extracting the window math into a pure function makes the only non-trivial logic unit-testable without a live terminal.

**Alternatives considered:** gocui viewport `origin.x` (cannot freeze the first column). Hiding columns via `ColsWidth[i]=0` (impossible — `internal/align.SetAlign` floors width at 8, per ADR [006-feat-pg-stat-io]). Both rejected.

---

## [009-feat-horizontal-scroll] Reset offset on both view-switch paths

**Date:** 2026-06-23
**Feature:** 009-feat-horizontal-scroll
**Status:** Accepted

**Context:** Scroll must reset to 0 on every screen switch. There are two switch paths: the normal `switchViewTo → viewSwitchHandler`, and `switchViewToProcPidStat` (`Shift+S`), which patches runtime fields onto the view manually and does **not** delegate to `viewSwitchHandler`.

**Decision:** Zero `config.scrollOffset` in `viewSwitchHandler` and, separately, in `switchViewToProcPidStat`. In the latter, place the reset **before** the `db.Local` guard.

**Rationale:** A single reset in `viewSwitchHandler` would miss the per-process screen, leaving a stale offset on entry. Placing the reset before the `db.Local` guard is required for testability — the code after the guard calls `app.db.QueryRow` (nil Conn → panic without a live PostgreSQL), and on the remote path the reset is idempotent and harmless.

**Alternatives considered:** Reset only in `viewSwitchHandler` (misses procpidstat); reset inside the render path on a detected view-name change (adds hidden state tracking to the render loop). Both rejected.

---

## [009-feat-horizontal-scroll] Partial last column + marker reservation in both walk directions

**Date:** 2026-06-23
**Feature:** 009-feat-horizontal-scroll
**Status:** Accepted (refinement surfaced by manual QA after the initial implementation)

**Context:** The first implementation admitted a scrollable column into the window only when it fit *whole*. Manual narrow-terminal testing found two bugs with one root cause: a deliberately wide trailing column (`query` on activity/statements) vanished entirely (it never fit whole, where gocui previously printed it truncated at the edge), and a spurious `›` marker appeared on a wide terminal.

**Decision:** Change `visibleColumns` window semantics to "start-in-budget" — the last column may render partially (truncated at the edge); `hiddenRight` is false when nothing follows it. The `‹`/`›` marker glyphs are visible runes, so reserve their cell width in **both** the forward walk (window from offset) and the backward walk (computing `maxOffset`) — otherwise the last column becomes unreachable at the right edge.

**Rationale:** Dropping a column whole-or-nothing is worse than the prior truncate-at-edge behavior. Reserving the marker only in the forward walk leaves a forward/backward asymmetry that makes `maxOffset` undershoot, so the last column can never be fully reached and `›` never turns off — a correctness bug the user observed visually. A property test over `ncols × widths × termWidth` now proves "last column reachable at `maxOffset`, `›` off there".

**Alternatives considered:** Keep whole-column-only semantics and accept the disappearing `query` (rejected — regresses a long-standing behavior); reserve marker width in the forward walk only (rejected — the asymmetry bug above). This refinement was invisible to the original unit tests, which encoded the whole-column semantics; only manual visual QA exposed it.

---

## [009-feat-horizontal-scroll] Hotkeys `[` / `]`, not Shift/Ctrl/Alt + arrow

**Date:** 2026-06-23
**Feature:** 009-feat-horizontal-scroll
**Status:** Accepted

**Context:** Scroll needs two new keys. Arrows are already taken (sort column / column width). The TUI stack is gocui + nsf/termbox-go (`OutputNormal`), whose key modifiers are only `ModNone`/`ModAlt`.

**Decision:** Use the printable keys `[` (left) and `]` (right), registered on the `sysstat` view.

**Rationale:** termbox does not distinguish `Shift`/`Ctrl`+arrow (so e.g. `Shift+S` arrives as the plain rune `'S'`, not a modifier combo), and `Alt`+arrow is frequently intercepted by tiling terminal emulators and readline. Printable `[`/`]` work reliably across all terminals and read naturally as "move the window".

**Alternatives considered:** `Shift`/`Ctrl`+arrow (indistinguishable in termbox); `Alt`+arrow (terminal-intercepted). Both rejected.

---

## [009-feat-horizontal-scroll] Sort-column highlight takes priority over frozen-column bold

**Date:** 2026-06-23
**Feature:** 009-feat-horizontal-scroll
**Status:** Accepted

**Context:** The frozen first column's header name is rendered bold. The first column can simultaneously be the active sort column (`OrderKey == 0`), which `printStatHeader` already renders with a distinct escape sequence (`\033[47;1m`).

**Decision:** When both apply on column 0, the sort highlight wins; the frozen-bold adds nothing.

**Rationale:** Layering two bold/background escape sequences on one cell risks a garbled render. Sort state is the more actionable signal, and both states reading as "emphasized" is visually consistent.

**Alternatives considered:** A third combined style for the overlap — extra escape-sequence handling for a rare case, rejected as over-engineering.

---

## [010-feat-overview-dashboard] Instance overview as a verbose panel mode, not a new view

**Date:** 2026-06-25
**Feature:** 010-feat-overview-dashboard
**Status:** Accepted

**Context:** The roadmap asked for an instance-overview "dashboard". The two top panels (`sysstat`/`pgstat`) already are an always-on mini-overview, so a separate full-screen card-grid view would duplicate them and also incur view-count test churn (`TestNew`, `Test_filterViews`, `TestView_VersionOK`).

**Decision:** Implement the overview as a display **mode** toggled by `v` that expands the two existing panels with extra `label:value` rows. It reuses the free-form `printSysstat`/`printPgstat` render path and registers **no** `view.View`.

**Rationale:** A separate screen would duplicate the always-visible header (antipattern) and force a new `printStat` branch + view-count test churn. A mode adds zero registered views and rides with the DBA over any detail screen — the actual differentiator vs pg_activity, whose rich block is pinned only over the process list.

**Alternatives considered:** A separate full-screen `overview` view with a card grid — rejected (duplication antipattern, invasive `printStat` branch, view-count test churn).

---

## [010-feat-overview-dashboard] `view.Verbose` + `config.verbose` dual boolean, not an overloaded `CollectExtra`

**Date:** 2026-06-25
**Feature:** 010-feat-overview-dashboard
**Status:** Accepted

**Context:** The mode flag must reach both the collector (to gate the dear collection) and the renderer/layout, and it must coexist with the active view's existing enrichment. The closest precedent is `CollectExtra` (ADR [001]).

**Decision:** A dedicated `view.View.Verbose bool` (rides `viewCh` to `Collector.Update`) mirrored into `top.config.verbose` (read by renderer/layout), kept in sync by `toggleVerbose` via the `showExtra` write-into-all-views idiom.

**Rationale:** `CollectExtra` is a single mutually-exclusive `int` (paired with `CollectProcPidStat`) — verbose must coexist with the active view's enrichment, not displace it. A separate boolean is cleaner and avoids the `prevCollectExtra` Reset path entirely (see the next ADR).

**Alternatives considered:** A `CollectVerboseSystem` `CollectExtra` constant — rejected (mutual exclusivity + would fire the `prevCollectExtra` Reset).

---

## [010-feat-overview-dashboard] Pure `topBandLayout` geometry function

**Date:** 2026-06-25
**Feature:** 010-feat-overview-dashboard
**Status:** Accepted

**Context:** Historically the panel heights were hard-coded literals (`y1=4`) and `cmdline` sat on `y=3..5`. Verbose grows the band to 7/9 rows, which requires recomputing the band height, shifting `cmdline`/`dbstat` down, and a height-guard — the invasive core, touching the shared UI loop on every screen.

**Decision:** Extract the band/cmdline/dbstat coordinate arithmetic into a pure `topBandLayout(verbose, maxY)` (`top/layout.go`) and keep `layout()` to `SetView` plumbing. Compact (and the guard fallback) reproduces the historical literals byte-identically.

**Rationale:** A pure function makes the only non-trivial geometry table-testable without gocui (the [009] `visibleColumns` precedent); the compact path stays unchanged.

**Alternatives considered:** Inline literal coords in `layout()` — rejected (untestable, error-prone).

---

## [010-feat-overview-dashboard] All-three system collection in a branch after (not modifying) the `collectExtra` switch

**Date:** 2026-06-25
**Feature:** 010-feat-overview-dashboard
**Status:** Accepted

**Context:** Verbose shows iostat+nicstat+filesyst simultaneously, but the existing `switch c.config.collectExtra` collects disk/net/fs **mutually exclusively** (one side panel at a time). Reusing that switch for all three (R1) would alter side-panel behavior.

**Decision:** Add a verbose-gated branch **after** the untouched switch, collecting disk+net+fs each tick with `== nil` guards (a source already populated by an active side panel is not re-collected); a per-source error leaves that source `nil` (→ `n/a`) without aborting the sample.

**Rationale:** Leaving the mutual-exclusion switch untouched and adding a parallel branch keeps the side panels unaffected. Per-source prev/curr snapshots already live on `Collector`, so collecting all three does not interfere.

**Alternatives considered:** Modify the mutual-exclusion switch to collect all three — rejected (R1: would change side-panel behavior).

---

## [010-feat-overview-dashboard] `verboseCollectState` first-tick re-arm without relying on `Reset()`

**Date:** 2026-06-25
**Feature:** 010-feat-overview-dashboard
**Status:** Accepted

**Context:** Delta rows have no prior sample on the first tick and on every OFF→ON re-enable, and must render `n/a` (not `0`) then. The natural "first tick" signal would be `c.Reset()`, but `toggleVerbose` deliberately does **not** call `Reset()` (ADR above), so re-arm cannot depend on it.

**Decision:** Group the verbose collection state in a named `verboseCollectState` sub-struct on `Collector`. Set `verboseFirstTick = !prevVerboseActive` on entry to the verbose branch (covers the very first tick and each OFF→ON re-enable without a view change), bridged to the renderer via the public `System.VerboseFirstTick`. `Reset()` clears the sub-struct in lockstep with prev/curr, but the re-arm does not rely on it.

**Rationale:** A named sub-struct keeps verbose-specific fields from leaking across the shared `Collector`. Deriving the flag from `prevVerboseActive` (not `Reset()`, not `len(slice)==0` — the first-tick slice is already filled with a zero delta) makes the first-tick `n/a` correct regardless of the toggle's no-Reset semantics.

**Alternatives considered:** Key first-tick off `c.Reset()` (broken — verbose toggle skips Reset) or off `len(Diskstats)==0` (broken — slice is non-empty on the first tick). Both rejected.

---

## [010-feat-overview-dashboard] Archiving backlog via `count(.ready) × wal_segment_size`

**Date:** 2026-06-25
**Feature:** 010-feat-overview-dashboard
**Status:** Superseded in part by [017-feat-wal-archiver] "The verbose backlog moves off `pg_ls_dir`" — the aggregate's shape (count of `.ready` × `wal_segment_size`, its own `QueryRow`, degrade to `n/a`) stands; the **function choice and the privilege claim below do not**. Measurement on live PG 14 and PG 18 showed `pg_ls_dir` has ACL `{postgres}` — superuser only — so instead of degrading gracefully for `pg_monitor`, this aggregate never worked for that role at all, which is the most common monitoring role and the one the panel exists to serve.

**Context:** The replication row needs a WAL-archiving backlog signal that works over the network (no PL/Perl) and degrades cleanly when archiving is off.

**Decision:** `count(*)` of `.ready` entries in `pg_wal/archive_status` × `wal_segment_size` — pure SQL via `pg_ls_dir`, run as its own `QueryRow`. `n/a` on `archive_mode=off` / insufficient privileges (`pg_monitor`).

**Rationale:** Operationally that *is* the backlog, and pure SQL works remote with no PL/Perl. It adapts the exact existing precedent `count(1) * pg_size_bytes(current_setting('wal_segment_size'))` (`wal.go:6`).

**Alternatives considered:** LSN-diff `current_lsn − LSN(last_archived_wal)` — rejected (filename→LSN conversion is fiddly; lags non-linearly on archiver failure).

---

## [010-feat-overview-dashboard] Split `databases` into two queries to isolate the size aggregate

**Date:** 2026-06-25
**Feature:** 010-feat-overview-dashboard
**Status:** Accepted

**Context:** The `databases` row shows count + cache-hit (cheap, always available) **and** `sum(pg_database_size)` (expensive). One combined query would let a size-aggregate failure (or its cost) blank the cheap, always-available signals.

**Decision:** Two queries — `OverviewDatabases` (count + cache counters, cheap, always populated) and `OverviewDatabasesSize` (size sum, its own `QueryRow`, the only thing that gates `TotalSizeValid` and feeds the latency guard).

**Rationale:** Isolating the dear/fallible size aggregate means its failure or throttling degrades only the size/growth fields, leaving count + cache-hit intact. It is also the single source the latency guard throttles.

**Alternatives considered:** One combined query — rejected (a size failure would blank count/cache, and the dear aggregate could not be throttled independently).

---

## [010-feat-overview-dashboard] Latency guard threshold `max(refresh/4, 500ms)`, system rows never throttled

**Date:** 2026-06-25
**Feature:** 010-feat-overview-dashboard
**Status:** Accepted

**Context:** The dear no-twin aggregate (DB sizes/growth) can be costly on a loaded instance, but the system rows (iostat/nicstat/filesyst) must stay consistent with the full panels a DBA cross-checks. All cadence is hidden behind the single `z` interval knob — no second user knob.

**Decision:** Throttle **only** the dear no-twin aggregate via a per-source latency guard: skip its next collection when its last query exceeded `latencyGuardThreshold(refresh) = max(refresh/4, 500ms)` (named `verboseGuardFraction = 4`, `verboseGuardFloor = 500ms`), serving its last (**stale**) value — not `n/a` — and auto-resuming after a one-refresh cadence budget (`dbSizeThrottled` pure function). System rows collect every tick.

**Rationale:** System rows must never diverge from the full panels, so only the no-twin aggregate is throttled. A stale value is more honest than `n/a` for a value that merely lagged. The floor/fraction keeps the guard sane at both short (`refresh=1s` → 500ms floor) and long (`refresh=4s` → 1s) intervals; the exact constant was deferred from the tech-spec to task-decomposition.

**Alternatives considered:** A generic multi-rhythm scheduler now — rejected (YAGNI; the per-source seam suffices). Throttling system rows too — rejected (breaks the consistency promise).

---

## [011-refactor-tech-debt-paydown] Hard per-entry allocation cap + reject before make, not streaming

**Date:** 2026-06-25
**Feature:** 011-refactor-tech-debt-paydown
**Status:** Accepted

**Context:** `stat.NewPGresultFile` did `make([]byte, hdr.Size)` from an attacker-influenceable tar header (CWE-789) during `report` replay of an archive received from a third party.

**Decision:** Exported `stat.MaxResultFileSize int64 = 256 << 20`; `NewPGresultFile` rejects `bufsz < 0` and `bufsz > MaxResultFileSize` with an error **before** `make`. The `report.readTar` `meta.*`/stat branches inherit the cap via `NewPGresultFile`; the `sysinfo.*` branch (`io.ReadAll`) gets the same cap inline as defense-in-depth only.

**Rationale:** `json.Unmarshal` needs the whole buffer, so a cap+reject is clearer than a truncated `io.LimitReader` read. 256 MiB ≈ 300× the largest real entry (~817 KB), so it never rejects legitimate data. The const is `int64` so the comparison introduces no `int()` narrowing (no gosec G115). Only `meta`/`stat` are true pre-alloc sinks — `io.ReadAll` grows by bytes actually read, so the sysinfo cap is consistency, not a fix.

**Alternatives considered:** Streaming `io.LimitReader` (rejected — partial buffer breaks `json.Unmarshal`); archive signing/trust (rejected — out of scope; bound the allocation, do not authenticate).

---

## [011-refactor-tech-debt-paydown] Shared `rateUnitParts` core; `RateUnit` + `RateUnitPrefixed` delegate

**Date:** 2026-06-25
**Feature:** 011-refactor-tech-debt-paydown
**Status:** Accepted

**Context:** `top/stat.go:rateField` duplicated `pretty.RateUnit`'s overflow/divisor/ceil logic, differing only by a `" " + r/w` prefix between digits and unit. `RateUnit` had **no production callers** (tests only) — the verbose rows used the divergent copy.

**Decision:** Unexported `pretty.rateUnitParts(v, family, width) (field, unit)` holds the shared computation. `RateUnit` returns `field+unit` (byte-identical `9999MB/s`); new exported `RateUnitPrefixed(v, family, prefix, width)` returns `field+" "+prefix+unit`. `rateField` deleted, its four call sites repointed.

**Rationale:** The two output forms differ only by the separator, so the shared piece is the parts computation and the public funcs assemble differently. Keeping `RateUnit` byte-identical preserves its property-test suite. Byte-identity is locked by a boundary table of hardcoded literals (not a circular call to the deleted func) and the unchanged verbose goldens.

**Alternatives considered:** Generalize `RateUnit` with a separator param (rejected — changes its output, breaks its tests); delete `RateUnit` as dead code (rejected — documented feature-010 API with tests; churn without benefit).

---

## [011-refactor-tech-debt-paydown] `pretty.SizeWidth` + single `sizeFieldWidth = 8` for verbose Size fields

**Date:** 2026-06-25
**Feature:** 011-refactor-tech-debt-paydown
**Status:** Accepted

**Context:** The five verbose pgstat Size fields used bare `pretty.Size` (variable width), so columns and trailing labels breathed between samples; `naReserve` covered only fixed-width fields.

**Decision:** New exported `pretty.SizeWidth(v, width) = fmt.Sprintf("%*s", width, Size(v))` (right-align, never truncate — the `ReserveWidth` model). The five fields use a single `sizeFieldWidth = 8` const; their `n/a` fallbacks use `naReserve(sizeFieldWidth)` so value and `n/a` share the reserve. `wal size` stays a bare `Size` — it is the first field on its row and pushes no trailing label.

**Rationale:** Width 8 covers the widest realistic Size string (`1023.9M` = 7 chars) with one column of margin; beyond it the field widens deterministically rather than breaking. One reserve is simpler than per-field budgets. The fix is purely additive padding — digits/units are unchanged (`Size` itself untouched). A value-vs-`n/a` byte-offset test (RED before, GREEN after) is the regression lock.

**Alternatives considered:** Per-field width budgets (rejected — more complex, no benefit); making `Size` itself fixed-width (rejected — `Size` has other variable-width callers).

---

## [012-feat-pg19-compatibility-baseline] Beta apt channel: scope by component, install by target release

**Date:** 2026-07-25
**Feature:** 012-feat-pg19-compatibility-baseline
**Status:** Accepted

**Context:** the PG 19 test cluster needs beta packages, which live in the `-pgdg-testing` channel. The
original plan was to add that channel and hold it back with an apt-preferences pin at priority 100, so it
could not displace the installed PG 14–18 packages.

**Decision:** declare the beta channel with the major-version component only (`jammy-pgdg-testing 19`) and
install from it with an explicit `-t`. No apt-preferences pin.

**Rationale:** the probe contradicted the original reasoning twice. First, the repository publishes each
major in its own component: with `main` the package is invisible and `apt-cache policy` reports candidate
`(none)` — indistinguishable from "not packaged", which produced a false "feature is blocked" conclusion
before the source line was corrected. Second, the beta suite already ships `NotAutomatic`, so apt gives it
priority 100 unprompted and the planned pin merely restated the default. The real guarantee is the
component restriction; the real need is the opposite of a pin, because without `-t` the install fails on
the shared `libpq5`, which the stable channel outranks. `libpq5` does move to the beta version — one
client library serves every cluster, and it is backward compatible.

**Alternatives considered:** apt-preferences pin at 100 (rejected — a no-op); declaring the channel as
`main 19` (rejected — widens what the beta channel may supply for no benefit); building PostgreSQL from
source in the image (rejected earlier — the cluster would not match what users actually install).

---

## [012-feat-pg19-compatibility-baseline] Test connection refuses unmapped versions instead of falling back

**Date:** 2026-07-25
**Feature:** 012-feat-pg19-compatibility-baseline
**Status:** Accepted

**Context:** `NewTestConnectVersion` returned the oldest active cluster's port for any version absent from
its map, while its own doc comment promised an error.

**Decision:** return an error naming the version. Every call site passes a mapped literal, so no caller
changes behaviour.

**Rationale:** the fallback made a forgotten map entry invisible — subtests named after a new version
passed while exercising a different server, which is precisely how a "verified on PG N" suite can prove
nothing. The red step of the new test demonstrated it: a request for version 200000 connected
successfully. Note the limit of the fix: a missing entry now causes a skip, which is honest but still
green, so proving a version is reached still needs a deliberate stopped-cluster check.

**Alternatives considered:** keeping the fallback and covering it with an acceptance criterion — rejected
by the user in favour of fixing the cause.

---

## [012-feat-pg19-compatibility-baseline] Progress screens: new columns mid-layout, version-aware DiffIntvl

**Date:** 2026-07-25
**Feature:** 012-feat-pg19-compatibility-baseline
**Status:** Accepted

**Context:** PG 19 adds `started_by`/`mode` to the vacuum progress view, `started_by` to analyze and
`backup_type` to basebackup. Appending them at the tail would keep the diffed column indices stable.

**Decision:** insert them before the `state` column — after `relation` on vacuum and analyze, after
`duration` on basebackup — and let each selector carry the layout as a 3-tuple: vacuum 13/`{10,11}` →
15/`{12,13}`, analyze 12 → 13 with `{0,0}` unchanged, basebackup 11/`{9,9}` → 12/`{10,10}`. `UniqueKey`
stays 0, so the [007] 4-tuple is not needed.

**Rationale:** the columns read as attributes of the row, not as metrics, and the tail is where `query`
lives — the column horizontal scroll can push out of view. The cost is a version-dependent `DiffIntvl`,
which the `io.go`/`bgwriter.go` idiom already handles. That field is also the reason the selectors are
mandatory rather than cosmetic: a stale interval on the PG 19 layout lands on the percentage columns,
whose values parse as numbers, so the wrong diff succeeds silently and prints plausible nonsense. A replay
test pins both branches, and sabotaging the interval reddens only the PG 19 case.

**Alternatives considered:** appending at the tail (rejected — readability was the point); a 2-tuple for
analyze, whose interval never changes (rejected — sibling selectors differing for a reason invisible at the
call site).

---

## [012-feat-pg19-compatibility-baseline] Replication entries in the test image pg_hba

**Date:** 2026-07-25
**Feature:** 012-feat-pg19-compatibility-baseline
**Status:** Accepted

**Context:** the environment script generates a `pg_hba.conf` with two `trust` lines using the `all`
database keyword.

**Decision:** add explicit `replication` entries for every cluster, 14 through 19.

**Rationale:** `all` does not match physical replication connections, so `pg_basebackup` failed with "no
pg_hba.conf entry for replication connection" — meaning the basebackup progress screen, and therefore the
new `backup_type` column, could not be exercised at all. This is an environment fix benefiting every
version, not PG 19 work, and it had to land before the image was built and pushed, since the script is
baked in.

**Alternatives considered:** none — the screen is unverifiable otherwise.


## [013-feat-activity-xmin-horizon] Parallel grouping via a derived column, not the raw `leader_pid`

**Date:** 2026-07-26
**Feature:** 013-feat-activity-xmin-horizon
**Status:** Accepted

**Context:** the roadmap scoped the parallel half of this feature as "expose `leader_pid` so parallel
workers can be sorted next to their leader".

**Decision:** expose `coalesce(leader_pid, pid)` under the name `leader` instead.

**Rationale:** `leader_pid` is NULL for the leader itself — it is non-empty only on workers. Sorting
by the raw column therefore does not achieve the stated goal at all: the leader sorts into the NULL
block together with every unrelated backend, away from its own workers. Confirmed on a live 4-worker
scan during acceptance. The derived column gives the leader and all its workers one value and leaves
unrelated backends on their own PIDs. The cost is that the column is not a catalog field, which is
why `report -d -A` says so explicitly.

**Alternatives considered:** the raw `leader_pid` (rejected — does not group); the derived value under
the name `leader_pid` (rejected — the name would then lie about its source); a "hide parallel workers"
toggle (rejected — duplicates the existing filter machinery for a narrower case).

---

## [013-feat-activity-xmin-horizon] `backend_xid` kept as a raw column though only its presence matters

**Date:** 2026-07-26
**Feature:** 013-feat-activity-xmin-horizon
**Status:** Accepted

**Context:** the raw `backend_xmin` was dropped from the planned column set as an unreadable bigint
superseded by the derived `horizon_xacts`. The same argument applies to `backend_xid`, whose numeric
value is equally meaningless — only blank-versus-set carries information.

**Decision:** keep `backend_xid` as a raw catalog column rather than synthesising a boolean indicator.

**Rationale:** it answers a question nothing else on the screen answers — has this transaction
written — which decides whether terminating it is cheap. The `query` column does not answer it and
actively misleads: for an `idle in transaction` session it holds the *last* statement, so a
transaction that ran `INSERT` then `SELECT` looks read-only. Reproduced during acceptance: a session
showed `pg_sleep` in `query` while `backend_xid` was set. As for the form, `backend_xid` is a catalog
name a DBA already knows, whereas a synthesised yes/no column would need its own explanation, and
pgcenter has no precedent for inventing boolean columns — the boolean on the slots screen comes from
the catalog.

**Alternatives considered:** dropping it with `backend_xmin` (rejected — loses the kill-safety signal);
a synthesised indicator column (rejected — new idiom, needs explaining, no precedent).

---

## [013-feat-activity-xmin-horizon] Empty cells sort last in every comparator mode

**Date:** 2026-07-26
**Feature:** 013-feat-activity-xmin-horizon
**Status:** Accepted

**Context:** `PGresult.sort` chose its comparator from row 0 and let a blank parse as `0`. On a column
that is blank for most rows — which the new horizon columns are — the mode was effectively decided by
which row happened to be first, and blanks were indistinguishable from a genuine zero.

**Decision:** choose the mode from the first non-empty cell, and order empty cells after all non-empty
ones regardless of direction and of comparator mode, strings included. Emptiness is decided by the
rendered string, not by `sql.NullString.Valid`.

**Rationale:** `horizon_xacts = 0` is a real state ("holds a snapshot taken right now") that must not
collide with "holds no snapshot". Applying the rule uniformly is the *smaller* implementation — one
wrapper around all three comparators rather than the same wrapper plus a carve-out — and states as one
sentence with no exceptions. Keying on `Valid` was rejected on two grounds: every render path prints
`.String` alone, so a NULL and a genuine empty string are indistinguishable on screen and ordering
them differently would be inexplicable; and `diff()` sets `Valid` true unconditionally inside the
`DiffIntvl` range, so the rule would behave differently on diffed and non-diffed screens.

Honest framing of the blast radius: for numeric columns this is a correctness fix, for strings it is a
presentation choice. The most visible beneficiary is the `replslots` default sort key, whose SQL
already declared `DESC NULLS LAST` — the change brings Go into agreement with the query.

**Alternatives considered:** fixing only the mode selection (rejected — blanks would still collide
with a genuine zero); restricting the rule to numeric and duration modes (rejected — more code and an
exception a maintainer would have to re-justify).

---

## [013-feat-activity-xmin-horizon] Branch at PG 13 although the boundary cannot be verified live

**Date:** 2026-07-26
**Feature:** 013-feat-activity-xmin-horizon
**Status:** Accepted

**Context:** `leader_pid` arrived in PG 13, but the test image carries PG 14–19 only.

**Decision:** branch at PG 13 anyway, as an early return above the existing selector switch, and pin
the boundary from both sides in the table test.

**Rationale:** correctness follows the catalog, not the fixture set; branching at 14 would withhold
working columns from PG 13 for no reason other than our own test matrix. The consequence has to be
stated rather than hidden: writing `140000` where `130000` belongs would pass every live check, so the
table test is the only guard that exists. Placing the new branch as an early return keeps the historic
switch untouched, so `PgStatActivityDefault` still names that switch's `default:` case.

An earlier draft renamed the constants to make `Default` the newest branch, justified by a project
convention that turned out not to exist — `wal.go` and `progress_vacuum.go` do the opposite of each
other and `bgwriter.go`/`io.go` have no `Default` at all. The early return achieves the same goal
without touching five files.

**Alternatives considered:** branching at 14 (rejected — matches fixtures, not reality); adding a PG 13
cluster (rejected — disproportionate, PG 13 is past EOL); renaming the constants (rejected — rested on
a convention that does not exist).

---

## [015-feat-tui-papercuts] One cmdline composer fed by an ambient config

**Date:** 2026-08-02
**Feature:** 015-feat-tui-papercuts
**Status:** Accepted

**Context:** A persistent filter indicator has to appear on every cmdline write, but the writers are
reached from 19 functions across 11 files, four of which (`showPgConfig`, `editPgConfig`,
`showPgLog`, `resetStat`) have no `config` in scope at all. There are 44 existing call sites.

**Decision:** A package-level `cmdlineCfg *config` in `top/`, written exactly once by
`setCmdlineConfig` called from `RunMain`, dereferenced only inside `g.Update` closures or key
handlers. All existing call sites keep their signature.

**Rationale:** Threading the config explicitly costs 44 call-site edits plus four helper signatures
and their keybinding registrations — a large mechanical diff across files that three waves were
editing concurrently, for a dependency that is genuinely process-global in a single-instance TUI.
Setting it from `RunMain` rather than `newApp` matters: `newApp` runs in unit tests, and an ambient
set there would leave one test's config visible to every test that follows. That is safe today only
because nothing in `top/` calls `t.Parallel()` — an undocumented invariant not worth depending on.

**Alternatives considered:** Explicit threading (rejected on diff size and cross-wave merge risk,
not on principle). `sync.Once` (guards a second write that cannot happen). Note this is the first
package-level mutable var in `top/`; `internal/version` and `internal/stat/procpidstat.go` have
package vars, but they hold immutable data.

---

## [015-feat-tui-papercuts] Reserve the input field's room before composing the dialog prompt

**Date:** 2026-08-02
**Feature:** 015-feat-tui-papercuts
**Status:** Accepted

**Context:** The dialog input field was positioned from the raw prompt length, assuming an empty
cmdline. With a persistent indicator that assumption breaks. It was already broken without one: the
93-character state-mask prompt puts the field's left edge right of its right edge on an 80-column
terminal, `gocui.SetView` rejects the coordinates, and the error propagates to `MainLoop`, which
tears down and rebuilds the entire UI. Reproducible at startup on `master`.

**Decision:** Compose the prompt against a width budget that already excludes the field's reserved
minimum, so an overlong prompt is **truncated** (with an ellipsis spent from the same budget) rather
than overlaid by the field. The x0 clamp remains as a backstop that provably never bites.

**Rationale:** Clamping alone keeps the dialog on screen but slides the field over the prompt's
tail, contradicting the alignment requirement. Truncating satisfies both at once. The prefix is
rendered at the same width the writer uses, so the measured line and the drawn line are the same
string by construction rather than by coincidence — the one place where two independently correct
pieces could silently disagree.

**Alternatives considered:** Clamp and accept the overlay (contradicts an approved criterion);
shorten the prompt strings themselves (changes user-visible text unrelated to the feature).

---

## [015-feat-tui-papercuts] Probe the existing window function instead of recomputing the offset

**Date:** 2026-08-02
**Feature:** 015-feat-tui-papercuts
**Status:** Accepted

**Context:** Auto-scrolling to the sort column needs the smallest offset at which that column is
visible. The admission rule lives in `visibleColumns`, whose marker-reservation arithmetic ADR
[009] records as error-prone — it shipped a bug invisible to unit tests.

**Decision:** Walk candidate offsets and ask `visibleColumns` whether the column is inside the
returned window; take the first that admits it. Where no offset admits it at all — a terminal
narrower than the frozen column — leave the offset untouched.

**Rationale:** Any independent computation would be a second implementation of the same subtle rule.
The function is pure and the column count is bounded by the widest screen. The research sketch
returned the last index in the no-fit case, which would jerk the window to an arbitrary edge; the
acceptance criterion overrode it.

**Alternatives considered:** Direct backward-walk arithmetic (a second source of truth for the
marker rule).

---

## [016-feat-pause-display] The frozen frame is owned by the gocui goroutine, for reads as well as writes

**Date:** 2026-08-04
**Feature:** 016-feat-pause-display
**Status:** Accepted

**Context:** Pausing means keeping one `stat.Stat` alive and re-rendering it on demand. That frame is
produced on the worker goroutine and drawn inside `g.Update` closures on the gocui goroutine, and it
carries a second half — the logtail buffer — that is born inside the render closure, not with the
sample.

**Decision:** `frameStore` (`top/pause.go`) is written and read only on the gocui goroutine, with no
mutex and no atomic. Publication happens at the tail of `renderFrame`, inside the closure. `statLoop`
receives neither `*app` nor the store; its `repaint` parameter is a bare `func()`.

**Rationale:** The happens-before chain (collector send → worker receive → `g.Update(f)` →
`MainLoop` receive → `f(g)`) already makes the frame visible inside the closure, so a lock would add
ceremony without adding safety. The read half is what makes it strict: a gate that called the printer
directly would read the store on the worker goroutine, and a torn read (`Nrows` from one sample,
`Values` from another) is a slice-bounds panic inside a `g.Update` closure — gocui does not recover
those. Keeping `*app` out of `statLoop`'s signature means the racy shape cannot be written by
inattention; it is the feature's one structural guarantee, and everything else is convention.

**Alternatives considered:** A mutex around the store (rejected — hides the ownership rule and invites
worker-side reads). A deep copy per frame (rejected — [016] made `printDataCell` non-mutating instead,
so the store is a retention, not a duplication, and the render of a stored frame is idempotent).

---

## [016-feat-pause-display] The paused gate drains and repaints; only the live path publishes

**Date:** 2026-08-04
**Feature:** 016-feat-pause-display
**Status:** Accepted

**Context:** Under pause the collector must not be stopped or throttled — `collectStat` reaches its
`viewCh` receive only after a successful `statCh` send, and ~17 key handlers push on the unbuffered
`viewCh`.

**Decision:** The gate receives every frame unconditionally, discards it, and answers with a repaint
of the store. The store is published only on the live render path; a repaint never writes to it.

**Rationale:** Drain-and-discard is the only non-hanging shape: a gate that stopped receiving would
park the collector, the first keypress would block `MainLoop` forever, and `Space` itself could not
recover it. Publishing on repaint would restamp the frame with the repaint's own clock — the header
would tick on a frozen screen, defeating the freeze — and would re-store the logtail buffer from
itself. Because the discard is what triggers the repaint, the five render-only keys need no new
plumbing: their existing `viewCh` push makes the collector emit a frame, and the gate turns it into a
redraw.

**Alternatives considered:** Pausing the collector (deadlock). Buffering `statCh` (moves the stall,
does not remove it). Repainting only on demand rather than per tick (leaves resize and dialog paths
without a trigger).

---

## [016-feat-pause-display] Decisions inside `g.Update` closures get their own callable unit

**Date:** 2026-08-04
**Feature:** 016-feat-pause-display
**Status:** Accepted

**Context:** A `g.Update` closure cannot be entered from a unit test — its failure site is
`g.View(...)`, and neither `*gocui.Gui` nor `*gocui.View` is constructible outside the gocui package.
Anything decided inside such a closure is therefore unverifiable by construction.

**Decision:** Every non-trivial decision on the repaint path is a separately callable unit that the
closure merely calls: the failure latch is a method on the store returning "emit a message?"; the
live/repaint distinction is a `renderParams` value built by one constructor per path; the logtail
source choice is `selectLogtail(params, read)` with the live read passed as a closure.

**Rationale:** Two review rounds produced the same defect twice — a test that looks like proof and
cannot fail. Both survived reading and were caught only by mutating production code and watching the
suite stay green. Extracting the decision is what turns "a reviewer read the closure carefully" into
"a mutation makes a named test go red". The cost is one small function per decision; the alternative
is an invariant defended by inspection alone.

**Alternatives considered:** Documenting the invariants in comments and relying on review (this is
what failed twice). A fake `*gocui.Gui` (not possible outside the package). Deferring everything to
the stand run (too coarse — the stand cannot isolate a single branch).

---

## [017-feat-wal-archiver] `has_function_privilege()` cannot guard a privileged call — measured, not assumed

**Date:** 2026-08-06
**Feature:** 017-feat-wal-archiver
**Status:** Accepted

**Context:** The `archiver` screen calls `pg_ls_archive_statusdir()`, which needs superuser or
`pg_monitor`. The obvious way to keep the rest of the screen alive for a role without it is to hide
the privileged call behind `has_function_privilege()` and let the column degrade instead of the
screen.

**Decision:** Do not attempt it in SQL. The privileged call is unconditional and a role without
`pg_monitor` loses the whole screen, which then retries next tick — the same shape the `wal` screen
already has with its unconditional `pg_ls_waldir()`.

**Rationale:** PostgreSQL checks EXECUTE at **function-node initialisation**, not when a row would
need the value, so every guarding form fails alike: `CASE` with an uncorrelated subquery (which
becomes an InitPlan and is evaluated first), `CASE` with a correlated subquery, and `LEFT JOIN
LATERAL … ON has_function_privilege(...)`. All three were run on a live PG 18 under a purpose-made
privilege-less role and all three raised the permission error. This closes a whole class of future
attempts: the guard has to live outside the statement, not inside it.

**Alternatives considered:** two query variants of equal width, chosen in Go from a connect-time
privilege probe — technically sound and the only surviving option, rejected here because it would fix
half the WAL area for a role that cannot use the other half anyway. If per-column degradation is ever
wanted, it must be done for both screens at once, as its own change.

---

## [017-feat-wal-archiver] The verbose backlog moves off `pg_ls_dir` to `pg_ls_archive_statusdir()`

**Date:** 2026-08-06
**Feature:** 017-feat-wal-archiver
**Status:** Accepted
**Supersedes (in part):** [010-feat-overview-dashboard] "Archiving backlog via `count(.ready) ×
wal_segment_size`" — its function choice and its claim about `pg_monitor`.

**Context:** ADR [010] assumed `pg_monitor` was enough to run the archiving-backlog aggregate and
that insufficient privileges would merely degrade the field to `n/a`.

**Decision:** `OverviewArchivingBacklog` counts `.ready` entries via `pg_ls_archive_statusdir()`.
The output (bytes) and the degrade-to-`n/a` path are unchanged.

**Rationale:** The assumption was wrong, and measurement on live PG 14 and PG 18 is what showed it:
`pg_ls_dir` has ACL `{postgres}` — superuser only — while `pg_ls_waldir` and
`pg_ls_archive_statusdir` are `{postgres, pg_monitor}`. So the most common monitoring role saw `n/a`
permanently and never got the first signal that archiving had stopped. Two consequences are accepted
knowingly: the new function is `missing_ok=true`, so a cluster whose `archive_status` directory is
gone now reports a confident `0` instead of `n/a` (a damaged data directory, where the backlog is the
least of the operator's problems) — and it renders as a bare `0`, not `0 B`, because the size
formatter's zero case returns the digit alone. And it returns `SETOF record`, stating every file,
where `pg_ls_dir` returned names only; since the verbose panel rides every screen, that walk is now
paid on every screen. Showing the signal is worth more than saving the walk.

**Alternatives considered:** leaving the panel alone and correcting the user-spec's framing — rejected
by the roadmap owner in favour of fixing the signal. Doing it as a separate task later — rejected: the
roadmap's mandate was to enter the WAL area exactly once.

---

## [017-feat-wal-archiver] The report always discards the first sample, so a pass-through screen loses real data

**Date:** 2026-08-06
**Feature:** 017-feat-wal-archiver
**Status:** Accepted

**Context:** `report -W a` over an N-tick recording prints N−1 rows. The user-spec had promised one
row per tick.

**Decision:** Accept it and document it rather than fix it. The user-spec's scenario was corrected to
"one row per tick, except the first".

**Rationale:** The replay loop drops the first sample of a run because a **diffed** screen has nothing
to diff it against. For a screen with `DiffIntvl{0,0}` the first sample *is* printable data and is
dropped anyway. This is not introduced here — every pass-through screen behaves this way today,
`activity` included — and it is worth recording because the reasoning does not survive contact with
this class of screen: whoever next adds a `{0,0}` screen will lose a row and should know it is
expected, not a bug in their view.

**Alternatives considered:** skip the discard when `DiffIntvl == {0,0}` — rejected as surgery on a
shared path with golden churn across unrelated screens; if it is ever done, it is its own change with
its own review.

---

## [017-feat-wal-archiver] An archive with no matching entries prints nothing at all — no rows, no header

**Date:** 2026-08-06
**Feature:** 017-feat-wal-archiver
**Status:** Accepted

**Context:** The user-spec promised "header only" for a report over an archive containing no samples
of the requested screen.

**Decision:** No data rows and no column header — only the three INFO lines every report emits at
start-up — and exit 0. The user-spec's edge case and its acceptance criterion were corrected to match
the code.

**Rationale:** The header cannot be printed: `printStatHeader` returns early unless the view has been
aligned, and alignment happens inside the data branch, so with no samples there is nothing to align
from and nothing is printed. A "no data" notice exists for exactly one screen, `procpidstat`, and
giving a second screen one would introduce behaviour no other screen has. Recorded because the
question ("shouldn't it at least say something?") will be asked again for the next screen.

**Alternatives considered:** an INFO line for empty reports — rejected as inconsistent with every
other screen; making it consistent across all screens is its own change.

---

## [017-feat-wal-archiver] Report flag values are a closed whitelist, because `ReportType` is not a label

**Date:** 2026-08-06
**Feature:** 017-feat-wal-archiver
**Status:** Accepted

**Context:** `-W` became a string flag (`w`/`a`), joining `-J`, `-D`, `-P`, `-X` in taking a
sub-selector value. The question is what an unrecognised value should do.

**Decision:** map only the known letters, with no `default` arm; anything else falls through and the
command exits with `report type is not specified, quit`. Tests cover other flags' letters (`c`, `t`,
`g`) explicitly, not just one arbitrary unknown string.

**Rationale:** `ReportType` is load-bearing, not an inert label — it is the tar-entry filter in
`isFilenameOK` and the key into the view map. A value leaking through would select a zero-value
`view.View` and produce a **silently empty report** rather than an error, which is the worst possible
outcome for a report tool: a clean exit that shows nothing. Failing closed keeps the flag family
consistent — `-D`/`-J` already behave this way.

**Alternatives considered:** defaulting an unrecognised value to `wal` — rejected: it would silently
run a different report than the operator asked for.

---

## [017-feat-wal-archiver] One shared test-role helper, and it must not take `*testing.T`

**Date:** 2026-08-06
**Feature:** 017-feat-wal-archiver
**Status:** Accepted

**Context:** Two packages (`internal/query` and `internal/stat`) needed to prove privilege behaviour
in both directions — a query succeeds under a `pg_monitor`-only role and fails without it. That needs
`CREATE ROLE`/`GRANT`/`SET ROLE`, of which the tree contained none, and the test image is deliberately
frozen so the roles cannot be baked into the fixtures.

**Decision:** one helper, `postgres.SetupTestRole`, in `internal/postgres/testing.go` — the existing
shared home for test helpers, imported by both packages. It creates the role idempotently at test
time, optionally grants `pg_monitor`, and the callers always `RESET ROLE` afterwards.

**Rationale:** the wave-conflict analysis compared *files* and missed that two tasks were adding
package-level helpers to the **same Go package** — two identically-named helpers do not compile, and
two differently-named copies are duplication a reviewer would rightly reject. The non-obvious
constraint, and the reason this is worth an ADR: `internal/postgres/testing.go` has **no build tag**,
so it links into the production binary. The helper therefore returns an `error` and must never take a
`*testing.T` or import `testing` — the natural signature for a test helper is the one thing that file
cannot have. Roles are not dropped afterwards: reusability across repeated runs is the point, correct
for ephemeral CI containers and worth knowing on a long-lived cluster.

**Alternatives considered:** per-package helpers (duplicated logic in one package); baking the roles
into the test image (needs an image bump and changes what every existing test sees); skipping the
privilege tests and relying on the stand — rejected, that is exactly the gap that let the wrong
`pg_ls_dir` privilege assumption survive into ADR [010] unnoticed.

---

## [017-feat-wal-archiver] The `archive_status` walk was measured and left unthrottled

**Date:** 2026-08-06
**Feature:** 017-feat-wal-archiver
**Status:** Accepted

**Context:** The `.ready` listing runs every tick, in the TUI and in `pgcenter record`, and after the
backlog function swap the verbose panel pays an `lstat` walk of the same directory on every screen.
The screen is opened exactly when that directory is largest. The outcome was agreed in advance so the
measurement could not end in a shrug: bad numbers mean throttling, acceptable numbers mean the
remainder is written down.

**Decision:** no throttling. The numbers live here so the next person asking "how expensive is that
directory walk" has an answer without re-measuring.

**Rationale:** measured on the stand under the conditions the design fixed — a `pg_monitor`-only role
(for a superuser the comparison would be 1 walk → 2; for `pg_monitor` it is genuinely 0 → 1, because
the old aggregate failed instantly), verbose on, a concurrent `pgcenter record`, 200 005 `.ready`
files. Backlog query: ~1108 ms mean, against 0.9 ms on an empty directory. View-switch latency:
70–240 ms, i.e. no input lag. Effective refresh with verbose on: 1.9 s/tick against 1.0 s/tick for a
`master`-built binary — at that size the feature halves the refresh rate, on every screen. It is
accepted anyway because the cost is linear at ~5.5 µs per file: 5 000 segments ≈ 28 ms, 20 000 ≈
110 ms, both inside the noise. The doubling needs 200 000 segments — **3.1 TB of unarchived WAL** — a
state that would be noticed long before, and in which a two-second refresh is nowhere near the
operator's biggest problem.

**Deliberately not recorded as tech debt.** The roadmap owner declined: a debt entry is a commitment
to fix, and there is no intention to fix this. If it is ever reopened, the machinery already exists —
[010]'s `verboseCollectState` + `latencyGuardThreshold`, today used only for the DB-size aggregate —
and it would need applying in two places: the verbose panel's aggregate (which is what drops the
refresh rate, since it runs on every screen) and the screen's own `.ready` sub-select.

**Alternatives considered:** applying the latency guard now — briefly started, then stopped once the
per-file cost was put against realistic backlog sizes; reverting the panel to `pg_ls_dir` — rejected,
it restores the `n/a` this part of the feature exists to remove.


---

## [018-feat-tables-autovacuum-area] Any recorded column-layout change is a replay boundary

**Date:** 2026-11-27
**Feature:** 018-feat-tables-autovacuum-area
**Status:** Accepted

**Context:** `record -a` can append samples written by different pgcenter versions while the recorded
PostgreSQL version stays the same. The PG 19 `tables` and `indexes` layouts make this ordinary valid
input, but replay previously treated only a server-version change as a boundary. Reusing the old
layout could produce cross-layout deltas, stale headers/widths, or a sort index pointing at another
column.

**Decision:** In `report.processData`, treat either a recorded-version change or a previous/incoming
column-list change as a boundary. The first new-layout sample replaces the previous snapshot and is
not diffed. Reconfigure the view, clear alignment and stale column widths, reset header cadence,
restore the captured seed sort, and re-resolve the requested `-o` column against the new layout.
Apply the same rule to widening and narrowing layouts and to blank or populated values.

**Rationale:** A deterministic boundary preserves valid archives without inventing a delta between
incompatible samples. Restoring all layout-derived state is necessary; keeping diff indices in bounds
alone would still render or sort against stale metadata.

**Alternatives considered:** Reject mixed pgcenter layouts (rejected — a safe replay boundary keeps
valid appended archives usable); retain the version-only check plus diff-bounds assertions (rejected —
that does not reset rendering or sort state).

**Consequences:** Existing single-layout archives are unchanged, and mixed old/new relation layouts
replay in both directions. This is not a fix for attacker-declared malformed dimensions; debt [020]
remains open. The accepted SC-10 evidence is preserved under
`docs/features/archive/018-feat-tables-autovacuum-area/acceptance/runs/feature-r3/`.

---

## [018-feat-tables-autovacuum-area] Deliberate live-only views keep NotRecordable and report a named reason

**Date:** 2026-11-27
**Feature:** 018-feat-tables-autovacuum-area
**Status:** Accepted
**Supersedes (in part):** [008-feat-record-report-0-11-views] "Lift NotRecordable only" — only its
closing observation that no production view used `NotRecordable`; the pure-SQL retrofit decision is
unchanged.

**Context:** `autovacuum_scores` deliberately remains live-TUI-only while its recorded column contract
settles. Filtering it as merely unsupported by the connected server would give a false reason, while
silently dropping it would hide the omission.

**Decision:** Keep `view.View.NotRecordable` as a supported production contract. `record.filterViews`
removes deliberate live-only views before version/extension filtering, sorts their names, and prints
one deterministic `INFO: <name> is not recordable (live TUI only), skip recording it` line per view.

**Rationale:** The recorded format is a compatibility promise and need not be frozen before the screen
has settled through use. A named operational message states both what was omitted and why without
expanding the recording format or misreporting PostgreSQL support.

**Alternatives considered:** Record the screen immediately (rejected — premature compatibility
surface); hide the exclusion or fold it into the aggregate unsupported count (rejected — respectively
opaque and false); add public counters for every exclusion category (rejected as unnecessary surface).

**Consequences:** `NotRecordable` and its filtering branch remain live production behavior rather than
a synthetic-only compatibility remnant. Future deliberate live-only views inherit the same truthful,
deterministic exclusion message; record/report support for this screen remains a separate 0.13.0 item.

---

## [019-feat-replication-recovery-area] Secondary row ordering is an opt-in view contract

**Date:** 2026-11-30
**Feature:** 019-feat-replication-recovery-area
**Status:** Accepted

**Context:** Subscription rows must order equal `apply_errors` values by `subname` ascending in both
raw initial frames and per-interval deltas. SQL ordering alone cannot guarantee that invariant: rows
with equal deltas can have different cumulative bases and arrive in an order that does not match the
required tie-break.

**Decision:** Add `OrderSecondaryEnabled`, `OrderSecondaryKey`, and `OrderSecondaryDesc` to the
internal view/sort contract. Apply the secondary comparator only after primary values compare equal,
with stable input order as the final fallback. Only `subscription` enables it, selecting `subname` at
index 0 ascending; every other view retains its previous single-key behavior.

**Rationale:** An explicit per-view contract handles raw and delta frames without a view-name special
case in the collector and without changing ordering across unrelated screens.

**Alternatives considered:** SQL-only ordering (rejected — equal deltas with different cumulative
bases bypass it); secondary sorting for every view (rejected — unrelated ordering changes); keying by
`subname` instead of `subid` (rejected — rename breaks row identity).

**Consequences:** Existing screens are unchanged by default. A future screen needing deterministic
ties must opt in explicitly and test both raw and delta frames with unequal cumulative bases.

---

## [019-feat-replication-recovery-area] The shared GA test image uses a loopback-only PG 19 standby

**Date:** 2026-11-30
**Feature:** 019-feat-replication-recovery-area
**Status:** Accepted

**Context:** The shared PostgreSQL 14–19 fixture previously had no real standby, leaving recovery-aware
WAL paths verified only by substitution. The mandatory image rebuild also had to move PG 19 from its
former beta package channel to stable packages after GA.

**Decision:** Publish and digest-pin `lesovsky/pgcenter-testing:0.0.12` with stable PG 19 packages,
unchanged primary endpoints 21914–21919, and a separate PG 19 standby at container
`127.0.0.1:22919`. Keep its listener/HBA loopback-only, require recovery plus non-NULL received WAL,
and run the four named standby tests without skips in both workflows. Acceptance Go/PostgreSQL clients
execute inside the fixture network namespace; host-side record/report/tmux paths remain host-side.

**Rationale:** A real standby closes the shared verification gaps [006]/[010], while stable packages
close [017]. Host loopback and container loopback are different network namespaces, so ordinary port
publishing cannot reach this listener. Host networking on a non-isolated host would also expose the
pre-existing wildcard/trust primary fixtures.

**Alternatives considered:** Substitution-only tests (rejected — not live standby evidence); host port
publishing (rejected — wrong network namespace); host networking (rejected — unsafe fixture exposure);
six primary/standby pairs (rejected — unnecessary fixture expansion).

**Consequences:** All future fixture users inherit the stable GA image and an additional isolated
standby. The exact published digest is
`sha256:841bfa54fc3c444532d5849043df130304b8d8ed11ce35229523f27d2d3860b2`; full CI and Docker
smoke evidence is preserved in CI run 46253331370 and the archived feature artifacts.
