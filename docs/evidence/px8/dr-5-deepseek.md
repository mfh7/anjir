# PX8 Task 1 — dry run 5 (plan revision 5)

Dry-run seat (process §2.3(c)/(d), §2.6). Plan `docs/plans/2026-10-18-anjir-px8.md` **revision 5**,
Task 1 ("Add the ledger without changing historical seats"), applied literally in this detached copy.

* Input hash — `shasum -a 256 docs/plans/2026-10-18-anjir-px8.md < /dev/null` →
  `8d7f5f3ee30fad6f2ed8376f3f3ace792aad816bc22d09a60bf990aebe49ada5`, matching the brief
  (`…T152319Z-00-input-hash.{out,rc}`, exit 0).
* Base: this clone, `git log -1` → `9c7e2f3 docs(px8): plan revision 5 (Sol, r-6459d4ccbe45), review r4
  minor + dry run 4 findings`. Worktree clean apart from `?? BRIEF.md`.
* `PY=/Users/user/.anjir/venv/bin/python` (3.12.14); `python3` on PATH is **3.15.0** (recorded, not
  extrapolated). `TMPDIR=/private/tmp/…/scratchpad/dr-px8-5-tmp`, outside every git tree.
* Evidence: `.devrun/px8/dry/` — one `<UTC ts>-<label>.{cmd,out,err,rc}` quadruple per command
  (wrapper `run.sh`, env `env.sh`); manual mutations under `.devrun/px8/dry/mutations/`
  (`SUMMARY-task1.jsonl`, `saved/*.orig`); mutmut under `.devrun/px8/dry/mutmut/task-1/`
  (`db/`, `seat_runs/`, `survivors.md`). No git write, no install, no network.
* No code from `docs/evidence/px8/dr-4-deepseek.md` was reused; every test and product edit below was
  written fresh against this base. Its findings were read only.

---

## 1. Merged-base fact re-check (before Task 1) — done with recorded choices C1–C3

`…T152329Z-01-recheck.out`, `…T152338Z-02-baseline-suite.{out,err}`:

| Check | Result |
| --- | --- |
| HEAD | `9c7e2f3 docs(px8): plan revision 5 …` — this tree *is* the base |
| Worktree | `?? BRIEF.md` only |
| PX8 existing-file targets | 31 of 33 present; `docs/reviews/px8-retro.md`, `anjirlib/defaults/manifest.toml` absent (later-task outputs, no collision) |
| New-path collisions | all 11 named new paths free |
| SO2a `config.db` split | no target: `find . -name config.db` empty, `ls anjirlib/defaults` → No such file |
| Pinned gate ref | `git cat-file -e 78a0734^{commit}` → 0; `gate.sh` `25d48f32…4486`, `containment.sh` `9457683…7445` |
| Baseline discovery | **`Ran 818 tests in 193.176s`, `OK`, exit 0** — matches the plan's supplied 818, so no SO2a delta B is due |
| Spec hash | `1f1ef5df…594d`, matches the plan header (`…T165001Z-85-spec-hash`) |

Anchors re-measured on this base (all exact): `db.py:96-101` 18-column `seat_runs` DDL; `288`/`301`
`_apply_schema` head/last statement; `293-297` per-column PRAGMA check; `283-285` `_schema_statements`;
`363` `if version == SO_SCHEMA_1:`, `366` `occupancy.report_deferred()`, `368` journal-mode, `369`
checkpoint; `seat_runs.py` 33/73/83/155/192 the five named functions, 35 `WHERE slice=?`, 157-164
no-table handling, 194-195 empty-slice rejection; `occupancy.py:861-875`, `878-891`, `900-908`;
`tests/test_occupancy.py:1514`; `tests/test_seat_runs.py:13,27,330`; `roster.py:193,202`.

---

## 2. Dry-run-4 findings F1–F15 against revision 5

Plan line references are revision 5; `## Revision 5 changes` is line 404, its rows 414–429.

| # | Resolved as the pm answers decide? | Revision-5 line / what I measured |
| --- | --- | --- |
| Review-4 minor (stats-only preflight) | **Yes** (not re-run: the brief says dry run 4 measured it) | row 414, line 324. I did verify the stats JSON content on the Task-1 copies (§5.4) — the plan's content-inspection form works. |
| F1 (concurrent release condition) | **Yes in text, no in effect.** The gate is now stated (line 58, row 415) and I implemented it literally, but on the plan's own named fixture it fires only **4/10–7/10** runs and costs up to **5 s** per run — see finding **F1** below. | line 58; `…T164719Z-81`, `…T164749Z-82`, `…T165514Z-96` |
| F2 (event order before results; concurrent before matrix) | **Yes** | line 58, row 416. `M1-remove-commit` fails `AssertionError: [] is not true : connector holder never executed COMMIT under the lock: [...]`; `M1-version-read-outside-lock` and `M1-apply-schema-before-begin` fail their named in-window assertions (`SUMMARY-task1.jsonl`). |
| F3 (table + dependent index in one edit) | **Yes** | lines 358, 362, row 417. My M1 table edit removes table+index together; the separate index-only edit is its own row. Both killed. |
| F4 (wrapper assigns via `object.__setattr__`) | **Yes** | line 58, row 418. The frozen F9 whole-suite scanner passes in the full suite (`Ran 820`, `OK`); plain `setattr` is not used. |
| F5 (roster seeds against the wall clock) | **Yes** | line 58, row 419. Measured `{'dev': 1, 'qa': 0}` with `dev@<project>` seeded at `time.time()-30`. |
| F6 (name the UNIQUE autoindex) | **Yes** | line 58, row 420. Asserted `sqlite_autoindex_seat_write_reports_1`, `origin='u'`, unique, columns `('source_key',)`, distinct from the `origin='c'` entry. |
| F7 (stringified DEFAULT values) | **Yes** | line 58, row 421. Asserted `late (1,'0')`, `count (1,'1')`, `id (0,None)`, `source (0,None)`. |
| F8 (four new-code survivors) | **Yes, with one caveat** — three of the four properties are now killed by the named subtests, the fourth site is gone | lines 50, 58–60, 324, 328–329, 362–368; row 422. Measured: `db.x_connect__mutmut_81/82` (ROLLBACK → `None`/`'XXROLLBACKXX'`) **killed**; `seat_runs.x__has_kind__mutmut_1..7` **killed**; `x__has_kind__mutmut_10` **does not exist** in the revision-5 body (no `except sqlite3.OperationalError`), so it is `site removed`; `x__executed__mutmut_4` is the sole `new-code carry: unreachable from every production caller` with the required caller search (`…T163359Z-70/71`). Caveat: the plan says to retain the **old** `show` diff for `site removed` from `.devrun/px8/facts/plan-5/evidence.txt`, which is gitignored and absent from this clone — finding **F8**. |
| F9 (label the quoted counts) | **Yes** | line 324, row 423. The numbers are labelled dry-run-3/4 and revision 5 supersedes; my measured counts differ again — finding **F7**. |
| F10 (`cols[:18]` / `cols[18:]`) | **Yes** | line 58, row 424. `tests/test_seat_runs.py:27` now asserts 18 historical names then the 16 §11 names, 34 total, no method deleted. |
| F11 (independent edits, actual total) | **Yes** | lines 358, 362–368, row 425. I enumerated **50** independent edits (not 32, not 11) and recorded the total; all 50 killed, all restores byte-identical. |
| F12 (`row[:18]` + `(None,)*16`) | **Yes** | line 58, row 426. Measured tuples in `…T164358Z-78-oldrow-tuples.out`: `row[:18] == before_row: True`, `row[18:] == (None,)*16: True`. |
| F13 (`report_data('')` vs `report_text('')`) | **Yes** | line 58, row 427. `report_data(conn, '')` → empty rows/groups, all phase counts 0; `report_text(conn, '')` → `(2, 'anjir: metrics: invalid slice ')`. |
| F14 (`Files:` anchor) | **Yes** for the insert point (`db.py:363-366` is exactly the `SO_SCHEMA_1` body); residual minor — `288-301` is still listed as a modify range although nothing there changes | line 56, row 428; finding **F3** |
| F15 (evidence directory) | **Yes** | lines 24, 60, row 429. Evidence lives under `.devrun/px8/dry/` inside this copy, per the brief's override. |

---

## 3. Task 1, step by step

### Step 1 — the two failing methods first: done with recorded choices C4–C10

Created `tests/test_seat_reports.py` with **only** `test_ledger_migration` and `test_kind_filtering`,
and extended the existing carriers the plan names: `test_s16_connect_adds_table`, `test_s16_phase_guards`,
`test_s17_claude_history`, `test_s15_metrics_command`, `test_s06_no_rows` in `tests/test_seat_runs.py`;
`test_t10_context_pointers` in `tests/test_occupancy.py`. `grep -c 'def test_'` = 12 / 36 / 2 before and
after (`test_seat_reports.py` is the only new file; no method added or deleted in the two existing files).

Red run before any product change (`…T153736Z-08-red-*`, exit 1 each):

| Command | Result | Decisive failure |
| --- | --- | --- |
| `U test_seat_reports.py` | `Ran 2 tests`, `FAILED (failures=11, errors=11)` | `sqlite3.OperationalError: table seat_runs has no column named kind`; `[] != [('id','INTEGER',0,None,1), …]`; `AttributeError: module 'anjirlib.core.seat_runs' has no attribute '_has_kind'` |
| `U test_seat_runs.py` | `Ran 12 tests`, `FAILED (failures=1, errors=4)` | `table seat_runs has no column named kind`; `cols[18:]` `[] != [16 columns]` |
| `U test_occupancy.py` | `Ran 36 tests`, `FAILED (errors=1)` | `table seat_runs has no column named kind` |

These are the schema/filter assertions the plan predicts, not import errors.

Subtest inventory as written: §11 types/constraints for both new tables; four-class CHECK and
`source_key` UNIQUE separately; `(notnull, dflt_value)` triples; the named explicit index with
`origin='c'` and its `index_info`; the `origin='u'` autoindex; the four ordered text-position pairs in
`SCHEMA` plus the "no `ALTER TABLE`" and "16 columns inside the `seat_runs` statement" checks; the
concurrent subtest **before** the double-connect matrix; fresh / installed-v2 / pre-seat-v0 / pre-seat-v1
double connects; the read-only kind-less metrics subtest; the `connect-lock-rollback` subtest;
`no-seat-runs-table` and `locked-pragma-propagates`; the predicate unit pair; the reader-filtering seeds
(open refusal/PM inside and strictly older than `RUN_WINDOW`, old open refusal and old open PM);
`report_data('')`; `report_text('')`; the guard refusal/NULL-kind slices; the sibling-roster open-count
case; the occupancy pointer cases; the `cols[:18]`/`cols[18:]` split.

### Step 2 — the code change: done with recorded choices C5–C9

* `db.py` `SCHEMA`: the 16 §11 columns appended **inside** the single `seat_runs` statement, then
  `seat_write_reports` + `seat_write_reports_project` + `seat_recorder_cursors` after it.
* `db.py` `MIGRATIONS`: the same 16 tuples in the same order; no SO version bump, no backfill.
* `db.py` `connect()`: `elif version >= SO_SCHEMA_2:` after the `SO_SCHEMA_1` body and before
  journal-mode/checkpoint — `BEGIN IMMEDIATE` → re-read `PRAGMA user_version` → `_apply_schema(conn)`
  when the re-read is `>= SO_SCHEMA_2` → `COMMIT`; `ROLLBACK` on `BaseException` if `in_transaction`,
  then re-raise; the outer close-on-failure is untouched; `_apply_schema` keeps its own per-column
  PRAGMA checks and no `executescript`; read-only path untouched.
* `seat_runs`: private `_has_kind(conn)` exactly as specified (no `OperationalError` catch), public
  `executed_predicate(alias='')`, private `_executed(conn, alias='')` returning the predicate or `'1'`;
  used in `guard_rules`, `open_run_counts`, `stale_open_runs`, `report_data` (filter before
  `PHASES.index`).
* `occupancy.context_pointers`: run-log pointer emitted only for an executed seat (alias form of the
  same fallback); `harness_ref` emission unchanged for every kind.

Green: `U test_seat_reports.py` `Ran 2 tests, OK`; `U test_seat_runs.py` `Ran 12 tests, OK`;
`U test_occupancy.py` `Ran 36 tests, OK` (`…T154203Z-49`, `…T154137Z-48`, `…T160719Z-69b`), and the same
three under `python3` 3.15 (`…T165752Z-87-python3-*`, all OK).

### Step 3 — focused commands, Task-1 mutations, class-(a) mutmut, S, frozen: done

Focused: the three `U` commands above, all OK on both interpreters.

**Mutations** (`SUMMARY-task1.jsonl`, one independent edit at a time: save bytes → edit → run the named
`U` command → restore by file write → rerun the identical command):

| Row | Independent edits | Killed |
| --- | --- | --- |
| M1 — omit each of the 16 columns from SCHEMA+MIGRATIONS together (one edit per column) | 16 | 16 |
| M1 — remove `seat_write_reports` **with** its index (one edit); remove the index alone; remove `seat_recorder_cursors` | 3 | 3 |
| M1 — omit one MIGRATIONS tuple only (`kind`, `run_area`) | 2 | 2 |
| M1 — remove the connect v2 `_apply_schema` call | 1 | 1 |
| M1 — remove `BEGIN IMMEDIATE` only; `COMMIT` only; move the version re-read outside the lock; move `_apply_schema` before `BEGIN` | 4 | 4 |
| M1 — backfill legacy `kind='seat'`; backfill `self_test='pass'` | 2 | 2 |
| M1a — omit ROLLBACK; ROLLBACK → `None`; → `'XXROLLBACKXX'`; swallow/replace the original exception; omit close on failure | 5 | 5 |
| M2a — remove the four-class CHECK; remove `source_key UNIQUE` | 2 | 2 |
| M3a — remove the predicate from each of the four readers | 4 | 4 |
| M3a — drop NULL kinds from the predicate; drop the alias prefix; group before filtering | 3 | 3 |
| M3a — remove the kind-absent fallback in each of the four readers | 4 | 4 |
| M3a — `_has_kind` returns True without the table | 1 | 1 |
| M3d — `context_pointers`: include the refusal log; drop legacy kind-less pointers; drop harness-ref | 3 | 3 |
| **Total** | **50** | **50** |

Every restore is byte-identical (`restore_equal: true`, `original_sha == restored_sha` for all 50) and
every post-restore rerun exits 0. 48 of the 50 kills include a named assertion; the two exceptions are
the M1a "replace the rollback SQL" edits, whose substituted error pre-empts the assertion (finding
**F5**); the re-run with full stderr retained is `…T171844Z-97-rerun-named` (`mutations/named/*.err`).
Representative:

* `M1-remove-commit` → `AssertionError: [] is not true : connector holder never executed COMMIT under the lock: [...]`
* `M1-version-read-outside-lock` → `AssertionError: [] is not true : holder never re-read user_version under the lock: [...]`
* `M1-apply-schema-before-begin` → same named assertion
* `M1-remove-begin-immediate` → `AssertionError: [] is not true : holder never acquired the write lock: [...]`
  (plus the fixture errors that follow it, `cannot commit - no transaction is active`)
* `M3a-report-data-no-predicate` → `['r-ex-done','r-ex-legacy','r-ex-old','r-ex-seat','r-ref-kx','r-ref-kx-old'] != [4 executed rows]`
* `M3a-stale-open-runs-no-predicate` → `['r-ex-old','r-pm-old','r-ref-kx-old'] != ['r-ex-old']`
* `M3a-guard-rules-no-kind-fallback` → `AssertionError: guard_rules on a kind-less read-only ledger raised OperationalError: no such column: kind (…)`
* `M3d-include-refusal-log` → `'r-px8-refusal' unexpectedly found in ['r-ctx', …]`
* `M2a-remove-four-class-check` / `-source-key-unique` → `AssertionError: IntegrityError not raised`

**S, once, unmutated, on the final tree** (`…T171135Z-104-FINAL2-suite`, stdout and stderr separate,
exit 0):

    $ $PY -B -m unittest discover -s tests -t tests < /dev/null
    Ran 820 tests in 190.343s
    OK

**820 = 818 + 2**, exactly the plan's cumulative figure. `git status --porcelain -- testdata docs` shows
no snapshot or fixture edit.

**Frozen** (`…T171446Z-105-FINAL2-frozen`, exit 0): `OK: 15 frozen items byte-identical to e0129c1`.

### Step 4 — stop

Stopped at Task 1's last step; Task 2 was not started. Final tree: `M anjirlib/core/{db,occupancy,
seat_runs}.py`, `M tests/{test_seat_runs,test_occupancy}.py`, `?? tests/test_seat_reports.py`, plus
`BRIEF.md`/`.devrun/`. No commit, add, stash, checkout, reset or branch.

---

## 4. mutmut (plan's exact inline blocks, scratch copies under TMPDIR)

Scratch copies at `$TMPDIR/mutmut/task-1/<module>/` (full source minus `.git`, `.devrun/`, `mutants/`,
`__pycache__`, `testdata`), each with the plan's exact four-line block appended to its `pyproject.toml`
and `mutants/` inside the copy. Commands: `uvx --python 3.12 --with pytest mutmut==3.8.0 run` then
`… results`, both exit 0 (`…T170811Z-91-mutmut-{db,seat_runs}-run.out`, `…T170811Z-92-…-results.out`).
`uvx --offline … results` also exits 0, so the run resolved from the local cache (no network).

### 4.1 Task-1 two-carrier result

| Module | mutants | killed | survived | no tests |
| --- | --- | --- | --- | --- |
| `anjirlib/core/db.py` | **578** | 182 | **140** | 256 |
| `anjirlib/core/seat_runs.py` | **821** | 763 | **54** | 4 |

### 4.2 Base comparison (unchanged base, `tests_dir = ["tests/test_seat_runs.py"]`, same settings)

| Module | mutants | killed | survived | no tests |
| --- | --- | --- | --- | --- |
| `anjirlib/core/db.py` | 561 | 170 | 135 | 256 |
| `anjirlib/core/seat_runs.py` | 780 | 707 | 37 | 36 |

These reproduce the plan's quoted base numbers exactly (561/135/256, 780/37/36), which confirms the
base-only carrier form is the one the plan measured.

### 4.3 Per-survivor adjudication — `.devrun/px8/dry/mutmut/task-1/survivors.md`

454 rows (140 + 256 for db, 54 + 4 for seat_runs), each with function, normalized diff hash, base
result and disposition. Numeric ids are not compared across changed bodies; rows are keyed by
function + normalized diff.

| Disposition | db | seat_runs |
| --- | --- | --- |
| `pre-existing carry-over: not exercised by tests_dir` | 256 | 4 |
| `pre-existing carry-over: exercised, unchanged property` (identical diff also survived on the base) | 87 | 7 |
| `equivalent: SQL keyword/identifier case only` | 53 | 46 |
| `new-code carry: unreachable from every production caller` | 0 | **1** |

The single carry is `seat_runs.x__executed__mutmut_4` (`executed_predicate(alias)` →
`executed_predicate(None)`): `rg -n '_executed\(|_has_kind\(' anjirlib tests` (exit 0) shows the only
production `_executed` calls are `seat_runs.py:55,98,108,180` (no alias) and `occupancy.py:864`
(`_executed(conn, 'seat_runs')`), so no production caller can supply `None` as the distinguishing
argument; `None` and `''` also produce the same predicate string. There is **no unresolved new-code
survivor**: the dry-run-4 rollback pair (`db.x_connect__mutmut_81/82`) is now **killed** by the named
`connect-lock-rollback` subtest, the missing-table property (`x__has_kind__mutmut_1..7`) is **killed** by
`no-seat-runs-table`, and the old `x__has_kind__mutmut_10` id has no body any more — recorded as
`site removed` (finding **F8** on the missing supplied diff).

### 4.4 Stats JSON content (plan line 324 form) — `…T171126Z-95-stats-content`

db: `stats_time 0.636504`, 14 mangled functions, 2 watched files, 14 nonempty mappings.
seat_runs: `stats_time 0.82877`, 20 mangled functions, 2 watched files, 20 nonempty mappings.
The plan's assert-and-print form exits 0. The stats-only selector preflight for context/refresh was
**not** re-run, per the brief (dry run 4 measured it).

---

## 5. Findings

### F1 — major — Task 1 step 1, line 58, "a two-connection concurrent-first-connect subtest on one pre-PX8 v2 file" + row 415

The revision-5 release condition does not fire on the plan's own named fixture, and when it does not
fire the subtest still passes — so the mechanism revision 5 was written for is inert on the very
fixture the plan names, at a cost of up to 5 s per run.

Cause: the fixture is "the explicit historical 18-column `seat_runs` DDL at db.py:96-101" — i.e. a
ledger with **no `projects` table**. `db.connect` executes `PROJECTS_SCHEMA` (`CREATE TABLE IF NOT
EXISTS projects…`) **before** the new `BEGIN IMMEDIATE`. If the holder gets the lock first, the second
connector blocks *inside* `PROJECTS_SCHEMA`, never reaches its instrumented `BEGIN IMMEDIATE`, and the
holder's bounded wait for `second:begin-entry` expires. Measured (`…T164719Z-81`,
`…T164749Z-82`, `…T165514Z-96`):

| fixture | recipe | ordering assertion | holder gate fired | wall time |
| --- | --- | --- | --- | --- |
| 18-column `seat_runs` only (plan's literal fixture) | revision 5 holder-locked | 10/10 | **4/10, 7/10, 6/6 across runs** | 0.02 s … **5.32 s** |
| same + historical `projects`/`sessions` | revision 5 holder-locked | 10/10 | **10/10** | ≤ 0.05 s |
| same + historical `projects`/`sessions` | pre-BEGIN barrier (the F1 defect) | 6/10–7/10 | 10/10 | ≤ 0.04 s |

Whether the gate fires on the literal fixture depends on which connector reaches `PROJECTS_SCHEMA`
first — exactly the "scheduler luck" the plan forbids. The task is still implementable (my literal
implementation passes), but the plan's claim "This release condition pins acquisition, not just entry"
is not true on the fixture the plan specifies, and every suite run pays the expired wait.

**Fix the plan needs:** state that the concurrency fixture is a full historical v2 ledger — the 18-column
`seat_runs` DDL **plus** the historical `projects` and `sessions` tables an installed ledger already has
— and require `assert holder_wait_fired` so the release condition is observable. (Recorded choice C4: I
implemented the literal fixture and did not assert the wait, so the subtest is green but the gate is
inert; the probe above shows the fix works.)

### F2 — major — Task 1 step 3 / §2.3 M1 row (line 362), no mutation pins the revision-5 release rule

M1 lists "independently remove BEGIN IMMEDIATE only, COMMIT only, move the version re-read outside the
lock, or move `_apply_schema` before BEGIN". None of those edits reverts the *release rule* itself
(second connector released only after `holder:begin-acquired`). Measured (`…T164553Z-80`,
`…T164749Z-82`): substituting a pre-BEGIN barrier for the holder-locked release — the exact defect F1
was raised for — still passes the ordering assertion **2/10** and **6/10** times, because the
instrumented wrapper records `begin-acquired` after the real `execute` returns and SQLite's own lock
then serialises the two connectors. So the revision's headline fix has no deterministic mutation
coverage: a regression that reverts it is caught only probabilistically.

**Fix the plan needs:** add an M1 edit "release the second connector from its own begin-entry instead of
the holder-locked event" with the named assertion "holder never observed the second connector's
begin-entry", on the full historical fixture from F1 (where the gate fires 10/10, so the kill is
deterministic). I measured that assertion form: with the literal fixture it is itself flaky (1 pass in
8, `…T164927Z-84`); with the historical tables it is deterministic.

### F3 — minor — Task 1 `Files:` line 56, `db.py:288-301`

`288-301` is `_apply_schema`, which Task 1 **does not modify** (step 2 only reads it: "Use existing
`_apply_schema` per-column check"). The `(schema/migrations)` annotation reads as a modify target, so a
literal developer looks for an edit there that does not exist. Evidence: `git diff` touches only
`db.py` SCHEMA (96-110), MIGRATIONS (117-134) and `connect` (383-399). **Fix:** list `288-301` as a
read-only reference, as step 2 already does, or drop it from `Files:`.

### F4 — minor — Task 1 step 1, line 58, `roster.py:146-152` for "declaring dev and qa"

`roster.py:146-152` is `_served_db_filename` (the sibling-resolution helper), not the seat declaration
grammar. The sibling-file rule is `roster_path()` (22-23) and the declaration schema is
`_load_configuration` (61-128). `roster.py:193,202` (the wall-clock `open_run_counts` call and the
`runs` value) are exact. **Fix:** cite `roster.py:22-23,61-128` for the declaration and keep `193,202`
for the clock.

### F5 — minor — §2.3 manual procedure (line 358) vs M1a's two "replace its SQL" edits

The procedure requires "nonzero **assertion** failure naming the property (import/environment failure is
not a kill)". For `M1a` "replace its SQL with None" and "replace with XXROLLBACKXX" that is not
reachable: the mutated `conn.execute(None)` / `conn.execute('XXROLLBACKXX')` raises *inside* `connect`,
so the run ends in `TypeError: execute() argument 1 must be str, not None` /
`sqlite3.OperationalError: near "XXROLLBACKXX": syntax error` and the run contains **no**
`AssertionError` at all (`…T171844Z-97-rerun-named.out`: `"assertions": []` for both). Those two are
kills by the substituted error, not by a named assertion — the only two of the 50 edits in that class.
**Fix:** say those two edits are killed by the raised substitute error (the mutated rollback fails before
`assertIs(caught.exception, error)` can run), or drop them from M1a and rely on the "omit ROLLBACK" and
"omit close" edits, which do produce named assertions.

### F6 — minor — Task 1 step 2, line 59, the kind-absent fallback helper is unnamed

Step 2 describes the fallback inline ("if `kind` is absent use SQL predicate `1`, otherwise use
executed_predicate") and never names a helper, but §2.3's caller search (`rg -n '_executed\(|_has_kind\('`)
and the sole permitted carry class (`seat_runs.x__executed__mutmut_4`) both assume a function called
`_executed`. A developer who inlines the conditional instead produces different mutant ids and no
`x__executed__*` survivor, which makes the plan's named carry example unreproducible. **Fix:** name the
private helper in step 2, e.g. `seat_runs._executed(conn: object, alias: str = '') -> str`.

### F7 — minor — line 324, the quoted Task-1 counts do not reproduce (again)

Revision 5 correctly labels them dry-run-3/4 measurements, so this is a pointer, but a reviewer will
compare against 784/741/39/4 for seat_runs and find 821/763/54/4, and against 579/181/142/256 for db
and find 578/182/140/256. The seat_runs total rises because the revision-5 body adds `_has_kind` and
`_executed` and rewrites the four readers' SQL; the db total drops by one because the new branch is
shorter than the one dry run 4 wrote. **Fix:** none needed beyond the existing "revision-5 rerun
supersedes both" sentence; recorded so the numbers are not read as 37 missing mutants.

### F8 — minor — §2.3 `site removed` disposition (line 324) needs a file that is not in the tree

The procedure says: "If the literal revision-5 body removes an unreachable historical mutation site,
retain its old show diff with disposition `site removed`". The old `show` diff is supplied in
`.devrun/px8/facts/plan-5/evidence.txt` (line 34 and the revision-5 row 422) and the raw dry-run-4
output in `.devrun/px8/facts/dr-4/dry/`. Both are under `.devrun/`, which is gitignored: on this clone
`ls .devrun/px8/facts` is empty, and only `docs/evidence/px8/dr-4-deepseek.md` §5 describes the mutation
in prose. A developer starting Task 1 from the committed branch cannot retain the supplied bytes.
**Fix:** commit the `site removed` diff under `docs/evidence/px8/`, or state that the prose in
dr-4 §5/F8 is the retained evidence for that row.

### F9 — minor — §2.3 manual procedure, what counts as a kill when several subtests fail

For `M1-omit-column-kind` the *first* failures are `sqlite3.OperationalError: table seat_runs has no
column named kind` (the fixture's own insert); the named assertions (`AssertionError: 33 != 34`,
`'kind' not found in 'CREATE TABLE …'`) come later in the same run. The same holds for
`M1-remove-reports-table-with-index` (`no such table` first, then `[] != [('id','INTEGER',…)]`) and
`M1-remove-begin-immediate` (four fixture errors first, then `holder never acquired the write lock`).
Re-run with full stderr retained (`…T171844Z-97-rerun-named`, `mutations/named/*.err`) confirms all
three do contain named assertions. The procedure does not say whether an edit is killed when *any*
named assertion fails in the run or only when the *first* failure is an assertion; I read it as "any"
(recorded choice C9). Only the two M1a "replace its SQL" edits have none (F5). **Fix:** say an edit is
killed if the run contains a named assertion for the property, and that fixture errors caused by the
mutation may precede it.

---

## 6. Recorded choices

* **C1** — SO2a is not merged; "re-derive served state/config database resolution after SO2a's
  `config.db` split" has no target (no `config.db`, no `anjirlib/defaults/`).
* **C2** — The merged-base re-check ran against this clone's HEAD `9c7e2f3`, which *is* the base.
* **C3** — Baseline 818 was measured here rather than taken from `ba-1-pm-answers.md`, so no SO2a delta
  B is due.
* **C4** — The concurrency subtest uses the plan's literal pre-PX8 v2 fixture (18-column `seat_runs`
  only) and does **not** assert that the holder's bounded wait fired, so it is green; the measured
  consequence is finding F1.
* **C5** — "old row unchanged" is `row[:18] == old_row` plus `tuple(row[18:]) == (None,) * 16`.
* **C6** — Index placement is asserted as the four ordered text positions plus "the 16 columns are
  inside the `seat_runs` statement" and "no `ALTER TABLE` in SCHEMA".
* **C7** — The column-presence re-read inside the lock is `_apply_schema`'s own per-column checks; no
  second query was added.
* **C8** — The read-only byte comparison is over the main database file with the writer closed first.
* **C9** — An edit counts as killed when the run contains a named assertion for the property, even if
  the mutation also causes fixture errors first (finding F9).
* **C10** — Evidence lives under `.devrun/px8/dry/`; per-edit records in `mutations/`.
* **C11** — mutmut scratch copies live at `$TMPDIR/mutmut/task-1/<module>/` and
  `$TMPDIR/mutmut/base/<module>/`, with `mutants/` inside each copy.
* **C12** — The sole new-code carry (`_executed` alias → `None`) is adjudicated with the §2.3 caller
  search on this implementation, not on the pre-implementation tree.

---

## 7. Measured result

* **Focused:** `test_seat_reports.py` `Ran 2 tests, OK`; `test_seat_runs.py` `Ran 12 tests, OK`;
  `test_occupancy.py` `Ran 36 tests, OK` — on 3.12.14 and on 3.15.0.
* **Full suite:** **`Ran 820 tests in 190.343s`, `OK`, exit 0** — exactly the plan's 820 (818 + 2).
  `testdata/` and `docs/` untouched.
* **Frozen:** `OK: 15 frozen items byte-identical to e0129c1`, exit 0.
* **Mutations:** 50 independent Task-1 edits, **50 killed, 0 survived**, all restores byte-identical,
  all post-restore reruns exit 0.
* **mutmut Task 1:** db 578 / 182 killed / 140 survived / 256 no tests; seat_runs 821 / 763 / 54 / 4.
  Base: db 561/170/135/256; seat_runs 780/707/37/36. Survivor dispositions: 388 pre-existing
  carry-overs, 99 case-only equivalents, **1** permitted new-code carry, 0 unresolved.
* **Test count:** 818 → **820** (+2 discovered methods); `tests/test_seat_reports.py` is the only new
  file; `tests/test_seat_runs.py` +122/−1 with 12 methods unchanged, `tests/test_occupancy.py` +49/−0
  with 36 methods unchanged.
* **Final tree hashes** (`shasum -a 256`): `db.py 0c41504e…b0c6a`, `seat_runs.py bb68ae72…77ed3`,
  `occupancy.py 408c6710…6aa1`, `tests/test_seat_runs.py b1092335…12d9`,
  `tests/test_occupancy.py af0467bd…20c0`, `tests/test_seat_reports.py 6c590d0f…0eb3`.

blocking: F1 — revision 5's release condition ("second BEGIN released only by holder-locked event,
holder waits for second entry") does not fire on the fixture the plan names. The plan's pre-PX8 v2
fixture is "the explicit historical 18-column `seat_runs` DDL", which has no `projects` table, and
`db.connect` executes `PROJECTS_SCHEMA` before its `BEGIN IMMEDIATE`; when the holder wins that lock the
second connector blocks inside `PROJECTS_SCHEMA` and never records `begin-entry`, so the holder's
bounded wait expires. Measured: gate fired 4/10, 7/10 and 6/6 across runs on that fixture (up to 5.32 s
per subtest) versus 10/10 on the same fixture plus the historical `projects`/`sessions` tables. The
subtest is green either way, so the mechanism revision 5 was written for is inert and untested exactly
where the plan puts it. F2 is independent and also major: no M1 edit reverts the release rule, and
substituting a pre-BEGIN barrier still passes the ordering assertion 2/10–6/10 times, so the revision's
headline fix has no deterministic mutation coverage.
