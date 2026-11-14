# PF code review (gpt-6.1-sol) round 3

Reviewed `b3303cf`, Fix 1 range `6022dd8..b3303cf`, independently of developer `kenari/deepseek-v4-1-flash`. Authorities: round 2 findings, `cr-2-pm-answers.md`, PF spec revision 2.2 (particularly R2/R3/R5), plan revision 1, and process §§2.1, 2.2, 2.6, 2.15. Reviewed both production-file changes, all six changed test/helper files, and the accompanying verification/report corrections. No product or test fixes, source-file writes, or Git writes were made.

**Boundary:** recorder-owned launch authorization, account/capacity binding, durable diagnostics/check states, and the tests/evidence changed by Fix 1. Failure model: honest launch mistakes, not a hostile-user sandbox. P4 activation and real capacity integration remain future gates; fake harnesses/readers here do not establish AC15/AC16.

## Round 2 findings

| Finding | Status | Independent evidence and assessment |
| --- | --- | --- |
| **1 — exact-fit rounding** | **fixed** | `preflight.py:444-455` uses exact `Fraction` comparisons, including Decimal-to-Fraction conversion, rather than ambient-context addition. Independent wired probes with `95.0000000000000000000000000001` and `0pct` now return **2, refusal, spawned=False** for both Claude and Codex. The delivered above/equal/below matrices, including nonzero estimates, pass. Reintroducing Decimal addition in memory kills four subcases; restoring the original function makes the same verifier green. |
| **2 — reader after failed basis** | **fixed** | `seat_recorder.py:192` includes `basis_reasons` in reader suppression. Independent injected basis rejection and ledger exception both return **2, reader_calls=0, capacity_windows=None**. Delivered tests actually reach missing-row, incompatible-model, sentinel-conflict and ledger-error branches, assert null return code/windows and no spawn, and have a resolved-basis positive control. The subprocess fixture now writes its own marker; a valid launch creates it and a missing-basis launch does not. Removing suppression in memory yields four failures; restored control passes. |
| **3 — invalid Claude HOME** | **fixed** | `preflight.py:260-267,289-294` validates absolute, existing directory HOME before selecting either account. Independently reran the nine wired combinations of unset/empty/relative HOME with unset/cleared/default config-dir: **all exit 2, reader_calls=0, spawned=False**. The helper tests additionally reach missing-directory and regular-file HOME cases. Moving HOME validation after the account-a early return kills twelve subcases; restoration passes. The old contrary assertion was corrected, not retained. See judgment (a). |
| **4 — inherited config-dir in legacy fixtures** | **fixed** | Both `tests/test_seat_actor.py:190` and `tests/test_seat_runs_process.py:101` remove the inherited variable before case overrides; `seat()` now uses the same environment builder. My extra focused run of CLI/process/actor modules passes **19 tests**, including the new internally injected foreign-profile launch, which reaches execution and asserts account a. The full suite also passes without unsetting the caller variable. |
| **5 — unavailable HEAD falsely passes P3** | **fixed** | `seat_recorder.py:314-315` now marks missing prerequisites dependent regardless of existing input reasons. Independent missing-HEAD probe records **input=fail, P3=not_evaluated**, with P1/P2 still pass and P4 inactive. All six delivered absent/repeated/malformed HEAD cases execute. The additional bad-harness case still records P3 fail rather than hiding an independent failure. |
| **6 — brief-read refusal lacks diagnostic** | **fixed** | `seat_recorder.py:99-108,270-282` inserts the escaped read failure at the brief position before constructing the input check. Independent `PermissionError('brief read denied\nnext')` probe gives the escaped read diagnostic before missing HEAD, **input=fail**, P1/P3 not_evaluated, no spawn, and byte-identical stderr/refusal-log text. Delivered tests also exercise actual disappearance after path validation and verify verdict-line truncation. |
| **7 — red post-restore reruns reported green** | **fixed** | `fix-1/finding-7.md` explicitly preserves and qualifies the historical red controls. The old JSON still reports recorder rc=1 for M28-a/M29-b; it is not silently rewritten. Replacement `.cmd`/`.err` evidence records byte-equal restoration and green recorder reruns for **both** rows (M28-a: 6 tests, OK; M29-b: 6 tests, OK), plus M28-a's process rerun. The two test weaknesses identified by the developer are real on inspection: absolute-path substring argv selection, and assuming ignored signals receive handlers. Explicit harness argv and a non-ignored expected set fix the demonstrated scenarios. I independently ran the corrected recorder tests; one additional ignored-signal edge remains as minor finding 8 below. The new reproduction establishes those failure mechanisms, not unique forensic attribution of the original truncated three-failure tails. |

## New findings

### 8. Minor — signal verifier still crashes when every forwarded signal is already ignored

**Component:** recorder lifecycle test portability. **Location:** `tests/test_pf_recorder.py:1575-1584`, particularly `:1583`.

The revised expected set correctly excludes inherited ignored signals, but it can be empty. The subsequent unconditional `expected[-1]` raises `IndexError`. The recorder correctly launches without installing any forwarding handlers in that environment; this is a verifier defect, not an authorization or lifecycle product regression. It does not invalidate the measured ordinary suite gate.

**Evidence:** `$TMPDIR/edges.py` imports the fixture, sets each `seat_recorder._SIGNALS` member to `signal.SIG_IGN` in its own bounded subprocess, then runs `PFRecorderWiredTest('test_p3_owned_stdin_and_prompt')`:

```sh
perl -e 'alarm shift; exec @ARGV' 90 \
  env HOME="$TMPDIR/suite-home" CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg" \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/edges.py" \
  > "$TMPDIR/edges.stdout" 2> "$TMPDIR/edges.stderr" < /dev/null
```

Exit **1**; decisive stderr:

```text
ERROR: test_p3_owned_stdin_and_prompt ... (case='signal handlers are installed before the start line and restored after')
  File ".../tests/test_pf_recorder.py", line 1583
    self.assertLess(order.index(("install", expected[-1])),
IndexError: list index out of range
Ran 1 test in 2.390s
FAILED (errors=1)
```

**Fix needed:** retain the exact install/restore-list assertions, but perform the install-before-start ordering assertion only when `expected` is nonempty (or quantify over its members). Add an all-ignored control. Non-blocking: an uncommon test-launch environment fails visibly; it does not produce a false product pass.

## Requested judgments

### (a) Developer mistakes item 4: empty config-dir normalization

**Changing this expectation rather than the product was correct.** R2 explicitly says an empty config-dir override clears the variable. R5 is even more specific: normalize an empty value by removing it **before both check and spawn**, while HOME/account resolution failures refuse. It does not promise an unchanged returned environment on refusal. The implementation copies the supplied dictionary, clears only the empty config-dir key, then refuses invalid HOME without choosing an account. The revised expectation checks precisely that; it does not weaken the no-reader/no-spawn guarantee. The fifteen helper and nine wired invalid-HOME combinations execute and pass. Conversely, changing the original “unset config-dir needs no HOME” assertion was required by R5 and the accepted PM disposition.

### (b) Unchanged 835-method count and masking

**The unchanged count is legitimate; I found no masked new acceptance case.** My AST comparison of the changed test files finds identical `test_*` method inventories at `6022dd8` and HEAD. New cases are inside discovered existing methods. I also instrumented `addSubTest` in a passing focused control (`$TMPDIR/coverage.py`), rather than inferring execution from the count:

- 12 long-precision helper comparisons, two wired over-ceiling refusals, and a wired equality success;
- 24 nested invalid-HOME cases (15 helper + 9 wired);
- six invalid-HEAD cases and the independent bad-harness/bad-HEAD case;
- three basis-compatibility branches, ledger-error suppression, and resolved-basis positive control;
- actual brief disappearance and escaped/ordered read-error cases.

All recorded passing assertion events. The separate CLI/process/actor run reaches and passes both the positive/negative reader-marker subtest and the inherited-foreign-config subtest. The marker is removed before each CLI invocation and written inside the reader, so it is now meaningful invocation evidence. Basis rows are reset per matrix case, and the brief is restored in `finally`, preventing the earlier fixture contamination. Assertions inspect the relevant branch's state/diagnostic, not merely any refusal. The independent mutation failures below show the principal new assertions can fail. Finding 8 is a visible edge-case error, not a silently skipped or cannot-fail new case.

### (c) Mutation evidence for findings 1–3

The six supplied F1-a/b, F2-a/b and F3-a/b records consistently contain mutant rc=1, failing assertion output, byte-equal restoration, rerun rc=0 and `OK`. I checked the command records against the actual mutant/rerun logs (`$TMPDIR/audit.stdout`). Their edits target the specified acceptance properties: lossless arithmetic/inclusive equality; failed-basis/ledger-error suppression; HOME ordering/absolute-directory validation.

I additionally replayed the three original defect mechanisms **in memory**, without writing a tracked source file, using `$TMPDIR/recheck.py`:

| Mutation | Focused verifier | Mutant result | Restored result |
| --- | --- | --- | --- |
| F1: replace rational pct sum with Decimal addition | `test_p2_freshness_and_fit_boundaries` | 4 failures, 0 errors | 1 test, OK |
| F2: remove `basis_reasons` from suppression | `test_pf_refusal_is_durable_no_spawn` | 4 failures, 0 errors | 1 test, OK |
| F3: choose account a before resolving HOME | `test_p2_contract_parser` | 12 failures, 0 errors | 1 test, OK |

Each restored the **original function object** in `finally`, asserted function identity, and compared source bytes before/after: **True** in every case. Source SHA-256: preflight `eccd93cd672e9e41b0524690e5343f2c3b3bc9608d6bb5f3ff1517f886945059`; recorder `2e7796f2a85f2c138add646da32f8a70a05791fe6e9d2aed04c4ba4d7aa6b514`. The audit also byte-compares every tracked file to `git show HEAD:<path>`: **all_tracked_files_byte_equal_HEAD=True**. No source restoration is outstanding.

## Measured verification

All commands were bounded, used `/dev/null` input, and wrote scratch/output only below the brief's unchanged TMPDIR. For probes/controls, `P script` means:

```sh
perl -e 'alarm shift; exec @ARGV' 240 \
  env HOME="$TMPDIR/suite-home" CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg" \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/<script>" < /dev/null
```

- **Whole suite, once:** fresh empty HOME and existing empty config-dir below TMPDIR; `CLAUDE_CONFIG_DIR` was **set, not unset**:

  ```sh
  perl -e 'alarm shift; exec @ARGV' 600 \
    env HOME="$TMPDIR/suite-home" CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg" \
    /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests \
    > "$TMPDIR/suite.stdout" 2> "$TMPDIR/suite.stderr" < /dev/null
  ```

  **Exit 0; `Ran 835 tests in 224.033s`, `OK`.** ResourceWarnings present; no failures or skips reported.
- `P recheck.py`: **exit 0**; independent wired probes, four focused controls, three killed mutations and three green restored controls. Outputs: `$TMPDIR/recheck.stdout`, `.stderr`, and per-control/mutation `.log` files.
- `P coverage.py`: **exit 0**, four focused methods green; detailed assertion events in `$TMPDIR/coverage-subtests.txt`.
- `P extra.py`: **exit 0**, **19 tests in 27.003s, OK** across CLI/process/actor modules; output in `$TMPDIR/extra.stdout`/`.stderr`.
- `P audit.py`: **exit 0**; inventories/evidence/source equality in `$TMPDIR/audit.stdout`.
- Bounded isolated traceability command: **exit 0**, `OK: 10 requirements, 20 criteria, 9 tasks`.
- `git diff --check 6022dd8..b3303cf`: **exit 0**. Final pre-report status contains only supplied untracked `BRIEF.md` and `devrun-facts/`; no tracked modifications.

All seven accepted round 2 findings are closed. No blocking or major defect remains in Fix 1; finding 8 is a non-blocking test-portability recommendation.

OK
