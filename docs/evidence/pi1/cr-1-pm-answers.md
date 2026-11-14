# PI1 first pass round 1 and code review round 1: pm answers (2026-10-16)

Inputs: first pass `fp-1-glm-flash.md` (run `r-b42d70e89ee0`, `kenari/glm-5-3-flash`, last line `OK`, recorded verdict `none`), code review `cr-1-opus.md` (run `r-33ddc7204b91`, `claude-opus-5-5`, `OK`, M1-M2 major, M3-M4 and m1-m3 minor, FP1-FP8 judged). Rule: every finding is fixed and re-reviewed before merge, or rejected with a reason here (no follow-up parking).

| Finding | pm decision | Fix (binding for the fix run) |
| --- | --- | --- |
| M1 (= FP3; part of FP2) | accepted, major | `handleLine` body in `try/catch`; no exception leaves the socket `data` listener. `seenIds.add` only after the record and `sendUserMessage` both succeeded. On a throw: remove the delivery from `pending`/`injected`; if its `accepted`/`injected` record was written, append a best-effort `unmatched` record for it (so a retry's later record reads by the existing "unmatched then later injected" rule); send no ack. |
| M2 | accepted, major | Each `Delivery` carries the events path of the session that accepted it; `record()` writes to that path. `session_shutdown` writes `unmatched` for every pending delivery to its own log, then clears `pending` and `injected` (injected-not-done stays `busy`, see FP4). `seenIds` is kept. |
| M3 (= FP1) | accepted, minor | `Pi.deliver`: `endpoint` must be a non-empty string (same check as `is_alive`), else `AnjirError` as today for a missing endpoint. Read the ack as bytes with a 65536-byte line limit; decode inside the `try`; any decode/JSON/type problem is `OSError`. One total 10-second deadline for connect + send + ack. |
| M4 | accepted, minor | `sock.setEncoding("utf8")` on each accepted socket (no per-chunk `toString`). |
| m1 (= FP2) | accepted, minor | Idle branch only when `isIdle()` is true **and** `lastIdle !== false`. QA AC15 adds a delivery during run start-up. |
| m2 | accepted, minor | Subtests in `test_p04_deliver`: non-string endpoint, missing endpoint, mismatched ack id, non-UTF-8 ack, non-JSON ack. `test_p03` (f): skip the `pid=1` subtest when `os.geteuid() == 0`. The extension probe stays in `.devrun` (the plan has no TypeScript test runner, spec R10: one `.ts` file, no build); the fix run adds drive-probe checks for M1 (record throws; send throws) and M2 (`/new` with a pending delivery) to it. |
| m3 | accepted, minor | `cli/main.py:709` message names Pi too. `Pi.current_model` returns `None` for a non-string `model`. |
| FP4 | rejected as a PI1 defect | An aborted turn leaves the message `busy`, the same terminal state the Claude and Codex parsers give; the spec defines `unmatched` only for pending deliveries (§3.1.3). Cross-harness close-out is a design question for all three harnesses: roadmap backlog line under FA. |
| FP5 | accepted, minor | `_caller_ident` fallback gets the Pi arm (`PI_SESSION_ID` -> `(pid, "pi", pid)`), and the wrap guard message names Pi. Harness parity inside R8's intent (identity paths); one subtest in `test_p11`. |
| FP6 | rejected (already decided) | `whoami` single-marker selection was accepted in step 0 F1 and plan revision 5. No change. |
| FP7 | accepted, minor | Check the `pi.exec` result of `anjir register`; on a non-zero code or a thrown error, `ctx.ui.notify("anjir register failed: <code> <stderr first line>", "error")` (Pi 1.3.0 types line 160) when `ctx.ui` exists, else `console.error`. Facts/socket stay published (no behaviour change beyond the message). |
| FP8 | accepted (test gaps), survivor point rejected per CR | `test_p15`: "unmatched, then later injected -> busy" subtest. `Pi.is_mid_turn`: facts without an `idle` key -> `None`, plus a `test_p02` subtest. |

Re-review: delta code review after the fix run and mutmut on `adapters.py` (class a). The Opus code-review seat has a recorded `ok` in phase `code-review` (rule `claude-after-ok`), so the delta review runs on `openai/gpt-6.1-sol` (not a PI1 developer, first-pass or QA model).
