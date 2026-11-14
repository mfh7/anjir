# PX8 Task 10 — developer report (Pi continuation, area acceptance, all socket/temp fixture migrations)

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 10 (plan lines 176–186). Spec:
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §5 (one write-list / Pi continuation) and §14 (areas,
retention and suite portability), with R4, R16, R17 and AC13, AC14. Start HEAD `5d0a576` (branch `px8`, Task 9
gate `docs/evidence/px8/dev-9-gate.md`). **Task 11 not started.**

Environment measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14** on
`Darwin arm64` (Darwin 27.0.0); `TMPDIR` = `/private/tmp/px8-d10` (the launcher's value, never changed), whose
`realpath + "/"` is **21 bytes**, so the plan's socket budget (`≤43`) holds and every fixture endpoint is
byte-checked (42/43/9/51/103) before any bind. `git -C "$TMPDIR" rev-parse --show-toplevel` → rc 128 (outside
every git tree). Every command is a `<UTC ts>-<label>.{cmd,out,err}` triple under `.devrun/px8/dev/` (175 files)
with its exit code in the `.cmd` file; test, mutation and loop commands run through a
`perl -e 'alarm …'` wall-clock bound (`.devrun/px8/dev/run.sh`). Mutation scratch is
`docs/evidence/px8/dev-10-mutation/` plus `$TMPDIR/mut10`, `$TMPDIR/seat-area`.

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `52789a2` | `feat(px8): retain Pi sessions and migrate suite temp paths` | the plan's Task-10 expected subject. `seat_runner.py` (`resolve_pi_session`, the pre-`expand_policy` resume wiring, the new `pi-session` creation, `_execute`'s `PI_SESSION_DIR`), `seat_recorder.py` (`--resume-run` in the payload, a malformed-id refusal), `cli/main.py` (single-occurrence `--resume-run` + dispatch), `tests/support.py` (the four fixture helpers), and the five migrated socket-fixture modules plus `test_seat_sandbox.py`'s positive coupling subtests |
| `f0e348a` | `docs(px8): Task 10 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-10-mutation/` (`DISPOSITIONS.md`, `edits.json`, `mutate.py`, `runs/` with every `.saved`/`.mut.err`/`.rerun.err`/`SUMMARY-manual.jsonl`, `plan-ambiguities.md`, `anchors.txt`, `methods.txt`) |
| `03ce2e3` | `docs(px8): Task 10 process and /private/tmp checks` | `docs/evidence/px8/dev-10-mutation/process-and-tmp-checks.txt` |
| `7208efb` | `docs(px8): Task 10 final loop and tmp checks` | the appended final-state section of the same file |
| `e344fdb` | `docs(px8): Task 10 flake disclosure` | the pre-existing Task-9 `test_s14_signal_forwarding` flake disclosure (§7a), reproduced at baseline `5d0a576` |
| `199a9d3` | `docs(px8): Task 10 later tmp observation` | the later `/private/tmp` observation (other seats' TMPDIRs removed by the pm, new hourly IPC sockets, `px8-d10` still present) |
| *(branch tip)* | `docs(px8): Task 10 development report` | this report (`DONE.md`); a report cannot name its own sha, so the tip is identified by its subject — `git log --oneline -1` |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's own
brief, not committed). `.devrun/` is git-ignored, so `.devrun/px8/progress.md` and `.devrun/px8/plan-ambiguities.md`
are clone-local. `git show --stat` for `f0e348a`/`03ce2e3`/`7208efb`/`e344fdb`/`199a9d3` lists only `docs/evidence/…` — the code commit's
tree is the tree measured by the final suite, both 30× loops and every mutation row (verified by
`shasum -a 256 -c` of the eleven changed files against the hashes recorded before the loops: all `OK`).

## 2. Step 1 — full suite first, before any change

`.devrun/px8/dev/20261020T160227Z-S-849-baseline.*`: **`Ran 849 tests in 348.428s`, `OK`, exit 0** — the brief's
expected `Ran 849`, `OK`.

## 3. Task-10 steps, one by one

### 3.1 The three failing methods first (red), then `resolve_pi_session` and `--resume-run`

Exactly three new methods, all in `tests/test_seat_runner.py` as the count inventory requires:

- `AreaLifecycleTest.test_area_lifecycle` — two projects → two canonical areas (`<area_root>/<p8>/<run>`), the
  `alpha-00`/`beta-000` prefix split, uid/0700 on the area and its prefix, real (non-symlink) ancestors, unsafe
  prefixes refused (`""`, `../x`, `/abs/path`, `a/b`, `..`, `.`, `a\b`, `a\nb`, `a b`, `a\x00b`, `-lead`),
  exclusive-mkdir collision (marker kept, never reused, a second run id still created), symlinked and
  foreign-owned ancestor refusals (patched `_owner_uid`), and the stored row's full project id / own run id /
  area basename.
- `PiContinuationTest.test_pi_continuation` — a new Pi run stores `<area>/pi-session` and grants no `resume`;
  A→B→C all at A's stored directory with only `resume` granted (never B's own area); missing/empty/foreign
  project/foreign seat/active/non-Pi/moved/no-jsonl resumes all refuse with one ended refusal row, no spawn and no
  harness sentinel; conflicting `-r`/`--resume`/`--session-dir=`/`-rc`, `-c` without resume, resume without `-c`
  and a `PI_SESSION_DIR` redirect all refuse.
- `SuiteTmpdirTest.test_suite_tmpdir` — TMPDIR outside every git tree; the 42-byte production area and its
  43-byte trailing-slash form; `realpath(TMPDIR)+"/"` ≤ 43; an outside-seat component ≤ 9 bytes and endpoint
  ≤ 103; an over-budget path refused by `fixture_socket` **and** by `_PiInjector` (nothing bound); the five named
  fixtures keep the area and remove only their owned children/files; and a source assertion that the five
  modules have no `mkdtemp(dir="/tmp"`, no incidental bind skip, and a byte-checked bind.

Red state, honestly recorded: `U test_seat_runner.py` first failed with **`Ran 10 … OK`** (the methods were not yet
in the file because of an insertion mistake, §11.1), then with the methods present and only the fixtures migrated:
`Ran 13 tests`, **`FAILED (failures=4, errors=3)`** — the three new methods fail on the missing
`resolve_pi_session`/`pi-session` behaviour and on the five un-migrated sites
(`.devrun/px8/dev/20261020T170152Z-U-runner-red10b.err`). After the product change and the fixture migrations the
same command is green (`20261020T173307Z-U-runner-10i`, `Ran 13 … OK`).

`resolve_pi_session(conn, payload, area) -> str | None` returns `None` for a new session and the **stored**
directory for a continuation, raising `AnjirError(2)` for every bad case (no row, non-Pi, foreign
project/slice/seat, not ended, refusal kind, empty/relative stored path, missing or symlinked directory, no
regular `*.jsonl`). `_execute` calls it with a short-lived read connection **before** `expand_policy`, so only that
directory becomes the single `resume` grant, and the same value drives `PI_SESSION_DIR` and the row's
`pi_session_dir`. `--resume-run` is a single-occurrence append option (`--resume-run given twice` → exit 2) whose
malformed value is refused in `run_seat` before any request.

### 3.2 The external-write audit table, before any fixture edit

`.devrun/px8/facts/task-10/external-writes.md` (clone-local; the audit command's raw output is
`.devrun/px8/dev/20261020T170934Z-audit-rg2.out`, 877 matching lines). It classifies every match of the plan's
`rg` command plus the setup/cleanup helpers it calls into **actual write** (A: the seven sites that left `$TMPDIR`
— the three `mkdtemp(dir="/tmp", prefix="anjir-pi-")` set-ups and the four socket binds with skip branches;
B: the sites already rooted at `$TMPDIR`/the copy), **reference-only/mocked path** (C: DB values, brief tokens,
parser fixtures, tmux `-S` arguments, production-path text) and names each actual site's new owned root and
cleanup. `tests/support.py:420`'s `/tmp/anjir-vbase-*.sock` is reference-only (a `sessions.socket` value, never
bound) and is left alone because the plan forbids changing `tests/support.py` git ceilings/project snapshots.
The plan-2 static index is not treated as a complete dynamic proof; this table was re-derived here.

### 3.3 The fixture migrations (no method added or removed)

| file | method / helper | old | new |
| --- | --- | --- | --- |
| `test_pi_adapter.py` | `PiBase.setUp` | `mkdtemp(dir="/tmp", prefix="anjir-pi-")` + `rmtree(root)` | `fixture_root(self, "pi-adapter")` (run area in a seat, byte-checked mkdtemp outside), `self.dir = fixture_child(self, self.root, "pi", <nid>)`, cleanup per owned child only |
| `test_pi_adapter.py` | `_PiInjector.__init__` | `self._srv.bind(path)` with the caller's skip | `self._srv.bind(fixture_socket(path))` — a bind failure fails |
| `test_pi_adapter.py` | `PiBase.server` | `try: srv.bind(path) except PermissionError: skipTest` | `srv.bind(fixture_socket(path))` |
| `test_pi_adapter.py` | `PiBase.injector` | `try: _PiInjector(path) except PermissionError: skipTest` | `_PiInjector(fixture_socket(path))` |
| `test_send.py` | `TestPiSend.setUp` | `mkdtemp(dir="/tmp", prefix="anjir-pi-")` + `rmtree` | `fixture_root(self, "pi-send")` + distinct nid `…79e` + `fixture_child` |
| `test_pi_register.py` | `PiRegBase.setUp` | `mkdtemp(dir="/tmp", prefix="anjir-pi-")` + `rmtree` | `fixture_root(self, "pi-register")` + distinct nid `…79f` + `owned_dir()` helper |
| `test_pi_register.py` | `PiRegBase.facts/events` | `os.path.join(self.root, "pi", nid)` | `self.owned_dir(nid)` (owned-child cleanup) |
| `test_pi_register.py` | `test_p13_views` | `try: _PiInjector(endpoint) except PermissionError: skipTest` | `_PiInjector(fixture_socket(endpoint))` |
| `test_adapters.py` | `test_claude_deliver_over_socket` | `/tmp/anjir-test-<pid>.sock` + `try/except PermissionError/skipTest` | `fixture_socket(os.path.join(fixture_root(self, "adapters"), "deliver.sock"))`, plain `bind`, per-file `addCleanup` |
| `test_verdicts.py` | `test_liveness_for_orphans` | `/tmp/anjir-b2b-<pid>.sock` + `try/except PermissionError/skipTest` | `fixture_socket(os.path.join(fixture_root(self, "verdicts"), "orphan.sock"))`, plain `bind`, existing per-file cleanup kept |
| `test_seat_sandbox.py` | `test_harness_options` (subtests only) | — | positive `-c`/`--continue` coupling, `-cp` allowed without a resume id, and the `resume` grant equals the stored directory / absent for a new run |

Removed `PermissionError` skip branches (5): `test_adapters.py:76-78`, `test_verdicts.py:171-173`,
`test_pi_adapter.py:164-167` (`server`), `test_pi_adapter.py:201-202` (`injector`), `test_pi_register.py:420-421`
(`test_p13_views`). `_PiInjector.__init__`'s docstring note that a bind failure is "the caller's skip" is gone
too. Two unrelated skips remain on purpose: `test_p03_liveness`'s pid-reuse guard and its root-euid guard.

**`tests/test_adapters.py:71-78` — exact lines changed** (the brief asks for this explicitly). `git diff -U0`:
old line 72 `path = os.path.join("/tmp", f"anjir-test-{os.getpid()}.sock")` became three lines — a two-line
comment (new 72–73) and `path = fixture_socket(os.path.join(fixture_root(self, "adapters"), "deliver.sock"))`
(new 74); old lines 74–78 (`try: srv.bind(path)` / `except PermissionError:` / `srv.close()` / `skipTest(...)`)
became `srv.bind(path)` and one `addCleanup` lambda (new 76–77). Everything from the old line 79
(`srv.listen(1)`) to the end of the method is byte-identical (new 78–89), so the merge with `02f2500` touches only
that first block.

### 3.4 The `U` runs, M21, the frozen checks

`U` results at final bytes (`.devrun/px8/dev/20261020T214221Z-U-seven-at-final.*`): `test_seat_runner.py` 13 OK,
`test_seat_sandbox.py` 9 OK, `test_pi_adapter.py` 14 OK, `test_send.py` 39 OK, `test_pi_register.py` 5 OK,
`test_adapters.py` 31 OK, `test_verdicts.py` 33 OK. In-seat runs of the same five fixture files with
`ANJIR_SEAT_RUN` + `TMPDIR` set (`.devrun/px8/dev/20261020T172823Z-U-seat-all5.*`, `…U-seat-*.err`) are green and
leave the area empty afterwards. Frozen:
`"$PY" -B scripts/verify_frozen_items.py` → `OK: 15 frozen items byte-identical to e0129c1`, exit 0
(`20261020T205313Z-frozen-final-10.out`).

## 4. Method-identity table (count before/after per touched test file)

`docs/evidence/px8/dev-10-mutation/methods.txt` (AST scan of class-level `test_*` methods, `5d0a576` vs final):

| test file | HEAD | now | added | removed |
| --- | --- | --- | --- | --- |
| `tests/test_seat_runner.py` | 10 | 13 | `AreaLifecycleTest.test_area_lifecycle`, `PiContinuationTest.test_pi_continuation`, `SuiteTmpdirTest.test_suite_tmpdir` | – |
| `tests/test_seat_sandbox.py` | 9 | 9 | – | – |
| `tests/test_pi_adapter.py` | 14 | 14 | – | – |
| `tests/test_send.py` | 39 | 39 | – | – |
| `tests/test_pi_register.py` | 5 | 5 | – | – |
| `tests/test_adapters.py` | 31 | 31 | – | – |
| `tests/test_verdicts.py` | 33 | 33 | – | – |
| `tests/support.py` (helpers) | – | – | – | – |
| **total** | **141** | **144** | **+3** | **0** |

## 5. External-write audit summary

- Actual writes that left `$TMPDIR` before this task: **7 sites** (3 `mkdtemp(dir="/tmp", prefix="anjir-pi-")`
  set-ups, 4 socket binds with skip branches). All migrated; **none remains**.
- Actual writes already inside `$TMPDIR`/the copy: 15 `TemporaryDirectory()`/`mkdtemp()` sites plus the 4
  `.devrun/…` parents and the `SandboxTest` patched roots — unchanged, no change needed.
- Reference-only/mocked paths: 11 groups (DB values, brief/facts tokens, parser/trace fixtures, tmux `-S`
  arguments, production-path text, `expanduser` assertions) — no filesystem effect.
- Dynamic proof (stronger than the plan's static requirement): a python `lstat` snapshot of `/private/tmp`
  before and after a full suite run (`20261020T195603Z-S-delta-probe`, `Ran 852 OK`) shows **`added: []`,
  `removed: []`** — after this change a full suite run creates nothing new anywhere under `/private/tmp` outside
  the run's own TMPDIR (no stale `anjir-pi-*` or `anjir-test-*.sock`).
- New actual sites that were **not** migrated and why: none. `test_suite_tmpdir` covers the five known sites; the
  plan leaves the full in-seat inventory to Tasks 16/17's S.

## 6. Mutation table (M21, class (b))

Driver `mutate.py`, edits `edits.json`, raw runs `runs/`, one summary row each in `runs/SUMMARY-manual.jsonl`.
One independent edit at a time, focused `U` command, restore by file write, byte-equality check, identical passing
rerun. Final pass on the final bytes: `.devrun/px8/dev/20261020T181957Z-M21-final-a`,
`20261020T183206Z-M21-final-b`, `20261020T184429Z-M21-final-c` — **22 edits, 22 kills, 0 survivors, 0 timeouts,
0 `failed-no-named-assertion`, every `restore_equal=True`, every `rerun_rc=0`.** Every `target` in `edits.json`
matches `git ls-files` byte-exact (checked in this run).

| id | target | property | killed by |
| --- | --- | --- | --- |
| `M21-omit-socket-budget` | `tests/support.py` | 103-byte `sun_path` check | `test_suite_tmpdir` over-budget subtest |
| `M21-unsafe-prefix` | `seat_runner.py` | `area_path` prefix validation | `test_area_lifecycle` prefix matrix (13 assertion lines) |
| `M21-mkdir-collision` | `seat_runner.py` | exclusive `os.mkdir` | `test_area_lifecycle` collision subtest |
| `M21-ancestor-owner` | `seat_runner.py` | foreign-owner ancestor refusal | `test_area_lifecycle` patched `_owner_uid` subtest |
| `M21-ancestor-symlink` | `seat_runner.py` | symlinked ancestor refusal | `test_area_lifecycle` symlink subtest |
| `M21-area-mode` | `seat_runner.py` | mode 0700 (mkdir mode + trailing chmod) | `test_area_lifecycle` mode assertions |
| `M21-suite-tmpdir-inside-git` | `test_seat_runner.py` | TMPDIR outside every git tree | `test_suite_tmpdir` outside-git subtest |
| `M21-resume-uses-own-area` | `seat_runner.py` | A→B→C at A's stored directory | `test_pi_continuation` A→B→C subtest |
| `M21-resume-accept-empty` | `seat_runner.py` | empty/relative stored path refusal | `test_pi_continuation` empty subtest |
| `M21-resume-accept-foreign` | `seat_runner.py` | ended same-project/slice/seat Pi row | foreign/active/non-Pi subtests |
| `M21-resume-accept-moved` | `seat_runner.py` | moved (Trash) directory refusal | moved-directory subtest |
| `M21-resume-accept-no-jsonl` | `seat_runner.py` | at least one regular `*.jsonl` | no-jsonl subtest |
| `M21-pi-cleanup-deletes-area` | `tests/support.py` | cleanup removes only the owned child | `test_suite_tmpdir` retained-area subtest |
| `M21-extra-random-parent` | `tests/support.py` | the area itself is the in-seat root | retained-area subtest |
| `M21-pi-adapter-hardcoded-tmp` | `test_pi_adapter.py` | `PiBase` root not under `/tmp` | `test_suite_tmpdir` source subtest |
| `M21-pi-send-hardcoded-tmp` | `test_send.py` | `TestPiSend` root not under `/tmp` | source subtest |
| `M21-pi-register-hardcoded-tmp` | `test_pi_register.py` | `PiRegBase` root not under `/tmp` | source subtest |
| `M21-adapters-hardcoded-tmp` | `test_adapters.py` | adapters socket not under `/tmp` | method-source subtest |
| `M21-verdicts-hardcoded-tmp` | `test_verdicts.py` | verdicts socket not under `/tmp` | method-source subtest |
| `M21-adapters-restores-skip` | `test_adapters.py` | no incidental bind skip | method-source subtest |
| `M21-verdicts-restores-skip` | `test_verdicts.py` | no incidental bind skip | method-source subtest |
| `M21-adapter-bind-unchecked` | `test_pi_adapter.py` | injector re-checks the budget | over-budget `_PiInjector` subtest |

Two rows survived on the first pass and were killed by strengthening, not by a disposition: `M21-area-mode`
(first edit only changed the mkdir mode, which the trailing `chmod` re-imposed — widened to both sites) and
`M21-adapter-bind-unchecked` (no carrier passed an over-budget path through the injector — `test_suite_tmpdir`
now does). One row first reported `failed-no-named-assertion` (`M21-resume-accept-moved`): the missing-directory
check let `FileNotFoundError` escape, so `refused()` now fails a named assertion when any exception escapes; the
mutant's `os.path.isdir` removal is what that assertion catches. All in `DISPOSITIONS.md`.

## 7. Process and `/private/tmp` checks

`docs/evidence/px8/dev-10-mutation/process-and-tmp-checks.txt` (recorded after the final suite, the mutation run
and both 30× loops, and again after the final reruns):

- `pgrep -fl px8-d10` → **none**; `ps -axo …` filtered to this copy/TMPDIR shows only this seat's own
  launcher/CLI/`pi` (the run operator), no test fixture. Every fixture process, group and thread is stopped and
  joined by its own test with a bounded timeout.
- Direct `/private/tmp` entries newer than the run baseline: 9, **none owned by this run** — `px8-d10` (this run's
  TMPDIR), `zeb_def_ipc_*` (another session's hourly Zebra/ABAP IPC sockets), `jiti`/`codex-daemon-501`/
  `claude-501`/`cc-socks` (the current user's harness scratch dirs, excluded by process §2.6) and `basechk`
  (another seat's probe tree, already named pre-existing in `dev-8-mutation/tmpcheck.txt`). Proof: every `/tmp`
  path named by a recorded command is under `$TMPDIR` (`grep -h "^cmd=" … | grep -oE "(/private)?/tmp[^ \"']*"`),
  and the before/after snapshot delta across a full S run shows no added or removed direct entry.
- `/private/tmp/anjir`: only the pre-existing `s24`, `s29`; **no** entry newer than the baseline.
- `/private/tmp/anjir-ctl`: **does not exist**.
- BSD `find -newermt` cannot parse the ISO-Z form and its silence is not evidence, so the scan is an explicit
  python `lstat`/`scandir` snapshot (`$TMPDIR/tmpsnap.py`, before/after JSON under `$TMPDIR`).

## 7a. Pre-existing Task-9 signal-test flake (disclosed, not caused by Task 10)

One pass of the required process loop hit `ERROR: test_s14_signal_forwarding` (`subprocess.TimeoutExpired` after
15 s on its two-signal subtest). Evidence that it predates this task:

- The same subtest fails at **baseline `5d0a576`** (the Task-9 tip) in a `--no-hardlinks` clone under `$TMPDIR`
  (`$TMPDIR/base5d0a576`, first run of `$TMPDIR/flakebase.sh`, `fb.1.err`, the same `TimeoutExpired`).
- Task 10's `seat_runner.py` diff contains **no** cancel/reader/signal/`_reply`/lock line (`git diff 5d0a576..HEAD`
  filtered on those words is empty); the change is `resolve_pi_session`, its pre-`expand_policy` call (guarded by
  `harness == "pi"`) and the `<area>/pi-session` creation.
- The failing test drives harness **`claude`**, so it never reaches any Task-10 line.
- After the flake: 30 consecutive file runs of `test_seat_runs_process.py` were green (`$TMPDIR/filehunt.sh`,
  0 failures in 30) and 40 consecutive `-k test_s14_signal_forwarding` runs were green (`$TMPDIR/s14hunt.sh`,
  40/40). Both required 30× loops were then re-run green at the final HEAD (§8).

No Task-10 code or test change was made in response: the test belongs to Task 9 and is outside this task's scope,
so it is disclosed here for the pm (with the raw outputs under `$TMPDIR` and the summary in
`docs/evidence/px8/dev-10-mutation/process-and-tmp-checks.txt`) rather than silently patched.

## 8. The 30× loops

Each invocation has its own `perl -e 'alarm 900 …'` bound and the loop runs in its own command
(`$TMPDIR/loop30.sh`, one line per run with its rc and `OK`/`FAILED`). Run **after the final change** and then
re-run at the final HEAD `7208efb` (because an evidence commit followed the first pass):

- `test_seat_runner.py`: **30/30 `rc=0`**, `Ran 13 tests … OK` each time, 43–48 s per run —
  `.devrun/px8/dev/20261020T202607Z-loop30-runner-final.out` and (at final HEAD)
  `…-loop30-runner-at-final-head.out`.
- `test_seat_runs_process.py`: **30/30 `rc=0`**, `Ran 12 tests … OK` each time, 23–29 s per run —
  `…-loop30-process-final.out` and `…-loop30-process-at-final-head.out`.

Re-run again at HEAD `e344fdb` (after the flake-disclosure commit) on the identical bytes:

- `test_seat_runner.py`: **30/30 `rc=0`**, `Ran 13 … OK` — `…-loop30-runner-head2.out`.
- `test_seat_runs_process.py`: **30/30 `rc=0`**, `Ran 12 … OK` — `…-loop30-process-head2.out`.

Both 30× loops are green at the final HEAD. One **earlier** pass of the process loop (run 13 of
`…-loop30-process-at-report`) failed `test_s14_signal_forwarding`; that is a pre-existing Task-9 flake, disclosed
and evidenced in §7a below and in `process-and-tmp-checks.txt` — it reproduces at baseline `5d0a576`, the failing
test drives harness `claude` (so it never reaches any Task-10 line), and 30 consecutive file runs plus 40
consecutive `-k test_s14_signal_forwarding` runs were green afterwards. No Task-10 code or test was changed for
it. The eleven changed files' SHA-256 values were re-verified `OK` after every loop pass and after each suite.

## 9. Final test count and suite result

- `S` = `"$PY" -B -m unittest discover -s tests -t tests < /dev/null`:
  - foreground on the committed bytes: `20261020T202607Z-S-852-foreground` → **`Ran 852 tests in 351.731s`,
    `OK`**, exit 0;
  - at final HEAD, foreground: `20261020T213000Z-S-852-at-final-head` → **`Ran 852 tests in 350.297s`, `OK`**;
  - at final HEAD, as the gate's non-interactive background job
    (`sh -c 'perl -e alarm… S > "$TMPDIR/…" 2>&1 < /dev/null & pid=$!; wait "$pid"'`):
    `…-S-852-bgjob-at-final-head` → **`Ran 852 tests in 329.025s`, `OK`**, exit 0.
  - at HEAD `e344fdb`, foreground: `20261021T000401Z-S-852-head2` → **`Ran 852 tests in 351.742s`, `OK`**;
    and as the gate's background-job form: `…-S-852-bgjob-head2` → **`Ran 852 tests in 343.854s`, `OK`**, exit 0;
  - (earlier on the intermediate tree: `20261020T171531Z-S-852-pre`, `Ran 852 … OK`; `20261020T185658Z-S-852-final`,
    `Ran 852 … OK`.)
- Expected count per plan: **852** (`849 + 3`). Frozen checks: `OK: 15 frozen items byte-identical to e0129c1`.

## 10. VPS commands for the pm (Task 10 is "Host: both")

The pm runs these on the VPS as user `dev` (no sudo, no network installs), from the `px8` worktree at the Task-10
commits, with a short isolated TMPDIR it creates (e.g. `/tmp/px8-d10v`, mode 0700). **The VPS TMPDIR must satisfy
`len(realpath(TMPDIR) + "/") ≤ 43` bytes** (the plan's §"Command convention" cap; e.g. `/tmp/px8-d10v/` is 15
bytes) so the 42/43-byte production area budget and the 9-byte-component/51-byte-suffix/103-byte endpoint budget
hold on that host too. `test_suite_tmpdir` asserts both from the live TMPDIR, so a longer path fails the suite by
design rather than being silently substituted.

```sh
PY=python3                    # the VPS brief interpreter (record `"$PY" -V`)
ROOT=$(git rev-parse --show-toplevel)
export TMPDIR=/tmp/px8-d10v   # created by the pm, mode 0700, outside every git tree
U() { "$PY" -B -m unittest discover -s tests -t tests -p "$1" < /dev/null; }

# 0. budget probes: TMPDIR realpath + "/" <= 43 bytes, outside every git tree, and a fixture endpoint <= 103
"$PY" -B -c 'import os; p=os.path.realpath(os.environ["TMPDIR"]).rstrip("/")+"/"; print(len(os.fsencode(p)), p); assert len(os.fsencode(p)) <= 43'
git -C "$TMPDIR" rev-parse --show-toplevel || echo "outside every git tree (rc=$?)"
"$PY" -B -c 'import os,tempfile; d=tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"]); p=os.path.join(d,"pi","anjir.sock"); print(len(os.fsencode(p)), p); assert len(os.fsencode(p)) <= 103; os.rmdir(d)'

# 1. the seven focused suites (expect 13 / 9 / 14 / 39 / 5 / 31 / 33 tests, OK)
for f in test_seat_runner.py test_seat_sandbox.py test_pi_adapter.py test_send.py test_pi_register.py \
         test_adapters.py test_verdicts.py; do
  perl -e 'alarm shift; exec @ARGV' 900 "$PY" -B -m unittest discover -s tests -t tests -p "$f" < /dev/null || echo "FAILED $f"
done

# 2. the five migrated fixtures INSIDE a seat (ANJIR_SEAT_RUN + TMPDIR): the run area is the socket root,
#    and the area must still be there (and empty of owned children) afterwards
mkdir -p "$TMPDIR/seat-area" && chmod 700 "$TMPDIR/seat-area"
for f in test_pi_adapter.py test_send.py test_pi_register.py test_adapters.py test_verdicts.py; do
  perl -e 'alarm shift; exec @ARGV' 900 env ANJIR_SEAT_RUN=r-000000000000 TMPDIR="$TMPDIR/seat-area" \
    "$PY" -B -m unittest discover -s tests -t tests -p "$f" < /dev/null || echo "FAILED (in-seat) $f"
done
ls -A "$TMPDIR/seat-area"   # expect empty: cleanup removed owned children only, never the area
rmdir "$TMPDIR/seat-area"

# 3. the two 30x loops (expect 30/30 rc=0 each) — one command each, never one aggregate timeout
for f in test_seat_runner.py test_seat_runs_process.py; do
  i=1; while [ "$i" -le 30 ]; do
    perl -e 'alarm shift; exec @ARGV' 900 "$PY" -B -m unittest discover -s tests -t tests -p "$f" < /dev/null > "$TMPDIR/$f.$i.out" 2>&1
    printf 'run %02d %s rc=%s %s\n' "$i" "$f" "$?" "$(grep -E '^(OK|FAILED)' "$TMPDIR/$f.$i.out" | tail -1)"
    i=$((i+1))
  done
done

# 4. the manual mutation rows M21 (expect 22 rows "-> killed", every restore_equal=True)
perl -e 'alarm shift; exec @ARGV' 7200 "$PY" -B docs/evidence/px8/dev-10-mutation/mutate.py \
  docs/evidence/px8/dev-10-mutation/edits.json "$TMPDIR/mut10" < /dev/null
"$PY" -c 'import json,sys; [print(r["id"], r["status"], r["restore_equal"]) for r in (json.loads(l) for l in open(sys.argv[1]))]' \
  "$TMPDIR/mut10/SUMMARY-manual.jsonl"
git status --short   # every mutated file restored; only untracked TMPDIR output is new

# 5. the full suite twice (foreground, then the gate's background-job form) and the frozen checks
perl -e 'alarm shift; exec @ARGV' 2400 "$PY" -B -m unittest discover -s tests -t tests < /dev/null   # Ran 852, OK
sh -c "perl -e 'alarm shift; exec @ARGV' 2400 $PY -B -m unittest discover -s tests -t tests > \"$TMPDIR/S-bg.out\" 2>&1 < /dev/null & pid=\$!; wait \$pid"   # rc=0
grep -E '^Ran 852|^OK$' "$TMPDIR/S-bg.out"
"$PY" -B scripts/verify_frozen_items.py < /dev/null   # OK: 15 frozen items

# 6. process and /tmp checks (expect no fixture process, nothing new under /tmp outside the VPS TMPDIR)
pgrep -fl "px8-d10v" | grep -v pgrep || echo "(no fixture process alive)"
ls -1 /tmp/anjir 2>/dev/null; ls -ld /tmp/anjir-ctl 2>/dev/null || echo "(no /tmp/anjir-ctl)"
"$PY" -B -c 'import os,time; b=time.time(); print(sorted(e.name for e in os.scandir("/tmp") if e.stat(follow_symlinks=False).st_mtime >= b-86400))'
```

Note for the VPS run: the migrated fixtures never start `sandbox-exec`, `bwrap`, `strace`, the real daemon or the
production endpoint; every backend/process edge is a Python double, so these commands are safe inside the pm's own
seat. A fixture bind failure is now a **test failure**, not a skip, on both hosts.

## 11. Writes outside the copy and `TMPDIR`

**None.** Every scratch file, directory, script, redirect and socket of this run is under `/private/tmp/px8-d10`
(`mut10/`, `seat-area/`, `loop30.sh`, `tmpsnap.py`, `before*.json`, `after*.json`, `S-bg*.out`, `loop-*.out`) or
inside the copy (`.devrun/px8/`, `docs/evidence/px8/dev-10-mutation/`). No `/tmp` redirect, no `cp` to `/tmp`, no
empty directory created there; the checks are §7's `lstat` scan, the before/after snapshot delta, and the
"every `/tmp` path named by a recorded command" grep. Nothing under `~/work`, `~/.anjir` (the interpreter was
executed, nothing else read or written), `~/.pi`, `~/.claude*`, `~/.codex`, `~/.cache` was read or written by me;
no live anjir/Pi session was touched; no network; nothing installed; no sudo. The only files outside the copy and
TMPDIR that changed are the harness's own scratch entries the current user's session writes anyway
(`/private/tmp/claude-501/…`, `/private/tmp/cc-socks`, `/private/tmp/jiti`, `/private/tmp/codex-daemon-501`) —
not writes of mine, and excluded by process §2.6.

## 12. Mistakes made in this run

1. **A botched test insertion.** My first edit wrote the three new test classes as a `NEW = r'''…'''` string
   literal instead of real code, so `U test_seat_runner.py` ran 10 tests and passed. I noticed because the count
   did not move, removed the two wrapper lines, and re-ran; the red run (`Ran 13`, 4 failures + 3 errors) is the
   one recorded in §3.1.
2. **Three test-side bugs found by the red runs and fixed before the product change:** a symlink fixture used
   `"symlink-prefix"` (9 characters) while the area prefix is the first 8, so the collision was never exercised; a
   two-project assertion compared the area *roots* (which are shared by design) instead of the project-prefix
   directories; and a sentinel assertion required the sentinel file to be empty rather than unchanged, which
   fails on the second subtest after the first one ran the harness.
3. **`resolve_pi_session` first returned `None` for an empty stored path**, so the "empty directory" row was
   accepted. The refusal matrix caught it; the check now refuses empty and relative paths with their own sentence.
4. **The moved-directory mutant exposed an escape.** With `os.path.isdir` removed, `listdir` raised
   `FileNotFoundError` out of `handle_request` instead of producing a refused frame. The product path was already
   correct, but the carrier now fails a named assertion on any escaping exception, so the mutant is killed by the
   assertion it should be.
5. **Two M21 rows survived the first pass** (`M21-area-mode`, `M21-adapter-bind-unchecked`) because the edit or
   the carrier was too narrow. I widened the edit to both mode sites and strengthened `test_suite_tmpdir` to call
   `_PiInjector` with an over-budget path, then re-ran the **whole** set on the final bytes instead of editing a
   disposition.
6. **A `fixture_root` API mistake.** My first in-seat branch created `<area>/<tag>` children, which contradicts
   spec §14's "use the run area itself". I rewrote it so the area is the root, with `fixture_child` providing the
   per-fixture owned `pi/<nid>` subtree and per-file cleanup for the single-socket fixtures; the M21 row
   `M21-extra-random-parent` pins that.
7. **An evidence commit after the loops.** I committed `process-and-tmp-checks.txt` after the first green 30×
   loops. Because the brief forbids changing anything after the loops without rerunning them, I re-ran both 30×
   loops and the foreground and background-job suites at the final HEAD `7208efb`; §8/§9 report those results and
   the SHA-256 check that the eleven changed files are the bytes that were looped.
8. **A required loop pass failed once** (`test_s14_signal_forwarding`, a pre-existing Task-9 flake). I did not
   patch the Task-9 test inside this task: I reproduced it at baseline `5d0a576`, showed the failing test never
   reaches a Task-10 line, recorded 30 + 40 green consecutive runs afterwards, re-ran both required 30× loops and
   the suite at the final HEAD, and disclosed it in §7a for the pm to schedule as its own task if it wants a fix.
9. **`find -newermt` on BSD silently matches everything** for the ISO-Z timestamp I first used. I replaced it
   with an explicit python `scandir`/`lstat` snapshot and said so in the evidence file, so the pm does not read
   `find`'s silence as proof.

## Verdict

Task 10's Mac steps are done as the plan says (with the recorded choices in
`docs/evidence/px8/dev-10-mutation/plan-ambiguities.md`, consistent with the earlier `plan-ambiguities.md`
files): the three new methods are `test_area_lifecycle`, `test_pi_continuation` and `test_suite_tmpdir`,
`resolve_pi_session` plus a single-occurrence `--resume-run` wire the stored effective Pi session directory
(A→B→C at A) and refuse every bad continuation, the external-write audit is recorded before the fixture edits, the
five named socket/temp fixtures are migrated with their incidental `PermissionError` skips removed and no method
added or removed, M21 is 22/22 killed with byte-equal restores, the frozen checks pass, the final suite is
**852 OK** foreground and as a background job, and both 30× loops are 30/30 at the final HEAD. No fixture process
is alive and nothing new exists directly under `/private/tmp` (other than this run's `px8-d10`), under
`/private/tmp/anjir` (other than the pre-existing `s24`, `s29`) or `/private/tmp/anjir-ctl`; a full suite run adds
nothing at all under `/private/tmp` outside `TMPDIR`. The VPS half is handed to the pm in §10.

OK
