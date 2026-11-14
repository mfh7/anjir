**Verdict: blocking.** Revision 3 resolves N1 through N7 in their core rules, and the spike 3 citations behind the matching rule check out. One new gap blocks: the new `unmatched` mark has nowhere to show. The spec says `anjir status` shows it "in the delivery column", but `status` has no such column. `status` also never lists a `queued` message, so a stuck delivery stays invisible, which is the failure N1 was meant to close.

## Round 2 findings

| # | Status | Spec location |
|---|---|---|
| N1 | **Rule resolved; display part not resolved.** The matching rule, the FIFO list, the `unmatched` record at `agent_settled` and the `queued` mapping are all stated, and the cited spike 3 lines say what the spec says. The pm answer's premise that `status` has a delivery column is wrong: see new finding 1. | §3.1.3, §3.2 `pi_delivery_state`, §3.3 injector, R2, R6, AC25 |
| N2 | **Resolved for identity.** Identity is Codex, then Claude, then Pi, matching so-ref `identity.py:9-10`, `sessions.py:473` and `whoami` at `cli/main.py:279-287`. `register_codex` is gone. Where the explicit `--harness pi` flag sits in the register order is contradictory: see new finding 2. | §3.4, R8, AC12, O3 |
| N3 | Resolved. The head is the first characters of the text (`envelope.py:12`), `envelope_header` is at `:55-57`, and `AnjirError` is not retried (`send.py:139-140`). | §3.2 `deliver`, §3.3, R4 |
| N4 | Resolved in the text. The check of the extension's side is unverifiable as written: see new finding 4. | §3.3 Duplicate id, AC4 |
| N5 | Resolved. | §3.1.2, AC1, §3.3 shutdown, R5 |
| N6 | Resolved. The guard is dropped and the reason is stated. One citation is wrong: see new finding 3. | §3.2 `is_mid_turn`, §3.3 republish paragraph |
| N7 | Resolved. `CODEX_SANDBOX` is kept (so-ref `sessions.py:412-413`). | §3.3 step 1 |
| Restart facts | Applied. Every cited log line checks out. | §3.3 step 2 and shutdown paragraph |

## New findings

**1. Blocking: the `unmatched` mark points at a `status` column that does not exist, so a stuck delivery stays hidden.**
- **Where:** R9, AC25, AC15 (the "shows as `unmatched` in `status`" sentence and "observes `queued`/`busy`/`seen` … (`anjir status --conv <id>`)"), and §3.4 Views ("the one real view change: `_is_default_name`").
- **`status` has no delivery column:** it renders only CONVERSATIONS, NEEDS ATTENTION, OPEN VERDICTS, UNANSWERED and UNDELIVERED EVENTS (`cli/render.py:85-99`).
- **`status` hides `queued` messages:** UNANSWERED keeps only `stale`, `seen` and `expired` (`views.py:166-168`). Because `pi_delivery_state` returns `queued` for an unmatched message, `reply_state` returns `queued` before its stale fallback can run (`views.py:101-102`). The message therefore never appears in `status`. The one exception is OPEN VERDICTS, for messages that ask a verdict (`views.py:147-152`).
- **Only `log` shows per-message state:** `cli/render.py:107`.
- **No reader is named:** no adapter function that reads the `unmatched` record is defined in §3.2, and R11's "exactly" list of frozen-surface changes leaves it out.
- **§3.4 contradicts itself:** it still says `_is_default_name` is the only view change.
- **The pm answer's premise ("`anjir status` marks it `unmatched`") is wrong** for the same reasons.
- **After the fix:**
  - The spec names the reader, for example a stdlib `pi_unmatched(objs, header)` in `adapters.py`, and adds it to R11 and `MOVED`.
  - It names the exact output lines that show the mark: the `log` status field, and an UNANSWERED entry in `status` (the filter at `views.py:167` admits it).
  - §3.4 Views lists this change.
  - AC25 asserts those concrete lines.
  - AC15 uses `anjir log --conv <id>` to observe `queued` and `busy`.

**2. Minor: the place of `--harness pi` in the register order is contradictory.**
- **Where:** §3.4 Registration, R8, AC12.
- **§3.4 and R8:** Claude (environment or stdin) is checked first and "the arm returns". The flag reaches Pi only because the extension has already removed the Claude markers.
- **AC12:** "`--harness pi` selecting Pi even under an inherited `CLAUDE_CODE_SESSION_ID`" requires the flag to win over the Claude check.
- **Stdin risk:** the so-ref Claude arm reads stdin whenever stdin is not a TTY (`cli/main.py:685-689`). Under `pi.exec`, a Claude-first check would read the child's stdin before it honours the flag.
- **After the fix:** one stated precedence. Recommended: an explicit `--harness pi` is decided before any Claude environment or stdin read. Without the flag, the order is Claude (environment or stdin), then `PI_SESSION_ID`. §3.4, R8 and AC12 all say the same.

**3. Minor: two wrong or stale evidence citations.**
- **Wrong line range:** §3.3 republish paragraph cites `spike3-events.log:796-804`. That file has 260 lines. `spike3-report.md:5` cites `:796-804` of `types.d.ts`, not of the log. The pm answer N6 says ":796-804 as cited in its report", which is ambiguous.
  - The observed single `agent_settled` after queued work is at `spike3-events.log:165` (probe 4) and `:212` (probe 5).
  - Probe 3 (lines 57-111) logged no `agent_settled` at all.
- **Spike 2 still used as follow-up evidence:** the `injected` bullet in §3.1.3 still cites the follow-up `message_start` at spike 2 `08:03:49.377` as evidence. The pm answer withdrew spike 2 for this mapping.
- **After the fix:** the spec cites `types.d.ts:796-804` (as quoted in the report) or log lines 165 and 212. The spike 2 follow-up citation is replaced with `spike3-events.log:95` and `:105`.

**4. Minor: AC4 claims to test the extension's duplicate-id behaviour, which no criterion can reach.**
- **Where:** AC4, §3.3 Duplicate id.
- AC4 is a Python unittest ("pins against a live extension-side reader").
- §4.1 says no test imports the `.ts` file, and AC17 assigns the extension's live behaviour to AC15 and AC16. Neither of those includes a duplicate delivery.
- **After the fix:**
  - AC4 says plainly that its Python reader is a fake, which pins the adapter side (a resend of the same `id` plus the ack).
  - The extension's rule gets a check: one duplicate-`id` delivery in AC15 or AC16, expecting one `accepted`/`injected` record and one user message.
  - Or the spec states that the extension's rule is checked only by reading the code (AC18).

**5. Minor: what happens to a delivery after its `unmatched` record is not stated.**
- **Where:** §3.1.3 Unmatched close-out, §3.3 injector, R6.
- The spec doesn't say whether the delivery leaves the pending list at that `agent_settled`.
- **If it stays:**
  - A later `agent_settled` could write another `unmatched` record.
  - A later byte-equal user message would write `injected`, and the message would go on to `busy`/`seen` while R9's label still says `unmatched`.
- **After the fix:** the spec states that the delivery is removed from the pending list once `unmatched` is written (or that it stays, and how R9 renders that case).

**Not a spec finding:** the §2.2 design-review row in `docs/decisions.md` (the last row) names "AC15 (record order incl. two identical texts)" as the verifier. AC15 uses two distinct texts, and §3.1.3 says AC15 does not force the identical-text order. The pm should correct that row.

## Facts I verified myself
- **Hashes:** the note's sha256 is `fa776050…aa39`. The `spike3-report.md` sha256 is `53b2418b…f5e8`, matching the pm answers.
- **`spike3-events.log` lines** (FIFO and multi-line evidence):
  - `:70-73`: sends and inputs FU-2 then FU-3, with `followUp`.
  - `:95-96` and `:105-106`: their user messages, in order.
  - `:150-151` and `:160-161`: two identical SAME messages.
  - `:180` and `:192-193`: the multi-line envelope, byte-identical.
- **`spike3-events.log` lines** (restart, stale-socket and headless facts):
  - `:214-221`: `/new`, `/reload` and `--continue`, as the spec states.
  - `:224-227`: stale socket, `EADDRINUSE`, `ECONNREFUSED`, unlink, then `listen` succeeds.
  - `:229` and `:243`: `print`, `startup`, `hasUI:false`.
- **`agent_settled`:** it appears at lines 19, 56, 165, 212, 240 and 259, and probe 3 has none.
- **Master code:** `envelope.py:10-14` and `:55-57`; `send.py:22-39` and `:116-142`; `adapters.py:134-141` and `:244-246`; `views.py:72-116`, `:140-170` and `:281-330`; `cli/render.py:85-112`.
- **so-ref code:** `identity.py:5-17`, `sessions.py:410-415` and `:470-476`, `cli/main.py:279-290` and `:684-692`.
- **`register_codex`:** no match in `anjirlib` or in the so-ref code.
- **Seat rule:** the author is kenari/glm-5-3; this review runs on Opus 5.5.

## Not verified
- `types.d.ts` lines (`:212-219`, `:636-641`, `:796-804`, `:905-922`): not in this copy.
- Whether `ctx.isIdle()` is false during the roughly 2.8-second startup gap between `input` and `agent_start` (`spike3-events.log:4-5`). This is O2's open question and was not probed.
- Whether `traceability.py` exits 0: author-reported, not run by me.

blocking: the `unmatched` mark that N1 relies on has nowhere to render: `status` has no delivery column and never lists a `queued` message (`views.py:166-168`, `cli/render.py:85-99`), so a stuck delivery stays invisible; the spec must name the reader and the exact `log`/`status` lines, list them in §3.4 and R11, and assert them in AC25
