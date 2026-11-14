# PX8 Task 8 gate (pm, 2026-10-20 10:45 WIB)

Developer round 1: DeepSeek V4.1 Flash (`dsf-dev-px8-8`, run `r-d5c83e06268c`, 270.3 min, exit 0) from `b984c35`. Commits `c4271c7` (feat: validate and orchestrate host runner requests), `3d1ef25` (mutation evidence and survivor dispositions), `c4a7f48` (report and final checks); report `dev-8-deepseek.md`, verdict `OK`, `Ran 848`, `OK`.

- **Mac**, fresh clone of `c4a7f48`, TMPDIR `/private/tmp/px8-g8`, isolated `HOME`/`ANJIR_DB`: `Ran 848 tests`, `OK`; `test_seat_runner` 20/20 OK.
- **VPS** (`~/tmp/px8-gate-8`): **failed**, deterministic: suite `Ran 848 tests`, `FAILED (failures=1, skipped=2)`; `test_seat_runner` 0/50. `RunnerReuseTest.test_runner_reuse`, aspect "the real recorder seam calls ensure_mac_recorder on Mac only": `AssertionError: None != {'pid': 7}`. Cause (pm reading, confirmed by the fix seat): the Mac half of the subtest did not pin `_platform`, so on Linux the real seam returned `None` as the spec requires. Record: `dev-8-vps/gate-8-vps-fail.txt`.

Fix round 1: Terra (`openai/gpt-5.6-terra` via Pi, `terra-dev-px8-8b`, run `r-0343e14cec7f`, 35.5 min, exit 0) from `c4a7f48`. Commit `82f0ff2 test(px8): pin recorder seam platform in runner reuse test` (`tests/test_seat_runner.py`, +2 −1: the Mac assertion runs under `_platform` = `"darwin"`). Red on Mac by patching `_platform` to `"linux"` around the unchanged assertion; mutation (platform gate removed from `_ensure_recorder`) killed by the Linux half, restore `cmp` equal. No other host-dependent assertion in Task 8's test files. Report `dev-8b-terra.md`, verdict `OK`.

- **Mac**, fresh clone of `82f0ff2`, TMPDIR `/private/tmp/px8-g8b`: `Ran 848 tests`, `OK`; `test_seat_runner` 20/20 OK.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3` 3.12.3, bundle clone in `~/tmp/px8-gate-8b/`, external `TMPDIR`/`HOME`/`ANJIR_DB`, `~/.cache/opencode/bin` first on PATH): `Ran 848 tests`, `OK (skipped=2)`; `test_seat_runner` **50/50** OK.

Read-only fact-checks (helper seat, `zai/glm-5.3`; not a review verdict, input for code review):

- `fc-8-report-glm.md` (run `r-82e815d4bbd3`): four report claims checked against the code. CLI still on `run_seat`, exactly three new methods, trailing `run_id=None` with the old id default: true. `_resolve_run_actor` moved with a forwarding shim, but the body is not textually unchanged: docstring rewritten, `_served_roster_path(conn)` inlined as an equivalent expression (behavior identical).
- `fc-8-dispositions-glm.md` (run `r-fb4ea60b1c9f`, hit its 20-minute bound after writing the report): first 10 "equivalent" survivors all hold (SQL case folding; one is a `sqlite3.Row` key, mislabelled as SQL). Of five manual rows, all edits remove their stated property and are killed, but three name a hosting assertion rather than the one that checks the property (rows 1, 10, 37), and the recorded first failure of row 10 is statically doubtful (not re-run). Evidence-labelling only; no surviving mutant found.

Containment: foreign `/private/tmp` entries seen by both seats (`cc-socks`, `new_cot.txt`, `old_cot.txt`, `oldq.txt`, `zeb_def_ipc_*`) are not from these runs; owner not established. The pre-existing `/tmp/anjir-test-<pid>.sock` write of `tests/test_adapters.py:72` is fixed on the PF branch (PF Fix 3, `02f2500`) and reaches PX8 with the PF merge.
