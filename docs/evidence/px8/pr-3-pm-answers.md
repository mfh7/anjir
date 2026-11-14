# PX8 plan review round 3 and Task 1 dry run 3: pm answers (2026-10-18, written 20:47 WIB)

Plan revision 3 `50ecda4` (Sol, run `r-f19efcb960d5`, sha256 `e854d783…fcf6`).

## Plan review round 3 (Kimi K3, `kenari/kimi-k3`, seat `plan-review`, run `r-44774e0f0540`, 885 s)

Report `pr-3-kimi.md`, verdict `OK`, minors 1-4. Sonnet was refused by the `seat-run` guard `claude-two-blocks` (r-f97ba32dc91e, r-ce1ec26d5d24); no override; Kimi K3 is the user's choice for non-Claude review seats (§2.22 rule 54). Author Sol differs. All round-2 findings 1-14 resolved per the report.

1. **Minor, accepted, merged with dry-run F5 below.** The Task 8 key `pytest_add_cli_args` is unmeasured (`docs/decisions.md:133` records `pytest_add_cli_args_test_selection` not limiting stats in 3.8.0); the plan names a measured selection form or keeps `tests_dir`.
2. **Minor, accepted.** Restate the socket budget: production area 42 bytes (spec §14 prints 43 with the trailing slash); the TMPDIR cap of 43 keeps fixtures at or under it; same fix in Task 10.
3. **Minor, accepted.** Add `U test_seat_runs.py` to Task 8's final step.
4. **Minor, accepted.** Name `report_text` (`seat_runs.py:192`) in Task 1's function list.

## Task 1 dry run 3 (DeepSeek V4.1 Flash, seat `developer-standard`, run `r-c0ec530134b5`, 8432 s)

Report `dr-3-deepseek.md`, verdict `blocking` (F5), F5 and F6 major, F1-F4 and F7-F15 minor. Raw outputs `.devrun/px8/facts/dr-3/dry/`. Measured: input hash matches revision 3; baseline 818 OK; after Task 1 820 OK; all dry-run-2 findings F1-F12 resolved (report §2).

Containment after the run (`find` since `dsf-dr3.start`): `/private/tmp/survivors.txt` written by this run (path in the seat's Pi session log) — a breach of the brief's "work only in this copy and that TMPDIR"; moved to `~/.Trash/anjir-cleanup-2026-10-18/survivors.txt-dsf-dr3`. Repeat of §2.22 rules 1/21/26 (seat writes outside the copy); PX8 is the fix. `/private/tmp/abapfs-h*` and `/private/tmp/perfcount/` are in no seat log: other owners, untouched.

- **F5 blocking, accepted; change of direction (rule 49, second blocking dry-run round on the mutmut procedure after dr-2 F4).** (a) `handoffs.py` and `outbox.py` move from class (a) to class (b): their stats collection fails because the frozen structural tests reject `mutmut.mutation.trampoline` as an import of the mutated module (`test_f10_import_and_callback_binding`, `test_f9_import_direction_and_facade_routes`); this is the stats-step failure §2.3 accepts for (b) (plan round 1 answer 6); Task 11 carries manual mutation rows for them. (b) The stats-only preflight accepts exit 1 with `Filtered for specific mutants, but nothing matches` when `mutants/mutmut-stats.json` exists and is non-empty (measured for `context.py`, `refresh.py`). (c) Review finding 1: the Task 8 selection uses a form measured in a dry run, or `tests_dir`.
- **F6 major, accepted.** State that `guard_rules`'s PM case is unobservable by construction (PM rows live on slice `''`; `guard_rules` filters `WHERE slice=?`) and is carried by the predicate's own unit assertion plus the three slice-agnostic readers; M3a names its refusal and null-kind carriers only. No PM row on the slice under test (that is not the spec's PM shape).
- **F8 minor, accepted.** The base run uses only test files that exist on the base; the plan quotes the measured base numbers (db 561/135/256, seat_runs 780/37/36, single carrier).
- **F1-F4, F7, F9-F15 minor, accepted** as written in the report (F15: add `tests/test_occupancy.py` to Task 1's `Files:`; F7: state the ordered position pairs).

Next: plan revision 4 by Sol on review round 3 minors 1-4 and dry-run-3 F1-F15; then a dry run 4 limited to Task 1's changed steps and the mutmut preflight (b), and a delta plan review by Kimi K3.
