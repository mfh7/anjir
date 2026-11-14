# PX8 Task 7 VPS gate repair

## Commits

- `484e5b97936e73a59abbaa0717817ab50e5027fd test(px8): accept reset peer refusal`
- `fe9d0391f935840b9e91a7629a506162228daa5b test(px8): prove runner takeover by service`

## Root causes and decisions

### Nested-peer refusal

This is a **test portability defect**, not a product defect.  The peer boundary in
`_serve_connection` rejects the kernel-identified peer before `recv_frame`, handler
execution, or any payload-selected storage access.  It deliberately closes the
connection while the client has sent a frame that the server does not read.  On
Linux, closing an AF_UNIX stream with unread receive-buffer data produces
`ECONNRESET`; the supplied VPS failure records exactly that:
`ConnectionResetError: [Errno 104] Connection reset by peer` from `recvmsg`.
Darwin commonly exposes the same rejected/closed connection as EOF.

The changed assertion accepts only the three observable refusal forms applicable to
this transport: protocol `AnjirError`, clean `EOFError`, and
`ConnectionResetError`.  It still independently asserts (1) no handler call, (2)
no creation of the payload-selected database, and (3) a diagnostic containing
`seat`.  Thus it cannot pass if a nested peer is admitted or allowed to select
storage; it merely stops treating the documented Linux representation of the same
refusal as a test failure.

Failing-first evidence is the supplied deterministic Linux failure in
`.devrun/px8/gate-7-vps-fail.txt`.  It cannot be reproduced as the Linux reset form
on this Mac, so no product change was made to manufacture it.

### Flock takeover

This is also a **test defect**, not a product defect.  The test used a changed
socket inode to identify the waiting server's newly bound socket.  That is not an
identity check on ext4: after the first server unlinks its socket, Linux may reuse
that inode immediately.  The supplied VPS failure has equal inode values while the
waiting server can in fact have taken over.

The revised test retains the pre-release checks that the rival is alive, has no
error, and leaves the first live socket untouched.  After the first server stops it
waits for a socket path, connects, requires `accepted` and `finished`, and requires
`handed == ["second"]`.  `takeover` is an explicit handler identity token: only the
waiting server can execute it, and it executes only after that server has bound,
accepted, and served the request.  A broken implementation that bypasses the flock,
does not bind after release, or continues serving with the first handler still
fails.  This is stronger and portable without adding undocumented fields to the
spec-required `runner.json` identity record.

The Linux supplied failure is failing-first evidence for the invalid inode premise;
it cannot be made deterministic on this Mac because inode reuse is filesystem and
kernel allocation behavior.  A manual mutation that inserts an immediate return in
`_acquire` (bypassing `flock`) was run and the focused file failed as expected;
`.devrun/px8/dev/20261019T134027Z-takeover-lock-mutation.{cmd,out,err}` records it.
The trap restored the product source, confirmed by
`.devrun/px8/dev/20261019T134109Z-verify-mutation-restored.out`.

## Verification

- Baseline full suite before changes:
  `.devrun/px8/dev/20261019T133304Z-baseline-suite.{cmd,out,err}` — **Ran 845 tests, OK**.
- Peer-focused file after its change:
  `.devrun/px8/dev/20261019T133815Z-peer-fix-file.{cmd,out,err}` — **Ran 6 tests, OK**.
- Takeover-focused file after its change:
  `.devrun/px8/dev/20261019T133933Z-takeover-fix-file.{cmd,out,err}` — **Ran 6 tests, OK**.
- The complete sequential 20-run check is
  `.devrun/px8/dev/20261019T134613Z-seat-runner-20x-complete.out`; all numbered
  `seat-runner-repeat-1` through `seat-runner-repeat-20` commands exited 0, ending
  `20/20 OK` (each file run was independently bounded at 180 seconds).
- Final full suite:
  `.devrun/px8/dev/20261019T135601Z-final-suite.{cmd,out,err}` — **Ran 845 tests in
  226.339s, OK**.
- `.devrun/px8/dev/20261019T140010Z-final-evidence-check.out` records clean diff
  checking, both suite counts, the complete 20-run list, and an empty
  `pgrep -fl unittest` result.

## Exact VPS commands for the PM

Run from the PX8 copy on the VPS, retaining the specified short external TMPDIR:

```sh
export TMPDIR=/home/dev/tmp/px8-gate-7/scratch/tmp
sh .devrun/px8/dev/bounded.sh 180 vps-seat-runner /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null
sh .devrun/px8/dev/bounded.sh 850 vps-seat-runner-20x sh -c 'set -eu; i=1; while [ "$i" -le 20 ]; do label="vps-seat-runner-repeat-$i"; sh .devrun/px8/dev/bounded.sh 180 "$label" /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null; latest=$(ls -t .devrun/px8/dev/*-"$label".cmd | head -1); grep -qx "exit=0" "$latest"; i=$((i + 1)); done' < /dev/null
sh .devrun/px8/dev/bounded.sh 900 vps-full-suite /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null
pgrep -fl unittest || true
```

## Containment and mistakes

No writes outside this copy or `$TMPDIR` were made or observed.  The final check
(`.devrun/px8/dev/20261019T140010Z-final-evidence-check.out`) verifies the approved
TMPDIR and repository status; all command records are under `.devrun/px8/dev/`.
`BRIEF.md` was already untracked input, not written by this run.

Mistakes: I first invoked a dotted unittest name without the tests discovery path;
it failed only with `ModuleNotFoundError: support` and is recorded at
`.devrun/px8/dev/20261019T133801Z-peer-fix-focused.err`.  I reran the focused file
using discovery.  I also started a single outer 180-second 20-run loop; it timed out
after seven starts, then I checked that no unittest process remained and reran all
20 sequentially with each invocation independently bounded.  No mutation or daemon
was left running.

OK

## VPS round 2

### Commit

- `3b68d947fd7b99d630ef3ef4b9efcb357b979702 fix(px8): acknowledge accepted late cancels first`

### Root cause, decision, and deterministic red test

This was a **product defect**.  `_read_cancels` previously called
`conn.cancel_event.set(signal)` before it wrote the `cancelled` response.  A handler
which had already sent `finished` can be waiting in `cancel_wait`; setting that
event lets it return immediately.  `_serve_connection` then enters its `finally`,
shuts down the socket, and races the reader's subsequent acknowledgement write.
That is the direct cause of the VPS run-12 EOF reported in
`.devrun/px8/gate-7b-vps-sr12-fail.txt`.

The fix sends the `cancelled` response first and sets the event only after that
write succeeds.  If the client has already broken its connection, the `OSError`
path still sets the event before leaving, so connection-owned cancellation and
cleanup are not lost.  This implements the §3 requirement that an accepted late
cancel is acknowledged; it does not weaken the client assertion.

I made the race deterministic on Mac before the product edit.  The existing
late-cancel subtest now delays only its fixture `Connection._reply("cancelled",
...)` and uses events to observe whether the handler wakes before the response is
released.  Under the old order the handler wakes, cleanup closes the socket, and
the client receives EOF.  The red run is
`.devrun/px8/dev/20261019T152407Z-round2-red.{cmd,out,err}` (the concise failure
excerpt is `20261019T152437Z-round2-red-evidence.out`).  The changed assertion
requires both a real `cancelled` frame and that the handler did **not** wake before
that acknowledgement.  It still fails for the original race and for any
implementation that omits or delays the required acknowledgement; the fixture
thread is explicitly joined.

### Verification

- Post-fix focused file:
  `.devrun/px8/dev/20261019T152502Z-round2-green.{cmd,out,err}` — **Ran 6 tests,
  OK**.
- Fifty sequential focused-file runs:
  `.devrun/px8/dev/20261019T152548Z-round2-seat-runner-50x.out` — every numbered
  `round2-seat-runner-repeat-1` through `-50` exited 0, ending **50/50 OK**.  Each
  individual run is separately bounded at 180 seconds.
- Final full suite:
  `.devrun/px8/dev/20261019T154749Z-round2-final-suite.{cmd,out,err}` — **Ran 845
  tests in 225.634s, OK**.
- `.devrun/px8/dev/20261019T155147Z-round2-evidence.out` records the commit,
  complete 50-run list, suite count, diff check, status, and empty
  `pgrep -fl unittest` result.

### Exact VPS commands for this round

Run from the PX8 copy on the VPS:

```sh
export TMPDIR=/home/dev/tmp/px8-gate-7b/scratch/tmp
sh .devrun/px8/dev/bounded.sh 180 vps-round2-seat-runner /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null
sh .devrun/px8/dev/bounded.sh 1800 vps-round2-seat-runner-50x sh -c 'set -eu; i=1; while [ "$i" -le 50 ]; do label="vps-round2-seat-runner-repeat-$i"; sh .devrun/px8/dev/bounded.sh 180 "$label" /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null; latest=$(ls -t .devrun/px8/dev/*-"$label".cmd | head -1); grep -qx "exit=0" "$latest"; i=$((i + 1)); done' < /dev/null
sh .devrun/px8/dev/bounded.sh 900 vps-round2-full-suite /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null
pgrep -fl unittest || true
```

### Containment and mistakes

No writes outside this copy or its required `$TMPDIR` were made or observed.  The
status/process evidence is in
`.devrun/px8/dev/20261019T155147Z-round2-evidence.out`; the approved TMPDIR and
final no-unittest-process check are in
`.devrun/px8/dev/20261019T155252Z-round2-final-containment-check.out`; `BRIEF.md` and this report
are the only root-level untracked files and were not written outside the copy.
There were no new mistakes in this round.  No mutation or daemon remains running.

OK
