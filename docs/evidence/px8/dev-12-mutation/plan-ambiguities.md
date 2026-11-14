# Task 12 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 12 (plan lines 200–210). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §13 (PM launcher and hook boundary), §11 (the PM row),
with **R2, R3, R14** and **AC11**. These choices are additive and stay consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-11-mutation/plan-ambiguities.md`; nothing here
re-opens an earlier choice. In particular this task keeps Task 10's `runtime_roots`/`allocate_area`/
`fixture_*` decisions, Task 11's hook guards, Task 8's `handle_request` orchestration chain and Task 7's
transport untouched, and it adds no new mutmut configuration (Task 12 changes no class-(a) module).

Every plan file:line anchor this task cites was **re-recorded from this tree** (Task 1–11 changed the line
numbers the plan carries); the re-recorded anchors are in `anchors.txt`, produced with the commands quoted
there.

- **Plan line 203, `Count +4 (test_pm_exec, test_pm_registration, test_pm_policy, test_pm_refresh)`** —
  resolved as exactly four new methods in `tests/test_pm_launcher.py` (`PmExecTest.test_pm_exec`,
  `PmRegistrationTest.test_pm_registration`, `PmPolicyTest.test_pm_policy`, `PmRefreshTest.test_pm_refresh`),
  growing that file 1 → 5. Discovery goes 853 → 857, the brief's expected `Ran 857`. Every case matrix is a
  `subTest`; `test_runner_reuse` gains subtests only (13 → 13) and `tests/test_refresh.py` is **not** modified
  (12 → 12): the forwarding regression the plan allows for did not occur, because the refresh path already
  types whatever `ANJIR_CLAUDE_COMMAND` names and the launcher supplies a quoted per-session invocation.

- **Plan line 205, "isolated fixture runner"** — resolved as a real `seat_runner.serve()` on an endpoint below
  this test's owned short TMPDIR whose handler calls the real `seat_runner.handle_request` /
  `seat_runner.register_pm`. It is **not** a child daemon: a child would need a bootstrap script that patches
  the same seams, and a thread keeps every double inside the test process where the ordered call list is
  observable. No test binds the production endpoint (`/private/tmp/anjir-runner-<uid>/sock`), and
  `ensure_runner`/`os.execvpe`/`_spawn` are patched at their call sites.

- **Plan line 205, "patched exec/tty functions"** — resolved as `os.execvpe` (the direct-exec seam) plus
  refusals for `os.dup2`, `shutil.get_terminal_size`, `os.get_terminal_size` and `seat_runner._spawn`. A PM
  launch must not spawn the harness (that would proxy the terminal through a runner subprocess), duplicate or
  replace a terminal descriptor, or read the window size. Each is a named-assertion double, never a skip.

- **Plan line 205, "no descriptors in PM registration"** — pinned twice: the launcher's own request frames all
  carry `fds == ()`, and the fixture runner refuses an extra descriptor on a register frame with `expected 0
  descriptors`. The transport rule is one line in `_serve_connection` (`needed = 3 if … mode == "execute" else
  0`), so a PM, a refuse-mode request and a cancel all require zero.

- **Plan line 205, "exact §13 payload keys and response"** — the payload is exactly
  `{kind, mode, argv, model, project_id, cwd, project_root, worktrees_root, db_path, env}` and the accepted
  response exactly `{run_id, area, profile_path, sandbox_backend, write_list_hash, argv_prefix}`. `validate_payload`
  enforces the payload with `_exact_keys`, and `Connection.accept_pm` sends only the six response keys, so
  neither side can drift silently. `pid`, `area`, `run_id` and `profile_path` are refused as unknown payload
  fields: the runner derives all four.

- **Plan line 205, "PM `log=''` (no seat log is opened) and `command=os.path.basename(argv[0])`; trace remains
  `<area>/st.txt`"** — resolved literally in `_pm_insert`. On the VPS the *prefix* returned to the launcher
  carries `-o <area>/st.txt` and ends at spec §7's `--`; the launcher appends the harness argv itself, so the
  prefix never carries a second copy. `test_pm_registration` asserts both the row values and the trace path,
  and `test_pm_policy` asserts the prefix ends at `--`.

- **Plan line 205, "no run-log-missing warning for the PM row using the Task-1 pointer rule"** — asserted
  through the real `occupancy.context_pointers` / `context_pointer_warnings` on the fixture ledger: a PM row
  produces neither a `run-log` pointer nor a `run-log` warning, and its `harness_ref` (absent here) would still
  be preserved. Mutation `M3d-pm-log-pointer` removes the executed-kind filter and is killed by this subtest.

- **Plan line 205, "recover same live start identity after runner restart, close ended row, new refresh creates
  new immutable profile/row"** — the fixture's "runner restart" is `seat_runner._stop_pm_monitors(...)`, which
  drops the in-process monitors while the persisted rows stay. `recover_pm_sessions(home)` then (a) closes a
  dead row after ingesting, (b) resumes exactly one monitor for a live row and adds none on a second call, and
  (c) never closes a live row. A refresh is a second `register_pm` with a different pid: new run id, new area,
  new profile inode, previous profile bytes and mtime unchanged.

- **Plan line 205, "assert daemon main calls recover_pm_sessions before ready and exactly once"** — the order
  list is `["served_databases", "recover_pm_sessions", "serve"]`, with `serve` patched, so "exactly once before
  readiness" is the list equality, not a call count on an unpatched daemon.

- **Plan line 206, "Only Claude/Pi accepted" and profile-specific executables** — resolved as
  `seat_sandbox.pm_harness_family(argv)`: the basename is the recognized family itself or
  `<family>-<suffix>`/`<family>_<suffix>` for `claude`/`pi` (letters, digits, `.`, `_`, `-` only), because spec
  §13 requires the *actual* profile executable and its args to be preserved instead of replaced by a literal
  `claude` (process rule 45). `codex`, `opencode`, `bash`, `sh`, `python3` and `claudex` all refuse with the
  same sentence. `validate_pm_harness` then runs the **seat** option rules over the normalized family name
  (Claude's explicit `--permission-mode`, Pi's forbidden session flags and `-c` coupling), so there is no second
  validator and a PM's option policy cannot drift from a seat's. `validate_payload` calls the same function, so
  a malformed frame is refused at the envelope as well.

- **Plan line 206, "Set ANJIR_CLAUDE_COMMAND to shell-quoted per-project wrapper invocation preserving actual
  profile executable and args"** — resolved as a **per-session** script
  `<anjir-home>/bin/anjir-pm-claude-<run id>.sh`, mode 0700, whose single `exec` line is
  `<anjir-home>/bin/anjir-pm-claude --project-root … --worktrees-root … --model … -- '<profile executable>' "$@"`.
  The shared stateless wrapper (Task 13 renders it) carries no per-project value; the per-project values live
  in this session's quoted invocation, exactly as §13 requires ("Per-project values live in the quoted
  invocation carried by that session, never in a shared wrapper overwritten by another project's launch").
  `shlex.quote` is applied to every word, so a path with a space and a prompt with quotes round-trip. A Pi PM
  leaves `ANJIR_CLAUDE_COMMAND` alone (its own configured command is not rewritten).

- **Plan line 207, "`register_pm` calls `seat_reports.register_database` after peer/storage validation"** — the
  peer is validated by the transport before `handle_request` is reached, so `register_pm`'s own order is
  `_pm_ledger` (storage) → `register_database` → project → area → expand → profile → row. Mutations
  `M27-register-before-storage-validation` and `M27-register-no-register-database` are both killed.

- **Plan line 207, "Extend strict protocol envelope validation to PM exact register schema, still only
  run/cancel verbs"** — the verb set is unchanged (`VERBS = ("run", "cancel")`); `kind:"pm-session"` selects the
  PM schema inside `validate_payload`, and `mode` must be `register`. A `pm-session` payload with `mode:
  "execute"`, a missing key, an empty argv, a non-Claude/Pi argv or a non-string env value all refuse.

- **Plan line 207, "Add CLI `anjir pm-launch …` before generic db dispatch"** — the arm sits immediately after
  the Task-11 hook guard and before `note_venv_was_broken()`/`db.connect()`, and dispatches to
  `pm_launcher.launch`. It never opens the ledger. The `pm_launcher` import is a module-level
  `import anjirlib.core.pm_launcher as pm_launcher` because the frozen F13 layering scanner
  (`tests/test_cli.py:_layering_violations`) accepts only three `from-import anjirlib…` forms in `cli/main.py`
  and does not permit a new one; adding a map entry or editing the scanner was not an option (§2.8: the
  scanners are frozen).

- **`ANJIR_SEAT_RUN` is removed, not merely not set** — `_env_for_pm` drops the key from the caller's
  environment. A PM launched from a seat-like environment is still a PM (spec §13: "Do not set ANJIR_SEAT_RUN
  for a PM; that tag is only for seats and their control helpers"). Mutation `M23-launch-sets-seat-tag` is
  killed.

- **`mac_profile(..., pm=True)` already existed from Task 2 and is consumed, not re-implemented.** The PM
  subtest asserts the two properties §13 adds: the control-directory deny is present and the run control
  literal is **not** re-allowed, and no `(with report)` tag is emitted. `M23-launch-grants-control` is killed.

- **The PM list is the Task-2 §13 list.** Task 12 changes no policy JSON and no compiler rule except the
  `pm_harness_family` helper; `M23-launch-wrong-trash-mapping` (reversing the reserved-id platform selection) is
  killed by the per-platform subtest. Shared caches appear in **both** the seat and PM lists by spec §13 ("all
  shared caches"), so the "seat grants are not PM grants" subtest compares only the harness-entry ids, and
  `cc-socks`/`~/.npm`/`~/.cache/uv` are deliberately not asserted as seat-only.

- **`cwd` for a PM** — spec §13's payload carries both `cwd` and `project_root`. Resolved as: the cwd must be
  the git root or inside it; a launcher started from an unrelated directory falls back to the git root rather
  than receiving a writable grant for that unrelated directory. The row stores the canonical cwd.

- **VPS portability.** Nothing added here pins behaviour to `sys.platform`: the platform is read through
  `seat_runner._platform()` and `runtime_roots` (both patched in tests), the fixture endpoints are byte-checked
  from the live `$TMPDIR`, `_start_epoch`/`ps` is the same seam Task 7 uses, and the socket/`flock` code is the
  unchanged transport. `test_pm_policy` drives both platforms in-process. The Linux half of the suite is the
  pm's run (`DONE.md` §VPS commands).

- **`tests/support.py` is the sole isolation file** (process §2.3) and this task does not touch it. No mutation
  targets it, so no `env -u` workaround is needed and the `U`/`S` commands ran plainly (case (i)).
