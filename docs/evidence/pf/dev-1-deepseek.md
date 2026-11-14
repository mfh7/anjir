# DONE — PF Task 1 (development, from the dry-run-1 implementation)

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1 at `61b688a`. Answers applied in code:
`docs/evidence/pf/pr-1-pm-answers.md` (F1–F10 + plan review minor 1), which govern where they contradict the
plan text (`docs/evidence/pf/dr-1-option-b.md`). Tree: local branch `pf` of the writable root; base `3d747fb`.
No push, no other git action, no network, no installs. Every command and its output is under `.devrun/pf/dev/`
with a UTC timestamp in the file name; facts are under `.devrun/pf/facts/task-1/`.

## Commits (base `3d747fb`)

| sha | subject |
| --- | --- |
| `7a6db48` | `chore(pf): import dry-run-1 Task 1 implementation as starting point` |
| `8518b0d` | `fix(pf): skip the PF write lock when the ledger is PF-complete` |
| `b7c69a8` | `fix(pf): degrade the executed-only predicate only on a real legacy ledger` |
| `8621f41` | `fix(pf): require a caller-owned transaction in record_pf_attempt` |
| `c542747` | `test(pf): pin the refusal block bytes, message truncation and refusal log pointer` |
| `3f3b379` | `test(pf): strip the PF columns from the legacy seat-actor fixture` |
| `b5e3a4b` | `test(pf): kill the new-code mutants in db.py and seat_runs.py` |
| `52152ce` | `test(pf): pin the declared PF column types and the pf_metadata singleton` |

`.devrun-start/` and `BRIEF.md` are untracked and uncommitted, as required.

## Step 2 gate — full suite on the imported tree

`20261018T220255Z-suite-1.stdout` / `.stderr`:
`Ran 821 tests in 180.919s`, `OK`, exit 0 — the expected count.

## Per answer item

Each item was done with the failing test first where the imported code did not already satisfy it. "Red" is the
decisive failing output, "green" the passing run after the fix.

### F1 — no write-lock acquisition on connect when the ledger is PF-complete — **done**

Test: `test_pf_additive_migration_v2` subTests `PF-complete connect succeeds without waiting`,
`an incomplete ledger still needs the lock`, `the completion probe is exact and fails closed` (folded into the
migration method so the planned three-method delta and 821 count hold; recorded as ambiguity 1).

- Red (`20261018T221524Z-F1-red2.log`): with another connection holding `BEGIN IMMEDIATE`,
  `db.connect(path, timeout=0.5)` → `sqlite3.OperationalError: database is locked` raised from
  `ensure_pf_schema` → `tx` → `BEGIN IMMEDIATE`. Also `AssertionError: OperationalError not raised` for the
  incomplete-ledger leg.
- Fix: `db._pf_complete(conn)` probes `PRAGMA table_info(seat_runs)` for all five PF names and `sqlite_master`
  for `pf_metadata`; `ensure_pf_schema` returns before `db.tx` when it holds, so only a missing stage opens the
  transaction. A probe error returns `False` (migrate the slow way, stage reports its own error).
- Green (`20261018T222613Z-F1-probe-green.log`): `Ran 3 tests ... OK`, and the connect returns in <0.4 s while
  the writer's lock is held. The pinned boundary is exact-set `<=` (extra columns still complete, a missing PF
  column or missing `pf_metadata` not complete) and a raising probe is not "complete".

### F2 — `kind='executed'` predicate only when `PRAGMA table_info(seat_runs)` shows `kind` — **done**

Test: `test_pf_refusals_do_not_count_as_execution` subTests `pre-PF read-only ledger keeps its readers` and
`read error in the kind probe fails closed`.

- The imported code already carried the `_has_kind` mechanism, but nothing pinned it and the probe swallowed
  every `sqlite3.Error` into "no kind", which would count PF refusals as execution on a locked ledger.
- Red (`20261018T221910Z-F2-red4.log`): `AssertionError: OperationalError not raised` — a probe error was
  silently treated as a legacy ledger.
- Mechanism check (`20261018T224556Z-F2-unconditional-mutation2.log`): replacing `_executed` with the literal
  unconditional predicate gives `sqlite3.OperationalError: no such column: kind` on the pre-PF read-only fixture,
  i.e. exactly the failure the answer describes, and the pinned case fails.
- Fix: `_has_kind` propagates the probe error; the predicate is applied only when the column exists.
- Green (`20261018T221920Z-F2-green.log`): `Ran 3 tests ... OK`; on a genuine pre-PF read-only ledger
  (`harness_ref` still the last column) `open_run_counts`, `stale_open_runs`, `guard_rules`,
  `pf_basis_reasons` and `report_text`/`report_data` all work and old rows are normalised to `executed`.

### F3 — the mutation schedule covers the four other PF columns, not five — **done (recorded)**

The answers change the schedule text ("four other PF columns"), not the code. The schedule executed in F10 is
`kind`'s default plus each of `pf_json`, `containment`, `containment_checked_at`, `containment_detail` in turn
(D1–D6 in `manual-ddl-mutations4.log`), i.e. five PF column declarations mutated, which is the correct count for
five added columns. The dry-run arithmetic error is not reproduced. Recorded in
`.devrun/pf/plan-ambiguities.md` item 4 context.

### F4 — exact `Refusals: N` block and `## PF refusals` table bytes — **done**

Test: `test_pf_refusals_do_not_count_as_execution` subTests `execution totals and report` and `refusal only`.

- Red (`20261018T222052Z-F4-red.log`): `AssertionError: ... '\n\nRefusals: 1\n\n## PF refusals\n\n| Id |
  Failed checks/reasons |\n| --- | --- |\n' not found` and `AssertionError: 1 != 0` (a refusal row appearing inside
  the Runs section).
- Green (`20261018T222100Z-F4-red2.log`): `Ran 3 tests ... OK`. The pinned bytes are: one blank line after the
  last Runs-table line, `Refusals: N`, blank line, `## PF refusals`, blank line,
  `| Id | Failed checks/reasons |`, `| --- | --- |`, then one row per refusal as
  `| <id> | <check-id>: <code>: <message> |` in `data["refusals"]` order, with the Runs table carrying no
  refusal row and the zero-refusal report byte-identical.

### F5 — `record_pf_attempt` refuses outside a transaction — **done**

Test: `test_pf_refusals_do_not_count_as_execution` subTest `refuses outside a caller transaction`.

- Red (`20261018T222005Z-F5-red.log`): `AssertionError: RuntimeError not raised`.
- Fix: `if not conn.in_transaction: raise RuntimeError("record_pf_attempt must run inside a caller-owned
  transaction")` before any write; the writer never opens a transaction of its own.
- Green (`20261018T222015Z-F5-green.log`): `Ran 3 tests ... OK`; the ledger keeps no row for either the refused
  or the authorized call and `conn.in_transaction` stays false afterwards. The exact message is pinned.

### F6 — `messages=[]` for an authorization; first element for a refusal; truncation only as the spec fixes it — **done**

Test: subTests `authorization row shape` and `refusal message selection and truncation`.

- Green (`20261018T222116Z-F6-red.log`, recorded as a pin because the imported code already implemented the
  chosen semantics): `Ran 3 tests ... OK`. Pinned: an authorization stores `verdict_line = NULL` and the payload
  it was given; a refusal stores `messages[0][:200]` (exactly 200 characters, prefix kept, no prefix
  stripping, no other element consulted); `messages=[]` still writes `kind='refusal'`, `verdict='blocked'`,
  `exit_code=2` with a null `verdict_line`; `refused=True, ended_at=None` raises `ValueError` with the exact
  message.

### F7 — retained assertion that a refusal log stays a `run-log` context pointer — **done**

Test: subTest `refusal log stays a context pointer`.

- Red (`20261018T222124Z-F7-red.log`): the first draft asserted no `harness-ref` pointer and failed, showing the
  identity does carry `harness_ref`; the retained property is the log pointer plus null containment.
- Green (`20261018T222131Z-F7-green.log`): `Ran 3 tests ... OK`. `occupancy.context_pointers` lists
  `{'kind': 'run-log', 'id': <refusal>, 'seat_address': 'developer@proj', 'ref': '/w/new.log'}`, and the refusal
  row's `containment`, `containment_checked_at`, `containment_detail` are all null. Task 6 cannot silently drop
  refusal logs without failing this.

### F8 — re-record the anchors from this tree — **done**

`../facts/task-1/anchors.txt` (`.devrun/pf/facts/task-1/anchors.txt`) re-records, at `3f3b379`:
`db.py` `_apply_schema:299`, `_stage_so_schema:315`, `_readonly_guard:340`, `_pf_complete:349`,
`ensure_pf_schema:365`, `connect:384`, `tx:426`, `_col:441`; `seat_runs.py` `_has_kind:34`, `_executed:44`,
`guard_rules:49`, `open_run_counts:90`, `stale_open_runs:100`, `_start:122`, `start:131`, `finish:138`,
`record_pf_attempt:144`, `pf_basis_reasons:174`, `_mins:211`, `_block:215`, `_reason_text:224`, `_cell_text:241`,
`report_data:246`, `_cells:273`, `report_text:289`; `occupancy.py` `context_pointers:861`,
`seat_run_counts:899`, `stale_open_run_findings:904`; `seat_recorder.py` `run_seat:61`, `guard_rules` call `:125`,
`_start` call `:127`, `finish` call `:203`; `cli/main.py` `timeout=1` connect `:89`, read-only connect `:626`,
`report_text` `:640`. Caller reach from a read-only connection is unchanged (`cli/main.py:626`).

### F9 — `tests/test_seat_actor.py` strips the PF columns too — **done**

Test: `tests/test_seat_actor.py::test_r03_run_columns`, new assertion on the fixture before the connect.

- Red (`20261018T222216Z-F9-red3.log`, with the fix reverted and the new assertion kept):
  `AssertionError: 'kind' unexpectedly found in ['id', ..., 'harness_ref', 'kind', 'pf_json', 'containment',
  'containment_checked_at', 'containment_detail'] : kind still in the legacy fixture; the strip is stale`.
- Fix: `OLD_SEAT_RUNS` now strips the SO seat-run block **and** the five PF columns, so the fixture is a genuine
  pre-PF ledger again; the test also asserts the connect then adds all five PF columns, leaves the old row's
  PF fields null and its `kind` `executed`.
- Green (`20261018T222222Z-F9-green.log`): `Ran 6 tests ... OK`.

### F10 — `db.py` and `seat_runs.py` are class (a); mutmut on Task 1's new code — **done**

Scratch copies under `$TMPDIR`-adjacent `.devrun/pf/mutmut/{db,seat_runs}/` (each a `git archive HEAD` extract
plus the `[tool.mutmut]` stanza; never in the product `pyproject.toml`). Command:
`uvx --offline --python 3.12 --with pytest mutmut==3.8.0 run`. `tests_dir` = `tests/test_pf_ledger.py` for
`db.py`; `tests/test_pf_ledger.py` + `tests/test_seat_runs.py` for `seat_runs.py` (both are in-process
verifiers of that module; recorded as ambiguity 2). `also_copy = ["anjir.py", "anjirlib", "testdata"]` is
needed for the in-process test to import the package under `mutants/` (ambiguity 3).

| Module | Mutants | `no tests` | Survived | New-code survivors | Disposition |
| --- | --- | --- | --- | --- | --- |
| `anjirlib/core/db.py` | 588 | 265 | 145 | 5 | all 5 equivalent: SQL keyword/identifier case flips (`PRAGMA`/`pragma`, `table_info`/`TABLE_INFO`, `seat_runs`/`SEAT_RUNS`, `sqlite_master` case) — SQLite is case-insensitive (probe `20261018T222710Z-probe-sql-case.log` returns identical column lists for four spellings). The other 140 are pre-existing code outside Task 1. |
| `anjirlib/core/seat_runs.py` | 613 | 4 | 70 | 27 | 23 equivalent SQL case flips (`_executed`, `guard_rules`, `open_run_counts`, `stale_open_runs`, `record_pf_attempt` UPDATEs, `pf_basis_reasons` queries); 1 equivalent `ensure_ascii=False` → `None` (`json` treats both as falsy); 1 equivalent `row['id']` → `row['ID']` (`sqlite3.Row` keys are case-insensitive, probed). 43 survivors are pre-existing code. |

Full table with each mutant id, its `show` diff and the reachability argument:
`.devrun/pf/facts/task-1/mutmut/DISPOSITIONS.md`. Raw results:
`.devrun/pf/facts/task-1/mutmut/db-results.txt`, `seat_runs-results.txt`, `seat_runs-classify.json`.

New-code mutants **killed** by strengthening the tests in this run (`b5e3a4b`): the completion-probe boundary
(`<=` vs `<`, `False` vs `True` on error), identity/override/payload passthrough into `_start`, the transaction
refusal message, `_reason_text` rendering (empty payload, non-dict entries, `inactive`, multiple reasons,
separator, `unreadable pf_json`), control-character escaping in the refusal table, and the legacy executed
normalisation in `report_data`. Because mutmut cannot mutate string constants, the PF DDL is mutated by hand —
`manual-ddl-mutations4.log`, six mutations (drop `kind`, wrong `kind` default, wrong `containment_detail` type,
`pf_metadata` without `CHECK(singleton=1)`, skipped `ALTER` loop, `pf_metadata` not created), **all six killed**
by `test_pf_additive_migration_v2` and `test_s16_connect_adds_table`.

## Plan review minor 1 — **done**

`test_pf_refusals_do_not_count_as_execution` subTest `open and stale counts` now first asserts the property that
makes the executed filters defense-in-depth — a row written by `record_pf_attempt` is always ended — and only
then seeds the pathological open refusal rows the filter exists for (`20261018T222246Z-minor1-check.log`,
`Ran 3 tests ... OK`).

## Full suite and test count

- Imported tree: `Ran 821 tests in 180.919s`, `OK` (`20261018T220255Z-suite-1.*`).
- Final tree, after every fix: `Ran 821 tests in 206.656s`, `OK`, exit 0
  (`20261018T224106Z-suite-final2.stdout` / `.stderr`, stdout and stderr in separate files). Count confirmed
  independently by loading discovery: 821 methods.
- `tests/test_pf_ledger.py` has exactly three methods and 29 subTest blocks; `tests/test_seat_runs.py` keeps its
  12 methods and its report semantics; `tests/test_seat_actor.py` keeps its 6 methods.
- Frozen items: `OK: 15 frozen items byte-identical to e0129c1` (`20261018T223919Z-frozen-check.log`).

## Anything wrong found in the imported diff (read in full before changing it)

1. **`db.ensure_pf_schema` write-locked every writable connect.** The stage opened `db.tx` (`BEGIN IMMEDIATE`)
   unconditionally, so a plain connect on an already-migrated ledger waited for any other writer and then failed
   (F1). This was the imported code's most serious defect: `cli/main.py:89` uses `timeout=1`, so hook paths spent
   their whole budget and failed where they used to succeed.
2. **`_has_kind` swallowed every `sqlite3.Error` and answered "no kind".** On a locked or malformed ledger that
   silently drops the executed-only predicate, so PF refusals would count as execution — the opposite of the
   spec's requirement, and reachable whenever the probe races a writer (F2).
3. **`record_pf_attempt` had no transaction precondition.** The interface says the caller owns the transaction,
   but nothing enforced it; without one each statement autocommits and a half-written refusal row is possible
   (F5).
4. **`tests/test_seat_actor.py`'s legacy fixture was no longer pre-PF.** Adding the PF columns to `db.SCHEMA`
   silently left `kind`/`pf_json`/`containment*` in that fixture's construction, so it stopped testing a real
   old ledger while still passing (F9).
5. **The imported tests under-pinned the new code.** The refusal block bytes, the message/truncation rules, the
   probe boundary, the reason-cell rendering and the DDL types were all unasserted, which is why 27 new-code
   mutants survived the first mutmut run. Fixed by the test-only commits above, not by changing behaviour.
6. **Cosmetic/consistency, no behaviour change:** `report_data` normalises a legacy row's `kind` with
   `or "executed"`, which also rewrites an explicit empty string; harmless because `kind` is `NOT NULL DEFAULT
   'executed'` and no writer stores `''`. Left as is (now pinned).
7. The plan's citation anchors had drifted (F8); the dry run had already recorded this and the re-recorded values
   are in `.devrun/pf/facts/task-1/anchors.txt`.

Nothing in the imported diff contradicts the spec's R3/R6/AC3/AC9 requirements beyond the above; the three
behavioural defects (1–3) and the fixture defect (4) are fixed, and the evidence gaps (5) are closed.

## Scope

Stopped at Task 1's last step. Task 2 was not started. No plan, spec, decision, capacity, packaging, process or
Pi-extension file was touched; the only changed files are `anjirlib/core/db.py`, `anjirlib/core/seat_runs.py`,
`tests/test_pf_ledger.py` (new), `tests/test_seat_runs.py`, `tests/test_seat_actor.py`.

OK
