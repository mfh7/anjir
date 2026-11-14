# PX1 process rules — design specification, revision 5.1

**Status:** proposed
**Slice:** PX1 — process rules
**Authority and inputs:** docs/intent/px.md, especially table **“The 13 points”**, and the last docs/decisions.md row, **“PX1 spec-level design review”**, bind this revision. Applicable earlier decisions remain “Code-review fix routing”, “PX1 per-task commit”, “Correction of the pm row ‘PX1 skip policy, OK with minors’”, “PX1 rev 2 BA pm questions 2-5”, “PX1 second design review on containment”, and “PX1 spec 4.2 BA findings 1-5 (containment effect check)”.
**Scope:** PX1 changes documents and configuration only. It creates no product, test, or script source; scripts/containment.sh and its tests belong to PX2.

## 1. Intent, facts, and limits

PX1 makes the approved process rules usable without reproducing them in templates, profiles, briefs, plans, or retrospectives. The user decision identifies duplication of rules and carry-over dispositions as the source of drift and repeated plan-review rounds.

**Verified fact:** revision 4.3 contains the approved wording for points 2, 3, 5, 6, 10, 11 (brief part), and 13.
**Invariant:** after PX1, docs/process.md is the sole normative repository document for these rules. A template, profile, brief, plan, roadmap, retrospective, decision, or other repository document may point to a process section but must not copy, paraphrase, or restate its rule content.
**Transfer limit:** this specification is the source for the one PX1 transfer in §2. It is not an additional live rules document after that transfer; docs/process.md is authoritative.

## 2. One transfer into docs/process.md

The PX1 implementer creates docs/process.md and transfers each subsection below, section by section, under the matching heading. The transferred text is the rule content approved in revision 4.3, except §2.6 and §2.7 implement the revision-5 binding changes stated below. No repository artifact other than this transfer may copy these rules.

### 2.1 Threat model and review boundary (point 2)

The component owner states the model boundary before a review begins: the component, asserted threat or failure model, source that establishes the model, and requirements in and out of scope. A finding outside that stated model is non-blocking. The reviewer records its model boundary and source; only a decision or user-approved scope makes such a finding a requirement.

### 2.2 Review-round cap and design review (point 3)

A component is one logical responsibility: a production module, test helper or module, specification section, plan task or commit, or release-document set. Every reviewer who raises a blocking finding names the component. A renamed file, helper, or reviewer does not reset the count; a recorded new responsibility does.

Two blocking rounds on the same component, consecutive or not, across all reviewers require a PM design review before another patch. The PM records the component, both finding identifiers and revisions, shared invariant, alternatives, selected approach and reason, required change, and verifier and mutation evidence. Terra routing follows the 2026-09-30 “Code-review fix routing” decision after the first code-review block; the PM does not defer the design review.

### 2.3 Risk-targeted dry run (point 5)

For every planned commit, the plan author declares the smallest mutation set that independently removes, reverses, or bypasses every changed acceptance property. The plan author names target, edit, focused command, expected failure, revert, and passing rerun for every mutation. The dry-run reviewer uses python3 by default and python3.12 only for an interpreter-specific changed property. The plan author retains unmutated suite gates for product, test, and test-count commits, and specifies only planned document or configuration checks for documentation or configuration commits. The author does not require a full mutation-by-two-interpreters cross-product unless the specification identifies the interpreter-specific property and both commands.

### 2.4 Developer checkpoints and resume (point 6)

Each implementation task produces one commit. The developer implements exactly one approved task and stops. The PM reviews the tree, runs the host gate, and makes the task commit. The developer does not make a commit under the 2026-09-30 “PX1 per-task commit” decision. The PM treats review and QA fixes as numbered tasks and commits.

At the start, after interruption, and after every task, the developer records the approved plan revision, task number and title, expected subject, HEAD, git status --short excluding .devrun/, completed commits, active task, and next task in .devrun/<slice>/progress.md. On resume, the PM records whether partial task work is retained or discarded, with inspected paths and evidence. The PM commits only complete parseable work. The PM records blocking: when the record is missing, the next task is unknown, HEAD is unexpected, or a product change is unaccounted for.

### 2.5 Fixed verification-skip policy (point 10)

Before omitting a gate, the PM records the applicable row and evidence in the review or QA record.

| Changed after an earlier gate | Required action | Required record |
| --- | --- | --- |
| Only tests or docstrings changed, and no product behaviour, contract, commit boundary, or discovered test-count change exists. | The code-review seat performs a targeted review of the changed lines. The QA seat does not rerun QA. | The PM records the base QA commit and verdict, diff range, reviewer, and verdict. |
| A product contract or behaviour changed. | The QA seat performs targeted QA that covers the changed contract. | The PM records the changed contract, target command or cases, and QA verdict and commit. |
| A commit boundary or discovered test count changed. | The dry-run reviewer performs a literal dry run of the affected plan revision from the affected boundary. | The PM records the old and new boundary or count and the dry-run revision and verdict. |
| Any other change occurred. | The original reviewing seat performs a targeted review of the changed lines. | The PM records the paths and lines and the earlier and new verdicts. |

The PM applies every applicable row. When classification is uncertain, the PM applies the fourth row and records classification uncertain. The PM does not create an “OK with minors applied as written” exemption. The 2026-09-30 correction of the earlier same-date “no re-review” phrase binds this rule.

### 2.6 Standard brief and containment (point 11 brief)

This section is the sole location of the containment block. A brief's **Scope and writable root** section carries only its concrete `worktree-root`, `.devrun/<slice>/` path, and, for a reviewer, QA, or dry-run seat, detached-copy path, plus a pointer to this section. Those concrete value lines are the named brief fields that substitute the corresponding placeholders below; PX2's brief scan reads those value lines. A brief does not copy this block.

The containment block is:

> The run operator works only in <worktree-root>. A run that works in the slice worktree stores logs, temporary files, progress records, and mutation evidence under <worktree-root>/.devrun/<slice>/. The run operator does not write to another worktree, a parent path, .., /tmp, or /private/tmp, except that a reviewer, QA operator, or dry-run operator writes only to the PM-owned detached copy at <pm-scratchpad>/<seat>-<slice>-<n>. The detached-copy exception applies when the PM scratchpad is under /tmp or /private/tmp. The run operator passes < /dev/null to a headless command that could read standard input. The run operator uses git -C <path> instead of cd in a chained command. A reviewer, QA operator, or dry-run operator uses the detached copy as its only writable tree and never uses the developer worktree. On a blocked command, the run operator reports blocked: <reason> and stops.

The PM stores every developer, review, QA, and dry-run seat brief under .devrun/<slice>/briefs/, and touches .devrun/<slice>/run-start before each run. The PM runs the containment check after every developer, review, QA, or dry-run seat run, before touching the next run-start stamp, and again before every task commit. Exit 1 blocks the task; before any override the PM records every listed path and its owner. Missing inputs or a check error block the task without fail-open. The check excludes the whole harness directory /private/tmp/claude-501. Under the honest-mistake threat model, a write into another session's scratchpad or another seat's detached copy is an accepted gap. Its declared reach is the brief value lines, /private/tmp, and the directory next to the worktree; a ../../x write beyond that reach and a $TMPDIR write under /var/folders/... are accepted gaps. Run logs are not text-scanned; the check observes the stated effects and the PM's existing staged/untracked-path comparison catches stray files inside the worktree. The PM uses a repository-relative Git path rather than realpath for a deleted or renamed path, and records developer-worktree status and HEAD after every review.

The executable implementation is not PX1 scope. PX2 creates scripts/containment.sh, with tests, from the pm-tested command described by “PX1 second design review on containment” and “PX1 third design review, plan verification”. PX2 also owns .devrun/ in .gitignore.

### 2.7 Carry-over ledger discipline (point 13)

A carry-over is every unresolved action, deferred work item, future-slice assignment, open review note, or stale order or release statement identified by the F3–F11 retrospectives, roadmap, and cited decisions. The PX1 implementer records each disposition only in docs/roadmap.md: an owning row gives the owner slice and date, or an ordered FA backlog row gives the disposition. The owner row's request date, or the date a new disposition is added, satisfies the date. The implementer does not use “later”, “candidate”, or “deferred” alone. Retrospectives receive no carry-over or stale-statement annotations.

### PX1 carry-over disposition work list (not transferred to docs/process.md)

| Carry-over | Required docs/roadmap.md disposition |
| --- | --- |
| F3 Z.ai bug; F4 attended-environment leak; F7/F8 lint minor. | PX2 owning row; point 12 owns the attended-environment leak. |
| Foundation AD1 and section 4 wording. | PX1 owning row: correct AD1 to the section 4 external-source and presentation-adjacent helper boundary. |
| F4 facade adapters shadowing. | F13 row after F12. |
| F4 duplicate-definition scanner; F5/F7 scanner gaps; F9 guard exclusions and allow-list; F11 call_kwargs note. | PX2 row, superseded by point 1; scanners frozen. |
| F5 extend, waive, adopt; F6 paired HTTP writes/error normalization and non-Claude register; F7 conversation, resend, watcher parity, identity mismatch; F10/F11 unkeyed wrap, offer watcher, Codex and terminal principals, loopback restriction. | Ordered FA backlog rows, in the decision-recorded principal and write-authority order. |
| F9 reads. | F12 row after PX3. |
| F9 _max_hops_error, parsing, validation, _connect_any, _caller_ident, main, wrap_main; F11 file=None. | F13 row after F12. |
| F10/F11 _send_profile. | Ordered backlog row for Seat/Occupancy; date or trigger required. |
| /tmp/f7cr_* copies. | Closed roadmap disposition: the 2026-09-30 check found no copies. |
| Terra measurement, cheap pilot, PM fitness. | F12/F13 rows for PX3 measurement; ordered FA backlog rows for user review after F13 and the cheaper-PM-model trigger. |

## 3. Required locations and pointers

PX1 creates docs/templates/spec.md, docs/templates/plan.md, and docs/templates/seat-brief.md. They contain only the following skeleton headings and short pointers to docs/process.md; they do not contain a process rule.

| File | Required headings | Required short pointers |
| --- | --- | --- |
| docs/templates/spec.md | Outcome and invariants; Ownership and boundaries; Acceptance criteria; Open questions; Change log. | §2.1 and §2.7. |
| docs/templates/plan.md | Revision log; Baseline and gates; one heading per commit; Mutations; Final cross-check. | §2.2, §2.3, §2.4, §2.5, and §2.6. |
| docs/templates/seat-brief.md | Scope and writable root; Required checks; Reporting; Verdict; Code-review brief. | Required checks names Developer → §2.4 and §2.6; QA → §2.5 and §2.6; code review → §2.1, §2.2, and §2.6; dry run → §2.3 and §2.6; every seat → §2.6. |

roster.example.toml retains the exact seat set {dev, qa, reviewer, pm}, nonempty nickname and position, profiles longer than 200 characters, and all banned-word constraints required by tests/test_roster.py. Each profile retains its persona text, drops embedded process-rule text, and adds only a short pointer appropriate to its seat: Dev → §2.4; QA → §2.5; Reviewer → §2.1 and §2.2; PM → §2.2, §2.4, and §2.6. No headless seat enters the roster. PX1 does not write ~/.anjir/roster.toml; after merge, the PM applies these roster.example.toml pointers to the live roster before the first PX1-ruled run.

PX1 updates docs/roadmap.md, docs/decisions.md, and the foundation design for the AD1 correction. It does not update F3–F11 retrospectives for carry-overs or stale-order statements. In docs/roadmap.md, ordered FA backlog rows are a numbered list headed **“FA backlog (ordered)”** directly below the ledger table, ordered by the decision-recorded principal and write-authority order. Existing Origin text of every touched non-PX roadmap row remains; dispositions are appended. PX1–PX3 rows follow §5.

## 4. Acceptance criteria

Each criterion is verified by reading the named single file against this specification; none requires matching copied rule text elsewhere.

| Point or deliverable | Single-file criterion |
| --- | --- |
| Point 2 | docs/process.md contains §2.1 with the threat-model boundary, four declared fields, and non-blocking/record rule. |
| Point 3 | docs/process.md contains §2.2 with component identity, two-round cap, and PM design-review record. |
| Point 5 | docs/process.md contains §2.3 with per-commit mutation, interpreter, exception, and rerun rules. |
| Point 6 | docs/process.md contains §2.4 with one-task stop, PM commit, checkpoint, and resume rules. |
| Point 10 | docs/process.md contains §2.5 with all four skip-policy rows and the correction. |
| Point 11 brief | docs/process.md contains §2.6 with containment, PM check cadence, blocking result, reach, and PX2 executable-check boundary. |
| Point 13 | docs/process.md contains §2.7's ledger rule; docs/roadmap.md contains every PX1 carry-over disposition in the work list above in an owning row with a slice/date or in the ordered FA backlog. |
| Spec template | docs/templates/spec.md has its five headings and only pointers to docs/process.md §2.1 and §2.7. |
| Plan template | docs/templates/plan.md has its five headings and only pointers to docs/process.md §2.2–§2.6. |
| Seat-brief template | docs/templates/seat-brief.md has its five headings and Required checks names the assigned per-seat sections in §3, with no copied rule text. |
| Roster profiles | roster.example.toml has the required four profiles, each above 200 characters and compliant with tests/test_roster.py, with only its assigned docs/process.md pointer. |
| Carry-over owners | docs/roadmap.md contains every disposition in the PX1 work list above in an owning row with its request/addition date or in the ordered FA backlog. |
| AD1 correction | The foundation design file corrects AD1 to the §4 external-source and presentation-adjacent helper boundary. |

## 5. Binding intent pointers for PX1, PX2, and PX3 roadmap rows

The PX1 implementer replaces existing PX1, PX2, and PX3 roadmap descriptions with pointers, not copied or paraphrased intent text. Slice code, title, dates, worktree/commit, and PR/version fields remain. Each named PX row contains exactly its listed pointers plus the appended work-list dispositions that the work list assigns to that row, and nothing else.

| Owner | Required binding pointers | Roadmap-row criterion |
| --- | --- | --- |
| PX1 | docs/intent/px.md table “The 13 points” rows 2, 3, 5, 6, 10, 11, and 13; “Sub-slices”; and docs/decisions.md “PX1 spec-level design review”. | docs/roadmap.md PX1 row contains exactly these pointers plus the appended work-list dispositions that name PX1, and nothing else. |
| PX2 | docs/intent/px.md table “The 13 points” rows 1, 7, 8, 11, and 12; “User answers to BA PX1 rev 1 questions”; docs/decisions.md “PX2 scope additions recorded so far”; “PX1 spec-level design review”; “PX1 second design review on containment”; and “PX1 third design review, plan verification” for scripts/containment.sh plus tests. Sequence pointers: docs/intent/px.md “Sub-slices” and “Order after PX”, including the FH annotation, and docs/decisions.md “FH order and config persistence revised”. | docs/roadmap.md PX2 row contains exactly the union of these lists plus the appended work-list dispositions that name PX2, and nothing else. |
| PX3 | docs/intent/px.md table “The 13 points” rows 4 and 9. Sequence pointers: docs/intent/px.md “Sub-slices” and “Order after PX”, including the FH annotation, and docs/decisions.md “FH order and config persistence revised”. | docs/roadmap.md PX3 row contains exactly the union of these lists plus the appended work-list dispositions that name PX3, and nothing else. |

## 6. Unresolved questions

None. This revision creates no product or authority decision.

## 7. Revision 5 change log

Following docs/decisions.md **“PX1 spec-level design review”**, revision 5 replaces repository-wide rule copies with one normative docs/process.md transfer; reduces templates and roster profiles to headings and short section pointers; confines carry-over owners and dispositions to docs/roadmap.md; removes retro and stale-statement annotations; keeps the carry-over ledger as the process checklist; and moves the executable containment check and its tests to PX2 while retaining the containment rule and PM check in the process document.

## 8. Revision 5.1 change log

1. Finding 1: briefs now carry only their concrete scope values and a §2.6 pointer; the containment block and its placeholder definitions remain only in §2.6, and PX2 scans those value lines.
2. Finding 2: every §5 roadmap row now has the single-file pointer criterion.
3. Finding 3: PX1 now has its required pointer list and roadmap criterion.
4. Finding 4: §2.7 transfers only the rule; the disposition table is explicitly this spec's PX1 work list.
5. Finding 5: the seat-brief template names the required sections per seat, and the PM applies roster pointers after merge.
6. Finding 6: the ordered FA backlog has its named, numbered location and ordering key in the roadmap.
7. Finding 7: roster profiles retain persona text, remove embedded rules, and add their assigned pointer.
8. Finding 8: an owner-row request date or a newly added disposition date satisfies the required date.
9. Finding 9: touched roadmap rows preserve Origin text and append dispositions.
10. Finding 10: every criterion is read from its named file against this specification.
11. Finding 11: PX2's containment pointer list cites both containment design-review rows.

## 9. Revision 5.2 change log

Sequence pointers sit in the same PX2/PX3 row, “exactly” means the union of both lists for that row, the retain-Origin sentence applies to non-PX rows, and each named PX row permits only its listed pointers and assigned appended work-list dispositions.
