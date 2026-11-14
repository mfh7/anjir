# quota-lib fix round 2 gate (pm, 2026-10-19 13:20 WIB)

Developer: Terra (`openai/gpt-5.6-terra` via Pi, ChatGPT Plus), run `r-c11db33f95d7` (23.1 min) from `2baa08c`, findings 9-11 of `cr-2-sol.md` per the pm design review `cr-2-pm-answers.md`. Routing: decision 2026-09-30 "Code-review fix routing" (second block on the component); kenari down since ~12:35. The first run ended `blocking`: the brief named six test files for mutmut, so `test_atria_usage.py` could not load `scripts/atria-usage.py` in the mutant copy (pm brief error; round 1 used `tests_dir=tests/test_quota_lib.py`). Resumed once in the same Pi session (`r-7dc00f58ef96`, 6.5 min) with `tests_dir` = `test_quota_lib.py` + `test_capacity_machine.py` and `also_copy=scripts/`; verdict `OK`. Seven commits `9546155`..`2177db4`; report `fix-2-terra.md`.

Mutation (developer): 1326 killed; no survivor or suspicious mutant in `required_measurement`, `_zai_int`, `machine_lines`, `_claude_lines`, `_kenari_lines`, `_zai_lines`. Manual mutants M3 (helper returns `0` for `None`), M4 (judge with account `read_at`), M5 (clock read before the last fetch): all killed, byte restore equal.

Containment: no new file under `/private/tmp` outside the scratchpad; the Pi session's commands touch only the copy and its TMPDIR (no `/tmp`, credential, Keychain, `~/.claude*`, `~/.config`, network).

- **Mac**, fresh clone of `2177db4`, empty `HOME` and TMPDIR below the gate directory, whole suite with `/Users/user/.anjir/venv/bin/python`: `Ran 1096 tests in 195.012s`, `OK`, exit 0.
- Same clone, `/usr/bin/python3 -m unittest tests.test_quota_lib tests.test_capacity_machine tests.test_capacity tests.test_capacity_human`: `Ran 288 tests`, `OK`.

Next: code review round 3 (Sol) on `2baa08c..2177db4` plus the design review.
