Task 5

- Plan line 123, "Table-drive the entire spec §7 write/metadata set": the §7 trace set contains **non-write** calls
  (`exit_group`, `chdir`, `fchdir`, `clone`, `clone3`, `fork`, `vfork`, `execve`) as well as the write/metadata
  families. Resolved: `seat_reports.WRITE_SYSCALLS` is the write/metadata subset and `NON_WRITE_SYSCALLS` is the
  eight state/identity calls, and the carrier asserts the partition equals `seat_sandbox.TRACE_SYSCALLS`
  (`set(TRACE_SYSCALLS) - non_write == WRITE_SYSCALLS`). The parser consumes the non-write calls for cwd,
  inheritance, process naming and result classification but never emits a row for them. The set is written out in
  `seat_reports` rather than imported, so the parser has no dependency on the backend module; the equality
  assertion keeps the two definitions from drifting.

- Plan line 123, "Assert first-match §10 precedence for EROFS/EACCES/EPERM/EXDEV": §10's rule 1 is "refusal result
  and resolved path matching a null-VPS-grant list entry". Resolved: the null-grant list is exactly the policy's
  entries whose `vps_grant` is null (spec §5: file/pattern entries with `null`, never a directory), matched by
  exact path for `file` and by anchored full-path pattern for `pattern`; a **truncated** path never matches,
  because it is not resolved. Rule 2 applies to the *first* target in argument order that is not a rule-1 match,
  which is why a two-path `rename` whose **second** path is a null grant is `expected-denied` (asserted).

- Plan line 124, `parse_trace(...) -> tuple[list[dict],list[str]]`: the plan does not say what the second element
  contains. Resolved: report **warnings only** (unexpected-success diagnostics, `CLONE_FS` limitation, trace
  problems), never a verdict, per §10 ("Trace integrity/path accuracy does not determine the gate") and the plan's
  "No parser return is a containment verdict". A warning is a `str` so it can be printed in the report footer;
  `CLONE_FS` is worded "report limitation, not an enforcement input".

- Plan line 124, "report dict matches §11 excluding auto id": `seat_write_reports.source_key` is `<run>:trace:
  <offset>:<target-index>` and the index is per **call**, not per row, so a `renameat2` that writes two shared
  targets stores `...:0` and `...:1` (asserted) even though only one row per target exists. Resolved:
  `parse_trace` carries a private `target_index` key that it replaces with `source_key` before returning, so the
  public dict has exactly the twelve §11 columns.

- Plan line 124, "Preserve raw detail and ingestion timestamps where no syscall time": resolved as
  `detail = {syscall, args (decoded), raw_args (as printed), write_paths, truncated, unresolved, result, errno?}`
  and `at = the -tt epoch when the trace has one, else the ingestion time captured once per `parse_trace` call`.
  A truncated path is stored raw with `truncated: true` and `unresolved: true`; it is never guessed and never
  resolved against a grant (asserted, including that a truncated prefix of a shared path is `unresolved`, not
  `allowed-shared`).

- Plan line 124, "distinguish missing trace warning from inability to prove enforcement/completion": resolved as
  two different return channels. A missing/unreadable/absent trace path is an `ingest_trace` **warning** string
  beginning `trace-missing:` and ending "This is a report warning, not an enforcement or completion verdict."
  Enforcement/completion are not representable in this module at all — `parse_trace`, `insert_reports` and
  `ingest_trace` return no boolean, no exit code and no `complete`/`verdict` field, and the carrier asserts no
  banned key appears in a row's `detail`. The later Task-8 orchestration is the only place those are decided.

- Plan line 123, "success shared target count per path": §10 rule 3 says "one row per shared write target" and
  `count` in §11 is the duplicate-event count. Resolved: a successful multi-target shared call emits one row per
  shared target with `count = 1` each (a `renameat2` of two shared paths gives two rows, two source keys); `count`
  stays `1` for trace rows because a trace line is one event, and the plan's "count" language is satisfied by
  counting rows per path. The `count > 1` form belongs to Task 6's Mac duplicate expansion, not to this parser.

- Plan line 123, "Control paths excluded before classification": the policy snapshot carries `control_dir`, so
  resolved as "a target under `policy['control_dir']` is dropped before any rule sees the call", asserted both for
  a success and a refusal and for a control path that would *also* match a null grant (exclusion first).

- Plan line 123, "CLONE_FS inaccurate paths remain reports only": resolved as a `CLONE_FS` warning string plus
  normal report rows; there is no rejection, no grant widening and no new class, and the carrier asserts the row
  is still produced with the tracked cwd.

- Plan line 125, "verify parsing same trace twice leaves same row count": resolved as an in-test double
  `ingest_trace` on one ledger with a five-row fixture (row count, `COUNT(DISTINCT source_key)` and the class
  multiset all unchanged), rather than a separate command, because the property is a ledger property.

- Plan line 125, "Task-5 mutations": the plan's own class table puts `seat_reports.py` and
  `tests/test_seat_reports.py` in class **(b)** and Task 5 changes no class-(a) module, so the manual table
  applies and no mutmut run is required (recorded in `DISPOSITIONS.md` §1). Rows M14/M15/M2b are expanded into 52
  independent edits; no edit is counted twice.

- Plan line 121, "Count: +4 ... cumulative +15, **833**": resolved as exactly four new discovered methods in
  `tests/test_seat_reports.py` (`test_trace_syscalls`, `test_trace_paths`, `test_trace_classifier`,
  `test_trace_interleaving`, in a new `TraceTest` class), with every case matrix a `subTest`, so discovery is
  829 + 4 = 833 (measured on both interpreters).

- `.devrun/px8/facts/plan-5/`, `.devrun/px8/facts/dr-4/` and `.devrun/px8/facts/spike-54/stream-head.ndjson` are
  named by the plan but **absent in this clone** (`ls -d` → rc 1; `.devrun/` is git-ignored). Recorded, not used:
  the plan's mechanism text and `docs/evidence/px8/probes-pm.md` spike 58 are the authority for the trace shape
  and per-pid cwd tracking. This is the same drift Tasks 3 and 4 recorded.
