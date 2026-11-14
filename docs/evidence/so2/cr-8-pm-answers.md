# SO2a code review round 8: pm answers (2026-10-18, written 13:00 WIB from `date`)

Reviewer: Sol `openai/gpt-6.1-sol` via Pi, run `r-efe0186de40b`, log `.devrun/so2/cr-8.md` (12:52:23-12:57:22 WIB, from the run's start/end stamps), verdict `OK` (last line of `REVIEW.md`). Report: `cr-8-sol.md`.

1. **Closed, accepted.** Round-7 finding 2 (empty identifiers, numeric leading zeroes) closed by Fix 13 `f3b80ec`.
2. **Minor, accepted -> Fix 14** (correctness of SemVer validation, spec §3.2 "version must be valid SemVer", §3.3 defaults manifest `version=<anjir release SemVer>`). pm checked `anjirlib/core/config_codec.py:22-29` at `b55dd97`'s successor `f3b80ec`: every digit fragment uses `\d`, which in Python `str` patterns matches any Unicode decimal digit. pm probe (`python3 -I`, `_SEMVER_RE.fullmatch`) returned True for `1.2.3-١a`, `1.2.3-1٢` and `1٢.2.3`. SemVer 2.0.0 items 2 and 9-10 allow ASCII `[0-9A-Za-z-]` only. Fix: compile with `re.ASCII` or replace every `\d` with `[0-9]`; q20 gains Unicode-digit cases at both validation sites with the ASCII neighbours kept.

Order: Fix 14 (DeepSeek) -> pm gate on 3.12 and 3.15 with pm mutants -> code review round 9 (Sol).
