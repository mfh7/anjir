# PI1 code review round 2: pm answers (2026-10-16)

Input: `cr-2-sol.md` (run on `openai/gpt-6.1-sol`, delta on `8a0d4d7`, `blocking` on R2-1). M2, M4, m1, m2, m3, FP5, FP7, FP8 resolved; M1 and M3 not completely.

| Finding | pm decision | Fix (binding for fix run 2) |
| --- | --- | --- |
| R2-1 (M1 rest), major, blocking | accepted. Fix on the parser side, not by reordering the extension (sending before recording would let a record failure after a successful send re-inject on the retry, which M1 forbids). | `pi_delivery_state` reads the records of one header in file order: `accepted` -> `queued`; `injected` -> `busy`; `unmatched` -> no delivery (`None`), cancelling any earlier `accepted`/`injected` of that header; a later `injected` -> `busy` again; `turn_done` after an `injected` -> `seen`. This is §3.1.3's "unmatched reads None unless a later injected exists" applied in order. All existing parser subtests keep their expected results. New subtests in `test_p15`: `injected, unmatched` -> `None`; `injected, unmatched, injected` -> `busy`; `injected, unmatched, injected, turn_done` -> `seen`. Extension: a drive-probe check for an idle send failure (records `injected, unmatched`, no ack, the next `agent_settled` writes no `turn_done` for it) and a successful retry afterwards. |
| R2-2 (M3 rest), minor | accepted | `Pi.deliver`: one monotonic absolute deadline (10 s); before `connect`, `sendall` and each `recv`, set the socket timeout to the remaining budget and raise `OSError` when it is spent. A deterministic subtest where `connect` (patched) consumes most of the budget and `sendall` gets only the remainder. |

Re-review: delta code review round 3 on `openai/gpt-6.1-sol` (same reviewer; only its own `OK` clears its block).
