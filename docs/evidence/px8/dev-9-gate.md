# PX8 Task 9 gate (pm, 2026-10-20 23:00 WIB)

Developer round 1: DeepSeek V4.1 Flash (`dsf-dev-px8-9`, run `r-ff37f00bf21f`, 226.1 min, exit 0) from `872bbb6`. Commits `74bb2a2`, `458ec99`, `bbc1cad`, `1b84185`; report `dev-9-deepseek.md`, verdict `OK`, `Ran 849`, `OK`, loops 20/20.

- **Mac**, fresh clone of `1b84185`: `Ran 849 tests`, `OK`.
- **VPS**: **failed**, 4 tests with exit 127. Cause: `LocalRunner` fixtures spawned the real `/usr/bin/sandbox-exec` through an unpatched `_backend_argv`; the Mac gate passed only because the real backend exists there (the dev report's "no real sandbox backend started" claim was false on Mac).

Fix rounds, all Terra (`openai/gpt-5.6-terra` via Pi), each in its own copy cloned from the previous tip:

| Round | Run | Minutes | From | Commits | Verdict | What |
|---|---|---|---|---|---|---|
| 9b | `r-ed244605ce35` | 48.2 | `1b84185` | `c926465` test, `5cd9a4b` docs | OK | Fixtures record `_backend_argv` and spawn a harness double; no real `sandbox-exec`/`bwrap`. |
| 9c | `r-944ef21c7fff` | 77.4 | `5cd9a4b` | `77ceb6b` test, `6d48c96` **fix (product)**, `8c8c022` docs | OK | s14 flake (Mac 1/20, VPS 2/20; baseline `872bbb6` VPS 20/20): pre-accept signal race in `seat_recorder.request_run`; `mutate.py` uses `sys.executable`. pm review: the handler took a non-reentrant lock held by the interrupted main thread (nested-signal self-deadlock). |
| 9d | `r-63cd899f36ca` | 19.0 | `8c8c022` | `80bf5f0` test (red) | blocking | Red test proves the nested-signal deadlock; the lock-free attempt still timed out and was restored. |
| 9e | `r-df7cecd79f02` | 77.0 | `80bf5f0` | `9335f55`, `28c7800` **fix (product)**, `64f0c15`, `c0665cb` test | blocking (final suite not rerun) | Stack dumps: client self-deadlock. `28c7800`: pending-cancel queue + `sending` flag, no lock in the handler path (pm review OK). |
| 9f | `r-25218bbdfc56` | 90.4 | `c0665cb` | `c30052e` test, `a5ed221` docs, `83dba7c` test, `334df1c` test | OK | Fixture waits on the reader's append (`CancelFrames`) with a trace seam; `edits.json` M19 path `anjirLib` -> `anjirlib`. |
| 9g | `r-7cc1a9e5d508` | 61.8 | `334df1c` | `1a78a2e` test | OK | s14 client preexec sets SIGTERM/SIGINT/SIGHUP to `SIG_IGN` or `SIG_DFL` explicitly (launcher independence). |

pm gates between rounds:

- `c0665cb`: VPS suite `Ran 849`, `OK (skipped=2)`, loops 30/30 + 30/30, mutation stopped at the `anjirLib` path (`FileNotFoundError`; macOS case-insensitive FS hid it). Mac suite `FAILED (failures=1)`: s14 two-signal subcase `cancel_signals()` `[15]` != `[15, 2]`; `test_seat_runs_process` loops failing every run (14/14 before the gate was left to expire).
- `334df1c`: VPS suite `Ran 849`, `OK (skipped=2)`, loops 30/30 + 30/30, mutation every id killed with `restore_equal=True`, frozen OK. Mac suite `FAILED (failures=1)` (s14: `client wrote cancel signal=2` missing from the trace), `test_seat_runs_process` loops 30/30 failed, `test_seat_runner` 30/30 OK. pm isolation (record `.devrun/px8/gate-9f.txt`): same clone and env, s14 alone passes 3/3 started in a foreground shell and fails started as a background job of a non-interactive shell, where SIGINT is inherited as `SIG_IGN`. The product keeps an inherited `SIG_IGN` by spec §3 ("The client preserves ignored signals"; `seat_recorder.py` installs `forward` only for non-ignored signals), so the test depended on how the suite was launched. Fix 9f's "reader snapshot race" diagnosis did not explain the gate failure; its own runs had SIGINT at its default disposition. Why the VPS gate (also a background job) passed: not determined (9g had no VPS access; open for the slice code review).

Final gate on `1a78a2e`:

- **Mac**, fresh clone, gate script started as a background job (`nohup sh gate.sh &`, the launch mode that failed before), TMPDIR `/private/tmp/px8-g9g`, isolated `HOME`/`ANJIR_DB`: `Ran 849 tests in 334.233s`, `OK`; `test_seat_runner` 30/30 OK, `test_seat_runs_process` 30/30 OK; `git status` clean after.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3`, bundle clone in `~/tmp/px8-gate-9g/`, TMPDIR `/tmp/px8-g9g`, external `HOME`/`ANJIR_DB`): `Ran 849 tests in 377.018s`, `OK (skipped=2)`; `test_seat_runner` 30/30 OK, `test_seat_runs_process` 30/30 OK; Task 9 mutation (`mutate.py edits.json`): 16/16 ids killed, every `restore_equal=True`; `verify_frozen_items.py`: `OK: 15 frozen items byte-identical to e0129c1`.

Product changes in this task for the slice code review: `anjirlib/core/seat_recorder.py` in `6d48c96` (pre-accept signal race) and `28c7800` (lock-free nested cancel serialization). Test seams to examine in code review: 9f routes the fixture's expected-cancel count and trace path through the `ANJIR_CLAUDE_COMMAND` env value of the run request, and s14 prints its trace into the test output.

Reports: `dev-9-deepseek.md`, `dev-9b-terra.md` … `dev-9g-terra.md`.
