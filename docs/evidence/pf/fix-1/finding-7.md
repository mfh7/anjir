# Fix 1 — finding 7 (minor): the two failing post-restore reruns, their cause, and corrected evidence

Finding: `docs/evidence/pf/cr-2-sol.md` finding 7; accepted in `docs/evidence/pf/cr-2-pm-answers.md`
("passing post-restore evidence for both rows plus the cause, or a corrected report"). The original failure is
**not** hidden: it is reproduced below on the reviewed tree, and the recorded bytes were already byte-equal.

## What the review found

`manual-mutations-summary.json` rows `M28-a` and `M29-b` (both `anjirlib/core/seat_recorder.py`, both
`restored: true`, `sha_before == sha_after`) had a **restored** recorder rerun with `rc: 1` and
`Ran 6 tests … FAILED (failures=3)`, while `DISPOSITIONS.md` claimed "45/45 restored byte-identically" and an
all-green cycle. A restored control that is red is not a completed green mutation cycle.

## Cause (measured, not inferred)

The two failing reruns are **environment-dependent flakiness in the recorder verifier at `6022dd8`, not a
restoration defect**. Two independent defects in `tests/test_pf_recorder.py`, both present at `6022dd8`:

1. `test_p3_owned_stdin_and_prompt` chose the harness form with `if "pi" in harness`, where `harness` is the
   *absolute fixture path*. When the run's `TMPDIR` contains the substring `pi` (the recorded run used
   `…/scratchpad/dev-pf-6-tmp/…`, and its harness paths were `…/tmp74e3a7ey/fake bin/codex`), Codex was sent
   through Pi's argv and the case failed `P3: unsupported harness argv: codex needs exec first`. The next two
   subTests then failed with `P2: unreadable capacity` because the shared reader stub had been set to
   `codex` by the failed case. That is exactly three failures — the recorded signature.
2. `signal handlers are installed before the start line and restored after` hard-coded all three of
   `seat_recorder._SIGNALS` as installed, but the recorder deliberately skips a signal the caller already
   ignores. A run started as a non-interactive background job (SIGINT/SIGQUIT ignored) therefore failed.

Both are reproducible deterministically on the reviewed tree (`$TMPDIR/f7-repro-6022.sh`):

```text
FAIL: … (case='Pi and Codex receive EOF and exactly one fixed prompt')
AssertionError: 2 != 0 : ('…/pip/tmpf4548ewo/fake bin/codex', 'anjir: seat-run: pf: P3: unsupported harness argv: codex needs exec first\n')
FAIL: … (case="log capture merges the child's stdout and stderr")
AssertionError: 2 != 0 : anjir: seat-run: pf: P2: unreadable capacity
FAIL: … (case='signal handlers are installed before the start line and restored after')
AssertionError: 2 != 0 : anjir: seat-run: pf: P2: unreadable capacity
Ran 6 tests in 9.397s
FAILED (failures=3)
```

(`f7/repro.err`; SIGINT/SIGQUIT ignored plus a `TMPDIR` whose name contains `pi`.) Each defect alone is
sufficient: `f7/f7-sigint-ignored.err` fails only the signal case, and `$TMPDIR/probe-pip` alone fails the
three-case group.

## Fix (test-only, no product change)

`tests/test_pf_recorder.py`:

- `:1511-1514` — the Pi/Codex loop now carries the argv explicitly per harness instead of inferring the form
  from a path substring.
- `:1371-1373, 1393-1400` — the expected install/restore set is derived from `getsignal` at case start
  (`expected = [s for s in _SIGNALS if original[s] is not signal.SIG_IGN]`) instead of assuming all three.

## Post-restore evidence for both rows (this run, on the fixed tree)

Both rows re-applied their exact subedit, ran the named focused command, restored the original bytes and
verified them with `cmp`, then reran the same command green:

| row | mutant | restored | rerun |
| --- | --- | --- | --- |
| `M28-a` (spawn error → refusal), `test_seat_runs_process.py` | `rc=1`, `FAIL: test_s11_spawn_errors … AssertionError: 2 != 127` (`f7/M28-a-mutant.err`) | `cmp` byte-equal, sha256 `63a084b0…` (`f7/M28-a.cmd`) | `Ran 12 tests in 17.633s`, `OK` (`f7/M28-a-rerun.err`) |
| `M28-a`, `test_pf_recorder.py` (also a named command of the row) | `rc=0` — survives by design (the row's `survived` field says so) | `cmp` byte-equal | `Ran 6 tests`, `OK` (`f7/M28-a-recorder-rerun.err`) |
| `M29-b` (history on a default connection), `test_pf_recorder.py` | `rc=1`, `FAIL: … one served connection, not 2` and `2 != 0 … first-of-kind conflicts` (`f7/M29-b-mutant.err`) | `cmp` byte-equal, sha256 `63a084b0…` (`f7/M29-b.cmd`) | `Ran 6 tests in 12.034s`, `OK` (`f7/M29-b-rerun.err`) |

The mutant sha256 values differ from the recorded ones because the product file has changed since `6022dd8`
(fixes 2, 3, 5 and 6 in this run), so the subedit lands on different surrounding bytes. The restoration proof is
the `cmp` equality against the saved original bytes, which is what the procedure requires.

## Fixed tree under the same hostile conditions

- `f7/fixed.err` — the same `TMPDIR`-containing-`pi` plus ignored SIGINT/SIGQUIT: `Ran 6 tests in 15.683s`,
  `OK`.
- `f7/f7-sigint-fixed.err` — ignored signals only: `Ran 6 tests in 11.031s`, `OK`.
- `f7/f7-green-flake-{pip,pia,spin}.err` — three `TMPDIR`s whose names contain `pi`: `OK` each.
- `f7/f7-row-{test_pf_recorder,test_seat_runs_process,test_seat_actor}.err` — the row's three focused commands
  on the fixed tree: `OK` each.

## Report correction

`DISPOSITIONS.md`'s unqualified "45/45 … green cycle" claim is qualified by this file: two of the 45 restored
recorder reruns were red at the time they were recorded, for the verifier-flakiness cause above (not a
restoration defect; both rows' bytes were byte-equal then and now). The procedure claim is corrected here rather
than in the historical report, and the flakiness itself is fixed so a rerun is green.

Full suite after the fix: `Ran 835 tests in 225.153s`, `OK` (`.devrun/pf/dev/f7-suite.*`).
