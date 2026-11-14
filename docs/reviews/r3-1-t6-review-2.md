blocking: plan Task 6 "unauthorized even from obsolete calls halts all five" / "pin 401 cancellation" is untested on the production path — `halt()` can stop setting `halted` (a 401 then turns into endless disconnected retries with the rejected token) and all 70 tests stay green

# R3.1 Task 6 code review 2 (seat code-reviewer, strict; stack typescript, tier high)

Reviewed: the fix `e495e65..4d187e0` (commit 4d187e0), and Task 6 as a whole after the fix (`6b8e228..4d187e0`).
I checked it against plan Task 6, Global Constraints, Baseline and gates, RF2 and M6; spec R8, R9, R15, AC9 and
the filter/URL parts of AC15; and the decisions rows dated 2026-11-04 (plan finding 9, spec m10). I read
`docs/reviews/r3-1-t6-review-1.md`, `t6-fix-1-developer-brief.md`, `t6-mutations.md` ("Fix 1"),
`plan-ambiguities.md` ("Task 6", "Task 6 fix 1") and `t6-pm-gate.md` ("Fix 1 gate").

## Commands run (own clone, branch `r3-1` at 4d187e0)

```
$ pnpm --dir ui install --frozen-lockfile --offline        # first run
Lockfile is up to date, resolution step is skipped
Packages: +90
[ERR_PNPM_NO_OFFLINE_TARBALL] A package is missing from the store but cannot download it in offline mode.
  (@radix-ui/react-toggle-group-1.2.1.tgz)
git status --short: ?? .pnpm-store/      (pnpm put its store in the clone root)
$ pnpm --dir ui install --frozen-lockfile --offline        # second run
Already up to date
Done in 194ms using pnpm v11.20.0
(ui/node_modules was complete after this: tsc, vite and every dependency resolved. Package files were
 unchanged. I deleted the `.pnpm-store/` that my own install created, so `git status --short` was
 empty at the end.)

$ pnpm --dir ui test
1..70
# tests 70  # pass 70  # fail 0  # cancelled 0  # skipped 0

$ pnpm --dir ui build      (sha256 of every file under anjirlib/ui/static before and after, python driver)
build exit 0   $ tsc --noEmit && vite build   ✓ built in 187ms
IDENTICAL (9 files), and the set MATCHES docs/evidence/r3-1/t6-static-sha256.txt:
  fdc4c257…0553 ./assets/index-DDuIakBP.js     87fe4bcd…71bb ./index.html
  84763203…36f0 ./assets/index-Bg0eRplh.css    6b833101…3702 ./assets/vendor-O0ULxr_i.js
  + five woff2 faces, unchanged
git status --short after the build: only my `?? .pnpm-store/` (removed afterwards). No stale or extra asset.

$ python3 scripts/ui_checks.py --root .
ok

$ python3 -m unittest discover -s tests -t tests -p test_ui.py
Ran 95 tests in 8.664s
OK
```

### Mutations

Driver: `python3 -I -u $TMPDIR/r2/mutate.py`. Each row is one exact-string edit of `ui/src/api.ts` (the pattern
must occur exactly once). For each row the driver saves the original bytes first and runs
`node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under `subprocess.run(..., timeout=600)`. It then
writes the original bytes back and checks that the sha256 matches. Baseline: `# pass 70 # fail 0`. Final unmutated
rerun: `# pass 70 # fail 0`. `restored=True` on every row.

| Row | Edit | Result (failing tests) |
| --- | --- | --- |
| R-b | `applyView`: delete `for (const p of touched) generations.bump(p);` | KILLED (3): "a slow default-filter answer…", "a slow old-slice answer…", "a toggled source whose timeout is waiting…" |
| R-c | `fetchPanel`: capture `generations.of(panel)` after `await request(panel)` | KILLED (2): the two race cases |
| R-e | `applyView`: `markAllDirty()` instead of the touched sources | KILLED (2): the two race cases |
| R-d | `readToken`: `replaceState(null, "", "/ui")` | KILLED (2): the two race cases (URL assertions) |
| own O1 | m1 closure: obsolete branch does `release` but no `schedule()` | KILLED (1): "a toggled source whose timeout is waiting…" |
| own O2 | m1 closure: obsolete branch does `d.done(panel, true)` instead of `d.release(panel)` | **SURVIVED** (70/70) — see m-new-2 |
| own O3 | `finishRequest` obsolete branch also does `setPanel(panel, { completedAt: d.now() })` | KILLED (7): 5 older generation cases + both race cases |
| own O4 | `halt()`: delete the `controllers` abort loop | **SURVIVED** (70/70) — see B2 / m-new-1 |
| own O5 | timeout branch: release at once (`gens.obsolete(panel, captured + 1)` ⇒ always) | KILLED (2): the m1 case + "a timeout keeps the panel in flight and retries no sooner than 20 s after the start" |
| own O6 | `applyView`: write the URL before `view = next` | KILLED (2): the two race cases |
| own O7 | `halt()`: delete `halted = true;` | **SURVIVED** (70/70) — see B2 |
| own O8 | `call()`: `if (token === null)` (drop the `halted` guard) | **SURVIVED** (70/70) — see m-new-1 |
| own O9 | m1 closure: drop `if (d.isHalted()) return;` | SURVIVED. This mutant is equivalent: `halt()` clears every deferred timer (api.ts:130-131), so the closure never runs after a halt. No finding. |

The four round-1 survivors R-b, R-c, R-e and R-d now fail T, and each failure names the case the developer's record names.

Probe for B2 (reviewer-only test file `$TMPDIR/r2/probe/halt.test.ts`, run with the committed
`ui/test/api-harness.ts`; not committed). Steps: boot; `setAgeFilters({dead:true, old:false})`; answer the now
obsolete first status request with 401; tick 120 s. Assertions: the last global is `no-token`, `isHalted()` is
true, and no fetch starts after the 401. Driver: `$TMPDIR/r2/probe_run.py`, same save, restore and sha256 rule:

```
none: rc=0 PASS                         O4 no abort: rc=0 PASS
O7 halted never set: rc=1 FAIL  Expected values to be strictly deep-equal: - kind: 'no-token' …
O8 call ignores halted: rc=0 PASS
```

## Round-1 findings

- **B1: closed.** `ui/test/api-harness.ts` stubs only the browser globals (`location`, `history.replaceState`,
  `fetch`) and the clock (node:test fake `setTimeout` and `Date`). It imports the shipped `ui/src/api.ts`, and
  through it the real `Scheduler`, `Generations`, `applyView`, `fetchPanel` and `finishRequest`. It is not a copy
  or a stub of the code under test. The age race (`filters.test.ts:293`) and the slice race (`:348`) assert four
  things: a discarded answer leaves `data`/`completedAt` null and `loading` true; exactly one new request starts,
  with the new body, for each touched source; no untouched source is re-requested and their data is unchanged; and
  only the current answer lands, with `completedAt` taken from the clock at its own answer. R-b, R-c and R-e are
  killed (table above).
- **m1: closed.** At api.ts:266-275 the deferred closure checks `gens.obsolete(panel, captured)` and then calls
  `release` + `schedule` instead of `done(false)`. This is the fix review 1 proposed. The case at
  `filters.test.ts:382` shows two things. First, the latest read starts when the closure fires, not after a 1 s
  backoff step. Second, the attempt count is not advanced (the next network failure reports `retryInS: 1`).
  O1 and dev row 30 are killed. Residual, accepted: the slot is still held until the 20 s floor expires. Review 1
  offered this as the fix and it keeps the retained timeout floor. A gap remains in the test: see m-new-2.
- **m2: closed.** The slice race boots with `?dead=1&slice=r3-1#token=tok` and asserts `urls ==
  ["/ui?dead=1&slice=r3-1"]` (`filters.test.ts:351-352`). The age race asserts `["/ui?slice=r3-1"]`. R-d is killed.
- **m3: closed.** `filters.test.ts:422` imports the plain `api.ts` instance and the real `live.ts`, and drives
  `startLive` through a stream that dies and then reconnects. It asserts health first, then a second request for
  each of the five sources, with no sixth source.

## New findings

### B2 (blocking): the production 401 halt is unpinned. A page that keeps polling after a 401 passes T

The requirement: the plan's Task 6 contract says "Unauthorized even from obsolete calls halts all five". Its Tests
line says "Pin … 401 cancellation", and M6 lists "omit fifth source from … halt". The brief asks whether a 401 from
any call halts all five.

Evidence: O7 (delete `halted = true;` in `halt()`, api.ts:126) survives all 70 tests. Under O7 a 401 on any source
does the following:
1. It runs `halt()`, which aborts the other in-flight calls.
2. Each aborted call then returns `disconnected`, because `halted` is false at api.ts:156.
3. `finishRequest` accepts each of those (`isHalted()` is false). It calls `done(false)`, overwrites the no-token
   state with `{kind:"disconnected"}` and reschedules.
4. `call()` still holds the token (api.ts:138), so the scheduler keeps sending requests with the rejected token
   under backoff, forever.

The reviewer probe above fails under O7 and passes on the committed code. The committed code is therefore correct,
but no test proves it. The only 401 tests are `filters.test.ts:254` and panel.test.ts, and both drive
`finishRequest` with fake `PanelDeps` whose `halt` is a recorder. Nothing runs the module's `halt()`. This is the
same class of gap as B1: the helper is tested, the production wiring is not. It lets a wrong implementation pass
on a property the plan names. Review 1 accepted this point by reading the code. I am correcting that judgement here.

Fix: add a harness case to `filters.test.ts`, using the existing `boot`:
1. Boot, leaving all five sources in flight, and toggle `dead` so that status is obsolete.
2. Answer that obsolete status request with `401`.
3. Assert that the other four fetch signals are aborted (record `init.signal.aborted` in `installFetch`).
4. Assert that the last global is `{kind:"no-token"}` and stays so after `tick(120_000)`.
5. Assert that `h.calls.length` does not grow.
6. Assert that the panels published after the 401 do not change `data`, `error` or `completedAt`.

Optionally, repeat the case with the 401 on a current `projectRuns` request. Then record O7, O4 and O8 as M6 rows.
O7 must be killed. For O4 and O8, see m-new-1.

### m-new-1 (minor): abort-on-halt and the `call()` halted guard are defence in depth, and no test pins them

Evidence: O4 (no abort in `halt()`) and O8 (`call()` ignores `halted`) survive T. They also survive the B2 probe,
because `isHalted` in `finishRequest` and `schedule()`/`run()` already stop everything that could be observed.
Under O4 the four other requests stay open until they answer or time out (their answers are discarded). That is
wasted work, not a wrong result.

Fix: the B2 case's assertion that the other four signals are aborted kills O4. For O8, call `h.api.call("/v1/health")`
after the halt and assert that it returns `unauthorized` with no new fetch recorded.

### m-new-2 (minor): the m1 case runs at attempt 0, so it cannot tell `release` from `done(true)`

Evidence: O2 (the obsolete branch of the closure calls `done(panel, true)`) survives. In
`filters.test.ts:382-419` the timeout is the source's first failure. At attempt 0, `done(true)` resets nothing, so
it looks the same as `release`. Plan finding 9 and review 1's judgement say an obsolete answer must not reset an
attempt count or a backoff it did not earn. The older unit case "an obsolete answer never resets an attempt
count…" covers only `finishRequest`'s main obsolete branch, not this new one. Minor rather than blocking for two
reasons. The committed code is correct. And before the fix, this path called `done(false)`, which review 1
judged within contract.

Fix: in the m1 case (or a copy), push the source to attempt ≥ 1 first, for example with one network `fail()`
before the timing-out request. Then assert that the post-closure failure reports `retryInS` for the preserved
attempt count (2, not 1). Record O2 as an M6 row.

## Judgements (no finding)

- **Ambiguity note 1 under "Task 6" (`release` in place of `done(true)` for an obsolete timeout): accepted
  again.** `done(true)` zeroes `attempt`/`retryAt` (scheduler.ts:63-66), so it would contradict plan finding 9's
  "without touching the attempt count". `release()` (scheduler.ts:77-79) frees only the slot. The fix applies the
  same rule to the deferred closure (api.ts:268-272). Fix-1 ambiguity 2 is also accepted: the old timeout error
  stays visible, with `loading: true`, until the latest read answers. R9 keeps the last error until a new answer
  replaces it, and the obsolete closure writes nothing.
- **Can an obsolete answer change data, counts, completed-read time or backoff, or leave a slot held?** No.
  `finishRequest` checks the obsolete case before any `setPanel`/`done` call (api.ts:246-250). The closure checks
  again when it fires (api.ts:268). Every obsolete path ends in `release` + `schedule` (O1 and O3 killed; dev rows
  15-17 and 30). The only remaining hold is the current timeout's 20 s floor, which ends in `release` (see m1).
- **Does a 401 from any call halt all five?** Yes in the committed code. `unauthorized` is checked before the
  obsolete case (api.ts:245; R-a killed in round 1). `halt()` sets `halted`, runs the live hook, clears the timer
  and the deferred timers, and aborts the controllers (api.ts:125-135). The stream 401 and the reconnect-health 401
  call the same `halt` (live.ts). The probe confirms this end to end. What is not shown is a test that fails when
  this breaks (B2).
- **Regressions:** none found. The fix changes only the closure in `src/`. All 66 earlier tests still pass, and the
  older timeout-floor case still kills O5.
- **Static build:** reproducible byte for byte from the committed sources, and it matches the committed evidence
  hashes. The old `index-mB5bQr7c.js` is gone and nothing extra is present.
- **Token/view leakage:** `ui/src` has no `localStorage`/`sessionStorage`/`cookie`/`indexedDB`, and the built
  `index-DDuIakBP.js` has 0 matches. The token lives only in a module variable and in the `Authorization` header
  (the harness asserts `Bearer tok` on the requests and the stream). Each URL the harness records carries the view
  keys only, never a fragment. live.ts keeps only the numeric id and renders no event content (unchanged).
- **The harness is production code under test:** the `?query` import gives each case a fresh instance of the
  shipped module. The m3 case deliberately uses the plain instance that `live.ts` binds. No `src/` file was
  changed for testability, and package files are unchanged.
