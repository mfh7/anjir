# PX8 Task 9 mutation dispositions (M18–M20, class (b))

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 9, step 4 (`M18–M20`). Every changed module of this
task — `anjirlib/core/seat_runner.py`, `anjirlib/core/seat_recorder.py`, `anjirlib/cli/main.py` — is class
**(b)** by the plan's own table (`docs/plans/2026-10-18-anjir-px8.md:342-343`: "socket/peer/spawn/daemon
boundary", "CLI/hooks/spawn boundary"), and the four touched test files are class (b) test/fixture assertion
edits (`:349`, `:352`). No class-(a) module changes in Task 9, so there is **no mutmut run** for this task; the
manual table is the whole mutation evidence.

## Procedure and artifacts

Driver `mutate.py`, edit set `edits.json`, raw per-edit runs `runs/` (`*.saved` original bytes, `*.mut.err` the
focused failing run, `*.rerun.err` the identical passing run after restore, `SUMMARY-manual.jsonl`). Each edit:
save bytes → assert the anchor occurs exactly once → apply **one** edit → run the named focused `U` command
under a `perl -e 'alarm …'` wall-clock bound → restore by file write (never `git checkout`) → verify SHA-256
byte equality → rerun the identical command. Every row below has `restore_equal=True`, `rerun_rc=0`.

Command (all rows, one invocation, 16 independent edits):
`.devrun/px8/dev/20261020T060933Z-M18-M20-run3.{cmd,out,err}` — every row `mut_rc=1 … -> killed`.

## Rows

| id | row | target | property removed/reversed | focused `U` | killed by |
| --- | --- | --- | --- | --- | --- |
| `M19-cli-drops-brief` | M19 | `anjirlib/cli/main.py` | every launch carries exactly one `--brief` (spec §4) | `test_seat_runs_process.py` | `test_s10_verdicts_and_exit_codes` + 15 further named assertions: the launch refuses `--brief FILE is required` |
| `M19-cli-allows-two-briefs` | M19 | `anjirlib/cli/main.py` | `--brief` is a single occurrence | `test_seat_runner.py` | `test_cli_guards` (aspect `--brief is required and a single occurrence`): the second `--brief` is accepted |
| `M19-recorder-keeps-eleven-env-names` | M19 | `anjirlib/core/seat_recorder.py` | the eleven launcher variables are removed from the child env (process §2.11) | `test_seat_runs_process.py` | `test_s16_env`: `ANTHROPIC_API_KEY=secret` reaches the child log |
| `M19-recorder-local-spawn-fallback` | M19 | `anjirlib/core/seat_recorder.py` | an unreachable runner is exit 2, never a local spawn (spec §3) | `test_seat_runner.py` | `test_cli_guards` (aspect `an unreachable runner exits 2 and never spawns locally`): the marker file appears and the status is the child's |
| `M19-recorder-refuse-mode-sends-fds` | M19 | `anjirlib/core/seat_recorder.py` | a refuse-mode request carries no descriptors (spec §3) | `test_seat_runs_process.py` | `test_s15_no_project_and_guards`: the refusal never reaches the runner's refuse path (the runner refuses the 3-descriptor refuse request) |
| `M19-runner-start-line-omits-env-names` | M19 | `anjirlib/core/seat_runner.py` | the start line names the `--env` variables in command-line order (process §2.18) | `test_seat_runs_process.py` | `test_s16_env`: the exact start line loses `env=…` |
| `M19-runner-spawn-failure-leaves-active` | M19 | `anjirlib/core/seat_runner.py` | a spawn failure keeps the raw 126/127 status and ends the row (spec §8) | `test_seat_runs_process.py` | `test_s11_spawn_errors`: `exit_code`/`verdict` stay `None`, the row stays active |
| `M20-recorder-treats-no-project-as-overridable` | M20 | `anjirlib/core/seat_recorder.py` | `--override` cannot bypass a hard refusal (spec §4) | `test_seat_runs_process.py` | `test_s15_no_project_and_guards`: the hard refusal prints the `--override` hint |
| `M20-recorder-ignores-guard-refusal` | M20 | `anjirlib/core/seat_recorder.py` | a CLI-detected guard refusal is sent in refuse mode, never as an execution | `test_seat_runs_process.py` | `test_s15_no_project_and_guards`: the refused run reaches the runner's `provision_grants`/`self_test` edges and executes |
| `M20-runner-guards-outside-insertion-transaction` | M20 | `anjirlib/core/seat_runner.py` | guards/actor are re-evaluated inside the row's insertion transaction (spec §3) | `test_seat_runs_process.py` | `test_s19_guard_transaction_in_process`: B enters `guard_rules` while A still holds the transaction |
| `M20-runner-cancel-keeps-raw-status` | M20 | `anjirlib/core/seat_runner.py` | a cancelled run keeps the error verdict the cancellation produces (spec §3) | `test_seat_runs_process.py` | `test_s14_signal_forwarding`: a signal-ignoring child records verdict `none` instead of `error` |
| `M20-runner-close-failure-propagates` | M20 | `anjirlib/core/seat_runner.py` | a reporting failure at close is a warning, never a status change (spec §3) | `test_seat_runs_process.py` | `test_s09_success_row_and_lines` (kind `reporting-failure-is-warning-only`): the close error escapes instead of the diagnostic |
| `M20-runner-omits-no-actor-override-line` | M20 | `anjirlib/core/seat_runner.py` | an overridden no-actor run reports the no-actor note after its start line (SO §3.7) | `test_seat_actor.py` | `test_r01_refusal_override`: the `no actor recorded (--override)` line is missing |
| `M20-runner-override-not-needed-line-when-rules-fired` | M20 | `anjirlib/core/seat_runner.py` | `--override not needed: no rule fired` prints only when no rule fired | `test_seat_runs_process.py` | `test_s17_override`: the line appears on an overridden guard rule |
| `M18-runner-rejects-null-project-id` | M18 | `anjirlib/core/seat_runner.py` | a projectless refusal keeps its null project id (spec §4) | `test_seat_runs_process.py` | `test_s15_no_project_and_guards`: the refusal is lost to a payload-validation error instead of one ended row |
| `M18-runner-accepts-unknown-payload-field` | M18 | `anjirlib/core/seat_runner.py` | unknown payload fields are refused (spec §3) | `test_seat_runner.py` | `test_peer_boundary` (aspect `a caller-supplied pid is never trusted`): a caller-supplied `pid` field is accepted |

**16 edits, 16 kills, 0 survivors, 0 timeouts, 0 `failed-no-named-assertion`.** No new-code survivor needs a
disposition. Two rows needed a stronger carrier before they could be killed, and both were added to the
migrated fixtures rather than left as dispositions (see `DONE.md` §"mutation"): `M19-recorder-local-spawn-fallback`
runs `test_seat_runner.py` (the CLI client's unreachable-runner carrier) instead of the process file, and
`M20-recorder-ignores-guard-refusal` is killed by the fixture runner's recorded `provision_grants`/`self_test`
edges in `test_s15_no_project_and_guards`.

## Carried rows from earlier tasks

M18–M20 also cover the runner/CLI behaviour Tasks 7/8 introduced. Those rows were re-run here against the
post-switch tree only where Task 9 changed the code path (`seat_recorder`'s client, the CLI dispatch, the
runner's spawn/close tail); the Task-7/8 mutation evidence in `docs/evidence/px8/dev-7-mutation/` and
`dev-8-mutation/` remains the record for the transport, peer, fd and orchestration edges this task did not
modify. No row was waived.
