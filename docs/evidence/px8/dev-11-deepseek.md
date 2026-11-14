# PX8 Task 11 — suppress seat hooks before any input or state access

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 11 (plan lines 188–197). Spec:
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §13 (PM launcher and hook boundary), with **R15** and
**AC12**. Start HEAD `15d31c0` (branch `px8`, Task 10 gate `docs/evidence/px8/dev-10-gate.md`). **Task 12 not
started.** Host: **both** — the Mac steps are done here; §VPS below lists the exact commands the pm runs.

Environment measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14** on
`Darwin arm64`; `TMPDIR` = `/private/tmp/px8-d11` (the launcher's value, never changed), `realpath + "/"` =
**21 bytes** (≤ the plan's 43-byte socket budget); `git -C "$TMPDIR" rev-parse --show-toplevel` → rc 128
(outside every git tree). Every command is a `<UTC ts>-<label>.{cmd,out,err}` triple under `.devrun/px8/dev/`
(42 `.cmd` files) with its exit code in the `.cmd` file, and every test, mutation, loop and suite command ran
under a `perl -e 'alarm …'` wall-clock bound with `< /dev/null` (`.devrun/px8/dev/run.sh`).

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `c0505f3` | `fix(px8): make seat hooks silent state-free noops` | the plan's Task-11 expected subject. `anjirlib/cli/main.py` (the early guard), `anjirlib/core/handoffs.py` (`session_start_main`), `anjirlib/core/outbox.py` (`codex_stop`), `tests/support.py` (the two shared poison doubles), the two existing carriers `tests/test_handoffs.py` / `tests/test_outbox.py` (subtests only), and the new `tests/test_pm_launcher.py` (`test_hook_noop`) |
| `0f792e8` | `test(px8): tighten seat hook poison access recording` | `tests/support.py` `_PoisonAccess.__bool__` now *records* a truthiness access (so an `x or DEFAULT` fallback counts as a touch), and the outbox positive subtest clears the Codex sessions table per tag case so an earlier case's row cannot satisfy it |
| `7487a06` | `docs(px8): Task 11 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-11-mutation/` (`mutate.py`, `edits.json`, `runs/` with every `.saved`/`.mut.{err,out}`/`.rerun.err`/`SUMMARY-manual.jsonl`, `DISPOSITIONS.md`, `plan-ambiguities.md`, `anchors.txt`, `methods.txt`, `process-and-tmp-checks.txt`, the three `loop30-*.txt`, and the three suite `.err.txt` records) |
| *(branch tip)* | `docs(px8): Task 11 development report` | this report (`DONE.md`); a report cannot name its own sha, so the tip is identified by its subject — `git log --oneline -1` |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's
own brief, not committed). `git diff --stat 0f792e8..HEAD` (the looped sha → the report commit) lists **only
`docs/evidence/…`** paths, which is the brief's proof that no loop or suite rerun was needed after the loops:
`git diff --name-only 0f792e8..HEAD | grep -v '^docs/evidence/'` prints nothing.

## 2. Step 1 — full suite first, before any change

`.devrun/px8/dev/20261021T015913Z-S-852-baseline.*`: **`Ran 852 tests in 347.223s`, `OK`, exit 0** — the brief's
expected `Ran 852`, `OK`. (Copied to `docs/evidence/px8/dev-11-mutation/baseline-suite-852.err.txt`.)

## 3. Task-11 steps, one by one

### 3.1 The failing test and the direct poison/empty-tag subtests first (red, on poison access)

**`tests/test_pm_launcher.py` — `HookNoopTest.test_hook_noop`** (the only new method; `Ran 1 test`). Five hook
paths, each a subtest, each under a nonempty `ANJIR_SEAT_RUN`, each with poison doubles that *record* every
access before raising:

| hook path | suppressed by | poison seams |
| --- | --- | --- |
| CLI `anjir session-start claude` | `cli/main.py:487` | poisoned stdin, `note_venv_was_broken`, `db.connect`, `db.db_path`, `handoffs.session_start_main`, `outbox.codex_stop` |
| CLI `anjir session-start codex` | same | same |
| CLI `anjir codex-stop` | same | same |
| CLI `session-start` with a non-run-id tag `"x"` | same (nonempty, not parsed) | same |
| `handoffs.session_start_main` direct | `handoffs.py:515` | poisoned stdin, `db.connect`, `suppress_deferred_warning`, `handoffs.session_start` |
| `outbox.codex_stop` direct | `outbox.py:207` | poisoned payload/adapters/now plus a `RecordingConn` that records any attribute access |

and the **positive half**, for tag `""` and unset: the CLI `codex-stop` reads its real stdin and reaches
`outbox.codex_stop`; the direct `session_start_main` runs `session_start`; the direct `codex_stop` registers the
Codex session in the real ledger.

Red, honestly recorded: `U test_pm_launcher.py` → **`Ran 1 test`, `FAILED (failures=6)`** with every failure on
a poison access, not on an import (`20261021T021730Z-U-pm-launcher-red2.err`):
`seat hook wrote the venv marker` ×4 (all four CLI subtests), `['stdin.read'] != []` (direct
`session_start_main`), `seat hook touched payload.get` (direct `codex_stop`). The two positive halves passed
already, as they must. A later re-run on the final red bytes (`20261021T022101Z-U-pm-launcher-red-final`) is the
same `FAILED (failures=6)`.

**`tests/test_handoffs.py` — `TestSessionStartMain.test_session_start_controlled_attended_zero`** (existing
method, 54 → 54 in the file): four subtests, tags `"r-000000000000"`, `"x"`, `""`, unset. Inside a seat: poisoned
stdin, a recording `_deadline`, a recording `session_start`, a recording `_handover_checks_callback` and a
`Mock` `db`; the assertion is `log == []` plus `fake_db.connect.assert_not_called()` plus
`session_start.assert_not_called()`. Without the tag: a real payload, and `session_start` must have run. Red:
**`Ran 54 tests`, `FAILED (failures=2)`** — exactly the two suppressed-tag subtests, on
`['_deadline(5)', 'stdin.read'] != []` (`20261021T021858Z-U-handoffs-red3.err`).

**`tests/test_outbox.py` — `TestCodexStop.test_outbox_in_turn_is_delivered_and_removed`** (existing method,
45 → 45): the same four tags. Inside a seat: poisoned payload/adapters/now and a `RecordingConn`; the queued
outbox file must survive, nothing delivered, no new event, nothing printed, `touched == []`. Without the tag:
the file is drained and one delivery happens. Red: **`Ran 45 tests`, `FAILED (failures=2)`** — the two
suppressed-tag subtests on the recorded access (`20261021T022042Z-U-outbox-red2.err`).

### 3.2 The three guards, at the exact places the plan names

- **CLI, immediately after parse, before `note_venv_was_broken`** (`anjirlib/cli/main.py:487-488`):
  `if a.cmd in ('codex-stop', 'session-start') and os.environ.get('ANJIR_SEAT_RUN'): return 0`. It sits after the
  pre-existing `restore` arm (which its own comment requires to stay first) and before `note_venv_was_broken()`
  at `:489`.
- **`session_start_main`, after the env choice, before the deadline/input** (`anjirlib/core/handoffs.py:515-516`):
  `if env.get("ANJIR_SEAT_RUN"): return 0` — after `env = os.environ if env is None else env`, before
  `conn, text, claimed = …`, `_deadline(SESSION_START_BUDGET)` and the stdin read. It reads the *effective* `env`.
- **`codex_stop`, before adapters/now/payload** (`anjirlib/core/outbox.py:207-208`):
  `if os.environ.get("ANJIR_SEAT_RUN"): return` as the first statement, keeping the function's no-value return
  convention (allowed by the plan).

Green after the guards: `U test_pm_launcher.py` `Ran 1 … OK` (`20261021T022146Z`), `U test_handoffs.py`
`Ran 54 … OK` (`20261021T022152Z`), `U test_outbox.py` `Ran 45 … OK` (`20261021T022159Z`), and the frozen
scanners' carrier `U test_handover.py` `Ran 67 … OK` (`20261021T023511Z`).

### 3.3 The `U` runs and the first full suite (853)

`U test_pm_launcher.py`, `U test_handoffs.py`, `U test_outbox.py` were run red (above) and green (above). The
first full suite after the code change was **`Ran 853 tests`, `FAILED (failures=1)`**
(`20261021T022213Z-S-853-green1.err`): `test_handover.py:test_f11_loop_and_cli_stub_patch_scan` flagged
`{'test_hook_noop': {'_handover_checks_safely'}}` as a moved handover name patched off `core.handover`. That is a
**real finding in my new test**, not a scanner problem: `_handover_checks_safely` moved to
`anjirlib.core.handover` (F11), so patching it on `handoffs` is a wrong-core target. Fixed by patching the
correct seams — `handoffs._handover_checks_callback` (the one-way binding the direct hook really calls) and
`core_handover._handover_checks_safely` (what `outbox.codex_stop` reaches) — with **no** scanner edit and no
scanner-exempt copy. After the fix: **`Ran 853 tests`, `OK`** (`20261021T022904Z-S-853-green2.err`), and the
frozen check `OK: 15 frozen items byte-identical to e0129c1` (`20261021T022207Z-frozen-1.out`).

### 3.4 M22 — 17 independent manual edits, all killed

Class **(b)** by the plan's own table (`docs/plans/2026-10-18-anjir-px8.md:341` for handoffs/outbox with the
measured dry-run-3 §5/F5 frozen-scanner stats failure, `:343` for `cli/main.py` as the CLI/hooks boundary), so
**no mutmut** and no class-(a) module touched. The frozen structural scanners were not edited, retargeted or
exempted. Full table, per-edit procedure and dispositions: `docs/evidence/px8/dev-11-mutation/DISPOSITIONS.md`;
raw runs in `docs/evidence/px8/dev-11-mutation/runs/` (130 files, incl. `SUMMARY-manual.jsonl`).

**17 edits, 17 kills, 0 survivors, 0 timeouts, 0 `failed-no-named-assertion`, every `restore_equal=True`,
every `rerun_rc=0`.** Final pass on the final bytes in three commands: `20261021T024344Z-M22-final-a` (6 CLI),
`20261021T024353Z-M22-final-b` (4 handoffs), `20261021T024459Z-M22-final-c` (7 outbox). `shasum -a 256 -c` of
the seven changed files against the hashes taken before that pass: all `OK`.

| id | target | property mutated | commands | killed by |
| --- | --- | --- | --- | --- |
| `M22-cli-remove-codex-stop-arm` | cli/main.py | guard covers codex-stop | `U test_pm_launcher.py` | CLI codex-stop subtest |
| `M22-cli-remove-session-start-arm` | cli/main.py | guard covers session-start | same | both session-start subtests + arbitrary-tag |
| `M22-cli-remove-guard` | cli/main.py | one early return for both | same | all four CLI subtests |
| `M22-cli-move-after-marker` | cli/main.py | guard before `note_venv_was_broken` | same | marker recorded in all CLI subtests |
| `M22-cli-move-after-bootstrap-input` | cli/main.py | guard before the codex-stop arm's bootstrap/stdin | same | poison stdin/`db.connect` in CLI codex-stop |
| `M22-cli-empty-tag-suppresses` | cli/main.py | keys on **nonempty** tag | same | `positive='CLI codex-stop …', tag=''` |
| `M22-handoffs-remove-return` | core/handoffs.py | direct caller suppressed | `U test_pm_launcher.py`, `U test_handoffs.py` | both carriers |
| `M22-handoffs-move-after-deadline-input` | core/handoffs.py | guard before deadline/stdin | both | `_deadline`/`stdin.read` recorded |
| `M22-handoffs-move-after-state` | core/handoffs.py | guard before `db.connect` | both | `db.connect` recorded / `assert_not_called` |
| `M22-handoffs-empty-tag-suppresses` | core/handoffs.py | nonempty-tag key | both | `tag=''` subtests in both carriers |
| `M22-outbox-remove-return` | core/outbox.py | direct caller suppressed | `U test_pm_launcher.py`, `U test_outbox.py` | both carriers |
| `M22-outbox-move-after-adapters-now` | core/outbox.py | guard before adapters/now | both | adapters/now poison / adapter double |
| `M22-outbox-move-after-payload` | core/outbox.py | guard before payload reads | both | `payload.get` poison / file survives |
| `M22-outbox-move-after-connection` | core/outbox.py | guard before caller-connection access | both | `RecordingConn`/`touched` |
| `M22-outbox-empty-tag-suppresses` | core/outbox.py | nonempty-tag key | both | `tag=''` subtests in both carriers |
| `M22-outbox-touch-caller-conn` | core/outbox.py | no caller-connection touch | both | `RecordingConn`/`touched` (`in_transaction`) |
| `M22-outbox-close-caller-conn` | core/outbox.py | no caller-connection close | both | `RecordingConn`/`touched` (`close`) |

Three rows first came back `failed-no-named-assertion` — `M22-cli-move-after-bootstrap-input`,
`M22-handoffs-move-after-deadline-input`/`-after-state` and `M22-outbox-move-after-connection` — because my
first edit produced an `IndentationError`/`SyntaxError`. An import/syntax failure names no property and is not a
kill, so each was re-edited to a valid mutation of the property under test and re-run; all are killed. Two
behaviours are deliberately not mutated, with the reason in `DISPOSITIONS.md` §"not mutated": the literal `return
0` value (the subtests already assert the exact `(rc, out, err)` triple) and the poison doubles themselves (they
are the measurement instrument for every row).

### 3.5 Frozen checks

`"$PY" -B scripts/verify_frozen_items.py` → exit 0, `OK: 15 frozen items byte-identical to e0129c1`, twice:
`20261021T022207Z-frozen-1` and `20261021T024548Z-frozen-2`. No frozen function, constant or scanner body was
edited.

## 4. Method-identity table (count before/after per touched test file)

| file | before (`15d31c0`) | after (`HEAD`) | delta | carrier |
| --- | --- | --- | --- | --- |
| `tests/test_handoffs.py` | 54 | 54 | +0 | `test_session_start_controlled_attended_zero` gains the direct-hook poison/empty-tag subtests |
| `tests/test_outbox.py` | 45 | 45 | +0 | `test_outbox_in_turn_is_delivered_and_removed` gains the direct-hook poison/empty-tag subtests |
| `tests/test_pm_launcher.py` | 0 | 1 | +1 | the new file's only method: `test_hook_noop` |
| **discovered total** | **852** | **853** | **+1** | the plan's Task-11 `Count +1`, cumulative +35 |

`docs/evidence/px8/dev-11-mutation/methods.txt` holds the same table with its commands.

## 5. Mutation table

See §3.4 and `docs/evidence/px8/dev-11-mutation/DISPOSITIONS.md`. Summary: **17 independent edits, 17 kills,
0 survivors**; no survivor needed a disposition. Every anchor in `edits.json` occurs exactly once in the target
and every target path is `git ls-files`-exact (`anjirlib/cli/main.py`, `anjirlib/core/handoffs.py`,
`anjirlib/core/outbox.py`, `tests/test_pm_launcher.py`, `tests/test_handoffs.py`, `tests/test_outbox.py` —
checked byte-for-byte against `git ls-files`, case included).

## 6. Process and `/private/tmp` checks

Full record: `docs/evidence/px8/dev-11-mutation/process-and-tmp-checks.txt`.

- **Fixture processes**: `pgrep -fl px8-d11` → exit 1, no output, after the final suite, after the final
  background suite and after every mutation batch. `ps` filtered to this copy/TMPDIR shows only the pm's own
  launcher shell (pid 41532, `until [ -f …/dsf-dev-px8-11.end ]`), which is not a process any test started.
- **Nothing new directly under `/private/tmp`** (lstat snapshot of the direct entries, baseline = first command
  of the run vs. after the final suite): added `zeb_def_ipc_97319` — another session's Zebra/ABAP IPC socket
  (uid 501, 09:20 local), which no command of this run names (`grep -h '^cmd=' .devrun/px8/dev/*.cmd` names only
  `/private/tmp/px8-d11/…` paths); changed `claude-501` (the harness's own scratchpad root, excluded by process
  §2.6) and `px8-d11` (this run's own TMPDIR). `/private/tmp/anjir`: 2 entries (`s24`, `s29`), unchanged.
  `/private/tmp/anjir-ctl`: does not exist, unchanged.
- **Direct `/private/tmp` delta across a suite run** (probe, not just a snapshot comparison): `U test_outbox.py`
  bracketed by two snapshots → `/private/tmp` added `[]` removed `[]` changed `['px8-d11']`; `/private/tmp/anjir`
  unchanged. A suite run creates nothing new directly under `/private/tmp`.
- **Writes outside the copy/TMPDIR: none.** Everything is under `.devrun/px8/dev/`, `docs/evidence/px8/dev-11-mutation/`
  and `$TMPDIR=/private/tmp/px8-d11`. No bare `/tmp` or `/private/tmp` redirect, `cp` or `mkdir`; nothing in
  `~/work`, `~/.anjir`, `~/.pi`, `~/.claude*`, `~/.codex`, `~/.cache`; no install, network, sudo or remote git
  action.

## 7. The 30× loops

Each invocation with its own `perl` alarm, the loop in its own command, never under one aggregate tool timeout
(`$TMPDIR/loop30.sh`; results copied to `docs/evidence/px8/dev-11-mutation/`).

| command | loop | result |
| --- | --- | --- |
| `20261021T025201Z-loop30-pm-launcher` | `U test_pm_launcher.py` ×30, 120 s alarm each | **30/30 `rc=0`, `Ran 1 … OK`** (`loop30-pm-launcher.txt`) |
| `20261021T025211Z-loop30-handoffs` | `U test_handoffs.py` ×30, 300 s alarm each | **30/30 `rc=0`, `Ran 54 … OK`** (`loop30-handoffs.txt`) |
| `20261021T025548Z-loop30-outbox` | `U test_outbox.py` ×30, 300 s alarm each | **30/30 `rc=0`, `Ran 45 … OK`** (`loop30-outbox.txt`) |

The loops ran at `0f792e8`; every later commit touches only `docs/evidence/` (proof in §1), so no loop or suite
rerun was required.

## 8. Final suite and test count

- **Foreground**: `20261021T025706Z-S-853-final-foreground` → **`Ran 853 tests in 351.088s`, `OK`, exit 0**.
- **Background job of a non-interactive shell** (`sh -c 'perl … > "$TMPDIR/…" 2>&1 < /dev/null & pid=$!; wait "$pid"'`):
  `20261021T030424Z-S-853-final-background` → **`Ran 853 tests in 347.389s`, `OK`, exit 0**.

Both are the brief's expected `Ran 853`, `OK`. Copies: `final-suite-foreground.err.txt`,
`final-suite-background.err.txt`. The known pre-existing Task-9 `test_s14_signal_forwarding` flake did **not**
appear in either run, so no rerun of that kind was needed.

## 9. VPS commands for the pm (Task 11 is "Host: both")

The VPS run is the pm's; this seat did not touch the VPS. Exact commands, from the VPS task clone root
(`VPS_ROOT`, user `dev`, no sudo), after transferring the branch (`c0505f3`, `0f792e8`, `7487a06` … by the
pm's bundle/scp procedure) and setting `PY` to the VPS brief interpreter and `TMPDIR` to a pm-provisioned
outside-git directory (≤43 bytes with the trailing slash, per the plan's command convention):

```sh
PY=/path/to/vps/python
ROOT=<vps task clone root>; cd "$ROOT"
"$PY" -V                                     # record the interpreter
"$PY" -B -c 'import os; p=os.path.realpath(os.environ["TMPDIR"]).rstrip("/")+"/"; assert len(os.fsencode(p)) <= 43, p; print("TMPDIR socket budget OK")' < /dev/null
git -C "$TMPDIR" rev-parse --show-toplevel < /dev/null      # expect rc 128 (outside every git tree)
git status --short | grep -v '^?? BRIEF.md' ; git rev-parse HEAD

# 1. focused carriers, expecting green (Mac already red->green)
"$PY" -B -m unittest discover -s tests -t tests -p test_pm_launcher.py < /dev/null
"$PY" -B -m unittest discover -s tests -t tests -p test_handoffs.py < /dev/null
"$PY" -B -m unittest discover -s tests -t tests -p test_outbox.py < /dev/null
"$PY" -B -m unittest discover -s tests -t tests -p test_handover.py < /dev/null   # F11 frozen scanner carrier

# 2. frozen checks
"$PY" -B scripts/verify_frozen_items.py < /dev/null          # expect exit 0, "OK: 15 frozen items byte-identical"

# 3. full suite: expect "Ran 853 tests", "OK", exit 0
"$PY" -B -m unittest discover -s tests -t tests < /dev/null

# 4. the same full suite once more as a background job of a non-interactive shell (SIGINT/SIGQUIT ignored there)
sh -c 'perl -e '"'"'alarm shift; exec @ARGV'"'"' 1800 "$PY" -B -m unittest discover -s tests -t tests \
  > "$TMPDIR/S-853-vps-background.out" 2>&1 < /dev/null & pid=$!; wait "$pid"' ; echo "exit=$?"

# 5. nothing new under the host temp root (VPS: /tmp, not /private/tmp)
"$PY" -B -c 'import os; print(sorted(os.listdir("/tmp/anjir")) if os.path.isdir("/tmp/anjir") else "no /tmp/anjir")' < /dev/null
pgrep -fl anjir | cat          # no fixture process of this run should remain
```

Expected on the VPS: the four focused `U` runs `OK` (1, 54, 45 and 67 tests), the frozen check exit 0, and
`Ran 853 tests … OK` twice. Any failure other than the disclosed pre-existing Task-9 signal flake is a Task-11
failure. The plan's Tasks 16/17 hook/MCP/model compatibility hands-on checks (**hooks.md**) remain required and
are **not** claimed by this task.

## 10. Mistakes I made in this run

1. **Wrong patch target in my first `test_hook_noop`**: I patched `handoffs._handover_checks_safely`, which F11
   moved to `anjirlib.core.handover`, so the frozen F11 scanner (correctly) flagged it as a moved name patched
   off its core module and the first full suite was `FAILED (failures=1)`. Fixed by patching
   `handoffs._handover_checks_callback` (the seam the direct hook actually reads) and
   `core_handover._handover_checks_safely`; no scanner edit. Recorded in §3.3.
2. **Four mutation edits were syntactically invalid** (`IndentationError`/`SyntaxError`), so their first runs
   were `failed-no-named-assertion` rather than kills. I did not count them; I re-edited each to a valid
   mutation of the same property and re-ran. Recorded in §3.4.
3. **A `subTest` in the outbox carrier leaked state between tag cases**: the normal-path case drained an earlier
   case's queued file, so `len(self.fake.sent) == before_sent + 1` failed with `4 != 2`. Fixed by clearing the
   spool and the Codex sessions rows at the start of each case (commit `0f792e8`), which also made
   `M22-outbox-empty-tag-suppresses` a kill in *both* named commands.
4. **A transient `cd` failure** (`No such file or directory` for this copy's absolute path) appeared twice in
   my own shell while the directory plainly existed; both times I re-issued the identical command and it
   succeeded. No evidence or tree state was affected (no command ran on a wrong path; the failing invocations
   exited before doing anything). I mention it because it is unexplained rather than understood.

## Verdict

OK
