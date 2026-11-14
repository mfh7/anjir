# PM-DONE design: `anjir pm done`

Revision: 3 (code review `claude/pmd-cr`: R7 initial register prompt added after the user-reported seatless `pm start`; R3 key tied to the released occupancy; R4 already-ended message. Rev 2: review r1 C1 key and delivery path, C2 sqlite errors; F1, F2, F6 folded in). Base: master `d5f877a` (0.31.0). Slice code: PM-DONE. Release: minor, 0.32.0.

## Intent

User 2026-11-02: the PM lifecycle should be as simple as `anjir pm start` and `anjir pm done`. On 19:5x WIB the user chose the scope "handoff + release the seat": `pm done` writes the handoff and frees the `project-manager` seat of the project, so the next PM can take the seat (`anjir register project-manager`) without the live-holder refusal and receives the notes on that register. The user closes the harness session. Nothing is deleted: worktrees, branches and the `pm-start.json` choice stay.

Already covered, not rebuilt: a seat held by a dead session is ended `rebound` when the next session takes it (`occupancy.occupy`, holder-dead check), so `pm done` needs no dead-session path.

## Decisions

| # | Decision | Source |
| --- | --- | --- |
| D1 | Scope: handoff, then release the seat. No worktree or branch cleanup, no session kill. | user choice 2026-11-02 |
| D2 | The handoff goes through the existing `handoffs.write_handoff` with the automatic key, so it is keyed `seat:project-manager@<project id>` while the seat is still held; the next holder's `anjir register project-manager` delivers it (`_deliver_seat_handoff`), for claude and pi alike. | reuse, C4; review C1 |
| D3 | Only the session that holds `project-manager` in the current project may run it; anyone else exits 2 with nothing written. The user's terminal is not a holder and is refused. | least surprise; dead holders already handled |
| D4 | The seat ends with the existing reason `released` and the existing `occupancy_ended` event; no schema change. | no schema change |

## Requirements

- **R1** Command. `anjir pm done --title TITLE` with the body on stdin, run from inside a git repository. `--title` is required; title and body pass the same `handoffs._check_handoff` limits as `anjir wrap`. `--harness`, `--model` and any argv after `--` are refused for `done`, and `--title` is refused for `start`. A usage or limit failure exits 2 and writes nothing.
- **R2** Authority. The caller is identified as `wrap` does (`_caller_ident`). The caller must hold an active occupancy whose canonical seat is `project-manager` in the project of the current directory. Otherwise exit 2 with one stderr line naming the reason (not in a session; no `project-manager` seat in this project; the seat is held by another session), and nothing is written.
- **R3** Handoff. After R2 passes, the handoff is written with `handoffs.write_handoff` with the key given explicitly from the occupancy being released (`seat:<its seat>@<its project id>`), never the automatic key, so a caller with another active occupancy cannot misroute it; it is therefore keyed `seat:project-manager@<project id>` and supersedes the earlier open handoff with that key and the author's own open handoffs, exactly as `wrap` does.
- **R4** Release. After the handoff is committed, the caller's `project-manager` occupancy in this project is ended with reason `released` through the occupancy module, emitting the existing `occupancy_ended` event only when the row actually changed from `active` (rowcount 1); a row already ended in between is a release failure. Other occupancies of the caller are untouched. Every `sqlite3.Error` or `OSError` becomes one stderr line, never a traceback: before the handoff commit it exits 1 with nothing written; after it, the command exits 1 with the cause and names the saved handoff id; after a sqlite or OS error a rerun writes a new handoff that supersedes the first and retries the release; when the row was already ended, the message says the seat was already ended and the handoff waits for the next holder's register (no rerun advice).
- **R5** Output. On success stdout holds the `wrap` saved line and `seat project-manager@<project key> released; close this session when ready`. Exit 0.
- **R6** No side effects beyond R3 and R4: no schema, `config.db`, `pm-start.json`, worktree, branch or process change. `anjir pm start` behaviour is unchanged except R7.
- **R7** Seat at start. `anjir pm start` appends one initial prompt as the last harness argv so the launched session takes the seat: claude `Run: anjir register --name project-manager`, pi `Run: anjir register --harness pi --name project-manager`. It is not appended when the extra argv already holds a positional prompt, or holds `--resume`, `-r`, `--continue`, `-c`, `--print` or `-p` (a resumed or print session keeps its own input). The prompt text must parse as a valid `anjir register` command.

## Acceptance criteria

- **AC1** (R1) `pm done` without `--title` exits 2; an over-limit title or body exits 2; `done` with `--harness`, `--model` or argv after `--`, and `start` with `--title`, exit 2; in every case the handoffs and occupancies tables are byte-equal before and after.
- **AC2** (R2) Exit 2 and nothing written for: no session in the environment; a session with no occupancy; a session holding another seat; a session holding `project-manager` in another project; a run outside a git repository.
- **AC3** (R3) A holder's run writes one open handoff whose key is a `_key_variants` spelling of `seat:project-manager@<project id>`, with the given title and body; an earlier open handoff with that key becomes superseded; a second session that then runs `anjir register project-manager` in the same project gets the `handoff ... delivered` line and the handoff becomes `claimed`.
- **AC4** (R4) After success the caller has no active `project-manager` occupancy in the project, the ended row has reason `released`, one `occupancy_ended` event exists for it, and the caller's other active occupancies are unchanged. A new session can then bind `project-manager` in that project without the holder-live refusal.
- **AC5** (R4) With the release forced to fail after the handoff commit by a real `sqlite3.OperationalError` (and, separately, by the row already being ended), exit 1 with no traceback, the message names the handoff id, the handoff stays open and the occupancy stays active; a second run succeeds and leaves exactly one open handoff with the key.
- **AC6** (R5, R6) Success output is exactly the two lines; `config.db` bytes, `pm-start.json` bytes and the worktrees directory listing are unchanged; `anjir pm start` tests pass with only the argv expectations R7 changes.
- **AC7** (R7) The built argv ends with the stated prompt for claude and for pi; no prompt is added with a positional prompt in the extra argv, nor with each of `--resume`, `-r`, `--continue`, `-c`, `--print`, `-p`; each prompt minus `Run: anjir ` parses with anjir's own argument parser as `register` with name `project-manager` (and harness `pi` for pi).
- **AC8** (R3) A caller holding `project-manager` and another active seat: the handoff key is the `project-manager` key, not the other seat's.

## Out of scope

Worktree and branch cleanup, killing the harness process, a user-terminal release of a live holder, Pi-specific context gates.
