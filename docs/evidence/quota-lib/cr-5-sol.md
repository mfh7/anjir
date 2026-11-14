# quota-lib — code review round 5

Reviewed HEAD `0f325fe`, whole delta `54bd7e8..0f325fe`, against the final spec, plan revision 3, `cr-2-pm-answers.md` and `cr-3-pm-answers.md`. Independently read the executor report, previous review, handback, gate record, changed code/tests and mutation artifacts. No production code, tests or existing reports were modified.

**Boundary:** ordinary provider/configuration/acquisition/parse failures; all machine lanes and both Claude accounts; I1 measurement provenance, I2 acquisition/judging clocks, free fallback wiring and required mutation evidence. Human mode is checked only against the eleven frozen tests and spec §6 headings/error line. Finding 8 remains out of scope. Process §§2.1, 2.2, 2.6 and 2.15 apply.

## Findings 14–16

| Finding | Disposition | Evidence |
|---|---|---|
| **14 — rollout validation selection and error provenance** | **Fixed.** | `scripts/quota_lib.py:785–803,1037–1038` now distinguishes primary presence from truthiness and preserves the API failure when fallback produces only a generic no-rollout failure. Rebuilt actual default-fetcher/JSONL reproductions: empty and null primary, alone and after a valid record, each yield one unknown/dashes/parse row; an older valid file remains eligible. Invalid API measurement plus empty rollout directory yields parse, not error. |
| **15 — survivor dispositions and mutmut selection** | **Not fully fixed; major remains open.** | The previously non-equivalent described edits are now killed or structurally justified, including the repaired default-duration expression. However, no post-fix mutmut run/current durable status reconciliation was delivered, and the report explicitly defers it until the next gate. The claimed corrected selection is not evidenced by a run. Details below. |
| **16 — canonical rollout duration defaults** | **Fixed.** | `scripts/quota_lib.py:1050` restores `get("window_minutes") or minutes`. Both primary and secondary retain `5h`/`1wk` for absent, null and zero optional duration. Verified through real default fetchers and synthetic JSONL, not a replacement rollout fetcher. Human/TUI parsers remain unchanged. |

Evidence command for 14/16 and invariant/wrapper reproductions:

```sh
E perl -e 'alarm shift; exec @ARGV' 120 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/probes.py" \
  < /dev/null > "$TMPDIR/probes.stdout" 2> "$TMPDIR/probes.stderr"
```

`E` is defined under execution below. Exit **0**, empty stderr. Decisive results:

```text
BAD_PRIMARY {} valid_prefix False ... state=unknown reason=parse
BAD_PRIMARY {} valid_prefix True  ... state=unknown reason=parse
BAD_PRIMARY None valid_prefix False ... state=unknown reason=parse
BAD_PRIMARY None valid_prefix True  ... state=unknown reason=parse
OLDER_ELIGIBLE {}   ... used_pct=5.0 ... source=rollout state=stale
OLDER_ELIGIBLE None ... used_pct=5.0 ... source=rollout state=stale
API_PARSE_EMPTY_ROLLOUT ... state=unknown reason=parse
CANONICAL None ... window=5h ... window=1wk ...
CANONICAL 0    ... window=5h ... window=1wk ...
ALL_PROBES_OK
```

The executor's red-watch claim was also reproduced: current five regression methods against `54bd7e8` production code, in a TMPDIR scratch tree, give **5 tests, 8 failures**. Current production passes them. `claims.py`, `claims.stdout`, `red-watch.stdout` and `red-watch.stderr` retain the evidence.

## Finding 15 — remaining major: the required current mutation gate is still deferred

**Component:** acceptance-property verification / mutation evidence.

**Locations:** `docs/evidence/quota-lib/fix-4-executor.md:46–59`; `docs/evidence/quota-lib/mutation/REPORT.md:7–17`; `fix-3-survivor-dispositions.md:100,161`; `mutmut-fix-3-results-all.txt:844,1853`.

The decided answers require a mutmut rerun after the fix using the six quota test files, durable current raw statuses and individual survivor reconciliation. Process §2.15 likewise places the rerun before the next review. The executor instead says the full rerun is “left for the next gate” (`fix-4-executor.md:58–59`). A privately edited setup.cfg is not evidence of the selection actually executed, and two files are not the six-file gate prescribed by the decided answers.

The delivered raw evidence is unchanged throughout this delta:

```sh
git diff 54bd7e8..0f325fe -- docs/evidence/quota-lib/mutation
# no output
```

Independent parsing establishes:

```text
mutmut-fix-3-results-all.txt:
  1911 = 1345 killed + 156 survived + 2 suspicious + 408 no tests
mutmut-results-after.txt:
  1820 = 1322 killed + 89 survived + 1 suspicious + 408 no tests
RAW_NON_KILLED_MATCH 566
ALL_DISPOSITION_IDS_MATCH 158
  carry=81, uncovered=55, prior=22
```

Thus `mutmut-results-after.txt`, cited as “durable two-file results” for `codex_usage_data` 28, is the older 1820-mutant run described by REPORT, not a new/current gate. The newer 1911-mutant file still labels that ID **suspicious** and rollout 102 **survived**. The disposition table still calls rollout 102 blocking/uncovered and gives codex_usage_data 28 the unsupported REPORT §3 equivalence cross-reference. No new durable diff file for either ID appears in the submitted delta. A stated `mutmut show` in a different worktree is not the submitted durable artifact.

**This is not a claim that those two mutations remain behaviorally uncovered.** Given the executor's newly stated edits, I independently applied each in scratch: rollout 102 (`parse_error = e` → `None`) is killed, and codex_usage_data 28 (`== 401` → `!= 401`) is killed. Kenari 29 is also killed. The missing gate/current evidence, not these reproduced kills, keeps 15 open.

**Selection probe:** the narrow M6 that accepts only boolean Claude utilization, preserving all other validation, still **survives `test_quota_lib` alone: 207 tests, OK**. The six-file selection kills it with **2 failures**. The tests that expose this property are outside the old single-file engine selection. The report's claim about a corrected two-file configuration cannot establish that the engine ran those tests or the required six-file selection. I did not install or run mutmut here; the independent manual audit does not replace the author’s required engine rerun.

**Fix needed:** perform the required fresh post-fix mutmut gate with the decided six-file coverage and necessary copied scripts; commit the actual configuration/selection, run output, current all/non-killed statuses, and individual dispositions/diffs for every new/changed non-killed ID. Reconcile the old tables and cross-references with that result; label historical runs as historical, not current two-file results. Ensure the executed selection kills the narrow M6. No additional production fix is requested on the evidence measured in this round.

## Independent survivor and M3–M7 audit

All applications were confined to a scratch copy under TMPDIR. Each case has `applied.diff`, stdout and stderr under `$TMPDIR/mutations/<case>/`. The original review tree was never mutated. Every scratch application was restored byte-equal; source SHA-256:

```text
ed1f358abf9c14e89561a04293b0b0daa95414deae55b955e1412861b06f662a
```

Command:

```sh
E perl -e 'alarm shift; exec @ARGV' 900 \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/mutations.py" \
  < /dev/null > "$TMPDIR/mutations.stdout" 2> "$TMPDIR/mutations.stderr"
```

Exit **0**, empty stderr. Audit accounts for all **158** survivor/suspicious IDs in the latest submitted status file:

| Group | Independently measured disposition |
|---|---|
| **81 carry-over IDs** | Accepted under the plan boundary. Recompared all ten named functions against `3473f28:scripts/quota`: epoch, iso, win, finite, titled, codex_rows, parse_codex, mtime, codex_tokens and fetch_codex_rollout are byte-identical. |
| **21 published survivor diffs** | Each reapplied onto current functions; all survive the current two-file selection (**275 tests** each). Retain 19 domain/structural equivalences and the two established UTC/local boundary dispositions. Renderer source-string variants remain equivalent, not killed. |
| **55 originally uncovered IDs plus suspicious codex_usage_data 28** | Individually reconstructed the supplied descriptions: **44 killed**, **12 survive** under the current two-file selection. All 12 have structural/domain justifications below. This includes the previously omitted rollout 102 description now supplied by the executor. Reconstructed descriptions are not represented as newly exported engine diffs. |

The 12 defensible survivors are required_measurement **1,2** (default diagnostic name unused by machine callers), rollout **15** (falsy sentinel), **39–41** (message swallowed by the same fallback handler), **50** (primary is necessarily present in a selected record; absent secondary is the final iteration), **58** (adding default None to `get` is rescued by `or minutes`), **83** (`checked_epoch(None)` remains None), and **99–101** (a selected record necessarily has primary, which either appends a row or raises). I rechecked these against the presence-based selector. The explanation that selection is “stricter” is imprecise—it now admits empty/null primary for validation—but the unreachable-out argument remains valid.

Specifically, the old behavior-changing rollout edits are resolved:

| Rollout ID/edit | Current two-file result |
|---|---|
| **32**, corrupt-line continue → break | Killed, 1 error |
| **33**, candidate and → or, rebased onto presence predicate | Killed, 1 failure |
| **45**, primary default 300 → 301 | Killed, 2 failures |
| **46/47**, secondary key changed | Each killed, 5 failures |
| **48**, secondary default 10080 → 10081 | Killed, 5 failures |
| **58**, `get(..., None)` with retained `or minutes` | Survives; now equivalent |
| **60**, bypass duration fallback on the changed expression | Killed, 7 failures |

IDs 58/60 refer to the former `get(key, minutes)` expression, which no longer exists; these applications are explicitly rebased semantic probes, not claims that the engine retained those IDs after this production change. This is another reason to obtain the real current engine result.

The 408 submitted no-tests entries remain historical evidence, not a claim that this round established their coverage. No fresh engine status is inferred for them.

### Required manual mutations

Selection: `test_quota_lib test_capacity_machine test_capacity test_quota test_atria_usage test_capacity_human`.

| Case | Measured result |
|---|---|
| Unmutated baseline | **322 tests, OK** |
| **M3**, helper returns zero for None | **Killed: 25 failures** |
| **M4**, Claude judged against account read_at | **Killed: 1 failure** |
| **M5**, judging clock captured before fetching selected lanes | **Killed: 7 failures** |
| **M6**, boolean Claude utilization accepted, other validation unchanged | **Killed: 2 failures** |
| **M7**, missing rollout used_percent defaults to zero | **Killed: 5 failures** |
| Same narrow **M6**, `test_quota_lib` alone | **Survives: 207 tests, OK** |

## I1, I2 and rebuilt round-4 reproductions

`probes.py` rebuilt the previous cases from requirements, without accessing previous scratch files:

- **I1:** **36** Claude account/window/value combinations, **18** ChatGPT API combinations, **18** actual JSONL rollout combinations and **32** Kenari/Z.ai invalid-measurement combinations pass. Missing, null, both booleans, text, NaN and ±infinity become parse failures; measured zero remains valid. Either Claude account can fail without losing the healthy account. The changed fallback correctly preserves parse provenance.
- **I2:** all **12 ordered distinct lane pairs**, including reordered selections and Z.ai first, use real `default_fetchers()` with raw acquisition seams and a moving clock. Every earlier reset-110 row is expired after the last fetch at 120, with read_at still 100. Claude A/B separately gives A expired/read_at 100 and B ok/read_at 120. Inspection confirms the single phase-2 judging-clock capture remains after all selected fetches.
- **Real `sh scripts/capacity.sh --machine`:** Kenari empty object, each required field missing/null/boolean/text/non-finite, and 0/0 produce unknown/dashes/parse, exit 3, empty stderr. Measured 0/10 produces used_pct=0.0/ok, exit 0. These are shell-wrapper executions, not direct main calls.
- Real wrapper with empty/error Kenari and Z.ai payloads, and Z.ai reset `10**18`, gives parse/exit 3, empty stderr.
- Real human wrapper with null Codex secondary reset followed by healthy Z.ai retains both headings and the healthy Z.ai row, exit 0, empty stderr.
- Real stdlib header validation of a synthetic multiline value, proxies disabled and HTTPS-connect tripwire installed, yields ValueError → parse before connecting. Invalid reason strings remain allowlisted and HTTP 429 safely quoted; synthetic secret text does not escape.
- `TZ=Pacific/Kiritimati`, epoch `253402300799`: checked UTC epoch succeeds while local conversion raises year-10000 ValueError, substantiating the two boundary dispositions.

No new production defects were found in the reviewed delta. **No new finding numbered 17 or above is raised**; the unresolved issue is the existing major 15.

## Human boundary and other executor claims

`git diff --quiet 54bd7e8 -- scripts/quota tests/test_capacity.py` returned **0**. The eleven frozen tests pass in the measured system-Python and six-file selections. No delta changes the human headings or error-line implementation; the human wrapper reproduction above also preserves them. Finding 8 was not reopened.

The executor's **310 core tests OK**, **self-test ok**, and **8 red-watch failures** are independently confirmed. Its survivor-kill claims are supported for the described edits, subject to the changed-expression qualification above. Its current mutmut selection/status claims are **not** established by the supplied artifacts.

## Contained execution and measured suite results

All commands ran offline. Scratch files/logs are under the brief's unchanged TMPDIR. `E` denotes:

```sh
env -i HOME="$TMPDIR/empty-home" TMPDIR="$TMPDIR" \
  PATH="$TMPDIR/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
  PYTHONPATH="$TMPDIR/offline:.:tests" PYTHONDONTWRITEBYTECODE=1
```

HOME is an empty directory under TMPDIR. A synthetic `security` executable exits 127 to prevent Keychain access. `sitecustomize.py` blocks external socket connections and Unix socket binds/connects outside TMPDIR; loopback fixture servers remain allowed. System-Python gate omits `/opt/homebrew/bin` from PATH. Test/probe/mutation commands have wall-clock bounds and stdin `/dev/null`. No installation, provider call, live-session access or git write was performed.

The whole suite ran **once**, with stdout/stderr separated:

```sh
E perl -e 'alarm shift; exec @ARGV' 900 \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests \
  < /dev/null > "$TMPDIR/suite.stdout" 2> "$TMPDIR/suite.stderr"
```

| Gate | Measured result | Logs below TMPDIR |
|---|---|---|
| Whole suite, venv Python | **exit 1; 1118 tests; 140.297s; 1 error; 14 skipped; no assertion failures** | `suite.stdout`, `suite.stderr`, `suite.exit` |
| `/usr/bin/python3 -B -m unittest test_quota_lib test_capacity_machine test_capacity test_capacity_human` | **exit 0; 310 tests; 6.604s; OK** | `core.stdout`, `core.stderr`, `core.exit` |
| Six-file manual baseline, venv Python | **exit 0; 322 tests; 4.563s; OK** | `mutations/BASELINE/stdout`, `mutations/BASELINE/stderr` |
| `scripts/quota --self-test`, venv Python | **exit 0; ok** | `claims.stdout` |

The one whole-suite error is `test_pi_adapter.TestPiAdapter.test_p01_log_path_and_facts`: the review guard refuses a Unix-socket connection outside TMPDIR, surfaced as `PiUnknownLiveness`. This is the known containment-environment limitation, not attributed to quota-lib. I do not claim a green whole suite or an unrestricted Mac/VPS gate. The eight added tests explain the increase from round 4's 1110/302 counts.

Before this report was written, `git diff --quiet` returned **0**; tracked production/tests/documents remained untouched.

blocking: major finding 15 remains open — the required post-fix mutmut gate with the decided selection and durable current survivor reconciliation was deferred, not delivered. Findings 14 and 16 are fixed.
