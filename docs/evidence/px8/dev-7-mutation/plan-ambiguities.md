# PX8 Task 7 — plan ambiguities and recorded choices

Plan revision 5, Task 7 (lines 140–150). Choices stay consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md`, `dev-4-mutation/plan-ambiguities.md`,
`dev-5-mutation/plan-ambiguities.md` and `dev-6-mutation/plan-ambiguities.md`: one discovered method per counted
name, every case matrix a `subTest`, a private test seam instead of an invented production parameter, class (b)
means manual mutation rows, and `.devrun/` fact paths named by the plan are clone-local so the plan's mechanism
text is the authority.

Task 7

- Plan line 146, "extend test_protocol_frames with command-convention byte-budget subtests, including over-budget
  fixture rejection before bind": resolved as three assertions in one method — the production endpoint text is
  exactly §3's two paths and within 103 bytes; the fixture endpoint is below the 43-byte TMPDIR root with a
  9-byte component and a ≤51-byte suffix; and a 90-byte-name fixture is refused by `check_endpoint` **before**
  `serve` creates its directory (asserted by the absent directory and an empty handler list). No fixture ever
  binds a path outside the budget.

- Plan line 146, "Use runtime_roots and explicit fixture endpoint beneath owned TMPDIR": the transport itself
  needs no `runtime_roots` (it owns only the endpoint); the *task's* tests use one owned `tempfile.mkdtemp(prefix='',
  dir=os.environ['TMPDIR'])` root, and each endpoint is `<root>/<short name>/sock`. `runtime_roots` remains the
  seam for areas/profiles/control and is exercised by Tasks 2/3/4/8/10. Recorded rather than inventing a
  production `runtime_roots` call inside `seat_runner` that spec §3 does not ask for.

- Plan line 146, "kernel peer credentials": resolved as one private seam `_peer_pid_uid(sock)` that uses
  `LOCAL_PEERPID` + `getpeereid` on Darwin and `SO_PEERCRED` on Linux, plus `_start_epoch(pid)` from
  `ps -o lstart=`. `peer_identity` fails closed on any unavailable getter (asserted twice, once per getter).
  Tests use a real `socketpair`, so the kernel really reports this process's pid/uid.

- Plan line 146, "nested group/profile/namespace peer refusal, PM peer accepted": `validate_peer(peer, active)`
  is a pure function over active-row dicts; the profile/namespace membership lists are the `members`/`namespace`
  keys those rows carry. Task 8 wires `_active_rows()` to the served ledger. Recorded: the transport ships a
  private `_active_rows()` returning `[]` because Task 7 owns no storage; the peer rule is therefore fully
  unit-tested through the pure function and through a patched `_active_rows`, and the production read is Task 8's
  named edge (plan line 147 "Task 8 wires production main/orchestration").

- Plan line 146, "concurrency not globally serialized": asserted with a `threading.Barrier` in the handler — two
  connections must both be *inside* the handler before either may leave — rather than with a timing threshold
  alone (a duration bound is kept only as a secondary sanity check).

- Plan line 146, "stale socket handling under lock only": resolved as (a) `serve` takes the flock before
  `_claim_endpoint`, (b) a live endpoint is refused with "already serving" and the socket is untouched, (c) a
  dead socket is unlinked only inside the lock, (d) a concurrent `serve` **waits on the flock** and takes over
  after the first stops. The handover case is asserted by the socket inode changing and by the takeover actually
  serving a connection — not by `runner.json`'s pid, because both servers share one process in the fixture (see
  the report's mistake 2).

- Plan line 146, "wrong owner/symlink/non-socket untouched": three separate assertions, each checking the path
  still exists with the same kind afterwards, plus a patched `_expected_uid` proving the foreign-owner refusal
  does not remove the socket.

- Plan line 146, "CLOEXEC and leak checks on every error path": resolved as (a) every received descriptor is
  marked non-inheritable immediately on arrival, (b) a child spawned with `close_fds=False` sees none of them,
  (c) the process descriptor count is compared before/after each rejected request with the fixture server fully
  joined, and (d) the runner closes its received descriptors on every finish path (`M19j`). Recorded choice: the
  descriptor-count check is taken **around** the server (before `serve`, after its join) because a fixture server
  lives in the test process; a count taken while the server is running measures the server, not a leak.

- Plan line 146, "Verify fd stdin byte identity, merged fixture log, broken caller stdout does not change command
  result": the fixture handler reads `conn.stdin` and compares bytes; the child writes stdout and stderr into one
  log file (asserted `out`, `err` in order, with explicit flushes); the broken-stdout case closes the read end of
  a pipe, asserts `conn.stdout_broken` after the first `say`, and asserts the child's exit 7 is still the
  client's status.

- Plan line 146, "Cancellation tests use connection-owned fixture process groups, ignored client signals,
  SIGINT/TERM/HUP forwarded once, first received signal return rule, immediate cancellation deadline, disconnect
  after acceptance kills/drains, foreign connection cannot cancel": each is its own `subTest`. "Immediate
  deadline" is measured as ≥0.9 s and <5 s from the signal to the client's return, with the fixture child
  ignoring TERM so the handler must escalate to KILL. Recorded choice: the fixture handler performs the TERM →
  1 s → KILL escalation itself (the connection owns its group); the transport's job is to deliver exactly one
  cancel per signal and to report 128+first signal, which is what is asserted.

- Plan line 147, `recv_frame(sock, *, descriptors: int = 0)`: implemented exactly, with one documented extension —
  `descriptors=None` means "accept what arrives and let the caller decide". The server needs it because the
  expected count depends on the payload's `mode`, which is only known after the frame is decoded. The client
  always passes `descriptors=0`.

- Plan line 147, "The generic serve handler is mandatory, injected only by test or production wiring, never a
  permissive default": `serve(endpoint, handler, stop)` has no default for `handler`; the test asserts the
  signature's parameter has no default and that calling without it raises `TypeError` without creating a
  directory. `seat_runner.main` ships a **transport-only** refusing handler (`_refusing_handler`) because Task 7
  must not orchestrate; Task 8 replaces it. Recorded: that handler refuses rather than executing anything, so it
  cannot be mistaken for a permissive default.

- Plan line 147, "Task 12 alone calls ensure_runner in production, never seat-run": `ensure_runner` exists and is
  tested only through a fixture daemon script (patched `_daemon_argv`); nothing in this task calls it from
  `run_seat` or the CLI.

- Plan line 147, "5-second readiness are exactly §3": `READY_TIMEOUT = 5.0`, asserted by measuring a real first
  start (<5 s) and by the startup-flock test. The flock wait is bounded by the same value and raises a named
  error instead of blocking forever (a hang here cost one run; see the report).

- Plan line 147, "runner.json identity": `{pid, start, protocol, endpoint}` written atomically at 0600 in the
  endpoint directory, removed by the daemon that wrote it (and only if the socket inode is still its own).

- Plan line 148, `request_run(payload, stdin, stdout, stderr) -> int`: implemented with the four §3 response
  frames plus the `cancelled` acknowledgement this client consumes and ignores. Recorded choice: the recorder
  factory is a private seam `_runner_client()` (patched in every test) so no test can reach the production
  endpoint, and the function takes no endpoint argument (the plan's signature has none).

- Plan line 148, "The handler context provides accept(frame), diagnostic(text), finish(frame)": implemented as
  `Connection.accept(run_id)`, `diagnostic(text)`, `finish(payload)` plus `say(text)` (the ordinary
  start/end lines on the caller's stdout descriptor, which §3 assigns to the runner). Recorded: `accept` takes the
  run id rather than a whole frame because §3's `accepted` payload is exactly `{run_id}`; the fixture handler is
  the only caller.

- Plan line 148, "Preserve signal handlers, including SIG_IGN, and status rule": `request_run` installs a forwarder
  only for signals whose current disposition is not `SIG_IGN`, restores the previous handlers in `finally`, and
  returns `128 + received[0]` when any signal was received. Recorded extension: a call from a non-main thread
  installs nothing (Python forbids it), which the concurrency tests rely on.

- Plan line 149, "Native peer credential getters must fail closed on unavailable/error; no caller-supplied pid is
  trusted": both getters are patched to raise and the call must raise `AnjirError("peer identity unavailable")`;
  the payload schema rejects `pid`/`peer_pid`/`uid` as unknown fields, and the handler is proven never to run.

- Plan line 149, "mutations": class (b) by the plan's table, so 44 independent manual edits (M18 27, M19 9,
  M20 8), all killed, in `DISPOSITIONS.md`. Recorded: the parts of the M19/M20 rows that belong to Tasks 8/9
  (daemon env, eleven removals, guard transaction, override, brief/log/ledger/project/harness validation) are
  named as not applicable at this boundary rather than mutated against code that does not exist.

- Plan line 144, "modify `anjirlib/core/seat_recorder.py` only to add transport helpers, leaving current
  `run_seat` active until Task 9": `run_seat` is byte-identical apart from the module import line (the new code
  needs `threading`); `U test_seat_runs_process.py` stays green (`Ran 12 tests`, `OK`), which is the boundary
  evidence that the old CLI path still works.
