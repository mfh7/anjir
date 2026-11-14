# Task 13 — mutation dispositions (process §2.3, row M24, class (b))

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 13 (lines 211–220). The changed executable
modules are `scripts/install.sh` and the new `scripts/anjir-pm-wrapper.sh`; the plan classifies both as
class (b) — "scripts/install.sh, scripts/anjir-pm-wrapper.sh | rendering/install/package boundary; M24"
(`docs/plans/2026-10-18-anjir-px8.md:354`) — and `tests/test_pm_launcher.py` is class (b) as well (`:355`).
Task 13 changes **no** class-(a) module, so there is no mutmut run: this manual table is the whole mutation
evidence, and the new test method is proved load-bearing by the product mutations below.

Driver: `mutate.py` (same shape as the Task-12 driver: save original bytes → assert each anchor occurs
exactly once → apply one edit → bounded focused `U` → restore by file write, never `git checkout` → SHA-256
byte-equality → rerun the identical command). Every run inherits the brief's `TMPDIR`, so all fixture homes,
fake `PATH`s, fake tools and logs live below `/private/tmp/px8-d13`.

Raw runs: `runs/` (`<mutant>.test_pm_launcher.py.mut.{cmd,out,err}`, `.rerun.err`, plus
`runs/SUMMARY-manual.jsonl`). Saved copies of whole source files were deliberately not committed; the
`.saved` byte snapshots were removed after the pass and every restore is recorded as `restore_equal=True`
with the original and restored SHA-256 in `SUMMARY-manual.jsonl`.

## Result

17 independent edits, 17 killed, 0 survivors. Every mutant produced a nonzero run whose failing test names
the removed property (an `AssertionError` naming the aspect), and every rerun of the identical command after
the byte-equal restore exited 0.

`M24-render-only-skips-pm-wrappers` also raises `FileNotFoundError` in two subtests that read the missing
wrapper; the recorded kill is the accompanying named assertion
`AssertionError: False is not true : … was never rendered` (3 named assertion lines in that run), so it is
counted as killed on the assertion, not on the traceback.

## Table

| mutant | row | target | property removed | U command | mutant rc | rerun rc | named assertions | disposition |
| --- | --- | --- | --- | --- | ---: | ---: | ---: | --- |
| `M24-render-only-compiles` | M24 | `scripts/install.sh` | --render-only must return before any compile, provisioning or prerequisite probe | `U test_pm_launcher.py` | 1 | 0 | 1 | killed |
| `M24-render-only-skips-pm-wrappers` | M24 | `scripts/install.sh` | --render-only renders both stateless PM wrappers, executable | `U test_pm_launcher.py` | 1 | 0 | 3 | killed |
| `M24-skip-helper-compile` | M24 | `scripts/install.sh` | a full Mac install compiles the fixed-signature helper from the checkout's C source | `U test_pm_launcher.py` | 1 | 0 | 2 | killed |
| `M24-non-atomic-helper-replace` | M24 | `scripts/install.sh` | the helper is written to a temporary file and atomically renamed into place | `U test_pm_launcher.py` | 1 | 0 | 2 | killed |
| `M24-ignore-compiler-failure` | M24 | `scripts/install.sh` | a compiler failure prevents Mac backend readiness | `U test_pm_launcher.py` | 1 | 0 | 1 | killed |
| `M24-skip-policy-distribution-check` | M24 | `scripts/install.sh` | the policy JSON must be present in the checkout distribution before readiness | `U test_pm_launcher.py` | 1 | 0 | 1 | killed |
| `M24-skip-native-source-distribution-check` | M24 | `scripts/install.sh` | the native C source must be present in the checkout distribution before readiness | `U test_pm_launcher.py` | 1 | 0 | 1 | killed |
| `M24-skip-mac-prerequisite-check` | M24 | `scripts/install.sh` | sandbox-exec/log/cc are required before a Mac install claims readiness | `U test_pm_launcher.py` | 1 | 0 | 3 | killed |
| `M24-accept-any-bwrap-version` | M24 | `scripts/install.sh` | the VPS install requires exactly bwrap 0.12.0 | `U test_pm_launcher.py` | 1 | 0 | 1 | killed |
| `M24-skip-strace-option-probe` | M24 | `scripts/install.sh` | strace must accept -A, -s and --seccomp-bpf on the VPS | `U test_pm_launcher.py` | 1 | 0 | 4 | killed |
| `M24-skip-strace-syscall-probe` | M24 | `scripts/install.sh` | strace must recognize the §7 trace set (openat2 and the metadata families) | `U test_pm_launcher.py` | 1 | 0 | 1 | killed |
| `M24-skip-vps-self-test` | M24 | `scripts/install.sh` | the VPS install runs the backend self-test as this ordinary user | `U test_pm_launcher.py` | 1 | 0 | 2 | killed |
| `M24-install-service` | M24 | `scripts/install.sh` | spec §16: the installer installs no launchd/systemd service | `U test_pm_launcher.py` | 1 | 0 | 3 | killed |
| `M24-kill-live-recorder` | M24 | `scripts/install.sh` | spec §16: an upgrade never kills the recorder or an active run | `U test_pm_launcher.py` | 1 | 0 | 3 | killed |
| `M24-wrapper-bakes-project` | M24 | `scripts/anjir-pm-wrapper.sh` | the PM wrapper carries no per-project value | `U test_pm_launcher.py` | 1 | 0 | 1 | killed |
| `M24-wrapper-drops-args` | M24 | `scripts/anjir-pm-wrapper.sh` | the wrapper forwards the launcher arguments before -- and the harness argv after it unchanged | `U test_pm_launcher.py` | 1 | 0 | 2 | killed |
| `M24-wrapper-reorders-before-and-after` | M24 | `scripts/anjir-pm-wrapper.sh` | the harness argv after -- is forwarded after the launcher arguments, not before them | `U test_pm_launcher.py` | 1 | 0 | 1 | killed |

## Rows and what each edit removes

| Plan row | Independent edits here | Notes |
| --- | ---: | --- |
| M24 (install/wrapper: "compile/network in render-only; skip helper/list/source availability; ignore compiler failure; non-atomic helper replace; wrong bwrap requirement; install service/kill recorder; wrapper bakes project or drops before/after -- args") | 17 | Covers every clause of the M24 row, plus the VPS strace-option and syscall-set probes and the AppArmor/self-test check the Task-13 text requires. |

Two mutants survived the **first** pass — `M24-skip-policy-distribution-check` and
`M24-skip-native-source-distribution-check` — because the single distribution subtest removed only one file
from a checkout that still contained the other, so the surviving sibling check refused the install and the
assertion could not tell which check fired. Disposition: the test was repaired (each case now builds a
partial checkout that has both files and then removes exactly one), the pass was rerun for those two
(`runs/20261021T125510Z-mutate-rerun2.*`: both killed) and the whole 17-mutant table was rerun once more for
a single clean summary (`runs/20261021T125602Z-mutate-final.*`: 17/17 killed). The survivor pair is retained
in `runs/20261021T124922Z-mutate.*` and in `SUMMARY-manual.jsonl` (36 rows for 17 distinct mutants) rather
than being deleted.
