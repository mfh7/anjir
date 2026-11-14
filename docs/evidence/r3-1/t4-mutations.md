# R3.1 Task 4 — manual mutation records (M4), plus the Task 2 review rows M2L-h/-i

Method (docs/process.md §2.3(b); the changed modules are class (b): `tests/test_office_api.py` spawns
subprocesses — `anjir serve --schema` and the CLI pins inside the same file — so no mutmut run is lawful here):
saved the original bytes of `anjirlib/api/ops_records.py` and `anjirlib/core/views.py` under the run's TMPDIR,
applied **one** independent edit per row, ran the row's focused command, recorded the failing assertion,
restored the saved bytes by writing the saved copy back (never a git write), then reran the identical command and
required it to pass. No install, no git write, no mutmut.

Focused command (`U FILE` = `python3 -m unittest discover -s tests -t tests -p FILE`): `U test_office_api.py`
(OFFICE), `U test_ui.py` (UI).

Drivers: `python3 -u $TMPDIR/mut/m4.py` (Task 4 rows) and `python3 -u $TMPDIR/mut/m2l.py`,
`python3 -u $TMPDIR/mut/m2l2.py` (Task 2 review rows). Each driver prints the row, the mutated exit code, the
summary line and the failing test names, restores, compares the restored file with the saved bytes
(`identical bytes`) and reruns the same command.

## Task 4 — M4 rows (plan M4: "filter actors with rows; reorder config; remove name/model fallback; fetch second
config snapshot; alter row or Pi/read/auth field boundary → U test_office_api.py: actor snapshot/row
equality/registration/leak cases fail")

| Row | Target file | Exact edit (mutated) | Command | Failing assertion (mutated) | Revert | Passing rerun |
| --- | --- | --- | --- | --- | --- | --- |
| M4-a filter the actors list with the evidence rows | ops_records.py | `actors` built from `show_report(..., actor=actor)` rows instead of the configured snapshot | OFFICE | `test_r31_actor_filter_filters_rows_only`, `test_r31_actors_order_and_name_model_fallbacks`, `test_r31_competence_actors`, `test_r31_no_events_and_the_old_ledger_keep_the_actor_list`, `test_r31_unconfigured_actor_event_and_unknown_actor_error_are_unchanged`; 7 failures | restore saved bytes | `Ran 81 … OK` |
| M4-b reorder the configuration | ops_records.py | `for actor_id in reversed(configured)` | OFFICE | `test_r31_actors_order_and_name_model_fallbacks`, `test_r31_competence_actors`, `test_r31_no_events_and_the_old_ledger_keep_the_actor_list`; 3 failures | restore | `Ran 81 … OK` |
| M4-c remove the name fallback | ops_records.py | `names[actor_id] = body.get("name")`, no `or actor_id` | OFFICE | `test_r31_actors_order_and_name_model_fallbacks`; 1 failure | restore | `Ran 81 … OK` |
| M4-c2 remove the model fallback | ops_records.py | absent model becomes `"unknown"` instead of null | OFFICE | `test_actor_without_a_model_matches_the_cli_models`, `test_r31_actors_order_and_name_model_fallbacks`; 2 failures | restore | `Ran 81 … OK` |
| M4-d fetch a second config snapshot | ops_records.py | a second `config.effective(conn, None)` reads the list | OFFICE | `test_r31_one_config_snapshot_serves_models_and_actors`; 1 failure | restore | `Ran 81 … OK` |
| M4-e alter the evidence row fields | ops_records.py | drop `ceiling` from every evidence row | OFFICE | `test_row_fields_are_exact`, `test_rows_equal_show_report_with_and_without_actor`, `test_actor_without_a_model_matches_the_cli_models`, `test_r31_actors_order_and_name_model_fallbacks`, `test_r31_competence_actors`, `test_r31_one_config_snapshot_serves_models_and_actors`, `test_r31_actor_filter_filters_rows_only`; 11 failures | restore | `Ran 81 … OK` |
| M4-f leak a raw configuration field on an actor | ops_records.py | the actor item gains `"persona": configured[id]["persona"]` | OFFICE | `test_r31_no_raw_config_field_reaches_the_body`, `test_r31_competence_actors`, `test_r31_actors_order_and_name_model_fallbacks`, `test_r31_no_events_and_the_old_ledger_keep_the_actor_list`, `test_r31_actor_filter_filters_rows_only`, `test_rows_equal_show_report_with_and_without_actor`; 13 failures | restore | `Ran 81 … OK` |
| M4-g move the operation across the read/auth boundary | ops_records.py | `registry.operation("competence", registry.WRITE, …)` | OFFICE | `test_schema_lists_both_as_read_and_allow_list_is_unchanged`, `test_r31_all_three_reads_keep_the_read_token_write_and_pi_boundaries`, `test_rows_equal_show_report_*`, `test_row_fields_are_exact`, `test_unknown_actor_is_400_naming_it`, `test_unmigrated_ledger_has_no_rows`, `test_configured_model_wins_over_the_event_model`, `test_r31_no_raw_config_field_reaches_the_body`, `test_r31_unconfigured_actor_event_and_unknown_actor_error_are_unchanged`, `test_r31_no_events_and_the_old_ledger_keep_the_actor_list`; 9 failures + 4 errors | restore | `Ran 81 … OK` |

## Task 2 code-review minor rows (binding addendum)

| Row | Target file | Exact edit (mutated) | Command | Failing assertion (mutated) | Revert | Passing rerun |
| --- | --- | --- | --- | --- | --- | --- |
| M2L-h remove the cwd normalisation (review m1) | views.py | drop `cwd = cwd.rstrip("/")` before the plurality count | OFFICE | `test_r31_trailing_slash_cwd_counts_as_one_directory`, `test_r31_empty_string_project_id_is_skipped`; 2 failures | restore saved bytes | `Ran 83 … OK` |
| M2L-i keep an empty-string project id (review m5) | views.py | `if row[0] is not None:` in the `projects` read (no `""` skip) | OFFICE | `test_r31_empty_string_project_id_is_skipped`; 1 failure | restore | `Ran 83 … OK` |

## Driver log

`python3 -u $TMPDIR/mut/m4.py` (Task 4 rows, run against the tree carrying both Task 4's product change and the
new tests):

```
baseline  U test_office_api.py  exit=0  OK
### M4-a filter actors with the evidence rows
mutated  U test_office_api.py  exit=1  FAILED (failures=7)   test_r31_actor_filter_filters_rows_only, test_r31_actors_order_and_name_model_fallbacks, test_r31_competence_actors, test_r31_no_events_and_the_old_ledger_keep_the_actor_list, test_r31_unconfigured_actor_event_and_unknown_actor_error_are_unchanged
restored U test_office_api.py  exit=0  OK  (identical bytes)
### M4-b reorder the configuration
mutated  U test_office_api.py  exit=1  FAILED (failures=3)   test_r31_actors_order_and_name_model_fallbacks, test_r31_competence_actors, test_r31_no_events_and_the_old_ledger_keep_the_actor_list
restored U test_office_api.py  exit=0  OK  (identical bytes)
### M4-c remove the name fallback
mutated  U test_office_api.py  exit=1  FAILED (failures=1)   test_r31_actors_order_and_name_model_fallbacks
restored U test_office_api.py  exit=0  OK  (identical bytes)
### M4-c2 remove the model fallback
mutated  U test_office_api.py  exit=1  FAILED (failures=2)   test_actor_without_a_model_matches_the_cli_models, test_r31_actors_order_and_name_model_fallbacks
restored U test_office_api.py  exit=0  OK  (identical bytes)
### M4-d fetch a second config snapshot for the actor list
mutated  U test_office_api.py  exit=1  FAILED (failures=1)   test_r31_one_config_snapshot_serves_models_and_actors
restored U test_office_api.py  exit=0  OK  (identical bytes)
### M4-e alter the evidence row fields
mutated  U test_office_api.py  exit=1  FAILED (failures=11)   test_actor_without_a_model_matches_the_cli_models, test_r31_actor_filter_filters_rows_only, test_r31_actors_order_and_name_model_fallbacks, test_r31_competence_actors, test_r31_one_config_snapshot_serves_models_and_actors, test_row_fields_are_exact, test_rows_equal_show_report_with_and_without_actor
restored U test_office_api.py  exit=0  OK  (identical bytes)
### M4-f leak a raw configuration field on the actor item
mutated  U test_office_api.py  exit=1  FAILED (failures=13)   test_r31_actor_filter_filters_rows_only, test_r31_actors_order_and_name_model_fallbacks, test_r31_competence_actors, test_r31_no_events_and_the_old_ledger_keep_the_actor_list, test_r31_no_raw_config_field_reaches_the_body, test_rows_equal_show_report_with_and_without_actor
restored U test_office_api.py  exit=0  OK  (identical bytes)
### M4-g move the operation across the read/auth boundary
mutated  U test_office_api.py  exit=1  FAILED (failures=9, errors=4)   test_configured_model_wins_over_the_event_model, test_r31_all_three_reads_keep_the_read_token_write_and_pi_boundaries, test_r31_no_events_and_the_old_ledger_keep_the_actor_list, test_r31_no_raw_config_field_reaches_the_body, test_r31_unconfigured_actor_event_and_unknown_actor_error_are_unchanged, test_row_fields_are_exact, test_rows_equal_show_report_with_and_without_actor, test_schema_lists_both_as_read_and_allow_list_is_unchanged, test_unknown_actor_is_400_naming_it, test_unmigrated_ledger_has_no_rows
restored U test_office_api.py  exit=0  OK  (identical bytes)
RESULT every row killed; every restore green
```

`python3 -u $TMPDIR/mut/m2l.py` and `python3 -u $TMPDIR/mut/m2l2.py` (after the Task 2 review fixes, `Ran 83`):

```
baseline  U test_office_api.py  exit=0  OK
### M2L-h remove the cwd normalisation before the plurality count
mutated  exit=1  FAILED (failures=2)   test_r31_empty_string_project_id_is_skipped, test_r31_trailing_slash_cwd_counts_as_one_directory
restored exit=0  OK  (identical bytes)
### M2L-i keep an empty-string project id from the projects table
mutated  exit=1  FAILED (failures=1)   test_r31_empty_string_project_id_is_skipped
restored exit=0  OK  (identical bytes)
```

One negative result is recorded for honesty: a first attempt at M2L-i mutated only the `sessions` loop's `""` skip,
which the fixture cannot reach (its empty id comes from the `projects` table), and the file stayed green. The row
above is the reachable edit; the `sessions`-loop skip stays as defensive symmetry and is not separately pinned.

## Restore proof

After every row the driver re-read the file and compared it with the saved bytes, printing `identical bytes`;
the saved originals live at `$TMPDIR/mut/{ops_records,views}.orig.py`, never in the tree. No git write was made at
any point: `git status --short` throughout listed only this run's intended files (`anjirlib/api/ops_records.py`,
`anjirlib/core/views.py`, the three test files and the generated `ui/src/api-types.ts`).

RESULT: all 8 M4 rows and both Task 2 review rows killed; every restore green.
