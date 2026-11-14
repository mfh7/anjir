OK

# ORPHAN-CLOSE-LEADER code review 1 (code-reviewer, strict)

Change reviewed: `90bd6af..50d6de6` on branch `orphan-close-leader`, against
`docs/evidence/orphan-close-leader/ticket.md` (C1-C5). No blocking finding: the code follows the ticket's
rules, every "Tests to pass" item has a test, and the developer's mutation table holds up when I re-check it.
Finding 1 is a risk that comes from the ticket's design, not a gap between the code and the ticket. The pm
should take it to the user before this release.

## Commands run (in `/private/tmp/pm-ocl-cr1/clone`)

```
$ git diff --stat 90bd6af..50d6de6
 CHANGELOG.md                 |  4 +++
 anjirlib/core/seat_runs.py   | 29 ++++++++++++++++------
 docs/process.md              |  2 +-
 docs/reference.md            | 15 +++++++----
 tests/test_seat_run_close.py | 59 ++++++++++++++++++++++++++++++++++++++++++++
 5 files changed, 96 insertions(+), 13 deletions(-)

$ python3 -m unittest discover -s tests -t tests -p test_seat_run_close.py < /dev/null
Ran 25 tests in 2.395s
OK

$ python3 -m unittest discover -s tests -t tests -p 'test_seat_run*.py' < /dev/null
Ran 90 tests in 165.040s
OK
```

Reviewer mutations. The script is `<TMPDIR>/ocl-cr1/mut.py`. It saves the original bytes, writes one mutant at a
time, runs the focused file, writes the original bytes back in `finally` and re-hashes the file:

```
orig sha256 8dc62ea3597b130c97c3b747b30c80a29d26109c431305baa0c8b346a20378b4
MA leader judged with at_or_before=True
  exit 0
  Ran 25 tests in 0.397s
  OK                                   <- survives
MB grace checked before leader liveness (C3 literal order)
  exit 1
  FAIL: test_live_leader_with_matching_start_refuses_at_any_age
  FAILED (failures=1)                  <- killed
restored sha256 8dc62ea3597b130c97c3b747b30c80a29d26109c431305baa0c8b346a20378b4
$ git status --short                  (empty before this report was written)
```

## Contract check

- **C1(a)** `anjirlib/core/seat_runs.py:347-348`: a live leader is judged with `_live_identity(leader_pid,
  leader_started_at)` (exact start match, unreadable start fails closed). Tests at
  `tests/test_seat_run_close.py:96,100,104,132`.
- **C1(b)** `seat_runs.py:349-352`: strict `started < now - LEADER_GRACE`. The refusal text names `60 s`, and
  `runner_pid` is not read in this branch. Tests at 59 s, exactly 60 s, 61 s, a reused pid, and a dead leader
  with a live runner after 3 h (`tests/test_seat_run_close.py:112-142`). `assert_refused` checks that the row is
  byte-identical. `assert_closed` checks the four columns and the exact stdout line.
- **C1(c)** The 24 h window is not used in a leader row: the 3 h test closes.
- **C2** `seat_runs.py:353-359`: the code for a NULL `leader_pid` is the old code. The existing tests for
  23 h 59 min, exactly 24 h and a live runner keep a NULL leader and still pass.
- **C3** Refusal order: the developer checks leader liveness before the 60 s grace
  (`plan-ambiguities.md` item 1). The ticket's own test ("live pid and matching start, **any age**:
  `process-alive`") forces this order. Mutant MB, which uses the literal C3 order, is killed by
  `test_live_leader_with_matching_start_refuses_at_any_age`, so the choice is pinned. `docs/reference.md:618-627`
  states the order. Accepted.
- **C4** `tests/test_seat_run_close.py:242-261`: the `r-688188288977` shape (mac-seatbelt, self-test pass, marker
  null, a denied row, a live runner started before the row, a dead leader, 3 h old). Containment gives exit 2
  `error` before the close and exit 0 `pass` after it. No change to containment.
- **C5** `docs/reference.md` covers both rule sets. The `docs/process.md` §2.16 sentence reads "After a host
  crash or after the pm stops a run". `CHANGELOG.md` has an `[Unreleased]` / `Fixed` entry.
- **Mutation table** (`.devrun/orphan-close-leader/facts/mutations.md`): 8 mutants, each tied to a branch, and
  the restored sha256 matches the file as it is now (`8dc62ea…78b4`, which I checked again above).

## Findings

### 1. minor (ticket-level risk, for the user): a run that is still ending normally can be closed as an orphan

Evidence:
- `seat_runner.py:1806-1813`: the runner records `leader_pid`, then calls `_complete`, then `_finish_run`.
- `seat_sandbox.py:1355-1397` (`complete_mac`): after the leader exits, the runner waits up to
  `COMPLETION_BOUND` = 10 s for descendants. It then sends SIGTERM, waits 1 s, sends SIGKILL, and waits up to
  10 s more.
- `seat_runner.py:1899-1919`, with `_mac_observer` at `seat_runner.py:1871-1896`: next, `marker_probe` and the
  observer take up to 10 s, plus a 2 s drain, plus ingestion.
- Only after all of this does `_close_run` (`seat_runner.py:1939`, update at `:848-849`) write `ended_at`. It writes
  unconditionally, with no `AND ended_at IS NULL`.

The 60 s grace counts from `started_at`, not from the leader's death. For any run older than 60 s there is
therefore a window of roughly 10-35 s after the leader exits where `seat-run-close` succeeds while:

- (a) descendants of the run's process group may still be alive and writing, so "child provably gone" holds
  only for the leader, not for the tree that spec §8 requires to be empty before `ended_at`;
- (b) the runner then overwrites `ended_at`/`verdict`/`verdict_line` with the real outcome, so the orphan
  reason is lost silently;
- (c) the competence event for the orphan's `error` stays. The normal close's event is dropped by the unique
  index `competence_events_auto` (`db.py:126`, `insert_event(..., ignore=True)`), so the ledger's verdict and
  the competence event disagree.

The trigger is the case this ticket targets: the pm stops a run and then closes it right away.

The ticket asks for exactly this rule (C1(b) "`runner_pid` liveness is not checked", 60 s from `started_at`),
so the code is not wrong against the ticket. That is why this finding is not blocking.

Proposed fix (needs a ticket amendment, so a user decision):
- In the leader branch, also refuse `process-alive` while the row's `process_group` still has a live member
  (`os.killpg(pgid, 0)` succeeds), and add a test with a live group.
- Make `_close_run`'s update conditional on `ended_at IS NULL`, so a normal end never overwrites an orphan close
  and never half-duplicates the competence events.

At the least, add a §2.16 process note: close only after the stopped run's `seat-run` client has returned.

### 2. minor (test gap): the leader's exact-start rule is not pinned against `at_or_before=True`

Evidence: mutant MA (`_live_identity(leader_pid, leader_started_at, at_or_before=True)` at
`seat_runs.py:347`) survives all 25 tests. The reused-pid tests
(`tests/test_seat_run_close.py:136-141`, `:179-182`) store a start *earlier* than the live pid's start, so both
rules close the run.

Under MA, a live pid whose start is earlier than the stored `leader_started_at` by more than the 1 s tolerance
would refuse instead of closing. C1(b) says "the pid reused with a different start" closes. Real pid reuse
nearly always gives a later start, which is why this is minor.

Proposed fix: add a case with `leader_started_at = _start_epoch(os.getpid()) + 100` and `started = NOW - 61`
that expects the run to close.

### 3. minor (pre-existing, made more visible): fallback `leader_started_at`

Evidence: `seat_runner.py:1801-1804`: when `_start_epoch(proc.pid)` fails at spawn, `leader_started_at = _now()`.
Before this change, a live runner also blocked the close. Now the leader's start identity is the only guard.
If that fallback value ever falls more than 1 s from the real `ps` start, `seat-run-close` would close a run
whose leader is still alive.

Proposed fix: none needed for this ticket. Note it with finding 1 when the ticket is amended (for example,
store NULL instead of `_now()` on that error path, so the leader is judged "alive" because no stored start
proves reuse).

### 4. minor (docs): comment wording

`seat_runs.py:349`: the comment "the same strict bound the 24 h window uses" means the same strict `<` form,
not the same bound. Proposed: "strict, like the 24 h window".
