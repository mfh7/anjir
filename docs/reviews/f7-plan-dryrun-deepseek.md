# F7 plan dry run: plan-review seat, dry-run capacity (kenari/deepseek-v4-1-flash via opencode), plan revision 1

Run 2026-09-29 06:16-06:4x WIB in detached worktree f7-dry from master 8ed097c (dry commits 03e9aae, 3e656a8, 35b1ab9; not pushed). No blocking finding. Final report verbatim:


## Commit C — `docs(anjir): record F7 release 0.15.0` (`35b1ab9`)

Push/PR/tag skipped per instructions. `uv lock` → "Updated anjir v0.14.0 -> v0.15.0", exit 0; `git diff -- uv.lock` shows only the version; `uv lock --check` exit 0. Packaging: `python3` Ran 25 OK, `python3.12` Ran 25 OK. Discovery after C: **509/509 OK** on both. `git diff --check` exit 0; final `git status --short` clean. `pyproject.toml`/CHANGELOG bumped to 0.15.0; roadmap F7 row and change-log line record range `8ed097c..3e656a8` (`03e9aae`, `3e656a8`) and no merge/tag.

## Findings

**blocking:** none.

**major**
1. `docs/plans/2026-09-29-anjir-f7.md` Commit C `git add` command (line 123) fails as written: `fatal: pathspec 'docs/reviews/f7-plan-review-opus.md' did not match any files` (exit 128; `git add` is atomic, so nothing staged). Five listed F7 review docs are absent from this worktree (`f7-plan-review-opus.md`, `f7-plan-dryrun-deepseek.md`, `f7-code-review.md`, `f7-qa.md`, `f7-retro.md`). Fix: list only files that exist, or make the commit-C precondition (review/QA done) real before running the command. Applied smallest interpretation (added the 9 existing files).
2. Four gate commands — A lines 46–47 and B lines 93–94, `python3 tests/test_sessions.py -v` / `python3.12 tests/test_sessions.py -v` — run **zero tests** (exit 0): `tests/test_sessions.py` has no `if __name__ == "__main__": unittest.main()` block (only `test_packaging.py` shares this). The plan presents these as per-file proof of the three structural methods, but they prove nothing. Fix: use `python3 -m unittest discover -s tests -t tests -p test_sessions.py -v` (which yields Ran 7). Discovery still covered the count, so acceptance held.

**minor**
3. A.3 "Add `send` to existing F6 scanner's core adapter-module allowlist": the alias the retargeted tests actually use is `core_send` (`core_send.adapters_module`), so the allowlist needs `core_send`. I added both `core_send` and `send`.
4. B `test_send_operation_rejects_invalid_identity_or_input_without_write` does not bite on removing only the explicit `harness != "claude"` check, because the `AND harness='claude'` registration clause independently refuses Codex. A faithful "permit Codex" mutation must remove both; it then bites (8 failures). Not a defect, but the direct check has no independent mutation.
5. Environment: `python3` is 3.14.7, not the 3.12 the spec's `requires-python` targets; both interpreters nonetheless pass identically (502→505→509, no skips, no TCP `PermissionError` on this host).

**Final state:** `HEAD = 35b1ab9` (docs), clean tree; `8ed097c..HEAD` = 19 files, +1224/−194. Counts: **502 → 505 → 509** on python3 (3.14.7) and python3.12 (3.12.14), matching plan table row "F7 first (base 502) | 505 | 509 | 509". No merge/tag.
