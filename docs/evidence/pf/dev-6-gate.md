# PF Task 6 gate (pm, 2026-10-19 19:40 WIB)

Developer: DeepSeek V4.1 Flash (`dsf-dev-pf-6`) from `a2704b6`; first run cut by the kenari 500 outage (12:35-14:33) after commit `e5dcc56`, resumed once in the same Pi session (run `r-7f5311ae2565`, 297.6 min, exit 0). Commits `e5dcc56` (feat), `0d2814a` (manual mutation dispositions, class (a) mutmut evidence); report `dev-6-deepseek.md`, verdict `OK`. The resumed run spent most of its time on repeated mutmut selections (its mistake 3).

Containment: no file of this run outside the copy and its TMPDIR; `/private/tmp/anjir` holds only `s24`/`s29`. New `/private/tmp` entries in the window belong to other sessions (`qfix3/`, `fix3-dispositions.md`, `ids56.txt`, `probe_mut.py`, … from the quota-lib executor; the run's own grep for `dev-pf-6` in them found nothing) and `anjir-pi-w695iejk/` (17:15, the hard-coded `/tmp` layout of `tests/test_pi_adapter.py`, owner not established); the pm left them untouched.

- **Mac**, fresh clone of `0d2814a`, external TMPDIR: `Ran 835 tests`, `OK`.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3`, clone of a bundle of `0d2814a` in `~/tmp/pf-gate-6/`, external `TMPDIR`/`HOME`/`ANJIR_DB`/`PF_EXTERNAL_SCRATCH`, `~/.cache/opencode/bin` first on PATH, verbose in the same isolated command): `Ran 835 tests`, `OK (skipped=1)`; skip = pre-existing `test_version_guard_under_old_system_python`.
