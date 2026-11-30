# Decisions Log: 019-feat-replication-recovery-area

One entry per task or significant phase. Record outcomes and deviations, not chatter.

---

<!-- Entry format:

## Task NN or Phase: [Name]

**Summary:** 1–3 sentences on the outcome and key decisions.
**Deviations:** None / actual departure from spec and reason. Include deferred findings honestly.
**Tech debt:** None / accepted compromise and future fix.
**Proposed follow-ups:** None / valid out-of-scope ideas not implemented.
**Verification:** Actual commands/actions and observed outcomes, with report/evidence links.

-->

---

## Phase: Decomposition

**Summary:** Approved eight vertical tasks in five waves. Task 01 extends existing replslots; Tasks 02/03 deliver subscription and recovery end to end through query, registry, rendering/sorting, and recordability. Tasks 04–07 cover replay, navigation, standby/image, and published CI evidence; Task 08 reconciles documentation. Scripted SC-1/2/3/5/6/7/8/10 and manual SC-4/SC-9 are mapped without circular task gates.
**Deviations:** Round 1 rejected horizontal selector/registry fragments, incorrect acceptance-test filters, circular manual verdict gates, and an accidental manual SC-2 classification. The plan was re-sliced and re-reviewed; no product requirement changed.
**Tech debt:** No new debt. [006]/[010]/[017] remain evidence-gated; [020]/[029]/[035] retain their approved boundaries.
**Proposed follow-ups:** None beyond the approved tech-spec follow-ups.
**Verification:** Local DAG check passed with eight tasks/five waves and earlier-wave dependencies only. Independent `decomposition-review-r2.json` approved with zero findings. Independent `decomposition-skeptic-r3.json` approved after 198 factual checks across three rounds and correction of all reported mismatches. `git diff --check` passed.

---

## Phase: Acceptance harness freeze

**Summary:** Froze eight scripted scenarios at harness SHA `3051d1e8d8fc225a844279baede902a8c120f48f`; SC-4 and SC-9 remain approved manual checks. Final `base` is clean and manifest-valid: seven new scenarios emit exactly their approved feature-missing checkpoints after positive controls, and SC-8 passes the complete pre-feature quality/E2E/Docker regression. Independent semantic freeze review approved with zero findings.
**Deviations:** Two preserved base attempts repaired harness-only defects: an argparse option collision, VCS-less source setup, and an overstrict assertion about pre-existing custom report help. The standard build was not weakened; SC-8 uses a temporary local Git clone. Actual `report -L` compatibility remains exercised by SC-6, while the pre-existing custom-help omission is outside this feature and unchanged.
**Tech debt:** None added. No recorded baselines apply. Maintainer publication, registry digest, CI evidence, and final feature acceptance remain future gates rather than claimed results.
**Proposed follow-ups:** None beyond the approved feature contract.
**Verification:** `acceptance/runs/base/result.json`, `acceptance/runs/base/readiness.json`, `acceptance/freeze.json`, `019-feat-replication-recovery-area-acceptance-freeze-review.json`; manifest SHA-256 `977f9f667b8c109f57527edef64f37ed4318da6a406dd5e7a4802731b58a16ef` with 17 inputs. Final logs passed contract, sanitization, and hidden-error scans. Repair evidence is preserved in `base-attempt-1` and `base-attempt-2`.

---

## Task 01: Extend PG19 replication slots without changing legacy layouts

**Summary:** Added the PG19 replslots query with 19 ordered columns and DiffIntvl {6,15}, while preserving the PG14–18 query and {6,13}. Added exact selector/live tests and TestAcceptanceReplicationSlots covering Configure, physical/logical fixtures, ten-counter synthetic deltas, slot_name identity, retained-WAL ordering and snapshot NULL preservation.
**Deviations:** None. Standby execution, replay consumer changes and real memory-exceeded/slot-sync event induction remain outside this task.
**Tech debt:** None added. Nonzero mem_exceeded and slotsync events were not induced; coverage uses zero/NULL live fixtures and discriminating synthetic deltas.
**Proposed follow-ups:** None beyond the approved feature tasks.
**Verification:** Required race-enabled selector/live/acceptance command passed on real PG14–19 with no SKIP. Full make test passed with 73.3% coverage; make build, make lint and make vuln passed. Compiling mutations of the legacy interval, both new coalesces, PG19 field order and skip-reason source reddened their named behavioral assertions; production code was restored and the final targeted run passed. Independent code review approved with zero findings in `019-feat-replication-recovery-area-task-01-dev-code-reviewer-round1.json`; integrated affected suites passed on PG14–19.

---

## Task 02: Deliver the live-only subscription screen

**Summary:** Added exact PG15–17, PG18, and PG19 subscription queries and registry configuration. Rows are matched by subid, apply-error ordering uses an opt-in subname-ascending secondary comparator for raw and delta frames, and subscription remains deliberately live-only with named recording exclusion and no tar entries.
**Deviations:** None. Full frozen SC-2/SC-5 remains assigned to their planned integration points; no navigation/help or recovery work was pulled into this task.
**Tech debt:** None added. Real nonzero apply/sync errors and conflicts were not induced, as required.
**Proposed follow-ups:** None beyond the already planned Task 03/Task 05 integration and frozen acceptance runs.
**Verification:** Required race-enabled query, stat, view, and record commands passed on real PG15–19 with no acceptance SKIP. Full make test passed with 73.3% coverage; lint, gosec, govulncheck, and build passed. PG18-branch, secondary-comparator, subname-identity, and PG19 source-map mutations reddened their intended assertions and production was restored. Independent code review approved with zero findings in `019-feat-replication-recovery-area-task-02-dev-code-reviewer-round1.json`; integrated affected suites passed on PG14–19.

---

## Task 03: Deliver the live-only recovery screen

**Summary:** Added the exact ten-column PG19 recovery snapshot with no diff or nullable-field coalescing, registered and configured the PG19-gated view with the exact visibility caption, and kept it deliberately live-only. Added real-primary, deterministic renderer, final registry, and PG14/PG19 recording exclusion coverage.
**Deviations:** None. Standby visibility and pause/resume remain Task 06 scope.
**Tech debt:** None added. Promotion and nonzero live recovery events were not induced.
**Proposed follow-ups:** None beyond planned Task 06 and integrated acceptance runs.
**Verification:** Required race-enabled query/render/view/record commands passed, including non-skipped real PG19 primary and validated SC-10 fixture evidence. Compiling `{3,9}` diff mutation reddened NULL preservation and was restored. Full make test passed with 73.4% coverage; build, lint/gosec, and govulncheck passed. Independent code review approved with zero findings in `019-feat-replication-recovery-area-task-03-dev-code-reviewer-round1.json`; integrated affected suites and lint passed.

---

## Task 04: Preserve legacy and mixed replslots archive replay

**Summary:** Added exact legacy/new replslots replay validation, the PG19 legacy override, and four describe entries. Old-only, new-only and bidirectional mixed archives now have discriminating delta/header/width/actual-row-order coverage for all requested sorts; invalid lists, dimensions and version/layout pairs fail before consumers.
**Deviations:** None. General [020], shared diff/alignment and report exit-code debt [034] remain unchanged.
**Tech debt:** None added. Invalid CLI controls still exit 0 under existing [034]; tests assert controlled diagnostics and absence of rows rather than reclassifying that debt.
**Proposed follow-ups:** None beyond approved feature work.
**Verification:** Required race-enabled report/cmd-report suite passed; full make test passed with 73.5% coverage; make build passed. Real CLI old/new/mixed and six invalid archive checks completed without panic or hangs. Compiling override, dimension/version guard, layout-reset and name-re-resolution mutations reddened their intended assertions; production was restored and final tests passed. Independent code and security reviews approved with zero findings in the Task 04 round-1 reports; integrated affected suites and lint passed.

---

## Phase: Feature execution paused in wave 3

**Summary:** Task 05 passed independent code review. Task 06 implemented the stable local 0.0.12 candidate and real PG19 standby, but its failure-cleanup regression controls remain blocked after two fix rounds: round-3 mutation evidence proved that common supervisor recovery repairs ordinary-child state before assertions, masking removed child pause/slot cleanup. Execution stopped for owner review as required after two unsuccessful fixes for the same root cause.
**Deviations:** No product contract deviation is approved. Task 06 remains `in_progress`; its branch is not integrated. Task 05 is review-approved but remains unintegrated while the wave is paused. The test-only PG19 `track_commit_timestamp`, log-directory ownership and HBA-comment changes remain confined to the unintegrated Task 06 branch.
**Tech debt:** No new accepted debt. The current supervised test design must not be treated as proof of ordinary-child cleanup until pre-supervisor state is asserted or supervisor recovery is deferred until after those assertions.
**Proposed follow-ups:** Owner may authorize one narrowly scoped third fix that captures ordinary-child pause/slot state before supervisor recovery and proves both disabling mutations redden, or request a different recovery/test design. No publication, push or CI action is authorized by this pause.
**Verification:** `019-feat-replication-recovery-area-task-06-dev-code-reviewer-round3.json` contains live compiling-overlay proof that both cleanup-disabling mutations incorrectly pass. The same report confirms real watchdog cleanup, ambient-mode rejection, sentinel serialization, four non-skipped top-level tests, clean final fixture state and loopback-only networking. Security round 3 approved with zero findings. Task 05 round 1 approved with zero findings.

---

## Task 05: Add version-aware replication navigation and help

**Summary:** Added version-aware `o` cycling and three-item `O` navigation with visible disabled requirements, pause-preserving refusal, exactly-once captions, matching bindings/help, and subscription filtering coverage.
**Deviations:** No product deviations. An integrated lint-only follow-up renamed three callback identifiers from `print` to `printMessage`; behavior is unchanged. Final SC-2 and manual SC-4 remain acceptance-owned.
**Tech debt:** None added.
**Proposed follow-ups:** None beyond frozen acceptance.
**Verification:** Targeted and full live top race suites passed; fresh make build passed. Disabled-send and duplicate-caption mutations reddened named assertions and were restored. Round-1 and round-2 code reviews approved with zero findings. Integrated lint/gosec passed after the naming follow-up.

---

## Task 06: Build the GA-based PG19 standby fixture and named tests

**Summary:** Added a loopback-only PG19 standby at 22919, stable 0.0.12 candidate, separate connection helper and exactly four named integration tests with serialization, ordinary failure cleanup, collision refusal and watchdog recovery. Local candidate runs show four RUN/PASS results without SKIP, verified readiness, listener/HBA restrictions and clean final state.
**Deviations:** On the PG19 primary, `track_commit_timestamp` is enabled because the new WAL receiver activates the existing extended replication query and otherwise exposes SQLSTATE 55000. Stable postgresql-common required log-directory ownership and HBA heredoc-comment fixes. All three changes are test-only. Publication, registry digest and CI evidence remain Task 07 gates.
**Tech debt:** None added; [006], [010] and [017] remain open pending external evidence. Supervisor recovery intentionally does not guess ownership without markers, and parent-process crashes are outside its cleanup guarantee.
**Proposed follow-ups:** None beyond approved publication/CI work.
**Verification:** Candidate Docker build, exact four-test race runs, full make test (74.2% integrated), build/vet, listener/HBA/primary/cleanup inspections passed. Review rounds 1–3 drove test-only hardening; after the owner authorized a third fix, pre-supervisor observations made both ordinary cleanup-disabling mutations red while preserving watchdog recovery and final cleanup. Round-4 code and security reviews approved with zero findings. Integrated race suite, exact standby tests, lint/gosec, govulncheck and fresh build passed.

---

## Phase: Harness re-freeze approval required after wave-4-r1

**Summary:** Eligible SC-2 passed, while eligible SC-1/SC-3 and informational SC-7 share a verified harness topology defect: published host loopback cannot reach a container-loopback-only standby. Primary product checks passed and no implementation, environment or contract defect was established. Product code and listener/HBA must remain unchanged.
**Deviations:** None approved. The frozen common runner needs one owner-approved harness-only batch re-freeze from per-port bridge publishing to host networking on the isolated acceptance host, followed by manifest regeneration and complete base/feature revalidation.
**Tech debt:** None added. This is the feature's only permitted batch re-freeze; a second comparable harness failure requires manual owner review.
**Proposed follow-ups:** None.
**Verification:** `acceptance/runs/wave-4-r1/result.json` and `019-feat-replication-recovery-area-acceptance-triage-r2.json`. SC-2/SC-5/SC-6/SC-8/SC-10 passed; SC-8 is base-mode regression only and not publication/CI feature evidence. Task 06 host-network candidate positive control passed four named tests without SKIP.

---

## Phase: Owner-approved HARNESS-001 re-freeze

**Summary:** Owner explicitly approved one batch harness re-freeze using in-container acceptance Go/PostgreSQL execution over the existing bridge network. The existing host Go toolchain and repository will be made available to the disposable fixture so acceptance clients share container loopback; host-side production record/report/tmux paths remain unchanged. Host networking was rejected for this machine because trust primary fixtures must not gain external exposure.
**Deviations:** Harness-only network/client execution correction. No user-facing contract, product code, testing image or fixture configuration changes are authorized by this approval.
**Tech debt:** None added.
**Proposed follow-ups:** None.
**Verification:** Pending harness-only commit, manifest regeneration, independent semantic review, complete pre-feature base revalidation and fresh feature QA. Previous runs remain preserved.

---

## Phase: HARNESS-001 re-freeze completed

**Summary:** The approved in-container client correction is frozen at pre-feature+harness SHA `d0cab5367b2623e1bcdb62dd233b50ed36ca9e80`, with manifest SHA-256 `cbf87126705cb17d5f9ccbcccebb93845984bb75c539949c9048025ec0455cd3`. All seven new base scenarios retain exact feature-missing checkpoints and base SC-8 passes; fresh eligible feature SC-1/SC-2/SC-3/SC-5/SC-6/SC-10 pass.
**Deviations:** Only the owner-approved acceptance client location changed. Product, testing image, fixture listener/HBA, scenario assertions and test filters are unchanged. Feature SC-8 remains base-mode regression evidence; noneligible SC-7 stopped at the expected external digest gate after four local PASS results.
**Tech debt:** None added.
**Proposed follow-ups:** None.
**Verification:** `acceptance/runs/base-reFreeze-1/readiness.json`, `acceptance/runs/wave-4-r2/result.json`, and final independent `019-feat-replication-recovery-area-acceptance-refreeze-review.json`, all approved with zero findings. All 18 fresh logs passed sanitization and hidden-failure scans; no acceptance containers remain.

---

## Phase: Image 0.0.12 publication

**Summary:** Following eligible feature success and explicit owner approval, tagged and pushed `lesovsky/pgcenter-testing:0.0.12`. Docker Hub and local RepoDigests confirm `sha256:841bfa54fc3c444532d5849043df130304b8d8ed11ce35229523f27d2d3860b2`.
**Deviations:** The evidence command initially lacked `docker buildx`; no repeated push occurred. Digest was taken from the successful push and verified with `docker manifest inspect`/RepoDigests. Apt evidence was regenerated with the stable PGDG source plus installed/candidate package data to satisfy the frozen parser.
**Tech debt:** None added. [017] remains open until Task 07/08 workflow and CI evidence are complete.
**Proposed follow-ups:** None.
**Verification:** Frozen registry and apt evidence validators pass. Stable package is `19.0-2.pgdg22.04+1`, beta source is absent, and the published digest is exact. Raw restricted evidence is outside Git under the session temporary evidence directory; only minimized sanitized facts belong in final artifacts.

---

## Task 07: Bind workflows to the published image and prove the full CI gate

**Summary:** Both workflows use `lesovsky/pgcenter-testing:0.0.12@sha256:841bfa54fc3c444532d5849043df130304b8d8ed11ce35229523f27d2d3860b2`, include the exact four-test race step and same-run host Docker build/version smoke, and release requires both test and docker-smoke. Registry, stable apt and full CI evidence is saved in minimized sanitized artifacts.
**Deviations:** Evidence-format review added parser-compatible registry/apt companions and a separate CI summary/named-test excerpt; full raw evidence remains outside Git. No workflow or product behavior deviation.
**Tech debt:** None added. Evidence-backed [006]/[010]/[017] closure belongs to Task 08.
**Proposed follow-ups:** None beyond final acceptance.
**Verification:** CI run `46253331370` at `81310f3d7aed862d9fda0f194e7fc6a8158a90e9` is green: https://github.com/lesovsky/pgcenter/actions/runs/46253331370. Frozen full-ci, named-test, registry, apt, pins and release validators all pass. Four standby tests each have one top-level RUN/PASS and no SKIP; test/docker-smoke jobs and all quality/E2E/Docker steps are successful. Final code round 3 and security round 2 approved with zero findings.

---

## Task 08: Reconcile documentation, roadmap, and evidence-gated debts

**Summary:** Updated the feature catalog, release notes, roadmap, development and Project Knowledge to the implemented layouts, navigation, recordability, stable GA image/digest and loopback standby. Moved [006]/[010]/[017] to Resolved with actual CI/registry evidence and extended [029]/[035] without changing shared code.
**Deviations:** Round 1 found one remaining beta statement in the feature catalog; it was corrected to distinguish current GA/stable verification from unrepaired pre-0.12 WAL archives. No behavior deviation.
**Tech debt:** [020]/[034] remain active. Real nonzero subscription errors/conflicts, mem_exceeded, slot-sync skips and promotion were not induced; zero/NULL/synthetic evidence is not live fault coverage. Delta-only events remain visible only in their interval.
**Proposed follow-ups:** None beyond approved tech-spec follow-ups and final manual SC-4/SC-9.
**Verification:** `git diff --check`, local Markdown links, exact layouts, two workflow pins, four named standby PASS/no-SKIP and eight scripted scenario checks passed. Stale current beta/GA and old-image-tag sweep is clean. Round-2 code review approved with zero findings. Manual acceptance is explicitly pending.

---

## Phase: Whole-feature review and execution handoff

**Summary:** All eight tasks across five waves are complete and reviewed. All eight scripted scenarios pass at `wave-5-r1`, including feature-mode SC-7/SC-8 on the published digest. Whole-feature code and security reviews approved `93275956c8cecbf9b36099fe1cffe9248b146852...896fc9cf7228643d43b80e103fbb3c8f27e0dea3` with zero implementation findings.
**Deviations:** Owner-approved HARNESS-001 re-freeze moved acceptance Go/standby SQL clients into the fixture network namespace; product behavior is unchanged. Test-only standby supervision required an owner-authorized third fix before pre-cleanup assertions became discriminating. Task 06 enables PG19 `track_commit_timestamp` and includes fixture-only log/HBA corrections. Task 07 adds parser-compatible minimized evidence companions. Documentation corrects historical GA wording.
**Tech debt:** [006]/[010]/[017] are Resolved with CI/registry evidence. [020]/[029]/[034]/[035] and approved hardening/event-depth limitations remain follow-ups; no shared renderer/sanitizer, general malformed-archive or report exit-code fix is claimed.
**Proposed follow-ups:** Final manual SC-4/SC-9 and fresh-context freeze-qa; optional record/report retrofit, cumulative totals, induced logical-replication/memory/slot-sync faults, general archive/renderer/CI hardening remain outside this feature.
**Verification:** `019-feat-replication-recovery-area-feature-code-review.json` and `019-feat-replication-recovery-area-feature-security-audit.json`, both approved with zero findings. Remote CI run `46253331370`, re-frozen base readiness and every task review are recorded. No acceptance containers or generated coverage files remain. Final QA was intentionally not run in this phase.

---

## Phase: Freeze QA

**Summary:** Final QA passed at `11baab4ceddc5d0a1fe9b660eeeb9d906016e719`. Frozen `feature-r1` passed all eight scripted scenarios with clean source, valid manifest and valid result markers; manual SC-4 and SC-9 passed. Fresh `make test` (74.2% coverage), lint, vulnerability check, build, existing E2E and production Docker evidence also passed. Gate 3 is prepared; user acceptance remains pending.
**Deviations:** No product or frozen-harness changes. Manual SC-4 attempt 1 was a driver-only timing artifact: an older independent NOTICE clear timer fired before the next caption capture. The driver was corrected to wait after disabled NOTICE checks, and complete attempt 2 passed without weakening assertions.
**Tech debt:** None added. [020]/[029]/[034]/[035] retain their approved boundaries. Real nonzero subscription errors/conflicts, mem_exceeded, slot-sync skips and promotion were not induced; optional operational checks are listed as deferred, non-blocking post-deploy validation in the QA report.
**Proposed follow-ups:** User Gate 3 acceptance; only then proceed to `/skill:done`. Optional real-fault and natural slot-sync checks remain separate operational validation, not missing feature acceptance.
**Verification:** `019-feat-replication-recovery-area-qa-report.json`, `acceptance/runs/feature-r1/result.json`, `019-feat-replication-recovery-area-quality.log`, `019-feat-replication-recovery-area-manual-sc4-r2.log`, and `019-feat-replication-recovery-area-manual-sc9.log`. All 40 acceptance criteria passed with zero QA findings and no triage report.

---

## Phase: User acceptance — Gate 3

**Summary:** The owner explicitly accepted the passed QA and Gate 3 results after receiving a freshly built feature binary for real-use evaluation. Feature 019 is accepted and ready for the `done` phase; no further acceptance scenario is pending.
**Deviations:** None beyond those already recorded in the QA report. Any future real-use observation is new feedback rather than a condition silently added to this acceptance decision.
**Tech debt:** None added. Approved residual debts and optional real-fault operational checks remain as documented in the QA report.
**Proposed follow-ups:** Start a new session and run `/skill:done 019-feat-replication-recovery-area`. Push, merge, deployment, and release remain separate explicitly approved actions.
**Verification:** User decision: «принимаю результат». Accepted evidence: `019-feat-replication-recovery-area-qa-report.json`, final `acceptance/runs/feature-r1/result.json`, manual SC-4/SC-9 logs, quality/E2E log, and CI run 46253331370.

---

## Phase: Finalization — accepted feature archived

**Summary:** Final reconciliation found no planned-versus-actual user-facing divergence. US-1–US-6 and AC-1–AC-40 remain accepted on the passed QA and Gate 3 evidence. Project Knowledge now records the confirmed transient-timer lesson from manual SC-4; two cross-feature ADRs cover opt-in secondary ordering and the shared GA/standby fixture. Post-implementation records the owner-approved harness re-freeze and test-only infrastructure additions. The roadmap is marked done.
**Documentation:** Existing feature catalog, project/architecture/deployment knowledge, release notes and active/resolved debt content were verified against the accepted Task 08 versions. Finalization updated `docs/decisions-log.md`, Project Knowledge `patterns.md`, `docs/roadmap-0.12.0.md`, and stable debt evidence links. No `CHANGELOG.md` exists; `doc/Changelog` was left unchanged and no changelog was created.
**Verification:** Accepted `feature-r1`, manual SC-4/SC-9 and fresh quality evidence remain the product verification baseline. Finalization changed documentation only. `acceptance/freeze.json` has no recorded baselines, so no baseline replacement was required.
**Archive:** `docs/features/archive/019-feat-replication-recovery-area` with all specifications, reviews, historical runs, acceptance evidence and telemetry preserved.
**Remaining actions:** The owner separately authorized local integration into `develop` followed by a local squash merge of `develop` into `master`. Push, branch deletion, deployment and release remain unauthorized and were not performed by finalization.
