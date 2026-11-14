# SO2a code review (Sol) round 6

1. **minor (round-5 finding 2), closed — Abbreviated configuration flags.** Component: configuration CLI grammar. **`anjirlib/cli/config.py:39–73`; `tests/test_config_cli_so2a.py:384–402`.**

   `_Grammar.__init__` now supplies `allow_abbrev=False` to every instance, including the subparsers argparse constructs from this class. Removing the root's redundant argument does not remove its protection. The three incomplete spellings are therefore rejected before dispatch; the full flags retain their existing handlers and authority checks. The implementation closes round-5 finding 2. The regression evidence has the separate limitation in finding 2 below.

   **Evidence:** independently ran, with both `python3` (3.15) and `~/.anjir/venv/bin/python` (3.12):

   ```text
   <interpreter> -B -m unittest discover -s tests -t tests -p 'test_config_cli_so2a.py' -k test_q26_command_matrix < /dev/null
   3.15: Ran 1 test in 0.529s — OK
   3.12: Ran 1 test in 0.389s — OK

   <interpreter> -B -m unittest discover -s tests -t tests -p 'test_config_so2a.py' < /dev/null
   3.15: Ran 18 tests in 18.537s — OK
   3.12: Ran 18 tests in 14.782s — OK

   <interpreter> -B -m unittest discover -s tests -t tests -p 'test_paths_so2a.py' < /dev/null
   3.15: Ran 6 tests in 3.647s — OK
   3.12: Ran 6 tests in 2.531s — OK
   ```

   Commands ran in `devrun-review/run/`, a source/test copy keeping the test seam's `.devrun/so2/` writes inside permitted scratch. `TMPDIR` was the absolute `devrun-review/tmp/`; `GIT_CEILING_DIRECTORIES` was the absolute `devrun-review/`, preventing fixture discovery of the enclosing review repository. Logs are `devrun-review/q26-{315,312}.out`, `config{315,312}.out` and `paths{315,312}.out`. Supplied PM evidence `devrun-facts/fix-11/pm/steps.txt` and `py312.err`/`py315.err` records fresh-clone gates of 836/OK on both interpreters and zero unclosed-database warnings. `mut.diff`/`mut.err` records the broad abbreviation mutant failing q26 on both interpreters; `steps.txt` records equal restored hashes. These whole-suite and PM mutation runs are supplied evidence, not independently rerun gates.

   Review boundary: reopened `cab0e5c..524090a`, as well as the Fix-11 delta, against the intent, spec revision 3, plan revision 2 and later SO/SO2a decisions. The boundary is the spec §1/process §2.1 honest-malformed-input, I/O, concurrent-open/edit, interrupted-migration, sandbox-read and accidental-harness-write model, not adversarial authentication. Reviewed store locking/snapshots/removal guards, bootstrap and migration failure handling, codec/defaults, effective/read surfaces, path consumers, preserved operational/PI1 behavior, and fixture conversions. Plan Task 12's release/documentation work remains after code review and QA; it is not an omitted developer deliverable at this boundary.

   **Fix disposition:** no further production change required for round-5 finding 2.

2. **minor — The new write-flag cases can pass because authority refuses them, not because parsing rejects abbreviations.** Component: configuration CLI regression tests. **`tests/test_config_cli_so2a.py:277–281,394–402`; `devrun-facts/fix-11/DONE.md`, mutation-evidence claims.**

   `_run` defaults to `tty=False`. Consequently, if only `import --rep` or `import-roster --for` regresses to accepted syntax, its write handler returns the terminal-authority refusal: exit 2, one stderr line, empty stdout, no initialization. All assertions in the new malformed-argument loop still pass. The supplied broad mutant is killed by the read arm `show --j`; that does not establish independent coverage of the destructive write flags. This is a test-strength issue, not an unclosed production defect: the current constructor disables abbreviation for those parsers too.

   **Evidence:** in `devrun-review/run/` only, added `allow_abbrev=True` to the `imp = sub.add_parser("import", ...)` and `repair = sub.add_parser("import-roster", ...)` calls, leaving show and the constructor unchanged. Ran the same q26 command above:

   ```text
   3.15: Ran 1 test in 0.390s — OK
   3.12: Ran 1 test in 0.361s — OK
   ```

   Logs: `devrun-review/write-abbrev-mut315.out` and `write-abbrev-mut312.out`. Restored the scratch module from the reviewed source; `cmp anjirlib/cli/config.py devrun-review/run/anjirlib/cli/config.py` exited 0. Restored q26 on 3.15: `Ran 1 test in 0.375s — OK` (`devrun-review/q26-restored315.out`). No reviewed production or test file was edited.

   **Fix:** make each malformed spelling prove a parser refusal before authority/connection handling—for example, poison `protocol.by_user_allowed` and `db.connect` with assertion failures during this loop, or directly assert `_Usage` for each spelling in addition to the CLI assertions. Verify separate mutants enabling abbreviation on import alone and import-roster alone fail. Correct the evidence claim that the existing broad mutant independently proves these two cases.

OK
