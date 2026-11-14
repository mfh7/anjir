# PX8 Fix 12d

## Commit

- `a1757aa fix(px8): clear inherited Claude command for Pi PMs`

Copied from `git log -1 --format='%h %s'`.

## Reproduction and TDD

Using `/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p test_pm_launcher.py`:

- With `ANJIR_CLAUDE_COMMAND=/fake/claude-b`: reproduced the defect: `Ran 5 tests`, one `test_pm_refresh` failure asserting that the Pi PM inherited the Claude refresh command.
- With `ANJIR_CLAUDE_COMMAND` removed: `Ran 5 tests`, `OK`.

I changed the existing Pi subtest in `PmPolicyTest.test_pm_policy` first (no new test method) to set `ANJIR_CLAUDE_COMMAND=/fake/inherited-claude` explicitly. The red run failed both that subtest and the pre-existing refresh subtest. After the product change, the focused run with the fake inherited value was `Ran 5 tests`, `OK`.

## Plan/spec decision

Decision: **(a) product**. A Pi PM must discard an inherited Claude refresh command.

Plan Task 12 step 2 says:

> “Set `ANJIR_CLAUDE_COMMAND` to shell-quoted per-project wrapper invocation preserving actual profile executable and args; pass Pi configured launch/refresh invocation through Pi wrapper, no shared per-project config rewrite.”

Spec §13 says:

> “Set `ANJIR_CLAUDE_COMMAND` to the shell-quoted Claude PM wrapper invocation for Claude refresh; Pi's configured launch/refresh command must invoke the Pi PM wrapper.”

The variable is exclusively the Claude refresh mechanism. Passing a host-inherited Claude value to Pi neither preserves a Pi invocation nor configures the Pi wrapper, and makes Pi behavior depend on the launcher host. `pm_launcher.launch()` now removes `ANJIR_CLAUDE_COMMAND` after identifying a Pi harness and before registration/exec. Claude continues to replace the variable with its per-session wrapper invocation.

## Diff summary

- `anjirlib/core/pm_launcher.py`: remove inherited `ANJIR_CLAUDE_COMMAND` for Pi PM launches.
- `tests/test_pm_launcher.py`: the existing Pi policy subtest explicitly supplies an inherited fake Claude value and asserts it is absent from Pi's exec environment.

Committed diff: 2 files, 5 insertions, 1 deletion.

## Other inherited-variable check

Ran each file with all of:

```text
ANJIR_CLAUDE_COMMAND=/fake/claude-b
ANJIR_DB=/fake/anjir.db
ANJIR_SEAT_RUN=fake-seat-run
```

Results:

- `test_pm_launcher.py`: `Ran 5 tests`, `OK`.
- `test_seat_runner.py`: `Ran 13 tests`, `OK`.

No additional inherited-`ANJIR_*` dependency was found in those files.

## Verification

- Foreground full suite with `ANJIR_CLAUDE_COMMAND=/fake/claude-b`: `Ran 857 tests in 352.174s`, `OK`.
- Background full suite with the variable removed, using the required bounded background/wait form: `Ran 857 tests in 341.514s`, `OK`.
- `test_pm_launcher.py` 30 consecutive bounded invocations with the fake Claude variable: all 30 passed (`Ran 5 tests`, `OK` each).
- `test_seat_runner.py` 30 consecutive bounded invocations with the fake Claude variable: all 30 passed (`Ran 13 tests`, `OK` each).

Every focused file invocation used a 180-second alarm; each full-suite invocation used a 900-second alarm; loop invocations each had their own 180-second alarm.

## Containment/process checks

The required first command created `.devrun/px8/dev/private-tmp-before.txt` using macOS-compatible `ls -1A` snapshots of `/private/tmp`, `/private/tmp/anjir`, `/private/tmp/anjir-ctl`, and `/private/tmp/anjir-runner-501`; its non-empty check passed.

After the suite and loops, `pgrep -fl` filtered to `/private/tmp/px8-d12d` found no fixture process. The first attempt falsely matched its own `grep -F` process; I corrected that filter and reran it successfully. No fixture process remained.

The final `/private/tmp` snapshot comparison was not identical: it showed two concurrently-created names outside this run's TMPDIR (`6a8dbdea-bb2b-4145-9086-f9d0fdc3ffb9` and `zeb_def_ipc_48945`). It did not show a write by this run outside `/private/tmp/px8-d12d`; the comparison output is at `/private/tmp/px8-d12d/private-tmp-snapshot.diff`.

Every write outside the copy or named TMPDIR: **none**. The snapshot comparison above is the check; all run logs are under `/private/tmp/px8-d12d`, and the initial/final snapshots are under `.devrun/px8/dev/` in the copy.

## Mistakes

- My initial fixture-process filter matched its own `grep` command. I did not treat that as a clean result; I excluded the `pgrep`/`grep` helper lines and reran the check.
- The `/private/tmp` final comparison saw two concurrent, unattributed host entries. I did not alter or remove them.

OK
