# SO2a code review (Sol) round 3

Review boundary: installation configuration, honest malformed input, concurrent opens/edits, interrupted migration, read-only operation, and preserved routing/PI1 behavior, from `docs/process.md` §2.1 and SO2a spec §1. Reviewed `51d2c10..614157a` and the whole slice `cab0e5c..614157a` against the intent, spec revision 3, plan revision 2 and later SO/SO2a decision rows. Developer: `kenari/deepseek-v4-1-flash`, different from this reviewer. Task 12's PM documentation/release boundary follows this review and QA; its absence is not a finding here.

## Findings

1. **major — Persisted ordinal types are not validated; ordinary store corruption escapes as TypeError.** Component: configuration snapshot validation. **`anjirlib/core/config_store.py:115–134`**.

   `_read_entities` uses `ordinal` in duplicate detection and sorting without checking that it is a nonnegative integer. SQLite's declared `INTEGER` affinity and `CHECK(ordinal >= 0)` do not enforce that type: a text value such as `'oops'` satisfies this CHECK, and a fractional value such as `0.5` also passes. With another seat having an integer ordinal, sorting raises `TypeError`. Consequently `read`, `effective` and doctor escape the expected configuration-error boundary; a fractional ordinal is silently accepted. This violates spec §3.2/R2/AC10, rather than requiring protection against an adversarial process. The q10 matrix tests duplicate ordinals but not wrong-typed ordinals.

   **Evidence:** ran both commands, with all fixture/temp writes under `devrun-review/`:

   ```sh
   TMPDIR="$PWD/devrun-review/tmp" PYTHONPATH="$PWD" ~/.anjir/venv/bin/python -B devrun-review/probe.py < /dev/null > devrun-review/probe312.out 2>&1
   TMPDIR="$PWD/devrun-review/tmp" PYTHONPATH="$PWD" python3 -B devrun-review/probe.py < /dev/null > devrun-review/probe315.out 2>&1
   ```

   The probe initializes a real served sibling, inserts two valid user seats through `apply`, then updates one ordinal through a separate SQLite connection. Both interpreters produced:

   ```text
   stored ordinal: ('oops', 'text')
   ordinal read TypeError '<' not supported between instances of 'int' and 'str'
   ordinal effective TypeError '<' not supported between instances of 'int' and 'str'
   ordinal doctor TypeError '<' not supported between instances of 'int' and 'str'
   fractional ordinal accepted: [('custom', 0.5), ('other', 1)]
   ```

   **Fix:** validate the persisted ordinal before using it as an ordering/duplicate key; reject non-integer or negative values with `AnjirError(2)` naming config.db, the entity and ordinal field. Extend q10 with text and fractional ordinals through store/effective/doctor/CLI/API, checking the expected diagnostic and unchanged store. Do not rely on SQLite affinity or normalize a corrupt ordinal into a new order.

2. **minor — P1 is a real connection-lifetime defect and a nondeterministic gate failure, but not a Fix 8 regression.** Component: existing CLI connection ownership / test isolation. **`anjirlib/cli/main.py:725,844–851`; `tests/test_config_cli_so2a.py:321,396`**.

   The generic CLI connection is not closed on normal/error returns. In a long-lived in-process caller, collection can emit an unclosed-database ResourceWarning during an unrelated command's captured stderr. P1 therefore does not establish that the config parser produced four product diagnostics. It does establish that the Python 3.15 gate can fail despite otherwise correct parser behavior. The allocation site and absent cleanup also exist at the review base; this is not caused by the new config command's connection ownership, whose handlers close their connections in `finally`.

   **Evidence:** supplied `devrun-facts/fix-8/pm/py315/suite.err:844–863` records q26 failing with `4 != 1`, an unclosed SQLite warning inside argparse, and `Ran 836 tests` / `FAILED (failures=1)`. The supplied `pm/py315/tm.out:7–46` traces an allocation to `cli/main.py:725`.

   Independently ran:

   ```sh
   TMPDIR="$PWD/devrun-review/tmp" PYTHONPATH="$PWD" python3 -B devrun-review/probe_startup.py < /dev/null > devrun-review/startup315.out 2>&1
   ```

   A real `anjir.main(['register', '--harness', 'pi'])` without PI_SESSION_ID returned its expected exit-2 diagnostic; explicit garbage collection afterward recorded:

   ```text
   unclosed connection warnings after gc: ['unclosed database in <sqlite3.Connection object at ...>']
   ```

   **Fix:** close CLI-owned connections on every return/error path, without closing connections before a long-running consumer finishes using them. Add a deterministic collection/lifetime regression. If test warning isolation is also needed, scope it explicitly; do not loosen q26's one-product-diagnostic assertion or claim the Python 3.15 gate passed. Non-blocking here because the underlying leak predates this slice and this observation does not demonstrate a configuration-operation regression.

3. **minor — P2's lock-order oracle can fail on transient SQLite contention without any config→state lock inversion.** Component: configuration concurrency test. **`tests/test_config_so2a.py:2771–2795`; `anjirlib/core/config_store.py:474–486,653–665`**.

   The remover's `started` file is emitted before it enters the edit engine. The parent then treats *any* zero-timeout `BEGIN IMMEDIATE` failure on config.db as proof that the remover holds that lock while waiting for state. However, `_edit` first calls `_config_version`, which opens and closes a normal writable SQLite connection before attempting the state lock. That connection's WAL/open/close activity can transiently contend with the parent's own write-lock probes. This is not simultaneous holding of the two locks: the version connection is closed before the state acquisition. The production edit engine then acquires state before config, and rechecks blockers under both locks.

   **Evidence:** `devrun-facts/fix-8/suite.err:331–349` records this assertion failure; the other developer and PM runs do not reproduce it. My `probe.py` command in finding 1 runs a thread repeatedly calling only `_config_version` while the main thread uses q23's zero-timeout config probes. There is no state acquisition or lock inversion in that experiment. It nevertheless produced:

   ```text
   # Python 3.12
   P2 busy with version reads only: 1420 [('database is locked', 5), ...]
   # Python 3.15
   P2 busy with version reads only: 1293 [('database is locked', 5), ...]
   ```

   This demonstrates that the assertion's inference is invalid; it does not prove the exact scheduling of the supplied failed run. P2 is a test-strength/reliability finding, not evidence of a product lock-order violation.

   **Fix:** synchronize on the remover actually reaching its state-lock acquisition, after preliminary config-version access, rather than on process startup. For example, a child-side connection wrapper can signal immediately before the engine's state BEGIN and pause there while the parent probes config. A reversed-order mutant must still fail because it already holds config at that signal. Distinguish transient probe contention from a lock retained across state acquisition; retain the bind/removal outcome and bounded cleanup assertions.

4. **blocking in round 2, closed — Finding 1: restore's bootstrap error boundary.** **`anjirlib/cli/main.py:487–499`; `tests/test_paths_so2a.py:test_q02_validation`**.

   Path resolution now runs inside `except AnjirError`, before the marker branch. The call to `db.restore` retains its existing terminal-first database-access guard. The added direct-entry subcases exercise malformed bootstrap and invalid ANJIR_HOME, asserting exit 2, one named diagnostic, no traceback and no marker/store creation; the resolvable-path authority case remains covered.

   Evidence read: Fix 8 q02 RED/GREEN records and M8-1 diff/logs under `devrun-facts/fix-8/{red,green,mutations}/`, plus `DONE.md`. M8-1 restores the unguarded evaluation and is killed by the two new subcases. My startup probe independently returned:

   ```text
   restore rc: 2 stderr lines: 1 diagnostic: anjir: bootstrap.toml: schema must be the integer 1
   ```

   **Fix disposition:** no further change for the reported defect.

5. **major in round 2, closed — Finding 2: URI metacharacters in served paths.** **`anjirlib/core/db.py:340–363`; `anjirlib/core/config_store.py:140–160`; `tests/test_config_so2a.py:test_q09_readonly`**.

   Both state-reader URI sites and both config-reader URI sites now use lexical abspath plus percent-encoding, before appending read-only parameters. The q09 additions use `#`, `?` and `%41` directories, compare writable/read-only effective hashes and directory inventories, and exercise the config read under read-only directory permissions. No filesystem resolve was introduced.

   Evidence read: q09 RED/GREEN records and M8-2a/M8-2b diffs/logs. The mutants revert the state-helper construction and config-reader construction respectively and are killed; these are grouped-site mutations, not independent proof of every fallback branch. My probe independently opened real writable and read-only served connections successfully under all three names on both interpreters (`uri <name> True`).

   **Fix disposition:** no further change for the reported defect.

6. **major in round 2, closed — Finding 3: automatic-import S lost after explicit repair.** **`anjirlib/core/config_store.py:101–114,230–245`; `anjirlib/core/db.py:391–403`; `tests/test_config_so2a.py:test_q18_pending_state_migration`**.

   Startup now reads `automatic_import_outcome`, not the latest repair outcome. Selecting the first roster outcome identifies the automatic outcome under the actual initialization invariant: initialization atomically records exactly one outcome before any explicit edit can occur, and subsequent writes append events. Doctor continues to use the latest outcome. An automatic absent/skipped result therefore remains empty-S even after repair.

   The new q18 cases create a second pending state ledger sharing the sibling store after a real forced import, and after skipped-import repair. They assert session names, occupancies, state version and the recorded automatic S/outcome. Evidence read: q18 RED/GREEN records, `probe-after.out`, and M8-3 diff/logs. Reverting startup to the latest outcome is killed by the expected `custom` versus `claude-12345678` assertion. Existing state2 no-remigration coverage remains.

   **Fix disposition:** no further change for the reported defect.

7. **major in round 2, closed — Finding 4: exported DEL is not valid TOML.** **`anjirlib/core/config_codec.py:63–95`; `tests/test_config_so2a.py:test_q19_codec_roundtrip`**.

   The serializer now emits TOML escapes for U+0000–U+001F and U+007F, quotes and backslashes, leaving accepted values unchanged. The added q19 cases exercise nullable seat fields, expertise, legacy nickname/front-matter name and persona, first through write/load and then actual store export/import with equal effective hashes.

   Evidence read: q19 RED/GREEN records and M8-4 diff/logs; restoring JSON quoting is killed by the illegal-DEL front-matter failure. My probe independently roundtripped a seat profile containing both DEL and NUL on both interpreters (`DEL roundtrip: True`).

   **Fix disposition:** no further change for the reported defect.

8. **major in round 2, closed — Finding 5: non-object event detail crashes doctor.** **`anjirlib/core/config_store.py:53–92`; `tests/test_config_so2a.py:test_q10_invalid_store`**.

   `_events` now rejects decoded non-object details before returning a snapshot. Recognized consumed fields are checked: roster-import seats must be a list of strings and skipped-import error must be a string when present. Missing fields retain the existing consumers' documented fallback behavior; no unchecked `.get` on a list remains.

   Added q10 subcases cover valid-JSON scalar/list/string details and wrong consumed-field types through read/effective/doctor/config_show and real CLI entry points, asserting named exit-2 errors and unchanged store bytes. Evidence read: q10 RED/GREEN records and M8-5 diff/logs. Removing both checks is killed by all six subcases. My probe independently produced `AnjirError config.db: config_events 4: detail must be a JSON object, not list`, rather than AttributeError, on both interpreters. Finding 1 above is a separate persisted-metadata validation gap.

   **Fix disposition:** no further change for the reported event-detail defect.

Evidence limits: no whole-suite, installation, network or live-session command was run. Unchanged test modules install `tests/support.py`'s isolation seam, which writes `.devrun/so2/` regardless of incoming TMPDIR; that location is outside this review's allowed writable subtrees. I therefore used contained behavioral probes rather than launching those modules or editing the seam. Supplied Python 3.12 PM evidence records Ran 836 / OK; the supplied Python 3.15 run records the failure described in finding 2. These are not interchangeable gate results. Round-2's accepted class-(a) mutation dispositions are unchanged by this delta, which modifies none of those three modules.

blocking: configuration snapshot reads still fail to validate persisted ordinal types and can escape as TypeError
