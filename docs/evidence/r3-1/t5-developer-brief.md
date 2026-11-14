# R3.1 Task 5 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t5.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing: never run `pnpm add`, `pnpm install`, `pnpm update`, `npm`, `npx` or `pnpm dlx`. Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 5 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Close font/security guards and produce the first compatible build"), exactly as that section, its Global Constraints, its Baseline and gates section and its Mutations rows M5-serve and M5-build say. Read before writing: the Task 5 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R4-R7 and AC6-AC8; `docs/evidence/r3-1/package-spike.md` (version authority and what the spike build emitted); `anjirlib/api/http.py` (asset route, MIME, CSP, Host/realpath/POST discipline); `scripts/ui_checks.py`; `tests/test_ui.py` (`UiChecksBase`, `PinFixture`, `RichFixture`); `ui/vite.config.ts`, `ui/src/main.tsx`.

Tasks 1-4 are committed; do not change their behaviour or tests.

The pm already ran the approved install in this worktree. `ui/package.json`, `ui/pnpm-lock.yaml` and `ui/node_modules` now hold the exact package set; their diff stays uncommitted. You never edit `ui/package.json` or `ui/pnpm-lock.yaml`. If either is absent or differs from the exact R6 set (spec R6, spike versions, `tailwindcss` and `@tailwindcss/vite` in `devDependencies`), stop with `blocked: <what differs>`.

Binding dispositions (they win over the plan where they differ):
- Plan review 1, finding 1: Task 5 rewrites the guard fixture `UiChecksBase.PACKAGE`/`LOCK`/`ASSETS`; the R3 package set becomes a planted rejection. Plan line 25 protects only CLI golden files, `PinFixture`, `RichFixture`.
- Finding 2: the pm ran the install (above); absent or different means `blocked:`.
- Finding 4: Task 5 stays one task; the review checks the Python guard half explicitly, so keep the Python guard and serving changes readable on their own.
- Finding 7: built CSS has no `@import`; `check_html` keeps a JS/CSS-only pattern; plant an `@import` and a font `<script>`/`modulepreload` and show each rejected.
- Finding 8: the font branch identifies the five faces by name (Sans 400/500/600, Mono 400/500, latin, normal); plant a duplicate face and a wrong weight and show each rejected.
- Finding 11: mutation class (b) for the server and guard modules, because their test files spawn subprocesses (docs/process.md §2.3): run M5-serve and M5-build by hand (apply, run the named test, confirm failure, restore from saved bytes, never via git); no mutmut. Run a mutation script with `python3 -u` so its log shows progress. After the M5-build rows, rerun B and G on the restored real build.
- Spec m4: components without a Radix package in the list (Label included) are native elements; no other `@radix-ui/*`.
- Spec m5: the literal CSP is exactly `default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`, tested as a literal independent of the production constant.
- Spec m6: `ui_checks.py` checks every `url(` in built CSS is a local `woff2` asset under `/ui/assets/` (or the relative equivalent); plant each unsafe form (data:, http:, https:, protocol-relative `//`, `.woff`, another extension, a missing file) and show each rejected.
- The spike build emitted a `rolldown-runtime-<hash>.js` chunk with a `modulepreload` link: it counts as an app chunk and all its tokens are scanned like app code; do not exempt it.
- `scripts/ui_types.py` stays unchanged unless a supported-type regression is proved; add no map/minimum schema support.

Files you may change: `anjirlib/api/http.py`, `scripts/ui_checks.py`, `tests/test_ui.py`, `ui/vite.config.ts`, new `ui/src/fonts.css`, the import in `ui/src/main.tsx`, generated `ui/src/api-types.ts` (only by `python3 scripts/ui_types.py`), and the build output `anjirlib/ui/static/index.html` and `anjirlib/ui/static/assets/*` (only by B). Checkpoints to `.devrun/r3-1/progress.md`, ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 5" heading (append; never rewrite earlier headings), mutation records to `.devrun/r3-1/t5-mutations.md`.

Order: write the red fixture tests first and run them red; align guards, config and font imports; regenerate types; build; run the checks.

## Checks before you stop

Run from the writable root:
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: green.
- `pnpm --dir ui test < /dev/null` (T), `pnpm --dir ui build < /dev/null` (B), `python3 scripts/ui_checks.py --root .` (G): all exit 0.
- B a second time: the full file set and hashed names under `anjirlib/ui/static/` are identical to the first build, and no stale or untracked emitted asset remains. Record both listings (name and size) in `.devrun/r3-1/t5-mutations.md`.
- `python3 scripts/ui_types.py` twice: the second run leaves `ui/src/api-types.ts` unchanged.
- Do NOT run the full Python suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, the M5-serve and M5-build mutation tables, the static file listing, anything you could not do. Final line: `OK` or `blocked: <reason>`.
