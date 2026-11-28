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
