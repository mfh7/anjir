blocking: Task 8 pins `ui/tsconfig.json` "exactly as spec R8", and that tsconfig fails `tsc --noEmit` with the TypeScript the approved list resolves today (7.0.2) on the plan's own `import "./app.css"`, so `pnpm --dir ui build` and AC9 cannot pass as planned (finding 1); AC11's live Inbox case cannot pass on a correct implementation (finding 2).

# R3 spec and plan review 1 (spec-reviewer, plan-reviewer, dry run)

- Spec: `docs/specs/2026-11-03-anjir-r3-design.md` revision 2, SHA-256 `5be364123716c4ef57edd9b2461f2d3045a5238f4c52e0eac06cdaad87f185f2`
- Plan: `docs/plans/2026-11-03-anjir-r3.md` revision 2, SHA-256 `80935431c3aafe287938de6650d761ddab5477a23070184f7846aa347a51e925`
- Design note: `docs/intent/r3.md`, SHA-256 `3a5fae03ed8aa2c25cd3143d165bea84cdeaf27d79c02f747bbe40046c2747f3` (equals the hash in the spec header)
- Reviewed tree: branch `r3` at `3aebc47`. Dry copy: a detached worktree of `3aebc47` in the reviewer's scratch directory (not in the repository).
- Review boundary (§2.1): the R3 first cut as the design note scopes it (decided choices 1-7 binding, choice 7 React + Vite + TypeScript included). Threat model: ledger text is attacker-influenced; the read token must not leak beyond the local user; no write reachable over HTTP. Out of boundary: FA principals, the office picture.
- Severity words: `close-now` / `follow-when-used` per §2.23. Only `close-now` blocks.

## Dry run record

| Check | Command / source | Result |
| --- | --- | --- |
| Traceability | `python3 scripts/traceability.py docs/specs/2026-11-03-anjir-r3-design.md docs/plans/2026-11-03-anjir-r3.md` | `OK: 13 requirements, 14 criteria, 12 tasks`, exit 0 |
| Full suite (the gate every task relies on, incl. `test_views`, `test_cli`, `test_competence`, `test_api`) | `python3 -m unittest discover -s tests -t tests` in the dry copy, Python 3 of this host | not green on this cloud host (Linux, root, Python 3.13.18), from host differences in modules R3 does not touch. Run 1 without `TMPDIR`: 1997 tests, failures 14, errors 217, skipped 12 (33 of the errors are `test_competence` `KeyError: 'TMPDIR'`). Run 2 with `TMPDIR` set to a scratch directory: 1997 tests, failures 87, errors 14, skipped 11, all in `test_seat_runner`, `test_pm_launcher`, `test_pi_*`, `test_pf_recorder`, `test_quota_lib`, `test_config_*`, `test_paths_so2a`, `test_ownership`, `test_foundation`, `test_support`, `test_seat_actor`, `test_verdicts` (runner, sandbox, Pi and path host checks). The files the plan names are green here: `test_views.py` 19 OK, `test_cli.py` 39 OK, `test_api.py` 58 OK, `test_competence.py` 184 OK (with `TMPDIR`). The count of record stays the pm's host gate (§2.16); this host cannot stand in for it |
| Cited code lines | `http.py:7-8, 12, 13, 33-57, 113-154, 174-203, 209, 221-223`; `registry.py:19-33, 50-55, 62-85`; `identity.py:23-25`; `operation.py:32`; `main.py:384-400, 559-560, 787-797, 841-844`; `views.py:150-187, 320-412 (loop 324-366), 436-459`; `sessions.py:247-258, 398-401, 539-552`; `competence.py:78-85, 699-718`; `cli/competence.py:115-116, 176-196`; `seat_runs.py:12, 42-46, 413-416`; `db.py:97-107, 160-172`; `ops_send.py:7`; `tests/test_api.py:517-536, 1158-1183`; `docs/roadmap.md:115`; `docs/decisions.md:8`; foundation spec `:117-128`; F12 at `bbe4f39` lines 70 and 239 | all hold as cited (F12 line 239 says more than the spec quotes, finding 4) |
| `registry.schema()` keywords in use | walk of `anjir serve --schema` | only `type`, `properties`, `required`, `additionalProperties`, `items`, `enum` (finding 9) |
| Node built-in TS runner (D11) | `node --test 'test/*.test.ts'` on a one-case `backoff.test.ts` importing `../src/backoff.ts`, Node v22.23.4 | pass 1, exit 0 (fact holds) |
| Approved packages (choice 7) | `pnpm add react react-dom` and `pnpm add -D vite @vitejs/plugin-react typescript @types/react @types/react-dom` in a scratch copy of `ui/package.json` | resolved react 19.3.1, react-dom 19.3.1, scheduler 0.28.0, vite 8.3.5 (rolldown 1.2.16), @vitejs/plugin-react 6.2.1, typescript **7.0.2**, @types/react(-dom) 19.3.0 |
| R8 tsconfig as written | `tsc --noEmit -p .` with `{strict, noEmit, jsx: react-jsx, allowImportingTsExtensions, erasableSyntaxOnly, include: [src]}` and `main.tsx` doing `import "./app.css"` (plan Task 8) | **exit 1**: `TS2882: Cannot find module or type declarations for side-effect import of './app.css'` (finding 1) |
| Same plus `"types": ["vite/client"]` | same | exit 0 |
| R8 Vite config | `vite build` with `base: "/ui/"`, `emptyOutDir`, `assetsDir: "assets"`, `sourcemap: false`, `modulePreload: {polyfill: false}`, `rollupOptions.output.manualChunks` → `vendor`, `react()` | exit 0; output `index.html`, `assets/index-*.js`, `assets/vendor-*.js`, `assets/index-*.css`; `manualChunks` accepted by Vite 8 without warning; two clean builds give the same names |
| Built `index.html` | read | one `<script type="module" crossorigin src="/ui/assets/index-*.js">`, one `<link rel="modulepreload" crossorigin href="/ui/assets/vendor-*.js">`, one stylesheet link; no inline script or style (finding 8) |
| R9 token scan of that build | `grep -cF` per token | vendor: `dangerouslySetInnerHTML` and `innerHTML` only; app chunk: none of the nine; list (b) holds for React 19.3.1 (spec fact and D10 confirmed) |
| Asset names vs `ASSET_RE` | names above | all match `^[A-Za-z0-9][A-Za-z0-9_-]*\.(js|css)$` |

## Findings

1. **`ui/tsconfig.json` "exactly as spec R8" fails the type check; Task 8 cannot reach AC9.**
   Location: spec R8 (tsconfig option list), D12; plan Task 8 Interfaces ("`ui/tsconfig.json` and `ui/vite.config.ts` exactly as spec R8", "styles come from `app.css` imported by `main.tsx`").
   Severity: close-now (a failed acceptance check as planned; the "exactly" wording bars the developer from the fix, so Task 8 ends `blocked:`). Dry run row "R8 tsconfig as written".
   Fix: R8 adds `"types": ["vite/client"]` to the tsconfig (the declarations ship inside the approved `vite`; this also types `import.meta`), or names `ui/src/vite-env.d.ts` with `/// <reference types="vite/client" />` in Ownership. State the TypeScript major the lockfile fixes (7.x resolves today; its defaults differ from 5.x: `noUncheckedSideEffectImports` is on). Recommend also listing `target`, `module: "ESNext"`, `moduleResolution: "bundler"`, `lib: ["ES2022", "DOM", "DOM.Iterable"]` so the check does not depend on compiler defaults, and say whether the R8 list is exhaustive or a minimum.

2. **AC11 "a message written to the ledger after load appears in the Inbox panel within 5 s" cannot pass for a plain message.**
   Location: spec AC11; plan Task 10 Review Focus.
   Reason: the Inbox panel is `open_verdicts_data` + `unanswered_data` (R2, D3). `unanswered_data` keeps only `stale`, `seen`, `expired` reply states (`views.py:180-181`); a fresh message is `unacked` until `STALE_AFTER` = 600 s (`views.py:108`, `adapters.py:16`). Only a block or a verdict request (`asks_verdict`, listed as `pending` at once, `views.py:160-167`) appears immediately.
   Severity: close-now (the AC fails on a correct implementation, or the QA driver bends the case).
   Fix: AC11 names "a verdict request (`anjir send --verdict`) written after load appears as a pending item"; the setup names the event it relies on (`sent`, `protocol.py:138`).

3. **`last_seen` joined by a second query races a concurrent bind.**
   Location: spec R1 ("plus `last_seen` from the `sessions` row of the same name"); plan Task 2 (`last_seen` joined by name from `sessions.session_rows(conn)`).
   Reason: the HTTP read connection runs in autocommit (`db.py:556`, `isolation_level=None`), so the loop's `SELECT * FROM sessions` and `session_rows` see different snapshots. A bind/rename between them (`sessions.py:395-401` deletes and re-inserts the row) gives a name with no `last_seen` row: a `KeyError` is a 500 for the whole Sessions panel. The loop already holds `s["last_seen"]`.
   Severity: follow-when-used (reopen: a 500 from `status` while a session binds).
   Fix: `session_status_rows` keeps `s` per row internally (e.g. returns `last_seen` in a side map keyed by row index, or the op reads both inside one `BEGIN`/`COMMIT` read transaction); at minimum the join uses `.get` and returns null, and AC1 states the null case.

4. **D1 / open question 1 leave out the F12 handover text on probing.**
   Location: spec baseline fact (F12 line 239), D1, open question 1.
   Reason: F12 at `bbe4f39` line 239 hands the backlog row "the revision 1.2 no-probe semantics" as input and says "Live-probe variants and any native-id field stay a principals/field decision of that row". The spec cites the same line for the field list only and reasons from `decisions.md:8` alone.
   Severity: follow-when-used (no wrong code; the pm decision lacks a cited input).
   Fix: quote both sentences in the baseline facts and in open question 1, so the pm's recorded reading covers the F12 handover, not only the 2026-09-27 row.

5. **Default session names carry a native-id prefix; the leak tests need chosen names.**
   Location: invariant "no `native_id` ... reaches HTTP"; AC1, AC3; plan Task 2 Review Focus (native id marker test).
   Reason: `_is_default_name` (`views.py:23-26`) shows auto names embed `nid[:8]` or `nid[-12:]`; `name`, `sender`, `recipient`, `requester` are returned (R1, R2), as `sessions` already does (`sessions.py:539`). The F12 BA note carried in line 239 (`.devrun/f12/facts/ba-2.md` N1) says the native-id test needs a chosen-name sender. A marker check on a full id passes vacuously; one on the prefix fails on correct code.
   Severity: follow-when-used.
   Fix: Task 2 fixture: every session in the leak case has a chosen name, and the native id marker is a unique string not used in any name; the invariant says that a default name's embedded prefix is outside it (already public via `sessions`).

6. **The "no excluded field reaches HTTP" invariant is wider than this slice can prove; `/v1/events` and `verdict_line` already carry such content.**
   Location: spec invariants (field list), R3, AC4; baseline fact on refusal text.
   Reason: (a) the existing stream sends each event's full `detail` JSON (`http.py:183-190`), which includes delivery `error` (`protocol.py:138`) and outbox `detail_path` (`outbox.py:192`, `:202`), and the page reads that stream (R10). (b) R3 returns `verdict_line`; a PF refusal stores its first message there (`seat_runs.py:221-247`), and P1 messages contain the TMPDIR path (`preflight.py:130-146`). The spec notes the path risk (fact on `process.md:203`) but keeps the field.
   Severity: follow-when-used (local, token-gated; nothing new is rendered from `detail`).
   Fix: scope the invariant to the four new operations' fields; record that `/v1/events` `detail` is foundation behaviour unchanged here and that the page uses only `id` from it (add to R10 and a Playwright check that no event `detail` text reaches the DOM); state that `verdict_line` and `override_reason` are returned as stored and may contain a path, or drop `verdict_line` for `kind='refusal'` rows.

7. **Reconnect does not refresh the panels; AC12 "refills the panels" depends on it.**
   Location: spec R10, R11, AC12; plan Task 9.
   Reason: after a server restart the stream reconnects with `after=<last id>`; if no event was written during the outage, nothing marks a panel dirty, and a panel whose request failed during the outage keeps its error. R11 says only "resumes".
   Severity: follow-when-used (AC12 may still pass by the 30 s `status` timer for one panel only).
   Fix: R10: every successful (re)connect of the stream marks all four panels dirty; R11: panel requests that failed at the network level are retried by the same scheduler, not left in error. Add a Task 7/9 unit or Playwright case "restart with no new event refreshes all four panels".

8. **The built `index.html` holds a `modulepreload` link; the planned static check does not allow it.**
   Location: spec R9(c); plan Task 8 Review Focus ("exactly one `<script>` ...; stylesheet links only under `/ui/assets/`").
   Reason: dry run row "Built `index.html`": Vite emits `<link rel="modulepreload" crossorigin href="/ui/assets/vendor-*.js">` (also with `polyfill: false`). A check that every `<link>` is a stylesheet fails on the real build.
   Severity: follow-when-used (found at Task 8; fix is a word).
   Fix: R9(c) and Task 8: `<link>` elements are `rel="stylesheet"` or `rel="modulepreload"`, each `href` under `/ui/assets/` and existing; `crossorigin` allowed.

9. **Task 6 mapping omits `required` and `additionalProperties`, yet "a keyword outside the mapping raises".**
   Location: plan Task 6 Interfaces and Review Focus.
   Reason: every schema in use carries `required` and `additionalProperties` (dry run row "registry.schema() keywords"); taken literally, the generator raises on `health`.
   Severity: follow-when-used.
   Fix: list both: `required` drives `?`; `additionalProperties: false` gives a closed interface; an `additionalProperties` schema object raises (none in use) unless mapped to `Record<string, T>`.

10. **Task 8 spans two stacks; Task 7's tier is low by the rule.**
    Location: plan Tasks 7, 8 (`Stack:`/`Tier:`); §2.24.
    Reason: (a) Task 8 is `typescript` but writes the Python R9 scanner and package/static-set checks in `tests/test_ui.py`; §2.24 asks to split where possible, and the scanner "takes a directory", so it can be written and mutation-tested on fixture directories before the build exists. (b) Task 7 is `mid` with the reason "TypeScript already exists in the repo"; there is no SSE parser in the repo (`pi-extension/anjir.ts` is no pattern for it), and a frame lost across a chunk boundary silently shows stale data, the same reason Task 9 gives for `high`. Tier rule 1/2 gives `high`.
    Severity: follow-when-used (a wrong label admits a different actor; §2.24 counts it as a finding).
    Fix: new Task 7b `Stack: python`, `Tier: high` (it is the guard for an HTML sink, tier rule 1): the R9 scan function and the package/static-set checks over fixture directories in `tests/test_ui.py`, class (a) mutmut; Task 8 keeps only the call of those checks on the real build. Task 7 `Tier: high`. Task 8 also bundles four panels, API client, error states, config and build; consider moving the panels to their own run if Task 8's first run exceeds one session.

11. **`status` with project `None` can differ from `anjir status` in a project with a seat/actor selection.**
    Location: spec R1 ("with the values `anjir status` computes ... under all projects"), D2; plan Task 2 (`config.effective(conn, None)`).
    Reason: the CLI resolves the roster for the cwd's project, also with `--all-projects` (`main.py:394-395`); `effective(conn, None)` has no selection (`config.py:150-185`), so an actor not selected in a project shows by name over HTTP and as `none` in the CLI.
    Severity: follow-when-used.
    Fix: R1 says the operation uses the installation roster (no project selection) and that rows can differ there; AC1 compares with `status_data` called with the same roster, as planned.

12. **Inbox probe cost is unbounded and not under open question 2.**
    Location: spec open question 2, D6.
    Reason: `unanswered_data` calls `reply_state` for every sent unanswered message of every project before its 20-row cap (`views.py:172-186`); each can read a recipient log from an offset (`send.py:22-40`) and probe liveness. D6 refreshes `inbox` on every event (≤ once / 2 s / page).
    Severity: follow-when-used.
    Fix: extend open question 2 to `inbox` with the same reopen event (an `inbox` request measured above 2 s).

13. **The token stays in browser history; R9 does not require removing it from the URL.**
    Location: spec R9, AC10; plan Task 8 ("never ... the URL after load").
    Reason: the fragment is never sent to the server, but the full URL with `#token=` lands in history (and browser sync). The plan line implies `history.replaceState`, which the spec neither requires nor tests; it also means a reload shows the R11 "open this page with `anjir ui`" text.
    Severity: follow-when-used (local-only token).
    Fix: R9: after reading the token the page calls `history.replaceState(null, "", "/ui")`; AC10 checks `location.hash === ""` after load; R11/reference docs say a reload needs `anjir ui` again.

14. **HTTP/1 connection limit: several open tabs starve the page silently.**
    Location: spec R10/R11, D5, D6.
    Reason: the server speaks HTTP/1.0 (`BaseHTTPRequestHandler` default) and each page holds one long stream; browsers allow 6 connections per host, so 6 tabs leave no connection for panel requests, which then hang with no error (no fetch timeout); the server also caps streams at 16 (`http.py:209`) and a stream on a closed tab is freed only at the next write (≤ 15 s heartbeat).
    Severity: follow-when-used.
    Fix: R11: panel requests have a timeout (e.g. 20 s, `AbortController`) that shows the panel error; a `503` on `/v1/events` retries under the R11 backoff without the "disconnected" line; reference docs name the one-tab expectation.

15. **AC2 pins `status_text`, which includes a host-dependent build notice.**
    Location: spec AC2; plan Task 1.
    Reason: `status_text` passes `notice=seat_runner.build_notice()` (`main.py:399`), which reads the installed runner record (`seat_runner.py:173-178`); a host with a differing runner prints an extra line.
    Severity: follow-when-used.
    Fix: the pin case renders `render.status(views.status_data(...))` with `notice=None`, or patches `build_notice`; it also patches `views.time.time` (status_data has no `now` argument, `views.py:367`, `:376`).

16. **`anjir ui --open` puts the token on a process command line.**
    Location: spec R7.
    Reason: `webbrowser.open(URL)` starts `open`/`xdg-open` with the URL as an argument, readable by other local users in `ps` while it runs; the token file is 0600 precisely against other users (foundation `:118`).
    Severity: follow-when-used.
    Fix: record it as an accepted risk in R7 / reference docs, or have `--open` open `http://HOST:PORT/ui` and tell the user to paste the printed URL (loses one-step convenience).

## Checked and holding (no finding)

- R6 placement before the token check keeps the Host check first; `url.path` is undecoded (`http.py:114`, `:121`), so `%2f`, `%2e`, `..` and a further `/` fail `ASSET_RE` before any file call; `/ui/../v1/health` is under `/ui/` and 404; `/uix` falls through to 401.
- `registry.call` validates input only; `limit` `"5"`, `5.0` and `true` fail `type: integer` and map to 400 (`registry.py:62-72`, `http.py:148-149`).
- `make_server` migrates the ledger before readers (`http.py:225`), so over HTTP the old-shape cases of AC3/AC4 arise only in-process, as the ACs place them.
- `competence` over HTTP: the same `config.effective(conn, None)` models and `read_events` the CLI uses (`cli/competence.py:115-116`, `:176-185`); `read_events` returns `[]` without the table.
- Task labels 1-6, 9, 11, 12 match the tier rule; Task 10 (`browser`, `mid`) is a `qa` run where labels only feed the row.
- Every Review Focus line maps to a test, a Playwright case or a mutation row; mutation classes (a)/(b) follow §2.3.
- The Global Constraints copy the spec invariants verbatim.

OK/blocking summary: findings 1 and 2 are `close-now`; 3-16 are `follow-when-used`.
