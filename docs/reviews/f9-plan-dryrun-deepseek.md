# F9 plan dry run: plan-review seat, dry-run capacity (kenari/deepseek-v4-1-flash via opencode), plan revision 1

Run 2026-09-30 00:00-00:32 WIB in throwaway clone `dry-f9-1` at master d886820 (dry commit 5a4f79e; not pushed). Final report verbatim:

OK

Literal dry run of F9 plan rev 1 completed in the throwaway clone. Commit A was executed and committed durably; Commit B (docs/release) was executed only far enough to prove each step runs, then reverted.

## Baseline (HEAD `d886820`, detached)

| Command | Result |
| --- | --- |
| `git rev-parse HEAD` | `d886820e6acdab26000190532437dc2eb3e21870` |
| `git merge-base --is-ancestor d886820 HEAD` | exit 0 |
| `python3 -c "...version..."` | `0.17.0` |
| `rg -n '^version = "0\.17\.0"$' pyproject.toml uv.lock` | `pyproject.toml:3`, `uv.lock:7` |
| `python3 --version` / `python3.12 --version` | 3.14.7 / 3.12.14 |
| `python3 -m unittest discover -s tests -t tests` | `Ran 542 tests ... OK` |
| `python3.12 -m unittest discover -s tests -t tests` | `Ran 542 tests ... OK` |

No product file was dirty before A (only the four PM-owned untracked docs plus the `docs/decisions.md` decision row). Anchor, version and count all match the plan.

## Commit A — per-step result: **done**

1. **Create `anjirlib/core/outbox.py`** — done. Moved the exact inventory from `anjir.py:342-546,659-676` at `d886820` (verified the cited line ranges against `git show d886820:anjir.py`): `OUTBOX_TTL`, `REPORT_VERSION`, `UUID_RE`, `outbox_write`, `_result`, `write_delivery_report`, `_drain_outbox`, `_has_own_outbox`, `_group_replies`, `codex_stop`, `_thread_may_use`. `.tmp`/`os.replace`, ordering, SQL, broad-error boundaries and return behaviour preserved.
2. **Imports / module-attribute resolution** — done. `outbox.py` imports stdlib (`glob,json,os,re,time,uuid`) plus `adapters as adapters_module`, `db`, `sessions`, `envelope`, `protocol`, `send`, `notices`, `handoffs`, `handover`, `errors`; every collaborator call goes through the module attribute. Default kept literally `adapters = adapters or adapters_module.ADAPTERS` (falsy-map behaviour preserved).
3. **`anjir.py` aliases and routes** — done. `import anjirlib.core.outbox as outbox`, direct-name identity aliases for all 11, all original definitions deleted, `wrap_main`/`outbox-write` call `outbox.outbox_write`, `codex-stop` calls `outbox.codex_stop(conn, payload, adapters=ADAPTERS)`. `UNDELIVERED_EVENTS`, `_max_hops_error`, `wrap_main`, `main` remain in the facade.
4. **Retarget existing tests** — done, count unchanged. `test_outbox.py` imports `core_outbox` and retargets every moved-SUT call; `TestWrapCodex` moved whole (`test_handoffs.py:124-249`) with only its outbox calls retargeted; `test_send/test_verdicts/test_notices/test_handover` retargeted direct `codex_stop`/`outbox_write` calls; `test_notices.py` exemption at 611-613 removed, patch retargeted to `core_notices.open_messages`, stale text at 629/713-715 updated; F10 route test renamed `test_f10_facade_and_f9_core_routes`, both allowlists emptied, drain/thread inspections moved to `core_outbox`; `test_sessions.py` F6 key renamed and `outbox`/`core_outbox` added to rules 5/5b; README line 169 replaced.
5. **Four structural methods** — done. All four added to a new `TestOutboxStructural(Base)`, no others.

**Focused gates** (both interpreters): 346 tests OK (baseline focused 342 + 4).
**Discovery after A:** `Ran 546 tests ... OK` on python3 and python3.12. `git diff --check` exit 0. Counts: **542 → 546 → 546** as the plan states.

## Commit B — per-step result: **done with caveat (not committed, reverted)**

| Step | Result |
| --- | --- |
| Set `0.17.1` in `pyproject.toml` | done |
| `uv lock` (never hand-edit) | exit 0, `Updated anjir v0.17.0 -> v0.17.1` |
| `uv lock --check` | exit 0 |
| CHANGELOG top entry / roadmap F9 row / release file list | all inputs exist as dirty/untracked files; drafted a 0.17.1 entry to satisfy the packaging control |
| packaging gate both interpreters (`-p test_packaging.py`) | 25 tests OK on python3 and python3.12 |
| full discovery both interpreters on bumped tree | `Ran 546 tests ... OK` ×2 |
| `git diff --check` / `git status --short` | exit 0 / only B's files |
| revert edits, do not commit | reverted (`pyproject.toml`, `uv.lock`, `CHANGELOG.md` back to 0.17.0) |

Caveat: `test_packaging.TestVersion.test_changelog_top_entry_is_the_version` fails with only the version bump; it passes once the CHANGELOG top entry is `0.17.1`. The plan's Commit B lists CHANGELOG in the same commit, so the sequence is executable, but the plan does not state that the version bump and CHANGELOG must land together for the packaging gate to pass (see finding 3).

## Mutations (all applied, run as the named method, observed failing, reverted, followed by a passing named-method run)

| # | Mutation | Bit first try? |
| --- | --- | --- |
| 1 | identity: restore facade `OUTBOX_TTL = 1800` | yes (`FAILED (failures=1)`) |
| 2 | identity: restore facade `def codex_stop` | yes (`failures=2`) |
| 3 | imports: `import anjir` in core | yes |
| 4 | imports: facade-bindable `open_messages` direct import | yes |
| 5 | imports: capture `notices.open_messages` into a local/default | **no — missed initially; bites after strengthening** (finding 4) |
| 6 | imports: remove the CLI `adapters=` keyword | yes |
| 7 | integration: reverse expiry order | **no — missed initially; bites after strengthening** (finding 5) |
| 8 | integration: omit `outbox_failed` | yes |
| 9 | integration: bypass `notices.open_messages` | yes |
| 10 | integration: bypass `handover._handover_checks_safely` | yes |
| 11 | integration: module seam captured at import (facade-bound call) | yes |
| 12 | imports: same facade-bound capture | yes |
| 13 | scanner: invert a control expectation | yes |

No mutation failed to bite after the test was strengthened to the plan's intent.

## Findings

1. **major — plan (Commit A step 5, `test_f9_import_direction_and_facade_routes`) omits the cross-slice scanner interaction.** Evidence: the F11 whole-suite scanner `tests/test_handover.py::_f11_scan_patches` classifies any patch of `_handover_checks_safely` on a receiver outside `("anjirlib.core.handover","core_handover","handover")` as `wrong_core`. The plan requires the F9 integration test to "Patch only `core_outbox.notices` and `core_outbox.handover` module seams", so `mock.patch.object(core_outbox.handover, "_handover_checks_safely", ...)` makes `test_f11_loop_and_cli_stub_patch_scan` fail with `{'test_f9_drain_stop_integration': {'_handover_checks_safely'}}`. Required change: the plan must name the F11 scanner edit (`F11_CORE_RECEIVERS` gains the `core_outbox.handover`/`outbox.handover` aliases) as part of A, and list `tests/test_handover.py`'s scanner edit explicitly (the plan only says "retarget only moved stop/drain invocations").

2. **major — plan step 4 for `tests/test_handover.py` understates the required edit.** It says "retarget only moved stop/drain invocations to `core_outbox`; retain existing `handoffs` and `handover` module seams". That is not sufficient: the F11 receiver set must also change (finding 1). Evidence: running the focused suite after only the literal retarget gives `FAILED (failures=1)` in `test_f11_loop_and_cli_stub_patch_scan`. Required change: state the `F11_CORE_RECEIVERS` edit.

3. **minor — Commit B does not say version bump and CHANGELOG are one atomic gate step.** Evidence: with only `pyproject.toml`+`uv.lock` bumped, `test_packaging.TestVersion.test_changelog_top_entry_is_the_version` fails (`Ran 25 tests ... FAILED (failures=1)`) on both interpreters; it passes after the CHANGELOG `## [0.17.1]` entry. Required change: state that the packaging gate is run only after the CHANGELOG top entry is set (or order the steps CHANGELOG-then-bump).

4. **minor — plan step 5 mutation "capture `notices.open_messages` into a local/default" does not fail the named method as the plan asserts, until the assertion is strengthened.** Evidence: first mutation harness run recorded `MUTATION MISS | imports: capture notices.open_messages into a default | rc=0 | OK`. The plan's stated assertion (module-attribute reads) is satisfied by a def-time default that still contains `notices.open_messages`. Required change: the plan should require the assertion to prove the attribute is *called through the module* (contract over call attributes plus no core-alias attribute captured into a default); the dry run added both.

5. **minor — plan step 5 mutation "reverse expiry order" does not fail the named method until the assertion is strengthened.** Evidence: first run `MUTATION MISS | integration: reverse expiry order | rc=0 | OK`; the plan's stated integration proof checks that the stale file is removed and `outbox_expired` recorded, but not their order. Required change: the plan should require the order to be observed (the dry run spies `core_outbox.db.event` and asserts the file no longer exists when `outbox_expired` is emitted).

6. **minor — plan "Baseline, anchor, and gates" names `python3.12` for the gate alongside `python3`, but does not flag the runtime cost.** Discovery on this host takes ~61–64 s per interpreter; a full literal run (baseline + after A + Commit B, ×2 interpreters, plus focused) exceeds a 120 s foreground timeout. Not a plan defect, just an operational note the PM should expect; the dry run used a 300 s timeout.

No blocking finding: the plan is executable as written for Commit A (with findings 1–2 resolved by an edit to the plan's own file list/step text, which the dry run applied to reach green), and Commit B's mechanics are executable and were reverted.

## Dry commit SHAs

- Baseline (unchanged): `d886820e6acdab26000190532437dc2eb3e21870`
- **Commit A** `refactor(anjir): extract outbox transport`: `5a4f79e136367c799594c39ccaa9458390d10b1c`
- Commit B: not committed (dry commits only; version/lock/CHANGELOG edits reverted after proving executable)

Scratch evidence is under `.dryrun/` inside the clone (`baseline-python3.log`, `baseline-python312.log`, `mutations.sh`, `mutations.log`). Working tree after the run: `M docs/decisions.md` (PM-owned, pre-existing) plus the untracked PM docs and `.dryrun/`; no other repository or worktree was touched.
