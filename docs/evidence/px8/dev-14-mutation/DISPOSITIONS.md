# Task 14 mutation dispositions (process §2.3 class (b); plan rows M25 and M17)

Driver: `mutate.py EDITS.json runs/` — one independent edit at a time, applied to the file named by
`edits.json` (every path is `git ls-files` byte-exact), focused `U` under a 180 s alarm, restore by file write,
SHA-256 byte equality, identical rerun. Raw stdout/stderr/exit for every mutant and test file: `runs/`.
`SUMMARY-manual.jsonl` is the machine record; this table is its human summary.

| id | row | target | property removed/reversed | tests | result | restore byte-equal | rerun |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `M25-cutoff-strict` | M25 | `anjirlib/core/seat_reports.py` | spec §12: the stamp cutoff is inclusive (started_at >= since) | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-omit-project` | M25 | `anjirlib/core/seat_reports.py` | spec §12: rows are selected for this project only | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M25-omit-slice` | M25 | `anjirlib/core/seat_reports.py` | spec §12: rows are selected for this slice only | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M25-exit-precedence` | M25 | `anjirlib/core/seat_reports.py` | spec §12: any active row is 2 even when another row would fail | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-legacy-not-protected` | M25 | `anjirlib/core/seat_reports.py` | spec §11/§12: a legacy kind-NULL row is an executed protected seat | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-command-fails-containment` | M25 | `anjirlib/core/seat_reports.py` | spec §12: a nonzero command exit is not a containment failure | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-count-refusals` | M25 | `anjirlib/core/seat_reports.py` | spec §12: refusal rows never set this exit and are never counted as seats | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-require-nonzero-seats` | M25 | `anjirlib/core/seat_reports.py` | spec §12: zero selected seats is vacuously pass | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-omit-header-field` | M25 | `anjirlib/core/seat_reports.py` | spec §12: the fixed first line carries result=pass\|fail\|error | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M25-omit-marker-field` | M25 | `anjirlib/core/seat_reports.py` | spec §12: marker and peak are always printed | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M25-omit-class-unresolved` | M25 | `anjirlib/core/seat_reports.py` | spec §12: all four class counts are always printed | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M25-omit-escaping` | M25 | `anjirlib/core/seat_reports.py` | spec §12: untrusted paths/processes are JSON-escaped | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-unstable-order` | M25 | `anjirlib/core/seat_reports.py` | spec §12: denied rows are ordered by at,id | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-non-unique-paths` | M25 | `anjirlib/core/seat_reports.py` | spec §12: the count-path arrays are unique and sorted | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-unreadable-stream-fails` | M25 | `anjirlib/core/seat_reports.py` | spec §12: an unavailable stream is a warning, never a verdict | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-unreadable-ledger-passes` | M25 | `anjirlib/core/seat_reports.py` | spec §12: an unreadable ledger is exit 2 | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-omit-schema-check` | M25 | `anjirlib/core/seat_reports.py` | spec §12: a malformed required schema is exit 2 | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-future-stamp-accepted` | M25 | `anjirlib/core/seat_reports.py` | spec §12: a future stamp is exit 2 | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-report-cutoff-strict` | M25 | `anjirlib/core/seat_reports.py` | spec §12: report events are read from the stamp (inclusive) | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-omit-pm-rows` | M25 | `anjirlib/core/seat_reports.py` | spec §12: overlapping PM rows are printed separately | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-omit-refusals` | M25 | `anjirlib/core/seat_reports.py` | spec §12: refusal rows are printed (and never judged) | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-stamp-regular-file` | M25 | `anjirlib/core/seat_reports.py` | spec §12: STAMP must be a regular file | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-stamp-readable` | M25 | `anjirlib/core/seat_reports.py` | spec §12: STAMP must be readable | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-git-root-required` | M25 | `anjirlib/core/seat_reports.py` | spec §12: ROOT must itself be the git worktree root | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-project-required` | M25 | `anjirlib/core/seat_reports.py` | spec §12: an absent project is exit 2 | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-invalid-slice-accepted` | M25 | `anjirlib/core/seat_reports.py` | spec §12: a bad slice is exit 2 | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-root-directory` | M25 | `anjirlib/core/seat_reports.py` | spec §12: ROOT must be a directory | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-run-state-field` | M25 | `anjirlib/core/seat_reports.py` | spec §12: the run line carries state=ended|active | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M17-fail-on-marker` | M17 | `anjirlib/core/seat_reports.py` | spec §12/§9: a missing marker is a report warning, not a verdict | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M17-fail-on-late` | M17 | `anjirlib/core/seat_reports.py` | spec §12: a late denial is a denial of its original run, not a new failure | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M17-omit-peak` | M17 | `anjirlib/core/seat_reports.py` | spec §12: the Mac peak rate is always printed | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M17-omit-late-flag` | M17 | `anjirlib/core/seat_reports.py` | spec §12: a denial row carries late=0|1 | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:killed) | True | OK |
| `M25-cli-stamp-optional` | M25 | `anjirlib/cli/main.py` | spec §12: the parser requires --root, --slice and --stamp | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-cli-after-marker-write` | M25 | `anjirlib/cli/main.py` | spec §12: the query returns before the marker-claiming write path | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |
| `M25-cli-exit-flattened` | M25 | `anjirlib/cli/main.py` | spec §12: the CLI returns exactly the query exit code | test_containment.py, test_seat_reports.py | killed (test_containment.py:killed test_seat_reports.py:SURVIVED) | True | OK |

**35 independent edits, 35 killed, 0 survivors; every restore byte-equal; every unmutated rerun OK.**
Survivors: none. No equivalent-mutant or carry-over disposition is claimed for this task.

## Property coverage per plan row

M25 (query/containment): the inclusive cutoff (`started_at>=`), project and slice selection, exit precedence
(2 over 1 over 0), legacy kind-NULL rows protected, command exit not a containment failure, refusal/PM/foreign
rows excluded from `seats`, zero seats pass, every stable output field (header `result=`, marker/peak, all four
class counts, run `state=`, escaping, sorting, unique count-path arrays), unreadable stream as warning vs
unreadable ledger as exit 2, schema check, stamp regular-file/readable/future rules, git-root ROOT and project
requirement, invalid slice, report cutoff, PM rows printed, refusals printed, and the CLI (`--stamp` required,
before the venv-marker write path, exact exit code preserved).

M17 (report independence): the query ignores marker-missing, keeps late denials as denials of their original run,
always prints the Mac peak rate and each denial's `late=` flag.

## Mistakes during the mutation round (recorded, not hidden)

1. The first driver run wrote per-test stems containing `/`, so it raised `FileNotFoundError` on the first
   mutant after restoring the file. No mutant was left in the tree (`git status` was clean for product files);
   the driver was fixed to use the `-p` basename form.
2. The first run passed `tests/...` paths to the driver's `-p` pattern, so the focused command selected zero
   tests (`rc=5`) and nothing was really killed. Fixed to the basename form; the third run is the evidence and
   the second run's `rc=5` output is retained under `.devrun/px8/dev/` as the record of that mistake.
3. The first complete run left three survivors: report cutoff inclusivity, the CLI exit code, and the CLI's
   position before the marker write. They were real test gaps; the subtests `at=PX8_T0` edge denial,
   `cli-preserves-the-exit-code` and `cli-never-claims-the-venv-marker` were added and the whole table rerun
   with 35/35 kills.
