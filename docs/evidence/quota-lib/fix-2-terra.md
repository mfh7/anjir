# quota-lib fix round 2 — developer report

## Commits

| SHA | Subject |
|---|---|
| `9546155` | `fix(quota_lib): require measured Kenari window values` |
| `532b44a` | `fix(quota_lib): judge all machine rows after fetching` |
| `34b4904` | `test(quota_lib): cover required measurement and judging seams` |
| `f6b1641` | `test(quota_lib): align required measurement error contract` |
| `dce4baa` | `docs(quota_lib): correct mutation survivor dispositions` |
| `68ad233` | `test(quota_lib): align missing measurement error contract` |
| `2177db4` | `docs(quota_lib): record fix-2 mutation rerun` |

## Required changes

1. **I1 — done as written.** `required_measurement()` is the shared finite/present gate; Kenari requires both `used_rp` and `remaining_rp`, and `_zai_int()` calls it. Missing/null/bool/text/NaN and a zero Kenari denominator now produce lane parse failure. Legitimate `used_rp=0, remaining_rp=N` remains valid.
   - Red: `.devrun/quota/fix-2/i1-red.stderr` (old code accepted boolean/zero-denominator cases).
   - Green: `.devrun/quota/fix-2/i1-green.stderr` (11 tests, OK).
2. **I2 — done as written.** `machine_lines()` now fetches all selected lanes while preserving acquisition `read_at`, then reads one `judged_at` and renders all rows against it.
   - Red: `.devrun/quota/fix-2/i2-red.stderr` (`CLAUDE_RESET_DURING_B`: A was incorrectly `ok`).
   - Green: `.devrun/quota/fix-2/i2-green.stderr` (9 tests, OK).
3. **Required regression tests — done as written.** Default-fetcher Claude A/B reset crossing, real `capacity.sh --machine` Kenari wrapper cases (`{}`, each individual absent/null/bool/text/NaN measurement, and `0/0`), and later-lane clock crossing are covered.
   - Green: `.devrun/quota/fix-2/change3-green.stderr` (2 tests, OK).
4. **Finding 11 — done as written.** Mutation documents now characterize `checked_epoch` `_5`/`_7` as the `Pacific/Kiritimati` year-10000 boundary, not unconditional equivalences, and say 21 surviving dispositions plus one suspicious manual kill.

## Mutation evidence

The corrected PM selection ran in a fresh TMPDIR copy using mutmut 3.8.0, `source_paths=["scripts/quota_lib.py"]`, test selection `tests/test_quota_lib.py` and `tests/test_capacity_machine.py`, and `also_copy=["scripts/"]`.

| Result | Count |
|---|---:|
| killed | 1326 |
| survived | 102 |
| suspicious | 2 |
| no tests | 408 |
| total | 1838 |

Evidence: `.devrun/quota/fix-2/mutmut-redo.stdout`, `.stderr`, `.exit`, and `mutmut-results-all.stdout`.

The former aggregate render-path kill claim is superseded by the durable fix-3 mutation rerun in `docs/evidence/quota-lib/mutation/`; its raw statuses and per-ID dispositions include the surviving equivalent renderer source-string mutants.

| Manual mutant | Result | Evidence |
|---|---|---|
| M3: helper returns `0` for `None` | killed (9 failures), byte restore equal | `.devrun/quota/fix-2/manual-mutants.stdout` |
| M4: judge Claude with account `read_at` | killed (Claude A incorrectly `ok`), byte restore equal | same |
| M5: read judging clock before final fetch | killed (timing/read-at failures), byte restore equal | same |

## Suite results

All commands used the named empty TMPDIR `HOME` and stdin `/dev/null`.

| Gate | Result | Evidence |
|---|---|---|
| Whole suite before | exit 0; 1091 tests; OK | `baseline.stdout`, `baseline.stderr`, `baseline.exit` |
| Whole suite after, venv Python | exit 0; 1096 tests; OK | `final-suite.stdout`, `final-suite.stderr`, `final-suite.exit` |
| Four core quota files, `/usr/bin/python3` | exit 0; 288 tests; OK | `core-system.stdout`, `core-system.stderr`, `core-system.exit` |

## Mistakes in this run

1. The initial I1 command committed after its test command failed because the shell continued after recording a nonzero status. I fixed the stale test index and amended that commit; the retained I1 green log is clean.
2. Shared-helper wording changed two old exact-message assertions; I corrected those assertions and reran the full suite.
3. My first mutation configurations either selected the PM's erroneous six-file set or caused wrapper subprocess import/warning failures. The final configuration uses the PM-corrected selection and `also_copy=scripts/`.
4. The first manual-mutant invocation missed `PYTHONPATH=tests` and therefore showed import errors; the retained final manual-mutant run uses the correct path and shows mutant-caused failures.

OK
