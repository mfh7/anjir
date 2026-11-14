# PX8 Task 2 gate (pm, 2026-10-19 07:32 WIB)

Developer: DeepSeek V4.1 Flash (`dsf-dev-px8-2`), commits `4617dfc` (cr-1 item 2 fixture), `22482f8` (feat), `f38897c` (mutation evidence); report `dev-2-deepseek.md`, verdict `OK`.

- **Containment:** the seat wrote `/private/tmp/x` once and moved it to Trash itself (its report §6). Its mutants M9g/M9i (runtime-roots bypass) wrote the production area `/private/tmp/anjir/aaaaaaaa/r-000000000000/seat.sb`; the pm moved that to `~/.Trash/anjir-cleanup-2026-10-19/`. The pm move also took `/private/tmp/anjir/s24` and `s29` (older, owner not verified; returned to the user for restore). The bypass mutants must run with the production roots patched to TMPDIR as well; carried to the Task 3 brief.
- **Mac**, fresh clone of `f38897c`, external TMPDIR: `Ran 825 tests`, `OK`.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3` 3.12.3, bundle clone in `~/tmp/px8-gate-2/`, external TMPDIR/HOME/ANJIR_DB, PATH with `~/.cache/opencode/bin` for `rg`): `Ran 825`, `FAILED (failures=1, skipped=1)`; the failure is `test_handover...test_an_invalid_roster_is_a_refusal_not_a_crash` (macOS `/private` prefix at `tests/test_handover.py:489`, pre-existing from PI3, same as PF `dev-2-gate.md`); fixed inside PX8 as step 0 of the Task 3 brief. Frozen items: `OK: 15 frozen items byte-identical to e0129c1`.
- The pinned master gate (`.devrun/px8/pm-master-gate/gate.sh`) is not run per task; it runs at the slice gate.
