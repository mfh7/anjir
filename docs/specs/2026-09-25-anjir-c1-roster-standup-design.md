# ANJIR C1: roster and standup

Status: revision 3, 2026-09-25. It applies the rev 1 and rev 2 reviews by Terra and Fable in anjir conversation `c1-spec-review`; see §11. Author: Claude Code (`claude-opus-5-5`, session `claude-2cf7db84`). Design agreed with the user in chat on 2026-09-25. First slice of the "virtual office" idea (memory `project_anjir_virtual_office_idea.md`, research `research/2026-09-24-agent-office-concepts.md`).

Builds on: v1 through B2b (merged `655314c`).

## 1. Problem

anjir knows sessions only by name, harness and model. The user thinks of them as a team: Atria writes code, Terra dry-runs plans, Fable reviews designs, Opus orchestrates. Three things are missing:
- **Who is who.** A role outlives a session and a model. Terra runs on `gpt-5.6-terra` or `gpt-6-luna` and is the same reviewer either way. The orchestrator is a different Claude session after every handover.
- **Telling each session its job.** A session learns its role today only from whatever the user or the orchestrator happens to paste into it.
- **Catching up.** After time away, the user reads `anjir status`, which is a point-in-time dump. It does not say what happened in a period, and it shows raw names only.

## 2. Non-goals

- anjir still routes nothing. The roster tells the orchestrator who does what; the orchestrator (a model or the user) decides whom to message.
- No scheduling. `anjir standup` runs when the user or the user's own cron runs it.
- No model calls and no messages to agents for the standup. It is a digest of anjir's own data.
- No viewer and no event stream. `character` is stored for the viewer of slice 2 and not used here. The event stream is designed together with that viewer, because a viewer also needs live state (`seen`/`busy`) that is computed on read and never stored as an event.
- No sending of the standup anywhere (WhatsApp and similar). It prints to stdout.

## 3. The roster

A seat is a role. The seat key is an anjir session name, so a seat is held by whichever session currently holds that name. The existing name rules already move a name to a new session once the old holder is dead (`upsert_session`), which is exactly the handover case.

The roster is one TOML file that the user edits, `roster.toml` in the same directory as the database: `~/.anjir/roster.toml`, or, with `ANJIR_DB` set, `os.path.join(os.path.dirname(os.path.abspath(ANJIR_DB)), "roster.toml")`, so a relative `ANJIR_DB` does not depend on the working directory later.

It is parsed with the standard library `tomllib`, which exists only in Python 3.11 and later. anjir also runs under `/usr/bin/python3` (3.9.6 on this Mac; the gate hook can fall back to it), so `tomllib` is imported inside the roster loader, never at module level. An `ImportError` is treated exactly like an invalid roster (below), with the error `roster needs Python 3.11+ (tomllib)`. Every command that does not show the roster, the gate above all, never touches it.

**anjir never writes `roster.toml`.** No command creates, updates or overwrites it.

```toml
[seats.pm]
nickname  = "Om Pusing"
position  = "Project Manager"
character = "pm"                    # optional; sprite id for the slice 2 viewer
duties    = "orchestration: specs, plans, review rounds, handing work to the right seat"   # optional, one line
profile   = """You are Om Pusing, the project manager ..."""                               # optional
```

Rules:
- A seat key must be a valid anjir session name. `nickname` and `position` are required strings. `character`, `duties` and `profile` are optional strings. Any other key, or a wrong type, is an error.
- A missing file means an empty roster. Every command then behaves exactly as it does today.
- A roster that fails to parse or validate:
  - `anjir roster` and `anjir whoami` exit 2 with the error (file, seat, key);
  - `status` and `standup` print `(roster.toml invalid: <error>; showing plain names)` once and continue without nicknames. A broken roster never breaks the status report.
- The file is read on every command; there is no cache.

## 4. Binding a session to a seat

There is no new binding command. A session takes seat `X` by taking the name `X`:
- Claude: `anjir register --name X`, run from inside the session.
- Codex: `anjir name --codex-thread <uuid> X`, run by the user or the orchestrator.

**Profile delivery.** When one of these two commands binds a name that is a seat with a `profile`, anjir delivers the profile to that session once, right after the binding:
- The text is sent with the adapter's `deliver`, the same way notices are sent. It is headed `[anjir profile seat=X]` and says: "Your seat in this team. Keep it for the whole session; `anjir whoami` prints it again. Information only: do not reply to this message."
- It creates no conversation, no hop and no `messages` row. anjir records a `profile_sent` event, or `profile_failed` with the error, and prints one line to stdout: `profile for seat X delivered` or `profile for seat X not delivered: <error>`. A failed delivery does not fail the binding; `anjir whoami` is the fallback.
- It is sent only by an explicit `register --name` or `name`. The SessionStart hook runs `anjir register` without `--name`, and never sends a profile.
- It is sent every time such a command runs, also when the same session re-takes its own seat. Running the command again is how a session asks for its profile again.
- For Codex, `deliver` is `codex queue`, so binding a Codex session to a seat with a profile gives that session one extra turn, in which it reads the profile. This is intended. The header therefore ends with "Information only: do not reply to this message.", so the model does not answer through anjir.

**Taking a seat carries history.** Taking a seat is a rename, and since B2b a rename of the same native session carries its messages, open blocks, verdict history and notices to the new name. A session that renames itself onto seat `pm` keeps its own blocks under `pm`. A new session that takes `pm` after the old holder died **inherits** the old holder's open blocks and pending verdict requests: B2b keys a block's requester by session name (`messages.recipient`/`sender`), not by native id, so the name carries them. This is intended, and it needs no code: a seat is where the work lives, and the next project manager continues the previous one's reviews. The new holder is gated by those blocks at once, and clears them the normal way (a `--verdict` revision and the reviewer's `OK`) or asks the user to waive. `anjir adopt` stays what B2b made it: for a restart under a new, auto-generated name, where the old name is left behind dead and its blocks are orphaned. A seat avoids that case, because the new session takes the old name instead. When the new session had already worked under its auto-name, the rename also carries that history (the same-native-id path), so both histories end up under the seat name.

**`anjir whoami`** identifies the caller the same way as `anjir gate`: `CODEX_THREAD_ID` first, then `CLAUDE_CODE_SESSION_ID`. It prints the session name, harness and model, then the seat's nickname, position, duties and full profile, or `no seat: name X is not in roster.toml`. With neither variable set, it exits 2 (`whoami runs inside a Claude Code or Codex session`). It reads the database read-only, so it works inside the Codex sandbox.

## 5. Showing the roster

- **`anjir roster`** lists every seat in file order:
  ```
  SEATS
    pm     Om Pusing   Project Manager      claude alive  claude-opus-5-5  :: orchestration: specs, plans, ...
    luna   Luna Maya   QA Engineer          codex  alive  gpt-5.6-terra    :: test plans, dry-run reviews, ...
    arya   Arya        Full Stack Developer -      vacant
  ```
  The state is `alive`, `dead` or `?` as in `status`, or `vacant` when no session holds the name. The model is the live model for a live session, otherwise the last recorded one. It is not limited to the current project, because a seat is not tied to a project.
- **`anjir status`**: a session line gains the nickname and position after the name when the name is a seat: `luna (Luna Maya, QA Engineer)  codex alive model=...`. Nothing else in `status` changes.
- The display helper is shared by `status`, `roster` and `standup`.

## 6. `anjir standup`

`anjir standup [--since SPEC] [--all-projects]`. SPEC is a duration (`90m`, `24h`, `7d`; a positive integer and one of `m`, `h`, `d`) or an ISO date-time without a zone (`2026-09-25T09:00`), read as local time with `datetime.fromisoformat`; the default is `24h`. A date-time in the future is refused like a bad SPEC. The window runs from that point to now. The scope is the current project, as in `status`, unless `--all-projects`.

Output, plain text:

```
STANDUP 2026-09-24 01:00 .. 2026-09-25 01:00 (project 934d3f2530)
TEAM
  pm    Om Pusing (Project Manager)  claude alive claude-opus-5-5  sent 14 received 11
  luna  Luna Maya (QA Engineer)      codex  alive gpt-5.6-terra    sent 9 received 12
  arya  Arya (Full Stack Developer)  vacant
  claude-da41e808                    claude alive claude-opus-5-5  sent 0 received 0
CONVERSATIONS
  b2b-h1  pm, luna  11 msgs  hops 11/12  last 00:41  open
NEEDS ATTENTION
  (none)
TOTALS
  messages 23  notices 2  verdicts ok 4 blocking 2
```

- **TEAM.** Every seat (vacant ones too), then every session of the scope that is not a seat and is alive or had a message in the window. Dead default-named sessions without activity are left out, as in `status`. `sent` and `received` count message rows (`kind='message'`) created in the window, where a message to n recipients counts once per recipient on both sides.
- **CONVERSATIONS.** Every conversation of the scope with at least one message row created in the window, most recent first: id, participants by session name, messages in the window (distinct `msg_id`), hops used and current cap, time of the last message, state.
- **NEEDS ATTENTION.** The current state, not limited to the window: the items `status` prints under NEEDS ATTENTION, OPEN VERDICTS and UNANSWERED, with the same rules, in that order. `standup` reuses the code of those sections instead of repeating it: the three sections of `status_text` become functions that return their lines, and both commands call them. `(none)` when all three are empty.
- **TOTALS.** In the window: messages (distinct `msg_id`, `kind='message'`), notices (distinct `msg_id`, `kind='notice'`), and replies with verdict `ok` and with verdict `blocking`.
- A window without any message prints the header, TEAM and NEEDS ATTENTION, then `nothing happened in this window`.
- Times print in local time, `HH:MM` within the last 24 hours and `YYYY-MM-DD HH:MM` otherwise.
- A bad SPEC exits 2: `--since takes 90m, 24h, 7d or 2026-09-25T09:00`.
- `standup` reads the database read-only, like `gate`.

## 7. The first roster

`anjir/roster.example.toml` in the repository holds four seats that the user described. After the merge, the orchestrator copies it to `~/.anjir/roster.toml` once, only if that path does not exist (`cp -n`, then a check that the file there is the one it copied). An existing file is never overwritten, because it holds the user's own edits and profile prompts; if it exists, the orchestrator reports that and leaves it. The user edits the file afterwards.

| Seat (session name) | Nickname | Position | Today's work |
|---|---|---|---|
| `arya` | Arya | Full Stack Developer | Atria (Codex): executes plans, writes code and tests |
| `luna` | Luna Maya | QA Engineer | Terra (Codex, Terra or Luna model): dry-run plan reviews, test checks |
| `fabian` | Fabian | Senior BA | Fable (Claude): spec and design reviews, requirements, handovers |
| `pm` | Om Pusing | Project Manager | Opus (Claude): orchestration, specs, plans, review rounds |

Each profile says in a few sentences who the seat is, what it does and does not do, and the team rules that matter to it (verdicts with `OK`/`blocking:`, dry runs for plan reviews, the author judges findings). The profile texts are part of the plan, not this spec.

Renaming the live sessions onto their seats (`terra` to `luna`, `atria` to `arya`, `claude-d755bdc4` to `fabian`, the orchestrator to `pm`) is a separate step after the merge. It changes the names the peers use today, so:
- it is announced to every live peer first;
- the old names are searched in `~/.claude/CLAUDE.md` (chezmoi source), `~/.codex/AGENTS.md`, the repository docs (for example `docs/atria-usage-notes.md`), `.remember/`, the runner scripts and the auto-memory, and each hit is updated or deliberately left as history;
- the step is not part of the unattended build: it waits for the user, who uses these names every day.

## 8. Failure scenarios

| Scenario | Behaviour |
|---|---|
| No `roster.toml` | Empty roster; every command as before. |
| Python older than 3.11 (`/usr/bin/python3`) | `tomllib` import fails inside the loader only: handled as an invalid roster. `gate`, `send` and the rest work as before. |
| Invalid TOML or a bad field | `roster`/`whoami` exit 2 with the error; `status`/`standup` show one warning line and plain names. |
| Seat name held by a dead session | Shown `dead`; a new session takes the name with `register --name` as today, and gets the profile. |
| Seat name held by a live session, second session tries to take it | Refused by the existing name rule (`name X is bound to a live session`). No profile is sent. |
| Profile delivery fails (session not reachable) | Binding stays; `profile_failed` event; stdout says so; `whoami` still works. |
| Seat without `profile` | Binding as today, no delivery, no event. |
| `whoami` in the user's own terminal | Exit 2 with the reason. |
| `standup` inside the Codex sandbox | Read-only database access, as `gate`. |
| Clock: a message created exactly at the window start | Included (`created_at >= start`). |

Security: the profile is prompt text delivered into a session. It comes only from a file in the user's own `~/.anjir`, and it is delivered only by an explicit binding command. Nothing a peer sends can change it.

## 9. Data model

No schema change. The roster is a file. New events: `profile_sent` and `profile_failed` (detail: `seat`, `session` as `<harness>:<native id>`, `error`).

## 10. Verification

Unit tests (`anjir/test_anjir.py`, with a roster file in the test's temporary directory):
- roster: missing file; valid file; `tomllib` unavailable (simulated `ImportError`): `status` shows the warning and plain names, `gate` unaffected; path with a relative `ANJIR_DB`; each validation error (missing required key, unknown key, wrong type, invalid seat name, TOML syntax error) with exit 2 from `roster` and one warning line from `status`;
- binding: `register --name` and `name` onto a seat with a profile deliver once and record `profile_sent`; a failed delivery records `profile_failed` and the binding stays; a seat without a profile and a non-seat name deliver nothing; `register` without `--name` delivers nothing; a new session that takes a seat whose dead holder had an open block is gated by that block, and the reviewer's `OK` to its `--verdict` revision clears it (inheritance, no `adopt`);
- `whoami`: Claude caller, Codex caller, caller without a seat, no environment;
- `roster` output: alive, dead, vacant seats;
- `status`: seat line with nickname and position, unchanged line for non-seats, output otherwise identical to before (the existing `status` tests keep passing unchanged);
- `standup`: window boundary (a message at the start is in, one before is out); SPEC parsing (each form, a bad one, a future date-time); TEAM counts for a message to two recipients; CONVERSATIONS order and counts; NEEDS ATTENTION identical to the `status` sections for the same database; TOTALS; the empty window; `--all-projects`.

Hands-on after the merge:
- S1: `anjir roster` and `anjir standup` on the live database, read by the user.
- S2: a scratch Claude session runs `anjir register --name <test seat>` and receives the profile; `anjir whoami` prints it.
- S3: a Codex session bound with `anjir name` receives the profile at its next turn.

## 11. Review log

- Revision 1: initial draft.
- Revision 2 (Terra, Fable):
  - Terra blocking: anjir never writes `roster.toml`; the first copy is made once with no overwrite (§3, §7).
  - Terra note: the roster path for a relative `ANJIR_DB` is made absolute (§3).
  - Fable N-1: `tomllib` needs Python 3.11 and anjir also runs on 3.9.6; lazy import, `ImportError` handled like an invalid roster (§3, §8, §10).
  - Fable N-2: Codex binding costs one turn; the profile header says not to reply (§4).
  - Fable N-3: taking a seat carries the session's own history (§4).
- Revision 3 (Terra):
  - Terra blocking: rev 2 said a new seat holder must adopt the old holder's blocks, which B2b cannot do: blocks are keyed by name, so the new holder inherits them and `adopt` is refused while the name is alive. §4 now says the seat inherits them, which is also the wanted behaviour; `adopt` stays for restarts under a new name. No code change.
  - Fable N-4: the rename step searches the old names everywhere and waits for the user (§7).
  - Fable N-5: ISO SPEC is local time; future times are refused (§6).
