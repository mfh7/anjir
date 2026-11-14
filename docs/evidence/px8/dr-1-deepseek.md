# PX8 Task 1 dry run — "Add the ledger without changing historical seats"

Dry-run seat. Plan `docs/plans/2026-10-18-anjir-px8.md` revision 1, Task 1.
Clone `dr-px8-1` of branch `px8` at `88c6fc7`. Every command below was run in that copy with
`TMPDIR=/private/tmp/claude-501/-Users-user-VSCode-anjir/017e106c-2558-4b90-9045-3a9099961c4c/scratchpad/dr-px8-1-tmp`
(outside every git tree) and `< /dev/null`. Evidence is under `.devrun/px8/dry/` with one
`<UTC timestamp>-<label>.{cmd,out,err}` triple per command; `.devrun/px8/dry/run.sh` is the wrapper.
`PY=/Users/user/.anjir/venv/bin/python` (Python 3.12.14); `python3` on PATH is 3.15.0, which is the
plan's default for mutation runs.

## 0. Input hash

    $ shasum -a 256 docs/plans/2026-10-18-anjir-px8.md < /dev/null
    17a18bf5c2b548ae2575ed097d5ee6208127bb8751c63c067668625918ccf581  docs/plans/2026-10-18-anjir-px8.md

Matches the brief and the plan's `final-hashes.txt`. Also re-checked, both match:
`docs/specs/2026-10-17-anjir-px8-design.md` = `1f1ef5df…594d`, `docs/intent/px8.md` = `086c439a…ee62`
(`.devrun/px8/dry/*-recheck-hashes.out`).

## 1. Merged-base fact re-check (plan "Evidence, execution and boundaries")

**Done as written, with one recorded choice.** This tree *is* the base (`88c6fc7`); SO2a is not merged,
so the re-derivation of served state/config database resolution after SO2a's `config.db` split does not
apply. I verified that no `config.db` and no `anjirlib/defaults/manifest.toml` exist in this tree, so the
"never send config.db as the run ledger" hazard cannot arise here (choice C4).

| Check | Command | Result |
| --- | --- | --- |
| HEAD is the expected base | `git log --oneline -1` | `88c6fc7 docs(px8): implementation plan revision 1 (Sol, 18 tasks, 858 tests)` |
| Working tree clean apart from the brief | `git status --short -- . ':(exclude).devrun'` | `?? BRIEF.md` only |
| All PX8 existing-file targets present | loop over the plan's file list | 27 of 29 present; `docs/reviews/px8-retro.md` and `anjirlib/defaults/manifest.toml` absent (both are later-task outputs, so their absence is expected, not a collision) |
| No new-path collision | `ls tests/test_seat_reports.py anjirlib/core/{seat_reports,seat_runner,seat_sandbox,pm_launcher}.py anjirlib/core/seat-write-list.json` | exit 1, all six absent — clean |
| Class-(a) classification still holds | `grep -n '_OLD_USR_PY3 = _old_usr_python3' tests/support.py` | `273:_OLD_USR_PY3 = _old_usr_python3()` — the module-level subprocess probe the plan cites is intact, so no test file becomes class (a) and the plan's "no class-(a) TOML lines" stands |
| Baseline discovery | `$PY -B -m unittest discover -s tests -t tests` | **`Ran 818 tests`, `OK`**, 183.3 s — matches the plan's supplied 818 baseline exactly, so no SO2a delta B is due |

## 2. Task 1 step 1 — the two failing methods

**Done as written, with two recorded choices (C2, C3).**

Created `tests/test_seat_reports.py` with only `test_ledger_migration` and
`test_kind_filtering`; extended the existing exact-column assertion in `tests/test_seat_runs.py:27`
in place, keeping all 12 method identities (`diff` of `def test_*` sets: `SAME-METHOD-SET`).

    $ U test_seat_reports.py     → Ran 2 tests, FAILED (failures=17, errors=1)
    $ U test_seat_runs.py        → Ran 12 tests, FAILED (failures=1)

The failures are the ones the plan predicts: missing §11 columns, missing `seat_write_reports` /
`seat_recorder_cursors`, and `sqlite3.OperationalError: table seat_runs has no column named kind`.

## 3. Task 1 step 2 — the code change

**Done with a recorded choice (C1); see finding F1, which is blocking.**

* `db.py` SCHEMA: 16 nullable §11 columns appended to `seat_runs`; `seat_write_reports` (four-class
  `CHECK`, `source_key TEXT NOT NULL UNIQUE`, index `(project_id, run_id, at, id)`) and
  `seat_recorder_cursors` appended **after** the `seat_runs` block, as the plan's ordering instruction
  requires. Verified the pre-`seat_runs` slice of `SCHEMA` still contains neither new table
  (`*-probe-slice.out`), so `tests/test_seat_runs.py:13,330` stays meaningful.
* `db.py` MIGRATIONS: the same 16 tuples appended. No `SO_SCHEMA_*` increment, no backfill.
* `seat_runs.executed_predicate(alias='')` returns exactly `(kind IS NULL OR kind='seat')`, and
  `(r.kind IS NULL OR r.kind='seat')` with an alias (`*-probe-predicate.out`). Used in `guard_rules`,
  `open_run_counts`, `stale_open_runs`, `report_data`.
* `report_data` filters before `PHASES.index`, and falls back to "all rows are legacy" when the `kind`
  column is absent, so old read-only metrics still render (`*-probe-*` plus the in-test legacy case).
* `actor`/`harness_ref` untouched; `occupancy.seat_run_counts`/`stale_open_run_findings` still delegate
  to `seat_runs` (`*-probe-occupancy.out`), and `occupancy.context_pointers` still lists every row
  unfiltered as the plan instructs (`*-probe-ctxptr.out`).

**The choice C1.** The plan says to reach a version-2 ledger "using the existing `_apply_schema`
per-column check (`db.py:293-302`), no SO version increment". Appending the tuples is not sufficient:
`_apply_schema` is only reachable from `_stage_so_schema` (`user_version` 0) and `normalize_v1_schema`
(`user_version` 1). Measured on a byte-faithful pre-PX8 **version-2** ledger built from the saved
original `db.py`:

    pre-PX8 ledger with user_version=2:
      missing PX8 seat_runs columns: ['kind', …, 'leader_started_at']   (all 16)
      seat_write_reports present: False; seat_recorder_cursors present: False
      user_version after connect: 2

(`*-probe-v2-real-3.out`.) I therefore added one call on the version-2 read-write path in `connect()`:

    elif version >= SO_SCHEMA_2:
        # PX8 §11: appended columns/tables reach an already-migrated ledger through the same
        # per-column check; no new SO version and no backfill.
        _apply_schema(conn)

After it, the same ledger gains all 16 columns and both tables on the first connect and is unchanged on
the second, with the historical row's `kind` still `NULL` (`*-probe-legacy-twice.out`). This edit is
outside the `db.py:96-123,286-302` ranges the plan names — finding F1.

## 4. Task 1 step 3 — focused commands, mutations, S, frozen

**Focused commands: done as written.**

    $ U test_seat_reports.py     → Ran 2 tests, OK
    $ U test_seat_runs.py        → Ran 12 tests, OK

**Mutations: done as written.** M1/M2/M3 from the plan's table were expanded into 31 independent
single edits, each applied to a byte-saved base, run, then restored by file write (never `git checkout`).
All 31 were killed by an assertion (no import/environment failure counted as a kill):

| Group | Edits | Killed by |
| --- | --- | --- |
| M1: omit each of the 16 columns from **both** SCHEMA and MIGRATIONS | 16 | `test_ledger_migration` type/legacy-null assertion (or the `no column named …` insert in `test_kind_filtering`) |
| M1: remove each new table/index | 3 | `seat_write_reports table missing`, cursor-schema list, `index missing` |
| M1: omit one MIGRATIONS tuple only | 2 | `MIGRATIONS lacks the seat_runs.<name> tuple` |
| M1: backfill legacy `kind='seat'` | 1 | `legacy row must keep a NULL kind` |
| M2: remove the four-class CHECK / remove `source_key UNIQUE` | 2 | `'CHECK' not found`; `assertRaises(sqlite3.IntegrityError)` |
| M3: remove the predicate from guard/open/stale/report | 4 | guard-rule list, `{'pm@p': 1, …}`, stale list, row-set assertion |
| M3: filter out NULL kinds | 1 | existing `test_seat_runs.py` `test_s16_phase_guards` / `test_s17_claude_history` |
| M3: group PM phase before filter | 1 | `[('plan', 2), ('plan', 0), ('first-pass', 0)] != [('plan', 2)]` |
| M3: remove old-readonly missing-kind fallback | 1 | `KeyError: 'kind'` in `report_text` |

Full log: `.devrun/px8/dry/mutations/SUMMARY.log`; per-edit `.out`/`.err` beside it.
**Restore equality:** `shasum -a 256` of both files after the last restore is byte-identical to the saved
base (`db.py 8374b300…7b5fa9`, `seat_runs.py 02817357…b8b7eb`), and `cmp` against the saved copies is
silent (`*-mut/after-restore.sha256`, `base.sha256`).

**S: done as written — the count matches.**

    $ $PY -B -m unittest discover -s tests -t tests < /dev/null
    Ran 820 tests in 189.431s
    OK                                    (exit 0)

stdout and stderr to separate files: `.devrun/px8/dry/20261018T093856Z-full-suite.{out,err}`.
**820 = 818 + 2, exactly the plan's cumulative figure.** No snapshot/testdata file was edited
(`git status --short -- testdata/ .devrun/px8/facts/` is empty).

**Frozen check: done as written.**

    $ $PY -B scripts/verify_frozen_items.py < /dev/null
    OK: 15 frozen items byte-identical to e0129c1        (exit 0)

## 5. Stop

Stopped at Task 1's last step. Task 2 was not started. No commit, add, stash, checkout, reset or branch.

---

# Findings

### F1 — blocking — Task 1 step 2, `anjirlib/core/db.py:96-123,286-302`
The plan's migration instruction cannot reach the ledger it must migrate. `_apply_schema` (the
per-column check the plan names at `db.py:293-302`) is called only from `_stage_so_schema`
(`user_version` 0) and `normalize_v1_schema` (`user_version` 1). `connect()` runs neither on a
`user_version` 2 ledger, so appending to SCHEMA/MIGRATIONS alone leaves every existing install — and
every fixture built from the merged base — without the §11 columns or the two new tables.
**Evidence:** `.devrun/px8/dry/*-probe-v2-real-3.out` — a pre-PX8 version-2 ledger keeps all 16 columns
missing and gets neither table after `connect()`. Contrast `*-probe-v2-migration.out`, where the same
columns *do* appear once `_apply_schema` is invoked explicitly.
**Fix the plan needs:** state the third call site. E.g. "append the tuples to SCHEMA and MIGRATIONS *and*
call `_apply_schema(conn)` on the `user_version >= 2` read-write path in `connect()`", and widen the
`db.py` file range from `96-123,286-302` to include `connect()`. As written, a developer who edits only
the named lines gets a schema that passes on a fresh fixture and silently misses the real upgrade — the
one case this task exists to protect.

### F2 — major — Task 1 step 1, "migration twice on fresh and legacy fixtures"
"Legacy" is ambiguous between two fixtures with different migration routes: pre-PX8 (`user_version` 2,
the installed shape — the route F1 breaks) and pre-seat-migration (`user_version` 0/1, already covered
by `normalize_v1_schema`). A literal reading could pick only the latter and still pass, hiding F1.
**Evidence:** `db.py:288-302` and `connect():381-389` show the two disjoint routes;
`*-probe-v2-real-3.out` (v2) versus the v0 row of the same probe (v0 gains everything).
**Choice recorded (C2):** I tested both. **Fix:** name the fixture by its `user_version`, not by the word
"legacy".

### F3 — minor — Task 1 step 2, "append exactly spec §11 columns to both SCHEMA and MIGRATIONS"
The `seat_write_reports.id` and `seat_recorder_cursors.source` primary keys are declared without
`NOT NULL`, and SQLite reports `notnull=0` for them (rowid alias / bare `PRIMARY KEY`). A test that
asserts "§11 columns/types exactly" by `PRAGMA table_info` notnull flags must special-case them; a
literal `NOT NULL` reading would demand a DDL that differs from §11's own text.
**Evidence:** `*-green-seat-reports.err` iteration 1 (`('source','TEXT',0)` vs `1`; `'id'` in the
not-null set), later resolved by asserting the §11 text rather than inferred notnull.
**Fix:** say whether "types exactly" means the declared SQL type only (my reading) or also notnull flags.

### F4 — minor — Task 1 step 1, "actor-use count"
Neither spec §11 nor the plan names a function for the "actor-use count", and no such query exists in
the tree: the only actor-adjacent run counter is `roster.roster_data`'s per-seat `runs` value, which is
`seat_runs.open_run_counts(...)` keyed by `seat_address` (`roster.py:193,202`). "Actor-use" is therefore
not a distinct code path from the "stale/open count" the same sentence already names, so the sentence
asks for two assertions over one mechanism.
**Evidence:** `grep` over the tree finds no `actor-use`/`actor_use`/`GROUP BY actor` outside the spec and
plan text themselves.
**Choice recorded (C3):** asserted the `roster.roster_data` `runs` counter.
**Fix:** name the function, or drop "actor-use count" as a separate item.

### F5 — minor — Task 1 step 3, mutation row M1
M1 says "omit each newly declared seat_runs column one at a time from both SCHEMA/MIGRATIONS". Applied to
SCHEMA **alone** the mutation survives (`test_seat_reports.py` still `OK`), because MIGRATIONS re-adds the
column on both the fresh and the migrated fixture. Only the both-places form is killed. That is the plan's
wording, so no defect — but a developer reading "omit … from SCHEMA/MIGRATIONS" as two independent edits
will record a false survivor.
**Evidence:** `*-mut-check` (SCHEMA-only `kind` omission) `Ran 2 tests, OK`; both-places form
`FAILED (failures=3, errors=3)`.
**Fix:** write "omit from both in one edit; the SCHEMA-only edit is expected to survive".

### F6 — minor — Task 1 step 2, "Retain legacy read-only metrics support"
The instruction's own citation, `tests/test_seat_runs.py:342-360`, is the *existing* `test_s06_no_rows`
body, not new coverage: it builds a version-2 read-only ledger lacking `override_reason`, not lacking
`kind`. So the fallback the plan asks for is not covered by the test it points at; without a new
assertion the `kind`-absent path is dead code under mutation (my M3 "remove old-readonly missing-kind
fallback" edit survived `test_seat_reports.py` and was killed only by the added in-test legacy case).
**Evidence:** `tests/test_seat_runs.py:344-360` (the cited range); mutation `M3-no-legacy-fallback`
first run `rc_reports=0 rc_runs=1`, `KeyError: 'kind'` after I added the case.
**Fix:** cite the new assertion the developer must add, rather than the existing method that does not
exercise it.

### F7 — minor — Task 1 step 1, "Assert … index ordering"
"Index ordering" reads two ways: the *column order* of the `(project_id, run_id, at, id)` index, or the
*statement order* of the new `CREATE TABLE`s after `seat_runs`. Step 2's later sentence (the SCHEMA
slicing constraint) is the only place the second meaning is stated, so step 1's item is unanchored.
**Evidence:** my assertion covers both (`PRAGMA index_info` column order, and
`SCHEMA.index(...) > SCHEMA.index("seat_runs")`).
**Fix:** name which ordering, or say "both".

### F8 — minor — Task 1, `tests/test_seat_runs.py:11-37` file range
The range's `11-37` covers `SchemaTest.test_s16_connect_adds_table`; the exact-column assertion the plan
tells the developer to extend is line 27, and lines 28-37 are the separate old-column migration case that
needs no change. The range is not wrong, but "extend existing exact-column assertion" maps to one line.
**Evidence:** `diff -u` of the saved original against the edited file shows exactly one hunk at line 27.
**Fix:** cite `tests/test_seat_runs.py:27` for the edit.

### F9 — minor — plan "Count: +2; cumulative +2, 820"
The count is right and measured (818 → 820), but it depends on the two new methods living in one new file
and on the extended existing method *not* growing a sibling. F6's needed legacy-readonly coverage has no
home under a literal +2 unless it is folded into `test_ledger_migration` as a subtest, which is what I
did; the plan does not say so.
**Evidence:** `unittest` discovery of `test_seat_reports.py` lists exactly the two named methods; the
full suite reports `Ran 820`.
**Fix:** say the legacy-readonly case is a subtest inside `test_ledger_migration`, or budget +3.

---

# Measured result

* **Focused:** `test_seat_reports.py` `Ran 2 tests, OK`; `test_seat_runs.py` `Ran 12 tests, OK`.
* **Full suite:** `Ran 820 tests in 189.431s`, `OK`, exit 0 — **matches the plan's 820 exactly**
  (baseline 818 + 2). Files: `.devrun/px8/dry/20261018T093856Z-full-suite.{out,err}`.
* **Frozen:** `OK: 15 frozen items byte-identical to e0129c1`, exit 0.
* **Mutations:** 31/31 killed by assertions; restore verified byte-identical.
* **Recorded choices:** C1 (`_apply_schema` on the v2 path — see F1), C2 (which "legacy" fixture),
  C3 (what "actor-use count" means), C4 (no SO2a `config.db` in this base) —
  `.devrun/px8/dry/choices.md`.

blocking: F1 — Task 1 step 2 as written does not migrate an existing `user_version=2` ledger. `_apply_schema`, the per-column check the plan names, is unreachable from `connect()` on a version-2 database, so appending the §11 columns and the two new tables to SCHEMA/MIGRATIONS alone leaves every installed ledger and every merged-base fixture without them (measured: all 16 columns and both tables still absent after `connect()`); the plan must name the `connect()` call site and widen its `db.py` range before a developer can implement the task literally.
