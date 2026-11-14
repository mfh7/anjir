# SO2a code review (Sol) round 7

1. **minor (round-6 finding 2), closed — Abbreviation tests now distinguish parser refusal from authority refusal.** Component: configuration CLI regression tests. **`tests/test_config_cli_so2a.py:403–410`; `anjirlib/cli/config.py:39–73`.**

   The added assertions call the same `_grammar()` used by dispatch and require `_Usage` independently for `show --j`, `import DIR --rep`, and `import-roster --for`. These assertions do not enter the write handler, so a non-TTY authority refusal cannot satisfy them. The existing command-level output, stdin and no-initialization assertions remain intact. `git diff 524090a..f5432ea` contains this test-only change and the round-6 records; no production behavior changes.

   **Evidence:** independently ran in `devrun-review/run/`, a source/test copy keeping test-generated `.devrun/so2/` files inside permitted scratch. Each command had `TMPDIR=<review-root>/devrun-review/tmp`, `GIT_CEILING_DIRECTORIES=<review-root>/devrun-review` and stdin redirected from `/dev/null`:

   ```text
   <interpreter> -B -m unittest discover -s tests -t tests -p test_config_cli_so2a.py -k test_q26_command_matrix
   python3 (3.15): Ran 1 test in 0.350s — OK
   managed Python (3.12): Ran 1 test in 0.353s — OK
   ```

   Independently enabled `allow_abbrev=True` on **import alone**, then on **import-roster alone**, in the scratch production module. The same focused command failed on both interpreters for each mutant:

   ```text
   import only: parser_refusal=['config', 'import', 'DIR', '--rep']
   import-roster only: parser_refusal=['config', 'import-roster', '--for']
   Each run: AssertionError: _Usage not raised; Ran 1 test; FAILED (failures=1)
   ```

   Logs: `devrun-review/q26.out`, `import-mut.out`, `roster-mut.out`. Restored the scratch module from the reviewed source; `cmp anjirlib/cli/config.py devrun-review/run/anjirlib/cli/config.py` exited 0. Restored q26 on 3.15: `Ran 1 test in 0.419s — OK` (`reruns.out`). Supplied independent PM evidence agrees: `devrun-facts/fix-12/pm/mut.err` identifies the corresponding parser-refusal failure for each of the four runs; `steps.txt` records restoration equality and fresh-clone gates of 836/OK on both interpreters, with zero unclosed-database warnings. Those whole-suite gates are supplied evidence, not reviewer reruns.

   Reopened the entire `cab0e5c..f5432ea` slice against the intent, spec revision 3, plan revision 2, SO/SO2a decisions and PM dispositions. Review boundary: spec §1/process §2.1 installation configuration under honest malformed input, concurrent startup/edit/bind, interrupted migration, SQLite/I/O failures, sandboxed reads and accidental harness writes—not adversarial authentication. Re-examined store snapshots and state→config locking/removal guards, automatic-import provenance and pending migration, bootstrap/path consumers, codec/defaults, effective selection/hash, CLI/API/doctor, operational/PI1 invariants and fixture conversions. Plan Task 12 explicitly follows code review and QA; its release/documentation work is not a missing developer deliverable at this boundary.

   Additional independent module checks:

   ```text
   <interpreter> -B -m unittest discover -s tests -t tests -p test_config_so2a.py
   3.15: Ran 18 tests in 15.677s — OK
   3.12: Ran 18 tests in 10.306s — OK
   <interpreter> -B -m unittest discover -s tests -t tests -p test_paths_so2a.py
   3.15: Ran 6 tests in 3.362s — OK
   3.12: Ran 6 tests in 2.921s — OK
   ```

   Logs: `config315.out`, `paths315.out`, `reruns.out`. An initial run of the CLI module in the non-Git scratch copy ran six methods but failed q30 because its frozen verifier requires Git history (`fatal: not a git repository`); this is not claimed as a passing CLI-module gate (`cli315.out`). No whole suite was run.

   **Fix disposition:** round-6 finding 2 requires no further change.

2. **minor — The SemVer validator accepts invalid prerelease/build identifiers.** Component: portable configuration validation. **`anjirlib/core/config_codec.py:19–20,107–117,293–294`.**

   The prerelease/build suffix pattern permits arbitrary runs of dots and alphanumerics. It therefore accepts empty dot-separated identifiers and leading zeroes in numeric prerelease identifiers, contrary to the valid-SemVer requirement for bases and default versions in spec §§3.2–3.3. Malformed base metadata survives portable export/reimport instead of being rejected. This does not bypass authority or reference/removal guards and is non-blocking.

   **Evidence:** ran:

   ```text
   TMPDIR="$PWD/devrun-review/tmp" python3 -B devrun-review/probe_validation.py < /dev/null
   accepted portable base: x@1.2.3-01
   accepted portable base: x@1.2.3-..
   accepted portable base: x@1.2.3+a..b
   ```

   The probe validates each seat record, exports it beneath `devrun-review/`, and reads it back through `load_dir`; output is in `devrun-review/validation.out`. Numeric prerelease `01` is invalid, and both other suffixes contain empty identifiers. The shared regex also accepts these versions in a defaults manifest.

   **Fix:** validate nonempty dot-separated SemVer identifiers, forbidding leading zeroes for numeric prerelease identifiers while allowing them in build identifiers. Extend q20's existing malformed-base cases and defaults-version validation with these examples and valid neighboring cases; no dependency is needed.

OK
