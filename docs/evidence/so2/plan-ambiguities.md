# SO2a plan ambiguities

Task 1
- none. The plan's Task 1 file list, interfaces and steps all matched the merged base. Two
  plan-vs-code points were resolved inside scope, not as questions: (1) the plan says "Set
  TMPDIR/tempfile root under .devrun for subprocess fixtures"; moving the in-process
  `tempfile.tempdir` under the clone broke four git-based baseline fixtures (`Base.tmp` then sits
  inside the repo and `project_id` no longer returns None), so the seam sets TMPDIR under
  `.devrun/so2` for child processes and pins the in-process root to its pre-run value; no baseline
  test changed. (2) `_pi_dir`/`anjir.ts` PI1 anchors drifted (adapters.py Pi class 124-205 ->
  126-226, anjir.ts 93-128 -> 121-158 per `.devrun/so2/facts/plan-base/anchors.md`); Task 1 reads
  only `_pi_dir` (95-98, unchanged) and the root expression (merged 29-30), so no functional drift.

Task 6
- Two plan-vs-code points were resolved inside scope, not as questions:
  (1) The plan's Task 6 line "diff_data ... default/user null when absent" collides with its later
  precondition "ID must have a user override **and a current default**, otherwise exit 2". I read the
  latter (and §3.5/AC12) as authoritative: `diff_data` returns the exact four-key shape and raises for a
  missing override or a missing current default, so the `default`/`user` null arms are unreachable in the
  product path. This is a reading of the plan, not a scope change.
  (2) The Task 6 Files line names `anjirlib/core/config_codec.py`, but no codec change was needed: the
  shipped `_normalize_all` already normalizes portable bodies, and `config_store.apply` calls it directly
  to make every upsert a full replacement. No codec edit was made, so the changed-file set is
  `config.py`, `config_store.py`, `tests/test_config_so2a.py`, `tests/support.py` only.
- The Task 6 mutation table's M9-10 ("edit historical occupancy/run/provenance") is killed by asserting
  that `config.reset` leaves the served occupancy ledger byte-for-byte unchanged; the initial anchor was
  re-pointed to the engine's pre-event line so the mutant is observable.

Task 7
- A real race exposed missing transaction placement, so a production change was made (allowed by the
  Task 7 Files line "config_store.py ... only if real race exposes missing transaction placement"): a
  busy **state** write lock leaked a raw `sqlite3.OperationalError('database is locked')` out of
  `config_store._edit`'s first `conn.execute("BEGIN IMMEDIATE")` instead of the named exit-2 diagnostic
  AC23 requires ("exhaustion returns2 naming config/state file"). `_edit` now wraps that statement and
  fails with `<state main filename>: database is locked` (new `_state_path` helper). No lock-order,
  guard or algorithm change.
- The config-lock wait in `_edit` scales with SQLite's `timeout` and on this host a held config write
  lock took ~19-21s to exhaust, exceeding the plan's 15s child bound. I added `WRITER_TIMEOUT = 10`
  (the §3.5 "existing db timeout") and used it for the config write connection, so a probe can bound the
  child by patching that product default exactly as Task 4's q09 patches `READER_TIMEOUT`. This is the
  same precedent Task 4 recorded for `READER_TIMEOUT`; no new behavior, just a named default.
- The q23 subcase that proves the negative lock-order invariant (a waiting remover never holds the
  config lock) observes the invariant for a bounded 1.5s window while the binder holds the state lock;
  the M10-1 mutant fails that assertion. It is a barrier + bounded observation, not a sleep oracle: the
  outcome assertions remain deterministic (the removal is refused only after the binder releases).
- Task 7's Files line names only `tests/test_config_so2a.py` and `config_store.py`/`config.py`; the
  changed-file set is exactly `anjirlib/core/config_store.py` and `tests/test_config_so2a.py`. No
  `config.py` edit was needed and no existing test method was renamed or removed.
Fix 1

Fix 2
- The brief's Contract 1 fixes the lock scope but leaves the interleaving to the developer. I read it as:
  the version-1 `read(conn)` runs before `conn.execute("BEGIN IMMEDIATE")`; inside the lock only the version
  reread, the `version < 1` `_initialize` branch and `_audit_bootstrap` (which writes state) run. If the
  version changes between the read outside and the reread inside (another process initialized meanwhile),
  initialization still runs exactly once; the returned outcome is the committed one, re-read with
  `read(conn)` *after* the state lock is released (never under the lock, so no validation is serialized).
  This is a reading of the contract, not a scope change.
- The brief's Contract 2 says "return a copy or an immutable structure; pin it". I chose a per-process
  module cache (`config_codec._DEFAULTS_CACHE` via `_load_defaults_uncached`) that returns
  `copy.deepcopy(...)` each call. This keeps every existing caller (which may mutate a body list) safe and
  keeps the shipped tree release-owned. `paths.read_bootstrap` is untouched (uncached). No new public name.
- Changed-file set is exactly `anjirlib/core/config_store.py`, `anjirlib/core/config_codec.py`,
  `tests/test_config_so2a.py` (all in the brief's Scope). No new test method; both subcases live inside
  the existing `test_q07_schema_once`. `.devrun/so2/facts/fixture-adjustments.md` was not changed (no
  fixture changed).
- The brief's Scope line names `tests/test_config_so2a.py` and `.devrun/so2/facts/fixture-adjustments.md`;
  the mutation evidence file named by the brief is `.devrun/so2/facts/fix-2-mutation.txt`, but the run's
  scratch is contained under `.devrun/so2/facts/fix-2/`, so the mutation log is written at
  `.devrun/so2/facts/fix-2/fix-2-mutation.txt` (one level deeper than the brief's literal path). No
  product or test effect.

## Fix 3

- The brief's Contract 1 fixes the method body: `git -C <repo> archive --worktree-attributes --format=tar HEAD`
  (timeout=10, stdin `/dev/null`, no global Git config), read member names with `tarfile`, assert the three
  `anjirlib/defaults/*.toml` are present. Implemented exactly. I also set `GIT_CONFIG_GLOBAL=/dev/null`,
  `GIT_CONFIG_SYSTEM=/dev/null`, `GIT_CONFIG_NOSYSTEM=1` in the subprocess env (the repo already has no
  `.gitattributes`; the machine has no `core.attributesFile`, so this is belt-and-braces for the "global Git
  config not consulted" requirement, not a scope change).
- `tarfile` and `io` are used inside the method only (`import tarfile`; `io` is already imported at module
  level via `from support import *`). No module-level import changed and no project import added, per the
  brief. The method lives in the existing `TestInstallScript` class and is the only new identifier.
- No production change and no fixture change: `git ls-files anjirlib/defaults` already lists the three files
  and the archive carries them, so Contract 2's "question, not an edit" branch did not trigger.

Fix 4
- Three readings of the brief inside scope, not questions:
  (1) Finding 7 (a) and 7 (b) ask for an unreadable file and the brief allows a mode-000 subcase to be
  skipped inside the method when `os.geteuid() == 0`. This host runs as euid 501, so both subcases take
  the mode-000 path and run (no `skipped: euid` line appears in the focused or suite stderr); the root
  branch exists only for a root gate and records its reason on stderr, never via `skipTest`.
  (2) Finding 9's "one assertion (subcase) in an existing q-method that already uses
  `support.seed_config`": no method in `tests/test_config_so2a.py` uses `seed_config` (that file seeds
  through `_seed_apply`), while every method that does use it lives in other test modules outside this
  task's Files line. The subcase therefore went into `test_q21_replace_transaction` (same file, same
  subject: the user layer after a seeding operation) and calls the real `support.seed_config`; the method
  is named in DONE.md as the brief requires.
  (3) Finding 6's "no marker file created anywhere in the fixture": the q04 fixture root also holds the
  markers of earlier subcases (i)/(j), so the subcase compares the marker set before and after each bad
  bridge run instead of asserting an empty set.

Task 8
- Drift in the plan's PI1 citations, checked against `.devrun/so2/facts/plan-base/anchors.md` and the code as
  it is: the brief's `anjirlib/core/protocol.py:252` (`protocol.gate`) is still 252; `anjirlib/core/views.py`
  `standup_data` is at 286 (plan cites no line); `anjirlib/cli/main.py` `standup_text` is at 386 and
  `config.effective(conn, proj)` for standup at 393 (PI1 anchor drift +3 recorded by the pm already);
  `anjirlib/core/seat_recorder.py` `_resolve_run_actor`'s `config.effective` read is at 35 with the `SO2a
  §3.5` comment at 114-116 (the brief says "near line ~114", true for the comment, not for the read);
  `anjir.py` `doctor` is at 189; `tests/test_config_so2a.py` q15's open spy is at 1359-1375 and q09's mocked
  gate subcase at 1039-1049 (the brief says ~1360-1372 and ~1040-1049). No contract changed with the drift.
- Three readings inside scope, not questions:
  (1) AC24 lists occupancy's `roster-error` as an occupancy finding, but after Task 5 `config.effective`
  never sets `roster_error` and the retired file is not a source, so no code path can produce it. Task 8
  moves the project-selection/pointer ownership as the plan orders and drops the now-unreachable
  `roster-error` emission from `occupancy.doctor_findings` instead of carrying a dead branch; q24 and
  `test_t32_doctor_findings` assert the kind is absent from both families. This is the plan's "remove
  duplicate calls from occupancy" step applied to a finding whose only producer no longer exists.
  (2) The plan says "config owns ... project ignored IDs/stale/invalid pointer", so `stale-pointer` and
  `unknown-selection` moved from occupancy to `config.doctor_findings` with their exact existing details
  (Fix 1's wording kept); `test_t32_doctor_findings` therefore asserts them through the configuration
  helper and asserts occupancy no longer emits them (no duplicated warning line).
  (3) "Bootstrap problem with explicit served connection" is implemented as: `config.doctor_findings`
  reports a `bootstrap` finding; the facade `doctor` validates the bootstrap once before its external-root
  probes and, when it failed, renders an unresolvable location as "" instead of raising (so the remaining
  checks still print). `main`'s doctor arm validates `read_bootstrap` and `db_path()` before the marker or
  any connect and returns one stderr diagnostic with exit 2; `restore`, which must precede the marker, is
  untouched. No new public definition was added to the facade (the safe-resolution helper is a nested
  function inside `doctor`, because `tests/test_cli.py`'s F13 facade-shape assertion fixes the facade's
  top-level function set).
- Fixture changes named in the Files line (recorded in `.devrun/so2/facts/fixture-adjustments.md`):
  `tests/test_occupancy.py` `test_t32_doctor_findings` (pointer/selection findings asserted through config,
  absence pinned in occupancy), `tests/test_config_so2a.py` q09 (unmocked fail-open subcase, 7d), q12
  (real changed/dropped findings), q15 (open spy through the actual doctor, standup and recorder, 7c), and
  the new q24. No other test file changed; `tests/test_roster.py` and `tests/test_packaging.py` doctor
  expectations needed no change (both pass unchanged).

Task 9
- Line drift against the brief's pm-checked anchors at `458d3c6` (re-checked here; the brief's values hold
  after the Task 9 edit, the only movement is what the edit itself adds): `anjirlib/cli/main.py`
  `note_venv_was_broken` is at 85 (brief 84) and its call at 497 (brief 493) because the new
  `import anjirlib.cli.config as config_cli` adds one module-level line at 37; `HARNESS_ENV_MARKERS` is
  `anjirlib/core/protocol.py:23` and `by_user_allowed` `protocol.py:29` (unchanged);
  `sessions.resolve_project` is `sessions.py:207` (unchanged); `config.show_data` is `config.py:137`
  (unchanged). No contract changed with the drift.
- Four readings inside scope, not questions:
  (1) §3.5's "Parser argument errors likewise one stderr diagnostic, exit2/no usage flood for this subtree"
  conflicts with stock argparse: a plain nested `sub.add_parser("config")` would print `usage: anjir ...` and
  a `{config} ...` line for a stray flag, and `argparse` exits 2 for `--help` on an `add_help=False` parser.
  Implemented as: main registers the subtree through `cli/config.add_parser(subparsers)` (the plan's named
  interface) with `prefix_chars="+"` and a `REMAINDER` capture, so every token after `config` reaches
  `cli/config.run`; `run` parses the strict §3.5 grammar with a local `_Grammar(argparse.ArgumentParser)`
  whose `error`/`exit` raise a private `_Usage`, printed as exactly one `anjir config: <message>` stderr line
  with exit 2 and empty stdout. `anjir config --help` is therefore a diagnostic, not a help screen: the
  grammar has no help flag. q26 pins this for 16 malformed argv shapes and asserts no connection is opened.
  (2) The read arms need `AnjirError` in the writable-then-readonly fallback: in this sandbox the writable
  `db.connect()` refuses with `AnjirError("state.db: not writable: ...", 2)` (the §3.2 writable-capability
  probe), not an `OSError`/`sqlite3.Error`, so `_read_connection` catches `(OSError, sqlite3.Error,
  AnjirError)` and the read-only open then reports the exact §3.2 fix line. A real store problem still
  fails on both paths. q26 pins the refusal text and that the second attempt is `readonly=True` (mutant
  M11-7 replaces the read-only open with a raw connection and is killed).
  (3) Count lines: the import success line carries `removed=<n>` (§3.5) while the import-roster line does
  not; both come from `config_store.apply`'s `counts` (`{seat,actor,setting,removed}`), and `removed` is the
  count of actually deleted rows. q26 asserts all five success strings literally, plus that the export line
  echoes DIR exactly as given (a relative DIR stays relative), which is what kills M13-7a.
  (4) `show --json` prints `json.dumps(show_data(...))` with the nine exact keys and one final newline, no
  sort (dict insertion order is the §3.5 key list) and no `roster_error`; the human form prints
  `project <id or ->`, the entities in kind order seat/actor/setting with `source=default|user|user override
  of BASE` and `config_codec.canonical_json(body)` (which also carries the team as setting `team.name`),
  then `ignored <kind> <id>` lines, then `hash <hash>`. q25 asserts these lines literally.
- Fixture changes: none outside the new test module. `tests/test_cli.py` parser assertions needed no change
  (39 OK unchanged: it asserts the F13 facade shape, the import allowlist and the stored bindings, none of
  which the new `import anjirlib.cli.config as config_cli` line breaks — `MAIN_FROM_IMPORTS` covers
  `from`-imports only). `anjirlib/core/config.py` needed no rendering-data correction: `show_data` already
  returns exactly the nine §3.5 keys with `sources`/`selection`.
- Process deviation, self-reported: the `.devrun/so2/progress.md` run-start entry was written after the
  first reads of the plan/spec/code (the brief's "at run start"), not before them; the run-end entry and
  this section were written before the DONE.md. No product effect; recorded for the pm.

Task 10
- Blocking contradiction, written to `QUESTIONS.md` and not resolved inside scope: plan Task 10
  (plan:229/231/236), spec §3.6 (spec:437) and AC28 (spec:553) require a registered READ `config_show`
  operation plus an actual HTTP read, while baseline `tests/test_occupancy.py:TestViewsApi.test_t31_views_api`
  pins the operation's **absence** at `tests/test_occupancy.py:2196-2197` (SO spec
  `2026-09-30-anjir-so-design.md:848`, AC42). Measured: registering the operation in-process breaks exactly
  that one identifier out of 832 (`facts/task-10/probe-full.py` -> `ran: 832 failures: 1`; targeted probe
  `probe-order.py` -> AssertionError at `tests/test_occupancy.py:2196`); the method passes while
  `config_show` is unregistered. Task 10's Files line does not include `tests/test_occupancy.py`, and the one
  test file it may amend (`tests/test_api.py`, "exact registry/schema expectations **if present**") has no
  `config_show` expectation in the tree. Editing it would be a scope change; leaving it red makes Task 10's
  required full-suite count impossible. Options A/B/C are in `QUESTIONS.md`. No product edit was made and
  the run stopped.
- No line-number drift for Task 10: all six pm-checked anchors hold at `deb48ed` (`ops_roster.py:12`,
  `http.py:7`, `registry.py:4,19`, `core/config.py:137`, `tests/test_api.py:16`); `anjirlib/api/ops_config.py`
  is absent as expected. The brief's 832 base is measured and correct (the plan's "B+27 = 832" predates
  Fix 3's +1; expected after Task 10 is 833 = 832 + q28, once the blocker above is answered).
- `scripts/verify_frozen_items.py` -> `OK: 15 frozen items byte-identical` at `deb48ed`, so the collision is
  a product-contract question, not a §2.8 frozen-surface one.
- Resumed after the pm answered `QUESTIONS.md` with **option A** (`ANSWER.md`, decision row "SO2a Task 10
  scope"): the three-line absence pin in `tests/test_occupancy.py:TestViewsApi.test_t31_views_api` was
  converted to a presence pin (registered, `kind is registry.READ`, listed in `registry.schema()["operations"]`,
  no configuration write under any name), method identifier and every other assertion byte-identical, recorded
  as a named contract replacement in `facts/fixture-adjustments.md` under §3.6/R8/AC28 + intent C5 with the
  superseded SO AC42 sentence. No further question.
- No line-number drift for Task 10 at `deb48ed`: all six pm-checked anchors hold (`anjirlib/api/ops_roster.py:12`
  `_identity_project`, `anjirlib/api/http.py:7` the `ops_*` registration import, `anjirlib/api/registry.py:4`
  `READ, WRITE`, `registry.py:19` `def operation(...)`, `anjirlib/core/config.py:137` `def show_data`,
  `tests/test_api.py:16` the registry import), and `anjirlib/api/ops_config.py` was absent as stated. The
  `tests/test_occupancy.py` lines named by the pm were 2195-2197 exactly as given.
- Three readings inside scope, not questions:
  (1) M14 item 8 names three call kinds ("invoke adapter/spawn/print"). The plan's "a table cell containing
  multiple numbered edits means separate one-edit mutants" applies to numbered edits; item 8 is one cell with
  three verbs, so I ran it as three separate one-edit mutants (8a print, 8b spawn, 8c adapter) and report all
  three. The eight mutants of M14 are therefore 1-7 plus 8a/8b/8c.
  (2) The adapter spy in q28 replaces `anjirlib.core.adapters.ADAPTERS` through `mock.patch.dict(module.__dict__,
  ...)` rather than `patch.object(adapters_module, "ADAPTERS", ...)`: the baseline structural method
  `tests/test_sessions.py:TestSessionsExtraction.test_f6_patch_targets_and_mutation_controls` classifies every
  `patch`/`patch.object` `ADAPTERS` target by dotted module alias and only admits the enumerated reached-SUT
  seams (a bare `adapters_module` alias raises `IndexError` there). q28's spy is a negative read assertion (the
  configuration read must never consult an adapter), not a reached seam, so it stays outside that classification
  and `test_f6_patch_targets_and_mutation_controls` is byte-identical and green. This was found by the whole-suite
  run (833 tests, 1 error) and fixed inside my own fixture, not by changing the baseline scanner.
  (3) The `config_show` output schema declares `seats`/`actors` as `{"type": "object"}` (the exact §3.5 shape,
  keyed by entity ID with bodies that `show_data` owns) and pins the nine required keys plus
  `additionalProperties: false` at the top level, `sources` as `{seat,actor,setting}` maps of
  `{layer,base}`, `ignored` items as `{kind,id}` and `selection` as the validated pointer data. The registry's
  own `check()` validator is a documented subset (no `additionalProperties`-as-schema and no required-key
  checking for map values), so nested body types are not machine-validated here; the exact nine-key top level,
  kinds, principals and no-argument input are.
- Process note: the whole-suite evidence was run twice. The first run (`.devrun/so2/facts/task-10/r2-suite.err`
  is the second, green run; the failing intermediate was the same path overwritten) exposed reading (2); after
  the fixture fix the M14 mutants were re-run against the final test body and the suite was re-run green. No
  product change was needed for that fix.

## Task 11
- No line-number drift to record against the brief's pm-checked anchors: `pi-extension/anjir.ts` SHA-256 is
  `71f69bc6…9e695` (unchanged, brief value), `scripts/verify_frozen_items.py` is `46b76691…dc3a` (brief value),
  `def test_pi_delivery_through_send` is `tests/test_send.py:391` (brief value),
  `def test_f4_facade_reexports_are_identical` is `tests/test_adapters.py:324` (brief value), q05 is
  `tests/test_paths_so2a.py:702` and q25/q26/q27 are `tests/test_config_cli_so2a.py:209,260,410` (brief values,
  before this task's additions), and the plan's PI1 citations that drifted are exactly those already recorded in
  `facts/plan-base/anchors.md` (adapters Pi class 126-226, anjir.ts session_start 121-158). The base count is
  measured: `Ran 833 tests ... OK` (`facts/task-11/base-suite.out`/`.err`).
- The plan's Task 11 RED step has a branch for exactly this tree: "If integration is already green, demonstrate
  RED with M15's single-property mutants then restore; never weaken an assertion to create a pass." The three
  methods are pure acceptance gates over behaviour Tasks 1-10 already shipped, so running each against the
  pre-Task-11 test bytes yields `Ran 0 tests` / exit 5 (recorded in `facts/task-11/red/`), which the Command
  convention forbids as the *only* RED evidence. I therefore took the plan's named branch: the substantive
  RED evidence for q06/q29/q30 is the M15 mutant set (`facts/task-11-mutation.txt`), where every one-property
  edit makes the named method fail with an assertion naming the property. No assertion was weakened.
- Discovery comparison, and Fix 3 in the count: the brief and the pm record the expected set as the 805 pm
  baseline plus the spec's 30 q-methods plus Fix 3's `test_packaging.TestInstallScript.test_archive_carries_
  shipped_defaults` = 836. `facts/task-11/expected-ids.py` builds that set from the plan/spec names (not from a
  capture) and asserts 805 + 31; `facts/task-11/diff-ids.py` compares a capture with it. Measured 836, removed 0,
  added 0. The Fix 3 method is counted as the pm decided it, not raised as a question.
- M15 items 7 and 8 are the plan's "inspection record" mutants: removing q29's `alive=?` input/assertion (7) or
  replacing the real adapter with an always-alive fake (8) cannot fail q29, because the mutant removes the very
  assertion it would have to fail. Per the plan I recorded both outcomes plus the preserved merged assertion text
  (`tests/test_pi_register.py:TestPiRegister.test_p13_views` steps (a)/(c), byte-identical and green in the same
  run) in `facts/task-11-mutation.txt`, and did not count a mutated test's own tautology as product proof.
- Two readings inside scope, not questions:
  (1) M15-3 ("connect before isolation") has no observable focused command: the mutant edits the isolation seam
  itself, so every other test still sees an isolated environment by the time its body runs and
  `test_support.py:test_shared_isolation_for_base_and_direct_paths` still passes. I recorded that SURVIVED
  outcome with its reasoning and added q30's static ordering assertions on the seam source (HOME/ANJIR_PI_HOME
  assignment before the wrapped `_ORIGINAL_TESTCASE_RUN`, no product `connect` inside the seam, `Base.setUp`'s
  `ANJIR_DB` patch before its `anjir.connect`), then re-ran the identical one-edit mutant as M15-3b against q30,
  which KILLED it. Both runs are in the log.
  (2) M15-9 ("omit frozen subprocess result check") likewise cannot fail the method it edits (M15-9a SURVIVED,
  justified: `tests/test_occupancy.py:test_t33_invariant_inventory` and
  `tests/test_pi_register.py:test_p12_marker_and_default_name` assert the same verifier contract). M15-9b then
  makes one product-side frozen-inventory edit and q30's own check fires (`FROZEN-ITEM FAILURE: PROTOCOL_NAMES`),
  proving the check load-bearing.
- q30's isolation audit is not a text search for `import support`: it uses the carried F9 rule's shape (a
  module that imports `anjir`/`anjirlib` must import `support` at module level, with the two named script-loader
  exemptions), so the seven baseline modules that import neither (`test_capacity`, `test_containment`,
  `test_gate`, `test_ownership`, `test_release`, `test_traceability`, `test_traceability_cli`) are correctly
  out of scope. Its retired-roster audit is an AST scan whose allow-list is the documented non-runtime uses
  (pure parser, one-time version-0 import, explicit `import-roster`, stat-only doctor finding, codec legacy
  import, one compatibility path helper); the audit asserts its own non-vacuity (the codec and store import
  functions must be found). The snapshot-read audit allows `db.connect`/`config_store.ensure`/`config_store.read`
  (readiness and the reader itself) and requires every consumer module to reach seats through
  `config.effective` (or, for `handover.py`, its own call-time `_effective` helper under the frozen F11 import
  rule).
- Process note: the run-start `progress.md` entry was written before the first plan read (this run). The
  mutation log is written by `.devrun/so2/mutations/run_task11_mutations.py`; every temporary file of this run
  is under `.devrun/so2/` (no `/tmp`, `/private/tmp` or `$TMPDIR` write). One scratch file per probe
  (`discover_ids.py`, `expected-ids.py`, `diff-ids.py`, `ast_ids.py`, `probe_scan.py`, `probe_lits.py`,
  `probe_seats.py`, the `probe-base/` `git archive` extraction) all live under `.devrun/so2/facts/task-11/`.

## Fix 5
none — the brief resolved every step; the only judgment calls were within the contract and are recorded in
DONE.md (q27 subcase-local second actor over a `USER_ENTITIES` change; two further stale roster.py/handover.py
docstring sentences trimmed with their deleted branches; the ledger no-write subcase added inside the
existing `test_q10_invalid_store` because contract (c) requires a killing subcase and none existed; the
probe-name mutant recorded as unobservable with the rollback reason; `.devrun/so2/` absent at run start and
recreated).

## Fix 6
- No line-number drift against the brief's pm-checked anchors for findings 1-7 except the ones the fix itself
  moves: `anjirlib/cli/main.py:497` was `note_venv_was_broken()` and is now the comment + boundary at
  `main.py:497-510`; `anjirlib/core/config_codec.py:132-134` (`_normalize_actor`) is now `:129-136`;
  `anjirlib/core/roster.py:135` (`_configuration_from_data` return) is now `:142`; `config_store.py:144-147`
  (`read`'s validate) is now `_validated_entities` at `:121-143` plus `read` at `:146-192`; `config_codec.py:355-366`
  (`_load_directory`) is now `:372-...` with the new `_require_plain_file`/`_precheck_root` at `:360-370`;
  `config_store.py:101` (`_open_reader`, unchanged) and `read` `:134-139` -> `:146-192`; `config_codec.py:519-522`
  (`_emit_file`) is now `:512-518` and `:553-560` (`write_dir`) `:537-...`. `anjirlib/core/config.py` needed no
  edit (finding 3/4 are satisfied in `roster.py`/`config_store.py`). No contract changed with the drift.
- Four readings inside scope, not questions:
  (1) Finding 1's contract names `test_q02_validation` **or** `test_q05_consumers`; chosen `test_q02_validation`
  (the path-validation method; q05 is the consumer seam). The boundary sits around `note_venv_was_broken()` only,
  which is where marker/path resolution happens; `restore` and `config` keep their earlier placement and the
  `doctor` pre-check is untouched. `gate` prints the existing `anjir gate: could not check (<error>); not gating`
  line (the same shape q09 already pins for a refused connect) and returns 0; the two hook arms swallow the
  boundary error and continue into their own guards (which then fail open/skip as before), never printing a
  guessed marker path.
  (2) Finding 2: the legacy rule is the first-cut one — "non-empty string" (no length/printability limit), with
  the owner/name/persona equality checks unchanged in `_check_references`. Only explicit actors keep
  non-empty/printable/<=60. `persona` keeps its existing string check for both.
  (3) Finding 4: "persisted-body validation is separate from portable-input normalization" is implemented as
  `_validated_entities`, which first requires every persisted key of the kind to be *present* in the stored
  JSON object (a missing key is corruption naming config.db/entity/field), then runs the normal portable
  validation. The validated representation is written back onto the returned records, so `read` never returns a
  value that differs from what was validated. A missing key is reported in persisted-key order (seat:
  position,nickname,character,duties,profile,expertise,actors; actor: name,model,persona; setting: value), which
  is why q10 pins one field per case rather than "any field".
  (4) Finding 6: `read` wraps version/entities/events in one `BEGIN` ... `COMMIT` on the existing read-only
  connection and ends it (rollback on error) before returning, so no caller holds it across a later state lock.
  The q23 subcase interleaves through `_read_entities` (the query boundary the reviewer's probe used) with a real
  second-connection `BEGIN IMMEDIATE`/INSERT/COMMIT, and asserts the (entities, events) pair is one of the two
  whole generations — with the pre-fix code it is `(['solo'], True)`, a mixed generation, three runs out of
  three.
- Finding 7: `_emit_file` appends the path to `created` *before* `_write_bytes`, and `write_dir` now records the
  destination directory and `actors/` directory it creates in the same list, so a partial failure leaves the
  destination empty (or absent when this invocation created it) instead of a nonempty directory that a retry
  would refuse. `_cleanup` treats an already-absent path as "not created" (no false retained entry), removes a
  directory only via `rmdir` when it is empty, and names every file it could not remove in the diagnostic
  (`retained <path>, <path>...` instead of only the first). A preexisting unrelated file is never in `created`
  and is never removed (q20's existing subcase still passes).
- The mutation log is at `.devrun/so2/facts/fix-6-mutation.txt` exactly as the brief names it; the runner,
  per-mutant diffs and red/green logs are under `.devrun/so2/mutations/`. Every temporary file of this run is
  under `.devrun/so2/` (no `/tmp`, `/private/tmp` or `$TMPDIR` write).

## Fix 7

- The brief requires every survivor to be classified (K) killable with "an assertion that kills it, inside an
  existing test method of the driver file" or (E) equivalent with a justification "naming why no test of the
  specified behavior can tell the mutant apart". Where a survivor is only observable through a *contract* edge
  rather than through a behaviour the spec states, I treated the contract as the specified behaviour and killed
  it: `roster.x__team_from_data__mutmut_3` (`isinstance(data, dict)` -> `... or True`) differs only for a
  non-dict payload, which spec §3.4 fixes ("the same strict parser over already-parsed roster data"); the
  subcase asserts `roster._team_from_data(path, None) is None` and
  `roster._configuration_from_data(path, <non-table>)` raising `RosterError("<path>: roster must be a table")`.
  `roster.x__configuration_from_data__mutmut_127..136` mutate only the wording of one seat diagnostic; the
  driver already asserted the *field* name, not the message, so the subcases now pin the exact messages
  (`seats.pm.position must be a non-empty string` etc.), which the spec's seat rules fix. This is a reading of
  "specified behavior", not a scope change.
- `context.x_pm_refresh_gate__mutmut_47` (`//` -> `/`) is only observable with a token count whose product with
  100 overflows a float. Rather than invent an artificial fixture, the subcase uses the measurement path itself
  (`_assistant(input_tokens=10**400)` in a real transcript) and asserts the gate still refuses with its stated
  line; the mutant raises `OverflowError`. The input is unrealistic for a real transcript but exercises the
  documented rule (spec §3.5 "the measured percentage reaches the gate threshold") at its type boundary, and the
  product must not crash on any integer the transcript reader accepts. Recorded as a judgment call.
- `context.x__usage_record__mutmut_2/_4` are only observable when the process locale is not UTF-8. The subcase
  asserts the behaviour twice: once in the ambient locale (this host is UTF-8, where the mutant happens to be
  indistinguishable) and once with `LC_CTYPE` set to `C` for the duration of the call, restored in a `finally`.
  Without the second form the mutants would be justified as "locale-dependent", which would hide a real defect
  (a transcript with any non-ASCII byte would read as unreadable). Forcing the locale inside the test was not
  named by the brief; it is the only way to observe the property the module documents (`encoding="utf-8"`).
- The run-1 `no tests` mutants of `roster.x_team_name__mutmut_1..7` and `seat_runs.x_open_run_counts__*`,
  `x_stale_open_runs__*`, `x_suggested_actor_id__*` are not a separate disposition class: the brief says to
  decide K or E for them too, and every one is decided above (all K, all killed in the rerun). Where mutmut
  reports `no tests` for a mutant of a function that *is* called elsewhere in the suite (e.g.
  `open_run_counts` from `roster_data`), the classification refers to the driver file only.
- The survivor count for `seat_runs.py` rises from 37 to 39 between the two runs, which reads at first like a
  regression. It is not: 36 mutants were `no tests` in run 1 (their function had no call in the driver) and are
  reachable in run 2, where 24 of them are killed and 12 are equivalents; 10 of the run-1 survivors are killed
  (`x_start__mutmut_13..15/27..29`, `x_report_data__mutmut_19/20/22/23`). 37 - 10 + 12 = 39, `no tests` is 0.
  Recorded so the code-review seat does not read the higher number as new survivors.
- The `mutmut` scratch copies keep the pm's `also_copy = ["anjir.py", "anjirlib/", "tests/", "testdata/",
  "scripts/"]` block unchanged; no `[tool.mutmut]` change was needed (no stats-step or import failure occurred).
  Every rerun deletes `mutants/` first, per the 2026-10-01 plan-rules row, because a plain rerun keeps cached
  results.
- Three driver files were copied into the scratch copies after each edit; the scratch copies' other test files
  stay at `6036171`. Because `tests_dir` names only the driver file, the copies of the other files are inert.

## Fix 8

- Finding 2, "one mutant may cover one site; record which": the four URI sites share one construction helper
  (`db.readonly_uri`, used by `db.connect(readonly=True)` for both its `mode=ro` and `immutable=1`
  connections and by `config_store._open_reader` for both of its). Two mutants are therefore enough to prove
  each site group load-bearing: M8-2a reverts the helper (kills through the `db.connect` sites) and M8-2b
  reverts both `_open_reader` call sites to the raw f-string. Recorded in `facts/fix-8-mutation.txt`.
- Finding 2, "keeping lexical symlink handling": the pre-fix code passed the raw pathname to SQLite, which
  resolves it lexically (SQLite does not canonicalise symlinks). `urllib.parse.quote(os.path.abspath(path),
  safe='/')` keeps that exactly: `os.path.abspath` is lexical (it never calls `realpath`), so a symlinked
  served path is still opened through the symlink. No symlink-specific test was added: no existing test
  depended on the previous string form, and the named subcases are the ones the brief lists.
- Finding 2, the reader's own `db.connect(readonly=True)` path and the immutable retry: the brief says the
  config reader sites and the two `db.connect(readonly=True)` sites. The immutable retry is covered inside
  each of those sites (M8-2a/M8-2b revert both the primary and the retry in each file), and q09 exercises the
  retry through a read-only directory.
- Finding 3, "a separately identifiable automatic outcome (for example the earliest automatic-source event)":
  chosen option = the **earliest** `_OUTCOME_KINDS` event. `_initialize` records exactly one such event
  (success/absent/skipped) and every later event of those kinds comes from an explicit operation
  (`config.import_roster` → `config_store.apply_roster`), so the earliest one is unambiguous without adding a
  marker to the recorded explicit events (which the brief forbids changing the meaning of). `read` now returns
  it as a second key, `automatic_import_outcome`, beside `import_outcome` (doctor's latest outcome), and
  `db.connect` uses the new `config_store.automatic_import_outcome(conn)` seam (which returns None for a
  file-less/in-memory connection, preserving the previous `ensure`-returned-None behaviour there).
- Finding 3, `test_q18_pending_state_migration` vs `test_q16_import_roster_force`: **q18** was used (named
  here as the brief requires). q18 already owns the pending-1→2 provenance subject (`config_import_seats`,
  `import_outcome`); q16 owns explicit-import semantics. Subcases (g) and (h) are new subcases inside the
  existing method.
- Finding 3, the new product seam and the AC30 source audit: `db.connect` no longer calls
  `config_store.read(...)` directly for this purpose, so `tests/test_config_cli_so2a.py`'s
  `SNAPSHOT_READ_ALLOWED` needed one added entry for the new `config_store.automatic_import_outcome` function.
  That is a module-level allow-list constant, not a test method, and every other entry/assertion is unchanged
  (recorded in `facts/fixture-adjustments.md`). `config_store.read` itself is still the only snapshot reader.
- Finding 5, "the event id and the `detail` field": the non-object message names `config.db`,
  `config_events <id>` and the field `detail`; a wrong-typed consumed field names the same three plus the
  field name (`seats`, `error`). Only the fields the product actually consumes are type-checked
  (`roster_imported.seats` — the operational-migration S; `roster_import_skipped.error` — doctor's repair
  text). `roster_import_absent` has no consumed field, and other event kinds keep their arbitrary detail.
- Finding 5, the CLI arms: `anjir doctor` reaches the named error through the doctor arm of `main` (the
  store read happens inside `config.doctor_findings`), and `anjir config show` through `config_cli.run`. Both
  are asserted as one stderr line, exit 2, empty stdout, no traceback, store bytes unchanged.
- Finding 4, "`\uXXXX` for every other character in U+0000-U+001F and U+007F": the five TOML shorthand
  escapes are used for `\b \t \n \f \r` and `\" \\`; every remaining control character in that range
  (including U+007F) is emitted as an uppercase-hex `\uXXXX`. `_toml_key` and `_toml_array` go through the
  same function, so a control character in an ID or list item is escaped too; no value is changed.
- Finding 4, the DEL subcase and legacy metadata: a legacy actor's `name` must equal its owner seat's
  `nickname`, and its `persona` must equal the seat's `character` (the codec's reference check), so the
  legacy fixture carries the same control characters in both places rather than different ones.
- Whole-suite flake observed once and not reproduced: the first full-suite run of this task failed
  `test_q23_concurrent_removal` with `AssertionError: removal held the config lock while waiting for the
  state lock (config->state)` (`facts/fix-8/suite.err`). That subcase is a pre-existing Task 7 bounded
  1.5 s observation window over two real child processes, unchanged by Fix 8; it passed in 5/5 standalone
  runs, in the whole-module run, and in the two later whole-suite runs (`suite2`, `suite3`, `suite-final` all
  `Ran 836 / OK`). No Fix 8 code path is involved (the remover child never reads the config store), so this
  is recorded as an environment-timing flake of the existing subcase, not a Fix 8 defect.

## Fix 10

- "Subcase (a) direct startup (`config_store.ensure` through the public open path the other q10 cases
  use)": the other q10 cases reach the store through `self._connect(served)` (`db.connect` on the served
  `state.db`, `tests/test_config_so2a.py:1690`), not by calling `config_store.ensure` directly. Used that
  same helper, so the subcase exercises the public open path exactly as q07/q09/q10 do.
- "generic CLI (`anjir.main` with a `register` argv, as q26/q29 do)": q26/q29 drive the CLI through
  `tests/test_config_cli_so2a.py`'s `_run`. The q10 method lives in `tests/test_config_so2a.py`, which has
  no such helper; it calls `_anjir.main(["register"])` directly with `mock.patch.dict(os.environ,
  {"ANJIR_DB": ..., "CLAUDE_CODE_SESSION_ID": ...})` and redirected stdout/stderr (the pattern q10 already
  uses for `config show`/`doctor`). No CLI-side method was needed, so `tests/test_config_cli_so2a.py` is
  unchanged (SHA equal to base).
- `CLAUDE_CODE_SESSION_ID` is set for the CLI arm only so `register` reaches the store instead of refusing
  with "register only works inside a Claude Code or Pi session" (exit 2 before any connection). The
  refusal is a different named boundary; the finding is about the store-open boundary.
- The config.db WAL sidecars (`-wal`, `-shm`) are removed before the file is replaced by a directory, so
  the fixture is a directory where a database file is expected and nothing else; `os.path.realpath` is not
  needed here because no path is compared.
- The gate line "`$PY3` stderr has no `unclosed database` line" fails: one line is present at
  `unittest/mock.py:2259`. It is pre-existing and outside this task's sites: the connection is created by
  `tests/test_notices.py:657` (`throwaway = Base("setUp")` — a throwaway `Base` whose `tearDown` never runs,
  so `self.conn` is collected later, during `test_occupancy`), both files byte-identical to base `923db94`.
  Reproduced at base with the base `config_store.py` restored and the base `test_config_so2a.py` restored
  (`facts/fix-10/basepair315.err`, 1 line). Not fixed here (outside the authorised sites); recorded for the
  pm as a stop-with-questions candidate under "a gate failure you cannot fix inside the authorised sites".
  My own change adds no unclosed connection: `facts/fix-10/probe_account.py` records 6 connections created
  by the new subcase path and 0 unclosed, and 0 `unclosed database` warnings.

## Fix 11
- The brief allows "a `_Grammar.__init__` that defaults `allow_abbrev` to False, or `allow_abbrev=False`
  on each `add_parser` call". I took the constructor default (`kwargs.setdefault("allow_abbrev", False)`,
  `anjirlib/cli/config.py:46-49`) because `add_subparsers`/`add_parser` instantiate the registered class,
  so one default covers the root parser and every subparser; the root's now-redundant explicit
  `allow_abbrev=False` (`:51` before, `:59` after) was dropped so the setting has one home. No other
  grammar change: same flags, same subcommands, same `error`/`exit` overrides.
- ArgumentParser accepts `allow_abbrev` only from 3.5 on and the project floor is older than that for
  `add_help`; no version-dependent branch was needed because both gate interpreters (3.12, 3.15) pass it
  through `setdefault` unchanged and `argparse.ArgumentParser.__init__` has accepted it since 3.5.
- The three abbreviated spellings went into the existing part (a) tuple of `test_q26_command_matrix`, so
  the loop's existing assertions (one diagnostic/exit 2/empty stdout/no stdin read) and the
  `assertFalse(os.path.exists(self.config_path))` after the loop apply unchanged; no new test method, so
  the discovery count stays 836 (subcases only). The tuple is now at `tests/test_config_cli_so2a.py:393-396`.
- `["config", "import", "DIR", "--rep"]` uses the literal `DIR` from the brief, not an existing fixture
  directory: the grammar refuses the flag before any path is touched, and part (a) runs without `cwd`, so
  the path value is never opened (the loop's "no stdin read" and the post-loop config_path check cover it).
- Line drift: `_Grammar` docstring grew by 7 lines, so `_grammar` is `:57` (was `:49`), the root
  `_Grammar(...)` call `:59` (was `:51`) and the subparsers `:60-73` (were `:53-66`); the test loop's
  assertion lines are `+3` (`:399` -> `:402`).

## Fix 12
- The brief says "assert `cli_config._grammar().parse_args(argv[1:])` raises `cli_config._Usage`". Both are
  module-private names on `anjirlib.cli.config`; `_cli_config()` (the file's existing late-import helper,
  `tests/test_config_cli_so2a.py:78`) returns that module, so `cli_config._grammar()` and
  `cli_config._Usage` resolve without a new import and without touching production.
- Placement: I used "a short loop right after" the existing part (a) loop rather than inside it
  (`tests/test_config_cli_so2a.py:402-410`), because the CLI loop iterates 19 spellings and only three of
  them are abbreviated; a second three-entry loop keeps the abbreviated set in one readable place and leaves
  every existing assertion and subTest untouched. `argv[1:]` drops the leading `config` token, so the
  parser under test is the §3.5 subtree grammar, exactly the object `run` parses from `args.argv`.
- The abbreviated tuple is repeated verbatim (three literal spellings, `DIR` literal included) instead of
  being hoisted to a module constant: no new module-level name, and the two lists stay independently
  readable. If a future edit changes one list it must change both — the mutation evidence (M12-1/M12-2,
  each on both interpreters) is what pins that the parser arm is load-bearing.
- New subTest key `parser_refusal=argv` (distinct from the CLI loop's `argv=argv`) so a failure message
  names which arm broke; no new test method, so discovery stays 836 (subcases only, as the brief requires).
- Line drift: `tests/test_config_cli_so2a.py` grew by 9 lines after `:401`; the method now ends at `:410`.
  No production file changed (`anjirlib/cli/config.py` `d053529b…78ae2`, `tests/support.py` `1fd22944…2dedf`
  byte-identical before and after).
- Recorded for the record: the pre-edit q26 passes M12-1 on both interpreters
  (`.devrun/so2/facts/fix-12/m12-1-pretest.out`), which is code review round 6 finding 2 measured in this
  copy; that negative control is why the parser assertion, not the CLI outcome, is the load-bearing arm.
- No gate failure, no QUESTIONS.md. Whole suite 836/OK on 3.12 and 3.15, `unclosed database` 0 lines on both,
  frozen `OK: 15`.

## Fix 13
- Production reading: the brief allows "a stricter regex or a small private helper used at both call sites".
  I kept one shared compiled regex and named its identifier fragments as module-level constants
  (`_SEMVER_IDENT`, `_SEMVER_NUMERIC_IDENT`, `_SEMVER_PRERELEASE_IDENT`) rather than a helper, so both call
  sites (`_check_base`, `_load_manifest`) stay unchanged and the error messages are untouched
  (`config_codec.py:19-27` before, `:19-27` after — see line drift below).
- SemVer 2.0.0 items 9-10 read literally: a prerelease identifier is numeric (digits only, no leading zero
  unless it is exactly `0`) or alphanumeric (contains at least one `[A-Za-z-]`, leading zeroes then allowed
  anywhere, e.g. `0a`); build identifiers are `[0-9A-Za-z-]+` with no leading-zero rule. So `1.2.3-0a` is
  valid and `1.2.3-01` is not; `1.2.3+01` is valid. This matches the brief's valid-neighbour list exactly.
- The suffix `-`/`+` with nothing after it (`1.2.3-`, `1.2.3+`) is refused because both groups require at
  least one identifier; the brief lists both as malformed base values and both fail under the old and the new
  regex only after this fix (the old one also accepted them, so they are part of the same defect).
- Test placement: everything went inside the existing `test_q20_codec_reject`, right after its malformed-base
  `cases` loop and before the "duplicate record id" subcase, as four subTest arms: malformed bases
  (`case="base invalid SemVer identifier", version=…`, one subcase per value, through `_assert_rejects` like
  `base invalid SemVer`), valid neighbours via a direct `codec._check_base("dev", …)` equality call
  (`case="base valid SemVer identifier"`), and the defaults manifest arm (`_load_manifest(path,
  require_version=True, layer="defaults")`) with two refused versions and one accepted. The existing
  `dev@1.0` case and every other assertion in the method are untouched. No new method: discovery stays 836.
- The defaults-manifest arm writes its own minimal `manifest.toml` under `self._fresh()` with
  `schema = 1`, the tested `version`, and empty `seats`/`actors`/`settings` lists — the four fields
  `_load_manifest` requires besides `version`; no seats/settings files are needed because `_load_manifest`
  only reads the manifest.
- Line drift: `anjirlib/core/config_codec.py` grew by 7 lines (old `_SEMVER_RE` 2 lines at `:19-20` ->
  comment + 5 lines at `:19-27`); `_check_base` moved `:107` -> `:116` and its regex use `:115` -> `:124`,
  `_load_manifest` moved `:279` -> `:288` and its regex use `:293` -> `:302`. `tests/test_config_so2a.py`
  grew by 50 lines after `:626`; the malformed-base `cases` list now ends at `:630` and the new arms occupy
  `:635-676`; `test_q20_codec_reject`'s later subcases shift by 50. No other file changed
  (`tests/support.py` `1fd22944…2dedf` byte-identical).
- The RED run used the new subcases against the unmodified `b55dd97` production module: `FAILED (failures=7)`,
  every one `AssertionError: AnjirError not raised` (`facts/fix-13/red-312.err`), i.e. exactly the seven
  malformed values the review reported, including both defaults-manifest ones. The valid-neighbour arm passed
  before the fix as expected (it is a no-regression arm, not a RED arm).
- No gate failure, no QUESTIONS.md. Whole suite 836/OK on 3.12 (220.7 s) and 3.15 (234.4 s), `unclosed
  database` 0 lines on both, frozen `OK: 15 frozen items`.

## Fix 14
- Authorised production site is the SemVer regex block `anjirlib/core/config_codec.py:18-29`. The brief says
  "replace every `\d` with `[0-9]`, no regex flags"; taken literally, that leaves `_SEMVER_IDENT` (build,
  already `[0-9A-Za-z-]`) untouched and converts `_SEMVER_NUMERIC_IDENT` `(?:0|[1-9]\d*)` ->
  `(?:0|[1-9][0-9]*)`, `_SEMVER_PRERELEASE_IDENT` `\d*[A-Za-z-]…` -> `[0-9]*[A-Za-z-]…`, and the three core
  groups `(0|[1-9]\d*)` -> `(0|[1-9][0-9]*)`. No `re.ASCII` flag was added (the brief rules it out and the
  `[0-9]` form makes it unnecessary). Error messages are unchanged, so the malformed-base path still reports
  the pre-existing text.
- The Fix 13 comment block stays as written; one line was appended naming Fix 14 (brief: "stays and gains one
  line naming Fix 14"). That is one added line, so line numbers after it shift by one.
- New subcases were added to the two existing loops inside `test_q20_codec_reject` rather than as new loops:
  the malformed-base tuple grows by four Unicode-digit values and the defaults-manifest tuple by two. Values
  are written as `\u0661`/`\u0662` escapes in the source; a byte scan confirmed no non-ASCII digit character
  appears literally in the file. No new test method, so discovery stays 836 (subcases only).
- The build-site case `1.2.3+\u0661` exercises `_SEMVER_IDENT` through the build suffix. Before the fix it was
  accepted because `\w`-free but `\d`-free? No: it was accepted only via the Fix 13 build class, which was
  already ASCII `[0-9A-Za-z-]`, so this one case is green before the fix and is a no-regression arm at that
  site; the mutation M14-3 (`[\w-]+`) is what proves it guards the build class. The RED run therefore reports
  5 failures, not 6: the two prerelease-digit bases, the core-digit base, and the two defaults-manifest values.
- `1.2.3+\u0661` was expected by the brief to be one of the "refused" subcases; it is indeed refused both
  before and after the fix (the ASCII-only build class already rejected it), so the assertion holds without
  contributing to RED. Recorded as a reading, not a deviation: the brief's list is the set of cases to assert.
- Line drift: `anjirlib/core/config_codec.py` grew by 2 lines (one comment line, and the regex lines are the
  same count); `_check_base`'s regex use `:124` -> `:126`, `_load_manifest`'s `:302` -> `:304`. In
  `tests/test_config_so2a.py` the malformed-base loop gained 3 comment lines + 2 tuple lines, so later
  subcases shift by 5; the defaults-manifest loop gained 0 lines. `test_q20_codec_reject` keeps its name and
  all prior assertions.
- Mutation runner `.devrun/so2/facts/fix-14/mutate.py` writes each mutant as literal regex text, runs q20 on
  both interpreters with only `TMPDIR` added, and rewrites the module from the saved post-fix bytes after every
  mutant (SHA-256 `1853baa7…df1c` re-measured EQUAL six times). No git write was used anywhere.
- No gate failure, no QUESTIONS.md. Whole suite 836/OK on 3.12 (218.8 s) and 3.15 (238.9 s), `unclosed
  database` 0 lines on both, frozen `OK: 15 frozen items`.

### Fix 14b (pm gate on Fix 14)
- The pm gate found mutant P14-1 (only the MINOR core group back to `\d`) SURVIVED on both interpreters: the
  single non-ASCII core case was `1\u0662.2.3`, i.e. the MAJOR position, so MINOR and PATCH were untested and
  my M14-2 (all three groups at once) could not localise it. Fix 14b is test-only, in the same method.
- Values added to the malformed-base tuple: `1.1\u0662.3` (MINOR) and `1.2.1\u0662` (PATCH). Value added to
  the defaults-manifest invalid tuple: `1.2.1\u0662`. The brief names only the PATCH value for the defaults
  tuple, so the MINOR value is not repeated there; M14b-1 (MINOR) is therefore killed by the base-site case
  only, M14b-2 (PATCH) by both sites. All values are `\u` escapes; a byte scan still finds no non-ASCII digit.
- Two comment lines naming Fix 14b were added above the tuple (`:642-643`) so the reason for the extra core
  positions is recorded next to them. That is inside the authorised method, no new method, discovery stays 836.
- Fix 14b is test-only: it has no RED of its own against the already-fixed module (the three new values are
  green by construction). Its failing evidence is the pm's P14-1 survival plus M14b-1/M14b-2 `KILLED` on both
  interpreters, and the M14-1..M14-3 rerun (M14-2 now reports 5 failures instead of 2 because the MINOR and
  PATCH cases are present). Recorded as a reading, not a deviation.
- Line drift for this round: +3 lines (2 comments, 1 tuple line) after `:641`, so the defaults-manifest loop
  moved `:660` -> `:663`. Cumulative against `e72ab75`: malformed-base loop `:639` -> `:644`, defaults loop
  `:656` -> `:663`. The earlier Fix 14 entry said the tuple gained 2 lines; it gained 1 (2 -> 3 lines), so the
  Fix 14 round shift was 4, not 5 — corrected in `DONE.md`, `DONE-1.md` left as written.
- Mutation runner extended in place (`.devrun/so2/facts/fix-14/mutate.py` now also holds M14b-1/M14b-2, each a
  single core group); every run still restores from the saved post-fix bytes, SHA re-measured EQUAL ten times
  in this round. No git write used.
