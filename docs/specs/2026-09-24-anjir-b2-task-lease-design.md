# ANJIR B2: opt-in task ownership with fencing

Status: revision 7, 2026-09-24. It applies the whole-document reviews of rev 4 to rev 6 from anjir conversation `b2-spec-review` by Terra and Fable. See §13. Author: Claude Code (`claude-opus-5-5`, sessions `claude-56d9b04d` and `claude-68b1b42d`). The design comes from anjir conversation `terra-arch-1` (2026-09-23, Terra `gpt-5.6-terra`, Fable `claude-fable-5-1`, Opus `claude-opus-5-5`), and was then adjusted to the U1 hands-on result (research doc, section "U1").

**Deferred (2026-09-24, author's own review after rev 7).** Part A (§12) moved to `2026-09-24-anjir-b2a-waiting-for-answers-design.md` and is built first. The task lease (§1-§11) is not built until a second incident of duplicate runners, or until B2a is done and the lease is still wanted. Reasons: the need rests on one incident (2026-09-23) whose cause was the orchestrator starting two runners, and every blocking finding from rev 4 to rev 7 came from the worktree-reservation model, a sign it is too complex. Before any revival, rev 8 must:
- drop `touch` and `lease_until` (display only; `task list` already shows the owner's last activity);
- drop the pending re-claim reuse exception (the `<task-id>-f<fence>` convention always gives a fresh path), which removes three findings and their tests;
- add a state x operation table (for example `release`/`cancel` on `done`, `claim` on `cancelled`);
- state that a takeover from inside a sandbox always goes through the outbox, even with a writable database (§5 currently prefers the direct CLI);
- define scope for `task list` without `--conv`.

Builds on: B1 (`docs/superpowers/specs/2026-09-23-anjir-b1-observability-design.md`) and the gap round (`f3c206a`, `a272fcc`).

## 1. Goal

Two agents must not act on the same unit of work at once. When one of them crashes or is replaced, the stale result must not win. The motivating incident (2026-09-23): two runner chains edited the same files at the same time. Concretely:
- A named task can be claimed by exactly one session at a time.
- Each claim gets a fence number. Finishing or releasing the task needs the current fence, so a runner that lost ownership cannot complete it.
- A claim whose owner session is dead can be taken over, which raises the fence.
- Each claim can record the worktree it works in. A worktree stays reserved until the claim that made it finishes with `done` or the reservation is cleared explicitly, so a runner that is still writing after a cancel, release or takeover never shares it with a new owner.

## 2. Non-goals

- Scheduling, assignment or routing. Claims are pull-based and happen on explicit instruction; anjir never gives work to anyone.
- Automatic retry or re-dispatch after a crash. A takeover is an explicit `claim` by some session.
- File locking. The fence protects anjir's task state only. Protecting the workspace is the job of one worktree per claim (§6), which anjir records but does not create.
- New harness hooks. U1 showed the Codex Stop hook fires on neither Esc nor kill, so no lease logic may depend on it (§4).
- Making every message part of a task. Tasks are opt-in; messaging works as before.

## 3. Evidence

| Item | Evidence |
|---|---|
| Need | 2026-09-23: two runner chains edited the same files concurrently (Terra's report in `terra-arch-1`). |
| Validity from liveness, not TTL | Atria turns run 3+ minutes without an event, so any fixed TTL is wrong sometimes (Fable, `terra-arch-1`). A wall-clock cap on Atria was also rejected by the user. |
| No Stop-hook renewal | U1: the Stop hook fires on neither Esc (the rollout records `turn_aborted`) nor `kill -9` (the rollout is left unheld). |
| Liveness is available | `is_alive` exists for both harnesses (Claude socket, Codex rollout held by a process), plus the B1 fallback `?` when it cannot be checked. |

## 4. Lease validity

A task's claim is **held** unless the owner is known to be dead. A takeover (a claim on a `running` task) is allowed only when:
- the owner's liveness check returns **dead**, definitely; or
- the user forces it with `--force --by-user` (same tty rule as `extend`).

Liveness `?` (the check raised, timed out, or is not possible from where the claimant runs, for example inside a sandbox) **always refuses** a takeover, with `owner liveness unknown (<reason>); claim through the outbox` (Fable B-1). The verdict must not depend on who asks. The outbox path runs in the Stop hook outside the sandbox, where the check is reliable.

Liveness for claims is stricter than `status`:
- Claude: the socket must accept a connection (connect and close, as `doctor` does). A socket file left behind by a crash refuses the connection (`ECONNREFUSED`), which counts as dead (Fable N-2).
- Codex: the rollout is held by a process (`lsof`), as before.

`lease_until` (`now + 1800 s`, reset by `claim` and `touch`) is kept only for display. `task list` shows it next to a `?` so an operator can see how old an unverifiable claim is. It never grants a takeover.

An Esc (`turn_aborted`) does **not** release a claim. The session is still alive and the human who pressed Esc decides what happens next. `task list` shows the owner's last activity (transcript or rollout mtime), so a stalled claim is visible.

## 5. Commands

All commands work on the caller's session, which is resolved like `status --inbox` (Codex thread first, then Claude session). A task is identified by `(conversation, id)`, so every command takes `--conv C` and IDs only need to be unique within a conversation (Terra blocking 1).

**Scope (Terra rev 6 blocking).** Every task op, direct or through the outbox, first checks that the caller may act in conversation C, and refuses with `not a participant of C` otherwise (event `task_refused`):
- the caller's `project_id` equals the conversation's `project_id`, unless the conversation is `cross_project` (the same rule as `_check_scope` for messages); and
- the caller is a participant of C, using the existing `_participants` definition: it sent or received a counted message in C.

Only an explicit `--by-user` op skips the participant check. There is no other bypass for callers. A runner that has not taken part in C yet becomes a participant when it is sent the instruction in C, which is how claims start anyway (§2: claims happen on explicit instruction).

| Command | Effect |
|---|---|
| `anjir task new ID --conv C [TITLE]` | Creates `pending` task ID in conversation C, which must exist. Fails if `(C, ID)` exists. |
| `anjir task claim ID --conv C [--worktree PATH]` | The owner's liveness is checked **before** the transaction (lsof or connect can take seconds). Inside one `BEGIN IMMEDIATE` transaction the claim then re-reads owner and fence and refuses if either changed since the check, so the write lock stays short (Fable N-1). Then, atomically: the claim succeeds if the task is `pending`, or `running` with a definitely dead owner (§4). Then `owner = caller`, `fence += 1`, `state = running`, `lease_until` is reset, and PATH is added as a reservation row for the new fence (§6, §7). It prints `claimed C/ID fence=N`, and adds `(state fenced only: no worktree)` when no PATH was given. It fails with `held by NAME since T` otherwise, or if PATH is reserved by another task (§6). A takeover of an unheld running task writes a `task_takeover` event with the previous owner and fence. `--force --by-user` (same tty rule as `extend`) takes over a held claim; this is for a crashed Claude session whose socket file was left behind (§11). |
| `anjir task touch ID --conv C --fence N` | Owner only, current fence only: resets `lease_until`, which is shown for claims with unknown liveness. Optional. |
| `anjir task done ID --conv C --fence N [--result REF]` | Owner only, current fence only, `running` only: `state = done`, `result_ref = REF` (a commit, a file path, or a msg_id). A stale fence fails with `fence N is stale (current M, owner NAME)`. |
| `anjir task release ID --conv C --fence N` | Owner only, current fence: back to `pending`, owner cleared, fence kept. The worktree reservation stays (§6). |
| `anjir task cancel ID --conv C` | The task's creator, its current owner, or the user with `--by-user` (Fable N-3): `state = cancelled`. The owner's next `done`/`touch` then fails with `cancelled`. The worktree reservation stays (§6). |
| `anjir task clear-worktree ID --conv C [--path PATH]` | Per reservation (Terra rev 5 blocking 1): a caller may clear only active reservations whose row `owner` is the caller. With `--path`, that one; without `--path`, all of the caller's reservations on this task, never other owners'. Clearing a reservation of another owner or fence needs `--by-user`. Use it only once the runner in that worktree has stopped. |
| `anjir task list [--conv C] [--all]` | Shows conv/ID, state, owner, alive/dead/? (with the reason for `?` and the remaining `lease_until`), fence, the worktree or `state fenced only`, and the owner's last activity (Terra non-blocking). Without `--all`, `done` and `cancelled` tasks older than 24 h are hidden. |

`anjir status` gains a TASKS section: `running` and `pending` tasks in scope, plus running tasks whose owner is dead, marked `(takeover possible)`.

### Codex inside a read-only sandbox

Where the database is read-only (the U4 `immutable=1` fallback), task commands go through the outbox, as `outbox-write --kind task --conv C --task ID --op new|claim|touch|done|release|cancel|clear-worktree [--title T] [--fence N] [--worktree P] [--path P] [--result R]` (Terra blocking 2, Fable N-1). Each op takes the same arguments and follows the same rules as the direct command. `--force` and `--by-user` are not accepted through the outbox: the Stop hook has no tty, so the user must run those directly. The Stop hook applies the ops in written order when it drains the outbox. The result, including the new fence on a claim, shows up in the delivery report (`.anjir/delivery/$CODEX_THREAD_ID.json`) with one status per op (`task_new`, `task_claimed`, `task_touch`, `task_done`, `task_released`, `task_cancelled`, `task_worktree_cleared`, or `task_failed` with the reason). A claim through the outbox is therefore only confirmed at the start of the next turn. Where the database is writable (Terra, 2026-09-24), the direct CLI works and is preferred.

## 6. Worktree rule

- `claim --worktree PATH` adds a reservation row `(task, realpath of PATH, fence, owner)`. A task can hold several reservations: one per claim that named a path (Terra rev 4 blocking 1). A takeover never overwrites the previous owner's reservation.
- A reservation stays until `task clear-worktree` clears it. `done` clears only the reservation of the fence that finished; reservations of older fences stay, because a stale runner may still be writing there. Release, cancel and takeover keep all reservations (Terra rev 2 blocking 2).
- A claim naming a PATH reserved by another task is refused. A claim naming a PATH already reserved by the same task is refused too, with one exception: the task is `pending` and that reservation row's `owner` is the caller (a re-claim after the caller's own release; Fable rev 4 N-2). The row's `owner` column is the source of truth for this check, so `tasks` needs no `last_owner` (Terra rev 5 blocking 2). On such a reuse, the claim updates the row's `fence` to the new fence in the same transaction, so a later `done` frees it (Fable rev 5 B-1a). A takeover always needs a fresh path; the convention below yields one.
- `--force --by-user` onto a reserved PATH, inside the same claim transaction: set `cleared_at` on the existing row, write `task_worktree_cleared` with reason `forced`, then insert the new row. The unique index must never be hit on this path; an `IntegrityError` there is a bug and must not be caught silently (Fable rev 5 B-1b). The command prints a warning.
- A claim without `--worktree` is allowed for work that does not touch files. It shows as `state fenced only` in `claim`, `task list` and `status`, so nobody mistakes it for filesystem protection (Fable N-4, Terra non-blocking).
- anjir does not create, check or delete worktrees. The recommended convention (from `terra-arch-1`) is one worktree per claim under `~/work/worktrees/<repo>/<task-id>-f<fence>`, so a takeover naturally works in a fresh worktree and the stale runner's files stay separate.
- After a takeover, the old worktree is not removed. `task list` shows it, and cleanup is a human decision (the explicit-delete rule).

## 7. Data model

New table `tasks` (created in `SCHEMA`, and by migration for existing databases):

```
tasks(id TEXT NOT NULL, conv_id TEXT NOT NULL, title TEXT, created_by TEXT NOT NULL,
      owner TEXT, fence INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'pending',
      lease_until REAL, result_ref TEXT, created_at REAL, updated_at REAL,
      PRIMARY KEY(conv_id, id))
task_worktrees(conv_id TEXT NOT NULL, task_id TEXT NOT NULL, path TEXT NOT NULL,
      fence INTEGER NOT NULL, owner TEXT NOT NULL, reserved_at REAL, cleared_at REAL)
CREATE UNIQUE INDEX task_worktrees_active ON task_worktrees(path) WHERE cleared_at IS NULL
```

Clearing a reservation sets `cleared_at`; rows are never deleted, so the history of paths stays visible. The partial unique index makes "one active reservation per path" a database rule, not only application logic.

§12 adds to `messages`: `deadline_at REAL`, `late INTEGER NOT NULL DEFAULT 0`, and `recipient_log_offset INTEGER` (the recipient's transcript or rollout size at send time, see §12).

Events: `task_new`, `task_claimed`, `task_takeover`, `task_touch`, `task_done`, `task_released`, `task_cancelled`, `task_worktree_cleared`, `task_refused` (with the reason). These are the audit trail.

## 8. Failure scenarios

| Scenario | Outcome |
|---|---|
| Two sessions claim the same pending task at the same moment | `BEGIN IMMEDIATE` serialises them. The first gets fence 1; the second sees `running` + held and is refused. |
| The owner crashes (kill) | The liveness check says dead (Codex rollout unheld; Claude socket refuses). The next `claim` takes over with fence 2, needs a fresh worktree path, and writes a `task_takeover` event. |
| The crashed owner comes back and calls `done --fence 1` | Refused, because fence 1 is stale. Its result is not recorded. |
| The owner is Esc'd by the user | The claim is still held. The human decides, and can use `task release` or `cancel`. |
| Liveness cannot be checked from the claimant (sandbox) | The takeover is refused with `owner liveness unknown`; the claimant retries through the outbox, where the Stop hook checks from outside the sandbox. |
| The task is cancelled or released while the owner is still writing | The owner's `done`/`touch` fails. Its worktree stays reserved, so no other claim can use it until `clear-worktree`. |
| A claim through the outbox when the task was already taken | The delivery report shows `task_failed` with `held by NAME`. The model sees it next turn. |

## 9. Verification plan

Unit tests:
1. A pending claim succeeds with fence 1; a second claim is refused while the owner is alive.
2. After the owner is marked dead, a claim takes over with fence 2 and writes a `task_takeover` event, and the old fence's `done` is refused.
3. With unknown liveness, a claim is refused with `owner liveness unknown`; `lease_until` and `touch` only change what `task list` displays (Fable rev 4 B-1).
4. Worktree reservation: another task naming a reserved path is refused, including after release, cancel and takeover; `--force --by-user` overrides.
5. Multiple reservations: after a takeover with a fresh path, the old path stays reserved; `done` frees only the finishing fence's path; a pending re-claim by the row's owner reuses the path and moves the row to the new fence, so `done` frees it; another session's pending claim and any takeover on that path are refused; `--force --by-user` clears the old row with reason `forced` before inserting.
6. `clear-worktree`: the caller clears only its own rows (`--path` one, without `--path` all of its own on the task); another owner's row needs `--by-user`.
7. `(conv, id)` identity: the same ID in two conversations are two tasks.
8. Liveness is checked before the transaction, and a changed owner or fence inside it refuses the claim; a Claude socket file that refuses connections counts as dead.
9. `cancel` makes the owner's `done` fail; the creator, the owner or `--by-user` may cancel, and nobody else.
10. Outbox `--kind task`: every op (`new` to `clear-worktree`) is applied at drain in written order and reported in the delivery report; `--force`/`--by-user` are rejected.
11. Scope: a caller outside the conversation's project, or not a participant of it, is refused for every op, direct and through the outbox; `--by-user` skips only the participant check; the CLI cannot send as `anjir`.
12. `status` TASKS section: `(takeover possible)` appears for a dead owner.
13. Migration: an existing B1 database gets the `tasks` and `task_worktrees` tables and the new `messages` columns, and read-only readers without them do not crash.

Hands-on:
- H1: Terra and Atria claim the same task at the same time; one wins and the other sees `held by`.
- H2: kill the owning disposable Codex session (on an isolated tmux socket, per the tmux rule); another session takes over with fence 2 on a fresh worktree path; `done --fence 1` from a resumed copy of the old session is refused.
- H3: cancel, then release, a task while its owner process is deliberately kept alive; another task's claim on the same worktree must be refused until `clear-worktree` (Terra non-blocking).

## 10. Decisions and rejected alternatives

- **Fixed TTL lease** (Fable's first proposal). Rejected: Atria turns outlast any fixed TTL.
- **TTL fallback that grants a takeover when liveness is unknown** (rev 1). Rejected (Fable B-1): the verdict would depend on who asks. `lease_until` is shown for information only.
- **Global task IDs** (rev 1). Rejected (Terra blocking 1): tasks belong to a conversation, so the key is `(conv_id, id)`.
- **Worktree exclusive only while `running`** (rev 1). Rejected (Terra blocking 2): after a release or cancel, the old runner may still be writing.
- **One `worktree` column per task** (rev 2 to 4). Rejected (Terra rev 4 blocking 1): a takeover overwrote the old path, which the stale runner may still use, and freed it for other tasks.
- **Renewal from the Stop hook.** Rejected by U1: the hook does not fire on Esc or crash.
- **Esc releases the claim.** Rejected: the session is alive, and a human pressed Esc on purpose.
- **anjir creates worktrees.** Rejected: that would make anjir a workspace manager. It records the path and enforces uniqueness only.
- **Lease required for every message.** Rejected (all three in `terra-arch-1`): tasks are opt-in.
- **Automatic takeover.** Rejected: at-most-once, explicit actions only.

## 11. Known risks

- A Claude session that hangs while alive (its socket still accepts connections) can only be taken over with `--force --by-user`.
- A claim without a worktree protects anjir's state only (`state fenced only`), not files.
- Worktree reservations can pile up if nobody runs `clear-worktree`. `task list` shows them, and cleanup stays a human decision.
- An outbox claim is only confirmed on the next turn, so a Codex model in a read-only sandbox must not start work before it has read the report.
- The fence only guards anjir's state. A stale runner can still write files in its own worktree; the worktree convention keeps that away from the new owner's files.
- §12 `busy`/`seen` read recipient logs on every `status`/`log` call. Scanning starts at `recipient_log_offset`, so cost grows with what the recipient wrote since the send, not with the whole transcript (Fable N-6). A very chatty recipient still makes this slower; add a cached offset per `(msg_id, file)` if it shows up.
- The detached watcher (§12) is not verified yet on either harness; hands-on H4 covers it.

## 12. Waiting for answers

Moved to `2026-09-24-anjir-b2a-waiting-for-answers-design.md` (B2a).

## 13. Review log

- Revision 1: initial draft, for Terra and Fable.
- Revision 2 (`b2-spec-review`):
  - Fable B-1: liveness `?` never grants a takeover; `lease_until` is informational only (§4).
  - Terra blocking 1: the task key is `(conv_id, id)` and every command takes `--conv` (§5, §7).
  - Terra blocking 2: a worktree stays reserved until `done` or `clear-worktree` (§6).
  - Fable N-1: liveness is checked before the transaction and re-validated inside it (§5).
  - Fable N-2: Claude liveness for claims means the socket accepts a connection (§4).
  - Fable N-3: the owner may cancel its own task (§5).
  - Fable N-4 and Terra: claims without a worktree are labelled `state fenced only` (§5, §6).
  - Terra: `task list` shows the reason for a `?` and the remaining lease (§5); hands-on H3 (§9).
- Revision 3: §12 (seen/busy, deadlines, notices through anjir's own send path), agreed by Terra and Fable in `b2-spec-review` after the 10:11 idle incident; built first, before the task lease.
- Revision 4: rev 3 approved by Terra (OK) and Fable (OK with 3 non-blocking notes). Applied: `expired` is never permission to proceed, and a late reply reopens the decision; the watcher for a Codex sender starts from `codex-stop`; `?` never yields a `dead` notice; `--deadline` has no default.
- Revision 5: the first review of the whole document (rev 4 had only been reviewed section by section). Fixed the section order (§12/§13). Terra blocking 1: reservations are rows in `task_worktrees`, one per claim, so a takeover keeps the old path reserved (§6, §7). Terra blocking 2 and Fable N-1: the outbox accepts every task op, `--force`/`--by-user` excluded (§5). Terra blocking 3: `outbox-write --deadline` (§12). Fable B-1: unit test 3 matches §4, and the tests are numbered in order (§9). Fable N-2: a pending re-claim by the last owner may reuse its path (§6). Fable N-3: detached watcher with a lock per sender (§12). Fable N-4: notices have `expects_reply=0`. Fable N-5: one notice per sender per 5 minutes. Fable N-6: scanning starts at `recipient_log_offset` (§11, §12).
- Revision 6 (review of rev 5): Terra blocking 1: `clear-worktree` works per reservation; another owner's row needs `--by-user` (§5). Terra blocking 2 and Fable B-1a: pending re-claim reuse is decided by the reservation row's `owner`, and moves the row to the new fence (§6). Fable B-1b: `--force --by-user` clears the old row inside the claim transaction (§6). Fable N-1: a shrunk log file is scanned from 0. Fable N-2: combined notices have one line per `(msg_id, condition)` (§12).
- Revision 7 (review of rev 6; Fable OK with one cosmetic note, fixed in the Status line): Terra blocking: every task op checks project scope and conversation participation, `--by-user` skips only the participant check (§5); notices from `anjir` use an internal flag the CLI cannot set (§12).
