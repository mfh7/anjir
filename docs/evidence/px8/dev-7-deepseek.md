# PX8 Task 7 — developer report (build private framed transport and connection-owned cancellation)

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 7 (plan lines 140–150). Spec:
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §3 "Runner transport and lifecycle" with §4 (peer/refusal
boundary) and AC2 in §17. Start HEAD `01552bf` (branch `px8`, this brief's copy). Tasks 1–6 closed. **Task 8 not
started.**

Environment measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14**; the gate's
`python3` (`/opt/homebrew/bin/python3`) **3.15.0**. `TMPDIR` = `/private/tmp/px8-d7`; the plan's socket-budget
probe printed `TMPDIR socket budget OK 20 /private/tmp/px8-d7/` (≤43 bytes), and
`git -C "$TMPDIR" rev-parse --show-toplevel` → rc 128, so it is outside every git tree. Every command is a
`<UTC ts>-<label>.{cmd,out,err}` triple under `.devrun/px8/dev/` with its exit code in the `.cmd` file; test and
mutation commands go through `.devrun/px8/dev/bounded.sh`, which enforces a wall-clock limit and kills the process
group. Mutation scratch under `$TMPDIR/mut7/`. Nothing was written to `/tmp` or `/private/tmp` directly.

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `a277aa0` | `feat(px8): add same-user runner transport` | the plan's Task 7 expected subject: new `anjirlib/core/seat_runner.py` (845 lines) and `tests/test_seat_runner.py` (1 466 lines, exactly the six counted methods), plus the transport helpers in `anjirlib/core/seat_recorder.py` (+113/−1; `run_seat` untouched apart from the module import line) |
| `095906e` | `docs(px8): Task 7 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-7-mutation/` (DISPOSITIONS.md, edits.json, SUMMARY-round1.jsonl, mutate.py, plan-anchors.txt, plan-ambiguities.md, anjir-checks.txt, tmpcheck.py, flock-handoff-probe.py) |
| *(branch tip)* | `docs(px8): Task 7 development report and final checks` | this report (`DONE.md`); a report cannot name its own sha, so the tip is identified by its subject — `git log --oneline -1` on branch `px8` |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's own
brief, not committed). `.devrun/` is git-ignored, so `.devrun/px8/progress.md` and
`.devrun/px8/plan-ambiguities.md` are clone-local; both were appended per the plan.

## 2. Step 1 — full suite first, before any change

`.devrun/px8/dev/20261019T080021Z-S-839-baseline.*`: **`Ran 839 tests in 190.816s`, `OK`, exit 0** — the brief's
expected `Ran 839`, `OK`.

## 3. Task 7 steps, one by one

### 3.1 Plan anchors re-recorded from this tree before use

`docs/evidence/px8/dev-7-mutation/plan-anchors.txt` (`nl -ba`/`grep -n`/`wc -l` snapshots at `01552bf`).

| Plan anchor | State at `01552bf` | Choice |
| --- | --- | --- |
| line 144 "create `anjirlib/core/seat_runner.py`, `tests/test_seat_runner.py`" | both **absent** | created, exactly those paths |
| line 144 "modify `seat_recorder.py` only to add transport helpers, leaving current `run_seat` active until Task 9" | `run_seat` present at line 212 | **as written**: helpers added above it; `U test_seat_runs_process.py` green (`Ran 12 tests`, `OK`) proves the old CLI path still works |
| line 144 "Count: +6 … cumulative +27, **845**" | 839 measured at baseline | **as written**: 839 + 6 = **845**, measured |
| line 147 `send_frame`/`recv_frame`/`peer_identity`/`validate_peer`/`serve`/`connect_runner`/`ensure_runner` | none existed | implemented with exactly those names and signatures |
| line 147 "Default endpoints … exactly §3" | no endpoint code existed | `/private/tmp/anjir-runner-<uid>/sock` (darwin) and `/tmp/anjir-runner-<uid>/sock` (linux) asserted as text |
| line 147 "5-second readiness" | — | `READY_TIMEOUT = 5.0`, measured on a real first start |
| line 147 "The generic serve handler is mandatory … never a permissive default" | — | `serve(endpoint, handler, stop)` has no default; asserted by signature and by a `TypeError` that creates nothing |
| line 148 `seat_recorder.request_run(payload, stdin, stdout, stderr) -> int` | — | implemented; `_runner_client()` is the private factory seam every test patches |
| line 342 class row `core/seat_runner.py, core/seat_recorder.py` | "socket/peer/spawn/daemon boundary; M18–M21, M27–M28" → **class (b)** | manual table, no mutmut (see §3.5) |
| line 349 class row `tests/test_seat_runner.py` | "real transport/process assertion helper; M18–M21" → **class (b)** | as above |
| rows M18/M19/M20 (lines 385–387) | as written | expanded into 44 independent edits (§3.5) |
| spec §3 anchors (`design.md:68,70,82`) | §3 at line 68, "Endpoint and frames" at 70, "Peer and cancellation" at 82 | read and followed |
| `.devrun/px8/facts/{plan-5,dr-4,spike-54}` (the plan's evidence roots) | **absent** in this clone (`test -d` → absent) | recorded, not used. `.devrun/` is git-ignored, so no `.devrun` fact path in the plan exists in a clone; the plan's *mechanism* text is the authority (the same drift Tasks 3–6 recorded) |

No file:line anchor in Task 7 drifted in a way that changed the work. Choices are consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-6-mutation/plan-ambiguities.md`: one discovered
method per counted name, every case matrix a `subTest`, a private seam instead of an invented production
parameter, class (b) ⇒ manual rows, missing `.devrun` fact paths recorded rather than cited as read. This task's
20 ambiguity entries are in `docs/evidence/px8/dev-7-mutation/plan-ambiguities.md`.

### 3.2 Failing tests first

The six methods were written **before** any product code, and the red run was taken at import level in the copy:
`.devrun/px8/dev/20261019T080754Z-U-test_seat_runner-RED1.*` → `Ran 1 test`, `FAILED (errors=1)`,
`ModuleNotFoundError: No module named 'anjirlib.core.seat_runner'` — the plan's "expect missing APIs".

Because that import error hides *which* cases are red, a second red run was taken in a scratch copy under
`$TMPDIR/red` with `seat_runner.py` emptied and `request_run` removed from `seat_recorder.py`
(`…-U-test_seat_runner-RED2-stubcopy.*`): **`Ran 6 tests`, `FAILED (errors=27)`** — 27 red case groups across all
six methods (every `subTest` that reaches the missing API), no test passing vacuously.

Matrices, in the plan's order:

- `test_protocol_frames` — production endpoint text and byte budget; fixture endpoint inside 43+9+51 with the
  over-budget fixture refused **before** bind (no directory created); roundtrip with the length prefix;
  byte-at-a-time fragmentation of header and body; zero length; >8 MiB body refused from the header alone and
  >8 MiB body refused at send; duplicate JSON keys; unknown field/version/envelope-shape/verb/request-id;
  NUL in cwd/argv/env/log; non-object and non-JSON frames; descriptors on the first header byte (read with one
  `recvmsg` of 4 bytes) and CLOEXEC after receipt; mandatory handler; no CLI import; env values never persisted
  or logged.
- `test_descriptor_lifetime` — exactly three descriptors, stdin byte identity, the child (spawned
  `close_fds=False`) sees none of them, merged child log, start/end lines on caller stdout, diagnostics on
  stderr, wrong counts (0/4/3) refused with the caller's own descriptors left open and none leaked, truncated
  ancillary refused and closed.
- `test_peer_boundary` — real kernel peer identity of a `socketpair`; same uid accepted; other uid refused;
  active leader refused and a reused pid (different start) allowed; active group refused; discovered
  member/namespace pid refused; PM peer accepted on its own row; a caller-supplied pid is never trusted (the
  schema rejects `pid`/`peer_pid`/`uid`); both credential getters fail closed with no handler run; a nested seat
  peer is rejected before payload-selected storage (no file created, diagnostic logged); two concurrent
  connections both inside the handler (barrier) and fast.
- `test_runner_reuse` — first start writes `{pid,start,protocol,endpoint}`, modes 0700/0600, lock file and
  `runner/runner.log`, within 5 s; second `ensure` reuses; three concurrent ensures start one daemon; a held
  flock delays `ensure_runner`; a stale socket is replaced under the lock; an existing directory is tightened to
  0700; a second `serve` **waits** on the flock and takes over; a live endpoint is never replaced; symlink,
  non-socket and foreign owner untouched; a live pid with a forged start identity is replaced; a daemon exit
  removes its own socket and record; a protocol mismatch refuses; an unreachable endpoint is an error.
- `test_cancel` — SIGINT/SIGTERM/SIGHUP each forwarded exactly once (one cancel frame, asserted via
  `conn.cancel_frames`) with status 128+signal; an ignored client signal stays ignored and is never forwarded;
  the first of two signals sets the status and only one cancel is sent; a TERM-ignoring child is escalated to
  KILL inside the immediate deadline (≥0.9 s, <5 s); a foreign connection cannot cancel and gets a named refusal;
  only the three signals are accepted; a cancel after the run ended is acknowledged.
- `test_disconnect` — disconnect after acceptance sets the connection-bound cancel event (not a signal), the run
  is drained and observes the broken connection; a disconnect before acceptance never invokes the handler; a
  server that drops mid-run makes the client exit 2 with a named message; a broken caller stdout does not change
  the command result (child exit 7 preserved, log intact); one disconnect never stops a concurrent run; an
  unreachable runner exits 2 and **never spawns locally** (a marker file proves it); stopping the server removes
  its socket and record with no descriptor leak.

**No unit test invokes a backend, `/usr/bin/log`, `strace`, `bwrap` or `sandbox-exec`**, binds the production
endpoint, or starts the real daemon: `serve` runs in a thread of this process or in a fixture daemon script that
only imports `serve`/`main`-free code, and every child is a fixture process whose pid/pgid the test records,
terminates in cleanup and asserts gone. Each spawned daemon also stops itself if its launcher disappears
(`os.getppid()` check), so a killed test cannot orphan it.

**Done as written**, with the choices recorded in `plan-ambiguities.md` (20 entries).

### 3.3 The Python code

`anjirlib/core/seat_runner.py` (spec §3):

- **Endpoint/identity**: `endpoint_dir`/`default_endpoint`/`check_endpoint` (absolute + 103-byte `sun_path`
  budget before any bind); `_prepare_dir` (0700, owner check, symlink refusal, tighten-not-widen);
  `_claim_endpoint` (refuse symlink/non-socket/live, unlink a dead socket only under the lock);
  `_write_record`/`read_runner_record`/`_remove_record` (atomic 0600 `{pid,start,protocol,endpoint}`);
  `_start_epoch` (`ps -o lstart=`), `_same_start` (1 s tolerance), `_alive`, `_pgid`.
- **Peer**: `_peer_pid_uid` (`LOCAL_PEERPID`+`getpeereid` on Darwin, `SO_PEERCRED` on Linux), `peer_identity`
  (fail-closed), `validate_peer` (same uid; active leader with a start-identity guard; active group; discovered
  member/namespace pid; PM rows exempt), `_active_rows` (Task 8 wires the ledger read), `_log` (diagnostic sink).
- **Frames**: `_no_duplicates` object hook, `_decode`/`_encode`, `_nul_free`, `_exact_keys`, `validate_payload`
  (the §3 seat schema; `refusal_reason` required in refuse mode and forbidden in execute mode; cancel carries
  `run_id` + a restricted `signal`), `validate_frame` (exact envelope, version, request id), `send_frame`
  (SCM_RIGHTS on the first header byte), `recv_frame` (header-first ancillary read, `MSG_CTRUNC` refusal,
  CLOEXEC immediately, descriptor-count check, close on every error path).
- **Server**: `serve` (mandatory handler, bounded flock, claim, 0600 bind, record, threaded connections,
  inode-guarded cleanup), `_serve_connection` (peer → frame → descriptor count → handler; every error path closes
  descriptors), `_read_cancels` (per-connection cancel, foreign refusal, disconnect ⇒ `cancel_event.set(None)`),
  `Connection` (`accept`/`diagnostic`/`finish`/`say`, `stdout_broken`, `cancel_frames`), `CancelSignal`.
- **Launcher/client**: `connect_runner` (unreachable ⇒ `AnjirError`), `ensure_runner` (bounded flock, protocol and
  start-identity validation, stale-socket replacement, detached start, 5 s readiness), `_daemon_argv` (private
  seam for the fixture daemon), `main` (transport-only refusing handler; Task 8 replaces it).

`anjirlib/core/seat_recorder.py`: `request_run(payload, stdin, stdout, stderr)` (three descriptors in execute
mode, none in refuse mode; consumes `accepted`/`diagnostic`/`finished`/`refused` plus the `cancelled`
acknowledgement; forwards each received signal once; returns 128+first signal, else `finished.status`; an
unreachable runner is exit 2 with no local spawn), `_runner_client` (private factory seam), `_fds`, `_write`
(binary-or-text diagnostics that never raise on a broken reader). `run_seat` is unchanged.

### 3.4 Focused tests, suite, frozen checks

| Command | Result | Evidence |
| --- | --- | --- |
| `U test_seat_runner.py` (final, pre-commit) | `Ran 6 tests`, `OK` | `…-125138Z-U-test_seat_runner-FINAL.*` |
| `U test_seat_runs_process.py` (old CLI still valid) | `Ran 12 tests`, `OK` | `…-125207Z-U-test_seat_runs_process-FINAL.*` |
| S, brief interpreter 3.12.14 (pre-commit) | **`Ran 845 tests in 234.458s`, `OK`** | `…-125227Z-S-845.*` |
| S, committed tree (`a277aa0`) | **`Ran 845 tests in 236.005s`, `OK`** | `…-130026Z-S-845-committed.*` |
| `scripts/verify_frozen_items.py` (pre-commit and committed) | `OK: 15 frozen items byte-identical to e0129c1`, exit 0 | `…-125218Z-frozen-FINAL.*`, `…-130423Z-frozen-committed.*` |
| stability: 20 consecutive `U test_seat_runner.py` runs | **20/20 `OK`, 0 failures, no timeout, no orphan** | `…-U-test_seat_runner-STAB20-1..20.*` |
| `U test_pi_adapter.py` (M21 `/tmp` site accounting) | `Ran 14 tests`, `OK`; `/private/tmp/anjir-pi-*` 13 before, 13 after | `…-125801Z-U-test_pi_adapter-M21CHECK.*` |

`845 = 839 + 6`, exactly the plan's cumulative figure. Discovery: `test_seat_runner.py` is a new file with
**exactly** the six counted methods (`test_protocol_frames`, `test_descriptor_lifetime`, `test_peer_boundary`,
`test_runner_reuse`, `test_cancel`, `test_disconnect`); every case matrix is a `subTest` and no other test file
changed.

### 3.5 Mutation step

Classification (process §2.3): `seat_runner.py`, `seat_recorder.py` and `tests/test_seat_runner.py` are **class
(b)** by the plan's own table (lines 342 and 349). Task 7 changes **no class-(a) module** —
`git status --short -- anjirlib/core/db.py anjirlib/core/seat_runs.py anjirlib/core/context.py
anjirlib/core/refresh.py` printed nothing — so no mutmut run is required and none was made; the manual table
applies.

**44 independent edits, 44 killed, 0 survived; 44/44 restores byte-identical; 44/44 post-restore reruns exit 0
(`Ran 6 tests`, `OK`); every kill names an assertion.** Row coverage: M18 (27), M19 (9), M20 (8). Full table:
`docs/evidence/px8/dev-7-mutation/DISPOSITIONS.md` §2; per-edit records
`$TMPDIR/mut7/round-1/{<id>.saved,<id>.mut.err,<id>.rerun.err}` and the committed `SUMMARY-round1.jsonl`.

Four edits needed a carrier fix before they could be counted (recorded, not hidden, in DISPOSITIONS §4): `M19a`
and `M20h` produced a bare `EOFError` (fixed with `recv_or_fail`, which turns a silent peer into a named
assertion), `M19b` was a malformed edit (empty `for` body ⇒ IndentationError; fixed to a `pass` body), `M19d`
and `M20b` initially **survived** because the fixture hid the property (a `close_fds=True` child, and no
observation of how many cancel frames arrived). Each was fixed by adding the missing assertion or fixture
fidelity — never by justifying a survivor.

The parts of the plan's M19/M20 rows that belong to Tasks 8/9 (daemon env, the eleven env removals, the guard
insertion transaction, override hard checks, brief/log/ledger/project/harness validation) are recorded as **not
applicable at this boundary**: Task 7 writes none of that code, so a mutation would target code that does not
exist yet. Task 8 owns them.

### 3.6 Process and `/private/tmp` checks

`docs/evidence/px8/dev-7-mutation/anjir-checks.txt` (after the counted round, after the final focused runs, after
the full suite). Each check:

- `pgrep -fl "px8-d7"` → **rc 1, 0 matches**; `pgrep -fl "seat_runner --serve"` → rc 1;
  `pgrep -fl "test_seat_runner"` → rc 1. One earlier leftover **was** found and killed (recorded in §6): pid 5516,
  an orphan from the pre-stop stability loop, `kill -TERM` → gone, re-check rc 1.
- `pgrep -fl "anjir-runner"` → rc 1 and `/private/tmp/anjir-runner-501` does not exist: the production endpoint
  was never bound, connected to or created.
- Direct children of `/private/tmp` newer than this run's start: `all-survivors.txt`, `anjir-pi-w695iejk`,
  `fix3-dispositions.md`, `ids56.txt`, `kc.log`, `killcheck.sh`, `machine-survivors.txt`, `pathcheck.py`,
  `probe_mut.py`, `qfix3` (another seat's mutmut fix-3 evidence; none mentions `px8-d7`, birth 10:15–10:51Z) and
  three `zeb_def_ipc_*` **sockets** (the host's IPC family). None is a write of this seat.
- `/private/tmp/anjir` top level is exactly `['s24', 's29']` (the pre-existing pm spike trees); **0 new** entries.
- `/private/tmp/anjir-ctl` **does not exist** (no test creates the production control root; the Task-2
  `runtime_roots` seam is patched to the fixture TMPDIR everywhere).
- Recorded observation, not this task's site: `/private/tmp/anjir-pi-w695iejk` is the
  `tempfile.mkdtemp(dir="/tmp", prefix="anjir-pi-")` fixture at `tests/test_pi_adapter.py:137`,
  `tests/test_pi_register.py:27`, `tests/test_send.py:351` — spec §14 / plan M21 assign that migration to
  **Task 10**. Counted before/after a run: **13 before, 13 after** (the fixture removes its own directory).

## 4. The VPS commands for the pm (not run by me)

Task 7 is `Host: both`; I ran only the Mac steps. Exact VPS commands:

1. **Transfer (pm only, authorized `vps-dev`)**: `git bundle create "$TRANSFER/px8.bundle" HEAD < /dev/null` and
   `git diff --binary HEAD~2 > "$TRANSFER/task.patch" < /dev/null`; `scp "$TRANSFER/px8.bundle"
   "$TRANSFER/task.patch" "vps-dev:$REMOTE_TRANSFER/" < /dev/null`. On the VPS:
   `git -C "$VPS_ROOT" fetch "$REMOTE_TRANSFER/px8.bundle" HEAD < /dev/null` then
   `git -C "$VPS_ROOT" merge --ff-only FETCH_HEAD < /dev/null`. Expected HEAD = the branch tip at transfer time (subject above), matching tree, no merge
   commit.
2. **Record both interpreters**: `/usr/bin/python3 -V` and the VPS venv `"$PY" -V`.
3. **TMPDIR budget** (the plan's pre-launch probe, mandatory for socket-bearing suites):
   `"$PY" -B -c 'import os; p=os.path.realpath(os.environ["TMPDIR"]).rstrip("/")+"/"; assert len(os.fsencode(p)) <= 43, p; print("TMPDIR socket budget OK")' < /dev/null`
   → exit 0 and that text. Use a **short isolated** TMPDIR (e.g. `/tmp/px8-d7`) — block if the probe fails.
4. **Focused**: `cd "$VPS_ROOT" && TMPDIR="$VPS_TMPDIR" "$PY" -B -m unittest discover -s tests -t tests -p
   test_seat_runner.py < /dev/null` → expected `Ran 6 tests`, `OK`. Also
   `… -p test_seat_runs_process.py < /dev/null` → expected `Ran 12 tests`, `OK`.
5. **Suite** with TMPDIR outside every git tree, on both interpreters:
   `TMPDIR="$VPS_TMPDIR" /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null` and the same with
   `"$PY"` → expected `Ran 845 tests`, `OK`, exit 0 on both. (Task 4's Mac-only native-compile subtest
   `skipTest`s on Linux, so a Linux run may report `skipped=1` and still be `OK`.)
6. **Frozen items**: `"$PY" -B scripts/verify_frozen_items.py < /dev/null` → exit 0, `OK: 15 frozen items`.
7. **Pinned master gate**, from the task worktree root:
   `sh .devrun/px8/pm-master-gate/gate.sh px8 "$PX8_SCRATCH" HEAD 845 < /dev/null` (SCRATCH an existing pm-owned
   directory) → expected `RESULT: pass`, exit 0.
8. **Portability note**: `peer_identity` uses `SO_PEERCRED` on Linux (not `LOCAL_PEERPID`/`getpeereid`), and
   `_start_epoch` calls `/bin/ps -o lstart=`, which exists on Linux. No Task-7 test invokes `/usr/bin/log`,
   `strace`, `bwrap` or `sandbox-exec`, and every endpoint is a fixture path below TMPDIR. If a Linux run reports
   a peer-identity failure, that is a real portability defect to report — do not weaken the assertion.
9. **Task 16/17 only**: real peer/namespace discovery against actual seat process groups, and the actual
   production endpoint, are hands-on QA items; Task 7's `_active_rows()` is empty by design until Task 8.

## 5. Every write outside the copy and TMPDIR

**none.** The check I ran: `docs/evidence/px8/dev-7-mutation/anjir-checks.txt` (script `tmpcheck.py`, itself under
TMPDIR) lists, for every direct child of `/private/tmp`, `/private/tmp/anjir` and `/private/tmp/anjir-ctl`,
whether it was born at/after this run's start, and §3.6 attributes every hit to another seat, the host, or the
Task-10 `/tmp` fixture. Every redirect, fixture, ledger, endpoint, runner home and mutation scratch file is under
`$TMPDIR` or the copy's `.devrun/`. I never ran `cp`/`>`/`mkdir` against `/tmp` or `/private/tmp` directly.

## 6. Mistakes I made in this run

1. **I orphaned a mutation round and let a mutant sit in the tree.** I started `mutate.py` in the background and
   ended the tool call, so nothing bounded it. It hung on `M18b-no-oversize-check` (the mutant removes the header
   size check, so the carrier waited for a body that never came) and never restored, leaving
   `anjirlib/core/seat_runner.py` mutated while I kept working — every run after ≈16:55 ran against that mutant,
   so the "hangs" I chased were partly my own mutant. The pm killed the driver before it could overwrite my later
   edit and reinserted the two removed lines. Fixed: the driver now has a **per-run 300 s bound** and records a
   timeout as `killed-timeout` (never as a silent hang), every invocation goes through `bounded.sh` with a
   wall-clock limit, and **no mutation run is ever left in the background** — all 44 edits were run in the
   foreground after that.
2. **The failing carriers could block on a socket instead of failing an assertion.** `M18b`, `M18c`, `M19a` and
   `M20h` produced hangs or bare `EOFError`/`OSError` tracebacks rather than named failures. Fixed by a
   `recv_refuses`/`recv_or_fail` pair with a 5 s socket timeout, a timeout on the over-budget send, and an
   explicit type+message assertion for the over-budget endpoint; a blocked read now fails an assertion that names
   the property.
3. **Two tests could keep the interpreter alive after a failure.** `FixtureServer` joined with a bound but a
   *non-daemon* `serve` thread could outlive a failed assertion, so two runs hung for ~15 min after the test had
   already failed (the pm killed both). Fixed by a tracked `start_thread` helper: every thread a test starts is
   registered, and cleanup sets its stop event and joins it with a 30 s bound plus an assertion — and by bounding
   the flock wait in `serve` itself (an unbounded waiter was the actual non-exiting thread).
4. **The flock-handover assertion was measuring the wrong thing (the real root cause of RESTORED6/7).** Both
   fixture servers run in *one* process, so `runner.json`'s `pid` can never differ between the first server and
   its successor; the assertion "a different pid took over" could never pass. A `flock` probe
   (`flock-handoff-probe.py`) proved the handover itself is prompt (0.09 s after the first server's stop). Fixed
   by asserting the handover the way the transport actually expresses it: the socket **inode** changes, the
   waiting server accepts and serves a real connection, and the first server's socket is untouched while the
   flock is held. The assertion was strengthened, not weakened or deleted.
5. **A second, smaller fixture defect in the same subtest**: `self.threads[0][1].set()` assumed index 0 was the
   first server, but an earlier subtest's thread had already been registered. Fixed by keeping the explicit
   `first_thread, first_stop` pair. Related: the `FixtureServer` default endpoint is shared per instance, so a
   takeover test must pass its own endpoint — I first changed the default to a random name and that broke
   `runner.json` identity checks; reverted, and the takeover test passes an explicit endpoint.
6. **`M19d` and `M20b` survived my first round** because the fixture hid the property (the child was spawned with
   `close_fds=True`, and nothing observed the number of cancel frames). I added `close_fds=False` and
   `Connection.cancel_frames` and re-ran them as kills, rather than justifying the survivors.
7. **An earlier stability loop left an orphan interpreter** (pid 5516, `unittest test_seat_runner.
   ProtocolFramesTest -v`, ppid 1, 3 h 18 m): I had started it from `tests/` before the pm's first stop. It was
   found by the mandated `pgrep` check, terminated, and re-checked. That is exactly the leak rule 2 exists for.
8. **My first mutation-edit anchors went stale** when I later changed `serve`'s lock block and the recorder's
   signal-handler line; two edits then failed with "anchor occurs 0 times" instead of a result. I updated the
   anchors (`M18n`, `M18x`, `M19b`) and re-ran them; the driver refuses a non-unique or absent anchor, so no edit
   was ever applied twice.
9. **`timeout` is not installed on this host** (first attempt used it and failed with `command not found`), and a
   bare `sh run.sh` wrapper has no bound. I replaced the wrapper for test/mutation commands with
   `.devrun/px8/dev/bounded.sh`, which enforces the limit and kills the process group.

## 7. Verdict

OK
