# Early PX8 code review — Tasks 10, 11 and Fix 10c

Reviewed HEAD `169f6b6`, independently against spec revision 4 and plan revision 5, particularly spec §§3, 5, 13–14 and plan Tasks 10–11. Boundary: accidental seat writes, stored-session continuity, hook input/state suppression, and connection-owned cancellation; not hostile same-user interference. This is the early review requested in `BRIEF.md`, not acceptance of the unimplemented Tasks 12–20 or their live-backend checks.

Reviewed the three delivered diff ranges, developer/gate reports, mutation dispositions and Fix 10c evidence. No product fixes made. `DONE.md` left unchanged.

## Findings

### 1. Piece 10c — minor: the added regression assertion does not exercise the repaired watcher

**Location:** `tests/test_seat_runner.py:1212–1220`; fixture forwarding implementation at `tests/test_seat_runner.py:1109–1149`.

The new assertions establish that `CancelSignal` queues two values, but never pass them to production `_cancel_watch`. The surrounding two-signal test uses `cancel_handler`, which implements its own one-shot forwarding and actually asserts only the first signal was forwarded. Consequently, restoring the old timeout/is_set/return watcher while retaining the FIFO still passes this regression test. Neither the timeout-to-producer race nor continued watcher forwarding is pinned by the added assertions.

**Measured evidence:**

```sh
perl -e 'alarm shift; exec @ARGV' 180 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/check_cancel.py" < /dev/null
```

The scratch driver temporarily replaced only the watcher loop with its previous implementation, ran `unittest discover -s tests -t tests -p test_seat_runner.py -k test_cancel` under its own 180-second alarm, restored the original file bytes in `finally`, checked equality, and repeated the identical test command:

```text
old-watcher mutation test_cancel exit= 0
restore_equal= True
restored test_cancel exit= 0
```

`$TMPDIR/mutation.stderr`: `Ran 1 test in 15.115s`, `OK`.
`$TMPDIR/rerun.stderr`: `Ran 1 test in 15.183s`, `OK`.
Both runs also printed the fixture's `BrokenPipeError` diagnostic; neither failed. `git diff --exit-code -- anjirlib/core/seat_runner.py` subsequently returned 0.

**Fix needed:** add deterministic subtests using the actual `_cancel_watch`, with mocked group signaling and cancellation recording. Force a timeout followed by arrival before the next iteration; verify the signal is eventually forwarded. Queue two distinct signals followed by disconnect `None`; assert both group-signal calls, first-signal status retention, cancellation on disconnect, and no duplicate signal. Coordinate with events rather than relying on sleeps or repeated green loops. This can remain within the existing discovered test method. The current implementation itself passed the independent watcher probe below, so this is non-blocking regression-coverage debt, not a demonstrated remaining production failure.

## Cancellation cause and race assessment

The PM's reading of the old code is supported. Old `wait(CANCEL_POLL)` can return `None` on timeout; a producer can then set the event before the separate `is_set()` check. The watcher requests cancellation without signaling the child, then returns. This requires only one accepted signal, not two.

I reproduced that ordering deterministically from the exact `_cancel_watch` source at `70198a2`, substituting a wait double that returns the timeout result while making `is_set()` true. No real child or signal was used:

```sh
PYTHONPATH="$PWD" perl -e 'alarm shift; exec @ARGV' 180 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/probe_watch.py" \
  > "$TMPDIR/probe_watch.stdout" 2> "$TMPDIR/probe_watch.stderr" < /dev/null
```

Exit 0; decisive output:

```text
old timeout interleaving: [('cancel', 'fixture')] ; no signal forwarded
new watcher: [('cancel', 'fixture'), ('signal', (123, <Signals.SIGTERM: 15>)), ('cancel', 'fixture'), ('signal', (123, <Signals.SIGINT: 2>)), ('cancel', 'fixture')] ; first signal retained, FIFO empty, no EOF signal
```

The developer's one-shot explanation identifies a **second real defect**: the old watcher returns after the first cancellation even when later signals arrive while the run remains alive. However, the evidence in `dev-10c-flake/summary.md` does not establish that later-frame loss caused the reported first-SIGTERM timeout. The timeout/is_set race is independently sufficient. The summary correctly discloses that the planned 400× loops/final suites were incomplete; I do not treat them as performed.

For the new code:

- `_pending.append()`/event set and dequeue/event clear are serialized by the same lock. With the production single-consumer watcher, a producer cannot insert between the empty check and event clear. A timeout just before insertion leaves the item/event for the next iteration; the watcher no longer exits on a separate sticky-state check.
- A disconnect `None` after a signal remains a distinct queue entry, calls `request_cancel`, and neither signals the group with `None` nor replaces the first signal used for status.
- Repeated cancellation calls retain the first deadline via `seat_sandbox.request_cancel`'s `setdefault`.
- The watcher can exit with queued entries after `watch_stop` is set. On the ordinary execution path this happens after completion and finishing, when there is no remaining run tree to signal. Spec §3 explicitly permits acknowledgment of a cancel for an already-ended run. This is not evidence of a live-run lost wakeup.

I found no additional blocking/major race in the new single-consumer queue/watch arrangement. The probe is bounded, mocked evidence, not proof of live-backend cancellation behavior.

## Other reviewed pieces

**Task 10:** stored effective-directory resolution precedes policy expansion; the same resolved directory reaches the resume grant, environment and ledger. A→B→C does not derive C's directory from B's own area. Row identity/kind/completion and existing regular session-file checks support the required refusal behavior. The socket migrations use TMPDIR/the seat area and own-child cleanup, with the incidental bind-denial skips removed. No blocking/major finding. Actual Pi continuity, Trash retention and full sandboxed-suite acceptance remain Tasks 16–17 evidence, not established by these doubles or the supplied loop counts.

**Task 11:** all three guards precede the specified state/input accesses. The direct handoff hook uses the effective supplied environment; direct outbox suppression leaves the caller's connection untouched. The poison tests record accesses before raising, so swallowed exceptions do not make a forbidden access invisible. Empty/unset tags retain the normal path. No blocking/major finding. Configured user-hook/MCP/model compatibility still needs the planned hands-on checks.

## Measured suite result

Ran the full suite **once**, unmutated at `169f6b6`, with the launcher's unchanged `TMPDIR=/private/tmp/px8-cr1011` and separate stdout/stderr:

```sh
perl -e 'alarm shift; exec @ARGV' 900 \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests \
  > "$TMPDIR/suite.stdout" 2> "$TMPDIR/suite.stderr" < /dev/null
```

Exit **0**:

```text
Ran 853 tests in 331.074s

OK
```

No real sandbox backend was started by my probes. Scratch scripts and raw results are under the named TMPDIR. The sole temporary product mutation was restored byte-for-byte and checked against git; no git writes, installs, network access or live-session operations were performed.

OK
