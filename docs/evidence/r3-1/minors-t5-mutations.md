# R3.1 Task 5 review-1 minors — manual mutation records (m1-m4, m7)

Method (docs/process.md §2.3(b)): `scripts/ui_checks.py` stays class **(b)** because `tests/test_ui.py` spawns
subprocesses (`test_real_tree_command_runs_and_reports_by_exit_code`, the `TestUiCommand` cases, the
`ui_types.py` CLI case), so no mutmut run is lawful here and none was attempted. The brief names m1-m4 and m7;
m6 is a test-only change and m5 needs no change, so neither has a row.

Driver: `python3 -u $TMPDIR/work/mut/minors5/m5minors.py` (log `m5minors.log`, machine record
`m5minors-results.json`, both under `$TMPDIR/work/mut/minors5/`; nothing was added to the tree). Before the first
row the driver saved byte copies of both changed files under `$TMPDIR`; saved sha256:

- `scripts/ui_checks.py` `f8e2cf03bc433153450b4f6e143113eb5ddda60bf162aa587ae008e72cf1cce9`
- `tests/test_ui.py` `2fdc3502766957052f7a7b49f59555b7586842fff614bc0d5b11862f758bc669`

Each row applies **one** edit (never combined), runs the focused command, records the mutated outcome, restores
the saved bytes by writing the saved copy back (never a git write), compares sha256 with the saved copy, and
reruns the identical command. Focused command (`U test_ui.py` = `python3 -m unittest discover -s tests -t
tests -p test_ui.py`). Baseline before the rows: `U test_ui.py exit=0 OK (Ran 95 tests)`; final state:
`restored: OK` for both files, both sha256 identical to the saved copies, `git status --porcelain` shows only
`scripts/ui_checks.py` and `tests/test_ui.py` modified.

A row kills its property only if the mutated run **fails with its named assertion** (not an import or syntax
error) and the identical command is green after the byte-identical restore. Both hold for every row below:
`RESULT rows=7 killed=7 survived=[]`.

## Rows

| Row | Finding | Target file | Exact edit (mutated) | Command | Failing assertion (mutated) | Revert | Passing rerun |
| --- | --- | --- | --- | --- | --- | --- | --- |
| T5min-m1 | m1: report an unclosed `url(` | ui_checks.py | delete the `if opens != len(urls):` block (the `url\(` count against the `CSS_URL_RE` match count) from `check_css_urls` | U test_ui.py | `test_r31_an_unclosed_url_is_reported`; 1 failure | restore saved bytes, sha256 OK | `OK (Ran 95)` |
| T5min-m2a | m2: reject any backslash escape | ui_checks.py | delete the `if CSS_ESCAPE_RE.search(text):` block | U test_ui.py | `test_r31_css_escapes_and_image_set_strings_are_rejected` (labels `escaped url`, `escaped import`); 2 failures | restore | `OK (Ran 95)` |
| T5min-m2b | m2: reject `image-set(` with a quoted string | ui_checks.py | delete the `if IMAGE_SET_STR_RE.search(text):` block | U test_ui.py | `test_r31_css_escapes_and_image_set_strings_are_rejected` (label `image-set`); 1 failure | restore | `OK (Ran 95)` |
| T5min-m3a | m3: reject `\balias\b` anywhere | ui_checks.py | `re.search(r"\balias\b", code)` → `re.search(r"\balias\s*:", code)` | U test_ui.py | `test_r31_vite_config_quoted_alias_shorthand_alias_and_computed_limit_are_rejected` (labels `quoted alias key`, `shorthand alias`); 2 failures | restore | `OK (Ran 95)` |
| T5min-m3b | m3: require `assetsInlineLimit\s*:\s*0\s*[,}\n]` | ui_checks.py | `r"assetsInlineLimit\s*:\s*0\s*[,}\n]"` → `r"assetsInlineLimit\s*:\s*0\b"` | U test_ui.py | `test_r31_vite_config_quoted_alias_shorthand_alias_and_computed_limit_are_rejected` (label `computed inline limit`); 1 failure | restore | `OK (Ran 95)` |
| T5min-m4 | m4: require the `wOF2` magic | ui_checks.py | delete the `if magic != b"wOF2":` problem append in `check_static_set` | U test_ui.py | `test_r31_a_font_file_without_the_woff2_magic_is_rejected` (labels `zero bytes`, `other bytes`); 2 failures | restore | `OK (Ran 95)` |
| T5min-m7 | m7: assert `ui_checks.ASSET_RE.pattern == http.ASSET_RE.pattern` | ui_checks.py | `ASSET_RE` extension group `(js|css|woff2)` → `(js|css|woff2|woff)` (one module's pattern drifts) | U test_ui.py | `test_r31_guard_and_server_share_the_asset_pattern`; also `test_r31_a_wrong_weight_or_style_face_is_rejected` (the widened pattern makes `.woff` a face, as before m4's branch); 2 failures | restore | `OK (Ran 95)` |

Not mutated, and why: m6 (and the m1/m2/m3/m4 plants) are test-side additions; their kill evidence is the red
run recorded below, not a mutation of the guard.

## Red-first evidence (before the guard changes)

The planted tests were written before `scripts/ui_checks.py` changed and run against the unchanged guard:
`U test_ui.py` → `Ran 95 tests`, `FAILED (failures=9)`:
`test_r31_an_unclosed_url_is_reported`; `test_r31_css_escapes_and_image_set_strings_are_rejected` (3 labels);
`test_r31_vite_config_quoted_alias_shorthand_alias_and_computed_limit_are_rejected` (3 labels);
`test_r31_a_font_file_without_the_woff2_magic_is_rejected` (2 labels). `test_r31_guard_and_server_share_the_asset_pattern`
and the m6 font fetches were green from the start — they pin behaviour that was already correct — so their rows
above are the mutation evidence that they can fail at all.
