# R3.1 plan ambiguities

## Task 1

1. **`DESIGN.md` had no "10 s" literal.** The plan says "Mockup 10 s is not a DESIGN.md literal to search/replace",
   which matches the original file: `rg -n '10 s'` on the captured original returns nothing, so only the "every 5 s"
   clause at :209-210 needed rewriting. Handled by naming both mockup literals as mockup-only at final :241 and
   pointing the build at `retryInS` and `TIMEOUT_MS`. No file change was inferred from a literal that was not there.

2. **Two supersessions the list does not name but the requirements require, resolved in favour of the requirement.**
   - The "5 more projects" aggregate and the unnamed aggregate cell (:98, :156) contradict R10 ("show actual
     projects/rooms, not the mockup's invented unnamed aggregate") and m10 (a room only for a project with returned or
     hidden sessions). Marked mockup-only at :101-103 and :173.
   - The "stale chip" of the token table (:40) and the amber list (:141-142) would collide with choice 12's "stale
     evidence", which must not read like the amber message chip. Reworded to "stale message chip" at :40 and :156-160
     without changing the token value.
   The plan's Interfaces line says to change only what the list and the decision rows require; these two are covered
   by R16's "competence ledger status/disclosure" and R10/R12, so they were changed and are recorded here.

3. **Ambiguity not resolvable from the plan text, resolved as a reading:** `:128-131` (person's names) and
   `:216-218`/`:221` (`profile`) are listed as separate supersession targets, but the mockup-form description of the
   Competence component cell (:163) also carries person's names, weighting, `profile`, simulated scores and the
   `score-simulation.txt` notes. The plan's own instruction for the read is to replace the whole cell, which is what
   was done; the resulting cell keeps no mockup text except an explicit "that is the mockup form and belongs to FIT".

## Task 2

1. **`R1_KEYS` was covered by "the status key sets".** The brief's permitted edits name only the two key-set
   assertions at `tests/test_office_api.py:445-450`, but `R1_KEYS` (line 386) **is** the per-row key set that
   assertion `:450` compares against, so it gains `actor_id` too. Read as one assertion set, not a third
   assertion. Nothing else in that file was touched.

2. **`project_labels(conn)` had to raise or absorb an old ledger.** R2 says a missing `projects` table or
   `origin` column means "no origin labels, not an error". Implemented as: try `SELECT project_id, origin`,
   and on `OperationalError` fall back to `SELECT project_id` and then to an empty id set; the `sessions` cwd
   scan likewise tolerates a missing table. A ledger with neither table returns `[]`. Covered by
   `test_r31_missing_projects_table_or_origin_column_means_no_origin_labels`.

3. **Where the day validation lives.** The plan says "Days validate before probes: integer excluding bool, ≥1"
   and M2 names "status validation accept bool/zero". Both the operation (so HTTP is 400 before any probe) and
   the core helper (so an in-process caller cannot bypass it) validate through one shared `views.age_days`. The
   helper validates **before** its own probe loop, so "before probes" holds on both paths; no registry minimum
   type was added (the registry subset has no `minimum`).

4. **`now` for the helper when the caller omits it.** The plan gives the helper `now=None` as an optional
   keyword. When a caller supplies `dead_older_than_days` but no `now`, the helper reads the clock once at entry
   (`now = time.time()`), exactly as the CLI-compatible default. The operation always passes its captured `now`,
   so the slow-probe property is held where the contract requires it.

5. **`label` for a project whose origin is present but empty, and for `/`-only cwds.** R2's order is
   origin → plurality full cwd → `project_key`. An origin that strips to nothing (`""`, `"/"`, `"x.git"` → `"x"`
   is fine, but `".git"` → empty) yields no origin label and falls through to the cwd, then the key; a cwd of
   `/` is skipped (spec: "Skip null/empty cwd and `/`"). Both are exercised in `test_r31_project_labels`
   (`p-cwd-edge`).

6. **Collision with a key-derived label.** m9 says colliders compare "exact case-sensitive base labels,
   including key-derived labels". Taken literally: a project whose fallback `project_key` equals another
   project's origin/cwd label collides and both get suffixed. Fixture: project `alpha` (key-derived `alpha`)
   against `p-origin` (origin `…/alpha.git` → `alpha`), giving `alpha (alpha)` and `alpha (p-origin)`.

7. **`status_data` gained three pass-through keywords.** R1/m3 require old callers to keep all shapes; the CLI
   (`status_text`) passes none of them, so its output and the `PinFixture`/`RichFixture` goldens are untouched.
   `status_data` forwards `dead_older_than_days`, `now` and `metadata` so a caller that wants the filter does not
   have to call `session_status_rows` directly. No other core function changed.

8. **One CLI test needed a shim to run at all (environment, not product).** This seat's sandbox refuses writes
   under `/var/folders/…/T`, so `/usr/bin/mktemp` without `-p` fails; 7 `test_sync` shell cases and 3
   packaging/release cases therefore error for that reason alone, on the untouched gate baseline clone too. The
   full-suite gate is reported with a temporary `mktemp` shim on `PATH` (a test-only script under TMPDIR, not in
   the tree) giving `Ran 2148 tests … OK (skipped=4)`, plus the unshimmed result and the baseline comparison, so
   the PM can tell environment from product. No product or test file references the shim.

9. **`hidden_dead_old` counts only rows the request did not return.** R1 says "Each session contributes to at
   most one hiding counter" and "Output counts aggregate only omitted sessions". So with `all_sessions=False` a
   dead default-named row is counted by `hidden_dead_auto` and never by `hidden_dead_old`, even when it is also
   old; with `all_sessions=True` that same old row is counted by `hidden_dead_old`. Both are pinned in
   `test_r31_hidden_auto_precedes_age_and_counts_once_ordered_null_last`.

## Task 3

1. **Where the party kinds are computed.** R3 says "Add required nullable `sender_kind` and `recipient_kind` to
   every verdict/message projection, values `seat`, `session` or null". The plan's Interfaces line says "expose
   hidden count to the operation through optional keyword-only `metadata=None` with `hidden_old`, so default
   shared callers remain unchanged", and "project kinds on already displayed sender/recipient". Read together,
   the two new fields belong to the projection, not to a second side map: `views.party_kind`/`views.party_kinds`
   compute them inside the shared helpers from the already displayed string, and the operation just projects the
   returned items (with `_project_ids`). That keeps `test_ac3_matches_the_view_functions` — an existing assertion
   the brief does not permit editing — green without touching it. `hidden_old` is the only value that travels by
   side map, because it is a count of *omitted* rows with no displayed counterpart; it is written to the
   operation's `metadata` dict and dropped from the returned `{"items", "more"}` shape exactly like Task 2's
   `actor_id_by_index`/`hidden_dead_old`.

2. **Which seat source each caller passes.** R3 says the seat test uses "effective installation roster or
   `CANONICAL_SEATS`". The `inbox` operation captures **one** `config.effective(conn, None)["seats"]` snapshot and
   passes it as the keyword-only `seats=` of both shared helpers. The CLI/standup callers pass nothing, so
   `party_kind` falls back to `CANONICAL_SEATS` plus the three session prefixes; their text renders no kind at all
   and their line bytes are unchanged, so a custom installation seat only mislabels the *kind* of a CLI read model
   that nothing displays. Adding a config read to `status_text`/`standup_text` to close that gap would add a read
   the plan does not ask for and could change error behaviour on a corrupt store, so it was not done. Pinned by
   `test_r31_shared_items_gain_only_the_two_kind_keys`, `test_r31_party_kind_is_a_pure_function_of_the_displayed_party`
   and `TestCliInboxDefaults`.

3. **A block's `recipient_kind` when the field is absent.** R3 requires "absent recipient on a block yields
   null". The shared block item has no `recipient` key at all (only `requester`), so `party_kinds` reads
   `item.get("recipient")` → `None` → `party_kind(None, ...)` → `None`, and the field is still emitted, required by
   the schema. No `requester_kind` is ever added, which is also asserted in the PartyKinds tests.

4. **`hidden_old` vs `more` for an ineligible-but-old row.** R3 says the count applies "after existing
   eligibility" and `more` counts "only eligible, non-age-hidden overflow". So an old FYI, an old answered row or
   an old-but-still-`unacked` row is neither hidden nor `more`: it is simply not in the section, as before. A row
   that is both hidden and beyond the cap increments only `hidden_old` (the cap test is never reached), so the two
   counters stay disjoint. `hidden_old` for a null or future timestamp is impossible by construction.

5. **`age_days` placement for the inbox.** The plan says "Validate as Task 2"; Task 2 put the shared check in
   `views.age_days` and called it from both the operation (before probes, for HTTP 400) and the core helper (so an
   in-process caller cannot bypass it). The inbox does the same: `views.unanswered_data` validates before its own
   read/probe loop, and `ops_views.inbox` validates before `config.effective`, the adapter read and the one
   captured `now`. This is asserted by `test_r31_bad_days_are_value_errors_before_any_adapter_probe`, which fails
   when either layer is removed (mutation M3-l).

6. **No generated-type-only schema change.** `ui/src/api-types.ts` gained `InboxInput.older_than_days`,
   `unanswered.hidden_old` and the two nullable enum unions; `scripts/ui_types.py` was reused unchanged (the
   registry's supported subset already covers `type: ["string","null"]` + `enum`), and both generator runs produce
   identical bytes. No map/minimum schema support was added, which would be a Task 5 concern.

7. **`hidden_old` also counts an expired row whose `updated_at` is null? No.** R3 says "exclude items with
   non-null `updated_at` older than the strict day cutoff" and "Null timestamps stay visible". A null timestamp is
   therefore never age-hidden, even when the row is old by another column; `test_r31_null_equal_and_future_times_stay_visible`
   pins it with an `expired` row (a past `deadline_at` reaches the eligibility test before the `updated_at`
   arithmetic inside `reply_state`), so the case is reachable in production, not only in a fixture.

## Task 4

1. **What "configuration order" means for the actor list.** R4 says one
   `config.effective(conn, None)["actors"]` snapshot "in configuration order". `effective` returns a plain dict
   built from `_merged`'s per-kind order (shipped defaults first, each user replacement in place, then user-only
   actors by stored ordinal), so iteration order *is* that order. The operation therefore iterates the snapshot
   directly instead of re-sorting; the test pins both the shipped prefix and a seeded user actor appearing last.
   No new ordering rule was invented.
2. **A null actor body.** `config.effective` builds `actors` from record bodies, so a body is a dict in
   production; the pre-existing code nevertheless wrote `(body or {}).get(...)`, and `TestCompetenceOperation`
   pins `{"nomodel": None}` via `mock.patch`. Both `name` and `model` keep the `(body or {})` guard so an absent
   body yields `name = id` and `model = null`, which also keeps the old model-map behaviour byte-identical
   (`test_actor_without_a_model_matches_the_cli_models` stays green unmodified).
3. **Where the name fallback lives.** R4 puts the fallback on the `actors` list only; the model map feeds
   `competence.show_report` and must keep its exact old values, so the fallback is computed into a separate
   `names` map and only the `actors` projection applies it.
4. **Plan names `ops_views.py` as an R4 owner.** The spec's R4 line lists "Owners: ops_records.py, ops_views.py",
   but the `competence` schema lives entirely in `ops_records.py` and the brief's writable list does not include
   `ops_views.py`. No `ops_views.py` change was needed or made; the registry/schema boundary is unchanged.
5. **The `actors` list is configuration, not ledger state.** An old ledger (missing `competence_events`) therefore
   returns `rows: []` with the full `actors` list, which is what `TestCompetenceActors
   .test_r31_no_events_and_the_old_ledger_keep_the_actor_list` pins (a fresh migrated ledger for "no events" — the
   table is append-only, so the old test could not delete rows).
6. **Task 2 m1 test placement.** The new `CwdNormalisationFixture` is a plain `Base` fixture that does not reuse
   `ProjectLabelFixture`, so `test_r31_project_labels`'s expected list stays byte-identical while the new fixture
   is free to make normalisation the deciding factor. The reviewer's suggested outcome (`repo` with normalisation,
   `x` without) is exactly what it pins.
7. **Task 2 m5 empty-string id.** An empty `project_id` is skipped in both reads. `occupancy.project_key("")`
   already answers `none`, so the change only removes an entry that could never be a real project; no existing
   assertion depended on it.

## Task 5

1. **`tests/test_ui.py`'s `UiChecksBase` fixture had to change, and `TestUiStatic` gained fixture files.** Plan
   review 1 finding 1 settles the first part explicitly: Task 5 rewrites `PACKAGE`/`LOCK`/`ASSETS` and the R3 set
   becomes a planted rejection (`TestUiChecksR6Sets.R3_PACKAGE`/`R3_LOCK`). The second part (three new
   prefix-matching `.map` files in `TestUiStatic`, and two tiny test additions) is this run's own repair of an
   unreachable contract property, not a new fixture policy: R5 says "with full match", and no existing case could
   observe it. Plan line 25's protection list names only CLI golden files, `PinFixture` and `RichFixture`; none of
   those three were touched.

2. **`assetsInlineLimit: 0` and the Tailwind plugin are checked in `scripts/ui_checks.py`, not only in the build.**
   The plan's Task 5 interfaces line lists the vite config under R6/R7 owners and the guard's job as "Guard every
   built CSS `url(`"; it does not say whether a config-level property is a guard or only a build input. Read as a
   guard: a config regression would silently inline the fonts as `data:` URLs, which m6 and R7 forbid, and the
   guard is the only place that can reject it before a build. `check_vite_config` therefore also rejects a
   `resolve.alias`, a Tailwind CDN reference and a missing `assetsInlineLimit: 0`. No new check was invented for a
   property the plan does not require; every line maps to an R6 or R7 sentence.

3. **`_css_font_target` has deliberately redundant rejection paths, so two "single-clause deletion" mutations
   survive.** Deleting only `SCHEME_RE.match(value)` or only `value.startswith("//")` leaves each unsafe form
   rejected by a later branch (the `/`-in-value branch, or the `FONT_RE` branch). That is redundancy in the guard,
   not a missing test: bypassing the check for one **form** (what M5-build's "for each unsafe form" says) kills
   every one of the eleven planted forms individually. The record in `t5-mutations.md` states this instead of
   pretending a clause deletion is an independent row.

4. **A "missing font face" row uses the count, not per-name existence.** `check_static_set` reports a missing face
   as `need exactly five .woff2 fonts, found 4` (the count branch), not as a per-name absence, because a set with
   four of the five names is exactly that. A wrong weight/style is a different failure (`is not one of the five
   faces`) and an extra same-weight face is a third (`font face … appears 2 times`). Reading R7's "exactly five
   regular woff2 files (one for each face/weight)" as three distinct rejections keeps each plant's failure message
   its own, which is what finding 8 asks for.

5. **`ui/src/fonts.css` is a required source file even before any component imports it.** `main.tsx` imports it
   (Task 5's permitted change), so a missing `fonts.css` breaks the build; adding it to `REQUIRED_FILES` makes the
   guard agree with the build instead of letting `tsc`/Vite fail later. No component file imports it, which is why
   R7's "five local `@font-face` rules" lives in one stylesheet rather than in `app.css`.

6. **The built CSS is `index-Bg0eRplh.css` at 1242 bytes rather than the spike's 6.9 KB.** The spike's larger file
   carried `@import "tailwindcss"` and the utilities its spike component used. No stylesheet in `ui/src` imports
   Tailwind today (`fonts.css` is only the five `@font-face` rules; `app.css` is unchanged), and Task 5 ships no
   shadcn component yet — those and their Tailwind entry arrive in Tasks 7–11 — so the local `tailwindcss()` Vite
   plugin is wired and guarded but emits nothing yet, and the built CSS is `fonts.css` plus the existing `app.css`.
   R7 pins only the font rules and the local-only URL rule, and R6 only that Tailwind v4 uses the local plugin, so
   neither requires Tailwind output in this task. This is not a regression and needs no guard change:
   `check_css_urls` still verifies all five `url(` targets, `check_static_set` still counts one stylesheet, and R7
   never pins a size. Note for Tasks 7–11: `docs/evidence/r3-1/package-spike.md` records that the spike, whose
   `fonts.css` did carry `@import "tailwindcss"`, built to one 6.9K CSS "whose only `url()`s are the five fonts
   under `/ui/assets/`" — i.e. Vite inlined the Tailwind import, so finding 7's no-`@import` rule applies to the
   **built** file only and a source-level `@import` will not trip it.
   Verified, not assumed (§2.23 dry run of the one unproven step): prepending `@import "tailwindcss";` to
   `ui/src/fonts.css`, running B, then restoring the saved bytes reproduced the spike exactly — one
   `index-maECMfmQ.css` at 6.88 kB, zero `@import` in the built file, the same five `/ui/assets/*.woff2` `url(`s,
   `G` exit 0 — and `ui/src/fonts.css` sha256 returned to `413442ab…`, the built assets and `index.html` back to
   byte-identical. The import was **not** shipped: it would pull Tailwind preflight into the page two tasks before
   the shell that is meant to own it (Tasks 7–11), changing the delivered look outside Task 5's brief.

## Task 6

1. **`Scheduler.done(panel, true)` for an obsolete answer would *reset* the backoff it did not earn, so the
   literal reading of plan review 1 finding 9 is wrong in one direction.** Finding 9 says an obsolete answer
   "calls `done(panel, true)` without touching the attempt count, unless it is 401". `done(…, true)` *does* touch
   the attempt count: it sets `attempt = 0` and `retryAt = 0` (`scheduler.ts:58-70`). Read literally every
   obsolete answer would clear a real, earned backoff. Implemented as the finding's own sentence intends and as
   the plan states ("always release slot and schedule latest dirty read"): a new `release(panel)` frees the
   in-flight slot and changes neither `attempt` nor `retryAt`. No test can tell the two readings apart on an
   obsolete *success* (attempt is already 0 in the failing cases the finding names), so `filters.test.ts` adds the
   case that can: "an obsolete answer never resets an attempt count or a backoff it did not earn" (two real
   failures, then an obsolete success — attempts stay 2). M6 rows 15–17 cover the three readings.
2. **`projectRuns` is a fifth source with no filter, but `runs`/`projectRuns` share one endpoint and one module
   state.** R8's table gives both `POST /v1/runs` with different bodies. Implemented as two scheduler sources over
   one `panelRequest` switch, so one in-flight request per *source* (R8 "one in-flight request") holds, and the
   two calls to `/v1/runs` are spaced by the scheduler's per-source 2 s rule, not by the endpoint. Nothing in R8
   asks for a per-endpoint single flight and the plan's "retain per-source 2 s start spacing, one in-flight
   request" reads per source; recorded so a reviewer does not read the doubled `/v1/runs` traffic as a defect.
3. **The filter race needs a generation counter the plan does not name.** R8 says "request generations capture
   filter/slice state", but no existing shared helper existed, so `view-state.ts` exports `Generations` (pure,
   per-source `of/bump/obsolete`) and `touchedSources`. Task 7 must bump through `applyView`/`setAgeFilters`/
   `setRunsSlice` rather than assigning the view itself, or a stale answer can land. This is stated in the module
   header, not only here.
4. **`PanelState.error` had to change type to carry "operation, elapsed/timeout" and the existing panels had to
   change with it.** The plan says add the metadata "used by Task 7" and adapt `panels.tsx` only as far as needed
   to compile. `error` is now `PanelError | null`, not `string | null`; `panels.tsx` prints one line naming the
   failed operation and its elapsed time, and keeps its old behaviour otherwise. No region copy, no Retry, no
   six-region layout — that is Task 7's (spec m1, plan finding 10).
5. **`App.tsx` gets a temporary two-checkbox "age filters" fieldset.** R8 requires the `setAgeFilters({dead, old})`
   contract and the POST bodies, so the toggles must exist for the page to send them; R15/Task 7 own the real
   controls. The fieldset is native checkboxes with `<label>`, no new dependency, no styling claim, and it is
   deleted when Task 7 builds the shared controls.
6. **The saved scheme choice is a `readView` parameter, not storage access.** R15 says "saved choice, then
   system", and `view-state.ts` is node-tested pure code (spec m10), so `readView(search, savedScheme)` takes the
   saved value as an argument; Task 7 owns reading and writing it (and applying the scheme before first render).
   Task 6 stores nothing, so AC15's "scheme only persists separately" is not yet observable — deliberately, since
   persisting it in Task 6 would ship storage code with no consumer and no test.
7. **`elapsed/timeout` for a *successful* read is not stored.** R9's error copy needs "actual elapsed/timeout", so
   `PanelError` carries both; a success records only `completedAt` (when it finished), because Task 7's "read N s
   ago" derives from that and no copy needs a success's own duration. Recording it would add a field with no
   reader, which the plan's "no unrelated refactoring" rule discourages.
8. **`applyPanelResult` became `finishRequest(d, gens, panel, captured, r, startedAt)`.** R8's discard rule needs
   the generation and the real elapsed time, and a wrapper that defaulted both to "now" would make the race
   untestable by construction; keeping the old name with two extra optional arguments would have let a caller
   silently get the "current generation" behaviour the bug needs. `panel.test.ts` and `filters.test.ts` both drive
   the explicit form, so the production path and the test path are the same function.

## Task 5 minors

No ambiguity in what to change: each of m1-m4, m6 and m7 names its own fix, and the fixes are applied as named
and nothing else. Three dispositions are recorded so a reviewer does not read them as silent loosening:

1. **m2's backslash rule is a whole-file ban, not an escape decoder.** The finding says "reject any backslash
   escape in built CSS (minified Tailwind and fontsource output has none)", so the guard rejects a bare `\`
   anywhere in a built stylesheet without trying to tell a benign escape from a `url`/`@import` one. Today's
   committed CSS has no backslash (checked). If a later Tailwind or fontsource version emits one, G fails with
   `<css>: CSS escape not allowed` and the message names the file — a guard trip, not a wrong serve — and the
   rule must then be narrowed deliberately rather than by accident. A real escape decoder was rejected: it would
   have to re-implement CSS unescaping for a case that is red-first tested as a plain rejection.
2. **m3's `\balias\b` ban is word-wide on purpose.** The finding says "reject `\balias\b` anywhere in the
   comment-stripped config", so the word is banned even outside a `resolve:` block. Comments are stripped first
   (`// ...` and `/* ... */`), and a test pins that a comment containing `alias` still passes. A future identifier
   that merely contains the letters (e.g. `aliasMap`) would *not* trip it (`\b` needs a non-word boundary), but a
   bare `alias` variable in the config would: that is the finding's stated intent.
3. **m4 treats an unreadable face as a non-woff2 face.** `_read` failure yields `magic = b""`, so the file gets
   `<path>: is not a woff2 file` rather than an I/O traceback; the check keeps its "nothing is skipped, one
   problem line" contract. No committed font is unreadable, so this only defines the failure shape.

## Task 6 fix 1

No ambiguity in what to change: B1, m1, m2 and m3 each name their fix. Two dispositions are recorded so a
reviewer does not read them as silent choices:

1. **B1 took the review's first option (stub the browser globals), not the injectable-class refactor.** The finding
   offers both. The stub harness (`ui/test/api-harness.ts`) keeps the tested state exactly the shipped module state
   and changes no `src/` file for testability; the class option would have moved `token`/`view`/`generations`/
   `panels`/the scheduler into a new object and tested that object instead, i.e. re-tested a second home for the
   state the bug lived in, and would have touched `App.tsx`. Cost of the choice: the cases need node:test's
   experimental fake timers (`setTimeout` + `Date`) and a `?query` import per case to get a fresh module instance;
   both are test-only and in the harness. `live.ts`'s production dependencies are reachable only on the plain
   module instance, which is why the m3 case imports `api.ts` unqualified while the race cases use a query.
2. **m1's deferred closure reuses the existing obsolete rule rather than a second one.** The brief says: if the
   timeout is obsolete when the closure fires, `release` and schedule the latest read instead of `done(panel,
   false)`. That is byte-for-byte what `finishRequest`'s obsolete branch already does (`release` + `schedule`), so
   the closure now calls the same two deps in the same order and reads `gens.obsolete(panel, captured)` with the
   generation captured when the request started — no new `PanelDeps` member, no change to a current timeout's 20 s
   floor, and the panel's old timeout error stays visible until the latest read answers (the finding asks only that
   the slot be freed and the backoff not advance). A variant that also cleared the stale timeout error on the
   release path was rejected: R9 keeps the last error until a new answer replaces it, and nothing in the finding
   asks for an error-clearing release.

## Task 6 fix 2

The findings name their fixes (review 2 B2 steps 1–6, m-new-1's `call()` assertion, m-new-2's attempt-1
case, and the design review's option B table), and no `ui/src/` change is allowed, so nothing here changes a
product decision. Three dispositions are recorded so a reviewer does not read them as silent choices:

1. **The new cases were shown red against their mutants, not against the unmutated tree.** The brief's order
   says "write the new tests first and show each one fails against its mutation (O7, O4, O8, O2 and every new
   wiring-table row)" — the mutation is named as the red state, and the design review states that the committed
   code is correct. So each case's red demonstration is its wiring-table row: one exact edit, the named test
   fails, restore, identical green rerun. No case was left unproven against a wrong implementation, and no
   `ui/src/` file was edited to make a test red. (Fix 1, by contrast, could be red first because its `api.ts`
   really was wrong.)
2. **The obsolete-401 case asserts the abort through a recorded boolean, not only a live signal.** Review 2's
   step 3 says "assert that the other four fetch signals are aborted (record `init.signal.aborted` in
   `installFetch`)". The harness records `init.signal.aborted` at the moment the page aborts
   (`call.aborted`, set in the abort listener) **and** keeps the `AbortSignal` (`call.signal`), and the case
   asserts both. Recording only would be enough; keeping the signal as well lets a reader see the page's own
   controller, and the signal assertion is only made on requests that are still live. Cost: an extra field per
   fetch call in the harness, no product change.
3. **`live.ts`'s production-wiring cases are split across two files.** A halt is permanent for a module
   instance (`halted` is module state with no reset), and node's test runner gives each test *file* its own
   process, so the plain `api.ts` instance — the one `live.ts`'s production dependencies bind — can be halted
   once per file. `filters.test.ts` therefore drives `startLive` on the plain instance once, covering connect,
   event, reconnect and the stream 401 together with the api-side halt; `live.test.ts`'s own production case
   (`live.ts's production deps: a reconnect reads health, then a health 401 halts the page and aborts all
   five`) covers the reconnect's health 401 and needs no second halt, and comment at its top records why.
   Consequence: the reconnect-health-401 path is pinned in `live.test.ts` rather than `filters.test.ts`, which
   is where the mock-dep unit cases for it already live.
