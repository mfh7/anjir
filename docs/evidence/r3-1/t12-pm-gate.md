# R3.1 Task 12 PM gate (QA chunks; pm re-check of every PASS/FAIL, user decision 2026-11-06 10:57 WIB)

QA seat behavior-verifier on `zai/glm-5.3` via Pi, isolated clone `/private/tmp/pm-t12q1/clone` of `r3-1` at
`69d4284` (product head; later r3-1 commits are docs only). Every launch carries
`--override "no-first-pass: ..."` (decision row "Task 12 order"). Evidence file `docs/evidence/r3-1/ui-playwright.md`
is copied byte-equal from the clone (sha256 prefix `07a061afde64e389`).

## Chunk 1 (AC6, AC7, AC8; seed, driver, S1)

| Check | Result |
|---|---|
| Run | `r-a6e2820cfc09`, 11:09-11:29 WIB, exit 0, brief `.devrun/r3-1/briefs/t12-qa-1.md`, estimate `55pct` (basis `r-289f07a7fef4`); Z.ai 5 h 0 to 742 credits |
| Refused launches before it | `r-244ff1ca5ab4` (PF P1 brief token, P2 basis), one more refused on P2 fit (`75pct` against the week window, decision row "Task 12 order") |
| Containment | `pass`; 9 denied writes (Edge Crashpad, `/var/folders` temp probe, `~/Library` probe, `.git/index.lock`), 0 unresolved |
| AC6-AC8 raw outputs | pm read `.scratch/qa/out/`: `test_ui.py` twice `Ran 95 tests ... OK`; `pnpm --dir ui test` 217/217; `ui_checks.py` `ok`; post-build `git status --porcelain` and `git diff --stat` on `anjirlib/ui/static/` empty |
| Cited test names | all 14 spot-checked names exist once in `tests/test_ui.py`; the font paths are in `test_404_paths` and `test_r31_font_routes_and_csp` |
| `not shown` clause | AC7 "spike evidence is package-spike.md" is a document record, not a rerunnable command; accepted as not shown |
| Engine | Edge could not start inside the seat sandbox (ProcessSingleton socket dir, EPERM). Not a product finding |

## Engine fix (pm)

The pm runs Microsoft Edge 156.0.4314.58 headless outside the seat:
`"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge" --headless=new --remote-debugging-port=9333
--remote-debugging-address=127.0.0.1 --user-data-dir=/private/tmp/pm-t12q1/edge-profile --no-first-run
--no-default-browser-check about:blank`. The driver connects with `chromium.connectOverCDP("http://127.0.0.1:9333")`,
one fresh context per case. The pm smoke-tested connect, new context, `page.route` and disconnect without killing
Edge before chunk 2.

## Chunk 2 (S1, AC9, AC10, AC11, carried rows t8/t9 and t9 review 2 n1)

| Check | Result |
|---|---|
| Run | `r-910acc96fbd4`, 11:32-12:01 WIB, exit 0, brief `t12-qa-2.md`, estimate `45pct` (basis `r-a6e2820cfc09`); Z.ai 5 h 742 to 1,577 credits |
| Containment | `pass`; 1 denied write (`mktemp` under `/var/folders`), 0 unresolved |
| Cases | S1, AC9-a..g, AC10-a..k, AC11-a..f, NM: all PASS in the evidence table |
| AC9-e (pm rerun) | the corrected driver still prints `FAIL` on its sub-check "`/v1/events` requests: 1". The pm reran it (`/private/tmp/pm-t12q1/pmrun/ac9e.txt`): the one events request started before the first 401 and was aborted by the halt; `/v1 requests after the first 401: 0`, token copy in all six regions, Retry 0, one live region, storage empty. AC9 says a 401 aborts all five; the aborted stream request satisfies it. pm verdict: PASS, the sub-check is wrong |
| AC10-k (pm rerun) | the driver prints `FAIL` because its "older rows back" check requires `QA unanswered filler 23`, the oldest filler. The pm's own check on the same hidden-seed ledger (`scratchpad/ac10k-pm.cjs` of session 3ed8e0ae): before the toggle 0 rows and the empty copy; after it 20 `li` rows including `QA long body` and fillers 1-18, meta `20 recent, 0 older hidden, 7 more not shown, the read stops at 20`, the old pending body absent. The cap keeps the newest 20 of 27. pm verdict: PASS, the sub-check is wrong |
| Fixture delta | chunk 2 added rows (pc, pd, null/future seen, long desk id, QA_SEED variants); chunk 1 figures shift as the evidence states |
| Token | 0 unredacted `token=` values in the evidence file |

## Split 4 to 5 chunks

PF applies one `pct` to both Z.ai windows, so the week window capped a launch at about 40pct at 12:02 WIB
(5 h 1,577/2,000, week 5,414/10,000). Task 12 became five chunks: 3 = driver fixes, AC12 layout/fonts/palette,
t7/t8 carried layout rows; 4 = AC13 keyboard/pointer/targets/ARIA, AC14 Competence, AC15 URL/scheme/storage,
t10/t11 carried rows (incl. `docs/reviews/r3-1-t11-review-2.md:97-108`); 5 = `docs/reference.md` from verified
behaviour.

## Chunk 3 (driver fixes, AC12 matrix/states/fonts/palette, T7 B3/B4)

| Check | Result |
|---|---|
| Lane | user 2026-11-06 16:06 WIB: "coba kenari/glm-5-3 dan hitung biaya actual per chunknya". This is a user exception to the 2026-10-15 rule "never run full GLM 5.3 on kenari"; Z.ai 5 h was at 2,001/2,000 and in its peak window |
| Refused launch | `r-d3ff8352e881`: PF P2, basis `r-910acc96fbd4` is a Z.ai run, not a `kenari/glm-5-3` run |
| Run | `r-f592c38284d1`, 16:09-16:59 WIB (50.5 min, 210 turns), exit 0, model `kenari/glm-5-3`, brief `t12-qa-3.md`, estimate `15000rp` (basis `first-of-kind`); the seat reports its 40-minute hard stop at 16:49 |
| Actual cost | Rp28,601. Kenari week balance Rp197,968 (16:07) to Rp169,367 (16:59). Token count x live `/api/public/pricing` (Rp5,000 in / Rp60,000 out / Rp930 cache read per 1M): in 197,330 = Rp987, out 52,187 = Rp3,131, cache read 26,325,738 = Rp24,483; total Rp28,601, equal to the balance delta. Cache reads are billed; they are 86% of the cost |
| Containment | `pass` (stamp `/private/tmp/pm-t12q1/c3.stamp`), 0 denied, 0 unresolved |
| pm rerun | `/private/tmp/pm-t12q1/pmrun/c3/full.txt`: AC12-mat, AC12-fonts, AC12-palette, T7-B3B4, AC9-e PASS; `QA_SEED=hidden` AC10-k PASS; `QA_SEED=empty` AC12-state-empty PASS. All match the evidence table |
| AC12-state-360 / -1440 (wrong PASS) | the evidence table says PASS for "loading/error/disconnected geometry" with only the banner text not run. The seat's raw output (`.scratch/qa/out/chunk3-state4.txt`) and the pm rerun both print `FAIL` and `disconnected (banner null)`: the page never reached the disconnected state, so the "disconnected" geometry was measured on a page that was not disconnected. pm verdict: loading PASS, error PASS, disconnected **not run** (the whole state, not only its text). Not a product finding |
| Screenshots | 7 files under `docs/evidence/r3-1/shots/` (668 KB), copied byte-equal with the evidence file |
| Token | 0 unredacted `token=` values in the evidence file |

## Chunk 4 (item 0 disconnected rerun, AC13, AC15, AC14, carried t10/t11 rows)

| Check | Result |
|---|---|
| Lane | user 2026-11-06 18:45 WIB chose option A: `zai/glm-5.3` off-peak |
| Refused launch | `r-eaa8228119b5`: PF P2, `36pct` did not fit either Z.ai window. Between 17:05 and 18:46 WIB Z.ai use outside this session rose 5 h 0 to 1,222 and week 5,838 to 7,061; the source was not found (`anjir status` showed no other live Z.ai session) |
| Run | `r-a1439003a0a9`, 18:46-19:03 WIB (16.3 min, 47 turns), exit 0, brief `t12-qa-4.md`, estimate `24pct` (basis `r-910acc96fbd4`); Z.ai 5 h 1,222 to 1,743, week 7,061 to 7,582 (521 credits in both windows, other use included) |
| Containment | `pass` (stamp `/private/tmp/pm-t12q1/c4.stamp`), 0 denied, 0 unresolved, `marker-missing` warning |
| pm rerun | `/private/tmp/pm-t12q1/pmrun/c4.txt`: `AC12-disc=PASS AC13-kbd=FAIL AC14-comp=FAIL AC15-url=FAIL T1011-rows=FAIL`, the same as the seat's `.scratch/qa/out/chunk4-b.txt` |
| AC12-disc | PASS: `route.abort` on `POST /v1/status` gives the banner `The stream was lost, the snapshot holds event 10; the page reconnects in 2 s.` at 360 and 1440 px, with the geometry rules held. This closes the chunk 3 disconnected row |
| Table `FAIL*` rows | AC13-kbd, AC14-comp, AC15-url and T1011-rows are `FAIL*` (driver) with named `not shown` sub-clauses: Tab order equal to visual order and Retry in Tab order (AC13), skill change through the Select (AC14), reload shows the no-token copy (AC15), runs reason ellipsis (T1011). The pm agrees: driver limits, not product findings |
| AC13 clauses claimed but not shown | the table lists these as passed, the raw output does not show them: (a) "long body ellipsizes (`nowrap`/`ellipsis`)": the driver read the trigger button, `{"nowrap":"normal","ellipsis":"clip"}`; the clamp is on `.expand-line` (`-webkit-line-clamp: 1`, `ui/src/app.css:938-944`), which was not measured; (b) "text length equals the API body": raw `api body len 0 match false`; (c) the Floor `no actor recorded` line: raw `floor: no-actor-recorded=false`. pm verdict: all three **not shown** |
| Seed additions | actor `qa-diff` and run `qa-run-reflong`, recorded in the evidence |
| Token | 0 unredacted `token=` values in the evidence file |

## Chunk 5 (the seven open clauses, `docs/reference.md`)

| Check | Result |
|---|---|
| Lane | user 2026-11-06 19:42 WIB chose option B: `kenari/glm-5-3` (Z.ai 5 h at 1,743/2,000) |
| Run | `r-74f2f877f6f1`, 19:43-20:09 WIB (25.1 min, 145 turns), exit 0, brief `t12-qa-5.md`, estimate `30000rp` (basis `r-f592c38284d1`) |
| Actual cost | Rp20,216. Kenari week balance Rp169,367 to Rp149,151. Tokens x live price: in 178,434, out 42,589, cache read 18,030,518 = Rp20,216, equal to the balance delta |
| Containment | `pass` (stamp `/private/tmp/pm-t12q1/c5.stamp`); 2 denied writes (`/private/tmp/qa5-runcmds.py`, the clone's `.git/index.lock`), both blocked, 0 unresolved |
| pm rerun | `/private/tmp/pm-t12q1/pmrun/c5.txt`: `C5-TAB-ORDER C5-LINE-CLAMP C5-EXPAND-LEN C5-FLOOR-ACTOR C5-SKILL-CLICK C5-RELOAD C5-RUN-CLAMP` all PASS, the same as the seat's `.scratch/qa/out/chunk5-final.txt` |
| Seven open clauses | all PASS; the chunk 4 `not shown` rows for AC13, AC14, AC15 and T1011 are closed. Floor actor line: spec R13 (line 106) and `DESIGN.md:132` require `no actor recorded` for `actor: "none"` with a null id; shown on the added `qa-none` desk |
| Evidence first line | `OK` over chunks 1-5 |
| `docs/reference.md` | 114 insertions, 51 deletions in "Office web view (R3, extended in R3.1)". pm spot checks against 69d4284: Radix/cva/clsx/tailwind-merge/Fontsource versions equal `ui/package.json`; `_route` method handling in `anjirlib/api/http.py:160-190`; backoff steps `ui/src/backoff.ts:3`; `TIMEOUT_MS` and `MIN_TIMEOUT_RETRY_MS` 20 s and `STATUS_REFRESH_MS` 30 s in `ui/src/api.ts:12-14` |
| Finding F1 (reference, minor) | the reference says "A stream failure is a silent backoff, not an error banner; the disconnected banner only appears when a source read itself fails as a network failure". Code: `ui/src/live.ts:23-25` and `:64-66` show the disconnected line on a stream network failure too (open or read rejects, or no byte for `IDLE_MS` 45 s); only a non-200 stream answer such as 503 backs off silently. Same paragraph: "it polls the events stream" describes a long-lived stream, not polling. Fix before release |
| Token | 0 unredacted `token=` values in the evidence file or the reference |

## Open before Task 12 closes

- F1: correct the two sentences in `docs/reference.md` (routed with the Task 13 first-pass round, before release).
- Safari by hand (AC12): FAIL, user 2026-11-06 20:45 WIB "safari berantakan"; finding F2 below. Fix, then the
  user re-opens Safari.
- Done: the plan's "PM provides isolated live-read smoke without changing the ledger" (Task 12 Interfaces), see
  "PM live-read smoke" below.
- Kill the pm-owned Edge (pid in `/private/tmp/pm-t12q1/edge.pid`) after the browser work ends.

## PM live-read smoke (2026-11-06 20:13-20:14 WIB, session d0d2a85f)

| Item | Result |
| --- | --- |
| Isolation | fresh clone of `r3-1` checked out at product head `69d4284` (`/private/tmp/pm-t12q1/smoke/src`); ledger = `sqlite3 ~/.anjir/state.db ".backup ..."` copy at `/private/tmp/pm-t12q1/smoke/home/state.db` (integrity `ok`, 261.7 MB); `ANJIR_HOME` and `ANJIR_DB` point at the copy; `anjir serve --port 7791` up, `anjir ui --port 7791` exit 0 |
| Browser | pm-owned Edge over CDP `127.0.0.1:9333`, new context 1440x1000, 8 s settle; script `livesmoke.cjs` (scratchpad of session d0d2a85f); full-page screenshot `/private/tmp/pm-t12q1/smoke/live-smoke.png` |
| Regions | all six render live data: Needs you 1 item (42-day pending verdict), Unanswered empty with "0 recent, 138 older hidden", Projects filled, Floor "1452 hidden dead auto sessions", Recent seat runs 51 rows, Competence 14 rows; no disconnected or token banner |
| Requests | `GET /ui` + assets + fonts, `GET /v1/health`, `POST /v1/status`, `POST /v1/inbox`, `POST /v1/runs`, `GET /v1/competence`, `GET /v1/events`; the three POSTs are kind `read` operations (reference "The read operations the page uses"); no write route requested |
| Errors | 0 console errors, 0 page errors, 0 HTTP responses >= 400 |
| Ledger unchanged | `sqlite3 state.db .dump \| shasum -a 256` before and after: `e71dbd78d4bbc9a4917112621eebc6321e10b74bf7878902aa9f00986b8c6509` both; the live `~/.anjir/state.db` was only read by `.backup` |
| Verdict | PASS for read-only posture and data; the layout defect F2 below was found on the same live data |

## Safari by hand and finding F2 (2026-11-06 20:45-20:55 WIB)

| Item | Result |
| --- | --- |
| User | Safari 27.0.1 on the smoke server above: "safari berantakan" (20:45 WIB) |
| pm probe | Safari "Allow JavaScript from Apple Events" enabled by the user; `do JavaScript` probes (scratchpad `safari-probe.js`, `safari-probe2.js`, `geo.js` of session d0d2a85f): viewport 1920x901, dark scheme, 1 stylesheet 187 rules, five Plex faces `loaded`, `scrollWidth` 1920 (no horizontal page scroll), all `@supports` checks true |
| Safari vs Edge | headless Edge at the same 1920x901 dark viewport (`edge-geo.cjs`): 2855 elements in both, same DOM; only the Recent seat runs table differs by more than 40 px (Safari 224 px taller, head row 135 vs 81 px). The defect is the same in both engines, not Safari-only |
| F2 (blocking, product) | Recent seat runs at 1920 px: column widths Run 60, Slice/phase 45, Project 25, Result 606, Time 34, Stack 66 px (Safari; Edge 68/55/36/561/46/74). Words break mid-token: `verdic`/`t-`/`guard`, `anj`/`ir`, `14.`/`2 m`, `containme`/`nt`, `develo`/`p`. Screenshot `shots/pm-f2-runs-live-dark-1920.png` (Edge, same data). Breaks spec AC12 "no clipped control or long text" and DESIGN.md runs layout |
| F2 cause | `ui/src/app.css:975-982`: `.region th, .region td { overflow-wrap: anywhere }` in an auto-layout table drops every cell's min-content width to about one character, so the Result cell (one-line clamp, long max-content) takes most of the width and the short columns shrink until tokens break |
| Why QA missed it | the QA fixture had 4 seat runs with short field values (`ui-playwright.md:28`, `:60`); live data has 51 runs with long result lines. Fixture gap, recorded for the Task 13 QA brief: seed at least one run with a long one-line result |

## F2 fix 1 gate (r-0d6c604d8f21, 20:53-21:17 WIB, 23.4 min, exit 0, `OK`)

| Item | Result |
| --- | --- |
| Lane | kenari/deepseek-v4-1-flash, code-writer, typescript tier mid; estimate 8,000rp, basis `r-84cd6be65c81`; fit check before launch (kenari week remaining Rp149,151) |
| Change | `ui/src/app.css`: `.runs-table th` and the Run, Slice/phase, Project, Time, Stack cells take `overflow-wrap: break-word`; `ui/test/styles.test.ts` pins it; rebuilt static |
| Containment | `pass`, 1 denied write (`git` `index.lock` in the worktree's git dir), blocked, 0 unresolved. pm correction: the stamp `.devrun/r3-1/run-start-t12f1` was not touched before launch; the pm created it after the run with mtime 20:53:30, before the run start 20:53:54, so the window covers the whole run |
| pm rerun | T 218/218, tsc 0, G `ok`, `test_ui.py` 95 OK |
| pm browser | Safari 27 at 1920: columns 117/64/142/55/474/66/85 px, no page scroll, table inside panel. Residual: every run id wrapped at its hyphen (`r-` / `74f2f877f6f1`), and the identity cell split model names inside a word (`kenari/deepsee` / `k-v4-1-flash`), so fix 1's comment "never splits a run id" was not true. Sent as fix 2 |

## F2 fix 2 gate (r-c744c5ab274f, 21:23-21:40 WIB, 17.2 min, exit 0, `OK`)

| Item | Result |
| --- | --- |
| Lane | same lane; estimate 6,000rp, basis `r-0d6c604d8f21`; stamp `.devrun/r3-1/run-start-t12f2` touched before launch |
| Change | `.runs-table .run-id { white-space: nowrap }`; identity cell and `.actor-id` `break-word` in the wide form, shared `anywhere` restored in the restacked record; fix 1 comment corrected; two mutants (no-wrap dropped, identity back on `anywhere`) each fail a test |
| Containment | `pass`, 0 denied, 0 unresolved |
| Unchanged | `ui/package.json`, `ui/pnpm-lock.yaml`, `ui/src/api.ts`, `ui/src/components/runs.tsx`, `scripts/`, `tests/`, Python packages (`git diff --quiet HEAD`) |
| pm rerun | T 219/219, tsc 0, G `ok`, `test_ui.py` 95 OK; served build `index-BCcQlJdO.js`, `index-Dx7t0gtX.css` |
| pm browser, Safari 27.0.1 | 1920x901 dark, live ledger copy: columns 134/64/151/55/449/66/85 px; 0 run ids split; 0 pieces between space, hyphen and slash split across lines (Result text and captions excluded, they clamp); no page scroll; table inside panel (`runs-probe2.js`) |
| pm browser, Edge | headless, dark and light, 640/705/712/720/740/768/800/900/1000/1100/1152/1440/1920 px at 100%, and 640-1920 at 200%: no page scroll, table inside panel, 0 run ids split; wide form (740-1100, 1440, 1920 at 100%) 0 mid-piece splits; below the runs container's 40rem (and every 200% case) the record restack shows, with only the visually hidden head reported. A 768 px case read at 6 s showed `refused`/`blocking` chips split in a 66 px Result column while `status` was still loading (project ids shown as keys); at 15 s with labels loaded it is clean (Result 115 px). Screenshot `shots/pm-f2-runs-fixed-dark-1920.png` |
| Full suite, mutations | not run per task (light gate); Task 13 runs both |
| Verdict | F2 closed in both engines; Safari by hand by the user still open |

## F3: the build did not match the approved mockup (2026-11-06 22:32 WIB to 2026-11-07 02:20 WIB)

| Item | Result |
| --- | --- |
| User | 22:32 "masih belum rapih, jauh dari mockup"; 22:36 Safari and Edge equal, both far from the approved mockup; 22:47 the build must match the approved mockup, the diff list is the pm's own work reference |
| pm error | the pm first sent the superseded `docs/design/r3-1-mockup.html` (artifact Cs5BRHCsuU18ppMbL8bYPc) instead of the approved `docs/design/r3-1-final.html` (artifact NCnyfj2s4eHzw1Nqxzsymy v4, 919 lines both, approved 2026-11-04 16:15 WIB), and judged F2 "closed" on breakage checks without a mockup comparison. No Task 1-12 gate compared the build with the approved mockup; QA used a 6-session, 4-run fixture |
| Diff list | `.devrun/r3-1/facts/mockup-diff.md` rows D1-D9 (top panel, strip, Floor, region heads, Needs you, Unanswered, runs, Competence, rail), Edge 1440 dark, mockup vs `f8f556e` on the live ledger copy |
| Runs (all kenari/deepseek-v4-1-flash, code-writer) | fix 3 `r-516aac0186e7` D1/D2/D4/D5/D6/D9, 158.1 min (launcher estimate recorded as 6000rp by a pm sed slip; intended 12000rp); fix 4 `r-e79a90aa5dbb` strip measure defect + D3/D7/D8, 13.8 min; fix 5 `r-69b99f4615a5` strip cell width, Needs you button, runs proportions, Competence evidenced rows, 7.5 min; fix 6 `r-d8539d0040a2` identity offset, content-driven columns, Floor filler, 3.7 min; fix 7 `r-4e84cb37f6cb` Time and Slice columns, 6.1 min; fix 8 `r-d81e40d86b01` label break points after `.`/`-`/`_`/`/` via `<wbr />` text pieces, 3.8 min. Stamps `run-start-t12f3`..`t12f8` touched before each launch |
| Cost | kenari week balance Rp146,688 before fix 3, Rp109,243 after fix 8: Rp37,445 for fixes 3-8 |
| Containment | all six `pass`; fix 7 one denied write (`diff` temp file in `/private/tmp`), blocked; others 0 denied; 0 unresolved |
| Defects the pm found between runs | fix 3: the strip measured once at mount before its element existed, width 0, all 54 cells in one row (`App.tsx` ~198); fix 4: "pendin"/"g" in 145-156 px cells, full-width Needs button, identity column 180 px with Result 500 px empty, Competence listing 10 actors under "4 of 10"; fix 5: identity block 19 px below the row top, identity 156 px at Safari 1280 with "deepsee"/"k", grey Floor filler; fix 6: Time 70 px ("not"/"run", "stack"/"docs"), "Slice,"/"phase" head; fix 7: `man.offboarding.request` split inside "request" in a 134 px cell |
| Unchanged | `ui/src/api.ts`, `ui/src/api-types.ts`, `ui/package.json`, `ui/pnpm-lock.yaml`, `scripts/`, `tests/`, Python packages (`git diff --quiet HEAD`); no `dangerouslySetInnerHTML`/`innerHTML` in `ui/src` |
| pm rerun after fix 8 | T 258/258, tsc 0, G `ok`, `test_ui.py` 95 OK |
| pm browser after fix 8 | Edge headless on the live ledger copy, 768 dark, 1152 dark, 1280 light, 1440 dark, 1920 light; Safari 27.0.1 at 1280 dark (`final-probe.js`): no page scroll anywhere; 0 word pieces of 4+ letters split across lines outside clamped text; runs columns Run 134, Slice/phase 112, identity 195-514 (widest from 1280), Result 144, Time 102 px; identity block on the row's top line; Floor ground equals the panel surface; strip 4-6 cells of 161-194 px plus the aggregate. Side by side with `r3-1-final.html` at 1440 dark and 1920 light: top panel, strip, Needs you, Unanswered, Floor, runs and Competence follow the mockup's form with real data |
| Data limits recorded, not gaps | Competence cells show the ledger status (proven tier, unproven, no evidence): the ledger has no FIT score in R3.1 scope, so no number and no weighting segment; the runs table lists the newest 50 real runs (mockup example 5), so the page is taller than the mockup |
| Verdict | F3 closed by the pm's comparison; the user's Safari look is the last open check |

## Code review 1 and fix 9

| Item | Result |
| --- | --- |
| Review 1 | `r-e66513f3f065`, Opus (claude-opus-5-5), isolated clone `/private/tmp/pm-t12r1/clone` at `745a9ad`, 6.6 min, `blocking`: B1 (an empty Floor dropped `hidden_dead_auto`, R11), B2 (a pending verdict without session evidence got no Floor room); minors m1-m9. Report `docs/reviews/r3-1-t12-review-1.md`. pm disposition: all accepted, fixed in this task |
| Fix 9 | `r-086b8c782f30`, kenari/deepseek-v4-1-flash, 4.3 min, `OK`; first launch `r-076ef217a2f8` refused by preflight P1 (`TMPDIR` on brief line 23), brief reworded, relaunched with log `t12-fix-9-run2.log`. 11/11 mutants killed. Containment `pass`, 0 denied. Committed `5957720` |
| pm rerun | T 267/267, tsc 0, G `ok`, `test_ui.py` 95 OK; Edge 768-1920 dark/light: no page scroll, 0 mid-word splits |
| Review 2 | `r-8f9b83f121bb`, Opus, clone `/private/tmp/pm-t12r2/clone` at `5957720`: running |

## Review 2, fix 10, and the §2.2 design review before review 3

| Item | Result |
| --- | --- |
| Review 2 | `r-8f9b83f121bb`, Opus, clone at `5957720`, 3.9 min, `blocking`: B3 (the Floor consumes the inbox read for rooms and its empty claim but never says when that read is loading or failed, R9/AC10); minors n1, n2 (source-text tests). Report `docs/reviews/r3-1-t12-review-2.md`. pm disposition: all accepted |
| Fix 10 | `r-aad63c8fbc77`, kenari/deepseek-v4-1-flash, 5.7 min, `OK`: Floor inbox annotation, `notRead` and `emptyBlocker` cover the Floor, rendered-markup tests (new test helper `ui/test/tsx-loader.mjs` using the installed Vite oxc transform), `ui/src/panels.tsx` deleted (user approved 2026-11-07 05:06 WIB). Containment `pass`, 3 denied writes (probe files in `/private/tmp`), blocked, 0 unresolved. pm rerun T 268/268, tsc 0, G `ok`, `test_ui.py` OK; Edge 768-1920 unchanged geometry. Committed `9308eed` |
| Review 3 routing | Opus refused by `claude-two-blocks` (`r-e66513f3f065`, `r-8f9b83f121bb`); Kimi K3 refused by seat policy (code-reviewer permits Opus, Sol, Terra, Sonnet, GLM); Sol and Terra: ChatGPT week 100% until 2026-11-08 08:51 WIB; the pm wrongly treated GLM as out of reviewer seats (decision 2026-10-17) and missed the user's later conditional permission (2026-10-25, 2026-10-31, 2026-11-06: GLM in reviewer seats when Sol/Terra are out or the wait is too long, with a bounded brief and pm re-check). Route taken: a third Opus round `r-d62b08c285dd` with `--override` naming this design review. pm correction: GLM with pm re-check was the route the user's decisions call for; the override was not needed |

### PM design review (§2.2), 2026-11-07 05:20 WIB

- Component: the Floor region's consumption of the inbox read (`ui/src/readability.ts` `buildFloor`/`floorRooms`, `ui/src/region-state.ts` Floor state and annotations).
- Findings: review 1 B2 (`745a9ad`: a pending verdict without session evidence got no room) and review 2 B3 (`5957720`: the Floor used the inbox for rooms and its empty claim without consumer treatment when the inbox was unread).
- Shared invariant: spec R9/AC10, a region that consumes a source shows that source's read state (loading, failed, not migrated) and never makes an empty or zero claim from an unread source; DESIGN.md Layout, a project holding a pending verdict has a room.
- Alternatives: (a) keep the Floor status-only and drop pending-only rooms: breaks the approved mockup's Floor (agent-orchestrator room, "Its verdict request is the one in Needs you") and the Needs you jump; (b) the Floor is a full inbox consumer, as Projects already is (annotation, `notRead`, `emptyBlocker`). Selected (b): it keeps the mockup and reuses the existing consumer mechanism instead of a new one.
- Required change: done in fix 10 (`9308eed`).
- Verifier and mutation evidence: pure tests for review 2 probes C (inbox loading), D (inbox failed, no data) and E (inbox failed, last read kept) plus `not_migrated`; mutants removing the Floor's inbox blocker and its annotation each fail (fix 10 report); review 3 re-runs probes C-E.

## Review 3 and Task 12 close

| Item | Result |
| --- | --- |
| Review 3 | `r-d62b08c285dd`, Opus, clone `/private/tmp/pm-t12r3/clone` at `9308eed`, 4.3 min, `OK` (user chose option C 2026-11-07 07:32 WIB: let the overridden Opus round finish). Report `docs/reviews/r3-1-t12-review-3.md`: B3, n1, n2 closed; probes C-E re-run; minors n3 (a `not_migrated` verdict read still lets the Floor claim "No rooms", annotated), n4 (Projects' empty claim waits only on status; pre-existing), n5 (loading Floor draws its footer under the skeleton; no fix required) |
| Dispositions | n3 and n4: fixed before release in the Task 13 first-pass fix round with F1 (rule: review findings fixed before merge). n5: no change (DESIGN.md allows; no zero shown) |
| Fixture gap for Task 13 QA | seed a run with a long one-line result, 50+ projects, a pending verdict asked by a dead default-named session, and an inbox read that is loading, failed and `not_migrated` |
| Smoke server | pm-owned `anjir serve` on port 7791 (ledger copy) stopped after this record |
| Task 12 | closed 2026-11-07 |

## AC12 Safari by hand: PASS

User 2026-11-07 05:05 WIB: "safari sudah sesuai mockup" (Safari 27.0.1, smoke server on the live ledger copy, build of `745a9ad`/`5957720`; fix 9 changes no visible form on this data).
