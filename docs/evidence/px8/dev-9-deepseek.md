# PX8 Task 9 — developer report (switch the CLI and migrate execution/actor fixtures)

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 9 (plan lines 164–174). Spec:
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §3–§5, §7, §8, §9, §11 and AC2/AC3 (with R2, R3, R4,
R12). Start HEAD `872bbb6` (branch `px8`, this brief's copy). Tasks 1–8 closed; **Task 10 not started.**

Environment measured in this run: brief interpreter `/Users/user/.anjir/venv/bin/python` **3.12.14** on
`Darwin arm64`; `TMPDIR` = `/private/tmp/px8-d9` (the launcher's value, never changed), 20 bytes, so the plan's
socket budget (`≤43` for the realpath + `/`, `≤51` for the suffix) holds for every fixture endpoint
(`test_seat_runner.py:333-336` asserts it before any bind). `git -C "$TMPDIR" rev-parse --show-toplevel` → rc 128,
so it is outside every git tree. Every command is a `<UTC ts>-<label>.{cmd,out,err}` triple under
`.devrun/px8/dev/` with its exit code in the `.cmd` file; test, mutation and loop commands run through a
`perl -e 'alarm …'` wall-clock bound (`.devrun/px8/dev/run.sh`). Mutation scratch is
`docs/evidence/px8/dev-9-mutation/` plus `$TMPDIR/red9`, `$TMPDIR/checks`.

## 1. Commits

| sha | subject | content |
| --- | --- | --- |
| `74bb2a2` | `feat(px8): route seat CLI through validated host runner` | the plan's Task 9 expected subject: `seat_recorder.py` (client/guard adapter; `run_seat(..., brief=None, resume_run=None)`; the eleven removals, the project identity, the log absence check, the guard read, execute/refuse framing; the Task-8 actor shim and `_served_roster_path` removed), `seat_runner.py` (start line names `env_names`; spawn failure ends the row with its raw 126/127; a close-time reporting failure is a diagnostic; a cancelled run's row keeps the error verdict; the `--override not needed` and no-actor notes decided in the insertion transaction; `project_id` may be null and `no-project` is a stable hard-refusal prefix), `cli/main.py` (single-occurrence `--brief`, dispatch), and the four test files |
| `458ec99` | `docs(px8): Task 9 mutation evidence and survivor dispositions` | `docs/evidence/px8/dev-9-mutation/` (`DISPOSITIONS.md`, `edits.json`, `mutate.py`, `runs/` with every `.saved`/`.mut.err`/`.rerun.err`/`SUMMARY-manual.jsonl`, `plan-ambiguities.md`, `anchors.txt`, `methods.txt`, `method-diff.txt`, `red-before-switch.txt`, the final S/frozen outputs, the 20× outputs, `tmpcheck.txt`) |
| `bbc1cad` | `docs(px8): Task 9 process and /private/tmp checks` | `docs/evidence/px8/dev-9-mutation/process-and-tmp-checks.txt` |
| *(branch tip)* | `docs(px8): Task 9 development report` | this report (`DONE.md`); a report cannot name its own sha, so the tip is identified by its subject — `git log --oneline -1` |

No push and no other remote action. `git status --short` excluding `.devrun/`: `?? BRIEF.md` only (the seat's
own brief, not committed). `.devrun/` is git-ignored, so `.devrun/px8/progress.md` and
`.devrun/px8/plan-ambiguities.md` are clone-local.

The evidence commit was created **after** the code commit and does not touch product or test bytes
(`git show --stat 458ec99` lists only `docs/evidence/…`). The code commit's tree is the tree measured by the
final suite, the 20× loops and the mutation rows (verified: `git status --short` after `74bb2a2` showed no
modified product/test path, and the SHA-256 of the three product files and the two main test files at the end of
the run equals the committed content).

## 2. Step 1 — full suite first, before any change

`.devrun/px8/dev/20261020T034303Z-S-848-baseline.*`: **`Ran 848 tests in 244.820s`, `OK`, exit 0** — the
brief's expected `Ran 848`, `OK`. Focused baselines before any edit:
`U test_seat_runner.py` 9 tests OK, `U test_seat_runs_process.py` 12 tests OK.

## 3. Plan anchors re-recorded from this tree

`docs/evidence/px8/dev-9-mutation/anchors.txt` — each cited anchor printed from `872bbb6` **and** from the
post-switch tree, with both line counts, so drift is visible rather than assumed.

| Plan anchor | State at `872bbb6` | State now / choice |
| --- | --- | --- |
| line 168 "Files: modify `anjirlib/core/{seat_recorder,seat_runner}.py`, `anjirlib/cli/main.py: seat-run parser and dispatch`, `tests/{test_seat_runner,test_seat_runs_process,test_seat_actor,test_occupancy}.py`" | all present | **as written**: exactly those 7 files changed (`git show --stat 74bb2a2`) |
| line 168 "Count +1 (`test_cli_guards`); cumulative +31, **849**" | 848 measured | **as written**: one new method, 849 measured (§7) |
| line 170 "expect old parser/local-spawn assertions to fail before the switch" | pre-switch tree green | **done with a recorded choice**: product bytes reverted to `872bbb6`, four suites run red, bytes restored and verified (§4.1) |
| line 171 "single-occurrence `--brief FILE`" | absent | **as written**: `--brief` appends and a second occurrence exits 2 with `--brief given twice`; a missing one is a preflight refusal |
| line 171 "extend `run_seat(..., brief=None, resume_run=None)` retaining existing other parameters" | `run_seat(argv, slice, phase, seat, model, log, override=None, env_pairs=(), stdin=None, stdout=None, stderr=None, harness_ref=None)` at `:166` | **as written**: both parameters are trailing; every other parameter keeps its name, order and default. `resume_run` is refused with `--resume-run is not available yet` (Task 10) |
| line 171 "Retain the eleven removals/env-name-only diagnostics" | removal loop in `run_seat` (`:281-284`) | **as written**, moved into `_child_env`; names travel as `env_names` and the runner prints them (§4.2) |
| line 171 "Snapshot absolute served state ledger via current bootstrap resolution, not daemon env" | `db.connect()` inside `run_seat` | **done with a recorded choice**: `os.path.abspath(db.db_path())` (the CLI's own `ANJIR_DB` bootstrap) — the runner never reads `ANJIR_DB`; every fixture CLI subprocess exports it (`RunnerHarness.cli_env`) so no test can reach the real default ledger |
| line 171 "Send preflight refusals as refuse-mode requests, no fds" | — | **as written**: `payload["mode"]="refuse"` + `refusal_reason`, no descriptors; the runner validates peer/storage and writes one ended row |
| line 171 "No seat-run call to ensure_runner and no local Popen; unreachable runner exits 2" | — | **as written**, and structurally: `seat_recorder` imports no `subprocess`; `M19-recorder-local-spawn-fallback` proves it |
| line 171 "Strict recognized argv basename" | recorder never checked the basename | **as written**: `seat_sandbox.validate_harness` in the runner refuses `unknown harness 'python'` (asserted in the migrated fixtures, which now pass a recognized-basename double) |
| line 172 "one explicitly started test runner" | — | **as written**: one fixture runner per test (`RunnerHarness`), production `serve`/`handle_request` and real transport, doubled seams; a second in-process `LocalRunner` endpoint only where a test cannot spawn a nested CLI |
| line 172 "Retarget in-process race patches from recorder to runner (`test_seat_runs_process.py:395-446`), preserve race assertion" | patches on `seat_recorder.seat_runs.*` | **as written**: now `seat_runner.seat_runs.guard_rules` / `._start` / `seat_runner.db.tx`; the race assertion is unchanged in meaning |
| line 172 "Existing tests whose deliberate child drops ledger or writes it (`test_seat_runs_process.py:97`) now assert refusal/no ledger mutation" | `DROP TABLE seat_runs` child at `:97` | **done with a recorded choice** (§4.3) |
| line 172 "Repurpose no-project override cases to hard refusal, log fallback no longer accepted" | `test_s15`, `test_r02` ran with `--override` | **as written**: hard refusal in both, `--override` still refused, no log, no hint |
| line 172 "`test_occupancy.py:314-322,996-1002` asserts no executed row on refusal, not necessarily zero total rows" | `:314-322` counted all rows; `:996-1002` counted nothing | **as written** for `:314-322` (executed count 0); `:996-1002` needed no edit — both calls are parse/argument refusals that never reach the runner, so the executed count is 0 before and after (§4.4) |
| line 173 "Remove Task 8's temporary private actor forwarding shim" | shim in `seat_recorder.py:25-33` | **as written**, plus the now-unused `_served_roster_path`; the CLI path's behaviour is proven by test (§4.5) |
| line 173 "S (849 assumption)" | 848 | **measured 849 OK** (§7) |
| line 173 "No installed cutover yet; tests use the explicit fixture daemon, never the live endpoint" | — | **as written**: no `ensure_runner` from `seat-run`, no production endpoint touched anywhere (§8) |

Choices stay consistent with the earlier `plan-ambiguities.md` files: `self_test` still derives its project
prefix from `expanded["area"]`, the Mac self-test still uses the one `write_profile` writer, the daemon keeps its
private `--anjir-home`, `_start` keeps its trailing `run_id`, and `_resolve_run_actor` is still a private name
with no `MOVED_NAME_OWNERS` entry — now owned only by the runner, with the recorder's copy gone.
`docs/evidence/px8/dev-9-mutation/plan-ambiguities.md` records each Task-9 ambiguity and resolution; it says so
explicitly.

## 4. Task 9 steps, one by one

### 4.1 `test_cli_guards` + the named fixture extensions first (red), then the switch

`tests/test_seat_runner.py` gained exactly one class/method, `CliGuardsTest.test_cli_guards`, with nine
subtests: guard-only override (rule stored on the row), hard refusal not overridable, racing model-history
insertion, preserved env/actor/address/harness_ref, preserved raw status/verdict, unreachable-runner/no-local-
spawn, `--brief` required and single, and the real CLI subprocess reaching the fixture runner.

Red state, honestly recorded: because Tasks 7/8 require the pre-switch tree to stay green, the red state was
produced by reverting the **product** bytes to `872bbb6` and running the migrated suites
(`.devrun/px8/dev/20261020T053017Z-red9-product-reverted.out`, copy
`docs/evidence/px8/dev-9-mutation/red-before-switch.txt`):

| file | red result |
| --- | --- |
| `test_seat_runs_process.py` | `Ran 12`, **FAILED (failures=22, errors=2)** — the old parser (`--brief` unknown), the old local spawn, the old log-fallback assertions all fail |
| `test_seat_runner.py` | `Ran 10`, **FAILED (failures=3, errors=5)** — `test_cli_guards` has no `run_seat(brief=…)`, no refuse-mode client, no `env_names` on the start line |
| `test_seat_actor.py` | `Ran 6`, **FAILED (failures=3, errors=2)** |
| `test_occupancy.py` | `Ran 36`, **OK** — its one changed assertion ("no executed row on refusal") holds before and after, as the plan says |

The product bytes were restored from saved copies and verified byte-equal (`restored ok`, SHA-256 printed for
all three files in the same output).

### 4.2 The CLI switch (`--brief`, refuse mode, no local spawn)

`cli/main.py`: `sr.add_argument("--brief", action="append", default=[])` and a `len(a.brief) > 1` guard beside
the existing `--harness-ref` guard; dispatch passes `brief=a.brief[-1] if a.brief else None`.

`seat_recorder.run_seat` is now: preflight (unchanged messages: slice/phase/seat/model, `no command`, `log
directory missing`, the seven `--env` messages, `--override`, `--harness-ref`, `--brief`) → project identity
(`sessions.project_id(cwd)` only, no log fallback) → `log exists` → read the brief bytes and hash them → build
the §3 payload (`kind`, `slice`, `phase`, `seat`, `model`, `argv`, `cwd`, `project_id`, absolute `db_path`,
absolute `log`, `brief_path`, `brief_sha256`, `env` after the eleven removals, `env_names`, `override`,
`harness_ref`, `resume_run`, `guard_rules`, `actor`, `seat_address`, `gap_line`) → read the history guards for
this slice/phase/seat/model → if a guard fired and there is no `--override`, send `mode="refuse"` with
`refusal_reason` and no descriptors; otherwise send `mode="execute"`. `request_run` (Task 7) consumes the frames;
the refusal text comes back from the runner and is re-shaped into the historical lines only for bypassable rules
(`model-separation`, `no-first-pass`, `claude-after-ok`, `claude-two-blocks`, `no-actor`), never for a hard
refusal. `_Capture` keeps the caller's real stderr descriptor (spec §3 sends it), so the runner's diagnostics
still reach the operator.

### 4.3 The fixture migrations (no method added or removed)

Every touched method with its old and new assertion is in `docs/evidence/px8/dev-9-mutation/method-diff.txt`
(`=== method <name>: OLD vs NEW`, unified, 18 methods) and the identity table in §5.

`test_seat_runs_process.py` (12 methods, unchanged identities) is now driven by `RunnerHarness` from the same
file: one started fixture runner (a test Python script that imports the production `serve`/`handle_request` and
patches `runtime_roots`, `provision_grants`, `self_test`, `complete_mac`, `marker_probe`, `load_native_helper`,
`register_database`, `ingest_mac`, `_platform`, `_home`, `_anjir_home`, `_spawn`), a fixture git root with a
tracked `project.toml`, an operator `.devrun/px3/briefs/` store, a recognized-basename harness double
(`bin/claude` → `exec "$@"`), and the real CLI subprocess whose only seam is the recorder's private
`_runner_client`. Selected old → new assertions:

- `test_s09`: old `(row,) = self.rows()` over all rows, old `row["command"] == basename(sys.executable)`,
  old in-process `run_seat` `finish-fails` subtest → new `(row,) = self.executed()` (refusals excluded),
  `row["command"] == "claude"` (the payload's harness basename), and a `reporting-failure-is-warning-only`
  subtest that first asserts the served ledger is **not** among the run's expanded grants and then that the
  close-time failure prints `not finished in database` while the client still exits 3.
- `test_s11`: old `seat(["/nonexistent/x"])` → new `seat([<bin>/claude, "--permission-mode", …])` with the same
  127/126/126 matrix (an unknown basename is now a routable refusal, so the double keeps the recognized name).
- `test_s12`: old "no run row at all" → new "no **executed** row, one ended `kind=refusal` row per routable
  preflight refusal, no spawn"; `--brief` missing added to the argument matrix; the unrecordable-refusal subtest
  now asserts `refusal not recorded:` from the runner and that the next request is served (connection closed).
- `test_s13`: old "relative log accepted from a non-git cwd via the log-directory fallback" → new "relative log
  refused; `--log=.devrun/px3/rel.log` accepted and resolved under the operator tree".
- `test_s14`: unchanged behaviour (143 on TERM, raw 0 + `error` on a signal-ignoring child, 0 for an ignored
  HUP); the start line now comes from the runner, so the helper reads it from the same pipe.
- `test_s15`: old "no-project refused, then `--override` runs it with a null project" → new "no-project is a
  hard refusal, `--override` still refused, no hint printed, one refusal row", plus the guard-only override
  subtest asserting the runner's `provision_grants`/`self_test` edges are **not** reached for a CLI-detected
  refusal (the refuse-mode property).
- `test_s16`: identical assertions; the start line keeps `env=…` (now printed by the runner from `env_names`).
- `test_s17`: identical assertions plus "the refusal row exists" (the loser of the override-less attempt).
- `test_s18`: two real CLI subprocesses on one ledger; assertions unchanged (one 0, one 2, one executed row,
  one refusal row).
- `test_s19`: retargeted patches (`seat_runner.seat_runs.guard_rules`, `seat_runner.seat_runs._start`,
  `seat_runner.db.tx`) with the same race assertion, plus "the row's `started_at` is the clock read inside the
  transaction" (`200`, not `100`).
- `test_s20`: old "log removed after a database error, removal failure ignored" → new "an unrecordable refusal
  is the explicit `refusal not recorded:` error, never a row, never a local spawn, and the connection is
  closed" (the recorder no longer opens the log or the database, so the old premise is gone).

`test_seat_actor.py` (6 methods, unchanged identities): `ProcBase` now builds a `RunnerHarness` on the test's
own repo (project `pp`, slice `so9`, the test's ledger), `child()` is a recognized-basename double, and every
log path moved into the operator tree (`ops_log`). `test_r01`/`test_r02`/`test_r03`/`test_r05`/`test_r06` keep
their assertions with these changes: refusal rows are excluded from `executed()`; the no-actor refusal text is
asserted through the **CLI**; `test_r02`'s projectless case is a hard refusal that `--override` cannot bypass
and the log-directory fallback is gone; `test_r03`'s two in-process `run_seat` calls run against `LocalRunner`
with real file streams (spec §3 sends the descriptors); `test_r06`'s NUL case passes `brief=`.

`test_occupancy.py` (36 methods, unchanged identities): `test_t14`'s seat-run assertion is
`SELECT COUNT(*) … WHERE kind IS NULL OR kind='seat'` = 0 plus "the log was never created", and the comment
records that a routable refusal is one ended `kind=refusal` row, never a seat.

### 4.4 The shim removal and the "which behaviour does the CLI path get" proof

`docs/evidence/px8/fc-8-report-glm.md` (Claim 3) is right that the runner's `_resolve_run_actor` body is not
textually identical to the recorder's old one: the docstring changed and `_served_roster_path(conn)` was
inlined as `roster._served_db_filename(conn)` + `os.path.join(dirname, "roster.toml")`. The shim and the helper
are now gone, so the CLI path must get the runner's behaviour. Shown by test, through the CLI:

- `test_r01_refusal_override` drives `anjir seat-run` and asserts `first.startswith("anjir: seat-run: refused:
  no-actor: seat dev model other-model has no actor; add [actors.")`, the suggested id, `name="dev",
  model="other-model"`, `include <id> in seats.dev.actors`, and the **roster path**
  `os.path.join(self.tmp.name, "roster.toml")` — exactly what the inlined expression computes; then the
  overridden run stores `override_reason="no-actor: why"`, `actor IS NULL`, `seat_address="dev@pp"` and prints
  `seat dev model other-model: no actor recorded (--override)`.
- `test_r02_exemptions` pins the three gap lines (non-seat, invalid roster, non-effective selection) and the
  null actor/address they leave.
- `grep -rn "seat_recorder\._resolve_run_actor\|_served_roster_path" anjirlib tests` → no hits, and
  `test_seat_runner.py:test_refusal_rows`/`test_cli_guards` cover the runner's own copy.

### 4.5 The four focused `U` commands

`U test_seat_runner.py` 10 tests OK; `U test_seat_runs_process.py` 12 OK; `U test_seat_actor.py` 6 OK;
`U test_occupancy.py` 36 OK (final bytes, `.devrun/px8/dev/*U-final-*`).

## 5. Method-identity table (count before/after per touched test file)

`docs/evidence/px8/dev-9-mutation/methods.txt` (AST scan of class-level `test_*` methods, `872bbb6` vs final):

| test file | HEAD | now | added | removed |
| --- | --- | --- | --- | --- |
| `tests/test_seat_runner.py` | 9 | 10 | `CliGuardsTest.test_cli_guards` | – |
| `tests/test_seat_runs_process.py` | 12 | 12 | – | – |
| `tests/test_seat_actor.py` | 6 | 6 | – | – |
| `tests/test_occupancy.py` | 36 | 36 | – | – |
| **total** | **63** | **64** | **+1** | **0** |

Every touched method (18 of them) with its old and new body is in
`docs/evidence/px8/dev-9-mutation/method-diff.txt`.

## 6. Mutation table (M18–M20, class (b))

Driver `mutate.py`, edits `edits.json`, raw runs `runs/`, one summary row each in `runs/SUMMARY-manual.jsonl`.
One independent edit at a time, focused `U` command, restore by file write, byte-equality check, identical
passing rerun. Command: `.devrun/px8/dev/20261020T060933Z-M18-M20-run3.*` — **16 edits, 16 kills, 0 survivors,
0 timeouts, 0 `failed-no-named-assertion`, every `restore_equal=True`, every `rerun_rc=0`.**

| id | row | target | property | killed by |
| --- | --- | --- | --- | --- |
| `M19-cli-drops-brief` | M19 | `cli/main.py` | one `--brief` per launch | `test_s10_verdicts_and_exit_codes` + 15 |
| `M19-cli-allows-two-briefs` | M19 | `cli/main.py` | `--brief` single occurrence | `test_cli_guards` |
| `M19-recorder-keeps-eleven-env-names` | M19 | `seat_recorder.py` | eleven removals | `test_s16_env` |
| `M19-recorder-local-spawn-fallback` | M19 | `seat_recorder.py` | no local spawn | `test_cli_guards` |
| `M19-recorder-refuse-mode-sends-fds` | M19 | `seat_recorder.py` | refuse mode sends no fds | `test_s15_no_project_and_guards` |
| `M19-runner-start-line-omits-env-names` | M19 | `seat_runner.py` | start line names `--env` | `test_s16_env` |
| `M19-runner-spawn-failure-leaves-active` | M19 | `seat_runner.py` | 126/127 ends the row | `test_s11_spawn_errors` |
| `M20-recorder-treats-no-project-as-overridable` | M20 | `seat_recorder.py` | hard refusals keep no hint | `test_s15_no_project_and_guards` |
| `M20-recorder-ignores-guard-refusal` | M20 | `seat_recorder.py` | preflight refusal = refuse mode | `test_s15_no_project_and_guards` |
| `M20-runner-guards-outside-insertion-transaction` | M20 | `seat_runner.py` | guards inside the transaction | `test_s19_guard_transaction_in_process` |
| `M20-runner-cancel-keeps-raw-status` | M20 | `seat_runner.py` | cancelled row keeps `error` | `test_s14_signal_forwarding` |
| `M20-runner-close-failure-propagates` | M20 | `seat_runner.py` | reporting failure is a warning | `test_s09` (`reporting-failure-is-warning-only`) |
| `M20-runner-omits-no-actor-override-line` | M20 | `seat_runner.py` | no-actor note after start | `test_r01_refusal_override` |
| `M20-runner-override-not-needed-line-when-rules-fired` | M20 | `seat_runner.py` | hint only when no rule fired | `test_s17_override` |
| `M18-runner-rejects-null-project-id` | M18 | `seat_runner.py` | null project id accepted | `test_s15_no_project_and_guards` |
| `M18-runner-accepts-unknown-payload-field` | M18 | `seat_runner.py` | unknown fields refused | `test_peer_boundary` |

Two rows first **survived** and were killed by strengthening the migrated fixtures, not by a disposition: the
local-spawn row is killed by the CLI client carrier in `test_seat_runner.py` (the process file's own spawn check
is a fixture, not the client), and the refuse-mode row is killed by recording the fixture runner's
`provision_grants`/`self_test` edges and asserting they are not reached for a CLI-detected refusal. Both are
recorded in `DISPOSITIONS.md`. No row was waived; the Task-7/8 evidence remains the record for the transport,
peer, fd and orchestration edges this task did not modify.

## 7. Full suite, frozen checks and the 20× loops (final bytes)

- `S` = `"$PY" -B -m unittest discover -s tests -t tests < /dev/null`:
  `.devrun/px8/dev/20261020T065549Z-S-849-final.{out,err}` → **`Ran 849 tests in 339.180s`, `OK`, exit 0**
  (copy `docs/evidence/px8/dev-9-mutation/20261020T065549Z-S-849-final.*`). An earlier full run on the
  intermediate tree was also 849 OK (`20261020T054207Z-S-849`, 335.8 s); the final run is the one on the
  committed bytes.
- Frozen: `"$PY" -B scripts/verify_frozen_items.py < /dev/null` →
  `OK: 15 frozen items byte-identical to e0129c1`, exit 0
  (`.devrun/px8/dev/20261020T070128Z-frozen-final.out`). No frozen scanner or inventory was touched.
- 20× loops, in a row, after the final change (`$TMPDIR/checks/loop20.sh`, each run bounded):
  - `test_seat_runner.py`: **20/20 `rc=0`**, `Ran 10 tests … OK` each time
    (`docs/evidence/px8/dev-9-mutation/stability-20x-runner.txt`, 41.6–43.8 s per run).
  - `test_seat_runs_process.py`: **20/20 `rc=0`**, `Ran 12 tests … OK` each time
    (`stability-20x-process.txt`, 21.9–25.7 s per run).
- Linux portability of the socket/concurrency tests: this is the Mac half ("Host: both"), so the 20× loops on the
  VPS are the pm's (§9). The design follows the brief's Linux rules: no behaviour is pinned to `sys.platform`
  except through the module seams the tests patch (`seat_runner._platform`, `seat_sandbox.runtime_roots`,
  `peer_identity`'s getters), reply-before-close ordering is asserted with an explicit event rather than a sleep
  (Task 7's `delay_cancel_reply` carrier), a peer that closes with unread data is treated as an error and not as
  EOF (`_serve_connection` catches both), and the socket cleanup compares the bound inode so a recycled path is
  never removed twice.

## 8. Process and `/private/tmp` checks

`docs/evidence/px8/dev-9-mutation/process-and-tmp-checks.txt` (recorded after the final suite, the mutation run
and both 20× loops):

- `pgrep -fl px8-d9` → **none**: no fixture process, daemon or child from this run is alive.
- `ps -axo … | grep -E "dev-px8-9|px8-d9"` → only this seat's own launcher/CLI (the run operator itself), no
  test fixture.
- `/private/tmp` direct entries: a python `lstat` scan (BSD `find -newermt` cannot parse the ISO-Z form and its
  silence is **not** evidence) finds 31 entries with an mtime after the run start; **this run owns only
  `/private/tmp/px8-d9`**. The other 30 are pre-existing or belong to other sessions: ABAP ADT/MCP JSON-RPC
  scratch (`a.json`, `args.json`, `edit.json`, `edit2.json`, `editout.txt`, `msg*.xml`, `listtools.json`,
  `sqlsyn.txt`, `trs.txt`, `td.json`, `tl.json`, `e2.txt`, `h.*`, `abapfs-h.*`), other harness scratch
  (`pf-c4`, `pf-q2`), the Claude Code socket dir (`cc-socks`), the seat harness's own `claude-501` scratchpad,
  and the pre-existing `zeb_def_ipc_*` sockets (oldest Oct 9). Each is classified in the file.
- `/private/tmp/anjir`: only the pre-existing `s24`, `s29`; **no** entry with an mtime after the run start.
- `/private/tmp/anjir-ctl`: **does not exist**.
- Every `/tmp` path named by a recorded command in this run is inside `$TMPDIR` (plus the harness's own
  `claude-501` scratchpad, which is the run operator's, not a write of mine): `grep -h "^cmd=" .devrun/px8/dev/*.cmd`
  piped through `grep -oE "(/private)?/tmp[^ \"']*"` gives only `/private/tmp/px8-d9/…`.

## 9. VPS commands for the pm (Task 9 is "Host: both")

The pm runs these on the VPS with a short isolated TMPDIR it creates (for example `/tmp/px8-d9v`), from the
`px8` worktree after checking out the Task-9 commits, as user `dev`, no sudo, no network installs:

```sh
PY=python3                    # the VPS brief interpreter (record `"$PY" -V`)
ROOT=$(git rev-parse --show-toplevel)
export TMPDIR=/tmp/px8-d9v    # created by the pm, mode 0700, outside every git tree
U() { "$PY" -B -m unittest discover -s tests -t tests -p "$1" < /dev/null; }
S() { "$PY" -B -m unittest discover -s tests -t tests < /dev/null; }

# 0. budget probe: TMPDIR realpath + "/" must be <= 43 bytes and the fixture suffix <= 51
"$PY" -B -c 'import os; p=os.path.realpath(os.environ["TMPDIR"])+"/"; print(len(p.encode()), p); assert len(p.encode()) <= 43'
git -C "$TMPDIR" rev-parse --show-toplevel || echo "outside every git tree (rc=$?)"

# 1. the four focused suites (expect 10 / 12 / 6 / 36 tests, OK)
for f in test_seat_runner.py test_seat_runs_process.py test_seat_actor.py test_occupancy.py; do
  perl -e 'alarm shift; exec @ARGV' 900 "$PY" -B -m unittest discover -s tests -t tests -p "$f" < /dev/null || echo "FAILED $f"
done

# 2. the two 20x loops (expect 20/20 rc=0 each)
for f in test_seat_runner.py test_seat_runs_process.py; do
  i=1; while [ "$i" -le 20 ]; do
    perl -e 'alarm shift; exec @ARGV' 900 "$PY" -B -m unittest discover -s tests -t tests -p "$f" < /dev/null > "$TMPDIR/$f.$i.out" 2>&1
    printf 'run %02d %s rc=%s %s\n' "$i" "$f" "$?" "$(grep -E '^(OK|FAILED)' "$TMPDIR/$f.$i.out" | tail -1)"
    i=$((i+1))
  done
done

# 3. the manual mutation rows M18-M20 (expect 16 rows "-> killed", every restore_equal=True)
perl -e 'alarm shift; exec @ARGV' 7200 "$PY" -B docs/evidence/px8/dev-9-mutation/mutate.py \
  docs/evidence/px8/dev-9-mutation/edits.json "$TMPDIR/mut9" < /dev/null
cat "$TMPDIR/mut9/SUMMARY-manual.jsonl" | "$PY" -c 'import json,sys; [print(json.loads(l)["id"], json.loads(l)["status"], json.loads(l)["restore_equal"]) for l in sys.stdin]'
git status --short   # every mutated file restored; only untracked TMPDIR output is new

# 4. the full suite and the frozen checks (expect Ran 849, OK, exit 0 / OK: 15 frozen items)
perl -e 'alarm shift; exec @ARGV' 2400 "$PY" -B -m unittest discover -s tests -t tests < /dev/null
"$PY" -B scripts/verify_frozen_items.py < /dev/null

# 5. process and /tmp checks (expect no fixture process, nothing new outside the VPS TMPDIR)
pgrep -fl "px8-d9v" | grep -v pgrep || echo "(no fixture process alive)"
ls -1 /tmp/anjir 2>/dev/null; ls -ld /tmp/anjir-ctl 2>/dev/null || echo "(no /tmp/anjir-ctl)"
```

Note for the VPS run: the migrated fixtures never start `sandbox-exec`, `bwrap`, `strace`, the real daemon or
the production endpoint; every backend/process edge is a Python double, so these commands are safe inside the
pm's own seat. If a fixture bind fails, that is a test failure (not a skip): the two incidental
`PermissionError` skips belong to Task 10's sites, not to these.

## 10. Writes outside the copy and `TMPDIR`

**None.** Every scratch file, directory, script, redirect and socket of this run is under
`/private/tmp/px8-d9` (`checks/`, `red9/`, `probe1/`, `dbg1.py`) or inside the copy (`.devrun/px8/dev/`,
`docs/evidence/px8/dev-9-mutation/`). No `/tmp` redirect, no `cp` to `/tmp`, no empty directory created there;
the check is §8's python `lstat` scan plus the "every `/tmp` path named by a recorded command" grep, both in
`process-and-tmp-checks.txt`. Nothing under `~/work`, `~/.anjir` (the interpreter was executed, nothing else),
`~/.pi`, `~/.claude*`, `~/.codex`, `~/.cache` was read or written; no live anjir/Pi session was touched; no
network; nothing installed; no sudo.

## 11. Mistakes made in this run

1. **A dead duplicate in `seat_recorder.py`.** My first rewrite left two definitions of `_preflight`,
   `_child_env` and `_resolve_project`/`_PreflightError` above the live ones (an editing artifact, not a design
   choice). The full suite passed on that tree (`20261020T054207Z-S-849`, 849 OK) because the live definitions
   shadowed the dead ones, but the mutation driver caught it: an anchor occurred twice. I removed the dead block,
   then re-ran the four focused suites, the full suite and the frozen check on the corrected bytes — the results
   in §7 are the corrected tree's. The intermediate 849 OK run is kept in `.devrun/` but is not the evidence.
2. **The first evidence commit accidentally contained the product change.** I staged the evidence directory
   before splitting the commits, so `feat(…)` included it. I `git reset --soft` to `872bbb6`, unstaged, committed
   the code alone (`74bb2a2`), then the evidence (`458ec99`). No bytes changed in the reset; `git show --stat`
   for each commit lists exactly what its subject says.
3. **Two mutation rows survived on the first pass** (`M19-recorder-local-spawn-fallback`,
   `M20-recorder-ignores-guard-refusal`) because the carrier file was the wrong one and the fixture runner did
   not record the pre-spawn edges. I strengthened the fixtures (a CLI-client carrier in `test_seat_runner.py`;
   `provision_grants`/`self_test` edge recording plus a "no edge reached on a CLI refusal" assertion in
   `test_s15`) and re-ran all 16 rows from scratch rather than editing the disposition.
4. **`find -newermt` on BSD silently matched everything** for the ISO-Z timestamp I first used, which would have
   made the `/private/tmp` check meaningless. I replaced it with an explicit python `lstat` scan and said so in
   the evidence file, so the pm does not read `find`'s silence as proof.
5. **Two fixture mistakes fixed during the migration, recorded for honesty:** the fixture CLI subprocesses first
   inherited `support.Base`'s `CLAUDE_HOME`/`CODEX_HOME` and were refused by the harness-home rule (now
   `clean_env()` clears every alternate harness home and exports `ANJIR_DB`), and `test_cli_guards` first drove
   the in-process CLI with `io.StringIO` streams, which cannot be sent as descriptors (now real files below
   TMPDIR, with the output read back).

## Verdict

Task 9's Mac steps are done as the plan says (with the recorded choices above): the CLI routes through the
validated host runner with single-occurrence `--brief`, preflight refusals are refuse-mode requests with no
descriptors, there is no local spawn and no `ensure_runner` call, the Task-8 actor shim is removed with the CLI
path's behaviour shown by test, the four fixture files are migrated with no method added or removed (+1
`test_cli_guards`), M18–M20 are 16/16 killed with byte-equal restores, the frozen checks pass, the final suite is
**849 OK**, and both 20× loops are 20/20. No fixture process is alive and nothing new exists directly under
`/private/tmp` (other than `px8-d9`), under `/private/tmp/anjir` (other than the pre-existing `s24`, `s29`) or
`/private/tmp/anjir-ctl`. The VPS half is handed to the pm in §9.

OK
