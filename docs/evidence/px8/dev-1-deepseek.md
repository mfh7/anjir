# PX8 Task 1 — developer seat report

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 1 ("Add the ledger without changing
historical seats"). Start: the dry-run-5 implementation (`.devrun-start/modified.diff` + `new/tests/
test_seat_reports.py`) applied on `px8` at `ba9b90c`, not from zero. Answers applied:
`docs/evidence/px8/dr-5-pm-answers.md` (F1–F9 + plan-review minors 1–2); where they contradict the plan
text, the answers govern. Source dry-run evidence: `docs/evidence/px8/dr-5-deepseek.md`.

Environment (measured, not extrapolated): brief interpreter `/Users/user/.anjir/venv/bin/python`
**3.12.14**; `python3` on PATH **3.15.0**; `TMPDIR=/private/tmp/…/scratchpad/dev-px8-1-tmp`, outside
every git tree. Evidence: `.devrun/px8/dev/` — one `<UTC ts>-<label>.{cmd,out,err,rc}` quadruple per
command (`.devrun/px8/dev/run.sh`); manual mutations under `.devrun/px8/facts/task-1/mutations/`;
mutmut scratch copies under `$TMPDIR/mutmut/task-1/{db,seat_runs}/`.

---

## 1. Commits

| sha | subject |
| --- | --- |
| `cd4ce32` | `chore(px8): import dry-run-5 Task 1 implementation as starting point` |
| `e110e9a` | `test(px8): assert the holder observes the second connector's begin-entry on a full historical v2 ledger` |
| `3a937f5` | `test(px8): seed the roster refusal row with the seat address so the open-count filter is observable` |
| `2e618e3` | `test(px8): pin the historical v2 fixture, the named _executed helper and the roster anchors` |

`cd4ce32` carries only the code/test files of `.devrun-start/modified.diff` plus
`.devrun-start/new/tests/test_seat_reports.py` → `tests/test_seat_reports.py`. `.devrun-start/` and
`BRIEF.md` were never staged (`.devrun/` is in `.gitignore`; `DONE.md` is written after the last commit).
No push, no other remote action.

## 2. Suite run at the imported start (step 2)

`.devrun/px8/dev/20261018T220251Z-04-full-suite.{out,err,rc}`, stdout and stderr separate:

    $ /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null
    Ran 820 tests in 190.423s
    OK          (exit 0)

Matches the expected `Ran 820`, `OK`.

## 3. Reading the imported diff — what is wrong in it

I read the whole 382-line diff (db.py, seat_runs.py, occupancy.py, the two extended test files and the
new `tests/test_seat_reports.py`) before changing anything. Green tests do not prove it right; these are
the defects and gaps I found, and what I did about each.

| # | Defect found in the imported implementation | Effect | Disposition |
| --- | --- | --- | --- |
| D1 | **The concurrency fixture is not a full historical v2 ledger.** `old_ledger()` created only the 18-column `seat_runs` table; `db.connect` runs `PROJECTS_SCHEMA` (a real `CREATE TABLE`) *before* its `BEGIN IMMEDIATE`, so with no `projects` table the second connector blocks inside that statement, never reaches its instrumented `begin-entry`, and the holder's bounded wait silently expires. Nothing asserted the wait, so the subtest was green while the release rule it exists for was inert. | dr-5 F1 exactly, unfixed in the imported code | Fixed (commit `e110e9a`): `OLD_PROJECTS_DDL`/`OLD_SESSIONS_DDL` added to the fixture, `assert_pre_px8` asserts all three tables, and the holder's bounded wait is asserted (`holder_wait_fired`). Measured before: 0/10 green. After: 10/10 green. |
| D2 | **No mutation pinned the release rule.** No M1 edit reverted "second connector released only by the holder-locked event", so a regression to a pre-BEGIN barrier would have been caught only probabilistically. | dr-5 F2 | Fixed: added the `F2-release-from-own-begin-entry` edit; 10 runs, **10 kills**, all by the named assertion. |
| D3 | **The roster refusal seed was vacuous.** `_roster_open_counts` seeded `r-roster-ref` with `address=None`; `open_run_counts` filters `seat_address IS NOT NULL` and then keys on `f"{name}@{project_id}"`, so a NULL-address refusal can *never* inflate `dev@<project>`. The subtest therefore could not see the `kind` filter it was written for. | Not named by dr-5 (found on this read) | Fixed (commit `3a937f5`): the refusal now carries `dev@<project>`. Proven by mutation: `M3a-open-run-counts-no-predicate` **survives** the whole subtest with the old seed and is **killed** (`{'dev': 2, 'qa': 0} != {'dev': 1, 'qa': 0}`) with the new one. |
| D4 | **The named fallback helper `_executed` had no direct assertion.** Step 2 names it and §2.3's caller search depends on that name, but only the four readers exercised it indirectly; renaming/inlining it was not caught by name. | dr-5 F6 | Fixed (commit `2e618e3`): `executed-helper` subtest pins `callable(seat_runs._executed)`, `_executed(conn)` / `_executed(conn, 'seat_runs')` and the kind-absent `'1'` on a real kind-less connection. Renaming it away now fails with `AssertionError: False is not true : seat_runs._executed must exist as the named fallback helper`. |
| D5 | The plan cited `roster.py:146-152` for the sibling-roster *declaration*; those lines are `_served_db_filename`. The declaration grammar is `roster_path()` (22-23) and `_load_configuration` (61-128); 193/202 are the wall-clock call and the `runs` value. | dr-5 F4 | Documented at the subtest (commit `2e618e3`); no code change needed — the seed at `time.time()-30` was already right. |
| D6 | `db.py:288-301` (`_apply_schema`) is listed in `Files:` as `(schema/migrations)` although Task 1 does not modify it. | dr-5 F3 | Verified read-only: `git diff ba9b90c -- anjirlib/core/db.py` touches only SCHEMA (100-115), MIGRATIONS (133-142) and `connect` (390-401). No change made. |
| D7 | The M1a "replace its SQL" edits raise inside `connect`, so those two runs contain no `AssertionError` at all. | dr-5 F5 | Recorded as kills by the raised substitute error (`TypeError: execute() argument 1 must be str, not None`; `sqlite3.OperationalError: near "XXROLLBACKXX": syntax error`), per the answer. |
| D8 | The plan's quoted mutmut counts are dry-run-3/4 numbers and do not reproduce. | dr-5 F7 | Re-measured on the final Task 1 code (§6); plan numbers not used as targets. |
| D9 | §2.3's `site removed` row needs a `show` diff that lives only in gitignored `.devrun/px8/facts/plan-5/evidence.txt`. | dr-5 F8 | Not needed here: on this code there is **no** `site removed` row — every `_has_kind`/`_executed` mutant exists and is killed (see §6.3). The `site removed` row from dr-5 was the old `x__has_kind__mutmut_10`, whose body no longer exists. |
| D10 | §2.3 does not say whether an edit is killed when *any* named assertion fails or only the first failure is an assertion. | dr-5 F9 | Read as "any" per the answer; recorded per edit as `named_assertion_lines` in `SUMMARY-final.jsonl`. |

Two further observations that are **not** defects (recorded so they are not re-derived):

* `_has_kind` on a table that exists without `kind` returns `False` and `_executed` falls back to `'1'`;
  a locked database still raises (`database is locked`) — measured, `.devrun/px8/dev/*-07-probe1.out`.
* A no-op `db.connect` on a fully-migrated v2 file issues `BEGIN IMMEDIATE`/`COMMIT` but leaves the
  database bytes unchanged and `total_changes == 0` (same probe). So the new branch does not rewrite a
  current ledger.
* A refusal-only slice renders `rc=1 "slice s: no seat runs"`, never a metrics success, and
  `report_data(conn, '')` returns empty rows/groups without a `PHASES.index` failure (same probe).

## 4. The pm answers, item by item

| Item | State | Test / decisive output |
| --- | --- | --- |
| **F1** full historical v2 fixture with `projects` and `sessions`, `assert holder_wait_fired` | **done** | `tests/test_seat_reports.py::LedgerTest::test_ledger_migration` → `_concurrent_first_connect`. Red before the fix: `AssertionError: False is not true : holder never observed the second connector's begin-entry: [('holder','read-version'),…,('holder','commit'),…,('second','begin-entry'),…]` — **0/10** runs green on the literal fixture (`.devrun/px8/dev/f1/run-1..10.out`, `SUMMARY.txt`). Green after: **10/10** (`.devrun/px8/dev/f1/green-1..10.out`, `SUMMARY-green.txt`). `assert_pre_px8` additionally asserts `projects` and `sessions` exist, so a revert to the bare fixture fails with `AssertionError: 'projects' not found in {'seat_runs'} : the fixture must be a full historical v2 ledger (no bare seat_runs)` (3/3 runs, `.devrun/px8/facts/task-1/mutations/out/F1-revert-to-bare-fixture-*.mut.err`). |
| **F2** M1 edit "release the second connector from its own begin-entry", named assertion "holder never observed the second connector's begin-entry", 10 runs / 10 kills | **done** | Edit `F2-release-from-own-begin-entry` (second connector no longer waits on the holder-locked event and no longer signals its own begin-entry). 10/10 runs killed, every one by the named assertion: `AssertionError: False is not true : holder never observed the second connector's begin-entry` (10 distinct `.mut.err` files, `grep -c` = 1 each), all restores byte-identical, all reruns `OK` (`SUMMARY-final.jsonl`). The narrower variant `F2-drop-gate-keep-signal` survives **9/10** — recorded because it shows the *gate* alone is invisible to this fixture, i.e. the answer's edit is the one that is deterministic. |
| **F3** `db.py:288-301` (`_apply_schema`) read-only for Task 1 | **done** | No edit. Verified `git diff ba9b90c -- anjirlib/core/db.py` changes only SCHEMA/MIGRATIONS/`connect`; `_apply_schema` is byte-identical to `ba9b90c` (AST segment compare). |
| **F4** declaration grammar is `roster.py:22-23,61-128`; `193,202` stay for the clock | **done** | Comment recorded at `_roster_open_counts` (commit `2e618e3`); the `time.time()-30` seed is unchanged. The case still asserts `{'dev': 1, 'qa': 0}` via `seat_runs.open_run_counts`. |
| **F5** the two M1a "replace its SQL" edits are killed by the raised substitute error | **done** | `M1a-rollback-none` → `TypeError: execute() argument 1 must be str, not None`; `M1a-rollback-bad-sql` → `sqlite3.OperationalError: near "XXROLLBACKXX": syntax error`. Both `killed`, `named_assertion_lines = 0`, recorded as such. The other three M1a edits (omit ROLLBACK, swallow exception, omit close) do produce named assertions (2 each). |
| **F6** keep `seat_runs._executed` (named private helper) | **done** | Helper kept verbatim. New `executed-helper` subtest pins the name and both call forms. Mutation `F6-inline-executed-helper` (rename it away) is killed: `AssertionError: False is not true : seat_runs._executed must exist as the named fallback helper`. In mutmut, **all six** `x__executed__mutmut_1..6` are now **killed** (dr-5 had `mutmut_4` surviving). |
| **F7** mutmut counts re-measured on the final code | **done** | §6 below: db 578 mutants / 182 killed / 140 survived / 256 no-tests; seat_runs 821 / 764 / 53 / 4. |
| **F8** dr-4 §5/F8 prose is the retained evidence for the `site removed` row | **done** | No `site removed` row exists on this code (every mutant has a live body). The one row dr-5 called removed (`x__has_kind__mutmut_10`) has no body here because the `except sqlite3.OperationalError` handler is absent by design; recorded, not falsely killed. |
| **F9** an edit is killed when the run contains a named assertion for the property | **done** | Applied; per-edit `named_assertion_lines` recorded. The only two edits with none are the F5 pair, by their own disposition. |
| Plan-review minor 1 (carry-class caller search accepts `rg` exit 1; helpers named by role) | **done** | Caller search run (§6.4): `rg -n '_executed\(|_has_kind\(' anjirlib tests` exit 0, five production call sites named by role. |
| Plan-review minor 2 (line 60's count is superseded) | **done** | No plan text changed (not a developer write); the measured counts in §6 are the record. |

Additional fix beyond the answers: **D3** (the vacuous roster seed), committed separately at `3a937f5`.

## 5. Task 1 manual mutations (plan M1/M1a/M2a/M3a/M3d)

Procedure per §2.3: one independent edit at a time — save bytes → edit → run the named focused `U`
command → restore by file write (**never** `git checkout`) → rerun the identical command. Driver:
`.devrun/px8/dev/mutate.sh` + `.devrun/px8/dev/patch.py` (every edit asserts its anchor matches exactly
once, so a stale anchor fails loudly). Records:
`.devrun/px8/facts/task-1/mutations/{SUMMARY-final.jsonl,saved/,out/}`.

**45 independent edits, 45 killed, 0 survived; every restore byte-identical; every post-restore rerun
exit 0.** (Three earlier attempts of the same ids — one broken edit generator producing `SyntaxError`, one
wrong carrier — are retained in `SUMMARY-superseded.jsonl` and are *not* counted.)

| Edit | Command | mut rc | rerun rc | named assertion lines | result | restore equal |
| --- | --- | --- | --- | --- | --- | --- |
| `M1-omit-column-kind` (SCHEMA+MIGRATIONS, one edit) | `U test_seat_reports.py` | 1 | 0 | 18 | killed | yes |
| `M1-omit-column-sandbox_backend` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-write_list_hash` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-write_list_json` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-self_test` | `U test_seat_reports.py` | 1 | 0 | 14 | killed | yes |
| `M1-omit-column-self_test_detail` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-recorder_marker` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-recorder_peak_rate` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-pi_session_dir` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-run_area` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-refusal_reason` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-host_platform` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-runner_pid` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-leader_pid` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-process_group` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-omit-column-leader_started_at` | `U test_seat_reports.py` | 1 | 0 | 16 | killed | yes |
| `M1-remove-begin-immediate` | `U test_seat_reports.py` | 1 | 0 | 4 | killed | yes |
| `M1-remove-commit` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M1-version-read-outside-lock` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M1-apply-schema-before-begin` | `U test_seat_reports.py` | 1 | 0 | 4 | killed | yes |
| `M1-remove-v2-apply-schema` | `U test_seat_reports.py` | 1 | 0 | 6 | killed | yes |
| `M1-backfill-kind-seat` | `U test_seat_reports.py` | 1 | 0 | 4 | killed | yes |
| `M1-backfill-self-test-pass` | `U test_seat_reports.py` | 1 | 0 | 4 | killed | yes |
| `M1a-omit-rollback` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M1a-rollback-none` | `U test_seat_reports.py` | 1 | 0 | **0** (F5: substituted `TypeError`) | killed | yes |
| `M1a-rollback-bad-sql` | `U test_seat_reports.py` | 1 | 0 | **0** (F5: substituted syntax error) | killed | yes |
| `M1a-swallow-exception` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M1a-omit-close-on-failure` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M2a-remove-four-class-check` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M2a-remove-source-key-unique` | `U test_seat_reports.py` | 1 | 0 | 4 | killed | yes |
| `M3a-guard-rules-no-predicate` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M3a-report-data-no-predicate` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M3a-open-run-counts-no-predicate` | `U test_seat_reports.py` | 1 | 0 | 4 | killed | yes |
| `M3a-stale-open-runs-no-predicate` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M3a-predicate-drops-null-kind` | `U test_seat_reports.py` | 1 | 0 | 8 | killed | yes |
| `M3a-predicate-drops-alias` | `U test_seat_reports.py` | 1 | 0 | 4 | killed | yes |
| `M3a-group-before-filter` | `U test_seat_reports.py` | 1 | 0 | 2 | killed | yes |
| `M3a-guard-rules-no-kind-fallback` | `U test_seat_reports.py` | 1 | 0 | 5 | killed | yes |
| `M3a-open-run-counts-no-kind-fallback` | `U test_seat_reports.py` | 1 | 0 | 5 | killed | yes |
| `M3a-stale-open-runs-no-kind-fallback` | `U test_seat_reports.py` | 1 | 0 | 5 | killed | yes |
| `M3a-report-data-no-kind-fallback` | `U test_seat_reports.py` | 1 | 0 | 5 | killed | yes |
| `M3a-has-kind-true-without-table` | `U test_seat_reports.py` | 1 | 0 | 8 | killed | yes |
| `M3d-include-refusal-log` | `U test_occupancy.py` | 1 | 0 | 3 | killed | yes |
| `M3d-drop-legacy-pointers` | `U test_occupancy.py` | 1 | 0 | 5 | killed | yes |
| `M3d-drop-harness-ref` | `U test_occupancy.py` | 1 | 0 | 5 | killed | yes |

Decisive named failures (representative, verbatim from the `.mut.err` files):

* `M1-remove-commit` → `AssertionError: [] is not true : connector holder never executed COMMIT under the lock: [...]`
* `M1-remove-begin-immediate` → `AssertionError: [] is not true : holder never acquired the write lock: [...]`
* `M1-version-read-outside-lock` / `M1-apply-schema-before-begin` → `AssertionError: [] is not true : holder never re-read user_version under the lock: [...]`
* `M1-omit-column-kind` → `AssertionError: 33 != 34`
* `M3a-report-data-no-predicate` → `['r-ex-done','r-ex-legacy','r-ex-old','r-ex-seat','r-ref-kx','r-ref-kx-old'] != [4 executed rows]`
* `M3a-stale-open-runs-no-predicate` → `['r-ex-old','r-pm-old','r-ref-kx-old'] != ['r-ex-old']`
* `M3a-open-run-counts-no-predicate` → `{'dev@p': 2, 'qa@p': 1, 'ref@p': 1} != {'dev@p': 1, 'qa@p': 1}`
* `M3a-guard-rules-no-kind-fallback` → `guard_rules on a kind-less read-only ledger raised OperationalError: no such column: kind`
* `M3d-include-refusal-log` → `'r-px8-refusal' unexpectedly found in ['r-ctx', …]`
* `M2a-remove-four-class-check` / `-source-key-unique` → `AssertionError: IntegrityError not raised`

## 6. Class-(a) mutmut (plan's exact inline blocks, scratch copies under TMPDIR)

Scratch copies: `$TMPDIR/mutmut/task-1/{db,seat_runs}/` (source minus `.git`, `.devrun`,
`.devrun-start`, `mutants`, `__pycache__`, `testdata`), each with the plan's exact four-line
`[tool.mutmut]` block appended to its `pyproject.toml` and `mutants/` inside the copy. Commands (both
`exit 0`): `uvx --offline --python 3.12 --with pytest mutmut==3.8.0 run`, then `… results`.
`--offline` proves the resolution came from the local cache — no network.

### 6.1 Result on the final Task 1 code (F7: re-measured, not a plan target)

| Module | mutants | killed | survived | no tests |
| --- | --- | --- | --- | --- |
| `anjirlib/core/db.py` | **578** | 182 | **140** | 256 |
| `anjirlib/core/seat_runs.py` | **821** | 764 | **53** | 4 |

`tests_dir = ["tests/test_seat_runs.py", "tests/test_seat_reports.py"]` for both, per the plan.

### 6.2 Survivor dispositions

Adjudicated with two mechanical checks, not by eye: (a) is the mutation a case-only SQL keyword or
identifier change? (b) does the mutated statement sit on a line the PX8 diff *added*, or in a function
whose body the diff changes (AST segment compare against `ba9b90c`)? Records:
`survivors-adjudicated.json`, `survivors-adjudicated-db.json`, `survivor-bodies-vs-base.json`.

| Disposition | db | seat_runs |
| --- | --- | --- |
| `equivalent: SQL keyword/identifier case only` | 53 | 46 |
| `pre-existing carry-over: statement on a line PX8 did not change` | 87 | — |
| `pre-existing carry-over: function body unchanged by PX8` | — | 7 |
| `NEW-CODE carry: unreachable from every production caller` | **0** | **0** |

**No new-code survivor remains.** In particular:

* The two dr-4 rollback mutants `db.x_connect__mutmut_81/82` (`ROLLBACK` → `None` / `'XXROLLBACKXX'`) are
  **killed** by the `connect-lock-rollback` subtest (F8's first half).
* All `seat_runs.x__has_kind__mutmut_*` and `x__executed__mutmut_1..6` are **killed**; `x__executed__mutmut_4`
  (the alias→`None` carry dr-5 allowed) is killed by the new `executed-helper` pin (F6).
* No `site removed` row is needed (F8's second half): every historical mutant id in this area has a live
  body on this code.

The 7 seat_runs pre-existing carries are `x_start__mutmut_13/14/15/27/28/29` (actor/address/harness_ref
argument positions — the base body is unchanged and `tests/test_actor.py`, not this `tests_dir`, covers
them) and `x_union_minutes__mutmut_6` (`>` → `>=` on adjacent intervals, base body unchanged).

### 6.3 Caller search for the carry class (plan-review minor 1)

    $ rg -n '_executed\(|_has_kind\(' anjirlib tests < /dev/null
    anjirlib/core/occupancy.py:864:    executed = seat_runs._executed(conn, 'seat_runs')
    anjirlib/core/seat_runs.py:50:    return executed_predicate(alias) if _has_kind(conn) else '1'
    anjirlib/core/seat_runs.py:55,98,108,180: … + _executed(conn) + …

exit 0. Five production call sites, four without an alias and one with the literal `'seat_runs'`; no
production caller can pass a distinguishing value, so the carry class would be legitimate — it is simply
not needed, because those mutants are now killed.

## 7. Focused commands and final gates

| Command | Result | Evidence |
| --- | --- | --- |
| `U test_seat_reports.py` | `Ran 2 tests`, `OK` | `…-20-U-test_seat_reports.py.*` |
| `U test_seat_runs.py` | `Ran 12 tests`, `OK` | `…-20-U-test_seat_runs.py.*` |
| `U test_occupancy.py` | `Ran 36 tests`, `OK` | `…-20-U-test_occupancy.py.*` |
| `S` (full suite) | **`Ran 820 tests in 183.614s`, `OK`, exit 0** | `…-40-FINAL-suite.{out,err,rc}` |
| frozen items | `OK: 15 frozen items byte-identical to e0129c1`, exit 0 | `…-41-FINAL-frozen.*` |

`820 = 818 + 2`, exactly the plan's cumulative figure. `tests/test_seat_reports.py` is the only new file
and contains exactly the two discovered methods (`test_ledger_migration`, `test_kind_filtering`); no method
was added to or removed from `tests/test_seat_runs.py` (12) or `tests/test_occupancy.py` (36).
`git status --porcelain -- testdata docs` is empty (no snapshot or fixture edit).

Final file hashes (`shasum -a 256`):

    db.py                  0c41504e3ba59361f0aef144b7dcf7a21ce19ee93eea3d26f61881b3f45b0c6a
    seat_runs.py           bb68ae728da41e6023d38e82a9b8f6647556fc0d60061333d2cb5d7d20677ed3
    occupancy.py           408c67104483e78a5486b449b4283d3171ef257e58ccc79e869a54f8d2a06aa1
    test_seat_reports.py   7c18079c1cc62befa8022a2e111b9b4fb997720ab5846c893001b7ad22d15d77
    test_seat_runs.py      b1092335d45c63e168b0cbb6711bf9e731385ab3056b8209c385bf7c128712d9
    test_occupancy.py      af0467bdd4a418f4b779b6d519009e2a5cfa86976dc4199291195261553920c0

`db.py`, `seat_runs.py` and `occupancy.py` are byte-identical to the imported dry-run-5 product code
(`git diff --stat cd4ce32 HEAD -- anjirlib/` is empty — no product change was needed; every answer item was
a test/evidence fix). `tests/test_seat_reports.py` changed in three commits (`+57/−4` lines overall).

## 8. Mistakes I made in this run

* I wrote one stray file to `/private/tmp/x` (`cp anjirlib/core/db.py /tmp/x`) while checking the
  per-column edit generator — against the brief's "never write to `/tmp` or `/private/tmp` directly".
  `ls -la` put it at `Oct 19 05:38` local = **`2026-10-18T22:38Z`**; I moved it to
  `~/.Trash/px8-dev-stray-x-<UTC ts>` in the same minute (never `rm`), and `/private/tmp/x` no longer
  exists (`ls` → `No such file or directory`). The exact Trash basename could not be re-read afterwards:
  `ls ~/.Trash` returns `Operation not permitted` (macOS TCC on this shell), so the name is recorded from
  the `mv` command, not from a later listing. No other file outside the writable root and `TMPDIR` was
  written.
* My first per-column mutation generator produced invalid Python for 7 of the 16 columns, so those 7
  "kills" were `ImportError: … SyntaxError`, not real kills. I caught it by reading the `.mut.err` files
  rather than trusting the `killed` label, discarded the whole round into
  `SUMMARY-invalid-syntaxerror-round.jsonl`, fixed the generator to edit the declaration list instead of a
  regex over raw text, and re-ran all 16. The table in §5 is the corrected round only.
* Two M3a/M3d edits were first run against the wrong carrier (`test_seat_runs.py` for the open/stale
  readers, and a no-op `startswith("(")` edit for the legacy-pointer case). Both survived, I diagnosed
  them, and re-ran against `test_seat_reports.py` / a real edit. They are in `SUMMARY-superseded.jsonl`.

## 9. Verdict

Task 1 done: the dry-run-5 implementation imported and committed, the full suite `Ran 820` / `OK` at the
imported start and again at the final tree, every answer item F1–F9 and both plan-review minors applied
with a failing test shown first where the answer required one, F2's edit 10/10 deterministic kills, 45/45
manual edits killed with byte-identical restores, class-(a) mutmut re-measured with 0 new-code survivors,
frozen items unchanged, and Task 2 not started.

OK
