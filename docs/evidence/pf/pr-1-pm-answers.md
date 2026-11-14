# PF plan review round 1 and Task 1 dry run 1: pm answers (2026-10-18, written 23:44 WIB)

Plan revision 1 `61b688a` (Sol, `r-b19e45eb2bab`, sha256 `995f537d…1745`, 9 tasks, 818 -> 835).

## Plan review round 1 (Kimi K3, seat `plan-review`, run `r-6830d7ead281`, 28.8 min)

Report `pr-1-kimi.md`, verdict `OK`, one minor.

1. **Minor, accepted as a note.** The `kind='executed'` filters in `open_run_counts`/`stale_open_runs` are defense-in-depth (a PF refusal row is ended); the plan says they cover hypothetical open refusal rows, not a reachable state. Dry-run finding 2 below changes how the predicate degrades on legacy ledgers; the note rides on that text.

## Task 1 dry run 1 (DeepSeek V4.1 Flash, seat `developer-standard`)

First run `r-822ca01f2455` (57.9 min) ended on kenari provider errors (502/520, Connection error, 408) without a report; one `-c` resume `r-d7e47fec0b56` (20.8 min) finished it. Report `dr-1-deepseek.md`, verdict `OK` with majors 1-2 and minors 3-10. Measured: after Task 1 `Ran 821 tests`, `OK` (818 + 3, as planned). Containment after both runs: no file outside the copy and its TMPDIR.

- **F1 major, accepted.** `ensure_pf_schema` on every writable connect inside `db.tx` turns every connect into a write-lock acquisition (measured: plain connect `database is locked` after 16.78 s while another connection holds the lock; hook path `timeout=1` fails after 2.05 s; pre-PF 0.000 s). The stage returns before `db.tx` when the ledger is already PF-complete (columns present and the `pf_metadata` row exists) and opens the transaction only when something is missing; add the locked-writer case as an assertion (connect succeeds without waiting when PF-complete).
- **F2 major, accepted.** `db._col` works on a row, not in a SQL `WHERE`. The `kind='executed'` predicate is applied only when `PRAGMA table_info(seat_runs)` shows `kind`, so read-only legacy ledgers (status, roster, doctor findings) keep working; pin it with a pre-PF read-only ledger case in `test_pf_refusals_do_not_count_as_execution` (or the legacy no-rows fixture).
- **F10 minor, accepted with a change of classification.** Task 1's verifier `tests/test_pf_ledger.py` is in-process with a file-backed SQLite ledger: by §2.3 that is class (a) for the modules it verifies. `anjirlib/core/db.py` and `anjirlib/core/seat_runs.py` become class (a) with exact mutmut lines for Task 1 (the same modules are class (a) in the PX8 plan); other modules keep their classification only if their named verifier is not in-process, stated per module with the verifier's reason.
- **F3-F9 minor, accepted** as written in the report (F3: four other PF columns; F4: exact `Refusals: N` block and `## PF refusals` table bytes; F5: `record_pf_attempt` refuses outside a transaction (`conn.in_transaction`), with a test; F6: `messages=[]` for an authorization and the first element for a refusal; any truncation only as the spec fixes it; F7: name the retained assertion that a refusal log stays a `run-log` context pointer; F8: re-record the anchors from this tree; F9: `tests/test_seat_actor.py` strips the PF columns from its legacy construction too and joins Task 1's file list).

Next: plan revision 2 by Sol on these answers; then a Task 1 dry run 2 limited to the changed steps (F1, F2, F5, F9, and the mutmut lines for `db.py`/`seat_runs.py`) and a delta plan review by Kimi K3.
