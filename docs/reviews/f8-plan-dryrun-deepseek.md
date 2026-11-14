# F8 plan dry run: plan-review seat, dry-run capacity (kenari/deepseek-v4-1-flash via opencode), plan revision 1

Run 2026-09-29 06:08-06:2x WIB in detached worktree f8-dry from master 8ed097c (dry commits af449a7, bb51a0d; not pushed). Verdict OK. Final report verbatim:

## F8 literal plan dry run — report

Working dir: disposable detached copy of `8ed097c` (`/Users/user/work/worktrees/anjir/f8-dry`). No `cd`, `..`, or out-of-tree paths. Release-task push/PR/tag skipped as instructed.

### Baseline (recorded before edits)
- `git status --short`: `M docs/decisions.md`; untracked `docs/intent/f8.md`, `docs/plans/2026-09-29-anjir-f8.md`, `docs/reviews/f8-ba-spec.md`, `docs/specs/2026-09-29-anjir-f8-design.md`.
- `python3 --version` = **3.14.7**; `python3.12 --version` = **3.12.14**.
- Discovery (`env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache"`): **Ran 502, OK, exit 0** on both. Matches plan's F8-first row.

### Task 1 — product commit `af449a7` `refactor(anjir): extract notice and watcher rules`
Commands: created `anjirlib/core/notices.py`, edited `anjir.py`/`tests/support.py`/`tests/test_notices.py`; ran the focused controls, then both full-gate discovery commands, `git diff --check`, staged, committed.

| Command | python3 | python3.12 |
|---|---|---|
| `test_foundation.py …test_import_surface_is_kept -v` | Ran 1 OK, exit 0 | Ran 1 OK, exit 0 |
| `test_foundation.py …test_entry_runs_from_another_cwd_and_through_a_symlink -v` | Ran 1 OK, exit 0 | Ran 1 OK, exit 0 |
| `tests/test_notices.py -v` | Ran 33 OK, exit 0 | Ran 33 OK, exit 0 |
| `tests/test_verdicts.py -v` | Ran 33 OK, exit 0 | Ran 33 OK, exit 0 |
| `tests/test_handover.py -v` | Ran 61 OK, exit 0 | Ran 61 OK, exit 0 |
| full discovery | **Ran 506 OK, exit 0** | **Ran 506 OK, exit 0** |

`git diff --check` exit 0. All 16 `anjir.<name> is core.notices.<name>` identities True. No skips, no errors, TCP available (no sandbox `PermissionError`).

Mutations — every listed case observed to fail, then reverted: restore `def flush_notices`; wrap `waive`; add `import anjir`; stale delivery bind; remove handover bind; unbound entry script; rebind `anjir.NOTICE_RATE`; patch `anjir.flush_notices`; hide `anjir.NOTICE_RATE` in a tuple and in a list target; alter spawn command; bypass `notices.start_watcher` at all three call sites; bypass `notices.notify_codex_seen`; direct-import handover; move lock into `start_watcher`.

**Deviation D1 (plan gap, resolved in-scope):** the new structural test initially patched `anjir.ADAPTERS` to drive the send/handover arms; that made F6's suite-wide scanner `tests/test_sessions.py::TestSessionsExtraction.test_f6_patch_targets_and_mutation_controls` fail ("unclassified facade ADAPTERS patch"), because it allowlists every `anjir.ADAPTERS` patch and the plan admits no edit to `test_sessions.py`. Smallest reasonable interpretation applied: drive those arms via `anjir.send`/`anjir.handover_offer`. All mutations still bite; 506/506 unchanged. The plan should name this collision or pre-admit the allowlist entry.

### Task 2 — docs commit `bb51a0d` `docs(anjir): record F8 notices release 0.14.1`
- F8 ran first → **0.14.1**. `uv lock` exit 0 ("Updated anjir v0.14.0 -> v0.14.1"); `git diff -- uv.lock` shows only the project-version line; `uv lock --check` exit 0.
- Packaging: `test_packaging.py -v` Ran 25 OK on both interpreters.
- Full discovery after the docs commit: **Ran 506 OK, exit 0** on both. `git diff --check` exit 0; tree clean.

**Deviation D2:** the plan's Task 2 `git add` line lists `docs/reviews/f8-plan-review-opus.md`, `f8-code-review.md`, `f8-qa.md`. Those seats have not run in a dry run, so the records do not exist; I staged the applicable files and left them out rather than fabricate them (recorded in the dry-run record and retro).

### Evidence artifacts
- `docs/reviews/f8-plan-dryrun-deepseek.md` (dry-run record), `docs/reviews/f8-retro.md` (retro), plus F8 rows added to `docs/decisions.md`/`docs/roadmap.md`, `CHANGELOG.md` 0.14.1 entry.
- Commits: `8ed097c` → `af449a7` (product) → `bb51a0d` (docs). Never claimed: push, PR, merge, tag, or a host TCP full pass.
