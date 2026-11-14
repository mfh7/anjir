# PI1 code review (Opus) round 1

Read-only review of `108ae03..4ecad6f` (13 files) against spec rev 4, plan rev 5, the design note, and the pm facts. I ran no tests: the brief keeps writes out of `/tmp`, and the Pi test fixtures `mkdtemp` under `/tmp`. The gate run (805 OK) and the first pass's focused re-runs are the execution evidence. The report is also saved at `/Users/user/.claude/plans/you-are-working-in-hashed-bonbon.md`.

## First-pass findings

1. Confirmed, minor. `adapters.py:188` checks only that `endpoint` is truthy, so `endpoint: 123` reaches `connect` and raises `TypeError`. Not reachable through `send.send`, because `is_alive` raises first. See M3.
2. Confirmed, minor (QA item). The Pi 1.2.0 changelog (`pi-1.2.0-checked-lines.md:29`) says `isIdle()` is false during run start. That removes the main throw risk. Two gaps remain: the stored-`ctx` assumption, and the `agent_end`→retry gap (see m1). If the call throws anyway, the result is M1.
3. Confirmed. This is part of M1, so major.
4. Confirmed, minor. A turn that is aborted, or a crash between `injected` and `agent_settled`, leaves the message `busy` for good. This matches Claude/Codex and is outside the stated failure model. M2 is the related restart case, and that one is inside the model.
5. Confirmed, minor. `cli/main.py:192-204` `_caller_ident` has no Pi fallback, so an unregistered Pi session gets the "wrap runs inside a Claude Code or Codex session" error (`:253`). This is outside the R8 list, so record it for FA.
6. Confirmed, minor (informational). `whoami` picks one marker (`cli/main.py:294`) and does not fall through to the next. This is the existing shape, which step-0 F1 and plan rev 5 accepted. The extension deletes the outer markers, so the case is rare.
7. Confirmed, minor. `anjir.ts:128` ignores the exit status of `pi.exec`. A failed register (exit 2 on a live name, or `anjir` missing from PATH) leaves a live-looking endpoint and no row, and nothing says why.
8. Partly confirmed, minor. The test gaps are real: nothing drives "`unmatched` then a later `injected` → `busy`", and `is_mid_turn` returns `True` for facts with no `idle` key (`adapters.py:150`). The survivor point is rejected:
   - `pi_delivery_state` mutmut_1 (`False`→`None`) is equivalent, because both are falsy.
   - mutmut_24 (`queued=True` after `injected`) is equivalent, because `delivered` decides every return before `queued` is read.
   - A mutant that deletes `unmatched = True` would be killed by `test_p15`, which expects `None` and would get `queued`.

## Findings (new)

**M1 major: on a failure path the extension acks a retried delivery that it never recorded or injected (invariant 4, the §3.3 duplicate-id rule).**
- Where: `pi-extension/anjir.ts:70-80`.
- Evidence:
  - `seenIds.add(d.id)` (`:70`) runs before `record(...)` and before `pi.sendUserMessage(...)`.
  - Neither call is guarded. If `appendFileSync` throws (ENOSPC/EACCES, or the directory was removed) or `sendUserMessage` throws, the exception leaves the socket `data` listener. That makes it an uncaught exception in the Pi process, which may kill the user's session, and no ack is sent.
  - The adapter then times out after 10 s. `send.py` retries once, the retry hits the `seenIds` branch, gets the ack, and `send` records `sent`. That is a silent success for a message that is not in Pi.
  - On the idle branch, `injected` has already been written and pushed (`:72-73`). If `sendUserMessage` then throws, the next `agent_settled` writes `turn_done` (`:144`), and the message reads `seen` without ever entering a turn. This breaks invariant 1.
  - Spec §3.3 ignores only ids "already accepted **and recorded**".
- Fix:
  - Wrap the body of `handleLine` in `try/catch`.
  - Add the id to `seenIds` only after the record and the `sendUserMessage` call both succeed.
  - On a failure, remove the delivery from `pending`/`injected`, send no ack, and never let the exception leave the listener.
  - The extension has no in-repo test, so add one drive-probe check per branch (record throws; send throws) to the AC15/U1 hands-on list.

**M2 major: records go to the *current* session's log, not to the log of the delivery's own session. Across `/new` this leaves an old message `queued` (or `busy`) for good, in a restart path the spec names.**
- Where: `pi-extension/anjir.ts:102`, `:35-38`, `:143-147`, `:151-154`.
- Evidence:
  - `record()` writes to the shared `eventsPath`. `session_start` reassigns that path on `/new`: same pid, new id (spec §3.3 restart facts).
  - `session_shutdown` does not clear `pending`/`injected`/`seenIds`.
  - So if the extension instance survives `/new`, which the plan names as an assumption (`plan:686`), any delivery still pending or injected at shutdown gets its `unmatched`/`turn_done` written into the new session's `events.jsonl`. The old message's own log never gets the close-out.
  - A pending delivery then reads `queued` for good. `queued` is not shown in UNANSWERED (`views.py:166-167`). This is exactly the silent-`queued` case the `unmatched` record exists to close (§3.1.3).
- Fix:
  - Store the log path in each `Delivery` when it is accepted, and have `record()` write to that path.
  - In `session_shutdown`, write `unmatched` for every pending delivery to its own log, then clear `pending`.
  - Ask the pm (or record a decision) whether injected-not-done deliveries also get a close-out there (relates to FP4).

**M3 minor: in `Pi.deliver`, a garbage ack escapes `send.send`'s error handling.**
- Where: `adapters.py:197`, with `send.py` catching only `(AnjirError, OSError)`.
- Evidence:
  - `sk.makefile().readline()` decodes in strict text mode outside the `try`. A non-UTF-8 reply raises `UnicodeDecodeError` (a `ValueError`), and `send` propagates it after `reserve`.
  - `readline()` has no size limit, and `settimeout(10)` is a limit per receive, not a total deadline. A peer that trickles bytes without a newline holds the call open past the stated 10-second deadline (R4).
  - Same class as FP1.
- Fix: read bytes with `sk.makefile("rb").readline(65536)`, decode inside the `try`, and map any decode or type problem to `OSError`. Enforce one total deadline. Use the `is_alive`-style string check on `endpoint`.

**M4 minor: the extension can corrupt non-ASCII text that arrives split across socket chunks.**
- Where: `anjir.ts:109` (`chunk.toString("utf8")` per chunk), with `adapters.py:191` (`ensure_ascii=False`).
- Evidence: a multi-byte character split between two `data` chunks decodes to U+FFFD on both sides of the split. The injected text then differs from what was sent. Repo texts use `—`/`→` all the time, and large envelopes can span chunks.
- Fix: `sock.setEncoding("utf8")` (StringDecoder), or `ensure_ascii=True` on the Python side.

**m1 minor (QA item): the idle branch trusts `ctx.isIdle()` alone.**
- Where: `anjir.ts:71`.
- Evidence: in the gap between `agent_end` and a retry (spike finding 7), a delivery seen as idle is written `injected` at once. The `agent_settled` of the *earlier* work then writes `turn_done` for it, so it reads `seen` early.
- Fix: also require `lastIdle !== false`. That is the busy window as published, from `turn_start` to `agent_settled`.

**m2 minor: test-strength gaps.**
- Nothing pins `Pi.deliver`'s ack-id mismatch, garbage-ack, or "endpoint missing → `AnjirError`" branches. All 69 `deliver` mutants are `no tests`, and the one manual row covers only the ack drop.
- `test_p03` (f) uses `pid=1`. That works only as non-root: as root, `kill(1,0)` succeeds and the subtest returns `False`, not unknown.
- The extension's 24 probe checks live in `.devrun`, not in the repo.

**m3 minor: other small items.**
- `cli/main.py:709`: the no-marker error message still says "Claude Code session" only.
- `adapters.py:145`: `current_model` passes a non-string `model` straight to the DB.

Checked clean:
- Registration order: flag first, then Claude env, then stdin, then Pi; no Codex arm.
- Identity order Codex→Claude→Pi in all five paths.
- `socket=None`, model source `"extension"`, `register_pi` mirrors the current `register_claude` (`is_installation_seat`, `release`).
- Parser mapping and header-only matching.
- `is_alive` classification table, and no stale guard.
- Frozen additions, owner map, `MOVED`; `CODEX_SANDBOX` is kept.
- The 789-test baseline's intent is kept. No CLI/API contract changes beyond the spec.

I did not block on M1 or M2. Each needs a failure (a throw, or `/new` during work) that the spec's failure model or the plan's named assumptions do not cover. Under §2.6 that makes them strong recommendations for the pm to route, not wrong implementation of the approved contract.

OK
