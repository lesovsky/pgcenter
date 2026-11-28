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
