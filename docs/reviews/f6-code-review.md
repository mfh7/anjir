# F6 code review, attempt 1 (gpt-5.6-terra, codex exec read-only), commit c81e22d

Run 2026-09-29 00:41-00:4x WIB. No review happened: the Codex code-mode host timed out (`error=timed out negotiating with the code-mode host`), so the reviewer could not read any file. Report verbatim:

blocking: review tidak dapat dilakukan karena akses shell untuk membaca spec, plan, diff, dan tests gagal bernegosiasi sebelum menjalankan perintah apa pun. Bukti suite 502 OK yang dilaporkan PM belum bisa aku verifikasi independen.

Tidak ada finding kode yang bisa dipertanggungjawabkan tanpa membaca artefak. Mohon pulihkan akses workspace/shell lalu minta review ulang.
---

# Code review, attempt 2 (claude-opus-5-5, headless read-only), commits 00df32e, c81e22d, 43dfe8a, 2026-09-29 00:58-01:0x WIB. Report verbatim:

blocking: the whole-suite patch scanner does not implement the recursive tuple/list assignment walk required by plan rev 4, so one of its named mutation controls survives

The product code is sound. Behaviour is preserved and the QA defect is fixed. All three findings below are in the tests.

**Verified:**
- **Moves are faithful.** I compared the AST of the 12 moved functions against `ceb4b44:anjir.py`. The only differences are:
  - lookups now go through `db.` / `adapters_module.` / `sessions.` at call time;
  - `NOTICE_SENDER` is now `_RESERVED_SENDER`;
  - `register_claude` has the admitted `adapters=None` signature exception.

  `adapters or adapters_module.ADAPTERS` is kept exactly. `project_id`, `get_session`, `session_by_native`, `caller_session`, `_caller_row` and `_caller_name` are byte-identical.
- **All five facade pass-throughs are present:** `anjir.py:1817`, `2599`, `2662`, `2677` and `2728`. `codex_stop` (`anjir.py:1259`) already resolves the facade map before calling `upsert_session`.
- **No dead facade patches.** No test still patches `anjir.event`, `tx`, `Claude`, `_socket_accepts`, `session_by_native`, `get_session`, `_session_dead`, `upsert_session` or the caller helpers. Every `anjir.project_id` patch reaches a facade computation in `status_text` or `standup_text`.
- **Protocol imports** match the plan exactly. There is no `sessions -> protocol` edge.
- **Commit 3** (`sessions.py:181-185`) now looks up the row by the name `register_claude` returns, which fixes the QA repro. The added test uses a row `aaa` that sorts first and would fail on the old code.
- **Focused rerun** (sessions, api, protocol, outbox, roster, verdicts, handoffs) on python3: `Ran 248 tests ... OK`. TCP worked on this host.

**Findings:**

1. **Blocking.** At `tests/test_sessions.py:239-246`, the scanner only checks assignment targets that are a plain `ast.Attribute`. It never walks into `Tuple` or `List` targets. Plan rev 4 (Task 2, `test_f6_patch_targets_and_mutation_controls`, and rev-2 re-review major 2) requires that recursive walk.
   - **Evidence:** the outbox cases pass only because the restore line `sessions.project_id = orig` (`test_outbox.py:132/155/172`) is a plain attribute target. The binding line `orig, sessions.project_id = ...` (`:127/149/166`) is a tuple, so the scanner skips it.
   - **Surviving mutation:** the plan's own mutation "re-add `anjir.project_id` in an outbox assignment", applied to the tuple line, goes undetected. The restore line still records `("sessions","project_id")` and no `("anjir","project_id")` is ever recorded.
   - **Fix:** walk targets recursively through `Tuple`/`List`, the way `_bound_names` (`:102`) already does. Also check `ADAPTERS` assignment rebinds against `FACADE_ADAPTER_TESTS`.

2. **Major.** In `tests/test_api.py:257-258`, the "ADAPTERS read" guard does nothing. `mock.patch.object(..., "ADAPTERS", side_effect=AssertionError)` puts a `MagicMock` in place of the map. `side_effect` only fires when the mock itself is called; indexing it does not raise.
   - **Evidence:** `MagicMock(side_effect=AssertionError())['claude'].is_alive({})` returns a `MagicMock` and raises nothing (checked).
   - **Consequence:** a mutation that probes through `adapters_module.ADAPTERS[h].is_alive(row)` in `session_rows` is not caught. Plan rev 4 item 7 says each of the three seams must raise if reached. The `Claude.is_alive` and `_socket_accepts` guards do work.
   - **Fix:** patch in a real dict whose values raise when used, e.g. `{"claude": raising_fake, "codex": raising_fake}`, or a `Mock` with `__getitem__` set to `side_effect=AssertionError`.

3. **Minor.** The `session_rows` docstring and the plan's Task 3.1 say a named lookup returns "that one row or None". The code returns a list (`sessions.py:165,169`), and the caller now correctly checks `if not row`.
   - **Fix:** change the docstring to say "a list with that one row, or an empty list".

**Developer-reported deviations:** all acceptable.
- Outbox cases in `TestCodexStop`: matches the enumerated tests.
- `_RESERVED_SENDER`: the plan leaves the name open, and the equality test is in place.
- `register` schema with required `cwd` and nullable `socket`: this is spec §4 literally.
- Classifying the new seams in `tests/test_sessions.py`: this is within the task's scope.

Finding 1 is a one-function test fix. Findings 2 and 3 can go in the same commit. The count stays at 502.

---

# Code re-review of 9e6c8e9 (claude-opus-5-5, headless read-only), 2026-09-29 01:12-01:14 WIB. Report verbatim:

OK

Commit 9e6c8e9 clears my blocking review. I checked all three earlier findings against the code and reran both named mutations myself. Both mutations now fail the tests. I ran them in memory by patching `open` or `exec` at runtime, so the worktree status is the same as at session start.

1. **Finding 1 (blocking): fixed.** The new helper `_attr_targets` at `tests/test_sessions.py:112-120` walks Tuple and List targets recursively, the same way `_bound_names` does. The scanner uses it at `:254`.
   - Evidence: I changed `test_outbox.py:127` to `orig, anjir.project_id = sessions.project_id, ...`. Check 3 then fails with "dead facade project_id rebinding in the outbox cases".
   - A nested form `[orig, [anjir.project_id]] = ...` is also caught.
   - With no mutation, the test passes.
2. **ADAPTERS rebind check (part of the finding 1 fix): works.** The new check 5b at `:299-307` catches ADAPTERS assignments too.
   - Evidence: I added `o2, anjir.ADAPTERS = 1, 2` inside `TestCodexStop.test_outbox_new_opens_conversation`. It fails with "unclassified facade ADAPTERS rebind".
   - No ADAPTERS assignment exists in the suite today, so this check only guards against future changes.
3. **Finding 2 (major): fixed.** At `tests/test_api.py:260-264`, the test now patches in a real dict whose adapters raise when `is_alive` is called.
   - Evidence: I injected `adapters_module.ADAPTERS[r['harness']].is_alive(...)` into `session_rows`. The test then fails with `AssertionError: 500 != 200`.
   - With no mutation, the test passes.
   - The mutation reached the HTTP path, so the handler resolves `sessions.session_rows` at call time.
   - The docstring at `:254` now names the right mutation.
4. **Finding 3 (minor): fixed.** The `session_rows` docstring at `anjirlib/core/sessions.py:158-159` now matches the code: it returns a list, with one row or an empty list for a named lookup. Only the docstring changed; the code did not.
5. **Minor, not blocking: a gap left in the scanner.** `_attr_targets` (`tests/test_sessions.py:116`) only records `<Name>.<attr>` targets. It skips deeper chains such as `self.core_sessions.ADAPTERS = ...` and `anjir.adapters_module.ADAPTERS = ...`. It also skips `Starred` targets and `setattr(...)` calls.
   - No such forms exist in the suite today, so no current test gets past the scanner.
   - Fix, when needed: use `_dotted(t.value)` in place of `t.value.id` so deeper chains are recorded too.
6. **New test code:** I found nothing else. The count stays at 502, which matches the pm's host rerun on python3 and python3.12.
