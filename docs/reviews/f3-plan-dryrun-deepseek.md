# F3 plan review: plan-review seat, literal dry run (kenari/deepseek-v4-1-flash via opencode)

Run 2026-09-28 00:40-00:58 WIB in the disposable copy ~/work/worktrees/anjir/f3-dryrun-deepseek (commits e0db416, d45a5c7 there). Final report verbatim:

## Summary

I applied the plan literally, task by task, in the disposable copy. The two commits exist (`e0db416` pure move, `d45a5c7` wrappers), the F3 documents stayed untracked, and the counts are **476 → 486** on both interpreters.

---

**OK**

Per task:

**Task 1 — baseline (no commit)**
- `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv run python -m unittest discover -s tests -v` → exit 0, `Ran 476 tests ... OK` (Python 3.12.14)
- `python3 -m unittest discover -s tests -v` → exit 0, `Ran 476 tests ... OK` (Python 3.14.7)
- `git status --short` → only the pre-existing untracked F3 docs. **No bind failures on this host** (the plan's 18-PermissionError sandbox note did not reproduce).

**Task 2 — pure modules + facade**
- `python3 -m unittest tests.test_roster tests.test_protocol tests.test_send -v` → **exit 1**, `ModuleNotFoundError: No module named 'support'` ×3, `Ran 3 tests... FAILED (errors=3)`. Command form is wrong (see findings). Verified equivalent via discovery: test_roster 46 OK, test_protocol 32 OK, test_send 38 OK.
- `python3 -m unittest tests.test_foundation.TestFoundationNet.test_import_surface_is_kept -v` → **exit 1**, same `ModuleNotFoundError`. Via discovery: `test_import_surface_is_kept ... ok` (Ran 13, OK).
- `git diff --check` → exit 0.

**Task 3 — redirect pure tests + commit 1**
- `rg -n 'mock\.patch.*(...)' tests` → exactly the 6 documented targets (support.py:229,262; test_handover.py:51,279,310,318), none changed.
- `python3 -m unittest tests.test_packaging.TestVersion.test_version_flag_matches_pyproject_from_any_cwd -v` → **exit 1**, same `ModuleNotFoundError`. Via discovery: `... ok`.
- `uv run python ... discover` → exit 0, **Ran 476 OK**; `python3 ... discover` → exit 0, **Ran 476 OK**.
- `git diff --check` → exit 0. Commit 1 made with the exact listed `git add`/message.

**Task 4 — wrappers** (no command listed; built as specified): `roster` and `whoami` registered once as `registry.READ` with `additionalProperties:false` inputs; `roster_data`/`whoami_data` in core/roster.py use `PRAGMA database_list` only (`_served_roster_path`), empty/unnamed → empty roster; occupant limited to `{"harness","last_model"}`; RosterError caught → 422 in `Handler._route` before generic handlers. Verified: registry = `['health','roster','whoami']`, `envelope` absent; whoami seat props exclude occupant; no forbidden imports in core.

**Task 5 — wrapper tests + commit 2**
- Added exactly 10 named tests. `uv run python ... discover` → exit 0, **Ran 486 OK**; `python3 ... discover` → exit 0, **Ran 486 OK**; `git diff --check` → exit 0; commit 2 made with the exact `git add`/message. Total exactly 2 commits; docs untracked.

Independent checks (beyond listed commands): `build_envelope`/`parse_reply_header`/`parse_verdict` output compared against `git show 9a27a28:anjir.py` → identical on 6 envelope cases and all parse cases; `claim_replies`, text `whoami`, `roster_text`, `_seat_state` remain in anjir.py; `serve --schema` has no `envelope`.

---

**Places the plan was ambiguous or wrong**

1. **Blocking-by-documentation: three commands are not runnable as written (Task 2 step 3, Task 3 step 3).** `tests` is not a package and `tests/support.py` is imported as top-level `support`, so `python3 -m unittest tests.test_roster tests.test_protocol tests.test_send`, `python3 -m unittest tests.test_foundation.TestFoundationNet.test_import_surface_is_kept`, and `python3 -m unittest tests.test_packaging.TestVersion.test_version_flag_matches_pyproject_from_any_cwd` all fail at import with `ModuleNotFoundError: No module named 'support'` (exit 1). They are only runnable through `discover -s tests` (which puts `tests/` on `sys.path`) or by running from inside `tests/`. Impact: minor — the same tests pass under discovery, and the full-suite gates (the load-bearing acceptance) do pass. Fix: replace the dotted forms with `discover -s tests -p '<file>.py'`, or document `cd tests && python3 -m unittest test_....`.

2. **Task 5 "raising suite count to 486" vs. Task 3 "exactly 476 tests before/after" constrains edits to existing tests.** Adding any helper test method during commit 1 would break the 476 invariant. I kept the mandatory facade assertions (`anjir.load_roster`, `anjir.team_name`, `anjir.roster_path`, `anjir.RosterError`) by folding them into existing `TestRoster` methods rather than adding new ones; the plan does not say how to satisfy "keep explicit facade assertions" without a count change. Ambiguity, not an error.

3. **Task 5 test #7 `test_whoami_http_named_session_without_roster_seat` is underspecified.** Over HTTP the identity is always `identity.http_agent()` = `{"principal":"agent_http"}`, so a named session can never reach `whoami` through the real route. The test therefore needs a probe operation that calls `whoami_data` with a supplied session identity (as I did). The test name implies the real `/v1/whoami` route covers it, which is not achievable.

4. **Task 4 step 4 / spec §4.3 nullable typing.** The spec table shows e.g. `harness`, `last_model` as plain fields, but for a non-null occupant they are recorded session values; `last_model` can be NULL in `sessions`. I typed `last_model` (and the seat's optional fields) as `["string","null"]` per "required/null-able properties". The plan says "literal §4.3" without enumerating which leaf types are null-able beyond occupant — reasonable-reading ambiguity.

5. **Task 1 sandbox note did not apply.** The plan's baseline paragraph asserts "18 existing API-server tests failed at TCP bind() with PermissionError" and that "Python 3.12's full run exceeded the runner's 30-second window." On this host both ran clean (476 OK, ~40–45 s) with no bind failures. Not wrong code, but the recorded baseline environment differs from the dry-run host; counts were unaffected.

---

# Dry run of plan revision 2 (kenari/deepseek-v4-1-flash, copy ~/work/worktrees/anjir/f3-dryrun2-deepseek, commits 98a0ef7 and 5c9dc36 there, 2026-09-28 01:07-01:23 WIB). Final report verbatim:

Everything checks out literally. Final report.

OK

## Per-task evidence

**Task 1 — baseline (no commit)**
- `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv run python -m unittest discover -s tests -v` → exit 0, `Ran 476 tests ... OK` (Python 3.12.14).
- `python3 -m unittest discover -s tests -v` → exit 0, `Ran 476 tests ... OK` (Python 3.14.7).
- `git status --short` → only the five pre-existing untracked F3 documents (`docs/decisions.md`, `docs/intent/`, `docs/plans/2026-09-28-anjir-f3.md`, `docs/reviews/`, `docs/specs/2026-09-27-anjir-f3-design.md`).

**Task 2 — pure modules and facade (no commit)**
- Created `anjirlib/core/roster.py`, `anjirlib/core/envelope.py` (verbatim bodies); replaced old defs in `anjir.py` with `from anjirlib.core.roster import (...)` / `from anjirlib.core.envelope import (...)`; kept `_seat_state`, `roster_text`, text `whoami`, `claim_replies`.
- `python3 -m unittest discover -s tests -p 'test_roster.py' -v` → exit 0, `Ran 46 tests ... OK`.
- `... -p 'test_protocol.py' -v` → exit 0, `Ran 32 tests ... OK`.
- `... -p 'test_send.py' -v` → exit 0, `Ran 38 tests ... OK`.
- `... -p 'test_foundation.py' -k test_import_surface_is_kept -v` → exit 0, `Ran 1 test ... OK`.
- `git diff --check` → exit 0.

**Task 3 — redirect tests, commit 1**
- Import added to `tests/test_roster.py`, `tests/test_protocol.py`, `tests/test_send.py`; four facade identity assertions folded into the named `TestRoster` methods; parallel `core_roster.load_roster` patches added to `HBase`/`WBase`.
- `rg -n 'mock\.patch.*(load_roster|...)' tests` → exactly 8 lines (support.py:230/233/266/269 + test_handover.py:51/279/310/318), matching the plan.
- `python3 -m unittest discover -s tests -p 'test_packaging.py' -k test_version_flag_matches_pyproject_from_any_cwd -v` → exit 0, `Ran 1 test ... OK`.
- `uv run python ...` → exit 0, `Ran 476 tests ... OK`; `python3 ...` → exit 0, `Ran 476 tests ... OK`. `git diff --check` → exit 0.
- Commit 1 `98a0ef7 refactor(anjir): extract roster and envelope helpers` (7 files). 476 unchanged.

**Task 4 — recorded-state wrappers (no commit)**
- Added `roster_data`/`whoami_data` to `core/roster.py`; created `anjirlib/api/ops_roster.py` (two reads, §4.3 schemas); `http.py` imports `ops_roster` and returns 422 for `RosterError` before 400 (`ValueError`) / 500.
- In-process checks: `roster` and `whoami` registered once, kind `read`, `envelope` absent; served-DB roster and `:memory:` empty-roster confirmed.

**Task 5 — wrapper tests, release, commit 2**
- Added 10 tests to `tests/test_api.py` (4 registry + 6 HTTP); `TestApiRegistry.setUp` now imports `ops_roster`.
- `python3 -m unittest ... -p 'test_api.py' -v` → exit 0, `Ran 36 tests ... OK` (26 + 10).
- Bumped `pyproject.toml` and `uv.lock` to `0.13.0` (`uv lock` → exit 0, "Resolved 1 package"); added `CHANGELOG.md` top `## [0.13.0]` entry; added F3 completed/release row + change-log line to `docs/roadmap.md`.
- `uv run python ... discover -s tests -v` → exit 0, `Ran 486 tests ... OK`; `python3 ...` → exit 0, `Ran 486 tests ... OK`. `git diff --check` → exit 0.
- Commit 2 `5c9dc36 feat(anjir): add roster and whoami read operations` (8 files). Total exactly two commits; F3 documents still untracked.
- Final post-commit-2 gate: both interpreters `Ran 486 tests ... OK`.

## Places the plan was ambiguous or wrong

1. **Task 4.1 name collision (plan silent, required a non-obvious choice).** `ops_roster.py` must register operations literally named `roster` and `whoami`, but the module naturally wants to import `anjirlib.core.roster`. A plain `from anjirlib.core import roster` is shadowed by the `@registry.operation("roster", ...)`-decorated function, so the delegate call fails with `AttributeError: 'function' object has no attribute 'roster_data'`. I resolved it by importing `from anjirlib.core import roster as core_roster`. The plan's "contains only decorators and delegates" gives no guidance on this aliasing.

2. **`RosterError` import location in `http.py` (plan says catch it, not from where).** `RosterError` lives in `anjirlib.core.roster`, not `anjirlib.core.errors`; the plan does not name the import path. I used `from anjirlib.core.roster import RosterError`.

3. **Task 5 release artefacts under-specified.** "regenerate/update the `anjir` package version in `uv.lock`" is ambiguous between running `uv lock` and hand-editing; I ran `uv lock` (succeeded, changed only the version) — equivalent to the manual edit. The roadmap row content ("the F3 completed/release row") gives no field values (dates, branch, PR); I filled `start/done 2026-09-28`, branch line `f3-dryrun2-deepseek`, `PR: pending`, release `0.13.0`, matching the file's format rules, but these strings are the plan author's left-open choice, not verified.

4. **Task 3 note on `test_claim_replies` placement (minor inconsistency, not blocking).** The plan inventory says "Redirect only … `test_envelope_fyi_and_harness`, `test_parse`, and `test_envelope_verdict`" in `TestEnvelope`/`TestVerdictParse`, and separately "Keep `TestEnvelope.test_claim_replies`". `test_claim_replies` sits between the redirected methods in `TestEnvelope`; I left it on the facade as instructed. No code impact.

5. **`testdata/import_surface.txt` untouched.** The plan requires preserving every listed name (facade re-export), which holds, but the plan never instructs updating the surface file to record the new core location. Left unchanged as written.

No deviations were improvised: every command ran exactly as listed, and all exits/counts matched (476 → 486).

---

# Dry run of plan revision 3 (kenari/deepseek-v4-1-flash, copy ~/work/worktrees/anjir/f3-dryrun3-deepseek, commits 1e1de30 and d886179 there, 2026-09-28 01:27-02:02 WIB). Verdict line: OK. Final report verbatim:

# Per-task evidence

Baseline commit `9a27a28`; final HEAD `d886179`; exactly 2 commits; worktree `/Users/user/work/worktrees/anjir/f3-dryrun3-deepseek`.

## Task 1 — baseline (no commit)

| Command | Exit | Key output |
|---|---|---|
| `python3 --version` | 0 | `Python 3.14.7` |
| `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv run python --version` | 0 | `Python 3.12.14` |
| `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv run python -m unittest discover -s tests -v` | 0 | `Ran 476 tests in 40.385s` / `OK` |
| `python3 -m unittest discover -s tests -v` | 0 | `Ran 476 tests in 41.709s` / `OK` |
| `git status --short` | 0 | 5 pre-existing untracked F3 docs (`docs/decisions.md`, `docs/intent/`, `docs/plans/2026-09-28-anjir-f3.md`, `docs/reviews/`, `docs/specs/2026-09-27-anjir-f3-design.md`) |

Baseline 476 OK on both interpreters as expected.

## Task 2 — commit 1 `1e1de30 refactor(anjir): extract roster and envelope helpers`

Created `anjirlib/core/roster.py`, `anjirlib/core/envelope.py`, `tests/test_envelope.py`; modified `anjir.py`, `tests/test_roster.py`, `tests/test_protocol.py`, `tests/test_send.py`, `tests/support.py` (exactly the plan's file list).

| Command | Exit | Key output |
|---|---|---|
| `python3 -m unittest discover -s tests -p 'test_roster.py' -v` | 0 | `Ran 46 tests in 0.959s` / `OK` |
| `python3 -m unittest discover -s tests -p 'test_envelope.py' -v` | 0 | `Ran 5 tests in 0.023s` / `OK` |
| `python3 -m unittest discover -s tests -p 'test_protocol.py' -v` | 0 | `Ran 27 tests in 0.449s` / `OK` |
| `python3 -m unittest discover -s tests -p 'test_send.py' -v` | 0 | `Ran 38 tests in 0.996s` / `OK` |
| `python3 -m unittest discover -s tests -p 'test_foundation.py' -k test_import_surface_is_kept -v` | 0 | `Ran 1 test` / `OK` |
| `rg -n 'mock\.patch.*(...)' tests` | 0 | exactly **8** lines: 6 facade (`support.py:230,266`; `test_handover.py:51,279,310,318`) + 2 core (`support.py:233,269`) |
| `python3 -m unittest discover -s tests -p 'test_packaging.py' -k test_version_flag_matches_pyproject_from_any_cwd -v` | 0 | `Ran 1 test` / `OK` |
| `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv run python -m unittest discover -s tests -v` (commit-1 state, Task-3/4 changes stashed) | 0 | `Ran 476 tests in 40.685s` / `OK` |
| `python3 -m unittest discover -s tests -v` (commit-1 state) | 0 | `Ran 476 tests in 41.121s` / `OK` |
| `git diff --check` | 0 | empty |

Commit 1 count identical to baseline (476), as required. `test_envelope.py` is a method split, not a count change.

## Task 3 — recorded-state wrappers (no separate commit; folded into commit 2)

Modified `anjirlib/core/roster.py` (+`roster_data`, `whoami_data`), created `anjirlib/api/ops_roster.py`, modified `anjirlib/api/http.py`. Verified directly:

- `roster_data`/`whoami_data` both resolve `main`'s filename via `PRAGMA database_list`; empty filename returns `{"team": null, "seats": []}` before touching `load_roster`/`team_name`.
- `roster`/`whoami` registered exactly once each, `registry.READ`, input `{"type":"object","additionalProperties":false}`; no `envelope` registration; authorization untouched.
- Schemas (round-tripped): `roster` required `[team, seats]`, seat required `[name,nickname,position,character,duties,profile,occupant]`, occupant `{object|null}` required `[harness,last_model]` with `last_model: ["string","null"]`; `whoami` required `[principal,name,harness,last_model,seat]`, `principal` string, others nullable.
- `handler._route` catches `RosterError` (imported specifically) before generic handlers → 422.

## Task 4 — commit 2 `d886179 feat(anjir): add roster and whoami read operations`

Added exactly 10 tests to `tests/test_api.py` (`TestApiRegistry` 26→30, `TestApiServer` 26→32; file 26→36); bumped `pyproject.toml` 0.12.1→0.13.0; added top `CHANGELOG.md` [0.13.0]; `uv lock` regenerated (`Updated anjir v0.12.1 -> v0.13.0`); updated README/reference/roadmap.

| Command | Exit | Key output |
|---|---|---|
| `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv run python -m unittest discover -s tests -v` | 0 | `Ran 486 tests in 43.758s` / `OK` |
| `python3 -m unittest discover -s tests -v` | 0 | `Ran 486 tests in 44.076s` / `OK` |
| `git diff --check` | 0 | empty |
| `git commit` (files as listed) | 0 | 9 files changed, `ops_roster.py` created |

Independent HTTP probe (manual, beyond the tests): empty DB roster `(200, {"team": null, "seats": []})`; invalid `roster.toml` → `422`; `/v1/envelope` → `404`; `POST /v1/roster {"bogus":1}` → `400`; `/v1/whoami` non-session → `200` all nulls.

Final: `git rev-list --count 9a27a28..HEAD` = `2`; `git status --short` = the same 5 pre-existing untracked F3 docs only (not staged).

# Places the plan was ambiguous or wrong

1. **`envelope_header` inventory conflicts with "delivery-state helpers stay" (major).** Plan line 18 lists `envelope_header` in the `core.envelope` move, but in the baseline it is defined only in the B2a §4 delivery-state section (original `anjir.py:453`), which line 18/61 says stays in `anjir.py` for F4. `delivery_state` calls it. Applying the plan literally (line 43 "copy the inventoried functions"; line 44 "replace old definitions with facade compatibility imports") forced deleting the original `anjir.py` definition so `anjir.envelope_header is core_envelope.envelope_header` holds. A naive reading leaves two definitions and a broken facade identity (which `TestRoster`-style identity assertions and the import surface would expose). Note two same-named helpers existed in the design's mind but only one in code.

2. **`whoami` roster source not stated in Task 3.4, only implied in 3.2 (major).** Task 3.4 says "A session whoami reads the roster and propagates its `RosterError`" without naming the path source; Task 3.2 says "**Both** first find `main`'s filename using the served connection's `PRAGMA database_list`". Read together, `whoami` must read the roster **beside the served connection**, not `ANJIR_DB`/cwd. A `load_roster()` (env-based) implementation — my first pass — passes 3.4 in isolation but fails Task-4's `test_operations_use_served_connection_roster_contents_or_empty_unnamed_db`. Plan should state the whoami path source explicitly.

3. **Required symlinked-`ANJIR_DB` test has no named test (minor).** Task 3.2 requires "Tests assert data, not derived-path spelling, including a symlinked `ANJIR_DB` case", but none of the ten enumerated Task-4 tests exercises a symlinked `ANJIR_DB`. Literal application yields no such test; the requirement is unfulfilled by the named test list.

4. **Naming collision hazard unaddressed for the `whoami` operation vs `anjir.whoami` (minor).** The plan (line 68) explains the `roster` module-shadowing reason for importing `core_roster` as an alias, but the registered function is also literally `whoami`, which the same file aliasing handles only for the module. It works, but the plan's stated reason ("the functions registered literally as `roster` and `whoami` would otherwise shadow that module") is only about the module name; no other collision is discussed.

5. **`docs/roadmap.md` row wording (minor).** Plan line 97 says "Update the existing F3 roadmap row in place with status and `0.13.0`; do not add merge-only fields yet." Ambiguous whether "status" means the checkbox only or also the `done` date. I set the checkbox to `[x]` and `Release` to `0.13.0`, leaving `start`/`done`/branch/commits/PR untouched, matching "do not add merge-only fields yet".

6. **Commit-boundary for `anjirlib/core/roster.py` (minor).** The plan lists `core/roster.py` in both commit-1 files (move, line 41) and commit-2 files (Task 3.1, line 66) without saying the file carries two stages of content. I had to reconstruct the pure-move content for commit 1 and the data-helper content for commit 2 so commit 1 remained a pure move at 476.

7. **`roster` result empty-shape wording (minor).** Spec §4.3 gives `{"team": string|null, "seats": [...]}` and Task 3.2 says the empty result is "`team: null`, `seats: []`". The empty result is `{"team": None, "seats": []}` — unambiguous, noted only because the plan writes the fields without the JSON braces in one place.

---

# Dry run of plan revision 4 (kenari/deepseek-v4-1-flash, copy ~/work/worktrees/anjir/f3-dryrun4-deepseek, commits 20536c9 and ebce84f there, 2026-09-28 02:04-02:22 WIB). Final report verbatim:

OK

Plan applied literally in `/Users/user/work/worktrees/anjir/f3-dryrun4-deepseek`; all listed commands passed; counts 476 (commit 1) then 486 (commit 2) on both interpreters; exactly two commits, F3 documents left untracked.

## Task 1 — baseline (no commit)
- Command: `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv run python -m unittest discover -s tests -v` → exit 0, `Ran 476 tests ... OK`
- Command: `python3 -m unittest discover -s tests -v` → exit 0, `Ran 476 tests ... OK` (python3 = 3.14.7)
- `git status --short`: five pre-existing untracked F3 docs only. No unrelated modification.

## Task 2 — pure modules, facade, test move (commit 1 `20536c9`, 8 files)
- `test_roster.py` → exit 0, Ran 46, OK
- `test_envelope.py` → exit 0, Ran 5, OK (new file, 5 methods as specified)
- `test_protocol.py` → exit 0, Ran 27, OK (32→27 as specified)
- `test_send.py` → exit 0, Ran 38, OK
- `test_foundation.py -k test_import_surface_is_kept` → exit 0, Ran 1, OK
- `test_packaging.py -k test_version_flag_matches_pyproject_from_any_cwd` → exit 0, Ran 1, OK
- `rg -n 'mock\.patch.*(load_roster|…)' tests` → exit 0, **exactly 8 lines** (six facade + two core, at support.py 230/234/267/271 and test_handover.py 51/279/310/318)
- Both full gates → exit 0, `Ran 476 ... OK` each
- `git diff --check` → exit 0
- Commit: `refactor(anjir): extract roster and envelope helpers`
- Independently verified: `anjir.load_roster is core_roster.load_roster`, `team_name`, `roster_path`, `RosterError`, `envelope_header` all identity-equal; `core.envelope.uuid is anjir.uuid` (so `test_foundation.py:177`'s `mock.patch.object(anjir.uuid, "uuid4")` reaches core — confirmed by the passing snapshot test); no name in `testdata/import_surface.txt` missing from the facade.

## Task 3 + Task 4 — wrappers, release, commit 2 (`ebce84f`, 10 files)
- `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv lock` → exit 0, `Updated anjir v0.12.1 -> v0.13.0`
- `git diff uv.lock` → only `-version = "0.12.1"` / `+version = "0.13.0"`
- Both full gates → exit 0, `Ran 486 ... OK` each (476+10)
- `git diff --check` → exit 0
- Commit: `feat(anjir): add roster and whoami read operations`
- `test_api.py`: 26→36 tests; verified registry ops/schemas, empty-`:memory:` rule, symlink path rule; 422 via `/v1/roster`, `/v1/envelope` 404.
- Roadmap F3 row diff is exactly checkbox `[ ]`→`[x]` and `not yet released`→`0.13.0`; Description/Dates/Branch/Commits/PR untouched.

## Places the plan was ambiguous or wrong
1. **`testdata/import_surface.txt` and plan line 20/44 (minor, no action).** The plan says the facade "re-exports every moved public name", but the moved set also includes private names (`_read_roster_file`, `_roster_or_warn`) and `AnjirError`; I imported all of them, not only the public ones, since the file lists both. No name in the file is missing from `dir(anjir)` after the move (verified). The wording "public name" is loose but harmless.
2. **Spec §4.3 `roster`/`whoami` seat object shape (minor ambiguity resolved by spec).** The plan (Task 3 step 5) lists `character`, `duties`, `profile` as nullable for `whoami.seat`, and spec §4.3 says the seat is the roster-seat object "including name, without occupant". I omitted `occupant` from `whoami.seat` and made all six fields required. The plan did not name which fields are `required` for the whoami seat object; I used the spec's object listing. Consistent, but the plan could state the whoami seat required-set explicitly.
3. **Task 4 symlink test wording (minor, plan under-specified the discriminator).** "point `ANJIR_DB` at a symlink to the served file DB" alone does not discriminate against an env-based implementation when the symlink is a sibling of the real file (both resolve to the same `roster.toml`). I placed the symlink in a subdirectory with a different `roster.toml` beside the link path, then confirmed by negative control that the test fails against a `db_path()`/env-based implementation. The plan's stated intent ("not a path spelling") is met; the literal wording would have produced a non-discriminating test.
4. **`_SEAT` schema nesting (my own first-pass error, corrected before commit).** Initial `_SEAT` dict had an unmatched `)` (SyntaxError, 36 setUp errors). This was my transcription error, not a plan defect; fixed and re-verified. Plan is silent on the exact schema literal, so no plan finding.
5. **Task 4 test placement ambiguity (minor).** The plan says add six authenticated `TestApiServer.req` tests including `test_roster_http_output_file_order_and_schema`, which needs a DB seat row. `TestApiServer` uses the `self.conn` opened by `Base` over `self.db` with `row_factory`; I wrote the roster beside `self.db` and inserted the session on `self.conn` (writable), which is what the plan's "Write TOML beside `self.db`, never real `~/.anjir`" requires. No blocker.

No blocking or major findings. The plan, applied literally, delivers the F3 spec (recorded-state-only reads, no live probe, no migration/write, envelope absent, two commits) without regressing the existing tool.

---

# Dry run of plan revision 5 (kenari/deepseek-v4-1-flash, copy ~/work/worktrees/anjir/f3-dryrun5-deepseek, commits ec1cc20 and fa72a96 there, 2026-09-28 02:24-02:44 WIB). Final report verbatim:

OK

All commands in the plan were run in `/Users/user/work/worktrees/anjir/f3-dryrun5-deepseek`. Two commits exist (`ec1cc20`, `fa72a96`); all listed commands exited 0; counts are 476 before/after commit 1 and 486 after commit 2 on both interpreters.

## Task 1 — baseline (no commit)

- `UV_CACHE_DIR=... uv run python -m unittest discover -s tests -v` → exit 0, `Ran 476 tests in 41.660s`, `OK` (Python 3.12.14).
- `python3 -m unittest discover -s tests -v` → exit 0, `Ran 476 tests in 42.547s`, `OK` (Python 3.14.7).
- `git status --short` → only the pre-existing untracked F3 docs (`docs/decisions.md`, `docs/intent/`, `docs/plans/2026-09-28-anjir-f3.md`, `docs/reviews/`, `docs/specs/2026-09-27-anjir-f3-design.md`).

## Task 2 — pure move (commit 1)

- `test_roster.py` → exit 0, `Ran 46 tests`, OK.
- `test_envelope.py` → exit 0, `Ran 5 tests`, OK.
- `test_protocol.py` → exit 0, `Ran 27 tests`, OK (was 32; exactly as planned).
- `test_send.py` → exit 0, `Ran 38 tests`, OK.
- `test_foundation.py -k test_import_surface_is_kept` → exit 0, `Ran 1 test`, OK.
- `rg -n 'mock\.patch.*(load_roster|...)' tests` → 8 lines (`support.py:230,233,266,269`, `test_handover.py:51,279,310,318`): six facade + two core.
- `test_packaging.py -k test_version_flag_matches_pyproject_from_any_cwd` → exit 0, OK.
- `uv run python ...` → exit 0, `Ran 476 tests`, OK; `python3 ...` → exit 0, `Ran 476 tests`, OK.
- `git diff --check` → exit 0.
- Commit 1 = `refactor(anjir): extract roster and envelope helpers`, 8 files.

## Task 3/4 — wrappers and release (commit 2)

- `test_api.py` after adding ten tests → exit 0, `Ran 36 tests` (26 + 10), OK.
- `UV_CACHE_DIR=... uv lock` → exit 0, `Updated anjir v0.12.1 -> v0.13.0`.
- `git diff uv.lock` → only `version = "0.12.1"` → `"0.13.0"`.
- `uv run python ...` → exit 0, `Ran 486 tests in 44.898s`, OK; `python3 ...` → exit 0, `Ran 486 tests in 45.116s`, OK.
- `git diff --check` → exit 0.
- Commit 2 = `feat(anjir): add roster and whoami read operations`, 10 files.
- Final `git status --short` → pre-existing untracked F3 docs only; `git rev-list --count 9a27a28..HEAD` = 2.

## Ambiguities / wrong or under-specified places

1. **`TestApiRegistry.test_f3_schema_lists_two_reads_and_no_envelope` is misnamed and mis-described.** The plan lists it under "six authenticated `TestApiServer.req` tests", but the name and its assertion content (schema listing) belong to an in-process registry test. It is workable as an HTTP-class test, but the name claims "two reads" while the assertion I could write only checks that `roster`/`whoami` are present as reads and `envelope` absent — the registry also contains `health`, so there are three reads, not two. The plan's wording is internally inconsistent. (I placed it in `TestApiServer` to follow the explicit "six authenticated tests" instruction.)

2. **`whoami` non-session null-field test does not actually prove "does not read roster".** The plan says `test_whoami_http_non_session_has_null_fields` proves it "does not read roster". Over HTTP the identity is always `agent_http` (non-session), so the operation returns nulls before any roster read regardless; writing an invalid `roster.toml` first is strong evidence, but the operation's early return is the actual mechanism. Not wrong, just weaker than stated.

3. **`_seat_record` in `core/roster.py` (my naming) is not specified by the plan.** The plan enumerates the module's public content but the exact helper decomposition for `roster_data`/`whoami_data` is left to the implementer. I implemented `roster_data`/`whoami_data` per the stated behavior; no plan text dictated helper names, so this is an unspecified detail rather than a conflict.

4. **"derive only sibling `roster.toml`" + "derive its roster path from its connection's `PRAGMA database_list`"** — the plan does not say whether to `abspath()` the resolved filename before taking its dirname. `PRAGMA database_list` already returns an absolute resolved path for a normal/symlinked connection (verified: symlink → real target path), so the symlink test passes either way. This is an unstated assumption, not a failure.

5. **Roadmap row edit** — the plan says "checking its checkbox and changing Release to `0.13.0`; leave start, done, branch, commits, and PR fields untouched." The row's Release cell is the free-text `PR: — · not yet released`; I changed only the trailing version token to `0.13.0` (`PR: — · 0.13.0`), preserving `PR: —`. The plan does not specify how to represent the unchanged `PR:` field, so this is a judgment call.

No blocking feasibility, scope, invariant, regression, or test-validity problem was found: the pure move preserves byte-for-byte envelope output and roster semantics, the facade keeps every name in `testdata/import_surface.txt`, the patch-target inventory is exactly eight, no core module imports `anjir`, and no live probe/write/migration was added.
