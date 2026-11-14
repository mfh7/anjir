OK

# ORPHAN-CLOSE code review 2 (code-reviewer, strict)

Change reviewed: fix 1 `f200a29..f7e9119`, plus the whole change `3eec96b..f7e9119` (clone of `orphan-close` at
`f7e9119`).

## Commands run

All in `/private/tmp/pm-oc-cr2/clone`, `< /dev/null`:

```
shasum -a 256 anjirlib/core/seat_runs.py
  08cb68f1e5633a0109056d7d372ea839ba02cc8dcffb4171ddca5074ef6d5ec1  (matches the sha256 in .devrun/orphan-close/mutations.md)
python3 -B -m unittest discover -s tests -t tests -p test_seat_run_close.py  -> Ran 18 tests in 0.304s   OK
python3 -B -m unittest discover -s tests -t tests -p test_seat_runs.py       -> Ran 19 tests in 0.647s   OK
python3 -B -m unittest discover -s tests -t tests -p test_seat_reports.py    -> Ran 13 tests in 3.405s   OK
python3 -B -m unittest discover -s tests -t tests -p 'test_cli*.py'          -> Ran 39 tests in 18.813s  OK
python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py     -> Ran 34 tests in 112.204s OK
python3 -B -m unittest discover -s tests -t tests -p test_competence.py      -> Ran 184 tests in 47.898s OK
```

Mutation probe (python driver; original bytes saved to TMPDIR `oc-cr2-seat_runs.orig`, written back in a
`finally`): in `_live_identity`, `return float(live) <= float(stored_start) or seat_runner._same_start(stored_start,
live)` → `return float(live) <= float(stored_start)` (tolerance removed):

```
['Ran 18 tests in 0.349s', '', 'OK']      -> survived (see F2-new below)
restored sha256 08cb68f1e5633a0109056d7d372ea839ba02cc8dcffb4171ddca5074ef6d5ec1 (matches); git status --short: clean
```

## Round 1 findings

### F1 (round 1, blocking): closed

- `anjirlib/core/seat_runs.py:336-340`: `runner_pid` is now judged against the row's `started_at` with
  `at_or_before=True`; `leader_pid` stays judged against `leader_started_at` with `_same_start` (`:341-343`).
- `_live_identity` (`seat_runs.py:291-326`): dead → False; live with unreadable start → True (fail closed); no
  stored start → True; `at_or_before`: `live <= started_at` or within `_same_start`'s 1 s → refuse, a later start →
  reused, no refusal. This matches the fix brief exactly.
- The premise holds in the code: every writer of `runner_pid` is the runner process itself and sets `started_at`
  from its own `_now()` (`seat_runner.py:1108`, `1234`, `1588`, `1733`, `2535` with `started = _now()` at `2571`).
  `_start_epoch` reads `ps -o lstart` truncated to the second (`seat_runner.py:~215-224`), so a genuine runner's
  read start is never later than its true start, which is before `started_at`.
- Tests: `test_live_runner_pid_started_before_row_refuses` (`tests/test_seat_run_close.py:85-90`) uses the
  realistic fixture round 1 asked for (runner start, `started_at = start + 30 s`, `leader_started_at = started_at +
  2 s`, `now = started_at + 25 h`); this is the round 1 probe scenario, and it now refuses `process-alive`.
  `test_reused_runner_pid_started_after_row_closes` (`:146-150`) pins a later-started pid as reused.
- Mutation M16 (the old comparison against `leader_started_at`) is recorded as killed by both tests; by reading,
  that is correct (the refusing test's `leader_started_at` is 32 s after the live start, and the closing test has
  `leader_started_at` NULL, which would fail closed). M5/M7 rows were updated.
- `docs/reference.md:619-623` and resolution 1 of `.devrun/orphan-close/plan-ambiguities.md` describe the new rule
  correctly.

### F2 (round 1, minor): closed

`seat_runs.py:364-368` carries the comment recording the deliberate departure from the `competence.machine_id`
docstring and the reason (a refusal must write nothing). Accepted as the brief decided.

### F3, F4 (round 1, minor): no change, as decided. Still accurate as notes.

## New findings

### F2-new (minor): the 1 s tolerance on the runner check is not tested

Evidence: the mutation above (tolerance removed) survives all 18 tests. The two runner fixtures are 30 s before and
100 s after `started_at`, so neither touches the boundary.

Impact: low. Because `ps lstart` truncates downward, a genuine runner's read start is always `<= started_at`
without the tolerance, so the tolerance only widens the refusal (fail closed) for a pid started within 1 s after
the row. Removing it cannot make a genuine live runner close; this is a near-equivalent mutant, not a gap that
lets a wrong implementation of the contract pass.

Proposed fix (optional): add a runner fixture with `started_at = live_start - 0.5` that must refuse, or drop the
`_same_start` disjunct and note why truncation makes it unnecessary.

### F3-new (minor): `_live_identity`'s `at_or_before` `except` branch is unreachable

`seat_runs.py:321-324`: `live` comes from `_start_epoch` (a float from `time.mktime`) and `stored_start` is a
non-None `started_at` REAL, so the `float()` conversions cannot raise in practice; the fail-closed `return True`
is harmless defence. No change needed.

## Whole change, re-checked

- Refusal order, the strict 24 h bound, the four-column UPDATE, the stdout/stderr lines, CLI exit codes, reason
  validation and the one competence event are unchanged by fix 1 and remain as round 1 found them correct.
- Fix 1 touched only the files the fix brief allows (`seat_runs.py`, `tests/test_seat_run_close.py`,
  `docs/reference.md`; the `.devrun` records are untracked operator files and were updated).
- `assert_closed` gained a `now` parameter defaulting to `NOW`, so the other closing tests are unchanged.

OK
