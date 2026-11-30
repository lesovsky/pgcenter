---
created: 2026-11-28
status: approved
---

# Decomposition: Replication and recovery area — one pass

## Dependency DAG and Waves

Task 01 extends the already registered replslots screen through its existing `Configure` path. Task 02 delivers subscription as a vertical live screen: query, registry/configuration, identity/sort behavior, and recording exclusion. Task 03 then delivers recovery through the same vertical path; serialization avoids shared registry/recorder conflicts. Replay and navigation/standby work follow in disjoint file areas. Task 07 binds the completed implementation to maintainer-published image evidence, and Task 08 reconciles documentation after that evidence exists.

```text
01 ───────────────┬─> 04 ─┐
01, 03 ───────────┴─> 06 ─┤
02 ─> 03 ───────────┬─> 05 ─┼─> 07 ─> 08
01, 02, 03 ─────────┘       │
01, 03, 06 ─────────────────┘
```

| Wave | Tasks | Depends on prior waves | Integration verification |
|------|-------|------------------------|--------------------------|
| 1 | 01, 02 | None | Existing-screen replslots extension; complete subscription query/registry/sort/record outcome; disjoint ownership |
| 2 | 03, 04 | 01, 02 | Complete recovery query/registry/render/record outcome in 03; full replay matrix in 04; disjoint ownership |
| 3 | 05, 06 | 01–04 as specified | TUI navigation tests in 05; local GA-image named standby PASS/cleanup in 06; disjoint ownership |
| 4 | 07 | 04–06 | Maintainer-approved registry digest, identical workflow pins, full CI and same-run Docker smoke evidence |
| 5 | 08 | 07 | Documentation/debt evidence consistency; final manual SC-9 occurs after task completion |

A wave schedules independent work, not separate product increments. Task 07 is externally gated: local image construction, assumed publication, a mutable tag, or a green umbrella CI job cannot complete it. Final SC-4 and SC-9 verdicts belong to the acceptance owner after their implementing tasks finish; they are not circular task-completion gates.

## Task Model and Review Policy

| Task | Model tier | Reason | Reviewers |
|------|------------|--------|-----------|
| 01 | standard | Established selector in an existing registered screen | dev-code-reviewer |
| 02 | standard | Fully specified vertical subscription screen and opt-in comparator | dev-code-reviewer |
| 03 | standard | Fully specified vertical recovery snapshot and deterministic renderer | dev-code-reviewer |
| 04 | strong | Stateful legacy replay and controlled rejection of unsafe dimensions | dev-code-reviewer, dev-security-auditor |
| 05 | standard | Established cycle/menu pattern and single-message paths | dev-code-reviewer |
| 06 | strong | Real standby mutation ownership, cleanup, readiness, and image networking | dev-code-reviewer, dev-security-auditor |
| 07 | strong | Registry/digest binding, release dependency, and operational evidence | dev-code-reviewer, dev-security-auditor |
| 08 | standard | Documentation-only reconciliation against observed behavior | dev-code-reviewer |

All code tasks use `code-writing`; Task 08 uses `documentation-writing`. Mutation checks are mandatory where the tech-spec names them. Requested tiers are planning metadata; no model aliases are exposed, so execution uses inherited-model mode without claiming dynamic routing.

## Acceptance Execution Map

A scenario becomes feature-eligible only when every mapped task is complete. Task completion never depends on a future whole-feature acceptance result. This decomposition phase owns harness creation/freeze; `freeze-qa` owns the fresh post-implementation run and final manual verdicts.

| SC | Required tasks | Earliest eligible wave | Provider/fixture conformance |
|----|----------------|------------------------|------------------------------|
| SC-1 | 01, 06 | 4 | Real PG 14–19 primaries, named non-skipped replslots acceptance test, and real PG 19 standby retained-WAL test |
| SC-2 | 02, 05 | 4 | Publisher-independent subscriptions, stable OID/rename and ordinary role; synthetic equal-delta tie; fresh-binary deterministic scripted tmux `/` filtering |
| SC-3 | 03, 06 | 4 | PG 19 primary plus monitor/plain-role standby, bounded pause/resume, independent final resumed-state check |
| SC-4 (manual) | 02, 03, 05 | 4 | Fresh build, deterministic 190×52 tmux and narrow pass on PG 14/15/18/19; `master` A/B for regression classification |
| SC-5 | 02, 03 | 3 | Real record CLI on PG 14 and PG 19; sanitized INFO, tar membership, successful retained-view recording |
| SC-6 | 01, 04 | 3 | Independently validated old/new/mixed archives, two samples per layout, all requested sorts and invalid controls |
| SC-7 | 01, 03, 06, 07 | 5 | Published GA-based 0.0.12 image, exact four-test verbose CI log with RUN/PASS/no-SKIP, cleanup |
| SC-8 | Base: none; feature: 06, 07 | Base and 5 | Base 0.0.11 full quality/E2E/Docker regression; feature registry digest, stable apt evidence, full CI and same-run Docker job |
| SC-9 (manual) | 08 | 6 | Final documents, release notes, roadmap, Project Knowledge, debt register, and saved evidence |
| SC-10 | 03 | 3 | Deterministic recovery PGresult fixture with every/all NULL and both booleans through the real render core |

There is no network provider, provider DTO, public UUID, or asynchronous provider operation. Production CLI and PostgreSQL protocol conformance are exercised directly; no reference-provider substitute is needed.

### Harness and Execution Ownership

- This phase creates and freezes `acceptance/scenarios/SC-{1,2,3,5,6,7,8,10}.sh`, shared libraries/fixtures, and `acceptance/scenario-manifest.sha256` before Task 01. Product tasks do not edit the frozen harness.
- The final base run uses `${KIMI_CODE_HOME}/skills/freeze-qa/scripts/run-acceptance.sh` with label `base`, a clean tree, and a valid manifest. Seven new scenarios must fail only at their approved checkpoints; SC-8 must pass its complete pre-feature regression contract.
- After all five waves, `freeze-qa` runs the frozen harness with `feature-r1 1200` and requires `0/pass/complete` for every scripted scenario. SC-2 includes deterministic scripted terminal filtering; only SC-4 and SC-9 are manual. SC-7/SC-8 require maintainer-supplied registry and CI evidence; local SKIP is never acceptance.
- Final manual SC-4 is executed after Task 05, and final SC-9 after Task 08, by the acceptance owner. Raw archives and terminal transcripts stay in restrictive temporary storage and are deleted after minimized sanitized evidence is retained.

## Requirement Coverage

| Requirements | Owning tasks |
|--------------|--------------|
| US-1, US-2 | 01, 04, 06 |
| US-3 | 02, 05 |
| US-4 | 03, 05, 06 |
| US-5 | 01, 04 |
| US-6 | 02, 03, 05 |
| AC-1–AC-4 | 01 |
| AC-5 | 01, 06, 07 |
| AC-6–AC-12 | 02; navigation/filter evidence 05 |
| AC-13–AC-15, AC-17 | 03, 06 |
| AC-16, AC-18–AC-22 | 03, 05 |
| AC-23–AC-24 | 02, 03 |
| AC-25–AC-30 | 01, 04 |
| AC-31–AC-33 | 06 |
| AC-34–AC-36 | 06, 07 |
| AC-37 | 05, 04, 08 |
| AC-38 | 07, 08 |
| AC-39–AC-40 | 08 |

## Freeze Readiness Plan

- **Real schema and fixtures:** base runs use `lesovsky/pgcenter-testing:0.0.11` with bounded readiness. Slot/subscription positive controls execute against actual supported catalogs. Recovery/standby absence on the old image is classified only after PG 19 primary and fixture controls pass.
- **Archive controls:** every synthetic archive is reopened and checked for exact members, PGresult shape, row widths, timestamps, and discriminating values. Legacy PG 14/PG 19 replay remains readable before SC-6 emits its checkpoint.
- **Production-client controls:** scenarios build the real `./cmd` binary or invoke named tests through production query/stat/render paths. Required filters must show every RUN/PASS name; compilation, no FAIL lines, and SKIP are not passes. SC-2 feature mode uses a fresh binary and deterministic scripted terminal controls for `/` filtering.
- **Base regression:** SC-8 executes race-enabled tests, lint, vulnerability check, build, existing E2E, and production Docker build/`--version` smoke on archived base source. Feature mode requires approved digest and saved full-CI evidence without weakening checks.
- **Expected checkpoints:** `pg19_replslots_extensions_missing`, `subscription_screen_unavailable`, `recovery_screen_and_standby_unavailable`, `new_live_only_exclusions_missing`, `pg19_new_layout_and_requested_new_sort_missing`, `standby_fixture_and_named_tests_missing`, and `recovery_fixture_renderer_unavailable`.
- **Evidence integrity:** all harness inputs are SHA-256 manifested; published logs are minimized and sanitized. Independent `dev-acceptance-reviewer` approval and `readiness.json` precede `freeze.json`.
- **External gate:** no agent publishes `0.0.12`, pushes a branch, or claims CI evidence without explicit maintainer action/confirmation. Missing registry or CI evidence remains unresolved, not a pass or deferred acceptance.
