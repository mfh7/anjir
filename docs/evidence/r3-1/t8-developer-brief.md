# R3.1 Task 8 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t8.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing (no `pnpm add`, no `pnpm install`; the packages in `ui/node_modules` are already installed). Never run `npx` or `npm`; use `pnpm --dir ui ...` (for a type check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 8 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Projects and Floor from one label map"), exactly as that section, its Global Constraints, its Baseline and gates section, and its Review Focus line RF5 say. Do not run the Mutations rows M8 (user decision 2026-11-05, light gate: mutation checks run once before the release, not per task). Read before writing: the Task 8 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R10, R11, R12, R13, R15 and AC11, AC12, AC13; `DESIGN.md`; `ui/src/api.ts`, `ui/src/api-types.ts`, `ui/src/view-state.ts`, `ui/src/region-state.ts`, `ui/src/rail-fit.ts`, `ui/src/App.tsx`, `ui/src/panels.tsx`, `ui/src/app.css`, `ui/src/components/region.tsx`, `ui/src/components/controls.tsx`; `ui/test/panel.test.ts`, `ui/test/api-harness.ts`; the "Task 6" and "Task 7" notes in `.devrun/r3-1/plan-ambiguities.md` (Task 6 note 3: change the view only through `applyView`/`setAgeFilters`/`setRunsSlice`, never by assigning it).

Tasks 1-7 are committed (HEAD is the commit you start from; `ui/test/halt-wiring.test.ts`, `ui/test/halt-health.test.ts`, `ui/test/rail-fit.test.ts` and the Task 7 cases in `ui/test/panel.test.ts` must stay green); change only the files listed under "Files you may change" below.

Binding additions from the spec, plan and Task 7 reviews (they win over the plan where they differ):
- Task 7 review 1 m2: the room-button helper (`focusRoomOrFloor` in `ui/src/region-state.ts`) takes the room's `details` id, sets `details.open = true`, then scrolls to and focuses that room's `summary`. When the room does not exist it falls back to the Floor region as today. Cover the open-then-focus order with a node test.
- Spec m4: components without a Radix package in the list are native elements; no other `@radix-ui/*`.
- Spec m10: node-tested helpers live in `.ts` files (not `.tsx`); `projectKey`, `projectLabel`, `buildProjects` and the room-derivation logic are in `ui/src/readability.ts`. A Floor room exists only when sessions are returned for that project or per-project hidden-session evidence exists, never merely because the label map has an entry.
- Plan finding 6: browser rows of Tasks 7-12 are run by the pm and the behavior verifier, not by you. You run no browser. Cover everything the plan lists for browser checks that a node test can reach (derivation, labels, fallbacks, counters, hidden counts, actor states, ages, room-open and focus target selection) with node tests.
- Plan finding 10: Floor now replaces the interim `SessionsPanel` wrap and Projects gets its real body; Needs you, Unanswered, Runs and Competence keep their Task 7 interim bodies until Tasks 9-11. Ship no fake fixture rows.
- Hidden counts: the toolbar sum equals the sum of the age-hidden room counts plus the null-project group; hidden-auto is a separate global count, never allocated to a room.
- No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. No new direct dependency.

Files you may change: new `ui/src/readability.ts`, new `ui/src/components/floor.tsx`, `ui/src/panels.tsx`, `ui/src/App.tsx`, `ui/src/app.css`, `ui/src/region-state.ts` (m2 only and imports of the new helpers), new `ui/test/readability.test.ts`, `ui/test/panel.test.ts` and `ui/test/api-harness.ts` only to add cases, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). If you find `ui/src/api.ts` or the Python server must change, stop and report it as `blocked:` with the reason. If `scripts/ui_checks.py` or `tests/test_ui.py` rejects a correct Task 8 build, stop and report it as `blocked:`; do not change them. Checkpoints to `.devrun/r3-1/progress.md` under "Task 8", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 8" heading (append; never rewrite earlier headings).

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
