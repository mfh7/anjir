# PX8 Task 4 mutation evidence and survivor dispositions

Plan `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 4 ("Prove VPS prerequisites, self-test and namespace
completion"). Spec revision 4. Command: `U test_seat_sandbox.py` = `"$PY" -B -m unittest discover -s tests -t
tests -p test_seat_sandbox.py`, `PY=/Users/user/.anjir/venv/bin/python` 3.12.14.

## 1. Classification (process §2.3)

| Changed module | Class | Reason |
| --- | --- | --- |
| `anjirlib/core/seat_sandbox.py` | **(b)** | The plan's own table (line 338) puts this module on the "native compile/process/backend boundary; M5–M13, M21" row. Task 4's new code starts a bwrap process (`complete_vps` polls a backend object), signals a process group and probes host tool options, so the test file is not in-process-only. |
| `tests/test_seat_sandbox.py` | **(b)** | Plan line 348: "compiled helper/backend/fixture process assertions; M5–M13". |

No class-(a) module is touched by Task 4 (the plan's class-(a) set at lines 328–332 is `db.py`, `seat_runs.py`,
`context.py`, `refresh.py`), so **no mutmut run is required and none was made**. Only the manual (b) table applies.
The `[tool.mutmut]` blocks in the plan are Task 1's, and no Task-4 step names a mutmut block.

## 2. Manual table: 29 independent mutants, 29 killed, 0 survived

Driver `mutate.py` (copied here), edit list `edits-final.json`, final round `round-4/SUMMARY.jsonl` (copied here
as `SUMMARY.jsonl`). Per
mutant: save bytes → apply each edit (each anchor asserted to occur exactly once) → `U test_seat_sandbox.py` →
restore by file write (**never** `git checkout`) → identical rerun.

**29/29 restores byte-identical; 29/29 reruns exit 0; 29/29 kills name a property** (a named `AssertionError` or
`AnjirError`, never an unrelated traceback and never a bare hang).

| Mutant | Plan row | Edit | Required failure (observed) |
| --- | --- | --- | --- |
| `M13a-skip-family-check` | M13 | the missing-family refusal is skipped (`if False`) | `AssertionError: None is not an instance of AnjirError` (the open/family matrix) |
| `M13b-omit-openat2-requirement` | M13 | `openat2` family accepts `openat` | `AssertionError: None is not an instance of AnjirError` |
| `M13c-omit-execve-requirement` | M13 | `execve` family accepts `openat` | `AssertionError: None is not an instance of AnjirError` |
| `M13d-omit-s4096-option` | M13 | `-s` dropped from the required option probes | `AssertionError: None is not an instance of AnjirError` |
| `M13e-omit-A-option` | M13 | `-A` dropped from the required option probes | `AssertionError: None is not an instance of AnjirError` |
| `M13f-omit-seccomp-option` | M13 | `--seccomp-bpf` dropped | `AssertionError: None is not an instance of AnjirError` |
| `M13g-silent-legacy-names` | M13 | unsupported legacy names are not printed | `AssertionError: 'creat' not found in ''` |
| `M13h-first-child-exit-as-leader` | M13 | the first `execve` pid becomes the leader, ignoring argv | `AssertionError: 702 is not None` (the unrelated `sh` child) |
| `M13i-ignore-killed-line` | M13 | `+++ killed by` no longer terminal | `AssertionError: Tuples differ: (None, False) != (700, True)` |
| `M13j-initial-trace-append` | M13 | the initial self-test trace passes `append=True` | `AssertionError: '-A' unexpectedly found in ['/usr/bin/bwrap', '--ro-bind', '/', '/', '--bind', '/dev', …]` |
| `M13k-marker-without-append` | M13 | the marker probe passes `append=False` | `AssertionError: '-A' not found in ['/usr/bin/bwrap', '--ro-bind', '/', '/', '--bind', '/dev', '/dev', …]` |
| `M13l-writable-ctl-bind` | M13 | the control directory is added as a writable bind | `AssertionError: [<the control dir>]` (the no-writable-ctl-bind assertion) |
| `M13m-omit-s4096-in-trace` | M13 | `-s 4096` becomes `-s 32` | `AssertionError: Lists differ: ['-f','-q','-y','-s','32'] != [... '4096']` |
| `M13n-identity-unknown-completes` | M13 | an unidentified run completes with the raw status | `AssertionError: True is not false : no identity means no early completion` |
| `M13o-namespace-alive-completes` | M13 | a live PID namespace completes | `AssertionError: True is not false : a live PID namespace leaves the row active` |
| `M13p-namespace-error-is-gone` | M13 | a namespace-read error is treated as gone | `AssertionError: True is not false : an unprovable namespace is not completion` |
| `M13q-marker-missing-is-failure` | M13 | a missing marker raises instead of being informational | `AnjirError: marker-missing: no traced write of ...` |
| `M13r-marker-profile-not-ctl` | M13 | the Mac marker profile is written without `ctl=True` | `AssertionError: '(with message "anjir:r-cccccccccccc:ctl")' not found in '(version 1)\n(allow default)\n…'` |
| `M13s-marker-ctl-literal-allowed` | M13 | a ctl profile allows the control literal | `AssertionError: '(allow file-write* (literal "<control>"))' unexpectedly found` |
| `M12j-remove-ten-second-bound` | M12 | the VPS bound becomes 60 s | `AssertionError: 1060.0999999999726 != 1010.0 within 6 places : the bound starts at cancellation` |
| `M12k-omit-term` | M12 | the SIGTERM round is skipped | `AssertionError: Lists differ: [('group',500)] != [('group',500),('group',500)]` |
| `M12l-omit-kill` | M12 | SIGKILL escalation is removed | `AssertionError: 'identity' not found in 'the bwrap process did not end after sigkill; the row stays active'` (the identity-stays-active carrier, whose diagnostics must name the identity) |
| `M12m-cancel-timer-only-at-leader-end` | M12 | cancellation no longer starts the bound | `AssertionError: the VPS completion never escalated: no bound, cancellation or SIGKILL path ended the bwrap process` |
| `M10l-vps-refusal-errno-is-eperm` | M10 | the VPS probe expects `EPERM` | `AssertionError: 'EPERM' != 'EROFS'` |
| `M10m-vps-self-test-without-binds` | M10 | the VPS self-test skips `vps_argv` | `AssertionError: Lists differ: ['/usr/bin/python3', <probe>, <json>] != ['--ro-bind', '/', '/', …]` |
| `M10n-vps-capability-not-refused` | M10 | capabilities are not consulted before the probe | `AssertionError: None is not an instance of AnjirError` |
| `M9x-bypass-control-root-for-marker` | M9 | the marker target ignores the effective control root | `AnjirError: control literal … is not inside the control directory …` |
| `M9y-bypass-profile-root` | M9 | `profile_path` ignores `runtime_roots(...).profile_root` | `AssertionError: '…-tmp/anjir/aaaaaaaa/r-000000000000/seat.sb' != '…/run/anjir/aaaaaaaa/r-000000000000/seat.sb'` |
| `M9z-bypass-area-root-for-vps-probe` | M9 | the VPS probe file ignores the run's own area | `AssertionError: False is not true : the multi-line probe source runs from the run's own granted self-test dir` |

Row coverage: **M13 (19)**, **M12 (4)**, **M10 (3)**, **M9 shape (3)**. M13's own list ("omit each required native
syscall family, openat2, execve, -s4096, -A validation independently; choose first child exit instead of execve
pid; use exit_group only or ignore killed line; initial trace append or marker overwrite; writable ctl bind; marker
before namespace gone") is covered one edit at a time. The "marker before namespace gone" edge is pinned by the
Task-8 orchestration that consumes `complete_vps`; Task 4 asserts that `complete_vps` never invokes `marker_probe`
(the clean-tree subtest patches it and requires `probe.called` to be false), so a Task-4 edit cannot reorder it.

### 2.1 Runtime-roots bypass mutants (binding brief rule)

`M9x`/`M9y`/`M9z` bypass the runtime-roots provider, so each carries a **pre-step**: the mutation copy first gets
an inert module constant `MUTANT_SAFE_TMP = os.environ["TMPDIR"]`, and the mutant resolves through it. The driver
applies the pre-step and runs the focused command on it **alone** first; a non-zero result would be recorded as
`PRE-STEP-NOT-INERT` and not counted. Observed: `pre_rc = 0` for all three.

Result: the bypassed writes landed under `$TMPDIR/anjir` and `$TMPDIR/anjir/…` only (see `anjir-checks.txt`).

## 3. Survivor dispositions

**None.** Every one of the 29 mutants is killed by a named assertion, so no disposition class (carry, equivalent,
unreachable) is used and §2.3's sole new-code carry class is not invoked by this task.

## 4. Superseded rounds (retained, not counted)

Under `.devrun/px8/facts/task-4/mutations/round-1` … `round-3`:

| Round | Result | Why not counted |
| --- | --- | --- |
| `round-1` | 26 killed, **1 survived** (`M13c`), 3 `PRE-STEP-NOT-INERT` | `M13c` was a real carrier gap: the missing-family matrix listed only metadata families, so a family the fixture never removed could be widened. The matrix now removes **every** required family (open, chmod, chown, xattr, removexattr, utimes, rename, link, symlink, truncate, unlink, execve, chdir, clone, fork, exit_group). The three M9 pre-steps were not inert because the redirect constant was placed on `PLATFORMS` *before* the module-level `runtime_roots` default text assertions read it; the pre-step moved to a separate `MUTANT_SAFE_TMP` constant. |
| `round-2` | 29 killed | `M9z`'s edit removed the `os.makedirs` that makes its own target, so it died on `FileNotFoundError`, not on a property. The edit keeps the `makedirs` and redirects only the probe file. |
| `round-3` | **29 killed, 0 survived** | All 29 kills name a property. `M12m` initially died on the fake backend's own hang guard; that guard's text is now a named property ("the VPS completion never escalated: no bound, cancellation or SIGKILL path ended the bwrap process"). |
| `round-4` (**final, counted**) | **29 killed, 0 survived** | The re-run on the **committed** tree (`19bbf01`), after the last cosmetic edits (a docstring, a comment, the shared `_bind_pairs` helper moved into the base fixture). 29/29 restores byte-identical, 29/29 reruns exit 0, 29/29 kills carry a named assertion. `SUMMARY.jsonl` is this round. |

## 5. `/private/tmp/anjir` and `/private/tmp/anjir-ctl` checks

`anjir-checks.txt` (copied here). After every round: **0 entries below either production root are newer than this
run's start**, `/private/tmp/anjir-ctl` never existed, and the whole-tree listing hash is unchanged before and after
the final suite (`a5f33f6d…`). The 617 entries under `/private/tmp/anjir` are the pm's 2026-10-17 spike trees
`s24`/`s29`, restored there by an outside actor at 02:14:15Z; no Task-4 fixture name (run id, `aaaaaaaa`, `seat.sb`,
`st.txt`, ctl marker, `probe.py`) exists under either production root.

## 6. Frozen items and traceability

- `"$PY" -B scripts/verify_frozen_items.py` → `OK: 15 frozen items byte-identical to e0129c1`, exit 0.
- `U test_outbox.py` (the frozen F9 whole-suite patch-target scanner) → `Ran 45 tests`, `OK`, exit 0: every seam
  this task patches is a literal attribute name.
