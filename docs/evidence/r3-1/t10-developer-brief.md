# R3.1 Task 10 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t10.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing (no `pnpm add`, no `pnpm install`; the packages in `ui/node_modules` are already installed). Never run `npx` or `npm`; use `pnpm --dir ui ...` (for a type check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 10 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Recent seat runs with real identities and isolated slice"), exactly as that section, its Global Constraints, its Baseline and gates section, and its Review Focus line RF5 say. Do not run the Mutations rows M10 (user decision 2026-11-05, light gate: mutation checks run once before the release, not per task). Read before writing: the Task 10 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R10, R12, R13, R15 and AC11, AC13, AC15; `DESIGN.md`; `ui/src/api.ts`, `ui/src/api-types.ts`, `ui/src/view-state.ts`, `ui/src/region-state.ts`, `ui/src/readability.ts`, `ui/src/inbox-view.ts`, `ui/src/expandable.ts`, `ui/src/rail-fit.ts`, `ui/src/App.tsx`, `ui/src/panels.tsx`, `ui/src/app.css`, `ui/src/components/region.tsx`, `ui/src/components/controls.tsx`, `ui/src/components/floor.tsx`, `ui/src/components/inbox.tsx`, `ui/src/components/expandable-text.tsx`; `ui/test/panel.test.ts`, `ui/test/filters.test.ts`, `ui/test/readability.test.ts`, `ui/test/inbox.test.ts`, `ui/test/styles.test.ts`, `ui/test/api-harness.ts`; the "Task 6", "Task 7", "Task 8", "Task 8 fix 1" and "Task 9" notes in `.devrun/r3-1/plan-ambiguities.md` (Task 6 note 3: change the view only through `applyView`/`setAgeFilters`/`setRunsSlice`, never by assigning it).

Tasks 1-9 are committed (HEAD is the commit you start from; every existing test must stay green); change only the files listed under "Files you may change" below.

Binding additions from the spec, plan and earlier reviews (they win over the plan where they differ):
- Task 9 review 2 n1: pin the whole not-migrated render gate in `ui/src/components/inbox.tsx` (`{notMigrated ? <p className="annotation">{NOT_MIGRATED_COPY}</p> : null}`) and assert `NOT_MIGRATED_COPY === "Verdicts: not read (ledger not migrated)"`; the review's mutant Y1 (`notMigrated ?` to `false ?`) must fail.
- Task 9 review 2 n3: on a not-migrated verdict read (`open_verdicts.not_migrated === true`), the Projects strip does not show a pending count of 0; it shows the unknown figure ("…") for pending, with a matrix case in `ui/test/panel.test.ts` or `ui/test/readability.test.ts`. You may change `ui/src/readability.ts` for this.
- Spec m4: components without a Radix package in the list are native elements; no other `@radix-ui/*`.
- Spec m10: node-tested helpers live in `.ts` files (not `.tsx`); the runs derivation (actor name from `competence.actors`, id-only for unknown/failure, "no actor recorded" for null, result/refusal, reason from `verdict_line`/`override_reason` only, slice filter) goes in `ui/src/readability.ts` or a new `.ts` file. Node cannot import `.tsx` (`ERR_UNKNOWN_FILE_EXTENSION`); pin markup by source text as Tasks 8-9 did.
- Reuse: Task 8 `projectLabel`, Task 9 `ExpandableText` for long reasons, the shell controls for the slice input and Clear. Do not write a second disclosure or a second label rule.
- Plan finding 6: browser rows of Tasks 7-12 are run by the pm and the behavior verifier, not by you. You run no browser. Cover everything the plan lists for browser checks that a node test can reach with node tests, and list the browser-only rows in your report for Task 12.
- Plan finding 10: Runs now replaces its Task 7 interim body; Competence keeps its Task 7 body until Task 11. Ship no fake fixture rows.
- Literal text: reasons, ids and every field render as text nodes (React escaping), never through `dangerouslySetInnerHTML` or any HTML parsing.
- No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. No new direct dependency.

Files you may change: new `ui/src/components/runs.tsx`, new pure helper `.ts` files under `ui/src/`, `ui/src/readability.ts`, `ui/src/region-state.ts`, `ui/src/panels.tsx`, `ui/src/App.tsx`, `ui/src/app.css`, `ui/test/readability.test.ts`, `ui/test/filters.test.ts`, `ui/test/panel.test.ts`, `ui/test/styles.test.ts`, new test files under `ui/test/`, `ui/test/api-harness.ts` only to add cases, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). If you find `ui/src/api.ts` or the Python server must change, stop and report it as `blocked:` with the reason. If `scripts/ui_checks.py` or `tests/test_ui.py` rejects a correct Task 10 build, stop and report it as `blocked:`; do not change them. Checkpoints to `.devrun/r3-1/progress.md` under "Task 10", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 10" heading (append; never rewrite earlier headings).

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui exec tsc --noEmit`: exit 0.
- `pnpm --dir ui build` (B) twice: exit 0, the full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset from the previous build.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, a line for each binding addition saying how it is done and which test pins it, the browser-only rows for Task 12, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.

Do every step with a tool call; do not end the turn before the report.
