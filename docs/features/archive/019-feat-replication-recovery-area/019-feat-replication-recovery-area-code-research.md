# Code Research: 019 — Replication and recovery area

Research date: 2026-11-28. Repository state: `develop` at `798c8ac` (`fix(top): remove redundant MainLoop error check (#156)`). Requested tier: standard; inherited model mode.

This is a read-only investigation. No production code or other documentation was changed. No previous `019-*-code-research.md` or approved `019-*.md` user spec existed; the only feature-local input was the empty interview journal, `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-interview.yml`. The roadmap entry is therefore the current scope statement, not an approved user contract.

**Tech-spec correction (2026-11-28):** the original research incorrectly placed the seven subscription conflict counters at PG17. Re-verification against `REL_17_STABLE` and `REL_18_STABLE` `system_views.sql` proved that PG17 has the same five columns as PG15/16 and PG18 introduces the twelve-column layout. The contract owner approved correcting the user spec and this research to PG15–17 = 5, PG18 = 12, PG19 = 14 before technical design continued.

Paths below are relative to `/home/lesovsky/Git/github.com/lesovsky/pgcenter`. PostgreSQL facts were checked against versioned official documentation and stable-branch source. No local PG fixture was listening on ports 21915–21919 or the candidate standby port 22919, so no live-query or test result is claimed.

## Executive findings

1. **`replslots` is already recordable.** It has a hybrid `pg_replication_slots LEFT JOIN pg_stat_replication_slots` query, 15 columns, `DiffIntvl{6,13}`, `OrderKey=4`, and `NotRecordable=false`; `report -L` and golden replay tests already exist (`internal/query/replication_slots.go:14-40`, `internal/view/view.go:178-189`, `cmd/report/report.go:163-164`, `report/report_record_replslots_test.go:18-58`). Adding PG19 columns is a recorded-format change, not merely a TUI change.
2. **Subscription stats need three catalog layouts if all documented counters are exposed:** PG15–PG17 have five raw columns, PG18 has twelve, and PG19 has fourteen. PG18 introduced the conflict counters; PG19 separately adds sequence errors, renames the table-sync counter, and adds **`confl_update_deleted`**, not a column named `update_deleted`. Sources: [PG15 subscription stats](https://www.postgresql.org/docs/15/monitoring-stats.html#MONITORING-PG-STAT-SUBSCRIPTION-STATS), [PG16](https://www.postgresql.org/docs/16/monitoring-stats.html#MONITORING-PG-STAT-SUBSCRIPTION-STATS), [PG17](https://www.postgresql.org/docs/17/monitoring-stats.html#MONITORING-PG-STAT-SUBSCRIPTION-STATS), [PG18](https://www.postgresql.org/docs/18/monitoring-stats.html#MONITORING-PG-STAT-SUBSCRIPTION-STATS), [PG19](https://www.postgresql.org/docs/19/monitoring-stats.html#MONITORING-PG-STAT-SUBSCRIPTION-STATS), and the stable-branch view definitions linked in §9.
3. **`pg_stat_recovery` is at most one row, not multi-row.** It returns no rows on a primary and no rows without `pg_read_all_stats`; it does not raise a privilege error. `pg_monitor` inherits `pg_read_all_stats`, so the usual monitoring role can see the row on a standby ([PG19 recovery view](https://www.postgresql.org/docs/19/monitoring-stats.html#MONITOR-PG-STAT-RECOVERY-VIEW), [predefined roles](https://www.postgresql.org/docs/19/predefined-roles.html#PREDEFINED-ROLES), [`xlogfuncs.c`](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/access/transam/xlogfuncs.c)).
4. **The [018] replay-boundary work is necessary but not sufficient for old PG19 `replslots` archives.** It handles transitions between old and new recorded column lists, but an archive containing only pre-feature PG19 samples still gets configured with the new version-selected diff interval (`report/report.go:271-319`). If the new interval exceeds the old 15-column rows, the existing diff loop indexes beyond them (`internal/stat/postgres.go:619-655`). A legacy-layout strategy is a product requirement, not optional cleanup.
5. **One PG19 standby is the minimum useful fixture.** It can cover recovery plus both standby SQL debt paths without changing the six existing primary endpoints. Creating the fixture alone does **not** retire debt [006]/[010]: tests must create a physical slot on the standby, execute `replslots` with recovery-aware options, and execute both `OverviewReplicationLag` and `OverviewReplicationSlots` (`docs/tech-debt.md:331-351`).
6. **PG19 is now GA.** PostgreSQL announced it on 2026-11-19, so roadmap language about a future GA and a later RC/GA verification is stale ([release announcement](https://www.postgresql.org/about/news/postgresql-19-released-3449/)). The test image still installs PG19 from `jammy-pgdg-testing`; active debt [017] is now actionable (`testing/Dockerfile:22-39`, `docs/tech-debt.md:245-256`).

---

## 1. Entry Points

### 1.1 Existing `replslots` query and selector

**Files:** `internal/query/replication_slots.go`, `internal/query/replication_slots_test.go`.

Actual production signature:

```go
func SelectStatReplicationSlotsQuery(_ int) (string, int, [2]int)
```

It currently returns `(PgStatReplicationSlots, 15, [2]int{6,13}`) for every version (`internal/query/replication_slots.go:39-40`). The query layout is:

| Index | Current column | Treatment |
|---:|---|---|
| 0–5 | `slot_name`, `slot_type`, `active`, `wal_status`, `retained,KiB`, `safe,KiB` | absolute |
| 6–13 | spill/stream/total counters | per-interval diff |
| 14 | `stats_age` | absolute, nullable |

The retained-WAL expression uses `{{.WalFunction1}}({{.WalFunction2}}(), s.restart_lsn)`. `query.NewOptions` maps primary/standby to `pg_current_wal_lsn`/`pg_last_wal_receive_lsn` and `pg_wal_lsn_diff` on supported versions (`internal/query/query.go:41-87`). `Views.Configure` resolves the selector and then formats every query (`internal/view/view.go:392-470`).

**Minimal implementation seam:** retain the signature and introduce a `version >= query.PostgresV19` branch returning the new query/count/interval. The legacy branch must remain byte-compatible for PG14–18. Whether the new counters are diffed determines the safe replay options in §4.

### 1.2 Proposed new query entry points

These are **recommended new signatures**, not existing APIs:

```go
func SelectStatSubscriptionStatsQuery(version int) (string, int, [2]int)
func SelectStatRecoveryQuery(_ int) (string, int, [2]int)
```

Suggested files are `internal/query/subscription.go` and `internal/query/recovery.go`, matching the roadmap. Subscription needs PG15–PG17, PG18, and PG19 branches if all raw columns are included. Recovery has one PG19 layout and can use the registry version gate, like `SelectStatAutovacuumScoresQuery` (`internal/query/autovacuum_scores.go:23-27`).

For single-row recovery, follow `archiver`: prepend a literal identity such as `'Recovery' AS source`, use `DiffIntvl{0,0}`, and leave nullable fields uncoalesced (`internal/query/archiver.go:38-58`). The literal is safe only because no column is diffed; `calculateDelta` returns the current result directly for `{0,0}` (`internal/stat/postgres.go:581-600`). The resulting screen would have ten display columns: one synthetic identity plus nine catalog fields.

### 1.3 Registry and version gates

**File:** `internal/view/view.go`.

`View` carries `Name`, `MinRequiredVersion`, `QueryTmpl`, `DiffIntvl`, `Ncols`, sort/unique keys, non-nil width/filter maps, and `NotRecordable` (`internal/view/view.go:10-32`). Add two entries and two `Configure` cases:

- subscription: `MinRequiredVersion: query.PostgresV15`, `NotRecordable: true`, multi-row `UniqueKey: 0` on `subid`;
- recovery: `MinRequiredVersion: query.PostgresV19`, `NotRecordable: true`, no diff, stable literal identity;
- both: non-nil `ColsWidth` and `Filters`, as required by in-place writers in `top/config_view.go:94-126,146-167`.

`VersionOK` is only `version >= MinRequiredVersion` (`internal/view/view.go:473-475`). The collector checks it immediately before executing the selected query and otherwise emits the generic unsupported-statistics error on every refresh (`internal/stat/stat.go:316-324`). Therefore `o` and `O` should be version-aware rather than knowingly cycling into unsupported screens.

### 1.4 TUI dispatch, cycle, menu, and help

Actual current wiring:

- `o` is bound to `switchViewTo(app, "replslots")`; uppercase `O` is currently unbound (`top/keybindings.go:33-80`).
- `switchViewTo` has family dispatch cases for databases, statements, progress, stat_io, tables, and WAL; other names go directly to `viewSwitchHandler` (`top/config_view.go:231-269`).
- `viewSwitchHandler` saves per-view state, resets horizontal scroll, lifts pause, and sends on unbuffered `viewCh` (`top/config_view.go:384-403`).
- Menus are a `menuType` enum plus `selectMenuStyle`, `menuOpen`, and positional `menuSelect` branches (`top/menu.go:15-39,129-280`).
- Help is a hand-written format string, not generated from bindings (`top/help.go:10-52`).

**Closest implementation:** [018]'s `tablesNextView(current, version)`, `menuTables`, disabled-item suffix, and refusal without a view send (`top/config_view.go:253-254,317-334`; `top/menu.go:108-119,238-253`). [017]'s `walNextView`/`menuWAL` demonstrates the simpler two-screen cycle and exactly-one-caption split between hotkey and menu paths (`top/config_view.go:261-262,302-315`; `top/menu.go:99-107,228-237`).

A proposed helper is `replslotsNextView(current string, version int) string`, with default `replslots`, a two-member cycle on PG15–18, and a three-member cycle on PG19. The group name should remain `"replslots"`: it is also the `report -L` report type and tar prefix, exactly the existing `"wal"`/`"tables"` collision (`cmd/report/report.go:163-164`; `report/report.go:691`).

Menu construction reads `config.queryOptions.Version`; selection reads `app.postgresProps.VersionNum`. Both are populated during setup (`top/top.go:65-82`, `top/menu.go:130-132,244`). The specification should use one consistent source when adding the new group.

---

## 2. Data Layer

There is no pgcenter-owned database schema or migration for this feature. All new data comes from PostgreSQL system views and is scanned into `[]sql.NullString` by `stat.NewPGresultQuery` (`internal/stat/postgres.go:453-515`). “Nullable” below describes observed/source-defined result behavior, not a claim that a view enforces SQL `NOT NULL` constraints.

### 2.1 PG19 additions to `replslots`

Authoritative shapes:

| Source field | Type | Actual null/availability behavior | Consequence for pgcenter |
|---|---|---|---|
| `ss.mem_exceeded_count` | `bigint` | Zero-filled when a logical slot has no stats entry; NULL after the existing LEFT JOIN for physical slots | Cumulative counter; `coalesce(...,0)` is mandatory if placed in `DiffIntvl` |
| `ss.slotsync_skip_count` | `bigint` | Same counter/zero rules; slot synchronization is meaningful only on standbys | Same diff/coalesce rule |
| `ss.slotsync_last_skip` | `timestamptz` | NULL when the backend timestamp is zero; physical rows are NULL through the JOIN | Keep outside the numeric diff range |
| `s.slotsync_skip_reason` | `text` | NULL when there is no skip reason (`SS_SKIP_NONE`); documented as NULL after successful synchronization and primarily relevant to synced logical standby slots | Source alias must be `s`, not `ss`; keep outside diff |

Sources: [PG19 `pg_stat_replication_slots`](https://www.postgresql.org/docs/19/monitoring-stats.html#MONITOR-PG-STAT-REPLICATION-SLOTS-VIEW), [PG19 `pg_replication_slots`](https://www.postgresql.org/docs/19/view-pg-replication-slots.html), [`system_views.sql`](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/catalog/system_views.sql), and backend null/zero construction in [`pgstatfuncs.c`](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/utils/adt/pgstatfuncs.c) / [`slotfuncs.c`](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/replication/slotfuncs.c).

The existing diff engine has one contiguous inclusive interval. A matched row sends every cell in that interval to integer/float parsing; an empty string aborts the sample (`internal/stat/postgres.go:606-655,792-835`). Thus the new timestamp and reason cannot share a widened numeric interval, and physical-slot counters need the same zero-fill convention as the existing eight.

A fresh logical slot test that checks only zero values proves field presence and outer-join behavior, not a real memory-exceeded or slot-sync event. Nonzero event fixtures remain a separate coverage choice.

### 2.2 `pg_stat_subscription_stats`, PG15–PG19

The view is one row per subscription in every version. Common identity fields are `subid oid` and `subname name`; common counters are non-NULL `bigint` values, with zero-filled stats when no entry exists. `stats_reset timestamptz` is NULL until a reset timestamp exists. This behavior is explicit in the stable-branch `pg_stat_get_subscription_stats` implementations, not inferred from rendering ([PG15 source](https://github.com/postgres/postgres/blob/REL_15_STABLE/src/backend/utils/adt/pgstatfuncs.c), [PG17 source](https://github.com/postgres/postgres/blob/REL_17_STABLE/src/backend/utils/adt/pgstatfuncs.c), [PG18 source](https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/utils/adt/pgstatfuncs.c), [PG19 source](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/utils/adt/pgstatfuncs.c)).

| Versions | Raw columns in catalog order | Raw count |
|---|---|---:|
| PG15, PG16, PG17 | `subid`, `subname`, `apply_error_count`, `sync_error_count`, `stats_reset` | 5 |
| PG18 | PG15–PG17 fields with `confl_insert_exists`, `confl_update_origin_differs`, `confl_update_exists`, `confl_update_missing`, `confl_delete_origin_differs`, `confl_delete_missing`, `confl_multiple_unique_conflicts` inserted before `stats_reset` | 12 |
| PG19 | `subid`, `subname`, `apply_error_count`, **`sync_seq_error_count`**, **`sync_table_error_count`** (the renamed `sync_error_count`), the seven PG18 conflict counters **plus `confl_update_deleted`**, `stats_reset` | 14 |

The exact stable-branch view definitions are [PG15](https://github.com/postgres/postgres/blob/REL_15_STABLE/src/backend/catalog/system_views.sql), [PG16](https://github.com/postgres/postgres/blob/REL_16_STABLE/src/backend/catalog/system_views.sql), [PG17](https://github.com/postgres/postgres/blob/REL_17_STABLE/src/backend/catalog/system_views.sql), [PG18](https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/catalog/system_views.sql), and [PG19](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/catalog/system_views.sql).

If the screen exposes all fields and derives `stats_age`, natural diff intervals are `{2,3}` on PG15–PG17, `{2,10}` on PG18, and `{2,12}` on PG19; `stats_age` remains last and outside the interval. This is a **recommendation**, not a settled product decision: cumulative totals like `archiver` are also possible (`internal/query/archiver.go:50-58`). `subid` is the correct cross-sample identity even if a subscription is renamed; using `subname` as `UniqueKey` would lose row pairing on rename.

The view definition uses public-readable `pg_subscription` columns and a function with no special ACL or privilege check in these sources; no view `REVOKE` is present. A privilege test is still appropriate because [017] demonstrated why privilege assumptions should be measured rather than inferred (`docs/decisions-log.md:1120-1145`).

### 2.3 `pg_stat_recovery`, PG19

The raw view has nine columns, **at most one row**, and no cumulative counters or `stats_reset`:

| Field | Type | NULL behavior on a returned recovery row |
|---|---|---|
| `promote_triggered` | `boolean` | non-NULL |
| `last_replayed_read_lsn` | `pg_lsn` | NULL until valid |
| `last_replayed_end_lsn` | `pg_lsn` | NULL until valid |
| `last_replayed_tli` | `integer` | NULL until the corresponding end LSN is valid |
| `replay_end_lsn` | `pg_lsn` | NULL until valid; otherwise equals last replayed end when idle |
| `replay_end_tli` | `integer` | NULL until replay end LSN is valid |
| `recovery_last_xact_time` | `timestamptz` | NULL before a replayed commit/abort timestamp exists |
| `current_chunk_start_time` | `timestamptz` | explicitly nullable when no streaming chunk/time is available |
| `pause_state` | `text` | non-NULL: `not paused`, `pause requested`, or `paused` |

Sources: [official PG19 table and row/privilege semantics](https://www.postgresql.org/docs/19/monitoring-stats.html#MONITOR-PG-STAT-RECOVERY-VIEW), the view's `WHERE s.promote_triggered IS NOT NULL` in [`system_views.sql`](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/catalog/system_views.sql), and exact null assignments plus spinlock snapshot in [`xlogfuncs.c`](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/access/transam/xlogfuncs.c).

No column should be diffed. In particular, LSN and `pg_lsn` text is not a numeric counter for `diffPair`. On a primary or for an unprivileged user, the normal result is an empty table, not an SQL error. A static `Msg` should explain both conditions rather than allowing “empty means healthy recovery.”

---

## 3. Similar Features

### [005] Existing replication-slots implementation

`internal/query/replication_slots.go` is the direct base. Its archived decisions remain relevant: use the hybrid view to include physical slots and retained WAL, zero-fill outer-joined diffed counters, match by `slot_name`, and sort by retained WAL (`docs/decisions-log.md:269-329`; `docs/features/archive/005-feat-replication-slots/005-feat-replication-slots.md`). Its tests already cover PG14–19 field counts and physical/logical slot creation (`internal/query/replication_slots_test.go:10-208`).

The archived [005] statement that the view is TUI-only is historical. [008] removed `NotRecordable` and added report support (`docs/decisions-log.md:429-474`). Do not reuse [005]'s test-count instructions blindly.

### [017] WAL/archiver area

Reuse:

- single-row literal identity and no-diff/nullable-cell treatment (`internal/query/archiver.go`);
- cycle/menu split and one caption per entry path (`top/config_view.go`, `top/menu.go`);
- zero-value gocui menu tests and `keybindingsList` to assert which handler a key actually carries (`top/keybindings_test.go:14-43`, `top/menu_test.go:67-128`);
- live positive and negative privilege tests via `postgres.SetupTestRole` where writes are possible (`internal/postgres/testing.go:58-94`).

The [017] first-sample report behavior is relevant only if recording is retrofitted later: even a no-diff report drops its first sample (`docs/decisions-log.md:1180-1201`). That is not scope for [019]'s `NotRecordable` screens.

### [018] Version-aware navigation and deliberate live-only views

Reuse:

- version-aware cycle and visible disabled menu items (`top/config_view.go:317-334`, `top/menu.go:108-119,238-253`);
- named, sorted recording exclusion messages (`record/record.go:200-238`);
- registry invariants and per-version count updates (`.kimi-code/skills/project-knowledge/references/patterns.md:178-192`);
- recorded column-list boundaries and complete reset of alignment/header/sort state (`report/report.go:271-319`, `docs/decisions-log.md:1323-1352`).

`autovacuum_scores` confirms that a deliberately `NotRecordable` view needs no report flag, describe entry, or replay golden (`docs/features/archive/018-feat-tables-autovacuum-area/018-feat-tables-autovacuum-area-code-research.md:333-336`). Existing `replslots`, by contrast, does need all three kept compatible.

### [009]/[013]/[016] Shared behavior

- Horizontal scroll already makes wide layouts reachable with a frozen first column; no new renderer is needed (`top/config_view.go:394-403`, Project Knowledge `architecture.md:124-132`).
- Empty cells sort last in both directions, so nullable last-skip/recovery fields have defined ordering (`internal/stat/postgres.go:671-679`, `docs/decisions-log.md:898-926`).
- Real view switches lift pause through `viewSwitchHandler`; disabled menu refusal should not send a view or lift pause, matching [018]. No feature-specific pause code is otherwise needed.

---

## 4. Integration Points

### 4.1 Live collection and connection state

`top.app.setup` reads server properties, builds `query.Options`, configures all views, and stores both options and properties (`top/top.go:57-85`). `stat.Collector.Update` performs the version gate and runs `view.Query` each tick (`internal/stat/stat.go:316-324`). New pure-SQL views need no new collector branch, shared state, or external event.

`record.app.setup` follows the same property/options/configuration path after filtering (`record/record.go:65-148`). `tarRecorder.collect` aborts the entire recording on any retained view's query error (`record/recorder.go:115-152`), so filtering before collection is load-bearing.

### 4.2 `NotRecordable` semantics

`filterViews` removes `NotRecordable` views first, does not increment the unsupported-version/extension count, sorts their names, and prints:

```text
INFO: <name> is not recordable (live TUI only), skip recording it
```

(`record/record.go:200-238`). This is the accepted [018] production contract (`docs/decisions-log.md:1356-1383`). Subscription and recovery therefore need registry flags and tests, not changes to the recorder or report CLI.

Current count consequences of adding exactly those two views:

| Test | Required change |
|---|---|
| `internal/view/view_test.go:TestNew` | 29 → 31 |
| `TestView_VersionOK` | PG19 29 → 31; PG16 28 → 29; PG14 unchanged at 25. Add an explicit PG15 boundary case rather than relying only on PG16 |
| `record/record_test.go:Test_filterViews` | Existing `wantN` and `wantV` stay unchanged because both views are deliberately excluded before counting; add membership-by-name and named-output assertions |
| `Test_selectMenuStyle` | Add the new menu's three items |
| `Test_switchViewTo`, cycle tests, keybinding tests, help tests | Extend for all version branches and both entry paths |

Sources: `internal/view/view_test.go:10-13,393-418`, `record/record_test.go:132-223`, `top/config_view_test.go:589-739`, `top/menu_test.go:14-181`, `top/keybindings_test.go:14-240`, `top/help_test.go:11-184`.

The old [005]/early-[018] advice to increment `wantN` for every `NotRecordable` view is stale after the final [018] filtering change. The current test comment explicitly excludes deliberate live-only views from `wantN` (`record/record_test.go:140-151`).

### 4.3 Existing `replslots` record/report compatibility

Existing integration surface:

- `record` writes results under `replslots.<timestamp>.json` using the generic map loop (`record/recorder.go:134-142`).
- `report -L` maps to `replslots` (`cmd/report/report.go:163-164`).
- `describeReport` maps it to `pgStatReplicationSlotsDescription` (`report/report.go:665-695`); that text currently documents only the 15 baseline columns (`report/describe.go:499-520`).
- PG14 replay behavior, row pairing, zero-filled physical rows, sorting, and empty results are covered by synthetic-tar tests and goldens (`report/report_record_replslots_test.go`).

**Code-derived failure mode requiring an explicit decision:** on the first sample, `processData` calls `Configure` using only the recorded PostgreSQL version (`report/report.go:271-290`). It does not compare that sample's actual `Cols` with the selected layout. If every sample is an old PG19 15-column layout, no later `layoutChanged` boundary fires because consecutive recorded lists are equal. A new diff upper bound of 15 or greater then reaches `curr.Values[i][l]`/`prev.Values[j][l]` beyond those rows (`internal/stat/postgres.go:633-645`). This was not executed locally, but follows directly from the loops and is a valid-archive instance of the unsafe indexing recorded in debt [020] (`docs/tech-debt.md:292-316`).

[018]'s old→new/new→old mixed-archive support remains useful and must be retained, but it does not disprove the old-only case. Existing release notes already document a narrower old-PG19 WAL replay limitation (`doc/release-notes/v0.12.0.md:81-94`); silently adding a worse `replslots` failure would be a new compatibility regression.

### 4.4 Test environment and CI

Current test helper `NewTestConnectVersion(version)` maps PG14–19 to 21914–21919 and connects to database `pgcenter_fixtures` as `postgres` (`internal/postgres/testing.go:14-56`). All are primaries. The environment script sets `wal_level=logical` and trust rules for both ordinary and replication connections (`testing/prepare-test-environment.sh:5-70`). `fixtures.sql` creates the two fixture databases and PL/Perl/pg_stat_statements objects (`testing/fixtures.sql:1-194`).

CI runs `prepare-test-environment.sh`, then lint, vulnerability checks, race-enabled tests, build/install, and `testing/e2e.sh` in `lesovsky/pgcenter-testing:0.0.11` (`.github/workflows/default.yml:7-81`; release equivalents at `.github/workflows/release.yml:9-83`). The setup script is copied into the image (`testing/Dockerfile:45-49`), so editing it in a source checkout does not change CI until a new image is built, published, and referenced by tag in both workflows.

Current E2E records five ticks against each primary and replays a fixed report-flag list (`testing/e2e.sh:15-26`). That list does **not** include `-L`, `-B`, `-J`, or `-W`; it has no standby or interactive-TUI coverage. Do not describe E2E as covering the existing replslots report or this feature's navigation.

---

## 5. Existing Tests and Coverage Gaps

### 5.1 What already exists

- **Selector/live schema:** `Test_SelectStatReplicationSlotsQuery` and `Test_StatReplicationSlotsQueries` cover PG14–19 (`internal/query/replication_slots_test.go:10-62`).
- **Real slot rows:** physical and logical tests create/drop named slots and assert retained/non-diff behavior (`:64-208`). They always format with recovery `"f"`; there is no live standby execution.
- **Diff mechanics:** shared tests cover zero-filled cells and row pairing; the diff engine matches on one `UniqueKey` (`internal/stat/postgres.go:619-657`; resolved debt [007] at `docs/tech-debt.md:563-573`).
- **Replay:** synthetic PG14 replslots tar/goldens exercise deltas, pairing, sorting, and empty output (`report/report_record_replslots_test.go`).
- **TUI:** cycle dispatch, menus, keybindings, and help all have direct unit precedents from 017/018 (§3).
- **Recording:** `Test_app_record` computes recordable counts dynamically; `Test_tarRecorder` now filters views before collection (`record/record_test.go:55-129`, `record/recorder_test.go:30-59`).

### 5.2 Gaps this feature must close

1. PG19 exact ordered field names and types for all three views, not merely `Ncols`.
2. PG15–PG17 vs PG18 vs PG19 subscription branches; a single PG15↔PG19 test would miss the PG18 conflict-counter introduction.
3. Real subscription row behavior. A `CREATE SUBSCRIPTION ... WITH (connect=false)` test fixture is the minimal way to get a stable catalog row without running a publisher/worker; nonzero apply/conflict increments need a separate logical-replication scenario and should not be claimed from that row alone.
4. Recovery on primary, standby, `pg_monitor`, and a role without `pg_read_all_stats`. Empty-result and permission-hidden behavior must be distinguished.
5. Old-only pre-feature PG19 replslots replay, new-only PG19 replay, and mixed old↔new in both directions, including requested sort columns and no cross-layout delta.
6. Actual standby execution of replslots and both overview templates; substitution-only tests at `internal/query/overview_test.go:116-131` are not enough to close debt.
7. Version-aware `o`/`O` behavior and exactly one screen caption per successful hotkey/menu entry.
8. Required-fixture PASS versus SKIP. Existing tests often skip unavailable servers; CI must demonstrate that the PG19 standby tests actually ran, consistent with `.kimi-code/skills/project-knowledge/references/patterns.md:22-26`.

### 5.3 Standby fixture options

**Option A — recommended minimal shared fixture: one PG19 standby.**

- Keep primary ports 21914–21919 unchanged and add a separate helper such as `NewTestConnectStandby()` on a distinct fixed port (22919 is free in the current map). Do not put the standby into `NewTestConnectVersion`'s primary map; doing so would run the whole PG19 suite against a read-only cluster.
- After the PG19 primary and its fixture databases are ready, create a same-major base backup with `pg_basebackup -R` and streaming WAL. Official `-R` behavior creates `standby.signal` and writes connection settings to `postgresql.auto.conf` ([pg_basebackup documentation](https://www.postgresql.org/docs/19/app-pgbasebackup.html)).
- Preserve/provide a Debian-compatible configuration skeleton and override the copied primary's port, logging destination, and any shared paths. Starting an unchanged copy would collide with the primary on 21919 and could share its log file.
- Do not run `fixtures.sql` on the standby; the base backup already contains its databases and the standby is read-only.
- Fail fixture preparation unless a connection proves `pg_is_in_recovery()=true` and `pg_last_wal_receive_lsn()` is non-NULL. `pg_isready` alone does not prove standby identity.

Physical slots are designed to exist on standbys, and PG19's create-slot requirement check does not prohibit recovery (`src/backend/replication/slot.c` notes standby allocatability and `CheckSlotRequirements`; see [source](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/replication/slot.c)). The integration test should still prove create/reserve/query/drop live rather than treating that as sufficient evidence.

**Option B — six primary/standby pairs.** Broader PG14–19 recovery/template coverage but roughly doubles cluster setup, memory, ports, and failure modes. It is not necessary for `pg_stat_recovery`, which exists only on PG19. Choose only if the product explicitly requires the old standby paths tested per major.

**Option C — disposable targeted supervisor.** Reuse [018]'s isolated-container philosophy for pause/promotion/conflict tests without mutating shared fixtures (`.kimi-code/skills/project-knowledge/references/patterns.md:300-317`). This complements, rather than replaces, a regular standby fixture needed to retire the two debts.

**Privilege-test caveat:** `SetupTestRole` may need to create/grant roles and therefore cannot be assumed to work on a read-only standby (`internal/postgres/testing.go:68-93`). Create any required test roles on the primary before the base backup and use plain `SET ROLE`/`RESET ROLE` on the standby, or drive privilege checks through the isolated supervisor.

---

## 6. Shared Utilities

Actual reusable contracts:

| Utility | Contract relevant to 019 |
|---|---|
| `query.NewOptions(version, recovery, track, querylen, pgssSchema) Options` | Converts recovery `"t"` to `pg_last_wal_receive_lsn`; supplies WAL diff function (`internal/query/query.go:41-87`) |
| `query.Format(tmpl, opts) (string,error)` | Executes Go `text/template`; no SQL validation (`internal/query/query.go:90-104`) |
| `Views.Configure(opts) error` | Selects layout fields, then formats every view query (`internal/view/view.go:392-470`) |
| `View.VersionOK(version) bool` | Plain minimum-version comparison (`internal/view/view.go:473-475`) |
| `stat.Compare(curr,prev,itv,interval,skey,desc,ukey)` | Returns current on invalid previous, skips diff only for `{0,0}`, then sorts (`internal/stat/postgres.go:575-603`) |
| `stat.NewPGresultQuery(db,query)` | Scans every field as `sql.NullString`; a row scan error is skipped, not surfaced (`internal/stat/postgres.go:453-515`) |
| `postgres.NewTestConnectVersion(version)` | Fixed primary endpoint map; unavailable/unmapped versions return errors that callers commonly turn into skips (`internal/postgres/testing.go:24-56`) |
| `postgres.SetupTestRole(db,name,pgMonitor) error` | Idempotent role creation, optional `pg_monitor`, then `SET ROLE`; caller resets; not standby-safe by default (`:58-94`) |
| `viewSwitchHandler(config,name)` | Shared switch/save/reset/pause/channel behavior (`top/config_view.go:394-403`) |
| `keybindingsList(app) []key` | Test seam for the actual key→handler mapping (`top/keybindings.go:29-104`) |

No new shared formatter is needed for `stats_age`: the established SQL is `date_trunc('seconds', now() - stats_reset)::text`, left NULL when no reset exists. Raw timestamps versus derived ages for `slotsync_last_skip` and the two recovery timestamps remain a product display decision.

---

## 7. Potential Problems

### 7.1 Roadmap claims that are wrong or stale

| Roadmap/current-doc claim | Verified correction |
|---|---|
| PG19 adds a subscription column `update_deleted` (`docs/roadmap-0.12.0.md:384-387`) | The conflict type is `update_deleted`; the view column is **`confl_update_deleted`** ([PG19 docs](https://www.postgresql.org/docs/19/monitoring-stats.html#MONITORING-PG-STAT-SUBSCRIPTION-STATS), [conflict docs](https://www.postgresql.org/docs/19/logical-replication-conflicts.html)) |
| Only a PG19 branch is called out for subscription | Full coverage also needs a PG18 boundary for seven conflict counters; PG15–PG17 and PG18 definitions differ (§2.2) |
| Recovery row shape remains to be settled (`:388-389`) | It is **at most one row**, empty off recovery/without privilege (§2.3) |
| GA/RC verification remains future work (`:3-5,114-116,492`) | PG19 was released 2026-11-19; stable PG19 docs/source now exist |
| Building a standby retires [006]/[010] as a side effect (`:392-397`) | Only actual non-skipped tests of all three query paths retire them; fixture creation alone does not |
| Project Knowledge says replslots is version-independent on PG14–19 (`references/architecture.md:70`) | True at the researched HEAD, but must be updated when this feature lands; current 15-column/count text is not a post-feature contract |
| Numbering says last archived is 017 (`docs/roadmap-0.12.0.md:53-55`) | 018 is now archived; minor bookkeeping staleness |

### 7.2 Fragility and security

- **Valid old archives can reach unsafe diff indexing** if the PG19 replslots interval widens without legacy handling (§4.3). This is more than the malformed-archive scope of active debt [020].
- **A non-numeric nullable field inside `DiffIntvl` aborts an entire sample.** This applies to timestamps/reasons and to any zero-fill omission on physical slot counters (`internal/stat/postgres.go:633-645,792-835`).
- **Counter resets/new rows:** new rows with no previous key are copied raw, not zero-delta; resets can produce negative/raw-looking values. This is existing behavior, not something 019 should silently redefine (`internal/stat/postgres.go:615-657`).
- **Empty recovery has two documented visibility causes:** the server is not in recovery, or the user lacks `pg_read_all_stats`. UI text must not call it an error or proof of health.
- **Server-controlled strings are unsanitised on the terminal** under existing debt [029]. New `subname` and `slotsync_skip_reason` fields inherit that surface; a shared renderer fix is outside this feature (`docs/tech-debt.md:102-124`).
- **Width freezing:** late-arriving values may be truncated on an already-open screen under debt [035]; timestamp/reason columns inherit it (`docs/tech-debt.md:28-47`).
- **Version-blind sibling cycles remain:** debt [037] covers `x`/`p`; 019 should make its own cycle version-aware but need not fix those unrelated groups (`docs/tech-debt.md:49-63`).
- **Fixture green-skip risk:** debt [019]/[024] and the 017/018 lessons show why CI evidence must confirm execution, not just successful test exit (`docs/tech-debt.md:218-239,276-288`).
- **Standby test writes:** role creation, fixture SQL, and arbitrary DML cannot be assumed valid on recovery. Physical-slot creation is intentionally supported but must be cleaned up so it does not retain WAL.

### 7.3 Debt [006]/[010] closure criteria

Close both only when all are true:

1. a real standby is in recovery and has received WAL;
2. `replslots` is formatted with recovery `"t"`, a standby physical slot has non-NULL `restart_lsn`, and `retained,KiB` executes/scans successfully;
3. both `OverviewReplicationLag` and `OverviewReplicationSlots` execute against that standby with recovery `"t"` (their NULL aggregates are valid empty results);
4. the tests run in CI as PASS, not SKIP, and slots are cleaned up;
5. the debt entries are moved to Resolved with that evidence.

Anything narrower should leave the debts open with narrower wording. No production change to `overview.go` is required merely to close its coverage debt (`internal/query/overview.go:68-83`).

---

## 8. Constraints & Infrastructure

- Active support is PG14–19; older branches remain unless explicitly removed (`AGENTS.md:64-70`).
- Go is `1.26.0` with toolchain `go1.26.10`; pgx/v5 is v5.9.2 and gocui v0.5.0 (`go.mod:1-15`). No new Go dependency is warranted.
- Full verification is `make test` (race, `-p 1`, 300-second timeout), `make lint`, `make vuln`, build, and E2E (`Makefile:26-43`; `AGENTS.md:34-50`).
- Test image publication is a manual maintainer operation. A standby added to `prepare-test-environment.sh` needs a new image tag (currently 0.0.11), both workflow tags, and deployment documentation updated together (`.kimi-code/skills/project-knowledge/references/deployment.md:28-45`). Until publication, defensive local skips may keep old-image runs green but must not be presented as CI coverage.
- The new image rebuild is also the natural point to remove the PG19 beta apt source and install PG19 from stable, closing active debt [017]. If intentionally deferred, say so explicitly rather than rebuilding GA from the beta channel (`testing/Dockerfile:22-39`).
- Existing primary E2E loops should remain unchanged. Add focused Go integration coverage and black-box feature acceptance rather than pretending the current report-only E2E covers the TUI or standby (`testing/e2e.sh`).
- TUI acceptance should use a freshly built binary, deterministic tmux geometry, and a primary/standby stand as appropriate; plain `capture-pane -p` is enough for text/captions (`.kimi-code/skills/project-knowledge/references/patterns.md:242-298`).

---

## 9. External Libraries and Authoritative Sources

No new external library is required. PostgreSQL's built-in views/functions are the only new external interfaces; pgx simple-protocol behavior is unchanged (`go.mod:8`, Project Knowledge `architecture.md:227-233`).

Primary PostgreSQL references used:

- Versioned monitoring docs: [15](https://www.postgresql.org/docs/15/monitoring-stats.html), [16](https://www.postgresql.org/docs/16/monitoring-stats.html), [17](https://www.postgresql.org/docs/17/monitoring-stats.html), [18](https://www.postgresql.org/docs/18/monitoring-stats.html), [19](https://www.postgresql.org/docs/19/monitoring-stats.html).
- [PG19 replication-slot state, including `slotsync_skip_reason`](https://www.postgresql.org/docs/19/view-pg-replication-slots.html).
- Stable source definitions: [`system_views.sql` PG19](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/catalog/system_views.sql), [`pg_proc.dat` PG19](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/include/catalog/pg_proc.dat), [`pgstatfuncs.c` PG19](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/utils/adt/pgstatfuncs.c), and [`xlogfuncs.c` PG19](https://github.com/postgres/postgres/blob/REL_19_STABLE/src/backend/access/transam/xlogfuncs.c). Corresponding `REL_15_STABLE`–`REL_18_STABLE` files were compared for the subscription version matrix.
- [PG19 predefined roles](https://www.postgresql.org/docs/19/predefined-roles.html) for `pg_monitor` → `pg_read_all_stats` inheritance.
- [Standby operation](https://www.postgresql.org/docs/19/warm-standby.html) and [`pg_basebackup`](https://www.postgresql.org/docs/19/app-pgbasebackup.html) for fixture requirements.
- [PG19 release announcement, 2026-11-19](https://www.postgresql.org/about/news/postgresql-19-released-3449/).

---

## 10. Minimal-Change Options and Product Decisions

Facts above are separated from the following recommendations/open choices.

### 10.1 Replslots layout/replay choice — blocking decision

**Option R1: diff the two new counters and add explicit legacy-layout handling.**

- PG19 grows 15 → 19 columns; keep all new numeric counters in one contiguous diff interval and timestamps/reason/`stats_age` outside it.
- Add a report-side rule that recognizes the exact pre-feature 15-column `Cols` and applies legacy `Ncols`/`DiffIntvl`, plus old-only and mixed replay tests.
- Best consistency with the existing eight per-interval counters, but requires touching `report/` logic and careful non-generic version/layout handling.

**Option R2: keep `DiffIntvl{6,13}` and present the two new counters as absolute cumulative values.**

- Insert the four new fields after existing counters and before trailing `stats_age`, without widening the old diff interval.
- Existing old-only PG19 rows continue to diff columns 6–13 safely; mixed layouts still use [018]'s boundary.
- Smallest replay-safe change, but it changes the UI convention for these two counters and needs explicit “cumulative, not per-interval” naming/documentation. `archiver` proves absolute counters are an established product choice.

**Not acceptable silently:** widen the diff interval and assume [018] solves every old archive. It does not handle an old-only PG19 archive (§4.3).

### 10.2 Other decisions required from the user/spec owner

1. **Public view names:** roadmap uses `subscription`/`recovery` in most places and `subscription_stats` in the policy text. Choose registry/menu/report-facing names now; `replslots` itself cannot change.
2. **Counter semantics on the new subscription screen:** per-interval deltas (consistent with replslots) or cumulative totals (consistent with archiver). Include the exact per-version `DiffIntvl` in the spec if diffing.
3. **Default sorts:** subscription by `subname`, apply errors, or another incident signal; recovery's literal `source` can use the archiver default. Do not accidentally sort by opaque `subid` merely because it is column 0.
4. **Column completeness:** exposing all documented subscription counters requires the three layouts above. A reduced subset is cheaper but must be an explicit product trade-off, not a mistaken claim that conflict counters are PG19-only.
5. **Timestamp presentation:** raw `slotsync_last_skip`, `recovery_last_xact_time`, and `current_chunk_start_time` versus human ages. Keep raw values and all text/LSN fields outside diffing either way.
6. **Primary/unprivileged recovery UX:** allow an empty PG19 recovery screen with a clear static hint, or mark it disabled based on recovery/role. The roadmap mandates only the version gate; additional role/recovery gating would need new capability plumbing and is not necessary for correctness.
7. **Navigation matrix:** recommended `o` = replslots only below 15, replslots↔subscription on 15–18, and replslots→subscription→recovery→replslots on 19; unrelated screens enter replslots. `O` keeps unavailable items visible with reasons and refuses without a view send. Confirm this rather than inheriting debt [037]'s behavior.
8. **Fixture scope:** one PG19 standby versus all six majors, and whether pause/promotion/nonzero conflict/slotsync events are isolated acceptance tests or deferred.
9. **Image GA cleanup:** combine the mandatory test-image rebuild with debt [017]'s stable-channel migration, or explicitly defer that debt.

### 10.3 Minimal production change set after decisions

- `internal/query/replication_slots.go` and its tests; new subscription/recovery query files and tests.
- `internal/view/view.go` and registry/configure/version tests.
- `top/config_view.go`, `menu.go`, `keybindings.go`, `help.go` and their tests.
- `record/record_test.go` only for exclusion/count membership; no recorder change.
- Existing replslots `report/describe.go`, replay tests/goldens, and `report/report.go` only if R1 requires legacy handling. New live-only screens get no CLI/report additions.
- `internal/postgres/testing.go`, `testing/prepare-test-environment.sh`, `testing/Dockerfile`, both workflows, and deployment docs for the published fixture. `fixtures.sql` need not run on the standby; subscription rows can be created by targeted tests with `connect=false`.

---

## 11. Black-Box Acceptance Scenarios

These scenarios are proposed for the user spec/freeze harness, not results already obtained.

| ID | Given / action | Required observable result |
|---|---|---|
| SC-1 Catalog matrix | Execute every selector on real PG14–19 with exact ordered `FieldDescriptions`; create physical/logical slots | replslots legacy layouts are unchanged through 18; PG19 exposes the chosen 19-column layout; physical rows cannot abort diff; zero/NULL behavior matches §2 |
| SC-2 Subscription versions | On PG15, 16, 17, 18, 19, create a `connect=false` subscription and query two samples | One row per subscription keyed by `subid`; exact 5/12/14 raw catalog layouts and chosen display layout; counters are numeric, `stats_age` nullable, rename does not break row identity |
| SC-3 Recovery visibility | On PG19 primary, superuser/pg_monitor standby, and no-`pg_read_all_stats` standby role | Primary and unprivileged sessions return zero rows without an SQL error; privileged standby returns exactly one row with nine raw fields; nullable fields stay blank |
| SC-4 Navigation | Drive fresh pgcenter binaries in tmux on PG14, 15/18, and 19 using both `o` and `O` | Version-specific cycles match the approved matrix; unavailable items have explicit reasons and do not switch; successful entry prints its caption exactly once; help matches actual keys |
| SC-5 Standby/debt proof | Prepare one PG19 primary/standby pair, create/reserve a standby physical slot, execute replslots and both verbose templates with recovery `"t"` | Standby identity/received LSN are asserted; all three queries execute and scan; slot cleanup succeeds; named tests show PASS in CI, enabling [006]/[010] closure |
| SC-6 Recording exclusions | Run `pgcenter record` against PG19 and inspect stdout/tar entries | Sorted named INFO lines identify `autovacuum_scores`, `recovery`, and `subscription` as live-only; none is misreported as version-unsupported; no such tar entries exist; existing replslots remains recorded |
| SC-7 Replay compatibility | Use synthetic archives: old PG14, old-only pre-feature PG19, new PG19, and same-version old↔new in both directions | No panic, wrong delta, stale header/width, or stale sort; first sample at a layout boundary seeds a new baseline; `report -L` and describe output match the selected layout |
| SC-8 Full regression/operations | Run race-enabled PG14–19 tests, lint, vuln, build, existing E2E, and targeted standby tests in the newly published GA-based image | Existing primary ports/E2E remain green; all required fixture subtests are observed running rather than skipped; quality gates pass |
| SC-9 Optional live-event depth | In an isolated topology, induce subscription conflict/error, recovery pause, memory pressure, or slot-sync skip as separately approved | Relevant counters/timestamps/reasons change from zero/NULL to real values; recovery is resumed and disposable infrastructure is destroyed. Do not claim this depth from zero-valued fixtures |

## Bottom line

The implementation can stay within established query/view/navigation patterns, but two issues must be settled before coding: the exact per-version subscription layouts and the old-PG19 replslots replay strategy. `pg_stat_recovery` is a privileged-visibility, at-most-one-row snapshot with intentionally empty results in normal non-recovery/unprivileged cases. A single carefully validated PG19 standby is sufficient for this feature and for both existing standby-test debts, provided the tests execute all required paths and are proven non-skipped in CI.
