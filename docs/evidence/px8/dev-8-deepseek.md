# PX8 Task 8 — developer report (validate and orchestrate runner requests before switching the CLI)

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 8 (plan lines 152–175). Spec:
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §3–§5, §7, §8, §14 and AC2/AC3/AC7. Start HEAD
`b984c35` (branch `px8`, this brief's copy). Tasks 1–7 closed. **Task 9 not started.**

Environment measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14**;
`TMPDIR` = `/private/tmp/px8-d8`, the plan's socket-budget probe printed
`TMPDIR socket budget OK 20 /private/tmp/px8-d8/` (≤43 bytes), and `git -C "$TMPDIR" rev-parse --show-toplevel`
→ rc 128, so it is outside every git tree. Every command is a `<UTC ts>-<label>.{cmd,out,err}` triple under
`.devrun/px8/dev/` with its exit code in the `.cmd` file; test and mutation commands go through
`.devrun/px8/dev/bounded.sh` (a `perl -e 'alarm …'` wall-clock bound). Mutation scratch under `$TMPDIR/mut8/`.

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `c4271c7` | `feat(px8): validate and orchestrate host runner requests` | the plan's Task 8 expected subject: `seat_runner.py` (+~840 lines: `validate_launch`, `allocate_area`, `handle_request`, `main` wiring, the pinned orchestration chain, the served-ledger peer read, the Mac observer, the cancel watcher), `seat_recorder.py` (the private `_resolve_run_actor` forwarding shim + the `refusal not recorded` client line; `run_seat` still active), `seat_runs.py` (trailing `run_id` on `_start`/`start`), `seat_sandbox.py` (`claude_deployment_ready`/`claude_status_path`, `git_root`, `read_brief`, `stored_brief`, `request_cancel`/`clear_cancel`), and the three new methods + extended `test_runner_reuse`/`test_disconnect`/`test_s04_start_then_finish`/`test_r01`/`test_r04` carriers |
| `3d1ef25` | `docs(px8): Task 8 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-8-mutation/` (survivors.md, DISPOSITIONS.md, edits.json, mutate.py, SUMMARY-manual.jsonl, mutmut-* raw runs, mutmut-show/*.diff, plan-anchors.txt, plan-ambiguities.md, stability-20x-committed.txt, tmpcheck.py/.txt, the committed S/frozen outputs) |
| *(branch tip)* | `docs(px8): Task 8 development report` | this report (`DONE.md`); a report cannot name its own sha, so the tip is identified by its subject — `git log --oneline -1` on branch `px8` |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's own
brief, not committed). `.devrun/` is git-ignored, so `.devrun/px8/progress.md` and
`.devrun/px8/plan-ambiguities.md` are clone-local; both were appended per the plan.

The code commit was **amended once** (see §8, mistake 3): the tree it names is the tree measured by the final
suite, the 20× loop and every mutation row.

## 2. Step 1 — full suite first, before any change

`.devrun/px8/dev/20261019T213153Z-S-845-baseline.*`: **`Ran 845 tests in 229.899s`, `OK`, exit 0** — the brief's
expected `Ran 845`, `OK`.

## 3. Task 8 steps, one by one

### 3.1 Plan anchors re-recorded from this tree before use

`docs/evidence/px8/dev-8-mutation/plan-anchors.txt` (`nl -ba`/`grep -n`/`wc -l` snapshots at `b984c35`).

| Plan anchor | State at `b984c35` | Choice |
| --- | --- | --- |
| line 154 "modify `anjirlib/core/{seat_runner,seat_recorder,seat_runs,seat_sandbox}.py`, `tests/{test_seat_runner,test_seat_actor,test_seat_runs}.py`" | all seven present | **as written**: exactly those seven files changed |
| line 154 "The CLI still uses its old execution path until Task 9" | `seat_recorder.run_seat` at line 212 | **as written**: `U test_seat_runs_process.py` still green (12 tests, unchanged, not in this task's named list) |
| line 154 "Count: +3 (`test_refusal_rows`, `test_path_validation`, `test_brief_validation`); cumulative +30, **848**" | 845 measured at baseline | **as written**: 845 + 3 = **848**, measured |
| line 156 "extend existing `test_runner_reuse` … and `test_disconnect`" | both present, 6 methods in the file | **as written**: 2 + 1 subtests, no new method in either class |
| line 158 `validate_launch`/`allocate_area`/`handle_request`/`main` | none existed | implemented with exactly those names and signatures |
| line 158 "Production daemon entrypoint `python -B -m anjirlib.core.seat_runner`" | `main` was transport-only | **as written**, plus one private `--anjir-home` flag (recorded in `plan-ambiguities.md`) |
| line 160 "Move `_resolve_run_actor` ownership from recorder into runner … keep a private recorder forwarding shim" | body in `seat_recorder.py:25` | **as written**: body in the runner, one-line shim in the recorder, no `MOVED_NAME_OWNERS` entry |
| line 160 "extend pure `_start` with trailing `run_id: str \| None = None`" | `_start` at `seat_runs.py:105` | **as written**: trailing default, old UUID default preserved |
| line 162 class-(a) `seat_runs.py` / 8 block | plan lines 330 | **as written**: single-file `tests_dir`, stats preflight first, base compared on the same block |
| rows M10/M12/M16/M18/M20/M27/M28 (plan lines 374–396) | as written | expanded into 37 independent edits (§3.5) |
| line 164 "S (848 assumption)" | — | measured **848 OK** |
| spec §3 anchors (`design.md:68,70,82`) | §3 at line 68, "Endpoint and frames" at 70, "Peer and cancellation" at 82 | read and followed |
| spec §4/§7/§8/§14 | §4 at line 90, §7 at 139, §8 at 163, §14 at 274 | read and followed |
| `.devrun/px8/facts/{plan-5,dr-4}` and `.devrun/px8/progress.md` (plan's evidence roots) | **absent** in this clone (`test -d` → absent) | recorded, not used. `.devrun/` is git-ignored, so no `.devrun` fact path in the plan exists in a clone; the plan's *mechanism* text is the authority (the same drift Tasks 3–7 recorded) |

No file:line anchor in Task 8 drifted in a way that changed the work. Choices are consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-7-mutation/plan-ambiguities.md`: one discovered
method per counted name, every case matrix a `subTest`, a private seam instead of an invented production
parameter, class (b) ⇒ manual rows, missing `.devrun` fact paths recorded rather than cited as read. This task's
27 ambiguity entries are in `docs/evidence/px8/dev-8-mutation/plan-ambiguities.md`.

### 3.2 Failing tests first

The three methods were written **before** the orchestration code. The red runs, in order:

| Evidence | Result |
| --- | --- |
| `…-U-test_seat_runner-RED1.*` (tests only, no implementation) | `Ran 9 tests`, `FAILED (errors=3)` — `NameError: name 'seat_sandbox' is not defined` (the fixture import) |
| `…-U-test_seat_runner-G1.*` … `…-G13.*` | 35 → 17 → 11 → 4 → 3 → 1 failures as the fixture and the code converged; every remaining failure named a missing or wrong *property*, never an import |
| `…-U-test_seat_runner-G12.*` | `Ran 9 tests`, `OK` — first fully green |
| `…-U-test_seat_runner-G14/G15/G16/G17/G18/G19/G20.*` | green again after each carrier strengthening (§3.5) |

The 14 intermediate red runs are kept (not just the first and last) because several were *real defects the tests
caught*, and hiding them would hide the work: a `db.tx` nested inside another `db.tx` (`cannot start a
transaction within a transaction`), a refused-frame method named `refused` while production called `refuse`, a
`rows[-1]` assumption that broke as soon as a refusal followed a success in the same ledger, and a 5-second join
of an open-ended cancel watcher (§8, mistake 2).

Matrices, in the plan's order:

- **`test_refusal_rows`** — the success path's pinned edge order; row/area/profile/control/marker id equality
  (one run id); the mode-0600 profile at `<profile_root>/<p8>/<run>/seat.sb` and `sandbox-exec -f … --` argv;
  child env (`ANJIR_SEAT_RUN`, `TMPDIR=<area>/`, no leaked value); a guard rule without override → ended
  `kind=refusal` row, no spawn; `--override` keeping guard-only authority (and the `overridden:` diagnostic);
  `--override` refused on a hard check; a refusal row never entering history; the guard re-read + insertion in
  one transaction (deterministic `in_transaction` assertion **and** the two-thread barrier); self-test failure →
  ended `sandbox-unavailable` refusal with `self_test=fail` and no spawn; unproved completion → active row, no
  marker, no ingestion, no close; missing marker → still ended with `marker-missing`; report warning →
  warning-only; the five VPS Claude status cases (ready/false/absent/malformed/stale-hash) with the capability
  probe **before** the status check **before** self-test, the VPS lifecycle order
  (`complete_vps → marker_probe → ingest_trace → finish`), unproved VPS completion left active, and `--override`
  never reaching the status check; the deployment hash vs expanded ledger hash distinction; unrecordable refusal
  → exact client text and no row; routable refusal → row + exact client text.
- **`test_path_validation`** — a valid custom ledger accepted; cwd not a git root (subdirectory, plain export,
  absent) refused; project identity mismatch (both directions) refused; a ledger inside the seat's writable
  grants (cwd, sibling area, control root) refused; directory/symlink/symlinked-ancestor/FIFO/relative ledger
  refused; an absent ledger accepted only in a same-uid writable directory, with foreign ownership and a
  missing parent refused; the operator log under `.devrun/<slice>/` (outside cwd, nested, outside the tree, a
  different slice, an existing path, a symlinked ancestor, a foreign-owned parent) refused; every hard check
  resisting `--override`.
- **`test_brief_validation`** — a stored byte-equal brief accepted; missing/unreadable/invalid-UTF-8/relative
  brief refused; missing, duplicate, relative, free-text and empty `writable-root:` refused; a root that is not
  the cwd refused; a hash mismatch refused; no byte-equal stored copy refused; a byte-equal brief elsewhere on
  disk accepted (the stored rule is byte equality, not the caller's path).

**No unit test invokes a backend, `/usr/bin/log`, `strace`, `bwrap` or `sandbox-exec`**, binds the production
endpoint, starts the real daemon or the real recorder: every backend/completion/marker/ingestion/spawn/clock/home
edge is a double, the "spawned harness" is a tracked fixture child in the run's own process group, and every
child is reaped by `RunnerTest._reap` with a bound.

**Done as written**, with the choices recorded in `plan-ambiguities.md` (27 entries).

### 3.3 The Python code

`anjirlib/core/seat_runner.py` (spec §3–§5, §8):

- **Validation** — `_validate_storage` (absolute, no symlinked ancestor, regular same-uid file or absent in a
  same-uid writable directory, never inside the new seat's writable grants); `validate_launch` (canonical cwd =
  git root, `sessions.project_id` equality, operator log under `.devrun/<slice>/` with owner/symlink/O_EXCL
  checks, brief `writable-root:`/hash/stored-byte equality, harness option validation); every failure a routable
  refusal except a storage failure (`refusal not recorded`, no run id).
- **Orchestration** — `handle_request` → register the served ledger → draw one run id → `_execute`: expand the
  policy, allocate the area, provision grants, [VPS capabilities + Claude deployment status], self-test, backend
  argv + log O_EXCL, guard-and-insert under one `db.tx`, `accepted`, spawn (new session), leader/group/start
  update, cancel watcher, complete, `_finish_run` (marker → ingest → ended_at → `finished`).
- **Seams** (private, production takes the real one, no bypass flag): `_spawn`, `_backend_argv`, `_close_run`,
  `_signal_group`, `_now`, `_clock`, `_sleep`, `_home`, `_anjir_home`, `_owner_uid`, `_served_databases`,
  `_ensure_recorder`, `_platform`.
- **Peer** — `_active_rows()` now reads every persisted served ledger read-only (unreadable → diagnostic, skip),
  so a nested seat is discovered without a payload ever selecting storage.
- **Cancel** — the watcher polls a stop event (`CANCEL_POLL`) and records the cancellation timestamp via
  `seat_sandbox.request_cancel` **when the cancel arrives** (spec §8's bound), signalling the run's own group
  once.

`seat_sandbox.py`: `claude_status_path`, `claude_deployment_ready` (absent/false/malformed/stale-hash all refuse
with the stable `claude-vps-unavailable`; the hash is `deployment_policy_hash`, never `policy_hash`), `git_root`,
`read_brief`, `stored_brief`, `request_cancel`/`clear_cancel`. `seat_runs.py`: trailing `run_id` only.
`seat_recorder.py`: the private `_resolve_run_actor` shim and the exact `refusal not recorded:` client line.

### 3.4 Focused tests, suite, frozen checks

| Command | Result | Evidence |
| --- | --- | --- |
| `U test_seat_runner.py` (final, pre-commit) | `Ran 9 tests`, `OK` | `…-003059Z-U-test_seat_runner-FINAL.*` |
| `U test_seat_runner.py` (amended tree) | `Ran 9 tests`, `OK` | `…-013623Z-U-test_seat_runner-PRE-AMEND.*` |
| `U test_seat_actor.py` | `Ran 6 tests`, `OK` | `…-013701Z-U-test_seat_actor-PRE-AMEND.*` |
| `U test_seat_runs.py` | `Ran 12 tests`, `OK` | `…-013703Z-U-test_seat_runs-PRE-AMEND.*` |
| S, brief interpreter 3.12.14 (before the amend) | **`Ran 848 tests in 314.388s`, `OK`** | `…-230428Z-S-848-b.*` |
| S, brief interpreter 3.12.14 (before the amend, first attempt) | `Ran 848`, 1 failure — the frozen F9 scanner flagged the fixture's tuple-driven `mock.patch.object` receiver | `…-225838Z-S-848.*` |
| S, final code | **`Ran 848 tests in 247.254s`, `OK`** | `…-011614Z-S-848-final.*` |
| S, **committed tree** (`c4271c7`) | **`Ran 848 tests in 252.861s`, `OK`** | `…-013723Z-S-848-committed.*`, copied to `docs/evidence/px8/dev-8-mutation/` |
| `scripts/verify_frozen_items.py` (pre-commit, final, committed) | `OK: 15 frozen items byte-identical to e0129c1`, exit 0 | `…-frozen-FINAL`, `…-014136Z-frozen-committed.*` |
| stability: 20 consecutive `U test_seat_runner.py` runs (final code) | **20/20 `OK`** | `…-U-test_seat_runner-STAB-1..20.*` |
| stability: 20 consecutive `U test_seat_runner.py` runs (committed tree) | **20/20 `OK`, 0 failures, 0 timeouts, no orphan** | `…-U-test_seat_runner-COMMITTED-STAB-1..20.*`, summary in `docs/evidence/px8/dev-8-mutation/stability-20x-committed.txt` |

`848 = 845 + 3`, exactly the plan's cumulative figure. Discovery: `test_seat_runner.py` has **exactly** the nine
methods (`test_protocol_frames`, `test_descriptor_lifetime`, `test_peer_boundary`, `test_runner_reuse`,
`test_cancel`, `test_disconnect`, `test_refusal_rows`, `test_path_validation`, `test_brief_validation`), and the
shared fixture class carries no test method of its own.

### 3.5 Mutation step

Classification (process §2.3, the plan's own table): `seat_runner.py`, `seat_recorder.py`, `seat_sandbox.py` and
`tests/test_seat_runner.py` are **class (b)** ("socket/peer/spawn/daemon boundary", "native compile/process/
backend boundary", "real transport/process assertion helper"); `seat_runs.py` is **class (a)**.

**(a) mutmut, `seat_runs.py`, the plan's Task-8 single-file block** — scratch copy `$TMPDIR/mut8/seat_runs/`,
`mutmut run`/`results`/`show` only, execute-only, exit 0. Stats-only preflight first (exit 1 + the exact
`Filtered for specific mutants, but nothing matches` / `Filter: ('__px8_stats_only_no_matching_mutant__*',)`,
`test -s mutants/mutmut-stats.json` exit 0, parsed JSON with positive `stats_time`, field
`tests_by_mangled_function_name` with **18 mangled functions / 18 nonempty / 11 watched test entries**, zero
executions selected).

| run | mutants | killed | survived | no tests |
| --- | --- | --- | --- | --- |
| unchanged base `b984c35` (same single-file block) | 821 | 730 | 46 | 45 |
| Task 8 result | 826 | 744 | **37** | 45 |

**No new-code survivor remains.** All 37 survivors have a byte-identical diff hash in the base run, so each is a
pre-existing property carried per mutant. Three survivors that *were* new-property (`x_start__mutmut_13/14/15`,
the public `start()` dropping `actor`/`seat_address`/`harness_ref`) were **killed** by strengthening the existing
`test_s04_start_then_finish` carrier, not carried. `x__executed__mutmut_4` (dr-4's example carry) is **killed**
by the new `px8_predicate_exact_forms` subtest. Full table with per-mutant disposition and the caller search:
`docs/evidence/px8/dev-8-mutation/survivors.md`; raw output `mutmut-task8-*.{out,err}`, `mutmut-base-*.out`,
`mutmut-show/*.diff` (37 files).

**(b) manual rows M10/M12/M16/M18/M20/M27/M28** — **37 independent edits, 37 killed, 0 survived; 37/37 restores
byte-identical; 37/37 post-restore reruns exit 0 (`Ran 9 tests`, `OK`); every kill names an assertion.** Rows:
M27 (12), M28 (7), M20 (8), M18 (3), M10 (3), M12 (2), M16 (2). Table:
`docs/evidence/px8/dev-8-mutation/DISPOSITIONS.md`; machine summary `SUMMARY-manual.jsonl`; per-edit raw output
under `$TMPDIR/mut8/final-manual/<id>.{saved,mut.cmd,mut.out,mut.err,rerun.err}`.

Nine first-pass **survivors** were fixed by strengthening the test or the code, never justified away:
`M28-hash-expanded-cwd` (added the deployment-vs-ledger hash subtest), `M28-allow-override-past-status` and
`M28-ready-before-capabilities` (added a status-check recorder so the order is observable), `M27-bypass-complete-
vps` (added the VPS lifecycle-order subtest), `M27-omit-ensure-recorder` (exercised the real seam body),
`M18-accept-caller-db-before-peer` (added a symlinked-ancestor ledger case), `M20-guard-outside-transaction`
(added the deterministic `in_transaction` assertion), `M20-skip-log-excl` (**removed a redundant pre-check from
the product** and asserted the race), `M27-omit-register-database` (**collapsed two `register_database` call
sites into the one spec §3 names**). `M27-omit-register-database-in-refuse-path` was dropped as an edit because
the single call site made it identical to `M27-omit-register-database`.

Rows the plan assigns elsewhere are recorded as **not applicable at this boundary**: M16's recorder/offset edits
(Task 6), M18's framing/peer edits (Task 7), M12's completion edits (Task 3), M20's cancel/race edits (Task 7),
M27's `recover_pm_sessions`/`register_pm`/PM-monitor ingesters (Task 12 — no PM recovery call or row exists here,
as the plan says).

### 3.6 Process and `/private/tmp` checks

`docs/evidence/px8/dev-8-mutation/tmpcheck.txt` (after the counted rounds, after the final focused runs, after
the full suite and the 20× loop), script `tmpcheck.py` (itself under the copy, run with `< /dev/null`). Each check:

- `pgrep -fl "px8-d8"` → **rc 1, 0 matches**; `pgrep -fl "seat_runner --serve"` → rc 1;
  `pgrep -fl "test_seat_runner"` → rc 1; `pgrep -fl "mutate.py"` → rc 1.
- `pgrep -fl "anjir-runner"` → rc 1 and `/private/tmp/anjir-runner-*` does not exist: the production endpoint
  was never bound, connected to or created.
- Direct children of `/private/tmp` born at/after this run's start: `new_cot.txt`, `old_cot.txt`, `oldq.txt`
  (another seat's, 00:29–00:30Z, 0/0/52 KB, none mentions `px8-d8` — `grep -l px8-d8` rc 1), `pf-d3`
  (another seat's preflight scratch, 01:42Z), and four `zeb_def_ipc_*` **sockets** (the host's IPC family).
  None is a write of this seat.
- `/private/tmp/anjir` top level is exactly `['s24', 's29']` (the pre-existing pm spike trees); **0 new**
  entries.
- `/private/tmp/anjir-ctl` **does not exist** (no test creates the production control root; the Task-2
  `runtime_roots` seam is patched to the fixture TMPDIR everywhere).

## 4. The VPS commands for the pm (not run by me)

Task 8 is `Host: both`; I ran only the Mac steps. Exact VPS commands:

1. **Transfer (pm only, authorized `vps-dev`)**: `git bundle create "$TRANSFER/px8.bundle" HEAD < /dev/null` and
   `git diff --binary b984c35..HEAD > "$TRANSFER/task.patch" < /dev/null`; `scp "$TRANSFER/px8.bundle"
   "$TRANSFER/task.patch" "vps-dev:$REMOTE_TRANSFER/" < /dev/null`. On the VPS:
   `git -C "$VPS_ROOT" fetch "$REMOTE_TRANSFER/px8.bundle" HEAD < /dev/null` then
   `git -C "$VPS_ROOT" merge --ff-only FETCH_HEAD < /dev/null`. Expected HEAD = the branch tip at transfer time,
   matching tree, no merge commit.
2. **Record both interpreters**: `/usr/bin/python3 -V` and the VPS venv `"$PY" -V`.
3. **TMPDIR budget** (the plan's pre-launch probe, mandatory for socket-bearing suites):
   `"$PY" -B -c 'import os; p=os.path.realpath(os.environ["TMPDIR"]).rstrip("/")+"/"; assert len(os.fsencode(p)) <= 43, p; print("TMPDIR socket budget OK")' < /dev/null`
   → exit 0 and that text. Use a **short isolated** TMPDIR (e.g. `/tmp/px8-d8`) — block if the probe fails.
4. **Focused**: `cd "$VPS_ROOT" && TMPDIR="$VPS_TMPDIR" "$PY" -B -m unittest discover -s tests -t tests -p
   test_seat_runner.py < /dev/null` → expected `Ran 9 tests`, `OK`. Also `… -p test_seat_actor.py` → `Ran 6`,
   `OK`, `… -p test_seat_runs.py` → `Ran 12`, `OK`, and `… -p test_seat_runs_process.py` → `Ran 12`, `OK` (the
   old CLI path is still valid at this boundary).
5. **Suite** with TMPDIR outside every git tree, on both interpreters:
   `TMPDIR="$VPS_TMPDIR" /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null` and the same with
   `"$PY"` → expected `Ran 848 tests`, `OK`, exit 0 on both.
6. **Frozen items**: `"$PY" -B scripts/verify_frozen_items.py < /dev/null` → exit 0, `OK: 15 frozen items`.
7. **Pinned master gate**, from the task worktree root:
   `sh .devrun/px8/pm-master-gate/gate.sh px8 "$PX8_SCRATCH" HEAD 848 < /dev/null` (SCRATCH an existing
   pm-owned directory) → expected `RESULT: pass`, exit 0.
8. **Portability notes for the Linux run** (each is a real defect to report, not a reason to weaken an
   assertion):
   * `seat_runner._start_epoch` calls `/bin/ps -o lstart=`; that exists on Linux, but the *format* differs
     (`ps` on Linux honours `LC_ALL` the same way, so the C locale is already forced). If `ps` output parses
     differently, the failure will name `_start_epoch` — report it.
   * Every fixture endpoint is `<TMPDIR>/<9-byte>/sock` and byte-checked before bind, so `sun_path` cannot be
     the cause of a Linux failure.
   * A peer that closes with unread data gets `ECONNRESET` on Linux, not EOF: the Task-7 carriers already accept
     both (`test_peer_boundary`'s nested-peer subtest catches `AnjirError`/`EOFError`/`ConnectionResetError`),
     and Task 8's new tests never depend on reply-before-close ordering.
   * The Mac marker drain uses an injected clock; the real VPS marker path is Task 4's and is not exercised here.
9. **Task 12/16/17 only**: real PM recovery, real peer/namespace discovery against actual seat process groups,
   and the actual production endpoint are hands-on QA items. `_active_rows()` reads real served ledgers now, so
   a VPS run needs a `runner/databases.json` under its `--anjir-home` (or it sees no active rows).

## 5. Every write outside the copy and TMPDIR

**none.** The check I ran: `docs/evidence/px8/dev-8-mutation/tmpcheck.txt` (script `tmpcheck.py`, itself under the
copy) lists, for every direct child of `/private/tmp`, `/private/tmp/anjir` and `/private/tmp/anjir-ctl`, whether
it was born at/after this run's start, and §3.6 attributes every hit to another seat or the host. Every redirect,
fixture, ledger, endpoint, runner home, mutation scratch file and mutmut copy is under `$TMPDIR` or the copy's
`.devrun/`. I never ran `cp`/`>`/`mkdir` against `/tmp` or `/private/tmp` directly.

## 6. Mistakes I made in this run

1. **I wrote a first orchestration draft that called helpers it did not define** (`_project_of`,
   `seat_runner_start`, `detail_of`) and then rewrote the whole block. The final block is a single coherent
   section; the intermediate state was never committed and never run green, so no evidence depends on it. Cost:
   one wasted write.
2. **I joined an open-ended cancel watcher with a bare `join(5)`, so every run waited the full 5 s.** The
   `test_seat_runner` suite took **194 s** before the fix and **34 s** after; I found it with a per-call timing
   probe, not by guessing. Fixed by a stop event with a bounded poll (`CANCEL_POLL`), and the property is now
   asserted (`the success path … under 5 s`). This was a real product defect in my own code, not a slow test.
3. **I amended the code commit once.** After the first `c4271c7`-predecessor commit I found, through the manual
   mutation rows, four product/test gaps (the `register_database` duplicate, the redundant `lexists` pre-check,
   the missing VPS lifecycle-order subtest, the missing transaction-membership assertion). Rather than commit a
   second "fix the fix" commit under a different subject, I amended the Task-8 code commit so the tree it names
   is the tree every measurement in §3.4/§3.5 used. The pre-amend commit id is not retained; the pre-amend
   evidence files are (`…-S-848-b.*`, `…-U-test_seat_runner-FINAL.*`).
4. **Nine manual mutation edits survived my first pass.** Each was fixed by strengthening the test or the
   product, never by justifying the survivor — the list and the reason per edit are in §3.5 and
   `DISPOSITIONS.md`. Two of them exposed genuine product defects (a redundant second `register_database` call
   site; a redundant `lexists` log pre-check that a race could step past), which is the point of the exercise.
5. **One edit was a duplicate, not a new property** (`M27-omit-register-database-in-refuse-path`): after the
   single-call-site fix it was byte-identical to `M27-omit-register-database`. I removed it from `edits.json`
   and recorded the reason here rather than counting it twice.
6. **A first mutation attempt for `M20-skip-log-excl` produced an uncaught `FileExistsError`** escaping
   `handle_request` (recorded as `failed-no-named-assertion`, not counted as a kill). That was a real gap: the
   O_EXCL open is now wrapped into the named refusal, and the race is asserted.
7. **The F9 frozen whole-suite patch-target scanner failed my first full suite run** (`…-S-848.*`, 1 failure):
   my fixture's `patch((module, "name"), value)` helper called `mock.patch.object(target[0], target[1], value)`,
   which the scanner correctly reads as an unresolved receiver. Fixed by making every patch target a literal
   `mock.patch.object(module, "name", …)`; I did not edit the scanner or add an allowlist entry.
8. **`mutmut --version` fails in this clone** (`Could not figure out where the code to mutate is`) because it is
   run outside a project directory. That is expected: every real invocation ran inside the scratch copy with the
   plan's `[tool.mutmut]` block, where it works (exit 0).
9. **`mutmut show` needs the qualified name** (`anjirlib.core.seat_runs.x_…`), not the bare mangled name; the
   first `show` sweep failed with `FileNotFoundError` and was redone. Recorded so the next seat does not repeat
   it.
10. **`/private/tmp` gained `pf-d3` and three `*_cot.txt`/`oldq.txt` files during this run** — another seat's
    work (birth 00:29–01:42Z, none mentions `px8-d8`). I did not create, read into or modify them; recorded in
    §3.6 so the pm can attribute them.

## 7. Verdict

OK
