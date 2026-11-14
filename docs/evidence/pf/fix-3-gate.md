# PF Fix 3 — pm gate (2026-10-20)

Developer run: DeepSeek V4.1 Flash on kenari, run `r-d9b869bf01e1` (89 min), brief `.devrun/pf/briefs/dev-fix-3.md`, inputs `qa-1-astra.md` + `qa-1-pm-answers.md`, report `dev-fix-3-deepseek.md` (moved by the pm from the copy's root `DONE.md`), verdict `OK`, evidence under `docs/evidence/pf/fix-3/`. Commits `55b43d1` (fix: `lint_brief` strips a CR only when a consumed LF followed it) and `02f2500` (test: adapter socket fixture under `tempfile.gettempdir()`, `skipTest` over the AF_UNIX limit); code and tests: 4 files, +42/-4; fast-forwarded onto `pf`.

| host | check | result |
| --- | --- | --- |
| Mac fresh clone of `02f2500`, TMPDIR `/private/tmp/pf-gf3`, isolated HOME/ANJIR_DB, `CLAUDE_CONFIG_DIR=/Users/user/.claude-b` inherited (not unset) | S | `Ran 835 tests in 233.492s`, `OK`, no skips; `test_claude_deliver_over_socket ... ok` with its socket at `/private/tmp/pf-gf3/anjir-test-17827.sock` |
| | T (spec + plan) | exit 0, `OK: 10 requirements, 20 criteria, 9 tasks` |
| | T (spec) | exit 0, `OK: 10 requirements, 20 criteria` |
| VPS dev fresh clone of `02f2500` (`~/tmp/pf-gate-fix3`), Python 3.12.3, `rg` from `~/.cache/opencode/bin`, isolated TMPDIR/HOME/ANJIR_DB | S | `Ran 835 tests in 267.692s`, `OK (skipped=1)`; the one skip is `test_version_guard_under_old_system_python` (as in every earlier VPS gate); `test_claude_deliver_over_socket` runs under the gate TMPDIR |
| | T (spec + plan) | exit 0, `OK: 10 requirements, 20 criteria, 9 tasks` |

Test count unchanged at 835: the new cases are `subTest`s in `test_p1_literal_brief_matrix` and the existing recorder no-spawn method (developer method-count evidence `fix-3/method-count.out`).

Containment (`find /private/tmp -maxdepth 2 -newer <gate start>`, scratchpads excluded): hits only in `/private/tmp/pf-gf3` (this pm gate), `/private/tmp/px8-d9` (PX8 Task 9 seat TMPDIR) and `/private/tmp/cc-socks` (harness). None from this run outside its TMPDIR.

Next: code review round 4 (Sol, delta `a195381..02f2500` = Fix 2 + Fix 3), then QA round 2 limited to that delta plus AC5 and one full suite.
