# SO2a code review (Sol) round 5

1. **major (round 4 finding 1), closed — Configuration connection-open error boundary.** Component: configuration-store startup/error handling. **`anjirlib/core/config_store.py:465–513`; `tests/test_config_so2a.py:1628–1662`; `tests/test_notices.py:662–669`.**

   The configuration connection creation and row-factory assignment are now inside the SQLite-error handler that raises the named `AnjirError(2)`. Cleanup is conditional on successful connection creation. The preceding state writability probe and served-sibling selection remain unchanged; the patch introduces no fallback configuration.

   q10 initializes a real installation, replaces config.db with a directory, and exercises both `db.connect` and generic CLI `register`. It asserts exit 2, config.db in the diagnostic, exactly one stderr line, empty stdout, and unchanged served-state bytes after each attempt. This reaches the previously failing open rather than simulating its exception. The authorized notices-fixture change closes the throwaway connection and temporary directory without changing either assertion or the patch-stop ordering.

   **Evidence:** independently ran these single-module commands with both `python3` (3.15) and `~/.anjir/venv/bin/python` (3.12), from a source/test copy under `devrun-review/run/`, with `TMPDIR` under `devrun-review/tmp/`. The nested copy contains the test seam's `.devrun/so2/` writes within the permitted review scratch subtree:

   ```text
   <interpreter> -B -m unittest discover -s tests -t tests -p 'test_config_so2a.py' < /dev/null
   3.15: Ran 18 tests in 15.941s — OK
   3.12: Ran 18 tests in 13.375s — OK

   <interpreter> -B -m unittest discover -s tests -t tests -p 'test_notices.py' < /dev/null
   3.15: Ran 34 tests in 2.463s — OK
   3.12: Ran 34 tests in 1.848s — OK
   ```

   Logs: `devrun-review/config315.out`, `config312.out`, `notices315.out`, `notices312.out`; no `unclosed database` line. Supplied PM evidence `devrun-facts/fix-10/pm/mut-M10-1.log` records the open-outside-handler mutant failing q10 on both interpreters with `sqlite3.OperationalError: unable to open database file`, and identical pre-mutation/restored hashes. The PM's fresh-clone gate logs report 836/OK on each interpreter and zero `unclosed database` lines; these are supplied evidence, not an independently rerun whole suite.

   **Fix disposition:** no further change required for round-4 finding 1. The review also reopened the whole `cab0e5c..c942ca6` slice against the approved intent, spec, plan and later SO/SO2a decisions, within the honest-malformed-input, I/O, migration, concurrency, sandbox and accidental-harness-write boundary. Plan Task 12 remains explicitly after code review and QA; its pending release/documentation work is not a finding at this boundary.

2. **minor — Subcommand parsers still accept abbreviated flags despite the declared strict grammar.** Component: configuration CLI argument validation. **`anjirlib/cli/config.py:51–66`; `tests/test_config_cli_so2a.py:386–398`.**

   `allow_abbrev=False` is set on the root parser but is not inherited by the parsers created with `sub.add_parser`. Consequently `show --j`, `import DIR --rep`, and `import-roster --for` are accepted as `--json`, `--replace`, and `--force`. This contradicts the exact grammar/no-other-flags contract in spec §3.5 and plan Task 9. In particular, an incomplete spelling can select replacement or forced-import behavior. Terminal authority and transaction guards remain enforced, so this is non-blocking.

   **Evidence:** ran:

   ```sh
   HOME="$PWD/devrun-review/tmp" python3 -B -c 'from anjirlib.cli.config import _grammar; print(_grammar().parse_args(["show", "--j"])); print(_grammar().parse_args(["import", "input", "--rep"])); print(_grammar().parse_args(["import-roster", "--for"]))' < /dev/null
   ```

   Output:

   ```text
   Namespace(command='show', json=True)
   Namespace(command='import', directory='input', replace=True)
   Namespace(command='import-roster', path=None, force=True)
   ```

   The existing malformed-argument matrix does not include abbreviated spellings.

   **Fix:** disable abbreviation on every `_Grammar` instance, for example with a constructor default, or pass `allow_abbrev=False` to each subparser. Extend the existing q26 matrix with these spellings and assert exit 2, one stderr diagnostic, empty stdout and no connection initialization.

OK
