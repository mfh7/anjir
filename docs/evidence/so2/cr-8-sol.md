# SO2a code review (Sol) round 8

1. **minor (round-7 finding 2), closed for the reported empty-identifier and leading-zero defects.** Component: portable configuration validation. **`anjirlib/core/config_codec.py:23–29,124,302`; `tests/test_config_so2a.py:635–676`.**

   Fix 13 replaces the permissive suffix with nonempty dot-separated identifiers and rejects leading zeroes in numeric prerelease identifiers while retaining valid `0a` and build `01`. Both base and defaults-manifest call sites still use the shared validator. The new q20 cases exercise malformed portable input, unchanged valid bases and defaults-manifest refusal/acceptance. No further change is required for those specific defects; finding 2 below identifies a separate remaining SemVer acceptance gap.

   **Evidence:** `git log --oneline f5432ea..f3b80ec` shows the round-7 records and Fix 13; `git diff f5432ea..f3b80ec` limits product/test changes to that regex and q20. Independently ran the following commands in the source/test archive under `devrun-review/run/`, with `TMPDIR=<review-root>/devrun-review/tmp`, `GIT_CEILING_DIRECTORIES=<review-root>/devrun-review` and stdin from `/dev/null`:

   ```text
   <interpreter> -B -m unittest discover -s tests -t tests -p test_config_so2a.py
   Python 3.12: Ran 18 tests in 10.954s — OK
   Python 3.15: Ran 18 tests in 10.935s — OK
   <interpreter> -B -m unittest discover -s tests -t tests -p test_paths_so2a.py
   Python 3.12: Ran 6 tests in 2.531s — OK
   Python 3.15: Ran 6 tests in 3.585s — OK
   python3 -B -m unittest discover -s tests -t tests -p test_config_cli_so2a.py -k test_q26_command_matrix
   Ran 1 test in 0.438s — OK
   ```

   Logs: `devrun-review/test_config_so2a{312,315}.out`, `test_paths_so2a{312,315}.out`, `test_config_cli_so2a315.out`. Supplied developer and independent PM mutation evidence distinguishes numeric leading-zero rejection, valid digit-first alphanumeric acceptance and the defaults-manifest check: `devrun-facts/fix-13-mutation.txt`, `fix-13/pm/mut.diff`, `mut.err`, `steps.txt`. PM P13-1/P13-2/P13-3 each fail q20 on both interpreters; restoration equality is recorded. `rg -n '^Ran |^OK$|unclosed database' devrun-facts/fix-13/pm/py312.err devrun-facts/fix-13/pm/py315.err` reports 836/OK on both, with no unclosed-database match. `pm/frozen.out` reports 15 byte-identical frozen items. These whole-suite results are supplied evidence, not reviewer reruns.

   Reopened the whole `cab0e5c..f3b80ec` slice against the intent, spec revision 3, plan revision 2, later SO/SO2a decisions and PM dispositions. Review boundary: spec §1/process §2.1—honest malformed installation input, concurrent startup/edit/bind, interrupted migration, SQLite/I/O errors, sandboxed reads and accidental harness writes; not adversarial authentication. Re-examined snapshot consistency, state→config lock order/removal guards, automatic-import provenance, pending migration, bootstrap/path consumers, defaults/codec, effective selection/hash, CLI/API/doctor and operational/PI1 invariants, including fixture conversions. Task 12 release/documentation remains expressly subsequent to code review and QA.

   Additional Python 3.15 module commands in the same scratch environment: `-p test_migration_so.py` ran 4/OK; `-p test_api.py` ran 58/OK. `-p test_occupancy.py` ran 34 with one failure, and `-p 'test_pi*.py'` ran 15 with one failure: both failures were frozen-verifier calls requiring Git history absent from this archive (`fatal: not a git repository`), not product assertions. Those two runs are not claimed as passing gates. Logs are `devrun-review/test_{migration_so,api,occupancy,piall}315.out`. No whole suite was run.

2. **minor — SemVer digit fragments still admit non-ASCII digits.** Component: portable configuration validation. **`anjirlib/core/config_codec.py:24–27`; `tests/test_config_so2a.py:635–676`.**

   Python's `\d` includes Unicode decimal digits. The new prerelease alternatives consequently accept `1.2.3-١a` and `1.2.3-1٢`, although SemVer identifiers permit only ASCII `[0-9A-Za-z-]`. The core pattern likewise accepts `1٢.2.3`. These invalid versions survive portable export/reimport and are accepted as defaults-manifest versions. The suffix cases are newly admitted by Fix 13; the core issue predates it. Current q20 and the supplied mutants cover ASCII neighbours only. This remains non-blocking: it accepts malformed metadata but does not bypass authority, references or removal guards.

   **Evidence:** ran both commands from the review root:

   ```text
   TMPDIR="$PWD/devrun-review/tmp" python3 -B devrun-review/probe_semver.py < /dev/null
   TMPDIR="$PWD/devrun-review/tmp" ~/.anjir/venv/bin/python -B devrun-review/probe_semver.py < /dev/null
   ```

   Both produced:

   ```text
   portable accepted: 'custom@1.2.3-\u0661a'
   defaults accepted: '1.2.3-\u0661a'
   portable accepted: 'custom@1.2.3-1\u0662'
   defaults accepted: '1.2.3-1\u0662'
   portable accepted: 'custom@1\u0662.2.3'
   defaults accepted: '1\u0662.2.3'
   ```

   The probe writes/loads actual portable directories and calls `_load_manifest(require_version=True)` on UTF-8 manifests, all beneath `devrun-review/`. Logs: `semver312.out`, `semver315.out`.

   **Fix:** replace every SemVer `\d` with `[0-9]` (or compile this shared regex with `re.ASCII`). Extend q20 with Unicode-digit prerelease and core versions through both validation sites, retaining the existing valid ASCII neighbours.

OK
