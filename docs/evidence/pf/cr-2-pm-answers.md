# PF Task 8 review round: pm answers (2026-10-20 04:55 WIB)

Head reviewed: `8f020a1` (whole slice `85266fe..8f020a1`). Pm gates on that head: Mac `Ran 835`, `OK` (round 2, `CLAUDE_CONFIG_DIR` unset; round 1 failed only `test_s11_spawn_errors` on the inherited account B directory); VPS `Ran 835`, `OK (skipped=1)` (round 2, `~/.cache/opencode/bin` on PATH; round 1 failed 23 tests on `rg failed (127)`); traceability OK on both.

## Runs

- First pass, Luna (`openai/gpt-6-luna`, run `r-c1be6ed0a67e`, 0.8 min): "No findings. OK" on about 7,000 added lines. **Rejected** by the pm as not a review; kept as `fp-1-luna-rejected.md`. Luna gets no further review seat in PF.
- First pass, Terra (`openai/gpt-5.6-terra`, run `r-fd8f57d329a7`, 2.8 min), `fp-1-terra.md`: `blocking`, findings 1 (reader after failed basis) and 2 (fixtures inherit `CLAUDE_CONFIG_DIR`). The pm checked finding 1 at `anjirlib/core/seat_recorder.py:158-180`: the docstring requires suppression, line 178 omits `basis_reasons`.
- Code review, Sol (`openai/gpt-6.1-sol`, run `r-65060d55f67e`, 10.1 min), `cr-2-sol.md`: `blocking`, majors 1-3, minors 4-7; both first-pass findings confirmed (Sol 2 = Terra 1, Sol 4 = Terra 2). Sol measured `Ran 835`, `OK`, traceability OK.

## Dispositions (all accepted; fixed as numbered PF fix task "Fix 1" before QA)

| CR finding | severity | disposition |
| --- | --- | --- |
| 1 exact-fit Decimal addition can pass an over-ceiling reading | major | accept: lossless comparison for the accepted grammar; long-precision above/equal/below cases for Claude and OpenAI and a wired no-spawn refusal |
| 2 failed basis lookup still invokes the reader | major | accept as written |
| 3 unresolvable Claude HOME selects account a | major | accept: resolve the child HOME before either account branch, fail closed, no reader, no spawn; correct `tests/test_preflight.py:536-538` |
| 4 fixtures inherit `CLAUDE_CONFIG_DIR` | minor | accept: remove it in both fixture environments; add the regression subcase from first-pass finding 2 |
| 5 missing/invalid HEAD recorded as P3 pass | minor | accept as written |
| 6 brief read failure refusal has no reason | minor | accept as written |
| 7 two mutation restores with failing reruns | minor | accept: passing post-restore evidence for both rows plus the cause, or a corrected report |

QA follows after Fix 1 passes the pm gates and a code review re-check by Sol. QA model: chosen at that phase (not Terra, which filled the first pass; not Luna).
