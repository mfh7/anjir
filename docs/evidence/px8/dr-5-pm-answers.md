# PX8 dry run 5 and plan review round 5: pm answers (2026-10-19, written 05:05 WIB)

Plan revision 5 `9c7e2f3` (Sol, `r-6459d4ccbe45`). Dry run 5 `r-fdac9b2b00f5` (DeepSeek V4.1 Flash, 118.6 min) `blocking` F1/F2, minors F3-F9. Plan review round 5 delta (Kimi K3, `r-d69d6ba2b63e`) `OK`, minors 1-2.

## Direction change (pm decision, 05:00 WIB)

No plan revision 6 and no dry run 6. The dry-run-5 implementation (820 tests OK, saved as `.devrun/px8/dr5-patch/`, base `9c7e2f3`, `git apply --check` clean) becomes the start of development Task 1, as quota-lib did (user 00:03 "b"). The answers below are applied in code with TDD by the developer seat; where they contradict plan revision 5 text, these answers govern Task 1. Gate for Task 1: code review (Kimi K3) of the Task 1 diff plus the mutation evidence. Basis: §2.22 rule 49 (second blocking round on the concurrency subtest needs a change of direction); five dry runs of Task 1 used 428 seat-run minutes and their code was discarded each time; PX8 used 650 seat-run minutes against the 2026-10-17 estimate of 10-16 h for the whole slice.

## Dry run 5

- **F1 major, accepted.** The concurrency fixture is a full historical v2 ledger: the 18-column `seat_runs` DDL plus the historical `projects` and `sessions` tables. The subtest asserts `holder_wait_fired` (the holder observed the release condition within its bounded wait), so the release rule is observable; the expired-wait path must not be reachable on the fixture.
- **F2 major, accepted.** Add M1 edit "release the second connector from its own begin-entry instead of the holder-locked event" with the named assertion "holder never observed the second connector's begin-entry", on the F1 fixture. Kill must be deterministic: 10 runs, 10 kills, recorded.
- **F3 minor, accepted.** `db.py:288-301` (`_apply_schema`) is read-only for Task 1.
- **F4 minor, accepted.** Declaration grammar is `roster.py:22-23,61-128`; `193,202` stay for the clock.
- **F5 minor, accepted.** The two M1a "replace its SQL" edits are killed by the raised substitute error; record them so.
- **F6 minor, accepted.** The fallback is the named private helper `seat_runs._executed(conn, alias='') -> str` (dry run 5 already has it); keep the name.
- **F7 minor, note.** Task-1 mutmut counts are re-measured on the final Task 1 code; plan numbers are not targets.
- **F8 minor, accepted.** The prose in `dr-4-deepseek.md` §5/F8 is the retained evidence for the `site removed` row.
- **F9 minor, accepted.** An edit is killed when the run contains a named assertion for the property; fixture errors caused by the mutation may precede it.

## Plan review round 5

1. **Minor, accepted.** The carry-class caller search accepts `rg` exit 1 (no match) as a result, and helpers are named by role.
2. **Minor, note.** Plan line 60 cites the dry-run-3 count; superseded by F7.
