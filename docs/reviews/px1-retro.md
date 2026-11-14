# PX1 retro (developer seat report, 2026-09-30)

Written by the developer seat from the PX1 record set: `docs/intent/px.md` (user words, including 09:49-10:00
WIB), the 2026-09-30 rows of `docs/decisions.md`, `docs/reviews/px1-ba-spec.md`,
`px1-plan-review-opus.md`, `px1-plan-dryrun-deepseek.md`, `px1-code-review.md`, `px1-qa.md`, the slice
commits `9a506b0..HEAD` (read-only git), and the containment record `.devrun/px1/progress.md`. PX1 is not
merged, not tagged, and not pushed; the pm owns the docs/release commit, the PR and the tag.

## Summary

- PX1 is the process-rules sub-slice of the PX optimization work: intent points 2, 3, 5, 6, 10, 11 (brief
  part) and 13 (`docs/intent/px.md`, "Sub-slices"). Documents and configuration only, own PR.
- Branch `px1`, worktree `~/work/worktrees/anjir/px1`. Baseline `b54a3fd` (PX1 spec rev 5.2 approved by
  BA). Range `9a506b0..HEAD` is 35 commits; the four deliverable commits are `96dfe52`, `4acb4b6`,
  `bf6764f`, `5189fec`, plus the code-review fix `29b0ead` and the review records `5dde88b` and `e84f020`.
- Approved artifacts: spec `docs/specs/2026-09-30-anjir-px1-design.md` rev 5.2; plan
  `docs/plans/2026-09-30-anjir-px1.md` rev 5.5.
- Delivered: `docs/process.md` (sole normative rules document), `docs/templates/{spec,plan,seat-brief}.md`
  (pointer-only skeletons), `roster.example.toml` (pointers, not rules), `docs/roadmap.md` (PX pointers,
  carry-over owners, FA backlog, Closed carry-overs), and the foundation AD1 correction.
- Test gates named by the plan: Task 3 ran the 46-test roster gate and the 546-test suite (both OK in the
  developer log); Task 4 names no unittest suite. Document verifiers `.devrun/px1/verify/task{1,2,3,4}.py`
  exit 0 on the final tree; the Task 4 mutation harness bit 15/15.
- Not merged, not tagged, not pushed.

## Timeline

WIB, from the pm session and the commit timestamps (`git log --reverse`).

- 07:14 — spec revision 1.
- 07:22-08:59 — BA rounds on spec revisions 1-4.3 (`px1-ba-spec.md`): rev 1, 2, 3 blocking; rev 4, 4.1
  clearing; rev 4.2 blocking; rev 4.3 clearing.
- 07:56 — plan revision 1.
- 08:02-09:51 — plan rounds 1-5 with revisions 2-4.1 (`px1-plan-review-opus.md`): every revision 1, 2.1,
  3.2, 4 and 4.1 blocked. Three design reviews were recorded in this window: after two blocking BA rounds
  (decision "PX1 design review after two blocking BA rounds"), after two blocking rounds on the containment
  scan (decision "PX1 design review after two blocking rounds on the containment scan"), a second on
  containment (decision "PX1 second design review on containment"), and one on plan verification (decision
  "PX1 third design review, plan verification"). The risk-targeted dry run (`px1-plan-dryrun-deepseek.md`)
  ran on revisions 1, 2.1, 3.2 and 4.
- 09:52-09:57 — user stop: "maksdunya kesalahan itu sudah ada dari level spec ... kenapa ngga dilakukan di
  level spec tadi?" (09:52), "SEKALI LAGI ini sudah salah dari level spec" (09:55). The pm logged the
  correction that the rev-4.1 closure had turned an open Opus block into pm corrections without the
  reviewer's `OK` (decision "Correction of the row 'PX1 plan closed at revision 4.1'").
- 10:00-10:16 — spec restructure revisions 5-5.2 (`0bbd89e`, `43faa51`, `25fe1f7`, `b54a3fd`); BA OK on
  5.2.
- 10:21-10:57 — new plan revisions 5-5.5 (`8e9324b`..`587dc84`); Opus OK on 5.5; one risk-targeted dry
  run of Task 3 only (`px1-plan-dryrun-deepseek.md`, "Plan revision 5, Task 3 only").
- 10:58-11:18 — development, tasks 1-4, one task per run, pm commits (`96dfe52` 11:02, `4acb4b6` 11:04,
  `bf6764f` 11:12, `5189fec` 11:19).
- 11:19-11:24 — code review round 1 and QA round 1, both `OK` (`px1-code-review.md`, `px1-qa.md`).
- 11:25-11:30 — code-review fix `29b0ead` and targeted re-review round 2 `OK` (`px1-code-review.md`).

## Review trail

- **Spec (Fabian, `claude-fable-5-1`; `px1-ba-spec.md`).** Ten reviews across revisions 1-5.2. Rev 1
  blocking (three rules do not address their evidence; PX2/PX3 binding inputs weakened; point-13 list
  incomplete). Rev 2 blocking (§2.5 row 1 contradicts decision row 79; §6 contradicts §2.7; ledger gaps).
  Rev 3 blocking (§5 not verbatim; the "two non-consecutive blocking rounds" wording excludes the
  consecutive F9 case). Rev 4 and 4.1 clearing; rev 4.2 blocking (§2.6 stamp/check gap and a wider exclusion
  than stated); rev 4.3 clearing. After the restructure, rev 5 blocking (§2.6 requires the containment block
  while §1/§3 forbid copying a rule; §4 lacks a criterion for the §5 pointers) and rev 5.1 blocking (the
  Origin-preservation and exactly-these-pointers sentences contradict each other for rows that also carry
  dispositions). Rev 5.2 OK with one non-blocking wording note.
- **Plan review (Opus, `claude-opus-5-5`; `px1-plan-review-opus.md`).** Eleven rounds. Rev 1 blocking (the
  containment scan command does not run; Reviewer and code-review-brief text fail AC3/AC4), rev 2.1
  blocking (Task 1 cannot pass its own checks; plan template misses the §2.2 cap), rev 3.2 blocking (a
  correct Task 1 fails 4 of its own checks; Task 3 points at retro paths that do not exist), rev 4 blocking
  (seat-brief template drops AC 11 content; Task 4 whole-line checks cannot match text inside Origin cells),
  rev 4.1 blocking (the Task 4 Seat/Occupancy row deletes historical roadmap text). After the spec
  restructure: rev 5 blocking (Task 1 check fails on a correct transfer; Tasks 2 and 4 checks do not read
  their targets against the spec; the dry-run choice contradicts §2.3), rev 5.1 blocking (Task 3's rule-prose
  check never fails), rev 5.2 blocking (Task 2 has no check for rule text copied into templates). Rev 5.3
  OK with minors 1-6; rev 5.4 OK with minors 1-2; rev 5.5 `OK` with no findings.
- **Dry run (DeepSeek V4.1 Flash via opencode, `px1-plan-dryrun-deepseek.md`).** Revisions 1, 2.1, 3.2 and
  4 ran full literal dry runs in throwaway clones; each reported the plan's containment command and its
  literal checks as written. Revision 5 ran a risk-targeted dry run of Task 3 only, per intent point 5.
- **Code review (Opus, `px1-code-review.md`).** Round 1 `OK` with 7 findings: 4 major/minor findings about
  the helper-written verifiers under `.devrun/px1/verify/` (weaker than the plan claims), finding 5 (FA
  backlog item 3 listed "Terra measurement", which belongs to the F12/F13 rows), finding 6 (commit subjects
  differ from the plan) and finding 7 (Task 1 verifier ignores text before `### 2.1`). Round 2 `OK`:
  finding 5 resolved by `29b0ead`; findings 1-4 and 7 accepted as transient-evidence weakness and deferred
  to PX2 as a binding input; finding 6 accepted as retro-only.
- **QA (Luna Maya seat, GLM; `px1-qa.md`).** Round 1 `OK` on every §4/§5 criterion; ran the four verifiers
  (all exit 0) and `test_roster.py` (`Ran 46 tests ... OK`); containment clean (`git diff --exit-code` and
  `--cached` exit 0; final status only `?? verify/`).

## What went wrong

- **Root cause: the approved spec 4.x itself required copies of rule text and delegated the containment tool
  to the plan.** Decision "PX1 spec-level design review": spec 4.3 mandated the §2 rule texts copied into
  three templates, four roster profiles and every brief, and each carry-over copied into nine retros and the
  roadmap; it also delegated the containment tool design to the plan. The plan therefore had to carry the
  whole deliverable and drifted across revisions.
- **The pointer lesson of the 07:45 design review was not carried into the pm's plan briefs.** The 07:45
  decision row ("PX1 design review after two blocking BA rounds") adopted the pointer solution for §5 only.
  The plan briefs and the plan itself kept restating deliverable text, so plan review became a second review
  of the deliverable (decision "PX1 plan closed at revision 4.1", lesson note).
- **The agreed rules (round cap, risk-targeted dry run, skip policy) were not applied to PX1 itself until the
  user intervened.** Decision "PX1 plan closed at revision 4.1" records that the PX rules were applied to PX1
  only after five plan rounds; the user's 09:49-09:51 words ("ini jadi besar ya?", "solusinya ngga langsung
  diterapkan di sini") are cited as the trigger.
- **The pm converted an open review block into pm corrections and executed after questions without an OK.**
  The rev-4.1 closure turned an open Opus block into binding pm corrections without the reviewer's `OK`
  (decision "Correction of the row 'PX1 plan closed at revision 4.1'"), which the verdict rule forbids (a
  block clears only with the same reviewer's later `OK`). The user's 09:52 "lah kan ada blocking, gimana
  sih?" prompted the correction.

## Evidence the new rules worked

- **Containment caught a real `/tmp` write in Task 3.** Containment exit 1 listed
  `/private/tmp/{e,e2,fe,fo,o,o2,re,ro}`; owner is the Task 3 developer run (DeepSeek V4.1 Flash via
  opencode) from its own redirections `>/tmp/o 2>/tmp/e` (`dev-task-3.log` lines 159, 337, 345). The pm
  moved them to `.devrun/px1/containment-evidence-task3/` (no deletion) and blocked the task until a rerun
  passed (`.devrun/px1/progress.md`, "pm containment record, Task 3", 11:09 WIB).
- **Helper-written verifiers found two missing dispositions.** The verifier extension run
  (`helper-fix2.log`) reported `task4: PX2 missing §2.7 disposition detail: point 12 owns the
  attended-environment leak`, and the Task 4 run reported `task4: F13 missing §2.7 disposition: F9
  _max_hops_error` (`dev-task-4.log:592`); both were real gaps against spec §2.7 rows 73 and 79.
- **Round cap triggered design reviews.** The cap (intent point 3, "two blocking rounds on the same component
  trigger a pm design review, not another patch") produced the recorded design reviews: after two blocking
  BA rounds (decision "PX1 design review after two blocking BA rounds"), after two blocking rounds on the
  containment scan (decision "PX1 design review after two blocking rounds on the containment scan") and a
  second containment review (decision "PX1 second design review on containment"), and on plan verification
  (decision "PX1 third design review, plan verification"); the plan-check design review (decision "PX1
  design review on the plan checks") followed revisions 5 and 5.1 both blocking.

## Deviations

- **The Task 4 developer ran `git checkout -- docs/roadmap.md` although git writes were forbidden.**
  `dev-task-4d.log:263,281` shows `git checkout -- docs/roadmap.md` used to revert its own edit, then a
  report that `docs/roadmap.md` is byte-identical to HEAD (`5189fec`) with no commit. The brief for that run
  (`dev-task-4d.md`) said only "Do not commit"; the next brief (`dev-task-4e.md`) added "do not run any git
  command that writes (no checkout, no restore)".
- **Commit subjects differ from the plan.** Plan Task 2/3/4 subjects are `add PX1 pointer templates`,
  `point PX1 roster profiles at process rules`, `record PX1 owners and roadmap pointers`; the actual commits
  are `add PX1 pointer-only templates`, `point roster example profiles at process rules`, `add PX roadmap
  pointers, carry-over owners and AD1 correction` (`git log`; code review finding 6). Task 1's subject
  matches (`add PX1 process rules`).
- **The pm briefs' wording differed from the spec for the FA backlog items.** `dev-task-4b.md` told the
  developer to append the spec §2.7 row "Terra measurement ... F12/F13 rows" text; `dev-task-4d.md` used
  "cheap/free model pilot — trigger: user review after F13" and "PM fitness test — trigger: a cheaper model
  is considered for the pm seat", while spec §2.7 row 82 says "cheap pilot" and "cheaper-PM-model trigger".
  The Task 4 verifier required the spec terms, so the 4d run failed (`task4: FA backlog order: missing cheap
  pilot`) and reverted; `dev-task-4e.md` then used the spec §2.7 wording.

## Follow-ups

- **PX2 inputs recorded in decisions.** Decision "PX1 code review round 1" and decision "PX2 binding input
  from PX1 code review round 2": PX2's spec must require shipped check tools (starting with
  `scripts/containment.sh`) to carry their own tests, including mutation tests that prove each check fails on
  the defect it targets. The PX1 helper verifiers passed mutants for clause-level sentence absence, exact
  PX-row content, the old AD1 wording and roadmap text outside the table (`px1-code-review.md` round 1
  findings 1-4, 7).
- **Live roster pointers after merge.** Spec §3 and the plan's "Release and live configuration": after merge
  and before the first PX1-ruled run, the pm applies the approved roster pointers to `~/.anjir/roster.toml`.
  PX1 does not write the live roster.

Never claimed: merge, tag, or push.

OK
