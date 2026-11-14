OK

# R3 code review 1 (code-reviewer)

- Reviewed: `git diff master...r3` at `r3` = `c72d622`, excluding `docs/` and the minified bundles under `anjirlib/ui/static/assets/`. `anjirlib/ui/static/index.html` is included.
- Read: `docs/process.md` (§2.23 severity words), `docs/intent/r3.md`, spec rev 3, plan rev 3, `docs/evidence/r3/spec-plan-review-2.md`.
- Severity words: `close-now` / `follow-when-used` per `docs/process.md` §2.23. Only `close-now` blocks.
- Result: no `close-now` finding. Findings 1-8 below are `follow-when-used`, each with the event that reopens it.

## Commands run (cloud seat; Python 3, Node v22.23.4, pnpm 10.28.0; `TMPDIR` set to a scratch dir)

| Command | Result |
| --- | --- |
| `cd tests && python3 -m unittest test_office_api test_ui test_api test_views test_cli test_competence test_sessions test_pi_native_boundary` | `Ran 424 tests`, `OK`, exit 0 |
| `node --test ui/test/*.test.ts` (repo root) | 27 pass, 0 fail |
| `pnpm --dir ui install --frozen-lockfile && pnpm --dir ui build` | exit 0; vite 8.3.5 writes `index.html`, `index-Di0g_Ns-.css`, `index-S_uxeTTi.js`, `vendor-O0ULxr_i.js` (the committed names) |
| `git status --porcelain` after the build | empty: `anjirlib/ui/static` reproduces byte for byte |
| `python3 scripts/ui_checks.py --root .` | `ok`, exit 0 |
| Smoke (not the AC13 run): `anjir serve --port 7791` on a scratch `ANJIR_DB` home, the `anjir ui --port 7791` URL in headless Chromium (Playwright), a `seat_runs` row whose `verdict_line` is `<img src=x onerror=alert(1)>` and whose `command`/`cwd` hold markers | `location.hash` is `""` and the path is `/ui`; no `img` element and the body is shown as literal text; requests are `GET /ui`, the three assets, then only `GET /v1/health`, `/v1/status`, `/v1/inbox`, `POST /v1/runs`, `GET /v1/competence`, `GET /v1/events?after=0` (the fresh ledger's max id); a burst of 20 events with a `/MARKERPATH` detail gave 1 `GET /v1/inbox` in the next 5 s and no marker in the DOM; killing the server shows `disconnected, retrying in 4 s`; a restart with no new event clears it and the requests are `GET /v1/events?after=40`, `GET /v1/health`, then all four panels |

## Checked and holding

- **Token-free routes.** `http.py` `_route` runs the unchanged Host check first, then sends only `url.path == "/ui"` or a path under `/ui/` to `_static`. Everything else, `/uix` included, still goes to the bearer check. `_static` never reads the token. It joins a name only after `ASSET_RE.fullmatch` (no `/`, `%`, `.` prefix or `..`). It serves only when `isfile` holds and `dirname(realpath)` equals the realpath of the assets directory (or of the static root for `index.html`). The 404 body names the request path, never a file path. POST is 405. The R6 headers and CSP are set on every 200. `test_ui.py` sends every AC7 raw path plus `%00`, `%2d`, `.JS`, a backslash, `//` and the outside symlink, and checks that no static dir, outside path, token or secret bytes appear in any body. A `;params` suffix (`urlparse` moves it out of `path`) serves the same file, which is harmless.
- **Field allow-lists.** `status` projects exactly the R1 keys from the helper rows. `last_seen` comes from `last_seen_by_index`, filled in the same loop iteration as its row (`views.py`), and the rebind tests would fail a join by name. `inbox` returns the view items as they are, plus `project_id`. The view functions build those items field by field (`views.py:150-187`), so they cannot hold `error` or `detail`. `runs` builds its SELECT only from `RUN_FIELDS` intersected with `PRAGMA table_info`, filters out `pm-session`, and lets errors other than "no such table" propagate. `competence` mirrors `_cmd_show` and uses the `(body or {}).get("model")` models (review 2 finding 11c, with a test). Every output schema is `additionalProperties: false` and checked over HTTP. The leak fixtures use chosen names, and every marker is placed in a column the CLI read model really renders (`test_fixture_reaches_the_excluded_fields_in_the_cli_read_model` guards the test itself).
- **Ledger text reaching the DOM.** `panels.tsx` renders ledger strings only as JSX text children or inside `<details>`/`<summary>` text. It has no `href`, `src`, `srcDoc`, `ref` or `dangerouslySetInnerHTML`. Stream `event`/`data` text never leaves `live.ts`: only `ev.id` is read. The smoke confirms both points.
- **Token handling.** `readToken` reads the fragment and calls `history.replaceState(null, "", "/ui")` before any request. The token lives in a module variable only and travels only in `Authorization`. The token is `secrets.token_urlsafe(32)`, so it never sits in a query string, storage or React state.
- **Scheduler.** There is one pure `Scheduler` (review 2 finding 2 is closed): Task 7 owns it, api.ts and live.ts only call it, and it has no second retry path. Spacing is measured from `lastStart`, with no start while a request is in flight and backoff as the earliest retry time. A timeout keeps the panel in flight until at least 20 s plus the next backoff step have passed (review 2 finding 7's advice). The unit cases would catch a missing spacing rule, a missing in-flight limit or missing backoff.
- **Cursor.** A reconnect reads `health`. If `events_max_id` is below the cursor, the cursor drops to it and the stream reopens (review 2 finding 6 is closed). A ledger that was restored but has already grown past the old cursor loses only past signals, and the refresh of all panels on reconnect covers those. Each connection gets a fresh parser.
- `anjir ui`: matches R7 and AC8, imports the API module at call time and writes nothing. `views.status_data` output is unchanged (the AC2 pin was written before the extraction, and the time zone is pinned). The `test_pi_native_boundary` op-set pin and the `test_sessions` F6 seam allowance are the minimal test edits.
- Build config matches R8 (`codeSplitting.groups` is the vendor rule for Vite 8 / rolldown). The built `index.html` has one module script, one `modulepreload` and one stylesheet, all under `/ui/assets/` and all `crossorigin`, with no inline script or style.

## Findings

1. **A first load whose `health` fails opens the stream at `after=0` and replays the whole ledger.**
   Location: `ui/src/App.tsx:20`, `ui/src/live.ts:62`, `ui/src/live.ts:90`, `ui/src/api.ts:222`.
   Severity: follow-when-used.
   Failure scenario: the server restarts, or `health` times out or answers non-200, between the page load and the first `GET /v1/health`. `eventsMaxId` then stays `null`, `startLive(null)` starts `loop(0)`, and the first connection skips the health reconcile (`if (!first)`). When the stream connects, the server sends every event since id 0 in batches of 500 (`http.py` `_stream_events`). On a large ledger that is minutes of traffic, and each chunk causes a dirty mark (coalesced, but the page churns). It also breaks R10's `after=<events_max_id from health>`.
   Fix: when `firstCursor` is `null`, treat the first connection like a reconnect: read `health` and set `cursor = events_max_id` before reading frames. Or keep retrying `health` under the backoff before opening the stream.
   Reopens: a Task 11 or real request log that shows `GET /v1/events?after=0` on a non-empty ledger.

2. **The stream has no inactivity timeout, so a silent server leaves the page stale with no banner.**
   Location: `ui/src/live.ts:102-107` (`await reader.read()` with no deadline); the server pings every `HEARTBEAT_S = 15` s (`anjirlib/api/http.py:15`, `:238`).
   Severity: follow-when-used.
   Failure scenario: the `anjir serve` process is stopped with SIGSTOP or wedged in a long probe, or the laptop sleeps and resumes so the TCP socket is half-open. `read()` never resolves or rejects. The page shows no `disconnected` line, and events are not seen. Only the 30 s `status` timer still refreshes, and it also hangs until its 20 s timeout.
   Fix: track the time of the last received byte, including `: ping`. When nothing has arrived for 3 × 15 s, call `ctl.abort()` and go through the normal network-failure path (banner plus backoff).
   Reopens: a page found stale with no banner, or a Task 11 hung-stream case.

3. **The backoff resets on any 200, so a stream that closes right after its headers reconnects every 1 s and refreshes all four panels each time.**
   Location: `ui/src/live.ts:87` (`attempt = 0` on every 200), with `markAllDirty()` on each connection. Server side: `_stream_events` sends the headers before `db.connect(..., readonly=True)` (`anjirlib/api/http.py:221-223`).
   Severity: follow-when-used.
   Failure scenario: the ledger becomes unreadable for the server process (file replaced, permission change, disk error). Then `db.connect` raises after the 200 headers. Each reconnect gets 200 and then EOF. The page resets `attempt` to 0, sleeps 1 s, and reconnects, and every cycle marks all panels dirty. `status` runs its probes (one `lsof` per Codex session) every 2 s forever, with no banner.
   Fix: reset `attempt` only after the connection has delivered at least one byte or stayed open for a minimum time (for example 15 s, one heartbeat). Otherwise keep growing the backoff.
   Reopens: a reconnect loop seen in a request log, or open question 2's cost trigger.

4. **The Node tests do not exercise the stream loop or the panel retry path; one assertion cannot fail.**
   Location: `ui/test/live.test.ts:11-12` and `:16-17`. `afterConnect` returns the literal `markAll: true`, so the "marks all panels dirty" assertion is a tautology. `loop()` (`ui/src/live.ts:64-131`) and `fetchPanel` (`ui/src/api.ts:155-187`) have no unit test.
   Severity: follow-when-used.
   Failure scenario: each of these wrong implementations passes `node --test ui/test/*.test.ts` and `test_ui.py`:
   - `loop` never calls `markAllDirty()` after a connect;
   - `loop` reconnects with `after=0`;
   - `loop` treats a 503 as a network failure (shows the banner);
   - `fetchPanel` calls `done(panel, false)` at once on timeout (retry after 1 s instead of after 20 s or more);
   - `fetchPanel` does not halt on a panel 401.

   Only the Task 11 Playwright cases and the manual mutation rows (plan Mutations (b), rows 9-10) can catch them, and none of those has run yet (`docs/evidence/r3/ui-playwright.md` does not exist).
   Fix: move the loop body behind injected `fetch`/`sleep`/`health` functions (same style as `Scheduler`). Add Node cases for the reconnect cursor, the reset-and-reopen path, 401 → halt, 503 → no banner, and the first-connect dirty mark. Test the timeout floor of `fetchPanel` with an injected clock. Change the tautological assertion to observe a real `markAllDirty` call.
   Reopens: Task 11 records any of the mutation rows above as survived or not run, or `live.ts` / `api.ts` change again.

5. **The committed-build test passes when the page has no `/ui/assets/` reference at all.**
   Location: `tests/test_ui.py:165` (`for ref in re.findall(rb'/ui/assets/...')`).
   Severity: follow-when-used.
   Failure scenario: a build with `base: "/"` references `/assets/...`. The loop finds no reference and passes. Only `python3 scripts/ui_checks.py --root .` catches it, and the unittest suite does not run that command (its CLI test runs on a fixture root, `tests/test_ui.py:379`). Review 2 finding 1 left this optional; it is still open.
   Fix: in `test_committed_index_and_references`, assert at least one reference. Also assert that every `script src` / `link href` in the committed page starts with `/ui/assets/`, or call `ui_checks.check_html(<repo root>)` and `check_static_set(<repo root>)` and expect `[]`.
   Reopens: a rebuilt `anjirlib/ui/static/` committed without a `ui_checks.py --root .` record.

6. **The token-free 404/405 answers echo the request path without `X-Content-Type-Options: nosniff`, and a client gone mid-answer still prints a traceback.**
   Location: `anjirlib/api/http.py:111-117` (`_send`), called from `_static`'s 404/405 paths.
   Severity: follow-when-used.
   Failure scenario: today this is not exploitable: browsers percent-encode `<`/`>` in paths and do not render `application/json` as HTML. Still, these are now the only unauthenticated answers that reflect caller input, and they lack the `nosniff` that the 200 path sets. Separately, a client that disconnects before a late `_send` gets a `BrokenPipeError` traceback on the `anjir serve` terminal (review 2 finding 7, unchanged).
   Fix: add `X-Content-Type-Options: nosniff` in `_send`, which covers every JSON answer, and wrap the `wfile.write` in `_send` with the same `except OSError: pass` that `_static` uses.
   Reopens: a traceback seen in the `serve` terminal, or a new token-free route.

7. **A hand-edited fragment with a bad `%` sequence leaves the page on "loading" with no instruction.**
   Location: `ui/src/api.ts:57` (`decodeURIComponent` with no guard).
   Severity: follow-when-used.
   Failure scenario: `#token=%E0` (a typo or truncated paste). `URIError` rejects `start()` before `halt()`. No request is made (safe), but R11's `open this page with \`anjir ui\`` never appears. Links printed by `anjir ui` never hit this, because the token is `token_urlsafe`.
   Fix: wrap the decode in `try`/`catch` and treat a failure as "no token" (`halt()`).
   Reopens: a user report of a blank page from a pasted link.

8. **`_project_ids` swallows every exception into `project_id: null`.**
   Location: `anjirlib/api/ops_views.py:88`.
   Severity: follow-when-used.
   Failure scenario: the items come from a JOIN with `conversations`, so a missing conversation can only come from a concurrent delete, and `get_conv` then raises `AnjirError`. `except Exception` also turns a real `sqlite3` error, such as a busy or corrupt ledger, into items grouped under "(no project)" with HTTP 200, which hides the fault.
   Fix: catch `AnjirError` only, or read `SELECT project_id FROM conversations WHERE id=?` directly and map a missing row to `None`.
   Reopens: inbox items shown under "(no project)" whose conversation has a project.

## Outside this review (status, not findings)

- Tasks 11 (Playwright evidence, AC10-AC13 per engine), 12 (docs, R13/AC14) and 13 (release) are not on `r3` yet. The smoke above is a single Chromium run in the reviewer's scratch area, not the AC13 record.
- The plan's manual mutation table (b) and the mutmut results for class (a) are under `.devrun/` (git-ignored), so this review could not check them. The reviewer reasoned about the mutation rows instead (finding 4).
