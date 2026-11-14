# PI1 PM step 0 — pm answers (2026-10-16 06:20 WIB)

Step 0 run: `docs/evidence/pi1/step0-sol.md` (Plan Review seat on `openai/gpt-6.1-sol` through Pi, `r-54e8f3f5cc60`, 10.9 min, copy of `pi` rebased onto master `9281e30` = SO 0.23.0). Observed base: `Ran 789` `OK` on the SO result (replaces the assumed 789; no count edit). Frozen 15 OK; traceability OK. Verdict `blocking` (F1). All four findings accepted; the pm checked F1 at `anjirlib/cli/main.py:290-297` (SO selects `harness, nid` first, then `session_by_native`, then `whoami_data` with the same identity; no `or` lookup chain).

| Finding | Decision | Revision 5 instruction |
| --- | --- | --- |
| F1 (blocking) | accepted | Task 4 whoami contract: replace the "lookup chain gains ... last" instruction. The Pi arm goes last in the marker selection (`harness, nid` at `main.py:293`), so that one Pi identity feeds both `sessions.session_by_native` and `core_roster.whoami_data`, keeping SO's effective seat/address/actor rendering; the guard message at `main.py:291-292` names Pi too if the spec requires it. Fix l.121, l.502, l.548 and every sentence that repeats the old chain. Verifier stays the AC12 precedence/Pi-only subtests; no new method. |
| F2 (major) | accepted | Task 3 `test_p09`: the `register_operation_data` projection asserts `harness == "pi"` only; `socket` is None is asserted on the stored session row/lookup. No API schema change, no new method. |
| F3 (minor) | accepted | Substitute every SO-result line number from the table in the step 0 report (and `.devrun/pi1/facts/step0/line-map.md`), and describe changed facts as changed (register_claude validation, project-scoped send/reply lookup, whoami effective seat/actor, occupancy profile tail, facade `_send_profile`). Mark 789 as observed. |
| F4 (minor) | accepted, done by the pm | Decision row of this date: AC22's named `test_f4_move_returns_facade_identity` does not exist; the verifier is `tests/test_adapters.py:test_f4_facade_reexports_are_identical` (Ran 1 test OK in step 0). |

Next: plan revision 5 by the plan author (GLM 5.3), then a delta review by a model other than GLM, then Task 1.
