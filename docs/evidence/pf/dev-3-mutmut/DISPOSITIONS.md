# PF Task 3 mutation dispositions (M8–M13) and controls

Commit: `255665f` `feat(pf): parse decision-grade quota and verify fit`.
Target: `anjirlib/core/preflight.py` (modified). Class **(b)** per plan §2.3 and the plan's "Mutation
classification and literal manual mutation schedule" table: the **named focused verifier** is
`tests/test_preflight.py`, which calls `pf_helpers.git_fixture()` (a real `git init` plus fixture commit through
`subprocess`) and patches `preflight.subprocess.run` to assert the reader adapter's argv/env/stdin/deadline.
§2.3 therefore classifies the module (b), the plan states there are **no class (a) modules and no mutmut
stanzas/uvx commands for this slice**, and pm answer F10 re-classified only `db.py`/`seat_runs.py`. The reasoning
and the grep output are in `.devrun/pf/facts/task-3/classification.txt`. The M8–M13 manual schedule is the
required evidence.

## Procedure

For every row: the original bytes of the target file were saved under
`.devrun/pf/facts/task-3/mutations/<name>-original`, **exactly one** literal replacement was applied, the focused
command was run and captured (`<name>-red.{cmd,stdout,stderr}`), the original bytes were restored **by file
rewrite** (never `git restore`/`checkout`) and compared byte-for-byte, then the same command was rerun
(`<name>-restored.*`). Every row records `original_sha256 == restored_sha256`.

Focused command for every row:
`/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -p test_preflight.py < /dev/null`.

Machine-readable summary (one row per run, with the decisive first failure line): `manual-mutations-summary.json`.
The applied subedit schedule: `manual-mutation-schedule.json`.

**Result: 61 distinct subedits, 61 killed, 0 survivors.** Nine subedits survived the first pass and each was
killed after the test was strengthened (rows `-retry`/`-retry2` below); every restore was byte-identical and
every restored rerun exited 0.

## M8 — parser: literal tokens, duplicates, framing, lane, required fields/windows, extra windows

| Subedit | Mutation | Killed by (subTest) |
| --- | --- | --- |
| `M8-a-execute-token-contents` | tokenize by running the line through `sh -c` | `passing output` (92 failures) |
| `M8-i-execute-expansion-marker` | run the line through `os.popen` when it holds `$(`/backtick | `a quoted reason with spaces is a literal token…` |
| `M8-b-allow-duplicate-keys` | drop the duplicate-key refusal | `framing: duplicate key` |
| `M8-c-allow-malformed-unselected` | `continue` instead of refusing a missing required field | `framing` |
| `M8-d-allow-unexpected-lane` | accept any known lane, not only the selected one | **survived** → `framing: valid but unexpected lane` after strengthening (`-retry`) |
| `M8-e-accept-empty-output` | pass on empty selected output | `a missing required window…` |
| `M8-f-drop-required-window-1wk` | Claude requires only `5h` | `a well-framed other-account row alone…` |
| `M8-g-drop-required-field-state` | drop `state` from the required fields | **survived** → `framing: missing state field` after strengthening (`-retry`) |
| `M8-h-ignore-extra-selected-windows` | keep only the required windows | `extra windows govern…` |

## M9 — alias normalization and account selection

| Subedit | Mutation | Killed by (subTest) |
| --- | --- | --- |
| `M9-a-no-chatgpt-normalization` | drop the `chatgpt` alias | `passing output: codex via the chatgpt alias` |
| `M9-b-allow-normalized-duplicate-rows` | accept a normalized duplicate row | `framing: codex/chatgpt duplicate row` |
| `M9-c-unselected-quality-governs` | select every account, not just the child's | `both Claude accounts…` |
| `M9-d-codex-chatgpt-not-one-lane` | key duplicate rows by the printed lane | `framing: codex/chatgpt collision` |

## M10 — capacity adapter: exit codes, deadline, location, environment, stdin

| Subedit | Mutation | Killed by (subTest) |
| --- | --- | --- |
| `M10-a-reject-exit-3` | `READER_EXIT_CODES = (0,)` | `passing output` (selected data decides exit 3) |
| `M10-b-accept-exit-2` | accept exit 2 | `reader failure: exit 2` |
| `M10-c-ignore-timeout-and-missing-reader` | pass when there is no return code | `reader failure` (7) |
| `M10-d-locate-reader-from-cwd` | `Path("scripts")/capacity.sh` | `the reader lives beside the installed product…` |
| `M10-e-inherit-capacity-sections` | `setdefault` instead of override | `passing output` |
| `M10-f-forward-caller-stdin` | drop `stdin=DEVNULL` | `passing output` (error) |
| `M10-g-change-deadline` | 30s instead of 60s | `passing output` |
| `M10-h-reader-argv-extra-flag` | drop `--machine` | `passing output` |
| `M10-i-capture-stderr-not-stdout` | return stderr as the output | `passing output` |

## M11 — freshness, source, state and the `-` rule

| Subedit | Mutation | Killed by (subTest) |
| --- | --- | --- |
| `M11-a-age-strictly-under-1800` | `>=` instead of `>` | `the evaluation clock is the only freshness source` |
| `M11-b-allow-future-read-at` | drop the future check | same |
| `M11-c-allow-reset-at-or-past-now` | `resets < now` instead of `<=` | `a reset must be absent or strictly after the clock` |
| `M11-d-accept-non-ok-state` | allow `stale` | `both Claude accounts…` |
| `M11-e-accept-rollout-source` | allow `rollout` | `both Claude accounts…` |
| `M11-f-accept-missing-read-at` | drop the missing-`read_at` reason | `a numeric '-' never becomes zero` |
| `M11-h-ignore-missing-read-at-entirely` | same, second spelling | same |
| `M11-g-dash-becomes-zero` | `-` becomes `0` | `a numeric '-' never becomes zero` |

## M12 — fit boundaries, unit mapping, bypass

| Subedit | Mutation | Killed by (subTest) |
| --- | --- | --- |
| `M12-a-fit-strictly-under-95` | `<` instead of `<=` | `percent fit` |
| `M12-b-fit-ceiling-100` | ceiling 100 | `extra windows govern…` (10) |
| `M12-c-rp-strictly-greater` | `>` instead of `>=` | `passing output: kenari` |
| `M12-d-accept-insufficient-second-window` | `break` after the first fit failure | `one failing window fails the whole selection` |
| `M12-e-convert-rp-to-pct` | accept an rp estimate on a pct lane | `unit mismatch…` |
| `M12-f-ignore-unit-mismatch` | refuse the unit mismatch only for Kenari | `unit mismatch…` |
| `M12-g-user-report-bypass` | pass when permitted metadata mentions `user-report` | **survived** → `bypass fit`/`bypass state` after strengthening (`-retry`) |
| `M12-h-accept-unknown-unit-extra-window` | drop extra windows that carry a `unit` key | `extra windows govern…` |

## M13 — numerics and exact rational comparison

| Subedit | Mutation | Killed by (subTest) |
| --- | --- | --- |
| `M13-a-accept-nonfinite-pct` | allow `NaN`/`Infinity`/`inf` | `pct numeric` (error) |
| `M13-b-accept-negative-pct` | allow a leading `-` | **survived** → `pct numeric` exact diagnostics after strengthening (`-retry`) |
| `M13-c-accept-over-range-pct` | drop the `<= 100` half | `pct numeric` |
| `M13-d-accept-fractional-counts` | allow fractional integers | `rp numeric` (errors) |
| `M13-e-accept-zero-limit` | allow a zero limit | `zai numeric` |
| `M13-h-accept-negative-counts` | allow a negative `used` | `zai numeric` |
| `M13-i-accept-used-above-limit` | allow `used > limit` by 10 | `zai numeric` |
| `M13-f-round-zai-before-comparing` | round the Z.ai percentage first | `zai exact` (3) |
| `M13-g-ignore-extra-selected-window-quality` | skip row quality for extra windows | `reason order…` |

## Extra new-code subedits (same task, not named in the plan's table)

These pin the interfaces Task 3 introduces; each is a new-code property whose loss a Task 6 recorder would
otherwise inherit silently.

| Subedit | Mutation | Killed by (subTest) |
| --- | --- | --- |
| `N1-account-dir-not-checked` | trust the resolved spelling, not the filesystem | **survived** twice → `a configured but nonexistent account directory refuses` (`-retry2`) |
| `N2-account-b-without-config` | run the reader for `b` without its directory | `account b never borrows another account's directory` |
| `N3-estimate-two-decimals` | allow unlimited decimals | `estimate rejected` |
| `N4-estimate-over-100` | allow more than 100pct | `estimate rejected` |
| `N5-rp-estimate-accepts-fraction` | allow a fractional rp | `estimate rejected` |
| `N6-lane-prefix-bare-claude` | `claude` prefix instead of `claude-` | **survived** → `unknown lane` after strengthening (`-retry`) |
| `N7-empty-config-not-cleared` | refuse an empty config instead of clearing it | `account: empty override` |
| `N8-explicit-default-not-removed` | keep an explicit default config path | `account: default .claude` |
| `N9-symlinked-account-b-not-resolved` | do not resolve the account path | `account: account b through a symlink` |
| `N10-reader-ignores-account-a` | keep the config variable for account `a` | `account a removes the config variable…` |
| `N11-detail-not-bounded` | do not bound the reader failure detail | **survived** → `a reader failure detail is bounded and one-line` (`-retry`) |
| `N12-metadata-includes-raw-output` | persist the raw reader `reason` field | `passing output` (7) |

## Survivors and their dispositions

No subedit survives the strengthened suite. The nine first-pass survivors are recorded with their disposition:

| Subedit | Why it survived the first pass | Disposition |
| --- | --- | --- |
| `M8-d-allow-unexpected-lane` | only an *unknown* lane name was tested, not a valid row of another lane | test strengthened: a well-formed `zai` row while reading `claude`, and a whole `codex` output, must both refuse |
| `M8-g-drop-required-field-state` | no case omitted `state` specifically | test strengthened: `missing state field` |
| `M12-g-user-report-bypass` | the bypass used `source=user-report`, which the source check already refuses | test strengthened: `note`/`reason`/`source_note`/`freshness` tokens on otherwise valid and on stale rows |
| `M13-b-accept-negative-pct` | the negative value was caught by the range check, so the reason text was identical | test strengthened: exact `used_pct -1 is not a finite percentage` diagnostics |
| `M13-g-ignore-unknown-unit-extra-window` | the first mutation was a no-op (`pass` inside the missing-window loop); replaced by a real subedit | replaced and killed by `reason order…` |
| `N1-account-dir-not-checked` | the missing directory did not resolve to a b-shaped path | test strengthened: a *file* at `<HOME>/.claude-b` and a dangling symlink must refuse |
| `N6-lane-prefix-bare-claude` | no bare `claude` model was in the unknown-lane table | test strengthened: `claude`, `claudeopus-5-5`, `Claude-opus-5-5` |
| `N11-detail-not-bounded` | no long failure detail was asserted | test strengthened: a 500-character multi-line error is bounded to 200 escaped characters |

## Test/helper/count controls (plan "Test/helper/config controls per planned commit")

| Control | Edit | Result |
| --- | --- | --- |
| `C1b-test-pinned-lane-table` | pinned `LANE_REQUIRED` literal changed in `tests/test_preflight.py` | F fails (2 failures), restore → exit 0 |
| `C2-helper-git-root` | `pf_helpers.git_fixture` no longer runs `git init` | F errors in `test_p1_directory_matrix` (helper-integrity failure), restore → exit 0 |
| `C3-count-suppressed` | the new `test_p2_freshness_and_fit_boundaries` renamed to `_test_…` | discovery **824**; restore → **825** (log `count-control.log`) |

Discovery comparison against the base tree (`git clone` of `9999ba0` under TMPDIR) is in
`.devrun/pf/facts/task-3/discovery-diff.txt`: the only difference is the two new
`test_preflight.PreflightTest.test_p2_*` ids; no legacy method was removed, renamed or skipped.
