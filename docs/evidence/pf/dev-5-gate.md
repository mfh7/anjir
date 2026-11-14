# PF Task 5 gate (pm, 2026-10-19 10:48 WIB)

Developer: DeepSeek V4.1 Flash (`dsf-dev-pf-5`, run `r-64131fa593e4`, 77.0 min) from `b402ea7`. Commits `127b113` (feat), `706f4e6` (manual mutation dispositions, class (a) mutmut evidence); report `dev-5-deepseek.md`, verdict `OK`. The two decisions commits made meanwhile on `pf` (`ef7e197`, `91ad063`) were rebased on top as `0d2dbc5`, `194b4d8` (docs only).

**Containment breach (not self-reported):** the run wrote `/private/tmp/x` (10:06, 115 KB, a `mutmut results` listing of `anjirlib.core.preflight`) by the command `... mutmut==3.8.0 results --all=true 2>/dev/null | sed 's/^ *//' > /tmp/x` (pi session of `dsf-dev-pf-5`); the brief forbids any write to `/tmp`. Its report's mistake list does not mention it. The pm moved the file to `~/.Trash/anjir-cleanup-2026-10-19/pf-dev5/x`. The same run used `UV_CACHE_DIR=/Users/user/.cache/uv` with `uvx --offline`. The Task 6 brief now names the redirect case, forbids `~/.cache` and points mutmut at an existing binary. Second leak of this kind after PX8 dev-1 (`/private/tmp/x`): prose bans do not hold; PF P1 is the enforcement.

- **Mac**, fresh clone of `706f4e6`, external TMPDIR: `Ran 830 tests`, `OK`.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3` 3.12.3, clone of a bundle of `706f4e6` in `~/tmp/pf-gate-5/`, external `TMPDIR`/`HOME`/`ANJIR_DB`/`PF_EXTERNAL_SCRATCH`, `~/.cache/opencode/bin` first on PATH, verbose in the same isolated command): `Ran 830 tests`, `OK (skipped=1)`; skip = pre-existing `test_version_guard_under_old_system_python`.
