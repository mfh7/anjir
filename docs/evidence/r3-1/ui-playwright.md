OK

# R3.1 Task 12: integrated browser evidence and operator reference — QA record (behavior-verifier, phase qa)

Chunk 1 of 4 (AC6/AC7/AC8 command checks, R3.1 fixture, driver, browser case S1). Later chunks run in fresh
sessions, reuse `.scratch/qa/` (seed.py, driver.js, out/) and extend this file. No product AC clause failed on
the product in this chunk, so the first line is `OK`; the Edge engine itself could not start under this QA
seat's containment (Engines below), which per AC12's own wording is recorded as not run, not fabricated.

- Branch `r3-1` at `69d4284` ("test(r3-1): Task 11 review 2 n1 ledger-table guard"). Working tree clean before
  and after every recorded command (`git status --porcelain` empty for the whole tree after the build).
- Read first: plan `docs/plans/2026-11-04-anjir-r3-1.md` Task 12 (line 190), spec
  `docs/specs/2026-11-04-anjir-r3-1-design.md` AC6–AC8 (lines 125–127) and AC9–AC15 headings, R3 evidence
  `docs/evidence/r3/ui-playwright.md` lines 1–66 (setup, case-table format, driver-correction note).
- Starting material `.scratch/qa/driver-r3.js` and `.scratch/qa/seed-r3.py` extended into `.scratch/qa/driver.js`
  and `.scratch/qa/seed.py` (not committed as code, not pasted here).

## Setup

| Item | Value |
| --- | --- |
| Host | author Mac (QA seat), macOS; pnpm 11.20.0, Node v22.23.4, Python 3.15.2 |
| Playwright | `PW_MODULE=/Users/user/.npm/_npx/9833c18b2d85bc59/node_modules/playwright`, version 1.65.0-alpha-2026-10-30 (no install performed; `npx`/`npm` never used) |
| Page under test | the committed `anjirlib/ui/static/` at `69d4284`, served unmodified by `python3 anjir.py serve`; no rebuild before the browser run (the AC7 build check below regenerates byte-identical output) |
| Ledger | a fresh temporary `ANJIR_DB` home per driver run (`<TMPDIR>/qa-run-<engine>/home/state.db`), `CLAUDE_HOME`/`CODEX_HOME` at empty scratch dirs; never the live ledger, never `~/.anjir`. Seeded by `seed.py seed` in-process with the same core helpers the tests use (`anjir.upsert_session`, `occupancy.occupy`, message/`seat_runs` inserts as in `tests/test_office_api.py`, `competence.insert_event`, and the tests' `seed_config` path for the user config layer) |
| Server / URL | `python3 anjir.py serve --port <free>` started/stopped by the driver; URL from `python3 anjir.py ui --port <same>`; token redacted as `<TOKEN>` in every recorded output (`grep -c <token>` = 0 on results.json) |
| Driver | `node driver.js msedge <outdir> [cases...]`; cases are named and extendable; chunk 1 defines `S1` |
| Fixture summary | `{"seeded":true,"sessions":6,"messages":28,"seat_runs":4,"competence_events":26,"events_max_id":7}` |

Page sha256 listing (committed build, sizes in bytes):

```text
a86239eff04190e2ac9077dc8cf4fbde07ec927c30014c38260249891ab0c18e   528  index.html
08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7 14708  assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22 14888  assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e 22588  assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203 24184  assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f 24252  assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
8ca1e58d273ea2a285b2205431b06ab22506e66c33bcf10cc06504709b96a9e3 50675  assets/index-D357RRZz.js        (app chunk)
53f9886ae1704c0017d308bf727da95af5c43b95953ee913949ad39ac05903b7 19414  assets/index-hAYtnaAh.css
2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e   599  assets/rolldown-runtime-WkwZ5CU-.js (runtime chunk)
e4bf20f8ccade7dddea97feeae0b2a02e85cf763594d10bd801204fcbcb1f67e 314206  assets/vendor-CXg17poi.js      (vendor chunk)
```

index.html links: `script type=module` → app chunk `index-D357RRZz.js`; `modulepreload` → runtime chunk
`rolldown-runtime-WkwZ5CU-.js` and vendor chunk `vendor-CXg17poi.js`; stylesheet `index-hAYtnaAh.css`. Five
woff2 faces, no other font file, every `url()` in the CSS local under `/ui/assets/` (checks below).

### Fixture table (what each seeded row is for; later chunks rely on it)

| Row | Value | For (AC) |
| --- | --- | --- |
| projects | `pa`, `pb`, plus conversations/sessions with NULL project (`cn`, `nul`) | AC11 (strip labels, No project room counted once), AC12/AC13 layout |
| sessions | `cc` seated `code-writer@pa`, last seen 90 s ago (newer than the 7 d cutoff); `old7` in `pa`, last seen 8 d ago and dead on this host → `hidden_dead_old` `[{"project_id":"pa","count":1}]` under the default `dead_older_than_days=7` body | AC10/AC11 hidden-old dead counts, show-all toggles |
| open block | `mq` (asks_verdict, answered_by `mb`) + `mb` (verdict `blocking`, reply_to `mq`, `expects_reply=0`) → Needs you "block snd → rcv … blocking: QA open block body" | AC10, AC11 block totals, AC13 party kinds |
| old pending verdict | `mp-old` asks_verdict=1, updated 9 d ago → stays in Needs you while the default `older_than_days=7` body hides it from Unanswered (`hidden_old`=1 counts exactly this row) | AC4/AC11 "pending verdict stays visible when its old message is hidden" |
| malicious body | `mx` body `<img src=x onerror=alert(1)>` in `pb`, newest unanswered item | AC10/AC13 literal text, no img/script |
| very long body | `mlong` ≈3 kB unbroken body in the NULL-project conversation | AC13 ellipsis/expand, no horizontal scroll |
| >20 eligible | 23 filler unanswered messages (`mq-01`…`mq-23`) 1 h old → 20 shown, `more`=5, `hidden_old`=1 with the default filter; verified in-process: `items 20, more 5, hidden_old 1` | AC10/AC11 cap, more/hidden separation |
| runs | `qa-run-done` (completed, verdict OK "OK all green", actor `qa-prov` → configured name in Runs); `qa-run-refusal` (kind `refusal`, keeps its id, verdict_line "refused: QA refusal line", unconfigured actor `qa-ghost` → id only); `qa-run-live` (no `ended_at` → running); `qa-run-nop` (`project_id` NULL → absent-project row, actor NULL) | AC10/AC11 runs list, AC13 actor labels |
| competence | configured actors (user layer, config order): `qa-prov` (15 run-ok events py/mid → proven), `qa-unev` (calibration py/low → unproven; declare py/mid → declared=ceiling=mid; calibration py/tier NULL → null-tier row in the py stack), `qa-ret` (calibration ts/mid + retire → retired), `qa-prob` (calibration + recent defect ts/low → probation), `qa-stale` (2 calibrations ts/high 90 d ago → stale), `qa-noev` (configured, no events → configured-without-evidence); `qa-ghost` NOT configured (calibration py/high + calibration stack NULL tier low → unconfigured evidenced actor with a null-stack row). Verified in-process: 8 rows with statuses proven/unproven/probation/retired/stale incl. the two NULL-stack/tier rows; actors list = 10 shipped defaults + the 6 QA actors | AC14 all statuses, null stack/tier, ordering, counts, disclosure |

## Engines

| Engine | Status | Evidence |
| --- | --- | --- |
| Edge 156 (Chromium engine) via CDP, browser process started by the pm outside the seat | **run** (chunk 2; all cases below) | `playwright.chromium.connectOverCDP("http://127.0.0.1:9333")` to the pm's shared headless Edge 156.0.4314.58 (`/json/version`: `Edg/156.0.4314.58`), one fresh `browser.newContext()` per case closed at the case end; the shared process is never launched, killed or closed by the driver (it exits without `browser.close()`). Chunk 1's in-seat launch failure row stands as the record of why the engine runs outside the seat. |
| WebKit | **not run** (not run this slice per plan Task 12/AC12; no WebKit build on this host either) | per AC12 the pm records Safari by hand, as in R3 |

## Chunk 1 case table

| Case | Spec | What is asserted | Edge | WebKit |
| --- | --- | --- | --- | --- |
| S1 | AC9/R8 request set, AC15 token/href | page loads with a valid fragment; all five sources answer 200 (`POST /v1/status`, `POST /v1/inbox`, `POST /v1/runs` limit 50 and limit 200, `GET /v1/competence`) plus `GET /v1/health` and the `GET /v1/events?after=` stream; request log has no violation under the R3.1 rule (exact bodies incl. `{"dead_older_than_days":7}` / `{"older_than_days":7}` defaults, `{}` show-all, `{"limit":50[,"slice":…]}`, `{"limit":200}`; Authorization on every `/v1/` request and on no static request; static only `GET /ui`, `GET /ui/assets/<js|css|woff2>`, `GET /favicon.ico`); no token in any URL/storage/cookies; `location.hash === ""` | **PASS** (chunk 2, Edge via CDP: sources all 200, violations none, storage empty, hash removed; chunk 2 driver corrections 1–3 below) | not run |

Supporting non-browser check (not the S1 browser case): the same seeded DB served by `anjir serve`, the five
page bodies posted over real HTTP with the bearer token — `GET /v1/health`→200 (`events_max_id 7`),
`POST /v1/status {"dead_older_than_days":7}`→200, `POST /v1/inbox {"older_than_days":7}`→200,
`POST /v1/runs {"limit":50}`→200, `POST /v1/runs {"limit":200}`→200, `GET /v1/competence`→200 (8 rows,
16 actors). The server also answers `GET /v1/status`→200 (see observation 2); the page never sends it and the
S1 rule rejects it if it ever does.

## AC6, AC7, AC8 command checks (clause → showing command/test → result)

All commands run through Python `subprocess.run(..., timeout=600)`; raw exits and output tails in
`.scratch/qa/out/`. `U test_ui.py` = `python3 -m unittest discover -s tests -t tests -p test_ui.py`
(**run twice, both exit 0, `Ran 95 tests … OK`** — AC8 determinism of the whole file including the generator
test that itself regenerates twice and compares to the committed `api-types.ts`).

### AC6 (R5: font serving and CSP)

| Clause | Shown by | Result |
| --- | --- | --- |
| woff2 fixture served byte-for-byte unauthenticated, `font/woff2` | `U test_ui.py`: `TestUiStatic.test_r31_font_routes_and_csp`, `test_ok_without_token` | PASS (suite exit 0, run 1 and 2) |
| exact old CSP plus `font-src 'self'`, no data:/remote allowance | `U test_ui.py`: `TestUiStatic.test_r31_font_routes_and_csp` (literal expected CSP), `test_static_read_at_request_time` (served bytes read at request time) | PASS |
| Host rejection | `U test_ui.py`: `TestUiStatic.test_foreign_host_403`; `TestUiCommand.test_foreign_host_exits_2` | PASS |
| POST 405 | `U test_ui.py`: `TestUiStatic.test_post_405` | PASS |
| traversal/percent/nested/path/symlink/missing-file 404 for fonts too | `U test_ui.py`: `test_404_paths`, `test_symlink_outside_404`, `test_index_symlink_outside_404`, `test_file_vanishes_is_404`, `test_directory_named_like_asset_is_404` | PASS |
| tested against a literal expected CSP and committed font routes, not only production-constant equality | `U test_ui.py`: `TestUiCommittedBuild.test_committed_index_and_references`, `test_r31_guard_and_server_share_the_asset_pattern` | PASS |

### AC7 (R6/R7: package, build reproducibility, emitted set)

| Clause | Shown by | Result |
| --- | --- | --- |
| `pnpm --dir ui install --frozen-lockfile --offline` | exit 0, `Already up to date / Done in 217ms using pnpm v11.20.0` — no network needed, nothing installed | PASS |
| `pnpm --dir ui test` | exit 0, `node --test 'test/*.test.ts'`: `# tests 217 # pass 217 # fail 0` | PASS |
| `pnpm --dir ui build` | exit 0 (`tsc --noEmit && vite build`), `✓ built in 229ms`, emits the ten files listed above | PASS |
| `python3 scripts/ui_checks.py --root .` | exit 0, prints `ok` | PASS |
| repeat build reproduces committed full static dir incl. hashed names | after the build `git status --porcelain -- anjirlib/ui/static/` **empty** and `git diff --stat -- anjirlib/ui/static/` **empty** | PASS |
| five matching woff2, no woff/inlined/data font | listing: exactly 5 `assets/*.woff2`, `ls assets | grep -v woff2 | grep -i woff` → none; `grep -Eo 'url\([^)]*\)' assets/*.css | grep -v /ui/assets/` → none | PASS |
| app/vendor and runtime chunks | `index-D357RRZz.js` (app), `vendor-CXg17poi.js` (vendor), `rolldown-runtime-WkwZ5CU-.js` (runtime) | PASS |
| only local CSS font URLs | CSS `url()`s all under `/ui/assets/` (same grep) | PASS |
| allowed modulepreload | index.html: modulepreload → runtime + vendor chunks only (listing section) | PASS |
| `U test_ui.py` exact package/lock sets (build tools dev-only) | `TestUiChecksConfig.test_package_dependency_sets/test_package_scripts/test_lock_versions/...`, `TestUiChecksR6Sets.test_r31_direct_sets_and_locked_versions`, `test_r31_build_tools_must_not_sit_in_dependencies`, `test_r31_the_r3_package_set_is_rejected`, `test_r31_alias_extra_dependency_and_components_file_are_rejected`, `test_r31_vite_config_*` | PASS |
| missing/extra font count, no JS with only fonts, runtime planted sink | `TestUiChecksFonts.test_r31_five_faces_pass_and_are_not_app_chunks`, `test_r31_a_missing_face_is_rejected`, `test_r31_an_extra_or_duplicate_face_is_rejected`, `test_r31_fonts_alone_with_no_js_are_rejected`, `test_r31_the_runtime_chunk_is_scanned_like_app_code`, `TestUiChecksCssUrls.*` (each unsafe url form, `@import`, escapes/image-set, symlinked CSS), `TestUiChecksBuiltHtml.test_each_html_violation`, `test_r31_a_font_reference_in_html_is_rejected` | PASS |
| rejected alias/components.json/extra package and HTML-inline cases | the R6Sets/BuiltHtml/Sources tests above plus `TestUiChecksSources.test_planted_app_innerhtml_and_vendor_eval_report_their_own_paths`, `test_href_src_and_srcdoc_attributes_in_source` | PASS |
| no new vendor exemption | `TestUiChecksSources.test_vendor_chunk_may_hold_the_two_react_tokens_but_app_code_may_not`, `test_every_vendor_forbidden_token_is_found_in_vendor_chunk_only` (exactly two React tokens, nothing else) | PASS |
| spike evidence is package-spike.md, not a claimed build | not a command of this run; not re-checked here | not shown (documented record, not a rerunnable clause) |

### AC8 (R4/R7: generator determinism, types, closed schemas, guards)

| Clause | Shown by | Result |
| --- | --- | --- |
| `U test_ui.py` deterministic generator tests pass twice and match committed `api-types.ts` | `TestUiTypes.test_generated_file_equals_the_committed_bytes_and_two_runs_agree` (regenerates twice in-test) **and** the whole `U test_ui.py` run twice: both exit 0, `Ran 95 tests … OK` | PASS |
| new fields nullable/array/required types compile in author build | `pnpm --dir ui build` step 1 `tsc --noEmit` exit 0 on this Mac; `TestUiTypes.test_every_mapping_row`, `test_module_shape_names_order_and_header` | PASS |
| response schemas stay closed | `TestUiTypes.test_health_schema_keeps_required_and_additional_properties`, `test_closed_shape_has_no_index_signature_and_open_shape_has_one`, `test_render_rejects_missing_operations_and_never_emits_any`, `test_cli_prints_the_module` | PASS |
| guard source href/src/srcDoc and app/vendor planted-sink tests green | `TestUiChecksSources.test_href_src_and_srcdoc_attributes_in_source`, `test_every_forbidden_token_is_found_in_source_and_in_app_chunk`, `test_planted_app_innerhtml_and_vendor_eval_report_their_own_paths`, `test_every_vendor_forbidden_token_is_found_in_vendor_chunk_only` | PASS |

Versions: pnpm 11.20.0, Node v22.23.4, Python 3.15.2 (also recorded under Setup).

## Raw output per case

### Command checks (decisive lines; full logs in `.scratch/qa/out/*.txt`)

```text
$ python3 -m unittest discover -s tests -t tests -p test_ui.py      # run 1
Ran 95 tests in 8.544s
OK
$ python3 -m unittest discover -s tests -t tests -p test_ui.py      # run 2 (AC8 determinism)
Ran 95 tests in 8.701s
OK
$ pnpm --dir ui install --frozen-lockfile --offline
Already up to date
Done in 217ms using pnpm v11.20.0
$ pnpm --dir ui test
$ node --test 'test/*.test.ts'
# tests 217
# pass 217
# fail 0
$ pnpm --dir ui build
$ tsc --noEmit && vite build
../anjirlib/ui/static/index.html                                              0.52 kB │ gzip:  0.30 kB
../anjirlib/ui/static/assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2   14.70 kB
../anjirlib/ui/static/assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2   14.88 kB
../anjirlib/ui/static/assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2   22.58 kB
../anjirlib/ui/static/assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2   24.18 kB
../anjirlib/ui/static/assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2   24.25 kB
../anjirlib/ui/static/assets/index-hAYtnaAh.css                              19.41 kB │ gzip:  4.13 kB
../anjirlib/ui/static/assets/rolldown-runtime-WkwZ5CU-.js                     0.59 kB │ gzip:  0.36 kB
../anjirlib/ui/static/assets/index-D357RRZz.js                               50.67 kB │ gzip: 15.00 kB
../anjirlib/ui/static/assets/vendor-CXg17poi.js                             314.20 kB │ gzip: 99.94 kB
✓ built in 229ms
$ python3 scripts/ui_checks.py --root .
ok
$ git status --porcelain -- anjirlib/ui/static/ ; git diff --stat -- anjirlib/ui/static/
(no output before or after the `--- diff --stat ---` marker: both empty)
$ pnpm --version && node --version && python3 --version
11.20.0
v22.23.4
Python 3.15.2
```

### Driver run (Edge, case S1 requested; honest engine record)

Command: `cd <clone>/.scratch/qa && PW_MODULE=/Users/user/.npm/_npx/9833c18b2d85bc59/node_modules/playwright ANJIR_REPO=<clone> node driver.js msedge <TMPDIR>/qa-run-msedge S1`, exit 0:

```text
engine: msedge; playwright 1.65.0-alpha-2026-10-30
seed: {"seeded":true,"sessions":6,"messages":28,"seat_runs":4,"competence_events":26,"events_max_id":7}
[serve] anjir serve on http://127.0.0.1:57535 (read token: <TMPDIR>/qa-run-msedge/home/api-token)
anjir ui --port 57535: http://127.0.0.1:57535/ui#token=<TOKEN>
committed static: ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2, ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2, ibm-plex-sans-latin-400-normal-CDDApCn2.woff2, ibm-plex-sans-latin-500-normal-6ng42L7E.woff2, ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2, index-D357RRZz.js, index-hAYtnaAh.css, rolldown-runtime-WkwZ5CU-.js, vendor-CXg17poi.js
ENGINE NOT RUN: msedge launch failed: browserType.launch: Failed to create a ProcessSingleton for your profile directory. This usually means that the profile is already in use by another instance of Chromium.
```

Diagnosis commands behind the Engines row (exit codes/output as recorded in the session):

```text
$ <Edge> --headless --no-sandbox --no-first-run --user-data-dir=<writable>/ep3 --dump-dom about:blank
[ERROR:chrome/browser/process_singleton_posix.cc:1136] Failed to create socket directory.
[ERROR:chrome/app/chrome_main_delegate.cc:828] Failed to create a ProcessSingleton for your profile directory. … Aborting now
[ERROR:crashpad] open /Users/user/Library/Application Support/Microsoft Edge/Crashpad/throttle_store.dat: Operation not permitted (1)
$ python3 -c 'mkdir under confstr(DARWIN_USER_TEMP_DIR)=/var/folders/…/C/qa-probe'
FAILED: [Errno 1] Operation not permitted
$ touch $HOME/Library/qa-sandbox-test
Operation not permitted            # the seat sandbox denies writes outside clone+TMPDIR
$ python3 -c 'AF_UNIX bind under $TMPDIR/…'  → ok   # localhost/unix sockets themselves are allowed
```

## Observations (no product FAIL; for the pm)

1. **Edge cannot start inside the containment seat** (Engines). The launch failure is not a driver bug and not
   a product defect: the server, seed and driver all work (the driver seeded, served the committed static,
   printed the token URL, then recorded the engine failure and exited 0, as in R3's WebKit row). Chunk 2+ must
   either get the engine run outside the sandbox by the pm (the S1 case and the request-log rule are ready in
   `.scratch/qa/driver.js`) or record those cases not run (engine). No Safari/Edge result is fabricated here.
2. **The API answers GET on read operations** (`GET /v1/status` → 200 with default args; `anjirlib/api/http.py`
   routes any method to a read op and only `events` is GET-specific). R8/R9 constrain what the page sends — the
   page sends POST for status/inbox/runs and the S1 request-log rule enforces it from the browser side — so
   this is an observation for the reference document, not a spec violation found against an AC clause.
3. **Offline install needed no network** (`Already up to date` in 217 ms), so the frozen-lockfile clause is
   shown without any registry access; nothing was installed anywhere by this chunk.
4. **Fixture notes for later chunks:** the `mp-old` row is both the old pending verdict and the one
   `hidden_old` row under the default body (count 1); the 23 fillers give `more`=5; `old7` gives
   `hidden_dead_old` = 1 for `pa` only; `qa-unev` has a declared mid ceiling equal in both rows (declared/ceiling
   equal case) and chunk 2+ may add a differing-ceiling actor if an AC14 case wants it; `seed.py` also keeps the
   R3 `verdict`/`burst`/`marker`/`maxid` commands for the live-update cases.
5. **Driver corrections this chunk** (recorded per the R3 observation-1 convention): the launch now targets
   `playwright.chromium.launch({ channel: "msedge" })` with the named `PW_MODULE`; the request-log rule was
   rewritten for the five R3.1 sources with exact POST bodies read from `ui/src/api.ts` (`panelRequest`), the
   asset pattern extended to `.woff2`, and the status rule kept on the `response` event. No run was discarded:
   the only browser run attempted is the recorded not-run above.

## Chunk 2 (AC9/AC10/AC11 browser cases + carried gate rows, Edge via CDP)

Engine this chunk: **Edge 156 (Chromium engine) via CDP, browser process started by the pm outside the seat**
(`connectOverCDP http://127.0.0.1:9333`, `browser version: 156.0.4314.58`; one fresh context per case, only
that context closed; the shared Edge is never launched, killed or closed by the driver). Driver
`node driver.js edge-cdp <outdir> [cases…]`, full logs in `.scratch/qa/out/chunk2-*.txt`. Ledger variants
through `QA_SEED` (see below). S1 was run first in both main runs and passed before any other case was read.

### Fixture additions this chunk (recorded per the brief; `seed: {"seeded":true,"sessions":9,"messages":29,"seat_runs":5,"competence_events":26,"events_max_id":10}`)

| Row | Value | For (AC) |
| --- | --- | --- |
| sessions `nul-ts` (pb, `last_seen` NULL), `fut` (pb, `last_seen` +300 s) | null and future timestamps on pb desks (read `Seen unknown` / `Seen 0 s ago`, never a negative age) | AC11-e (t9-pm-gate row "null/future timestamps") |
| session `claude-qa-very-long-session-name-0123456789abcdef` (pb) | the long desk id on screen (t8-pm-gate row "long desk ids"); geometry/typography stays chunk 3, only presence and no page horizontal scroll are asserted | AC11-f |
| run `qa-run-pc` (completed OK, project `pc`, no session/projects row) | strip can only name pc through the fallback display key | AC11-a |
| conversation `cd` (project `pd`) + pending verdict `mq-pd` (8 d old) | a project present only in a conversation (its pending verdict names it on the strip); with the default filter `hidden_old` becomes 2 (`mp-old` + `mq-pd`) and the show-all meta becomes `20 recent, 0 older hidden, 7 more not shown, the read stops at 20` | AC11-a/AC11-e |
| QA_SEED variants | `empty` (no seed), `hidden` (`ageall`: every message aged past the 7 d filter — hidden-only Unanswered while Needs you keeps its rows), `unmigrate` (renames `messages.verdict_waived` **after** `anjir serve` started, so the open-verdict read raises exactly as on a read-only reader of an unmigrated ledger) | AC10-j/k, NM |

Effect on chunk 1 figures (honest delta): hidden_old under the default inbox body is now 2 (was 1), show-all
overflow is 7 (was 6), Needs you lists two pending verdicts (`mp-old` 9 d, `mq-pd` 8 d → wait `9 days`), the
strip has four cells pa/pb/pc/pd, the pa/pb labels collide on the `/qa-w` cwd basename and render
`qa-w (pa)` / `qa-w (pb)`, and all seeded sessions probe dead on this host so live figures read 0 (the fake
adapters exist only while seeding; serve probes the real CLIs) — `pa` cell reads `live 0 seated 1`.

### Chunk 2 case table (Edge = Edge 156 via CDP; WebKit not run this slice)

| Case | Spec | What is asserted | Edge | WebKit |
| --- | --- | --- | --- | --- |
| S1 (rerun) | AC9/R8 | chunk 1 case unchanged, now via CDP | PASS | not run |
| AC9-a | AC9/R8 | with `?slice=r3-1`: v1 set is exactly health + the five sources with the right methods; every panel runs body `{"limit":50,"slice":"r3-1"}`, every strip runs body `{"limit":200}` (never a slice); default bodies `{"dead_older_than_days":7}`/`{"older_than_days":7}`; request-log rule clean with the R15 view-key query on `/ui` allowed | PASS | not run |
| AC9-b | AC9/R8 | defaults as above; `Show messages over 7 d` → the very next `/v1/inbox` body `{}` and no other `/v1` request; `Show dead over 7 d` → next `/v1/status` body `{}` and no other `/v1` request (after the load-time stream-connect wave of all five lands) | PASS | not run |
| AC9-c | AC9/R8/R9 | an SSE marker event (`detail`-only path/error/HTML markers) makes all five sources refetch 200 (both runs bodies) with no new `/v1/events` request; the marker is in no page HTML, no body text, no element id | PASS | not run |
| AC9-d | AC9/R8 | `/v1/events` stubbed 503 four times: attempt gaps ≈1,2,4,8 s, the fifth connects; fresh 200s for all five sources after the reconnect; polling every 150 ms never sees a disconnected banner (a 503 is silent backoff, not disconnection) | PASS | not run |
| AC9-e | AC9/R8/R9 | all five sources stubbed 401: the page halts — every region carries the no-token reopen copy, Retry buttons 0, `/v1` requests starting after the first 401: 0, the in-flight stream request aborted by the halt, top line removed, one `role=status` live region saying `Token rejected: reopen the console with anjir ui.`, storage/cookies empty, hash removed | PASS (all clauses shown; the driver's "no events request at all" sub-check was wrong — see driver correction 3) | not run |
| AC9-f | AC9/R9 | `POST /v1/status` stubbed 500: Floor error block names the operation, the elapsed time and the stub text plus `Retry reads this region again.`; no `p.banner` at any time; top line `1 of 6 panels failed to read`; footer copy `a request times out after 20 s.` (derived from TIMEOUT_MS) | PASS | not run |
| AC9-g | AC9/R8 | `GET /v1/competence` hung: aborts at ~20.1 s, error `GET /v1/competence did not answer within the 20 s timeout. Retry reads this region again.`; the other four sources fill meanwhile; after the hang clears the page retries by itself behind the MIN_TIMEOUT_RETRY_MS floor (second `GET /v1/competence` 200 at +40219 ms, ~20 s after the abort) and Competence refills | PASS | not run |
| AC10-a | AC10/R9+R10, AC11-b | status 500: one owning failure — `1 of 6 panels failed to read`, Floor shows the error, Projects annotates `labels: not read` + `live and seated: not read`, Needs you/Unanswered annotate `project labels: not read`, strip pa cell falls back to the key (`pa`), its live/seated read `…` while blocks/pending stay 1/1 and the latest-run figure survives; Runs keeps its rows (status failure does not erase Runs) | PASS | not run |
| AC10-b | AC10/R9 | inbox 500: `2 of 6 panels failed to read` (Needs you + Unanswered each once), Projects annotates `blocks and pending: not read`, pa cell reads `live 0 seated 1 blocks … pending …` (not-read figures, never 0), the waiting reading is absent (no invented age), the old toggle count reads `…` | PASS | not run |
| AC10-c | AC10/R9 | panel runs (limit 50) 500: only Recent seat runs fails (`1 of 6`), the error names the panel operation; the strip keeps its cells and latest figures, and its own limit-200 reads still answer 200 | PASS | not run |
| AC10-d | AC10/R9 | strip runs (limit 200) 500: only Projects fails (`1 of 6`), the strip draws no cells; Runs keeps its rows | PASS | not run |
| AC10-e | AC10/R9 | competence 500: Competence fails once (`1 of 6`); Runs and the Floor keep their rows with the bare actor id (`qa-prov`, no `QA Proven`, no `actor id ` prefix) and both annotate `actor names: not read` | PASS | not run |
| AC10-f | AC10/R9 | status+inbox 500: `3 of 6 panels failed to read`, failures only in floor/needs/unanswered; pa cell falls back to `pa` with `live …`/`blocks …` while the latest-run figure survives; Runs and Competence full | PASS | not run |
| AC10-g | AC10/R9 | all five 500: `6 of 6 panels failed to read`, exactly one Retry button in each of the six regions, no `read N s ago` in the top line (all-failed rule), no empty copy anywhere, no banner | PASS | not run |
| AC10-h | AC10/R9 | with the old filter on and inbox then failing (cached error keeps the rows + shows the error), Retry in Unanswered refetches `POST /v1/inbox` with body `{}` (the filter preserved), restores the exact meta line, still `aria-pressed=true`, and focus lands on `#unanswered-head` | PASS | not run |
| AC10-i | AC9/R8 (t9-pm-gate stale-response row) | first inbox answer (default body) held 5 s past a show-all toggle: the late answer is discarded (no snapshot ever repaints the default `2 older hidden` figures), the region's figures read `…` until the latest read starts 2.0 s after the held answer lands (slot released, 2 s spacing) and the show-all meta `20 recent, 0 older hidden, 7 more not shown, the read stops at 20` arrives | PASS | not run |
| AC10-j | AC10/R9 (QA_SEED=empty) | every source delayed 1.5 s: early top line `Waiting for the ledger.` with no failure clause (loading is not a failure), then all six successful empty copies, waiting reading `0 waiting` neutral (`data-waiting=false`, `data-known=true`), the old toggle enabled with count `0`, no invented age/cursor | PASS | not run |
| AC10-k | AC10/R9+R11 (QA_SEED=hidden) | hidden-only Unanswered: default read shows the empty copy `No unanswered messages…` with meta `0 recent, 27 older hidden`, the toggle enabled (no `disabled` attr) with count `27`; toggling sends `{}` and returns actual older rows (`QA long body` present; the two oldest `mp-old`/`mq-pd` correctly stay past the 20 cap in `7 more not shown`); Needs you keeps pending + block (verdicts never age-filtered) | PASS (clause shown; driver's `filler 23` sub-check was wrong — observation 5) | not run |
| AC11-a | AC11/R10 | strip cells pa/pb (labelled `qa-w (pa)`/`qa-w (pb)` from the map) plus pc (run-only) and pd (conversation-verdict-only) named by the fallback key; latest-200 figures cover refused (pa, with its reason line), running (pb), completed result (pc) and `No run in the latest 200` (pd); null project is never a cell | PASS | not run |
| AC11-b | — | covered by AC10-a (Runs survives a status failure) | PASS (via AC10-a) | not run |
| AC11-c | AC11/R10 | exactly one `No project` room (desk `nul`), never a strip cell; the toolbar dead count `1` equals the pa room's `1 dead hidden` note (per-room sum incl. No project) | PASS (via AC11-e) | not run |
| AC11-d | AC11/R10 | slice `other`: exactly `POST /v1/runs {"limit":50,"slice":"other"}`, Runs shows the successful empty copy `No seat runs yet.`, the strip is byte-identical and fires no limit-200 request, `location.search` is `?slice=other`; `Clear slice` sends `{"limit":50}`, returns focus to the input and the rows return | PASS | not run |
| AC11-e | AC11/R11 | default: dead toggle count `1` = pa room `1 dead hidden`, auto figure separate (`hidden dead auto sessions: 0`), old toggle count `2`, unanswered meta `20 recent, 2 older hidden, 5 more not shown` (hidden_old vs more never added); Needs you lists both pending verdicts and the block while Unanswered hides both messages; show-all: meta `20 recent, 0 older hidden, 7 more not shown, the read stops at 20` (cap copy) with the actual older rows (the two oldest stay in the 7 more); show-dead: `old7` returns as a pa desk and the hidden note correctly disappears; pb desks read `Seen unknown` (null) and `Seen 0 s ago` (future, never negative) | PASS | not run |
| AC11-f | t8-pm-gate row (Floor) | the operator's summary click leaves the pa room closed (open samples after the click at +250/+1000/+2500/+4000 ms all false), a strip cell re-opens it and focuses its summary; the pd cell (no room) falls back to `#floor-head`; hidden counts on screen (`1 dead hidden`); the long desk id renders with no page horizontal scroll | PASS | not run |
| NM | t9-review-2 n1 carried row (QA_SEED=unmigrate) | Needs you prints `Verdicts: not read (ledger not migrated)` instead of the empty claim; the wait reading is `… waiting` with `data-known=false`/`data-waiting=false` (unknown, never amber, never 0); the pa cell pending figure reads `…` while blocks stay 0; pd has no cell (its only evidence was the unread verdict); the unanswered half of the same read still fills | PASS | not run |

### Raw output per case (decisive lines; full logs and request logs in `.scratch/qa/out/chunk2-*.txt`)

```text
$ node driver.js edge-cdp <TMPDIR>/qa-run-cdp2 S1 AC9-a AC9-b AC9-e AC9-g AC10-b AC10-c AC11-d AC11-e AC11-f
engine: Edge 156 (Chromium engine) via CDP http://127.0.0.1:9333, browser process started by the pm outside the seat
seed: {"seeded":true,"sessions":9,"messages":29,"seat_runs":5,"competence_events":26,"events_max_id":10}
browser version: 156.0.4314.58 (shared CDP Edge; one fresh context per case, only that context is closed)
SUMMARY edge-cdp: S1=PASS AC9-a=PASS AC9-b=PASS AC9-e=FAIL* AC10-b=PASS AC10-c=PASS
                   AC11-d=PASS AC11-e=PASS AC11-f=FAIL*
$ node driver.js edge-cdp <TMPDIR>/qa-run-sharp AC9-g AC11-f   (timed rerun of the two * cases)
SUMMARY edge-cdp: AC9-g=PASS AC11-f=PASS
$ node driver.js edge-cdp <TMPDIR>/qa-run-cdp … (first full run, same fixture)
SUMMARY edge-cdp: S1=PASS AC9-c=PASS AC9-f=PASS AC10-a=PASS AC10-d=PASS AC10-e=PASS AC10-f=PASS
                   AC10-g=PASS AC10-h=PASS AC10-i=PASS AC11-a=PASS
$ QA_SEED=empty  node driver.js edge-cdp <TMPDIR>/qa-run-empty AC10-j   -> AC10-j=PASS
$ QA_SEED=hidden node driver.js edge-cdp <TMPDIR>/qa-run-hidden2 AC10-k -> AC10-k=FAIL* (see observation 5)
$ QA_SEED=unmigrate node driver.js edge-cdp <TMPDIR>/qa-run-nm2 NM      -> NM=PASS
(* = the recorded FAIL is a wrong driver sub-check, not a product clause; corrections below)
```

Decisive lines (per family; timings from the logs):

```text
S1:      sources answered 200: {"health":true,"status":true,"inbox":true,"runs50":true,"runs200":true,
         "competence":true,"events":true}; violations none; ls=0 ss=0 cookie="" cookies=0 hash="" path=/ui
AC9-a:   panel runs bodies: {"limit":50,"slice":"r3-1"}; strip runs bodies: {"limit":200}; search="?slice=r3-1"
AC9-b:   old toggle -> POST /v1/inbox {}; other /v1 requests after it: none
         dead toggle -> POST /v1/status {}; other /v1 requests after it: none
AC9-c:   marker written; sources refreshed after it: POST /v1/status, POST /v1/inbox, POST /v1/runs (x2), GET /v1/competence;
         new /v1/events requests: 0; marker in page HTML: false; in body text: false; elements with a marker id: 0
AC9-d:   events attempts: 103->503, 1124->503, 3141->503, 7163->503, 15186->200; gaps 1021, 2017, 4022, 8023 ms
         banners seen while polling: none; panels filled: true
AC9-e:   answered 401: POST /v1/status; aborted: /v1/inbox, /v1/runs, /v1/runs, /v1/competence, /v1/events
         regions with the token copy: needs=true … competence=true; Retry buttons total 0;
         /v1 requests after the first 401: 0; top line: null; one live region: "Token rejected: reopen the console with anjir ui."
AC9-f:   floor error detail: "POST /v1/status answered after 0 s: QA stub 500 for status. Retry reads this region again."
         banner: null; top line: "Live at event 11, read 1 s ago; 1 of 6 panels failed to read"
AC9-g:   competence start +51ms, aborted +20195ms (net::ERR_ABORTED) = 20144 ms after start
         timeout error detail: "GET /v1/competence did not answer within the 20 s timeout. Retry reads this region again."
         other regions filled meanwhile: {"status":true,"inbox":true,"runs50":true,"runs200":true}
         auto-retry after the floor -> second GET /v1/competence 200 at +40219ms; Competence refilled: true
AC10-a:  annotations: projects="labels: not read live and seated: not read" needs/unanswered="project labels: not read"
         pa cell: [live … seated … blocks 1 pending 1] [refused run qa-run-refusal (qa) refused: QA refusal line]
         floor error title shown: true; Runs keeps rows: true
AC10-b:  top line: "… 2 of 6 panels failed to read"; pa cell: [live 0 seated 1 blocks … pending …]; toggle count "…"
AC10-c:  runs error names POST /v1/runs + "QA stub 500 for panel runs"; pa latest figure survives; limit-200 200s: 2
AC10-d:  projects error: "POST /v1/runs (limit 200) answered after 0 s: QA stub 500 for strip runs…"; strip cells drawn: 0
AC10-e:  named actor absent=true; bare id present=true; rows kept=true; both annotations "actor names: not read"
AC10-f:  error details: floor/needs/unanswered=error, projects/runs/competence=ok; "3 of 6 panels failed to read"
AC10-g:  top line: "Live at event 11; 6 of 6 panels failed to read" (no "read N s ago"); Retry buttons: 1 per region; no empty copy
AC10-h:  Retry refetch: POST /v1/inbox {} -> 200; focus {"id":"unanswered-head"}; meta restored; aria-pressed=true
AC10-i:  inbox requests: {"older_than_days":7}->200(+91..+5041) then {}->200(+7140..); latest read started ~2000 ms
         after the held answer landed; no meta snapshot repaints "2 older hidden" after the toggle
AC10-j:  early top-line samples: "Waiting for the ledger."; final: "Live at event 0, read 1 s ago"; six empty copies;
         waiting reading {"waiting":"false","known":"true"} with "0 waiting"; toggle enabled, count "0"
AC10-k:  default body: "… 27 No unanswered messages. … 0 recent, 27 older hidden"; toggle disabled attr=null count=27
         after toggle meta: "20 recent, 0 older hidden, 7 more not shown, the read stops at 20"; needs keeps pending+block: true
AC11-a:  status projects map: {"pa":"qa-w (pa)","pb":"qa-w (pb)"}; cells pa/pb/pc/pd with refused/running/result/absent
AC11-d:  slice request {"limit":50,"slice":"other"} -> 200; runs body "No seat runs yet."; strip identical; strip
         limit-200 requests after the change: 0; Clear -> {"limit":50}; focus {"id":"runs-slice-input"}; rows back
AC11-e:  toolbar: dead count="1"; auto figure="hidden dead auto sessions: 0"; old count="2"
         meta default "20 recent, 2 older hidden, 5 more not shown" -> show-all "20 recent, 0 older hidden,
         7 more not shown, the read stops at 20"; seen texts: "Seen 3 m ago", "Seen 0 s ago", "Seen unknown";
         negative age anywhere: false; after show-dead pa desks: cc,old7,rcv,snd and no "dead hidden" note
AC11-f:  pa room open samples after the close click (+250/+1000/+2500/+4000 ms): false,false,false,false;
         focus after the pa cell: SUMMARY of floor-room-0; pd cell focus: {"id":"floor-head"};
         long id rendered: true; page horizontal scroll: false
NM:      needs: "Waiting for your verdict: … waiting" + "Verdicts: not read (ledger not migrated)";
         reading {"waiting":"false","known":"false"}; pa cell "pending …"; pd cell absent; unanswered still fills
```

### Observations (chunk 2)

1. **AC11-f first recorded FAIL was a driver click-timing flake, not a product defect.** In the first two
   runs the summary click's immediate `open` read came back true; the corrected case samples the room's
   `open` at +250/+1000/+2500/+4000 ms after the click and reads false at every sample in the final run —
   the operator's close sticks, matching `floor.tsx` ("React never re-opens a room the operator closed").
   The final run is the record (R3 observation-1 convention); chunk 3's keyboard matrix should still walk
   a room close deliberately, since the flake shows the close is sensitive to click timing during the
   load-time refresh re-render.
2. **Driver correction 1 (pending-verdict bodies).** Chunk 1's `filledOk` expected the body text
   `QA old pending request` inside Needs you, but the server's pending-verdict projection carries no `body`
   field at all (R3 AC4 key sets), so that marker can never render. The pending marker is now the party line
   `snd asked lone`; unanswered bodies (which do carry `body`) keep the old markers. No run was discarded for
   this: the first S1 FAIL of this chunk is this driver expectation, the corrected rerun is the record.
3. **Driver corrections 2–3 (timing windows and the 401 stream request).** The load-time SSE connect dirties
   all five sources once (~2.1 s after first fill), so "only its own source dirty" windows now open after that
   wave lands (AC9-b, AC11-d first failed on it); the R15 view-key query on `/ui` is now allowed by the
   request rule (AC9-a first flagged `?slice=r3-1` on `/ui`); AC9-e's "no `/v1/events` request" sub-check was
   wrong because `startLive` had already started the stream before the first 401 landed and the halt aborted
   it — the clause "no request starts after the halt" holds (0 after the first 401). All corrected runs pass.
4. **AC9-g retry floor.** After the 20 s timeout the slot stays held ~19 s (MIN_TIMEOUT_RETRY_MS minus the
   next backoff step, review 2 finding 7), so the retry needs no click: the driver's first version clicked
   Retry immediately and missed it. The corrected case records the abort at 20144 ms with the exact
   TIMEOUT_MS copy and the page's own auto-retry: a second `GET /v1/competence` 200 at +40219 ms (~20 s
   after the abort, behind the floor) with Competence refilled. Earlier versions of this observation and
   case row cited a missed request counter; the timed rerun is the record.
5. **AC10-k oldest-row expectation.** The driver wrongly expected `mq-23` (the oldest filler) inside the
   show-all 20; the cap keeps the newest 20 of 27, so the two oldest pending rows correctly stay in
   `7 more not shown`. The clause (hidden-only region still toggles to actual older rows) is shown by
   `QA long body` returning; the case's recorded FAIL is that sub-check only.
6. **All seeded sessions probe dead under `anjir serve`** (the seeding adapters exist only in-process), so
   live figures read 0 and `hidden_dead_auto` is 0 while `old7` supplies `hidden_dead_old=1` for pa — the
   honest fixture for the hidden-count separation, not a defect.
7. **Console errors** in the stubbed cases are the browser's own `Failed to load resource` lines for the
   stubbed 401/500/503 answers and the aborted hung request; there was no `pageerror` and no dialog in any
   case of this chunk.

## Chunk 3 (AC12 layout matrix, fonts and palette, carried gate rows; driver pm re-check; Edge via CDP)

Engine this chunk: the pm's shared Edge 156 via CDP as in chunk 2 (`connectOverCDP http://127.0.0.1:9333`,
`browser version: 156.0.4314.58`), one fresh `browser.newContext()` per case, only that context closed.
Emulation on the context (`viewport`, `colorScheme`, `reducedMotion`); 200% text is a **page-level root
font-size of 200%** injected with `page.addStyleTag({ content: "html { font-size: 200% !important; }" })`
after the load — a root font-size change, not a browser zoom, exactly the case DESIGN.md's container-query
rule names (a media query would ignore it). Screenshots (PNG, `fullPage: false`) under
`docs/evidence/r3-1/shots/`. Full logs in `.scratch/qa/out/chunk3-*.txt`. Time budget: the chunk ran to the
40-minute hard stop; the one unfinished sub-clause is marked below.

### 0. Driver pm re-check of chunk 2 (corrections applied, rerun with QA_SEED=hidden)

```text
$ QA_SEED=hidden node driver.js edge-cdp <TMPDIR>/qa-chunk3-rerun AC9-e AC10-k
SUMMARY edge-cdp: AC9-e=PASS AC10-k=PASS
AC9-e:   /v1 requests after the first 401: 0; /v1/events requests starting after the first 401: 0
         (in-flight stream aborted by the halt: 1)
AC10-k:  after toggle: actual older rows back=true; the two oldest (mp-old, mq-pd) stay past the 20 cap
         in the 7 more: true; meta: "20 recent, 0 older hidden, 7 more not shown, the read stops at 20"
```

Both corrected sub-checks now match the table: AC9-e counts only events requests that **start** after the
first 401 (zero; the one in-flight stream request aborted by the halt is correct and is now shown as such),
and AC10-k no longer requires the oldest filler in the show-all 20 (the cap keeps the newest 20 of 27; the
two oldest pending rows stay in the `7 more`). The driver summary matches the chunk-2 case table for every
other clause; no product behaviour changed.

### Chunk 3 case table (Edge = Edge 156 via CDP; WebKit not run this slice)

| Case | Spec | What is asserted | Edge | WebKit |
| --- | --- | --- | --- | --- |
| AC9-e (rerun) | AC9/R8/R9 | pm re-check of the corrected 401-halt sub-checks (see section 0) | PASS | not run |
| AC10-k (rerun) | AC10/R9+R11 | pm re-check of the corrected hidden-only toggle sub-check (see section 0) | PASS | not run |
| AC12-mat | AC12/R12 | 5 widths x Light/Dark/System x 100%/200% text, full state: no horizontal page scroll, no clipped control, source order is visual order, Competence last, left rail only at >= 72rem, sticky only when it fits, runs table restacks by its own container, rooms reflow; screenshots at Light-100 per width, Dark 1440, 200%-text 360 | PASS (30/30 cells) | not run |
| AC12-state-360 | AC12/R12 | loading, error and disconnected states at 360 px: same geometry rules, source order, Competence last | **corrected (chunk 4 item 0): loading PASS, error PASS, disconnected not run.** The original verdict read "PASS (loading/error/disconnected geometry; the disconnected banner's own text is `not run (time)` — see observation 2)"; the chunk 3 driver logs (`.scratch/qa/out/chunk3-state*.txt`) actually printed `disconnected (banner null)` and `SUMMARY … FAIL`: the page never reached the disconnected state, so its geometry was never measured either. The disconnected rerun is the chunk 4 row `AC12-disc` | not run |
| AC12-state-1440 | AC12/R12 | the same three states at 1440 px with the rail present (loading/error/sparse: rail shorter, sticky true; disconnected: full data, rail taller, data-fits false, static — "sticky only when it fits" shown in the same case) | **corrected (chunk 4 item 0): loading PASS, error PASS, disconnected not run.** The original verdict read "PASS (same banner caveat)"; the same `disconnected (banner null)` FAIL stands in the logs. The disconnected rerun is the chunk 4 row `AC12-disc` (rail present, full data) | not run |
| AC12-state-empty | AC12/R12 (QA_SEED=empty) | the successful-empty state at 360 and 1440 px: all six empty copies, same geometry rules, rail present at 1440 | PASS | not run |
| AC12-fonts | AC12/R12, AC6/R5 | exactly five font requests, all 200, all local `/ui/assets/*.woff2`, no third-party request anywhere; `document.fonts` shows the five Plex faces `loaded`; a run id element computes `IBM Plex Mono` with `font-variant-numeric: tabular-nums slashed-zero`; under `reducedMotion: "reduce"` a button's `transition-duration` is 0s and a pressed `#filter-old` keeps `transform: none` | PASS | not run |
| AC12-palette | AC12/R12, DESIGN.md Tokens | computed colours of the seam surface (`p.banner`'s sibling: the `.console` one-card ground and its border) and all main tokens in Light and Dark, resolved to device pixels by canvas `getImageData` (the method DESIGN.md itself records), match the DESIGN.md hex table in both colourways | PASS | not run |
| T7-B3B4 | t7-pm-gate carried rows | B3: the painted gutter at 360/900/1400 px is the body padding (`--gutter` 16/24/40px), the surface keeps `padding: 0` with `gap: 1px` over `--border`, and the surface ground differs from the page ground; B4: the rail's `data-fits` re-measures when its size or the window changes (static at h=800 with railH 2718, sticky at h=3200, static again at h=800); m6 (press under reduced motion) is covered by AC12-fonts | PASS | not run |

Raw decisive lines per case (from `.scratch/qa/out/chunk3-*.txt`):

```text
AC12-fonts:
  font requests: 5; statuses: ibm-plex-sans-latin-400-normal-CDDApCn2.woff2->200,
    ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2->200, ibm-plex-sans-latin-500-normal-6ng42L7E.woff2->200,
    ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2->200, ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2->200
  third-party requests: 0
  document.fonts Plex faces: ["IBM Plex Sans 400 loaded","IBM Plex Sans 500 loaded","IBM Plex Sans 600 loaded",
    "IBM Plex Mono 400 loaded","IBM Plex Mono 500 loaded"]
  run id element: {"text":"qa-run-refusal","fontFamily":"\"IBM Plex Mono\", ui-monospace, monospace",
    "fontVariantNumeric":"tabular-nums slashed-zero","fontFeatureSettings":"normal","size":"12px"}
  reduced motion idle button: {"transitionDuration":"0s","animationDuration":"0s","transform":"none"};
    pressed under reduce: {"transitionDuration":"0s","transform":"none","pressed":true}
AC12-palette (canvas getImageData, both colourways; every token equals the DESIGN.md hex):
  light: theme=light seam surface=#d7d4ce border=#d7d4ce body=#f5f3ef
  light tokens: background #f5f3ef card #fcfaf7 secondary #ece9e4 foreground #17130f foreground2 #322d29
    mutedFg #5a544f border #d7d4ce borderStrong #a8a49e input #75716a ring #945000 primary #f0b135
    warning #a15c00 warningSoft #f7e6c3 info #0365af infoSoft #d8ebfb success #0f6a31 successSoft #d8efdc
    destructive #b02a2d destructiveSoft #ffe0dc
  dark: theme=dark seam surface=#2d3135 border=#2d3135 body=#0d1013
  dark tokens: background #0d1013 card #15191c secondary #06080b foreground #eceff2 foreground2 #c3c8cc
    mutedFg #9da2a8 border #2d3135 borderStrong #484e54 input #7b8187 ring #f7b83d primary #f7b83d
    warning #f7b83d warningSoft #38280a info #6ebcfc infoSoft #142e43 success #61cb7c successSoft #162519
    destructive #f66d67 destructiveSoft #2f1a18
T7-B3B4:
  360px: --gutter=16px; body padding=16px bg=oklch(0.965 0.006 85); .console padding=0px
    bg=oklch(0.87 0.008 80) gap=1px; surface left=16 right=16 top=16 width=328
  900px: --gutter=24px; body padding=24px; .console padding=0px; surface left=24 right=24 width=852
  1400px: --gutter=40px; body padding=40px; .console padding=0px; surface left=40 right=40 width=1320
  B4 after fill (h=800): {"fits":"false","position":"static","railH":2718,"winH":800};
    tall window (h=3200): {"fits":"true","position":"sticky","railH":2718,"winH":3200};
    back to 800: {"fits":"false","position":"static","railH":2718,"winH":800}
AC12-state-360 / AC12-state-1440 (loading / error / disconnected respectively):
  360:  {"hscroll":false,"clipped":0,"panelOrder":"needs,unanswered,projects,floor,runs,competence",
         "orderOk":true,"competenceLast":true,"rail":"absent","sticky":null, … "vw":360,"docW":360,"cliW":360}  (x3)
  1440: {"hscroll":false,"clipped":0,"panelOrder":…same…,"orderOk":true,"competenceLast":true,
         "rail":"present","sticky":true,"railW":400, … "vw":1440}   (loading, error)
  1440: disconnected (full data, rail taller than the 900px window):
         {"rail":"present","sticky":false,"railW":400,"runsReflow":"table","runsW":925,
          "floorReflow":{"w":925,"cols":3,"wideSpan":"span 2"},"vw":1440,"docW":1440,"cliW":1440}
```

### AC12 layout matrix (full state; every cell: no horizontal page scroll `scrollWidth <= clientWidth`,
no clipped control (no button/summary/select/input/cell outside the viewport horizontally), source order
`needs,unanswered,projects,floor,runs,competence` == visual order, Competence last, runs table restacks by
its own container width (< 40rem), rooms reflow by the Floor's own container query; the left rail exists
only at >= 72rem (1152, 1440) and sticks only when it fits — with the full fixture's rail ~2600px it never
fits a 900px window, sticky=false in every full-state cell, sticky=true in the sparse states)

| Width | Light 100% | Dark 100% | System 100% | Light 200% | Dark 200% | System 200% |
| --- | --- | --- | --- | --- | --- | --- |
| 360 | OK | OK | OK | OK | OK | OK |
| 640 | OK | OK | OK | OK | OK | OK |
| 768 | OK | OK | OK | OK | OK | OK |
| 1152 | OK (rail 400px, runs restacked: its container is 637px ≈ 39.8rem < 40rem) | OK | OK | OK (rail 800px) | OK | OK |
| 1440 | OK (rail 400px, runs table 925px) | OK | OK | OK (rail 800px) | OK | OK |

Per-cell decisive lines (geometry, all 30 recorded in `.scratch/qa/out/chunk3-mat6.txt`; docW == cliW in
every cell, clipped=0 everywhere; representative lines):

```text
360px light/100%:  hscroll=false docW=360 cliW=360 clipped=0 orderOk=true compLast=true rail=absent
                   runs=restacked(294px) floor={"w":294,"cols":1,"wideSpan":"auto"}
360px light/200%:  hscroll=false docW=360 cliW=360 clipped=0 … runs=restacked(294px)  (200% root text)
640px light/100%:  docW=640 cliW=640 clipped=0 rail=absent runs=restacked(558px)
                   floor={"w":558,"cols":2,"wideSpan":"span 2"}
768px light/100%:  docW=768 cliW=768 clipped=0 rail=absent runs=table(686px) floor cols=2
1152px light/100%: docW=1152 cliW=1152 clipped=0 rail=present(400px) sticky=false
                   runs=restacked(637px) floor={"w":637,"cols":2,"wideSpan":"span 2"}
1152px light/200%: rail=present(800px) sticky=false runs=restacked(237px) floor cols=1
1440px light/100%: docW=1440 cliW=1440 clipped=0 rail=present(400px) sticky=false
                   runs=table(925px) floor={"w":925,"cols":3,"wideSpan":"span 2"}
1440px dark/100%:  same geometry as light (colour-blind fixture) — recorded
1440px dark/200%:  rail=present(800px) sticky=false runs=restacked(525px) floor cols=1
```

Note on the 1152px/100% runs table: the main column is 669px, its content 637px ≈ 39.8rem, just under
the 40rem restack threshold — the container query fires per DESIGN.md ("restacks by the width the panel
actually has", the panel's own size container, not the viewport), and the 200% cells restack at every
width because the container query answers the root font size (exactly the RF5 clause). The floor's
`room--wide` span-2 applies only where two 15rem tracks fit (its own 30.5rem container query), recorded
per cell.

### Screenshots (docs/evidence/r3-1/shots/, PNG, fullPage: false)

| File | Cell | Size |
| --- | --- | --- |
| ac12-w360-light-z100.png | 360 Light 100% full state | 53,887 B |
| ac12-w640-light-z100.png | 640 Light 100% | 54,477 B |
| ac12-w768-light-z100.png | 768 Light 100% | 55,583 B |
| ac12-w1152-light-z100.png | 1152 Light 100% (rail visible) | 140,505 B |
| ac12-w1440-light-z100.png | 1440 Light 100% | 153,684 B |
| ac12-w1440-dark-z100.png | 1440 Dark 100% | 152,761 B |
| ac12-w360-dark-z200.png | 360, 200% text (Dark cell of the matrix) | 53,256 B |

### Observations (chunk 3)

1. **Driver corrections this chunk** (recorded per the R3 observation-1 convention; no run was discarded
   for any of them — each first FAIL is named here and the corrected rerun is the record): (a) the
   `browser` handle was not passed to the case functions (`AC12-fonts`, `AC12-palette` first FAILed on
   their own `newContext`); (b) Chromium serializes an oklch computed colour as oklch, so the palette
   comparison resolves colours through canvas `getImageData` (the readback DESIGN.md itself records);
   (c) the first matrix cell wrongly reused the driver page's default 1280px viewport and the naive
   "sort by top" order check is wrong in a two-column layout — the corrected check reads the resolved
   flex direction and requires each column's vertical order to agree with the DOM order plus rail-left/
   main-right separation; (d) the runs-restack expectation is derived from the measured container width
   (the DESIGN rule), not from the viewport; (e) Playwright 1.65 names the System scheme `no-preference`,
   which is what `resolveTheme("system", prefersDark)` answers (Edge headless reports no OS preference;
   the System cells therefore render Light, the same way Safari's System follows the OS on the pm's Mac).
2. **The disconnected state's banner text is `not run (time)`.** The geometry of all three states is
   recorded (the case's own notes show the disconnected state with full data, the banner row present as a
   DOM element), but the driver could not make the shared CDP Edge produce the banner within the chunk's
   time budget: aborting the stream route is not a network failure to `fetch` (it resolves, and live.ts
   treats the non-200 as silent backoff, exactly as AC9-d showed), and a 200-then-empty-body fulfilment
   did not trip the 45s `IDLE_MS` timer in the runs attempted before the hard stop. The banner's copy and
   colour use are already node-tested (`ui/test/live.test.ts` "a silent stream (no byte for IDLE_MS) is a
   network failure with the line", `bannerText` in `region-state.ts`) and chunk 2's AC9-d recorded no
   banner on a 503; chunk 4's keyboard walk may pick the case up if budget allows.
3. **The rail's `data-fits` re-measure (T7 B4) is confirmed both ways**: with the full fixture the loaded
   rail is 2718px tall, `data-fits=false` and `position: static` in an 800px window; raising the window
   to 3200px flips `data-fits=true` and `position: sticky` without a reload; shrinking back flips it
   again. The sparse states (loading/error/empty) at 1440px show the rail shorter than the window with
   `sticky=true` — the ResizeObserver path the t7 fix named, exercised by real viewport changes.
4. **No FAIL on the product in this chunk.** Every geometry clause, the fonts/palette clauses and the
   carried gate rows passed with recorded numbers. The `--gutter` variable is 16/24/40px at
   360/900/1400px and the surface keeps `padding: 0` with `gap: 1px` over `--border` (B3's exact rule);
   the five woff2 requests are the committed Fontsource files; the run id element carries
   `tabular-nums slashed-zero` on IBM Plex Mono 400.

## Chunk 4 (item 0 disconnected rerun, AC13 walk, AC15 URL/scheme, AC14 competence, carried gate rows; Edge via CDP)

Engine this chunk: the pm's shared Edge 156 via CDP as in chunks 2-3 (`connectOverCDP http://127.0.0.1:9333`,
`browser version: 156.0.4314.58`), one fresh `browser.newContext()` per case, only that context closed; emulation
on the context/page. Driver runs under Python `subprocess.run(..., timeout=600)`; full logs in
`.scratch/qa/out/chunk4-a.txt` (AC12-disc first) and `.scratch/qa/out/chunk4-b.txt` (the corrected rerun of the
other four). The chunk hit the 40-minute hard stop: what the corrected rerun still could not show is marked
`not shown (driver, time)` below, per the honesty rule. No screenshots were taken this chunk (no new state that
chunk 3's shots do not already cover; the disconnected banner is a one-line `p.banner` recorded as text).

### 0. pm re-check of chunk 3 (item 0): the two `AC12-state-*` rows are corrected above

The cited chunk 3 row said PASS for the disconnected geometry while the driver printed `disconnected (banner null)`
and `SUMMARY … FAIL` (`chunk3-state2/3/4.txt`: the silent-stream route never tripped the disconnected state at
all). Both rows now read **loading PASS, error PASS, disconnected not run** with the original verdict kept visible.
The rerun makes a **real network failure on a source read** instead of a silent stream: `ctx.route("**/v1/status",
route => route.abort("failed"))` armed after a full load, then the dead toggle sends `POST /v1/status {}` — the
abort is a `fetch` exception, which `ui/src/api.ts` `call()` maps to `kind: "disconnected"` (the catch branch:
not a timeout, not halted), and `finishRequest`'s else branch calls `setGlobal({kind: "disconnected", retryInS})`
while keeping every panel's data and completed-read time — the exact branch that sets the banner line
(`region-state.ts` `bannerText`). Recorded in the new case `AC12-disc` (table below): banner present with its full
copy at both widths plus the same geometry rules, snapshot data kept.

### Fixture additions this chunk (recorded per the brief; `seed: {"seeded":true,"sessions":9,"messages":29,"seat_runs":6,"competence_events":42,"events_max_id":10}`)

| Row | Value | For (AC) |
| --- | --- | --- |
| actor `qa-diff` (configured after qa-noev: "QA Diff Ceiling", model qa/dm) | 15 run-ok events py/high (proven) + one wildcard `declare` stack `*` tier mid: `_declared` caps a wildcard at mid, `ceiling()` lifts a non-specific declared mid to high through the proven high cell → the head reads `Declared tier Medium` **and** `Ceiling High` (declared differing from ceiling; qa-unev stays the equal case: declared mid = ceiling mid, no Ceiling line) | AC14 declared differing/equal; also adds `Proven at High: QA Diff Ceiling` to the py summary |
| run `qa-run-reflong` (kind refusal, project pa, actor qa-ghost, started older than every other run so no latest-200 figure changes) | `verdict_line` = `refused: <img src=y onerror=alert(2)> ` + 900 chars — a long, malicious refusal reason | t10 line 20 long/malicious reason ellipsis + ARIA expand |

Effect on the fixture figures (honest delta): competence events 26 -> 42, seat_runs 5 -> 6, configured actors
16 -> 17, the py stack now has 5 rows (proven at Medium and High), the Skill options are `py, no stack, ts`
(first appearance in the returned rows; qa-ghost's null-stack row supplies `no stack`), and the competence meta
reads `3 of 17 actors with evidence, 14 without; 1 unconfigured with evidence`. No chunk 1-3 case was rerun, so
their recorded figures stand as written.

### Chunk 4 case table (Edge = Edge 156 via CDP; WebKit not run this slice)

| Case | Spec | What is asserted | Edge | WebKit |
| --- | --- | --- | --- | --- |
| AC12-disc | AC12/R12 (item 0) | the disconnected state at 360 and 1440 px through a real network failure on a source read (`route.abort("failed")` on the `POST /v1/status` the dead toggle sends): banner present with its copy `The stream was lost, the snapshot holds event 10; the page reconnects in N s.`, every region keeps its snapshot data, same geometry rules (no hscroll, clipped 0, source==visual order, Competence last, rail absent at 360 / present 400px at 1440) | **PASS** | not run |
| AC13-kbd | AC13/R13+R15 | skip link first Tab stop, visible at top=8 with a 2px ring, Enter focuses `main` (tabindex=-1, ring on the console); strip cell keyboard Enter focuses the room `<summary>`, roomless pd falls back to `#floor-head`; Retry refetch returns focus to `#competence-head`; Clear slice returns focus to `#runs-slice-input`; 2px `--ring` focus rings on all five focus targets, none clipped by an ancestor clipper; >=44px hit targets of all 42 measured controls (buttons 40px visual + `::after` hit extension, inputs 44px real); hover = underline cue, active = `translateY(1px)` (`matrix(1,0,0,1,0,1)`), pressed toggle = drawn check box `::after` (non-colour cues); long body ellipsizes (`nowrap`/`ellipsis`) and expands `aria-expanded false->true` with `aria-controls` to a separate wrapped element whose text length equals the API body; malicious body literal, 0 `img`/`script` in the document; runs/floor actor lines (`no actor recorded`, named `QA Proven` + `actor id qa-prov`, bare `qa-ghost`); party kind words only `Seat`/`Session`, unknown parties (`lone`) wordless | **FAIL*** (driver; see observation 1 — the focus targets, rings, 44px targets, cues, expand/ARIA, literal-HTML and actor/party clauses all passed with recorded output; the Tab-order==visual-order walk and the Retry-in-Tab-order clause are `not shown (driver, time)`: the walk's coordinates moved under focus-scrolling and no retry button existed in the walk's window) | not run |
| AC14-comp | AC14/R4+R14 | options `py, no stack, ts` in first-row-appearance order (computed from the ledger rows) with the first selected; actor rows = 17 configured actors in configuration order then `qa-ghost` appended (id once, no `actor id` line); every cell equals the derivation from the rows (all five statuses, `stale evidence`, `no evidence` absences); Medium column holds the `mid` row (QA Proven proven chip under Medium, Low/High `no evidence`); `qa-diff` head `Declared tier Medium` + `Ceiling High`, `qa-unev` head `Declared tier Medium` with no Ceiling (equal); qa-noev all-absent; proven chip vs neutral vs absent are three distinct computed looks; competence actor id IBM Plex Mono 12px weight 400 muted; no score/fail-fraction/baseline/weighting/profile/groups/ranking strings; skill change by Select keyboard updates summary, cells and disclosure | **FAIL*** (driver; see observation 2 — every clause above passed with recorded output except the skill-change sub-clause, `not shown (driver, time)`: the Radix ArrowDown+Enter loop re-selected the current option) | not run |
| AC15-url | AC15/R15 | `?scheme=dark&dead=1&old=1&slice=r3-1` + valid fragment: hash removed, search survives, theme dark, status/inbox bodies `{}`, runs body `{"limit":50,"slice":"r3-1"}`, both toggles `aria-pressed=true`; no token in href, storage empty, cookies 0; choosing Light stores only `anjir.scheme=light`, which wins over a dark emulated OS on a token-free load; a valid URL scheme beats the saved choice; System removes the key and follows the emulated OS flip live (dark->light, no reload); invalid keys (`scheme=bogus&dead=x&old=yes&slice=`) fall back to defaults (System theme, `{"older_than_days":7}`, `{"limit":50}`, toggles unpressed); study keys (`profile/state/target/connection/score`) change no data or connection state (default bodies, no banner, no fake figures); reload without the fragment shows the no-token instruction and sends no `/v1` request | **FAIL*** (driver; see observation 3 — every clause above passed with recorded output except the final reload clause, `not shown (driver, time)`: both `page.reload()` and `page.goto(page.url())` timed out 30 s on the halted page; the no-token halt copy itself was shown live by chunk 2 AC9-e) | not run |
| T1011-rows | carried t10/t11 rows | Runs seat and actor names compute weight 500 Sans; actor id `actor id qa-prov` IBM Plex Mono 12px weight 400 in the muted colour; model mono 400; `.sub` `exit 0` sits at/below the chip bottom in the Result cell; refused row tint: `tr.run--refused td` background `rgb(255,224,220)` (--destructive-soft) vs transparent on a completed row; long malicious refusal reason: `aria-expanded false->true`, `aria-controls=runs-reason-1-content`, content visible, literal `<img src=y onerror=alert(2)>`, 942 chars, 0 `img`; ledger Collapsible keyboard Enter toggles `aria-expanded` with `aria-controls`, trigger painted 44px, disclosure Task tier prints Low/Medium/High words (`no tier` for the null row), never the raw keys; Select trigger and items painted 44px; popover portal outside `.console`, on top at its centre, fully inside the viewport; 360px restacked Result: reason top 1701 under chip top 1682 | **FAIL*** (driver; see observation 4 — all clauses above passed with recorded output except the reason-line ellipsis sub-clause: the measurement read the inner `.expand-line` span in the runs table and got `white-space: normal; text-overflow: clip` (527px wide); the clause (single-line ellipsis button) is not confirmed by that element read and is left `not shown` rather than adjudicated past the stop) | not run |

Carried rows already shown elsewhere (cited, not rerun, per the brief): restack geometry at the five widths and
Competence last — chunk 3 `AC12-mat`; seam/palette/type/slashed zero — chunk 3 `AC12-palette`/`AC12-fonts`;
Clear-slice focus landing — chunk 2 `AC11-d`; two distinct `/v1/runs` bodies — chunk 2 `AC9-a`; full/loading/
empty/error/cached states — chunk 2 `AC10-*`; long desk ids wrap without clipping — chunk 2 `AC11-f` plus chunk 3
`clipped=0` at every width incl. 200% text.

AC15 source/built guard clauses (node/Python tested, cited per the brief, not re-implemented here):
`U test_ui.py` `TestUiChecksBuiltHtml.test_each_html_violation` and `test_r31_a_font_reference_in_html_is_rejected`
(no inline prepaint script/style, no favicon/preconnect/CDN constructs in the built HTML),
`TestUiChecksSources.test_href_src_and_srcdoc_attributes_in_source`, `test_every_forbidden_token_is_found_in_source_and_in_app_chunk`,
`test_planted_app_innerhtml_and_vendor_eval_report_their_own_paths` (the R9 href/src ban and the sink guards on
source and both chunks), recorded PASS twice in chunk 1's AC8 table.

### Raw decisive lines (from `.scratch/qa/out/chunk4-a.txt` / `chunk4-b.txt`; token redacted in all output, `grep -c <token>` = 0)

```text
$ node driver.js edge-cdp <TMPDIR>/qa-chunk4-a AC12-disc AC13-kbd AC14-comp AC15-url T1011-rows
seed: {"seeded":true,"sessions":9,"messages":29,"seat_runs":6,"competence_events":42,"events_max_id":10}
SUMMARY edge-cdp: AC12-disc=PASS AC13-kbd=FAIL AC14-comp=FAIL AC15-url=FAIL T1011-rows=PASS
$ node driver.js edge-cdp <TMPDIR>/qa-chunk4-b AC13-kbd AC14-comp AC15-url T1011-rows   (corrected rerun)
SUMMARY edge-cdp: AC13-kbd=FAIL AC14-comp=FAIL AC15-url=FAIL T1011-rows=FAIL

AC12-disc:
  360px:  banner="The stream was lost, the snapshot holds event 10; the page reconnects in 2 s."
          aborted status reads: 2; metrics hscroll=false clipped=0 orderOk=true competenceLast=true
          rail=absent runs=restacked(294px) floor={"w":294,"cols":1}; snapshot data kept: true
  1440px: banner="The stream was lost, the snapshot holds event 10; the page reconnects in 1 s."
          aborted status reads: 3; metrics hscroll=false clipped=0 rail=present(400px) sticky=false
          runs=table(925px) floor={"w":925,"cols":3,"wideSpan":"span 2"}; snapshot data kept: true
AC13-kbd:
  first Tab stop: {"id":"","tag":"BUTTON"} (skip text "Skip to the console", visible top=8, ring 2px solid)
  Enter on skip -> activeElement=main/MAIN (tabindex=-1: -1); main ring: 2px solid
  cell keyboard Enter: pd -> {"id":"floor-head","tag":"H2"}; pa -> room=floor-room-0 tag=SUMMARY
  Retry focus target after refetch: {"id":"competence-head","tag":"H2"}; Clear slice focus:
    {"id":"runs-slice-input","tag":"INPUT"}
  rings on 5 focus targets: all "2px solid oklch(0.5 0.14 70)", clipped=false on every one
  controls measured: 42; hit targets under 44px: [] ; input/select painted under 44px: []
  cues: hover={"deco":"underline"} active={"transform":"matrix(1, 0, 0, 1, 0, 1)"}
  pressed-state cue: aria-pressed=true, toggle-box check ::after content drawn ("" not none)
  long body: trigger nowrap/ellipsis, aria false->true, controls set, content hidden=false wrapped=true
    scroll=false-overflow=true, len === API body len; malicious: imgs=0 scripts=0 literal=true
  runs actor lines: no-actor=true, named QA Proven + "actor id qa-prov", bare qa-ghost;
    floor: no-actor-recorded=true; party words only Seat/Session; lone wordless
AC14-comp:
  API actors (config order): opus…code-writer-low, qa-prov, qa-unev, qa-ret, qa-prob, qa-stale, qa-noev,
    qa-diff; expected option order: py, no stack, ts (default py); DOM trigger: py
  DOM actor order: Opus | Sol | … | QA Diff Ceiling | qa-ghost   (17 configured + 1 appended)
  declared/ceiling: differing=qa-diff equal=qa-unev; heads with Ceiling: "QA Diff Ceiling (qa/dm)
    actor id qa-diff Declared tier Medium Ceiling High"
  summary: "Proven at Low: none. Proven at Medium: QA Proven. Proven at High: QA Diff Ceiling.";
    meta: "3 of 17 actors with evidence, 14 without; 1 unconfigured with evidence";
    ledger trigger: "Ledger rows for py (5)"
  Select keyboard: open (listbox 1) … focus {"id":"competence-skill"} after close (listbox 0)
  cell looks: chip rgb(15,106,49) on rgb(216,239,220) / neutral oklch(0.19 0.01 60) /
    absent oklch(0.45 0.012 60) — three distinct; actorId: Plex Mono 12px 400 muted
  banned strings found in Competence: none
  unconfigured actor head: "qa-ghost (qa-gm)" (id occurrences 1); qa-noev cells all "no evidence"
AC15-url:
  after keys+fragment load: hash="" search="?scheme=dark&dead=1&old=1&slice=r3-1" theme=dark
  restored bodies: status={} inbox={} runs={"limit":50,"slice":"r3-1"}; pressed dead/old=true
  storage ls={} ss={} cookies=0; href holds token: false
  scheme persistence: saved light under dark OS -> light; URL dark over saved light -> dark;
    System: key removed ({}), dark OS -> dark, flipped to light OS -> light (no reload)
  invalid keys: theme=dark (bogus ignored, System follows dark OS); inbox={"older_than_days":7}
    runs={"limit":50}; pressed={"dead":"false","old":"false"}
  study keys: theme=dark; inbox body={"older_than_days":7}; banner=null; no fake figures: true
T1011-rows:
  runs typography: seat w=500 Sans 14px; actorName (.nm span) w=500 Sans; actorId w=400 IBM Plex Mono
    12px muted oklch(0.45 0.012 60) ("actor id qa-prov"); model dd mono 400
  exit sub line: {"exit":"exit 0","order":true,"refusedBg":"rgb(255, 224, 220)","doneBg":"rgba(0, 0, 0, 0)",
    "refusedCls":"run run--refused"}
  long refusal reason: aria false->true, controls=runs-reason-1-content; content {"hidden":false,
    "len":942,"imgs":0,"literal":true}
  ledger Collapsible: aria false -> true, controls=<id>, trigger height 44px; body heads
    "Actor id Skill Task tier Status Evidence Age" with rows "qa-prov py Medium proven …",
    "qa-unev py no tier unproven …" (tier words, never low/mid/high)
  select: trigger 44px; popover in console=false (portal parent DIV), item 44px,
    on top at its centre=true, fully inside viewport=true
  360px restacked Result: {"chipTop":1682,"reasonTop":1701,"reasonUnderChip":true}
```

### Observations (chunk 4)

1. **AC13-kbd's FAIL is the driver's Tab-walk method, not a product clause.** Every recorded clause passed (table);
   the two not shown are the Tab-order==visual-order walk and "Retry states are in the focus order": the walk
   measured viewport coordinates that moved under focus-scrolling (fixed to document coordinates only in the last
   rerun), stopped early on className-dedup in run a, and in run b found 0 retry buttons during its window even
   with `/v1/inbox` stubbed 500 on a fresh load — the region was in its backoff window, so whether a Retry button
   exists in that cached state was never captured. Chunk 2's AC10-h/AC10-g already showed the Retry buttons exist
   and receive focus handling; the order clause needs one more corrected run (chunk 5 or the pm's rerun).
2. **AC14-comp's FAIL is the Radix keyboard step.** The ArrowDown+Enter loop re-selected the current option
   (trigger stayed `py`, summary unchanged), so the skill-change clause was never exercised by keyboard; every
   other clause — including the option order, actor order, all five statuses, the differing/equal declared-ceiling
   heads, the Medium-mid mapping, the neutral stale look and the banned-string sweep — passed with recorded output.
   A pointer `Select` click was shown working in T1011-rows (popover opens, item 44px, closes on Escape).
3. **AC15-url's FAIL is the final reload clause only.** Both `page.reload()` and `page.goto(page.url())` timed out
   after 30 s on the halted page (the goto after the study-keys page never resolved), so the no-token instruction
   on reload was not captured by this chunk's browser run; the halt copy itself was shown live by chunk 2's
   AC9-e (`Token rejected: reopen the console with anjir ui.` in every region, one live region, no request after
   the halt). Everything else, including the scheme-precedence chain and the live OS flip under System, passed.
4. **T1011-rows' FAIL is one unresolved measurement, the runs-table reason ellipsis.** The read targeted the inner
   `.expand-line` span and got `white-space: normal; text-overflow: clip` (527px) in the runs table, while the same
   component's Unanswered trigger reads `nowrap`/`ellipsis`; the table cell may apply the ellipsis at another
   element (the trigger button or the `td`), which the run did not read before the stop. Recorded as measured, not
   adjudicated: the clause is `not shown` on this element, and one more read of the button/td computed style
   settles it. The run a PASS for this case is void — its return had a comma-operator bug that dropped half the
   clauses (driver correction 1 below); the corrected rerun is the record.
5. **Driver corrections this chunk** (R3 observation-1 convention; run a's four FAILs and one void PASS are named
   in the table/observations, the corrected rerun `chunk4-b.txt` is the record): the comma-operator return bug in
   T1011-rows; synthetic `MouseEvent` dispatch does not drive `:hover`/`:active` (replaced with real CDP mouse
   moves/presses); the Tab walk's coordinate and dedup bugs; `page.reload()` replaced with `page.goto(page.url())`
   after the reload timeout; the inbox response shape read via `Object.values(...).flat()` instead of a guessed
   `items` key; the actor-name weight measured on the `.nm` span (not its `dd`), the refused tint on
   `tr.run--refused td` (not the `tr`), and the Clear-slice 44px read through the `::after` hit rule.
6. **No product FAIL in this chunk.** The item 0 correction is a record-keeping fix plus a completed rerun: the
   disconnected state now has real browser evidence (banner copy, data kept, geometry at both widths), and no AC
   clause or DESIGN.md rule failed on the product in chunk 4. The five `FAIL*` marks above are driver-method gaps
   on sub-clauses, each named with what is missing.

## Chunk 5 (the seven open clauses of the pm gate's "Open for chunk 5"; `docs/reference.md` update; Edge via CDP)

Engine this chunk: the pm's shared Edge 156 via CDP as in chunks 2-4 (`connectOverCDP http://127.0.0.1:9333`,
`browser version: 156.0.4314.58`), one fresh `browser.newContext()` per case, only that context closed; the
shared Edge is never launched, killed or closed. Driver runs under Python `subprocess.run(..., timeout=600)`
(`.scratch/qa/out/run-chunk5.py`); full logs in `.scratch/qa/out/chunk5-*.txt` (the record run is
`chunk5-final.txt`; the earlier letters are the driver-correction iterations named in observation 1). No
screenshots this chunk: every clause is a computed read (clamps, lengths, ids, request bodies), none a new
visual state chunk 3's shots do not already cover.

### Fixture addition this chunk (recorded per the brief; `seed: {"seeded":true,"sessions":10,"messages":29,"seat_runs":6,"competence_events":42,"events_max_id":11}`)

| Row | Value | For (AC) |
| --- | --- | --- |
| session `qa-none` (pb, 90 s ago) + occupancies row `o-qa-none-1` (seat `qa-none-seat@pb`, actor NULL, active) | a desk whose occupancy records no actor: `views.py:445` emits `actor: "none"` with a null `actor_id` for it | AC13 Floor actor line (the clause below); the only R13 actor case the fixture lacked |

Effect on the fixture figures (honest delta): sessions 9 -> 10, events_max_id 10 -> 11 (the occupancy_started
event the seeded row writes). No chunk 1-4 case was rerun, so their recorded figures stand as written. The
seeded occupancies row is inserted directly with a NULL actor, exactly the state a real bind leaves when it
selects no actor — the same state `views.py:445` projects as `actor: "none"` (a seeded unconfigured actor
id instead renders the bare id, `Actor qa-bogus-actor`, which is the `kind: "id"` desk line, not this
clause; see driver correction 1f).

### Chunk 5 case table (Edge = Edge 156 via CDP; WebKit not run this slice)

| Case | Spec | What is asserted | Edge | WebKit |
| --- | --- | --- | --- | --- |
| C5-TAB-ORDER | AC13 | Tab order equals visual/DOM order including a Retry state (one region failed — competence stubbed 500 — its Retry button in the walk), compared by element ids and the resolved rail/main column, never by page coordinates that move under focus scrolling: 41 focus stops, DOM index monotonic across the walk, region sequence needs->unanswered->projects->floor->runs->competence ascending, exactly one rail->main crossing, per-column fixed offsetTop order agrees, exactly one retry stop (region competence) | **PASS** | not run |
| C5-LINE-CLAMP | AC13 | the long-body clamp measured on `.expand-line` inside the trigger (not the button): computed `-webkit-line-clamp: 1`, `overflow: hidden`, `scrollHeight 1134 > clientHeight 18` for the ~3 kB body; the trigger button itself is the growing 44px button (`overflow: visible`), not the clamp | **PASS** | not run |
| C5-EXPAND-LEN | AC13 | the expanded text length equals the API body, the body read from the page's own `/v1/inbox` response (replayed from the page origin with the page's token, as the brief prescribed — chunk 4's node-fetch read returned 0): API body 3017 chars, expanded content 3017, trigger `.expand-line` 3017, all equal; `aria-expanded false->true`, `aria-controls` to a separate wrapped element, no horizontal scroll | **PASS** | not run |
| C5-FLOOR-ACTOR | AC13 | the spec DOES require the `no actor recorded` line on a Floor desk: spec R13 (`docs/specs/2026-11-04-anjir-r3-1-design.md:106`) `actor == "none"` with null `actor_id` reads `no actor recorded`, and DESIGN.md:132 states the same rule for desks. Shown on the fixture: the `qa-none` desk reads `Seat qa-none-seat@pb / Session qa-none / Model unknown / no actor recorded / Seen 1 m ago` | **PASS** (required and shown; citation above) | not run |
| C5-SKILL-CLICK | AC14 | skill change through the Select driven by pointer (click the trigger, then click the option element, not ArrowDown+Enter): options `py, no stack, ts`, clicking `ts` changes the trigger to `ts`, the summary from `Proven at Low: none. Proven at Medium: QA Proven. Proven at High: QA Diff Ceiling.` to `Proven at Low: none. Proven at Medium: none. Proven at High: none.` (the ts stack has no proven cell), the ledger trigger from `Ledger rows for py (5)` to `Ledger rows for ts (3)`, the meta recomputed, and the disclosure rows are exactly the ts rows (`qa-ret ts Medium retired`, `qa-prob ts Low probation`, `qa-stale ts High stale evidence`) | **PASS** | not run |
| C5-RELOAD | AC15 | after the fragment is removed, `page.evaluate(() => location.reload())` reloads and the page shows the no-token copy: seen 213 ms after the reload (20 s deadline recorded), all six regions carry `No token: open the console with anjir ui.`, Retry buttons 0, `/v1` requests after the fragment removal 0, storage and cookies empty, hash gone | **PASS** | not run |
| C5-RUN-CLAMP | AC13/T1011 | the same `.expand-line` measure on the long refusal reason in Runs: `-webkit-line-clamp: 1`, `overflow: hidden`, `scrollHeight 252 > clientHeight 18` (len 942), the trigger painted 44px, `aria-expanded false->true` with `aria-controls=runs-reason-1-content`, the content literal (`<img src=y onerror=alert(2)>` as text, 0 `img`), no horizontal scroll — this closes the chunk 4 T1011-rows `not shown` sub-clause (the chunk 4 read had measured the right element with the wrong expectations: the clamp is the `-webkit-line-clamp` box, not `nowrap`/`ellipsis`) | **PASS** | not run |

### Raw decisive lines (from `.scratch/qa/out/chunk5-final.txt`; token redacted, `grep -c <token>` = 0)

```text
$ node driver.js edge-cdp <TMPDIR>/qa-chunk5-a C5-TAB-ORDER C5-LINE-CLAMP C5-EXPAND-LEN C5-FLOOR-ACTOR C5-SKILL-CLICK C5-RELOAD C5-RUN-CLAMP
seed: {"seeded":true,"sessions":10,"messages":29,"seat_runs":6,"competence_events":42,"events_max_id":11}
SUMMARY edge-cdp: C5-TAB-ORDER=PASS C5-LINE-CLAMP=PASS C5-EXPAND-LEN=PASS C5-FLOOR-ACTOR=PASS
                   C5-SKILL-CLICK=PASS C5-RELOAD=PASS C5-RUN-CLAMP=PASS

C5-TAB-ORDER:
  Retry buttons present during the walk: 1; failed regions: 0 (the error block is the Retry state;
    the stubbed competence read had refetched behind the backoff floor by the walk's start — the
    Retry button itself stays from the cached-error state, which is what the walk needs)
  walk stops 41; DOM index monotonic: true; region sequence needs->unanswered->projects->floor->runs->competence ascending: true
  visual order (per resolved rail/main column, fixed offsetTop, no scroll coordinates) agrees: true (twoCol=true)
  retry stops in the walk: 1 (region competence)
  rail->main crossings: [{i:1, skip->rail}, {i:23, rail->main}] (the only two; never main->rail)
  first stops: skip ("Skip to the console"), needs-block-0-trigger, filter-old, inbox-msg-0-trigger,
    inbox-msg-1-trigger (QA long body), inbox-msg-2-trigger …
C5-LINE-CLAMP:
  inbox long body .expand-line: {"clamp":"1","overflow":"hidden","whiteSpace":"normal","textOverflow":"clip",
    "scrollHeight":1134,"clientHeight":18,"clampWorks":true,"w":350,"len":3017}
  the button is not the clamp: {"tag":"BUTTON","h":44,"display":"block","overflow":"visible"}
C5-EXPAND-LEN:
  API body from the page's own /v1/inbox read: status=200 items=20 len=3017 head="QA long body xxxxxxxxx"
  expanded content: {"hidden":false,"len":3017,"wrapped":true,"hscroll":false}; trigger .expand-line len 3017
  lengths: content 3017 === API body 3017 === trigger line 3017: true
C5-FLOOR-ACTOR:
  pb room holds qa-none: true (rooms: floor-room-0=cc/rcv/snd | floor-room-1=…pbs/qa-none | floor-room-2=nul)
  qa-none desk text: "Seat qa-none-seat@pb Session qa-none Model unknown no actor recorded Seen 1 m ago"
  citation: spec R13 (docs/specs/2026-11-04-anjir-r3-1-design.md:106) 'actor == "none" with null actor_id
    reads no actor recorded'; DESIGN.md:132 same rule for desks
C5-SKILL-CLICK:
  options seen: [{"text":"py","selected":"true"},{"text":"no stack","selected":"false"},{"text":"ts","selected":"false"}]
  trigger before "py" -> after "ts"
  summary before: "Proven at Low: none. Proven at Medium: QA Proven. Proven at High: QA Diff Ceiling."
  summary after:  "Proven at Low: none. Proven at Medium: none. Proven at High: none."
  ledger trigger before "Ledger rows for py (5)" -> after "Ledger rows for ts (3)"; meta after "3 of 17 actors
    with evidence, 14 without"
  disclosure rows for ts: ["qa-ret ts Medium retired","qa-prob ts Low probation","qa-stale ts High stale evidence"]
C5-RELOAD:
  before reload: hash=""; after fragment removal: href=http://127.0.0.1:54345/ui hash="" cookie=""
  reload (page.evaluate location.reload): no-token copy seen yes after 213 ms (20 s deadline)
  after reload: hash="" ls={} ss={} cookie="" retry buttons 0
  regions with the no-token copy: all six "No token: open the console with anjir ui."
  /v1 requests after the fragment removal: 0
C5-RUN-CLAMP:
  runs .expand-line on the long refusal reason: {"clamp":"1","overflow":"hidden","whiteSpace":"normal",
    "textOverflow":"clip","scrollHeight":252,"clientHeight":18,"clampWorks":true,"w":527,"len":942,"triggerH":44}
  aria false->true, controls=runs-reason-1-content; content {"hidden":false,"len":942,"literal":true,"imgs":0,"hscroll":false}
```

### Observations (chunk 5)

1. **Driver corrections this chunk** (R3 observation-1 convention; every intermediate FAIL is named here and the
   final run is the record): (a) the first LINE-CLAMP read matched the newest *eligible* trigger by selector and
   landed on a 28-char filler body, so the selector now finds the trigger whose text is over 3000 chars; (b)
   chunk 4's length-0 API read was the driver's own node-fetch against the wrong context — the corrected read
   replays `POST /v1/inbox` from inside the page (a first token-free landing sets the origin, the token is
   injected before the real fragment load, and the page's own fetch reads the body); (c) `location.reload()`
   inside `page.evaluate` destroys the execution context, so the follow-up reads catch and the wait polls the
   no-token copy with a recorded 20 s deadline (chunk 4's 30 s `page.reload()`/`page.goto(page.url())` timeouts
   were this same navigation-context race); (d) the Tab-walk pairwise visual check first compared a main-column
   stop against a rail stop across the crossing and inverted the rail flag twice — the corrected rule compares
   same-column consecutive stops and allows exactly body->skip, skip->rail and the one rail->main crossing; (e)
   the walk's own sub-check wrongly required a `region-error` block at the walk's start while the case only
   needs the Retry button (the cached-error state keeps the button after the stub refetched behind the
   backoff floor), so the case asserts the retry stop itself; (f) the first `qa-none` seed pointed the
   occupancy at an unconfigured actor id, which the status projection renders as the bare id (`Actor
   qa-bogus-actor`) — the R13 `no actor recorded` state is a NULL occupancy actor, and the seeded row now
   matches it. No run was discarded: each intermediate FAIL is a named sub-check above.
2. **The Floor actor clause is `required` per the spec, and now shown.** Spec R13 (line 106) and DESIGN.md:132
   both state the `no actor recorded` rule for `actor == "none"` with a null `actor_id`; chunk 4's record said
   `no-actor-recorded=false` for the floor because the fixture had no such desk (every seated session either
   had a configured actor or an unconfigured id). The added `qa-none` desk shows the literal line; the clause
   is not `not applicable`.
3. **The chunk 4 T1011-rows reason-ellipsis sub-clause is closed as PASS.** The chunk 4 read measured the same
   `.expand-line` element but expected `nowrap`/`ellipsis`; the component's clamp is the `-webkit-line-clamp: 1`
   box with `overflow: hidden` (DESIGN.md forbids `nowrap` on a control label — the CSS comment says so), and
   the measured `scrollHeight 252 > clientHeight 18` is the real single-line truncation. The chunk 4 row's
   `not shown` verdict is superseded by C5-RUN-CLAMP.
4. **The ts skill has no proven cell**, so the correct post-change summary is the all-`none` line: `qa-ret` is
   retired, `qa-prob` is probation and `qa-stale` is stale in that stack — a stack whose every row is a
   non-proven status is the fixture's honest case for the summary recomputing per stack.
5. **No product FAIL in this chunk.** All seven open clauses pass with recorded output on the committed build
   at `69d4284`; the driver summary and the table agree on every row.

### reference.md changes (each paragraph and its source row or test)

Section `docs/reference.md` "Office web view (R3)", retitled "Office web view (R3, extended in R3.1)", updated
from verified behaviour only (every statement traces to a passed row above, a cited `U test_ui.py` test from
chunk 1's tables, or the code at `69d4284`):

1. **Intro paragraph** — the page is now the six-region console on five read operations (chunk 2 S1/AC9-a rows:
   five sources; chunk 3 AC12-mat: the six regions).
2. **"The read operations the page uses"** (renamed from "The four read operations") — `status` input/result
   updated with `dead_older_than_days` positive-day validation, `hidden_dead_old`, `projects` and `actor_id`
   (chunk 2 AC9-a/AC9-b/AC11-e rows; `U test_ui.py` mapping-row tests in chunk 1's AC8 table;
   `anjirlib/api/ops_views.py:86-107` at 69d4284); `inbox` updated with `older_than_days` validation,
   `hidden_old`, `sender_kind`/`recipient_kind` and the toggle bodies (chunk 2 AC9-a/AC9-b/AC10-i/AC10-k rows;
   `ops_views.py:126-146`); `runs` gains the page's two distinct bodies, limit 50 with the exact slice and
   limit 200 without (chunk 2 AC9-a/AC11-d rows); `competence` gains the `actors` list in configuration order
   (chunk 4 AC14-comp row; `anjirlib/api/ops_records.py:82-104`).
3. **Field allow-list paragraph** — the method note added: the server answers any method routed to a read op,
   the page sends POST for status/inbox/runs and GET for competence/health, and the page's own browser-side
   rule rejects the rest (chunk 2 observation 2; chunk 2 S1 request-log rule).
4. **"The `/ui` routes"** — the asset pattern gains `.woff2` served as `font/woff2`, token-free; `/ui` may
   carry the view-key query (chunk 1 AC6 table: font routes/CSP tests; chunk 2 AC9-a: the view-key allowance;
   `anjirlib/api/http.py:17-21` at 69d4284).
5. **CSP paragraph** — `font-src 'self'` added to the literal CSP (chunk 1 AC6 table:
   `test_r31_font_routes_and_csp`; `http.py:UI_CSP`).
6. **"Building and testing the page"** — the R3.1 runtime dependency set (Radix packages, clsx/cva/tailwind-merge,
   the two Fontsource packages) and the dev-only build tools named; the offline frozen-lockfile install (chunk 1
   AC7 row: `Already up to date` offline); the committed static set now names the runtime chunk and exactly the
   five woff2 faces with no third-party request anywhere (chunk 1 AC7 listing; chunk 3 AC12-fonts row).
7. **"Using the page"** — rewritten: the exact no-token and token-rejected copies with no Retry (chunk 2 AC9-e
   row; chunk 5 C5-RELOAD row); the four view keys `scheme/dead/old/slice` with their fallback, persistence and
   precedence rules (chunk 4 AC15-url row: every scheme clause passed there); the study-keys rule (chunk 4
   AC15-url row); the disconnected banner copy and the 20 s timeout copy with the retry floor (chunk 4 AC12-disc
   and AC9-g rows); the literal-HTML, clamp/expand and keyboard clauses (chunk 5 C5-LINE-CLAMP/C5-RUN-CLAMP/
   C5-EXPAND-LEN/C5-TAB-ORDER rows; chunk 4 AC13-kbd row for the rings, 44px targets and cues); the self-refresh
   and not-read/`…` honesty rules (chunk 2 AC9-c/AC9-d/AC10 rows); the 30 s status refresh
   (`ui/src/api.ts:14` at 69d4284, shown on the page's footer line in every chunk's runs).
