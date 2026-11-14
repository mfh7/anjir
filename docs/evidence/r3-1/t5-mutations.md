# R3.1 Task 5 — manual mutation records (M5-serve, M5-build)

Method (docs/process.md §2.3(b), plan review 1 finding 11): the changed modules `anjirlib/api/http.py` and
`scripts/ui_checks.py` are class **(b)** because `tests/test_ui.py` spawns subprocesses (`test_ui.py`
`test_real_tree_command_runs_and_reports_by_exit_code`, `TestUiCommand` cases, the `ui_types.py` CLI case), so no
mutmut run is lawful here and none was attempted.

Driver: `python3 -u $TMPDIR/work/mut/m5.py` (log `$TMPDIR/work/mut/m5.log`, machine record
`$TMPDIR/work/mut/m5-results.json`; nothing was added to the tree). Before the first row the driver saved byte
copies of both target files under `$TMPDIR`; saved sha256:

- `anjirlib/api/http.py` `194536b06ea8644b8fb33d074e1a1c9d3a7307f878f7f6085a25d7d1a96ec041`
- `scripts/ui_checks.py` `3e3adbb116fef8d74ed03a4b09ae1dad6a61b2aa0074c457c2d459fa0ed383c5`

Each row applies **one** independent edit (never combined), runs the named command, records the mutated outcome,
restores the saved bytes by writing the saved copy back (never a git write), compares sha256 with the saved copy,
and reruns the identical command. Focused command (`U FILE` = `python3 -m unittest discover -s tests -t tests -p
FILE`): `U test_ui.py` for every row — the only test file that exercises serving and guards. Baseline before the
rows: `U test_ui.py exit=0 OK (Ran 90 tests)`.

A row kills its property only if the mutated run **fails with its named assertion** (not an import or syntax
error) and the identical command is green after the byte-identical restore. Both hold for every row below.

## M5-serve rows (plan M5-serve: "remove woff2 MIME/regex; loosen fullmatch; remove font-src or add remote/data;
## bypass Host/realpath/POST checks individually → U test_ui.py: literal CSP/font bytes/security fixtures fail")

| Row | Target file | Exact edit (mutated) | Command | Failing assertion (mutated) | Revert | Passing rerun |
| --- | --- | --- | --- | --- | --- | --- |
| M5-serve-a remove the woff2 branch of the server asset regex | http.py | `ASSET_RE` extension group `(js|css|woff2)` → `(js|css)` | U test_ui.py | `test_ok_without_token`, `test_r31_font_routes_and_csp`; 2 failures | restore saved bytes | `OK (Ran 90)` |
| M5-serve-b serve fonts with a wrong MIME type | http.py | `"woff2": "font/woff2"` → `"woff2": "font/woff"` | U test_ui.py | `test_ok_without_token`, `test_r31_font_routes_and_csp`; 2 failures | restore | `OK (Ran 90)` |
| M5-serve-c loosen the server asset regex from fullmatch to a prefix match | http.py | `m = ASSET_RE.fullmatch(name)` → `m = ASSET_RE.match(name)` | U test_ui.py | `test_404_paths` (the fixture's real `index-AbC_1-x.js.map` is then served with 200); 1 failure | restore | `OK (Ran 90)` |
| M5-serve-d remove font-src from the CSP | http.py | drop `font-src 'self'; ` from `UI_CSP` | U test_ui.py | `test_r31_font_routes_and_csp` (literal CSP equality); 1 failure | restore | `OK (Ran 90)` |
| M5-serve-e allow a remote font host in the CSP | http.py | `font-src 'self';` → `font-src 'self' https://fonts.example;` | U test_ui.py | `test_r31_font_routes_and_csp` (literal equality, `https:` assertion); 1 failure | restore | `OK (Ran 90)` |
| M5-serve-f allow `data:` font sources in the CSP | http.py | `font-src 'self';` → `font-src 'self' data:;` | U test_ui.py | `test_r31_font_routes_and_csp` (literal equality, `data:` assertion); 1 failure | restore | `OK (Ran 90)` |
| M5-serve-g bypass the Host-first check | http.py | `if host not in LOCAL_HOSTS:` → `if False:` in `_route` | U test_ui.py | `test_foreign_host_403`; 1 failure | restore | `OK (Ran 90)` |
| M5-serve-h bypass the realpath containment check | http.py | `if os.path.isfile(full) and os.path.dirname(real) == root:` → `if os.path.isfile(full):` | U test_ui.py | `test_404_paths`, `test_index_symlink_outside_404`, `test_symlink_outside_404`; 3 failures | restore | `OK (Ran 90)` |
| M5-serve-i bypass the static POST 405 guard | http.py | `if method != "GET":` → `if False:` in `_static` | U test_ui.py | `test_post_405`; 1 failure | restore | `OK (Ran 90)` |

## M5-build rows (plan M5-build: "accept extra/misplaced package or wrong locked version; fonts count as app;
## accept missing/extra face; exempt runtime chunk; bypass CSS URL check for each unsafe form; loosen
## source/HTML/vendor sink guards individually → U test_ui.py: planted package/font/no-JS/runtime/CSS/HTML/
## source/vendor cases fail; B/G checks restored real build")

| Row | Target file | Exact edit (mutated) | Command | Failing assertion (mutated) | Revert | Passing rerun |
| --- | --- | --- | --- | --- | --- | --- |
| M5-build-a1 accept any direct dependency set | ui_checks.py | `check_package`: drop the set comparison (`if not isinstance(got, dict):`) | U test_ui.py | `test_package_dependency_sets`, `test_r31_alias_extra_dependency_and_components_file_are_rejected`, `test_r31_build_tools_must_not_sit_in_dependencies`, `test_r31_the_r3_package_set_is_rejected`; 9 failures | restore saved bytes | `OK (Ran 90)` |
| M5-build-a2 accept an extra direct dependency | ui_checks.py | `check_package`: exact equality → `not set(want) <= set(got)` | U test_ui.py | `test_package_dependency_sets`, `test_r31_alias_extra_dependency_and_components_file_are_rejected`, `test_r31_build_tools_must_not_sit_in_dependencies`; 6 failures | restore | `OK (Ran 90)` |
| M5-build-b1 accept a wrong locked version | ui_checks.py | `check_lock`: `if version != LOCKED[pname]:` → `if False:` | U test_ui.py | `test_lock_versions`, `test_r31_each_locked_version_is_pinned`; 28 failures | restore | `OK (Ran 90)` |
| M5-build-b2 accept an extra package key | ui_checks.py | `check_package`: `for key in EXTRA_PACKAGE_KEYS:` → `for key in ():` | U test_ui.py | `test_package_extra_sections`; 6 failures | restore | `OK (Ran 90)` |
| M5-build-c count the fonts as app chunks instead of their own branch | ui_checks.py | `check_static_set`: `elif name.endswith(".woff2"):` → `elif False:` | U test_ui.py | `test_r31_a_missing_face_is_rejected`, `test_r31_a_wrong_weight_or_style_face_is_rejected`, `test_r31_an_extra_or_duplicate_face_is_rejected`, `test_r31_five_faces_pass_and_are_not_app_chunks`, `test_r31_fonts_alone_with_no_js_are_rejected`, `test_chunk_counts`, `test_extra_and_odd_asset_files`, `test_extra_top_level_entries`, `test_missing_index_or_assets`, `test_symlinked_index_and_assets_dir`, `test_real_tree_command_runs_and_reports_by_exit_code`, `test_valid_fixture_is_clean_for_every_check`, `test_committed_index_and_references`; 31 failures | restore | `OK (Ran 90)` |
| M5-build-d accept a missing font face | ui_checks.py | `check_static_set`: `if fonts != len(FONT_FACES):` → `if False:` | U test_ui.py | `test_r31_a_missing_face_is_rejected`, `test_r31_an_extra_or_duplicate_face_is_rejected`; 6 failures | restore | `OK (Ran 90)` |
| M5-build-e accept a duplicate face | ui_checks.py | `check_static_set`: `if faces.get(face, 0) > 1:` → `if False:` | U test_ui.py | `test_r31_an_extra_or_duplicate_face_is_rejected`; 1 failure | restore | `OK (Ran 90)` |
| M5-build-f exempt the runtime chunk from the full app token scan | ui_checks.py | `scan_chunks`: `tokens = FORBIDDEN_VENDOR if VENDOR_RE.fullmatch(name) else FORBIDDEN_APP` → `()` for a `rolldown-runtime-*` name | U test_ui.py | `test_r31_the_runtime_chunk_is_scanned_like_app_code`; 9 failures | restore | `OK (Ran 90)` |
| M5-build-g1 bypass the CSS URL check for `data:` | ui_checks.py | `_css_font_target`: return `None` when `value.startswith("data:")` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `data:`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g2 bypass the CSS URL check for `http:` | ui_checks.py | `_css_font_target`: return `None` when `value.startswith("http:")` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `http:`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g3 bypass the CSS URL check for `https:` | ui_checks.py | `_css_font_target`: return `None` when `value.startswith("https:")` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `https:`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g4 bypass the CSS URL check for protocol-relative `//` | ui_checks.py | `_css_font_target`: return `None` when `value.startswith("//")` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `//`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g5 bypass the CSS URL check for a `.woff` (not woff2) file | ui_checks.py | `_css_font_target`: return `None` when `value.endswith(".woff")` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `.woff`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g6 bypass the CSS URL check for another extension | ui_checks.py | `_css_font_target`: return `None` when `value.endswith(".png")` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `other extension`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g7 bypass the CSS URL check for a missing file | ui_checks.py | `_css_font_target`: return `None` when `"Gone" in value` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `missing file`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g8 bypass the CSS URL check for a non-font asset name | ui_checks.py | `_css_font_target`: return `None` when `value.endswith(".css")` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `not a font name`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g9 bypass the CSS URL check for another directory | ui_checks.py | `_css_font_target`: return `None` when `value.startswith("/other/")` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `other directory`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g10 bypass the CSS URL check for parent traversal | ui_checks.py | `_css_font_target`: return `None` when `"../" in value` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `parent traversal`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g11 bypass the CSS URL check for a bare foreign name | ui_checks.py | `_css_font_target`: return `None` when `value == "x.woff2"` | U test_ui.py | `test_r31_each_unsafe_url_form_is_rejected` (label `bare foreign`); 1 failure | restore | `OK (Ran 90)` |
| M5-build-g12 bypass the built-CSS `@import` check | ui_checks.py | `check_css_urls`: `if CSS_IMPORT_RE.search(text):` → `if False:` | U test_ui.py | `test_r31_at_import_in_built_css_is_rejected`; 4 failures | restore | `OK (Ran 90)` |
| M5-build-g13 bypass the CSS existing-file check | ui_checks.py | `_css_font_target`: the `islink`/`isfile` "does not exist" branch → `if False:` | U test_ui.py | `test_r31_a_symlinked_css_reference_is_not_an_existing_font`, `test_r31_each_unsafe_url_form_is_rejected`; 2 failures | restore | `OK (Ran 90)` |
| M5-build-h1 loosen the source sink scan to one token | ui_checks.py | `scan_sources`: `FORBIDDEN_APP` → `FORBIDDEN_APP[:1]` | U test_ui.py | `test_every_forbidden_token_is_found_in_source_and_in_app_chunk`, `test_index_html_source_is_scanned`, `test_only_ts_and_tsx_are_source_files`, `test_real_tree_command_runs_and_reports_by_exit_code`; 11 failures | restore | `OK (Ran 90)` |
| M5-build-h2 bypass the source href/src/srcDoc attribute scan | ui_checks.py | `scan_sources`: `SRC_ATTR_RE.finditer(text)` → `finditer("")` | U test_ui.py | `test_href_src_and_srcdoc_attributes_in_source`; 5 failures | restore | `OK (Ran 90)` |
| M5-build-h3 bypass the vendor sink scan | ui_checks.py | `scan_chunks`: vendor chunk token list → `()` | U test_ui.py | `test_every_vendor_forbidden_token_is_found_in_vendor_chunk_only`, `test_planted_app_innerhtml_and_vendor_eval_report_their_own_paths`; 8 failures | restore | `OK (Ran 90)` |
| M5-build-h4 let an HTML reference name a font (widened pattern in `check_html`) | ui_checks.py | `_asset_ref`: `HTML_REF_RE` → `ASSET_RE` | U test_ui.py | `test_r31_a_font_reference_in_html_is_rejected`; 2 failures | restore | `OK (Ran 90)` |
| M5-build-h5 allow an inline script in the built HTML | ui_checks.py | `_page_common`: `if s["text"].strip():` → `if False:` | U test_ui.py | `test_each_html_violation`, `test_source_html_entry`; 2 failures | restore | `OK (Ran 90)` |
| M5-build-i1 accept a build with no app chunk | ui_checks.py | `check_static_set`: `if app < 1:` → `if False:` | U test_ui.py | `test_r31_fonts_alone_with_no_js_are_rejected`, `test_chunk_counts`; 2 failures | restore | `OK (Ran 90)` |
| M5-build-i2 accept a wrong vendor chunk count | ui_checks.py | `check_static_set`: `if vendor != 1:` → `if False:` | U test_ui.py | `test_r31_fonts_alone_with_no_js_are_rejected`, `test_chunk_counts`; 2 failures | restore | `OK (Ran 90)` |
| M5-build-i3 accept a second stylesheet | ui_checks.py | `check_static_set`: `if css > 1:` → `if False:` | U test_ui.py | `test_chunk_counts`; 1 failure | restore | `OK (Ran 90)` |
| M5-build-j drop `ui/src/fonts.css` from the required files | ui_checks.py | `REQUIRED_FILES` loses `"ui/src/fonts.css"` | U test_ui.py | `test_required_files_and_public_dir`; 1 failure | restore | `OK (Ran 90)` |
| M5-build-k let a `components.json` exist | ui_checks.py | `FORBIDDEN_FILES` drops `"ui/components.json"` | U test_ui.py | `test_r31_alias_extra_dependency_and_components_file_are_rejected`; 1 failure | restore | `OK (Ran 90)` |
| M5-build-l drop `assetsInlineLimit: 0` from the Vite-config guard | ui_checks.py | `check_vite_config`: the `assetsInlineLimit` search → `if False:` | U test_ui.py | `test_r31_vite_config_keeps_the_local_tailwind_plugin_and_no_inline_limit`; 1 failure | restore | `OK (Ran 90)` |
| M5-build-m drop the local `tailwindcss()` plugin import requirement | ui_checks.py | `check_vite_config`: the `@tailwindcss/vite` import search → `if False:` | U test_ui.py | `test_r31_vite_config_keeps_the_local_tailwind_plugin_and_no_inline_limit`; 1 failure | restore | `OK (Ran 90)` |

Gap found and fixed while running these rows (recorded in `plan-ambiguities.md` "Task 5"):

- **M5-serve-c** originally **survived**: every `.map` path in the fixture pointed at a file that did not exist,
  so `ASSET_RE.match` and `ASSET_RE.fullmatch` both answered 404 and the mutation removed no property. Fixed by
  planting real prefix-matching files (`assets/index-AbC_1-x.js.map`, `assets/index-AbC_1-x.css.map`,
  `assets/ibm-plex-sans-latin-400-normal-AbC1.woff2.map`) in `TestUiStatic`; the row now fails `test_404_paths`.
- **M5-build-j** and **M5-build-m** originally **survived**: `REQUIRED_FILES` was only tested through a loop over
  its own contents, and the `@tailwindcss/vite` *import* check was shadowed by the `plugins: [...]` shape check.
  Fixed by asserting `ui/src/fonts.css` literally in `test_required_files_and_public_dir` and by removing the
  import (not the call) in the Vite test.

Two clause-deletion variants of the CSS rows were tried first and **survived**, and were replaced by the honest
per-form bypass rows above: deleting `SCHEME_RE.match(value)` or `value.startswith("//")` alone leaves each form
still rejected by a later branch of `_css_font_target` (the `/`-in-value branch or the `FONT_RE` branch), so the
clause alone does not carry the property. The guard has deliberately redundant rejection paths; each unsafe form
is killed above by bypassing the check for **that form**.

## Driver log

`python3 -u $TMPDIR/work/mut/m5.py` (on the tree carrying Task 5's product, guard, test, config and build work):

```
saved anjirlib/api/http.py sha256=194536b06ea8644b8fb33d074e1a1c9d3a7307f878f7f6085a25d7d1a96ec041
saved scripts/ui_checks.py sha256=3e3adbb116fef8d74ed03a4b09ae1dad6a61b2aa0074c457c2d459fa0ed383c5
baseline U test_ui.py exit=0 OK
### M5-serve-a remove the woff2 branch of the server asset regex
mutated  U test_ui.py exit=1 FAILED (failures=2) || test_ok_without_token; test_r31_font_routes_and_csp
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-serve-b serve fonts with a wrong MIME type
mutated  U test_ui.py exit=1 FAILED (failures=2) || test_ok_without_token; test_r31_font_routes_and_csp
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-serve-c loosen the server asset regex from fullmatch to a prefix match
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_404_paths
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-serve-d remove font-src from the CSP
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_font_routes_and_csp
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-serve-e allow a remote font host in the CSP
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_font_routes_and_csp
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-serve-f allow data: font sources in the CSP
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_font_routes_and_csp
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-serve-g bypass the Host-first check
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_foreign_host_403
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-serve-h bypass the realpath containment check
mutated  U test_ui.py exit=1 FAILED (failures=3) || test_404_paths; test_index_symlink_outside_404; test_symlink_outside_404
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-serve-i bypass the static POST 405 guard
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_post_405
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-a1 accept any direct dependency set
mutated  U test_ui.py exit=1 FAILED (failures=9) || test_package_dependency_sets; test_r31_alias_extra_dependency_and_components_file_are_rejected; test_r31_build_tools_must_not_sit_in_dependencies; test_r31_the_r3_package_set_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-a2 accept an extra direct dev dependency
mutated  U test_ui.py exit=1 FAILED (failures=6) || test_package_dependency_sets; test_r31_alias_extra_dependency_and_components_file_are_rejected; test_r31_build_tools_must_not_sit_in_dependencies
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-b1 accept a wrong locked version
mutated  U test_ui.py exit=1 FAILED (failures=28) || test_lock_versions; test_r31_each_locked_version_is_pinned
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-b2 accept any extra package key
mutated  U test_ui.py exit=1 FAILED (failures=6) || test_package_extra_sections
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-c count the five fonts as app chunks instead of their own branch
mutated  U test_ui.py exit=1 FAILED (failures=31) || test_r31_a_missing_face_is_rejected; test_r31_a_wrong_weight_or_style_face_is_rejected; test_r31_an_extra_or_duplicate_face_is_rejected; test_r31_five_faces_pass_and_are_not_app_chunks; test_r31_fonts_alone_with_no_js_are_rejected; test_chunk_counts; test_extra_and_odd_asset_files; test_extra_top_level_entries; test_missing_index_or_assets; test_symlinked_index_and_assets_dir; test_real_tree_command_runs_and_reports_by_exit_code; test_valid_fixture_is_clean_for_every_check; test_committed_index_and_references
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-d accept a missing font face
mutated  U test_ui.py exit=1 FAILED (failures=6) || test_r31_a_missing_face_is_rejected; test_r31_an_extra_or_duplicate_face_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-e accept a duplicate face
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_an_extra_or_duplicate_face_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-f exempt the runtime chunk from the full app token scan
mutated  U test_ui.py exit=1 FAILED (failures=9) || test_r31_the_runtime_chunk_is_scanned_like_app_code
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g1 bypass the CSS URL check for data:
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g2 bypass the CSS URL check for http:
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g3 bypass the CSS URL check for https:
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g4 bypass the CSS URL check for a protocol-relative //
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g5 bypass the CSS URL check for a .woff (not woff2) file
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g6 bypass the CSS URL check for another extension
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g7 bypass the CSS URL check for a missing file
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g8 bypass the CSS URL check for a non-font asset name
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g9 bypass the CSS URL check for another directory
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g10 bypass the CSS URL check for parent traversal
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g11 bypass the CSS URL check for a bare foreign name
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g12 bypass the built-CSS @import check
mutated  U test_ui.py exit=1 FAILED (failures=4) || test_r31_at_import_in_built_css_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-g13 bypass the CSS existing-file check
mutated  U test_ui.py exit=1 FAILED (failures=2) || test_r31_a_symlinked_css_reference_is_not_an_existing_font; test_r31_each_unsafe_url_form_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-h1 loosen the source sink scan to one token
mutated  U test_ui.py exit=1 FAILED (failures=11) || test_every_forbidden_token_is_found_in_source_and_in_app_chunk; test_index_html_source_is_scanned; test_only_ts_and_tsx_are_source_files; test_real_tree_command_runs_and_reports_by_exit_code
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-h2 bypass the source href/src/srcDoc attribute scan
mutated  U test_ui.py exit=1 FAILED (failures=5) || test_href_src_and_srcdoc_attributes_in_source
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-h3 bypass the vendor sink scan
mutated  U test_ui.py exit=1 FAILED (failures=8) || test_every_vendor_forbidden_token_is_found_in_vendor_chunk_only; test_planted_app_innerhtml_and_vendor_eval_report_their_own_paths
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-h4 let an HTML reference name a font (widened pattern in check_html)
mutated  U test_ui.py exit=1 FAILED (failures=2) || test_r31_a_font_reference_in_html_is_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-h5 allow an inline script in the built HTML
mutated  U test_ui.py exit=1 FAILED (failures=2) || test_each_html_violation; test_source_html_entry
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-i1 accept a build with no app chunk
mutated  U test_ui.py exit=1 FAILED (failures=2) || test_r31_fonts_alone_with_no_js_are_rejected; test_chunk_counts
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-i2 accept a wrong vendor chunk count
mutated  U test_ui.py exit=1 FAILED (failures=2) || test_r31_fonts_alone_with_no_js_are_rejected; test_chunk_counts
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-i3 accept a second stylesheet
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_chunk_counts
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-j drop the required ui/src/fonts.css entry
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_required_files_and_public_dir
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-k let a components.json exist
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_alias_extra_dependency_and_components_file_are_rejected
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-l drop assetsInlineLimit: 0 from the Vite-config guard
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_vite_config_keeps_the_local_tailwind_plugin_and_no_inline_limit
restored U test_ui.py exit=0 OK (identical bytes: True)
### M5-build-m drop the local tailwindcss plugin requirement
mutated  U test_ui.py exit=1 FAILED (failures=1) || test_r31_vite_config_keeps_the_local_tailwind_plugin_and_no_inline_limit
restored U test_ui.py exit=0 OK (identical bytes: True)
final anjirlib/api/http.py sha256=194536b06ea8644b8fb33d074e1a1c9d3a7307f878f7f6085a25d7d1a96ec041 identical=True
final scripts/ui_checks.py sha256=3e3adbb116fef8d74ed03a4b09ae1dad6a61b2aa0074c457c2d459fa0ed383c5 identical=True
RESULT rows=42 survived=none
```

## After the M5-build rows: B and G on the restored real build

Run in this order on the byte-identical restored tree (both target files' sha256 equal their saved copies above):

- `pnpm --dir ui test < /dev/null` → exit 0, `# tests 41 / # pass 41 / # fail 0`.
- `pnpm --dir ui build < /dev/null` → exit 0, `✓ 22 modules transformed.`, `✓ built in 78ms`.
- `python3 scripts/ui_checks.py --root .` → exit 0, prints `ok`.
- B a second time → exit 0; the full path set and the name/size listing under `anjirlib/ui/static/` are identical
  to the first build (see both listings below), and no stale or untracked emitted asset remains.

## Build listings: B run 1 and B run 2 (identical)

Run 1 (`pnpm --dir ui build`, exit 0):

```
14708 anjirlib/ui/static/assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
14888 anjirlib/ui/static/assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
22588 anjirlib/ui/static/assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
24184 anjirlib/ui/static/assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
24252 anjirlib/ui/static/assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
1242 anjirlib/ui/static/assets/index-Bg0eRplh.css
13780 anjirlib/ui/static/assets/index-bPpSb_c6.js
218773 anjirlib/ui/static/assets/vendor-O0ULxr_i.js
```

Run 2 (`pnpm --dir ui build`, exit 0):

```
14708 anjirlib/ui/static/assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
14888 anjirlib/ui/static/assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
22588 anjirlib/ui/static/assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
24184 anjirlib/ui/static/assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
24252 anjirlib/ui/static/assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
1242 anjirlib/ui/static/assets/index-Bg0eRplh.css
13780 anjirlib/ui/static/assets/index-bPpSb_c6.js
218773 anjirlib/ui/static/assets/vendor-O0ULxr_i.js
```

`diff` of the two full path sets (`find anjirlib/ui/static -mindepth 1 | sort`) is empty. `diff` of the two
name/size listings is empty. sha256 of every emitted file also matched between the two builds. `index.html` (0.44
kB) is the ninth static file, unchanged by both runs; its sha256 is
`9abf3991c0be3d4402705ee0785e8737e72df4ee0ab6d07c17c228d8bc7e6694` (re-verified after the Tailwind dry run in
`plan-ambiguities.md` "Task 5" item 6; the whole file set was byte-identical again).

`git status --short anjirlib/ui/static` after the second build shows the two old R3 emitted files as deleted
(`index-Ctf73p-U.js`, `index-Di0g_Ns-.css`), the modified `index.html`, and exactly the seven new untracked emitted
files above (five fonts, one CSS, one app JS) — no stale or extra emitted asset. `vendor-O0ULxr_i.js` keeps its
committed name.
