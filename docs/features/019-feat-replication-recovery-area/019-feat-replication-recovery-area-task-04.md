---
status: in_progress
depends_on: [01]
wave: 2
model_tier: strong
covers: [US-5, AC-25, AC-26, AC-27, AC-28, AC-29, AC-30, AC-37]
acceptance_scenarios: [SC-6]
skills: [code-writing]
verify: old/new/bidirectional replay, sort re-resolution, controlled rejection, describe
reviewers: [dev-code-reviewer, dev-security-auditor]
---

# Task 04: Preserve legacy and mixed replslots archive replay

## Outcome

`report -L` safely replays old PG 14–18, old-only PG 19, new-only PG 19, and same-version mixed layouts in both directions. Every boundary resets baseline/rendering/sort state, requested columns resolve by name, and unsupported dimensions/version-layout combinations fail before consumers.

## What to do

Implement Decision 6 in `report/report.go` and update `report/describe.go`. Validate exact ordered legacy/new lists and declared dimensions before baseline/diff/alignment; permit new 19-name layout only on recorded PG 19+. Apply legacy override on first and changed samples. Re-resolve `-o` after each boundary, with seed retained-WAL fallback only when the requested name disappears. Add synthetic archives/goldens and controlled-rejection tests; no general [020] fix.

## Behaviors to Test

- Old-only PG 19 → legacy 15/`{6,13}`; new-only PG 19 → 19/`{6,15}` and ten distinct nonzero deltas.
- Both mixed directions → first new-layout sample baseline only, second diffs; headers/widths reset.
- `-o mem_exceeded`, `skip_reason`, `stats_age` in both directions → name-stable sort/fallback and stats_age index 14↔18 correctness with two post-boundary samples.
- Near-miss lists, inflated/understated Ncols, PG 14/PG 18 new-19 metadata → controlled error before report rows, no panic/hang.
- `report -d -L` → all four new fields and delta/snapshot semantics; no live-only describe entries.

## Acceptance Criteria

- [ ] AC-25–AC-30 pass with discriminating values and actual row-order assertions.
- [ ] Removing legacy override, dimension/version guard, layout reset, or name re-resolution reddens a named compiling test.
- [ ] Existing report exit-code debt [034] is not fixed incidentally or misclassified by output assertions.

## Context

**Feature artifacts:**
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-tech-spec.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decomposition.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decisions.md`

**Project knowledge:**
- `.kimi-code/skills/project-knowledge/references/architecture.md`
- `.kimi-code/skills/project-knowledge/references/patterns.md`

**Starting points (verified, not restrictive):**
- `report/report.go` — existing version/column-list boundary and replay state.
- `report/describe.go` — current replslots descriptions.
- `report/report_record_replslots_test.go` — synthetic replay/golden precedent.

## Verification Steps

- `go test -race ./report ./cmd/report -count=1` → full replay/describe matrix passes.
- Each guard/reset/sort mutation → intended assertion fails; invalid archives terminate without panic or hang.
- Final frozen SC-6 remains acceptance-owned and is not a task-completion prerequisite.

## Notes

Only exact valid pre-feature PG 19 layout is guaranteed. Do not normalize malformed dimensions, change shared diff/alignment code, or claim [020] resolved.

## Reviewers

- **dev-code-reviewer** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-04-dev-code-reviewer-round{R}.json`
- **dev-security-auditor** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-04-dev-security-auditor-round{R}.json`
