# quota-lib fix 3 + executor closure — pm gate and code review round 4 (2026-10-19)

Head under review: `54bd7e8` (delta `df87e74..54bd7e8`: fix run 3 `c0761d0`/`6167f43`, executor tests `9970fab`, merge `8fca818`, dispositions `9a55a6f`).

## Mac gate (pm, fresh clone of `quota-lib` at `54bd7e8`)

| check | result |
| --- | --- |
| whole suite, venv Python, `HOME` empty dir, `TMPDIR` external scratch | exit 0, `Ran 1110 tests in 187.292s`, `OK` |
| `/usr/bin/python3` `test_quota_lib test_capacity_machine test_capacity test_capacity_human` (`PYTHONPATH=.:tests`) | exit 0, `Ran 302 tests in 4.054s`, `OK` |
| containment `find /private/tmp -maxdepth 2 -newer <ref>` | hits only in `/private/tmp/px8-d7` (PX8 Task 7 seat TMPDIR, other track) |

VPS gate: not run; held until the review is `OK`.

## Code review round 4

Sol (`openai/gpt-6.1-sol` via Pi), seat `code-review`, run `r-4c360cd7dab2` (14.1 min), brief `.devrun/quota/briefs/cr-4.md`, report `cr-4-sol.md`. Verdict **`blocking`**:

- 12: not fully fixed (Claude, API and validated rollout records are fixed; present empty/null rollout primary still bypasses validation) → **14** major.
- 13: not fully fixed (durable lists and M3-M7 logs present; survivor reconciliation unsound) → **15** major.
- **16** major: rollout rewrite regresses canonical window labels (`window=?`) for null/zero `window_minutes`.
- I2 holds (12 lane pairs); M3-M7 independently killed with byte-equal restore.

Sol's whole-suite run reported 15 errors, all from its own containment guard refusing Unix sockets outside its TMPDIR (not quota-lib); the pm gate above is the unrestricted suite result.

## Handback

Per the user (2026-10-19 19:44: "kembalikan ke eksekutor jika masih ada yang perlu diperbaiki"), findings 14-16 go back to the executor. The pm writes no answers or required changes for them. Round 5 review by Sol after the executor's fixes.

Also for the executor: merge `8fca818` committed the fix-3 report as `DONE.md` at the repository root.
