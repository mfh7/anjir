# R3.1 Task 6 fix 2 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t6-fix-2.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not use `npx` or `npm` (they write logs outside the writable root); use `pnpm --dir ui ...` only (type-check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Fix the findings of Task 6 code review 2, report `docs/reviews/r3-1-t6-review-2.md` (in the tree; read it in full), as the pm design review `docs/evidence/r3-1/design-review-t6-production-wiring.md` (read it in full) requires under "Required change (fix 2)". Task 6 is committed (`c0547a4`, fix 1 `4d187e0`); its plan section "Task 6 — Five-source requests and race-safe filter state" in `docs/plans/2026-11-04-anjir-r3-1.md`, the Task 6 developer brief `docs/evidence/r3-1/t6-developer-brief.md` and the fix 1 brief `docs/evidence/r3-1/t6-fix-1-developer-brief.md` bind. HEAD is `a0e0179`.

pm dispositions (binding):
- B2 (blocking): add the harness case the report's B2 fix describes (its steps 1-6), using `ui/test/api-harness.ts` and the shipped `ui/src/api.ts`; record `init.signal.aborted` per fetch in the harness. Add the variant with the 401 on a current `projectRuns` request.
- m-new-1: after the halt, `call("/v1/health")` returns `unauthorized` and records no new fetch; the B2 abort assertion covers O4.
- m-new-2: in the m1 case or a copy, bring the source to attempt 1 or more before the timing-out request, then assert the attempt count is preserved after the obsolete closure (the next failure reports `retryInS` for that count, 2 not 1).
- Class closure (design review option B): write `.devrun/r3-1/t6-wiring-table.md`, one row per Task 6 property that the plan section, spec R8/R9/R15 (`docs/specs/2026-11-04-anjir-r3-1-design.md`) or the dispositions name (request bodies, spacing, refresh, timeout and backoff floors, generations, obsolete handling, 401 halt of all five sources, fragment cleanup, live reconnect, five-source dirtying). Columns: property, where it is required (file and section), harness test name that drives the shipped `api.ts`/`live.ts`, production-wiring mutation (one exact edit of `ui/src/api.ts`, `ui/src/live.ts` or `ui/src/scheduler.ts`), killed yes/no. A property with no harness test gets one. Every row ends killed.
- Mutations O2, O4, O7, O8 of the report become M6 rows and must be killed.
- No change under `ui/src/`: the committed code is correct. If a property cannot be pinned without a source change, stop and report it as `blocked:` with the reason.

Files you may change: `ui/test/filters.test.ts`, `ui/test/live.test.ts`, `ui/test/panel.test.ts`, `ui/test/scheduler.test.ts`, `ui/test/api-harness.ts`, new test helper files under `ui/test/`. The static build must stay byte-identical (tests are not part of it). No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. Checkpoints to `.devrun/r3-1/progress.md` under "Task 6 fix 2", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 6 fix 2" heading (append; never rewrite earlier headings), mutation records appended to `.devrun/r3-1/t6-mutations.md` under a "Fix 2" heading.

Order: write the new tests first and show each one fails against its mutation (O7, O4, O8, O2 and every new wiring-table row); run the checks. Mutations by hand: save the original bytes, apply one edit, run the tests from `ui/` as `node --test --test-timeout=120000 'test/*.test.ts'` under a Python `subprocess.run(..., timeout=600)` (a timeout counts as killed; the driver then restores and continues, `docs/process.md` §2.22 #199), restore from saved bytes (never via git) and assert the sha256 matches. Run the driver with `python3 -u` so its log shows progress.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds and identical to the committed set; `git status --short anjirlib/ui/static` empty.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, the new mutation rows, the wiring table, anything you could not do. Final line: `OK` or `blocked: <reason>`.
