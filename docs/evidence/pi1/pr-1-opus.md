# PI1 plan review (Opus) round 1

Scope: I read plan revision 1 against spec revision 4 (sha256 `3d803c54…2ecc`, recomputed and matching), the decision rows, the BA round-4 inputs U1–U3, and the so-tip code (`3205dfd`). Plan mode was on, so I ran no dry run and wrote nothing under `.devrun/pi1/dry/`. All evidence below comes from reading the code.

## Findings

**1. Blocking: the planned `Pi.is_alive` returns `False` (dead) on a permission error, but the spec says that case must raise `PiUnknownLiveness`.**
- **Location:** Task 1 Step 3, the `is_alive` bullet: "`os.path.exists(endpoint)` is `False` → `return False`".
- **Evidence:**
  - `os.path.exists` returns `False` on any `OSError`, including `EACCES` on a parent directory. So when the endpoint lookup is denied, the session is reported dead.
  - Spec AC3 says "permission error … → `PiUnknownLiveness` raised". Spec §3.2 says every outcome other than the definite ones raises. Invariant 5 says unknown must never be rendered as dead.
  - The plan's own AC3(e) fixture ("a path under an unreadable directory → `PiUnknownLiveness`") therefore fails against the plan's own code.
- **Fix:** drop the `exists` pre-check. The connect already maps `FileNotFoundError`/`ConnectionRefusedError` to `False` and every other `OSError` to `PiUnknownLiveness`. Alternatively, use `os.stat`: `FileNotFoundError` → `False`, any other `OSError` → raise.

**2. Major: the AC3 "socket that times out" fixture in `test_p03_liveness` does not produce a timeout.**
- **Location:** Task 1 Step 1, item 3(e).
- **Evidence:**
  - A Unix stream socket that listens with backlog 0 still queues the first connection on both Linux and BSD/macOS, so `connect` succeeds and `is_alive` returns `True`.
  - Once the queue is full, macOS refuses immediately (`ECONNREFUSED` → `False`), while Linux blocks until the timeout. The result depends on the OS.
  - The unreadable-directory variant hits finding 1.
  - These kernel facts are reasoned, not run here.
- **Fix:** produce the timeout and permission cases in-process and deterministically: patch `anjirlib.core.adapters.socket.socket` so `connect` raises `socket.timeout` and `PermissionError`, and assert `PiUnknownLiveness` for each.

**3. Major: the mutmut setup breaks the §2.3 rules and binding decision rows. Applied as written, Step 5 of Tasks 1, 3, 4 and 5 cannot run.**
- **Locations:** the mutation table, and Step 5 of Tasks 1–5.
- **Evidence:**
  - **Test files spawn processes.** §2.3 says a module is class (a) only when its `tests_dir` test file spawns no subprocess.
    - `tests/test_pi_adapter.py` spawns processes (`test_p03`, `Popen`).
    - `tests/test_pi_register.py` spawns processes (`test_p13` with a child pid; `test_p12` runs `scripts/verify_frozen_items.py`).
    - The plan's own "caveat" acknowledges this but keeps class (a).
  - **The scratch copy is too small for `test_p12`.** The copy is `cp -R anjir.py anjirlib tests pyproject.toml`: no `scripts/`, no `.git`. `verify_frozen_items.py` needs both (`git show e0129c1:…`), so `test_p12` fails in that copy.
  - **The stanza form differs from every precedent.** The stanzas use strings (`paths_to_mutate = "…"`, `tests_dir = "…"`). Every earlier stanza in `docs/` uses the list form (`docs/plans/2026-10-11-anjir-so.md:58`). Whether mutmut 3.8.0 accepts strings is unverified.
  - **`also_copy` is missing.** Decision row 2026-10-01 "Plan rules…" (1) requires `also_copy` to list `anjir.py` and every directory the tests read. The plan also leaves out that row's rule to rerun survivors by name.
  - **The survivor job is unworkable as scoped.** `tests_dir` = `test_pi_register.py` for all of `sessions.py` (525 lines), `views.py` (447) and `protocol.py` (285) means "kill or justify every survivor" covers hundreds of untouched lines.
- **Fix:**
  - Put the process- and socket-spawning methods (p03, p04, p13, plus the `verify_frozen_items` call in p12) in separate test files and treat those as class (b) with manual rows. Keep the in-process methods as the class-(a) `tests_dir`.
  - Use list form plus `also_copy`, and state the survivor rerun by name.
  - Scope the survivor duty to the changed functions, or include each module's existing in-process test file in `tests_dir`.

**4. Major: Task 3 cannot finish as written.**
- **Location:** Task 3 Step 6, and the first two class-(b) rows ("register arm (Task 3)").
- **Evidence:**
  - Both rows run `-k test_p11_identity_paths`, but that test is written in Task 4 Step 1.
  - Task 3 implements the CLI precedence (flag first, then Claude, then Pi), but no Task 3 test checks it. `test_p09` only covers `--harness pi` with no Claude marker set.
- **Fix:** move the registration-precedence subtests (flag under an inherited `CLAUDE_CODE_SESSION_ID`; no-flag Claude-over-Pi; Codex-only refusal) into a Task 3 method, or move the CLI arm into Task 4. Point the manual rows at a test that exists when they run.

**5. Major: AC4's send-path claims are not tested anywhere.**
- **Location:** Task 2 Step 1, `test_p04_deliver`.
- **Evidence:**
  - AC4 says that with an ack, "`send.send` records `sent`", and that a closed endpoint or a missing ack makes "`send.send` record `failed`".
  - `test_p04` calls only `Pi.deliver` directly.
  - AC9 (`test_pi_delivery_through_send`) uses a fake adapter.
  - So the core of invariant 4 ("no silent success") — the real `Pi.deliver` running through `send.py:134-145` — is never exercised.
- **Fix:** add subtests to `test_p04` that call `anjir.send` to a `pi` session whose adapter is the real `Pi`, with the facts endpoint pointing at the test server:
  - with an ack → `results == {…: "sent"}`;
  - with no listener and with no ack → `failed`, and `deliver` is called exactly twice (the single retry).

**6. Major: Task 6 republishes `facts.json` with the live `ctx.isIdle()`, but the spec fixes explicit values. Using a stored `ctx` in the socket handler also has no evidence behind it.**
- **Location:** Task 6 Step 1, items 2 and 5.
- **Evidence:**
  - Spec §3.3 and R5 say `idle:false` at `turn_start` and `idle:true` at `agent_settled`.
  - The plan writes "the current `ctx.model`/`ctx.isIdle()`". No spike log records what `isIdle()` returns inside `agent_settled` (grep of the spike reports and probes).
  - If it still reads `false` there, the facts stay `idle:false`. Then `Pi.is_mid_turn` is `True` indefinitely, and AC25's `stale` never appears live.
  - The socket handler calls `ctx.isIdle()` on the `ctx` captured at `session_start`. `spike3-probe.ts:14` stores `extCtx` but never calls `isIdle()` outside a handler. This assumption is not named in the plan's dry-run assumptions, which the plan's own Global Constraint (line 30) requires.
- **Fix:** write the literal `idle` values the spec names at each event. Add the stored-`ctx` `isIdle()` use to the named assumptions, with AC15 Step 3 as its live check.

**7. Minor: Review Focus line 1 (a foreign process holds the pid slot → `PiUnknownLiveness`) has no test, although the plan says `test_p03` pins it.** §2.12 requires every Review Focus line to become a test or a mutation row.
- **Location:** Review Focus l.42; Task 1 item 3.
- **Fix:** add a subtest using `facts(pid=1)` (a non-root `os.kill(1, 0)` gives `PermissionError`) → `assertRaises(PiUnknownLiveness)`.

**8. Minor: three of Task 2's four tests cannot fail before Task 2's code exists.**
- **Location:** Task 2 Step 2.
- **Evidence:** `test_p08`, `test_p14` and `test_pi_delivery_through_send` use only Task 1 artifacts (`pi_delivery_state`, `_read_from`, `DELIVERY_PARSERS["pi"]`, a fake adapter). They pass before Task 2, which contradicts the Global Constraint "before implementation it must fail".
- **Fix:** move these three to Task 1, or explicitly label them regression tests with no failing-first step.

**9. Minor: Task 4 gives contradictory instructions for `test_p12`.**
- **Location:** Task 4 Step 1 (includes the `_is_default_name` subtest) vs Step 4 ("Adjust Step 1's method accordingly").
- **Evidence:** a literal developer writes the subtest, sees red, then is told to remove it.
- **Fix:** state the final Task 4 content of `test_p12` in Step 1 only.

**10. Minor: AC22's named method does not exist, and the plan leaves the replacement open.**
- **Location:** Task 5 Step 4; ambiguity 2.
- **Evidence:** `test_f4_move_returns_facade_identity` exists in neither so-ref nor so-tip. The F4 methods are at `tests/test_adapters.py:324` and `:329`; the plan cites `:323`/`:327`.
- **Fix:**
  - Name `test_f4_facade_reexports_are_identical` as the substitute (it asserts the facade identity for `MOVED`).
  - Have the pm record the change to the AC command as a decision row.
  - Correct the line numbers.

**11. Minor: several so-tip line numbers in `sessions.py` are wrong, and they contradict the author's own fact file.**
- **Location:** Task 3 Files/Interfaces; Task 4 Files.
- **Evidence:** so-tip has `register_claude` at `:434-460`, `caller_session` at `:463-468`, `_caller_row` at `:471-477`, `_caller_name` at `:480-487`, `register_operation_data` at `:507-525`, and `_bind_session` at `:374-400`. The plan cites `:443-472`, `:452-457`, `:460-467`, `:470-478`, `:517-536` and `:368-394`. `.devrun/pi1/facts/plan-1/core-code-facts.txt` shows `caller_session` at 463.
- **Fix:** take the line numbers from the fact file, and re-check them in pm step 0.

**12. Minor: the adapter fixtures for `test_p13` and `test_p15` do not reach the paths their ACs claim.**
- **Location:** Task 5 `test_p13`; Task 1 `test_p15`.
- **Evidence:**
  - `PiRegBase` puts a `Fake` into `self.ad["pi"]`. `test_p13` passes `adapters=self.ad`, so its unreadable-facts subtest never calls `Pi.is_alive` and cannot show `alive=?`.
  - `test_p15` names no adapter with `log_path`. The `Fake` class has none (`tests/support.py:306`), so `_log_size` returns `None`, the offset is never recorded, and `delivery_state` returns `None` without reading the `unmatched` record.
- **Fix:**
  - `test_p13`: use `{**self.ad, "pi": adapters.Pi}`.
  - `test_p15`: use the existing `FakeLog` (`tests/support.py:353-360`) pointed at the Pi directory, or the real `Pi`.

**13. Minor: U3 is applied to the wrong part of AC15.**
- **Location:** Task 6 Step 3, items 2 and 4.
- **Evidence:**
  - U3 asks QA to observe an unmatched delivery as `unacked`, then `stale`, in `anjir log --conv`. Step 3.4 has no unmatched observable.
  - Step 3.2 cites U3 for an idle delivery and expects `unacked` → `busy`. But the extension writes `injected` before the ack (spec §3.3), so `unacked` cannot be observed for an idle delivery.
- **Fix:** add the unmatched observation to Step 3.4. Drop `unacked` from Step 3.2.

**14. Minor: AC12's "flag before any stdin read" is never tested with a stdin payload.**
- **Location:** Task 4 `test_p11`, registration-precedence bullet.
- **Evidence:** every subtest uses the environment variable only. The stdin read is the stated reason for deciding the flag first (spec §3.4; so-tip `cli/main.py:691-695`).
- **Fix:** add a subtest with `sys.stdin` patched to a non-TTY `StringIO` holding `{"session_id": "c1"}`, no Claude environment variable, and `--harness pi` → the Pi row is registered and stdin is left unread.

**15. Minor: Task 8 deviates from binding rules and has two wrong commands or paths.**
- **Location:** Task 8.
- **Evidence:**
  - Decision row 2026-10-01 (2) requires the release and docs tasks to be marked "after review and QA". Task 8 depends only on Tasks 1–7.
  - The final gate omits the `PATH="$HOME/.anjir/venv/bin:$PATH"` prefix that Task 7 uses. `gate.sh` runs `env -i … python3`, which is the system 3.9.6 per the plan's own Global Constraints.
  - The retro copy path `docs/.devrun/pi1/plan-ambiguities.md` does not exist.
- **Fix:** mark the dependency on review and QA OK, add the PATH prefix, and use `.devrun/pi1/plan-ambiguities.md`.

**16. Minor: the extension does not create `events.jsonl` at `session_start`, though the spec says it should; and the `whoami` guard condition is not stated.**
- **Location:** Task 6 Step 1 item 1; Task 4 Step 3.
- **Evidence:**
  - Spec §3.2 and §3.3 say the extension creates both files before it registers. The plan's per-record `appendFileSync` creates the file only at the first record.
  - The plan changes only the text of the `whoami` guard message. The condition `if not (tid or sid)` (so-tip `cli/main.py:283`) must also include `pid`.
- **Fix:** create or touch `events.jsonl` (append mode) at `session_start`. State the guard condition as `tid or sid or pid`.

## Facts I could not verify

- How Unix-socket backlogs behave on macOS and on the Linux VPS (findings 1 and 2). These come from kernel semantics; I did not run them, because plan mode allowed no socket files.
- Whether mutmut 3.8.0 accepts the string form of `paths_to_mutate`/`tests_dir` in `pyproject.toml` (no mutmut source available, no network).
- What `ctx.isIdle()` returns inside `agent_settled`, and whether a `ctx` stored at `session_start` stays valid in socket callbacks and across `/new`.
- The SO result after SO Tasks 11–14 (the SO-result base count 789, and the line drift in `cli/main.py`, `views.py`, `sessions.py`, `anjir.py`).
- Whether new test files trip the whole-suite patch scanners (F6/F7/F9) in their final form. I could not check this without the test code.

blocking: Task 1 `Pi.is_alive` uses `os.path.exists`, which turns a permission error on the endpoint path into `False` (dead), against AC3 and invariant 5 — and the plan's own AC3(e) fixture fails under that code
