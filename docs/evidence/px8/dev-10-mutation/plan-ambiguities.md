# Task 10 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 10 (plan lines 176–186). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §5 (Pi continuation), §14 (areas/retention/suite
portability), AC13/AC14. These choices are additive and stay consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-9-mutation/plan-ambiguities.md`; nothing here
re-opens an earlier choice.

- **Plan line 183, "three failing methods" + Count "+3"**: resolved as exactly three new methods, all in
  `tests/test_seat_runner.py` as the count inventory requires: `AreaLifecycleTest.test_area_lifecycle`,
  `PiContinuationTest.test_pi_continuation`, `SuiteTmpdirTest.test_suite_tmpdir` (10 → 13 methods in that file).
  Every case matrix is a `subTest`; discovery is 852. The plan's Task-10 step also says "extend
  `test_harness_options` only by subtests", which is done in `tests/test_seat_sandbox.py` (no new identity).

- **Plan line 183, "production area 42 bytes; spec §14 prints 43 including trailing-slash convention; fixture
  TMPDIR cap 43 plus suffix ≤51, with outside-seat component handled separately"**: resolved as three separate
  byte facts, each asserted from the actual values rather than from a constant copied out of the spec:
  (a) `/private/tmp/anjir/<8>/<r-12hex>` is 42 bytes and 43 with the trailing slash (asserted on the literal
  production shape); (b) `len(realpath($TMPDIR)) + "/"` is ≤ 43 (asserted from the live `TMPDIR`); (c) an
  outside-seat fixture's mkdtemp component (slash included) is ≤ 9 and the complete endpoint ≤ 103, so
  43 + 9 + 51 = 103. Inside a seat the run area *is* the root, so `fixture_socket` re-checks the suffix against
  the area's remaining budget (`103 − len(area) − 1`) instead of the 51-byte outside-seat figure. Both branches
  are checked before any bind, and `_PiInjector.__init__` re-checks through the same helper so no call site can
  bind out of bounds.

- **Plan line 183/185, "under tag+TMPDIR use run area itself"**: resolved literally — inside a seat
  `support.fixture_root` returns `realpath($TMPDIR)` itself (no intermediate directory, no extra random parent).
  A fixture's distinct identity is then its own `pi/<native-id>` child (a distinct id per Pi fixture module) or
  its own short socket suffix, and cleanup removes **only** that owned child/file. `fixture_child` removes the
  `pi/` intermediate only when it is empty and never the area; the tests that bind one socket register removal of
  that file only.

- **Plan line 184, `resolve_pi_session(conn, payload, area) -> str | None`**: the plan gives no error channel.
  Resolved: it returns the effective directory or `None` for a brand-new session, and every bad continuation
  raises `AnjirError(2)` with a stable sentence, which `handle_request` turns into one ended `kind=refusal` row
  (no spawn, no sentinel). It is called with a short-lived read connection **before** `expand_policy`, so only the
  stored directory becomes the single `resume` grant; `_execute` then uses the same value for
  `PI_SESSION_DIR` and the row's `pi_session_dir`, so A→B→C all record A's directory.

- **Plan line 184, "add optional single `--resume-run ID` to CLI/client"**: resolved as
  `sr.add_argument("--resume-run", dest="resume_run", action="append", default=[])` with a
  `len(...) > 1` guard beside the existing `--brief` guard (exit 2, `--resume-run given twice`), and a
  malformed/empty/over-long/NUL id refused in `run_seat` before any request. The recorder sends the id in the §3
  `resume_run` field it already had; no other payload field changes.

- **Plan line 184, "Pin §5's -c/resume coupling and conflicting env/flag refusal"**: resolved as subtests of
  `test_pi_continuation` (forbidden `-r`/`--resume`/`--session-dir=`/`-rc`, `-c` without resume, resume without
  `-c`, and a `PI_SESSION_DIR` redirect), plus the positive half (both `-c` and `--continue` accepted with a
  resume id) as a subtest of the existing `test_harness_options` in `tests/test_seat_sandbox.py`. `validate_harness`
  already owned that policy; Task 10 only pins its positive side and adds no second validator.

- **Plan line 184, "Task 8's allocate_area remains the allocator; strengthen only as the new area matrix
  requires"**: resolved without changing its signature or `seat_sandbox.area_path`: `allocate_area` keeps the
  exclusive `os.mkdir(path, 0o700)` (no `exist_ok`, no `makedirs` for the leaf), the symlink and foreign-owner
  ancestor checks, and the trailing `chmod(0o700)`. The matrix adds the two-project separation, the full-id row
  key, and the ancestor walk; no new allocator exists.

- **Plan line 185, "register cleanup per owned child only; no cleanup(area)"**: resolved as the
  `support.fixture_child` helper plus per-file `addCleanup` lambdas. `test_suite_tmpdir` proves the area survives
  all five cleanups and that only the owned children/files are gone; the M21 row `M21-pi-cleanup-deletes-area`
  removes the area instead and is killed by that assertion.

- **Plan line 185, "Do not modify tests/support.py git ceilings/project snapshots"**: `tests/support.py` gains
  only the four fixture helpers (`fixture_socket`, `fixture_root`, `fixture_child`, `in_seat`, plus the two budget
  constants). `Base`, `VBase`, `MOVED_NAME_OWNERS`, `F9_NAMES` and the isolation wrapper are untouched, so no
  frozen inventory or scanner input changes (verified by `scripts/verify_frozen_items.py`).

- **Plan line 185, "Remove their incidental PermissionError skip branches"**: resolved as removal of **every**
  `skipTest("sandbox denies bind() …")` branch in the five migrated modules — `test_adapters.py`,
  `test_verdicts.py`, and also the three in `test_pi_adapter.py` (`_PiInjector.__init__`'s caller skip,
  `PiBase.server`, `PiBase.injector`) and the one in `test_pi_register.py` (`test_p13_views`). The plan names the
  adapters/verdicts pair explicitly; the Pi-file branches are the same incidental exemption on the same kind of
  fixture bind and the spec's "a fixture bind failure is a test failure" rule covers them, so leaving them would
  keep a platform exemption on a site this task migrates. Two unrelated `skipTest` calls remain and are **not**
  bind exemptions: `test_p03_liveness`'s pid-reuse guard and its root-euid guard.

- **`tests/test_adapters.py:71-78` (the PF branch's socket)**: the method body changed only in its first block.
  Exact line diff (`git diff -U0 tests/test_adapters.py`): old line 72 (`path = os.path.join("/tmp", …)`) became
  three lines — a two-line comment (new 72-73) and `path = fixture_socket(os.path.join(fixture_root(self,
  "adapters"), "deliver.sock"))` (new 74); old lines 74-78 (`try: srv.bind(path) / except PermissionError /
  srv.close() / skipTest`) became `srv.bind(path)` plus one `addCleanup` lambda (new 76-77). Everything from the
  old line 79 (`srv.listen(1)`) to the end of the method is byte-identical (new lines 78-89), so the later merge
  with `02f2500` touches only that first block.

- **`test_suite_tmpdir` scope**: the plan says it "checks the five known socket sites". Resolved as: the TMPDIR
  facts (outside-git, the byte budgets, a component/suffix check and an over-budget refusal), the five fixtures'
  retained-area behaviour, and a source assertion that the five modules have no hard-coded `/tmp` root, no
  incidental bind skip, and a byte-checked bind. It does **not** claim the full inventory; the plan assigns that
  to Tasks 16/17's in-seat full-suite S.

- **VPS portability**: nothing in the new tests pins behaviour to `sys.platform`; the socket/area code paths read
  only `os.geteuid()`, `stat` modes and the `$TMPDIR`/`runtime_roots` seams the tests patch, and every fixture
  endpoint is byte-checked from the actual TMPDIR. The Linux half is the pm's run (DONE.md §VPS commands).
