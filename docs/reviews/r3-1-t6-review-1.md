blocking: RF2/R8 test gap — the production path that dates a request (applyView bump, fetchPanel capture, own-source dirtying) can be removed or broken with every test green

# R3.1 Task 6 code review 1 (seat code-reviewer, strict; stack typescript, tier high)

Reviewed: `6b8e228..c0547a4` on `r3-1` (single commit c0547a4), against plan Task 6, Global Constraints,
Baseline and gates, RF2, M6; spec R8, R9, R15, AC9, AC15 (filter/URL parts); decisions rows 2026-11-04 (spec
m1-m12, plan 1-12, particularly plan finding 9 and spec m10); `docs/evidence/r3-1/t6-developer-brief.md`,
`t6-mutations.md`, `plan-ambiguities.md` "Task 6", `t6-containment.md`; `docs/process.md` §2.3, §2.6, §2.17.

## Commands run (own clone, branch at c0547a4)

```
$ pnpm --dir ui install --frozen-lockfile
+ tailwindcss 4.3.4 / + typescript 7.0.2 / + vite 8.3.5 ...
Done in 1.6s using pnpm v10.28.0
(git status --short afterwards: empty, so package.json/lock unchanged)

$ pnpm --dir ui test
1..66
# tests 66  # pass 66  # fail 0  # cancelled 0  # skipped 0

$ (sha256 of every file under anjirlib/ui/static, committed) ; pnpm --dir ui build ; (sha256 again) ; diff
✓ built in 335ms
IDENTICAL   (9 files; same names and hashes as docs/evidence/r3-1/t6-static-sha256.txt;
             git status --short empty after the build: no stale or extra asset)
  index.html f563a0fe…  assets/index-mB5bQr7c.js 79cbaa94…  assets/vendor-O0ULxr_i.js 6b833101…
  assets/index-Bg0eRplh.css 84763203…  + five woff2 faces, unchanged

$ python3 scripts/ui_checks.py --root .
ok   (exit 0)

$ python3 -m unittest discover -s tests -t tests -p test_ui.py
Ran 90 tests in 6.951s
OK
```

### Mutation spot-checks (`python3 -u` driver; one edit per row; original bytes saved, written back and sha256-compared after each row; final unmutated `T` rerun: `# pass 66`, `# fail 0`; `git status --short` empty at the end)

| Row | Edit | Result (failing tests) |
| --- | --- | --- |
| M6 #1 GET status | `panelRequest("status")` `method: "POST"`→`"GET"` | KILLED: "status and inbox are POST with the 7-day default; show-all sends an empty body" |
| M6 #12 all-dirty skips a source | `markAllDirty`: `if (p !== "projectRuns")` | KILLED: live "first connect marks all five sources dirty…", scheduler "burst of 20…", "a panel in backoff…", "a reconnect mark dirties all five sources" |
| M6 #15 no slot release on discard | drop `d.release(panel)` in the obsolete branch | KILLED: "an obsolete timeout advances no backoff…", "an obsolete HTTP error…", "a rapid double toggle…", "an obsolete success…" |
| M6 #18 no 2 s spacing | `MIN_SPACING_MS = 0` | KILLED: "burst of 20…", "D6 spacing still applies…", "nextWakeAt reports spacing…" |
| M6 #22 drop search on fragment removal | `cleanUrl` returns `"/ui"` | KILLED: "fragment cleanup keeps the search and never keeps a token" |
| own R-a | move the obsolete check before the 401 check in `finishRequest` | KILLED: "a 401 halts even when the answer is obsolete" |
| own R-f | failure backoff floor removed (`retryAt = now`) | KILLED: 4 scheduler/panel timing tests |
| own R-b | `applyView`: delete `for (const p of touched) generations.bump(p);` (api.ts:353) | **SURVIVED** (exit 0, 66/66 pass) |
| own R-c | `fetchPanel`: capture `generations.of(panel)` after `await request(panel)` instead of before (api.ts:298) | **SURVIVED** (exit 0, 66/66 pass) |
| own R-e | `applyView`: `markAllDirty()` instead of marking only touched sources (api.ts:355) | **SURVIVED** (exit 0, 66/66 pass) |
| own R-d | `readToken`: `replaceState(null, "", "/ui")` instead of `cleanUrl(location.search)` (api.ts:92) | **SURVIVED** (exit 0, 66/66 pass) |

All five M6 rows I re-ran match the developer's record (killed, named test among the failures).

## Findings

### B1 (blocking): the generation wiring that RF2 depends on is untested. Removing it or capturing late passes T

Evidence: mutations R-b, R-c and R-e above survive the full `pnpm --dir ui test`. Every race test in
`ui/test/filters.test.ts:129-283` and `ui/test/panel.test.ts` drives `finishRequest` with a hand-built
`Generations` and calls `gens.bump(...)` itself. `filters.test.ts:280` even says `h.gens.bump("runs"); // what
setRunsSlice does`. No test runs `setAgeFilters`, `setRunsSlice`, `applyView` (api.ts:339-357) or `fetchPanel`
(api.ts:297-303). So:

- R-b: with no bump in `applyView`, `captured` always equals the current generation. Every obsolete answer
  lands: a slow default-filter status answer overwrites the show-all selection and its hidden counts. That
  breaks R8 ("request generations capture filter/slice state so a slow obsolete response cannot overwrite a
  newer selection or its counts"), AC9 ("delayed response to previous filter/slice discarded") and RF2, and T
  stays green.
- R-c: capturing the generation after the answer arrives has the same effect, and T stays green.
- R-e: R8 says "toggle changes mark only their source dirty". `touchedSources` is tested
  (`filters.test.ts:265-276`), but `applyView` could ignore it and dirty all five sources, and T stays green.

The plan names "`filters.test.ts` generation cases" as RF2's only evidence ("none is advisory-only"). §2.3(b)
requires a mutation set that independently bypasses every changed acceptance property. The developer's M6 set
mutates only the pure helpers and `finishRequest`'s branch. It never mutates the code that starts a request or
applies a view, so the record of "25 rows, none survived" does not cover this property. Here a wrong
implementation passes.

Fix: test the production path end to end in node. One option: in a `filters.test.ts` case, stub `globalThis.location`
(`hash "#token=t"`, `search "?dead=1"`), `globalThis.history.replaceState` (record the URLs), `globalThis.fetch`
(returns per-call deferred promises recording path/body) and fake timers, then import `api.ts`. Call
`initWithView`, `start(listener)`, let status start, call `setAgeFilters({dead:false, old:false})`, resolve the
first (show-all) fetch, then resolve the second. Assert that the listener's status data is the second answer only,
that `completedAt` was not set by the first answer, that exactly one new status request (and no other source's)
started, and that the recorded URL keeps the search and drops the fragment. Do the same for `setRunsSlice` with
`runs`/`projectRuns`. A second option is to move the module state into an injectable class (deps: fetch, history,
location, clock, timers) and test that class the same way. Then add R-b, R-c and R-e (and R-d, see m2) as M6 rows
and record them killed.

### m1 (minor): a current timeout's deferred retry ignores a filter change made during the wait

Evidence: `ui/src/api.ts:260-266`. A request that times out while still current records its error and defers
`done(panel, false)` by `timeoutWaitMs(attempts)` (19 s at attempt 0). If the operator toggles that source's
filter during those 19 s, the deferred closure still calls `done(panel, false)`. That holds the slot until then,
advances `attempt`, sets a backoff, and keeps showing the old filter's timeout error under the new selection.
The latest read starts about 20 s after the toggle. The rule "only a current failure advances backoff" (plan
finding 9) holds at the moment the answer arrives, and the timeout floor is a retained R8 floor, so this is not
a contract breach. But it is the one place where an answer that has become obsolete still changes backoff and
keeps a slot held.

Fix: pass `captured`/`gens` into the deferred closure. If `gens.obsolete(panel, captured)` when it fires, call
`release` + `schedule` instead of `done(false)`, or keep the floor as written and document that choice in the
module header. Add a filters case: current timeout, toggle during the wait, deferred fires, attempts unchanged.

### m2 (minor): fragment removal at its real call site is not pinned

Evidence: mutation R-d survives. `readToken` (api.ts:92) could drop `location.search` and T stays green, because
only the helper `cleanUrl` is tested (`filters.test.ts:55-58`, M6 row 22). AC15's browser case (Task 12) will
cover this eventually, but the plan lists "drop search on fragment removal" among Task 6's T-detectable mutations.

Fix: covered by the B1 harness. Assert the `replaceState` URL after `start()` with `?dead=1&slice=r3-1#token=t`.

### m3 (minor): the live test checks a fresh Scheduler, not the wiring to the page's scheduler

Evidence: `ui/test/live.test.ts:83-88`. The `markAllDirty` dep builds a new `Scheduler` and ticks it. It proves
`Scheduler.markAllDirty` starts five sources (row 12 is killed this way), not that `live.ts`'s production dep
reaches `api.markAllDirty`. Low risk, because the production dep is a one-line pass-through (`live.ts`, `startLive`).

Fix: optional. Fold it into the B1 harness by asserting five requests after a simulated reconnect.

### Judgements (no finding)

- **Ambiguity note 1 (departure from the literal plan finding 9): accepted.** `Scheduler.done(panel, true)`
  sets `attempt = 0`/`retryAt = 0` (scheduler.ts:63-66), so the literal "call `done(panel, true)` without
  touching the attempt count" contradicts itself. `release()` (scheduler.ts:77-79) frees the slot and leaves
  `attempt`/`retryAt`/`dirty` alone. That matches the finding's stated intent, R8's "release its in-flight slot and
  allow the latest dirty read", and the plan's "always release slot and schedule latest dirty read"
  (`finishRequest` calls `release` then `schedule`, api.ts:246-249). `filters.test.ts:194-214` distinguishes it
  from both `done(true)` and `done(false)` (rows 16/17). The obsolete-timeout-then-immediate-latest-read case the
  finding asks for is `filters.test.ts:153-178`.
- **401 from any call halts all five:** `finishRequest` checks `unauthorized` before the obsolete check
  (api.ts:245), and R-a is killed. `halt()` aborts every controller and timer (api.ts:125-135). Aborted
  in-flight calls return `unauthorized` (api.ts:156) and are then ignored by the `isHalted` guard (api.ts:244,
  row 13). `call` refuses after a halt (api.ts:138).
- **Request bodies:** they match R8 exactly (api.ts:180-208, pinned byte-for-byte at `filters.test.ts:60-103`).
  No `all_sessions` appears anywhere in `ui/src`. projectRuns is `{limit:200}` regardless of the view, and
  competence stays GET.
- **Spacing, refresh, timeout and backoff floors:** they are unchanged from R3 apart from the fifth source, and
  pinned (rows 18-20, R-f killed).
- **HTTP vs network:** an HTTP error is local (api.ts:256-259), and only a network failure sets the banner
  (api.ts:267-272). A failure never clears `data`/`completedAt`.
- **Token/view leakage:** the token is only in a module variable. `ui/src` has no
  `localStorage`/`sessionStorage`/`cookie` use, and the built `index-mB5bQr7c.js` has 0 matches for the
  storage APIs. `writeView` emits only `scheme/dead/old/slice`, and `applyView` writes `/ui?…` with no fragment.
  Event contents are not rendered (live.ts is unchanged apart from a comment).
- **Spec m10 and m1/plan finding 10:** `readView`/`writeView`/`Generations`/`touchedSources` are in `.ts`, and
  Task 6 builds no regions or region copy. **Packages:** `ui/package.json`/`pnpm-lock.yaml` are untouched by the
  commit.
- **Static build:** it is reproducible from the committed sources, byte-for-byte (see above).
- **Slice trimming:** `setRunsSlice`/`readView` trim the slice, and the controlled input now shows the trimmed
  value (App.tsx `view.slice`), so a typed space disappears. The server's `SLICE_RE` (`^[a-z0-9][a-z0-9-]*$`,
  seat_runs.py:12) admits no whitespace, so nothing valid is lost. No finding.
- **Containment note:** the npm debug log written outside the root is a process matter that the pm recorded with
  a follow-up. It does not affect the code verdict.
