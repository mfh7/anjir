blocking: no test covers the task reaching the guards through `anjir seat-run` (a mutation dropping it at all three call sites passes every test), and docs/process.md §2.18 and docs/reference.md state the wrong --task refusal shapes

# VERDICT-GUARD code review 1 (code-reviewer, strict)

Reviewed: `3b121fa..a007ae2` on branch `verdict-guard`, against the ticket `docs/evidence/verdict-guard/ticket.md`
(C1-C5, "Tests to pass"), `.devrun/verdict-guard/progress.md` and `ambiguities.md` (A1 accepted, A2 fixed in dev-2,
A3 accepted).

## Commands run (in `/private/tmp/pm-vg-cr1/clone`)

```
python3 -B -m unittest discover -s tests -t tests -p 'test_verdict_guard.py' < /dev/null      -> Ran 23 tests in 16.056s  OK
python3 -B -m unittest discover -s tests -t tests -p 'test_seat_runs.py' < /dev/null          -> Ran 19 tests in 0.476s   OK
python3 -B -m unittest discover -s tests -t tests -p 'test_seat_runs_process.py' < /dev/null  -> Ran 12 tests in 46.998s  OK
python3 -B -m unittest discover -s tests -t tests -p 'test_pf_recorder.py' < /dev/null        -> Ran 6 tests in 32.660s   OK
python3 -B -m unittest discover -s tests -t tests -p 'test_pi_json_verdict.py' < /dev/null    -> Ran 3 tests in 49.290s   OK
python3 -B -m unittest discover -s tests -t tests -p 'test_seat_reports.py' < /dev/null       -> Ran 13 tests in 2.569s   OK
python3 -B -m unittest discover -s tests -t tests -p 'test_competence.py' < /dev/null         -> Ran 184 tests in 42.363s OK
python3 -B -m unittest discover -s tests -t tests -p 'test_seat_actor.py' < /dev/null         -> Ran 6 tests in 70.169s   OK
```

Mutation (finding 1). Originals saved under the run TMPDIR first:

```
shasum -a 256 anjirlib/core/seat_runner.py anjirlib/core/seat_recorder.py
e2cc65320943a06dff5b7a909c9067a0dffeff228224195a295a9ebb854a28cb  anjirlib/core/seat_runner.py
97f095d01b2c189c766231e1ca7e40a6d76347ea39a95d28e6fcd67dd8385a38  anjirlib/core/seat_recorder.py

python3 -B $TMPDIR/cr1/mutate.py apply
  seat_runner.py replaced 2     # both runner guard_rules calls: drop payload.get("task")
  seat_recorder.py replaced 1   # _guard_names: drop task
python3 -B -m unittest discover -s tests -t tests -p 'test_verdict_guard.py' < /dev/null
  Ran 23 tests in 14.516s
  OK
python3 -B $TMPDIR/cr1/mutate.py restore
  seat_runner.py e2cc65320943a06dff5b7a909c9067a0dffeff228224195a295a9ebb854a28cb
  seat_recorder.py 97f095d01b2c189c766231e1ca7e40a6d76347ea39a95d28e6fcd67dd8385a38
git status --short   -> (clean before this report was written)
```

The restored hashes match the originals.

## Findings

### 1. blocking: no test covers the task reaching the guards through the product (C2)

Evidence: `TaskGuardTest` calls `seat_runs.guard_rules(..., task)` directly (`tests/test_verdict_guard.py:121-213`).
The only end-to-end `--task` tests (`TaskCliTest`, `tests/test_verdict_guard.py:252-299`) check that the value is
stored and that bad values are refused, on an empty history. The task reaches the guards at three call sites:
`anjirlib/core/seat_recorder.py:653` (`_guard_names`), `anjirlib/core/seat_runner.py:1246-1247`
(`_guard_and_insert`) and `anjirlib/core/seat_runner.py:1473-1474` (`_pf_guard_state`). With all three reverted to
the untasked call, the whole module still passes (mutation above). That broken build still refuses
`anjir seat-run --task T9` after T8's `OK` with `claude-after-ok`, which is the failure this ticket was opened for
(T9 review 2). The code as written forwards the task correctly; the problem is that no test would catch it if it
did not.

Fix: add a `_FixtureCase` test that seeds the fixture ledger with Claude `code-review` rows of one seat (for
example T8 `blocking`, T8 `ok`) and then runs the real CLI. It should check that `--task=T9` on a Claude model
spawns, that `--task=T8` writes one `kind=refusal` row whose reason is `claude-after-ok` and names `T8` (exit 2,
no spawn), and that the same launch without `--task` is refused. Add one case where the CLI preflight finds no
rule but the runner's own re-check would, for example by calling `_guard_and_insert`/`_pf_guard_state` with a
tasked payload over seeded rows. That pins the runner-side forwarding on its own, apart from `_guard_names`.

### 2. blocking: the docs give the wrong --task refusal shapes and contradict each other (C5, A1)

What the code does: a repeated `--task` is an argument error with no row (`anjirlib/cli/main.py:754-756`). An
empty or malformed value is one recorded `kind=refusal` row (`anjirlib/core/seat_recorder.py:606-607,765-768`).
`tests/test_verdict_guard.py:274-299` pins this, and A1 accepted it.

What the docs say:
- `docs/process.md` §2.18, first paragraph: "A repeat or an empty value is a recorded refusal like a repeated
  `--brief`, and a bad character is an argument error that starts no child". The repeat and bad-character halves
  are both wrong, and a repeated `--brief` is itself an argument error, not a recorded refusal.
- `docs/process.md` §2.18, the "Argument errors stay local and leave no row" list now includes "a repeated
  `--task` or an empty or malformed one". The empty and malformed cases are wrong: they write a row. This also
  contradicts the first paragraph.
- `docs/reference.md` (new section "Report-file verdicts and the optional task id"): "A repeat or an empty value
  is a recorded refusal exactly like a repeated `--brief`, and a bad character is an argument error that exits 2
  before any child starts". Same error as the first bullet.

§2.18 is the process rule the pm follows when accounting refusal rows, so it has to match the code.

Fix: in all three places, say that a repeated `--task` is an argument error with no row (like a repeated
`--brief`), and that an empty or malformed value is a recorded refusal (one ended `kind=refusal` row, task NULL)
that starts no child. In the argument-error list, keep only "a repeated `--task`".

### 3. minor: `_guarded_rows` runs `PRAGMA table_info` once per row (the pm's note)

Evidence: `anjirlib/core/seat_runs.py:88`,
`return [row if _has_task(conn) else dict(row, task=None) for row in rows]`, evaluates `_has_task(conn)` for every
row, on top of the call at line 85. The result is correct: the column set cannot change mid-read, and the
interleaved PRAGMA on the same connection is harmless. But it costs one extra PRAGMA per slice row on every guard
read, and it runs inside the runner's insertion transaction. The two calls could also disagree if a concurrent
migration ran between them, though the read transaction makes that unlikely.

Fix: compute it once, e.g. `has_task = _has_task(conn)`, then use `has_task` in both the column list and the
comprehension.

### 4. minor: `_report_verdict` has a dead branch

Evidence: `anjirlib/core/seat_runner.py:2071-2072` (`if not supplied: return None`). The only caller already
requires `result[0]` to be true (`seat_runner.py:1930`), and a `None` return would crash the tuple unpack at the
call site.

Fix: drop the branch, or `assert supplied`.

### 5. minor: the nonzero-exit report test does not check stderr

Evidence: `test_a_nonzero_exit_still_records_error` (`tests/test_verdict_guard.py:371-375`) checks
`("error", "OK")`, but not that no `result file evidence unavailable` line is printed. The code prints none on a
nonzero exit (`seat_runner.py:2090-2094`), which is reasonable, but the test does not pin it.

Fix (optional): assert that the diagnostic is absent.

## Checked and correct

- C1 migration: `("seat_runs", "task", "TEXT")` is appended to `db.MIGRATIONS`. `_apply_schema` adds it with
  `ALTER TABLE` and rewrites no row, and `_schema_complete` reports a ledger without the column as incomplete, so
  a writable connect migrates it. `TaskColumnTest` checks the pre-existing columns byte for byte and that
  `user_version` stays 2. A read-only or pre-slice ledger without the column is handled by `_has_task`: every row
  reads as untasked, so a tasked history is empty (`test_a_ledger_without_the_column_has_no_tasked_history`).
- C1 value: `TASK_RE` is anchored and used with `fullmatch`, so `"T7\n"` is rejected (tested). The runner checks
  the value again in `validate_payload`. A refused value is never stored (`body["task"]` is set only when valid,
  and the refusal row's task is NULL).
- C2: the narrowing applies only inside the Claude branch, after the phase, canonical-seat and Claude-model
  filters. `model-separation`, `no-first-pass` and `no-project` read the full `rows`, and the `senior-advisor`
  exemption is unchanged. With `task=None` the history and both messages are byte-equal to the old ones
  (`scope == ""`). An untasked row is excluded from a tasked history because `None == "T7"` is false. The replay
  gives 0 refusals per task and the ticket's 5 per slice.
- C3: the snapshot is taken before the child starts (`seat_runner.py:1667-1672`, unchanged). The post-run check
  reuses `_result_contained`, and freshness reuses the Pi rule through `_fresh_text`. Only the first nonempty line
  is read, and a non-verdict first line is `none` with no fall-through. Missing, stale, outside-root or
  bad-snapshot files give `none` plus exactly one diagnostic. A nonzero exit gives `error`. Without the pair the
  `log_verdict` path is used unchanged.
- C4: the Pi branch is checked first in `_finish_run` and is unchanged. The `_fresh_result` refactor keeps its
  exact behaviour (last nonempty line of `_fresh_text`), and `test_pi_json_verdict.py` passes unchanged.
- A3: `_BYPASSABLE` is unchanged; a tasked refusal uses the same rule name, so `--override` still lifts it.
