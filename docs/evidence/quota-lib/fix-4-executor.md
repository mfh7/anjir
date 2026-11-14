# quota-lib fix 4 (executor) — CR-4 findings 14–16 (2026-10-19)

Head `86fd285` (delta `54bd7e8..86fd285`), author = executor session. Base: PM handback
`fix-3-gate.md` (round 4 verdict `blocking`).

## Findings 14 & 16 — code fixes (commit `86fd285`)

- **16 (window identity):** `codex_rollout_machine` now uses the legacy
  `window_data.get("window_minutes") or minutes`: an explicit null/zero duration still takes
  the canonical primary/secondary default (spec §5). Red-watch: the new both-window test
  fails 8/8 wiring subtests on fix-3.
- **14 (present-vs-absent primary):** the selector keeps a record whose `rate_limits.primary`
  is PRESENT (any value) instead of truthiness-filtering; validation then rejects the file
  with its QuotaError (`rollout window is not an object` / `rollout used_percent is missing`),
  older files stay eligible, and with no fallback left the parse failure propagates
  (`reason=parse`). An absent primary remains a skippable non-record.
- **14 (error provenance):** `default_fetchers.chatgpt` keeps the more specific failure: a
  rollout `QuotaError` wins over the API error; a generic no-rollout error defers to the API
  error, so an API parse failure followed by an empty rollout dir still reports
  `reason=parse`.
- Human/TUI parsers untouched; `git diff 54bd7e8 -- scripts/quota tests/test_capacity.py`
  clean.

## Finding 15 — dispositions (commit `86fd285` tests + `9a55a6f`-lineage docs)

Eight non-equivalent survivors killed with contract-relevant assertions (verified by
apply+pytest in the fix-3 worktree, byte-equal restore):

| mutant | killed by |
|---|---|
| rollout 32 (corrupt line `continue`→`break`) | `test_corrupt_rate_limits_line_then_valid_line_still_yields_primary` |
| rollout 33 (`and`→`or` on candidate) | `test_primary_record_not_replaced_by_later_secondary_only_record` |
| rollout 46/47 (secondary key dropped) | `test_secondary_window_is_reported_alongside_primary` |
| rollout 45/48 (default minutes 301/10081) | `test_rollout_null_or_zero_duration_keeps_canonical_window` (with the 16 fix) |
| rollout 60 (default None removed) | same canonical-window test (4 failures) |

Remaining rollout survivors are now structural, not fixture-based: **58** is equivalent by
construction under `or minutes` (a `None` default is rescued before use); **15/39–41/50/83/
99–101** match Sol's own defensible list (sentinel, message swallowed by the same handler,
final-iteration skip, `checked_epoch(None)`, unreachable `not out` raise) — adopted as-is,
reachability unchanged by the 14 fix because those paths require a selected record, which 14
makes stricter, not looser.

Reconciliation defects fixed:

- **rollout 102** (`parse_error = e` → `None`): killed, not a survivor — killed by
  `test_rollout_all_windows_invalid_raises_parse_error`; the fix-3 non-killed list carried a
  stale status. Durable diff recorded via `mutmut show` in the fix-3 worktree.
- **`codex_usage_data` 28** (`== 401` → `!= 401`): killed in the durable two-file results
  (`mutmut-results-after.txt`); the fix-3 disposition row referenced a stale status.
- **Kenari 29**: the old kill-evidence "SURVIVED" line was a pytest-subtests reporting
  artefact; with the current test it is **killed** (`1 failed, 1 passed` on apply). Re-verified
  empirically on HEAD tests.
- **Selection:** acknowledged — the two-file selection still misses M6-style Claude boolean
  coverage *inside mutmut*; the acceptance property itself is covered by
  `ClaudeRowsCase`/`RequiredMeasurementDefaultWiringCase` (Sol measured M6 killed on the full
  tests). The mutmut selection config was already corrected to both files in the executor
  environment (`setup.cfg` multi-line selection + `also_copy`); a full rerun on this head is
  left for the next gate since the engine config now matches the decided coverage.

## Gates (executor, this machine)

| check | result |
|---|---|
| `HOME` empty dir, 4 core files (`test_quota_lib test_capacity_machine test_capacity test_capacity_human`) | **310 tests, OK** |
| `scripts/quota --self-test` (empty HOME) | ok |
| Red-watch (findings 14/16 tests on fix-3 code) | 8/8 failures |

## Handoff

Round 5 review by Sol per `fix-3-gate.md` handback. `DONE.md` moved to
`docs/evidence/quota-lib/fix-3/DONE.md`.
