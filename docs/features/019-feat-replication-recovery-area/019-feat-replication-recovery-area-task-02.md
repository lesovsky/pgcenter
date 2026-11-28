---
status: in_progress
depends_on: []
wave: 1
model_tier: standard
covers: [US-3, US-6, AC-6, AC-7, AC-8, AC-9, AC-10, AC-11, AC-12, AC-23, AC-24]
acceptance_scenarios: [SC-2, SC-5]
skills: [code-writing]
verify: vertical subscription query/registry/sort/record tests and live catalog behavior
reviewers: [dev-code-reviewer]
---

# Task 02: Deliver the live-only subscription screen

## Outcome

The registered subscription screen is configurable and observable through the existing view-switch/collector path. It returns exact PG 15–17, PG 18, and PG 19 layouts, computes deltas by stable `subid`, orders apply errors then subname deterministically, and is deliberately excluded from recording before version filtering.

## What to do

Implement Decisions 2, 3, and 7's subscription half in new `internal/query/subscription.go`, `internal/view/view.go`, `internal/stat/postgres.go`, and existing tests. Use subname first/subid second, exact catalog aliases, all counters, and SQL initial apply-DESC/subname-ASC order. Add the opt-in secondary comparator only for subscription; existing views retain single-key behavior. Register minimum PG 15, non-nil maps, caption, and `NotRecordable`. Add `TestAcceptanceSubscriptionStats` and `TestAcceptanceSubscriptionSortFilter` for SC-2, with guarded publisher-independent fixtures and direct configured-screen observation.

## Behaviors to Test

- PG 15/16/17 → five fields/`{2,3}`; PG 18 → twelve/`{2,10}`; PG 19 → fourteen/`{2,12}`; PG 14 gate refuses the view.
- PG 19 sources include sync-table rename, sequence errors, and `confl_update_deleted`; PG 15–18 use `sync_error_count`.
- Two zero-activity `connect=false, slot_name=NONE` subscriptions remain visible; stats age is trailing and NULL stays empty.
- Rename retains OID/history; ordinary role without `pg_monitor` executes on every PG 15–19 primary.
- `zeta 90→100` and `alpha 45→55` in reverse-lexical input order → equal delta 10 orders alpha first; unequal/raw frames also obey the contract.
- Recording names subscription as live-only before version filtering, makes no query attempt/tar entry, and retains replslots.

## Acceptance Criteria

- [ ] AC-6–AC-12 pass, including direct configured-screen collection and deterministic raw/delta ordering.
- [ ] Subscription halves of AC-23–AC-24 pass by exact membership/output/tar assertions; no new report surface.
- [ ] Removing the PG 18 branch, disabling the secondary comparator, or keying `UniqueKey` by subname reddens the intended assertion after a compiling run.
- [ ] Cleanup drops only feature-owned subscriptions and never needs a publisher connection or remote slot.

## Context

**Feature artifacts:**
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-tech-spec.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decomposition.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decisions.md`

**Project knowledge:**
- `.kimi-code/skills/project-knowledge/references/architecture.md`
- `.kimi-code/skills/project-knowledge/references/patterns.md`

**Starting points (verified, not restrictive):**
- `internal/query/replication_slots.go` — selector/layout convention.
- `internal/view/view.go`, `internal/stat/postgres.go` — registry/configuration and stable comparator.
- `record/record.go` and tests — pre-version NotRecordable filtering.
- `internal/postgres/testing.go` — primary endpoints and role helper.

## Verification Steps

- `go test -race -v ./internal/query -run '^(Test_SelectStatSubscriptionStatsQuery|TestAcceptanceSubscriptionStats)$' -count=1` → verbose output contains RUN/PASS for both exact top-level names and no acceptance SKIP.
- `go test -race -v ./internal/stat -run '^TestAcceptanceSubscriptionSortFilter$' -count=1` → one named non-skipped PASS using the discriminating tie fixture.
- `go test -race ./internal/view ./internal/stat ./record -count=1` → registry (intermediate total 30), configuration, existing-sort regressions, and recording tests pass.
- PG 18/source-map, secondary-key, and subname-identity mutations → intended named assertions redden.

## Notes

Do not induce real apply/sync errors/conflicts or add navigation/help here. SC-2's final fresh-binary scripted `/` observation runs only after the navigation task and is not this task's completion gate.

## Reviewers

- **dev-code-reviewer** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-02-dev-code-reviewer-round{R}.json`
