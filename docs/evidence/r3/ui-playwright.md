OK

# R3 Task 11: browser check with Playwright (behavior-verifier, phase qa)

- Branch `r3` at `80f618c` ("R3 code-review 1 fixes ..."). This file is the only file committed, on `claude/r3-qa`.
- Read first: spec `docs/specs/2026-11-03-anjir-r3-design.md` rev 3 (R9-R12, AC10-AC13), plan `docs/plans/2026-11-03-anjir-r3.md` Task 11, `docs/evidence/r3/spec-plan-review-2.md` findings 3 and 8, `docs/evidence/r3/cr-1.md`.
- Result: every AC10, AC11 and AC12 case passes on **Chromium**. **WebKit was not run**: the engine could not be installed on this QA host (see Engines). Per AC13 the pm opens the page in Safari on the Mac and records that result in this file (plan Task 12).
- No case is FAIL against a spec AC, so the first line is `OK`.

## Setup

| Item | Value |
| --- | --- |
| Host | cloud QA container, Linux; Python 3.13.18; Node v22.23.4 |
| Playwright | npm package `playwright@1.63.0` installed only in the scratch area (`<scratch>/pw/node_modules`), not in the repository |
| Page under test | the committed `anjirlib/ui/static/` at `80f618c`, served unmodified by `anjir serve` (no rebuild, no `pnpm`): `index.html` sha256 `6a8537e3…91e3`, `assets/index-Ctf73p-U.js` `a412c3aa…1e00`, `assets/index-Di0g_Ns-.css` `66a414d1…fdb0`, `assets/vendor-O0ULxr_i.js` `6b833101…3702` |
| Ledger | a new temporary `ANJIR_DB` home per engine (`<scratch>/qa/run-<engine>/home/state.db`), with `CLAUDE_HOME` / `CODEX_HOME` pointed at empty scratch dirs. Seeded by `seed.py seed` (Appendix B) in-process with the same core helpers the tests use (`anjir.upsert_session`, `occupancy.occupy`, message / `seat_runs` inserts as in `tests/test_office_api.py`, `competence.insert_event`). Contents: two projects `pa` and `pb`; seated `cc` (code-writer@pa) and unseated `lone`, `snd`, `rcv` in `pa`, and `pbs` in `pb`; an open block (`mb`), a pending verdict request (`mp`), a stale unanswered message in `pb` whose body is `<img src=x onerror=alert(1)>`; an executed run, a refusal run and a `pm-session` run; three competence events |
| Server | `python3 anjir.py serve --port <free port>` (the CLI), started and stopped by the driver |
| URL | the stdout line of `python3 anjir.py ui --port <same port>` (the CLI); the token is redacted as `<TOKEN>` in every output below |
| Driver | `node driver.js <engine> <outdir>` (Appendix A), with `PW_MODULE=<scratch>/pw/node_modules/playwright`, `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers`, `ANJIR_REPO=<repo>` |

Binding decisions applied:

- **Review 2 finding 3 (b):** the AC11 live verdict request is written in-process against the same `ANJIR_DB` through core send, `anjirlib.core.send.send(conn, "ca", "snd", ["rcv"], text, adapters={"claude": RecordingFake()}, verdict=True)` (`seed.py verdict`). The fake adapter is always alive, records the delivery and runs no real agent. The driver asserts the result `{"rcv": "sent"}`, exactly one `sent` event for that `msg_id` (written by `protocol.finish`, `anjirlib/core/protocol.py:138`), message `status='sent'` and `asks_verdict=1`. A CLI `anjir send` is not used.
- **Review 2 finding 8:** `checkRequestLog` asserts that every request whose path starts with `/v1/` is one of the R9 pairs (`GET /v1/health`, `GET /v1/status`, `GET /v1/inbox`, `GET /v1/competence`, `POST /v1/runs`, `GET /v1/events?after=<int>`). Every other request must be `GET /ui`, `GET /ui/assets/<name>` with `<name>` matching the R6 pattern, or `GET /favicon.ico`. No request URL may contain the token. The AC12 "no request" assertions count `/v1/` requests.
- Network failure, hung request and 503 use Playwright route stubs on the browser context (`route.abort("failed")`, a handler that never answers, `route.fulfill({status: 503})`) and the driver's own server stop/start. No real tabs are used.

## Engines (AC13)

| Engine | Status | Evidence |
| --- | --- | --- |
| Chromium | **run**: Chrome for Testing 153.0.8010.12 (Playwright chromium build 1243) | `npx playwright install chromium` into the scratch area failed (`server returned code 403 body 'request blocked: no rule or allowlist entry allows host "cdn.playwright.dev"'`). The same build 1243 that `playwright@1.63.0` expects is pre-installed on this host at `/opt/pw-browsers/chromium-1243`, and the scratch Playwright package launched it through `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers`. |
| WebKit | **not run** (not installable here) | `PLAYWRIGHT_BROWSERS_PATH=<scratch>/pw/browsers npx playwright install webkit` failed on every mirror: `request blocked: no rule or allowlist entry allows host "cdn.playwright.dev"` and `... "playwright.download.prss.microsoft.com"` (WebKit 26.6, build 2359). The driver's launch then reports `Executable doesn't exist at /opt/pw-browsers/webkit-2359/pw_run.sh`. Per AC13 the pm runs the Safari check on the Mac. |
| Safari (Mac, by hand) | **run** (AC13 fallback) | 2026-11-03 23:29 WIB, r3 worktree after Task 12: `anjir serve --port 7790` against the live ledger, the `anjir ui --port 7790` URL opened with `open -a Safari`. The user reported "ya, terisi": the four panels filled. Address bar and banner were not reported separately; fragment removal and the request log are covered per engine-independent code path by the Chromium cases above. The pm could not drive Safari itself (`screencapture`: "could not create image from display"; `osascript` to Safari blocked on an Automation permission prompt). |

## Case table

The AC12 server-restart case also covers the AC11 restart cursor, so both are one row (`AC11-d + AC12-c`).

| Case | Spec | What is asserted | Chromium | WebKit |
| --- | --- | --- | --- | --- |
| AC10-a | AC10 | with a valid fragment the four panels fill from the seeded ledger; the Runs panel shows the executed and refusal rows and no `pm-session` row | PASS | not run |
| AC10-b | AC10 | the body `<img src=x onerror=alert(1)>` is shown as literal text; 0 `img` elements; no dialog | PASS | not run |
| AC10-c/d/e | AC10 (+ R9) | request log (finding 8 rule) has no violation and `Authorization` is on every `/v1/` request and on no static request; `localStorage`, `sessionStorage`, `document.cookie` and the context cookies are empty; `location.hash === ""`, path `/ui` | PASS | not run |
| AC11-a | AC11 | a verdict request sent after load via core send (finding 3 (b)) gives result `sent` and exactly one `sent` event; the pending Inbox item `snd → rcv` appears within 5 s (observed 1138 ms after send returned) | PASS | not run |
| AC11-b | AC11 | a burst of 20 events gives at most 2 `GET /v1/inbox` in any 2 s window (observed 1 in total) | PASS | not run |
| AC11-c | AC11 / R10 | an event with unique path/error/HTML markers only in `detail` triggers an Inbox refresh (`GET /v1/inbox` 200 after it). The marker is absent from `page.content()` and the body text, and no element has the marker id | PASS | not run |
| AC12-a | AC12 | no fragment: `open this page with \`anjir ui\``; 0 `/v1/` requests | PASS | not run |
| AC12-b | AC12 | wrong token: R11 text; exactly one `/v1/` request (`GET /v1/health` = 401) and none after it | PASS | not run |
| AC11-d + AC12-c | AC11, AC12 | server stopped: `disconnected, retrying in 2 s` shown. A Runs request made while down fails at the network level (`ERR_CONNECTION_REFUSED`). Restart with no new ledger event (max id 29 before, while down and after): the line clears; reconnect `GET /v1/events?after=29` = 200, then `GET /v1/health` and fresh 200s for all four panels, including the network-failed Runs; panels refilled | PASS | not run |
| AC12-d | AC12 | `POST /v1/runs` stubbed to 500 `{"error": "QA stub 500 for runs"}`: the error shows in Runs only; the other three panels fill | PASS | not run |
| AC12-e | AC12 | with the stream held open, one `GET /v1/inbox` aborted (`ERR_FAILED`) is retried 1997 ms later with 200. There is no further `/v1/events` request (1 before, 1 after) and no new ledger event; Inbox refilled | PASS | not run |
| AC12-f | AC12 | hung `GET /v1/competence`: the other three panels fill at +231 ms. The request is aborted at +20.0 s (`ERR_ABORTED`) and Competence shows `request timed out` 20066 ms after its start; the other panels still work. A retry at 40003 ms after the first start gets 200 and Competence refills | PASS | not run |
| AC12-g | AC12 / R10 | `/v1/events` stubbed 503 four times: attempt gaps 1007, 2006, 4008, 8007 ms (R11 1, 2, 4, 8 s); the fifth attempt connects (200); no `disconnected` line at any time (polled every 100 ms for 22 s); panels filled | PASS | not run |
| AC12-h | AC12 | reload after fragment removal: R11 text. Requests after the reload are only `GET /ui` and the three `/ui/assets/` files, with 0 `/v1/` requests | PASS | not run |
| R12 | R12 / AC13 | the committed Vite output runs unmodified in the engine | PASS | not run |

## Observations (no FAIL; for the pm)

1. **Driver correction during this run.** The first Chromium pass recorded AC11-d + AC12-c and AC12-g as FAIL. The page was not at fault. The driver read each status from `requestfinished`, which a streaming `/v1/events` answer never fires, and a 503 answer the page closes is also reported as `requestfailed` (`ERR_ABORTED`). So the events status was `null`, while the console already showed the 503s and the reconnect. The driver now takes the status from the `response` event (Appendix A, `attach`), and the final run above passes both cases. The final run is the record. The first run's output is not part of it.
2. **Disconnected line on a single panel failure (AC12-e).** No `disconnected` line was visible after the aborted Inbox request. The other three panels answered 200 in the same refresh tick, and `applyPanelResult` clears the line on any panel success (`ui/src/api.ts`, as accepted in cr-1). AC12-e asserts only the retry and recovery, which passed. R11's "a visible line" therefore shows only while nothing succeeds, which matches AC12-c (whole server down).
3. **First line after a server stop reads `retrying in 2 s`.** When the server exits, the stream ends cleanly (EOF, not a network error), so the first backoff (1 s) shows no line. The reconnect then fails at the network level and shows `retrying in 2 s` (attempt 1). This is consistent with R10/R11.
4. **cr-1 finding 1 trigger not seen.** Every stream request in the log is `after=<events_max_id>` (6, 28, 29, 30), never `after=0` on the non-empty ledger. The cr-1 findings 2 and 3 (silent half-open stream, 200-then-EOF loop) are not exercised by AC10-AC12 and were not tested.
5. **Mutation table (plan Mutations (b)).** The rows whose focused command is a Task 11 case need an edited `ui/src` file and a rebuild. This run serves only the committed build and does no rebuild, so those rows were not run here. They remain the developer's Mac rows.
6. **Console errors** in the raw output are the browser's own `Failed to load resource` lines for the stubbed 401/500/503 answers and the refused connections. There was no `pageerror` and no dialog in any case.

## Raw output: Chromium (final run)

Command: `cd <scratch>/qa && PW_MODULE=<scratch>/pw/node_modules/playwright PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers ANJIR_REPO=/home/user/anjir node driver.js chromium <scratch>/qa/run-chromium`, exit 0. `<scratch>` is `/tmp/claude-0/-home-user-anjir/07bfb8ee-6d55-519c-bc1c-c0ba53a7dd70/scratchpad`. The token value appears nowhere in this output or in `results.json` (`grep -c <token>` = 0 for both).

```text
engine: chromium; playwright 1.63.0
seed: {"seeded":true,"events_max_id":6}
[serve] anjir serve on http://127.0.0.1:36817 (read token: /tmp/claude-0/-home-user-anjir/07bfb8ee-6d55-519c-bc1c-c0ba53a7dd70/scratchpad/qa/run-chromium/home/api-token)
anjir ui --port 36817: http://127.0.0.1:36817/ui#token=<TOKEN>
committed static: index-Ctf73p-U.js, index-Di0g_Ns-.css, vendor-O0ULxr_i.js
browser version: 153.0.8010.12

### AC10-a four panels fill from the seeded ledger: PASS
- panels filled: true; Runs shows pm-session row: false
- Sessions: "Sessions\npa\nname\tseat\tactor\tharness\talive\tmodel\tlast seen\ncc\tcode-writer@pa\tCode Writer High\tclaude\tdead\t-\t1m\nlone\t-\t-\tclaude\tdead\t-\t1m\nrcv\t-\t-\tclaude\tdead\t-\t1m\nsnd\t-\t-\tclaude\tdead\t-\t1m\npb\nname\tseat\tactor\tharness\talive\tmodel\tlast seen\npbs\t-\t-\tclaude\tdead\t-\t1m\n"
- Inbox: "Inbox\nOpen blocks and pending verdict requests\npa\nblock snd → rcv (1m) blocking: QA open block body\npending snd → lone (1h) -\nUnanswered messages\npb\npbs → pbs [stale] (33m) <img src=x onerror=alert(1)>\npa\nsnd → lone [stale] (1h) QA seeded pending request"
- Runs: "Runs\nslice \nslice\tphase\tseat\tmodel\tactor\tverdict\texit\tduration\tcontainment\tstack\ttier\nr3\tqa\tbehavior-verifier\tqa-m\tqa-actor\t- refused: QA refusal line\t0\t65s\tclean\tbrowser\tmid\nr3\tqa\tbehavior-verifier\tqa-m\tqa-actor\tOK OK all green\t0\t65s\tclean\tbrowser\tmid"
- Competence: "Competence\nactor\tstack\ttier\tmodel\tstatus\tscore\tevents\tneutral\tage (days)\tdeclared\tceiling\nqa-actor\tpy\tmid\tqa-m\tunproven\t-\t0\t1\t0.01157094066341718\tmid\tmid\nqa-ghost\tts\tlow\tqa-gm\tunproven\t-\t0\t1\t0.011559366589343107\t-\t-"
request log:
  +    12ms GET /ui -> 200 (end +26ms)
  +    25ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +35ms)
  +    25ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +44ms)
  +    25ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +31ms)
  +    79ms GET /v1/health -> 200 (end +91ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/status -> 200 (end +109ms) [Authorization: Bearer <redacted>]
  +    93ms GET /v1/inbox -> 200 (end +106ms) [Authorization: Bearer <redacted>]
  +    93ms POST /v1/runs -> 200 (end +111ms) [Authorization: Bearer <redacted>]
  +    94ms GET /v1/competence -> 200 (end +127ms) [Authorization: Bearer <redacted>]
  +    94ms GET /v1/events?after=6 -> 200 (open stream) [Authorization: Bearer <redacted>]

### AC10-b HTML message body is literal text, no img element: PASS
- filled=true; img elements=0; literal text present=true; dialogs=0
request log:
  +     4ms GET /ui -> 200 (end +22ms)
  +    18ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +31ms)
  +    19ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +39ms)
  +    21ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +24ms)
  +    61ms GET /v1/health -> 200 (end +81ms) [Authorization: Bearer <redacted>]
  +    84ms GET /v1/status -> 200 (end +111ms) [Authorization: Bearer <redacted>]
  +    84ms GET /v1/inbox -> 200 (end +114ms) [Authorization: Bearer <redacted>]
  +    87ms POST /v1/runs -> 200 (end +104ms) [Authorization: Bearer <redacted>]
  +    87ms GET /v1/competence -> 200 (end +114ms) [Authorization: Bearer <redacted>]
  +    88ms GET /v1/events?after=6 -> 200 (open stream) [Authorization: Bearer <redacted>]

### AC10-c/d/e request log, storage/cookies empty, hash removed and path /ui: PASS
- filled=true; /v1 pairs seen: GET /v1/competence, GET /v1/events, GET /v1/health, GET /v1/inbox, GET /v1/status, POST /v1/runs
- request-log violations: none
- Authorization header on every /v1 request: true; on any non-/v1 request: false
- localStorage.length=0 sessionStorage.length=0 document.cookie="" context cookies=0
- location.hash="" pathname=/ui href=http://127.0.0.1:36817/ui
request log:
  +     4ms GET /ui -> 200 (end +16ms)
  +    14ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +33ms)
  +    15ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +38ms)
  +    15ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +27ms)
  +    77ms GET /v1/health -> 200 (end +98ms) [Authorization: Bearer <redacted>]
  +   103ms GET /v1/status -> 200 (end +131ms) [Authorization: Bearer <redacted>]
  +   104ms GET /v1/inbox -> 200 (end +130ms) [Authorization: Bearer <redacted>]
  +   105ms POST /v1/runs -> 200 (end +122ms) [Authorization: Bearer <redacted>]
  +   105ms GET /v1/competence -> 200 (end +130ms) [Authorization: Bearer <redacted>]
  +   105ms GET /v1/events?after=6 -> 200 (open stream) [Authorization: Bearer <redacted>]
  +  2101ms GET /v1/status -> 200 (end +2128ms) [Authorization: Bearer <redacted>]
  +  2102ms GET /v1/inbox -> 200 (end +2128ms) [Authorization: Bearer <redacted>]
  +  2102ms POST /v1/runs -> 200 (end +2118ms) [Authorization: Bearer <redacted>]
  +  2102ms GET /v1/competence -> 200 (end +2123ms) [Authorization: Bearer <redacted>]

### AC11-a verdict request sent after load (core send, recording fake adapter) appears as pending within 5 s: PASS
- before: pending snd → rcv items=0
- core send result: {"msg_id":"m-e583a7f7275e","results":{"rcv":"sent"},"sent_events":[{"id":8,"kind":"sent","msg_id":"m-e583a7f7275e"}],"status":"sent","asks_verdict":1,"deliveries":1}
- send started +2823ms, returned +2988ms; pending item visible at +4126ms (1138 ms after send)
request log:
  +     4ms GET /ui -> 200 (end +16ms)
  +    15ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +25ms)
  +    15ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +35ms)
  +    15ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +23ms)
  +    58ms GET /v1/health -> 200 (end +72ms) [Authorization: Bearer <redacted>]
  +    78ms GET /v1/status -> 200 (end +101ms) [Authorization: Bearer <redacted>]
  +    80ms GET /v1/inbox -> 200 (end +101ms) [Authorization: Bearer <redacted>]
  +    80ms POST /v1/runs -> 200 (end +101ms) [Authorization: Bearer <redacted>]
  +    80ms GET /v1/competence -> 200 (end +94ms) [Authorization: Bearer <redacted>]
  +    80ms GET /v1/events?after=6 -> 200 (open stream) [Authorization: Bearer <redacted>]
  +  2075ms GET /v1/status -> 200 (end +2103ms) [Authorization: Bearer <redacted>]
  +  2075ms GET /v1/inbox -> 200 (end +2104ms) [Authorization: Bearer <redacted>]
  +  2076ms POST /v1/runs -> 200 (end +2103ms) [Authorization: Bearer <redacted>]
  +  2077ms GET /v1/competence -> 200 (end +2103ms) [Authorization: Bearer <redacted>]
  +  4075ms GET /v1/status -> 200 (end +4086ms) [Authorization: Bearer <redacted>]
  +  4075ms GET /v1/inbox -> 200 (end +4095ms) [Authorization: Bearer <redacted>]
  +  4076ms POST /v1/runs -> 200 (end +4090ms) [Authorization: Bearer <redacted>]
  +  4076ms GET /v1/competence -> 200 (end +4094ms) [Authorization: Bearer <redacted>]

### AC11-b burst of 20 events: at most 2 GET /v1/inbox in any 2 s window: PASS
- burst: {"burst":20,"events_max_id":28}
- GET /v1/inbox after burst at +3310ms: +4079; max in any 2 s window = 1
request log:
  +     3ms GET /ui -> 200 (end +18ms)
  +    16ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +29ms)
  +    17ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +33ms)
  +    17ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +25ms)
  +    56ms GET /v1/health -> 200 (end +72ms) [Authorization: Bearer <redacted>]
  +    79ms GET /v1/status -> 200 (end +96ms) [Authorization: Bearer <redacted>]
  +    79ms GET /v1/inbox -> 200 (end +96ms) [Authorization: Bearer <redacted>]
  +    79ms POST /v1/runs -> 200 (end +85ms) [Authorization: Bearer <redacted>]
  +    79ms GET /v1/competence -> 200 (end +96ms) [Authorization: Bearer <redacted>]
  +    79ms GET /v1/events?after=8 -> 200 (open stream) [Authorization: Bearer <redacted>]
  +  2075ms GET /v1/status -> 200 (end +2099ms) [Authorization: Bearer <redacted>]
  +  2076ms GET /v1/inbox -> 200 (end +2101ms) [Authorization: Bearer <redacted>]
  +  2077ms POST /v1/runs -> 200 (end +2101ms) [Authorization: Bearer <redacted>]
  +  2077ms GET /v1/competence -> 200 (end +2101ms) [Authorization: Bearer <redacted>]
  +  4078ms GET /v1/status -> 200 (end +4104ms) [Authorization: Bearer <redacted>]
  +  4079ms GET /v1/inbox -> 200 (end +4104ms) [Authorization: Bearer <redacted>]
  +  4079ms POST /v1/runs -> 200 (end +4104ms) [Authorization: Bearer <redacted>]
  +  4079ms GET /v1/competence -> 200 (end +4104ms) [Authorization: Bearer <redacted>]

### AC11-c event with path/error/HTML marker only in detail refreshes, marker never in DOM: PASS
- marker: {"marker":"QAMARKKQAPK8FG","events_max_id":29}
- refresh after marker (GET /v1/inbox 200 after +3321ms): true; marker in page HTML: false; in body text: false; elements with marker id: 0
request log:
  +     5ms GET /ui -> 200 (end +20ms)
  +    18ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +30ms)
  +    19ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +38ms)
  +    19ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +30ms)
  +    62ms GET /v1/health -> 200 (end +81ms) [Authorization: Bearer <redacted>]
  +    86ms GET /v1/status -> 200 (end +97ms) [Authorization: Bearer <redacted>]
  +    86ms GET /v1/inbox -> 200 (end +106ms) [Authorization: Bearer <redacted>]
  +    86ms POST /v1/runs -> 200 (end +107ms) [Authorization: Bearer <redacted>]
  +    87ms GET /v1/competence -> 200 (end +107ms) [Authorization: Bearer <redacted>]
  +    87ms GET /v1/events?after=28 -> 200 (open stream) [Authorization: Bearer <redacted>]
  +  2083ms GET /v1/status -> 200 (end +2113ms) [Authorization: Bearer <redacted>]
  +  2084ms GET /v1/inbox -> 200 (end +2119ms) [Authorization: Bearer <redacted>]
  +  2085ms POST /v1/runs -> 200 (end +2109ms) [Authorization: Bearer <redacted>]
  +  2085ms GET /v1/competence -> 200 (end +2116ms) [Authorization: Bearer <redacted>]
  +  4082ms GET /v1/status -> 200 (end +4116ms) [Authorization: Bearer <redacted>]
  +  4083ms GET /v1/inbox -> 200 (end +4116ms) [Authorization: Bearer <redacted>]
  +  4083ms POST /v1/runs -> 200 (end +4115ms) [Authorization: Bearer <redacted>]
  +  4083ms GET /v1/competence -> 200 (end +4116ms) [Authorization: Bearer <redacted>]

### AC12-a no fragment: R11 text, no /v1 request: PASS
- body: "anjir\n\nopen this page with `anjir ui`"; /v1 requests: 0; request-log violations: none
request log:
  +     4ms GET /ui -> 200 (end +20ms)
  +    18ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +25ms)
  +    18ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +33ms)
  +    18ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +26ms)

### AC12-b wrong token: R11 text, no request after the first 401: PASS
- body: "anjir\n\nopen this page with `anjir ui`"; /v1 requests: GET /v1/health=401; after first 401: 0
- page errors: console.error: Failed to load resource: the server responded with a status of 401 (Unauthorized)
request log:
  +     4ms GET /ui -> 200 (end +21ms)
  +    17ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +25ms)
  +    18ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +35ms)
  +    18ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +25ms)
  +    56ms GET /v1/health -> 401 (end +110ms) [Authorization: Bearer <redacted>]
[serve] anjir serve on http://127.0.0.1:36817 (read token: /tmp/claude-0/-home-user-anjir/07bfb8ee-6d55-519c-bc1c-c0ba53a7dd70/scratchpad/qa/run-chromium/home/api-token)

### AC11-d + AC12-c server stop shows disconnected; restart with no new event reconnects after=<last id>, clears the line, re-fetches all four panels incl. a network-failed one: PASS
- filled=true; events max id before stop: 29
- server stopped at +3476ms
- banner after stop: "disconnected, retrying in 2 s"
- Runs request failed at network level while down: true (+4548 net::ERR_CONNECTION_REFUSED)
- server restarted at +7034ms; events max id while down: 29, after restart: 29 (no new ledger event: true)
- disconnected line cleared at +8611ms
- reconnect requests: /v1/events?after=29=200; expected after=29
- fresh 200 requests after restart: {"status":true,"inbox":true,"runs":true,"competence":true}
- panels refilled after restart: true; banner now: null
- page errors: console.error: Failed to load resource: net::ERR_CONNECTION_REFUSED | console.error: Failed to load resource: net::ERR_CONNECTION_REFUSED | console.error: Failed to load resource: net::ERR_CONNECTION_REFUSED | console.error: Failed to load resource: net::ERR_CONNECTION_REFUSED
request log:
  +     5ms GET /ui -> 200 (end +23ms)
  +    18ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +29ms)
  +    20ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +34ms)
  +    22ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +29ms)
  +    63ms GET /v1/health -> 200 (end +78ms) [Authorization: Bearer <redacted>]
  +    85ms GET /v1/status -> 200 (end +109ms) [Authorization: Bearer <redacted>]
  +    85ms GET /v1/inbox -> 200 (end +113ms) [Authorization: Bearer <redacted>]
  +    86ms POST /v1/runs -> 200 (end +98ms) [Authorization: Bearer <redacted>]
  +    86ms GET /v1/competence -> 200 (end +109ms) [Authorization: Bearer <redacted>]
  +    86ms GET /v1/events?after=29 -> 200 (end +3482ms) [Authorization: Bearer <redacted>]
  +  2082ms GET /v1/status -> 200 (end +2106ms) [Authorization: Bearer <redacted>]
  +  2083ms GET /v1/inbox -> 200 (end +2108ms) [Authorization: Bearer <redacted>]
  +  2083ms POST /v1/runs -> 200 (end +2105ms) [Authorization: Bearer <redacted>]
  +  2083ms GET /v1/competence -> 200 (end +2105ms) [Authorization: Bearer <redacted>]
  +  4483ms GET /v1/events?after=29 -> FAILED(net::ERR_CONNECTION_REFUSED) (end +4485ms) [Authorization: Bearer <redacted>]
  +  4548ms POST /v1/runs -> FAILED(net::ERR_CONNECTION_REFUSED) (end +4548ms) [Authorization: Bearer <redacted>]
  +  6487ms GET /v1/events?after=29 -> FAILED(net::ERR_CONNECTION_REFUSED) (end +6488ms) [Authorization: Bearer <redacted>]
  +  6548ms POST /v1/runs -> FAILED(net::ERR_CONNECTION_REFUSED) (end +6549ms) [Authorization: Bearer <redacted>]
  +  8552ms POST /v1/runs -> 200 (end +8557ms) [Authorization: Bearer <redacted>]
  + 10489ms GET /v1/events?after=29 -> 200 (open stream) [Authorization: Bearer <redacted>]
  + 10494ms GET /v1/health -> 200 (end +10499ms) [Authorization: Bearer <redacted>]
  + 10499ms GET /v1/status -> 200 (end +10514ms) [Authorization: Bearer <redacted>]
  + 10500ms GET /v1/inbox -> 200 (end +10517ms) [Authorization: Bearer <redacted>]
  + 10500ms GET /v1/competence -> 200 (end +10516ms) [Authorization: Bearer <redacted>]
  + 10551ms POST /v1/runs -> 200 (end +10558ms) [Authorization: Bearer <redacted>]

### AC12-d runs answering 500 (stubbed route) shows the error in Runs only: PASS
- Runs: "Runs\nslice \n\nQA stub 500 for runs"
- other three filled without the error: true
- page errors: console.error: Failed to load resource: the server responded with a status of 500 (Internal Server Error) | console.error: Failed to load resource: the server responded with a status of 500 (Internal Server Error)
request log:
  +    10ms GET /ui -> 200 (end +33ms)
  +    30ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +41ms)
  +    30ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +46ms)
  +    32ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +41ms)
  +    74ms GET /v1/health -> 200 (end +81ms) [Authorization: Bearer <redacted>]
  +    84ms GET /v1/status -> 200 (end +102ms) [Authorization: Bearer <redacted>]
  +    86ms GET /v1/inbox -> 200 (end +104ms) [Authorization: Bearer <redacted>]
  +    86ms POST /v1/runs -> 500 (end +93ms) [Authorization: Bearer <redacted>]
  +    88ms GET /v1/competence -> 200 (end +106ms) [Authorization: Bearer <redacted>]
  +    88ms GET /v1/events?after=29 -> 200 (open stream) [Authorization: Bearer <redacted>]
  +  2085ms GET /v1/status -> 200 (end +2111ms) [Authorization: Bearer <redacted>]
  +  2086ms GET /v1/inbox -> 200 (end +2120ms) [Authorization: Bearer <redacted>]
  +  2086ms POST /v1/runs -> 500 (end +2094ms) [Authorization: Bearer <redacted>]
  +  2088ms GET /v1/competence -> 200 (end +2111ms) [Authorization: Bearer <redacted>]

### AC12-e panel network failure with the SSE stream kept open retries and recovers without a reconnect or new event: PASS
- trigger refresh (one event): {"burst":1,"events_max_id":30}
- inbox request failed at network level: +4081ms net::ERR_FAILED
- banner after the failure: null; retry: +6078ms 200 (1997 ms after the failed one)
- /v1/events requests before/after: 1/1; events max id after trigger/now: 30/30; inbox refilled: true; banner now: null
- page errors: console.error: Failed to load resource: net::ERR_FAILED
request log:
  +     4ms GET /ui -> 200 (end +15ms)
  +    14ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +23ms)
  +    14ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +28ms)
  +    14ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +21ms)
  +    62ms GET /v1/health -> 200 (end +73ms) [Authorization: Bearer <redacted>]
  +    78ms GET /v1/status -> 200 (end +104ms) [Authorization: Bearer <redacted>]
  +    79ms GET /v1/inbox -> 200 (end +104ms) [Authorization: Bearer <redacted>]
  +    79ms POST /v1/runs -> 200 (end +104ms) [Authorization: Bearer <redacted>]
  +    79ms GET /v1/competence -> 200 (end +106ms) [Authorization: Bearer <redacted>]
  +    80ms GET /v1/events?after=29 -> 200 (open stream) [Authorization: Bearer <redacted>]
  +  2077ms GET /v1/status -> 200 (end +2099ms) [Authorization: Bearer <redacted>]
  +  2077ms GET /v1/inbox -> 200 (end +2100ms) [Authorization: Bearer <redacted>]
  +  2079ms POST /v1/runs -> 200 (end +2093ms) [Authorization: Bearer <redacted>]
  +  2079ms GET /v1/competence -> 200 (end +2100ms) [Authorization: Bearer <redacted>]
  +  4080ms POST /v1/runs -> 200 (end +4096ms) [Authorization: Bearer <redacted>]
  +  4081ms GET /v1/status -> 200 (end +4099ms) [Authorization: Bearer <redacted>]
  +  4081ms GET /v1/inbox -> FAILED(net::ERR_FAILED) (end +4090ms) [Authorization: Bearer <redacted>]
  +  4082ms GET /v1/competence -> 200 (end +4101ms) [Authorization: Bearer <redacted>]
  +  6078ms GET /v1/inbox -> 200 (end +6088ms) [Authorization: Bearer <redacted>]

### AC12-f hung panel request aborts at 20 s with a panel-local timeout while the others work, then retries: PASS
- other three panels filled at +231ms; first competence request at +92ms
- Competence shows "request timed out" at +20158ms (20066 ms after its start); hung request failure: net::ERR_ABORTED (end +20091ms)
- other panels still working at timeout: true
- retry: +40095ms 200 (40003 ms after the first start)
- competence refilled: true
request log:
  +     7ms GET /ui -> 200 (end +26ms)
  +    24ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +33ms)
  +    25ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +42ms)
  +    26ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +35ms)
  +    78ms GET /v1/health -> 200 (end +87ms) [Authorization: Bearer <redacted>]
  +    90ms GET /v1/status -> 200 (end +111ms) [Authorization: Bearer <redacted>]
  +    91ms GET /v1/inbox -> 200 (end +114ms) [Authorization: Bearer <redacted>]
  +    92ms POST /v1/runs -> 200 (end +109ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/competence -> FAILED(net::ERR_ABORTED) (end +20091ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/events?after=30 -> 200 (open stream) [Authorization: Bearer <redacted>]
  +  2090ms GET /v1/status -> 200 (end +2107ms) [Authorization: Bearer <redacted>]
  +  2091ms GET /v1/inbox -> 200 (end +2110ms) [Authorization: Bearer <redacted>]
  +  2093ms POST /v1/runs -> 200 (end +2113ms) [Authorization: Bearer <redacted>]
  + 30091ms GET /v1/status -> 200 (end +30102ms) [Authorization: Bearer <redacted>]
  + 40095ms GET /v1/competence -> 200 (end +40108ms) [Authorization: Bearer <redacted>]

### AC12-g stream 503 retries with the R11 backoff and no disconnected line: PASS
- events requests: +95 ?after=30=503, +1102 ?after=30=503, +3108 ?after=30=503, +7116 ?after=30=503, +15123 ?after=30=200
- gaps between attempts (ms): 1007, 2006, 4008, 8007 (R11 backoff 1, 2, 4, 8 s)
- banners seen: none
- fifth attempt connected (200): true; panels filled: true
- page errors: console.error: Failed to load resource: the server responded with a status of 503 (Service Unavailable) | console.error: Failed to load resource: the server responded with a status of 503 (Service Unavailable) | console.error: Failed to load resource: the server responded with a status of 503 (Service Unavailable) | console.error: Failed to load resource: the server responded with a status of 503 (Service Unavailable)
request log:
  +     6ms GET /ui -> 200 (end +25ms)
  +    22ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +36ms)
  +    23ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +44ms)
  +    23ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +34ms)
  +    69ms GET /v1/health -> 200 (end +88ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/status -> 200 (end +128ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/inbox -> 200 (end +129ms) [Authorization: Bearer <redacted>]
  +    93ms POST /v1/runs -> 200 (end +127ms) [Authorization: Bearer <redacted>]
  +    94ms GET /v1/competence -> 200 (end +123ms) [Authorization: Bearer <redacted>]
  +    95ms GET /v1/events?after=30 -> 503 then closed by the page (net::ERR_ABORTED) (end +99ms) [Authorization: Bearer <redacted>]
  +  1102ms GET /v1/events?after=30 -> 503 then closed by the page (net::ERR_ABORTED) (end +1106ms) [Authorization: Bearer <redacted>]
  +  3108ms GET /v1/events?after=30 -> 503 then closed by the page (net::ERR_ABORTED) (end +3113ms) [Authorization: Bearer <redacted>]
  +  7116ms GET /v1/events?after=30 -> 503 then closed by the page (net::ERR_ABORTED) (end +7121ms) [Authorization: Bearer <redacted>]
  + 15123ms GET /v1/events?after=30 -> 200 (open stream) [Authorization: Bearer <redacted>]
  + 15134ms GET /v1/status -> 200 (end +15165ms) [Authorization: Bearer <redacted>]
  + 15135ms GET /v1/inbox -> 200 (end +15163ms) [Authorization: Bearer <redacted>]
  + 15137ms POST /v1/runs -> 200 (end +15166ms) [Authorization: Bearer <redacted>]
  + 15137ms GET /v1/competence -> 200 (end +15165ms) [Authorization: Bearer <redacted>]

### AC12-h reload after fragment removal shows the no-token instruction with no /v1 request: PASS
- filled before reload: true; body after reload: "anjir\n\nopen this page with `anjir ui`"; requests after reload: GET /ui=200, GET /ui/assets/index-Ctf73p-U.js=200, GET /ui/assets/vendor-O0ULxr_i.js=200, GET /ui/assets/index-Di0g_Ns-.css=200
request log:
  +     3ms GET /ui -> 200 (end +20ms)
  +    17ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +33ms)
  +    18ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +36ms)
  +    19ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +32ms)
  +    74ms GET /v1/health -> 200 (end +87ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/status -> 200 (end +124ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/inbox -> 200 (end +123ms) [Authorization: Bearer <redacted>]
  +    92ms POST /v1/runs -> 200 (end +108ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/competence -> 200 (end +117ms) [Authorization: Bearer <redacted>]
  +    92ms GET /v1/events?after=30 -> 200 (open stream) [Authorization: Bearer <redacted>]
  +  1349ms GET /ui -> 200 (end +1367ms)
  +  1366ms GET /ui/assets/index-Ctf73p-U.js -> 200 (end +1371ms)
  +  1366ms GET /ui/assets/vendor-O0ULxr_i.js -> 200 (end +1377ms)
  +  1366ms GET /ui/assets/index-Di0g_Ns-.css -> 200 (end +1368ms)

SUMMARY chromium: AC10-a=PASS AC10-b=PASS AC10-c/d/e=PASS AC11-a=PASS AC11-b=PASS AC11-c=PASS AC12-a=PASS AC12-b=PASS AC11-d + AC12-c=PASS AC12-d=PASS AC12-e=PASS AC12-f=PASS AC12-g=PASS AC12-h=PASS
```

## Raw output: WebKit

Install attempt: `PLAYWRIGHT_BROWSERS_PATH=<scratch>/pw/browsers npx playwright install webkit`:

```text
Downloading WebKit 26.6 (playwright webkit v2359) from https://cdn.playwright.dev/dbazure/download/playwright/builds/webkit/2359/webkit-ubuntu-24.04.zip
Error: Download failed: server returned code 403 body 'request blocked: no rule or allowlist entry allows host "cdn.playwright.dev"'. URL: https://cdn.playwright.dev/dbazure/download/playwright/builds/webkit/2359/webkit-ubuntu-24.04.zip
Downloading WebKit 26.6 (playwright webkit v2359) from https://playwright.download.prss.microsoft.com/dbazure/download/playwright/builds/webkit/2359/webkit-ubuntu-24.04.zip
Error: Download failed: server returned code 403 body 'request blocked: no rule or allowlist entry allows host "playwright.download.prss.microsoft.com"'. URL: https://playwright.download.prss.microsoft.com/dbazure/download/playwright/builds/webkit/2359/webkit-ubuntu-24.04.zip
Downloading WebKit 26.6 (playwright webkit v2359) from https://cdn.playwright.dev/builds/webkit/2359/webkit-ubuntu-24.04.zip
```

Driver run: `node driver.js webkit <scratch>/qa/run-webkit`, exit 0:

```text
engine: webkit; playwright 1.63.0
seed: {"seeded":true,"events_max_id":6}
[serve] anjir serve on http://127.0.0.1:44575 (read token: /tmp/claude-0/-home-user-anjir/07bfb8ee-6d55-519c-bc1c-c0ba53a7dd70/scratchpad/qa/run-webkit/home/api-token)
anjir ui --port 44575: http://127.0.0.1:44575/ui#token=<TOKEN>
committed static: index-Ctf73p-U.js, index-Di0g_Ns-.css, vendor-O0ULxr_i.js
ENGINE NOT RUN: webkit launch failed: browserType.launch: Executable doesn't exist at /opt/pw-browsers/webkit-2359/pw_run.sh
```

## Appendix A: driver (`<scratch>/qa/driver.js`, not committed as code)

```js
// R3 Task 11 Playwright driver (behavior-verifier scratch; copied into docs/evidence/r3/ui-playwright.md).
// Usage: PLAYWRIGHT_BROWSERS_PATH=... node driver.js <engine> <outdir>
// Serves the committed anjirlib/ui/static (no rebuild) through `anjir serve` on a seeded temporary ANJIR_DB home.
"use strict";
const path = require("path");
const fs = require("fs");
const net = require("net");
const { spawn, execFileSync } = require("child_process");
const PW = process.env.PW_MODULE;
const playwright = require(PW);

const REPO = process.env.ANJIR_REPO;
const QA = __dirname;
const engine = process.argv[2];
const OUT = process.argv[3];
const HOME = path.join(OUT, "home");
const ENV = {
  ...process.env,
  ANJIR_DB: path.join(HOME, "state.db"),
  CLAUDE_HOME: path.join(OUT, "claude"),
  CODEX_HOME: path.join(OUT, "codex"),
  ANJIR_REPO: REPO,
};
const ASSET_RE = /^[A-Za-z0-9][A-Za-z0-9_-]*\.(js|css)$/;
const R9 = new Set(["GET /v1/health", "GET /v1/status", "GET /v1/inbox", "GET /v1/competence", "POST /v1/runs", "GET /v1/events"]);
const NO_TOKEN_TEXT = "open this page with `anjir ui`";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const results = [];
let PORT, TOKEN, URL_UI, server = null;

function py(...args) {
  return JSON.parse(execFileSync("python3", [path.join(QA, "seed.py"), ...args], { env: ENV }).toString());
}
function anjir(...args) {
  return execFileSync("python3", [path.join(REPO, "anjir.py"), ...args], { env: ENV, cwd: OUT }).toString();
}
function freePort() {
  return new Promise((res) => {
    const s = net.createServer();
    s.listen(0, "127.0.0.1", () => {
      const p = s.address().port;
      s.close(() => res(p));
    });
  });
}
async function startServer() {
  server = spawn("python3", [path.join(REPO, "anjir.py"), "serve", "--port", String(PORT)], { env: ENV, cwd: OUT });
  server.stdout.on("data", (d) => log(`[serve] ${d.toString().trim()}`));
  server.stderr.on("data", (d) => log(`[serve stderr] ${d.toString().trim()}`));
  for (let i = 0; i < 100; i++) {
    try {
      const r = await fetch(`http://127.0.0.1:${PORT}/ui`);
      if (r.status === 200) return;
    } catch {}
    await sleep(100);
  }
  throw new Error("server did not start");
}
async function stopServer() {
  const s = server;
  server = null;
  const done = new Promise((r) => s.once("exit", r));
  s.kill("SIGTERM");
  await done;
}

let LOG = [];
function log(s) {
  LOG.push(s);
  console.log(s);
}

// Per-page request log with relative times.
function attach(page, t0) {
  const reqs = [];
  const rel = () => Date.now() - t0;
  page.on("request", (r) => {
    const u = new URL(r.url());
    const e = { t: rel(), method: r.method(), path: u.pathname, search: u.search, url: r.url(), status: null, failure: null, auth: null, req: r };
    r.allHeaders().then((h) => (e.auth = h["authorization"] ? "Bearer <redacted>" : null)).catch(() => {});
    reqs.push(e);
  });
  // status from the response headers: a streaming /v1/events answer never "finishes"
  page.on("response", (res) => {
    const e = reqs.find((x) => x.req === res.request());
    if (e) { e.status = res.status(); e.respAt = rel(); }
  });
  page.on("requestfinished", (r) => {
    const e = reqs.find((x) => x.req === r);
    if (e) e.end = rel();
  });
  page.on("requestfailed", (r) => {
    const e = reqs.find((x) => x.req === r);
    if (e) { e.failure = r.failure() ? r.failure().errorText : "failed"; e.end = rel(); }
  });
  const errors = [];
  page.on("pageerror", (e) => errors.push("pageerror: " + e.message));
  page.on("dialog", (d) => { errors.push("dialog: " + d.message()); d.dismiss().catch(() => {}); });
  page.on("console", (m) => { if (m.type() === "error") errors.push("console.error: " + m.text()); });
  return { reqs, errors, rel };
}
function fmtReqs(reqs) {
  return reqs.map((e) => `  +${String(e.t).padStart(6)}ms ${e.method} ${e.path}${e.search} -> ${e.status !== null ? e.status + (e.failure ? " then closed by the page (" + e.failure + ")" : e.end === undefined ? " (open stream)" : "") : e.failure ? "FAILED(" + e.failure + ")" : "pending"}${e.end !== undefined ? ` (end +${e.end}ms)` : ""}${e.auth ? " [Authorization: " + e.auth + "]" : ""}`.replaceAll(TOKEN, "<TOKEN>")).join("\n");
}
function v1(reqs) {
  return reqs.filter((e) => e.path.startsWith("/v1/"));
}
// review 2 finding 8: /v1/ requests in the R9 set; others only GET /ui, GET /ui/assets/<name>, GET /favicon.ico; no URL carries the token
function checkRequestLog(reqs) {
  const bad = [];
  for (const e of reqs) {
    if (e.url.includes(TOKEN)) bad.push(`token in URL: ${e.method} ${e.path}`);
    if (e.path.startsWith("/v1/")) {
      if (!R9.has(`${e.method} ${e.path}`)) bad.push(`outside R9: ${e.method} ${e.path}`);
      if (e.path === "/v1/events" && !/^\?after=\d+$/.test(e.search)) bad.push(`events query: ${e.search}`);
      if (e.path !== "/v1/events" && e.search !== "") bad.push(`query on ${e.path}: ${e.search}`);
    } else {
      const okStatic = e.method === "GET" && (e.path === "/ui" || e.path === "/favicon.ico" ||
        (e.path.startsWith("/ui/assets/") && ASSET_RE.test(e.path.slice("/ui/assets/".length))));
      if (!okStatic) bad.push(`non-/v1 request outside the allowed set: ${e.method} ${e.path}`);
      if (e.search !== "") bad.push(`query on ${e.path}: ${e.search}`);
    }
  }
  return bad;
}
async function sectionText(page, title) {
  return page.locator(`section:has(> h2:text-is("${title}"))`).innerText();
}
async function panelsFilled(page) {
  const out = {};
  for (const t of ["Sessions", "Inbox", "Runs", "Competence"]) out[t] = await sectionText(page, t);
  return out;
}
function filledOk(p) {
  return p.Sessions.includes("code-writer@pa") && p.Sessions.includes("pb") &&
    p.Inbox.includes("QA open block body") && p.Inbox.includes("<img src=x onerror=alert(1)>") &&
    p.Runs.includes("refused: QA refusal line") && p.Runs.includes("OK all green") && !p.Runs.includes("QA-PM-SESSION-ROW") &&
    p.Competence.includes("qa-actor") &&
    !Object.values(p).some((x) => /\nloading\b|request timed out/.test(x));
}
async function waitFilled(page, ms = 15000) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    try { if (filledOk(await panelsFilled(page))) return true; } catch {}
    await sleep(200);
  }
  return false;
}
async function banner(page) {
  const b = page.locator("p.banner");
  return (await b.count()) ? await b.first().innerText() : null;
}
async function waitFor(fn, ms, step = 100) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    const v = await fn();
    if (v) return v;
    await sleep(step);
  }
  return null;
}
function maxInWindow(times, win) {
  let best = 0;
  for (let i = 0; i < times.length; i++) best = Math.max(best, times.filter((t) => t >= times[i] && t < times[i] + win).length);
  return best;
}

async function runCase(browser, id, title, fn) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  const t0 = Date.now();
  const rl = attach(page, t0);
  let pass = false, notes = [];
  const note = (s) => notes.push(s);
  try {
    pass = await fn({ ctx, page, rl, note, t0 });
  } catch (e) {
    note("exception: " + (e && e.stack ? e.stack : e));
    pass = false;
  }
  if (rl.errors.length) note("page errors: " + rl.errors.join(" | "));
  await ctx.close().catch(() => {});
  const r = { id, title, pass, notes, reqlog: fmtReqs(rl.reqs) };
  results.push(r);
  log(`\n### ${id} ${title}: ${pass ? "PASS" : "FAIL"}`);
  for (const n of notes) log("- " + n.replaceAll(TOKEN, "<TOKEN>"));
  log("request log:\n" + r.reqlog);
  return r;
}

async function load(page) {
  await page.goto(URL_UI);
  return waitFilled(page);
}

async function main() {
  fs.mkdirSync(HOME, { recursive: true });
  fs.mkdirSync(ENV.CLAUDE_HOME, { recursive: true });
  fs.mkdirSync(ENV.CODEX_HOME, { recursive: true });
  log(`engine: ${engine}; playwright ${require(PW + "/package.json").version}`);
  log("seed: " + JSON.stringify(py("seed")));
  PORT = await freePort();
  await startServer();
  URL_UI = anjir("ui", "--port", String(PORT)).trim();
  TOKEN = fs.readFileSync(path.join(HOME, "api-token"), "utf8").trim();
  log(`anjir ui --port ${PORT}: ${URL_UI.replace(TOKEN, "<TOKEN>")}`);
  log("committed static: " + fs.readdirSync(path.join(REPO, "anjirlib/ui/static/assets")).join(", "));

  let browser;
  try {
    browser = await playwright[engine].launch();
  } catch (e) {
    log(`ENGINE NOT RUN: ${engine} launch failed: ${String(e.message).split("\n")[0]}`);
    await stopServer();
    fs.writeFileSync(path.join(OUT, "results.json"), JSON.stringify({ engine, notRun: String(e.message).split("\n")[0], results: [] }, null, 1));
    return;
  }
  log(`browser version: ${browser.version()}`);

  // ---- AC10 ----
  await runCase(browser, "AC10-a", "four panels fill from the seeded ledger", async ({ page, note }) => {
    const ok = await load(page);
    const p = await panelsFilled(page);
    note(`panels filled: ${ok}; Runs shows pm-session row: ${p.Runs.includes("QA-PM-SESSION-ROW")}`);
    for (const [k, v] of Object.entries(p)) note(`${k}: ${JSON.stringify(v.slice(0, 260))}`);
    return ok;
  });
  await runCase(browser, "AC10-b", "HTML message body is literal text, no img element", async ({ page, note, rl }) => {
    const ok = await load(page);
    await sleep(1500);
    const imgs = await page.locator("img").count();
    const inbox = await sectionText(page, "Inbox");
    const literal = inbox.includes("<img src=x onerror=alert(1)>");
    const dialogs = rl.errors.filter((e) => e.startsWith("dialog")).length;
    note(`filled=${ok}; img elements=${imgs}; literal text present=${literal}; dialogs=${dialogs}`);
    return ok && imgs === 0 && literal && dialogs === 0;
  });
  await runCase(browser, "AC10-c/d/e", "request log, storage/cookies empty, hash removed and path /ui", async ({ ctx, page, note, rl }) => {
    const ok = await load(page);
    await sleep(4000);
    const bad = checkRequestLog(rl.reqs);
    const st = await page.evaluate(() => ({ ls: localStorage.length, ss: sessionStorage.length, cookie: document.cookie, hash: location.hash, path: location.pathname, href: location.href }));
    const cookies = await ctx.cookies();
    const seen = [...new Set(v1(rl.reqs).map((e) => `${e.method} ${e.path}`))].sort();
    note(`filled=${ok}; /v1 pairs seen: ${seen.join(", ")}`);
    note(`request-log violations: ${bad.length ? bad.join("; ") : "none"}`);
    note(`Authorization header on every /v1 request: ${v1(rl.reqs).every((e) => e.auth)}; on any non-/v1 request: ${rl.reqs.filter((e) => !e.path.startsWith("/v1/")).some((e) => e.auth)}`);
    note(`localStorage.length=${st.ls} sessionStorage.length=${st.ss} document.cookie=${JSON.stringify(st.cookie)} context cookies=${cookies.length}`);
    note(`location.hash=${JSON.stringify(st.hash)} pathname=${st.path} href=${st.href}`);
    return ok && bad.length === 0 && st.ls === 0 && st.ss === 0 && st.cookie === "" && cookies.length === 0 &&
      st.hash === "" && st.path === "/ui" && v1(rl.reqs).every((e) => e.auth) && !rl.reqs.filter((e) => !e.path.startsWith("/v1/")).some((e) => e.auth);
  });

  // ---- AC11 ----
  await runCase(browser, "AC11-a", "verdict request sent after load (core send, recording fake adapter) appears as pending within 5 s", async ({ page, note, rl }) => {
    const ok = await load(page);
    await sleep(2500); // stream open, initial refreshes settled
    const pendingRcv = () => page.evaluate(() => [...document.querySelectorAll("section li")].filter((li) => li.querySelector("b")?.textContent === "pending" && li.textContent.includes("snd → rcv")).length);
    const before = await pendingRcv();
    const t = rl.rel();
    const s = py("verdict");
    const tSent = rl.rel();
    note(`before: pending snd → rcv items=${before}`);
    note(`core send result: ${JSON.stringify(s)}`);
    const seen = await waitFor(async () => (await pendingRcv()) > 0 ? rl.rel() : null, 5000, 50);
    note(`send started +${t}ms, returned +${tSent}ms; pending item visible at ${seen === null ? "never (5 s)" : "+" + seen + "ms (" + (seen - tSent) + " ms after send)"}`);
    const sentOk = s.results.rcv === "sent" && s.sent_events.length === 1 && s.sent_events[0].kind === "sent" && s.asks_verdict === 1 && s.status === "sent";
    return ok && before === 0 && sentOk && seen !== null && seen - tSent <= 5000;
  });
  await runCase(browser, "AC11-b", "burst of 20 events: at most 2 GET /v1/inbox in any 2 s window", async ({ page, note, rl }) => {
    const ok = await load(page);
    await sleep(3000);
    const tb = rl.rel();
    note("burst: " + JSON.stringify(py("burst", "20")));
    await sleep(8000);
    const times = rl.reqs.filter((e) => e.path === "/v1/inbox" && e.t >= tb).map((e) => e.t);
    const mx = maxInWindow(times, 2000);
    note(`GET /v1/inbox after burst at +${tb}ms: ${times.map((x) => "+" + x).join(", ")}; max in any 2 s window = ${mx}`);
    return ok && times.length >= 1 && mx <= 2;
  });
  await runCase(browser, "AC11-c", "event with path/error/HTML marker only in detail refreshes, marker never in DOM", async ({ page, note, rl }) => {
    const ok = await load(page);
    await sleep(3000);
    const M = "QAMARK" + Math.random().toString(36).slice(2, 10).toUpperCase();
    const tm = rl.rel();
    note("marker: " + JSON.stringify(py("marker", M)));
    const refreshed = await waitFor(() => rl.reqs.some((e) => e.path === "/v1/inbox" && e.t >= tm && e.status === 200), 6000);
    await sleep(1500);
    const html = await page.content();
    const text = await page.locator("body").innerText();
    const byId = await page.locator(`[id^="${M}"]`).count();
    note(`refresh after marker (GET /v1/inbox 200 after +${tm}ms): ${!!refreshed}; marker in page HTML: ${html.includes(M)}; in body text: ${text.includes(M)}; elements with marker id: ${byId}`);
    return ok && !!refreshed && !html.includes(M) && !text.includes(M) && byId === 0;
  });

  // ---- AC12 ----
  await runCase(browser, "AC12-a", "no fragment: R11 text, no /v1 request", async ({ page, note, rl }) => {
    await page.goto(URL_UI.split("#")[0]);
    await sleep(3000);
    const txt = await page.locator("body").innerText();
    note(`body: ${JSON.stringify(txt)}; /v1 requests: ${v1(rl.reqs).length}; request-log violations: ${checkRequestLog(rl.reqs).join("; ") || "none"}`);
    return txt.includes(NO_TOKEN_TEXT) && v1(rl.reqs).length === 0 && checkRequestLog(rl.reqs).length === 0;
  });
  await runCase(browser, "AC12-b", "wrong token: R11 text, no request after the first 401", async ({ page, note, rl }) => {
    await page.goto(URL_UI.split("#")[0] + "#token=" + "W".repeat(43));
    await sleep(5000);
    const txt = await page.locator("body").innerText();
    const v = v1(rl.reqs);
    const i401 = v.findIndex((e) => e.status === 401);
    note(`body: ${JSON.stringify(txt)}; /v1 requests: ${v.map((e) => e.method + " " + e.path + "=" + e.status).join(", ")}; after first 401: ${i401 < 0 ? "n/a" : v.length - i401 - 1}`);
    return txt.includes(NO_TOKEN_TEXT) && i401 === 0 && v.length === 1 && checkRequestLog(rl.reqs).length === 0;
  });
  await runCase(browser, "AC11-d + AC12-c", "server stop shows disconnected; restart with no new event reconnects after=<last id>, clears the line, re-fetches all four panels incl. a network-failed one", async ({ page, note, rl }) => {
    const ok = await load(page);
    await sleep(3000);
    const before = execFileSync("python3", [path.join(QA, "seed.py"), "maxid"], { env: ENV }).toString().trim();
    note(`filled=${ok}; events max id before stop: ${before}`);
    const tStop = rl.rel();
    await stopServer();
    note(`server stopped at +${tStop}ms`);
    const b1 = await waitFor(async () => { const b = await banner(page); return b && b.startsWith("disconnected, retrying") ? b : null; }, 5000);
    note(`banner after stop: ${JSON.stringify(b1)}`);
    // a panel request that fails at the network level while the server is down (Runs, via the slice filter)
    const tType = rl.rel();
    const input = page.locator("section:has(> h2:text-is('Runs')) input");
    await input.fill("r");
    await sleep(300);
    await input.fill("");
    const runsFailed = await waitFor(() => rl.reqs.some((e) => e.path === "/v1/runs" && e.t >= tType && e.failure && e.status === null), 5000);
    note(`Runs request failed at network level while down: ${!!runsFailed} (${rl.reqs.filter((e) => e.path === "/v1/runs" && e.t >= tType).map((e) => "+" + e.t + " " + (e.failure || e.status)).join(", ")})`);
    await sleep(2000);
    const after = execFileSync("python3", [path.join(QA, "seed.py"), "maxid"], { env: ENV }).toString().trim();
    const tStart = rl.rel();
    await startServer();
    const afterStart = execFileSync("python3", [path.join(QA, "seed.py"), "maxid"], { env: ENV }).toString().trim();
    note(`server restarted at +${tStart}ms; events max id while down: ${after}, after restart: ${afterStart} (no new ledger event: ${before === after && after === afterStart})`);
    const cleared = await waitFor(async () => (await banner(page)) === null ? rl.rel() : null, 40000);
    note(`disconnected line cleared at ${cleared === null ? "never (40 s)" : "+" + cleared + "ms"}`);
    await sleep(4000);
    const post = rl.reqs.filter((e) => e.t >= tStart);
    const ev = post.filter((e) => e.path === "/v1/events");
    const fresh = {};
    for (const [k, m, pth] of [["status", "GET", "/v1/status"], ["inbox", "GET", "/v1/inbox"], ["runs", "POST", "/v1/runs"], ["competence", "GET", "/v1/competence"]])
      fresh[k] = post.some((e) => e.method === m && e.path === pth && e.status === 200);
    note(`reconnect requests: ${ev.map((e) => e.path + e.search + "=" + e.status).join(", ")}; expected after=${before}`);
    note(`fresh 200 requests after restart: ${JSON.stringify(fresh)}`);
    const refilled = await waitFilled(page, 5000);
    note(`panels refilled after restart: ${refilled}; banner now: ${JSON.stringify(await banner(page))}`);
    return ok && b1 !== null && !!runsFailed && before === afterStart && cleared !== null &&
      ev.length >= 1 && ev[0].search === `?after=${before}` && ev[0].status === 200 &&
      Object.values(fresh).every(Boolean) && refilled && checkRequestLog(rl.reqs).length === 0;
  });
  await runCase(browser, "AC12-d", "runs answering 500 (stubbed route) shows the error in Runs only", async ({ ctx, page, note }) => {
    await ctx.route((u) => u.pathname === "/v1/runs", (route) => route.fulfill({ status: 500, contentType: "application/json", body: JSON.stringify({ error: "QA stub 500 for runs" }) }));
    await page.goto(URL_UI);
    await sleep(4000);
    const p = await panelsFilled(page);
    note(`Runs: ${JSON.stringify(p.Runs.slice(0, 200))}`);
    const othersOk = p.Sessions.includes("code-writer@pa") && p.Inbox.includes("QA open block body") && p.Competence.includes("qa-actor") &&
      !/QA stub 500/.test(p.Sessions + p.Inbox + p.Competence);
    note(`other three filled without the error: ${othersOk}`);
    return p.Runs.includes("QA stub 500 for runs") && othersOk;
  });
  await runCase(browser, "AC12-e", "panel network failure with the SSE stream kept open retries and recovers without a reconnect or new event", async ({ ctx, page, note, rl }) => {
    const ok = await load(page);
    await sleep(3000);
    let aborted = 0;
    await ctx.route((u) => u.pathname === "/v1/inbox", async (route) => {
      if (aborted === 0) { aborted++; return route.abort("failed"); }
      return route.continue();
    });
    const evBefore = rl.reqs.filter((e) => e.path === "/v1/events").length;
    const tTrig = rl.rel();
    note("trigger refresh (one event): " + JSON.stringify(py("burst", "1")));
    const failed = await waitFor(() => rl.reqs.find((e) => e.path === "/v1/inbox" && e.t >= tTrig && e.failure && e.status === null), 6000);
    const idAfterTrig = execFileSync("python3", [path.join(QA, "seed.py"), "maxid"], { env: ENV }).toString().trim();
    note(`inbox request failed at network level: ${failed ? "+" + failed.t + "ms " + failed.failure : "no"}`);
    const b = await waitFor(() => banner(page), 1500, 50);
    const retried = await waitFor(() => rl.reqs.find((e) => e.path === "/v1/inbox" && failed && e.t > failed.t && e.status === 200), 10000);
    note(`banner after the failure: ${JSON.stringify(b)}; retry: ${retried ? "+" + retried.t + "ms 200 (" + (retried.t - failed.t) + " ms after the failed one)" : "none"}`);
    await sleep(1000);
    const evAfter = rl.reqs.filter((e) => e.path === "/v1/events").length;
    const idNow = execFileSync("python3", [path.join(QA, "seed.py"), "maxid"], { env: ENV }).toString().trim();
    const filled = await waitFilled(page, 3000);
    note(`/v1/events requests before/after: ${evBefore}/${evAfter}; events max id after trigger/now: ${idAfterTrig}/${idNow}; inbox refilled: ${filled}; banner now: ${JSON.stringify(await banner(page))}`);
    return ok && !!failed && !!retried && evBefore === evAfter && idAfterTrig === idNow && filled && (await banner(page)) === null;
  });
  await runCase(browser, "AC12-f", "hung panel request aborts at 20 s with a panel-local timeout while the others work, then retries", async ({ ctx, page, note, rl }) => {
    let hung = 0;
    await ctx.route((u) => u.pathname === "/v1/competence", async (route) => {
      if (hung === 0) { hung++; return; } // never answered
      return route.continue();
    });
    await page.goto(URL_UI);
    const othersAt = await waitFor(async () => {
      const p = await panelsFilled(page);
      return p.Sessions.includes("code-writer@pa") && p.Inbox.includes("QA open block body") && p.Runs.includes("OK all green") ? rl.rel() : null;
    }, 10000);
    const first = rl.reqs.find((e) => e.path === "/v1/competence");
    note(`other three panels filled at ${othersAt === null ? "never" : "+" + othersAt + "ms"}; first competence request at +${first?.t}ms`);
    const toAt = await waitFor(async () => (await sectionText(page, "Competence")).includes("request timed out") ? rl.rel() : null, 30000, 100);
    note(`Competence shows "request timed out" at ${toAt === null ? "never" : "+" + toAt + "ms (" + (toAt - first.t) + " ms after its start)"}; hung request failure: ${first?.failure} (end +${first?.end}ms)`);
    const p2 = await panelsFilled(page);
    const othersStill = p2.Sessions.includes("code-writer@pa") && !p2.Sessions.includes("timed out") && p2.Inbox.includes("QA open block body") && p2.Runs.includes("OK all green");
    note(`other panels still working at timeout: ${othersStill}`);
    const retry = await waitFor(() => rl.reqs.find((e) => e.path === "/v1/competence" && e !== first && e.status === 200), 45000, 200);
    note(`retry: ${retry ? "+" + retry.t + "ms 200 (" + (retry.t - first.t) + " ms after the first start)" : "none"}`);
    const refilled = retry ? await waitFor(async () => { const t = await sectionText(page, "Competence"); return t.includes("qa-actor") && !t.includes("request timed out"); }, 5000) : false;
    note(`competence refilled: ${!!refilled}`);
    const timing = toAt !== null && toAt - first.t >= 19500 && toAt - first.t <= 22000;
    return othersAt !== null && othersAt < 20000 && timing && othersStill && !!retry && !!refilled;
  });
  await runCase(browser, "AC12-g", "stream 503 retries with the R11 backoff and no disconnected line", async ({ ctx, page, note, rl }) => {
    let n = 0;
    await ctx.route((u) => u.pathname === "/v1/events", async (route) => {
      if (n < 4) { n++; return route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: "too many event streams" }) }); }
      return route.continue();
    });
    const banners = [];
    await page.goto(URL_UI);
    const end = Date.now() + 22000;
    while (Date.now() < end) {
      const b = await banner(page);
      if (b) banners.push(`+${rl.rel()} ${b}`);
      await sleep(100);
    }
    const ev = rl.reqs.filter((e) => e.path === "/v1/events");
    const gaps = ev.slice(1).map((e, i) => e.t - ev[i].t);
    note(`events requests: ${ev.map((e) => "+" + e.t + " " + e.search + "=" + (e.status ?? e.failure ?? "open")).join(", ")}`);
    note(`gaps between attempts (ms): ${gaps.join(", ")} (R11 backoff 1, 2, 4, 8 s)`);
    note(`banners seen: ${banners.length ? banners.slice(0, 5).join(" | ") : "none"}`);
    const exp = [1000, 2000, 4000, 8000];
    const backoffOk = ev.length >= 5 && exp.every((x, i) => gaps[i] >= x - 50 && gaps[i] <= x + 1500);
    const filled = await waitFilled(page, 3000);
    note(`fifth attempt connected (200): ${ev[4]?.status === 200}; panels filled: ${filled}`);
    return backoffOk && banners.length === 0 && ev[4]?.status === 200 && filled;
  });
  await runCase(browser, "AC12-h", "reload after fragment removal shows the no-token instruction with no /v1 request", async ({ page, note, rl }) => {
    const ok = await load(page);
    await sleep(1000);
    const tr = rl.rel();
    await page.reload();
    await sleep(3000);
    const txt = await page.locator("body").innerText();
    const after = rl.reqs.filter((e) => e.t >= tr);
    note(`filled before reload: ${ok}; body after reload: ${JSON.stringify(txt)}; requests after reload: ${after.map((e) => e.method + " " + e.path + "=" + (e.status ?? e.failure)).join(", ")}`);
    return ok && txt.includes(NO_TOKEN_TEXT) && v1(after).length === 0 && checkRequestLog(after).length === 0;
  });

  await browser.close();
  await stopServer();
  fs.writeFileSync(path.join(OUT, "results.json"), JSON.stringify({ engine, results: results.map(({ id, title, pass, notes, reqlog }) => ({ id, title, pass, notes: notes.map((n) => n.replaceAll(TOKEN, "<TOKEN>")), reqlog })) }, null, 1));
  log(`\nSUMMARY ${engine}: ${results.map((r) => r.id + "=" + (r.pass ? "PASS" : "FAIL")).join(" ")}`);
}

main().catch(async (e) => {
  log("DRIVER ERROR: " + (e.stack || e));
  if (server) await stopServer().catch(() => {});
  process.exit(1);
});
```

## Appendix B: ledger helper (`<scratch>/qa/seed.py`, not committed as code)

```python
"""R3 Task 11 QA helper (behavior-verifier scratch, not committed as code).

Runs in-process against the ANJIR_DB in the environment, using the same core helpers the tests use.
  seed      seed the fixture ledger (two projects, sessions, inbox items, runs, competence events)
  verdict   AC11: core send with verdict=True through a recording fake adapter (review 2 finding 3 (b))
  burst N   AC11: write N plain events
  marker M  AC11: write one event whose detail carries unique path/error/HTML markers built from M
  maxid     print MAX(events.id)
"""
import json, os, sys, time

REPO = os.environ["ANJIR_REPO"]
sys.path.insert(0, REPO)
import anjir  # noqa: E402  the CLI module re-exports connect/upsert_session/tx/get_session as the tests use them
import anjirlib.core.occupancy as occupancy  # noqa: E402
import anjirlib.core.competence as competence  # noqa: E402
import anjirlib.core.send as core_send  # noqa: E402
import anjirlib.core.sessions as sessions_module  # noqa: E402
from anjirlib.core import db  # noqa: E402

XSS = "<img src=x onerror=alert(1)>"


class RecordingFake:
    """Adapter double: always alive, delivers by recording the text (no real agent)."""
    def __init__(self):
        self.sent = []

    def is_mid_turn(self, s):
        return False

    def current_model(self, s):
        return "qa-model"

    def is_alive(self, s):
        return True

    def deliver(self, s, text):
        self.sent.append((s["name"], text))


def conn():
    return anjir.connect(os.environ["ANJIR_DB"])


def msg(c, msg_id, recipient, conv, sender, body, *, status="sent", ago=3000, **cols):
    now = time.time()
    row = {"msg_id": msg_id, "recipient": recipient, "conv_id": conv, "sender": sender, "body": body,
           "status": status, "error": None, "created_at": now - ago, "updated_at": now - ago}
    row.update(cols)
    c.execute(f"INSERT INTO messages({','.join(row)}) VALUES({','.join('?' * len(row))})", tuple(row.values()))


def seed():
    c = conn()
    fake = RecordingFake()
    adapters = {"claude": fake, "codex": fake}
    # pa: seated `cc`, unseated `lone`, sender `snd`, recipient `rcv`; pb: `pbs`
    for name, native, project in (("cc", "qa-n-cc", "pa"), ("lone", "qa-n-lone", "pa"), ("snd", "qa-n-snd", "pa"),
                                  ("rcv", "qa-n-rcv", "pa"), ("pbs", "qa-n-pbs", "pb")):
        anjir.upsert_session(c, name, "claude", native, None, "/qa-w", None, None, adapters=adapters)
        c.execute("UPDATE sessions SET project_id=?, last_seen=? WHERE name=?", (project, time.time() - 90, name))
    orig = sessions_module.project_id
    sessions_module.project_id = lambda cwd: "pa"
    try:
        with anjir.tx(c):
            occupancy.occupy(c, anjir.get_session(c, "cc", "pa"), "code-writer", None, "register")
    finally:
        sessions_module.project_id = orig
    now = time.time()
    for cid, project in (("ca", "pa"), ("cb", "pb")):
        c.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions, created_at,"
                  " hops_auto) VALUES(?,?,0,12,2,?,0)", (cid, project, now))
    # pa: rcv's verdict request mq answered by snd's blocking mb -> an open block; mp a pending verdict request
    msg(c, "mq", "snd", "ca", "rcv", "verdict please", asks_verdict=1, answered_by="mb", expects_reply=0)
    msg(c, "mb", "rcv", "ca", "snd", "blocking: QA open block body", reply_to="mq", verdict="blocking",
        expects_reply=0, ago=100)
    msg(c, "mp", "lone", "ca", "snd", "QA seeded pending request", asks_verdict=1, ago=4000)
    # pb: a stale unanswered message whose body is HTML
    msg(c, "mx", "pbs", "cb", "pbs", XSS, ago=2000)
    # runs: executed, refusal, pm-session
    for rid, kind, verdict, line, started in (
            ("qa-run-exec", None, "OK", "OK all green", now - 600),
            ("qa-run-refusal", "refusal", None, "refused: QA refusal line", now - 500),
            ("qa-run-pm", "pm-session", None, "QA-PM-SESSION-ROW", now - 400)):
        v = {"id": rid, "slice": "r3", "phase": "qa", "seat": "behavior-verifier", "model": "qa-m",
             "project_id": "pa", "command": "QA-CMD", "cwd": "/qa-w", "log": "/qa-w/log", "started_at": started,
             "ended_at": started + 65, "exit_code": 0, "verdict": verdict, "verdict_line": line, "kind": kind,
             "stack": "browser", "tier": "mid", "containment": "clean", "actor": "qa-actor"}
        c.execute(f"INSERT INTO seat_runs({','.join(v)}) VALUES({','.join('?' * len(v))})", tuple(v.values()))
    for n, (actor, kind, model, stack, tier, result) in enumerate((
            ("qa-actor", "declare", "qa-m", "py", "mid", None),
            ("qa-actor", "calibration", "qa-m", "py", "mid", "pass"),
            ("qa-ghost", "calibration", "qa-gm", "ts", "low", "pass"))):
        competence.insert_event(c, competence.new_event(
            machine="qa", at=now - 1000 + n, kind=kind, actor=actor, model=model, stack=stack, tier=tier,
            source="decision", result=result, by="user"))
    c.commit()
    print(json.dumps({"seeded": True, "events_max_id": maxid(c)}))


def maxid(c=None):
    c = c or conn()
    return c.execute("SELECT COALESCE(MAX(id),0) FROM events").fetchone()[0]


def verdict():
    c = conn()
    fake = RecordingFake()
    before = maxid(c)
    msg_id, results = core_send.send(c, "ca", "snd", ["rcv"], "QA live verdict request", adapters={"claude": fake},
                                     verdict=True)
    ev = c.execute("SELECT id, kind, msg_id FROM events WHERE id>? AND kind='sent' AND msg_id=?",
                   (before, msg_id)).fetchall()
    row = c.execute("SELECT status, asks_verdict FROM messages WHERE msg_id=?", (msg_id,)).fetchone()
    print(json.dumps({"msg_id": msg_id, "results": results, "sent_events": [dict(r) for r in ev],
                      "status": row["status"], "asks_verdict": row["asks_verdict"], "deliveries": len(fake.sent)}))


def burst(n):
    c = conn()
    with db.tx(c):
        for i in range(n):
            db.event(c, "qa_burst", None, None, i=i)
    print(json.dumps({"burst": n, "events_max_id": maxid(c)}))


def marker(m):
    c = conn()
    with db.tx(c):
        db.event(c, "qa_marker", None, None, path=f"/{m}-PATH/secret", error=f"{m}-ERROR traceback",
                 html=f"<b id='{m}-HTML'>{m}-HTML</b>")
    print(json.dumps({"marker": m, "events_max_id": maxid(c)}))


if __name__ == "__main__":
    cmd = sys.argv[1]
    if cmd == "seed":
        seed()
    elif cmd == "verdict":
        verdict()
    elif cmd == "burst":
        burst(int(sys.argv[2]))
    elif cmd == "marker":
        marker(sys.argv[2])
    elif cmd == "maxid":
        print(maxid())
```
