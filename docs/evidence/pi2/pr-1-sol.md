# PI2 plan review (Sol) round 1

## Findings

1. **blocking — Task 3's notice tests cannot deliver a notice to Pi as written.**
   - **Component/location:** notice caller-path test design; plan lines 294–318, AC3/AC6, assumptions at lines 419–420.
   - **Evidence:** The task sends `cc -> pip`, then flushes notices for `cc`, but asserts that the notice recipient is `pip`. Notices return to the original request's **sender**: `anjirlib/core/notices.py:113–119,176–204`; the existing working example is `tests/test_notices.py:47–58`. The prescribed Pi log filename is also wrong: `FakeLog.log_path` uses the native ID (`tests/support.py:357–364`), not the handle `pip`. Moreover, `TestNotices.run_once` passes `with_seen=False` for a Pi recipient (`tests/test_notices.py:37–42`), and `notices_to` searches `self.fake.sent`, not the newly allocated separate Pi fake's `sent` list (`tests/test_notices.py:44–45`). Finally, `[row] = ...fetchone()` unpacks the columns of one row rather than assigning the row.
   - **Observed commands/output:** `U(test_notices, test_n03_flush_to_pi_sends_notice)` and `U(test_notices, test_n04_flush_to_pi_notices_are_sent_once)` each exit 1, `Ran 1 test`, `[] != ['seen, no reply']`. The file runs 36 tests with two failures. The final suite runs **813 tests**, exits 1, `FAILED (failures=2, skipped=1)` rather than the promised green suite. Logs: `.devrun/pi2/dry/task3-focused-*.txt`, `task3-file-test_notices.txt`, `full-suite.txt`.
   - **Independent diagnostic:** `.devrun/pi2/dry/notice-probe.txt` reports `literal pip.jsonl conditions: []`; correcting only that filename produces `['seen, no reply']`, but `run_once cc even after log correction: None`. Explicitly recording the condition and flushing yields `recipient: cc`, head `to=cc`, and `notices_to pip: []`. The literal row-unpacking expression raises `ValueError: too many values to unpack (expected 1)`.
   - **Fix:** Correct the request/notice direction so Pi is the waiting sender and the flush target. Use the corresponding recipient's native-ID log and the existing seen-condition path, assign `fetchone()` directly, and observe the adapter actually used for the notice. For the AC3 reproduction, drive `flush_notices` through the real `Pi.deliver` and acking injector, asserting its socket line and notice row. Demonstrate failure with the old adapter and success with the new adapter. Retain the rate/back-reference/hop assertions with the corrected identities. A fake recording adapter cannot establish the claimed Pi delivery failure/success through this caller.

2. **minor — The prescribed failing-first observations are not the output of the prescribed commands.**
   - **Component/location:** verification commands; plan lines 76, 191, 319–321 and 353–355.
   - **Evidence:** `unittest discover ... -k <absent-method>` filters discovered methods; it does not look up an absent attribute. The actual before-addition commands for n01 and n08 exit **5**, `Ran 0 tests`, `NO TESTS RAN`, not `AttributeError`. With the test written and the unmodified `787688c` adapter restored temporarily, n02 exits **0**, `Ran 1 test ... OK`: its plain/empty/None refusal and conv parsing are existing behavior. The completed profile and handoff tests also pass on their dependency trees; writing a method cannot subsequently produce the task's requested missing-method failure. The cited `.devrun/pi2/facts/plan-1/focused-commands.txt` contains asserted error descriptions, not outputs matching these discovery runs.
   - **Commands/logs:** `missing-n01.txt`, `task4-before-method.txt`, `task1-actual-red-n02.txt`, `task3-first-test_n07_send_profile_to_pi_delivers.txt`, `task4-first.txt` under `.devrun/pi2/dry/`.
   - **Fix:** Distinguish existing-behavior regression tests from newly failing behavior. Record zero discovery as zero discovery, not defect reproduction. Require completed behavioral tests to fail against the old production implementation where applicable; remove the contradictory missing-method expectations from test-only tasks.

3. **minor — Two manual mutation rows yield different failure mechanisms from those promised.**
   - **Component/location:** adapter mutation evidence; plan lines 64, 67, 203.
   - **Evidence:** Removing the profile/handoff regex alternatives also removes capture groups 2 and 3, but `_side_head` accesses all three groups unconditionally (plan lines 145–147). The literal mutant therefore breaks **notice** deliveries with `IndexError: no such group`, in addition to refusing profile/handoff. `U(test_pi_adapter, test_n01_system_heads_to_pi_deliver)` exits 1, `FAILED (failures=1, errors=5)`. The refusal-guard mutant reaches endpoint validation before an injector/facts fixture has been published: n02 fails its error-message assertions with `pi session has no endpoint`, not the promised absence of `AnjirError`. Its command exits 1, `FAILED (failures=3)`. All five restored focused runs pass.
   - **Logs:** `.devrun/pi2/dry/mutant-branches.txt`, `mutant-refusal.txt`, `revert-*.txt`.
   - **Fix:** Specify a branch-removal mutation that preserves the capture/extraction interface, and initialize an accepting endpoint before the invalid-text subtests when demonstrating the refusal bypass. Record the actual expected failure mechanisms rather than unrelated parser/fixture failures.

4. **minor — Task 2's alleged producer-drift guard does not execute the producers, and the mutation table names a nonexistent target.**
   - **Component/location:** envelope helper verification; plan lines 56, 69, 226–257, 269–273.
   - **Evidence:** Task 2 adds `notice_head` and `system_head_id`, not `ENVELOPE_HEAD`. Neither helper is used by the adapter or the three production callers. The n06 assertions compare helper results against copied literals; they do not establish what `flush_notices`, `waive`, `profile_text` or `_deliver_seat_handoff` actually emits. Supplemental offline mutation: changing both real notice producer heads from `[anjir notice ...]` to `[anjir changed ...]` leaves `U(test_envelope, test_n06_envelope_head_matches_producers)` green (`Ran 1 test`, exit 0; `.devrun/pi2/dry/producer-drift-control.txt`). Mutation was reverted.
   - **Fix:** Name the actual helper targets in the mutation classification/table. If n06 is intended to guard producer drift, obtain its inputs from the real producers/caller deliveries rather than reproducing their literals. Keep helper mutation results distinct from evidence about the adapter's wire implementation.

5. **minor — Task 3's cumulative test delta contradicts its own ledger.**
   - **Component/location:** plan line 327.
   - **Evidence:** Tasks 1–2 add four methods and Task 3 adds three: cumulative **+7**, not the stated **+5**. The ledger correctly says 812 after Task 3 and 813 after Task 4; the final dry-run discovery is 813. No final discovered-count discrepancy was observed.
   - **Fix:** Correct the Task 3 checkpoint to `+7 / 812` so a developer does not record the wrong checkpoint count.

## Dry-run record

### Boundary, source and containment

Reviewed component: the PI2 delivery plan and its verification design. Failure model: genuine anjir-produced notice/profile/handoff heads refused by Pi; ack/failure propagation, delivery identity, preservation of normal conv parsing and unchanged Claude/Codex paths. Sources: `docs/intent/pi2.md`, the brief's binding profile/handoff scope decision, PI1 delivery contract (`docs/specs/2026-10-15-anjir-pi1-design.md`, §§3.2–3.3), PI1 decision rows, and `docs/process.md` §§2.1–2.3, 2.6, 2.10–2.11. Hostile arbitrary heads, live harness changes and extension redesign are not additional requirements of this review. Plan author is `kenari/glm-5-3-flash`, not the model filling this review seat.

Source HEAD observed with `git rev-parse HEAD < /dev/null`: `787688c7f4f6dfd02f86f307ffa4c8e381dcaff3`, exit 0. Initial/final source-tree `git status --short` showed only the supplied untracked `BRIEF.md` before this report; `git diff --stat` was empty. No source code or Git metadata in the reviewed tree was changed.

Scratch creation: `mkdir -p .devrun/pi2/dry/tree`; `git archive 787688c < /dev/null | tar -x -C .devrun/pi2/dry/tree`, exit 0. An earlier archive attempt accidentally gave tar `/dev/null` instead of the pipe; it extracted nothing and was repeated correctly. No worktree registration, install, network request or live-session access was used.

All executions below use scratch cwd `.devrun/pi2/dry/tree`, stdin `/dev/null`, the brief's venv interpreter, and `-B`. The drivers, exact added tests and changes are retained in `.devrun/pi2/dry/{run,task1,task2,task3,task4,diagnostics,drift,full}.py` and the scratch tree. Exact production blocks were extracted from the plan. Prose test instructions were translated into methods using existing fixtures, with their asserted values retained. Scratch checkpoint/ambiguity records are in `tree/.devrun/pi2/`.

**Containment accommodation, not a product fix:** the plan's fixtures explicitly allocate `/tmp` sockets, which this brief forbids writing outside this directory. `sitecustomize.py`, loaded via scratch `PYTHONPATH`, redirects temp allocation into the dry directory and supplies short relative `.t/...` socket paths. Two legacy hard-coded `/tmp` test socket names are redirected for bind/connect/stat/remove. Default temp files stay under `dry/tmp`. `GIT_CEILING_DIRECTORIES=dry` prevents temp fixtures from discovering the enclosing reviewed repository; read-only `git show` calls used by the frozen scanner retain access to its history. No test was skipped by this accommodation. The suite's one skip is an existing suite skip. The full-suite launcher also sets `UV_OFFLINE=1` and a contained `UV_CACHE_DIR`.

Initial Task 1 attempts had `AF_UNIX path too long` because Python absolutized the redirected temp directory; the initially translated n02 also needed its implied `AnjirError` import. These were reviewer fixture/instrumentation errors, corrected before the recorded behavioral/mutation observations. Their complete original command results are retained in `task1-driver.txt`; they are not attributed to the plan. The initial occupancy file run had three enclosing-repository discovery errors; after applying the ceiling accommodation, it runs 35 tests successfully without a product/test-assertion change.

### Command notation

`P` = `~/.anjir/venv/bin/python -B`.

`U(file, method)` = `P -m unittest discover -s tests -t tests -p file.py -k method < /dev/null`.

`U(file)` omits `-k method`. These expand to the exact plan-focused commands; every per-command log begins with the expanded command and its exit code. Log names below are relative to `.devrun/pi2/dry/`.

### Task 1

| Command / stage | Exit | Key output / count | Log |
| --- | ---: | --- | --- |
| `U(test_pi_adapter, test_n01_system_heads_to_pi_deliver)` before method exists | 5 | `Ran 0 tests`; `NO TESTS RAN` | `missing-n01.txt` |
| Same command, completed test against original adapter (supplemental rerun after containment correction) | 1 | `Ran 1`; original envelope refusal; 5 subtest errors, 1 failure | `task1-actual-red-n01.txt` |
| `U(test_pi_adapter, test_n02_head_classes)`, completed test against original adapter | 0 | `Ran 1`; `OK`, not the plan's expected red | `task1-actual-red-n02.txt` |
| `U(test_pi_adapter, test_n01_system_heads_to_pi_deliver)` after adapter edit | 0 | `Ran 1`; `OK` | `task1-green-test_n01_system_heads_to_pi_deliver.txt` |
| `U(test_pi_adapter, test_n02_head_classes)` after adapter edit | 0 | `Ran 1`; `OK` | `task1-green-test_n02_head_classes.txt` |
| `U(test_pi_adapter)` | 0 | `Ran 12`; `OK`, expected count 12 | `task1-file.txt` |
| `U(test_notices, test_undeliverable_notice_is_recorded_not_raised)` | 0 | `Ran 1`; `OK` | `task1-control.txt` |
| `U(test_pi_adapter, test_n01_system_heads_to_pi_deliver)`, notice-only regex mutant | 1 | `Ran 1`; 1 failure, 5 errors, including missing groups | `mutant-branches.txt` |
| Same command after revert | 0 | `Ran 1`; `OK` | `revert-branches.txt` |
| Same command, UUID suffix removed | 1 | `Ran 1`; 4 failures, id-prefix assertions | `mutant-uuid.txt` |
| Same command after revert | 0 | `Ran 1`; `OK` | `revert-uuid.txt` |
| Same command, notice id replaced with literal `notice` | 1 | `Ran 1`; 2 failures, notice id mismatch | `mutant-notice.txt` |
| Same command after revert | 0 | `Ran 1`; `OK` | `revert-notice.txt` |
| `U(test_pi_adapter, test_n02_head_classes)`, refusal bypassed with unknown id | 1 | `Ran 1`; 3 failures, wrong endpoint error text | `mutant-refusal.txt` |
| Same command after revert | 0 | `Ran 1`; `OK` | `revert-refusal.txt` |
| `U(test_pi_adapter, test_p04_deliver)`, conv/msg_id extraction swapped | 1 | `Ran 1`; id `c1 != m-1` | `mutant-conv.txt` |
| Same command after revert | 0 | `Ran 1`; `OK` | `revert-conv.txt` |

For the last mutation, swapped the two extracted values at their assignment, producing the row's intended swapped id/header behavior. Test source is otherwise unchanged during mutations. The full successful rerun driver output is `task1-rerun-driver.txt`; the first rerun stopped after the passing file/control runs on a reviewer driver `NameError`, then was corrected and repeated.

### Task 2

| Command / stage | Exit | Key output / count | Log |
| --- | ---: | --- | --- |
| `U(test_envelope, test_n05_envelope_head_notices)` before helper edit | 1 | `Ran 1`; missing `notice_head` AttributeError | `task2-red-test_n05_envelope_head_notices.txt` |
| `U(test_envelope, test_n06_envelope_head_matches_producers)` before helper edit | 1 | `Ran 1`; missing `notice_head` AttributeError | `task2-red-test_n06_envelope_head_matches_producers.txt` |
| n05 command after helper edit | 0 | `Ran 1`; `OK` | `task2-green-test_n05_envelope_head_notices.txt` |
| n06 command after helper edit | 0 | `Ran 1`; `OK` | `task2-green-test_n06_envelope_head_matches_producers.txt` |
| `U(test_envelope)` | 0 | `Ran 7`; `OK`, expected count 7 | `task2-file.txt` |
| `P -m mutmut --version < /dev/null` | 1 | `No module named mutmut` | `mutmut-available.txt` |
| `mutmut run anjirlib/core/envelope.py < /dev/null` (via `sh -c`) | 127 | `mutmut: command not found` | `mutmut-command.txt` |

No `uvx` resolution/install was attempted. Mutmut execution is unavailable under the offline/no-install constraint; no killed/survived mutant count is claimed.

### Task 3

| Command / stage | Exit | Key output / count | Log |
| --- | ---: | --- | --- |
| `U(test_notices, test_n03_flush_to_pi_sends_notice)`, first run on Task-2 tree | 1 | `Ran 1`; conditions `[]` instead of seen/no reply | `task3-first-test_n03_flush_to_pi_sends_notice.txt` |
| Same command, stated focused gate | 1 | Same failure, not expected `OK` | `task3-focused-test_n03_flush_to_pi_sends_notice.txt` |
| `U(test_notices, test_n04_flush_to_pi_notices_are_sent_once)`, first run | 1 | `Ran 1`; same conditions failure | `task3-first-test_n04_flush_to_pi_notices_are_sent_once.txt` |
| Same command, stated focused gate | 1 | Same failure, not expected `OK` | `task3-focused-test_n04_flush_to_pi_notices_are_sent_once.txt` |
| `U(test_occupancy, test_n07_send_profile_to_pi_delivers)`, first run | 0 | `Ran 1`; `OK` | `task3-first-test_n07_send_profile_to_pi_delivers.txt` |
| Same command, stated focused gate | 0 | `Ran 1`; `OK` | `task3-focused-test_n07_send_profile_to_pi_delivers.txt` |
| `U(test_notices)` | 1 | `Ran 36`; 2 failures; expected count matches, expected green does not | `task3-file-test_notices.txt` |
| `U(test_occupancy)`, first contained attempt | 1 | `Ran 35`; 3 repository-discovery errors | `task3-file-test_occupancy.txt` |
| Same command after environment-only ceiling correction | 0 | `Ran 35`; `OK`, expected count 35 | `task3-file-occupancy-contained.txt` |
| `P scripts/verify_frozen_items.py < /dev/null` | 0 | `OK: 15 frozen items byte-identical to e0129c1` | `task3-frozen.txt` |
| `U(test_pi_adapter)` | 0 | `Ran 12`; `OK` | `task3-adapter.txt` |

Task 3 does not leave a green checkpoint. Continued without correcting its notice assertions solely to satisfy the brief's required run of every developer task and final full suite, not as approval to continue development.

### Task 4 and final full suite

| Command / stage | Exit | Key output / count | Log |
| --- | ---: | --- | --- |
| `U(test_handoffs, test_n08_seat_handoff_to_pi_delivers)` before method exists | 5 | `Ran 0 tests`; `NO TESTS RAN`, not AttributeError | `task4-before-method.txt` |
| Same command after adding completed method | 0 | `Ran 1`; `OK` on the Task-3 production tree | `task4-first.txt` |
| Same command, stated focused gate | 0 | `Ran 1`; `OK` | `task4-focused.txt` |
| `U(test_handoffs)` | 0 | `Ran 53`; `OK`, expected count 53 | `task4-file.txt` |
| `P scripts/verify_frozen_items.py < /dev/null` | 0 | `OK: 15 frozen items byte-identical to e0129c1` | `task4-frozen.txt` |
| `U(test_pi_adapter)` | 0 | `Ran 12`; `OK` | `task4-adapter.txt` |
| `P -m unittest discover -s tests -t tests < /dev/null`, final corrected containment accommodation | **1** | **`Ran 813 tests in 177.673s`; `FAILED (failures=2, skipped=1)`** | **`full-suite.txt`** |

The full-suite **count matches 813**. Both remaining failures are the literal Task-3 notice tests. Initial full-suite launches also completed their unittest phase but did not exit before the outer 350s/650s command timeout, because the initial socket-path accommodation made a legacy Claude socket test fail before its listener was serviced. Preserved completed output: `full-suite-first-completed.txt` (`Ran 813`, 5 failures, 1 skip). After fixing socket stat handling and frozen-scanner history access, the next completed suite exited 1 with `Ran 813`, 2 failures, 1 cleanup error, 1 skip (`full-suite-second-completed.txt`); that cleanup error was the shim omitting `os.remove`, not a plan change. Completing the same path accommodation removed that error and produced the final exit-1 result above. No notice assertion or production implementation was repaired to obtain that observation.

### Supplemental commands

- `P .devrun/pi2/dry/notice-probe.py < /dev/null` (absolute script path from scratch cwd): exit 0; observations listed in finding 1; complete output `notice-probe.txt`.
- `U(test_envelope, test_n06_envelope_head_matches_producers)` with only real notice producer heads changed: exit 0, `Ran 1 test ... OK`; `producer-drift-control.txt`. Reverted afterward; the final scratch production implementation again equals the plan's implementation.
- Drivers were launched headlessly as `P .devrun/pi2/dry/<driver>.py < /dev/null` from the reviewed root, with output redirected under `dry/`. `task1.py`, the corrected `task1-rerun.py`, `task2.py`, `task3.py`, `diagnostics.py` and `drift.py` exited 0 after the noted initial driver correction. `task4.py`'s full-suite child outlasted the 350s outer timeout; subsequent `full.py` launches produced the separately recorded timeout/exit observations. Each child test command and its status is recorded above and in its log.

## Facts not verified

- `.devrun/pi2/facts/release-vps-capture.md` is absent (`ls` exit 1, `No such file or directory`). The intent record's quoted release failure and the author reports are readable, but the raw VPS capture could not be inspected here.
- No live Pi/VPS injection, busy-turn queue behavior or TypeScript runtime behavior was executed; the brief forbids network and live-session access. Extension source was inspected for header validation, duplicate-id handling and verbatim text delivery. Socket tests use the existing Python injector double, not the extension.
- No mutmut run or survivor justification was verified: executable/module absent, installs prohibited. The five adapter manual mutations and their passing reverts were executed.
- PM-only Tasks 5–6 (`gate.sh`, commits, release tool, metrics, PR/release operations) were not executed as developer tasks. No release 0.24.1 artifact is claimed. The plan calls `scripts/release.sh 0.24.1 PI2`, rather than handwritten version edits; release-tool behavior itself was not dry-run here.
- The author's 805-test baseline was not independently re-run on a separate pristine tree. Final discovery was observed as 813 with exactly eight added methods; no green final suite is claimed. The raw unmodified `/tmp` fixture layout was not executed because it would violate this review's writable-root constraint.

blocking: Task 3's notice reproduction/rate-limit tests use the wrong request/notice identities and fixtures; the literal final suite has two failing notice tests, not the required green gate.
