---
status: in_progress
depends_on: []
wave: 1
model_tier: standard
covers: [US-1, US-2, AC-1, AC-2, AC-3, AC-4, AC-5]
acceptance_scenarios: [SC-1, SC-6, SC-7]
skills: [code-writing]
verify: exact PG14–19 selector/live tests and two-sample delta behavior
reviewers: [dev-code-reviewer]
---

# Task 01: Extend PG19 replication slots without changing legacy layouts

## Outcome

`replslots` retains its exact PG 14–18 query/layout and gains the approved 19-column PG 19 layout with ten delta counters and three trailing snapshot fields through the existing registered screen and `Configure` path. Real primary tests prove field order, zero/NULL behavior, and retained-WAL ordering; standby execution is completed by the standby task.

## What to do

Implement Decisions 1 and 6's producer side in `internal/query/replication_slots.go`. Preserve the existing constant and legacy selector result byte-for-byte; add the PG 19 query/branch with both counters coalesced, second-truncated skip age, reason from `pg_replication_slots`, and trailing stats age. Add discriminating unit and live tests, including the named `TestAcceptanceReplicationSlots` used by the frozen SC-1 harness.

## Behaviors to Test

- PG 14/18 → exact legacy 15 fields and `{6,13}`; PG 19 → exact 19 fields and `{6,15}`.
- Physical/logical slot samples → ten numeric deltas, zero-filled physical counters, and unchanged snapshot NULLs.
- Two samples with changed row order → identity remains `slot_name`; retained WAL stays descending.
- Source mutations that remove either new coalesce, use `ss` for skip reason, or widen legacy diff → named tests fail.

## Acceptance Criteria

- [ ] AC-1–AC-4 pass as exact behavioral assertions, not count-only checks.
- [ ] Primary-side AC-5 sort is proven; standby retained WAL remains explicitly assigned to the standby infrastructure task.
- [ ] `TestAcceptanceReplicationSlots` runs without SKIP on every available PG 14–19 fixture and emits verbose evidence consumable by SC-1.

## Context

**Feature artifacts:**
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-tech-spec.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decomposition.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decisions.md`

**Project knowledge:**
- `.kimi-code/skills/project-knowledge/references/architecture.md`
- `.kimi-code/skills/project-knowledge/references/patterns.md`

**Starting points (verified, not restrictive):**
- `internal/query/replication_slots.go` — current 15-column hybrid query and selector.
- `internal/query/replication_slots_test.go` — existing selector and real slot tests.
- `internal/stat/postgres.go` — contiguous diff interval and row identity behavior.

## Verification Steps

- `go test -race -v ./internal/query -run '^(Test_SelectStatReplicationSlotsQuery|Test_StatReplicationSlotsQueries|TestAcceptanceReplicationSlots)$' -count=1` → all named tests RUN/PASS on the real PG 14–19 environment, with no acceptance SKIP.
- Mutation-check the legacy interval, PG 19 field order/coalesce, and skip-reason source → corresponding assertion reddens after a compiling run.

## Notes

Do not add report replay logic, registry/navigation changes, real memory-exceeded or slotsync event induction, or standby setup here. Zero/NULL fixtures are not nonzero-event coverage.

## Reviewers

- **dev-code-reviewer** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-01-dev-code-reviewer-round{R}.json`
