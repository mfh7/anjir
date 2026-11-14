# PF Task 2 gate (pm, 2026-10-19 06:50 WIB)

Developer: DeepSeek V4.1 Flash (`dsf-dev-pf-2`), commits `105c8a1` (feat), `10c53fd` (mutation evidence); report `dev-2-deepseek.md`, verdict `OK`. Containment after the run: no file outside the copy and its TMPDIR.

- **Mac**, fresh clone of `10c53fd`, external TMPDIR: `Ran 823 tests`, `OK`.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3` 3.12.3, clone of a bundle of `10c53fd` in `~/tmp/pf-gate-2/`, external `TMPDIR`/`HOME`/`ANJIR_DB`):
  - First run: `FAILED (failures=24)`; 23 in `test_containment`/`test_gate` with `rg failed (127)`: `rg` is not on the `dev` account PATH. No install: the existing `~/.cache/opencode/bin/rg` was put first on PATH for the gate only.
  - Second run: `Ran 823`, `FAILED (failures=1, skipped=1)`. The one failure is `test_handover.TestHandoverAccept.test_an_invalid_roster_is_a_refusal_not_a_crash`: it asserts the macOS `/private` prefix (`tests/test_handover.py:489`, from PI3 `654a0d3`); outside Task 2's diff (`preflight.py`, `pf_helpers.py`, `test_preflight.py`, evidence) and it fails on the base `e4aaf0d` too. Fixed inside PF before merge (test-only step 0 of the Task 3 developer brief).
  - Focused `test_preflight.py`: `Ran 2`, `OK`. Traceability: `OK: 10 requirements, 20 criteria, 9 tasks`.
- VPS prerequisite for every later VPS gate: PATH gets `~/.cache/opencode/bin` (ripgrep) until the `dev` account has `rg` of its own.
