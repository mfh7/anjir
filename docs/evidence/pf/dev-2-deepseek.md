# DONE — PF Task 2 (P1 directory inspection and literal brief decisions)

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, Task 2, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Governing answers: `docs/evidence/pf/pr-1-pm-answers.md`
(F8 applies — anchors re-recorded from this tree). Tree: local branch `pf` of the writable root, start HEAD
`e4aaf0d`. No push, no other git remote action, no network, no installs, no mutmut (class (b) module, see below).
Every command ran with `< /dev/null`, and its stdout/stderr/exit code is under `.devrun/pf/dev/` with a UTC
timestamp in the file name (a `.cmd` sidecar records the exact argv, cwd and exit). Facts:
`.devrun/pf/facts/task-2/`.

## Commits

| sha | subject |
| --- | --- |
| `105c8a1` | `feat(pf): validate final temporary roots and brief text` |
| `10c53fd` | `docs(pf): record Task 2 manual mutation dispositions and count control` |

`105c8a1` is the plan's expected subject for Task 2 and carries the new module, the helper and the tests.
`10c53fd` is the committed mutation evidence the brief asks for (`docs/evidence/pf/dev-2-mutmut/`), mirroring
the Task 1 evidence commit. `BRIEF.md` stays untracked, as required.

## Step 1 — full suite first (expected `Ran 821`, `OK`)

`.devrun/pf/dev/20261018T230404Z-suite-baseline.{stdout,stderr,.cmd}`, exit 0:

```
Ran 821 tests in 190.908s
OK
```

Stdout and stderr were written to separate files. Matches the brief's expected count.

## Per plan step

### 1. Failing tests first — **done**

`tests/pf_helpers.py` (no test methods) provides `git_fixture(parent)` and `git(repo, *args)` with an explicitly
isolated Git environment (global/system config disabled, author/committer supplied, every inherited `GIT_*`
removed), `DEVNULL` stdin, `timeout=10`, and fixture-only commits. `tests/test_preflight.py` has exactly the two
planned methods, table-driving every AC4 and AC5 case as subTests.

Red (`.devrun/pf/dev/20261018T231605Z-F-test_preflight-red.*`, exit 1):

```
ERROR: test_preflight (unittest.loader._FailedTest.test_preflight)
ImportError: Failed to import test module: test_preflight
ModuleNotFoundError: No module named 'anjirlib.core.preflight'
```

That is the real missing-behaviour failure (not a setup or credential error). Two intermediate red runs while
writing the tests are also kept: `…231650Z-F-test_preflight-1.stderr` shows an assertion failure on the
`token then reference` subcase caused by a fixture string I had written wrongly (`still applies`, which is not
one of the seven literal phrases), which I fixed in the test, not in the product.

### 2. Implement directory inspection — **done as written**

`inspect_external_directory(value, *, env)` returns `(resolved directory | None, tuple[Reason, ...])`:

- `None` → `tmpdir` / `P1: TMPDIR <unset> is not an absolute writable directory`; `""` → `… <empty> …`;
  relative → the same family with the literal value. No `mkdir`, no environment write, no `TMPDIR` setter
  (pinned by asserting both the child env and `os.environ` are unchanged, and that the missing paths stay absent).
- `os.path.realpath` first, then one `os.access` probe for write **and** search (`W_OK` and `X_OK`).
- A non-directory/missing path is always refused as `tmpdir`; its nearest existing parent is still inspected so a
  missing in-tree child also reports `git-tree` as a diagnostic.
- Git discovery runs `git -C <resolved> rev-parse --show-toplevel` with **every** `GIT_*` variable dropped from
  the caller's env (including `GIT_DIR`, `GIT_WORK_TREE`, `GIT_COMMON_DIR`, `GIT_CEILING_DIRECTORIES`,
  `GIT_DISCOVERY_ACROSS_FILESYSTEM`, `GIT_INDEX_FILE`, `GIT_CONFIG*`), keeping the rest of the child env (PATH
  included) and supplying only the isolated config settings.
- Only the genuine `not a git repository` stderr is accepted as not-a-repository. A permission error, a bare
  repository (`must be run in a work tree`), an empty stdout with exit 0, an OSError and a timeout all fail
  closed with `inspection` / `P1: cannot inspect TMPDIR <path>: <detail>`.

Probed on this host before writing the adapter (`git version 2.56.0`, fixtures under TMPDIR only): non-repository
→ `fatal: not a git repository (or any of the parent directories): .git`; `GIT_CEILING_DIRECTORIES` and
`GIT_WORK_TREE` can otherwise hide/redirect discovery; `GIT_DIR` alone redirects it entirely; a bare repo exits
128 with `must be run in a work tree`. These are recorded as the dry-run assumption AC4 tests, not as a claim
about every Git version.

### 3. Implement R4 exact messages and the literal policy — **done as written**

`lint_brief(data) -> tuple[Reason, ...]`, deterministic and IO-free:

- Invalid UTF-8 → `encoding` / `P1: brief is not UTF-8` (never `input`).
- Lines split on LF **only**; exactly one terminal CR is removed from a CRLF line. No trimming, no
  `str.splitlines()`: a lone CR, `\x0b`, `\x0c`, `\u2028` and `\u0085` do not start a new physical line.
- Case-sensitive tokens in the order `TMPDIR, tempfile, mkdtemp, dir=`; case-insensitive reference phrases in
  the order `still apply, still holds, except where, as in brief, same as round, same limits as round,
  unchanged from brief`; at most one reason per category per line, token first, and the reason reports the
  canonical listed spelling, not the matched text.
- Only an entire line exactly equal to `Temporary files go under the TMPDIR of your environment.` exempts the
  temporary-token check (leading/trailing space, markdown prefix and case change all invalidate it); the
  exemption is allowed, never required, and never excuses a reference phrase.
- Messages are `P1: brief line <n> contains forbidden token <token>`; `one_line()` escapes CR/LF/NUL/tab and
  every other control character as visible backslashes, so no diagnostic holds a real newline.

`p1_check(tmpdir, brief_bytes, *, env)` returns `Check("P1", state, reasons)` — directory reasons first, text
second. `brief_bytes is None` with a passing directory is `not_evaluated` (never a fabricated pass); an
independently failing directory is still `fail` with its own reasons and, if text is available, both.

### 4. Focused commands and the mutation step — **done**

- `F test_preflight.py`: red above, then green — `.devrun/pf/dev/20261018T231701Z-F-test_preflight-2.*`,
  `Ran 2 tests … OK`, exit 0.
- `S`: `.devrun/pf/dev/20261018T231717Z-suite-823.*`, exit 0:

  ```
  Ran 823 tests in 190.292s
  OK
  ```

  (821 + 2, the plan's expected count.)
- `M5–M7`: 32 independent subedits, each applied alone, killed, restored **by byte rewrite** (never
  `git restore`/`checkout`), SHA-256-verified, then the same command rerun green. 32/32 killed, 32/32 restored
  reruns exit 0. Table below.
- Test/helper/count controls: one pinned literal in the new test module mutated (F fails, restore green); the
  helper's `git init` removed (F errors in `test_p1_directory_matrix`, restore green); both new `test_` prefixes
  renamed to `_test_` (discovery 821) and restored (discovery 823, both ids present).
- Regression checks of the scanners that walk `anjirlib/core` and `tests` (`test_views.py`, `test_support.py`,
  `test_packaging.py`, `test_protocol.py` — all exit 0) and `scripts/verify_frozen_items.py`
  (`OK: 15 frozen items byte-identical to e0129c1`).
- Discovery comparison: the base tree's 821 ids (`git archive e4aaf0d`, extracted under TMPDIR) versus this
  tree's 823 — the diff is exactly the two new `test_preflight.PreflightTest.*` ids; no legacy method removed,
  renamed or skipped.
- `T`: `OK: 10 requirements, 20 criteria, 9 tasks`, exit 0. `git diff --check` exit 0.

No mutmut: `anjirlib/core/preflight.py` is class **(b)** in the plan's classification table because its named
verifier `tests/test_preflight.py` creates and commits Git/worktree fixtures and mocks a Git subprocess. The
answers' F10 re-classification (class (a) + mutmut) covers `db.py` and `seat_runs.py` only, so no
`[tool.mutmut]` stanza or `uvx` run applies here; the plan's M5–M7 manual schedule is the required evidence.

### 5. Full suite once more — **done**

- `.devrun/pf/dev/20261018T232558Z-suite-final-823.*` (after the implementation commit), exit 0:
  `Ran 823 tests in 194.510s`, `OK`.
- `.devrun/pf/dev/20261018T233107Z-suite-final-head.*` (at `154b95c`), exit 0:
  `Ran 823 tests in 195.574s`, `OK`.
- `.devrun/pf/dev/20261018T233541Z-suite-final-amended-head.*` (at the final evidence commit `10c53fd`, after
  the schedule file was added to that commit), exit 0: `Ran 823 tests in 187.589s`, `OK`.

**Final: `Ran 823`, `OK`** — the plan's expected count for Task 2.

## Mutation table (M5–M7)

Full detail, including each subTest name and the saved-bytes SHA-256, is in
`docs/evidence/pf/dev-2-mutmut/DISPOSITIONS.md`; raw logs (mutation + restored rerun for every row) are under
`.devrun/pf/facts/task-2/mutations/`. Focused command for every row:
`/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -p test_preflight.py < /dev/null`.

| ID | Subedit (one at a time) | Result | Decisive failure |
| --- | --- | --- | --- |
| M5-a | allow unset | killed | `unset` |
| M5-b | allow empty | killed | `empty` |
| M5-c | allow relative | killed | `relative` |
| M5-d | allow missing path and regular file | killed | `missing in-tree child` |
| M5-e | allow unwritable | killed | `unwritable directory refuses` |
| M5-f | allow unsearchable | killed | `non-searchable directory refuses` |
| M5-g | create the missing directory | killed | `regular file` (`FileExistsError`) + `no root is created` |
| M5-h | assign a fallback TMPDIR | killed | `no root is created and none is assigned` |
| M6-a | skip realpath | killed | `symlink into a git tree` |
| M6-b | keep `GIT_CEILING_DIRECTORIES` | killed | `inherited git ceiling does not hide an in-tree root` |
| M6-c | keep `GIT_DIR` | killed | `inherited discovery override does not admit an external root` |
| M6-d | keep `GIT_WORK_TREE` | killed | `discovery env, argv, stdin and timeout` |
| M6-e | every Git error is not-a-repository | killed | `permission error during discovery fails closed` |
| M6-f | skip nearest-parent inspection | killed | `missing in-tree child` |
| M7-a | drop token `TMPDIR` | killed | `P1 states: directory first, then text` |
| M7-b | drop token `tempfile` | killed | `tempfile token` |
| M7-c | drop token `mkdtemp` | killed | `mkdtemp token` |
| M7-d | drop token `dir=` | killed | `dir= token` |
| M7-e | drop phrase `still apply` | killed | `still apply` |
| M7-f | drop phrase `still holds` | killed | `still holds` |
| M7-g | drop phrase `except where` | killed | `except where` |
| M7-h | drop phrase `as in brief` | killed | `as in brief` |
| M7-i | drop phrase `same as round` | killed | `same as round` |
| M7-j | drop phrase `same limits as round` | killed | `same limits as round` |
| M7-k | drop phrase `unchanged from brief` | killed | `unchanged from brief` |
| M7-l | trim exception whitespace | killed | `leading space invalidates the exemption` |
| M7-m | make the exemption mandatory | killed | `P1 states: directory first, then text` |
| M7-n | accept invalid UTF-8 | killed | `invalid UTF-8` |
| M7-o | case-insensitive temporary tokens | killed | `lower-case tmpdir is allowed` |
| M7-p | report the matched reference text | killed | `still apply` |
| M7-q | merge token and reference into one reason | killed | `token then reference` |
| M7-r | split Unicode separators as LF | killed | `one terminal CR is removed` |

**Survivors: none**, so there is no survivor disposition to justify and no test strengthening was needed after
the schedule. Restore equality: every restored file hashes to `6d705c3c…4e4b59`, identical to
`git show 105c8a1:anjirlib/core/preflight.py`.

## VPS dev gate — for the pm (not run here)

Task 2's host line is "both (Mac developer, VPS dev gate)"; the brief says the pm runs the VPS dev gate. The Mac
steps above are complete. On the VPS, as dev, in a separate disposable copy and external scratch (never a live
session, no installs), with `PF_PY` set to the VPS's installed `>= 3.12` interpreter and
`PF_EXTERNAL_SCRATCH`/`TMPDIR`/`HOME`/`ANJIR_DB` exported per the plan's "Future execution variables" block:

```sh
export PF_ROOT="$PWD"
export PF_PY=<VPS installed >= 3.12 interpreter>       # pm records this path
export TMPDIR="${PF_EXTERNAL_SCRATCH:?}/tmp"
export HOME="$PF_EXTERNAL_SCRATCH/home"
mkdir -p "$TMPDIR" "$HOME" .devrun/pf/facts
export ANJIR_DB="$PF_EXTERNAL_SCRATCH/state.db"
export PYTHONDONTWRITEBYTECODE=1
```

1. Full suite once, first (the brief's step 1; expected `Ran 823`, `OK` on this commit):

   ```sh
   "$PF_PY" -B -m unittest discover -s tests -t tests < /dev/null
   ```

2. The Task 2 focused verifier (expected `Ran 2`, `OK`):

   ```sh
   "$PF_PY" -B -m unittest discover -s tests -p test_preflight.py < /dev/null
   ```

3. The traceability gate (expected `OK: 10 requirements, 20 criteria, 9 tasks`, exit 0):

   ```sh
   "$PF_PY" -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md docs/plans/2026-10-18-anjir-pf.md < /dev/null
   ```

4. The M5–M7 manual schedule and the test/helper/count controls, as recorded in
   `docs/evidence/pf/dev-2-mutmut/DISPOSITIONS.md` (32 subedits; save original bytes, apply one subedit, run the
   focused command, restore by byte rewrite, rerun). Each is expected to fail on the named subTest and pass
   again after restore.

5. §2.4 host gate: `sh scripts/gate.sh pf "$PF_GATE_SCRATCH" <this task's commit> 823 < /dev/null>` from the
   worktree root, after the pm creates the SCRATCH directory (expected `RESULT pass`).

The Mac run's mutation and control scripts are kept as `.devrun/pf/dev/mutate.py` and
`.devrun/pf/dev/controls.py` (ignored worktree scratch, so not committed). Both hard-code this copy's absolute
`ROOT` and `PY`, so a replay needs those two constants pointed at the VPS copy and interpreter; the subedit
schedule itself is `docs/evidence/pf/dev-2-mutmut/DISPOSITIONS.md` plus the committed
`docs/evidence/pf/dev-2-mutmut/manual-mutation-schedule.json`, so the dispositions file plus that schedule are
the durable source for a VPS replay.

## Ambiguities recorded

`.devrun/pf/plan-ambiguities.md` (Task 2 items 1–5): the extra `isolated_env()` helper; the two-reason shape for
a missing in-tree path (`tmpdir` + `git-tree` diagnostic); the `inspection` message text taken verbatim from the
plan; the class (b) classification of `preflight.py` with no mutmut stanza; and that `not_evaluated` for
unavailable brief text is reachable only through the adapter contract until Task 6.

## Mistakes I made in this run

1. I first wrote the `token then reference` brief fixture as `TMPDIR still applies` — `still applies` is not one
   of the seven literal phrases, so my own expected list was wrong. The red run
   (`…231650Z-F-test_preflight-1.stderr`) caught it; I corrected the test fixture, not the product policy.
2. I first asserted that the permitted sentence with ` still apply` appended yields only a reference reason. That
   contradicts R4 (the line is then no longer *exactly* the exemption, so its `TMPDIR` token must also be
   reported). I corrected the expectation to both reasons before the green run.
3. My first mutation driver and control script had harness bugs, not product findings: a wrong anchor-count
   guard, a `TestSuite.id()` call in the discovery probe, an `ok` predicate that required the count probe to fail,
   and a helper control that removed the `dir=` argument (which `mkdtemp` ignores, so it was not a real helper
   defect — replaced by removing `git init`). All were fixed in the driver and re-run; the recorded
   `ALL-CONTROLS-OK` output and the 32/32 kill table are from the corrected scripts.
4. The first version of `tests/test_preflight.py` created an unused `locked/` fixture directory and an unused
   `fixtures["root"]` entry; I removed both rather than leave dead fixture code.
5. I committed the evidence commit once without the machine-readable schedule file, then amended that same
   commit (still local, unpushed, no other commit touched) to add `manual-mutation-schedule.json`, and re-ran the
   full suite at the amended head (`20261018T233541Z-suite-final-amended-head`, `Ran 823`, `OK`). The amendment
   changed no product or test file.

No plan, spec, decision, capacity, packaging, process, roadmap, CHANGELOG or Pi-extension file was touched, and
no `db.py`/`seat_runs.py` behaviour was changed. The only changed paths are `anjirlib/core/preflight.py` (new),
`tests/pf_helpers.py` (new), `tests/test_preflight.py` (new) and `docs/evidence/pf/dev-2-mutmut/` (evidence).
Task 3 was not started.

OK
