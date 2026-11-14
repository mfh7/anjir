# PF QA (gpt-6-astra) round 2

Scope: detached review copy at `dfe0922`, delivered code `02f2500`; independently checked the behavioral/test delta `a195381..02f2500` against specification revision 2.2 §2.1 and the round-1 PM dispositions. Developer summaries and code-review verdicts were not used as behavioral evidence. The heading is the requested seat label, not an independently verified assertion of runtime model identity.

## Execution and evidence convention

All shell executions set `HOME=$PWD/devrun-review/home`, `ANJIR_DB=$PWD/devrun-review/qa.db`, and `TMPDIR=/private/tmp/pf-q2`; CLI fixtures use separate disposable homes/databases beneath `devrun-review/manual/`. `PY=/Users/user/.anjir/venv/bin/python`; Python runs use `-B` and child launches also inherit `PYTHONDONTWRITEBYTECODE=1`. Shell executions have Perl alarm bounds (20–1800 seconds); subprocesses have timeouts; input-capable commands receive `/dev/null`. No installation, network, real capacity reader, paid harness, live account/session or external filesystem scan was performed. No tracked source was edited and no Git state-changing command was issued by QA; the mandated tests construct their own disposable Git fixtures. Manual launch fixtures copy this clone's Git metadata as bytes rather than creating commits.

Command abbreviations (all with `< /dev/null` and the environment/bounds above):

- **S:** `env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests`; separate `devrun-review/suite.out`, `suite.err`, `suite.rc`.
- **T:** `"$PY" -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md docs/plans/2026-10-18-anjir-pf.md`; `trace.{out,err,rc}`.
- **R:** `env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p test_pf_recorder.py -v`; `recorder.{out,err,rc}`.
- **M:** `"$PY" -B devrun-review/manual.py`; `manual.{out,err,rc}` and `manual/<case>/result.json` containing actual argv, exit, stdout, stderr, complete `seat_runs` row, lint reasons and spawn observation.
- **U:** `env -u CLAUDE_CONFIG_DIR "$PY" -B devrun-review/socket_probe.py`; `socket.{out,err,rc}`.

## Round-1 findings

- **1 — pass / fixed:** M reproduces the exact exemption sentence followed by standalone CR at EOF: lint now returns `brief-token`, CLI exits 2 with `anjir: seat-run: pf: P1: brief line 1 contains forbidden token TMPDIR`, row `r-ce5d8579291e` is refusal/2/blocked, P1 fail, no fake Pi spawn. Exact sentence with LF, CRLF or no ending all passes both lint and CLI; trailing space still refuses. The restored-old-condition mutation fails the new literal-matrix assertion.
- **2 — pass / fixed:** U independently intercepts the real socket bind: `/private/tmp/pf-q2/anjir-test-86038.sock`, test `... ok`, no skip, path absent after cleanup. A 258-byte path under authorized scratch explicitly skips before bind, without fallback. S also actually binds under `/private/tmp/pf-q2/anjir-test-69144.sock`; no hard-coded `/tmp` write observed. This satisfies the PM disposition; it does not claim PX8 containment.

## Hands-on steps

- **pass — scope/authority:** read round-1 report, PM answers, spec §2.1/acceptance criteria, plan Task 8 and process §2.5–2.6; `git diff a195381..02f2500 -- anjirlib/core/preflight.py tests/test_preflight.py tests/test_adapters.py tests/test_pf_recorder.py` saved as `devrun-review/delta.diff`. Product change is confined to consumed-LF-aware CR removal; touched tests add literal/no-spawn coverage, signal empty-set control and contained socket selection.
- **pass — full suite once:** S exit 0, `Ran 835 tests in 234.989s`, `OK`, no skips; stdout and stderr retained separately. The exact mandated non-verbose invocation does not print individual successful method names; U supplies the explicit `test_claude_deliver_over_socket ... ok` independently, and S's socket warning proves S reached its actual bind.
- **pass — Task 8 traceability:** T exit 0, `OK: 10 requirements, 20 criteria, 9 tasks`.
- **pass — spec-only traceability:** `"$PY" -B scripts/traceability.py docs/specs/2026-10-18-anjir-pf-design.md` exit 0, `OK: 10 requirements, 20 criteria`; `devrun-review/trace-spec.{out,err,rc}`.
- **pass — changed recorder regression:** R exit 0, `Ran 6 tests in 12.194s`, `OK`; includes durable bare-CR/no-spawn assertion and `test_p3_owned_stdin_and_prompt`, whose changed subcases exercise ordinary signal install/start/restore order and all forwarded signals inherited ignored (empty expected list, start emitted, child captured, originals restored). Root/argv/account/pre-spawn-identity regressions in this module also pass.
- **pass — AC5 manual refused brief:** M `bare-cr`, bytes `b'Temporary files go under the TMPDIR of your environment.\r'`; real `anjir.py seat-run --slice=pf --phase=develop --seat=developer --model=openai/fixture --log=<fixture>/.devrun/pf/run.log --brief=<stored-file> --head=dfe0922… --estimate=0pct --basis=first-of-kind -- <fake-pi> -p --model openai/fixture`. Exit 2, stderr PF line exactly `anjir: seat-run: pf: P1: brief line 1 contains forbidden token TMPDIR`; row `r-ce5d8579291e`, kind refusal, exit_code 2, verdict blocked, checks input/pass, P1/fail, P2/pass, P3/pass, P4/inactive, spawned false. Complete row/argv: `manual/bare-cr/result.json`.
- **pass — AC5 manual accepted brief:** M `lf`, exact sentence + LF, same CLI shape with independent home/DB/log; exit 0, stderr PF line exactly `anjir: seat-run: pf: P4 inactive; manual containment check required`; row `r-753dbafde0ef`, kind executed, exit_code 0, verdict ok, input/P1/P2/P3 pass, P4 inactive, spawned true. Complete row and two selected fake capacity windows in `manual/lf/result.json`; fake Pi capture in `manual/lf/capture/record.json`. Both accepted/refused launches additionally print the expected non-roster developer diagnostic; no other PF diagnostic is hidden.
- **pass — remaining original probe controls:** M `crlf` row `r-a30c07c53983` and `no-ending` row `r-fd37708f5848`: exit 0/executed/ok/P1 pass/spawned true; `space` row `r-d37b76081d10`: exit 2/refusal/blocked/P1 fail/spawned false with the same exact TMPDIR diagnostic. Each case has an independent ledger, so first-of-kind cannot mask the text result. Fake capacity is supplied by delivered `pf_helpers.product_copy` (product-relative fixture reader), not a live reader or an in-process override of the CLI.
- **pass — finding-2 execution/long-root control:** U exit 0; short path test runs and cleans up; long path reports `AF_UNIX socket path is 258 bytes, over the 100-byte bound`, with bind patched to fail if attempted. The initial QA script was named `socket.py`, shadowed stdlib `socket`, and failed import before exercising the test; renamed to `socket_probe.py` and reran successfully. This was a QA setup error, not a product failure.
- **pass — literal verifier sensitivity:** bounded `bash devrun-review/mutation.sh` exit 0. In a scratch-only product/tests copy, replaced `if number < len(segments) and line.endswith("\r"):` with the old unconditional CR-removal condition. `"$PY" -B -m unittest discover -s devrun-review/mutation/tests -p test_preflight.py` exits 1, `FAILED (failures=1)`, specifically standalone-CR exemption (`[] != [('brief-token', 'P1: brief line 1 contains forbidden token TMPDIR')]`), not a setup failure. EXIT/HUP/INT/TERM trap restores saved original bytes; `cmp` exit 0. Same command restored: exit 0, `Ran 4 tests in 0.468s`, `OK`. Evidence: `mutation.sh`, `mutation.out`, `mutant.err`, `restored.err`.
- **pass — supplied host gates:** independently read primary `devrun-facts/{mac,vps}` outputs, summarized in `audit.out`: both code `02f2500`; Mac S 835/233.492s/OK, S/T/Tspec rc 0; VPS S 835/267.692s/OK (one old-system-Python availability skip), S/T rc 0. Socket test is explicitly `ok` on both, not the skipped VPS method. These are supplied host observations, not a claim of a QA-run VPS session.
- **pass — integrity/outside-write accounting:** `"$PY" -B devrun-review/audit.py` exit 0; `git diff --exit-code HEAD --` exit 0, no tracked changes; `GIT_OPTIONAL_LOCKS=0 git status --short` lists only supplied BRIEF/devrun-facts and QA scratch before this report. Captured diagnostic socket paths all lie under authorized TMPDIR; U independently asserts bind containment and deletion.
- **pending — external integrations:** AC15 requires PX8 merge/A1–A5; AC16 and the plan's real-reader accept/refuse launch pair require the user's completion report and a separately permitted disposable auth home. Not attempted.

## Acceptance criteria

Criteria passed in round 1 and untouched by the delta retain their round-1 result; the full suite additionally reran their existing automated coverage, without reopening unrelated manual gates.

- **AC1 — pass:** round-1 result carried; S green.
- **AC2 — pass:** rechecked durable bare-CR refusal/no spawn via M and changed recorder matrix via R/S.
- **AC3 — pass:** round-1 result carried; S green; M confirms refused/executed row distinction.
- **AC4 — pass:** round-1 result carried; directory matrix passes in S and restored preflight run.
- **AC5 — pass:** rechecked exact CR-at-EOF rejection, LF/CRLF/no-ending acceptance, trailing-space refusal through lint and real CLI; full literal matrix green and old-condition mutant killed.
- **AC6 — pass:** round-1 result carried; parser matrix passes in S/restored preflight run.
- **AC7 — pass:** round-1 result carried; freshness/fit matrix passes in S/restored preflight run.
- **AC8 — pass:** round-1 result carried, additionally R/S model/account-binding test green.
- **AC9 — pass:** round-1 result carried; S green.
- **AC10 — pass:** round-1 result carried, additionally R/S stored-byte/cwd-HEAD/root test green.
- **AC11 — pass:** round-1 result carried, additionally R/S harness argv matrix green.
- **AC12 — pass:** rechecked touched signal verifier and owned stdin/prompt via R/S, including all-signals-ignored control.
- **AC13 — pass:** round-1 fixture-level result carried; S green; not active PX8 integration.
- **AC14 — pass:** round-1 fixture-level result carried; S green; not active PX8 integration.
- **AC15 — pending:** needs PX8 merge and actual A1–A5/Mac/VPS runner integration evidence; not attempted.
- **AC16 — pending:** needs user's capacity completion report and separately permitted disposable auth home; no real-reader launch pair attempted or claimed.
- **AC17 — pass:** round-1 documentation result carried; no process/template delta.
- **AC18 — pass:** rechecked S 835/OK, T exit 0 and spec-only trace exit 0; narrow deterministic lint change leaves recorder ownership/inactive capability boundaries unchanged.
- **AC19 — pass:** round-1 accepted served-ledger isolation-gap result carried; S green.
- **AC20 — pass:** round-1 result carried, additionally R/S changed-before-spawn-hook test green.

## New findings (numbering would start at 3)

None. Existing unclosed accepted-socket ResourceWarnings remain visible in S and supplied host outputs; they are not an outside-root write or a newly introduced delta regression. No requirement gap was redefined to obtain acceptance.

## Outside-root writes

**None observed.** Check: `devrun-review/audit.py` scans this run's captured diagnostics for socket write paths, confirms every observed `laddr` is under `/private/tmp/pf-q2/`, and records clean tracked-source diff/status; `socket_probe.py` independently asserts the real bind path and cleanup, plus no bind on the long-path branch. All intentional QA writes are this report or `devrun-review/`; disposable test writes use authorized TMPDIR. This is bounded observation, not a global containment proof: prohibited HOME/session/temporary trees were not traversed or cleaned up. Supplied host logs describe other runs and do not imply this QA wrote their paths.

OK
