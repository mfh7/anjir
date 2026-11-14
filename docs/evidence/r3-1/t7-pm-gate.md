# R3.1 Task 7 PM gate (light gate, user decision 2026-11-05 19:05 WIB)

Developer run `r-0f696bcdbe67` (kenari DeepSeek, 20:34-21:04 WIB, exit 0, final line `OK`, no resume), brief
`t7-developer-brief.md`, base `32ec7c9`.

| Check | Result |
|---|---|
| package files, `ui/src/api.ts`, `scripts/`, `tests/`, Python files | unchanged (`git diff --quiet HEAD`) |
| Files changed | `ui/src/App.tsx`, `main.tsx`, `panels.tsx`, `app.css`, `view-state.ts`, new `ui/src/components/controls.tsx`, `ui/src/components/region.tsx`, `ui/src/region-state.ts`, `ui/test/filters.test.ts`, `ui/test/panel.test.ts`, rebuilt `anjirlib/ui/static/` (all inside the brief's list) |
| T | 112 pass, 0 fail (90 before) |
| B x2 | exit 0, static set sha `15c3b3dd…` identical between the two PM builds |
| G | `ok` |
| `-p test_ui.py` | OK |
| Containment | clean: the npm debug logs since 20:34 load `/Users/user/VSCode/UI5/.../.npmrc` (UI5 session); the run log shows no `npx`, install or git write |
| Mutations, full suite | not run per task (light gate); Task 13 runs both |

## Fix 1 gate (r-44f5963f6993, 21:20-21:49 WIB; review 1 B1-B4, m1, m4 auto half, m5, m6, m7)

| Check | Result |
|---|---|
| package files, `ui/src/api.ts`, `ui/src/live.ts`, `scripts/`, `tests/` | unchanged |
| T | 126 pass, 0 fail (112 before; new `rail-fit.test.ts`, `source-marks.test.ts`, `styles.test.ts`) |
| B x2 | exit 0, static set sha `78690fee…` identical |
| G | `ok` |
| `-p test_ui.py` | OK |
| Containment | clean: the npm debug logs since 21:20 load the UI5 `.npmrc`; no `npx`, install or git write in the run log |
| Task 12 browser rows named by the developer | B3 painted gutter at 360/900/1400 px, B4 rail growing after load, m6 press under reduced motion |

## Fix 2 gate (r-33260a3c3771, 21:59-22:07 WIB, 8.3 min, exit 0, `OK`; review 2 N1, N2, N3; design review `design-review-t7-reduced-motion.md` option B)

| Check | Result |
|---|---|
| package files, `ui/src/api.ts`, `ui/src/live.ts`, `scripts/`, `tests/`, Python files | unchanged |
| Files changed | `ui/src/app.css`, `ui/src/region-state.ts`, `ui/test/panel.test.ts`, `ui/test/styles.test.ts`, rebuilt `anjirlib/ui/static/` (inside the brief's list) |
| T | 127 pass, 0 fail (126 before) |
| B x2 | exit 0, static set sha `7148f074…` identical; CSS `index-DYT-XMa5.css`, JS `index-Cq_WWbwN.js`, old assets removed |
| G | `ok` |
| `-p test_ui.py` | OK |
| Containment | clean: run commands are `pnpm --dir ui`, `grep`, `python3`, read-only `git diff/show/status`, writes under the worktree; no `npx`, install or git write; the latest npm debug log (21:57 WIB) predates the run and loads the UI5 `.npmrc` |
| Mutants (PM, `pnpm --dir ui test`) | M-a `transition` reset without `!important`: 1 fail. M-b `transform` reset without `!important`: 1 fail. M-c `*:active` reset removed: 1 fail. Restored: 0 fail |
| Browser probe (Playwright Chromium, built `index-DYT-XMa5.css`, button held down) | `reducedMotion: 'reduce'`: `transition-duration` `0s`, `transform` `none`. `no-preference`: `0.22s`, `matrix(1, 0, 0, 1, 0, 1)`. Before fix 2 (`index-BTycV1lK.css`, reduce): `0.22s` |
| Task 7 | closed (`6d8e435`); no review 3 (design review option B) |
