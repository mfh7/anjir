# PF code review (gpt-6.1-sol) round 4

Reviewed clone HEAD `ed952aa`, code/test delta `a195381..02f2500` and all five commits in `git log --oneline a195381..ed952aa`, independently of developer `kenari/deepseek-v4-1-flash`. Authorities: PF specification revision 2.2, plan revision 1, CR-3/QA-1 findings and their PM answers, and process §§2.1, 2.2, 2.6, 2.15. No product/test fixes or Git writes were made.

**Review boundary:** the P1 literal brief policy, recorder refusal/lifecycle verification, and socket-fixture isolation touched by Fix 2 and Fix 3. Failure model: honest launch mistakes and test portability, not a hostile-user sandbox. AC15/PX8 activation and AC16/real capacity integration remain pending by design; these fake-reader/harness tests do not establish either gate.

## Re-check of accepted findings

| Finding | Status | Independent evidence |
| --- | --- | --- |
| CR-3 **8**, minor: all forwarded signals ignored causes `expected[-1]` error | **fixed** | `tests/test_pf_recorder.py:1577-1641` retains exact install/restore lists, requires the start line even with an empty expected set, and guards only the install-order assertion. My focused run passes both normally and with **all `_SIGNALS` set to `SIG_IGN` before method entry**; signal dispositions remain ignored on return and are then restored by my probe. The delivered all-ignored control executes. In-memory removal of the guard produces **1 error, `IndexError: list index out of range`** in that control; restoring the original method produces **1 test, no failures/errors/skips**. |
| QA-1 **1**, blocking: standalone CR at EOF incorrectly satisfies exemption | **fixed** | `anjirlib/core/preflight.py:157-162` removes a terminal CR only when a consumed LF followed the segment. My independent 21-case matrix varies prefix/line number and no ending, LF, CRLF, lone CR, double CR before LF, trailing space and embedded CR. All expected accept/refuse results and refusal line numbers pass. Delivered literal and wired durable-refusal methods pass. Reinstating unconditional CR stripping **in memory** makes the helper fail with `[] != [('brief-token', 'P1: brief line 1 contains forbidden token TMPDIR')]` and the recorder fail with **`0 != 2`** (wrong authorization). Restored helper and recorder each pass. The wired regression checks exit 2, exact diagnostic/log, one refusal row, blocked verdict, P1 fail, and no harness capture. |
| QA-1 **2**, minor: socket fixture uses hard-coded `/tmp` | **fixed** | `tests/test_adapters.py:73-80` uses `tempfile.gettempdir()`, measures filesystem-encoded pathname bytes and explicitly skips over 100 bytes, without fallback. My actual-bind spy observes **`/private/tmp/pf-c4/anjir-test-61648.sock`** and a passing test with no skip. With an existing long directory below TMPDIR, the fixture reports **`AF_UNIX socket path is 151 bytes, over the 100-byte bound`**; the socket constructor is **never called**. The mandatory full suite also runs this test without skipping; its ResourceWarning names a socket below the authorized TMPDIR. This follows the PM disposition, including the permitted long-path skip. |

## New findings (numbering would start at 9)

**None.** No new blocking, major or minor defect was identified in the reviewed delta.

The production delta is confined to `lint_brief`; it preserves LF-only physical-line splitting, exact exemption matching, canonical reason selection and UTF-8 handling. The last split segment has no consumed LF, including after an earlier complete line, so retaining its CR is correct. Removing only one CR from CRLF preserves any preceding CR as content. No other authorization, persistence or capacity logic changed.

The recorder regression restores brief bytes and resets fixture state in `finally`, including when a mutant incorrectly launches; subsequent cases therefore remain meaningful. The signal refactor uses the same observer/verifier for ordinary and ignored-signal launches and restores inherited dispositions in `finally`. The original nonempty ordering check is retained rather than replaced with an empty-set-only check. The socket change does not silently authorize an outside-root fallback or weaken the payload assertion. Existing socket ResourceWarnings remain visible; they are not newly introduced by this delta.

I checked the developer reports against the delivered code and the stored mutation/restoration outputs. Fix 2's stored mutant is red with one `IndexError`, and its restored run is green. Fix 3's stored mutation fails once in each helper/recorder module, records byte-equal restoration and passing 4-/6-test reruns. My independent mutations reproduce those failure mechanisms without relying on those claims. The unchanged 835-method count is consistent with additions inside existing discovered methods, not replacement or omission of verifiers.

## Independently measured verification

All executable commands had wall-clock bounds and `/dev/null` input. Scratch scripts, directories and captured outputs are exclusively below `/private/tmp/pf-c4`; TMPDIR was not changed. HOME for tests was `/private/tmp/pf-c4/suite-home`, initially empty; `CLAUDE_CONFIG_DIR` was **set**, to the separately created empty `/private/tmp/pf-c4/empty-cfg`.

### Whole suite — once

```sh
perl -e 'alarm shift; exec @ARGV' 900 \
  env HOME=/private/tmp/pf-c4/suite-home \
      CLAUDE_CONFIG_DIR=/private/tmp/pf-c4/empty-cfg \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests \
  > /private/tmp/pf-c4/suite.stdout 2> /private/tmp/pf-c4/suite.stderr < /dev/null
```

**Exit 0: `Ran 835 tests in 228.959s`, `OK`; no skips reported.** ResourceWarnings are present. In particular, the socket warning records `laddr=/private/tmp/pf-c4/anjir-test-46636.sock`, not `/tmp`.

### Focused probes and mutation sensitivity

```sh
perl -e 'alarm shift; exec @ARGV' 240 \
  env HOME=/private/tmp/pf-c4/suite-home \
      CLAUDE_CONFIG_DIR=/private/tmp/pf-c4/empty-cfg \
  /Users/user/.anjir/venv/bin/python -B /private/tmp/pf-c4/recheck.py \
  > /private/tmp/pf-c4/recheck.stdout 2> /private/tmp/pf-c4/recheck.stderr < /dev/null
```

**Exit 0.** Output records the 21 literal cases, green delivered helper/refusal/signal methods, all-ignored method-entry control, actual contained socket bind, explicit long-root skip before socket construction, two killed literal-policy verifier runs, killed signal-guard mutation, and three green restored controls. Mutations replaced only function objects compiled from the delivered source AST; original objects were restored in `finally`. All four reviewed source files compare **byte-equal before/after** (`source byte equality: True`).

Probe development note: the first focused script run stopped at its long-root setup assertion because the mocked temporary directory did not exist, preventing fixture setup. I created that directory below TMPDIR and reran the focused script successfully. That was a probe setup error, not a product failure; the mandated whole suite was not repeated.

Additional checks:

- Bounded traceability command with spec and plan: **exit 0**, `OK: 10 requirements, 20 criteria, 9 tasks`.
- `git diff --check a195381..02f2500`: **exit 0**, no output.
- Byte comparison of every tracked file against `git show HEAD:<path>`: **exit 0**, `tracked byte changes: []`; captured in `/private/tmp/pf-c4/integrity.stdout` before writing this report.
- Pre-report `git status --short`: only supplied untracked `BRIEF.md` and `devrun-facts/`. This report is the sole added review artifact in the clone.
- Supplied PM host evidence corroborates, but does not replace, my measurements: Mac **835 in 233.492s, OK**; VPS **835 in 267.692s, OK (skipped=1)**. I did not execute on VPS or claim real harness/reader/PX8 integration.

All three accepted findings are closed; no blocking or major finding remains open in this delta.

OK
