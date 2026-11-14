# PX8 Task 5 — developer report (parse VPS traces as four report classes only)

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 5 ("Parse VPS traces as four report classes
only", plan lines 117–126). Spec: `docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §7, §10, §11. Start HEAD
`30fee1b` (branch `px8`, this brief's copy). Tasks 1–4 closed. **Task 6 not started.**

Environment measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14**; the gate's
`python3` (`/opt/homebrew/bin/python3`) **3.15.0**. `TMPDIR` =
`/private/tmp/…/scratchpad/dev-px8-5-tmp`; `git -C "$TMPDIR" rev-parse --show-toplevel` → rc 128 ("not a git
repository"), so it is outside every git tree. Every command is a `<UTC ts>-<label>.{cmd,out,err}` triple under
`.devrun/px8/dev/` with its exit code in the `.cmd` file (driver `.devrun/px8/dev/run.sh`). Mutation scratch under
`.devrun/px8/facts/task-5/mutations/`. Nothing was written to `/tmp` or `/private/tmp` directly.

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `4a1fa9a` | `feat(px8): parse process-attributed VPS write reports` | the plan's Task 5 expected subject: new `anjirlib/core/seat_reports.py` (618 lines) and the four new methods in `tests/test_seat_reports.py` |
| `eb07f05` | `docs(px8): Task 5 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-5-mutation/` (dispositions, edit list, driver, summaries, anchors, ambiguities, `/private/tmp` checks) |
| `9af8d5d` | `docs(px8): Task 5 mutation evidence on the committed tree` | the same 52-edit round re-run at `4a1fa9a`, plus the post-commit `/private/tmp` check |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's own
brief, not committed). `.devrun/` is git-ignored, so `.devrun/px8/progress.md` and `.devrun/px8/plan-ambiguities.md`
(which the plan requires at task start/end) are clone-local; they exist in this copy and mirror the committed
`plan-ambiguities.md`.

## 2. Step 1 — full suite first, before any change

`.devrun/px8/dev/20261019T033045Z-suite-baseline.*`: **`Ran 829 tests in 188.149s`, `OK`, exit 0** — the brief's
expected `Ran 829`, `OK`.

## 3. Task 5 steps, one by one

### 3.1 Plan anchors re-recorded from this tree before use

`docs/evidence/px8/dev-5-mutation/plan-anchors.txt` (`nl -ba`/`grep -n` snapshots at `30fee1b`). Task 5's plan
lines 117–126 cite these; the state of each:

| Plan anchor | State at `30fee1b` | Choice |
| --- | --- | --- |
| line 121 "create `anjirlib/core/seat_reports.py`" | **absent** (`import` → `ModuleNotFoundError`), created by this task (618 lines) | used as written |
| line 121 "modify `tests/test_seat_reports.py`" | exists, 635 lines, **2** methods at `30fee1b` (`test_ledger_migration` 190, `test_kind_filtering` 499) | used as written; four methods appended in a new `TraceTest` class (6 total) |
| line 121 "Count: +4 … cumulative +15, **833**" | 829 measured at baseline | **as written**: 829 + 4 = 833, measured on both interpreters |
| line 123/124 `parse_trace`/`insert_reports`/`ingest_trace` | none exist | implemented with exactly those names/signatures |
| line 124 "report dict matches §11 excluding auto id" | `db.py:106-115` holds the §11 `seat_write_reports`/`seat_recorder_cursors` DDL and `seat_write_reports_project` index | used as written; `REPORT_COLUMNS` is the twelve non-`id` columns |
| line 339 class row `core/seat_reports.py` | "detached recorder child and host trace boundary; M14–M17, M23–M26" → **class (b)** | manual table, no mutmut (see §3.5) |
| line 347 class row `tests/test_seat_reports.py` | "migration/recorder fixture assertions; M1–M3a, M14–M17" → **class (b)** | as above |
| rows M14/M15/M2b (lines 365, 381, 382) | as written | expanded into 52 independent edits (§3.5) |
| `seat_sandbox.TRACE_SYSCALLS` (`seat_sandbox.py:62-67`) | present, 45 names | the parser's write/non-write partition is asserted equal to it |
| `docs/evidence/px8/probes-pm.md:393-395` (spike 58) | **as written**: per-pid cwd tracking resolves `.pi`, `other.txt`, `fchdir`, `clone` inheritance; without it the paths resolve wrongly | the parser's design basis, used as written |
| `docs/evidence/px8/ba-1-pm-answers.md:13` (`execve`/`-s 4096`/marker unspiked) | **as written** | unchanged: still a Task-17 hands-on item |
| `.devrun/px8/facts/{plan-5,dr-4,spike-54}` (the plan's evidence roots) | **absent** in this clone: `ls -d` → rc 1 | recorded, not used. `.devrun/` is git-ignored, so no `.devrun` fact path in the plan exists in a clone; the plan's *mechanism* text is the authority (the same drift Tasks 3 and 4 recorded) |

No file:line anchor in Task 5 drifted in a way that changed the work; the only absences are `.devrun/` fact paths,
which are clone-local by construction. Choices are consistent with `docs/evidence/px8/dev-3-mutation/
plan-ambiguities.md` and `docs/evidence/px8/dev-4-mutation/plan-ambiguities.md`: one method per counted name, every
case matrix a `subTest`, a private seam instead of an invented parameter, class (b) ⇒ manual rows, and missing
`.devrun` fact paths recorded rather than cited as read.

### 3.2 Failing tests first

The four methods were written **before** any product code. The red run was taken twice:

- `.devrun/px8/dev/20261019T034322Z-U-test_seat_reports-RED.*` → `ModuleNotFoundError: No module named
  'anjirlib.core.seat_reports'` (the plan's "expect missing functions", at import level).
- `.devrun/px8/dev/20261019T034337Z-U-test_seat_reports-RED2.*` → with a declarations-only scaffold in place
  (`parse_trace` etc. raising `NotImplementedError`), **`Ran 6 tests`, `FAILED (failures=1, errors=139)`** —
  139 named assertion/`NotImplementedError` failures inside the four new methods, so every matrix is genuinely red
  on its own assertion, not merely on the import.

Matrices, in the order the plan lists them: the entire §7 write/metadata set (36 syscalls, one case each, plus the
partition assertion against `TRACE_SYSCALLS`); flag-only write opens (each of O_WRONLY/O_RDWR/O_CREAT/O_TRUNC/
O_APPEND/O_TMPFILE); read-only opens producing no rows; metadata families on success; source/destination ordering
for rename/link (including a two-path call whose *second* path is the null grant); symlink link-location vs target
text; `-y` fd annotations, dirfd annotations, `AT_FDCWD<...>` annotations, and fd registration by an earlier open;
unknown cwd; successful/failed `chdir`/`fchdir`; `fork`/`vfork`/`clone`/`clone3` inheritance and child-vs-parent
cwd; unfinished/resumed reassembly with an interleaved other pid; interleaved pid prefixes; escaped strings (quote,
backslash, `\t`, `\xNN`, octal); truncated/raw paths; first-match §10 precedence for EROFS/EACCES/EPERM/EXDEV;
shared success counts per path (including the same path twice as two targets); unresolved success; own success and
other errors omitted; control exclusion before classification; `CLONE_FS` as a report-only limitation.

**No unit test invokes `strace`, `bwrap` or `sandbox-exec`**, and no test needs a host trace tool: every trace is a
literal text fixture and every ledger is a `tempfile` directory under `TMPDIR`.

**Done as written**, with the choices recorded in `docs/evidence/px8/dev-5-mutation/plan-ambiguities.md`
(13 entries).

### 3.3 The Python code

`anjirlib/core/seat_reports.py`, 618 lines, no process, no socket, no filesystem write:

- `WRITE_SYSCALLS` / `NON_WRITE_SYSCALLS` — the §7 set partitioned; `CLASSES` is exactly the four approved
  classes. There is no violation, gap or completeness class anywhere in the module.
- `parse_trace(lines, *, run, policy) -> (rows, warnings)` — one pass over `(byte offset, text)`: strips the pid
  prefix and optional `-tt` stamp, reassembles `<unfinished ...>`/`<... resumed>` fragments per `(pid, syscall)`,
  parses the call and its result, tracks per-pid cwd/fds/process name, applies `chdir`/`fchdir` only on success,
  copies state to `fork`/`vfork`/`clone`/`clone3` children, names the process from a successful `execve`, and
  classifies each write candidate in §10 order.
- `insert_reports(conn, reports)` — `INSERT OR IGNORE` over the twelve §11 columns.
- `ingest_trace(conn, run)` — reads the run's trace file by bytes, keeps byte offsets across blank/trailing lines,
  inserts, and returns warnings only.
- Helpers: `_decode_string`/`_split_args`/`_token` (C escapes, nesting, `<...>` annotations), `_path_targets`
  (`_TARGETS` per-syscall argument positions and `_FD_TARGETS` descriptor calls), `_resolve` (lexical only — never
  a filesystem lookup), `_under`/`_pattern_re`/`_entry_matches` (a directory entry grants itself and its
  descendants, never a prefix sibling; a pattern's `*` never crosses `/`), `_classify` (the five rules verbatim),
  `_row` (the §11 dict with `detail`), `_parse_result`, `_cwd_change`, `_creation`, `_execve`, `_register_fds`.

Lexical resolution is deliberate: a trace is parsed after the namespace is gone, so no path in it can be
`realpath`'d; §10 says unknown/truncated paths stay raw.

### 3.4 Focused tests, suite, frozen checks

| Command | Result | Evidence |
| --- | --- | --- |
| `U test_seat_reports.py` (final) | `Ran 6 tests`, `OK`, exit 0 | `…-035837Z-U-test_seat_reports-iter10.*` |
| `U test_outbox.py` (frozen F9 whole-suite patch-target scanner) | `Ran 45 tests`, `OK`, exit 0 | `…-035209Z-U-outbox-f9.*` |
| S, brief interpreter 3.12.14 (pre-commit) | **`Ran 833 tests in 192.503s`, `OK`**, exit 0 | `…-035217Z-S-833-precommit.*` |
| S, brief interpreter 3.12.14 (final) | **`Ran 833 tests in 191.783s`, `OK`**, exit 0 | `…-040533Z-S-833-final.*` |
| S, `python3` 3.15.0 | **`Ran 833 tests in 197.254s`, `OK`**, exit 0 | `…-040859Z-S-833-python3.*` |
| S, committed tree (post-commit) | **`Ran 833 tests in 193.681s`, `OK`**, exit 0 | `…-041450Z-S-833-postcommit.*` |
| `scripts/verify_frozen_items.py` | `OK: 15 frozen items byte-identical to e0129c1`, exit 0 | `…-040852Z-frozen-final.*`, `…-041812Z-frozen-postcommit.*` |

`833 = 829 + 4`, exactly the plan's cumulative figure. Discovery: `test_seat_reports.py` went **2 → 6** methods
(`test_trace_syscalls`, `test_trace_paths`, `test_trace_classifier`, `test_trace_interleaving`); every case matrix
is a `subTest` and no other test file changed.

### 3.5 Mutation step

Classification (process §2.3): `seat_reports.py` and `tests/test_seat_reports.py` are **class (b)** by the plan's
own table (plan lines 339 and 347). Task 5 changes **no class-(a) module** — not `db.py`, `seat_runs.py`,
`context.py` or `refresh.py` — so no mutmut run is required and none was made; the manual table applies.

**52 independent edits, 52 killed, 0 survived; 52/52 restores byte-identical; 52/52 reruns exit 0; 52/52 kills
name an assertion.** Counted round `round-5` on the working tree, re-run as `round-6` on the committed tree
`4a1fa9a` with the identical result. Full table: `docs/evidence/px8/dev-5-mutation/DISPOSITIONS.md` §2.
Row coverage: M14 (30), M15 (21), M2b (1).

Earlier rounds are retained and not counted: round-1 had two carrier gaps (`M14-omit-unresolved-success` failed
with an `AttributeError`, `M15r-drop-raw-args` with an `IndexError` — both fixed by asserting the property first),
round-2 had two malformed edits (`IndentationError`), and round-3 found **one real survivor**
(`M15t-silent-missing-trace`: no case covered the "no trace path at all" branch). A new `no-trace-path` subtest
killed it; round-4 subset confirmed, round-5 counts it.

### 3.6 Idempotence check (the plan's "same trace twice")

`test_trace_interleaving` / `_ingest_idempotence`: a four-line literal trace (one `denied`, two `allowed-shared`
targets of one `renameat2`, one `expected-denied`, one `unresolved`) ingested **twice** into one ledger → `5` rows
after the first call, `5` after the second, `COUNT(DISTINCT source_key) = 5`, class multiset unchanged. Removing
the `OR IGNORE` (`M2b-insert-not-ignore`) fails that assertion with `sqlite3.IntegrityError: UNIQUE constraint
failed: seat_write_reports.source_key`.

### 3.7 `/private/tmp/anjir` and `/private/tmp/anjir-ctl` checks

`docs/evidence/px8/dev-5-mutation/anjir-checks.txt` (after the counted round) and `anjir-checks-postcommit.txt`
(after the committed-tree round and the final suite). After every mutation round and after the final suite:
**0 entries below `/private/tmp/anjir` are newer than this run's start (03:30:45Z)**; the 617-path listing hash is
unchanged (`2cb8d190…`); `/private/tmp/anjir-ctl` **does not exist**; no Task-5 fixture name (run id `r-5`,
`seat.sb`, `st.txt`, `*:ctl-*`, any trace fixture) exists under either root.

Two recorded observations, neither a write of this seat:

- `/private/tmp/anjir` is **not empty**: it holds the pm's 2026-10-17 spike trees `s24` and `s29` (617 entries,
  birth times 2026-10-17), the same state Task 4 recorded. The brief's "nothing new" requirement is met (0 newer).
- One direct `/private/tmp` child has a later birth time than this run's start: `/private/tmp/zeb_def_ipc_72767`,
  a **socket** created at 03:58:25Z. It belongs to the host's `zeb` IPC family (~500 pre-existing
  `zeb_def_ipc_*` sockets), has no `lsof` holder, and this module opens no socket; it is not ours. Recorded rather
  than claimed.

## 4. The VPS commands for the pm (not run by me)

Task 5 is `Host: both`. I ran only the Mac steps. Exact VPS commands:

1. **Transfer (pm only, authorized `vps-dev`)**: `git bundle create "$TRANSFER/px8.bundle" HEAD < /dev/null` and
   `scp "$TRANSFER/px8.bundle" "vps-dev:$REMOTE_TRANSFER/" < /dev/null`; on the VPS
   `git -C "$VPS_ROOT" fetch "$REMOTE_TRANSFER/px8.bundle" HEAD < /dev/null` then
   `git -C "$VPS_ROOT" merge --ff-only FETCH_HEAD < /dev/null`. Expected HEAD `9af8d5d` (or the pm's later
   verified commit), matching tree, no merge commit.
2. **Record both interpreters**: `/usr/bin/python3 -V` and the VPS venv `"$PY" -V`.
3. **Focused**: `cd "$VPS_ROOT" && TMPDIR="$VPS_TMPDIR" "$PY" -B -m unittest discover -s tests -t tests -p
   test_seat_reports.py < /dev/null` → expected `Ran 6 tests`, `OK`.
4. **Suite** with `TMPDIR` outside every git tree, on both interpreters:
   `TMPDIR="$VPS_TMPDIR" /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null` and the same with
   `"$PY"` → expected `Ran 833 tests`, `OK`, exit 0 on both. (Task 4's Mac-only native-compile subtest
   `skipTest`s on Linux, so a Linux run may report `skipped=1` and still be `OK`.)
5. **Frozen items**: `"$PY" -B scripts/verify_frozen_items.py < /dev/null` → exit 0, `OK: 15 frozen items`.
6. **Pinned master gate**, from the task worktree root:
   `sh .devrun/px8/pm-master-gate/gate.sh px8 "$PX8_SCRATCH" HEAD 833 < /dev/null` (SCRATCH an existing pm-owned
   directory) → expected `RESULT: pass`, exit 0.
7. **Task 17 only**: the parser's new `execve`/`-s 4096`/marker-append trace shapes remain unspiked
   (`docs/evidence/px8/ba-1-pm-answers.md:13`); real leader identification, long/truncated paths and the append
   marker are hands-on QA items, never Task-5 unit-test requirements.

## 5. Mistakes I made in this run

1. **My first `/private/tmp` check used a wrong epoch constant** (`1760841045` = 2025-10-19), so every entry looked
   "newer" and the output was useless noise. I rewrote the check with the real run start
   (`datetime(2026,10,19,3,30,45,UTC).timestamp()` = `1792380645.0`); the recorded checks are from the corrected
   script (`$TMPDIR/anjir_check.py`).
2. **One shell command wrote a redirect before creating its target directory** (`… > docs/evidence/px8/
   dev-5-mutation/plan-anchors.txt` before `mkdir -p`), and it also carried a stray `mv … /tmp/x` that should never
   have been written. Both failed harmlessly — the redirect errored with "No such file or directory" and the `mv`
   source did not exist, so **nothing was written to `/tmp` or `/private/tmp`** (verified: `/tmp/x` and
   `/private/tmp/x` do not exist). I then created the directory first and re-ran the command cleanly.
3. **Three test expectations were mine to fix, not the code's** (all recorded, and each is now a named property):
   `detail["args"]` cannot be the write-path pair for `*at` calls (they carry `AT_FDCWD` first), so the carrier
   asserts `detail["write_paths"]` plus the absolute entries of `detail["args"]`; the missing-trace case must not
   assert a zero row count on a ledger that already holds rows (it now uses a fresh ledger and a before/after
   count); and a metadata-success matrix must accept *one row per shared target*, not exactly one row.
4. **`M14-omit-unresolved-success` exposed a real product fragility**: after removing rule 4, a `None` path
   reached `_under(..., path)` and raised instead of asserting. I made the rule-5 branch explicitly skip
   unresolved targets (`t[1] is not None`), which is the correct behaviour anyway, and re-ran the edit.
5. **`M15t-silent-missing-trace` survived round 3** — a real carrier gap (no "no trace path at all" case). I added
   the subtest rather than justifying the survivor. The survivor round is retained and not counted.
6. **Two of my mutation edits were syntactically malformed** (they removed only the first line of a two-line
   `return [...]`), which produced `IndentationError` instead of a kill. The driver correctly refused to count them
   (`failed-no-named-assertion`); I rewrote them as whole-statement replacements.

OK
