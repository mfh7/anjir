# PX8 Task 3 — developer report (prove Mac self-test and whole-tree completion)

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 3 ("Prove Mac self-test and whole-tree
completion"). Spec: `docs/specs/2026-10-17-anjir-px8-design.md` revision 4. Start HEAD `db6a26e` (branch `px8`,
this brief's copy; the host-independent `tests/test_handover.py` fix, unchanged by me). Tasks 1–2 closed.

Environment, measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14**;
`python3` on PATH **3.15.0**; `cc` = Apple clang **21.0.0** (arm64). `TMPDIR` =
`/private/tmp/…/scratchpad/dev-px8-3-tmp` and `git -C "$TMPDIR" rev-parse --show-toplevel` fails with rc 128, so
it is outside every git tree (process rule 52). Every command and its output is a
`<UTC ts>-<label>.{cmd,out,err,rc}` quadruple under `.devrun/px8/dev/` (driver `.devrun/px8/dev/run.sh`, 45
commands); mutation scratch under `.devrun/px8/facts/task-3/mutations/`.

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `ba9d6b6` | `feat(px8): enforce Mac seat lifecycle` | the plan's Task 3 expected subject: `seat_sandbox.py` (self-test, completion, helper load, seams), `native/seat_sandbox_check.c`, and the three new `test_seat_sandbox.py` methods |
| `395df7f` | `docs(px8): Task 3 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-3-mutation/` (dispositions, `SUMMARY.jsonl`, edit list, driver, anchors, checks) |
| `55569db` | `docs(px8): Task 3 plan ambiguities and final anjir checks` | `plan-ambiguities.md` and the final `/private/tmp/anjir` check in the same evidence directory |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's own
brief, not committed). `.devrun/` is in `.gitignore`.

## 2. Step 0 — full suite first, before any change

`.devrun/px8/dev/20261019T005408Z-01-baseline-full-suite.*`: **`Ran 825 tests in 188.067s`, `OK`, exit 0** — the
brief's expected `Ran 825`, `OK`.

## 3. Task 3 steps, one by one

### 3.1 Plan anchors re-recorded from this tree before use

`docs/evidence/px8/dev-3-mutation/plan-anchors.txt` (`nl -ba` snapshots at `db6a26e`). Task 3's plan lines 97–102
cite three things; the state of each:

| Plan anchor | State at `db6a26e` | Choice |
| --- | --- | --- |
| `anjirlib/core/seat_sandbox.py` (modified) | exists, 663 lines, ends at `vps_argv` | used as written; Task 3 appends after it |
| `tests/test_seat_sandbox.py` (modified) | exists, 5 methods (`test_policy_schema`, `test_policy_expansion`, `test_harness_options`, `test_mac_profile`, `test_vps_argv`) | used as written; three methods appended |
| `anjirlib/core/native/seat_sandbox_check.c` (created) | absent, `anjirlib/core/native/` absent | created as written |
| `.devrun/px8/facts/spikes-45-49/s48-sc.c:4` (line 100) | **drifted/absent**: `ls` → `No such file or directory` (rc 1) | recorded in `plan-ambiguities.md` and §5 below; the convention is implemented from the plan's and spec §8's words, and Task 3's line 102 already makes the native behaviour a Task-16 hands-on assumption |

No other file:line anchor in Task 3 needed re-recording; the task cites spec §8 and the plan's own row, not code
lines.

### 3.2 Failing tests first

`.devrun/px8/dev/20261019T010857Z-02-U-test_seat_sandbox-red.*`: before the code existed, `U test_seat_sandbox.py`
→ **`Ran 8 tests`, `FAILED (failures=7, errors=2)`**, the first decisive line being
`AssertionError: False is not true : missing lifecycle entrypoint sandbox._run_backend` and
`AttributeError("module 'anjirlib.core.seat_sandbox' has no attribute 'load_native_helper'")`. That is the plan's
"expect missing lifecycle entrypoints".

The subtest matrices were added **in the same order the plan lists them**: outside create EPERM (three errno
cases), existing-sentinel mutation unchanged (three cases), inside read-back (three cases), unavailable
backend/helper refusing before any sentinel (three refusal cases), group-only detection missing a fake
env-cleared `setsid` member while the membership scan finds it, start-time reuse guard, scan error leaving the
row active, 100 ms polling / 10 s / TERM / 1 s / KILL order, and `complete_mac` returning true only after
emptiness.

**Done as written**, with two recorded choices (`plan-ambiguities.md`): `self_test`'s declared signature has no
project id, so it reads the project prefix back out of `expanded["area"]` and writes the profile through the one
existing `write_profile` writer; `complete_mac`'s declared return is `bool`, so "diagnostics" is the boolean
`False` (the caller leaves the row active) and the text channel belongs to Task 8.

### 3.3 The C helper

`anjirlib/core/native/seat_sandbox_check.c`: `int anjir_seat_member(int pid,const char *allow,const char *deny)`
with the two `sandbox_check` calls on `file-write-data` and the `1 | 0x40000000` filter, plus the factored
`int anjir_seat_verdict(int allow, int deny)` that carries the return contract (`1` only for allow=0/deny>0, `0`
for a nonmember, `-1` on unavailable/error). `load_native_helper(path)` loads it once per process with fixed
`argtypes`/`restype`; a missing, non-file or unloadable helper raises `AnjirError(2)` naming `sandbox-unavailable`.

The SDK header `MacOSX.sdk/usr/include/sandbox.h` (72 lines) declares only `sandbox_init`/`sandbox_free_error` —
`sandbox_check` is gone — so the shim declares `extern int sandbox_check(pid_t, const char *, int, ...)` itself.
Verified by compiling: `cc -O2 -dynamiclib -o … .c` exit 0, and a probe (`$TMPDIR/probe-native/`) confirmed the
compiled symbol answers (`file-write-data` on `/dev/null` → 0; a nonexistent path → 1, i.e. both control files
must exist, matching spike 48). The unit test compiles the shim only in a disposable directory under its own
TMPDIR and never installs it.

### 3.4 The Python code

`self_test(expanded, backend, run_id, python) -> {"result", "detail", "recorder_observed"}`; host sentinels and
the absent outside target are created **only** in the host control directory, the inside write only in
`<area>/self-test/`, and the probe runs the installed Python through the run's own compiled profile. VPS
`self_test` refuses on this branch (Task 4's step) so a Mac profile can never stand in for the bwrap backend.

`complete_mac(*, leader, run_id, started_at, group, allow, deny, member) -> bool`: same-user scan from
start−1 s plus the group, profile membership through the injected helper, pid start-identity re-read before every
signal, bound from cancellation when already requested else from leader end, 100 ms polling to 10 s, SIGTERM to
the group and every identified pid, 1 s, SIGKILL, re-scan until empty, `True` only after proved emptiness.

Injected seams: `_run_backend`, `_backend_binary`, `_clock`, `_sleep`, `_process_table`, `_signal_pid`,
`_signal_group`, `_cancel_requested`, plus the public `load_native_helper`/`self_test`/`complete_mac`. **No unit
test invokes `sandbox-exec`, `bwrap` or `strace`**; every control/profile/area file comes from the patched
`runtime_roots` provider.

### 3.5 Focused tests, mutations, suite, frozen checks

| Command | Result | Evidence |
| --- | --- | --- |
| `U test_seat_sandbox.py` (final) | `Ran 8 tests`, `OK`, exit 0 | `…-40-U-test_seat_sandbox-green15.*` |
| `U test_outbox.py` (frozen F9 whole-suite patch-target scanner) | `Ran 45 tests`, `OK` | `…-21-U-test_outbox-f9c.*`, `…-44-…-post-testfix.*` |
| S, brief interpreter 3.12.14 | **`Ran 828 tests in 196.712s`, `OK`, exit 0** | `…-42-full-suite-post-testfix.*` |
| S, `python3` 3.15.0 | **`Ran 828 tests in 196.062s`, `OK`, exit 0** | `…-37-python3-full-suite.*` |
| S after both commits | **`Ran 828 tests in 188.339s`, `OK`, exit 0** | `…-45-postcommit-full-suite.*` |
| `scripts/verify_frozen_items.py` | `OK: 15 frozen items byte-identical to e0129c1`, exit 0 | `…-43-frozen-post-testfix.*` |
| `scripts/traceability.py SPEC PLAN` | `OK: 20 requirements, 20 criteria, 20 tasks`, exit 0 | `…-39-traceability-final.*` |

`828 = 825 + 3`, exactly the plan's cumulative figure. Discovery: `test_seat_sandbox.py` went **5 → 8** methods
(`test_self_test`, `test_mac_completion`, `test_native_helper`); every case matrix is a `subTest`, and no other
test file changed.

### 3.6 Mutation step

Classification (process §2.3): `seat_sandbox.py`, `native/seat_sandbox_check.c` and `test_seat_sandbox.py` are all
**class (b)** — the plan's own rows 338 and 348 name the native compile/backend/process boundary — so the manual
table applies and no mutmut run is required (Task 3 changes no class-(a) module).

**29 independent mutants, 29 killed, 0 survived; 29/29 restores byte-identical; 29/29 reruns exit 0; 29/29 kills
name a property.** Full table: `docs/evidence/px8/dev-3-mutation/DISPOSITIONS.md` §2. Row coverage M10 (8), M11
(9), M12 (9), and the three runtime-roots bypass mutants (M9/M10 shape).

The bypass mutants carry a **pre-step**: the copy first gets an inert `MUTANT_SAFE_TMP` constant pointing at this
run's TMPDIR, the pre-step runs alone (rc 0 for all three, else `PRE-STEP-NOT-INERT`), and only then the mutant
resolves through it. They wrote under `$TMPDIR/anjir` and `$TMPDIR/anjir-ctl`, never a production root.

Three superseded rounds are retained and not counted (round-1's 3 survivors were real carrier gaps, now
strengthened; round-2 retargeted an anchor; round-3's `M10g` died on an unrelated traceback, now a named
assertion).

### 3.7 `/private/tmp/anjir` checks (binding brief rule)

`docs/evidence/px8/dev-3-mutation/anjir-checks.txt`. After **every** mutation round and after the final suite
runs: `find /private/tmp/anjir -mindepth 1 | wc -l` → **0**; `/private/tmp/anjir` empty; `/private/tmp/anjir-ctl`
never existed. The only bypassed writes are under `$TMPDIR`. (Note recorded in that file: the `/private/tmp/anjir-pi-*`
directories dated 2026-10-16..19 predate this run and come from `tests/test_pi_adapter.py:137`,
`tests/test_pi_register.py:27`, `tests/test_send.py:351`, whose hard-coded `dir="/tmp"` Task 14 replaces; I did not
touch them. One 08:58 entry appeared and vanished during a **concurrent** `dev-pf-4` suite run, proved by
`lsof -p <pid> -d cwd` → that other seat's copy.)

## 4. What the VPS run must do (pm's step, not mine)

The plan's Task 3 is `Host: Mac; portable tests also rerun on VPS`. I ran only the Mac steps. Exact VPS commands:

1. Transfer by the pm only, over authorized `vps-dev`:
   `git bundle create "$TRANSFER/px8.bundle" HEAD < /dev/null` from this copy, then
   `scp "$TRANSFER/px8.bundle" "vps-dev:$REMOTE_TRANSFER/" < /dev/null`; on the idle dev clone
   `git -C "$VPS_ROOT" fetch "$REMOTE_TRANSFER/px8.bundle" HEAD < /dev/null` and
   `git -C "$VPS_ROOT" merge --ff-only FETCH_HEAD < /dev/null`. Expected: matching HEAD (`55569db`), no merge
   commit.
2. Record both interpreters: `/usr/bin/python3 -V` and the host venv `"$PY" -V`.
3. Suite as **dev**, no sudo, `TMPDIR` outside every git tree (process rules 20/29/52/53), e.g.
   `cd "$VPS_ROOT" && TMPDIR="$VPS_TMPDIR" /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null`
   and the same with `"$PY"`. Expected `Ran 828 tests`, `OK`, exit 0 on both. No VPS-native backend is exercised
   by Task 3 (that is Task 4), and `test_native_helper`'s native-compile subtest is Mac-only: on Linux it
   `skipTest`s with "the native shim is compiled and exercised on the Mac host only", so a Linux run reports
   `skipped=1` and still `OK` — that skip is the spec §17 opposite-host case, not a failure.
4. `"$PY" -B scripts/verify_frozen_items.py < /dev/null` → exit 0, `OK: 15 frozen items`.
5. Pinned master gate, from the task worktree root:
   `sh .devrun/px8/pm-master-gate/gate.sh px8 "$PX8_SCRATCH" HEAD 828 < /dev/null` (SCRATCH an existing pm-owned
   directory). Expected `RESULT: pass`, exit 0.

## 5. Plan anchors and ambiguities

All eight ambiguities are in `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` and were appended to
`.devrun/px8/plan-ambiguities.md`. The one that is a fact correction, not a choice: **`.devrun/px8/facts/spikes-45-49/s48-sc.c`
does not exist in this copy** (`ls` → rc 1). Its content is only described in `docs/evidence/px8/probes-pm.md:279`,
which names `s48-sc.c` and the raw directory; the convention itself (two `file-write-data` calls with the
`1 | 0x40000000` filter, both control files existing) is stated in words in both the plan line and spec §8, and
that is what the shim implements and what the source assertion pins.

## 6. Mistakes I made in this run

1. **I ran a probe compile and a ctypes probe under `$TMPDIR/probe-native/`** before writing the test. That is
   inside TMPDIR and allowed, and I kept the outputs; but it means my first `cc` attempt failed twice on the SDK
   header (`sandbox_check` is not declared there) and I fixed it by declaring the symbol. Recorded because the
   compile is not a unit-test action and should not be mistaken for one.
2. **`M10e`, `M11b` and `M12e` survived my first mutation round.** Each was a genuine carrier gap: the inside
   write result was not separated from the read-back, the filter value was asserted on the whole compacted source
   so a `#define` edit slipped past, and no carrier exercised a leader that ignores cancellation. I strengthened
   the carriers and re-ran; the superseded round is retained and not counted.
3. **`M10g` died on an unrelated traceback in round 3**, not a named assertion. A kill must name the property, so
   `run_backend` now asserts the backend basename and that no harness is launched; the round was re-run and it
   now fails `AssertionError: 'claude' != 'sandbox-exec'`.
4. **Two mutation-driver path bugs** (`ROOT` computed with one too many/too few `dirname`s) made the first two
   driver invocations fail with `FileNotFoundError` before any edit was applied. No file was mutated; both
   failures are kept as `.devrun/px8/dev/…-27/28-*`.
5. **`M10k`'s anchor stopped existing** when I unified the profile writer with `write_profile`; the driver
   refused it (anchor count 0) rather than silently no-oping, and I retargeted it.
6. **The frozen F9 whole-suite scanner caught my first fixture**: `mock.patch.object(sandbox, <dynamic name>)`
   produced `('test_seat_sandbox.py', '<unresolved>', 'sandbox')` and `test_outbox.py` failed. I replaced it with
   literal-name patch helpers, and `test_outbox.py` is green. That is the frozen scanner doing its job, and the
   first failure is retained (`…-18-`, `…-20-`).
7. **My first `self_test` profile assertion was wrong** (I asserted `<area>/seat.sb` while the writer used the
   provider's `profile_root`); I made `self_test` call the one `write_profile` writer and re-derived the
   assertion from the provider. Recorded because the wrong assertion briefly looked like a code bug.

## 7. Verdict

Task 3 Mac steps done: the three AC5 methods red first (missing lifecycle entrypoints) then green, the C shim and
`load_native_helper` with the fixed signature and the return contract, `self_test` through the actual compiled
grants with every seam injected, `complete_mac` with the same-user/profile scan, pid-reuse guard, 100 ms/10 s
bound, TERM/1 s/KILL and proof-of-emptiness, 29/29 manual mutants killed with byte-identical restores and zero
survivors, `/private/tmp/anjir` empty after every round, frozen items unchanged, and the full suite **`Ran 828` /
`OK`** on both interpreters including after the commits. Task 4 not started.

OK
