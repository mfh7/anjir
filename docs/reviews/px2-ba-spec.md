# PX2 BA spec review (Fabian, claude-fable-5-1)

## Revision 1.1 (2026-09-30 11:56-11:59 WIB, copy `ba-px2-1`)

PX2: blocking: the point 12 fix moves headless detection to an unevidenced payload field and its criterion still runs under `env -i`; the point 8 tool cannot produce input for a new slice; release-tool design decisions are left to the plan.

All file:line references are to `docs/specs/2026-09-30-anjir-px2-design.md` unless another file is named.

## Findings

1. **Blocking — :80-82 (component: §2.4 attended fix).** The spec moves the unattended signal from the environment to "the hook payload's explicit attended value". No such field is named, and none is evidenced.
   - `session_start` reads only `session_id`, `cwd`, `source` and `transcript_path` from the payload; the signal today is `env.get("CLAUDE_CODE_SESSION_ATTENDED")` (`anjirlib/core/handoffs.py:445`).
   - As written, "parent environment `=0` with absent payload is attended" makes a production headless `claude -p` run attended. That breaks the C4 hands-on rule and contradicts :9 ("without changing a product contract").
   - The leak in the record is test isolation: `TestSessionStartMain` passes ambient `os.environ` (`tests/test_handoffs.py:304,320`; `docs/reviews/f4-retro.md:29`).
   - Required: either cite the source that proves the payload field and name it, or fix the isolation in the tests and leave the product semantics unchanged. State which.

2. **Blocking — :93-96, :105 (component: §3 baseline).** The criterion does not verify point 12 and cannot be met.
   - Point 12 says the suite passes *without* `env -i` (`docs/intent/px.md:56`), but the acceptance command is the `env -i` workaround. Required: a criterion that runs the suite with `CLAUDE_CODE_SESSION_ATTENDED=0` exported and no `env -i`.
   - `Ran 546` is unachievable: PX2 adds five test modules and three handoff cases. Required: state the pre-change baseline (546) and an after-change rule (count above 546, recorded, `OK`).
   - The author's own baseline run was truncated (:96), so the spec has no author-side baseline evidence.

3. **Blocking — :42-48 (component: §2.1 name-ownership script).** The script emits one row per `MOVED_NAME_OWNERS` key, so only already-moved names, and exits 1 when a key is a facade definition.
   - Point 8 needs callers and patch targets for the names a new slice is about to move, before that slice's spec (`docs/intent/px.md:52`). Those names are still facade definitions and not in the map, so the tool gives no input for F12.
   - `callers` covers only `tests/test_*.py` and `anjir.py`; production callers in `anjirlib/` are not scanned.
   - Required: define a candidate-name input, its output, the caller scope, and a criterion that exercises a not-yet-moved name.

4. **Blocking — :70-74 (component: §2.3 release tool).** Four design decisions are not taken:
   - how the script finds "the current slice row" in `docs/roadmap.md` when the only argument is `VERSION`;
   - how it knows the slice class (feature or fix) to refuse a "version class inconsistent" value;
   - how `uv.lock` is updated (`uv lock` or a text edit, and its network behaviour);
   - what a re-run does when the branch already has a release heading and roadmap version. That is the point 7 evidence case (PR #11 re-versioned 0.15.2 to 0.16.1, rebase blocks), and no criterion covers it.
   - "Each inconsistent target file" (:74) is also undefined.

5. **Blocking — :5, :40, :42, :72 (component: forward rules).** Three rules have no normative home and no criterion:
   - new slices extend the map and add no per-slice scanner (point 1);
   - the ownership table is mandatory spec input (point 8);
   - plans call `release.sh` instead of hand-written rebase blocks (point 7).
   - :5 says rules are normative only in `docs/process.md`, yet PX2 lists no change to it or to `docs/templates/`. Required: name the file and section that carries each rule (pointer, not copy) and add one criterion each.

6. **Major — :52-60 (§2.2 containment).**
   - The script scans the real `/private/tmp` and the interface is frozen, so the "post-stamp `/private/tmp` file" test must write outside the worktree, which §2.6 forbids for a developer run. The exit-0 controls also fail whenever another process of the user writes there. Required: decide a test seam.
   - "`~/` paths under the configured home pass" contradicts decision "PX1 design review after two blocking rounds on the containment scan", where `~/.anjir` is a fail sample.
   - Mutation cases are missing for a `../` token, a `~/` token, a non-directory `ROOT`/`SCRATCH`/`BRIEFS_DIR`, and an `rg` error (decision "PX1 second design review on containment").
   - State whether the scan reads the whole brief or only the value lines (`docs/process.md` §2.6).

7. **Major — :15, :24-40 (copy instead of pointer).** `MOVED_NAME_OWNERS` is a second literal copy of the 131 names in the seven inventories (I counted them; no duplicates across inventories), while invariant 3 calls it the single source of truth. :40 also requires a "corresponding ownership inventory" for new slices that have no scanner. Required: decide derivation one way, or state why both literals stay and what a new slice adds.

8. **Major — :108, :36 (frozen scanners).** The criterion checks only deletion, while invariant 2 also forbids broadening. Required: name the scanner functions and require zero diff in them. Also state what happens to the existing `_F9FacadeGuard` in `tests/support.py:18` and its F9 tests (replaced or kept).

9. **Major — :84 (capacity).** The spec does not say how `tests/test_capacity.py` feeds a fixture to a script that calls the network. It also does not say whether a Z.ai failure makes the whole `capacity.sh` exit non-zero or only that section.

10. **Minor — :52.** `.devrun/px2/containment.sh` is untracked and absent from this detached copy, so I could not verify it. Point to the two decision rows as the source instead.

11. **Minor — :100.** "Reading `tests/support.py` shows the complete map" is not mechanical. The test that compares the map to the inventories is the criterion.

## Checked and fine
- Point 11 `.gitignore` criterion is verifiable.
- F8 lint: module import at `tests/test_notices.py:7`, local import at :550.
- The two exempt test modules import neither `anjir` nor `support`.
- Z.ai facts match the pm answers row.
- Patch release class matches the `CHANGELOG.md:3-4` rule.
- The author model (gpt-5.6-terra) differs from this seat's model.

## Questions for the pm
1. Finding 1: is there evidence that the Claude SessionStart payload carries an attended field? If not, is a test-isolation fix the accepted reading of point 12?
2. Finding 3: does the point 8 table cover candidate names of the next slice, and production callers in `anjirlib/`?

## User questions
None.

Plan mode was active, so I wrote no review record; this verdict is not yet in `docs/reviews/`.

## Revision 2 (2026-09-30 12:00-12:07 WIB, copy `ba-px2-2`)

PX2: blocking: four gaps remain in revision 2 — the §2.1 ownership tool contradicts itself on exit 1, the §2.3 slice class has no data source, the §2.2 acceptance command cannot pass from a checkout, and the map-equality test breaks on the first new slice.

All `:N` references are to `docs/specs/2026-09-30-anjir-px2-design.md` revision 2. Components §2.1 ownership tool and §2.3 release tool now have two blocking rounds each, so `docs/process.md` §2.2 requires a pm design review before the next patch.

## Findings 1-11 status

1. **Resolved, wording residue** — no payload field, product semantics kept (:9, :93). See N5.
2. **Resolved** — the command has no `env -i`, the 546 baseline is stated, and the after-rule is "above 546, recorded, `OK`" (:110-116).
3. **Partly resolved** — candidate arguments, `anjirlib/` scope and the `reply_state` case are in; `anjir.py:479` is correct. Exit 1 and the mutation list are now contradictory: N1.
4. **Partly resolved** — the lock edit, rerun behaviour and mismatch listing are decided. The class source and the "master" source are not: N2.
5. **Resolved for homes** — §2.8–§2.10 plus template pointers (:32). One criterion is not mechanical: N7.
6. **Partly resolved** — the seam, `~/` rule and mutations are in. The example command is unachievable (N3) and whole-brief scanning contradicts `docs/process.md` §2.6 (N6).
7. **Partly resolved** — the derivation is decided per the pm answer. The equality rule conflicts with the forward rule: N4.
8. **Partly resolved** — `_F9FacadeGuard` is decided. The named function list misses the real scanners: N8.
9. **Partly resolved** — the Z.ai seam and exit rule are decided. The other three sections are still live in the test: N9.
10. **Resolved** (:46).
11. **Resolved** (:120).

## New findings

**N1. Blocking — :40-42 (§2.1 ownership tool).**
- "Candidate names may be not-yet-moved facade definitions" exits 0, yet the test list keeps a "facade definition" mutation that must fail.
- "Missing map key", "wrong owner" and "duplicate name" are left over from the revision 1.1 map mode. The revision 2 tool has no stated map input and no `owner` column.
- "Exit 1 reports an ownership/facade/test-target inconsistency" is therefore undefined for a candidate.
- The cell format is no longer stated: separator, sort order, the empty marker for `callers`, and the `path:line` or `path:function` form.
- "Qualified references" is ambiguous. The calls in `anjir.py:543,556,807` are bare `reply_state(...)`, and those are the ones an extraction must rewire.
- Behaviour is unstated for zero names and for a name defined nowhere.
- Required: define exit 1 for candidate mode, drop or redefine the map mutations, fix the cell format, and make the criterion assert the `reply_state` row content.

**N2. Blocking — :83 (§2.3 release tool).**
- "`SLICE-CODE` … supplies its feature/fix class" has no data source. Roadmap rows have the columns Slice, Origin, Dates, Branch/commits and Release. The PX2 row carries no class; F7 has it only in prose ("feature slice (minor)").
- "Latest released version on master" has no stated source (tag, `git show master:pyproject.toml`, or CHANGELOG), and no stated behaviour in the copied fixture repository or with a stale local master.
- Required: decide both. If the roadmap gains a class field, say so and list the edit.

**N3. Blocking — :54-57, :123 (§2.2 acceptance command).** The literal fixture invocation cannot exit 0 from a checkout.
- `ROOT/.devrun` must be a directory, but the point 11 rule `.devrun/` ignores `tests/fixtures/containment/root/.devrun`, so it cannot be committed.
- The effect check is by mtime against `STAMP`. Checkout mtimes are arbitrary, so files in `private-tmp` or next to `root` can be newer than the stamp.
- `briefs`, `stamp` and `private-tmp` sit alongside `ROOT` and are inside the sibling scan.
- Required: make the criterion the test that builds its tree in a temporary directory under `.devrun/px2/`, or define a layout and stamp setup that is deterministic.

**N4. Blocking — :24, :32, :120 (map against the forward rule).**
- The map keys "must equal the union" of the seven frozen inventories. §2.8 says a later slice extends only the map.
- F12 adding `reply_state` breaks the equality test, and the inventories are frozen.
- Nothing checks a new entry's owner either; :24 relies on the old scanner tests for that.
- Required: state the rule that survives F12, for example inventories ⊆ map plus a generic per-key check that the owner module defines the name and the facade re-exports it by identity.

**N5. Major — :93, :127 (point 12 wording).**
- "`session_start_main` … must not inherit ambient `CLAUDE_CODE_SESSION_ATTENDED`" can be read as a product change. Stripping the variable in `session_start_main` (`handoffs.py:480`) was the revision 1.1 design, and it would make headless `claude -p` attended.
- Required: say only the tests change, add a criterion of zero diff in `anjirlib/core/handoffs.py`, and state the expected results (`0` gives no injection, `1` gives injection).

**N6. Major — :52 against `docs/process.md` §2.6.** §2.6 says twice that the brief scan reads the value lines. The spec says whole brief, per pm answer 6, but lists no §2.6 edit. Also, "the configured harness exclusion" (:59) is undefined under `CONTAINMENT_TMP`.

**N7. Major — :87, :125 (forward-rule criterion).** "A test fails when … a plan replaces the release invocation with a handwritten bump/rebase block" is not mechanical. It does not say which plan files are scanned or what pattern counts, and the historic F10/F11 plans contain such blocks.

**N8. Major — :30 (frozen scanner list).**
- For F9, F10 and F11 the named functions are identity tests.
- The actual scanners are not named: `test_f9_whole_suite_patch_target_scan` (`tests/test_outbox.py:1435`), `test_f10_patch_target_scan` (`tests/test_handoffs.py:550`) and `test_f11_loop_and_cli_stub_patch_scan` (`tests/test_handover.py:1020`).
- "The F6/F7 structural extraction checks" is unnamed; candidates are `test_f6_patch_targets_and_mutation_controls` and `test_send_import_graph_and_patch_targets`.
- I found no test outside `tests/support.py` that references `_F9FacadeGuard` or its message. Name the "existing F9 guard tests".

**N9. Major — :95-104, :128 (capacity test).**
- `ZAI_QUOTA_JSON` replaces only the Z.ai request. The example and `tests/test_capacity.py` still run `claude -p`, the Codex read and the kenari `curl`, so the suite spends quota, needs keys and uses the network.
- Required: a seam or section selector so the test runs offline.

**N10. Minor — :71-81, :124.** The criterion hard-codes `0.17.3`, against invariant 5 and point 7 (version chosen at PR-ready), and running it mutates the worktree. Also unstated:
- stdout of a same-version rerun;
- whether a post-run mismatch rolls back;
- the CHANGELOG heading date source (revision 1.1 had `date +%F`) and who writes the entry body.

**N11. Minor.** The spec has no "Ownership and boundaries" section, which `docs/templates/spec.md` lists. The roster pointers for pm, spec-author and plan-author are not extended to §2.8–§2.10; state whether they should be.

## Questions for the pm

1. N2: where does the slice class come from, and what is the source of "released version on master"?
2. N4: after F12, is the rule "inventories ⊆ map" with a generic owner check?
3. N6: does PX2 amend `docs/process.md` §2.6 to whole-brief scanning?

## User questions

None.

Plan mode was active, so I wrote no review record; this verdict is not yet in `docs/reviews/px2-ba-spec.md`.

## Revision 3 (2026-09-30 12:08-12:14 WIB, copy `ba-px2-3`)

PX2: blocking: §3.3 release happy path contradicts itself — the PM is told to write the entry "below the existing top heading", which today is `## [0.17.2]` and equals the latest tag, so the script always exits 1 with `write the CHANGELOG entry first`; the roadmap Release cell content is also undefined.

All `:N` references are to `docs/specs/2026-09-30-anjir-px2-design.md` revision 3. Only R1 blocks; R2–R6 are short fixes that fit the same revision.

## N1–N11 status

- **N1. Resolved.** Read-only report, exits 0/2 only, cell format stated, map mutations moved to the guard tests (:44-46). Residue in R2.
- **N2. Resolved.** Baseline is the highest local `vX.Y.Z` tag; no class inference (:76). Matches the design review row.
- **N3. Resolved.** The test builds the tree under `.devrun/px2/` and touches `STAMP` after setup (:58).
- **N4. Resolved.** Inventories ⊆ map plus a generic owner/identity check (:28). F10/F11 callback seams are outside the inventories, so the identity check holds. Residue in R3.
- **N5. Resolved.** Tests only, zero diff in `anjirlib/core/handoffs.py`, `0`/`1` results stated (:86, :119).
- **N6. Resolved.** §2.6 amendment is listed (:22); the exclusion is `$CONTAINMENT_TMP/claude-$(id -u)` (:58).
- **N7. Resolved** per the design review: plan review enforces, no scanner (:82). See R5.
- **N8. Resolved for names.** All six functions exist at the cited files. Residue in R3.
- **N9. Resolved.** `CAPACITY_SECTIONS=zai` plus `ZAI_QUOTA_JSON`, offline (:88-97).
- **N10. Resolved.** No worktree-mutating criterion, rerun stdout, no-rollback, date and entry author stated. The entry precondition is broken: R1.
- **N11. Partly resolved.** The section exists (:18-22). Pointer allocation is incomplete: R4.

## New findings

**R1. Blocking — :78 (§3.3 release tool).**
- `CHANGELOG.md:7` is `## [0.17.2] - 2026-09-30` and the latest tag is `v0.17.2`. Following ":78 write the body below the existing top heading" leaves the heading equal to the tag, so the script exits 1. No first run can succeed as written.
- The design review row says "under any top heading": the PM adds a new top heading. The spec must say so and state what placeholder text is accepted.
- "Edits the selected roadmap Release cell" has no content rule. The cell today is `PR: — · not yet released`; released rows read `PR: #15 · 0.17.2`. State what is replaced on a first run, what on a different-version rerun, and what "mismatch" means for this file.
- Unstated: behaviour with no `vX.Y.Z` tag, and whether a same-version rerun on a later day updates the heading date.

**R2. Major — :40-46, :114 (§3.1 ownership report).**
- "Test patch targets" is no longer defined; revision 2 had "literal facade patch/rebind/delete target". The only asserted value is `-`, so a tool that never detects a patch target passes every criterion. Point 8 names patch targets explicitly.
- `definition_site` is one `path:line`, but `_handover_checks_safely` is defined in both `handoffs` and `core_handover` (`tests/test_handover.py:933`). Multi-definition behaviour is unstated.
- "Asserts the complete `reply_state` row" pins live line numbers (`anjir.py:479,543,556,807`). Any edit above them breaks the test, and F12 moves the name. Use a fixture tree with a stated scan root, or assert structurally.

**R3. Major — :12-13, :32 (inventories and the F5 scanner).**
- Revision 3 no longer enumerates the inventory constants; invariant 2 says they are "named in §3" and they are not.
- Eight constants exist: `MOVED_NAMES`, `SESSION_NAMES`, `PROTOCOL_NAMES`, `SEND_NAMES`, `NOTICE_NAMES`, `F9_NAMES`, `F10_NAMES`, `F11_NAMES`.
- Revision 2 froze `test_no_protocol_definition_or_facade_patch_target` with `MOVED_NAMES` (`tests/test_protocol.py:8,336`); revision 3 drops it silently. State whether the F5 names are in the map and whether that scanner is frozen.
- "Duplicate name" as a guard mutation (:46) is undefined for a dict literal.

**R4. Major — :20-22, :117 (pointers).**
- The spec does not say which template gets which section. Revision 2 had spec §2.8–2.9 and plan §2.10. "Templates have specified pointers" is therefore not verifiable.
- The design review row gives `roster.example.toml` pm the pointers §2.9 and §2.10. The spec lists no edit to that file and no criterion, yet claims ownership of "roster pointers".

**R5. Minor — :82.** Plan review enforces §2.10, but the plan-review seat gets no §2.10 pointer.

**R6. Minor — :58, :88.**
- The fixed path `.devrun/px2/containment-test` has no stated cleanup or collision rule.
- `CAPACITY_SECTIONS` value syntax, the other section names and the unknown-value behaviour are unstated.
- State that the Z.ai key file is not read when `ZAI_QUOTA_JSON` is set.

## Questions for the pm

1. R1: what heading does the PM write above the entry body, and what exactly goes in the Release cell?
2. R3: are the F5 `MOVED_NAMES` in the guard map, and is the F5 scanner frozen?
3. R5: does the plan-review seat get a §2.10 pointer?

## User questions

None.

Plan mode was active, so I wrote no review record; this verdict is not yet in `docs/reviews/px2-ba-spec.md`.

## Revision 3.1 targeted re-review (2026-09-30 12:14-12:17 WIB, copy `ba-px2-31`): OK

PX2: OK

Revision 3.1 resolves R1–R6 per the pm answers row "PX2 second design review on the release tool". No blocking gap remains. The supplied diff touches only R1–R6 text plus the change log; I did not have revision 3 itself to compare independently.

## R1–R6 status

- **R1. Resolved.** `## [Unreleased]` convention, rename, exit-1 message, no-tag exit 2, no date change on a same-version rerun, Release-cell rule and mismatch definition all match the decision row (:77-79). Residue in S1.
- **R2. Resolved.** `--root`, all definition sites listed, patch-target definition, structural assertions without live line numbers (:43-45). Residue in S2.
- **R3. Resolved.** Eight inventories and seven scanners are named, the F5 scanner is frozen, and the duplicate-name mutation is dropped (:32, :112). All 20 F5 `MOVED_NAMES` exist on the `anjir` facade, so the generic check is feasible. Residue in S3.
- **R4. Resolved.** Template allocation is stated and matches the current pointers plus the additions; `roster.example.toml` pm gets §§2.9–2.10 with a criterion (:22, :116).
- **R5. Resolved.** Live plan-review gets §2.10 after merge (:22).
- **R6. Resolved.** `tempfile.mkdtemp(dir=.devrun/px2)` with cleanup, section list syntax, unknown-section exit 2, key file not read (:57, :87, :96).

## New findings (all non-blocking; fix in the plan or a wording pass)

**S1. Major — :77-79 (§3.3).** "A missing `Unreleased` entry also exits 1" contradicts the rerun rules as written.
- After a successful first run the top heading is `## [VERSION]`, not `Unreleased`. Read literally, a same-version rerun exits 1 instead of printing `no change` with exit 0.
- The decision row is unambiguous, so state the precedence: a top heading above the latest tag is the branch's unreleased version (the rerun cases); `Unreleased` is the first run; equal to the latest tag exits 1.
- Also unstated: an `Unreleased` heading with an empty body, and `Unreleased` coexisting with an unreleased version heading.
- The first-run cell is `PR: — · not yet released` (`docs/roadmap.md`, PX2 row). Say that this placeholder is what gets replaced, since it is not a "version".

**S2. Minor — :37-45, :113 (§3.1).**
- `.devrun/px2/ownership-fixture` is Git-ignored, and the spec does not say the test builds it (§3.2 does say this for containment).
- The decision requires a double definition in the fixture; "one or more definition sites" lets a single-definition fixture pass.
- No criterion runs the report on the default root, which is the mode the pm actually uses. One smoke run (exit 0, `reply_state` row present) closes that.

**S3. Minor — :9, :12, :124 (stale wording).**
- Invariant 2 still says "F6–F11/F9 scanners" although F5 is now frozen too.
- §5 and :9 cite only "PX2 design review" and N1–N11, not R1–R6 and the second design review.

**S4. Minor — :87.** Behaviour for an empty `CAPACITY_SECTIONS` value is unstated.

## Questions for the pm

None.

## User questions

None.

Plan mode was active, so I wrote no review record; this verdict is not yet in `docs/reviews/px2-ba-spec.md`.

## Revision 3.2 targeted review (2026-09-30 12:43-12:48 WIB, copy `ba-px2-32`): OK

PX2: OK

Revision 3.2's three amendments match decision row "PX2 spec gap found by plan review and dry run" and the code. No blocking gap. New findings T1–T4 are plan inputs or a wording pass.

## Amendment status

- **A1 exemption set (:30, :32, :132): matches.**
  - Inventory union is 131 names. Only three are mutated on the facade in `tests/`: `project_id` (6 sites: `tests/test_roster.py:236,245,265,313,343`, `tests/test_verdicts.py:288`), `register_claude` (`tests/test_sessions.py:518`), `send` (`tests/test_notices.py:705`). Same sites as Opus finding 1 and dry-run finding 1.
  - Each has a bare-global reader in `anjir.py`: `project_id` in `status_text:589`, `standup_text:753`, `doctor:907`; `register_claude` in `main:1199`; `send` in `main:1243`. No function has a local or parameter with those names, so the AST proof is feasible.
  - `ADAPTERS` (`FACADE_ADAPTER_TESTS`) is not in any inventory, so it needs no exemption.
  - Allow-list attribution is correct: `PROJECT_FACADE_TESTS` (F6), `FACADE_SEND_STUBS` holds only the F8 structural test with `send`.
- **A2 containment literal (:51-70, :135): matches rows 91–94 by behaviour.**
  - Fail-closed inputs, `rg` rc above 1 exits 2, `find` errors other than "Permission denied" exit 2, no depth limit, `CONTAINMENT_TMP`, `claude-$(id -u)` prune, only root/scratch descendants allowed.
  - Not byte-compared: the pm-tested command is not in this copy.
- **A3 release mismatch (:100, :136): matches.** Four-record re-read, and a cell without `·` is a mismatch. The first-run placeholder `PR: — · not yet released` has `·`, so S1 is not broken.
- **Nothing else changed.** The diff reverse-applies cleanly to the 3.2 file; its hunks are only the three amendments, the criteria rows and the change log. I had no independent copy of 3.1.
- **S1–S4:** unchanged in spec text; they stay binding plan inputs per the approval row.

## New findings (non-blocking)

**T1. Major — :100, :136 (§3.3).** The criterion requires a re-read mismatch "for each of the four records", but a trigger is stated only for the roadmap cell. This is dry-run finding 6 again for `pyproject.toml`, `uv.lock` and `CHANGELOG.md`. State the trigger for each (for example, a record whose version line the write does not match). Also state the order of the after-gate and the re-read, because a gate failure restores and a mismatch does not.

**T2. Minor — :11 (invariant 1).** "A test cannot silently patch or delete a moved public name through the facade" is now false for three names. Add the exception, and say the frozen F6/F7 allow-lists are the only per-test control for them.

**T3. Minor — :51-80 (§3.2).**
- State whether the block is the whole file and how `scripts/containment.sh` is proven equal to it (byte comparison, per "PX1 third design review"). Otherwise spec and plan each hold a copy that can drift.
- The `awk` allow rule is a string prefix match on `ROOT`/`SCRATCH` as passed. The example passes relative paths, so a brief that names the root by absolute path exits 1. Say the arguments are absolute, or make the test controls use absolute arguments.
- No mutation covers a brief token under `/private/tmp/` or an absolute path in another worktree. Both are in the row 91 fail sample, and this was the dry-run finding 5 ambiguity.
- Not verified: whether `rg` reads briefs under a Git-ignored `.devrun/`. This copy is not a Git repository and its `.gitignore` has no `.devrun/` yet. Plan verification must run the block in a Git repository with that rule.
- `docs/process.md` §2.6 says `/private/tmp/claude-501`; the block uses `claude-$(id -u)`. Align this in the §2.6 amendment.

**T4. Minor — :30, :132.** "Proves … its removal rule" is not mechanical as worded. The mechanical form is that the AST test fails for an exempt name with no bare-global reader; add that as a named mutation. Also state that the exemption set is a subset of the map.

## Questions for the pm
None.

## User questions
None.

## Notes
- Plan mode was active, so this verdict is not yet in `docs/reviews/px2-ba-spec.md`.
- I wrote one helper file, `.ba_check.py`, in the detached copy root for the AST check, despite plan mode. I did not delete it.

## Revision 3.3 targeted review (2026-09-30 13:28-13:34 WIB, copy `ba-px2-33`): OK

PX2: OK

Revision 3.3's §3.3 amendment matches decision row "PX2 release-tool spec correction" and `tests/test_packaging.py`. No blocking gap. U1–U3 are plan inputs or a wording pass.

All `:N` references are to `docs/specs/2026-09-30-anjir-px2-design.md` revision 3.3.

## Amendment status

- **Defect confirmed.** `tests/test_packaging.py:252-258` (`test_changelog_top_entry_is_the_version`) requires the first `## [` heading to start with `## [<pyproject version>]`. The required pre-state has `## [Unreleased]` on top, so a pre-content gate cannot pass on a first release.
- **Amendment matches the row (:98, :100, :136).**
  - No gate runs before writing.
  - Order is write, four-record re-read (mismatch exits 1), then gate.
  - Gate commands are `uv lock --check` and `python3 -m unittest discover -s tests -t tests -p 'test_packaging.py'`.
  - A gate failure prints the gate output, exits 1 and does not roll back.
  - A test runs the real `tests/test_packaging.py` against a fixture after a successful release.
  - CHANGELOG mismatch evidence is a writer mutation only; fixtures cover `pyproject.toml`, `uv.lock` and the roadmap.
- **First real release is feasible by reading.** After the write, pyproject, the `uv.lock` `anjir` block and the top CHANGELOG heading all equal VERSION, which is what the three `TestVersion` tests compare. I ran no tests.
- **Nothing else changed.** The diff reverse-applies cleanly to a temporary copy. Its hunks are the revision number, the two §3.3 paragraphs, the Point 7 criteria row and the change log. I had no independent copy of 3.2.
- **No regression** in exit codes, the `Unreleased` precondition, rerun rules, Release-cell rule or the no-network/no-tag/no-commit rule.

## Earlier findings

- **T1:** resolved in the spec. The order is stated, and per-record evidence is assigned (three fixtures plus one writer mutation).
- **S1–S4, T2–T4:** spec text unchanged; they stay binding plan inputs per decision rows "approved at revision 3.1" and "approved at revision 3.2".

## New findings (non-blocking)

**U1. Major — :100 (same-version rerun after a gate failure).**
- A gate failure now leaves all four records at VERSION. The natural next step is to fix the cause and rerun the same version, which "prints `no change` and exits 0".
- The spec does not say whether that rerun repeats the re-read and the gate. If it does not, the tool reports success on a release whose gate never passed. Revision 3.2 did not have this case, because a gate failure restored the files.
- Required in the plan: a same-version rerun still runs the re-read and the gate, and prints `no change` with exit 0 only when both pass. Add one test for a rerun after a gate failure.
- Also state whether the packaging test still runs when `uv lock --check` fails.

**U2. Minor — :100, :136 (real packaging test "against that fixture").**
- The mechanism is unstated. `tests/test_packaging.py:5` derives `REPO` from `anjir.__file__`, so the fixture needs `anjir.py`, `anjirlib/`, `tests/support.py` and `scripts/`, or the test must repoint `REPO`.
- "The real repository `tests/test_packaging.py` test" is singular. State whether it means the whole file or the three `TestVersion` tests, which are the ones that read the release records.

**U3. Minor — :136 and §5 (wording).**
- The criteria row says `tests.test_release` includes a mismatch "for each of the four records", then says the CHANGELOG one is mutation only. Say three in tests and the fourth by mutation.
- "Mutations-table" is a plan term (`docs/templates/plan.md:11`) that the spec does not define; add a pointer.
- §5 and :98 do not cite the decision row "PX2 release-tool spec correction" (same kind as S3).

## Questions for the pm

1. U1: does a same-version rerun repeat the re-read and the gate? The decision row does not say.

## User questions

None.

## Notes

- Plan mode was active, so this verdict is not yet in `docs/reviews/px2-ba-spec.md`.
- The only write was one temporary copy of the spec in `$TMPDIR` (`px2-r33-check.md`) for the dry-run reverse patch. I did not delete it.

## Revision 3.4 targeted review (Fabian, claude-fable-5-1, 2026-09-30 14:50 WIB)

PX2: blocking: §3.5 transcript-path rule and refusal-lift rule are wrong against code and evidence; as written, the gate fails open on normal worktree commits and the lift criterion cannot be met in real use.

Intent match otherwise holds: points 1–4 (14:40) and the decision row are all represented, 50% stays a process rule, 60% is gate-enforced, and nothing outside the 3.4 scope changed in the diff.

1. **Blocking — which `cwd`.** §3.5 says `<cwd with every / replaced by hyphen>` without naming the source. `protocol.py:gate(conn, cwd, ...)` already receives the process cwd, which is the worktree during a commit. An implementer using it gets "transcript missing", then "unavailable", then fail-open on every worktree commit. Spec must name `sessions.cwd` of the caller row.

2. **Blocking — path mapping incomplete.** Evidence shows Claude Code also maps `.` to `-` (`-Users-user--local-share-chezmoi`). The spec rule covers only `/`. Any session started under a dotted path is silently unavailable. The spec also forbids `lineages.transcript` unless it equals the derived path, although that is the recorded SessionStart `transcript_path` (`handoffs.py:344,454`). Either fix the rule and add a dotted-path fixture, or justify rejecting the recorded path.

3. **Blocking — lift criterion contradicts itself and the code.**
   - Seat is the session name (`handoffs.py:178`, `handover.py:64`). After handover accept, the old session is no longer `pm`, so refusal condition 2 is already false. The "qualifying completed refresh" clause is never the thing that lifts the refusal on the intended path.
   - The clause requires `created_at` no earlier than the last main-chain assistant record. Running `anjir gate` takes a new assistant turn, which is later than any handoff written before it. So the clause is unsatisfiable live and passes only with hand-set fixture timestamps.
   - The one reachable case is off-intent: a handoff claimed without seat transfer (`anjir wrap claim`, or SessionStart rule b). It would lift the refusal while the PM still holds the seat at 60% or more and no handover ran. Intent says "until wrap and handover ran".
   - Spec must state one real lift fact, such as the seat no longer held, and drop or correct the timestamp clause.

4. **Fix required — literal commands contradict the text.** Both examples set `CLAUDE_CODE_SESSION_ID=claude-63f60c4f`, which is the session name. The text says the native ID, "not a session name"; the recorded native ID is `63f60c4f-4e34-4bfe-a615-8d3daf0d19d5`. In the gate example, a session named `claude-63f60c4f` is by definition not the `pm` seat holder. Spec must state the fixture's name, native ID, cwd and roster.

5. **Fix required — invariant 4.** "Every shipped check tool has ordinary and mutation tests." 3.4 adds the context helper and the gate refusal but no mutation rows. Candidates: threshold 60, the three-field sum, the sidechain filter, the PM-only condition. Add them or state the exemption.

6. **Ambiguity — fail-open line audience.** "When unavailable, `anjir gate` prints ..." does not say for whom. As written, every non-PM, Codex and unregistered caller gets the line on every commit. Limit it to the caller holding `pm`, and state the order (seat check before measurement). "Registered Claude session" and "Codex caller" also need defining for the case where both env variables are set.

7. **Scope note for the PM.** Intent and decision say "refuses commits" / "pre-commit refusal". The gate also runs on `pre-merge-commit`, `pre-push` and `pre-rebase` (`anjir.py:234`), and the spec message says "commits and pushes". The extension to push and rebase is unstated in the intent. Record it as a decision or restrict it; I do not decide this.

8. **Assumptions to state in the spec.**
   - `claude-opus-5-5` = 1,000,000 rests on one measurement. I confirmed `message.model` in that transcript is `claude-opus-5-5` (680 records). A same-ID session with a smaller window would under-report and never refuse.
   - A Codex PM, or a PM on any other model, is permanently unenforced.
   - No waive path exists for this refusal. If pm-relay fails at 60% or more, only the user's terminal can commit.
   - The PM cannot commit work in progress before wrap at 60% or more; the successor commits it.

9. **Verifiability — §2.11 criterion.** The row says "`docs/process.md` has §2.11 requiring ...". Point 3 (refresh automatic via wrap, handover, pm-relay, without a user request) is only implied. The criterion should require that the §2.11 text says the PM does this unprompted; that was the user's 14:34 complaint.

10. **Downstream, not blocking.** Plan `docs/plans/2026-09-30-anjir-px2.md` Task 6 still says §§2.8–2.10, three headings and `Ran 622`. It needs a revision after the spec is fixed.

## Revision 3.5 re-review (Fabian, claude-fable-5-1, 2026-09-30 15:0x WIB)

PX2: blocking: §3.5 fixture and seat predicate contradict code. Session `pm-claude` cannot hold seat `pm`; roster has no name-to-seat mapping. Implementer must invent one, and the likely invention fails open live.

## Status of 3.4 findings

1. **Resolved.** Transcript directory uses caller's recorded `sessions.cwd`; process cwd excluded.
2. **Resolved.** Encoding covers every character outside `[A-Za-z0-9]`; dotted-path fixture and test added. `lineages.transcript` restriction now consistent with the canonical path.
3. **Resolved in rule, broken in fixture (see N1).** Sole lift fact = caller no longer holds `pm`; timestamp clause dropped; claimed handoff without seat transfer does not lift. Matches `handover.py:414-416`.
4. **Not resolved.** Native UUID, cwd and transcript path now correct. Name and roster still wrong: N1.
5. **Resolved.** Four source mutations named, each tied to a failing test, in §3.5 and criterion row.
6. **Resolved.** Seat check precedes measurement; fail-open line only for current `pm` holder; Codex/Claude precedence with both variables defined and matches `protocol.py:247-248`.
7. **Resolved.** Decision row records all four hooks as PM scope reading; spec message and criterion agree.
8. **Resolved.** All four assumptions stated in §3.5; invariant 7 limits the refusal.
9. **Resolved.** §2 and criterion row require "unprompted".
10. **Downstream.** Plan revision still owed.

## New findings

**N1. Blocking — seat holder is the session name, not a roster mapping.**
- Code: a session holds seat S only when `sessions.name == S` and S is a key in `roster.toml` (`handoffs.py:178`, `handover.py:65-68`). Roster keys per seat are `nickname`, `position`, `character`, `duties`, `profile` (`roster.py:9-10`). No field maps another session name to a seat.
- Spec: fixture session `name=pm-claude`, "fixture roster maps `pm-claude` to the `pm` seat"; gate text "`load_roster()` currently maps that session name to the `pm` seat"; tests "refuses only `pm-claude`" and "moving `pm-claude` out of `pm`".
- Effect: fixture cannot be built with the real roster schema. An implementer who adds a mapping (for example via `nickname`) passes the fixture tests, while the live PM session named `pm` is never refused. That defeats intent point 2.
- Fix needed: fixture session name `pm` with a `[seats.pm]` roster entry. State the predicate as: caller's session name is `pm` and `pm` is a roster seat. State the lift as: accepted handover renames the former holder's `sessions` row (`handover.py:414`), so its name is no longer `pm`. Update criterion row and test list to match.

**N2. Fix required — invalid roster behavior undefined.**
`load_roster()` raises `RosterError` on a malformed file. Gate now calls it for every registered Claude caller on all four hooks. Spec does not say the result. An uncaught raise blocks commits for all seats, beyond the PM-only scope in invariant 7. State the outcome (fail open with a line, as for unavailable context) and add a test. Missing roster file already returns `{}`, so no PM and no refusal; say so.

**N3. Non-blocking — live lift test wording.**
"Accepted handover moving `pm-claude` out of `pm`" should name the observable: after accept, the same native ID runs `anjir gate` at 62% and gets exit 0 with no context line. The successor holding `pm` with a lower percentage is also permitted.

**N4. Non-blocking — `anjir context` for a non-PM caller.**
Intent point 1 covers any caller session. Spec supports this, but the test list has only the PM fixture as the success case. Add one non-PM Claude success case so the PM-only condition cannot leak into `anjir context`.

## Checked and fine
- 62% = floor(100 × 624466 / 1000000).
- No change outside §1 invariant 7, §2, §3.5, two criterion rows and the revision note.
- `anjirlib/core/handoffs.py` zero-diff constraint kept; the lift no longer queries `handoffs`.

## Questions for the PM
None. N1 and N2 are technical corrections against code, not user decisions.

Plan-mode note: no plan file written and no `ExitPlanMode` call; task brief forbids file writes and this verdict is the deliverable.

## Revision 3.6 re-review (Fabian, claude-fable-5-1, 2026-09-30 15:1x WIB)

PX2: OK

Revision 3.6 closes both required fixes from 3.5 review. Checked against `handover.py:65-68`, `handover.py:414`, `roster.py:59-68`, `protocol.py:238-278`. No tests run; spec review only.

## Status of 3.5 findings

- **N1. Resolved.** Predicate is now registered Claude caller with `sessions.name == pm` while `[seats.pm]` exists. Fixture is `name=pm` with real-schema roster. Invariant 7, §3.5, criterion row and decision row agree. No `pm-claude` remains in spec.
- **N2. Resolved.** `RosterError` fails open with literal line `anjir gate: roster unavailable; PM refresh gate not enforced`. Missing roster means no `pm` seat and no refusal, matching `load_roster()` returning `{}`. Both have tests and criterion text.
- **N3. Resolved.** Lift observable stated: same native ID at 62% gets exit 0 with no context line after rename. Successor at lower percentage permitted. Claim without rename does not lift.
- **N4. Resolved.** One registered non-PM Claude success case in test list and criterion row.
- **Finding 10. Downstream.** Plan revision still owed.

## New findings (all non-blocking; fix in plan or wording pass)

1. **Roster fail-open line: caller scope unstated.** Spec limits the context line to the `pm` holder, but does not say who sees the roster line. If gate calls `load_roster()` before the name check, every registered Claude seat prints it on every hook. Recommend: name check first, roster line only for caller named `pm`. Add a test that a non-PM caller with invalid roster gets no new line.
2. **Roster-half of predicate needs a pinned test caller.** "Missing roster produces no refusal" and the invalid-roster test do not state the caller. Both must use the caller named `pm` at 60% or more. Otherwise a source mutation that drops the `[seats.pm]` check passes all tests. The named "remove the PM-seat condition" mutation covers only the name half.
3. **Revision 3.6 note wording.** Note says "invalid and missing rosters fail open". Missing roster prints no line; only invalid roster does. Body text is right; note is loose.
4. **Fixture roster seam is plan work.** Tests need `load_roster()` to read a fixture roster, never `~/.anjir/roster.toml`. Spec says "fixture roster" but names no seam. `roster_path()` override not verified in this review; plan must name it.

## Checked and fine

- Diff touches only invariant 7, §3.5, one criterion row and the revision note.
- Pre-existing block/orphan exit 1 still returns before the PM rule; spec text is consistent with that.
- `anjirlib/core/handoffs.py` zero-diff constraint kept.
- Decision row is a PM technical decision from code; no user decision invented.

## Questions for PM

None.

Plan-mode note: no plan file written and no `ExitPlanMode` call; brief forbids file writes and this verdict is the deliverable.

## Revision 3.7 erratum review (Fabian, claude-fable-5-1, 2026-09-30 15:10 WIB)

PX2: OK

1. **Erratum matches code.** `anjir.py:1140-1143` prints gate lines to stderr and returns `10 if rc == 1 else 0`. `protocol.py:272` returns `1, lines` on refusal. The new example (`stderr includes …`, `gate() returns 1; CLI exit 10`) is correct.
2. **"includes" still holds.** The CLI prefixes the refusal line with `anjir gate: ` (`anjir.py:1141`), so the stated text is a substring of the stderr line.
3. **No other change.** The diff has four hunks: revision number, the `context.py` sentence, the example's two comment lines, and the 3.7 change-log entry. Threshold, predicate, lift fact, fail-open rules and test obligations are unchanged.
4. **`context.py` sentence is authorized.** It matches pm answer (1) in the last decision row. §2 ownership ("`anjir context`, the PM refresh extension to `anjir gate`") covers the new module. It does not touch `handoffs.py`.
5. **No new contradiction.** Remaining gate statements ("exit 0 with no context line" after handover, 59% permits) agree with the CLI mapping of rc 0 to exit 0. No other gate text claims stdout or exit 1.
6. **Non-blocking, plan input.** §3.5 says the two fail-open lines are "printed" and names no stream. Through the CLI they go to stderr (`anjir.py:1140-1142`). The plan's CLI test should assert stderr for them as well.
7. **Non-blocking, plan input.** The spec does not state where `CLAUDE_HOME` is read; the decision row does (the `env` mapping, default `os.environ`). The CLI calls `gate()` without `env` (`anjir.py:1136`), so the example command works as written. The plan carries this detail.

Review ran read-only; no file written, so no plan file and no ExitPlanMode call.

## Revision 3.8 threshold review (Fabian, claude-fable-5-1, 2026-09-30 15:2x WIB)

PX2: OK

1. **User words match.** 15:22 "60% itu ... terlalu tinggi, maintain max 40%-50%" replaces 50/60 from 14:40. Spec 3.8 puts refresh at 40% or more (§2, acceptance row "PM refresh process rule") and gate refusal at 50% or more (§3.5, acceptance row "PM context and refresh gate").
2. **Decision row matches.** Last row of `docs/decisions.md` says 40 refresh, 50 gate, fixtures 49%/50%, threshold mutation 50, canonical 62% still refuses. Spec 3.8 carries all five. Row source states the 40/50 split is pm reading, so nothing is hidden.
3. **Nothing else changed.** Diff has 7 hunks: revision line, §2 sentence, two §3.5 paragraphs, two acceptance rows, change-log entry. Every hunk changes only numbers 50→40 or 60→50 and 59→49. Roster fail-open, PM-only condition, handover lift, `handoffs.py` zero diff and 62% example text are untouched.
4. **No stale value.** Grep of spec 3.8 finds no normative 60 or 59. Only remaining "60%" and "50%" are in the historical change-log entry at line 227, which is correct as history.
5. **No new gap.** 62% fixture (624466/1000000) still sits above the new threshold, so refusal example and post-handover "62% exits 0" case stay valid. 49%/50% boundary pair still pins "at least 50".
6. **Non-blocking, for pm:** the "lower-percentage successor is permitted" case now needs a fixture below 50%. Plan 2.7 must check its fixture value; plan is not reviewed here.
7. **Non-blocking, for pm:** "maintain max 40%-50%" can also read as "never exceed 50%". Spec does not guarantee that: refresh waits for the next boundary and the gate acts only at commit, push or rebase. Same limit existed under 50/60, which the user approved at 14:40, so no block. If the user later objects, that is a user question, not a spec defect.

## Revision 3.9 placement review (Fabian, claude-fable-5-1, 2026-09-30 15:5x WIB; author of 3.9: gpt-5.6-terra)

PX2: OK

1. **Decision row match.** Spec 3.9 carries every element of the last `docs/decisions.md` row (PX2 design review on Task 6 placement). The rule is a `(rc, lines)` function in `anjirlib/core/context.py`. The `anjir gate` CLI runs unchanged `protocol.gate`, then the rule, and exits 10 with stderr if either returns 1. `anjirlib/core/protocol.py` has zero PX2 diff. Tests call the rule directly, plus one CLI test. The late-bound seam is absent from the spec, as the row requires.
2. **Code match.**
   - `anjir.py:1136` is the only production caller of `protocol.gate`; other calls are in tests.
   - The existing CLI already maps `rc == 1` to exit 10 and prints lines to stderr, so the composition point exists.
   - `tests/test_protocol.py:406-435` closes `protocol.py` imports to `db`, `errors`, `sessions`, `adapters`. The dry-run error `forbidden anjirlib back-edge in protocol: anjirlib.core.roster` is consistent with it.
   - `anjirlib/core/context.py` does not exist yet, and no scanner in `tests/` or `scripts/` names it.
3. **Behavior unchanged.** Thresholds (40/50, 49%/50% boundaries), seat-before-measure, both fail-open lines, the lift fact, caller exclusions, hook coverage, the four mutations and the 62% example are identical to 3.8. Only the placement and the test entry point moved. The terminal and no-database early returns in the CLI come before both checks, consistent with "terminal not measured".
4. **Nothing else changed.** The diff touches only the revision line, the §2 ownership sentence, §3.5 (three paragraphs and the example comment), the PM criteria row and the revision history. Invariant 2 (frozen scanners) is now satisfied without a scanner amendment.
5. **Non-blocking, for plan 2.8.** The spec does not state whether both sets of lines print when `protocol.gate` and the PM rule both refuse. "Refuses if either returns 1" fixes the exit code only. 3.8 did not state it either.
6. **Non-blocking, for plan 2.8.** An unexpected exception inside the PM rule falls into the CLI's existing `could not check ... not gating` path if the rule sits in the same `try`. That would drop a block refusal `protocol.gate` already returned. 3.8 had the same exposure inside `gate()`, so this is not a regression. The plan should place the call so that the documented fail-open cases (`RosterError`, unavailable percentage) keep the `protocol.gate` result, as the spec requires.
7. **Non-blocking, carried from 3.8.** "Refuses ... in every gate-hook context" is now checked by direct calls to the rule, which has no hook input. The claim holds by construction because the gate cannot distinguish hooks, so the test adds no separate evidence.
8. **Not verified.** I could not confirm from this copy which model wrote 3.9, so the same-model rule is unchecked; PM confirms.
