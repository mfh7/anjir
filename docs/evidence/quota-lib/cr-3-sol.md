# quota-lib — code review round 3

Reviewed head `96ffd57`, production/test/document delta `2baa08c..2177db4`, against the final spec `docs/specs/2026-10-18-quota-lib-design.md`, plan revision 3, both previous reviews and PM answers, especially the round-2 design review. No code or tests were fixed.

**Boundary:** machine quota parsing, source/account failure containment, measurement provenance, acquisition timestamps and state decisions, default free-path wiring, mutation evidence, and human headings/error handling/the eleven frozen tests. This is the specified honest-configuration/provider-failure model, not an arbitrary hostile-provider model (process §§2.1, 2.2, 2.6, 2.15). Finding 8 remains out of scope.

## Findings 9–11

| Finding | Disposition | Independently measured evidence |
|---|---|---|
| **9 — Kenari missing measurements** | **Fixed at the reported component.** The broader I1 requirement is **not satisfied**; see new finding 12. | Rebuilt the real `sh scripts/capacity.sh --machine` reproduction. `{"plan":{"windows":{"week":{}}}}`, either measurement missing, null, boolean, text, NaN and `0/0` now produce one dash-valued `unknown reason=parse` row, exit **3**, empty stderr. `used_rp=0, remaining_rp=10` remains `used_pct=0.0 state=ok`, exit **0**. An additional default-fetcher matrix covers both required fields of Kenari and Z.ai: **32 invalid cases all unknown/reason=parse**, including ±infinity and both boolean values. |
| **10 — Claude expiration clock** | **Fixed**, including I2 across lanes/accounts. | Original A-completes-100/reset-110/B-completes-120 reproduction now gives A `read_at=...00:01:40Z state=expired`, B `read_at=...00:02:00Z state=ok`, exit **3**. Cross-lane reproductions expire both Claude accounts and earlier ChatGPT/Kenari rows after a later fetch reaches 120. An exhaustive **12 ordered lane-pair** matrix also covers Z.ai as the earlier lane and reordered selections. All rows use the final judging clock while earlier acquisition times remain intact. Inspection confirms the sole phase-2 `judged_at` read follows all selected fetches. |
| **11 — equivalence claims/arithmetic** | **Fixed as answered.** A separate new mutation-report issue is finding 13. | Both specified documents now say **19 equivalent + 2 boundary dispositions = 21 survivors, plus 1 suspicious manual kill**. Rebuilt `TZ=Pacific/Kiritimati`, epoch `253402300799`: original UTC validation returns the epoch; both local-time variants raise `ValueError: year 10000 is out of range`. The corrected boundary-specific dispositions are accurate. |

Logs under the brief's unchanged `$TMPDIR`: `review-cases.stdout` (stderr empty), `invariant-matrix.stdout` (stderr empty).

## New findings

### 12. Major — I1 still fails in both Claude accounts and both ChatGPT machine sources

**Component:** machine provider parsing/measurement provenance.

**Locations:** `scripts/quota_lib.py:297–304` (`claude_rows`); `:521–534` (`codex_machine_rows`); `:314–317` and `:1002–1016` (rollout machine path through `parse_codex`/`codex_rows`).

The shared helper is used only for Kenari and Z.ai. Other machine paths retain precisely the coercion/omission behavior the accepted design review forbids:

- Claude silently omits a **present** window object whose utilization is absent/null, even when another window succeeds. A boolean utilization passes `finite(True)` and is printed as a measured **1.0%**. Both account A and B do this.
- ChatGPT API silently omits present windows with missing/null usage, and catches/omits invalid text or NaN measurements. A valid primary plus unusable secondary therefore remains exit **0**. Boolean usage again becomes **1.0%**.
- ChatGPT rollout machine parsing still calls `get("used_percent", 0)`: a present primary without usage fabricates **0.0%**, and a boolean fabricates **1.0%**, on a `stale` row. I1 explicitly applies to stale as well as ok/expired rows and bans `get(..., 0)` on the machine path.

These are ordinary incomplete/invalid provider payloads, not hostile-code inputs. The PM expressly allows omission only when the window key is **absent**, not when its object is present but lacks a usable measurement. A bad measurement must fail its lane/account, not silently erase a reported window or become a number.

**Evidence command:**

```sh
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/review_cases.py" < /dev/null
```

The script patches raw payload acquisition, then calls `machine_lines()` with **real `default_fetchers()`**, including both configured Claude account identities. Representative decisive output:

```text
I1_CLAUDE_'MISSING' exit= 0
lane=claude account=a window=5h used_pct=19.0 resets=- read_at=1970-01-01T00:01:40Z source=api state=ok
lane=claude account=b window=5h used_pct=19.0 resets=- read_at=1970-01-01T00:01:40Z source=api state=ok
I1_CLAUDE_True exit= 0
... account=a window=1wk used_pct=1.0 ... source=api state=ok
... account=b window=1wk used_pct=1.0 ... source=api state=ok
I1_CHATGPT_'MISSING' exit= 0
lane=chatgpt account=- window=5h used_pct=19.0 resets=- read_at=1970-01-01T00:01:40Z source=api state=ok
I1_CHATGPT_'x' exit= 0
lane=chatgpt account=- window=5h used_pct=19.0 resets=- read_at=1970-01-01T00:01:40Z source=api state=ok
I1_ROLLOUT_MISSING exit= 3
lane=chatgpt account=- window=5h used_pct=0.0 resets=- read_at=2026-10-19T06:27:55Z source=rollout state=stale
```

Claude/API fixture: valid five-hour/primary usage 19 plus a **present** seven-day/secondary object `{}` or the specified bad measurement. The rollout reproduction writes a synthetic JSONL under TMPDIR, uses the actual rollout parser and forces the free API failure seam; primary is `{"window_minutes":300}`. Full output also records null, boolean and NaN cases.

**Fix needed:** apply the shared required-measurement gate to every machine measurement, including Claude utilization, ChatGPT API usage and rollout usage. Distinguish absent window keys from present unusable objects. Fail the entire affected Claude account/lane with dash values and `reason=parse` when no valid permitted source supplies its required measurements; do not partially succeed by dropping the malformed reported window. Preserve the established free rollout fallback, but validate its numbers too. Do not change the frozen human/TUI parser merely to fix the machine path. Add default-wiring regression tests for both Claude accounts, both API windows and the actual rollout fallback; missing/null/bool/text/non-finite must be rejected while measured zero remains valid.

### 13. Minor — new mutation report's blanket render-path kill claim is not supported by manual reapplication

**Component:** verification evidence.

**Location:** `docs/evidence/quota-lib/mutation/REPORT.md:151–161`; repeated in `docs/evidence/quota-lib/fix-2-terra.md`, “Mutation evidence”.

The new section claims no survivor/suspicious mutant in `_claude_lines`, `_kenari_lines` or `_zai_lines`, concludes every judging/render-path mutant was killed, and says no additional disposition is needed. Yet the previously published source-string mutants in each of these functions still survive the **current exact two-file selection**, and the old report itself reasonably classifies them as equivalent. In particular, changing `_claude_lines`'s `machine_state("api", ...)` to `machine_state("XXapiXX", ...)` is still not killed. This is an evidence defect, **not** a demand to write tests that distinguish equivalent behavior.

**Evidence command:**

```sh
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/old_survivors.py" < /dev/null
```

This reconstructs and independently reapplies **all 21** published surviving diffs in a scratch copy, each separately, then runs `test_quota_lib test_capacity_machine`. All **21 survive: 253 tests, OK** each. Decisive examples from `old-survivors.stdout`:

```text
scripts.quota_lib.x__claude_lines__mutmut_9 exit= 0 ... Ran 253 tests ... OK
scripts.quota_lib.x__kenari_lines__mutmut_9 exit= 0 ... Ran 253 tests ... OK
scripts.quota_lib.x__zai_lines__mutmut_9 exit= 0 ... Ran 253 tests ... OK
byte_equal= True
```

The Claude variant also survives the larger **300-test** six-file selection (`renderer-equivalent.stderr`). The raw new 1838-mutant run and M3–M5 logs referenced under `.devrun/quota/fix-2/` are **absent from this copy**; the committed raw list is the older run. Thus I cannot independently audit the new totals, IDs, the other suspicious result or new survivors from the submitted artifacts. I did not install or rerun mutmut. Manual application establishes current test behavior, not the exact status labels emitted by the unavailable mutmut run.

**Fix needed:** supply durable current raw per-mutant results and reconcile the blanket claim with these surviving equivalent edits. Retain their individual equivalence dispositions rather than declaring all render mutants killed. Classify/dispose every current new/changed survivor from the actual rerun, including any newly introduced IDs. Do not infer semantic coverage solely from mutation-name filtering or aggregate totals.

## Independent regression and mutation checks

All scripts/copies/logs are below the named TMPDIR. No previous scratch artifacts were reused. **E** denotes:

```sh
env -i HOME="$TMPDIR/empty-home" TMPDIR="$TMPDIR" \
  PATH="$TMPDIR/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
  PYTHONPATH="$TMPDIR/offline:.:tests" PYTHONDONTWRITEBYTECODE=1
```

System-Python commands omit `/opt/homebrew/bin` from PATH. `security` is a synthetic executable returning 127, preventing Keychain access. `sitecustomize.py` rejects external urllib/TCP traffic and Unix-socket paths outside the allowed TMPDIR prefix; loopback HTTP remains available. HOME starts empty under TMPDIR. Every test/reproduction command used stdin `/dev/null`; no install, network/provider call, live session inspection or git write was performed.

Rebuilt round-2 reproductions additionally verify:

- Empty/error payloads for Kenari/Z.ai still yield unknown/dashes/exit 3 through the real shell wrapper.
- Failure of either Claude account preserves the other and attempts both `[None, '~/.claude-b']`, retaining named failed-account rows.
- Z.ai fetch crossing reset 110 finishes at 120: `read_at=...00:02:00Z state=expired`, exit 3.
- Actual human wrapper: null secondary Codex reset followed by healthy Z.ai exits 0, retains both headings and the healthy Z.ai row, empty stderr. Actual machine wrapper: `nextResetTime=10**18` yields unknown/exit 3, empty stderr.
- Real stdlib header validation with a synthetic multiline token, disabled proxies and an HTTPS-connect tripwire yields sanitized `reason=parse`, exit 3, no token disclosure. Arbitrary quoted/newline reasons become allowlisted `error`; `HTTP 429` remains safely quoted.
- `git diff --quiet 2baa08c -- tests/test_capacity.py` returned **0**. The eleven frozen tests pass in both measured quota selections. No spec §6 heading/error-line regression was found; finding 8 was not reopened.

Manual mutation command:

```sh
E /Users/user/.anjir/venv/bin/python -B "$TMPDIR/check_mutations.py" < /dev/null
```

Scratch-copy tests: `test_quota_lib test_capacity_machine test_capacity test_quota test_atria_usage test_capacity_human`.

| Mutation | Independently measured result |
|---|---|
| Unmutated baseline | **300 tests, OK** |
| **M3**, helper returns zero for None before rejecting other bad types | **Killed: 8 failures** |
| **M4**, Claude phase 2 judges against account `read_at` | **Killed: 1 failure** |
| **M5**, move judging-clock read before selected fetches | **Killed: 7 failures** |
| Previous M1, remove account A | **Killed: 10 failures** |
| Previous M2, remove ValueError fallback handling | **Killed: 2 errors** |
| Previous suspicious opener omission | **Killed: 7 errors**, no provider request |

Every mutation restored byte-equal bytes; SHA-256 `0a1b7466ab8d2812dc1966c8e527830b5ebab7b2dd0e62dcab473591d781b5c7`. Logs: `check-mutations.stdout`, separate per-mutant stdout/stderr. The measured M3 failure count differs from the developer's 9, but the required mutation is decisively killed. M4/M5 are likewise independently load-bearing.

## Suite results measured

The requested whole suite was run **once**, with stdout/stderr in separate files and the contained environment above:

```sh
E /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null
```

| Gate | Measured result | Logs under TMPDIR |
|---|---|---|
| Whole suite, venv Python | **exit 1; 1096 tests; 150.231s; 15 errors, no assertion failures** | `suite.stdout`, `suite.stderr`, `suite.exit` |
| Required four files, `/usr/bin/python3 -B -m unittest test_quota_lib test_capacity_machine test_capacity test_capacity_human` | **exit 0; 288 tests; 6.252s; OK** | `core-system.stdout`, `core-system.stderr`, `core-system.exit` |
| Six-file mutation baseline, venv Python | **exit 0; 300 tests; 4.497s; OK** | `baseline.stdout`, `baseline.stderr` |
| Two-file selection for each published survivor | **exit 0; 253 tests; OK**, all 21 applications | `old-survivors.stdout`, individual mutant stderr files |

**Whole-suite limitation:** all 15 errors originate from the reviewer's Unix-socket containment guard (`OSError: offline review: outside socket denied`), including one wrapped as `PiUnknownLiveness`. The guard deliberately refuses socket access outside its allowed TMPDIR prefix; this includes existing tests' hard-coded short socket paths. These are containment-environment errors, not attributed to the quota fix. I do **not** report a green whole suite or claim to independently reproduce the developer's unrestricted Mac gate. No unrestricted rerun or VPS run was attempted.

Final production/test/doc comparison against HEAD returned **0** (unchanged). Only this report is added; all review scratch artifacts are under the named TMPDIR.

blocking: I1 remains violated by present-but-unmeasured Claude/ChatGPT windows and fabricated rollout measurements (finding 12).
