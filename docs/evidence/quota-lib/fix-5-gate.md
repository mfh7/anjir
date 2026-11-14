# quota-lib fix 5 (executor) — pm gate and code review round 6 (2026-10-19)

Head under review: `847fc48` (delta `252c8a1..847fc48`: mutation gate `f91fc09`, report `fix-5-executor.md` `5620cfe`, handoff note `847fc48`; no change under `scripts/` or `tests/`).

## Mac gate (pm, fresh clone of `quota-lib` at `847fc48`)

| check | result |
| --- | --- |
| whole suite, venv Python, `HOME` empty dir, `TMPDIR` external scratch | exit 0, `Ran 1118 tests in 181.669s`, `OK` |
| `/usr/bin/python3` `test_quota_lib test_capacity_machine test_capacity test_capacity_human` (`PYTHONPATH=.:tests`) | exit 0, `Ran 310 tests in 3.433s`, `OK` |
| containment `find /private/tmp -maxdepth 1 -newer <run start>` | hits: `px8-d7b`, `px8-g7c` (PX8 seat/gate TMPDIRs, other track), `cc-socks` (harness), `claude-501` (harness scratch) |

VPS gate: not run; held until the review is `OK`.

Main working tree note (not part of the reviewed commits): at 22:47 WIB the main checkout had an uncommitted `pyproject.toml` change (removes `[project]` and `[tool.uv]`, adds `[tool.pytest.ini_options]`) and an untracked `setup.cfg` (mutmut config). Both belong to the executor; the pm did not touch them.

## Code review round 6

Sol (`openai/gpt-6.1-sol` via Pi), seat `code-review`, run `r-493106ecca77` (15.8 min), brief `.devrun/quota/briefs/cr-6.md`, report `cr-6-sol.md`. Verdict **`blocking`**:

- 15: **partly fixed** (major, still open). Fixed: the six-file engine run is delivered and independently reproduced line-for-line (1914 = 1390 killed + 114 survived + 2 suspicious + 408 no tests); both suspicious mutants, rollout 102 and M3–M7 (including the narrow M6) are killed. Still wrong: `cr5-mutation-gate.md` §2a exempts 97 survivors in 20 functions as byte-identical carry-over from `3473f28:scripts/quota`; only 81 survivors in 10 functions qualify. Ten functions (`checked_epoch`, `claude_oauth_token`, `reason_token`, `_claude_lines`, `_kenari_lines`, `_zai_lines`, `default_fetchers`, `jq_round`, `human_lines`, `codex_rollout_raw`) are absent from or differ from that source. `checked_epoch` 5 and 7 carry the decided timezone-boundary disposition (`mutation/REPORT.md:69-70`), not unconditional equivalence; `default_fetchers` 10 needs its own disposition.
- Required: correct the durable reconciliation and the summaries in `fix-5-executor.md` and the handoff to 81 verbatim carry-over + 33 new/changed survived (31 structural/domain equivalent, 2 timezone-boundary) + 2 suspicious manually killed = 116, with IDs and edits or links to their earlier durable dispositions. No production change and no new engine run requested.
- New findings (17+): none.

pm source check: `git show 3473f28:scripts/quota | grep -c '^def <name>('` returns 0 for `checked_epoch`, `reason_token`, `_claude_lines`, `default_fetchers`, `jq_round`, `human_lines`, `codex_rollout_raw`, and 1 for `epoch`, `win`, `codex_rows`; `cr5-mutation-gate.md:33` heads the 97 as "fungsi yang verbatim identik".

## Handback

Per the user (2026-10-19 20:50: "review dan kembalikan jika masih ada blocking"), finding 15 goes back to the executor. Round 7 review by Sol after the corrected reconciliation is delivered.
