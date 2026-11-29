---
status: in_progress
depends_on: [04, 05, 06]
wave: 4
model_tier: strong
covers: [AC-34, AC-35, AC-36, AC-38]
acceptance_scenarios: [SC-7, SC-8]
skills: [code-writing]
verify: maintainer-published digest, workflow pins, full CI and same-run Docker smoke evidence
reviewers: [dev-code-reviewer, dev-security-auditor]
---

# Task 07: Bind workflows to the published image and prove the full CI gate

## Outcome

Both workflows use the identical maintainer-approved `0.0.12@sha256:...` image, the exact verbose standby step and host Docker build/smoke job are present, release depends on both jobs, and saved CI evidence proves every required gate on that digest.

## What to do

Complete Decision 9 in both workflow files. Prepare publication title, description, target branch, and exact commands, then stop for explicit maintainer confirmation before any push/publication. After the maintainer supplies tag/digest, pin both test containers and add same-run host `docker build --tag pgcenter:ci-smoke .` plus `docker run --rm pgcenter:ci-smoke pgcenter --version`. Save minimized machine-checkable registry/apt/CI evidence for SC-7/SC-8; never substitute local image or mutable tag.

## Behaviors to Test

- Workflow test images are identical tag@digest references; approved image evidence has no `pgdg-testing` source.
- Separate CI step uses the exact anchored four-test filter and saved log has RUN/PASS/no-SKIP for each name.
- Full run contains race tests on PG 14–19, lint, vuln, build, existing E2E, targeted standby tests, and host Docker build/`--version` smoke.
- Release `needs` includes test and Docker smoke; umbrella green without named evidence is rejected.

## Acceptance Criteria

- [ ] AC-34 has a saved CI run URL/log with all four explicit PASS results.
- [ ] AC-35 has maintainer-confirmed registry digest and stable install/apt evidence; local-only evidence cannot complete the task.
- [ ] AC-36 full quality/E2E/Docker gate is green on the exact pinned digest and release dependency is verified.
- [ ] No push, publication, merge, deployment, or release occurs without separate explicit owner confirmation.

## Context

**Feature artifacts:**
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-tech-spec.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decomposition.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decisions.md`

**Project knowledge:**
- `.kimi-code/skills/project-knowledge/references/deployment.md`
- `.kimi-code/skills/project-knowledge/references/patterns.md`

**Starting points (verified, not restrictive):**
- `.github/workflows/default.yml`, `.github/workflows/release.yml` — current 0.0.11 jobs/release dependency.
- `Dockerfile` — production build and explicit `pgcenter --version` argument.
- `docs/tech-debt.md` — [006]/[010]/[017] evidence gates; closure is Task 08.

## Verification Steps

- Present publication commands and request explicit confirmation; record supplied tag/digest without logging credentials.
- Validate both workflow pins, exact targeted step, host Docker job, and release `needs` statically.
- Run/observe CI only through explicitly approved outward action; save run URL, digest binding, named outcomes, and sanitized logs.
- `docker build --tag pgcenter:ci-smoke . && docker run --rm pgcenter:ci-smoke pgcenter --version` → supplementary local smoke passes; same-run CI job remains mandatory.

## Notes

This task is blocked until maintainer publication and CI evidence exist. Workflow edits alone cannot complete it. Every outward-facing operation needs its own confirmation.

## Reviewers

- **dev-code-reviewer** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-07-dev-code-reviewer-round{R}.json`
- **dev-security-auditor** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-07-dev-security-auditor-round{R}.json`
