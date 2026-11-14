# R3.1 Task 6 fix 1 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t6-fix-1.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not use `npx` or `npm` (they write logs outside the writable root); use `pnpm --dir ui ...` only (type-check: `pnpm --dir ui exec tsc --noEmit`). Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Fix the findings of the Task 6 code review, report `docs/reviews/r3-1-t6-review-1.md` (in the tree; read it in full). Task 6 is committed (`c0547a4`); its brief is `docs/evidence/r3-1/t6-developer-brief.md` and its plan section "Task 6 — Five-source requests and race-safe filter state" in `docs/plans/2026-11-04-anjir-r3-1.md` still binds.

pm dispositions (binding):
- B1 (blocking): test the production path end to end in node, as the report's fix describes (its first option: stub `globalThis.location`, `globalThis.history.replaceState`, `globalThis.fetch` with per-call deferred answers, fake timers, then import `api.ts`; or its second option: move the module state into an injectable class and test that class; choose one and record the choice). Cover `setAgeFilters` with status/inbox and `setRunsSlice` with runs/projectRuns: a slow answer for the old selection resolves after the new one and changes neither data, counts nor `completedAt`; exactly one new request starts and only for the touched source(s). Then add the review's mutations R-b (drop the bump in `applyView`), R-c (capture the generation after the answer), R-e (`markAllDirty` in `applyView`) and R-d (`readToken` drops `location.search`) as M6 rows and record each killed.
- m1: accept the fix. In the deferred closure of a current timeout (`ui/src/api.ts` near lines 260-266), check `gens.obsolete(panel, captured)` when it fires: if obsolete, `release` and schedule the latest read instead of `done(panel, false)`. Add a filters case: current timeout, toggle during the wait, deferred closure fires, attempt count unchanged, latest read starts without the timeout wait. Add one M6 row (remove the check, the case fails).
- m2: covered by the B1 harness: assert the `replaceState` URL after `start()` with `?dead=1&slice=r3-1#token=t` keeps the search and drops the fragment (row R-d).
- m3: fold into the B1 harness: after a simulated reconnect through `live.ts`'s production dependency, five requests start.
- The review's "Judgements (no finding)" need no change.

Files you may change: `ui/src/api.ts`, `ui/src/scheduler.ts`, `ui/src/live.ts`, `ui/src/view-state.ts`, `ui/src/App.tsx` (only if an injectable-class refactor needs it), `ui/test/filters.test.ts`, `ui/test/live.test.ts`, `ui/test/panel.test.ts`, `ui/test/scheduler.test.ts`, new test helper files under `ui/test/`, and the rebuilt `anjirlib/ui/static/` directory (output of `pnpm --dir ui build` only). No package change: `ui/package.json` and `ui/pnpm-lock.yaml` stay byte-identical. Behaviour already reviewed as correct stays unchanged. Checkpoints to `.devrun/r3-1/progress.md` under "Task 6 fix 1", ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 6 fix 1" heading (append; never rewrite earlier headings), mutation records appended to `.devrun/r3-1/t6-mutations.md` under a "Fix 1" heading.

Order: write the failing tests first and show them red against a mutated copy where the current code already passes (R-b, R-c, R-e, R-d must fail once the test exists); implement m1; run the checks. Mutations by hand: apply, run `pnpm --dir ui test`, confirm the named test fails, restore from saved bytes (never via git, sha256 identity asserted). Run a mutation script with `python3 -u` or `node`.

## Checks before you stop

Run from the writable root:
- `pnpm --dir ui test` (T): all green.
- `pnpm --dir ui build` (B) twice: exit 0, full `anjirlib/ui/static/` file set and per-file sha256 identical between the two builds; no stale or untracked leftover asset.
- `python3 scripts/ui_checks.py --root .` (G): `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, the new mutation rows, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.
