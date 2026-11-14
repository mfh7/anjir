# LANE-PRUNE implementation plan — unusable lanes disappear; PM refuses a dead Claude account

Revision: 2; source HEAD: `d4ad0b0` (branch `lane-prune`; plan revision 1 and plan review 2; spec reviews 1-2, spec `OK`; no implementation).
Spec: `docs/specs/2026-11-07-anjir-lane-prune-design.md` revision 2, SHA-256 `8d1472fef4f979f69e3b12d49bb9897d935eb3183453709099107959ca93d8ca` (prefix `8d1472fef4f9` as recorded with spec review 2 `OK`, `docs/reviews/lane-prune-spec-review-2.md`). Design note: `docs/intent/lane-prune.md`, SHA-256 prefix `dff5434657bc`.
Author: plan-writer seat, `claude-opus-5-5` (standing substitute for gpt-6.1-sol, out of quota until 2026-11-08 08:51 WIB).
Superpowers: 6.4.2 `writing-plans`, pinned path `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`, read from the copy `.devrun/lane-prune/facts/superpowers-6.4.2/writing-plans/SKILL.md`, with the anjir exceptions of `docs/process.md` §2.12 (path `docs/plans/`; no questions, open points in the revision log; no git write by the seat; no execution-method question).
Release: two minor releases, each one SemVer step over the latest tag at its time, chosen by the pm (spec "Version class", "Delivery parts"); part A 0.38.0 while `v0.37.0` is the latest tag (`pyproject.toml:3` `version = "0.37.0"`, `plan-facts.txt`).

Execution: anjir developer seat, one task per run; stop; the pm commits (docs/process.md §2.4). Not subagent-driven-development, not executing-plans.

Rules: docs/process.md §2.2, §2.3, §2.4, §2.5, §2.6, §2.8, §2.10, §2.11, §2.12, §2.13, §2.15, §2.16, §2.24, with §2.23 prevailing.

Code facts: every `file:line` below comes from `.devrun/lane-prune/facts/plan-facts.txt` (each command above its output) or from the spec's fact files under `.devrun/lane-prune/facts/`.

## Revision log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1 | Initial plan from spec revision 2; spec review 2 finding 1 (AC15's part-B-token `rg` also covers `scripts/quota`) closed as Task 4 step 6; finding 2 (header summary) needs no plan step | all | `docs/reviews/lane-prune-spec-review-2.md` findings 1-2; `plan-facts.txt` |
| 2 | Plan review 2: finding 1 (`close-now`) adds `ReadAtCase`'s two claude tests to Task 2's R18 fake list; findings 2-4 (`follow-when-used`) each applied as one line; finding 5 (open points 1-3) accepted, no change; no test count changes | Task 1 `test_reason_never_holds_the_token`; Task 2 "Existing tests get a usable fake"; Task 8 `test_main_runs_no_sudo_or_omniroute_command`; Task 10 `test_vps_sources_charge_by_remote_hash_over_plain_ssh` | `.devrun/lane-prune/facts/plan-review-2.md` findings 1-5; `tests/test_capacity_machine.py:222`, `:235`, `:247`, `:262`; `scripts/atria-usage.py:24-27`, `:29`, `:72`, `:245-246`, `:252-255`, `:287-290`; `scripts/quota_lib.py:343` |

Open points (no spec text changed; for the pm and the plan reviewer):

1. AC15/AC16 say "with the network blocked by the existing test support". `tests/support.py` imports `urllib` but patches no opener, socket or resolver (`plan-facts.txt`, `tests/support.py:3`); its per-test isolation is the temporary `HOME` (`tests/support.py:408`, `:423`). This plan meets I5 by the R18 seams only: every new test injects a fake reader, opener, sleep or ssh, and every existing test named in Tasks 2-4 gets a usable fake. No network block is added (no new mechanism).
2. AC10's case `launch(["claude", ...])` with `CLAUDE_CONFIG_DIR=<HOME>/.claude-b` cannot reach the guard in production: `validate_pm_harness` (`pm_launcher.py:152`) refuses any non-empty `CLAUDE_CONFIG_DIR` with code 2 first (`seat_sandbox.py:549-551`, `HARNESS_HOME_ENV` `:58-59`). R11 places the guard after `validate_pm_harness`, so Task 4's test patches `seat_sandbox.validate_pm_harness` to return `"claude"` for that one case (pattern `tests/test_seat_runner.py:1804`). Production behaviour is still a code-2 refusal with nothing started.
3. `remaining` for a non-exact or not-usable Atria entry is `null` (R2 allows int or null); only an `exact: true` entry carries an int. Plan choice, recorded for review.

## Baseline and gates

Baseline: pm gate run 3 on `a58d592`, `.devrun/lane-prune/facts/gate-a58d5921acdd-3.txt`: `Ran 2234 tests` (`:960`), `OK: 15 frozen items byte-identical to e0129c1` (`:1240`), `RESULT: pass` (`:1242`), with a short caller TMPDIR (`:8`). No product change since: `git diff --stat a58d592 HEAD -- anjirlib scripts tests anjir.py pyproject.toml` is empty (`plan-facts.txt`). This seat did not run the suite.

Expected discovered counts (each new test method counted once; Task 8 deletes one method):

| After | New methods | Expected `Ran` |
| --- | --- | --- |
| Task 1 | 17 | 2251 |
| Task 2 | 6 | 2257 |
| Task 3 | 4 | 2261 |
| Task 4 (end of part A) | 9 | **2270** |
| Task 5 | 10 | 2280 |
| Task 6 | 6 | 2286 |
| Task 7 | 8 | 2294 |
| Task 8 | +2, −1 | 2295 |
| Task 9 | 5 | 2300 |
| Task 10 (end of part B) | 4 | **2304** |

Shorthand: `U FILE...` runs, for each file, `python3 -m unittest discover -s tests -t tests -p FILE`. Full suite: `python3 -m unittest discover -s tests -t tests` with a short TMPDIR (run 2's three `test_pi_pid_namespace` failures were the TMPDIR length, `pm-answers-spec-1.md:52`). Each task ends with its `U` files green and the full suite green at the count above.

Gates (§2.16): the pm runs `sh scripts/gate.sh lane-prune SCRATCH REF EXPECTED_TESTS` after the last task commit of each part before its first-pass review (2270 for part A, 2304 for part B), after every review or QA fix commit (with the count then current), and before asking the user to merge. The §2.4 host gate runs before each task commit and §2.6 containment after every seat run.

Re-run before the first task (§2.3(d)): the pm re-runs `plan-facts.txt`'s commands on the task's base and one dry run of Task 1's tests against current code.

## Global Constraints

Copied verbatim from the spec:

- I1. A lane or key leaves an output only on a definite answer: (a) a Claude profile `200` whose subscription is not active (R1); (b) an Atria `401` with code `invalid_api_key`; (c) an Atria key exhausted as defined in R6. Every other answer (network, timeout, 5xx, a 429 without the quota code, an unparsable or incomplete body) keeps the last known state and never removes anything (note "Error handling").
- I2. Harness fit is advisory: it never removes a row (note component 1, fifth bullet).
- I3. The human output of `capacity.sh` is unchanged: it is frozen (`docs/specs/2026-10-18-quota-lib-design.md` §6 "Mode manusia: dibekukan (putusan user 2026-10-18)", `rg -n '§6|dibekukan'` in `rg-quota-lib-spec-freeze.txt`; pinned by `tests/test_capacity_human.py`), and it reads account a only: `human_fetchers().claude` calls `claude_usage_data()` with no config dir (`scripts/quota_lib.py:1185-1188`).
- I4. No key, token or secret is printed, logged, or written outside the files that already hold it; the Atria key value is never moved (note component 4, "Error handling").
- I5. No test reaches the network, the macOS Keychain, the real `~/.anjir`, the real `atria-keys.jsonl` or a real ssh host.
- Answers are cached in one JSON file `<HOME>/.anjir/lane-liveness.json` (HOME read at call time), one entry per lane key (`claude:a`, `claude:b`, `atria:<n>`) holding `usable` (bool), `reason` (string), `checked_at` (epoch seconds) and, for Atria, `remaining` (int or null) and `exact` (bool). An entry younger than 21,600 s (6 hours, pm choice) is used without a new check (R2).
- `POST https://api.atria-asi.ai/v1/messages`, headers `x-api-key: <key>`, `anthropic-version: 2023-06-01` and `content-type: application/json`, body `{"model": "Atria-Dawn", "max_tokens": <n>, "messages": [{"role": "user", "content": "Reply with one word: ok"}]}` with the probed `max_tokens` as `<n>`. No `Authorization` header is sent. (R5)
- Step 1 probes `max_tokens: 1` ... Step 2 probes `max_tokens: 65536` ... until they differ by at most 256 tokens ... A full measurement is at most 10 requests. (R6)
- Requests go one at a time, across all keys, at least 1.5 s apart ... When a 200 carries `x-rpm-remaining: 0`, the probe waits 60 s before its next request. (R7)
- `"quota_exhausted_at": "<ISO8601 UTC Z>"` (R9)
- `pm-launch: Claude account <a|b> is not usable: <reason> (checked <ISO8601 UTC Z>); nothing was started` (R11)
- `refresh: Claude account <a|b> is not usable: <reason> (checked <ISO8601 UTC Z>); nothing was sent; start the successor on a usable account` (R12)
- Part A builds, tests and releases with no part B code: it changes neither `scripts/atria-usage.py` nor the Atria lane of `scripts/quota`, holds no Atria request, probe, key-list or mark code, and no part A test imports or fakes part B code (AC15). Part B starts from part A's release tag.

Plan-level constraints:

- Each new test sets `HOME` to a `tempfile.mkdtemp(dir=os.environ["TMPDIR"])` directory and restores it (pattern `tests/test_capacity_machine.py:333-340`); no test opens the real `~/.anjir`, the real key list or a real ssh host.
- Every labelled brief ends by telling the seat to print `OK` or `blocked: <reason>` as its final line (§2.24).
- Each task ends with: stop; the pm commits.

# Part A — Claude accounts

## Task 1 — Claude liveness rule and liveness cache

Requirements: R1, R2, R18

Stack: python
Tier: high

High: a wrong rule or a lost cache entry removes a usable account or refuses a PM with nothing visibly failing (tier rule 1).

**Interfaces:**

- Files: `scripts/quota_lib.py` (new functions after `claude_profile_data`, `quota_lib.py:343-358`); new `tests/test_lane_liveness.py` (`from scripts import quota_lib`, in-process only).
- Produces:
  - `LIVENESS_TTL = 21600`
  - `liveness_path() -> str`: `os.path.join(os.path.expanduser("~"), ".anjir", "lane-liveness.json")`, evaluated per call.
  - `classify_claude_profile(payload) -> dict | None`: R1. `{"usable": False, "reason": "subscription_status=<s> billing_type=<b>"}` (the ` billing_type=<b>` part only when `organization.billing_type` is a string), `{"usable": True, "reason": ""}`, or `None` (no definite answer). Status must be `str`, both flags `bool` (`isinstance(x, bool)`), read from `payload["organization"]` and `payload["account"]` (`quota_lib.py:315-323`).
  - `claude_verdict(reader, config_dir) -> dict | None`: `classify_claude_profile(reader(config_dir))`; any `Exception` from the reader gives `None`.
  - `read_liveness(path=None) -> dict`: the file's top-level object; a missing, unreadable, non-object or invalid JSON file gives `{}`.
  - `write_liveness_entry(key, entry, path=None) -> None`: re-reads the file, sets one key, keeps every other key, writes a `tempfile.mkstemp` file in the same directory (directory made with `os.makedirs(..., exist_ok=True)`), then `os.replace(tmp, path)`; any `OSError` removes the temporary file and returns.
  - `claude_liveness(account, config_dir, *, reader=None, clock=None, path=None, fresh=False) -> dict`: key `f"claude:{account}"`; `reader` defaults to the module's `claude_profile_data` looked up at call time, `clock` to `time.time`, `path` to `liveness_path()`. A cache entry is valid when `usable` is a bool and `checked_at` a number. Without `fresh`, a valid entry with `clock() - checked_at < LIVENESS_TTL` is returned without calling the reader. Otherwise `claude_verdict`; a definite verdict is stored as `{**verdict, "checked_at": int(clock())}` and returned; no verdict returns the valid entry, else `{"usable": True, "reason": "", "checked_at": None}`. `fresh=True` (the guard, R11) always calls the reader first.

**Review Focus:**

- Write the tests first and run `U test_lane_liveness.py` red; then implement; then green.
- AC1 `ClaudeRuleCase` (fake readers only; `A = {"organization": {"subscription_status": "active", "billing_type": "stripe_subscription", "organization_type": "claude_max"}, "account": {"has_claude_max": True, "has_claude_pro": False}}`, `B = {"organization": {"subscription_status": "canceled", "billing_type": "none", "organization_type": "claude_team"}, "account": {"has_claude_max": False, "has_claude_pro": False}}`):
  - `test_recorded_account_b_shape_is_not_usable`: `classify_claude_profile(B) == {"usable": False, "reason": "subscription_status=canceled billing_type=none"}`.
  - `test_recorded_account_a_shape_is_usable`: `classify_claude_profile(A)["usable"] is True`.
  - `test_one_plan_flag_or_active_status_is_usable`: `"canceled"` with `has_claude_max: True`, `"canceled"` with `has_claude_pro: True`, `"active"` with both `False` each give `usable is True`.
  - `test_absent_or_mistyped_fields_give_no_answer`: status absent, `None`, `7`; each flag absent, `"false"`, `0`; `organization` or `account` absent; body `[B]` each give `None` (subTests).
  - `test_reader_failures_give_no_answer`: `claude_verdict` with readers raising `quota_lib.RateLimited("claude profile HTTP 429")`, `RuntimeError("claude profile HTTP 500")`, `urllib.error.URLError("x")`, `TimeoutError()` each give `None`; and with `mock.patch.object(quota_lib, "claude_oauth_token", return_value=None)` the default reader (`claude_profile_data`, which raises before any request, `quota_lib.py:345-347`) gives `None`.
  - `test_reason_never_holds_the_token`: with `claude_oauth_token` patched to `"fake-token-123"` and a fake opener returning `B` injected through the reader, `claude_liveness("b", None, reader=lambda cd: quota_lib.claude_profile_data(cd, opener=fake_opener))` (the `opener` default is bound at definition, `quota_lib.py:343`, so patching `urllib.request.urlopen` does not reach it), `"fake-token-123"` is in no reason and no file byte.
- AC2 `LivenessCacheCase` (temporary `HOME`, clock `lambda: NOW`, a reader that records calls):
  - `test_entry_checked_21599_s_ago_skips_the_reader` / `test_entry_checked_21600_s_ago_calls_the_reader`: pre-written `claude:b` with `checked_at = NOW - 21599` gives zero reader calls; `NOW - 21600` gives one.
  - `test_definite_answer_rewrites_the_entry`: old usable entry, reader returns `B`: the file's `claude:b` is `{"usable": False, "reason": "subscription_status=canceled billing_type=none", "checked_at": NOW}`.
  - `test_no_answer_leaves_the_file_bytes_unchanged`: stale entry, reader raises `URLError`: file bytes equal before and after; result is the old entry.
  - `test_no_file_and_no_answer_is_usable`: no file, reader raises: result `usable is True`, `checked_at is None`, no file created.
  - `test_corrupt_file_reads_as_empty`: file `b"{not json"`: `read_liveness() == {}`, `claude_liveness` returns without raising.
  - `test_unwritable_directory_does_not_raise`: `<HOME>/.anjir` mode `0o500`, reader returns `B`: no exception, no file (skip when `os.geteuid() == 0`).
  - `test_write_goes_through_a_temp_file_and_os_replace`: `mock.patch.object(quota_lib.os, "replace", wraps=os.replace)`: one call whose second argument is `liveness_path()` and whose first is in the same directory.
  - `test_writing_claude_b_keeps_atria_7`: file holds `{"atria:7": {"usable": true, "reason": "", "checked_at": 1, "remaining": 768, "exact": true, "extra": 1}}`; after writing `claude:b`, `read_liveness()["atria:7"]` equals that object.
  - `test_fresh_read_ignores_a_young_entry_and_falls_back_on_no_answer`: `fresh=True` with a young usable entry calls the reader once; with reader raising and a cached not-usable entry it returns that entry.
  - `test_path_follows_home_at_call_time`: two `HOME` values give two `liveness_path()` results under each.
- `U test_lane_liveness.py` green (17 methods); full suite `Ran 2251`, OK. Mutmut per Mutations (a).

Stop; the pm commits.

## Task 2 — `capacity.sh --machine` skips a not-usable Claude account

Requirements: R3, R19, R18

Stack: python
Tier: mid

Mid: follows the per-account failure boundary already in `default_fetchers` (`quota_lib.py:863-873`).

**Interfaces:**

- Files: `scripts/quota_lib.py` `default_fetchers` (`:855`); `tests/test_capacity_machine.py`; `tests/test_quota_lib.py`; `tests/test_preflight.py`.
- Consumes: Task 1 `claude_liveness`.
- `default_fetchers(clock=None, liveness=None)`: inside `claude()`, before `claude_rows(config_dir)` (`:869`), `entry = (liveness or claude_liveness)(account, config_dir, clock=clock)` with `claude_liveness` looked up at call time; `if not entry["usable"]: continue` (no row, no `state=unknown` line). `claude_rows`, `machine_lines(fetchers=...)`, `human_lines`, `human_fetchers` and `main` are unchanged (`machine_exit` already runs over printed lines, `quota_lib.py:1000-1003`). No other liveness request is added to this path (R3 note).
- Existing tests get a usable fake (R18), added in `setUp` as `mock.patch.object(quota_lib, "claude_liveness", USABLE)` with `USABLE = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}`: `DefaultFetchersCase` (`tests/test_quota_lib.py:1265`), `DefaultFetcherParsersCase` (`:1976`), `CredentialsFallbackCorruptFileCase` (`:1604`, the `machine_lines` call at `:1651`), `ClaudePerAccountFailureCase` (`tests/test_capacity_machine.py:372`), `RequiredMeasurementDefaultWiringCase` (`:701`); and `ReadAtCase`'s `test_claude_read_at_is_per_account` (`tests/test_capacity_machine.py:222`) and `test_default_fetchers_judge_claude_a_after_b_completes` (`:247`), each wrapping its `machine_lines` call (`:235`, `:262`) in `mock.patch.object(quota_lib, "claude_liveness", USABLE)` (the class has no HOME setUp; both tests set `HOME` inline; the fake takes no clock tick). Their assertions are unchanged. `TestClaudeMachineNoProfile` (`tests/test_quota.py:367-390`) stays as it is: it drives `claude_rows` and injected fetchers only, which call no profile.

**Review Focus:**

- AC3 new `ClaudeLivenessFilterCase` in `tests/test_capacity_machine.py`: temporary `HOME` with `.claude` and `.claude-b`; `claude_rows` patched to the per-account fake of `install` (`:393-403`); `quota_lib.claude_profile_data` patched to a fake returning `A` for `None` and `B` (or a raise) for `"~/.claude-b"`; `lines = machine_lines(sections=["claude"], clock=lambda: t, fetchers=default_fetchers(clock=lambda: t))`.
  - `test_not_usable_b_prints_only_a_lines_exit_0`: every line has `account=a`; `machine_exit([s for _, s in lines]) == 0`.
  - `test_not_usable_b_with_failing_usage_prints_no_b_line`: `claude_rows` raises for b: no line contains `account=b`.
  - `test_b_returns_when_the_check_answers_usable`: after a not-usable run at `t = NOW`, the fake answers `A` for b and `t = NOW + 21600`: `account=b` lines return.
  - `test_no_answer_and_no_cache_prints_b_as_today`: fake raises `URLError` for b: the b lines equal those of the same run with `liveness=USABLE`.
  - `test_fresh_cache_entry_skips_the_reader`: pre-written `claude:b` `{"usable": false, ..., "checked_at": NOW - 10}`: the fake records no `"~/.claude-b"` call and no `account=b` line appears.
- AC3 / R19 `tests/test_preflight.py`: `test_reader_output_without_account_b_row_refuses_missing_window`: `check, windows = _capacity(_windows("pct", "claude"), lane="claude", account="b")` gives `("fail", [])` and reasons `[("reading", "P2: claude/b/1wk is not decision-grade: missing required window"), ("reading", "P2: claude/b/5h is not decision-grade: missing required window")]` (helpers as `tests/test_preflight.py:630-635`). No PF code changes.
- `U test_capacity_machine.py test_quota_lib.py test_capacity_human.py test_capacity.py test_preflight.py` green; `tests/test_capacity_human.py` and `tests/test_capacity.py` unchanged; full suite `Ran 2257`, OK. Manual rows M2a, M2b.

Stop; the pm commits.

## Task 3 — aiquota hides a not-usable Claude lane

Requirements: R4, R18

Stack: python
Tier: mid

Mid: the tick/render pattern exists (`scripts/quota:383`, `:469-489`); the change is one new signal.

**Interfaces:**

- Files: `scripts/quota`; `tests/test_quota.py`.
- Consumes: Task 1 `claude_liveness`, added to the `from quota_lib import (...)` list (`scripts/quota:7`).
- `class _NotUsable(Exception)` next to `_Waiting` (`scripts/quota:204`).
- `fetch_claude` (`:258`), first statement: `entry = claude_liveness("b" if config_dir else "a", config_dir)` (module global, read at call time); `if not entry["usable"]: raise _NotUsable(entry["reason"])`. The usage and profile code after it is unchanged.
- `lane_tick` (`:469`): a first handler `except _NotUsable:` deletes `state[name]` under `lock` (`state.pop(name, None)`); the `_Waiting` (`:482-485`) and `Exception` (`:486-489`) branches store nothing when `name not in state`. The success branch stores the entry again. `render`, `LANES` and the self-test lane list (`:836`) stay.
- Existing tests: each `_load()` helper of `tests/test_quota.py` (`:73`, `:122`, `:202`, `:400`, `:489`, `:558`, `:611`) adds `mod.claude_liveness = lambda account, config_dir, **kw: {"usable": True, "reason": "", "checked_at": None}` after `exec_module`; assertions unchanged.

**Review Focus:**

- AC4 new `TestClaudeLaneLiveness` (loads `scripts/quota` like `:611-616`; `mod.claude_usage_api` stubbed as at `:620`; `mod.claude_profile_data` stubbed to `A`; `mod.claude_liveness` a fake keyed by `config_dir`; `state = {n: ([], None, None, {}, "") for n in ("Claude", "Claude B")}`):
  - `test_not_usable_lane_has_no_heading_and_no_rows`: a usable tick of `Claude B`, then the fake answers not usable and a second tick: `"Claude B" not in state`; `render(state, now, width=120)` contains no `Claude B` and still contains `Claude`.
  - `test_error_or_waiting_tick_keeps_the_absent_lane_absent`: lane absent, then ticks with `fn` raising `mod._Waiting("x")` and `RuntimeError("x")`: no exception, `"Claude B" not in state`.
  - `test_lane_returns_when_usable_again`: absent lane, fake usable, next tick: `state["Claude B"][0]` has rows and `render` shows `Claude B`.
  - `test_no_answer_keeps_the_lane_as_today`: fake returns `{"usable": True, "reason": "", "checked_at": None}`: the state entry equals the one from the unchanged path.
- `U test_quota.py test_capacity_machine.py` green; `python3 scripts/quota --self-test` prints `ok`; full suite `Ran 2261`, OK. Manual rows M3a-M3c.

Stop; the pm commits.

## Task 4 — PM launch and refresh guard

Requirements: R11, R12, R13, R18

Stack: python
Tier: high

High: it refuses or starts a PM session; a wrong account resolution starts a PM on a dead account or blocks a live one (tier rule 1).

**Interfaces:**

- Files: new `anjirlib/core/account_guard.py`; `anjirlib/core/pm_launcher.py`; `anjirlib/core/refresh.py`; `tests/test_pm_launcher.py`; `tests/test_refresh.py`; `tests/test_seat_runner.py`.
- `account_guard`:
  - `QUOTA_LIB = Path(__file__).resolve().parents[2] / "scripts" / "quota_lib.py"` (as PF locates `capacity.sh`, `preflight.py:198`); `_quota_lib()` loads it once with `importlib.util.spec_from_file_location` and caches the module.
  - `profile_reader(config_dir) -> dict`: `_quota_lib().claude_profile_data(config_dir)`. The test seam: tests patch `account_guard.profile_reader`.
  - `SESSION_SCRIPT = re.compile(r"anjir-pm-claude-.+\.sh")`, matched with `fullmatch` on the basename (`pm_launcher.PM_WRAPPER_CLAUDE = "anjir-pm-claude"`, `pm_launcher.py:36`; file name `<wrapper>-<run id>.sh`, `_session_script` `:65-79`).
  - `account_of(executable, env) -> "a" | "b" | None`: R13 in order: `env.get("CLAUDE_CONFIG_DIR")` non-empty and `os.path.realpath` of it equal to `os.path.realpath(os.path.join(os.path.expanduser("~"), ".claude-b"))` gives `"b"`; else basename `claude-b` gives `"b"`; basename `claude` gives `"a"`; anything else `None`.
  - `refresh_executable(launcher) -> str`: `""` gives `"claude"`; a basename matching `SESSION_SCRIPT` gives the word after `--` of the file's `exec ` line, parsed with `shlex.split` (`_session_script` writes `exec <wrapper> ... -- <executable> "$@"`, `pm_launcher.py:79`); `OSError`, `ValueError`, no `exec ` line or no word after `--` raise `AnjirError(f"refresh: launcher {launcher} cannot be read or parsed; nothing was sent", 2)`; any other launcher is returned as is.
  - `refuse_unusable(account, prefix, tail) -> None`: `entry = _quota_lib().claude_liveness(account, None if account == "a" else "~/.claude-b", reader=profile_reader, fresh=True)` (`profile_reader` read at call time); not usable raises `AnjirError(f"{prefix}: Claude account {account} is not usable: {entry['reason']} (checked {_quota_lib().iso_z(entry['checked_at'])}); {tail}", 2)`.
  - `guard_launch(argv, environment) -> None`: `account_of(argv[0], environment)`; `None` returns; else `refuse_unusable(account, "pm-launch", "nothing was started")`.
  - `guard_refresh(env) -> None`: `account_of(refresh_executable(env.get("ANJIR_CLAUDE_COMMAND") or ""), env)`; `None` returns; else `refuse_unusable(account, "refresh", "nothing was sent; start the successor on a usable account")`.
- `pm_launcher.launch`: `account_guard.guard_launch(argv, environment)` after `validate_pm_harness` and its Pi branch (`pm_launcher.py:152-155`), before `ensure_runner` (`:159`). `anjir pm start` reaches it through `pm_launcher.launch` unchanged (`pm_start.py:215-227`).
- `refresh.refresh_main`: `account_guard.guard_refresh(env)` after model resolution (`refresh.py:404-419`) and immediately before `handoffs._check_handoff` (`:420`), so no handoff (`:440`), offer, relay (`:445`) or `refresh_started` event (`:450`) is written or started on a refusal.
- Existing tests get a usable fake (R18): `PmFixture._patch_all` (`tests/test_pm_launcher.py:487`), `RBase.setUp` (`tests/test_refresh.py:100`) and the patcher list at `tests/test_seat_runner.py:1800-1805` add `mock.patch.object(account_guard, "profile_reader", lambda config_dir: A)`. `tests/test_pm_start.py` patches `pm_launcher.launch` itself (`:48`, `:306`) and needs nothing.

**Review Focus:**

- AC10 new `PmAccountGuardTest(PmFixture)` in `tests/test_pm_launcher.py` (`profile_reader` patched per test; the fixture's patched edges record `ensure_runner`, `_send_registration`, `os.execvpe` in `self.calls`/`self.execs`):
  - `test_claude_b_and_config_dir_b_refuse_before_runner`: reader returns `B`; `self.launch(("claude-b", "--permission-mode", "acceptEdits"))` raises `AnjirError` code 2 whose text matches `^pm-launch: Claude account b is not usable: subscription_status=canceled billing_type=none \(checked \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\); nothing was started$`; no `ensure_runner`, `_send_registration` or exec recorded. Same for `("claude", ...)` with `env` holding `CLAUDE_CONFIG_DIR=<HOME>/.claude-b` and `seat_sandbox.validate_pm_harness` patched to return `"claude"` (open point 2).
  - `test_usable_answer_launches_as_today`: reader returns `A`: one exec recorded, as the existing launch tests assert.
  - `test_no_answer_uses_the_cached_state`: reader raises `URLError`; cached `claude:b` not usable refuses (code 2); cached usable launches; no cache launches.
  - `test_claude_atria_and_pi_call_no_reader`: a recording reader; `claude-atria` and the fixture's Pi argv launch with zero reader calls.
  - `test_reader_called_once_and_no_token_in_refusal`: a usable launch makes exactly one reader call; a reader raising `RuntimeError("HTTP 500 fake-token-123")` with a cached not-usable `claude:b` refuses with text not containing `fake-token-123`.
- AC11 new `TestRefreshAccountGuard(RBase)` in `tests/test_refresh.py` (PM registered and transcript written as the existing launcher-path cases of `TestRefreshMain`, `:576`):
  - `test_not_usable_claude_b_launcher_refuses_and_writes_nothing`: `ANJIR_CLAUDE_COMMAND=/x/claude-b`, reader returns `B`: `self.call(env=...)` raises code 2 matching `^refresh: Claude account b is not usable: subscription_status=canceled billing_type=none \(checked .*Z\); nothing was sent; start the successor on a usable account$`; `self.state()` unchanged (events, handoffs, handovers), no `refresh_started` event, `self.runs == []`.
  - `test_session_script_exec_word_selects_the_account`: `<tmp>/anjir-pm-claude-r-1.sh` holding `exec /h/bin/anjir-pm-claude --project-root /r --worktrees-root /w --model m -- /x/claude-b "$@"` gives `refresh_executable(...) == "/x/claude-b"` and account `b`; `... -- claude "$@"` gives `a`; a script written by the real `pm_launcher._session_script` (with `pm_launcher._anjir_home` patched to a temporary directory) parses back to its executable.
  - `test_unreadable_session_script_refuses_code_2`: a missing `anjir-pm-claude-r-2.sh` and one with no `exec` line each make `refresh_main` raise code 2, with `self.state()` unchanged and zero reader calls.
  - `test_no_launcher_follows_config_dir_else_a_and_claude_atria_is_unguarded`: no launcher and no `CLAUDE_CONFIG_DIR` call the reader with `None`; `CLAUDE_CONFIG_DIR=<HOME>/.claude-b` calls it with `"~/.claude-b"`; `ANJIR_CLAUDE_COMMAND=/x/claude-atria` calls it zero times.
- `U test_pm_launcher.py test_refresh.py test_seat_runner.py test_pm_start.py test_pm_launch_cli_errors.py` green; full suite `Ran 2270`, OK.
- AC15 (part A), recorded under `.devrun/lane-prune/facts/ac15-partA.txt`, each command with its output:
  1. `rg -n 'print\(.*(key|token)|log.*(Authorization|x-api-key)' scripts/quota_lib.py scripts/quota anjirlib/core/account_guard.py` shows no line (the baseline over `scripts/quota_lib.py` and `scripts/quota` is empty, `plan-facts.txt`).
  2. `rg -n 'insufficient_quota|x-api-key|quota_exhausted_at|atria-keys' scripts/quota_lib.py scripts/quota anjirlib/core/account_guard.py` shows no line (spec review 2 finding 1: `scripts/quota` included; baseline empty, `plan-facts.txt`).
  3. `git diff --stat c07cdc5 -- scripts/atria-usage.py tests/test_atria_usage.py` (this plan's source HEAD, before any part A task) shows no change; `rg -n 'fetch_atria|parse_atria|ATRIA_' scripts/quota` lists the same lines as before part A (`:33`, `:324`, `:343`, `:351-353`).
  4. `rg -n 'HOME' tests/test_lane_liveness.py` shows the temporary-`HOME` setUp, and the new classes in `tests/test_capacity_machine.py`, `tests/test_quota.py`, `tests/test_pm_launcher.py`, `tests/test_refresh.py` run under a temporary `HOME` (own setUp or `tests/support.py:408`).
- Mutmut per Mutations (a); manual rows M4a-M4d.

Stop; the pm commits.

## Part A release point

Stop; the pm runs the gate and releases part A. The pm runs `sh scripts/gate.sh lane-prune SCRATCH REF 2270`, the §2.15 review order (first-pass review, code review with the mutmut results, QA) on part A, and AC15's release check `git diff --stat <latest tag> HEAD -- scripts/atria-usage.py tests/test_atria_usage.py` (empty). Before and after the gate the pm compares `ls -l "$HOME/.anjir/lane-liveness.json"` (absent stays absent, an existing file keeps its time), so the suite wrote nothing under the real `HOME`. The release is `sh scripts/release.sh VERSION LANE-PRUNE` with VERSION chosen by the pm (0.38.0 while `v0.37.0` is the latest tag); tag, commit and push are pm steps (§2.10). Part B starts from part A's release tag; the pm re-runs `plan-facts.txt`'s Atria commands on it (§2.3(d)).

# Part B — Atria keys

## Task 5 — Atria probe, binary search and pacing

Requirements: R5, R6, R7, R18

Stack: python
Tier: high

High: it sends paid requests with real keys; a misread answer marks or removes a live key, and a key leak stays hidden (tier rule 1).

**Interfaces:**

- Files: `scripts/quota_lib.py` (new functions after Task 1's); `tests/test_lane_liveness.py`.
- Produces:
  - Constants: `ATRIA_URL = "https://api.atria-asi.ai/v1/messages"`, `ATRIA_MODEL = "Atria-Dawn"`, `ATRIA_PROMPT = "Reply with one word: ok"`, `ATRIA_MAX = 65536`, `ATRIA_TOLERANCE = 256`, `ATRIA_PACE = 1.5`, `ATRIA_RPM_WAIT = 60`.
  - `atria_request(key, max_tokens) -> urllib.request.Request`: method `POST`, headers exactly `x-api-key`, `anthropic-version: 2023-06-01`, `content-type: application/json`; body `json.dumps({"model": ATRIA_MODEL, "max_tokens": max_tokens, "messages": [{"role": "user", "content": ATRIA_PROMPT}]}).encode()`.
  - `atria_answer(key, max_tokens, opener, timeout=15) -> tuple[str | None, dict]`: `"fits"` for 200 with a JSON object body; `"short"` for `HTTPError` 429 whose JSON body has `error.code == "insufficient_quota"`; `"invalid"` for 401 with `error.code == "invalid_api_key"`; `None` otherwise (other code, no body, other status, `URLError`, `TimeoutError`, `OSError`, unparsable body). Second item: the 200 response headers as a lower-cased dict, else `{}`.
  - `class AtriaPacer(clock, sleep, pace=ATRIA_PACE, rpm_wait=ATRIA_RPM_WAIT)`: `wait()` sleeps until `last + gap` (first call no sleep) and records the request time; `after(headers)` sets the next gap to `rpm_wait` when `headers.get("x-rpm-remaining") == "0"`, else `pace`. One pacer is shared by every key of a scan.
  - `atria_measure(key, opener, pacer) -> dict | None`: each probe is `pacer.wait(); answer, headers = atria_answer(...); pacer.after(headers)`. Result `{"usable", "reason", "remaining", "exact"}` or `None`:

```python
first = probe(1)
if first == "short":
    return {"usable": False, "reason": "exhausted", "remaining": None, "exact": False}
if first != "fits":
    return stop(first)            # "invalid" -> {"usable": False, "reason": "invalid", "remaining": None, "exact": False}; None -> None
top = probe(ATRIA_MAX)
if top == "fits":
    return {"usable": True, "reason": "", "remaining": None, "exact": False}
if top != "short":
    return stop(top)
lo, hi = 1, ATRIA_MAX             # largest accepted, smallest refused
while hi - lo > ATRIA_TOLERANCE:
    mid = (lo + hi) // 2
    answer = probe(mid)
    if answer == "fits":
        lo = mid
    elif answer == "short":
        hi = mid
    else:
        return stop(answer)
return {"usable": True, "reason": "", "remaining": lo, "exact": True}
```

**Review Focus:**

- AC5 `AtriaProbeCase` (fake opener with quota Q: records every `Request`; 200 with body `{"usage": {"output_tokens": 16}}` when `max_tokens <= Q`, else `HTTPError` 429 with body `{"error":{"message":"Token quota exhausted.","type":"atria_api_error","code":"insufficient_quota"}}`; fake key `"atr_fake_key_1"`; pacer with fake clock and sleep):
  - `test_every_request_is_the_measured_request`: each request has `get_method() == "POST"`, `full_url == ATRIA_URL`, header `X-api-key` equal to the fake key, `Anthropic-version` `2023-06-01`, `Content-type` `application/json`, no `Authorization` header, body with `model == "Atria-Dawn"`, the probed `max_tokens` and `messages == [{"role": "user", "content": "Reply with one word: ok"}]`.
  - `test_q0_is_exhausted_after_one_request`: Q = 0 gives `usable False`, `reason "exhausted"`, 1 request.
  - `test_q9728_is_exact_within_256_in_at_most_10_requests`: Q = 9728 gives `exact True`, `9728 - 256 < remaining <= 9728`, at most 10 requests.
  - `test_q100000_is_not_exact_after_two_requests`: `exact False`, `usable True`, 2 requests.
  - `test_non_definite_answers_stop_and_keep_the_entry`: at step 1, step 2 and a search step, a 429 with body `{"error":{"code":"rate_limit"}}`, a 429 without body, a 500, `URLError`, `TimeoutError` and a 200 with body `"<html>"` each give `None` and stop (no further request).
  - `test_invalid_key_answer_stops_and_is_definite`: a 401 with `{"error":{"code":"invalid_api_key"}}` at any step gives `{"usable": False, "reason": "invalid", ...}` and stops; a 401 with `{"error":{"code":"other"}}` gives `None`.
  - `test_key_never_leaves_the_header`: the fake key is absent from every request body, every result, `str()` of every result, and captured stdout and stderr.
- AC6 `AtriaPacingCase`:
  - `test_requests_across_two_keys_are_1_5_s_apart`: two `atria_measure` calls with one pacer: consecutive request times differ by `>= 1.5`.
  - `test_rpm_remaining_zero_waits_60_s`: a 200 with header `x-rpm-remaining: 0` makes the next `sleep` total 60.
  - `test_fifty_key_scan_at_q9728_is_at_most_500_requests`: 50 keys at Q = 9728: total requests `<= 500`.
- `U test_lane_liveness.py` green; full suite `Ran 2280`, OK. Mutmut per Mutations (a).

Stop; the pm commits.

## Task 6 — Key list mark and the Atria cache entry

Requirements: R9, R2, R18

Stack: python
Tier: high

High: it rewrites the file that holds every key value; a wrong rewrite damages or leaks keys (tier rule 1).

**Interfaces:**

- Files: `scripts/quota_lib.py`; `tests/test_lane_liveness.py`.
- Consumes: Task 1 `read_liveness`, `write_liveness_entry`, `iso_z` (`quota_lib.py:88`); Task 5 `atria_measure`.
- Produces:
  - `ATRIA_KEYLIST = "~/VSCode/omniroute/misc/atria-keys.jsonl"`, `MARK_FIELD = "quota_exhausted_at"`.
  - `atria_keys(path=None) -> list[dict] | None`: one `{"n": int, "key": str, "marked": bool}` per row in file order; a missing or unparsable file gives `None`. `path` defaults to `os.path.expanduser(ATRIA_KEYLIST)` at call time.
  - `atria_mark(n, exhausted, now, path=None) -> None`: text edit of the one row whose parsed `n` matches, so other rows stay byte-identical and an unmark restores the row's bytes:

```python
# add (row has no MARK_FIELD): insert before the row's last "}"
i = raw.rindex("}"); raw = raw[:i] + f', "{MARK_FIELD}": "{iso_z(now)}"' + raw[i:]
# remove: drop exactly what add inserted
raw = re.sub(r', "quota_exhausted_at": "[^"]*"', "", raw, count=1)
```

    Lines are read with `splitlines(keepends=True)`; nothing is written when no byte changes, the file is missing or a row does not parse. The write is a `tempfile.mkstemp` file in the same directory, `os.fchmod` to the old file's `stat.S_IMODE` mode, then `os.replace`.
  - `atria_check(n, key, *, pacer, opener=urllib.request.urlopen, clock=time.time, cache_path=None, keylist_path=None) -> dict | None`: `result = atria_measure(key, opener, pacer)`; `None` writes nothing. Otherwise `write_liveness_entry(f"atria:{n}", {**result, "checked_at": int(clock())}, cache_path)`; `reason == "exhausted"` calls `atria_mark(n, True, ...)`; `usable` true (step 1 fitted) calls `atria_mark(n, False, ...)`; `reason == "invalid"` changes no mark. No key value is printed, logged or put in an entry.

**Review Focus:**

- AC8 `AtriaMarkCase` (temporary three-row `atria-keys.jsonl`, mode `0o600`, rows `{"n": 1, "file_line": 4, "slot": "s1", "sha16": "aa", "key": "atr_fake_1"}` and so on):
  - `test_mark_adds_the_field_to_one_row_only`: `atria_mark(2, True, NOW, path)`: rows 1 and 3 byte-identical; row 2 parses with keys in order `n, file_line, slot, sha16, key, quota_exhausted_at`, the same `key` value and `quota_exhausted_at == iso_z(NOW)`; `stat.S_IMODE(os.stat(path).st_mode) == 0o600`.
  - `test_mark_again_keeps_the_first_time`: a second mark at `NOW + 60` keeps `iso_z(NOW)`.
  - `test_fitting_step_one_restores_the_original_bytes`: `atria_check` for key 2 with a fake opener whose step 1 fits: the file bytes equal the original bytes.
  - `test_missing_key_list_writes_nothing_and_probes_nothing`: `atria_keys(missing) is None`; `atria_mark` on a missing path creates no file.
  - `test_no_key_in_output_or_log`: across mark, unmark and `atria_check`, captured stdout, stderr and `assertLogs`-style capture of the root logger hold no `atr_fake_`.
  - `test_check_writes_the_atria_entry_with_remaining_and_exact`: Q = 9728 writes `atria:2` with `usable True`, `exact True`, int `remaining`, `checked_at == NOW`; an invalid answer writes `{"usable": false, "reason": "invalid", "remaining": null, "exact": false, ...}` and leaves the key list bytes unchanged; a non-definite answer leaves both files unchanged.
- `U test_lane_liveness.py` green; full suite `Ran 2286`, OK. Mutmut per Mutations (a).

Stop; the pm commits.

## Task 7 — aiquota Atria lane: probe schedule and per-key rows

Requirements: R8, R10

Stack: python
Tier: mid

Mid: the lane fetcher and row shape exist (`scripts/quota:324-348`); the scheduling is a filter over cache ages.

**Interfaces:**

- Files: `scripts/quota`; `tests/test_quota.py`; `tests/test_capacity_machine.py`.
- Consumes: Task 1 `read_liveness`, `LIVENESS_TTL`; Task 3 `_NotUsable`; Tasks 5-6 `AtriaPacer`, `atria_check`, `atria_keys` (added to the from-import, `scripts/quota:7`).
- `atria_due(keys, cache, now) -> list[int]`: the `n` of every key, in key-list order, whose `atria:<n>` entry is missing, invalid or has `now - checked_at >= LIVENESS_TTL`; a marked or not-usable key is included.
- `atria_rows(text, cache, marked) -> tuple[str, list]`: from `parse_atria(text)` rows (`:324-340`, unchanged) and every key with an `exact` cache entry: leave out a key whose entry is not usable or whose `n` is in `marked`; an `exact` key shows `(f"key {n}", 100 * (1 - remaining / ATRIA_QUOTA), None, f"left {remaining:,} (Atria)")`; any other key keeps its local row with ` (local count)` added after `/ 100M` (slot suffix kept). Rows sorted by key number. No fit filter (I2).
- `fetch_atria(now=None, check=None)` (`:343`): runs `atria-usage.py` as today; `keys = atria_keys()`; when `keys`: one `AtriaPacer(time.monotonic, time.sleep)`, and for each `n` of `atria_due(keys, read_liveness(), now)` calls `(check or atria_check)(n, key, pacer=pacer)`; then `atria_rows(out, read_liveness(), {k["n"] for k in atria_keys() or [] if k["marked"]})`; no row left raises `_NotUsable("no usable Atria key")` (lane removed by Task 3's `lane_tick`). The lane keeps its previous rows during the scan because `lane_tick` stores only at the end (`:469-481`).
- No Atria code in `scripts/quota_lib.py`'s `LANES`, `default_fetchers` or `main` (`quota_lib.py:767`, `:855`, `:988`).

**Review Focus:**

- AC7 new `TestAtriaLane` in `tests/test_quota.py` (`mod.run_child` stubbed to fixed `atria-usage.py` output, `mod.atria_keys` stubbed to fake rows, temporary `HOME` cache, a recording fake `check`):
  - `test_tick_measures_only_due_keys_in_order_including_marked`: keys 1-4 with entries missing, `NOW - 21600`, `NOW - 21599`, and a marked key 4 with no entry: `check` sees `[1, 2, 4]`.
  - `test_second_tick_within_6_hours_measures_none`: after the fake writes entries at `NOW`, a tick at `NOW + 21599` makes no call.
  - `test_previous_rows_stay_until_the_tick_ends`: through `lane_tick("Atria", ...)`, the fake `check` reads `state["Atria"][0]` equal to the rows before the tick.
- AC9 (same class; output with keys 1, 8, 10, 16; cache key 1 `usable False reason "exhausted"`, key 8 `exact` 8320, key 10 `exact` 768, key 16 `exact False`):
  - `test_rows_follow_cache_and_marks`: labels `["key 8", "key 10", "key 16"]`; key 8 extra `left 8,320 (Atria)` with pct `100 * (1 - 8320 / 100_000_000)`; key 16 extra contains `(local count)`; a key marked in the key list with no entry is left out.
  - `test_exact_key_without_local_count_gets_a_row`: an `exact` key absent from the output has a row.
  - `test_all_keys_left_out_gives_no_heading`: every key not usable: `fetch_atria` raises `_NotUsable`; after `lane_tick`, `render` has no `Atria`.
  - `test_small_figure_keeps_its_row`: key 10 at 768 (below any harness size) keeps its row.
- AC7 `tests/test_capacity_machine.py`: `test_machine_mode_never_probes_atria`: with `quota_lib.atria_check`, `atria_measure` and `atria_answer` patched to raise `AssertionError`, `claude_liveness` usable, and every lane's leaf fetcher patched to raise, `machine_lines(clock=lambda: NOW, fetchers=default_fetchers(clock=lambda: NOW))` returns and none was called; `set(default_fetchers()) == set(quota_lib.LANES)`. The existing `SubprocessCase` (`:578`) passes unchanged.
- `U test_quota.py test_capacity_machine.py` green; `python3 scripts/quota --self-test` prints `ok`; full suite `Ran 2294`, OK. Manual rows M7a-M7c.

Stop; the pm commits.

## Task 8 — Remove the OmniRoute source

Requirements: R14

Stack: python
Tier: mid

Mid: a removal along the existing source pattern; the kept `charge_before_log` behaviour is pinned.

**Interfaces:**

- Files: `scripts/atria-usage.py`; `scripts/quota` (comment at `:344` only); `tests/test_atria_usage.py`.
- Delete `OMNI_DB` (`:30`), `OMNI_KEY` (`:35`), `omni_slot` (`:58`), `omni_connections` (`:184`), `omni_history` (`:196`) and the gateway block of `main` (`:294-307`); `main` calls `charge_before_log(via_omni, float("inf"), add)` (today's skipped-source value, `:307-308`). `omni_label` (`:52`) stays: `charge_before_log` uses it (`:215`). The docstring drops the OmniRoute source line (`:12`) and says pre-log via-OmniRoute traffic is charged to key 5; `scripts/quota:344` names the sources without OmniRoute.

**Review Focus:**

- AC12 in `tests/test_atria_usage.py`:
  - delete `test_omniroute_labels_history_and_pre_log_charge` (`:72-87`); move its `charge_before_log` assertions (`:85-86`) into the kept `test_codex_via_omniroute_and_other_models` (`:52`): `charge_before_log([(start - 1, 50, 5, "Codex omni"), (start, 99, 9, "Codex omni")], start, add)` charges `[50, 5]` to `key 5 (line 8) (Codex omni, before OmniRoute log start)`.
  - `test_main_runs_no_sudo_or_omniroute_command`: module paths (`HOME`, `KEYLIST`, `MAC_DIRECT_KEY`, `MAC_CLAUDE_KEY`, `MAC_OPENCODE_DB`) patched into a temporary `HOME` where the test writes a fake key list at `KEYLIST` and fake key files at `MAC_DIRECT_KEY` and `MAC_CLAUDE_KEY`, so `key_lines_jsonl(KEYLIST)` (`:72`) succeeds and neither `KEYLIST_TXT` (`:25`, `:252-255`) nor any real key file is opened, `subprocess.run` patched to record argv and raise `CalledProcessError`: no recorded argv word contains `sudo` or `storage.sqlite`; `main()` prints the report.
  - `test_omniroute_source_is_gone_and_infinite_log_start_charges_key_5`: `hasattr(au, "omni_connections")` and `hasattr(au, "omni_history")` are false; `charge_before_log([(10**15, 7, 1, "OpenCode VPS omni")], float("inf"), add)` charges `[7, 1]` to key 5.
  - `rg -n 'OmniRoute gateway|omniroute-data' scripts/atria-usage.py scripts/quota` finds nothing (today it finds `:30`, `:306`, `plan-facts.txt`).
- `U test_atria_usage.py test_quota.py` green; full suite `Ran 2295`, OK. Manual rows M8a-M8b.

Stop; the pm commits.

## Task 9 — Recorded key switches for Claude Code attribution

Requirements: R15

Stack: python
Tier: mid

Mid: extends `claude_source` (`:144-160`) with one data table and an interval lookup.

**Interfaces:**

- Files: `scripts/atria-usage.py`; `tests/test_atria_usage.py`.
- `KEY_SWITCHES = (("~/Backups/omniroute/keys/atria-claude.key", 1, 16, "2026-10-22T00:38:12Z"),)`: rows `(key file, key before, key after, moment)`.
- `claude_file(lines, seen, times=None)` (`:121`): unchanged for `times=None`; with a dict, `times[id]` keeps the earliest parseable top-level `timestamp` of that message id in ms (`iso_ms`, `:45`).
- `claude_source(key_path, paths, line_of, add, switches=KEY_SWITCHES)` (`:144`): the current label by hash as today; each message is charged as below (moments in ms, rows of this key file only, compared by `os.path.expanduser(path) == key_path`); `label_of_n(line_of, n)` returns the `line_of` value starting `f"key {n} ("`, else `f"key {n}"`. `claude_source` passes a `times = {}` dict to `claude_file`. No file time and no backup file is read.

```python
rows = sorted((iso_ms(m), before) for path, before, _after, m in switches
              if os.path.expanduser(path) == key_path)
for mid, (i, o) in seen.items():
    lbl, ts = current, times.get(mid)
    if ts is not None:
        for moment, before in rows:
            if ts < moment:
                lbl = label_of_n(line_of, before)
                break
    add(f"{lbl} (Claude Code direct)", i, o)
```

**Review Focus:**

- AC13 (temporary `HOME`; `atria-claude.key` holds key 16's fake; `line_of` from a fake key list with keys 1 and 16):
  - `test_claude_switch_charges_before_moment_to_old_key`: Atria messages at `2026-10-22T00:38:11Z`, `00:38:12Z` and `00:38:13Z` with an injected one-row table: the first goes to key 1, the other two to key 16.
  - `test_message_without_timestamp_goes_to_current_key`: a message without `timestamp` goes to key 16.
  - `test_mtime_and_backup_never_read`: `os.utime` of the key file to `0` and to `2**31` gives the same figures; a recording `builtins.open` patch sees no path containing `.bak`.
  - `test_empty_switch_table_is_todays_behaviour`: `switches=()` gives exactly the existing `{"key 16 ... (Claude Code direct)": [...]}` totals.
  - `test_shipped_switch_table_is_the_one_recorded_row`: `au.KEY_SWITCHES == (("~/Backups/omniroute/keys/atria-claude.key", 1, 16, "2026-10-22T00:38:12Z"),)`.
- `test_claude_file_dedupes_by_message_id` (`:89`) passes unchanged. `U test_atria_usage.py` green; full suite `Ran 2300`, OK. Manual rows M9a-M9b.

Stop; the pm commits.

## Task 10 — Pi and VPS Codex sources

Requirements: R16, R17, R18

Stack: python
Tier: mid

Mid: follows the VPS OpenCode source (remote-side hash and skip-and-warn, `scripts/atria-usage.py:287-292`).

**Interfaces:**

- Files: `scripts/atria-usage.py`; `tests/test_atria_usage.py`.
- `pi_file(lines, seen)`: per line, `type == "message"` and `message.role == "assistant"` and `message.provider == "atria"` set `seen[entry id] = (input + cacheRead + cacheWrite, output)` from `message.usage` (entry id as in Pi sessions, `tests/test_pi_n1_live_driver.py:4005-4008`); corrupt lines are skipped.
- `ssh_to(alias, cmd) -> str`: `subprocess.run(["ssh", "-o", "ConnectTimeout=10", alias, cmd], capture_output=True, text=True, check=True, timeout=45).stdout` (plain `ssh`, no `sudo`; aliases `vps`, `vps-dev`).
- `remote_hash(alias, key_file) -> str`: `ssh_to(alias, f"cat {key_file} | tr -d '\\n\\r ' | sha256sum | cut -c1-64").strip()` (the pipe of `:288`; only the hash travels).
- `REMOTE_FILES = "find {root} -name '*.jsonl' -type f -exec sh -c 'for f; do echo @@anjir-file@@; cat \"$f\"; echo; done' sh {{}} +"` and `remote_files(alias, root) -> list[list[str]]`: split the output on lines equal to `@@anjir-file@@`.
- Sources added to `main`, each in its own `try`/`except Exception` that calls `warn(f"skipping {name} source: ...")` (`:249-250`, the message shape of `:292`):
  - Mac Pi: `~/.pi/agent/sessions/**/*.jsonl` with the local hash of `~/.config/opencode/atria-pi.key`, label `(Pi Mac direct)`.
  - VPS `user` Pi (`vps`) and VPS `dev` Pi (`vps-dev`): `remote_files(alias, "~/.pi/agent/sessions")`, `remote_hash(alias, "~/.config/opencode/atria-pi.key")`, labels `(Pi VPS user direct)`, `(Pi VPS dev direct)`.
  - VPS `dev` Codex (`vps-dev`): each file of `remote_files("vps-dev", "~/.codex/sessions")` through `codex_file` (`:91`) with `remote_hash("vps-dev", "~/.config/opencode/atria-codex.key")`.
- `report` (`:227`) also splits per-key labels on `" (Pi"`.

**Review Focus:**

- AC14:
  - `test_pi_file_counts_atria_messages_once`: two `provider: "atria"` assistant entries (one repeated with the same id) and one `provider: "openai"` entry give exactly the two messages' `input + cacheRead + cacheWrite` and `output`.
  - `test_pi_mac_source_charges_the_pi_key`: temporary `HOME` with a fake `~/.config/opencode/atria-pi.key` and a session file: the totals land on that key's label; `report` merges `(Pi Mac direct)` into the key line.
  - `test_vps_sources_charge_by_remote_hash_over_plain_ssh`: `subprocess.run` patched to answer by alias and command (hash commands return fake hashes, file commands return fake sessions): keys charged by those hashes; the existing VPS OpenCode source keeps its `ssh()` transport unchanged (`:29`, `:245-246`, `:287-290`); every recorded argv of the new sources starts `["ssh", "-o", "ConnectTimeout=10"]` and targets `vps` or `vps-dev`; no recorded argv contains `sudo`; every key-file command ends in `sha256sum | cut -c1-64`.
  - `test_ssh_failure_warns_once_per_source_and_keeps_other_keys`: ssh raising for both aliases: stderr has exactly one `atria-usage: warning:` line per skipped source (VPS OpenCode, VPS user Pi, VPS dev Pi, VPS dev Codex) and the Mac keys still print.
- AC16 (part B), recorded under `.devrun/lane-prune/facts/ac16-partB.txt`: `rg -n 'print\(.*key|log.*(Authorization|x-api-key)' scripts/quota_lib.py scripts/quota scripts/atria-usage.py` shows no new line that prints a key or header value (compare with the part A tag); each new test sets a temporary `HOME` and fakes `subprocess.run`/opener (`rg -n 'HOME|subprocess.run|opener' tests/test_atria_usage.py tests/test_lane_liveness.py`).
- `U test_atria_usage.py test_lane_liveness.py test_quota.py` green; full suite `Ran 2304`, OK. Manual rows M10a-M10c.

Stop; the pm commits.

## Mutations

Classification (§2.3):

| Module | Class | Reason |
| --- | --- | --- |
| `scripts/quota_lib.py` | (a) | new functions pinned in-process by `tests/test_lane_liveness.py` (`from scripts import quota_lib`, `scripts/__init__.py` exists). `default_fetchers` (Task 2) is pinned by `tests/test_capacity_machine.py`, which spawns subprocesses (`SubprocessCase`, `:578`), so its changed lines take manual rows M2a-M2b |
| `anjirlib/core/account_guard.py` | (a) | pinned in-process by `tests/test_refresh.py` (injected `run`, no real tmux; refresh's (a) precedent, `docs/plans/2026-10-27-anjir-pi-n1.md:279`); `guard_launch` is pinned by `tests/test_pm_launcher.py` (b), so manual row M4a |
| `anjirlib/core/refresh.py` | (a) | precedent `pi-n1.md:279`; the slice adds one call in `refresh_main` |
| `anjirlib/core/pm_launcher.py` | (b) | `tests/test_pm_launcher.py` runs `git` and a fixture runner thread (`pi-n1.md:286`) |
| `scripts/quota` | (b) | no `.py` module; tests load it by path (`SourceFileLoader`, `tests/test_quota.py:18`) |
| `scripts/atria-usage.py` | (b) | hyphenated file loaded by path (`tests/test_atria_usage.py:10`) |

(a) Each run: `uvx --python 3.12 --with pytest==9.1.1 mutmut==3.8.0 run "<glob>"` per glob in a scratch copy under `.devrun/lane-prune/mutmut/task-<n>/` (pytest 9.1.1 per `docs/plans/2026-10-27-anjir-pi-n1.md:45`); globs anchored as `<module>.x_<name>__mutmut_*`; every selected glob must match at least one generated name; every survivor killed or justified; results under `.devrun/lane-prune/facts/mutmut-task-<n>.txt`.

```toml
# Tasks 1, 5, 6
[tool.mutmut]
paths_to_mutate = ["scripts/quota_lib.py"]
tests_dir = ["tests/test_lane_liveness.py"]
also_copy = ["anjir.py", "anjirlib", "scripts/__init__.py"]
# Task 1 globs: x_liveness_path, x_classify_claude_profile, x_claude_verdict, x_read_liveness,
#               x_write_liveness_entry, x_claude_liveness
# Task 5 globs: x_atria_request, x_atria_answer, xǁAtriaPacerǁwait, xǁAtriaPacerǁafter, x_atria_measure
# Task 6 globs: x_atria_keys, x_atria_mark, x_atria_check
```

```toml
# Task 4
[tool.mutmut]
paths_to_mutate = ["anjirlib/core/account_guard.py"]
tests_dir = ["tests/test_refresh.py"]
also_copy = ["anjir.py", "anjirlib", "scripts"]   # scripts: account_guard loads scripts/quota_lib.py by path
# globs: anjirlib.core.account_guard.x_account_of, x_refresh_executable, x_refuse_unusable, x_guard_refresh
```

(b) Manual table. Each row: apply the edit, run the focused command, see the expected failure, revert by rewriting the saved bytes, rerun green; `git status --short` clean at the end.

| Row | Task | Target | Edit | Focused command | Expected failure |
| --- | --- | --- | --- | --- | --- |
| M2a | 2 | `quota_lib.default_fetchers` | drop the `continue` for a not-usable account | `U test_capacity_machine.py` | `test_not_usable_b_prints_only_a_lines_exit_0` sees `account=b` |
| M2b | 2 | `quota_lib.default_fetchers` | call `liveness` without `clock=clock` | `U test_capacity_machine.py` | `test_b_returns_when_the_check_answers_usable` keeps b absent |
| M3a | 3 | `scripts/quota` `lane_tick` | on `_NotUsable` keep `state[name]` | `U test_quota.py` | `test_not_usable_lane_has_no_heading_and_no_rows` |
| M3b | 3 | `scripts/quota` `lane_tick` | `_Waiting` branch reads `state[name]` when absent | `U test_quota.py` | `test_error_or_waiting_tick_keeps_the_absent_lane_absent` raises `KeyError` |
| M3c | 3 | `scripts/quota` `fetch_claude` | remove the liveness check | `U test_quota.py` | `test_not_usable_lane_has_no_heading_and_no_rows` |
| M4a | 4 | `account_guard.guard_launch` / `pm_launcher.launch` | delete the `guard_launch` call | `U test_pm_launcher.py` | `test_claude_b_and_config_dir_b_refuse_before_runner` |
| M4b | 4 | `pm_launcher.launch` | move the call after `ensure_runner` | `U test_pm_launcher.py` | same case records `ensure_runner` |
| M4c | 4 | `refresh.refresh_main` | delete the `guard_refresh` call | `U test_refresh.py` | `test_not_usable_claude_b_launcher_refuses_and_writes_nothing` |
| M4d | 4 | `refresh.refresh_main` | move the call after `write_handoff` | `U test_refresh.py` | same case sees a new handoff row |
| M7a | 7 | `scripts/quota` `atria_due` | `>` instead of `>=` against `LIVENESS_TTL` | `U test_quota.py` | `test_tick_measures_only_due_keys_in_order_including_marked` misses key 2 |
| M7b | 7 | `scripts/quota` `atria_rows` | ignore `marked` | `U test_quota.py` | `test_rows_follow_cache_and_marks` |
| M7c | 7 | `scripts/quota` `fetch_atria` | return empty rows instead of `_NotUsable` | `U test_quota.py` | `test_all_keys_left_out_gives_no_heading` |
| M8a | 8 | `atria-usage.py` `main` | restore one `sudo -n sqlite3` ssh call | `U test_atria_usage.py` | `test_main_runs_no_sudo_or_omniroute_command` |
| M8b | 8 | `atria-usage.py` `main` | pass `0` as `log_start` | `U test_atria_usage.py` | key 5 pre-log charge missing |
| M9a | 9 | `claude_source` | `<=` instead of `<` against the moment | `U test_atria_usage.py` | the `00:38:12Z` message goes to key 1 |
| M9b | 9 | `claude_source` | charge a message without timestamp to `before` | `U test_atria_usage.py` | `test_message_without_timestamp_goes_to_current_key` |
| M10a | 10 | `pi_file` | key `seen` by line text instead of entry id | `U test_atria_usage.py` | `test_pi_file_counts_atria_messages_once` double-counts |
| M10b | 10 | `pi_file` | drop `cacheWrite` from input | `U test_atria_usage.py` | same case |
| M10c | 10 | `main` | one `try` around all VPS sources | `U test_atria_usage.py` | `test_ssh_failure_warns_once_per_source_and_keeps_other_keys` |

Unmutated gates stay: the full suite for every product and test commit at the counts in "Baseline and gates"; the traceability command for every plan revision.

## Final cross-check

| Requirement | Part | Tasks | Acceptance criteria |
| --- | --- | --- | --- |
| R1 | A | 1 | AC1 |
| R2 | A (store), B (`atria:<n>` entries) | 1, 6 | AC2, AC8 |
| R3 | A | 2 | AC3 |
| R4 | A | 3 | AC4 |
| R5 | B | 5 | AC5 |
| R6 | B | 5 | AC5 |
| R7 | B | 5 | AC6 |
| R8 | B | 7 | AC7 |
| R9 | B | 6 | AC8 |
| R10 | B | 7 | AC9 |
| R11 | A | 4 | AC10 |
| R12 | A | 4 | AC11 |
| R13 | A | 4 | AC10, AC11 |
| R14 | B | 8 | AC12 |
| R15 | B | 9 | AC13 |
| R16 | B | 10 | AC14 |
| R17 | B | 10 | AC14 |
| R18 | A (Tasks 1-4, AC15), B (Tasks 5, 6, 10, AC16) | 1, 2, 3, 4, 5, 6, 10 | AC1, AC5, AC8, AC10, AC15, AC16 |
| R19 | A | 2 | AC3 |

Criteria by part: part A AC1 (Task 1), AC2 (Task 1), AC3 (Task 2), AC4 (Task 3), AC10 (Task 4), AC11 (Task 4), AC15 (Task 4 AC15 steps 1-4 and the part A release point); part B AC5 (Task 5), AC6 (Task 5), AC7 (Task 7), AC8 (Task 6), AC9 (Task 7), AC12 (Task 8), AC13 (Task 9), AC14 (Task 10), AC16 (Task 10 and the final step).

Design note check: choice 1 (lane disappears fully) by Tasks 2, 3, 7; choice 2 (`capacity.sh` in scope) by Task 2; choice 3 (Atria lane on invalid key) by Tasks 5, 7; choice 4 (PM launch and refresh refuse) by Task 4; choice 6 (exhausted counts as not usable) by Tasks 5-7; choice 7 (mark in the key list JSON) by Task 6; choice 8 (attribution gaps) by Tasks 9-10; choice 9 (no OmniRoute; key alone) by Tasks 5, 8; pm choices (6 h, binary search 1..65,536 within 256, 1.5 s) by Tasks 1, 5, 7.

## Final step — releases and the PR

Each release and the PR are pm steps. After Task 10 the pm runs `sh scripts/gate.sh lane-prune SCRATCH REF 2304`, the §2.15 order for part B (first-pass review, code review with mutmut results, QA), AC16's full-suite check with the real `HOME` comparison of the part A release point, and `sh scripts/release.sh VERSION LANE-PRUNE` with VERSION one minor step over part A's tag (§2.10). After the release and docs commit and a green gate on it, the pm pushes the branch and opens the slice PR, ready for review; the user merges (§2.15 step 8). No developer seat tags, pushes, releases or opens a PR.
