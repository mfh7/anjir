# ANJIR B1: delivery observability and a participant-scaled hop budget

Status: revision 2, 2026-09-23. It applies the reviews by Fable (1 blocking, 5 non-blocking) and Terra (2 blocking, 4 non-blocking) from anjir conversation `b1-spec-review`; see §13. Author: Claude Code (`claude-opus-5-5`, session `claude-56d9b04d`). The scope comes from a three-party design discussion in anjir conversation `terra-arch-1` (Terra `gpt-5.6-terra`, Fable `claude-fable-5-1`, Opus `claude-opus-5-5`, 2026-09-23 19:39–19:46 WIB). The hop-budget rules were decided by the user in the main session afterwards. Model labels come from harness logs.

Builds on: `docs/superpowers/specs/2026-09-22-anjir-wrapper-v1-design.md` (v1) and commit `3014c1b` (A2 liveness and live model in `status`, A4 `outbox-write --new`).

## 1. Goal

Make it visible, to the user and to the sending model, what happened to each message after `send`. Also give multi-party conversations a hop budget that fits them. Concretely:
- A Codex sender learns in its next turn whether its outbox messages were `sent`, `capped` or `failed`, without database access.
- `anjir status` separates `sent` messages that were answered from those still waiting, and marks long waits as `stale`.
- A message can be re-sent on purpose, and the log links the attempts.
- `anjir doctor` checks the local setup that delivery depends on, without spending a model turn.
- The default hop cap grows with the number of participants.

## 2. Non-goals (B1)

- Automatic redelivery. Delivery stays at-most-once; `stale` is diagnostic only and triggers nothing.
- Task ownership, leases and fencing. These are B2, gated on hands-on check U1 (§10).
- A read receipt from the model. The harnesses offer none; "answered" is the closest signal.
- Changing how a hop is counted. One delivery to one recipient stays one hop, because each delivery costs one model turn.

## 3. Evidence behind each item

| Item | Evidence (2026-09-23) |
|---|---|
| Codex delivery report | In `terra-arch-1`, Terra's outbox reply `m-f2dab5f8016b` to Fable was `capped`. Terra never learned this and did not resend after the cap was raised; Opus had to relay it by hand. The Stop hook drains the outbox after the turn ends, so the result has no path back to the model. |
| answered / unacked / stale | `sent` only means the harness accepted the message. After a cancelled Codex turn, queued messages sat unread until the user typed (reproduced twice, v1 results doc). `messages.answered_by` already exists and is filled by `claim_replies`, but `status` does not show it. |
| Resend link | After the cap was raised, the capped message could only be sent again as a new, unrelated message. |
| `doctor` | Twice that day, Terra's shell tool failed with `timed out negotiating with the code-mode host`. The cause was macOS assessing a freshly upgraded `codex-code-mode-host` (quarantine) for longer than Codex waits. Nothing in anjir could have shown this. |
| Hop budget | `terra-arch-1` needed 13 hops for three models to converge. Its first message fanned out to two recipients and used 2 of the 6 hops. The conversation hit the cap after ~40 s, and the user had to extend it from a separate terminal. |

## 4. Hop budget

Terms: a conversation's *participants* are the distinct sender and recipient names in its `messages` whose name resolves to a registered session and whose row has status `reserved`, `sent`, `capped`, `failed` or `unknown`, plus the sender and recipient of the hop being reserved. Rows with status `outbox_failed` or `unmatched`, and names that do not resolve (a typo, an unregistered name), do not count. *Counterparts* = participants − 1.

Rules:
1. **Auto base (default).** `base = min(30, 6 × counterparts)`. It is recomputed inside `reserve` (the same transaction that counts the hop), with the new recipient already included. It only ever grows. A two-party conversation keeps 6; three parties get 12; four get 18; the ceiling of 30 is reached at six parties.
2. **Explicit base.** `send --new --max-hops N` and `outbox-write --new --max-hops N` fix the base at N (1 ≤ N ≤ 30). A fixed base does not grow when participants join, because the opener chose to limit it.
3. **Cap.** `cap = base × batches_granted`, as in v1. A peer extension or a `--by-user` extension adds one batch of the current base. The ceiling of 30 applies to the base only. Extensions can take the cap above 30, and every peer or user extension stays an explicit act.
4. The envelope keeps showing `hop=N/cap` with the current cap.

Data: `conversations.max_hops` holds the current base; a new column `hops_auto INTEGER NOT NULL DEFAULT 1` is 0 when `--max-hops` was given. Existing conversations get `hops_auto=1`, so their base can grow from 6 the next time they are used. This is safe because v1 never let anyone choose a cap: neither `send` nor `outbox-write` had a `--max-hops` option (checked in `anjir.py` at `6f2afb3`), and `open_conversation(max_hops=…)` was only reachable from tests. Every v1 cap of 6 is therefore the default, never a user's choice.

## 5. Reply state in `status`

For every row with `status='sent'`:
- `answered`: `answered_by` is set (a reply named it in `--reply-to` or `[reply_to=…]`).
- `unacked`: `answered_by` is NULL and the message is younger than `STALE_AFTER`.
- `stale`: `answered_by` is NULL, the message is older than `STALE_AFTER` (default 600 s), **and** the recipient is not mid-turn. For Codex this means the rollout's last `task_started` has a later `task_complete` or `turn_aborted`. For Claude, the transcript gives a rough signal: the recipient counts as mid-turn when the last `user`/`assistant` record is not an assistant message with `stop_reason` `end_turn`, for example a trailing `tool_result`. The exact record fields must be confirmed against a real transcript during implementation; if they cannot be, age alone decides.

`anjir status` lists `stale` rows in their own section, UNANSWERED, with recipient, age and the first 80 characters of the body. They do not go under NEEDS ATTENTION, which stays reserved for failures (`failed`, `capped`, `unknown`, `unmatched`), because a message that expects no reply also ends up `stale`. `anjir log --conv C` prints the state after each message's status (`status=sent answered_by=m-…`, `status=sent unacked`, `status=sent stale`). A message sent to several recipients has one state per recipient.

A message that expects no reply (for example a final "agreed") will eventually show as `stale`. That is intended: `stale` means "nobody answered", which is not always an error.

## 6. Delivery report for Codex senders

The Codex model never sees the Stop hook's output. It could run `anjir status` or `anjir log` from its sandbox (read-only, v1 check 7), but only if it knows a message went wrong, which is exactly what it cannot see. So `codex-stop` writes a report file into the session's working directory, where the sandbox can read it, and the envelope tells the model where to look:

- Path: `<cwd>/.anjir/delivery/<thread-id>.json`. One file per Codex thread, because several Codex sessions can share a cwd (Terra and Atria both run in `agent-orchestrator`).
- Content: every delivery result the model has not yet handled. `version` is the report format (1 for B1):
  ```json
  {"version": 1, "drained_at": 1790165142.8, "results": [
    {"msg_id": "m-…", "conv": "terra-arch-1", "to": "claude-d755bdc4", "status": "capped",
     "reason": "hop cap 6 reached", "outbox_id": "1790164903280364000-a1b2c3", "text_head": "first 80 chars"}]}
  ```
  `status` is one of `sent`, `capped`, `failed`, `unmatched`, `duplicate`, `unknown`, or `outbox_failed` (the record could not be sent at all, for example an unknown recipient or an existing conversation with `--new`). Replies given as `[reply_to=…]` in the final answer are reported the same way.
- `outbox_id` is the outbox file's base name without `.json`. `outbox-write` already prints the file path, so the model can match a result to what it wrote even when the record failed before it got a `msg_id` (`msg_id` is then null).
- **Consumption.** After the model has read and handled the report, it renames `<thread>.json` to `<thread>.json.read` (the sandbox can write its cwd). A drain with results appends them to `<thread>.json` if that file still exists (unread), or creates a new one. Nothing is ever lost by overwriting an unread report, and a handled report is never shown as new again, so the model does not resend the same failure twice. A drain with no results does not touch either file.
- The file is written atomically (a `.tmp` file, then `os.replace`). The thread id is validated as a UUID before it is used in the file name; any other value skips the report and records an event.
- The envelope instruction for Codex recipients gains one sentence: "Delivery results of your outbox appear in `.anjir/delivery/<your thread>.json` after your turn ends; after handling them, rename the file to `<your thread>.json.read`." The A1 block in `~/.codex/AGENTS.md` gets the same line.
- Claude senders already get per-recipient results on stdout from `anjir send`, so nothing changes for them.
- On this machine `.anjir/` is ignored through the global `~/.gitignore_global`, not a repo `.gitignore`. `anjir doctor` warns when `git check-ignore` does not ignore a path under `.anjir/` in the current repo.

## 7. Explicit resend

- `anjir send --resend-of M [TEXT]` and `anjir outbox-write --resend-of M [TEXT]`: a new `msg_id`, the same conversation as M, and recipients defaulting to M's recipients whose status is not `sent`. `--to NAME` (repeatable) replaces that default; this is how an `unacked` or `stale` message, whose status is `sent`, is resent. `--to` must name recipients of M. TEXT defaults to M's body. Only M's original sender may resend it.
- New column `messages.resend_of TEXT`. The envelope header shows `resend_of=M` when set, and `anjir log` prints it.
- Each resend is a new hop per recipient and goes through `reserve` like any message. Nothing is resent automatically, ever.

## 8. `anjir doctor`

Local checks only; no model turn and no message delivered. Output is one line per check, `ok`, `warn` or `fail`, plus a reason; the exit code is 1 if any check fails.

| Check | How |
|---|---|
| Database | Writable outside a sandbox; readable with the `immutable=1` fallback inside one. |
| Hooks installed | `~/.codex/hooks.json` has `anjir codex-stop` on `Stop`; Claude `settings.json` has `anjir register` on `SessionStart`. |
| Codex code-mode host | Launch `codex-code-mode-host` from the installed Codex version with stdin at EOF, with a 5 s limit. `fail` if it does not exit, with the hint "macOS may still be assessing a freshly upgraded binary; run `anjir doctor` again in a minute". The assessment keeps running after the probe is killed, so a first `fail` right after an upgrade often turns into `ok` on the next run; that is not a broken install. The probe runs in its own process group, which is killed on timeout, so no orphaned host is left behind. |
| Sessions | For each session in the current project: liveness as in `status`, and for alive Claude sessions whether the socket accepts a connection (connect and close, nothing written). |
| Outbox hygiene | Outbox files older than `OUTBOX_TTL`, and `.anjir/` not ignored by git (`git check-ignore`). |

`doctor --session NAME` limits the session checks to one session.

## 9. Data model changes

- `conversations.hops_auto INTEGER NOT NULL DEFAULT 1` (§4).
- `messages.resend_of TEXT` (§7).
- `connect()` adds missing columns with `ALTER TABLE … ADD COLUMN` when it opens the database read-write. The v1 schema uses `CREATE TABLE IF NOT EXISTS`, which never adds columns to an existing table. Read-only connections (Codex sandbox) never migrate, and every reader must tolerate the columns being absent until the first read-write connection has run. Two processes can migrate at the same moment (a Codex Stop hook and a Claude `anjir send`); the second `ALTER TABLE` fails with `duplicate column name`, which is caught and ignored so the send goes on. When the migration adds `hops_auto`, conversations that were already extended (`batches_granted>1`) or already at their cap get `hops_auto=0`, so batches granted at the v1 base of 6 are never multiplied retroactively.
- No new table.

## 10. Verification plan

Unit tests (stdlib `unittest`, as in v1):
1. Auto base: 2 → 6, 3 → 12, 7 participants → 30; grows inside `reserve` when a new recipient appears; never shrinks; `--max-hops` fixes it; peer extension adds one batch of the current base.
2. Migration: a v1 database without the new columns opens, gains them, and keeps its rows; a read-only connection to it still renders `status`.
3. Reply states: answered, unacked and stale by age; a Codex recipient mid-turn is not `stale`.
4. Delivery report: a drain with sent + capped + outbox_failed records writes all three to the thread's file, with `outbox_id` set and `msg_id` null for the outbox_failed one; an empty drain leaves it unchanged; two threads in one cwd get separate files.
5. Resend: body and recipients default from M; `--to` resends a `sent` (stale) message; `--to` naming a non-recipient of M fails; only M's sender may resend; `resend_of` is stored and shown.
7. Participants: an `outbox_failed` row to an unregistered name does not raise the base.
8. Report consumption: an unread report gets new results appended; after a rename to `.read`, the next drain with results creates a fresh file; an invalid thread id writes no file.
9. Concurrent migration: a second `ALTER TABLE` that hits `duplicate column name` does not fail the command.
6. Doctor: each check with a stubbed environment, including a host binary that never exits.

Hands-on:
- H1: repeat the `terra-arch-1` setup (Terra opens a conversation to Fable and Opus without `--max-hops`); confirm the cap is 12 without an extension.
- H2: force a `capped` outbox message from Terra; in its next turn Terra reads `.anjir/delivery/<thread>.json`, reports the cap, resends with `outbox-write --resend-of`, and renames the report to `.read`. In the turn after that it must not resend again.
- H3: `anjir doctor` passes on this machine; after a `brew upgrade codex`, it flags the host check until the first launch completes. Do this only when an upgrade happens anyway; do not force one.

Out of scope here and required before B2: **U1**. Cancel a Codex turn with Esc and kill a Codex process, and record whether the Stop hook fires in each case and what the rollout records (`turn_aborted`). This decides where lease renewal can come from.

## 11. Decisions and rejected alternatives

- **Count one hop per delivery.** Rejected: counting a fan-out message as one hop. A fan-out still triggers one model turn per recipient, so the cap would stop reflecting cost.
- **Base fixed once at open time from the first message's recipients.** Rejected by the user; counterparts who join mid-conversation must raise the base.
- **Ceiling 24.** Changed to 30 by the user.
- **Delivery report in the database only.** Rejected: the database is readable from the sandbox, but the model would have to know that something failed before it looks. A file in cwd plus one envelope sentence points the model at the result.
- **One shared `last-delivery.json` per cwd** (Fable's first proposal). Changed to one file per thread, because Terra and Atria share a cwd and would overwrite each other's report.
- **Automatic resend of `stale` or `capped` messages.** Rejected by all three reviewers of `terra-arch-1`: duplicate turns are expensive and can double the work.
- **Migrate v1 conversations as fixed (`hops_auto=0`)** (Terra, blocking). Rejected: v1 had no `--max-hops`, so no v1 cap was chosen by anyone (§4).
- **Report replaced on every non-empty drain** (rev 1). Changed after Fable's blocking finding: an unhandled report and a handled one looked the same, so a model could resend twice. Rename-to-consume fixes it.
- **`doctor` sending a real probe message.** Rejected: it costs a model turn in the target and interrupts its work. The code-mode host launch covers the one failure seen so far that local checks can catch.

## 12. Known risks

- The Claude mid-turn signal is a heuristic on transcript records; a turn that is waiting on the network after an `end_turn` record, or a transcript format change, can still show a working session as `stale`.
- A model that never renames the report sees old failures again on later turns. The envelope sentence and the A1 block tell it to rename, but compliance is not enforced.
- The code-mode host check launches a binary from the Codex install. If a Codex release renames or moves it, the check reports `warn` ("host binary not found"), not `fail`.
- The delivery report is only as fresh as the last drain; a Codex session that never ends a turn never gets one.
- Raising the default cap for multi-party conversations raises the worst-case cost of a runaway loop from 6 to at most 30 model turns per batch.

## 13. Review log

- Revision 1: initial draft, for review by Terra and Fable in anjir.
- Revision 2 (`b1-spec-review`):
  - Fable B-1 (blocking): the report had no consumed state, so a model could act on it twice. Applied: rename to `.read`, and new results are appended to an unread report (§6).
  - Terra blocking 1: migrating v1 conversations as auto would override an explicit `--max-hops`. Rejected with evidence: v1 had no such option (§4, §11).
  - Terra blocking 2 and Fable N-3: `--resend-of` could not resend a `stale` message, because its status is `sent`. Applied: `--to` overrides the default recipients (§7).
  - Fable N-1: only registered recipients with real delivery rows count as participants (§4).
  - Fable N-2: a Claude mid-turn heuristic from the transcript, to be confirmed during implementation (§5).
  - Fable N-4 and Terra: a first `doctor` host failure can heal by itself; the probe's process group is killed on timeout (§8).
  - Fable N-5: a concurrent `ALTER TABLE` that fails with `duplicate column name` is ignored (§9).
  - Terra: `stale` rows go to their own UNANSWERED section, not NEEDS ATTENTION (§5).
  - Terra: the report is written atomically, has a `version`, validates the thread id, and has `outbox_id` for records without a `msg_id` (§6).
