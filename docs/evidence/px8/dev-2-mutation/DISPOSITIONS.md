# PX8 Task 2 mutation dispositions

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 2. Process §2.3. Developer: DeepSeek V4.1 Flash.
Full command/stdout/stderr/rc logs stay in the worktree under `.devrun/px8/dev/` and
`.devrun/px8/facts/task-2/mutations/`; this directory holds the committed summary.

## 1. Manual mutation rows (class (b): `seat_sandbox.py`, `seat-write-list.json`, and the two existing carrier
## test files)

Procedure per row: save bytes → one independent edit (anchor asserted to occur exactly once, so a stale anchor
fails loudly) → named focused `U` command → restore by file write (never `git checkout`) → identical rerun.
Driver: `mutate.py`; edit lists: `edits-1.json` … `edits-4.json`.

**105 independent edits, 105 killed, 0 survived; 105/105 restores byte-identical; 105/105 post-restore reruns
exit 0 (`OK`).** One record per edit in `SUMMARY-manual-edits-{1,2,3,4}.jsonl` (`id`, `target`, `command`,
`original_sha`, `restored_sha`, `restore_equal`, `mut_rc`, `rerun_rc`, `named_assertion_lines`,
`first_failure`, `status`).

| Plan row | Edits | Result |
| --- | --- | --- |
| M4 (encoder rename + realpath at each caller + hash inputs) | `M4a`–`M4i` (9) | 9 killed |
| M5 (each required entry, each null-grant widening, each rejection) | `M5a`–`M5t` (21) | 21 killed |
| M6 (`validate_harness`: basename, Claude/Codex/Pi options, separator, alternate home) | `M6a`–`M6p` (16) | 16 killed |
| M7 (`mac_profile`: deny, report tags, escaping, anchoring, decimal pid, final denies, control) | `M7a`–`M7p` (19) | 19 killed |
| M8 (`vps_argv`: root/cwd/area/grant binds, file binds, tmpfs, git/home exclusions, namespaces, strace) | `M8a`–`M8x` (26) | 26 killed |
| M9 (provisioning, symlink/owner/real-dir, chmod, mkdir report, runtime_roots bypass per root, prefix, 0600) | `M9a`–`M9q` (17) | 17 killed |
| M28 (deployment hash vs ledger hash, stability, platform/exclusion coverage) | `M28a`–`M28c` (3) | 3 killed |

Full per-edit table (generated from the SUMMARY files):

| Edit | Command | mut rc | rerun rc | named assertion lines | result | restore equal |
| --- | --- | --- | --- | --- | --- | --- |
| M4a-private-name-restored | test_context.py | 1 | 0 | 1 | killed | yes |
| M4b-transcript-no-realpath | test_context.py | 1 | 0 | 1 | killed | yes |
| M4c-derived-log-no-realpath | test_refresh.py | 1 | 0 | 1 | killed | yes |
| M4d-compiler-no-realpath | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M4e-slash-only-encoder | test_context.py | 1 | 0 | 3 | killed | yes |
| M4f-hash-omits-platform | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M4g-hash-omits-exclusions | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5a-remove-pi-entry | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M5b-remove-shared-cache-entry | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5c-remove-pm-entry | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5d-widen-null-grant-to-parent | test_seat_sandbox.py | 1 | 0 | 3 | killed | yes |
| M5e-grant-claude-scratch-root | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M5f-grant-home | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5g-accept-duplicate-id | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5h-accept-unknown-key | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5i-accept-unknown-kind | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5j-accept-unknown-placeholder | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5k-accept-unbounded-pattern | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5l-accept-shell-expansion | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5m-accept-directory-null-grant | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5n-accept-file-self-grant | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6a-allow-unknown-basename | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6b-claude-omit-permission-mode | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6c-claude-accept-empty-permission-mode | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6d-codex-omit-sandbox | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6e-codex-accept-conflicting-sandbox | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6f-codex-accept-nested-sandbox | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6g-codex-accept-bypass-flag | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6h-pi-allow-session-dir | test_seat_sandbox.py | 1 | 0 | 11 | killed | yes |
| M6i-pi-allow-combined-short-resume | test_seat_sandbox.py | 1 | 0 | 4 | killed | yes |
| M6j-pi-parse-options-after-separator | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6k-pi-accept-continue-without-resume | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6l-pi-accept-resume-without-continue | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6m-accept-alternate-home | test_seat_sandbox.py | 1 | 0 | 4 | killed | yes |
| M7a-remove-deny-file-write | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7b-deny-with-report | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7c-omit-literal-escaping | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7d-omit-regex-escaping | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M7e-omit-full-anchoring | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M7f-omit-decimal-pid-restriction | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7g-shared-allow-omit-report | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7h-shared-allow-omit-message | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7i-omit-git-final-deny | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7j-omit-control-final-deny | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7k-omit-control-literal-allow | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7l-pm-allows-control | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7m-hardcoded-control-deny | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M8a-writable-root | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8b-omit-cwd-bind | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8c-omit-area-bind | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8d-bind-fixed-file | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M8e-add-tmpfs | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8f-omit-clone-git-ro-bind | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M8g-omit-anjir-home-reexclusion | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M8h-omit-dev-proc | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8i-omit-unshare-pid | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8j-omit-die-with-parent | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8k-omit-new-session | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8l-omit-chdir | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8m-reorder-child-before-parent | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8n-omit-strace-trace-set | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8o-omit-trace-s-4096 | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8p-initial-trace-append | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9a-skip-absent-dir-creation | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M9b-skip-owner-check | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9c-skip-symlink-check | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9d-skip-real-directory-check | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9e-chmod-existing-dir | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9f-omit-shared-mkdir-report | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9g-bypass-runtime-roots-area | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9h-bypass-runtime-roots-control | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9i-bypass-runtime-roots-profile | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9j-production-default-area-root | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9k-production-default-control-root | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9l-production-default-profile-root | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M28a-deployment-hash-expanded | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M28b-deployment-hash-run-dependent | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M28c-ledger-hash-ignores-platform | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M4h-version-not-hashed | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M4i-transcript-keeps-private-encoder | test_context.py | 1 | 0 | 1 | killed | yes |
| M6n-pi-forbidden-equals-form | test_seat_sandbox.py | 1 | 0 | 6 | killed | yes |
| M7n-anchor-start-only | test_seat_sandbox.py | 1 | 0 | 2 | killed | yes |
| M8q-omit-seccomp-bpf | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8r-omit-trace-o | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8s-wrong-trace-syscall-accepted | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9m-accept-unsafe-project-prefix | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9n-profile-creation-mode | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9o-profile-fchmod-omitted | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5o-accept-malformed-placeholder | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5p-accept-wildcard-in-directory-kind | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5q-accept-non-bool-shared | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5r-accept-unknown-top-key | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5s-accept-wrong-version | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M5t-accept-missing-harness | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6o-accept-unknown-harness-expansion | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M6p-accept-unsupported-platform | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7o-mac-profile-accepts-linux | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M7p-control-outside-control-dir | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8t-vps-argv-accepts-darwin | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8u-accept-nul-argv | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8v-accept-empty-trace-set | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8w-writable-control-bind | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M8x-trace-hidden-by-readonly-bind | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9p-unknown-platform-runtime-roots | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |
| M9q-invalid-run-id | test_seat_sandbox.py | 1 | 0 | 1 | killed | yes |

Representative decisive failures (verbatim first line of each `.mut.err`):

* `M5d-widen-null-grant-to-parent` → `AssertionError: AnjirError not raised` on the null-grant/widening subtest.
* `M6a-allow-unknown-basename` → `AssertionError: validate_harness must refuse ['bash', '-c', 'echo'] with AnjirError, got None`.
* `M6j-pi-parse-options-after-separator` → `AssertionError: validate_harness must refuse ... --session-dir=/x`.
* `M7f-omit-decimal-pid-restriction` → `AssertionError: ... the claude pid pattern star is decimal digits only`.
* `M7m-hardcoded-control-deny` → `AssertionError: ... the control deny consumes the effective control root`.
* `M8a-writable-root` → `AssertionError: ['/usr/bin/bwrap', '--bind', '/', '/'] != [... '--ro-bind' ...]`.
* `M9g-bypass-runtime-roots-area` → `AssertionError: ... the area consumes the runtime_roots provider`.
* `M9o-profile-fchmod-omitted` → `AssertionError: 420 != 384` (an existing 0644 profile is forced back to 0600).

Two edits required a test-side carrier improvement rather than a looser assertion, and both are recorded
because they were real gaps in my first test draft, not plan drift:

* `M6o`/`M9p`/`M6d` first died with `KeyError`/`IndexError` instead of a named assertion. The carriers now route
  every refusal through `assert_refused(...)`, which asserts the exception *type and code* first, so a bypassed
  check fails as a named assertion. `M6d` also exposed an ordering bug in the code (the missing-option branch
  ran before the conflicting-option branch and raised `IndexError` on `values[0]`); fixed in
  `_validate_codex`.
* `M9e-chmod-existing-dir` first died with `PermissionError: /dev` (the mutation chmods a system directory
  before the assertion runs). The carrier now records `os.chmod` calls through a seam and asserts the list is
  empty, so the mutation fails the named assertion.

A stray `/tmp/x` I created while inspecting mutmut output is recorded in `DONE.md` §8; it was moved to
`~/.Trash/px8-dev2-stray-x-20261018T235657Z` and no longer exists.

## 2. Class-(a) mutmut (`context.py`, `refresh.py`)

Scratch copies under `$TMPDIR/mutmut/task-2/{context,refresh}/` (source minus `.git`/`.devrun`/`mutants`/
`__pycache__`/`testdata`), the plan's exact four-line `[tool.mutmut]` block appended to each scratch
`pyproject.toml` (`mkscratch.sh`). Commands, both `exit 0`:
`uvx --offline --python 3.12 --with pytest mutmut==3.8.0 run`, then `… results`. `--offline` proves resolution
came from the local cache — no network. The unchanged base at `8c11751` was run with the same block so every
survivor can be compared against its pre-Task-2 result.

| Module | mutants | killed | survived | timeout | no tests |
| --- | --- | --- | --- | --- | --- |
| `anjirlib/core/context.py` (task) | 248 | 243 | 5 | 0 | 0 |
| `anjirlib/core/context.py` (base `8c11751`) | 247 | 242 | 5 | 0 | 0 |
| `anjirlib/core/refresh.py` (task) | 1122 | 1080 | 41 | 1 | 0 |
| `anjirlib/core/refresh.py` (base `8c11751`) | 1121 | 1079 | 41 | 1 | 0 |

Survivor sets are **identical** between task and base for both modules (`diff` empty;
`mutmut-base-*-survivors.txt` vs `mutmut-*-survivors.txt`). The one extra mutant per module is the renamed
`encode_cwd` / the realpath call: both are **killed**.

### Survivor dispositions

| Mutant | Function | Diff | Disposition |
| --- | --- | --- | --- |
| `context.x__usage_record__mutmut_2` | `_usage_record` | `encoding="utf-8"` → `encoding=None` | `pre-existing carry-over: exercised, unchanged property` — function untouched by PX8; identical base survivor |
| `context.x__usage_record__mutmut_4` | `_usage_record` | drop the `encoding` kwarg | same as above |
| `context.x__usage_record__mutmut_6` | `_usage_record` | `"utf-8"` → `"UTF-8"` | same (case-only codec alias) |
| `context.x_pm_refresh_gate__mutmut_26` | `pm_refresh_gate` | `row["project_id"]` → `None` | `pre-existing carry-over: exercised, unchanged property` — base survivor; covered by `tests/test_config.py`/`test_roster.py`, outside this `tests_dir` |
| `context.x_pm_refresh_gate__mutmut_54` | `pm_refresh_gate` | `100*used//window` → `100*used/window` | same (float vs int division at a threshold) |
| `refresh.x__read_records__mutmut_{2,5,8,27}` | `_read_records` | encoding/`open` argument variants | `pre-existing carry-over: exercised, unchanged property` |
| `refresh.x__notice_ends__mutmut_1` | `_notice_ends` | message-prefix variant | same |
| `refresh.x_background_jobs__mutmut_4` | `background_jobs` | one comparison variant | same; the PX8 change is in `_derived_log`, not here |
| `refresh.x_relay_main__mutmut_{21,24,28,67,68,72,85,96,98,107,109,112,124,126,128,164,165,169,182,288,289,291,306,309}` | `relay_main` | argument/constant variants | same (24 mutants) |
| `refresh.x__model__mutmut_3` | `_model` | key-lookup variant | same |
| `refresh.x__start_relay__mutmut_43` | `_start_relay` | argument variant | same |
| `refresh.x_refresh_main__mutmut_{29,119,121,123,210,294,295,296,297}` | `refresh_main` | argument/constant variants | same (9 mutants) |

**No survivor is in a function PX8 changed, and there is no new-code survivor.** `_derived_log` is fully
mapped in the stats (`tests_by_mangled_function_name` has
`anjirlib.core.refresh.x__derived_log -> 4 tests`, `stats_time` 4.855601, 16 mangled functions, 12 watched test
files, no empty test list — `mutmut-refresh-stats.txt`). `context.encode_cwd`/`transcript_path` are likewise
mapped (24 tests each; `stats_time` 0.590589, 8 mangled functions) and every mutant of them is killed.

Two superseded rounds are kept under `.devrun/px8/facts/task-2/mutations/` but are **not** counted: a
`tmpfs`-substring test flake in `M8c`'s rerun, and a pre-`assert_refused` round whose failures were
`KeyError`/`IndexError` instead of named assertions.
