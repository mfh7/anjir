# PX2 retro (developer seat report, 2026-09-30)

Written by the developer seat from the PX2 record set: `docs/intent/px.md` (PX2 sub-slice, points table, and the
14:17-15:35 user words), the 2026-09-30 PX2 rows of `docs/decisions.md`, `docs/reviews/px2-ba-spec.md`,
`px2-plan-review-opus.md`, `px2-plan-dryrun-deepseek.md`, `px2-plan-dryrun-task6-deepseek.md`,
`px2-code-review-opus.md`, `px2-qa.md`, the slice commits `e0129c1..HEAD` (read-only `git log`/`show`), and
`.devrun/px2/progress.md` plus the run-log and brief timestamps under `.devrun/px2/`. PX2 is not merged, not
tagged, and not pushed; the pm owns the docs/release commit, the PR and the tag. Facts are cited to their
source; anything the record does not settle is marked uncertain.

## Summary

- PX2 is the test and tool infrastructure sub-slice of the PX optimization work: intent points 1, 7, 8, 11
  (`.gitignore` part) and 12 (`docs/intent/px.md`, "Sub-slices"). Code in `tests/` and `scripts/`; own PR.
- Branch `px2`, worktree `~/work/worktrees/anjir/px2`. Baseline `e0129c1` (PX1 merge, PR #15, tag `v0.17.2`).
  Range `e0129c1..HEAD` (`47375c4`) is 42 commits; seven are delivery/fix commits (`44cb593`, `83c635a`,
  `82b91c0`, `e39b130`, `a63c6cb`, `658bd6b`, `7b20612`, plus fixes `aabd9c4`, `00c4efe`, `d3960c6`), the rest
  are pm records.
- Approved artifacts: spec `docs/specs/2026-09-30-anjir-px2-design.md` revision 3.9; plan
  `docs/plans/2026-09-30-anjir-px2.md` revision 2.9 (decisions "PX2 plan approved at revision 2.9").
- Delivered: `tests/support.py` map-driven facade guard (`MOVED_NAME_OWNERS`, 131 names) and
  `tests/test_support.py`; `scripts/ownership.py` (read-only TSV report) and `tests/test_ownership.py`;
  `scripts/containment.sh` (spec §3.2 literal block, byte-compared) and `tests/test_containment.py`; the
  `.gitignore` `.devrun/` entry; `scripts/release.sh` and `tests/test_release.py`; `scripts/capacity.sh`
  `CAPACITY_SECTIONS`/`ZAI_QUOTA_JSON` and attended-test isolation; `anjirlib/core/context.py`,
  `anjir.py` `context` command and PM refresh gate, `tests/test_context.py`, `tests/fixtures/claude-home/**`;
  and the `docs/process.md` §§2.8-2.11 pointers plus spec/plan/roster pointers.
- Test gates: sequence 546 → 560 → 570 → 588 → 609 → 622 → 644 → 647 (`OK`), the last from the code-review
  round-1 fixes (`.devrun/px2/progress.md`; decisions "PX2 code review round 1" suite 647). Both §4 Point 12
  gates (`env -i …` and `CLAUDE_CODE_SESSION_ATTENDED=0`) pass in QA round 2 (`px2-qa.md`).
- Not merged, not tagged, not pushed.

## Timeline

WIB, from the commit timestamps (`git log --format='%h %ad %s' --date=format:'%H:%M' --reverse e0129c1..HEAD`)
and the review timestamps. Ranges marked "about" rely on the review header or brief mtime, not a commit.

- 11:36-11:51 — PX1 merged as `e0129c1`, tag `v0.17.2`; pm records the PX1 release, live roster pointers and
  the PX2 "tanpa hitl" run mode (`docs/intent/px.md` 11:50; commit `6cbf1d1` 11:51).
- 11:54-11:56 — spec revision 1 and revision 1.1 proposed (`spec-1`, `spec-1b`); BA rev 1.1 blocking at
  11:56-11:59 (`05cc08e`; `px2-ba-spec.md`).
- 12:00-12:07 — spec revision 2, BA rev 2 blocking, design review "PX2 design review" (`0d3da30`).
- 12:08-12:14 — spec revision 3, BA rev 3 blocking, design review "PX2 second design review on the release
  tool" (`2ac5b56`).
- 12:14-12:17 — spec revision 3.1, BA targeted re-review `OK` (`1450f08`, `71d5768`; decisions "PX2 spec
  approved at revision 3.1").
- 12:21 — plan revision 1 (`7d77e10`).
- 12:22-12:42 — plan review round 1 (Opus, `pr-px2-1`) blocking, and the risk-targeted dry run of Tasks 1, 3, 4
  (DeepSeek, `dry-px2-1`) `blocked` (`740819b`; `px2-plan-review-opus.md`, `px2-plan-dryrun-deepseek.md`).
- 12:43-12:48 — spec revision 3.2 and its BA `OK`; decision "PX2 spec gap found by plan review and dry run"
  (`25229e6`, `92f111e`).
- 12:54-13:20 — plan revision 2 (`03f5c6c`); plan review round 2 (Opus, `pr-px2-2`) blocking; dry run of
  Tasks 1+4 (DeepSeek, `dry-px2-2`) `blocked`; decision "PX2 design review on plan Task 1" (`07fecd5`).
- 13:21-13:27 — plan revision 2.1, plan review round 3 (`pr-px2-3`) blocking (`3b58a56`, `aa9bbdd`).
- 13:28-13:29 — spec revision 3.3; decision "PX2 release-tool spec correction" (`d7db39f`; decisions row).
- 13:32-13:35 — plan revision 2.2 (`46e621f`); spec 3.3 approved and decision "PX2 design review on plan
  Task 4" (`11de704`).
- 13:35-13:43 — plan review round 4 (`pr-px2-4`) blocking, round 5 (`pr-px2-5`) `OK` with findings 1-2, plan
  revisions 2.3 (`ea0e00e`) and 2.4 (`f2c244d`), round 6 (`pr-px2-6`) `OK` (`f1b6dd3`).
- 13:44 — plan revision 2.4 approved; development starts (decision "PX2 plan approved at revision 2.4";
  `3172be7`).
- 13:57-14:38 — development tasks 1-4, one task per run (DeepSeek V4.1 Flash via opencode), pm commits:
  `44cb593` (T1) 13:57, `83c635a` (T2) 14:04, `82b91c0` (T3) 14:12, `e39b130` (T4) 14:38.
- 14:17-14:40 — user words on quota and refresh; PX2 scope gains `anjir context` and the `anjir gate` refresh
  rule (decision "pm session refresh made mechanical", commit `934b4f1` 14:40; `docs/intent/px.md`).
- 14:50-15:0x — spec 3.4, BA blocking on §3.5; spec 3.5, BA re-review blocking (`ba-34`, `ba-35`;
  `px2-ba-spec.md`).
- 15:02-15:10 — plan revision 2.5 (`plan-25`) and plan review round 7 (Opus) blocking; spec 3.6 and BA `OK`
  (`82c138c` 15:10).
- 15:1x-15:2x — spec 3.7 erratum and its BA `OK`; spec 3.8 threshold lowering and its BA `OK` (`de29121`
  15:28; decisions "pm refresh thresholds lowered"); plan review round 8 (`plan-review-8`).
- 15:35 — user OK for the PR1 `anjir refresh` slice after PX2 (`2d11c07`).
- 15:45-15:52 — Task 5 development (`a63c6cb` 15:45); spec 3.9 and its BA `OK`; decision "PX2 design review
  on Task 6 placement" (`f3e8a02` 15:52).
- 15:53-16:01 — plan review round 9 (`plan-review-9`) `OK`; plan revision 2.9 approved (`872502d` 16:01).
- 16:13-16:45 — Task 6 development (`658bd6b` 16:41) and Task 7 (`7b20612` 16:45); Task 6 dry run on plan 2.8
  (DeepSeek) `OK` (`px2-plan-dryrun-task6-deepseek.md`).
- 16:50-17:5x — code review round 1 blocking (`cr-1` 16:50; decision "PX2 code review round 1"), fix
  `aabd9c4` 17:07, round 2 `OK` with minors (`cr-2` 17:10), fix `00c4efe` 17:22, round 3 rechecks of N1-N3
  `OK` (`cr-3` 17:24, `cr-4` 17:43), fix `d3960c6` 17:43.
- 17:25-17:51 — QA round 1 blocking (`qa-1`, Codex workspace-write sandbox), decision "PX2 QA round 1", QA
  round 2 `OK` with full access (`qa-2` 17:51; `47375c4` 17:52 records round 3 and QA round 2).

## Review rounds per artifact

Counts are the rounds recorded in the review files and the stored briefs under `.devrun/px2/briefs/`.

- **Spec BA (Fabian, `claude-fable-5-1`; author `gpt-5.6-terra`; `px2-ba-spec.md`).** Twelve recorded
  verdicts across spec revisions 1.1-3.9.
  - Rev 1.1 blocking: the point 12 fix invented an unevidenced payload field; the criterion still ran under
    `env -i` and `Ran 546` was unachievable; the ownership tool only reported already-moved names; four
    release-tool decisions and three forward rules had no home.
  - Rev 2 blocking: the ownership tool contradicted itself on exit 1 (N1), the release slice class had no data
    source (N2), the containment acceptance command could not pass from a checkout (N3), and the map-equality
    test broke on the first new slice (N4).
  - Rev 3 blocking: the release happy path contradicted itself, because the top heading equalled the latest
    tag, so the script always exited 1 (R1); plus R2-R6.
  - Rev 3.1, 3.2, 3.3 targeted re-reviews `OK`; 3.2's three amendments matched the exemption set, the literal
    containment interface and the release mismatch re-read.
  - Rev 3.4 blocking (findings 1-10): the transcript `cwd` source, the dotted-path mapping, the unsatisfiable
    lift clause, the seat fixture and the mutation coverage.
  - Rev 3.5 blocking: the §3.5 fixture and seat predicate contradicted code — the session name holds the seat,
    not a roster mapping (N1); invalid-roster behaviour undefined (N2).
  - Rev 3.6 re-review `OK` (N1-N4 resolved), then 3.7 erratum `OK`, 3.8 threshold `OK` and 3.9 placement `OK`.
- **Plan review (Opus, `claude-opus-5-5`; `px2-plan-review-opus.md`).** Nine rounds.
  - Rev 1 blocking: the map-driven guard broke 19 existing facade patches that the frozen F6/F7/F8 allow-lists
    admit (`project_id`, `register_claude`, `send`), so the plan's `Ran 558 OK` could not be met.
  - Rev 2 blocking: the Task 1 T4 mutant named `reply_state`, which cannot fail the AST test; the Task 4
    packaging gate and all four Task 6 doc checks failed as written.
  - Rev 2.1 blocking: the pinned real packaging gate failed its pre-gate on the `## [Unreleased]` pre-state,
    and the CHANGELOG mismatch fixture exited 1 at the S1 precondition.
  - Rev 2.2 blocking: the first-real-release test could pass without checking the fixture.
  - Rev 2.3 `OK` with findings 1-2; rev 2.4 `OK` (one minor left).
  - Rev 2.5 blocking: Task 6 put context measurement in `anjir.py`, which `protocol.gate` cannot import.
  - Rev 2.8 blocking: an exception inside the PM rule could drop a block refusal `protocol.gate` already
    returned (BA note 6 not carried).
  - Rev 2.9 `OK` (2.8 findings resolved; one minor, the malformed-transcript `context.py` mapping had no test
    that could fail).
- **Dry runs (DeepSeek V4.1 Flash via opencode).** `px2-plan-dryrun-deepseek.md`: rev 1 `blocked` (guard
  broke 19 tests; every focused gate failed because `support` is not importable via `tests.test_*`); rev 2
  `blocked` (guard tests used literal facade forms the frozen F9 whole-suite scanner rejects; Tasks 1+4 count
  unspecified). `px2-plan-dryrun-task6-deepseek.md`: Task 6 implemented literally on plan 2.5, `OK` with a few
  plan-text findings; Task 6 on plan 2.8 `OK`, with three minor findings (the line-209 conditional count, the
  threshold-mutation wording, an unnamed `name=pm` re-binding seam).
- **Code review (Opus, `px2-code-review-opus.md`).** Three rounds.
  - Round 1 blocking (findings 1-8): `tests/test_capacity.py` failed on a clean checkout because `setUp`
    called `tempfile.mkdtemp(dir=REPO_ROOT/.devrun/px2)` without creating the parent; a clean copy gave
    `Ran 644`, `FAILED (errors=11)`. Also a non-str/undecodable `context.py` input path, a duplicated
    `_caller_row`, leading-zero SemVer acceptance, a roadmap cell spacing change, an `ownership.py`
    non-UTF-8 exit-1, an empty `CAPACITY_SECTIONS` exit-0, and a release-test Git dependency. The reviewer also
    reported writing `/tmp/claude-501/cr-px2-suite.log` by mistake.
  - Round 2 `OK` (blocker and all eight fixed; `Ran 647`, `OK` in the reviewer's own copy) with minors N1 (the
    wrongly-typed test never reached `_token_count`) and N2 (`_usage_record` returned early on any malformed
    record).
  - Round 3 rechecks `OK`: N1 and N2 resolved; N3 (no boolean-token fixture; the `wrong-types` docstring was
    wrong) then resolved; the reviewer's mutation probes confirmed each guard bites.
- **QA (Luna Maya seat, GLM via codex-p zai-codex; `px2-qa.md`).** Two rounds.
  - Round 1 blocking: both §4 Point 12 suite gates exited 1 with `Ran 647` but not `OK`; the 33 API errors
    (`socket.bind(): Operation not permitted`) and 10 release failures (uv cache under `~/.cache/uv` denied)
    were sandbox limits, and the two `test_sessions` gate/adopt liveness subtests failed identically at base
    `e0129c1` (pre-existing, not a PX2 regression).
  - Round 2 `OK` with full access: both gates `Ran 647`, `OK`; the focused session, context and packaging
    gates pass; the round-1 failures were attributed to the sandbox.

## What the pm's own gates missed

- **The round-1 code-review blocker passed only because of a leftover `.devrun/px2`.** The pm's "Ran 644 OK"
  depended on the `.devrun/px2` directory left behind by the developer runs (decision "PX2 code review round 1"
  records this as the cause). `tests/test_capacity.py` runs before `test_containment`, `test_ownership` and
  `test_release`, which create that directory; the first run in a clean copy gave 10-11 `FileNotFoundError`s,
  and a rerun alone passed (`px2-code-review-opus.md` round 1 finding 1). The pm's containment check compares
  staged/untracked paths and observes `/private/tmp` effects, but it does not run the suite in a fresh clone, so
  the ordering dependency stayed hidden. This is the clearest "own gate missed it" fact in the record; the
  fix policy is recorded ("pm gate evidence from now on includes a run in a fresh `git clone` of the branch").
- **The `.devrun/` ignore entry hid the fixture parent from a clean checkout.** The same defect is the
  intersection of point 11 (`.devrun/` must be Git-ignored) and the task fixtures that live under it: the
  ignore rule is correct, but a test that needs a directory under an ignored tree must create it. The plan
  required "create the parent in setup" (Task 2 text), and `tests/test_ownership.py` did, but
  `tests/test_capacity.py` did not — the pm gate did not exercise the clean-checkout path.
- **The pm's containment check produced a false positive on its own brief text.** The Task 6 verification
  recorded `containment exit 1 listed /50%/successor/malformed`: a token from the pm brief text
  ("49%/50%/successor/malformed"), no file outside the tree (`.devrun/px2/progress.md`, "pm verification, Task
  6"). The brief scan reads the pm's own prose as a path token; this is cheap to catch by hand but shows the
  brief-scan reach includes pm-authored tokens.
- **The pm added two entries to the non-frozen `FACADE_ADAPTER_TESTS` classification in
  `tests/test_sessions.py`** (required by the frozen F6 scanner for the Task 6 facade `ADAPTERS` patch), which
  the record flags for code review (`.devrun/px2/progress.md`, "pm verification, Task 6"). Code review did not
  raise it, so it was accepted; it is a scope-adjacent edit a frozen scanner forced.

## What worked

- **The round cap (point 3) fired as designed.** Five recorded design reviews: "PX2 design review" (BA blocks
  on §2.1 and §2.3), "PX2 second design review on the release tool", "PX2 design review on plan Task 1",
  "PX2 design review on plan Task 4", "PX2 design review on spec §3.5", "PX2 design review on Task 6
  placement". Each stopped another patch on the same component and changed the design instead (read-only
  ownership report; the `## [Unreleased]` convention; map-based guard via `type(anjir).__setattr__`; the
  write-reread-gate order; the seat name as the holder; the rule in `context.py`).
- **The risk-targeted dry run (point 5) caught real plan defects the reviewers caught too, and vice versa.**
  Dry run rev 1 finding 1 and plan review rev 1 finding 1 are the same 19-test guard break; dry run rev 2
  finding 1 (literal facade forms vs the frozen F9 scanner) and the Task 1 design review resolved it; the
  Task 6 literal dry run found the frozen F6 `protocol.py` import closure before code review did.
- **The skip policy (point 10) kept re-reviews targeted.** Spec amendments were re-reviewed by BA on changed
  lines (3.1-3.9), plan revisions 2.3-2.4 and 2.9 by targeted plan review `OK`, and the code-review rounds
  2-3 rechecked only the N1-N3 changed lines. No "OK with minors applied as written" exemption was used.
- **Shipped check tools carried their own tests and mutations (the PX1 binding input).** `scripts/ownership.py`
  (10 tests), `scripts/containment.sh` (18 tests, byte-compared to the spec block), `scripts/release.sh` (21
  then 22 tests) and the guard/AST tests each have mutation evidence that the check fails on the defect it
  targets (`.devrun/px2/task*-mut*.log`, `cr-mut/`, `cr2-mut/`, `n3/`). The point-1 goal — new slices add only
  map entries and no per-slice scanner — is delivered as `MOVED_NAME_OWNERS` with the frozen inventories kept
  byte-identical (`scripts/verify_frozen_items.py`: `OK: 15 frozen items byte-identical to e0129c1`).
- **The PX1 containment lesson carried into PX2 tooling.** `scripts/containment.sh` is the executable
  implementation PX1 deferred to PX2 (`docs/process.md` §2.6), and its tests build their own Git fixture under
  `.devrun/px2` with `.devrun/` ignored, so the check itself is testable.
- **The `.devrun/` progress trail allowed exact resume.** Round 1's developer run continued a prior brief's
  uncommitted work and verified the applied findings before proceeding (`.devrun/px2/progress.md`,
  "Continuation note"), and every task records HEAD, expected subject, gates and mutation results.

## What to change (proposals, not decisions)

- **Proposal: the pm's task gate runs the full suite once in a fresh clone (`git clone` or `git worktree`), not
  only in the working tree.** The round-1 blocker is exactly the class a clean-checkout gate catches. The
  decision "PX2 code review round 1" already adopts this for future evidence; making it a required gate line
  would have caught the `tests/test_capacity.py` parent bug before code review.
- **Proposal: tests that build fixtures under `.devrun/<slice>/` share one helper that creates the parent
  directory.** Three test modules needed the same `makedirs`; one omitted it. A shared fixture helper removes
  the per-file chance to forget it.
- **Proposal: the containment brief scan should ignore the pm-authored brief's own prose, or the pm should not
  write percent-slash tokens in briefs.** The `/50%/successor/malformed` false positive is cheap but shows the
  scan's reach; a literal allow-list of brief placeholder forms, or writing such lists differently, avoids the
  hand-clearing step.
- **Proposal: plan counts for partially-run dry runs are stated as conditional deltas, always.** Dry run rev 2
  finding 2 and the Task 6 dry run finding 1 are both count-table gaps in partial runs; a per-task delta column
  would remove them.
- **Proposal: mutation-row wording names a real value change, not "change to X" when X is the current value.**
  The Task 6 row said "change the 50% threshold" while 50 was already the value; the dry run and the developer
  both flagged it (finding 2; `.devrun/px2/progress.md` open items).
- **Proposal: a review seat's stray writes inside `/private/tmp` are cleaned up or recorded at the point they
  happen.** Code review round 1 wrote `/tmp/claude-501/cr-px2-suite.log` and left it (deletion needs the user's
  OK); the containment record tolerates the current user's harness directory, so the write is an accepted gap,
  but a recorded owner/cleanup step would keep the ledger honest.

## Cost notes

- Seats and models, as recorded by the round headers and brief mtimes:
  - Spec author `gpt-5.6-terra`: spec revisions 1-3.9 (ten authoring runs; `spec-1`, `spec-1b`, `spec-2`,
    `spec-3`, `spec-31`..`spec-39`).
  - BA `claude-fable-5-1` (Fabian): twelve review runs (`ba-1`..`ba-39`; `px2-ba-spec.md`).
  - Plan author `gpt-5.6-terra`: plan revisions 1-2.9 (ten authoring runs; `plan-1`..`plan-29`).
  - Plan review `claude-opus-5-5`: nine review runs (`plan-review-1`..`plan-review-9`;
    `px2-plan-review-opus.md`).
  - Dry run / developer pool `deepseek-v4-1-flash` via opencode: four plan dry runs (`dryrun-1`, `dryrun-2`,
    `dryrun-3`, `dryrun-4`) plus the Task 6 dry run (`px2-plan-dryrun-task6-deepseek.md`), seven implementation
    runs (`dev-task-1`..`dev-task-7`) and four fix runs (`dev-cr-1`, `dev-cr-1b`, `dev-cr-2`, `dev-cr-3`).
  - Code review `claude-opus-5-5`: three rounds (`cr-1`, `cr-2`, `cr-3`, `cr-4`; `px2-code-review-opus.md`).
  - QA Luna Maya seat, GLM via codex-p zai-codex: two rounds (`qa-1`, `qa-2`; `px2-qa.md`).
- The heaviest single-seat cost is the Codex/GLM lane: the plan-placement decision notes the Codex lane was at
  85% weekly and PR1 was kept out of PX2 "to avoid another spec/plan round on the Codex lane"
  (decision "anjir refresh slice after PX2"). The user's 14:17 words cite Opus plan-review calls as the quota
  risk ("kalau panggilan opus masih sebanyak ini untuk pekerjaan review plan … quota pro setelah 1 oktober
  ngga akan cukup"), which the refresh-threshold work responds to.
- The Opus plan-review count (nine rounds) is the largest review-seat count in the record; it overlaps with the
  largest spec-BA count (twelve), and the PX1 lesson — the plan should not re-carry the deliverable — did not
  fully prevent the multi-round pattern here.
- Uncertain: the record gives brief mtimes and commit times, not per-run token or duration metrics for PX2;
  PX2's own metrics point (point 4) is PX3 scope, so exact run counts are inferred from the stored briefs
  (one brief per run), and the review files are authoritative where they disagree.

## Deviations

- **Commit subjects vs the plan.** The plan's expected subjects for Tasks 1-7 match the delivered subjects
  where stated (`test(anjir): add PX2 map-driven facade guard`, `feat(anjir): add read-only ownership report
  script`, `feat(anjir): add tested containment check and ignore .devrun`, `feat(anjir): add release
  automation script`, `test(anjir): isolate attended and capacity checks`, `feat(anjir): add PM context
  refresh gate`, `docs(anjir): add PX2 process pointers`); no subject mismatch is recorded as a finding this
  slice (unlike PX1 code review finding 6).
- **A prior round-1 fix run left findings 4 and 7 and three new tests uncommitted**, picked up by the next
  run ("Continuation note", `.devrun/px2/progress.md`); the pm committed the complete work as `aabd9c4`.
- **The Task 6 developer added two entries to the non-frozen `FACADE_ADAPTER_TESTS` classification in
  `tests/test_sessions.py`**, required by the frozen F6 scanner; the pm verified and flagged it for code review
  (`.devrun/px2/progress.md`). Not a scope change, but outside the literal Task 6 file list.
- **Spec §3.5's gate example was corrected by erratum** (revision 3.7: `gate()` returns 1 vs the CLI exit 10
  and stderr), because `anjir.py:1123-1143` maps `rc == 1` to exit 10; the record treats this as a spec fix,
  not a plan deviation.

## Follow-ups

- **PX3 inputs recorded in decisions.** Point 4 (built-in metrics: one DB row per seat run with slice, phase,
  seat, model, start, end, verdict; per-phase duration reports) and point 9 (the pm writes the retro from
  data; the developer adds only a plan-ambiguities section) are PX3 (`docs/intent/px.md`, "Sub-slices"). PX2
  ships no metrics, so PX2's own cost notes above are inferred from the trails rather than measured.
- **PR1 after PX2.** Decision "anjir refresh slice after PX2": a new roadmap row PR1 runs wrap, handover,
  pm-relay and waits for accept, refusing while the session has child processes; the PX2 50% refusal message
  points to it once shipped. Roadmap row 69 is `PR: — · not yet released`.
- **Live roster pointers after merge.** Spec §2 and the plan's "Release and live configuration": after merge
  and before the first PX2-ruled run, the pm applies the approved pointers to `~/.anjir/roster.toml` (PM
  §§2.9-2.11, spec-author §2.9, plan-author §§2.8, 2.10, 2.11, plan-review §§2.10-2.11). PX2 writes only
  `roster.example.toml`.
- **The reviewer's stray `/tmp/claude-501/cr-px2-suite.log` remains** and needs the user's OK to delete
  (decision "PX2 code review round 1").
- **PX2 baseline for the proof slices.** `e0129c1` is the PX2 containment baseline for
  `scripts/verify_frozen_items.py`; a shallow clone lacks that object and the verifier exits 2, so every
  review/QA seat needs a full clone (decision "PX2 design review on plan Task 1", plan baseline text).

Never claimed: merge, tag, or push.

OK
