# R3.1 Task 3 — manual mutation records (M3)

Method (docs/process.md §2.3(b); the changed modules are class (b): their test files spawn subprocesses):
saved the original bytes of `anjirlib/core/views.py` and `anjirlib/api/ops_views.py` under the run's TMPDIR,
applied **one** independent edit per row, ran the row's focused command(s), recorded the failing assertion,
restored the saved bytes by Write/Edit (never a git write), then reran the identical command and required it to
pass. No mutmut, no install, no git write. A scratch driver in TMPDIR performed the apply/run/restore cycle.

Focused commands (`U FILE` = `python3 -m unittest discover -s tests -t tests -p FILE`):
`U test_office_api.py` (OFFICE), `U test_views.py` (VIEWS), `U test_cli.py` (CLI), `U test_ui.py` (UI).

All 13 rows are killed: every mutated run fails at least one named test and every restore is green. Two rows
needed a stronger test before they killed — M3-d's "filter verdicts" and M3-f's "reverse seat-before-prefix" —
so `test_r31_verdicts_are_never_age_filtered_and_an_old_pending_stays` grew an old block plus the old question it
answers, and the party fixtures grew a seat id that itself starts with `claude-`/`pi-`. The rows below are the
final, re-run results.

| Row | Target file | Exact edit (mutated) | Command(s) | Failing assertion (mutated) | Revert | Passing rerun |
| --- | --- | --- | --- | --- | --- | --- |
| M3-a count before eligibility | views.py | cut-off check after eligibility (now counts ineligible rows as hidden) | OFFICE (VIEWS ran, stayed OK) | test_r31_boundary_population_is_kept_beside_the_capped_head, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_over_http_schema_hidden_old_and_400; FAILED (failures=3) per driver log (count corrected by pm after Task 3 review 1, finding 3) | restore saved bytes | `Ran 72 … OK`, `Ran 27 … OK` |
| M3-b age after the cap | views.py | cap before cutoff (old eligible rows enter `more`) | OFFICE | test_r31_boundary_population_is_kept_beside_the_capped_head, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_over_http_schema_hidden_old_and_400; 3 failures | restore | `Ran 72 … OK` |
| M3-c include hidden in more | views.py | increment `more` when age-hidden (hidden rows counted twice) | OFFICE | test_r31_boundary_population_is_kept_beside_the_capped_head, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_null_equal_and_future_times_stay_visible; 3 failures | restore | `Ran 72 … OK` |
| M3-d filter verdicts | views.py | age-filter open blocks/pending requests (they become filtered out) | OFFICE | test_r31_verdicts_are_never_age_filtered_and_an_old_pending_stays; 1 failure | restore | `Ran 72 … OK` |
| M3-e change omitted/equal treatment | views.py | strict <= instead of > on the cutoff (equality hidden, null hidden too) | OFFICE (VIEWS ran, stayed OK) | test_r31_boundary_population_is_kept_beside_the_capped_head, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_null_equal_and_future_times_stay_visible(x2), test_r31_omitted_and_one_day_reads_keep_the_same_three_rows, test_r31_over_http_schema_hidden_old_and_400; FAILED (failures=4, errors=1) per driver log (count corrected by pm after Task 3 review 1, finding 3) | restore | `Ran 72 … OK`, `Ran 27 … OK` |
| M3-f reverse seat-before-prefix | views.py | session prefix test before canonicalization (session wins over seat ids starting with `claude-`/`codex-`/`pi-`) | OFFICE + VIEWS | test_r31_party_kind_values; 1 failure | restore | `Ran 72 … OK`, `Ran 27 … OK` |
| M3-g skip canonical/suffix stripping | views.py | no rsplit/@project removal (cross-project parties fail seat test, get session or null) | OFFICE + VIEWS | test_r31_kinds_use_the_displayed_party, test_r31_party_kind_helper_maps_null_and_unknown_to_null, test_r31_party_kind_values; 8 failures | restore | `Ran 72 … OK`, `Ran 27 … OK` |
| M3-h omit a kind on a block | views.py | skip recipient_kind on blocks (recipient field absent, so item set shrinks) | OFFICE | test_ac3_items_carry_project_id_and_bodies_and_only_r2_keys, test_ac3_over_http_passes_the_schema, test_r31_block_recipient_kind_is_null_and_no_requester_kind_exists, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_null_equal_and_future_times_stay_visible, test_r31_omitted_filter_returns_the_former_items_and_reports_zero, test_r31_over_http_schema_hidden_old_and_400, test_r31_party_kind_values; 7+ failures | restore | `Ran 72 … OK` |
| M3-i add requester_kind | views.py | add `requester_kind` to all items (schema additionalProperties=false kills validation) | OFFICE | test_ac3_items_carry_project_id_and_bodies_and_only_r2_keys, test_ac3_over_http_passes_the_schema, test_r31_block_recipient_kind_is_null_and_no_requester_kind_exists, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_null_equal_and_future_times_stay_visible, test_r31_omitted_filter_returns_the_former_items_and_reports_zero, test_r31_over_http_schema_hidden_old_and_400, test_r31_party_kind_values; 22 failures | restore | `Ran 72 … OK` |
| M3-j omit the nullable enum/kind in the schema | ops_views.py | remove `_KIND` and from item schemas (HTTP returns wrong schema, client generator fails) | OFFICE + UI | test_ac3_items_carry_project_id_and_bodies_and_only_r2_keys, test_ac3_over_http_passes_the_schema, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_null_equal_and_future_times_stay_visible, test_r31_nullable_enum_is_pinned_in_both_schemas, test_r31_omitted_filter_returns_the_former_items_and_reports_zero, test_r31_over_http_schema_hidden_old_and_400, test_r31_party_kind_values, test_generated_file_equals_the_committed_bytes_and_two_runs_agree, test_module_shape_names_order_and_header; 9+ failures | restore | `Ran 72 … OK`, `Ran 71 … OK` |
| M3-k hidden_old left out of the projection | ops_views.py | return constant zero for hidden_old (count is never read) | OFFICE | test_r31_boundary_population_is_kept_beside_the_capped_head, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_null_equal_and_future_times_stay_visible, test_r31_omitted_and_one_day_reads_keep_the_same_three_rows, test_r31_over_http_schema_hidden_old_and_400; 5 failures | restore | `Ran 72 … OK` |
| M3-l no day validation before anything else | ops_views.py | allow non-int/day-like values through (no ValueError on True/float/string) | OFFICE | test_r31_bad_days_are_value_errors_before_any_adapter_probe; 1 failure | restore | `Ran 72 … OK` |
| M3-m a default age filter leaks into the CLI | views.py | `older_than_days=7` default argument (CLI default caller gets a 7-day filter) | CLI + VIEWS | test_r31_cli_standup_is_unchanged, test_r31_cli_status_renders_no_inbox_metadata_and_keeps_the_old_rows, test_r31_cli_status_subprocess_still_shows_the_old_rows, test_r31_default_cli_age_defaults_are_unchanged, test_r31_default_cli_inbox_text_is_unchanged_and_keeps_old_rows, test_r31_metadata_is_opt_in_and_the_default_call_keeps_old_rows; 6 failures | restore | `Ran 45 … OK`, `Ran 27 … OK` |

## Driver log (final full pass)

`python3 -u $TMPDIR/mut/m3.py` (all rows; the driver prints each row, the mutated exit code and the failing
test names, then restores and reruns):

```
### M3-a count before eligibility
mutated  U test_office_api.py  exit=1  FAILED (failures=3)   test_r31_boundary_population_is_kept_beside_the_capped_head, test_r31_hidden_counts_only_eligible_rows_and_never_enters_more, test_r31_over_http_schema_hidden_old_and_400
mutated  U test_views.py       exit=0  OK
restored U test_office_api.py  exit=0  OK / U test_views.py exit=0 OK
### M3-b age after the cap
mutated  U test_office_api.py  exit=1  FAILED (failures=3)   the same three cases
restored U test_office_api.py  exit=0  OK
### M3-c include hidden in more
mutated  U test_office_api.py  exit=1  FAILED (failures=3)   boundary…, hidden_counts…, null_equal_and_future_times…
restored U test_office_api.py  exit=0  OK
### M3-d filter verdicts
mutated  U test_office_api.py  exit=1  FAILED (failures=1)   test_r31_verdicts_are_never_age_filtered_and_an_old_pending_stays
restored U test_office_api.py  exit=0  OK
### M3-e change omitted/equal treatment
mutated  U test_office_api.py  exit=1  FAILED (failures=4, errors=1)  boundary…, hidden_counts…, null_equal…(x2), omitted_and_one_day…, over_http…
mutated  U test_views.py       exit=0  OK
restored U test_office_api.py  exit=0  OK / U test_views.py exit=0 OK
### M3-f reverse seat-before-prefix
mutated  U test_office_api.py  exit=1  FAILED (failures=1)   test_r31_party_kind_values
mutated  U test_views.py       exit=1  FAILED (failures=1)   test_r31_party_kind_is_a_pure_function_of_the_displayed_party
restored U test_office_api.py  exit=0  OK / U test_views.py exit=0 OK
### M3-g skip canonical/suffix stripping
mutated  U test_office_api.py  exit=1  FAILED (failures=8)   kinds_use_the_displayed_party, party_kind_helper…, party_kind_values
mutated  U test_views.py       exit=1  FAILED (failures=1)   party_kind_is_a_pure_function…
restored U test_office_api.py  exit=0  OK / U test_views.py exit=0 OK
### M3-h omit a kind on a block
mutated  U test_office_api.py  exit=1  FAILED (failures=7, errors=1)  ac3_items_carry…, ac3_over_http…, block_recipient_kind…, hidden_counts…, null_equal…, omitted_filter…, over_http…, party_kind_values
restored U test_office_api.py  exit=0  OK
### M3-i add requester_kind
mutated  U test_office_api.py  exit=1  FAILED (failures=22)  the whole inbox key-set/schema family
restored U test_office_api.py  exit=0  OK
### M3-j omit the nullable enum/kind in the schema
mutated  U test_office_api.py  exit=1  FAILED (failures=7, errors=2)  incl. test_r31_nullable_enum_is_pinned_in_both_schemas
mutated  U test_ui.py          exit=1  FAILED (failures=2)   generated_file_equals_the_committed_bytes…, module_shape_names_order_and_header
restored U test_office_api.py  exit=0  OK / U test_ui.py exit=0 OK
### M3-k hidden_old left out of the projection
mutated  U test_office_api.py  exit=1  FAILED (failures=5)   boundary…, hidden_counts…, null_equal…, omitted_and_one_day…, over_http…
restored U test_office_api.py  exit=0  OK
### M3-m a default age filter leaks into the CLI
mutated  U test_cli.py         exit=1  FAILED (failures=3)   cli_standup…, cli_status_renders…, cli_status_subprocess…
mutated  U test_views.py       exit=1  FAILED (failures=3)   default_cli_age_defaults…, default_cli_inbox_text…, metadata_is_opt_in…
restored U test_cli.py exit=0 OK / U test_views.py exit=0 OK
### M3-l no day validation before anything else
mutated  U test_office_api.py  exit=1  FAILED (failures=1)   test_r31_bad_days_are_value_errors_before_any_adapter_probe
restored U test_office_api.py  exit=0  OK
```

## Restore proof

After every row the driver compares the restored file with the saved bytes and prints `identical bytes`; the
saved originals live at `$TMPDIR/mut/{views,ops_views}.orig.py`, never in the tree. No git write was made at any
point: `git status --short` throughout listed only this task's intended files (the two product modules, the four
test files and the generated `ui/src/api-types.ts`).

RESULT all 13 M3 rows killed; every restore green.
