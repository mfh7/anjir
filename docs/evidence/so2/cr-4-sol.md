# SO2a code review (Sol) round 4

Review boundary: installation configuration, honest malformed input and I/O failures, concurrent opens/edits, interrupted migration, sandboxed reads, accidental harness writes, and preserved routing/PI1 behavior (spec §1; process §2.1). Reviewed `614157a..5628342` and the whole slice `cab0e5c..5628342` against intent revision 4, spec revision 3, plan revision 2 and the later SO/SO2a decision rows. Developer: `kenari/deepseek-v4-1-flash`, not this reviewer's model. Plan Task 12 explicitly follows code review and QA; its pending documentation/release work is not a finding at this boundary.

1. **major — Configuration connection-open failures escape the promised exit-2 configuration boundary.** Component: configuration-store startup/error handling. **`anjirlib/core/config_store.py:465–467`**, surfaced through **`anjirlib/cli/main.py:893–895`**.

   `ensure` opens config.db before entering its SQLite-error handler. If that open fails, the raw `sqlite3.OperationalError` escapes rather than becoming an `AnjirError(2)` naming config.db. The generic CLI handler consequently returns **1**, with only `anjir: unable to open database file`. This is a slice-introduced configuration failure, not the pre-existing handling of state.db. Spec §3.2 explicitly requires ordinary configuration SQLite/I/O failures to become exit-2 diagnostics naming config.db; plan Task 4 repeats that obligation.

   A real malformed installation reproduces it without permission tricks: initialize a valid installation, close it, replace its config.db file with a directory, and open it again. The served state remains valid. This is within honest malformed installation/I/O handling, not an adversarial-process requirement.

   **Evidence:** `devrun-review/probe_io.py` creates all fixtures under the supplied TMPDIR, sets isolated HOME/ANJIR_HOME/ANJIR_DB, initializes and closes the store, replaces config.db with a directory, and exercises direct startup and the actual generic CLI entry point. Ran:

   ```sh
   TMPDIR="$PWD/devrun-review/tmp" PYTHONPATH="$PWD" python3 -B devrun-review/probe_io.py < /dev/null > devrun-review/io315.out 2>&1
   TMPDIR="$PWD/devrun-review/tmp" PYTHONPATH="$PWD" ~/.anjir/venv/bin/python -B devrun-review/probe_io.py < /dev/null > devrun-review/io312.out 2>&1
   ```

   Both outputs:

   ```text
   startup: OperationalError None unable to open database file
   register: 1 'anjir: unable to open database file\n' ''
   ```

   **Fix:** include configuration connection creation in `ensure`'s named SQLite-error boundary, with conditional cleanup when connection creation did not succeed. Preserve state error handling and do not create a fallback configuration elsewhere. Extend q10/q09 with a real config.db open failure and assert direct startup raises `AnjirError(2)`, the generic CLI returns 2 with one config.db diagnostic and empty stdout, and the served store is not mutated. A focused mutant moving the open back outside the handler should fail that regression.

2. **major in round 3, closed — Finding 1: persisted entity column types.** **`anjirlib/core/config_store.py:122–167`; `tests/test_config_so2a.py:1543–1626`**.

   `_check_entity_columns` now precedes JSON decoding, duplicate-key construction and sorting. It rejects text/fractional/negative ordinals, wrong-typed text metadata and nonnumeric timestamps with the named exit-2 boundary. The nine q10 metadata cases cover store/effective/doctor/API and actual CLI entry points, including unchanged store bytes. PM mutants M9-1 and M9-2 fail on the intended validation assertions and record restored hashes. The reported ordinal defect is closed; finding 1 above is a separate connection-open boundary.

   **Independent execution evidence:** copied the source/test support needed for the module to `devrun-review/run/`, so the isolation seam's `.devrun/so2/` writes also remain inside the allowed scratch subtree. From that scratch copy, ran each interpreter with `TMPDIR` set to `devrun-review/tmp`:

   ```text
   python3 -B -m unittest discover -s tests -t tests -p 'test_config_so2a.py' < /dev/null
   Ran 18 tests in 13.312s
   OK

   ~/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p 'test_config_so2a.py' < /dev/null
   Ran 18 tests in 10.583s
   OK
   ```

   Full logs: `devrun-review/config315.out`, `devrun-review/config312.out`. No whole suite was run by this reviewer. **Fix disposition:** no further change for the reported column-type defect.

3. **minor in round 3, closed — Finding 2/P1: CLI-owned connection lifetime.** **`anjirlib/cli/main.py:776–891`; `tests/test_config_cli_so2a.py:526–591`**.

   The generic command connection is now enclosed in `try/finally`; the other owned CLI connections have corresponding cleanup after their consumers finish, including the long-running relay. The config subtree retains its own cleanup. The deterministic q26 regression records real connections and checks closure on generic success/error, doctor and config reads, rather than relying on collection warnings on Python 3.12. Its one-product-diagnostic assertion is not weakened. The related reader-error and hook cleanup changes preserve ownership and exception behavior.

   **Evidence:** PM `mut-M9-3.log` fails on both interpreters with `['register']: main returned with 1 unclosed connection(s)` and records restored bytes. PM clean gate logs report 836/OK on each interpreter and no `unclosed database` warnings. This is supplied whole-suite evidence, not my own suite run. **Fix disposition:** no further change for P1.

4. **minor in round 3, closed — Finding 3/P2: lock-order oracle.** **`tests/test_config_so2a.py:132–163,2906–2946`; `anjirlib/core/config_store.py:699–718`**.

   The child proxy signals immediately before the engine's state BEGIN and waits there. The parent's config-lock probe consequently runs after the preliminary config-version connection has closed, rather than racing that connection's startup/teardown. The production order remains state→config. Retrying a transient probe does not admit a retained config lock: the child is paused for both attempts. Bind/removal outcome and bounded cleanup remain asserted.

   **Evidence:** independent 18-method runs above include q23. PM `mut-M9-4.log` kills reversed order with `removal held the config lock while acquiring the state lock (config->state): database is locked`, and records restored hashes. **Fix disposition:** no further change for P2.

5. **closed remains closed — Round-3 item 4 / round-2 finding 1: restore bootstrap boundary.** **`anjirlib/cli/main.py:507–520`; `tests/test_paths_so2a.py:test_q02_validation`**. Path evaluation remains under the named-error handler and restore retains its authority guard. Fix 9 does not undo that boundary or its regression assertions. **Fix disposition:** none for the reported defect.

6. **closed remains closed — Round-3 item 5 / round-2 finding 2: URI metacharacters.** **`anjirlib/core/db.py:341–367`; `anjirlib/core/config_store.py:170–209`**. Both reader paths still use the percent-encoding helper before URI parameters; no filesystem resolution or literal-path fallback was introduced. The q09 cases run in both independent module runs above. **Fix disposition:** none for the reported defect.

7. **closed remains closed — Round-3 item 6 / round-2 finding 3: automatic migration S after explicit repair.** **`anjirlib/core/config_store.py:101–114,278–288`; `anjirlib/core/db.py:398–410`**. Startup continues to consume the first automatic import outcome, while doctor consumes the latest outcome. q18's second-pending-ledger cases remain and run in the independent module executions. **Fix disposition:** none for the reported defect.

8. **closed remains closed — Round-3 item 7 / round-2 finding 4: exported DEL.** **`anjirlib/core/config_codec.py:63–95`**. TOML-specific control-character escaping remains; q19's codec and store roundtrips run on both interpreters above. **Fix disposition:** none for the reported defect.

9. **closed remains closed — Round-3 item 8 / round-2 finding 5: non-object event detail.** **`anjirlib/core/config_store.py:53–92`**. Object-shape and consumed-field checks remain before returning events. q10 still exercises corrupt event details across the read surfaces and runs in both independent module executions. **Fix disposition:** none for the reported defect.

10. **P3 disposition — no new slice finding from the 102 unclosed-file warnings.** **`devrun-facts/fix-9/pm/py315.err`; representative sites `tests/test_cli.py:225–227`, `tests/test_handover.py:1061`**.

    Independently parsed the gate log: 102 warnings resolve to 26 distinct test file:line sites. For every site, compared the following source expression with `git show cab0e5c:<test-file>`; all 26 expressions exist in the base. These are test-owned temporary `open(...).read()/write()` or `json.load(open(...))` expressions, including the existing scanner loop reading source files. Reading additional slice test files in that loop can increase the warning count; it does not introduce a new retained handle or product allocation site.

    Unlike P1's cyclic SQLite connection, these expressions retain no file handle after the expression completes on these CPython gate interpreters. Their warnings are emitted at those test expressions, not deferred into an unrelated command's captured stderr. The log attributes none of the 102 to slice production code or the new q26 captured command diagnostics. An explicitly enclosing capture at an offending expression could capture its own warning; that is not evidence of P1-style contamination here. Existing file-resource hygiene should not be described as warning-free, but these records do not establish a new configuration regression or a reason to weaken q26. **Fix disposition:** no slice fix required by this observation.

blocking: config-store startup connection-open failures bypass the required named exit-2 error boundary
