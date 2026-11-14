# quota-lib — code review round 7

Reviewed head `275f2aa`, entire delta `19ee1ea..275f2aa`, independently against round 6 finding 15, the plan's verbatim carry-over rule, and the decided round 2–3 PM answers. No code was fixed.

**Boundary:** durable current mutation reconciliation and documentation consistency; ordinary acquisition/provider/parse failures, I1 measurement provenance, I2 acquisition/judging clocks, and the previously accepted human-output boundary remain governing. The `checked_epoch` boundary decision in `cr-2-pm-answers.md:27`, accepted in `cr-3-sol.md:13`, is not reopened. Process §§2.1, 2.2, 2.6 and 2.15 apply. Finding 8 remains outside scope.

## Delta verification

Commands:

```sh
git diff --stat 19ee1ea..275f2aa
git diff --quiet 19ee1ea..275f2aa -- scripts tests
```

Decisive output: **3 documentation files changed, 47 insertions, 36 deletions**; source/test comparison **exit 0**. The three files are `docs/evidence/quota-lib/fix-5-executor.md`, `docs/evidence/quota-lib/mutation/cr5-mutation-gate.md`, and `docs/handoffs/2026-10-18-handoff-quota-capacity-unification.md`. Production and tests are unchanged.

## Finding 15 — fixed

The material error identified in round 6 is corrected at `docs/evidence/quota-lib/mutation/cr5-mutation-gate.md:33–60,80,102–115`: the document now identifies **81** genuine verbatim carry-over survivors, lists **all 33** new/changed surviving IDs with dispositions, and explicitly retracts the disproved “20 functions all IDENTICAL” verification claim. The propagated handoff split is corrected too.

### Independent result/identity audit

I wrote `$TMPDIR/audit.py`, reading only the review tree and historical source via `git show 3473f28:scripts/quota`. It parses both durable **current six-file** result files, checks unique IDs and exact non-killed subset equality, extracts function byte ranges using AST line numbers, and compares the §5 explicit new/changed ID list with actual surviving IDs. No normalization was needed for the ten identical functions (a stronger check than name-only normalization).

The gate's `mutmut-results-all.txt` / `mutmut-results-non-killed.txt` names refer to the originating qfix5 worktree files; their current committed copies are `mutmut-results-6file-current-all.txt` and `mutmut-results-6file-current-non-killed.txt`, as identified in the executor report. Older results are not substituted for this run.

Command, run offline with empty HOME and bounded wall time:

```sh
env HOME="$TMPDIR/home" perl -e 'alarm shift; exec @ARGV' 60 \
  /usr/bin/python3 -B "$TMPDIR/audit.py" < /dev/null \
  > "$TMPDIR/audit.stdout" 2> "$TMPDIR/audit.stderr"
```

Final audit: **exit 0**, empty stderr. Decisive output:

```text
CURRENT_ALL 1914 Counter({'killed': 1390, 'no tests': 408, 'survived': 114, 'suspicious': 2})
CURRENT_NON_KILLED 524 Counter({'no tests': 408, 'survived': 114, 'suspicious': 2}) EXACT_SUBSET True
SURVIVOR_PARTITION carry=81 changed=33 suspicious=2 missing=0 extra=0 overlaps=0
NO_TESTS_PARTITION 408 FUNCTION_COUNTS_EXACT True
TOTAL_ARITHMETIC 1390+81+33+2+408=1914; rollout102=killed
AUDIT_PASS
```

All 81 carry-over IDs belong to exactly these byte-identical functions (actual individual IDs are printed in `audit.stdout`):

| Function | Survived |
|---|---:|
| epoch | 2 |
| iso | 2 |
| win | 12 |
| finite | 1 |
| titled | 4 |
| codex_rows | 19 |
| parse_codex | 19 |
| mtime | 1 |
| codex_tokens | 3 |
| fetch_codex_rollout | 18 |
| **Total** | **81** |

The 408 no-tests entries match the function counts in §2c, resolving its legacy shorthand (`header_rows` → `codex_header_rows`, `api_rows` → `codex_api_rows`, `usage` → `codex_usage`, `refresh_token` → `codex_refresh_token`, `api` → `fetch_codex_api`, `usage_call` → `codex_usage_call`). No coverage is claimed for these entries.

### Dispositions checked

I checked the new/changed dispositions against source control flow, stored exact diffs in `mutation/new-code-survivor-diffs.txt`, earlier individual evidence and round 6's exact-edit audit:

| IDs | Conclusion |
|---|---|
| `checked_epoch` 5,7 | Correctly retain the decided timezone-boundary disposition, **not** unconditional equivalence. UTC conversion succeeds for epoch 253402300799; both local variants raise ValueError under Pacific/Kiritimati. This host reports `year 0 is out of range` rather than the earlier host's `year 10000 is out of range`; the acceptance/rejection distinction is reproduced. |
| `claude_oauth_token` 38; `reason_token` 8 | Falsy sentinel reaches the same fallback; added X characters already satisfy isalnum. |
| `_claude_lines`, `_kenari_lines`, `_zai_lines` 9,10 each | Mutated source strings remain in machine_state's non-None/non-rollout class; emitted source text stays api. |
| `default_fetchers` 10 | Initial api_error sentinel is overwritten by the caught API exception before fallback can observe it; success returns early. |
| `jq_round` 9 | Predicate differs only at ±0, where both rounding branches return zero. |
| `human_lines` 10,11,12 | Lookup default is unused for valid CLI section keys, all present in SECTION_LANES. |
| `codex_rollout_raw` 14; `codex_rollout_machine` 15 | Initial unselected-record sentinel is only tested for falsiness; selection replaces it. |
| `claude_usage_data` 14,15; `codex_usage_data` 5,6,9,10 | Request normalizes header-name case identically; independently checked header_items equality without opening a connection. |
| `required_measurement` 1,2 | Production machine call sites supply explicit diagnostic names; mutated default is unused on that path. |
| `codex_rollout_machine` 39,40,41 | RuntimeError text is swallowed by the same skip-file handler. |
| `codex_rollout_machine` 50 | Selected records contain primary; absent secondary is the final iteration, so continue and break are equivalent. |
| `codex_rollout_machine` 81 | checked_epoch(None) returns the same None as the omitted-reset branch. |
| `codex_rollout_machine` 97,98,99 | Empty-out branch is unreachable: selected primary appends a row or raises. Message mutation cannot change output. |

These are **31 structural/domain equivalents + 2 boundary dispositions = 33**, not a new blanket equivalence claim. The two suspicious IDs are exactly `claude_rows` 22 and `codex_usage_data` 28; their prior independently confirmed manual kills remain valid because neither code nor tests changed. Rollout 102 remains engine-killed. This round does not claim a fresh manual-mutant or engine execution.

All numerical tables and splits in `cr5-mutation-gate.md` reconcile: 16 + 17 = 33; 81 + 33 = 114; 114 + 2 = 116; 116 + 408 = 524; 1390 + 524 = 1914. Its earlier incorrect 97/20 assertions now occur only as explicitly rejected historical claims. No mutmut rerun was necessary.

## New findings

### 17. Minor — executor summary attaches the 33-ID split to the sixteen reclassified IDs

**Component:** documentation/evidence summary.

**Location:** `docs/evidence/quota-lib/fix-5-executor.md:37–42`.

**Evidence command:** `git diff 19ee1ea..275f2aa -- docs/evidence/quota-lib/fix-5-executor.md` and `nl -ba docs/evidence/quota-lib/fix-5-executor.md`.

**Decisive text:** “sixteen survivors … were misfiled as carry-over. Their actual dispositions (31 structural equivalences plus the two decided … timezone-boundary ones) …”. The immediate antecedent is sixteen, but the parenthesis totals 33. The sixteen reclassified IDs comprise **14 structural + 2 boundary**; **31 + 2** describes the entire new/changed group, including the separately listed 17 machine survivors.

**Fix recommended:** say “The full 33-ID new/changed group has 31 structural equivalences plus two boundary dispositions,” or change the parenthesis for the sixteen to “14 structural plus two boundary.” This is non-blocking: the linked reconciliation and subsequent statement that the 17 are part of the 33 make the actual partition unambiguous. It does not preserve the false carry-over exemption or reopen finding 15.

No new blocking or major findings. The whole documentation delta was reviewed; no production regression or contradiction with the decided machine design was found.

## Measured suite results

The whole suite ran **once**, with HOME an initially empty directory below the brief's unchanged TMPDIR, stdin `/dev/null`, a 900-second alarm, and separate stdout/stderr files:

```sh
env HOME="$TMPDIR/home" perl -e 'alarm shift; exec @ARGV' 900 \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests \
  < /dev/null > "$TMPDIR/suite.stdout" 2> "$TMPDIR/suite.stderr"

env HOME="$TMPDIR/home" PYTHONPATH=tests perl -e 'alarm shift; exec @ARGV' 120 \
  /usr/bin/python3 -B -m unittest \
  test_quota_lib test_capacity_machine test_capacity test_capacity_human \
  < /dev/null > "$TMPDIR/focused.stdout" 2> "$TMPDIR/focused.stderr"
```

| Gate | Measured result |
|---|---|
| Whole suite, venv Python | **exit 0; 1118 tests; 196.099s; OK** |
| Four requested modules, system Python | **exit 0; 310 tests; 3.681s; OK** |
| Stored-results/identity/boundary/header audit | **exit 0; AUDIT_PASS** |

Only this report was written in the review tree. Scratch audit and execution logs are under the named TMPDIR. No production/test/delivered-evidence edits, installations, network calls, or git writes were performed.

OK
