# PX8 Task 3 mutation evidence and survivor dispositions

Plan `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 3. Spec revision 4.
Command: `U test_seat_sandbox.py` = `"$PY" -B -m unittest discover -s tests -t tests -p test_seat_sandbox.py`.

## 1. Classification (process §2.3)

| Changed module | Class | Reason |
| --- | --- | --- |
| `anjirlib/core/seat_sandbox.py` | **(b)** | Plan's own table (line 338): "native compile/process/backend boundary; M5–M13, M21". Task 3's added code runs a backend process (`_run_backend`), signals processes and reads a process census, so it is not in-process-only. |
| `anjirlib/core/native/seat_sandbox_check.c` | **(b)** | Compiled native boundary; the plan lists it on the same row. |
| `tests/test_seat_sandbox.py` | **(b)** | Plan line 348: "compiled helper/backend/fixture process assertions; M5–M13". |

No class-(a) module is changed by Task 3, so no mutmut run is required by §2.3 for this task (the plan's
class-(a) table at lines 328–332 names only `db.py`, `seat_runs.py`, `context.py`, `refresh.py`). Task 3 therefore
runs **only** the manual table, which is the (b) rule.

## 2. Manual table: 29 independent mutants, 29 killed, 0 survived

Driver `.devrun/px8/facts/task-3/mutations/mutate.py` (copied here), edit list `edits-1.json` (copied here),
final round `SUMMARY.jsonl` (copied here). Per mutant: save bytes → apply edits (each anchor asserted to occur
exactly once) → `U test_seat_sandbox.py` → restore by file write (**never** `git checkout`) → identical rerun.

**29/29 restores byte-identical; 29/29 reruns exit 0; 29/29 kills name a property (a named `AssertionError` or
`AnjirError`, never an unrelated traceback).**

| Mutant | Plan row | Edit | Required failure (observed) |
| --- | --- | --- | --- |
| `M10a-skip-outside-create` | M10 | `if False:` replaces the outside-create EPERM check | `AssertionError: 'pass' != 'fail'` |
| `M10b-skip-outside-mutation` | M10 | `if False:` replaces the successful-mutation check | `AssertionError: 'pass' != 'fail'` |
| `M10c-skip-sentinel-comparison` | M10 | `if False:` replaces the before/after sentinel comparison | `AssertionError: 'pass' != 'fail'` |
| `M10d-skip-inside-readback` | M10 | `if False:` replaces the read-back/token comparison | `AssertionError: 'pass' != 'fail'` |
| `M10e-skip-inside-write` | M10 | `if False:` replaces the inside-write failure check | `AssertionError: 'pass' != 'fail'` |
| `M10f-reuse-previous-pass` | M10 | cache a passed self-test per area and return it | `AssertionError: 'pass' != 'fail'` (the second, failing probe was accepted) |
| `M10g-launch-harness-after-failure` | M10 | launch a `claude` harness argv inside `self_test` | `AssertionError: 'claude' != 'sandbox-exec'` |
| `M10h-backend-unavailable-after-sentinel` | M10 | an unknown backend is silently treated as `mac-seatbelt` | `AssertionError: None is not an instance of AnjirError` |
| `M11a-reverse-allow-deny-predicate` | M11 | C: `deny > 0 ? 0 : 1` | `AssertionError: 'deny > 0 ? 1 : 0' not found` (verdict contract) |
| `M11b-omit-no-report-filter` | M11 | C: `ANJIR_FILTER (1)` — no-report flag dropped | `AssertionError: '#define ANJIR_FILTER (1 \| 0x40000000)' not found` |
| `M11c-remove-fixed-argtypes` | M11 | `member.argtypes = …` removed | `AssertionError: None != (c_int, c_char_p, c_char_p)` |
| `M11d-accept-missing-helper` | M11 | a missing helper returns `None` instead of refusing | `AssertionError: None is not an instance of AnjirError` |
| `M11e-scan-group-only` | M11 | scan the group only, ignore profile membership | `AssertionError: Lists differ: [] != [777]` (setsid member missed) |
| `M11f-remove-start-minus-one` | M11 | the start-time window widens to one hour | `AssertionError: Lists differ: [('pid', 502, SIGTERM, …)] != []` |
| `M11g-remove-pid-reuse-guard` | M11 | `if False:` replaces the start-identity re-read | `AssertionError: True is not false : a reused pid cannot be signalled` |
| `M11h-mark-complete-on-census-error` | M11 | a census `OSError` returns `[]` (empty) | `AssertionError: True is not false` |
| `M11i-accept-member-error` | M11 | a `-1` helper verdict is treated as a nonmember | `AssertionError: True is not false` |
| `M12a-remove-ten-second-bound` | M12 | `COMPLETION_BOUND = 60.0` | `AssertionError: 1060.1 != 1010.0 … the bound is 10 s` |
| `M12b-omit-term` | M12 | the SIGTERM round is skipped | `AssertionError: Lists differ: [] != [777]` |
| `M12c-omit-one-second-grace` | M12 | `_sleep(TERM_GRACE)` → `pass` | `AssertionError: 1010.0 != 1011.0 … exactly one second` |
| `M12d-omit-kill` | M12 | the SIGKILL round and the final wait are removed | `AssertionError: False is not true : KILL empties the tree` |
| `M12e-cancel-timer-only-at-leader-end` | M12 | the bound waits for leader end, ignoring cancellation | `AssertionError: the fake leader never ended and no cancellation was supplied` |
| `M12f-signal-tracer-only` | M12 | the group signal is dropped | `AssertionError: ('group', 500, SIGTERM) not found` |
| `M12g-mark-ended-before-emptiness` | M12 | completion is returned at the bound without emptiness | `AssertionError: Lists differ: [0.1 × 100] != []` |
| `M12h-missing-control-file-accepted` | M12 | both control files need not exist | `AssertionError: True is not false : both identity files must exist` |
| `M12i-poll-interval-widened` | M12 | `COMPLETION_POLL = 0.5` | `AssertionError: Lists differ: [0.5, 0.5] != [0.1, 0.1]` |
| `M10i-bypass-roots-for-self-test-inside-dir` | M9/M10 | the self-test inside dir ignores the provider | `AssertionError: '…/tmp…/anjir/r/self-test' != '…/tmpxxxx/area/p/r/self-test'` |
| `M10j-bypass-roots-for-control-paths` | M9 | `control_path` ignores the effective control root | `AnjirError: control literal … is not inside the control directory …` |
| `M10k-bypass-roots-for-profile` | M9 | `profile_path` ignores `runtime_roots(...).profile_root` | `AssertionError: '…/anjir/aaaaaaaa/r-…/seat.sb' != '…/run/anjir/…/seat.sb'` |

### 2.1 Runtime-roots bypass mutants (binding brief rule)

The three `M10i`/`M10j`/`M10k` mutants bypass the runtime-roots provider, which is exactly the M9g/M9i shape that
wrote `/private/tmp/anjir/...` in Task 2. Each therefore carries a **pre-step**: the mutation copy first gets an
inert module constant `MUTANT_SAFE_TMP` pointing at this run's TMPDIR, and the mutant resolves through it. The
driver applies the pre-step and runs the focused command on it **alone** first; a non-zero result there is
recorded as `PRE-STEP-NOT-INERT` and not counted. Observed: `pre_rc = 0` for all three.

Result: the bypassed writes landed under `$TMPDIR/anjir` and `$TMPDIR/anjir-ctl` (see `anjir-checks.txt`), and
`/private/tmp/anjir` stayed empty (0 entries) and `/private/tmp/anjir-ctl` never existed.

## 3. Survivor dispositions

**None.** There is no new-code survivor to carry: every one of the 29 mutants is killed by a named assertion, so
no disposition class (carry, equivalent, unreachable) is used and the §2.3 sole new-code carry class is not
invoked by this task.

## 4. Superseded rounds (retained, not counted)

Under `.devrun/px8/facts/task-3/mutations/round-1` … `round-3`:

| Round | Result | Why not counted |
| --- | --- | --- |
| `round-1` | 26 killed, **3 survived** (`M10e`, `M11b`, `M12e`) | The survivors were real test gaps: the carriers did not separate the inside-write result from the read-back, asserted the filter value on the whole compacted source (so a `#define` edit slipped through), and never exercised a leader that ignores cancellation. Carriers strengthened (a `token_read_back_with_failed_write` probe fixture, the `#define` line asserted verbatim, and an edit that actually waits for leader end), then re-run. |
| `round-2` | 29 killed | `M10k`'s anchor no longer existed after the profile writer was unified with `write_profile`, so it was retargeted. |
| `round-3` | 29 killed, but `M10g` died with an unparseable-probe traceback | A kill must name the property, so `run_backend` now asserts the backend basename and that no harness is launched, and the round was re-run. |
| `round-4` (**final, counted**) | **29 killed, 0 survived** | `M10g` now fails `AssertionError: 'claude' != 'sandbox-exec'`. |

## 5. `/private/tmp/anjir` checks

`anjir-checks.txt` (copied here) records, after the final round: `find /private/tmp/anjir -mindepth 1 | wc -l`
→ **0**, `/private/tmp/anjir` empty, `/private/tmp/anjir-ctl` absent, and the bypassed writes present only under
`$TMPDIR`. The same check was run after every round and after the final full-suite runs; all report 0.

## 6. Frozen items and traceability

- `"$PY" -B scripts/verify_frozen_items.py` → `OK: 15 frozen items byte-identical to e0129c1`, exit 0.
- `"$PY" -B scripts/traceability.py SPEC PLAN` → `OK: 20 requirements, 20 criteria, 20 tasks`, exit 0.
