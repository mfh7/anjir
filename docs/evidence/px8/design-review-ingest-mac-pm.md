# PX8 PM design review — `ingest_mac` source identity and cursor recovery (docs/process.md §2.2)

- Date: 2026-10-22 12:15 WIB. PM seat (session 0108e6cd, `claude-opus-5-5`).
- Component: Mac report ingestion, `anjirlib/core/seat_reports.py` `ingest_mac`. This covers source key, generation and cursor recovery.
- Blocking rounds on this component:
  1. Driver code review round 3, finding 4 (Opus, `.devrun/px8/facts/qa/cr-3-opus-driver.md`): a pass-relative `source_key` duplicates a row after rollback. It was fixed as F16a (`ef9d04f`); the F16a review was OK with 5 minor findings.
  2. F16b code review (Sol `r-e0e539def748`, `.devrun/px8/facts/qa/cr-16b-sol.md`) on `bc8bcda`:
     - finding 1 (blocking): payload dedup drops distinguishable events
     - finding 2 (blocking): retries after a deleted cursor still duplicate rows and inflate counts
     - finding 3 (major): full-ledger scan per event under `BEGIN IMMEDIATE`

## Facts (PM check in the review copy at `bc8bcda`)

- The cursor row (`seat_recorder_cursors`) is read and written inside the same `BEGIN IMMEDIATE` transaction that inserts the report rows (`seat_reports.py:983-998`). A failure rolls both back.
- No product code deletes a cursor row. A repository-wide search finds `DELETE FROM seat_recorder_cursors` only in `tests/test_seat_reports.py:1700, :1772, :1775`.
- So a ledger that holds `:mac:` rows for a device:inode but no cursor for that source is reachable only by outside intervention: manual deletion, or a partial copy of tables. It is not reachable through any product path.

## Shared invariant

Without a cursor, the stored data cannot tell "same bytes, cursor lost" apart from "truncated and replaced, cursor lost". F16b tried to infer it from report payloads, and the review shows that this inference drops real events and still duplicates others. No inference from report columns can satisfy "never drop" and "never duplicate" at once.

## Alternatives

| Option | What it does | Pros | Cons |
| --- | --- | --- | --- |
| A. Fail closed on a lost cursor (selected) | A missing cursor with stored `:mac:` rows for that device:inode is refused: rollback, named warning, no rows, cursor not created. With no stored rows, it is the normal first ingest. | Never drops, never duplicates. Small code (removes the payload dedup and the generation scan, so finding 3 goes too). Bytes stay in the stream for a later run. | A manual cursor deletion stops Mac report ingestion for that source until the operator restores the cursor or clears the source's rows. This is loud, by warning on every pass. |
| B. Durable source identity (the review's fix direction) | Store traceID/machTimestamp/processID, generation and offset per occurrence, indexed, and reconcile on recovery | Recovers automatically | Schema change and a new reconciliation algorithm inside an unreleased slice, for a state no product path reaches. It is the patch-on-patch pattern §2.2 exists to stop. |
| C. F16a behavior (reuse the base generation) | Keep as it was | No code | Probe 7: a truncation plus a deleted cursor silently drops events. |

## Selected approach (A) and reason

A removes the ambiguity instead of guessing. It matches the fail-closed rule for state the product cannot interpret, and the retry contract (disposition 1: rollback to a committed cursor or byte 0) does not need cursor deletion.

## Required change (fix task F16c)

1. Revert the F16b payload dedup (`_mac_row_already_recorded`) and the missing-cursor generation allocation (`_next_unseen_mac_generation`).
2. In `ingest_mac`, when the cursor is missing and the ledger has any `:mac:` row whose key carries this device:inode, do all of the following:
   - roll back;
   - return the warning `cursor-missing: <source> has <n> stored report rows for <device>:<inode> but no cursor; no rows ingested. Restore the cursor or remove this source's rows. This is a report warning, not an enforcement or completion verdict.`;
   - insert nothing and create no cursor.

   With no such row, it is the first ingest, as today.
3. Tests, inside existing methods so the suite stays at 858:
   - the retry-idempotence helper uses rollback to byte 0 instead of cursor deletion, and asserts an identical row set and counts;
   - a cursor deleted with unchanged bytes is refused with the warning, and the ledger is unchanged;
   - a cursor deleted after a truncation is refused with the warning, and the ledger is unchanged;
   - a missing cursor on an empty ledger ingests normally;
   - the F16b finding-5 exact-key rewrite stays.
4. Mutations:
   - drop the refusal, so the deleted-cursor subtests fail;
   - count rows of any device:inode instead of this one, so the first-ingest subtest on a ledger holding another stream fails.

## Verifier

- Code review by a model other than the developer and other than Claude. The recorder rule `claude-after-ok` applies to this phase: Sol reviewed F16b, so the reviewer is Sol unless the developer is Sol.
- Then the Mac gate suite in a fresh clone, and the VPS gate.

## Cap status

This is the §2.2 design review. Another blocking round on `ingest_mac` goes to the user with this record.
