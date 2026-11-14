# R3.1 Task 6 wiring table — one row per Task 6 property, pinned on the production path

Written for the PM design review `docs/evidence/r3-1/design-review-t6-production-wiring.md`, "Required change
(fix 2)" item 4 (option B, close the class), after Task 6 code review 2 (`docs/reviews/r3-1-t6-review-2.md`,
finding B2 plus minors m-new-1 and m-new-2). The PM copies this file to `docs/evidence/r3-1/t6-wiring-table.md`.

Every row is a Task 6 property that the plan section "Task 6 — Five-source requests and race-safe filter
state" (`docs/plans/2026-11-04-anjir-r3-1.md`), spec requirements R8/R9/R15
(`docs/specs/2026-11-04-anjir-r3-1-design.md`), or the fix-2 dispositions names. Each row states where the
property is required, the harness test that drives the shipped `ui/src/api.ts` / `ui/src/live.ts` (through
`ui/test/api-harness.ts`; no hand-built copy of the finishing path, no stub of the module under test), one
production-wiring mutation of `ui/src/api.ts`, `ui/src/live.ts`, `ui/src/scheduler.ts` or `ui/src/view-state.ts`,
and whether that mutation is killed. **Every row is killed.**

Harness: `ui/test/api-harness.ts` (fix 1, extended in fix 2). It stubs only the browser globals
(`globalThis.location`, `history.replaceState`, `fetch`) and the clock (node:test fake `setTimeout`/`Date`),
records `init.signal.aborted` per fetch, and gives each case a fresh module instance through a `?query`
dynamic import (`boot(null)` uses the plain module that `live.ts`'s production dependencies reach).
Driver: `python3 -u $TMPDIR/f2/driver.py`, whose every row is one exact-string edit (anchor count asserted
= 1), run as `node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under
`subprocess.run(..., timeout=600)`, then restored from the saved bytes with a sha256 identity assertion
(`docs/process.md` §2.22 #199: a 600 s timeout counts as killed). Log: `$TMPDIR/f2/driving.log`.
Baseline and final unmutated run: `# tests 84 # pass 84 # fail 0` (exit 0).

| # | Property | Required by (file and section) | Harness test that drives the shipped code | Production-wiring mutation (one exact edit) | Killed |
| --- | --- | --- | --- | --- | --- |
| 1 | status request: POST, default body `{dead_older_than_days:7}`, never `all_sessions` | plan Task 6 contract "Status/inbox POST default 7, show-all `{}`, never all_sessions"; spec R8 body table | filters.test.ts "the first load sends exactly the five R8 requests, with methods, bodies and the bearer token"; "status and inbox are POST with the 7-day default; show-all sends an empty body" | `api.ts` status body `DEFAULT_DEAD_DAYS`→`30` (W1) | yes |
| 2 | status show-all sends `{}` (key omitted) | spec R8 "respective show-all toggle omits that key" | filters.test.ts "a slow default-filter answer cannot overwrite the show-all selection or its counts" | `api.ts` status body `v.dead ? {}`→`{ dead_older_than_days: DEFAULT_DEAD_DAYS }` (W2) | yes |
| 3 | the page never sends `all_sessions` | plan Task 6 contract; spec R8 | filters.test.ts "the first load sends exactly the five R8 requests…" (asserts no body carries the key for every request) | `api.ts` status body gains `all_sessions: true` (W3) | yes |
| 4 | status method is POST | plan Task 6 contract "Status/inbox POST"; spec R8 | same "the first load sends exactly the five R8 requests…" | `api.ts` `panelRequest("status")` `method: "POST"`→`"GET"` (W4) | yes |
| 5 | inbox request: POST, default body `{older_than_days:7}` | plan Task 6 contract; spec R8 | "the first load sends exactly the five R8 requests…" | `api.ts` inbox body `DEFAULT_OLD_DAYS`→`0` (W5) | yes |
| 6 | inbox show-all sends `{}` | spec R8 | "the first load sends exactly the five R8 requests…" | `api.ts` inbox body `v.old ? {}`→`{ older_than_days: DEFAULT_OLD_DAYS }` (W6) | yes |
| 7 | inbox method is POST | plan Task 6 contract; spec R8 | "the first load sends exactly the five R8 requests…" | `api.ts` `panelRequest("inbox")` `method: "POST"`→`"GET"` (W7) | yes |
| 8 | runs is limit 50 with the exact slice | plan Task 6 contract "Runs limit50/exact nonempty slice"; spec R8 | "the first load sends exactly the five R8 requests…" | `api.ts` runs body drops the `slice` branch (W8) | yes |
| 9 | projectRuns is limit 200 and never takes the slice | plan Task 6 contract "projectRuns limit200/no slice"; spec R8 | "the first load sends exactly the five R8 requests…"; "a slow old-slice answer cannot overwrite the new slice's runs; projectRuns is never re-read" | `api.ts` projectRuns body gains the `v.slice` branch (W9) | yes |
| 10 | projectRuns limit is exactly 200 | plan Task 6 contract; spec R8 table | "the first load sends exactly the five R8 requests…" | `api.ts` projectRuns body `limit: 200`→`50` (W10) | yes |
| 11 | competence is a GET with no body | spec R8 table (competence `GET /v1/competence`) | "the first load sends exactly the five R8 requests…" | `api.ts` `panelRequest("competence")` gains `init: { method: "POST" }` (W11) | yes |
| 12 | the bearer token rides on every request header | spec R8 (token into memory only), R15 | "the first load sends exactly the five R8 requests…" (asserts `Bearer tok` per call) | `api.ts` `call()` `headers.set("Authorization", …)`→`set("X-Ignored","1")` (W12) | yes |
| 13 | per-source 2 s start spacing | plan Task 6 contract "Preserve per-source 2s spacing"; spec R8 | filters.test.ts "the 2 s per-source spacing holds on the page's own timer" | `scheduler.ts` `MIN_SPACING_MS` `2000`→`0` (W13) | yes |
| 14 | one in-flight request per source | plan Task 6 contract "one in-flight request"; spec R8 | scheduler.test.ts "no start while that panel has a request in flight" (unit) + filters.test.ts "the first load sends exactly the five R8 requests…" (a mark during flight starts nothing) | `scheduler.ts` `eligible()` drops `!st.inflight` (W14) | yes |
| 15 | 30 s status refresh interval | plan Task 6 contract "30s status"; spec R8/D6 | filters.test.ts "status alone is re-read at its 30 s refresh, not before" | `api.ts` `STATUS_REFRESH_MS` `30000`→`5000` (W15) | yes |
| 16 | the refresh moves the status window 30 s on | plan Task 6 contract; spec R8 (`statusRefreshAt`) | "status alone is re-read at its 30 s refresh, not before" (asserts the second and third refresh) | `api.ts` `statusRefreshAt` returns `now + 1_000` (W16) | yes |
| 17 | the refresh dirties status alone, not all five | spec R8 "30 s status refresh"; plan Review Focus RF2 | "status alone is re-read at its 30 s refresh, not before" (asserts no other source is re-read) | `api.ts` `run()` `markDirty("status")`→`markAllDirty()` (W17) | yes |
| 18 | timeout retry floor: no retry sooner than 20 s after the start | plan Task 6 contract "timeout/backoff floors"; spec R8; review 1 m1 | filters.test.ts "a current timeout holds the slot and retries no sooner than 20 s after the start" (steps the clock 1 s at a time from 21 s to 39 s) | `api.ts` `timeoutWaitMs`→`return 0;` (W18) | yes |
| 19 | the timeout outcome is deferred, not reported at once | plan Task 6 contract "timeout/backoff floors"; plan finding 9 | "a current timeout holds the slot and retries no sooner than 20 s after the start" | `api.ts` timeout branch `d.defer(() => {`→`(() => {` (W19) | yes |
| 20 | the 20 s request timeout aborts the request | spec R8 (`TIMEOUT_MS`), R9 timeout copy | "a current timeout holds the slot and retries no sooner than 20 s after the start" | `api.ts` request `setTimeout` no longer sets `timedOut`/aborts (W20) | yes |
| 21 | the disconnected banner carries the live `retryInS` backoff step | plan Task 6 contract "backoff floors"; spec R9 "compact banner uses live retryInS" | filters.test.ts "successive failures report the growing 1, 2, 4 s backoff and a success resets it" | `api.ts` network branch `retryInS: nextDelay(d.attempts(panel) - 1)`→`1` (W21) | yes |
| 22 | a successful answer from any source clears the banner | spec R9 (successful read restores the banner) | "successive failures report the growing 1, 2, 4 s backoff and a success resets it" | `api.ts` success branch drops `d.setGlobal({ kind: "ok" })` (W22) | yes |
| 23 | each request captures a generation and a view change dates its sources | plan Task 6 contract "Each request captures source generation/filter/slice"; spec R8; plan Review Focus RF2 | filters.test.ts "a slow default-filter answer cannot overwrite the show-all selection or its counts"; "a slow old-slice answer cannot overwrite the new slice's runs; projectRuns is never re-read" | `api.ts` `applyView` drops `for (const p of touched) generations.bump(p);` (W23) | yes |
| 24 | `fetchPanel` captures the generation at start, before the answer | plan Task 6 contract; spec R8 ("request generations capture filter/slice state") | same two race cases | `api.ts` `fetchPanel` moves the capture below `await request(panel)` (W24) | yes |
| 25 | an obsolete answer changes no data, counts, error or completed-read time | plan Task 6 contract "obsolete answers change neither data nor counts nor completed-read time"; spec R8; plan finding 9 | "a slow default-filter answer cannot overwrite the show-all selection or its counts" | `api.ts` obsolete branch also sets `completedAt: d.now()` (W25) | yes |
| 26 | an obsolete answer always releases its slot | plan Task 6 contract "always release slot and schedule latest dirty read"; spec R8 "a discarded request must still release its in-flight slot" | "a slow default-filter answer cannot overwrite the show-all selection or its counts" (asserts the newest read starts) | `api.ts` obsolete branch drops `d.release(panel)` (W26) | yes |
| 27 | an obsolete answer advances no backoff it did not earn | plan finding 9 via the Task 6 brief; spec R8 | filters.test.ts "an obsolete answer never resets an attempt count or a backoff it did not earn" | `api.ts` obsolete branch `d.release(panel)`→`d.done(panel, false)` (W27) | yes |
| 28 | a toggle dirties only its own source | plan Task 6 contract "Toggle changes mark only their source dirty"; spec R8 | "a slow old-slice answer cannot overwrite the new slice's runs; projectRuns is never re-read" (asserts the untouched sources are never re-requested) | `api.ts` `applyView` `markDirty(p)`→`markAllDirty()` (W28) | yes |
| 29 | a slice change dates runs only, never projectRuns | plan Task 6 contract; spec R8 table (projectRuns "no slice") | filters.test.ts "each control dates only its own source; projectRuns is never dated by a filter or slice" | `view-state.ts` `touchedSources` also pushes `"projectRuns"` on a slice change (W29) | yes |
| 30 | `dead=1`/`old=1` mean show all; any other value filters | spec R15 URL keys; spec R8 | filters.test.ts "dead=1 and old=1 mean show all; each filter is independent" | `view-state.ts` `isAll` `v === "1"`→`v !== null` (W30) | yes |
| 31 | 401 is checked before the obsolete case, so an obsolete 401 still halts | plan Task 6 contract "Unauthorized even from obsolete calls halts all five"; spec R9 | filters.test.ts "a 401 halts even when the answer is obsolete"; "a 401 on an obsolete status answer halts all five…" | `api.ts` `finishRequest` moves the obsolete branch above the 401 check (W31) | yes |
| 32 | an answer arriving after a halt records nothing | plan Task 6 contract; spec R9 "No-token/401 halts all further requests" | panel.test.ts "a halt stops all five sources: a 401 on one leaves every other answer unrecorded" | `api.ts` `finishRequest` drops `if (d.isHalted()) return;` (W32) | yes |
| 33 | a 401 answer is `unauthorized` and halts, not a local HTTP error | spec R9; plan Task 6 contract | filters.test.ts "a 401 on an obsolete status answer halts all five: the others abort, no-token stays, nothing restarts" | `api.ts` `call()` maps `res.status === 401` to `{ kind: "error" }` (W33) | yes |
| 34 | no token halts on the first load and reads nothing | spec R9 "No-token/401 halts all further requests"; R15 | filters.test.ts "no token in the fragment: the page halts on the first load and never reads a source" | `api.ts` `start()` starts all five instead of halting when `readToken()` is false (W34) | yes |
| 35 | the 401/halt aborts every in-flight request (`init.signal.aborted`) | review 2 B2 step 3, m-new-1; plan Task 6 contract; spec R9 | filters.test.ts "a 401 on an obsolete status answer halts all five…"; "a 401 on a current projectRuns answer halts all five the same way"; live.test.ts "live.ts's production deps: a reconnect reads health, then a health 401 halts the page and aborts all five" | `api.ts` `halt()` drops the `controllers` abort loop (O4) | yes |
| 36 | halt sets `halted`, so nothing restarts with the rejected token | review 2 B2; plan Task 6 contract; spec R9 | filters.test.ts "a 401 on an obsolete status answer halts all five…" (asserts the last global is `no-token` after `tick(120_000)` and `h.calls.length` never grows) | `api.ts` `halt()` drops `halted = true;` (O7) | yes |
| 37 | the halted module refuses a fresh `call()` with no fetch | review 2 m-new-1 | filters.test.ts both 401 cases assert `api.call("/v1/health")` returns `unauthorized` and `h.calls.length` is unchanged | `api.ts` `call()` drops the `halted` guard (O8) | yes |
| 38 | an obsolete timeout closure keeps the earned attempt count | review 2 m-new-2; plan finding 9; spec R8 | filters.test.ts "an obsolete timeout closure keeps an earned attempt: the next failure reports 2 s, not 1"; "an obsolete answer on the shipped page keeps the attempt count it did not spend" | `api.ts` deferred obsolete branch `d.release(panel)`→`d.done(panel, true)` (O2) | yes |
| 39 | fragment cleanup keeps `location.search` | plan Task 6 contract "Fragment cleanup retains search"; spec R15; AC15 | filters.test.ts "the first load sends exactly the five R8 requests…" (asserts `/ui?slice=r3-1` after `start()`) | `api.ts` `readToken` `cleanUrl(location.search)`→`location.search` (W35) | yes |
| 40 | the fragment is dropped (no token in any written URL) | spec R15; AC15 | "the first load sends exactly the five R8 requests…"; "the token rides only in memory and on the request header, never in the URL or storage" | `api.ts` `readToken` writes no URL at all (W36) | yes |
| 41 | `cleanUrl` is `/ui` plus the search | spec R15 | "the first load sends exactly the five R8 requests…" | `view-state.ts` `cleanUrl` returns `"/ui"` (W37) | yes |
| 42 | a view change writes one token-free URL by history replacement | plan Task 6 contract; spec R15 | "a slow default-filter answer cannot overwrite the show-all selection or its counts" (asserts the new `/ui?dead=1&old=1&slice=r3-1`) | `api.ts` `applyView` drops the `history.replaceState` call (W38) | yes |
| 43 | every successful stream (re)connection dirties all five sources | plan Task 6 contract "reconnect/event all-dirty"; spec R8 | filters.test.ts "live.ts's production wiring: health, connect, event, reconnect and a stream 401 dirties and halts the page" | `live.ts` drops the connect `d.markAllDirty()` (W39) | yes |
| 44 | an event dirties all five sources and renders nothing itself | plan Task 6 contract; spec R8 "events as refresh signal only" | same live case (asserts the event's own five re-reads and that the page state is still only the five reads) | `live.ts` drops the `if (evs.length > 0) d.markAllDirty();` (W40) | yes |
| 45 | a 401 on the stream halts the page through `live.ts`'s production dep | plan Task 6 contract; spec R9 | same live case (asserts `no-token`, all five aborted, no restart) | `live.ts` drops `d.halt()` on the stream 401 (W41) | yes |
| 46 | a reconnect reads health before dirtying | spec R8 (reconnect path), live finding 1/5 | filters.test.ts live case (asserts the reconnect's health read); live.test.ts "live.ts's production deps: a reconnect reads health, then a health 401 halts the page and aborts all five" | `live.ts` `if (!first)`→`if (false)` around the reconnect health read (W42) | yes |
| 47 | `PANELS` has all five sources | plan Task 6 contract "Extend Panels/Panel/PANELS to status,inbox,runs,projectRuns,competence"; spec R8 | filters.test.ts "five panels start empty: no data, no error, not loading, no completed read"; "the first load sends exactly the five R8 requests…" | `scheduler.ts` `PANELS` drops `"projectRuns"` (W43) | yes |
| 48 | `emptyPanels()` carries all five panels | plan Task 6 contract; spec R8 | "five panels start empty: no data, no error, not loading, no completed read" | `api.ts` `emptyPanels()` drops `projectRuns` (W44) | yes |
| 49 | a started read publishes `loading: true` | plan Task 6 contract "PanelState gains explicit loading…"; spec R9 | "a slow default-filter answer cannot overwrite the show-all selection or its counts" (asserts `loading: true` while the answer is outstanding) | `api.ts` `fetchPanel` drops `setPanel(panel, { loading: true })` (W45) | yes |
| 50 | a timeout keeps `loading: true` while the retry floor waits | plan Task 6 contract; spec R9 ("loading") | filters.test.ts "a toggled source whose timeout is waiting starts its latest read at once, attempts unchanged" | `api.ts` timeout patch `loading: true`→`false` (W46) | yes |
| 51 | an HTTP error ends loading and stays local | plan Task 6 contract "HTTP error never creates network banner"; spec R9 | filters.test.ts "a local HTTP error stays in its region and never becomes the disconnected banner" | `api.ts` HTTP patch `loading: false`→`true` (W47) | yes |
| 52 | an HTTP error never becomes the disconnected banner | plan Task 6 contract; spec R9 "HTTP errors stay local" | "a local HTTP error stays in its region and never becomes the disconnected banner" | `api.ts` HTTP branch adds `d.setGlobal({ kind: "disconnected", … })` (W48) | yes |
| 53 | a network failure keeps the last data and the completed-read time | plan Task 6 contract "retain data on failures"; spec R9 "Network disconnection retains data" | filters.test.ts "a network failure keeps the last good data and the completed-read time (R9)" | `api.ts` network branch patches the panel to `data: null, completedAt: null` (W49) | yes |
| 54 | a successful answer stamps `completedAt` from the clock | plan Task 6 contract "completed-read" metadata; spec R9 | "a slow default-filter answer cannot overwrite the show-all selection or its counts" (`completedAt: 1_002_000`) | `api.ts` success patch drops `completedAt: d.now()` (W50) | yes |
| 55 | health is read first, before the five sources | plan Task 6 contract (first load order); spec R8 data path | "the first load sends exactly the five R8 requests, with methods, bodies and the bearer token" (asserts the exact call order) | `api.ts` `start()` calls `/v1/status` instead of `/v1/health` (W51) | yes |

`RESULT rows=55 killed=55 bad=[]`; baseline and final unmutated run `# tests 84 # pass 84 # fail 0`.
Every row's restore assertion held (`restored=True`, sha256 identical to the saved bytes) and the named
test was in that row's failing list.

## Rows 35–38 in review 2's terms

- **B2** (review 2's blocking finding) is rows 31, 34, 35, 36 and 37 together: a 401 halts even from an
  obsolete answer, a tokenless load halts, the halt aborts every in-flight signal, the halted flag stops the
  rejected token from being reused, and the halted module refuses a fresh `call()`. Rows 35–37 are the
  report's O4, O7 and O8.
- **m-new-1** is row 37 (O8) plus row 35 (O4, which the B2 abort assertion also kills).
- **m-new-2** is row 38 (O2).

## Notes on what the harness cases add

- The two 401 halt cases (`a 401 on an obsolete status answer…`, `a 401 on a current projectRuns answer…`)
  follow review 2's B2 steps 1–6 exactly: boot with all five in flight, make status obsolete with an age
  toggle (or leave `projectRuns` current), answer with 401, assert the other four `init.signal.aborted`,
  assert the last global is `{kind:"no-token"}` and stays so after `tick(120_000)`, assert `h.calls.length`
  does not grow, and assert the published panels change no `data`/`error`/`completedAt`.
- The m-new-2 case brings the source to attempt 1 with a real network failure before the timing-out request,
  then asserts the post-closure failure reports `retryInS: 2` (not 1) and that the scheduler waits that
  2 s step.
- `ui/test/live.test.ts` holds one production-wiring case because a halt is permanent for a module instance
  and node runs each test file in its own process; it is the only case in that file that uses the plain
  `api.ts` instance (the one `live.ts`'s dependencies bind).

## Halt/token/abort lines

Appended for the PM design review 2 (`docs/evidence/r3-1/design-review-2-t6-halt-wiring.md`), "Required change
(fix 3, tests only)" item 6, after Task 6 code review 3 (`docs/reviews/r3-1-t6-review-3.md`, finding B3 plus
minors m3-1 to m3-3). Where the sections above enumerate Task 6 *properties*, this section enumerates *code
lines*: review 3 found that the property list kept missing production lines, so the scope here is the `rg` list
the design review fixes, not a property list.

List built with

```
$ rg -n 'halt|haltHooks|onHalt|isHalted|abort\(|unauthorized|readToken' ui/src/api.ts ui/src/live.ts
```

which reports 43 lines: 31 in `api.ts` and 12 in `live.ts`. Eight of them are skipped — they are an import, a
type declaration, a type member or a comment, and carry no statement a mutation could remove:

| Skipped line | Text | Why skipped |
| --- | --- | --- |
| `live.ts:6` | `import { call, getToken, halt, markAllDirty, onHalt, setGlobal, ... } from "./api.ts";` | an import; nothing in the halt path runs here |
| `live.ts:10` | `export type StreamAnswer = "ok" \| "halt" \| "retry";` | a type declaration |
| `live.ts:57` | `halt: () => void;` | a `LiveDeps` type member; the value it types is `live.ts:208` |
| `api.ts:21` | `\| { kind: "unauthorized" }` | a `Call` union type member |
| `api.ts:104` | `// Hooks for live.ts: it reuses this module's scheduler and halt path.` | a comment |
| `api.ts:218` | `isHalted: () => boolean;` | a `PanelDeps` type member |
| `api.ts:219` | `halt: () => void;` | a `PanelDeps` type member |
| `api.ts:239` | `// (plan review 1 finding 9). An obsolete 401 still halts. ...` | a comment (the `finishRequest` doc block) |

That leaves 35 statement lines of the `rg` list. Two more rows are added because the design review's items 3 and
4 name them as report mutants that must be killed and `rg` never lists them (its pattern does not match
`readToken`'s body or `setRunsSlice`): `api.ts:85` (`h.length > prefix.length`, review 3's X6) and `api.ts:354`
(the `slice.trim()`, review 3's X4). **37 rows, one per line.** The `killed` column names the test that fails;
every named test was in that row's failing list (`named_failed=True`) unless the row is recorded equivalent.

Method: the driver `python3 -u $TMPDIR/f3/driver.py` (log `$TMPDIR/f3/driving.log`, results
`$TMPDIR/f3/results.json`) applies one exact-string edit per row (anchor count asserted = 1), runs
`node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under `subprocess.run(..., timeout=600)`
(`docs/process.md` §2.22 #199: a timeout counts as killed), then restores the saved bytes and asserts the
sha256 matches. Baseline and final unmutated run: `# tests 90 # pass 90 # fail 0`.

| file:line | Statement | Mutation | Killing harness test | Killed |
| --- | --- | --- | --- | --- |
| `live.ts:20` | `return status === 200 ? "ok" : status === 401 ? "halt" : "retry";` | 401 branch `"halt"`→`"retry"` | live.test.ts "stream status: 200 connects, 401 halts, 503 and others retry"; filters.test.ts "live.ts's production wiring: health, connect, event, reconnect and a stream 401 dirties and halts the page" | yes |
| `live.ts:75` | `if (h.kind === "unauthorized") return d.halt();` (the unknown-cursor health loop) | delete the statement | halt-health.test.ts "a 401 on the health read that starts an unknown-cursor stream halts the page before it opens"; live.test.ts "a 401 on the health read of a first load with an unknown cursor halts before opening" | yes |
| `live.ts:92` | `if (answer === "halt") {` | invert the condition (`!==`) | filters.test.ts "live.ts's production wiring: …"; live.test.ts "a 401 on the stream halts without a banner" and 8 more | yes |
| `live.ts:94` | `d.halt();` (on a stream 401) | delete the statement | filters.test.ts "live.ts's production wiring: …"; live.test.ts "a 401 on the stream halts without a banner" | yes |
| `live.ts:103` | `if (h.kind === "unauthorized") return d.halt();` (the reconnect health read) | delete the statement | live.test.ts "live.ts's production deps: a reconnect reads health, then a health 401 halts the page and aborts all five"; "a 401 on the health read of a reconnect halts" | yes |
| `live.ts:146` | `ctl?.abort();` (in `stopLive`) | delete the statement | halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" (this is review 3's X8) | yes |
| `live.ts:186` | `c.abort();` (in a stream's `close()`) | delete the statement | filters.test.ts "live.ts's production wiring: …" | yes |
| `live.ts:197` | `onHalt(stopLive);` | delete the statement | halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" (review 3's X2) | yes |
| `live.ts:208` | `halt,` (the `halt` dependency `startLive` passes to `runLive`) | `halt: () => undefined,` | filters.test.ts "live.ts's production wiring: …"; halt-health.test.ts "a 401 on the health read that starts an unknown-cursor stream …"; live.test.ts "live.ts's production deps: …" | yes |
| `api.ts:67` | `let halted = false;` | initial value `true` | filters.test.ts "the first load sends exactly the five R8 requests, …" and 19 more | yes |
| `api.ts:82` | `export function readToken(): boolean {` | make the function body `return false;` (no token is ever read) | filters.test.ts "the first load sends exactly the five R8 requests, …" and 20 more | yes |
| `api.ts:85` | `if (h.startsWith(prefix) && h.length > prefix.length) {` | drop the `h.length > prefix.length` test | halt-wiring.test.ts "an empty #token= counts as no token: no request, the no-token line, and the fragment dropped" (review 3's X6, m3-1) | yes |
| `api.ts:105` | `const haltHooks: Array<() => void> = [];` | delete the declaration line | filters.test.ts "a 401 on an obsolete status answer halts all five: …" and 10 more (the file does not compile) | yes |
| `api.ts:106` | `export function onHalt(fn: () => void): void {` | make the function body `return;` | halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" | yes |
| `api.ts:107` | `haltHooks.push(fn);` | delete the statement | halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" | yes |
| `api.ts:111` | `if (!halted) listener?.global(g);` | drop the `!halted` guard | halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" (its `setGlobal` after the halt must publish nothing) | yes |
| `api.ts:120` | `export function isHalted(): boolean {` | make the function body `return false;` | filters.test.ts "a 401 on an obsolete status answer halts all five: …" and 8 more | yes |
| `api.ts:121` | `return halted;` | `return !halted;` | filters.test.ts "a 401 on an obsolete status answer halts all five: …" (its first `isHalted()` assertion) and 8 more | yes |
| `api.ts:125` | `export function halt(): void {` | make the function body `return;` | filters.test.ts "a 401 on an obsolete status answer halts all five: …" and 8 more | yes |
| `api.ts:126` | `halted = true;` | delete the statement (review 2's O7) | filters.test.ts "a 401 on an obsolete status answer halts all five: …"; "no token in the fragment: …"; halt-wiring.test.ts both 401 cases; live cases | yes |
| `api.ts:127` | `for (const fn of haltHooks) fn();` | delete the statement (review 3's X1) | halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" | yes |
| `api.ts:132` | `for (const c of controllers) c.abort();` | delete the statement (review 2's O4) | filters.test.ts both 401 halt cases; live.test.ts "live.ts's production deps: …"; halt-health.test.ts and halt-wiring.test.ts | yes |
| `api.ts:138` | `if (token === null \|\| halted) return { kind: "unauthorized" };` | drop the `halted` test (review 2's O8) | filters.test.ts both 401 halt cases (`api.call("/v1/health")` after the halt) | yes |
| `api.ts:144` | `ctl.abort();` (in the 20 s timeout) | delete the statement | filters.test.ts "a current timeout holds the slot and retries no sooner than 20 s after the start" (its `started.aborted` assertion) | yes |
| `api.ts:150` | `if (res.status === 401) return { kind: "unauthorized" };` | delete the statement | filters.test.ts both 401 halt cases, the live case, halt-wiring.test.ts and halt-health.test.ts | yes |
| `api.ts:156` | `return timedOut ? { kind: "timeout" } : halted ? { kind: "unauthorized" } : { kind: "disconnected" };` | drop the `halted` branch (review 3's X7) | none | `equivalent:` `finishRequest` returns on `isHalted()` first (`api.ts:244`) and the deferred closure checks again (`api.ts:267`), so an aborted call after a halt is never read as a panel outcome (review 3's reason) |
| `api.ts:244` | `if (d.isHalted()) return;` | delete the statement | panel.test.ts "a halt stops all five sources: a 401 on one leaves every other answer unrecorded"; halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" | yes |
| `api.ts:245` | `if (r.kind === "unauthorized") return d.halt();` | delete the statement | filters.test.ts "a 401 halts even when the answer is obsolete", both 401 halt cases, the live case; panel.test.ts "a panel 401 halts and records nothing", "a halt stops all five sources: …" | yes |
| `api.ts:267` | `if (d.isHalted()) return;` (in the deferred timeout closure) | delete the statement | panel.test.ts "a deferred timeout closure that fires after a halt records nothing" (new in fix 3) | yes |
| `api.ts:287` | `isHalted: () => halted,` | `isHalted: () => false,` | halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" | yes |
| `api.ts:288` | `halt: () => halt(),` | `halt: () => undefined,` | filters.test.ts both 401 halt cases; halt-wiring.test.ts "a 401 on a source while the stream is open …" | yes |
| `api.ts:326` | `if (halted) return;` (in `schedule()`) | delete the statement | none | `equivalent:` `run()` returns at once when halted, so a timer armed after a halt does nothing (review 2's O9, the fix-2 row withdrawn for the same reason) |
| `api.ts:333` | `if (halted) return;` (in `run()`) | delete the statement | none | `equivalent:` `halt()` clears the page timer and `schedule()` refuses to arm one while halted, so `run()` cannot be reached after a halt on the page's own path (the `:326` guard covers this one) |
| `api.ts:354` | `return applyView({ ...view, slice: slice.trim() });` | drop the `.trim()` (review 3's X4, m3-2) | filters.test.ts "a slow old-slice answer cannot overwrite the new slice's runs; projectRuns is never re-read" (its `setRunsSlice("  ")` and `setRunsSlice(" r3-2 ")` assertions) | yes |
| `api.ts:363` | `if (!halted) history.replaceState(null, "", cleanUrl(writeView(view)));` | drop the `!halted` guard (review 3's X5) | none | `equivalent:` the URL a halted page would write is token-free, so the only cost is a redundant token-free history replacement (review 3's reason) |
| `api.ts:377` | `if (!readToken()) return halt();` | invert the condition | filters.test.ts "the first load sends exactly the five R8 requests, …" and 19 more | yes |
| `api.ts:379` | `if (h.kind === "unauthorized") return halt();` (after the first-load health read) | delete the statement (review 3's X3) | halt-wiring.test.ts "a 401 on the first-load health read halts before any source starts" | yes |

`RESULT rows=37 killed=33 equivalent=4 bad=[]`, baseline and final unmutated run
`# tests 90 # pass 90 # fail 0`, `restored=True` and the sha256 identity asserted on every row. Review 3's
mutants X1, X2, X3, X4, X6 and X8 are the rows `api.ts:127`, `live.ts:197`, `api.ts:379`, `api.ts:354`,
`api.ts:85` and `live.ts:146`, all killed; X5 and X7 are the equivalent rows `api.ts:363` and `api.ts:156`.

### What fix 3 added so the rows above are killed

- `ui/test/halt-wiring.test.ts` (new file, three cases): "a 401 on a source while the stream is open closes the
  stream and never reopens it" (review 3's B3 step 1, on the plain `api.ts` instance this file starts un-halted:
  the halt runs the `onHalt` hooks, the open stream's own fetch signal is aborted, the stream does not reopen
  after `drop()` and `tick(120_000)`, and no `setGlobal` banner lands on a halted page); "a 401 on the
  first-load health read halts before any source starts" (B3 step 2, through the harness `boot`'s new
  `healthStatus` option: `isHalted()`, globals `[{kind:"no-token"}]`, calls `["/v1/health"]` after
  `tick(120_000)`, no published panel); and "an empty #token= counts as no token …" (m3-1).
- `ui/test/halt-health.test.ts` (new file, one case): the `live.ts:75` row — a first load whose health read
  fails with a 500 leaves no cursor, so the live loop reads health before opening, and a 401 there halts the
  page and aborts the five sources. It needs the plain `api.ts` instance un-halted at file start, so it lives in
  its own file.
- `ui/test/panel.test.ts`: "a deferred timeout closure that fires after a halt records nothing" (the
  `api.ts:267` row).
- `ui/test/filters.test.ts`: the live case's event now carries a `leak` marker, and the case asserts every
  panel's `data` equals its own answer and that no published snapshot contains the marker (m3-3, row 44); it
  also asserts the closed stream's own fetch signal is aborted (the `live.ts:186` row); the timeout-floor case
  asserts `started.aborted` (the `api.ts:144` row); and the slice race case adds the `setRunsSlice("  ")` /
  `setRunsSlice(" r3-2 ")` assertions (m3-2, the `api.ts:354` row).
- `ui/test/api-harness.ts`: `boot` takes a `healthStatus` option that answers the first health read with that
  status (default 200, as before).

### Corrections to rows 32 and 44 (review 3 m3-3)

This file is append-only in fix 3, so the two wording corrections the design review's item 5 asks for are
recorded here rather than edited into the fix-2 table above.

- **Row 32** ("an answer arriving after a halt records nothing", mutation `api.ts` `finishRequest` drops
  `if (d.isHalted()) return;`). Its named test, panel.test.ts "a halt stops all five sources: a 401 on one leaves
  every other answer unrecorded", is a **unit test** with fake `PanelDeps`; it drives the shipped
  `finishRequest`, not the shipped page. So the row's claim "every row drives the shipped code" does not hold for
  it. The mutant is nevertheless near-equivalent in production, and review 3 says so: the deferred closure has
  its own `isHalted` guard, and an aborted call after a halt returns `unauthorized` → `halt()` again. Fix 3 also
  adds a harness kill for the same line: the new row `api.ts:244` in the section above is killed by
  halt-wiring.test.ts "a 401 on a source while the stream is open closes the stream and never reopens it" as
  well as by the unit test. Row 32 therefore stays killed, by a unit test plus a harness case.
- **Row 44** ("an event dirties all five sources and renders nothing itself"). The case used to assert only that
  `Object.keys(h.state())` is the five panel names, which would not notice event data written into a panel's
  `data`. Fix 3 strengthens it: the event frame now carries `data: {"leak":"event"}`, and the case asserts, after
  all five answers land, that each panel's `data` is exactly its own `{third: p}` answer and that no published
  panel snapshot contains the marker. `live.ts` has no access to `setPanel`, so this is not a defect today; the
  assertion now matches the row's wording. W40 (the event `markAllDirty`) stays the row's mutation and stays
  killed.
