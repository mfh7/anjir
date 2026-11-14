# DONE — PF Task 4 (P3 stored-root, HEAD and closed harness handoff adapters)

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, **Task 4**, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Governing pm answers:
`docs/evidence/pf/pr-1-pm-answers.md` (F8 applies — every anchor was re-recorded from this tree; no plan or
spec edit was needed). Tree: local branch `pf` of the writable root, start HEAD `ed5c2d5`. No push, no other
git remote action, no network, no installs, no live session, no `~/work` or `~/.anjir` read (only
`/Users/user/.anjir/venv/bin/python` executed). Every command ran with `< /dev/null`; stdout and stderr are
separate files under `.devrun/pf/dev/` with a UTC timestamp in the file name and a `.cmd` sidecar holding the
exact argv, cwd and exit code. Facts: `.devrun/pf/facts/task-4/`. Task 4's **VPS gate is the pm's step and was
not run here** (§4). Task 5 was not started.

## 1. Commits

| sha | subject | role |
| --- | --- | --- |
| `30568db` | `feat(pf): bind stored brief head model and harness input` | **Task 4's plan-expected subject** |
| `d5d9bf1` | `test(pf): root the slice from the log and pin per-option arity` | mutation-driven follow-up (see §5, mistake 1) |
| `c49a520` | `docs(pf): record Task 4 manual mutation dispositions and count controls` | mutation evidence (brief step 4) |

Changed product/test paths: `anjirlib/core/preflight.py`, `tests/test_pf_recorder.py` (new),
`tests/pf_helpers.py` (adds `git_commit`), plus `docs/evidence/pf/dev-4-mutmut/`. `BRIEF.md` stays untracked.

## 2. Step 1 — full suite once first: **done** (`Ran 825`, `OK`)

`.devrun/pf/dev/20261019T005350Z-S-baseline.*`, exit 0:

```
Ran 825 tests in 191.280s
OK
```

That is the brief's expected base and the plan's Task 3 end state (825).

## 3. Per plan step

### Step 1 — failing tests first: **done** (two methods red)

`tests/test_pf_recorder.py` adds exactly the two planned methods,
`PFRecorderTest.test_p3_stored_bytes_cwd_head_vs_flag_and_root` (AC10) and
`PFRecorderTest.test_p3_harness_argv_matrix` (AC11), table-driving every subcase the plan and AC10/AC11 name,
with no truncated matrix. Fixtures: root-commit repository X, X's second worktree (`x2`) advanced by its own
commit, unrelated repository Y with a genuinely different root tree, symlinks (contained, escaping, into a tree,
log file), stored copies (nested, untracked, CRLF, wrong slice), a dirty unrelated file, and the served ledger
rows for the Pi continuation link. All of it is created under the test's own temporary directory through
`pf_helpers` with isolated Git config, `DEVNULL` stdin and `timeout=10`.

Red (real missing-behaviour failure), `.devrun/pf/dev/20261019T010751Z-F-test_pf_recorder-red2.*`, exit 1:

```
ERROR: test_p3_harness_argv_matrix (...)
AttributeError: module 'anjirlib.core.preflight' has no attribute 'read_brief'
ERROR: test_p3_stored_bytes_cwd_head_vs_flag_and_root (...)
AttributeError: module 'anjirlib.core.preflight' has no attribute 'read_brief'
Ran 2 tests in 0.504s
FAILED (errors=2)
```

The earlier red run `…T010654Z-F-test_pf_recorder-red` is kept: it also exposed one fixture bug of mine (X and
Y had identical empty root trees, so `sessions.project_id` gave both the same root-commit identity); Y now has
its own committed root file.

### Step 2 — implement: **done as written**

- `BriefSnapshot(path, data, sha256)` (frozen) and `read_brief(path)`: **one** supplied-byte read yields both
  the bytes and the hash; the bytes stay in memory and are never serialized into `pf_json`.
- `Handoff(harness, argv, stdin_bytes, pi_session_dir, reasons)` (frozen). `stdin_bytes=None` means DEVNULL,
  bytes (even `b''`) mean the recorder-owned binary brief stream.
- `bind_brief_head(snapshot, cwd, log, slice, project_id, expected_head, env) -> (Check, dict)`, returning the
  observed `slice_root`/`observed_head`. Order: project identity, root convention, stored copy, cwd HEAD.
  - Slice root: Git top-level discovery from the **log's parent** (`_nearest_existing` when that parent is
    missing), resolved. Lexical containment first, then resolved containment of the log directory, then a
    symlinked log file resolving outside `<root>/.devrun/<slice>/`.
  - Project identity is compared **before** any convention or stored-copy diagnostic, using
    `sessions.project_id` on the discovered root (current root-commit behaviour). `project_id=None` refuses
    ("no resolvable project") — the `no-project` override cannot make PF pass.
  - Stored copy: regular files only, recursive, symlink targets must resolve inside the briefs directory,
    tracking not required, compared against the **owned** snapshot bytes.
  - HEAD: `git -C <cwd> rev-parse HEAD` only (never the log root's), prefix match case-insensitive at check
    time; an absent/invalid expected value refuses.
- `recheck_identity(snapshot, cwd, observed_head, env)`: exact current bytes and full HEAD equality; IO error
  counts as changed; the snapshot is never replaced with the changed bytes.
- `build_handoff(argv, model, snapshot, cwd, env, conn, project_id, slice, seat)` with R7's closed grammar as
  product tables (`HARNESS_MODES`, `CLAUDE/PI/CODEX_VALUE_OPTIONS`, `..._SWITCHES`, `OPTION_ALIASES`,
  `MODEL_OPTIONS`), one canonical option per alias set, `=VALUE` only on long options, no bare `--`, no
  unknown option guessing, no positional prompt, exactly one model equal to the recorded model.
  - Pi: `--provider` must equal the model prefix; `--session-dir` goes through P1's directory inspection;
    `-c`/`--continue` requires that directory and an earlier **ended executed** Pi row of the same
    project/slice/seat/model whose `pf_json.pi_session_dir` equals it (refusal, open, other seat/model/project/
    slice and null historical metadata all refuse); `pi_session_dir` is reported for fresh and continued runs.
  - Claude: `argv` unchanged, `stdin_bytes` = the checked brief bytes, no appended prompt.
  - Pi/Codex: `stdin_bytes=None` (DEVNULL) and exactly one appended argument
    `Read <brief> and do exactly what it says. Work only in <cwd>.` with the absolute checked path and the
    actual absolute cwd, no shell quoting; CR/LF/NUL in either path refuses.
  - Unsupported harness (including `opencode`, `sh -c`, `env`, a launcher script) is the bare
    `harness not supported` (P3 code `harness`); other failures use the R7 `argv`/`model`/`prompt` families.
  No harness was run to learn a CLI.

### Step 3 — focused commands and suite: **done**

- `F test_pf_recorder.py`: red above, then green — `.devrun/pf/dev/20261019T011237Z-F-test_pf_recorder-6.*`
  (`Ran 2 tests`, `OK`, exit 0) and the final
  `.devrun/pf/dev/20261019T013114Z-F-test_pf_recorder-12.*` (`Ran 2 tests`, `OK`).
- `S`: `.devrun/pf/dev/20261019T011250Z-S-827.*`, exit 0 — `Ran 827 tests in 196.950s`, `OK`.
- Discovery: `.devrun/pf/facts/task-4/discovery-827.txt` (827 ids) vs a fresh `git clone` of `ed5c2d5`
  (`count=825`). `discovery-diff.txt` shows **only** the two new ids; no legacy method removed, renamed or
  skipped.

### Step 4 — mutations M14–M18: **done** (93 subedits, 93 killed, 0 survivors)

Procedure per row (all under `.devrun/pf/facts/task-4/mutations/`): save the original **bytes**
(`<id>-original`), apply exactly one subedit, run
`/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -p test_pf_recorder.py < /dev/null`,
capture the nonzero exit and the named assertion (`<id>-red.log`), restore those exact bytes by file rewrite
(never `git restore`/`checkout`), verify the SHA-256 matches the saved original, and rerun the same command
green (`<id>-green.log`). Committed dispositions: `docs/evidence/pf/dev-4-mutmut/DISPOSITIONS.md`, with
`manual-mutations-summary.json` and `manual-mutation-schedule.json`.

| ID | Subedits | Killed | Survivors |
| --- | --- | --- | --- |
| M14 (root/HEAD binding) | 7 | 7 | 0 |
| M15 (stored-copy search) | 6 | 6 | 0 |
| M16 (argv decision) | 7 | 7 | 0 |
| M17 (option table: one deletion + one arity swap per accepted option, plus 3 named rows) | 61 | 61 | 0 |
| M18 (Pi link) | 12 | 12 | 0 |
| **total** | **93** | **93** | **0** |

Every restored file hashes identically to its saved original (93/93). Two rows survived on the first sweep and
are the reason for commit `d5d9bf1`; see §5.

**No mutmut**, reason recorded in `docs/evidence/pf/dev-4-mutmut/classification.txt`: the named verifier
`tests/test_pf_recorder.py` creates real Git repositories/worktrees and symlinks through `pf_helpers` and
exercises the production Git subprocess adapter, so `preflight.py` is class **(b)** by `docs/process.md` §2.3.
The plan states there are no class (a) modules and no mutmut stanzas for this slice, and pm answer F10
re-classified only `db.py`/`seat_runs.py` for Task 1. The plan's M14–M18 manual schedule is therefore the
required evidence and is what I ran.

**Test/helper/count controls** (`.devrun/pf/facts/task-4/controls/`, committed summary
`test-helper-count-controls.json`, prose `count-control.log`):

| Control | Subedit | Result |
| --- | --- | --- |
| C1 | one pinned literal in `tests/test_pf_recorder.py` (`["stored-brief"]` → `["stored-copy"]`) | F fails (`FAILED (failures=1)`, case "an escaping symlink is not a stored copy"); restored, `OK` |
| C2 | `pf_helpers.git_fixture` returns a path that is not the repository it made | F errors (`FAILED (errors=2)`, `CalledProcessError ... rev-parse HEAD ... exit status 128`); restored, `OK` |
| C3 | `pf_helpers.git` returns stderr instead of stdout | F errors (`FAILED (errors=2)`, `CalledProcessError ... git add identity.txt`); restored, `OK` |
| C4 | one new method's `test_` renamed to `_test_` | discovery **826** (the 827 count gate fails); restored, **827** |

### Step 5 — full suite once more: **done** (`Ran 827`, `OK`)

- `.devrun/pf/dev/20261019T014921Z-S-827-final.*`, exit 0 — `Ran 827 tests in 191.919s`, `OK`.
- `.devrun/pf/dev/20261019T021448Z-S-827-at-c49a520.*` (at the evidence commit), exit 0 —
  `Ran 827 tests in 196.438s`, `OK`.
- `.devrun/pf/dev/20261019T021500Z-S-final-clean-clone.*` in a fresh `git clone` of `c49a520` under TMPDIR
  (`git status --short` empty), exit 0 — `Ran 827 tests in 194.113s`, `OK`.

**Final: `Ran 827`, `OK`** — the plan's expected count (825 + 2).

### Step 6 — documentation gates

- `T` (traceability): `.devrun/pf/dev/20261019T021112Z-T-traceability.*`, exit 0 —
  `OK: 10 requirements, 20 criteria, 9 tasks`.
- `git diff --check`: `.devrun/pf/dev/20261019T021112Z-diff-check.*`, exit 0.

### Scope

Only `anjirlib/core/preflight.py`, `tests/test_pf_recorder.py`, `tests/pf_helpers.py` and
`docs/evidence/pf/dev-4-mutmut/` changed. No recorder, CLI, ledger, db, capacity, packaging, process, template,
roadmap, CHANGELOG or Pi-extension file was touched; no launcher consults the new adapters until Task 6.

## 4. VPS dev gate — for the pm (not run here)

Task 4's host line is "both"; the brief reserves the VPS gate for the pm. In a separate disposable copy of this
branch head (`c49a520`) with external scratch, as dev, never a live session, no installs, with `PF_PY` the
VPS's installed ≥3.12 interpreter and the plan's "Future execution variables" exported (`PF_ROOT`, `TMPDIR`,
`HOME="$PF_EXTERNAL_SCRATCH/home"`, `ANJIR_DB="$PF_EXTERNAL_SCRATCH/state.db"`,
`PYTHONDONTWRITEBYTECODE=1`). Per `docs/evidence/pf/dev-2-gate.md` the `dev` account's PATH needs its own `rg`
(or `~/.cache/opencode/bin` on PATH) until it has one; otherwise 23 containment/gate tests fail with
`rg failed (127)`.

```sh
# 1. Full suite (expected: Ran 827 tests, OK, exit 0)
"$PF_PY" -B -m unittest discover -s tests -t tests < /dev/null

# 2. Task 4 focused verifier (expected: Ran 2 tests, OK, exit 0)
"$PF_PY" -B -m unittest discover -s tests -p test_pf_recorder.py < /dev/null

# 3. Neighbouring PF verifiers that must stay green (expected: test_preflight Ran 4 OK; test_pf_ledger Ran 3 OK)
"$PF_PY" -B -m unittest discover -s tests -p test_preflight.py < /dev/null
"$PF_PY" -B -m unittest discover -s tests -p test_pf_ledger.py < /dev/null

# 4. Traceability (expected: OK: 10 requirements, 20 criteria, 9 tasks, exit 0)
"$PF_PY" -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md docs/plans/2026-10-18-anjir-pf.md < /dev/null

# 5. The M14-M18 manual schedule and the test/helper/count controls, as recorded in
#    docs/evidence/pf/dev-4-mutmut/DISPOSITIONS.md (93 subedits: save original bytes, apply one subedit, run the
#    focused command, restore by byte rewrite, rerun green). The schedule is
#    docs/evidence/pf/dev-4-mutmut/manual-mutation-schedule.json; the Mac driver lives outside every git tree in
#    this run's TMPDIR as mutate4.py and hard-codes this copy's ROOT and PY, so point those two constants at the
#    VPS copy and interpreter. Procedure: DISPOSITIONS.md §"Procedure".

# 6. §2.4 host gate (expected RESULT pass), after the pm creates the SCRATCH directory
sh scripts/gate.sh pf "$PF_GATE_SCRATCH" <this task's commit> 827 < /dev/null
```

## 5. Ambiguities and mistakes

Ambiguities: `.devrun/pf/plan-ambiguities.md`, Task 4 items 1–13 (null snapshot as a refusal, refused
`Handoff` shape, duplicate-option diagnostics naming the first spelling, `=VALUE` on short options, duplicate
`--model` sharing the one message, Pi provider matching, Pi session-dir message family, continuation ignoring
phase, `_nearest_existing` for a missing log parent, symlinked log file, `observed` keys, empty brief,
adapter-level scope until Task 6).

### Mistakes I made in this run

1. **Two mutations survived my first sweep because my root discovery was wrong for the task.** `M14-e`
   (log-root HEAD instead of cwd HEAD) and `M15-e` (wrong slice searched for the stored copy) could not be
   seen while `bind_brief_head` discovered the slice root from **cwd**: with a single repository there is no
   difference, and the "wrong slice" row then failed for the wrong reason. R7 says "enumerate root by Git
   top-level discovery from the existing log parent", so the root now comes from the log's parent; both rows
   are killed and I added the two subcases that separate them (second X worktree as cwd; briefs directory
   following the requested slice). Fixed in `d5d9bf1`.
2. **A control mutation wrote fixture Git state into this copy's own `.git`.** My first C3 subedit deleted
   `-C repo` from `pf_helpers.git`, so Git ran in the writable root: it created three empty commits
   (`34ebde3`, `dd8796a`, `ba02b1f`, author `pf-fixture`) on `pf`, a `side` branch and a linked worktree
   `x2`. This is exactly what the brief forbids. What I did: saved the intended follow-up message, reset the
   branch to `30568db`, removed `.git/worktrees/x2`, deleted the `side` branch, removed the four loose fixture
   commit objects and the fixture reflog lines, then verified the repository is byte-for-byte equivalent to a
   fresh clone: `git fsck --dangling` now reports the *same* dangling set as a fresh `git clone` of the same
   commit (diff empty), `git for-each-ref` shows only `refs/heads/pf` plus the pre-existing tags, no
   `.git/worktrees`, and no commit by `pf-fixture` remains. The follow-up commit was then re-created normally
   as `d5d9bf1`. C3 was rewritten to misdirect the capture destination instead of unanchoring the command, and
   every control was re-run afterwards with the repository re-verified clean.
3. **Three of my own fixture expectations were wrong, not the product** (each preserved in a red log): a project
   mismatch test built a case where the log had no Git root at all, so it failed as a missing-root rather than
   an identity mismatch; the Pi continuation rows all shared one directory so the "unbound" shapes were
   satisfied by an earlier valid row; and one recheck subcase wrote the same bytes back and then expected
   `changed`. Corrected in the test file.
4. **I committed the feature before the mutation sweep.** The plan's step order is tests → code → mutations →
   evidence; my feature commit `30568db` therefore does not contain the two subcases the sweep showed I was
   missing, which is why a separate `test(pf):` commit exists instead of an amended one. Both are local and
   unpushed; nothing was amended.
5. **One diagnostic wording changed late.** P3 `prompt` messages for an unusable path were first phrased
   "harness argv already carries a positional prompt: ...", which is wrong for a path problem; they now read
   `P3: harness prompt path <p> is not an unambiguous absolute path` (and the working-directory variant). The
   family code is unchanged.

No plan, spec, decision, process, template, capacity, packaging, roadmap, CHANGELOG or Pi-extension file was
touched, and no recorder/CLI/ledger behaviour changed. Task 5 was not started.

OK
