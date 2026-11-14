# quota-lib — code review round 6

Reviewed `847fc48`, delta `252c8a1..847fc48`, against the final specification, plan revision 3, rounds 2–3 PM answers, round-5 review and `fix-4-gate.md`. Production code and tests are unchanged in this delta (`git diff --quiet 252c8a1..847fc48 -- scripts tests`: exit 0).

**Boundary:** ordinary provider/configuration/acquisition/parse failures; I1 measurement provenance and I2 acquisition/judging clocks across all machine lanes and both Claude accounts; required mutation evidence. Human mode is checked against the eleven frozen capacity tests and spec §6 headings/error line. Finding 8 remains out of scope. Process §§2.1, 2.2, 2.6 and 2.15 apply. This review does not propose another production patch or reopen the decided machine design.

## Finding 15 — not fully fixed: the engine gate is delivered, but the current survivor reconciliation is false

**Severity:** major, existing finding 15 (not a new finding).

**Component:** acceptance-property verification / durable mutation evidence.

**Locations:** `docs/evidence/quota-lib/mutation/cr5-mutation-gate.md:33–57,95–113`; `docs/evidence/quota-lib/fix-5-executor.md:34–35`; `docs/handoffs/2026-10-18-handoff-quota-capacity-unification.md:115–117`.

### What is now fixed

The required engine run is no longer deferred. I independently reproduced it using the delivered `setup.cfg` and test `conftest.py` in a scratch tree below TMPDIR. The six selected test files, `also_copy` scripts and copied golden evidence work. Ordinary test fixtures must accompany the copied tests, and the mutation venv must precede system Python on PATH for the shell wrapper; with these in place, stats, clean tests and the mutation run complete. These are not defects in the delivered harness.

The reproduced **entire raw result is line-for-line identical** to the submitted current all-status file:

```text
ENGINE_RAW_EQUAL True
COUNTS Counter({'killed': 1390, 'no tests': 408, 'survived': 114, 'suspicious': 2})
1914/1914  killed=1390  no-tests=408  suspicious=2  survived=114
```

Both suspicious mutants are genuinely killed when their exact generated edits are applied to plain source and the six-file suite is run. Rollout 102 is killed too. M3–M7 are all killed, including the narrow boolean-only M6. Thus neither test selection nor a production coverage failure is the remaining objection.

### What is still wrong

The new reconciliation asserts that **97 survivors in 20 functions are byte-identical carry-over from `3473f28:scripts/quota`**, including an explicit assertion that every comparison was identical. That is false. Only **81 survivors in ten functions** qualify. Sixteen survivors in ten other functions are new/changed code, not verbatim carry-over. Normalizing a function name cannot make an absent function exist or remove changed implementation bytes.

Evidence commands (bounded Python audit in TMPDIR):

```sh
git show 3473f28:scripts/quota > "$TMPDIR/original-quota"
env HOME="$TMPDIR/home" perl -e 'alarm shift; exec @ARGV' 60 \
  /usr/bin/python3 -B "$TMPDIR/audit.py" < /dev/null \
  > "$TMPDIR/audit.stdout" 2> "$TMPDIR/audit.stderr"
```

The audit extracts complete top-level function source using AST line ranges, compares exact source bytes, and groups the actual current surviving IDs. Decisive output:

```text
IDENTITY checked_epoch 2 MISSING
IDENTITY claude_oauth_token 1 DIFFERENT
IDENTITY reason_token 1 MISSING
IDENTITY _claude_lines 2 MISSING
IDENTITY _kenari_lines 2 MISSING
IDENTITY _zai_lines 2 MISSING
IDENTITY default_fetchers 1 MISSING
IDENTITY jq_round 1 MISSING
IDENTITY human_lines 3 MISSING
IDENTITY codex_rollout_raw 1 MISSING
```

The ten genuinely identical functions and counts are `epoch` 2, `iso` 2, `win` 12, `finite` 1, `titled` 4, `codex_rows` 19, `parse_codex` 19, `mtime` 1, `codex_tokens` 3 and `fetch_codex_rollout` 18: **81** total.

This is not merely an arithmetic typo. The plan permits the carry-over exemption **only for verbatim moved code**. The new document uses a fabricated identity result to exempt new/changed code, and describes carry-over dispositions collectively as equivalent. In particular:

- `checked_epoch` **5,7** are **not unconditional equivalents**. They have the expressly decided timezone-boundary disposition, already documented correctly in `mutation/REPORT.md:69–70`. Reproduced with `TZ=Pacific/Kiritimati`, epoch `253402300799`: UTC is `9999-12-31 23:59:59+00:00`; local conversion raises `ValueError: year 10000 is out of range`.
- `default_fetchers` **10** changes the newly introduced `api_error = None` to `api_error = ""`. It is a new/changed survivor, not a function copied from the historical quota script. Its actual defensible disposition is that an API success returns immediately, while every path reaching fallback has overwritten `api_error` with the caught API exception. The initial sentinel is never observed. The delivered current report instead gives it only the invalid carry-over exemption.
- The other fourteen misclassified IDs also need their actual dispositions retained, rather than an assertion that their functions existed unchanged in the historical source.

**Fix needed:** correct the durable current reconciliation and propagated executor/handoff summaries. The correct split is **81 verbatim carry-over + 33 new/changed survived + 2 suspicious manually killed = 116**. Of the 33 surviving new/changed IDs, **31 have structural/domain equivalences and two have the accepted timezone-boundary dispositions**. List their IDs and exact edits, or explicitly link each unchanged edit to its durable earlier diff/disposition; add the current `default_fetchers` 10 disposition. Do not call all 97 byte-identical or all survivors behaviorally equivalent. Preserve the historical/current distinction for older evidence.

**No production change or another identical engine rerun is requested.** The required run has now been independently confirmed. The remaining requirement is an accurate durable reconciliation, which round 5 explicitly required alongside that run. Reviewer reconstruction does not make the executor's false current evidence true.

## Independent audit of every non-killed disposition

`audit.py` exported the exact generated edits for all **116** survived/suspicious IDs to `$TMPDIR/survivor-diffs.txt`. All **35** non-carry-over IDs were individually applied to plain source in TMPDIR and tested with the six-file suite; the additional rollout 102 edit was tested too. Every scratch application was restored byte-equal. The review tree's source was not modified.

| Group | Independent result and disposition |
|---|---|
| 81 genuine carry-over IDs | All ten containing functions are byte-identical to `3473f28:scripts/quota`; accepted under the plan's carry-over boundary, not claimed equivalent. |
| `checked_epoch` 5,7 | Survive; retain the decided UTC/local boundary disposition, not unconditional equivalence. |
| `claude_oauth_token` 38 | Survives; empty-string/None sentinel takes the same fallback, never escapes. |
| `reason_token` 8 | Survives; added `X` characters already satisfy `isalnum()`. |
| `claude_usage_data` 14,15; `codex_usage_data` 5,6,9,10 | All survive; Request normalizes header-name case identically. |
| `_claude_lines`, `_kenari_lines`, `_zai_lines` 9,10 each | All survive; `machine_state` distinguishes None/rollout/other, not these API-string spellings; printed source remains api. |
| `required_measurement` 1,2 | Both survive; changed diagnostic default is unused by production machine callers, which pass explicit names. |
| `default_fetchers` 10 | Survives; initializer overwritten before any fallback observation, as explained above. |
| `jq_round` 9 | Survives; the two rounding branches agree at ±0, the only changed predicate boundary. |
| `human_lines` 10,11,12 | All survive; valid section keys are all in SECTION_LANES, so changed lookup defaults are unused on the CLI domain. |
| `codex_rollout_raw` 14; `codex_rollout_machine` 15 | Survive; unselected-record sentinel is only tested for falsiness, selected records replace it. |
| `codex_rollout_machine` 39–41 | Survive; RuntimeError message is swallowed by the same skip-file handler. |
| `codex_rollout_machine` 50 | Survives; selected records necessarily contain primary. An absent secondary is the final loop iteration, where break and continue are equivalent. |
| `codex_rollout_machine` 81 | Survives; calling `checked_epoch(None)` gives the same None as the omitted-reset branch. |
| `codex_rollout_machine` 97–99 | Survive; selected primary either appends a row or raises, so the empty-out branch is unreachable; message changes cannot affect output. |
| `claude_rows` 22 | Engine suspicious; exact edit removes opener forwarding. Manual six-file run: **10 errors**, killed. |
| `codex_usage_data` 28 | Engine suspicious; exact edit reverses HTTP-401 equality. Manual run: **3 errors**, killed. |
| `codex_rollout_machine` 102 | Engine killed; exact edit discards remembered parse_error. Manual run: **1 error**, killed. |

The executor's “10/3 tests failed” descriptions are substantively supported, though unittest reports these as errors rather than assertion failures. The six-file selection and current raw statuses are accepted. The 408 no-tests entries match the actual run and remain explicitly unclaimed legacy/TUI-helper coverage.

### Required manual mutants

Command: bounded `$TMPDIR/manual.py` driver, with each child running:

```sh
/Users/user/.anjir/venv/bin/python -B -m unittest \
  test_quota_lib test_capacity_machine test_capacity test_quota test_atria_usage test_capacity_human
```

Cwd is the plain scratch tree; HOME is empty below TMPDIR; stdin is `/dev/null`; each child has a 60-second timeout. Logs and applied diffs are under `$TMPDIR/manual/<case>/`. External socket connections are denied by the injected sitecustomize for these manual runs.

| Case | Measured six-file result (322 tests each) |
|---|---|
| Baseline | OK |
| M3 — required helper returns 0 for None | Killed, 25 failures |
| M4 — Claude judged using account read_at | Killed, 1 failure |
| M5 — judging clock read before fetching lanes | Killed, 7 failures |
| M6 — accept only boolean Claude utilization, retain other validation | Killed, 2 failures |
| M7 — absent rollout used_percent defaults to 0 | Killed, 5 failures |

`manual.stdout` ends with `RESTORED True`.

## I1, I2 and human boundary

Independent requirement-driven probes (`$TMPDIR/probes.py`, bounded 60 seconds, exit 0, empty stderr) exercised real default-fetcher wiring with raw acquisition seams and actual synthetic JSONL for rollout:

```text
I1_CLAUDE 36 combinations PASS
I1_CHATGPT_API 18 combinations PASS
I1_ROLLOUT 18 combinations actual JSONL PASS
I1_KENARI 18 combinations PASS
I1_ZAI 18 combinations PASS
I2_ALL_12_ORDERED_PAIRS default fetchers acquisition100 judgement120 PASS
I2_CLAUDE_A_B acquisition100/120 judgement120 PASS
ALL_PROBES_PASS
```

I1 cases cover both Claude accounts/windows, both API windows, both rollout windows, both required Kenari fields and both required Z.ai fields: missing, null, true, false, text, NaN, ±infinity are rejected; measured zero remains valid. A malformed Claude account leaves the healthy account's two rows intact. Invalid ChatGPT API measurements with no usable rollout remain unknown/parse. Rollout invalid measurements become unknown/parse instead of fabricated zero.

I2 covers every ordered pair of distinct lanes, including reordered sections and Z.ai first: an earlier source acquired at 100 with reset 110 is expired after the later fetch advances the clock to 120, retaining read_at=100. Claude A/B separately retains read_at 100/120 and judges both at 120. Source inspection confirms phase-2 clock capture still occurs once after all selected acquisitions.

All eleven frozen `tests/test_capacity.py` tests pass in the measured system-Python gate. Neither human implementation nor frozen tests changed in this delta. No new headings/error-line regression is present; finding 8 was not reopened.

## New findings

None numbered 17 or above. The incorrect new reconciliation is the unfulfilled part of existing finding 15, not a duplicate new finding. No production defect was found in this documentation/evidence-only delta.

## Measured suite results

The whole suite ran **once**, with HOME an empty directory below the brief's unchanged TMPDIR, stdin `/dev/null`, a 900-second alarm, and stdout/stderr separated:

```sh
env HOME="$TMPDIR/home" perl -e 'alarm shift; exec @ARGV' 900 \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests \
  < /dev/null > "$TMPDIR/suite.stdout" 2> "$TMPDIR/suite.stderr"
```

| Gate | Measured result |
|---|---|
| Whole suite, venv Python | **exit 0; 1118 tests; 179.963s; OK** |
| `/usr/bin/python3 -B -m unittest test_quota_lib test_capacity_machine test_capacity test_capacity_human`, PYTHONPATH=tests | **exit 0; 310 tests; 3.548s; OK** |
| Six-file manual baseline | **exit 0; 322 tests; 5.211s; OK** |
| `scripts/quota --self-test`, empty HOME | **exit 0** |
| Independent full six-file mutmut rerun | **1914 total; 1390 killed; 114 survived; 2 suspicious; 408 no tests; raw statuses identical to delivery** |

Evidence is under the named TMPDIR: `suite.*`, `focused.*`, `engine*`, `rerun-results.txt`, `audit.*`, `survivor-diffs.txt`, `manual.*`, `manual/`, `probes.*`, `boundary.*`, `selftest.*`. Only this report was added to the review tree; no tracked production, tests or delivered evidence was edited, and no git writes were performed.

blocking: major finding 15 remains open only for the inaccurate durable current survivor reconciliation — the six-file engine gate, suspicious kills and M3–M7 are now confirmed, but 16 new/changed survivors are falsely exempted as byte-identical carry-over, including the two non-equivalent timezone-boundary mutants.
