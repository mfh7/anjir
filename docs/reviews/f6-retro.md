# F6 retro (developer seat report, 2026-09-29)

Written by the developer seat (kenari/deepseek-v4-1-flash via opencode) from the F6 record set in
`docs/reviews/f6-*.md` and the F6 rows of `docs/decisions.md`. F6 is not merged and not tagged; the pm
tags `v0.14.0` on the approved merge commit after the user merges PR #7.

## Outcome

- PR #7 (`https://github.com/mfh7/anjir/pull/7`), branch `f6`, worktree `~/work/worktrees/anjir/f6`.
- Four product commits, range `ceb4b44..9e6c8e9`, plus this docs commit:
  - `00df32e` `refactor(anjir): extract session ledger rules` (Task 2, step a) — 9 files.
  - `c81e22d` `feat(anjir): add session operations` (Task 3, step b) — 5 files.
  - `43dfe8a` `fix(anjir): F6 register returns the registered session` (QA fix) — 2 files.
  - `9e6c8e9` `test(anjir): F6 make session seam checks bite` (code-review findings 1–3) — 3 files.
- Release **0.14.0** (minor: step b adds the `sessions` and `register` operations). Version `0.13.2` ->
  `0.14.0`; `uv lock` changed `uv.lock` only in the project version, `uv lock --check` exit 0.
- Start 2026-09-28 14:41 WIB (user `GO F6`), done 2026-09-29 (QA and code review OK 01:14 WIB).
- Tests: baseline **492**; step a **496** (+4); step b and both later commits **502**. Observed on
  python3 3.14.7 and python3.12 3.12.14 under `env -i HOME="$HOME" PATH="$PATH"
  UV_CACHE_DIR="$PWD/.uv-cache"`.
- Host TCP evidence: the developer sandbox refused TCP, so the six `tests/test_api.py` server tests ran
  with the **host** providing the TCP reruns (PM quoted 502 OK on both interpreters); `/v1/sessions` and
  `/v1/register` (403) were exercised over TCP in the host run. The developer did not claim a sandbox
  full pass where TCP was denied.

## Review trail

- Spec (Terra): Fabian blocked revisions 1 and 2 (gate patch targets, `ADAPTERS` seam, `adopt`/`gate`
  placement, `register`/caller identity scope; then count contradiction, F5 boundary test,
  `register_claude` signature seam, Codex `register` behaviour) and gave **OK** on revision 3.
- Plan (Terra, revision 4): Opus blocked revision 1 (outbox false dual seam, facade pass-throughs,
  scan scope), gave OK on revisions 2 and 3 with binding notes; the DeepSeek literal dry runs of
  revisions 1 and 2 passed every gate and named the roster rationale and pass-through gaps that became
  revision 4.
- Code review: attempt 1 (Terra, Codex code-mode) could not read any file — `timed out negotiating with
  the code-mode host`. Rerouted to Opus (read-only): **blocking on test design only**, product code
  accepted. Three findings: (1) the whole-suite patch scanner did not walk tuple/list assignment
  targets, so the plan's "re-add `anjir.project_id` in an outbox assignment" mutation survived; (2) the
  `ADAPTERS` read guard used a `MagicMock(side_effect=...)`, which does not raise on indexing, so a
  `adapters_module.ADAPTERS[h].is_alive(row)` probe in `session_rows` was not caught; (3) the
  `session_rows` docstring said "that one row or None" though the helper returns a list.
- QA (Luna, GLM 5.3): **blocking** — `register` without `name` returned the alphabetically first
  session because `register_operation_data` discarded the name `register_claude` returns and called
  `session_rows(conn, name)[0]`. Fixed in `43dfe8a`; the existing in-process `register` test extended
  (count stayed 502) with an unnamed call on a ledger already holding `aaa`, which sorts first.
- After the fixes: QA **OK** on `43dfe8a` (01:05 WIB; not rerun for `9e6c8e9`, which changes only tests and a docstring, per the PM decision row) and code review **OK** on `9e6c8e9` (01:14 WIB).

## Mutations reverted (all failed as required, then reverted)

- Step a (Task 2, 11): restore `def get_session`; wrap `gate`; notice-literal drift (both sides);
  `import anjir` in sessions; gate retarget to `anjir.project_id` (helper and CLI test); re-add
  `anjir.project_id` in an outbox assignment; remove the roster `sessions.project_id` dual patch;
  remove either required protocol import; `import anjirlib.core.roster` in protocol;
  `mock.patch("anjir.adopt")`; remove each of the five facade `adapters=ADAPTERS` keywords; freeze
  the protocol default at definition time.
- Step b (Task 3, 9): drop `ORDER BY name`; add `socket` to the row fields; omit `project_id`; probe
  `Claude.is_alive`; call `_send_profile`; validate after register; permit Codex; move the HTTP 403
  after `registry.call`.
- QA fix: restore `session_rows(conn, name)` — fails `'aaa' != 'claude-new-sid'`.
- Code-review fixes: restore the tuple-line `anjir.project_id` assignment in `tests/test_outbox.py`
  (scanner now fails it); probe `adapters_module.ADAPTERS[h].is_alive(row)` in `session_rows` (HTTP
  read test now fails `500 != 200`).

## Process lessons

- **Two provider HTTP 502 stops and one directory rejection.** The developer run stopped twice with
  provider HTTP 502 mid-Task 2, leaving uncommitted work; the second stop left
  `tests/test_sessions.py` non-parsing (`def _bound_names(targets):    found = set()` on one line). A
  third attempt had a command auto-rejected (`permission external_directory`) for using `cd tests` and
  `$PWD/../.uv-cache`; the seat rule is to run from the worktree root with `UV_CACHE_DIR="$PWD/.uv-cache"`,
  never `cd` or `..`. Both stops were recovered from the tree state and the helper script used for the
  mutation checks was removed and never staged. Lesson: keep the run resumable (small, committed
  steps) and never leave a scratch helper in the tree.
- **A structural test that "walks assignments" must actually recurse.** Code review found the scanner
  only inspected plain `ast.Attribute` targets, so the tuple binding `orig, x.project_id = ...` was
  invisible; the plan's own mutation survived. Fixed by walking `Tuple`/`List` recursively (as
  `_bound_names` already did) and by checking `ADAPTERS` assignment rebinds too.
- **A guard double must raise when used, not when called.** `MagicMock(side_effect=AssertionError)`
  placed as a mapping does nothing on indexing; a real dict whose values raise is required. The
  `Claude.is_alive` and `_socket_accepts` guards were already correct.
- **The QA defect was exactly the test gap the plan under-specified.** The in-process `register` test
  covered only a named registration on a single-row ledger; the optional `name` path with another row
  sorting first was untested, so the wrong-row return shipped through step b (the first code review attempt read no file).
  Lesson: when a plan says an input is optional, the test must exercise the omitted case against a
  populated ledger.

## Follow-ups (not F6 scope)

- **Logged scanner gap (from code review):** the whole-suite patch scanner still does not resolve
  deeper attribute chains (e.g. `self.core_sessions.adapters_module`) beyond a two-component
  normalisation, nor `setattr`-style dynamic rebinds; it covers the current tree's forms only. Tracked
  for a later hardening slice.
- **F7 waits for F6 merge/use:** `send` looks up sender and recipients with `sessions.get_session`.
- **F8 keeps** `waive`, `_deliver_from_anjir` and `NOTICE_SENDER` (F6 left `NOTICE_SENDER = "anjir"`
  facade/F8-owned; sessions holds only an equal private reserved value).
- **FA** owns paired HTTP writes for `register`, the reserved/live-name `AnjirError` -> HTTP error
  normalization. Registration for non-Claude harnesses through the `register` operation has no owner
  slice: Codex keeps `name`/`codex-stop` (decision row 2026-09-28).

Never claimed: merge, tag or a sandbox full pass over HTTP.
