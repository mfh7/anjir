# DONE — PF Task 6 (wire the single authoritative PF authorization into CLI and recorder)

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, **Task 6**, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Governing pm answers:
`docs/evidence/pf/pr-1-pm-answers.md` (F8 — every anchor was re-recorded from this tree; F10 — a module whose
named verifier is in-process is class (a)) and `docs/evidence/pf/cr-1-pm-answers.md` (minor 2 — the `Decimal`
estimate must become an exact JSON number with a test; minor 4 — R8 keeps an inactive P4 without reasons).
Tree: local branch `pf` of the writable root, start HEAD `a2704b6`. No push, no other git remote action, no
network, no installs, no live session, no `~/work`/`~/.anjir`/`~/.pi`/`~/.claude`/`~/.codex`/`~/.cache` read
(only `/Users/user/.anjir/venv/bin/python` and the pm-supplied mutmut binary executed). Every command ran with
`< /dev/null`; stdout and stderr are separate files under `.devrun/pf/dev/` with a UTC timestamp in the file name
and a `.cmd` sidecar holding the exact argv, cwd and exit code. Facts: `.devrun/pf/facts/task-6/`. Task 6's
**VPS gate is the pm's step and was not run here** (§4). Task 7 was not started.

## 1. Commits

| sha | subject | role |
| --- | --- | --- |
| `e5dcc56` | `feat(pf): authorize seat spawn with durable bound preflight` | **Task 6's plan-expected subject** |
| `0d2814a` | `docs(pf): record Task 6 manual mutation dispositions and class (a) mutmut evidence` | mutation evidence (brief step 2) |

Changed product/test paths: `anjirlib/cli/main.py`, `anjirlib/core/{preflight,seat_recorder,seat_runs}.py`,
new `tests/test_pf_cli.py` (+1 method), `tests/test_pf_recorder.py` (+4 methods and the strengthened Task 4
methods), `tests/test_pf_containment.py` (strengthened Task 5 method), `tests/pf_helpers.py`,
`tests/test_seat_runs_process.py`, `tests/test_seat_actor.py`, plus `docs/evidence/pf/dev-6-mutmut/`.
`BRIEF.md` stays untracked. No capacity.sh, install.sh, packaging, process, template, roadmap, CHANGELOG,
decision, plan, spec or Pi-extension file was touched.

## 2. Step 1 — full suite once first: **done** (`Ran 830`, `OK`)

`.devrun/pf/dev/20261019T035053Z-S-baseline.*`, exit 0 — `Ran 830 tests in 196.003s`, `OK`. That is the brief's
expected base and the plan's Task 5 end state.

Discovery IDs before: `.devrun/pf/facts/task-6/discovery-before.txt` (**830** ids, committed as
`docs/evidence/pf/dev-6-mutmut/discovery-830.txt`).

## 3. Per plan step

### Step 1 — failing tests first: **done** (five new methods, exactly the plan's names)

- `tests/test_pf_cli.py` adds exactly `PFCLITest.test_pf_input_validation_order` (AC1).
- `tests/test_pf_recorder.py` adds exactly four new methods in `PFRecorderWiredTest`:
  `test_pf_refusal_is_durable_no_spawn` (AC2), `test_p2_model_and_child_account_binding` (AC8),
  `test_p3_owned_stdin_and_prompt` (AC12), `test_p3_changed_before_spawn_hook` (AC20). The helpers live in a
  `_RecorderFixture` mixin, not a `TestCase`, so they add no test methods.
- All matrices are table-driven subTests, no truncated case list: every AC1 missing/repeated/empty/malformed
  flag, the grammar boundaries, every phase and `co-pm`, the four-flags-after-`--` case, argparse-unknown and
  abbreviation cases, invalid base metadata, an existing guard refusal and an overridden guard that still cannot
  bypass a bad `TMPDIR`; AC2 per-check refusals plus a combined P1/P2/P3/P4 failure, `--override`, and injected
  log-write/DB failure; AC8 every model prefix, an unknown bare alias, inherited/explicit/cleared config-dir, a
  custom directory, an unresolvable HOME, the captured capacity invocation and the child env scrub; AC12 pipe,
  pseudo-terminal, `/dev/null` and no stdin, newline presence/absence, an empty brief, a 1 MiB brief, Pi/Codex
  `DEVNULL` plus exactly one fixed prompt, log capture and signal install/restore; AC20 the reread order, a
  hook that changes bytes, a hook that moves HEAD, a pre-first-reread change, a completion committed before the
  final history read, and the one-connection check.
- Red (real missing-behaviour failures, not setup/credential errors): the first runs of these files failed on
  the missing `preflight.PFInput`, `seat_recorder.PFInput`, `pf_before_spawn_hook`, `evaluate`, `finalize` and
  the new CLI flags (`AttributeError: module 'anjirlib.core.preflight' has no attribute 'PFInput'`,
  `AttributeError: type object 'RecorderBase' has no attribute ...`, and the argparse `unrecognized arguments`
  cases). Logs: `.devrun/pf/dev/20261019T042512Z-F-pf_cli-1.*` … `…T042541Z-F-pf_cli-3.*` and
  `…T042916Z-F-pf_rec-1.*`, `…T042932Z-F-pf_rec-2.*`.

### Step 2 — strengthen Task 4 and Task 5 tests through the real recorder: **done**

- Both Task 4 methods now also launch through `seat_recorder.run_seat` for a pass and each refusal shape
  (`test_p3_stored_bytes_cwd_head_vs_flag_and_root`: byte-equal stored copy authorizes and spawns; byte-different
  copy is a durable P3 refusal with no child. `test_p3_harness_argv_matrix`: a supported direct-name harness
  spawns with the checked bytes; a wrapper is the exact bare `harness not supported`; an unknown option is an
  argv refusal). No duplicate verifier names were added.
- `test_pf_containment.py`'s Task 5 method now also drives the real CLI dispatch (`anjir seat-run-check RUN_ID`
  through `cli_main.db.connect` and `sessions.project_id`), rejects every manual-pass/owner/force/override flag
  with argparse exit 2 and unchanged containment, and checks the exact one-positional contract.
- Fixtures: direct-name `claude`/`pi`/`codex` Python-shebang scripts whose code comes from a fixture-owned file
  (`PF_FAKE_CODE`), capturing stdin/argv/env to a fixture file; paths with spaces in the Pi/Codex subcase; a
  product copy with a fake `scripts/capacity.sh` for the subprocess CLI tests; in-process tests patch
  `read_capacity` at its core owner.
- AC20 spies on both rereads and the hook ordering (asserted exactly `["reread", "hook", "reread"]`), and a
  pre-first-reread change is injected independently of the post-reread hook; removing either check fails its own
  assertion (proved by M24-a and M24-b).

### Step 3 — CLI options and dispatch: **done**

- `--brief`, `--head`, `--estimate`, `--basis` with `action='append', default=[], nargs='?', const=''`, no
  `required=True`, no value conversion; every occurrence is preserved in `preflight.PFInput`.
- `allow_abbrev=False` on the `seat-run` subparser; `--harness-ref` duplicate precedence and `--override`
  last-value semantics unchanged.
- New `seat-run-check` with exactly one positional `RUN_ID` and no other flag, dispatching to
  `preflight.check_named_run` on a served connection and the current project, with the specified exit codes and
  no generic remapping (it sits before the generic `try`, like `seat-run`).

### Step 4 — scrub/allowlist and ordered input evaluation: **done**

- `_ENV_NAMES` is untouched (the eleven names, same order); `ENV_ALLOWED = _ENV_NAMES + ("CLAUDE_CONFIG_DIR",)`;
  unknown/duplicate names refuse at the existing base-validation point. The final child env is built by the
  scrub then the explicit updates, an empty `CLAUDE_CONFIG_DIR` clears the variable, and `TMPDIR` is never set.
- The four raw inputs are evaluated after the base constraints and the permitted PX7 guards, in the fixed order
  brief, head, estimate, basis, collecting independent errors; brief resolves against the actual cwd to an
  absolute regular readable file; HEAD is `[0-9A-Fa-f]{7,40}`; basis is `r-[0-9a-f]{12}` or exact
  `first-of-kind`; the estimate uses the Task 3 grammar. Unavailable metadata is null.
- Capacity is suppressed when model/account/estimate/basis is unresolved (including a failed basis-ledger read),
  and a basis failure is reported as a P2 basis/ledger refusal, never quota success.

### Step 5 — guard/start boundary restructure: **done**

- No executed row is inserted before PF. The guards run in a short transaction first, keep their old
  non-overridden refusal behaviour (no row, no log, exact message plus the existing override hint), and an
  overridden guard's reason is recorded on the PF row.
- The guards are rechecked under the final short write transaction that inserts the PF row; a concurrent
  executed row that now triggers a non-overridden old guard keeps the old refusal behaviour, writes no PF row,
  reruns no capacity and creates no second PF result (pinned by the new S19/recorder cases; M28-e kills it).
- S18/S19 keep their method IDs, their two-launch separation invariant and their fixture pause, which now
  pauses `record_pf_attempt` (the final short transaction), never a process lifetime.

### Step 6 — ordered evaluation, handoff and finalize: **done**

- Handoff is built before P1 (P3 owns harness/model/prompt errors) and reported in its own ordered position;
  P1, P2 (basis then reader), P3, P4 are collected with every independent failure; `input,P1,P2,P3,P4` always
  exist; unavailable dependencies are `not_evaluated`; inactive P4 is `inactive`, reason-free.
- `finalize` does reread, hook, reread against the original snapshot, then one fresh P4 read, and appends a
  changed/history failure to its own ordered check. No spawn after a finalize failure and no cached history pass.
- One final transaction persists one refusal or one authorized executed row with the same finalized payload,
  before the start line and the spawn.

### Step 7 — `pf_json` version 1: **done**

Stable keys exactly `brief_path,brief_sha256,expected_head,observed_head,cwd,tmpdir,harness,model,lane,account,
estimate,unit,basis,p4_active_since,pi_session_dir,capacity_returncode,capacity_windows,checks,version,
evaluated_at`; `evaluated_at` UTC; the exact `Decimal` estimate is a JSON number through
`seat_runs._json_text` (lossless decimal-to-text, no float), pinned by a test whose payload holds a `Decimal`
(cr-1 minor 2); no brief contents, env values or secrets. `record_pf_attempt` keeps its canonical JSON text for
plain payloads (the Task 1 assertion `'{"a": [1, 2], "b": "é", "version": 1}'` still passes).

### Step 8 — refusal persistence and messages: **done**

- `anjir: seat-run: pf: ` prefix on stderr and in the refusal log; the log is the already opened `xb` file,
  written and flushed (and `fsync`ed) before the refusal row commits.
- On a log/DB persistence error: `anjir: seat-run: pf: record error: <detail>`, exit 2, no child, no refusal
  claim, no printed refused id.
- A normal refusal writes one row, no start line, stdout `seat-run <id> refused`, full stderr, exit 2 and no
  override suggestion. Actor/address/harness-ref and an overridden guard reason persist unchanged.
- An inactive, otherwise authorized launch prints `anjir: seat-run: pf: P4 inactive; manual containment check
  required` once on stderr, after its start line, and is not a failure/pass.

### Step 9 — owned stdin, prompt and lifecycle: **done**

- An otherwise authorized Claude handoff gets a recorder-owned binary temporary stream under the validated
  external `TMPDIR`, written with the exact snapshot bytes and rewound; preparation failure is a record error;
  the stream is closed on every path and in `_spawn`'s `finally`. Pi/Codex get `subprocess.DEVNULL` and the fixed
  prompt as one argv element. Caller stdin is never read.
- The existing log merge, signal install/forward/wait/status/finish logic is preserved; a Popen `OSError` after
  authorization is still an executed attempt (127/126, error verdict), and the start line's actor/address come
  from the guard stage's resolved identity.

### Step 10 — legacy fixture migration: **done** (every successful-launch subcase; no method removed, skipped or renamed)

`tests/test_seat_runs_process.py` (S09–S20) and `tests/test_seat_actor.py` (R01–R06) now launch through valid
PF inputs, a byte-equal stored brief under the slice worktree, a direct fake harness and the fixture reader.
Method IDs and actor/env/signal/error/guard assertions are retained; the intentionally changed expectations are
recorded: the S13 caller-passthrough contract became exact owned-brief behaviour, S11's nonexistent/permission/
format targets use direct basenames with valid argv so they still reach the spawn errors, the old
no-project-override success subcases now assert a PF P3 refusal with the base guard's override reason still
recorded, a detached project copy covers the valid log-root fallback, the exact stderr gained only the new
inactive notice, and the bare-model fixtures use supported prefixed models. Negative base/guard cases still run
before PF with their exact old no-row/no-log bytes.

### Step 11 — focused commands, S, T, M22–M29: **done**

- `F test_pf_cli.py` **1 OK**, `F test_pf_recorder.py` **6 OK**, `F test_pf_ledger.py` **5 OK**,
  `F test_pf_containment.py` **1 OK**, `F test_preflight.py` **4 OK**, `F test_seat_runs.py` **12 OK**,
  `F test_seat_actor.py` **6 OK**, `F test_seat_runs_process.py` **12 OK** —
  `.devrun/pf/dev/*F-final-*.err`.
- `S` = **835 OK** (`.devrun/pf/dev/20261019T122533Z-S-835-committed.*` on the committed tree; the earlier
  `…T122003Z-S-835-final2.*` and `…T050316Z-S-835-2.*` also 835 OK).
- `T` exit 0 — `OK: 10 requirements, 20 criteria, 9 tasks` (`…T121913Z-T-trace.out`).
- `git diff --check` exit 0 (`…T121913Z-diff-check.*`).
- **M22–M29: 45 independent subedits, 45 killed, 0 survivors, 45/45 restored byte-identically** (SHA-256
  compared against the saved original after each byte rewrite, never `git restore`/`checkout`, with the same
  focused command(s) rerun green). Details and the full table: `docs/evidence/pf/dev-6-mutmut/DISPOSITIONS.md`
  and `manual-mutations-summary.json`.

  | ID | Subedits | Killed | Survivors |
  | --- | --- | --- | --- |
  | M22 (CLI) | 6 | 6 | 0 |
  | M23 (evaluate) | 5 | 5 | 0 |
  | M24 (finalize) | 5 | 5 | 0 |
  | M25 (persistence) | 8 | 8 | 0 |
  | M26 (recorder input) | 5 | 5 | 0 |
  | M27 (env/account) | 7 | 7 | 0 |
  | M28 (lifecycle) | 5 | 5 | 0 |
  | M29 (served ledger) | 4 | 4 | 0 |
  | **total** | **45** | **45** | **0** |

- **Class (a) mutmut (pm answer F10)**, in scratch copies under TMPDIR (`$TMPDIR/mm6-sr`, `$TMPDIR/mm6-pf`),
  `mutmut==3.8.0` from the pm-supplied binary: `seat_runs.py` 94 survivors / 35 `no tests`; `preflight.py` 500
  survivors / 37 `no tests` / 1 segfault / 2 timeouts. **Every new-code survivor is equivalent, with a
  disposition and a probe** (decimal `F` vs `f`, redundant `sorted` key, `ensure_ascii=None`, SQL keyword case,
  `sqlite3.Row` key case, trailing-comma empty tuple, `HEAD` vs `head`, `env=None` vs the isolated env, `''` vs
  `None` for an unreadable file). Details: `DISPOSITIONS.md`, with the two `mutmut-*-results.txt` files.
- **Count controls**: each of the five new methods renamed `test_`→`_test_` in turn dropped discovery to
  **834** (the 835 gate fails) and restored to an id-identical **835** (`count-controls.json`). The
  `test_pf_cli.py` selection cannot run inside mutmut (`FileNotFoundError: Could not figure out where the code
  to mutate is` — the documented class (b) break); that is why `cli/main.py` and `seat_recorder.py` keep the
  plan's class (b) manual schedule.
- **Discovery**: `.devrun/pf/facts/task-6/discovery-after.txt` (**835** ids) vs the before file; the diff shows
  **only** the five new ids — no legacy method removed, renamed or skipped
  (`docs/evidence/pf/dev-6-mutmut/discovery-diff.txt`).

### Step 12 — full suite once more: **done** (`Ran 835`, `OK`)

`Ran 835 tests`, `OK` on the committed tree — the plan's expected count (830 + 5).

### Step 13 — stop; the pm commits

Stopped after the last Mac step. The pm owns the commits, the VPS gate and Task 7 (not started).

## 4. VPS gate — for the pm (not run here)

Task 6's host line is "both (Mac developer; VPS dev regression gate)". In a separate disposable copy of
`0d2814a` with external scratch, as dev, never a live session, no installs, `PF_PY` the VPS's installed ≥3.12
interpreter, and the plan's "Future execution variables" exported (`PF_ROOT`, `TMPDIR`, `HOME`,
`ANJIR_DB`, `PYTHONDONTWRITEBYTECODE=1`). Per `docs/evidence/pf/dev-2-gate.md` the `dev` account needs its own
`rg` on PATH.

```sh
# 1. Full suite (expected: Ran 835 tests, OK, exit 0)
"$PF_PY" -B -m unittest discover -s tests -t tests < /dev/null

# 2. Task 6 focused verifiers (expected: test_pf_cli 1 OK; test_pf_recorder 6 OK; test_pf_ledger 5 OK;
#    test_pf_containment 1 OK)
for p in test_pf_cli.py test_pf_recorder.py test_pf_ledger.py test_pf_containment.py; do
  "$PF_PY" -B -m unittest discover -s tests -p "$p" < /dev/null
done

# 3. Neighbouring verifiers that must stay green (test_preflight 4 OK; test_seat_runs 12 OK;
#    test_seat_actor 6 OK; test_seat_runs_process 12 OK)
for p in test_preflight.py test_seat_runs.py test_seat_actor.py test_seat_runs_process.py; do
  "$PF_PY" -B -m unittest discover -s tests -p "$p" < /dev/null
done

# 4. Traceability (expected: OK: 10 requirements, 20 criteria, 9 tasks, exit 0)
"$PF_PY" -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md docs/plans/2026-10-18-anjir-pf.md < /dev/null

# 5. Discovery parity (expected: count=835; the only diff against discovery-830.txt is the five new ids)
"$PF_PY" -B -c 'import unittest
s = unittest.defaultTestLoader.discover("tests", top_level_dir="tests")
def walk(s):
    for t in s:
        if isinstance(t, unittest.TestSuite): yield from walk(t)
        else: yield t.id()
print("count=%d" % len(list(walk(s))))' < /dev/null

# 6. The M22-M29 manual schedule (45 subedits: save original bytes, apply one subedit, run the named focused
#    command(s), restore by byte rewrite, rerun green), as recorded in
#    docs/evidence/pf/dev-6-mutmut/DISPOSITIONS.md. The driver is the Mac run's $TMPDIR/mut/schedule.py +
#    run.py; point ROOT/PY at the VPS copy and interpreter.

# 7. The class (a) mutmut runs (pm answer F10): source_paths = anjirlib/core/{seat_runs,preflight}.py, the
#    in-process selections named in DISPOSITIONS.md, also_copy = anjirlib,tests,anjir.py, in a scratch copy
#    under TMPDIR. Compare with docs/evidence/pf/dev-6-mutmut/mutmut-{seat_runs,preflight}-results.txt.
#    HOME="$PF_EXTERNAL_SCRATCH/home" PYTHONDONTWRITEBYTECODE=1 \
#      /path/to/mutmut run --max-children 4

# 8. §2.4 host gate (expected RESULT pass), after the pm creates the SCRATCH directory
sh scripts/gate.sh pf "$PF_GATE_SCRATCH" 0d2814a 835 < /dev/null
```

## 5. Writes outside the copy and its TMPDIR

**None.** Check I ran (twice: after the feature commit and at the end):

```sh
# every entry under /private/tmp whose mtime is newer than this run's start, excluding the copy and TMPDIR
python3 -c '... scandir("/private/tmp") ...'   # 22 hits, all pre-existing other-session artifacts
grep -l "dev-pf-6" /private/tmp/probe_mut.py /private/tmp/killcheck.sh /private/tmp/all-survivors.txt \
  /private/tmp/machine-survivors.txt /private/tmp/pathcheck.py /private/tmp/fix3-dispositions.md \
  /private/tmp/ids56.txt /private/tmp/kc.log                                  # no match (exit 1)
ls /private/tmp/x                                                             # No such file or directory
```

The 22 newer entries are other seats'/sessions' files (`zeb_def_ipc_*`, `qfix3`, `px8-d7`, `fix3-dispositions.md`,
`probe_mut.py`, `killcheck.sh`, `all-survivors.txt`, `claude-501`, …): none mentions this copy, and every scratch
file I made (mutation driver/schedule, probes, mutmut copies and logs, result files) is under
`$TMPDIR` = `/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-6-tmp`.
No `/tmp/x`-style redirect was used; no command wrote to `/private/tmp` directly.

## 6. Ambiguities and mistakes

Ambiguities: `.devrun/pf/plan-ambiguities.md`, Task 6 items 1–10 (`PFInput`'s owner module vs the recorder's
keyword, `evaluate`/`PFContext` not carrying argv, where the inactive notice is printed, the final-guard
refusal's row accounting, the start line's actor source, the bare-flag vs absent-flag reading, per-row command
sets, the class (a)/(b) split under F10, and the product-copy reader fixture).

### Mistakes I made in this run

1. **The first mutation sweep reported statuses from a stale field.** My driver set `status` from
   `record["survived"]` instead of the per-command kill list, so rows read `SURVIVED` while their `killed_by`
   was non-empty; and each subset rerun overwrote `summary.json` instead of merging. I fixed the status
   computation, made the summary merge by id, deleted the stale summary, and reran the whole schedule from
   scratch. Only the final 45-row summary is reported.
2. **Two scheduled subedits were not real mutants.** `M23-e` targeted a line `evaluate` no longer contains
   (`EDIT-MATCH-0`), and `M24-b`'s first form appended an unreachable block. Both were rewritten against the
   real code (and `M28-e` gained the recorder verifier) and rerun; their current rows are the evidence.
3. **My first class (a) mutmut selection was wrong twice.** `mm6-sr` initially omitted `test_pf_recorder.py`
   (so the `Decimal` serialization test never ran), and `mm6-pf` initially omitted `tests/test_pf_cli.py` (so
   `PFInput.from_values` was `no tests`). Adding `test_pf_cli.py` then broke the run: its product-copy fixture
   spawns a subprocess and mutmut's `mutants/` tree cannot run it (`FileNotFoundError: Could not figure out
   where the code to mutate is`). I moved the `PFInput.from_values` case into the in-process
   `test_pf_recorder.py`, reverted the selection to the in-process files, and reran; that is also the measured
   evidence for keeping `cli/main.py` class (b).
4. **Several of my own test expectations were wrong, not the product** (each preserved in its red log): the
   start-line `model=` value, the `verdict=none` result for a child that prints no verdict line, the sorted
   window order (`1wk` before `5h`), the capacity-window ordering, and an identity assertion on
   `seat_recorder.PFInput is preflight.PFInput` that fails after another verifier reloads `preflight` — replaced
   with a shape/behaviour assertion.
5. **One test I wrote asserted a wrong invariant**: an overridden no-project launch that I expected to succeed
   is a PF P3 refusal (the spec forbids the override bypass), so the S15 case now asserts the refusal with the
   override reason retained.
6. **A first subprocess-based CLI red run** failed on my own fixture bugs (a class-attribute counter, an
   unreadable-file cleanup, per-invocation capture resets) before it reached the product assertions; those are
   my test bugs and were fixed, not worked around.

No plan, spec, decision, process, template, capacity, packaging, roadmap, CHANGELOG or Pi-extension file was
touched, and Task 7 was not started.

OK
