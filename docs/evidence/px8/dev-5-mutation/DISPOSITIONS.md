# PX8 Task 5 mutation dispositions

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 5 ("Parse VPS traces as four report classes only"),
rows **M14**, **M15** and **M2b**. Process §2.3. Developer seat, this copy, branch `px8`.

## 1. Classification: class (b), no mutmut

`anjirlib/core/seat_reports.py` is **class (b)** by the plan's own table (plan line 339: "detached recorder child
and host trace boundary; M14–M17, M23–M26"), and `tests/test_seat_reports.py` is class (b) too (plan line 347:
"migration/recorder fixture assertions; M1–M3a, M14–M17"). Task 5 changes **no class-(a) module** — not `db.py`,
`seat_runs.py`, `context.py` or `refresh.py` — so the plan's mutmut rule does not apply to this task and **no
mutmut run was made**. The manual table applies, in this copy, one edit at a time.

This is consistent with `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` and the Task 4 equivalent: those
records resolve plan wording ambiguities the same way this task does (one method per counted name, every case
matrix a `subTest`, a private seam instead of an invented parameter, class (b) means manual rows, and `.devrun/`
fact paths are clone-local so the plan's mechanism text is the authority). Choices taken here are listed in
`plan-ambiguities.md` beside this file.

## 2. The counted round

Driver `mutate.py` (committed beside this file), edit list `edits-final.json`, per-edit records
`SUMMARY-final.jsonl`, full per-edit stderr in the worktree under
`.devrun/px8/facts/task-5/mutations/round-5/<edit>.mut.err`.

Procedure per row: save original bytes → assert each anchor occurs exactly once → apply the edit → run
`U test_seat_reports.py` (`"$PY" -B -m unittest discover -s tests -t tests -p test_seat_reports.py`, TMPDIR
outside every git tree) → restore by file write (never `git checkout`) → rerun the identical command → record
both hashes and both exit codes.

**52 independent edits, 52 killed, 0 survived; 52/52 restores byte-identical; 52/52 post-restore reruns exit 0
(`Ran 6 tests`, `OK`).** Every kill names an `AssertionError`/`sqlite3.IntegrityError` line; an import or
environment failure is never counted as a kill (the driver records `failed-no-named-assertion` separately, and
that status occurred twice in the first round — see §4).

Row coverage: M14 (30 edits), M15 (21 edits), M2b (1 edit). Every edit below is a distinct acceptance property
from the plan's rows, one at a time; the counts are edits, not mutation rows.

| Edit | Property under test | mut rc | rerun rc | named assertion lines | result | restore equal |
| --- | --- | --- | --- | --- | --- | --- |
| `M14a-read-opens-are-writes` | flag-only write opens / read-only opens produce no rows | 1 | 0 | 5 | killed | yes |
| `M14b-drop-open-family` | metadata/write family open is a candidate | 1 | 0 | 45 | killed | yes |
| `M14c-drop-openat-family` | metadata/write family openat/openat2 is a candidate | 1 | 0 | 8 | killed | yes |
| `M14d-drop-creat` | metadata/write family creat is a candidate | 1 | 0 | 2 | killed | yes |
| `M14e-drop-mkdir-family` | metadata/write family mkdir/mkdirat is a candidate | 1 | 0 | 9 | killed | yes |
| `M14f-drop-mknodat` | metadata/write family mknodat is a candidate | 1 | 0 | 2 | killed | yes |
| `M14g-drop-unlink-family` | metadata/write family unlink/unlinkat is a candidate | 1 | 0 | 3 | killed | yes |
| `M14h-drop-rmdir` | metadata/write family rmdir is a candidate | 1 | 0 | 2 | killed | yes |
| `M14i-drop-rename-family` | metadata/write family rename* is a candidate | 1 | 0 | 16 | killed | yes |
| `M14j-drop-link-family` | metadata/write family link* is a candidate | 1 | 0 | 5 | killed | yes |
| `M14k-drop-symlink-family` | metadata/write family symlink* is a candidate | 1 | 0 | 5 | killed | yes |
| `M14l-drop-truncate-family` | metadata/write family truncate/ftruncate is a candidate | 1 | 0 | 2 | killed | yes |
| `M14m-drop-ftruncate` | metadata/write family ftruncate is a candidate | 1 | 0 | 2 | killed | yes |
| `M14o-drop-fchmod` | metadata/write family fchmod is a candidate | 1 | 0 | 3 | killed | yes |
| `M14q-drop-fchown` | metadata/write family fchown is a candidate | 1 | 0 | 1 | killed | yes |
| `M14t-drop-fsetxattr` | metadata/write family fsetxattr is a candidate | 1 | 0 | 1 | killed | yes |
| `M14v-drop-fremovexattr` | metadata/write family fremovexattr is a candidate | 1 | 0 | 1 | killed | yes |
| `M14u-drop-removexattr-family` | metadata/write family removexattr/lremovexattr is a candidate | 1 | 0 | 3 | killed | yes |
| `M14w-symlink-target-is-a-write` | symlink link location, not its target text | 1 | 0 | 2 | killed | yes |
| `M14x-omit-second-rename-target` | rename keeps source and destination | 1 | 0 | 8 | killed | yes |
| `M14y-omit-second-link-target` | link keeps source and destination | 1 | 0 | 2 | killed | yes |
| `M14z-misorder-general-before-null-grant` | §10 rule 1 before rule 2 | 1 | 0 | 17 | killed | yes |
| `M14-drop-refusal-EROFS` | EROFS is a refusal result | 1 | 0 | 11 | killed | yes |
| `M14-drop-refusal-EACCES` | EACCES is a refusal result | 1 | 0 | 79 | killed | yes |
| `M14-drop-refusal-EPERM` | EPERM is a refusal result | 1 | 0 | 4 | killed | yes |
| `M14-drop-refusal-EXDEV` | EXDEV is a refusal result | 1 | 0 | 6 | killed | yes |
| `M14-omit-shared-success` | rule 3: one allowed-shared row per shared target | 1 | 0 | 21 | killed | yes |
| `M14-omit-unresolved-success` | rule 4: unresolved success is a row | 1 | 0 | 5 | killed | yes |
| `M14-store-own-success` | rule 5: own success is omitted, silently | 1 | 0 | 1 | killed | yes |
| `M14-store-other-error-success` | other errors are omitted | 1 | 0 | 1 | killed | yes |
| `M15a-ignore-chdir-and-fchdir` | successful chdir/fchdir update the tracked cwd | 1 | 0 | 8 | killed | yes |
| `M15b-ignore-fchdir-only` | successful fchdir updates the tracked cwd | 1 | 0 | 1 | killed | yes |
| `M15c-update-cwd-on-failure` | a failed cwd change does not update the cwd | 1 | 0 | 1 | killed | yes |
| `M15d-ignore-inheritance` | fork/vfork/clone children inherit the cwd | 1 | 0 | 5 | killed | yes |
| `M15e-drop-unfinished-resumed` | unfinished/resumed fragments are reassembled | 1 | 0 | 2 | killed | yes |
| `M15f-drop-pid-separation` | interleaved pid prefixes keep per-pid state | 1 | 0 | 124 | killed | yes |
| `M15g-guess-truncated-path` | a truncated path stays raw and unresolved | 1 | 0 | 4 | killed | yes |
| `M15h-retain-control` | control paths are excluded before classification | 1 | 0 | 3 | killed | yes |
| `M15i-omit-target-index` | source key carries run, offset and target index | 1 | 0 | 3 | killed | yes |
| `M15j-ignore-dirfd-base` | an annotated dirfd decides the base directory | 1 | 0 | 1 | killed | yes |
| `M15k-ignore-fd-annotation` | a `-y` descriptor annotation resolves fd-only calls | 1 | 0 | 6 | killed | yes |
| `M15l-drop-fd-registration` | an earlier open registers its descriptor path | 1 | 0 | 1 | killed | yes |
| `M15m-drop-clone-fs-diagnostic` | CLONE_FS is reported as a limitation | 1 | 0 | 2 | killed | yes |
| `M15n-prefix-match-grants` | grants match a directory and its descendants only | 1 | 0 | 1 | killed | yes |
| `M15o-pattern-star-crosses-slash` | a pattern's `*` never crosses a slash | 1 | 0 | 1 | killed | yes |
| `M15p-name-process-on-failed-execve` | only a successful execve names the process | 1 | 0 | 1 | killed | yes |
| `M15q-ingestion-time-only` | a `-tt` syscall timestamp is preserved | 1 | 0 | 1 | killed | yes |
| `M15r-drop-raw-args` | detail retains the raw printed arguments | 1 | 0 | 1 | killed | yes |
| `M15s-count-not-one` | each report row counts one event | 1 | 0 | 36 | killed | yes |
| `M15t-silent-missing-trace` | a missing trace is an explicit report warning | 1 | 0 | 1 | killed | yes |
| `M15u-silent-unreadable-trace` | an unreadable trace is an explicit report warning | 1 | 0 | 1 | killed | yes |
| `M2b-insert-not-ignore` | INSERT OR IGNORE retry idempotence by source key | 1 | 0 | 1 | killed | yes |

## 3. Row-to-edit coverage

| Plan row | Independent edits | Result |
| --- | --- | --- |
| M2b (retry idempotence by source key) | `M2b-insert-not-ignore` | 1/1 killed |
| M14 (candidate set, families, targets, precedence, errno, successes) | `M14a`–`M14z`, the four `M14-drop-refusal-*`, `M14-omit-shared-success`, `M14-omit-unresolved-success`, `M14-store-own-success`, `M14-store-other-error-success` (30) | 30/30 killed |
| M15 (cwd, inheritance, interleaving, truncated/raw, control, per-target source key) | `M15a`–`M15u` (21) | 21/21 killed |

Not mutated, with the reason recorded rather than silently skipped:

- **Control exclusion is `M15h-retain-control` only.** The plan's M15 says "retain ctl"; one edit removes the
  pre-classification control filter, and the control matrix (ctl success, ctl refusal, ctl sentinel refusal, ctl
  mkdir, ctl-before-null-grant) fails on it. A second edit for the same property would be redundant.
- **`M14-*` family removals are 24 independent edits** (each `_TARGETS` family line, each `_FD_TARGETS` member,
  plus the `open`/`openat`/`openat2`/`creat` write-open entries). No combined "drop every family" edit is counted,
  because the plan asks for each family independently.
- **`count` and `late`** have exactly one producer each in this task (`count: 1`, `late: 0`); `M15s-count-not-one`
  covers `count`. `late` is a Task 6 property (late ingestion) and is not produced by a trace parse; its one
  mutation site is not yet reachable, so no edit is claimed here.
- **`project_id`/`run_id` plumbing** is covered by the idempotence and interleaving source-key assertions rather
  than by a separate mutant: removing either leaves the `INSERT` with a NULL, which the §11 NOT NULL constraints
  reject inside the same test (`sqlite3.IntegrityError`).

## 4. Survivors in earlier rounds (retained, not counted)

| Round | Edit | Result | Disposition |
| --- | --- | --- | --- |
| round-1 | `M14-omit-unresolved-success` | error, not a named assertion | a **carrier gap**: the rule-4 removal made a later `None` path reach `startswith`, so the failure was an `AttributeError`. Fixed in the product (`all(t[1] is not None ...)`) and the carrier still asserts rule 4. Re-run in round-2 → killed. |
| round-1 | `M15r-drop-raw-args` | error, not a named assertion | a **carrier gap**: `IndexError` instead of a named assertion. The carrier now asserts `detail["raw_args"]` exists before indexing it. Re-run in round-2 → killed. |
| round-2 | `M15t-silent-missing-trace` | `failed-no-named-assertion` (IndentationError: the edit left a continuation line) | a **malformed edit**, not a survivor: the replacement removed the first line of a two-line return. Rewritten as a whole-statement replacement in `edits-3.json`. |
| round-2 | `M15u-silent-unreadable-trace` | same IndentationError | same fix. |
| round-3 (subset) | `M15t-silent-missing-trace` | **SURVIVED** (`mut_rc=0`) | a real **carrier gap**: no case covered the "no trace path at all" branch, only the unreadable-file branch. The new `no-trace-path` subtest in `test_trace_interleaving` covers it. round-4 subset → killed; counted in round-5. |
| round-4 (subset) | both trace-warning edits | killed | the two edits that fixed round-3, retained as `SUMMARY-round4-subset.jsonl`. |

Round 5 is the counted round; rounds 1–4 are retained and not counted.

## 5. Idempotence (the plan's "same trace twice" check)

`test_trace_interleaving` / `_ingest_idempotence` writes a four-line literal trace (one `denied`, two
`allowed-shared` targets of one `renameat2`, one `expected-denied`, one `unresolved`) and calls
`ingest_trace` twice on one ledger: `5` rows after the first call, `5` after the second, `COUNT(DISTINCT
source_key) = 5`, and the class multiset unchanged. `M2b-insert-not-ignore` removes the `OR IGNORE` and that
assertion fails (`sqlite3.IntegrityError: UNIQUE constraint failed: seat_write_reports.source_key`).

## 6. Runtime roots

Every run in this round used a ledger below this test's `tempfile` directory (which honours the brief's
`TMPDIR`) and no other filesystem write: the parser never opens a path, and `ingest_trace` only reads the named
trace fixture. `docs/evidence/px8/dev-5-mutation/anjir-checks.txt` records the `/private/tmp/anjir`,
`/private/tmp/anjir-ctl` and direct-`/private/tmp` check after the round.

## 7. The same round on the committed tree

After commit `4a1fa9a`, the identical edit list (`edits-final.json`) was re-run against the committed tree, so the
evidence does not rest on an uncommitted working copy: **52 edits, 52 killed, 52/52 byte-identical restores, 52/52
reruns `OK`** (`SUMMARY-committed-tree.jsonl`; raw per-edit stderr under
`.devrun/px8/facts/task-5/mutations/round-6/`). No file changed in that round (`git status --short` still shows
only the seat's own uncommitted `BRIEF.md`), which is the restore check at tree level.

`anjir-checks-postcommit.txt` is the `/private/tmp` check repeated after that round: `/private/tmp/anjir` still has
**0** entries newer than this run's start, its 617-path listing hash is unchanged (`2cb8d190…`),
`/private/tmp/anjir-ctl` is still absent, and the one direct `/private/tmp` child with a later birth time is
`/private/tmp/zeb_def_ipc_72767`, a **socket** created at 03:58:25Z by the host's own `zeb` IPC (the same family as
the ~500 pre-existing `zeb_def_ipc_*` sockets, and not connected to this seat: no lsof holder, and this module
opens no socket). Recorded rather than claimed as ours.
