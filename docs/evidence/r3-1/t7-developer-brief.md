# R3.1 Task 7 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t7.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing (no `pnpm add`, no `pnpm install`; the packages in `ui/node_modules` are already installed). Never run `npx` or `npm`; use `pnpm --dir ui ...` (for a type check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 7 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Console shell, honest region states and navigation controls"), exactly as that section, its Global Constraints, its Baseline and gates section, and its Review Focus line RF3 say. Do not run the Mutations rows M7 (user decision 2026-11-05, light gate: mutation checks run once before the release, not per task). Read before writing: the Task 7 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R9, R12, R15 and AC10, AC15; `DESIGN.md`; `ui/src/api.ts`, `ui/src/view-state.ts`, `ui/src/scheduler.ts`, `ui/src/live.ts`, `ui/src/App.tsx`, `ui/src/main.tsx`, `ui/src/panels.tsx`, `ui/src/app.css`, `ui/src/api-types.ts`; `ui/test/panel.test.ts`, `ui/test/filters.test.ts`, `ui/test/api-harness.ts`; the "Task 6" notes in `.devrun/r3-1/plan-ambiguities.md` (note 3: change the view only through `applyView`/`setAgeFilters`/`setRunsSlice`, never by assigning it).

Tasks 1-6 are committed (HEAD 32ec7c9; Task 6 fix 3 added `ui/test/halt-wiring.test.ts` and `ui/test/halt-health.test.ts`, which must stay green); change only the files listed under "Files you may change" below.

Binding additions from the spec and plan reviews (they win over the plan where they differ):
- Spec m1: the failure copy counts regions in error, "N of 6 panels failed to read"; an `inbox` failure counts Needs you and Unanswered.
- Spec m4: components without a Radix package in the list (Label included) are native elements; no other `@radix-ui/*`.
- Spec m10: the rail is Needs you and Unanswered; node-tested helpers live in `.ts` files (not `.tsx`), so the region-state model and the scheme precedence are in `.ts`.
- Plan finding 6: browser rows of Tasks 7-11 are run by the pm and the behavior verifier, not by you. You run no browser. Cover everything the plan lists for browser checks that a node test can reach (state matrix, exact copy, storage, URL/fragment, scheme precedence, Retry source and focus target selection) with node tests.
- Plan finding 10: until replaced in Tasks 8-11, Floor wraps `SessionsPanel`, Needs you wraps `InboxPanel`, Runs and Competence wrap their panels, Projects and Unanswered show the owning source's region state with an empty body. Ship no fake fixture rows.
- No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. No new direct dependency.

Files you may change: `ui/src/App.tsx`, `ui/src/main.tsx`, `ui/src/panels.tsx`, `ui/src/app.css`, `ui/src/view-state.ts`, new `ui/src/components/controls.tsx`, new `ui/src/components/region.tsx`, new `ui/src/region-state.ts`, `ui/test/panel.test.ts`, `ui/test/filters.test.ts`, `ui/test/api-harness.ts` only to add cases, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). If you find `ui/src/api.ts` must change, stop and report it as `blocked:` with the reason. If `scripts/ui_checks.py` or `tests/test_ui.py` rejects a correct Task 7 build, stop and report it as `blocked:`; do not change them. Checkpoints to `.devrun/r3-1/progress.md` under "Task 7", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 7" heading (append; never rewrite earlier headings).

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, the full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset from the previous build.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.

Do every step with a tool call; do not end the turn before the report.
