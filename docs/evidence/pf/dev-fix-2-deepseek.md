# DONE — PF Fix 2 (test only): cr-3 finding 8

**Commit:** `c669fdb` — `test(pf): guard the signal-order assertion and add an all-ignored control`
(base `a195381`, branch `pf`, local only, no push).

## Task and test

Fix `docs/evidence/pf/cr-3-sol.md` finding 8 as accepted in `docs/evidence/pf/cr-3-pm-answers.md`: the
signal verifier indexed `expected[-1]` unconditionally, so an environment that inherits every
recorder-forwarded signal as `SIG_IGN` raised `IndexError` instead of checking the recorder.

- **Test method (existing, unchanged name):** `PFRecorderWiredTest.test_p3_owned_stdin_and_prompt`
  (`tests/test_pf_recorder.py:1457`), inside the subTest `case="signal handlers are installed before the
  start line and restored after"` (`:1554`).
- **New subTest (the all-ignored control):** `case="every forwarded signal inherited as ignored installs
  and restores none"` (`:1612`). The ordinary path is now its own subTest too:
  `case="non-ignored forwarded signals are installed before the start line"` (`:1598`).
- **No new test method:** the AST `test_*` inventory of `tests/test_pf_recorder.py` is identical before and
  after (6 methods), the `self.subTest(` call count is unchanged at 102, and the discovered suite count is
  **835** before and after.

## Red (test first, verifier unchanged)

Control added, ordering assertion still unconditional: `IndexError: list index out of range` at
`expected[-1]`, subTest `case='every forwarded signal inherited as ignored installs and restores none'`:

```
IndexError: list index out of range          (docs/evidence/pf/fix-2/red.out:16)
Ran 1 test in 3.404s
FAILED (errors=1)                            (red.out:19,21)
```

## Verifier change

`tests/test_pf_recorder.py:1590` — `if expected:` guards the install-before-start ordering assertion. The
install-list equality, the restore-list equality and a direct start-line assertion
(`self.assertIn(("start", None), order, ...)`, `:1589`) all still run for the empty and nonempty cases; the
ordering assertion runs only when `expected` is nonempty. The launch body was factored into `observe()`
(`:1555`) and the shared assertions into `verify()` (`:1583`) so the control and the ordinary case use the
identical checks.

## Green

```
Ran 1 test in 3.239s
OK                                           (docs/evidence/pf/fix-2/green.out:5,7)
```

Control reachability (`control-reached.out`): 14 recorder launches recorded; the signal case's last two
launches are `launch[12]` (ordinary, dispositions not ignored) and `launch[13]` (`SIGTERM=1 SIGINT=1
SIGHUP=1`), `tail launches=2 all-ignored in tail=1`, `CONTROL_REACHED` — so the new subTest executes and
sees the intended environment, it is not silently skipped.

Ordering assertion non-vacuity (`ordering-nonvacuity.out`): the kept assertion pair passes a correctly
ordered list and fails a mis-ordered list and a missing start line (`Ran 4 tests`, `OK`).

## Mutation and restore

- **Target:** the added guard. **Edit:** `if expected:` -> `if expected is not None:` (a guard that always
  fires). **Focused command:** `probe.py` (the wired verifier method).
- **Mutant:** `IndexError: list index out of range` at the ordering assertion, `FAILED (errors=1)`
  (`mutant.out:16,19,21`).
- **Restore:** byte copy of a pre-edit backup, done inline and again in a `trap ... EXIT`; `cmp: byte-equal`,
  sha256 `96b860ea…385d` before and after, `4b5c664d…c796` mutated.
- **Restored rerun:** `Ran 1 test in 2.754s`, `OK` (`mutation-restored.out:5,7`).
- Record: `docs/evidence/pf/fix-2/mutation.cmd`, `mutation.sh`.

## Final checks (on commit `c669fdb`)

| check | result |
| --- | --- |
| full suite, `env -u CLAUDE_CONFIG_DIR` | `Ran 835 tests`, `OK` (exit 0) — `done-suite-unset.out:343,345` |
| full suite, `CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg"` | `Ran 835 tests`, `OK` (exit 0) — `done-suite-setcfg.out:343,345` |
| traceability | exit 0, `OK: 10 requirements, 20 criteria, 9 tasks` — `done-traceability.out` |
| `git diff --check a195381..` | exit 0, no output — `done-diff-check.out` (0 bytes) |
| `git diff a195381.. -- anjirlib anjir.py scripts` | exit 0, **empty** (0 bytes) — `done-product-diff.out` |
| working tree | only the untracked `BRIEF.md` and this `DONE.md` |

Baseline before any change: `Ran 835 tests in 222.042s`, `OK` (`docs/evidence/pf/fix-2/baseline.out:343,345`).
Focused recorder module with the fix: `Ran 6 tests`, `OK` (`focused-recorder.out`).

All commands were bounded with `perl -e 'alarm shift; exec @ARGV' <seconds>`, given `< /dev/null`, and logged
under `.devrun/pf/dev/` with a UTC start stamp, the bound, the exact command and the exit code (`run.sh`).
Captured evidence is byte-verbatim except that trailing whitespace is stripped at capture time: unittest's
verbose line ends with `"... "`, which would otherwise make `git diff --check` flag the evidence files.

## Writes outside the copy and TMPDIR

**None by this seat.** Check: the manual containment listing in `docs/evidence/pf/fix-2/containment-scan.out`
(`find` for paths newer than 2026-10-20 07:20 UTC over the HOME top level, the `/private/tmp` top level and
this scratchpad one level down), plus the fact that every command I ran was either read-only in the copy or
wrote to the copy or `$TMPDIR`. The listing does contain foreign hits — the concurrent QA seat and the
harnesses driving both seats (`launch-pf-fix2.cmd`, `qa-pf-1*`, `astra-qa-pf-1*`, `dsf-dev-pf-fix2*`,
`pi-sessions`, `/private/tmp/px8-d8`, `/private/tmp/cc-socks`, `/private/tmp/zeb_def_ipc_8705`,
`/private/tmp/oldq.txt`, `/private/tmp/*_cot.txt`, `~/.claude`, `~/.claude-b`, `~/.codex`, `~/.anjir`,
`~/.tmux`, `~/.DS_Store`). I created no file in `/private/tmp` directly, in `$HOME`, or in any other tree;
the pm owns the final attribution of those hits. I did not read `~/work`, `~/.anjir` (only executed
`/Users/user/.anjir/venv/bin/python`), `~/.pi`, `~/.claude`, `~/.codex`, `~/.cache`, or any live session.

## Mistakes in this run

1. **First red attempt was not red.** My first restructure left the ordering assertion applying to the
   ordinary launch only, so the all-ignored control passed and the "red" probe exited 0. I noticed, restored
   the file from git, and restructured so the ordering assertion lives in a shared `verify()` that both
   cases call; only then did the guard removal produce the `IndexError`. The stored `red.out` is from the
   corrected red stage (regenerated from the final green file, so the only difference is the guard).
2. **`git diff --check` failure from my own evidence.** The first committed evidence captured unittest's
   verbose line with its trailing space, so `git diff --check a195381..` failed (2 paths). I fixed `run.sh` to
   strip trailing whitespace at capture, re-derived every stored `.out`, and re-ran the check clean.
3. **Over-broad evidence set, then amended.** I initially committed every rerun (`gate-*`, `postcommit-*`,
   `final2-*`, `verify*`), which is noise beyond the brief's baseline/red/green/mutation/restore set. I removed
   them from the commit and from the tree, kept one run per gate, and amended — the final commit is a single
   `test(pf)` commit with the fix and the evidence. The extra run logs remain uncommitted under `.devrun/pf/dev/`.
4. **Probe fixture bug, fixed.** My non-vacuity probe initially asserted restore order reversed and failed its
   own positive case; the recorder restores in install order, so I corrected the fixture and reran green.
5. **Two probe runs of the signal method were repeated** (`red`/`green` regenerated once) because of item 1;
   only the final pair is stored, with its `.cmd` timestamps.

OK
