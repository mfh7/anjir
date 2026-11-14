# DONE — PF Task 5 (ship inactive P4 with immutable activation/history and named computed checks)

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, **Task 5**, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Governing pm answers:
`docs/evidence/pf/pr-1-pm-answers.md` (F8 — every anchor was re-recorded from this tree, so no plan or spec edit
was needed; F10 — `db.py`/`seat_runs.py` are class (a) for their in-process verifier) and
`docs/evidence/pf/cr-1-pm-answers.md` (minor 4 — R8 keeps an inactive P4 without reasons, so the reason cell is
restricted to `fail`, with a test that an inactive check renders no reason). Tree: local branch `pf` of the
writable root, start HEAD `b402ea7`. No push, no other git remote action, no network, no installs, no live
session, no `~/work` or `~/.anjir` read (only `/Users/user/.anjir/venv/bin/python` executed). Every command ran
with `< /dev/null`; stdout and stderr are separate files under `.devrun/pf/dev/` with a UTC timestamp in the file
name and a `.cmd` sidecar holding the exact argv, cwd and exit code. Facts: `.devrun/pf/facts/task-5/`. Task 5's
**VPS gate is the pm's step and was not run here** (§4). Task 6 was not started.

## 1. Commits

| sha | subject | role |
| --- | --- | --- |
| `127b113` | `feat(pf): add inactive named containment capability contract` | **Task 5's plan-expected subject** |
| `706f4e6` | `docs(pf): record Task 5 manual mutation dispositions and class (a) mutmut evidence` | mutation evidence (brief step 4) |

Changed product/test paths: `anjirlib/core/db.py`, `anjirlib/core/seat_runs.py`, `anjirlib/core/preflight.py`,
`tests/test_pf_ledger.py` (+2 methods), new `tests/test_pf_containment.py` (+1 method), plus
`docs/evidence/pf/dev-5-mutmut/`. `BRIEF.md` stays untracked. Nothing else was touched — no recorder, CLI,
capacity, packaging, process, template, roadmap, CHANGELOG or Pi-extension file.

## 2. Step 1 — full suite once first: **done** (`Ran 827`, `OK`)

`.devrun/pf/dev/20261019T022710Z-S-baseline.*`, exit 0:

```
Ran 827 tests in 193.439s
OK
```

That is the brief's expected base and the plan's Task 4 end state (827).

## 3. Per plan step

### Step 1 — failing tests first: **done** (three methods red)

`tests/test_pf_ledger.py` adds exactly `PFLedgerTest.test_p4_activation_and_history` (AC13) and
`PFLedgerTest.test_served_ledger_isolation_gap` (AC19); the new `tests/test_pf_containment.py` adds exactly
`PFContainmentTest.test_named_run_check_result_matrix` (AC14). All AC13/AC14/AC19 cases are table-driven
subTests with no truncated matrix:

- **AC13**: the capability is a code constant (every plausible environment spelling set, then a module reload,
  and the constant stays `False`); inactive writes no cutoff and never reads as active; the inactive result is
  `inactive`, reason-free, never `pass`, and renders no reason cell; capable startup initializes one immutable
  cutoff (later startups, restarts and earlier clock values all keep the first epoch) with **no backfill** of
  earlier rows; two simultaneous connectors keep exactly one cutoff; capability removed with a stored cutoff
  fails closed with the exact `P4: PX8 containment capability unavailable`; missing metadata that cannot be
  initialized, corrupt/unreadable metadata and a read error are all exit-2 refusals; the history matrix covers
  before/equal/after the cutoff, both projects and slices, refusal/pm kinds, `pass`/null/`fail`/`error`, an older
  unpassed row, and open rows of every age with **zero** `os.kill`/`os.getpgid` calls; ties order by `(started_at,id)`;
  a completion committed before the final read refuses; a ledger read error is a `ledger` reason; a pre-PF
  read-only ledger fails closed.
- **AC19**: a real external Git fixture supplies project identity; A is served via `ANJIR_DB` and B is created at
  the default `<fresh-HOME>/.anjir/state.db` with `ANJIR_DB` unset only inside that leg (fresh HOME under the
  test's own temporary directory, assertion that no default ledger pre-exists and that `db.db_path()` resolves
  there before connect); a named basis only in A refuses when B serves; B's empty history permits first-of-kind
  for the same model/phase; both initialize their own cutoff; an unpassed post-cutoff row only in A blocks A and
  not B (the accepted gap).
- **AC14**: inactive returns 2 with the exact diagnostic and writes nothing (no query, no mark); true+true is
  `pass`/0 with one atomic mark; false or explicitly missing enforcement/self-test is `fail`/1; an unrecognized,
  empty or identity-mismatched response is `error`/2; a query/transport error replaces an earlier pass with
  `error`; a later failure replaces a pass; report/denial/tag/owner words never change the verdict; a later
  parallel active row does not contaminate the named ended run; unknown/active/foreign/refusal/pm targets are
  rejected before any query and never mutated; the production adapter is unavailable and the whole check ends as
  a stored `error`; a persistence failure returns 2 and claims no updated mark; the stored detail is escaped,
  bounded and one physical line; `store_containment` replaces atomically, refuses an unknown state and honours a
  caller rollback; the signature carries no manual-pass/owner/force/override input; every diagnostic byte is
  pinned; a legacy read-only executed row is still an eligible target.

Red (real missing-behaviour failures), `.devrun/pf/dev/20261019T024035Z-F-test_pf_ledger-red.*` (exit 1) and
`…T024042Z-F-test_pf_containment-red.*` (exit 1):

```
ERROR: test_served_ledger_isolation_gap (...) AttributeError: module 'anjirlib.core.db' has no attribute 'pf_activation'
ERROR: test_p4_activation_and_history (...) AttributeError: module 'anjirlib.core.seat_runs' has no attribute 'pf_containment_reasons'
Ran 5 tests in 1.311s / FAILED (failures=1, errors=14)

ERROR: test_named_run_check_result_matrix (...) AttributeError: <module 'anjirlib.core.preflight'> does not have the attribute 'PX8_PF_CONTAINMENT_V1'
Ran 1 test in 0.036s / FAILED (errors=1)
```

### Step 2 — implement: **done as written**

- `db.pf_activation(conn, *, capable, now)`: reads the singleton cutoff; `capable=False` never writes and returns
  `None`, but a stored cutoff raises `AnjirError("P4: PX8 containment capability unavailable", 2)`; `capable=True`
  stores `now` once inside a short `db.tx` that **re-reads under the write lock**, so simultaneous connectors keep
  one epoch and restarts never reset it; corrupt (`_pf_cutoff` rejects bool/str/non-finite), unreadable and
  uninitializable metadata are exit-2 `AnjirError`s. No `user_version` change, no backfill, no install-time epoch.
- `seat_runs.pf_containment_reasons(conn, project_id, slice, cutoff)`: `project_id IS ? AND slice=? AND
  started_at>? AND ended_at IS NOT NULL` plus the executed-only predicate, `ORDER BY started_at, id`; a fresh
  read each call; `pass` rows are clean, `fail`/`error`/null produce the exact R8 message; a ledger error is a
  `ledger` reason. No PID/process/liveness probe anywhere.
- `seat_runs.pf_check_target(conn, project_id, run_id)`: exactly one row of this project, `kind='executed'`
  (legacy null kind reads as executed via `db._col`), non-null `ended_at`, else `ValueError` with a fixed message
  and no write. `seat_runs.store_containment(conn, run_id, state, checked_at, detail)`: `pass`/`fail`/`error`
  only, detail escaped with the one shared `preflight.one_line` and bounded to 2000 characters, caller transaction
  when open, else a short `db.tx`.
- `preflight`: `PX8_PF_CONTAINMENT_V1 = False` (code constant, never an env/CLI value), `P4_INACTIVE_NOTICE`,
  `P4_INACTIVE_STDERR`, frozen `ContainmentEvidence`, `ContainmentUnavailable`, `query_px8_containment` (raises —
  no fabricated PX8 API), `p4_check(capable, reasons) -> (Check, notice|None)` (`inactive` with no reasons and
  never `pass`; capable renders `fail` with the reasons or `pass`), `containment_result(target, evidence)` (identity
  first, then completeness/state; informational text never forces a pass) and `check_named_run(run_id, *, conn,
  project_id, stdout, stderr)` (inactive 2 with the exact diagnostic before any target/query/mark; pass 0/fail 1/
  error 2; persistence failure 2 with `record error` and no result line).
- `seat_runs._reason_text` now renders `fail` checks only (cr-1 minor 4), so an inactive check contributes no
  reason cell.
- The existing Task 1 assertion that pinned the old `inactive` rendering was updated to the new contract, and the
  Task 1 method count and every other old report assertion are unchanged.

Focused commands, all green: `F test_pf_ledger.py` `Ran 5 tests, OK`
(`…T024252Z-F-test_pf_ledger-3.*`), `F test_pf_containment.py` `Ran 1 test, OK`
(`…T024841Z-F-test_pf_containment-3.*`), neighbours `F test_pf_recorder.py` 2 OK, `F test_preflight.py` 4 OK,
`F test_seat_runs.py` 12 OK, `F test_seat_actor.py` 6 OK (`…T024300Z`, `…T024303Z`, `…T024304Z`,
`…T0330*Z-F-test_seat_actor-1.*`).

### Step 3 — suite and mutation schedule: **done**

- `S` after implementation: `…T024310Z-S-830.*` exit 0, `Ran 830 tests in 197.869s`, `OK`; again after the last
  test strengthening `…T032516Z-S-830-2.*`, exit 0, `Ran 830`, `OK`.
- **M19–M21, manual, plan-named** (`.devrun/pf/facts/task-5/mutations/`, committed summary
  `docs/evidence/pf/dev-5-mutmut/manual-mutations-summary.json`, schedule
  `manual-mutation-schedule.json`): **26 independent subedits, 26 killed, 0 survivors, 26/26 restored
  byte-identically** (SHA-256 compared against the saved original after each byte rewrite, never
  `git restore`/`checkout`; the same focused command rerun green each time).

| ID | Subedits | Killed | Survivors |
| --- | --- | --- | --- |
| M19 (activation/capability) | 9 | 9 | 0 |
| M20 (history) | 9 | 9 | 0 |
| M21 (named check) | 8 | 8 | 0 |
| **total** | **26** | **26** | **0** |

  Two of my own mutants were rewritten once, and I record it: `M20-g` (a liveness probe) first used `os.kill`
  with an argument that raised immediately, so the mutant survived; rewritten to reach `os.kill` it is killed by
  `[call(163, 0), …] != [] : an open row never triggers a liveness probe`. `M20-h` (cache) was first scheduled as
  two disjoint edits; rewritten as one contiguous cache edit it is killed. The first sweep also ran with a
  path instead of a discovery pattern (exit 5, `Ran 0 tests`), so every row was rerun with the correct pattern;
  no row from that sweep is reported as evidence.

- **mutmut (class (a) per pm answer F10)**: the plan's slice table says no mutmut, but F10 re-classified
  `db.py`/`seat_runs.py` for their in-process verifier, and Task 5's `preflight.py` section is verified in-process
  by `test_pf_containment.py` too. I ran both. Three scratch copies under TMPDIR (`$TMPDIR/mm-pf`, `mm-sr`,
  `mm-db`), `setup.cfg` with `source_paths` + `pytest_add_cli_args_test_selection` + `also_copy`, and
  `uvx --offline --python 3.12 --with pytest mutmut==3.8.0 run`:

| Copy | Killed | Survived | `no tests` | New-code survivors |
| --- | --- | --- | --- | --- |
| `preflight.py` | 225 | 54 | 1626 | 1 |
| `seat_runs.py` | 1093 | 86 | 4 | 16 |
| `db.py` | 235 | 145 | 256 | 4 |

  All 21 new-code survivors are equivalent, each with a disposition and a probe
  (`.devrun/pf/dev/*probe-sql-case.out`): SQL keyword/identifier case flips (`db` 4, `seat_runs` 14),
  `sqlite3.Row` key case flips (`seat_runs` 2), and one redundant `Check("P4", "inactive")` spelling whose
  `reasons` default is already `()`. Every survivor outside Task 5's new code belongs to earlier tasks' verifiers.
  Details: `docs/evidence/pf/dev-5-mutmut/DISPOSITIONS.md`, with the three `mutmut-*-results.txt` files.
  Mutmut first needed three configuration corrections of mine (deprecated `paths_to_mutate`, then a missing
  `anjir.py` in `also_copy`, then a comma-separated `also_copy` that mutmut read as one path); each failure is in
  `$TMPDIR/*/run.log`, outside the repo, and no product file was mutated by those attempts.

- **Test/helper/count controls** (`test-helper-count-controls.json`, `count-controls.json`): three pinned-literal
  mutations each failed their own F command and passed after a byte-exact restore; each of the three new methods
  renamed `test_`→`_test_` in turn dropped discovery to **829** (the 830 gate fails) and restored to an
  id-identical **830**.
- **Discovery**: `.devrun/pf/facts/task-5/discovery-830.txt` (830 ids) vs a fresh `git clone` of `b402ea7`
  (`count=827`); `discovery-diff.txt` shows **only** the three new ids — no legacy method removed, renamed or
  skipped.

### Step 4 — full suite once more: **done** (`Ran 830`, `OK`)

- `.devrun/pf/dev/20261019T033035Z-S-830-final.*`, exit 0 — `Ran 830 tests in 196.483s`, `OK`.
- Clean clone of `706f4e6` under TMPDIR (`git status --short` empty), exit 0 —
  `Ran 830 tests in 200.084s`, `OK` (`.devrun/pf/dev/final-clean-clone-S-830.{out,err}`).

**Final: `Ran 830`, `OK`** — the plan's expected count (827 + 3).

### Step 5 — documentation gates

- `T` (traceability): `.devrun/pf/dev/*T-traceability.*` and `*T-final.*`, exit 0 —
  `OK: 10 requirements, 20 criteria, 9 tasks`.
- `git diff --check`: `*diff-check.*` and `*diff-check-2.*`, exit 0.

### Scope

Only `anjirlib/core/{db,seat_runs,preflight}.py`, `tests/test_pf_ledger.py`, the new `tests/test_pf_containment.py`
and `docs/evidence/pf/dev-5-mutmut/` changed. No launcher consults the new code: Task 6 owns CLI dispatch and the
recorder notice. P4 remains a code-owned constant `False`; **no P4 coverage or activation is claimed** — AC15
stays the future hands-on gate, and the fixture passes here prove the contract, not a live PX8 run.

## 4. VPS dev gate — for the pm (not run here)

Task 5's host line is "both; default-home leg POSIX only". In a separate disposable copy of `706f4e6` with
external scratch, as dev, never a live session, no installs, with `PF_PY` the VPS's installed ≥3.12 interpreter
and the plan's "Future execution variables" exported (`PF_ROOT`, `TMPDIR`, `HOME="$PF_EXTERNAL_SCRATCH/home"`,
`ANJIR_DB="$PF_EXTERNAL_SCRATCH/state.db"`, `PYTHONDONTWRITEBYTECODE=1`). Per `docs/evidence/pf/dev-2-gate.md`
the `dev` account's PATH needs its own `rg` (or `~/.cache/opencode/bin` on PATH) until it has one; otherwise 23
containment/gate tests fail with `rg failed (127)`.

```sh
# 1. Full suite (expected: Ran 830 tests, OK, exit 0)
"$PF_PY" -B -m unittest discover -s tests -t tests < /dev/null

# 2. Task 5 focused verifiers (expected: test_pf_ledger Ran 5 OK; test_pf_containment Ran 1 OK)
"$PF_PY" -B -m unittest discover -s tests -p test_pf_ledger.py < /dev/null
"$PF_PY" -B -m unittest discover -s tests -p test_pf_containment.py < /dev/null

# 3. Neighbouring PF verifiers that must stay green (test_preflight Ran 4 OK; test_pf_recorder Ran 2 OK;
#    test_seat_runs Ran 12 OK; test_seat_actor Ran 6 OK)
for p in test_preflight.py test_pf_recorder.py test_seat_runs.py test_seat_actor.py; do
  "$PF_PY" -B -m unittest discover -s tests -p "$p" < /dev/null
done

# 4. Traceability (expected: OK: 10 requirements, 20 criteria, 9 tasks, exit 0)
"$PF_PY" -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md docs/plans/2026-10-18-anjir-pf.md < /dev/null

# 5. The AC19 default-home leg is inside the ledger verifier above; it is POSIX-scoped and creates its own
#    fresh HOME under the test's temporary directory, so no live ~/.anjir is read on either host.

# 6. The M19-M21 manual schedule (26 subedits: save original bytes, apply one subedit, run the focused command,
#    restore by byte rewrite, rerun green) and the test/count controls, as recorded in
#    docs/evidence/pf/dev-5-mutmut/DISPOSITIONS.md. The schedule is manual-mutation-schedule.json; the Mac driver
#    lives outside every git tree in this run's TMPDIR as mutate5.py / mutate5b.py / controls5.py / count5.py and
#    hard-codes this copy's ROOT and PY, so point those two constants at the VPS copy and interpreter.

# 7. The class (a) mutmut runs (three scratch copies under TMPDIR, each with its own setup.cfg; pm answer F10):
#    source_paths=anjirlib/core/{preflight,seat_runs,db}.py, pytest_add_cli_args_test_selection = the modules'
#    in-process verifiers, also_copy = anjirlib, tests, anjir.py.
#    HOME="$PF_EXTERNAL_SCRATCH/home" PYTHONDONTWRITEBYTECODE=1 \
#      uvx --offline --python 3.12 --with pytest mutmut==3.8.0 run --max-children 6
#    Compare with docs/evidence/pf/dev-5-mutmut/mutmut-{preflight,seat_runs,db}-results.txt; every new-code
#    survivor there is dispositioned equivalent with the SQL/Row case probes.

# 8. §2.4 host gate (expected RESULT pass), after the pm creates the SCRATCH directory
sh scripts/gate.sh pf "$PF_GATE_SCRATCH" 706f4e6 830 < /dev/null
```

## 5. Ambiguities and mistakes

Ambiguities: `.devrun/pf/plan-ambiguities.md`, Task 5 items 1–10 (mutmut vs the plan's class table,
`p4_check` not being in the interface list, where the inactive notice is printed, `pf_check_target`'s dict keys,
`store_containment` transaction ownership, `containment_result` fallback detail phrases, the unavailable-error
type, legacy read-only ledgers in P4 history, the `fail`-only reason cell, and AC19's default-HOME leg).

### Mistakes I made in this run

1. **My mutation driver passed a path, not a discovery pattern.** The first sweep used
   `discover -s tests -p tests/test_pf_ledger.py`, so every run exited 5 with `Ran 0 tests`; every row looked
   "killed" and "green" at the same time. I deleted all of that sweep's logs, fixed the driver to use the
   basename, and reran all 26 rows; nothing from the broken sweep is reported. The corrected rows are the ones in
   `manual-mutations-summary.json`.
2. **One mutant was a non-mutant.** `M20-g`'s first form called `os.kill` with an argument that raised before
   the call, so it survived for the wrong reason; I rewrote the subedit so the probe really happens (killed, with
   the recorded `call(...)` list) instead of "justifying" the survivor.
3. **One scheduled pair was split across two disjoint edits.** `M20-h` as first written needed a module-level
   cache plus a second edit; I merged it into one contiguous cache edit and reran it, so the row is one subedit.
4. **Three of my own test expectations were wrong, not the product** (each preserved in its red log): a
   `pf_containment_reasons` case asserted a detail string the fixture never stored; an AC19 case expected
   project B to hold a row it never inserted; and a `store_containment` case assumed a rolled-back transaction
   left the previous detail rather than the fixture's own pre-state. Corrected in the test file.
5. **Mutmut needed three configuration fixes of mine** before it ran at all: the deprecated
   `paths_to_mutate`/`tests_dir` keys, a missing `anjir.py` in `also_copy` (so `import anjir` failed inside
   `mutants/`), and a comma-separated `also_copy` value that mutmut read as a single path. All three were in
   scratch copies under TMPDIR; no product file was touched by them.
6. **My first assertions for the new diagnostics were too thin, and mutmut found it.** The first mutmut run left
   43 survivors in `containment_result`/`check_named_run` (message bytes, the `_bounded` limit, the print
   targets). I added the byte-pinned diagnostics, the bounded-detail assertions, the caller-transaction assertions
   and the `p4_check` capable-state assertions, then reran mutmut to 21 equivalent-only survivors. All of that
   strengthening is inside the feature commit `127b113` (it was done before committing), and the final `S` ran on
   the committed tree.

No plan, spec, decision, process, template, capacity, packaging, roadmap, CHANGELOG or Pi-extension file was
touched, and no recorder/CLI/ledger behaviour outside Task 5's contract changed. Task 6 was not started.

OK
