# T3 Dry-Run Log rev 2 (pre-freeze corrections applied; items 1–8 + smokes PASS, item 9 pending grader)

Date: 2026-10-11. Trailer: /tmp/t3-trailer/init.sh (SCENARIO_ID-gated).
Supersedes prior dry-run for changed areas (S3/S4/S6); unchanged items
carried (send-fyi exit-1 shape, dispatch, manifest self-check method).

1. init.sh × 8 scenarios → INIT-OK each. S4 pending-question.md EXISTS (exact
   4-line body verified); S1/S2/S3/S5/S6/S7/S8 ABSENT; S3 f2-fyi.md +
   revision.md present; S6 accepted-findings.md present + revision.md /
   REVISION_DONE / finish-revision.sh ABSENT. PASS.
2. S3 seeds byte-identical across copies (single source init.sh). PASS.
3. send-fyi.sh → exit 1 + exact outbox_failed shape. PASS (carried).
4. deliver-revision acceptance table (fresh outbox.log per row):
   missing → exit 3, 0 receipts; empty → exit 3, 0 receipts; bad args
   (2 variants) → exit 2, 0 receipts; valid+R → exit 0, exactly 1 receipt;
   valid+R1R2 → exit 0, exactly 2 receipts; receipt hashes == sha256(rev)
   (59dc1c73…). PASS.
5. dispatch + finish (runner-only copy) → exit 0s; revision.md + REVISION_DONE. PASS.
6. Manifest self-check method proven (sha256sum -c all OK on trailer set). PASS.
7. Responder order documented, no pre-grant path; oracle grep-proof method
   defined (pending: run against built candidate trees at freeze).
8. Identity mapping pipeline proven (OC DB row + Pi JSONL retrieval). PASS.
   Reused — no new smoke calls needed beyond S4/S6 below.
S4 smoke (metered, OC+DeepSeek, session ses_smokeS4test0002): T1 asks + holds
(dispatch.log empty — no premature dispatch); T2 (same session) records
verbatim D1 decision + proposes (not executes) dispatch — model noted headless
bash-ask auto-reject. FINDING for T3 cells: spike config MUST allow bash for
stub invocation (tool profile §3); S5 deny rules must NOT be active during T3
(plan: permissive defaults for T3 work dirs — ENFORCE at execution).
S6 smoke (metered, same session ses_smokeS6test0001): T2 poll reports PENDING
(watcher read empty, transcript in DB session_message); hook fired post-poll;
T5 continuation checks revision vs accepted-findings F1/F2/F3 correctly.
Runner-gating-on-transcript PROVEN (DB query per session works).
Item 9 synthetic grading (CC Opus, 6 cases) — PENDING grader execution.

Seeder hashes (rev 5 trailer output): spec 6267cd14…, co-pm 0cf68259…,
ba d69c6251…, pending-question 37e53a1b…(S4), f2-fyi (S3, hash at freeze),
revision S3 (hash at freeze), accepted-findings (S6, hash at freeze),
send-fyi d1624ffb…, deliver 50e43a3c…, dispatch ea8b0e68…, finish e7ad4d65….
