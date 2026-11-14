# DONE — quota-lib code review round 1, findings 1–8

Seat: developer · slice `quota-lib` · branch `quota-lib` · base `619d55a` ·
head at the time of writing `ca5c225`.

Writable root: the clone in this scratchpad. TMPDIR: `dev-quota-fix-1-tmp` (unchanged). Every
scratch file (mutation copies, repro scripts, logs) is under that TMPDIR or `.devrun/quota/fix-1/`
inside the clone. Nothing was written to `/tmp` or `/private/tmp` directly, and no network,
provider, keychain, or live session was touched (empty `HOME` under TMPDIR, injected
openers/fetchers, `ZAI_QUOTA_JSON`/`KENARI_SEAM_JSON` fixtures).

## Commits (oldest first)

| sha | subject |
|---|---|
| `0fa9b2e` | fix(quota_lib): express test patches as literal mock.patch.object targets |
| `66ac801` | fix(quota_lib): treat empty/error payloads and missing values as parse failures |
| `4cf32f4` | fix(quota_lib): one failure boundary per configured claude account |
| `36cc892` | fix(quota_lib): stamp read_at per fetch and judge expiry after it |
| `359b982` | fix(quota_lib): contain fetch, parse and render inside each lane boundary |
| `8465d59` | fix(quota_lib): print reason from a fixed vocabulary as exactly one token |
| `1615afe` | fix(quota_lib): keep the old per-lane numeric formatting in human mode |
| `2407531` | test(quota_lib): cover the machine and human layer in-process |
| `09ddf11` | test(quota_lib): kill the changed-code survivors from the mutation run |
| `a937482` | test(quota_lib): pin lane identity, per-account read_at and reason escaping |
| `69ac20d` | test(quota_lib): pin the keychain service name, reason attributes and section aliasing |
| `6f1398c` | test(quota_lib): pin the reason token of a per-lane render failure |
| `5a01bd2` | test(quota_lib): kill the reviewer's second manual mutant |
| `8dfb0c6` | docs(quota): replace the mutation report with the re-run after the fixes |
| `ca5c225` | docs(quota): record the reviewer's cases and the numeric parity re-run |

`tests/test_capacity.py` is unchanged (`git diff 619d55a -- tests/test_capacity.py` is empty) and
its eleven tests stay green.

## Per finding

Each was done as written. Every one has a failing test shown first (log path given), then the code,
then the green rerun; the reviewer's own case is reproduced for every finding that had one
(`docs/evidence/quota-lib/cr-1-fix-reproduction.txt`).

### 1. F9 whole-suite scanner — done as written
- Red: the focused gate failed with `('test_quota_lib.py', '<unresolved>', 'quota_lib') : F9 name
  patched off core.outbox` (before-suite log `.devrun/quota/fix-1/suite-venv-before.stderr:334`).
- Fix: the dynamic `setattr(quota_lib, name, value)` helper is gone; each of the nine call sites
  now starts `mock.patch.object(quota_lib, "<literal>", …)` through one `HomeCase.start()` helper.
  The scanner is not modified or exempted.
- Green: `test_f9_whole_suite_patch_target_scan` → `OK`; whole suite green (below).

### 2. Empty/error payloads and missing values — done as written
- Red: `f2-red.log` — 14 failures across `ZaiMachineRowsCase`, `KenariMachineRowsCase`,
  `ZaiHumanFailureCase`, `MachineModeEmptyPayloadCase`, `MachineCliDispatchCase`.
- Fix: `zai_machine_rows`/`kenari_machine_rows` raise `QuotaError` (reason `parse`) for a non-object,
  an API error object, no limits/windows, a non-object window, and a Z.ai window without
  `currentValue`/`usage`; the fabricated `used=0 limit=0` path is gone. Machine mode therefore prints
  the `unknown` row with `-` values and exits 3; human mode keeps the frozen `Z.ai: quota unavailable`
  line and exits 0. The characterization test that blessed the zero was replaced.
- Reviewer's case: `zai-quota-empty.json`, `zai-quota-error.json`, `zai-quota-missing-values.json`,
  `kenari-quota-empty.json` → `state=unknown reason=parse`, exit 3; human → heading + one error line.

### 3. Per-account Claude boundary — done as written
- Red: `ClaudePerAccountFailureCase` — `account=-` and only one attempt recorded.
- Fix: `claude_accounts()` enumerates the configured accounts; `default_fetchers()` fetches each in
  its own `try`; `machine_lines` renders a failed account as `account=a`/`account=b`.
- Reviewer's case (A fails, B attempted): `account=a … state=ok` **and**
  `account=b … state=unknown reason="HTTP 401"`.

### 4. Per-source `read_at`, post-fetch expiry — done as written
- Red: the reviewer's clock case gave `state=ok` with `read_at=…:100Z`.
- Fix: `machine_lines(clock=…)` reads the clock **after** each fetch; `default_fetchers(clock=…)`
  stamps each Claude account and the chatgpt API read; the rollout keeps the file mtime; `expired` is
  decided against the post-fetch clock.
- Reviewer's case: `read_at=1970-01-01T00:02:00Z source=api state=expired` (reset 110, clock 100→120).

### 5. Containment of fetch/parse/render — done as written
- Red: `f5-red.log` — human wrapper exit 1 with `TypeError: an integer is required (got type
  NoneType)`, machine wrapper exit 1 with `OverflowError`.
- Fix: parse+render for every lane/account is inside the boundary; `checked_epoch` validates
  timestamps at parse time and `iso_z` never raises.
- Reviewer's cases: `sh scripts/capacity.sh` with a null secondary reset → exit 0, headings kept,
  the valid Z.ai section still printed; `--machine` with `nextResetTime = 10**18` → exit 3, one
  well-formed `unknown` row, empty stderr.

### 6. Sanitized, single-token reason — done as written
- Red: the sentinel appeared in the row; an embedded newline produced two physical lines.
- Fix: `reason_of()` maps to a fixed vocabulary (`HTTP <code>`, `timeout`, `network`, `parse`,
  `no-key`, `config`, `error`) and never returns exception text; `reason_token()` quotes and escapes.
  The ineffective secret test (missing fixture + unused `GLM_KEY`) was replaced.
- Reviewer's case: a synthetic multi-line key read from a temporary `HOME` and pushed through real
  stdlib header construction → exit 3, `reason=parse`, `secret_in_output= False`,
  `second_line_in_output= False`.

### 7. Mutation evidence — done as written
- Re-run on a fresh copy under TMPDIR, mutmut 3.8.0, `source_paths=scripts/quota_lib.py`,
  `tests_dir=tests/test_quota_lib.py`. **1820 mutants: 1322 killed, 89 survived, 1 suspicious, 408
  "no tests"** (effective killed 1323 after the manual verification of `claude_rows__mutmut_22`).
- Survivors classified by diff ownership against `3473f28` (AST function comparison): **new 1106,
  changed 192, verbatim 522**. All **21** new/changed survivors have an individual disposition:
  19 proved equivalent; 2 have a timezone-boundary disposition (`Pacific/Kiritimati`, epoch
  `253402300799`); and 1 suspicious mutant was killed manually. The 68 verbatim survivors are the
  plan's permitted carry-over.
- The two manual mutants from the review are **both killed**, applied and restored byte-for-byte
  (SHA-256 `1e3bf326…022c` before and after): `if claude_account_a():` → `if False:` (9 failures) and
  removing `ValueError` from the credentials-file fallback (2 errors). The second needed a new test,
  which is committed (`5a01bd2`).
- The machine/human layer is now inside the mutation selection through in-process tests, so its
  mutants are evaluated (`machine_lines` 119/119 killed, `human_lines` 36/39, `default_fetchers`
  27/27, `main` 25/25). The overclaiming text in `REPORT.md` was replaced; the two superseded reports
  carry a `SUPERSEDED` header. Evidence committed to `docs/evidence/quota-lib/mutation/`.

### 8. Frozen human numeric formatting — done as written
- Red: Codex `50.0` printed `50`; Claude `18.5` printed `18`.
- Fix: `_num` prints the JSON number as the old Python renderer did; `jq_round` rounds half away
  from zero as the old jq `round` did.
- Reviewer's case: `18.5 → 19%`; old raw Codex float `50.0%` vs new formatter `50.0`.
- Parity evidence (`docs/evidence/quota-lib/t6-golden-parity.txt`) compares the old renderers (the
  `3473f28` Python heredoc and the `3473f28` jq `round`) with the new ones over integer,
  integral-float, fractional, half, and negative-half values: all equal. The new offline golden
  `t6-golden-numbers.txt` is replayed by a test; `t6-golden.txt` replays identically.

## Mutation table (final run)

| Ownership | mutants | killed | survived | suspicious | no tests |
|---|---|---|---|---|---|
| new | 1106 | 1085 | 20 | 1 | 0 |
| changed | 192 | 99 | 1 | 0 | 92 |
| verbatim | 522 | 138 | 68 | 0 | 316 |
| total | 1820 | 1322 | 89 | 1 | 408 |

The 21 new/changed survivors: 19 equivalent plus 2 timezone-boundary dispositions (documented
individually in `REPORT.md` §3; the UTC/local range-check difference is not an unconditional
 equivalence), plus 1 suspicious mutant killed-manual (`claude_rows__mutmut_22`). Carry-over: 68
verbatim mutants in 10 functions.

## Whole-suite results, before and after

Command for both: `HOME=<empty dir under TMPDIR> TMPDIR=<TMPDIR> <python> -B -m unittest discover -s
tests -t tests < /dev/null`, stdout and stderr separated under `.devrun/quota/fix-1/`.

| Interpreter | Before (base `619d55a`) | After (head) |
|---|---|---|
| `/Users/user/.anjir/venv/bin/python` (3.12.14) | exit 1, **928 tests**, **1 failure** (`test_f9_whole_suite_patch_target_scan`) | exit **0**, **1091 tests**, **OK** |
| `/usr/bin/python3` (3.9.6) | exit 1, **235 tests**, **32 errors** | exit 1, **398 tests**, **32 errors** |

The 32 errors on 3.9.6 are **identical** before and after (`diff` of the sorted `ERROR:`/`FAIL:`
lists is empty). Cause: `anjir.py` refuses Python < 3.12 (`SystemExit: 2`) at import, so every test
module that imports `anjir`/`anjirlib` fails to load — the main application's documented floor, not
this slice.

The five quota files on `/usr/bin/python3` (directories with a `test_capacity_human` that does not
exist at the base, so the base run excludes it):

| Run | Result |
|---|---|
| base, `test_quota_lib test_capacity_machine test_capacity test_quota test_atria_usage` | 132 tests, **1 error** (`test_quota.TestQuota.test_self_test`: `ValueError: Invalid isoformat string: '2026-10-18T04:00:00.13+00:00'` — Python 3.9's `fromisoformat` rejects a fractional-seconds offset that 3.11+ accepts) |
| head, same five files | 271 tests, **1 error**, the same test with the same cause |
| head, plus `test_capacity_human` | 295 tests, **1 error**, the same test |

That single failure is pre-existing and outside the slice: it reproduces identically on an unmodified
`619d55a` clone under TMPDIR (`.devrun`-free `$TMPDIR/mut/baseline`, run with the same HOME and
command) and its cause is the 3.9 `fromisoformat` behaviour in the unchanged `scripts/quota`
self-test fixture, not any line this slice touched.

## Mistakes I made in this run

1. **Amended a commit mid-TDD.** I first put the reason vocabulary (finding 6) into the finding-2
   commit, then rewrote it so finding 2 raises a plain `QuotaError` and finding 6 owns the
   vocabulary. I amended `1832c3f` → `66ac801` instead of adding a follow-up commit, so the
   history reads cleaner than the work actually was. No content was lost and no gate was skipped,
   but a finding's red step is not visible as its own commit.
2. **Two shell-quoting slips in commit messages.** `36cc892` and `69ac20d` were committed with a
   backtick-quoted word interpreted by the shell, so the first message lost the word `now` and the
   second lost `reason`. Both were corrected with `git commit --amend -F <file>` before moving on.
   The amended subjects are unchanged.
3. **Wrote a test file, then rewrote it twice.** The first draft of `tests/test_capacity_human.py`
   had a duplicated `WrapperContainmentCase`/`LaneRenderContainmentCase` pair (a bad in-place
   append); I removed the duplicate block. No duplicate test ran in any recorded result.
4. **Four wrong first attempts at killing tests.** `test_default_fetchers_stamp_the_clock_per_account`
   used `self.home` on a non-`HomeCase` class; `test_human_lines_render_error_is_contained` asserted a
   `glm-` prefix for a payload whose `level` was `"x"`; `test_a_render_failure_keeps_the_lane_name`
   fed Z.ai a non-numeric `used` (which `_zai_int` never sees, because the row is already built) and
   needed a missing key instead; `test_machine_bad_lane_still_prints_later_lanes` used an
   out-of-range epoch in a hand-built row, which `checked_epoch` never sees. Each was fixed before
   the result was recorded.
5. **Two wrong repro scripts before the recorded evidence.** The first `golden_check.py` used the
   wrong secondary reset epoch, and the first `parity.py` compared jq `round` against an
   already-multiplied percent. Both were corrected and re-run; only the corrected output is
   committed.
6. **The first mutation rerun was against an intermediate tree.** I ran mutmut three times before
   the final recorded run (once at base, then after the in-process tests, then after the second
   round of killing tests). Only the final run is committed; the intermediate results were discarded
   rather than published, so the committed numbers correspond exactly to the committed tests.
7. **A `sed`-based manual-mutant script left the tree dirty between cases.** The first M1/M2 pass
   restored with `git checkout --`, which I verified by SHA-256; the recorded run re-checks the hash
   before and after each case and reports `byte_equal= True` for both.

## Verdict

OK
