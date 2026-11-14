OK

# R3.1 Task 2 — code review 1 (code-reviewer, strict; stack python, tier high)

Scope: code diff `1e1e82e..1efccdc` (`anjirlib/core/views.py`, `anjirlib/api/ops_views.py`,
`tests/test_office_api.py`, `tests/test_views.py`, `tests/test_cli.py`, `tests/test_ui.py`, generated
`ui/src/api-types.ts`), reviewed at `50c330d` against plan Task 2, Global Constraints, Baseline and gates, mutation
rows M2/M2-label; spec R1, R2, R16, AC1–AC3; decisions rows of 2026-11-04 (spec m1–m12, plan 1–12); the developer
brief; the developer's mutation record, ambiguity notes and the pm's live read.

Verdict: `OK`. No blocking defect. Five minor findings below.

## Commands run (own clone, detached at `50c330d`, nothing installed)

```
$ python3 -m unittest discover -s tests -t tests -p test_office_api.py
Ran 59 tests in 15.436s
OK
$ python3 -m unittest discover -s tests -t tests -p test_views.py
Ran 22 tests in 1.621s
OK
$ python3 -m unittest discover -s tests -t tests -p test_cli.py
Ran 42 tests in 9.145s
OK
$ python3 -m unittest discover -s tests -t tests -p test_ui.py
Ran 71 tests in 6.426s
OK
$ python3 scripts/ui_types.py > t1.ts && python3 scripts/ui_types.py > t2.ts \
    && cmp t1.ts ui/src/api-types.ts && cmp t1.ts t2.ts && echo "types identical x2"
types identical x2
$ git status --short          # after all mutation runs
(empty)
```

### Mutation spot checks

A scratch driver (outside the tree) replaced one exact source string, ran the focused command, restored the
original bytes, and reran the identical command. Every row below restored to `OK`.

| Row | Edit in `anjirlib/core/views.py` | Command | Mutated result | Restored |
| --- | --- | --- | --- | --- |
| M2-b strict→inclusive | `cutoff[0] - s["last_seen"] > cutoff[1]` → `>=` | U test_office_api.py | FAILED (failures=4): `test_r31_strict_cutoff_boundary_null_unknown_and_payload_now`, `test_r31_hidden_auto_precedes_age_…`, `test_r31_slow_probes_…`, `test_r31_over_http_schema_keys_and_400` | Ran 59 OK |
| M2-c post-probe clock | `cutoff[0] - s["last_seen"]` → `time.time() - s["last_seen"]` | U test_office_api.py | FAILED (failures=1): `test_r31_slow_probes_use_the_captured_now_not_a_post_probe_clock` | Ran 59 OK |
| M2-a accept bool/zero | `age_days` condition → `not isinstance(value, int) or value < 0` | U test_office_api.py | FAILED (failures=4): `test_r31_bad_days_…` (bad=0, in_process_helper=0, in_process_helper=True), `test_r31_over_http_…` (bad=0) | Ran 59 OK |
| M2-i metadata in CLI rows | display row gains `"actor_id": actor_id` | U test_cli.py | FAILED (failures=1): `test_r31_cli_read_model_rows_carry_no_metadata_keys` | Ran 42 OK |
| M2L-d reverse max-last_seen tie | tie key `-(item[1][1] or 0.0)` → `(item[1][1] or 0.0)` | U test_office_api.py | FAILED (failures=1): `test_r31_project_labels` | Ran 59 OK |
| M2L-g case-fold collisions | collision counter keyed by `label.lower()` | U test_office_api.py | FAILED (failures=1): `test_r31_project_labels` | Ran 59 OK |
| extra: unordered `hidden_dead_old` | sort key → constant (insertion order) | U test_office_api.py | FAILED (failures=2): `test_r31_hidden_auto_…`, `test_r31_strict_cutoff_…` | Ran 59 OK |
| extra: reverse project order | `sorted(labels)` → `sorted(labels, reverse=True)` | U test_office_api.py | FAILED (failures=2): `test_r31_project_labels`, `test_r31_missing_projects_table_…` | Ran 59 OK |
| extra: age-hide unknown liveness | `alive == "dead"` → `alive != "alive"` in the age branch | U test_office_api.py | FAILED (failures=5) | Ran 59 OK |
| extra: strip trailing `/` before counting | `cwd = cwd.rstrip("/")` before the count | U test_office_api.py | **OK (not detected)** — see m1 | Ran 59 OK |

The developer's record (`docs/evidence/r3-1/t2-mutations.md`) matches what I reproduced for the six M2/M2-label
rows I repeated.

## What I checked and found correct

- R1 input/validation: `dead_older_than_days` is `_INT` in the closed input schema; the registry integer check
  rejects bool and float (`registry.py:68`); `views.age_days` refuses bool, non-int and `< 1`, and the operation
  calls it before `config.effective`/`time.time()`/any probe (`ops_views.py:85-86`). The helper re-validates before
  its own loop. No registry `minimum` extension. HTTP 400 for 0, true, 1.5, "7" is pinned.
- One clock: the operation captures `now` once and passes it to the helper, the payload `now` is the same value
  (`ops_views.py:88-92,99`). M2-c is killed by the slow-probe test.
- Precedence and counters: hidden-auto `continue`s before the age branch (`views.py:354-362`), so each session feeds
  at most one counter; age hides only `alive == "dead"` with non-null `last_seen` and strictly greater age;
  `hidden_dead_old` has positive counts only, project-id order, null last; unfiltered gives `[]`.
- `actor_id`: captured as `actor_id_by_index[len(rows)]` from the same `_party_actor_id(conn, view)` call that
  feeds `actor` (`views.py:383-386`), so it is null exactly when there is no occupancy or no recorded actor and
  `actor` stays `"none"`/null as before. No name-based rejoin; rebind test kills a rejoin.
- m3/m5 shapes: `session_status_rows` keeps its three-value return and ten-key display rows; metadata is filled only
  into a caller-supplied dict. `project_labels(conn)` is its own pure read over all `sessions` rows plus
  `projects`, called only from the `status` operation, never from `session_status_rows` rows or metadata.
- R2 labels: origin last component with terminal `.git` stripped; plurality over full cwd values; tie by greatest
  maximum `last_seen` (null oldest) then lexical cwd; `project_key` fallback; exact case-sensitive collision on
  base labels including key-derived ones, every collider suffixed with `project_key` (m9). Missing `projects`
  table/`origin` column → no origin labels (m7). No filesystem/Git lookup; labels are basenames, and the HTTP body
  test checks unique cwd/origin markers are absent.
- Old callers/CLI: `status_text` passes none of the new keywords; `PinFixture`, `RichFixture` and golden files are
  untouched (only the brief-permitted assertions changed: `R1_KEYS`, `:448`, `:457-458`, `test_ui.py:994-996`).
  New CLI tests include a real subprocess `anjir status` run.
- Generated types: `api-types.ts` equals two fresh generator runs byte-for-byte; new fields are required where the
  schema requires them, `actor_id`/`project_id` nullable, the input key optional. No authored TS.
- Global constraints: no write, migration, schema change, package, Pi allow-list change or path/secret field. The
  pm's live read (`t2-live-read.md`) shows labels as names and no raw path.

## Findings

### m1 (minor) Trailing-slash cwd spellings are counted as different directories, and the test comment says otherwise

- Evidence: `anjirlib/core/views.py:467` keys the plurality count by the raw `cwd`, so `/s/trailing/repo/` and
  `/s/trailing/repo` are two entries; only the basename step strips `/`. The fixture comment at
  `tests/test_office_api.py:965` claims "only the two repo spellings count, as one directory", but the fixture
  cannot tell the difference (both spellings yield `repo`); my extra mutation that normalises before counting
  passes the whole file. The spec text ("strip trailing `/` before taking the basename. Count full cwd values")
  permits the current reading, so this is not a defect against the spec, but the test claim is false and the
  behaviour is unpinned.
- Fix: either normalise `cwd.rstrip("/")` before counting (closer to the design note's "cwd normalization") and add
  a fixture where it decides the winner (e.g. `/a/repo`, `/a/repo/` vs `/b/x`×2), or keep raw counting and correct
  the comment to say the spellings are counted separately. Record the choice in the ambiguity notes.

### m2 (minor) Plan-named tests exist as class names, not test names

- Evidence: plan Task 2 names `test_r31_status_age_contract`, `test_r31_cli_age_defaults`,
  `test_r31_status_source_capture`; the tree has classes `TestStatusAgeContract` (`tests/test_office_api.py:779`),
  `TestStatusSourceCapture` (`:900`), `TestCliAgeDefaults` (`tests/test_cli.py`) and a method
  `test_r31_default_cli_age_defaults_are_unchanged` (`tests/test_views.py`). Only `test_r31_project_labels` matches
  exactly. Content covers the ACs; a `-k test_r31_status_age_contract` style lookup or traceability grep finds
  nothing.
- Fix: none required for acceptance; the pm can note the mapping in the acceptance row, or a later task may rename.

### m3 (minor) AC2 standup half checks only the old message, not the old named dead session

- Evidence: `tests/test_views.py:861-862` asserts `old-msg` in `standup_text` but not `named-olddead`; AC2 says
  "default CLI status/standup still include them". Status text does check both. The `OldLedgerFixture` docstring
  also says "the age-filtered HTTP reads hide them", but its tests use the in-process helper; the HTTP hiding is
  covered separately by `StatusAgeFixture`.
- Fix: add `self.assertIn("named-olddead", standup)` (if standup lists team members for that window) and correct
  the docstring to "the age-filtered helper read". Task 3 completes the inbox half anyway.

### m4 (minor) `status_data` gained three unused pass-through keywords

- Evidence: `anjirlib/core/views.py:483-484` adds `dead_older_than_days, now, metadata` to `status_data`; no caller
  passes them (ambiguity note 7). The plan's interface names only `session_status_rows`; Global Constraints say no
  refactoring unrelated to the contracts. Behaviour is unchanged (defaults reproduce the old call; CLI pins green).
- Fix: drop the three keywords from `status_data`, or keep them and leave as is; not acceptance-relevant.

### m5 (minor) Small robustness/readability nits in `project_labels`

- Evidence: `anjirlib/core/views.py:437-480`: the name `seen` is reused for the collision counter after `seen` held a
  `last_seen` in the loop; a suffixed label (`x (k)`) could in principle equal another project's base label (no
  second collision pass); an empty-string `project_id` in `sessions` would get label `none` (`project_key("")`).
  None is reachable from normal ledger writes and none violates R2.
- Fix: rename the counter (e.g. `uses`); optionally skip `""` ids alongside `None`. No test needed.
