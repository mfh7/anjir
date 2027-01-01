# Changelog

## Unreleased

This release adds Windows support on x64 and arm64, finds a Claude run's token usage when the worktree path holds
characters such as `_` or a space, and fixes a failure between two anjir2 processes that create, list or remove
worktrees at the same moment. It also shows what happens when a subscription ends, comes back or is new and unused:
`[[inactive]]` entries in the quota file, `subscription not active` in the quota views, `anjir2 quota --seats`, a
dashboard that shows only active accounts, and a notice to the manager from the watchdog.

### Fixes
- A Claude run's token usage is now found when the worktree path holds characters such as `_` or a space: the session
  folder name replaces every character outside A-Z, a-z and 0-9 with a dash.
- Two anjir2 processes that create, list or remove worktrees at the same moment no longer fail each other with git's
  `failed to read .../commondir`: anjir2 waits up to about 1.6 seconds and tries again. In the same moment a command
  could also say `not in a git repository`, and an edit by the manager seat could pass the check that denies it. Now
  the command and the edit check wait for the entry and try again too. If the entry stays unfinished after the waits,
  the command reports git's own error and the edit check lets the edit through.

### Subscriptions
- `~/.anjir2/quota.toml` takes `[[inactive]]` tables with `provider` (required), `harness` and `plan`. With `plan` an
  entry applies while a read reports that plan; without `plan` it applies while the quota cannot be read. A matching
  lane reads as 0 percent left with `subscription not active`, is skipped, and prints `warning: quota: <login>:
  subscription not active; read as 0 percent left` once per text per process. A wrong entry gives one warning and is
  left out.
- An ended account shows `subscription not active` in `anjir2 quota` and on the board, not `unreadable (<reason>)`.
  In machine output a declared ended row or a command provider's `error=not-subscribed` row has
  `state=unknown reason=not-subscribed` and exits 3; a not-usable Claude login prints no row and does not count.
- Plain `anjir2 quota` and the board show the top-level `code` of a provider's answer beside `parse` as
  `unreadable (parse, code <c>)`.
- `anjir2 quota --seats` needs a repository and cannot be used with `--machine`. It shows each seat's lanes and
  failover lanes with their states, the lane a launch would take or its refusal, a note for a lane whose last run
  stopped on a refused login, and the readable accounts no seat uses.
- `anjir2 dashboard` shows only accounts whose subscription has not ended: one that ends disappears at the read that
  says so, a failed read does not bring it back, and a read with a reading shows it again.
- The watchdog reads subscriptions at start and hourly and sends the manager one message per read about accounts that
  ended, came back or are new and unused. It stores the state in `subscription.state`; it reads nothing with `--once`,
  sends nothing in dry-run, and is off with a top-level `cmd` or a quota file that does not load.

### Windows
- Windows x64 and arm64 are now supported. This release's archives include zip archives for both, and
  `scripts/install.ps1` installs `anjir2.exe` from one after checking the SHA256 checksum. CI runs the tests,
  `scripts/install_test.ps1` in Windows PowerShell 5.1 and PowerShell 7, and `cmd/herdrcheck` against a real herdr
  v0.9.5 on both processors. Nobody has tried anjir2 by hand on a Windows computer yet; the "Windows" section of
  docs/usage.md lists what it needs there and what works differently. These also work on Windows as on macOS and
  Linux: opening a ledger read-only, the board marking the manager's or architect's activity in an existing ledger,
  `anjir2 init` hiding `.anjir2/project.toml` from git, and `anjir2 serve` naming a port that is in use. Finding a
  Claude session's folder works there too.
- A Pi seat on Windows receives messages through a named pipe: the receiver writes an address file ending in `.pipe`
  in `~/.anjir2/pi`, and anjir2 sends only to a pipe of your own user.

## v2.2.0

This release adds failover lanes for a writer whose provider stops it, moves reviewer and brief rounds to another lane
when a lane is blocked or empty, adds a `[env]` table that gives environment variables to agent panes and test
commands, adds two limits on the temporary folders of stopped tasks, adds a `tests.host` setting that runs test
commands on an SSH test machine with a last run on this computer before a landing or apply, and reports a provider with
no quota table in the board and `anjir2 quota`. It also changes the brief round's model, how a fix is verified, and when
the architect reads a ticket's diff. A reviewed task no longer starts without a review of its brief when no brief
reviewer is available.

### Upgrading
- A project whose `brief-reviewer` seat has no lane can no longer start a reviewed task: `anjir2 run` refuses it and
  says what to set. In v2.1.2 such a task started without a brief round. Add `lanes` under `[seats.brief-reviewer]` in
  `.anjir2/project.toml`, on a model other than the brief author's, or run `anjir2 init` again in a terminal, which asks
  for the lanes of each seat that has no `lanes` key. One-shot tasks are not affected.
- A running watchdog keeps the old program until `anjir2 watchdog stop` is run in each repository; the next
  `anjir2 run` started inside herdr starts the new program. Only the board restarts itself when the executable changes.
- A pi older than 0.76.0 needs `session_args = []` in its harness table, because every writer launch passes a session
  id. The built-in `pi` table sets `session_args = ["--session-id", "{session}"]`; a table with a `kind` takes its
  kind's value unless it sets `session_args` itself.
- A project that relied on `seat.architect.model` for the brief round must set `seat.brief-writer.model` (or `model`
  under `[seats.brief-writer]`) instead.
- The watchdog can now remove the temporary folder of a stopped task. By default it does so after 7 days
  (`stopped_scratch_days = 7`) or when the repository's temporary folders are over 20 GiB (`max_scratch_gb = 20`),
  oldest first. Conditions such as a running run, a remaining process, `keep_panes = true`, a remaining `T-n.review`
  or an unreadable folder keep the folder, and the watchdog looks at most once an hour; see "Temporary folders" in
  docs/usage.md for every condition. Both are top-level keys in `.anjir2/project.toml`. Set `stopped_scratch_days = 0`
  or `max_scratch_gb = 0` to turn either limit off.

### Writer failover and session ids
- A writer seat (`does = "write"`) can set a `failover` list of `harness`, `model` and optional `effort` entries. On a
  provider block, or a transient provider error after the wait's one interrupt, the writer moves once in its first
  writing and once in each fix
  round to the first passing entry. A move closes the old pane even with `keep_panes`, drops unread reports and starts a
  new session in the same worktree with the same prompt and a note to read the work already there. Each refusal and move
  writes a `lane` event; with no entry left the stop reason gains `; no failover lane left`.
- Every new writer session of a harness whose table has `session_args` gets its own session id, so a fix round reads
  only that session's provider errors. `session_args = []` turns that off.

### Reviewer rounds and quota
- At 0 percent left, at a provider block, or when the reviewer stays idle twice, a review, brief or verification round
  moves to the next lane with a `lane` event; each lane runs at most once per round. A lane under its ask line without
  your yes, or a refused login, still stops the round.
- A verification stays on the model that reviewed and may use another lane of that model; with one lane of that model,
  0 percent or a block stops it.
- A lane whose provider blocked a run less than 6 hours ago is skipped by review rounds; a later done run or a quota
  read above 0 percent clears it. A lane the launch passed over for quota becomes the reviewer again before a
  code review round when usable, unless `--reviewer-over-cap` or a named lane prevents it.
- At launch a reviewer alternative at 0 percent is kept and read again when reached; a refused or under-ask-line one is
  dropped. A brief round alternative drops only refused logins.
- `anjir2 continue` at 0 percent goes on when its review or brief round has another lane, or its verification another
  lane of the model. A round that started no lane and no agent run does not count toward the three continues.
- With a `models` list on the writer or reviewer seat, only roster lanes that list allows are candidates, and a named
  lane the list refuses is refused before any quota fallback.
- A replaced launch lane prints `quota: ...; falling back in <order> order to <lane>`, records a `launch lane:`
  dispatch event and, for the first one, sends one desktop notification. The board's `lane` row names the moves and
  `no lane left` when stopped; a new agent ends an old provider block in `needs you`. The size stop also says when no
  reviewer lane can take the change.
- Built-in Claude usage answers are shared between processes through `~/.anjir2/claude-usage.json` (no token or
  account name, mode 0600, safe to delete). An answer under 2 minutes old is used with no usage request; one under
  10 minutes old is used after HTTP 429, a network error, a timeout or a response cut off before its end, and for
  1 minute after a stored 429 the same config dir sends no usage request: it uses an answer under 10 minutes old or
  reports HTTP 429. After a new login the old numbers can show for up to 2 minutes, or 10 while new reads fail. A
  reused answer can clear a provider block, and `r` in the dashboard can show an answer up to 2 minutes old. Token
  credentials, a changed `[provider.anthropic]` table and `cmd` providers do not share it.
- A command provider can print `error=login-expired` or `error=no-key` as the only non-blank line of its stdout with
  status 0, and the row has that reason. Any other `error=` value or placement gives reason `error`; a status other
  than 0 discards the output. Its stderr is never read or shown.
- The quota of an OpenAI account whose answer has only one window can now be read, and an OpenAI window is named by
  its length when the answer gives a usable one.
- A Codex rollout, the CLI's own usage record, can now be read when one of its windows is null; the null window is
  left out.

### Brief round and the architect
- The brief round avoids `seat.brief-writer.model` when set, else `model` under `[seats.brief-writer]`, else the
  writer's model; `seat.architect.model` no longer plays a part. The round also moves at 0 percent and after the
  reviewer stays idle twice.
- On the reviewed tier, `anjir2 run` refuses a launch when no lane of the `brief-reviewer` seat qualifies, also when a
  seat raised the tier to reviewed: no task, worktree or agent pane is made, and `--detach` and `--brief-only` are
  refused the same way. No flag turns this off. A `--brief-fixed` run, or a launch whose task text and scope already
  passed a brief round or had its gaps answered, is not refused; a `--brief-only` run does not use such a pass. A lane
  under its quota ask line leaves one open question, and after your yes the same launch with `--quota-ok D-n` starts
  and runs its brief round. Every lane at 0 percent or refused at login asks no question. The one-shot and spec tiers
  still start without a brief round.
- The architect reads a ticket's diff before the push only for security or stored data work, a ticket that deletes
  files by itself, or after a blocking review. For a brief it gives goal, boundaries, files and required tests, never a
  patch or diff block.

### Test machines
- `anjir2 set tests.host a,b` stores the SSH names of the test machines for one repository on one computer, in order;
  `anjir2 unset tests.host` turns it off. The setting is read at the start of each gate round, each landing on the base
  branch and each apply. The test commands of each gate round (`test_cmd`, a ticket's own extra test command and
  `[required_tests]`) run on the last commit of the task's worktree, sent as a depth-1 clone, so history and ignored
  files such as installed dependencies are not there. Everything else stays on this computer. anjir2 tries the next
  machine only when ssh ends with status 255 and writes nothing to stdout; when no machine is left, or a machine fails
  for another reason, the command runs on this computer. A red result or a timeout is a result and is not retried
  elsewhere; a missing project tool is red on the machine. Each command is bounded by `worker_timeout_minutes`, and a
  machine runs one command at a time per SSH user with a 20 minute wait for its turn. Each gate round records at most
  one `gate-host` event, which `anjir2 show` prints as `Gate: <text>`. With the setting on, an ordinary, held or merge
  landing and an apply run the tests once more on this computer when the base or head has not moved; a moved base or
  head already runs its local test, and a red last run stops the task. See "Test machines" in docs/usage.md.
- The machine needs SSH key login with no prompt, Linux with systemd user services, the usual shell and system tools,
  and the project's tools in `~/.anjir2-tests/bin`, which comes before the service's PATH. Its HOME and TMPDIR are
  under `~/.anjir2-tests`, the project's `[env]` entries are exported before each command and no other variable of this
  computer is sent, and the values are written to a file there for the run, so no secrets in `[env]`. Lingering is
  not needed. Everything stays in `~/.anjir2-tests` and is removed by unsetting the setting everywhere, waiting for
  runs that started earlier, and deleting that folder after making read-only caches writable; linked tools outside it
  stay. See "Test machines" in docs/usage.md.

### Temporary folders and handoffs
- Each review round gets `T-n.review` beside `T-n`, removed when the round ends unless `keep_panes = true`. A done task
  and `anjir2 close` remove both; `anjir2 clean` removes both for done and closed tasks unless a hand run is running. The
  watchdog sweeps leftovers once an hour, one task per tick, and removes `T-n.review` of a stopped task when no run is
  running, nothing in it changed for an hour, it can be read and `keep_panes` is not true. A matching process keeps the
  folders. It also removes `T-n` of a stopped task under `stopped_scratch_days` (default 7) or `max_scratch_gb`
  (default 20 GiB), oldest first for the size rule, with the conditions and event lines in "Temporary folders" in
  docs/usage.md; a continue after the folder is gone creates an empty folder when it starts an agent, and old files do
  not come back. Removals record `scratch: removed`, and dry-run records `scratch: would remove ...`.
- `.anjir2/project.toml` takes a `[env]` table of `NAME = "value"` strings. Every agent pane anjir2 opens, hand runs
  included, gets the entries, and so do the test command (`test_cmd`, a ticket's own test command and
  `[required_tests]`), the test run of a brief's diff block, the gate command, the goal's evidence command and the test
  machine, which receives them and no other variable of this computer; the board pane, a pane you opened yourself,
  anjir2's git calls, quota reads and the watchdog process do not. A table
  entry wins over the inherited environment and anjir2's own values win over the table; values are passed as written
  and `$NAME` is not expanded. The name must be letters `A-Z` and `a-z`, digits and `_`, not empty and not starting
  with a digit. `TMPDIR`, `CLAUDE_CONFIG_DIR`, `DISABLE_AUTO_UPDATE`, `HOME`, `PATH`, `PI_CODING_AGENT_DIR`,
  `CLAUDE_CODE_MESSAGING_SOCKET` and names starting `HERDR_`, `ANJIR_` or `ANJIR2_` are refused, as are values with a
  line feed, carriage return or NUL byte. Do not put secrets there: pane entries appear on herdr's command line, and on
  a test machine the values are written to a file for the run. See "The `[env]` table" in docs/usage.md.
- A lane whose models all name a provider without a quota table reads `no quota table` in the board's `providers` box
  instead of `usage not read` when the quota settings load. Inside a repository, `anjir2 quota` warns once per such
  provider named by the project's roster or a seat's `lanes`, `failover` or `models`: `warning: no quota table for
  provider <name>: looked for [provider.<name>] in <path> and the built-in tables`. Add a valid `[provider.<name>]`
  table to `~/.anjir2/quota.toml` to fix it; see "Quota providers" in docs/usage.md.
- A stale handoff is checked once the pane has been idle for at least 30 seconds. A new wrap request starts then and is
  typed at least 20 seconds later. With a current handoff, `/clear` goes out at the earliest 2 minutes after the handoff
  and after the last turn; the handoff itself is not cleared.

### Documentation
- `llms.txt` is a short index of links to README, the documents in `docs/` and AGENTS.md for AI agents.

## v2.1.2

v2.1.2 corrects four defects in the start-of-session text, in the reports the manager leaves behind when its session is
cleared, and in the low-disk notices a running watchdog sends; no command and no setting of the user changes. An upgrade
from v2.1.1 needs one step: a watchdog that was already running keeps the old program, because `anjir2 run` starts a
new watchdog only when none is running and the run is inside herdr, so stop it with `anjir2 watchdog stop` in each
repository, and the next `anjir2 run` started inside herdr starts the new program. Only the board restarts itself when
the executable changes.

### Fixes
- An answer the manager wrote that nobody had replied to was gone when the session was cleared. Now anjir2 stores it
  before the clear and puts it at the start of the new session, with the order to show it to the user word for word,
  and does so again after each further refresh until a person has written in the session (GitHub #71).
- When the text a seat gets at the start of a session was longer than 10,000 characters, Claude Code showed the
  session only its start, and a session that did not open the saved file could go on without its handoff. Now that
  text begins with a line that says it is longer than 10,000 characters and tells the session to read the whole saved
  file before anything else (GitHub #71).
- A low-disk notice that waited in the queue could be typed after its episode was over, and it carried no time. Now
  every low-disk line names the time the space was measured, and an out-of-date queued line is dropped (GitHub #70).
- Every repository whose watchdog saw the same full disk sent its own notice and its own needs-you line. Now the
  watchdogs of one user share one record per volume, so one of them sends each line and the managers of the other
  repositories get none.

## v2.1.1

This release fixes one defect in how anjir2 reads a review. The reviewed tier is where a reviewer checks a task's work
before anjir2 lands it, and anyone who uses that tier should upgrade: the defect is in v2.0.0 and v2.1.0. No setting,
command or stored data changes, so an upgrade from v2.1.0 needs no other step.

### Fixes
- A review report carries a line `VERDICT: OK` or `VERDICT: blocking: <reason>`, and when it held more than one, anjir2 read only the last. When a report named a blocking finding and closed with `VERDICT: OK`, anjir2 landed that task without a fix. Now any `VERDICT: blocking: <reason>` line counts, wherever it stands: the task gets its one fix, and a blocking check of that fix stops the task. The same holds for the review of a brief.
- When no line gives a blocking reason, the report passes only if it has a `VERDICT:` line and every line that starts with `VERDICT:` is `VERDICT: OK`; otherwise the task stops with `reviewer report has no valid VERDICT line` (GitHub #69).

## v2.1.0

This release corrects a blocked brief inside the task, can hold a verified task until you land it, and runs merges as
tasks. One manager can now serve two repositories, and you can allow or deny an agent's permission prompt from the
command line. Some defaults changed, so read the next part before you upgrade a project that runs v2.0.0.

### Upgrading from v2.0.0
- anjir2 no longer ships a lane order for any seat. v2.0.0 had one for the doc-writer, doc-reviewer and brief-reviewer; now every seat outside the writer and reviewer roles takes its fallback lanes only from `lanes` under `[seats.<name>]` in `.anjir2/project.toml`, never from the roster. Without a lane of its own or a `lanes` list, a doc seat's run is refused, and the error says `no lanes in its [seats.<name>] table of .anjir2/project.toml`; a run whose brief-reviewer has none starts without a brief round and says so. Run `anjir2 init` again in a terminal: it asks for the lanes of each seat that has no `lanes` key and writes them.
- The spec tier is off until you set `spec_tier = true` at the top level of `.anjir2/project.toml`. Until then `anjir2 run` refuses `--tier spec`, the `multi-session` fact and a writer seat whose `tier` is `spec`, and `continue` and `resume` refuse a stored spec task.
- The plan phase runs on the spec seat's lane, so the plan seat takes no lane keys. `anjir2 set` now refuses `seat.plan-writer.actor` too, and a project file with `harness`, `model`, `effort` or `actor` under `[seats.plan-writer]` no longer loads. Move those keys to `[seats.spec-writer]`.
- `anjir2 close`, `anjir2 close --cause`, `anjir2 close --landed`, the close of a superseded task and `anjir2 clean` remove the task's own worktree and branch without asking, when a path test proves that the stored path is the task's own. A stored path that exists but fails the test stays in place with one warning; when the worktrees directory itself cannot be resolved, nothing is removed or printed. `anjir2 clean` retries a removal left undone. A stopped task keeps its worktree until you close it, so save what you need from a stopped or ready task before the close (GitHub #45).
- anjir2 stops the processes an agent leaves running, such as a development server, when its task lands, goes ready, stops or is closed. It then looks again and records the result, which `anjir2 show T-n` prints on a line that starts with `reap:`. With `keep_panes = true`, a run that stops or goes ready keeps its processes with its pane.
- `anjir2 brief check` now requires text under `## Goal`, `## Behaviour and boundaries`, `## Scope`, `## Required tests` and `## Acceptance`, and no longer asks for `## Brief questions` or `## Gap checks`. It fails a required test that no test file holds and the brief does not declare as new, and a brief with sections whose launch line passes only a title; pass the file with `"$(cat <brief file>)"`. A test name in `## Acceptance` that no test file holds gives a warning (GitHub #63).
- `anjir2 run`, `continue` and `resume` are refused before any agent starts when git cannot name a commit's author and committer. Set `user.name` and `user.email` with `git config`. A `--brief-only` run and a `continue --dry-run` are not refused.
- When `base_branch` is set, a run is refused while the main checkout is on another branch or on none. Switch the checkout or change the key; apply mode, `--hold` and `--brief-only` skip the check (GitHub #42).
- A task whose writer changed no file stops with `empty diff: the worker changed no file` and never goes ready or lands. Merge tasks are exempt (GitHub #57).
- After two blocked brief rounds on one goal, a run that would start a third is refused. Record the question the refusal prints, and when you or a delegate have said yes, run again with `--rounds-ok D-n`; each yes works for one run (GitHub #32, #53).
- Questions that ask for permission (quota, size, one more fix, another brief round) need lettered options. Ask with `anjir2 decision add "<question>" --open --yes-option a` and answer with `--option a`; anjir2 reads the letter and ignores the words. When the answer is none of the options, `--no-option` closes the question with the words, and it never counts as a yes (GitHub #68). Quota, size and fix questions recorded earlier without options still work with a yes answer (GitHub #54).
- Run `anjir2 install` again, because the seat skills changed and there is a seventh, `anjir2-brief-writer`. Install overwrites the skill files it marked as its own, refuses files without its marker, and never deletes anything.
- v2.1.0 adds the ledger tables for the goal of the repository the first time it opens a ledger for writing. v2.0.0 can still open that ledger and ignores the goal: its migration returns without writing when the stored version is at or above its own step count.

### How work runs
- After a blocking verification, `anjir2 continue T-n --fix-ok D-n` gives the task one more fix and one more verification. It works once per task and needs a yes from you or a delegate (GitHub #22).
- When a review outside anjir2, such as one on a pull request, blocks a held ready task, `anjir2 continue T-n --fix-ok D-n --findings <file>` gives the findings to a writer for one fix and one verification. If both the tests and the verification pass, the task is ready and held again (GitHub #66).
- `anjir2 note T-n --decision D-n` gives an answered decision to the task's next review and verification. Where it differs from the task text, the decision wins (GitHub #67).
- A `report` event keeps the whole report a writer filed; v2.0.0 kept the first 1000 characters, so a reviewer reading the task's events could miss its OUTCOME line. `anjir2 report` cuts a report at 12000 characters and adds a cut marker, which stays below the ledger's limit of 16000, so a filed report is not cut a second time (GitHub #39).
- A repository can have one active goal, stored with `anjir2 goal set "<target>" --decision D-n` and ended with `anjir2 goal done --decision D-n` or `anjir2 goal clear --decision D-n`. `anjir2 goal show` prints it, and `anjir2 goal check` runs its evidence command and stores the result (GitHub #15).

### Brief round
- When the brief round blocks, the run can correct the brief once inside the task: the brief-writer seat rewrites it from the findings, and a reviewer on another model checks it once. If that check passes, the writer starts. This needs a brief-writer lane on another model than the brief reviewer's; without one the task stops as before. The spec tier, `--brief-only` and `--merge` never correct a brief.
- `anjir2 brief write` has the new `brief-writer` seat write a brief on its own lane: a new brief from a design note (`--from`), or one fix round of a brief from a decision or a fix list (`--fix`, `--brief`). `--detach` runs it in the background. It records no decision and starts no run, so the architect still checks the brief as before.
- `--no-brief-round` skips the round for a one-shot change of at most 10 lines in one file. If the writer changes more, the task stops and nothing lands (GitHub #65).
- A brief that passed its round in any earlier run is not reviewed again when you launch the same text and scope, for example after the writer's provider failed. In v2.0.0 only a `--brief-only` pass counted (GitHub #27).
- When a provider blocks the round's lane, the round can move to the same model on another harness, if the brief-reviewer's `lanes` list one. That harness may use another account with its own quota.
- `anjir2 show` prints how many brief rounds a goal has had blocked, and the board's `needs you` box shows the count for a task that a blocked round stopped (GitHub #32).
- The scope warnings of `anjir2 brief check` follow declarations where v2.0.0 matched text. They cover Go, including the declarations an exact diff in the brief changes, and languages such as TypeScript, JavaScript, Python, Rust, Java and shell; other source files still get a whole-word search (GitHub #55).

### Landing and merging
- `anjir2 run --hold` keeps a verified task off the base branch in squash mode. It ends `ready` with its worktree and branch, and `anjir2 continue T-n` lands it as one squash commit; after a crash, the same command picks the landing up.
- `apply_trigger = false` under `[land]` stops the watchdog from applying ready tasks in apply mode, so only `anjir2 continue T-n` applies them. Restart the watchdog after you change it.
- `anjir2 continue T-n --to-branch <name>` lands a held ready task as its own commits onto one new branch created from the current base, and leaves the base branch untouched; the plain continue still lands the squash commit (GitHub #59).
- `anjir2 continue T-n --onto-branch <name>` lands a held ready task's own commits onto an existing local branch by a fast-forward or one merge commit, and never rewrites or force-moves that branch. `--to-branch` still only creates a new one. On a clean checkout `--dry-run` gives the refusals the branch name decides and, for a fresh landing with no dispatch recorded, a missing target or a task branch with no commit past the base. A checked-out target that does not carry the work yet, or a conflicting one, is refused by the real landing (GitHub #62).
- `anjir2 run --merge <rev> "<task>"` merges a branch, tag or commit in the task's worktree, and the writer resolves the conflicts there. It runs on the one-shot tier in squash mode.
- `anjir2 run --merge MERGE_HEAD "<task>"` takes over a merge that stopped on conflicts in the main checkout. It carries what you had resolved into the task's worktree and then aborts the merge in the main checkout.
- `merge_style` under `[land]` sets how a merge task lands: `"merge"`, the default, makes one merge commit; `"squash"` makes a squash commit and then a commit that records the merge.
- When a goal with an evidence command is active, each landing starts one detached goal check by itself; the check never holds or fails the landing, and the manager gets one line when the result is the first or has changed (GitHub #15).

### Setup
- `anjir2 init` asks for the fallback lanes of each seat outside the writer and reviewer roles, from the harnesses it finds, and writes them in the order you pick. Without a terminal it writes none and prints the line to add for each seat.
- A new agent pane no longer shows the oh-my-zsh update question, which could take the typed launch line so that the agent never started (GitHub #29).

### Quota
- A lane is skipped when its provider answers the quota request with HTTP 401 or 403 for the harness's own login, and the line names the lane and the status. When no other lane passes, the launch stops; log in and run again. A network error, a server error or an expired login still only warns.
- A provider table in `~/.anjir2/quota.toml` takes `display = "<name>"`, the name the dashboard shows for that provider. The built-in colours of Claude and Kenari now follow their logos.
- The board stops showing a provider as blocked once a newer quota reading of that lane is good.

### Watchdog and guards
- `anjir2 seat answer T-n --allow-once` or `--deny` answers the permission prompt of a task's running Claude agent. `--allow-once` works only for commands listed under `[permissions] allow` in `.anjir2/project.toml`, a list that is empty by default. The notice to the manager shows the command and both answers (GitHub #44).
- The watchdog accepts Claude's trust screen for the task's own repository and worktree: it moves the cursor to the yes and then presses Enter. Any other trust menu whose cursor starts on No gets no key, and the manager gets a notice (GitHub #50).
- An agent that waits on a dialog is not interrupted as stalled, and that time does not count toward `worker_timeout_minutes`. For pi panes this needs herdr's pi integration and the new delivery receiver: run `anjir2 install pi`, answer `y`, and restart the pi session (GitHub #43).
- When the last turn of an idle manager or architect on Claude Code ended with a temporary API error, the watchdog types one line that asks it to continue, and you get a desktop notification if the error stays. For other errors, such as a used-up limit, you get only the notification.
- The watchdog wakes a manager that sits idle for 20 minutes while a task is active, unless its pane reports what blocks it, its last turn ended with an API error, a decision is open or a wait is set. It tries twice; `manager_wake_after_minutes` (5 to 720) and `manager_wake_retries` (0 to 5) in `.anjir2/project.toml` change that (GitHub #61).
- `anjir2 wait` warns when no watchdog is running, because nothing would wake the manager then. When it refuses a stopped or unknown task, it names the command to use (GitHub #51).
- `anjir2 wait --hold T-n "<step>"`, `anjir2 wait --hold D-n "<step>"` and `anjir2 wait --hold --until HH:MM "<step>"` record the wait and keep running until it ends, printing one line. Under an active Claude Code `/goal` the manager ends each waiting turn with one of these as a single background command (GitHub #15).
- `anjir2 gc [--project DIR] [--closed]` lists the worktrees root by project and by task with sizes. With `--closed` it removes the worktree and branch of each done or closed task of this repository whose stored path passes the same path test a close uses; the ledger record stays. It does not ask in the current repository, and asks one y/N per removal for a `--project` repository (GitHub #45).
- The refusal of `anjir2 run` on low disk space names up to three of the largest folders under the worktrees root and points at `anjir2 gc`. It reads a relative `worktrees_dir` from the current directory, while `anjir2 gc` reads it from the repository (GitHub #45).

### Manager and architect seats
- One manager pane can serve two repositories. Run `anjir2 set serves <path>` in the pane's own repository and `anjir2 set manager.pane <pane id>` in the second one; an architect pane can be shared the same way. Messages from the second repository start with its folder name in brackets (GitHub #19).
- The refresh asks for a handoff when 20 percent of the context is used; the default was 25. `anjir2 set refresh.gate 25` brings the old value back (GitHub #24).
- The refresh no longer skips a manager or architect on Claude Code whose model has no known context window. It measures the session against 1,000,000 tokens, and the handoff request names the window it used. If the model's window is smaller, set it with `anjir2 set refresh.<seat>.window <tokens>` (GitHub #16, #24).
- Each seat is measured under `refresh.manager.claude-home` or `refresh.architect.claude-home` when set; an empty or relative value falls back to `claude.home`. A missing transcript raises one notice that names the seat, the session and the searched path, where v2.0.0 skipped the seat quietly.
- The refresh keeps a manager's or architect's Claude Code `/goal` over a `/clear`: it stores the active goal before the clear and types `/goal <condition>` back once after the continue prompt. When it cannot restore it, the condition is kept whole in `refresh.<seat>.goal-lost` and one desktop notification names that setting (GitHub #15).
- An open question can carry a separate details text with `anjir2 decision add "<question>" --open --details "<text>"`, up to 8000 characters. The board shows it under the question in the needs-you box, `anjir2 decision ls` prints it, `--json` holds it as `details`, and `anjir2 status` points at it with `(details: anjir2 decision ls --open)` (GitHub #48).

### Seeing the work
- When two repositories share a worker column, the second one's board opens right below the first. Each board keeps at least 23 rows; when the column is too short for both, the run says so and opens no second board (GitHub #9).
- The arrow and page keys scroll the board when a box is taller than the pane, and a long word in an open question wraps where it used to be cut off (GitHub #48).
- `anjir2 status` without `--seat` shows the seat of the pane you run it in, and the manager when the pane belongs to no seat (GitHub #36).
- `anjir2 version` of a binary you built from a git checkout includes the commit. A release still prints its version number.
- When a task stops because it is over the size limit, the stop line splits the changed lines into test files and other files and says how to ask for `--size-ok` (GitHub #64).

### Fixes
- A task text that holds tabs reaches the agent unchanged.
- On macOS, the board and the dashboard no longer show stray `MallocStackLogging` lines. The system can print them from a child process that is still starting, and they landed in the frame.
- `anjir2 stop T-n` ends a task whose client process is gone. It records the stop, and `anjir2 close` then accepts the task (GitHub #40, #41).
- A foreground `run`, `continue` or `resume` in a herdr pane with a plain shell prints its result line there; before, the line went to an agent that was not in the pane.
- A decision question can hold 2000 characters; the limit was 500 (GitHub #48).

## v2.0.0: first public release (2026-12-07)

AnjiR! orchestrates coding agents (Claude Code, pi, opencode, codex, omp) in herdr panes for any git repository.

### How work runs
- A seat is one job in anjir2. Every run starts with a brief round on the brief-reviewer's lane. A one-shot run then starts a code or doc writer and no reviewer; a reviewed run adds a reviewer for one review, one fix and one verification. A spec run starts the spec-writer and the plan-writer and runs each ticket of the plan as a task of its own, with its own writer. You start the manager and architect seats by hand, each in its own session. Each seat runs on a lane, which is a harness (Claude Code, pi, opencode, codex or omp), a model and, optionally, an effort level. An actor is a named character bound to one model; a seat can name an actor instead of a lane. A code writer or reviewer with no lane from a flag, a setting or its seat table takes the first lane of the project's roster that passes its quota check; a reviewer's lane must also differ from the writer's.
- A doc seat with no lane of its own takes the first lane of its built-in order whose harness is installed and whose quota check passes; a doc reviewer also needs a model that differs from the writer's. When no lane is left, the run is refused and the error gives each lane's reason.
- A task runs in one of three tiers: one-shot; reviewed, with one read-only review, one fix and one verification of that fix; or spec, a multi-session build of up to 12 tickets.
- Each ticket gets its own worktree and branch and lands as one squash commit on the base branch, with the ticket id in its message. The project's test command must pass before a ticket lands.
- With `[land] mode = "apply"` in `.anjir2/project.toml` (the default is `"squash"`), anjir2 leaves each verified task uncommitted for the repository's own tool to commit and push. A task that passed its last check ends `ready`; `anjir2 continue <id>` writes it into a clean main checkout with `git apply`, without committing it, and the watchdog applies the oldest ready task when the checkout is clean.
- A reviewed or spec run is refused when its reviewer runs the same model as its writer. The refusal names the settings to change.
- Lane flags (`--harness`, `--model`, `--effort` and the reviewer ones) need `--decision D-n`, a recorded decision that names each value and, for a seat outside the project's writer and reviewer roles, the seat.
- `--scope` limits the paths a task may change. A scope entry inside another write seat's paths is refused at launch, and the error names the seat to use.
- The `[size]` table sets task and package line limits; `--size-ok D-n` lets one task go over the task limit after a yes answer.
- `worker_timeout_minutes` in `.anjir2/project.toml` (default 30, 1 to 240) bounds a writer's wait; the timeout stop line names the key.
- `anjir2 stop T-n --outside "<reason>"` stops a task for a reason that is not the work's fault, so `anjir2 continue` can pick it up. `anjir2 resume T-n` picks up a task whose client died while its writer pane lived.
- `anjir2 close T-n "<reason>"` closes a task and the panes of its ended hand runs; `anjir2 clean` closes the panes of finished tasks that were kept open.
- Every agent that anjir2 starts for a task is told to read the task's state through anjir2 commands and never to change the repository's main checkout.

### Brief round
- Each tier starts with a read-only brief round on the lane of the `brief-reviewer` seat. It never uses the brief author's model (`seat.architect.model`), or the writer's model when that setting is unset. A blocking verdict stops the task before the writer starts; `--brief-fixed T-n` launches the corrected brief without repeating the round.
- `anjir2 brief check <file>` checks a brief before launch, including its ten Brief questions and its `## Gap checks` section of five answers, and whether its diff block applies to the base branch with the test command passing. It also warns about tracked files that use a name the diff defines when neither the diff nor the brief mentions them. `--review` then runs the brief's own launch line as a brief-only round and prints its verdict.
- `anjir2 run --brief-only` runs only the brief round, with no writer. A launch whose brief text and scope already passed a brief-only round skips its own round.
- A run without `--brief-fixed` is refused while a stopped task with the same title has a blocking brief verdict that no run answered.
- `anjir2 run --supersedes T-n` (and `--brief-fixed T-n`) records the stopped task the run replaces; `anjir2 show` prints it. When the run lands, anjir2 walks that chain back and closes each stopped task until it meets one that is not stopped.

### Setup
- `anjir2 init` writes `.anjir2/project.toml`, asks for the test command when it cannot find one, finds the harnesses on PATH and offers a harness and model pick list for each unset writer and reviewer seat. It writes anjir2's paths to `<git common dir>/info/exclude`, not `.gitignore`, and adds `.anjir2/project.toml` there while git does not track it, so nothing must be committed before the first run. Esc skips a seat; Esc at the test command question cancels init before anything is written.
- `anjir2 install` writes the skills of each harness and offers the humanizer and antislop plugins through each harness's own installer, one yes or no question each. It offers Claude's SessionStart hook (needed for the refresh after `/clear`) and pi's delivery receiver, and writes either only on a yes. It ends with notes on Claude's bypass-mode acceptance and herdr's agent integration. A plain `anjir2 install` skips a harness whose skill target is refused and writes the others. When you name a harness or use `--dest`, a refused target stops the install before it writes anything.
- `anjir2 set` refuses unknown keys; `anjir2 unset` removes a stored setting. With no value, `anjir2 set seat.<seat>.harness` and `seat.<seat>.model` open pick lists in a terminal, and `anjir2 set roster` reorders, adds or drops roster lanes.
- `anjir2 rule` manages your rules in `~/.anjir2/rules.toml`, with their history in `~/.anjir2/user.db`. A repository can override a rule by id unless you lock it. Agents get the rules for their seats.
- `scripts/install.sh` installs a release and checks its SHA256.

### Quota
- Built-in quota readers are used when the project sets no `quota_cmd`: Claude through its profile login, ChatGPT through Codex or pi logins, Kenari and z.ai through pi's configured keys. `~/.anjir2/quota.toml` adds providers, accounts and credentials of your own, including command providers.
- A lane under its `quota_ask` line (default 10 percent; 0 never asks) gives way to a fallback lane, or runs after the user's yes (`--quota-ok D-n`); a lane with 0 percent left is never used.
- `anjir2 quota` and `anjir2 quota --machine` show the readings without a repository; `CAPACITY_SECTIONS` picks the lanes and their order. A provider read with one API key shows the provider alone, without the harness.
- Provider tables take an optional `plan` path and `color = "#rrggbb"`; the built-in providers carry their colours, and openai, kenari and zai their plan paths.

### Seeing the work
- `anjir2 board`: a seat strip, the open tasks as a grid of the stages write, test, review, fix, verify and land, a `needs you` box, a providers box with the quota of each provider, and a landed line. A run adopts a board pane of its repository that was started by hand.
- `anjir2 dashboard [--compact | --full]`: a terminal view of the quota of every account. Each account has a header with its name, plan, time of reading and status, and one row per window with a bar, percent, reset countdown and source. Provider colours paint the name, the bars and the percents. A Claude login is named by its organization once the profile has been read. Narrow terminals get a narrow form, and under 60 columns one line per account; `--full` keeps the bars at every width. It reads at start and every 5 minutes; `r` reads at once, at most once a minute.
- `anjir2 ls` lists the tasks and `anjir2 show T-n` prints one task's summary. `anjir2 status` gives one seat's view of its handoff, decisions, open tickets, seats and open questions. `anjir2 occupancy` shows, per seat and model, what the ledger says each model has done. `anjir2 serve` serves a read-only JSON API on 127.0.0.1, port 8787 by default.

### Watchdog and guards
- The watchdog starts with a run and works from a rules table, with optional model deciders that may act only on reversible questions. It types only into panes of the same repository (the pane owner check). `anjir2 set watchdog off` turns it off. With `anjir2 set watchdog dry-run` it records its decisions instead of acting on run panes, but the manager and architect refresh and the architect's ticket summaries still type into their panes. `anjir2 watchdog stop` waits about 60 seconds for it to release its lock.
- It nudges an idle manager, marks odd output on run and seat panes, and escalates a tool permission prompt instead of answering it. anjir2 interrupts a stalled agent or one with odd output once, and a second stall or odd stretch in the same wait stops the task.
- A disk guard (`min_free_disk_gb`, default 5 GiB) refuses a run below the floor. Each task gets its own scratch folder as `TMPDIR`.

### Manager and architect seats
- `anjir2 say --to manager|architect` delivers natively to Claude and pi seats when it can, else queues the message and says why it did not go native.
- When a ticket ends (done, stopped or closed), anjir2 sends the architect pane one summary line: the ticket, its title, tier, result, commit and findings. When the architect pane is gone or holds no agent, the manager gets one notice and you get one desktop notification.
- `anjir2 decision add` and `ls` record decisions; `decision add --task T-n` routes a stopped task, and the board moves a routed stop out of `needs you`.
- The refresh: when a seat's context fills, anjir2 asks for a handoff (`anjir2 handoff write`), types `/clear` and one continue prompt, never over a draft in the input line. A seat whose agent is not Claude Code is told once that the refresh does not reach it.
- The Claude Code guard blocks the manager's file-editing tools inside the repository and its worktrees, and its question menu while work runs.
- anjir2 labels the manager and architect panes.

### Names and credit
- AnjiR! is the product name. Its binary is `anjir2`, its state folder `.anjir2/`, its module path `github.com/mfh7/anjir/v2` and its repository `mfh7/anjir`.
- anjir2 was bootstrapped with rig (https://github.com/zanuartri/herdr-rig, by Zanuar Tri Romadon, MIT License) and took ideas from it, such as the harness table as data, one worktree and branch per ticket, squash landing and the first board layout; anjir2 is a new build and contains no rig code.

### Not in it
- A Homebrew tap (no tap repository exists yet).
- Production testing on Linux. Each release ships Linux binaries (amd64 and arm64), but no Linux or VPS run with herdr has been tested in production yet.

## M3 (2026-11-12), accepted at 30b82c3 (tag v0.0.4)
- `anjir2 install` now writes three skills, `anjir2-manager`, `anjir2-code-writer` and `anjir2-code-reviewer`, one per wired seat, from embedded markdown in `assets/skills/`; the spec-writer and the plan-writer have no skill (the flow calls them);
- the spec tier is usable from the command line: `--tier spec` or `--facts multi-session`, one shared spec-writer lane (`seat.spec-writer.harness|model|effort`; a different spec harness must set its own model; the plan-writer's lane keys are refused in M3 while `seat.plan-writer.actor` is accepted) and the reviewer lane resolved up front, children on the ordinary code-writer and code-reviewer lanes, no resume of a spec parent (M3);
- `internal/decide`: the Decider interface, the Rules adapter, a Chain that fails closed (a model decider acts only on a question marked Reversible; delete, install, push and merge always go to the user), the openai_compat adapter (kenari, imajev: same adapter, config only), `[[deciders]]` and `decide_threshold` in .anjir/project.toml (the threshold applies only to a typed probability; no built-in model decider, no network by default);
- `anjir2 serve [--port N]` serves the read-only API of `internal/api` on 127.0.0.1 (default port 8787), and `api/openapi.yaml` documents its three GET routes, their schemas and their errors;
- `internal/watchdog`: a pure rules table for every row of design section 7;
- `internal/herdr`: the events.subscribe client (per pane subscriptions, reconnect, stream.resumed);
- the watchdog observer in internal/app (builds the table's input from the ledger, herdr and the report inbox);
- the stall guard no longer borrows the writer's session files to judge a reviewer (root cause of the false stalls of T-36 and T-42).
- `anjir2 resume T-n`: picks up a task whose client died while its writer pane lived (writer stage only; everything else refused, nothing relaunched, worktree kept); a pane left as an empty shell after a herdr restart gets a refusal that names the two manual steps; ledger migration to version 4 (tasks.request, worktree, client_pid);
- `anjir2 watchdog [--once --interval --dry-run --idle-exit]`: deterministic rules table plus the decide chain; setting `watchdog` = off|dry-run|on, a run starts it by itself;
- the gate log: the gate output is kept for the task;
- test isolation guards (tests and scripts can no longer reach the real ledger or herdr).
  - Acceptance (2026-11-12, scratch repo outside this repo, real agents and panes):
    - D1: `kill -9` of the `anjir2 run` client while the writer pane lived, then `anjir2 resume`: reattached to the same pane, one writer run, one squash commit;
    - D2: `stall_after_minutes = 2` with a silent command: the guard interrupted at 2m0s, no action before;
    - D3: client and agent both killed, pane left as an empty shell: resume refused with the two-step text, one escalate row, worktree intact; after `pi --continue` and the prompt `continue`, resume landed;
    - spec tier: first attempt failed because the model wrote the `blocks` edge backwards (fixed by T-82, a concrete example in the plan-writer prompt); the second attempt ran min3 then span in order, both landed, tests passed.
  - Known limits:
    - the stall guard of the flow records its event with kind `watchdog`, which is misleading: that line comes from the flow guard (always live), not from the watchdog;
    - the watchdog is still in dry-run: no action row has been proven live yet, only a correct checkpoint row;
    - while the watchdog runs in dry-run, the stall guard of a REVIEWER wait is still off in production (no source of the reviewer's own activity), so a hung reviewer is only logged and ends at worker_timeout_minutes;
    - a stalled run escalates at once because the production loop does not fill RosterLeft, UserQuestions and Rules yet;
    - a spec-writer may prefix ticket scope paths with the package name (seen once: `accept/min3.go`); the gate still passes because scope and files agree;
    - no automatic relaunch after a lost agent (M3 is the manual two-step recovery); the API has no auth, no pagination and listens on 127.0.0.1 only.

## M2 (2026-11-09 to 2026-11-10), accepted at 3630a1c (after tag v0.0.3)
- `tier`, the reviewed tier (reviewer must differ from the worker, one fix, verdict line), `quota` (configured command, lane skip), `usage` (tokens per run from session files), complete end summary with stored diffstat.
- `run` flags: `--facts`, `--tier`, `--scope`, `--test-cmd`, reviewer lane flags; roster lanes with quota check.
- `flow` detects an agent that never started, commits the worker's changes, refuses a reviewer that changes the worktree, enforces the path scope.
- `herdr`: automatic pane rebalance, worker column that keeps the manager width.
- `run --test-cmd`, reports through a quoted heredoc on stdin, long reports keep head and tail, the orchestrator hides its task text from `pkill -f`, SIGTERM stops a run cleanly, stall guard.
- Reviewed tier: one verification of the fix by the reviewer; `keep_panes` and `anjir2 clean`; reviewers are told the base may have moved.
- Acceptance met in attempt 11: hidden 29/29, UI 5/5, 8 min 4 s, about 2.64 M tokens, a clean change in an outside repo.
- The `tally` benchmark: quality met in the measurement (hidden 29/29, UI 5/5), time and tokens outside the band, clean runs in attempts 8 and 9; attempt 9 (glm-5.3-flash low workers, gpt-6.1-sol reviewers): hidden 29/29, UI 4/5, 6 min 19 s, about 1.77 M tokens, below run 6. The measurement was made on 2026-11-09. Open: UI 5/5 and the outside-repo item.

## v0.0.2 - M1 (2026-11-09)
- One-shot tier end to end: `anjir2 init`, `run`, `show`, `ls`, `report`, `set`, `get`, `version`.
- Packages: `config`, `ledger`, `gitx`, `herdr` (with automatic pane rebalance), `harness`, `report`, `flow`, `app`.
- `flow` detects an agent that never started (one relaunch, then escalate), commits the worker's changes before testing, one fix round, no loops.
- Accepted with a real agent in a scratch repo and in a clone of the `tally` benchmark base.
- Mutation baseline and per-model summary were measured.

## v0.0.1 - M0 (2026-11-09)
- Go module `github.com/mfh7/anjir2`, package tree, dependency-direction test, CI, `.anjir/project.toml`.
- Go build cost measured on 2026-11-09.
