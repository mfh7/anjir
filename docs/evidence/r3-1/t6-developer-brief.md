# R3.1 Task 6 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t6.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing (no `pnpm add`, no `pnpm install`; the packages in `ui/node_modules` are already installed). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 6 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Five-source requests and race-safe filter state"), exactly as that section, its Global Constraints, its Baseline and gates section, its Review Focus line RF2 and its Mutations row for Task 6 (M6) say. Read before writing: the Task 6 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R8, R9, R15 and AC9, AC15 (filter/URL parts); `ui/src/api.ts`, `ui/src/scheduler.ts`, `ui/src/live.ts`, `ui/src/App.tsx`, `ui/src/panels.tsx`, `ui/src/backoff.ts`, `ui/src/api-types.ts`; `ui/test/scheduler.test.ts`, `ui/test/live.test.ts`, `ui/test/panel.test.ts`.

Tasks 1-5 are committed (HEAD `df93fcb`); change only the files listed under "Files you may change" below.

Binding additions from the spec and plan reviews (they win over the plan where they differ):
- Plan review finding 9: an obsolete answer calls `done(panel, true)` without touching the attempt count, unless it is 401 (halt). Only a current answer's failure advances backoff. Add a `filters.test.ts` case for an obsolete timeout followed by an immediate latest read.
- Spec m10: node-tested helpers live in `.ts` files (not `.tsx`); `readView`/`writeView` and the request/generation logic are in `.ts`.
- Spec m1 / plan finding 10 belong to Task 7: do not build the six regions or the region state copy here; only add the PanelState metadata (loading, completed-read time, error with operation, elapsed/timeout, cached last read) that Task 7 will read, and keep `App.tsx` compiling with the existing four panels.
- No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. No new direct dependency.
- Mutation rows M6 are run by hand (apply each mutation, run `pnpm --dir ui test`, confirm the named test fails, revert). Restore from saved bytes, never via git. Run a mutation script with `python3 -u` or `node` so its log shows progress, and assert each file is byte-identical to its saved copy at the end.

Files you may change: `ui/src/api.ts`, `ui/src/scheduler.ts`, `ui/src/live.ts`, `ui/src/App.tsx`, new `ui/src/view-state.ts`, `ui/src/panels.tsx` only as far as needed to compile against the added state fields, `ui/test/scheduler.test.ts`, `ui/test/panel.test.ts`, `ui/test/live.test.ts`, new `ui/test/filters.test.ts`, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). If `scripts/ui_checks.py` or `tests/test_ui.py` rejects a correct Task 6 build, stop and report it as `blocked:`; do not change them. Checkpoints to `.devrun/r3-1/progress.md` under "Task 6", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 6" heading (append; never rewrite earlier headings), mutation records to `.devrun/r3-1/t6-mutations.md`.

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, the full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset from the previous build.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, the M6 mutation table, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.
