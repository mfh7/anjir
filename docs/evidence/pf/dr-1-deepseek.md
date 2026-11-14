# DONE — Dry run of Task 1 (additive ledger, refusal exclusions, basis)

Tree: detached copy of branch `pf` at `61b688a4d12b027f3ca343b75ec26a6adf5100c2`
(`.devrun/pf/facts/recheck/head.txt`). No git writes were made. Every command and its output is under
`.devrun/pf/dry/` with a UTC timestamp per command; `.devrun/pf/dry/COMMANDS.txt` is the index of all of
them with their exit codes, and `.devrun/pf/facts/task-1/` holds the copies named by the plan.

Input hash gate: `shasum -a 256 docs/plans/2026-10-18-anjir-pf.md < /dev/null` →
`995f537d8aadbec49d12ecbabe9117517dd8482125384b82d14a393689b81745`, identical to the brief, so the run
was allowed to continue. Spec (`db009cc0…`) and intent (`f0040004…`) hashes also match the plan header
(`.devrun/pf/facts/recheck/input-hashes.txt`).

## Per plan step

### Step 0 — merged-base fact re-check (as far as it applies to this tree)

**Done as written, with one recorded choice.** This tree *is* the base: `anjirlib/core/preflight.py`,
`tests/test_pf_*.py` and `tests/pf_helpers.py` do not exist, and no `PX8`/`quota_lib`/`SO_SCHEMA_3` marker
exists outside `BRIEF.md` (`.devrun/pf/facts/recheck/absent-modules.txt`). The recheck output is
`.devrun/pf/facts/recheck/merged-base-recheck.md`, with `callers.txt`, `readonly-risk.txt`, `anchors.txt`.

Re-run caller search (decisive lines): `guard_rules` ← `seat_recorder.py:125`; `open_run_counts` ←
`roster.py:193`, `occupancy.py:901`; `stale_open_runs` ← `occupancy.py:908`; `report_text/report_data` ←
`cli/main.py:640`. `report_data` is reached from a **read-only** connection (`cli/main.py:626`) and from
`tests/test_seat_runs.py:358` on a legacy version-2 ledger whose `seat_runs` table has no `kind`. That is the
one place the plan's two instructions collide (finding 3).

One literal risk-targeted dry run was performed before Task 1 (SQLite DDL behaviour used to build a
deterministic rollback fixture): `.devrun/pf/dry/sqlite-name-collision.py` →
`index collision: OperationalError there is already an index named ix`, `view collision: no error`,
`trigger collision: no error`.

Citation drift against this tree (all minor, none changes the work):

| Plan says | This tree | Note |
| --- | --- | --- |
| `db.tx` at `db.py:378-386` | `db.py:377-385` | decorator line is 377 |
| `seat_runs.py:143-176` for the report split | `report_data` is `:155-173` | `:142-152` is `_mins`/`_block` |
| `occupancy.py:860-874` context pointers | `:861-875` | off by one |
| `seat_recorder.py:160-219` spawn block | `:160-224` | tail is longer |
| `cli/main.py:449-455` argparse for seat-run | `:449-455` is the seat-run parser block, `:556-561` dispatch | exact for Task 6, not used here |

### Step 1 — write the three failing tests

**Done as written.** New file `tests/test_pf_ledger.py` with exactly three methods
(`test_pf_additive_migration_v2`, `test_pf_refusals_do_not_count_as_execution`,
`test_p2_basis_and_first_of_kind`), table-driven with subTests. The pre-PF schema is a literal
`PRE_PF_SCHEMA` string (not derived by stripping the new schema). Fixtures cover version 0/1/2, repeated
connects, an index-name collision for the rollback leg, all AC9 basis/sentinel cases, `(started_at,id)` ties
and a read-error `Broken` connection.

### Step 2 — run F test_pf_ledger.py, preserve the red output

**Done as written.** `.devrun/pf/facts/task-1/red.log`
(`.devrun/pf/dry/task1-red-2.log`): `FAILED (failures=5, errors=3)`, exit 1. The failures are real missing
behaviour, not setup errors:

```
AttributeError: module 'anjirlib.core.seat_runs' has no attribute 'record_pf_attempt'
sqlite3.OperationalError: no such table: pf_metadata
AssertionError: False is not true : ['id', 'slice', ..., 'harness_ref']   # no PF columns
AssertionError: Error not raised                                          # no migration failure to roll back
```

### Step 3 — add the schema and the PF migration

**Done as written, with one recorded choice.** `anjirlib/core/db.py`: five columns appended to the fresh
`SCHEMA` (`kind TEXT NOT NULL DEFAULT 'executed'`, `pf_json`, `containment`, `containment_checked_at`,
`containment_detail`), `PF_COLUMNS`/`PF_METADATA_SCHEMA` constants,
`pf_metadata(singleton INTEGER PRIMARY KEY CHECK(singleton=1), p4_active_since REAL NOT NULL)` created
empty, and `ensure_pf_schema(conn)` called on every writable `connect` after the SO stages. It uses
`db.tx` (no nested `BEGIN`), does not touch `user_version`, does not rewrite old rows, and errors propagate
so `connect` closes the connection. Verified: `.devrun/pf/dry/connect-error-probe.log` → after a forced
stage failure `columns after failure: [... 'harness_ref']` (nothing committed), `second connect columns:
['kind', ...]`, and a forced `ensure_pf_schema` exception leaves the connection closed.

Choice recorded: the plan says "omit each of the other five PF columns" while naming five columns *including*
`kind`; Task 1 adds five, so after `kind` four remain. I mutated `kind`'s default plus each of the four others
(five mutants), not five after `kind`.

### Step 4 — writers, basis queries, executed-only filters

**Done as written, with one recorded choice.** `anjirlib/core/seat_runs.py`:
`record_pf_attempt(conn, identity, pf_json, *, refused, ended_at, messages)` (no transaction of its own, no
printing, refusal → `kind='refusal'`, `exit_code=2`, `verdict='blocked'`, `verdict_line=messages[0][:200]`,
`containment` null), `pf_basis_reasons(conn, project_id, model, phase, basis)` returning `{code,message}` and
propagating errors, and `kind='executed'` predicates in `guard_rules`, `open_run_counts`, `stale_open_runs`.
`_start/start/finish` are untouched.

Choice recorded (finding 3): the predicates are applied through `_has_kind(conn)`, which omits the fragment
when the read-only legacy ledger has no `kind` column, because a bare `kind='executed'` in SQL would break the
documented legacy read path.

### Step 5 — split report rows, refusal section

**Done as written, with recorded choices.** `report_data` now returns execution `rows` plus `refusals`, and
`_block`/wall/header aggregation run on executed rows only; an absent `kind` on an old row is treated as
executed via `db._col`; the `OperationalError` handling still re-raises anything but `no such table`.
`report_text` returns `no seat runs` only when both lists are empty, keeps the zero-refusal report
byte-identical, and otherwise appends `Refusals: N` and the `## PF refusals` table with `|` escaped and
control characters rendered `\xNN`.

Choices recorded (ambiguities 4–5 in `.devrun/pf/plan-ambiguities.md`): the placement of `Refusals: N` and
the exact reason-cell format `P1: tmpdir: P1: TMPDIR <unset> is not an absolute writable directory`.

### Step 6 — update the existing exact-column assertion and legacy construction in tests/test_seat_runs.py

**Done as written.** `tests/test_seat_runs.py:26-32`: the exact column list gains the five PF columns, and the
legacy-schema construction strips the new block as well as the old one. Test count and old report semantics
unchanged (`Ran 12 tests ... OK`, `.devrun/pf/dry/final-F-seat-runs.log`).

### Step 7 — focused commands, S, M1–M4

**Done as written.**

| Gate | Command | Result |
| --- | --- | --- |
| F test_pf_ledger.py | `"$PF_PY" -B -m unittest discover -s tests -p test_pf_ledger.py < /dev/null` | `Ran 3 tests … OK` (exit 0) — `.devrun/pf/dry/final-F-ledger.log` |
| F test_seat_runs.py | same with `-p test_seat_runs.py` | `Ran 12 tests … OK` (exit 0) — `.devrun/pf/dry/final-F-seat-runs.log` |
| S | `"$PF_PY" -B -m unittest discover -s tests -t tests < /dev/null` | **`Ran 821 tests in 200.497s`, `OK`** (exit 0) — `.devrun/pf/dry/suite-split.stdout`/`.stderr`, stdout and stderr in separate files under `.devrun/pf/dry/` |
| frozen check the plan's slice relies on | `"$PF_PY" -B scripts/verify_frozen_items.py < /dev/null` | `OK: 15 frozen items byte-identical to e0129c1` (exit 0) — `.devrun/pf/dry/frozen-2.log` |
| M1–M4 | see below | all subedits killed |

**Measured test count: 821** (818 baseline + 3 new methods), matching the plan's "B+3 = 821 here".
Discovery IDs before/after: `.devrun/pf/dry/ids-baseline.txt` (818) vs `ids-count2-restored.txt` (821); the
only additions are the three new `test_pf_ledger.PFLedgerTest` IDs, nothing removed
(`comm -13` / `comm -23` in the step output). Count boundary control: rename one new `test_` → `_test_`,
count 821 → 820 → 821 with bytes restored (`count2-before/-suppressed/-restored.log`).

**Manual mutations M1–M4** (`.devrun/pf/dry/mutate.py`; per subedit: save original bytes under
`.devrun/pf/facts/task-1/mutations/<id>-original`, apply one subedit, run the focused command, capture the
nonzero exit, restore by file rewrite, prove byte equality, rerun the same command). Summary:
`.devrun/pf/facts/task-1/mutations/SUMMARY.log` (`mutation-table-3.log`) and `RESTORE-EQUALITY.txt`.

| Mutation | Subedits applied | Focused command | Killed by |
| --- | --- | --- | --- |
| M1 | omit `kind` default (M1-a); omit `pf_json`/`containment`/`containment_checked_at`/`containment_detail` in turn (M1-b-*); skip ensure on writable SO-v2 connect (M1-c); rewrite a historical actor (M1-d); allow partial commit on migration error (M1-e) | F test_pf_ledger.py | `None != 'executed'`; `AssertionError: False is not true` per column; `version=2` missing columns + `Error not raised`; `('a-rewritten',…) != ('a-old',…)`; `'kind' unexpectedly found in [...]` |
| M2 | remove the executed predicate in `guard_rules`, `open_run_counts`, `stale_open_runs`, named basis, sentinel (separately) | F test_pf_ledger.py | guard → refusal counted as first-pass; counts → refusal in `runs=<n>`; stale → refusal in stale list; named → refusal became basis; sentinel → refusal became a conflict |
| M3 | refusals in the total accumulator (M3-a2), in per-phase blocks (M3-a3b), in per-seat blocks (M3-a4b), in wall/header duration (M3-e); drop the refusal section (M3-b); missing old `kind` treated as refusal (M3-c); every `OperationalError` as empty history (M3-d) | F test_pf_ledger.py **and** F test_seat_runs.py | `5 != 1`; `4 != 1 : develop`; `(2, 10.0, [1,0,1,0,0]) != (1, 10.0, [1,0,0,0,0])`; `'| total | 0 | 0.0 | — | …' not found`; `Refusals: …` not found + `report escaping`; legacy row lost (`'| r-0000000000d1 | plan | p | m |' not found`); `OperationalError not raised` |
| M4 | drop project/model filters one at a time (M4-a/M4-b), require success (M4-c), require same phase for the named row (M4-d), remove the phase filter for the sentinel (M4-e), reverse the conflict tie order (M4-f), turn a DB error into first-of-kind success (M4-g), drop the project filter on the named row (M4-h/M4-l), drop the `ended_at` filter (M4-i/M4-j), reverse the earliest order (M4-k) | F test_pf_ledger.py | each `test_p2_basis_and_first_of_kind` subcase named in the log |

Two mutants initially **survived** and are reported as such rather than hidden: M2 `open_run_counts` and M2
sentinel (`M2-counts-FIRST-RED-survived.log`, `M2-sentinel-FIRST-RED-survived.log`). The cause was my test, not
the plan: the open-count control seeded only an in-window open refusal (so the pre-existing `seat_address IS
NOT NULL` filter hid it) and no open refusal of the model/phase under test. I strengthened the existing named
method with an older open refusal and a refusal-model sentinel case, then re-ran M2 (now killed) and S.

Test/helper control per the plan's "Test/helper/config controls": pin an incorrect expected literal in the new
module (`T1-a2`: `"executed"` → `"executedX"`) and in the modified legacy module (`T1-b3`: drop the last column
from the exact list) → both red under their own F command, restored, green.

### Step 8 — stop

**Done as written.** Stopped at Task 1's last step. Task 2 was not started.

## Findings

1. **major — Task 1 step 3 vs step 4 (`db.ensure_pf_schema` on *every* writable connect).** The plan requires
   the PF stage on every writable `connect`, implemented inside `db.tx` (`BEGIN IMMEDIATE`). Measured against
   the real code, this converts every already-migrated writable connect into a write-lock acquisition:
   `.devrun/pf/dry/connect-lock-default.log` → `failed after 16.78s: OperationalError: database is locked` for a
   plain `db.connect(path)` while another connection holds the write lock (pre-PF behaviour:
   `connect-lock-without-pf.log` → `succeeded in 0.000s`); `connect-lock-hook.log` →
   `timeout=1 connect: failed after 2.05s: database is locked`, i.e. the hook path
   (`cli/main.py:89,520` use `timeout=1`; `handoffs.py:520` documents "a locked database costs 1 s per
   statement, not 10 s") now blocks for its full budget and then fails where it used to succeed. A read-only
   fallback keeps `status/metrics` working (`connect-any-probe.log` → `read-only fallback`,
   `status-latency.log` → `anjir metrics … rc=1 in 0.00s`), so this is a latency/availability regression on the
   writable path, not data loss. **Fix the plan needs:** state that the stage must skip the write lock when the
   ledger is already PF-complete — e.g. probe `PRAGMA table_info(seat_runs)` plus the `pf_metadata` row in
   `sqlite_master` and return before `db.tx`, opening the transaction only when something is missing. A
   fast-path variant was verified as a one-function change: `connect-lock-fastpath.log` →
   `succeeded after 0.00s` and `f-ledger-fastpath.log` → `Ran 3 tests … OK`.

2. **major — Task 1 step 4 (`kind='executed'` restrictions in `guard_rules`, `open_run_counts`,
   `stale_open_runs`) vs step 5 ("Treat absent `kind` in an old read-only row as executed via `db._col`").**
   `db._col` works on a row mapping, not inside a SQL `WHERE`, so the two instructions cannot both be met
   literally: `cli/main.py:626` opens every `status`/`roster`/`metrics` read read-only, and
   `roster.roster_data` → `open_run_counts` and `occupancy.stale_open_run_findings` → `stale_open_runs` are
   reachable from it. Evidence: with the literal unconditional predicate
   (`.devrun/pf/dry/readonly-reach-literal.log`) a pre-PF version-2 ledger read-only gives
   `roster.roster_data (anjir roster): OperationalError: no such column: kind` and
   `occupancy.stale_open_run_findings (anjir status/doctor findings): OperationalError: no such column: kind`,
   and `literal-kind-probe2-mutant.log` shows `open_run_counts` raising the same error; today both return
   (`readonly-reach-conditional.log` → `0`, `['stale-run']`). The plan never says how the predicate is meant to
   degrade on a read-only legacy ledger. **Fix:** add one sentence to step 4 naming the mechanism, e.g. "apply
   the predicate only when `PRAGMA table_info(seat_runs)` shows `kind`, so the documented read-only legacy
   reads keep working", and add that case to `test_pf_refusals_do_not_count_as_execution` (or the legacy
   `test_s06_no_rows` fixture) so the mechanism is pinned.

3. **minor — Task 1 step 3, "omit each of the other five PF columns in turn" (M1).** Five columns are added in
   total, `kind` included, so only four remain after `kind`; the mutation schedule is arithmetically
   inconsistent. Fix: "omit each of the other four PF columns in turn".

4. **minor — Task 1 step 5, `Refusals: N` and the `## PF refusals` table.** Placement and the reason-cell
   format are unspecified, so two developers will produce different bytes for the same ledger, and Task 1's
   "preserve byte-identical old report for zero refusals" gives no anchor for the non-zero case. Fix: state the
   exact block (position relative to `## Runs`, header/separator row, and the `Id | check: code: message` cell
   form) as the plan already does for the zero-refusal case.

5. **minor — Task 1 interface, `record_pf_attempt` "Caller owns the transaction".** Nothing in the interface or
   the step makes a missing caller transaction detectable: without `db.tx` each statement autocommits and the
   refusal row can be half-written (identity row present, `kind` still `executed`). The test can only prove
   rollback by raising inside a caller-owned `db.tx`. Fix: say explicitly whether the writer should refuse to
   run outside a transaction (`conn.in_transaction` check) or whether the caller contract is documentation only.

6. **minor — Task 1 interface, `messages` and "first full prefixed message".** For an authorization the
   parameter is unspecified, and "first full prefixed message" is ambiguous between "the first element" and
   "the first element carrying the `anjir: seat-run: pf: ` prefix". Recorded choices: `messages=[]` for an
   authorization, `messages[0][:200]` for a refusal.

7. **minor — Task 1 step 4, "Add `kind='executed'` restrictions to `guard_rules`".** `guard_rules` reads a
   slice/project's rows for first-pass, model-separation and Claude-verdict history. With the filter as written
   the mutation is killed, but the plan does not say whether a refusal may still satisfy the *non-executed*
   `no-first-pass` prerequisite's negative side (it does not today) nor whether `occupancy.context_pointers`
   (`:861-875`) must keep returning refusal logs — step 5 says it needs no change, but nothing asserts it. Fix:
   name the retained assertion (refusal log still listed as a `run-log` pointer) so Task 6 cannot silently drop
   refusal logs from context pointers.

8. **minor — plan citation drift for Task 1 anchors.** `db.py:378-386` is `:377-385` here, the report split
   `seat_runs.py:143-176` covers `_mins`/`_block`/`report_data` (`:142-173`), `occupancy.py:860-874` is
   `:861-875`, and `seat_recorder.py:160-219` is `:160-224`. None of these changes the work, but the plan's
   "RE-CHECK" note assumes anchors survive the merge; the pm should re-record them.

9. **minor — Task 1 step 1 vs the plan's `PRE_PF` intent, `tests/test_seat_actor.py`.** The plan says the
   Task 1 change touches only `db.py`, `seat_runs.py`, `tests/test_pf_ledger.py` and `tests/test_seat_runs.py`,
   but adding columns to `db.SCHEMA` also silently changes other files' legacy-schema construction:
   `tests/test_seat_actor.py:45,219` strips `OLD_SEAT_RUNS` from `db.SCHEMA` and now produces a ledger that
   *still* has `kind`/`pf_json`/`containment` (`legacy-strip-probe.py`). It passes today
   (`f-seat-actor.log` → `Ran 6 tests … OK`) only because that fixture asserts the three SO columns are null,
   so it no longer tests a genuine pre-PF ledger. Fix: either accept it as harmless and say so, or add the
   same strip Task 1 applied in `tests/test_seat_runs.py` to `OLD_SEAT_RUNS` consumers in Task 1's file list.

10. **minor — plan-wide, "no class (a) modules".** The classification table is not affected by anything
    observed here (the selected verifier really does create Git-independent fixtures, but it commits no Git
    and spawns no process — `test_pf_ledger.py` is in-process with a real file-backed SQLite ledger). If the
    pm wants the classification to remain (b), the plan should say that an in-process-but-file-backed verifier
    is still (b); as written the reason given ("resolves real project identity and tests two served DBs")
    does not describe Task 1's actual test.

## Test count and suite result

- Measured count after Task 1: **821** unittest methods (818 before + 3 new), matching the plan's
  "Delta: +3, B+3 = 821 here".
- Full suite: `Ran 821 tests in 200.497s` — **OK**, exit 0
  (`/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null`, stdout and
  stderr to `.devrun/pf/dry/suite-split.stdout` / `.stderr`).
- Focused: F `test_pf_ledger.py` 3 OK; F `test_seat_runs.py` 12 OK; F `test_seat_actor.py` 6 OK;
  F `test_seat_runs_process.py` 12 OK; frozen-items check OK (15 items).

## Verdict

Task 1 is implementable and its tests are writable as described, and every focused gate, the 821-test suite
and the frozen check pass. Two findings are major rather than blocking: the every-connect write-lock stall
(finding 1) and the `db._col`-in-SQL contradiction for read-only legacy ledgers (finding 2). Both are
one-sentence plan fixes plus one extra assertion, not re-scoping; the remaining findings are minor.

OK
