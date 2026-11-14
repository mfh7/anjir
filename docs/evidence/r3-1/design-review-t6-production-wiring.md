# R3.1 PM design review: Task 6 production wiring under test (docs/process.md §2.2)

- Date: 2026-11-05 17:22 WIB. PM seat (session 26934dee, `claude-opus-5-5`).
- Component: Task 6 request/halt wiring in `ui/src/api.ts` as exercised by `ui/test/` (plan task "Five-source
  requests and race-safe filter state"; commits `c0547a4`, fix 1 `4d187e0`).
- Blocking rounds on this component:
  1. Code review 1 (cloud Opus, `docs/reviews/r3-1-t6-review-1.md`, on `c0547a4`), finding B1: the generation
     wiring (`applyView` bump, `fetchPanel` capture, own-source dirtying, fragment cleanup at its call site) was
     untested; reviewer mutations R-b, R-c, R-e, R-d survived T. Fixed in `4d187e0` (harness `ui/test/api-harness.ts`).
  2. Code review 2 (local Opus `r-90a402bce947`, `docs/reviews/r3-1-t6-review-2.md`, on `4d187e0`), finding B2: the
     production 401 halt is unpinned; mutation O7 (`halted = true;` removed in `halt()`) survives all 70 tests, and a
     page that keeps polling with a rejected token would pass. Minors m-new-1 (O4 abort loop, O8 `call()` halted
     guard unpinned) and m-new-2 (O2: the m1 case runs at attempt 0, so `release` and `done(true)` look the same).

## Facts (PM check at `4d187e0`)

- The fix-1 harness imports the shipped `api.ts` and the real `Scheduler`/`Generations`; review 2 confirms it is not
  a copy or stub. Every round-1 survivor is now killed.
- The 401 tests that exist (`filters.test.ts:254`, `panel.test.ts`) call `finishRequest` with fake `PanelDeps` whose
  `halt` is a recorder; nothing runs the module's own `halt()`, `call()` guard or abort loop.
- The committed code is correct on both properties: the reviewer's probe on the harness passes on `4d187e0` and fails
  under O7.

## Shared invariant

Both blocks are one gap: a Task 6 property the plan names is tested on a helper with injected dependencies, while the
production wiring in `api.ts` that connects the helper to the page is not tested. Fix 1 closed the instances review 1
named, not the class, so round 2 found the next instance (halt). Another instance-by-instance patch invites a third
round.

## Alternatives

| Option | What it does | Pros | Cons |
| --- | --- | --- | --- |
| A. Patch B2 and the two minors only | Add the reviewer's halt harness case, O2 attempt case, O8 call case | Smallest change | Same pattern as fix 1: closes named instances, leaves any other unpinned wiring for a round 3 |
| B. Close the class (selected) | Fix 2 adds B2/m-new-1/m-new-2 cases, then enumerates every Task 6 property the plan, spec R8/R9/R15 and the dispositions name, and records for each the harness test that drives shipped `api.ts`/`live.ts` and a production-wiring mutation that the test kills; any property without one gets a harness case | Ends the class; the table gives review 3 a complete checklist to verify, not hunt | Larger fix run (one table plus a few cases) |
| C. Refactor `api.ts` to inject all deps and test it only through injection | Restructure the module | Uniform test seam | Product refactor in a test-gap fix, outside "no refactoring unrelated to these contracts"; Task 7 builds on `api.ts` now |

## Selected approach (B) and reason

B closes the shared invariant once, inside the files fix 1 already touched (`ui/test/`), with no product change.
A repeats the pattern that caused round 2. C changes production code to fix a test gap and conflicts with the plan's
Global Constraints.

## Required change (fix 2)

1. B2: harness case per review 2's steps 1-6 (obsolete status answered 401 after an age toggle: other four signals
   aborted, last global `no-token` after `tick(120_000)`, no new fetch, panels unchanged), plus the variant with the
   401 on a current `projectRuns` request.
2. m-new-1: after the halt, `call("/v1/health")` returns `unauthorized` with no new fetch.
3. m-new-2: the m1 case (or a copy) starts at attempt >= 1 and asserts the preserved attempt count after the
   closure (`retryInS` 2, not 1).
4. Wiring table `docs/evidence/r3-1/t6-wiring-table.md` (developer writes it to `.devrun/r3-1/t6-wiring-table.md`;
   the pm copies it): one row per Task 6 property (source of the requirement, harness test name, production-wiring
   mutation, killed yes/no). Every row killed.
5. No change under `ui/src/`. If a property cannot be pinned without one, `blocked:` with the reason.

## Verifier and mutation evidence

- Mutations O2, O4, O7, O8 from review 2 become M6 rows and must be killed; every row of the wiring table is run by
  the developer's driver (per-row `subprocess.run(..., timeout=600)`, `node --test --test-timeout=120000`).
- PM gate as for every TypeScript task; full suite in a fresh clone.
- Review 3: seat code-reviewer, `claude-opus-5-5`, started with `--override` under rule `claude-two-blocks`; the
  reason names this design review. It reviews fix 2 and judges the wiring table for completeness against the plan.
