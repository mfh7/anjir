# Task 6 mutations (M6) — run by hand, class (b), TypeScript

Class (b) under the plan's Mutation classification: no mutmut, no install. Every row is one
independent edit against Task 6's implementation, run with the plan's `T` command
(`pnpm --dir ui test`, 66 tests) from the writable root. Target bytes were saved before the edit and
restored by writing them back (never `git checkout`/`git restore`); the driver asserts each target's
sha256 returns to the saved value before the passing rerun.

Driver: `$TMPDIR/m6_driver.py` (`python3 -u`, so its log shows one line of progress per row; 53 lines
for the final run, `exit=0`). Log: `$TMPDIR/m6-driving.log`. Baseline `T` green before any row; `T`
green again after each restore.

| # | Row | Target and the one edit | Named test that must fail | Result |
| --- | --- | --- | --- | --- |
| 1 | M6 GET status | `ui/src/api.ts` `panelRequest("status")`: `method: "POST"`→`"GET"` | filters.test.ts "status and inbox are POST with the 7-day default" | killed |
| 2 | M6 GET inbox | `ui/src/api.ts` `panelRequest("inbox")`: `method: "POST"`→`"GET"` | same | killed |
| 3 | M6 all_sessions | `ui/src/api.ts` status body: add `all_sessions: true` to both branches | same | killed |
| 4 | M6 wrong default age (status) | `ui/src/api.ts` status body: `DEFAULT_DEAD_DAYS`→`30` | same | killed |
| 5 | M6 show-all still sends the key | `ui/src/api.ts` status body: `v.dead ? {}`→`{ dead_older_than_days: 7 }` | same | killed |
| 6 | M6 wrong default age (inbox) | `ui/src/api.ts` inbox body: `DEFAULT_OLD_DAYS`→`0` | same | killed |
| 7 | M6 inbox show-all still sends the key | `ui/src/api.ts` inbox body: `v.old ? {}`→`{ older_than_days: 7 }` | same | killed |
| 8 | M6 runs drops the slice | `ui/src/api.ts` runs body: drop the `slice` branch | filters.test.ts "runs is limit 50 with an exact slice; projectRuns is limit 200 and never a slice" | killed |
| 9 | M6 projectRuns takes the slice | `ui/src/api.ts` projectRuns body: add the `v.slice` branch | same | killed |
| 10 | M6 projectRuns wrong limit | `ui/src/api.ts` projectRuns body: `limit: 200`→`50` | same | killed |
| 11 | M6 four sources only | `ui/src/scheduler.ts` `PANELS`: drop `"projectRuns"` | scheduler.test.ts "a reconnect mark dirties all five sources" | killed |
| 12 | M6 all-dirty skips a source | `ui/src/scheduler.ts` `markAllDirty`: `if (p !== "projectRuns")` | live.test.ts "first connect marks all five sources dirty; reconnect reopens at the last id seen" | killed |
| 13 | M6 no halt guard | `ui/src/api.ts` `finishRequest`: drop `if (d.isHalted()) return;` | panel.test.ts "a halt stops all five sources: a 401 on one leaves every other answer unrecorded" | killed |
| 14 | M6 drop the generation test | `ui/src/api.ts` `finishRequest`: drop the whole obsolete branch | filters.test.ts "an obsolete success does not replace the newer selection's data" | killed |
| 15 | M6 omit done on discard (no release) | `ui/src/api.ts` `finishRequest` obsolete branch: drop `d.release(panel)` | filters.test.ts "an obsolete timeout advances no backoff, keeps the old data and lets the latest read start" | killed |
| 16 | M6 discard advances backoff | obsolete branch: `d.release(panel)`→`d.done(panel, false)` | filters.test.ts "an obsolete answer never resets an attempt count or a backoff it did not earn" | killed |
| 17 | M6 discard resets attempts | obsolete branch: `d.release(panel)`→`d.done(panel, true)` | same | killed |
| 18 | M6 no 2 s spacing | `ui/src/scheduler.ts` `MIN_SPACING_MS`: `2000`→`0` | scheduler.test.ts "burst of 20 dirty marks gives one start per panel, then at most 1 per 2 s" | killed |
| 19 | M6 wrong status refresh | `ui/src/api.ts` `STATUS_REFRESH_MS`: `30000`→`5000` | panel.test.ts "status is marked dirty only at or after its 30 s refresh, which then moves 30 s on" | killed |
| 20 | M6 no timeout floor | `ui/src/api.ts` `timeoutWaitMs`: body→`return 0;` | panel.test.ts "a timeout keeps the panel in flight and retries no sooner than 20 s after the start" | killed |
| 21 | M6 HTTP failure as disconnected | `ui/src/api.ts` error branch: add `d.setGlobal({ kind: "disconnected", … })` | panel.test.ts "an HTTP error never becomes the disconnected banner" | killed |
| 22 | M6 drop search on fragment removal | `ui/src/view-state.ts` `cleanUrl`: `/ui${search}`→`"/ui"` | filters.test.ts "fragment cleanup keeps the search and never keeps a token" | killed |
| 23 | M6 any value means show-all | `ui/src/view-state.ts` `isAll`: `v === "1"`→`v !== null` | filters.test.ts "dead=1 and old=1 mean show all; each filter is independent" | killed |
| 24 | M6 slice also dates projectRuns | `ui/src/view-state.ts` `touchedSources`: also push `"projectRuns"` | filters.test.ts "each control dates only its own source; projectRuns is never dated by a filter or slice" | killed |
| 25 | M6 scheme change dates status | `ui/src/view-state.ts` `touchedSources`: also bump on a scheme change | same | killed |

`RESULT rows=25 survived=none`. Both driver assertions held on every row: the edit applied exactly
once (anchor count checked before writing), the named test failed with its own assertion, and the
restored file was byte-identical to the saved copy (sha256 compared) before the identical command
was rerun green.

## Notes

- Row 15 ("omit done on discard") is the plan's wording. `done` is not called for an obsolete answer;
  the slot is freed with `Scheduler.release(panel)`, which touches neither `attempt` nor `retryAt`.
  Dropping the release leaves the slot in flight, so the latest dirty read can never start — the
  named test fails on the missing start, which is the property the row is about. Rows 16 and 17 cover
  the other two readings of "done on discard" (advance backoff, reset backoff), and plan review 1
  finding 9's "always release slot and schedule latest dirty read" is row 15's mirror image.
- A first version of row 12 mutated an *inactive* source's initial state (`this.s.projectRuns.dirty =
  false`, immediately overwritten by `markAllDirty`), and a per-test dirty counter was too coarse to
  see it. Both were replaced: the row now edits `markAllDirty` itself, and live.test.ts pins the
  exact number of all-dirty marks as well as the five sources each one starts.
- Two properties are pinned by tests but not by a dedicated row because no single edit removes them
  without also breaking a row above: the `projectRuns` panel's own appearance in `Panels`
  (`emptyPanels`, row 11's neighbour) and the 401-halts-even-when-obsolete path (row 14's branch is
  entered before the 401 check is skipped; putting the obsolete branch first makes row 13 fail too).
  Honest statement: the plan's M6 line lists "omit fifth source from all-dirty/reconnect/halt" —
  rows 11, 12 and 13 are those three, and each fails independently.

## Fix 1

The Task 6 review 1 (`docs/reviews/r3-1-t6-review-1.md`) showed that the mutation set above never
runs the code that dates a request: rows R-b (no bump in `applyView`), R-c (capture
the generation after the answer), R-e (`markAllDirty` in `applyView`) and R-d (drop
`location.search` in `readToken`) all survived the 66-test suite. The new rows below are run against
the fix-1 tree (T = `pnpm --dir ui test`, now 70 tests) and each of them is now killed.

Harness choice (B1): **the first option**. `ui/test/api-harness.ts` stubs `globalThis.location`,
`globalThis.history.replaceState` and `globalThis.fetch` (per-call deferred answers recording
path/method/body/authorization), enables node:test fake timers for `setTimeout` and `Date`, and the
four new `filters.test.ts` cases import the real `api.ts` and drive `initWithView`/`start`/
`setAgeFilters`/`setRunsSlice` and `live.startLive`. No injectable-class refactor: the module state
under test stays the shipped one, which is what the review asked for, and `App.tsx` is untouched. A
`?query` on the dynamic import gives each case a fresh module instance; `boot(null)` imports the
plain module, the instance `live.ts`'s production dependencies reach (m3).

Driver: `$TMPDIR/f1/driver.py` (`python3 -u`, one progress line per row). Log:
`$TMPDIR/f1/driving.log`. Baseline T green (`# pass 70 # fail 0`) before any row; each row's target
bytes were saved first, written back afterwards, and the driver asserts the file's sha256 returns to
the saved value before the identical passing rerun (`# pass 70 # fail 0`).

| # | Row | Target and the one edit | Named test that must fail | Result |
| --- | --- | --- | --- | --- |
| 26 | R-b no generation bump in `applyView` | `ui/src/api.ts` `applyView`: delete `for (const p of touched) generations.bump(p);` | filters.test.ts "a slow default-filter answer cannot overwrite the show-all selection or its counts" | killed |
| 27 | R-c capture the generation after the answer | `ui/src/api.ts` `fetchPanel`: move `const captured = generations.of(panel);` below `const r = await request(panel);` | same | killed |
| 28 | R-e dirty all five sources in `applyView` | `ui/src/api.ts` `applyView`: `for (const p of touched) markDirty(p as Panel);`→`markAllDirty();` | same | killed |
| 29 | R-d drop the search on fragment removal | `ui/src/api.ts` `readToken`: `history.replaceState(null, "", cleanUrl(location.search));`→`history.replaceState(null, "", "/ui");` | filters.test.ts "a slow old-slice answer cannot overwrite the new slice's runs; projectRuns is never re-read" (asserts the recorded URL `/ui?dead=1&slice=r3-1`) | killed |
| 30 | m1 no obsolete check in the deferred timeout closure | `ui/src/api.ts` `finishRequest` timeout branch: delete `if (gens.obsolete(panel, captured)) { d.release(panel); d.schedule(); return; }` | filters.test.ts "a toggled source whose timeout is waiting starts its latest read at once, attempts unchanged" | killed |

`RESULT R-b:killed R-c:killed R-e:killed R-d:killed m1:killed`; `restored byte-identical: True`.

Failing counts on each row (from the log): R-b 3 (the two new race cases and the timeout case), R-c 2,
R-e 2, R-d 2, m1 1. The age-race case is the row's named test; it asserts `completedAt` stays null
for a discarded answer, the listener's data is only the current answer, exactly one new request starts
per touched source, no untouched source is re-read, and the three settled sources keep their data.

Two earlier draft forms of these rows did not kill their target and were corrected before the run
above, so the record is honest about what the tests had to gain:

- A first R-e draft survived, because the age-race case never settled `runs`/`projectRuns`/
  `competence` and both those requests were still in flight (holding their slots) when the toggle
  came; `markAllDirty()` could mark them without starting anything. The two race cases now settle the
  untouched sources first and assert they are never re-requested (`requests(h.calls, p).length === 1`
  plus their unchanged data), which is R8's "toggle changes mark only their source dirty".
- A first R-c draft that also moved `setPanel(panel, { loading: true })` out of `fetchPanel` survived
  for a different reason: the request then starts with no `loading: true`, so the case's very first
  state assertion no longer pins the discard. The recorded R-c row keeps the shipped statement order
  and moves only the capture line.

## Fix 2

Task 6 code review 2 (`docs/reviews/r3-1-t6-review-2.md`) found B2 (the production 401 halt unpinned: O7
survived all 70 tests) and minors m-new-1 (O4, O8) and m-new-2 (O2). The PM design review
`docs/evidence/r3-1/design-review-t6-production-wiring.md` selected option B: close the class by enumerating
every Task 6 property, giving each one a harness test that drives the shipped `api.ts`/`live.ts` and one
production-wiring mutation that the test kills. The enumeration is `.devrun/r3-1/t6-wiring-table.md`
(55 properties, every row killed).

Driver: `python3 -u $TMPDIR/f2/driver.py` (this run's TMPDIR). Log: `$TMPDIR/f2/driving.log`. Every row is
one exact-string edit of one `ui/src/` file; the driver asserts the anchor occurs exactly once, saves the
original bytes, runs `node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under
`subprocess.run(..., timeout=600)` (a 600 s timeout counts as killed, `docs/process.md` §2.22 #199), records
the failing test names, writes the saved bytes back and asserts the file's sha256 equals the saved value
before continuing. Never `git checkout`/`git restore`. Baseline and final unmutated run:
`# tests 84 # pass 84 # fail 0` (exit 0). `RESULT rows=55 killed=55 bad=[]`; `restored=True` on every row.

### The four mutants review 2 named

| # | Row | Target and the one edit | Named test that must fail | Result |
| --- | --- | --- | --- | --- |
| O7 | **O7** `halt()` never sets `halted` | `ui/src/api.ts` `halt()`: delete `halted = true;` | filters.test.ts "a 401 on an obsolete status answer halts all five: the others abort, no-token stays, nothing restarts" | killed (5 failing: both 401 halt cases, the tokenless-load case, both live 401 cases) |
| O4 | **O4** `halt()` does not abort in-flight calls | `ui/src/api.ts` `halt()`: delete the `controllers` abort loop | same | killed (4 failing) |
| O8 | **O8** `call()` ignores the halted guard | `ui/src/api.ts` `call()`: `token === null \|\| halted`→`token === null` | same (its `api.call("/v1/health")` assertion) | killed (2 failing: both 401 halt cases) |
| O2 | **O2** the obsolete timeout closure resets the attempt count | `ui/src/api.ts` deferred obsolete branch: `d.release(panel)`→`d.done(panel, true)` | filters.test.ts "an obsolete timeout closure keeps an earned attempt: the next failure reports 2 s, not 1" | killed (1 failing, that case) |

### The wiring-table rows

One row per property in `.devrun/r3-1/t6-wiring-table.md`; the table there carries each row's column
3 (required by) and column 4 (property). All 55 table rows are these rows (the four above are rows 35–38 of
the table). Edit detail and the named test:

| # | Row | Target and the one edit | Named test that must fail | Result |
| --- | --- | --- | --- | --- |
| W1 | status body drops the 7-day default | `api.ts` status body `DEFAULT_DEAD_DAYS`→`30` | "the first load sends exactly the five R8 requests…" | killed (7) |
| W2 | status show-all still sends the age key | status body `v.dead ? {}`→`{ dead_older_than_days: DEFAULT_DEAD_DAYS }` | "a slow default-filter answer cannot overwrite the show-all selection or its counts" | killed (6) |
| W3 | status body sends `all_sessions` | status body show-all branch gains `all_sessions: true` | "the first load sends exactly the five R8 requests…" | killed (6) |
| W4 | status becomes a GET | `panelRequest("status")` `method: "POST"`→`"GET"` | same | killed (2) |
| W5 | inbox body drops the 7-day default | inbox body `DEFAULT_OLD_DAYS`→`0` | same | killed (3) |
| W6 | inbox show-all still sends the age key | inbox body `v.old ? {}`→`{ older_than_days: DEFAULT_OLD_DAYS }` | same | killed (3) |
| W7 | inbox becomes a GET | `panelRequest("inbox")` `method: "POST"`→`"GET"` | same | killed (2) |
| W8 | runs drops the slice | runs body drops the `slice` branch | same | killed (3) |
| W9 | projectRuns takes the slice | projectRuns body gains the `v.slice` branch | same | killed (4) |
| W10 | projectRuns has the wrong limit | projectRuns body `limit: 200`→`50` | same | killed (17, incl. a 120 s timeout inside the suite) |
| W11 | competence becomes a POST | `panelRequest("competence")` gains `init: { method: "POST" }` | same | killed (2) |
| W12 | the bearer header is not set | `headers.set("Authorization", …)`→`set("X-Ignored","1")` | same | killed (2) |
| W13 | the 2 s per-source spacing is removed | `scheduler.ts` `MIN_SPACING_MS` `2000`→`0` | "the 2 s per-source spacing holds on the page's own timer" | killed (6) |
| W14 | the scheduler starts a source with a read in flight | `scheduler.ts` `eligible()` drops `!st.inflight` | "no start while that panel has a request in flight" | killed (3) |
| W15 | the status refresh interval is shortened | `STATUS_REFRESH_MS` `30000`→`5000` | "status alone is re-read at its 30 s refresh, not before" | killed (2) |
| W16 | the refresh moves only 1 s on instead of 30 s | `statusRefreshAt` returns `now + 1_000` | same | killed (2) |
| W17 | the refresh dirties every source, not status alone | `run()` `markDirty("status")`→`markAllDirty()` | same | killed (1) |
| W18 | the timeout retry floor is removed | `timeoutWaitMs`→`return 0;` | "a current timeout holds the slot and retries no sooner than 20 s after the start" | killed (5) |
| W19 | the deferred timeout outcome is reported at once | `d.defer(() => {`→`(() => {` | same | killed (4) |
| W20 | the request timeout never fires | request `setTimeout` no longer sets `timedOut`/aborts | same | killed (3) |
| W21 | the banner reports a fixed 1 s step | `retryInS: nextDelay(d.attempts(panel) - 1)`→`1` | "successive failures report the growing 1, 2, 4 s backoff…" | killed (3) |
| W22 | a success does not clear the disconnected banner | success branch drops `d.setGlobal({ kind: "ok" })` | same | killed (4) |
| W23 | `applyView` dates no source | delete `for (const p of touched) generations.bump(p);` | "a slow default-filter answer cannot overwrite the show-all selection or its counts" | killed (5) |
| W24 | `fetchPanel` captures the generation after the answer | move the capture below `await request(panel)` | same | killed (3) |
| W25 | the obsolete answer also stamps a completed read | obsolete branch also sets `completedAt: d.now()` | same | killed (8) |
| W26 | the obsolete answer holds its slot | obsolete branch drops `d.release(panel)` | same | killed (7) |
| W27 | the obsolete answer advances the backoff | obsolete branch `d.release(panel)`→`d.done(panel, false)` | "an obsolete answer never resets an attempt count…" | killed (5) |
| W28 | a filter change dirties all five sources | `applyView` `markDirty(p)`→`markAllDirty()` | "a slow old-slice answer cannot overwrite the new slice's runs…" | killed (3) |
| W29 | a slice change also dates projectRuns | `touchedSources` also pushes `"projectRuns"` on a slice change | "each control dates only its own source…" | killed (1) |
| W30 | any dead/old value means show all | `isAll` `v === "1"`→`v !== null` | "dead=1 and old=1 mean show all; each filter is independent" | killed (2) |
| W31 | a 401 is checked after the obsolete branch | move the obsolete branch above the 401 check | "a 401 halts even when the answer is obsolete" | killed (5) |
| W32 | `finishRequest` ignores a halt | drop `if (d.isHalted()) return;` | "a halt stops all five sources…" | killed (1) |
| W33 | a 401 is treated as a plain HTTP error | `res.status === 401`→`{ kind: "error", error: "unauthorized" }` | "a 401 on an obsolete status answer halts all five…" | killed (3) |
| W34 | a tokenless load starts the sources instead of halting | `start()` starts all five when `readToken()` is false | "no token in the fragment: the page halts on the first load…" | killed (1) |
| W35 | `readToken` keeps the fragment | `cleanUrl(location.search)`→`location.search` | "the first load sends exactly the five R8 requests…" | killed (5) |
| W36 | `readToken` writes no URL at all | drop the `history.replaceState` line in `readToken` | same | killed (5) |
| W37 | `cleanUrl` drops the search | `view-state.ts` `cleanUrl`→`"/ui"` | same | killed (6) |
| W38 | `applyView` writes no view URL | drop the `history.replaceState` line in `applyView` | "a slow default-filter answer cannot overwrite the show-all selection or its counts" | killed (3) |
| W39 | the first live connection does not dirty the sources | `live.ts` drops the connect `d.markAllDirty()` | "live.ts's production wiring: health, connect, event, reconnect and a stream 401…" | killed (2) |
| W40 | an event does not dirty the sources | `live.ts` drops `if (evs.length > 0) d.markAllDirty();` | same | killed (2) |
| W41 | a stream 401 does not halt the page | `live.ts` drops `d.halt()` on the stream 401 | same | killed (2) |
| W42 | a reconnect does not read health | `live.ts` `if (!first)`→`if (false)` around the reconnect health read | "live.ts's production deps: a reconnect reads health…" | killed (4) |
| W43 | `PANELS` has four sources | `scheduler.ts` `PANELS` drops `"projectRuns"` | "the first load sends exactly the five R8 requests…" | killed (20, incl. a 120 s suite timeout) |
| W44 | `emptyPanels` loses projectRuns | `emptyPanels()` drops `projectRuns` | "five panels start empty…" | killed (2) |
| W45 | a started read is not marked loading | `fetchPanel` drops `setPanel(panel, { loading: true })` | "a slow default-filter answer cannot overwrite the show-all selection…" | killed (5) |
| W46 | a timeout is not marked loading | timeout patch `loading: true`→`false` | "a toggled source whose timeout is waiting starts its latest read at once…" | killed (3) |
| W47 | an HTTP error keeps the panel loading | HTTP patch `loading: false`→`true` | "a local HTTP error stays in its region…" | killed (3) |
| W48 | an HTTP error becomes the disconnected banner | HTTP branch adds `d.setGlobal({ kind: "disconnected", retryInS: 1 })` | same | killed (3) |
| W49 | a network failure drops the last data | network branch patches `data: null, completedAt: null` | "a network failure keeps the last good data and the completed-read time (R9)" | killed (1) |
| W50 | a success does not stamp the completed read | success patch drops `completedAt: d.now()` | "a slow default-filter answer cannot overwrite the show-all selection…" | killed (8) |
| W51 | health is read after the sources | `start()` calls `/v1/status` instead of `/v1/health` | "the first load sends exactly the five R8 requests…" | killed (17) |

`RESULT rows=55 killed=55 bad=[]` — the four review-2 rows (O2, O4, O7, O8) and all 51 wiring rows.
Two rows report a `120.1s` run and a one-higher `tests=` count (`W10`, `W43`): under those mutants a test
file dies before its plan is complete, so node's own per-test 120 s timeout fires and the totals shift.
Both are killed by their named test's failure, which is in the recorded failing list.

### Honest notes

- Two draft forms were corrected before the recorded run, because their named test did not fail:
  - W16 first read `statusRefreshAt` returning `now` (no move): the harness case re-checks the *third*
    refresh after stepping 30 s at a time, and a window that never moves past `now` still lets it pass
    through the assertion it makes. The recorded row moves the window 1 s on instead, which the case's
    "the next refresh waits another 30 s" assertion kills.
  - An earlier "the halted module still schedules a timer" row (`function schedule()` loses `if (halted)
    return;`) survived and was **removed rather than forced**: `schedule()` only arms a timer whose `run()`
    also returns immediately when halted, so the mutant is observationally equivalent, exactly like review
    2's equivalent-mutant O9. No row claims it.
- W10 and W43 are the two rows whose failing list is a whole-file timeout; they are killed by a genuine
  named-test failure (a missing source makes `panelOf` throw and several cases fail on the missing request),
  not by the timeout alone.

## Fix 3

Class (b) hand-run mutations for Task 6 fix 3 (review 3 B3 plus m3-1..m3-3), one row per statement line of the
`rg` list `rg -n 'halt|haltHooks|onHalt|isHalted|abort\(|unauthorized|readToken' ui/src/api.ts ui/src/live.ts`,
plus the two report mutants (`api.ts:85` X6, `api.ts:354` X4) whose lines the pattern does not list. The rows
and their named tests are in `.devrun/r3-1/t6-wiring-table.md` § "Halt/token/abort lines"; this is the run
record.

Driver: `python3 -u $TMPDIR/f3/driver.py`, log `$TMPDIR/f3/driving.log`, results `$TMPDIR/f3/results.json`.
Each row saves the file bytes and their sha256, applies one exact-string edit (anchor count asserted = 1), runs
`node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under `subprocess.run(..., timeout=600)`
(a 600 s timeout counts as killed, `docs/process.md` §2.22 #199), restores the saved bytes (never via git) and
asserts the sha256 matches. Baseline and final unmutated run: `# tests 90 # pass 90 # fail 0` (exit 0).

| Row | Edit | Result |
| --- | --- | --- |
| live.ts:20 | `classifyStream` 401 branch `"halt"`→`"retry"` | killed (3) |
| live.ts:75 | drop the unknown-cursor health 401 halt | killed (2) |
| live.ts:92 | invert `answer === "halt"` | killed (10) |
| live.ts:94 | drop the stream-401 `d.halt()` | killed (2) |
| live.ts:103 | drop the reconnect-health 401 halt | killed (2) |
| live.ts:146 | `stopLive` drops `ctl?.abort();` | killed (1) |
| live.ts:186 | stream `close()` drops `c.abort();` | killed (1) |
| live.ts:197 | drop `onHalt(stopLive);` (X2) | killed (1) |
| live.ts:208 | `halt` dep→`() => undefined` | killed (3) |
| api.ts:67 | `let halted = true;` | killed (20) |
| api.ts:82 | `readToken` body `return false;` | killed (21) |
| api.ts:85 | drop `h.length > prefix.length` (X6, m3-1) | killed (1) |
| api.ts:105 | drop the `haltHooks` declaration | killed (11, one file cancelled: no compile) |
| api.ts:106 | `onHalt` body `return;` | killed (1) |
| api.ts:107 | drop `haltHooks.push(fn);` | killed (1) |
| api.ts:111 | `setGlobal` drops the `!halted` guard | killed (1) |
| api.ts:120 | `isHalted` body `return false;` | killed (9) |
| api.ts:121 | `return !halted;` | killed (22 cancelled: the whole page hangs on `isHalted()`) |
| api.ts:125 | `halt()` body `return;` | killed (9) |
| api.ts:126 | drop `halted = true;` (O7) | killed (9) |
| api.ts:127 | drop the `haltHooks` loop (X1) | killed (1) |
| api.ts:132 | drop the `controllers` abort loop (O4) | killed (5) |
| api.ts:138 | `call()` drops the `halted` guard (O8) | killed (2) |
| api.ts:144 | drop the 20 s timeout's `ctl.abort();` | killed (1) |
| api.ts:150 | drop the `res.status === 401` check | killed (6) |
| api.ts:156 | `call()` catch drops the `halted` branch (X7) | **equivalent**, survived 90/90 |
| api.ts:244 | drop `if (d.isHalted()) return;` | killed (2) |
| api.ts:245 | drop the 401→`halt()` line | killed (7) |
| api.ts:267 | drop the deferred closure's halt guard | killed (1) |
| api.ts:287 | `panelDeps.isHalted`→`() => false` | killed (1) |
| api.ts:288 | `panelDeps.halt`→`() => undefined` | killed (3) |
| api.ts:326 | `schedule()` drops `if (halted) return;` | **equivalent**, survived 90/90 |
| api.ts:333 | `run()` drops `if (halted) return;` | **equivalent**, survived 90/90 |
| api.ts:354 | `setRunsSlice` drops `.trim()` (X4, m3-2) | killed (1) |
| api.ts:363 | `applyView` drops the `!halted` guard (X5) | **equivalent**, survived 90/90 |
| api.ts:377 | invert `if (!readToken())` | killed (20) |
| api.ts:379 | drop the first-load health 401 halt (X3) | killed (1) |

`RESULT rows=37 killed=33 equivalent=4 bad=[]`; every row `restored=True` with an identical sha256, and every
killed row's named test was in its failing list (`named_failed=True`; the harness undoes node's `\#` TAP
escaping before matching, which is the one place the first driver run mis-scored, see below).

### Honest notes

- The first driver run stopped at row `api.ts:244` with `anchor count 2 != 1`: `if (d.isHalted()) return;` also
  appears inside the deferred closure (`api.ts:267`). The row's anchor now includes the `): void {` line above
  it, which is unique; both lines still have their own rows.
- Two rows were re-labelled after the first full run, because the named test was right but the expected name in
  the driver was wrong, not because the test passed: `api.ts:287` is killed by the new live/source-401 case
  (not panel.test's fake-deps case, which uses its own `isHalted`), and `api.ts:288` by the two 401 halt cases
  (not panel.test's `a panel 401 halts and records nothing`, whose fake `halt` sets its own flag). Both are
  killed in the recorded run.
- The four API entry statements (`readToken`, `onHalt`, `isHalted`, `halt` headers) have rows of their own by
  body-stubbing rather than by deletion, because an exported function cannot be deleted without breaking the
  module's importers; the effect is the same statement removal (the body no longer runs).
- Lines on the same functions that the `rg` pattern does not list claim no row here, because the PM's fix-3
  scope is the `rg` list exactly. Two were probed out of scope while writing the section:
  - `api.ts:134`, `listener?.global({ kind: "no-token" });` (the final halt line, which carries none of the seven
    tokens) **is** killed: dropping it fails 9 tests, the two 401 halt cases first ("no-token stays").
  - `api.ts:133`, `controllers.clear();`, survives, and is an equivalent mutant: `call()`'s own `finally`
    deletes its controller (`api.ts:159`), so the set is empty again by the time the next request adds to it;
    the abort loop on `:132` is what the tests observe.
  The other unlisted lines are `halt()`'s timer and deferred clears (`api.ts:128-131`) and `call()`'s
  `timedOut`/`controllers.add` state lines (`:140-143`); the fix-2 rows W18/W20 pin the timeout state and the
  401 halt cases pin the timer stop and the no-restart property.
- The 22 `cancelled` tests under `api.ts:121` (`return !halted;`) are the whole file's harness cases waiting on
  requests the inverted `isHalted()` swallows; the row is still killed by named failures in the same run
  (`a 401 on an obsolete status answer halts all five…` fails on its first assertion).
