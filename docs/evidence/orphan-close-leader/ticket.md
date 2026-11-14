# ORPHAN-CLOSE-LEADER ticket (short ticket path, `docs/process.md` §2.23)

User decision 2026-11-08 ~08:25 WIB (AskUserQuestion, LANE-PRUNE part A PM gate error): "Fix close rule dulu":
`anjir seat-run-close` must be able to close a run whose child process is provably gone, without waiting 24 h.

## Why (plain words)

The pm stopped GLM plan-review run `r-688188288977` (2026-11-08 05:31 WIB, wrong brief, exit 143). The leader
process (pid 6421) is dead, but the row has no `ended_at`, so the LANE-PRUNE gate's containment step gives exit 2
(`.devrun/lane-prune/facts/gate-5e71434aa86f-1.txt`). `anjir seat-run-close` refuses it twice over:
(1) `too-recent`: the 24 h `RUN_WINDOW` bound; (2) `process-alive`: `runner_pid` (6620) is the shared
`seat_runner --serve` daemon, started 2026-11-06 and still serving other runs, so the run would stay refused after
24 h as well. The ORPHAN-CLOSE design (`docs/evidence/orphan-close/ticket.md`) assumed a host crash, where the
runner dies too. A run stopped by the pm while the daemon lives cannot be closed at all today.

## Contracts

C1. The child's liveness decides when it is recorded. When the row has a `leader_pid`:
(a) a live `leader_pid` whose start matches `leader_started_at` (the existing `_live_identity` rule) refuses
`process-alive`, as today;
(b) otherwise (leader dead, or the pid reused with a different start) the run is closable once its
`started_at` is strictly older than `LEADER_GRACE` = 60 s before now, else `too-recent` (the explanation names the
60 s bound); `runner_pid` liveness is not checked, because the runner is the shared daemon and its life says
nothing about this run;
(c) the 24 h `RUN_WINDOW` bound does not apply.

C2. When the row has no `leader_pid` (NULL), the rules stay exactly as today: `too-recent` against `RUN_WINDOW`,
then `process-alive` on `runner_pid` (with `started_at`, `at_or_before=True`).

C3. Refusal order stays: `unknown-run`, `already-ended`, `refused-row`, `too-recent`, `process-alive`. Success
writes the same four columns, event and stdout line as today (ORPHAN-CLOSE C3). No schema change.

C4. Containment needs no change. A test pins the new case on a fixture shaped like `r-688188288977`
(mac-seatbelt, self-test pass, marker null, denied rows present, `runner_pid` = a live process started before the
row, `leader_pid` dead, started 3 h before now): `seat-run-close` closes it, and the window's containment goes from
`error` (exit 2) before to `pass` after.

C5. Docs: `docs/reference.md` `anjir seat-run-close` refusal list states C1/C2; `docs/process.md` §2.16 sentence
covers "after a host crash or after the pm stops a run"; `CHANGELOG.md` entry under Unreleased.

## Amendment 1 (pm, after code review 1)

Code review 1 was OK with four minor findings; the pm closes all four as amendments inside this ticket's intent:
a run is closable only when it is provably gone.

C6. In the leader branch of `_orphan_refusal`, a row whose `process_group` is not NULL refuses `process-alive`
while `os.killpg(pgid, 0)` shows a live member (`ProcessLookupError` means gone; `PermissionError` means alive).
The explanation names the process group. A NULL `process_group` is judged by the leader rule alone.

C7. `_close_run`'s update is conditional on `ended_at IS NULL`. A normal end never overwrites an orphan close, and
when the update matches no row it writes no competence event either.

C8. When `_start_epoch(proc.pid)` fails at spawn, `seat_runner` stores `leader_started_at` = NULL instead of
`_now()`, so a live leader with no stored start is judged alive by `_live_identity`.

Code review 1 finding 4: the grace comment at `seat_runs.py` now reads "strict, like the 24 h window".

## Files

`anjirlib/core/seat_runs.py` (`_orphan_refusal`, a `LEADER_GRACE` constant), `tests/test_seat_run_close.py`,
`docs/reference.md`, `docs/process.md` (§2.16 sentence only), `CHANGELOG.md`.

## Tests to pass

- Leader recorded and dead, runner alive (live pid started before the row), started 3 h ago: closes; the four
  columns as ORPHAN-CLOSE C3, stdout line exact.
- Leader recorded and dead, started 59 s ago: `too-recent` naming 60 s, row byte-identical; exactly 60 s ago:
  `too-recent` (strict bound); 61 s ago: closes.
- Leader recorded with a live pid and matching start, any age: `process-alive`.
- Leader recorded, live pid with a different start (reused): closes.
- Leader recorded, live pid whose start cannot be read: `process-alive` (as today).
- Leader NULL: every existing refusal test (23 h 59 min, exactly 24 h, live runner) keeps its result unchanged.
- C4 containment fixture: `error` before, `pass` after.
- Leader recorded, `process_group` live (a real child started in its own session): `process-alive`, and the
  explanation names the group; the child is ended in cleanup.
- Leader recorded, `process_group` gone: closes.
- Leader recorded, `process_group` NULL: the leader rule alone decides (dead leader closes, live leader refuses).
- Leader recorded, live pid whose start is 100 s later than `leader_started_at`, started 61 s ago: closes (the
  exact-start rule, not `at_or_before=True`).
- An orphan-closed row keeps its four columns and its single competence event after a normal `_close_run`.
- Spawn with `_start_epoch` raising: `leader_started_at` is NULL, and `seat-run-close` then refuses
  `process-alive` for that live leader.
- All existing `tests/test_seat_run_close.py` cases pass unchanged except those whose fixture records a dead
  leader and relied on `too-recent` or a live runner; any such case is listed and changed to state the new rule.
- Full Python suite green (pm gate, fresh clone); mutation pass on `_orphan_refusal` (developer, §2.3(a)).

Release: patch (a refusal rule of an existing command changes; no new command), through the release tool (§2.10).
