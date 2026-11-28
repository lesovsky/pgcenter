---
status: in_progress
depends_on: [01, 03]
wave: 3
model_tier: strong
covers: [AC-5, AC-17, AC-31, AC-32, AC-33, AC-34, AC-35]
acceptance_scenarios: [SC-1, SC-3, SC-7, SC-8]
skills: [code-writing]
verify: locally built GA-based image, four named standby tests, readiness and cleanup
reviewers: [dev-code-reviewer, dev-security-auditor]
---

# Task 06: Build the GA-based PG19 standby fixture and named tests

## Outcome

The test environment gains a loopback-only PG 19 standby at 22919 without changing six primary endpoints; PG 19 packages move to stable PGDG and image metadata becomes 0.0.12. Exactly four named tests prove readiness, recovery/pause, retained WAL, and verbose aggregates with owned cleanup.

## What to do

Implement Decisions 8 and 9's pre-publication side in `internal/postgres/testing.go`, `testing/prepare-test-environment.sh`, `testing/Dockerfile`, and dedicated `internal/query/standby_test.go`. Provision NOLOGIN monitor/plain roles on primary before base backup. Use same-major `pg_basebackup -R`, fail-closed recovery/received-LSN polling, loopback-only listener/HBA, and separate port/log configuration. Remove beta source. Do not push the image or pin workflows here.

## Behaviors to Test

- `TestStandbyFixtureReady` → recovery identity and non-NULL received LSN; primary endpoints unchanged.
- `TestPgStatRecoveryStandby` → monitor one row, primary/plain empty, bounded not-paused→paused→not-paused, final resumed verification.
- `TestReplicationSlotsStandby` → owned per-run physical slot, non-NULL restart LSN, recovery-aware replslots scan, owned drop.
- `TestOverviewReplicationStandby` → both recovery-aware aggregates execute/scan; empty aggregates valid.
- Initial pause precondition, advisory serialization, RESET ROLE, independent cleanup, collision refusal, and no promotion.

## Acceptance Criteria

- [ ] AC-31–AC-33 pass on a locally built 0.0.12 candidate with no defensive SKIP.
- [ ] AC-5 standby retained WAL and AC-17 pause/resume pass with final cleanup verified.
- [ ] AC-34 test names/local verbose RUN/PASS exist; CI evidence remains the next task.
- [ ] Stable package/label changes prepare AC-35 without claiming publication, digest, debt closure, or CI completion.

## Context

**Feature artifacts:**
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-tech-spec.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decomposition.md`
- `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-decisions.md`

**Project knowledge:**
- `.kimi-code/skills/project-knowledge/references/architecture.md`
- `.kimi-code/skills/project-knowledge/references/patterns.md`
- `.kimi-code/skills/project-knowledge/references/deployment.md`

**Starting points (verified, not restrictive):**
- `internal/postgres/testing.go` — fixed primary endpoint map.
- `testing/prepare-test-environment.sh`, `testing/Dockerfile`, `testing/fixtures.sql` — current setup/beta source.
- `internal/query/overview.go` — recovery-aware verbose aggregates.

## Verification Steps

- `docker build -t pgcenter-testing:0.0.12-candidate testing/` → local build succeeds with stable PG 19/no beta source; no push.
- Start candidate and run `go test -race -v ./internal/query -run '^(TestStandbyFixtureReady|TestPgStatRecoveryStandby|TestReplicationSlotsStandby|TestOverviewReplicationStandby)$' -count=1` → four named RUN/PASS, no SKIP.
- Inspect listener/HBA and post-test state → loopback-only, resumed, owned slot removed, primary endpoints intact.
- Timeout/failure cleanup controls → no owned pause/slot survives; unowned state is never pre-dropped.

## Notes

Local candidate evidence is not AC-34/35/36 acceptance. Publication requires separate explicit maintainer confirmation and supplied registry digest. No promotion or unowned standby mutation.

## Reviewers

- **dev-code-reviewer** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-06-dev-code-reviewer-round{R}.json`
- **dev-security-auditor** → `docs/features/019-feat-replication-recovery-area/019-feat-replication-recovery-area-task-06-dev-security-auditor-round{R}.json`
