# R3.1 Task 8 PM gate (light gate, user decision 2026-11-05 19:05 WIB)

Developer run `r-75503e2e821a` (kenari DeepSeek, 22:10-22:43 WIB, 33.4 min, exit 0, final line `OK`, no resume),
brief `t8-developer-brief.md`, base `418edc0`, committed as `52a92c2`.

| Check | Result |
|---|---|
| package files, `ui/src/api.ts`, `ui/src/live.ts`, `scripts/`, `tests/`, Python files | unchanged (`git diff --quiet HEAD`) |
| Files changed | `ui/src/App.tsx`, `app.css`, `panels.tsx`, `region-state.ts`, new `ui/src/readability.ts`, new `ui/src/components/floor.tsx`, `ui/test/panel.test.ts`, new `ui/test/readability.test.ts`, rebuilt `anjirlib/ui/static/` (inside the brief's list) |
| T | 148 pass, 0 fail (127 before) |
| B x2 | exit 0, static set sha `5575780e…` identical; `index-BP9blSqS.js`, `index-bmaeDAr2.css`, old assets removed |
| G | `ok` |
| `-p test_ui.py` | OK |
| Containment | clean: no `npm`, `npx`, install, git write or `~/.anjir` in the run's commands; no npm debug log after 21:57 WIB. seat-run warned `marker-missing: no ctl event observed` (pf P4 inactive), so the check is manual |
| Mutations, full suite | not run per task (light gate); Task 13 runs both |
| Review 1 | `blocking` B1 (room summary focus offset), minors m1-m7; all accepted into fix 1 (decisions row "R3.1 Task 8 review 1") |
| Developer notes | `.tsx` cannot be imported under node (`ERR_UNKNOWN_FILE_EXTENSION`), so `floor.tsx` markup is pinned by source text; browser rows (room focus/open/fallback, on-screen hidden counts, long desk ids, container-span geometry) go to Task 12 |

## Fix 1 gate (r-b9a726de8820, 00:25-00:30 WIB, 5.3 min, exit 0, `OK`; review 1 B1, m1-m7)

| Check | Result |
|---|---|
| package files, `ui/src/api.ts`, `ui/src/live.ts`, `ui/src/App.tsx`, `scripts/`, `tests/`, Python files | unchanged |
| Files changed | `ui/src/app.css`, `ui/src/components/floor.tsx`, `ui/src/readability.ts`, `ui/src/region-state.ts`, `ui/test/panel.test.ts`, `ui/test/readability.test.ts`, `ui/test/styles.test.ts`, rebuilt `anjirlib/ui/static/` (inside the brief's list) |
| Red run | `# tests 152 # pass 145 # fail 7`; B1: `exactly one .room > summary:focus-visible rule` `0 !== 1` |
| T | 152 pass, 0 fail (148 before) |
| B x2 | exit 0, static set sha `a9c773e6…` identical; `index-Dj0gTWiM.js`, `index-CWJXJt18.css`, old assets removed |
| G | `ok` |
| `-p test_ui.py` | OK |
| Containment | clean: no `npm`, `npx`, install, git write or `~/.anjir` in the run's commands; no npm debug log after 21:57 WIB |
