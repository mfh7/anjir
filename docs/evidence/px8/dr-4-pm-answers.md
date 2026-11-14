# PX8 Task 1 dry run 4 and plan review round 4: pm answers (2026-10-18, written 22:12 WIB)

Plan revision 4 `36a0bf9` (Sol). Plan review round 4 delta (Kimi K3, `r-258814f19f44`, `113a096`): `OK`, one minor.

## Plan review round 4 minor (line 324): accepted

The stats-only preflight checks that `mutants/mutmut-stats.json` exists and is nonempty; it does not assert its content.

## Task 1 dry run 4 (DeepSeek V4.1 Flash, seat `developer-standard`, run `r-896bf1e8d941`, 71.2 min)

Report `dr-4-deepseek.md`, verdict `blocking` (F1, F2, F8), F1 and F8 major, F2-F7 and F9-F15 minor. Measured: input hash matches revision 4; all dry-run-3 findings F1-F15 resolved (report §2); after Task 1 `Ran 820 tests`, `OK` (818 + 2, as planned); frozen items byte-identical; 32 manual Task-1 mutations, 32 killed. Containment after the run (`find` since `dsf-dr-px8-4.start`): no file outside the copy and its TMPDIR.

- **F1 major, accepted.** The concurrent-first-connect subtest names the release condition, not only the barrier: the second connector is released only after the holder has recorded `begin-acquired`. Anything else orders entry, not acquisition, and is scheduler luck against correct code (measured `AssertionError: 2 not greater than 10`).
- **F2 minor, accepted.** The concurrent subtest runs before the double-connect matrix, and its event-order assertions precede its schema/row assertions, so a removed `COMMIT` or `BEGIN IMMEDIATE` fails the named lock assertion.
- **F8 major, accepted; third blocking dry-run round on the mutmut procedure (rule 49, after dr-2 F4 and dr-3 F5).** Decision: (a) kill the two survivors that guard real behavior with named fixtures: `_has_kind` on a ledger without a `seat_runs` table returns `False` (`seat_runs.x__has_kind__mutmut_10`); an exception raised inside the connect lock block (a test stub for `_apply_schema` that raises) rolls back: no partial schema, the lock is released, a later connect succeeds (`db.x_connect__mutmut_82/83`). (b) A new-code survivor that no production caller can reach (`seat_runs.x__executed__mutmut_4`: `_executed` is only called with its default alias) is carried with its `mutmut show` diff and a reachability argument backed by a caller search; this is the only carry class, and it does not cover reachable handlers.
  Change-of-direction alternative weighed (rule 49): drop mutmut for Task 1's `db.py`/`seat_runs.py` and rely on the manual rows only. Effort saved: about 1 h of mutmut per dry run. Rejected: the procedure now runs end to end with measured counts, the 32 manual edits are all killed, and the four survivors are cheap to settle; dropping mutmut would lose the broad coverage the §2.3 order exists for. A fourth blocking round on this component stops the reviews and goes to the user with time against the estimate.
- **F9 minor, accepted.** The quoted Task-1 counts are labelled dry-run-3 measurements; the revision-5 rerun supersedes them (dry run 4 measured db 579/181/142/256, seat_runs 784/741/39/4).
- **F3-F7, F10-F15 minor, accepted** as written in the report (F3: removing a new table is one edit together with its index; F4: the wrapper forwards assignments with `object.__setattr__` and names the F9 scanner interaction; F5: the roster subcase seeds relative to `time.time()`; F6: name `sqlite_autoindex_seat_write_reports_1`; F7: the two DEFAULT columns are asserted with stringified defaults; F14: the `Files:` anchor names the insert point only, not a range that spans journal-mode and checkpoint; F10-F13, F15 are pointers, state the reading where the report shows ambiguity).

Next: plan revision 5 by Sol on review round 4's minor and dry-run-4 F1-F15; then a dry run 5 limited to Task 1's changed steps (F1-F5, F8 fixtures and carry), and a delta plan review by Kimi K3.
