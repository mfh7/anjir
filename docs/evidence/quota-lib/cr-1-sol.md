# Code review round 1 — quota-lib

Reviewed `3473f28..2063d98`, including the complete imported implementation and both new test files, against the final specification, plan rev 3, both `CONTEXT/review-*-FINAL.md` files, and the executor rulings/evidence.

**Boundary:** quota fetch/parse, both capacity modes, TUI extraction compatibility, output/secret safety, offline portability, and the promised tests/mutation evidence. Sources: BRIEF.md, specification §§4–10, plan Global Constraints/Review Focus and Tasks 1–7, process §§2.1/2.6/2.15. Findings below concern these requirements, not a hostile-code or arbitrary-provider-exploitation model. No product fixes were made.

## Evidence commands

`$TMPDIR` below is the exact directory named in BRIEF.md. Reproduction scripts and logs are retained there. All secret examples are synthetic.

The following environment was used for offline commands (abbreviated **E** below):

```sh
env -i HOME="$TMPDIR/empty-home" TMPDIR="$TMPDIR" \
  PATH="$TMPDIR/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
  PYTHONPATH="$TMPDIR/offline" PYTHONDONTWRITEBYTECODE=1
```

`$TMPDIR/offline/sitecustomize.py` rejects `urllib.request.urlopen`; `$TMPDIR/bin/security` exits 127, preventing access to the host Keychain. Injected openers are offline. The real-urllib header reproduction additionally forbids HTTPS connection establishment.

## Findings

### 1. Major — new test helper breaks the existing whole-suite ownership gate

**Component / location:** `tests/test_quota_lib.py:113–117`, especially dynamic `setattr(quota_lib, name, value)`; existing gate `tests/test_outbox.py:1514`.

The five-file quota suite passes, but the newly introduced dynamic rebinding helper is rejected by the frozen F9 whole-suite scanner. This is a delivered integration regression, independent of the other environmental full-suite failures.

**Evidence:**

```sh
E PYTHONPATH="$TMPDIR/offline:tests" \
  /Users/user/.anjir/venv/bin/python -B -m unittest \
  test_outbox.TestOutboxStructural.test_f9_whole_suite_patch_target_scan < /dev/null
```

Decisive output (`scanner.stderr`; also reproduced in the full suite):

```text
('test_quota_lib.py', '<unresolved>', 'quota_lib') : F9 name patched off core.outbox: {('test_quota_lib.py', '<unresolved>', 'quota_lib')}
Ran 1 test in 0.749s
FAILED (failures=1)
```

**Fix needed:** express the new test patches/restorations in forms the existing ownership scanner can resolve, without weakening or exempting the frozen scanner. Run the whole-suite gate, not just the five quota-related files.

### 2. Major — empty/error payloads succeed silently; missing usage is fabricated as zero

**Component / location:** `scripts/quota_lib.py:496–508`, `518–530`, `663–689`; tests explicitly pin the unsafe default at `tests/test_quota_lib.py:666–672`.

Kenari and Z.ai parsers return `[]` for `{}` or an API error object without quota data. Machine mode then prints nothing and exits 0 (`all([])`), although a selected/configured lane was not read. The no-config-Claude exception does not authorize silently omitting failed Kenari/Z.ai lanes. A Z.ai window lacking `currentValue`/`usage` is emitted as `used=0 limit=0 source=api state=ok`, contrary to the missing-value `-` and unknown-on-parse-failure contract. Human Z.ai also loses its required error line on an empty/error payload.

**Evidence:**

```sh
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/review_cases.py" < /dev/null
```

Decisive output (`review-cases.stdout`):

```text
EMPTY_PAYLOADS
zai [] exit= 0
kenari [] exit= 0
MISSING_VALUES
[('lane=zai account=- window=5h used=0 limit=0 resets=- read_at=1970-01-01T00:01:40Z source=api state=ok', 'ok')]
...
['--once', '--machine'] exit= 0 stdout= ''
['--once'] exit= 0 stdout= '== Z.ai GLM Coding Plan\n'
```

The last two calls use the actual `main()` dispatch with a fixture `{"code":401,"msg":"unauthorized"}`.

**Fix needed:** validate provider success/data/window shape, reject empty unusable results, and preserve missing measurements as missing rather than inventing zero. Emit unknown/exit 3 in machine mode and the frozen Z.ai error line/exit 0 in human mode. Replace the characterization assertion that blesses fabricated zero with contract tests for missing/error/empty payloads.

### 3. Major — one Claude account failure erases the other account and loses account identity

**Component / location:** `scripts/quota_lib.py:625–633`, `612–621`, `672–676`.

The default Claude fetcher reads both accounts in one exception boundary. If A fails, B is never attempted. If B fails, the successfully fetched A rows are discarded. The sole failure line is `account=-`, so consumers cannot associate the failure with their configured child account. The spec requires separate rows per configured account and `a`/`b` identities for Claude.

**Evidence:** the same `review_cases.py` command, with both predicates true and a fake free fetcher failing one account:

```text
fail= None [('lane=claude account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason="HTTP 401"', 'unknown')] called= [None]
fail= ~/.claude-b [('lane=claude account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason="HTTP 401"', 'unknown')] called= [None, '~/.claude-b']
```

The supplied live VPS evidence already exhibits `lane=claude account=-` on 401 (`docs/evidence/quota-lib/t7-live-vps.txt:3`); it does not demonstrate compliance.

**Fix needed:** fetch, timestamp, and handle failures independently per configured account; retain successful accounts, attempt the other account after a failure, and emit failed-account rows with the correct `account=a` or `account=b`. Add mixed-success/default-fetcher tests, not only tests of a replacement account-builder.

### 4. Major — `read_at` and expiration decisions use pre-fetch time

**Component / location:** `scripts/quota_lib.py:665`, `680`, `683–687`.

`now` is captured before any fetch. Claude/Kenari/Z.ai all receive that same timestamp as `read_at`, including lanes fetched after other network calls. Expiration for every lane, including ChatGPT, is also evaluated against invocation time. A reset crossed while fetching is incorrectly labeled `ok`. This contradicts live `read_at = fetch completion` and the expired/exit-3 contract.

**Evidence:** `review_cases.py` advances a fake clock from 100 to 120 during a Z.ai fetch whose reset is 110:

```text
[('lane=zai account=- window=5h used=1 limit=10 resets=1970-01-01T00:01:50Z read_at=1970-01-01T00:01:40Z source=api state=ok', 'ok')] completion= 120
```

The supplied live Mac evidence also gives Kenari/Z.ai `read_at=22:15:18Z` after the earlier ChatGPT fetch completed at `22:15:20Z` (`docs/evidence/quota-lib/t7-live-mac.txt:23–27`).

**Fix needed:** record completion times per actual source/account, evaluate state with a current clock after fetching, and retain rollout mtime solely as rollout `read_at`. Inject a clock for deterministic tests that cross a reset and verify sequential-lane timestamps.

### 5. Major — rendering errors escape both mode contracts and suppress subsequent sections

**Component / location:** `scripts/quota_lib.py:672–687`, `776–796`, especially renderer calls outside the `try`; `_human_chatgpt` at `751–763`.

Only the fetcher is guarded. Parsing still performed by the human renderer, or epoch formatting performed by a machine renderer, can raise outside that guard. `main()` constructs the entire output before printing it, so a bad earlier lane suppresses even headings and later healthy lanes. Human mode then exits 1 rather than always 0 on lane failure; machine mode can also exit 1 instead of unknown/exit 3.

**Evidence:**

```sh
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/wrapper_cases.py" < /dev/null
```

Actual `sh scripts/capacity.sh` subprocess results (`wrapper-cases.stdout`):

```text
HUMAN_WRAPPER exit= 1 stdout= '' stderr_last= TypeError: an integer is required (got type NoneType)
MACHINE_WRAPPER exit= 1 stdout= '' stderr_last= OverflowError: timestamp out of range for platform time_t
```

Human fixture: a local Codex rollout with a null secondary reset, followed by a valid offline Z.ai section. Machine fixture: valid numeric quota values with an out-of-range numeric reset. Both fixtures are under the named TMPDIR; no provider is contacted.

**Fix needed:** validate timestamps and contain the entire fetch/parse/render operation at each lane/account boundary. Human failures must preserve headings, continue later sections, and return 0; machine failures must emit a well-formed unknown row with exit 3 rather than a traceback. Add actual-wrapper malformed-data/continuation tests.

### 6. Major — raw error reasons can disclose keys and violate single-token/single-line grammar

**Component / location:** `scripts/quota_lib.py:567–568`, `612–621`, `675`; ineffective secret test at `tests/test_capacity_machine.py:247–262`.

Machine mode prints arbitrary `str(exception)` as `reason`. A mistakenly pasted multi-line credential triggers stdlib HTTP header validation, whose `ValueError` contains the complete credential. This is an honest configuration error, not a malicious-provider assumption. `_quote` also only checks literal spaces and does not escape quotes, newlines, tabs, or backslashes, so exception text can break the promised one-line, one-token reason grammar.

**Evidence:** `wrapper_cases.py` uses the real stdlib urllib opener, a synthetic multi-line key, disabled proxies, and an HTTPS `connect` method that raises if called. Header validation fails before any connection:

```text
REAL_URLLIB_HEADER_ERROR [('lane=zai account=- window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason="Invalid header value b\'REVIEW-FAKE-SECRET-ONLY\\nsecond-line\'"', 'unknown')]
```

`review_cases.py` additionally reports `secret_in_output= True`. Its quoted/newline reason example produces **two physical output lines**, with unescaped embedded double quotes.

The existing secret test selects a missing `ZAI_QUOTA_JSON` file, which prevents any key read. It also sets an environment variable named `GLM_KEY`, which the implementation does not use as a key-path override. That test therefore never exercises the claimed key-bearing failure path.

**Fix needed:** expose only sanitized/allowlisted error descriptions at the output boundary; never include header values or arbitrary exception representations. Encode reason safely as exactly one token on exactly one physical line. Test synthetic credentials through actual key-bearing failure paths and assert both stdout/stderr secrecy plus quote/whitespace round-tripping.

### 7. Major — mutation acceptance incorrectly exempts changed/new code and untested default wiring

**Component / location:** `docs/evidence/quota-lib/mutation/REPORT.md:24–26,40–43`; `impl-report.md:85–91`; code `scripts/quota_lib.py:113–139,625–646,655–660`.

The plan only exempts code moved **verbatim**. The report assigns `_claude_config_dir` and `_epoch_of` survivors to that category, although these helpers are new. `claude_oauth_token` is also not wholly verbatim: the Linux/file fallback and changed error flow are new. Recorded survivors include `x__claude_config_dir__mutmut_6`, `x__epoch_of__mutmut_2`, and 33 `claude_oauth_token` mutations. These need individual changed-code/equivalence dispositions, not the blanket carry-over claim.

The separate assertion that 832 unassociated mutations are harmless because the default machine/human paths are “fully covered” by integration tests is also unsupported. Most predicate/success tests substitute their own fetchers. They do not exercise `default_fetchers()` wiring.

**Evidence:**

```sh
rg -n '_claude_config_dir|_epoch_of|claude_oauth_token.*survived' \
  docs/evidence/quota-lib/mutation/mutmut-results-after.txt
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/check_mutations.py" < /dev/null
```

`check_mutations.py` runs the same five-file 132-test suite unmodified and after two independent mutations, restoring the exact original bytes after each:

```text
slice-baseline exit= 0 ['Ran 132 tests in 4.179s', '', 'OK']
mutation-no-account-a exit= 0 ['Ran 132 tests in 4.122s', '', 'OK']
mutation-new-fallback-except exit= 0 ['Ran 132 tests in 4.236s', '', 'OK']
... byte_equal= True
```

Mutations: (1) `if claude_account_a():` → `if False:` in the default fetcher, removing account A entirely; (2) remove `ValueError` from the newly added credentials-file fallback's exception handler. These are supplementary manual mutations, not claims to have reconstructed a particular mutmut ID. The first independently disproves the “fully covered” explanation; the second demonstrates a gap in newly added fallback behavior.

**Fix needed:** classify survivors by actual diff ownership, justify each new/changed-code survivor accurately, and add load-bearing default-wiring/error-path tests. Cover new machine/human responsibilities through in-process mutation tests or the plan's manual acceptance-property mutation table; merely excluding their test file from mutmut selection is not a behavioral justification. Update evidence/claims after rerunning the applicable mutation gates.

### 8. Minor — frozen human formatting is not byte-compatible for numeric edge cases

**Component / location:** `scripts/quota_lib.py:727–739,744–763`; claimed golden parity in `docs/evidence/quota-lib/t6-golden.txt` and the handoff.

The old Codex renderer is Python, not jq, and preserves an integral float as `50.0`. `_num()` changes that to `50`. The executor explicitly records this deviation, but its statement that jq formatting satisfies the frozen Codex format is incorrect. Claude also uses Python ties-to-even `round()` where the old jq expression rounded positive half values upward.

**Evidence:**

```sh
E /Users/user/.anjir/venv/bin/python -B -c '
from scripts import quota_lib as q
print(q._human_claude({"five_hour":{"utilization":18.5,"resets_at":None}}))
print("old raw Codex float:",f"{50.0}%")
print("new formatter:",q._num(50.0))' < /dev/null
```

Results (`human-format.stdout`): Claude `used=18%` rather than equivalent old jq `19%`; old Codex `50.0%` versus new `50`. The supplied golden only uses integer-valued JSON for the relevant Codex field, so it cannot pin this property.

**Fix needed:** retain the old per-lane numeric formatting/rounding, or obtain an explicit approved scope change rather than claiming exact frozen parity. Add representative integer, integral-float, fractional, and half-value comparisons to the offline golden evidence without modifying the eleven frozen tests.

## Suite results measured

Both requested full-discovery commands were run once, stdin `/dev/null`, empty HOME under the named TMPDIR, stdout/stderr separated. Offline environment **E** above was used.

| Interpreter / command | Result | Logs under `$TMPDIR` |
|---|---|---|
| `/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests` (Python **3.12.14**) | exit **1**; **928 tests**, **185.239s**; **34 failures, 24 errors** | `suite-venv.stdout`, `suite-venv.stderr` |
| `/usr/bin/python3 -B -m unittest discover -s tests -t tests` (Python **3.9.6**) | exit **1**; **235 tests**, **23.358s**; **32 failures, 32 errors** | `suite-system.stdout`, `suite-system.stderr` |

Interpretation: the full-suite failures include restricted-PATH tooling gaps (`rg` and `uv` unavailable), the intentional urllib offline blocker affecting localhost HTTP tests, and existing main-application Python-3.9/import requirements. Do **not** attribute those wholesale to this slice. Finding 1 is independently reproduced with its focused command and is a genuine new-file integration failure. Discovery counts include failed imports, so the two counts are not equivalent coverage.

Additional measured gates:

- Five quota-related files on Python 3.12: **132 tests OK**, 4.179s (`slice-baseline.*`). This reproduces the executor's limited-suite result, not a full-repository green gate.
- `test_quota_lib`, `test_capacity_machine`, `test_capacity` on `/usr/bin/python3`: **120 tests OK**, 2.982s (`slice-system.*`). The wrapper's stdlib implementation itself runs on this interpreter.
- Both supplementary mutations survived the 132-test gate; original production bytes restored, SHA-256 `e9b9d96a675d5930c9df0e6df956dc01d423e1a3ca89abc3cd43ddc096f89456`.
- Final `git diff --quiet 2063d98 -- scripts/quota_lib.py scripts/quota scripts/capacity.sh tests` returned **0**.

Containment caveat for the requested full suite: an existing adapter test binds a hard-coded `/tmp/anjir-test-<pid>.sock` (the venv log records it), independently of HOME/TMPDIR. Thus the requested unmodified full suite itself has an out-of-root temporary-socket side effect; it was not used to access a live session. All reviewer-created scripts/logs/fixtures are in the named clone or named TMPDIR. No install, provider request, real credential read, or live Mac/VPS rerun was performed.

Inspected code keeps TUI timers/state outside the library; both capacity dispatch maps currently use free paths, with rollout fallback rather than a paid Responses/harness probe. I found no present paid-call path opened by a capacity 429. Section validation/aliasing/duplicate dispatch match the revised plan in the inspected implementation. Those observations do not clear the contract and test-evidence failures above.

blocking: machine mode can silently accept missing quota, misidentify/drop Claude accounts, misreport freshness/expiration, leak a malformed key, and escape required exit codes; the new test file also fails the existing full-suite ownership gate, and mutation acceptance overclaims coverage.
