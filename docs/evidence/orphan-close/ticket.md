# ORPHAN-CLOSE ticket (short ticket path, `docs/process.md` §2.23)

User decision 2026-11-07 07:47 WIB (AskUserQuestion, R3.1 Task 13 PM gate error): "Slice kecil: tool tutup": a
recorded command closes a seat run whose process died without an end row, instead of a hand-written ledger edit.

## Why (plain words)

The R3.1 Task 5 developer run `r-982e596517c0` was killed by the 2026-11-05 ~05:40 WIB host crash. Its
`seat_runs` row has no `ended_at`, so it stays `active` forever. `scripts/containment.sh` (spec §12 exit
precedence, `anjirlib/core/seat_reports.py`: an active row gives exit 2) therefore returns `error` for every PM gate
of slice r3-1 (`.devrun/r3-1/facts/gate-2ba4fa918a4c-1.txt`), and moving the `run-start` stamp cannot help because
the window query also selects every row with `ended_at IS NULL`. No command can close such a row today;
`seat_runs.stale_open_runs` only reports it.

## Contracts

C1. New subcommand `anjir seat-run-close RUN_ID --reason TEXT`. `--reason` is required, stripped, 1-200
characters, one line. Exit 0 on success, exit 2 on any refusal, with one stderr line naming the rule. A refusal
writes nothing.

C2. Refusals, checked in this order against the row as read inside the write transaction:
(1) `unknown-run`: no row with that id; (2) `already-ended`: `ended_at` is not null; (3) `refused-row`: the row is
a recorder refusal row (it never ran a child); (4) `too-recent`: `started_at` is not strictly older than
`RUN_WINDOW` (24 h) before now, the same bound `stale_open_runs` uses; (5) `process-alive`: `runner_pid` or
`leader_pid` names a live process whose start time matches the stored start (`leader_started_at` for the leader;
use the repository's existing pid/start-time comparison where one exists, and treat a live pid whose start time
cannot be read as alive). A pid that is dead, or alive with a different start time (reused), does not refuse.

C3. On success, in one transaction: `ended_at` = now, `exit_code` = NULL, `verdict` = `error`, `verdict_line` =
`orphan closed: <reason>`. No other column changes. The close emits the same run-close event a normal end emits
(where the recorder emits one), with verdict `error` and the reason, so the competence standing and `anjir
metrics` see it as an error run rather than a success. stdout prints one line: `seat-run <id> closed orphan
started=<UTC ISO> reason=<reason>`.

C4. Containment needs no change: a closed row is ended, so it follows the existing precedence (exit 1 or 0 by
backend and self-test). A test pins this on a fixture shaped like `r-982e596517c0` (mac-seatbelt, self-test
pass, marker null, denied rows present): before the close the window is `error` (exit 2), after it `pass`.

C5. Docs: `docs/reference.md` synopsis, refusal list and output line next to `anjir seat-run`; `docs/process.md`
§2.16: after a host crash the PM closes each orphaned run of the slice with `anjir seat-run-close` before the gate
and records the run id and reason in the gate evidence. `CHANGELOG.md` entry under Unreleased.

## Files

`anjirlib/core/seat_runs.py` (close function), the CLI module that registers `seat-run` (new subcommand),
`tests/test_seat_run_close.py` (new), `docs/reference.md`, `docs/process.md` (§2.16 sentence only), `CHANGELOG.md`.
No schema change.

## Tests to pass

- Each refusal (unknown, already ended, refusal row, 23 h 59 min old, live runner pid with matching start, live
  leader pid with matching start, live pid with unreadable start) exits 2, names its rule, and leaves the row
  byte-identical.
- A dead pid and a reused pid (live, different start) close the row: the four columns as in C3, other columns
  unchanged, the stdout line exact.
- `--reason` missing, empty, whitespace-only, 201 characters, or with a newline is refused before any write.
- C4 containment fixture: `error` before, `pass` after.
- The close event (if the recorder emits one at a normal end) is written once with verdict `error`.
- Full Python suite green (pm, fresh clone); mutation pass on the close function (developer, §2.3(a)).

Release: minor (new subcommand), through the release tool (§2.10).
