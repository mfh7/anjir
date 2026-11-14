# PF Task 2 mutation dispositions (M5–M7) and controls

Commit: `105c8a1` `feat(pf): validate final temporary roots and brief text`.
Target: `anjirlib/core/preflight.py` (new). Class **(b)** per plan §2.3 table: its named verifier
`tests/test_preflight.py` creates and commits Git/worktree fixtures and mocks the Git subprocess, so there is
**no mutmut stanza** for this slice (plan "Mutation classification", and answers F10 covers only
`db.py`/`seat_runs.py`). The manual schedule below is the plan's M5–M7, applied one subedit at a time.

Procedure for every row: original bytes saved (`.devrun/pf/facts/task-2/mutations/preflight-original`,
SHA-256 `6d705c3c…4e4b59`, identical to `git show 105c8a1:anjirlib/core/preflight.py`), exactly one literal
replacement applied, the focused command run and captured, the original bytes restored **by file rewrite**
(never `git restore`/`checkout`) and checked by SHA-256, then the same command rerun.
Focused command for every row:
`/Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -p test_preflight.py < /dev/null`.

Result: **32 of 32 subedits killed** (nonzero exit with the named assertion), **32 of 32 restored reruns exit 0**,
all restores byte-identical. Raw logs: `.devrun/pf/facts/task-2/mutations/M<n>-<suffix>.log` and
`…-restored.log`; machine-readable summary `manual-mutations-summary.json` (this directory).

## M5 — `inspect_external_directory`: no fallback, no creation, no assignment

| Subedit | Mutation | Killed by (subTest) | Exit |
| --- | --- | --- | --- |
| `a-allow-unset` | `value is None` returns `/` | `unset` | 1 |
| `b-allow-empty` | `value == ""` returns `/` | `empty` | 1 |
| `c-allow-relative` | relative path accepted | `relative` | 1 |
| `d-allow-missing-and-file` | `not os.path.isdir(value)` → `False` | `missing in-tree child` | 1 |
| `e-allow-unwritable` | access check → `False` | `unwritable directory refuses` | 1 |
| `f-allow-unsearchable` | drop the `X_OK` half | `non-searchable directory refuses` | 1 |
| `g-create-missing-directory` | `os.makedirs(value, exist_ok=True)` | `regular file` (FileExistsError; also breaks the no-creation case) | 1 |
| `h-assign-fallback-tmpdir` | `env.setdefault("TMPDIR", resolved)` | `no root is created and none is assigned` | 1 |

## M6 — directory adapter: realpath, discovery neutralization, genuine not-a-repository, nearest parent

| Subedit | Mutation | Killed by (subTest) | Exit |
| --- | --- | --- | --- |
| `a-skip-realpath` | `resolved = value` | `symlink into a git tree` | 1 |
| `b-keep-git-ceiling` | keep `GIT_CEILING_DIRECTORIES` | `inherited git ceiling does not hide an in-tree root` | 1 |
| `c-keep-git-dir` | keep `GIT_DIR` | `inherited discovery override does not admit an external root` | 1 |
| `d-keep-git-work-tree` | keep `GIT_WORK_TREE` | `discovery env, argv, stdin and timeout` | 1 |
| `e-every-error-is-not-a-repo` | any nonzero Git exit is "not a repository" | `permission error during discovery fails closed` | 1 |
| `f-skip-nearest-parent` | no nearest-parent diagnostic | `missing in-tree child` | 1 |

## M7 — `lint_brief`: tokens, phrases, exemption, encoding, line model

| Subedit | Mutation | Killed by (subTest) | Exit |
| --- | --- | --- | --- |
| `a-drop-token-TMPDIR` | drop `TMPDIR` from the table | `P1 states: directory first, then text` | 1 |
| `b-drop-token-tempfile` | drop `tempfile` | `tempfile token` | 1 |
| `c-drop-token-mkdtemp` | drop `mkdtemp` | `mkdtemp token` | 1 |
| `d-drop-token-dir-eq` | drop `dir=` | `dir= token` | 1 |
| `e-drop-phrase-still-apply` | drop `still apply` | `still apply` | 1 |
| `f-drop-phrase-still-holds` | drop `still holds` | `still holds` | 1 |
| `g-drop-phrase-except-where` | drop `except where` | `except where` | 1 |
| `h-drop-phrase-as-in-brief` | drop `as in brief` | `as in brief` | 1 |
| `i-drop-phrase-same-as-round` | drop `same as round` | `same as round` | 1 |
| `j-drop-phrase-same-limits-as-round` | drop `same limits as round` | `same limits as round` | 1 |
| `k-drop-phrase-unchanged-from-brief` | drop `unchanged from brief` | `unchanged from brief` | 1 |
| `l-trim-exception-whitespace` | `line.strip()` instead of one terminal CR | `leading space invalidates the exemption` | 1 |
| `m-make-exemption-mandatory` | add a reason when the exemption line is absent | `P1 states: directory first, then text` | 1 |
| `n-accept-invalid-utf8` | `decode("utf-8", "replace")` | `invalid UTF-8` | 1 |
| `o-case-insensitive-temp-tokens` | `token.lower() in line.lower()` | `lower-case tmpdir is allowed` | 1 |
| `p-preserve-matched-reference-token` | report the matched text, not the canonical phrase | `still apply` | 1 |
| `q-merge-token-and-reference` | `continue` after a token match (one reason per line) | `token then reference` | 1 |
| `r-split-unicode-separators` | `text.splitlines()` | `one terminal CR is removed` | 1 |

## Test/helper/count controls (plan "Test/helper/config controls per planned commit")

| Control | Edit | Result |
| --- | --- | --- |
| `C1-test-literal` | pinned `EXEMPT` literal changed in `tests/test_preflight.py` | F fails (`exact exemption line`), restore → exit 0 |
| `C2-helper-no-git-root` | `pf_helpers.git_fixture` no longer runs `git init` | F errors in `test_p1_directory_matrix` (helper-integrity failure), restore → exit 0 |
| `C3-count-suppressed` | both new `test_` prefixes renamed to `_test_` | discovery count **821**; restore → **823** with both `test_preflight.PreflightTest.*` ids present |

Logs: `C1-test-literal*.log`, `C2-helper-no-git-root*.log`, `C3-count-*.log`; count evidence
`count-control.log`.

## Survivors

None. Every subedit was killed and every restore verified byte-identical, so no disposition for a survivor is
required and no test strengthening was needed after the schedule.
