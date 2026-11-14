# PX8 Task 1 dry run — revision 4 (dry run 4)

Dry-run seat (process §2.3(c)/(d), §2.6). Plan `docs/plans/2026-10-18-anjir-px8.md` **revision 4**,
Task 1 ("Add the ledger without changing historical seats"). Detached copy `dr-px8-4`, a git clone of
branch `px8` at `36a0bf9`. Every command ran in that copy with
`TMPDIR=/private/tmp/claude-501/-Users-user-VSCode-anjir/5ed11d1f-7b7b-4162-8206-32e9ea35a14e/scratchpad/dr-px8-4-tmp`
(outside every git tree) and `< /dev/null`; `PY=/Users/user/.anjir/venv/bin/python` (3.12.14, same
as `python3` on this host). Evidence is `.devrun/px8/dry/` with one
`<UTC timestamp>-<label>.{cmd,out,err,rc}` quadruple per command (wrapper `.devrun/px8/dry/run.sh`,
environment `.devrun/px8/dry/env.sh`): 409 files. Manual-mutation evidence is
`.devrun/px8/dry/mutations/` (`SUMMARY-task1.jsonl`, one record per edit, plus saved originals);
mutmut evidence is `.devrun/px8/dry/mutmut/{task-1,base}/` and `mutmut/task-1/survivors.md`. No git
write, no install of a project dependency, no network call by this seat. `docs/evidence/px8/dr-3-deepseek.md`
was read for its findings only; none of its code was reused — every test and product edit below was
written fresh against this base.

## 0. Input hash

    $ shasum -a 256 docs/plans/2026-10-18-anjir-px8.md < /dev/null
    5aba48e14c28594d793bb2c63df6c6a34eee2f8364f59a5f1230ea96bf7f6a3b  docs/plans/2026-10-18-anjir-px8.md

Matches the brief. `…T135927Z-00-input-hash.{out,rc}`, exit 0.

## 1. Merged-base fact re-check (before Task 1)

**Done as written, with recorded choices C1–C2.** This tree *is* the base; SO2a is not merged, so the
plan's SO2a-specific instruction ("re-derive served state/config database resolution after SO2a's
`config.db` split") has no target. Evidence `…T135935Z-01-merged-base-recheck.out`,
`…T135941Z-02-baseline-suite.{out,err}`:

| Check | Result |
| --- | --- |
| HEAD is the expected base | `36a0bf9 docs(px8): plan revision 4 (Sol), review r3 + dry run 3 findings` |
| Worktree clean apart from the brief | `?? BRIEF.md` only |
| PX8 existing-file targets present | 31 of 33; `docs/reviews/px8-retro.md` and `anjirlib/defaults/manifest.toml` absent (later-task outputs, no collision) |
| New-path collisions | all 13 new paths free |
| No `config.db` / no `anjirlib/defaults/` | `find . -name config.db` empty; `ls anjirlib/defaults` → No such file |
| Class-(a) import-time probe still present | `tests/support.py:265` `subprocess.run` |
| Pinned gate ref exists | `git cat-file -e 78a0734^{commit}` → 0; `gate.sh` sha256 `25d48f32…4486`, `containment.sh` `9457683…7445` |
| Baseline discovery | **`Ran 818 tests in 182.910s`, `OK`, exit 0** — matches the plan's supplied 818, so no SO2a delta B is due |

Plan anchors re-measured (`…T140253Z-03-check-anchors.out`): `db.py:96-101` is the 18-column
`seat_runs` DDL; `288`/`301` are `_apply_schema`'s head/last statement; `363` is
`if version == SO_SCHEMA_1:` and `368` is `PRAGMA journal_mode=WAL`; `seat_runs.py` 33/73/83/155/192
are `guard_rules`/`open_run_counts`/`stale_open_runs`/`report_data`/`report_text`, 35 is the
`WHERE slice=?` clause, 194 the empty-slice rejection; `occupancy.py:861/875` and `900-908`;
`tests/test_occupancy.py:1514`; `tests/test_seat_runs.py:13,27,330`; `roster.py:146-152,193,202`.
All exact. A pre-write version probe (`…T140917Z-04-probe-versions.out`) confirmed independently that
on this base v0/v1/v2 all reach `user_version=2` **without** any of the 16 columns or the two tables —
the gap the third call site fills.

## 2. Dry-run-3 findings F1–F15 against revision 4

Plan line references are `docs/plans/2026-10-18-anjir-px8.md` revision 4; the revision mapping is
`## Revision 4 changes`, line 403 (rows 412–430).

| # | Resolved? | Plan line / what I measured |
| --- | --- | --- |
| F1 (v2 fixture not buildable from `db.SCHEMA`) | **Yes** | Line 58 now says "build from the explicit historical 18-column `seat_runs` DDL at db.py:96-101, not a post-PX8 db.SCHEMA slice; assert all 16 new columns/two tables absent before connect". Built that way; the precondition assertion is real (`…T142228Z-16-green-test_seat_reports`). |
| F2 (concurrent-wrapper contract) | **Partly** | Line 58 now names `row_factory` assignment forwarding, owning-thread calls, fixed labels at connect. Still missing: **the second connector's release point** — a pre-`BEGIN` barrier makes *acquisition order* scheduler luck (measured: `('second','begin-acquired')` at event 2, holder's COMMIT at event 10). I added an explicit holder-locked gate (F2 below). |
| F3 (vacuous stale/open seed) | **Yes** | Line 58: "Seed open refusal/PM rows as well as open legacy/seat rows both inside and strictly older than RUN_WINDOW, including at least one old open refusal and one old open PM." Seeded `r-ref-kx-old`/`r-pm-old`; `M3a-stale-open-runs-no-predicate` is now killed (`['r-ex-seat-old','r-pm-old','r-ref-kx-old']`). |
| F4 (no TOML "below" in Task 1) | **Yes** | Lines 62–76 now carry both exact `[tool.mutmut]` blocks inline and line 60 points at "M1/M2a/M3a/M3d in the §2.3 table". |
| F5 (stats-only preflight not executable) | **Yes** | Lines 320/324/408 and 194–196 now: context/refresh may exit 1 with `Filtered for specific mutants, but nothing matches` provided `test -s mutants/mutmut-stats.json`; handoffs/outbox are reclassified (b) with no scanner exemption. Measured exactly that (§6). |
| F6 (PM rows unobservable in `guard_rules`) | **Yes** | Line 58: "PM exclusion in guard_rules is unobservable by construction … cover PM through the predicate's exact unit assertions and report_data/open_run_counts/stale_open_runs". No claimed PM guard kill. |
| F7 (position pairs unspecified) | **Yes** | Line 58 gives the ordered chain "end of the complete `seat_runs` statement < `CREATE TABLE … seat_write_reports` < `CREATE INDEX … seat_write_reports_project` < `CREATE TABLE … seat_recorder_cursors`"; implemented literally. |
| F8 (base comparison not runnable) | **Yes** | Line 324: base run uses `tests_dir = ["tests/test_seat_runs.py"]` only. Measured base db **561/135/256**, seat_runs **780/37/36** — identical to the plan's quoted numbers. |
| F9 (IndexError / sleep instead of named assertion) | **Yes** | Line 58 requires a nonempty COMMIT event list with an explicit "connector never executed COMMIT under the lock" assertion before indexing, plus per-connector `[begin-acquired, COMMIT]` windows. All three lock edits now fail named assertions (§5). |
| F10 (dead presence re-read) | **Yes** | Line 59: "Its own per-column PRAGMA checks (db.py:293-297) are the column-presence re-read; do not add a separate dead table_info query." No separate query written. |
| F11 (roster assertion shape) | **Yes** | Line 58 gives `{s['name']: s['runs'] for s in roster.roster_data(conn, project)['seats']} == {'dev': 1, 'qa': 0}` and says the roster is written first. Implemented; see C5 for the clock issue. |
| F12 (WAL sidecar vs main bytes) | **Yes** | Line 58: "close the fixture writer before hashing, then verify the main database file's bytes and user_version unchanged (not a claim about WAL/SHM directory entries)". Done. |
| F13 (subtest growth vs count) | **Yes** | Line 58 states the measured +126/−2 and +48 with unchanged method counts; the +2 is discovered-method count. Measured here: `test_seat_runs.py` **+123/−1**, `test_occupancy.py` **+52/−0**, 12 and 36 methods before and after, exactly 2 new methods in `test_seat_reports.py`. |
| F14 (evidence directory unnamed) | **Yes** | Line 60: "Store … under `.devrun/px8/facts/task-1/`, with per-edit tuples/restoration hashes under `mutations/`; a detached dry run uses its copy's same relative directory". Used `.devrun/px8/dry/` (C10). |
| F15 (`Files:` omits occupancy.py) | **Yes** | Line 56 now reads "also modify `anjirlib/core/occupancy.py:861-875` (`context_pointers`), `tests/test_occupancy.py:1514`". |

## 3. Task 1, step by step

### Step 1 — the two failing methods first: **done with recorded choices C3–C9**

Created `tests/test_seat_reports.py` with **only** `test_ledger_migration` and `test_kind_filtering`,
and extended the existing methods the plan names (`test_s16_connect_adds_table`,
`test_s16_phase_guards`, `test_s17_claude_history`, `test_s15_metrics_command`,
`test_s06_no_rows` in `tests/test_seat_runs.py`; `test_t10_context_pointers` in
`tests/test_occupancy.py`). `grep -c 'def test_'` = 12 / 36 before and after.

Red run before any product change (`…T141802Z-08-red-*`):

| Command | Result | Decisive failure |
| --- | --- | --- |
| `U test_seat_reports.py` | `Ran 2 tests`, `FAILED (failures=1, errors=1)` | `sqlite3.OperationalError: table seat_runs has no column named kind`; `[] != [('kind','TEXT'), …]` |
| `U test_seat_runs.py` | `Ran 12 tests`, `FAILED (failures=4, errors=1)` | `table seat_runs has no column named kind`; `columns[18:]` `[] != [16 columns]` for each of fresh/v0/v1/v2 |
| `U test_occupancy.py` | `Ran 36 tests`, `FAILED (errors=1)` | `table seat_runs has no column named kind` |

These are the schema/filter assertions the plan predicts, not import errors.

### Step 2 — the code change: **done with recorded choices C6–C9**

* `db.py` SCHEMA: the 16 §11 columns appended **inside** the one `seat_runs` statement; then
  `seat_write_reports` + `seat_write_reports_project` + `seat_recorder_cursors` after it.
* `db.py` MIGRATIONS: the same 16 tuples; no SO version bump, no backfill.
* `db.py` `connect()`: `elif version >= SO_SCHEMA_2:` after the `SO_SCHEMA_1` branch and before
  journal-mode/checkpoint; `BEGIN IMMEDIATE` → re-read `PRAGMA user_version` → `_apply_schema(conn)`
  → `COMMIT`; `ROLLBACK` on `BaseException` when `in_transaction`, then re-raise. `_apply_schema`
  keeps its own per-column `PRAGMA table_info` checks and no `executescript`. Read-only path untouched.
* `seat_runs.executed_predicate(alias='')` → `(kind IS NULL OR kind='seat')` / `(r.kind IS NULL OR
  r.kind='seat')`, with `_has_kind`/`_executed` giving the kind-absent fallback `1`; used in
  `guard_rules`, `open_run_counts`, `stale_open_runs` and `report_data` (filter before `PHASES.index`).
* `occupancy.context_pointers`: the run-log pointer is emitted only for an executed seat (same
  kind-absent fallback); harness-ref emission is unchanged for every kind.

Green: `U test_seat_reports.py` `Ran 2 tests, OK`, `U test_seat_runs.py` `Ran 12 tests, OK`,
`U test_occupancy.py` `Ran 36 tests, OK` (`…T144450Z-48-U-*`).

### Step 3 — focused commands, Task-1 mutations, class-(a) mutmut, S, frozen: **done, findings F3–F9**

Focused: the three `U` commands above, all OK.

Mutations (`SUMMARY-task1.jsonl`, one independent edit at a time, save-bytes → edit → run → restore by
file write → rerun): the plan's Task-1 rows M1/M2a/M3a/M3d expanded into **32 independent edits**.
**32 killed, 0 survived**, every restore byte-identical (`restore_equal: true`), every post-restore
rerun exit 0. Table in §5.

S, once, unmutated, on the final tree:

    $ $PY -B -m unittest discover -s tests -t tests < /dev/null
    Ran 820 tests in 196.451s
    OK                                            (exit 0)

stdout/stderr separate: `.devrun/px8/dry/…T150135Z-104-FINAL-suite.{out,err}`, `.rc` = 0.
**820 = 818 + 2**, exactly the plan's cumulative figure. `git status --porcelain -- testdata docs` is
empty: no snapshot or fixture edit.

Frozen: `OK: 15 frozen items byte-identical to e0129c1`, exit 0 (`…T150452Z-105-FINAL-frozen`).

### Step 4 — stop

Stopped at Task 1's last step; Task 2 was not started. Final tree:
`M anjirlib/core/{db,occupancy,seat_runs}.py`, `M tests/{test_seat_runs,test_occupancy}.py`,
`?? tests/test_seat_reports.py`, plus untracked `BRIEF.md`/`.devrun/`. No commit, add, stash, checkout,
reset or branch. File hashes in §8.

## 4. The Task-1 mutation run in detail

| Group | Edits | Killed |
| --- | --- | --- |
| M1: omit a new `seat_runs` column from SCHEMA **and** MIGRATIONS in one edit (kind, run_area, leader_started_at) | 3 | 3 |
| M1: omit one MIGRATIONS tuple only (kind, run_area) | 2 | 2 |
| M1: remove `seat_write_reports` (+its index in one edit), remove `seat_write_reports_project` alone, remove `seat_recorder_cursors` | 3 | 3 |
| M1: remove the connect v2 `_apply_schema` call | 1 | 1 |
| M1: remove `BEGIN IMMEDIATE` only, `COMMIT` only, move the version re-read outside the lock, move `_apply_schema` before `BEGIN` | 4 | 4 |
| M1: backfill `kind='seat'`, backfill `self_test='pass'` | 2 | 2 |
| M2a: remove the four-class CHECK, remove `source_key UNIQUE` | 2 | 2 |
| M3a: remove the predicate from each of the four readers | 4 | 4 |
| M3a: drop NULL kinds from the predicate, drop the alias prefix | 2 | 2 |
| M3a: group the PM phase before filtering | 1 | 1 |
| M3a: remove the kind-absent fallback in each of the four readers | 4 | 4 |
| M3d: `context_pointers` — include refusal log, drop legacy kind-less pointers, drop harness-ref | 3 | 3 |
| **Total** | **32** | **32** |

Every kill is a named `AssertionError`, never an IndexError, sleep or lock error — decisive lines in
`…T150747Z-111-decisive-failures.out`. Representative:

* `M1-remove-begin-immediate` → `AssertionError: 'begin-acquired' not found in ['apply-schema','close'] : holder never acquired the write lock`
* `M1-remove-commit` → `AssertionError: [] is not true : connector holder never executed COMMIT under the lock`
* `M1-version-read-outside-lock` → `AssertionError: 'read-version' not found in [...] : holder never re-read user_version under the lock`
* `M1-apply-schema-before-begin` → `AssertionError: 0 not greater than 2 : holder applied the schema before acquiring the lock`
* `M3a-report-data-no-predicate` → `['r-ex-done','r-ex-legacy','r-ex-seat-old','r-ref-kx','r-ref-kx-old'] != [3 executed rows]`
* `M3a-stale-open-runs-no-predicate` → `['r-ex-seat-old','r-pm-old','r-ref-kx-old'] != ['r-ex-seat-old']`
* `M3a-guard-rules-no-kind-fallback` → `guard_rules raised OperationalError: no such column: kind on a kind-less ledger`
* `M3d-include-refusal-log` → a `run-log` pointer appears for `r-px8-refusal`
* `M2a-remove-four-class-check` / `-source-key-unique` → `AssertionError: IntegrityError not raised`

Two edits needed a recorded pairing (C11) and one needed an ordering change (C12) before it produced a
named assertion instead of a shared-fixture error; both are in §7.

## 5. mutmut

### Task 1 `[tool.mutmut]` exactly as the plan's inline blocks state (lines 62–76)

Scratch copies under `TMPDIR/mutmut/task-1/<module>/`: full source copied from the task tree with
`mutants/`, `.devrun/`, `.git/`, `__pycache__/`, `testdata/` excluded, then the plan's exact four-line
block appended to the scratch `pyproject.toml`; `mutants/` lives in the scratch copy. Commands:
`uvx --python 3.12 --with pytest mutmut==3.8.0 run` then `… results`, both exit 0
(`…T144950Z-61`, `…T145027Z-62`, `…T145102Z-64`, `…T145124Z-65`).

| Module | mutants | killed | survived | no tests |
| --- | --- | --- | --- | --- |
| `anjirlib/core/db.py` | 579 | 181 | **142** | 256 |
| `anjirlib/core/seat_runs.py` | 784 | 741 | **39** | 4 |

Base comparison (base tree, `tests_dir = ["tests/test_seat_runs.py"]`, same full-source/only_mutate
settings, per plan line 324):

| Module | mutants | killed | survived | no tests |
| --- | --- | --- | --- | --- |
| `anjirlib/core/db.py` | 561 | 170 | 135 | 256 |
| `anjirlib/core/seat_runs.py` | 780 | 707 | 37 | 36 |

These reproduce the plan's quoted base numbers exactly (561/135/256 and 780/37/36). The Task-1 result
differs from the plan's quoted 579/140/256 and 830/56/4 because the revision-4 subtests changed the
carrier set — see F8.

Per-mutant adjudication is `mutmut/task-1/survivors.md`: **441 rows**, one per surviving *and* per
`no tests` mutant, keyed by function + diff hash (numeric ids are not comparable across changed bodies,
as plan line 324 says). Dispositions:

* 381 `pre-existing carry-over: not exercised by tests_dir` (all `no tests` ids plus unchanged
  functions outside the changed paths).
* 21 `pre-existing carry-over: exercised, unchanged property` — each with its base `show` diff proving
  the identical mutation also survived on the base (`mutmut/base/*/show/`).
* 35 `equivalent: SQL keyword/identifier case only` — measured by diff shape: the removed/added lines
  are identical modulo case (`select`/`SELECT`, `pragma user_version`/`PRAGMA USER_VERSION`,
  `begin immediate`/`BEGIN IMMEDIATE`, `commit`/`COMMIT`, `r["phase"]`/`r["PHASE"]`, …).
* **4 survivors need individual adjudication** and are the substance of F8: `db.x_connect__mutmut_82`
  (`conn.execute('ROLLBACK')` → `conn.execute(None)`), `…_83` (→ `'XXROLLBACKXX'`),
  `seat_runs.x__executed__mutmut_4` (`executed_predicate(alias)` → `executed_predicate(None)`),
  `seat_runs.x__has_kind__mutmut_10` (`return False` → `return True`).

`executed_predicate` itself has **zero** survivors, as the plan's F4 fix requires.

### Stats-only preflight (plan lines 324/408), one result per module

Separate unchanged-base scratch copies under `TMPDIR/mutmut/stats/<module>/` with each row's exact
TOML, running the plan's exact command
`uvx --python 3.12 --with pytest mutmut==3.8.0 run '__px8_stats_only_no_matching_mutant__*' < /dev/null`:

| Module | exit | stats collected? | mutant executions | exact result |
| --- | --- | --- | --- | --- |
| `context.py` | **1** | **yes** (`mutants/mutmut-stats.json` nonempty; `stats_time` 0.466; 8 mangled functions; 2 watched files) | 0 | `AssertionError: Filtered for specific mutants, but nothing matches` / `Filter: ('__px8_stats_only_no_matching_mutant__*',)` |
| `refresh.py` | **1** | **yes** (`stats_time` 4.602; 16 mangled functions; 2 watched files) | 0 | same `AssertionError` |

Both satisfy the plan's accepted branch (exit 1 + exact diagnostic + `test -s`). Evidence
`…T145420Z-81-stats-context`, `…T145426Z-81-stats-refresh`, `…T145500Z-82-stats-summary`.

The plan also says (line 320/408) "Do not preflight handoffs/outbox as (a)". I ran them anyway, as the
brief requires, to test the classification the plan asserts:

| Module | exit | stats collected? | exact result |
| --- | --- | --- | --- |
| `handoffs.py` | 1 | **no** | `SUBFAILED(import_='mutmut.mutation.trampoline') tests/test_handoffs.py::TestHandoffsStructural::test_f10_import_and_callback_binding` → `failed to collect stats. runner returned 1` |
| `outbox.py` | 1 | **no** | `SUBFAILED(importfrom='mutmut.mutation.trampoline') tests/test_outbox.py::TestOutboxStructural::test_f9_import_direction_and_facade_routes` → `failed to collect stats. runner returned 1` |

That reproduces the measurement the plan's (b) reclassification rests on, so F5 is resolved.

## 6. Findings

### F1 — major — Task 1 step 1, line 58, "a two-connection concurrent-first-connect subtest"
The subtest as described cannot pin the property it names. The plan prescribes "a barrier before
executing [BEGIN IMMEDIATE], then delay the first holder's `_apply_schema` while the second attempts
acquisition". A pre-`BEGIN` barrier releases **both** connectors into `BEGIN IMMEDIATE`
simultaneously, so which one wins the write lock is scheduler luck: measured on my first literal
implementation (`…T142201Z-13-debug-concurrent.out`)

    0 ('holder','begin-entry')  1 ('second','begin-entry')
    2 ('second','begin-acquired') 3 ('second','apply-schema') 4 ('second','commit')
    5 ('holder','begin-acquired') …

The **second** connector acquired first, so the required assertion "the second connector acquired the
lock after the holder committed" failed against a *correct* product implementation
(`…T142112Z-12-green-test_seat_reports.err`: `AssertionError: 2 not greater than 10`). The plan's own
"never scheduler luck" clause is violated by its own recipe: the barrier orders *entry*, not
*acquisition*. **Fix:** state the release condition, not just the barrier — the second connector must
be released only after the holder has recorded `begin-acquired` (a holder-locked event), otherwise the
subtest is flaky against correct code. Recorded choice C4.

### F2 — minor — Task 1 step 1, line 58, "Assert a nonempty COMMIT event list with an explicit 'connector never executed COMMIT under the lock' assertion before indexing it"
The ordering requirement is right, but the plan puts it **after** the per-connector schema/row
assertions in the same subtest. With `COMMIT` removed, the holder's schema is never durable, so the
first failing assertion is `AssertionError: Lists differ … : holder schema`
(`…T143517Z-29-probe-nocommit-concurrent.err`), and with `BEGIN IMMEDIATE` removed the whole subtest
dies earlier with `sqlite3.OperationalError: database is locked` from the *plain* double-connect matrix
that the plan lists first. Both are "environment/other" failures, not the named lock/COMMIT assertion
the plan demands. I reordered: the concurrent subtest runs first, and its event-order assertions run
before any schema/row result is inspected. **Fix:** say the concurrent subtest runs before the
double-connect matrix and that its event assertions precede its result assertions.

### F3 — minor — Task 1 step 1, line 58, "remove each new table/index" (M1, line 362)
Removing `seat_write_reports` alone leaves `CREATE INDEX … seat_write_reports_project` referencing a
missing table, so `Base.setUp` (`tests/support.py:280`, shared by the whole suite) fails during the
*v0→1 schema stage* with `AnjirError: SO snapshot failed: no such table: main.seat_write_reports`
(`…T143312Z-28` survivor, `…T143549Z-31`), before any Task-1 assertion runs. The plan's M1 row lists
"remove each new table/index" as separate independent edits but does not say what the *table* edit must
do with its dependent index. I paired them in one edit (C11) so the named assertion
(`columns(self.conn, "seat_write_reports") == REPORT_COLUMNS`) is what fails. **Fix:** state that
removing a new table is one edit together with its index, or that the index removal is the independent
edit and the table edit includes its dependents.

### F4 — minor — Task 1 step 1, line 58, the concurrent subtest and the frozen F9 scanner
The plan requires the instrumented wrapper to forward "attribute reads/**assignments** (especially
row_factory)". The obvious form — `setattr(<wrapped conn>, name, value)` inside `__setattr__` — is
rejected by the frozen whole-suite scanner `tests/test_outbox.py:test_f9_whole_suite_patch_target_scan`
with `('test_seat_reports.py','<unresolved>','<unresolved>')` (`…T143915Z-40-FINAL-suite.err`), because
the scanner treats a `setattr` on an unfolded receiver as a possible patch of a moved facade name.
`object.__setattr__` is invisible to the scanner and forwards correctly (measured:
`…T144422Z-45-probe-f9-object-setattr.out` → `object.__setattr__ variant: set()`, `row_factory set:
<class 'sqlite3.Row'>`). **Fix:** say the wrapper forwards assignments with `object.__setattr__`, and
name this scanner interaction — otherwise a literal implementation cannot pass the full suite.

### F5 — minor — Task 1 step 1, line 58, the roster/open-count subcase
`roster.roster_data` evaluates `open_run_counts(conn, project_id, time.time())` (`roster.py:193`), i.e.
against the **wall clock**, while the plan's seed for this case is "the recent executed address
`dev@<project>` … only once in that roster case". Seeding it at the subtest's fixed `NOW` (as the
sibling assertions require) yields `{'dev': 0, 'qa': 0}` (`…T141905Z-09-green-test_seat_reports.err`).
The plan does not say the roster case uses a real-clock seed. I seeded that one address at
`time.time()-30` (C5). **Fix:** say the roster subcase seeds its address relative to `time.time()`, or
inject the clock.

### F6 — minor — line 58, `PRAGMA index_list(seat_write_reports)` autoindex expectation
The plan says to "select the one `PRAGMA index_list` entry with `origin='c'` (do not count SQLite's
UNIQUE autoindex as a CREATE INDEX)" but does not name the autoindex. On this SQLite the name is
`sqlite_autoindex_seat_write_reports_1` (one `source_key UNIQUE` column), which is what I asserted
alongside the explicit index. Recorded so a reviewer does not read the second assertion as invented.

### F7 — minor — Task 1 step 1, line 58, "Assert spec §11 declared SQL types and explicit constraints exactly"
§11 declares `late INTEGER NOT NULL DEFAULT 0` and `count INTEGER NOT NULL DEFAULT 1`; `PRAGMA
table_info` reports those defaults as the strings `'0'` and `'1'`. The plan does not say whether the
assertion compares defaults. I asserted `(notnull, dflt_value) == (1, '0')` / `(1, '1')` for those two
and `(0, None)` for the two bare `PRIMARY KEY` columns, per the plan's own dr-1 F3 note. **Fix:** say
the two DEFAULT columns are asserted with their stringified defaults.

### F8 — major — §2.3 procedure, line 324, "every PX8 mutant must be killed or individually justified as equivalent"
Four survivors in PX8's **new** code cannot be justified as equivalent and cannot be killed without
test-only scaffolding the plan does not authorize. Measured with `mutmut show`
(`mutmut/task-1/{db,seat_runs}/show/`, and the base comparison `…T145848Z-98`):

| mutant | mutation | why it survives |
| --- | --- | --- |
| `db.x_connect__mutmut_82` | `conn.execute('ROLLBACK')` → `conn.execute(None)` | the rollback branch only runs on a `BaseException` raised *inside* the new lock block; nothing in the plan's carrier set raises there, and `None` as SQL raises `TypeError`/`ValueError` only if reached |
| `db.x_connect__mutmut_83` | → `conn.execute('XXROLLBACKXX')` | same unreached branch; the original 66-mutation lock probe in dry-run-3 (`…-lock-extra-2.out`) reported this pair as survivors too |
| `seat_runs.x__executed__mutmut_4` | `executed_predicate(alias)` → `executed_predicate(None)` | `alias=None` and `alias=''` produce the same predicate string, because `_executed` is only ever called with the default; no reader passes an alias through `_executed` |
| `seat_runs.x__has_kind__mutmut_10` | `except sqlite3.OperationalError: return False` → `return True` | the only way to raise there is a ledger with no `seat_runs` table at all, and the plan's read-only fixture always has one |

The plan requires every new-code survivor to be killed by subtests or "justified as equivalent"; these
four are neither equivalent nor reachable by the plan's named fixtures. **Fix:** either name the two
missing fixtures (a reader called on a connection whose `PRAGMA table_info(seat_runs)` raises, and a
reader reached through an exception inside the connect lock block), or state that unreached
error-handler survivors in new code may be carried with a `show` diff and a reachability argument.

### F9 — minor — line 324, the Task-1 mutant and survivor counts the plan quotes
The plan quotes "Task-1 two-carrier result db **579/140/256**, seat_runs **830/56/4**". On revision 4's
own Task-1 tree I measure **579/181/142/256** for db and **784/741/39/4** for seat_runs. The counts
move because the revision-4 subtests (concurrent lock, kind-less matrix, roster, PM shape) change which
mutants the carriers reach; the plan presents the dry-run-3 numbers as if they were still the
expectation. **Fix:** label the quoted result numbers as dry-run-3 measurements, not expected values,
and state that the revision-4 rerun supersedes them.

### F10 — minor — line 58, `tests/test_seat_runs.py:27` extension
The plan says to "Extend existing exact-column assertion at `tests/test_seat_runs.py:27` without
deleting a method". Line 27 is one `assertEqual(cols, [18 names])`; appending the 16 new columns there
turns it into a 34-name list, which is what I did as `cols[:18]` + `cols[18:]`. Recorded because
"extend" could equally mean "add a second assertion"; the observable outcome (the 16 names are
asserted in order) is the same.

### F11 — minor — Task 1 step 3, line 60, "Task-1 manual rows M1/M2a/M3a/M3d"
M1's row text (line 362) contains eleven independent edit families, several of which the plan phrases
as alternatives ("independently remove BEGIN IMMEDIATE only, COMMIT only, their pairing, …"). I applied
the *distinct* edits (32 total) rather than all phrasings, and skipped "their pairing" as a separate
edit because removing both together is subsumed by removing either alone (both are killed by the same
named assertion). Recorded so the 32 is not read as 11.

### F12 — minor — line 58, "each of the 16 appended values is NULL"
`row[:18] == old_row` plus `row[18:] == (None,)*16` is the only satisfiable reading, because `SELECT *`
now returns 34 columns. The plan says this explicitly (its own revision-4 row cites dr-3 C4), so this
is a pointer only: the assertion is written that way (C6).

### F13 — minor — Task 1 step 1, line 58, "Report text itself rejects an empty slice … so do not expect an empty-slice metrics CLI success"
Correct as written (`report_text` returns `(2, "anjir: metrics: invalid slice ")` at
`seat_runs.py:194-195`, measured), but the plan's neighbouring sentence asks to "call report_data also
with `slice=''` to reach correctly shaped PM rows and require empty rows/groups". Both are satisfied:
`report_data(conn, "")` returns empty rows/groups and a zeroed phase list; `report_text(conn, "")`
returns 2. No defect; recorded because the two sentences read as contradictory on first pass.

### F14 — minor — Task 1, `Files:` line 56, `db.py:363-369` anchor
The anchor is right for "insert the branch after the `SO_SCHEMA_1` body", but line 369 is
`_checkpoint(conn)`, so `db.py:363-369` spans journal-mode and checkpoint too. The literal instruction
("Insert `elif version >= SO_SCHEMA_2:` immediately after `if version == SO_SCHEMA_1:` and its
migrate/report body, before journal-mode/checkpoint") is unambiguous; only the range is loose.
Recorded; no behavioural consequence.

### F15 — minor — the plan's `Evidence` paragraph and this dry run
Line 34 and the command convention say to capture under `.devrun/px8/facts/task-N/`. In a detached copy
that directory does not exist, and the brief for this run says to use `.devrun/px8/dry/`. The plan now
allows this (line 60: "a detached dry run uses its copy's same relative directory"), so this is a
pointer only (C10).

## 7. Recorded choices

* **C1** — SO2a is not merged; "re-derive served state/config database resolution after SO2a's
  `config.db` split" has no target here (no `config.db`, no `anjirlib/defaults/`).
* **C2** — The merged-base re-check ran against this clone's HEAD (`36a0bf9`), which *is* the base.
* **C3** — The pre-PX8 `user_version=2` fixture is built from an explicit 18-column DDL, not a
  `db.SCHEMA` slice (the plan now says so; recorded as the reading I implemented).
* **C4** — The second connector is released only after the holder records `begin-acquired`
  (holder-locked event), so the acquisition order is a fact, not scheduler luck (F1).
* **C5** — The roster subcase seeds its one address at `time.time()-30` because `roster_data` uses the
  wall clock (F5).
* **C6** — "old row unchanged" is `row[:18] == old_row` plus all 16 appended values NULL (F12).
* **C7** — Index placement is asserted as the full ordered chain plus "the 16 columns are inside the
  `seat_runs` statement and no `ALTER TABLE` exists in `SCHEMA`".
* **C8** — The column-presence re-read inside the lock is `_apply_schema`'s own per-column checks; no
  second query was added (plan line 59).
* **C9** — The read-only byte comparison is over the main database file, with every writer closed
  first.
* **C10** — Evidence lives under `.devrun/px8/dry/` (a detached copy has no
  `.devrun/px8/facts/task-1/`); per-edit records are `mutations/SUMMARY-task1.jsonl` plus
  `mutations/saved/`.
* **C11** — The M1 "remove `seat_write_reports`" edit removes its index in the same edit, otherwise the
  shared `Base.setUp` fails before any Task-1 assertion (F3).
* **C12** — Inside `test_ledger_migration` the concurrent subtest runs before the double-connect matrix
  and asserts event order before results, so lock edits fail their named assertion (F2).
* **C13** — The wrapper forwards attribute assignment with `object.__setattr__` to stay clear of the
  frozen F9 scanner (F4).
* **C14** — mutmut scratch copies live at `TMPDIR/mutmut/task-1/<module>/` and
  `TMPDIR/mutmut/{stats,base}/<module>/`, with `mutants/` inside each scratch copy, as the plan and the
  brief require.
* **C15** — `test_kind_filtering` asserts the metrics path through `report_data`'s `phases`/`groups`
  plus a `metrics` CLI call on a slice holding one executed and one refusal row, because `report_text`
  has no separate metrics entry point.

## 8. Measured result

* **Focused:** `test_seat_reports.py` `Ran 2 tests, OK`; `test_seat_runs.py` `Ran 12 tests, OK`;
  `test_occupancy.py` `Ran 36 tests, OK` (`…T144450Z-48-U-*`).
* **Full suite:** **`Ran 820 tests in 196.451s`, `OK`, exit 0** — exactly the plan's 820 (818 + 2).
  `testdata/` and `docs/` untouched.
* **Frozen:** `OK: 15 frozen items byte-identical to e0129c1`, exit 0.
* **Mutations:** 32 independent Task-1 edits, **32 killed, 0 survived**; all restores byte-identical,
  all post-restore reruns exit 0.
* **mutmut Task 1:** db 579 mutants / 181 killed / 142 survived / 256 no tests; seat_runs 784 / 741 /
  39 / 4. Base: db 561/170/135/256; seat_runs 780/707/37/36. Survivors: 441 individually listed rows,
  35 case-only equivalents, 21 base-identical carry-overs, **4 new-code survivors needing
  adjudication** (F8).
* **Stats-only preflight:** context and refresh collect stats and then exit 1 with the accepted
  diagnostic; handoffs and outbox fail stats collection on their frozen import scanners, which is the
  plan's (b) classification.
* **Test count:** 818 → **820** (+2); `tests/test_seat_reports.py` is the only new file;
  `tests/test_seat_runs.py` +123/−1 with 12 methods unchanged, `tests/test_occupancy.py` +52/−0 with
  36 methods unchanged.
* **Final tree hashes** (`shasum -a 256`):
  `db.py 27b8f268…ff9618`, `seat_runs.py 400b2432…61cebc`, `occupancy.py 5f425118…9952caa`,
  `tests/test_seat_runs.py 791faf72…162773`, `tests/test_occupancy.py 87c773e8…c821d149`,
  `tests/test_seat_reports.py cdf7700e…807d67`.

blocking: F1 — Task 1 step 1's concurrent-first-connect subtest, as written (line 58: "a barrier before
executing [BEGIN IMMEDIATE], then delay the first holder's `_apply_schema` while the second attempts
acquisition"), cannot pin the lock order it requires: a pre-`BEGIN` barrier releases both connectors
into `BEGIN IMMEDIATE` at once, so which one acquires first is scheduler luck — measured here the
*second* connector acquired first (events: second `begin-acquired`=2, holder `commit`=10), and the
plan's own required assertion "the second connector acquired the lock after the holder committed" then
fails against a correct implementation (`AssertionError: 2 not greater than 10`). F2 (the same subtest
must assert COMMIT/begin events before schema/row results, or lock edits fail as
`database is locked`/`holder schema` instead of their named assertion) and F8 (four new-code mutmut
survivors that are neither equivalent nor reachable by the plan's named fixtures) are independent
defects in the same task.
