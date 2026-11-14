# F4 plan review: plan-review seat, literal dry run (kenari/deepseek-v4-1-flash via opencode), plan revision 2

Run 2026-09-28 10:43-11:05 WIB in the disposable copy ~/work/worktrees/anjir/f4-dry (commits: 29f93c5 70e360a 9ee39b5 ). Full log: pm scratchpad f4-pr2-dry.txt (F4 log size   120706 bytes). Final part of the log verbatim:

```
lete. No push/PR/merge/tag was performed (detached HEAD, no new tags). Here is the report.

---

OK

# F4 plan revision 2 — literal dry run report

Environment: disposable detached copy at `ef3786a` (master). `python3` = 3.14.7, `python3.12` = 3.12.14, `uv` = 0.12.19. TCP binding works in this sandbox, so full suites ran directly (no TCP `PermissionError`). All commands run with `env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache"` as written. pm-only steps (push, PR, merge, tag) were skipped by instruction.

## Task 1 — characterize baseline (no commit)
- `python3 -m unittest discover -s tests -t tests` → `Ran 486 tests` `OK`, exit 0.
- `python3.12` same → `Ran 486 tests` `OK`, exit 0.
- `git status --short` → only the two untracked F4 docs (`docs/plans/…`, `docs/specs/…`).
- Baseline control: `git archive ef3786a | tar -x -C .f4-baseline`; from `.f4-smoke`, `anjir.py --version` → stdout `anjir 0.13.0`, stderr empty, rc 0.
- Focused: `test_adapters.py` → `Ran 18 tests` `OK` on both.
- **Deviation D1 (major):** the step-3 command `python3 "$PWD/.f4-baseline/anjir.py"` inside `(cd "$PWD/.f4-smoke" && …)` fails (exit 2, `No such file or directory`): `$PWD` re-evaluates after the `cd`, resolving to `.f4-smoke/.f4-baseline/anjir.py`. Smallest fix applied: capture `ROOT="$PWD"` before the subshell. Same defect recurs in Task 3 (see D2). `UV_CACHE_DIR="$PWD/.uv-cache"` in the subshell likewise misresolves but is harmless under `env -i`.

## Task 2 — pure extraction + coverage relocation (commit 1 `9ee39b5`)
- Created `anjirlib/core/adapters.py` with exactly the 15 inventory definitions; imports only `glob, json, os, re, socket, subprocess, time`, `from datetime import datetime`, and `AnjirError`.
- Removed all 15 from `anjir.py`; `delivery_state` and `STALE_RESERVED` remain; added guarded `adapters` + direct re-exports inside the hook-safe `try` (lines 20–26 region).
- Test homes: `TestAdapters`/`TestPermissionMode` redirected to `adapters.*`; 5 parser methods split into new `TestDeliveryParsers`; `TestOutbox.TestMidTurnReply` kept `setUp`/`payload`/sole test, lost `rollout` + 10 `saw_in_turn` methods; new `TestCodexSawInTurn(Base)` holds the ten verbatim methods. `testdata/import_surface.txt` untouched.
- Focused: `test_adapters.py` `Ran 28` OK (×2); `test_outbox.py` `Ran 28`; `test_handover.py` `Ran 61`; `test_foundation.py` `Ran 13`; all `OK` both interpreters.
- Full suites: `Ran 486 tests` `OK` on both, exit 0. Import-surface identity assert OK both.
- `git diff --check` clean; commit `9ee39b5` (4 files).

## Task 3 — structural tests (commit 2 `70e360a`)
- Added exactly three methods to `tests/test_adapters.py`: identity loop (15 names, `subTest`), AST no-duplicate/no-back-edge, and `adapters.subprocess.run` patch seam. **Sanity-checked non-vacuous** (synthetic duplicate and synthetic `from anjirlib.core import db` are both detected).
- `test_adapters.py` → `Ran 31 tests` `OK` both. Full suites → `Ran 489 tests` `OK` both, exit 0.
- `test_foundation.TestFoundationNet.test_import_surface_is_kept` → `Ran 1 test` `OK` both.
- **Deviation D2 (major):** the step after commit 2 repeats D1's `$PWD` bug: `python3 "$PWD/anjir.py"` inside `.f4-smoke` fails (exit 2). Applied the same `ROOT` fix; then `--version` → `anjir 0.13.0`, rc 0, empty stderr, and `cmp` clean on stdout/stderr/rc against the baseline control.
- `git diff --check` clean; commit `70e360a` (1 file).

## Task 4 — release/docs commit (commit 3 `29f93c5`)
- Preconditions: F5 is absent/unchecked → F4 is first → version `0.13.1`. QA verdict and real PR number are not producible in this isolated copy; recorded, not invented.
- `pyproject.toml` → `0.13.1`; `CHANGELOG.md` Changed entry added; `UV_CACHE_DIR="$PWD/.uv-cache" uv lock` → `Updated anjir v0.13.0 -> v0.13.1` (uv.lock line only).
- Roadmap: F4 row completed with observed start/done, branch `f4`, range `ef3786a..70e360a` plus docs commit, `PR: —` (no PR exists in dry run), version `0.13.1`; F6 row notes `adopt`/`gate` carry over/complete with sessions; F8 row notes `waive`, `_deliver_from_anjir`, `NOTICE_SENDER` carry over/complete with notices.
- Created `docs/reviews/f4-retro.md` recording outcome, interpreter/host evidence, structural-test evidence, rebase result, and the `TestMidTurnReply` wording difference.
- `UV_CACHE_DIR="$PWD/.uv-cache" uv lock --check` → rc 0. `test_packaging.py` → `Ran 25 tests` `OK` both. Full suites → `Ran 489 tests` `OK` both. `git diff --check` clean.
- **Deviation D3 (minor):** the `git add` list names four artifacts absent in this copy (`docs/intent/f4.md`, `docs/reviews/f4-ba-spec.md`, `docs/reviews/f4-plan-review-opus.md`, `docs/reviews/f4-qa.md`) and an F4 row in `docs/decisions.md` that does not exist. Staged only existing files; did not invent content. Commit `29f93c5` (7 files). `git push` skipped (pm step).

## Task 5 — F4/F5 merge ordering
- `git rebase master` not applicable (F5 never merged; F4 first). The 492 combined-tree count therefore cannot be exercised in this copy.
- Applicable checks pass: `test_adapters.py` `Ran 31` OK both; import-surface test OK both; `anjir.STALE_AFTER is adapters.STALE_AFTER` and `hasattr(anjir, "STALE_RESERVED")` OK both. Post-merge installed-wrapper comparison skipped (pm host step).

## Verdict basis
Every blocking gate the plan defines is met on the F4-only tree: counts match exactly (486 baseline → 486 after commit 1 → 489 after commit 2 → 489 after the docs commit), all 15 facade identities hold, `adapters.py` has no back-edge, the direct entrypoint is byte-identical to the baseline control, and `uv lock --check` passes. The only defects are the two occurrences of the Task 1/Task 3 `$PWD`-inside-`cd`-subshell bug (D1/D2), which are real but trivially fixable and do not change any count or behaviour, plus the dry-run-only missing author artifacts (D3). No code, spec-invariant, or regression blocker found.

Final first line: `OK`.
```
