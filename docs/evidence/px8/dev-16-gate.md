# PX8 fix tasks F16b-F16e gate (pm, 2026-10-22 16:10 WIB)

Fix chain on `anjirlib/core/seat_reports.py` (`ingest_mac` cursor recovery), found by the Task 16 driver review:
- F16b `8dc16ed` (Terra `r-30f70d33a7a3`): new generation after cursor loss. Code review Sol `r-e0e539def748` blocking, then pm design review (option A, fail closed).
- F16c `e1cf2e9` (Terra `r-c5ed5ee7aaad`): refuse ingestion when the cursor is lost. Code review Sol `r-c6cc43636ce6` blocking, then user choice "Expand fail-closed" (`docs/intent/px8.md`).
- F16d `7e56076` (DeepSeek `r-ef68413c4604`): refuse when the cursor is behind stored rows; replacement generation carries the current `device:inode:seq`. Code review Sol `r-eb0364a7550a` **OK**, no findings (`.devrun/px8/facts/qa/cr-16d-sol.md`).
- F16e `698c783` (Terra `r-9799c389009e`, test-only): the first gate of F16d failed on the VPS only. Test `test_recorder_restart` subtest `replacement-then-cursor-deleted` assumed a fresh file gets a never-seen inode. ext4 reuses the inode of a file replaced by an earlier subtest in the same ledger, so the F16c refusal fired on the first ingest. Fix: own ledger for that subtest plus a pinned-stat reproduction of the reuse on the Mac. Product unchanged (decisions row "PX8 fix task F16e"). pm read the diff: the first-generation assertion is now a `:1` suffix check; the replacement assertion stays exact.

Cherry-picked from the seat copy `dev-px8-16a` (`bc8bcda`, `957e284`, `d579f92`, `ca728b0`); product and test trees equal to the copy.

Loop scope (rule 61): only `anjirlib/core/seat_reports.py` and `tests/test_seat_reports.py` change, so the loop is `test_seat_reports` 30x.

## Gate 16d (head `7e56076`)
- Mac, fresh clone, TMPDIR `/private/tmp/px8-g16d`, `ANJIR_CLAUDE_COMMAND=/Users/user/.local/bin/claude-b` inherited on purpose: `Ran 858 tests in 395.587s`, `OK`; loop 30/30.
- VPS, bundle clone `~/tmp/px8-gate-16d/`: `Ran 858`, `FAILED (errors=1, skipped=2)`; loop 0/30, all on the subtest above (`.devrun/px8/facts/gate-16d/`). pm print in a VPS copy: `cursor-missing: ... has 1 stored report rows for 2049:2955224 but no cursor`. pm APFS probe on the Mac: 0 inode reuses in 6,000 create/replace/unlink cycles.

## Gate 16e (head `698c783`)
- Mac, fresh clone, TMPDIR `/private/tmp/px8-g16e`, same env policy: `Ran 858 tests in 384.635s`, `OK`; `test_seat_reports` 30/30 `rc=0`; `git status` clean; `/private/tmp/anjir` still only `s24`, `s29`; no new `/private/tmp/anjir-*` entry.
- VPS, bundle clone `~/tmp/px8-gate-16e/`, TMPDIR `/tmp/px8-g16e`, no `ANJIR_CLAUDE_COMMAND`: `Ran 858 tests in 434.243s`, `OK (skipped=2)` (same two skips as gate 15); `test_seat_reports` 30/30; OK with fake `ANJIR_CLAUDE_COMMAND`/`ANJIR_DB`/`ANJIR_SEAT_RUN`; `verify_frozen_items.py` `OK: 15 frozen items byte-identical to e0129c1`; `git status` clean; `/tmp/anjir` listing identical before and after.

Next: Task 16 (Mac native acceptance, authorized 04:35) with the driver `.devrun/px8/facts/qa/host_probe.py` sha `42269389…`.
