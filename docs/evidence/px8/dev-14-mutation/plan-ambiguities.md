# Task 14 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 14 (plan lines 222–231). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §12 (binding output and exit precedence), with
**R1, R12, R13** and **AC1, AC7, AC8, AC9**. These choices are additive and stay consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-13-mutation/plan-ambiguities.md`; nothing here
re-opens an earlier choice. In particular Task 2's policy compiler/`runtime_roots`, Task 3/4's
`self_test`/completion seams, Task 5's parser, Task 6's recorder and Task 1's ledger/`_executed` reader
fallback are consumed unchanged, and Task 13's `scripts/install.sh`/wrapper decisions are untouched.

Every plan file:line anchor this task cites was **re-recorded from this tree** at `23f64e3` (Tasks 1–13
changed the line numbers the plan carries). The re-recorded anchors and the commands that produced them are in
`anchors.txt`; the plan's own Task-14 block and the two mutation rows that apply (M25, M17) are quoted there.
Two anchor observations are recorded rather than silently assumed:

- The plan's Task-14 block binds the three carriers by **method name**, not by line. In this tree they are
  `tests/test_containment.py:95` (`test_clean_tree_exits_0_with_no_output`), `:100`
  (`test_non_directory_inputs_exit_2`) and `:139` (`test_root_and_scratch_descendants_are_allowed`), all still
  discovered in `TestContainmentBehavior`; the re-recorded numbers are in `anchors.txt`.
- The plan's `docs/plans/2026-10-18-anjir-px8.md:324` mutation-anchor citation ("from the class (a) mutmut
  table and the manual M-row table") is the **procedure** paragraph at `:324`; the M-row table itself starts at
  `:380` and the two rows that apply to Task 14 are M25 at `:392` and M17 at `:384`. The class-(b) table rows for
  the three changed files are `:339` (`core/seat_reports.py`), `:343` (`cli/main.py`) and `:354`
  (`tests/test_containment.py, test_gate.py`). The rows quoted and run for this task are exactly M25 and M17.

- **Plan line 226, "No new methods; cumulative +40, 858"** — resolved literally: **no new test method**.
  `tests/test_containment.py` stays at 18 discovered methods and `tests/test_seat_reports.py` at 12; every new
  case is a `subTest` inside one of the three named carriers (plus one new subtest inside Task 6's existing
  `test_late_reports`, which is the report-independence carrier the plan's own M17 row names). Discovery stays
  **858**. Method-identity proof: `methods.txt`.

- **Plan line 228, "Keep shell tests on old interface until Task 15 by giving query matrix subtests a direct
  query path"** — resolved as exactly that: the existing PX2 shell assertions
  (`test_interface_matches_spec_block_byte_for_byte`, the `run_check(...)` cases) are **unchanged and still
  green** against the old `scripts/containment.sh ROOT SCRATCH STAMP BRIEFS_DIR`; every new matrix case calls
  `seat_reports.containment(...)` / `seat_reports.containment_main(...)` directly, and only the *parser* case
  runs `anjir.py containment` as a subprocess. `scripts/containment.sh` and `scripts/gate.sh` are not edited.

- **Plan line 229, "Resolve git-root project with sessions.project_id"** — the query requires ROOT to be the
  git worktree *root* (`git -C ROOT rev-parse --show-toplevel` must equal `realpath(ROOT)`) and then calls
  `sessions.project_id`. A non-directory, a non-repo, a subdirectory of a repo and a repo with no resolvable
  project id are each exit 2 with a distinct message.

- **Plan line 229, "snapshot required schema"** — resolved as an explicit required-column list
  (`QUERY_REQUIRED_COLUMNS`) checked with `PRAGMA table_info` before any read: a missing table or a missing
  required column is `result=error`/exit 2 with `ledger-schema`. This is deliberately *not* an
  `OperationalError` catch: a locked/malformed database still propagates to the same exit 2 through the
  `sqlite3.Error` arm (`ledger-error`).

- **Plan line 229, "nonfuture regular readable stamp mtime"** — three independent checks, each with its own
  case: absent → "is absent"; not a regular file → "is not a regular file"; unreadable (tested with mode 0000
  and a skip only when the running user can still read it) → "is not readable"; `mtime > now` → "is in the
  future". The cutoff is `started_at >= mtime` **and** report `at >= mtime` (inclusive, both tested at the
  exact stamp second).

- **Plan line 229, "best-effort Mac ingestion complete EOF inside write tx re-reading cursor, then consistent
  read snapshot"** — resolved as: on the Mac platform seam only, `_ingest_mac_warning` calls the Task-6
  `ingest_mac` (which already re-reads its cursor inside its own `BEGIN IMMEDIATE` transaction and stops at the
  last complete newline) on the served ledger, then the query opens **one deferred read transaction** so every
  SELECT sees one snapshot. Any ingestion failure, and an absent stream, become `warnings [...]` text and never
  change the exit code. On the Linux seam no Mac stream is touched (asserted: the same stream produces
  `denied count=0` under the Linux seam and `denied count=1` under the Darwin seam).

- **Plan line 229, "No runner/socket dependency for query"** — the query imports only `seat_runs` (for
  `SLICE_RE` and the `_executed` reader fallback), `db`, `sessions` and stdlib; it opens no socket, starts no
  process and needs no runner. The Mac ingestion path is the same in-process `ingest_mac` the runner calls.

- **Plan line 228/230, "PM overlapping rows printed separately", "every report class, late flag,
  marker-missing and high rate must still return 0"** — resolved as: PM rows are selected by
  `kind='pm-session'` and `(started_at >= since OR ended_at IS NULL)` for the same project only, printed under
  `pm-sessions` with the same per-run fields and their own report rows (each PM block is printed with two-space
  indentation, i.e. `  pm-session <id> …` then `    marker=…` and `      <time> …`); refusal rows are printed
  under `refusals` with `reason=<JSON>`; neither can change the exit code. Foreign project rows, other slices
  and cross-project late rows are never selected (each has its own case).

- **Plan line 228, "Assert exact §12 UTF-8 text ordering and JSON escaping"** — the pass matrix asserts the
  *whole* expected text byte-for-byte (one `assertEqual` against a literal built from the spec block), covering
  header order, run line, marker/peak, denied-row order by `at,id`, the four class lines in spec order, the
  `refusals`/`pm-sessions`/`warnings` tail, `json.dumps` escaping of a process containing a quote, and the
  unique lexically sorted path arrays (a duplicate shared path is one entry with `count=3`).

- **Plan line 228, "counts for clean runs"** — a clean run still prints `marker=…`, the peak (or `-`) and all
  four counts with empty `paths=[]`; asserted for the clean `r-b` row and for `seats=0`.

- **`BACKEND_PLATFORM` is written out, not imported** — the query module keeps no import of
  `seat_sandbox` (which would pull `ctypes`/native seams into a pure read path). The mapping
  `{"mac-seatbelt": "darwin", "linux-bwrap": "linux"}` is duplicated exactly like `WRITE_SYSCALLS` already is,
  and the tests pin both the mapping and the platform seam.

- **Platform seam (Linux portability)** — `_containment_platform()` returns `sys.platform == "darwin"` →
  `darwin` else `linux`; `_containment_anjir_home()` returns `<expanduser ~>/.anjir`. Both are patched in the
  matrix, so the same assertions hold on the VPS. The "wrong platform" case (a Darwin-seamed query against a
  `linux-bwrap`/`linux` row) asserts exit 1, i.e. the backend/host check is not vacuous.

- **The CLI arm returns before `note_venv_was_broken()`** — spec §12 makes the query a read. The `containment`
  branch is placed before `note_venv_was_broken()` (which renames/claims `<state dir>/venv_was_broken` and
  writes an event), and a test asserts a pre-created marker file is still present and no event row was added
  after a query, both through `containment_main` and through `anjir.py containment`. It also never calls
  `db.connect()` before the argument validation, so a bad slice/stamp cannot create a ledger.

- **Exit 2 writes no report to stdout** — spec §12's `result=error` line exists for a *selected* error state
  (an active row, a malformed ledger inside `containment`); a bad *input* (slice/stamp/root/project) is a
  usage-class error and writes only `anjir: containment: <reason>` to stderr with empty stdout, matching the
  rest of the CLI (`AnjirError` arm). Both forms are asserted; this is a recorded reading of §12, which says
  "exit 2 with an explicit error" without fixing the stream.

- **`_paths_json` uniqueness** — spec §12 says "unique count-path arrays lexically". Implemented as
  first-occurrence de-duplication (so a `null` unresolved path is kept once and sorts last) and asserted with a
  duplicated shared path.

- **Mutation class** — `anjirlib/core/seat_reports.py` is class (b) in the plan's own table
  (`docs/plans/2026-10-18-anjir-px8.md:339`: "detached recorder child and host trace boundary; M14–M17,
  M23–M26"), `anjirlib/cli/main.py` is (b) (`:343`), and `tests/test_containment.py` is (b) (`:354`).
  Therefore this task runs **no mutmut**; it runs the manual table (M25 and M17 rows) with 35 independent edits,
  all killed. `seat_runs.py` and `db.py` are not changed by this task, so their class-(a) evidence stays with
  Task 1.

- **`tests/support.py` is the sole isolation file** (process §2.3) and this task does not touch it, so no
  `env -u` workaround was needed and the `U`/`S` commands ran plainly (case (i)). The frozen scanners and
  inventories are untouched (`verify_frozen_items.py` → `OK: 15 frozen items byte-identical to e0129c1`).

- **Frozen F9 scanner constraint** — `tests/test_containment.py` now imports `support` at module level (the
  whole-suite import rule) and patches the two private seams with **literal** `mock.patch.object` targets, never
  a loop variable: the F9 whole-suite AST scanner flags a non-literal attribute name as `<unresolved>`. Both
  forms were tried and the first two attempts failed the scanner; that is recorded as a mistake in `DONE.md`.

- **Host: both, but only the Mac steps are done here.** The VPS run belongs to the pm; `DONE.md` lists the exact
  VPS commands. Task 15 (the shell interface and the gate) is not started.
