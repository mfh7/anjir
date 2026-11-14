# quota-lib fix 5 (executor) — CR-5 finding 15 closure (2026-10-19)

Head `f91fc09` (delta `0f325fe..f91fc09`). Production code: **no change** (Sol: "No additional
production fix is requested on the evidence measured in this round"). This commit delivers the
deferred item only: the required post-fix mutmut gate with the decided six-file coverage and the
full current survivor reconciliation.

## What was run

- Engine: mutmut 3.8.0 (venv `.devrun/quota/mutmut-env`), worktree detached at `252c8a1`.
- Selection: **six files** as decided (`test_quota_lib test_capacity_machine test_capacity
  test_quota test_atria_usage test_capacity_human`) — committed config:
  `mutation/mutmut-6file-setup.cfg`; harness needs `also_copy` for `capacity.sh`, `quota`,
  `atria-usage.py`, and a tests `conftest.py` that copies the committed golden numbers file into
  the mutants tree (`mutmut-6file-tests-conftest.py`).
- Baseline six-file: **322 passed** (matches Sol's measured baseline).

## Result — 1914 mutants

| status | count |
|---|---|
| killed | **1390** |
| survived | 114 |
| suspicious | 2 (both proven killed by manual apply: `claude_rows_22` → 10 failures, `codex_usage_data_28` → 3 failures) |
| no tests | 408 (legacy/TUI helpers, no coverage claim) |

Durable artifacts (committed): `mutmut-results-6file-current-all.txt`,
`mutmut-results-6file-current-non-killed.txt`, `mutmut-6file-run.log`,
`mutmut-6file-setup.cfg`, `mutmut-6file-tests-conftest.py`, and the reconciliation document
`cr5-mutation-gate.md`.

## Reconciliation (all 116 non-killed IDs mapped — `cr5-mutation-gate.md`)

- **CORRECTED after CR-6: 81 carry-over** survivors in ten functions byte-identical to
  `3473f28:scripts/quota` (epoch, iso, win, finite, titled, codex_rows, parse_codex, mtime,
  codex_tokens, fetch_codex_rollout). The initial claim of "97 carry-over in 20 identical
  functions" was wrong: sixteen survivors in ten new/changed functions
  (`checked_epoch`, `claude_oauth_token`, `reason_token`, the three `_lines` renderers,
  `default_fetchers`, `jq_round`, `human_lines`, `codex_rollout_raw`) were misfiled as
  carry-over. Their actual dispositions (14 structural equivalences plus the two decided
  `checked_epoch` timezone-boundary ones) are now listed per ID in
  `cr5-mutation-gate.md` §2b, including the missing `default_fetchers` 10 disposition
  (sentinel overwritten before observation). (The 31 structural + 2 boundary split applies
  to the whole 33 new/changed survivors: these 16 plus the 17 machine ones below.)
- **17 machine survivors**, all structural equivalences (part of the 33 new/changed total): HTTP header-case (6 — RFC 7230 +
  `add_header` capitalize), unused `required_measurement` default name (2), unobservable
  `RuntimeError` message text swallowed by the same skip-file handler (rollout 39–41, 97–99),
  falsy sentinel (15), final-iteration `continue`→`break` (50), `or True` collapsing to
  `checked_epoch(None)` (81).
- **rollout 102**: killed in the current run (was stale "blocking/uncovered" in the fix-3
  table). **`codex_usage_data` 28**: killed (manual apply evidence). **Kenari 29**: killed
  (round-4 verification).
- Old status files relabeled **historical**
  (`mutmut-results-2file-earlier-historical.txt`; `mutmut-fix-3-results-*` = one-file
  selection). Cross-references must read them as history, not current gates.
- **M6-class**: no survivors under the six-file selection — the engine now runs the tests that
  expose the boolean-Claude acceptance property (Sol's manual M6 = killed, 2 failures,
  reconfirmed by this engine run).

## Gates (executor, this machine)

| check | result |
|---|---|
| six-file baseline | 322 passed |
| `HOME` empty, 4 core files | **310 tests, OK** |
| `scripts/quota --self-test` | ok |

## Handoff

Round 6 review by Sol. Production delta since round 5: none (docs/evidence only).
