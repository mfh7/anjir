# PF Fix 1 — pm gate (2026-10-20)

Developer run: DeepSeek V4.1 Flash on kenari, run `r-30ccbfcdb638` (104 min), brief `.devrun/pf/briefs/dev-fix-1.md`, inputs `cr-2-sol.md` + `cr-2-pm-answers.md`, report `dev-fix-1-deepseek.md` (moved by the pm from the copy's root `DONE.md`), verdict `OK`. Commits `b30a620..b3303cf` (11; code and tests: 8 files, +417/-36), fast-forwarded onto `pf`.

| host | check | result |
| --- | --- | --- |
| Mac fresh clone of `b3303cf`, TMPDIR `/private/tmp/pf-gf1`, isolated HOME/ANJIR_DB, **`CLAUDE_CONFIG_DIR=/Users/user/.claude-b` inherited (not unset)** | S | `Ran 835 tests in 218.633s`, `OK` |
| | T (spec + plan) | exit 0, `OK: 10 requirements, 20 criteria, 9 tasks` |
| | T (spec) | exit 0, `OK: 10 requirements, 20 criteria` |
| VPS dev fresh clone of `b3303cf` (`~/tmp/pf-gate-fix1`), Python 3.12.3, `rg` from `~/.cache/opencode/bin`, isolated TMPDIR/HOME/ANJIR_DB | S | `Ran 835 tests in 267.576s`, `OK (skipped=1)` |
| | T (spec + plan) | exit 0, `OK: 10 requirements, 20 criteria, 9 tasks` |

The Mac run without `env -u CLAUDE_CONFIG_DIR` is the gate for CR-2 finding 4: fixtures now isolate the account directory themselves. The VPS bundle was uploaded by the pm (allow rule `Bash(scp -q * vps-dev:tmp/*)`, user approval 2026-10-20 06:37 WIB).

Test count unchanged at 835: every new case is a `subTest` in an existing method (developer discovery-ID diff; Sol round 3 confirmed with an AST inventory and `addSubTest` instrumentation).

Containment (`find /private/tmp -maxdepth 2 -newer <run start>`, scratchpads excluded): hits only in `/private/tmp/pf-gf1` (this pm gate), `/private/tmp/px8-d8` (PX8 Task 8 seat TMPDIR), `/private/tmp/cc-socks` and `zeb_def_ipc_*` (harness/other processes). None from this run.

Code review round 3: Sol (`openai/gpt-6.1-sol`, run `r-ab0a0b641258`, 10 min), `cr-3-sol.md`, `OK`: findings 1-7 fixed; new minor finding 8. Dispositions in `cr-3-pm-answers.md`.
