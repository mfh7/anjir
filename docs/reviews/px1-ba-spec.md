# PX1 BA spec review (Fabian, claude-fable-5-1)

## Revision 1 (2026-09-30 07:22-07:26 WIB, copy `ba-px1-1`, headless `claude -p --permission-mode plan`)

PX1: blocking: three rules do not address the failure their evidence shows (2.6 pre-commit check, 2.4 resume, 2.1 out-of-model findings), the PX2/PX3 binding inputs weaken intent points 1, 7 and 8, and the point-13 carry-over list is incomplete.

Nothing was executed; the claims about command behaviour in finding 1 come from reading, not a run.

## Blocking

**1. The 2.6 pre-commit check cannot detect the failure it exists for.**
- Evidence: intent `px.md:55` (F11 logs to `/private/tmp`), `decisions.md:46` (`/tmp/f7cr_*` scratch copies), spec `:130`, `:134`.
- The command tests staged paths only. The spec itself says a staged path outside the worktree cannot be committed, so the check always passes. The recorded incidents were unstaged writes outside the tree.
- "An absolute or `..` path named in a log/brief is blocking" has no procedure.
- `realpath` on a staged deletion or rename probably reports "unresolvable" and blocks a legitimate commit (not run).
- Required: define a check on what seats actually wrote or ran (for example, scan the run's `.devrun/<slice>/` logs and brief for paths outside the root), with exact command and pass condition. State behaviour for deleted paths.

**2. The 2.4 resume rule does not resolve the F6 failure and contradicts itself.**
- Evidence: `f6-retro.md:66-73`, `decisions.md:48`, spec `:94-99`.
- F6 stopped mid-task with uncommitted, non-parsing work. The spec allows a worktree "clean except the stated active task", then makes any "uncommitted product file" `blocking:`. It names no one to resolve the block and no action for the partial work.
- Since F9 the developer harness (Codex) cannot commit; the pm stages and commits. The spec does not say who makes the per-task commit or that the developer run stops after each task.
- `.devrun/` stays untracked until PX2, so `git status --short` is never clean under this rule.
- Required: state the committer per task, the mid-task procedure (owner, keep or discard, evidence), and exclude `.devrun/` from the cleanliness test.

**3. The 2.1 threat model does not bind the seat that caused the F9 rounds.**
- Evidence: `decisions.md:72`, research `:48`, spec `:41-52`, `:198`.
- F9 rounds 3-5 came from the code reviewer finding new forms. The rule lives only in the spec template and binds BA and plan review.
- It does not say how a code-review finding outside the stated model is classified.
- Field (d) allows a "static" check, while decision `decisions.md:76` says new slices add no per-slice static scanner.
- The sentence at `:47-48` says an exclusion is a verified test use or an unresolved question. Decisions `:72-73` exclude forms precisely as deliberate evasion.
- Required: add the out-of-model rule (non-blocking, recorded) to the code-review brief and Reviewer profile. Align (d) with the no-new-scanner decision. Rewrite the exclusion sentence.

**4. The §5 binding inputs weaken intent points and are recorded in the wrong place.**
- Evidence: intent `px.md:45,51,52,66`, spec `:207-218`, roadmap `:68-69`.
- Point 1 drops "deletion needs its own user OK".
- Point 7 drops "not in the spec" and "plans call the script instead of hand-written rebase blocks".
- Point 8 drops "mandatory spec input".
- PX3 drops "must land before the first proof slice" and "runs under PX1 rules and PX2 tooling".
- "The roadmap rows MUST copy" names no actor, and §3 lists no such roadmap edit. PX2/PX3 authors read the roadmap rows and `px.md`, not this spec.
- Required: copy each intent row verbatim. Make the roadmap PX2/PX3 row update a PX1 deliverable with its own criterion.

**5. The 2.7 carry-over list is incomplete, and PX1-AC5 cannot be verified.**
- Evidence: spec `:145-157`, `:202`. "Carry-over in scope" is undefined, and AC5 omits the F3 and F5 retros.
- Missing items:
  - `f3-retro.md:21` `capacity.sh` Z.ai bug, which open question 1 leaves unowned against point 13.
  - `f5-retro.md:28-29`: `extend`/`waive`/`adopt` operations (also `decisions.md:19`) and the structural-test gaps.
  - `f4-retro.md:30` facade `adapters` name shadowing.
  - `f7-retro.md:126` F8 lint minor.
  - `f11-retro.md:185-187` code-review open notes.
  - `f9-retro.md:198` `_max_hops_error`.
  - `decisions.md:52` `_connect_any` and `_caller_ident` until F13.
  - `decisions.md:46` `/tmp/f7cr_*` copies awaiting user approval.
  - `decisions.md:16` PM fitness test deferred.
  - `decisions.md:75` Terra rule to be measured and withdrawn, and cheap/free model pilot "candidates" (`px.md:19-21`).
- Stale statements not listed for update: "Seat/Occupancy after F9" in `f9-retro.md:195`, `f11-retro.md:184` and roadmap `:70`.
- Required: define carry-over scope, enumerate all retros F3-F11, and add every item above with an owner or mark it for a user decision.

## Major

**6. FA backlog 1 contradicts the scanner freeze.**
- Evidence: spec `:32-33`, `:149`, `:156`; `decisions.md:76`.
- It schedules hardening of scanners that invariant 3 freezes and PX2 point 1 replaces. FA is the principals slice, so structural-test hardening does not fit its scope. See user question 1.

**7. Rules do not reach the seats that need them.**
- Evidence: spec `:165-176`, `roster.example.toml`, `tests/test_roster.py:394-404`.
- The example roster has only dev, qa, reviewer and pm. Spec author, BA, plan author and plan review have no profile.
- A test fixes the seat set to those four, requires profiles over 200 characters, and bans words including "Codex", "Claude", "Opus", "Terra" and "Fabian". The spec does not state these constraints, so a profile edit can break the no-test-change invariant.
- `diff -u` against the live roster is not a usable check, because seats and names differ.
- Required: state the test constraints, require every seat brief to cite its template path, and replace the diff with a per-clause check.

**8. 2.2 narrows the round cap and leaves a judgment call.**
- Evidence: intent `px.md:47`, spec `:56-69`, `decisions.md:75`.
- "For one reviewer" and "consecutive" are not in the intent. A reviewer reroute or an intervening round resets the count.
- The reviewer may name a module or a helper, so renaming the component each round avoids the cap.
- Order against the Terra routing rule, which fires at the same moment, is not stated.
- §3 omits 2.2 from the location map, while AC2 puts it in the plan template.
- Required: count per component across reviewers, fix the granularity, state the sequence with Terra routing, and place the rule in the review brief.

**9. Points 3, 5, 6 and 10 are merged into one criterion.**
- Evidence: spec `:183-199`. PX1-AC2 covers all four and checks only that text exists.
- No criterion covers the live roster application or the `decisions.md` rows.
- Required: one criterion per point, each with a verification step.

**10. PX1-AC6 fixes the version in the spec.**
- Evidence: spec `:203`, intent `px.md:51`, `decisions.md:63`, `CHANGELOG.md:3-4`, roadmap `:57`.
- A patch bump is correct for a docs change. Fixing 0.17.2 in the spec repeats the PR #11 failure.
- Required: "patch bump; 0.17.2 only if no release merges first; confirmed at the release step".

**11. 2.5 row 3 does not name the artifact.**
- Evidence: spec `:109`, `decisions.md:30,59,66,70`.
- A code-review fix that adds a test changes the count after development; "new literal dry run" of a plan is undefined there.
- Four of the cited ad hoc rows applied OK-with-minors without re-review. The spec does not say which row covers that case.

## Minor

**12.** 2.3 "the interpreter that the changed test or code actually executes" (`:80-81`) fits both interpreters. Name a default.

**13.** The 2.6 block forbids `/private/tmp` and `/tmp` (`:122`), yet this review's detached copy is under `/private/tmp`. "Its own `.devrun/<slice>/`" does not say under which root. The F4 stdin rule (`f4-retro.md:23`, `< /dev/null`) is absent.

**14.** PX1-AC4 (`:201`) has QA record 546, but the sandbox run ends with 33 errors. State that the pm host run is the gate. The spec command adds `UV_CACHE_DIR`; the pm baseline does not.

**15.** The AD1/§4 correction is owned by PX1 (`:147`), but the foundation design file is missing from §3. Row `:157` deletes retro text; annotate it instead.

## Confirmed

- Points 2, 3, 5, 6, 10, 11 (brief) and 13 each have a PX1 section; no point is absent from the §4 table.
- The spec scope is documents and config only, subject to finding 7.

## Questions for the user (via pm)

1. Scanner-gap carry-overs from F4-F8 and F9: close them as superseded by PX2 point 1, or keep a hardening backlog? If kept, under which owner?
2. Who owns the `scripts/capacity.sh` Z.ai fix, and when?
3. Cheap/free model pilot and the Terra-rule measurement: owner slice and trigger?
4. May the `/tmp/f7cr_*` reviewer copies be deleted?
5. Is the deferred PM fitness test still wanted, and where in the order?

## Questions for the pm

1. Who commits per task under the Codex harness?
2. Does "OK with minors applied as written" need a targeted re-review under 2.5 row 4?

## Revision 2 (2026-09-30 07:31-07:34 WIB, copy `ba-px1-2`, headless `claude -p --permission-mode plan`)

PX1: blocking: §2.5 row 1 contradicts decision row 79, which PX1-AC10 uses as its reference; §6 still declares unresolved what §2.7 resolves; the point-13 ledger drops the AD1/§4 correction and closes the F4 `adapters` shadowing under a decision that does not cover it.

Read-only review; nothing executed except `ls`/`grep`. Twelve of 15 findings are resolved. All paths are under `docs/` unless stated.

## Status of revision-1 findings

| # | Status | Evidence |
| --- | --- | --- |
| 1 | Partly | Scan of `.devrun` logs and brief added, deleted/renamed paths handled (spec `:74`, `:76`). Command deferred to plan; pass condition conflicts with itself, see N4. |
| 2 | Resolved | Spec `:49-53`, decision `decisions.md:78`. |
| 3 | Resolved | Spec `:27-31`. Criterion gap, see N5. |
| 4 | Resolved | §5 rows 1, 4, 7, 8, 9, 12 and sequence rows match intent `px.md:45-56,65-66` by reading. Roadmap edit is a deliverable (spec `:118`). Criterion gap, see N5. |
| 5 | Partly | Scope defined (spec `:80`); most items present. Two gaps, see N3. |
| 6 | Resolved | Spec `:17`, `:88`; `decisions.md:80`. |
| 7 | Resolved | Spec `:114` matches `tests/test_roster.py:390-404`; per-clause check `:116`. Minor remainder, see N6. |
| 8 | Resolved | Spec `:35-39`. |
| 9 | Resolved | One criterion per point (spec `:122-136`). |
| 10 | Resolved | Spec `:19`, `:140`. |
| 11 | Partly | Artifact named (spec `:63`); OK-with-minors rule added but contradicts its decision, see N1. |
| 12 | Resolved | Spec `:45`. |
| 13 | Partly | `< /dev/null` added (spec `:72`). Reviewer copy root still unclear, see N4. |
| 14 | Resolved | Spec `:138`. |
| 15 | Partly | Annotation replaces deletion (spec `:82`, `:98`). AD1/§4 row dropped, see N3. |

## New findings

**N1 (blocking). §2.5 row 1 contradicts decision row 79.**
- Evidence: spec `:61` requires "targeted code re-review of changed lines" for a test/docstring-only change. `decisions.md:79` says "test/docstring-only -> no re-review". Intent `px.md:54` says only "no QA rerun".
- Spec `:66` and AC10 (`:133`) both cite row 79, so AC10 cannot pass as written.
- Required: pm selects one rule; spec row 1 and the decision row then carry the same text.

**N2 (blocking). §6 contradicts §2.7.**
- Evidence: spec `:160-162` lists three unresolved items. Spec `:92`, `:97`, `:86`, `:100-101` give their dispositions from `decisions.md:81-82`.
- Spec `:5` cites rows 75–80 only, while §2.7 relies on rows 81 and 82.
- Required: close or remove §6 items 1–3; extend the authority line to rows 81–82.

**N3 (blocking). Ledger gaps against the §2.7 scope definition.**
- `decisions.md:14`: foundation AD1/§4 wording "to be corrected in a later docs change". Revision 1 owned it; revision 2 has no row. Change log item 15 (spec `:180`) leaves it conditional. Whether the foundation text is already corrected is not verified.
- `f4-retro.md:30`: the facade module-level name `adapters` shadows about 18 locals. Spec `:88` closes it as a scanner gap. `decisions.md:80` covers static-scanner gaps only; the shadowing is product code.
- `f6-retro.md:96-98`: non-Claude registration "has no owner slice". Spec `:90` assigns FA without a cited decision.
- `decisions.md:52`: `_connect_any` and `_caller_ident` are not named; spec `:94` covers them only through `wrap_main`.
- Required: add a row with owner for AD1/§4 and for the shadowing; cite a decision for the FA assignment; name the two helpers in the F13 row.

**N4 (major). §2.6 pass condition and reviewer root.**
- Spec `:74` requires zero output, yet allows mentions of the root, `.devrun`, and historical citations. The brief's own block (`:72`) contains `/tmp`, `/private/tmp` and `..`, which the allow-list omits.
- Spec `:72` puts the reviewer copy under `<worktree-root>/.devrun/<slice>/` and also says it never uses the developer worktree. Which root is meant is not stated.
- Current practice places review copies under `/private/tmp/.../scratchpad`, which the block forbids.
- Required: state the pass condition as "no unlisted match", add the block text to the allow-list, and define the reviewer root.

**N5 (minor). Criteria do not cover all stated placements.**
- AC2 (`:125`) checks `templates/spec.md` only; spec `:31` also binds the code-review brief and Reviewer profile.
- §5 rows 11, "PX2 sequence" and "PX3 sequence" (`:153-156`) have no roadmap-copy criterion. Row 11 names PX2 as sole owner; intent `px.md:55` splits it PX1 + PX2.
- The `capacity.sh` fix is new PX2 scope (`px.md:76`) but is absent from §5.

**N6 (minor). Roster clauses and seat table.**
- Spec `:114` says "four roster-profile clauses" without stating which rule goes to which seat.
- The §3 table (`:107-112`) omits QA and PM, though spec `:70` binds every brief.

## Questions for the user (via pm)

None new.

## Questions for the pm

1. Test/docstring-only change: targeted code re-review or none?
2. Owner and trigger for the AD1/§4 foundation correction, and is it already done?
3. Owner for the F4 facade `adapters` shadowing cleanup?
4. Which decision assigns non-Claude registration to FA?
5. Where do reviewer and QA detached copies live, given the harness scratchpad is under `/private/tmp`?

## Revision 3 (2026-09-30 07:41-07:43 WIB, copy `ba-px1-3`, headless `claude -p --permission-mode plan`)

PX1: blocking: §5 is labelled verbatim and AC `:111` requires a byte-for-byte roadmap copy, but §5 paraphrases the intent and again drops "not in the spec" from point 7 (regression of rev 1 finding 4); §2.2 says "two non-consecutive blocking rounds", which literally excludes the consecutive F9 case the cap exists for.

Read-only review; only `ls`/`grep`/`find`/`sed` were run. Paths are under `docs/` unless stated.

## Status of N1-N6

| # | Status | Evidence |
| --- | --- | --- |
| N1 | Resolved | Spec `:53`, `:58` match `decisions.md:83` and intent `px.md:54`. Criterion `:116` cites the correction. |
| N2 | Resolved | §6 `:142` is empty. Authority line `:5` adds the later rows; rows 80-82 are cited inline (`:17`, `:74`, `:82`, `:87`). |
| N3 | Resolved | AD1 row `:76` plus §3 `:94` and criterion `:118`; `decisions.md:84` (a) confirmed against foundation spec `:89`. Shadowing to F13 `:77`. FA assignment cited `:80`. Helpers named `:84`. |
| N4 | Partly | Pass condition and allow-list `:66`, reviewer root `:64`, `decisions.md:84` (d). Remainder in R4. |
| N5 | Partly | Placements covered `:112`; both PX2 additions are in §5 `:131-132`. The roadmap-copy criterion now copies non-verbatim text, see R1. |
| N6 | Resolved | Seat table `:96-101`; four clauses per seat `:103`. |

## Status of partly-resolved revision-1 rows

| # | Status | Evidence |
| --- | --- | --- |
| 1 | Resolved | Scan target, pass condition, allow-list and deleted/renamed handling at `:66`. Command deferred to the plan is acceptable with the pass condition fixed. |
| 5 | Resolved | Scope `:70`; ledger `:74-90` covers the rev 1 and N3 items. |
| 11 | Resolved | Artifact `:55`; OK-with-minors `:58`. |
| 13 | Partly | `< /dev/null` and copy root `:64`. Wording conflict remains, see R4. |
| 15 | Resolved | `:70`, `:76`, `:94`. |

## New findings

**R1 (blocking). §5 is not verbatim; regression of rev 1 finding 4.**
- Spec `:127` drops "to merge, not in the spec" from intent `px.md:51`. This is the PR #11 clause.
- Spec `:128` drops "(script or CBM)" from `px.md:52`.
- Spec `:130` drops "(`anjirlib/core/handoffs.py:445`; 3 tests fail otherwise)" from `px.md:56`.
- Spec `:129`, `:134-136` reword `px.md:48`, `:53`, `:55`, `:66`.
- Criterion `:111` and `:138` make the roadmap copy this text byte-for-byte, so the loss reaches PX2 and PX3 authors.
- The point column of `:111` omits point 11, both PX2 additions and the sequence rows.
- Required: copy each intent row character-for-character. Make `:111` list every §5 row.

**R2 (blocking). §2.2 cap wording excludes the evidence case.**
- Spec `:35` says "Two non-consecutive blocking rounds". Intent `px.md:47` says "two blocking rounds on the same component"; its evidence is F9 rounds 3-5, which are consecutive.
- The text goes into the plan template and seat brief as written (`:113`).
- Required: "two blocking rounds, consecutive or not".

**R3 (major). `docs/templates/` does not exist.**
- `find` in this copy returns no template or seat-brief file; only `roster.example.toml` exists. Spec `:94` says PX1 "updates" the three templates.
- Required: state that PX1 creates them, and what each holds beyond the PX1 rules (full template or rules-only).

**R4 (minor). §2.6 block contradicts itself for detached-copy seats.**
- Spec `:64` forbids writing `/private/tmp`, then makes `<pm-scratchpad>` the only writable tree. This copy is under `/private/tmp`.
- Allow-list (c) at `:66` permits the scratchpad root "only in the detached-copy sentence"; a review brief names that root in every file path.
- `:66` does not say whether the scan covers review and QA briefs or only the developer run.
- Required: add an exception for the scratchpad copy to the prohibition, and state the scan scope.

**R5 (minor). Order statements predate the FH row.**
- `decisions.md:86` and roadmap `:75` set F13 -> FH -> Seat/Occupancy. Spec `:88` annotates stale statements with "Order after PX" only; `:86` says "Seat/Occupancy after F13".
- Required: cite the FH decision in the annotation and in `:86`. No PX1 scope change follows from `intent/fh.md`.

**R6 (minor). Compressed normative text.**
- Revision 3 drops articles and joins terms with slashes (`:29`, `:45`, `:112-118`). Criterion `:114` "dry-run traces sample task" names no actor or pass condition.
- Required: full sentences in the quoted blocks and criteria that go into templates.

## Confirmed

- Roster constraints at `:103` match `tests/test_roster.py:390-404`. The banned list includes "Terra", so the Reviewer clause must cite the brief, as `:35` states.
- `decisions.md:85` matches §5 `:131-132`.

## Questions for the user (via pm)

None.

## Questions for the pm

1. Intent `px.md:70` still gives F12 -> F13 -> Seat/Occupancy without FH. Will the pm annotate it, and in which slice?
2. Do the three templates hold only the PX1 rules, or a full spec/plan/brief skeleton?

Note: plan mode was active, so no file was written, including the plan file; this answer is the whole deliverable.

## Revision 4 (2026-09-30 07:49-07:51 WIB, copy `ba-px1-4`, headless `claude -p --permission-mode plan`)

PX1: OK

Revision 4 clears both blocks (R1, R2). Four non-blocking findings remain (one major, three minor); apply them as written in the spec or the plan. Read-only review: only `ls`, `grep`, `sed`, `wc` ran. Paths are under `docs/` unless stated. Author gpt-5.6-terra, reviewer claude-fable-5-1, so the seat rule holds.

## Status of R1-R6

| # | Status | Evidence |
| --- | --- | --- |
| R1 | Resolved | §5 holds pointers only (spec `:119-126`); criteria `:105-106` check pointers and forbid copy or paraphrase. Matches `decisions.md:87`. Cited headings exist at `intent/px.md:41,62,68,77`; cited row at `decisions.md:85`. Remainders in V1 and V2. |
| R2 | Resolved | Spec `:35` "consecutive or not, across all reviewers" matches intent `px.md:47`. |
| R3 | Resolved | Spec `:88` says PX1 creates the three templates, names their headings, and adds "no other rule". Matches `decisions.md:87`. `docs/templates/` is still absent in this copy, as expected. |
| R4 | Resolved | Exception for the detached copy at `:64`; scan scope and scratchpad allow-list at `:66`. |
| R5 | Partly | Stale-order annotation cites both decisions (`:82`, criterion `:113`). Intent is annotated (`px.md:74-75`). Row `:81` remains, see V3. |
| R6 | Resolved | Full sentences in `:27`, `:64`; every criterion `:105-113` names an actor and a pass condition. |

## Status of partly-resolved items

| # | Status | Evidence |
| --- | --- | --- |
| N4 | Resolved | Spec `:64`, `:66`; `decisions.md:84` (d). |
| N5 | Partly | Placements are covered (`:107`, `:112`), and the PX2 additions are reached through `:105`. The sequence rows `:125-126` have no criterion, see V2. |
| Rev 1 row 13 | Resolved | `< /dev/null`, copy root and exception at `:64`. |

## New findings

**V1 (major, non-blocking). The PX2 and PX3 roadmap rows already exist and paraphrase the intent.**
- Spec `:119` says the implementer "creates" the rows. Roadmap `:68-69` already hold them, with shortened point descriptions.
- Criteria `:105-106` fail while that text stays, so the real task is a rewrite of the existing rows.
- "No intent wording is copied or paraphrased" has no boundary. The row title and the "starts after" text also come from `px.md:65-66`.
- The PX1 row at roadmap `:67` paraphrases too, and the spec does not say whether the rule covers it.
- Required: say "replace the description text of roadmap `:68-69` with pointers", state what may stay (slice code, title, dates, PR fields), and state whether `:67` is in scope.

**V2 (minor). The sequence pointers have no criterion, and the §5 actor is unclear.**
- Spec `:125-126` require pointers to "Sub-slices" and "Order after PX"; criteria `:105-106` omit them. Those sections carry "must land before the first proof slice" (`px.md:66`), which rev 1 finding 4 protected.
- Spec `:119` names the PX1 implementer; table `:123-126` names "the PX2 author" and "the PX3 author". Who writes the roadmap pointer is not stated.
- Required: add the sequence pointers to `:105-106`, and name one actor per action.

**V3 (minor). Row `:81` still lacks the FH citation.**
- "Seat/Occupancy after F13" is true but omits FH (`decisions.md:86`, roadmap `:75`). This is the remainder of R5.
- Required: "after FH", citing the FH decision.

**V4 (minor). Traceability and one term.**
- The ledger rows `:74`, `:77`, `:78`, `:84` name no decision. The authority line `:5` omits `decisions.md:75,77,80,81,82`, though `:35` and `:82` rely on two of them. Dispositions match those rows by reading.
- "Code-review brief" (`:29`, `:35`, `:108`) and "seat brief" (`:107`, `:112`) point at one file, `templates/seat-brief.md` (`:94`). The headings at `:88` do not say where a seat-specific rule goes.
- Required: cite the decision in each ledger row, and define "code-review brief" as a named section of the seat-brief template.

## Confirmed

- Roster constraints at `:97` match `tests/test_roster.py:390-404`. The ban also covers `duties`, and includes "Terra", so the Reviewer clause must cite the brief.
- §2.5 `:53`, `:58` match `decisions.md:83` and intent `px.md:54`.
- Scope stays documents and configuration only (`:6`, `:16`, `:115`).

## Questions for the user (via pm)

None.

## Questions for the pm

1. Does the no-paraphrase rule also cover the PX1 roadmap row (`roadmap.md:67`)?
2. Do V1-V4 go into spec revision 5, or into the plan as written? Under §2.5 row 4 the change needs a targeted re-review by this seat.

Note: plan mode was active, so no file was written, including the plan file; this answer is the whole deliverable.

## Revision 4.1 targeted re-review (2026-09-30 07:53-07:54 WIB, copy `ba-px1-41`, diff rev 4 -> 4.1 supplied by the pm)

PX1: OK

V1-V4 resolved in revision 4.1. No regression. Every diff hunk maps to V1-V4, title, or change log. Three non-blocking minors remain (M1-M3). Read-only review; no file written (plan mode).

## Status V1-V4

| # | Status | Evidence |
| --- | --- | --- |
| V1 | Resolved, remainder M1 | Spec `:119` says "replaces the description text of the existing PX1, PX2, and PX3 roadmap rows". It lists what stays: slice code, title, dates, worktree/commit, PR/version. It covers all three rows, matching `decisions.md:88`. Criteria `:105-106` now say "replaced the description text". Target rows exist at `roadmap.md:67-69`. |
| V2 | Resolved | Criteria `:105-106` include "Sub-slices" and "Order after PX", the FH annotation and the FH decision. Those sources exist at `intent/px.md:62,68,74-75` and `decisions.md:86`. Table `:123-126` names one actor, "The PX1 implementer", consistent with `:119`. |
| V3 | Resolved | Spec `:81` says "Seat/Occupancy after FH, under the 'FH (health and maintenance …)' decision". Matches `decisions.md:86` and `roadmap.md:75`. |
| V4 | Resolved, remainders M2, M3 | Ledger rows `:74`, `:77`, `:78`, `:84` each name a decision. Authority line `:5` adds the five missing rows (`decisions.md:75,77,80,81,82`). Spec `:88` defines "Code-review brief" as a named section of the seat-brief template. |

## Scope check

- Diff hunks: `:1`, `:5`, `:74`, `:77-78`, `:81`, `:84`, `:88`, `:105-106`, `:119`, `:123-126`, `:153-156`. All inside V1-V4 scope plus title and change log §10.
- Diff `>` lines match the full spec at the same line numbers. Spec length is 156 lines, which equals 152 plus 4 added.
- Not verified: the diff against an independent revision 4 copy. No revision 4 file exists in this copy and git is forbidden. The check relies on the diff the pm supplied.
- Not verified: the author model of revision 4.1. No record in `docs/` names the author. Revision 4 author was gpt-5.6-terra. The pm must confirm the author is not claude-fable-5-1 for the seat rule to hold.

## Minor findings (non-blocking)

**M1. PX1 roadmap row has no pointer list and no criterion.**
- Spec `:119` puts the PX1 row in scope. Table `:121-126` and criteria `:105-106` cover only PX2 and PX3.
- Pointers are derivable from spec `:10` (points 2, 3, 5, 6, 10, 11 brief, 13) and `intent/px.md:64`.
- Heading `:117` still says "PX2 and PX3 roadmap rows".
- Required in the plan: name the PX1 row pointers and check them with the same pass condition as `:105`.

**M2. Two ledger citations are partial.**
- Row `:77` includes the F11 `call_kwargs` note. Its decision is "F8 lint minor and F11 open notes" (`decisions.md:82`), which the row does not cite. The same applies to the F8 lint item in row `:74`. Both are in the authority line `:5`.
- Row `:78` cites `decisions.md:84`, which covers only the non-Claude `register` item (c). The F5 items trace to `decisions.md:19`. Decisions for the other items in that row were not verified.

**M3. Wording at `:88`.**
- "seat-specific rules go in that named section" reads as all seats' rules go under "Code-review brief". Intended meaning is likely code-review-seat rules only.
- Criteria `:107` and `:112` check "the seat brief" as a whole, so verification still works.

## Questions

For the user: none.

For the pm:
1. Which model authored revision 4.1?
2. Do M1-M3 go into the plan, or into a spec revision? Under §2.5 row 4 (`:56`), a spec change needs another targeted re-review by this seat.

### pm answers

1. Revision 4.1 author: gpt-5.6-terra (`codex exec -m gpt-5.6-terra`, pm run log `px1-spec-r41.log`), so the seat rule holds.
2. M1-M3 go into the plan as binding plan inputs (decision row 2026-09-30 "PX1 spec approved"); no further spec revision.

## Revision 4.2 targeted re-review (2026-09-30 08:52-08:55 WIB, copy `ba-px1-42`, diff 4.1 -> 4.2)

**PX1: blocking: §2.6 stamps `run-start` before each run but checks only before each task commit, so files a review, QA, or dry-run seat writes outside the scratchpad are hidden once the next run re-touches the stamp; and the spec states a narrower exclusion (root and scratchpad) than the decision and command actually apply (whole `/private/tmp/claude-501`), so the exit-1 meaning the criterion asks the PM to verify in the brief is not what the command does.**

Checked: intent point 11 and its incidents (docs/intent/px.md:55), decision row "PX1 second design review on containment" (docs/decisions.md last row), diff, full spec. Diff scope is clean: only title line 1 (revision number), §2.6 line 66, criterion line 112, and new §11 changed.

1. **Blocking, stamp window.** docs/specs/2026-09-30-anjir-px1-design.md:66. "touches `.devrun/<slice>/run-start` before each run" plus "Before every task commit, the PM runs the portable containment command". Under §2.4 (line 43) the developer run is followed directly by the PM check and commit, so developer strays are observed. Review, QA, and dry-run runs are followed by another run (a fix task or the next task), which re-touches the stamp before any check. A reviewer file written to `/private/tmp` outside the scratchpad or into a sibling worktree, the F11 incident class, is never listed. Fix is one sentence: the PM runs the command after every run before the next stamp, or the stamp is per task and the check is per task.

2. **Blocking, exclusion mismatch.** docs/specs/2026-09-30-anjir-px1-design.md:66 says exit 1 lists "a file written after the stamp outside the root and scratchpad in `/private/tmp`". The decision row and the plan command prune the whole harness directory `/private/tmp/claude-501`, which contains the scratchpad, every other session's scratchpad, and every other seat's detached copy. A reviewer writing into another seat's detached copy, forbidden by the block on line 64 ("its only writable tree"), is not observed. The spec must state the actual exclusion and record it as an accepted gap, otherwise criterion line 112 asks the PM to verify an exit-1 meaning that is false.

3. **Minor, exit-1 disposition missing.** docs/specs/2026-09-30-anjir-px1-design.md:66. Revision 4.1 said "Any other match blocks the task". Revision 4.2 says exit 2 "blocks the task" but gives exit 1 no consequence. Sibling worktrees can belong to live parallel tracks (2026-09-25 incident, decisions.md), so exit 1 has a false-positive channel. State: exit 1 blocks the task, and the PM records the listed paths and their owner before any override.

4. **Minor, authority line.** docs/specs/2026-09-30-anjir-px1-design.md:5 lists "PX1 design review after two blocking BA rounds …" but not the second containment design review that §2.6 now cites by description. The cited decision should be named in the authority list or by its row title in §2.6.

5. **Minor, parent-path reach.** docs/specs/2026-09-30-anjir-px1-design.md:64 forbids "a parent path" and `..`; line 66 observes only `/private/tmp` and "next to the worktree". A `../../x` write or a `$TMPDIR` (`/var/folders/...`) write is outside both the text scan and the effect check. Acceptable if recorded as the check's declared reach, not as full coverage of the block.

Intent fit otherwise holds: briefs and stamp live under `.devrun/`, `.gitignore` stays with PX2, the PM check remains before each commit, and the change log line 160 matches the decision. No other contradiction found.

## Revision 4.3 targeted re-review (2026-09-30 08:57-08:59 WIB, copy `ba-px1-43`, diff 4.1 -> 4.3)

PX1: OK

Findings 1-5 resolved in revision 4.3. No regression. Diff scope clean.

| # | Status | Evidence (docs/specs/2026-09-30-anjir-px1-design.md) |
| --- | --- | --- |
| 1 stamp window | Resolved | `:66` "runs the portable containment command ... after every developer, review, QA, or dry-run seat run and before touching the next `run-start` stamp, and again before every task commit". Closes the reviewer/QA/dry-run gap; developer path unchanged (`:43`). |
| 2 exclusion mismatch | Resolved | `:66` "excludes the whole harness directory `/private/tmp/claude-501`; under the honest-mistake threat model, a write into another session's scratchpad or another seat's detached copy is an accepted gap and is not observed". Matches decisions.md last row item (2). Criterion `:112` now names "whole-harness-directory exclusion and accepted gaps", so PM verifies true exit-1 meaning. |
| 3 exit-1 disposition | Resolved | `:66` "it blocks the task, and the PM records every listed path and its owner before any override". Exit 2 still blocks. `:112` names "exit-1 blocking-and-owner-record". |
| 4 authority line | Resolved | `:5` adds "PX1 second design review on containment" and "PX1 spec 4.2 BA findings 1-5 (containment effect check)". `:66` cites both by row title. |
| 5 declared reach | Resolved | `:66` "declared reach is the brief text plus `/private/tmp` and the directory next to the worktree; a `../../x` write beyond that reach and a `$TMPDIR` write under `/var/folders/...` are accepted gaps". Recorded as reach, not as full coverage of block `:64`. |

Scope check:
- Diff hunks: `:1` (title), `:5` (authority), `:66` (§2.6), `:112` (point-11 criterion), `:156-164` (§11, §12 change logs). Nothing else.
- All 12 added diff lines match spec verbatim. Spec is 164 lines = 156 + 8 added. Block `:64` and §2.4 `:43` unchanged.
- §12 `:164` matches decision row items (1)-(5). §11 `:160` matches "PX1 second design review on containment".
- No contradiction between `:66` exit-1 sentence ("outside the root and scratchpad in `/private/tmp`") and exclusion sentence: scratchpad lies inside `/private/tmp/claude-501`, so combined text is consistent.

Not verified:
- Diff against independent 4.1 or 4.2 copy (no git, no prior revision file in this copy). Relies on pm-supplied diff.
- Author model of 4.3. Pm must confirm not claude-fable-5-1 for seat rule to hold, as for 4.1.

Questions: none for user, none for pm.

Read-only review; no file written (plan mode).

pm: revision 4.2 and 4.3 author gpt-5.6-terra (`codex exec -m gpt-5.6-terra`, pm logs `px1-r3.log`, `px1-spec-r43.log`); the seat rule holds.

## Revision 5 (2026-09-30 10:05-10:08 WIB, copy `ba-px1-5`, full review after the restructure)

PX1: blocking: §2.6 requires every brief to contain the containment block while §1 and §3 forbid briefs and templates to copy a rule, so the implementer cannot satisfy both; and §4 has no criterion for the §5 pointers, so points 1, 4, 7, 8, 9, 11 (gitignore) and 12 lose the traceability the intent demands.

Checked: docs/intent/px.md (13 points, sub-slices, order, restructure words), docs/decisions.md rows 76-97, spec rev 5 full, docs/roadmap.md ledger and PX/FA rows, tests/test_roster.py:390-404, roster.example.toml, prior BA record rev 1-4.3. Read-only; plan mode; no file written. docs/process.md and docs/templates/ absent in this copy, as expected.

## Findings

1. **Blocking, brief copy contradiction.** docs/specs/2026-09-30-anjir-px1-design.md:55-57 and :59. "Every execution or review brief includes this containment block" and stored briefs "with every placeholder substituted" mean each brief carries §2.6 rule text. :13 forbids a brief to "copy, paraphrase, or restate" rule content; :82 says templates contain no process rule; decision row :97 item (1) says briefs carry "only a pointer". Required: state which it is. Recommended: the brief's "Scope and writable root" section carries only the concrete values (worktree root, .devrun path, detached-copy path for reviewer/QA/dry-run) plus the pointer to §2.6; the block text lives once in §2.6 with placeholders named as the brief fields. Then define what the PX2 brief scan reads (the value lines), or drop "with every placeholder substituted".

2. **Blocking, §5 pointers have no acceptance criterion.** :98-112 cover points 2, 3, 5, 6, 10, 11 brief, 13 and five deliverables; nothing checks the PX2, PX3, and sequence pointers of :116-123, including the new scripts/containment.sh pointer. Intent :41 "each must be traceable to a PX sub-slice acceptance criterion" fails for the PX2/PX3 points. Rev 4.1 had this criterion (prior record V2 resolved); rev 5 dropped it. Required: one criterion per §5 row: "docs/roadmap.md PX2 row contains exactly the listed pointers and no intent text", same for PX3 and the sequence pointers.

3. **Major, PX1 roadmap row missing from §5.** :116 says the implementer replaces the PX1, PX2, and PX3 descriptions; table :118-123 lists PX2 and PX3 only. Rev 4.1 minor M1 was a plan input; the plan is abandoned (:97 item 4), so it must return to the spec. Required: PX1 row pointers (intent table rows 2, 3, 5, 6, 10, 11, 13; "Sub-slices"; decision "PX1 spec-level design review") and a criterion.

4. **Major, §2.7 ledger table contradicts "only in docs/roadmap.md".** :65 "records each disposition only in docs/roadmap.md"; :67-78 then place every disposition in docs/process.md as transferred text, and criterion :106 checks it there. Two homes for dispositions, and slice-specific PX1 data in the permanent rules file, which goes stale after PX2. Required: §2.7 in docs/process.md holds the rule only (:65); the table :67-78 stays in this spec as the PX1 work list, checked by criterion :111 against the roadmap. If the pm reads decision :97 "process checklist" as the table itself, say so explicitly and accept the staleness.

5. **Major, developer and dry-run seats have no pointer path.** Seat-brief template :88 points at §2.1, §2.2, §2.6 only. §2.4 (checkpoint record, one-task stop) reaches the developer only through the roster profile :90; §2.3 reaches the dry-run reviewer only through the plan template. :90 says PX1 does not write ~/.anjir/roster.toml, so the live developer seat receives no §2.4 pointer until the user edits the roster by hand. Required: the seat-brief template's "Required checks" names the seat's sections per seat (Dev §2.4; QA §2.5; reviewer §2.1, §2.2; dry-run §2.3), or state that the pm must copy roster.example.toml profiles into the live roster before the first PX1-ruled run.

6. **Major, "ordered FA backlog row" has no defined place.** :65, :73, :76, :78 require ordered FA backlog rows. docs/roadmap.md has one FA ledger row (:71) with carry-overs as prose, and a "Not in the order yet" table (:80-85) with no order. Required: name the roadmap location and shape (a sub-table under the FA row, or numbered items inside the FA Origin cell) and the order key (decision "principal and write-authority order" per :73).

7. **Minor, roster profile wording.** :90 "Each profile contains only a short pointer" conflicts with "profiles longer than 200 characters" (tests/test_roster.py:399). Intended reading: existing persona text stays, embedded rule text goes, one pointer added. Say that.

8. **Minor, "date" in point 13.** Intent :57 "owner slice and date". Owning rows PX2, F12, F13 have `start —` and `done —`. State that the owner row's `req` date satisfies the date, otherwise the criterion :111 is unverifiable until those slices start.

9. **Minor, non-PX roadmap rows.** Decision :95 item (1) (Seat/Occupancy Origin text kept, new sentences appended) was a plan correction; rev 5 keeps "remain" only for PX rows (:116). Required: one sentence that existing Origin text of any touched row stays and dispositions are appended.

10. **Minor, one-file criteria.** :110 needs tests/test_roster.py (or a test run) and :111 needs the §2.7 table plus the roadmap. Acceptable if :96 says "reading the named file against this spec"; otherwise reword.

11. **Minor, PX2 pointer for the containment command.** :61 cites "PX1 second design review on containment" and "PX1 third design review, plan verification" as the command source; :120 gives PX2 only "PX1 spec-level design review". Add both rows to the PX2 pointer list.

Confirmed: points 2, 3, 5, 6, 10 texts at :22-51 match rev 4.3 wording and intent :46-57; :59 matches decision :93 items 1-5; dropping retro annotations loses nothing the user asked for (intent :57 names the roadmap only; decisions :82, :84 dispositions all appear in :67-78); .gitignore stays PX2 (:61); no product or script scope in PX1 (:6).

Not verified: author model of rev 5. The pm must confirm it is not claude-fable-5-1 for the seat rule.

## Questions for the user

None. All items above are pm-resolvable within decision "PX1 spec-level design review".

## Questions for the pm

1. Which model authored revision 5?
2. Finding 4: is the §2.7 table meant to live in docs/process.md permanently, or was "process checklist" in the decision row the rule at :65?

### pm answers

1. Revision 5 author: gpt-5.6-terra (`px1-spec-r5.log`).
2. The §2.7 table stays in the spec as the PX1 work list; `docs/process.md` §2.7 holds the rule only (decision row "PX1 spec rev 5 BA findings").

## Revision 5.1 targeted re-review (2026-09-30 10:11-10:13 WIB, copy `ba-px1-51`)

PX1: blocking: rev 5.1 fixes findings 1-11, but the finding 9 sentence at :96 ("Origin text of every touched roadmap row remains") contradicts :120 ("replaces existing PX1, PX2, and PX3 roadmap descriptions with pointers"), and the finding 2/3 criterion "row contains exactly these pointers" (:124-128) cannot hold for PX1 and PX2 rows that must also carry work-list dispositions (:73, :74, :76); the roadmap has no separate "PX2 sequence row"/"PX3 sequence row" (docs/roadmap.md:67-69), so :127-128 name a row that does not exist. Two sentences fix it.

Checked: full spec 5.1, px1-spec-r51.diff (reverse-applies cleanly to the spec with `patch -R --dry-run`, so the file equals base + diff; base = rev 5 not verifiable here, no rev 5 copy), decisions.md last row, intent px.md:41-77, roadmap.md:37-92, tests/test_roster.py:390-404. Read-only, no file written.

Per-finding status (docs/specs/2026-09-30-anjir-px1-design.md):

1. Resolved. :55 brief carries only value lines + pointer, block lives once; :61 "with every placeholder substituted" removed, reach = "brief value lines". Consistent with :13 and :86.
2. Resolved with defect. :120 and :122-128 add one criterion per row. Defect: "PX2 sequence row"/"PX3 sequence row" do not exist in the roadmap (docs/roadmap.md:68-69 hold sequence prose inside the PX2/PX3 rows). Two "exactly" criteria on one row conflict. Required: "Sequence pointers sit in the same PX2/PX3 row; 'exactly' means the union of both lists for that row."
3. Resolved. :124 PX1 row pointers match decision row item (3).
4. Resolved. :69 heading "not transferred to docs/process.md"; :110 and :115 check the roadmap against the work list.
5. Resolved. :92 per-seat sections match decision item (5); :94 PM applies pointers to the live roster after merge.
6. Resolved. :96 "FA backlog (ordered)" numbered list below the ledger table, order key named. Location is valid (ledger table ends before roadmap.md:80).
7. Resolved. :94 persona text retained, rule text dropped, one pointer added; compatible with the >200 character test.
8. Resolved. :67 request date or addition date; :115 mirrors it.
9. Resolved as asked, regression introduced. :96 "every touched roadmap row" includes PX1-PX3, whose descriptions :120 replaces. Required: ":96 applies to non-PX rows; PX1-PX3 rows follow §5."
10. Resolved. :100 "against this specification".
11. Resolved. :125 cites both containment design-review rows.

New (blocking, shared with 2 and 9): :124 "PX1 row contains exactly these pointers and no intent text" versus :74 (AD1 disposition in the PX1 owning row) and :125 versus :73, :76 (PX2 owning-row dispositions). A verifier fails :124 or :110 whichever way the implementer writes the row. Required at :120: "Each named row contains exactly its listed pointers plus the appended work-list dispositions that name it, and no intent text."

Regressions elsewhere: none. §1-§2.5, §4 point rows, §6, §7 unchanged; §8 change log matches the diff.

Not verified: author model of rev 5.1 (rev 5 was gpt-5.6-terra per pm). The pm must confirm 5.1 is not claude-fable-5-1.

Questions for the user: none. Both fixes are pm-resolvable under "PX1 spec-level design review".

pm: revision 5.1 author gpt-5.6-terra (`px1-spec-r51.log`). The three wording fixes are applied as the reviewer states them (revision 5.2).

## Revision 5.2 targeted re-review (2026-09-30 10:13-10:16 WIB, copy `ba-px1-52`)

PX1: OK

Checked: `px1-spec-r52.diff` reverse-applies cleanly to `docs/specs/2026-09-30-anjir-px1-design.md` (`patch -R --dry-run`), so file = 5.1 + diff. Diff has three hunks plus §9 change log; nothing else touched. Author gpt-5.6-terra (not this seat's model). Read-only, no file written.

Per-item status (docs/specs/2026-09-30-anjir-px1-design.md):

1. **Finding 9 regression: resolved.** :96 "Existing Origin text of every touched non-PX roadmap row remains; dispositions are appended. PX1–PX3 rows follow §5." No longer contradicts :120.
2. **Finding 2 sequence-row defect: resolved.** :125-126 fold sequence pointers into PX2/PX3 rows; criterion = "union of these lists". Nonexistent "PX2/PX3 sequence row" entries deleted. Matches docs/roadmap.md:67-69 (one row each).
3. **"Exactly" vs dispositions: resolved.** :120 "exactly its listed pointers plus the appended work-list dispositions that the work list assigns to that row, and nothing else"; :124-126 mirror. Consistent with work list :73, :74, :76 and criteria :110, :115. "no intent text" replaced by "nothing else", stronger, fine.

Regressions: none. §1-§2.7 (:1-83), §3 templates/roster (:86-94), §4 (:98-116), §6-§8 unchanged. §9 (:150-152) matches diff.

Non-blocking note for pm, no revision needed: :124-126 say dispositions "that name PXn", :120 says "that the work list assigns to that row". Work list :78 and :82 mention PX3 but assign to F12/F13 rows. :120 governs; a verifier reads :126 with :120, PX3 row carries pointers only. Wording came from my 5.1 request; pm may align :124-126 to "assigned to that row" in any later edit.

Questions for user: none.
