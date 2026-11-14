# quota-lib — code review round 4

Reviewed `54bd7e8`, delta `df87e74..54bd7e8`, against the final quota-lib spec, plan revision 3, `cr-2-pm-answers.md` and its `cr-3-pm-answers.md` amendment. Read the fix-3 report (`DONE.md`), executor tests, handback and mutation dispositions independently. No production code, tests or existing reports were changed; `DONE.md` is unchanged.

**Boundary:** honest configuration and ordinary provider/acquisition/parse failures; all machine lanes, both Claude accounts, I1 measurement provenance, I2 judging/acquisition clocks, free fallback wiring, and the required verification evidence. Human review is limited to the eleven frozen tests and spec §6 headings/error line. Finding 8 remains out of scope. This follows process §§2.1, 2.2, 2.6 and 2.15.

## Findings 12–13

| Finding | Disposition | Independently measured evidence |
|---|---|---|
| **12 — I1 across Claude and ChatGPT** | **Not fully fixed.** The originally reported coercions/omissions are fixed for Claude and the API, and for rollout records that reach validation. An empty/null primary still bypasses the rollout gate; see **14**. | Rebuilt raw-payload/default-fetcher probes: **36** Claude account/window/value combinations, **18** API combinations, **18** actual JSONL fallback combinations, and **32** Kenari/Z.ai invalid-measurement combinations pass their assertions. Missing, null, both booleans, text, NaN and ±infinity are rejected; measured zero remains valid. Either Claude account can fail without losing the other. A rollout `primary={}` or `primary=null`, however, yields `reason=error`, and a valid record followed by either malformed record silently retains the earlier measurement. |
| **13 — durable mutation evidence and reconciliation** | **Not fully fixed as answered.** The durable raw status lists and M3–M7 logs now exist, and the blanket render-path kill claim has been removed. The reconciliation of the actual survivors remains unsound/incomplete; see **15**. | Parsed both status lists: **1911 total = 1345 killed + 156 survived + 2 suspicious + 408 no tests**; the 566 non-killed entries agree exactly. The disposition table has 158 survivor/suspicious rows, including **55**, not 56, `blocking/uncovered` rows. All 21 older published survivor diffs still survive the current two-file selection. The executor's new tests kill many described edits, but eight behavior-changing rollout survivors remain and are incorrectly excused as equivalent to the fixture suite. |

**I2 remains satisfied.** Rebuilt all **12 ordered pairs of distinct lanes**, including reordered selections and Z.ai as the earlier lane, using real `default_fetchers()` with raw acquisition seams and a moving clock. Every earlier reset-110 row is expired when the later fetch completes at 120; earlier `read_at` remains 100. The original Claude A/B reproduction gives:

```text
I2 A/B exit= 3
lane=claude account=a window=5h used_pct=19.0 resets=1970-01-01T00:01:50Z read_at=1970-01-01T00:01:40Z source=api state=expired
lane=claude account=b window=5h used_pct=19.0 resets=1970-01-01T00:02:10Z read_at=1970-01-01T00:02:00Z source=api state=ok
```

Inspection also confirms that the single phase-2 judging-clock read remains after all selected fetches.

## New findings

### 14. Major — rollout selection still bypasses validation for a present empty/null primary

**Component:** machine parse/measurement provenance; continuation of finding 12.

**Locations:** `scripts/quota_lib.py:1024–1027`, `:1047–1052`; fallback error propagation at `:801–806` (`default_fetchers.chatgpt`).

The new validator is downstream of the old truthiness test `candidate.get("primary")`. A present empty object or null primary therefore never reaches the window-object/required-measurement checks. With no other file it raises a generic RuntimeError, producing `unknown reason=error` rather than the required `reason=parse`. With a preceding valid record in the same JSONL, it silently retains that earlier record instead of rejecting the file with the malformed reported measurement. This is the same present-versus-absent distinction required by I1 and required change 6, not a hostile payload assumption.

Separately, a malformed API window followed by an actually empty rollout directory loses the original parse failure: the fallback RuntimeError replaces it, again yielding `reason=error`. The added API tests substitute a successful fallback, so do not check this real terminal path.

**Evidence command:**

```sh
E perl -e 'alarm shift; exec @ARGV' 120 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/review_cases.py" < /dev/null
```

Here `E` is the contained environment defined below. The script writes synthetic JSONL under TMPDIR, patches only raw API acquisition and invokes real default fetchers. Decisive output (`review-cases.stdout`; stderr empty):

```text
EMPTY_PRIMARY exit= 3
lane=chatgpt account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=error
NULL_PRIMARY exit= 3
lane=chatgpt account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=error
VALID_THEN_EMPTY exit= 3
lane=chatgpt account=- window=5h used_pct=19.0 resets=- read_at=1970-01-01T00:01:30Z source=rollout state=stale
VALID_THEN_NULL exit= 3
lane=chatgpt account=- window=5h used_pct=19.0 resets=- read_at=1970-01-01T00:01:30Z source=rollout state=stale
INVALID_API_NO_ROLLOUT exit= 3
lane=chatgpt account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=error
```

**Fix needed:** distinguish absent windows from present unusable windows before truthiness filtering. A selected file containing the invalid reported measurement must be skipped under the required machine validation rule, with an older valid file still eligible. If no valid fallback remains, preserve/report a parse failure, including after an API parse failure. Add real default-wiring tests for empty/null primary, valid-then-invalid records, older-file fallback and no-fallback termination. Keep the human/TUI parsers unchanged.

### 15. Major — survivor dispositions substitute fixture equivalence for behavioral equivalence, and the mutmut selection omits a required gate

**Component:** acceptance-property verification/mutation evidence.

**Locations:** `docs/evidence/quota-lib/mutation/machine-survivor-dispositions.md:94–117`, `:123–127`; `fix-3-survivor-dispositions.md:100` (the `codex_usage_data__mutmut_28` row) and `:162`; `DONE.md`, mutation configuration claim; `tests/test_quota_lib.py`, missing direct Claude boolean regression in the mutmut-selected file.

The executor's disposition explicitly calls mutations equivalent **to the current suite** because the fixtures do not exercise them. That is not an equivalence justification under the decided mutation budget. I independently reconstructed the described changes, ran the current exact two-file tests, and then distinguished eight surviving rollout edits with ordinary synthetic records:

| `x_codex_rollout_machine__mutmut_…` | Current two-file selection | Independently distinguishing behavior |
|---|---|---|
| **32** | survives, 267 tests OK | Corrupt rate-limits JSON line followed by a valid line: baseline yields `5h`, mutant stops scanning and reports no rollout. |
| **33** | survives, 267 tests OK | Primary record followed by secondary-only record: baseline retains the primary; mutant selects the latter and changes the returned window set. |
| **45** | survives, 267 tests OK | Measured primary with absent optional `window_minutes`: `5h` becomes `301min`. |
| **46, 47** | each survives, 267 tests OK | Valid primary plus secondary: mutant silently drops the reported secondary row. The claim that fixtures contain secondary does not prove coverage of its output. |
| **48** | survives, 267 tests OK | Secondary with absent `window_minutes`: `1wk` becomes `10081min`. |
| **58, 60** | each survives, 267 tests OK | Primary with absent `window_minutes`: `5h` becomes `?`. |

These affect scanning, reported windows and their identities, not merely internal exception text. They are not justified by calling unexercised branches “weak.” Required change 7 requires a kill or sound individual disposition before review, not post-merge tests for these survivors.

**Evidence commands:**

```sh
E perl -e 'alarm shift; exec @ARGV' 900 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/check_mutations.py" < /dev/null
E perl -e 'alarm shift; exec @ARGV' 120 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/additional_cases.py" < /dev/null
```

Decisive output:

```text
codex_rollout_machine_46 exit=0 Ran 267 tests ... OK restore_equal=True
codex_rollout_machine_58 exit=0 Ran 267 tests ... OK restore_equal=True
NON_EQUIVALENT codex_rollout_machine_46 base= [5h row, 1wk row] mutant= [5h row]
NON_EQUIVALENT codex_rollout_machine_58 base= [window='5h', pct=19.0] mutant= [window='?', pct=19.0]
```

The last two lines abbreviate the dictionaries; complete dictionaries and the other six distinctions are in `additional-cases.stdout`.

**Selection check:** a narrow M6 that accepts only boolean Claude utilization, leaving all other validation and messages intact, **survives `test_quota_lib` alone** and is killed by the larger selection. This directly demonstrates that the fix-3 mutmut selection can hide a regression of a required acceptance property. It is not enough to quote its aggregate kill total. The required manual M6 is nevertheless killed by the complete tests, as measured below.

**Other reconciliation defects:**

- The actual uncovered table has **55** IDs, not the report's 56. The executor's disposition omits rollout **102**, present in the raw results and original table. Its exact mutmut diff is not supplied, so its actual ID-specific disposition cannot be audited from the submitted description. My scratch inversion-of-`if not out` probe is killed, but is not proof of what the absent ID's diff was.
- `codex_usage_data__mutmut_28` is suspicious in the current raw results, but its row refers to REPORT §3 for an equivalence/boundary disposition that does **not** exist there. That section lists only the four header-case mutants for this function. Supply its actual diff and a real disposition; do not treat this row as an established equivalence. A scratch timeout-argument omission I tried is killed, but I do not assert that this is the undisclosed ID 28 diff.
- `machine-survivor-kill-evidence.txt` reports Kenari **29** survived. On the submitted HEAD, the described name-string mutation is killed by the executor's new exact-message test. Conversely rollout **99–101** still survive: the added `plan_type`-only test never reaches `if not out`, since `last` is never selected. Those three edits are justifiable as an unreachable branch with the present selection predicate, not as kills by that new test.

**Fix needed:** kill the eight non-equivalent survivors with contract-relevant assertions, or supply a genuinely applicable domain justification; move/add the required in-process boolean coverage to the mutmut selection (or use a selection that actually includes it); rerun the required mutation gate with the decided test coverage. Reconcile all raw IDs, including both suspicious results and rollout 102, with durable diffs and accurate current dispositions. Do not require exact-message assertions merely to distinguish truly equivalent user-visible behavior.

### 16. Major — rollout rewrite regresses canonical window labels for null/zero optional duration metadata

**Component:** machine rollout window identity.

**Location:** `scripts/quota_lib.py:1035–1036`.

The old machine path inherited `window_minutes or minutes` from the legacy parser. The new independent path uses `get("window_minutes", minutes)`: an explicit null or zero no longer receives the primary/secondary default, and a valid measurement is printed with `window=?`. Spec §5 requires the canonical ChatGPT window identity (`5h`/`1wk`), which consumers use to select the relevant quota window. This is an actual behavior regression in the production delta, distinct from the surviving duration mutants.

**Evidence command:** the `additional_cases.py` command above reconstructs the pre-fix module from `git show df87e74:scripts/quota_lib.py` in memory, using the same synthetic file for both implementations:

```text
WINDOW_REGRESSION None old= [{'window': '5h', 'pct': 19.0, ...}] new= [{'window': '?', 'pct': 19.0, ...}]
WINDOW_REGRESSION 0 old= [{'window': '5h', 'pct': 19.0, ...}] new= [{'window': '?', 'pct': 19.0, ...}]
```

Real default wiring also prints `lane=chatgpt ... window=? used_pct=19.0 ... source=rollout state=stale` for both cases (`review-cases.stdout`). The measurement itself is present and valid; the regression concerns optional metadata/defaulting, not a request to fabricate a missing measurement.

**Fix needed:** preserve canonical primary/secondary window identities and the previously supported fallback for missing/null/zero duration metadata on the machine side. Add both-window regressions without modifying the frozen human parser.

## Independent mutation audit

No mutmut installation or engine rerun was performed. Manual applications were made only in scratch copies below TMPDIR; the working tree was never mutated. Status arithmetic was independently parsed, not inferred from function-name filters. Detailed scripts/logs: `audit.py`, `audit.stdout`, `ownership.py`, `ownership.stdout`, `check_mutations.py`, `check-mutations.stdout`, `manual-mutations.stdout`, and `mutations/<case>/{applied.diff,stdout,stderr}`.

Accounting for **all 158** current survivor/suspicious dispositions:

| Group | Independent disposition |
|---|---|
| **81 carry-over IDs** | Accepted under the plan's carry-over boundary. All ten named functions are byte-identical to the corresponding functions in `3473f28:scripts/quota`: epoch, iso, win, finite, titled, codex_rows, parse_codex, mtime, codex_tokens, fetch_codex_rollout. |
| **21 previously published survivor diffs** | Reconstructed individually; all survive **267 tests, OK** each. Retain the 19 equivalence and two UTC/local boundary dispositions. The renderer source-string variants are indeed equivalent, not killed. |
| **54 described originally-uncovered IDs** | **35 killed**, **19 survive** under the current two-file selection. Of those 19, eight require coverage/justification as detailed in 15; the remaining eleven have defensible dispositions below. This includes the described suspicious Claude opener omission, which is killed. |
| **Rollout 102** | Missing from executor disposition; exact current diff unavailable. Not cleared by a guessed reconstruction. |
| **Suspicious codex_usage_data 28** | Unsupported cross-reference/equivalence claim; actual diff and disposition required. |

The eleven defensible surviving edits in the described group are `required_measurement` **1, 2** (default diagnostic name unused by machine call sites); rollout **15** (falsy sentinel), **39–41** (message swallowed by the same fallback handler), **50** (primary necessarily present in a selected record; missing secondary is the final iteration), **83** (`checked_epoch(None)` returns None, identical to the existing missing-reset result), and **99–101** (out-empty raise unreachable after a selected truthy primary has either appended a row or raised). These are structural reasons, not “the fixtures do not exercise it.” Recheck reachability after fixing 14.

The **408 no-tests** entries are in legacy/TUI helpers, not the new machine gate/judging functions; no behavioral coverage claim is made for them. The committed current lists are internally consistent, but come from the single-file selection, not the six-file verification prescribed by the decided answers.

### Required M3–M7, independently reapplied

Final command (includes the copied golden documents required by human tests):

```sh
E MANUAL_ONLY=1 perl -e 'alarm shift; exec @ARGV' 120 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/check_mutations.py" < /dev/null
```

Selection: `test_quota_lib test_capacity_machine test_capacity test_quota test_atria_usage test_capacity_human`.

| Case | Measured result |
|---|---|
| Unmutated baseline | **314 tests, OK** |
| **M3** — required-measurement helper returns zero for None | **Killed: 22 failures** |
| **M4** — Claude judged against account `read_at` | **Killed: 1 failure** |
| **M5** — judging clock moved before selected fetches | **Killed: 7 failures** |
| **M6** — Claude accepts boolean utilization, otherwise preserves gate | **Killed: 2 failures**; **survives the mutmut-selected `test_quota_lib` alone** |
| **M7** — missing rollout `used_percent` defaults to zero | **Killed: 2 failures** |

Every final manual application restored byte-equal source, SHA-256 `2f3fe0d5f818f41f7240b21487e239cd55a1b72d4f903aa31b498df8556ced39`, matching the developer's restoration hash. The developer's required manual kill claims are substantiated; they do not clear the other survivors.

**Review harness correction:** my initial six-file scratch run omitted `docs/`, causing one unrelated golden-file failure in the baseline and those initial M3–M7 logs. I copied the required documents and reran baseline/M3–M7; the table above uses only the corrected runs (`manual-mutations.stdout`). The initial two-file survivor runs do not need that document and remain valid. No product defect is inferred from the scratch omission.

## Rebuilt round-3 reproductions and human boundary

In addition to the invariant matrices above, rebuilt the following without reusing any prior scratch artifact:

- **Actual `sh scripts/capacity.sh --machine`**: Kenari empty window, either required measurement missing, null, booleans, text, NaN, ±infinity and zero denominator return unknown/dashes/parse/exit 3, empty stderr. Measured `used_rp=0, remaining_rp=10` returns `used_pct=0.0 state=ok`, exit 0. These are real shell-wrapper executions, not calls to `main()`.
- Actual wrapper with empty/error Kenari and Z.ai payloads: unknown/parse/exit 3, empty stderr.
- Both Claude accounts are attempted independently; an invalid account preserves the healthy account and its named row.
- Actual human wrapper with a null Codex secondary reset followed by healthy Z.ai: exit 0, both headings retained, healthy Z.ai row retained, empty stderr. Actual machine wrapper with Z.ai reset `10**18`: unknown/parse/exit 3, empty stderr.
- Real stdlib HTTP header validation of a synthetic multiline token, proxies disabled and an HTTPS-connect tripwire: ValueError maps to `parse` before connect. Arbitrary quoted/newline reasons become allowlisted `error`; HTTP 429 stays safely quoted; synthetic secret text does not reach the output.
- `TZ=Pacific/Kiritimati`, epoch `253402300799`: UTC checked epoch succeeds; both local variants raise `year 10000 is out of range`, confirming the two boundary dispositions.
- `git diff --quiet df87e74 -- scripts/quota tests/test_capacity.py` returned **0**. The eleven frozen tests pass in both measured relevant selections. No delta to the human headings/error-line implementation was found, and the wrapper reproduction preserves them. Finding 8 was not reopened.

Logs: `review-cases.stdout`/`.stderr` and `additional-cases.stdout`/`.stderr` under TMPDIR; both stderr files are empty.

## Contained execution and measured suite results

All scratch files and logs are under the brief's unchanged TMPDIR. `E` means:

```sh
env -i HOME="$TMPDIR/empty-home" TMPDIR="$TMPDIR" \
  PATH="$TMPDIR/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
  PYTHONPATH="$TMPDIR/offline:.:tests" PYTHONDONTWRITEBYTECODE=1
```

System-Python commands omit `/opt/homebrew/bin` from PATH. HOME was an empty directory under TMPDIR. A synthetic `security` executable exits 127, preventing Keychain access. `sitecustomize.py` blocks external network connections and Unix socket binds/connects outside the named TMPDIR; loopback test servers remain permitted. Commands have wall-clock bounds and stdin `/dev/null`. No installation, provider call, live session access or git write was performed.

The whole suite was run **once**, exactly with the requested discovery arguments, stdout and stderr separate:

```sh
E perl -e 'alarm shift; exec @ARGV' 900 \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests \
  < /dev/null > "$TMPDIR/suite.stdout" 2> "$TMPDIR/suite.stderr"
```

| Gate | Measured result | Logs under TMPDIR |
|---|---|---|
| Whole suite, venv Python | **exit 1; 1110 tests; 142.742s; 15 errors, no assertion failures** | `suite.stdout`, `suite.stderr`, `suite.exit` |
| `/usr/bin/python3 -B -m unittest test_quota_lib test_capacity_machine test_capacity test_capacity_human` | **exit 0; 302 tests; 6.437s; OK** | `core.stdout`, `core.stderr`, `core.exit` |
| Corrected six-file manual baseline, venv Python | **exit 0; 314 tests; 4.803s; OK** | `mutations/BASELINE/stdout`, `mutations/BASELINE/stderr` |
| Two-file survivor selections | **267 tests per application**; outcomes detailed above | `check-mutations.stdout`, individual mutation logs |

All **15 whole-suite errors** originate from the review containment guard refusing Unix sockets outside the permitted TMPDIR, including one surfaced as `PiUnknownLiveness`. These reproduce the previous review's containment-environment limitation, not failures attributed to quota-lib. I do not claim a green whole suite or independent confirmation of the developer's unrestricted Mac/VPS gate. The increased current counts reflect the executor's additional eleven tests; the fix-3 report's older 1099/291 figures are not current-HEAD counts.

Before writing this report, `git diff --quiet` returned **0**: production, tests and existing documents, including `DONE.md`, remained unchanged.

blocking: finding 12 is not fully fixed (rollout validation/error provenance, 14); non-equivalent survivors and incomplete mutation reconciliation remain (15); the rollout rewrite also regresses canonical window identity (16).
