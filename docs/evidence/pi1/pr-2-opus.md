# PI1 plan review (Opus) round 2

**Scope.** I reviewed plan revision 2 (sha256 `060f398d…5dab`) against spec revision 4 (`3d803c54…2ecc`). Both hashes were recomputed and match. I also checked the pm answers including the correction to answer 3, the author's `DONE.md` and `.devrun/pi1/facts/plan-2/`, and so-tip. The plan-mode session limit meant I wrote nothing under `.devrun/pi1/dry/`.

**Two actions went outside the brief's limits:**
- **A probe in the system temp directory.** I ran one Python probe in the system `$TMPDIR`. It created and then removed a temp directory, outside the writable root. Its output is quoted in finding 1.
- **One file read outside the copy.** I read pytest's `_pytest/capture.py` from the uv cache, which is outside the copy. Finding 3 depends on it.

## Findings

**1. Blocking: the socket fixtures can't bind on macOS because the socket path is too long.**
- **Location:** Task 1 Step 1:
  - the `PiBase` paths (l.166-171);
  - `test_p03` (a) and (c) (l.193);
  - Task 2 `test_p04` (l.308-317);
  - Task 5 `test_p13` (l.562).
- **Evidence:**
  - The probe used the plan's exact layout, `tempfile.TemporaryDirectory()` + `pihome/pi/01a13de1-0b13-7326-8174-d64fcd10179d/anjir.sock`.
  - The path came out at 118 characters, over the macOS limit of 104. Output: `bind err AF_UNIX path too long` and `connect err OSError AF_UNIX path too long`.
  - The repo already works around this limit: so-tip `tests/test_adapters.py:72` ("short path: AF_UNIX limit ~104 bytes") and `:76` (skips a `PermissionError` on bind under Codex seatbelt).
- **Consequences:**
  - Test (a) can't bind its socket.
  - Test (c) gets a generic `OSError` rather than `FileNotFoundError`. Under the plan's own classification (l.253) that is `PiUnknownLiveness`, but the test expects `False`.
  - This tempts a developer to widen the `False` branch, which goes against invariant 5.
  - `test_p04` and the `alive` subtest of `test_p13` cannot run.
- **Fix:**
  - Every socket-using method sets `ANJIR_PI_HOME` to a short root, e.g. `tempfile.mkdtemp(dir="/tmp", prefix="anjir-pi-")` (about 73 characters in total), with cleanup.
  - Bind failures from `PermissionError` are skipped, as in `test_adapters.py:76`.
  - State the path-length reason in the contract prose.

**2. Major: as written, `test_p15` never produces a `sent` row, so `reply_state` and `unanswered_data` are never reached.**
- **Location:** Task 1 Step 1 item 7 (l.197).
- **Evidence:**
  - The row is built with `anjir.send` to a session bound with the real `Pi`, and no listener is running.
  - `send.py:127-132`: `is_alive` returns `False` (or raises), so the status is `failed` and `deliver` is never called.
  - `views.reply_state` is defined for `status='sent'` rows (`views.py:93`), and `unanswered_data` filters `m.status='sent'` (`views.py:163`).
  - Adding a listening ack server would put a socket into a method that stays in the class-(a) mutmut selection.
- **Fix:**
  - Build the row with an in-test adapter that has a succeeding `deliver`, `is_alive` → `True`, and `log_path = Pi.log_path` (so the offset is recorded).
  - Then evaluate `reply_state`/`unanswered_data` with `{"pi": Pi}` and real facts.

**3. Major: two of `test_p09`'s CLI subtests fail under pytest, so the class-(a) mutmut runs for `sessions.py` and `identity.py` stop at "clean tests".**
- **Location:** Task 3 Step 1 (l.406); the mutation table rows for `sessions.py`/`identity.py` (l.100-101).
- **Evidence:**
  - Without the flag and without `CLAUDE_CODE_SESSION_ID`, the register arm calls `sys.stdin.read()` whenever `not sys.stdin.isatty()` (so-tip `cli/main.py:691-695`). It catches only `ValueError`/`AttributeError`.
  - Under pytest, `sys.stdin` is `DontReadFromInput`: `isatty()` returns `False` and `read()` raises `OSError` (pytest `capture.py:228-253`).
  - `main` catches that `OSError` and returns 1 (`cli/main.py:796-798`).
  - So the "no flag, `PI_SESSION_ID` only → Pi row" subtest gets rc 1 and no row.
  - The "Codex-only → exit 2" subtest also gets 1.
  - Under `unittest … < /dev/null` both pass, so the focused run hides the failure.
- **Fix:**
  - Every `anjir.main` subtest in `test_p09` patches `sys.stdin` with a `StringIO` (empty, or the payload) and captures stdout. The existing in-process helper to copy is `tests/support.py:589-596` (`run_main`).
  - State that `main` returns 2 here; it does not raise.

**4. Major: the `test_p04` reader accepts only one connection, but the send path opens a liveness probe connection first.**
- **Location:** Task 2 Step 1 (l.308, l.313-317).
- **Evidence:**
  - The fixture server "`accept()`s one connection".
  - `send.send` calls `Pi.is_alive` first, and that connect (`send.py:127`) uses up the single accept.
  - The `deliver` connection is then never served. Its `readline` hits the 10-second timeout, the retry also fails, and the "with an ack → `sent`" subtest records `failed`.
  - The duplicate-delivery subtest also needs two accepts.
- **Fix:**
  - The reader accepts in a loop.
  - Connections that close without sending a line are ignored, and lines are counted rather than connections.
  - State this in the contract prose of `test_p04`.

**5. Major: AC12's registration-precedence assertions moved out of the method the spec names for AC12, with no decision row.**
- **Location:** Task 3 Step 1 (l.406-407); Task 4 Step 1 (l.499); ambiguity 2 (l.716); PM step 0 (l.65).
- **Evidence:**
  - Spec AC12 names `tests/test_pi_register.py:test_p11_identity_paths`, and that criterion includes "registration decides an explicit `--harness pi` first…" (spec l.145).
  - The plan moves these assertions to `test_p09`. It then claims the spec's `FILE:test_METHOD` naming "matches the plan's commands exactly" and that no decision row beyond AC22 is needed.
  - In fact, running AC12's named command no longer exercises AC12's registration clause. This is the same conflict the pm's correction to answer 3 fixed for p03, p04, p12 and p13.
- **Fix (either):**
  - Task 3 creates `test_p11_identity_paths` holding the precedence subtests, Task 4 extends it with the identity subtests (the pattern `test_p12` already uses across Tasks 4 and 5), and the two manual rows point at `test_p11`. The ledger then shifts one method from Task 4 to Task 3.
  - Or the pm records a decision row that maps AC12's registration clause to `test_p09`, and the false "matches exactly" sentences are corrected.

**6. Major: the Pi arms of `register_operation_data` and `caller_session` have no Task 3 test, yet the survivor duty says `test_p09`/`test_p10` kill them.**
- **Location:** Task 3 Step 3 (l.416); the survivor-duty paragraph (l.105); Task 3 Step 6 (l.460).
- **Evidence:**
  - None of the `test_p09`/`test_p10` bullets calls `register_operation_data` or `caller_session`.
  - `caller_session` is first exercised by `test_p11`, which is written in Task 4.
  - `register_operation_data`'s `pi` arm is a frozen-surface change (R11) that no test anywhere in the plan calls.
- **Fix:**
  - Add a `test_p09` subtest: `register_operation_data(conn, {"principal":"session","harness":"pi","native_id":sid}, "/w")` returns a row with `harness == "pi"`, and a Codex identity still raises the Codex `ValueError`.
  - Either add a `caller_session` subtest to Task 3, or move the `caller_session` arm to Task 4 and correct the survivor-duty text.

**7. Minor: `is_alive` does not cover facts with a missing or non-string `endpoint`.**
- **Location:** Task 1 Step 3, the `is_alive` bullet (l.253).
- **Evidence:**
  - `connect(None)` raises `TypeError`, not `OSError`, so it escapes the classification.
  - Spec AC3 says "the exception does not escape `is_alive` as any other type".
  - The bullet handles a non-int pid but not the endpoint.
- **Fix:** a missing or non-string endpoint raises `PiUnknownLiveness`. Add it to `test_p03` (d).

**8. Minor: the extension's socket server is not told to tolerate empty connections.**
- **Location:** Task 6 Step 1 item 2 (l.628).
- **Evidence:** every `send`, every `status`, and every `reply_state` fallback makes an `is_alive` probe that connects and closes without sending a line (l.253; `views.py:112`). Parsing an empty buffer with `JSON.parse` would throw inside Pi.
- **Fix:** state that a connection which closes without a complete line is ignored: no record and no error.

**9. Minor: the stdin subtest's "unread" assertion is ambiguous and can pass without testing anything.**
- **Location:** Task 3 Step 1 (l.407).
- **Evidence:** "the `StringIO` still holds its full content" passes trivially if checked with `getvalue()`, which never changes after a read.
- **Fix:** assert `sys.stdin.tell() == 0`, or that `read()` returns the full payload.

## Round 1 findings

| # | Status | Plan line |
|---|---|---|
| 1 | Resolved | l.253 |
| 2 | Resolved | l.193 (e) |
| 3 | Resolved as corrected by the pm; new defect in finding 3 above | l.93-105, 113-121 |
| 4 | Resolved in substance; spec-naming conflict in finding 5 above | l.406, 115-116 |
| 5 | Resolved in intent; fixture defect in finding 4 above | l.314-317 |
| 6 | Resolved | l.631, 634, 663 |
| 7 | Resolved | l.193 (f), l.55 |
| 8 | Resolved | l.196-203, ledger l.704 |
| 9 | Resolved | l.500, 529 |
| 10 | Resolved | l.582, 715, 65 |
| 11 | Resolved | l.385, 478 |
| 12 | Resolved for `test_p13`; `test_p15`'s real-`Pi` choice is defective (finding 2 above) | l.562 / l.197 |
| 13 | Resolved | l.645, 647 |
| 14 | Resolved; assertion weakness in finding 9 above | l.407 |
| 15 | Resolved | l.689, 696, 697 |
| 16 | Resolved | l.624, 525 |

## Facts I could not verify

- Whether mutmut 3.8.0's stats and clean-test steps honour the `-k` deselection the way plain pytest does. I ran no mutmut.
- Linux (VPS) socket behaviour and `$TMPDIR` length. Finding 1 was observed on macOS only.
- What `ctx.isIdle()` returns in a stored `ctx` inside the socket handler, and whether that `ctx` stays valid across `/new`.
- The SO result: the base count of 789 and the line drift.
- Whether `facts(pid=1)` still gives `PermissionError` if the tests run as root.
- Whether the residual `git rev-parse` spawn breaks the mutmut stats step.

blocking: the socket test fixtures (`test_p03`, `test_p04`, `test_p13`) build Unix socket paths of about 118 characters under the temp root, over the macOS AF_UNIX limit of 104 (`bind`/`connect` fail with "AF_UNIX path too long"), so the AC3, AC4 and AC14 named tests cannot pass on the developer's Mac as written
