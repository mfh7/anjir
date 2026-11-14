# Fix 1 — finding 6 (minor): a brief read failure is an ordered input refusal with a diagnostic

Finding: `docs/evidence/pf/cr-2-sol.md` finding 6; accepted as written in `docs/evidence/pf/cr-2-pm-answers.md`.

## Cause

`anjirlib/core/seat_recorder.py::evaluate` caught `OSError` from `preflight.read_brief` and discarded it, leaving
the input check at `pass` and the brief `None`. `_authorize` then recorded a refusal whose only failing checks
were dependent `not_evaluated` entries, so the refusal had **no** message: stderr empty, no verdict reason, and a
log with nothing in it. R3 requires an actionable first refusal message, persisted identically in stderr, log and
verdict line. The spawn was correctly prevented, so this was a diagnostics defect.

## Fix

`anjirlib/core/seat_recorder.py:274-292` — the read attempt now happens before the `input` check is built and a
failed read appends `input: --brief <value> cannot be read: <read error>` (both parts escaped with
`one_line`) to the ordered input reasons at the brief position. `_brief_reason_index` (`:97-106`) places it before
the head/estimate/basis reasons, keeping R2's brief → head → estimate → basis order. `brief_path` is cleared, so
the handoff and P1/P3 see no snapshot and stay `not_evaluated` as before. The message flows through the existing
`refusal_messages` → log/stderr/`verdict_line` path unchanged.

## Tests added (red first)

`tests/test_pf_recorder.py::PFRecorderWiredTest.test_pf_refusal_is_durable_no_spawn`:

- new subTest `an actual brief-read failure is an ordered input refusal (cr-2 finding 6)`: the fixture deletes the
  brief after validation (a real read failure), then asserts exit 2, exactly one `anjir: seat-run: pf: input:
  --brief … cannot be read: … No such file or directory` line, `verdict_line` equal to that message (≤200), the
  refusal log byte-equal to stderr, states `input fail / P1 not_evaluated / P2 pass / P3 not_evaluated / P4
  inactive`, code `input`, and no spawn. The brief is restored in a `finally`.
- new subTest `a read error is escaped to one line and ordered before later input reasons`: a
  `PermissionError("brief read denied\nsecond line")` yields three exact lines — the escaped read failure first,
  then `--head is required`, then the estimate error — with the same log/verdict-line persistence and P3
  `not_evaluated`.

## Red

`f6-red-recorder.err` — `Ran 6 tests`, `FAILED (failures=2)`; decisive
`AssertionError: 0 != 1 : []` (empty stderr for the read failure) and the ordered-list mismatch
`['… --head is required', '… estimate bogus …'] != ['… --brief … cannot be read: brief read denied\nsecond
line', …]`.

## Green

`f6-green-recorder.err` — `Ran 6 tests in 11.567s`, `OK`.

## Manual mutations of the new code

| id | subedit | mutant | restored |
| --- | --- | --- | --- |
| `F6-a` | discard the read error again (`except OSError:` → no reason) | `rc=1`, `FAILED`, `0 != 1 : []` and the ordered-list mismatch (`F6-a-mutant.err`) | `cmp` byte-equal, rerun `Ran 6 tests`, `OK` (`F6-a-rerun.err`) |
| `F6-b` | append the read reason after the other input reasons | `rc=1`, `FAILED`, ordered-list mismatch (`F6-b-mutant.err`) | `cmp` byte-equal, rerun `Ran 6 tests`, `OK` (`F6-b-rerun.err`) |

Full suite after the fix: `Ran 835 tests in 225.907s`, `OK` (`.devrun/pf/dev/f6-suite.*`).
