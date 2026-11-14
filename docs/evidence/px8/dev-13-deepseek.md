# Task 13 — development completion report

Task 13 of `docs/plans/2026-10-18-anjir-px8.md` **revision 5** (plan lines 211–220): "Render stateless PM
wrappers and install policy/helper prerequisites". Spec `docs/specs/2026-10-17-anjir-px8-design.md` revision 4,
**R14, R19, R20**, **AC18** (§13, §16, §7). Work was done in the writable root only, with scratch under
`TMPDIR=/private/tmp/px8-d13`. Task 14 was not started.

## Commits

| sha | subject |
| --- | --- |
| `509b725` | `feat(px8): install sandbox policy and PM entrypoints` |
| `19748ae` | `docs(px8): Task 13 mutation evidence and recorded choices` |
| *(this commit)* | `docs(px8): Task 13 development report` |

## Plan steps

1. **Failing `test_install_contract` first — done as written.** `InstallContractTest.test_install_contract`
   was added to `tests/test_pm_launcher.py` before any product change and run red:
   `.devrun/px8/dev/20261021T123304Z-U-pm-launcher-red.{cmd,out,err,rc}` →
   `Ran 6 tests`, `FAILED (failures=12, errors=2)`, decisive lines
   `AssertionError: False is not true : …/scripts/anjir-pm-wrapper.sh is missing from the checkout distribution`
   and `…/home/.anjir/bin/anjir-pm-claude was never rendered`.

2. **`scripts/anjir-pm-wrapper.sh` (new) and the `scripts/install.sh` extension — done as written**, with the
   recorded choices below.

   - New template `scripts/anjir-pm-wrapper.sh`, one placeholder `@ANJIR@`, body
     `exec "$ANJIR" pm-launch "$@"`. `install.sh` renders `$HOME/.anjir/bin/anjir-pm-claude` and
     `anjir-pm-pi` from it through `.new` + `mv` at mode 755, immediately after the existing `anjir` wrapper
     render. No per-project value is rendered.
   - `--render-only` returns immediately after the three wrapper renders — before the distribution checks, the
     `uname` branch, every prerequisite probe, `uv` and the compile.
   - The existing unsupported path-character guard is unchanged in behaviour.
   - Full install: checkout-distribution checks for `anjirlib/core/seat-write-list.json` and
     `anjirlib/core/native/seat_sandbox_check.c`; then `uname -s` selects the backend; then the platform
     prerequisite checks; then `uv python install 3.12` + `uv sync`; then the Mac compile
     `cc -O2 -dynamiclib <checkout>/anjirlib/core/native/seat_sandbox_check.c -o <lib>/seat_sandbox_check.dylib.new`
     with a `ctypes` load check of the `.new` file and an atomic `mv` into place; then the `~/.local/bin`
     symlink and `doctor`.
   - VPS full install verifies, never repairs and never elevates: `bwrap --version` compared to the literal
     `0.12.0`, one probe per required strace option (`-A`, `-s`, `--seccomp-bpf`), one whole-set
     `strace -e trace=<§7 set>` probe, and the bwrap self-test in the production shape with a diagnostic that
     names `id -un` and the AppArmor userns sysctl on failure.
   - No service is installed and nothing signals a recorder or run; `launchctl systemctl service kill killall
     pkill sudo curl wget pip pip3 npm apt apt-get git` are asserted absent from the recorded argv.

3. **`U test_pm_launcher.py`, mutations, `S` (858), frozen checks — done as written.** See the tables below.

4. **Host: both.** Only the Mac developer steps were done here, as the brief requires; the VPS commands for the
   pm are in §"VPS commands". Real disposable installations (Tasks 16/17) and production installation
   (Task 18) were not attempted and are not claimed from doubles.

Recorded choices and every re-recorded plan anchor: `docs/evidence/px8/dev-13-mutation/plan-ambiguities.md`
and `anchors.txt`. They stay consistent with `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` …
`dev-12-mutation/plan-ambiguities.md`; in particular Task 12's per-session `ANJIR_CLAUDE_COMMAND` script
(`<anjir-home>/bin/anjir-pm-claude-<run id>.sh`) is unchanged and is what keeps the shared wrapper stateless.
Two plan anchors no longer match this tree and are recorded rather than silently followed: the plan's
`scripts/install.sh:14-24` is now the wrapper render (`:14-17`) plus the post-render body (`:18-24`), and
`pyproject.toml:10` (`package = false`) is `pyproject.toml:9`.

## Method identity

| test file | before `f0c12a0` | after | delta |
| --- | ---: | ---: | ---: |
| `tests/test_pm_launcher.py` | 5 | 6 | +1 |
| discovered suite | 857 | 858 | +1 |

`test_install_contract` is the only added method (`InstallContractTest`); no existing method was renamed,
deleted or repurposed. Source: `docs/evidence/px8/dev-13-mutation/methods.txt`.

## Mutation table

`scripts/install.sh` and `scripts/anjir-pm-wrapper.sh` are class (b) in the plan's own table
(`docs/plans/2026-10-18-anjir-px8.md:354`, row **M24**), and `tests/test_pm_launcher.py` is class (b) as well;
Task 13 changes no class-(a) module, so there is no mutmut run and this manual table is the whole mutation
evidence. Driver `docs/evidence/px8/dev-13-mutation/mutate.py` (save bytes → single edit → bounded focused `U`
→ restore by file write → SHA-256 byte equality → identical rerun).

| rows | independent edits | killed | survivors | restores byte-equal | reruns |
| --- | ---: | ---: | ---: | ---: | --- |
| M24 | 17 | 17 | 0 | 17/17 | 17/17 rc 0 |

Coverage: render-only isolation (2), helper compile present/atomic/failure-refusing (3), the two
checkout-distribution checks (2), Mac prerequisite set (1), bwrap version (1), strace options (1), strace
syscall set (1), VPS self-test (1), no service (1), no recorder kill (1), wrapper bakes a project (1), wrapper
drops arguments (1), wrapper reorders before/after `--` (1). Raw runs and the full table:
`docs/evidence/px8/dev-13-mutation/DISPOSITIONS.md` and `runs/` (`SUMMARY-manual.jsonl`,
`runs/20261021T125602Z-mutate-final.*` is the single clean 17/17 pass). All `edits.json` targets match
`git ls-files` byte-exact. No frozen scanner was changed, retargeted or exempted
(`OK: 15 frozen items byte-identical to e0129c1`).

**Survivors and their disposition:** the first pass left two survivors,
`M24-skip-policy-distribution-check` and `M24-skip-native-source-distribution-check`. Cause: the single
distribution subtest removed one file from a checkout that contained neither, so the sibling check refused the
install and the assertion could not attribute the failure. Disposition: the test was repaired (each case now
builds a partial checkout that has both files and then removes exactly one), the two mutants were rerun
(`runs/20261021T125510Z-mutate-rerun2.*`: both killed) and the whole table was rerun for a single clean
summary. The survivor records are retained, not deleted.

## Red → green

| run | record | result |
| --- | --- | --- |
| red (before any product change) | `20261021T123304Z-U-pm-launcher-red` | `Ran 6`, `FAILED (failures=12, errors=2)` |
| green | `20261021T124823Z-U-pm-launcher-green10` (final code shape) | `Ran 6`, `OK`, rc 0 |
| `test_packaging.py` (existing install contract) | `20261021T124518Z-U-packaging` | `Ran 25`, `OK`, rc 0 |
| frozen items | `20261021T132558Z-frozen-final` | `OK: 15 frozen items byte-identical to e0129c1`, rc 0 |

Intermediate green attempts 1–9 and the two test defects they exposed are listed under §Mistakes; each is
retained with its own timestamped record.

## Tests independent of inherited `ANJIR_*`

With `ANJIR_CLAUDE_COMMAND=/fake/inherited-claude-command`, `ANJIR_DB=/fake/inherited/state.db` and
`ANJIR_SEAT_RUN=r-ffffffffffff` in the environment:

| record | command | result |
| --- | --- | --- |
| `20261021T132247Z-P-env-inherit-pm-launcher` | `U test_pm_launcher.py` | `Ran 6`, `OK`, rc 0 |
| `20261021T132247Z-P-env-inherit-packaging` | `U test_packaging.py` | `Ran 25`, `OK`, rc 0 |

(The plan's `U` is `-p <test file>`; `test_install_contract` is a method of `test_pm_launcher.py`, so that file
command is the one that runs it. My first attempt passed `-p test_install_contract.py`, which matches no file
and reported `NO TESTS RAN` rc 5; those files are retained under the `…-NO-TESTS-mistake` names.)

## Final suite

| mode | record | result |
| --- | --- | --- |
| foreground, bounded | `20261021T130139Z-S-858-foreground` | `Ran 858 tests in 364.089s`, `OK`, rc 0 |
| background job of a non-interactive shell, bounded | `20261021T130753Z-S-858-background` (+ copied suite output `…-S-858-background-suite.out`) | `Ran 858 tests in 370.370s`, `OK`, rc 0 |
| baseline before Task 13 | `20261021T120142Z-S-857-baseline` | `Ran 857 tests in 350.770s`, `OK`, rc 0 |

The known `test_seat_runs_process.py::test_s14_signal_forwarding` flake did not occur in any of the three suite
runs or in any of the 60 loop iterations.

## Loops (after the final non-doc change)

Each invocation had its own 180-second `perl` alarm, each loop was its own command, and no aggregate alarm was
used.

| record | loop | result |
| --- | --- | --- |
| `20261021T131421Z-L30-pm-launcher` | `U test_pm_launcher.py` ×30 | 30/30 rc 0 |
| `20261021T131854Z-L30-packaging` | `U test_packaging.py` ×30 | 30/30 rc 0 |

Per-iteration `iter=N rc=R` lines are in the respective `.out` files.

After the loops, the only commits are `19748ae` (only `docs/evidence/px8/dev-13-mutation/**`) and this report
(only `DONE.md`); the proof is
`git diff --name-only 509b725..HEAD | grep -v -E "^(DONE\.md|docs/evidence/)"` → no output
(`.devrun/px8/dev/20261021T132547Z-Z-final-check.out`), so no new loops or suite were required.

## Process and `/private/tmp` checks

- **First recorded command:** the `/private/tmp` snapshot `.devrun/px8/dev/00-tmp-snapshot.txt` (532 lines,
  checked non-empty) covering the names directly under `/private/tmp` and the contents of `/private/tmp/anjir`,
  `/private/tmp/anjir-ctl` and `/private/tmp/anjir-runner-501`, taken with `ls -1A` (macOS-safe; no BSD
  `find -printf`).
- **Final comparison:** `.devrun/px8/dev/20261021T132547Z-Z-final-check.out`,
  `20261021T132147Z-Z-tmp-diff.out` and the exact name delta
  `20261021T133000Z-Z-tmp-name-delta.out` (`comm -13` / `comm -23` over the sorted name lists). No name was
  removed. **Two** names were added directly under `/private/tmp`: `zeb_def_ipc_73850` and
  `zeb_def_ipc_5184`. Both are AF_UNIX sockets owned by other host tooling (`ls -ldT` shows `srwxr-xr-x` and
  mtimes 19:25:17 and 20:25:49, matching the ~298 pre-existing `zeb_def_ipc_*` entries in the snapshot), and
  this run's fixtures live only under `/private/tmp/px8-d13`, never directly under `/private/tmp`. Per the
  brief they are recorded, not removed. `/private/tmp/anjir`, `/private/tmp/anjir-ctl` (still absent) and
  `/private/tmp/anjir-runner-501` are unchanged, and `/private/tmp/px8-d13` keeps its name.
- **Fixture processes:** `pgrep -fl "$TMPDIR"` and `pgrep -fl px8-d13` both empty after the suite, after every
  mutation pass and at the end (`20261021T132147Z-Z-process-and-tmp-check.out`,
  `20261021T132547Z-Z-final-check.out`). Every test that starts a process stops and waits for it
  (`subprocess.run` with `timeout`, `Popen.wait(timeout=…)`); the installer runs are `subprocess.run` with a
  120 s bound.
- **No real tool ran:** no compiler, `uv`, `sandbox-exec`, `bwrap`, `strace`, `anjir`, `pi`, `claude`, `codex`,
  tmux, launchd/systemd tool or real terminal was started by any test; the installer was driven with a closed
  fake `PATH` (recording doubles plus a curated symlink directory and no `/usr/bin` or `/bin`), so a tool meant
  to be missing is genuinely unresolvable. No network, no install, no `ssh`, no `sudo`, no `git` remote action.
  The single `subprocess` that runs the real CLI is `anjir.py --version` from an unrelated cwd — a pure
  version print, no database, no network.
- **TMPDIR contents:** `.devrun/px8/dev/20261021T132230Z-Z-tmpdir-contents.out`. This run created only
  `S-858-background.out`, `checkanchors.py`, `h.py`, `head.py`, `head13.py`, `summ.py`, `disp.py`,
  `disp.md`, `paths.py` and the per-test fixture directories (all removed by their tests); `jiti/` and
  `node-compile-cache/` pre-date the run.
- **Writes outside the copy and TMPDIR: none.** Evidence:
  `20261021T132200Z-Z-writes-outside-check.out` (`git status --porcelain` shows only the untracked seat brief
  `BRIEF.md` and, at that moment, the evidence directory; `find -newer` over the copy lists only planned files,
  the evidence tree and `__pycache__` byte-cache files that Python wrote inside the copy). No `/tmp` or
  `/private/tmp` path outside `TMPDIR` was a write target, and the snapshot comparison above shows no new
  directory created by this run.

## VPS commands for the pm

Task 13 is host both; this seat completed only the Mac/developer steps. From the authorized VPS task clone at
`509b725` (or later), as `dev`, with the pm-provisioned short outside-git `TMPDIR` and the VPS interpreter in
`PY`:

```sh
perl -e 'alarm shift; exec @ARGV' 180 "$PY" -B -m unittest discover -s tests -t tests -p test_pm_launcher.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 "$PY" -B -m unittest discover -s tests -t tests -p test_packaging.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 "$PY" -B scripts/verify_frozen_items.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 900 "$PY" -B -m unittest discover -s tests -t tests < /dev/null
sh -c 'perl -e '"'"'alarm shift; exec @ARGV'"'"' 900 "$PY" -B -m unittest discover -s tests -t tests > "$TMPDIR/S-858-vps-background.out" 2>&1 < /dev/null & pid=$!; wait "$pid"'
```

Expect the two focused files and the frozen check green, then `Ran 858 tests` / `OK` foreground and background.
The pm must also run the two mandated 30× loops with a per-invocation alarm, and the host process/`/tmp` checks.
The VPS branch of `install.sh` is the one the Linux suite exercises in-process; a **real** disposable install,
the AppArmor/userns and self-test observations, and the recorder-survives-upgrade check remain Tasks 16/17/18
and were not claimed here.

## Mistakes in this run

1. **Two test drafts used a PATH prefix that fell through to the host `/usr/bin`.** The first drafts asserted
   "a missing `sandbox-exec` refuses" by deleting the double while `/usr/bin` was still on the path, so the
   real host tool was found and the case could not fail. Fixed by building a *closed* PATH (curated symlinks
   only, no `/usr/bin`), which is also the only way "no compiler/uv/prerequisite execution" is really tested.
   Green attempts 1–3 are the evidence.
2. **A test-only `PX8_PLATFORM` environment variable was briefly added to `install.sh`.** That would have been
   a production test hook; it was removed and the test now pins the installer's real seam with a recording
   `uname` double. Green attempts 4–5 record the change.
3. **Two subtests asserted things the code does not (and should not) do**: that the two PM wrappers must have
   different bodies (they are one template — the family comes from the argv), and that the helper compile must
   precede `uv sync` (it cannot: the load check needs the provisioned interpreter). Both were replaced with the
   properties the plan actually requires (separate files, and `uv` before `cc` plus readiness steps skipped on
   failure). Green attempts 6–7.
4. **The first distribution-check subtest could not attribute its failure** (it removed one file from a
   checkout that had neither), which is why two M24 mutants survived the first mutation pass. Repaired and
   re-mutated; both survivors are retained in the raw evidence (see §Mutation table).
5. **A `-p test_install_contract.py` invocation matched no file** and reported `NO TESTS RAN` rc 5 before I
   re-read the plan's `U` definition; the correct `-p test_pm_launcher.py` runs are recorded, and the failed
   attempt is kept under `…-NO-TESTS-mistake` names.
6. **Four shell attempts edited the test file's tail incorrectly** while re-writing it (`head -N` off by one to
   four lines), which truncated the last lines of `tests/test_pm_launcher.py`; each was caught immediately with
   `git diff`/`tail` and repaired with `git checkout -- tests/test_pm_launcher.py` before any commit, so no
   truncated state was ever committed or mutated.
7. **`.saved` byte snapshots from the mutation driver were removed after the pass** rather than committed, to
   honour "raw runs only; do not commit saved copies of whole source files". Every restore is still recorded as
   `restore_equal=True` with both SHA-256 values in `SUMMARY-manual.jsonl`, and the tree's own hashes after the
   pass match `HEAD`.

OK
