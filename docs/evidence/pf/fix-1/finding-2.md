# Fix 1 — finding 2 (major): an unresolved basis must skip the capacity reader

Finding: `docs/evidence/pf/cr-2-sol.md` finding 2 (= Terra first-pass finding 1); accepted as written in
`docs/evidence/pf/cr-2-pm-answers.md`.

## Cause

`anjirlib/core/seat_recorder.py::_p2_check` accumulated `basis_reasons` but the suppression condition only tested
`basis is None` (the raw flag being absent/malformed). A basis that resolved to a *rejection* — a missing or
incompatible named row, a `first-of-kind` conflict, or a failed basis-ledger read — therefore still ran the
network-backed reader, violating R2 ("do not run capacity if … basis cannot be resolved") and plan Task 6. The
launch was eventually refused, but the reader was invoked and its metadata recorded.

The verification gap was in the tests: `tests/pf_helpers.py`'s fixture reader ignored `PF_CAPACITY_MARKER`, so the
`assertFalse(os.path.exists(self.marker))` assertions in `tests/test_pf_cli.py` could never prove that no reader
ran (they passed because nothing ever created the marker).

## Fix

`anjirlib/core/seat_recorder.py:169-186` — the reader is skipped on any unresolved/rejected basis:
`if estimate is None or basis is None or basis_reasons or lane is None or account is None:`. All independent
basis and lane/account diagnostics are retained, the state stays `fail` (or `not_evaluated` with no reasons), and
both `capacity_returncode` and `capacity_windows` remain null.

`tests/pf_helpers.py:76-82` — the fixture reader now records its own invocation when the caller sets
`PF_CAPACITY_MARKER` (`: > "$PF_CAPACITY_MARKER"`), so a marker assertion is real invocation evidence.

## Tests added/strengthened (red first)

`tests/test_pf_recorder.py::PFRecorderWiredTest.test_pf_refusal_is_durable_no_spawn`:

- new subTest `an unresolved basis skips the reader and leaves capacity null (cr-2 finding 2)`: for a missing
  basis row, an incompatible basis model and a `first-of-kind` sentinel conflict, asserts exit 2, the exact single
  `P2: …` line, `reader_mock.call_count == 0`, P2 `fail` with code `basis`, null `capacity_returncode` and
  `capacity_windows`, and no child capture.
- new subTest `a failed basis-ledger read fails closed and skips the reader`: `pf_basis_reasons` raising
  `sqlite3.OperationalError` gives the exact `cannot be read` line, `call_count == 0`, null capacity fields, no
  child.
- new subTest `a resolved basis still runs the reader exactly once`: a control proving the fix did not suppress
  the reader when the basis resolves.

`tests/test_pf_cli.py::PFCLITest.test_pf_input_validation_order`, new subTest
`the fixture reader marker proves when the reader did and did not run`: a valid launch creates the marker (and
the child capture); an unresolved basis creates neither and leaves the payload's capacity fields null. The
pre-existing `an overridden earlier guard still cannot bypass a bad TMPDIR` subTest's marker assertion was
corrected: P1's independent directory failure does not suppress P2, so the reader legitimately ran (asserted
`True`, P2 `pass`), and the `capture` assertion still proves no spawn.

## Red

`f2-red-recorder.err` — `Ran 6 tests`, `FAILED (failures=4)`:
`AssertionError: 1 != 0 : missing basis row ran the reader`, `… incompatible basis model ran the reader`,
`… sentinel conflict ran the reader`, and for the ledger error `AssertionError: 1 != 0 : a failed basis read ran
the reader`.
`f2-red-cli.err` — `Ran 1 test`, `FAILED (failures=1)`: `AssertionError: True is not false : an unresolved basis
never runs the reader`.

## Green

`f2-green-recorder.err` — `Ran 6 tests in 10.062s`, `OK`.
`f2-green-cli.err` — `Ran 1 test in 8.462s`, `OK`.

## Manual mutations of the new code

| id | subedit | mutant | restored |
| --- | --- | --- | --- |
| `F2-a` | drop `basis_reasons` from the suppression condition (the original defect) | `rc=1`, `FAILED`, `1 != 0 : missing basis row ran the reader` (+ incompatible, + sentinel) (`F2-a-mutant.err`) | `cmp` byte-equal, rerun `Ran 6 tests`, `OK` (`F2-a-rerun.err`) |
| `F2-b` | swallow the basis-ledger read error (`basis_reasons = []`) | `rc=1`, `FAILED`, `0 != 2` for the ledger-error subTest (`F2-b-mutant.err`) | `cmp` byte-equal, rerun `Ran 6 tests`, `OK` (`F2-b-rerun.err`) |

Full suite after the fix: `Ran 835 tests in 225.094s`, `OK` (`.devrun/pf/dev/f2-suite.*`).
