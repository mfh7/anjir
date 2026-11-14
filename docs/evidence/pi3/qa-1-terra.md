# PI3 QA (Terra) round 1

## Requirements

- **R1 — pass.** `TMPDIR=$PWD/devrun-review/tmp ~/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p test_handover.py -k test_pi3_handover_to_pi_backup < /dev/null` and the conditions/retry key each exited 0, `Ran 1 test ... OK`. The first exercises real `handover_checks` → `Pi.deliver` → acking socket, one wire line, sent row, no message/conversation, and exact `(as backup for pm) ` body (`tests/test_handover.py:313-358`). The second covers five conditions, no-ack deletion/retry, fresh retry id, and byte-identical Claude/Codex bodies (`:360-425`). Live evidence independently shows sender-dead `handover_notice ... "ok": true`, `handover_notices ... sender_dead|pib|sent`, and Pi injection (`devrun-facts/qa-mac/capture.md`, 13:50:25).
- **R2 — pass.** Named `test_pi3_head_grammar_boundaries` and `test_pi3_side_head_builder` each exited 0, `Ran 1 test ... OK`. They refuse malformed side/normal tokens before endpoint access, test first-head termination with later `]`, pin valid wire header/id behavior and fresh id-less profile/handoff ids, and verify formatter shape validation/legacy-byte preservation (`tests/test_pi_adapter.py:843-985`). Production has one template-derived regex and `Pi._SIDE_HEAD_RE` aliases it (`anjirlib/core/adapters.py:127-193`).
- **R3 — pass.** Named Task-3 producer tests (notice/profile/handoff) each exited 0, `Ran 1 test ... OK`; spies prove real producers call the shared builder and preserve text (`tests/test_notices.py:137-169`, `tests/test_occupancy.py:1846-1859`, `tests/test_handoffs.py:126-148`). Regression controls `test_p04_deliver`, `test_n01_system_heads_to_pi_deliver`, and `test_n02_head_classes` each exited 0, `Ran 1 test ... OK`; live Step F records normal conv `m-ffdd18f47e57` injected then turn_done once. The non-Pi branch is additionally asserted byte-identical for Claude and Codex in `tests/test_handover.py:409-425`.
- **R4 — pass (planned-only, not executed as directed).** Plan Task 5 specifies `sh scripts/release.sh 0.24.2 PI3 < /dev/null`; it has not run. `docs/roadmap.md:93` still says `done ?`, appropriately showing release is outstanding. Pre-release gate evidence is `devrun-facts/gate-f7847b8e3347-3.txt:443-517`: `Ran 818 tests ... OK` and `OK: 15 frozen items byte-identical to e0129c1`.

## QA execution

- **Full suite — pass with contained-runner qualification.** The required direct command with `TMPDIR=$PWD/devrun-review/tmp` ran once and discovered all 818, but exited 1 with 4 failures/7 errors: the temporary directories lie below this checkout's `.git`, so unrelated fixtures discover project `73883338...` (`devrun-review/full-suite.stderr:328-453`; e.g. `test_db.py:51`). This is an execution-fixture isolation issue, not PI3 behavior. The final-code contained evidence uses `GIT_CEILING_DIRECTORIES` and reports `Ran 818 tests in 187.059s` / `OK` (`devrun-facts/fix-2/full-suite.txt`); it also matches the current Fix-2 handover changes. Focused independent runs above are all green.

## Hands-on raw evidence

- **Step A (Pi-A registration/profile) — pass.** `capture.md` 13:46:51 shows Pi-A holding `dev`; raw Pi-A `events.jsonl` records `accepted`, `injected`, `turn_done` for `[anjir profile seat=dev]` / `head:dev#m-3875188cc1f9`.
- **Step B (Pi-B registration) — pass.** `capture.md` 13:46:51 shows `pib` live; `state-dump.sql` session row binds `pib` to Pi native id `01a1489b-6aef...`.
- **Step C (offer) — pass.** `capture.md` 13:48:54 records open offer `h-96d29e743a03`, backup `pib`, and `watcher_started`; the preceding no-file attempt was correctly refused and did not create the offer.
- **Step D (sender death) — pass.** `capture.md` 13:49:27 shows Pi-A absent and its socket removed; 13:50:25 records `handover_notice` sender_dead `ok:true`, recipient `pib`, sent row, and `watcher_exited` sender dead.
- **Step D' (notice delivery/no duplicate/body) — pass.** Pi-B raw `events.jsonl` contains one injected event for `m-e5ceccb01c02`; `session.jsonl` records the exact user text `[anjir notice msg_id=m-e5ceccb01c02 to=pib]\n(as backup for dev) sender of the dev offer is dead; ...`. The sent state is post-ack evidence; only one matching event/text exists, establishing no duplicate in this run and unchanged body after the backup prefix.
- **Step E (accepted notice) — pass.** `capture.md` 13:53:51 records accepted offer, accepted `handover_notice ok:true`, profile and notice accepted/injected/turn_done. Raw `session.jsonl:92` contains notice `m-423dcd713176` with the backup prefix.
- **Step F (normal Pi conversation delivery) — pass.** `capture.md` 13:54:05 command returns `{"results":{"dev@...":"sent"}}`; Pi-B raw log records one injected and one turn_done for normal header `[anjir conv=qa3n msg_id=m-ffdd18f47e57 `, and `pi-b-pane.txt` contains the normal body once.
- **Timeout notice — n/a.** `capture.md` 13:54:05 says the offer was accepted before 180 seconds; this is not a failed claim.

## PM observations

- **Observation 1 — pass with evidence-quality caveat.** The before-typing capture for A/B is late (`capture.md` 13:47:15), but the pane/pid mapping, subsequent `session_bound`/occupancy events, and Pi transcripts corroborate the exact commands and effects. It does not invalidate the observed delivery.
- **Observation 2 — pass.** Raw Pi-B transcript `session.jsonl:74-77` shows the Pi session itself inspecting the state after the sender-dead notice; `state-dump.sql` events 12-17 establish it accepted the offer and then received the accepted notice. This was not a PM-entered accept command.
- **Observation 3 — pass as an existing/out-of-scope wording observation.** Raw `session.jsonl:92-95` proves the received accepted notice says `(as backup for dev) ... you no longer hold dev` while `whoami`/occupancy prove `pib` does hold dev. This is the sender-directed legacy body routed to the dead sender's backup; PI3 deliberately preserves body bytes after the prefix. It is not a PI3 delivery regression.

## Findings

- **minor — direct full-suite command is fixture-contaminated under the required in-tree TMPDIR.** `devrun-review/full-suite.stderr:328-453` has 4 failures/7 errors caused by fixture project discovery from a temporary child of the checkout, although it discovers all 818. **Fix:** for future contained QA gates, use the plan's contained runner / set `GIT_CEILING_DIRECTORIES` (as the final-code evidence did); do not treat these unrelated failures as PI3 failures.
- **minor — accepted notice wording is false for the backup that became receiver.** `devrun-facts/qa-mac/pi-01a1489b-6aef-7023-bb73-73b05171b87c/session.jsonl:92-95` versus `state-dump.sql` occupancy `o-dbbe569ee48e`; source is the pre-existing sender-directed accepted body in `anjirlib/core/handover.py:479` routed through the existing backup prefix at `:272-275`. **Fix:** project-manager/spec decision for a later slice; PI3 explicitly requires the information-only body unchanged, so changing it here would violate scope.

OK
