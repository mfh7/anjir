# F3 plan review: plan-review seat, technical judgment (claude-opus-5-5, headless read-only)

Run 2026-09-28 00:40 WIB, cost $1.64. Report verbatim:

blocking: Task 5 requires an HTTP test of `whoami` for a named session, but the HTTP handler always passes the `agent_http` identity, so that test cannot be written without changing API authorization

This was a judgment run only: no literal dry run on a copy, and no files were changed. The baseline is 476 tests (counted with the test loader, python3 3.14.7). `git status` shows only the 5 untracked F3 documents.

## Blocking

**B1. The named-session `whoami` test cannot be built over HTTP** (plan lines 76 and 97, `test_whoami_http_named_session_without_roster_seat`)
- Evidence: `anjirlib/api/http.py:139` always calls `registry.call(..., identity.http_agent(), args)`. The input schema is `{}` with `additionalProperties: false`, so no HTTP input can carry a session identity. Spec §1 and §4.4 forbid any authorization change. Over HTTP, `whoami` therefore always returns null fields.
- Fix: make it an in-process test in TestApiRegistry. Call `registry.call("whoami", conn, {"principal":"session","harness":…,"native_id":…,"name":"x"})` with a `sessions` row and no roster seat. The split becomes 4 registry and 6 server tests, still 10 in total (486).

## Major

**M1. The targeted test commands in Tasks 2 and 3 fail on import** (plan lines 46, 47 and 61)
- Evidence: `python3 -m unittest tests.test_packaging.TestVersion.test_version_flag_matches_pyproject_from_any_cwd` fails with `ModuleNotFoundError: No module named 'support'`. The test modules use `from support import *`, and `tests/` has no `__init__.py`. Loading `tests.test_roster`, `tests.test_protocol`, `tests.test_send` and `tests.test_foundation` the same way gives `_FailedTest` for each. Task 2's "named tests pass" can never be met.
- The discover form works: `discover -s tests -p test_packaging.py -k test_version_flag_matches_pyproject_from_any_cwd` ran 1 test, OK.
- Fix: use `discover -s tests -p '<file>.py' [-k <name>]` for each target, or the README form `-s tests -t tests`.

**M2. The claim that no patch target changes is wrong for `_roster_or_warn`** (plan line 29)
- Evidence: HBase (`tests/support.py:229`) patches `anjir.load_roster`. TestHandoverStatus (`tests/test_handover.py:586-622`) calls `status_text`, which calls `_roster_or_warn` (`anjir.py:2844`).
- After the move, `_roster_or_warn` calls the core `load_roster`, so the facade patch no longer reaches status. Status then reads the real, absent `roster.toml` beside `self.db`.
- The assertions look independent of seat data, since the HANDOVER section (`anjir.py:2824`) does not read the roster. The tests should still pass, but I have not run them. The characterization changes silently, while spec §3 says "Affected test patch targets move in the same pure-move commit".
- Fix: list this path in the inventory. Either add a parallel patch on `anjirlib.core.roster.load_roster` in HBase (and WBase) and stage `tests/support.py` in commit 1, or state why TestHandoverStatus is independent of seat data.

**M3. The plan has no release step** (whole plan, Tasks 3 and 5)
- Evidence: the standing rule is a version bump, CHANGELOG entry and tag per merge, plus a roadmap row per slice. The previous release commit `7c46908` touched CHANGELOG.md, pyproject.toml and docs/roadmap.md. `tests/test_packaging.py:252` and `:260` tie pyproject, CHANGELOG and uv.lock together.
- Fix: put the 0.13.0 bump (pyproject, CHANGELOG, uv.lock) and the roadmap F3 row into commit 2, which keeps two commits. Add the PR, merge and tag steps.

## Minor

**m1. The unnamed-session `whoami` is unspecified** (plan line 76)
- Evidence: spec §4.3 covers it, but the plan does not say which lookup key to use or what `harness`/`last_model` return. `identity.from_env` gives `name: None` (`identity.py:17-19`). The text `whoami` looks up by `(harness, native_id)` (`anjir.py:733`).
- Fix: specify `(harness, native_id)` as the key and the output: name and seat null, harness taken from the identity.

**m2. The unnamed-DB fixture cannot be built with `db.connect`** (plan line 90)
- Evidence: `db.connect(":memory:")` runs `makedirs("")` and raises FileNotFoundError (`db.py:67`). A raw `:memory:` connection has no `sessions` table, which gives an `OperationalError`, which becomes a 500.
- Fix: in the test, use `sqlite3.connect(":memory:")` + `executescript(db.SCHEMA)` + `row_factory`. Convert rows to dicts, because a `sqlite3.Row` is not JSON-serializable.

**m3. The path the API derives can differ from the CLI path** (plan line 75)
- Evidence: the CLI uses `abspath(ANJIR_DB)` (`anjir.py:43`). `PRAGMA database_list` returns SQLite's full pathname, which may resolve symlinks such as `/var` to `/private/var` (not verified).
- Fix: tests assert roster contents, never path strings. Document the case of a symlinked `ANJIR_DB` in the operation doc.

**m4. The AD1 correction and the F11 mapping have no artifact and no owner** (plan lines 114-116)
- Evidence: Co-PM m1 was accepted as a `decisions.md` row. BA note c asks for an explicit task. `roadmap.md:66` says F11 is "to be settled in F3's plan". Foundation §6 names 9 slices (F3-F11) but §5 lists only 7 extraction steps.
- Fix: add a pm-owned task outside the two commits: a `decisions.md` row, and a roadmap F11 row with the proposed renumbering.

**m5. The roster test redirect is imprecise** (plan lines 24 and 56)
- Evidence: no TestRoster method is named, while the protocol redirects are. The "explicit facade assertions" the plan says to keep do not exist today; adding them as new test methods would break the 476 count.
- Fix: name the methods, and put `anjir.RosterError is core_roster.RosterError` and the other facade checks inside an existing method.

**m6. The new in-process registry tests need an extra import** (Task 5)
- Evidence: TestApiRegistry imports only `registry, ops_core` (`test_api.py:8`), so run alone it would not register `roster` or `whoami`.
- Fix: import `ops_roster` in its setUp.

**m7. The patch-inventory `rg` has no stated expected output** (plan line 60)
- Evidence: today it matches exactly 6 lines, all `anjir, "load_roster"`: `support.py` 229 and 262, and `test_handover.py` 51, 279, 310 and 318.
- Fix: state that expectation, plus any HBase addition from M2.

**m8. The envelope inventory leaves out `test_notices.py`** (plan lines 25-27)
- Evidence: `anjir.envelope_header` is called at `tests/test_notices.py:20`, `89`, `141`, `212` and `265`. TestB2aStates is redirected but these five calls are not listed.
- Fix: list `test_notices.py` as facade characterization that stays unchanged.

The same report is saved at `/Users/user/.claude/plans/you-occupy-the-plan-review-functional-blum.md`.

---

# Re-review of plan revision 2 (claude-opus-5-5, headless read-only, 2026-09-28 01:07 WIB, cost $1.69). Report verbatim:

blocking: the plan keeps the envelope tests in test_protocol.py, which contradicts foundation §5 ("move test classes to tests/test_<module>.py in commit (a)") and BA finding 5 that the PM accepted, and it justifies this with a wrong claim about the test count

This was a static, read-only review; no files in the repo were changed. The DeepSeek dry run (`docs/reviews/f3-plan-dryrun-deepseek.md`) tested revision 1: it quotes the sandbox note and the dotted unittest commands, which revision 2 no longer has. So none of the revision-2 changes have been run yet: the parallel core patches, the 8-line `rg` check, the release files and the 4/6 test split.

## Earlier findings

| # | Status | Plan lines |
|---|---|---|
| B1 named-session `whoami` test over HTTP | Resolved: now in-process, split into 4 registry tests and 6 server tests | 96, 123 |
| M1 targeted test commands fail on import | Resolved: `discover -p`/`-k` form | 47-50, 65 |
| M2 `_roster_or_warn` patch path | Resolved: parallel core patches in HBase and WBase | 30, 60 |
| M3 no release step | Mostly resolved; the remaining gaps are in m1 below | 107, 121 |
| m1 unnamed-session `whoami` | Resolved | 81 |
| m2 unnamed-DB fixture | Resolved | 95 |
| m3 path spelling and symlinks | Resolved | 79 |
| m4 AD1 correction and F11 owner | Partly resolved; see m3 below | 119 |
| m5 roster test redirect imprecise | Resolved | 24, 59 |
| m6 `ops_roster` import in TestApiRegistry | Resolved | 89 |
| m7 `rg` check had no expected output | Resolved: 8 lines. Checked today: 6 facade targets at `support.py:229,262` and `test_handover.py:51,279,310,318` | 30, 72 |
| m8 `test_notices.py` not listed | Resolved | 27 |

## Blocking

**B1. The envelope tests do not move to `tests/test_envelope.py`** (plan lines 20, 25, 57, 69)
- Evidence:
  - `docs/specs/2026-09-25-anjir-foundation-design.md:285` says: "From F3 on, each extraction step also moves that module's test classes to `tests/test_<module>.py` in commit (a)." F3 spec §1 (lines 28-30) says the foundation design is authoritative.
  - The PM accepted BA finding 5 (`f3-ba-spec.md:12`, `f3-ba-spec-response.md` row 5): "Name which classes move, so commit 1's 'same count' check is not satisfied by leaving them where they are." Spec §5 (lines 144-148) says "...before moving pure-helper tests."
  - The plan's reason at line 20 is wrong. You can move single test methods, and the count stays the same. `test_claim_replies` (`tests/test_protocol.py:149`) and `test_columns_and_migration` (`:184`) can stay behind while the pure methods move.
  - The plan reverses an accepted review decision and records no decision for doing so.
  - Roster is not affected: its pure tests already live in `tests/test_roster.py`.
- Fix:
  - In commit 1, create `tests/test_envelope.py` and move five methods into it, all pointing at `core.envelope`:
    - `test_envelope_fields_and_last_hop_warning`, `test_parse_reply_header` and `test_envelope_fyi_and_harness` from TestEnvelope;
    - `test_parse` and `test_envelope_verdict` from TestVerdictParse.
  - Keep the two ledger methods in `test_protocol.py` in their current classes.
  - Add `tests/test_envelope.py` to the commit-1 `git add` at line 69. The total stays 476.
  - Leave TestB2aStates in `test_send.py`; the redirect at line 26 is enough.

## Major

**M1. With an unnamed DB, the roster can silently come from `ANJIR_DB`, and the planned test does not catch it** (plan lines 79, 95)
- Evidence:
  - `load_roster` and `team_name` both do `path = path or roster_path()` (`anjir.py:61`, `anjir.py:85`). `roster_path()` reads `ANJIR_DB` (`anjirlib/core/db.py:54`).
  - For `:memory:` and temp DBs, `PRAGMA database_list` gives an empty filename. If a wrapper passes that on, it reads the roster beside `ANJIR_DB`, which breaks spec §4.3.
  - `Base` always sets `ANJIR_DB=self.db` (`tests/support.py:43-45`).
  - The test at line 95 only names "no unnamed-DB cwd fallback". It passes with this bug unless a valid roster sits beside `ANJIR_DB` while the unnamed case is checked.
- Fix:
  - At line 79, require `roster_data` and `whoami_data` to return an empty roster (`team: null`, `seats: []`) when the filename is empty, before they call `load_roster` or `team_name`. They must never pass an empty path.
  - At line 95, run the unnamed-DB check while a valid, non-empty `roster.toml` exists both beside `ANJIR_DB` and in cwd. Assert that both operations return an empty result.

## Minor

**m1. Commit 2 misses some release and docs files** (plan lines 107, 112, 121)
- Evidence:
  - `README.md:160` and `docs/reference.md:156-157` say the API offers only `health` and `/v1/events`. That is out of date once `roster` and `whoami` ship.
  - `docs/roadmap.md:58` already has an F3 row. The plan says to "add the F3 ... row", which would duplicate it. Commits, PR and done date are only known after the merge.
  - `docs/reference.md:207` requires an annotated tag on the merge commit.
- Fix:
  - Add `README.md` and `docs/reference.md` to commit 2, with a line naming `roster` and `whoami` as recorded-state reads.
  - Update roadmap row 58 in place: status and 0.13.0 in commit 2; commit range, PR and done date as a PM step after the merge.
  - Write "annotated tag `v0.13.0` on the merge commit".

**m2. `whoami` with an invalid roster is undefined for a non-session caller** (plan lines 81, 104)
- Evidence:
  - Over HTTP the caller is always `agent_http` (`anjirlib/api/http.py:139`).
  - Spec §4.2 says an invalid roster fails `whoami`; spec §4.3 says a non-session caller gets 200 with null fields.
  - The plan does not say whether a non-session `whoami` reads the roster. `test_roster_error_is_http_422` therefore has no defined outcome if it uses `/v1/whoami`, and two different implementations could both pass.
- Fix: state that a non-session `whoami` returns 200 with nulls without reading the roster, and that the 422 test uses `/v1/roster`. If a session `whoami` with an invalid roster should raise `RosterError`, test that in-process.

**m3. Ownership of the F11 mapping does not match the spec** (plan line 119)
- Evidence: spec §5 (lines 158-160) and the Co-PM m2 response (`f3-co-pm-spec-response.md`) both say the F3 plan owns the F11 mapping. The plan hands it to the PM and says "Do not invent that mapping". `docs/roadmap.md:66` still says "to be settled in F3's plan".
- Fix: either put the proposed F4-F11 mapping in the plan, based on foundation §5 order items 3-8 (`foundation-design.md:290-295`), or add a `docs/decisions.md` row that moves this job to the PM, so the spec requirement is formally closed.

**m4. The envelope mock inventory is incomplete** (plan line 30)
- Evidence: `tests/test_foundation.py:177` patches `anjir.uuid.uuid4`. After the move, `new_msg_id` lives in `core.envelope`. The patch still works only because both names point to the same `uuid` module object. The plan says there are "no moved-envelope mock targets", which leaves this out. The 8-line `rg` count is unaffected.
- Fix: list it in the inventory as a module-object patch that needs no change, as long as `core.envelope` calls `uuid.uuid4()` through the module.

## Assessment

Apart from the findings above, the plan works against the current code:
- `RosterError` keeps its identity, because both sides inherit from the same `AnjirError` in `core.errors`.
- The six facade `load_roster` patches all cover handover code that stays in `anjir.py` (`anjir.py:1475`, `1709`, `2290`).
- The parallel core patches cover `status_text` and `standup`, which go through `_roster_or_warn` (`anjir.py:2844`, `3008`).
- Every moved name, including the private ones, is in `testdata/import_surface.txt`, and the plan keeps it.
- `registry.check` accepts type lists, so the nullable fields work.
- The 422 catch needs `http.py` to import `anjirlib.core.roster`, which is allowed.
- `anjir serve --schema` goes through `api_http.registry`, so importing `ops_roster` in `http.py` is enough.
- No existing test asserts the exact set of operations; `test_api.py:21` and `:271` use `assertIn`.

With B1 and M1 fixed, the expected counts of 476 after commit 1 and 486 after commit 2 are consistent.
---

# Re-review of plan revision 3 (claude-opus-5-5, headless read-only, 2026-09-28 01:30 WIB, cost $1.24). Report verbatim:

blocking: the plan's F4-F11 mapping (plan:109) renumbers views/render and CLI to F10/F11. That contradicts the approved spec and the foundation's F12/F13 labels and FA order, and the plan's own "through F13" (plan:18).

Static, read-only judgment review of plan revision 3 (claude-opus-5-5). No files were changed. No dry run of revision 3 in this run. A copy of this report is saved at `/Users/user/.claude/plans/you-occupy-the-plan-review-lively-hellman.md`.

## Earlier findings (revision 2 report)
| # | Status | Plan |
|---|---|---|
| B1 envelope tests stay in test_protocol.py | Resolved: 5 methods move to `tests/test_envelope.py`, the 2 ledger methods stay, and the file is in the commit-1 `git add` | 25, 45, 59 |
| M1 unnamed DB falls back to ANJIR_DB | Resolved: empty result returned before `load_roster`/`team_name`; the test puts a roster beside ANJIR_DB and in cwd | 69, 85 |
| m1 README/reference/roadmap/tag | Resolved | 97, 111 |
| m2 non-session whoami vs invalid roster | Resolved: no roster read; the 422 test uses `/v1/roster`; the session `RosterError` case is tested in-process | 71, 86, 92, 94 |
| m3 F11 mapping owner | The plan now owns it, but the mapping is wrong: see B1 | 109 |
| m4 `anjir.uuid.uuid4` patch | Resolved | 18, 20, 43 |

## Blocking
**B1. The F4-F11 mapping contradicts the approved spec and the foundation** (plan:109)
- Evidence:
  - The plan maps F9 to "handoffs and handover", F10 to "views and render" and F11 to "CLI".
  - Foundation §6 (`foundation-design.md:308-309`) fixes F12 = views/render and F13 = CLI, both after FA (`:307`).
  - Foundation §5 depends on those labels: "until F13" (`:273`, `:278`), and the F1 matrix gates "F12 and F13" (`:277`).
  - The approved spec says "F12/F13 views/render" (`f3-design.md:24`) and "until F13" (`:51`). The plan itself says "through F13" (plan:18).
  - Under the plan's mapping F13 no longer exists, and views/CLI move ahead of FA. That changes the foundation sequence, while spec §5 (`:158`) allows the mapping only "without expanding scope".
  - The roadmap already splits handoffs (F9) from handover (F10) (`roadmap.md:64-65`). The only gap is that sessions and send share one row.
- Fix: change plan:109 to this mapping:
  - F4 adapters, F5 protocol, F6 sessions, F7 send, F8 notices, F9 outbox, F10 handoffs, F11 handover.
  - F12 views/render, F13 CLI and FA stay exactly as they are.
  - This covers foundation §5 items 3-8 (both two-module items split) and fills F11.
  - Every F12/F13 reference stays valid.

## Major
**M1. The revision-3 changes have never been dry-run** (plan:113; spec §5:153-154)
- Evidence:
  - The DeepSeek dry runs cover revisions 1 and 2 only (`f3-plan-dryrun-deepseek.md:54-106`).
  - Revision 3 changes the commit-1 file set: a new `tests/test_envelope.py` and a split of the `test_protocol.py` classes.
  - It also changes the wrapper control flow (an early return for an empty DB filename; a non-session whoami that skips the roster read), the cwd-roster test setup, the 422 route, and the README/reference edits.
  - Spec §5 requires plan-review to run a literal dry run for both commits.
- Fix: run a literal revision-3 dry run on a disposable copy before implementation. Record:
  - after commit 1: 476 tests in total, with test_protocol going from 32 to 27 and test_envelope at 5;
  - the 8-line `rg` output;
  - after commit 2: 486 tests on both interpreters.

## Minor
**m1. The seat-to-occupant lookup key is not stated** (plan:70-71)
- Evidence:
  - `sessions.name` is the primary key (`db.py:5-8`).
  - The only precedent looks up a seat's occupant by seat name: `SELECT * FROM sessions WHERE name=?` (`anjir.py:149`). The plan only says "from sessions".
  - For whoami, the plan does not say whether the seat comes from the recorded row's name or from the identity's name.
- Fix: state "occupant = the sessions row whose `name` equals the seat name". For whoami, resolve the seat from the recorded row's name.

**m2. The test that writes `roster.toml` into cwd does not say where cwd is** (plan:85)
- Evidence: plan:97 only protects `~/.anjir` ("beside self.db"). Followed literally, the test could write `roster.toml` into the repo root, which is the test runner's cwd. That leaves an untracked file behind, also when the test fails.
- Fix: require `os.chdir(self.tmp.name)` (or a subdirectory) with `addCleanup(os.chdir, <old cwd>)` before writing the cwd roster.

**m3. `uv lock` runs without the stated cache dir** (plan:97 vs plan:7)
- Evidence: every other uv call uses `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache`. The dry run succeeded on the host, but in a sandboxed runner a bare `uv lock` writes to `~/.cache/uv`.
- Fix: run `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv lock`, then check that `git diff uv.lock` changes only the anjir version.

## Checked against the code, no finding
- **Moved code:** every definition to be moved exists where the plan says (`anjir.py:32-119`, `308-352`, `453-455`).
  - The roster core needs only tomllib, os, re, `db` and `AnjirError`; the envelope core needs only re and uuid.
  - `roster_path` must call `db.db_path()` (`anjir.py:44`). No test patches `db_path` or `roster_path`.
- **Patches:**
  - The six facade patches still reach the `load_roster` callers that stay in the facade (`anjir.py:146`, `739`, `758`, `1475`, `1709`, `2290`).
  - The new core patches in HBase/WBase cover `_roster_or_warn` (`:2844`, `:3008`).
  - No test patches `team_name` (`:3012`).
- **Test split:** the five tests moving to `test_envelope.py` call only pure helpers (`test_protocol.py:133-182`). `test_claim_replies` (`:149`) and `test_columns_and_migration` (`:184`) need `self.conn`, so they stay.
- **HTTP:**
  - `RosterError` subclasses `AnjirError(Exception)`, not `ValueError`. A catch placed before the generic handler at `http.py:143-147` gives 422 and keeps 400 for bad input.
  - `registry.check` accepts type lists, so the nullable fields work.
  - The import-surface test only checks `dir(anjir)` (`test_foundation.py:47-51`).
  - The read-only HTTP connection (`file:{path}?mode=ro`) still reports a non-empty main filename. The revision-2 dry run passed the HTTP file-order test with it.
- **Version:** 0.12.1 → 0.13.0 follows the CHANGELOG rule that a feature slice bumps the minor version (`CHANGELOG.md:3-4`).

B1 only affects the PM's mapping step outside the two commits. A developer who follows Tasks 1-4 literally should get commit 1 at 476 tests and commit 2 at 486. Proving that for revision 3 still needs the dry run in M1.
---

# Re-review of plan revision 4 (claude-opus-5-5, headless read-only, 2026-09-28 02:06 WIB, cost $0.88). Report verbatim:

blocking: plan:69 and plan:85 tell the developer to make `whoami` return the roster shape `{"team": null, "seats": []}` on an unnamed DB. That contradicts spec §4.3 and the plan's own whoami schema (plan:72).

This was a read-only review of plan revision 4; no repo files were changed. I did not dry-run revision 4. The worktree `~/work/worktrees/anjir/f3-dryrun4-deepseek` exists but is still at baseline `9a27a28` with no changes.

## Findings from my revision 3 report
| # | Status | Plan |
|---|---|---|
| B1: the F4–F11 mapping renumbered F12/F13 | Resolved. F4 adapters … F11 handover; F12, F13 and FA are unchanged. This matches foundation §5 items 3–8 (`foundation-design.md:290-295`) and `roadmap.md:66-69`. | 111 |
| M1: revision 3 was never dry-run | Resolved for revision 3. The rev-3 dry run (`f3-plan-dryrun-deepseek.md`) shows 476/476, test_protocol 27 + test_envelope 5, 8 `rg` lines, then 486/486. The revision-4 changes have not been run (see m2). | 12 |
| m1: seat and occupant lookup key not stated | Resolved | 70-71 |
| m2: cwd location for the test roster not stated | Resolved (`os.chdir(self.tmp.name)` with `addCleanup`) | 85 |
| m3: `uv lock` without the cache dir | Resolved | 97, 99 |

Ambiguities 1, 2, 3, 5 and 6 from the revision-3 dry run are addressed at plan:44, 71, 85, 97 and 66.

## Blocking
**B1. `whoami` gets the wrong result shape on an unnamed DB** (plan:69, plan:85)
- **Evidence:**
  - plan:69 says both `roster_data` and `whoami_data` return "the empty roster result (`team: null`, `seats: []`)" when the filename is empty.
  - plan:85 says to "assert both return exactly `{"team": null, "seats": []}`".
  - Spec §4.3 (`f3-design.md:107`) and plan:72 define `whoami`'s result as `{"principal","name","harness","last_model","seat"}`, with `additionalProperties: false`.
  - `registry.call` (`anjirlib/api/registry.py:41-48`) checks only the input, never the output. So a developer who follows the plan literally ships a `whoami` that breaks the spec, and every planned test still passes: test 1 uses the file DB, and test 3 asserts the wrong shape.
  - The revision-3 dry run did not follow this text literally: `f3-dryrun3-deepseek/tests/test_api.py:126-128` asserts the whoami shape. That is why the test counts do not show the problem.
- **Fix:**
  - At plan:69, keep the early empty return for `roster_data` only.
  - For `whoami_data`, treat an empty filename as an empty roster: `seat: null`, never read `ANJIR_DB` or cwd, and still return the recorded whoami fields.
  - At plan:85, assert that `roster` equals `{"team": null, "seats": []}` and that `whoami` equals the full whoami object with `seat: null`.
  - In the same tests, check both outputs against `registry.get(op).output` with `registry.check`.

## Minor
**m1. A named session with no `sessions` row is not specified, and test 4's setup is ambiguous** (plan:71, plan:86)
- **Evidence:**
  - plan:71 covers an "unnamed session (`name: null`)" and a "named row". It does not cover an identity that has a `name` but no matching `(harness, native_id)` row.
  - `identity.from_env` never produces that combination (`identity.py:11-16`), but test 4's literal call passes `"name":"x"`.
  - plan:86 says "assert recorded fields" but does not say whether the test inserts a row named `x`.
  - The revision-3 test inserts no row and expects `name: "x"`, taken from the identity (`f3-dryrun3-deepseek/tests/test_api.py:132-135`). Under revision 4's rule ("the recorded row's name, not `identity.name`"), the same call returns `name: null`.
- **Fix:**
  - State that test 4 inserts a `sessions` row named `x`, with a recorded `last_model`, and that `x` is absent from the roster.
  - Define the no-row output explicitly: `name`, `last_model` and `seat` null, `harness` taken from the identity.

**m2. The revision-4 changes have not been dry-run** (plan:12, plan:115; spec §5:153-154)
- **Evidence:** plan:12 cites the revision-3 dry run. Revision 4 changes three things:
  - how the wrapper finds the seat (from the recorded row's name);
  - test 3 (the symlink case and the whoami assertion);
  - what test 4 expects (m1).

  The `f3-dryrun4-deepseek` worktree is untouched.
- **Fix:** after B1 and m1 are fixed, run a literal revision-4 dry run and record the same evidence:
  - after commit 1: 476 tests, with test_protocol at 27 and test_envelope at 5;
  - the 8 `rg` lines;
  - after commit 2: 486 tests on both interpreters.

**m3. The symlinked `ANJIR_DB` case in test 3 is under-specified and proves little** (plan:69, plan:85)
- **Evidence:**
  - The operations never read `ANJIR_DB` (plan:69), so pointing `ANJIR_DB` at a symlink does not exercise the wrappers.
  - The plan does not say which path the served connection is opened through, or where the symlink sits relative to `roster.toml`.
  - The case that matters is a symlink in a different directory from its target. There, `PRAGMA database_list` gives SQLite's resolved path, while the CLI uses `abspath(ANJIR_DB)` (`anjir.py:43`), so the two can read different rosters.
  - Spec §4.3:111-112 accepts that difference, but nothing documents it.
- **Fix:**
  - Specify the setup: the symlink lives in another directory, the connection is opened through the symlink, and `roster.toml` exists only beside the target.
  - Assert that the target's roster is returned.
  - Document the CLI/API difference in the operation's doc text.

## Checked, no finding
- **`envelope_header`:** moving it out of `anjir.py:453` and adding a facade import keeps `delivery_state`'s call working. `envelope_header`, `delivery_state` and `uuid` stay in `testdata/import_surface.txt:156,158,224`.
- **`uuid` patch:** `anjir.py:16` imports `uuid` and still uses it at `:1491`, `:1830` and `:2132`. The patch on `anjir.uuid.uuid4` at `tests/test_foundation.py:177` therefore still reaches `core.envelope.new_msg_id` through the shared module object.
- **422 handling:** the `RosterError` catch goes before `except ValueError` and `except Exception` (`http.py:140-147`). `RosterError` is not a `ValueError`, so bad input keeps returning 400.
- **HTTP `whoami`:** the caller is always `agent_http` (`http.py:139`), so it never reads the roster. This matches plan:92 and :94.
- **Roadmap:** the F3 row (`roadmap.md:58`) fits the plan:97 edit, which only ticks the checkbox and sets Release to 0.13.0.

With B1 fixed, a developer who follows Tasks 1–4 literally should get commit 1 at 476 tests (27 + 5 split, 8 `rg` lines) and commit 2 at 486 on both interpreters, with no CLI behaviour change.

This report is also saved at `/Users/user/.claude/plans/you-occupy-the-plan-review-quizzical-island.md`.
---

# Re-review of plan revision 5 (claude-opus-5-5, headless read-only, 2026-09-28 02:27 WIB, cost $0.88). Verdict OK. Report verbatim:

OK

# Re-review of plan revision 5 (claude-opus-5-5, read-only)

This was a read-only review; no repo files were changed. I did not dry-run revision 5 itself. The `f3-dryrun5-deepseek` worktree is still at baseline `9a27a28` with no changes. The evidence I rely on:
- the revision-4 literal dry run: `f3-dryrun4-deepseek`, commits `20536c9` and `ebce84f`;
- one read-only SQLite probe, described under m1.

## Findings from my revision 4 report

| # | Status | Plan |
|---|---|---|
| B1: `whoami` returned the roster shape on an unnamed DB | **Resolved.** The early empty return now applies to `roster_data` only. `whoami_data` treats an empty filename as an empty roster and returns the full whoami object with `seat: null`. The test checks both outputs with `registry.check(registry.get(op).output, …) == []`. | 69, 85 |
| m1: named identity with no `sessions` row; test 4 setup unclear | **Resolved.** The no-row output is defined: null `name`/`last_model`/`seat`, `harness` from the identity. Test 4 inserts a row named `x` that is absent from the roster, and checks the no-row case separately. | 71, 86 |
| m2: revision 4 had not been dry-run | **Resolved for revision 4.** The revision-4 dry run shows 476/476 on both interpreters, `test_protocol.py` at 27 and `test_envelope.py` at 5, 8 `rg` lines, then 486/486 and an `uv.lock` diff of only the version. The revision-5 text changes are covered only in part (see m1). | 12 |
| m3: symlink case under-specified | **Resolved.** The symlink sits in a different directory next to a conflicting `roster.toml`, and the connection is opened through the symlink. The test asserts which roster's data comes back, and the CLI/API path difference goes into the operation descriptions. | 69, 85 |

The dry-run-4 ambiguities are also handled:
- The whoami seat has an explicit required set (plan:72).
- The symlink test now discriminates between implementations (plan:85).
- The "public name" wording is harmless because `import_surface.txt` stays unchanged (plan:20).

## Minor

**m1. Revision 5 is cited as "confirmed by the revision-4 dry run", but it now opens the connection through the symlink, and that has never been run** (plan:12, plan:85)
- Evidence:
  - The revision-4 test put the symlink in `linkdir` but ran the operations on `self.conn`, which is opened over the real `self.db` path (`f3-dryrun4-deepseek/tests/test_api.py:132-149`).
  - With the real path, `PRAGMA database_list` would return the target path whether or not SQLite resolves symlinks.
  - Revision 5 requires "open the served connection through that symlink". That test passes only if SQLite puts the resolved path in `database_list`.
  - Read-only probe: opening `file:/tmp/memtest_copy2.sqlite?mode=ro` (python3, SQLite 3.53.4) gave `[(0, 'main', '/private/tmp/memtest_copy2.sqlite')]`, so a symlinked directory is resolved.
  - Not verified: a symlink on the DB file itself, and the SQLite version under uv Python 3.12.
  - Spec §5:153-154 requires a literal dry run of the plan under review.
- Fix: run the pending revision-5 dry run in `f3-dryrun5-deepseek` and record the same evidence as before:
  - after commit 1: 476 tests on both interpreters, `test_protocol.py` 27, `test_envelope.py` 5, and the 8 `rg` lines;
  - after commit 2: 486 tests on both interpreters;
  - the symlink test passing on both interpreters.

  If the file-symlink case does not resolve on either interpreter, symlink the containing directory instead.

**m2. An unnamed or unmatched session with an invalid roster allows two different outcomes** (plan:71)
- Evidence:
  - plan:71 says "A session `whoami` reads the roster … and propagates its `RosterError`".
  - It also says an unnamed session and a no-row session get `seat: null`, but it does not say whether they read the roster first.
  - The revision-4 implementation reads the roster only when a named row exists (`f3-dryrun4-deepseek/anjirlib/core/roster.py:142-150`).
  - A literal reading could just as well read it for every session. The result would then be `RosterError` rather than 200 with `seat: null`.
  - No planned test tells these two apart: test 4's invalid-roster case uses a named row, and HTTP `whoami` is always `agent_http` (`http.py:139`).
  - Spec §4.2 ("invalid roster fails `whoami`") and §4.3 ("an unnamed session has no resolved seat") allow either reading.
- Fix: state one rule. I recommend: read the roster only when a recorded row with a non-null `name` exists, which matches the revision-4 behaviour. Add one assertion to the existing test 4 (no count change): an unnamed session with an invalid roster returns the null-seat result.

**m3. The PM's roadmap edit for the F4-F11 mapping collides with commit 2** (plan:113 vs plan:97 and plan:104)
- Evidence:
  - plan:113 has the PM record the mapping in `docs/roadmap.md` "after plan review", outside the two commits. It names no branch.
  - Case 1, uncommitted on `f3`: commit 2's `git add docs/roadmap.md` (plan:104) picks it up. That breaks "update the existing F3 roadmap row only" (plan:97).
  - Case 2, committed on `f3`: that is a third F3 commit, which plan:3 forbids.
  - Case 3, on `master`: it edits rows F4-F11 (`roadmap.md:59-66`), right after the F3 row (`:58`) that commit 2 edits. Adjacent hunks are likely to conflict at merge.
- Fix: record the mapping in the same post-merge roadmap update that adds the commit range, PR and done date (plan:113). Leave `docs/decisions.md`, which is untracked, as it is.

## Checked against the code, no finding
- **Moved code and facade:**
  - Every name to be moved is in `testdata/import_surface.txt`.
  - `RosterError` identity holds, because both sides use the shared `AnjirError` (`core/errors.py`).
  - `anjir.whoami` (`anjir.py:733-752`) and `_send_profile` still call the facade `load_roster`, so the six facade patches still reach them.
  - The core patches in HBase and WBase cover `_roster_or_warn`.
- **`uuid` patch:** `anjir.uuid` is the same module object as `core.envelope.uuid`, so the patch at `tests/test_foundation.py:177` still works.
- **Registry and identity:**
  - `registry.call` passes `fn(conn, identity, **args)` (`registry.py:41-48`), which fits `roster_data(conn)` and `whoami_data(conn, identity)`.
  - `identity.http_agent()` is `{"principal": "agent_http"}` (`identity.py:22-24`), so HTTP `whoami` returns 200 with null fields and never reads the roster.
- **Schema and connections:**
  - `sessions` has `name` as primary key and a `last_model` column (`db.py:5-8`).
  - The read-only URI connection (`db.py:60-66`) reports a non-empty main filename.
  - `registry.check` accepts type lists, so the nullable fields work.
- **HTTP errors:** `RosterError` is not a `ValueError`, so a catch placed before `except ValueError` and `except Exception` (`http.py:140-147`) gives 422 and keeps 400 for bad input.
- **Counts:** 4 registry tests + 6 server tests = 10, so 476 → 486. The 0.12.1 → 0.13.0 bump and `uv lock` produced a version-only diff in the revision-4 dry run.

Revision 4 was followed literally in its dry run and gave commit 1 at 476 tests (27 + 5 split, 8 `rg` lines) and commit 2 at 486 on both interpreters, with no CLI behaviour change. Revision 5 should give the same, provided the symlink test in m1 passes; the revision-5 dry run has not confirmed that yet.