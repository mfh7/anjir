# R3.1 Task 6 fix 3 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t6-fix-3.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not use `npx` or `npm` (they write logs outside the writable root); use `pnpm --dir ui ...` only (type-check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Fix the findings of Task 6 code review 3, report `docs/reviews/r3-1-t6-review-3.md` (in the tree; read it in full), as the pm design review `docs/evidence/r3-1/design-review-2-t6-halt-wiring.md` (read it in full) requires under "Required change (fix 3, tests only)", items 1-7. The fix 2 brief `.devrun/r3-1/briefs/t6-fix-2.md` and the wiring table `.devrun/r3-1/t6-wiring-table.md` bind as before. HEAD is `0567c42`.

pm dispositions (binding):
- B3 (blocking): add the two harness cases of the report's B3 fix steps 1 and 2, driving the shipped `ui/src/api.ts` and `ui/src/live.ts` through `ui/test/api-harness.ts`. The stream case needs a plain instance that is not already halted in its process: put it in a new test file under `ui/test/` (node runs each file as its own process). For the health case, add an option to the harness `boot` that answers the first health read with a given status, or inline the setup as the report's probe P3 does.
- m3-1, m3-2, m3-3: as the report's fixes say.
- Code-line table (design review 2, item 6): append a section "Halt/token/abort lines" to `.devrun/r3-1/t6-wiring-table.md`. Build its list with `rg -n 'halt|haltHooks|onHalt|isHalted|abort\(|unauthorized|readToken' ui/src/api.ts ui/src/live.ts`; one row per statement line (skip type members, imports and comments, and say which lines you skipped and why). Columns: file:line, statement, mutation (delete the statement, or invert its condition), killing harness test name, killed yes/no, or `equivalent: <reason>`. X5 and X7 rows use the report's equivalence reasons. Every non-equivalent row ends killed; add a harness test for any row that survives.
- Mutation rows X1, X2, X3, X4, X6, X8 of the report must be killed.
- No change under `ui/src/`: the committed code is correct. If a line cannot be pinned without a source change, stop and report it as `blocked:` with the reason.

Files you may change: `ui/test/filters.test.ts`, `ui/test/live.test.ts`, `ui/test/panel.test.ts`, `ui/test/api-harness.ts`, new test files under `ui/test/`, `.devrun/r3-1/t6-wiring-table.md` (append only). The static build must stay byte-identical. No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. Checkpoints to `.devrun/r3-1/progress.md` under "Task 6 fix 3", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 6 fix 3" heading (append; never rewrite earlier headings), mutation records appended to `.devrun/r3-1/t6-mutations.md` under a "Fix 3" heading.

Order: write the new tests first and show each one fails against its mutation; then the table rows; then the checks. Mutations by hand: save the original bytes, apply one edit, run the tests from `ui/` as `node --test --test-timeout=120000 'test/*.test.ts'` under a Python `subprocess.run(..., timeout=600)` (a timeout counts as killed; the driver then restores and continues, `docs/process.md` §2.22 #199), restore from saved bytes (never via git) and assert the sha256 matches. Run the driver with `python3 -u` so its log shows progress.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds and identical to the committed set; `git status --short anjirlib/ui/static` empty.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite.

Report: files changed, each command's summary line, the new mutation rows, the new table section, anything you could not do. Final line: `OK` or `blocked: <reason>`.

Do every step with a tool call; do not end the turn before the report.
