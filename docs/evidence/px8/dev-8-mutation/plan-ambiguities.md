# PX8 Task 8 — plan ambiguities and recorded choices

Plan revision 5, Task 8 (plan lines 152–175), spec §3–§5, §7, §8, §14. Choices stay consistent with
`docs/evidence/px8/dev-1-deepseek.md` §7, `dev-2-mutation/plan-ambiguities.md`,
`dev-3-mutation/plan-ambiguities.md` … `dev-7-mutation/plan-ambiguities.md`: one discovered method per counted
name, every case matrix a `subTest`, a private seam instead of an invented production parameter, class (b) ⇒
manual rows, and `.devrun/` fact paths named by the plan are clone-local so the plan's *mechanism* text is the
authority.

Task 8

- Plan line 154, "modify `anjirlib/core/{seat_runner,seat_recorder,seat_runs,seat_sandbox}.py`": all four were
  modified. `seat_recorder.py` keeps `run_seat` active (Task 9 switches the CLI), so the only changes there are
  the private `_resolve_run_actor` **forwarding shim** (its body moved to the runner) and the
  `refusal not recorded` client line. `seat_sandbox.py` gained the deployment-status check plus the pure
  brief/git-root readers; `seat_runs.py` gained only the trailing `run_id` on `_start`/`start`; the orchestration
  itself is in `seat_runner.py`.

- Plan line 156, "Add the three failing methods with §3–5 matrices": three methods in
  `tests/test_seat_runner.py` — `test_refusal_rows` (`RefusalRowsTest`), `test_path_validation`
  (`PathValidationTest`), `test_brief_validation` (`BriefValidationTest`). Every case matrix is a `subTest`; the
  shared fixture is `OrchestrationFixture`, which carries **no test method** so discovery counts exactly three
  (it is also instantiated directly by one `test_disconnect` subtest).

- Plan line 156, "extend existing `test_runner_reuse` for bootstrap wiring and `test_disconnect` for ordered
  lifecycle/cancel assertions": two subtests in `test_runner_reuse` (`ensure_mac_recorder` runs before start and
  before reuse; the real seam body calls it on Mac and is a no-op on the VPS) and one in `test_disconnect`
  (a disconnect during a run still completes, marks, ingests and closes, in that order, with the cancellation
  bound recorded first). No method was added to either class.

- Plan line 156, "Pin concurrent guard/start under one transaction": asserted **deterministically** — a watched
  `seat_runs._start` records `conn.in_transaction` and a watched `guard_rules` records the same, so the
  insertion must observe an open write transaction. The two-thread barrier case is kept as the behavioural
  complement (`first` blocks inside `guard_rules`; `second` may not enter it until `first` commits). Recorded
  choice: the transaction membership is the pinned property, because a barrier-only assertion is scheduling-
  dependent on Linux.

- Plan line 156, "On unreachable storage `handle_request` sends a refused frame with no run_id and status 2;
  `seat_recorder.request_run` prints exactly `anjir: seat-run: refusal not recorded: <reason>`": the runner's
  message begins with the constant `ORPHAN_REFUSAL = "refusal not recorded"`, and the client strips that prefix
  so the printed line is exactly the plan's text. Every storage refusal (`_validate_storage`) uses it; a routable
  refusal never does.

- Plan line 156, "In `test_refusal_rows` add ready=true/current deployment hash, false, absent, malformed and
  stale-hash VPS Claude status subtests using distinct cwd/area values": the five cases use distinct logs (hence
  distinct areas, since the area is derived from the run id) and, for the two hash cases, two different area
  values inside `test_refusal_rows`'s "the status hash is the deployment hash" subtest. Recorded choice: the plan
  says "distinct cwd/area values", but `cwd` is fixed by the git-root rule (§4), so distinctness is achieved on
  the *area*, which is the value the ledger hash covers. Changing `cwd` per case would test the git-root refusal,
  not the status.

- Plan line 158, `validate_launch(payload, *, uid) -> dict` — implemented with exactly that name and keyword-only
  `uid`. It returns the canonical cwd, git root, project, log, slice, harness and the brief record
  (`path`/`bytes`/`sha256`/`stored`), so the caller's read bytes are the launched bytes.

- Plan line 158, `allocate_area(project_id, run_id, platform) -> str` — implemented as written; it consumes the
  Task-2 `runtime_roots` provider, creates the area exclusively (`os.mkdir`, never `makedirs` on the final
  component), verifies every ancestor for symlink/ownership and forces 0700. Recorded choice: the plan assigns
  the full acceptance matrix to Task 10, so this is only the allocator orchestration needs now (collision
  retry, full-id row keys and the retained-area matrix stay Task 10's).

- Plan line 158, `handle_request(frame, fds, peer, connection) -> None` — the transport calls it as
  `_serve_request`, and `main` installs that handler. `peer` is unused inside because the transport already
  refused a bad peer (spec §3's order); the parameter stays for the signature the plan names.

- Plan line 158, "Production daemon entrypoint `python -B -m anjirlib.core.seat_runner`" — kept, with one added
  private flag `--anjir-home HOME` (the installation home whose served-ledger list, recorder stream and
  deployment status the daemon uses). Recorded choice: `_daemon_argv` is a private seam already patched by every
  test, so the flag is only observable in production; the alternative (reading `~/.anjir` inside the daemon)
  would make the home untestable without patching a module constant.

- Plan line 158, "`seat_reports.register_database(anjir_home, db_path)` after peer and storage validation and
  before any run insertion" — one call site in `handle_request`, immediately after `_validate_storage` and before
  the run id is drawn, so **both** modes register the ledger they write to (a refusal row is a run insertion).
  The earlier duplicate inside `_execute` was removed when the mutation `M27-omit-register-database` proved it
  was a second, weaker mechanism.

- Plan line 158, "threaded connections each own ledger connection, short db.tx only; never hold a database
  transaction across command lifetime" — each request opens its own `db.connect(ledger)` in `_execute` and
  closes it in `finally`; the guard re-read + insertion is one `db.tx`; the leader/process-group update is a
  second short `db.tx`; the final close is a third. No transaction is open while the harness runs.

- Plan line 160, "Move `_resolve_run_actor` ownership from recorder into runner (private name; not a moved-
  public-name map entry); keep a private recorder forwarding shim for its old `run_seat` actor call until Task
  9": done exactly — `seat_runner._resolve_run_actor` owns the body; `seat_recorder._resolve_run_actor` is a
  one-line shim calling it. No `MOVED_NAME_OWNERS` entry was added (the name is private on both sides).

- Plan line 160, "Generate one run id before allocating its area and extend pure `_start` with trailing
  `run_id: str | None = None`, using the supplied trusted runner id or its old UUID default": the id is drawn in
  `handle_request` before `_validate_storage`… precisely before `_execute` allocates anything; `_start` keeps the
  UUID default when the argument is omitted. Recorded choice: `_guard_and_insert` calls the pure
  `seat_runs._start` (with the supplied id) and then sets the PX8 columns in the same transaction, rather than
  duplicating the INSERT. That keeps one row-construction site (the "single definition" the plan's M27 row
  depends on) while the runner owns the id.

- Plan line 160, "Runner opens log O_EXCL 0600": the open is the refusal for an existing final path, including a
  path that appears between validation and the open. Recorded choice: `_validate_log` deliberately has **no**
  separate `lexists` pre-check — the mutation `M20-skip-log-excl` showed a pre-check is a second, raceable
  mechanism; the single O_EXCL open is the authority and turns `FileExistsError` into the named refusal.

- Plan line 160's pinned call chain: implemented in `_execute`/`_finish_run` exactly as listed, with two
  documented deviations, both required by the spec rather than the plan's shorthand:
  1. `seat_reports.register_database` moved one step earlier, into `handle_request` (see above), because refuse
     mode writes a row too and spec §3 puts registration before *any* run insertion.
  2. `complete_mac` is called with the real `leader`/`group`/`allow`/`deny`/`member` values and `marker_probe`
     is only reached when it returns true, so "no completion proof means no marker, no ended_at" is structural,
     not a comment.

- Plan line 160, "daemon `main` loads persisted served database paths and calls `recover_pm_sessions(anjir_home)`
  before ready (Task 12 implements and wires recovery …; until then no PM recovery call/rows exist)": `main`
  loads nothing itself — `_active_rows()` reads the persisted `runner/databases.json` on every peer check, which
  is the property that matters here — and it makes **no** `recover_pm_sessions` call, as the plan says.

- Plan line 162, "Class-(a) seat_runs mutmut with the Task-8 single-file tests_dir": run exactly as the plan's
  block says (`tests_dir = ["tests/test_seat_runs.py"]`), stats preflight first, unchanged base compared on the
  same block. Recorded: 826 mutants / 744 killed / 37 survived / 45 no tests on the task result; 821/730/46/45 on
  the base; every survivor byte-identical to a base survivor; the three new-property survivors were killed by
  strengthening the existing `test_s04_start_then_finish` carrier, not carried. See
  `docs/evidence/px8/dev-8-mutation/survivors.md`.

- Plan line 162, "mutations M10/M12/M16/M18/M20/M27/M28 (each new-code survivor with a disposition)": 37
  independent manual edits, all killed, all restored byte-identically, all reruns green
  (`DISPOSITIONS.md`). Where a first pass *survived*, the test was strengthened rather than the survivor
  justified: `M28-hash-expanded-cwd` (added the deployment-vs-ledger hash subtest), `M28-allow-override-past-
  status` and `M28-ready-before-capabilities` (added a status-check recorder so the order is observable),
  `M27-bypass-complete-vps` (added the VPS lifecycle-order subtest), `M27-omit-ensure-recorder` (exercised the
  real seam body), `M18-accept-caller-db-before-peer` (added a symlinked-ancestor ledger case),
  `M20-guard-outside-transaction` (added the deterministic `in_transaction` assertion),
  `M20-skip-log-excl` (removed the redundant pre-check and asserted the race), and `M27-omit-register-database`
  (collapsed two call sites into one).

- Plan line 164, "S (848 assumption)": measured **848 tests, OK**, exit 0 — the plan's cumulative figure exactly.

- Plan line 156, "No harness sentinel on refusal": every refusal subtest compares the fixture harness sentinel's
  bytes before and after (not just existence), so an earlier successful run cannot mask a later refusal that
  launched the harness.

- Plan line 156, "Valid routable refusals are ended kind=refusal": every routable refusal asserts its **own** row
  by the id in the refused frame (not `rows[-1]`), its `kind`, its `ended_at` and its reason text.

- Plan line 156, "known nested seat diagnostics use its served ledger only": `_active_rows()` now reads every
  path in the persisted `runner/databases.json` (read-only connections, short timeout, unreadable ledger skipped
  with a diagnostic). A rejected peer still cannot select storage: the read happens in the transport before any
  payload is examined.

- Spec §8's Mac drain bound ("2 seconds after observing it, or up to 10 seconds without observation") is
  asserted with an injected clock and sleep, not a real 10-second wait: `_mac_observer` is driven by
  `seat_runner._clock`/`_sleep`, and the subtest counts the poll calls (≥9 and ≤12 unobserved; ≥1 and ≤4 after
  observation). Recorded choice: a wall-clock assertion would be a slow, flaky test of the same property.

- Spec §8's `complete_mac(leader=…)` signature takes a *live* Popen; the fixture child group is a real process
  group, and `complete_mac`/`complete_vps` are doubles. The success-path subtest asserts the whole run finishes in
  under 5 s, which is what caught a real defect: the cancel watcher was joined with no stop event, so every run
  waited the full 5 s join. It now polls a stop event (`CANCEL_POLL`), and the bound is asserted.

- `seat_runner` now imports `db`, `seat_reports`, `seat_runs`, `seat_sandbox`, `sessions`, `config`,
  `occupancy` and `roster` at module scope. The frozen F9 whole-suite patch-target scanner flagged an early
  version of the test fixture that called `mock.patch.object(target[0], target[1], value)` through a tuple — an
  unresolved receiver. Fixed by making every patch target a literal `mock.patch.object(module, "name", …)`; no
  scanner was edited.

- The `.devrun/px8/facts/{plan-5,dr-4}` and `.devrun/px8/progress.md` paths the plan names are **absent** in a
  clone (`.devrun/` is git-ignored). Recorded, not used: the plan's mechanism text is the authority, exactly as
  Tasks 3–7 recorded.
