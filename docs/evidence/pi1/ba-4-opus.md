**Verdict: OK.** Revision 4 resolves my round 3 findings 1–5 and applies the pm answers as written. The C2 choice (an `unmatched` record makes `pi_delivery_state` return `None`) matches the note's delivery-state invariant and the code. Three new minor findings remain; none would send the team the wrong way.

## Round 3 findings

| # | Status | Spec location |
|---|---|---|
| 1 (blocking) | **Resolved.** There is no longer any `unmatched` label, delivery column or R9 render branch. A header-matched `unmatched` record now gives `pi_delivery_state` → `None`, and `reply_state` falls back to `unacked`, then `stale`. A stuck delivery therefore shows in `anjir log` and in the UNANSWERED list of `status`. §3.4 Views keeps `_is_default_name` as the only view change, and R11 needs no new entry because no new reader is added. AC25 asserts `None`, then `unacked`/`stale`, then `unanswered_data`. AC15 now observes through `anjir log --conv <id>`. | §3.1.3 close-out (l.57), §3.2 `pi_delivery_state` (l.71), R2, R6, R9, AC25, AC15 |
| 2 | **Resolved** in §3.4, R8 and AC12. An explicit `--harness pi` is decided first, before any Claude environment or stdin read. Without the flag the order is Claude (environment, then stdin), then `PI_SESSION_ID`. O3 still carries the old wording: see new finding 2. | §3.4 Registration (l.95), R8, AC12 |
| 3 | **Resolved.** The bad `spike3-events.log:796-804` citation is gone, and `types.d.ts:796-804` is cited only as quoted in the spike 3 report. The withdrawn spike 2 `08:03:49.377` citation is replaced by `spike3-events.log:95` and `:105`. | §3.1.3 `injected` bullet, §3.3 republish paragraph |
| 4 | **Resolved in principle.** AC4 now says its reader is a fake that covers the adapter side only, and AC15 adds a live duplicate-`id` check. That check has no stated method: see new finding 1. | AC4, AC15 |
| 5 | **Resolved.** When the extension writes `unmatched`, it removes that delivery from the pending list, so there is no second `unmatched` and no later `injected`. The §3.3 duplicate-id rule keys on ids already accepted, not on the pending list, so a late retry of the same id is still ignored after the removal. | §3.1.3, §3.3 injector (l.87), §3.3 Duplicate id (l.83), R6 |
| Design-review row (note) | **Applied.** A correction row was appended to `docs/decisions.md`. | — |

**Is the pm answer to finding 1 (C2) correct? Yes.**
- **Intent:** the note defines `queued` as "accepted but not yet inside a turn" (`docs/intent/pi1.md:49`, `:164`). Once the follow-up queue has drained without a match, the extension can no longer say the message is not yet inside a turn. `None` is the honest reading, and it is the B2a meaning of `None` (`send.py:23`).
- **Invariant 1 holds:** no path produces a false `seen`.
- **Accepted cost:** if the Pi session is alive and mid-turn again, the fallback reads `unacked` rather than `stale` (`views.py:112`, `:116`). The design-review row already records that the cause is visible only in `events.jsonl`.

## New findings

**1. Minor: AC15's duplicate-`id` step does not say how QA sends the same id.**
- **Where:** AC15, the "Duplicate-id delivery" sentence (l.148).
- **Evidence:** AC15 says "a manual resend of the same delivered text". But anjir's only resend path, `--resend-of`, creates a new message that carries `resend_of` (`anjirlib/core/send.py:43`, `:60-61`, `:174-190`; `cli/main.py:431`). That gives a new `msg_id` and header, so the extension would treat it as a second delivery.
- **Risk:** QA could follow the text literally and get a false fail, or misread two records as a pass.
- **Must be true after the fix:** AC15 names the method. For example: write the identical recorded line `{"id":…,"header":…,"text":…}` straight to the session's endpoint socket, expect the ack line `{"ok": true, "id":…}` back, and then expect one `accepted` (or `injected`) record and one user message for that id.

**2. Minor: O3 still describes registration as "Claude then Pi".**
- **Where:** O3 (l.162).
- **Evidence:** it contradicts the flag-first precedence that §3.4, R8 and AC12 now share. It does not misdirect the work, because §3.4, R8 and AC12 agree with each other.
- **Must be true after the fix:** O3 says "registration: an explicit `--harness pi` first; without it, Claude then Pi", or simply refers to §3.4.

**3. Minor: AC15 and AC25 have wording that is unobservable or implicit, and one citation is off by a line.**
- **AC15 (l.148):** says an unmatched delivery "reads `None` in `pi_delivery_state`". A hands-on QA cannot observe a parser's return value. What QA can observe is `unacked`, then `stale`, in `anjir log --conv <id>`.
- **AC25:** asserts the message appears in `unanswered_data` without saying "after `STALE_AFTER`". The filter keeps only `stale`, `seen` and `expired` (`views.py:167`), so before `STALE_AFTER` the message is not there.
- **Citation:** the `log` reply state is rendered at `cli/render.py:107`. The cited `:105-106` are the status lines just before it.
- **Must be true after the fix:**
  - AC15 states the observable `log` reading.
  - AC25 ties its `unanswered_data` assertion to the after-`STALE_AFTER` case.
  - The citation reads `:105-107`.

## Facts I verified myself
- **Hash:** the `docs/intent/pi1.md` sha256 is `fa776050…aa39`.
- **Seat rule:** the author is zai/glm-5.3 and this review runs on Opus 5.5.
- **Code, master** (the `views.py` lines 60–175 are identical in so-ref):
  - `views.py:92-116`: `reply_state` and its fallback.
  - `views.py:111-114`: an exception gives `busy=None`, which reads `stale`.
  - `views.py:159-174`: the `unanswered_data` filter is at `:167`.
  - `send.py:22-23`: `delivery_state` returns `None` when it "cannot be told".
  - `cli/render.py:94-95`: `status` renders the UNANSWERED list.
  - `cli/render.py:102-108`: the `log` status field, with `reply_state` at `:107`.
  - `adapters.py:14`: `STALE_AFTER = 600`.
- **Code, so-ref:** `cli/main.py:684-692`. At `:685-686` the Claude arm reads stdin whenever `CLAUDE_CODE_SESSION_ID` is unset and stdin is not a TTY.
- **Spike 3 log:**
  - The file has 260 lines.
  - `:95` and `:105` are the user `message_start` lines for "Reply exactly FU-2." and "FU-3.".
  - `:165` and `:212` are single `agent_settled` lines from two different pids (probes 4 and 5).
- **Spec text:**
  - No body text still says the message "stays `queued`" or refers to a delivery column.
  - The diff touches only the passages the pm answers name.
- **Traceability:** `python3 -B scripts/traceability.py` printed `OK: 14 requirements, 24 criteria`. The copy is still clean after running it.

## Not verified
- The `types.d.ts` ranges are not in this copy.
- O2, whether `ctx.isIdle()` is false during the gap between `input` and `agent_start`, is still unprobed (unchanged from round 3).
- There is an unrelated existing message status `unmatched` (`send.py:101`, a reply-to mismatch). The new Pi record lives only in `events.jsonl` and is never rendered, so I found no collision, but I did not trace every reader of that status.

OK
