# ANJIR C3: seat handover with ownership

Status: revision 9, 2026-09-25. Rev 7 adds the seat-rebound guard found while writing the plan (§5); rev 8 applies Fabian's plan review (one-turn launch, cancel notices, one seat per session, claim re-check). It applies Fabian's rev 1, rev 3 and rev 4 reviews and Luna Maya's rev 2 to rev 5 reviews (anjir conversation `c3-spec-review`); see §11. Author: Claude Code (`claude-opus-5-5`, session `pm`, native `28f73539`). Design agreed with the user in chat on 2026-09-25 (approach A: a handover moves a roster seat, and only after the receiver is proven ready). Rev 9 applies Luna Maya's rev 2 plan review (accepted notice ordered after in-flight notices) and Fabian's three rev 2 notes.

Builds on: C1 roster (`700eb11`), C2 team name (`a4e6c46`), B2b verdicts (`655314c`).

## 1. Problem

Incident 2026-09-25. The orchestrator `claude-2cf7db84` ran out of context at 02:00 and handed its role to Fable (`claude-d755bdc4`), who was to restart the pane and brief a new Opus session. The restart worked, but the classifier refused the briefing. Fable stopped and left a note for the user. Nobody owned the orchestrator's open work from 02:00 to 06:10, while the Atria runner had finished at 04:22. About 4 hours were lost.

Three causes, all verified:
- **Ownership ended before the new owner started.** The old orchestrator let go at the moment it asked for the handover. Nothing kept it, or anyone, responsible until the new session was working.
- **A new session looks dead until its first reply.** `claude --model opus` with no prompt has no assistant turn, so `anjir status` shows `model=?` and a watcher cannot tell it is alive.
- **A new session starts in plan mode.** `~/.claude/settings.json` has `"defaultMode": "plan"`. An orchestrator in plan mode cannot act, so even a successful briefing would have stalled.

The user's rule: if the new orchestrator is not ready (not alive, wrong model, not in auto mode), the handover is cancelled and the sender stays orchestrator, so no work waits.

## 2. Goal

- A role (a C1 seat, for example `pm`) always has exactly one owner, or is visibly vacant.
- Ownership moves only when the receiver is alive, runs the requested model, is in the required permission mode, and says so itself.
- Until then the sender keeps the seat and is told, within minutes, when the handover has not happened.
- A handover is fast: a new session started with the launch command accepts in its first turn. No step needs a long background wait (memory `feedback-session-switch-must-be-fast`).

## 3. Non-goals

- anjir does not start, close or restart sessions or tmux panes. It prints the launch command; the sender (or the user) runs it.
- No routing. anjir never picks a receiver; the sender offers, a session accepts.
- No general task lease (B2 stays deferred). The unit of ownership is the seat.
- Codex has no plan mode. The permission-mode check applies to Claude receivers only.
- No outbox path for `handover`, `accept` or `cancel`. They write the database directly. Inside the Codex sandbox the database is read-only, so these commands exit 2 there with `handover needs a writable anjir database; run it outside the Codex sandbox`. A Codex session can still take a seat by running `accept` outside the sandbox. The seat this slice is for, `pm`, is held by Claude.

## 4. Commands

### 4.1 `anjir handover --seat SEAT --file PATH [--model M] [--permission-mode P] [--to NAME] [--backup NAME]`

Run by the current holder of SEAT. It creates an **offer**:
- The caller is identified like `whoami` (C1 §4). It must be the session bound to the name SEAT; otherwise exit 2 `handover: you do not hold seat SEAT`.
- SEAT must exist in the roster (C1 §3). An invalid roster is exit 2 with the roster error.
- PATH must exist; it is stored as an absolute path. anjir does not read it.
- `--model M` (default: none): a substring the receiver's model must contain, for example `opus`.
- `--permission-mode P` (default `auto`): the mode a Claude receiver's transcript must show.
- `--to NAME` (optional): only the session with this name may accept. A NAME that is a roster seat is refused at once with `handover: --to NAME holds seat NAME; a session holds one seat`, since that session could never accept (§4.2 check 2). Without it, any session may accept (the normal case, because a freshly launched session's name is not known yet).
- `--backup NAME` (optional): a live session that is told instead of the sender if the sender is dead when a notice is due (§6). It must be a registered session name; exit 2 otherwise.
- At most one open offer per seat. A second `handover` for the same seat is exit 2 `handover: seat SEAT already has an open offer (anjir handover cancel --seat SEAT)`.

Output, on stdout:
```
offer h-<id> for seat pm: open until accepted or cancelled; you still hold pm.
launch: claude --model opus --permission-mode auto 'Run anjir whoami, then run anjir handover accept --seat pm, then read /abs/path/remember.md and continue as pm.'
```
The `--model` part of the launch line appears only when `--model` was given, using M as given. The prompt is printed with `shlex.quote`, so the line can be pasted as is. The line is a suggestion; nothing runs it.

The prompt runs `anjir whoami` as a first tool call on purpose. Within one turn, once a tool call has finished, the assistant record holding that `tool_use` (with its `model` field) is already in the transcript while the next tool call runs (verified by Fabian on 2026-09-25); while the first tool call of a turn runs, no assistant record of that turn exists yet. So `accept` as the second tool call sees the model, and everything happens in one turn: no second turn is needed, which a fresh session would never get without user input. The launch prompt is also the first user record, so `permissionMode` exists before `accept` (§8).

The offer is also recorded as an event `handover_offered`.

### 4.2 `anjir handover accept --seat SEAT`

Run by the receiver. Checks, in this order; the first failure is exit 2 with its message and an event `handover_refused` (reason), and the offer stays open:
1. An open offer for SEAT exists, and SEAT is still bound to the sender (§5 seat rebound; this is checked first, inside the transaction, and a rebound offer is cancelled there).
2. The caller is identified like `whoami` and is a registered session. If the offer has `--to`, the caller's name must equal it. The caller must not hold a roster seat: a caller whose name is a seat in the roster is refused with `you hold seat X; a session holds one seat`. One session holds at most one seat, so no two seats' histories are ever merged by the rename.
3. The caller is not the sender.
4. The caller is alive (adapter `is_alive`).
5. If the offer has a model: the caller's current model (adapter `current_model`, falling back to `last_model`) contains M. Unknown model is a failure.
6. If the caller is Claude: the `permissionMode` of the **last** `type == "user"` record in its transcript equals P. A transcript with no such field is a failure (`permission mode unknown`), never a pass.

When all pass, in one `tx()` opened by `accept` (the only transaction; nothing inside opens another):
- Only the sender's `sessions` row is renamed to its automatic name (`claude-<first 8 of native id>` or `codex-<uuid tail>`, the names `register` and `codex-stop` already give): `UPDATE sessions SET name=<auto> WHERE harness=? AND native_id=?`. Messages and notices are not touched. Everything addressed to or sent by SEAT stays under SEAT, so open blocks, pending verdict requests, unread replies and notices pass to the new holder with the name, exactly as C1 §4 decided ("a seat is where the work lives"). No `adopt` is needed. The sender loses its history as SEAT; that is the C1 decision.
- The caller is bound to SEAT through the rename path of `upsert_session`, so its own history under its automatic name joins SEAT. `upsert_session` opens its own `tx()` and `tx()` does not nest (`BEGIN IMMEDIATE`), so its body moves into a helper `_bind_session(conn, ...)` that runs inside the caller's transaction; `upsert_session` keeps its liveness refusal and calls `_bind_session` inside its own `tx()`. `accept` calls `_bind_session` directly after renaming the sender's row, so the name SEAT is already free. If any step raises, the transaction rolls back: the sender still holds SEAT and the offer stays open.
- The offer is closed with state `accepted`; event `handover_accepted`.

After the commit (outside the transaction, because a delivery cannot be part of a SQLite transaction), as C1 §4 does for `register --name`:
- The seat profile is delivered to the caller with `_send_profile`. A failed delivery never undoes the handover: it is recorded as event `profile_failed`, and `accept` prints `profile for seat pm not delivered: <reason>; run anjir whoami`. The seat does not move silently, since `accept` itself prints the new seat.

- A handover notice (§6) goes to the old sender, identified by `(from_harness, from_native)`. Before sending it, `accept` waits until no other `claimed` row of this offer is in flight (poll every 0.2 s, at most `HANDOVER_ACCEPTED_WAIT = 10` s). A `timeout` or `sender_dead` notice claimed just before the accept committed is therefore delivered before the `accepted` notice, so the last notice the sender reads is the true state. After 10 s it sends anyway (ceiling: a delivery hanging longer than 10 s can still arrive after `accepted`). Text: `handover of pm accepted by <native id>; you no longer hold pm. Information only: do not reply to this message.`

Output: `you now hold seat pm (from <old sender's automatic name>)`.

Note: today `register --name pm` refuses while `pm` is bound to a live session (`upsert_session`, "bound to a live session"). That stays. `handover accept` is the only way to move a seat that a live session holds.

### 4.3 `anjir handover cancel --seat SEAT`

Run by the sender (or with `--by-user`, by anyone, like `waive`). Closes the offer with state `cancelled`; event `handover_cancelled`. Exit 2 if there is no open offer or the caller is not allowed.

### 4.4 `anjir status`

A new section after SESSIONS, shown only when an offer is open:
```
HANDOVER
  pm  from pm (claude 28f73539)  open 4 min  model~opus mode=auto  to=any  backup=fabian
```

## 5. Automatic cancel

An open offer is closed with state `cancelled` and reason `receiver dead` when it has `--to` and that session is dead.

An open offer is also closed with state `cancelled` and reason `seat rebound` when the session bound to the name SEAT is no longer the sender `(from_harness, from_native)` (for example the sender died and another session took SEAT with `register --name`). `accept` checks this first, inside its transaction, and refuses with `no open offer for seat SEAT` after closing the offer; `handover_checks` checks it for every open offer. Without this guard a later `accept` would take the seat from a live holder who never offered it. Every automatic cancel (`receiver dead`, `seat rebound`) sends condition `cancelled:<reason>` through the §6 notice path to the sender if alive, else the backup: `handover of pm cancelled: <reason>. You still hold pm.` (for `seat rebound`: `... cancelled: seat rebound to <name>.`) followed by `Information only: do not reply to this message.` An offer without `--to` never auto-cancels on its own; it stays open until accepted or cancelled, because the sender still holds the seat and the offer costs nothing. These checks run where §6 runs.

## 6. Notices

Constant `HANDOVER_NOTICE_AFTER = 180` seconds. A fresh Claude session with a first prompt answers in well under that; the value is a bound on real session-switch time, not a background wait.

When an offer has been open for `HANDOVER_NOTICE_AFTER` without being accepted, a notice is due, once per offer:
```
handover of pm not accepted after 3 min: you still hold pm. Continue the work in <file>, or run anjir handover cancel --seat pm. Information only: do not reply to this message.
```
A refused accept (§4.2) makes a notice due at once: `accept` sends it itself after recording the refusal, without waiting for the watcher. The notice carries the refusal reason, once per distinct reason:
```
handover of pm refused for <caller>: permission mode is plan, need auto. You still hold pm. Information only: do not reply to this message.
```
Recipient: the sender if alive; else `--backup` if given and alive; else nobody, and the offer appears in `status` NEEDS ATTENTION as `handover of pm: sender dead, no live backup, seat unowned`.

**Handover notices do not use the `notices` table.** `flush_notices()` selects pending rows through `_pending_rows()`, which joins `notices` to a `messages` row the target sent and that is still unanswered. An offer has no `messages` row, so such a notice would never be flushed. Handover notices use their own small path instead, `_handover_notice(conn, offer, condition, text, adapters)`:
- Recipient: the session with `(from_harness, from_native)` if alive (`session_by_native`, adapter `is_alive`); else the session named `--backup` if given and alive; else nobody.
- Dedup, atomic, with recovery of a stranded claim. Constant `HANDOVER_CLAIM_STALE = 60` seconds (a delivery takes at most a few seconds: the socket timeout is 2 s). In one `tx()`:
  - `INSERT OR IGNORE INTO handover_notices(offer_id, condition, recipient, state, claimed_at) VALUES(?, ?, ?, 'claimed', now)`; if a row was inserted, this check owns the claim;
  - else `UPDATE handover_notices SET claimed_at=now, recipient=? WHERE offer_id=? AND condition=? AND state='claimed' AND claimed_at < now - HANDOVER_CLAIM_STALE`; if a row changed, this check has reclaimed a claim whose owner died between claim and delivery;
  - else the condition is sent, or in flight in another process: do nothing.
  - Before either insert or reclaim, in the same `tx()`, re-read the offer: for `timeout`, `sender_dead` and `unowned` its state must still be `open`, else do nothing (an `accept` or cancel in another process may have closed it after the checks read it).

  After the commit, deliver with the adapter (like `_send_profile`: no conversation, no hop, no `messages` row). On success, `UPDATE ... SET state='sent'` in a new `tx()`. On failure, `DELETE` the row in a new `tx()`, so the next check retries at once. A process that dies after claiming leaves a `claimed` row that the next check after 60 s reclaims (who runs checks: below). A duplicate is possible only if one delivery takes longer than 60 s; that is the accepted ceiling (at least once, never zero, for `timeout`, `sender_dead` and `unowned`, which the checks can rebuild from the offer row; `accepted` and `cancelled:<reason>` are sent once, best effort, and a failed delivery is only recorded, because the offer is already closed). Every attempt is also recorded as event `handover_notice` (offer id, condition, recipient, ok or error) for audit only; dedup never reads events. Conditions: `timeout`, `refused:<reason>`, `accepted`, `sender_dead`, `cancelled:<reason>`.
- No recipient: record event `handover_unowned` once per offer (through the same table, condition `unowned`); `status` shows the NEEDS ATTENTION line (below).

Where the checks run. One function, `handover_checks(conn, adapters, now)`, checks **every** open offer (not only the caller's): auto-cancel (§5), `timeout`, `sender_dead`, `unowned`, and reclaim of stale claims. It is cheap (one query over open offers, usually zero or one row) and runs in every anjir command that already writes the database on the host:
- **every `watch()` loop** of any session (B2a §6, ~60 s), not only the sender's. `handover` starts the sender's watcher the same way `send` does, and a watcher counts an open offer **from its own session** as open work: it does not exit while one is open, alongside `open_messages` and pending notices, including after its idle recheck;
- every call is wrapped (`_handover_checks_safely`): an exception is recorded as event `handover_checks_failed` and never fails the command, including `accept`, whose seat move has already committed;
- **`register`** (the Claude SessionStart hook runs it for every new session), **`send`**, **`codex-stop`** (host side, every Codex turn), and **`accept`**, refused or not, so a refusal notice goes out at once (above).

When the sender dies, its watcher runs `handover_checks` once more before it exits with reason `sender dead` as today; `sender_dead` sends the backup `sender of the pm offer is dead; pm has no owner until a session accepts. Continue the work in <file> or launch a receiver. Information only: do not reply to this message.` (or records `unowned` if there is no live backup).

Recovery does not depend on the sender's watcher. If that watcher crashes after claiming `sender_dead`, or its delivery fails, the claim is reclaimed or retried by the next `handover_checks` in any process: another session's watcher loop, a new session starting, any `send`, any Codex turn. The accepted ceiling: if no anjir command runs at all on this machine, no notice goes out. In that case no agent is working, and `status` still shows the unowned seat to the user.

`anjir status` stays read-only (it opens the database with `readonly=True`, also inside the Codex sandbox). It only displays: the HANDOVER section (§4.4) and, for an open offer whose sender is dead and whose backup is missing or dead, the NEEDS ATTENTION line `handover of pm: sender dead, no live backup, seat unowned`. It sends nothing and changes no state.

## 7. Data model

New table:
```
handovers(id TEXT PRIMARY KEY,            -- h-<12 hex>
          seat TEXT NOT NULL,
          from_name TEXT NOT NULL,         -- the seat name at offer time
          from_harness TEXT NOT NULL, from_native TEXT NOT NULL,
          file TEXT NOT NULL,
          model TEXT, permission_mode TEXT NOT NULL DEFAULT 'auto',
          to_name TEXT, backup TEXT,
          state TEXT NOT NULL DEFAULT 'open', -- open | accepted | cancelled
          reason TEXT, accepted_by TEXT,   -- accepted_by: native id of the receiver
          created_at REAL NOT NULL, updated_at REAL NOT NULL)
CREATE UNIQUE INDEX handovers_open_seat ON handovers(seat) WHERE state='open';
handover_notices(offer_id TEXT NOT NULL, condition TEXT NOT NULL, recipient TEXT,
                 state TEXT NOT NULL,            -- claimed | sent
                 claimed_at REAL NOT NULL,
                 PRIMARY KEY(offer_id, condition))
```
The sender is identified by `(from_harness, from_native)`, not by name, because the name SEAT moves.

## 8. Claude adapter

New `Claude.permission_mode(s) -> str | None`: `_scan_back` over the transcript for the last record with `type == "user"` and a `permissionMode` key; returns that value or None. Verified 2026-09-25: current Claude Code transcripts carry `permissionMode` on user records (values seen: `plan`, `auto`, `default`); some older transcripts carry none.

## 9. Failure scenarios

| Scenario | Result |
|---|---|
| New session runs `accept` as its first tool call | Model unknown, refused with a notice; an `accept` after any finished tool call passes. The launch line runs `whoami` first (§4.1). |
| A session holding another seat (e.g. the backup `fabian`) runs `accept` for `pm` | Refused: `you hold seat fabian; a session holds one seat`. |
| `accept` commits while `handover_checks` in another process is about to send `timeout` | The claim transaction re-reads the offer, sees `accepted`, sends nothing. |
| New session started without a prompt | It never runs `accept`; notice to sender after 3 min; sender keeps seat. |
| New session in plan mode runs `accept` | Refused (`permission mode is plan, need auto`); immediate notice to sender. |
| Wrong model (e.g. Sonnet for `--model opus`) | Refused; immediate notice. |
| Launch prompt delivery refused (the 2026-09-25 case) | No accept; notice after 3 min to sender, or to backup if sender dead. |
| Sender closed by the user (`/exit`) before accept | `accept` still succeeds (renaming a dead sender's row is harmless). The accepted notice to the sender fails and goes to the backup. |
| Sender dies before accept | Offer stays open; notices go to backup; `status` shows it in NEEDS ATTENTION. Any ready session can still accept. |
| Two sessions accept at once | The unique open-offer index and the transaction make one win; the other gets `no open offer for seat pm`. |
| Receiver accepts, then dies | Ordinary dead session holding a seat; `register --name pm` by a new session works (the holder is dead), as today. |
| Transcript unreadable | `permission mode unknown` → refused. Fail closed. |

## 10. Verification

- Unit tests (stdlib `unittest`, temp `ANJIR_DB`, fake adapters as in existing tests): each §4.2 check refuses with its message and leaves the offer open; the success path moves the seat, renames only the sender's sessions row, keeps an open block and a reply addressed to the seat under the seat (the new holder sees both), closes the offer, delivers the profile; cancel; one open offer per seat; `--to` restriction; auto-cancel on dead `--to`; each §6 notice once, to the right recipient, a second concurrent check inserting nothing, a failed delivery retried on the next check, a stale `claimed` row reclaimed after 60 s by another session's watcher loop and by `register` after the sender's watcher is gone; the dead-sender watcher sending `sender_dead` to the backup before it exits; handover commands exit 2 on a read-only database; `status` sections without any write; `Claude.permission_mode` on a fixture transcript with and without the field.
- Both Pythons: `python3` and `/usr/bin/python3` (3.9, roster tests self-skip).
- Hands-on (with the user present): real handover of `pm` from this session to a new pane launched with the printed command; then a second attempt launched without `--permission-mode auto`, which must be refused with a notice back.

## 11. Review log

Rev 1 review, Fabian (`claude-fable-5-1`), blocking:
1. Renaming all of the sender's history to its automatic name and then adopting only open blocks contradicted C1 §4, lost replies addressed to `pm` before accept, and left pending verdict requests without an adopter. Fixed: only the sender's `sessions` row is renamed; history stays with the seat name (§4.2).
2. Check 5 always failed in a new session's first turn, because the running turn's assistant record is not in the transcript yet. Fixed: two-turn launch prompt (§4.1), scenario added (§9).
3. Who sends the refusal notice: `accept` records and flushes it itself (§6).
4. The launch prompt is the first user record, so `permissionMode` exists before accept (§4.1).
5. Launch line quoted with `shlex.quote` (§4.1).
6. Scenario: sender closed with `/exit` before accept (§9).
7. Notices cost the sender context; dedup per offer and per reason is enough. Noted, no change.

Rev 2 review, Luna Maya (`gpt-6-luna`), blocking:
1. `upsert_session` opens its own `tx()` and `tx()` does not nest, so one transaction around accept would fail; and the profile delivery cannot be atomic. Fixed: `_bind_session` helper inside one `tx()`, rollback leaves the sender holding the seat; profile and notices after the commit, a failed profile is reported and never undoes the move (§4.2).
2. `flush_notices()` only sends notices joined to an unanswered `messages` row, which an offer does not have, so handover notices would never go out. Fixed: own path `_handover_notice` with event-based dedup and sender/backup choice (§6).
3. The watcher must count an open offer as open work, or it exits after its idle recheck. Fixed (§6); the checks also run on `status` and `accept`.

Rev 3 reviews:
- Fabian, OK, two notes: (1) dedup by reading events and then delivering is not atomic, so the watcher and `accept` could send one notice twice. Fixed: `handover_notices` table with `INSERT OR IGNORE` before delivery, row deleted on failure (§6, §7). (2) Notice texts end with "Information only: do not reply to this message." Fixed (§4.2, §6).
- Luna Maya, blocking: (1) `accept` writes the database, which is read-only inside the Codex sandbox, and there is no outbox path for it. Fixed by scope: the handover commands exit 2 inside the sandbox with a clear message; no outbox path in this slice (§3). (2) `status` opens the database read-only, so it cannot send notices or cancel offers. Fixed: `status` only displays; the checks run in the watcher (including once more when the sender is dead, instead of exiting silently) and in `accept` (§6). (3) The dedup rule contradicted the retry rule. Fixed by (1) of Fabian: a failed delivery deletes its row.

Rev 4 reviews:
- Fabian, OK, note: after the dead sender's watcher exits, the offer is checked only on the next `accept`. Stated in §6.
- Luna Maya, blocking: a process dying between the claim and the delivery left the claim forever, so `sender_dead`, the only notice to the backup, could be lost. Fixed: claims have `state` and `claimed_at`; a `claimed` row older than 60 s is reclaimed by the next check; the dead-sender watcher stays until its `sender_dead` claim is sent or has failed 3 times (§6, §7).

Rev 5 review:
- Luna Maya, blocking: reclaim needs a later check, but after the sender's watcher exits (by crash or after its retry cap) only a future `accept` checked the offer, so `sender_dead` could be lost. Fixed by simplifying: one `handover_checks` over all open offers runs in every writing command (every session's watcher loop, `register`, `send`, `codex-stop`, `accept`), so any anjir activity recovers a stranded or failed claim. The dead-sender watcher's wait and retry cap from rev 5 are removed. Ceiling stated: no anjir activity at all means no notice (§6).

Rev 7 (plan writing, pm): the six accept checks did not require that the sender still holds the seat, so after the sender died and another session took the seat by `register --name`, a later `accept` would silently move the seat away from that live holder. Added the `seat rebound` cancel (§5).

Rev 7 plan review, Fabian (`claude-fable-5-1`), blocking, with a literal dry run (272/279/290/300/306/310 on both Pythons):
1. The two-turn launch prompt stalls after "ready": a fresh session gets no second turn without user input. Fixed: one turn, `whoami` as first tool call, then `accept` (§4.1, §9), based on his verification that a finished tool call's assistant record is in the transcript during the next tool call.
2. Race: the checks read open offers outside the claim transaction, so a concurrent `accept` could be followed by a stale `timeout` notice. Fixed: the claim transaction re-reads the offer state (§6).
3. Automatic cancels told nobody, and `timeout` never fires on a closed offer. Fixed: `cancelled:<reason>` notice (§5).
4. A receiver holding another seat would merge two seats' histories silently. Fixed: refused, one seat per session (§4.2 check 2, §9).
Non-blocking, for the plan: guard `handover_checks` calls with try/except and an event; rebound first in accept; profile roster-invalid line gets "; run anjir whoami"; strengthen three tests that pass with a no-op; move two tests out of the red phase.

Plan rev 2 reviews:
- Fabian, OK, notes: (1) `accept` must wrap its own checks, or an exception after the commit exits non-zero without printing the new seat; (2) §6 said "at least once" for every notice, but `accepted` and `cancelled:*` are best effort; (3) `handover --to <seat holder>` creates an offer nobody can accept. All three applied (§6, §4.1).
- Luna Maya, blocking, with a literal dry run (272/279/291/303/310/314): a `timeout` notice claimed before an accept committed is still delivered after the `accepted` notice, so the sender reads "not accepted, you still hold pm" last. Fixed: `accept` waits (at most 10 s) for in-flight claims of the offer before sending `accepted` (§4.2).
