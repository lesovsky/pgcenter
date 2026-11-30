---
created: 2026-11-28
status: approved
branch: develop
size: L
---

# Tech Spec: Replication and recovery area — one pass

## Solution

Deliver the replication/recovery area through the existing `query → stat → view → gocui` path, without a new collector, storage engine, CLI flag, Go dependency, or persistent empty-state renderer:

1. Extend `replslots` only on PostgreSQL 19 with two per-interval counters and two slot-sync snapshot fields, preserving the exact pre-feature query and layout on PG 14–18.
2. Add live-only `subscription` (PG 15+) and `recovery` (PG 19) views with exact version-specific layouts. `subscription` diffs counters by stable `subid`; `recovery` is an at-most-one-row snapshot.
3. Make the existing `o` key a version-aware cycle and add the three-item `O` menu. Disabled choices remain visible and refuse without a view switch or pause change.
4. Preserve `report -L` compatibility by selecting the PG 19 replay diff contract from the exact recorded column list, not from recorded version alone. Existing same-version layout boundaries reset baseline, rendering, and requested sort state.
5. Add one real PG 19 standby to the test image, migrate PG 19 packages to the stable PGDG channel, publish `lesovsky/pgcenter-testing:0.0.12` only after maintainer confirmation, and require named non-skipped standby evidence in CI.

**Contract correction approved during planning.** The original user spec and code research placed the seven subscription conflict counters at PG 17. PostgreSQL's `REL_17_STABLE` view has only five columns; `REL_18_STABLE` introduces the seven counters. With the contract owner's approval, the corrected matrix is **PG 15–17 = 5 columns, PG 18 = 12, PG 19 = 14**. No other requirement changed.

## Architecture

### What changes

- **`internal/query/replication_slots.go`** — retain the current constant and PG 14–18 selector result byte-for-byte; add a PG 19 query constant and selector branch returning 19 columns and `DiffIntvl{6,15}`.
- **`internal/query/subscription.go`** (new) — three display layouts selected at PG 19, PG 18, and the PG 15–17 base. Return query, `Ncols`, and `DiffIntvl` through `SelectStatSubscriptionStatsQuery(version int) (string, int, [2]int)`.
- **`internal/query/recovery.go`** (new) — one PG 19 snapshot query and `SelectStatRecoveryQuery(_ int) (string, int, [2]int)` returning ten display columns and `DiffIntvl{0,0}`; the registry owns the version gate.
- **`internal/view/view.go`** — register `subscription` and `recovery`, configure all three affected selectors, and preserve `replslots` seed sort `OrderKey=4`, DESC. Add an opt-in secondary-sort contract, disabled by default for every existing view; only `subscription` enables `subname` ASC. The two new views have non-nil `ColsWidth`/`Filters`, `NotRecordable: true`, and explicit captions. Registry totals become 31; availability is +1 on PG 15–18 and +2 on PG 19.
- **`internal/stat/postgres.go`** — apply the opt-in secondary key only when primary sort keys compare equal, for raw and delta results alike. Existing single-key comparators, empty-cell rules, and stable final fallback remain unchanged for all other views.
- **`top/config_view.go`, `top/menu.go`, `top/keybindings.go`, `top/help.go`** — add `replslotsNextView(current, version)`, dispatch group name `"replslots"`, add `menuReplication`, bind `O`, and document `o,O`. Keep `replslots` as the group/report/tar name.
- **`report/report.go`, `report/describe.go`** — validate the narrow supported `replslots` dimensions before baseline/diff/alignment and apply the exact legacy PG 19 replay contract whenever a first or changed sample is configured; document the four new fields and their delta/snapshot semantics. No describe entries for live-only views.
- **`record/`** — no production recorder change. `NotRecordable` filtering already removes deliberate live-only views before version/extension filtering and emits sorted named INFO lines. Extend membership, output, query-attempt, and tar-entry tests.
- **`internal/postgres/testing.go`, `testing/prepare-test-environment.sh`, `testing/Dockerfile`** — add a separate PG 19 standby helper/endpoint, provision its roles before base backup, prove standby readiness, and install PG 19 from stable packages.
- **`.github/workflows/default.yml`, `.github/workflows/release.yml`** — after maintainer publication, pin both test containers to `lesovsky/pgcenter-testing:0.0.12@sha256:<maintainer-approved-digest>` and add the exact verbose targeted standby step. Add a host-capable Docker build/smoke job in the same run; the release job must depend on both test and Docker smoke. Preserve the existing primary test/E2E sequence.
- **Documentation/register** — finalization updates built-in help, `docs/features-catalog.md`, `doc/release-notes/v0.12.0.md`, roadmap 019, Project Knowledge architecture/project/patterns/deployment, `doc/development.md`, decisions log, and debts [006], [010], [017], [029], [035] only when their evidence gates are satisfied.

### How it works

Live collection remains synchronous and version-gated. `Views.Configure` chooses SQL/layout values before the collector scans all cells into `sql.NullString`. A non-zero `DiffIntvl` is one inclusive contiguous numeric range; cells outside it pass through. SQL NULL inside a matched row's diff range aborts the sample, so all ten PG 19 `replslots` counters are zero-filled, while timestamps, reasons, LSN/TI values, and ages stay outside diffing.

For `subscription`, SQL emits `subname` first for usability but `subid` second for identity. Each refresh pairs rows by `subid`, computes counter deltas, and sorts by `apply_errors` DESC. SQL orders raw `apply_error_count DESC, subname ASC` for the initial/no-previous frame. The opt-in secondary comparator then applies `subname` ASC whenever primary raw counts or deltas compare equal; SQL order alone cannot provide this invariant when equal deltas have different cumulative bases. There is no row filter for zero activity.

For `recovery`, `{0,0}` bypasses diffing entirely. The literal `Recovery` supplies a stable display identity. Primary and unprivileged sessions return zero rows through PostgreSQL's normal visibility rules; they are not capability probes or SQL errors. The existing two-second `View.Msg` path explains both visibility conditions on every successful entry.

Recording filters `subscription` and `recovery` before query configuration and collection, retains `replslots`, and creates no new tar entry type or report flag. Replay uses recorded version and `Cols` as the compatibility contract. Before accepting any `replslots` sample, require `d.res.Ncols == len(d.res.Cols)` and an exact supported ordered list: 15 names/`Ncols=15` for legacy or 19 names/`Ncols=19` for new. The 19-name layout additionally requires `d.meta.version >= 190000`; PG 14–18 metadata with that layout is rejected rather than silently diffed as legacy. Reject dimension/version/list mismatches with a controlled error before baseline, diff, or alignment; do not normalize archive-declared dimensions. This narrow guard does not validate other screens or claim to close [020].

- the first sample and every exact column-list/version boundary establish a fresh baseline and print no cross-layout delta;
- recorded version 190000 plus the exact pre-feature 15-name list forces `Ncols=15`, `DiffIntvl{6,13}`;
- the exact new 19-name list on recorded PG 19+ uses `Ncols=19`, `DiffIntvl{6,15}`; the same list on PG 14–18 is invalid;
- old PG 14–18 samples keep the legacy selector result;
- each boundary clears alignment/header state, restores seed `retained,KiB` DESC, and re-resolves requested `-o` by name on the next sample, including unchanged names whose index moved.

The legacy override is deliberately narrow. It is not a general malformed-archive validator and does not close debt [020].

## Decisions

### Decision 1: PG 19 `replslots` extends the numeric diff block, older branches stay unchanged

**Decision:** PG 14–18 return the existing 15 columns and `{6,13}`. PG 19 returns 19 columns and `{6,15}`. `mem_exceeded` and `slotsync_skips` occupy indices 14/15; `skip_age`, `skip_reason`, and `stats_age` occupy 16/17/18.

**Rationale:** Current activity is the diagnostic signal. Keeping the two new counters adjacent to the existing eight gives one numeric interval and avoids a second diff engine. `coalesce(...,0)` is mandatory for physical slots absent from `pg_stat_replication_slots`.

**Alternatives considered:** cumulative-only new counters — rejected because they hide ongoing memory/sync failures and violate the approved counter semantics; a shared nullable diff engine — rejected as unrelated shared behavior.

**Assumptions:** none; field names and `slotsync_skip_reason` source were checked against PG 19 documentation.

### Decision 2: subscription has three layouts with the conflict boundary at PG 18

**Decision:** select PG 15–17 = 5/`{2,3}`, PG 18 = 12/`{2,10}`, PG 19 = 14/`{2,12}`. All apply/sync/conflict counters are delta-only; identity and trailing `stats_age` are snapshots.

**Rationale:** The layouts match authoritative stable-branch view definitions. The PG 18 boundary is required for real query execution; querying `confl_*` on PG 17 would fail.

**Alternatives considered:** one NULL-padded layout — rejected because it displays nonexistent metrics and still needs version-specific sources; the original PG 17 conflict boundary — rejected after source verification and corrected with owner approval.

**Assumptions:** ordinary-role readability is supported by the public view definition but must be proven live on every supported version, not inferred solely from source.

### Decision 3: `subid` owns identity; an opt-in secondary key owns deterministic ties

**Decision:** set `UniqueKey=1`, `OrderKey=2`, `OrderDesc=true`. Emit `subname` at index 0 and `subid` at index 1, and use SQL `ORDER BY apply_error_count DESC, subname ASC`. Extend the internal view/sort contract with an opt-in secondary key, disabled by default; only `subscription` enables `subname` ASC at index 0. Apply it when primary values compare equal, with stable input order as the final fallback. Existing views keep their current single-key behavior.

**Rationale:** Renaming a subscription preserves its OID. SQL order alone is insufficient: `zeta 90→100` and `alpha 45→55` both have delta 10 but SQL emits zeta first, and a stable primary-only delta sort preserves that wrong tie order. Ordering SQL by subname alone is also insufficient because the initial/no-previous frame returns raw cumulative values before the normal sort. An explicit secondary key satisfies raw and delta frames without a view-name special case in the collector.

**Alternatives considered:** keying by `subname` — rejected because rename breaks row history; sorting by OID — rejected as opaque; SQL-only primary order or subname-only SQL — rejected by the counterexamples above; changing every view to secondary sorting — rejected because nil/disabled behavior must leave existing order untouched.

**Assumptions:** no new-row/reset correction is added; existing raw-looking first/reset values remain accepted behavior. Subscription names are unique within a database and non-empty, so the secondary key is deterministic.

### Decision 4: recovery is a no-diff, version-gated, privilege-filtered snapshot

**Decision:** expose ten columns, no diff, no capability probe, no promotion, and no persistent empty-state. Use the exact caption `Show recovery statistics (visible in recovery with pg_read_all_stats)`.

**Rationale:** PostgreSQL returns at most one row and already hides it on primary/without `pg_read_all_stats`. `pg_monitor` inherits the necessary role. Empty output therefore needs explanation, not a second state machine.

**Alternatives considered:** disable recovery on primary — rejected because recovery state is not known by the version gate and primary must remain an allowed empty screen; coalesce nullable LSN/TI/age values — rejected because fake zero values misrepresent absent evidence.

**Assumptions:** deterministic fixtures must cover NULL and boolean rendering because a live standby may populate several fields too quickly to observe their empty states.

### Decision 5: version-aware navigation uses the established cycle/menu split

**Decision:** `o` defaults to `replslots` from unrelated screens; cycles `replslots` only on PG 14, `replslots ↔ subscription` on PG 15–18, and `replslots → subscription → recovery → replslots` on PG 19. `O` always lists three items with explicit version suffixes when unavailable.

**Rationale:** This mirrors the accepted [017]/[018] patterns and avoids repeated generic unsupported-statistics errors. A successful path calls the shared switch handler once and writes the selected view's caption once. A disabled path writes only its NOTICE, sends nothing on `viewCh`, and leaves display pause untouched.

**Alternatives considered:** hiding unavailable items — rejected by the user spec; relying on collector `VersionOK` — rejected because it produces a repeating error table.

**Assumptions:** `app.postgresProps.VersionNum` is the navigation source; menu construction may continue using the already synchronized `config.queryOptions.Version`.

### Decision 6: replay recognizes the exact legacy PG 19 column list after normal configuration

**Decision:** validate every incoming `replslots` sample before any consumer: declared `Ncols` must equal `len(Cols)`, and the exact ordered legacy/new list must have width 15/19 respectively. The new 19-name layout is valid only with recorded PG 19+ metadata; PG 14–18/new-19 is a controlled error, while exact legacy 15 remains valid for older supported versions and pre-feature PG 19+. In the replay configuration branch, after `Views.Configure`, apply a `replslots`-specific layout override when recorded version is PG 19+ and `d.res.Cols` exactly equals the pre-feature 15-name ordered list. Run this on the first sample and every layout/version boundary.

**Rationale:** [018]'s boundary handles transitions but cannot fix an old-only PG 19 archive, because consecutive legacy lists never trigger a transition. Exact names prevent an arbitrary 15-column input from being blessed as the valid legacy layout. The dimension check is also required because `diff` iterates archive-controlled `Ncols`, not `view.Ncols`; exact names alone would not stop inflated/understated dimensions from reaching unsafe indexing. The version/layout matrix prevents a crafted PG 14–18/new-19 archive from silently passing the two new counters through as cumulative values under the legacy diff interval.

**Alternatives considered:** version-only selection — rejected because it indexes beyond valid old rows; length-only detection — rejected because it weakens the compatibility contract; accepting exact names without checking declared dimensions or version/layout compatibility — rejected as unsafe and forensically misleading; cumulative counters — rejected in Decision 1; global dimension validation — belongs to debt [020], not this feature.

**Assumptions:** only the exact valid pre-feature layout is guaranteed. Mixed replay requires at least two samples per layout so baseline consumption and subsequent sorting/deltas are observable.

### Decision 7: subscription and recovery deliberately remain live-only

**Decision:** set `NotRecordable: true` on both and make no recorder/report CLI changes.

**Rationale:** Their recorded format is intentionally deferred to 0.13.0. Existing filtering already provides truthful sorted `INFO: <name> is not recordable (live TUI only), skip recording it` messages before version filtering and before any query attempt.

**Alternatives considered:** record immediately — rejected as a premature compatibility surface; silently skip or count as unsupported — rejected as misleading.

**Assumptions:** none.

### Decision 8: one shared PG 19 standby with fail-closed readiness and explicit cleanup

**Decision:** keep primary endpoints 21914–21919 unchanged and add PG 19 standby `127.0.0.1:22919`, database `pgcenter_fixtures`, via a dedicated helper rather than adding it to the primary version map. Build it from the PG 19 primary after fixtures and NOLOGIN test roles exist.

**Rationale:** One standby covers `pg_stat_recovery`, retained WAL, and both verbose overview debt paths without doubling the cluster matrix.

**Fixture contract:** use a Debian-compatible standby cluster/config skeleton and same-major `pg_basebackup -R` with streamed WAL from explicit `127.0.0.1:21919`; override port and log filename; do not run `fixtures.sql` on the read-only copy. Force standby `listen_addresses='127.0.0.1'` and loopback-only host HBA entries, smoke-check effective listener/HBA scope, and never publish 22919 in development examples. Bounded preparation succeeds only after `pg_is_in_recovery()=true` and `pg_last_wal_receive_lsn()` is non-NULL, otherwise it fails. `pg_isready` alone is insufficient.

**Alternatives considered:** six primary/standby pairs — unnecessary scope; substitution-only SQL tests — insufficient to close [006]/[010]; disposable-only standby — does not provide the regular CI fixture required here.

**Assumptions:** local defensive SKIP is allowed only for old-image development. The required CI run must show four named PASS results. All mutating standby tests are serialized with a feature-scoped advisory lock and never use `t.Parallel`. Recovery first requires `pause_state='not paused'`; if that precondition fails it neither pauses nor resumes. Only after the precondition does the test arm its pause-ownership flag and invoke pause; failure-safe cleanup resumes only when that attempt was armed, after `RESET ROLE`, and verifies `not paused`. Slots use a safe per-run feature-prefixed identifier, fail if creation collides, and are dropped only when this test created them; there is no pre-drop of unowned state. Pause and slot cleanup are independent. Promotion is never performed.

### Decision 9: the mandatory image rebuild also closes the PG 19 beta-channel debt

**Decision:** remove `pgdg-testing` from `testing/Dockerfile`, install PG 19 with the other stable PGDG packages, and bump image metadata to `0.0.12`. After maintainer publication, pin both workflow test containers to the tag plus approved digest, `lesovsky/pgcenter-testing:0.0.12@sha256:<maintainer-approved-digest>`; tag-only acceptance is forbidden. Add a same-run host Docker job that executes `docker build --tag pgcenter:ci-smoke .` and `docker run --rm pgcenter:ci-smoke pgcenter --version`, and make the release job depend on it as well as the test job.

**Rationale:** PG 19 is GA; rebuilding a new standby image while retaining the beta source would leave [017] actionable and make GA claims false.

**Alternatives considered:** defer stable migration — rejected by the approved scope; tag-only workflow references — rejected because a mutable tag does not bind CI to the approved artifact; publish automatically from an agent — rejected. The maintainer must explicitly confirm publication and provide the registry tag/digest.

**Assumptions:** publication and digest are not verified at planning time. A local build or workflow edit alone cannot satisfy SC-8 or close [017].

### Decision 10: shared renderer and malformed-archive debts remain out of scope

**Decision:** extend [029] to `subname`/`skip_reason` and other new server-controlled strings, and [035] to late-arriving timestamp/reason values. Do not change common sanitization, alignment, diff dimension validation, or version-blind sibling cycles.

**Rationale:** These are shared behaviors with separate debt entries. The feature must document rather than hide their enlarged surface.

**Alternatives considered:** fixing them incidentally — rejected as contract-expanding shared changes.

## Data Models and Dependencies

### Registry contracts

| View | Minimum | Ncols / DiffIntvl | Identity and seed order | Recordable | Caption |
|---|---|---|---|---|---|
| `replslots` | PG 14 | PG 14–18: 15/`{6,13}`; PG 19: 19/`{6,15}` | `UniqueKey=0` (`slot_name`); `OrderKey=4`, DESC | yes | existing `Show replication slots statistics` |
| `subscription` | PG 15 | PG 15–17: 5/`{2,3}`; PG 18: 12/`{2,10}`; PG 19: 14/`{2,12}` | `UniqueKey=1` (`subid`); `OrderKey=2`, DESC; opt-in secondary `subname` ASC at 0 | no | `Show subscription statistics` |
| `recovery` | PG 19 | 10/`{0,0}` | single literal `Recovery`; seed key 0 | no | exact visibility caption from Decision 4 |

All new registry entries use `Name` equal to their map key and non-nil mutable maps. Static `replslots` values remain the legacy seed; `Configure` applies the PG 19 branch. The secondary-sort fields are internal only, not user configuration: zero/disabled values preserve the existing single-key path for every other view, while subscription explicitly selects column 0 ascending after primary equality.

### `replslots` PG 19 display layout

| Index | Display name | SQL source / treatment |
|---:|---|---|
| 0–5 | `slot_name`, `slot_type`, `active`, `wal_status`, `retained,KiB`, `safe,KiB` | unchanged snapshot fields and recovery-aware retained WAL |
| 6–13 | `spill_txns`, `spill_count`, `spill,KiB`, `stream_txns`, `stream_count`, `stream,KiB`, `total_txns`, `total,KiB` | unchanged zero-filled delta fields |
| 14 | `mem_exceeded` | `coalesce(ss.mem_exceeded_count,0)`, delta |
| 15 | `slotsync_skips` | `coalesce(ss.slotsync_skip_count,0)`, delta |
| 16 | `skip_age` | `date_trunc('seconds', now() - ss.slotsync_last_skip)::text`, snapshot |
| 17 | `skip_reason` | `s.slotsync_skip_reason`, snapshot; source is `pg_replication_slots`, not `ss` |
| 18 | `stats_age` | existing `ss.stats_reset` age expression, snapshot |

`active` remains boolean cast to text. Retained WAL keeps `{{.WalFunction1}}({{.WalFunction2}}(), s.restart_lsn)` and default SQL/client ordering `retained,KiB DESC NULLS LAST`/DESC.

### `subscription` display layouts

| Version | Ordered display columns |
|---|---|
| PG 15–17 | `subname`, `subid`, `apply_errors`, `sync_table_errors`, `stats_age` |
| PG 18 | `subname`, `subid`, `apply_errors`, `sync_table_errors`, `insert_exists`, `update_origin_differs`, `update_exists`, `update_missing`, `delete_origin_differs`, `delete_missing`, `multiple_unique_conflicts`, `stats_age` |
| PG 19 | `subname`, `subid`, `apply_errors`, `sync_table_errors`, `sync_seq_errors`, `insert_exists`, `update_origin_differs`, `update_exists`, `update_missing`, `delete_origin_differs`, `delete_missing`, `multiple_unique_conflicts`, `update_deleted`, `stats_age` |

Source mapping is exact:

- `apply_errors` ← `apply_error_count` on all versions;
- `sync_table_errors` ← `sync_error_count` on PG 15–18 and `sync_table_error_count` on PG 19;
- `sync_seq_errors` ← `sync_seq_error_count` on PG 19;
- each conflict removes only the `confl_` prefix; PG 19 `update_deleted` ← `confl_update_deleted`;
- `stats_age` ← `date_trunc('seconds', now() - stats_reset)::text`, NULL preserved.

The underlying counters are non-NULL bigint/zero-filled by PostgreSQL. No cumulative duplicates or row suppression are added.

### `recovery` display layout

| Index | Display name | Source / treatment |
|---:|---|---|
| 0 | `source` | literal `Recovery` |
| 1 | `pause_state` | raw `pause_state`: `not paused`, `pause requested`, or `paused` |
| 2 | `promote_triggered` | boolean `::text`, yielding `true`/`false` |
| 3 | `replayed_read` | `last_replayed_read_lsn`, nullable |
| 4 | `replayed_end` | `last_replayed_end_lsn`, nullable |
| 5 | `replayed_tli` | `last_replayed_tli`, nullable |
| 6 | `replay_end` | `replay_end_lsn`, nullable |
| 7 | `replay_end_tli` | `replay_end_tli`, nullable |
| 8 | `last_xact_age` | second-truncated `now() - recovery_last_xact_time`, nullable |
| 9 | `chunk_age` | second-truncated `now() - current_chunk_start_time`, nullable |

No field is coalesced or diffed. Empty source rows remain a valid empty `PGresult`.

### External interfaces and dependencies

No new Go/package dependency is required. The new external interfaces are built-in PostgreSQL views/functions. Their PG 15, PG 17, PG 18, and PG 19 shapes were checked against versioned official documentation and stable-branch `system_views.sql`; PG 19 recovery visibility and replication-slot fields were checked against official PG 19 documentation:

- https://www.postgresql.org/docs/19/monitoring-stats.html
- https://www.postgresql.org/docs/19/view-pg-replication-slots.html
- https://github.com/postgres/postgres/blob/REL_17_STABLE/src/backend/catalog/system_views.sql
- https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/catalog/system_views.sql

No provider DTO, public resource UUID, external API host/method, or asynchronous provider operation exists. Live ordinary-role subscription access, real standby behavior, stable package installation, and the `0.0.12` registry digest remain execution-time confirmation gates.

## Test Data and Identifier Map

| Concern | Contract / Evidence |
|---------|---------------------|
| Internal IDs versus public identifiers | There are no pgcenter-owned DB IDs or public UUIDs. `subid` is a PostgreSQL OID and is both displayed at column 1 and used as `UniqueKey`; capture it before rename as DB evidence. `slot_name` is the slot identity. `Recovery` is a synthetic display literal, not a DB ID. |
| DTO safe fields versus DB-only evidence | Public observation is `PGresult{Cols,Ncols,Nrows,Values}` and CLI/TUI output, not a provider DTO. Archived JSON uses the same `PGresult`. Assertions may use only documented display columns; direct catalog checks are limited to fixture readiness, `subid` stability, `restart_lsn`, roles, pause state, and cleanup. |
| Replication-slot fixtures | Primary tests use feature-owned `pgcenter_019_physical` and `pgcenter_019_logical` with guarded cleanup. Standby uses `pgcenter_019_standby_physical_<safe-per-run-suffix>`, fails on collision, and drops only after successful current-test creation; no unowned pre-drop. Creation uses immediate reservation so `restart_lsn` is non-NULL. Zero counters/NULL reasons are expected; no real memory-exceeded or slot-sync event is claimed. |
| Subscription fixtures | On each PG 15–19 primary create `pgcenter_019_sub_a` and `pgcenter_019_sub_b` with `WITH (connect=false, slot_name=NONE)`, a no-secret syntactically valid loopback conninfo, and a feature-named publication identifier. `slot_name=NONE` is required so cleanup never depends on a publisher connection or remote slot. No publisher connection/worker behavior is asserted. Rename A to `pgcenter_019_sub_a_renamed`, retain its OID, and drop both subscriptions in cleanup. Different names provide the zero-apply-error live fixture; synthetic unequal cumulative bases provide the discriminating equal-delta tie fixture. |
| Role fixtures | `pgcenter_019_monitor` (NOLOGIN, granted `pg_monitor`) and `pgcenter_019_plain` (NOLOGIN, no such grant) are created on the PG 19 primary before base backup. Standby tests connect as `postgres`, assert restricted identity/membership, use `SET ROLE`/`RESET ROLE`, and never create/grant roles on standby. Primary subscription tests may use `SetupTestRole` with a separate literal feature role and must prove the restricted session. |
| Required recovery fields | Deterministic rows include every nullable LSN/TI/age as SQL NULL in turn and all NULL together, `promote_triggered` both true and false, and all three pause strings where useful. A live privileged standby proves one row; primary and plain-role standby prove zero rows without SQL error. |
| Replay fixtures | Synthetic old PG 14, exact legacy PG 19, new PG 19, and same-version old→new/new→old archives contain valid `Cols` and row widths, at least two samples per layout, one-second timestamps, nonzero distinct counter deltas, and discriminating sort values. Include near-miss lists, inflated/understated `Ncols`, and PG 14/PG 18 metadata carrying the exact new 19-name layout with changing indices 14/15; each invalid case must produce a controlled error before baseline/diff/alignment or report rows, without claiming general malformed archive support. |
| Temporary paths/resource names | Recorded entries retain `meta.20060102T150405.000.json`, `sysinfo...`, and `replslots...`; no `subscription`/`recovery` entries are valid for this feature. Acceptance work uses restrictive `mktemp` directories outside the repository, UTC-consistent archive timestamps/report bounds, and feature-prefixed slots/subscriptions/tmux sessions. Raw archives/transcripts are deleted after minimized sanitized evidence is retained. |
| Provider responses/hosts/methods/faults | No network provider. PostgreSQL endpoints are primaries `127.0.0.1:21914`–`21919` and loopback-only standby `127.0.0.1:22919`, DB `pgcenter_fixtures`, user `postgres`. Registry artifact is `lesovsky/pgcenter-testing:0.0.12@sha256:<maintainer-approved-digest>` in both workflows; tag/digest is maintainer-supplied evidence, never agent-published without confirmation. |
| Polling terminal states | Standby setup has bounded success (`pg_is_in_recovery()=true` and received LSN non-NULL) or hard failure; no timeout is a pass. Recovery observation accepts transient `pause requested` only while waiting for final `paused`, then final `not paused` after resume. Tests needing intermediate empty LSN/age states use deterministic fixtures because live recovery may pass them too quickly. |
| Manual terminal fixtures | Use a fresh `make build`, deterministic tmux geometry (190×52 plus a narrow horizontal-scroll pass), plain text captures for content, and a `master` binary for regression classification where behavior differs. Restore pause, drop objects, and kill tmux sessions. |

## Testing Strategy

**Feature size:** L

### Unit and deterministic tests

- Exact selector results and ordered live `FieldDescriptions` for every PG 14–19 branch: legacy `replslots` through PG 18, 19 columns on PG 19; subscription 5/5/5/12/14 across PG 15–19; recovery ten fields. Tests assert names/order and `DiffIntvl`, not only counts.
- Query-source guards: both new slot counters are coalesced; `skip_reason` comes from `s`; PG 19 subscription uses `sync_table_error_count`, `sync_seq_error_count`, and `confl_update_deleted`; PG 18 conflicts are absent from the PG 15–17 query; recovery boolean is text and nullable fields are not coalesced.
- Synthetic two-sample diffs for all ten slot counters and every subscription layout, including zero-filled physical rows, changed row order, nonzero deltas, NULL snapshot fields, and same-`subid` rename. Default subscription order uses apply delta DESC with opt-in `subname` ASC ties. Include `zeta 90→100` and `alpha 45→55` in reverse-lexical input order: both deltas are 10, so alpha must precede zeta despite unequal cumulative bases. Add unequal-delta and initial/raw-frame cases plus regression checks that secondary-disabled existing sorts are byte-for-byte unchanged.
- Deterministic recovery `PGresult` through `{0,0}` and the real `io.Writer` render core: each nullable field renders empty and both booleans render `true`/`false`. A mutation to a nonzero diff interval must redden the NULL preservation check.
- `replslotsNextView` matrix for unrelated/current views at PG 14/15/18/19; menu items/suffixes; disabled choices assert unchanged view, no `viewCh` send, no pause lift, and one message path; successful hotkey/menu paths assert one caption path. `keybindingsList` proves actual `o`/`O` handlers and help matches them.
- Registry invariants and count updates: total 31, PG 15 boundary, PG 19 +2, names/maps/flags/captions, and secondary sort enabled only for subscription. `Test_filterViews` keeps existing `wantN`/`wantV` semantics and adds exact membership/sorted INFO assertions rather than relying on counts.
- Exact legacy-list/dimension recognizer accepts only the ordered pre-feature 15 names on PG 19 replay and the exact new 19-name layout. Old-only/new-only/mixed replay proves correct diff ranges, headers, widths, baseline reset, and no out-of-range access. Inflated/understated `Ncols`, unsupported lists, and PG 14/PG 18 metadata with the exact new 19-name layout return controlled errors before baseline/diff/alignment or report rows.
- Bidirectional mixed archives × `-o mem_exceeded`, `-o skip_reason`, and `-o stats_age`. Each case has at least two post-boundary samples and values where stale indices produce a different observable row order. Missing names restore `retained,KiB` DESC; `stats_age` resolves 14↔18 by name.
- `report -d -L` text describes all four new fields and delta/snapshot semantics. New live-only views have no new report/describe flags.

Tests that guard legacy/version branches must be mutation-checked: removing the PG 18 branch, widening legacy diff to 15, keying subscription by `subname`, disabling the secondary comparator, dropping the layout reset/dimension/version guard, or using stale sort index must redden the named behavioral assertion after a compiling test run.

### Live integration tests

- Execute selectors against all six primary fixtures. Create physical/logical slots and verify zero/NULL behavior and retained sort. Create two `connect=false` subscriptions on PG 15–19, verify all rows and exact layouts, rename one, repeat the query, and verify ordinary-role access on each version. Nonzero events are synthetic only.
- Add `NewTestConnectStandby()` for 22919. Its caller may defensively skip on an unavailable old local image; this skip is never acceptance evidence.
- Implement exactly these top-level tests in `internal/query`:
  - `TestStandbyFixtureReady` — recovery identity and non-NULL received LSN;
  - `TestPgStatRecoveryStandby` — privileged standby one row, primary/unprivileged empty, pause/resume and cleanup;
  - `TestReplicationSlotsStandby` — physical slot with non-NULL `restart_lsn`, recovery-`t` `replslots` execution/scan and drop cleanup;
  - `TestOverviewReplicationStandby` — recovery-`t` execution/scan of `OverviewReplicationLag` and `OverviewReplicationSlots`; NULL/empty aggregates are valid, SQL/scan errors are not.
- Record on PG 14 and PG 19: sorted named live-only INFO includes `autovacuum_scores`, `recovery`, and `subscription` where applicable; unsupported count does not attribute them to version; no query attempts or tar entries occur for them; `replslots` is still written.

### Acceptance, CI, and release safety

The full gate is race-enabled `make test` on PG 14–19, `make lint`, `make vuln`, `make build`, existing `testing/e2e.sh`, Docker build/smoke, and targeted black-box/tmux scenarios on a fresh binary. Host-only runs with unavailable PostgreSQL skips are compile checks, not the full gate.

Both workflows add this separate step verbatim:

```bash
go test -race -v ./internal/query -run '^(TestStandbyFixtureReady|TestPgStatRecoveryStandby|TestReplicationSlotsStandby|TestOverviewReplicationStandby)$' -count=1
```

The saved CI run URL/log must contain `=== RUN` and `--- PASS` for all four names and no corresponding `--- SKIP`. Empty filter, build failure, absence of FAIL, or a green umbrella job is not evidence. Only then may [006]/[010] move to Resolved.

SC-8 additionally requires maintainer-confirmed registry publication, digest, stable install/apt evidence, absence of beta source, identical `0.0.12@sha256:<approved-digest>` references in both workflow test containers, and a full green CI run after that pin is committed. The same run's host Docker job must build the production Dockerfile and produce a successful `--version` smoke; release must not start unless both jobs pass. No push/publication is performed by the agent without separate confirmation.

## Acceptance Design

| SC | AC | Type | Setup/provider/fixture checkpoints | Expected base checkpoint | Final observable assertion |
|----|----|------|------------------------------------|--------------------------|----------------------------|
| SC-1 | AC-1–AC-5 | new | PG 14–19 primaries; physical/logical slots; two samples; recovery-`t` PG 19 standby for retained WAL; exact ordered fields | `pg19_replslots_extensions_missing` — base has 15 fields and no new counters | PG 14–18 remain exact legacy; PG 19 has 19 ordered fields, ten deltas, zero-filled physical rows, NULL snapshots, retained DESC, and live standby retained WAL |
| SC-2 | AC-6–AC-12 | new | PG 15–19; two differently named `connect=false, slot_name=NONE` subscriptions; ordinary role; rename by retained OID; synthetic nonzero diff rows with unequal cumulative bases/equal deltas; TUI `/` on `subname` | `subscription_screen_unavailable` | PG 15–17=5, PG 18=12, PG 19=14 exact fields; all rows including zero, correct deltas/rename, apply DESC plus alpha-before-zeta equal-delta tie, filter, ordinary-role success, publisher-independent cleanup |
| SC-3 | AC-13–AC-15, AC-17 | new | Published standby readiness; monitor/plain roles prepared on primary; primary comparison; privileged pause/resume with failure-safe cleanup | `recovery_screen_and_standby_unavailable` | Ten snapshot fields on privileged standby only; primary/plain empty without error; `not paused → paused → not paused`; final resumed state verified |
| SC-4 | AC-16, AC-18–AC-22 | new | Fresh binary; deterministic tmux on PG 14/15/18/19; paused case for disabled selection; both `o` and `O`; help | `version_aware_replication_menu_unavailable` — base `O` is unbound and `o` is direct | Correct cycle matrix/suffixes; refusal does not switch/lift pause or emit generic error; each successful path emits one caption, including recovery visibility text; help matches bindings |
| SC-5 | AC-23–AC-24 | new | PG 14 and PG 19 record runs; sanitized stdout, unsupported count/query-attempt observations, tar member list | `new_live_only_exclusions_missing` | Sorted named INFO on both versions without false version attribution/query attempts; tar omits subscription/recovery and retains replslots; no new flags |
| SC-6 | AC-25–AC-30 | new/regression | Old PG 14, old-only PG 19, new-only PG 19, both mixed directions; two samples per layout; all three requested sorts; discriminating values; invalid dimensions and PG 14/PG 18 new-19 controls | `pg19_new_layout_and_requested_new_sort_missing` — legacy PG 14/19 replay itself must remain green on base | Legacy replay unchanged; new ten deltas; first new-layout sample is baseline only; second diffs; headers/widths/sort correct; stats_age resolves by name; describe updated; invalid dimension/version cases fail before output without panic/hang; no stale index |
| SC-7 | AC-5, AC-31–AC-34 | new | GA-based 0.0.12 image; primary endpoints unchanged; valid standby; physical slot; exact verbose CI filter and saved log | `standby_fixture_and_named_tests_missing` | Readiness proven; retained WAL/replslots and both overview queries scan; cleanup verified; all four named RUN/PASS and no SKIP; debts [006]/[010] resolved with URL evidence |
| SC-8 | AC-35–AC-36 | regression | Maintainer publication confirmation, registry tag/digest, stable apt/install evidence, both workflows pinned to tag@approved-digest, full CI and same-run host Docker build/`--version` smoke | N/A — existing 0.0.11 primary/E2E gate must remain green; unpublished/local image or mutable tag is not feature evidence | Published digest matches both workflow pins, no beta source, full green test and Docker jobs on that digest, release dependency enforced, [017] resolved with artifacts |
| SC-9 | AC-37–AC-40 | new | Final docs, release notes, roadmap, Project Knowledge, decisions/debt registers, saved test artifacts | `feature_documentation_missing` | No stale PG 17 conflict/GA/recordability claims; actual layouts/navigation/tag/standby documented; [029]/[035] extended; nonzero-event/promotion limitations explicit |
| SC-10 | AC-14 | new | Deterministic recovery PGresult with each/all nullable fields NULL and both boolean values; real render core | `recovery_fixture_renderer_unavailable` | Every NULL is an empty cell, boolean text is exactly `true`/`false`, no field diffs; live standby does not substitute for this check |

SC-4 includes manual/deterministic terminal judgement and SC-9 is a documentation review; the other scenarios are suitable for automated or targeted black-box harnesses to be decomposed later. No acceptance scripts are created in this phase. SC-8 is externally gated by maintainer publication. Real nonzero subscription conflicts/errors, `mem_exceeded`, slot-sync skips, and promotion are explicitly not induced; zero/NULL/synthetic fixtures must not be reported as such coverage. Ordinary test skips and unavailable registry/CI access are not passes.

## Backward Compatibility

**Breaking changes:** no new CLI flags, removed views, changed PG 14–18 layouts, or primary endpoint changes. PG 19 `replslots` intentionally grows its recorded layout from 15 to 19 columns.

**Migration and rollback:** no database migration. New binaries replay exact old, new, and mixed `replslots` layouts through Decision 6. Rollback may revert source and workflow tags while retaining the published image; new 19-column archives are guaranteed only by the feature binary, and rollback must not claim that an older binary understands them. Standby test objects are session/test-owned and cleaned without changing primary fixtures.

**Consumer impact:**

- `pgcenter top` gains two live-only views and version-aware `o`/`O`; PG 14 behavior remains on `replslots`.
- `pgcenter record` retains the existing `replslots` prefix and adds truthful exclusions for the two new views; no new tar entry types are introduced.
- `pgcenter report -L` keeps its flag and describe key while supporting old-only and mixed valid PG 19 archives. Requested `-o` is name-stable across layout boundaries. Invalid declared dimensions or version/layout combinations and unsupported replslots layouts now fail in a controlled way instead of reaching panic-prone consumers; other report types and general [020] behavior are unchanged.
- Existing live sort behavior is unchanged unless a view explicitly enables the new secondary key. Only subscription does so; no public sort/configuration flag is added.
- `subscription` and `recovery` have no record/report consumer or compatibility promise in this release.
- Existing CI primary endpoints and `testing/e2e.sh` remain regression consumers; the additional standby is separate and cannot make the PG 19 primary suite run against a read-only server.

## Risks

| Risk | Mitigation |
|------|------------|
| Old-only PG 19 replay uses widened indices or invalid version/layout combinations misreport counters | Exact legacy `Cols` override plus narrow dimension/PG 19+ new-layout validation before consumers; old-only/mixed and controlled-rejection tests; mutation removing either guard must go red |
| Wrong PG version subscription branch causes undefined-column SQL error | Corrected PG 18 boundary, exact per-major live field tests, authoritative source links, and owner-approved contract correction |
| NULL or text inside diff aborts a whole sample | Zero-fill only numeric joined counters; snapshot/LSN/age fields outside intervals; deterministic NULL tests |
| Rename loses subscription row identity | `UniqueKey=1`, live OID stability check, synthetic same-OID changed-name delta |
| Equal deltas with different cumulative bases bypass SQL-only tie order | Opt-in secondary `subname` ASC comparator, alpha/zeta equal-delta fixture, initial raw-frame and disabled-default regressions |
| Mixed replay silently sorts by a stale index | Re-resolve `-o` after every boundary, seed fallback, discriminating `stats_age`/new-name order tests in both directions |
| Standby is primary, has no WAL, or tests silently skip | Fail-closed preparation, exact named CI filter, saved RUN/PASS/no-SKIP log; skip never counts |
| Standby remains paused or cleanup mutates unowned state | Initial not-paused refusal, advisory serialization, pause-attempt ownership, per-run slot names/created ownership, independent RESET ROLE cleanup and final checks; no promotion |
| Image is local/unpublished, still beta, or mutable after approval | Maintainer-only publication, registry digest and apt/source evidence, both workflows pinned to tag@approved-digest, same-run host Docker smoke; debt stays open without it |
| Captions race because a path writes twice | One cmdline write per hotkey/menu branch, refusal writes only NOTICE, unit path checks plus tmux observation |
| New server-controlled strings/late values inherit terminal/width debt | Extend [029]/[035]; do not claim shared sanitizer/alignment fixes |
| One-interval delta misses a one-shot event | Document delta-only limitation; cumulative duplicated layout is intentionally rejected |

## Acceptance Criteria

- [ ] Exact selector/layout contracts in Data Models pass on real PG 14–19, including PG 15–17 subscription equivalence and the PG 18 conflict boundary.
- [ ] Subscription ties use the opt-in secondary comparator: unequal cumulative bases with equal deltas still order `subname` ASC, raw initial frames order apply DESC, and every secondary-disabled existing sort remains unchanged.
- [ ] All new numeric counters have discriminating two-sample delta tests; snapshot NULLs and recovery booleans pass deterministic rendering tests.
- [ ] Navigation, captions, disabled refusal, pause preservation, help, and actual keybindings pass unit and fresh-binary tmux checks.
- [ ] `report -L` passes old-only/new-only/bidirectional mixed replay and all requested sort cases without cross-layout deltas or stale rendering; inflated/understated `Ncols`, unsupported lists, and PG 14–18/new-19 combinations fail before baseline/diff/alignment or report rows without panic or hang.
- [ ] Recording excludes both live-only views before version filtering/query attempts and keeps `replslots`; no report surface is added for them.
- [ ] Four exact standby tests execute and pass with no skips in saved CI evidence; retained WAL and both overview paths are covered; loopback-only listener, pause/slot ownership, and cleanup are verified.
- [ ] Maintainer-published `0.0.12` digest matches both workflow tag@digest pins, stable PG 19 package evidence is present, and full quality/E2E plus same-run host Docker build/`--version` smoke gates pass; release depends on both jobs and debts are updated.
- [ ] Documentation states corrected PG 18 conflicts, GA image/standby facts, recordability, inherited debts, and uninduced-event limitations.
- [ ] No new dependencies, configuration surfaces, promotion, general archive validation, or shared renderer/sanitizer behavior is introduced.

## Review Disposition

Round 1 independently covered architecture, factual skepticism, and security. All in-scope findings were accepted and addressed: real secondary tie sorting, publisher-independent subscription cleanup, narrow replslots dimension validation, digest-pinned workflows with same-run host Docker smoke, loopback-only standby exposure, and owned/serialized standby mutations. The stale Project Knowledge `NotRecordable` count guidance is explicitly included in final documentation work.

Round 2 confirmed those remediations and found two precise remaining defects: the Docker smoke command needed an explicit `pgcenter` argument because the image has CMD but no ENTRYPOINT, and the new 19-column replay layout needed an explicit PG 19+ metadata check. Both were accepted and fixed, including PG 14/PG 18 new-19 controlled-rejection fixtures. Round 3 approved the technical contract, factual claims, and security design with zero outstanding findings.

No in-scope finding was rejected. Out-of-scope recommendations remain follow-ups rather than hidden feature changes: shared terminal sanitization and width recomputation [029]/[035], general malformed-archive handling [020], primary-fixture trust networking, and workflow `GITHUB_TOKEN`/third-party action hardening. Existing primary trust networking is not used as justification for exposing the new standby, which is loopback-only by contract.

## Proposed Follow-ups

| Proposal | Why out of current scope | Rough cost |
|----------|--------------------------|------------|
| Record/report support for `subscription` and `recovery` | Their recorded compatibility contracts deliberately remain unsettled until the 0.13.0 retrofit | M |
| Optional cumulative subscription totals alongside deltas | Approved UI is delta-only; adding totals changes information architecture and screen width | M |
| Isolated real logical-replication conflict, memory-exceeded, and slot-sync event scenarios | Requires additional publisher/subscriber or synchronized-standby topology and carefully induced faults; explicitly excluded from general acceptance | L |
| General recorded-dimension validation and safe malformed replay | Debt [020] spans shared validation/diff/alignment behavior, not just exact valid legacy replslots | M |
| Shared terminal cell sanitization and live width recomputation | Debts [029]/[035] affect every screen and need a separate renderer change | M |
| Version-aware `x` and `p` cycles | Separate screen groups already tracked by debt [037] | M |
| Workflow token/action pinning and primary-fixture network hardening | Pre-existing repository-wide security hardening is independent of the new loopback-only standby and approved digest pin | M |

## Requirements Coverage

| Requirement | Design elements |
|-------------|-----------------|
| US-1: current logical-decoding memory pressure | PG 19 `mem_exceeded` at index 14 inside `{6,15}`; Decision 1; SC-1 |
| US-2: slot-sync failures and recency | `slotsync_skips`, `skip_age`, `skip_reason` with exact sources and NULL handling; Decisions 1, 8 |
| US-3: per-subscription errors/conflicts | Three subscription layouts, all counters delta-only, subid identity; Decisions 2–3; SC-2 |
| US-4: recovery replay and pause state | Ten-field no-diff recovery snapshot and real pause/resume standby; Decisions 4, 8; SC-3/SC-10 |
| US-5: forensic archive compatibility | Exact legacy recognition, layout boundaries, sort re-resolution; Decision 6; SC-6 |
| US-6: legacy-version navigation | Version-aware cycle, visible disabled items, no switch/pause change; Decision 5; SC-4 |
| AC-1 | Unchanged PG 14–18 query constant, 15 fields, `{6,13}`; selector/live regression checks |
| AC-2 | Exact PG 19 19-field table with counters 14/15 and `stats_age` 18 |
| AC-3 | `{6,15}`, ten zero-filled numeric counters, trailing snapshots outside diff; synthetic physical rows |
| AC-4 | Second-truncated `ss.slotsync_last_skip`, reason from `s`, NULL passthrough |
| AC-5 | Seed `OrderKey=4` DESC and recovery-aware WAL template; named standby test |
| AC-6 | Corrected PG 15–17=5, PG 18=12, PG 19=14 selector matrix; PG 14 `MinRequiredVersion` gate |
| AC-7 | Complete source mapping, PG 19 `sync_seq_errors` and `confl_update_deleted` alias |
| AC-8 | Stable `sync_table_errors` display name over version-specific source names |
| AC-9 | Version-specific diff upper bounds 3/10/12 and trailing nullable `stats_age` |
| AC-10 | No zero-row suppression; `OrderKey=2` DESC, opt-in secondary subname ASC including unequal cumulative bases, generic filters |
| AC-11 | `UniqueKey=1` and live/synthetic rename fixtures |
| AC-12 | Ordinary-role live query on every PG 15–19 primary with restricted-session assertion |
| AC-13 | PG 19 recovery ten columns, `{0,0}`, one privileged standby row |
| AC-14 | Deterministic NULL/boolean PGresult rendering plus live catalog evidence; SC-10 |
| AC-15 | PostgreSQL visibility semantics on primary/plain role; no capability probe or SQL error |
| AC-16 | Exact `View.Msg`, one write per `o`/`O` path, no new renderer |
| AC-17 | Real pause/resume sequence, resumed cleanup after failure, no promotion |
| AC-18 | `replslotsNextView` default and PG 14/15–18/19 cycle matrix |
| AC-19 | Three-item `menuReplication` with PG 14/15–18/19 availability |
| AC-20 | Version suffix and refusal NOTICE without send/switch/pause lift/generic collector error |
| AC-21 | Single caption call per successful hotkey and menu branch |
| AC-22 | `keybindingsList` for `o`/`O` and matching hand-written help update |
| AC-23 | `NotRecordable` on both, existing pre-version filter and sorted named INFO; no recorder change |
| AC-24 | Tar membership assertions, retained replslots, unchanged `cmd/report` flags |
| AC-25 | Legacy PG 14–18 selector/replay regression fixtures and golden behavior |
| AC-26 | Exact old PG 19 15-name override to 15/`{6,13}` on first sample |
| AC-27 | New PG 19 19-name layout with `{6,15}` and ten-delta fixture |
| AC-28 | Existing column-list boundary plus legacy override, baseline/alignment/header/sort reset in both directions |
| AC-29 | Bidirectional `-o mem_exceeded`, `skip_reason`, `stats_age` fixtures with at least two post-boundary samples and seed fallback |
| AC-30 | Four new `report/describe.go` rows with explicit delta/snapshot semantics |
| AC-31 | One PG 19 standby at 22919, unchanged primary map, fail-closed recovery/received-LSN readiness |
| AC-32 | Standby physical slot reservation, recovery-`t` replslots execution/scan, guarded drop cleanup |
| AC-33 | Recovery-`t` execution/scan of both overview aggregates; empty aggregates allowed |
| AC-34 | Exact four top-level test names, separate verbose race-enabled CI step, saved RUN/PASS/no-SKIP evidence before debt closure |
| AC-35 | Stable Dockerfile migration, maintainer-confirmed 0.0.12 publication/digest/apt evidence, matching tag@digest workflow pins |
| AC-36 | Full CI quality/build/E2E/targeted gate on the approved digest plus same-run host Docker build/`--version` smoke and release dependency |
| AC-37 | Built-in help, describe, feature catalog, release notes, roadmap, Project Knowledge including patterns, and development documentation work |
| AC-38 | Roadmap GA language and deployment/project docs updated to actual 0.0.12 and 22919 after evidence |
| AC-39 | Debt [029]/[035] scope extensions only; shared code untouched |
| AC-40 | Acceptance/docs explicitly exclude induced nonzero events and promotion from claimed coverage |
