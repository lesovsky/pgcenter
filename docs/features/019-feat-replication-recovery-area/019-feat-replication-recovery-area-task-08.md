---
status: in_progress
depends_on: [07]
wave: 5
model_tier: standard
covers: [AC-37, AC-38, AC-39, AC-40]
acceptance_scenarios: [SC-9]
skills: [documentation-writing]
verify: documentation/debt consistency against implemented behavior and saved evidence
reviewers: [dev-code-reviewer]
---

# Task 08: Reconcile documentation, roadmap, and evidence-gated debts

## Outcome

User/developer documentation matches implemented layouts, navigation, recordability, GA image, standby endpoint, and CI evidence. Debt closures cite actual artifacts, inherited limitations remain explicit, and the task supplies the final documents for subsequent manual SC-9 review.

## What to do

Update `docs/features-catalog.md`, `doc/release-notes/v0.12.0.md`, `docs/roadmap-0.12.0.md`, relevant Project Knowledge references, `doc/development.md`, and decisions/debt registers according to Decision 10 and AC-37–AC-40. Move [006]/[010] to Resolved only with Task 07 named CI evidence; close [017] only with registry/stable-package/workflow evidence. Extend [029]/[035] without changing shared code.

## Behaviors to Test

- Documentation states PG 15–17/PG 18/PG 19 subscription layouts, PG 19 replslots/recovery, navigation, and live-only exclusions.
- GA is fact; actual 0.0.12 tag/digest and 22919 standby replace stale beta/future language only after evidence exists.
- Docs explicitly state that real nonzero subscription errors/conflicts, mem_exceeded, slotsync skips, and promotion were not induced.
- Delta-only one-interval visibility and inherited sanitizer/late-width debts remain honest.

## Acceptance Criteria

- [ ] AC-37–AC-38 documentation matches observed behavior and published infrastructure.
- [ ] AC-39 extends only [029]/[035]; [020] and shared renderer/sanitizer behavior remain unchanged.
- [ ] AC-40 limitations appear in release/final documentation without zero/NULL fixture overclaims.
- [ ] Documentation/evidence consistency checks complete; final SC-9 verdict is recorded afterward by the acceptance owner, not required to finish this task.

## Context

**Feature artifacts:**
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-tech-spec.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decomposition.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decisions.md`

**Project knowledge:**
- `.kimi-code/skills/project-knowledge/references/project.md`
- `.kimi-code/skills/project-knowledge/references/architecture.md`
- `.kimi-code/skills/project-knowledge/references/patterns.md`
- `.kimi-code/skills/project-knowledge/references/deployment.md`

**Starting points (verified, not restrictive):**
- `docs/tech-debt.md` — active evidence gates/inherited debt text.
- `docs/roadmap-0.12.0.md`, `docs/features-catalog.md`, `doc/release-notes/v0.12.0.md` — final content surfaces.
- Task 07 saved registry/CI evidence — required before debt closure.

## Verification Steps

- Compare every edited claim with implemented code and saved artifacts.
- `git diff --check` and documentation/link consistency checks → clean.
- Confirm no code/harness file changed and no unsupported debt closed.

## Notes

Do not rewrite historical archives or hide deferred limitations. Built-in help and describe text belong to Tasks 05/04; this task verifies rather than duplicates them. Final manual SC-9 occurs only after this task is complete.

## Reviewers

- **dev-code-reviewer** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-08-dev-code-reviewer-round{R}.json`
