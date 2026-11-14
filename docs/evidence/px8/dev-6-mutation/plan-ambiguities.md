Task 6

- Plan line 133, "Add failing methods using representative supplied lines (`.devrun/px8/facts/spike-54/
  stream-head.ndjson`, plus generated malformed/partial cases)": `.devrun/` is git-ignored, so the file exists in
  this copy but a committed test must not reference it. Resolved as the brief orders: the two supplied lines are
  copied **verbatim into the test module** as `SPIKE54_HEADER` and `SPIKE54_EVENT` (the latter split across
  adjacent string literals for line length; a probe confirmed the joined literal is byte-equal to the file's
  second line, 1029 bytes, and the run tag `anjir:s54:a` is asserted to join run `s54:a`). Every other case is
  generated (`mac_event`/`sandbox_line`).

- Plan line 133, "Cover tagged process/name/pid/time/operation including generic file-write*": the supplied line
  carries the deny message and the tag, and the composed message form is
  `Sandbox: <proc>(<pid>) <action>(<n>) <operation> <path>`. Resolved: one regex
  (`MAC_MESSAGE_RE`) decodes process, pid, action, operation and the optional path; `file-write*` is kept
  verbatim as the operation (it is the operation name spike 36/54 record for a refused time change), never
  normalised to `file-write-times`. The matrix covers all eight observed generic names.

- Plan line 133, "N duplicates": §9 says "Duplicate-report counts expand the named event's count" and the
  supplied duplicate key (spike 53) is `(machTimestamp, traceID, processID)`. Resolved: the duplicate identity is
  `(run_id, (traceID, machTimestamp, processID), eventMessage)`, so N identical records give **one row with
  `count=N`**, and `detail["duplicates"]=N`. The same write at a *different* offset/traceID is a distinct event
  with its own source key (asserted), because §9 also says "do not collapse legitimate repeated writes at
  different offsets".

- Plan line 133/136, "ctl suppression/marker diagnostics": resolved as suppression **before** classification, by
  tag (`anjir:<run>:ctl`) and by path (under `policy["control_dir"]`), counted in a
  `ctl-suppressed: <n> control event(s) ...` warning; a `:ctl-<purpose>` control target observed for a known run
  adds `marker-seen: <run>` and nothing else. A missing marker adds **no** warning of its own (it is not a
  failure), which is asserted both ways.

- Plan line 133, "closure late=1 preserving class": resolved as `late = 1` when ingestion happens after the run
  row's `ended_at` (`started_ingest > ended_at`), for every class, with the class unchanged; open rows stay
  `late=0`. The carrier asserts all four classes both closed and open in one stream.

- Plan line 133, "two ledgers and inode/truncation generation replacement": resolved as one cursor row **per
  ledger per source** (`seat_recorder_cursors.source` is the absolute stream path), so two ledgers ingest the same
  bytes independently. The generation is `<device>:<inode>` and changes only on inode replacement or truncation
  (`_generation_next` appends `:2`, `:3`, ...); a normal restart keeps the generation and the stored offset. The
  test file is *replaced* (`os.replace`) for the inode case, never rewritten in place, so the two cases are
  distinguishable.

- Plan line 135, `ensure_mac_recorder(anjir_home: str) -> dict`: the plan does not say how a test may spawn a
  *fixture* recorder instead of the live `/usr/bin/log`. Resolved with a keyword-only test seam
  `ensure_mac_recorder(anjir_home, *, recorder_argv=None)`: production passes nothing and uses exactly
  `MAC_STREAM_ARGV`; the fixture passes a python script. `recorder_main` takes the same seam as
  `recorder_main(anjir_home, *, argv=None)`. No production bypass flag is added, and no test starts the real log
  stream.

- Plan line 135, "One lock/pid record ... at install home, not served ledger directory": resolved as
  `<anjir_home>/runner/{mac-stream.ndjson, mac-recorder.json, mac-recorder.lock, databases.json}` — the install
  home is the only input, so a per-request `ANJIR_DB` cannot derive a second recorder. The test asserts no
  `runner/` directory appears next to the ledger.

- Plan line 135, "Validate reuse by exact command/predicate/start identity, not pid alone": resolved with four
  independent restart reasons — `argv-mismatch` (argv or predicate), `pid-dead`, `start-mismatch` (stored start
  identity vs the live `ps -o lstart=`), `stream-mismatch` — each asserted, and each restart **leaves the previous
  recorder running** ("runner termination/reinstall does not kill it"). A replacement writes the new record
  atomically (`_atomic_json` → temp file + `os.replace`).

- Plan line 135, "own session and /dev/null stdin": resolved as a double fork (`_spawn_detached`): the recorder is
  reparented with `setsid()`, `stdin`/`stderr` on `/dev/null` and `stdout` on the append stream, so the launcher
  holds no `Popen` for a process it must never wait on and leaves no zombie. The fixture asserts its own
  `getsid(0) == getpid()`, that `os.read(0, 1) == b""` **even when the launcher's own stdin is a data pipe**, and
  that its stdout is a file. `recorder_main` additionally dup2s its own stdin from `/dev/null` and stdout to the
  stream before `execv`, asserted in a child process whose captured stdout stays empty.

- Plan line 135, "Atomic databases.json stores absolute paths only": resolved as
  `{"version": 1, "databases": [<sorted absolute paths>]}` written by `_atomic_json`; a relative path raises
  `ValueError`. Return value is the sorted path list (the plan gives `-> None`; a return value is additive and the
  test asserts the file, not the return).

- Plan line 136, "re-read cursor **inside** it": resolved literally — `ingest_mac` opens `BEGIN IMMEDIATE`, then
  re-reads `seat_recorder_cursors` with the transaction already open, and a second connection's `BEGIN IMMEDIATE`
  is asserted to fail (`sqlite3.OperationalError`) from inside the patched `insert_reports`, proving the lock is
  held across the row write. Two injection points (rows insert and `_update_peak`) prove both "rows then cursor"
  and "cursor then rows" failures roll back together.

- Plan line 136, "Store expanded policy per run for future classification": resolved as reading
  `seat_runs.write_list_json` (Task 1's column) at ingestion time; a run whose snapshot is absent or unparsable
  classifies with an empty policy rather than raising. The carrier seeds the snapshot through `seed_run`, and
  `M17c` proves the stored snapshot (not a "current" policy) is the input.

- Plan line 136, "late reports update peak across overlapping intervals even after closure": resolved as the peak
  being recomputed from **all** rows in the ledger per ingestion, restricted to seconds overlapping the run's
  `[started_at, ended_at]`, then `MAX(COALESCE(recorder_peak_rate,0), peak)` so a stored maximum never falls. The
  carrier closes both runs, then ingests two events of the *other* run in the same second and asserts both peaks
  rise to 3.

- Plan line 136, "No rotation, no gap rows or judgments; include size/restart warnings": resolved as a
  `stream-size: <n> bytes retained; no rotation in PX8` warning on every ingestion, a `recorder-restart:` warning
  only on generation change, and **no** new report class anywhere (asserted: `reports.CLASSES` is still exactly
  the four §11 names, and no warning contains "verdict"/"exit").

- Plan line 136, "Add private spawned fixture recorder to `test_recorder_restart`": resolved as a spawned python
  script that runs the real `recorder_main` with a fixture stream argv, controlled by `more`/`stop` files in its
  own directory; every spawned pid is recorded and terminated in `tearDown` **before** the temporary directory is
  removed, and each pid is asserted gone. No real `log stream` is started anywhere.

- Plan line 137, "Run `U test_seat_reports.py`, mutations, S (839 assumption)": measured 839 on both interpreters,
  so the plan's cumulative figure is confirmed rather than assumed. The plan's class table makes this task's
  module class (b), so the mutation step is the manual table (29 edits) and not mutmut.

- Plan line 129 (Task 6 "Files"), "modify `anjirlib/core/seat_reports.py`, `tests/test_seat_reports.py`": both
  are the only files changed. `db.py`, `seat_runs.py`, `context.py` and `refresh.py` are untouched, which is what
  keeps this task out of mutmut.

- Plan line 132, "Count: +6 ... cumulative +21, **839**": resolved as exactly six new discovered methods in
  `tests/test_seat_reports.py` (`test_mac_decode`, `test_mac_duplicates`, `test_cursor_atomicity`,
  `test_recorder_restart`, `test_mac_marker_rate`, `test_late_reports`, in a new `MacTest` class), every case
  matrix a `subTest`, so discovery is 833 + 6 = 839 (measured on both interpreters).

- `.devrun/px8/facts/plan-5/`, `.devrun/px8/facts/dr-4/` are named by the plan but **absent in this clone**
  (`ls -d` → rc 1; `.devrun/` is git-ignored). Recorded, not used. The supplied spike-54 fact directory is present
  and was read as test input (its content copied into the test module, per the brief).
