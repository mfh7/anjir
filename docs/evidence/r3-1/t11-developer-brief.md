# R3.1 Task 11 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t11.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). To undo an edit or a mutant, write the saved original bytes back and check the sha256; never `git checkout -- <file>`. Install nothing (no `pnpm add`, no `pnpm install`; the packages in `ui/node_modules` are already installed). Never run `npx` or `npm`; use `pnpm --dir ui ...` (for a type check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Run node tests from `ui/` as `node --test --test-timeout=120000 'test/*.test.ts'` under a Python `subprocess.run(..., timeout=600)` when you run them outside `pnpm --dir ui test` (the `timeout` command is not installed). Ask nothing; nobody will answer.

## Task

Implement Task 11 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Selected-skill competence status, not scores"), exactly as that section, its Global Constraints and its Baseline and gates section say. Do not run the Mutations rows M11 (user decision 2026-11-05, light gate: mutation checks run once before the release, not per task). Read before writing: the Task 11 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R4, R12, R13, R14 and AC13, AC14; `DESIGN.md`; `ui/src/api.ts`, `ui/src/api-types.ts`, `ui/src/view-state.ts`, `ui/src/region-state.ts`, `ui/src/readability.ts`, `ui/src/runs-view.ts`, `ui/src/inbox-view.ts`, `ui/src/expandable.ts`, `ui/src/App.tsx`, `ui/src/panels.tsx`, `ui/src/app.css`, `ui/src/components/region.tsx`, `ui/src/components/controls.tsx`, `ui/src/components/floor.tsx`, `ui/src/components/runs.tsx`, `ui/src/components/expandable-text.tsx`; `ui/test/panel.test.ts`, `ui/test/readability.test.ts`, `ui/test/runs.test.ts`, `ui/test/styles.test.ts`, `ui/test/api-harness.ts`; the "Task 6" to "Task 10 fix 1" notes in `.devrun/r3-1/plan-ambiguities.md` (Task 6 note 3: change the view only through its setters, never by assigning it).

Tasks 1-10 are committed (HEAD is the commit you start from; every existing test must stay green); change only the files listed under "Files you may change" below.

Binding additions from the spec, plan and earlier reviews (they win over the plan where they differ):
- Task 10 review 2 n1: pin the Runs seat name markup `<div><dt>Seat</dt><dd className="nm">{r.seat}</dd></div>` in `ui/test/runs.test.ts` and the `.actor-id` `font-weight` `400` in `ui/test/styles.test.ts`; the review's mutants N-5 (the seat `dd` loses `nm`) and N-4 (`.actor-id` weight 500) must each fail.
- Task 10 review 2 n2: an executed run's reason is `verdict_line` alone, never `override_reason`; add to `ui/test/runs.test.ts` that an executed row with `verdict_line: null` and an `override_reason` has `reason === null`; mutant N-6 (`verdict_line ?? override_reason`) must fail. Do not change `ui/src/runs-view.ts` unless that test shows it is wrong.
- Names: actor names and ids follow DESIGN.md "Names" with the shared rules Task 10 fix 1 added (seat and actor names Sans 500 in ink, the small actor id 12px muted 400, model `mono` 400); reuse them, do not add a second look.
- Spec m4: components without a Radix package in the list are native elements; the Skill select uses the installed `@radix-ui/react-select` and the closed ledger-row disclosure uses the installed `@radix-ui/react-collapsible` (spec dependency table, R14 "closed ledger-row disclosure"; `ExpandableText` stays the one-line text disclosure), with a 44px real trigger (R15); no other `@radix-ui/*`.
- Spec m10: node-tested helpers live in `.ts` files (not `.tsx`): `buildCompetence(data, selectedStack)` in the new `ui/src/competence-view.ts`. Node cannot import `.tsx` (`ERR_UNKNOWN_FILE_EXTENSION`); pin markup by source text as Tasks 8-10 did, including every render branch (each status tone, absent evidence, unknown actor, null stack, null tier) and the text each branch prints, so a mutant that swaps a branch's value or text fails a test.
- Reuse: Task 8 `projectLabel`, Task 9 `ExpandableText` and the shell controls. Do not write a second one-line text disclosure (the ledger-row Collapsible above is the only new disclosure), a second label rule or a second actor-name rule (`runs-view.ts` has the configured-name lookup).
- Plan finding 6: browser rows are run by the pm and the behavior verifier, not by you. You run no browser. Cover with node tests everything the plan lists for browser checks that a node test can reach, and list the browser-only rows in your report for Task 12.
- Plan finding 10: Competence now replaces its Task 7 interim body. Ship no fake fixture rows.
- Literal text: ids, names and every field render as text nodes (React escaping), never through `dangerouslySetInnerHTML` or any HTML parsing.
- No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. No new direct dependency.

Files you may change: new `ui/src/competence-view.ts`, new `ui/src/components/competence.tsx`, new pure helper `.ts` files under `ui/src/`, `ui/src/readability.ts`, `ui/src/region-state.ts`, `ui/src/panels.tsx`, `ui/src/App.tsx`, `ui/src/app.css`, `ui/test/readability.test.ts`, `ui/test/panel.test.ts`, `ui/test/styles.test.ts`, `ui/test/runs.test.ts` (only if a binding addition above needs it), new test files under `ui/test/`, `ui/test/api-harness.ts` only to add cases, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). Every other file stays unchanged; if one must change, stop and report `blocked:` with the reason. If `ui/src/api.ts` or the Python server must change, or `scripts/ui_checks.py` or `tests/test_ui.py` rejects a correct Task 11 build, stop and report it as `blocked:`; do not change them. Checkpoints to `.devrun/r3-1/progress.md` under "Task 11", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 11" heading (append; never rewrite earlier headings).

Order: write the failing tests first and run them red (record the red summary line); implement; run the checks.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui exec tsc --noEmit`: exit 0.
- `pnpm --dir ui build` (B) twice: exit 0, the full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset from the previous build.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, the red summary line, each command's summary line, a line for each binding addition saying how it is done and which test pins it, the browser-only rows for Task 12, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.

Do every step with a tool call; do not end the turn before the report.
