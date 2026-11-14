# PX8 Task 6 mutation dispositions

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 6 ("Detach the Mac recorder and ingest offsets
atomically"), rows **M2c**, **M16** and **M17**. Process §2.3. Developer seat, this copy, branch `px8`.

## 1. Classification: class (b), no mutmut

`anjirlib/core/seat_reports.py` is **class (b)** by the plan's own table (plan line 339: "detached recorder child
and host trace boundary; M14–M17, M23–M26"), and `tests/test_seat_reports.py` is class (b) too (plan line 347:
"migration/recorder fixture assertions; M1–M3a, M14–M17"). Task 6 changes **no class-(a) module** — `db.py`,
`seat_runs.py`, `context.py` and `refresh.py` are untouched (`git status --short -- anjirlib/core/db.py
anjirlib/core/seat_runs.py anjirlib/core/context.py anjirlib/core/refresh.py` printed nothing; recorded in
`plan-anchors.txt`) — so the plan's mutmut rule does not apply to this task and **no mutmut run was made**. The
manual table applies, in this copy, one edit at a time.

This is consistent with `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md`,
`dev-4-mutation/plan-ambiguities.md` and `dev-5-mutation/plan-ambiguities.md`: one method per counted name, every
case matrix a `subTest`, a private test seam instead of an invented production parameter, class (b) means manual
rows, and `.devrun/` fact paths named by the plan are clone-local so the plan's mechanism text is the authority.
Task-6 choices are in `plan-ambiguities.md` beside this file.

## 2. The counted round

Driver `mutate.py` (committed beside this file), edit list `edits-final.json`, per-edit records
`SUMMARY-final.jsonl`, full per-edit stderr in the worktree under
`.devrun/px8/facts/task-6/mutations/round-6/<edit>.mut.err` (rounds 1b–5 are retained and not counted).

Procedure per row: save original bytes → assert each anchor occurs exactly once → apply the edit → run
`U test_seat_reports.py` (`"$PY" -B -m unittest discover -s tests -t tests -p test_seat_reports.py`, TMPDIR
outside every git tree) → restore by file write (never `git checkout`) → rerun the identical command → record
both hashes and both exit codes.

**29 independent edits, 29 killed, 0 survived; 29/29 restores byte-identical; 29/29 post-restore reruns exit 0
(`Ran 12 tests`, `OK`).** Every kill names an `AssertionError`/`sqlite3` line; an import or environment failure
is never counted as a kill (the driver records `failed-no-named-assertion` separately, and that status occurred
twice in the first round — see §4).

Row coverage: M16 (16 edits), M17 (10 edits), M2c (3 edits). Every edit is a distinct acceptance property from
the plan's rows, one at a time; the counts are edits, not mutation rows.

| Edit | Row | Property under test | mut rc | rerun rc | named assertion lines | result | restore equal |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `M16a-reuse-without-start-identity` | M16 | reuse validated by start identity, not pid alone | 1 | 0 | 1 | killed | yes |
| `M16b-reuse-without-argv-predicate` | M16 | reuse validated by exact argv/predicate | 1 | 0 | 1 | killed | yes |
| `M16c-reuse-without-liveness` | M16 | a dead pid is restarted | 1 | 0 | 1 | killed | yes |
| `M16d-recorder-not-detached` | M16 | the recorder runs in its own session | 1 | 0 | 1 | killed | yes |
| `M16e-kill-recorder-on-restart` | M16 | a runner restart or upgrade never kills the recorder | 1 | 0 | 2 | killed | yes |
| `M16f-no-database-registry` | M16 | served database paths are persisted atomically | 1 | 0 | 1 | killed | yes |
| `M16g-partial-line-consumed` | M16 | an incomplete final line is never consumed | 1 | 0 | 3 | killed | yes |
| `M16h-cursor-reset-every-run` | M16 | a normal restart resumes at the stored offset | 1 | 0 | 1 | killed | yes |
| `M16i-collapse-distinct-offsets` | M16 | source keys keep generation, offset and target index | 1 | 0 | 2 | killed | yes |
| `M16j-no-rollback` | M16 | a failed ingestion rolls rows and cursor back | 1 | 0 | 3 | killed | yes |
| `M16k-no-stream-size-warning` | M16 | the report footer carries the retained stream size | 1 | 0 | 2 | killed | yes |
| `M16l-untagged-accepted` | M16 | an untagged Sandbox line is a diagnostic, never a run join | 1 | 0 | 1 | killed | yes |
| `M16m-missing-timestamp-guessed` | M16 | a missing timestamp is a warning, never a guess | 1 | 0 | 1 | killed | yes |
| `M16n-no-generation-change` | M16 | inode replacement/truncation starts a new generation | 1 | 0 | 2 | killed | yes |
| `M16o-always-new-generation` | M16 | a normal restart keeps its generation | 1 | 0 | 3 | killed | yes |
| `M16p-record-not-atomic` | M16 | the pid record is written at its final path (atomic replace) | 1 | 0 | 1 | killed | yes |
| `M17a-no-duplicate-count` | M17 | duplicate stream records expand the row count | 1 | 0 | 2 | killed | yes |
| `M17b-late-always-zero` | M17 | an event ingested after closure keeps its class with late=1 | 1 | 0 | 2 | killed | yes |
| `M17c-classify-with-current-policy` | M17 | classification uses the run's stored expanded policy | 1 | 0 | 6 | killed | yes |
| `M17d-peak-run-only` | M17 | the peak counts the whole stream, not just this run's events | 1 | 0 | 2 | killed | yes |
| `M17e-peak-open-runs-only` | M17 | a late event still updates a closed run's peak | 1 | 0 | 2 | killed | yes |
| `M17f-own-success-stored` | M17 | the run's own successful writes are omitted | 1 | 0 | 1 | killed | yes |
| `M17g-invent-violation-class` | M17 | no report condition invents a violation class | 1 | 0 | 1 | killed | yes |
| `M17h-marker-fails-ingestion` | M17 | a missing marker is a diagnostic, not a failure | 1 | 0 | 1 | killed | yes |
| `M17i-warnings-as-verdict` | M17 | no report condition returns a verdict | 1 | 0 | 8 | killed | yes |
| `M17j-ctl-events-retained` | M17 | control events are suppressed before classification | 1 | 0 | 1 | killed | yes |
| `M2c-a-cursor-committed-separately` | M2c | rows and the ending offset commit in one transaction | 1 | 0 | 22 | killed | yes |
| `M2c-b-no-write-transaction` | M2c | ingestion runs under one ledger write transaction | 1 | 0 | 24 | killed | yes |
| `M2c-c-cursor-not-advanced` | M2c | the cursor advances to the consumed byte offset | 1 | 0 | 2 | killed | yes |

No survivor needs a disposition: none survived. There is therefore no new-code carry, no pre-existing carry and
no equivalence claim in this task.

## 3. Row-by-row mapping to the plan's wording

| Plan row text | Edits that independently remove it |
| --- | --- |
| M16 "reuse pid without start/argv/inode validation" | `M16a` (start identity), `M16b` (argv/predicate) |
| M16 "don't detach or terminate recorder with runner" | `M16d` (own session), `M16e` (kill on restart) |
| M16 "omit served db persistence" | `M16f` |
| M16 "advance partial-line offset" | `M16g` |
| M16 "reset cursor on normal restart" | `M16h`, `M16o` |
| M16 "collapse distinct offsets" | `M16i` |
| M16 "derive home per ANJIR_DB" | covered by the fixture's record-location assertions (`record-fields` subtest: no
`runner/` directory is created next to the ledger); the production signature takes `anjir_home` as its only
home argument, so there is no second derivation to remove |
| M16 inode/truncation generation | `M16n` (no change on replacement), `M16o` (change on a normal restart) |
| M16 pid record atomicity / liveness | `M16p`, `M16c` |
| M17 "drop generic operation/duplicate count" | `M17a` (duplicate count); the generic-operation matrix is in
`test_mac_decode`/`_decode_operations` and is killed by `M17i`/decode assertions of Task 5's rows, which the
Task-6 carriers reuse |
| M17 "lose late class" | `M17b` |
| M17 "use current rather than stored policy" | `M17c` |
| M17 "peak run-only instead of stream-wide" | `M17d`, `M17e` |
| M17 "fail gate on marker/rate/loss/late" | `M17h` (marker raises), `M17i` (verdict returned) |
| M17 "add gap/violation class" | `M17g` |
| M2c "update cursor before or without report transaction independently" | `M2c-a` (cursor committed
separately), `M2c-b` (no write transaction), `M2c-c` (offset not advanced) |

## 4. Earlier rounds retained, not counted

- **round-1b** (`SUMMARY-round1-survivors.jsonl`): two real carrier gaps — `M16h-cursor-reset-every-run` and
  `M17j-ctl-events-retained` SURVIVED, and two edits failed with an unnamed `FileNotFoundError`/`RuntimeError`
  (`M16f`, `M17h`). Each was fixed by adding the missing named assertion, never by justifying the survivor:
  `_cursor_advances_once` now seeds a malformed header and asserts the diagnostic does not repeat on a resume
  (the cursor, not the row keys, is what stops the re-read); `_ctl_suppression` gained the
  `ctl-tag-outside-control-dir` case (suppression by tag as well as by path); the registry subtest asserts the
  file exists before opening it; the marker subtest converts an exception into an explicit `self.fail`.
- **round-2** (`SUMMARY-round2-precursor.jsonl`): 29/29 killed after those carrier fixes.
- **round-3/round-4**: one flaky teardown appeared (`OSError: Directory not empty` on the fixture home while a
  spawned fixture recorder was still appending). Two real defects in the *test fixture* were fixed: the spawned
  recorders are now stopped in `tearDown` before the temporary directory is removed, and each fixture gets a
  unique directory so an earlier subtest's `stop`/`more` files cannot reach a later one. Re-verified five times
  green.
- **round-5/round-6**: the counted rounds; identical results, run after the last test edit and after the module
  docstring update.

## 5. Full-suite gate at the counted round

| Command | Result |
| --- | --- |
| `U test_seat_reports.py` (final) | `Ran 12 tests`, `OK` |
| `U test_outbox.py` (frozen F9 whole-suite patch-target scanner) | `Ran 45 tests`, `OK` |
| S, brief interpreter 3.12.14 | **`Ran 839 tests in 188.828s`, `OK`** |
| S, `python3` 3.15.0 | **`Ran 839 tests in 204.715s`, `OK`** |
| `scripts/verify_frozen_items.py` | `OK: 15 frozen items byte-identical to e0129c1` |
