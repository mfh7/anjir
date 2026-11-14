# PF QA (gpt-6-astra) round 1

Reviewed detached HEAD `a195381a00d807a5050c7388ba8e43e0f2e81430` (product/Fix 1 through `b3303cf`). QA acceptance boundary: honest launch mistakes, PF specification revision 2.2, intent revision 8, plan revision 1 Task 8, and later-wins PF decisions. This is independent execution evidence, not acceptance of developer summaries. The heading is the requested seat label; I do not have independently verified runtime model identity to assert here.

**Result: AC5 has a reproducible exact-exemption failure.** The full suite and both traceability commands pass. AC15/AC16 remain pending by design and are not the reason for blocking. The previously reported CR3 finding 8 is not repeated.

## Execution convention and evidence

All shell tool calls set `HOME=$PWD/devrun-review/home` and `ANJIR_DB=$PWD/devrun-review/qa.db`; child launch fixtures use their own homes/databases below `devrun-review/manual/`. The inherited external `TMPDIR` is the exact `qa-pf-1-tmp` sibling named by the brief. Commands have Perl alarm bounds (20–1800 seconds), and input-capable commands use `/dev/null`. `PY=/Users/user/.anjir/venv/bin/python`; `-B` and, for execution fixtures, `PYTHONDONTWRITEBYTECODE=1` prevent bytecode writes. The ordinary suite's own temporary fixtures use the supplied external TMPDIR. No installation, network research, real quota-reader launch, paid harness, or live session was used.

Command abbreviations below:

- **S:** `env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests < /dev/null`, bounded at 1800 seconds; stdout `devrun-review/suite.out`, stderr `devrun-review/suite.err`.
- **F:** `env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p 'test_pf*.py' < /dev/null`, bounded at 400 seconds; `devrun-review/focused.{out,err}`. This discovers the CLI, recorder, ledger, and containment modules, **13 tests**.
- **P:** `env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p test_preflight.py < /dev/null`, bounded at 180 seconds; `devrun-review/preflight.{out,err}`, **4 tests**.
- **T:** `"$PY" -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md docs/plans/2026-10-18-anjir-pf.md < /dev/null`, bounded at 30 seconds; `devrun-review/trace-plan.{out,err}`.
- **T-spec:** the same command without the plan argument; `devrun-review/trace-spec.{out,err}`.
- **M:** `"$PY" -B devrun-review/manual.py < /dev/null`, bounded at 180 seconds. Actual CLI argv, stdout, stderr, complete SQLite rows, and spawn observations are in `devrun-review/manual/<case>/result.json` and `devrun-review/manual.out`. Uses the delivered `pf_helpers.product_copy` fake machine-reader mechanism, with a direct fake `pi`; Git metadata was byte-copied from this detached clone, not created with Git commands.

## Acceptance criteria

| Criterion | Status and decisive evidence |
| --- | --- |
| AC1 | **pass** — F/S, `PFCLITest.test_pf_input_validation_order`: ordered missing/repeated/empty/malformed flags, file failures, dependent states, all phases/co-pm, earlier base/guard refusal, no reader on unresolved basis, and override cannot bypass P1. F: `Ran 13 ... OK`. M additionally verifies missing PF inputs produce one refusal, while invalid base slice produces no row. There is no permitted executable legacy launch without PF inputs; the plan preserves only earlier base/guard failure behavior. |
| AC2 | **pass** — F/S, `PFRecorderWiredTest.test_pf_refusal_is_durable_no_spawn`: individual/combined checks, no spawn, exact messages/log/row, override and persistence-failure cases. M independently obtains durable P1/P2/P3/P4 refusals with no fake-harness capture. |
| AC3 | **pass** — F/S, `test_pf_additive_migration_v2`, `test_pf_refusals_do_not_count_as_execution`, recorder refusal/spawn-error coverage, plus S's legacy process tests: migration retains executed defaults/null metadata; refusals excluded from guards/basis/execution/open/stale totals and separately rendered in metrics; authorized spawn failure remains execution. Assertions inspect rows and report bytes rather than only exit codes. |
| AC4 | **pass** — P/S, `test_p1_directory_matrix`: external, missing, inaccessible, symlink/worktree, discovery overrides/errors, no mkdir/setter; P: `Ran 4 ... OK`. M's in-tree TMPDIR independently refuses with P1 `git-tree`, exit 2/no spawn. |
| AC5 | **fail** — P/S's `test_p1_literal_brief_matrix` passes its listed cases, and the whitespace-exemption mutation is killed, but `devrun-review/bare-cr.py` proves the exact sentence followed by a lone CR at EOF is incorrectly exempted: `lint reasons: ()`, real CLI exit 0, executed row `r-e38804b44ab8`, P1 `pass`, child spawned. R4 permits stripping LF/CRLF endings, not a standalone CR. Finding 1. |
| AC6 | **pass** — P/S, `test_p2_contract_parser`: lane/account/window selection, normalized aliases/duplicates, framing and extra-window checks, quoted literal tokens, exits 0/3/2, timeout/missing reader, and invocation contract. Tests distinguish selected-account quality from another account's exit-3 condition. P: 4 tests, OK. |
| AC7 | **pass** — P/S, `test_p2_freshness_and_fit_boundaries`: fixed-clock age/reset/future/state/source boundaries, equality and over-limit cases, exact long-precision percentages and rational Z.ai fit, rp equality, units/numerics and every window. M's `100pct` produces both window-specific fit failures. |
| AC8 | **pass** — F/P/S, `test_p2_model_and_child_account_binding` and account/reader matrix: final child HOME and account a/b/cleared config, unknown/custom paths, all model prefixes, endpoint scrub, forced section, product-relative reader, DEVNULL, and no live credentials. Fix 1 invalid-HOME and inherited-config cases execute in these verifiers. |
| AC9 | **pass** — F/S, `test_p2_basis_and_first_of_kind`: failed and other-phase/slice ended basis accepted; wrong project/model, missing/open/refusal denied; first-of-kind scope and deterministic conflicting ID pinned; read error cannot become empty history. |
| AC10 | **pass** — F/S, `test_p3_stored_bytes_cwd_head_vs_flag_and_root`: byte/symlink/nested/CRLF/slice matrix, distinct X/Y identity and log-root errors, actual cwd HEAD/prefix binding. M wrong HEAD independently produces exit 2, P3 fail, durable row/no spawn. |
| AC11 | **pass** — F/S, `test_p3_harness_argv_matrix`: supported forms and option arity/duplicates, safe-mode BA/Co-PM forms, positional/wrapper/model/provider refusal, external session-dir and bound Pi continuations including aliases/pre-PF null metadata. M accepted fake Pi receives recorder-owned fixed prompt, not caller input. |
| AC12 | **pass** — F/S, `test_p3_owned_stdin_and_prompt`: real fake direct-name children capture owned Claude bytes/EOF and Pi/Codex argv/EOF under pipe, terminal and DEVNULL caller input; logging and signal lifecycle assertions retained. Existing process/actor tests also pass in S. No assertion here claims real harness integration. |
| AC13 | **pass** — F/S, `test_p4_activation_and_history` plus recorder final-history cases: immutable/racing cutoff, capability removal and corrupt metadata fail closed, strict scope/cutoff/kind/ended filtering, older unpassed row, open-row exemption, no liveness probes, final completion visibility. M seeds only a disposable cutoff and obtains `P4: PX8 containment capability unavailable`; no production capability was enabled. |
| AC14 | **pass** — F/S, `test_named_run_check_result_matrix`: named identity/eligibility, computed pass/fail/error, repeat error replacing pass, no manual flags, no mutation for wrong target, later active-row independence, persistence failure. Fixture adapter only; not AC15. |
| AC15 | **pending** — requires PX8 merge and A1–A5/real runner integration evidence on Mac and VPS. Not attempted; capability remains false. |
| AC16 | **pending** — requires user's capacity completion report and separately permitted disposable auth home, actual Mac/VPS reader evidence and real-reader accept/refuse launch pair. M uses fake capacity and does not satisfy this gate. |
| AC17 | **pass** — `git log -15 --oneline` identifies Task 7 `b6d7028`; `git diff b6d7028^ b6d7028 -- docs/process.md docs/templates/seat-brief.md` saved/read as `devrun-review/task7.diff`. Exact sentence matches template line 10. Changes distinguish manual pre-PX8 records from computed active P4, transfer stdin ownership, retain hash guards/other duties and explicitly exclude B/C/context proposals. §2.12 itself is unchanged by that diff. |
| AC18 | **pass** — S exit 0: `Ran 835 tests in 231.839s`, `OK`; T-spec exit 0: `OK: 10 requirements, 20 criteria`; T exit 0 also has 9 tasks. Inspected preflight/recorder boundary: deterministic text/fit adapters, explicit IO, one recorder-owned authorization/persistence before spawn, no enabled PX8 query. This green gate does not override the independent AC5 failure. |
| AC19 | **pass** — F/S, `test_served_ledger_isolation_gap`: actual isolated ANJIR_DB A and fresh-HOME default B resolution, same project, named basis only in A, independent cutoffs, A blocked/B empty history accepted. This is the explicitly accepted history gap, not a finding. |
| AC20 | **pass** — F/S, `test_p3_changed_before_spawn_hook`: initial snapshot, first read/hook/second read order and changes to brief or cwd HEAD cause durable P3 refusal with zero spawn; unchanged control launches. |

## Hands-on steps

- **pass — authority/history check:** read intent/spec/Task 8/process duties; checked PF decision rows 358–375 (later corrections control), BA/design/plan review history, Terra first pass and CR/PM dispositions. Search evidence: `devrun-review/{decisions,review-history,history}.txt`. CR3 closes the prior product findings; Fix 2's test-only ignored-signal issue is separate. Developer summaries were not used as behavioral evidence.
- **pass — full suite once:** S exit 0, 835 tests, OK; stdout/stderr kept separate. ResourceWarnings are present and were inspected; one reveals the outside-root socket described below.
- **pass — traceability with plan:** T exit 0, `OK: 10 requirements, 20 criteria, 9 tasks`.
- **pass — spec-only traceability:** T-spec exit 0, `OK: 10 requirements, 20 criteria`.
- **pass — named PF verifier rerun:** F exit 0, `Ran 13 tests in 24.294s`, `OK`; P exit 0, `Ran 4 tests in 0.554s`, `OK`. Verifier assessment included assertions/subcase inspection (`devrun-review/assertion-map.txt`), not just the aggregate count; the missing bare-CR case demonstrates why green alone is insufficient.
- **pass — supplied Mac/VPS gate evidence:** read copied primary `devrun-facts/*/{meta,rc}.txt`, suite tails and trace output (also condensed in `devrun-review/audit.out`): Mac product `b3303cf`, 835 in 218.633s, OK, S/T/Tspec rc=0; VPS same product, Python 3.12.3, 835 in 267.576s, `OK (skipped=1)`, S/T rc=0. These are supplied host observations, not a claim I executed on VPS; only Mac includes supplied spec-only output.
- **pass — documentation recheck:** Task 7 diff read against R10/AC17; exact anchored `rg` gives template line 10; `git diff --check` exits 0.
- **pass — P1 manual refusal:** M `P1`: inherited TMPDIR changed only in this fixture child environment to its Git root; exit 2, stderr `anjir: seat-run: pf: P1: TMPDIR <fixture-repo> is inside a git tree`; `r-592785219696`, `kind=refusal`, exit_code 2, verdict blocked, P1 fail, P2/P3 pass, P4 inactive, spawned false.
- **pass — P2 manual refusal:** M `P2`: `--estimate 100pct`, both fake codex windows usage zero; exit 2, stderr `anjir: seat-run: pf: P2: estimate 100pct does not fit codex/-/1wk` and corresponding `/5h`; `r-c276a21f6e39`, refusal/2/blocked, only P2 fail, spawned false.
- **pass — P3 manual refusal:** M `P3`: `--head 0000000`; exit 2, stderr `anjir: seat-run: pf: P3: HEAD a195381a00d807a5050c7388ba8e43e0f2e81430 does not match 0000000`; `r-b2442deb97f3`, refusal/2/blocked, only P3 fail, spawned false.
- **pass — P4 manual refusal:** M `P4`: disposable `pf_metadata` contains cutoff 1 but shipped capability is false; exit 2, stderr `anjir: seat-run: pf: P4: PX8 containment capability unavailable`; `r-90607e0a209e`, refusal/2/blocked, only P4 fail, spawned false. This is a real CLI downgrade refusal, not fabricated PX8 enforcement evidence.
- **pass — accepted manual launch:** M `accepted`: `--brief <stored-file> --head a195381... --estimate 0pct --basis first-of-kind -- <fake-pi> -p --model openai/fixture`; exit 0; stderr exactly one PF notice `anjir: seat-run: pf: P4 inactive; manual containment check required` (also the expected non-roster-seat diagnostic). Row `r-2e08d472b433`, executed/0/ok, input/P1/P2/P3 pass, P4 inactive, two selected windows persisted, spawned true. Capture is `devrun-review/manual/accepted/capture/record.json`.
- **pass — no-PF-input/base compatibility probes:** M `missing-inputs` exit 2, four ordered required-flag diagnostics, row `r-2c056f3b39b7` refusal/blocked, P1–P3 not_evaluated; M `base-invalid` exit 2, `anjir: seat-run: invalid slice Bad`, no row/no spawn. No unapproved legacy execution exemption was introduced.
- **pass — other regression coverage:** S executes `tests/test_seat_runs_process.py` and `test_seat_actor.py`, `test_context.py` gate threshold/exit-ten cases, `test_verdicts.py` gate/hook cases, `test_handover.py` offer/accept/backup/retry cases, and `test_cli.py` hook-recognition cases. `devrun-review/regression-map.txt` names the methods. All included in the measured 835 OK, with no local skips reported.
- **pass — sensitivity mutation:** created a disposable product/tests copy at `devrun-review/mutation-product/`; changed only preflight's `if line != EXEMPT_TMPDIR_LINE:` to `if line.strip() != EXEMPT_TMPDIR_LINE:`. Bounded `"$PY" -B -m unittest discover -s devrun-review/mutation-product/tests -p test_preflight.py < /dev/null` exits 1, `FAILED (failures=2)`, specifically leading/trailing-space exemptions. Full output `devrun-review/mutant.err`. An EXIT/HUP/INT/TERM trap restored saved bytes with `cp`, then `cmp` returned 0. Same command after restoration exits 0, 4 tests, OK (`restored.err`). No tracked product mutation was made.
- **fail — independent exact-line edge:** `"$PY" -B devrun-review/bare-cr.py < /dev/null` (60-second bound) demonstrates unexpected accepted launch on exact sentence + standalone CR, with complete argv/row/capture in `bare-cr.out` and `manual/bare-cr/result.json`. Probe process itself exits 0 because it records the observation; the product's exit 0/no P1 diagnostic is the failure, not a failed setup.
- **pass — final source integrity:** `"$PY" -B devrun-review/audit.py < /dev/null` compares every tracked file byte-for-byte against `git show HEAD:<path>`: `tracked byte changes: []`, exit 0. Final pre-report `git status --short` lists only supplied BRIEF.md/devrun-facts and new devrun-review. All intentional new writes are scratch or this report.
- **pending — external integration:** neither AC15 nor AC16/real-reader launch pair was attempted, for the prerequisites above.
- **fail — suite containment observation:** mandated S created an AF_UNIX socket outside the permitted roots; see finding 2. No external filesystem scan/cleanup was attempted because this brief forbids reading/writing those locations.

## Findings

### 1. Blocking — exact P1 exemption also accepts a standalone CR at EOF (AC5 / R4)

**Component/location:** `anjirlib/core/preflight.py:157-160`; missing boundary case in `tests/test_preflight.py:308-397`.

The linter splits on LF, then unconditionally removes a terminal CR from every resulting segment, including the last segment when no LF exists. Thus bytes:

```python
b'Temporary files go under the TMPDIR of your environment.\r'
```

are normalized to the exemption. R4 permits LF or CRLF line-ending removal and otherwise requires an entire exact line with no whitespace trimming. A CR at EOF with no following LF is not CRLF. The existing test even treats a lone CR as not a physical line break, but does not test it immediately after the exemption at EOF.

**Measured consequence:** `lint_brief` returns `()`. The real CLI, with fake capacity and fake direct Pi, persists `r-e38804b44ab8` as executed, records P1 pass, spawns the child and returns 0. Expected: P1 `brief-token`, `P1: brief line 1 contains forbidden token TMPDIR`, durable refusal, exit 2, zero spawn. The no-ending/LF/CRLF positive controls and trailing-space negative control are printed beside the failure in `devrun-review/bare-cr.out`.

**Fix:** remove CR only when it is actually paired with a consumed LF; preserve a final standalone CR as content. Add this case to the literal matrix and a recorder no-spawn regression, retaining exact/no-newline/LF/CRLF passing controls. This is a narrow literal-policy defect, not a claim of a security sandbox escape. The approved acceptance criterion is nevertheless unmet.

### 2. Minor — pre-existing full-suite socket fixture writes outside this QA's roots

**Component/location:** `tests/test_adapters.py:72-75,88`.

`test_claude_deliver_over_socket` hardcodes `/tmp` to obtain a short AF_UNIX path. The required full-suite run emitted a ResourceWarning with `laddr=/tmp/anjir-test-31540.sock` (`devrun-review/suite.err:1`), establishing that the bind succeeded outside both permitted roots. The test subsequently calls `os.unlink(path)`; I did not access that path to independently inspect its final state. This is a test-isolation issue already present in supplied Mac/VPS gate logs, not a PF authorization regression or a substitute for pending PX8 containment.

**Fix:** supply a separately authorized short socket scratch location, or revise the fixture to support a genuinely contained short path without silently falling back outside the run roots. The long supplied TMPDIR cannot simply be concatenated into a Unix socket pathname on macOS. PM disposition is needed for a compliant future suite launch; I made no test change or external cleanup.

## Outside-root write accounting and limits

Observed write outside this copy/TMPDIR during this run: **`/tmp/anjir-test-31540.sock`**, created by the mandated suite's `tests/test_adapters.py` fixture and unlinked by its cleanup path. Owner: this QA's full-suite process (PID in the warning), not a foreign seat. Check: `rg -n '/tmp/anjir|/private/tmp/[^c]' devrun-review/suite.err`, then direct source read of the cited fixture; saved `devrun-review/outside-observed.txt`. I cannot honestly report “none.” No other outside-root write was identified from captured diagnostics/source inspection; this is not a global containment proof. I did not traverse live HOME, unrelated `/tmp`, or other session trees. The report and scratch evidence remain inside the authorized copy, and product bytes are unchanged.

blocking: AC5/R4 exact brief exemption incorrectly accepts a standalone CR at EOF and authorizes a launch that must be refused
