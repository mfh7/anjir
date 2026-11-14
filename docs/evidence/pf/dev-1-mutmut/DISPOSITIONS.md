# F10 mutmut dispositions (Task 1, class (a): `anjirlib/core/db.py`, `anjirlib/core/seat_runs.py`)

Command (scratch copies under TMPDIR, `[tool.mutmut]` per module, `also_copy` so the in-process test can import
the package): `uvx --offline --python 3.12 --with pytest mutmut==3.8.0 run`.

## db.py — 588 mutants, 265 `no tests` (functions no Task 1 test touches), 145 survived, rest killed

All 145 survivors are pre-existing code except five in the new stage; those five are dispositions below.
New-code survivors, each with `show`:

| Mutant | Mutation | Disposition |
| --- | --- | --- |
| `x__pf_complete__mutmut_5` | `'PRAGMA table_info(seat_runs)'` -> `'pragma table_info(seat_runs)'` | equivalent: SQLite keywords and identifiers are case-insensitive (probe: `probe-sql-case.log` returns the same column list for four spellings) |
| `x__pf_complete__mutmut_6` | `'PRAGMA table_info(seat_runs)'` -> `'PRAGMA TABLE_INFO(SEAT_RUNS)'` | equivalent, same reason |
| `x__pf_complete__mutmut_12` | `sqlite_master` query lower-cased | equivalent, same reason |
| `x_ensure_pf_schema__mutmut_7` | `'PRAGMA table_info(seat_runs)'` -> lower case | equivalent, same reason |
| `x_ensure_pf_schema__mutmut_8` | -> `'PRAGMA TABLE_INFO(SEAT_RUNS)'` | equivalent, same reason |

`x__pf_complete__mutmut_8` (`<=` -> `<`), `x__pf_complete__mutmut_15` (`return False` -> `True` on a probe
error) and `x_ensure_pf_schema__mutmut_*` on the `if name not in columns` branch were **killed** by
`test_pf_additive_migration_v2` subTests `the completion probe is exact and fails closed`.

The SQL text itself (PF column types/defaults, `pf_metadata` shape and CHECK) is unreachable by mutmut, so it is
mutated by hand: `manual-ddl-mutations4.log`, six mutations D1-D6, all killed by
`test_pf_additive_migration_v2` (`declared PF column types and the singleton constraint`, `rollback on failure`,
`v0/v1/v2`) and `test_s16_connect_adds_table`.

## seat_runs.py — 613 mutants, 4 `no tests`, 70 survived, rest killed

Of the 70 survivors, 43 are in pre-existing code (`guard_rules` message text and row-key spellings,
`open_run_counts`/`stale_open_runs` SQL spelling, `_start`/`start`/`finish` argument defaults,
`union_minutes`, `report_data`'s legacy `no such table` string) and are out of Task 1's new code: the pre-existing
verifier for those is `tests/test_seat_runs.py` (12 methods, unchanged semantics) plus the frozen SO tests, and
the plan's Task 1 mutation scope is the new code only. 27 survivors are in new code:

| Mutant(s) | Mutation | Disposition |
| --- | --- | --- |
| `x__executed__mutmut_4`, `x_guard_rules__mutmut_10/11/14/15`, `x_open_run_counts__mutmut_16/17`, `x_stale_open_runs__mutmut_12/13/16/17` | SQL keyword/identifier case flips in the predicate and in the surrounding SELECT/ORDER BY/GROUP BY | equivalent: SQLite is case-insensitive for keywords and identifiers (`probe-sql-case.log`) |
| `x_record_pf_attempt__mutmut_89/92/93/99` | UPDATE statement keyword/identifier case flips | equivalent, same reason |
| `x_pf_basis_reasons__mutmut_12/13/15/16/19/20/37/38/40/41` | SQL keyword/identifier case flips in the basis queries | equivalent, same reason |
| `x_record_pf_attempt__mutmut_73` | `ensure_ascii=False` -> `None` | equivalent: `json.dumps` treats `None` and `False` the same (`None` is falsy, `ensure_ascii` is used in a boolean test) |
| `x_pf_basis_reasons__mutmut_29` | `row['id']` -> `row['ID']` in the conflict message | equivalent: `sqlite3.Row` keys are case-insensitive (probe: `row["ID"]` returns the same value as `row["id"]`) |

Every other new-code mutant in `seat_runs.py` is killed by `tests/test_pf_ledger.py` (3 methods, 40+ subTests)
plus `tests/test_seat_runs.py` (12 methods) as `seat_runs-results.txt` records.

## Reachability argument for the carried equivalents

The carried mutants are only spelling changes inside SQL text and one falsy-vs-`None` keyword argument. Each one
leaves the executed statement or the serialized payload byte-identical from SQLite's and `json`'s point of view,
which the two probes under `.devrun/pf/dev/` demonstrate on this interpreter and SQLite build. No behavioural
difference can be observed by any test, so no test can kill them; they are recorded as equivalent rather than
carried as untested behaviour.
