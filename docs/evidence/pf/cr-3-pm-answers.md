# PF code review round 3: pm answers (2026-10-20 07:05 WIB)

Head reviewed: `b3303cf` (Fix 1, delta `6022dd8..b3303cf`). Reviewer Sol (`openai/gpt-6.1-sol`, run `r-ab0a0b641258`), `cr-3-sol.md`, verdict `OK`. Pm gates on that head: Mac 835 OK with `CLAUDE_CONFIG_DIR` inherited, VPS 835 OK (skipped=1), traceability OK on both (`fix-1-gate.md`).

Round 2 findings 1-7: all fixed per Sol's independent probes. Sol's judgments accepted: (a) changing the finding-3 test expectation was correct under R2/R5 (empty config-dir is normalised before check and spawn); (b) 835 unchanged is legitimate, no masked subTest; (c) mutation evidence for findings 1-3 holds.

| CR finding | severity | disposition |
| --- | --- | --- |
| 8 signal verifier `expected[-1]` raises `IndexError` when every forwarded signal is inherited as ignored (`tests/test_pf_recorder.py:1575-1584`) | minor | accept: numbered **Fix 2** (test only) — keep the install/restore-list assertions, apply the ordering assertion only to a nonempty expected set, add an all-ignored control; Sol delta re-check before merge |

QA round 1 runs on `b3303cf` in parallel with Fix 2: Fix 2 changes one verifier and no product code, so it cannot change delivered behavior. QA model: `openai/gpt-6-astra` (distinct from writer DeepSeek, first pass Terra, code review Sol; non-Claude, non-GLM). AC15 (after PX8 merge) and AC16 plus the real-reader accept/refuse pair (need a separately permitted disposable auth home) stay pending for QA round 1.
