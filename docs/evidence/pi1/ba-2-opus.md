**Verdict: blocking.** Revision 2 resolves findings 2, 5, 6, 7, 8, 10 and 11. Findings 1, 3, 4, 9 and 12 changed in form, but two pm answers rest on wrong premises: the evidence for the `injected` rule, and the harness order. Both show up in the spec as new gaps.

## Round 1 findings

| # | Status | Spec location |
|---|---|---|
| 1 | **Partly resolved.** `agent_settled` replaces `agent_end`, the busy window is defined, the FIFO assumption is stated, and AC15 now writes out the expected record order. But the `injected` trigger cites evidence that does not show it. See N1. | §3.1.3, §3.3 injector, AC15, AC17 |
| 2 | Resolved. The adapter raises `PiUnknownLiveness`, every consumer is listed, and AC14 checks `alive=?`. One leftover line elsewhere: see N5. | inv. 5, §3.2, R3, AC3, AC14 |
| 3 | **Not resolved.** The `tui`-only registration, the marker removal and the explicit `--harness pi` are all fine. But the "one order Claude, Codex, Pi" contradicts the code and contradicts the spec's own `whoami` text. See N2. | §3.4, R8, AC12 |
| 4 | Resolved for framing and ack. The adapter has no header to send, though: see N3. | §3.2 `deliver`, §3.3, R4, AC4 |
| 5 | Resolved: stale socket unlinked, append mode, shutdown closes, assumption checked live in AC16. The "facts ended" marker is undefined: see N5. | §3.3 step 2 + shutdown, R5, AC16 |
| 6 | Resolved. | AC21, R14 |
| 7 | Resolved. | §3.2, R3, AC3 |
| 8 | Resolved. | AC15 |
| 9 | Resolved for the Pi arm, the `whoami` read and the count (6, then 7). The order wording is part of N2. | §3.4 |
| 10 | Resolved (spike 2 answer 4; log line 29 is the `tool_result` at `08:03:27.173`). | §3.1.5, §3.3 steps 1 and 4 |
| 11 | Resolved. Leftover text: see N5. | §3.1.2, §3.2, R1, AC1 |
| 12 | Citation and republish events resolved. The stale guard is misplaced and would do harm: see N6. | §3.3 republish paragraph |

## New findings

**N1 — blocking — §3.1.3 `injected` bullet, §3.3 injector, AC15. The evidence does not show that each delivery becomes its own `message_start` with matching text. The pm answer 1 premise is wrong.**
- **What the evidence says:** `spike2-report.md` answer 1 states the probe "cannot show exact follow-up text in those events", and that content "was often an array" the logger did not decode. Yet the spec presents `message_start` `08:03:49.377` as the queued delivery's text entering its turn.
- **The counts don't match:** `spike2-events.log` has 3 `input` events (lines 4, 7, 19: the RPC prompt, A and B) but only 2 user `message_start`s (lines 12 and 60). The report says both A and B were answered. So one sent message has no `message_start` of its own, and a 1:1 mapping is not established.
- **The comparison is undefined:** the delivered text is `envelope + "\n\n" + text` (`send.py:136`, multi-line), and Pi content can be an array of blocks. "Equals the delivered text" doesn't say how to compare against an array.
- **No fallback:** a message that never matches stays `queued` forever, and `turn_done` never fires for it (it needs `injected`).
- **After the fix, either:**
  - the pm reruns the probe with text logging and records how each follow-up maps to a user message and what form its content takes; or
  - the spec states the 1:1 mapping as an assumption, defines the comparison (string content, or the text blocks joined), and defines what happens to an `accepted` record still unmatched at `agent_settled`.
- This is an evidence question, so it goes to the pm.

**N2 — blocking — §3.4 Registration and Caller identity, R8, AC12, O3; decision row `docs/decisions.md:269`. "One order Claude, Codex, Pi" contradicts the existing identity order. The pm decision as worded is wrong.**
- **The code checks Codex first:** so-ref `identity.py:9-10` (`("codex", tid), ("claude", sid)`), `sessions.py:462-478` (`_caller_row`/`_caller_name`, "CODEX_THREAD_ID first"), and `cli/main.py:280-287` (`whoami`).
- **That order is on purpose:** the comment at so-ref `sessions.py:473` reads "a Codex run started from a Claude Bash inherits CLAUDE_CODE_SESSION_ID; the innermost harness wins".
- **AC12 would cause a regression:** it requires "Claude, Codex, Pi everywhere". Built literally, that puts Claude first in identity, and a Codex child of Claude then resolves as the Claude session.
- **The spec contradicts itself:** `whoami` is described as "(Codex, Claude, then Pi)".
- **The register arm invents a Codex path:** it describes "a `CODEX_THREAD_ID` takes a `register_codex`-shaped path". No `register_codex` exists (grep over master and so-ref). The so-ref register arm is Claude-only (`cli/main.py:684-692`), and §2 puts non-Claude registration other than Pi in FA scope.
- **After the fix:**
  - identity keeps the existing Codex-then-Claude order and checks Pi last;
  - registration is Claude (env or stdin) first, then Pi (explicit `--harness pi`, or `PI_SESSION_ID`), with no Codex path;
  - AC12 asserts that order, including the Codex-inside-Claude case;
  - the pm restates row 269 to match.
- This keeps everything answer 3 was meant to achieve: an inherited `PI_SESSION_ID` never overrides Claude, and the extension removes the outer markers.

**N3 — minor — §3.2 `deliver`, §3.3 framing, R4. The adapter does not "already have" the header. The pm answer 4 premise is wrong.**
- `Adapter.deliver(s, text)` receives only the joined text (`adapters.py:137`, `:246`; `send.py:136`); `msg_id` and the header live in `send.send`.
- **After the fix:** the spec says `Pi.deliver` takes `id` and `header` from the leading `[anjir conv=… msg_id=… ` of the text (it is always the head, `envelope.py:12`, `:55-57`). Otherwise it names the `deliver` signature change in `send.py` as a listed send-path addition (invariant 8).

**N4 — minor — §3.2 `deliver`, §3.3 Acknowledgement. A missed ack causes a retry, so the message can be injected twice.**
- `send.py:131-141` retries once on any `OSError`, timeouts included, not only on connection errors as the spec says. So an ack that comes back after the 10-second deadline triggers a second `deliver` of a message the extension already accepted.
- **After the fix:** one of these holds:
  - the extension ignores a repeated `id` and acks it again;
  - an ack timeout raises `AnjirError`, which is not retried;
  - the spec states that duplicates are accepted.

**N5 — minor — §3.1.2 last sentences, AC1 vs invariant 5, AC3; §3.3 shutdown. Leftover text contradicts the new liveness rule.**
- §3.1.2 says "a missing or unparsable facts file gives `None` for every fact (invariant 5)". AC1 says unreadable facts mean "every fact method returns `None` … never a raise". Both contradict `is_alive` raising `PiUnknownLiveness` (invariant 5, R3, AC3).
- "Marks its facts ended" names a field that is not in the facts shape (§3.2) and that no reader uses.
- **After the fix:** `is_alive` is excluded from those two sentences, and the "ended" marker is either defined with its reader, or dropped (pid plus missing socket already gives `False`).

**N6 — minor — §3.3 republish paragraph (finding 12). The stale guard is placed wrongly and would misreport long turns.**
- The guard Claude and Codex use is a read-side mtime check inside `is_mid_turn` (`adapters.py:118-122`, `:223-227`; `STALE_AFTER = 600`, `adapters.py:14`). Their logs keep being written during a turn.
- Pi's `facts.json` is written only on `turn_start`, `agent_settled` and `model_select`, and the extension "adds no timers". The same guard on that file would report any turn longer than 10 minutes as idle; `views.py:112` reads it.
- §3.2 `is_mid_turn` doesn't mention the guard at all.
- **After the fix:** §3.2 states which file and age the Pi guard reads, and what it reports, without turning a long running turn into idle. Or the guard is dropped, with the reason (`agent_settled` is reliable).

**N7 — minor — §3.3 step 1. Removing `CODEX_SANDBOX` erases a fact about the process.**
- `CODEX_SANDBOX` says the process is sandboxed. `_session_dead` uses it to distrust connect and `lsof` (so-ref `sessions.py:412-413`). Removing it from a Pi running inside a Codex sandbox would make those probes trusted again.
- **After the fix:** only identity markers are removed (`CLAUDE_CODE_SESSION_ID`, `CLAUDE_CODE_MESSAGING_SOCKET`, `CODEX_THREAD_ID`), or the spec states why removing `CODEX_SANDBOX` is safe.

## Facts I verified myself
- The note's sha256 matches `fa776050…aa39`. The `spike2-report.md` sha256 matches `f862b80c…253b5db8`.
- All cited `spike2-events.log` timestamps exist: `08:03:27.173` (line 29), `08:03:28.693` (38), `08:03:49.373`/`.377` (59–60), `08:03:55.797` (74).
- The 3 inputs against 2 user `message_start`s, from lines 4, 7, 12, 19 and 60.
- master `views.py:76-81` and `:288-294`; `adapters.py:14`, `:18-19`, `:118-122`, `:137-145`, `:223-227`, `:281-292`; `handover.py:284`, `:293`, `:336`; `notices.py:85-93`; `send.py:116-141`; `envelope.py:10-29`, `:55-57`; `protocol.py:23-24` (4 markers).
- so-ref `identity.py:6-18`, `sessions.py:405-478` (the exception→`None` is at `:422-423`; the spec's `:418-419` is the call itself, which is harmless), `cli/main.py:279-297`, `:684-702`.
- No `register_codex` anywhere. The so-ref plan has Task 9 at `:233` and "expected `773`" at `:248`.
- Decision rows 268 and 269.
- Seat rule: the author is kenari/glm-5-3 and this review runs on Opus 5.5.

## Not verified
- `types.d.ts:212-219` (`ctx.mode`), `:636-641` and `:905-922`: they are not in the copy. I have only the pm answers and spike 2's quotes.
- Whether `session_start` fires under `pi -p` at all (spike 2 answer 6: not tested). AC24 covers it live.
- Unlinking a genuine stale socket (spike 2 answer 5: not tested). AC16 covers it.
- The echoed `1` itself: the log shows only the `tool_result` time, and the value rests on the report's RPC output.
- Whether `scripts/traceability.py` exits 0 (author-reported; I did not run it).

blocking: the follow-up `injected` rule rests on spike evidence that doesn't show one text-matching user message per delivery (3 inputs, 2 user messages, text not logged), with no defined comparison and no fallback; the "Claude, Codex, Pi" order reverses the existing Codex-first identity order (so-ref `identity.py:9-10`, `sessions.py:473`) and invents a Codex register path
