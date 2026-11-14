# R3.1 Task 8 fix 1 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t8-fix-1.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not use `npx` or `npm` (they write logs outside the writable root); use `pnpm --dir ui ...` only (type-check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Fix the findings of Task 8 code review 1, report `docs/reviews/r3-1-t8-review-1.md` (in the tree; read it in full). Task 8 is committed (`52a92c2`); its plan section "Task 8" in `docs/plans/2026-11-04-anjir-r3-1.md`, `DESIGN.md`, spec `docs/specs/2026-11-04-anjir-r3-1-design.md` (R10-R13, R15) and the Task 8 brief `docs/evidence/r3-1/t8-developer-brief.md` bind. HEAD is the commit you start from.

pm dispositions (binding; the decisions row "R3.1 Task 8 review 1" at the end of `docs/decisions.md`):
- B1: `.room > summary:focus-visible` gets `outline: 2px solid var(--ring); outline-offset: -3px;` (DESIGN.md Controls/States). Pin it with a test that reads `ui/src/app.css`; the test must fail before the fix. If `ui/test/styles.test.ts` already parses rules, put it there.
- m1: add the case `kind: "refusal"` with `ended_at: null` expecting `refused` (refusal wins over running).
- m2: when the competence read is not successful (loading or failed), the Floor says so: add `floor: { competence: [...] }` to the annotation table in `ui/src/region-state.ts` with the copy `actor names: not read`, and a matrix case. Do not fall back to the status `actor` field. Update disposition 5 under "Task 8" in `.devrun/r3-1/plan-ambiguities.md` by appending a line under a new "Task 8 fix 1" heading (never rewrite earlier headings).
- m3: number and unit joined by a no-break space (U+00A0) in `seenText` and any other age text Task 8 added; update the tests.
- m4: the `refused` chip in the strip gets the chip shape (padding, 1px border, 4px radius per DESIGN.md Spacing); make the base `.chip` rule unscoped or add `.cell .chip`, keeping the room variant.
- m5: key rooms by a value that cannot collide between the null room and an explicit id `(none)` (for example `r.projectId === null ? "null:" : "id:" + r.projectId`).
- m6: write the expected row of `ui/test/readability.test.ts:191` literally.
- m7: pin the toolbar wiring `hiddenCount(states.floor.kind, floor.totalHidden` in the existing App source test.

Files you may change: `ui/src/app.css`, `ui/src/readability.ts`, `ui/src/region-state.ts`, `ui/src/components/floor.tsx`, `ui/src/App.tsx` only where m2 or m7 needs it, `ui/test/readability.test.ts`, `ui/test/panel.test.ts`, `ui/test/styles.test.ts`, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). If `ui/src/api.ts` must change, stop and report `blocked:` with the reason. No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. Checkpoints to `.devrun/r3-1/progress.md` under "Task 8 fix 1", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 8 fix 1" heading (append). No mutation rows (light gate, user decision 2026-11-05).

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, the full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset from the previous build.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite.

Report: files changed, each command's summary line, the red run of the B1 test (its failure line), a line per finding (B1, m1-m7) saying how it is fixed and which test pins it, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.

Do every step with a tool call; do not end the turn before the report.
