# F6 plan dry run: plan-review seat, dry-run capacity (kenari/deepseek-v4-1-flash via opencode), plan revision 1

Run 2026-09-28 15:10-17:4x WIB in detached worktree f6-dry from master ceb4b44 (dry commits 278a0ae, 2edc50d, 2b5ffcd; not pushed). Final report verbatim (full log kept by the pm):

## Report

`OK`

Dry run of `docs/plans/2026-09-28-anjir-f6.md` applied literally in a disposable detached copy of master. Working directory left clean; all three commits made.

### Task 1 — baseline (no commit)
- `git status --short`: `M docs/decisions.md` + untracked `docs/intent/f6.md`, `docs/specs/…f6-design.md`, `docs/plans/…f6.md`, `docs/reviews/f6-ba-spec.md` (expected).
- `python3 --version` → 3.14.7; `python3.12 --version` → 3.12.14. HEAD `ceb4b44`.
- Baseline full gates: python3 → `Ran 492 tests … OK`, exit 0; python3.12 → `Ran 492 tests … OK`, exit 0. **492 both**, matches the plan.
- Patch inventory command run; output matched the sites the plan names.
- `git diff --check` exit 0. **Accepted.**

### Task 2 — commit 1 `278a0ae` `refactor(anjir): extract session ledger rules`
- Created `anjirlib/core/sessions.py` (10 names), moved `adopt`/`gate` to `protocol.py`, deleted facade definitions, added re-exports; updated `protocol` docstring/imports; retargeted gate seams to `sessions.project_id`; dual-patched the three `test_outbox.py` codex_stop seams; amended `TestSessionStart.test_rule_a_seat_key_on_clear` and the two `test_protocol.py` structural cases; created `tests/test_sessions.py` (4 methods).
- Focused (9 modules): python3 **Ran 319 … OK**; python3.12 **Ran 319 … OK**.
- Foundation focused: import-surface and entry-from-another-cwd/symlink → **Ran 1 … OK** on both.
- Full: python3 **Ran 496 … OK**; python3.12 **Ran 496 … OK** (expected 496). `git diff --check` exit 0.
- Committed 9 files with the listed message. Mutation spot-checks (`import anjir` in sessions; `import anjirlib.core.roster` in protocol; `mock.patch("anjir.adopt")`) each failed the structural tests; all reverted and tree verified clean.

### Task 3 — commit 2 `2edc50d` `feat(anjir): add session operations`
- Created `anjirlib/api/ops_sessions.py` (`sessions` read/`any`, `register` write/`paired`), imported in `http.py` and `TestApiRegistry.setUp`; added 6 `test_api.py` methods.
- Focused (8 modules): python3 **Ran 309 … OK**; python3.12 **Ran 309 … OK**.
- Full: python3 **Ran 502 … OK**; python3.12 **Ran 502 … OK** (expected 502). `git diff --check` exit 0.
- Committed 3 files with the listed message.

### Task 4 — commit 3 `2b5ffcd` `docs(anjir): record F6 sessions release 0.14.0` (push/PR/tag skipped)
- Roadmap F6 row completed (`f6`, range `ceb4b44..2edc50d`, 0.14.0); CHANGELOG 0.14.0 Added/Changed; pyproject 0.14.0; `uv lock` changed `uv.lock` only in the project version (`0.13.2 → 0.14.0`), `uv lock --check` exit 0; added `docs/reviews/f6-retro.md`.
- `test_packaging.py`: **Ran 25 … OK** on both. Full: python3 **Ran 502 … OK**; python3.12 **Ran 502 … OK**. `git diff --check` exit 0.
- Final committed tree re-run: python3 **Ran 502 … OK** (exit 0), python3.12 **Ran 502 … OK** (exit 0).

### Deviations
1. **`NOTICE_SENDER` kept in the facade.** The plan's move list omits it, but §29/§34/§36 retain it as facade/F8-owned and `waive`/`flush_notices` still use it, so `NOTICE_SENDER = "anjir"` remains defined in `anjir.py`; `sessions._RESERVED` equals it (facade AST test asserts this). Smallest reasonable interpretation.
2. **One extra dual patch.** `tests/test_roster.py::TestRosterStatus.test_invalid_roster_shows_one_warning_and_plain_names` reaches both facade `status_text` and core `gate`, so it patches both `anjir.project_id` and `sessions.project_id` (spec §3 dual-patch allowance), beyond the three outbox sites the plan names.
3. **`tests/test_cli.py`, `test_db.py`, `test_handover.py` required no edits** (facade-identity calls / facade-callable patches only); they were staged unchanged because the plan's `git add` lists them.
4. **Release staging.** The plan stages review files absent from this copy (`f6-plan-review-opus.md`, `f6-plan-dryrun-deepseek.md`, `f6-code-review.md`, `f6-qa.md`). Only the F6 records present were staged; no F4/F5-only records.

No blocking issues found in the plan; every step executed and every stated count (492 → 496 → 502) reproduced on both interpreters.


---

# Dry run of plan revision 2 (kenari/deepseek-v4-1-flash via opencode), 2026-09-28 17:56-18:4x WIB, worktree f6-dry2 (dry commits 2b5df08, a1894c9, 7dcda04; not pushed). Final report verbatim:

# Task 1 — baseline (no commit)
- `git status --short`: allowlisted PM material only (`M docs/decisions.md`, `M docs/roadmap.md`, untracked F6 docs). HEAD `ceb4b44`.
- `python3 --version` → 3.14.7; `python3.12 --version` → 3.12.14.
- Full gates: python3 → **Ran 492, OK, exit 0**; python3.12 → **Ran 492, OK, exit 0**. Matches the plan.
- Patch inventory command run; sites match the plan's classification. `git diff --check` exit 0. TCP tests ran on the host (no sandbox skip).

## Task 2 — commit 1 `2b5df08` `refactor(anjir): extract session ledger rules`
- Commands: focused 9-module gate (python3, python3.12), 4 foundation focused gates, full suite (both), `git diff --check`, `git add` (9 files), `git commit`.
- Focused: python3 **Ran 319, OK**; python3.12 **Ran 319, OK**. Foundation import-surface and entry/symlink: **Ran 1, OK** both.
- Full: python3 **Ran 496, OK**; python3.12 **Ran 496, OK**. `git diff --check` exit 0. Committed 9 files (exact plan list; `test_db.py`/`test_cli.py`/`test_handover.py` needed no edits and were not staged).
- All 11 step-(a) mutations verified to fail, each reverted: restore `def get_session`; wrap `gate`; notice-literal drift; `import anjir` in sessions; gate retarget to `anjir.project_id`; re-add `anjir.project_id` in outbox; remove roster `sessions.project_id`; remove each required protocol import; `import anjirlib.core.roster` in protocol; `mock.patch("anjir.adopt")`; remove each of the 5 facade `adapters=ADAPTERS` keywords.

## Task 3 — commit 2 `a1894c9` `feat(anjir): add session operations`
- Commands: focused 8-module gate (both), full suite (both), `git diff --check`, `git add` (3 files), `git commit`.
- Focused: python3 **Ran 309, OK**; python3.12 **Ran 309, OK**. Full: python3 **Ran 502, OK**; python3.12 **Ran 502, OK**. Committed 3 files.
- All 9 step-(b) mutations verified to fail, each reverted (ORDER BY removal, socket inclusion, field omission, liveness probe, `_send_profile`, validate-after-register, permit Codex, HTTP-refusal-after-`registry.call`, plus `_deliver_seat_handoff`).

## Task 4 — commit 3 `7dcda04` `docs(anjir): record F6 sessions release 0.14.0` (push/PR/tag skipped)
- Roadmap F6 row completed (`f6`, `ceb4b44..a1894c9`, 0.14.0); F7/FA carry-over notes; F8 wording retained; Seat/Occupancy row preserved; dated history line appended. CHANGELOG 0.14.0 Added/Changed. pyproject 0.14.0. `uv lock` exit 0, `uv.lock` changed only `0.13.2 → 0.14.0`; `uv lock --check` exit 0. Retro added.
- `test_packaging.py`: **Ran 25, OK** both. Full: python3 **Ran 502, OK**; python3.12 **Ran 502, OK**. Final committed-tree rerun: **502/502**. `git diff --check` exit 0.

## Deviations
1. Roster dual patch applied (`tests/test_roster.py::TestRosterStatus.test_invalid_roster_shows_one_warning_and_plain_names` patches both `anjir.project_id` and `sessions.project_id`).
2. `test_db.py`, `test_cli.py`, `test_handover.py` required no edits; not staged.
3. Release staging: this copy lacks PM-produced `f6-code-review.md` and `f6-qa.md`; only existing F6 records staged; no F4/F5-only records.
4. Two pass-through mutation gaps in the plan's test design were closed inside the executed tests (see findings 2–3).

## Findings (all minor; no blocking issue)
1. **minor — wrong rationale for the roster dual seam.** Plan:37 and Task 2 item 1 claim `status_text` "invokes core `gate`". Evidence: `status_text` (`anjir.py:2240`) never calls `gate`; the test calls `anjir.gate` directly (`tests/test_roster.py:247`). The dual patch is still valid, only the stated reason is false. Fix: correct the wording (or describe the two patches as two separately reached calls in one test).
2. **minor — the `gate` pass-through mutation is not caught as first described.** Evidence: dry-run mutation removing CLI `gate`'s `adapters=ADAPTERS` initially passed because gate ran as the blocked requester and never reached `sessions._session_dead`. Fix: require the gate arm to exercise the orphan branch (different session/project), as the committed test does.
3. **minor — the "call `_send_profile`" mutation does not bite via the event-kind assertion alone.** With no roster seat `_send_profile` emits no event. Fix: require a not-called spy on the CLI-only side effects, as the committed test does.

All stated counts reproduced (492 → 496 → 502 on both interpreters); every required mutation control bites; observable CLI/hook results and the import surface are unchanged; dirty paths stayed inside the allowlist.
