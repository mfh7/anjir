# PM response: F3 BA spec review

Reviewer report: `anjir` message `m-39302325e56b`  
Decision: 2026-09-27.

| Finding | PM response | Required revision or action |
| --- | --- | --- |
| 1 | Accepted. F3 cannot move adapter- or session-dependent roster presentation without violating dependency order or pure-move behavior. | Name the exact roster parser/config helpers that move; retain `roster_text` and `_seat_state` in the facade for the render/views extraction; adjust F3 test placement and expectations accordingly. `whoami` may move only as SQL-backed data with no sessions/adapters import. |
| 2 | Accepted. | Remove `claim_replies` from F3. Keep the envelope module pure and defer reply claiming to F5 protocol. |
| 3 | Accepted. The JSON response shapes are a new external API contract and therefore require user authority. | Commit 2 remains conditional on the user's contract decision. The user will receive one concrete proposal, bounded by Co-PM evidence. |
| 4 | Accepted. | Add the internal review gates for each commit and their escalation conditions. “Without HITL” removes routine user checkpoints; it does not remove reviewer verdicts or product-decision escalation. |
| 5 | Accepted. | The plan must inventory and name the existing envelope test classes in `test_send.py`, `test_verdicts.py`, and `test_protocol.py` that move with pure helpers; test count stays unchanged. |
| 6 | Accepted. | Verify optional-key behavior against `load_roster` during planning and retain only evidence-backed statements. |

Fabian's own later `OK` is required to clear this block.

## Re-review of revision 2 (fabian `OK`, message `m-d37526e5a996`, 2026-09-28)

| Note | PM response | Action |
| --- | --- | --- |
| a | Accepted. `occupant` is a recorded row, not liveness. | The plan documents this in the `roster` operation description/schema (and may expose the row's recorded timestamp); no liveness field. |
| b | Accepted. | The plan states that the escalation target of §5 is the user. |
| c | Accepted. | The plan keeps the F12/F13 vs foundation step-9 mapping discrepancy as an explicit task (foundation-doc correction). |
| d | Accepted. | Commit 2 tests add `whoami` for a session whose name is not a roster seat (name set, seat null). |
