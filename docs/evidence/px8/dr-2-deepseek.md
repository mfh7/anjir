# PX8 Task 1 dry run — revision 2

Dry-run seat. Plan `docs/plans/2026-10-18-anjir-px8.md` **revision 2**, Task 1 ("Add the ledger
without changing historical seats"). Detached copy `dr-px8-2`, a clone of branch `px8` at `b4440e9`.
Every command ran in that copy with
`TMPDIR=/private/tmp/claude-501/-Users-user-VSCode-anjir/017e106c-2558-4b90-9045-3a9099961c4c/scratchpad/dr-px8-2-tmp`
(outside every git tree) and `< /dev/null`. Evidence is under `.devrun/px8/dry/` with one
`<UTC timestamp>-<label>.{cmd,out,err}` triple per command (`.devrun/px8/dry/run.sh` is the wrapper);
mutation evidence is `.devrun/px8/dry/mutations/` with a `SUMMARY.jsonl` record per edit.
`PY=/Users/user/.anjir/venv/bin/python` (3.12.14). No git write, no install, no network.

The prior dry run of revision 1 (`docs/evidence/px8/dr-1-deepseek.md`) was read for its findings but
**none of its code was reused**: the two test methods, the SCHEMA/MIGRATIONS additions and the
`connect()` change here were written from the plan text and the spec §11 DDL.

## 0. Input hash

    $ shasum -a 256 docs/plans/2026-10-18-anjir-px8.md < /dev/null
    e1c4cfa233ce274d511d3d09146b7991e8dc654e8938c99b05264f9cecbf4081  docs/plans/2026-10-18-anjir-px8.md

Matches the brief and the plan's own revision-2 hash. `.devrun/px8/dry/*-00-input-hash.out`, exit 0.

## 1. Merged-base fact re-check (plan "Evidence, execution and boundaries")

**Done as written, with one recorded choice (C1).** This tree *is* the base (`b4440e9`); SO2a is not
merged, so the re-derivation of served state/config database resolution after SO2a's `config.db` split
has nothing to re-derive here. I checked that no `config.db` exists anywhere in the tree and that
`anjirlib/defaults/manifest.toml` is absent, so the plan's "never send config.db as the run ledger"
hazard cannot arise in this base (C1). Everything else the plan lists was re-checked against this tree:

| Check | Command | Result |
| --- | --- | --- |
| HEAD is the expected base | `git log --oneline -1` | `b4440e9 docs(px8): implementation plan revision 2 …` |
| Tree clean apart from the brief | `git status --short -- . ':(exclude).devrun'` | `?? BRIEF.md` only |
| All PX8 existing-file targets present | per-file `[ -e ]` loop over the plan's 33 paths | 31 present; `docs/reviews/px8-retro.md` and `anjirlib/defaults/manifest.toml` absent (both later-task outputs — no collision) |
| No new-path collision | `[ -e ]` over the six new paths | all six free (`tests/test_seat_reports.py`, `seat_reports.py`, `seat_runner.py`, `seat_sandbox.py`, `pm_launcher.py`, `seat-write-list.json`) |
| No `config.db` in this base | `find . -name config.db -not -path './.git/*'` | empty (exit 1) |
| Class-(a) subprocess probe intact | `tests/support.py:265` `subprocess.run` at import | present, so the plan's classification of `tests/test_{context,outbox,seat_runs,refresh,handoffs}.py` as (a) still holds |
| Baseline discovery is 818 | `$PY -B -m unittest discover -s tests -t tests` | **`Ran 818 tests in 185.646s`, `OK`** (`.devrun/px8/dry/*-02-baseline-suite.{out,err}`) — matches the plan's supplied 818, so no SO2a delta B is due |
| Pinned gate ref exists | `git cat-file -e 78a0734^{commit}` | exit 0; `scripts/gate.sh:13-17,54-58` still derive root from cwd and containment from `dirname "$0"` |

## 2. Task 1 step 1 — the two failing methods first

**Done as written, with recorded choices C3–C5.** Created `tests/test_seat_reports.py` with **only**
`test_ledger_migration` and `test_kind_filtering`; extended the existing exact-column assertion at
`tests/test_seat_runs.py:27` in place. Method identity in `test_seat_runs.py` is unchanged: 12 `def test_*`
before and after (`grep -c 'def test_'` = 12), no method added or deleted there.

What the two new methods assert, per the plan's step-1 sentence:

* **§11 declared types and explicit constraints exactly** — the 16 nullable `seat_runs` columns in
  declaration order with their declared SQL types; `seat_write_reports` and `seat_recorder_cursors`
  column-by-column with `notnull`/`dflt_value`/`pk`, including the two bare-PK cases the plan calls out
  (`seat_write_reports.id` and `seat_recorder_cursors.source` both report `notnull=0`).
* **Four-class CHECK** — `'violation'` raises `IntegrityError`; the four §11 classes insert cleanly.
* **source_key uniqueness** — a duplicate insert raises `IntegrityError`.
* **Both index column orders via `PRAGMA index_info`** — exactly `["project_id","run_id","at","id"]`.
* **CREATE-statement placement after `seat_runs`** — `SCHEMA.index(seat_write_reports)` and
  `SCHEMA.index(seat_recorder_cursors)` are both greater than `SCHEMA.index(seat_runs)`.
* **Cursor schema** — all six columns, types and NOT NULL flags.
* **`db.connect` twice on each of four fixtures**: fresh, pre-PX8 installed `user_version=2` (all 16
  columns and both tables absent), pre-seat `user_version=1`, and genuine pre-SO `user_version=0`; each
  asserts the complete old row (all 18 old columns) unchanged, every new column NULL, and
  `user_version` stays 2.
* **A separate pre-PX8 read-only metrics fixture without `kind`, as a subtest inside
  `test_ledger_migration`** — `report_data`/`report_text` retain the historical row, and the file bytes
  are unchanged after the read-only connect.
* `test_kind_filtering` seeds legacy/seat/refusal/PM rows (including `phase=''`) and asserts guard
  history, metrics PHASES grouping and groups, stale/open counts, and `roster.roster_data`'s per-seat
  `runs` value through `seat_runs.open_run_counts` (`roster.py:193,202`).

The class-(a) in-process carriers the plan names were extended in the same step: `test_s16_connect_adds_table`
(fresh / pre-seat-v1 / pre-so-v0 / installed-v2 matrix, twice each, with the exact column list and
null preservation), `test_s16_phase_guards` and `test_s17_claude_history` (refusal/PM/null-kind
subtests), `test_s15_metrics_command` (refusal/PM rows excluded from metrics), and `test_s06_no_rows`
(a version-2 read-only ledger without `kind` still renders).

Red run, before any product change:

    $ U test_seat_reports.py   → Ran 2 tests, FAILED (failures=128, errors=9)
    $ U test_seat_runs.py      → Ran 12 tests, FAILED (failures=1, errors=2)

Failures are the predicted ones: `'kind' not found in {…18 old columns…}`, `KeyError: 'id'` for the
missing `seat_write_reports` table, and `sqlite3.OperationalError: table seat_runs has no column named
kind`. Files: `*-06-red-seat-reports.{out,err}`, `*-08-red-seat-runs-2.{out,err}`.

## 3. Task 1 step 2 — the code change

**Done with one recorded choice (C2) and two findings (F1, F2).**

* `db.py` **SCHEMA**: the 16 §11 columns appended to the `seat_runs` declaration (not as separate
  `ALTER`s), and `seat_write_reports` + its `(project_id, run_id, at, id)` index + `seat_recorder_cursors`
  appended **after** the `seat_runs` block and its `seat_runs_slice` index. `SCHEMA.split("CREATE TABLE IF
  NOT EXISTS seat_runs")[0]` still contains neither new table, so `tests/test_seat_runs.py:13,330` stay
  meaningful.
* `db.py` **MIGRATIONS**: the same 16 tuples appended, no `SO_SCHEMA_*` increment, no backfill.
* `db.py` **`connect()`**: the plan's third call site, `elif version >= SO_SCHEMA_2: _apply_schema(conn)`,
  after the version-1 branch and before `PRAGMA journal_mode=WAL` / `_checkpoint`. The read-only branch is
  untouched. Measured: a pre-PX8 `user_version=2` ledger gains all 16 columns and both tables on the first
  connect and is unchanged on the second, with the historical row's `kind` still NULL.
* `seat_runs.executed_predicate(alias='')` returns exactly `(kind IS NULL OR kind='seat')`, and
  `(r.kind IS NULL OR r.kind='seat')` with an alias; it is used in `guard_rules`, `open_run_counts`,
  `stale_open_runs` and `report_data`. `report_data` filters before `PHASES.index`, and falls back to
  "every row is legacy" when the ledger has no `kind` column.
* `actor`/`harness_ref` untouched. `occupancy.seat_run_counts` / `stale_open_run_findings` still delegate
  to `seat_runs`; `occupancy.context_pointers` is unchanged as the plan instructs.

Focused commands after the change (green):

    $ U test_seat_reports.py   → Ran 2 tests, OK
    $ U test_seat_runs.py      → Ran 12 tests, OK

## 4. Task 1 step 3 — mutations, S, frozen

### Mutations

**Done as written, with recorded choices C6–C8.** The plan's three rows (M1, M2 Task-1 part, M3) were
expanded into **48 independent single edits**; each was applied to a byte-saved base, run against the
focused commands, then restored by file write (never `git checkout`), and the focused commands re-run.
Every restore is byte-identical (`restore=equal` for all 48) and every post-restore rerun is OK
(`post_ok=True`). Per-edit `*.out`/`*.err` and `SUMMARY.jsonl` are in `.devrun/px8/dry/mutations/`.

| Group | Edits | Killed | Killed by |
| --- | --- | --- | --- |
| M1: each of the 16 columns omitted from **both** SCHEMA and MIGRATIONS in one edit | 16 | 16 | `test_ledger_migration` type/legacy-null subtest, or `test_s16_connect_adds_table`'s exact column list |
| M1: remove each new table / index | 4 | 4 | missing table, cursor schema, `index missing`, wrong index column order |
| M1: CREATE-table placement moved before `seat_runs` | 1 | 1 | the `SCHEMA.index(…)` placement assertion |
| M1: omit one MIGRATIONS tuple only (SCHEMA still declares it) | 2 | 2 | `pre-px8-v2` / `pre-seat-v1` migration subtest |
| M1: remove the new `connect()` v2 `_apply_schema` call | 1 | 1 | `fixture='pre-px8-v2'` + `fixture='installed-v2'` subtests |
| M1: backfill `kind='seat'` / `self_test='pass'` | 2 | 2 | "legacy row must keep a NULL kind" |
| M2 (Task-1 part): remove the four-class CHECK / remove `source_key UNIQUE` | 2 | 2 | invalid class accepted; duplicate insert accepted |
| M3: remove the predicate from guards / open counts / stale counts / report | 4 | 4 | guard-rule list; `{'plan-author@p1': 2}`; stale list; report row set |
| M3: filter out NULL kinds | 1 | 1 | legacy row disappears from guards/report |
| M3: group PM phase before the filter (two forms) | 2 | 2 | `ValueError: tuple.index(x): x not in tuple` |
| M3: remove the kind-absent read-only fallback | 1 | 1 | `sqlite3.OperationalError: no such column: kind` |
| M4: reverse the predicate's two branches | 1 | 1 | the exact-text assertion on `executed_predicate()` |
| Carrier attribution: the same open-count/stale-count edits against `test_seat_runs.py` alone, and against `test_seat_reports.py` alone | 4 | 2 killed, 2 survive | see F4 |
| SCHEMA-only omissions (control) | 3 | 3 | see F5 |
| M3 as the plan words it, against `test_seat_actor.py` (the row's own third carrier) | 2 | 0 killed, 2 survive | see F8 |
| M3 control: guard the `PHASES.index` key against a non-PHASES phase instead of filtering first | 1 | 0 killed, 1 survives (equivalent) | see C8 |
| **Total** | **48** | **43 killed, 5 survive** | |

The five survivors:

1. `M3-open-counts-carrier-test_seat_runs-only` and 2. `M3-stale-counts-carrier-test_seat_runs-only` —
   the same property in two functions: the new predicate in `open_run_counts` / `stale_open_runs` is
   only exercised by `tests/test_seat_reports.py`, not by `tests/test_seat_runs.py` (F4).
3. `M3-actor-guards-no-predicate` and 4. `M3-actor-open-counts-no-predicate` — the M3 row's
   `test_seat_actor.py` carrier does not seed any `kind` value at all (`insert_run`, `:88-94`), so it
   cannot see this property (F8).
5. `M3-metrics-phases-index-before-filter` — my own control edit (guard the `PHASES.index` key with
   `if k[0] in PHASES else 0`). It is **equivalent**, not a gap: the plan's real edit is the one that
   *moves* the filter after the grouping (`M3-group-before-filter` / `M3-group-PM-phase-before-filter`),
   and both of those are killed by `ValueError: tuple.index(x): x not in tuple`. Recorded so the
   equivalence is not read as a survivor.

All five were re-run after the last code change; the two F4 survivors are the finding's evidence.

### S — full suite, once

    $ $PY -B -m unittest discover -s tests -t tests < /dev/null
    Ran 820 tests in 185.410s
    OK                                          (exit 0)

stdout and stderr to separate files: `.devrun/px8/dry/*-42-FINAL-suite.{out,err}`.
**820 = 818 + 2, exactly the plan's cumulative figure.** No snapshot or testdata file was edited
(`git status --short -- testdata/ docs/` is empty).

### Frozen check

    $ $PY -B scripts/verify_frozen_items.py < /dev/null
    OK: 15 frozen items byte-identical to e0129c1        (exit 0)

`.devrun/px8/dry/*-43-FINAL-frozen.out`.

## 5. Stop

Stopped at Task 1's last step. Task 2 was not started. No commit, add, stash, checkout, reset or branch.
Final tree: `M anjirlib/core/db.py`, `M anjirlib/core/seat_runs.py`, `M tests/test_seat_runs.py`,
`?? tests/test_seat_reports.py` (`*.md5` below), plus untracked `BRIEF.md` and `.devrun/`.

---

# Findings

### F1 — major — Task 1 step 2, `anjirlib/core/db.py:96-123,286-302,351-390`
The plan's own `db.py` range for the connect call site is **still off by one block after revision 2**.
The plan says the new `_apply_schema(conn)` call goes "on the read-write `connect()` branch
`elif version >= SO_SCHEMA_2`, after the version-1 migration branch and before journal-mode/checkpoint
work (`db.py:381-389`)". In this tree those instructions live at **`db.py:363-369`** — `if version ==
SO_SCHEMA_1:` is line 363 and `conn.execute('PRAGMA journal_mode=WAL')` is line 368. Lines 381-389 are
inside `tx()` (`db.py:377-385`) and `event()` (`db.py:388-390`); `_apply_schema` is at `db.py:288-301`,
not 293-302 (`for table, col, decl` is line 293, the function body ends at 301).
**Evidence:** `nl -ba anjirlib/core/db.py` (base copy saved at `.devrun/px8/dry/base/db.py`);
`.devrun/px8/dry/base/db.py:363` = `if version == SO_SCHEMA_1:`, `:368` = `PRAGMA journal_mode=WAL`,
`:377` = `def tx(`, `:388` = `def event(`. The revision table row "Dry-run F1" cites `db.py:351–390`
and the raw probe `…probe-v2-real-3.out:5–8`; the *probe* lines 5-8 are the four-line v2 result block,
which is correct, but the *code* anchor is not. A developer following the anchor literally edits `tx()`.
**Fix:** cite `db.py:363-369` for the insertion point (or "the `elif` after the `if version ==
SO_SCHEMA_1:` branch at `db.py:363`") and `db.py:288-301` for `_apply_schema`.

### F2 — minor — Task 1 step 2, "append exactly spec §11 columns to both SCHEMA and MIGRATIONS"
"Append … to both SCHEMA and MIGRATIONS" does not say *where in SCHEMA*. Two readings both satisfy
"append" and only one satisfies the plan's own later ordering sentence: (a) append the columns to the
existing `seat_runs` `CREATE TABLE` declaration, or (b) append 16 `ALTER TABLE seat_runs ADD COLUMN`
statements after the `seat_runs` block. Reading (b) also puts the new tables "after seat_runs" and would
pass every test the plan names, but it would leave `db.SCHEMA` no longer the full ledger DDL, which the
existing tests at `tests/test_seat_runs.py:13,330,344` rely on (they `executescript` a SCHEMA slice and
expect a usable table). I chose (a) (C2).
**Evidence:** `.devrun/px8/dry/base/db.py:96-101` (one `seat_runs` statement) versus the plan's
"append new CREATE TABLE/index statements after seat_runs so old tests slicing SCHEMA before seat_runs
stay meaningful". A (b) implementation passes the two new methods as written.
**Fix:** say "append the 16 columns to the `seat_runs` CREATE TABLE declaration in SCHEMA (one
statement), and the same 16 tuples to MIGRATIONS".

### F3 — minor — Task 1 step 1, "Assert … four-class CHECK, source_key uniqueness, both index column order `(project_id,run_id,at,id)` via PRAGMA index_info and CREATE-statement placement after seat_runs"
The sentence packs four assertions into one clause and names the index name nowhere. `PRAGMA
index_list(seat_write_reports)` returns **two** rows on the finished schema — the explicit
`seat_write_reports_project` (`unique=0`) and SQLite's implicit `sqlite_autoindex_seat_write_reports_1`
for `source_key UNIQUE` (`unique=1`). A developer who asserts `len(index_list) == 1` (the literal
reading of "both index column order … via PRAGMA index_info") fails; the correct filter is
`row[3] == 'c'` (origin "c" = CREATE INDEX). The plan also never names the index, so the developer
invents it (`seat_write_reports_project`, or `_run` as in the revision-1 diff).
**Evidence:** measured `.devrun/px8/dry/*-10-green-seat-reports-2.err` iteration 1
(`AssertionError: 0 != 1` before filtering on origin) and the direct probe
`PRAGMA index_list` → `[(0,'seat_write_reports_project',0,'c',0),(1,'sqlite_autoindex_…',1,'u',0)]`.
**Fix:** name the index and say "the one CREATE INDEX entry (`origin='c'`)"; or say "assert the
`source_key` autoindex is present too".

### F4 — major — Task 1 step 3 / mutation table M3, `tests_dir = ["tests/test_seat_runs.py"]`
The plan's declared in-process carrier for `seat_runs.py` **cannot kill the two new predicate sites it
claims to carry**. `tests/test_seat_runs.py` contains **zero** references to `open_run_counts` or
`stale_open_runs` (`grep -c` = 0 and 0), so under the plan's exact `[tool.mutmut]` line for
`anjirlib/core/seat_runs.py` every mutant in those two functions is reported **`no tests`** (17 and 9
respectively), and my own manual M3 edits to them **survive** when run against `test_seat_runs.py`
alone. They are killed only by `tests/test_seat_reports.py`, which the plan's TOML line does not name.
The plan's classification table asserts the opposite: "Existing guard/history/metrics methods gain
refusal/PM/null-kind and old-readonly subtests (Task 1)" under `tests_dir = tests/test_seat_runs.py`,
and the mutation row M3 says "seat_runs.py: remove kind predicate independently from guards, metrics,
open counts, stale counts" with `U test_seat_reports.py`, `U test_seat_runs.py`, `U test_seat_actor.py`
— but mutmut does not run `test_seat_reports.py`.
**Evidence:** `.devrun/px8/dry/mutations/M3-open-counts-carrier-test_seat_runs-only` → `SURVIVED`;
`M3-stale-counts-carrier-test_seat_runs-only` → `SURVIVED`; the same two edits against
`test_seat_reports.py` → `KILLED`. mutmut 3.8.0 stats on a scratch copy with the plan's literal TOML:
`seat_runs.py` 787 mutants, **36 survived, 30 no tests**, of which `open_run_counts` 17 and
`stale_open_runs` 9 are `no tests`
(`.devrun/px8/mutmut/task-1/seat_runs/final-results.out`). Adding `tests/test_seat_reports.py` to
`tests_dir` turns those into real kills *and* exposes 9 more survivors that the `no tests` label hid
(44 survived), i.e. the plan's carrier line is not just incomplete, it hides real gaps.
**Fix:** make the carrier line `tests_dir = ["tests/test_seat_runs.py", "tests/test_seat_reports.py"]`
for `seat_runs.py` (and the same for `db.py`, whose migration path is also exercised by
`test_ledger_migration`), or move the open/stale predicate subtests into `test_seat_runs.py`.

### F5 — minor — Task 1 step 3, mutation row M1 ("omit each newly declared seat_runs column … from both SCHEMA and MIGRATIONS together")
The revision-2 text adds "(SCHEMA-only omission is expected to survive because MIGRATIONS repairs it)".
**That expectation is false for the column the new predicate reads.** A SCHEMA-only omission of `kind`
is **killed**, not survived: the `_apply_schema` per-column check does re-add the column through
`ALTER TABLE`, but it re-adds it at the **end** of the table, so the exact-column-order assertion and
`test_s16_connect_adds_table` fail — and on the fresh-`executescript` fixtures used by the guard tests
there is no MIGRATIONS pass at all, so `guard_rules` raises `OperationalError: no such column: kind`.
SCHEMA-only omission of a column the predicate does not read (`runner_pid`, `recorder_peak_rate`) is
also killed, by the exact column list.
**Evidence:** `.devrun/px8/dry/mutations/M1-SCHEMA-ONLY-omit-kind--test_seat_runs.py.err` →
`ERROR … sqlite3.OperationalError: no such column: kind`;
`M1-SCHEMA-ONLY-omit-runner_pid--test_seat_runs.py.err` → `FAIL … self.assertEqual(cols,
OLD_COLUMNS + PX8_COLUMNS)`. Both `killed=True` in `SUMMARY.jsonl`.
**Fix:** drop the parenthetical, or replace it with "the SCHEMA-only form is also expected to be
killed, by column order and by the predicate's `no such column` on the SCHEMA-sliced fixtures".

### F6 — minor — Task 1 step 1, "Call `db.connect` twice on each of fresh, pre-PX8 installed user_version=2 …, and pre-seat user_version=0/1 fixtures; … assert unchanged complete old rows/nulls and installed user_version stays 2"
"Installed user_version stays 2" is only true of the `user_version=2` fixture. On the `user_version=0`
and `user_version=1` fixtures the same `connect()` correctly advances them to 2 (that is the SO
migration). The sentence reads as one assertion over all four fixtures; taken literally it fails on two
of them. The plan's revision table (row "Dry-run F2") does not resolve this.
**Evidence:** `.devrun/px8/dry/*-09-green-seat-reports.err` — the `pre-seat-v1` and `pre-so-v0`
subtests assert `user_version == 2` after connect, and the base tree already does this
(`db.py:359-366`), so the "stays 2" clause can only belong to the v2 fixture.
**Fix:** "…and the installed `user_version=2` fixture keeps `user_version` 2; the 0/1 fixtures advance
to 2."

### F7 — minor — Task 1 step 1, "Seed refusal/PM rows (including phase='') and legacy/seat rows: guard history, metrics PHASES grouping, stale/open counts include only executed kinds, including `roster.roster_data`'s per-seat `runs` value via `seat_runs.open_run_counts` (`anjirlib/core/roster.py:193,202`), not a fictitious separate actor query"
Two problems. (a) The seeded rows must be **open** for the `runs`/stale assertions to mean anything, but
"stale/open counts" also requires a row **older than the 24-hour window**, so the seed has to mix open
rows inside and outside the window; the sentence does not say so and a single "now-10s, open" seed
makes `stale_open_runs` return `[]` and the assertion vacuous (I hit exactly this: first green run
failed with `[] != ['r-legacy000001', …]`). (b) `roster.roster_data` returns `runs` **per seat**, keyed
`f"{name}@{project_id}"`, so the assertion is over `[seat['runs'] …]`, not over the `open_run_counts`
dict — and the roster must be written beside the ledger (`roster.toml` next to `PRAGMA database_list`'s
`main` file, `roster.py:146-152`), which the sentence does not mention.
**Evidence:** `.devrun/px8/dry/*-10-green-seat-reports-2.err` (`Lists differ: [] != ['r-legacy000001',
'r-seat00000002']` for the `now`-relative stale call) and `*-05-probe-roster.out` (roster `runs` = 3
with no filter, i.e. the counter is per-seat).
**Fix:** "seed at least one open executed row older than `RUN_WINDOW` and one inside it, write
`roster.toml` beside the ledger, and assert `[s['runs'] for s in roster.roster_data(conn, project)['seats']]`".

### F8 — minor — Task 1 step 3, mutation rows M1/M2/M3 task-ID column ("M2 / 1,5,6", "M3 / 1,8,9")
M2 and M3 are shared across tasks, but only their Task-1 part is executable here. The row text for M2
("make cursor update occur before/without report transaction") and M3 ("filter PM rows out of the PM
slice only", the `test_seat_actor.py` carrier) reference code that Task 1 does not create
(`seat_reports.py` has no cursor update; `test_seat_actor.py` has no `open_run_counts` predicate
coverage). A developer running "M2" and "M3" as named gets failures that are not Task-1 properties.
I applied only the Task-1 parts and recorded that (C6).
**Evidence:** `test_seat_actor.py:262-279` (`test_r04_count_stale`) has no `kind` column in
`insert_run` (`:88-94`), so `M3-actor-open-counts-no-predicate` and `M3-actor-guards-no-predicate`
**survive** (`SUMMARY.jsonl`, `killed=False`) — the row's `test_seat_actor.py` carrier does not carry
this property.
**Fix:** split M2/M3 into per-task rows, and drop `test_seat_actor.py` from M3's Task-1 carriers (or add
the `kind` column to `insert_run` and a refusal/PM row to `test_r04_count_stale`).

### F9 — minor — plan "Mutation classification and literal procedure", `[tool.mutmut]` blocks for `db.py` and `seat_runs.py`
The plan's literal `[tool.mutmut]` lines (`paths_to_mutate = ["anjirlib/core/db.py"]`) **do not run at
all** in this repository, with mutmut 3.8.0 and the plan's own command. mutmut resolves
`resolved_mutated_source_paths = cwd/mutants/<source_paths>` and copies only `source_paths` into
`mutants/`; with `paths_to_mutate` naming a single file, `mutants/anjirlib/core/` contains only that
file, so `import anjirlib.core.db` (and `anjir.py`'s `import anjirlib`) fails at stats collection:
`ModuleNotFoundError: No module named 'anjir'` → `failed to collect stats. runner returned 2`. The same
failure occurs for the PX2 pilot module (`context.py`), so this is not Task-1-specific. It runs only
when the mutated *package* is the copied source path, e.g.
`paths_to_mutate = ["."]` + `only_mutate = ["anjirlib/core/db.py"]` (563 mutants, stats OK), or
`paths_to_mutate = ["anjirlib", "anjir.py"]` + `only_mutate = [...]` (also OK). Note the second form
mutates `anjir.py` unless `only_mutate` is also given.
**Evidence:** `.devrun/px8/mutmut/task-1/db/run.out` and `…/seat_runs/literal-toml.out` →
`E ModuleNotFoundError: No module named 'anjir'` / `failed to collect stats. runner returned 2`;
`…/context-pilot/run.out` (same failure on the untouched pilot module);
`…/db/run4.out` (`paths_to_mutate=["."]` + `only_mutate`) → `563/563`, stats OK.
**Fix:** state the working TOML, e.g. `paths_to_mutate = ["."]` + `only_mutate = ["anjirlib/core/db.py"]`,
and note that `mutants/` then holds a full copy (so `TMPDIR` and `.gitignore` still apply).

### F10 — minor — Task 1 step 3, "Run both focused commands, Task-1 mutations below, S (820 assumption), frozen checks"
Task 1 has no class-(a) mutmut obligation in the task steps themselves (the mutation section is
separate), but the plan's mutation section says the class-(a) "stats failure is a blocking classification
finding with exact output" and "Dry run measures stats per module on a copy". Measured on copies of the
final tree with a working TOML: `db.py` 563 mutants, **172 killed, 135 survived, 256 no tests**;
`seat_runs.py` 787 mutants, **721 killed, 36 survived, 30 no tests**. On the *unmodified base* the same
configuration gives `db.py` 561/135 survived/256 no tests and `seat_runs.py` 780/37 survived/36 no tests
— so Task 1 adds 2 `db.py` mutants and 7 `seat_runs.py` mutants and **reduces** survivors by 1, while
its own new code contributes exactly **one** new survivor
(`x_executed_predicate__mutmut_3`, `prefix = f"{alias}." if (alias) and False else ""`, which no test
distinguishes because no production caller passes an alias). 43 of the 44 `seat_runs.py` survivors are
pre-existing code, not Task 1's. This is a measurement, not a defect in Task 1 — but the plan says
"every survivor killed or individually justified for the code reviewer; no blanket exemption for old
code", so the developer's Task-1 run inherits ~170 survivors it did not create.
**Evidence:** `.devrun/px8/mutmut/task-1/{db,seat_runs}/{final-run,final-results}.out` versus
`.devrun/px8/mutmut/task-1/baseline-{db,seat_runs}/{run,results}.out`; survivor-per-function counts in
`*-48-survivor-analysis.out`. Adding `tests/test_seat_reports.py` to `seat_runs.py`'s `tests_dir` (F4)
kills the one new survivor as well and raises the count to 44 survivors, all pre-existing
(`…/seat_runs-with-reports/results.out`).
**Fix:** say which of the pre-existing survivors the Task-1 developer must justify (or defer them to a
carry-over row, as the PX2 pilot did for its 43).

### F11 — minor — Task 1 step 1, "Only the two named new methods are added; no sibling method for this case"

Unambiguous for the new file, but the same sentence's later clause ("also extend `test_s16_connect_adds_table`
… existing guard/history/metrics methods … and existing `test_s06_no_rows`") means `tests/test_seat_runs.py`
grows by **five subtest blocks inside existing methods**. The plan says "count stays +2", which is right,
but a developer checking the count with `grep -c 'def test_'` sees 12 unchanged and might not notice that
the file grew by 127 lines. No defect; recorded so the count is not mistaken for "no test changes".
**Evidence:** `git diff --stat -- tests/test_seat_runs.py` → 127 insertions, 2 deletions; `grep -c 'def
test_'` = 12 both sides.

### F12 — minor — Task 1, `anjirlib/core/seat_runs.py:32-33,78-94,153-163`
Two of the three sub-ranges start in the middle of a function instead of at it, so a developer editing
"the named lines" misses the function head that the plan's own instruction also touches.
`open_run_counts` is defined at **`seat_runs.py:73`** and its `GROUP BY seat_address` string is at 78, so
the range `78-94` starts inside it (and runs through `log_verdict`, 90-94, which Task 1 does not change).
`report_data` is defined at **`seat_runs.py:155`**; `153-163` starts on a blank line and ends at the
`raise` inside its `except`. `32-33` is right for the `Rule`/`guard_rules` pair.
**Evidence:** `.devrun/px8/dry/base/seat_runs.py` line map — `73:def open_run_counts`, `83:def
stale_open_runs`, `90:def log_verdict`, `155:def report_data`.
**Fix:** `seat_runs.py:31-33,73-87,155-180` (the four functions the predicate goes into), or name the
four functions instead of a line range.

---

# Measured result

* **Focused:** `test_seat_reports.py` `Ran 2 tests, OK`; `test_seat_runs.py` `Ran 12 tests, OK`
  (`.devrun/px8/dry/*-40-FINAL-reports.{out,err}`, `*-41-FINAL-runs.{out,err}`).
* **Full suite:** **`Ran 820 tests in 185.410s`, `OK`, exit 0** — exactly the plan's 820
  (818 baseline + 2), `.devrun/px8/dry/*-42-FINAL-suite.{out,err}`.
* **Frozen:** `OK: 15 frozen items byte-identical to e0129c1`, exit 0 (`*-43-FINAL-frozen.out`).
* **Mutations:** 48 independent edits, 43 killed by assertion-level failures, 5 survivors (2 × F4,
  2 × F8, 1 equivalent control); every restore byte-identical, every post-restore rerun OK
  (`.devrun/px8/dry/mutations/SUMMARY.jsonl`).
* **mutmut (measured, not a Task-1 step):** `db.py` 563 mutants / 135 survived / 256 no tests;
  `seat_runs.py` 787 / 36 / 30 — both under a TOML that actually runs (F9), both reduced to the base
  comparison in F10.
* **Recorded choices:** C1 (no SO2a `config.db` in this base), C2 (append columns to the `seat_runs`
  declaration, not as trailing `ALTER`s), C3 (read the "index ordering" clause as both column order and
  statement placement), C4 (the `runs` assertion is per-seat over `roster.roster_data`), C5 (a running
  PM row in the seed, so open-count filtering is observable), C6 (only the Task-1 parts of M2/M3),
  C7 (the SCHEMA-only control edits, which contradict F5's parenthetical), C8 (alias-form predicate
  assertion added to `test_kind_filtering` to kill the reversed-branch edit).

blocking: F4 — the plan's declared in-process carrier for `anjirlib/core/seat_runs.py` is
`tests_dir = ["tests/test_seat_runs.py"]`, and that file contains no reference to `open_run_counts` or
`stale_open_runs`, so under the plan's literal `[tool.mutmut]` line every mutant in the two new predicate
sites is reported `no tests` (17 and 9) and the plan's own M3 edits to them survive the carrier it names;
they are killed only by `tests/test_seat_reports.py`, which the line does not include, so Task 1's
declared mutation evidence for two of the four filter sites cannot be produced as written.
