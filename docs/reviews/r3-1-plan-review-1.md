OK

# R3.1 plan review 1 (seat plan-reviewer)

- Reviewed: `docs/plans/2026-11-04-anjir-r3-1.md`, revision 1, at `9c62ca5` on `r3-1`.
  `sha256sum` = `6a0b2b91c9fe12d5dcf33aa88de5246b00f49d6241132abbbbfa7415ddc14dbb` (matches the stated prefix
  `6a0b2b91c9fe`).
- Against: spec `docs/specs/2026-11-04-anjir-r3-1-design.md` revision 1 (hash on plan line 3 matches the
  decision row), spec review `docs/reviews/r3-1-spec-review-1.md`, the pm's dispositions m1–m12 in the
  2026-11-04 row "R3.1 spec approved at revision 1" (`docs/decisions.md`, last row), `docs/intent/r3-1.md`,
  `DESIGN.md`, `docs/evidence/r3-1/package-spike.md`, `docs/process.md` §2.12–§2.16 and §2.24, and the code
  each contract names.
- Verdict: `OK`. None of the findings below would lead to a wrong implementation. Every requirement R1–R16 and
  every disposition m1–m12 lands in a task with named tests or mutation rows. All findings are **minor**. Most
  of them ask for one more sentence in a task, so that a mid-tier developer working one task per run does not
  have to guess. Under the 2026-11-01 decision row, the pm can fold them into the developer brief of the task
  each one names, without a plan revision.

## Dry-run record

Everything ran in a detached scratch worktree of `9c62ca5`, which I removed afterwards. Nothing was
installed, committed or pushed from it. `pnpm` was not used. `U FILE` =
`python3 -m unittest discover -s tests -t tests -p FILE`, as in the plan.

### Baseline at `9c62ca5`

| Command | Result |
| --- | --- |
| `python3 scripts/traceability.py docs/specs/2026-11-04-anjir-r3-1-design.md docs/plans/2026-11-04-anjir-r3-1.md` | `OK: 16 requirements, 16 criteria, 13 tasks`, exit 0 |
| `U test_office_api.py` | `Ran 45 tests … OK` |
| `U test_views.py` | `Ran 19 tests … OK` |
| `U test_cli.py` | `Ran 39 tests … OK` |
| `U test_ui.py` | `Ran 71 tests … OK` |
| `node --version`; `cd ui && node --test 'test/*.test.ts'` (no `node_modules`, no pnpm) | `v22.23.4`; `# tests 41 # pass 41 # fail 0` |

The last row shows that the Node-only unit tests of Tasks 6–11 run without an install, so their red/green
steps work before and after Task 5. `B` and the real-tree `G` need the Task 5 install and were not run.

### Task 2 (Python, high): status age filter, `actor_id`, side metadata

I applied the Task 2 contract to `views.session_status_rows` and `ops_views.status` exactly as written
(described here, not reproduced): keyword-only `dead_older_than_days=None, now=None, metadata=None`; the
age test placed after the hidden-auto `continue`; `actor_id` captured from the same `_party_actor_id(conn, view)`
value that already feeds `actor` (`views.py:362-363`), into an index-keyed map next to `last_seen_by_index`;
`hidden_dead_old` ordered by project id with null last; the operation validates `< 1` before any probe and
passes its one `now` (`ops_views.py:69`). The `status_data` call (`views.py:381-383`) stayed unchanged.

| Command (prototype applied) | Result |
| --- | --- |
| `U test_views.py` | `Ran 19 tests … OK`, so the golden S1–S9 and CLI-shared rows are unchanged (m3 holds) |
| `U test_cli.py` | `Ran 39 tests … OK` |
| `U test_office_api.py` | `FAILED (failures=3)`: `test_ac1_result_passes_the_output_schema_and_has_only_r1_keys`, and `test_ac1_rows_equal_status_data_rows_plus_last_seen` (both subtests) |
| `U test_ui.py` before regeneration | `FAILED (failures=2)`: `test_generated_file_equals_the_committed_bytes_and_two_runs_agree`, `test_health_schema_keeps_required_and_additional_properties` (StatusInput pin at `tests/test_ui.py:994-995`) |
| `python3 scripts/ui_types.py > ui/src/api-types.ts`, run twice, `cmp` | identical; diff adds `dead_older_than_days?: number;` and `actor_id: string \| null;` |
| `U test_ui.py` after regeneration | `FAILED (failures=1)`: only the StatusInput pin |
| `ui_types.declaration` on `{"type":["string","null"],"enum":["seat","session",null]}` and on a `hidden_dead_old` array of objects | `k: null \| "seat" \| "session";` and `p: ({ count: number; project_id: string \| null })[];`, so m8 needs no generator change |

Conclusion: the contract can be implemented as written. The existing rebind tests (`test_office_api.py:497-527`)
still pass, because they wrap the real function through `*a, **kw`. The only existing tests that must change
are the explicit API key pins that AC1 allows ("Update exact API key assertions only"). The plan does not name
them, and its general rule on line 25 seems to forbid editing them (finding 3). The named new tests
(`test_r31_status_age_contract`, `test_r31_project_labels`, `test_r31_cli_age_defaults`,
`test_r31_status_source_capture`) can be written on a new fixture: `PinFixture` (`test_office_api.py:50-71`)
stores `cwd="/w"` and an explicit project `p`, and the `sessions` table has `cwd` and `last_seen`
(`db.py:57-59`), so a subclass can add origin, cwd and last_seen variety without touching `PIN_HIDDEN`.

### Task 5 (build/security guards, labelled typescript, high)

I applied the guard half of the contract to `scripts/ui_checks.py`: the R6 direct sets and locked versions,
`woff2` in `ASSET_RE`, and an exact-five font branch in `check_static_set`. Separately, I applied the serving
half to `anjirlib/api/http.py`: `woff2` in `ASSET_RE`, MIME `font/woff2`, and `font-src 'self'` inserted after
`style-src`, which gives exactly the m5 literal.

| Command (prototype applied) | Result |
| --- | --- |
| guards + serving, `U test_ui.py` | `FAILED (failures=34)`. All 34 come from the shared valid fixture `UiChecksBase.PACKAGE/LOCK/ASSETS` (`tests/test_ui.py:342-389`) that holds the R3 set and no font: `test_valid_fixture_is_clean_for_every_check`, `test_lock_versions` (7 subtests), `test_package_dependency_sets`, `test_package_extra_sections` (6), `test_chunk_counts`, `test_extra_and_odd_asset_files` (8), `test_extra_top_level_entries` (3), `test_missing_index_or_assets`, `test_symlinked_index_and_assets_dir`, `test_real_tree_command_runs_and_reports_by_exit_code`, `test_lock_sections_importers_and_specifiers`, `test_lock_with_unusable_package_json_and_unreadable_file`, plus `test_committed_index_and_references` (real tree: no fonts) |
| `python3 scripts/ui_checks.py --root .` with the guards | four package/lock set lines and `anjirlib/ui/static/assets: need exactly five .woff2 fonts, found 0`, as the plan's Boundary paragraph predicts |
| serving half alone (guards reverted), `U test_ui.py` | `Ran 71 tests … OK` |

Conclusions:
1. The plan is right that the guard change and the matching build must land in one commit. At the guard-only
   state, the real-tree check and `TestUiCommittedBuild` fail.
2. The guard tests cannot pass unless the shared valid fixture is rewritten to the R6 set with five woff2
   assets. The plan does not say this, and plan line 25 says the opposite (finding 1).
3. The `http.py` serving change (R5, AC6) passes on its own, so the claim that the whole task is "one atomic
   acceptance unit" is too broad (finding 3).
4. The named tests can be written on the existing patterns. `TestUiStatic` builds its own static directory
   (`test_ui.py:13-27`), so a woff2 fixture and a literal-CSP assertion need no committed build, and the
   planted cases fit `UiChecksBase.put/only`.

## Findings

### 1 (minor) Task 5: the shared valid guard fixture must be rewritten, but plan line 25 forbids it

- Evidence: dry-run table above. 33 fixture tests fail once the R6 sets and the five-font rule are in place.
  The cause is the fixture, not the test logic (`tests/test_ui.py:342-389` `PACKAGE`, `LOCK`, `ASSETS`).
  Plan line 25: "Existing fixture/golden pins are not rewritten." Task 5 names no fixture change. A developer who
  takes line 25 literally may loosen the guard so that the old fixture still passes (for example, by accepting
  either package set or "0 or 5" fonts), which the exact-set requirement R6/R7 forbids.
- Change: in Task 5, Interfaces/contract, add: "Rewrite `UiChecksBase.PACKAGE`, `LOCK` and `ASSETS` to the R6
  direct sets/locked versions and five `ibm-plex-*-latin-<w>-normal-*.woff2` assets plus a CSS file whose only
  `url()`s name them; keep every existing test method and its assertion text. The R3 set becomes a planted
  rejection case. Line 25 protects CLI golden files and the PinFixture/RichFixture text, not this guard
  fixture." In line 25, add "(CLI golden files, `PinFixture`, `RichFixture`)" after "Existing fixture/golden pins".

### 2 (minor) Task 5: the PM install happens in the middle of a headless one-run task

- Evidence: plan :106 lists `ui/package.json` and `ui/pnpm-lock.yaml` as Task 5 files, and :111 says "align
  guards/config/font imports, coordinate the PM-only install, regenerate types and build". A developer run cannot
  ask, wait or coordinate (§2.12 "Headless seats never ask"; plan :25). `B` needs the installed packages.
  `check_lock` reads only the `importers:` block (`scripts/ui_checks.py:113-142`), so a hand-written importers
  block would pass `G` and fail only at the later frozen install.
- Change: in Task 5, replace "coordinate the PM-only install" with: "Before the developer run, the PM runs the
  two install commands in the task worktree, leaves the resulting `ui/package.json`/`ui/pnpm-lock.yaml` diff
  uncommitted, and records the command output. The developer never edits either file by hand. If they are absent
  or differ from R6, the developer stops `blocked:`." Mark both files as PM-produced in the Goal/files line.

### 3 (minor) Existing pins that the tasks must update are not named (Tasks 2, 3, 4)

- Evidence: dry run. Task 2 breaks `tests/test_office_api.py:445-450` (exact key sets `{"now","sessions","hidden_dead_auto"}`
  and `R1_KEYS`), `:452-458` (compares API rows minus `last_seen` with `status_data` rows, so `actor_id` must
  also be excluded), and `tests/test_ui.py:994-995` (literal `StatusInput`). AC1 allows exactly these ("Update
  exact API key assertions only"). Task 2's text names only "schema pins in `tests/test_ui.py`", while line 25
  forbids rewriting pins. Tasks 3 and 4 will hit the equivalent inbox/competence key-set assertions
  (`test_office_api.py:580-649`, `:282-345`).
- Change: in Task 2, add: "Update only these existing assertions: the status key sets at `test_office_api.py:445-450`,
  the row comparison at `:452-458` (also drop `actor_id`), and the `StatusInput` literal at `test_ui.py:994-995`.
  No other existing assertion changes." Add the matching sentence in Tasks 3 and 4 for the inbox and competence
  key-set assertions.

### 4 (minor) Task 5 is labelled typescript but mostly Python, and the serving half can be split (§2.24)

- Evidence: §2.24 says "A task over two stacks is split where it can be." The dry run shows the `http.py`
  serving change (R5/AC6, mutation row M5-serve) passing `U test_ui.py` 71/71 on its own. Task 5's files are
  mostly Python (`http.py`, `ui_checks.py`, `test_ui.py`). The TypeScript part is `vite.config.ts`, `fonts.css`
  and a one-line import.
- Change: split R5 into a new Python task before Task 5 ("Task 5a — font route and CSP", Stack: python,
  Tier: high: a weakened CSP or route check is a hidden security failure), with `test_r31_font_routes_and_csp` and
  M5-serve. Task 5 keeps `ui_checks.py` + build + guard-fixture rewrite as the atomic unit. If the pm keeps one
  task, record in the plan why the guard half's Python competence is covered by the extra Python-labelled review
  rather than by the develop label.

### 5 (minor) Task 2: where the project map is computed, and from which rows, is not named

- Evidence: plan :71 specifies the R2 rules but no function or file location. The metadata side map (:70) is
  filled inside the filtered loop of `session_status_rows` (`views.py:328-371`), which skips hidden rows. The
  map must use every session row (R2 "among **all** that project's session rows", "independently of
  filtering"). Mutation row M2-label "map from filtered rows" shows the risk.
- Change: add: "Compute the map in a new pure-read helper `views.project_labels(conn)` (or `ops_views._projects`)
  from its own `SELECT project_id, cwd, last_seen FROM sessions` plus `projects`; call it from `status` only;
  never derive it from `session_status_rows` rows or metadata."

### 6 (minor) Browser checks in Tasks 7–11 rely on a procedure that Task 12 records later

- Evidence: plan :218 "Browser rows use the Task 12 recorded fixture procedure, rerun on each relevant earlier
  task before its acceptance". Mutation rows M7-layout, M8–M11 cite "Task 12 … procedure". Tasks 7–11 ask for
  seeded browser checks (:137, :150, :162, :174, :186). No task before Task 12 defines the seeded read-only
  ledger, the serve command or the browser driver. M7-layout has no non-browser command at all.
- Change: in Task 7, add a step that writes the seeded-fixture procedure (temp `ANJIR_DB` seeded through the
  existing test helpers, `anjir serve` on port 0, the already installed Playwright/Chromium), recorded under
  `.devrun/r3-1/facts/browser-procedure.md`. Tasks 8–12 then reuse it. Alternatively, state that the browser
  rows of Tasks 7–11 are run by the PM/behavior verifier, not by the developer seat.

### 7 (minor) Task 5 CSS guard: `@import` and the widened shared `ASSET_RE`

- Evidence: m6 asks for a check of every `url(`. A built-CSS `@import "https://…"` (string form, no `url(`)
  would pass such a check. `ui_checks.py` uses one `ASSET_RE` for the static set and for HTML references
  (`_asset_ref`, `scripts/ui_checks.py:388-395`). Widening it to `woff2`, as R5 needs for the static set, would
  also let `<script src="/ui/assets/x.woff2">` or `modulepreload` of a font pass `check_html`. Plan :108 says
  "existing HTML/modulepreload/sink rules unchanged", which a developer can meet only with a separate regex.
- Change: in Task 5, add: "Built CSS also has no `@import`. `check_html` references stay `.js`/`.css` only (keep
  a JS/CSS-only pattern for `_asset_ref`). Plant `@import` and a font-referencing `<script>`/`modulepreload`."

### 8 (minor) Task 5: "five faces" is counted, not identified

- Evidence: R7 requires "exactly five regular woff2 files (one for each face/weight)". Plan :108 "five latin
  normal faces only … Fonts have their own exact-count branch", and M5-build "accept missing/extra face". A pure
  count accepts five Sans-400 copies or a Mono-600 instead of Sans-600.
- Change: the font branch matches each name against
  `ibm-plex-(sans-latin-(400|500|600)|mono-latin-(400|500))-normal-[A-Za-z0-9_-]+\.woff2` and requires each of the
  five prefixes exactly once (the spike's emitted names fit this shape, `package-spike.md`). Plant a duplicate
  face and a wrong weight.

### 9 (minor) Task 6: whether an obsolete failed request advances backoff

- Evidence: `Scheduler.done(panel, ok)` drives backoff (`ui/src/scheduler.ts:1-40`). Plan :121 says obsolete
  answers "change neither data nor counts nor completed-read time, but always release slot and schedule latest
  dirty read". It does not say whether an obsolete timeout or error counts as `ok=false` (backoff) or neutral.
  Two developers would pick differently, and M6 "omit done on discard" does not settle it.
- Change: add: "An obsolete answer calls `done(panel, true)` without touching the attempt count, unless it is
  401 (halt). Only a current answer's failure advances backoff." Add a filters.test.ts case for an obsolete
  timeout followed by an immediate latest read.

### 10 (minor) Task 7: what the six regions hold before Tasks 8–11

- Evidence: plan :136 "Leave panel content replacement to Tasks 8–11, no fake fixtures ship". The current page
  has four panels (`App.tsx:40-50`: Sessions, Inbox, Runs, Competence). Task 7 builds six regions in source order,
  but does not say what Projects and Unanswered show until Tasks 8 and 9, or which old panel goes in which region.
- Change: add: "Until replaced, Floor wraps `SessionsPanel`, Needs you wraps `InboxPanel`, Runs and Competence
  wrap their panels. Projects and Unanswered render the Region state from their owning source with an empty body
  (no invented figures)."

### 11 (minor) Mutation class changed from R3 without a recorded reason

- Evidence: plan :216 classifies `views.py`, `ops_views.py`, `ops_records.py`, `http.py`, `ui_checks.py` as (b),
  because the test files spawn subprocesses (`test_office_api.py:701`, `test_ui.py:500-506`). R3 classified the
  same modules, with the same test files, as (a) and ran mutmut (`docs/plans/2026-11-03-anjir-r3.md:50,374`).
  §2.3's text supports (b), since the named test files do spawn subprocesses, so this is not wrong. But a later
  reviewer will see the inconsistency.
- Change: add one sentence to the Mutations section: "Reclassified from R3's (a) because `tests_dir` spawns
  subprocesses (§2.3); no mutmut install is authorized for this slice." Alternatively, the pm records the choice
  in `decisions.md`.

### 12 (minor) Stack/tier labels (§2.24 check)

- Tasks 1, 13 (docs mid/low), 2–4 (python high), 6–9 and 11 (typescript high) and 10 (typescript mid, reusing
  patterns that Tasks 7–9 set) follow the tier rule. Task 5: see finding 4.
- Task 12 is labelled `docs`, but its work is browser verification by the behavior verifier. The repo already uses
  `Stack: browser` (one earlier plan). A missed failure in QA evidence stays hidden, so rule (1) gives `high`.
- Change: Task 12 `Stack: browser`, `Tier: high`; the reference.md edit stays in the same task or moves into the
  release-docs task.

## Coverage check (no finding)

- m1 Task 7 :134 (regions counted, `6 of 6` and `2 of 6` pinned); m2 Tasks 2/3 new fixture; m3 Task 2 :70;
  m4 Task 7 :134; m5 Task 5 :108 literal (dry run: inserting `font-src 'self'` after `style-src` gives exactly
  that string); m6 Task 5 :108 (plus finding 7); m7 Task 2 :71; m8 Tasks 2/3, generator supports it (dry run);
  m9 Task 2 :71; m10 Tasks 7 (rail), 8 (room), 11 (selected stack), 6–11 (`.ts` helpers); m11 Task 1 :57;
  m12 Task 1 :58. I checked each `DESIGN.md` line anchor against the file (`:57, 79, 94, 119, 128-131, 135, 146,
  155, 158, 162-163, 182, 196, 199, 205, 209-211, 216-218, 221, 224-235`). They hold.
- Contracts against code: `session_status_rows` three-value return (`views.py:320-371`), `unanswered_data`
  signature and pre-cap filter (`views.py:172-187`), `competence_rows` single `config.effective` read
  (`ops_records.py:72-86`), `ASSET_RE`/`UI_TYPES`/`UI_CSP` (`http.py:17-20`), the API names
  `start`/`markDirty`/`halt`/`setRunsSlice` (`ui/src/api.ts:95,244,249,255`), and four `PANELS`
  (`ui/src/scheduler.ts:7`). They match the plan's anchors.
- Order: Tasks 2–4 regenerate `api-types.ts` with added fields only, so the unbuilt page still compiles (types
  emit no JS). Task 5 is the first build. Tasks 6–11 depend only on earlier tasks. Node unit tests run without
  an install (dry run).
