blocking: the wiring table is incomplete on the R9 halt — two production halt wirings are unpinned. A 401 on a source does not have to stop the live stream (X1/X2: the stream stays open and reopens with the rejected token), and a 401 on the first-load health read does not have to stop the five sources (X3: five requests go out with the rejected token). All 84 tests stay green under each mutant.

# R3.1 Task 6 code review 3 (seat code-reviewer, strict; stack typescript, tier high)

Reviewed: fix 2 `cb06395..63c7852` (one commit, 63c7852: `ui/test/` and `docs/evidence/r3-1/` only), and Task 6
as a whole (`6b8e228..63c7852`). I checked it against plan Task 6, Global Constraints, Baseline and gates, RF2 and
M6; spec R8, R9, R15, AC9 and the filter/URL parts of AC15; and the dispositions (the 2026-11-04 rows, the
2026-11-05 Task 6 row). I read review 1, review 2, the PM design review `design-review-t6-production-wiring.md`, the
fix-2 developer brief and the 2c/2e/2f continuation briefs, `t6-wiring-table.md`, `t6-mutations.md` "Fix 2",
`plan-ambiguities.md` "Task 6 fix 2" and `t6-pm-gate.md` "Fix 2 gate".

## Commands run (own clone `/private/tmp/pm-t6r3/clone`, branch `r3-1` at 63c7852)

```
$ git diff --stat cb06395 63c7852 -- ui/src anjirlib ui/package.json ui/pnpm-lock.yaml
(empty: fix 2 changes no source, static or package file)

$ pnpm --dir ui install --frozen-lockfile --offline      # run 1
Lockfile is up to date, resolution step is skipped
Packages: +90
[ERR_PNPM_NO_OFFLINE_TARBALL] ... (@radix-ui/react-collapsible-1.2.1.tgz)
$ pnpm --dir ui install --frozen-lockfile --offline      # run 2
[ERR_PNPM_NO_OFFLINE_TARBALL] ... (@radix-ui/react-select-2.4.1.tgz)
$ pnpm --dir ui install --frozen-lockfile --offline      # run 3 (one more than the brief asks; same error)
[ERR_PNPM_NO_OFFLINE_TARBALL] ... (@radix-ui/react-select-2.4.1.tgz)
pnpm placed its store in the clone (`pnpm store path` = /private/tmp/pm-t6r3/clone/.pnpm-store/v11).
Even so, run 1 linked ui/node_modules (90 entries in .pnpm, .bin with tsc and vite), and the build below succeeded
with byte-identical output. I deleted `.pnpm-store/`, so `git status --short` is empty.
Unlike review 2, the second run did not report "Already up to date".

$ pnpm --dir ui test
1..84
# tests 84  # pass 84  # fail 0  # cancelled 0  # skipped 0

$ pnpm --dir ui build          (sha256 of every file under anjirlib/ui/static, python driver, before and after)
$ tsc --noEmit && vite build   ✓ built in 183ms
before == after == docs/evidence/r3-1/t6-static-sha256.txt, all 9 files:
  fdc4c257…0553 ./assets/index-DDuIakBP.js     87fe4bcd…71bb ./index.html
  84763203…36f0 ./assets/index-Bg0eRplh.css    6b833101…3702 ./assets/vendor-O0ULxr_i.js
  08949f72…80f7, 01d28544…8e22, 3b646991…ab0e, 0717336f…2203, 8960851d…80f7   five woff2 faces
No extra or stale asset; git status clean after the build.

$ python3 scripts/ui_checks.py --root .
ok

$ python3 -m unittest discover -s tests -t tests -p test_ui.py
Ran 95 tests in 8.430s
OK
```

### Mutations

Driver: `python3 -I -u $TMPDIR/r3/mutate.py`. Each row is one exact-string edit of a `ui/src/` file, and the
anchor must occur exactly once. The driver saves the original bytes and runs
`node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under `subprocess.run(..., timeout=600)`. It then
writes the saved bytes back and asserts that the sha256 matches. Baseline `# tests 84 # pass 84 # fail 0`; final
unmutated run also `84/84`. `restored=True` on every row, and `git status --short` was clean afterwards.

Wiring-table rows re-run (11):

| Row | Edit | Result |
| --- | --- | --- |
| O2 | deferred obsolete branch `d.release(panel)`→`d.done(panel, true)` | KILLED (1): "an obsolete timeout closure keeps an earned attempt: the next failure reports 2 s, not 1" |
| O4 | `halt()`: delete the `controllers` abort loop | KILLED (4): both 401 halt cases, both live production cases |
| O7 | `halt()`: delete `halted = true;` | KILLED (5): both 401 halt cases, the no-token case, both live production cases |
| O8 | `call()`: `token === null \|\| halted`→`token === null` | KILLED (2): both 401 halt cases |
| W10 | projectRuns `limit: 200`→`50` | KILLED (17 + 1 file cancelled, 120.1 s). Not spurious: "the first load sends exactly the five R8 requests…" fails in 2.5 ms on `body: '{"limit":50}'` vs `'{"limit":200}'`, and "runs is limit 50…; projectRuns is limit 200" fails on the same diff. The 120 s file timeout is a side effect: the harness classifies the mutant body as `runs`, so later cases wait on a request that never comes. |
| W43 | `PANELS` drops `"projectRuns"` | KILLED (20 + 1 file cancelled, 120.1 s). Not spurious: "five panels start empty" (1.2 ms) and "the first load sends exactly the five R8 requests…" (2.4 ms) fail on deep-equal diffs, as do the scheduler unit cases "burst of 20 dirty marks…" and "a panel in backoff…". |
| W23 | `applyView` drops `generations.bump` | KILLED (5): both race cases, the toggled-timeout case and both attempt cases |
| W26 | obsolete branch drops `d.release(panel)` | KILLED (7) |
| W31 | obsolete branch moved above the 401 check | KILLED (2): "a 401 halts even when the answer is obsolete", "a 401 on an obsolete status answer halts all five…" |
| W41 | `live.ts` drops `d.halt()` on the stream 401 | KILLED (2): the filters live production case, "a 401 on the stream halts without a banner" |
| W48 | HTTP branch adds `setGlobal({kind:"disconnected"})` | KILLED (3): "a local HTTP error stays in its region…" plus two panel.test cases |

My own production-wiring mutations, not in the table (8):

| Row | Edit | Result |
| --- | --- | --- |
| X1 | `halt()`: delete `for (const fn of haltHooks) fn();` | **SURVIVED** (84/84). See B3. |
| X2 | `startLive`: delete `onHalt(stopLive);` | **SURVIVED** (84/84). See B3. |
| X3 | `start()`: delete `if (h.kind === "unauthorized") return halt();` after the health read | **SURVIVED** (84/84). See B3. |
| X4 | `setRunsSlice`: `slice.trim()`→`slice` | SURVIVED. See m3-2. |
| X5 | `applyView`: write the URL even when halted | SURVIVED. Equivalent for the contract: the URL it writes is token-free. No finding. |
| X6 | `readToken`: accept `#token=` with an empty value | SURVIVED. See m3-1. |
| X7 | `call()` catch: an aborted call reports `disconnected` even when halted | SURVIVED. Equivalent: `finishRequest` returns on `isHalted()` first (api.ts:244), and the deferred closure checks again (api.ts:267). No finding. |
| X8 | `stopLive`: delete `ctl?.abort();` | SURVIVED. It also survives probe P1's reopen assertion: the loop sees `stopped` and does not reopen, but the open stream stays connected until the server ends it. Covered by B3's abort assertion. |

Reviewer probe for B3 (`$TMPDIR/r3/probe/halt-gaps.test.ts`, which imports the committed `ui/test/api-harness.ts`
and the shipped `api.ts`/`live.ts`; not committed). Driver `$TMPDIR/r3/probe_run.py`, with the same save,
restore and sha256 rule:

- P1: boot with the plain instance, run `startLive`, connect the stream, then answer the in-flight status read with
  401. Drop the stream, then `tick(120_000)`. Assert that the events request count stays 1.
- P3: boot, answer the first-load health read with 401, then `tick(120_000)`. Assert `isHalted()` and that the
  only call is `/v1/health`.

```
none: P3 ok, P1 ok                       (committed code is correct)
X1:   P1 not ok  "the stream never reopens with the rejected token"  2 !== 1
X2:   P1 not ok  "the stream never reopens with the rejected token"  2 !== 1
X3:   P3 not ok  isHalted() false !== true; the five sources were started with Bearer tok
(an earlier P1 variant that asserted the open stream's signal `aborted` failed under X1, X2 and X8: false !== true)
```

## Round-2 findings

- **B2: closed.** "a 401 on an obsolete status answer halts all five…" (`filters.test.ts:711`) follows review 2's
  steps 1–6 against the shipped module. It aborts the other four (`init.signal.aborted` and the live signal), keeps
  the last global `no-token` after `tick(120_000)`, records no new fetch and publishes no panel state. The current
  `projectRuns` variant is at `:753`. O7 is killed by 5 tests (my run, above).
- **m-new-1: closed.** Both 401 cases call `h.api.call("/v1/health")` after the halt and assert `unauthorized` with
  `h.calls.length` unchanged (`:744-747`, `:773-776`). O8 is killed (2), and O4 is killed by the abort assertions
  (4).
- **m-new-2: closed.** At `:556` the source earns attempt 1 with a real network failure. The timeout then waits
  the 18 s floor, the closure fires as obsolete, and the next failure reports `retryInS: 2`. The scheduler waits
  exactly that 2 s step. O2 is killed by exactly this case. I checked the timeline: `timeoutWaitMs(1)` is
  20 − 2 = 18 s, and `done(true)` would reset the count to 0, so the next failure would report 1 s.

## Wiring table judgement

- **Harness drives shipped code.** `api-harness.ts` stubs only `location`, `history.replaceState`, `fetch` and the
  clock. It imports `../src/api.ts` (and `live.ts` imports the plain instance). The fix-2 harness changes record
  `init.signal`/`aborted` and replace `answerStream` with an on-demand `feedStream` that delivers `Uint8Array`
  chunks, so `live.ts`'s decode path runs. No copy and no stub of the code under test. Rows 14, 27, 31 and 32 also
  cite older unit cases (scheduler.test, the fake-`PanelDeps` cases, panel.test). For rows 14, 27 and 31 a harness
  case is also named, and it fails (W14 per the developer's record; W31 in my run). For row 32 only panel.test is
  named. In production, W32 is close to equivalent, because the deferred closure has its own `isHalted` guard and
  an aborted call after a halt returns `unauthorized` → `halt()` again (see m3-3).
- **Mutations are real production-wiring edits.** All 11 rows I re-ran are one-line edits of `ui/src/` and fail
  their named test. No kill is spurious. W10 and W43 show the 120 s file timeout the record describes, but each is
  killed by named deep-equal failures within milliseconds (details above). The "600 s timeout counts as killed"
  rule was never needed.
- **Completeness: incomplete on the R9 halt (B3).** The table covers the halt of the five sources (rows 31–37) and
  the stream's own 401 (row 45). It does not cover two other halt paths that R9 ("No-token/401 halts all further
  requests") and the plan's "Pin … 401 cancellation" name: (a) a 401 from any source must also stop the live
  stream, through the `haltHooks`/`onHalt(stopLive)` wiring; (b) a 401 on the first-load health read must halt
  before any source starts. Two weaker properties are also missing: an empty `#token=` counts as no token (R9/R15,
  m3-1), and the trim in `setRunsSlice` (m3-2). Everything else the plan section, R8, R9 (the request half) and R15
  (the URL/token half) name has a row. Scheme precedence, the study-key ignore rule and `writeView` key order are
  pure `view-state.ts` helpers, and the unit cases at `filters.test.ts:9-55` test them directly. The rapid double
  toggle and an obsolete delayed error are covered by rows 23–27 in the fake-deps cases plus the two harness race
  cases.

## New findings

### B3 (blocking): two R9 halt wirings are unpinned. A page that keeps its stream, or starts five reads, after a 401 passes T

Requirement: spec R9 says "No-token/401 halts all further requests". Plan Task 6 Tests say "Pin … 401
cancellation". AC9 says "401 aborts all five". The design review says "enumerates every Task 6 property the plan,
spec R8/R9/R15 … name".

Evidence:
- X1 (`api.ts:127`, the `haltHooks` loop in `halt()`) and X2 (`live.ts:197`, `onHalt(stopLive)`) survive all 84
  tests. Under either mutant, a 401 on a source halts the page but not the stream. The open `/v1/events`
  connection stays up. When it drops, `runLive` backs off (the banner is suppressed by `setGlobal`'s `!halted`
  guard) and reopens with `d.token()`, which is still `tok`. Probe P1: 2 events requests instead of 1.
- X3 (`api.ts:379`) survives all 84 tests. Under it, a 401 on the first-load health read is ignored, and
  `markAllDirty` + `run()` start all five sources with the rejected token. Probe P3: `isHalted()` false, six calls.
- Every existing halt case starts from a 401 that `halt()` itself handles: a source 401 with no stream running, the
  stream's own 401, or the reconnect health 401 inside `runLive` (which returns by itself). No case runs a source
  401 while the stream is open, and `boot` always answers the first health read with 200.

The committed code is correct (the probes pass on 63c7852), and the three lines predate Task 6. This is the same
class of gap the design review set out to close: B2's `halted = true` also predated Task 6, and review 2 blocked
on it. A wrong implementation of a named R9 property passes T, so this blocks.

Fix (tests only, no `ui/src/` change):
1. In `filters.test.ts`, add "a 401 on a source while the stream is open closes the stream and never reopens it".
   Use the plain instance in a file whose plain instance is not already halted: a new test file, or `live.test.ts`
   if node runs it as a separate process. Steps: `boot(null)`, `startLive`, connect (`feedStream`), answer
   `status[0]` with 401. Assert that the events request's `aborted` is true. Then `drop()`, `tick(120_000)`, and
   assert that the events request count stays 1 and `h.calls.length` does not grow.
2. Add "a 401 on the first-load health read halts before any source starts". `boot` asserts that health answers
   200, so either add an option to `boot` that answers health with a given status, or inline the setup as probe P3
   does. Assert `isHalted()`, `globals` ending in `no-token`, `calls` equal to only `/v1/health` after
   `tick(120_000)`, and no published panels.
3. Add table rows for X1, X2, X3 and X8 (X8 is killed by the abort assertion in step 1) and run them under the
   driver.

### m3-1 (minor): an empty `#token=` is not pinned as "no token"

Evidence: X6 (`api.ts:85`, drop `h.length > prefix.length`) survives. The page would then send six requests with
`Authorization: Bearer `. They end in a 401 halt, so the operator still sees no-token, but only after a request R9
says should not be made. Fix: one harness case `boot("empty-token", { hash: "#token=" })` asserting `calls == []`,
`globals == [{kind:"no-token"}]` and that the fragment is cleaned (`urls == ["/ui?…"]`). Add a table row for X6.

### m3-2 (minor): `setRunsSlice`'s trim is unpinned

Evidence: X4 (`api.ts:354`, `slice.trim()`→`slice`) survives. R15 says the slice "uses server exact slice
semantics, empty omits it". `readView` trims (unit-tested at `filters.test.ts:36`). If the control path did not
trim, `"  "` would send `slice: "  "` instead of omitting the key, and a reload would not match the request.
Fix: in the slice race case or the token case, call `setRunsSlice("  ")` and assert that the runs body is
`{limit:50}` and the URL has no `slice`. Then call `setRunsSlice(" r3-2 ")` and assert `slice:"r3-2"`. Add a table
row for X4.

### m3-3 (minor): the table's "every row drives the shipped code" claim does not hold for row 32, and row 44 asserts less than it says

Evidence: row 32 names only `panel.test.ts`, "a halt stops all five sources…", which uses fake `PanelDeps`.
Row 44 claims that "an event … renders nothing itself", but the case only asserts that `Object.keys(h.state())` is
the five panel names (`filters.test.ts:892`). That would not notice event data written into a panel's `data`.
`live.ts` has no access to `setPanel`, so this is not a defect today. Fix: correct the row-32 wording to say a
unit test (or note that the mutant is near-equivalent in production). For row 44, assert that every panel's
`data` equals the `{third: p}`/`{second: p}` answers after the event, and that no published snapshot contains the
event's `data`.

## Other judgements (no finding)

- **Regressions:** none. Fix 2 changes no `ui/src/`, static or package file (the diff stat above is empty). All 70
  earlier tests are still present and pass, and the harness changes only add fields and replace one stream helper
  that only the fix-1 m3 case used (that case now uses `feedStream`).
- **Static build:** reproducible byte for byte and equal to `t6-static-sha256.txt` (9 files).
- **Token/view leakage:** `ui/src` has no `localStorage`/`sessionStorage`/`indexedDB`/`document.cookie`. The only
  `#token` literal is the reader's prefix (`api.ts:84`), and the same holds in the built
  `index-DDuIakBP.js`. The harness checks every written URL (`/ui?…`, never a fragment, never `token`), checks
  `Bearer tok` only in headers, and checks the absence of storage APIs (`filters.test.ts:834-852`). `live.ts`
  keeps only the numeric id. No leak found.
- **Ambiguity notes "Task 6 fix 2" and the PM fix-2 gate:** consistent with what I reproduced (84 tests, rows
  killed, no source change). The removed "halted module still schedules a timer" row is correctly judged
  equivalent, the same as review 2's O9.
