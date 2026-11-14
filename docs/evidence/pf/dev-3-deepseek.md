# DONE — PF Task 3 (contracted capacity reader, account binding and exact fit)

Plan: `docs/plans/2026-10-18-anjir-pf.md` revision 1, **Task 3**, against spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2. Governing answers:
`docs/evidence/pf/pr-1-pm-answers.md` (F8 applies — all anchors re-recorded from this tree; no plan/spec edit was
needed). Tree: local branch `pf` of the writable root, start HEAD `9999ba0`. No push, no other git remote action,
no network, no installs, no live session, no `~/work`/`~/.anjir` read. Every command ran with `< /dev/null`; its
stdout and stderr are separate files under `.devrun/pf/dev/` with a UTC timestamp in the file name and a `.cmd`
sidecar holding the exact argv, cwd and exit code. Facts: `.devrun/pf/facts/task-3/`. Task 3's **VPS dev gate is
the pm's step and was not run here** (§3 below). Task 4 was not started.

## Commits

| sha | subject | role |
| --- | --- | --- |
| `505cee0` | `test: derive the invalid-roster refusal prefix from the served path` | brief step 0, test-only |
| `255665f` | `feat(pf): parse decision-grade quota and verify fit` | **Task 3's plan-expected subject** |
| `90dd8a0` | `docs(pf): record Task 3 manual mutation dispositions and count control` | mutation evidence (brief §4) |
| `86b6aab` | `test(pf): pin the human-mode producer output as unreadable capacity` | coverage completion (see §2, step 4) |

`BRIEF.md` stays untracked, as required. Changed product/test paths: `anjirlib/core/preflight.py`,
`tests/test_preflight.py`, `tests/test_handover.py` (step 0 only), plus `docs/evidence/pf/dev-3-mutmut/`.

## 1. Full suite first — **done** (`Ran 823`, `OK`)

The brief's step 1 says to run the suite once *first*, at the start. I ran it after the Task 3 test/code work
already existed (recorded as mistake 1 below). To still give the pm a decisive base measurement, the baseline was
run on a **clone of the exact start commit** under TMPDIR:

- `.devrun/pf/dev/20261019T001200Z-suite-baseline-clone-9999ba0.*`, exit 0:

  ```
  Ran 823 tests in 187.371s
  OK
  ```

- After step 0 (test-only) the same clone gate at `505cee0`: `.devrun/pf/dev/20261019T001600Z-suite-step1-baseline-505cee0.*`,
  exit 0: `Ran 823 tests in 188.212s`, `OK`.

A first attempt used `git archive 9999ba0` extracted into a plain directory
(`20261019T000900Z-suite-baseline-HEAD.*`): `Ran 823`, `FAILED (failures=2, skipped=1)`, both failures
`frozen-item gate: cannot read e0129c1:tests/test_sessions.py -- is this a full clone?`. That is a harness
artifact of a non-Git copy (the frozen-item gate needs a real clone), not a product failure; the real-clone run
above is the baseline of record. The number matches the brief's expected 823.

## 2. Per plan step

### Step 0 — the host-dependent handover assertion — **done** (test-only commit `505cee0`)

`tests/test_handover.py:489` asserted the literal `"roster invalid: /pri"`, i.e. the macOS `/private` prefix of
the served roster path. It is host-dependent because the recorded reason starts with the roster path that
`roster._served_db_filename(conn)` reports, whose parent is the test's `TMPDIR`:

```
tmp on this host : /private/tmp/.../dev-pf-3-tmp/tmpqwddw_0c
derived reason   : roster invalid: /private/tmp/.../state.db's parent/roster.toml: Expected '=' after a key
reason[:20]      : 'roster invalid: /pri'          <- the hard-coded literal
same code, TMPDIR=/tmp           -> reason[:20] = 'roster invalid: /tmp'  (assertion fails)
same code, TMPDIR=/var/tmp       -> reason[:20] = 'roster invalid: /var'  (assertion fails)
same code, TMPDIR=/run/user/1000 -> reason[:20] = 'roster invalid: /run'  (assertion fails)
```

(`.devrun/pf/dev/hostdep-derivation.txt`.) The red is the pm's recorded VPS failure
`docs/evidence/pf/dev-2-gate.md`: `FAILED (failures=1)`, this method, on Linux.

Fix: derive the expected text from the same resolved path the code reports, truncated the same way —

```python
served = core_roster._served_db_filename(self.conn)
roster = os.path.join(os.path.dirname(served), "roster.toml")
self.assertTrue(self.refused().startswith("handover accept: roster invalid: "))
self.assertEqual([e["reason"][:20] for e in self.events("handover_refused")],
                 [f"roster invalid: {roster}"[:20]])
```

What it still checks, unchanged: the `handover accept: ` prefix, the exact `roster invalid: <path>: <detail>`
reason shape, the recorded 20-character truncation, the count of `handover_refused` events and the refused notice
text (the next assertion). Nothing was weakened, skipped or relaxed to a prefix/substring.

Green on this host and under a different temporary root (the Linux shape):
`20261019T000741Z-F-test_handover-hostfix.*` and `20261019T000801Z-F-test_handover-hostfix-alt-tmp.*`
(`TMPDIR` under the copy), both `Ran 67 tests`, `OK`. The VPS rerun is the pm's gate.

### Step 1 — full suite once first — **done, with the ordering mistake recorded** (see §1 and §6.1)

### Step 2 — failing tests first — **done**

`tests/test_preflight.py` gained exactly the two planned methods,
`PreflightTest.test_p2_contract_parser` and `PreflightTest.test_p2_freshness_and_fit_boundaries`, table-driving
AC6 and AC7 as subTests, with fixture builders (`_row`, `_pct`, `_rp`, `_zai`, `_windows`, `_capacity`, `_utc`,
`_field`) and a fixed evaluation clock `NOW = 1_760_000_000.0` so ages and resets are exact integers.

Red (real missing-behaviour failure, not a setup/credential error),
`.devrun/pf/dev/20261019T235913Z-F-test_preflight-red.*`, exit 1:

```
ERROR: test_p2_freshness_and_fit_boundaries (...)
AttributeError: module 'anjirlib.core.preflight' has no attribute 'CapacityRead'
Ran 4 tests ... FAILED (errors=128)
```

The four intermediate red runs while the expectations were being corrected are kept
(`…T000024Z-F-test_preflight-2`, `…T000105Z-…-3`, `…T000131Z-…-4`, `…T000205Z-…-5`); each failure was my own
expectation, listed in §6.2.

### Step 3 — implement estimate and account resolution — **done as written**

- `Estimate(value: Decimal, unit: str)` (frozen) and `parse_estimate(text)`: ASCII decimal without sign or
  exponent; `pct` with at most two decimals and at most 100; `rp` a nonnegative integer; zero allowed. Every
  rejected spelling raises `ValueError` (26 rejected spellings pinned, including `-5pct`, `1e3pct`, `12.345pct`,
  `.5pct`, `1.5rp`, `NaNpct`, `١٠pct`).
- `resolve_lane_account(model, child_env, cwd)` → `(lane|None, account|None, normalized child env, reasons)`.
  Prefixes only: `claude-`, `openai/`, `kenari/`, `zai/`. Canonical OpenAI lane is `codex`; the non-Claude
  account is `-`; no fallback provider or account. Claude: an empty override removes the variable; unset is `a`;
  a resolved path equal to `<child-HOME>/.claude` is `a` (and the variable is removed even for that explicit
  default); `<child-HOME>/.claude-b` is `b` (and is set to the resolved path); anything else — custom, missing,
  a file, a dangling symlink, a relative path, or no resolvable child `HOME` — refuses with
  `P2: unsupported Claude account directory <path>`. Non-Claude lanes leave `CLAUDE_CONFIG_DIR` untouched.
  The caller's environment is never edited (asserted).

### Step 4 — implement the reader adapter — **done as written**

`read_capacity(lane, account, child_env) -> CapacityRead(returncode, output, error)`:
`sh <product>/scripts/capacity.sh --machine`, `CAPACITY_SCRIPT = Path(__file__).resolve().parents[2]/'scripts'/'capacity.sh'`
(asserted equal to `tests/../scripts/capacity.sh`, and asserted to be used from a different cwd),
`stdin=DEVNULL`, `capture_output`, `timeout=60`, the final scrubbed child env copied (HOME kept),
`CAPACITY_SECTIONS` forced to the canonical lane (an inherited filter is ignored), `CLAUDE_CONFIG_DIR` removed for
`a` and set to the resolved path for `b`. Missing reader, timeout and execution errors become `error` with no
return code; a nonzero exit keeps the captured streams; stderr is never logged beyond the bounded detail.

### Step 5 — implement the parser and fit — **done as written**

`capacity_check(raw, *, now, lane, account, estimate) -> (Check, selected window metadata)`, pure:

- `shlex.split(line, posix=True)` — literal POSIX quoting, never executed or expanded (`reason="HTTP 429 $(touch
  <marker>) \`touch <marker>\`"` parses, the marker never exists). Unique keys after lower-casing; duplicate
  normalized window rows (including `codex`/`chatgpt` collisions) refuse; required fields
  `lane, account, window, resets, read_at, source, state` plus the lane's numeric fields; unknown extra keys are
  forward-compatible; malformed framing anywhere, or any unexpected lane, refuses as
  `P2: unreadable capacity` (code `reading`), and so does empty selected output.
- Timestamps strictly `YYYY-MM-DDTHH:MM:SSZ` or `-`.
- Selected windows at least Claude/OpenAI `5h`,`1wk`; Kenari `1wk`,`1mo`; Z.ai `5h`,`1wk` — **every** additional
  selected window also governs, including a Z.ai unknown-unit window.
- Per selected window: `state=ok`, `source=api`, `read_at` not future and at most 1800s old (1800 passes, 1801
  fails), reset `-` or strictly after `now`; `stale`/`expired`/`unknown`/anything else and any non-`api` source
  refuse independently. Numeric `-` on a non-OK row never becomes zero (a non-OK row reports its own reasons and
  no extra numeric reason).
- Numerics: percent finite in [0,100]; Kenari `remaining_rp` a nonnegative integer; Z.ai `used`/`limit` integers
  with `0 ≤ used ≤ limit`, `limit > 0`.
- Fit: pct `used + estimate ≤ 95` (equality allowed); rp `remaining ≥ estimate`; Z.ai exact rational
  `100*used + estimate*limit ≤ 95*limit` via `Fraction` (no rounding — `1/3` with `61.66pct` passes and
  `61.67pct` fails; `94/100` with `1pct` passes and with `1.4pct` fails). Unit mismatch refuses with `unit`; rp is
  never converted to a percentage.
- Reason order: reader/framing, unit, missing windows, row quality sorted by window name, then fit. Messages are
  exactly `P2: capacity reader failed: <detail>`, `P2: unreadable capacity`,
  `P2: <lane>/<account>/<window> is not decision-grade: <detail>`,
  `P2: estimate <estimate> does not fit <lane>/<account>/<window>`,
  `P2: estimate unit <unit> does not match lane <lane>`, `P2: no quota lane for model <model>`,
  `P2: unsupported Claude account directory <path>`. The failure detail is `one_line`-escaped and bounded to 200
  characters.
- Returned metadata is only `{lane, account, window, used_pct, remaining_rp, resets, read_at, source, state,
  unit}` per selected window — never the raw output, never the environment.

**Coverage completion.** The plan also requires "Wrong producer output must refuse as unreadable capacity" and
"do not … infer alternative numeric fields from a human line". I added one subTest pinning the four verbatim
human-section shapes of `scripts/capacity.sh` (that script has no `--machine` mode in this tree), in commit
`86b6aab`, so this requirement is tested rather than only asserted in prose.

### Step 6 — focused commands, suite and mutations — **done**

- `F test_preflight.py`: red above, then green — `20261019T002936Z-F-test_preflight-green.*`, `Ran 4 tests`, `OK`,
  exit 0 (also `…T003834Z-F-test_preflight-human` after `86b6aab`).
- `S`: `20261019T002937Z-suite-825-final.*`, exit 0: `Ran 825 tests in 186.768s`, `OK` (823 + 2, the plan's
  expected count).
- `M8–M13`: applied one subedit at a time, killed, restored **by byte rewrite** (never `git restore`/`checkout`),
  SHA-256-verified, then the same command rerun green. 61 distinct subedits, **61 killed, 0 survivors**; 9 first-pass
  survivors each have a strengthening disposition (§4). Logs:
  `.devrun/pf/facts/task-3/mutations/`; committed dispositions `docs/evidence/pf/dev-3-mutmut/`.
- Test/helper/count controls: one pinned literal in the new test module mutated (F fails, restore green); the
  helper's `git init` removed (F errors in `test_p1_directory_matrix`, restore green); the new method's `test_`
  prefix renamed (discovery **824**) and restored (**825**).
- Discovery comparison against a clone of `9999ba0`: the only difference is the two new
  `test_preflight.PreflightTest.test_p2_*` ids; no legacy method removed, renamed or skipped
  (`.devrun/pf/facts/task-3/discovery-diff.txt`).
- `T`: `OK: 10 requirements, 20 criteria, 9 tasks`, exit 0 (`20261019T004205Z-T-traceability-final.*`).
  `git diff --check` exit 0.
- Scanner regression checks: `test_views.py` (15 OK), `test_support.py` (15 OK), `test_packaging.py` (25 OK).

**No mutmut**, with the reason recorded in `docs/evidence/pf/dev-3-mutmut/classification.txt`: `preflight.py` is
class **(b)** because its named focused verifier `tests/test_preflight.py` calls `pf_helpers.git_fixture()` (real
`git init` + fixture commit via `subprocess`) and patches `preflight.subprocess.run`. §2.3 makes the named verifier
decide; the plan states there are no class (a) modules and no mutmut stanzas for this slice, and answer F10
re-classified only `db.py`/`seat_runs.py`. The plan's M8–M13 manual schedule is therefore the required evidence
and is what I ran.

### Step 7 — full suite once more — **done**

- `20261019T003844Z-suite-final-825.*` in this tree, exit 0: `Ran 825 tests in 193.866s`, `OK`.
- `20261019T004500Z-suite-final-clean-clone-86b6aab.*` in a fresh `git clone` of `86b6aab` under TMPDIR
  (`git status --short` empty), exit 0: `Ran 825 tests in 191.784s`, `OK`.
- `20261019T004000Z-suite-final-90dd8a0.*` at the evidence commit, exit 0: `Ran 825`, `OK`.

**Final: `Ran 825`, `OK`** — the plan's expected count for Task 3 (823 + 2).

## 3. VPS dev gate — for the pm (not run here)

Task 3's host line is "both". The brief reserves the VPS gate for the pm. In a separate disposable copy of this
branch head and external scratch, as dev, never a live session, no installs, with `PF_PY` the VPS's installed
≥ 3.12 interpreter and the plan's "Future execution variables" block exported (`PF_ROOT`, `TMPDIR`,
`HOME="$PF_EXTERNAL_SCRATCH/home"`, `ANJIR_DB="$PF_EXTERNAL_SCRATCH/state.db"`, `PYTHONDONTWRITEBYTECODE=1`).
Per `docs/evidence/pf/dev-2-gate.md`, the `dev` account's PATH needs `~/.cache/opencode/bin` (ripgrep) until it
has its own `rg`; otherwise 23 containment/gate tests fail with `rg failed (127)`.

```sh
# 1. Full suite once first (expected: Ran 825 tests, OK, exit 0)
"$PF_PY" -B -m unittest discover -s tests -t tests < /dev/null

# 2. Task 3 focused verifier (expected: Ran 4 tests, OK)
"$PF_PY" -B -m unittest discover -s tests -p test_preflight.py < /dev/null

# 3. Step 0's host-independence check: the handover test must pass on this Linux host (expected: Ran 67, OK)
"$PF_PY" -B -m unittest discover -s tests -p test_handover.py < /dev/null

# 4. Traceability (expected: OK: 10 requirements, 20 criteria, 9 tasks, exit 0)
"$PF_PY" -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md docs/plans/2026-10-18-anjir-pf.md < /dev/null

# 5. The M8-M13 manual schedule and the test/helper/count controls, as recorded in
#    docs/evidence/pf/dev-3-mutmut/DISPOSITIONS.md (61 subedits: save original bytes, apply one subedit,
#    run the focused command, restore by byte rewrite, rerun). Each must fail on the named subTest and pass
#    again after restore. The schedule is docs/evidence/pf/dev-3-mutmut/manual-mutation-schedule.json; the
#    Mac driver lives outside every git tree in this run's TMPDIR as `mutate.py` (it hard-codes this copy's
#    ROOT and PY), so point those two constants at the VPS copy and interpreter. Its procedure is the one
#    described in docs/evidence/pf/dev-3-mutmut/DISPOSITIONS.md.

# 6. §2.4 host gate (expected RESULT pass), after the pm creates the SCRATCH directory
sh scripts/gate.sh pf "$PF_GATE_SCRATCH" <this task's commit> 825 < /dev/null
```

The Task 3 steps are all Mac steps; the pm's VPS gate is the only remaining host step for this task.

## 4. Mutation table (M8–M13 plus the new-code subedits)

Full detail — each subTest name, the decisive failure line, and the SHA-256 of the saved and restored bytes — is
in `docs/evidence/pf/dev-3-mutmut/DISPOSITIONS.md`; raw logs are under `.devrun/pf/facts/task-3/mutations/`.
Focused command for every row:
`/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -p test_preflight.py < /dev/null`.

| ID | Subedit (one at a time) | Result | Decisive failure |
| --- | --- | --- | --- |
| M8-a | execute token contents (`sh -c`) | killed | `passing output` (92) |
| M8-b | allow duplicate keys | killed | `framing: duplicate key` |
| M8-c | allow malformed unselected framing | killed | `framing` |
| M8-d | allow an unexpected lane | killed after strengthening | `framing: valid but unexpected lane` |
| M8-e | accept empty output | killed | `a missing required window…` |
| M8-f | drop required window `1wk` | killed | `a well-framed other-account row…` |
| M8-g | drop required field `state` | killed after strengthening | `framing: missing state field` |
| M8-h | ignore extra selected windows | killed | `extra windows govern…` |
| M8-i | execute `$(`/backtick expansion | killed | `a quoted reason with spaces…` |
| M9-a | no `chatgpt` normalization | killed | `codex via the chatgpt alias` |
| M9-b | allow normalized duplicate rows | killed | `framing: codex/chatgpt duplicate row` |
| M9-c | unselected account quality governs | killed | `both Claude accounts…` |
| M9-d | key duplicates by printed lane | killed | `framing: codex/chatgpt collision` |
| M10-a | reject exit 3 | killed | `passing output` |
| M10-b | accept exit 2 | killed | `reader failure: exit 2` |
| M10-c | ignore timeout/missing reader | killed | `reader failure` (7) |
| M10-d | locate the reader from cwd | killed | `the reader lives beside the installed product…` |
| M10-e | inherit `CAPACITY_SECTIONS` | killed | `passing output` |
| M10-f | forward caller stdin | killed | `passing output` (error) |
| M10-g | change the 60-second deadline | killed | `passing output` |
| M10-h | drop `--machine` | killed | `passing output` |
| M10-i | capture stderr as the output | killed | `passing output` |
| M11-a | age `< 1800` instead of `<=` | killed | `the evaluation clock…` |
| M11-b | allow a future `read_at` | killed | same |
| M11-c | allow a reset at/past now | killed | `a reset must be absent or strictly after…` |
| M11-d | accept a non-ok state | killed | `both Claude accounts…` |
| M11-e | accept a rollout source | killed | `both Claude accounts…` |
| M11-f | accept a missing `read_at` | killed | `a numeric '-' never becomes zero` |
| M11-h | ignore a missing `read_at` entirely | killed | same |
| M11-g | `-` becomes zero | killed | same |
| M12-a | fit `< 95` instead of `<=` | killed | `percent fit` |
| M12-b | ceiling 100 | killed | `extra windows govern…` (10) |
| M12-c | rp `>` instead of `>=` | killed | `passing output: kenari` |
| M12-d | accept an insufficient second window | killed | `one failing window…` |
| M12-e | convert rp to pct | killed | `unit mismatch…` |
| M12-f | ignore the unit mismatch | killed | `unit mismatch…` |
| M12-g | user-report bypass | killed after strengthening | `bypass fit` / `bypass state` |
| M12-h | drop extra windows carrying `unit` | killed | `extra windows govern…` |
| M13-a | accept non-finite percent | killed | `pct numeric` |
| M13-b | accept a negative percent | killed after strengthening | `pct numeric` exact diagnostics |
| M13-c | accept out-of-range percent | killed | `pct numeric` |
| M13-d | accept fractional counts | killed | `rp numeric` |
| M13-e | accept a zero limit | killed | `zai numeric` |
| M13-h | accept a negative `used` | killed | `zai numeric` |
| M13-i | accept `used > limit` | killed | `zai numeric` |
| M13-f | round the Z.ai percentage first | killed | `zai exact` (3) |
| M13-g | skip extra-window row quality | killed | `reason order…` |
| N1 | trust the account path spelling, not the filesystem | killed after strengthening | `a configured but nonexistent account directory…` |
| N2 | run `b` without its directory | killed | `account b never borrows…` |
| N3 | unlimited estimate decimals | killed | `estimate rejected` |
| N4 | estimate above 100pct | killed | `estimate rejected` |
| N5 | fractional rp estimate | killed | `estimate rejected` |
| N6 | bare `claude` prefix | killed after strengthening | `unknown lane` |
| N7 | refuse an empty config instead of clearing it | killed | `account: empty override` |
| N8 | keep an explicit default config path | killed | `account: default .claude` |
| N9 | do not resolve the account path | killed | `account: account b through a symlink` |
| N10 | keep the config variable for `a` | killed | `account a removes the config variable…` |
| N11 | unbounded reader failure detail | killed after strengthening | `a reader failure detail is bounded…` |
| N12 | persist the raw reader `reason` | killed | `passing output` (7) |

**Survivors: none.** The nine first-pass survivors and what each one taught are listed in the DISPOSITIONS file's
"Survivors and their dispositions" table; each was closed by strengthening an existing subTest (no method was
added, so the count stayed 825). Every restored file hashes identically to its saved original.

## 5. Ambiguities and mistakes

Ambiguities: `.devrun/pf/plan-ambiguities.md` (Task 3 items 1–8): the 200-character bound for the reader failure
detail; the defensive `b`-without-directory refusal; `unit` decided before the missing-window reasons; ascending
string order for window names (`1wk` before `5h`); the Z.ai metadata `unit` falling back to the lane's unit;
persisting selected metadata on a readable-but-failing selection; stderr as the bounded refusal detail; and the
bare-`claude` versus `openai/` prefix edge.

### Mistakes I made in this run

1. **Ordering: I implemented Task 3 before running the brief's step-1 baseline.** The brief says to run the full
   suite once *first*; I wrote the tests and the module before doing so, so the baseline had to be measured on a
   clone of the start commit (§1). No measurement is missing, but the sequence is not what the brief asked for.
   I did the step-0 test fix and the step-1 baseline in the intended order relative to each other afterwards.
2. **A non-Git copy is not a valid baseline host.** My first baseline attempt used `git archive 9999ba0` in a
   plain directory; two frozen-item tests failed because the gate needs real Git history
   (`20261019T000900Z-suite-baseline-HEAD`). I replaced it with a real clone rather than touching those tests.
3. **Eleven of my own test expectations were wrong, not the product.** They were corrected in the test file, and
   every correction is preserved in a red log: window-name ordering (`1wk` before `5h`, `1mo` before `1wk`) in six
   places; the Claude lane's default account is `a`, not `-`; non-Claude fixture rows needed `account=-`; the 95
   boundary is `used + estimate`, so a 10pct estimate passes at 85 and fails at 85.01; `_windows()` reused one
   account for every lane; a space inside a timestamp splits the token, so it is a framing refusal, not a
   per-field one; `1/3` with `66pct` is 99.67 and cannot fit; and `still applies`/`"1.5rp"` cases.
4. **Five mutations were mis-specified by me on the first pass** (a no-op `pass` insertion, an anchor that did not
   exist, a bypass token the product already refused, and two mutations whose effect my tests could not see). Each
   was replaced by a real subedit and is recorded as `-retry`/`-retry2` in the summary JSON rather than deleted.
5. **I committed the evidence commit (`90dd8a0`) before the coverage subTest existed**, then added the
   human-output pin in a separate `test(pf):` commit (`86b6aab`). Both are local and unpushed; no commit was
   amended, so the mutation evidence commit does not contain that one extra subTest (its log is under
   `.devrun/pf/dev/20261019T003834Z-F-test_preflight-human`).
6. **Two driver scripts I wrote were buggy, not product findings**: the first command wrapper passed no argv
   (an `IndexError`), and one control row re-stated a literal that no longer existed (an anchor-count assertion).
   Both were fixed in the driver and the recorded rows are from the corrected runs.

No plan, spec, decision, capacity, packaging, process, roadmap, CHANGELOG or Pi-extension file was touched, and
no recorder/CLI/ledger behaviour changed. The only changed paths are `anjirlib/core/preflight.py`,
`tests/test_preflight.py`, `tests/test_handover.py` (step 0) and `docs/evidence/pf/dev-3-mutmut/`. Task 4 was not
started.

OK
