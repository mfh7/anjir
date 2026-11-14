# SO2a code review round 7: pm answers (2026-10-18, written 12:30 WIB from `date`)

Reviewer: Sol `openai/gpt-6.1-sol` via Pi, run `r-12b66752a272`, log `.devrun/so2/cr-7.md` (12:21:58-12:25:55 WIB, from the run's start/end stamps), verdict `OK` (last line of `REVIEW.md`). Report: `cr-7-sol.md`.

1. **Closed, accepted.** Round-6 finding 2 closed by Fix 12 `f5432ea`; test-only change, reviewer mutants for `import` alone and `import-roster` alone killed on both interpreters.
2. **Minor, accepted -> Fix 13** (correctness of SemVer validation, spec §3.2 "version must be valid SemVer", §3.3 defaults manifest `version=<anjir release SemVer>`). pm checked `anjirlib/core/config_codec.py:19-20`: the suffix classes `[0-9A-Za-z.-]+` accept `1.2.3-01`, `1.2.3-..`, `1.2.3+a..b`, `1.2.3-.a`, `1.2.3-a.` (all True under the regex, pm probe with `python3 -I`). The same regex serves `_check_base` (`:115`) and the defaults manifest version (`:293`). Fix: prerelease and build are non-empty dot-separated identifiers of `[0-9A-Za-z-]`; a numeric prerelease identifier has no leading zero; build identifiers may have leading zeroes (SemVer 2.0.0 items 9-10). Tests: q20 malformed-base cases plus a defaults-manifest version case, with valid neighbours accepted.

Order: Fix 13 (DeepSeek) -> pm gate on 3.12 and 3.15 with pm mutants -> code review round 8 (Sol).
