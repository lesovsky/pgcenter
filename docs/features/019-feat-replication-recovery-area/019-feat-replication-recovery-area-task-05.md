---
status: in_progress
depends_on: [02, 03]
wave: 3
model_tier: standard
covers: [US-6, AC-16, AC-18, AC-19, AC-20, AC-21, AC-22, AC-37]
acceptance_scenarios: [SC-2, SC-4]
skills: [code-writing]
verify: cycle/menu/keybinding/help/filter unit tests and non-final incremental terminal checks
reviewers: [dev-code-reviewer]
---

# Task 05: Add version-aware replication navigation and help

## Outcome

`o` follows the approved version matrix, `O` shows three choices with visible disabled reasons, disabled selection has no side effects, and every successful hotkey/menu path emits one selected-view caption. Built-in help matches actual bindings, and the generic `/` filter works on subscription rows.

## What to do

Implement Decision 5 in `top/config_view.go`, `top/menu.go`, `top/keybindings.go`, and `top/help.go`, following tables/WAL patterns. Keep dispatch/report/tar group name `replslots`. Use `app.postgresProps.VersionNum` for navigation and synchronized query options for menu construction where applicable. Emit the registered recovery `View.Msg` through the shared switch path.

## Behaviors to Test

- Unrelated screen → replslots; PG 14 remains; PG 15–18 alternates subscription; PG 19 additionally cycles recovery.
- Menu suffixes/availability match every version; disabled selection leaves current view and pause unchanged and sends nothing on `viewCh`.
- Successful `o`/`O` paths → one caption each, including exact recovery visibility text; no generic unsupported error.
- `keybindingsList` proves `o`/`O`; help matches. Generic `/` filtering leaves only matching subname rows without suppressing all zero-activity rows.

## Acceptance Criteria

- [ ] AC-16 and AC-18–AC-22 pass unit tests.
- [ ] Product behavior needed by scripted SC-2 `/` filtering and manual SC-4 is implemented; final verdicts remain acceptance-owned and are not task gates.
- [ ] Incremental fresh-binary terminal checks may be recorded, but do not replace final post-task SC-2/SC-4 execution.

## Context

**Feature artifacts:**
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-tech-spec.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decomposition.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decisions.md`

**Project knowledge:**
- `.kimi-code/skills/project-knowledge/references/architecture.md`
- `.kimi-code/skills/project-knowledge/references/patterns.md`

**Starting points (verified, not restrictive):**
- `top/config_view.go` — version-aware tables cycle and shared switch handler.
- `top/menu.go` — visible disabled item/refusal pattern.
- `top/keybindings.go`, `top/help.go` and tests — binding/help assertions.

## Verification Steps

- `go test -race ./top -count=1` → navigation/menu/caption/binding/help/filter tests pass.
- Fresh `make build` plus optional incremental deterministic tmux checks → observed paths behave; clean sessions/processes and sanitize minimized evidence.
- Mutating disabled selection to send a view or adding a duplicate caption write → named tests redden.

## Notes

No capability probe, persistent empty-state renderer, sibling-cycle debt fix, or record/report flag. Final scripted SC-2 and manual SC-4 are executed by the acceptance owner after this task completes.

## Reviewers

- **dev-code-reviewer** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-05-dev-code-reviewer-round{R}.json`
