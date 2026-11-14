# R3.1 Task 9 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t9.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing (no `pnpm add`, no `pnpm install`; the packages in `ui/node_modules` are already installed). Never run `npx` or `npm`; use `pnpm --dir ui ...` (for a type check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 9 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Needs you and Unanswered without losing old work"), exactly as that section, its Global Constraints, its Baseline and gates section, and its Review Focus lines RF3 and RF5 say. Do not run the Mutations rows M9 (user decision 2026-11-05, light gate: mutation checks run once before the release, not per task). Read before writing: the Task 9 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R9, R10, R11, R12, R13, R15 and AC10, AC11, AC12, AC13; `DESIGN.md`; `ui/src/api.ts`, `ui/src/api-types.ts`, `ui/src/view-state.ts`, `ui/src/region-state.ts`, `ui/src/readability.ts`, `ui/src/rail-fit.ts`, `ui/src/App.tsx`, `ui/src/panels.tsx`, `ui/src/app.css`, `ui/src/components/region.tsx`, `ui/src/components/controls.tsx`, `ui/src/components/floor.tsx`; `ui/test/panel.test.ts`, `ui/test/filters.test.ts`, `ui/test/readability.test.ts`, `ui/test/styles.test.ts`, `ui/test/api-harness.ts`; the "Task 6", "Task 7", "Task 8" and "Task 8 fix 1" notes in `.devrun/r3-1/plan-ambiguities.md` (Task 6 note 3: change the view only through `applyView`/`setAgeFilters`/`setRunsSlice`, never by assigning it).

Tasks 1-8 are committed (HEAD is the commit you start from; every existing test must stay green); change only the files listed under "Files you may change" below.

Binding additions from the spec, plan and earlier reviews (they win over the plan where they differ):
- Task 7 review 1 m4, Unanswered half: the Unanswered region shows its rows and figures whenever the inbox read returns them, including when there is no open verdict; a hidden-only Unanswered (every row hidden by the age toggle) is `empty` with the hidden count and the toggle visible and operable. Pin both with node tests.
- Task 8 review 2 n1: add a test that, with inbox and competence `data: null, error: null, loading: true`, `regionState("projects", …)` carries no inbox annotation and `regionState("runs", …).annotations` is `[]` (only the Floor's competence consumer annotates while loading).
- Task 8 review 2 n2: the Floor's `actor names: not read` annotation shows only when the Floor kind is `full` or `cached` (a body with desks); not under loading, failed-without-data or empty. Adjust the existing matrix cases.
- Task 8 review 2 n3: `.cell .chip--bad` also sets `border-color: var(--destructive)`.
- Spec m4: components without a Radix package in the list are native elements; no other `@radix-ui/*`.
- Spec m10: node-tested helpers live in `.ts` files (not `.tsx`); inbox derivation (party kinds, waiting age, verdict/block split, hidden counts) goes in `ui/src/readability.ts` or a new `.ts` file; `ExpandableText` keeps its pure parts (id pairing, expanded state) testable from `.ts`. Node cannot import `.tsx` (`ERR_UNKNOWN_FILE_EXTENSION`); pin markup by source text as Task 8 did.
- Plan finding 6: browser rows of Tasks 7-12 are run by the pm and the behavior verifier, not by you. You run no browser. Cover everything the plan lists for browser checks that a node test can reach with node tests, and list the browser-only rows in your report for Task 12.
- Plan finding 10: Needs you and Unanswered now replace their Task 7 interim bodies; Runs and Competence keep theirs until Tasks 10-11. Ship no fake fixture rows.
- Literal text: message bodies and ids render as text nodes (React escaping), never through `dangerouslySetInnerHTML` or any HTML parsing.
- No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. No new direct dependency.

Files you may change: new `ui/src/components/inbox.tsx`, new `ui/src/components/expandable-text.tsx`, new pure helper `.ts` files under `ui/src/`, `ui/src/readability.ts`, `ui/src/region-state.ts`, `ui/src/panels.tsx`, `ui/src/App.tsx`, `ui/src/app.css`, `ui/test/readability.test.ts`, `ui/test/filters.test.ts`, `ui/test/panel.test.ts`, `ui/test/styles.test.ts`, new test files under `ui/test/`, `ui/test/api-harness.ts` only to add cases, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). If you find `ui/src/api.ts` or the Python server must change, stop and report it as `blocked:` with the reason. If `scripts/ui_checks.py` or `tests/test_ui.py` rejects a correct Task 9 build, stop and report it as `blocked:`; do not change them. Checkpoints to `.devrun/r3-1/progress.md` under "Task 9", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 9" heading (append; never rewrite earlier headings).

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, the full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset from the previous build.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, a line each for m4 (Unanswered half), n1, n2, n3 saying how it is done and which test pins it, the browser-only rows for Task 12, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.

Do every step with a tool call; do not end the turn before the report.
