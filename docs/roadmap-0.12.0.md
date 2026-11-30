# Release 0.12.0 — PostgreSQL 19 + Troubleshooting

**Theme:** Two halves in one release. First, keep the promise pgcenter is built on — that it tracks
current PostgreSQL statistics — by supporting **PostgreSQL 19** (released 2026-11-19; the original
baseline was implemented against beta and later re-verified on GA packages). Second, close the gaps a
DBA hits during an incident rather than during a metrics review: who blocks whom, who holds the xmin
horizon, what is on fire on this screen right now, plus the interaction papercuts that make the TUI
slower to drive than it should be.

**Audience lens:** practicing PostgreSQL DBA in the middle of an incident. Prioritize answers that
today require leaving pgcenter for `psql`.

## Already merged, ships with this release

Unreleased on `master`/`develop` since v0.11.0 (2026-06-22):

- **[009-feat-horizontal-scroll]** by-column horizontal scroll of the stats table (`[`/`]`, frozen
  first column) — closes issue #14, open since 2015
- **[010-feat-overview-dashboard]** verbose mode for the summary panels (`v`)
- **[011-refactor-tech-debt-paydown]** bounded report replay allocation + stable verbose panel widths
- **[012-feat-pg19-compatibility-baseline]** PG 19 in the CI matrix and test image, verification pass
  over every screen, additive progress-view columns — landed inside `9baa70d` (2026-07-26)
- **[013-feat-activity-xmin-horizon]** `backend_xid`/`backend_xmin`/`horizon_xacts` and `leader_pid`
  on the activity screen — `9baa70d` (2026-07-26)

An early release of just the first three was considered and **rejected**: it would only be insurance
against running out of time for further feature work, and that time is available. There are no
external release deadlines on this project.

## Organising principle: enter each code area exactly once

This release is ordered to **minimise rework**, not to be interruptible. Grouping features by
*theme* ("PG 19" vs "troubleshooting") was tried first and rejected — it split single code areas
across two features and produced six places where the same view, hotkey group or test fixture would
be touched twice. Features here are therefore grouped by the **code area they touch**, and the
concrete double-touches that grouping removes are recorded per feature under *Why these are
together*.

Two ordering rules fall out of the same principle:

1. **Column-set changes precede colorization.** Colorization rules address rows of a specific
   column layout; writing them before the layout is final means rewriting them. So the activity
   column work [013] comes before color [014].
2. **Colorization precedes every new screen.** If color came last, each new screen would need a
   return visit to add its rules — N extra passes. Placed early, each new screen defines its own
   rules inside its own feature — zero extra passes.

**Rule 2 no longer holds for this release.** [014] was deferred on 2026-08-02, so the screens added
by [017]–[020] will ship without colorization rules and colour — whenever it lands — will have to
revisit each of them. This is a known, accepted cost of the deferral, recorded here so it is not
rediscovered as a surprise. Rule 1 is unaffected: [013] shipped, so the activity column layout is
already final for whatever colour work follows.

Each feature goes through the full SDLC pipeline (user-spec → tech-spec → decomposition → execution →
freeze QA → finalization) **one at a time**, in the order below. Numbering continues from the archive
(last archived: `019`).

## Cross-cutting policy: record/report per view, by design risk

0.11.0 shipped every new view TUI-only (`NotRecordable: true`) and retrofitted record/report later in
one sweep, [008]. Measured cost of that sweep, from `docs/metrics/`: **11 tasks, size M, 4 waves, ~40
agents, 18 commits for four views** — roughly 2.75 tasks per view, about what folding it in would
have added, *plus* an entire extra SDD cycle (user-spec, tech-spec, five validators, task validation,
finalization, archive, metrics). That extra cycle is pure duplication.

But a blanket "fold it in everywhere" is wrong too: **the recorded format is a compatibility
surface.** Freezing it before a view's column design has settled through real use is what produced
issue #122. TUI-first was never about saving effort — it was about not freezing a format too early.

**Policy for 0.12.0 — decide per view by design risk, not by rule:**

- **Fold record/report in** where design risk is zero: **`archiver`** (7 columns, stable since
  PG 9.0 — nothing to settle).
- **Keep `NotRecordable: true`** where the column set will only settle through use:
  `autovacuum_scores`, `recovery`, `contention`, `subscription`.
- The retrofit for those four is an **explicitly planned 0.13.0 item** (see Out of scope), not a
  surprise.

## Scope & order

### [012] PostgreSQL 19 compatibility baseline

- **Status:** done — archived as `docs/features/archive/012-feat-pg19-compatibility-baseline`. Probe passed 2026-07-25 on the existing `ubuntu:22.04` base:
  PG 19 beta2 installs, the cluster starts on 21919, `plperlu` loads, and the three new columns are present
  in the live catalog. No base-image migration needed. The one non-obvious detail from that beta probe:
  the beta suite had to be declared with the major-version **component** (`jammy-pgdg-testing 19`) and
  installed with an explicit target release. PostgreSQL 19 subsequently reached GA on 2026-11-19;
  [019] migrated the fixture to stable `jammy-pgdg main` and re-ran the full gate on published image
  `0.0.12`. See the feature's decisions log for the historical beta probe.
- **Value:** the release's central promise. Honest framing: **pgcenter does not break on PG 19.**
  Verified against the code — version selectors are written as
  `if version >= PostgresV18 { newest } else { older }` (`internal/query/wal.go:26`,
  `bgwriter.go:42`, `io.go:88`), so 190000 lands in the newest branch automatically; every query
  lists columns explicitly, so columns added in PG 19 break nothing; and the renamed wait event type
  (`BUFFERPIN` → `BUFFER`) is not hardcoded anywhere — pgcenter shows whatever the server reports. So
  this is **feature catch-up plus a tested guarantee**, not an emergency fix.
- **Scope, in order:**
  1. **CI matrix + test fixture for PG 19** — add `PostgresV19 = 190000` to
     `internal/query/query.go`, a PG 19 cluster to `internal/postgres/testing.go` (the port map ends
     at `180000: 21918`), and the version to the GitHub Actions matrix.
  2. **Verification pass over every existing screen** on PG 19 — this is what turns "should work"
     into "tested", and it is the deliverable users care about.
  3. **Only the additive columns whose areas are not re-entered later:**
     - `pg_stat_progress_vacuum`: `started_by` (autovacuum vs manual) + `mode` (aggressiveness);
       `pg_stat_progress_analyze`: `started_by`; `pg_stat_progress_basebackup`: `backup_type`
       (`full`/`incremental`). **Best value per line of code in the release** — the progress screens
       already exist, and "is this vacuum mine or autovacuum's, and is it aggressive?" is exactly
       what you ask while staring at a long vacuum.
     - `pg_stat_wal_receiver`: new `connecting` status value (display-only, no code change).
- **Deliberately NOT here** (this is the anti-rework boundary): the PG 19 WAL full-page-image column
  goes to [017] with the rest of the WAL area; the `pg_stat_replication_slots` columns go to [019]
  with the rest of the replication area; `stats_reset`/`stats_age` on tables/indexes/functions goes
  to [018] with the tables area. Adding them here would mean entering all three areas twice.
- **Historical packaging risk, now retired:** PG 19 beta packages lived in a **separate PGDG repository**
  (`pgdg-testing`), not the main one. The beta probe was therefore completed before query work. The GA
  rebuild in [019] removed that source and installed `postgresql-19` `19.0-2.pgdg22.04+1` from stable
  `jammy-pgdg main`; saved apt evidence confirms that beta source is absent.
- **GA verification:** completed in [019] on the digest-pinned `0.0.12` image. The original beta timing
  concern is historical, not a remaining release blocker.
- **Open question for spec:** whether the additive columns need `PostgresV19` query branches per view
  or fit the existing newest-branch queries — decide per view, do not generalize.

### [013] Activity screen: xmin horizon + parallel worker grouping

- **Status:** done — archived as `docs/features/archive/013-feat-activity-xmin-horizon`
- **Value:** high, daily. Closes issue #148. Today the activity screen cannot answer "is this
  idle-in-transaction session holding the xmin horizon and blocking vacuum?" — that needs `psql`.
  Second scope item: on PG 14+ parallel workers clutter the screen with no way to attribute them to
  their leader.
- **Shape:** columns added to the existing `activity` view (no new screen):
  - **Horizon:** `backend_xid`, `backend_xmin`, and the derived **`xmin_age` in transactions**
    (`age(backend_xmin)`).
  - **Parallelism:** `leader_pid`, so parallel workers can be sorted/filtered next to their leader.
- **Why these are together:** both change the `activity` column set. Every such change ripples
  through the PG 14–19 version tests and the `report -A` layout; one feature pays that ripple once.
- **Decided — do not re-open in the spec:** `xmin_age` is **transactions only**, no wall-clock value.
  There is no honest conversion from xid distance to time (10 000 transactions is 3 seconds on a busy
  OLTP box and three days on a quiet one). The time dimension is read from the **`xact_age` column
  already on the screen**; side by side they give the complete answer ("holding the horizon 2.3M
  transactions back, transaction open 40 minutes") with nothing invented.
  `pg_xact_commit_timestamp(backend_xmin)` was considered and rejected — it needs
  `track_commit_timestamp=on`, which is almost never enabled.
- **Why now:** [009] shipped horizontal scroll, so widening the activity column set is no longer
  gated on terminal width — the previous hard constraint on this screen.
- **Product decisions for the spec:**
  - Expose `leader_pid` as a column **only**; no hide-parallel-workers toggle (it would duplicate the
    existing `I`/`A` filter machinery for a narrower case).
  - `backend_xid`/`backend_xmin` are NULL for most rows (no xid assigned, non-`client backend`
    types) — render blank, never `0`.
- **Plumbing:** `internal/query/activity.go` — column count on `PgStatActivityDefault` (14 → 14+N)
  and its version selector.
- **Open question for spec:** does `report -A` replay of pre-0.12 archives stay clean when the live
  column count grows (the [008] version-metadata path suggests yes — verify, do not assume).

### [014] Row colorization

- **Status:** **deferred** (2026-08-02) — pulled out of 0.12.0 by the roadmap owner during user-spec
  work, pending a discovery pass. The trigger was a product question the spec could not settle:
  whether pgcenter wants **semantic row rules** (the shape below) or the **procps-`top` model** — a
  static per-region palette (`Z`) the operator picks and a config file (`W` → `~/.toprc`) that
  remembers it. Those are different products, and the second one needs a settings subsystem this
  project does not have. Revisit after discovery; no target release.
- **Discovery already done — start here, do not re-derive:**
  - **`dim` is not renderable as specified.** The TUI runs `gocui.OutputNormal` (`top/ui.go:19`) and
    gocui — not the terminal — parses the escape sequences. `jroimartin/gocui@v0.5.0`
    `escape.go:outputNormal` accepts fg `30–37`, bg `40–47`, `39`/`49` and attributes `1` (bold),
    `4` (underline), `7` (reverse), `0` (reset). SGR `2` has no case and is **silently ignored**, so
    "auxiliary/autovacuum backends → dim" would render as ordinary text.
  - **Switching to `Output256` is backward-compatible** — verified by reading `escape.go:output256`:
    it falls back to `outputNormal()` when the parameter list is shorter than 3 or when
    `csiParam[1] != 5`, so every sequence already in the codebase (`\033[37;1m`, `\033[30;47m`,
    `\033[30;47;1m`, `\033[0m`) keeps working unchanged. It adds `38;5;N`, including the grey shades
    that would give a real dim. Cost: a dependency on 256-colour terminal support.
  - **There is no user config file anywhere in the project.** `HOME`/`os.UserHomeDir` are never used.
    `pgcenter config` (`config/config.go`) installs the PL/Perl **schema into the database** — despite
    the name it stores no settings; the README's "configuration management" is viewing/editing
    **`postgresql.conf`** (hotkey `C`). So the `top`-style palette is gated on a from-scratch
    settings subsystem (location, format, load, save, precedence against CLI flags), which is its own
    feature — plausibly L — and is not on this roadmap.
  - **The render path is ready either way.** `printHeaderCell` (`top/stat.go:897`) already emits ANSI
    and wraps the *padded* string (`\033[..m%-*s\033[0m`); `printDataCell` (`top/stat.go:1000`) does
    not. Since [009] both printers take an `io.Writer`, so colour rules are unit-testable against a
    `bytes.Buffer` with no live terminal and no Postgres.
- **Value:** medium, but high *perceived* — this is what makes competing TUIs feel faster to read.
  Anomalies are currently invisible until you read every row.
- **Shape:** attributes on **data** rows. The mechanism already half-exists — the header row emits
  ANSI today (reverse video on the sorted column, bold on the frozen column, in
  `top/stat.go:printHeaderCell`) — so this extends it downward rather than introducing it. Initial
  rule set, activity screen: `idle in transaction` → yellow; waiting on a lock → red; query older
  than the age threshold → bold; auxiliary/autovacuum backends → dim.
- **Position is load-bearing (see the organising principle):** **after** [013], so the rules are
  written once against the final activity column layout; **before** every new screen, so each new
  screen defines its own colorization rules inside its own feature instead of earning a return visit.
- **Product decisions (locked):**
  - **Opt-out is mandatory:** honor the `NO_COLOR` environment variable and add a `--no-color` flag.
    Monochrome stays a first-class mode — some operators prefer it, and light-background terminals
    make naive color choices unreadable.
  - Rules must key off **column names, not indices**, so a future column-set change cannot silently
    mis-color a row.
  - Precedence against the existing header attributes and the [009] frozen-column bold must be
    specified explicitly, not discovered at render time.
  - Colorization is **per-row semantic**, not per-value thresholds on every numeric column — the
    latter is a rabbit hole and a configuration surface nobody asked for.
- **Plumbing:** `top/stat.go` render path (`printStatData`), freshly refactored by [009] — good
  timing. No query changes.

### [015] TUI papercuts batch

- **Status:** done — archived as `docs/features/archive/015-feat-tui-papercuts`. **Scope changed during spec work (2026-08-02):**
  pause on `Space` was **split off into its own feature** (now [016]), and the batch gained four
  items not listed below. Actual scope, seven items: auto-scroll to the sort column, the filter
  indicator, a clear-all-filters hotkey (`\`), the refresh interval in the header, two verbose-mode
  defects (a wasted blank line between cmdline and the table; verbose values never bolded, unlike
  the base rows), and a dialog-geometry fix on both axes. Item 4 below also loses its clock half —
  the header has shown the clock since forever (`top/stat.go:272`); only the interval was missing.
  The four-item list below is the original plan, kept for the record — it is superseded by
  `docs/features/015-feat-tui-papercuts/015-feat-tui-papercuts.md`.
- **Why the pause was split off:** validation found two blockers that only surface in code.
  Sorting runs in the **collector** goroutine (`calculateDelta` → `delta.sort`), not at render
  time, so changing the sort column while paused would leave a highlighted column that does not
  explain the row order — and the auto-scroll item of this same batch would dutifully scroll to
  it. And returning from the pager while paused would land on an empty screen: the UI is rebuilt
  from scratch, the old buffers are gone, and the pause gate discards every incoming frame — the
  exact outcome the spec calls the worst one. Both need product decisions of their own (settled:
  changing the sort order lifts the pause), and the pause is also the only item in the batch
  requiring cross-goroutine synchronisation and last-frame storage. The seam is clean: everything
  remaining lives in the gocui goroutine, and the pause later adds a second token to the cmdline
  composer this feature establishes.
- **Value:** medium in aggregate, each item small. These are the frictions that make the TUI slower
  to drive. Batched as one feature because each is a handful of lines in `top/`, and separate SDD
  cycles would cost more than the code.
- **Why not merged with [014]:** both touch `top/`, but they touch *different functions* — color
  lives in the cell renderers, these live in keybindings, the column-window logic and the cmdline.
  Merging would produce an incoherent spec without saving a pass. The original plan sequenced them
  adjacently to keep the render-layer context warm; with [014] deferred that no longer applies, and
  this batch stands on its own — it never depended on [014], only on being next to it.
- **Scope (four items):**
  1. **Pause on `Space`.** Every top-like tool has it; pgcenter has no `Space` binding at all. Must
     show `PAUSED` in the cmdline so a frozen screen is never mistaken for a quiet cluster.
     **Decided — do not re-litigate:** pause gates the **render only**; the collector keeps running,
     untouched. Rationale: the collector's prev/curr snapshots keep stepping every tick, so deltas
     stay honest per-interval and the first frame after resume is a normal fresh frame. Stopping the
     collector would freeze `prev` at pause start, and the first `Update` after resume would show the
     delta **for the whole pause window** in columns labelled per-interval (10 minutes paused at
     `refresh=1s` → a number ~600× normal). That is an artifact, not a signal.
     **Implementation detail that must be in the spec:** `statCh` is **unbuffered**
     (`top/ui.go:73`), so merely skipping the render blocks the collector on send and renders a
     *stale* frame (collected at pause start) on resume. Pause must **drain and discard** frames, not
     just skip rendering.
  2. **Auto-scroll to the sorted column** — a limitation recorded by [009]: sorting by a column
     outside the visible window produces no visible effect. Bring it into view on sort change.
  3. **Persistent active-filter indicator in the cmdline** — today the only cue is a `*` on the
     column header, which after [009] can itself be scrolled off-screen. Result: reading filtered
     data believing it is the whole picture. The one genuine footgun in the batch.
  4. **Clock + current refresh interval in the header** — for correlating with the Postgres log, and
     so the value set by `z` is visible afterwards.
- **Plumbing:** `top/keybindings.go`, `top/layout.go`, `top/stat.go`, `top/config_view.go`. No query
  changes, no new views.

### [016] Pause the display on `Space`

- **Status:** done (2026-08-04) — archived as `docs/features/archive/016-feat-pause-display`. All 21
  user-spec acceptance criteria pass; 15 of them were verified on a live stand, the rest by unit
  tests. Split off from [015] on 2026-08-02 and placed immediately after it by the roadmap owner;
  the area passes were renumbered [016]–[019] → [017]–[020] to make room. The reason for that
  position held up: the cmdline composer [015] established took the `[PAUSED]` token with no
  rework, exactly as predicted.
- **Both blockers named below were resolved, not worked around.** Sorting: the pause is lifted by
  any action that needs fresh data, so a frozen frame is never re-sorted. Pager/editor return: the
  frame store outlives the UI rebuild and the resize detector at the end of `layout` repaints it,
  so the screen comes back with the frame and the marker rather than blank.
- **Value:** every top-like tool has it; pgcenter has no `Space` binding at all. Honest framing
  carried over from the [015] interview: this is argued **by analogy**, not from a reported
  incident — unlike the auto-scroll (a recorded [009] limitation) or the filter indicator (a real
  misreading risk). A counterargument worth weighing before committing: `z` already accepts a
  refresh interval up to 300 seconds, and pgcenter almost always runs inside tmux, which has
  copy-mode.
- **Settled during the [015] interview — do not re-open:**
  - Pause gates the **render only**; the collector keeps running. Stopping it would freeze `prev`
    at pause start, and the first frame after resume would show the delta for the whole pause
    window in per-interval columns (10 minutes paused at `refresh=1s` → ~600× normal).
  - `statCh` is **unbuffered** (`top/ui.go:73`), so pause must **drain and discard** frames, not
    just skip rendering — otherwise the collector blocks and a stale frame renders on resume.
  - The last frame must be **stored**: a terminal resize or a verbose toggle while paused
    recomputes the layout and repaints that same frame.
  - **Changing the sort column lifts the pause** — sorting runs in the collector goroutine
    (`calculateDelta` → `delta.sort`), so a new row order cannot be produced at render time.
    Switching screens lifts it too.
  - The flag is the batch's **only cross-goroutine race** (written by the key handler, read by
    `doWork`): `atomic.Bool`, and it lives on `config`, not in a `doWork` local — otherwise it is
    lost every time the UI is rebuilt.
  - Bind `gocui.KeySpace` (not the rune) and scope it to `"sysstat"`, never globally — a global
    binding makes it impossible to type a space into any dialog.
- **Open question for the spec:** returning from the pager/editor while paused. The UI is rebuilt
  and the old buffers are destroyed, so "the pause survives" requires an explicit repaint from the
  stored frame; the alternative is to lift the pause on return. Not decided.
- **Caveat on the error path:** "frames carrying an error bypass the pause gate" is weaker than it
  sounds — **tech-debt register item [016]** (`docs/tech-debt.md`, not this roadmap's [016]) records
  that some collector errors are swallowed and arrive as an empty frame rather than one with
  `Error` set.
- **Plumbing:** `top/ui.go` (the `statCh` branch in `doWork`), `top/config.go`,
  `top/keybindings.go`, `top/help.go`. The cmdline composer is already in place from [015] — this
  adds a `[PAUSED]` token to the left of `[F:...]`.

### [017] WAL and archiving area — one pass

- **Status:** done (2026-08-06) — archived as `docs/features/archive/017-feat-wal-archiver`. All 34
  acceptance criteria pass: the automated half in the project CI image against PG 14–19 fixtures
  (full suite green, zero races, `make lint` and `make vuln` clean), the manual half on a live stand,
  including the check the manual gate exists for — the screen caption printed **exactly once on each
  of the two entry paths**, verified separately for the `w` hotkey and the `W` menu.
- **What actually shipped, against the three-item plan below: four pieces, not three.** The fourth
  was not scope creep but a defect the area pass exposed — the [010] verbose panel counted the
  backlog through `pg_ls_dir`, which is superuser-only, so the `pg_monitor` role this roadmap keeps
  citing as the typical monitoring role saw `n/a` and got no first signal at all. Moving it to
  `pg_ls_archive_statusdir()` was the one-pass mandate applied honestly. Three other deltas worth
  recording: the screen has **nine** columns, not the seven this document's cross-cutting policy
  assumed (`ready` plus a `source` identity column on top of the `pg_stat_archiver` set); `-W` became
  a string flag (`-W w` / `-W a`), an accepted **breaking** CLI change with its own release-notes
  entry; and the "do not make an incident worse" principle below was tested rather than asserted —
  the `archive_status` walk was measured on 200 005 `.ready` files, found to halve the refresh rate
  at that size and be inside the noise at realistic ones, and deliberately left unthrottled. The
  numbers are in `docs/decisions-log.md`, not in the tech-debt register: there is no intention to fix
  it, so it is not a commitment.
- **Value:** medium — low frequency, high severity (archiving failure → WAL accumulation → disk
  fill). Honest scoping: the *most* valuable archiving metric, the backlog of `.ready` files,
  **already ships** in the [010] verbose panel (`OverviewArchivingBacklog`). What
  `pg_stat_archiver` adds is the **identity and timeline of the failure**: `last_failed_wal`,
  `last_failed_time`, `failed_count` growth, `last_archived_wal`/`_time`, `stats_reset`.
- **Scope:**
  - New `archiver` view, reached by **cycling the existing `w` hotkey** (`wal → archiver`) with `W`
    opening the 2-item menu — the [006] `j`/`J` toggle precedent.
  - **PG 19:** WAL bytes written for full page images, added to the `wal` view (also exposed by
    `pg_stat_get_backend_wal()`).
  - **record/report folded in** for `archiver` per the cross-cutting policy — zero design risk.
- **Why these are together:** both touch the WAL area — the same `internal/query/wal.go`, the same
  `w` hotkey group, the same help-screen entry, the same menu. Split across two features (as the
  theme-based draft had it) this area would be entered twice.
- **Why `archiver` is a separate view, not extra columns on `wal`:** widening `wal` would change the
  recorded column layout for `report -W`; a separate view leaves existing archives untouched. The
  grouping under `w` gives "WAL lifecycle in one place" without the compatibility cost.
- **Plumbing:** new view `archiver`, `internal/query/archiver.go`. `pg_stat_archiver` is stable since
  PG 9.0 — no version branching for it; the FPI column needs a PG 19 branch in `wal.go`.

### [018] Tables and autovacuum area — one pass

- **Status:** done (2026-11-27) — archived as `docs/features/archive/018-feat-tables-autovacuum-area`.
  All 41 acceptance criteria pass: `feature-r3` completed SC-1–SC-4 and SC-10, manual SC-5–SC-9 passed,
  and the full PG 14–19 quality gate is green, including race tests, lint, vulnerability check, E2E,
  the dedicated wraparound test and Docker build/smoke.
- **Value:** `pg_stat_autovacuum_scores` is **the most valuable new view in PG 19** for this
  audience — per-table autovacuum detail: why autovacuum is not visiting a table and what its
  priority is. DBAs currently reconstruct this by hand from `n_dead_tup`, `reltuples` and the
  threshold GUCs; the visibility simply did not exist before.
- **Scope:**
  - New `autovacuum_scores` view (PG 19+), column set settled in the spec against the **actual
    catalog**, not the release notes.
  - **PG 19:** `stats_reset` → a `stats_age` column on the `tables` and `indexes` screens, reusing
    the established `stats_age` pattern (not diffed, excluded from `DiffIntvl`). The `functions`
    screen is explicitly unchanged.
  - `NotRecordable: true` for `autovacuum_scores` per the cross-cutting policy.
- **Why these are together:** both touch the tables/indexes screen family. `autovacuum_scores` shares
  the `t` hotkey group with `tables`, one of the screens gaining `stats_age`.
- **Product decisions:**
  - On PG 19+, `t` cycles `tables ↔ autovacuum_scores` and `T` opens the two-item menu, following the
    [006] `j`/`J` precedent. From another screen, `t` opens `tables` as before.
  - `MinRequiredVersion PostgresV19` gates the view. Below PG 19, `t` preserves the legacy `tables`
    behavior; the `T` menu keeps the new item visible with `— requires PostgreSQL 19`, and selecting
    the disabled item prints an explanation without switching screens or emitting the old
    unsupported-statistics error.
- **Plumbing:** new `internal/query/autovacuum_scores.go`; multi-row view model shared with `tables`.
  `stats_age` additions touch `tables.go`, `indexes.go` and their report layouts.

### [019] Replication and recovery area — one pass

- **Status:** done (2026-11-30) — archived as `docs/features/archive/019-feat-replication-recovery-area`.
  All 40 acceptance criteria pass and the owner accepted Gate 3: `feature-r1` completed all eight
  scripted scenarios, manual SC-4/SC-9 passed, and the full PG 14–19 quality gate is green, including
  race tests, lint, vulnerability check, E2E and production Docker build/smoke.
- **Delivered behavior:**
  - PG 14–18 keep the 15-column `replslots` layout and eight deltas. PG 19 has 19 columns: the new
    `mem_exceeded` and `slotsync_skips` counters extend the contiguous delta range through index 15,
    while `skip_age`, `skip_reason`, and trailing `stats_age` are NULL-preserving snapshots.
  - `subscription` is live-only on PG 15+, with 5 columns on PG 15–17, 12 on PG 18, and 14 on PG 19.
    Conflict counters therefore begin on PG 18. Rows use stable `subid` identity and sort by
    `apply_errors` DESC with an opt-in `subname` ASC secondary key for raw/delta ties. All counters
    are delta-only; cumulative totals are not duplicated.
  - `recovery` is a live-only, at-most-one-row PG 19 snapshot with no diff. Primary and unprivileged
    sessions legitimately return zero rows; visibility requires recovery and `pg_read_all_stats`
    (inherited by `pg_monitor`).
  - `o` cycles only available screens (`replslots` on PG 14, plus `subscription` on PG 15–18, plus
    `recovery` on PG 19); `O` keeps all three menu entries visible with version requirements. Disabled
    selection does not switch views or lift pause.
  - Recording excludes `subscription` and `recovery` before version filtering/query attempts and keeps
    `replslots`; no new report flags or tar entry types were added.
  - `report -L` accepts exact legacy 15-name and new 19-name layouts. Legacy PG 19 uses `{6,13}`, new
    PG 19 uses `{6,15}`, and same-version mixed replay resets baseline/rendering/sort at each boundary
    and re-resolves `-o` by name. This narrow guard does not close general archive debt [020].
- **Published infrastructure and evidence:** PostgreSQL 19 was released on 2026-11-19. Both workflows
  use `lesovsky/pgcenter-testing:0.0.12@sha256:841bfa54fc3c444532d5849043df130304b8d8ed11ce35229523f27d2d3860b2`.
  Saved Task 07 evidence proves stable `postgresql-19` `19.0-2.pgdg22.04+1` from `jammy-pgdg main`,
  no beta source, and a green full CI/Docker gate at
  https://github.com/lesovsky/pgcenter/actions/runs/46253331370. The four named standby tests each
  have RUN/PASS and no SKIP, providing the named evidence for resolving tech debts [006]/[010];
  registry/apt/workflow evidence resolves [017].
- **Fixture topology:** primary endpoints 21914–21919 are unchanged. The PG 19 standby is
  `127.0.0.1:22919` with loopback-only listener/HBA. Host loopback cannot reach a container-loopback
  listener through ordinary Docker port publishing, so acceptance Go/PostgreSQL clients run in the
  fixture network namespace over the isolated bridge. Host networking is not a safe general substitute
  because the existing primary fixtures use wildcard listening and trust host HBA rules.
- **Coverage limits:** real nonzero subscription errors/conflicts, `mem_exceeded`, slot-sync skips,
  and promotion were not induced. Zero/NULL live fixtures and synthetic nonzero fixtures are not live
  fault coverage. Pause/resume and cleanup were exercised without promotion. Shared sanitizer/width
  debts [029]/[035] are extended to the new strings and late-arriving values, not fixed; [020]/[034]
  remain open.
- **Verification status:** `docs/features/archive/019-feat-replication-recovery-area/acceptance/runs/feature-r1/result.json`
  records complete PASS results for SC-1, SC-2, SC-3, SC-5, SC-6, SC-7, SC-8, and SC-10, with valid
  manifest and clean accepted source SHA `11baab4ceddc5d0a1fe9b660eeeb9d906016e719`. The archived QA
  report and manual logs preserve the final 40/40 result and owner-accepted Gate 3 evidence.

### [020] Contention area: `pg_locks` + `pg_blocking_pids()` + `pg_stat_lock` — one pass

- **Status:** planned — last, biggest, highest risk
- **Value:** highest of the troubleshooting half, and pgcenter's biggest **functional** gap for
  incident work. Today the activity screen shows `wait_etype=Lock` / `wait_event=transactionid` and
  stops there — *who* holds the lock requires `psql`. A lock storm behind one long transaction is a
  weekly-frequency incident class.
- **Scope:**
  - **Live snapshot sub-screen** (`c`), one row per **waiting** session: `pid`, `wait_age`,
    `blocker_pids`, `locktype`, `mode`, `relation`, `usename`, `datname`, `query`. A snapshot view
    like `activity` — no diff/`DiffIntvl` logic, which makes it cheaper than the 0.11.0 screens
    despite being the flagship.
  - **`pg_stat_lock` aggregates sub-screen** (PG 19), cumulative per-lock-type counters, reached by
    cycling `c` with `C`… — note `C` is taken (`show config`); settle the second key in the spec.
  - `NotRecordable: true` per the cross-cutting policy.
- **Why these are together — this is the sixth double-touch the regrouping removes:** `pg_stat_lock`
  (cumulative per-lock-type counters) and the live "who blocks whom" snapshot are **complementary,
  not duplicates**, and they belong in one hotkey group. Building the snapshot screen first and
  adding `pg_stat_lock` later would mean retrofitting cycle machinery onto `c` after the fact and
  re-deciding the screen's information architecture. One design, one pass.
- **Key complexity — a performance risk, not a plumbing risk.** `pg_blocking_pids()` is documented as
  unsuitable for monitoring dashboards: it takes locks on lock-manager partitions and degrades with
  session count. The design **must**:
  - filter `pg_locks` to `granted = false` **first** (normally 0–5 rows on a healthy cluster) and
    call `pg_blocking_pids()` **only** for those pids;
  - be a genuine no-op when nothing waits — empty screen, no function call at all.
  A "call it for every backend" query is an outage amplifier on a cluster already in trouble and must
  be rejected in the spec.
- **Product decisions for the spec:**
  - **Hotkey `c`** ("contention"). The mnemonic is weak — `l`/`L`/`k`/`K`/`A` are taken. Alternatives
    if disliked: `g`, `W`. Settle before implementation; it is user-visible.
  - Root-blocker ordering: sort so the session at the root of the wait chain is identifiable. Full
    recursive chain (tree) rendering is **out of scope** — `blocker_pids` as a list is the 90%
    answer; a tree needs a recursive CTE and a display model pgcenter does not have.
  - Show all `locktype`s, not just relation-level — `transactionid`/`tuple` waits are exactly the
    interesting ones.
- **Why last:** by this point every pattern it needs is established — the PG 19 branch style [012],
  colorization rules [014], the cycle/menu machinery [017]/[018]/[019].
- **Plumbing:** new view(s) under a `locks`/`contention` group, new `internal/query/locks.go`,
  multi-row snapshot view model shared with `activity`. `pg_blocking_pids()` exists since 9.6 — no
  version branching for the base query.

## Cross-cutting principles

**Do not make an incident worse.** Any query added here must be cheap on a cluster that is *already*
in trouble — precisely when these screens get opened. Concretely: [020]'s `pg_blocking_pids()`
gating, and no new unconditional per-tick privileged calls.

**Monochrome stays first-class.** [014] adds color as an enhancement, never a requirement:
`NO_COLOR` and `--no-color` produce exactly today's output.

**New-view column sets are settled against the live catalog**, not the release notes — for every
PG 19 view in [018], [019] and [020].

**record/report is decided per view by design risk** — see the cross-cutting policy above.

## Out of scope / backlog (post-0.12.0 candidates)

- **record/report retrofit for the four `NotRecordable` views** of this release —
  `autovacuum_scores`, `recovery`, `contention`, `subscription`. An explicitly planned 0.13.0
  feature, the [008] pattern applied once with the column designs settled. Contention has the real
  forensic value.
- **`pg_stat_progress_repack`** (new in PG 19) — the new `REPACK` command replaces `VACUUM FULL` and
  `CLUSTER`, and gets its own progress view. Surfaced during the [012] user-spec work; this roadmap was
  written before the view reached the catalog. **Nothing breaks without it:** `pg_stat_progress_cluster`
  is kept in PG 19 for backwards compatibility and translates a `REPACK` into one of the two older
  commands, so pgcenter's existing `progress_cluster` screen keeps working — verified in [012]'s
  verification pass. A dedicated screen is its own feature (hotkey, menu entry, record/report policy, the
  view-count test ripple), not a column addition. Candidate for 0.13.0.
- **`pg_stat_progress_data_checksums`** (new in PG 19) — progress of online checksum enabling. Same
  origin and same reasoning as above, but a weaker fit: this is cluster maintenance rather than
  statistics monitoring, so its place in pgcenter deserves its own discussion. Candidate for 0.13.0.
- **Recursive lock-wait chain (tree) rendering** — [020] ships `blocker_pids` as a list.
- **Full "who holds the xmin horizon" aggregate** across all four sources (backends, replication
  slots, prepared transactions, standby feedback). [013] covers the backend source only — the one on
  the activity screen; the complete answer is arguably its own small screen or verbose row.
  Deliberately deferred to keep [013] from ballooning.
- **`EXPLAIN ANALYZE` AIO statistics** (new `IO` option in PG 19) — pgcenter does not run EXPLAIN;
  noted so it is not mistaken for an oversight.
- **`pg_dsm_registry_allocations`** (new in PG 19) — shared-memory internals, not an ops screen.
- **Logging facility** (`--log-file`) — tech-debt register item [016] (`docs/tech-debt.md`, not this
  roadmap's [016]); still blocked on the same product decision, unchanged by this release.
- **Per-value threshold coloring / configurable color scheme** — explicitly rejected for [014].

## Finalization

- [x] PG 19 GA re-verification on stable packages and published digest-pinned image ([019], CI run 46253331370)
- [x] Update `.kimi-code/skills/project-knowledge/references/project.md` (PG 19 GA, new replication/recovery screens and recordability)
- [x] Update `features-catalog.md` per feature
- [x] Update `docs/decisions-log.md` during finalization; tech debt [006]/[010]/[017] are resolved by [019]'s saved evidence
- [ ] Update the built-in help screen (`top/help.go`) — new hotkeys (`c`, `Space`) and the `w`/`W`,
      `t`/`T`, `o`/`O` cycles
- [ ] Version bump — git-tag-driven via ldflags; no CHANGELOG (GoReleaser generates release notes)
- [ ] Release per `deployment.md` (tag on master → push to `release`)
