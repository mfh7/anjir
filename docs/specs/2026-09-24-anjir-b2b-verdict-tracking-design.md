# ANJIR B2b: verdict tracking

Status: revision 3, 2026-09-24. It applies the whole-document reviews of rev 1 and rev 2 by Terra and Fable in anjir conversation `b2b-spec-review`; see §12. Author: Claude Code (`claude-opus-5-5`, session `claude-68b1b42d`). Built after B2a is merged (both change `send()`).

Builds on: B1, the gap round, and B2a (`2026-09-24-anjir-b2a-waiting-for-answers-design.md`: notices, deadlines).

## 1. Problem

The protocol rule ("a decision asks for an explicit verdict; proceed only on OK from every reviewer or on the user's decision") exists as text in `~/.claude/CLAUDE.md` line 119 and `~/.codex/AGENTS.md` line 53. Opus sessions broke it three times on 2026-09-24 alone:
- `b2-spec-review`, rev 2 and rev 4: revisions sent with `--fyi` ("reply only if blocking"; "nothing waits for you").
- `memory-research` (session `claude-da41e808`), 11:28-11:29 WIB:
  - Terra answered `blocking:`.
  - Within 50 s, the session applied the revision and sent it with `--fyi` on the last hop (6/6).
  - It told Terra to open a new conversation for corrections, which the envelope forbids.
  - It committed the summary (`8c94ed4`) and reported "done". Terra never gave a verdict on the revision.

In all three cases, the requester never asked for a verdict on the revision. A text rule cannot stop this, because anjir does not know what a verdict is.

Goal: the **reviewer's** answer drives enforcement. A `blocking:` reply opens a block that only that reviewer's later `OK` (or the user) can close. While it is open, anjir refuses `--fyi` in that conversation, and git refuses the requester's commits and pushes.

## 2. Non-goals and limits

- Judging whether a revision really fixes a blocking point. anjir only tracks that the same reviewer said `OK` afterwards.
- A security boundary. The gate (§6) stops an agent that forgets or hurries. It does not stop one that deliberately runs `git commit --no-verify`, edits the hooks, or commits in a repository without them.
- Blocking the user. `--by-user` and commits from the user's own terminal are never gated.

## 3. Verdicts

- **Parsing, on every reply.** Every reply is parsed, whatever message it answers: `send --reply-to`, the outbox drain, and a Codex final answer that starts with `[reply_to=…]`. First the optional `[reply_to=…]` header, leading whitespace and `**` are stripped. Then:
  - a reply whose first word is `OK` (case-insensitive, optionally followed by `.`, `,` or `:`) has verdict `ok`;
  - a reply that starts with `blocking:` (case-insensitive; the colon is required, and may be wrapped in `**`) has verdict `blocking`;
  - anything else has no verdict.

  Synonyms (`Oke`, `setuju`, `LGTM`, `approved`) are **not** verdicts (Fable N-4). The colon keeps prose such as "blocking I/O is slow" from opening a block.
- **Asking for one.** `anjir send --verdict` (and `outbox-write --verdict`) marks a message as a verdict request: `messages.asks_verdict = 1`. `--verdict` and `--fyi` exclude each other. The envelope head gains ` verdict=required`, and the how-to line gains: "Your reply must start with `OK` or `blocking: <reason>`. anjir rejects any other reply to this message."
- **Format enforced for requests.** A reply to an `asks_verdict` message that has no verdict is refused on every path, with `a reply to verdict request M must start with OK or blocking: <reason>`:
  - direct `send`: exit 2, nothing reserved;
  - outbox drain: `outbox_failed` in the delivery report;
  - Codex final answer: `reply_failed` in the delivery report.

  The text stays in the event. If the reviewer never fixes the format, B2a's watcher reports `seen, no reply`. Replies to other messages stay free-form.
- **Supersede.** A new `--verdict` request from S to R in conversation C supersedes S's older unanswered `--verdict` requests to R in C (`verdict_superseded_by`). They are no longer pending.

## 4. Blocks and the rules in `send()`

Terms, per conversation C, requester S and reviewer R:
- **Open block.** R sent S a reply in C with verdict `blocking` (message B). It is **cleared** only by an `OK` from R that replies to a **verdict request** (`asks_verdict=1`) that S sent to R **after** B (Terra rev 1 blocking 1, rev 2 blocking). That request is the revision. An `OK` to an older message, or to a plain discussion message sent after B ("is this format clear?" "OK"), never clears it. The revision therefore has to be sent with `--verdict`. When R sends several blocking replies, each one opens its own block, and each is cleared the same way.
- **Pending request.** S's `asks_verdict` message to R, `status='sent'`, not answered, not superseded, not waived.

Rules:
1. **No `--fyi` while a block is open.** S cannot send with `--fyi` in C while S has an open block in C. Error: `R answered blocking (B); send the revision without --fyi and wait for R's OK, or ask the user to waive it`. This refuses the 11:29 message.
2. **Room for the answer.** `send --verdict` to n recipients needs `hops_used + 2n <= cap`. Otherwise it is refused with `not enough hops for the answers (used U of CAP); run anjir extend --conv C --reason R first`. A plain revision at the cap is not refused, but R's answer arrives `capped`. The block then stays open and the gate stays shut, so the only way on is `anjir extend`, not a new conversation.
3. **Discussion stays possible** (Fable N-1). S may reply to a blocking message without `--verdict`, for example to ask a clarifying question. That reply must not use `--fyi` (rule 1), and neither it nor an `OK` to it clears the block.
4. **Orphaned blocks** (Fable rev 2 B-1). A session that restarts gets a new name (2026-09-24: `claude-56d9b04d` became `claude-68b1b42d` in the middle of a review), and the new session has no open block of its own. An open block whose requester is **definitely dead** (liveness `False`, not `?`) is *orphaned*. It gates every session in the project (§6) until one of two things happens:
   - a live session adopts it with `anjir adopt --block B`, and becomes the requester. The block then follows the normal rules, and that session's revision, sent with `--verdict` to R, can clear it;
   - the user waives it.

   `adopt` is refused while the original requester is alive or `?`. It records `verdict_adopted` with the old and new requester.

The rules run inside `send()`, so they hold for the CLI, the outbox drain and the Codex final-answer path alike.

## 5. Waiving

`anjir waive --msg M --reason R --by-user`:
- marks request M as waived, or clears the open block M;
- records a `verdict_waived` event with the tty;
- sends a `--fyi` note to the reviewer: "the user waived your verdict on M: R".

It needs `--by-user`, with the same tty rule as `extend`, so an agent cannot waive. This is the only way to proceed without an `OK`, which matches the protocol rule's "or on the user's decision". Use it for a dead reviewer, a reviewer that keeps ignoring the format, or an obsolete request. Like `extend --by-user`, it runs from the user's own terminal, not through Claude Code's `!` prefix.

## 6. Commit gate (git hooks)

Terra blocking 2: a regex over the Bash command is easy to bypass (`sh -c`, scripts, `python` subprocesses). The gate therefore lives in git itself.

- **`anjir gate`** identifies the calling session from its environment, as `status --inbox` does: `CODEX_THREAD_ID` first, then `CLAUDE_CODE_SESSION_ID`. In conversations of the repository's project, it lists the caller's open blocks and every orphaned block (§4 rule 4), with the old requester's name and the blocking message. It exits 1 if there is one, 0 otherwise. Pending requests (no answer yet) are listed as information but do **not** gate: committing a draft or unrelated work while a review is in progress is normal, and silence is B2a's job (author's review, rev 2). The intended flow is: write the revision, ask for the verdict, and commit the decided result after the `OK`. While a block is open, all of the requester's commits in that project are refused, including unrelated ones. That is deliberate: someone objected to the requester's work, so resolve the block first or ask the user to waive it.
  - Without either variable (the user's own terminal), it exits 0 silently.
  - With a variable but no registered session, it prints a warning to stderr and records `gate_unregistered` (Fable N-3). It exits 0 unless the project has an orphaned block: orphans gate every session (§4 rule 4), and a restarted requester whose registration failed is exactly such a session (Terra plan review).
  - It reads the database read-only (`immutable=1` fallback), so it also works inside the Codex sandbox. There the snapshot can lag a few seconds behind a newly arrived `OK`; if the gate refuses although the `OK` is there, commit again (Fable N-3). Liveness for orphan detection can be `?` inside the sandbox; `?` never orphans a block.
- **Hooks.** `anjir gate --install-hooks` writes `pre-commit`, `pre-merge-commit` and `pre-push` into the repository's `.git/hooks`. Each one runs `anjir gate`, and passes the refusal text to stderr on exit 1.
  - An existing hook is kept: it is renamed to `<name>.local` and called first.
  - If the repository sets `core.hooksPath` (husky and similar), the install refuses and prints what to add there instead.
  - Installation is per repository, starting with `agent-orchestrator`. `.git/hooks` is not versioned and not chezmoi-managed. It lives in the common git directory (`git rev-parse --git-common-dir`), so every worktree of the repository, such as `~/work/worktrees/agent-orchestrator/*`, is gated as well (Fable N-1).
- **Coverage.** Every commit, merge commit and push made by a process that inherited the session's environment is gated: a direct Bash command, `sh -c`, a script, a subprocess, and a subagent's Bash (to be checked hands-on, H3). Codex sessions are gated too, because `CODEX_THREAD_ID` is inherited. **Not covered:**
  - `--no-verify`;
  - repositories without the hooks;
  - server-side actions such as `gh pr merge` (it merges on GitHub, not through a local hook);
  - a fast-forward `git merge`, which creates no commit and so never runs `pre-merge-commit` (`git merge --no-ff`, the plans' convention, is gated) (Fable N-2);
  - commits in the user's own terminal.

  The limit is stated in §2.

## 7. Visibility

- `anjir status` gains an OPEN VERDICTS section: open blocks and pending requests, per conversation, requester → reviewer, with age and B2a state (`queued`/`busy`/`seen`).
- `anjir status --inbox` marks messages that ask the caller for a verdict with `VERDICT REQUESTED`, and lists the caller's own open blocks (as requester) at the top.
- `anjir log` shows `verdict=ok|blocking` on replies, `asks_verdict` on requests, and `superseded_by=`/`waived` where set.

## 8. Data model

New `messages` columns, by migration: `asks_verdict INTEGER NOT NULL DEFAULT 0`, `verdict TEXT`, `verdict_superseded_by TEXT`, `verdict_waived INTEGER NOT NULL DEFAULT 0`, `verdict_adopted_by TEXT` (on the blocking reply; when set, it replaces the original requester in every block query). A block is derived by a query, not stored: B is a `verdict='blocking'` reply from R to S in C, with `verdict_waived=0`, and there is no `verdict='ok'` reply from R whose `reply_to` names an `asks_verdict=1` message S sent to R in C after B's `created_at`. Events: `verdict_recorded`, `verdict_adopted`, `verdict_refused` (format, rule 1 or rule 2, with the reason), `verdict_superseded`, `verdict_waived`, `gate_blocked`, `gate_unregistered`.

## 9. Failure scenarios

| Scenario | Outcome |
|---|---|
| Requester sends a revision without `--verdict`; the reviewer answers `blocking:` (Fable B-1) | The block opens anyway. `--fyi` in C is refused, and commits are refused until the reviewer's `OK` on a later message. |
| Requester answers a block with `--fyi` (the 11:29 case) | Refused by rule 1. |
| Requester commits right after sending the revision | `pre-commit` refuses until the reviewer's `OK` arrives, or the user waives. |
| Requester commits through `sh -c` or a Python script | Still refused: the git hook runs, and the environment is inherited. |
| Reviewer says `OK` to an old message after a block, or to a clarifying question | The block stays open (§4). |
| Requester restarts under a new name while a block is open | The block is orphaned once the old session is definitely dead, and it gates every session in the project. The new session runs `anjir adopt --block B`, sends the revision with `--verdict`, and waits for R's `OK`. |
| Reviewer answers a verdict request in free text | Refused at send; the reviewer retries with `blocking: …` or `OK`. |
| Reviewer writes "LGTM" or "setuju" | Not a verdict. It is refused if it answers a verdict request, and it never clears a block. |
| Revision at the last hop | Rule 2 refuses a `--verdict` request. A plain revision goes out, the reply is `capped`, the block stays open, and `anjir extend` is the way on. |
| Reviewer session dies | The block or request stays open, and B2a sends a `dead` notice. Only the user can waive. |
| Codex requester commits before the `OK` | Refused by the same hooks (`CODEX_THREAD_ID`). |
| Agent runs `git commit --no-verify` | Not stopped (§2). `status` still shows the open block. |
| Read-only, unmigrated database | `status`/`log` use `_col()` and show no verdict data. `gate` exits 0 with a warning. |

## 10. Verification

Unit tests:
1. Verdict parsing on every reply: `OK`, `ok.`, `OK,`, `**blocking:**`, `blocking: x`, with and without `[reply_to=…]`. Not verdicts: `blocking I/O`, `LGTM`, `setuju`, `Oke`.
2. A block opens from a reply to a non-verdict message. It is cleared only by an `OK` to a later **verdict request**; an `OK` to an earlier message, or to a later plain message, does not clear it. Several blocks from one reviewer are each tracked.
3. Rule 1 on all three paths (direct, outbox, final answer); rule 2's hop arithmetic for n recipients; rule 3 (a non-`--fyi` reply to a block is allowed and does not clear it).
4. Format refusal for replies to verdict requests, on all three paths, with the reason in the delivery report and the event.
5. Supersede, and waive (`--by-user` only), with the note to the reviewer.
6. `gate`:
   - exit 1 with an open block in the repository's project; a pending request alone is listed but exits 0;
   - exit 1 for every session when a block's requester is definitely dead (orphaned); `?` liveness does not orphan; after `adopt`, the adopter is gated and other sessions are not; `adopt` is refused while the requester is alive or `?`;
   - exit 0 after `OK`, after a waive, for another project, with no environment, or unregistered without orphaned blocks (then with a warning and an event); exit 1 for an unregistered caller when an orphaned block exists;
   - Codex identification by `CODEX_THREAD_ID`.
7. `--install-hooks`: writes three hooks, keeps an existing hook as `.local` and calls it first, and refuses when `core.hooksPath` is set.
8. Migration and read-only readers.

Hands-on:
- H1: repeat the memory-research case. The reviewer answers `blocking:` to a plain message. Then try `--fyi` (refused), `git commit` (refused by the hook), and `sh -c 'git commit …'` (refused). Send the revision; the reviewer answers `OK`; the commit passes.
- H2: a reviewer answers a `--verdict` request in free text: refused, then corrected.
- H3: a subagent (Agent tool) of a gated Claude session tries `git commit`: refused. A Codex session with an open block tries `git commit` in its sandbox: refused.

## 11. Rule text

`~/.claude/CLAUDE.md` (chezmoi-managed: edit the source, `chezmoi apply`, then `re-add` and push, per the dual-Mac procedure) and `~/.codex/AGENTS.md` (not chezmoi-managed), in the anjir section: replace the verdict sentence with "Ask for a decision with `anjir send --verdict`. A verdict is a reply starting with `OK` or `blocking: <reason>`. A block is cleared only by the same reviewer's `OK` on a later message: send the revision and wait. At the hop cap, run `anjir extend`. Commits are refused while you have an open block." The text describes what anjir enforces. Both edits need the user's OK (global config), per Fable N-5.

## 12. Review log

- Revision 1: initial draft.
- Revision 2 (Terra, Fable):
  - Fable B-1: verdicts are parsed on every reply, so the reviewer's `blocking:` opens a block even when the requester never asked (§3, §4).
  - Terra blocking 1: a block is cleared only by an `OK` on a message sent after it (§4, §8).
  - Terra blocking 2: the gate moved from a Bash-command regex to git hooks keyed on the inherited session environment. This covers `sh -c`, scripts and subprocesses, and Codex sessions. `--no-verify` remains an explicit, documented bypass (§2, §6).
  - Fable N-1: the old rule 2 was dropped; discussion after a block is allowed, and it does not clear the block.
  - Fable N-2: coverage is listed.
  - Fable N-3: unregistered sessions produce a warning and an event.
  - Fable N-4: no synonyms.
  - Fable N-5: the chezmoi steps.
  - The `PreToolUse` hook and the `settings.json` edit are gone.
- Revision 3 (review of rev 2):
  - Terra blocking: only an `OK` on a verdict request sent after the block clears it (§4, §8).
  - Fable B-1: orphaned blocks after a restart gate the whole project until `adopt` or a user waive (§4 rule 4, §6, §9).
  - Fable N-1: worktrees are gated through the common git directory.
  - Fable N-2: fast-forward merges are not covered.
  - Fable N-3: the read-only snapshot can lag.
- Implementation review (Opus, 2026-09-25):
  - The hook skips the user's own terminal before running Python, and blocks only on the gate's refusal code (10). Any anjir or database failure fails open with a warning (§2: never block the user).
  - `Blocking: none` (and none/nothing/no/n/a/0/-) is not a verdict.
  - A blocking answer to a revision that was already superseded does not block.
  - A `pre-rebase` hook is added. `cherry-pick`, `revert` and `am` still bypass the gate, and join the known limits with `--no-verify`.
  - Indexes on `messages(verdict, conv_id)` and `messages(conv_id, sender, recipient)`.
  - A rename carries history only for the same native session id (PID-keyed socket paths can be reused), with `UPDATE OR IGNORE` for shared messages. After a Claude `/clear` with a new name, the old block is orphaned and the new session runs `anjir adopt`.
