# ORPHAN-CLOSE-LEADER PM gate (2026-11-08)

| Item | Record |
| --- | --- |
| Dev | `r-029d4cee22b4` kenari DeepSeek V4.1 Flash, commit `50d6de6` |
| Code review 1 | Opus `r-721630ebdd53`, `OK`, 4 minors, report `b6c3391` |
| Fix 1 | `r-6928bc7916da` kenari DeepSeek, commit `074878b`: all 4 minors (live process group refuses, a normal end only when `ended_at IS NULL`, NULL leader start on spawn error, tests). Minors only, so no re-review (§2.23) |
| Gate 1 | `gate-074878b0ffc1-1.txt`, `074878b`, `TMPDIR=/private/tmp/pm-ocl-g1/t`: containment pass, suite `Ran 2247` `OK` (2234 + 13 new), frozen pass, `RESULT: pass` |
| Release | `sh scripts/release.sh 0.37.1 ORPHAN-CLOSE-LEADER` after the pm added the roadmap row; commit `0d95abb` |
| Gate 2 (release head) | `gate-0d95abb5550f-1.txt`, `0d95abb`, `TMPDIR=/private/tmp/pm-ocl-g2/t`: containment pass, suite `Ran 2247` `OK`, frozen pass, `RESULT: pass`. A first try exited 2 before any check: the scratch directory did not exist |
