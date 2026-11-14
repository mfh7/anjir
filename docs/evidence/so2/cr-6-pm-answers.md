# SO2a code review round 6: pm answers (2026-10-18, written 12:01 WIB from `date`)

Reviewer: Sol `openai/gpt-6.1-sol` via Pi, log `.devrun/so2/cr-6.md` (11:56:57-12:01:00 WIB, from the run's start/end stamps), verdict `OK` (last line of `REVIEW.md`). Report: `cr-6-sol.md`.

1. **Closed, accepted.** Round-5 finding 2 closed by Fix 11 `524090a`; no production change.
2. **Minor, accepted -> Fix 12** (test strength). pm checked `tests/test_config_cli_so2a.py:277`: `_run` defaults to `tty=False`, so an accepted `import --rep` or `import-roster --for` reaches the terminal-authority refusal and still gives exit 2, one diagnostic, empty stdout. The reviewer's partial mutant (abbreviation on for `import` and `import-roster` only) passes q26 on 3.12 and 3.15 (`write-abbrev-mut312.out`, `-315.out`). The pm mutant M11-1 was killed by `show --j` only; the Fix 11 DONE.md claim that it proves the write spellings is corrected here. Fix: in q26 part (a), each abbreviated spelling also asserts the parser refusal directly (`_grammar().parse_args(argv[1:])` raises `_Usage`). Mutants: abbreviation on for `import` alone, and for `import-roster` alone -> q26 fails, both interpreters.

Order: Fix 12 (DeepSeek, test only) -> pm gate on 3.12 and 3.15 -> code review round 7 (Sol).
