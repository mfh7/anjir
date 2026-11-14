blocking: the runner_pid liveness check (C2(5)) compares the long-lived runner daemon against the leader's start, so a live genuine runner never refuses and its test uses an impossible fixture

# ORPHAN-CLOSE code review 1 (code-reviewer, strict)

Change reviewed: `3eec96b..319199c` (clone of `orphan-close` at `319199c`).

## Commands run

All in `/private/tmp/pm-oc-cr1/clone`, `< /dev/null`:

```
python3 -B -m unittest discover -s tests -t tests -p test_seat_run_close.py   -> Ran 18 tests in 0.384s  OK
python3 -B -m unittest discover -s tests -t tests -p test_seat_runs.py        -> Ran 19 tests in 0.447s  OK
python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py      -> Ran 34 tests in 83.056s OK
python3 -B -m unittest discover -s tests -t tests -p test_seat_reports.py     -> Ran 13 tests in 2.061s  OK
python3 -B -m unittest discover -s tests -t tests -p test_competence.py       -> Ran 184 tests in 40.176s OK
python3 -B -m unittest discover -s tests -t tests -p 'test_cli*.py'           -> Ran 39 tests in 10.629s OK
```

Probe (my own script under TMPDIR, `$TMPDIR/oc-probe/probe_runner.py`, using the test's `Base`/`add_run`
against a temporary ledger; no repository file changed): row with `runner_pid = os.getpid()` (a live process, the
same one that "wrote" the row), `started_at = runner start + 30 s`, `leader_started_at = started_at + 2 s`,
`leader_pid = NULL`, `now = started_at + 25 h`:

```
python3 -B $TMPDIR/oc-probe/probe_runner.py /private/tmp/pm-oc-cr1/clone < /dev/null
Ran 1 test in 0.022s
OK
PROBE code 0 out seat-run r-orphan closed orphan started=2026-11-07T01:05:30Z reason=probe err None verdict error
```

The genuinely live runner did not refuse; the row was closed as `error`.

## Findings

### F1 (blocking): `runner_pid` is compared against `leader_started_at`, so a live runner can never refuse

Evidence:
- `anjirlib/core/seat_runs.py:327-331` passes the same `stored = leader_started_at` to `_live_identity` for both
  `runner_pid` and `leader_pid`; `_live_identity` (`seat_runs.py:291-313`) returns "not alive" when the live start
  differs from the stored start by more than `_same_start`'s 1 s tolerance (`seat_runner.py:226-231`).
- `runner_pid` is `os.getpid()` of the runner daemon (`seat_runner.py:1588`, `1733`, `2535`), a long-lived
  process that serves each run on a thread (`seat_runner.py:2338ff`, `threading.Thread(target=_serve_connection`).
  It started before the row and before the leader child, whose start is what `leader_started_at` stores
  (`seat_runner.py:1801-1807`). So for any real row the live runner's start differs from `leader_started_at` by far
  more than 1 s, and ambiguity resolution 1 classifies the genuine runner as a "reused pid" that does not refuse.
  The `runner_pid` half of C2(5) is dead in practice. The probe above shows the result: a live runner, exit 0, the row
  closed.
- Test gap: `tests/test_seat_run_close.py:85-88` (`test_live_runner_pid_with_matching_start_refuses`) builds the
  impossible fixture `leader_started_at = _start_epoch(runner_pid)`. That only passes because of the wrong
  comparison, and the realistic case is never tested. `test_reused_runner_pid_with_different_start_closes`
  (`:144-147`) pins the wrong behaviour: a live runner whose start is earlier than the leader's must not close.
  Mutation M7's "killed" result relies on these same fixtures.

Harm: C2(5) exists to stop the close of a run whose process may still own the row. A run older than 24 h whose
leader has exited (or has no `leader_pid` yet), while the runner thread is still doing completion, marker probe or
final ingestion (spec §8, `_close_run` at `seat_runner.py:833`), is closed as `error`. The runner's later
`_close_run` UPDATE (no `ended_at IS NULL` guard) then overwrites it, and competence events can be written twice.
The brief names this as data harm ("a live run closed").

Proposed fix: judge the runner against a start it really has. The repository stores no runner start, but the row's
`started_at` is written by the runner itself, so a genuine runner started at or before `started_at`, and a pid
reused after a crash started after it. For `runner_pid`: dead → no refusal; live with an unreadable start →
refuse; live with `live_start <= started_at + tolerance` → refuse (`process-alive`); live with a later start →
reused, no refusal. Keep `leader_pid` against `leader_started_at` with `_same_start`, as it is now. Record the
changed resolution in `plan-ambiguities.md`, and update `docs/reference.md:619-621`, which currently says both pids
are compared with `leader_started_at`. Replace the two runner tests with realistic fixtures: a live runner whose
start is before `started_at` while `leader_started_at` is later refuses; a live runner pid whose start is after
`started_at` closes. Pass `now = started_at + 25 h` so the window rule does not interfere. Re-run the M5/M7
mutations on the new branch.

### F2 (minor): `competence.machine_id` is called inside the write transaction

Evidence: `seat_runs.py:359-361` calls `competence.machine_id(conn)` inside `with db.tx(conn)`. The function's
docstring (`competence.py:115-118`) says "Call it before the write transaction opens", and `_close_run`
(`seat_runner.py:841-846`) does that. The developer's reason (a refusal must not create the machine-id file) is
valid, and nothing breaks: it is file I/O under `BEGIN IMMEDIATE`, held briefly. Proposed fix: either run the
refusal checks in a read, then create the machine id, then re-check inside the write transaction, or keep the
current order and add a comment that this deliberately departs from the `machine_id` docstring.

### F3 (minor): `close_wants_events` is read outside the write transaction

Evidence: `seat_runs.py:350`. It only reads `phase/seat/actor/stack/tier`, which the close never changes, so this
is harmless. It does differ from the docstring's claim that the checks use "the row as read inside the write
transaction". No change needed beyond a note.

### F4 (minor): the run-close event does not carry the reason

C3 says the event goes out "with verdict `error` and the reason". Ambiguity resolution 4 keeps the normal event
shape (minutes only) and stores the reason in `verdict_line`. I accept this: the reason is in the ledger and the
event is the same one a normal end emits. Note it for the PM.

### Ambiguity resolutions 2-4

- 2 (any `\n`/`\r` refuses, padded single line stripped): consistent with C1; tested (`test_seat_run_close.py:105-116`).
- 3 (only `kind='refusal'` is `refused-row`; `pm-session` may be closed): consistent with C2(3).
- 4: see F4.

## Checked and correct

- Refusal order unknown → already-ended → refused-row → too-recent → process-alive, read inside `BEGIN IMMEDIATE`
  (`seat_runs.py:316-332`, `db.py:634-641`). A refusal returns inside the transaction, which commits with no
  writes; the row stays byte-identical (`assert_refused`).
- The strict 24 h bound matches `stale_open_runs` (`seat_runs.py:323`, `:194-198`); the boundary is tested at
  exactly 24 h and at 23 h 59 min.
- The UPDATE touches only the four C3 columns (`seat_runs.py:355-356`), pinned by the changed-column-set
  assertion (`test_seat_run_close.py:125-126`). The stdout line is exact; CLI exit 0/2.
- The reason is validated before any DB access, and the CLI defers `--reason` presence to the close function.
- C4 containment fixture: `error`/exit 2 before, `pass`/exit 0 after.
- One competence event is written, `result` `neutral`; a second close refuses with `already-ended`.
- Docs: reference section, the §2.16 sentence and the CHANGELOG Unreleased entry are present (except the F1 wording).

OK/blocking: blocking (F1).
