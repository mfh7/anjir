# R3.1 Task 2 — manual mutation records (M2, M2-label)

Method (docs/process.md §2.3(b); the changed modules are class (b): their test files spawn subprocesses):
saved the original bytes of `anjirlib/core/views.py` and `anjirlib/api/ops_views.py` under the run's TMPDIR,
applied **one** independent edit per row, ran the row's focused command, recorded the failing assertion,
restored the saved bytes by Write/Edit (never a git write), then reran the identical command and required it to
pass. No mutmut, no install, no git write. A scratch driver in TMPDIR performed the apply/run/restore cycle.

Focused commands (`U FILE` = `python3 -m unittest discover -s tests -t tests -p FILE`):
`U test_office_api.py` (OFFICE), `U test_views.py` (VIEWS), `U test_cli.py` (CLI).

All rows are killed and restore green. Two rows needed a test that did not exist when the first pass ran
(`M2-i` and the CLI read-model keys); after adding `test_cli.TestCliAgeDefaults.test_r31_cli_read_model_rows_carry_no_metadata_keys`
that row kills in CLI too — the rerun is recorded at the end.

| Row | Target file | Exact edit (mutated) | Command(s) | Failing assertion (mutated) | Revert | Passing rerun |
| --- | --- | --- | --- | --- | --- | --- |
| M2-a validation accepts bool/zero | views.py | `age_days`: `if isinstance(value, bool) or not isinstance(value, int) or value < 1:` → `if not isinstance(value, int) or value < 0:` | OFFICE | `test_r31_bad_days_are_value_errors_before_any_probe` (bad=0, in_process_helper=0/True), `test_r31_over_http_schema_keys_and_400` (bad=0); 4 failures | restore saved bytes | `Ran 59 … OK` |
| M2-b strict cutoff becomes inclusive | views.py | `now - last_seen > days*86400` → `>=` | OFFICE | `test_r31_strict_cutoff_boundary_null_unknown_and_payload_now`, `test_r31_hidden_auto_precedes_age_and_counts_once_ordered_null_last`, `test_r31_slow_probes…`, `test_r31_over_http…`; 4 failures | restore | `Ran 59 … OK` |
| M2-c post-probe clock | views.py | `cutoff[0] - s["last_seen"]` → `time.time() - s["last_seen"]` | OFFICE | `test_r31_slow_probes_use_the_captured_now_not_a_post_probe_clock` (1 failure) | restore | `Ran 59 … OK` |
| M2-d age before auto | views.py | auto-hide branch gains `and cutoff is None`, so an old default-named dead row is age-hidden instead of auto-hidden | OFFICE | `test_r31_hidden_auto_precedes_age_and_counts_once_ordered_null_last`, `test_r31_all_sessions_stays_independent_of_the_age_filter` (days=1/7/365), `test_r31_slow_probes…`, `test_r31_over_http…`; 7 failures | restore | `Ran 59 … OK` |
| M2-e hide null/unknown | views.py | predicate becomes `alive != "alive" and cutoff is not None and cutoff[0] - (s["last_seen"] or 0.0) > cutoff[1]` | OFFICE | `test_r31_strict_cutoff_boundary_null_unknown_and_payload_now`, `test_r31_hidden_auto_precedes_age…`, `test_r31_map_is_independent…`, `test_r31_slow_probes…`, `test_r31_over_http…`; 5 failures | restore | `Ran 59 … OK` |
| M2-f drop the per-project count | views.py | `hidden_old[pid] = … + 1` → `… + 0` | OFFICE | `test_r31_strict_cutoff_boundary…`, `test_r31_hidden_auto_precedes_age…`, `test_r31_map_is_independent…`, `test_r31_slow_probes…`, `test_r31_over_http…`; 5 failures | restore | `Ran 59 … OK` |
| M2-g null-misorder the count list | views.py | sort key `(item[0] is None, …)` → `(item[0] is not None, …)` (null first) | OFFICE | `test_r31_strict_cutoff_boundary…`, `test_r31_hidden_auto_precedes_age…`; 2 failures | restore | `Ran 59 … OK` |
| M2-h rejoin actor id by name | ops_views.py | projection uses a second name-based occupancy join instead of `metadata["actor_id_by_index"][i]` | OFFICE | `test_r31_actor_id_is_captured_with_its_source_row` (1 failure) | restore | `Ran 59 … OK` |
| M2-h2 rejoin timestamp by name | ops_views.py | projection uses `SELECT last_seen FROM sessions WHERE name=?` instead of `last_seen_by_index[i]` | OFFICE | `test_ac1_rebind_between_extraction_and_projection_keeps_captured_values`, `test_ac1_rebind_does_not_break_over_http`; 2 failures | restore | `Ran 59 … OK` |
| M2-i metadata in the CLI rows | views.py | shared display row gains `"actor_id": actor_id` | OFFICE + VIEWS + CLI | `test_ac1_rows_equal_status_data_rows_plus_last_seen` (both subTests), `test_r31_three_value_return_is_unchanged_and_metadata_is_opt_in`; `test_r31_helper_metadata_is_absent_when_not_asked_for`; `test_r31_cli_read_model_rows_carry_no_metadata_keys` | restore | `Ran 59 … OK`, `Ran 22 … OK`, `Ran 42 … OK` |
| M2L-a map from filtered rows | views.py | the `sessions` label query gains a 7-day `last_seen` predicate (`WHERE last_seen IS NULL OR last_seen > now-7d`), i.e. derived from a filtered row set | OFFICE | `test_r31_project_labels` (ERROR, unpacking), `test_r31_map_is_independent_of_the_status_filters`; 1 failure + 1 error | restore | `Ran 59 … OK` |
| M2L-b count basenames | views.py | `_cwd_label` input keyed by `cwd.rsplit("/",1)[-1]` | OFFICE | `test_r31_project_labels` (`p-samebase`: full-cwd plurality `winner` vs basename plurality `shared`) | restore | `Ran 59 … OK` |
| M2L-c majority threshold | views.py | winner kept only when `count*2 > total`, else no cwd label | OFFICE | `test_r31_project_labels` (`p-origin-null` plurality 2/5 loses) | restore | `Ran 59 … OK` |
| M2L-d reverse max-last_seen tie | views.py | tie key `-(item[1][1] or 0.0)` → `(item[1][1] or 0.0)` (oldest wins) | OFFICE | `test_r31_project_labels` (`p-tie-lastseen` → `aaa`) | restore | `Ran 59 … OK` |
| M2L-e omit the project-key fallback | views.py | label expression `or occupancy.project_key(pid)` → `or None` | OFFICE | `test_r31_project_labels` (ERROR: `None + str`), `test_r31_map_is_independent…`, `test_r31_no_directory_path_or_origin_marker…`; 2 failures + 1 error | restore | `Ran 59 … OK` |
| M2L-f omit the origin label | views.py | `_origin_label` returns `None` for every origin, keeping the cwd/key fallbacks | OFFICE | `test_r31_project_labels` (the `p-origin` and `alpha` origin labels fall back) | restore | `Ran 59 … OK` |
| M2L-g case-fold collisions | views.py | collision counter keyed by `label.lower()` | OFFICE | `test_r31_project_labels` (`Dup`/`DUP` wrongly suffixed) | restore | `Ran 59 … OK` |
| M2L-h suffix only one collider | views.py | only the lexically smallest collider gains the suffix | OFFICE | `test_r31_project_labels` (`p-dup-b` unsuffixed) | restore | `Ran 59 … OK` |
| M2L-i remove old-ledger handling | views.py | the `projects` `OperationalError` branch returns `[]` | OFFICE | `test_r31_missing_projects_table_or_origin_column_means_no_origin_labels` | restore | `Ran 59 … OK` |
| M2L-j expose the path | views.py | `_cwd_label` returns the whole `winner` cwd instead of its basename | OFFICE | `test_r31_no_directory_path_or_origin_marker_reaches_the_body`, `test_r31_project_labels`, `test_r31_map_is_independent…`, `test_r31_missing_projects_table…`; 4 failures | restore | `Ran 59 … OK` |

## Rerun of M2-a after the `age_days` one-condition tidy

The row was rerun against the final `age_days` text (same mutation, expressed on the single condition):

```
### M2-a validation accepts bool/zero
mutated  exit=1 Ran 59 … FAILED (failures=4)  test_r31_bad_days_are_value_errors_before_any_probe (bad=0,
         in_process_helper=0, in_process_helper=True), test_r31_over_http_schema_keys_and_400 (bad=0)
restored exit=0 Ran 59 … OK
RESULT killed, restore green
```

## Rerun of M2-i after adding the CLI key-set test

`python3 <TMPDIR>/mut/m2_i.py` (M2-i only):

```
mutated  exit=1 Ran 59 … FAILED (failures=3)  test_ac1_rows_equal…(x2), test_r31_three_value_return…
mutated  exit=1 Ran 22 … FAILED (failures=1)  test_r31_helper_metadata_is_absent_when_not_asked_for
mutated  exit=1 Ran 42 … FAILED (failures=1)  test_r31_cli_read_model_rows_carry_no_metadata_keys
restored exit=0 Ran 59 … OK / Ran 22 … OK / Ran 42 … OK
RESULT killed, restore green
```

## Restore proof

After every row: `diff anjirlib/core/views.py $TMPDIR/mut/views.orig.py` and
`diff anjirlib/api/ops_views.py $TMPDIR/mut/ops_views.orig.py` both empty, and `git status --short` lists only
this task's intended files.
