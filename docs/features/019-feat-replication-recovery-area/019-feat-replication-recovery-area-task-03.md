---
status: in_progress
depends_on: [02]
wave: 2
model_tier: standard
covers: [US-4, US-6, AC-13, AC-14, AC-15, AC-16, AC-23, AC-24]
acceptance_scenarios: [SC-3, SC-5, SC-10]
skills: [code-writing]
verify: vertical recovery query/registry/render/record tests and primary visibility
reviewers: [dev-code-reviewer]
---

# Task 03: Deliver the live-only recovery screen

## Outcome

The registered recovery screen is configurable and observable through the existing view-switch/collector path on PG 19. It returns ten no-diff snapshot fields, preserves primary/unprivileged empty visibility, renders deterministic NULL/boolean fixtures correctly, and is deliberately excluded from recording.

## What to do

Implement Decision 4 and Decision 7's recovery half in new `internal/query/recovery.go`, `internal/view/view.go`, and focused tests. Preserve nullable LSN/TI/age without coalesce, cast promote state to text, use literal `Recovery`, minimum PG 19, exact `View.Msg`, and `NotRecordable`. Add `TestAcceptanceRecoveryQuery` under `internal/query` and `TestAcceptanceRecoveryRender` under `top`, the latter using the frozen `ACC019_RECOVERY_FIXTURE` and existing `io.Writer` render core. Extend recording/registry tests to final total 31 and both new exclusions.

## Behaviors to Test

- Ten exact ordered fields/`{0,0}` and direct configured-screen collection; no recovery field enters delta parsing.
- PG 19 primary → zero rows without SQL error; no new capability probe or persistent empty state.
- Each nullable field in turn and all together → empty cells; both booleans → exact `true`/`false`; pause strings pass through.
- PG 14 and PG 19 recording → sorted named INFO for subscription and recovery before version filtering, no query attempts/tar entries, replslots retained.
- Nonzero recovery diff mutation → NULL-preservation assertion reddens.

## Acceptance Criteria

- [ ] AC-13 query/registry/no-diff contract passes; privileged standby and pause/resume remain the standby task.
- [ ] AC-14 deterministic real-renderer matrix and primary half of AC-15 pass.
- [ ] Exact recovery caption registration supports AC-16; final hotkey/menu emission belongs to navigation.
- [ ] AC-23–AC-24 pass for both live-only views with no recorder/report format change.
- [ ] `TestAcceptanceRecoveryRender` emits explicit non-skipped RUN/PASS for the validated SC-10 fixture.

## Context

**Feature artifacts:**
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-tech-spec.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decomposition.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decisions.md`

**Project knowledge:**
- `.kimi-code/skills/project-knowledge/references/architecture.md`
- `.kimi-code/skills/project-knowledge/references/patterns.md`

**Starting points (verified, not restrictive):**
- `internal/query/archiver.go` — single-row literal/no-diff pattern.
- `internal/view/view.go`, `record/record.go` — Task 02 registry and filtering path.
- `top/stat.go`, `top/stat_test.go` — existing `io.Writer` rendering seam.

## Verification Steps

- `go test -race -v ./internal/query -run '^(Test_SelectStatRecoveryQuery|TestAcceptanceRecoveryQuery)$' -count=1` → verbose output contains RUN/PASS for both exact top-level names on PG 19 primary, no acceptance SKIP.
- `ACC019_RECOVERY_FIXTURE=<validated-fixture> go test -race -v ./top -run '^TestAcceptanceRecoveryRender$' -count=1` → one named non-skipped PASS covering every/all NULL and both booleans.
- `go test -race ./internal/view ./record -count=1` → final registry totals, captions, and both recording exclusions pass.
- Nonzero-diff mutation → intended NULL assertion fails after a compiling run.

## Notes

Do not add navigation, capability probing, persistent empty state, promotion, or standby role creation. Standby roles are provisioned on the primary by the standby task.

## Reviewers

- **dev-code-reviewer** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-03-dev-code-reviewer-round{R}.json`
