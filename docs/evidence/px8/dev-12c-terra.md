# PX8 Task 12c — PM runner-reuse Linux gate fix

## Commit

Copied from `git log`:

```
ebb99f105841ddd4bd474ac24956f78e17d1e806 test(px8): pin the platform seam in the PM runner-reuse test
```

## Defect reproduction and cause

I read `$TMPDIR/vps-fail.txt`; it records the two expected failures in
`RunnerReuseTest.test_runner_reuse`, for `a new daemon` and `a reused daemon`,
at the recorder-count assertion.

I reproduced them locally by assigning the module seam before loading and
running this one test:

```
runner._platform = lambda: "linux"
```

Evidence: `$TMPDIR/reproduce-linux-seam.txt` reports `Ran 1 test in 5.515s`
and `FAILED (failures=2)`, with the same two recorder-count failures.

The Mac-path subtests called `pm_launcher.launch`, which reached
`seat_runner.ensure_runner`, then its patched `_ensure_recorder` seam.  That
patch deliberately invokes the captured real seam body:

```python
if seat_runner._platform() != "darwin":
    return None
return seat_reports.ensure_mac_recorder(home)
```

Thus the assertions about a Mac recorder implicitly depended on the host's
module platform: on Linux the seam returns `None`, so no recorder is appended.
The `seen` list still contains the call name, which is why only the recorder
count assertions fail.

## Change

Changed only `tests/test_seat_runner.py` (21 insertions, 18 deletions): the
new-daemon and reused-daemon Mac-path subtests now wrap their launch/assertion
loop in:

```python
with mock.patch.object(seat_runner, "_platform", lambda: "darwin"):
```

The existing VPS assertion remains separately pinned to `linux`.  Product code
was not changed: its platform-dependent recorder behavior is correct.

## TDD and mutation evidence

* Before the fix, the Linux-seam reproduction above failed with the two stated
  failures.
* After the fix, the focused test passed normally
  (`$TMPDIR/focused-normal.txt`: `Ran 1 test in 5.758s`, `OK`) and with the
  whole test process's `seat_runner._platform` forced to `linux`
  (`$TMPDIR/focused-linux-seam.txt`: `Ran 1 test in 5.919s`, `OK`).
* Per `docs/process.md` §2.3 this changed test module is category (b), because
  it drives fixture subprocesses.  Manual mutation: I changed the new Mac
  seam pin from `darwin` to `linux`; the focused test failed with the same two
  recorder-count failures (`$TMPDIR/mutation-platform-linux.txt`, `Ran 1 test
  in 5.649s`, `FAILED (failures=2)`).  I restored `darwin`; no product code was
  touched.

## Host-independence proof

`tests/test_seat_runner.py` was run as a loaded module twice:

| run | result |
| --- | --- |
| normal | `$TMPDIR/test-seat-runner-normal.txt`: `Ran 13 tests in 42.633s`, `OK` |
| process seam forced to `linux` before test-module import | `$TMPDIR/test-seat-runner-linux-seam.txt`: `Ran 13 tests in 42.024s`, `OK` |

The expected fixture diagnostic lines (including intentionally refused
connections) were present; neither run had failures or skips.

## Suite and repeat results

* Foreground: `TMPDIR=$TMPDIR python3 -m unittest discover -s tests` under a
  900-second alarm.  `$TMPDIR/full-suite-foreground.txt`: `Ran 857 tests in
  343.058s`, `OK`.
* Background form: a bounded `python3 -m unittest discover -s tests` was
  launched with `> "$TMPDIR/full-suite-background.txt" 2>&1 < /dev/null &
  pid=$!; wait "$pid"`, inside a 900-second bounded shell.  Result: `Ran 857
  tests in 339.046s`, `OK`.
* Thirty individually 180-second-alarmed consecutive runs of
  `test_seat_runner.py`: `$TMPDIR/loop-seat-runner-30.txt` contains runs 1–30;
  all passed (`Ran 13 tests`, `OK` each; 39.331–43.750s).
* Thirty individually 180-second-alarmed consecutive runs of
  `test_pm_launcher.py`: `$TMPDIR/loop-pm-launcher-30.txt` contains runs 1–30;
  all passed (`Ran 5 tests`, `OK` each; 2.772–4.065s).

## Process and filesystem checks

`pgrep -fl python | grep -F "$TMPDIR"` found no fixture process after the
suite and loops.  Evidence: `$TMPDIR/process-check.txt` says `no fixture
process matched /private/tmp/px8-d12c`.

I attempted the required `/private/tmp` comparison.  It is **inconclusive**:
the first snapshot command used GNU `find -printf`, which macOS `find` rejected
(`find: -printf: unknown primary or operator`).  Its redirected snapshot was
therefore incomplete.  The later comparison is preserved in
`$TMPDIR/private-tmp-diff.txt`; it shows the invalid initial snapshot had only
five lines and cannot establish whether `/private/tmp` changed during this
run.  I did not alter or remove any `/private/tmp` entry outside the supplied
`$TMPDIR`.

## Writes outside the copy/TMPDIR

None by this run.  `BRIEF.md` was already untracked input.  All run logs and
scratch output were written below `$TMPDIR`; the source change and this
uncommitted report are in the writable copy.

## Mistakes

1. The required initial snapshot command used non-portable `find -printf` on
   macOS, so the snapshot comparison cannot prove a clean `/private/tmp` delta.
2. My first Python reproduction import did not add `tests/` to `sys.path` and
   failed with `ModuleNotFoundError: support`; the corrected reproduction is
   the evidence cited above.
3. I initially tried to invoke `tests/test_seat_runner.py` directly; its module
   import could not find `anjirlib`.  Subsequent targeted and suite commands
   used an explicit test-module loader or unittest discovery.

blocking: the required initial `/private/tmp` snapshot was invalid, so the mandated before/after comparison cannot be truthfully verified.
