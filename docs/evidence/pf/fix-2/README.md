# Fix 2 (test only): cr-3 finding 8 — signal verifier crashes when every forwarded signal is inherited ignored

Finding: `docs/evidence/pf/cr-3-sol.md` §"8. Minor — signal verifier still crashes when every forwarded
signal is already ignored" (`tests/test_pf_recorder.py:1575-1584`, particularly `:1583`). Accepted as Fix 2
in `docs/evidence/pf/cr-3-pm-answers.md`. Base commit `a195381`.

## Change

`tests/test_pf_recorder.py`, in the existing method `PFRecorderWiredTest.test_p3_owned_stdin_and_prompt`
(the subTest `case="signal handlers are installed before the start line and restored after"`). No new test
method: the discovered suite count stays 835 and the method inventory is unchanged.

- `observe()` — the original launch body, factored out so the same recording runs twice: it returns
  `(order, expected, rc, err)` with `expected` still derived as *the forwarded signals not already ignored*.
- `verify(order, expected)` — keeps the install-list equality, the restore-list equality and a start-line
  presence assertion, and applies the install-before-start ordering assertion **only when `expected` is
  nonempty** (`tests/test_pf_recorder.py:1590`, `if expected:`). That is the finding's narrowest fix.
- New control as a `subTest` (`case="every forwarded signal inherited as ignored installs and restores
  none"`): it sets each `seat_recorder._SIGNALS` member to `SIG_IGN` around one `observe()` call, restores
  the inherited dispositions in `finally`, then asserts the empty expected set, zero installs, zero
  restores, a printed start line and an actual spawn. The original (non-ignored) case is now its own
  `subTest` too (`case="non-ignored forwarded signals are installed before the start line"`), so both the
  ordinary and the all-ignored path are individually visible in verbose output.
- The start-line assertion `self.assertIn(("start", None), order, ...)` replaces nothing: the ordering
  assertion previously implied it, and with an empty expected set the guard must not become vacuous, so the
  start line is asserted directly.

No product code changed: `git diff a195381.. -- anjirlib anjir.py scripts` is empty (`product-diff.out`).

## Evidence files

| file | what it records |
| --- | --- |
| `baseline.cmd`/`baseline.out` | pre-change full suite: `Ran 835 tests`, `OK` (exit 0) |
| `red.cmd`/`red.out` | control added, guard **not** yet applied: `IndexError: list index out of range` at `expected[-1]`, `FAILED (errors=1)` |
| `green.cmd`/`green.out` | guard applied: `Ran 1 test`, `OK` |
| `mutation.cmd` | the manual mutation (`if expected:` -> `if expected is not None:`), the isolated diff, sha256 before/mutated/after, `cmp: byte-equal` |
| `mutant.out` | mutant probe: `IndexError`, `FAILED (errors=1)` |
| `mutation-restored.out` | restored probe: `Ran 1 test`, `OK` |
| `control-reached.out` | the all-ignored control is actually executed: 14 launches recorded, the last two are the signal case's, exactly one of them with all three forwarded signals `SIG_IGN` -> `CONTROL_REACHED` |
| `ordering-nonvacuity.out` | the kept ordering assertion still fails a mis-ordered event list and a missing start line (`Ran 4 tests`, `OK`) |
| `focused-recorder.cmd`/`.out` | `-p test_pf_recorder.py`: `Ran 6 tests`, `OK` (method count unchanged) |
| `precommit-suite.out` | full suite with the fix: `Ran 835 tests`, `OK` |
| `final-suite-unset.out`, `final-suite-setcfg.out` | the two required final runs on the committed head (`-u CLAUDE_CONFIG_DIR`; `CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg"`): `Ran 835`, `OK` each |
| `traceability.out` | `OK: 10 requirements, 20 criteria, 9 tasks` (exit 0) |
| `product-diff.out` | empty: no product-code change |
| `diff-check.out` | `git diff --check a195381..`: clean (exit 0) |
| `probe.py`, `control.py`, `ordering.py`, `mutation.sh`, `run.sh` | the bounded probe, coverage, non-vacuity and mutation scripts, and the timestamped runner |
| `containment-scan.out` | the manual between-runs containment listing (HOME top level, `/private/tmp` top level, this scratchpad one level down) |

Later reruns of the same gates on the final commit (same commands, same `Ran 835` / `OK` and empty diffs)
stay uncommitted under `.devrun/pf/dev/` as the per-command log; only one run of each gate is stored here.

Every command was bounded with `perl -e 'alarm shift; exec @ARGV' <seconds>` and given `< /dev/null`; each
`.cmd` file carries a UTC start stamp, the bound, the exact command and the exit code. Probes ran with
`HOME="$TMPDIR/suite-home"` and `CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg"`.

Captured output is byte-verbatim except that trailing whitespace is stripped (`run.sh` does it with `sed` at
capture time). unittest's verbose progress line ends with `"... "`, so an unstripped capture makes
`git diff --check` report the evidence files; stripping changes no other character and no line's meaning.

`probe.py ignored` sets every forwarded signal to `SIG_IGN` **in its own subprocess** before importing and
running the verifier, which is how the review reproduced the finding; the in-test control does the same with
`signal.signal` around a single launch, so the ordinary suite is unaffected.

## Containment note

The manual listing in `containment-scan.out` shows paths written outside this copy and TMPDIR during the run
window (2026-10-20 07:20 UTC onward). None of them came from this seat: every command here wrote only under
the copy and `$TMPDIR`, and this seat created no file in `/private/tmp` directly, in `$HOME`, or in any other
tree. The hits belong to the concurrent QA seat and to the harnesses driving both seats
(`launch-notes.md`, `launch-pf-fix2.cmd`, `qa-pf-1*`, `astra-qa-pf-1*`, `dsf-dev-pf-fix2*`, `pi-sessions`,
`/private/tmp/px8-d8`, `/private/tmp/cc-socks`, `/private/tmp/zeb_def_ipc_8705`, `/private/tmp/oldq.txt`,
`/private/tmp/*_cot.txt`, `~/.claude`, `~/.claude-b`, `~/.codex`, `~/.anjir`, `~/.tmux`, `~/.DS_Store`).
This is the pm's ownership call to confirm; it is recorded here as the developer's observation, not as an
attribution.

## Mutation and restore

Mutation target: the added guard. Edit: `if expected:` -> `if expected is not None:` (a guard that always
fires, since `expected` is a list). Focused command: `probe.py` (the wired verifier method). Expected
failure: the all-ignored control reaches the ordering assertion and raises `IndexError`. Revert: byte copy
of a backup taken before the edit, inside the script plus a `trap ... EXIT`. Passing rerun: `mutation-restored.out`.

```
# file sha256 before:  96b860ea42832de42cc0bda80c7606ea7bc0978e44b426da89e7f4279d80385d
# file sha256 mutated: 4b5c664dca9573640eb644aecb0368634e8021d1bb2e9fa7e717e1b4b8c6c796
# file sha256 after restore: 96b860ea42832de42cc0bda80c7606ea7bc0978e44b426da89e7f4279d80385d
mutant_rc=1 restored_rc=0 cmp: byte-equal
```
