# PX8 Task 1 dry run — revision 3

Dry-run seat (process §2.3(d), §2.6). Plan `docs/plans/2026-10-18-anjir-px8.md` **revision 3**, Task 1
("Add the ledger without changing historical seats"). Detached copy `dr-px8-3`, a git clone of branch
`px8` at `50ecda4`. Every command ran in that copy with
`TMPDIR=/private/tmp/claude-501/-Users-user-VSCode-anjir/c9c8f823-ad2f-4146-99be-c40f4ce5898f/scratchpad/dr-px8-3-tmp`
(outside every git tree) and `< /dev/null`; `PY=/Users/user/.anjir/venv/bin/python` (3.12.14).
Evidence is under `.devrun/px8/dry/` with one `<UTC timestamp>-<label>.{cmd,out,err,rc}` quadruple per
command (`.devrun/px8/dry/run.sh` is the wrapper); mutation evidence is
`.devrun/px8/dry/mutations/` (`SUMMARY-task1.jsonl`, one record per edit); mutmut evidence is
`.devrun/px8/dry/mutmut/task-1/` and `.devrun/px8/dry/mutmut/stats-*`. No git write, no install of a
project dependency, no network call by this seat. The two earlier dry runs (`dr-1-deepseek.md`,
`dr-2-deepseek.md`) were read for their findings only; none of their code was reused.

## 0. Input hash

    $ shasum -a 256 docs/plans/2026-10-18-anjir-px8.md < /dev/null
    e854d7837cf68aeaab8ec96efc38ae47463a5bdca3ffd30536186bd7b034fcf6  docs/plans/2026-10-18-anjir-px8.md

Matches the brief. `20261018T112244Z-00-input-hash.{out,rc}` (exit 0).

## 1. Merged-base fact re-check

**Done as written, with recorded choices C1–C2.** This tree *is* the base; SO2a is not merged, so the
plan's SO2a-specific instruction (re-derive served state/config database resolution after the `config.db`
split) has nothing to re-derive. Evidence `20261018T112315Z-01-merged-base-recheck.out`:

| Check | Result |
| --- | --- |
| HEAD is the expected base | `50ecda4 docs(px8): implementation plan revision 3 …` |
| Worktree clean apart from the brief | `?? BRIEF.md` only |
| All PX8 existing-file targets present | 31 of 33 present; `docs/reviews/px8-retro.md` and `anjirlib/defaults/manifest.toml` absent (later-task outputs, no collision) |
| New-path collisions | all 11 new paths free |
| No `config.db` anywhere | `find . -name config.db` → empty; `anjirlib/defaults/` does not exist |
| Class-(a) import-time subprocess probe intact | `tests/support.py:265` `subprocess.run` at import — the (a) classification still holds |
| Pinned gate ref exists | `git cat-file -e 78a0734^{commit}` → exit 0 |
| Baseline discovery | **`Ran 818 tests in 190.699s`, `OK`, exit 0** (`03-baseline-suite.{out,err}`) — matches the plan's supplied 818, so no SO2a delta B is due |

Also probed before writing any test (`20261018T112715Z-02-probe-v0v1v2.out`): on this base a
`user_version` 0 and 1 ledger reach version 2 through `connect()`, and a **`user_version=2` ledger with
no `seat_runs` table stays at 2 and gets no `seat_runs`** — that is the gap the plan's third call site
fills, confirmed independently of the earlier reports.

## 2. Dry-run-2 findings F1–F12 against revision 3

Verdict per finding; the plan line is `docs/plans/2026-10-18-anjir-px8.md` (revision 3).

| # | Resolved? | Plan line / evidence |
| --- | --- | --- |
| F1 (db.py anchors off by a block) | **Yes** | Line 56 now cites `db.py:96-123,288-301,363-369`; line 59 says "Insert `elif version >= SO_SCHEMA_2:` immediately after `if version == SO_SCHEMA_1:` and its migrate/report body, before journal-mode/checkpoint (`db.py:363-369`)". Measured on this base (`59-check-anchors.out`): `363` is `if version == SO_SCHEMA_1:`, `368` is `PRAGMA journal_mode=WAL`, `288` is `def _apply_schema`, `301` is its last statement. Every anchor is now exact. |
| F2 ("append to SCHEMA" ambiguous) | **Yes** | Line 59: "Append the 16 spec §11 columns **inside the existing single `seat_runs` CREATE TABLE declaration in SCHEMA** (not trailing ALTER statements), and the same 16 tuples to MIGRATIONS". Implemented that way; `SCHEMA.split("CREATE TABLE IF NOT EXISTS seat_runs")[0]` still excludes both new tables, so `tests/test_seat_runs.py:13,330,344` stay meaningful. |
| F3 (index name/autoindex ambiguity) | **Yes** | Line 58 names `seat_write_reports_project` and says "select the one `PRAGMA index_list(seat_write_reports)` entry with `origin='c'` … and assert its `PRAGMA index_info` columns exactly `(project_id,run_id,at,id)`". Implemented literally; the assertion also records the `sqlite_autoindex_seat_write_reports_1` row separately, as F3 asked. |
| F4 (carrier cannot kill open/stale) | **Yes** | Line 58: "Mutmut uses both test_seat_runs.py and test_seat_reports.py"; line 306/398 and the class-(a) table (line 313) give `tests_dir = ["tests/test_seat_runs.py", "tests/test_seat_reports.py"]`. Measured: the two new predicate sites are now reached and killed (M3a rows all KILLED; `x_executed_predicate__mutmut_*` has **zero** survivors in `mutmut/task-1/seat_runs/results.out`). |
| F5 (false "SCHEMA-only survives" parenthetical) | **Yes** | Line 346 M1 no longer contains the parenthetical. All 16 column edits (SCHEMA+MIGRATIONS together) are killed; see §4. |
| F6 ("user_version stays 2" over all four fixtures) | **Yes** | Line 58 now: "the installed v2 fixture keeps user_version 2, while the v0/v1 fixtures advance to 2". Implemented as two separate expectations. |
| F7 (vacuous stale/open seed, roster shape) | **Yes** | Line 58 now requires both recent and older-than-RUN_WINDOW open executed rows, `roster.toml` beside the ledger (`roster.py:146-152`), and `[s['runs'] for s in roster.roster_data(conn, project)['seats']]` via `open_run_counts` (`roster.py:193,202`). Implemented literally (seeds at `now-30`, `now-90000`, plus old refusal/PM rows). |
| F8 (M2/M3 shared rows, wrong Task-1 carriers) | **Yes** | Line 60 names "Task-1 M1/M2a/M3a/M3d" only; line 347 gives `M2a / 1` and `M3a / 1` separately from `M2b / 5`, `M2c / 6`, `M3b / 8`, `M3c / 9`; `test_seat_actor.py` is no longer an M3a carrier. See §4 for one residual gap (F6 below). |
| F9 (literal `paths_to_mutate` TOML does not run) | **Yes** | Line 306 and the six-row table (lines 310–317) now prescribe the full-source copy plus `only_mutate`. Verified: `paths_to_mutate = ["."]` + `only_mutate` runs (db 579 mutants, seat_runs 830), whereas the base tree with the two-file `tests_dir` cannot even collect stats because `tests/test_seat_reports.py` does not exist there (§5, F8 below). |
| F10 (pre-existing survivor inheritance) | **Yes** | Line 308 now requires a per-mutant `survivors.md` row (id, function, diff hash, base result, task result, disposition, evidence), per-mutant carry-over labels, and forbids a numeric-id comparison across changed bodies. Produced: `.devrun/px8/dry/mutmut/task-1/survivors.md` (396 db rows + 60 seat_runs rows = **456
individual rows**: 196 survived + 260 no-tests ids), keyed by function+diff hash. |
| F11 (subtest growth vs count) | **Yes** | Line 58 now states the +127-line same-12-method growth and "count stays +2". Measured here: `tests/test_seat_runs.py` **+126/−2 lines, 12 `def test_*` before and after**; suite 818 → 820. |
| F12 (sub-range line anchors) | **Yes** | Line 56 now anchors the four readers by name *and* by function head (`guard_rules` (33), `open_run_counts` (73), `stale_open_runs` (83), `report_data` (155)); all four measured exact (`59-check-anchors.out`). |

## 3. Task 1, step by step

### Step 1 — the two failing methods first: **done with recorded choices C3–C6**

Created `tests/test_seat_reports.py` with **only** `test_ledger_migration` and `test_kind_filtering`, and
extended the existing methods the plan names (`test_s16_connect_adds_table`, `test_s16_phase_guards`,
`test_s17_claude_history`, `test_s15_metrics_command`, `test_s06_no_rows` in `tests/test_seat_runs.py`;
`test_t10_context_pointers` in `tests/test_occupancy.py`). `grep -c 'def test_' tests/test_seat_runs.py`
= 12 before and after; no method added or deleted there.

Red run, before any product change:

    $ U test_seat_reports.py  → Ran 2 tests, FAILED (failures=4, errors=10)   (…-04-red-seat-reports)
    $ U test_seat_runs.py     → Ran 12 tests, FAILED (failures=1, errors=3)   (…-05-red-seat-runs)
    $ U test_occupancy.py     → Ran 36 tests, FAILED (errors=1)               (…-06-red-occupancy)

Decisive failures: `sqlite3.OperationalError: no such table: seat_write_reports`,
`table seat_runs has no column named kind`, `{} != {'dev@p': 1}` (open counts), and an empty
`origin='c'` index list. These are the schema/filter assertions the plan predicts, not import errors.

### Step 2 — the code change: **done with recorded choices C7–C9**

* `db.py` SCHEMA: the 16 §11 columns appended inside the one `seat_runs` statement; `seat_write_reports`
  + `seat_write_reports_project` + `seat_recorder_cursors` appended **after** it.
* `db.py` MIGRATIONS: the same 16 tuples; no SO version bump, no backfill.
* `db.py` `connect()`: `elif version >= SO_SCHEMA_2:` after the `SO_SCHEMA_1` branch, before
  journal-mode/checkpoint; `BEGIN IMMEDIATE` → re-read `PRAGMA user_version` → `_apply_schema(conn)` →
  `COMMIT`, with `ROLLBACK` on `BaseException` when `in_transaction` then re-raise. `_apply_schema` keeps
  its per-column `PRAGMA table_info` checks and does not use `executescript`. The read-only branch is
  untouched.
* `seat_runs.executed_predicate(alias='')` → `(kind IS NULL OR kind='seat')` / `(r.kind IS NULL OR
  r.kind='seat')`; used in `guard_rules`, `open_run_counts`, `stale_open_runs`, `report_data`
  (filtering before `PHASES.index`), each with a `PRAGMA table_info` kind-absent fallback.
* `occupancy.context_pointers`: run-log pointers only for executed seats, same kind-absent fallback;
  harness-ref emission unchanged for every kind.

Green: `U test_seat_reports.py` OK, `U test_seat_runs.py` OK, `U test_occupancy.py` OK
(`…-65-green-seat-reports-12`, `…-16-green-seat-runs-2`, `…-41-green-occupancy-3`).

### Step 3 — focused commands, Task-1 mutations, class-(a) mutmut, S, frozen: **done, one finding (F6)**

Focused: the three commands above, all OK.

Mutations (`SUMMARY-task1.jsonl`): the plan's Task-1 rows M1, M2a, M3a, M3d expanded into **43
independent single edits**. **43 killed, 0 survived**; every restore byte-identical (`restore_equal:
true`), every post-restore rerun OK. Three extra probes were needed to close gaps the plan's own wording
leaves implicit — recorded as F6, F9 and C10 below.

S, once, unmutated:

    $ $PY -B -m unittest discover -s tests -t tests < /dev/null
    Ran 820 tests in 188.328s
    OK                                             (exit 0)

stdout/stderr separate: `.devrun/px8/dry/20261018T131846Z-67-FINAL-suite.{out,err}`, `.rc` = 0.
Re-run once more on the final tree after the last test edit (`…-77-FINAL-suite-confirm`):
`Ran 820 tests in 189.181s`, `OK`, exit 0.
**820 = 818 + 2**, exactly the plan's cumulative figure. `git status --porcelain -- testdata docs` is
empty: no snapshot or fixture edit.

Frozen: `OK: 15 frozen items byte-identical to e0129c1`, exit 0 (`…-68-FINAL-frozen.out`).

### Step 4 — stop

Stopped at Task 1's last step. Task 2 was not started. Final tree:
`M anjirlib/core/{db,occupancy,seat_runs}.py`, `M tests/{test_seat_runs,test_occupancy}.py`,
`?? tests/test_seat_reports.py`, plus untracked `BRIEF.md` and `.devrun/`. No commit, add, stash,
checkout, reset or branch. File hashes are in §6.

## 4. The Task-1 mutation run in detail

| Group | Edits | Killed |
| --- | --- | --- |
| M1: each of the 16 columns omitted from SCHEMA **and** MIGRATIONS in one edit | 16 | 16 |
| M1: remove `seat_write_reports_project` / `seat_write_reports` / `seat_recorder_cursors` | 3 | 3 |
| M1: omit one MIGRATIONS tuple only (`kind`, `run_area`) | 2 | 2 |
| M1: remove the connect v2 `_apply_schema` call | 1 | 1 |
| M1: remove `BEGIN IMMEDIATE`/`COMMIT` pairing | 1 | 1 |
| M1: move the version re-read outside the lock | 1 | 1 |
| M1: backfill `kind='seat'` / `self_test='pass'` | 2 | 2 |
| M2a: remove the four-class CHECK / remove `source_key UNIQUE` | 2 | 2 |
| M3a: remove the predicate from each of the four readers | 4 | 4 |
| M3a: drop NULL kinds from the predicate | 1 | 1 |
| M3a: group the PM phase before filtering | 1 | 1 |
| M3a: remove the kind-absent fallback in each of the four readers | 4 | 4 |
| M3a: drop the alias prefix in `executed_predicate` | 1 | 1 |
| M3d: `occupancy.context_pointers` — include refusal log / include PM log / drop legacy kind-less pointers / drop harness-ref | 4 | 4 |
| **Total** | **43** | **43** |

Supplementary probes outside the plan's rows (kept separate, `SUMMARY-lock-extra.jsonl`,
`SUMMARY-guard-pm.jsonl`, `SUMMARY-pmleak.jsonl`):

* `LOCK-apply-schema-before-begin`, `LOCK-no-begin-only`, `LOCK-no-commit-only` — all killed, the last two
  by an explicit named assertion (F9's fix).
* `PM-guard_rules-admit-pm-row` — **survived** (F6).
* `PMLEAK-{report_data,open_counts,stale}-admit-pm` — killed; `PMLEAK-guard_rules-admit-pm` — survived
  (same gap as F6).

## 5. mutmut

### Task 1, `[tool.mutmut]` exactly as the plan's table states (line 312/313)

Scratch copies under `TMPDIR/mutmut/task-1/<module>/`, source copied with `mutants/`, `.devrun/`, `.git/`
and `__pycache__` excluded; `mutants/` lives in the scratch copy. Commands:
`uvx --python 3.12 --with pytest mutmut==3.8.0 run` then `… results`, both exit 0.

| Module | mutants | killed | survived | no tests |
| --- | --- | --- | --- | --- |
| `anjirlib/core/db.py` | 579 | 183 | **140** | 256 |
| `anjirlib/core/seat_runs.py` | 830 | 770 | **56** | 4 |

Base comparison (unchanged `HEAD` tree, `tests_dir = ["tests/test_seat_runs.py"]` because
`tests/test_seat_reports.py` does not exist on the base):

| Module | mutants | survived | no tests |
| --- | --- | --- | --- |
| `anjirlib/core/db.py` | 561 | 135 | 256 |
| `anjirlib/core/seat_runs.py` | 780 | 37 | 36 |

Per-mutant adjudication is in `.devrun/px8/dry/mutmut/task-1/survivors.md` — **456 rows**, one per
surviving *and* per `no tests` mutant, keyed by function+diff hash because numeric mutant ids are not
comparable across the changed bodies (the plan says so at line 308). Summary:

* **All survivors in PX8's new code are SQL-case-only.** All 28 new-code survivors (`x_connect`,
  `x_open_run_counts`, `x_stale_open_runs`, `x_report_data`, `x_guard_rules`, `x__has_kind`) change only
  the letter case of a SQL keyword or identifier (`select`/`SELECT`, `pragma table_info`/`PRAGMA
  TABLE_INFO`, `rollback`/`ROLLBACK`, …). `.devrun/px8/dry/20261018T130650Z-58-probe-sql-case-equivalence.out`
  measures that SQLite parses those pairs identically and that `sqlite3.Row` lookups are case-insensitive
  (`r["PHASE"]` == `r["phase"]`, `r["N"]` == `r["n"]`). `executed_predicate` itself has **zero**
  survivors.
* The `db.py` new-property survivors are exactly 5, all `x_connect` case-only mutations of
  `BEGIN IMMEDIATE`/`COMMIT`/`ROLLBACK`/`PRAGMA user_version`/`journal_mode`. `x_connect__mutmut_82/83`
  (`ROLLBACK` → `None`/`'XXROLLBACKXX'`) were survivors of the earlier tree and are **killed** after the
  rollback subtest was added.
* The remaining 111 `db.py` and 10 `seat_runs.py` survivors are pre-existing, unchanged-property
  carry-over (`_snapshot_before_so`, `_stage_so_schema`, `_checkpoint`, `_backup_with_deadline`, `event`,
  `start`, `finish`, `union_minutes`, `report_data`'s pre-existing `no such table` guard). Each has its
  base row in `survivors.md`.
* `no tests`: 256 `db.py` + 4 `seat_runs.py`, all pre-existing functions (`_replacement_before_restore`,
  `restore`, `_try_event`, `suggested_actor_id`, …), listed individually in `survivors.md`. **None is in
  a changed migration/kind/alias path.**

### Stats-only preflight (review round 2, finding 14; plan lines 308, 408)

One result per module, on separate unchanged-base scratch copies under `TMPDIR/mutmut/stats/<module>/`
with each row's working TOML, running the plan's exact command
`uvx --python 3.12 --with pytest mutmut==3.8.0 run '__px8_stats_only_no_matching_mutant__*' < /dev/null`:

| Module | exit | stats collected? | selected mutant executions | exact result |
| --- | --- | --- | --- | --- |
| `context.py` | **1** | **yes** (`mutants/mutmut-stats.json`, `stats_time` 0.72, 8 mangled functions, 1 file mutated) | 0 | `AssertionError: Filtered for specific mutants, but nothing matches / Filter: ('__px8_stats_only_no_matching_mutant__*',)` |
| `refresh.py` | **1** | **yes** (`stats_time` 5.21, 16 mangled functions, 1 file mutated) | 0 | same `AssertionError` |
| `handoffs.py` | **1** | **no** | 0 | `SUBFAILED(import_='mutmut.mutation.trampoline') tests/test_handoffs.py::TestHandoffsStructural::test_f10_import_and_callback_binding` → `failed to collect stats. runner returned 1` |
| `outbox.py` | **1** | **no** | 0 | `SUBFAILED(importfrom='mutmut.mutation.trampoline') tests/test_outbox.py::TestOutboxStructural::test_f9_import_direction_and_facade_routes` → `failed to collect stats. runner returned 1` |

So the plan's stated assumption is **half right and half wrong**, and the plan's own fallback rule
applies: context and refresh do collect stats and then reject the nonmatching selector (`AssertionError`),
while handoffs and outbox never reach stats at all. Evidence: `.devrun/px8/dry/mutmut/stats-{context,
refresh,handoffs,outbox}-final.{out,err}` and `mutmut/stats-*-plain.{out,err}`. See F5 and F8.

## 6. Findings

### F1 — minor — Task 1 step 1, line 58, "assert … the installed v2 fixture keeps user_version 2"
The sentence is now correct as revised, but the fixture it describes **cannot be built from `db.SCHEMA`**
the way the neighbouring fixtures are. A `user_version=2` "pre-PX8 installed" ledger has to be created
with the *old* `seat_runs` DDL plus `PRAGMA user_version=2`; slicing `db.SCHEMA` (the recipe the same
sentence and `tests/test_seat_runs.py:13,330` use) yields the *new* 34-column table, so the "all 16 new
columns absent" precondition silently disappears and the migration assertion becomes vacuous. I built the
fixture from an explicit 18-column DDL (C3). **Fix:** say the v2 fixture uses the historical 18-column
`seat_runs` DDL, not a `db.SCHEMA` slice, because `SCHEMA` is the post-PX8 shape.

### F2 — minor — Task 1 step 1, line 58, "Add a two-connection concurrent-first-connect subtest"
Three details the sentence does not give, each of which changes whether the test can be written at all:
(a) the instrumented connection wrapper must forward attribute **assignment** (`db.connect` sets
`conn.row_factory`) as well as `execute`, or the proxy breaks `connect` before the lock is reached;
(b) every `sqlite3` call has to stay on the thread that created the connection (`ProgrammingError: SQLite
objects created in a thread can only be used in that same thread`), so the per-connection schema/row
assertions must be made *inside* each worker and recorded, not after `join`; (c) the holder/second labels
must be fixed at `connect` time — deriving them from "has `_apply_schema` run yet" labels both
connections the same. **Fix:** name the wrapper contract (forward `row_factory`/`in_transaction`/`close`),
state that assertions run on the owning thread, and say the labels are assigned at connect time.

### F3 — minor — Task 1 step 1, line 58, "Seed … open legacy/seat rows both inside and strictly older than RUN_WINDOW"
The seed shape is prescribed for executed rows only; the same sentence also requires that "stale/open
counts include only executed kinds", which is only meaningful if there are **old open refusal/PM rows
too**. With the prescribed seed alone, an implementation that forgets the predicate still returns the
right stale list, because the refusal/PM rows are recent and filtered by the time window instead. I added
`now-90000` refusal and PM rows (C5). **Fix:** say the seed also includes at least one open refusal and
one open PM row strictly older than `RUN_WINDOW`.

### F4 — minor — Task 1 step 3, line 60, "with the working TOML below"
There is no TOML "below" inside Task 1. The nearest `[tool.mutmut]` block is ~250 lines later, at line
308–317, and the Task-1 text itself contains no `paths_to_mutate`, no `[tool.mutmut]` and no mutation-row
table (`docs/plans/2026-10-18-anjir-px8.md` Task 1 span, lines 52–61). A developer executing Task 1 in
isolation has to leave the task section to find the configuration, and the M1/M2a/M3a/M3d row text is in
the same later table. **Fix:** inline the two Task-1 TOML blocks (db, seat_runs) and a pointer to the M1/
M2a/M3a/M3d rows in Task 1 step 3.

### F5 — major — mutation procedure, line 308, the stats-only preflight is not executable as written
`run '__px8_stats_only_no_matching_mutant__*'` **does not behave as the plan assumes for two of the four
modules**. Measured on unchanged-base copies:

* `context.py` and `refresh.py`: stats are collected (a real `mutmut-stats.json` is written, 8 and 16
  mangled functions), then mutmut raises `AssertionError: Filtered for specific mutants, but nothing
  matches` and exits 1. The plan's fallback ("records the exact error and stops for a corrected literal
  stats-only invocation") therefore fires even though the preflight's *purpose* — prove stats collect —
  succeeded. There is no invocation that both selects zero mutants and returns 0: `run --help` shows only
  `--max-children`, so any mutant-name argument that matches nothing aborts.
* `handoffs.py` and `outbox.py`: stats are **not** collected at all. The frozen structural tests
  (`test_f10_import_and_callback_binding`, `test_f9_import_direction_and_facade_routes`) reject
  `mutmut.mutation.trampoline` as a non-stdlib import of the mutated module, so `failed to collect stats.
  runner returned 1` before any mutant is considered. The same two modules are exactly the Task-11
  class-(a) carriers, so Task 11's mutmut evidence is blocked by a frozen scanner, not by the task's own
  code.
**Fix:** split the preflight into (a) a stats-only step that is allowed to exit 1 with the
`nothing matches` message *provided* `mutants/mutmut-stats.json` exists and is non-empty, and (b) an
explicit exception for `handoffs.py`/`outbox.py`: their structural tests import-scan the mutated module,
so either the preflight uses a scanner-exempt copy (mutating a tree whose frozen scanner is the
baseline one, which is what the frozen check itself requires) or those two modules are reclassified from
(a) to (b) with manual rows only.

### F6 — major — Task 1 step 1/3 + mutation row M3a, line 58/347, PM rows are not observable in `guard_rules`
The plan requires guard history to "include only executed kinds" and to seed PM rows with `phase=''`. With
the spec's PM shape (`slice=''`, `phase=''`, `seat='pm'`, `kind='pm-session'`), an implementation that
forgets the predicate in `guard_rules` **cannot be observed**: `guard_rules` filters `WHERE slice=?` and
PM rows live on slice `''`, and the `qa`/`first-pass` branches only look at rows whose phase is one of
those two names. Two independent edits that add `OR kind='pm-session'` to `guard_rules` survived
(`SUMMARY-guard-pm.jsonl`, `SUMMARY-pmleak.jsonl`). `report_data`, `open_run_counts` and
`stale_open_runs` are observable because they are slice-agnostic or grouped. So M3a's "remove the kind
predicate independently from guard_rules" is carried only by the *refusal* rows and the NULL-kind rows, not
by PM rows, which contradicts the same sentence's "Seed open refusal/PM rows (including phase='') … Assert
guard history … include only executed kinds". **Fix:** either state that `guard_rules`'s PM case is
unobservable by construction and is covered by the predicate's unit assertion plus the other three
readers, or seed a PM row on the *slice under test* (which is not the spec's PM shape) and say so
explicitly.

### F7 — minor — Task 1 step 1, line 58, "Independently assert new CREATE TABLE/index statement placement after seat_runs"
"Placement after `seat_runs`" is asserted against `db.SCHEMA.index(...)`, which is a *text* position. That
is satisfiable while the new tables are still outside the `seat_runs` statement, so it does not pin what
the plan wants (`SCHEMA` remains a complete, sliceable DDL). It also does not pin the *order between* the
two new tables or the index's position relative to its table. I added an explicit
`SCHEMA.index("seat_write_reports_project") > SCHEMA.index("CREATE TABLE … seat_write_reports")`
assertion (C7). **Fix:** say which pairs of positions must be ordered, or say the assertion is "both new
`CREATE TABLE`s appear after the `seat_runs` statement and the index after its table".

### F8 — minor — mutation procedure, line 308/313, the base comparison is not runnable with the prescribed `tests_dir`
"Before Task 1 run the same configuration on the unchanged base" cannot be done literally for `db.py` or
`seat_runs.py`: the prescribed `tests_dir` names `tests/test_seat_reports.py`, which **does not exist on
the base**, so mutmut exits 1 at stats collection (`BadTestExecutionCommandsException: Failed to run
pytest with args: [… 'tests/test_seat_reports.py']`). I ran the base with
`tests_dir = ["tests/test_seat_runs.py"]` and recorded that as the deviation
(`mutmut/task-1/base-db-literal/run-literal.{out,err}`). This also means the base survivor counts the plan
quotes (`563 mutants/135 survived` for db; `44` for the two-carrier seat_runs) are not reproducible from
the base tree at all — the base numbers have to come from a different configuration. **Fix:** say the
base run uses only the test files that exist on the base, and give the base numbers for that
configuration (measured here: db 561/135/256, seat_runs 780/37/36 with the single carrier).

### F9 — minor — mutation row M1, line 346, "remove BEGIN IMMEDIATE/commit pairing … deterministic concurrent-first-connect lock/order assertion"
The required failure mode is "an explicit lock/order assertion, not scheduler luck". Two of the three
natural edits do not produce one by default: removing `COMMIT` made my first version die with
`IndexError: list index out of range` (indexing `commits[label][0]` on an empty list), and moving
`_apply_schema` before `BEGIN` died with a *timing* assertion (`0.0116 not greater than or equal to 0.3`)
that depends on the 0.4 s artificial delay rather than on an order fact. I added an explicit
`assertTrue(commits[label], "… never executed COMMIT under the lock")` and a recorded
`read-version`-inside-`[begin-acquired, commit]` order assertion, after which all three edits fail with a
named assertion (`SUMMARY-lock-extra.jsonl`). **Fix:** state the two explicit assertions the concurrent
subtest must contain (every connector COMMITs; the version re-read timestamp lies inside its own
`BEGIN IMMEDIATE`…`COMMIT` window), so the kill does not depend on an `IndexError` or a sleep.

### F10 — minor — Task 1 step 2, line 59, "re-read `PRAGMA user_version` and column presence inside the lock"
`_apply_schema` already re-reads column presence for every migration entry, so a second explicit
`PRAGMA table_info` read inside the lock is dead code that no test can distinguish: I added it, and the
subsequent mutation run could not kill it (`M1-re-read-outside-lock` is killed only by removing the
*version* re-read). The literal instruction and the "use existing `_apply_schema` per-column check"
instruction in the same sentence pull in opposite directions. I kept the version re-read (killed) and
recorded the column re-read as satisfied by `_apply_schema` (C8). **Fix:** say "re-read `PRAGMA
user_version` inside the lock and call `_apply_schema`, whose own per-column checks are the presence
re-read", or name the separate presence check and the assertion that must kill it.

### F11 — minor — Task 1 step 1, line 58, "assert `[s['runs'] for s in roster.roster_data(conn, project)['seats']]`, keyed by the seeded seat address"
Two shape problems: `roster_data` returns `runs` **per seat**, so the assertion must be over the list (or
a name→runs mapping) and the "keyed by the seeded seat address" phrasing does not describe the returned
value; and `roster_data` only reports a seat's runs when the roster declares that seat, so the assertion
needs a `roster.toml` naming the seeded address's seat — which the sentence does say, but only after the
assertion it qualifies. Measured: with the roster in place the value is `{'dev': 1, 'qa': 0}`. **Fix:**
give the exact expected value form, e.g. `{s['name']: s['runs'] for s in …} == {'dev': 1, 'qa': 0}`.

### F12 — minor — Task 1 step 1, line 58, "verify file bytes and user_version unchanged" (read-only fixture)
The bytes comparison is only meaningful if the reader does not open a WAL sidecar. `db.connect(path,
readonly=True)` uses `?mode=ro` and falls back to `immutable=1`, so a `-wal`/`-shm` pair left by the
fixture's writer changes the *directory* but not the main file; the assertion as written passes while a
stray `-wal` file exists. I closed every writer connection before hashing and asserted the main-file bytes
only (C9). **Fix:** say "the main database file's bytes" and require the fixture writer to be closed
first, or assert the directory listing too.

### F13 — minor — Task 1 step 1, line 58, "Only the two named new methods are added; no sibling method for this case"
Unambiguous for `tests/test_seat_reports.py`; but the same step also mandates five new subtest blocks
inside four existing `tests/test_seat_runs.py` methods and one `tests/test_occupancy.py` method, so the
"count stays +2" claim is only true for *discovered methods*. Measured here: `tests/test_seat_runs.py`
grew **+126/−2 lines** with 12 methods unchanged, `tests/test_occupancy.py` **+48 lines** with 36 methods
unchanged, and the suite went 818 → 820. Recorded so the count is not read as "no test changes" — the
plan's own line 58 already says this (dry-run-2 F11), so this is only a pointer, not a defect.

### F14 — minor — Task 1 step 3, line 60, "Store old-row before/after comparisons"
Nothing in Task 1 says *where* these go, and `.devrun/px8/facts/task-N/` is the plan's general evidence
location (line 42) while the mutation procedure says `.devrun/px8/facts/task-N/mutations/<module>/`
(line 308). For a dry run under a detached copy the plan's own evidence rule is "capture under
`.devrun/px8/facts/task-N/`", which does not exist in this clone. I used `.devrun/px8/dry/` throughout
(C10) and stored the before/after row tuples inside `mutations/*.json` per edit. **Fix:** name the
evidence directory for Task 1 explicitly, as the other tasks' command convention does.

### F15 — minor — line 56, `Files:` list omits `tests/test_occupancy.py`
Task 1's `Files:` line lists `tests/test_occupancy.py:1514 (test_t10_context_pointers)` — present — but
does **not** list `anjirlib/core/occupancy.py` in the "modify" set even though step 2 explicitly requires
changing `occupancy.context_pointers` and M3d names it as a target. The file does appear at line 56 as
`anjirlib/core/occupancy.py:861-875 (context_pointers)`, so the list is complete in substance; the
`Files:` line's "modify … `anjirlib/core/seat_runs.py` … `anjirlib/core/occupancy.py:861-875`" phrasing
reads as if occupancy were a read-only reference next to the two `tests/` anchors. Recorded because a
developer scanning only the first half of the line can miss that a product file changes (C11). No test
consequence.

## 7. Recorded choices

* **C1** — SO2a is not merged; "re-derive served state/config database resolution after SO2a's `config.db`
  split" has no target in this base. Verified no `config.db` and no `anjirlib/defaults/` exist, so the
  "never send config.db as the run ledger" hazard cannot arise here.
* **C2** — The merged-base re-check was done against this clone's HEAD (`50ecda4`), which *is* the base,
  rather than against a hypothetical merged tree.
* **C3** — The pre-PX8 `user_version=2` fixture is built from an explicit historical 18-column `seat_runs`
  DDL, not a `db.SCHEMA` slice (see F1).
* **C4** — "Assert … the complete old row (all 18 old columns) unchanged" is implemented as
  `row[:18] == old_row` plus "every one of the 16 new columns is NULL", because `SELECT *` now returns 34
  columns and the plan's phrase would otherwise be unsatisfiable.
* **C5** — Added old open refusal/PM rows to the seed (see F3), and gave the `guard_rules` refusal case
  its own slice so no other first-pass row can mask it.
* **C6** — `test_kind_filtering`'s "metrics PHASES grouping" is asserted through `report_data`'s
  `phases`/`groups` keys plus a `metrics` CLI call on a slice holding only refusal/PM rows (which must
  report "no seat runs"), since `report_text` has no separate metrics entry point.
* **C7** — Placement is asserted as both "after the `seat_runs` statement" and "index after its table"
  (see F7).
* **C8** — The "column presence inside the lock" re-read is satisfied by `_apply_schema`'s own
  per-column `PRAGMA table_info` (see F10).
* **C9** — Read-only byte comparison is over the main database file only, with all writers closed first
  (see F12).
* **C10** — Evidence lives under `.devrun/px8/dry/` (not `.devrun/px8/facts/task-1/`) because this is a
  dry run in a detached copy (see F14).
* **C11** — `anjirlib/core/occupancy.py` is treated as a modified product file (see F15).
* **C12** — mutmut's `[tool.mutmut]` blocks are appended to the scratch copy's `pyproject.toml` with the
  plan's exact four lines; mutmut 3.8.0 warns that `paths_to_mutate`/`tests_dir` are deprecated in favour
  of `source_paths`/`pytest_add_cli_args_test_selection`, and the plan's form still works.

## 8. Measured result

* **Focused:** `test_seat_reports.py` `Ran 2 tests, OK`; `test_seat_runs.py` `Ran 12 tests, OK`;
  `test_occupancy.py` `Ran 36 tests, OK` (final runs `…-65`, `…-16`, `…-41`).
* **Full suite:** **`Ran 820 tests in 188.328s`, `OK`, exit 0** (confirmed again at 189.181 s on the final
  tree) — exactly the plan's 820 (818 + 2).
* **Frozen:** `OK: 15 frozen items byte-identical to e0129c1`, exit 0.
* **Mutations:** 43 independent Task-1 edits, **43 killed, 0 survived**; all restores byte-identical, all
  post-restore reruns OK. Three supplementary lock/PM probes: 3 lock edits killed, 2 PM edits survived
  (F6).
* **mutmut Task 1:** db 579 mutants / 183 killed / 140 survived / 256 no tests; seat_runs 830 / 770 / 56 /
  4. Base: db 561/135/256; seat_runs (single carrier) 780/37/36. All new-code survivors are SQL-case-only
  equivalents; every other survivor is an individually listed pre-existing carry-over.
* **Stats-only preflight:** context and refresh collect stats then exit 1 (`nothing matches`); handoffs
  and outbox fail stats collection on their frozen import scanners (F5).
* **Test count:** 818 → **820** (+2), `tests/test_seat_reports.py` is the only new file.
* **Final tree hashes** (`shasum -a 256`, so the pm can compare against a rerun):
  `db.py 9b2b0f08…5048c`, `seat_runs.py 4408b417…8166c6e`, `occupancy.py dada25f7…f6e045`,
  `tests/test_seat_runs.py 3905e1a3…720141`, `tests/test_occupancy.py 909f39be…210a17e`,
  `tests/test_seat_reports.py 61665de4…ba052c52`. `git status --porcelain` shows exactly those five
  modified files plus the one new test file and `DONE.md`/`BRIEF.md`; `testdata/` and `docs/` are
  untouched.

blocking: F5 — the plan's stats-only preflight (review round 2 finding 14, lines 308/408) is not
executable as written: for `context.py` and `refresh.py` mutmut collects stats and then exits 1 with
`AssertionError: Filtered for specific mutants, but nothing matches`, and for `handoffs.py` and `outbox.py`
(the Task-11 class-(a) carriers) stats collection itself fails because the frozen structural tests reject
`mutmut.mutation.trampoline` as a non-stdlib import of the mutated module — so no module produces the
"successful stats/clean/forced-fail collection" exit the plan requires, and Task 11's mutmut evidence
cannot be produced under the prescribed configuration. F6 (PM rows unobservable in `guard_rules`) is a
second, independent gap in the same task's declared mutation coverage.
