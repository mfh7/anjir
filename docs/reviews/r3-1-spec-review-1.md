OK

# R3.1 spec review 1 (seat spec-reviewer)

- Reviewed: `docs/specs/2026-11-04-anjir-r3-1-design.md`, revision 1, at `987dc15` on `r3-1`.
  `sha256sum` = `48e258c601ad25443870a42b9a1df776f85f6d27d13847cbf80ab23180b5824a` (matches the stated prefix).
- Sources: `docs/intent/r3-1.md` (sha256 `9d7d2b46…4616c65`, matches spec line 5 and the decision row), the final
  three 2026-11-04 rows of `docs/decisions.md`, `DESIGN.md`, `docs/specs/2026-11-03-anjir-r3-design.md`,
  `docs/process.md` §2.12–2.14, and the cited code.
- Verdict: `OK`. No finding would lead to a wrong implementation. The spec keeps the note's decided choices
  (1–22, 8a–8c), applies the three decision rows (Kimi K3 QA, Sol spec author, the spike settling the vendor
  unknown), and adds no scope beyond the note. All findings below are **minor** (non-blocking) recommendations.
  Under the 2026-11-01 decision row, they can go into the plan task each one names; none needs a spec revision
  before the plan.

## Checks run

| Check | Result |
| --- | --- |
| `python3 scripts/traceability.py docs/specs/2026-11-04-anjir-r3-1-design.md` | `OK: 16 requirements, 16 criteria`, exit 0 |
| `U test_office_api.py` (baseline pins) | `Ran 45 tests … OK` |
| `U test_views.py` | `Ran 19 tests … OK` |
| `U test_cli.py` | `Ran 39 tests … OK` |
| `U test_ui.py` | `Ran 71 tests … OK` |

(`U FILE` = `python3 -m unittest discover -s tests -t tests -p FILE`, as in the spec.) This is the baseline the
spec says its author could not run (spec line 38). Nothing was installed. The UI build and `pnpm` tests were not run.

### Citation spot-check (spec "Verified baseline" and requirement citations)

All of the following hold against the tree at `987dc15`:

- `ops_views.py:20-77` closed `_SESSION_ITEM` and `_STATUS_OUTPUT`, `now = time.time()` once at :69 and :99, no
  project map, kinds or age counters. `:92-106` inbox with empty input schema.
- `views.py:320-372` `session_status_rows` returns `(rows, hidden_dead_auto, last_seen_by_index)`. Hidden-auto is
  at :340-342, and `actor` is `"none"` or `None` at :368. `actor_id` comes from `_party_actor_id` at :363, which
  returns `None` without occupancy (:214-220), so the spec's none/null/id cases (R13) map onto real states.
  `views.py:172-187` applies the state filter (:180) before the 20-row cap (:182).
- `http.py:17-20` `ASSET_RE`, `UI_TYPES` and `UI_CSP`. `:179-190` reads the POST body, and `:196-197` maps
  `ValueError` to 400. `registry.py:62-85` has no map type. Its integer check rejects booleans (:68) and floats
  (`isinstance(7.0, int)` is false).
- `ops_records.py:72-86` builds only `{id: model}` (:81) and returns `now, rows`. `competence.py:20` `TIERS`, and
  `:699-718` `show_report` sorts rows by `(actor, stack or "", tier)`, which is the "first appearance" order R14
  relies on.
- `occupancy.py:387-393` `display(…, None)` renders `seat@<project_key>`, and `:520-526` `project_key`.
  `seat_names.py:23-31,57-62` `CANONICAL_SEATS` and `canonical`. `sessions.py:110-136` normalized origins are
  `host/path` with `.git` trimmed.
- `api.ts:9-11` (20000/20000/30000 ms), `:63` fragment cleanup drops `search`, `:142-157` GET status/inbox and POST
  runs. `scheduler.ts:7,30` four sources. `App.tsx:38` `retryInS`. `ui/vite.config.ts` `/ui/` base, vendor group.
- Tests: `TestUiStatic` at `tests/test_ui.py:9`, `check_ok` CSP equality at :64, `TestUiChecksSources:516`,
  `test_href_src_and_srcdoc_attributes_in_source:556`, `TestUiChecksConfig:616`, `TestUiChecksStaticSet:800`,
  `TestUiChecksBuiltHtml:871`, `TestUiTypes:953`. `TestUiCommittedBuild` runs 134–178, not 134–176 (trivial).
  `TestStatusTextPin:78`, `TestSessionStatusRows:99`, `TestStatusOperation:444`, `TestInboxOperation:580`,
  `TestCompetenceOperation:282`. `TestViewsCharacterization.test_f12_rich_fixture_snapshots` is at
  `tests/test_views.py:248`.
- Pi allow-list: `pi-extension/anjir.ts:39` `ALLOWED_READS = ["health", "roster", "sessions", "whoami",
  "handoffs_list"]`. `status`, `inbox` and `competence` are absent, as R4 requires.
- `DESIGN.md:146` simulation, `:199` one operation, `:209-210` "every 5 s", `:224-235` Competence scores. `10 s`
  does not occur in `DESIGN.md` (`grep -n "10 s" DESIGN.md` is empty), which confirms R16's correction of the note.
- Version: `pyproject.toml:3` is `0.35.0`, so 0.36.0 as a minor release fits.

Not verifiable here: `.devrun/r3-1/facts/package-spike.md` and `spec-1-source.txt` are under the git-ignored
`.devrun/` and are not in the repository. The R6 version table was checked only against the note (8a, 14, 15)
and the current R3 pins (`scripts/ui_checks.py:22-26`), not against the spike output (see m11).

## Findings

### m1 (minor) The "N of 6 panels failed" copy cannot be truthful under the owner-count rule

- Evidence: R9 counts a failed source "once under the owner" (five sources, R8 table), but the copy example uses
  six regions as the denominator (`1 of 6 panels failed to read`). Unanswered owns no source. When everything
  fails, the rule yields "5 of 6 panels failed" while all six regions show an error. `DESIGN.md:205-207` itself
  writes "6 of 6 panels failed to read". AC10 ("one owning failure count per source") would accept either reading.
- Change: state the denominator. Either "N of 5 reads failed" (count sources), or count regions in error state
  ("N of 6 panels failed", where an inbox failure counts Needs you and Unanswered). Add an AC10 case with all
  sources failed that pins the exact text.

### m2 (minor) AC2 asks to grow the shared fixture without changing the snapshots

- Evidence: AC2 says "Add old (>7d) named dead session and eligible message to shared-view fixture … preserve
  original text … no snapshot rewrite". The rich fixture (`tests/test_views.py:47`, `RichFixture`) feeds the golden
  S1–S9 files (`tests/test_views.py:240-246`), and the status pin fixture (`tests/test_office_api.py:50`,
  `PinFixture`) feeds `PIN_HIDDEN` and `PIN_ALL_SESSIONS`. Adding a session or message to either fixture changes
  the CLI text, which forces the rewrite AC2 forbids.
- Change: say that the old session and message are added in a **new** test, or a subclass that extends the fixture
  after the snapshot tests. That test asserts the default CLI `status_text` and `standup_text` still list them, and
  that the filtered `status`/`inbox` operation hides and counts them. The existing fixtures and golden files stay
  byte-identical.

### m3 (minor) The return shape of `session_status_rows` is left to guesswork

- Evidence: R1 needs per-project age-hidden counts and `actor_id` out of `views.session_status_rows`. The R1 text
  "default callers retain their result shapes where relied on by CLI tests" does not say how. Four tests unpack
  exactly three values (`tests/test_office_api.py:110,120,129,135`), and :136-140 asserts
  `data["sessions"] == rows` and that `last_seen` is absent from them.
- Change: name the mechanism, for example a keyword-only `dead_older_than_days=None, now=None` and a fourth value
  returned only through a new keyword (or a side dict like `last_seen_by_index`), so the three-value call stays
  unchanged. Say whether `actor_id` goes into the shared rows, which `render.status` ignores (`render.py:76-86`), or
  into a side map like `last_seen`.

### m4 (minor) shadcn `Label` needs a package that is not in the R6 set

- Evidence: `DESIGN.md:162` maps Runs to "Table + Input + Label + Button". The shadcn/ui `Label` source imports
  `@radix-ui/react-label`, which is absent from the R6 table, and the exact-set guard (`ui_checks.py:146-184`) will
  refuse it. Card, Table, Input, Badge, Alert and Skeleton need no Radix package, and Button/Badge use only
  `react-slot`.
- Change: one sentence in R6: "components with no Radix package in the table (Label included) are written on
  native elements (`<label htmlFor>`); no other `@radix-ui/*` direct dependency."

### m5 (minor) Give the literal CSP string

- Evidence: R5 says "add only `font-src 'self'`" and AC6 requires "a literal expected CSP" but gives no literal.
  The test author would pick the position.
- Change: write it out:
  `default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`.

### m6 (minor) No guard enforces "no `data:` or remote font" in the built CSS

- Evidence: R5/R7 forbid `data:` fonts, remote font hosts and `.woff`. `scripts/ui_checks.py` scans `.js` chunks
  (`scan_chunks`) and `index.html` (`check_html`), never the built `.css`. AC7 only *records* "only local CSS font
  URLs". A later Fontsource import of the package's default CSS would bring back `woff` URLs or inlining unnoticed.
  The CSP would then silently drop a `data:` font.
- Change: in R7, add a CSS check to `ui_checks.py`: every `url(` in `assets/*.css` is `/ui/assets/<ASSET_RE name>.woff2`
  or a relative equivalent, with no `data:`, `http`, `//` or `.woff)`. Add planted-violation tests to AC7.

### m7 (minor) The project map reads tables that an old read-only ledger may lack

- Evidence: R2 reads `projects.origin` (`db.py:41-42`) on the read-only HTTP connection (`http.py:191`). The R3
  read code treats a missing table or column as empty rather than as an error (`ops_records.py:47-66`;
  `views.py:167-168` `not_migrated`). R2 says nothing, so an `OperationalError` would turn the whole `status` read
  into a 500.
- Change: "a missing `projects` table or `origin` column gives no origin labels (cwd/key rules still apply); it is
  never an error". Add one case to AC3.

### m8 (minor) Pin the ordering and enum shapes the tests will assert

- Evidence: R1 gives no order for `hidden_dead_old` entries. R3 says the values are "`seat`, `session` or null"
  but does not say whether the schema carries an `enum`. `ui_types.py` supports `enum` with `null`
  (`scripts/ui_types.py:66-71`), and `registry.check` enforces it (`registry.py:72-73`).
- Change: order `hidden_dead_old` by `project_id` with null last. Declare
  `{"type": ["string","null"], "enum": ["seat","session",null]}` for both kind fields, so the generated TS type is
  `"seat" | "session" | null` and AC8 pins it.

### m9 (minor) Label tie-break and collision wording

- Evidence: R2 says "ties use greatest `last_seen` (null oldest)" without saying whose `last_seen`. A cwd value
  groups many sessions. The note (17(c)) says "ties go to the most recent `last_seen`".
- Change: "ties go to the cwd whose sessions have the greatest maximum `last_seen`". State that collisions compare
  base labels by exact string (case-sensitive), and that a project whose base label is already its `project_key`
  still takes part.

### m10 (minor) Small UI ambiguities

- R14 "exact configured actors-with/without-evidence counts": say whether evidence means any row or a row in the
  selected stack. The selected stack fits the per-stack table better.
- R10/R12: say whether a mapped project with no session at all (the ledger has 28 `projects` rows) gets a Floor
  room. "Floor rooms remain labelled when their sessions are hidden" covers only projects with hidden sessions.
  Suggestion: a room only for projects with at least one returned or hidden session; the strip still lists every
  mapped project.
- R12 "the first two form a left rail" is read with `DESIGN.md:79-80` as Needs you and Unanswered, not the top
  panel. Name them.
- R8/R10: the pure view helpers and filter/request code tested under `node --test` must live in `.ts` files.
  Node 22's type stripping (`node --version` v22.23.4 here) does not load `.tsx`.

### m11 (minor) The package spike evidence is outside the repository

- Evidence: R6 rests on `.devrun/r3-1/facts/package-spike.md` (decision row 2026-11-04), but `.devrun/` is
  git-ignored (`.gitignore`), so later reviewers and QA cannot check the table, the `rolldown-runtime-*.js` claim
  or the "no `FORBIDDEN_VENDOR` hit" claim.
- Change: the PM copies the spike report (versions, emitted asset listing, `ui_checks.py` output) to
  `docs/evidence/r3-1/package-spike.md` in the first plan task. R6/AC7 cite that path.

### m12 (minor) The R16 supersession list could name every DESIGN.md line

- Evidence: the note's list (`docs/intent/r3-1.md:215-218`) names `:155, :182, :196` (anchors), `:163, :216-218,
  :221` (profile, simulated meta) and `:128-131` (person names). R16 covers them only by topic ("anchors to buttons",
  "URL keys", "configured actor names").
- Change: list those line numbers alongside the corrected ones (146, 199, 209-210, 224-235), so the first plan task
  has one complete checklist.

## Protected behaviour: assessment

- CLI `anjir status`, inbox and standup: the new parameters default to no filter, the CLI passes none (R1, R3,
  AC2), and the named pins pass today. They are protected, subject to m2/m3 on how tests are added.
- R6 CSP and static serving: R5/AC6 keep Host-before-static, the unauthenticated GET, realpath, 404 and POST 405,
  and require a literal CSP (m5 supplies it).
- R9 guard: the source `href`/`src`/`srcDoc` ban, the app/vendor sink lists and the HTML rules are retained. The
  runtime chunk is scanned as app code (R7). Navigation uses buttons (R15). m6 would close the remaining CSS gap.
- Read-only posture, closed allow-lists, token gate and the Pi allow-list: kept (R4, AC5).
