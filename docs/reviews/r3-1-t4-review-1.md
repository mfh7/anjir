OK

# R3.1 Task 4 code review 1 (code-reviewer, strict)

Scope: `9b290b3..821180c` (Task 4 code plus the Task 2 review minors m1, m3, m4, m5), with the Task 4 evidence in
`6c0d320` (`docs/evidence/r3-1/t4-mutations.md`, `plan-ambiguities.md` "Task 4", `t4-live-read.md`) and the brief
`docs/evidence/r3-1/t4-developer-brief.md`. Tree: `r3-1` at `19721b9`. Checked against plan Task 4, Global
Constraints, "Baseline and gates", mutation row M4; spec R4 and AC5 (and AC8 for the generated types); the 2026-11-04
and 2026-11-05 rows of `docs/decisions.md`; `docs/reviews/r3-1-t2-review-1.md` m1-m5.

Verdict: `OK`. No blocking defect. Six minor findings below.

## Commands run (own clone, branch at `19721b9`, nothing installed)

```
$ python3 -m unittest discover -s tests -t tests -p test_office_api.py
Ran 83 tests in 21.592s
OK
$ python3 -m unittest discover -s tests -t tests -p test_views.py
Ran 27 tests in 1.683s
OK
$ python3 -m unittest discover -s tests -t tests -p test_cli.py
Ran 45 tests in 9.354s
OK
$ python3 -m unittest discover -s tests -t tests -p test_ui.py
Ran 71 tests in 6.485s
OK
$ python3 -m unittest discover -s tests -t tests -p test_competence.py
Ran 184 tests in 4.300s
FAILED (errors=33)
    # every one of the 33 is `KeyError: 'TMPDIR'` at tests/test_seat_runner.py:161
    # (`tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"])`): this container has no TMPDIR set.
    # Environmental, in a file this diff does not touch. Rerun with TMPDIR set to a scratch directory:
$ TMPDIR=<scratch>/tmp python3 -m unittest discover -s tests -t tests -p test_competence.py
Ran 184 tests in 16.128s
OK
$ python3 scripts/ui_types.py > t1.ts && python3 scripts/ui_types.py > t2.ts \
    && cmp t1.ts ui/src/api-types.ts && cmp t1.ts t2.ts && echo "types identical x2"
types identical x2
$ git status --short          # after all mutation runs
(empty)
```

### Mutation spot checks

A scratch driver outside the tree saved the bytes of `anjirlib/api/ops_records.py`, replaced one exact string
(asserting it occurs once), ran `python3 -m unittest discover -s tests -t tests -p test_office_api.py`, restored
the saved bytes (no git write), compared them, and reran the same command. Driver output, verbatim:

```
### M4-b reorder                              (for actor_id in reversed(configured))
mutated  exit=1 FAILED (failures=3) test_r31_actors_order_and_name_model_fallbacks, test_r31_competence_actors, test_r31_no_events_and_the_old_ledger_keep_the_actor_list
restored exit=0 OK identical=True
### M4-c name fallback removed                 (.get("name") or actor_id -> .get("name"))
mutated  exit=1 FAILED (failures=1) test_r31_actors_order_and_name_model_fallbacks
restored exit=0 OK identical=True
### M4-d second snapshot                       (list iterates a second config.effective(conn, None)["actors"])
mutated  exit=1 FAILED (failures=1) test_r31_one_config_snapshot_serves_models_and_actors
restored exit=0 OK identical=True
### X1 empty name not falling back             (.get("name", actor_id): "" stays "")
mutated  exit=1 FAILED (failures=1) test_r31_actors_order_and_name_model_fallbacks
restored exit=0 OK identical=True
### X2 absent model not null                   ("model": models[actor_id] or "x")
mutated  exit=1 FAILED (failures=1) test_r31_actors_order_and_name_model_fallbacks
restored exit=0 OK identical=True
### X3 sorted instead of configuration order   (for actor_id in sorted(configured))
mutated  exit=1 FAILED (failures=3) test_r31_actors_order_and_name_model_fallbacks, test_r31_competence_actors, test_r31_no_events_and_the_old_ledger_keep_the_actor_list
restored exit=0 OK identical=True
```

The three M4 rows I repeated (b, c, d) match the developer's record in `docs/evidence/r3-1/t4-mutations.md` (same
failing tests, same counts). X1-X3 are my own additions; all were killed.

## What I checked and found correct

- R4 contract (`anjirlib/api/ops_records.py:78-96`): one `config.effective(conn, None)["actors"]` call feeds both the
  model map and the new list; the list iterates the snapshot dict, whose order is the configuration order built by
  `config.effective` (shipped defaults, user replacements in place, user-only actors after; ambiguity note 1 is
  right, and the test pins a user actor last). `name = body.get("name") or actor_id` covers missing and empty;
  `model = body.get("model")` gives null when absent. The `actor` input still filters only `show_report`; the
  unknown-actor `ValueError` and its condition are byte-identical. No score field added.
- Schema: `actors` is required in the closed output object; `_ACTOR` is closed with required `id`, `name`, `model`
  (`_S`, `_S`, `_SN`). The row item `_CELL` is unchanged. Kind stays `READ`, principals default; no Pi allow-list
  change (`anjirlib/cli/operation.py:32` untouched, pinned by the new boundary test).
- Leaks: the item carries only id/name/model. `persona` really is in the effective body
  (`config_codec._normalize_actor` returns `{"name","model","persona"}`), so the seeded `SECRETPERSONA0001` marker
  test is meaningful, and M4-f is killed by it. No source, hash, selection, cwd or path field is reachable.
  Configured names are validated non-empty printable strings in production (`config_codec.py:201-213`), so the
  `str` schema holds for real configuration; the fallback paths are defensive and are tested through a patched
  `config.effective`.
- Existing callers and CLI output: `competence_rows` has no caller outside the registry (`grep` over `anjirlib`);
  the CLI `competence show` path does not use it, so CLI text is unchanged. `TestCompetenceOperation` gained only
  the allowed key-set assertion (`tests/test_office_api.py:306`); `PinFixture`, `RichFixture` and golden files are
  untouched.
- Generated types: `ui/src/api-types.ts` gains exactly
  `actors: ({ id: string; model: string | null; name: string })[];` as a required member of `CompetenceOutput`;
  it equals two fresh generator runs byte-for-byte; `test_ui.py:995-998` pins it and that `rows` appears once.
- AC5 coverage: ordering and exact entries (`test_r31_competence_actors`), missing/empty name and absent model
  and null body (`test_r31_actors_order_and_name_model_fallbacks`), filtered rows with full list for each of three
  actors (`test_r31_actor_filter_filters_rows_only`), unconfigured actor with events and the unchanged 400
  (`test_r31_unconfigured_actor_event_and_unknown_actor_error_are_unchanged`), no events and an old ledger
  without `competence_events` (`test_r31_no_events_and_the_old_ledger_keep_the_actor_list`), single snapshot
  (`test_r31_one_config_snapshot_serves_models_and_actors`), leak, closed schema, and read/401/403/Pi boundaries
  for status, inbox and competence.
- Task 2 m1 (`anjirlib/core/views.py:522`): `cwd.rstrip("/")` runs after the null/empty/`/` skip and before the
  count; `CwdNormalisationFixture` flips `x` to `repo` exactly as review m1 asked, and the false comment at
  `tests/test_office_api.py:969-971` is corrected. `_cwd_label`'s docstring now states the caller normalises.
- Task 2 m3: `tests/test_views.py:863-866` asserts `named-olddead` in the standup text (standup's TEAM block does
  list it for the 90d window; the test passes), and the `OldLedgerFixture` docstring says "helper read".
- Task 2 m4: `status_data` lost its three keywords; its only caller `anjirlib/cli/main.py:397` never passed them;
  `test_cli.py` green.
- Task 2 m5: counter renamed `uses`; empty-string ids skipped in the `projects` read, its old-ledger fallback and
  the `sessions` read; the `projects` skip is pinned (M2L-i).
- Global constraints: no write, migration, schema change, package, name map, example rows, or refactor beyond the
  contracts and the accepted minors. The pm's live read (`t4-live-read.md`) shows 10 actors in configuration
  order, the full list under `actor=opus`, and the unknown-actor error.

## Findings

### 1 (minor) Dead conditional and thin write check in the boundary test

- Evidence: `tests/test_office_api.py` `test_r31_all_three_reads_keep_the_read_token_write_and_pi_boundaries`
  passes `{} if name != "competence" else {}` (both branches equal) to the 401 request, and the writes-403 half is
  a single `/v1/send` call that does not involve the changed operations. AC5 only asks that the existing writes-403
  assertions stay green, which they do, so nothing is uncovered.
- Fix: replace the conditional with `{}`; optionally drop the `/v1/send` line or comment that it re-asserts the
  existing reader-token write refusal.

### 2 (minor) Filter test derives its expected model map from the operation's own output

- Evidence: `test_r31_actor_filter_filters_rows_only` builds the `show_report` model map from `full["actors"]`, the
  body under test, so a wrong `model` in the actor list would also shift the expected rows. Independent pins exist
  (`test_rows_equal_show_report_with_and_without_actor` uses `config.effective` directly; the fallback test pins
  row models literally), and the trailing `self.assertEqual(... ["opus"])` after the loop repeats a subtest.
- Fix: build the map from `config.effective(self.conn, None)["actors"]` and drop the repeated assertion.

### 3 (minor) Redundant m3 assertion

- Evidence: `tests/test_views.py:865-866` asserts `"named-olddead"` and then `"  named-olddead"`; the second
  implies the first.
- Fix: keep only the indented form (it is the one tied to the TEAM block layout), or keep both and say why.

### 4 (minor) The `sessions`-loop empty-id skip is unpinned

- Evidence: `anjirlib/core/views.py:516` (`if row[0] is None or row[0] == ""`) can be removed without a failing
  test; the developer disclosed this under "Driver log" in `t4-mutations.md`. Review m5 said no test is needed,
  so this is a record point only.
- Fix: none required; if a later task touches `project_labels`, add a session row with `project_id = ''` to
  `CwdNormalisationFixture` and assert it adds no entry.

### 5 (minor) Fallback cases are reachable only through a mock

- Evidence: `test_r31_actors_order_and_name_model_fallbacks` patches `config.effective` with a missing name, an
  empty name and a null body. Real configuration refuses all three (`config_codec.py:197-203`); a missing model is
  reachable only for legacy actors. R4 requires the fallbacks, so testing them through the patched snapshot is
  correct, but nothing shows a real-config null-model actor (a legacy actor) end to end in the new tests (the
  existing `test_actor_without_a_model_matches_the_cli_models` also uses a patch).
- Fix: optional: seed a legacy actor in a later fixture and assert `model: null` over HTTP.

### 6 (minor, environment) `test_competence.py` requires `TMPDIR`

- Evidence: 33 errors `KeyError: 'TMPDIR'` from `tests/test_seat_runner.py:161` when TMPDIR is unset; all 184 pass
  with it set. Not caused by this diff.
- Fix: none for Task 4; the pm's gate already sets TMPDIR. A later hygiene task could use
  `os.environ.get("TMPDIR")` (falls back to the system default).

No finding reopens Task 4 or the Task 2 fixes.
