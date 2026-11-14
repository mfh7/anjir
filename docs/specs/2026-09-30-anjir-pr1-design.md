# PR1 — `anjir refresh` (one-command pm session refresh) and the context.py mutmut carry-over

Status: proposed
Revision: 1.3 (PR1 code review round 1: M1, M2, m1, m2 per the pm design review)
Design note: `docs/intent/pr1.md` (user-approved 2026-09-30 22:46 WIB with the start signal for spec and plan
writing; it is the user review gate for this spec).
Intent: `docs/intent/px.md` "User words on pm session refresh and quota" (15:27-15:35 WIB).
Decisions: `docs/decisions.md` rows "The pm seat may clear its own session by relay" (2026-09-28), "pm refresh
thresholds lowered", "anjir refresh slice after PX2", "mutmut pilot result", "Review order with mutmut", "Spec and
plan writing uses superpowers", "Spec and plan review gaps closed in PR1", "New slice PS (spec and plan process)
before PR1", "Tabletop simulation of PR1 under the new process", "PR1 spec rev 1 BA (`blocking`) pm answers", and on
branch `ps` "PS spec OQ1 (routing fallbacks) answered by the pm" and "PS spec rev 1 BA ... pm answers". Where they
differ, the later row wins.
Roadmap: `docs/roadmap.md` row "PR1 — `anjir refresh`"; the row carries no §2.7 disposition besides the mutmut
carry-over, which is R10 here.
Process rules: PS spec `docs/specs/2026-09-30-anjir-ps-design.md` revision 1.2 (copy
`.devrun/pr1/facts/ps-spec-rev1.2.md`; §2.3(a)/(b), §2.12-§2.17 of `docs/process.md` once PS lands).
Method: superpowers `brainstorming` "After the Design", "Spec Self-Review", "Design for isolation and clarity",
"Working in existing codebases", with the anjir exceptions (path `docs/specs/`, headless, no user review gate, no
commit).
superpowers: version 6.4.2; pinned path `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`;
PM copy read by this seat `.devrun/pr1/facts/superpowers-6.4.2/` (PS rev 1.2 R2; F33).
Version class: minor (new CLI command; CHANGELOG policy as applied in row "PX2 release version 0.18.0"). The PM
selects the version at merge (`docs/process.md` §2.10); expected 0.19.0 after PS ships 0.18.1.
Fact record: `.devrun/pr1/facts/spec-author-facts.md` (F1-F24) and `.devrun/pr1/facts/spec-author-facts-r1.1.md`
(F25-F33); spike `.devrun/pr1/facts/spike-bg-jobs.txt`; baseline from the PM (fresh clone of `ps` at 9b85e6c):
`Ran 647 tests`, `OK`.

## 1. Outcome and invariants

A pm session whose context is full replaces itself with one command. `anjir refresh` refuses while background work
the session started is still running and lists that work; `--wait` waits for it instead and adds the waited jobs to
the handoff. When nothing is running it writes the handover note (wrap), offers the pm seat with the caller's current
model, and starts a detached relay that ends this session in its own tmux pane, starts the successor there, and
waits until the successor accepts. Only the pm seat may run it. The PX2 50% gate refusal points to the command. The
slice also closes the 43 mutmut survivors in `anjirlib/core/context.py`.

For whom: the PM seat, the only seat with a refresh rule (`docs/process.md` §2.11) and the only seat the self-relay
authority covers (`docs/decisions.md` row "The pm seat may clear its own session by relay"); and the user, who stops
asking the PM to refresh (intent 15:27-15:35).

Model boundary (§2.1): component `anjir refresh` and its relay; failure model: honest mistakes and timing (a
forgotten background job, a turn still running when `/exit` arrives, a successor that never accepts, a relay window
that fails to start), not a session that deliberately hides work. "Background work" is the work the harness tracks
as a background task in the session's transcript (user words "background yg aktif", F32); processes a foreground
command detaches on its own are outside the check (§4.8 A5). Source: intent 15:27-15:35, the spike, F17-F18, F25-F27.

Invariants:

1. I1 Nothing irreversible before the job check: `refresh` checks background jobs before it writes a handoff, an offer,
   or starts a relay; a refusal (exit 2, 3 or 4) changes no row, writes no event and runs no tmux command.
2. I2 Only the existing `handover accept` moves the seat (F11). `refresh` and the relay never write `sessions` or
   `handovers.state='accepted'`.
3. I3 Before `/exit` is sent, every failure leaves the calling session alive and holding its seat.
4. I4 Fail closed on the job check: an unreadable or missing transcript refuses the refresh (exit 2), never proceeds;
   the refusal names the manual path (wrap, handover, pm-relay by hand). There is no override flag (pm answer Q3).
5. I5 Existing commands keep their behavior; the only changed text is the PX2 gate refusal line (R9).
6. I6 `anjirlib/core/protocol.py`, `tests/support.py` (`MOVED_NAME_OWNERS`) and the frozen scanner inventories have
   zero diff; `python3 scripts/verify_frozen_items.py` prints `OK`.

## 2. Ownership and boundaries

PR1 owns: new `anjirlib/core/refresh.py`, new `tests/test_refresh.py`; in `anjir.py` one import line (F29), the two
new subparsers and their two arms only; `anjirlib/core/context.py` (refusal text, R9); `tests/test_context.py` (six
new methods and the changed assertion at `tests/test_context.py:203-204`, F3, F30); `docs/process.md` §2.11 final
clause (R9); `docs/reference.md` section "Seat handover" (R15, F31); the release records written by
`scripts/release.sh`, the PR1 roadmap row, the retro and the fact/mutmut/spike/live-acceptance records under
`.devrun/pr1/facts/`.

PR1 does not own: the `autoMode.allow` rule in `~/.claude/settings.json` (user-level, F16), the live roster, Codex seat
refresh, refresh for any seat other than `pm`, an HTTP/API operation for refresh, the PS process text other than
§2.11, and PX3 metrics.

No §2.9 ownership report applies: PR1 moves no public name. Placement follows existing patterns: a core module with
module-alias collaborators read at call time (as `handover.py`, F9), a facade CLI arm, and a detached helper subcommand
started by anjir itself and never by a model (as `watch`, F14).

## 3. Requirements

### 3.1 Command

- **R1** `anjir refresh [--title TITLE] [--file PATH] [--model MODEL] [--permission-mode MODE] [--wait [SECONDS]]`
  is a new subcommand (§4.1). Defaults: TITLE `refresh pm`; body from PATH, else standard input when it is not a
  terminal; MODEL the caller's current model (§4.1 "Model"); MODE `auto` with the same choices as
  `handover --permission-mode` (F1); `--wait` alone means 540 seconds, an explicit value must be an integer 1-540.
  Exit codes: 0 relay started; 2 input or precondition error; 3 refused for active background jobs; 4 the caller's
  seat is not `pm`. It is CLI-only: no API operation (F15 precedent; HTTP writes wait for FA, foundation AD3),
  because it drives the caller's own tmux pane from the caller's process environment. The caller runs it as a
  foreground Bash call with a Bash `timeout` of at least `(SECONDS + 60) * 1000` ms: a background run counts itself as
  an active job, and the Bash tool's foreground limit is 600 s, which bounds `--wait` at 540 s plus 60 s for wrap,
  offer and relay start.
- **R2** Preconditions, checked in this order before any write, each failing with `anjir: refresh: <reason>` on
  stderr, exit 2 (exit 4 for the seat check), and no row, event or tmux change (I1): caller registered
  (`sessions._caller_row`); caller harness `claude`; roster valid; caller name is a seat in the roster; that seat is
  `pm` (exit 4); the caller's session row has a messaging socket (`sessions.socket` non-empty; without it liveness
  is unknown, as `sessions._session_dead` treats it, and the relay's gone step could not tell the exit); `TMUX` and
  `TMUX_PANE` set; no open offer for `pm`; `--wait` value in range; `--file` readable; standard input readable and
  decodable; model known; title and body pass `handoffs._check_handoff` (F7); transcript readable for the job check
  (I4). The exact reasons, in this order, are in §4.1.

### 3.2 Background jobs

- **R3** `refresh.background_jobs(path, native_id, cwd)` reads the caller's transcript (`context.transcript_path`,
  F4) and returns every job this session started, in start order, each with id, kind (`bash`, `monitor`, `agent`),
  start timestamp, log path and end (`None` while active), by the rules of §4.2: start records from F17; ends from
  (a) a `<task-notification>` in an F18 carrier that contains `<status>`, (b) a successful TaskStop result (F25), or
  (c) a Monitor expiry notice in an F18 carrier (F27); sidechain records ignored; only records after the session
  boundary of §4.2 rule 1 (F20, S1).
- **R4** With at least one active job and no `--wait`, `refresh` exits 3 and prints the refusal block of §4.1 on
  stdout. With `--wait`, it re-reads the transcript every 2 seconds until no job is active, appends the waited-jobs
  section of §4.1 to the body, re-checks the body with `_check_handoff`, then continues with R5; at the deadline it
  exits 3 with the timed-out refusal block.

### 3.3 Wrap, offer, relay

- **R5** After the job check passes, `refresh` writes the handoff through `handoffs.write_handoff(conn, "claude",
  native_id, "pm", os.getcwd(), title, body)` (seat key `seat:pm`, F8), then offers the seat through
  `handover.handover_offer_data(conn, "pm", None, model, permission_mode, None, None, {"harness": "claude",
  "native_id": native_id})` (fileless offer on `handoff:<id>`, F9, F24), with `model` from §4.1 "Model". It starts no
  watcher (the sender exits).
- **R6** `refresh` starts the relay with one `subprocess.run` of `TMUX_BIN -S <socket> new-window -d -n pm-relay
  -e ANJIR_DB=<absolute db_path()> [-e CLAUDE_HOME=<value> when set] <sys.executable> <absolute anjir.py>
  refresh-relay --offer <id> --pane <TMUX_PANE> --tmux-socket <socket>` (timeout 5 s), where `<socket>` is the first
  comma field of `TMUX` (F13, F16). A non-zero exit, `OSError` or timeout cancels the new offer through
  `handover.handover_cancel(conn, "pm", env=env)` and exits 2; the handoff stays open. On success `refresh` prints the
  success block of §4.1 and exits 0, also when the `refresh_started` event of §4.1 could not be written; the relay,
  not `refresh`, waits for accept, because the calling session can only exit after the turn that runs `refresh`
  ends.
- **R7** `anjir refresh-relay --offer ID --pane PANE --tmux-socket SOCKET` (started only by R6) runs the steps of §4.3
  with their bounds: log a start line, check the offer and its sender, wait for the sender's turn to end (120 s), send
  `/exit`, wait for the sender to be gone (60 s), type the offer's launch command, wait for accept (300 s). It appends
  one line per step to `<dir of db_path()>/relay-<offer id>.log`, records event `refresh_relay` per step, exits 0 only
  when the offer is accepted, and otherwise exits 1 with the offer left as it is. The log write and the
  `refresh_relay` event are best effort: a failure of either never stops the relay. Just before `/exit` the relay reads
  the offer state again and does not send `/exit` unless the offer is still `open`.

### 3.4 Placement

- **R8** All refresh logic lives in `anjirlib/core/refresh.py`: stdlib plus module aliases `adapters_module`, `db`,
  `handoffs`, `handover`, `roster`, `sessions`, `context`, and `from anjirlib.core.errors import AnjirError`,
  collaborators read at call time; it never imports the facade or `anjirlib.api`; no existing module except
  `anjir.py` imports it. `anjir.py` gains only the line `import anjirlib.core.refresh as refresh  # noqa: E402,F401
  PR1: anjir refresh` next to the context import (F29), the `refresh` and `refresh-relay` subparsers, and their arms,
  which call `refresh.refresh_main` and `refresh.relay_main`. Invariant I6 holds.

### 3.5 Gate and process text

- **R9** The PX2 refusal line (F3) becomes `anjir gate: pm context {p}%: commits, pushes, and rebases are refused
  until the pm seat is handed over; run anjir refresh`; only the tail after `rebases are refused ` changes, so the
  PX2 threshold, formula and fail-open behavior stay. The assertion at `tests/test_context.py:203-204` changes to the
  new text and keeps `run anjir refresh` inside one string literal. In `docs/process.md:64` only the clause after the
  last semicolon (F30) is replaced, by: "the PM refreshes with `anjir refresh`, run in the foreground; it refuses while
  a background job the session started is active, and `--wait` waits for the jobs and adds them to the handoff."

### 3.6 Mutation evidence and tests

- **R10** The 43 mutmut survivors of `anjirlib/core/context.py` (row "mutmut pilot result") are closed: the developer
  runs mutmut per PS §2.3(a) with `paths_to_mutate = anjirlib/core/context.py`, `tests_dir = tests/test_context.py`;
  every survivor is killed or justified as an equivalent mutant with its mutmut id and reason, and the code-review
  seat judges each justification. The three groups the row names as real test gaps (the `_usage_record` filter, the
  gate percentage formula and the `pm_refresh_gate` harness condition, `measure_context`) are expected to be killed;
  a justification in those groups must show the mutant cannot change any output. The result is stored in
  `.devrun/pr1/facts/mutmut-context.txt`. Kills go into six new methods of `tests/test_context.py` (§4.5); the list
  of 43 is recomputed by the developer's run, because it is not stored in the repository (F6).
- **R11** `anjirlib/core/refresh.py` gets mutmut evidence with `tests_dir = tests/test_refresh.py`, stored in
  `.devrun/pr1/facts/mutmut-refresh.txt`; survivors inside the tmux and subprocess steps (`_tmux`, `_start_relay`,
  the send-keys calls in `relay_main`) are covered by the plan's manual mutation table (PS §2.3(b)) at minimum: skip
  the job check; treat a per-event notification as an end; drop the TaskStop end rule; drop the Monitor-expiry end
  rule; drop the session boundary; allow a non-`pm` seat; send `/exit` before the idle wait; omit `-e ANJIR_DB`; exit
  0 on accept timeout; skip the offer cancel on relay start failure.
- **R12** `tests/test_refresh.py` covers cases C1-C12 of §4.6, one test method each (variants as `subTest`),
  in-process with a temporary database and a temporary `CLAUDE_HOME` transcript, with `run`, `sleep` and `clock`
  injected (no real tmux, no real Claude). PR1 adds 18 test methods: 12 in `tests/test_refresh.py`, 6 in
  `tests/test_context.py`. Expected suite: the baseline at development start plus 18; `Ran 665 tests` on the 647
  baseline, `Ran 688 tests` after rebasing on a master that contains PS's 670 (PS rev 1.2 R18).

### 3.7 Spike, live acceptance, release, reference

- **R13** Before development the PM runs spike S1 (§4.7) and records it in `.devrun/pr1/facts/spike-exit-clear.md`;
  its result fixes §4.2 rule 1. At the slice end the user and the PM run the live acceptance of §4.7 (items L1-L6,
  tabletop item 12) on the real PM pane and record each result, with command output or relay log excerpt, in
  `.devrun/pr1/facts/live-acceptance.md`; the retro repeats S1 and L4.
- **R14** PR1 releases through `sh scripts/release.sh <version> PR1` with a CHANGELOG entry under `## [Unreleased]`
  written first; the PR1 roadmap row gets dates, branch, commits, PR and version; the retro and roadmap docs are the
  last commit in the slice PR.
- **R15** `docs/reference.md` section "Seat handover" (F31) gains one paragraph and one command block for
  `anjir refresh`: pm seat only, run in the foreground, `--wait` bound 540 s, exit codes 0/2/3/4, the relay log path,
  and the manual path (wrap, handover, pm-relay by hand).

## 4. Design

### 4.1 `anjir refresh` (facade arm and `refresh.refresh_main`)

Signature: `refresh_main(conn, env, *, title, file, model, permission_mode, wait, entry, stdin, run=subprocess.run,
sleep=time.sleep, clock=time.monotonic) -> (rc, lines)`. The arm connects writable (the handover arm's writable check,
`anjir.py:1177-1186`, is reused: a read-only database is exit 2), passes `os.environ`, `sys.stdin`, and
`entry=os.path.abspath(__file__)`, prints `lines` on stdout and returns `rc`. Precondition failures raise
`AnjirError(reason, 2)` (`AnjirError(reason, 4)` for the seat check); the facade's handler prints `anjir: <reason>`.

Precondition reasons (R2, in check order):

```text
refresh: this session is not registered; run anjir register
refresh: only Claude Code sessions can refresh; use anjir wrap and anjir handover
refresh: roster invalid: <error>
refresh: session <name> holds no seat
refresh: only the pm seat can refresh (this session holds seat <seat>); use anjir wrap and anjir handover   (exit 4)
refresh: session <name> has no messaging socket; liveness unknown; nothing was sent; use anjir wrap and anjir handover
refresh: not inside tmux; use anjir wrap and anjir handover
refresh: seat pm already has an open offer (anjir handover cancel --seat pm)
refresh: --wait must be 1-540 seconds
refresh: <path> cannot be read
refresh: standard input cannot be read
refresh: current model unknown; pass --model
wrap: title must be ... / wrap: body must be ...        (unchanged _check_handoff messages)
refresh: cannot check background jobs: <reason>; manual path: anjir wrap, anjir handover --seat pm, then pm-relay by hand
```

Model: `--model` when given; else `adapters_module.Claude.current_model(me)` (the model of the last assistant record,
F28); else the session row's `last_model`; neither gives a value: exit 2 `current model unknown`. This is the order
`handover accept` already uses to read a model (`anjirlib/core/handover.py:402`). The transcript comes first because
`last_model` is written only at register and accept (F28), so after an in-session model switch the row is stale; the
row is the fallback the pm answer Q2 names.

Body source: `--file PATH` read as UTF-8; without it, `stdin.read()` when `stdin.isatty()` is false, else empty
(empty fails `_check_handoff`). `--file` wins when both exist. Standard input that cannot be read (`OSError`) or
cannot be decoded as UTF-8 exits 2 with `refresh: standard input cannot be read`, before any write (I1).

Refusal block (exit 3, stdout), one job line per active job in start order, then the manual-path line:

```text
refresh: refused: <n> background job(s) still running; wait for them or rerun with --wait
job <id> kind=<bash|monitor|agent> started=<record timestamp> log=<path>
refresh: if a listed job has already ended, use the manual path: anjir wrap, anjir handover --seat pm, then pm-relay by hand
```

After `--wait` times out the first line is `refresh: refused: <n> background job(s) still running after --wait
<seconds> s`.

Waited-jobs section (R4), appended to the body after one empty line when at least one job was active at the first
check, one line per such job in start order:

```text
Background jobs waited for by anjir refresh --wait:
- job <id> kind=<kind> end=<status value|stopped|expired> log=<path>
```

`end` is the `<status>` text for a notification end, `stopped` for a TaskStop end, `expired` for a Monitor expiry. A
body that then fails `_check_handoff` (over 8000 characters) exits 2 with the unchanged message and writes nothing.

Success block (exit 0):

```text
handoff <hid> saved for seat pm
offer <oid> for seat pm: open until accepted (model <model>)
relay started in tmux window pm-relay; log: <relay log path>
end this turn now: the relay exits this session when the turn ends and starts the successor in this pane
if the log has no start line within 10 s, the relay did not run: anjir handover cancel --seat pm
```

Relay start failure (exit 2, stderr): `anjir: refresh: relay window did not start (<reason>); offer <oid> cancelled;
handoff <hid> stays open`.

Event: `refresh_started` (seat, handoff, offer, model), written best effort (`db._try_event`: a failed write does
not change the exit code or the success block) after the relay window started. A refusal (exit 2, 3 or 4) writes no
event, so I1 holds for every table.

### 4.2 Background job detection (`refresh.background_jobs`)

Returns `(jobs, None)` or `(None, reason)` with reason `transcript not found` or `transcript unreadable` (same
mapping as `context._usage_record`, F4). The file is read as UTF-8 with `errors="replace"` (as
`adapters._scan_back`, `anjirlib/core/adapters.py:30`), so a non-UTF-8 byte never makes it unreadable. Empty lines
are skipped; a non-empty line that is not valid JSON makes the result `transcript unreadable`, except a last line
without a trailing newline (a record the harness is still writing), which is skipped; valid JSON that is not an object
is skipped. Each job is `{id, kind, started, log, end}`; active means `end is None`.

1. Boundary: the index of the last record with `type == "attachment"`, `attachment.hookEvent == "SessionStart"` and
   `attachment.hookName` in the boundary set. Only later records count. No such record: all records count. The set is
   `{"SessionStart:startup", "SessionStart:resume"}` when spike S1 shows interactive `/exit` kills run_in_background
   jobs, and `{"SessionStart:startup"}` when S1 shows they survive (then a job from before a resume stays listed until
   its end record appears, and the manual path of I4 is the way out). `SessionStart:compact` never moves the boundary
   (jobs survive compaction).
2. Records with `isSidechain is True` are skipped.
3. Starts, from `toolUseResult` (a dict) on a `type == "user"` record:
   - `backgroundTaskId` (string): kind `bash`; log from the first tool_result text in `message.content` matching
     `Output is being written to: (\S+?)\.?(\s|$)`.
   - `taskId` (string) with key `timeoutMs`: kind `monitor`.
   - `isAsync is True`, `status == "async_launched"`, `agentId` (string): kind `agent`; log `outputFile`.
   A job without a log from its start record gets the derived path
   `/private/tmp/claude-<os.getuid()>/<context._encode_cwd(cwd)>/<native_id>/tasks/<id>.output` (F19), with `cwd`
   the caller's recorded `sessions.cwd`.
4. Ends, the first one seen per id:
   - Notification end: a `<task-notification>` block inside either carrier of F18 — the `content` string of a `type ==
     "queue-operation"` record (any `operation`, F27), or the `attachment.prompt` string of an `attachment.type ==
     "queued_command"` record — that contains `<task-id>ID</task-id>` and a `<status>…</status>` element; end = the
     status text.
   - Expiry end: a block in the same carriers with `<task-id>ID</task-id>`, no `<status>`, and an `<event>` element
     whose text starts with `[Monitor expired` (F27); end = `expired`.
   - TaskStop end: a `type == "user"` record whose `toolUseResult` is a dict with string `task_id`, key `task_type`,
     and a string `message` that starts with `Successfully stopped task` (F25, F26); end = `stopped`.
   A block without `<status>` whose `<event>` does not start with `[Monitor expired` (Monitor per-event notice) is not
   an end. Text anywhere else (tool result text, assistant text, user message text) is never an end or a start.
5. An end for an id with no start is ignored; jobs are returned in start order.

### 4.3 Relay (`anjir refresh-relay`, `refresh.relay_main`)

Signature: `relay_main(conn, offer_id, pane, socket, *, adapters=None, run=subprocess.run, sleep=time.sleep,
clock=time.monotonic, log_path=None) -> int`. Poll interval 1 s. `tmux` calls are `TMUX_BIN -S <socket> send-keys -t
<pane> -l <text>` followed by a separate `send-keys -t <pane> Enter` (text and Enter apart, as in the decided relay).
`sender` is `sessions.session_by_native(conn, offer["from_harness"], offer["from_native"])`.

| Step | Action | Success | Failure (log line, event result, exit 1) |
| --- | --- | --- | --- |
| start | write the first log line `relay for offer <id> on pane <pane>` | always | — |
| offer | read the offer row and `sender` | state `open` and `sender` not `None` | `offer <id> is <state>; nothing to do` / `sender session of offer <id> not found; /exit not sent; offer <id> left open` |
| idle | poll `adapters["claude"].is_mid_turn(sender)` (F12); after it ends, read the offer state again | `False` within 120 s and the offer is still `open` | `sender still busy after 120 s; /exit not sent; offer <id> left open` / `offer <id> is <state>; /exit not sent` (`<state>` is `missing` when the row is gone) |
| exit | send `/exit`, Enter | both calls exit 0 | `send-keys failed (<rc>); offer <id> left open` |
| gone | poll `adapters["claude"].is_alive(sender)` | `False` within 60 s, then sleep 2 s | `sender still alive 60 s after /exit; successor not started; offer <id> left open; if the session exits later, type in pane <pane>: <launch>` |
| launch | send `handover._offer_launch(oid, "pm", file, model, permission_mode, False)`, Enter | both calls exit 0 | `send-keys failed (<rc>); offer <id> left open` |
| accept | poll the offer state | `accepted`: log `handover accepted by <accepted_by>`, exit 0 | `cancelled`: `offer <id> cancelled`; still `open` after 300 s: `not accepted after 300 s; offer <id> left open` |

Every log line is `<UTC ISO 8601> <step> <text>`; the event is `refresh_relay` with offer, step and result. Both
are best effort: a failed log write (`OSError`) or a failed event write is ignored and the relay continues, so a full
disk or a read-only database never stops the relay between `/exit` and the launch. The gone
failure covers a `/exit` that was queued because a new turn started after the idle check: the session may still exit
later with no successor, so the log line carries the launch command, and the existing `handover_checks` sender-dead
and timeout notices (`anjirlib/core/handover.py:291-305`) remain the recovery path for the open offer. After the gone
step the old session is ended; later failures leave the offer open with the same recovery path.

### 4.4 Gate and process text

R9 edits only the string at `anjirlib/core/context.py:143-144`, the assertion at `tests/test_context.py:203-204` and
the final clause of `docs/process.md:64`; no logic changes.

### 4.5 context.py survivor tests (R10)

Six new methods, named exactly:

- `TestContext.test_encode_cwd_and_transcript_path_are_exact` (`_encode_cwd`, `default_home`, `transcript_path`)
- `TestContext.test_usage_record_skips_each_non_usage_record` (every filter condition in `_usage_record`, alone)
- `TestContext.test_token_count_rejects_bool_non_int_and_negative` (`_token_count` boundaries 0 and -1)
- `TestContext.test_measure_context_reasons_and_home_override` (every unavailable reason string, `home` override)
- `TestContext.test_context_line_floor_percentage_and_text` (`100 * used // window` at exact and off-by-one values)
- `TestPmRefreshGate.test_gate_harness_threshold_and_refusal_text` (harness `claude` condition, 49/50/100 boundaries,
  the R9 line)

A survivor that one of these cannot kill without a seventh method is killed by extending the nearest of the six; the
count stays 6.

### 4.6 `tests/test_refresh.py` cases (R12)

- C1 starts of all three kinds with no end: three active jobs with kind, start timestamp and log (bash from the
  tool_result text, agent from `outputFile`, monitor derived).
- C2 ends: a `<status>` notice in a `queue-operation` record ends one job and one in a `queued_command` attachment
  ends another (end = status text); a TaskStop result ends a bash and a monitor job (end `stopped`); a Monitor expiry
  notice ends a monitor job (end `expired`); a Monitor per-event block without `<status>` ends nothing; a TaskStop-shaped
  result whose `message` does not start with `Successfully stopped task` ends nothing.
- C3 a job started before a `SessionStart:startup` attachment is ignored; a job before a `SessionStart:resume`
  attachment follows the S1 boundary set of §4.2 rule 1; a `SessionStart:compact` attachment keeps an earlier job
  active.
- C4 a sidechain start and a sidechain TaskStop are ignored; a `<task-notification>` text inside a tool_result ends
  nothing; an end for an unknown id is ignored; a partial last line without a newline is skipped; a non-UTF-8 byte in
  a line does not make the transcript unreadable; an invalid line followed by a newline gives `transcript unreadable`.
- C5 CLI refusal: one active job, exit 3, the refusal block including the manual-path line, and no handoff row, no
  offer row, no event, no `run` call.
- C6 `--wait`: the injected `sleep` appends an end record, the refresh continues to exit 0 and the handoff body ends
  with the waited-jobs section; a second run whose job never ends exits 3 with the timed-out line after the injected
  clock passes the deadline.
- C7 success: exit 0 (also, as a subTest, when the `refresh_started` event write fails), the success block, an open
  `seat:pm` handoff with the body, an open offer whose model is the
  caller's transcript model (and, as subTests, the `--model` value when given and the row's `last_model` when the
  transcript has none) and permission mode `auto`, and exactly one `run` call whose argv contains `new-window`, `-d`,
  `-n`, `pm-relay`, `-e`, `ANJIR_DB=<db path>`, `refresh-relay`, `--offer <oid>`, `--pane`, `--tmux-socket`, and
  `-e CLAUDE_HOME=<value>` exactly when `CLAUDE_HOME` is set.
- C8 each R2 precondition failure exits with its code and §4.1 reason and leaves no handoff, offer, event or `run`
  call: unregistered, Codex caller, invalid roster, no seat, non-`pm` seat (exit 4), pm session row with an empty
  `socket` (exit 2, the no-messaging-socket reason), no `TMUX`, open offer, bad
  `--wait` (0 and 541), unreadable `--file`, standard input that cannot be read (`OSError`) or decoded (exit 2,
  nothing written), unknown model, empty body, missing transcript (reason with the manual path).
- C9 relay start failure: `run` returning rc 1, raising `OSError`, and raising `subprocess.TimeoutExpired` each give
  exit 2, the offer `cancelled`, the handoff `open`.
- C10 relay happy path: start line, idle, `/exit` + Enter, gone, launch text + Enter, accepted: exit 0, the four
  send-keys calls in order, one log line per step, `refresh_relay` events; a non-open offer and a missing sender row
  each exit 1 with no send-keys call; a log path that cannot be written and a failing event write do not stop the
  relay (still exit 0 with the four send-keys calls).
- C11 relay stops before or at `/exit` and at gone: sender mid-turn past 120 s exits 1 with no send-keys call;
  the offer turned non-open or deleted during the idle wait exits 1 with the `offer <id> is <state>; /exit not sent`
  line and no send-keys call; a failing send-keys exits 1; sender still alive 60 s after `/exit` exits 1 with no
  launch call and the launch command in the log; the offer stays open in each case except the offer turned non-open
  or deleted.
- C12 relay accept timeout exits 1 with the offer open; a cancelled offer during the accept wait exits 1.

### 4.7 Spike and live acceptance (R13)

- S1 (before development, PM, test session in tmux): start `sleep 600` as a run_in_background job, then `/exit`;
  record `pgrep -f "sleep 600"`. Repeat with `/clear` instead of `/exit`. The `/exit` result fixes §4.2 rule 1; the
  `/clear` result is recorded for §4.8 A6.
- L1 In the PM pane with one run_in_background job running, `anjir refresh` exits 3 and lists the job and its log.
- L2 `anjir refresh --wait 120` (Bash timeout 180000) with a job that ends within 120 s continues, exits 0, and the
  handoff shows the waited-jobs section.
- L3 A real refresh: the relay log shows every step and `handover accepted`; `anjir status` shows the seat on the new
  native id in the same pane with the caller's model; `anjir context` in the new session reports the same context
  window as before; the new session received the handoff.
- L4 In the PM pane, a Monitor stopped with TaskStop and a Monitor that expired no longer appear in the refusal list.
- L5 The auto-mode classifier allows the `anjir refresh` Bash call from the PM session (no denial in the transcript).
- L6 `git commit` in the PM session shows the R9 line, either with the PM at 50% or more, or with `CLAUDE_HOME`
  pointing at a fixture home whose transcript for the PM's native id has a usage record at 50% or more.

### 4.8 Assumptions (not verified in this seat)

- A1 Claude Code removes its messaging socket when the session exits, so `Claude.is_alive` turns false (the gone step).
  L3 verifies it; if it does not, the gone step times out safely (I3 no longer applies after `/exit`, the offer stays
  open, and handover checks notify).
- A2 A resumed session's hook attachment is named `SessionStart:resume`. A wrong name only keeps pre-resume jobs
  listed (a false refusal with the manual path, never a false pass); L1-L3 run on fresh sessions.
- A3 A background Agent resumed with SendMessage after an end writes no new start record, so it is not detected.
  Accepted gap under the honest-mistake model; §2.11 still makes the PM wait for jobs it started.
- A4 `-e` on `tmux new-window` is supported by the host tmux (3.0 or later). C7 checks the argv; L3 checks the host.
- A5 Processes a foreground Bash call detaches itself (`nohup … &`, `setsid`, a tmux window it opens) and background
  tool kinds not probed in F17 (for example agent-team members) are not detected. Accepted gap: the user's words name
  active background work (F32), which the harness records as background tasks; a detached process has no record to
  read and cannot be found by process tree after it is re-parented. §2.11 still binds the PM.
- A6 `/clear` starts a new transcript under a new native id (`anjirlib/core/sessions.py:49`); jobs started before it
  are not read. If S1 shows they survive `/clear`, this is an accepted false-pass gap recorded in the retro: `/clear`
  is itself the manual refresh the command replaces, so a `/clear` followed by `anjir refresh` in one pm session is
  not a planned flow.
- A7 The PM pane runs Claude Code under a shell that stays after `/exit` (tmux's default pane command), so the launch
  text reaches a shell prompt. L3 verifies it; if the pane closes, send-keys fails and the launch step exits 1 with the
  offer open.
- A8 A TaskStop that fails writes a result whose `message` does not start with `Successfully stopped task` (not
  probed); if it did, a failed stop would count as an end. The prefix check limits this to the success text seen in
  F25-F26.
- A9 `claude --model <model id from the transcript>` starts the same model with the same context window. L3 checks
  the window; a different window only changes the gate percentage, not the handover.

## 5. Acceptance criteria

- **AC1** (R1) `env -i HOME="$HOME" PATH="$PATH" python3 anjir.py refresh --help < /dev/null` exits 0 and lists
  `--title`, `--file`, `--model`, `--permission-mode`, `--wait`; reading `anjir.py` and `refresh.py` shows the
  defaults, the 1-540 range and the exit codes of R1.
- **AC2** (R1, R2, R3, R4, R5, R6, R7) `env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t
  tests -p 'test_refresh.py' < /dev/null` prints `Ran 12 tests` and `OK`.
- **AC3** (R2) Reading `anjirlib/core/refresh.py` shows every precondition reason of §4.1 in the R2 order, all before
  the first `write_handoff` call, the seat check raising exit 4, and the no-messaging-socket check (exit 2) right
  after the seat check; C8 passes, including its empty-`socket`, unreadable-standard-input and
  undecodable-standard-input subTests.
- **AC4** (R3) Reading `anjirlib/core/refresh.py` `background_jobs` shows rules 1-5 of §4.2, including the three end
  forms and `errors="replace"`; C1-C4 pass.
- **AC5** (R4) C5 and C6 pass (AC2 run).
- **AC6** (R5, R6) C7 and C9 pass (AC2 run); reading `refresh.py` shows no `start_watcher` call.
- **AC7** (R7) C10-C12 pass (AC2 run); reading `relay_main` shows the steps, bounds and log texts of §4.3,
  the offer re-read before `/exit` and the best effort log and event writes.
- **AC8** (R8) `git grep -n "anjirlib.core.refresh\|core import refresh" -- anjirlib anjir.py
  ':!anjirlib/core/refresh.py'` lists exactly one line, in `anjir.py`; reading `refresh.py` imports shows only
  stdlib, the seven module aliases and `AnjirError`; `git diff --stat master...HEAD -- anjirlib/core/protocol.py
  tests/support.py` prints nothing; `python3 scripts/verify_frozen_items.py` prints `OK`.
- **AC9** (R9) `git grep -n "run anjir refresh" -- anjirlib/core/context.py tests/test_context.py` lists the refusal
  line and the test assertion; `git grep -n "anjir refresh" -- docs/process.md` shows §2.11 line 64 ending with the R9
  clause and no longer containing `is the PM's only refresh trigger`; `git grep -n "refused until wrap and handover"
  -- anjirlib tests` prints nothing.
- **AC10** (R10) `.devrun/pr1/facts/mutmut-context.txt` shows the mutmut 3.8.0 run on `anjirlib/core/context.py` with
  0 survivors, or each survivor justified with id and reason; the code-review seat accepts every justification; `env
  -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests -p 'test_context.py' < /dev/null` exits
  0, and reading `tests/test_context.py` shows the six method names of §4.5.
- **AC11** (R11) `.devrun/pr1/facts/mutmut-refresh.txt` shows the run on `anjirlib/core/refresh.py` with every
  survivor killed or mapped to a manual-mutation row; the plan's manual mutation table lists the ten mutations of
  R11, each failing its named test.
- **AC12** (R12) With PS merged, `sh scripts/gate.sh pr1 SCRATCH HEAD 688` on the final PR1 commit prints `suite: pass
  (Ran 688)`, `frozen: pass` and `RESULT: pass`; if the development base differs from 670, the expected count is that
  base plus 18, recorded in the gate report.
- **AC13** (R13) `.devrun/pr1/facts/spike-exit-clear.md` records S1 (`/exit` and `/clear`, `pgrep` output) and is
  dated before the first development commit; the boundary set in `refresh.py` matches the S1 `/exit` result;
  `.devrun/pr1/facts/live-acceptance.md` has L1-L6, each with result and evidence; the retro repeats S1.
- **AC14** (R14) After `sh scripts/release.sh <version> PR1`: `grep -n '^version' pyproject.toml` shows the version,
  `CHANGELOG.md` top heading is `## [<version>] - <date>`, and the PR1 roadmap row ends in that version.
- **AC15** (R15) `grep -n "anjir refresh" docs/reference.md` prints lines between the "## Seat handover" and
  "## Local API" headings; reading that paragraph shows pm-only, foreground, 540 s, exit codes 0/2/3/4, the relay log
  path and the manual path.

## 6. Open questions

None for the user. Every design choice above is decided with its reason; disputes on this spec are settled by the
pm's design review under the user's 22:46 and 22:48 entries in `docs/intent/px.md`, and the pm answers Q1-Q3 are
recorded in `docs/decisions.md` row "PR1 spec rev 1 BA (`blocking`) pm answers". Two refinements of those answers are
marked for the pm's next review, not for the user: the model is read from the transcript before the session row
(§4.1 "Model", reason there), and the manual path is also printed in the exit 3 block (Q3 names only the wrong or
unreadable check; a stale job listed in the exit 3 block is the wrong-check case).

## 7. Self-review and traceability (revision 1.1)

- Placeholders: none; every argument, default, exit code, output line, bound and test name is fixed in §4. The one
  conditional (§4.2 rule 1 boundary set) is fixed by S1 before development, with both outcomes spelled out and AC13
  checking the match.
- Consistency: pm-only appears in §1, R1 (exit 4), R2, R5-R6 (`pm` literal, window `pm-relay`), §4.1, C8, R15, AC3,
  AC15. Model source is the same in R1, R5, §4.1, C7, C8 and A9. The `--wait` bound 540 appears in R1, R2, §4.1, C8,
  R15 and AC1. End forms are the same in R3, §4.2 rule 4, C2, R11 and AC4. R6 says the relay, not `refresh`, waits
  for accept; the design note's "waits until the new session accepts" is met by the relay (§4.3). Test counts 12 + 6
  = 18 match R12, §4.5, §4.6 and AC12 (647 + 18 = 665; 670 + 18 = 688). The R11 list has ten mutations, as AC11.
- Scope: one plan; Codex refresh, non-pm seats, API operation, metrics and the user-level `autoMode.allow` rule stay
  outside. S1 is a PM spike, not a development task.
- Ambiguity: job start and end are field-level rules (§4.2); a Monitor per-event notice versus an expiry notice is
  decided by the `<event>` prefix (F27); a TaskStop result versus other tool results by `task_id`, `task_type` and the
  `message` prefix (F25).
- Traceability by hand: R1 AC1, AC2; R2 AC2, AC3; R3 AC2, AC4; R4 AC2, AC5; R5 AC2, AC6; R6 AC2, AC6; R7 AC2, AC7;
  R8 AC8; R9 AC9; R10 AC10; R11 AC11; R12 AC12; R13 AC13; R14 AC14; R15 AC15. Every R has at least one AC, and every
  criterion names only R1-R15. The script check (`python3 scripts/traceability.py
  docs/specs/2026-09-30-anjir-pr1-design.md`) is not run in this seat (no `python3`); the PM runs it once PS ships
  the script.

## Change log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1.1 | BA 1 (blocking) TaskStop-stopped jobs and Monitor expiry not treated as ends: applied per pm Q3; TaskStop end narrowed by the `Successfully stopped task` prefix; re-probed Bash, Monitor and Agent TaskStop and a Monitor expiry | §1; R3; R4; R11; §4.1 waited-jobs `end`; §4.2 rule 4; C2; C4; L4; A8; AC4; AC11 | F25 (own probes, lines 205, 210, 212-223), F26 (BA records re-grepped), F27 (probe `b798oazg0`, carriers include `remove`); row "PR1 spec rev 1 BA pm answers" Q3 |
| 1.1 | BA 2 (blocking) refresh open to every seat: applied per pm Q1 (pm-only, exit 4) | §1; §2; R1; R2; R5; R6; §4.1; §4.3 launch; C8; R11; R15; AC3 | `docs/decisions.md:15` (relay only for the pm's own pane); row "PR1 spec rev 1 BA pm answers" Q1; `docs/intent/pr1.md:5` |
| 1.1 | BA 3 PS count stale: applied (670, 688, PS rev 1.2) | Header; R12; AC12; §7 | `.devrun/pr1/facts/ps-spec-rev1.2.md:221` (R18 `Ran 670 tests`) |
| 1.1 | BA 4 undetected job kinds: applied as accepted gaps with reasons; S1 adds the `/clear` probe | §1 model boundary; §4.7 S1; A5; A6 | F32 (user words "background yg aktif", pm wording "child processes"); `anjirlib/core/sessions.py:49` |
| 1.1 | BA 5 fail-closed with no recovery: applied per pm Q3 (`errors="replace"`, manual path in the unreadable reason and the exit 3 block; no override flag) | I4; §4.1; §4.2; C4; C5; C8; R15 | `anjirlib/core/adapters.py:30`; row "PR1 spec rev 1 BA pm answers" Q3 |
| 1.1 | BA 6 `--wait` versus §2.11 "records its result": applied (waited jobs with end and log appended to the handoff body; §2.11 clause says so) | §1; R4; R9; §4.1 waited-jobs section; C6; L2 | `docs/process.md:64` |
| 1.1 | BA 7 `--wait` edge cases: applied (foreground rule, Bash timeout rule, cap 540 with reason) | R1; R2; R9; §4.1; C8; L2; R15 | Bash tool schema in this seat: foreground `timeout` max 600000 ms, default 120000 ms |
| 1.1 | BA 8 default model `opus`: applied per pm Q2 (caller's current model; `--model` overrides); transcript read before the row, marked in §6 | R1; R2; R5; §4.1 "Model"; C7; C8; L3; A9; §6 | F28 (`last_model` written only at register/accept; accept reads transcript first, `handover.py:402`); `docs/decisions.md:139` (pm may run Sonnet) |
| 1.1 | BA 9 relay edge cases: applied (sender `None` failure, launch command in gone-timeout log, start line and 10 s hint, pane-shell assumption) | R7; §4.1 success block; §4.3; A7 | `anjirlib/core/sessions.py:39-41` (`session_by_native` may return `None`) |
| 1.1 | BA 10 untested §4.3 rows: applied (folded into C9-C12, count stays 12) | C7; C9; C10; C11 | §4.3 table rows |
| 1.1 | BA 11 R10 stricter than its row: applied (equivalent-mutant justification allowed, judged by code review; stricter proof asked for the three named groups) | R10; AC10 | `docs/decisions.md:133` "kill or justify each"; F6 |
| 1.1 | BA 12 R9 wording and vacuous grep: applied | R9; §4.4; AC9 | F30 (`docs/process.md:64` clause after the semicolon; `tests/test_context.py:203-204` split literal) |
| 1.1 | BA 13 AC8 grep hits `refresh.py`; import line missing: applied | §2; R8; AC8 | F29 (`anjir.py:52-53` import pattern) |
| 1.1 | BA 14 L6 not runnable on demand; L4 without consequence: applied (L6 fixture home; the `/exit` question moved to pre-development spike S1 that fixes rule 1; new L4 checks the new end forms live) | R13; §4.2 rule 1; C3; §4.7; AC13 | `docs/intent/pr1.md:9` (open unknown for a pm spike); `anjirlib/core/context.py` `default_home` honors `CLAUDE_HOME` (F4) |
| 1.1 | BA 15 superpowers record and §6 wording: applied | Header; §6 | F33; `docs/intent/px.md:289` and `:293` (22:46, 22:48) |
| 1.1 | BA 16 `docs/reference.md` not in scope: applied (new R15, AC15) | §2; R15; AC15; §7 | F31 |
| 1.2 | Opus plan review M2 (spec gap: a pm session row without a messaging socket reads as dead at once, so the relay's gone step passes while the old session may still be exiting): applied per the pm answer as an R2 precondition after the seat check, exit 2, reason in §4.1, C8 subTest (count stays 12), AC3 | Header; R2; §4.1 precondition reasons; C8; AC3 | `docs/decisions.md` row "PR1 plan rev 2 spec gap (Opus plan review M2) pm answer"; `.devrun/pr1/facts/pr-1.md` M2; `anjirlib/core/adapters.py:133-134`; `anjirlib/core/sessions.py:93-94` |
| 1.3 | Code review round 1 M1 (spec gap): the relay re-reads the offer after the idle wait and before `/exit`; a state other than `open` or a missing row fails the idle step with `offer <id> is <state>; /exit not sent` | Header; R7; §4.3 idle row; C11; AC7 | `docs/decisions.md` row "PR1 code review round 1" M1 (alternative a); `.devrun/pr1/facts/cr-1.md` M1; commit d53a9ea (`relay_main`) |
| 1.3 | Code review round 1 M2 (spec gap): a failed log write or a failed `refresh_relay` event does not stop the relay (best effort) | R7; §4.3 log paragraph; C10; AC7 | row "PR1 code review round 1" M2 (alternative a); `.devrun/pr1/facts/cr-1.md` M2; commit d53a9ea (`note`, `db._try_event`) |
| 1.3 | Code review round 1 m1: standard input that cannot be decoded exits 2 with `refresh: standard input cannot be read`, nothing written | R2; §4.1 reasons and body source; C8; AC3 | row "PR1 code review round 1" m1; `.devrun/pr1/facts/cr-1.md` m1 |
| 1.3 | Code review round 1 m2: a failed `refresh_started` event does not change the exit code or the success lines | R6; §4.1 event; C7 | row "PR1 code review round 1" m2; `.devrun/pr1/facts/cr-1.md` m2 |
| 1.3 | Code review round 2 N1: the closing clause of C11 ("the offer stays open in each") is scoped to the cases other than an offer cancelled or deleted during the idle wait | C11 | `.devrun/pr1/facts/cr-2.md` N1 |
| 1.3 | Code review round 2 N2: standard input that cannot be read (`OSError`) is treated like standard input that cannot be decoded: exit 2, `refresh: standard input cannot be read`, nothing written | R2; §4.1 body source; C8; AC3 | `.devrun/pr1/facts/cr-2.md` N2 |
| 1.3 | Code review round 2 N5: lines added or changed in 1.3 re-wrapped to about 120 columns (tables excepted) | R2; R6; §4.1; C7; C8; C11; AC3; AC7 | `.devrun/pr1/facts/cr-2.md` N5 |
