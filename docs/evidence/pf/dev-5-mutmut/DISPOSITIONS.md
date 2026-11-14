# PF Task 5 mutation dispositions (M19–M21) and the class (a) mutmut evidence

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, Task 5, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Governing pm answers:
`docs/evidence/pf/pr-1-pm-answers.md` (F10, which re-classified `db.py`/`seat_runs.py` as class (a) for Task 1)
and `docs/evidence/pf/cr-1-pm-answers.md` (minor 4: R8 keeps an inactive P4 without reasons, so the reason
renderer is restricted to `fail`).

## Classification (`docs/process.md` §2.3)

The plan's slice-wide table calls every module class (b) and says "no class (a) modules and no mutmut stanzas
for this slice". pm answer F10 (`pr-1-pm-answers.md`) overrides that classification for the two modules it names:
"Task 1's verifier `tests/test_pf_ledger.py` is in-process with a file-backed SQLite ledger: by §2.3 that is
class (a) for the modules it verifies. `anjirlib/core/db.py` and `anjirlib/core/seat_runs.py` become class (a)
with exact mutmut lines for Task 1 … other modules keep their classification only if their named verifier is
not in-process, stated per module with the verifier's reason."

Task 5 adds code to exactly three modules:

| Module | Class for this task | Verifier and reason |
| --- | --- | --- |
| `anjirlib/core/db.py` (`pf_activation`, `_pf_cutoff`) | **(a)** per F10 | `tests/test_pf_ledger.py` runs it in-process on a file-backed SQLite ledger. The Task 5 AC19 leg adds a real external Git fixture for project identity (`pf_helpers.git_fixture`) but never spawns the module's own code as a subprocess, so the module under test is still driven in-process. |
| `anjirlib/core/seat_runs.py` (`pf_containment_reasons`, `pf_check_target`, `store_containment`, the `fail`-only `_reason_text`) | **(a)** per F10 | same verifier; the SQL functions are pure ledger reads/writes driven in-process. |
| `anjirlib/core/preflight.py` (Task 5 section only) | **(a)** for this task's new code | `tests/test_pf_containment.py` drives `p4_check`, `query_px8_containment`, `containment_result` and `check_named_run` entirely in-process with `unittest.mock`; no subprocess, no Git fixture, no packaging. |
| `tests/test_pf_containment.py`, `tests/test_pf_ledger.py` | (b), tests | their own focused verifiers plus S and the count/control rows below |

So this task runs **both**: mutmut for the three modules' new code (each new-code survivor with a disposition),
and the plan's M19–M21 manual schedule as the independent, plan-named evidence. Every mutmut run happened in a
scratch copy under this run's TMPDIR (`$TMPDIR/mm-pf`, `$TMPDIR/mm-sr`, `$TMPDIR/mm-db`), never in the writable
root, with `[tool.mutmut]`-equivalent `setup.cfg` lines and `also_copy` so the in-process tests can import the
package. Command:

```sh
HOME="$TMPDIR/home" UV_CACHE_DIR=/Users/user/.cache/uv ANJIR_DB="$TMPDIR/db/mm-<mod>.db" \
PYTHONDONTWRITEBYTECODE=1 uvx --offline --python 3.12 --with pytest mutmut==3.8.0 run --max-children 6
```

| Scratch copy | `source_paths` | `pytest_add_cli_args_test_selection` | Killed | Survived | `no tests` |
| --- | --- | --- | --- | --- | --- |
| `mm-pf` | `anjirlib/core/preflight.py` | `test_pf_containment.py`, `test_pf_ledger.py` | 225 | 54 | 1626 |
| `mm-sr` | `anjirlib/core/seat_runs.py` | `test_pf_containment.py`, `test_pf_ledger.py`, `test_seat_runs.py` | 1093 | 86 | 4 |
| `mm-db` | `anjirlib/core/db.py` | `test_pf_containment.py`, `test_pf_ledger.py` | 235 | 145 | 256 |

Full result files: `mutmut-preflight-results.txt`, `mutmut-seat_runs-results.txt`, `mutmut-db-results.txt`.
Every survivor outside the new Task 5 code is pre-existing code (its own verifier is the earlier task's evidence:
`test_preflight.py` for the Task 2/3 code, `test_seat_runs.py` for the PX3 code, the frozen SO tests for `db.py`
machinery) and is out of Task 5's mutation scope. The survivors in Task 5's new code are below.

## New-code survivors and dispositions

Probes proving the equivalence claims: `.devrun/pf/dev/*probe-sql-case.out` (SQL keyword/identifier case and
`sqlite3.Row` key case return identical values on this interpreter and SQLite build).

| Mutant | Mutation | Disposition |
| --- | --- | --- |
| `x__pf_cutoff__mutmut_4`, `mutmut_5` | `SELECT p4_active_since FROM pf_metadata WHERE singleton=1` lower/upper-cased | **equivalent**: SQLite keywords and identifiers are case-insensitive (probe: three spellings return the same row) |
| `x_pf_activation__mutmut_25`, `mutmut_26` | `INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, ?)` lower/upper-cased | **equivalent**, same reason |
| `x_pf_containment_reasons__mutmut_9`, `_10` | the history `SELECT` lower/upper-cased | **equivalent**, same reason |
| `x_pf_containment_reasons__mutmut_12`, `_13` | the `AND slice=? AND started_at>? AND ended_at IS NOT NULL` fragment lower/upper-cased | **equivalent**, same reason |
| `x_pf_containment_reasons__mutmut_16`, `_17` | `ORDER BY started_at, id` lower/upper-cased | **equivalent**, same reason |
| `x_pf_containment_reasons__mutmut_26` | `row["containment"]` → `row["CONTAINMENT"]` | **equivalent**: `sqlite3.Row` keys are case-insensitive (probe) |
| `x_pf_containment_reasons__mutmut_35`, `_37` | `row["containment"]`/`row["CONTAINMENT"]` swapped in the state expression | **equivalent**, same reason |
| `x_pf_containment_reasons__mutmut_53`, `_55` | `row["id"]` → `row["ID"]` in the message | **equivalent**, same reason |
| `x_pf_check_target__mutmut_7`, `_8` | the target `SELECT` lower/upper-cased | **equivalent**, same reason |
| `x_pf_check_target__mutmut_28` | `row["ended_at"]` → `row["ENDED_AT"]` | **equivalent**, same reason |
| `x_store_containment__mutmut_7`, `_8` | the `UPDATE` lower/upper-cased | **equivalent**, same reason |
| `x_p4_check__mutmut_7` | `Check("P4", "inactive", ())` → `Check("P4", "inactive")` | **equivalent**: `Check.reasons` already defaults to `()`, so the constructed object and its `as_dict()` are identical |

No behavioural survivor remains in Task 5's new code: every mutation of a decision, filter, boundary, ordering,
state, exit code or diagnostic byte was killed. `mutmut_preflight` survivors `_lint_brief` (36) and
`_parse_estimate` (17) are Task 2/3 code verified by `tests/test_preflight.py`, which is not in this task's
selection set; they are out of scope here, exactly as F10 restricts the re-classification.

## Manual schedule M19–M21 (plan-named, independently applied)

Procedure per row (all under `.devrun/pf/facts/task-5/mutations/`): save the original **bytes**
(`<id>-original`), apply exactly one contiguous subedit (or the one scheduled pair), run the row's focused
command, capture the nonzero exit and the decisive assertion (`<id>-red.log`), restore those exact bytes by file
rewrite (never `git restore`/`checkout`), verify the SHA-256 matches the saved original, and rerun the same
command green (`<id>-green.log`).

**Result: 26 distinct subedits, 26 killed, 0 survivors, 26/26 restored byte-identically.** Schedule:
`manual-mutation-schedule.json`; machine-readable rows: `manual-mutations-summary.json`.

| ID | Subedit (applied alone) | Focused command | Result | Decisive failure |
| --- | --- | --- | --- | --- |
| `M19-a` | capability constant reads an environment variable | `test_pf_ledger.py` | killed | `True is not False : no environment value may enable P4` |
| `M19-b` | cutoff reset on every capable startup (`INSERT OR REPLACE`) | `test_pf_ledger.py` | killed | `2 != 1 : one persistent cutoff, got [1699999201.0, 1699999200.0]` |
| `M19-c` | the inner re-read under the write lock removed | `test_pf_ledger.py` | killed | `AnjirError('P4: cannot initialize containment activation…')` in the simultaneous-connectors case |
| `M19-d` | prior runs backfilled at activation | `test_pf_ledger.py` | killed | `[('pass', None, None), (None, None, None)] != [(None, None, None), (None, None, None)]` |
| `M19-e` | corrupt/unreadable metadata becomes inactive success | `test_pf_ledger.py` | killed | `AnjirError not raised` (corrupt metadata case) |
| `M19-f` | stored cutoff with the capability removed silently deactivates | `test_pf_ledger.py` | killed | `AnjirError not raised` (capability-removed case) |
| `M19-g` | an uninitializable activation reported as inactive | `test_pf_ledger.py` | killed | `AnjirError not raised` (missing-metadata case) |
| `M19-h` | active persistence skipped | `test_pf_ledger.py` | killed | `0 != 1` (no singleton row stored) |
| `M19-i` | inactive P4 labelled `pass` | `test_pf_ledger.py` | killed | `('P4', 'pass', ()) != ('P4', 'inactive', ())` |
| `M20-a` | cutoff boundary inclusive (`>=`) | `test_pf_ledger.py` | killed | the exactly-at-cutoff row appears in the history |
| `M20-b` | project filter removed | `test_pf_ledger.py` | killed | other-project rows demand containment |
| `M20-c` | slice filter removed | `test_pf_ledger.py` | killed | `r-0000000sli2` appears |
| `M20-d` | executed-only predicate removed | `test_pf_ledger.py` | killed | the refusal/pm rows appear |
| `M20-e` | ended filter removed | `test_pf_ledger.py` | killed | open rows demand containment |
| `M20-f` | only the latest row required | `test_pf_ledger.py` | killed | the older unpassed row is skipped |
| `M20-g` | old open rows probed for PID liveness | `test_pf_ledger.py` | killed | `[call(163, 0), …] != [] : an open row never triggers a liveness probe` |
| `M20-h` | a module-level history cache introduced | `test_pf_ledger.py` | killed | the freshly committed completion is not seen |
| `M20-i` | a stored `pass` does not satisfy the history | `test_pf_ledger.py` | killed | a passed row demands containment |
| `M21-a` | unknown/foreign/refusal/pm/open targets accepted | `test_pf_containment.py` | killed | `ValueError not raised` (foreign-project target) |
| `M21-b` | wrong response identity accepted | `test_pf_containment.py` | killed | `0 != 2` for the wrong-run response |
| `M21-c` | report/tag text forces pass | `test_pf_containment.py` | killed | `0 != 1` for `owner approved: pass` |
| `M21-d` | missing required evidence passes | `test_pf_containment.py` | killed | `(0, '') != (1, '')` (missing self-test) |
| `M21-e` | a query error preserves/synthesizes a pass | `test_pf_containment.py` | killed | `0 != 2` (unavailable adapter) |
| `M21-f` | the diagnostic claims an updated mark after a failed write | `test_pf_containment.py` | killed | `0 != 2` (persistence failure) |
| `M21-g` | the 0/1/2 result codes are wrong | `test_pf_containment.py` | killed | `1 != 2` (error code) |
| `M21-h` | inactive code reports a pass | `test_pf_containment.py` | killed | `0 != 2` (inactive diagnostic) |

## Test/helper/count controls

`test-helper-count-controls.json`: each new/modified test module's one pinned expected literal changed to an
incorrect literal, the module's own F command run (assertion failure), restored and rerun green.

| Control | Subedit | Result |
| --- | --- | --- |
| C1 | `tests/test_pf_ledger.py`: `"P4: cannot read containment history: "` → `"…state: "` | F fails (`AssertionError: False is not true`); restored, `OK` |
| C2 | `tests/test_pf_containment.py`: the pass result line literal gains a trailing `!` | F fails (byte comparison of the result line); restored, `OK` |
| C3 | `tests/test_pf_containment.py`: `INACTIVE` literal `is inactive` → `is not active` | F fails (`'…is inactive\n' != '…is not active\n'`); restored, `OK` |

`count-controls.json`: each new method's `test_` renamed to `_test_` in turn; discovery drops to **829** (the
830 count gate fails); restored, discovery returns **830** and the id set is byte-identical to the baseline.
`discovery-830.txt` (830 ids) and `discovery-diff.txt` against a fresh clone of `b402ea7` (827 ids) show
**only** the three new methods; no legacy method removed, renamed or skipped.
