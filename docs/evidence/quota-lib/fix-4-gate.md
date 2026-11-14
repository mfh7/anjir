# quota-lib fix 4 (executor) — pm gate and code review round 5 (2026-10-19)

Head under review: `0f325fe` (delta `54bd7e8..0f325fe`: fix `86fd285`, report `fix-4-executor.md` `57895cd`, handoff note `0f325fe`).

## Mac gate (pm, fresh clone of `quota-lib` at `0f325fe`)

| check | result |
| --- | --- |
| whole suite, venv Python, `HOME` empty dir, `TMPDIR` external scratch | exit 0, `Ran 1118 tests in 186.833s`, `OK` |
| `/usr/bin/python3` `test_quota_lib test_capacity_machine test_capacity test_capacity_human` (`PYTHONPATH=.:tests`) | exit 0, `Ran 310 tests in 3.610s`, `OK` |
| containment `find /private/tmp -maxdepth 2 -newer <ref>` | hits: PX8 seat/gate TMPDIRs (`px8-*`, other track), `cc-socks` (harness), `zeb_def_ipc_58438` (not anjir; owner not identified, untouched) |

VPS gate: not run; held until the review is `OK`.

## Code review round 5

Sol (`openai/gpt-6.1-sol` via Pi), seat `code-review`, run `r-0a22fd594cfc` (11.8 min), brief `.devrun/quota/briefs/cr-5.md`, report `cr-5-sol.md`. Verdict **`blocking`**:

- 14: **fixed** (empty/null primary, valid-then-invalid, older-file fallback, API parse + empty rollout dir all give `reason=parse`).
- 16: **fixed** (`5h`/`1wk` kept for absent, null and zero `window_minutes`, both windows).
- 15: **not fixed** (major). No post-fix mutmut run was delivered: `git diff 54bd7e8..0f325fe -- docs/evidence/quota-lib/mutation` is empty; `fix-4-executor.md:58-59` defers the rerun "to the next gate". Required: fresh mutmut run with the decided six-file selection, committed configuration/selection, run output, current all/non-killed statuses, an individual disposition (with diff) for every non-killed ID, old tables relabelled historical; the executed selection must kill the narrow M6 (boolean-only Claude utilization), which still survives `test_quota_lib` alone (207 tests OK). Rollout 102 and `codex_usage_data` 28 were independently killed by Sol in scratch, but the durable evidence still lists them as survived/suspicious. No further production fix requested.

Sol's whole-suite run reported 1 error (its own containment guard refusing a Unix socket outside its TMPDIR, `test_pi_adapter`); the pm gate above is the unrestricted suite result.

## Handback

Per the user (2026-10-19 20:50: "review dan kembalikan jika masih ada blocking"), finding 15 goes back to the executor. Round 6 review by Sol after the mutation gate is delivered.
