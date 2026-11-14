# PX8 Task 6 — developer report (detach the Mac recorder and ingest offsets atomically)

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 6 (plan lines 129–138). Spec:
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §9 with §5/§6/§11 (and AC7 in §17). Start HEAD
`543912f` (branch `px8`, this brief's copy). Tasks 1–5 closed. **Task 7 not started.**

Environment measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14**; the
gate's `python3` (`/opt/homebrew/bin/python3`) **3.15.0**. `TMPDIR` =
`/private/tmp/…/scratchpad/dev-px8-6-tmp`; `git -C "$TMPDIR" rev-parse --show-toplevel` → rc 128 ("not a git
repository"), so it is outside every git tree. Every command is a `<UTC ts>-<label>.{cmd,out,err}` triple under
`.devrun/px8/dev/` with its exit code in the `.cmd` file (driver `.devrun/px8/dev/run.sh`). Mutation scratch under
`.devrun/px8/facts/task-6/mutations/`. Nothing was written to `/tmp` or `/private/tmp` directly.

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `861d68d` | `feat(px8): retain best-effort Mac stream across runner restarts` | the plan's Task 6 expected subject: `anjirlib/core/seat_reports.py` (+502 lines) and the six new methods in `tests/test_seat_reports.py` (+978 lines) |
| `3d94798` | `docs(px8): Task 6 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-6-mutation/` (dispositions, edit list, driver, round summaries, anchors, ambiguities, `/private/tmp` + process checks) |
| `c3d81ef` | `docs(px8): Task 6 final recorder and /private/tmp check` | the same checks appended after the evidence commit and after `DONE.md` was written (one file) |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's own
brief, not committed). `.devrun/` is git-ignored, so `.devrun/px8/progress.md` and
`.devrun/px8/plan-ambiguities.md` (which the plan requires at task start/end) are clone-local; they exist in this
copy and mirror the committed `plan-ambiguities.md`.

## 2. Step 1 — full suite first, before any change

`.devrun/px8/dev/20261019T043023Z-S-baseline.*`: **`Ran 833 tests in 190.263s`, `OK`, exit 0** — the brief's
expected `Ran 833`, `OK`.

## 3. Task 6 steps, one by one

### 3.1 Plan anchors re-recorded from this tree before use

`docs/evidence/px8/dev-6-mutation/plan-anchors.txt` (`nl -ba`/`grep -n`/`rg -n` snapshots at `543912f`). Task 6's
plan lines 129–138 cite these; the state of each:

| Plan anchor | State at `543912f` | Choice |
| --- | --- | --- |
| line 132 "modify `anjirlib/core/seat_reports.py`" | exists, 618 lines, 3 public entry points (`parse_trace`, `insert_reports`, `ingest_trace`) | used as written; Task 6 appended the recorder/ingest layer (1 108 lines total) |
| line 132 "modify `tests/test_seat_reports.py`" | exists, 1 287 lines, **6** methods (`test_ledger_migration` 190, `test_kind_filtering` 499, the four Task-5 trace methods 703–1 165; 2 265 lines after this task) | used as written; six methods appended in a new `MacTest` class (12 total) |
| line 132 "Count: +6 … cumulative +21, **839**" | 833 measured at baseline | **as written**: 833 + 6 = 839, measured on both interpreters |
| line 133 `.devrun/px8/facts/spike-54/stream-head.ndjson` | **present** in this copy (2 lines; the file is git-ignored) | its content copied verbatim into the test module (see §3.2); no committed test references `.devrun/` |
| lines 135–136 `ensure_mac_recorder`/`recorder_main`/`ingest_mac`/`register_database` | none exist | implemented with exactly those names; the two recorder functions take one keyword-only test seam |
| line 135 "`python -B -m anjirlib.core.seat_reports --mac-recorder --anjir-home HOME`" | no `__main__` block existed | added `main(argv)` plus `if __name__ == "__main__"`, asserted through a real child process |
| line 136 "re-read cursor **inside** it" / "commit rows+offset together" | `seat_recorder_cursors` DDL exists (`db.py:113-115`), no writer | implemented; asserted with a second connection's failed `BEGIN IMMEDIATE` inside the transaction |
| line 339 class row `core/seat_reports.py` | "detached recorder child and host trace boundary; M14–M17, M23–M26" → **class (b)** | manual table, no mutmut (see §3.5) |
| line 347 class row `tests/test_seat_reports.py` | "migration/recorder fixture assertions; M1–M3a, M14–M17" → **class (b)** | as above |
| rows M2c/M16/M17 (lines 358, 381–382) | as written | expanded into 29 independent edits (§3.5) |
| `seat_runs.write_list_json`, `recorder_peak_rate` (`db.py:101-102,136-138`) | present from Task 1 | read/written by `ingest_mac`; no schema change in this task |
| `.devrun/px8/facts/{plan-5,dr-4}` (the plan's evidence roots) | **absent** in this clone (`ls -d` → rc 1) | recorded, not used. `.devrun/` is git-ignored, so no `.devrun` fact path in the plan exists in a clone; the plan's *mechanism* text is the authority (the same drift Tasks 3–5 recorded) |

No file:line anchor in Task 6 drifted in a way that changed the work. Choices are consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md`, `dev-4-mutation/plan-ambiguities.md` and
`dev-5-mutation/plan-ambiguities.md`: one method per counted name, every case matrix a `subTest`, a private seam
instead of an invented production parameter, class (b) ⇒ manual rows, and missing `.devrun` fact paths recorded
rather than cited as read. This task's 20 ambiguity entries are in
`docs/evidence/px8/dev-6-mutation/plan-ambiguities.md`.

### 3.2 Failing tests first

The six methods were written **before** any product code. The red run was taken at import level:
`.devrun/px8/dev/20261019T044415Z-U-test_seat_reports-RED1.*` → **`Ran 12 tests`, `FAILED (errors=24)`**, all
24 `AttributeError: module 'anjirlib.core.seat_reports' has no attribute 'ingest_mac'` / `'ensure_mac_recorder'`
— i.e. every named case in all six methods is red on the missing API, exactly the plan's "expect missing
functions". (The plan's Task 6 text does not ask for a second declarations-only scaffold run; Task 5 did that,
and here the import-level failure already covers every case, which the 24-error count shows.)

Matrices, in the order the plan lists them:

- `test_mac_decode` — the supplied spike-54 line (byte-equal literal) decoded to process `touch`, pid `42414`,
  operation `file-write-create`, path, time `1792292465.98976` and run join `s54:a`; all eight generic
  `file-write*` operation names kept verbatim; the four classes (`denied`, `expected-denied` for a null grant,
  `allowed-shared` for a shared allow, `unresolved` for a pathless allow); a deny without a path; own success
  omitted; malformed non-JSON, untagged, missing-timestamp and unknown-run lines as diagnostics.
- `test_mac_duplicates` — N identical records expand `count` and `detail["duplicates"]` (deny and shared-allow
  cases); the same write at a different offset/traceID stays two distinct rows with distinct source keys;
  cursor rollback/retry is idempotent.
- `test_cursor_atomicity` — rows and the ending offset commit together (device/inode/generation/offset asserted,
  a repeat ingest adds nothing); an incomplete final line is never consumed and is picked up once completed;
  a failure after the rows and a failure after the cursor both roll back rows *and* cursor; a second
  connection's `BEGIN IMMEDIATE` fails from inside the patched `insert_reports`, proving the write transaction
  is held across the row insert.
- `test_recorder_restart` — a spawned **fixture** recorder (python, never `/usr/bin/log`) that survives a second
  `ensure` ("runner restart") and keeps appending; its own session (`getsid == getpid`), `/dev/null` stdin even
  when the launcher's stdin is a data pipe, append-0600 stream; record fields (pid/start/argv/predicate/stream/
  device/inode/home) and the lock file at the install home with no `runner/` beside the ledger; the private
  `--mac-recorder --anjir-home` entrypoint; `databases.json` (absolute paths, atomic replace, relative path
  refused); inode replacement and truncation start a new generation at offset 0 while old rows stay; two ledgers
  keep independent cursors for the shared stream; reuse/restart reasons `argv-mismatch`, `start-mismatch`,
  `pid-dead`, and a replacement never kills the running recorder.
- `test_mac_marker_rate` — `:ctl` events suppressed by tag and by path with a `ctl-suppressed` count and
  `marker-seen`; a missing marker adds no warning and no row; the peak is the busiest same-second count of all
  runs' events (duplicates included, 9 events over 8 rows) and a quieter later second never lowers it; no report
  condition yields a verdict/exit, and the retained size is reported.
- `test_late_reports` — all four classes ingested after `ended_at` keep their class with `late=1` while an open
  run's stay `late=0`; late events of **other** runs in an overlapping second raise both runs' stored peaks.

**No unit test invokes `/usr/bin/log`, `strace`, `bwrap` or `sandbox-exec`**, and no test needs the live system:
every stream line is a literal or generated ndjson record, every ledger/home/fixture lives below `TMPDIR`, and
the one spawned process is the fixture recorder (pid recorded, terminated in `tearDown`, asserted gone).

**Done as written**, with the choices recorded in `docs/evidence/px8/dev-6-mutation/plan-ambiguities.md`
(20 entries).

### 3.3 The Python code

`anjirlib/core/seat_reports.py` (Task 6 section, spec §9):

- `MAC_STREAM_PREDICATE` / `MAC_STREAM_ARGV` — exactly `sender == "Sandbox" AND composedMessage CONTAINS
  "anjir:"` and `/usr/bin/log stream --style ndjson --predicate …`; `MAC_MESSAGE_RE` decodes the composed
  `Sandbox: <proc>(<pid>) <action>(<n>) <op> <path>` form.
- `ensure_mac_recorder(anjir_home, *, recorder_argv=None)` — one flock-serialized decision per install home:
  reuse only when the stored record's argv, predicate, stream, live pid and start identity all match; otherwise
  start a replacement (`reason` = `no-record`/`argv-mismatch`/`pid-dead`/`start-mismatch`/`stream-mismatch`) and
  write the record atomically, **without** touching the previous recorder. `_spawn_detached` double-forks with
  `setsid()`, `/dev/null` stdin/stderr and the append stream as stdout, so no `Popen` is held for a process that
  must outlive the launcher.
- `recorder_main(anjir_home, *, argv=None)` — opens the append stream 0600, dup2s `/dev/null` over stdin and the
  stream over stdout, then `execv`s the stream argv: the recorder process *is* the stream. `main(argv)` is the
  private `--mac-recorder --anjir-home HOME` entrypoint; anything else exits 2.
- `register_database(anjir_home, db_path)` — absolute-path-only `runner/databases.json`, atomically replaced.
- `ingest_mac(conn, source)` — `BEGIN IMMEDIATE`; re-read the cursor inside it; detect inode/truncation
  generation change; read only complete newline records from the stored offset; decode each record (tag join,
  message parse, timestamp, ctl suppression, marker observation); classify against the run's **stored**
  `write_list_json` (expected-denied / denied / allowed-shared / unresolved, own success omitted); expand
  duplicates by identity; mark `late`; build generation+offset+index source keys; `insert_reports`; write the
  cursor; recompute stream-wide peaks with a monotonic `MAX`; `COMMIT`. Any `BaseException` rolls back both rows
  and cursor and re-raises. Warnings only — never a verdict.
- `_update_peak`, `_mac_class`, `_decode_event`, `_event_time`, `_generation_next`, `_atomic_json`,
  `_process_start`, `_process_alive`, `_is_ctl`, `_mac_row`.

### 3.4 Focused tests, suite, frozen checks

| Command | Result | Evidence |
| --- | --- | --- |
| `U test_seat_reports.py` (final, pre-commit) | `Ran 12 tests`, `OK` | `…-051847Z-U-test_seat_reports-iter15.*` |
| `U test_outbox.py` (frozen F9 whole-suite patch-target scanner) | `Ran 45 tests`, `OK` | `…-051837Z-U-f9-outbox.*` |
| S, brief interpreter 3.12.14 (pre-commit) | **`Ran 839 tests in 190.610s`**, then **`Ran 839 tests in 188.828s`, `OK`** | `…-045231Z-S-839-precommit.*`, `…-052019Z-S-839-final2.*` |
| S, `python3` 3.15.0 | **`Ran 839 tests in 204.715s`, `OK`** | `…-052337Z-S-839-python3.*` |
| S, committed tree (post-commit `861d68d`) | **`Ran 839 tests in 195.815s`, `OK`** | `…-073820Z-S-839-postcommit.*` |
| `scripts/verify_frozen_items.py` | `OK: 15 frozen items byte-identical to e0129c1`, exit 0 | `…-050618Z-frozen-final.*`, `…-073526Z-frozen-final2.*` |

`839 = 833 + 6`, exactly the plan's cumulative figure. Discovery: `test_seat_reports.py` went **6 → 12**
methods; every case matrix is a `subTest` and no other test file changed.

One intermediate suite run failed and is retained, not hidden: `…-051449Z-S-839-final.*` → `FAILED (failures=1)`
in `test_outbox.TestOutboxStructural.test_f9_whole_suite_patch_target_scan` (`('test_seat_reports.py',
'<unresolved>', 'reports')`) because my rollback carrier patched `mock.patch.object(reports, target, …)` with a
**variable** target name. That is the frozen scanner doing its job on my new test code; I replaced the loop with
two explicit `patch.object` targets and re-ran `U test_outbox.py` (green) and the suite (green). No scanner or
inventory was edited.

### 3.5 Mutation step

Classification (process §2.3): `seat_reports.py` and `tests/test_seat_reports.py` are **class (b)** by the plan's
own table (lines 339 and 347). Task 6 changes **no class-(a) module** — `git status --short -- anjirlib/core/db.py
anjirlib/core/seat_runs.py anjirlib/core/context.py anjirlib/core/refresh.py` printed nothing — so no mutmut run
is required and none was made; the manual table applies.

**29 independent edits, 29 killed, 0 survived; 29/29 restores byte-identical; 29/29 reruns exit 0 (`Ran 12
tests`, `OK`); 29/29 kills name an assertion.** Counted round `round-6` on the working tree and re-run as
`postcommit` on the committed tree `861d68d` with the identical result. Full table:
`docs/evidence/px8/dev-6-mutation/DISPOSITIONS.md` §2. Row coverage: M16 (16), M17 (10), M2c (3).

Earlier rounds are retained and not counted: round-1b had **two real survivors** (`M16h-cursor-reset-every-run`,
`M17j-ctl-events-retained`) and two edits that failed without a named assertion (`M16f`, `M17h`); each was fixed
by adding the missing named assertion (resume-diagnostic case, ctl-tag case, explicit file-exists assertion,
exception → `self.fail`), never by justifying a survivor. Rounds 3–4 exposed two fixture defects (a spawned
recorder still appending during temporary-directory cleanup; a shared fixture directory between subtests), both
fixed and re-verified five times green.

### 3.6 Process and `/private/tmp` checks

`docs/evidence/px8/dev-6-mutation/anjir-checks.txt` (after the counted round, after the final suite, and after the
committed-tree round). Each check:

- `pgrep -fl -- '--mac-recorder'` → **rc 1, 0 matches** (no fixture recorder from this run is alive).
- `TMPDIR` outside every git tree → `True`.
- Direct children of `/private/tmp` newer than this run's start (04:30:18Z): only pre-existing host entries —
  `claude-501` and `cc-socks` (birth 2026-10-09, older mtime from live use) and three `zeb_def_ipc_*` **sockets**
  (04:58:57Z, 05:59:28Z, 07:00:00Z). The `zeb` family is the host's IPC sockets (246 of them exist right now); this module
  opens no socket in any unit test and the sockets have no relation to this run. Nothing of mine.
- `/private/tmp/anjir` top level is exactly `['s24', 's29']` (the pre-existing pm spike trees); **0 entries newer
  than the run start** other than those two.
- `/private/tmp/anjir-ctl` **does not exist**.

Two recorded observations, neither a write of this seat:

- One `/private/tmp/anjir-pi-2c6p37iu` directory appeared at 05:05Z and was gone by 06:0xZ. It is the
  `tempfile.mkdtemp(dir="/tmp", prefix="anjir-pi-")` site in `tests/test_pi_adapter.py:137` /
  `tests/test_send.py:351` / `tests/test_pi_register.py:27` — the three hard-coded `/tmp` sites spec §14 assigns
  to **Task 21's** fixture migration (`M21`), not to Task 6. I re-ran `U test_pi_adapter.py` and counted the
  directory before and after: **12 before, 12 after** (the suite's own cleanup removes its directory), so the
  full suite does not accumulate them. Recorded rather than claimed as clean.
- `/private/tmp/perfcount/perfcount.4812.Windows 11` appeared in the earlier check output because its mtime
  is newer than the run start; its birth time is 02:49Z, before this run started, and it is a host tool
  directory, not this run's. It is not listed as new by the final check (same birth/mtime test).

## 4. The VPS commands for the pm (not run by me)

Task 6 is `Host: Mac; all parser/transaction tests portable on VPS`. I ran only the Mac steps. Exact VPS commands:

1. **Transfer (pm only, authorized `vps-dev`)**: `git bundle create "$TRANSFER/px8.bundle" HEAD < /dev/null` and
   `scp "$TRANSFER/px8.bundle" "vps-dev:$REMOTE_TRANSFER/" < /dev/null`; on the VPS
   `git -C "$VPS_ROOT" fetch "$REMOTE_TRANSFER/px8.bundle" HEAD < /dev/null` then
   `git -C "$VPS_ROOT" merge --ff-only FETCH_HEAD < /dev/null`. Expected HEAD `3d94798` (or the pm's later
   verified commit), matching tree, no merge commit.
2. **Record both interpreters**: `/usr/bin/python3 -V` and the VPS venv `"$PY" -V`.
3. **Focused**: `cd "$VPS_ROOT" && TMPDIR="$VPS_TMPDIR" "$PY" -B -m unittest discover -s tests -t tests -p
   test_seat_reports.py < /dev/null` → expected `Ran 12 tests`, `OK`.
4. **Suite** with `TMPDIR` outside every git tree, on both interpreters:
   `TMPDIR="$VPS_TMPDIR" /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null` and the same with
   `"$PY"` → expected `Ran 839 tests`, `OK`, exit 0 on both. (Task 4's Mac-only native-compile subtest
   `skipTest`s on Linux, so a Linux run may report `skipped=1` and still be `OK`.)
5. **Frozen items**: `"$PY" -B scripts/verify_frozen_items.py < /dev/null` → exit 0, `OK: 15 frozen items`.
6. **Pinned master gate**, from the task worktree root:
   `sh .devrun/px8/pm-master-gate/gate.sh px8 "$PX8_SCRATCH" HEAD 839 < /dev/null` (SCRATCH an existing
   pm-owned directory) → expected `RESULT: pass`, exit 0.
7. **Portability note for the VPS run**: the recorder matrix is portable because `ensure_mac_recorder`/
   `recorder_main` only ever receive the *fixture* argv (a python script) in tests, and `ingest_mac` is pure
   filesystem+SQLite. `_process_start`/`_process_alive` call `/bin/ps -o lstart=`/`-o stat=`, which exist on
   Linux; no `/usr/bin/log`, `strace`, `bwrap` or `sandbox-exec` is invoked by any Task-6 test.
8. **Task 16 only**: real `log stream` delivery and detached-survival are hands-on QA items
   (`.devrun/px8/facts/spike-54` is supplied evidence, not a Task-6 test), and best-effort L9 stays open
   regardless of any sample's success.

## 5. Every write outside the copy and TMPDIR

**none.** The check I ran: `docs/evidence/px8/dev-6-mutation/anjir-checks.txt` (the script is
`$TMPDIR/probe/anjir_check.py`, itself under TMPDIR) lists, for every direct child of `/private/tmp`,
`/private/tmp/anjir` and `/private/tmp/anjir-ctl`, whether it was born or modified at/after this run's start; the
only new entries are the three host `zeb_def_ipc_*` sockets described in §3.6, and `/private/tmp/anjir` gained
nothing (top level is still exactly `s24`, `s29`). Every redirect, fixture, ledger, recorder home and mutation
scratch file is under `$TMPDIR` or the copy's `.devrun/`. I never ran `cp`/`>`/`mkdir` against `/tmp` or
`/private/tmp` directly.

## 6. Mistakes I made in this run

1. **My mutation driver's `ROOT` was one `pardir` too many** (`*[os.pardir] * 5`), so round-1a died with
   `FileNotFoundError: …/scratchpad/anjirlib/core/seat_reports.py` before touching any file. Fixed to `* 4`,
   and the round is retained (`M6-round1`, `M6-round1b`).
2. **Two of my first-round mutation edits were malformed carriers, not product bugs**: `M16f` (registry) failed
   with an unnamed `FileNotFoundError` and `M17h` (marker) with an unnamed `RuntimeError`. The driver correctly
   refused to count them as kills. I fixed the *tests* (explicit `assertTrue(os.path.isfile(...))`, and an
   exception converted to `self.fail` naming the property) rather than the driver.
3. **Two real survivors in round 1b** (`M16h`, `M17j`): no case covered "a normal restart does not re-read the
   stream" or "ctl suppression by tag when the path is outside the control directory". I added both named cases
   instead of justifying the survivors.
4. **The first full-suite run after my tests was red** (`test_f9_whole_suite_patch_target_scan`) because my
   rollback carrier used a variable `mock.patch.object` target — a real violation of the frozen scanner's rule
   (and the same class of finding dry-run-4 F4 records). Fixed with two explicit targets; no scanner change.
5. **My first `/private/tmp` check script walked the whole tree**, so another seat's scratchpad and a
   `gate-quota-fix-1-tmp` tree flooded the output and hid the answer. I rewrote it to inspect only *direct*
   children of the three roots the brief names, and recorded that version.
6. **My fixture recorder test was flaky**: `tearDown` removed the temporary directory while a spawned recorder
   was still appending (`OSError: Directory not empty`), and two subtests shared one fixture directory so an
   earlier subtest's `stop` file ended the later one. Both are test-fixture defects I fixed (stop recorders in
   `tearDown` before cleanup; unique directory per fixture) and re-verified five times green. The `M2c-a` and
   `M17g` reruns that showed these errors are retained in their round directories.
7. **`_decode_supplied_line` initially asserted `late=0` and run `s54`**; the supplied row is closed, so §9
   requires `late=1`, and the tag `anjir:s54:a` joins run `s54:a`. Corrected the expectations (the code was
   right) and recorded both in the ambiguity list.
8. **`test_mac_marker_rate`/`test_late_reports` initially shared one stream across subtests**, which made a
   later subtest see an earlier one's rows and made an in-place rewrite look like a truncation. I gave every
   subtest its own stream path and made all row comparisons run-scoped; the truncation case now rewrites in text
   mode explicitly.

## 7. Verdict

OK
