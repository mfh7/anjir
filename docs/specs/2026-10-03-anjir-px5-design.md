# PX5 — PM support for Atria

Status: Draft for BA re-review
Revision: 7
Design note: docs/intent/px5.md
Intent: The PM seat may be held by Atria while retaining a bounded, deliberate handover before its smaller context window is exhausted. Atria coordinates small work and delegates mechanical work to cheaper headless sessions.
superpowers: 6.4.2; pinned `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`; copied at `.devrun/px5/facts/superpowers-6.4.2/`
Version class: minor

Rules: docs/process.md §2.1, §2.7, §2.9, §2.12, §2.13, §2.14.

## Outcome and invariants

PX5 makes Atria measurable at its declared 256,000-token window. An Atria PM refreshes at 70% (179,200) at the existing task-or-slice boundary. `anjir gate` refuses it at 80% (204,800) or more. Opus remains at 20% and 50%. The user decided these thresholds after the spike (`docs/intent/px5.md:90-96`).

The spike measured a largest accepted used-token sum of 222,386. It did not reach 230,400. The next request was refused at about 226,400. That approximate request has no usage record. The gap from the gate point to the measured largest accepted sum is 17,586. The refresh-cost limit assumes an Atria PM request grows by less than 17,586 tokens. The largest recorded Atria growth per request is 6,291. The largest recorded Opus PM growth per request is 18,833, which is greater than 17,586 (`.devrun/px5/facts/pm-spike-atria.md:30-42`; `.devrun/px5/facts/pm-growth.md:7-11`).

The spike is a verified fact record. It is not a requirement to repeat before plan approval. QA observes only the implemented tree and one real Atria session. Each QA entry is one number or state from one named place. A derived number names both operands, its arithmetic, and its limit. A check cannot pass on a missing, non-numeric, or ambiguous observation.

The failure model is a wrong or missing model limit, a terminal API-error record, a refresh without its launcher, or launcher variables inherited by a mechanical child. The spike also verified two full-window failure signs: `Context limit reached` with `Prompt is too long`, and `model_not_found` at the real limit. The PM rule handles both signs. The cost of one `anjir refresh` in an Atria session is still unmeasured (`.devrun/px5/facts/pm-spike-atria.md:25-42`).

**Verified spike facts used below:**

- The launched process environment contains `CLAUDE_CODE_MAX_CONTEXT_TOKENS=256000`, `DISABLE_AUTO_COMPACT=1`, and `ANJIR_CLAUDE_COMMAND=/Users/user/.local/bin/claude-atria` (`.devrun/px5/facts/pm-spike-atria/env.txt:3-6`; `.devrun/px5/facts/pm-spike-atria.md:17`).
- The first request is a main-chain assistant record with model `Atria-Dawn-Preview`, no `isApiErrorMessage`, and used 62,927. Its state is success (`.devrun/px5/facts/pm-spike-atria.md:18`).
- The status-line percentage agrees with transcript sums. `/context` shows 106k at transcript used 62,927, so it is an estimate and is not the percentage reference (`.devrun/px5/facts/pm-spike-atria.md:21-23`; `.devrun/px5/facts/pm-spike-atria/context-1.txt:10,34`).
- At the spike record, all 266 transcript records have zero `isCompactSummary`, zero `compact_boundary`, and zero `summary` records. No auto-compact occurred in the spike (`.devrun/px5/facts/pm-spike-atria.md:24`).
- At BA round 5, the transcript has 269 records. The three marker counts remain zero (`.devrun/px5/facts/ba-5.md`, Facts verified).
- One oversized turn produced `Context limit reached · /compact or /clear to continue`. Its terminal transcript record has `error: invalid_request` and text `Prompt is too long` (`.devrun/px5/facts/pm-spike-atria.md:25-29`; `.devrun/px5/facts/pm-spike-atria/pane-full-window.txt:32-42`).
- The largest accepted used-token sum is 222,386. The required 230,400 was not reached. The next request, about 226,400, was refused with `error: model_not_found` (`.devrun/px5/facts/pm-spike-atria.md:30-39`; `.devrun/px5/facts/pm-spike-atria/pane-226k.txt:31-48`).

**Verified code facts used below:**

- `anjirlib/core/context.py:43-73` selects the last main-chain assistant usage record. `anjirlib/core/context.py:99-110` rejects a selected non-string model and returns the model window. `anjirlib/core/context.py:123-145` uses one global gate threshold after the caller and roster checks.
- `anjirlib/core/handover.py:101-109` starts an offer with literal `claude`. `anjirlib/core/refresh.py:184-250` types that launch and waits at most 300 seconds for `handovers.state == "accepted"`. `anjirlib/core/refresh.py:270-294,297-374` resolves the sender model and starts the relay without a launch-command argument.
- `anjirlib/cli/main.py:461-468,655-671` owns the refresh and refresh-relay parser and calls. `anjirlib/core/seat_recorder.py:83-85` starts a child without `env=`, so it inherits the launcher environment.
- `tests/test_context.py:254-278,440-452` and `tests/test_refresh.py:319-332,347-417,555-603` name the test methods PX5 changes. `tests/test_roster.py:390-404` bans provider and model words from example profiles.
- `scripts/gate.sh:82-91` runs `python3` only. The fresh-clone `python3` baseline records `Ran 713 tests` and `OK` (`.devrun/px5/facts/py3-baseline-ed331a72.txt:492-494`). The fresh-clone `python3.12` baseline records `Ran 713 tests` and `OK` (`.devrun/px5/facts/py312-baseline-ed331a72.txt:255-257`).

## Ownership and boundaries

`anjirlib/core/context.py`, `anjirlib/core/refresh.py`, `anjirlib/core/handover.py`, `anjirlib/cli/main.py`, their named tests, `docs/process.md`, and `roster.example.toml` are PX5 implementation scope. The launcher is `/Users/user/.local/bin/claude-atria`, outside this repository. It may change only after the user approves its exact diff. The live profile `~/.anjir/roster.toml` changes only after separate approval of its exact diff.

Normal `anjir handover` remains a literal-`claude` launch. The only widened launch path is `anjir refresh` for a session that declares `ANJIR_CLAUDE_COMMAND`. A PM changing model uses the manual handover path. An Atria PM starts its manual-path successor with the launcher, as required by `docs/process.md` §2.11.

This slice does not hand the live PM seat to Atria. It does not merge a branch. It does not alter provider credentials other than the approved launcher diff. It does not change the live roster without approval of its exact diff. It does not migrate the database. QA uses an isolated anjir home so its PM-seat handover cannot move the live PM seat.

## Requirements

- **R1** `anjirlib/core/context.py` shall replace `CONTEXT_WINDOWS` and `PM_REFRESH_THRESHOLD` with one model-keyed limits mapping with integer `context_window`, `refresh_threshold`, and `gate_threshold` fields. It shall contain exactly `claude-opus-5-5 = {1000000, 20, 50}` and `Atria-Dawn-Preview = {256000, 70, 80}` in that field order. `refresh_threshold` is declarative. It is not a gate input. It is the code source for the §2.11 refresh number until a separately planned `anjir context` output consumes it. `measure_context` shall skip only an assistant record whose top-level `isApiErrorMessage` is true or whose string model begins `<`. It shall then select the last remaining main-chain assistant usage record and sum its existing three usage fields. An empty-string model is selected and returns exactly `"transcript unreadable"`. A selected non-string model also returns exactly `"transcript unreadable"`. If every otherwise usable record is skipped, it shall return exactly `"no main-chain usage record"`. An unmapped string model remains `"no context window for model <model>"`. `TestContext.test_measure_context_reasons_and_home_override` remains unchanged. Module and gate docstrings shall not state a universal threshold.

- **R2** `pm_refresh_gate` shall select the measured model's `gate_threshold` after its existing caller, roster, and measurement checks. It shall permit Atria through 79% and refuse at 80% or above. It shall retain Opus 49% permit and 50% refusal. It shall retain the current refusal text, unavailable-context fail-open behavior, and Claude-only named-PM scope. `anjir gate` shall retain protocol-first stderr ordering and exit 10 for an Atria refusal. `anjir context` shall render the Atria denominator as 256000.

- **R3** `docs/process.md` §2.11 shall state Opus refresh 20% / refusal 50% and Atria refresh 70% / refusal 80%. It shall retain the boundary, active-job wait, foreground `anjir refresh`, and merged-and-tagged-boundary duties. Its model-neutral delegation rule shall say that the PM cuts work into small, independently verifiable pieces. It shall say that mechanical work goes to cheap headless sessions through `anjir seat-run`. That rule shall contain no provider or model words. Only the Atria clause shall prohibit Claude Code built-in subagents and require an Atria PM on the manual handover path to start its successor with the launcher. The Atria clause shall name both full-window signs, `Context limit reached` and `model_not_found`. On either sign, the PM stops work, restores an earlier working conversation with `/rewind`, and runs `anjir refresh` before any other work. `/rewind` restores the conversation. Its effect on files is unverified. `/compact` and `/clear` are not part of that response. In a session whose model already answered, `model_not_found` is a full window regardless of the displayed percentage. The displayed percentage is from the last accepted request. `anjir context` is the PM's percentage source. Claude Code's `/context` figure is an estimate and is not used. The section shall not create a handover policy for a model without a context entry.

- **R4** Only after user approval of the exact diff to `/Users/user/.local/bin/claude-atria`, its `exec claude` environment shall include `CLAUDE_CODE_MAX_CONTEXT_TOKENS=256000`, `DISABLE_AUTO_COMPACT=1`, and `ANJIR_CLAUDE_COMMAND=/Users/user/.local/bin/claude-atria`. Its endpoint, key-loading behavior, and Atria model-selection exports shall otherwise remain unchanged. No shared `~/.claude/settings.json`, repository `.claude` setting, or non-Atria launcher may change.

- **R5** An Atria PM's `anjir refresh` successor shall use the non-empty launcher command in `ANJIR_CLAUDE_COMMAND`. If it is absent or empty, it shall use literal `claude`. `refresh_main` shall pass it through `_start_relay` and `refresh-relay --launch-command` to `relay_main`. `relay_main` shall give it to `_offer_launch`, which shell-quotes the executable before existing model, permission-mode, and prompt arguments. The parser-to-relay CLI arm is part of this plumbing. When a launcher command is declared, `anjir refresh --model X` shall resolve the current model by the existing `refresh_main` sender-transcript path, with its session-row fallback. It shall refuse with exit 2 if that current model is unknown or if `X` is not exactly equal to it. An unknown current model shall print exactly `refresh: current model unknown while ANJIR_CLAUDE_COMMAND is set; use anjir wrap and anjir handover`. A mismatch shall print exactly `refresh: --model X does not match current model <current> while ANJIR_CLAUDE_COMMAND is set; use anjir wrap and anjir handover`. Either refusal shall make no offer or relay. The optional launch command is not a stored handover field.

- **R6** Every Claude-harness seat command launched from an Atria PM through `anjir seat-run` shall explicitly set or clear every variable set by the launcher's `exec claude` line. It shall not rely on inheritance. As of this slice the complete eleven-name set is `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`, `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_MODEL`, `CLAUDE_CODE_SUBAGENT_MODEL`, `CLAUDE_CODE_MAX_CONTEXT_TOKENS`, `DISABLE_AUTO_COMPACT`, and `ANJIR_CLAUDE_COMMAND`. `docs/process.md` §2.11 and `roster.example.toml` shall state the common model-neutral delegation rule. Only §2.11 names Atria and this environment rule.

- **R8** After implementation, QA shall record separate real-Atria checks on the built tree in `.devrun/px5/facts/`. QA shall set `ANJIR_DB` to a scratch database with its own `roster.toml` beside it. QA shall export that `ANJIR_DB` in the pane shell. The three R4 variables shall not be exported in the pane shell. The relay inherits that database. The live PM seat shall not move. Each comparison reads both operands in the same QA turn.
  - **R8a.1:** Number `anjir_used` is the numerator in the `anjir context` stdout line.
  - **R8a.2:** Number `status_used` is the status-line percentage, its only place, multiplied by 256,000 and divided by 100. `/context` and the transcript are not operands.
  - **R8a.3:** Derived number `abs(anjir_used - status_used)` has limit `<= 5120`. Unavailable or non-numeric operands, or a value above 5120, are `blocking:`.
  - **R8b.1:** Number `before_used` is the sum of the three usage fields of the last real-model main-chain assistant usage record that precedes the record holding the `anjir refresh` tool call and has a message id different from that record's.
  - **R8b.2:** Number `after_used` is the same sum from the sender transcript's last real-model main-chain assistant usage record before `/exit`.
  - **R8b.3:** The two records shall have distinct message ids. Derived refresh cost `after_used - before_used` has limit `0 <= cost <= 17586`. Missing or non-numeric records, a negative cost, or a cost above 17586 are `blocking:`.
  - **R8b.4:** State `handovers.state` for that offer is read from anjir's own handover record and equals `accepted`. Any other state is `blocking:`. This check assumes the existing 300-second acceptance wait (`anjirlib/core/refresh.py:240-249`).
  - **R8c:** In the same isolated QA session, after the R8b refresh, QA shall read the successor's `claude` process environment with `ps eww`. It shall record one entry per variable: `ANJIR_DB` equal to the scratch path, `CLAUDE_CODE_MAX_CONTEXT_TOKENS=256000`, `DISABLE_AUTO_COMPACT=1`, and `ANJIR_CLAUDE_COMMAND` equal to the R4 launcher path. A missing variable or any other value is `blocking:`.

- **R9** `tests/test_context.py` shall add exactly two test methods. `TestContext.test_atria_limits_measurement_context_and_api_error_fallback` shall cover both mapping entries, Atria measurement and denominator, unmapped model, all-skipped result `"no main-chain usage record"`, terminal synthetic/API-error fallback, selected empty-string `"transcript unreadable"`, and retained non-string `"transcript unreadable"`. `TestPmRefreshGate.test_atria_79_80_and_opus_49_50_boundaries` shall cover both threshold pairs. It shall modify `TestGateCli.test_gate_pm_context_refusal_exits_ten_on_stderr` to use an Atria-80% fixture while preserving protocol-first stderr order and exit 10. `tests/test_refresh.py` shall modify `TestRefreshMain.test_c7_success_writes_handoff_offer_and_starts_relay` for launch-command relay argv, empty-value fallback, unknown-current-model refusal, and the mismatching `--model` refusal with no side effects. It shall modify `TestRelay.test_c10_relay_happy_path_and_early_stops` and its `TestRelay.relay` helper for a launcher fixture path containing a space, shell-quoted typing, literal-`claude` fallback, and the CLI `refresh-relay` arm. The suite count is 715: the 713-test baseline plus exactly two new methods.

- **R10** PX5 is a minor release because it adds model-aware PM gating and Atria successor launch behavior. The PM selects the next SemVer minor value and invokes `scripts/release.sh VERSION PX5`. The tool, not handwritten release edits, updates its declared records.

## Acceptance criteria

- **AC1** (R1, R9) `TestContext.test_atria_limits_measurement_context_and_api_error_fallback` proves both mapping entries, the Atria `(used, 256000, "Atria-Dawn-Preview")` measurement, the denominator, unmapped result, `"no main-chain usage record"` for all skipped records, fallback past a terminal synthetic/API-error record with top-level `isApiErrorMessage`, and selected empty-string and non-string `"transcript unreadable"`. The unchanged `TestContext.test_measure_context_reasons_and_home_override` still proves selected non-string model returns `"transcript unreadable"`.

- **AC2** (R2, R9) `TestPmRefreshGate.test_atria_79_80_and_opus_49_50_boundaries` proves Atria 79% permit and 80% refusal, plus Opus 49% permit and 50% refusal. Existing Claude-only named-PM and unavailable fail-open coverage remains green.

- **AC3** (R2, R9) The changed `TestGateCli.test_gate_pm_context_refusal_exits_ten_on_stderr` proves Atria 80% returns 10, writes gate lines only to stderr, and places the `protocol.gate` line before the PM line.

- **AC4** (R3, R6) `docs/process.md` §2.11 contains both threshold pairs, retained refresh obligations, the model-neutral delegation rule, Atria's built-in-subagent prohibition, manual-launcher rule, both verbatim full-window signs, their one `/rewind` then `anjir refresh` response with no `/compact` or `/clear`, the statement that `/rewind`'s effect on files is unverified, the full-window (not model-access-fault) interpretation of `model_not_found` after the model answered regardless of displayed percentage, the last-accepted-request source of that percentage, the `anjir context` percentage-source rule, and all eleven R6 names. `TestRosterExample.test_example_roster_has_nine_seats_with_profiles` remains green while the example profile is model-neutral.

- **AC5** (R4) Before any external launcher change, the PM records the approved launcher diff and before/after inspection. The record shows exactly the three R4 exports on `exec claude`, unchanged other launcher exports, unchanged shared settings, unchanged repository settings, unchanged non-Atria launchers, and unchanged unapproved live roster.

- **AC6** (R5, R9) The changed `TestRefreshMain.test_c7_success_writes_handoff_offer_and_starts_relay` proves `--launch-command` reaches the relay CLI, an empty value is absent, an unknown current model refuses with exit 2, R5's exact unknown-current text, and no side effects, and a mismatching `--model` refuses with R5's exact text and no side effects. The changed `TestRelay.test_c10_relay_happy_path_and_early_stops` proves a space-containing launcher path is shell-quoted, the CLI relay arm passes it through, and absence types literal `claude`. Normal handover remains literal `claude`.

- **AC8** (R4, R5, R8) QA's fact record names the isolated database and roster. It states that `ANJIR_DB` is exported in the pane shell and the three R4 variables are not. It contains separate R8a.1-R8a.3, R8b.1-R8b.4, and R8c entries. It names the status line as the only `status_used` place, its multiplication by 256,000 and division by 100, the last real-model main-chain assistant usage record that precedes the `anjir refresh` tool-call record and has a message id different from that record's, the last real-model main-chain assistant usage record before `/exit`, both arithmetic expressions, both limits, the two distinct sender-transcript message ids, `handovers.state`, `accepted`, the successor `claude` process read by `ps eww`, and one entry for `ANJIR_DB` equal to the scratch path plus each required R4 variable/value. Any missing variable, another value, or other outcome is literally `blocking:` and QA does not pass.

- **AC9** (R9, R10) The fresh-clone `scripts/gate.sh` release report states `Ran 715 tests` and `OK` under `python3`. The separately recorded `python3.12 -m unittest discover -s tests -t tests < /dev/null` report states `Ran 715 tests` and `OK`. Release is exactly one PM-selected SemVer minor step through `scripts/release.sh VERSION PX5`.

## Open questions

- **Unresolved — external approval:** The exact launcher and live-roster diffs have not received user approval. R4 preserves both files until approval. The PM shall ask the user to approve the launcher diff before QA, because R5 and R8c can pass only after that diff is applied.
- **Unresolved — Atria QA quota:** The spike approval covered one real Atria test session only. The PM shall ask the user to approve the real Atria QA sessions before QA uses the user's quota.
- **Unresolved — refresh cost:** The spike did not measure the token cost of one `anjir refresh` in an Atria session. R8b measures it on the built tree against the 17,586-token observed buffer. No other fallback behavior is authorized.
- **Unresolved — real refusal point:** The spike did not measure the exact refusal point between 222,386 and about 226,400. The latter is an approximate refused request with no usage record. The configured 256,000 window remains the user's decision.
- **Unresolved — `/rewind` file effect:** The spike verified that `/rewind` restores a working conversation. It did not verify what `/rewind` does to files.

## Change log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1 | Initial specification from approved PX5 design note | All | `docs/intent/px5.md`; verified code facts cited above; `.devrun/px5/facts/gate-0f99203ad4db-1.txt` |
| 2 | BA-1 | R5, AC6 | Example profile is model-neutral; Atria-only rule is in §2.11; `tests/test_roster.py:390-404`. |
| 2 | BA-2 | Outcome, R1-R3, R7, AC7 | User chose 80/90; 51,200/25,600 headroom and 18,833 observed growth in `.devrun/px5/facts/pm-growth.md`; R7 retains runtime check. |
| 2 | BA-3 | R7, AC7, Open questions | Check moved before plan approval; three unknowns plus `anjir context`/Claude Code comparison have named observables. |
| 2 | BA-4 | R3, AC4 | Removed unsupported unavailable-model handover rule; `docs/intent/px5.md` and `docs/decisions.md:193` have no such decision. |
| 2 | BA-5 | R6, AC1-AC3, AC8 | Two named new tests plus named modified existing CLI test, producing 714 from 712 baseline. |
| 2 | BA-6 | Facts, AC8 | `scripts/gate.sh:83-89` is python3 only; `python3.12` is a separately recorded PM run. |
| 2 | BA-7 | Invariants, R5, AC6 | `anjirlib/core/seat_recorder.py:85-87` inherits environment; explicit Claude-harness child command rule added. |
| 2 | BA-8 | R4, AC5 | Criterion checks user `~/.claude/settings.json` before/after, not only repository `.claude`. |
| 2 | BA-9 | R1, AC1 | Complete limits mapping and stale-docstring assertions replace unverifiable “one source” claim. |
| 2 | BA-10 | Boundaries, R4, AC5, Open questions | Live `~/.anjir/roster.toml` is recognized; exact-diff user approval gates it. |
| 2 | BA-11 | R5, AC6 | `docs/process.md` §2.11 is explicitly named in profile/rule criteria. |
| 3 | BA-2.1 | Outcome, R7-R8, AC7-AC8 | PM design review: pre-plan raw used-token check and post-implementation `anjir context` check, each with 5,120 tolerance; `docs/decisions.md` last two PX5 rows; `context.py:103-110`. |
| 3 | BA-2.2 | Outcome, Ownership, R5, R9, AC6 | PM selected launcher-declared command with `claude` fallback; `handover.py:101-109`, `refresh.py:184-250,281-294`; existing refresh tests named in AC6. |
| 3 | BA-2.3 | Outcome, Boundaries, R1, R9, AC1 | PM puts API-error terminal record handling in scope; current selector is `context.py:43-73`, measurement is `:84-110`. |
| 3 | BA-2.4 | R4, R7, AC5 | PM-selected approved-copy restoration and inspection before pre-plan check; `docs/intent/px5.md:43-47`. |
| 3 | BA-2.5 | Outcome, R8, AC8, Open questions | Refresh cost is a post-implementation observable against 25,600; `.devrun/px5/facts/pm-growth.md:11`. |
| 3 | BA-2.6 | Outcome, R6, AC4 | One all-Claude-harness scope and complete inherited variable list; `seat_recorder.py:83-89`; BA-2 lines 48-51. |
| 4 | BA-3.1 | Outcome, R8, AC8 | Sender-only cost is `after_used - before_used`, bounded `0..25600`; success is `handovers.state == accepted`; `docs/decisions.md:197`, `refresh.py:240-249`. |
| 4 | BA-3.2 | R6, AC4 | Complete eleven-name set now includes `ANTHROPIC_API_KEY`; `docs/decisions.md:198`, `docs/intent/px5.md:47`. |
| 4 | BA-3.3 | R1, R9, AC1 | All-skipped result is `no main-chain usage record`; selected non-string model remains `transcript unreadable`; `context.py:71-72,99-104`, `tests/test_context.py:270-278`. |
| 4 | BA-3.4 | R5, R9, AC6 | Declared-launcher session refuses mismatching `--model` and directs manual handover; current precedence is `refresh.py:270-278,335-367`, PM decision `docs/decisions.md:198`. |
| 4 | BA-3.5 | R5, R9, AC6 | Space-path quoting, CLI parser-to-relay wiring, and empty-value fallback are testable; changed tests named; `main.py:461-468,655-671`, `tests/test_refresh.py:328-332,347-360,412-417,555-592`. |
| 4 | BA-3.6 | Ownership, R3, AC4 | Manual Atria PM successor uses launcher; `docs/decisions.md:198`, current bare launch `handover.py:101-109`. |
| 4 | BA-3.7 | Outcome, Verified code facts, Ownership, R7, R8, AC7, AC8, Open questions | Every observable is one named-place number/state; R7b uses transcript fields, while only auto-compact and displayed-used diagnostics remain open; R7e records terminal output as fact and blocks only for missing/ambiguous stop output; restored slice boundary; `seat_recorder.py:83-85`, `tests/test_roster.py:395-404`, second design review `docs/decisions.md:197`. |
| 5 | Threshold decision | Outcome, R1-R3, R9, AC1-AC4, AC9 | User set 70% refresh (179,200) and 80% refusal (204,800); `docs/intent/px5.md:90-96`; `docs/decisions.md:218`. |
| 5 | Spike record | Outcome, R3, R8, AC4, AC8, Open questions | Measured facts replace the pre-plan procedure; only `/rewind` recovered the stuck session; the status line was the percentage reference; `ps eww` supplied the launcher-variable observation; `pm-spike-atria.md:17-42` and captures named in the outcome. |
| 5 | BA-4.1 | R7 and AC7 deleted | The third design review selected a spike before rev. 5. The spike measured 222,386, did not reach 230,400, and recorded the approximate refusal; `docs/decisions.md:213,217`; `.devrun/px5/facts/pm-spike-atria.md:30-42`. |
| 5 | BA-4.2 | R8, AC8, R4-R5 traceability, Ownership | QA uses `ANJIR_DB` with a scratch database and adjacent roster, so the live PM seat does not move, and reads the successor `claude` environment with `ps eww` after refresh; `docs/decisions.md:213`; `pm-spike-atria.md:17`; `anjirlib/core/db.py:58-60`, `anjirlib/core/roster.py:20-22`, `anjirlib/core/refresh.py:281-289`. |
| 5 | BA-4.3 | R1, AC1 | One skip rule now skips only API-error records or string models beginning `<`; an empty string is selected and unreadable; `docs/decisions.md:214`. |
| 5 | BA-4.4 | R5, AC6 | R5 now names exit 2, the existing sender-model resolution and fallback, unknown-current refusal, and exact equality; `docs/decisions.md:214`; `anjirlib/core/refresh.py:270-278,335-337`. |
| 5 | BA-4.5 | R7 and AC7 deleted | The launcher-export observation moved into the completed spike; no deleted pre-plan requirement was patched; `.devrun/px5/facts/pm-spike-atria.md:17`. |
| 5 | BA-4.6 | R7 and AC7 deleted | The compact-summary marker and diagnostics moved into the completed spike; no deleted pre-plan requirement was patched; `.devrun/px5/facts/pm-spike-atria.md:20-24`. |
| 5 | BA-4.7 | R7 and AC7 deleted; R8, AC8 | The pre-plan record-choice concern is deleted. QA now names distinct sender records and same-turn reads; `docs/decisions.md:214`. |
| 5 | BA-4.8 | R3, AC4 | R3 states the two-part, model-neutral delegation rule separately from the Atria clause; both full-window signs use `/rewind` then `anjir refresh`, and `anjir context` is the percentage source; `pm-spike-atria.md:21-23,25-33`; `docs/decisions.md:214`; `tests/test_roster.py:395-404`. |
| 5 | BA-4.9 | Verified code facts, AC9 | Rebased fresh-clone baselines replace the old gate citation: `python3` 713/OK and `python3.12` 713/OK; `.devrun/px5/facts/py3-baseline-ed331a72.txt:492-494`; `.devrun/px5/facts/py312-baseline-ed331a72.txt:255-257`. |
| 5 | BA-4.10 | R1 | `refresh_threshold` is declarative, not a gate input. It is the §2.11 refresh-number source until separately consumed; `docs/decisions.md:214`. |
| 5 | Base count | Verified code facts, R9, AC9 | Branch head is rebased on `33a5f0c`; the two pm baselines at `ed331a7` record 713 tests. Two new methods make the expected count 715; `docs/decisions.md:217`; baseline citations above. |
| 6 | BA-5.1 | R8b.1-R8b.3, AC8 | PM fourth design review selects the last real-model assistant usage record by distinct message id, not the preceding record; `docs/decisions.md:220`; `.devrun/px5/facts/ba-5.md`. |
| 6 | BA-5.2 | R8, R8c, AC8 | QA exports scratch `ANJIR_DB` in the pane shell, excludes the three R4 variables there, and records successor `ANJIR_DB`; `docs/decisions.md:220`. |
| 6 | BA-5.3 | Open questions | Launcher-diff and real-Atria-QA quota approvals are unresolved user decisions before QA; `docs/decisions.md:220`. |
| 6 | BA-5.4 | R3, AC4 | `model_not_found` after the model answered is a full-window sign regardless of displayed percentage; `docs/decisions.md:220`. |
| 6 | BA-5.5 | R3, AC4, Open questions | `/rewind` restores the conversation only; its file effect remains unresolved; `docs/decisions.md:220`. |
| 6 | BA-5.6 | R5, AC6 | Unknown current model with a declared launcher refuses with the PM-specified exact text and exit 2; `docs/decisions.md:220`. |
| 6 | BA-5.7 | Outcome | The 17,586 limit is an Atria-growth assumption; both 6,291 Atria and 18,833 Opus PM observations are stated; `docs/decisions.md:220`; `.devrun/px5/facts/pm-growth.md:7-11`. |
| 6 | BA-5.8 | R1 | `isApiErrorMessage` is explicitly a top-level record field; `docs/decisions.md:220`; `.devrun/px5/facts/ba-5.md`. |
| 6 | BA-5.9 | Verified spike facts | The spec distinguishes 266 records at the spike from 269 at BA round 5; all three marker counts remain zero; `docs/decisions.md:220`; `.devrun/px5/facts/ba-5.md`. |
| 7 | BA-6.1 | R8b.1, AC8 | PM fifth design review makes differing message id part of the one-sentence record selector; `docs/decisions.md:222`; `.devrun/px5/facts/ba-6.md`. |
| 7 | BA-6.2 | R3, AC4 | PM fifth design review removes the unsupported conversation-only claim and states that `/rewind`'s file effect is unverified; `docs/decisions.md:222`; `.devrun/px5/facts/ba-6.md`. |
