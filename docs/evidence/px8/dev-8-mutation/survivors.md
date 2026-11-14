# PX8 Task 8 — class-(a) `seat_runs.py` mutmut survivors and dispositions

Scratch copy `$TMPDIR/mut8/seat_runs/` (this task's tree minus `.git`, `.devrun`, `mutants`, `__pycache__`, `testdata`), with the plan's exact Task-8 block:

```toml
[tool.mutmut]
paths_to_mutate = ["."]
only_mutate = ["anjirlib/core/seat_runs.py"]
tests_dir = ["tests/test_seat_runs.py"]
```

Commands (`run` exit 0, `results` exit 0): `mutmut run`, `mutmut results`, both via the pm's `/Users/user/VSCode/anjir/.devrun/quota/mutmut-env/bin/mutmut`, execute only, in the copy under TMPDIR. Raw output: `mutmut-task8-run.{out,err}`, `mutmut-task8-results.txt`.

## Stats-only preflight (plan §2.3, Task-8 single-file block)

`mutmut run '__px8_stats_only_no_matching_mutant__*'` → **exit 1** with exactly `Filtered for specific mutants, but nothing matches` / `Filter: ('__px8_stats_only_no_matching_mutant__*',)` (`mutmut-task8-stats-run.err`). `test -s mutants/mutmut-stats.json` → exit 0. The JSON parses (`mutmut-task8-stats.json`), `stats_time` is positive, and the coverage mapping is nonempty: field `tests_by_mangled_function_name`, **18 mangled functions / 18 nonempty / 11 watched test entries** (the changed-boundary counts for this module, not context/refresh's). Zero mutant executions were selected; stdout's stats phase ended in `done`.

## Measured results

| run | mutants | killed | survived | no tests |
| --- | --- | --- | --- | --- |
| unchanged base `b984c35`, `tests_dir = [tests/test_seat_runs.py]` | 821 | 730 | 46 | 45 |
| Task 8 result | 826 | 744 | 37 | 45 |

`mutmut show` output for every non-killed mutant: `mutmut-show/<id>.diff` (37 files).

## Survivor table (one row per mutant)

`base` is the byte-identical diff hash's status in the unchanged-base run; `task` is this run's.

| qualified id | function | diff hash | base | task | disposition |
| --- | --- | --- | --- | --- | --- |
| `x__has_kind__mutmut_8` | `_has_kind` | `96a60263f7c0d3db` | x__has_kind__mutmut_8=survived | survived | equivalent: SQL keyword/identifier case only |
| `x__has_kind__mutmut_9` | `_has_kind` | `9524e703e04fbb35` | x__has_kind__mutmut_9=survived | survived | equivalent: SQL keyword/identifier case only |
| `x__start__mutmut_14` | `_start` | `8ab91d3ec835a2be` | x__start__mutmut_11=survived | survived | equivalent: SQL keyword/identifier case only |
| `x__start__mutmut_15` | `_start` | `8ec0f765833e834e` | x__start__mutmut_12=survived | survived | equivalent: SQL keyword/identifier case only |
| `x__start__mutmut_17` | `_start` | `975b03e29d668096` | x__start__mutmut_14=survived | survived | equivalent: SQL keyword/identifier case only |
| `x__start__mutmut_18` | `_start` | `1ba380bcbc7abc99` | x__start__mutmut_15=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_finish__mutmut_7` | `finish` | `6864483a460e6b7d` | x_finish__mutmut_7=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_finish__mutmut_8` | `finish` | `d0b0d858821b60d0` | x_finish__mutmut_8=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_10` | `guard_rules` | `81cc0aef4e7c6650` | x_guard_rules__mutmut_10=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_101` | `guard_rules` | `0012f035ca514d86` | x_guard_rules__mutmut_101=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_105` | `guard_rules` | `e0980cf43204e463` | x_guard_rules__mutmut_105=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_11` | `guard_rules` | `9dc2a58686fa9659` | x_guard_rules__mutmut_11=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_112` | `guard_rules` | `79261ee62ba05dd9` | x_guard_rules__mutmut_112=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_127` | `guard_rules` | `3419c164d36cd773` | x_guard_rules__mutmut_127=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_135` | `guard_rules` | `ec1718416759d0ea` | x_guard_rules__mutmut_135=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_14` | `guard_rules` | `06440774b42a0e75` | x_guard_rules__mutmut_14=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_145` | `guard_rules` | `f23cc016b1515649` | x_guard_rules__mutmut_145=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_15` | `guard_rules` | `233f3a1775ecb273` | x_guard_rules__mutmut_15=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_164` | `guard_rules` | `ee57e87687bee7f6` | x_guard_rules__mutmut_164=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_166` | `guard_rules` | `de5837f9e400c529` | x_guard_rules__mutmut_166=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_26` | `guard_rules` | `84c579e8516987e8` | x_guard_rules__mutmut_26=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_31` | `guard_rules` | `4f2ccded52d05316` | x_guard_rules__mutmut_31=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_41` | `guard_rules` | `57c2b0bf8576a0b9` | x_guard_rules__mutmut_41=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_45` | `guard_rules` | `d9bf331f2c289ae0` | x_guard_rules__mutmut_45=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_65` | `guard_rules` | `36be5139707d1c79` | x_guard_rules__mutmut_65=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_68` | `guard_rules` | `2d9e46f08af3bf22` | x_guard_rules__mutmut_68=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_86` | `guard_rules` | `b93df716c6974a0a` | x_guard_rules__mutmut_86=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_guard_rules__mutmut_98` | `guard_rules` | `f530deadc0af3554` | x_guard_rules__mutmut_98=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_report_data__mutmut_10` | `report_data` | `495d4f943860ac84` | x_report_data__mutmut_10=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_report_data__mutmut_11` | `report_data` | `986a6b6e8685df87` | x_report_data__mutmut_11=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_report_data__mutmut_14` | `report_data` | `b9ab2342ca0846d6` | x_report_data__mutmut_14=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_report_data__mutmut_15` | `report_data` | `7bbc820bd8063971` | x_report_data__mutmut_15=survived | survived | equivalent: SQL keyword/identifier case only |
| `x_report_data__mutmut_25` | `report_data` | `a248dad140a9525f` | x_report_data__mutmut_25=survived | survived | pre-existing carry-over: not exercised by this tests_dir (its `no-seat-runs-table` carrier lives in test_seat_reports.py; base diff identical) |
| `x_report_data__mutmut_26` | `report_data` | `42eb7f20293bde8c` | x_report_data__mutmut_26=survived | survived | pre-existing carry-over: not exercised by this tests_dir (its `no-seat-runs-table` carrier lives in test_seat_reports.py; base diff identical) |
| `x_report_data__mutmut_28` | `report_data` | `85225ad41398d9a1` | x_report_data__mutmut_28=survived | survived | pre-existing carry-over: not exercised by this tests_dir (its `no-seat-runs-table` carrier lives in test_seat_reports.py; base diff identical) |
| `x_report_data__mutmut_29` | `report_data` | `06d4fac05070c0db` | x_report_data__mutmut_29=survived | survived | pre-existing carry-over: not exercised by this tests_dir (its `no-seat-runs-table` carrier lives in test_seat_reports.py; base diff identical) |
| `x_union_minutes__mutmut_6` | `union_minutes` | `3b6a581803b32779` | x_union_minutes__mutmut_6=survived | survived | pre-existing carry-over: exercised, unchanged property (`>` → `>=` only changes adjacent-interval merging; base diff identical) |

**No new-code survivor remains.** Every one of the 37 survivors has a byte-identical diff hash in the unchanged-base run, so each is a pre-existing property carried per mutant (process §2.3), not a new property introduced by Task 8. Three Task-8 survivors that *were* new (`x_start__mutmut_13/14/15`, the public `start()` dropping its `actor`/`seat_address`/`harness_ref` positional arguments on the way to `_start`) were **killed** by strengthening the existing `test_s04_start_then_finish` carrier with the `the public start() forwards actor, address and harness_ref` subtest, rather than carried.

`x__executed__mutmut_4` (alias→None, dr-4 F8's example carry class) is **killed** on this code: the Task-8 `px8_predicate_exact_forms` subtest pins the default form, the `'r'`/`'seat_runs'` aliased forms and the kind-less fallback `1`, so the alias argument cannot be dropped or replaced unnoticed.
Likewise `x_executed_predicate__mutmut_1` (`alias='XXXX'`) and `x_executed_predicate__mutmut_3` (`if alias and False`) are killed by the same subtest.

Caller search for the carry class (re-established on this tree, exit 0):

```
$ rg -n 'executed_predicate|_executed\(|_has_kind\(' anjirlib tests
anjirlib/core/occupancy.py:864:    executed = seat_runs._executed(conn, 'seat_runs')
anjirlib/core/seat_runs.py:34:def _has_kind(conn: object) -> bool:
anjirlib/core/seat_runs.py:40:def executed_predicate(alias: str = '') -> str:
anjirlib/core/seat_runs.py:47:def _executed(conn: object, alias: str = '') -> str:
anjirlib/core/seat_runs.py:50:    return executed_predicate(alias) if _has_kind(conn) else '1'
anjirlib/core/seat_runs.py:55,98,108,186: … + _executed(conn) + …
tests/test_seat_reports.py:410,510,521,525,526,533,534,543,544
tests/test_seat_runs.py:494
```

Five production call sites: four with the default alias and one with the literal `'seat_runs'` (`occupancy.py:864`). No production caller can supply a distinguishing third value, so the unreachable-caller carry class would be legitimate for an alias-only mutant — it is simply not needed, because the Task-8 carrier kills those mutants directly.

