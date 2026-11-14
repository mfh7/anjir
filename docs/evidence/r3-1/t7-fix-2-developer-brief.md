# R3.1 Task 7 fix 2 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t7-fix-2.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not use `npx` or `npm` (they write logs outside the writable root); use `pnpm --dir ui ...` only (type-check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Fix the findings of Task 7 code review 2, report `docs/reviews/r3-1-t7-review-2.md` (in the tree; read it in full), as the pm design review `docs/evidence/r3-1/design-review-t7-reduced-motion.md` section "Required change (fix 2)" says. That section is binding and wins over the report where they differ. Also bind: `DESIGN.md` (Motion), the Task 7 plan section in `docs/plans/2026-11-04-anjir-r3-1.md`, and the fix 1 brief `docs/evidence/r3-1/t7-fix-1-developer-brief.md`. HEAD is the commit you start from.

Summary of the required change (read the design review for the exact wording):
- N1: the reduced-motion reset declarations carry `!important` (`transition`, `animation` on `*, *::before, *::after`; `transform` on `*:active`), with one comment line saying why.
- N1 test in `ui/test/styles.test.ts`: assert by the cascade rule, not by string presence (every declaration in the block is `!important`; every outside rule declaring `transition`/`animation`, and every outside `:active` rule declaring `transform`, is covered by a reset). Run it red against the current CSS first.
- N2: `stale` no longer requires `own.loading`; add the case named in the design review.
- N3: remove the unused `Announcement.now` field.

Files you may change: `ui/src/app.css`, `ui/src/region-state.ts`, `ui/src/App.tsx` and `ui/src/panels.tsx` only where N3 needs it, `ui/test/styles.test.ts`, `ui/test/panel.test.ts` only to add or adjust cases for N2/N3, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). If `ui/src/api.ts` must change, stop and report `blocked:` with the reason. No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. Checkpoints to `.devrun/r3-1/progress.md` under "Task 7 fix 2", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 7 fix 2" heading (append; never rewrite earlier headings). No mutation rows (the pm runs them).

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, the full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset from the previous build.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite.

Report: files changed, each command's summary line, the red run of the new N1 test (its failure line), a line per finding (N1, N2, N3) saying how it is fixed and which test pins it, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.

Do every step with a tool call; do not end the turn before the report.
