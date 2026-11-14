# ANJIR B2a: waiting for answers (`seen`, deadlines, notices)

Status: revision 3, 2026-09-24. Split out of the B2 spec (`2026-09-24-anjir-b2-task-lease-design.md` rev 7, §12), where Terra and Fable reviewed and approved it. This document adds what the combined spec lacked: its own failure scenarios, the Claude transcript markers verified from a real transcript, and one place for the data model. Author: Claude Code (`claude-opus-5-5`, session `claude-68b1b42d`).

Builds on: B1 (`2026-09-23-anjir-b1-observability-design.md`) and the gap round (`f3c206a`: `--fyi`, `status --inbox`).

## 1. Problem

Incident, 2026-09-24 ~10:11 WIB: the orchestrator sent the B2 rev 2 notice with `--fyi` and "reply only if blocking". Terra and Fable both agreed, but only inside their own sessions. No monitor was armed, so all three sessions waited on each other until the user noticed. A sender that is idle has no next turn, so anything it would only "see next turn" never reaches it.

Goal: a sender that waits for a decision learns, without polling and without a next turn of its own, when a recipient has processed the request without answering, has died, is still busy after a long time, or has missed a deadline.

## 2. Non-goals

- Interrupting a busy recipient. Long work (reasoning, web search, a long Atria turn) is normal.
- Treating `seen` or silence as consent.
- Default deadlines or any wall-clock cap (user rule; Atria latency is known).
- A second delivery path. Notices use anjir's own `send()`.

## 3. Protocol rule

A message whose answer decides something asks for an explicit verdict ("OK" or "blocking: …") and is never sent with `--fyi`. Silence and `seen` are never consent. The sender proceeds only on explicit verdicts from every reviewer, or on the user's decision. This rule is already in `~/.claude/CLAUDE.md` (line 119, chezmoi commit `fb39fe9`) and `~/.codex/AGENTS.md` (line 53), verified by Fable on 2026-09-24; B2a gives it machine support.

## 4. Recipient states

Computed when read, from the recipient's harness log. The recipient writes nothing.

**Matching a message (author review, rev 3).** A `msg_id` must never be matched as a plain substring. It also appears in lines that are not the delivery: the recipient's own `anjir send --reply-to m-…` tool call (an assistant line), tool results of `anjir log` or `status` (Claude `type: user` lines whose content is a list), and the `reply_to=` field of later envelopes. A line counts only if it is a delivery line whose text contains the envelope header `[anjir conv=C msg_id=ID ` (with the trailing space):
- Claude: a `queue-operation` `enqueue` line (its `content`), or a `type: user` line whose `message.content` is a **string** (not a list, which is a tool result).
- Codex: a `response_item` line whose payload is `{"type": "message", "role": "user"}` with an `input_text` starting with the header. Verified in Terra's rollout on 2026-09-24: the same `msg_id` also appears in `item_completed` events and in the `task_complete` payload (`last_agent_message: "[reply_to=m-…] …"`), which must not count as delivery. `seen` is the first `task_complete` after the delivery line.

The Claude `dequeue` line carries no content and no `msg_id` (verified: `{"type":"queue-operation","operation":"dequeue","timestamp":…,"sessionId":…}`), so it cannot be tied to a message and is not used.

| State | Claude transcript | Codex rollout |
|---|---|---|
| `queued` | an `enqueue` delivery line for the message, and no `type: user` delivery line for it yet | not applicable: `codex queue` delivers at turn end, so a queued message is not in the rollout yet (stays `sent`) |
| `busy` | the `type: user` delivery line for the message exists, and no assistant line with `stop_reason: end_turn` after it | the user message item for the message exists, and no `task_complete` after it |
| `seen` | the first assistant line with `stop_reason: end_turn` **after the message's own `type: user` delivery line**, and no reply names the message. An `end_turn` between `enqueue` and that line belongs to an earlier turn and does not count (Fable N-2). | `task_complete` follows the item with the `msg_id`, and no reply names the message. Evaluated **only by `codex-stop` after it has drained the recipient's outbox**, never by the watcher (Fable B-1, see §6). |
| `replied`, `dead`, `unacked`, `stale` | unchanged from B1 | unchanged |

The Claude markers were verified on 2026-09-24 in Fable's transcript (`d755bdc4-….jsonl`): each anjir message produced an `enqueue` line carrying the envelope on arrival, a content-less `dequeue`, and a `type: user` line with string content (`Another Claude session sent a message:\n[anjir conv=… msg_id=… `) when processed; the turn ended with `stop_reason: end_turn` (19 enqueue/dequeue pairs, 30 `end_turn`). The same `msg_id` also appeared in an assistant `tool_use` line (the reply command), which is why matching is restricted to delivery lines. `queued` is new compared with B2 rev 7: without it, a message waiting behind a long turn would read as "not received".

The Codex markers (user `response_item`, then `task_complete`) were verified in Terra's rollout (`rollout-2026-09-23T12-19-17-01a0ccb4-….jsonl`); H1 checks them again.

Scanning starts at `recipient_log_offset`, the size of the recipient's log file at send time. If the file is now smaller (replaced after a restart, or rotated), scanning starts at 0.

## 5. Deadlines

`send --deadline MINUTES` and `outbox-write --deadline MINUTES` record `deadline_at`. For the outbox, `deadline_at` counts from the moment the record is drained and the message is actually sent, not from the write (Terra B-1, answered differently). Normally the gap is seconds, since the drain runs at the end of the same turn. It is long only after an Esc (a human interrupted on purpose) or a kill (the sender is dead), and a deadline measures the recipient's time to answer, which starts at delivery. A request is therefore never delivered already expired, and no extra state is needed. After it, an unanswered request becomes `expired`. A later reply is stored and delivered as usual, marked `late`, and listed in the sender's `status --inbox`.

`expired` never means "go ahead". If the sender proceeds without an answer, that is its own explicit decision, recorded in the conversation or taken to the user. A late reply reopens that decision; it never changes finished work silently. `--deadline` is optional, has no default, and must not get one later.

## 6. Watcher and notices

- **One watcher per sender session.** For a Claude sender, `anjir send` starts it for a non-`--fyi` message. For a Codex sender, `codex-stop` starts it, because that runs outside the sandbox; a watcher started inside the sandbox would get `?` from liveness checks and may die with the command.
- **Detached and single.** Started with `start_new_session=True` and stdio redirected to a log file, so it outlives the Bash tool call that started it. It holds an `flock` on a lock file per sender session; a second start exits at once.
- **Waking up.** It sleeps on `select.kqueue` events on the recipients' log files, plus a liveness check about once a minute for processes that die silently. It exits when its sender is dead or nothing it watches is open. A message is closed once it is replied, or once it is `expired` and its `expired` notice is sent; a late reply still reaches `--inbox` without a watcher (Fable N-3).
- **Codex recipients: `seen` only from `codex-stop`.** A Codex recipient that answers through the outbox has its reply row written by the Stop hook's drain, after `task_complete` is already in the rollout. A watcher woken by `task_complete` would see no reply yet and send a false `seen, no reply`, which dedup would then lock in. So for Codex recipients the watcher handles only `dead`, `busy for 30 min` and `expired`; `seen` is evaluated by `codex-stop` after its drain (Fable B-1). If the Stop hook does not run (Esc, kill), no `seen` notice is sent; `status` still shows the rollout-derived state.
- **Delivery.** A notice is a `messages` row with `sender='anjir'` and `kind=notice`, sent through `send()` with an internal flag. The CLI never sets the flag, so no caller can send as `anjir`. Notices get the normal audit trail and delivery status.
- **Content.** One line per `(msg_id, condition)`. Conditions: `seen, no reply`, `dead`, `busy for 30 min` (once), `expired`. `dead` only on a definite dead result; `?` never yields `dead`.
- **Limits.** At most one notice per `(msg_id, condition)`. At most one notice per sender session per 5 minutes; conditions that come up in between go into the next notice.
- **Weight.** Notices have `expects_reply=0`, count as neither hop nor participant, never trigger another notice, and are never an answer or approval.
- **Accelerator only.** States, deadlines and replies are stored durably, so a crashed watcher loses nothing: `status`, `log` and `--inbox` still show the truth.

## 7. Data model

New `messages` columns (by migration, like B1's): `deadline_at REAL`, `late INTEGER NOT NULL DEFAULT 0`, `recipient_log_offset INTEGER`, `kind TEXT NOT NULL DEFAULT 'message'`. Dedup of notices: a new table `notices(msg_id TEXT, condition TEXT, notice_msg_id TEXT, sent_at REAL, PRIMARY KEY(msg_id, condition))`. The watcher inserts the row in the same transaction that reserves the notice message, so dedup is a database rule; a primary-key conflict means "already sent" and is expected, not an error. A table beats a unique index over message bodies because conditions from several messages are combined into one notice. Events: `notice_sent`, `notice_suppressed` (rate limit), `watcher_started`, `watcher_exited` (with the reason).

## 8. Failure scenarios

| Scenario | Outcome |
|---|---|
| The watcher crashes or is killed | No notices until the next `send` or `codex-stop` starts a new one; `status`/`--inbox` still show every state. The next watcher re-derives states from the logs, and dedup stops repeats. |
| The sender session dies while waiting | The watcher exits (`watcher_exited: sender dead`). Replies stay in the database for `--inbox` after a restart under the same name. |
| The sender is mid-turn when a notice arrives | Normal delivery: Claude queues it (`enqueue`) until the turn ends; Codex gets it through `codex queue` at turn end. |
| The recipient restarts, and its log file is replaced | The offset exceeds the new size; scanning starts at 0. The new log may lack the `msg_id`, which reads as `sent`/`unacked`, not `seen`. |
| Liveness is `?` for a recipient | No `dead` notice; the state shows `?` with the reason. |
| Two sends in parallel from one sender | The second watcher start fails on the lock and exits; the running watcher picks up the new message on its next scan of open messages. |
| A Codex recipient replies through the outbox | The reply row appears only after the Stop hook drains; `seen` for that recipient is evaluated by `codex-stop` after the drain, so no false `seen, no reply` is sent. |
| A Claude message waits behind a long turn | `enqueue`, then the old turn's `end_turn`, then the message's `type: user` line: the message stays `queued`, not `seen`, until an `end_turn` follows its own `type: user` line. |
| A reply after `expired` | Stored and delivered, marked `late`, listed in `--inbox`; the sender must revisit any decision it took. |
| The notice itself cannot be delivered (sender socket gone) | Recorded like any failed message; no retry loop; the watcher exits if the sender is dead. |

## 9. Verification

Unit tests:
1. State derivation from synthetic Claude transcripts (`enqueue` only = `queued`; `type: user` delivery line without `end_turn` = `busy`; `end_turn` after that line = `seen`; an older turn's `end_turn` between `enqueue` and that line does not make it `seen`; the `msg_id` inside an assistant `tool_use`, a list-content tool result, or another envelope's `reply_to=` changes nothing) and synthetic Codex rollouts (`busy`, `seen`).
2. Scanning starts at `recipient_log_offset`, and at 0 when the file is smaller.
3. Deadline expiry and `late` marking, for `send` and for `outbox-write` (counted from the drain, so a record drained late is never delivered already expired).
4. Notice dedup per `(msg_id, condition)`, the 5-minute rate limit with combining, `expects_reply=0`, no hop or participant, no notice about a notice.
5. The CLI cannot send as `anjir`.
6. `?` liveness never produces a `dead` notice.
7. The watcher exits when its sender is dead, and when every watched message is replied or expired-and-noticed; a second start exits on the held lock.
8. Codex recipient replying through the outbox: the watcher sends no `seen` notice on `task_complete`; `codex-stop` evaluates `seen` after its drain and finds the reply.
9. Migration: an existing database gets the new columns; readers without them do not crash.

Hands-on:
- H1: repeat the 10:11 case. Send a verdict request; both reviewers answer only inside their own sessions; expect a `seen, no reply` notice in the sender within seconds of their turns ending. Check the Codex `task_complete` marker at the same time.
- H2: send to a Claude recipient in the middle of a long turn; `status` shows `queued`, then `busy`, then `seen`.
- H3: start a watcher from a Claude Bash tool call and from `codex-stop`; it survives the end of that call. Two parallel sends leave one watcher.

## 10. Review log

- Revision 1: split out of B2 rev 7 §12. Added `queued` (from the verified Claude `enqueue`/`dequeue` markers), a failure table, one data model section, and the `kind` column.
- Revision 2 (Terra, Fable): Fable B-1: `seen` for Codex recipients only from `codex-stop` after the drain (§4, §6, §8, §9). Terra B-1: answered differently, the outbox deadline counts from the drain, not from the write, so no request is delivered already expired and no new state is needed (§5). Fable N-1: rule locations cited (§3). Fable N-2: `seen` needs an `end_turn` after the message's own `dequeue` (§4). Fable N-3: an expired and noticed message is closed for the watcher (§6). B2 deferral: Fable agrees; Terra did not object.
- Revision 3 (author's own review of rev 2, checked against Fable's real transcript): the Claude `dequeue` line has no content, so it cannot identify a message; rev 1 and rev 2 assumed it could. States now use only delivery lines matched on the envelope header `[anjir conv=C msg_id=ID `, never a plain `msg_id` substring, because the `msg_id` also appears in the recipient's reply `tool_use`, in tool results, and in later envelopes' `reply_to=` (§4, §8, §9).
- Revision 4 (Opus review of the implementation, 2026-09-24): a reply is tracked only when it has a deadline, because the last reply of a conversation is not a request (§6). A message closes once its final notice went out: `expired`, `dead`, or `seen, no reply` without a deadline, so a watcher can exit. Pending notices are dropped once the message is answered. `notice_suppressed` is recorded once per rate window, and liveness is checked once per recipient per loop, with a 5 s debounce. `codex-stop` writes the delivery report before it sends notices. `notice_failed` and `notice_error` show in `status`. `--deadline` refuses `nan` and `inf`.
