OK

# R3 spec and plan review 2 (spec-reviewer, plan-reviewer, dry run)

- Spec: `docs/specs/2026-11-03-anjir-r3-design.md` revision 3, SHA-256 `459c73e6c28a30ea0f9ad2f0248d1c696ea50ceca43c975d39175f47ce65c8a3`
- Plan: `docs/plans/2026-11-03-anjir-r3.md` revision 3, SHA-256 `7be33504e797eaba60a7892fd29c8ed026beba483c5dc85d8fd01611e424e28d`
- Design note: `docs/intent/r3.md`, SHA-256 `3a5fae03ed8aa2c25cd3143d165bea84cdeaf27d79c02f747bbe40046c2747f3` (equals the spec header)
- Previous review: `docs/evidence/r3/spec-plan-review-1.md` (revision 2, blocking on findings 1-2)
- Reviewed tree: branch `r3` at `128e7e7`. Dry copy: a detached worktree of `128e7e7` in the reviewer's scratch directory, outside the repository; the scratch build files were never committed.
- Review boundary (§2.1): the R3 first cut as the design note scopes it. Decided choices 1-7 are binding, including choice 7 (React + Vite + TypeScript, exactly the approved packages). Threat model: ledger text is attacker-influenced; the read token must not leak beyond the local user; no write may be reachable over HTTP. Out of boundary: FA principals and the office picture.
- Severity words: `close-now` / `follow-when-used` per §2.23. Only `close-now` blocks.

## Review 1 findings: closure check

| R1 finding | Where revision 3 answers it | Status |
| --- | --- | --- |
| 1 (close-now) tsconfig fails TS2882 | R8 lists every compiler option (exhaustive, with `types: ["vite/client"]`), D12, AC9; plan Task 9 | **closed**. Dry run: the frozen lockfile gives `tsc` 7.0.2; `tsc --noEmit` with R8's exact options and `import "./app.css"` exits 0; `vite/client.d.ts:43` declares `*.css`. See finding 4 for a separate one-character snag in the plan's `main.tsx` line. |
| 2 (close-now) AC11 plain message cannot appear | AC11, plan Task 11: a delivered verdict request, `sent` at `protocol.py:138` | **closed** for the contract. `open_verdicts_data` lists `asks_verdict=1 AND status='sent'` at once (`views.py:160-167`). Finding 3 covers how the QA driver produces a delivered request across the process boundary. |
| 3 `last_seen` second-query race | R1, AC1; plan Task 1 side map `last_seen_by_index` from the same `s` | closed (`views.py:324` loop holds `s`; no `session_rows` join) |
| 4 F12 handover on probing | baseline, D1, open question 1; plan Task 2 precondition | closed (both sentences quoted) |
| 5 chosen-name leak fixture | invariant, AC3; plan Task 2 | closed |
| 6 invariant too wide | invariant scoped to the four operations; R3, R10, AC4, AC11 | closed. Also note: stream `detail` carries `native_id` on `session_bound` / `session_renamed` (`sessions.py:393`, `:402`). The invariant's "may contain paths or errors" should say "native ids" too (finding 11). |
| 7 reconnect refresh | R10, R11, AC12; plan Tasks 10-11 | closed (see finding 6 for a cursor-reset gap the same path leaves open) |
| 8 modulepreload | R9(c); plan Tasks 8-9 | closed. The dry-run build emits exactly `script`, `modulepreload`, `stylesheet`, all `crossorigin` under `/ui/assets/`. |
| 9 schema keywords | plan Task 6 | closed |
| 10 stack split, Task 7 tier | new Task 8 (`python`, `high`, mutmut); Task 7 `high` | closed |
| 11 installation roster | D2, R1, AC1 | closed (`config.py:150-185`, `main.py:384-395`) |
| 12 inbox probe cost | open question 2 | closed (as follow-when-used) |
| 13 token in history | D13, R9 `history.replaceState`, AC10 `location.hash === ""` | closed |
| 14 HTTP/1 limits | R10-R11 timeout and 503 retry, R13 one-tab docs | closed (see finding 7 for the timeout's server-side half) |
| 15 AC2 host-dependent notice | AC2 patches `build_notice` and `views.time.time` | closed (finding 10 is a remaining time-zone point) |
| 16 `--open` argv | D13, R7, R13 accepted risk | closed |

## Dry run record

| Check | Command / source | Result |
| --- | --- | --- |
| Traceability | `python3 scripts/traceability.py docs/specs/2026-11-03-anjir-r3-design.md docs/plans/2026-11-03-anjir-r3.md` | `OK: 13 requirements, 14 criteria, 13 tasks`, exit 0 |
| Frozen install | `pnpm --dir ui install --frozen-lockfile` (pnpm 10.28.0, Node v22.23.4) on committed `ui/package.json` / `ui/pnpm-lock.yaml` | exit 0; react / react-dom 19.3.1, @types/react(-dom) 19.3.0, @vitejs/plugin-react 6.1.2, typescript 7.0.2, vite 8.3.5, matching spec R8. `pnpm --dir ui exec tsc --version` gives `Version 7.0.2`. It still passes after adding the R8 `test` / `build` scripts (scripts do not affect the lock). |
| R8 tsconfig as written | the exhaustive option set from R8 / Task 9, `include: ["src"]` | `tsc --noEmit` exit 0 on `main.tsx` + `App.tsx` + `backoff.ts` + `app.css`, after one fix to the plan's literal `main.tsx` line (finding 4). Without the fix: exit 1, `TS2345: Argument of type 'HTMLElement \| null' is not assignable to parameter of type 'Container'`. |
| R8 Vite config | `base: "/ui/"`, `outDir: "../anjirlib/ui/static"`, `emptyOutDir`, `assetsDir: "assets"`, `sourcemap: false`, `modulePreload: {polyfill: false}`, `rollupOptions.output.manualChunks` → `vendor`, `react()`; run as `pnpm --dir ui build` = `tsc --noEmit && vite build` | exit 0, no warning; output is `index.html`, `assets/index-*.js`, `assets/vendor-*.js`, `assets/index-*.css` and nothing else. All names match `ASSET_RE`. |
| Reproducibility | two `pnpm --dir ui build` runs, `sha256sum` of every output file | identical |
| R9 scan of that build | `grep -cF` for the nine tokens per chunk | app chunk: none; vendor chunk: `dangerouslySetInnerHTML` 1, `innerHTML` 2 only. List (b) holds. |
| Built `index.html` | read | one module script, one `modulepreload` link, one `stylesheet` link, all `crossorigin`, no inline script or style. Matches R9(c) revision 3. |
| D11 Node runner | `pnpm --dir ui test` = `node --test 'test/*.test.ts'`, one case importing `../src/backoff.ts` | pass 1, fail 0 |
| Existing tests the plan names | `python3 -m unittest discover -s tests -t tests -p FILE`, Python 3.13.18, `TMPDIR` set to a scratch directory | `test_views.py` 19 OK; `test_cli.py` 39 OK; `test_api.py` 58 OK; `test_competence.py` 184 OK |
| Full suite | `python3 -m unittest discover -s tests -t tests` in the dry copy, `TMPDIR` set | not finished when this review was pushed; the count of record stays the PM host gate (§2.16). Review 1 recorded this cloud host as not green in modules R3 does not touch (runner, sandbox, Pi and path host checks), and the four files the plan relies on are green above |
| Cited code lines | `http.py:7-8, 12-13, 20-57, 113-151, 166-203, 209-226`; `views.py:23-26, 45-47, 100-187, 198-210, 320-412`; `main.py:384-400, 555-560, 785-797, 838-846`; `seat_runner.py:173-178`; `protocol.py:134-138`; `seat_runs.py:12, 42-46, 410-416`; `operation.py:32-33`; `db.py:97-107, 160-172, 554-556`; `adapters.py:16`; `config.py:150-185`; `cli/competence.py:115-116, 176-196`; `competence.py:78-85, 699-718`; `sessions.py:247-258, 390-402, 503, 525-552`; `ops_core.py:7-15` (`events_max_id`); `tests/test_api.py:517-536, 1158-1183`; `ui/package.json`, `ui/pnpm-lock.yaml:9-33`; `vite/client.d.ts:43` | all hold as cited. `ops_send.py:7` is the docstring sentence on the core default map; the late read itself is in core `send`. That is still a valid precedent. |
| Spec/plan fact file | `.devrun/r3/facts/rev3-review-checks.md` | not in the repository (`.devrun/` is git-ignored), so this review cannot read it; the checks above were re-run instead (finding 12) |

## Findings

1. **Three Task 9 mutation rows name a focused command that cannot fail.**
   Location: plan Mutations (b), rows "`panels.tsx` render with `dangerouslySetInnerHTML`", "`vite.config.ts` drop the `vendor` chunk rule", "`vite.config.ts` set `base` to `/`"; each has focused command `pnpm --dir ui build && U test_ui.py`.
   Reason: per Task 8, `tests/test_ui.py` runs the guards on fixture directories only, "so the suite stays green before a real build exists". The real-tree scans and the static-set check run only through `python3 scripts/ui_checks.py --root .` (Task 8 Interfaces, Task 9 Review Focus, AC9-AC10). AC7's committed-build case checks only that "every `/ui/assets/` reference answers 200". After `base: "/"` the built page has no `/ui/assets/` reference, so that case passes with nothing to check. All three mutations survive the named command.
   Severity: follow-when-used (the correct command is in Task 9's Review Focus; reopen when a Task 9 mutation row is recorded as a survivor or as killed by the wrong command).
   Fix: change those three focused commands to `pnpm --dir ui build && python3 scripts/ui_checks.py --root .`, with expected failures "scan (a) names `panels.tsx` and the app chunk", "static set: no `vendor-*.js`; scan (a) `innerHTML` in the app chunk" and "R9(c): reference outside `/ui/assets/`". Optionally, AC7's committed-build case also asserts that every `script src` / `link href` in the page starts with `/ui/assets/` and that at least one exists once the real build is committed.

2. **The D6 scheduler has no owner: Task 9 and Task 10 each defer to the other.**
   Location: plan Task 9 `api.ts` ("schedules panel retries through the shared D6 scheduler/backoff"); Task 10 `live.ts` ("A scheduler refreshes a dirty panel ... Network-failed and timed-out panel calls use Task 9's retry scheduling through that same scheduler"); Mutations rows "9 | `api.ts` | omit retry scheduling ... with the stream held open".
   Reason: Task 9 must route retries through a scheduler that only Task 10's `live.ts` defines, and Task 10 points back to Task 9. The Task 9 mutation row needs the stream (Task 10) and a Playwright case (Task 11), so Task 9 cannot verify its own retry path. The likely outcomes are two schedulers, so retries bypass D6's per-panel in-flight limit and 2 s spacing, or a Task 9 stub that Task 10 rewrites. Either way R11's "retried through the same D6 scheduler" is only checked in Task 11, after both reviews. Today the D6/R11 timing contract (at most one request per panel per 2 s, never two in flight, backoff as minimum eligibility) is tested only through Playwright.
   Severity: follow-when-used (no AC fails as planned; reopen when Task 9 or 10 adds a second retry/refresh path, or the AC11 burst / AC12 retry cases fail in QA).
   Fix: name one file, e.g. `ui/src/scheduler.ts`: pure, injected clock and fetch function, no DOM or React. Assign it to Task 7 (same `typescript` / `high` labels, Node runner), with unit cases: a burst of 20 dirty marks gives ≤ 1 start per panel per 2 s; no start while a request is in flight; a failed or timed-out request becomes eligible only after `nextDelay`; a reconnect mark dirties all four. Task 9's `api.ts` and Task 10's `live.ts` then only call it. Move the Task 9 retry mutation row onto the unit test.

3. **AC11's live verdict request: `anjir send` cannot use a "fake adapter" in a separate process.**
   Location: spec AC11; plan Task 11 Review Focus ("send a new verdict request with `anjir send --verdict` to the fixture's successfully delivering recipient (fake adapter / deterministic fixture, no real agent)").
   Reason: the QA driver runs `anjir serve` and `anjir send` as CLI processes. A fake adapter map patched in the driver does not reach them. `anjir send` takes the sender from `sessions.caller_session(conn)` (environment identity, `main.py:1016`; `sessions.py:503`) and delivers through the real adapters (`adapters.py:393-425`: a Pi delivery needs an endpoint socket that acks within 10 s). Without that, the message ends `failed` (no `sent`, no pending item), and the case either fails on correct code or the driver bends it.
   Severity: follow-when-used (it surfaces at Task 11; reopen if the QA driver cannot produce a `sent` verdict request).
   Fix: Task 11 names the mechanism. Either (a) the seeded home has a registered sender whose native id the driver exports (`CLAUDE_CODE_SESSION_ID`, or the Pi equivalent) for the `anjir send` call, and a recipient Pi session whose endpoint is a driver-owned Unix socket in the QA run area that acks each line; or (b) the driver writes the request in-process against the same `ANJIR_DB` through the core send path with a recording fake adapter (`send.send(..., adapters=fake, verdict=True)`), which produces the same `sent` event. Drop "fake adapter" from the CLI wording.

4. **The plan's literal `main.tsx` line fails `tsc --noEmit` under R8's `strict: true`.**
   Location: plan Task 9 Interfaces, "`main.tsx`: `createRoot(document.getElementById("root")).render(<App />)`".
   Reason: dry run row "R8 tsconfig as written": `TS2345: Argument of type 'HTMLElement | null' is not assignable to parameter of type 'Container'`. With `getElementById("root")!` (or a null check that shows the R11 text) the type check and the build exit 0.
   Severity: follow-when-used (an interface line, not "exactly"; the developer fixes it at once).
   Fix: write `createRoot(document.getElementById("root")!)`, or "a missing `#root` throws", in Task 9.

5. **R10 dirties all four panels on the first stream connection too, so every page load fetches each panel twice.**
   Location: spec R10 ("Every successful stream connection or reconnection marks all four panels dirty"); plan Task 10.
   Reason: the first load reads `health` and then the four panels. The stream opens with `after=events_max_id`, so any event written in between is delivered anyway. Dirtying on the first connect adds a second `status` / `inbox` probe pass per load, which is the cost open question 2 tracks. AC10's request-log case still passes.
   Severity: follow-when-used (reopen with open question 2's trigger).
   Fix: dirty all panels on a re-connection after a stream end or failure, not on the first connection after a successful first load. Or keep it and say in D6 that it is intended.

6. **Event cursor is never reset when the server's ledger restarts below the page's last id.**
   Location: spec R10 (reconnect "with the last id seen"); plan Task 10 `live.ts`.
   Reason: `_stream_events` delivers only `id > after` (`http.py:183-184`). Suppose `anjir serve` is restarted against a ledger whose `MAX(events.id)` is below the page's cursor: a restored backup, another `ANJIR_DB` home on the same port (the token file is per home, `http.py:20-21`, so a different home usually gives a 401, but a restored ledger in the same home keeps the token). Then the reconnect dirties the panels once (R10), and every later event up to the old cursor is skipped silently. Only the 30 s `status` timer still refreshes. That is stale data with no visible sign.
   Severity: follow-when-used (reopen when a ledger is restored or replaced under a running page).
   Fix: R10: after each successful reconnect, read `GET /v1/health`; if `events_max_id` < the cursor, reset the cursor to `events_max_id` and dirty all panels. Add one `pnpm --dir ui test` case if the cursor logic sits in the pure scheduler or SSE module (finding 2).

7. **A 20 s panel timeout aborts only the browser side; the server keeps probing, and retries stack up.**
   Location: spec R11 (20 s `AbortController`, timeout "schedules a retry"); D6 ("never two at once for one panel"); open question 2.
   Reason: the handler thread runs `registry.call` to the end whatever the client does (`http.py:143-151`; `ThreadingHTTPServer`, one thread per request, `http.py:206`). After an abort the page counts the panel as free and retries after the backoff while the earlier probe is still running. A `status` slower than 20 s (open question 2 names one `lsof` per Codex session with a 5 s timeout, `adapters.py:581-590`) therefore keeps several identical probe passes running at once. When each late handler finally writes to the closed socket, `socketserver` prints a `BrokenPipeError` traceback on the `anjir serve` terminal (`_send` has no `OSError` guard, `http.py:105-111`; only `_stream_events` catches it, `:200`). D6's in-flight limit holds per page, not per server.
   Severity: follow-when-used (reopen with open question 2: a `status` or `inbox` request measured above 2 s, or a traceback seen in the `serve` terminal).
   Fix: record it under open question 2 as a known effect of the timeout. Recommend that a timed-out panel waits at least the next backoff step *and* 20 s before its retry. No server change is needed in this cut. If `_send` is touched in Task 4, catching `BrokenPipeError` / `ConnectionResetError` there is a one-line follow-up.

8. **AC10 / AC12 request-log assertions do not exclude the page's own static loads or the browser's favicon request.**
   Location: spec AC10 ("the request log holds only the R9 method and path pairs"), AC12 ("make no request after the first 401 (or none at all without a fragment)", "reload ... with no request"); plan Task 11.
   Reason: R9's list is `/v1/*` only. A Playwright request log also holds `GET /ui`, `GET /ui/assets/*`, and in some engines `GET /favicon.ico` (which answers 401 here, since it falls through to the token check). Taken literally, the cases fail on a correct page, and "no request at all" is impossible because the page load is itself a request.
   Severity: follow-when-used (reopen when the QA driver records these requests as FAIL or filters them silently).
   Fix: AC10 / AC12 and Task 11: the assertions cover requests whose path starts with `/v1/`. In addition, every non-`/v1/` request is `GET /ui`, `GET /ui/assets/<name>` or `GET /favicon.ico`, and no request at all carries the token in its URL.

9. **Root `.gitignore` change is redundant: `ui/.gitignore` already ignores `node_modules/`.**
   Location: spec Ownership ("Changed: ... `.gitignore` (`ui/node_modules/`)"); plan Task 9 Files.
   Reason: commit `3317d88` added `ui/.gitignore` with `node_modules/`. The frozen install in the dry copy left `ui/node_modules/` out of `git status`.
   Severity: follow-when-used.
   Fix: say "already ignored by `ui/.gitignore` (3317d88); no root change", or keep the root line as a deliberate duplicate. Either way the PM's staged-path check then expects it.

10. **AC2's literal `anjir status` pin can depend on the host time zone.**
    Location: spec AC2; plan Task 1.
    Reason: `render.py` formats times with `datetime.fromtimestamp` (`render.py:6`, `:11`). Patching `views.time.time` fixes `now` but not the zone. A literal expected string with any rendered timestamp then differs between the authoring Mac (WIB) and another gate host.
    Severity: follow-when-used (reopen when the pin fails on a host in another zone).
    Fix: the pin fixture renders no absolute timestamp, or the case sets `TZ=UTC` with `time.tzset()` and restores it, or it compares the output before and after the extraction on the same run rather than with a literal.

11. **Smaller contract wording.**
    Location and fix, each follow-when-used:
    (a) Spec invariants: the `/v1/events` `detail` sentence says "may contain paths or errors". `session_bound` and `session_renamed` details also carry `native_id` (`sessions.py:393`, `:402`). Add "native ids" so the accepted foundation exposure is stated in full.
    (b) Task 8: the stdlib checker reads `ui/tsconfig.json`. R8 should say that the file is strict JSON (no comments, no trailing commas), so `json.loads` is the parser, and that `pnpm-lock.yaml` is matched by its `importers` block lines, not by a YAML library (none is in stdlib).
    (c) Task 3 `competence`: "models from `config.effective(conn, None)["actors"]`" should say `{id: body.get("model")}`, as `_installation_models` does (`cli/competence.py:115-116`), so the R4 equality with the CLI holds for actors without a model.

12. **The cited revision-3 fact file is not reviewable.**
    Location: spec baseline ("Revision 3's current checks are separately recorded ... in `.devrun/r3/facts/rev3-review-checks.md`"); plan "Revision-3 verification input".
    Reason: `.devrun/` is git-ignored (`.gitignore`), so the file is not on `r3` and §2.13's "reviewers verify citations" cannot be done from the branch. This review re-ran the checks instead, and they agree with the claims (dry run record).
    Severity: follow-when-used (process evidence only).
    Fix: the PM keeps the file under `.devrun/r3/facts/` as §2.13 requires and, for cloud reviewers, quotes its command lines and exit codes in the review brief or copies it into the reviewer clone.

## Task sizing and labels (§2.24)

- Tasks 1 (`python`/`mid`, follows the C1 §6 extraction pattern), 2-4 (`python`/`high`, silent leak or auth bypass), 5-6 (`python`/`mid`, follow `serve` and `registry.check`), 7 (`typescript`/`high`, no SSE parser pattern in the repo), 8 (`python`/`high`, guard of an HTML sink), 9-10 (`typescript`/`high`), 11 (`browser`/`mid`, a `qa` run where labels feed the row only), 12 (`docs`/`mid`), 13 (`docs`/`low`, the PM runs it): every label matches the tier rule; no missing label.
- One stack per task after the review-1 split; Task 8 is Python only and Task 9 writes no Python.
- Task 9 stays the largest run: config, entry, API client, four panels, error states and the first committed build. Its parseable-boundary split clause, with §2.5's affected-boundary dry run, is adequate. Finding 2's move of the scheduler into Task 7 also makes Task 9 smaller.

## Checked and holding (no finding)

- Frozen install, exact tsconfig, Vite config, vendor chunk, reproducible hashes, R9 (a)-(c) and the Node runner all work with the committed lockfile on Node 22.23 (dry run record).
- The token persists across `anjir serve` restarts (`read_token(create=True)` rewrites only a missing or short token, `http.py:31-57`), so AC12's restart case keeps a valid page token.
- Headers are written unbuffered before the stream loop (`http.py:174-177`), so "successful (re)connection" is observable from `fetch` resolving with status 200.
- R3's allow-list covers no column outside the excluded or allowed sets that matters. Columns in neither list (`seat_address`, `sandbox_backend`, `write_list_hash`, `self_test`, `recorder_marker`, `host_platform`, `containment_checked_at`, `leader_started_at`) are simply not selected.
- R4 mirrors `_cmd_show` (`cli/competence.py:176-196`): the same unknown-actor rule and the same `show_report` call.
- The runtime runs from the checkout (`pyproject.toml` `package = false`), so the committed `anjirlib/ui/static/` needs no package-data entry.
- The Global Constraints copy the spec invariants verbatim; every Review Focus line maps to a test, a Playwright case or a mutation row (with finding 1's command correction).

OK/blocking summary: no `close-now` finding. Review 1's findings 1-16 are closed; findings 1-12 above are `follow-when-used`, recorded with their reopen events.
