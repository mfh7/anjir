blocking: Competence panel does not implement spec R14/AC14 (no Skill Select, no Low/Medium/High columns, no declared/ceiling row head); DESIGN.md was rewritten to the build and I found no spec revision or decision row approving it

# R3.1 first-pass review 1 (independent reviewer)

Clone `/private/tmp/pm-t13fp1/clone` at `f2c1632`; slice = `git diff ed67964...f2c1632`. I formed my view from the spec,
the diff and the built output first; the earlier review reports and gates were read only for the decision-row check below.

## Commands run

| Command | Result |
| --- | --- |
| `pnpm --dir ui test` | `tests 269`, `pass 269`, `fail 0` |
| `pnpm --dir ui exec tsc --noEmit` | no output (clean) |
| `python3 scripts/ui_checks.py --root .` | `ok` |
| `python3 -B -m unittest discover -s tests -t tests -p 'test_ui.py'` | `Ran 95 tests`, `OK` |
| `python3 -B -m unittest discover -s tests -t tests -p 'test_office_api.py'` | `Ran 83 tests`, `OK` |
| `python3 -B -m unittest discover -s tests -t tests -p 'test_views.py'` | `Ran 27 tests`, `OK` |

The Bash tool here has no `timeout` binary on macOS, so I used the tool's own wall-clock timeout instead. `git status` was clean afterwards.
I ran no browser, so layout, focus rings, fonts rendering and keyboard behaviour (AC12, AC13) are not covered by this review.

## What I checked and found sound

- Local server (`anjirlib/api/http.py:17-20,124-160`): fonts join the existing static route only through `ASSET_RE.fullmatch` before any path join, realpath/regular-file/dirname check kept, Host check runs before static, POST on static is 405, `font-src 'self'` is the only CSP change, `Cache-Control: no-store` and `nosniff` unchanged. No new route, no write operation; every changed operation stays `READ`, token-gated, closed schema.
- Built output: every `url(` in `index-JEwTb2eX.css` is one of five `/ui/assets/*.woff2`; no `http(s)://` string in the app JS or CSS; the only storage use in the app JS is `localStorage` for the scheme (`view-state.ts:62-107`), token stays in a module variable (`api.ts:60-62,69-82`) and the fragment is dropped with the search kept.
- Python read views: `age_days` rejects bool/float/<1 before any probe (`views.py:462-466`); the age test uses the one operation `now` and runs after the hidden-auto test, so a session feeds at most one counter; `hidden_old` for unanswered is counted before the 20-cap; `actor_id` is captured from the same row as `last_seen`; `party_kind` returns null for unknown/empty; `requester_kind` is not added; project labels come from origin (credential-free by `sessions.normalize_origin`) or the cwd basename, never a path.
- Scheduler/finishRequest: an obsolete answer releases its slot without advancing backoff, 401 always halts, HTTP errors do not raise the disconnected banner, five sources everywhere (`scheduler.ts`, `api.ts:84-110`).
- Ages use the payload `now` (`inbox-view.ts:56-63`, `readability.ts:271-278`); the only browser `Date.now()` uses are the scheduler and the App tick.

## Findings

### 1. blocking — Competence panel is a different design from R14/AC14

- Spec R14: "one ungrouped Select labelled `Skill`", options = stacks in first-appearance order; selected-stack summary naming proven actors for Low/Medium/High; columns Low/Medium/High (`low/mid/high`); declared and ceiling "once in row head for selected stack, ceiling only if different"; actor rows are configured actors first, then unconfigured; exact with/without-evidence counts; ledger disclosure for the selected stack. AC14: "Skill change updates summary/cells/disclosure only to selected stack".
- Build: `ui/src/competence-view.ts:1-27,74-215` and `ui/src/components/competence.tsx` render a matrix with one **column per stack** and one status per actor/stack ("proven high"). There is no Select (`@radix-ui/react-select` is in `ui/package.json:14` but unused anywhere in `ui/src`), no Low/Medium/High columns, no selected-stack summary, and no declared/ceiling in the row head (`competence-view.ts:204` also states declared/ceiling are not repeated per row; I found them nowhere in the panel). The tier is folded into the cell text instead.
- Also differs: configured actors **without** evidence are not drawn as rows (`competence-view.ts:155-160,229-235`, only named in a note), while R14 says "Actor rows: configuration order first".
- Provenance: `DESIGN.md:211` was rewritten ("R3.1 Task 12 fix 4 (D8) and fix 5: the mockup's table shape") to match the build. The spec still says Revision 1 with the Select contract, and the authority order puts the spec ahead of DESIGN.md and the mockup. I searched `docs/decisions.md` for Task 11/12 and Competence rows and found none that records an owner decision replacing R14 (rows 598-605 only record review outcomes). The mockup's own Competence block (`docs/design/r3-1-final.html:584-620`) is the FIT-style simulated-score table, so "matches the mockup" is not itself a justification.
- Failure scenario: an operator picks a stack with data in several tiers and cannot see Low/Medium/High per actor or a declared-vs-ceiling tier. The tests (`ui/test/competence.test.ts`) pin the matrix, so a correct R14 implementation would fail them while this one passes.
- Fix: either (a) restore R14 (Skill Select, tier columns, row-head declared/ceiling, per-stack summary) and update the tests, or (b) the pm records an explicit owner decision that supersedes R14/AC14 and revises the spec (and the ac14 wording) so the contract and the build agree. I cannot see (b) in the repo; if it exists outside it, point to it in the pm's disposition.

### 2. minor — Strip "Last run" prints the ledger word `none` as a result

- `ui/src/readability.ts:136-138`: `latestRun` uses `row.verdict` whenever non-empty, so a finished run whose ledger verdict is `none` (a valid stored value, `anjirlib/core/seat_runs.py:17`) renders `Last run <id> (<phase>): none` (`ui/src/components/floor.tsx:62-66`). The Runs panel handles this correctly (`runs-view.ts` `verdictText` maps `none` to absent and shows `exit N`). The two places disagree on the same row, and R10 says "otherwise existing verdict/exit result". `ui/test/strip.test.ts` has no `none` case.
- Fix: reuse `runResult(row)` (or the same `none`→absent rule) in `latestRun`, and add a strip test for verdict `none` with exit 0 and with exit null.

### 3. minor — Unanswered meta mislabels rows when "show all" is on

- `ui/src/inbox-view.ts:249-257`: the meta always reads `"<n> recent, <hidden_old> older hidden"`. With show-all the server returns the older rows too, so `n` includes old rows and `hidden_old` is 0: "20 recent, 0 older hidden" claims all 20 are recent. R11: "Label shown totals/overflow honestly". The test at `ui/test/inbox.test.ts:239-248` only asserts the `0 older hidden` and overflow parts, not the `recent` word.
- Fix: when `showAll`, print e.g. `"<n> shown, all ages"` (no `recent`/`older hidden`), and pin the whole string.

### 4. minor — Typing in the Slice box sends a request per keystroke and shows invalid partials as a failed panel

- `ui/src/components/controls.tsx:96-103` calls `setRunsSlice` on every change; `ui/src/api.ts:353` only trims. The server accepts `^[a-z0-9][a-z0-9-]*$` (`seat_runs.SLICE_RE`, used by `ops_records.py:48`) and answers HTTP 400 `runs: invalid slice ...` otherwise. So `R3.1`, `R3-1` (uppercase) or a pasted `?slice=Foo` URL turns the Runs region into an error state counted in "N of 6 panels failed", and Retry resends the identical invalid request. No test covers an invalid slice.
- Fix: validate the slice client-side with the same pattern (treat a non-matching typed value as "invalid slice" copy under the input and do not send), or debounce; add a filters test for an invalid slice.

### 5. minor — `@radix-ui/react-select` and `@radix-ui/react-separator` are shipped as direct deps but unused

- `ui/package.json:14-15`. Spec R6 requires the exact direct set, so the package guard is satisfied, but nothing under `ui/src` imports either. Resolves itself under finding 1(a); under 1(b) the spec's R6 table should drop them, otherwise a reader assumes a Select exists.

## Test-gap summary

- No test fails if the Competence panel keeps the matrix, because the tests pin the matrix (finding 1).
- No strip case for verdict `none` (2); no whole-string pin of the show-all Unanswered meta (3); no invalid-slice case (4).
- Browser behaviour (AC12/AC13/AC15 rendering, focus, 44px targets, fonts actually loading, Safari) is outside what I could run; it rests on the pm/QA evidence.
