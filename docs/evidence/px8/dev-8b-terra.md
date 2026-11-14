# PX8 Task 8b — platform-stable recorder seam

## Commit

- `82f0ff242b9aa7574575c9626a28092fc7613aee`
- `test(px8): pin recorder seam platform in runner reuse test`

## Root cause and decision

`anjirlib/core/seat_runner.py:_ensure_recorder` is intentionally platform-gated: it returns `None` unless `_platform() == "darwin"`, then calls `seat_reports.ensure_mac_recorder(anjir_home)`. That is the product behavior required by design spec §9: the recorder is a Mac `log stream`; VPS has no such stream.

The test's supposedly Mac half did not pin `_platform`; on Linux it therefore called the real seam as Linux and asserted `None == {"pid": 7}`. This was a test defect, not a product defect. The failing VPS gate is retained at `.devrun/px8/gate-8-vps-fail.txt`; it records exactly that `None != {'pid': 7}` failure.

I changed only `tests/test_seat_runner.py:1084-1085`: the Mac assertion now runs under `mock.patch.object(seat_runner, "_platform", lambda: "darwin")`. The Linux half was already correctly pinned to `"linux"`. The assertions remain strict:

- Darwin calls `ensure_mac_recorder` once with the installation home and returns `{"pid": 7}`.
- Linux returns `None` and does not call `ensure_mac_recorder`.

Thus the assertion still rejects a broken implementation rather than weakening or skipping either platform property.

## Evidence

All command output is under `.devrun/px8/dev/`.

- Baseline before the fix (with the original host-dependent test) passed on this Mac host: `.devrun/px8/dev/20261020T023921Z-baseline-before-fix.out` — `Ran 848 tests in 239.592s`, `OK`.
- Failing-first simulated-VPS demonstration of the unchanged Mac assertion: `.devrun/px8/dev/20261020T024333Z-red-platform-seam-before-fix.out` — `_platform` patched to Linux; it printed `None == {'pid': 7}` and failed with `AssertionError` (raw exit 1 as expected).
- Focused green run: `.devrun/px8/dev/20261020T024348Z-green-seat-runner-after-fix.out` — `Ran 9 tests in 36.107s`, `OK`.
- Mutation: `.devrun/px8/dev/20261020T024438Z-mutation-drop-platform-check-after-fix.out`. I replaced `_ensure_recorder`'s platform gate with an unconditional recorder call. The fixed subtest failed at its Linux assertion (`{'pid': 7} is not None`), `mutated_test_exit=1`; the EXIT trap restored the bytes and recorded `restore_cmp_exit=0`.
- 20 serial focused runs: `.devrun/px8/dev/20261020T024529Z-seat-runner-20x.out`; summary `.devrun/px8/dev/20261020T030420Z-seat-runner-20x-summary.out` records `runs=20`, `ok=20`, each `Ran 9 tests`, and exit 0.
- Final full suite: `.devrun/px8/dev/20261020T025742Z-full-suite-after-fix.out` — `Ran 848 tests in 241.210s`, `OK`.

## Other platform-dependent assertions

Search command:

```sh
sh .devrun/px8/dev/bounded.sh 30 sh -c 'grep -En "_platform|sys\.platform|platform\.system" tests/test_seat_runner.py tests/test_seat_actor.py tests/test_seat_runs.py' < /dev/null
```

Recorded result: `.devrun/px8/dev/20261020T030533Z-platform-dependency-search-grep.out`.

No other silently host-dependent assertion was found in Task 8's touched test files. The other `_platform` use is the fixture-wide explicit platform seam (`test_seat_runner.py:1784`); `host_platform` occurrences assert persisted fixture values/schema, not the executing host. `tests/test_seat_actor.py` has no match.

## VPS commands for the PM

Use the VPS's provisioned short outside-git TMPDIR (shown here as `$TMPDIR`, which must already satisfy the socket-path requirement), from the PX8 checkout root:

```sh
export TMPDIR=/home/dev/tmp/px8-gate-8/scratch/tmp
sh .devrun/px8/dev/bounded.sh 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null
# Repeat the preceding focused command 20 times; every run must report 9 tests and OK.
sh .devrun/px8/dev/bounded.sh 900 /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null
```

Expected final discovery is `Ran 848 tests` and `OK`; the focused file is `Ran 9 tests` and `OK` per the supplied VPS failure evidence.

## Containment and mistakes

- I noticed an existing out-of-scope write outside the copy/TMPDIR during both full suites: `tests/test_adapters.py:72` binds a transient `/tmp/anjir-test-<pid>.sock`. It is cleaned up by that test, but it violates this run's containment instruction. The check is `.devrun/px8/dev/20261020T030501Z-outside-write-audit-grep.out`. No new production/test code in this fix writes outside the copy or `$TMPDIR`.
- Final `pgrep -fl unittest` check is `.devrun/px8/dev/20261020T030420Z-pgrep-unittest-final.out`. It found only a different existing `dev-pf-fix3` suite process, not an interpreter started by this run; none of mine remained.
- Mistake: I initially supplied a descriptive name argument to `bounded.sh` based on the brief's command form, but this checkout's script accepts only `LIMIT COMMAND...`; those early attempts did not execute the intended command. I corrected the invocation form, restored the original assertion, and reran the real baseline, red demonstration, focused test, mutation, repeat gate, and final suite with the working bound.
- Mistake: a post-commit status helper used `printf "--status--\n"`, which this shell interpreted as an option. The commit completed; the status output still showed the supplied untracked `BRIEF.md`. This did not affect tracked code.

OK
