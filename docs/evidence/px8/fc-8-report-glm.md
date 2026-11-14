# FC PX8 Task 8 report claims (glm-5.3)

Repo state checked: HEAD detached at `c4a7f48` (clean except untracked `BRIEF.md`/`DEV-DONE.md`), task range `b984c35..c4a7f48` = commits `c4271c7`, `3d1ef25`, `c4a7f48`. All checks are static reads and `git` read commands only; scratch files under TMPDIR (`$TMPDIR/px8-tests.diff`, `old_recorder.py`, `new_recorder.py`, `old_body.txt`, `new_body.txt`); nothing else written, no tests run, no network.

## Claim 1 — `anjir seat-run` still runs through `seat_recorder.run_seat`: **true**

Trace from the CLI entry to the call:

- `anjir.py:50-55` — the entry script re-exports the CLI from `anjirlib/cli/`:
  - `anjir.py:50`: `import anjirlib.cli.main as cli_main  # ... F13: CLI moved; moved names re-exported below by identity`
  - `anjir.py:51-55`: `from anjirlib.cli.main import (..., main)`; `anjir.py:307`: `sys.exit(main())`.
- `anjirlib/cli/main.py:449`: `sr = sub.add_parser("seat-run")  # PX3 R3: record one headless seat run; command = everything after the options`
- `anjirlib/cli/main.py:32`: `import anjirlib.core.seat_recorder as seat_recorder`
- `anjirlib/cli/main.py:556`: `if a.cmd == "seat-run":  # PX3 R3: before the generic try, so the child's exit status is never remapped`
- `anjirlib/cli/main.py:561`: `return seat_recorder.run_seat(cmd, a.slice, a.phase, a.seat, a.model, a.log, a.override[-1] if a.override else None, a.env, harness_ref=a.harness_ref[-1] if a.harness_ref else None)`

`run_seat` is still defined in the recorder itself — `anjirlib/core/seat_recorder.py:166`: `def run_seat(argv, slice, phase, seat, model, log, override=None, env_pairs=(), stdin=None, stdout=None, stderr=None, harness_ref=None):` — and `git diff b984c35 c4a7f48 -- anjirlib/core/seat_recorder.py` touches only `_resolve_run_actor` (shim, see Claim 3) and `request_run` (refusal-not-recorded client line), not `run_seat`. The old execution path is intact inside `run_seat`: it validates, opens the log `xb`, calls `_resolve_run_actor` + `seat_runs.guard_rules` + `seat_runs._start`, then spawns the child itself — `anjirlib/core/seat_recorder.py:290`: `proc = subprocess.Popen(command, stdin=stdin, stdout=logf, stderr=subprocess.STDOUT, env=child_env)`. The new runner client `request_run` (`seat_recorder.py:69`) has no caller in `anjirlib/` (only `tests/test_seat_runner.py:271` calls it), so the CLI path is unchanged.

Commands: `git status`; `git log --oneline -5`; `grep -n "seat-run\|seat_run\|run_seat" anjirlib/cli/`; `grep -n "seat_recorder" anjirlib/cli/main.py`; `grep -n "def run_seat\|seat_runner" anjirlib/core/seat_recorder.py`; `sed -n '160,212p'/'212,300p' anjirlib/core/seat_recorder.py`; `grep -n "anjirlib\|cli\|main" anjir.py`; `tail -30 anjir.py`; `grep -rn "request_run" anjirlib/ tests/`; `git diff b984c35 c4a7f48 -- anjirlib/core/seat_recorder.py`.

## Claim 2 — exactly three new test methods, nothing else added/removed: **true**

`git diff b984c35 c4a7f48 -- tests | grep -E '^[+-] *def test_'` outputs exactly three lines, all additions, no removals:

```
+    def test_refusal_rows(self):
+    def test_path_validation(self):
+    def test_brief_validation(self):
```

All three are in `tests/test_seat_runner.py` (the only test files touched are `tests/test_seat_actor.py`, `tests/test_seat_runner.py`, `tests/test_seat_runs.py`; the three `def test_` additions all fall in the `test_seat_runner.py` hunks). At HEAD they exist at `tests/test_seat_runner.py:1980`, `:2369`, `:2494`. No `-def test_` line appears, so no test method was removed or renamed.

Commands: `git diff b984c35 c4a7f48 -- tests > "$TMPDIR/px8-tests.diff"`; `grep -E '^[+-] *def test_'` on that diff (via `sh -c 'git diff b984c35 c4a7f48 -- tests | grep -E "^[+-] *def test_"'`); `grep -rn "def test_refusal_rows\|def test_path_validation\|def test_brief_validation" tests/`; `awk '/^diff --git/{f=$3} /def test_(refusal_rows|path_validation|brief_validation)/{print f}' "$TMPDIR/px8-tests.diff"`. (Note: my first two attempts appended `< /dev/null` after the whole pipeline, which rebound `grep`'s stdin to /dev/null and emptying its input — an artifact of my own invocation, not of the repo; the correctly invoked command above is the evidence.)

## Claim 3 — `_resolve_run_actor` moved to `seat_runner.py`, recorder keeps a forwarding shim, moved body unchanged apart from location: **partly**

True parts:

- The body lives in the runner: `anjirlib/core/seat_runner.py:915`: `def _resolve_run_actor(conn, project, seat, model):` with the full logic (no-project / roster_error / non-seat returns, `config.effective`, `occupancy.seat_entry`, `occupancy.select_actor`, the `no-actor` rule).
- The recorder keeps only a forwarding shim — `anjirlib/core/seat_recorder.py:25-33`:
  ```python
  def _resolve_run_actor(conn, project, seat, model):
      """§3.7: (actor, seat_address, gap_line, no_actor_rule) for one run.

      Ownership moved to the host runner in Task 8 (spec §3: `_start` and all run writes belong to the runner);
      this is the temporary private forwarding shim the recorder's still-active `run_seat` path calls until Task
      9 removes it. It is a private name, so it is not a `MOVED_NAME_OWNERS` entry.
      """
      import anjirlib.core.seat_runner as seat_runner
      return seat_runner._resolve_run_actor(conn, project, seat, model)
  ```

Not-unchanged part — the moved body differs textually from `git show b984c35:anjirlib/core/seat_recorder.py:25-46` in two places (diff of the two bodies):

1. The docstring was rewritten: old `"""§3.7: (actor, seat_address, gap_line, no_actor_rule) for one run before any child. …roster, then non-seat."""` → new `"""§3.7: (actor, seat_address, gap_line, no_actor_rule) for one run. Ownership moved here from the recorder in Task 8…"""`.
2. The call `_served_roster_path(conn)` was replaced by an inline equivalent (`seat_runner.py:932-935`):
   ```python
   filename = roster._served_db_filename(conn)
   roster_path = os.path.join(os.path.dirname(filename), "roster.toml") if filename else "roster.toml"
   rule = seat_runs.Rule("no-actor", seat_runs.no_actor_explanation(
       seat, model, seat_runs.suggested_actor_id(), seat, roster_path))
   ```
   old (`b984c35` recorder, lines 43-45) had `…, _served_roster_path(conn)))`. The inlined expression is character-for-character the body of the old helper `_served_roster_path` (`seat_recorder.py:19-22`, which still exists unchanged), so behavior is identical — every executable line's semantics and all return values are preserved — but the body text is not unchanged apart from location.

Verdict: moved + shim as claimed; "unchanged apart from location" holds only semantically, not textually.

Commands: `git show b984c35:anjirlib/core/seat_recorder.py > "$TMPDIR/old_recorder.py"`; `git show c4a7f48:anjirlib/core/seat_recorder.py > "$TMPDIR/new_recorder.py"`; `sed -n '25,46p' "$TMPDIR/old_recorder.py" > "$TMPDIR/old_body.txt"`; `sed -n '915,937p' anjirlib/core/seat_runner.py > "$TMPDIR/new_body.txt"`; `diff -u "$TMPDIR/old_body.txt" "$TMPDIR/new_body.txt"`; `sed -n '14,24p' "$TMPDIR/old_recorder.py"`; `grep -rn "_served_roster_path\|_served_db_filename" anjirlib/core/`.

## Claim 4 — `_start`/`start` gained a trailing `run_id=None`; `None` generates the id exactly as before: **true**

Old (`git show b984c35:anjirlib/core/seat_runs.py`, lines 126-128 and 135-138):

```python
def _start(conn, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason=None,
           actor=None, seat_address=None, harness_ref=None):
    run_id = "r-" + uuid.uuid4().hex[:12]
...
def start(conn, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason=None,
          actor=None, seat_address=None, harness_ref=None):
```

New (`anjirlib/core/seat_runs.py` at `c4a7f48`, lines 126-134 and 141-146):

```python
def _start(conn, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason=None,
           actor=None, seat_address=None, harness_ref=None, run_id: str | None = None):
    """Insert one run row and return its id.
    ...
    The trailing `run_id` lets the host runner supply the trusted id it already allocated an area and profile
    for, so orchestration can never write a row whose id differs from its area/profile/marker. Existing callers
    that omit it keep the old UUID default unchanged (spec §3).
    """
    run_id = ("r-" + uuid.uuid4().hex[:12]) if run_id is None else run_id
...
def start(conn, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason=None,
          actor=None, seat_address=None, harness_ref=None, run_id: str | None = None):
    with db.tx(conn):
        return _start(conn, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason,
                      actor, seat_address, harness_ref, run_id)
```

`run_id: str | None = None` is the trailing parameter on both `_start` (line 127) and `start` (line 142), and `start` forwards it positionally (line 145). When `run_id is None`, the new line 134 evaluates `"r-" + uuid.uuid4().hex[:12]` — the identical expression to the old line 128 — so id generation for omitting callers is exactly as before. (The rest of `_start`'s INSERT and `return run_id` are unchanged per the diff.)

Commands: `git diff b984c35 c4a7f48 -- anjirlib/core/seat_runs.py`; `git show b984c35:anjirlib/core/seat_runs.py | grep -n "def _start\|run_id = \|def start"`; `grep -n "def _start\|run_id = (\|def start" anjirlib/core/seat_runs.py`.
