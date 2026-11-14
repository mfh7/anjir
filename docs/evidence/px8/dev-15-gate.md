# PX8 Task 15 gate (pm, 2026-10-22 02:30 WIB)

Developer: DeepSeek V4.1 Flash (`dsf-dev-px8-15`, run `r-9c1579743706`, 166.8 min, exit 0) from `7c396de`. Commits `e20a744` feat (gate ledger containment and portable temp roots), `65b1461` docs (mutation evidence and recorded choices), `c0cae9f` docs (report), `d16b218` docs (authoritative mutation run against final content), `87d7b96` docs (report); report `dev-15-deepseek.md`, verdict `OK`, `Ran 858`, `OK` foreground and as a background job, M25 shell half + M26 23/23 killed (two first-pass survivors closed by strengthening `test_g1`: whole saved report body, and the new `3d` subtest on the recorded resolved TMPDIR ancestor), method counts unchanged (`test_containment.py` 18, `test_gate.py` 10; every obsolete scan method repurposed, none deleted), loops 30/30 x2, forced-linux and fake `ANJIR_*` runs green.

Product change for the slice code review: `scripts/containment.sh` is now a three-argument `exec anjir containment --root --slice --stamp` (no scan, no override, no `CONTAINMENT_TMP`); `scripts/gate.sh` takes four arguments (fifth refused), validates TMPDIR per §12 (caller TMPDIR outside every git tree, symlink-resolved ancestor recorded as `tmpdir: caller <TMPDIR> ancestor=<resolved>`, unset-TMPDIR fallback `<platform tmp>/anjir/<p8>/gate-<slice>/`), and passes TMPDIR to both `env -i` runs. Diff `7c396de..87d7b96` in code: 4 files, +852/-260.

Loop scope (rule 61): only `tests/test_containment.py` and `tests/test_gate.py` reference `scripts/gate.sh`/`containment.sh` (`rg -ln 'scripts/gate\.sh|containment\.sh' tests/` at `7c396de`). No runner/cancel product code: no s14 loop. pm gates use the pm scripts, not the changed `scripts/gate.sh`; the pinned master gate pair runs at the slice gate (`dev-2-gate.md:8`).

## Gate (head `87d7b96`)

- Mac, fresh clone, TMPDIR `/private/tmp/px8-g15`, `ANJIR_CLAUDE_COMMAND=/Users/user/.local/bin/claude-b` inherited on purpose (`env.txt`): `Ran 858 tests in 383.324s`, `OK`; `test_containment` and `test_gate` 30/30 each (60/60 `rc=0`); `git status` clean; `/private/tmp/anjir` still only `s24`, `s29`; no `/private/tmp/anjir-*` entry written by the gate (one pre-existing `anjir-pi-adversarial.1GZwCw` carries mtime 00:00:52, during the seat run, before the gate started; listed in the seat's first snapshot).
- VPS, bundle clone in `~/tmp/px8-gate-15/`, TMPDIR `/tmp/px8-g15`, no `ANJIR_CLAUDE_COMMAND`: `Ran 858 tests in 428.067s`, `OK (skipped=2)` (same two skips as gate 14b); same two files 30/30 each (60/60 `rc=0`); both files OK with fake `ANJIR_CLAUDE_COMMAND`/`ANJIR_DB`/`ANJIR_SEAT_RUN`; Task 15 mutation driver on Linux: 23/23 `killed`, 23 `restore_equal=True`; `verify_frozen_items.py` `OK: 15 frozen items byte-identical to e0129c1`; `git status` clean; `/tmp/anjir` listing identical before and after; no `/tmp/anjir-*` entry newer than the gate script.

## pm review of the seat run

- `/private/tmp` names newer than the seat start: the seat TMPDIR `px8-d15`, host names (`claude-lsremote-*` 23:22, `zeb_def_ipc_*`, `cc-socks` 23:22) and pre-existing names with mtime 00:00:00-00:00:52 (`efftest`, `kenari-probe`, `ocpkg`, `ocplugin`, `ocschema`, `tscheck`, `tstest`, `anjir-pi-adversarial.1GZwCw`), all present in the seat's first snapshot. Seat copy `.devrun/` 40M.
- The seat's own end-to-end `gate.sh` run (report §6) needed `uv` on PATH; that was a manual seat command, not a test (the seat report states no test starts `uv`; not independently re-checked by the pm).

Next: Task 16 (pm/QA Mac native acceptance) needs user authorization (disposable install, copied credentials/config, real harness cost).
