OK

# R3.1 Task 5 code review 1 (code-reviewer, strict)

Scope: the single commit `9c56f2c..df93fcb` on `r3-1` (code, rebuilt `anjirlib/ui/static/`, package files and the
Task 5 evidence under `docs/evidence/r3-1/`). Checked against plan `docs/plans/2026-11-04-anjir-r3-1.md` Task 5,
Global Constraints, "Baseline and gates" and mutation rows M5-serve / M5-build; spec
`docs/specs/2026-11-04-anjir-r3-1-design.md` R4-R7 and AC6-AC8; the 2026-11-04 rows of `docs/decisions.md`; the
briefs `t5-developer-brief.md` and `t5-finish-developer-brief.md`; plan review 1 findings 1, 2, 4, 7, 8, 11;
`t5-mutations.md`, `plan-ambiguities.md` "Task 5", `t5-pm-gate.md`, `t5-containment.md`.

Verdict for the whole review: `OK`. Neither half has a blocking defect. There are seven minor findings (m1-m7).
Every mutation I applied was killed, the frozen-lockfile build in my own copy reproduces the committed static
directory byte for byte, and no route serves or leaks a path outside the static directory.

## Commands run (shared by both halves)

My copy: `/home/user/anjir` at detached `df93fcb` for the Python checks and mutations, plus a second clone at
`df93fcb` used only for the pnpm install/build and the guard probes. The only install was
`pnpm --dir ui install --frozen-lockfile` inside that clone. This environment already had pnpm 10.28.0 and
node v22.23.4. The author gate used pnpm 11.20.0.

```
$ python3 -m unittest discover -s tests -t tests -p test_ui.py
Ran 90 tests in 7.112s
OK
$ python3 scripts/ui_checks.py --root .
ok                                   (exit 0)
$ python3 scripts/ui_types.py > tmp.ts && diff -q tmp.ts ui/src/api-types.ts
(no difference: generated types are unchanged and match the committed file)

# second clone at df93fcb
$ pnpm --dir ui install --frozen-lockfile
+ tailwindcss 4.3.4 / + typescript 7.0.2 / + vite 8.3.5 ... Done in 1.6s using pnpm v10.28.0
$ pnpm --dir ui test
# tests 41  # pass 41  # fail 0
$ pnpm --dir ui build
../anjirlib/ui/static/index.html                                              0.44 kB
../anjirlib/ui/static/assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2   14.70 kB
../anjirlib/ui/static/assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2   14.88 kB
../anjirlib/ui/static/assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2   22.58 kB
../anjirlib/ui/static/assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2   24.18 kB
../anjirlib/ui/static/assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2   24.25 kB
../anjirlib/ui/static/assets/index-Bg0eRplh.css                               1.24 kB
../anjirlib/ui/static/assets/index-bPpSb_c6.js                               13.78 kB
../anjirlib/ui/static/assets/vendor-O0ULxr_i.js                             218.77 kB
✓ built in 356ms
$ git status --porcelain                                   (empty: no diff, no untracked emitted asset)
$ (cd anjirlib/ui/static && find . -type f | sort | xargs sha256sum) | diff - docs/evidence/r3-1/t5-static-sha256.txt
(no difference: all 9 files byte-identical to the committed build and the recorded hashes)
$ python3 scripts/ui_checks.py --root .     (on the rebuilt tree)
ok
```

The built CSS contains exactly five `url(` targets:
`/ui/assets/ibm-plex-{sans-latin-400,500,600,mono-latin-400,500}-normal-<hash>.woff2`. It has no `@import`, no
`data:` URL and no `.woff`.

I served the committed build through the real `make_server` with the default `UI_STATIC`, using a one-off script in
my scratch area built on `tests/test_ui.py`'s `Base`. Every asset under `assets/` returned 200 with the right
Content-Type, a body byte-equal to the file, and `Content-Security-Policy` equal to the test's `CSP_LITERAL`. The
five woff2 files returned `font/woff2` and start with `wOF2`.

Mutations: I wrote my own driver (`python3 -u`). It saves each file's bytes, applies one edit, runs
`U test_ui.py`, writes the saved bytes back, checks the sha256 matches the saved copy, and only then starts the next
row. It made no git writes. Final state: `restored: OK` and `git status --porcelain` empty. The rows are listed in
the two halves below.

---

## Half A: TypeScript build (`ui/package.json`, `ui/pnpm-lock.yaml`, `ui/vite.config.ts`, `ui/src/fonts.css`, `ui/src/main.tsx`, built `anjirlib/ui/static/`, build/CSS/package guards in `scripts/ui_checks.py`)

Verdict: `OK`

### What I checked

- **R6 package sets.** `ui/package.json` holds exactly the 13 dependencies and 7 devDependencies of the R6 table.
  `tailwindcss` and `@tailwindcss/vite` are both 4.3.4 and sit in devDependencies only. Every new package uses an
  exact specifier. The R3 caret specifiers (React, types, Vite, TypeScript) are unchanged, and the lock pins each of
  them to the R6 version (19.3.1, 19.3.0, 6.1.2, 7.0.2, 8.3.5). There are no extra package keys, no `ui/public`, no
  `components.json`, no `paths`, and no icon library. `@radix-ui/*` is limited to the six listed packages (m4).
- **Lock file.** It contains no tarball, git, `file:` or `link:` resolutions, and the frozen-lockfile install
  succeeded.
- **`ui/vite.config.ts`.** It uses the local `tailwindcss()` plugin with `assetsInlineLimit: 0`. It has no alias and
  no CDN reference. `base`, `outDir`, the vendor split and `modulePreload` are unchanged.
- **`ui/src/fonts.css`.** It declares exactly five `@font-face` rules: Sans 400/500/600 and Mono 400/500, all latin,
  normal, woff2 only, imported from `@fontsource/*/files/`. `main.tsx` imports it before `app.css`.
- **Static set.** It matches R7 exactly: `index.html`, five fonts, one app chunk, one vendor chunk and one CSS file.
  This build emits no `rolldown-runtime-*.js`. Any such chunk would land in the app branch and be scanned with
  `FORBIDDEN_APP`, and `test_r31_the_runtime_chunk_is_scanned_like_app_code` covers that case.
- **Committed static vs. sources.** A frozen-lockfile rebuild reproduces it byte for byte (above). The JS chunk was
  renamed (`index-Ctf73p-U.js` → `index-bPpSb_c6.js`) with identical bytes. That is consistent with the chunk hash
  depending on the changed CSS import graph, and the rebuild reproduces the new name.
- **Guards.** `check_static_set` has its own font branch, and fonts never count toward `app`. A missing, extra,
  duplicate, wrong-weight, italic, cyrillic, `.woff` or `.woff2.map` face is each rejected with its own message
  (plan review finding 8). `check_css_urls` rejects every m6 form: data:, http:, https:, `//`, `.woff`, another
  extension, a missing file, a symlinked file, a non-font asset, another directory, `../` and a bare foreign name.
  It also rejects `@import` in built CSS (finding 7). `_asset_ref` keeps HTML references to JS/CSS only
  (`HTML_REF_RE`, finding 7).
- **Plan ambiguity 6.** The Tailwind plugin is wired but nothing imports Tailwind yet, so the CSS is only 1.2 kB.
  This is consistent with R6 and R7, which pin only the plugin and the font/URL rules. The developer verified that
  the spike's `@import "tailwindcss"` path still passes G. I accept this reading.

### M5-build spot checks (own runs; every row killed, every restore byte-identical)

```
B1 font allowed in HTML refs (_asset_ref HTML_REF_RE -> ASSET_RE): exit=1 FAILED (failures=2) failing=['test_r31_a_font_reference_in_html_is_rejected']
B2 @import in built CSS allowed:                   exit=1 FAILED (failures=4) failing=['test_r31_at_import_in_built_css_is_rejected']
B3 CSS url existence check removed:                exit=1 FAILED (failures=2) failing=['test_r31_a_symlinked_css_reference_is_not_an_existing_font', 'test_r31_each_unsafe_url_form_is_rejected']
B4 assetsInlineLimit not required:                 exit=1 FAILED (failures=1) failing=['test_r31_vite_config_keeps_the_local_tailwind_plugin_and_no_inline_limit']
B5 components.json allowed:                        exit=1 FAILED (failures=1) failing=['test_r31_alias_extra_dependency_and_components_file_are_rejected']
B6 @tailwindcss/vite import not required:          exit=1 FAILED (failures=1) failing=['test_r31_vite_config_keeps_the_local_tailwind_plugin_and_no_inline_limit']
B7 dev/dep sets merged (build tool may sit in deps): exit=1 FAILED (failures=6) failing=['test_package_dependency_sets', 'test_r31_build_tools_must_not_sit_in_dependencies', 'test_r31_the_r3_package_set_is_rejected']
```

B1, B2 and B4-B6 repeat rows h4, g12, l, k and m of `t5-mutations.md`. B3 and B7 are mutations of my own
(B3 is close to row g13). All results agree with the developer's record.

### Findings (Half A)

- **m1 (minor): an unclosed `url(` in built CSS is not checked.** `CSS_URL_RE = url\(\s*(?P<target>[^)]*?)\s*\)`
  (`scripts/ui_checks.py:57`) only matches a closed parenthesis. CSS closes an unterminated `url(` at end of file,
  so a final `a{background:url(data:image/png;base64,AAAA` with no `)` is a real `url(` that the guard never sees.
  I ran `check_css_urls` on the rebuilt CSS with that line appended: it returned `[]`. Minor, not blocking: the
  minifier always writes closed `url()`, every closed form m6 names is rejected and tested, and the served
  `font-src 'self'` and `default-src 'none'` block such a load anyway. Still, m6 says every `url(`.
  Fix: count `re.findall(r"url\(", text, re.I)` and report a problem when it differs from the number of
  `CSS_URL_RE` matches. Alternatively, let the pattern end on `\)|\Z`. Add one planted case.
- **m2 (minor): CSS escapes and `image-set("…")` strings bypass the text guards.** Each of the following returned
  `[]` from `check_css_urls` when appended to the built CSS: `u\72l(https://evil.example/x.png)` (a CSS-escaped
  `url`), `@\69mport "https://e/x.css"` (an escaped `@import`), and `image-set("https://evil.example/x.png" 1x)`
  (a URL with no `url(` token). None of these is a literal `url(`/`@import`, so m6 and finding 7 do not strictly
  require catching them, and CSP `default-src 'none'` blocks the loads. Fix (optional): reject any backslash escape
  in built CSS (minified Tailwind and fontsource output has none), and reject `image-set(` with a quoted string.
- **m3 (minor): `check_vite_config` is a regex check that a quoted key or computed value gets past.**
  `resolve: { "alias": { "@": "/src" } }` passes, because `\balias\s*:` needs `:` right after `alias`, and a
  shorthand `resolve: { alias }` passes too. `assetsInlineLimit: 0.5 * 8192` passes, because `0\b` matches the `0`
  of `0.5`. I applied both to the clone's config and `check_vite_config` returned `[]` for each. The inline-limit
  regression would still be caught after B, by `check_static_set` (font count) and `check_css_urls` (data: URL). An
  alias would be caught by nothing after B, but R6's ban on `@/` is also enforced by the exact tsconfig (no
  `paths`), so TypeScript files using `@/` would fail `tsc --noEmit`. Fix: reject `\balias\b` anywhere in the
  comment-stripped code, and require `assetsInlineLimit\s*:\s*0\s*[,}\n]`. Add the quoted-key and `0.5` plants.
- **m4 (minor): woff2 content is not checked.** `check_static_set` accepts any regular file whose name matches
  `FONT_RE`. A zero-byte or non-woff2 file named like a face passes. R7 says "regular woff2 files". The build always
  emits real fontsource bytes, so this is hardening only. Fix: require the first four bytes to be `wOF2`. The
  fixture fonts already start with `wOF2`.
- **m5 (minor): the evidence records pnpm 11.20.0 for the author gate.** My reproduction used pnpm 10.28.0 and
  produced an identical static set. This needs no change and is recorded so QA knows reproducibility was confirmed
  on a second pnpm major.

---

## Half B: Python serving and guards (plan review finding 4: `anjirlib/api/http.py`, `scripts/ui_checks.py` guard logic, `tests/test_ui.py`)

Verdict: `OK`

### What I checked

- **`anjirlib/api/http.py:17-21`.**
  - `ASSET_RE` is `[A-Za-z0-9][A-Za-z0-9_-]*\.(js|css|woff2)`, used with `fullmatch` (`:133`).
  - `UI_TYPES` adds `"woff2": "font/woff2"`.
  - `UI_CSP` is the m5 literal exactly: `default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`.
    I compared it character by character with the spec and with `tests/test_ui.py:10` `CSP_LITERAL`, which the
    test also asserts against a second inline literal (`:98-100`).
- **Nothing else in the route changed.**
  - Host is checked before the static branch (`:162-166`), and GET is unauthenticated.
  - Non-GET returns 405 (`:125-126`).
  - No file path is joined before the `fullmatch`.
  - The realpath check requires `isfile` and that `dirname(realpath) == realpath(assets)`, so a symlink that leaves
    the directory and any nested path return 404 (`:139-148`).
  - The headers are the same six (`:150-153`).
  - 404 bodies name the URL path only, never a file path.
- **Path traversal.** I found no path outside `UI_STATIC/assets` (or `index.html`) that can be served.
  - A name containing `/`, `.`-prefixed, `%`-encoded, `\\`, `NUL`-encoded or of the wrong case fails the full match.
  - A symlink that resolves outside fails the dirname comparison.
  - A directory named like an asset fails `isfile`.
  - A symlink to another file inside `assets/` would be served. That is the same file set and is not a leak.
- **Tests (AC6).**
  - `test_r31_font_routes_and_csp`, `test_ok_without_token` (all five fixture faces, byte-for-byte, `font/woff2`,
    all headers) and `test_foreign_host_403` (font path included) are present.
  - `test_post_405` covers a font path, and `test_404_paths` covers font traversal, percent-encoding, nesting,
    `.woff`, `.WOFF2`, a wrong weight, a symlink and `.woff2.map`.
  - The `.map` files now exist on disk, so a prefix match is observable.
  - `TestUiCommittedBuild` runs the five guards on the real tree and fetches every reference in `index.html`.
- **Guard logic (`scripts/ui_checks.py`).** Each function can be read on its own, as finding 4 asks. `run_all`
  adds `check_vite_config` and `check_css_urls` to the existing chain and no check was removed.
  `parse_importers`, `check_package` and `check_lock` are unchanged apart from the new constants.

### M5-serve spot checks (own runs; every row killed, every restore byte-identical)

```
S1 woff2 MIME -> application/octet-stream:   exit=1 FAILED (failures=2) failing=['test_ok_without_token', 'test_r31_font_routes_and_csp']
S2 realpath containment dropped (isfile only): exit=1 FAILED (failures=3) failing=['test_404_paths', 'test_index_symlink_outside_404', 'test_symlink_outside_404']
S3 CSP script-src relaxed with 'unsafe-inline': exit=1 FAILED (failures=1) failing=['test_r31_font_routes_and_csp']
S4 static branch accepts POST:                 exit=1 FAILED (failures=1) failing=['test_post_405']
S5 Host check moved after the static branch:   exit=1 FAILED (failures=1) failing=['test_foreign_host_403']
restored: OK
```

S2 repeats `t5-mutations.md` row M5-serve-h. S1, S3, S4 and S5 are variants of my own (rows b, d-f, i and g use
different edits). All were killed.

### Findings (Half B)

- **m6 (minor): no test fetches the committed fonts through the server.** AC6 ends: "Test against a literal
  expected CSP and committed font routes, not only production-constant equality." The font route tests run against
  the `TestUiStatic` fixture directory. `TestUiCommittedBuild.test_committed_index_and_references`
  (`tests/test_ui.py:207-229`) fetches only the references in `index.html`, which are JS and CSS. The five committed
  woff2 files are reached only from the CSS and are never requested over HTTP. `check_ok`
  (`tests/test_ui.py:81`) also compares the CSP header with `self.api.UI_CSP`, but `test_r31_font_routes_and_csp`
  covers the literal separately.
  - Why minor: the server code is the same code the fixture test exercises, and `check_static_set` (run in that test)
    requires the committed fonts to match a pattern the server accepts. My one-off run of the real server on the
    committed tree served all five with 200, `font/woff2`, identical bytes and the literal CSP. So no wrong
    implementation can pass today.
  - Why still raised: "committed font routes" reads most naturally as exactly this request.
  - Fix: in `test_committed_index_and_references`, also collect `/ui/assets/*.woff2` from the committed CSS
    (`url(` targets) and GET each one. Assert 200, `content-type == "font/woff2"`, a body equal to the file, and
    `content-security-policy == CSP_LITERAL`.
- **m7 (minor): the server and the guard each define `ASSET_RE`, and nothing ties them together.**
  `scripts/ui_checks.py:48` says "same shape as http.py ASSET_RE", but no test asserts
  `ui_checks.ASSET_RE.pattern == http.ASSET_RE.pattern`. If one were widened or narrowed alone, the guard could
  accept a committed asset that the server returns 404 for. m6's fix would catch that for fonts. A one-line
  equality assertion would catch it for every type. Fix: add the assertion to `TestUiCommittedBuild`, or compare
  against the literal R5 pattern in both modules.

---

## Process and evidence

- **Mutation records.** `t5-mutations.md` lists 9 M5-serve and 33 M5-build rows, none surviving. The developer
  replaced three survivors (M5-serve-c, M5-build-j, M5-build-m) with real test repairs, and said openly that two
  redundant clause-deletion variants survived. This follows class (b) of §2.3 and finding 11: by hand, no mutmut,
  restores from bytes, no git writes. My 12 rows agree with the record.
- **PM gate.** `t5-pm-gate.md` records the frozen-lockfile install, three byte-identical builds, T, G and the full
  suite (2199 OK). My reproduction agrees on everything I could rerun. I did not rerun the full suite.
- **Containment and ambiguities.** `t5-containment.md` records no write outside the worktree. The six
  `plan-ambiguities.md` "Task 5" notes are each consistent with the plan, the spec and the dispositions. Note 1, the
  fixture rewrite, is required by finding 1, and `PinFixture`, `RichFixture` and the CLI goldens are untouched.
- **Out of scope here.** I made no judgement about §2.17 seat routing beyond confirming that this review ran in the
  code-review seat.

None of m1-m7 makes Task 5 wrong against the plan, spec or dispositions, and none lets a wrong implementation pass
today. They can be addressed in a later task or in a review-minors commit, as was done for Tasks 3 and 4.
