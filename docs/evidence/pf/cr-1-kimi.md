# DONE — PF Task 1 code review, round 1

Diff reviewed: `3d747fb..cb18394` (read in full, including the dry-run import commit `7a6db48`,
not only the fix commits). Judged against spec revision 2.2 (`docs/specs/2026-10-18-anjir-pf-design.md`,
R3/R6/R10, AC3/AC9), plan revision 1 Task 1 (`docs/plans/2026-10-18-anjir-pf.md`), and the pm answers
`docs/evidence/pf/pr-1-pm-answers.md` (which govern). Developer's report `docs/evidence/pf/dev-1-deepseek.md`
was checked claim by claim, not trusted.

## Findings

### 1. minor — Mutation evidence (F10) is claimed but not present in the reviewable tree

- Where: `docs/evidence/pf/dev-1-deepseek.md` F10 section; the gate in
  `docs/evidence/pf/dr-1-option-b.md` ("code review of the Task 1 diff **plus the mutation evidence**").
- Evidence: the report cites `.devrun/pf/facts/task-1/mutmut/DISPOSITIONS.md`, `db-results.txt`,
  `seat_runs-results.txt`, `seat_runs-classify.json`, `manual-ddl-mutations4.log` and the per-step logs under
  `.devrun/pf/dev/`. None of that exists in this tree:
  `git ls-files .devrun` → empty; `ls .devrun` → no such directory. Every red/green log the report cites
  (`20261018T…Z-*.log`) is likewise absent, so no mutmut survivor disposition or manual-DDL mutation claim can
  be verified from the delivered artifacts.
- Mitigation I performed instead: two independent spot mutations, both killed by the suite as the report implies:
  - removed `_executed(conn)` from `guard_rules` (`anjirlib/core/seat_runs.py:51-52`) →
    `python -B -m unittest discover -s tests -t tests -p test_pf_ledger.py` → `FAILED (failures=2)`
    (`guard rules` and `read error in the kind probe fails closed` subTests).
  - mutated `db._pf_complete` to return `True` on probe error (`anjirlib/core/db.py:361`) → same command →
    `FAILED (failures=1)` (`the completion probe is exact and fails closed` subTest).
  Both files restored byte-identically (`cmp` against the saved copy; `git diff` empty afterwards).
- Fix needed: pm supplies/attaches the `.devrun/pf/facts/task-1/` mutmut artifacts (or re-runs the F10
  schedule) before the F10 part of the gate is accepted. The diff and tests themselves stand on their own.

### 2. minor — `record_pf_attempt` will reject the Decimal estimate the plan requires in pf_json

- Where: `anjirlib/core/seat_runs.py:166` (`payload = json.dumps(pf_json, sort_keys=True, ensure_ascii=False)`).
- Evidence: the plan (Task 6, pf_json step) requires the exact decimal estimate as a JSON number "using
  lossless decimal-to-text serialization (no float fit decision)"; Task 3 defines `Estimate.value` as
  `Decimal`. Probe: `python -B -c "import json; from decimal import Decimal; json.dumps({'estimate': Decimal('95')})"`
  → `TypeError: Object of type Decimal is not JSON serializable`. Nothing in the writer or its docstring
  names who owns Decimal→number conversion, so Task 6 can discover this late (and a failure there is a
  record error at the action point).
- Fix needed: in Task 6 (or now), convert Decimals to an exact JSON representation before/inside
  `record_pf_attempt` and pin it with a payload containing a Decimal. Not a Task 1 defect — Task 1's own
  payloads are plain JSON types — flagged so it is not missed.

### 3. minor — Legacy-kind normalization also rewrites an explicit empty string

- Where: `anjirlib/core/seat_runs.py:254` (`row["kind"] = db._col(row, "kind") or "executed"`).
- Evidence: `or` maps both `None` (column genuinely absent on a pre-PF read-only ledger) and `''` to
  `executed`. A hypothetical row with `kind=''` would silently count as execution. Unreachable in practice:
  the column is `NOT NULL DEFAULT 'executed'` and no writer stores `''`; the developer's report acknowledges
  this (item 6) and the new tests pin current behaviour.
- Fix needed: none required; `if db._col(row, "kind") is None` would be the tighter form if touched again.

### 4. minor — Refusal table's "Failed checks/reasons" cell also renders `inactive` checks

- Where: `anjirlib/core/seat_runs.py:230` (`check.get("state") not in ("fail", "inactive")`).
- Evidence: `_reason_text` surfaces reasons from checks in state `inactive`, although R3's label is
  "failed checks/reasons" and R8 fixes the inactive P4 check to carry no reasons (so a real payload can
  never produce such a cell; the stored pf_json is written by the recorder, not the user). The test
  `reason text rendering` pins the current behaviour deliberately.
- Fix needed: none for Task 1; if Task 5/6 ever attaches reasons to an `inactive` P4 entry, restrict the
  renderer to `fail` or relabel the column.

## Verified claims (no finding)

- **F1 (write-lock on connect):** `_pf_complete` probes `PRAGMA table_info`/`sqlite_master` only and
  `ensure_pf_schema` returns before `db.tx` when complete (`db.py:349-381`); the migration re-reads the
  column set **inside** the transaction, so a connector that raced a concurrent migrator waits, re-probes
  and no-ops idempotently — the fast-path race is handled. The lock test uses a real second connection
  holding `BEGIN IMMEDIATE` (test_pf_ledger.py `PF-complete connect succeeds without waiting` /
  `an incomplete ledger still needs the lock`); `cli/main.py:89` indeed uses `timeout=1` as the report says.
- **F2 (predicate degradation):** `_has_kind` propagates probe errors; the predicate is applied only when
  the column exists; the pre-PF read-only fixture is literal (asserts `harness_ref` is the last column) and
  exercises `open_run_counts`/`stale_open_runs`/`guard_rules`/`pf_basis_reasons`/`report_text` read-only.
  `PRAGMA table_info` accepts a real `sqlite3.Connection`, so no false "legacy" verdict on writable ledgers.
- **F5:** `conn.in_transaction` is true from `BEGIN IMMEDIATE` onwards (probed), so the precondition cannot
  false-positive inside `db.tx`; caller-rollback and no-transaction cases are pinned with exact messages.
- **F6:** refusal stores `messages[0][:200]` (200-char limit identical to the existing `log_verdict`
  `s[:200]`, R3's "existing 200-character limit"); authorization stores null `verdict_line` even when
  messages are passed; `refused=True, ended_at=None` raises `ValueError`. All pinned.
- **R3 row shape:** refusal `exit_code=2`, `verdict='blocked'`, `started_at`/`ended_at` set, containment
  null, identity/actor/address/harness_ref passed through; executed-only consumers (`guard_rules`,
  `open_run_counts`, `stale_open_runs`, basis, report aggregation) all carry the predicate or the
  `refusals` split; refusal block bytes pinned exactly; zero-refusal report byte-identical (also covered by
  the retained 12 `test_seat_runs.py` methods).
- **AC9 matrix:** every case in the spec/plan is present (named ok/failed/other-phase/other-slice,
  wrong model/project, missing, refusal, open, sentinel with/without/different-phase/other-project,
  deterministic `(started_at,id)` tie, earliest-row selection, read-error propagation with no mutation).
- **Migration:** literal pre-PF schema fixture (not derived by stripping); versions 0/1/2; declared column
  types and the `CHECK(singleton=1)` constraint pinned; rollback on failure leaves no PF columns and
  `user_version` untouched; repeated connect is dump-identical (no SO replay).
- **Anchors (F8):** every `db.py`/`seat_runs.py` anchor line number cited in the report verified against
  this tree — all match.
- **Scope:** the diff touches exactly the five Task 1 files plus the report; no plan/spec/process/capacity/
  packaging/Pi-extension file changed. Test counts: `test_pf_ledger.py` = 3 methods (+3 over base),
  `test_seat_runs.py` = 12, `test_seat_actor.py` = 6, unchanged.
- **Traceability:** `python -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md < /dev/null`
  → `OK: 10 requirements, 20 criteria`, exit 0.
- The plan's "spawn-error stays executed" part of AC3 is explicitly deferred to Task 6 by the plan itself;
  its absence here is per plan, not a gap.

## Suite result measured

Command (from the writable root, `TMPDIR` pointed at the review TMPDIR, stdout/stderr in separate files
under TMPDIR):

```
/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null
```

Result: `Ran 821 tests in 179.726s` — `OK` (exit 0; stderr tail of the suite run). Matches the planned
821 (818 + 3) and the developer's claim (`206.656s` run also `OK`).

## Verdict

OK
