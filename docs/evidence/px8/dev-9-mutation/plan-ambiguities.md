Task 9

Consistency with the earlier ambiguity files (`dev-3/4/5/6/7/8-mutation/plan-ambiguities.md`): every choice below
is additive and keeps the earlier ones. In particular Task 8's choices still hold — `self_test` reads its
project prefix out of `expanded["area"]`, the Mac self-test runs through the one `write_profile` writer, the
daemon keeps its private `--anjir-home` flag, `_start` keeps its trailing `run_id`, and `_resolve_run_actor`
stays a private name with no `MOVED_NAME_OWNERS` entry (now owned only by the runner).

- Plan line 170, "First add `test_cli_guards` … Run `U test_seat_runner.py` and `U test_seat_runs_process.py`;
  expect old parser/local-spawn assertions to fail before the switch": the plan does not say *how* to show the
  pre-switch red state, because both files must stay green on the pre-switch tree for Task 8's gate. Resolved:
  the new/migrated tests were written first, then the **product** bytes were reverted to `872bbb6` and the four
  suites run (`.devrun/px8/dev/20261020T053017Z-red9-product-reverted.out`, copy
  `docs/evidence/px8/dev-9-mutation/red-before-switch.txt`): `test_seat_runs_process` 22 failures + 2 errors,
  `test_seat_runner` 3 failures + 5 errors, `test_seat_actor` 3 failures + 2 errors, `test_occupancy` OK (its
  only changed assertion, "no executed row", holds both before and after). The reverted product bytes were
  restored from saved copies and verified byte-equal (`restored ok`, SHA-256 printed for all three files).

- Plan line 171, "extend `run_seat(..., brief=None, resume_run=None)`": the plan does not say what a missing
  `brief` does when `run_seat` is called **in-process** by an existing test. Resolved: `brief=None` is a
  preflight refusal with the CLI's own message (`--brief FILE is required: every executable launch carries one
  brief`) only after the project identity is known, so `test_occupancy.py:test_t14`'s "not in the git index"
  assertion keeps its precedence; every in-process caller in the tests passes `brief=`. `resume_run` is accepted
  and refused with `--resume-run is not available yet` (Task 10 wires it).

- Plan line 171, "Snapshot absolute served state ledger via current bootstrap resolution, not daemon env":
  "current bootstrap resolution" is `db.db_path()` (the `ANJIR_DB` choice the CLI itself uses), resolved to an
  absolute path in the client. The runner never reads `ANJIR_DB`. The fixture runner therefore exports
  `ANJIR_DB` to every CLI subprocess it starts (`RunnerHarness.cli_env`), so no test can reach the real
  installation's default ledger.

- Plan line 171, "Retain the eleven removals/env-name-only diagnostics": the eleven removals now happen in the
  client (`seat_recorder._child_env`) and the *names* travel in the payload (`env_names`); the runner prints them
  on the start line. Resolved: `_child_env` is the single removal site, `env_names` is the single name source,
  and `test_s16_env` pins both (the child sees no secret, the start line names only variables).

- Plan line 171, "Send preflight refusals as refuse-mode requests, no fds": the plan does not say which CLI
  lines a refusal prints once the reason comes back from the runner. Resolved: the runner's `refused` frame text
  is the single source; the client re-shapes it into the historical lines only when every rule named is one
  `--override` may bypass (`model-separation`, `no-first-pass`, `claude-after-ok`, `claude-two-blocks`,
  `no-actor`), so a hard refusal (`no-project`, brief, log, ledger, harness, self-test) prints the reason alone
  and never the `--override` hint. `_RULE_SPLIT` splits a multi-rule reason on the rule names, not on `"; "`
  (an explanation contains `"; "` too).

- Plan line 171, "No seat-run call to ensure_runner and no local Popen": resolved as a structural fact, not a
  flag: `seat_recorder` imports no `subprocess`, and `run_seat` reaches the runner only through the private
  `_runner_client()` seam. `M19-recorder-local-spawn-fallback` proves the absence of a fallback.

- Plan line 172, "one explicitly started test runner": resolved as **one fixture runner per test** (a test
  Python script below TMPDIR importing the production `serve`/`handle_request`), started by
  `RunnerHarness.start()` and stopped by its registered cleanup with a bounded wait plus a `poll() is not None`
  assertion. The in-process carriers (`test_s19`, the CLI cases that cannot spawn a nested CLI) use
  `LocalRunner`, a `serve` thread on a *second* endpoint below the same TMPDIR, so the started fixture daemon is
  never touched by them.

- Plan line 172, "Retarget in-process race patches from recorder to runner (`test_seat_runs_process.py:395-446`),
  preserve race assertion": the line numbers name the pre-switch file. Resolved: the patches now target
  `seat_runner.seat_runs.guard_rules` / `seat_runner.seat_runs._start` / `seat_runner.db.tx` and the race
  assertion (`B must not enter guard_rules while A holds the transaction`, then exactly one executed row and one
  refusal) is unchanged in meaning. The subtest name and the method identity are the same.

- Plan line 172, "Existing tests whose deliberate child drops ledger or writes it (`test_seat_runs_process.py:97`)
  now assert refusal/no ledger mutation rather than grant ledger writes": that anchor is the
  `DROP TABLE seat_runs` child in `test_s09`. Resolved: the fixture backend has no sandbox, so a child *can*
  drop the ledger; the subtest now asserts the two properties that are still true and load-bearing — the served
  ledger is never a grant of the run it records (computed from the real `expand_policy`) and a close-time
  reporting failure is a diagnostic that never changes the client's raw status (`not finished in database`,
  exit 3). The real "child cannot write the ledger" property is a backend property verified by Tasks 16/17, and
  the plan's own text already defers it there.

- Plan line 172, "Repurpose no-project override cases to hard refusal, log fallback no longer accepted": resolved
  as hard refusal in both `test_s15` and `test_r02`, with `--override` still refused, no log created, one ended
  `kind=refusal` row, and `not started; --override REASON starts it` **absent** from stderr.

- Plan line 172, "`test_occupancy.py:314-322,996-1002` asserts no executed row on refusal, not necessarily zero
  total rows": `:314-322` is repurposed exactly so (`kind IS NULL OR kind='seat'` count is 0, the log is absent).
  `:996-1002` needs no change: both calls are argument/parse refusals that never reach the runner, so the
  executed count is still 0 and the row count is still 0. Recorded here rather than edited, because editing it
  would have added churn without changing what it proves.

- Plan line 173, "Remove Task 8's temporary private actor forwarding shim": removed together with the now-unused
  `_served_roster_path` helper in the recorder. The FC-8 report (`docs/evidence/px8/fc-8-report-glm.md`, Claim 3)
  showed the runner's body is not textually identical to the old recorder body (docstring plus the inlined
  `_served_db_filename` expression). Resolved by test, not by inspection: `test_r01_refusal_override` drives the
  **CLI** path and pins the actor (`actor=ana seat_address=dev@pp`), the no-actor refusal text (including the
  suggested actor id and the roster path) and the overridden no-actor note, which is exactly the behaviour the
  inlined expression produces. `test_r02_exemptions` pins the three gap lines (non-seat, invalid roster,
  non-effective selection). So the CLI path now gets the runner's behaviour, and the recorder has no actor code.

- Plan line 173, "S (849 assumption)": measured **849**, `OK`
  (`.devrun/px8/dev/20261020T054207Z-S-849.{out,err}`; copy under `docs/evidence/px8/dev-9-mutation/`).

- Count "+1 (`test_cli_guards`); cumulative +31, **849**": resolved as exactly one new method
  (`CliGuardsTest.test_cli_guards` in `tests/test_seat_runner.py`), and the four touched test files keep every
  old method identity: 63 → 64 (`methods.txt`), no removals.
