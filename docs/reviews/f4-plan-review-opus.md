# F4 plan review: plan-review seat, technical judgment (claude-opus-5-5, headless read-only), plan revision 1

Run 2026-09-28 10:06-10:2x WIB. Report verbatim:

blocking: the release step leaves `docs/decisions.md` and the F4 intent, spec, plan and review records out of the pre-merge docs commit. That breaks the binding "Docs commit before merge" rule (`docs/roadmap.md:102-107`).

**What I ran** (read-only; no files changed):
- Unmodified tree in this agent session: `python3.12` and `python3` both give `Ran 486 tests … FAILED (failures=2, errors=1)`. All three are in `test_handoffs.TestSessionStartMain`: `test_json_shape_and_checks_after_output`, `test_a_claim_lost_to_another_claimer_is_not_reverted` and `test_exception_prints_nothing_and_exits_0`.
- Clean environment, `env -i HOME="$HOME" PATH="$PATH" <py> -m unittest discover -s tests -t tests`: `Ran 486 tests … OK` on both `python3` (3.14.7) and `python3.12` (3.12.14). So the 486 baseline is real.
- Code checks on `anjir.py`, `tests/`, `anjirlib/api`:
  - The 20 facade `ADAPTERS` patches are the only facade patches on moved names. No test patches `anjir.<moved helper>`.
  - No function in `anjir.py` reads a global `adapters`, so adding the module import changes nothing.
  - `test_import_surface_is_kept` is a subset check, so an extra `adapters` attribute is harmless.
  - `anjirlib/api` does not use the moved names.
  - The facade still uses `glob`, `socket`, `re`, `json` and `datetime`, so the patch targets `anjir.socket` and `anjir.subprocess` stay valid.

**Findings**

1. **Blocking: release commit leaves out the binding docs.**
   - Location: `docs/plans/2026-09-28-anjir-f4.md:7` ("Do not stage the pre-existing F4 intent/spec/review/decision documents unless Task 4 explicitly names them") and `:117`. The `git add` there lists only `pyproject.toml uv.lock CHANGELOG.md docs/roadmap.md docs/reviews/f4-retro.md`.
   - Evidence: `docs/roadmap.md:102-107` requires the last docs commit to include "`docs/decisions.md` and any mapping updates", with "never a follow-up docs PR". F3 put its intent, spec, plan and review records in the slice PR (`bbeb927`). As written, `docs/intent/f4.md`, the spec, the plan, `docs/reviews/f4-ba-spec.md`, the plan-review and QA records and the 7 new `docs/decisions.md` rows stay untracked. That forces the follow-up PR the rule forbids.
   - Fix: name all of these in Task 4's `git add`. `docs/decisions.md` has a byte-identical diff in the f4 and f5 worktrees (checked with `diff`). Task 5 must therefore expect that hunk to be already applied, or to conflict trivially, when the second slice rebases.

2. **Major: the baseline gate depends on the environment.**
   - Location: `plan:9-12`, `:34`.
   - Evidence: see "What I ran". Inside an agent or tmux session (`TMUX`, `CLAUDE_CODE_*` set), the unmodified tree fails 3 tests. Task 1 expects `486 OK`, and `:7` treats any failure as `blocking:`, so a developer running in tmux (DeepSeek/opencode) stops the slice at Task 1.
   - Fix: run every full and focused suite through `env -i HOME="$HOME" PATH="$PATH"` (add `UV_CACHE_DIR` if needed), or record these 3 tests as a known environment leak. Do not change the tests in F4.

3. **Major: the other-cwd smoke never gates a merge and can't pass as written.**
   - Location: `plan:137-149`.
   - Evidence: spec §5 item 4 is a QA acceptance condition. The plan runs it "After the merge", so for the first slice to merge it gates nothing.
   - Evidence: `~/.anjir/bin/anjir` runs `REPO='/Users/user/VSCode/anjir'`, not the worktree. Without a `git -C ~/VSCode/anjir pull --ff-only` step, `cmp` compares 0.13.0 with 0.14.0 (or passes for the wrong reason).
   - Evidence: comparing direct against installed only shows the two agree. It does not show that output is unchanged from before F4.
   - Fix: run it before merge from another cwd. Use `~/.anjir/venv/bin/python <worktree>/anjir.py --version` and `python3 <worktree>/anjir.py --version`, and compare both with outputs captured on `ef3786a`. After the merge, repeat with the installed wrapper once the main checkout has been pulled.

4. **Minor: new test class could duplicate 8 tests.**
   - Location: `plan:29` ("including `CODEX_HOME` via `TestAdapters`/equivalent setup").
   - Evidence: `Base.setUp` already sets `CLAUDE_HOME`/`CODEX_HOME` (`tests/support.py:39-42`). If `TestCodexSawInTurn(TestAdapters)` is subclassed, it inherits TestAdapters' 8 tests and the count becomes 494.
   - Fix: say "subclass `Base`; the home variables come from `Base.setUp`".

5. **Minor: moved parser tests need the `H` constant.**
   - Location: `plan:27`.
   - Evidence: the 5 moved parser tests use `self.H` (`tests/test_adapters.py:113`). `TestDeliveryState` keeps it for the `delivery_state` tests.
   - Fix: state that `TestDeliveryParsers` defines the same `H`.

6. **Minor: import form for stdlib modules is not pinned.**
   - Location: `plan:49` ("Import stdlib dependencies as modules/names").
   - Evidence: `tests/test_cli.py:267` patches `anjir.socket.socket`, and `tests/test_foundation.py:176,197` patch `anjir.time.time`. These reach the moved code only if `adapters.py` uses `import socket`/`import time`. `from socket import socket` or `from time import time` would silently bypass them. Test 3 enforces this only for `subprocess`.
   - Fix: require `import` of the modules, with `from datetime import datetime` as the only exception, as today.

7. **Minor: the AST structural test is underspecified.**
   - Location: `plan:84`.
   - Evidence: "stdlib" has no defined oracle. Relative imports (`from .errors import …`, where `module` is `errors`) have no rule. Checking only top-level nodes misses definitions inside a top-level `try`/`if`.
   - Fix: use `sys.stdlib_module_names`. Reject `level>0` or allow only `.errors`. Walk top-level statements including `Try`/`If` bodies.

8. **Minor: version conflicts with the changelog's own policy.**
   - Location: `plan:105` sets 0.14.0/0.15.0, following the decisions row "Structural acceptance checks".
   - Evidence: `CHANGELOG.md:3-4` says "a fix, refactor or docs change bumps the patch". F4 is a pure refactor.
   - Fix: the PM confirms the decision overrides the policy and adds one line of rationale to the CHANGELOG entry. Otherwise use 0.13.1. The plan only follows the decision; this needs a PM note, not a plan change.

9. **Minor: the commit range cannot contain its own commit.**
   - Location: `plan:103-106` ("the real three-commit range, PR number").
   - Evidence: the docs commit cannot record its own SHA. The plan also has no push or PR-creation step, yet Task 4 needs the PR number.
   - Fix: record the range as `ef3786a..<commit 2>` plus "docs commit", as in F3. Add a push/`gh pr create` step before Task 4.

10. **Minor: spec wording differs from the plan on the `TestMidTurnReply` split.**
    - Location: spec `:164-166` says the shared `setUp` and `rollout` (lines 292-322) move. Plan `:28-29` keeps `setUp`/`payload` in `test_outbox.py` and gives the new class its own.
    - Evidence: the plan's split is the correct one, because `test_reply_seen_in_a_tool_output_during_the_turn_is_accepted` needs that `setUp`.
    - Fix: record the difference in the retro so QA doesn't flag it as drift.

No other finding against the 15-name inventory. It matches the spec's move rows, and every moved name's dependencies are stdlib or `AnjirError`. `_session_dead`'s `adapter is Claude`, `delivery_state`'s aliases and handover's `_alive_cached` calls keep working through identical re-exports. The count arithmetic (486, 486, 489, 489) is consistent.

The parallel DeepSeek dry run of revision 1 hung (no output, no commit after 28 min; opencode likely waited on a permission prompt for the plan path outside its worktree) and was stopped by the pm at 10:35 WIB.

---

# Re-review of plan revision 2 (claude-opus-5-5, headless read-only), 2026-09-28 10:44-11:0x WIB. Report verbatim:

blocking: the pre-merge other-cwd smoke in Tasks 1 and 3 is the gate that replaced my rev-1 finding 3, and it cannot run as written. Inside `( cd … && … "$PWD/…" )`, `$PWD` expands again after the `cd`, so both commands point at files that do not exist.

**What I ran** (read-only; no files changed):
- I listed the free global names of all 15 moved definitions with an AST pass over `anjir.py`. They are stdlib (`json os socket time glob re subprocess datetime`), `AnjirError`, and each other; `pick` and `walk` are nested functions. None depend on the facade, DB or envelope. The inventory is feasible.
- Shell check: after `cd "$PWD/.s"`, `$PWD/.f4-baseline/anjir.py` expanded to `/…/.s/.f4-baseline/anjir.py`. This confirms the defect in finding 1.
- Facade patches that reach moved code are all safe. `anjir.socket`, `anjir.time` and `anjir.subprocess` are the shared module objects (`test_cli.py:267`, `test_foundation.py:176,197`, `test_adapters.py:96,104`). The `ADAPTERS` patches (`patch.object(anjir, "ADAPTERS")` in the verdicts, notices, handoffs, send and roster tests) are left unchanged. No test patches `anjir.datetime`, `anjir.STALE_AFTER` or a moved helper.
- Counts: `TestMidTurnReply` has 1 outbox test plus exactly 10 `test_saw_in_turn_*` tests (`tests/test_outbox.py:307-386`). `Base.setUp` already sets `CODEX_HOME` (`tests/support.py:38-40`). The arithmetic 486 / 486 / 489 / 489 / 492 is consistent with F5's 486 + 3 (`f5 spec:265`).
- My rev-1 findings 2 and 4-10 are resolved in rev 2 (`plan:7-12`, `:27-29`, `:58`, `:93`, `:125-127`). Finding 1 is only partly resolved (see finding 2 below).

**Findings**

1. **Blocking: the pre-merge smoke paths are wrong, so the gate fails for the wrong reason.**
   - Location: `plan:42` and `plan:115-118`.
   - Evidence: `(cd "$PWD/.f4-smoke" && … python3 "$PWD/.f4-baseline/anjir.py" …)` runs `.f4-smoke/.f4-baseline/anjir.py`. Task 3 runs `.f4-smoke/anjir.py`. Neither file exists, so both runs exit with rc 2 and empty stdout.
   - The two stderr files name different missing paths, so `cmp …baseline.err …f4.err` fails. Under `plan:7` any such difference stops the slice at Task 3.
   - If someone patches the command ad hoc, the rc and stdout comparisons still prove nothing, because both sides failed.
   - The same `$PWD` re-expansion misplaces `UV_CACHE_DIR` in `plan:103-104`, `:154-155` and `:115`. That part is harmless.
   - Fix: capture the root once, e.g. `root="$PWD"; (cd "$root/.f4-smoke" && env -i … python3 "$root/.f4-baseline/anjir.py" --version …)`. Use `$root/anjir.py` in Task 3 and `$root/.f4-smoke/…` for the `cmp` paths.

2. **Major: the release commit still leaves out review records.**
   - Location: `plan:137`.
   - Evidence: the newest decision (`docs/decisions.md:22`) requires "every review record". F3 shipped `f3-code-review.md` and `f3-plan-dryrun-deepseek.md` (`docs/reviews/`). The F4 seat plan includes a Terra code review and a DeepSeek dry run (`decisions.md:16`).
   - The `git add` names neither `docs/reviews/f4-code-review.md` nor a dry-run record, and has no wildcard. Those records would stay untracked, which forces the follow-up PR that the roadmap forbids (`docs/roadmap.md:102-107`).
   - Fix: stage the F4 code-review and plan-dry-run records by name, or use `docs/reviews/f4-*.md`.

3. **Minor: the pre-merge smoke uses one interpreter only.**
   - Location: `plan:42`, `:115`.
   - Evidence: only `python3` runs the smoke. The installed wrapper runs `~/.anjir/venv/bin/python` (my rev-1 fix 3), and spec §5 item 4 names the installed executable.
   - Fix: repeat the baseline and F4 captures with `~/.anjir/venv/bin/python`, or record why `python3` is enough.

4. **Minor: the post-merge smoke may compare the wrong checkout.**
   - Location: `plan:163-169`.
   - Evidence: `f4_repo=$(git rev-parse --show-toplevel)` depends on the cwd. Run from the `f4` worktree, it compares the worktree with the main checkout that the wrapper runs.
   - Fix: pin `f4_repo=~/VSCode/anjir` after `git -C ~/VSCode/anjir pull --ff-only`.

5. **Minor: scratch directories are not ignored.**
   - Location: `plan:39-42`, `:164`.
   - Evidence: `.f4-baseline/`, `.f4-smoke/`, `.uv-cache/` and `.f4-installed-smoke/` are not in `.gitignore`. They show up in every `git status --short` record, and `.f4-installed-smoke` is left in the main checkout. There is no cleanup step.
   - Fix: remove these directories after the `cmp` steps and record the removal.

6. **Minor: the spec's version numbers are out of date.**
   - Location: spec `:112-115` says 0.14.0/0.15.0; plan `:125` uses 0.13.1/0.13.2.
   - Evidence: the plan correctly follows the newest decision row (`decisions.md:22`), but QA reads the spec.
   - Fix: add the version difference to the retro deviations at `plan:127`, next to the `TestMidTurnReply` note.

7. **Minor: the roadmap change log is not updated.**
   - Location: `plan:126`.
   - Evidence: `docs/roadmap.md:113-115` (§4 Change log) gets one line for each roadmap update. The plan edits only the F4, F6 and F8 rows.
   - Fix: add a §4 line in the docs commit.

8. **Minor: the AST walk may miss nested blocks.**
   - Location: `plan:93`.
   - Evidence: "walk top-level statements including `Try`/`If`/loop/`With` bodies" does not name `Try.handlers`, `orelse` or `finalbody`. The facade's guarded import sits in a `try` with an `except` block (`anjir.py:20-26`).
   - Fix: walk every statement list of the compound node (`body`, `orelse`, `finalbody`, `handlers[*].body`).

9. **Minor: the Task 3 test fake is not pinned.**
   - Location: `plan:94`.
   - Evidence: `Codex.deliver` succeeds only when `returncode == 0` and `"Queued message"` is in stdout (`anjir.py:534`). Otherwise it raises.
   - Fix: pin the fake's return value to `returncode=0, stdout="Queued message…"`.

No other findings. The 15-name move, the hook-safe guarded import, the identity re-exports, the `TestDeliveryParsers` split (with `H`) and the `TestCodexSawInTurn(Base)` split all hold against the current code, as do the 0.13.1/0.13.2 rebase flow and the PR-before-docs-commit order.

---

# Targeted re-review of plan revision 3 (claude-opus-5-5, headless read-only), 2026-09-28 11:14-11:16 WIB. Report verbatim:

OK

Revision 3 closes all nine findings from my revision-2 review. It also closes the dry-run deviations D1, D2 and D3. Plan mode was on, so I did not run the scratch-dir snippets. I changed no tracked file.

**What I checked (read-only)**
- **`$PWD` fix:** I ran `root=$PWD; (cd /tmp && echo "$root/.f4-baseline/anjir.py")`. It printed `/Users/user/work/worktrees/anjir/f4/.f4-baseline/anjir.py`, so the captured root survives the `cd`.
- **Venv interpreter:** `~/.anjir/venv/bin/python` points to CPython 3.12.14. `anjir.py:19` puts the script's own directory first on `sys.path`. So the baseline run imports the `anjirlib` from `.f4-baseline`, and the F4 run imports the worktree's `anjirlib`. The comparison is valid.
- **Spec versions:** spec lines 112-115 and 224 now say 0.13.1/0.13.2, which matches `docs/decisions.md:22`.

**Closure of earlier findings**
1. Blocking `$PWD` smoke (and D1/D2): closed. `root=$PWD` is set before the subshell at `plan:39` and `plan:117`. Every archive, entrypoint, cache and `cmp` path uses `$root` (`plan:40-44`, `:118-126`).
2. Review records not staged: closed. `plan:146` stages `docs/reviews/f4-*.md`, which covers the code review, dry run, QA and retro. D3 is closed too: the named intent, spec, plan and decision files exist in this worktree (`git status`).
3. One smoke interpreter only: closed. The baseline and product captures run under both `python3` and the venv python (`plan:43-44`, `:118-125`).
4. Post-merge check could compare the wrong checkout: closed. `plan:174-175` pulls `~/VSCode/anjir` first and pins `f4_repo` to it.
5. Scratch directories left behind: closed. They are removed at `plan:126`, `:149`, `:176` and `:183`, and `git status --short` is recorded afterwards.
6. Spec versions out of date: closed. The spec is corrected, and the retro records the correction (`plan:136`).
7. Roadmap change log missing: closed at `plan:135`.
8. AST walk incomplete: closed. `plan:95` names `body`, `orelse`, `finalbody` and `handlers[*].body`.
9. Test fake not pinned: closed. `plan:96` sets `returncode=0, stdout="Queued message…"`.

**New findings (minor, not blocking)**
1. **Stale status line.**
   - Location: `plan:3`.
   - Evidence: it still reads "implementation plan revision 2".
   - Fix: change it to revision 3.
2. **One `$PWD` case is still unfixed.**
   - Location: `plan:105-106` and `plan:165-166`.
   - Evidence: `(cd tests && … UV_CACHE_DIR="$PWD/.uv-cache" …)` still expands `$PWD` after the `cd`, so the cache path becomes `tests/.uv-cache`. This contradicts the claim at `plan:205` that no command uses `$PWD` after `cd`. It is harmless because the import-surface test never calls `uv`.
   - Fix: use `$root/.uv-cache`, or remove the claim.

Nothing else broke in this revision. Commit boundaries and the test counts (486 / 486 / 489 / 489 / 492) are unchanged.
