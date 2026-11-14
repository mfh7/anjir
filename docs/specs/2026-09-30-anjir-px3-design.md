# PX3 — seat-run metrics and data retro

Status: proposed
Revision: 1.2 (author claude-opus-5-5; revises revision 1.1 after code review round 1 `.devrun/px3/facts/cr-1.md`
and first pass `.devrun/px3/facts/fp-1.md`, per decision row "PX3 code review round 1"; revision 1.1 revised
revision 1 after BA review `.devrun/px3/facts/ba-1.md`)
Design note: `docs/intent/px3.md` (user-approved 2026-09-30 22:46 WIB with the start signal for spec and plan
writing only; it is the user review gate for this spec).
Intent: `docs/intent/px.md` table "The 13 points" rows 4 and 9, "Sub-slices" (PX3 bullet), "Order after PX".
Delegation of spec decisions to the pm: `docs/intent/px.md`, 22:46 and 22:48 entries.
Decisions: `docs/decisions.md` rows "PX before any feature or extraction slice", "Code-review fix routing",
"Carry-over owners set by the user", "Roadmap after PX2", "mutmut pilot result", "Tabletop simulation of PR1 under
the new process", "PX3 spec rev 1 BA (`blocking`) pm answer to finding 3". Where they differ, the later row wins.
Method: superpowers v6.4.2 `brainstorming` "After the Design", "Spec Self-Review", "Design for isolation and
clarity", "Working in existing codebases" (copy `.devrun/px3/facts/superpowers-6.4.2/`), with the anjir exceptions
(path `docs/specs/`, headless, no user review gate, no commit).
superpowers: 6.4.2
Version class: minor (new CLI commands and a new database table); the number is chosen by the PM at merge
(`docs/process.md` §2.10).
Fact record: `.devrun/px3/facts/spec-author-facts.md` (facts F1-F27 below cite it). Baseline: 647 tests `OK` at
`9b85e6c` (PM fresh clone; not rerun here).

## 1. Outcome and invariants

anjir records every headless seat run the PM starts (slice, phase, seat, model, project, start, end, exit code,
verdict) in `state.db` and prints a per-phase duration report for a slice. The PM writes each slice retro from that
report, the commits and the review records; the developer seat contributes only its plan ambiguities. The
develop, code-review and qa phases of the proof slices F12 and F13 are measured from recorded rows without
transcript scraping (F13 fact: the baseline needed transcript scraping and review headers); their spec and plan
phases run before PX3 exists and are compared from "Unrecorded runs" rows marked "not from seat_runs" (F26). The
Terra fix-routing rule is measured from the same rows (F14).

Threat model and review boundary (`docs/process.md` §2.1). Component: the seat-run recorder, the report and the
retro rule. Failure model: honest mistakes by the PM or a seat (wrong phase, seat or slice value, reused log path,
a run started without the recorder, a seat that prints no verdict line, a recorder killed by `SIGKILL`). Not in
the model: a seat or PM that deliberately writes a false verdict line or edits rows. Accepted gaps inside the
model: (a) a log without a seat verdict line whose last matching line comes from tool output (for example
unittest's final `OK`) is stored with that verdict; the stored verdict line shows it, and the PM corrects it in the
retro (R9); (b) a terminal Ctrl-C reaches a foreground child twice (process group and forwarding, R5); the PM
starts headless seat runs in the background, where no terminal signal exists. Source: intent row 4 ("records
every seat run"), research method (F13). A finding outside this model is non-blocking.

Invariants:

1. Additive only: the schema change is one new table and one index; no existing table, column, index, operation
   or command changes behavior.
2. The recorder never changes the child's work: the child gets the recorder's stdin, working directory and
   environment unchanged, and the recorder's exit code equals the child's exit code whenever the child ran, except
   the signal cases of R5.
3. A run the recorder cannot record at start is not started (no silent unmeasured run).
4. `scripts/containment.sh`, `scripts/release.sh`, `scripts/ownership.py`, `scripts/verify_frozen_items.py`,
   `tests/support.py`, `hooks/` and `anjirlib/api/` have zero diff; `python3 scripts/verify_frozen_items.py`
   prints `OK`.
5. Each process rule exists once, in `docs/process.md`; templates carry pointers (process.md §2.6 and the PS
   single-source rule).

## 2. Ownership and boundaries

PX3 owns: `anjirlib/core/db.py` (`SCHEMA` gains the table of R1 only), `anjirlib/core/seat_runs.py` (new),
`anjirlib/core/seat_recorder.py` (new), `anjir.py` (two module imports, two subparsers, two command arms),
`tests/test_seat_runs.py` (new), `tests/test_seat_runs_process.py` (new), `docs/process.md` (new section of R9),
`docs/templates/retro.md` (new), `docs/templates/seat-brief.md` (developer pointer line only), the release records
written by `scripts/release.sh`, the PX3 retro and the PX3 roadmap row.

PX3 does not own: the R1 roadmap slice (`runs` table, `anjir run`, task lease; F7), any API operation (F8), the
monitoring views and usage/cost per seat (roadmap FA backlog item 6, F14), model identity verification from
harness logs, interactive (tmux) seat sessions, and a per-project filter of the report (§5 A5).

No §2.9 ownership report applies: PX3 moves no public name.

Decided choices, with reasons:

- **Names `seat_runs` and `anjir seat-run`, not `runs` and `anjir run`.** Foundation AD5 and roadmap row R1 reserve
  `runs`/`anjir run` for the executor ledger from which the task lease grows (F7). PX3 measures seat runs only;
  a distinct name keeps R1's design open. R1 may later read or absorb `seat_runs`.
- **A wrapper, not start/finish commands.** A wrapper records start and end around the real process, so the PM
  cannot forget the end record and the exit code is exact. Separate commands would double the PM's steps.
- **No API operation.** The registry lists only the foundation's closed list (F8); PX2's `context` and the
  existing `standup` are CLI-only (F20). The monitoring-views slice decides the API shape; `seat_runs.report_data`
  (R2) is the seam.
- **Fixed five phases** matching the baseline columns (F13, F24): `spec`, `plan`, `develop`, `code-review`, `qa`,
  so proof slices compare column by column against `docs/research/2026-09-30-phase-durations.md`.
- **Two block verdicts, `blocking` and `blocked`.** Review seats answer `OK` or `blocking: <reason>`
  (`envelope.parse_verdict`, F21; BA finding 1: 29 review files); `blocked: <reason>` is a seat that cannot proceed
  (`docs/process.md:40`). Separate values keep review blocks (the §2.2 round count and the Terra rule) apart from
  run stops in the report.
- **Two modules: `seat_runs.py` (pure: validation, verdict, rows, report) and `seat_recorder.py` (`run_seat`:
  spawning, log, signals).** PS §2.3 classifies each changed Python module as mutmut class (a) or manual-table
  class (b) by whether its `tests_dir` file runs it in-process only (F27). One module holding both would leave every
  `run_seat` mutant surviving the in-process file, each needing a justification. The split gives one clean (a)
  module and one (b) module. Spawning in a core module has the precedent `notices.start_watcher`.
- **`project_id` recorded now, report not filtered by project.** `state.db` is shared across projects and
  `sessions`/`handoffs` already carry `project_id` (F23); adding the column later needs a `MIGRATIONS` entry and
  leaves earlier rows without a value. The report prints the number of distinct projects among the slice's rows,
  so a merge of two projects under one slice code is visible. Filtering is left to the Seat/Occupancy multi-project
  work (A5), because a filter by the caller's working directory would print nothing when `anjir metrics` runs
  outside the repository and would spawn `git` inside the in-process report code.
- **Markdown report**, so the PM pastes it verbatim into the retro.
- `anjir.py` keeps argument parsing only (PX2 `context` pattern, F6).

## 3. Requirements

### 3.1 Data

- **R1** `anjirlib/core/db.py` `SCHEMA` gains, after the `lineages` table, exactly:
  `CREATE TABLE IF NOT EXISTS seat_runs(id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, seat TEXT
  NOT NULL, model TEXT NOT NULL, project_id TEXT, command TEXT NOT NULL, cwd TEXT NOT NULL, log TEXT NOT NULL,
  started_at REAL NOT NULL, ended_at REAL, exit_code INTEGER, verdict TEXT, verdict_line TEXT);` and
  `CREATE INDEX IF NOT EXISTS seat_runs_slice ON seat_runs(slice, started_at);`. Every writable `connect()`
  creates both on a new or existing database (F2); no `MIGRATIONS` entry is added. `ended_at`, `exit_code`,
  `verdict` and `verdict_line` are NULL while a run is open. `project_id` is NULL outside a Git repository.
  `verdict` is one of `ok`, `blocking`, `blocked`, `none`, `error`. Times are Unix seconds from `time.time()`. Once
  R13 recording has started in the live `state.db`, any later column change to `seat_runs` (including a fix
  inside PX3) needs a `MIGRATIONS` entry, because `CREATE TABLE IF NOT EXISTS` leaves an existing table's shape
  unchanged (F23).

### 3.2 Modules

- **R2** `anjirlib/core/seat_runs.py` defines, with these signatures and no other public names:
  - `PHASES = ("spec", "plan", "develop", "code-review", "qa")`;
  - `SLICE_RE = ^[a-z0-9][a-z0-9-]*$`, `MODEL_RE = ^[A-Za-z0-9][A-Za-z0-9_.:/@+-]{0,99}$`; seats use
    `roster.SEAT_NAME_RE` through the module attribute (F18);
  - `validate(slice, phase, seat, model) -> str | None`: the first failing reason of R3 step 1 in the order slice,
    phase, seat, model, else None;
  - `log_verdict(text, exit_code) -> (verdict, line)` per R4 (named apart from `envelope.parse_verdict`, which reads
    the first line of a reply only; `log_verdict` reuses it per line);
  - `start(conn, slice, phase, seat, model, project_id, command, cwd, log, now) -> id`: inserts an open row in one
    `tx`; the id is `r-` plus 12 lowercase hex characters from `uuid.uuid4().hex`;
  - `finish(conn, run_id, ended_at, exit_code, verdict, line)`: updates that row in one `tx`;
  - `union_minutes(intervals) -> float`: total minutes covered by the union of `(start, end)` second pairs;
  - `report_data(conn, slice) -> dict` and `report_text(conn, slice) -> (rc, text)` per R6-R7.
  It imports only the standard library, `anjirlib.core.db`, `anjirlib.core.envelope` and `anjirlib.core.roster`, and
  never spawns a process.

  `anjirlib/core/seat_recorder.py` defines one public name:
  `run_seat(argv, slice, phase, seat, model, log, stdin=None, stdout=None, stderr=None) -> int` per R3 and R5;
  `None` streams mean `sys.stdin`, `sys.stdout`, `sys.stderr`. It opens its own connection with `db.connect()` and
  calls `seat_runs` for validation, verdict and rows.

### 3.3 `anjir seat-run`

- **R3** Usage: `anjir seat-run --slice SLICE --phase PHASE --seat SEAT --model MODEL --log PATH -- COMMAND
  [ARG...]`. All five options are required (argparse exits 2 when one is missing). The command is everything after
  the options; the arm removes one leading `--` element if present. The recorder's own lines (the start line of
  step 4, the end line of step 8 and every `anjir: seat-run` error line) and the log removal of step 3 are best
  effort: a failed write to standard output or standard error, or a failed removal, is ignored; it never changes
  the status the recorder returns (the 2 of steps 1-3, else the exit status of R5) and never stops the child from
  being started and waited for. `run_seat` then runs these steps in order:
  1. Validate, each failure printing `anjir: seat-run: <reason>` to stderr and returning 2 with no row, no log
     and no child: `invalid slice <v>` (SLICE_RE), `unknown phase <v> (one of spec, plan, develop, code-review,
     qa)`, `invalid seat <v>` (SEAT_NAME_RE), `invalid model <v>` (MODEL_RE), `no command` (empty command),
     `log directory missing: <dir>` (parent of `abspath(PATH)` is not a directory).
  2. Create the log with exclusive create (`open(path, "xb")`). `FileExistsError`: `log exists: <path>`, return 2.
     Other `OSError`: `log: <error>`, return 2.
  3. Connect and call `start` with `project_id` = `sessions.project_id(os.getcwd())` (F22), `command` = basename of
     the first command element, `cwd` = `os.getcwd()`, `log` = `abspath(PATH)`. On `OSError` or `sqlite3.Error`:
     remove the log file created in step 2, print `anjir: seat-run: database: <error>`, return 2 (invariant 3).
  4. Print `seat-run <id> start slice=<slice> phase=<phase> seat=<seat> model=<model> log=<abs log>` to stdout and
     flush.
  5. Start the child with `subprocess.Popen(command, stdin=<inherited stdin>, stdout=<log>, stderr=STDOUT)`, the
     current working directory and environment unchanged, and wait for it. Every `OSError` raised by the spawn or
     the wait is handled: `FileNotFoundError` gives exit code 127 and any other `OSError` (for example
     `PermissionError`, an exec format error or `NotADirectoryError`) gives exit code 126; in every such case the
     recorder appends `seat-run: <error>` to the log, the child counts as finished and steps 6-8 run, so the row
     is finished.
  6. Close the log, read it as UTF-8 with `errors="replace"`, and derive the verdict with `log_verdict(text,
     exit_code)` (R4).
  7. Call `finish` with `ended_at` = `time.time()`, the exit code (a negative Popen code for a signal is stored as
     is), the verdict and its line. On `OSError` or `sqlite3.Error` print `anjir: seat-run <id> not finished in
     database: <error>` to stderr and continue; the row stays open.
  8. Print `seat-run <id> end exit=<code> verdict=<verdict> minutes=<m.m>` to stdout, `m.m` being
     `(ended_at - started_at) / 60` with one decimal, and return the exit status of R5.
- **R4** Verdict (`log_verdict`): each line of the text is normalized: strip whitespace and the characters `*`,
  `` ` `` and `_` from both ends; if the result starts with `Verdict:` (case-insensitive), drop that prefix and
  strip the same characters and whitespace from the start again. A normalized line matching
  `^blocked\s*(?:\*\*)?\s*:` (case-insensitive) is `blocked`; otherwise `envelope.parse_verdict(line)` decides:
  `"ok"` gives `ok`, `"blocking"` gives `blocking`, `None` is no match (so `blocking: none`, `OKAY`, `not OK` and
  `OK, blocking: x` do not match, F21). The last matching line wins, so a brief echoed at the start of the log is
  overridden by the seat's final verdict. The stored line is the matching normalized line cut to 200 characters;
  no matching line gives verdict `none` and line None. A nonzero exit code (including 126, 127 and signal codes)
  gives verdict `error`, with the line of the rule above still stored.
- **R5** Signals and exit status: while the child runs, `SIGTERM`, `SIGINT` and `SIGHUP` received by the recorder
  are sent to the child and remembered; the recorder keeps waiting and then finishes the row. Each signal the
  recorder receives is sent to the child exactly once, also when it arrives before the child exists: a signal
  received while the child exists is sent on receipt, and a signal received before that is sent once right after
  the spawn, never a second time and never only the first of several. The signals are not masked around the
  spawn, because the child would inherit the mask (invariant 2). The recorder returns
  `128 + <signal>` when it received a signal or the child ended by a signal (Popen code `-<signal>`), else the
  child's exit code. Previous handlers are restored before `run_seat` returns. A recorder killed by `SIGKILL`
  leaves its row open; the report shows it as open. A terminal Ctrl-C on a foreground run reaches the child twice
  (accepted gap (b), §1).

### 3.4 `anjir metrics`

- **R6** Usage: `anjir metrics SLICE`. It joins the read-only command arm (F4). Invalid SLICE (SLICE_RE): stderr
  `anjir: metrics: invalid slice <v>`, exit 2. No rows, or a database without the `seat_runs` table (an old
  database opened read-only, F2): text `slice <slice>: no seat runs`, code 1. Only the missing `seat_runs` table
  (SQLite error text `no such table`) counts as no rows; any other database error (for example a locked or
  malformed database) is an error: `report_data` raises it and the text `slice <slice>: no seat runs` is not
  printed; the command arm reports it the way every anjir command reports a database error: standard error
  `anjir: <error>`, exit 1, empty standard output (no new exit code). Otherwise code 0 with the report below.
  `report_text` returns the text without a trailing newline; the arm prints it with `print`, so stdout ends with
  exactly one newline. Times use `time.strftime("%Y-%m-%d %H:%M", time.localtime(t))`; minutes use one decimal;
  `—` (U+2014) marks a missing value. The report, line by line:
  - `# Seat runs: <slice>`, blank line;
  - `Runs: <n> (open: <k>). Projects: <p>. First start: <min started_at>. Last end: <max ended_at or —>. Wall:
    <minutes or —> min. Times: <time.strftime("%Z")>.`, blank line; `<p>` is the number of distinct `project_id`
    values among the slice's rows, NULL counted as one value;
  - `## Per phase`, blank line, header `| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none |
    error | open |`, separator with ten `---` cells, one row per phase in `PHASES` order (zeros and `—` Wall min
    for a phase without finished runs), then a `total` row, blank line;
  - `## Per seat and model`, blank line, header `| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none |
    error | open |`, separator with eleven `---` cells, one row per existing (phase, seat, model) group ordered by
    phase in `PHASES` order, then seat, then model, blank line;
  - `## Runs`, blank line, header `| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line
    |`, separator with ten `---` cells, one row per run ordered by `started_at`, then id. An open run shows `—`
    for End, Min and Exit and `open` for Verdict. The verdict line is cut to 80 characters, `|` becomes `\|`, and
    NULL is an empty cell. The Runs table is the last line of the text.
- **R7** Durations: a run's minutes are `(ended_at - started_at) / 60`. "Active min" of a phase is
  `union_minutes` over its finished runs, so parallel runs count once (baseline method, F13); the `total` row's
  active minutes are the union over all finished runs. "Wall min" of a phase is `(max ended_at - min started_at) /
  60` over its finished runs, else `—`; the `total` row's Wall min equals the header Wall. "Min" per group is the
  sum of its finished runs' minutes. Header Wall is `(max ended_at - min started_at) / 60` over all runs when at
  least one run is finished, else `—`. Open runs count in Runs and open, never in minutes. The verdict columns
  count finished runs by verdict.

### 3.5 Facade

- **R8** `anjir.py` gains `import anjirlib.core.seat_runs as seat_runs` and `import anjirlib.core.seat_recorder as
  seat_recorder` beside the `context` import (F6), a `seat-run` subparser (five required options and `command` with
  `nargs=argparse.REMAINDER`), a `metrics` subparser (positional `slice`), a `seat-run` arm placed before the
  generic `try` block like `watch` (so the child's exit status is never remapped) that returns
  `seat_recorder.run_seat(...)`, and `metrics` added to the read-only arm, printing the text of
  `seat_runs.report_text` (stdout for code 0 and 1, stderr for 2) and returning its code. No other `anjir.py` line
  changes. No event row and no API operation are written for seat runs.

### 3.6 Process and retro

- **R9** `docs/process.md` gains one new section "Seat-run recording and data retro", numbered next after the
  last section at development start (§2.18 when PS has merged with §2.12-§2.17, F12). It states:
  - The PM starts every headless seat run through `anjir seat-run` with the slice's roadmap code in lowercase, the
    roster key of the seat doing the work (a fix run carries the fixer's seat key, not the reviewer's), the model
    id passed to the harness, and a log path under `.devrun/<slice>/`.
  - Phase is chosen by what the run does: spec author, BA and a spec amendment run at any later time are `spec`;
    plan author, plan review, dry run, and the re-run of code facts plus dry run before a written-ahead plan's
    first task (PS §2.3(d)) are `plan`; developer task runs are `develop`; code review, every fix run for a
    code-review finding and a rebase run are `code-review`; QA and every fix run for a QA finding are `qa`
    (baseline columns, F24).
  - The PM's own gates, commits, design reviews and any subagent the PM dispatches for its design review are not
    seat runs and are not listed.
  - Interactive seat work and every run started without the recorder are listed by the PM in the retro under
    "Unrecorded runs", one row each with seat, model, phase, start, end (taken from the run log or the review
    header, named as source), and reason.
  - A recorded run with a wrong phase, seat, slice or verdict (including accepted gap (a) of the threat model) is
    listed under "Unrecorded runs" by its id with the corrected values; rows are never edited.
  - A row left open by a killed recorder (R5) or a failed finish (R3 step 7) is listed by the PM under
    "Unrecorded runs" by its id.
- **R10** The same section states the retro rule. The PM writes `docs/reviews/<slice>-retro.md` from
  `docs/templates/retro.md`, pasting `anjir metrics <slice>` output verbatim, the slice commit list, the review
  records and the decision rows. For F12 and F13 the PM compares each baseline column of
  `docs/research/2026-09-30-phase-durations.md` (F10, F11 and F9 rows) with values derived from the report, with
  "Unrecorded runs" rows added and marked "not from seat_runs" (F26; spec and plan of F12 and F13 run before PX3
  exists): Spec+BA = `spec` Active min; Plan+review+dry run = `plan` Active min; Dev = `develop` Active min; QA =
  `qa` Active min; code-review rounds = Runs of the review seat's rows in phase `code-review`, review = their Min,
  fix = the sum of Min of all other seats' rows in phase `code-review`, wall = `code-review` Wall min; Wall = header
  Wall. Every developer-seat run, task or fix, appends one entry to `.devrun/<slice>/plan-ambiguities.md`, headed
  `Task <n>` or `Fix <review file> round <r>`, listing each ambiguity (plan line, ambiguity, how it was resolved) or
  the word `none`; the PM copies that file verbatim under "Plan ambiguities"; the developer seat writes no other
  retro text. `docs/templates/retro.md` (new) holds, in order: title line `# <SLICE> retro (pm report, <date>)`,
  pointer line `Rules: docs/process.md §<n>.` with the section number of R9, and the sections `## Outcome`,
  `## Seat-run data`, `## Unrecorded runs`, `## Commits`, `## Review trail`, `## Baseline comparison`,
  `## Process lessons`, `## Plan ambiguities`. `docs/templates/seat-brief.md` changes only its developer line of
  "Required checks" by appending that section number to the pointer; because "Required checks" is not copied into
  stored briefs (F25), the section also states that the PM names it in the task of every developer brief.

### 3.7 Tests and verification

- **R11** Two new test files, 16 test methods S1-S16 of §4, one each. `tests/test_seat_runs.py` holds the 10
  in-process cases S1-S8, S15 and S16; they call `anjirlib.core.seat_runs` or `anjir.main` in-process on the `Base`
  temporary database (F10), never spawn a process, and never import `seat_recorder`. `tests/test_seat_runs_process.py`
  holds the 6 process cases S9-S14; they run `sys.executable <repo>/anjir.py seat-run ...` as a subprocess with
  `ANJIR_DB` set to the test database, a log under the test's temporary directory, and child commands of the form
  `sys.executable -c <code>`. One exception: the S12 subtest for the ignored log-removal failure calls
  `anjirlib.core.seat_recorder.run_seat` in-process with `os.remove` patched to fail, because the removal
  cannot be made to fail from outside the recorder process. Report cases set `TZ=UTC` and call
  `time.tzset()`, restoring both afterwards. After
  PX3 the suite reports the base count plus 16 and `OK` (663 on the `9b85e6c` base; 686 on a base holding PS, which
  reports 670, F27, and no other slice).
- **R12** Mutation evidence per `docs/process.md` §2.3 as it stands at development start: `anjirlib/core/seat_runs.py`
  is class (a) and gets mutmut evidence with `paths_to_mutate = anjirlib/core/seat_runs.py` and
  `tests_dir = tests/test_seat_runs.py`; `anjirlib/core/seat_recorder.py` is class (b) (it spawns) and gets a manual
  mutation table in the plan, each row failing a named case of `tests/test_seat_runs_process.py`, with at least:
  signal forwarding removed, exclusive log create replaced by append, log removal on database failure removed,
  exit status of R5 replaced by 0, and stdin not passed to the child.

### 3.8 Live use and release

- **R13** From the task commit that ships R3 on, the PM starts every further PX3 seat run (developer tasks, code
  review, fixes, QA) through `python3 <worktree>/anjir.py seat-run` with `--slice px3`, recording into the live
  `state.db` (R1 migration rule applies from then on). The PX3 retro follows R10 and its "Seat-run data" section
  holds the `anjir metrics px3` output of those runs; runs before that commit are listed under "Unrecorded runs".
- **R14** PX3 releases through `sh scripts/release.sh VERSION PX3` (§2.10) with a minor VERSION chosen by the PM
  at merge and a CHANGELOG entry under `## [Unreleased]` written first; the PX3 roadmap row gets dates, branch,
  commits, PR and version; the retro and roadmap docs are the last commit in the slice PR.

## 4. Test cases

`tests/test_seat_runs.py` (in-process):

- S1 `log_verdict` with exit 0: `OK` ok; `OK with findings 1-2` ok; `**OK**` ok; `Verdict: OK` ok; `**Verdict:**
  OK` ok; `blocking: x` blocking; `**blocking:** x` blocking; `Verdict: blocking: x` blocking; `blocked: x`
  blocked; `` `blocked: y` `` blocked; `Blocked: z` blocked; `OKAY`, `not OK`, `blocking: none`, `OK, blocking: x`,
  empty text none with line None; text with `OK` then a later `blocking: late` gives blocking with line
  `blocking: late`; a 300-character verdict line is stored as 200; `OK` with exit 3 gives error with line `OK`.
- S2 `validate`: one valid tuple gives None; `Px3`, `px_3`, empty slice, phase `review`, seat `-x`, model with a
  space and a 101-character model each give their R3 reason; two failures report the first in R2 order.
- S3 `union_minutes`: pairs (0, 600), (300, 900), (1200, 1800) give 25.0; a nested pair adds nothing; empty gives
  0.0.
- S4 `start` then `finish`: the row fields equal the inputs (including `project_id`, and NULL when passed None),
  the id matches `^r-[0-9a-f]{12}$`, the open row has NULL end fields, the finished row has the given end fields.
- S5 `report_text` on fixture rows (two phases, two parallel overlapping `plan` runs, one open run, one run of each
  of the five verdicts, two `project_id` values): return code 0 and the whole text equal to the expected text
  written in the test from R6-R7, with no trailing newline.
- S6 `report_text` with no rows for the slice: `(1, "slice f12: no seat runs")`; the same on a database created from
  the pre-PX3 schema and opened read-only. Subtest: a query that fails with a database error other than the
  missing table raises that error instead of returning the `no seat runs` text.
- S7 Runs table cell rules: a verdict line with `|` and 120 characters appears escaped and cut to 80; an open run
  shows `—`, `—`, `—`, `open`.
- S8 only open runs: Last end `—`, Wall `—`, every Active min `0.0`, every Wall min `—`, Runs and open counted.
- S15 `anjir.main(["metrics", "px3"])` prints the report followed by one newline and returns 0; `metrics Bad`
  returns 2 with the R6 message on stderr; `metrics f99` returns 1.
- S16 a database built from `SCHEMA` without the `seat_runs` statements gains the table and index on
  `connect()`; existing rows in `sessions` survive.

`tests/test_seat_runs_process.py` (subprocess):

- S9 child prints `working` and `OK`, exits 0: recorder exit 0; stdout is exactly the start line and the end line
  of R3 with `verdict=ok`; the log holds the child output; the row is finished with exit 0, verdict `ok`, command
  = basename of `sys.executable`, cwd and absolute log path, and `project_id` equal to `sessions.project_id(<the
  recorder's cwd>)`. Subtest: with the recorder's standard output closed by its reader before the start line, a
  child that exits 3 still runs, the recorder exits 3 and the row is finished with exit 3.
- S10 child prints `blocking: finding 1` and exits 0: verdict `blocking`, exit 0. Child prints `blocked: missing
  input` and exits 0: verdict `blocked`. Child prints `OK` and exits 3: recorder exit 3, verdict `error`, line `OK`.
- S11 command `/nonexistent/x`: exit 127, row verdict `error`, the log names the error. A non-executable file as
  command: exit 126. Subtest: an executable file that is not a program (no interpreter line, junk content) as
  command: exit 126, the log names the error, the row is finished with verdict `error`.
- S12 input errors, each exit 2, no row, and no sentinel file written by the child: slice `Bad`, phase `review`,
  seat `-x`, model `a b`, empty command, missing log directory, existing log (content unchanged), and `ANJIR_DB`
  pointing at a directory (the created log is removed). Subtest: a failed log removal after a database error is
  ignored: return 2 and the `database:` message on standard error; this subtest calls
  `anjirlib.core.seat_recorder.run_seat` in-process with `os.remove` patched to fail (R11 exception).
- S13 argument and stdin pass-through: with `--` before the command, the child receives exactly its arguments
  (`a b`, `--x`, `-- y`) and echoes the recorder's stdin text into the log.
- S14 the child writes a marker file from its `SIGTERM` handler and exits by the signal; after the start line the
  test sends `SIGTERM` to the recorder: recorder exit 143, marker present, row finished with exit_code -15 and
  verdict `error`.

## 5. Assumptions

- A1 PS merges before PX3 development, so the new process section is §2.18 and §2.3 contains the mutmut rule (F12).
  If not, R9's "next after the last section" rule and R12's "§2.3 as it stands" rule still decide both.
- A2 mutmut 3.8.0 mutates `anjirlib/core/seat_runs.py` with `tests/test_seat_runs.py` as `tests_dir` (in-process
  only, R11), matching the pilot setup of row "mutmut pilot result". S15 imports `anjir.py`; the metrics arm spawns
  nothing (F4). Verify at development: `uvx --python 3.12 --with pytest mutmut==3.8.0 run` in the scratch copy of PS
  §2.3(a) finishes its stats step.
- A3 Opening the live `state.db` with the PX3 worktree code (R13) only adds the `seat_runs` table and index;
  released anjir code never reads that table (F17). Not tested against the live file in this seat.
- A4 "Every seat run" in intent row 4 (`docs/intent/px.md`) is read as every headless seat run the PM starts; the
  baseline measured headless runs only (F13). Interactive seat work is listed under "Unrecorded runs" (R9).
- A5 Two projects rarely share one `state.db` under the same slice code, so an unfiltered report is enough until
  Seat/Occupancy defines multi-project use; the `Projects: <p>` count (R6) exposes a merge. Unverified in this
  seat: how many projects write the live `state.db`; check with
  `sqlite3 ~/.anjir/state.db "SELECT COUNT(DISTINCT project_id) FROM sessions"`.

## 6. Acceptance criteria

- **AC1** (R1) Reading `anjirlib/core/db.py` shows the two statements of R1 after `lineages` and no new
  `MIGRATIONS` entry; S16 passes.
- **AC2** (R2) Reading `anjirlib/core/seat_runs.py` and `anjirlib/core/seat_recorder.py` shows exactly the public
  names of R2 with their signatures; `git grep -n -E "SEAT_NAME_RE|envelope\.parse_verdict|subprocess|Popen" --
  anjirlib/core/seat_runs.py` shows `roster.SEAT_NAME_RE` and `envelope.parse_verdict` and no `subprocess` or
  `Popen`.
- **AC3** (R3, R4, R5) `env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests -p
  'test_seat_runs*.py' < /dev/null` prints `Ran 16 tests` and `OK` (S1, S2, S4, S9-S14 cover R3-R5).
- **AC4** (R6, R7) The same command passes S3, S5-S8 and S15; reading `anjirlib/core/seat_runs.py` against R6-R7
  finds the stated formats, order and duration rules.
- **AC5** (R8) `git diff <base>..HEAD -- anjir.py` shows only the two imports, the two subparsers and the two arms
  of R8.
- **AC6** (R9, R10) Reading `docs/process.md` shows the new section with every item of R9 and R10; reading
  `docs/templates/retro.md` shows the title, pointer and sections of R10 in order; `git diff <base>..HEAD --
  docs/templates/seat-brief.md` changes only the developer line.
- **AC7** (R11) The PM gate (`sh scripts/gate.sh px3 SCRATCH HEAD <base count + 16>`, or the unittest discover
  command in a fresh clone if the gate script is absent) on the final PX3 commit reports the R11 count and `OK`;
  `git grep -n -E "subprocess|seat_recorder" -- tests/test_seat_runs.py` prints nothing.
- **AC8** (R12) The developer's mutmut record `.devrun/px3/facts/mutmut-seat-runs.txt` shows 0 survivors or a
  justification per survivor accepted by the code-review seat, and the plan's manual mutation table for
  `seat_recorder.py` shows each R12 mutation failing its named test.
- **AC9** (R13) Reading `docs/reviews/px3-retro.md` shows "Seat-run data" with `anjir metrics px3` output holding
  at least one `develop`, one `code-review` and one `qa` run, and "Unrecorded runs" listing the earlier runs with
  seat, model, phase, start, end, source and reason.
- **AC10** (R14) After `sh scripts/release.sh VERSION PX3`, `grep -n '^version' pyproject.toml` shows a version
  one minor step above the previous release, the top CHANGELOG heading names it, and the PX3 roadmap row ends
  with it.
- **AC11** (R1, R8) `git diff --stat <base>..HEAD -- scripts/containment.sh scripts/release.sh scripts/ownership.py
  scripts/verify_frozen_items.py tests/support.py hooks anjirlib/api` prints nothing, and `python3
  scripts/verify_frozen_items.py` prints `OK` (invariants 1 and 4).

`<base>` is the commit PX3 development starts from (master after PS and PR1 merge), recorded by the PM in the
plan.

## 7. Open questions

None for the user. The user delegated spec decisions to the PM (`docs/intent/px.md`, 22:46 and 22:48 entries).
BA finding 3 (spec and plan durations of F12 and F13) is decided by the PM row "PX3 spec rev 1 BA (`blocking`) pm
answer to finding 3" (option (b), F26) and carried in §1, R9 and R10. BA finding 7's question (report per
project) is a design choice decided in §2 with A5.

## 8. Self-review and traceability (revision 1.1)

- Placeholders: none; `<base>`, `<n>` and VERSION are values fixed at development or merge by named rules
  (§2.10, R9, AC notes), not open design.
- Consistency: phases in R2, R6, R9 and S2 match; verdict values `ok`, `blocking`, `blocked`, `none`, `error` match
  in R1, R4, R6 (column order), S1, S5 and S10; test count 16 = 10 in-process (S1-S8, S15, S16) + 6 process
  (S9-S14) in R11, §4 and AC3; exit statuses in R3, R5 and S9-S14 match; invariant 2 names the R5 exception;
  `report_text` has no trailing newline in R6, S5 and S6, and the arm's `print` adds one (S15); `start` takes
  `project_id` in R2, R3 and S4; module split in §2, R2, R8, R11, R12, AC2 and AC8 agrees; names
  `seat_runs`/`seat-run` never collide with R1 `runs`/`anjir run` (F7, F17).
- Scope: one plan; code in two new modules, one schema statement pair and the facade; docs in one process section
  and two templates.
- Ambiguity: verdict rule, report layout, sort orders, duration formulas, phase mapping, baseline derivation and
  exit statuses are stated exactly; the section number depends only on the process file at development start
  (A1).
- Traceability by hand: R1 AC1, AC11; R2 AC2; R3 AC3; R4 AC3; R5 AC3; R6 AC4; R7 AC4; R8 AC5, AC11; R9 AC6;
  R10 AC6; R11 AC7; R12 AC8; R13 AC9; R14 AC10. Every R has an AC and every criterion names only R1-R14. Intent
  points (`docs/intent/px.md` "The 13 points"): point 4 AC1, AC3, AC4; point 9 AC6, AC9. `scripts/traceability.py`
  does not exist on this branch (PS ships it); the plan author runs it once PS is merged.

## Change log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1.1 | BA 1 (blocking): R4 missed `blocking:` | §2 choice "Two block verdicts"; R1, R4, R6 (columns), S1, S10 | F21 (`envelope.py:37-52`); BA count of 29 `blocking:` review files; `docs/process.md:40` |
| 1.1 | BA 2 (blocking): mutmut `tests_dir` held subprocess cases | §2 ownership and choice "Two modules"; R2 split into `seat_runs.py`/`seat_recorder.py`; R8, R11, R12; A2; AC2, AC3, AC7, AC8 | F27 (PS §2.3 per-module classes); `docs/decisions.md` row "mutmut pilot result" |
| 1.1 | BA 3 (blocking): F12/F13 spec and plan not measurable | §1 outcome; R9 "Unrecorded runs" fields; R10 comparison; §7 | F26 (`docs/decisions.md:141`, pm option (b)) |
| 1.1 | BA 4: stale PS count 668 | R11 | F27 (PS R18: 670) |
| 1.1 | BA 5: invariant 2 vs R5 | §1 invariant 2 | R5 text |
| 1.1 | BA 6: trailing newline conflict | R6, R8, S5, S15 | R6 rev 1 vs S6 rev 1 |
| 1.1 | BA 7: no `project_id` | §2 choice; R1, R2, R3 step 3, R6 header, S4, S5, S9; A5 | F22, F23; decided as design choice (report unfiltered, count shown) |
| 1.1 | BA 8: column change after R13 start | R1 last sentence, R13 | F23 (`db.py:71` comment) |
| 1.1 | BA 9: baseline code-review columns not derivable | R6 `Wall min` column, R7, R9 fixer seat key, R10 derivation | F24 |
| 1.1 | BA 10: four unmapped cases | R9 phase mapping and PM-work bullet | F24 (F9 amendment in Spec+BA, F7 rebase in fix); PS §2.3(d) |
| 1.1 | BA 11: misrecorded runs uncorrectable | R9 last bullet; §1 failure model | threat model (rows never edited) |
| 1.1 | BA 12: unittest `OK` counted as verdict | §1 accepted gap (a); R9 correction route | A last-N-lines rule does not help: unittest `OK` is itself near the log end |
| 1.1 | BA 13: "every seat run" narrowed | A4; R9 interactive bullet | F13 |
| 1.1 | BA 14: ambiguity file rules | R10 (entry per developer-seat run, `none`, brief pointer) | F25 (`decisions.md:94` item 4) |
| 1.1 | BA 15: intent-point traceability | §8 | `docs/intent/px.md` "The 13 points" heading |
| 1.1 | BA 16: `parse_verdict` name clash | R2 `log_verdict(text, exit_code)` reusing `envelope.parse_verdict` per line; R4 | F21 |
| 1.1 | BA 17: double Ctrl-C | §1 accepted gap (b); R5 | PM runs headless seats in the background; a new session would detach the child from the terminal stdin it must inherit (invariant 2) |
| 1.2 | A (cr-1 1, major): a spawn `OSError` other than the two named left the row open | R3 step 5; S11 subtest | `.devrun/px3/facts/cr-1.md` finding 1 (reproduced by the reviewer: exec format error and `NotADirectoryError` give a traceback and an open row); decision row "PX3 code review round 1" (A) |
| 1.2 | B (cr-1 2, fp-1 2): a failed write of the recorder's own lines, or a failed log removal, changed the status or stopped the child | R3 intro (best-effort sentence); S9 subtest | cr-1 finding 2 (start line reproduced: `BrokenPipeError`, exit 120, child never started; end line by reading); fp-1 finding 2 (by reading); decision row (B) |
| 1.2 | C (cr-1 3, fp-1 1): every database error reported as `no seat runs` | R6; S6 subtest | cr-1 finding 3 and fp-1 finding 1 (both by reading `seat_runs.py`); decision row (C) |
| 1.2 | D (cr-1 4, fp-1 3): a signal could reach the child twice, or a second early signal not at all | R5 | cr-1 finding 4 and fp-1 finding 3 (both by reading; window not observable by a test, plan "Untestable" note); decision row (D), including the rejected masking alternative |
| 1.2 | F (cr-1 6): no rule for a row left open | R9 new bullet | cr-1 finding 6; decision row (F) |
| 1.2 | cr-2 1 (minor): the delivered handler also covers an `OSError` from the wait | R3 step 5 ("raised by the spawn or the wait") | `.devrun/px3/facts/cr-2.md` finding 1 (by reading `seat_recorder.py:84-92`; no realistic wait failure found by the reviewer); decision row "PX3 round 2" |
| 1.2 | cr-2 2 (minor): "a failed removal is ignored" had no test case | S12 subtest; R11 (one in-process exception: the subtest calls `run_seat` with `os.remove` patched) | cr-2 finding 2 (`dev-f1.md:695`: reverting the guard failed no test); decision row "PX3 round 2" (fix task F3); the removal cannot be made to fail from outside the recorder process |
| 1.2 | cr-2 3 (minor): status and message of `anjir metrics` for any other database error not stated | R6 (standard error `anjir: <error>`, exit 1, empty standard output; no new exit code) | cr-2 finding 3 (reviewer probe: `ANJIR_DB` holding a file that is not a database gives exit 1, empty standard output, standard error `anjir: file is not a database`); decision row "PX3 round 2" |
| 1.2 | cr-2 4 (minor): two lines of 1.2 wider than the file's 119 columns | R3 step 5 and R6 re-wrapped | cr-2 finding 4 (122 and 156 characters) |
