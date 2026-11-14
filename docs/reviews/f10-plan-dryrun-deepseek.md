# F10 plan dry run: plan-review seat, dry-run capacity (kenari/deepseek-v4-1-flash via opencode), plan revision 1

Run 2026-09-29 11:45-12:28 WIB in throwaway clone `dry-copy-1` at master 5845795 (dry commits b4c32a3, 8c61402; not pushed). Verdict OK. Final report verbatim:

## Verdict

`OK`

(No step was `blocked:`; every step was completed or, where the plan was wrong, the smallest literal attempt succeeded while preserving the required gates.)

## Per-step result

### Commit A — pure extraction (commit `b4c32a3`)

| Plan step | Result |
|---|---|
| 1. Create `handoffs.py`; move exact name inventory "from `anjir.py:324-658,914-1044,1055-1099,1310-1493`" | **ambiguous** — the line ranges are wrong (see findings). The **name inventory** is exact and authoritative, so I moved precisely those 49 names. **done** |
| 2. Imports = stdlib + core aliases + `AnjirError`; translate deps; `_deliver_seat_handoff` late-reads `adapters_module.ADAPTERS` | **done** (imports: `contextlib,json,os,re,signal,sqlite3,subprocess,sys,time,uuid`,`datetime`; `AnjirError`,`adapters_module`,`db`,`roster`,`sessions`) |
| 3. F10 callback seam (`_handover_checks_callback`,`_bind_handover_checks`,`_handover_checks_safely`); retain facade `_handover_checks_safely`; bind at `anjir.py:2011-2017` | **ambiguous**: `2011-2017` is the F8 `notices` seams block, not an F10 site. Smallest literal attempt: added `handoffs._bind_handover_checks(_handover_checks_safely)` immediately after the F8 binds in that block. **done** |
| 4. Hook-safe import block: `import anjirlib.core.handoffs as handoffs` + direct `from ... import (...)` re-exports | **done** |
| 5. Facade routes (`wrap_main` via module attrs, SessionStart dispatch, register/name `adapters=ADAPTERS`, F9 `_drain_outbox` aliases) | **done** |
| 6. Retarget seams in `test_handoffs.py`, `test_sessions.py`, `test_api.py`, `test_handover.py`, `support.py` | **done**. `support.py` needed no edit (`core_roster.load_roster` already reaches moved `_seat_of`). |
| 7. Add four structural methods | **done** (in new non-`Base` class `TestHandoffsStructural`) |
| Focused commands (both interpreters) + full gates | **done** — all pass |
| Commit A count | **517/517** both interpreters, exit 0 — matches plan |

### Commit B — AD3 operations (commit `8c61402`)

| Plan step | Result |
|---|---|
| 1. `ops_handoffs.py`; register `handoffs_list` READ, `wrap` WRITE, `claim` WRITE; import in `http.py:8`; list via POST; don't move the write-403 guard | **done** |
| 2. `handoffs_list` closed input, defaults, result shape/order/exclusions | **done** |
| 3. Shared write identity; `wrap`/`claim` exact results; shared `claim_data` | **done** (`claim_data` + shared `_claim_view` added; `claim_text` text unchanged) |
| 4. Add six methods | **done** |
| Focused controls + full gates | **done** — all pass |
| Commit B count | **523/523** both interpreters, exit 0 — matches plan |

### Commit C — release/docs (skipped)

Not executed. Literal executability check of its steps:

- `uv lock`, `git diff -- uv.lock`, `uv lock --check` — all runnable; `uv lock --check` currently exits 0.
- `python3 -m unittest discover ... -p test_packaging.py -v` — runnable; 25 tests, OK.
- pyproject/uv.lock are both at `0.15.1`; a 0.16.0 bump is trivially executable.
- Step 3 (PR-#10 rebase) is **stale**: base `5845795` already includes PR #10, so the branch is undecidable/moot — recorded as a finding, not blocking.
- The staging command's glob loop is guarded by `[ -e ... ]`, so missing `f10-retro.md`/`f10-qa.md`/`f10-code-review.md` don't break it.

## Test counts

| Gate | python3 | python3.12 | Plan | Match |
|---|---|---|---|---|
| Baseline | 513 OK | 513 OK | 513 | yes |
| Commit A | **517 OK** | **517 OK** | 517 | yes |
| Commit B | **523 OK** | **523 OK** | 523 | yes |

Both discovery commands were run under `env -i HOME PATH UV_CACHE_DIR` and exited 0; `git diff --check` exit 0 after each commit; working tree clean except the prepared F10/F11 docs.

## Mutation checks

**Commit A** (all observed failing, then reverted):
- 1a restore `def claim_text` → **bit**; 1b assign facade `AUTO_KEY` → **bit**
- 2a `import anjir` in handoffs → **bit**; 2b bypass wrapper (no RuntimeError) → **bit**; 2c capture callback at definition → **bit**
- 3a tuple/list facade assignment (target side) → **bit**; 3b stale dynamic callback string → **bit**; 3c reached facade patch `anjir._seat_of` → **bit**
- 4a drop explicit adapter at facade register route → **bit**; 4b remove wrapper call from `session_start_main` → **bit**; 4c extra drain facade duplicate (`claim_text`) → **bit**

(Note: my first mutation-4 cuts 4a/4b did **not** bite; I strengthened test 4 to drive the real facade `register` route and real `session_start_main` route, after which they bit. The naive "tuple/list on the value side" form of 3a also did not bite until I used the target-side form.)

**Commit B** (all observed failing, then reverted):
- B1 list POST→GET → **bit**; B2 expose forbidden `body` field → **bit**; B3 permit unregistered/Codex write → **bit**; B4 omit validation → **bit**; B5 raw/truncated claim → **bit**; B6 HTTP guard below `registry.call` → **bit**

## Findings (plan defects; not fixed in the plan)

1. **`blocking`-class wording error, non-fatal:** Commit A step 1's line ranges (`324-658,914-1044,1055-1099,1310-1493`) are wrong. They **include** names the plan says must stay facade (`wrap_main`, `_caller_ident`, `_connect_any`, all F11 `handover_*` names) and **omit** large inventory swaths (`HANDOFF_TITLE_MAX…DELIM_CLOSE` at 904-913, `_seat_of` 1102, `CODEX_INJECTED_PREFIXES`/`tokens`/`_rows`/`_cc_chain`/`cc_messages`/`codex_messages`/`START_TOKENS`/`START_CHARS`/`_inside`/`_tail`/`_fit`/`TMUX_BIN`/`_tmux_pane`/`pane_key`/`lineage_swap`/`pred_tail` at 1129-1307). Only the explicit name inventory is complete and mutually exclusive. I resolved by following the name list.
2. **Ambiguous anchor:** "bind at `anjir.py:2011-2017`" points at the F8 `notices` bind block; there is no `handoffs`-specific line there. Resolved by inserting the F10 bind adjacent to the F8 binds.
3. **Under-specified test-4 route:** the plan's test 4 ("raising/recording maps prove register/name's explicit adapter route, SessionStart callback wrapper") cannot be satisfied by direct calls; it needs to drive the facade `register` route and `session_start_main`. Doing so makes the new test patch `anjir.ADAPTERS`, which the F6 scanner in `test_sessions.py` rejects — requiring an **extra** `FACADE_ADAPTER_TESTS` entry that the plan's step 6 does not mention ("add only handoffs/core_handoffs aliases"). Added as the smallest literal attempt.
4. **Stale Commit-C step 3:** base is already post-PR-#10 (`5845795`), so the "If PR #10 merges first, rebase" branch is moot. Also C's expected 523/523 cannot be independently re-verified here because C is skipped.
5. **`tests/support.py` listed as an allowed Commit-A file but required no change** — fine, but the plan implies an edit that isn't needed (retarget is already achieved by `core_roster.load_roster`).

## Artifacts

- Commit A `b4c32a3` `refactor(anjir): extract handoff rules`
- Commit B `8c61402` `feat(anjir): add handoff operations`
- New: `anjirlib/core/handoffs.py`, `anjirlib/api/ops_handoffs.py`
- Untouched prepared docs remain dirty (`docs/decisions.md`, `docs/roadmap.md`, `docs/intent/f10.md`, `docs/plans/…`, `docs/reviews/f10-ba-spec.md`, both specs, `docs/specs/…`)
