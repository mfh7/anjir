# PX2 code review (claude-opus-5-5)

## Round 1 (2026-09-30 16:50 WIB)

blocking: `tests/test_capacity.py` fails on a clean checkout. The full suite was not green in this copy (`Ran 644`, `FAILED (errors=11)`).

1. **blocking** — `tests/test_capacity.py:50`
   - **Evidence:** `setUp` calls `tempfile.mkdtemp(dir=REPO_ROOT/.devrun/px2)` but never creates that parent directory. `.devrun/` is Git-ignored, so a fresh clone or CI does not have it. The first run in the copy gave 10 errors: `FileNotFoundError: ... .devrun/px2/tmp07opcu07`. `test_capacity` runs before `test_containment`, `test_ownership` and `test_release`, which do create the directory. Rerun alone after those created it: `Ran 10`, `OK`. The PM's "Ran 644 OK" depended on a `.devrun/px2` left over from the developer run. Plan Task 2 requires "create the parent in setup".
   - **Fix:** add `os.makedirs(PARENT, exist_ok=True)` before `mkdtemp`, as in `tests/test_ownership.py:34`.

2. **major** — `anjirlib/core/context.py:46-52, 93-98`
   - **Evidence:** plan Task 6 requires "Unreadable, undecodable, malformed, or wrongly typed transcript content maps to `unavailable (<reason>)`". Probes through `context_line`:
     - Invalid UTF-8 raises `UnicodeDecodeError` from `readlines()`. It is a `ValueError`, not an `OSError`, so lines 49-52 miss it.
     - `"input_tokens":"5"` raises `TypeError`.
     - `"model":["x"]` raises `TypeError` (unhashable).
     - `input_tokens: true` is counted as 1.
     - `input_tokens: -5` prints `context: -1%`.
   - `anjir main` catches only `AnjirError`, `OSError` and `sqlite3.Error`, so `anjir context` exits with a traceback and code 1 instead of exit 2. The gate path is still safe because of the broad `except` at `anjir.py:1144`.
   - **Fix:**
     - Catch `ValueError` (or `UnicodeDecodeError`) around the read.
     - Require `model` to be a `str`.
     - Require each token field to be an `int`, not a `bool`, and `>= 0`; otherwise return an unavailable reason.
     - Add one test with an undecodable or wrongly typed fixture.

3. **minor** — `anjirlib/core/context.py:83-85, 112-115`
   - **Evidence:** the caller lookup is copied twice. `anjirlib/core/sessions.py:132` `_caller_row(conn, env)` already does exactly this.
   - **Fix:** call `sessions._caller_row(conn, env)` in both places and delete the local copy.

4. **minor** — `scripts/release.sh:24-29`
   - **Evidence:** `^[0-9]+\.[0-9]+\.[0-9]+$` accepts leading zeros. `0.17.03` passes the step check (`+0` arithmetic reads it as patch 3) and would be written into all four records. The spec requires strict SemVer.
   - **Fix:** reject `(^|\.)0[0-9]`, and add one argument test for it.

5. **minor** — `scripts/release.sh:145`
   - **Evidence:** the roadmap writer cuts the cell at `·` and drops the trailing space. `| PR: — · not yet released |` becomes `| PR: — · 0.18.0|`. The table still renders, but the column layout differs from every other row.
   - **Fix:** use `substr(cell, 1, d + 1) " " v " "`.

6. **minor** — `scripts/ownership.py:131-140`
   - **Evidence:** it catches only `OSError` and `SyntaxError`. A non-UTF-8 source raises `UnicodeDecodeError`, which gives a traceback and exit 1. The spec says unreadable source exits 2 and there is no exit-1 case.
   - **Fix:** catch `(OSError, UnicodeDecodeError)` and `(SyntaxError, ValueError)`.

7. **minor** — `scripts/capacity.sh` (section-list parsing)
   - **Evidence:** `CAPACITY_SECTIONS=,` passes the check for an empty value, loops over zero sections, prints nothing and exits 0. `zai,zai` runs Z.ai twice.
   - **Fix:** exit 2 when the split list is empty. Removing duplicates is optional.

8. **minor (test fragility)** — `tests/test_release.py:481`
   - **Evidence:** `git archive HEAD` needs a Git checkout. In this detached copy, which has no `.git`, it errors with exit 128. That error is the 11th one in the suite result; it is caused by the environment, not a product defect. The plan requires this design.
   - **Fix (optional):** call `skipTest` with a clear reason when `REPO_ROOT` is not a Git work tree, so the failure is not mistaken for a release bug.

**Verified clean:**
- `scripts/containment.sh` is byte-identical to the spec §3.2 literal block.
- `.gitignore` has exactly one `.devrun/` entry.
- `anjirlib/core/protocol.py` and `anjirlib/core/handoffs.py` have no PX2 diff.
- The gate dispatch keeps the original `protocol.gate` fail-open behaviour. Block lines print before PM lines, and any exception from the PM rule fails open.
- The PM rule checks the name `pm` and the roster seat before it measures.
- Each mutation in the Task 6 mutation table breaks a named test, judged from the fixture values:
  - The 49%/50% fixtures catch a threshold change.
  - The non-PM caller at 60% catches removal of the name check.
  - The missing-roster test catches removal of the seat check.
  - The three non-zero token terms each catch an omitted term.
  - The later 100/100/100 sidechain record catches a sidechain mutation.
- The capacity changes keep the live behaviour for the claude, codex and kenari sections. The only live change is Z.ai failures becoming one line.
- The release script quotes all its variables and does no `eval`.
- `scripts/verify_frozen_items.py` was not run: there is no Git baseline in the copy.

**Process note:** I wrote outside the copy by mistake. The suite log went to `/tmp/claude-501/cr-px2-suite.log`, which is still there. A probe directory `/tmp/claude-501/crctx.*` was created and then removed. The test run also created `.devrun/px2/` inside the copy.

## Round 2 (2026-09-30 17:1x WIB)

OK

The round-1 blocker is resolved and all eight findings are fixed. Nothing blocks the merge. Two new minor findings are listed below. I did not write a review file, because this session ran in plan mode (read-only).

**Evidence (my own run in this copy):** `.devrun/px2` did not exist at the start. `python3 -m unittest discover -s tests` gave `Ran 647`, `OK`. I did not run the python3.12 gate or the frozen-items check; for those, only the PM's own report exists. All probe files were created inside the copy and then removed.

## Round-1 findings

1. **Resolved.** `tests/test_capacity.py:50` now creates `.devrun/px2` before `mkdtemp`. The suite passes in a copy that has no `.devrun/px2`.
2. **Resolved (code), test only partly covers it.** Direct checks of `_usage_record` and `_token_count`:
   - A token field that is `"5"`, `True`, `-5`, `5.0` or `null` gives `None`, which maps to unavailable.
   - A model that is missing or not a string gives `transcript unreadable`.
   - The `UnicodeDecodeError` case is caught at read time. The fixture really contains the invalid bytes `ff fe`.
   - See N1 for the test gap.
3. **Resolved.** Both call sites use `sessions._caller_row(conn, env)`. `env` is set to `{}` first, so the function never falls back to `os.environ`.
4. **Resolved.**
   - `0.10.01` and `00.10.1` are rejected; `0.10.1`, `0.10.0` and `1.0.0` pass.
   - The new test uses `0.10.01`, which the old `+0` step check would have accepted. So the test fails if the fix is removed.
5. **Resolved.** The cell becomes `" PR: — · 0.18.0 "`. No test covers it, because `release_cell` strips spaces (`tests/test_release.py:191`). The fix did not ask for a test.
6. **Resolved.** I ran the script on source files with bad content:
   - Source containing byte `\xff` gives `cannot read … utf-8 codec`, exit 2.
   - Source containing a null byte gives `cannot parse … null bytes`, exit 2.
7. **Resolved.** `,` and `,,` (tested) and `' , '` (probed by hand) all exit 2 with `selects no section`. `set --` does not overwrite anything, because the script reads no positional arguments later.
8. **Resolved.** The test calls `skipTest` with a clear reason when `rev-parse --is-inside-work-tree` fails. In this copy it is a Git work tree, so the test ran and passed.

## New findings

**N1 — minor (test coverage)** — `tests/test_context.py:149-162` and `tests/fixtures/claude-home/projects/-work-wrong-types/wrong-types.jsonl`
- **Evidence:** the fixture has `"model":["claude-opus-5-5"]`. `_usage_record` returns `transcript unreadable` at the model check (`context.py:67-69`), so `_token_count` never runs. If the bool, str and negative checks were removed from `_token_count`, the suite would still be green. The test docstring claims it covers "non-int/bool/negative token fields", which is not true.
- **Fix:** add a fixture with a valid string model and `"input_tokens":"5"`, and a second one with `true` or `-5`. Assert exit 2 and `context: unavailable (` for each.

**N2 — minor** — `anjirlib/core/context.py:67-69`
- **Evidence:** the non-string model check returns early on any main-chain usage record, not only the last one. One malformed old record makes the whole transcript unmeasurable, even when later records are valid. The PM gate then fails open for the rest of that session. Before this fix, the same record would have been skipped or overwritten by later records.
- **Fix:** move the model type check to the selected record, in `measure_context` before the `CONTEXT_WINDOWS` lookup.

**Note (no action):** a `null` token field used to count as 0 and now gives unavailable. This matches plan Task 6 ("wrongly typed … maps to unavailable").

## Round 3 recheck of N1-N2 (2026-09-30 17:30 WIB)

OK

N1 and N2 are both resolved, and the fix adds no new defects. I did not change the review file, because this session ran in plan mode (read-only).

**What I checked in this copy myself:**
- **Suite:** `python3 -m unittest discover -s tests` gave `Ran 647 tests`, `OK`.
- **Mutation probes:** I replaced `_token_count` in memory and ran `test_context_wrongly_typed_or_undecodable_is_unavailable` each time.
  - Without the non-int check, a `"5"` field raises `TypeError`, and the test errors.
  - Without the `< 0` check, `-5` gives exit 0, and the test fails.
  - Without the bool check, the test still passes.
- **N2 probe:** I passed a transcript to `_usage_record` in which an old record has `"model":["x"]` and the last record has a valid model. It returned the last record (`claude-opus-5-5`), with no reason string.

**N1 — resolved** (`tests/test_context.py:159-168`)
- The two new fixtures use a valid string model, so the token checks in `_token_count` now run. The `"5"` case and the `-5` case each fail the test if their check is removed.

**N2 — resolved** (`anjirlib/core/context.py:100-102`)
- `_usage_record` no longer checks the model type. `measure_context` now checks only the selected record, before the `CONTEXT_WINDOWS` lookup.
- The existing `wrong-types` fixture still maps to `transcript unreadable` through the new check.

**N3 — minor (test coverage, fix optional)** (`tests/test_context.py:150-153`)
- **Evidence:**
  - No fixture has a boolean token value. My probe shows that removing `isinstance(value, bool)` from `_token_count` leaves the suite green. The N1 fix allowed a choice of `true` or `-5`, and the developer chose `-5`, so this is within what I asked for.
  - The docstring still says `wrong-types` has "non-int/bool/negative token fields". In fact that fixture stops at the model check, before any token check runs.
- **Fix:** add one line to the `wrong-token-types` fixture setup with `"cache_read_input_tokens":true`, or add a third fixture for it. Also correct the docstring so it says which fixture covers which case.

## Round 3 recheck of N3 (2026-09-30 17:5x WIB)

OK

**N3 — resolved** (`tests/test_context.py:176-180`, `tests/fixtures/claude-home/projects/-work-wrong-token-bool/wrong-token-bool.jsonl`)
- **Evidence:** The new fixture has a valid string model and `"cache_read_input_tokens":true`, so it reaches `_token_count` (`anjirlib/core/context.py:79`).
- **Mutation probe:** I patched `_token_count` in memory to drop only the `isinstance(value, bool)` check. The test then fails at line 179 (`AssertionError: 0 != 2`). Without that check, the bool counts as 1 and the command exits 0, so the new assertion catches exactly the check N3 flagged.
- **Docstring:** It now says which fixture covers which case. It also states correctly that `wrong-types` stops at the model check before `_token_count` runs.

**Suite:** I ran the documented command `python3 -m unittest discover -s tests -t tests` myself on this clone: `Ran 647 tests`, `OK`. This matches the PM's evidence.

**New defects in the fix:** none.
