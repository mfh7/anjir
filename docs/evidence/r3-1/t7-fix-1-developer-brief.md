# R3.1 Task 7 fix 1 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t7-fix-1.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not use `npx` or `npm` (they write logs outside the writable root); use `pnpm --dir ui ...` only (type-check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Fix the findings of Task 7 code review 1, report `docs/reviews/r3-1-t7-review-1.md` (in the tree; read it in full). Task 7 is committed (`5ed0266`); its plan section "Task 7" in `docs/plans/2026-11-04-anjir-r3-1.md`, `DESIGN.md`, spec `docs/specs/2026-11-04-anjir-r3-1-design.md` (R9, R12, R15) and the Task 7 brief `docs/evidence/r3-1/t7-developer-brief.md` bind. HEAD is `d095394`.

pm dispositions (binding; the decisions row "R3.1 Task 7 ... review 1" at the end of `docs/decisions.md`):
- B1: keep a retry mark until an outcome lands (the source's `error` or `completedAt` differs from the marked snapshot, or `loading` returns to false), not until any publication. Put the rule in a pure `.ts` helper (for example `retryMarkDone(mark, next)`) and add the lifecycle test the report names: failed state, mark, `{...s, loading: true}` still loading and not counted as failed, then a new error counted again, then success full.
- B2: the live-region announcement carries state only (connection or held event, failure count, waiting count, banner) and no read age. Apply the all-six-failed rule inside the shared `topLine`/`announcement` code, not only in `App`. Tests: the same panels at two `now` values give the identical announcement; an all-six-failed announcement has no `read … ago`.
- B3: the gutter sits outside the surface, using the existing `--gutter` variable (16/24/40 px by width) on the page wrapper; `.console` keeps `padding: 0`, `gap: 1px` over `--border`, one `--card` surface with a 1px `--border` edge (`DESIGN.md` Spacing). Pin it in a test that reads the built or source CSS if one already exists for CSS rules; otherwise name the rule in your report for the browser row of Task 12.
- B4: re-measure the rail fit when its content changes (a `ResizeObserver` on the rail content, plus `resize`). Keep the pure `railFits` tests; add a test for the trigger if it can be driven without a browser, otherwise name it in your report for Task 12.
- m1: Projects is `empty` only after a successful status read; loading while status is pending; with status failed, the annotation without the empty claim. Add the matrix case.
- m4 (auto-count half only): render `hidden dead auto sessions: N` in the Floor controls row so it shows for an empty Floor. Leave the Unanswered half to Task 9.
- m5: `hiddenCount` shows `…` while the owning source loads after a view change (generation bumped); add the case.
- m6: the reduced-motion block also covers `*::before, *::after` and sets `transform: none` on `:active`.
- m7: missing and rejected token get distinct copy (for example "No token: open the console with anjir ui." and "Token rejected: reopen the console with anjir ui."), selected by cause; add the case.
- Not in this fix: m2 (Task 8), m3 (recorded; `ui/src/api.ts` stays unchanged).

Files you may change: `ui/src/App.tsx`, `ui/src/main.tsx`, `ui/src/panels.tsx`, `ui/src/app.css`, `ui/src/view-state.ts`, `ui/src/region-state.ts`, `ui/src/components/controls.tsx`, `ui/src/components/region.tsx`, new pure helper files under `ui/src/`, `ui/test/panel.test.ts`, `ui/test/filters.test.ts`, `ui/test/api-harness.ts` only to add cases, new test files under `ui/test/`, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). If `ui/src/api.ts` must change, stop and report `blocked:` with the reason. No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. Checkpoints to `.devrun/r3-1/progress.md` under "Task 7 fix 1", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 7 fix 1" heading (append; never rewrite earlier headings). No mutation rows (light gate, user decision 2026-11-05).

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, the full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset from the previous build.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite.

Report: files changed, each command's summary line, a line per finding (B1-B4, m1, m4, m5, m6, m7) saying how it is fixed and which test pins it (or which Task 12 browser row must check it), the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.

Do every step with a tool call; do not end the turn before the report.
