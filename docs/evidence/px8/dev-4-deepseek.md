# PX8 Task 4 — developer report (prove VPS prerequisites, self-test and namespace completion)

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 4 ("Prove VPS prerequisites, self-test and
namespace completion"). Spec: `docs/specs/2026-10-17-anjir-px8-design.md` revision 4. Start HEAD `4c2f680`
(branch `px8`, this brief's copy). Tasks 1–3 closed. Task 5 **not** started.

Environment measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14**; the
gate's `python3` (`/opt/homebrew/bin/python3`) **3.15.0**. `TMPDIR` =
`/private/tmp/…/scratchpad/dev-px8-4-tmp`; `git -C "$TMPDIR" rev-parse --show-toplevel` → rc 128 ("not a git
repository"), so it is outside every git tree. Every command is a `<UTC ts>-<label>.{cmd,out,err}` triple under
`.devrun/px8/dev/` with its exit code in the `.cmd` file (driver `.devrun/px8/dev/run.sh`). Mutation scratch under
`.devrun/px8/facts/task-4/mutations/`.

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `19bbf01` | `feat(px8): bound bwrap seats and append diagnostic markers` | the plan's Task 4 expected subject: `anjirlib/core/seat_sandbox.py` (capabilities, leader identity, VPS completion, marker probe, VPS self-test) and the one new `tests/test_seat_sandbox.py` method plus the extended `test_self_test` subtests |
| `b94e37e` | `docs(px8): Task 4 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-4-mutation/` (dispositions, summary, edit list, driver, anchors, `/private/tmp/anjir` checks) |
| `d463998` | `docs(px8): Task 4 plan ambiguities and final anjir checks` | `plan-ambiguities.md` and the post-commit `/private/tmp/anjir` check |
| `482ea59` | `docs(px8): Task 4 mutation evidence on the committed tree` | the re-run of the manual table on the committed tree (`round-4`) and its refreshed table |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's own
brief, not committed). `.devrun/` is in `.gitignore`.

## 2. Step 0 — full suite first, before any change

`.devrun/px8/dev/20261019T021010Z-suite-baseline.*`: **`Ran 828 tests in 188.961s`, `OK`, exit 0** — the brief's
expected `Ran 828`, `OK`.

## 3. Task 4 steps, one by one

### 3.1 Plan anchors re-recorded from this tree before use

`docs/evidence/px8/dev-4-mutation/plan-anchors.txt` (`nl -ba`/`grep -n` snapshots at `4c2f680`). Task 4's plan
lines 105–115 cite these; the state of each:

| Plan anchor | State at `4c2f680` | Choice |
| --- | --- | --- |
| `anjirlib/core/seat_sandbox.py` (modified) | exists, 1083 lines at `4c2f680` (1543 after this task), `TRACE_SYSCALLS` at 61, `BWRAP`/`STRACE` 69/70, `SANDBOX_EXEC` 76, `self_test` 866, `complete_mac` 1039 | used as written; Task 4 appends after `complete_mac` and extends `self_test`/`mac_profile`/`_probe_failure` |
| `tests/test_seat_sandbox.py` (modified) | exists, 1562 lines and 8 methods at `4c2f680` (`test_policy_schema` 171 … `test_native_helper` 1454) | used as written; one method appended (9 total) |
| `docs/evidence/px8/ba-1-pm-answers.md:13` (marker "unspiked") | **as written**: line 13 names the `execve`/`-s 4096`/VPS marker probe as plan hands-on items with a named verifier | used as written; the marker stays a Task-17 hands-on assumption |
| `docs/evidence/px8/probes-pm.md:224-226` (spike 41 trace shape) | **as written**: the spike's bwrap+strace argv, family list and `setsid` late-write result | used as written for the trace shape |
| `.devrun/px8/facts/plan-5/` (the plan's evidence root) | **absent** in this clone: `ls -d` → rc 1 | recorded, not used. `.devrun/` is git-ignored, so no `.devrun` fact path in the plan exists in a clone; the plan's *mechanism* text is the authority (same drift Task 3 recorded for `spikes-45-49/s48-sc.c`) |

No file:line anchor in Task 4 drifted in a way that changed the work; the only absences are `.devrun/` fact paths,
which are clone-local by construction.

### 3.2 Failing tests first

The new `test_vps_completion` (plus the Task-4 subtests added to the existing `test_self_test`) were written
before any product code, and the red run was taken against the **unmodified** Task-3 module:

`.devrun/px8/dev/20261019T024431Z-U-test_seat_sandbox-RED.*` → **`Ran 9 tests`, `FAILED (failures=2, errors=1)`**,
the decisive lines being
`AssertionError: False is not true : missing VPS entrypoint sandbox.vps_capabilities` (from `test_self_test` and
`test_vps_completion`) and the `test_mac_completion` error on the now-real `marker_probe` attribute. That is the
plan's "expect missing functions".

`git show HEAD:anjirlib/core/seat_sandbox.py > …` produced that tree (bytes saved first, restored byte-identically
afterwards: `cmp` clean, then `.devrun/px8/dev/20261019T024441Z-U-test_seat_sandbox-green.*` → `Ran 9 tests`,
`OK`).

Subtest matrices, in the order the plan lists them: required syscall family probing; unsupported legacy
diagnostics; missing `openat2`/metadata native equivalents; each option-probe refusal (`-A`, `-s`,
`--seccomp-bpf`); command `execve` identity vs an unrelated child exit and vs `exit_group`; a signal-killed command
line starting the bound; failed identity while bwrap is alive staying active; cancellation even with an ignored
TERM; group escalation; namespace gone before completion; the append marker keeping the original trace bytes
intact; marker absence staying informational; plus the injected EROFS/unchanged-sentinel `test_self_test`
extensions. **No unit test invokes `bwrap`, `strace` or `sandbox-exec`**, and every control/profile/area/trace file
comes from the patched `runtime_roots` provider below TMPDIR.

**Done as written**, with the choices recorded in `docs/evidence/px8/dev-4-mutation/plan-ambiguities.md` (12
entries): `trace_leader_event` matches the executed **basename**; `_backend_group`/`_namespace_alive` are the new
private seams; 126/127 with no identity completes while any other unidentified status stays active; `observe` is
optional on Mac; the ctl profile carries `anjir:<run>:ctl` and no control-literal allow; multi-line probes run
from a mode-0600 file in `<area>/self-test/`; `REQUIRED_FAMILIES`/`LEGACY_NAMES` define "family" and "legacy";
`_probe_environment` is the capability seam; the probe config carries its refusal errno; the marker is "seen" when
a complete trace line names the target literally.

Task 3's two choices that Task 4 touches are **kept**: `self_test` still derives its project prefix from
`expanded["area"]` (no new parameter) and still writes through the one `write_profile` writer. Nothing here
re-opens a Task-3 decision.

### 3.3 The Python code

- `vps_capabilities() -> list[str]` — the supported subset of the explicit §7 set, in the printed order; a
  missing required family (including `openat2` and `execve`) or a missing `-A`/`-s`/`--seccomp-bpf` probe raises
  `AnjirError(2)` naming `sandbox-unavailable`; unsupported legacy names are printed, not fatal; a probe `OSError`
  refuses instead of yielding an empty set.
- `trace_leader_event(line, state, argv) -> (pid | None, terminal)` — learns the leader from a matching `execve`
  and reports only that pid's `+++ exited with`/`+++ killed by` line; `exit_group` alone is never terminal.
- `complete_vps(*, backend, trace_path, argv, cancelled_at) -> {complete, exit_code, leader_pid, diagnostics}` —
  incremental complete-line trace reads; the 10 s descendant bound from the leader's terminal line or from
  cancellation; SIGTERM to the bwrap group, 1 s, SIGKILL if still alive; the PID namespace must be gone; the raw
  status is preserved; no early completion from an unrelated child or a missing identity.
- `marker_probe(expanded, backend, run_id, python, trace_path=None, *, observe=None) -> dict` — shared by both
  platforms. Mac writes a `ctl=True` profile and returns the injected observer's `{marker_seen, diagnostics}`; VPS
  appends with strace `-A` to the run's existing trace, preserving `-s 4096` and the rest of the flags, and never
  binds the control directory writable. Marker absence is a diagnostic, never a verdict.
- `self_test` on `linux-bwrap` now runs the same probe through `vps_argv` with the exact §7 binds and expects
  `EROFS`; `_probe_failure` compares against the config's `refusal` errno, so the one probe source serves both
  backends.

Injected seams: `_run_backend`, `_backend_binary`, `_clock`, `_sleep`, `_process_table`, `_signal_pid`,
`_signal_group`, `_cancel_requested`, `load_native_helper`, `_emit`, `_probe_environment`, `_backend_group`,
`_namespace_alive`, plus the public `vps_capabilities`/`trace_leader_event`/`complete_vps`/`marker_probe`.

### 3.4 Focused tests, mutations, suite, frozen checks

| Command | Result | Evidence |
| --- | --- | --- |
| `U test_seat_sandbox.py` (final) | `Ran 9 tests`, `OK`, exit 0 | `…-030850Z-U-seat_sandbox-green7.*` |
| `U test_outbox.py` (frozen F9 whole-suite patch-target scanner) | `Ran 45 tests`, `OK`, exit 0 | `…-030811Z-U-outbox-f9-final2.*` |
| S, brief interpreter 3.12.14, committed tree | **`Ran 829 tests in 193.180s`, `OK`**, exit 0 | `…-031912Z-S-829-final.*` |
| S, `python3` 3.15.0 | **`Ran 829 tests in 196.055s`, `OK`**, exit 0 | `…-030119Z-full-suite-python3.*` |
| S, pre-commit (829) | `Ran 829 tests in 200.562s`, `OK` | `…-030926Z-full-suite-precommit.*` |
| S, post-commit (829) | `Ran 829 tests in 199.422s`, `OK` | `…-031311Z-postcommit-suite.*` |
| `scripts/verify_frozen_items.py` | `OK: 15 frozen items byte-identical to e0129c1`, exit 0 | `…-032225Z-frozen-final.*` |

`829 = 828 + 1`, exactly the plan's cumulative figure. Discovery: `test_seat_sandbox.py` went **8 → 9** methods
(`test_vps_completion`); every case matrix is a `subTest`, and no other test file changed.

### 3.5 Mutation step

Classification (process §2.3): `seat_sandbox.py` and `tests/test_seat_sandbox.py` are **class (b)** — the plan's own
rows 338 and 348 put them on the native compile/process/backend boundary, and Task 4's code polls a backend
process, signals a process group and probes host tools. Task 4 changes **no class-(a) module**, so no mutmut run is
required and none was made; the manual table applies.

**29 independent mutants, 29 killed, 0 survived; 29/29 restores byte-identical; 29/29 reruns exit 0; 29/29 kills
name a property.** Final counted round `round-4`, on the committed tree `19bbf01`. Full table:
`docs/evidence/px8/dev-4-mutation/DISPOSITIONS.md` §2. Row coverage: M13 (19), M12 (4), M10 (3), M9 shape (3).

The three runtime-roots bypass mutants carry a **pre-step** (an inert `MUTANT_SAFE_TMP = os.environ["TMPDIR"]`
constant applied and proved green alone first; `pre_rc = 0` for all three), and their writes landed only under
`$TMPDIR`.

### 3.6 `/private/tmp/anjir` and `/private/tmp/anjir-ctl` checks

`docs/evidence/px8/dev-4-mutation/anjir-checks.txt`. After every round and after the final suite: **0 entries below
either production root are newer than this run's start (02:10:10Z)**; `/private/tmp/anjir-ctl` never existed; the
whole-tree listing hash is unchanged before and after the final suite (`a5f33f6d…`); and no Task-4 fixture name
(run id, `aaaaaaaa`, `seat.sb`, `st.txt`, `*:ctl-*`, `probe.py`) exists under either root.

**One recorded observation, not a write of this seat:** `/private/tmp/anjir` is *not empty* — it holds 617 entries
under two trees, `s24` and `s29`, which are the pm's 2026-10-17 spike areas (`docs/evidence/px8/probes-pm.md:92`
names `/private/tmp/anjir/s29`). Their birth times are 2026-10-17T11:22:47Z / 13:13:50Z, but all three entries
share ctime **2026-10-19T02:14:15Z**, and the Task-3 record measured the directory **empty** at 01:41:31Z and
01:59:41Z. So the spike trees were restored into place by an outside actor ~4 minutes into this run. This seat ran
nothing between its baseline suite (ended 02:13:18Z) and 02:41:30Z, deletes nothing outside its copy, and recorded
the finding rather than acting on it. This is a **deviation from Task 3's "0 entries" result** and is called out
here because the brief's check assumes emptiness; the "nothing new" requirement is met (0 newer entries).

## 4. The VPS commands for the pm (not run by me)

Task 4 is `Host: VPS as dev; portable test branches also Mac`. I ran only the Mac steps. Exact VPS commands:

1. **Transfer (pm only, authorized `vps-dev`; reverse direction for Task 4)**: the pm takes this branch's commits
   as its own verified result. On the VPS receiver, before anything else, create the idle clone/verification paths
   and record them. Then, from the Mac side:
   `git bundle create "$TRANSFER/px8.bundle" HEAD < /dev/null` and
   `scp "$TRANSFER/px8.bundle" "vps-dev:$REMOTE_TRANSFER/" < /dev/null`;
   on the VPS: `git -C "$VPS_ROOT" fetch "$REMOTE_TRANSFER/px8.bundle" HEAD < /dev/null` then
   `git -C "$VPS_ROOT" merge --ff-only FETCH_HEAD < /dev/null`. Expected: HEAD `482ea59` (or the pm's later
   verified commit), matching tree, no merge commit.
2. **Record both interpreters**: `/usr/bin/python3 -V` and the VPS venv `"$PY" -V`.
3. **Prerequisites as `dev`, no sudo, no install**: `/usr/bin/bwrap --version` (must be exactly `0.12.0`),
   `strace -V`, and a probe that `strace -A`, `-s 4096`, `--seccomp-bpf` and every required syscall family are
   accepted. Absent prerequisites **block the Task-17 QA, never this suite** — the Task-4 unit tests inject all of
   it and must not need a host strace.
4. **Suite** with `TMPDIR` outside every git tree:
   `cd "$VPS_ROOT" && TMPDIR="$VPS_TMPDIR" /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null`
   and the same with `"$PY"`. Expected `Ran 829 tests`, `OK`, exit 0 on both. The Mac-only native-compile subtest of
   `test_native_helper` `skipTest`s on Linux, so a Linux run may report `skipped=1` and still `OK` (spec §17
   opposite-host case).
5. **Frozen items**: `"$PY" -B scripts/verify_frozen_items.py < /dev/null` → exit 0, `OK: 15 frozen items`.
6. **Pinned master gate**, from the task worktree root:
   `sh .devrun/px8/pm-master-gate/gate.sh px8 "$PX8_SCRATCH" HEAD 829 < /dev/null` (SCRATCH an existing pm-owned
   directory). Expected `RESULT: pass`, exit 0.
7. **Hands-on (Task 17 only, after its authorized disposable install)**: the new `-A`/`execve`/`-s 4096` and the
   marker scheme are **unspiked**; Task 17 must verify leader identification, signal-exit timing, long/truncated
   paths and the append marker on the host before readiness, and record them in AC6's `vps-enforcement.md`.

## 5. Mistakes I made in this run

1. **The first `test_vps_completion` fixture patched `_sleep` with an override that took the wrong receiver**
   (`patch_seam_sleep(self.sleep_and_extend)` against an inherited one-arg method), so the first run errored in
   `setUp`. I replaced it by overriding `sleep` itself; the failure is retained
   (`…-024201Z-U-test_seat_sandbox-iter2.*`).
2. **My first VPS self-test put the multi-line `PROBE_SOURCE` in the argv**, which `vps_argv` correctly refused
   (`AnjirError: argv entry contains a newline`). The right fix was the plan's own "small probe" reading: write the
   source to `<area>/self-test/probe.py` and run it by path. The same fix applies to the marker probe.
3. **Three test expectations were wrong, not the code** and I corrected the tests: an unrelated child's exit and
   `exit_group` return `(None, False)` (not the leader pid); the identity-failure carrier must pass
   `cancelled_at` or it waits for ever by design (spec §8: "until cancellation or bwrap exit"); and my
   `marker-missing` diagnostic duplicated the observer's own diagnostics. Each is a named property now.
4. **`M13c` (omit the `execve` requirement) survived round 1** — a real carrier gap: the missing-family matrix
   listed only metadata families. I extended it to remove **every** required family; the survivor round is retained
   and not counted.
5. **The three M9 pre-steps were not inert in round 1**: redirecting `PLATFORMS` broke the module's production
   default text assertions before the mutant ran. I moved the redirect to a separate `MUTANT_SAFE_TMP` constant.
6. **`M9z` died on `FileNotFoundError` in round 2, not on a property**, because its edit removed the `makedirs`
   that creates its own target; the edit now keeps it. And **`M12m` first died on the fake backend's bare hang
   guard**; that guard's message is now a named property. Both rounds are retained and not counted.
7. **I wrote `docs/evidence/px8/dev-3-mutation/plan-anchors.txt.tmp`** while assembling the Task-4 anchor file (a
   stray `.tmp` in the Task-3 evidence directory). I removed it in the same command before anything was committed;
   `git status` never showed it.
8. **The `cd <absolute copy path>` in my shell intermittently failed** ("No such file or directory") while `pwd`
   and `ls` on the same path succeeded; several commands were re-run. No command ever ran in a different directory:
   each re-run either had a working `cd` or used the already-current shell directory, and the `.devrun` stamps
   record the real `cwd`.

## 6. Verdict

Task 4's Mac steps are done: `test_vps_completion` red first (missing VPS entrypoints) then green; `vps_capabilities`
with required families and option probes; `trace_leader_event` on `execve` identity only; `complete_vps` with the
10 s bound from the terminal line or cancellation, TERM/1 s/KILL, the namespace check and the raw status;
`marker_probe` shared with Mac and appending on VPS with `-A`/`-s 4096` and no writable control bind; `self_test`
extended for the exact §7 binds and EROFS. **29/29 manual mutants killed** with byte-identical restores and zero
survivors on the committed tree; nothing new under `/private/tmp/anjir` or `/private/tmp/anjir-ctl`; frozen items
unchanged; the full suite **`Ran 829` / `OK`** on both interpreters, including after the commits. The VPS run is the
pm's step (§4). Task 5 not started.

OK
