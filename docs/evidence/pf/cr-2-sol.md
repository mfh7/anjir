# PF code review (gpt-6.1-sol) round 2

Reviewed HEAD `8f020a1`, implementation range `85266fe..8f020a1`, before QA. Developer: `kenari/deepseek-v4-1-flash`; this review is independent of the developer and Terra. No product/test fixes or git writes were made.

## Boundary and authorities

The component is the recorder-owned PF launch authorization, its ledger/report consumers, tests, and matching process migration. The failure model is **honest launch mistakes**, not a hostile-user sandbox. Sources: process §§2.1, 2.2, 2.6, 2.15; intent revision 8; spec revision 2.2; plan revision 1; PF/capacity decisions (later rows govern); `pr-1-kimi.md`, `pr-1-pm-answers.md`, `cr-1-kimi.md`, `cr-1-pm-answers.md`, and `dr-1-option-b.md`. I checked the imported Task 1 primitives as well as later wiring, rather than assuming the dry-run import was correct.

Accepted boundaries are not findings: P4 remains inactive before verified PX8 integration; separate served databases have separate history; indefinitely open rows are exempt; literal brief lint is not semantic review; Pi/Codex path delivery is a check-time guarantee; realistic estimates and comparison quality remain PM judgment. AC15/AC16 remain future integration gates. I ran no real capacity reader, paid harness, network command, or live-session inspection.

## Changed implementation/process files checked

These are **all 15 changed Python files** in the requested implementation/test range, plus both Task 7 process/template files. No `scripts/` or `anjir.py` implementation change exists in that range.

| File | What I checked |
| --- | --- |
| `anjirlib/cli/main.py` | Raw occurrence-preserving PF flags, delimiter/abbreviation behavior, old option precedence, named-check dispatch and exit codes. |
| `anjirlib/core/db.py` | Fresh/additive schema, migration rollback, PF-complete no-write-lock fast path, legacy readers, singleton cutoff initialization and capability-removal failure. |
| `anjirlib/core/preflight.py` | P1 directory/Git environment and literal policy; capacity framing, windows, selected account, freshness and arithmetic; stored-root/HEAD binding; closed argv grammar; Pi continuation; named containment result adapter. Findings 1 and 3. |
| `anjirlib/core/seat_recorder.py` | Base/guard/PF order, dependent states, final identity rechecks, persistence-before-spawn, owned stdin, scrub/overrides, signal/error lifecycle and final guard transaction. Findings 2, 5, 6. |
| `anjirlib/core/seat_runs.py` | Refusal row shape, exact Decimal JSON serialization, executed-only guards/basis/open/stale queries, separate metrics, legacy-kind fallback, named target/history/mark operations. |
| `tests/pf_helpers.py` | Isolated fixture Git operations, direct-name fake harness, product-relative fake capacity reader, captured stdin/argv/environment; absence of the purported capacity marker writer (finding 2). |
| `tests/test_handover.py` | Only changed assertion: derives roster-path prefix from served DB rather than a Mac-specific `/private` prefix. |
| `tests/test_pf_cli.py` | Input grammar/order/refusal matrices and no-row base failures; no-capacity marker assertions are not effective invocation evidence (finding 2). |
| `tests/test_pf_containment.py` | Inactive/active named result, identity/target exclusions, replacement of pass by error, persistence errors, CLI rejection of manual flags. |
| `tests/test_pf_ledger.py` | Literal legacy fixtures, versions 0/1/2, migration types/rollback/locking, refusal exclusion, basis scope/order, activation/history, served A/B default-HOME isolation. |
| `tests/test_pf_recorder.py` | Adapter argv/root matrices and wired refusal/input/stdio/recheck/guard tests; missing HEAD/read-error cases uncovered by independent probes. The large adapter matrices are not all repeated through the recorder: wired strengthening is a smaller set of examples. |
| `tests/test_preflight.py` | P1 directory/literal matrices and P2 parser/time/fit matrices. Exact-fit tests omit precision beyond the Decimal context; the test at line 536 explicitly pins the invalid-HOME behavior in finding 3. |
| `tests/test_seat_actor.py` | PF migration of actor/address/ref/guard fixtures, legacy schema and environment construction. Finding 4. |
| `tests/test_seat_runs.py` | Exact PF column assertion, old-schema construction and preservation of execution-only report semantics. |
| `tests/test_seat_runs_process.py` | Migrated direct-name launch fixtures, spawn errors, owned stdin, environment scrub, signals and concurrent guard transactions. Finding 4. |
| `docs/process.md` | Task 7 diff against R10/AC17: external roots, owned input, required flags, account selection, manual-before-PX8 boundary, permanent cutoff, no manual pass, preserved hash guards/unrelated rules. |
| `docs/templates/seat-brief.md` | Exact permitted temporary-files line, self-contained guidance, recorder-owned input and separate reviewed-artifact hash requirement. |

Authority/evidence changes were used as review inputs, not treated as executable acceptance: `docs/intent/pf.md`, `docs/specs/2026-10-18-anjir-pf-design.md`, `docs/plans/2026-10-18-anjir-pf.md`, `docs/decisions.md`; the earlier plan/code-review reports and PM answers above; `docs/evidence/pf/dev-1-deepseek.md` through `dev-7-deepseek.md`; and the Task 1–6 `dev-N-mutmut/DISPOSITIONS.md` records. I compared claimed properties to code/tests and inspected machine-readable mutation summaries, rather than accepting their headline kill counts as proof. Historical design/BA/spike reports and roadmap changes are context, not independently replayed historical experiments.

## Evidence convention

`$TMPDIR` below is the exact external directory named in `BRIEF.md`; it was not changed. The reproducible probe sources are `$TMPDIR/probe.py`, `$TMPDIR/wired_probe.py`, and `$TMPDIR/audit.py`. All use fixture data/fake harnesses only. Test/probe commands used an empty isolated HOME (created as `$TMPDIR/suite-home`) and unset `CLAUDE_CONFIG_DIR` unless explicitly testing a synthetic inherited value. Commands had a wall-clock alarm and `/dev/null` input. For brevity:

```sh
# P <script> denotes this complete command:
perl -e 'alarm shift; exec @ARGV' 60 \
  env -u CLAUDE_CONFIG_DIR HOME="$TMPDIR/suite-home" \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/<script>" < /dev/null
```

## Findings

### 1. Major — P2 exact-fit decision can authorize an over-ceiling launch

**Component:** capacity fit. **Location:** `anjirlib/core/preflight.py:429-436`.

The Claude/OpenAI branch adds Decimals under the default 28-digit arithmetic context. Parsing a Decimal is exact, but this addition is not. The contract places no comparable precision bound on capacity `used_pct` and explicitly requires exact comparison without rounding toward acceptance (R5).

**Evidence:** `P probe.py` supplies valid, fresh, API-sourced required windows with `used_pct=95.0000000000000000000000000001` and `0pct` estimate:

```text
over-ceiling claude pass exact_above= True
over-ceiling codex pass exact_above= True
```

`P wired_probe.py` drives the actual recorder with that Claude reading:

```text
over-ceiling-launch 0 kind= executed spawned= True P2= pass
```

Thus this is not just a display/metadata issue: the fake seat actually starts above the specified ceiling. The existing short-decimal boundary tests and rational Z.ai tests do not detect it.

**Fix needed:** perform this comparison with exact rationals/cross multiplication (or another demonstrably lossless arithmetic method for the accepted grammar), not ambient Decimal addition. Add long-precision above/equal/below boundary cases for both Claude and OpenAI and a wired no-spawn refusal case.

### 2. Major — Failed basis lookup still invokes the capacity reader

**Component:** P2 dependency sequencing. **Location:** `anjirlib/core/seat_recorder.py:159-184`, particularly `:178-180`; verification gap in `tests/test_pf_cli.py:36,53` and `tests/pf_helpers.py:85-109`.

`basis_reasons` does not participate in the condition that suppresses capacity. A missing/incompatible named basis, conflicting sentinel, or failed ledger read therefore still runs the potentially network-backed, 60-second reader. R2 and plan Task 6 expressly prohibit this when basis cannot resolve. The eventual launch is refused, but the required dependency boundary is broken and a correctable basis error can unnecessarily access quota services and incur reader latency.

**Evidence:** `P probe.py` independently injects a basis rejection and a basis-ledger exception, spying on the reader:

```text
basis [{'code': 'basis', 'message': 'P2: invalid basis'}] state= fail reader_calls= 1 metadata_present= True
basis ledger failure state= fail reader_calls= 1 metadata_present= True
```

This contradicts developer Task 6 report step 4's explicit suppression claim. The CLI test sets `PF_CAPACITY_MARKER`, but the fixture reader never consumes that variable or creates the marker; its missing-file assertions cannot prove no reader ran. The fixture only emits capacity rows.

**Fix needed:** retain all independent basis/lane/account diagnostics but skip the reader on any unresolved/rejected basis, leaving return code/windows null. Assert reader call count for missing, incompatible, sentinel-conflict and ledger-error cases. Make any subprocess marker test actually instrument the fake reader and prove that a valid launch creates its marker.

### 3. Major — Unresolvable Claude HOME silently selects account a and can launch

**Component:** child-account binding. **Location:** `anjirlib/core/preflight.py:268-280`; contrary test at `tests/test_preflight.py:536-538`.

The unset/cleared config-dir branch returns account a **before checking HOME**. Missing, empty or relative HOME is therefore accepted. R5 says HOME/account resolution failures refuse rather than selecting another configured account. Account a still requires a resolvable child account context; this is not permission to let harness/reader-specific default-home fallback decide it.

**Evidence:** `P probe.py`:

```text
HOME-resolution {} lane= claude account= a reasons= ()
HOME-resolution {'HOME': ''} lane= claude account= a reasons= ()
HOME-resolution {'HOME': 'relative'} lane= claude account= a reasons= ()
```

`P wired_probe.py`, with empty HOME and unset config-dir, valid remaining inputs and a fake contracted reader:

```text
empty-HOME-launch 0 kind= executed account= a spawned= True
```

The suite explicitly asserts that unset config-dir needs no HOME, so its green result does not establish R5 compliance here. No real home fallback or credentials were accessed in this probe.

**Fix needed:** validate/resolve the final Claude child HOME before either account branch; fail closed on unavailable/invalid resolution and do not invoke capacity or spawn. Correct the contrary test and cover unset, cleared and explicitly default config-dir with invalid HOME.

### 4. Minor — Legacy launch fixtures retain caller CLAUDE_CONFIG_DIR

**Component:** test-environment isolation. **Location:** `tests/test_seat_runs_process.py:92-103`; `tests/test_seat_actor.py:181-190`.

Both helpers copy `os.environ` wholesale. The process test's missing-Claude-executable case then fails P2 before reaching its intended spawn-error assertion when the caller has a custom profile path. The actor helper has the same inheritance, although its usual non-Claude model does not exercise that account selection.

**Evidence:** bounded focused command:

```sh
perl -e 'alarm shift; exec @ARGV' 180 \
  env HOME="$TMPDIR/suite-home" \
  CLAUDE_CONFIG_DIR="$TMPDIR/nonexistent-caller-profile" \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover \
    -s tests -t tests -p test_seat_runs_process.py \
    > "$TMPDIR/inherited-process.stdout" 2> "$TMPDIR/inherited-process.stderr" < /dev/null
```

Exit 1; decisive output:

```text
FAIL: test_s11_spawn_errors
AssertionError: 2 != 127
anjir: seat-run: pf: P2: unsupported Claude account directory .../nonexistent-caller-profile
Ran 12 tests in 14.622s
FAILED (failures=1)
```

This independently reproduces the supplied Mac first-gate explanation using a synthetic path, without inspecting the caller's actual profile.

**Fix needed:** remove the inherited variable in both fixture environments before intentional per-case overrides. Retain explicit account-binding tests elsewhere. The requested suite's external `env -u` workaround makes that gate green, but is not fixture isolation.

### 5. Minor — Missing/invalid HEAD is recorded as P3 pass

**Component:** dependent-check accounting. **Location:** `anjirlib/core/seat_recorder.py:281-292`.

When the snapshot exists but HEAD is absent/malformed, binding is skipped. Because an input reason already exists, `elif not input_reasons` is false and `dependent` remains false. P3 becomes pass without performing HEAD or stored-root binding. Input failure prevents spawning, but the durable payload falsely claims a completed check, contrary to R2/R3.

**Evidence:** `P wired_probe.py`:

```text
missing-HEAD-launch 2 states= {'input': 'fail', 'P1': 'pass', 'P2': 'pass', 'P3': 'pass', 'P4': 'inactive'} observed_head= None
```

**Fix needed:** mark unavailable P3 prerequisites `not_evaluated` regardless of whether input already failed; retain independently evaluable handoff failures. Assert states for each absent/repeated/malformed HEAD case, not just the top-level refusal.

### 6. Minor — Brief read failure creates a refusal with no diagnostic reason

**Component:** input/read failure recording. **Location:** `anjirlib/core/seat_recorder.py:254-259`, `:594-614`.

The file can pass `isfile`/access validation but fail the actual byte read (ordinary disappearance/permission/I/O race). `evaluate` discards the OSError, leaves input as pass, and creates only dependent `not_evaluated` states. `_authorize` then records a refusal with no failure messages. This fails R3's actionable full-diagnostics/first-refusal-message contract even though it correctly avoids a spawn.

**Evidence:** `P wired_probe.py` injects `PermissionError('brief read denied')` at `read_brief`:

```text
brief-read-error 2 kind= refusal stderr= '' verdict_line= None states= {'input': 'pass', 'P1': 'not_evaluated', 'P2': 'pass', 'P3': 'not_evaluated', 'P4': 'inactive'}
```

**Fix needed:** turn actual snapshot-read failure into an ordered, escaped input refusal naming the brief and useful read-error detail. Preserve dependent states and persist the same diagnostic in stderr/log/verdict line. Add an actual-read failure injection after successful path/access validation.

### 7. Minor — Two recorded mutation restores have failing reruns, despite the all-green claim

**Component:** Task 6 verification evidence. **Location:** `docs/evidence/pf/dev-6-mutmut/manual-mutations-summary.json:1021-1044,1235-1246`; `dev-6-mutmut/DISPOSITIONS.md` procedure/result claim.

**Evidence:** `P audit.py` parses all 45 Task 6 records and checks killed status, restored/hash equality and every stored rerun exit:

```text
task 6 summary_rows= 45 json_documents= 1
task6 killed/restored/hash_equal/green= 43
```

`M28-a`'s restored recorder rerun has `rc: 1`, `Ran 6 tests ... FAILED (failures=3)`; `M29-b`'s restored recorder rerun has the same failing count/exit. Both records do show byte-equal restoration. The later green whole-suite gate is useful independent evidence, but it does not make these recorded focused reruns green or validate the unqualified procedure claim.

**Fix needed:** attach passing post-restore focused evidence for both rows and explain/disposition the original failures, or qualify the report accurately. Do not count an unexplained failing restored control as a completed green mutation cycle.

## Independent judgment of first-pass findings

1. **Confirmed.** Terra's basis/reader finding is independently reproduced in finding 2, including a failed basis-ledger read. The existing check at `seat_recorder.py:178` only tests whether the basis string is present, not whether lookup resolved it. It is not a spawn bypass, but it violates the explicitly required reader suppression.
2. **Confirmed, with scope qualification.** Both named test helpers inherit caller `CLAUDE_CONFIG_DIR`; finding 4 reproduces the process-test failure with a synthetic value. I do not claim that every actor test fails from that inheritance: most use the non-Claude lane. The test defect is distinct from production preserving the final child's deliberate account selection.

## Verification and developer-evidence assessment

- Whole suite run **once**, exactly as requested under bounded execution, with stdout/stderr separate under TMPDIR:

  ```sh
  env -u CLAUDE_CONFIG_DIR HOME="$TMPDIR/suite-home" \
    /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null
  ```

  Files: `$TMPDIR/suite.stdout`, `$TMPDIR/suite.stderr`. **Exit 0: `Ran 835 tests in 220.330s`, `OK`.** ResourceWarnings were present; no failures/skips were reported by this measured Mac run.
- Traceability: bounded isolated Python invocation of `scripts/traceability.py SPEC PLAN` → **exit 0, `OK: 10 requirements, 20 criteria, 9 tasks`**.
- `git diff --check 85266fe..8f020a1 -- anjirlib tests docs/process.md docs/templates/seat-brief.md` → **exit 0**. The unrestricted historical-document range has whitespace warnings; these are not product findings.
- `P audit.py` compares AST test-method inventories in changed test modules to base: **17 added, none removed**. It also byte-compares every tracked changed file to `git show HEAD:<path>`: **`tracked_changed_files_byte_equal_HEAD= True`**. No source mutation was needed: probes patched adapters only in memory. Thus no product restoration is outstanding.
- The supplied Mac/VPS rerun results are consistent with an isolated green suite, and VPS first-run failures visibly include `rg failed (127)`. They do not establish the missing exact-fit/dependency/HOME cases above. I did not execute the supplied gate script (it targets paths outside this review's allowed roots).
- Earlier Task 1 review notes: Decimal serialization is now implemented and tested; inactive reasons are excluded from refusal rendering; literal pre-PF migration and executed-only filters remain intact. SQL/SQLite Row case-equivalence survivor justifications are reasonable for their stated mutations. Manual mutation schedules provide useful targeted evidence but are not exhaustive proofs: findings 1–3 survive the delivered tests, and finding 7 limits the Task 6 all-green claim. No new mutmut installation or historical mutation replay was performed.

blocking: exact quota fit, failed-basis reader suppression, and Claude HOME/account binding have major correctness findings open (1–3).
