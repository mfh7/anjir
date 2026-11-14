# PX2 plan review (Opus, claude-opus-5-5)

## Revision 1 (2026-09-30 12:22-12:42 WIB, copy `pr-px2-1`)

blocking: Task 1's map-driven guard breaks existing facade patches that tests legitimately need, so the suite cannot reach `Ran 558 OK` as written

1. **Blocking. Plan Task 1 and the Task 1 row of the Mutations table.**
   - **Evidence:** The union of the eight inventories is 131 names. Live, non-string tests patch mapped names on the facade:
     - `tests/test_roster.py:236`, `:245`, `:265`, `:313` and `:343` patch `project_id`.
     - `tests/test_verdicts.py:288` patches `project_id`.
     - `tests/test_sessions.py:518` patches `register_claude`.
     - `tests/test_notices.py:705` patches `send`.
   - These patches are needed. `status_text` stays in `anjir.py:589` and resolves `project_id` through facade globals, which are bound at `anjir.py:33`. Moving the patch to the core module would not reach that caller.
   - The frozen F6 scanner already allow-lists such cases (`tests/test_sessions.py:35-37`). The existing F9 guard only avoids this because `F9_NAMES` has no such name.
   - A guard covering all mapped names raises `AssertionError` in these tests. Task 1's file list is only `support.py` and `test_support.py`, so nothing handles them.
   - **Required change:** Get a PM decision (the spec is silent) and write it into Task 1. Two options:
     - an explicit exemption for names whose caller still lives in the facade, taken from the map or an allow-list;
     - a per-test allow-list that mirrors the F6 allow-list.
   - Then list the affected files, add tests for the exemption, and recompute the test counts.

2. **Major. Mutations table, rows 1–4 (§2.3; spec invariant 4).**
   - **Evidence:**
     - Rows 2 and 4 change fixture inputs ("fixture sources", "Fixture CHANGELOG"). They never mutate `scripts/ownership.py` or `scripts/release.sh`, so they show nothing about whether the tests catch a broken tool.
     - Row 3 only repeats the in-test input cases and names no tool mutation.
     - Row 1 targets `tests/support.py` for "remove a required `support` import", but that import lives in the `test_*.py` files. "Reintroduce a facade assignment" names no file.
     - None of the rows names the file, the exact edit and the expected failing test that §2.3 requires.
   - **Required change:** For each task, name concrete mutations of the tool itself and the test that must fail for each. Examples:
     - ownership: drop `patch.multiple` or `delattr` resolution; unsort the cells.
     - containment: skip the sibling scan; drop the `claude-$(id -u)` exclusion so a control fails; skip `~/` expansion.
     - release: skip rollback on a gate failure; roll back on a mismatch; accept a two-step version jump.

3. **Major. Task 6 and Mutations row 6.**
   - **Evidence:** The "documentation pointer check" is never defined, and there is no command for it. §2.3 requires the planned documentation check to be specified.
   - **Required change:** Give literal commands with expected output for:
     - the `§§2.8–2.10` headings in `docs/process.md`;
     - the exact pointer lines in `docs/templates/spec.md`, `docs/templates/plan.md` and the `[seats.pm]` profile in `roster.example.toml`.

4. **Major. The zero-diff proof in "Baseline and gates" and "Final cross-check".**
   - **Evidence:** Frozen items sit inside files that tasks edit:
     - `F9_NAMES` in `tests/support.py:14` (Task 1);
     - `F10_NAMES` at `tests/test_handoffs.py:425` and its scanner at `:550` (Task 5);
     - `NOTICE_NAMES` at `tests/test_notices.py:350` and its scanner at `:586` (Task 5).
   - A file-level diff cannot prove these are unchanged. The plan names no baseline commit and no command for "a baseline diff check".
   - **Required change:** Name the baseline commit. Add a comparison of the seven functions and eight constants at function and constant level (for example, compare AST source segments between the baseline and HEAD). Run it after Tasks 1 and 5 and at the final check.

5. **Major. Task 5, capacity tests.**
   - **Evidence, key-file bypass:** The gate runs with the real `HOME`. The key path `~/Backups/omniroute/keys/zai-codex.key` (`scripts/capacity.sh:38`) may exist there, so a mutation that reads the key succeeds silently and the bypass test would not notice.
   - **Evidence, "failure that continues":** Z.ai is the last section (`scripts/capacity.sh:37-39`) and the tests select only Z.ai. Continuing to the next section therefore cannot be shown offline.
   - **Required change:**
     - The bypass test sets `HOME` to an empty temporary directory and asserts empty stderr.
     - The failure test states what it actually asserts: exit 0 and exactly one Z.ai error line. If continuation must be proven, define an offline way to observe it.

6. **Minor. Task 6 criteria.** S3 is a spec-wording input (F5 frozen, second design review cited), and Task 1's text already covers it. Mapping S3 to Task 6 is wrong; move it to Task 1.

7. **Minor. Tasks 2 and 3, fixture location.** Task 2 does not say where its temporary fixture trees go. Task 3's `.devrun/px2` depends on the working directory. Anchor both at `<repo-root>/.devrun/px2`, create that directory in setup, and follow the spec §3.1/§3.2 example paths.

8. **Minor. Dry-run section.** "Normal literal task checks" for Tasks 2 and 5 is not defined. List the commands. The choice of Tasks 1, 3 and 4 for the risk-targeted dry run fits §2.3.

9. **Minor. Plan line 114.** A stray `OK` line looks like verdict text inside the plan. Remove it.

10. **Minor. Suite counts.** The counts add up (546 + 12 + 10 + 18 + 18 + 12 = 616), but finding 1 will change Task 1's count. I did not re-run the 546 baseline here: the session was read-only, and the dry run of Tasks 1, 3 and 4 is running separately.

Also checked:
- **S1, S2, S4:** All three binding inputs are covered: S1 in Task 4, S2 in Task 2, S4 in Task 5.
- **Import rule:** Only `test_atria_usage.py` and `test_quota.py` import neither `support` nor `anjir`/`anjirlib`. `test_packaging.py` imports `support` but not `anjir`/`anjirlib`, which the rule allows.
- **Test-first:** Every task writes its tests first.
- **Scope:** Nothing changes outside PX2 scope.
- **Copied text:** The plan copies no code or long text.

## Revision 2 (2026-09-30 12:55-13:20 WIB, copy `pr-px2-2`)

blocking: the Task 1 mutant named for T4 cannot fail the AST test, so the binding T4 input is not met; the Task 4 packaging gate and all four Task 6 doc checks also fail as written.

Everything below was checked read-only in `pr-px2-2`. I ran nothing that writes files, and did no literal dry run of my own.

1. **Blocking. Task 1 line 38; Mutations row 1 (T4, §2.3).**
   - **Evidence:** The plan calls `reply_state` "mapped" and says "no facade function bare-reads it". Both claims are false.
     - `reply_state` is defined in `anjir.py:479`.
     - It is in none of the eight inventories (131-name union computed by AST).
     - `_open_verdicts_lines`, `_unanswered_lines` and `log_text` in `anjir.py` read it as a bare global.
   - Adding it to the exemption set fails only the exact-set and subset-of-map tests. The AST caller test still passes. The one basis the spec allows for an exemption therefore has no mutation evidence.
   - **Fix:** Use a mapped name that no `anjir.py` function reads, for example `AUTO_KEY`. Expected result: the subset test passes and the AST test fails. Correct the wording in lines 38 and 124.

2. **Major. Task 4 gates (spec §3.3 "`python3 -m unittest tests.test_packaging`").**
   - **Evidence:** I ran `python3 -m unittest tests.test_packaging` in this copy and got `FAILED (errors=1)`. `tests/test_packaging.py:2` does `from support import *`, and `tests/` has no `__init__.py`. This is the same cause as dry-run finding 2.
   - The plan fixed the gate commands inside the plan but left `release.sh`'s gate command unpinned. Fixture tests that stub the gate will pass, yet the first real `release.sh VERSION PX2` run fails its pre-gate.
   - **Fix:** Pin the gate to `python3 -m unittest discover -s tests -t tests -p 'test_packaging.py'` and record it as a PM-decided deviation from the spec. Add one test that proves the gate runs the real packaging test module, not a stub.

3. **Major. Task 6 line 112; Mutations row 6.**
   - **Evidence:** Every check writes `\\.` inside single quotes, so `rg` gets a regex that needs a literal backslash. `rg -n '^### 2\\.(6|7) ' docs/process.md` gives exit 1 with no output. The same pattern with `\.` matches lines 34 and 46.
   - All four checks therefore exit 1 even after a correct change. The row 6 mutation "exits 1" proves nothing.
   - **Fix:** Use single `\.` in all four commands.

4. **Major. Task 4 line 82 (T1).**
   - **Evidence:** A real mismatch trigger is defined only for the roadmap record (a Release cell with no `·`).
   - For `pyproject.toml`, the `uv.lock` `anjir` line and the CHANGELOG heading, the tests "mutate the candidate writer or fixture seam". No seam exists in spec §3.3. A test that edits the script it tests is the in-memory-only evidence that invariant 4 rejects.
   - **Fix:** For each record, name a fixture input that makes the unmodified writer leave the reread divergent. Example: a `pyproject.toml` whose version line format the writer does not match. Keep writer edits in the Mutations table only.

5. **Major. Task 5 lines 96–98; Mutations row 5 (spec §3.4 "uses both seams with Z.ai only").**
   - **Evidence:** The plan adds an "offline continuation seam" and a "fixture-path fake next provider section", but defines neither.
     - `CAPACITY_SECTIONS` accepts only four names and exits 2 on anything else.
     - Z.ai is the last section in `scripts/capacity.sh:37-39`, so nothing runs after it unless dispatch follows list order.
     - The seam goes beyond the spec's two seams and its "Z.ai only" test rule.
   - **Fix:** Either (a) define the exact seam (variable name, which real section it replaces, and that dispatch follows `CAPACITY_SECTIONS` order) with a PM scope decision, or (b) drop the continuation test and its mutation. In that case, assert exit 0 plus exactly one Z.ai error line, as spec §3.4 allows.

6. **Major. Baseline and gates line 32; Task 1; Mutations row 1 (§2.3, invariant 4).**
   - **Evidence, git dependency:** The frozen-item verifier is a test in the discovered suite and runs `git show e0129c1:<file>`. `e0129c1` exists in the main repo (PX1 merge). This review copy has no Git repository, and a shallow clone lacks that object, so the whole suite fails there. That affects detached copies used by review and QA seats.
   - **Evidence, no mutation:** The verifier is a check tool, but no mutation breaks it (for example, one changed byte in `F9_NAMES`).
   - **Fix:**
     - Keep the verifier out of the discovered suite: a dedicated gate command or file, run after Tasks 1 and 5 and at the final gate. Or state that it fails with a clear message when the object is missing, and require a full clone for every seat.
     - Add a mutation that edits one frozen item and must fail the verifier.

7. **Major. Task 3 line 66 (T3; spec §3.2 literal block, line 64).**
   - **Evidence:** `find` walks both `$tmp` and `$(dirname "$root")`. Spec §3.2's example puts `CONTAINMENT_TMP` beside `ROOT`, as a relative path.
     - With an absolute `ROOT` and a relative `CONTAINMENT_TMP`, the `-path "$tmp/claude-$(id -u)"` prune does not match during the absolute sibling walk. The exclusion control then reports the `claude-uid` file.
     - Because the tmp tree sits inside the sibling scan, removing `"$tmp"` from `find` goes undetected. The "effects in `CONTAINMENT_TMP`" property is never tested on its own.
   - **Fix:** Require an absolute `CONTAINMENT_TMP`, and place it outside `dirname(ROOT)`, for example `T/tmp` with `ROOT=T/w/root`. Add a mutation that drops `"$tmp"` from `find`, and a mutation that drops the `claude-$(id -u)` prune.

8. **Minor. Task 1 line 38; Task 5 line 96.**
   - **Evidence:** Task 1 lists 12 items but claims 14 tests. Task 5 lists about 10 but claims 13. The totals add up (546+14+10+18+18+13=619; conditional 560/578/596), but the per-test names are not literal (dry-run finding 4 carries over).
   - **Fix:** List the method names, or split the combined items explicitly.

**Earlier findings:**
- **Plan-review 1:** resolved.
- **Plan-review 2:** partly resolved. Tool mutations are named, but findings 1 and 6 above are open.
- **Plan-review 3:** intent resolved, but the commands are broken (finding 3).
- **Plan-review 4:** the design is resolved, but finding 6 is new.
- **Plan-review 5:** the bypass is resolved; continuation is open (finding 5).
- **Plan-review 6, 7, 8, 9:** resolved.
- **Plan-review 10:** counts are correct.
- **Dry-run 1, 3, 5:** resolved.
- **Dry-run 2:** resolved for the plan's gates, but not for the release gate (finding 2).
- **Dry-run 4:** open (finding 8).
- **Dry-run 6:** resolved for the roadmap record only (finding 4).

**Also checked, no finding:**
- S1–S4 and T2 are each mapped to a task.
- T3 is covered (byte-compare, absolute `ROOT`/`SCRATCH`, `/private/tmp/` token, other-worktree token, Git repo with `.devrun/` ignored, §2.6 `claude-$(id -u)`), apart from finding 7.
- Tests are written first in every task.
- Choosing Tasks 1, 3 and 4 for the risk-targeted dry run follows §2.3.
- Nothing changes outside PX2 scope.
- The plan copies no code or long text.
- The F8 function-local import at `tests/test_notices.py:550` exists as described.
- No frozen scanner references `_F9FacadeGuard`, so replacing the guard class is safe.

## Revision 2.1 targeted re-review (2026-09-30 13:21-13:27 WIB, copy `pr-px2-3`)

blocking: the pinned real packaging gate always fails its pre-gate on the `## [Unreleased]` pre-state that the spec requires, and the CHANGELOG mismatch fixture exits 1 at the S1 precondition before any write. T1 is therefore not met for CHANGELOG, and the tool fails on its first real use.

I checked this read-only in `pr-px2-3`. I ran no tests and did no literal dry run. The evidence below comes from reading the code and the diff.

**Earlier findings, plan review rev 2**
- **1 (T4 mutant):** Resolved. In `anjir.py`, `AUTO_KEY` appears only in the import at line 41, so no function reads it as a bare global. It is mapped in the F10 inventory (`tests/test_handoffs.py:426`), so the subset test passes and the AST-reader test fails.
- **2 (release gate):** Partly resolved. The command is pinned, but see new finding 1.
- **3 (doc regex):** Resolved. All four checks now use a single `\.`.
- **4 (per-record triggers):** Partly resolved. The pyproject, uv.lock and roadmap forms are acceptable; the CHANGELOG form is not (new finding 2).
- **5 (continuation seam):** Resolved. The seam, its test and its mutation are removed.
- **6 (frozen verifier):** Resolved: `scripts/verify_frozen_items.py` runs outside discovery, with exit 2 and a byte-change mutation. `F9_NAMES` lives in `tests/support.py:14`, so "In `tests/support.py`" in row 1 is consistent. See new finding 4 for wording.
- **7 (`CONTAINMENT_TMP`):** Resolved for setup and the two new mutations, but row 3 dropped other mutations (new finding 3).
- **8 (method names):** Resolved for Tasks 1 and 5: 14 and 13 names are listed and the counts match. Task 4 has a new count problem (new finding 5).

**Dry-run findings, rev 2**
- **1 (F9 scanner and literal forms):** Resolved. Tests call `type(anjir).__setattr__`/`__delattr__` with names taken from the map, plus `test_guard_test_calls_do_not_use_f9_literal_forms`. The F9 scanner only flags literal and loop forms (`tests/test_outbox.py:1437-1445`). The dry run's workaround reached `Ran 560 OK`.
- **2 (Tasks 1+4 count):** Resolved: 546 + 14 + 18 = 578.
- **3 (`reply_state` under-specified):** Resolved by `AUTO_KEY`. No re-export clause is needed.
- **4 (fixture seam):** Partly resolved (new finding 2).
- **5 (uv.lock anchor and roadmap cell):** Resolved. The `anjir` `[[package]]` block is the anchor, and the target is the SLICE row's last Release cell with `PR:` text and the closing `|` preserved.

**New findings**

1. **Blocking. Task 4 changed line (gate pin); spec §3.3 gates before candidate content; PM steps.**
   - **Evidence:** `tests/test_packaging.py:252-258` (`test_changelog_top_entry_is_the_version`) takes the first `## [` line and asserts it starts with `## [<pyproject version>]`.
     - The pre-state that S1 requires has `## [Unreleased]` on top, so the pre-content run of the real gate fails.
     - The script then restores the files and exits 1.
     - The pre-gate therefore fails on every first release, including the PM's `release.sh VERSION PX2` at PR-ready.
   - **Why the tests miss it:** Fixture tests pass, because each fixture repo supplies its own `tests/test_packaging.py`. The new "invokes the real command" test only checks the command string, not what the real module does with the pre-state.
   - **Fix:** Get a PM-decided spec deviation. For example, the pre-gate runs `uv lock --check` plus the packaging tests except `test_changelog_top_entry_is_the_version`, named explicitly; the after-gate stays the full module. Add one test that runs the real repository `test_packaging.py` against a fixture with an `Unreleased` top heading and expects the pre-gate to pass.

2. **Blocking. Task 4 T1 CHANGELOG fixture: "top heading is neither a version nor `Unreleased`".**
   - **Evidence:** Spec §3.3 and the plan's own S1 text say a missing `Unreleased` entry exits 1 before any write. With that fixture, a correct script exits at the precondition.
     - No write happens, no after-gate runs, and no reread happens.
     - The case's required assertion ("after-content packaging gate ran before the four-record reread", then "lists its divergent file(s)") therefore fails against a correct implementation.
     - The same wording is in the pm row in `docs/decisions.md`.
   - **Fix:** Name a CHANGELOG fixture that passes the S1 precondition but that the specified rename leaves divergent. If none exists without coupling to the implementation, record a PM deviation: CHANGELOG mismatch evidence comes from the row 4 writer mutation only, and the `lists divergent file` path is covered by the other three records.

3. **Major. Mutations row 3 (§2.3; spec §3.2 "sibling effects"; T3 `/private/tmp/` token).**
   - **Evidence:** Revision 2.1 replaced the rev 2 mutations ("remove `$(dirname "$root")` from `find`" and "broaden allow rule to `/private/tmp/` descendants") instead of adding the two new ones. My rev 2 finding 7 asked for additions.
   - After the change, the sibling-effect scan and the token allow rule have no delivered-file mutation. §2.3 requires one for every changed acceptance property.
   - **Fix:** Restore both rev 2 mutations next to the two new ones (four in row 3), each with its named failing test.

4. **Minor. Baseline and gates, verifier sentence.**
   - **Evidence:** "it exits 0 with `OK`, or exits 2 with a clear missing-`e0129c1` diagnostic" reads as if either outcome passes the gate.
   - **Fix:** State that the gate passes only on exit 0 with `OK`, and that exit 2 is a failure requiring a full clone.

5. **Minor. Task 4 count.**
   - **Evidence:** Revision 2.1 adds "one test proves the script invokes this real packaging-test command", but Task 4 still says "Write 18 tests". The downstream counts 578, 596, 606 and 619 assume 18. The dry run's 18 did not include this test.
   - **Fix:** Either state which of the 18 tests carries the proof, or raise the count to 19 and update every downstream count.

**Also checked, no finding:** Task 1 and Task 5 method lists; Task 5 mutation row after the continuation removal; the Final cross-check wording.

## Revision 2.2 targeted re-review (2026-09-30 13:28-13:34 WIB, copy `pr-px2-4`)

blocking: the one test meant to prove the release tool works on its first real use is underspecified. As written, it can pass without checking the fixture at all, so the fix for my rev 2.1 finding 1 is not proven.

I did this read-only in `pr-px2-4`. I ran no tests and did no literal dry run, because plan mode blocks execution. The evidence comes from reading the code, the 2.1→2.2 diff and spec revision 3.3.

**My findings on revision 2.1**
- **1 (pre-gate fails on first release):** Resolved in the design. Spec §3.3 now runs no gate before writing, and the plan's Task 4 text follows it. The proof of this fix is broken, though (new finding 1).
- **2 (CHANGELOG fixture exits at the S1 precondition):** Resolved. The CHANGELOG fixture is removed, and CHANGELOG evidence now comes only from the writer mutation. That mutation row names the wrong expected failure (new finding 2).
- **3 (row 3 mutations dropped):** Resolved. Row 3 now has four mutations. The sibling-effect and `/private/tmp/` token tests exist in Task 3.
- **4 (verifier wording):** Resolved. Only exit 0 with `OK` passes; exit 2 is a failure that requires a full clone.
- **5 (Task 4 count):** Resolved. Task 4 now has 19 tests, and the downstream counts add up: 607 = 588 + 19, 620 = 607 + 13, and the dry-run counts 579 (Tasks 1+4) and 597 (Tasks 1+3+4) match.

**New findings**

1. **Blocking. Task 4: "After a successful fixture release, one test runs the real repository packaging-test command against that fixture and expects it to pass."**
   - **Evidence:**
     - `tests/test_packaging.py:4-5` sets `REPO = dirname(anjir.__file__)`.
     - `anjir` is resolved by `tests/support.py:7`, which puts the parent of the `tests/` directory on `sys.path` and then imports `anjir`.
     - The tests in that module read `REPO/pyproject.toml`, `REPO/CHANGELOG.md` and `REPO/uv.lock`. They also run `REPO/anjir.py --version`, `scripts/anjir-wrapper.sh`, `scripts/install.sh` and `anjir.install_hooks`.
   - **Consequences:**
     - If the developer runs the command from this worktree, the test checks the worktree's files, not the fixture's. It passes or fails regardless of what `release.sh` did.
     - If the developer copies only `tests/test_packaging.py` into a minimal fixture, the `from support import *` import fails.
     - In the earlier dry run, each fixture carried its own stub `tests/test_packaging.py`. Nothing in the plan says this test is different.
   - **Fix:**
     - State that this test's fixture is a full copy of the tracked tree, for example `git archive HEAD | tar -x` into the `mkdtemp` directory, then `git init`, a tag, and an `Unreleased` CHANGELOG.
     - State that `release.sh` runs with `cwd` set to that fixture, so its own gate runs the real module there.
     - Assert exit 0, and assert that `REPO` resolved inside the fixture, for example by checking the fixture's pyproject version.

2. **Major. Mutations row 4, first half: "leave the old value in each of four writers in turn … fails that record's mismatch/no-rollback test".**
   - **Evidence:**
     - The pyproject, uv.lock and roadmap mismatch fixtures are already divergent, so leaving the old value in their writer still gives exit 1 and the same listing. The mismatch tests stay green.
     - There is no CHANGELOG mismatch test at all.
     - The dry run already showed this in revision 2 (finding 4): `TestPerRecordSuccess` is the test that mutations 4a–4d broke.
   - **Fix:**
     - Change the expected result: the four-file-only success test fails with exit 1 and stdout listing exactly that file as divergent.
     - For the CHANGELOG writer, name `CHANGELOG.md` explicitly in that listing. This is now the only CHANGELOG mismatch evidence under spec §3.3 and the Point 7 criterion.

3. **Minor. Revision header: "binding inputs S1–S4 and T1–T4 from the two approved-spec rows".**
   - **Evidence:** Revision 2.2 also implements the third row, **PX2 release-tool spec correction**, in `docs/decisions.md`.
   - **Fix:** Cite that row as well.

**Also checked, no finding:**
- Row 4 second mutation ("move the gate before the reread"). The divergent cases assert that the gate never runs, so that test can catch it.
- The Task 5 count and the Task 6 and final-gate counts (620).
- The spec §3.3 text matches the Task 4 text.
- `uv lock --check` in a fixture: `dependencies = []` and `source = { virtual = "." }` mean it needs no network. I have not run it; the dry run should confirm it.

## Revision 2.3 targeted re-review (2026-09-30 13:35-13:40 WIB, copy `pr-px2-5`): OK with findings 1-2

OK

Read-only re-review of revision 2.3, done in `pr-px2-5`. No tests or literal dry run were run because plan mode blocks execution. The evidence comes from the 2.2→2.3 diff, spec §3.3, the last row of `docs/decisions.md`, `tests/test_packaging.py`, `anjir.py:195-197` and `docs/roadmap.md:68`.

## Status of my revision 2.2 findings

- **1 (blocking, first-release test can pass without checking the fixture): resolved.**
  - The fixture is now a full tracked-tree copy made with `git archive HEAD | tar -x`, and `release.sh` runs with `cwd` set to that fixture.
  - The test asserts exit 0 and that the fixture's `pyproject.toml` carries VERSION.
  - `tests/support.py` puts the fixture root on `sys.path`, so `REPO` resolves inside the fixture.
  - `anjir.py:197` reads the version from the `pyproject.toml` next to it, so `test_version...` checks what `release.sh` wrote.
- **2 (major, row 4 expected failure was wrong): resolved.** Each writer mutation now breaks the four-record success test with exit 1 and names exactly the mutated file. `CHANGELOG.md` is named explicitly.
- **3 (minor, missing citation): resolved.** Both decision rows are cited at `docs/plans/2026-09-30-anjir-px2.md:111`, and the header lists U1–U3.

## BA plan inputs

- **U1: partly resolved.** The same-version rerun now repeats the reread and both gates before printing `no change`, and the rerun-after-gate-failure test is added. The plan does not prove that `uv lock --check` actually runs (new finding 1).
- **U2: resolved.** The whole real `tests/test_packaging.py` runs through the full-tree fixture.
- **U3: resolved.** The plan now says three mismatch fixtures and a fourth by writer mutation, as required.

## Counts

All counts are consistent: 20 tests in Task 4, 608 after Task 4, 621 after Task 5 and in Task 6 and the final gate, 580 for dry-run Tasks 1+4, and 598 for Tasks 1+3+4. The only remaining 19/607/620 is the revision 2.1 history line at `:43`, which is expected.

## New findings

1. **Major. The `uv lock --check` half of the gate is unproven (`docs/plans/2026-09-30-anjir-px2.md:109,111`; Mutations row 4).**
   - **Evidence:**
     - U1 requires that the gate runs both commands and exits 1 if either fails.
     - The tests listed are one "gate failure without rollback" test, one real-packaging-command test and the rerun-after-gate-failure test. None of them makes only `uv lock --check` fail.
     - No mutation removes that command.
     - If `release.sh` never calls `uv lock --check`, every listed test still passes. The first real release also passes, because the fixture's `uv.lock` is consistent.
   - **Fix:**
     - Add an offline seam: put a fake `uv` first on `PATH` that exits 1 with a marker line, while the packaging gate passes.
     - Assert exit 1, the marker in the output, and content kept with no rollback.
     - Add a row 4 mutation: "drop `uv lock --check`" fails that test.
     - Recount if this is a new test rather than a case folded into the existing gate-failure test.

2. **Minor. The rerun-after-gate-failure test has no stated expected result (`:109`).**
   - **Evidence:** The plan only says it "covers that rerun". An implementation that prints `no change` and exits 0 on a still-failing gate matches that wording just as well as the correct one.
   - **Fix:** State the expectation. With the gate still failing, the rerun exits 1, prints the gate output, does not print `no change`, and does not change the heading date.

3. **Minor. The first-real-release fixture leaves the tag and SLICE open (`:111`).**
   - **Evidence:**
     - The archived `CHANGELOG.md` top heading is `## [0.17.2]`, and `pyproject.toml` says `0.17.2`.
     - Under S1, if the fixture tag is anything other than `v0.17.2`, then `0.17.2` counts as an unreleased version heading next to `## [Unreleased]`, and the run exits 1.
     - SLICE needs a row whose Release cell contains `·`. `docs/roadmap.md:68` (PX2) has `PR: — · not yet released`.
     - `git archive` must also target the repository root, not the test's `cwd`.
   - **Fix:**
     - Tag `v` plus the fixture's pyproject version, and use VERSION = the next patch.
     - Use SLICE `PX2`.
     - Build with `git -C <repo-root> archive HEAD`.

4. **Minor. The row 4 expected output cannot be seen unless the test shows stdout (Mutations row 4).**
   - **Evidence:** "stdout lists exactly that mutated file" can only be observed if the four-record success test's failure message includes stdout. A plain `assertEqual(rc, 0)` hides it.
   - **Fix:** Have the success test assert `(returncode, stdout)` as one tuple, so the unittest failure shows the listed file.

## Revision 2.4 targeted re-review (2026-09-30 13:40-13:43 WIB, copy `pr-px2-6`): OK

OK

I reviewed revision 2.4 in `pr-px2-6` without changing anything. I ran no tests and no literal dry run, because plan mode blocks execution. Evidence comes from the 2.3→2.4 diff, plan lines 55-56, 114, 116, 120, 161 and 165, the last row of `docs/decisions.md`, and the dry-run review.

**My revision 2.3 findings**
- **1 (major, `uv lock --check` not proven to run): resolved.**
  - Line 114 adds an offline test: a fake `uv` goes first on `PATH` and exits 1 with a marker line, while the packaging gate passes. The test asserts exit 1, the marker in the output, and changed content kept with no rollback.
  - Row 4 at line 161 adds the mutation "drop `uv lock --check`", which fails that test.
  - The counts add up: Task 4 has 21 tests, so 588 + 21 = 609 and 609 + 13 = 622. Dry-run counts are 560 + 21 = 581 and 578 + 21 = 599.
  - Lines 64, 146, 169 and 134 now say 622. The only old counts left are in the history lines (33, 51), which is expected.
- **2 (minor, rerun-after-gate-failure had no expected result): resolved.**
  - While the gate still fails, the rerun must exit 1 and print the gate output. After the cause is fixed, it must print `no change` and exit 0.
  - Exit 1 rules out the wrong behaviour I described (printing `no change` with exit 0).
  - The general sentence already covers "without changing date only if both pass".
- **3 (minor, first-real-release fixture leaves tag and SLICE open): still open, unchanged.**
  - Line 116 still says a `vX.Y.Z` tag. It does not tie the tag to the fixture's pyproject version (`v0.17.2`), does not name SLICE `PX2`, and does not say `git -C <repo-root> archive`.
  - This is still not blocking, but the developer can pick a tag that trips S1.
- **4 (minor, row 4 stdout not visible in the test failure): still open, unchanged.** Row 4 still expects stdout to list exactly the mutated file, but the plan does not require the success test to assert `(returncode, stdout)` as one tuple.

**Scope check:** the diff has 21 changed lines. They cover the header, history items 37-38, Task 4 (test count, fake-`uv` test, rerun expectations, focused gate and full-suite count), row 4, and the count lines. Nothing else in the spec's scope, Tasks 1-3, 5 or 6, or the frozen-item gate changed.

**New findings**

1. **Minor. The fake `uv` proves that some `uv` command runs, not that `uv lock --check` runs (line 114).**
   - **Evidence:** the fake exits 1 on any call. A `release.sh` that runs, say, `uv --version` or `uv lock` (which rewrites the lock file instead of checking it) would still produce the marker and pass. U1 requires the check form specifically.
   - **Fix:**
     - Have the fake `uv` write its arguments to a file in the fixture.
     - Assert that the arguments are exactly `lock --check`.
     - Optionally add a row 4 mutation, "replace `uv lock --check` with `uv lock`", that fails on that assertion.

## Revision 2.5 targeted review (claude-opus-5-5, 2026-09-30 15:2x WIB)

blocking: Task 6 puts context measurement in `anjir.py`, but `protocol.gate` in `anjirlib/core` needs it. That module cannot import the facade.

1. **blocking — layering and feasibility.** Location: Task 6, the paragraphs "In `anjir.py`, add … a helper" and "In `anjirlib/core/protocol.py:gate` … At 60% or more, add the specified PM refusal".
   - Evidence: the helper that finds the transcript, applies the three-field sum and the sidechain filter, and holds the model-window table lives in `anjir.py`. `protocol.gate` has to call it.
   - No module under `anjirlib/` imports `anjir`. A search for `import anjir` / `from anjir import` in `anjirlib` finds nothing.
   - `protocol.py:1-10` says `anjir.py` is only the compatibility facade that re-exports it, and that its collaborators come from `anjirlib.core.*` at call time. The CLI calls `gate(conn, os.getcwd(), adapters=ADAPTERS)` (`anjir.py:1136`) and does not pass a measurement function in.
   - The plan never says how `gate` gets the percentage. A developer would add a reverse import, which creates a cycle, or copy the logic, which splits the formula into two places.
   - Fix: put the measurement helper in `anjirlib/core`, either in `protocol.py` or a new module listed in **Files**. `anjir.py` then imports it for `context`, and `gate` calls it directly. Say where `CLAUDE_HOME` is read: `os.environ` or the `env` parameter. `TestGate` passes an `env` dict without `CLAUDE_HOME`, and `Base` sets `CLAUDE_HOME` to its own temp directory (`tests/support.py:212-216`).

2. **major — the mutation rows point at the wrong file.** Location: Mutations table, first Task 6 row.
   - Evidence: the row says "In `anjir.py`, change the PM refusal threshold … remove the caller-name `pm` condition".
   - Task 6 itself puts the 60% threshold and the `sessions.name == "pm"` check in `protocol.py:gate`. As written, the literal dry run cannot apply these two mutations.
   - Fix: point the threshold and caller-name mutations at `protocol.py`. Point the formula and sidechain mutations at whatever file item 1 settles on.

3. **major — the PM-only and three-term mutations may not be caught.** Location: the Task 6 mutation row; `test_pm_refresh_rule_only_measures_named_claude_pm`; `test_context_uses_three_usage_fields`.
   - Evidence: no fixture in the plan says what percentage the non-PM caller has. If that caller is below 60% and the name check is removed, the `[seats.pm]` check alone still refuses nobody. The mutation survives.
   - Spec §4 wants a mutation for each of the three terms. The plan says "omit one … term" and gives no fixture values, so a zero field would let one of those mutations pass.
   - Fix: pin the non-PM Claude gate caller at 60% or more with `[seats.pm]` present, and assert rc 0 with no new line. Write three separate term mutations. Give the formula fixture a non-zero input, cache-read and cache-creation value.

4. **major — the transcript fixtures are not in Files.** Location: Task 6 **Files**.
   - Evidence: `tests/fixtures/` does not exist yet. Task 6 needs several JSONL fixtures under `tests/fixtures/claude-home/projects/...`:
     - the canonical 62% PM transcript;
     - a non-PM success transcript;
     - 59% and 60% transcripts;
     - a sidechain transcript, a missing-fields transcript and an unsupported-model transcript;
     - a dotted-cwd transcript;
     - a successor transcript.
   - Task 5 does list its fixture (`tests/fixtures/zai-quota-null-and-missing.json`). Task 6 lists none, so the one-task brief does not cover files the developer must create.
   - Fix: add the fixture tree to **Files**. Give each transcript its native ID, recorded cwd and token values.

5. **major — `test_pm_context_60_percent_refuses_in_each_hook_context` has no defined method.** Location: the Task 6 test list.
   - Evidence: `gate()` takes no hook argument (`protocol.py:238`), and the spec says the gate cannot tell hooks apart. The plan does not say whether the test runs the four installed hooks in a temporary git repo (compare `test_install_hooks`) or just repeats a function call.
   - The CLI turns `rc==1` into exit 10 and writes lines to stderr (`anjir.py:1139-1143`). The spec example says "stdout includes … exit 1", so a hook-level test would contradict it.
   - Fix: say how this test works. Say which result the gate tests assert: `gate()` rc 1 and its lines, or CLI exit 10 on stderr. Note the difference from the spec example.

6. **minor — one BA plan input has no test.** Location: the Task 6 gate paragraph.
   - Evidence: the plan puts the name check before `load_roster()` so the roster line reaches only the caller named `pm` (decision row "PX2 spec approved at revision 3.6", input 1).
   - No listed test uses an invalid roster with a non-PM, Codex or unregistered caller and asserts that the roster line is absent. The unavailable-context line has the same gap for those callers.
   - Fix: extend `test_pm_refresh_rule_only_measures_named_claude_pm` to cover these callers with an invalid roster and with unavailable context.

7. **minor — the missing-roster test does not pin 60%.** Location: `test_missing_roster_named_pm_is_not_refused`.
   - Evidence: only the mutation row says "at 60% or more". The test description does not. If the test uses the 59% fixture, the `[seats.pm]` drop mutation is not caught.
   - Fix: state 60% or more in the test text, and do the same for the invalid-roster test.

8. **minor — the fixture DB seam is ambiguous.** Location: the "common fixture" paragraph.
   - Evidence: `VBase`/`Base` already open `self.conn` on a `TemporaryDirectory` database and set `ANJIR_DB` to it (`tests/support.py:201-219`). The plan sets `ANJIR_DB` to a second `state.db` under `.devrun/px2`. The roster then comes from that second directory while the session rows are in `self.conn`.
   - Fix: write `roster.toml` beside `self.db` for `TestGate`, or say that the `pm` rows go into the connection passed to `gate`.

Checked and consistent:
- Test counts: 11 + 9 = 20; 622 + 20 = 642; the dry-run count 599 + 20 = 619.
- Task 7 renumbering, its §2.11 checks and its mutation rows; the final gate at 642.
- Post-merge roster pointers match spec §2.
- The handover rename path the lift test relies on is real: `handover.py:414-417` renames the former holder's row.
- No other part of the plan changed outside the diff.

## Revision 2.8 re-review (claude-opus-5-5, 2026-09-30 16:0x WIB)

blocking: Plan 2.8 does not carry BA note 6 (exception placement). As written, an exception inside the PM rule can drop a block refusal that `protocol.gate` already returned, which breaks existing behaviour.

**Status of the 2.5 findings**
1. Resolved. The helper and the rule are in the new `anjirlib/core/context.py`. `protocol.py` has zero diff, and `anjir.py:1136` stays the only production caller of `gate`. `CLAUDE_HOME` is read from the `env` mapping, and the roster comes from `ANJIR_DB`. Both match `tests/support.py:209-217` and `roster.py:20-21`.
2. Resolved. Every Task 6 mutation row now names `context.py`.
3. Resolved.
   - The non-PM fixture `600000,1,1` gives 60%, which is at or above 50, with `[seats.pm]` present.
   - The formula fixture `7,11,13` has no zero term, and each omitted term is its own mutation.
   - Boundary arithmetic checks out: 490000 gives 49%, 500000 gives 50%, and 624466 gives 62%.
4. Resolved. The fixture tree is in **Files** with native ID, cwd and usage values for each transcript.
5. Resolved. The direct rule asserts `(1, lines)`, and one CLI test asserts stderr and exit 10. This matches spec 3.9.
6. Resolved. Invalid-roster and unavailable-context controls now cover the non-PM, Codex and unregistered callers.
7. Resolved. Both roster tests pin the caller at 50% or more. The `[seats.pm]` drop mutation is caught by the missing-roster test.
8. Resolved. The roster is written beside `self.db`, and no second database is created.

Counts are consistent: 11 + 9 + 1 = 21; 622 + 21 = 643; the dry-run count is 599 + 21 = 620.

**New findings**

1. **blocking — BA note 6 not carried, and malformed-transcript handling undefined.**
   - Location: Task 6, the `gate` dispatch paragraph and the sentence "Keep the CLI's existing error/exit handling".
   - Evidence:
     - `anjir.py:1130-1138` has one `try` around connect and `gate`. `except Exception` prints `could not check ... not gating` and returns 0.
     - The plan says to keep this handling and does not say where the `pm_refresh_gate` call goes. The literal reading puts it in the same `try`. The 2.5 dry run also placed the rule inside the gate path.
     - Nothing in the plan maps a malformed transcript to "unavailable". Examples: a partial or non-JSON line (`JSONDecodeError`), a non-dict `message` or `usage`, non-int token values (`TypeError`), or a read error (`OSError`/`UnicodeDecodeError`).
     - Result: a `pm` session with an open verdict block and one bad transcript line gets exit 0. The B2b block refusal is lost. BA 3.9 note 6 flagged exactly this as a plan input.
   - Fix, in two parts:
     - (a) Keep `protocol.gate`'s `(rc, lines)` from the existing `try`. Call `pm_refresh_gate` in its own `try`. On an unexpected exception there, emit the spec's context-unavailable line and keep `protocol.gate`'s rc.
     - (b) State that `context.py` treats unreadable, undecodable or wrongly typed transcript content as `unavailable (<reason>)`. That gives exit 2 for `context` and the fail-open line for the rule.
     - Add one CLI test: an open block for the `pm` caller plus a malformed transcript. Assert exit 10, the block lines and the context-unavailable line on stderr. Test count becomes 22 and the downstream counts move with it, unless the new case goes into `test_gate_pm_context_refusal_exits_ten_on_stderr`.

2. **minor — BA note 5 is stated but not tested.**
   - Location: the Task 6 CLI test.
   - Evidence: "Combine their lines in order" fixes the output, but no test has both `protocol.gate` and the PM rule refusing.
   - Fix: extend the CLI test with an open block plus PM at 50% or more. Assert the block lines come first, then the PM refusal, all on stderr, exit 10.

3. **minor — the fixture model and record shape are not stated.**
   - Location: Task 6, the fixture list.
   - Evidence:
     - Usage values are given, but `message.model` is not. Every fixture except `unsupported-model` needs `claude-opus-5-5`, and `unsupported-model` needs some other named value.
     - The assistant-record marker (`type: "assistant"`) and `isSidechain` placement are also unstated.
   - Fix: give the model for each fixture and one literal JSONL line template.

4. **minor — relative `CLAUDE_HOME`.**
   - Location: the Task 6 fixture paragraph.
   - Evidence:
     - `tests/fixtures/claude-home` resolves against the process cwd.
     - The CLI and `context` tests read `os.environ`, where `Base` sets `CLAUDE_HOME` to a temp dir (`support.py:211-212`). The plan names only the `env` mapping for `pm_refresh_gate`.
   - Fix: build the path from `os.path.dirname(__file__)`. Patch `os.environ["CLAUDE_HOME"]` for the CLI-level tests.

5. **minor — stale header and criteria.**
   - Location: plan line 1 and Task 6 **Criteria**.
   - Evidence:
     - Line 1 reads `revision 2.7`, but the change log includes 2.8.
     - Task 6 Criteria do not cite the decision rows **pm refresh thresholds lowered** or **PX2 design review on Task 6 placement**. Those rows set the 50% threshold and the placement.
   - Fix: bump the header to 2.8 and add both rows to Criteria.

I found no other defects in the changed parts. Checks performed:
- Rendering: the refusal gets the `anjir gate:` prefix, and the fail-open lines already have it.
- Imports: the `MOVED_NAME_OWNERS` guard covers only inventory names. No scanner lists `anjirlib/core` modules, and `context.py` importing `roster`/`sessions` adds no back-edge.
- Scope: Task 7's §2.11 and the 40% wording match spec §4. The live-roster pointers after merge match the new rows.

I wrote no files.

## Revision 2.9 re-review (claude-opus-5-5, 2026-09-30 16:1x WIB)

Review done: 2.8 findings 1–5 are all resolved, and I found one new minor. The verdict follows.

OK

**Status of the 2.8 findings**
1. Resolved. `protocol.gate`'s `(rc, lines)` stays inside the existing connect/gate `try`. `pm_refresh_gate` now runs in its own `try`, and an unexpected exception gives `(0, [context-unavailable line])` while keeping the protocol rc. `context.py` maps unreadable, undecodable, malformed or wrongly typed content to `unavailable (<reason>)`. The new CLI test `test_gate_open_block_and_malformed_pm_context_keeps_block_refusal` asserts exit 10, the block lines, then the spec line (`docs/specs/...:148`) on stderr. This matches `anjir.py:1123-1143`: if connect or `gate` fails, the code still returns 0 early, so the PM rule never runs without a connection.
2. Resolved. `test_gate_pm_context_refusal_exits_ten_on_stderr` now has both an open block and PM at 50% or more, with block lines before the PM refusal, stderr only, exit 10.
3. Resolved. Each fixture now names `message.model` (`claude-opus-5-5`, and `claude-sonnet-4-5` for `unsupported-model`). The plan gives a literal JSONL template with top-level `type` and `isSidechain`.
4. Resolved. `CLAUDE_HOME` is built from `os.path.dirname(__file__)`, and the CLI tests patch `os.environ["CLAUDE_HOME"]`.
5. Resolved. The header reads 2.9, and Task 6 Criteria cite **pm refresh thresholds lowered** and **PX2 design review on Task 6 placement**.

**Counts:** 622 + 22 = 644, which appears in the baseline, Task 6, Task 7 and the final gate. The dry run is 599 + 22 = 621. `Ran 21` and `Ran 609` at plan lines 142 and 148 belong to Task 4 and are correct. No stale 643 or 620 remains.

**Scope of change:** comparing `pr-px2-8` with `pr-px2-9`, only the plan and `docs/decisions.md` differ, apart from `.remember/` noise. Product code and tests are unchanged. The plan has 13 changed line pairs, and all of them are in the supplied diff. Dropping "Keep the CLI's existing error/exit handling" from the `context` paragraph is harmless, because spec §3.5 already fixes exit 2 for unavailable.

**New findings**
1. **minor: the malformed-transcript mapping in `context.py` has no test that can fail.**
   - Location: Task 6, the malformed-transcript sentence and `test_gate_open_block_and_malformed_pm_context_keeps_block_refusal`.
   - Evidence:
     - The only malformed-fixture test goes through `anjir gate`.
     - There, the new `anjir.py` exception fallback prints the same context-unavailable line.
     - So if `context.py` let `JSONDecodeError` or `TypeError` propagate, the test would still pass.
     - `anjir context` on a malformed transcript would then not print `context: unavailable (...)` with exit 2, which breaks spec §3.5 line 136. No test covers that path.
     - The fixture line is described only as "one deliberately malformed JSONL line", not given literally.
   - Fix:
     - Give the malformed line literally, for example a truncated `{"type":"assistant"`.
     - Add a `malformed-pm` case to `test_context_unavailable_exits_two` asserting `context: unavailable (` and exit 2. It can go into the existing test, so the count stays 22 and 644.

I wrote no files.
