# quota-lib fix-3

## Commits

| SHA | Subject |
|---|---|
| `c0761d0` | `fix(quota_lib): validate all machine measurements` |
| `6167f43` | `fix(quota_lib): record current mutation evidence` |

## Required changes

5. **done as written.** `claude_rows()` now omits only absent window keys; every present Claude machine window passes `required_measurement()`. A malformed measurement fails only its configured account with `unknown`/`reason=parse`; zero remains measured. `tests/test_capacity_machine.py:RequiredMeasurementDefaultWiringCase` exercises both accounts via `default_fetchers()` for missing, null, both booleans, text, NaN, infinity, and zero.
6. **done as written.** `codex_machine_rows()` applies the same gate to each present API window, which invokes the established rollout fallback. `codex_rollout_machine()` now independently parses and validates the machine path rather than calling frozen human `parse_codex`/`codex_rows`; a malformed rollout is skipped and, when no valid rollout remains, produces `unknown reason=parse`. The same default-wiring tests exercise both API windows and a synthetic JSONL rollout fallback, including zero.
7. **done with a recorded blocking disposition.** A fresh TMPDIR copy ran mutmut 3.8.0 with `source_paths=scripts/quota_lib.py`, `tests_dir=tests/test_quota_lib.py`, and `also_copy=scripts/`. Raw `--all true` and non-killed outputs, run output, M3-M7 applications, byte restore evidence, and a row for every non-killed ID are committed in `docs/evidence/quota-lib/mutation/`. The old blanket render-path kill claim was removed from `mutation/REPORT.md` and `fix-2-terra.md`.

### TDD evidence

- Red: `docs/evidence/quota-lib/fix-3/required-5-6-red.stderr` — 15 failures, including the decisive pre-fix Claude present-missing/bool cases and ChatGPT rollout/API cases.
- Green: `required-5-6-green.stderr` — 3 tests OK; `required-5-6-full-green.stderr` — 256 tests OK.
- The eleven frozen `tests/test_capacity.py` were not changed (`git diff -- tests/test_capacity.py` was empty).

## Mutation table

Current mutmut result: 1,345 killed, 156 survived, 2 suspicious, 408 no-tests (1,911 total). Raw status files: `docs/evidence/quota-lib/mutation/mutmut-fix-3-results-{all,non-killed}.txt`.

| Item | Result | Evidence |
|---|---|---|
| M3: return zero for missing required measurement | killed (exit 1) | `mutation/m3-m7-manual.log` |
| M4: judge Claude with account read_at | killed (exit 1) | same |
| M5: read judging clock before final fetch | killed (exit 1) | same |
| M6: accept boolean Claude utilization | killed (exit 1) | same |
| M7: read missing rollout used_percent as zero | killed (exit 1) | same |
| Every mutmut survivor/suspicious ID | recorded individually | `mutation/fix-3-survivor-dispositions.md` |

Each M3-M7 application was restored byte-for-byte; all report SHA-256 `2f3fe0d5f818f41f7240b21487e239cd55a1b72d4f903aa31b498df8556ced39`.

## Suite evidence

| Gate | Result | Files |
|---|---|---|
| Whole suite before, venv Python | exit 0; 1096 tests; OK | `fix-3/whole-before.{stdout,stderr,exit}` |
| Whole suite after, venv Python | exit 0; 1099 tests; OK | `fix-3/whole-after-venv.{stdout,stderr,exit}` |
| Four requested files, `/usr/bin/python3` | exit 0; 291 tests; OK | `fix-3/core-after-system.{stdout,stderr,exit}` |

The after count increases by the three new regression test methods. The system-Python command required `PYTHONPATH=.:tests` so its requested bare module names resolve from the repository root.

## Mistakes

1. The first `/usr/bin/python3` invocation omitted `PYTHONPATH=.:tests`; it failed only to import the requested bare test module names. The committed result files contain the corrected successful invocation.
2. During the required-measurement implementation I briefly amended the first fix commit while its broad focused log still contained rollout compatibility failures. I corrected `codex_rollout_machine`, overwrote that evidence with the 256-test green run, and amended before proceeding.

blocking: 56 current non-killed IDs are explicitly recorded as `blocking/uncovered` in `mutation/fix-3-survivor-dispositions.md`; I cannot truthfully claim the required change-7 individual survivor disposition requirement is complete.
