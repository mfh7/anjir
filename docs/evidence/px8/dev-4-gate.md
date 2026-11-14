# PX8 Task 4 gate (pm, 2026-10-19 10:30 WIB)

Developer: DeepSeek V4.1 Flash (`dsf-dev-px8-4`, run `r-bc1a5cda5f11`, 74.4 min) from `4c2f680`. Commits `19bbf01` (feat), `b94e37e` (mutation evidence), `d463998` (plan ambiguities, final checks), `482ea59` (mutation evidence on the committed tree); report `dev-4-deepseek.md`, verdict `OK`. Containment after the run: `/private/tmp/anjir` holds only the user-restored `s24`/`s29`; `/private/tmp/anjir-ctl` absent. A new `/private/tmp/x` (10:06, mutmut listing of `anjirlib.core.preflight`) belongs to the PF Task 5 run, not this one (its content is the PF module).

- **Mac**, fresh clone of `482ea59`, external TMPDIR: `Ran 829 tests`, `OK`; `/private/tmp/anjir-ctl` still absent afterwards.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3` 3.12.3, clone of a bundle of `482ea59` in `~/tmp/px8-gate-4/`, external `TMPDIR`/`HOME`/`ANJIR_DB`, `~/.cache/opencode/bin` first on PATH, verbose in the same isolated command): `Ran 829 tests`, `OK (skipped=2)`; skips: pre-existing `test_version_guard_under_old_system_python` and the Mac-only native shim subtest. `/tmp/anjir-ctl` absent afterwards.
