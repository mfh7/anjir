# PR #10 code review (Opus 5.5, `claude -p --model claude-opus-5-5 --permission-mode plan`), `scripts/quota` 0.15.1

Run 2026-09-29 11:24-11:28 WIB in a detached copy of head `0f20943` (`git archive`), requested by the pm after user approval. Also posted on PR #10 (issuecomment-5883653770). Report verbatim:

OK

No blocking findings. The script's logic is correct, it matches `capacity.sh` lane for lane, and it handles keys safely: keys are read each refresh, sent only over HTTPS headers, and never printed. Shared state is always swapped under the lock. `q` and Ctrl-C restore the terminal. `--self-test` prints `ok`.

The full suite ran 513 tests with 3 failures, all in `test_handoffs.TestSessionStartMain`. They come from `CLAUDE_CODE_SESSION_ID` leaking in from my live session, not from this PR, which changes no Python package or test code. With that variable unset, `test_handoffs` runs 59 tests OK.

**Findings**

1. **major** `scripts/quota:157` with `:30` and `:96-106`: Codex numbers can be old but look current.
   - Codex data comes from the newest rollout file, so it shows the limits as of the last Codex turn, possibly days ago.
   - If `resets_at` is already past, `fmt_left` clamps to `0m` and the old percent stays, for example 91% in red, even though that window has reset.
   - The header says `updated HH:MM:SS`, which is when the file was read, not how old the data is.
   - This misleads lane choice.
   - **Fix:** when `resets < now`, show the row as reset (0% or `reset`, dimmed). Also show the rollout's mtime or data age in the Codex header.

2. **minor** `scripts/quota:194-217`: SIGTERM and SIGHUP skip the `finally` block.
   - After a `kill`, the terminal stays in the alternate screen with cbreak on and the cursor hidden.
   - Ctrl-Z also suspends with the alternate screen active.
   - **Fix:** `signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))`, and the same for SIGHUP, before the `try`. Handle SIGTSTP by restoring, re-raising, and re-entering the alternate screen, or document that it is not supported.

3. **minor** `scripts/quota:205-207`: `r` also triggers the Claude lane, so each press spends one Haiku call.
   - This goes around the 600 s cost limit that the CHANGELOG uses to justify `--claude-every`.
   - **Fix:** leave Claude out of `r` (use a separate key such as `c`), or set a minimum gap for Claude (for example 60 s since its last check). Document this in the CHANGELOG line.

4. **minor** `scripts/quota:170-171`: `--every` and `--claude-every` accept 0 or negative values.
   - `kicks[name].wait(0)` then loops without pause. Every API gets hit continuously, and Claude spends a call back to back.
   - **Fix:** reject values below a floor, for example `every < 10`, and a higher floor for Claude.

5. **minor** `scripts/quota:189-190`: a kick can be lost.
   - If `r` sets the event after `wait` has timed out but before `clear()`, that refresh is dropped.
   - **Fix:** call `kicks[name].clear()` at the top of the loop, before `fn()`.

6. **minor** `scripts/quota:74-75`: `fetch_claude` ignores `returncode` and `stderr`.
   - When login, the model, or the CLI fails, the only error shown is `no rate_limit_event`.
   - **Fix:** when `returncode != 0` and there is no event, raise with the first line of `p.stderr`, cut to length.

7. **minor** `scripts/quota:193` with `:74`: threads are daemons.
   - Quitting during a Claude check leaves an orphaned `claude -p` child running.
   - Each check also writes a new session transcript under `~/.claude/projects/<cwd>/`, about 144 per day at the default interval.
   - Which project settings load depends on the directory the script is started from.
   - **Fix:** run the child with `cwd` set to the repo root or a fixed temp dir, and track and terminate the child on exit. At minimum, document these effects.

8. **minor** `scripts/quota:98-99`: file handling in `fetch_codex`.
   - `open(f).read()` is never closed; it relies on GC and triggers a ResourceWarning.
   - `os.path.getmtime` inside `sorted` raises if a rollout is deleted between glob and sort.
   - If no rollout has `rate_limits`, every 120 s pass reads all rollout files in full.
   - **Fix:** use `with open(...)`, ignore `OSError` per file, and stop after the newest N files.

9. **minor** `scripts/quota:152,162` with `:115,133`: server-controlled strings go to the terminal unfiltered.
   - These are the window labels, `level`, `currentValue`, and HTTP reason phrases in the error text.
   - A hostile or broken response could inject escape sequences.
   - **Fix:** strip control characters (`''.join(ch for ch in s if ch.isprintable())`) from `label`, `extra`, and `err`.

10. **minor** `scripts/quota:220,266`: `--self-test` is not part of `unittest discover`.
    - The README says to run the full suite, but that suite never runs the self-test, so it can break unnoticed.
    - **Fix:** add a small `tests/test_quota.py` that loads the script with `importlib.machinery.SourceFileLoader` and calls `self_test()`.

11. **minor** `docs/roadmap.md:123`: the change-log entry has no PR number or commit range, unlike the rows above it.
    - It also says "reviewed by pm", but code review is this separate seat.
    - **Fix:** add `PR #10`, the range and head `0f20943`, and the code-review result.

**FYI, outside this PR:** `test_handoffs.TestSessionStartMain` depends on `CLAUDE_CODE_SESSION_ID`, so the suite fails when run inside a Claude session. The suite run also printed `adopted m-6663e8236f38` and `{"msg_id": "m-f5ed45e02402", "results": {"terra": "sent"}}`. That suggests a test reached the live anjir state and sent a message to `terra`. I have not verified that; the owner of the test suite should check it.


## pm notes

- The FYI about a test reaching live anjir state was checked: neither `m-f5ed45e02402` nor `m-6663e8236f38` exists in `~/.anjir/state.db`; those lines are test-fixture output, not a live send.
- Verdict OK: merge proceeds. The major (stale Codex data after `resets_at`) and the ten minors are follow-up work for the quota dashboard owner; they do not block 0.15.1.
