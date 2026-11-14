# PX8 Task 1 — code review round 1 (Code Review seat)

Diff under review: `ba9b90c..72efd6e` on branch `px8` (code: `cd4ce32`; test fixes: `e110e9a`,
`3a937f5`, `2e618e3`; report: `72efd6e`). Judged against `docs/specs/2026-10-17-anjir-px8-design.md`
(rev 4), `docs/plans/2026-10-18-anjir-px8.md` rev 5 Task 1, and `docs/evidence/px8/dr-5-pm-answers.md`
(F1–F9 + plan-review minors 1–2, governing where they contradict the plan). The developer report
`docs/evidence/px8/dev-1-deepseek.md` was checked, not trusted. Read the whole diff, not only the fix
commits.

Review boundary (process §2.1): component = Task 1 ledger schema + executed-kind filtering; model =
correctness, concurrency/locking in `db.connect`, legacy-ledger compatibility, and tests that pin the
property they name. Hands-on/host-backend evidence (mutmut files under the dev's TMPDIR, `.devrun/px8/dev/`
command records) is gitignored and not present in this copy; those claims are judged from the code and
from independent re-runs here, per the report-independence rule.

## Findings

1. **minor — the delivered diff changed `_apply_schema`'s behavior despite pm answer F3 declaring
   `db.py:288-301` read-only for Task 1.** `anjirlib/core/db.py:312` (`_apply_schema`'s statement loop)
   now executes the new `CREATE TABLE seat_write_reports` / `seat_recorder_cursors` and
   `CREATE INDEX seat_write_reports_project` statements because they were appended to `SCHEMA`; the
   pre-PX8 `_apply_schema` never created them. The dev's claim "…`_apply_schema` is byte-identical to
   `ba9b90c`" (dev-1-deepseek.md §4, F3 row) is true of the function's text but the function now does new
   work — a distinction the dry-run-5 F1 defect (fixture-blocking inside a real `CREATE TABLE` before the
   lock) shows is not pedantic: statement placement relative to `BEGIN IMMEDIATE` matters. Evidence:
   `git diff ba9b90c 72efd6e -- anjirlib/core/db.py` adds the two `CREATE TABLE`s + index at SCHEMA
   lines 105-116, which `_split_statements(SCHEMA)` feeds to `_apply_schema` (`db.py:307-313`); the
   dr-5 F1 fix (`tests/test_seat_reports.py:29-41`, `OLD_PROJECTS_DDL`) exists precisely because a real
   CREATE outside the lock blocked the second connector. Effect today: benign — pre-existing callers of
   `_apply_schema` are `_stage_so_schema` (v0→1, itself under `BEGIN IMMEDIATE`, `db.py:325-351`) and
   `occupancy.migrate_seats` (v1→2, under `BEGIN IMMEDIATE`, `occupancy.py:237`); both acquire the lock
   first and the statements are `IF NOT EXISTS`, so behavior is correct. Fix needed: none blocking; the
   F3 answer should be read as "function body read-only" (satisfied) and the record corrected — or, if
   the PM meant no behavioral change at all, gate the new statements on `version >= 2` in a later task.
   Non-blocking under §2.1 because the plan's own instruction ("append new CREATE TABLE/index statements
   after seat_runs", plan line 58) requires exactly this.

2. **minor — `test_s16_connect_adds_table`'s new `installed-v2` subtest fixture is not a full historical
   v2 ledger.** `tests/test_seat_runs.py:50-57` builds the v2 fixture from only the 18-column
   `seat_runs` DDL (`old_ddl`), with no `projects`/`sessions` tables. The dr-5-pm F1 answer ("the
   concurrency fixture is a full historical v2 ledger: the 18-column seat_runs DDL plus the historical
   projects and sessions tables") is implemented in `tests/test_seat_reports.py:80-91`
   (`old_ledger()`), but this sibling matrix fixture is the exact bare shape F1 showed makes
   `db.connect` do real `CREATE TABLE` work (`PROJECTS_SCHEMA`, `db.py:385`) outside the PX8 lock. Here
   it is sequential, so the double-connect matrix still passes and the row/null assertions are valid;
   only the "installed v2" fidelity claim is weaker than in `test_seat_reports.py`. Evidence: compare
   `tests/test_seat_runs.py:50-57` with `tests/test_seat_reports.py:22-41`; dr-5 F1 disposition at
   `docs/evidence/px8/dr-5-pm-answers.md:13`. Fix: reuse the full-fixture shape (add the historical
   `projects`/`sessions` DDL) in the s16 subtest in a later round, or note the difference.

3. **minor — the developer's mutmut/mutation evidence is not verifiable in this copy.** All records
   (`SUMMARY-final.jsonl`, `.mut.err` files, mutmut results under `$TMPDIR/mutmut/task-1/`, the
   `.devrun/px8/dev/` quadruples) live in gitignored or TMPDIR paths absent from this clone, so the
   claims "45/45 edits killed", "0 new-code survivors", "F2 edit 10/10 kills" cannot be re-checked from
   artifacts. I therefore re-ran the decisive properties independently (below); the code-level claims I
   could verify all held. Fix: none for Task 1's code; the PM gate should confirm the retained evidence
   directories exist in the dev copy per process §2.3 before merge.

## Independent verification performed in this copy

* Full suite, brief interpreter, stdout/stderr to separate TMPDIR files:
  `TMPDIR=<cr-px8-1-tmp> /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null`
  → **`Ran 820 tests in 184.513s`, `OK`, exit 0** (`…/cr-px8-1-tmp/suite.{out,err}`). Matches plan's
  818+2 and the dev's claim.
* Frozen checks: `/Users/user/.anjir/venv/bin/python -B scripts/verify_frozen_items.py < /dev/null` →
  `OK: 15 frozen items byte-identical to e0129c1`, exit 0.
* Focused carrier 10×: `U test_seat_reports.py` → 10/10 `OK` (the F1/F2 concurrency subtest is green
  deterministically on the final fixture).
* Mutation 1 (reviewer-run): removed `_executed(conn)` from `report_data`'s SQL →
  `AssertionError: Lists differ: ['r-ex-done',…,'r-ref-kx','r-ref-kx-old'] != [4 executed rows]`,
  `FAILED (failures=1)`; restored by byte copy, `git status` clean.
* Mutation 2 (reviewer-run): removed `conn.execute('BEGIN IMMEDIATE')` from the new `connect` branch →
  `AssertionError: False is not true : holder never observed the second connector's begin-entry` and
  `'begin-acquired' not found … : no explicit BEGIN under the lock`, `FAILED (failures=2, errors=4)`;
  restored, clean. The named assertions kill both edits exactly as the plan/F2 require.
* Legacy-path probe: a v0 database carrying an 18-column `seat_runs` connects to 34 columns with `kind`
  present and `user_version=2` (no exception), so the `_has_kind` fallback cannot leave a pre-PX8 seat
  table readable-but-unfiltered through the normal `db.connect` paths.
* Dev-report claims verified by inspection: production files byte-identical between `cd4ce32` and
  `72efd6e` (`git diff cd4ce32 72efd6e -- anjirlib/` empty); final file SHA-256s match the report §7
  table; method counts are exactly +2 (`test_seat_reports.py` 2, `test_seat_runs.py` 12,
  `test_occupancy.py` 36); no changes to `docs/process.md`, templates, scripts, `tests/support.py` or
  `testdata`.

## Properties checked against spec §11 / plan Task 1 and found correct

* 16 §11 columns appended inside the single `seat_runs` CREATE in SCHEMA and as MIGRATIONS tuples, in
  §11 order; no SO version bump; no backfill; old-row values and NULL preservation asserted as
  `row[:18]`/`(None,)*16`.
* `seat_write_reports` declared SQL types, four-class CHECK, `late`/`count` `(notnull,dflt)` pins,
  bare-PK `(0, None)` pins, UNIQUE `source_key`, explicit index `seat_write_reports_project`
  `(project_id, run_id, at, id)` distinguished from the `origin='u'` autoindex; statement order
  seat_runs < reports < index < cursors pinned by text positions.
* `connect`'s `elif version >= SO_SCHEMA_2:` branch: `BEGIN IMMEDIATE`, in-lock `user_version` re-read,
  `_apply_schema` under the lock, COMMIT, `ROLLBACK` on BaseException when in transaction, re-raise,
  outer close-on-failure; `_apply_schema` keeps its per-column PRAGMA checks and no executescript.
  Concurrency fixture uses events (no sleeps), fixed labels assigned at thread start,
  `object.__setattr__` forwarding, `holder_wait_fired` asserted before result inspection, full
  historical v2 fixture with `projects`/`sessions` asserted.
* `_has_kind` has no OperationalError catch; missing-table returns no rows; the locked-database case is
  pinned to propagate (`locked-pragma-propagates` subtest). `executed_predicate()` and
  `executed_predicate('r')` both pinned; `_executed` named and pinned (F6).
* guard_rules/open_run_counts/stale_open_runs/report_data filter refusal/PM rows, retain NULL-kind
  legacy rows; refusal and PM rows seeded open, recent and strictly older than RUN_WINDOW, including an
  old open refusal and old open PM; PM rows keep `slice=''`, `phase=''`, `seat='pm'`; `report_data`
  filters before `PHASES.index`; `report_data(conn, '')` → empty, `report_text(conn, '')` →
  `(2, 'anjir: metrics: invalid slice ')`; roster case seeds `dev@<project>` at `time.time()-30` and the
  refusal carries the seat address so the open-count filter is observable (D3 fix verified: mutation
  shown above kills with `{'dev': 2…} != {'dev': 1…}` shape).
* `occupancy.context_pointers` emits run-log pointers only for executed kinds with the kind-absent
  fallback, preserves harness-ref for every kind; warnings consume the filtered pointers; legacy
  kind-less pointer case covered in `test_t10_context_pointers`.
* Refusal rows carry `ended_at` per test seeds; no harness sentinel behavior exists to regress (Task 8
  scope).

## Suite result measured by this reviewer

`Ran 820 tests in 184.513s` — `OK`, exit 0 (Python 3.12.14, `/Users/user/.anjir/venv/bin/python`,
TMPDIR outside every git tree). Focused: `test_seat_reports.py` 2/2 OK ×10 runs;
frozen items 15/15 byte-identical.

## Verdict

OK
