# Code review round 2 — quota-lib

Reviewed head `f780a16`, fix delta `619d55a..ca5c225`, against the specification, plan revision 3, round-1 report and PM answers. No product or test fixes were made.

**Boundary:** quota fetch/parse, default free-path wiring, machine freshness/state/grammar/secrecy, human headings/error handling and the eleven frozen tests, integration and mutation evidence. Sources: BRIEF.md; spec §§4–10; plan Global Constraints/Review Focus; process §§2.1, 2.6, 2.15. This is the specified honest-configuration/provider-failure model, not an arbitrary hostile-provider model. Finding 8's numeric-format changes are not judged.

## Execution and evidence

All reviewer scripts, copies, fixtures and logs are below the brief's unchanged `$TMPDIR`. Commands used an empty HOME there, stdin `/dev/null`, no installs and no provider calls. **E** abbreviates:

```sh
env -i HOME="$TMPDIR/empty-home" TMPDIR="$TMPDIR" \
  PATH="$TMPDIR/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
  PYTHONPATH="$TMPDIR/offline:tests" PYTHONDONTWRITEBYTECODE=1
```

`$TMPDIR/bin/security` exits 127. `$TMPDIR/offline/sitecustomize.py` rejects non-loopback urllib requests and external TCP connections, and rejects Unix-socket binds outside TMPDIR. Loopback HTTP remains available for the repository tests. For reviewer scripts that import `scripts`, PYTHONPATH additionally includes the review root. The system-interpreter quota runs omit `/opt/homebrew/bin` from PATH.

The real-header reproduction explicitly uses the real stdlib opener with proxies disabled and an HTTPS `connect` replacement that must not be reached. It records the actual header-validation `ValueError`, rather than merely testing the offline blocker's exception.

## Round-1 findings

| Finding | Disposition | Independently measured evidence |
|---|---|---|
| **1 — F9 scanner** | **Fixed.** | Literal patch targets replace the dynamic helper; the frozen scanner is unchanged. Focused command below: **1 test OK**. The requested whole suite also passes under the stated containment environment. |
| **2 — empty/error payloads and missing Z.ai usage** | **Fixed for the reported cases.** | Rebuilt `{}` / `{"code":401,...}` cases for both providers now emit one unknown row, dash values, `reason=parse`, exit **3**. Missing Z.ai measurements likewise emit unknown, not zeros. Actual human error-fixture dispatch is covered by the passing tests and retains `Z.ai: quota unavailable`, exit 0. A related incomplete-window defect remains for Kenari: new finding **9**. |
| **3 — Claude failure isolation/account identity** | **Fixed.** | Through the real default fetcher, failing A calls both `[None, '~/.claude-b']` and yields named A-unknown/B-ok rows; failing B preserves A-ok/B-unknown. Both manual account-removal mutation and mixed-success tests are load-bearing. |
| **4 — completion timestamps and expiration** | **Not fully fixed.** | Original Z.ai clock-100→120/reset-110 case now has `read_at=...00:02:00Z state=expired`, exit **3**. Per-account completion timestamps are retained. However, Claude uses its historical `read_at` as the expiration clock even after the other account has finished; new finding **10** reproduces incorrect `ok`/exit 0. |
| **5 — fetch/parse/render containment** | **Fixed for the reported cases.** | Rebuilt actual-wrapper human null-secondary-reset case returns **0**, preserves ChatGPT and Z.ai headings and prints the healthy Z.ai row, with empty stderr. Numeric `nextResetTime=10**18` returns **3**, one unknown row, empty stderr. Per-account render failures are contained and later accounts/lanes survive in the passing tests. |
| **6 — secret-bearing reasons/line grammar** | **Fixed.** | Real stdlib malformed synthetic key produces `ValueError`; output is exactly one unknown row with `reason=parse`, exit **3**, empty stderr, sentinel absent. Arbitrary quoted/newline exception text becomes allowlisted `error`/`parse`; token escaping tests pass. |
| **7 — mutation acceptance/default wiring** | **Not fully fixed, minor evidence correction only.** | The ownership reclassification, removal of the 832-mutant coverage overclaim, in-process machine/human tests and both required manual kills are verified. All 21 published surviving non-verbatim diffs were independently reapplied; all survive the 191-test selection as recorded. The suspicious opener mutant is independently killed. Two claimed equivalences are not unconditional equivalences, and the narrative arithmetic is off by one: finding **11**. |
| **8 — human numeric formatting** | **No change required; not judged**, per corrected PM answer. | `git diff --quiet 619d55a -- tests/test_capacity.py` returns **0**. The eleven frozen tests pass in both measured quota-suite runs. No headings/error-line regression found. |

Focused scanner command:

```sh
E /Users/user/.anjir/venv/bin/python -B -m unittest \
  test_outbox.TestOutboxStructural.test_f9_whole_suite_patch_target_scan < /dev/null
```

Logs: `scanner.stdout`, `scanner.stderr` (**Ran 1 test in 0.821s; OK**).

Original reproductions were rebuilt as `$TMPDIR/review_cases.py` and run with:

```sh
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/review_cases.py" < /dev/null
```

Decisive outputs are retained in `review-cases.stdout`; stderr is empty. This covers the original empty/missing payloads, both mixed-account failures, reset-crossing clock, unsafe reasons, real header construction, and both actual-wrapper malformed-data cases. No round-1 scratch artifact was reused.

## New findings

### 9. Major — a nonempty Kenari window still fabricates missing measurements and succeeds

**Component/location:** machine provider parsing, `scripts/quota_lib.py:588–598`, especially **592–593**.

The new shape validation rejects an empty windows dictionary, but accepts `{"plan":{"windows":{"week":{}}}}`. Both missing measurements are still coerced to zero by `w.get(...) or 0`; the lane prints `used_pct=0.0 remaining_rp=0 state=ok` and exits 0. With only `remaining_rp`, missing usage becomes 0%; with only `used_rp`, missing remaining quota becomes zero and usage becomes 100%. Missing provider measurements are not a successful read under spec §5's dash/unknown contract. This is the same failure class as finding 2, now behind the newly added window-shape gate.

**Evidence:** `review_cases.py`, `KENARI_MISSING` cases, plus the real wrapper on `/usr/bin/python3`:

```sh
E CAPACITY_SECTIONS=kenari KENARI_SEAM_JSON="$TMPDIR/kenari-missing.json" \
  sh scripts/capacity.sh --machine < /dev/null
```

Fixture: `{"plan":{"windows":{"week":{}}}}`. Recorded in `kenari-wrapper.stdout`:

```text
exit= 0
lane=kenari account=- window=1wk used_pct=0.0 remaining_rp=0 resets=- read_at=2026-10-19T04:41:32Z source=api state=ok
stderr= ''
```

**Fix needed:** distinguish absent/null measurements from legitimate numeric zero before deriving percentage. Incomplete/unusable Kenari windows must not fabricate values or qualify as `ok`; emit dash measurements/unknown and exit 3, while retaining the specified human failure behavior. Add tests for empty window objects and each individually missing measurement through default fetchers/the wrapper.

### 10. Major — Claude expiration uses account read time instead of the current post-fetch clock

**Component/location:** machine freshness/state, `scripts/quota_lib.py:826–832`, especially **831–832**.

The Claude branch passes `account_read_at` as **both** `now` and `read_at` to `_claude_lines`. When A completes at 100 with reset 110 and fetching B takes until 120, A is already expired when its row is rendered, but is classified against 100. The lane-level post-fetch clock at line 820 is available but ignored for Claude state. This is not a request to change the correct historical `read_at` timestamp.

**Evidence:** `review_cases.py`, `CLAUDE_RESET_DURING_B`, using the real default fetcher with both config directories and an injected clock/free per-account fetcher:

```text
clock_at_render= 120
lane=claude account=a window=5h used_pct=19.0 resets=1970-01-01T00:01:50Z read_at=1970-01-01T00:01:40Z source=api state=ok
lane=claude account=b window=5h used_pct=19.0 resets=1970-01-01T00:03:20Z read_at=1970-01-01T00:02:00Z source=api state=ok
exit= 0
```

Expected A `state=expired` and exit **3**, preserving A's completion-time `read_at=...00:01:40Z`.

**Fix needed:** separate the state-evaluation clock from each account's acquisition timestamp. Judge Claude expiration against the current post-fetch clock; retain each account's own `read_at`. Add a default-wiring test in which fetching B crosses A's reset (and the symmetric account case where applicable).

### 11. Minor — mutation report overstates two equivalences and miscounts dispositions

**Component/location:** mutation evidence, `docs/evidence/quota-lib/mutation/REPORT.md:70–71,95`; matching summary claims in `docs/evidence/quota-lib/fix-1-deepseek.md:97–98,128`.

The `checked_epoch` UTC→local validation mutants `_5` and `_7` do not accept/reject exactly the same epochs. Local conversion can cross the datetime year boundary when UTC conversion does not. This is a range-boundary evidence defect, not evidence that ordinary quota timestamps are broken.

**Evidence:**

```sh
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/mutation_audit.py" < /dev/null
```

`mutation-audit.stdout`:

```text
RAW_COUNTS ... killed=1322, no tests=408, survived=89, suspicious=1 ... total=1820
SURVIVING_DIFFS 21 plus suspicious claude_rows__mutmut_22
TZ Pacific/Kiritimati epoch 253402300799 original checked_epoch 253402300799
mutant5 ValueError year 10000 is out of range
mutant7 ValueError year 10000 is out of range
```

The raw counts and ownership table are consistent: **21** surviving new/changed mutants (**20 new + 1 changed**), **plus one suspicious** killed manually. The prose's “20 equivalent + 1 killed-manual = 21” omits one mutant; the published diff file actually has 21 surviving diffs.

**Fix needed:** give the two timezone-sensitive survivors an accurate boundary-specific disposition (or killing tests), rather than unconditional equivalence, and reconcile the summary to 21 surviving dispositions plus one suspicious manual kill. Other inspected equivalence arguments—header case normalization, falsy sentinels, character-set duplication, state-source constants, zero rounding and validated section-domain fallback—are reasonable on their called domains.

## Independent mutation checks

`$TMPDIR/check_mutations.py` uses a scratch copy, changes only that copy, restores saved bytes after each mutation and runs the tests with no bytecode cache. Command:

```sh
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/check_mutations.py" < /dev/null
```

`check-mutations.stdout` and per-mutant stdout/stderr files retain results:

- Unmutated six-file quota suite: **295 tests OK**.
- All **21** published surviving new/changed diffs: **191 tests OK** each, confirming survival rather than assuming equivalence from passing tests.
- Required M1, remove configured account A: **295 tests, 9 failures — killed**.
- Required M2, remove `ValueError` from credentials fallback handler: **295 tests, 2 errors — killed**.
- Suspicious `claude_rows__mutmut_22`, omit the injected opener: **295 tests, 7 errors — killed**. Under the reviewer's offline blocker these are errors rather than the developer's failure classification, but the mutant is decisively rejected without any provider request.
- Both required mutants and the opener mutant restore `byte_equal=True`. Production SHA-256: `1e3bf3267b3ae9511160a7f588e26a59ab9ae3125353d290b1c66e290578022c`.
- Independently compared top-level function source against `git show 3473f28:scripts/quota`: the reported **68 surviving verbatim / 20 surviving new / 1 surviving changed / 1 suspicious new** ownership split is supported. The raw status totals are independently counted above. A fresh full 1820-mutant mutmut run was **not** performed; no tool was installed.

## Suite results measured

The requested full suite was run **once**, stdout/stderr separated, empty HOME, stdin `/dev/null`:

```sh
E /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null
```

| Gate | Measured result | Logs under TMPDIR |
|---|---|---|
| Whole suite, Python 3.12.14 | **exit 0; 1091 tests; 146.495s; OK (skipped=14)** | `suite.stdout`, `suite.stderr`, `suite.exit` |
| Six quota-related files, Python 3.12.14, unmutated scratch copy | **exit 0; 295 tests; OK** | `mutation-baseline.stdout`, `mutation-baseline.stderr` |
| Same six files, `/usr/bin/python3` (3.9.6) | **exit 1; 295 tests; 6.599s; 1 error** | `quota-system.stdout`, `quota-system.stderr` |
| `test_quota_lib test_capacity_machine test_capacity test_capacity_human`, system Python | **exit 0; 283 tests; 4.750s; OK** | `core-system.stdout`, `core-system.stderr` |
| Focused frozen F9 scanner, Python 3.12 | **exit 0; 1 test; 0.821s; OK** | `scanner.stdout`, `scanner.stderr` |

Six-file command: `-m unittest test_quota_lib test_capacity_machine test_capacity test_quota test_atria_usage test_capacity_human`.

The system-Python error is `test_quota.TestQuota.test_self_test`: Python 3.9 rejects `2026-10-18T04:00:00.13+00:00`. I independently restored the relevant `scripts/quota`, `scripts/quota_lib.py` and test from `619d55a` in a scratch copy and reran that case: **the identical error**, before the fix delta (`system-baseline.stdout`, `system-baseline.stderr`). It is not attributed to this fix.

The whole-suite result is the contained/offline gate, **not** a claim of unrestricted host equivalence. In particular the existing hard-coded `/tmp/anjir-test-<pid>.sock` bind is denied before creation; Unix-socket tests may also skip because the allowed TMPDIR exceeds AF_UNIX path limits. No unrestricted live rerun was attempted.

Final `git diff --quiet f780a16 -- scripts tests docs` returned **0**. Only this review report was added by the reviewer; no git writes, source fixes, provider requests or live-session inspection were performed.

This is a second blocking round on the quota parsing/state responsibility. Process §2.2 requires the PM's design review before another patch on that component.

blocking: missing Kenari measurements still yield fabricated usable quota, and Claude can report an already-expired account as ok with exit 0.
