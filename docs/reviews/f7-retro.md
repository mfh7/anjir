# F7 retro (developer seat report, 2026-09-29)

Written by the developer seat (kenari/deepseek-v4-1-flash via opencode) from the F7 record set in
`docs/reviews/f7-*.md` and the 2026-09-29 rows of `docs/decisions.md`. F7 is not merged and not
tagged; the pm tags `v0.15.0` on the approved merge commit after the user merges PR #9.

## Outcome

- PR #9 (`https://github.com/mfh7/anjir/pull/9`), branch `f7`, worktree `~/work/worktrees/anjir/f7`.
- Four product commits, range `9dadd4e..6b27cfc`, plus this docs commit:
  - `94e078e` `refactor(anjir): extract send rules` (pure move + structural tests) — 7 files.
  - `a568ec4` `feat(anjir): add send operation` (AD3 `send`, `anjirlib/api/ops_send.py`) — 4 files.
  - `c0dddd5` `test(anjir): F7 make the send adapter guard bite` (code-review blocking fix) — 2 files.
  - `6b27cfc` `test(anjir): F7 move the recording fake import to the top` (review minor) — 1 file.
- Release **0.15.0**. F8 merged first as **0.14.1** (`9dadd4e`), so F7 rebased second and is the
  **second sibling to release**. F7 adds the AD3 `send` operation, so it is a feature slice and takes
  the **minor** bump, not the patch: `0.14.1` -> `0.15.0`. `uv lock` changed `uv.lock` only in the
  project-version line (`Updated anjir v0.14.1 -> v0.15.0`); `uv lock --check` exit 0.
- Start 2026-09-29 05:13 WIB (user GO: "Cleanup F6, go f7 dan F8"); done 2026-09-29 (rebase review
  OK 10:26 WIB). Not merged, not tagged.
- Tests: rebased baseline **509** (F8's 506 plus F7's three structural methods); commit B adds the
  four operation methods for **513**; the guard fix and import tidy keep **513**. Observed **513 OK**
  on python3 3.14.7 and python3.12 3.12.14 under
  `env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache"`, before and after the docs commit.
  Count sequence: **509 -> 513 -> 513 -> 513**.
- Host TCP evidence: the developer sandbox refuses TCP, so the `tests/test_api.py` socket-bind tests
  cannot run here; the PM host run supplies the TCP evidence (513 OK on both interpreters). The
  developer did not claim a sandbox full pass where TCP was denied.

## Review trail

- **Spec (Terra), four rounds.** Fabian blocked revision 1 (the `send` operation had no verifiable
  contract — open identity question plus unstated resend, new-conversation and side-effect rules — and
  the version/F8-seam statements contradicted the F8 spec; four blocking items). Revision 2 was
  blocked again (§4.3 patch-site list was false against the code: one site reaches `gate`, three
  `send` sites missing, two handover sites need a dual patch the rule forbade; and §5 contradicted
  itself on `cwd`). Revision 3 was blocked on a self-contradiction: §4.3 required the two handover
  tests to keep a facade `anjir.ADAPTERS` patch while also ordering all five `send` entries removed
  from `FACADE_ADAPTER_TESTS`, so the F6 structural test would fail for those two. Revision 4 cleared
  it: **OK**, minors only, findings 5-9 as plan input.
- **Plan (Terra), scanner-driven rounds.** Opus blocked revision 1 (the plan required F8 to store the
  callback in `notices._delivery_state_callback` but F8 never defined it; and following the plan
  literally makes `send` raise `UnboundLocalError` because the module alias `envelope` clashes with
  the function-local `envelope = build_envelope(...)`). Opus blocked revision 2 (the combined-tree
  scanner rejected F8's legitimate `anjir.send` stub, and the conflict rule pointed to a retarget that
  cannot work). Revision 3 was **OK**. The DeepSeek literal dry run of revision 1 passed every gate;
  its two majors were the atomic `git add` of absent review records and the zero-test per-file runs.
- **Code review:** Opus (headless read-only), blocked on `1d18489` (the `RaisingMap(dict)` guard was
  falsy, so the "read the facade map" mutation survived), fixed in `c0dddd5`, re-reviewed **OK** on
  `23689f5`; then a rebase review blocked on a duplicate `whoami` (see below), fixed in `6b27cfc`,
  re-reviewed **OK** at 10:25-10:26 WIB.
- **QA:** Luna Maya seat (GLM 5.3), **OK** on `1d18489`: full gate 509 on both interpreters in the
  host run, focused gates, identity/import/facade probes, operation refusals with zero writes, and CLI
  runs from another cwd.

## Code-review findings

1. **blocking** `tests/test_api.py` `RaisingMap(dict)` was an empty dict, hence falsy: `adapters or
   adapters_module.ADAPTERS` fell through to the core default and never indexed the raising map, so
   the guard did not catch the "read the facade map" mutation. Fixed in `c0dddd5` by making it a plain
   truthy class (the same defect class that blocked F6, "ADAPTERS guard ineffective"). Re-review
   confirmed both the facade-map and captured-default mutations now fail.
2. **minor** `ops_send` docstring wrongly said a missing conversation refused with `ValueError`; the
   identity and empty-recipients refusals are the only pre-write `ValueError`s (`AnjirError`
   otherwise). Fixed in `c0dddd5`.
3. **minor** a duplicate `_SendRecordingFake` and an always-true assertion; the test now reuses
   `tests/test_sessions._RecordingFake`. Fixed in `c0dddd5`.
4. **minor** missing blank line before `def _server`; fixed in `c0dddd5`.
5. **minor (import in the middle of the module, E402):** `from test_sessions import _RecordingFake`
   sat between two classes; moved to the top in `6b27cfc`.
6. **blocking (rebase): duplicate `whoami`.** The rebase conflict resolution added a second,
   byte-identical `def whoami` to `anjir.py` (lines 112 and 174) and removed F8's notices section
   header. Both bodies were identical so the second won and no test could catch it, but a pure-move
   commit must add no definitions (ruff/pyflakes would flag it as F811), and the review condition "no
   leftover duplicate definitions" broke. The reviewer also flagged the stale `NOTICE_SENDER`
   comment and the unused `core_notices` import. Fixed: `6b27cfc` deletes the duplicate, restores the
   notices header, drops the stale clause and the unused import. Re-review at 10:25-10:26 WIB: an AST
   scan finds no duplicate definitions in any F7-touched file and `git diff --check` is clean —
   **OK**.
7. **minor (rebase, open):** `tests/test_notices.py` keeps F8's local `import anjirlib.core.send as
   core_send` inside the `find_spec` branch, repeating the module-level import. Harmless F8-owned text;
   the reviewer marked it non-blocking, left as-is.

## Mutations reverted (all failed as required, then reverted)

- Restore a facade `def send`; add `import anjir` to `core/send.py`; tuple/list rebind of `anjir.send`
  outside `FACADE_SEND_STUBS`; captured default (`adapters = ADAPTERS` at definition time); drop
  `verdict`; drop `fyi`; drop `deadline`; return a tuple; accept an empty recipients list; permit
  Codex (a faithful mutation removes both the explicit `harness == "claude"` check and the
  `harness='claude'` registration predicate); move the HTTP write guard below `registry.call`;
  `import anjirlib.core.notices` in `core/send.py`.
- For the F6-scanner interaction: remove the `send`/`core_send` rule-5 allowance; remove the
  `FACADE_SEND_STUBS` entry on the combined tree.
- The only mutation that survived the first review was the falsy `RaisingMap` above; it was the
  blocking finding and is fixed.

## Process lessons

- **The scanner drove the plan rounds, not the product code.** Two of the three Opus plan-review
  blocking rounds were about the F6 `ADAPTERS` allowlist and the `FACADE_SEND_STUBS` exception in
  `tests/test_sessions.py`, not about the move itself. Lesson (same as F8): a slice that adds a
  structural test patching `ADAPTERS` must budget the shared allowlist edit on the first draft and
  name the exact alias the test uses.
- **Falsy test doubles are a repeat defect.** The F6 blocker and the F7 blocker were the same class:
  a `dict` subclass used as a raising guard is falsy, so an `or` default silently bypasses it. Guard
  doubles must be truthy plain classes; the spec's "raise on indexing/attribute use" wording is not
  enough on its own.
- **The rebase resolution is a product commit and needs the same no-duplicate check as the move.**
  The rebase produced a byte-identical second `def whoami` and dropped F8's notices header; both
  bodies were identical so no test could catch it, but a pure-move commit must add no definitions.
- **Test-count-as-a-gate worked.** 509 -> 513 -> 513 -> 513 on both interpreters matched the plan
  table exactly; an unexpected count would have caught a lost or duplicated test.
- **Stage only records that exist.** The dry-run deviation was applied: the release step stages F7
  records through a `[ -e ]` loop (and Commit C's list), so absent optional records stay `blocking:`
  rather than aborting an atomic `git add`.

## Follow-ups (not F7 scope)

- **Logged scanner gap (from F6 code review, still open):** the whole-suite patch scanner does not
  resolve deeper attribute chains (for example `self.core_send.adapters_module`) beyond a
  two-component normalisation, nor `setattr`-style dynamic rebinds; it covers the current tree's
  forms only. Tracked for a later hardening slice.
- **FA** still owns paired HTTP writes and the `AnjirError` -> HTTP error normalization; F7's `send`
  operation is write-refused until then, and new conversations, resend and watcher start for
  operation sends are deferred to FA.
- **F8's remaining lint minor** in `tests/test_notices.py` (repeated local `core_send` import) is
  F8-owned and non-blocking.

## Incidents and routing recorded this slice

- **Reviewer worktree incident.** The F7 code reviewer (Opus, `claude -p --permission-mode plan`,
  cwd = the `f7` worktree) built a combined F7+F8 tree; a `cd /tmp/...` failed inside a chained
  command, so `git apply --3way` of the F8 diff ran in the `f7` worktree and changed four tracked
  files plus a new `notices.py`. The reviewer reverted it and the pm verified HEAD `1d18489` with a
  clean product tree. **New rule (`docs/decisions.md` 2026-09-29):** code review, plan review and QA
  run in a detached copy made for that run, never in the developer worktree; the brief names that copy
  as the only writable place, puts scratch trees under the run's own directory, and asks for
  `git -C <path>` instead of `cd` in chained commands. The pm checks `git status` and HEAD of the slice
  worktree after every review run.
- **Codex harness pilot.** The developer model stays DeepSeek V4.1 Flash, but the Codex pilot
  (`codex-p kenari exec -s workspace-write`) on the F7 rebase was **blocked**: the sandbox denies
  writes to the worktree gitdir (`EPERM` on `.git/worktrees/f7`), so Codex cannot rebase, commit or
  update the index in a slice worktree; about 70 Codex worktree rollouts since 2026-09-23 made no
  commit. The model reported `blocked:` and changed nothing. **Decision:** the F7 rebase ran on
  opencode with the hardened brief (never ask; report `blocked:` and stop; worktree root only, no
  `cd`, no `..`); from F9 the developer harness is Codex with DeepSeek, where Codex edits and runs the
  gates and the pm stages and commits the plan's file list and message.

Never claimed: merge, tag, or a sandbox full pass over HTTP.
