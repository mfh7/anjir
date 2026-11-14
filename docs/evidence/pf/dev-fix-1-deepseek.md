# DONE — PF Fix 1 (all seven findings of the cr-2 code review)

Authority: `docs/evidence/pf/cr-2-sol.md` (head `8f020a1`), dispositions in
`docs/evidence/pf/cr-2-pm-answers.md` (pm answers govern), spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2, plan `docs/plans/2026-10-18-anjir-pf.md` revision 1.
Writable root: this copy (branch `pf`, start HEAD `6022dd8`). TMPDIR unchanged:
`…/scratchpad/dev-pf-fix1-tmp`. No push, no other remote action, no install, no network, no live-session read.
Task 8 / QA was not started.

## Baseline (before any change)

`env -u CLAUDE_CONFIG_DIR /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests < /dev/null`
→ exit 0, **`Ran 835 tests in 221.287s`**, **`OK`** (`final/baseline.*`).

## Commits

| sha | subject |
| --- | --- |
| `b30a620` | `fix(pf): compare quota fit with exact rationals` |
| `6befa92` | `fix(pf): skip the capacity reader on an unresolved basis` |
| `edde7bd` | `fix(pf): resolve the Claude child HOME before either account` |
| `987bb0f` | `test(pf): isolate legacy launch fixtures from the caller config dir` |
| `19446ce` | `fix(pf): record an unavailable P3 prerequisite as not_evaluated` |
| `582328a` | `fix(pf): refuse a failed brief read with an ordered diagnostic` |
| `ab43556` | `test(pf): remove two environment-dependent recorder fixture defects` |
| `ad2c523` | `docs(pf): correct the brief-reason index docstring` |
| `cfbad8c` | `docs(pf): record Fix 1 report and final gate evidence` (this file and `fix-1/final/`) |

This file's own sha cannot be listed inside itself: `git log -1 --format=%h` on this copy names the commit that added this line, and every commit after `ad2c523` is documentation/evidence only.

Each carries its own `docs/evidence/pf/fix-1/` files. Product change is confined to
`anjirlib/core/preflight.py` (+31/−8) and `anjirlib/core/seat_recorder.py` (+36/−13); everything else is tests
and evidence. `git diff --stat 6022dd8..HEAD`: 99 files, +3050/−36 (98 of them evidence files).

## Per finding

### 1 — major: exact fit must be lossless

- **Tests:** `tests/test_preflight.py::PreflightTest.test_p2_freshness_and_fit_boundaries`, subTest
  `long-precision percentages compare losslessly for Claude and OpenAI`;
  `tests/test_pf_recorder.py::PFRecorderWiredTest.test_pf_refusal_is_durable_no_spawn`, subTest
  `a long-precision over-ceiling reading refuses with no spawn (cr-2 finding 1)`.
- **Red:** `AssertionError: 'pass' != 'fail'` (preflight) and `AssertionError: 0 != 2` (recorder spawned).
- **Change:** `anjirlib/core/preflight.py:443-455` — `_fits` compares with `Fraction` on every branch.
- **Green:** `Ran 4 tests … OK`, `Ran 6 tests … OK`.
- **Mutation/restore:** `F1-a` (revert to ambient `Decimal`) → `FAILED`; `F1-b` (`<=`→`<`) → `FAILED`; both
  restored `cmp` byte-equal, reruns `OK`.

### 2 — major: unresolved basis must skip the reader

- **Tests:** `tests/test_pf_recorder.py` subTests `an unresolved basis skips the reader and leaves capacity null
  (cr-2 finding 2)`, `a failed basis-ledger read fails closed and skips the reader (cr-2 finding 2)`,
  `a resolved basis still runs the reader exactly once`; `tests/test_pf_cli.py` subTest
  `the fixture reader marker proves when the reader did and did not run`; fixture reader instrumented in
  `tests/pf_helpers.py:76-82`.
- **Red:** `AssertionError: 1 != 0 : missing basis row ran the reader` (+ incompatible, sentinel, ledger error);
  CLI `AssertionError: True is not false : an unresolved basis never runs the reader`.
- **Change:** `anjirlib/core/seat_recorder.py:188-193` — `or basis_reasons` in the suppression condition.
- **Green:** `Ran 6 tests … OK`, `Ran 1 test … OK`.
- **Mutation/restore:** `F2-a` (drop `basis_reasons`) → `FAILED`; `F2-b` (swallow ledger error) → `FAILED`; both
  restored `cmp` byte-equal, reruns `OK`.

### 3 — major: unresolvable Claude child HOME must fail closed

- **Tests:** `tests/test_preflight.py::test_p2_contract_parser` subTests
  `an unresolvable child HOME fails closed before either account branch`,
  `an unset config directory still needs a resolvable child HOME (account a)` (the corrected contrary assertion at
  the old lines 536-538), `a non-Claude lane never resolves a Claude HOME`;
  `tests/test_pf_recorder.py::test_p2_model_and_child_account_binding` subTest
  `an invalid child HOME fails closed for unset, cleared and default config-dir` (9 wired launches, reader count
  0, no spawn).
- **Red:** `AssertionError: Tuples differ: ('claude', 'a') != (None, None)`; recorder `0 != 2`.
- **Change:** `anjirlib/core/preflight.py:260-267` (new `_child_home`) and `:289-291` (called before either
  branch).
- **Green:** `Ran 4 tests … OK`, `Ran 6 tests … OK`.
- **Mutation/restore:** `F3-a` (HOME check after the `a` branch) → `FAILED`; `F3-b` (accept any non-empty HOME) →
  `FAILED`; both restored `cmp` byte-equal, reruns `OK`.

### 4 — minor: fixtures must not inherit `CLAUDE_CONFIG_DIR`

- **Tests:** `tests/test_seat_runs_process.py::test_s11_spawn_errors` subTest
  `inherited foreign config-dir is isolated` (first-pass finding 2's regression).
- **Red (pre-fix tree, foreign caller value):** `FAIL: test_s11_spawn_errors … AssertionError: 2 != 127 … P2:
  unsupported Claude account directory …/nonexistent-caller-profile` (`f4-repro-process.err`); with the pops
  removed again, the focused module reproduced it (`F4-red.err`) and the isolated probe reproduced it
  (`F4b-probe-mutant.out`: `rc=2 kind=refusal account=None`).
- **Change:** `tests/test_seat_runs_process.py:93-104` (`env()` pops; `seat()` reuses it),
  `tests/test_seat_actor.py:182-193` (`env()` pops).
- **Green:** `test_seat_runs_process.py` `Ran 12 … OK`, `test_seat_actor.py` `Ran 6 … OK` under
  `CLAUDE_CONFIG_DIR=$TMPDIR/nonexistent-caller-profile`.
- **Restore:** the two pops re-removed inside a trap, `cmp` byte-equal, rerun `OK`.

### 5 — minor: unavailable P3 prerequisite is `not_evaluated`

- **Tests:** `tests/test_pf_recorder.py::test_pf_refusal_is_durable_no_spawn` subTests
  `an absent, repeated or malformed HEAD marks P3 not_evaluated (cr-2 finding 5)` (six HEAD cases) and
  `an independently evaluable handoff failure still fails P3 with a bad HEAD`.
- **Red:** `AssertionError: 'pass' != 'not_evaluated'` (×6).
- **Change:** `anjirlib/core/seat_recorder.py:314-315` — `dependent = True` in the `else` branch.
- **Green:** `Ran 6 tests … OK`.
- **Mutation/restore:** `F5-a` (restore `elif not input_reasons`) → `FAILED`; `F5-b` (drop the state rule) →
  `FAILED`; both restored `cmp` byte-equal, reruns `OK`.

### 6 — minor: brief read failure needs an ordered diagnostic

- **Tests:** `tests/test_pf_recorder.py::test_pf_refusal_is_durable_no_spawn` subTests
  `an actual brief-read failure is an ordered input refusal (cr-2 finding 6)` (the file is deleted after
  validation, a real read failure) and
  `a read error is escaped to one line and ordered before later input reasons`.
- **Red:** `AssertionError: 0 != 1 : []` (empty stderr) and the ordered-list mismatch.
- **Change:** `anjirlib/core/seat_recorder.py:99-106` (`_brief_reason_index`) and `:270-282` (read failure →
  escaped `input: --brief … cannot be read: …` reason at the brief position, before the input check is built).
- **Green:** `Ran 6 tests … OK`.
- **Mutation/restore:** `F6-a` (discard the error again) → `FAILED`; `F6-b` (append after the later reasons) →
  `FAILED`; both restored `cmp` byte-equal, reruns `OK`.

### 7 — minor: the two red post-restore reruns

- **Cause (measured):** two environment-dependent defects in the recorder verifier at `6022dd8`, not a
  restoration defect. (a) `test_p3_owned_stdin_and_prompt` picked the harness form with `if "pi" in harness`
  (the absolute fixture path), so a `TMPDIR` containing `pi` sent Codex through Pi's argv; the next two subTests
  then failed on the leaked `codex` reader stub — exactly the recorded three failures. (b) the handler case
  hard-coded all three signals although the recorder skips an already-ignored one.
- **Reproduction on the reviewed tree:** `f7/repro.err` → `FAILED (failures=3)` with
  `P3: unsupported harness argv: codex needs exec first` then two `P2: unreadable capacity`; ignored signals
  alone → `f7/f7-sigint-ignored.err`.
- **Change:** `tests/test_pf_recorder.py:1511-1514` (explicit argv per harness) and
  `:1371-1373,1393-1400` (expected set from `getsignal`).
- **Post-restore evidence for both rows:** `M28-a` mutant `2 != 127` → restored `cmp` byte-equal → rerun
  `Ran 12 … OK`; `M29-b` mutant `one served connection, not 2` → restored `cmp` byte-equal → rerun
  `Ran 6 … OK` (`f7/M28-a*`, `f7/M29-b*`).
- **Fixed tree under the same hostile conditions:** `f7/fixed.err` `Ran 6 … OK`; three `pi`-named TMPDIRs `OK`;
  the row's three focused commands `OK`.
- The original failure is preserved in `finding-7.md`; the historical report's unqualified all-green claim is
  qualified there, not rewritten.

## Final checks

- `env -u CLAUDE_CONFIG_DIR … discover -s tests` → **`Ran 835 tests in 222.689s`**, **`OK`**
  (`final/final-suite-unset-2.*`).
- `env CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg" … discover -s tests` (no `env -u`; an existing empty directory) →
  **`Ran 835 tests in 222.829s`**, **`OK`** (`final/final-suite-cfgdir-2.*`). The same run also passed earlier at
  `224.378s` (`f4-suite-with-cfgdir.err`).
- **Count: 835, unchanged.** No new unittest *method* was added — every new case is a `subTest` inside an
  existing verifier, so the method count is identical. `git diff 6022dd8..HEAD -- tests/` adds 22 `subTest`
  cases across 21 named subTests plus two nested matrices, and removes none. Discovery IDs at `6022dd8` and at
  HEAD are byte-identical, 835 lines each (`final/discovery-6022.txt`, `final/discovery-head.txt`,
  `diff` → no output).
  New subTest names: *the fixture reader marker proves when the reader did and did not run*;
  *a long-precision over-ceiling reading refuses with no spawn (cr-2 finding 1)* (+ nested `over-ceiling`);
  *an actual brief-read failure is an ordered input refusal (cr-2 finding 6)*;
  *a read error is escaped to one line and ordered before later input reasons*;
  *an absent, repeated or malformed HEAD marks P3 not_evaluated (cr-2 finding 5)* (+ nested `bad HEAD`);
  *an independently evaluable handoff failure still fails P3 with a bad HEAD*;
  *an unresolved basis skips the reader and leaves capacity null (cr-2 finding 2)* (+ nested `basis`);
  *a failed basis-ledger read fails closed and skips the reader (cr-2 finding 2)*;
  *a resolved basis still runs the reader exactly once*;
  *an invalid child HOME fails closed for unset, cleared and default config-dir* (+ nested `invalid HOME`);
  *an unresolvable child HOME fails closed before either account branch* (+ nested `invalid HOME`);
  *an unset config directory still needs a resolvable child HOME (account a)*;
  *a non-Claude lane never resolves a Claude HOME* (+ nested `non-Claude lane`);
  *long-precision percentages compare losslessly for Claude and OpenAI* (+ nested `long precision`,
  `long precision estimate`); *inherited foreign config-dir is isolated*.
- **Traceability (plan line 57):** `/Users/user/.anjir/venv/bin/python -B scripts/traceability.py
  docs/specs/2026-10-18-anjir-pf-design.md docs/plans/2026-10-18-anjir-pf.md < /dev/null` → exit **0**,
  `OK: 10 requirements, 20 criteria, 9 tasks` (`final/final-traceability-3.*`).
- `git diff --check 6022dd8.. < /dev/null` → exit **0**, no output (`final/final-diffcheck-3.cmd`).

## Writes outside the copy and TMPDIR

**None.** Every command ran with `< /dev/null` and a wall-clock bound, and every scratch file, redirect and
generated tree is under `$TMPDIR` (`run.sh`, `mutate.sh`, probes, `tree6022/`, `empty-cfg/`, `probe-*/`,
`pycache-moved/`) or under this copy's git-ignored `.devrun/pf/`. Checks run:

- every helper script's redirect targets were grepped; all resolve to `$TMPDIR` or `.devrun/pf/`;
- `find /private/tmp -maxdepth 1 -newer $TMPDIR/run.sh` lists only `/private/tmp` itself,
  `/private/tmp/claude-501` (this run's own parent scratchpad) and four pre-existing entries owned by other
  processes (`px8-d8`, `cc-socks`, two `zeb_def_ipc_*` sockets, all older/newer by other writers' clocks and
  none created by this run);
- the two `__pycache__` directories my `py_compile` check created inside the copy were moved out to
  `$TMPDIR/pycache-moved/`; the remaining `anjirlib/__pycache__` and `anjirlib/cli/__pycache__` date from the
  baseline suite run and are git-ignored.

## Mistakes I made in this run

1. I first asserted that an independent P1 failure means "no capacity call" and changed the CLI fixture reader
   to prove invocation — that assertion was wrong (R2 suppresses capacity only for an unresolved
   model/account/estimate/basis, so P1's directory failure correctly still evaluates P2). I corrected the
   subTest to assert the reader *did* run.
2. My first finding-2 recorder test leaked rows between cases (a sentinel-conflict case saw the previous case's
   same-model row). Fixed by resetting the ledger per case before asserting.
3. My first finding-6 test deleted the fixture brief inside the mock and then failed before restoring it,
   cascading into nine unrelated failures. Fixed by restoring in a `finally`.
4. My first finding-3 assertion expected the refused environment to be untouched, but R2 normalizes an empty
   explicit config-dir before either branch; I corrected the expectation rather than the product.
5. My first `_brief_reason_index` docstring described the insertion point inaccurately; corrected in `ad2c523`.
6. Two probe attempts on the finding-7 reproduction failed for my own reasons (`unittest.main(exit=False)`
   masking the exit code, then `loadTestsFromName` on a non-module). Both are in
   `$TMPDIR/f7-probe-order.py`/`probe_f4.py` history; the final probe uses `loadTestsFromTestCase` and reports
   the real exit code.
7. I twice ran `env HOME= -u CLAUDE_CONFIG_DIR …`, which is not valid `env` syntax (exit 127) and proved
   nothing; the meaningful cases were rerun correctly.

OK
