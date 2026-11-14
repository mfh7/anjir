# ANJIR wrapper v1 — cross-session messaging between agent sessions

Status: revision 2, 2026-09-22. It applies Fable review round 1: 4 blocking fixes and 7 of 8 non-blocking findings; see §13. Author: Claude Code (claude-opus-5, session 58537). The design was discussed with Codex `gpt-5.6-terra` in conversations `wrapper-bs-1` to `wrapper-bs-3`, and with `atria/Atria-Dawn-Preview` in `wrapper-bs-1`. Model labels were verified from logs.

Context: `ORCHESTRATOR_CONTEXT.md` (§1–§13), `evidence/anjir-ffp-1.md`, and `research/2026-09-22-harness-native-orchestration-comparison.md` (all hands-on sections).

## 1. Goal

Let live agent sessions (Claude Code, Codex) exchange messages directly, on the user's explicit instruction, without the user copying text between windows. Every message:
- carries a sender model label taken from the harness, never from the model;
- stays within a hop budget;
- leaves a durable, verbatim record that any participant can read.

This is sub-project 1 of ANJIR: the transport and conversation state. Task gates and evidence bundles come later.

Success is measured by human attention. After one-time setup, the user never approves individual messages, never relays text, and is never asked a technical question by the wrapper. The user sees refused or undeliverable messages in `anjir status`; they are never lost silently.

## 2. Non-goals (v1)

- Task gates, evidence bundles, the traceability matrix, and tier assignment policy. The envelope carries `tier=unknown` until a tier table exists.
- Harnesses other than Claude Code and Codex. Adapters are the extension point.
- Cross-machine messaging.
- Exactly-once delivery, and protection against a hostile local model (see §8).
- Any routing decision made by the wrapper. It sends only where it is told to.

## 3. Verified facts, and assumptions still unverified

Verified hands-on on 2026-09-21/22 with Claude Code 2.1.278 and Codex CLI 0.155.1:

| # | Fact | Evidence |
|---|---|---|
| F1 | `codex queue --thread <uuid> --message <text>` injects a user turn into a live Codex session. It waits for the current turn to finish and wakes an idle session. | comparison doc, "codex queue" section |
| F2 | Claude's inbox socket accepts one line of JSON, `{"type":"user","message":{"role":"user","content":"..."}}`, from any local process. The message arrives framed as a peer message. The path is in `CLAUDE_CODE_MESSAGING_SOCKET`. | comparison doc, "two-way" section |
| F3 | The Codex `Stop` hook runs outside the workspace-write sandbox. Its payload includes `turn_id`, `session_id`, `model` (from the harness), `last_assistant_message`, and `cwd`. A new hook needs a one-time trust approval. | comparison doc, "Stop hook" section |
| F4 | The Codex workspace-write sandbox cannot write `$HOME`. `codex queue` fails there, and so would any write to `~/.anjir/state.db`. | same |
| F5 | A model's self-reported identity is unreliable. Atria claimed to be Luna and later Terra, because it read `~/.codex/config.toml`. | `handoff-orchestrator-multi-model.md` |
| F6 | The socket gives the sender no ack. A model told "don't retry" reported success on exit 1. A model with no instruction retried 5×. | comparison doc |
| F7 | Rollout JSONL records each turn with `task_started` and `task_complete` sharing a `turn_id`, and `last_agent_message`. The rollout `session_meta.model` is null; the model appears only in each turn's `turn_context`. | comparison doc; Fable review re-check of 6 rollouts |

Unverified, and each has a hands-on check in §10:
- U1: whether the Stop hook fires when a turn is cancelled or crashes.
- U2: whether several `codex queue` messages that arrive while the target is busy become one turn or several.
- U3: what `codex queue` does with a thread that is closed or archived.
- U4: whether a WAL-mode SQLite database can be read from inside the Codex sandbox.

## 4. Components

One file, `anjir/anjir.py`: Python 3 stdlib only. It is installed as `~/.local/bin/anjir`.

| Command | Purpose | Caller |
|---|---|---|
| `anjir register --name N` | Binds a human-readable name to the calling Claude session (harness `claude`, native id = Claude session id from `CLAUDE_CODE_SESSION_ID`, or the SessionStart stdin `session_id`; it locates the transcript for the model label, socket from `CLAUDE_CODE_MESSAGING_SOCKET`, cwd, project). | Claude SessionStart hook, or the user |
| `anjir name --codex-thread UUID N` | Binds a name to a Codex thread. Codex sessions are also upserted automatically by `codex-stop` (see below). | The user or a Claude session |
| `anjir send --conv C --to N [--to N…] [--reply-to ID[,ID]] [--new] TEXT` | For each recipient: checks liveness, reserves a hop, and delivers through the adapter. The wrapper writes the envelope. | A Claude model (Bash), or `codex-stop` when it drains the outbox |
| `anjir outbox-write --conv C --to N [--reply-to …] [--kind send\|extend] [--new] TEXT` | Writes the file `<cwd>/.anjir/outbox/<turn-marker>-<n>.json`. It touches no database; allowed inside the sandbox (F4). `--new` opens the conversation in the writing session's project when the outbox is drained, instead of requiring an existing one; every recipient must be in that same project (no `--cross-project` from a sandbox), and `--new` with `--kind extend` is rejected. | A Codex model |
| `anjir codex-stop` | The Codex Stop hook entry. It reads the payload from stdin, upserts the session (`session_id`, `cwd`, `model` from the payload), drains outbox files written during this turn, and delivers a reply if the final message starts with `[reply_to=…]`. It always exits 0 quickly; errors go to `events`. | Codex `Stop` hook |
| `anjir extend --conv C --reason R [--by-user]` | Grants one more batch of `max_hops`. Without `--by-user` it counts against `peer_extensions`. `--by-user` requires an interactive terminal (see §6). | A Claude peer, the user, or a Codex peer through an outbox file with `kind: extend` |
| `anjir status [--conv C] [--all-projects]` | Sessions, conversations, hops, and messages that are not delivered (`capped`, `failed`, `unknown`, `unmatched`). It opens the database read-only. Each session line shows liveness (`alive`/`dead`; `?` when the adapter cannot answer, including an unknown harness) and, only while `alive`, the model the adapter reports live — otherwise the stored `last_model` and its `model_source`. | Anyone |
| `anjir log --conv C` | Prints the conversation verbatim, in order: envelope plus body from the `messages` table. This is the evidence export. | Anyone |

Each harness has an adapter with three functions: `deliver`, `is_alive`, and `current_model`.

- **`claude`**
  - `deliver`: writes to the target's socket.
  - `is_alive`: the socket file exists.
  - `current_model`: the last assistant `message.model` in the target's transcript.
- **`codex`**
  - `deliver`: runs `codex queue`, which must exit 0 and print `Queued message`.
  - `is_alive`: some process holds the thread's rollout file open.
  - `current_model`: the latest `turn_context.model` in the rollout.
  - When the message comes from the Stop hook, the payload's `model` is used instead.

## 5. Data model

One global database, `~/.anjir/state.db`, in SQLite WAL mode. Only processes outside the sandbox write to it: Claude Bash, the Stop hook, and the user's shell.

```
sessions(name TEXT PK, harness TEXT, native_id TEXT, UNIQUE(harness, native_id),
         socket TEXT NULL, cwd TEXT, project_id TEXT NULL /* git root commit sha; NULL if not a repo */,
         last_model TEXT, model_source TEXT /* transcript|turn_context|stop_payload|harness-requested */,
         tier TEXT NULL, last_seen)
conversations(id TEXT PK, project_id TEXT NULL, cross_project INTEGER DEFAULT 0,
              max_hops INTEGER DEFAULT 6, peer_extensions INTEGER DEFAULT 1,
              hops_used INTEGER DEFAULT 0, batches_granted INTEGER DEFAULT 1,
              peer_extensions_used INTEGER DEFAULT 0, state TEXT /* open|capped */, created_at)
messages(msg_id TEXT, recipient TEXT, PRIMARY KEY(msg_id, recipient),
         conv_id TEXT, sender TEXT, sender_model TEXT, sender_tier TEXT,
         reply_to TEXT NULL /* comma-separated msg_ids */, body TEXT,
         status TEXT /* reserved|sent|failed|unknown|capped|unmatched */,
         attempts INTEGER, error TEXT NULL, answered_by TEXT NULL, created_at, updated_at)
events(id INTEGER PK, at, kind TEXT, conv_id TEXT NULL, msg_id TEXT NULL, detail TEXT /* json */)
```

`events` is append-only. Every reservation, extension, refusal, delivery result, and name binding writes one row.

## 6. Envelope, hops, and replies

The first line of every delivered message is written by the wrapper, never by a model:

```
[anjir conv=<id> msg_id=<id> from=<name> model=<label> tier=<tier|unknown> hop=<n>/<cap> reply_to=<ids|->]
```

A second line gives the instruction: "Reply with `anjir send --conv <conv> --to <name> --reply-to <msg_id> TEXT` (Claude), or `anjir outbox-write --conv <conv> --to <name> --reply-to <msg_id> TEXT` or a final answer starting with [reply_to=<msg_id>] (Codex). Never write to a socket or run `codex queue` yourself. Never retry. Never open a new conversation to continue one that hit its hop cap." On the last hop it also says: "This is hop <n>/<cap>: a reply will not be delivered unless you first request an extension (`anjir extend --conv ID --reason R`, or an outbox file with kind=extend)."

**Hops**
- A hop is one message delivered to one recipient.
- The cap is `max_hops × batches_granted`.
- `send` reserves a hop before delivering. At the cap it refuses with exit code 3, records the message as `capped` with its full body so `status` shows it verbatim, and sets the conversation to `capped`.
- `codex-stop` applies the same rule to outbox files and replies.

**Extensions**
- A peer extension needs `peer_extensions_used < peer_extensions` and a non-empty reason.
- `--by-user` is accepted only when `sys.stdin.isatty()` is true. Claude Bash and the Codex hook have no terminal, while the user's shell does. Otherwise it is refused with exit code 4 and an `extend_refused_not_tty` event. Every `--by-user` extension logs the terminal name.
- This protects against runaway loops, not against a hostile model (§8).

**Replies**
- `--reply-to` ids are valid only if a row exists with `status='sent'`, `recipient` equal to the replying session, and `answered_by IS NULL`.
- A valid reply sets `answered_by` on those rows.
- Invalid ids produce an `unmatched` row (body kept) and nothing is delivered.
- A Codex reply in the final message uses the header `[reply_to=<ids>]`. It may only answer messages delivered before that turn started (U2).

## 7. Delivery, retry, and recovery

`send`, for each recipient:
1. Transaction A: check the cap, increment `hops_used`, and insert or update the row as `reserved` with `attempts+1`. Commit.
2. Outside any transaction: check `is_alive`, then call the adapter's `deliver`.
3. Transaction B: set `sent` or `failed`, including the adapter's exit code and stderr. Commit.

Consequences:
- The write lock is never held during a subprocess or socket call.
- A crash between steps 2 and 3 leaves a row `reserved` with `attempts>0`. The next `send` or `status` marks it `unknown` and does not resend it automatically. The hop stays consumed.
- `sent` means the harness accepted the message: the socket write succeeded, or `codex queue` printed `Queued message`. It does not mean the recipient processed it (F6).
- `send` retries a connection failure at most once, inside step 2. Models never retry.
- A dead recipient (`is_alive` false) gives `failed` with `error=not_alive`, before any delivery attempt.

Outbox files:
- `codex-stop` delivers only files whose modification time falls inside this turn, using the turn start from the rollout's `task_started` for `turn_id`, and then deletes them.
- Files older than 30 minutes that never matched a completed turn are deleted, with an `outbox_expired` event. This covers turns that never completed (U1).
- Nothing from an incomplete turn is ever sent.

## 8. Trust model and scope

- This is a single user on one machine, with cooperative models. The envelope is provenance by convention, and the hop cap is loop protection.
- Any local process can still write directly to a Claude socket or run `codex queue` with a forged envelope. v1 does not try to prevent this. The instruction line and the role prompt forbid it.
- A name is bound to `(harness, native_id)`. A new binding for an existing name is refused while the old session is alive, except when the old row has the same socket (Claude `/clear`: new session id, same process). Re-registering without `--name` keeps the existing name.
- Recipient and sender must share `project_id` unless the conversation was created with `--cross-project`. That flag is set only when the user asked for a cross-project conversation. A `NULL` project, meaning a non-repo cwd, only matches another `NULL`.
- `status` shows only the current project unless `--all-projects` is given.

## 9. Setup (one-time, per machine)

1. Symlink `anjir/anjir.py` to `~/.local/bin/anjir`, and add `.anjir/` to the global gitignore through chezmoi.
2. Add a Claude Code SessionStart hook, `anjir register --name <auto>`, through the chezmoi `settings.json.tmpl`. It merges into the existing hooks and does not replace them.
3. Add one Codex Stop hook, `anjir codex-stop`, to `~/.codex/hooks.json` by merging, not overwriting. The file currently holds `{"hooks":{}}`. The user trusts the hook once in the Codex TUI. This is the only human step.

## 10. Verification plan

Automated tests with `unittest` (`anjir/test_anjir.py`), using a temporary database and fake adapters:
- Hop reservation with two concurrent senders never exceeds the cap.
- Extension rules: the peer limit, and `--by-user` refused without a terminal.
- Reply validation: valid, unknown id, already answered, wrong recipient.
- A crash after `deliver` gives `unknown` and no resend.
- Outbox drain by turn window, and expiry.
- Name binding refused while the old session is alive.
- Project scoping.
- `log` prints the conversation verbatim.
- `codex-stop` exits 0 on a malformed payload.

Hands-on checks against the real harnesses. Record each in the comparison doc:
1. A Claude → Codex → Claude round trip through `anjir`, with the harness model label on both sides. It also checks that the SessionStart hook sees `CLAUDE_CODE_SESSION_ID` (or a stdin `session_id`) and `CLAUDE_CODE_MESSAGING_SOCKET`.
2. A message started by Codex through the outbox and the Stop hook, with no escalation prompt. It also checks that `CODEX_THREAD_ID` is present in the Codex tool environment: outbox files are matched to their writing session by it, so another session sharing the cwd cannot send them under its own name.
3. A hop cap reached and refused, the capped message visible in `status`, then an extension. Run `anjir extend --by-user` from Claude Bash and from a Codex tool call, and expect exit code 4 from both; only the user's own shell should succeed. If Claude Bash turns out to have a terminal, also refuse `--by-user` whenever `CLAUDE_CODE_MESSAGING_SOCKET` or a Codex hook environment is present. Inside the Codex sandbox the database is read-only, so the refusal happens before any database access and no `extend_refused_not_tty` event can be written; only the exit code 4 is observable.
4. U1: cancel a Codex turn mid-way.
5. U2: two `codex queue` messages sent while the target is busy.
6. U3: `codex queue` to a closed thread.
7. U4: `anjir status` from inside the Codex sandbox.
8. One conversation with three participants (Claude, Codex Terra, Codex Atria), exported with `anjir log`.

## 11. Decisions and rejected alternatives

| Decision | Alternatives rejected | Why |
|---|---|---|
| Codex replies and outbox go through the Stop hook | A watcher tailing the rollout; an ack sent back by the model | F3: the payload has the answer and the harness model, with no polling and no extra LLM turn. The rollout stays available as an audit and fallback path. |
| Outbox as files only | `anjir send` or DB writes from inside the sandbox; per-call escalation | F4. Escalation costs human attention on every call. |
| One global SQLite keyed by root-commit sha | SQLite per repo; JSONL event log | User decision, 2026-09-22. Conversations cross repos, and hops need atomic updates. |
| Two short transactions around the delivery call | One transaction wrapping the delivery | Fable finding 2: the lock would be held during a subprocess call, and a crash would lose the dedupe record. |
| Model label resolved at send time from the harness | Label stored at registration | F7: no model exists at session start, and `/model` can change it mid-session. |
| `--by-user` requires a terminal | A plain flag | Fable finding 4: any model could pass the flag. |
| Hop budget: `max_hops` 6, `peer_extensions` 1 | Rounds; a separate hard cap | User decision, 2026-09-22. |
| No background daemon | A recovery daemon | No evidence it is needed. Expiry runs on `send`, `status`, and `codex-stop`. |

## 12. Known risks

- Rollout and hook payload formats are internal to Codex. `codex-stop` and the adapters check for the expected fields. When fields are missing, they record an event and exit 0, never blocking the turn.
- The Claude socket line format is not documented; it comes from Claude Code's own debug hint. Same mitigation.
- Models routed through a gateway, such as Atria through OmniRoute, can only be labelled with the requested model id (`model_source=harness-requested`). The model actually serving the request cannot be proven. v1 does not set `harness-requested` automatically: nothing cheap and verified in the Stop payload or rollout identifies the provider, so gateway sessions are labelled `stop_payload` or `turn_context`. The envelope label is still the requested model id.
- At-least-once delivery. `unknown` rows need a human glance in `status`, so they count toward the attention metric and must be rare.

## 13. Review log

Fable round 1, 2026-09-22. Verdict: "approve with blocking fixes".

- **Applied:**
  - Blocking findings 1–4: reply validation versus status, transaction boundaries, sandbox writes, `--by-user` spoofing.
  - Non-blocking findings 5, 6, 7, 8, 9, 11, 12: send-time model label and tier field, trust model and name binding, per-recipient primary key and `--reply-to`, U2 flagged, `sent` status and liveness check, `anjir log`, hook exits 0 and merge-not-overwrite setup.
- **Round 2 (same day):** all 4 blocking findings resolved, no new blocking issues. Verdict: "approve". Implementation notes carried into the plan:
  - `codex-stop` finds the rollout from `session_id` by glob, because `transcript_path` was null in the verified run.
  - Sessions upserted by `codex-stop` get the default name `codex-<uuid[-12:]>` (the random tail): Codex thread ids are UUIDv7, so the first 8 hex chars are a timestamp prefix shared by any two threads started within ~65 s, and it would collide.
  - The Codex hook entry sets an explicit `timeout` long enough for the drain.
- **Opus plan review, 2026-09-22:** 7 blocking and 12 non-blocking findings against the plan. These spec notes came from it:
  - native id = Claude session id;
  - same-socket rebinding;
  - checks 1–3 additions (hook environment, `CODEX_THREAD_ID`, sandbox refusal without an event);
  - `harness-requested` not set automatically.
  - The code fixes live in the plan.
- **Partly applied:** finding 10 (YAGNI).
  - Cut: the reserved `tasks` and `evidence` tables, `prune`, and the projects table.
  - Kept: the `--cross-project` restriction, because the user agreed to per-project isolation.
