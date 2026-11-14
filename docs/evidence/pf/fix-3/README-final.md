# Fix 3, final checks on the committed head

Two commits, base `aebe02b`; `git log -2 --oneline` on this branch names the head commit that carries this file:

| subject | content |
| --- | --- |
| `fix(pf): strip a brief CR only when a consumed LF followed it` | `anjirlib/core/preflight.py`, the two test files, and finding 1's evidence (`README.md`) |
| `test(pf): build the adapter socket fixture under the run's temporary root` | `tests/test_adapters.py`, finding 2's evidence (`README-finding-2.md`), and this file |

| check | result | file |
| --- | --- | --- |
| full suite, `env -u CLAUDE_CONFIG_DIR` | `Ran 835 tests in 231.946s`, `OK` (exit 0); `test_claude_deliver_over_socket ... ok` (line 4), not skipped | `final-suite-unset.out:4,1291,1293` |
| full suite, `CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg"` | `Ran 835 tests in 229.097s`, `OK` (exit 0); `test_claude_deliver_over_socket ... ok` (line 4), not skipped | `final-suite-setcfg.out:4,1291,1293` |
| traceability, spec + plan | exit 0, `OK: 10 requirements, 20 criteria, 9 tasks` | `traceability.out` |
| `git diff --check aebe02b..` | exit 0, no output (0 bytes) | `final-diff-check.out` |
| `git diff aebe02b.. -- anjirlib anjir.py scripts` | only `anjirlib/core/preflight.py` (one hunk in `lint_brief`) | `product-diff.out` |
| pre-commit full suite (finding 1 commit) | `Ran 835 tests`, `OK` | `precommit1-suite.out:343,345` |
| baseline before any change | `Ran 835 tests in 231.759s`, `OK` | `baseline.out:343,345` |
| method inventory | `test_preflight.py` 4 → 4 methods, `test_pf_recorder.py` 6 → 6; subTest call sites 79 → 79 and 104 → 105 (the one new subTest) | `method-count.out` |
| outside-root socket | no `/tmp/anjir-test-*.sock` and no `/private/tmp/anjir-test-*.sock` exists; the suite's socket is under `$TMPDIR` (`laddr=/private/tmp/pf-d3/anjir-test-*.sock` in both final runs) | `outside-check.out` |
| containment listing | `/private/tmp` top level and `$TMPDIR` listing; worktree status only `?? BRIEF.md` | `containment-scan.out` |

Both final suites ran on the working tree whose code equals HEAD's (`code-same-as-runhead.out`:
`git status --porcelain -- anjirlib tests anjir.py scripts` is empty), so the measured code is the committed
code. The only uncommitted paths are `BRIEF.md`, `DONE.md` (the pm moves it into `docs/evidence/pf/`) and this
evidence directory's own capture of that check.

Every command was bounded with `perl -e 'alarm shift; exec @ARGV' <seconds>` and given `< /dev/null`; each
`.cmd` carries a UTC start stamp, the bound, the exact command and the exit code. Captured output is
byte-verbatim except that trailing whitespace is stripped at capture time (`run.sh`).
