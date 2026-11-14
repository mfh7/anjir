# Spec and plan review audit (2026-09-30)

Read-only audit by a Fable subagent for the pm, 21:3x WIB. Question: with superpowers v6.4.2 plus the anjir
additions (decision "Spec and plan writing uses superpowers"), where can spec and plan review still be inefficient?
Method: 33 blocking findings sampled from PX1, PX2, F7, F9 and F10 spec and plan reviews, each classified as
prevented before review (P), caught cheaper (C), or still costing a round (S). V = verified in file, I = inference.

## Findings

| Finding | Class | Rule |
|---|---|---|
| px2-ba-spec.md:11 unevidenced payload field | P | code facts from command output |
| px2-ba-spec.md:17 `Ran 546` unachievable, env -i criterion | C | self-review consistency |
| px2-ba-spec.md:34 forward rules without home or criterion | P | requirement IDs |
| px2-ba-spec.md:95 N1 ownership exit-1 self-contradiction (introduced by a revision) | S | revision table only locates |
| px2-ba-spec.md:109 N3 acceptance command cannot pass from a checkout | S | nothing executes spec criteria |
| px2-ba-spec.md:115 N4 map equality breaks on the next slice | S | design invariant |
| px2-ba-spec.md:180 R1 CHANGELOG heading equals tag | C | code facts (CHANGELOG:7) |
| f10-ba-spec.md:13 step (b) dropped without a decision | P | requirement IDs |
| f10-ba-spec.md:18 wrap_main has no route | P | code facts (ownership.py callers) |
| f10-ba-spec.md:26 stored callback breaks facade patches | S | semantics, not a fact |
| f10-ba-spec.md:31 keyword-argument patches invisible to AST | S | code facts list targets, not keyword forms |
| f10-ba-spec.md:131 id integer vs string | P | code facts |
| f10-ba-spec.md:252 handoffs_list identity vs HTTP | S | product decision |
| f9-ba-spec.md:11 open_messages patch dead | P | code facts (patch targets) |
| f7-ba-spec.md:50 site list false, copied from BA finding 7 | P | code facts |
| f7-ba-spec.md:91 dual-patch contradiction, copied from BA revision 2 | S | reviewer error propagated |
| px1-ba-spec.md:150 §2.5 vs decision row 79 | S | code facts cover code, not decisions |
| px1-ba-spec.md:232 cap wording excludes consecutive rounds | P | write-back of intent |
| f7-plan-review-opus.md:9 F8 attribute never defined | P | code facts (rg F8 plan) |
| f7-plan-review-opus.md:45 scanner rejects F8 stub | S | cross-slice tree |
| f9-plan-review-opus.md:11 receiver trips F11 scanner | S | frozen scanner interaction |
| f10-plan-review-opus.md:9 move ranges wrong | P | code facts (definition sites) |
| px2-plan-review-opus.md:7 guard breaks 19 patches, spec 3.2 | S | spec silent, design |
| px2-plan-review-opus.md:76 reply_state not mapped | P | code facts |
| px2-plan-review-opus.md:171 pre-gate fails on Unreleased | S | needs execution |
| px2-plan-review-opus.md:179 fixture exits at S1 | S | needs execution |
| px2-plan-review-opus.md:216 test passes without fixture | C | mutmut at development |
| px2-plan-review-opus.md:344 core cannot import anjir.py | P | code facts plus writing-plans Interfaces |
| px1-plan-review-opus.md:7 containment command SyntaxError | C | run command before handoff |
| px1-plan-review-opus.md:130 check string differs from template | S | author never ran own check |
| px1-plan-review-opus.md:239 retro paths do not exist | P | code facts |
| px1-plan-review-opus.md:445 checks read the spec, not the target | S | verifier design |
| px1-plan-review-opus.md:557 check lost on revision | C | revision table |

Counts: P 13, C 5, S 15.

## Ranked gaps

1. The author never executes its own commands and criteria: 7 of 15 S rows are "cannot pass as written"; dry runs
   start only after plan review (V: PX2 briefs `dryrun-1` parallel to `plan-review-1`). Fix: the author runs every
   command and criterion in a fresh clone before handoff; this replaces dry-run revision 1.
2. Reviewer findings copied unverified (V: f7-ba-spec.md:52, :100; px2-plan-review-opus.md:418). Fix: a required
   change is a hypothesis the author verifies with command evidence; the revision table gets an evidence column.
3. Design decisions reach the headless spec author unmade (px2-ba-spec.md:27, px2-plan-review-opus.md:7, :344).
   Fix: the pm's brainstorming ends in a user-approved design note in `docs/intent/<slice>.md`.
4. Mid-slice scope growth restarts the review chain (V: PX2 14:40 addition, BA rounds 3.4-3.9 and Opus rounds 7-9,
   px2-retro.md:66-75). Fix: a scope change becomes a new sub-slice.
5. Reviewers re-derive facts every round (V: BA and plan-review briefs ask them to read sources themselves; Opus
   round 1 took 20 min). Fix: store fact outputs under `.devrun/<slice>/facts/`; reviewers verify citations.
   Saving about 5-10 min per round (I).
6. Frozen-scanner and cross-slice interactions (f7-plan-review-opus.md:45, f9-plan-review-opus.md:11). Fix: covered
   by gap 1 (whole suite on the combined tree before handoff).
7. Tooling for requirement traceability and mutmut does not exist yet (V). Fix: PR1's brief carries a manual table
   and the mutmut configuration; the script ships in PR1.

## Superpowers vs anjir conflicts

- Brainstorming user review of the written spec vs headless author plus BA: the user approves the design note; the
  BA `OK` stands in for the written-spec gate.
- writing-plans Global Constraints copied verbatim vs pointer-only rule: verbatim only for spec values.
- Plan header requiring subagent-driven-development or executing-plans vs the developer seat (§2.4): the header
  names the anjir developer seat.
- Commit per task vs pm commits: the last step is "stop; the pm commits".
- Review Focus vs mutation table and mutmut: each Review Focus line becomes a test or mutation row.
- Self-review, spec reviewer subagent, traceability script and BA check the same properties: the superpowers spec
  reviewer subagent is not dispatched; the BA reviews intent and edge cases.
- Save paths under `docs/superpowers/` and author commits vs `docs/specs/`, `docs/plans/`, no seat git writes: the
  brief states the path; the pm commits.
- "Ask one question at a time" vs headless seats never ask: open questions section plus `blocked:`.
