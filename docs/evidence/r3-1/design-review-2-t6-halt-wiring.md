# R3.1 PM design review 2: Task 6 halt and token wiring under test (docs/process.md §2.2)

- Date: 2026-11-05 19:40 WIB. PM seat (session 56cad0a6, `claude-opus-5-5`).
- Component: Task 6 request/halt wiring in `ui/src/api.ts` and `ui/src/live.ts` as exercised by `ui/test/`
  (same component as design review 1, `design-review-t6-production-wiring.md`).
- Blocking rounds on this component: three.
  1. Review 1, B1 (generation wiring untested). Fixed in `4d187e0`.
  2. Review 2, B2 (production 401 halt unpinned, O7). Design review 1 chose option B (wiring table). Fixed in `63c7852`.
  3. Review 3 (local Opus seat run on account a, `--override claude-two-blocks`, `docs/reviews/r3-1-t6-review-3.md`,
     on `63c7852`), B3: X1 (`api.ts:127`, `haltHooks` loop), X2 (`live.ts:197`, `onHalt(stopLive)`) and X3
     (`api.ts:379`, health 401 at first load) survive all 84 tests. Minors m3-1 (X6, empty `#token=`), m3-2 (X4,
     `setRunsSlice` trim), m3-3 (row 32 and row 44 wording/assertions).

## Facts (PM check at `63c7852`)

- B2, m-new-1 and m-new-2 are closed (review 3, "Round-2 findings"). All 11 wiring rows the reviewer re-ran are
  killed and none is spurious.
- The committed code is correct on B3: the reviewer's probes P1 and P3 pass on `63c7852` and fail under X1, X2, X3.
  B3 is a test gap, not a product defect. The three lines predate Task 6.
- Full suite in a fresh clone at `63c7852`: `Ran 2204 tests`, `OK`.
- `rg -n 'halt|haltHooks|onHalt|isHalted|abort\(|unauthorized|readToken' ui/src/api.ts ui/src/live.ts`: 43 lines.
  The set of production lines on the halt/token path is finite and small.

## Shared invariant

All three blocks are one gap: a property R8/R9/R15 names holds in the code, but no harness test fails when the
production line that delivers it is removed. Design review 1 closed the class by property: the wiring table listed
the properties the plan and spec name. The reviewer enumerates by code line instead: it deletes lines on the halt
path. The two lists differ, so each round finds lines the property list never reached (round 3: the hook that
stops the stream, the first-load health check).

## Alternatives

| Option | What | Effort | Pro | Con |
| --- | --- | --- | --- | --- |
| A. Patch the instances | Fix 3 adds the reviewer's B3, m3-1, m3-2, m3-3 tests; review 4 by Opus | 1 kenari run (~1 h) + 1 Opus review (~45 min, ~15% of the 5-hour window) | Smallest brief | Same property-based enumeration; review 4 can find a new line, and a fourth block stops the slice for the user (process rule 49) |
| B. Enumerate by code line (selected) | Fix 3 adds the B3/m3 tests, then extends the wiring table with one row per production line on the halt/token/abort path (the 43-line list above, `api.ts` and `live.ts`): killed by a named harness test, or equivalent with a one-line reason. The PM closes Task 6 by running the reviewer's own mutants X1-X8 and every new row with a driver | 1 kenari run (~1-1.5 h) + PM driver (~20 min) | Closes the class the reviewer uses; the line list is finite and checkable by `rg`; no review 4 | No independent reviewer on the delta; the PM checks the reviewer's own mutants, and Task 13 runs one mutation pass before release |
| C. Change of direction | Accept Task 6 now (code correct per probes); fold the B3/m3 tests into the Task 7 run, which already changes `filters.test.ts` and `api-harness.ts` | 0 extra runs | Fastest | A blocking finding rides in a feature run; Task 7 has no mutation rows under the light gate (user decision 2026-11-05 19:05), so nothing would show X1-X3 killed; Task 7's review grows |

## Selected approach and reason

Option B. Option A repeats the enumeration that produced rounds 2 and 3. Option C leaves a blocking finding without
mutation evidence, because the light gate drops per-task mutation rows from Task 7. Option B makes the table's scope
the same as the reviewer's (production lines, not properties), and the scope is bounded (43 lines). The reviewer
named exact mutants and exact test steps, so the PM can verify the fix mechanically. A fourth Claude review round on
Task 6 does not run: if any PM-run row survives, the next step is the user (process rule 49), not another round.

## Required change (fix 3, tests only)

1. B3 step 1: "a 401 on a source while the stream is open closes the stream and never reopens it" (review 3, B3
   fix 1). Assert the events request's `aborted`, then after `drop()` and `tick(120_000)` the events request count
   stays 1 and `h.calls.length` does not grow.
2. B3 step 2: "a 401 on the first-load health read halts before any source starts" (B3 fix 2). Assert `isHalted()`,
   globals end in `no-token`, calls equal only `/v1/health` after `tick(120_000)`, no published panels.
3. m3-1: `#token=` with an empty value counts as no token (calls `[]`, globals `[{kind:"no-token"}]`, fragment
   cleaned).
4. m3-2: `setRunsSlice("  ")` omits `slice`; `setRunsSlice(" r3-2 ")` sends `slice:"r3-2"`.
5. m3-3: row 32 wording names a unit test; row 44 asserts each panel's `data` equals its answer after the event and
   no published snapshot contains the event's `data`.
6. Code-line table: append a section "Halt/token/abort lines" to `.devrun/r3-1/t6-wiring-table.md` with one row per
   line of the `rg` list above that is a statement (not a type, import or comment): file:line, statement, mutation
   (delete or negate the line), killing harness test, or `equivalent: <reason>`. X5 and X7 are recorded as
   equivalent with review 3's reasons.
7. No `ui/src/` change. If a line cannot be pinned without one, report `blocked:`.

## Verifier and mutation evidence (PM, after fix 3)

- T green, B twice identical, G ok, `-p test_ui.py` green, package files and `ui/src` unchanged.
- PM driver: X1, X2, X3, X4, X6, X8 killed; X5, X7 equivalent as recorded; every non-equivalent row of the new
  section killed. Full Python suite not rerun (no Python change; light-gate decision; Task 13 runs it).
- Any survivor: stop; the user decides (rule 49).
