# Fix 1 — finding 5 (minor): an unavailable P3 prerequisite is `not_evaluated`

Finding: `docs/evidence/pf/cr-2-sol.md` finding 5; accepted as written in `docs/evidence/pf/cr-2-pm-answers.md`.

## Cause

`anjirlib/core/seat_recorder.py::evaluate` set the P3 dependency flag only in `elif not input_reasons`. With a
missing, repeated or malformed `--head`, an input reason already existed, so `dependent` stayed false and P3 was
recorded as `pass` without ever performing HEAD/stored-root binding — a durable payload that falsely claimed a
completed check (contrary to R2/R3). Input failure still prevented the spawn, so this was an accounting defect.

## Fix

`anjirlib/core/seat_recorder.py:301-322` — the `else` branch now sets `dependent = True` unconditionally when the
brief snapshot or a valid HEAD is unavailable, regardless of whether the input check already failed. The state
rule is unchanged: independent handoff reasons still make P3 `fail`; otherwise an unavailable prerequisite is
`not_evaluated`, never `pass`.

## Tests added (red first)

`tests/test_pf_recorder.py::PFRecorderWiredTest.test_pf_refusal_is_durable_no_spawn`:

- new subTest `an absent, repeated or malformed HEAD marks P3 not_evaluated (cr-2 finding 5)`: for absent,
  repeated, too-short, non-hexadecimal, too-long and empty-token HEAD, asserts exit 2, `input` `fail`,
  `P3` `not_evaluated`, a refusal row and no spawn.
- new subTest `an independently evaluable handoff failure still fails P3 with a bad HEAD`: an unsupported harness
  with an absent HEAD keeps P3 `fail` with the exact `harness not supported` line, proving the fix did not
  flatten real failures into `not_evaluated`.

## Red

`f5-red-recorder.err` — `Ran 6 tests`, `FAILED (failures=6)`; decisive
`AssertionError: 'pass' != 'not_evaluated'` for each of the six HEAD cases.

## Green

`f5-green-recorder.err` — `Ran 6 tests in 11.880s`, `OK`.

## Manual mutations of the new code

| id | subedit | mutant | restored |
| --- | --- | --- | --- |
| `F5-a` | restore the `elif not input_reasons` guard (the original defect) | `rc=1`, `FAILED`, `'pass' != 'not_evaluated'` for absent/repeated/short HEAD (`F5-a-mutant.err`) | `cmp` byte-equal, rerun `Ran 6 tests`, `OK` (`F5-a-rerun.err`) |
| `F5-b` | drop the `not_evaluated` state rule (always `pass` without reasons) | `rc=1`, `FAILED`, the input-refusal state map and every bad-HEAD case (`F5-b-mutant.err`) | `cmp` byte-equal, rerun `Ran 6 tests`, `OK` (`F5-b-rerun.err`) |

Full suite after the fix: `Ran 835 tests in 223.652s`, `OK` (`.devrun/pf/dev/f5-suite.*`).
