# SO2a code review round 5: pm answers (2026-10-18, written 11:35 WIB from `date`)

Reviewer: Sol `openai/gpt-6.1-sol` via Pi, log `.devrun/so2/cr-5.md` (11:31:18-11:34:40 WIB, from the run's start/end stamps), verdict `OK` (last line of `REVIEW.md`). Report: `cr-5-sol.md`. Round-4 finding 1 (Fix 10, `c942ca6`): closed (report item 1), accepted.

1. **Closed, accepted.** No change.
2. **Minor, accepted -> Fix 11** (findings are fixed before merge, not parked). pm reproduced at `c942ca6`: `_grammar().parse_args(["show", "--j"])` returns `Namespace(command='show', json=True)`. `anjirlib/cli/config.py:51` sets `allow_abbrev=False` on the root `_Grammar` only; parsers made by `sub.add_parser` keep the argparse default. Spec §3.5 and plan Task 9 declare an exact grammar. Fix: abbreviation off on every `_Grammar` instance (constructor default) or on each subparser. Test: extend the existing q26 grammar loop in `tests/test_config_cli_so2a.py` with `show --j`, `import DIR --rep`, `import-roster --for` (exit 2, one stderr diagnostic, empty stdout, no store connection). Mutant: abbreviation back on for subparsers -> q26 fails.

Order: Fix 11 (DeepSeek) -> pm gate on 3.12 and 3.15 -> code review round 6 (Sol, delta only).
