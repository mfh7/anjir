# Task 11 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 11 (plan lines 188–197). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §13 (PM launcher and hook boundary), R15, AC12. These
choices are additive and stay consistent with `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` …
`dev-10-mutation/plan-ambiguities.md`; nothing here re-opens an earlier choice. In particular this task keeps
Task 10's `tests/support.py` fixture helpers, `runtime_roots`/`allocate_area` and Pi-continuation decisions
untouched, and it adds no new mutmut configuration (Task 11 changes no class-(a) module).

- **Plan line 192, `Files: … tests/test_pm_launcher.py` with `test_hook_noop`, Count +1** — resolved as exactly
  one new method, `HookNoopTest.test_hook_noop`, in the new `tests/test_pm_launcher.py` (0 → 1 methods there).
  Task 12's `test_pm_exec`/`test_pm_registration`/`test_pm_policy`/`test_pm_refresh` are **not** anticipated.
  Discovery goes 852 → 853, the brief's expected `Ran 853`. The plan's "Files" list names only
  `test_pm_launcher.py` as created; the two existing handoffs/outbox methods gain **subtests only**, so their
  method identity is unchanged (54 and 45, `methods.txt`).

- **Plan line 194, "Also add the direct hook poison/empty-tag cases as subtests in the two existing handoffs/
  outbox methods named above"** — resolved literally as subtests inside
  `TestSessionStartMain.test_session_start_controlled_attended_zero` (`tests/test_handoffs.py:501`) and
  `TestCodexStop.test_outbox_in_turn_is_delivered_and_removed` (`tests/test_outbox.py:63`), the two methods the
  plan's Files line names. Each subtest covers four tag values — `"r-000000000000"`, `"x"`, `""`, unset — so
  both the suppression and the "empty/unset takes the normal existing path" half are pinned per carrier. No new
  method is added to either file.

- **Plan line 194, "using package imports and injected adapters/clock/input, no real subprocess"** — resolved as:
  the CLI paths run through the package's `anjir.main` entry with `mock.patch.object(sys, "stdin", …)` and
  `contextlib.redirect_stdout/redirect_stderr`; the direct callers receive `stdin=`/`env=`/`adapters=`/`now=`
  keywords; the ledger is the shared `Base` fixture's real SQLite file (an in-process database, not a process).
  The only real child process anywhere in this task's evidence is the *suite itself* being run by `unittest`.

- **Plan line 194, "poison stdin.read, note_venv_was_broken, bootstrap/db.connect, direct connection.execute and
  hook registration/lineage/outbox paths"** — resolved as two shared doubles in `tests/support.py`
  (`_PoisonAccess`, `_seat_tag`) plus per-site `mock.patch.object` seams. `_PoisonAccess` **records** each
  attribute/item/call/truthiness access and *then* raises, because `handoffs.session_start_main` catches
  `BaseException` by contract: a raised poison alone could be swallowed, so the recorded list — not the
  exception — is the assertion channel. The caller-owned connection in the outbox carrier is a
  `RecordingConn` wrapper whose `__getattr__` records and raises, which pins "never touch/close caller-owned
  conn" even for a suppressed path that returns before any SQL.

- **Plan line 195, the exact CLI guard** — applied byte-for-byte as written:
  `if a.cmd in ('codex-stop', 'session-start') and os.environ.get('ANJIR_SEAT_RUN'): return 0`, immediately
  after `a = p.parse_args(argv)` and the pre-existing `restore` arm (which must stay first, per its own comment)
  and **before** `note_venv_was_broken()` (`anjirlib/cli/main.py:487-489`). `restore` is deliberately not in the
  suppressed set: the plan names only the two hook commands, and `tests/test_snapshot_so.py` pins that `restore`
  precedes the marker write.

- **Plan line 195, "In session_start_main after env choice before deadline/input"** — applied as
  `if env.get("ANJIR_SEAT_RUN"): return 0` after `env = os.environ if env is None else env` and before
  `conn, text, claimed = …`/`_deadline(…)`/the stdin read (`anjirlib/core/handoffs.py:514-516`). It reads the
  *effective* `env` (the injected mapping when a caller passes one), not `os.environ`, so the guard follows the
  same environment the function's own body would use.

- **Plan line 195, "In codex_stop before adapters/now/payload"** — applied as
  `if os.environ.get("ANJIR_SEAT_RUN"): return` as the first statement of the function
  (`anjirlib/core/outbox.py:207-208`), keeping `codex_stop`'s existing no-value return convention (the plan
  allows "direct codex_stop may retain its no-value return convention").

- **Plan line 195, "Never touch/close caller-owned conn on suppressed direct call"** — pinned by the
  `RecordingConn`/`touched` assertions in both carriers, and mutated by `M22-outbox-touch-caller-conn` and
  `M22-outbox-close-caller-conn`.

- **Plan line 194, "`test_hook_noop` remains the only new method"** and the plan's M22 note that handoffs/outbox
  are manual (b) carriers — resolved by running **no** mutmut for this task and recording 17 independent manual
  edits. The frozen structural scanners were not edited and no scanner-exempt copy was attempted.

- **Tag semantics.** "Nonempty" is implemented as truthiness of `os.environ.get(...)`/`env.get(...)` (an empty
  string is falsy). The reversal mutants use `'ANJIR_SEAT_RUN' in os.environ` / `"ANJIR_SEAT_RUN" in env`, so
  the empty-tag property is independently killed rather than assumed. This matches spec R15's "nonempty" wording
  and `tests/support.py:in_seat()`'s existing `bool(os.environ.get("ANJIR_SEAT_RUN") and …)` reading.

- **VPS portability.** Nothing added here pins behaviour to `sys.platform`. The guards read only
  `os.environ`/the injected `env` mapping; the carriers build their own temporary directories through the shared
  `Base` fixture, and the CLI paths are driven in-process. The Linux half is the pm's run (`DONE.md` §VPS).

- **`tests/support.py` is the sole isolation file** (process §2.3) and this task touches it. No mutation in this
  task targets it — it is the measurement instrument for every M22 row — and no `env -u` workaround is needed
  because no mutation targets an isolation file (`protocol.py`/`support.py`) and the carriers do not spawn
  harnesses. The task's `U`/`S` commands ran plainly, as the process rule's case (i) allows.
