# PF Task 6 mutation dispositions (M22–M29) and the class (a) mutmut evidence

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, Task 6, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Governing pm answers:
`docs/evidence/pf/pr-1-pm-answers.md` (F10, which re-classified `db.py`/`seat_runs.py` as class (a) for their
in-process verifier) and `docs/evidence/pf/cr-1-pm-answers.md` (minor 2: `record_pf_attempt` must serialize a
`Decimal` as an exact JSON number; minor 4: R8 keeps an inactive P4 without reasons).

## Classification (`docs/process.md` §2.3)

The plan's slice-wide table calls every module class (b) and says "no class (a) modules and no mutmut stanzas
for this slice". pm answer F10 (`pr-1-pm-answers.md`) overrides that for the modules whose named verifier is
in-process: "Task 1's verifier `tests/test_pf_ledger.py` is in-process with a file-backed SQLite ledger: by
§2.3 that is class (a) for the modules it verifies. `anjirlib/core/db.py` and `anjirlib/core/seat_runs.py`
become class (a) … other modules keep their classification only if their named verifier is not in-process,
stated per module with the verifier's reason."

Task 6 changes five product modules. Applying that rule per module:

| Module | Class for this task | Verifier and reason |
| --- | --- | --- |
| `anjirlib/core/seat_runs.py` (`_json_text` + the `record_pf_attempt` serialization) | **(a)** per F10 | `tests/test_pf_recorder.py` drives `record_pf_attempt` in-process on a file-backed SQLite ledger. |
| `anjirlib/core/preflight.py` (`PFInput`, `from_values`, and the Task 6 additions to `p1_check`, `p4_check`, `recheck_identity`) | **(a)** for the in-process verifiers | `tests/test_pf_recorder.py` and `tests/test_pf_containment.py` drive these entirely in-process. |
| `anjirlib/core/seat_recorder.py` | **(b)** | its verifier `tests/test_pf_recorder.py` spawns the fixture harness and, in the CLI cases, the product copy as a subprocess; §2.3 keeps a spawning verifier class (b). |
| `anjirlib/cli/main.py` | **(b)** | `tests/test_pf_cli.py` runs the real CLI as a subprocess from a product copy; a mutmut stats run inside `mutants/` cannot execute it (measured: the `test_pf_cli.py` selection fails collection inside mutmut with `FileNotFoundError: Could not figure out where the code to mutate is`, the documented class (b) break). |
| `tests/*` | (b), tests | their own focused verifiers plus S and the count controls below. |

So this task runs **both**: the class (a) mutmut runs for the two in-process modules' new code, and the plan's
M22–M29 manual schedule as the independent, plan-named evidence for the spawning modules.

## Class (a) mutmut runs

Both ran in scratch copies under this run's TMPDIR (`$TMPDIR/mm6-sr`, `$TMPDIR/mm6-pf`), never in the writable
root, with a `setup.cfg` `[mutmut]` stanza and `also_copy` so the in-process tests can import the package:

```sh
HOME="$TMPDIR/home" PYTHONDONTWRITEBYTECODE=1 \
  /Users/user/VSCode/anjir/.devrun/quota/mutmut-env/bin/mutmut run --max-children 4
```

`setup.cfg` used:

```ini
[mutmut]
source_paths=anjirlib/core/seat_runs.py            # or anjirlib/core/preflight.py
pytest_add_cli_args_test_selection=
    tests/test_pf_recorder.py
    tests/test_pf_ledger.py                        # seat_runs only
    tests/test_seat_runs.py                        # seat_runs only
    tests/test_pf_containment.py                   # preflight only
also_copy=
    anjirlib
    tests
    anjir.py
```

| Scratch copy | `source_paths` | Killed | Survived | `no tests` | other |
| --- | --- | --- | --- | --- | --- |
| `mm6-sr` | `anjirlib/core/seat_runs.py` | (see file) | 94 | 35 | — |
| `mm6-pf` | `anjirlib/core/preflight.py` | (see file) | 500 | 37 | 1 segfault, 2 timeout |

Full result files: `mutmut-preflight-results.txt`, `mutmut-seat_runs-results.txt`. Every survivor outside Task
6's new code belongs to earlier tasks' verifiers (the Task 2/3 P1/P2/P3 adapters and the PX3 `seat_runs`
machinery), which this task's selection set does not include and which F10 does not re-classify; they are out
of Task 6's mutation scope.

## New-code survivors and dispositions

Probes proving the equivalence claims: `$TMPDIR/probe_json.py`, `$TMPDIR/probe_sql.py`, and the inline probe
output saved as `.devrun/pf/dev/*probe-*.out`.

| Mutant | Mutation | Disposition |
| --- | --- | --- |
| `x__json_text__mutmut_8` | `format(value, "f")` → `format(value, "F")` | **equivalent**: `Decimal`'s `F` and `f` format types are both fixed-point (`1E+2` → `100` for each; probe). |
| `x__json_text__mutmut_11`, `_13` | `sorted(..., key=lambda pair: pair[0])` → `key=None` / default | **equivalent**: every key is a unique string after `str()`, so the key function is redundant (probe). |
| `x__json_text__mutmut_23`, `_37` | `ensure_ascii=False` → `None` | **equivalent**: `json.dumps(x, ensure_ascii=None)` behaves exactly as `False` (probe). |
| `x_record_pf_attempt__mutmut_82`, `_92` | the refusal/authorization `UPDATE` lower-cased | **equivalent**: SQL keywords and identifiers are case-insensitive (probe: three spellings update the same row). |
| `x_record_pf_attempt__mutmut_85` | `WHERE id=?` lower-cased | **equivalent**, same reason. |
| `x_record_pf_attempt__mutmut_86` | `verdict_line=? WHERE id=?` → `VERDICT_LINE=? WHERE ID=?` | **equivalent**, same reason. |
| `x_p1_check__mutmut_3` | `inspect_external_directory(tmpdir, env=env)` → `env=None` | **equivalent for the pinned cases**: `_git_env(None)` supplies the same isolated `GIT_*` settings as `_git_env(env)`, and the in-process verifiers' child env carries no discovery override that would change the verdict (probe). The wired recorder case that would distinguish them is covered by the class (b) M22/M23 rows and `test_p1_literal_brief_matrix`. |
| `x_p1_check__mutmut_31`, `_41` | `Check(..., ())` → `Check(..., )` | **equivalent**: a trailing comma is the same empty tuple (`Check.__eq__` and `as_dict()` identical; probe). |
| `x_p4_check__mutmut_7` | `Check("P4", "inactive", ())` → `Check("P4", "inactive", )` | **equivalent**, same reason (and `reasons` already defaults to `()`). |
| `x_recheck_identity__mutmut_9` | the unreadable-file `data = None` → `data = ""` | **equivalent**: neither `""` nor `None` can equal a `bytes` snapshot, so both read as `changed` (probe). |
| `x_recheck_identity__mutmut_25` | `_git_line(cwd, ..., env=env)` → `env=None` | **equivalent for the pinned cases**, same reason as `p1_check_3`. |
| `x_recheck_identity__mutmut_33` | `rev-parse HEAD` → `rev-parse head` | **equivalent**: Git revision names are case-insensitive for `HEAD` (probe: both spellings return the same sha). |

No behavioural survivor remains in Task 6's new code: every mutation of a decision, filter, boundary, ordering,
state, exit code, payload field or diagnostic byte is killed by the M22–M29 schedule below.

## Manual schedule M22–M29 (plan-named, independently applied)

Procedure per row (all under `.devrun/pf/facts/task-6/mutations/`): save the original **bytes**
(`<id>-original`), apply exactly one contiguous subedit, run the row's named focused command(s), capture the
nonzero exit and the decisive assertion, restore those exact bytes by file rewrite (never
`git restore`/`checkout`), verify the SHA-256 matches the saved original, and rerun the same commands green.
Schedule: the driver under `$TMPDIR/mut/schedule.py`; machine-readable rows: `manual-mutations-summary.json`.

**Result: 45 distinct subedits, 45 killed, 0 survivors, 45/45 restored byte-identically.**

| ID | Subedit (applied alone) | Focused command(s) | Killed by |
| --- | --- | --- | --- |
| `M22-a` | the four PF flags become argparse-`required` | `test_pf_cli.py`, `test_pf_containment.py` | `test_pf_cli.py` |
| `M22-b` | keep only the last duplicate flag value | `test_pf_cli.py` | `test_pf_cli.py` |
| `M22-c` | an empty flag value stops being an input refusal | `test_pf_cli.py`, `test_pf_recorder.py` | `test_pf_cli.py` |
| `M22-d` | read the four flags after `--` as PF metadata | `test_pf_cli.py` | `test_pf_cli.py` |
| `M22-e` | accept an unknown/manual-pass flag on `seat-run-check` | `test_pf_containment.py` | `test_pf_containment.py` |
| `M22-f` | PF ahead of the base validation | `test_pf_cli.py`, `test_pf_recorder.py` | `test_pf_cli.py` |
| `M23-a` | stop at the first independent failure | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M23-b` | label an unavailable dependency `pass` | `test_pf_cli.py`, `test_pf_recorder.py` | both |
| `M23-c` | run capacity with an unresolved estimate/basis | `test_pf_cli.py`, `test_pf_recorder.py` | `test_pf_cli.py` |
| `M23-d` | label an inactive P4 `pass` | `test_pf_cli.py`, `test_pf_recorder.py`, `test_pf_ledger.py` | all three |
| `M23-e` | exempt the co-pm seat | `test_pf_cli.py` | `test_pf_cli.py` |
| `M24-a` | omit the first identity reread | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M24-b` | omit the post-hook reread | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M24-c` | compare only a 7-character HEAD prefix | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M24-d` | replace the snapshot with the changed bytes | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M24-e` | ignore the final history result | `test_pf_recorder.py`, `test_pf_ledger.py` | `test_pf_recorder.py` |
| `M25-a` | insert an executed row before PF | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M25-b` | delete the refusal log | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M25-c` | emit a start line for a refusal | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M25-d` | lose the `pf: ` reason prefix | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M25-e` | truncate the full log to the verdict line | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M25-f` | continue after a log write failure | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M25-g` | print a refused id despite a failed commit | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M25-h` | omit a payload field | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M26-a` | pass the caller stdin to the child | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M26-b` | pass a text stream instead of binary bytes | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M26-c` | append a second Pi/Codex prompt | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M26-d` | let a caller positional prompt through | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M26-e` | drop the CR/LF/NUL prompt-path refusal | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M27-a` | remove one original scrub name | `test_pf_recorder.py`, `test_seat_runs_process.py` | both |
| `M27-b` | scrub an identity variable | `test_seat_runs_process.py` | `test_seat_runs_process.py` |
| `M27-c` | omit the allowed `CLAUDE_CONFIG_DIR` | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M27-d` | retain an explicit empty config-dir override | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M27-e` | resolve the account from the process HOME | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M27-f` | leave the config dir set for account `a` | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M27-g` | borrow another lane's account | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M28-a` | turn an authorized spawn error into a refusal | `test_pf_recorder.py`, `test_seat_runs_process.py`, `test_seat_actor.py` | `test_seat_runs_process.py` |
| `M28-b` | drop signal forwarding | `test_pf_recorder.py`, `test_seat_runs_process.py` | both |
| `M28-c` | change a nonzero verdict to `ok` | `test_pf_recorder.py`, `test_seat_runs_process.py` | `test_seat_runs_process.py` |
| `M28-d` | lose the actor/address | `test_seat_runs_process.py`, `test_seat_actor.py` | `test_seat_actor.py` |
| `M28-e` | omit the final guard recheck in the write transaction | `test_pf_recorder.py`, `test_seat_runs_process.py`, `test_seat_actor.py` | `test_pf_recorder.py` |
| `M29-a` | resolve the basis on a default connection | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M29-b` | read the P4 history on a default connection | `test_pf_recorder.py` | `test_pf_recorder.py` |
| `M29-c` | make a served empty history fail | `test_pf_recorder.py`, `test_pf_ledger.py` | `test_pf_recorder.py` |
| `M29-d` | fake helper bypass: skip the actual recorder in the capture fixture | `test_pf_recorder.py` | `test_pf_recorder.py` |

Rows I rewrote once, recorded here: `M23-e`'s first form mutated a line that `evaluate` no longer contains
(`EDIT-MATCH-0`), so it was retargeted at the real `evaluate(...)` call site; `M24-b`'s first form added an
unreachable `if stage == "second"` block and was rewritten as one contiguous edit that clears the post-hook
result; `M28-e`'s first form did not reach the recorder's verifier, so `test_pf_recorder.py` was added to its
command set. `M22-a`, `M22-c`, `M22-f`, `M23-c`, `M24-e`, `M28-a`, `M28-c`, `M28-d` and `M29-c` were killed by
one of their named commands and survived the others by design (each row's `killed_by`/`survived` fields are in
`manual-mutations-summary.json`).

## Test/helper/count controls

`count-controls.json`: each of the five new unittest methods renamed `test_` → `_test_` in turn, discovered,
restored by byte rewrite, discovered again. Each suppression dropped discovery to **834** (the 835 gate fails)
and the restore returned an id-identical **835**.

The `M29-d` row is the plan's helper-integrity control: breaking `tests/pf_helpers.py`'s fake-harness capture
fails `test_pf_recorder.py` as a helper-integrity failure (the fake no longer records the owned stdin), not as a
product mutation kill.
