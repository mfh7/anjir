# Fix 1 — finding 1 (major): P2 exact fit must be lossless

Finding: `docs/evidence/pf/cr-2-sol.md` finding 1; accepted as written in `docs/evidence/pf/cr-2-pm-answers.md`.
The pm answer governs and adds nothing to the finding.

## Cause

`anjirlib/core/preflight.py::_fits` computed the Claude/OpenAI fit as
`Decimal(row["used_pct"]) + estimate.value <= FIT_CEILING`, an addition under the ambient 28-digit `Decimal`
context. R5 places no precision bound on a reader's `used_pct`, so
`95.0000000000000000000000000001 + 0` rounds to `95.000000000000000000000000000` and an over-ceiling reading
was authorized. The Z.ai branch already used `Fraction`; Kenari compared two `Decimal`s (already exact).

## Fix

`anjirlib/core/preflight.py:414-426` — every numeric fit branch now converts to `Fraction` first
(`Fraction(Decimal)` is lossless), so the comparison is exact rational cross-multiplication for the whole
accepted grammar: Claude/OpenAI `used_pct + estimate <= 95`, Kenari `remaining_rp >= estimate`, Z.ai
`100*used + estimate*limit <= 95*limit`. Equality at the ceiling is still allowed. No message, ordering,
grammar or state changed.

## Tests added (red first)

- `tests/test_preflight.py::PreflightTest.test_p2_freshness_and_fit_boundaries`, new subTest
  `long-precision percentages compare losslessly for Claude and OpenAI`: for both Claude and OpenAI, `used_pct`
  of `95.0000000000000000000000000001` fails, `95.0000000000000000000000000000` passes,
  `94.9999999999999999999999999999` passes; and a long-precision estimate boundary
  (`94.99+0.01pct` pass, `94.9900000000000000000000000001+0.01pct` fail,
  `94.9899999999999999999999999999+0.01pct` pass).
- `tests/test_pf_recorder.py::PFRecorderWiredTest.test_pf_refusal_is_durable_no_spawn`, new subTest
  `a long-precision over-ceiling reading refuses with no spawn (cr-2 finding 1)`: the wired recorder with a
  fake contracted reader returns exit 2, the two ordered `P2: estimate 0pct does not fit <lane>/<account>/<window>`
  lines, a durable refusal row, and no harness capture (no spawn) for both Claude and OpenAI; the exact
  `95.000…0` case still authorizes and spawns.

## Red

`f1-red-preflight.err` — `Ran 4 tests`, `FAILED (failures=4)`, decisive line
`AssertionError: 'pass' != 'fail'` at the `long precision` subTest for both lanes.
`f1-red-recorder.err` — `Ran 6 tests`, `FAILED (failures=2)`, decisive line
`AssertionError: 0 != 2 : anjir: seat-run: pf: P4 inactive; manual containment check required` (the over-ceiling
launch spawned and exited 0) for both lanes.

## Green

`f1-green-preflight.err` — `Ran 4 tests in 0.561s`, `OK`.
`f1-green-recorder.err` — `Ran 6 tests in 11.709s`, `OK`.

## Manual mutations of the new code

Each mutant applied alone, focused command `F test_preflight.py`, restored by byte rewrite inside a shell trap,
byte equality proved with `cmp`, then the same command rerun green.

| id | subedit | mutant | restored |
| --- | --- | --- | --- |
| `F1-a` | revert the Claude/OpenAI branch to ambient `Decimal` addition | `rc=1`, `FAILED`, `AssertionError: 'pass' != 'fail'` at `long precision` for both lanes (`F1-a-mutant.err`) | `cmp` byte-equal, sha256 `639001c8…`, rerun `Ran 4 tests`, `OK` (`F1-a-rerun.err`) |
| `F1-b` | turn the ceiling comparison `<=` into `<` (over-refusal) | `rc=1`, `FAILED`, `AssertionError: 'fail' != 'pass'` at `pct fit used=85` and `long precision used=95.000…0` (`F1-b-mutant.err`) | `cmp` byte-equal, rerun `Ran 4 tests`, `OK` (`F1-b-rerun.err`) |

`F1-a.cmd` and `F1-b.cmd` hold the UTC timestamps, mutant sha256, restore result and rerun rc.
