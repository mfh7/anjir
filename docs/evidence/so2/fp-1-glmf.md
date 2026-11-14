# SO2a first-pass review (GLM 5.3 Flash) round 1

Scope reviewed independently: the full diff `git diff cab0e5c..21b3c0a -- anjirlib tests scripts anjir.py`
(15 commits, Tasks 1–11 and Fix 1–4, ~2,470 production lines + ~5,600 test lines), the intent
`docs/intent/so2.md` rev 4, the spec `docs/specs/2026-10-16-anjir-so2a-design.md` rev 3, the plan
`docs/plans/2026-10-16-anjir-so2a.md` rev 2 (all tasks, header sections, M1–M16 rows), the SO2a rows in
`docs/decisions.md` (including the Task 10 `test_t31` presence-pin row `fb2876b`), the early first pass and
its pm answers, and the pm evidence under `devrun-facts/` (progress.md, plan-ambiguities.md, fixture-adjustments.md,
per-task DONE.md/mutation logs, task-11 gate output).

Commands run in this copy (`~/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests`, all
`< /dev/null`, `TMPDIR` under `devrun-review/tmp/`): the whole suite `Ran 836 tests in 227s OK`; every one
of the 30 q-methods focused (all `Ran 1 test / OK`); focused modules `test_config_so2a 18 OK`,
`test_config_cli_so2a 6 OK`, `test_paths_so2a 6 OK`, `test_packaging 26 OK`, `test_api 58 OK`,
`test_occupancy 34 OK`, `test_roster 46 OK`, `test_handover 65 OK`, `test_handoffs 52 OK`, `test_seat_* 30 OK`,
`test_pi_adapter 10 OK`, `test_pi_register 5 OK`, `test_send -k test_pi_delivery_through_send 1 OK`,
`test_support 15 OK`, `test_db 15 OK`, `test_config 5 OK`, `test_cli 39 OK`, `test_views 15 OK`,
`test_foundation 13 OK`, `test_migration_so 4 OK`, `test_snapshot_so 12 OK`, and the remaining baseline
modules (all OK); `scripts/verify_frozen_items.py` → `OK: 15 frozen items byte-identical to e0129c1` exit 0.
Discovery evidence cross-checked: `comm` of `devrun-facts/plan-base/discovery-ids.txt` (805) against
`devrun-facts/task-11/pm/ids-after.txt` (836) = 31 added, 0 removed, all 31 expected identifiers.
The early findings' fixes were each verified in the tree: Fix 1 wording (`seat_recorder.py:37`,
`handover.py:93`, `occupancy.py` unknown-selection detail, `ops_roster.py` docstring) with updated pins;
Fix 2 (`ensure` version-1 `read` outside the state lock, `config_codec._DEFAULTS_CACHE` deep-copy cache,
q07 lock-free subcase); Fix 3 (`test_packaging.py:test_archive_carries_shipped_defaults`); Fix 4
(keyword-only `read_bootstrap`, wrapper one-line/absolute bridge acceptance, q02/q04/q15/q21 subcases).

Verdict basis: no blocking defect. The store/codec/paths seams, the cutover, the write engine, the CLI and
the API implement the spec's §3.1–§3.7 contracts; the 805→836 discovery delta is exactly the 30 named
q-methods plus Fix 3's archive method with zero baseline identifiers removed; the frozen scanner is clean;
the mutation evidence is internally consistent with the shipped tree. Findings below.

## Findings

1. **minor** — the q06/q25 fixtures are coupled to the `TMPDIR` root not being inside a git work tree, and
   the plan's own review-environment rule breaks that assumption. Evidence: with `TMPDIR` set under
   `devrun-review/` (inside this clone), `tests/test_paths_so2a.py:878` fails in
   `sessions.resolve_project` with `...project/.anjir/project.toml is not in the git index; git add and
   commit it ...` (`Ran 1 test / FAILED (errors=1)`, reproduced twice, also for
   `test_config_cli_so2a.py:test_q25_show_outputs` at line 281), because `sessions._resolve`
   (`anjirlib/core/sessions.py:147-149`) sees a repo top-level above the fixture. With `TMPDIR` under
   `/tmp` every module passes (whole suite `Ran 836 OK`, re-verified). The gate clones therefore pass
   (`devrun-facts/task-11/pm/gate-suite-stderr.txt` shows the children's temp roots under a `gtmp-11`
   outside the clone), but q06 explicitly asserts its project file is "outside any git work tree"
   (`tests/test_paths_so2a.py:852` comment) without *enforcing* it, and `test_q25`'s `_project_dir` does
   not even document the assumption. Fix: in `_project_dir`/q06's project setup, skip the assertion or
   point the fixtures at a non-git root when the temp dir happens to be inside a work tree (e.g. detect
   `git rev-parse --show-toplevel` and fall back to the OS temp dir), or pin the assumption with an early
   `assume`-style guard so the failure mode is a clear skip rather than a product-looking failure.

2. **minor** — duplicate `_doctor_env` definitions in `tests/test_config_so2a.py` (lines 2350 and 2373);
   the second silently shadows the first. Evidence: `grep -c "def _doctor_env" tests/test_config_so2a.py`
   → 2. The two bodies are functionally near-identical (the second adds `import contextlib as
   _contextlib`, `addCleanup(stack.close)` and reorders `venv` creation), so behavior is unaffected
   (`test_q24_doctor` passes), but the dead first definition is a Task 8 residue that will confuse the
   next editor and defeats the plan's "test/fixture edits are checked as harness edits" hygiene. Fix:
   delete the first definition (or diff them and keep the intended one); no assertion change.

3. **minor** — dead `roster_error` branches survive in four production call sites, contradicting the
   converted contract that `effective` never sets it (spec §3.6 "roster_error is null after config
   migration"; Task 8 removed the parallel dead branch from `occupancy.doctor_findings` and recorded that
   reasoning in `devrun-facts/plan-ambiguities.md`). Evidence: `grep -n "roster_error" anjirlib/core/*.py`
   → `roster.py:199,237-238` (`roster_data`/`_whoami_seat` raise `RosterError` on it, and
   `anjirlib/api/http.py:146` still maps `RosterError` → HTTP 422),
   `occupancy.py:348` (`resolve`: `raise AnjirError(f"{seat} is not a seat")` under an unreachable
   condition), `occupancy.py:764-769` (profile delivery: records a `profile_failed` event with
   `"roster invalid: ..."` and prints a "run anjir whoami" line that can never fire), `refresh.py:319-320`
   (`raise AnjirError("refresh: roster invalid: ...")`), `context.py:152-153` (the pm refresh gate's
   fail-open line). None of these branches is reachable (q10's corrupt-store cases raise plain
   `AnjirError(2)` from `config_store.read`, never setting `roster_error`), so behavior is correct, but
   the residual code and its docstrings ("An effective roster error ... fail open", `context.py:11-12`
   still says "Missing roster, invalid roster") keep the retired-file error model alive in the reader
   surface. Fix: route these through Task 12's documentation pass or a numbered cleanup item: either
   delete the dead branches together with the `RosterError`→422 mapping, or pin one test asserting the
   branch is unreachable so the next reader knows it is dead by design, and reword the `context.py:11-12`
   and `:144-145` docstrings to config-era wording (the same class of residual the early pass fixed in
   `seat_recorder.py`/`handover.py`).

4. **minor** — `_config_ledger` in `tests/test_config_so2a.py` opens `config.db` read-write for its
   before/after byte comparisons, so a "no partial write" assertion could itself mutate the store it
   checks (WAL/journal side files change; the mtime of `config.db` can change on connect). Evidence:
   `tests/test_config_so2a.py:1826-1836` (`_config_ledger` uses `sqlite3.connect(config_path)`); q23's
   exhaustion subcases compare `self._config_ledger(config_path4)` before/after
   (`tests/test_config_so2a.py:2326,2389`). The assertions still hold because the store's own q09 proves
   byte-unchanged reads separately (`_read_bytes`), but a future regression that merely touches the file
   would be invisible here while one that writes rows is caught — the evidence is slightly weaker than
   the plan's "read-only/no-write mutations compare bytes/rows/events, not only return code" standard.
   Fix: open the comparison connection `mode=ro` (uri) in `_config_ledger`, or assert
   `self._read_bytes(config_path)` equality alongside the row comparison in the no-write subcases.

5. **minor** — `config_store.ensure`'s in-memory probe table is created on the *state* connection even
   when the config store needs no initialization, and its name is not namespaced. Evidence:
   `anjirlib/core/config_store.py:316-321` — every writable open executes
   `CREATE TABLE IF NOT EXISTS anjir_writable_probe(x)` inside the rolled-back state transaction. The
   rollback makes it invisible to schema asserts (q07 checks `sqlite_master` of `config.db`, and state
   schema asserts pass), and the capability probe is the plan's own Task 4 recorded deviation, but a
   concurrent reader of `sqlite_master` on the state DB during that uncommitted transaction could see
   schema-lock contention it would not otherwise see, and any future code that legitimately creates a
   table of that name would collide. Fix: prefer `PRAGMA query_only=0` + a trivial write probe (e.g.
   `CREATE TEMP TABLE` does not prove main-file writability — keep the DDL but rename to something
   clearly internal like `anjir_writable_probe_do_not_use`, or write the probe to the config connection
   instead), and record the choice in the store docstring so the next reader does not mistake it for
   schema.

6. **minor** — `config.effective` recomputes `config_store.read(conn)` (full entity validation +
   defaults deep copy) on every call, and the doctor paths call it many times per invocation.
   Evidence: `anjirlib/core/config.py:97-99` (`effective` calls `config_store.read` unconditionally);
   `config.py:267-277` (`doctor_findings` calls `effective(conn, project_id)` per recorded project, each
   of which re-reads and re-validates the whole store); `occupancy.doctor_findings` adds one
   `effective` per project plus one installation read. For the documented installation sizes (tens of
   entities) this is fine, and Fix 2 deliberately removed only the *state-lock* serialization, but
   nothing pins a bound on reads-per-doctor, and a large user layer would make the warning-only doctor
   O(projects × entities × validation) while holding no lock (safe but slow). Fix (optional, not
   blocking): within one `doctor_findings` call, read the snapshot once and pass it down, or memoize per
   connection id for the duration of the call; add no behavior change.

7. **minor** — q29's always-alive fake in the M15-8 inspection record writes `_AlwaysAliveAdapter` with
   `@staticmethod` methods whose `s` parameter would raise `NameError` if called (it references module
   names that do not exist in the mutant context), i.e. the mutant is not merely tautological but
   partially broken; the record's conclusion (coverage preserved by p13) is still valid, but the mutant
   does not demonstrate what it claims. Evidence: `devrun-facts/task-11-mutation.txt` M15-8 diff —
   `def is_alive(s): return True` under `@staticmethod` inside a class defined in method scope is fine,
   but the mutant's `status_text` call then feeds `_AlwaysAlive()` to every session lookup; the green run
   shows `Ran 1 test ... OK`, so the mutated q29 genuinely passed with a fake liveness — the load-bearing
   cover is p13, exactly as the record says. This is recorded correctly; the note here is only that the
   mutant's construction (`dict` subclass whose `__getitem__` returns a *new* adapter per key) also means
   `adapters.get(harness)` lookups in `status_data` would return `_AlwaysAliveAdapter` instances whose
   `current_model` returns the same fake model for every session — the surviving run therefore proves
   less than a per-harness fake would. Fix: none required for the verdict; for future mutation rounds,
   make M15-8's fake per-harness so the mutated run is a meaningful "fake passes" demonstration rather
   than a degenerate one.

8. **minor** — the Task 11 RED evidence for q06/q29/q30 is the plan's "already green" branch, taken
   correctly, but the recorded `Ran 0 tests / NO TESTS RAN` runs (exit 5) are the *only* per-method
   pre-edit evidence in `devrun-facts/task-11/red/`, and the plan's command convention says a focused
   RED run must "discover exactly one and fail for the intended missing behavior, never zero tests".
   Evidence: `devrun-facts/task-11/red/test_q06_second_host.err` (5 lines, `Ran 0 tests`), and
   `plan-ambiguities.md` Task 11 which explains the branch. The substantive RED evidence (M15 mutants
   each failing with the named property) is present and adequate, and the plan's own Task 11 step
   authorizes exactly this branch, so no re-run is needed — but the pm should record in progress.md that
   the branch (not an oversight) produced zero-test focused runs, so a future §2.15 reader does not
   re-litigate it. Fix: one pm sentence in progress.md (no code).

9. **minor** — `tests/test_config_cli_so2a.py:q27`'s "reads are allowed" subcase exports personas for a
   harness session but the export directory it asserts on (`actors = ["u-actor"]`,
   `tests/test_config_cli_so2a.py:556-562`) depends on the `USER_ENTITIES` fixture having exactly one
   actor; the assertion is correct today but pins the fixture rather than the contract ("a harness may
   copy **all** user personas"). Evidence: `grep -n "harness-export" tests/test_config_cli_so2a.py` →
   one directory, one actor file asserted. Spec §3.5/AC27 says "exporting all user personas"; with one
   actor the test cannot distinguish "exports all" from "exports the only one". Fix: add a second user
   actor to `USER_ENTITIES` (or assert `sorted(os.listdir(actors))` equals the full expected set) so the
   all-personas property is real; keep the method identifier.

10. **minor** — evidence-pack inconsistency (same class as the early pass's finding 8): Fix 3's DONE.md
    claims the mutation record lives at `.devrun/so2/facts/fix-4-mutation.txt` while its own Scope line
    (per `plan-ambiguities.md` Fix 2) had already noted the one-level-deeper layout for Fix 2; the copied
    tree has both `devrun-facts/fix-4-mutation.txt` and `devrun-facts/fix-4/` — consistent — but Fix 4's
    DONE.md references `.devrun/so2/facts/fix-4/` for red logs and the top-level file for the mutation
    summary without stating the split. Verified present and consistent
    (`devrun-facts/fix-4-mutation.txt` exists, 6/6 `RESULT: KILLED` rows). Fix: one sentence in Fix 4's
    DONE.md naming both paths; no evidence change.

## Mutation-survivor judgment (brief's named Task 11 items)

- **M15-3 (connect before isolation)**: the claimed cover is real. The mutant edits the seam every other
  test runs inside, so no focused command can observe it; q30's static ordering assertions
  (`home_lines < clear_lines`, `connect_lines == []`, `Base` patch-before-connect at
  `tests/test_config_cli_so2a.py:1102-1131`) pin the property at the source level, and M15-3b (the
  identical one-edit mutant run against q30) is KILLED with the exact message "the isolation seam must
  not run a product connect itself". No unpinned property remains: the ordering is source-pinned, the
  behavior is behavior-pinned by `test_shared_isolation_for_base_and_direct_paths` (M15-1/2/4/5 all
  killed).
- **M15-7 / M15-8 (alive=? input/assertion removal; real liveness replaced by a fake)**: the claimed
  cover is real. Both mutants are self-removing (the mutant deletes the very assertion it would have to
  fail), the inspection records quote the preserved merged assertion text
  (`tests/test_pi_register.py:436,457` — `line.split()[2] == "alive"` and `== "?"` with the real
  adapter), `test_p13_views` is byte-identical and green in the same run, and q29 independently exercises
  the real `Pi` adapter over a real AF_UNIX endpoint for the alive case. The alive=? *unknown* column is
  thus double-covered (q29 real-adapter run + p13), and no liveness property is left unpinned. The only
  weakness is the degenerate shape of the M15-8 fake itself (finding 7), not the cover.
- **M15-9a (frozen subprocess result check removed from q30)**: the claimed cover is real but partial in
  one respect. The two named baseline guards are verified in the tree:
  `tests/test_occupancy.py:2380-2384` (`test_t33_invariant_inventory` asserts returncode 0, "OK", and no
  "FROZEN-ITEM FAILURE") and `tests/test_pi_register.py:494-497` (`test_p12_marker_and_default_name`
  asserts returncode 0 and "OK"), and M15-9b proves q30's own check is load-bearing against a product
  edit (`FROZEN-ITEM FAILURE: PROTOCOL_NAMES`). What no guard pins is q30's *exact-line* assertion
  (`stdout.strip() == "OK: 15 frozen items byte-identical to e0129c1"`,
  `tests/test_config_cli_so2a.py:1048`); the verifier's exact output string is otherwise unpinned
  (t33/p12 accept any "OK"). That is a deliberate redundancy trade, not a gap in the frozen-inventory
  property itself: the inventory contents are pinned by `verifier.FROZEN_FUNCTIONS/FROZEN_CONSTANTS`
  (`test_occupancy.py:2387-2389`). Property left unpinned: none material; the exact-line pin lives only
  in the assertion whose removal defines the mutant. Acceptable; no action.

## Conformance checks the verdict rests on

- Plan adherence and approved scope: every commit's Files set is within its task's Files line (spot-read
  per commit); the two production additions outside a named step (Task 7's `_state_path`/`WRITER_TIMEOUT`,
  Fix 2's `_DEFAULTS_CACHE`) are both plan-authorized ("only if real race exposes missing transaction
  placement" / the pm's Fix 2 answer) and recorded in plan-ambiguities.md.
- Baseline preservation: `comm` of the pm-captured 805 baseline IDs against the Task 11 gate's 836 gives
  31 added / 0 removed; the added set equals the spec's 30 q-methods plus
  `test_packaging.TestInstallScript.test_archive_carries_shipped_defaults`. No skip/expectedFailure was
  added (the only `skipTest` sites are pre-existing platform/bind guards).
- Store correctness: q07 two-real-subprocess once-only import with exact `sqlite_master` SQL; q08's
  schema/entity/version/commit failure matrix plus kill-before/after-commit; q09 readonly/no-write
  (byte-compared), narrow WAL immutable fallback vs named busy error, raw-readonly cannot initialize,
  gate fail-open both mocked and unmocked; q10 corruption matrix byte-compared, no defaults fallback.
  Fix 2's lock-scope change is pinned by the q07 lock-free subcase (state `BEGIN IMMEDIATE` succeeds
  while validation is blocked).
- Effective seam and old behavior: hash algorithm and exclusions unchanged (q17 independent hash;
  `test_config.py:test_c03` reseeds); six old keys plus `sources`/`selection`; legacy/selection semantics
  preserved (q17 legacy-owner filtering, explicit unused actors, ordered lists, empty list no fallback);
  pending-state migration uses recorded imported S only (q18 all six subcases including the Task 6
  no-remigration check); state2 untouched.
- Retirement: q15's content-open spy covers effective, both doctor families, standup and the recorder;
  edit/delete of the retired file changes nothing; q30's AST audits pin the allow-list and the sole
  `config.effective` seam.
- Trust boundaries: authority refusal precedes marker/connect/input in CLI and core (q27 spies; q21's
  first subcase proves the core's own refusal); read-only readiness fix line exact (q26(c) via a real
  readonly connection); bootstrap validation whole-file under env overrides (q02); wrapper fails closed
  on garbage bridge output (q04(m)); malformed roster/hostile store/roster inputs all exit 2 named with
  no partial writes.
- Concurrency: q23 real bind/removal/take racers with deterministic barriers, negative lock-order
  invariant observed for a bounded window, exhaustion names the actual config/state file with no partial
  row/event; Fix 2 moved the version-1 validation read outside the state lock with a regression subcase.
- Defaults and packaging: `anjirlib/defaults/` carries the ten seats in source order with `actors=[]`, no
  team, version equal to `pyproject.toml` (q11, q19, converted `TestRosterExample`); Fix 3 pins the
  archive carry (three `export-ignore` mutants killed).
- PI1: `pi-extension/anjir.ts` byte-identical (q30 hash), Pi root exception asserted against both
  ANJIR_HOME and bootstrap home (q29(a), q03), adapter delegation without an independent literal (q03(f),
  q05(f) source scan), frozen verifier clean, `test_pi*.py` 15 OK, identity/dispatch order preserved.
- The 836 whole-suite run in this review copy is OK (227s), matching the pm gate; per-module reruns of
  all 46 modules are OK.

OK
