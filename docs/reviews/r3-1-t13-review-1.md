blocking: the build departs from the approved mockup in two places Task 13 touched: the Competence ledger disclosure omits the mockup's Declared tier column and fix 3's R14 lists it as "not shipped"; the show-all Unanswered meta ignores the show-all wording the mockup draws

# R3.1 Task 13 code review 1 (code-reviewer, strict)

Clone `/private/tmp/pm-t13r1/clone` at `882a917` (branch `r3-1`). Reviewed: fix 1 `git diff 2e6a4af 2ba4fa9`, fix 2
`git diff 7e09fca f11f045`, fix 3 `git diff f11f045 882a917`, against their briefs, the first-pass report, Task 12
review 3 n3/n4, gate F1, the last `docs/decisions.md` row, the developer records and the approved mockup
`docs/design/r3-1-final.html`.

## Commands run

| Command | Result |
| --- | --- |
| `pnpm --dir ui test` | `# tests 273`, `# pass 273`, `# fail 0` |
| `pnpm --dir ui exec tsc --noEmit` | exit 0, no output |
| `pnpm --dir ui build` | exit 0; `index-DuX6Ng5A.js`, `index-DKYDJY86.css`, `vendor-BGwpSZ2c.js`, `rolldown-runtime-WkwZ5CU-.js`, five woff2, `index.html` |
| `git status --porcelain --untracked-files=all` after the build | empty: the rebuilt `anjirlib/ui/static/` is byte-identical to the committed one, nothing to restore |
| `python3 scripts/ui_checks.py --root .` | `ok` |
| `python3 -B -m unittest discover -s tests -t tests -p 'test_ui.py' < /dev/null` | `Ran 95 tests`, `OK` |

No mutation was run by this review (the developer records list 5 + 6 killed mutants; the tests they name exist and
read as described). No browser was run.

## Brief items

| Item | Verdict | Evidence |
| --- | --- | --- |
| Fix 1, F1 (reference) | closed | `docs/reference.md:1194-1198` now says a long-lived stream, a stream network failure (open/read reject, 45 s idle) shows the disconnected line, only a non-200 backs off silently; matches `ui/src/live.ts` as the gate describes. Only that paragraph changed. |
| Fix 1, n3 | closed | `ui/src/region-state.ts:252` returns `"failed"` for `open_verdicts.not_migrated === true`; B3 test expects `full`, no "No rooms.", annotation kept (`ui/test/panel.test.ts:1438-1447`). |
| Fix 1, n4 | closed | `region-state.ts:240-247` waits on status, inbox and projectRuns (failed before loading); test "Projects' empty claim also waits on the inbox and projectRuns reads (n4)" covers the four brief cases. |
| Fix 2, finding 2 | closed | `runResult` moved verbatim to `ui/src/run-result.ts` (diff of `runs-view.ts` is a pure removal plus re-export); `latestRun` (`readability.ts:130-146`) maps it; strip test for `none`+exit 0 and `none`+exit null at `ui/test/readability.test.ts:210`. |
| Fix 2, finding 3 | not closed against the mockup | see B2. |
| Fix 2, finding 4 | closed (minor gap m1) | `view-state.ts:40-56` mirrors `SLICE_RE` exactly (JS `$` without `m` = Python `fullmatch`); `setRunsSlice` (`api.ts:369-373`) returns the unchanged view; `runsSliceKey` guards the body; tests at `ui/test/filters.test.ts:53,435,477`. |
| Fix 3, R14/AC14/R6 | R6 closed; R14/AC14 close the Select contradiction but introduce B1 and m2 | every test name AC14 quotes exists in `ui/test/competence.test.ts` (checked against the `test("…")` list); `/Declared|Ceiling|nullTierCount/` guard is at `:345`. |

## Findings

### B1 (blocking): the Competence disclosure drops the mockup's Declared tier column, and fix 3 writes that departure into R14 as "not shipped"

- Mockup (the contract under the decision row of 2026-11-07): the ledger disclosure's table is
  `Actor id | Stack | Task tier | Declared tier` (`docs/design/r3-1-final.html:613`), each row carrying the row's
  declared tier (`:615-624`), with the status in the caption (`:612`, "Status: all 10 rows unproven").
- The declared tier is ledger data, not simulation: the payload carries it per row
  (`ui/src/api-types.ts:10`, `declared: string | null`, and `ceiling`).
- Build: `ui/src/components/competence.tsx:104-109` heads the disclosure `Actor id | Skill | Task tier | Status |
  Evidence | Age`; `declared` is not rendered anywhere (`ui/src/competence-view.ts:20`; the Task 12 developer
  recorded this as "`declared` and `ceiling` are no longer visible anywhere on the page",
  `.devrun/r3-1/plan-ambiguities.md:930-935`, and missed that the mockup's disclosure draws it). The header also
  reads `Skill` where the mockup reads `Stack`.
- Fix 3: new R14 (`docs/specs/2026-11-04-anjir-r3-1-design.md:108`) lists the "Declared tier column" among the
  mockup elements "not shipped", next to the simulated scores, with the reason "this panel prints the ledger's own
  status, and R3.1 adds no score". That reason does not cover a ledger column, and the decision row only records
  the Select/tier-column replacement (and the disposition "the build stays" for the matrix shape), not a
  departure from the mockup's disclosure columns. The fix-3 ambiguity record says "None"
  (`plan-ambiguities.md`, "Task 13 fix 3"). The revised spec therefore again contradicts the approved mockup,
  the same class of defect first-pass F1 blocked on, and the tests pin the departure (AC14 cites "the
  ledger disclosure holds the actor id, skill, task tier, status, evidence and age"), so a mockup-true
  implementation would fail them.
- Fix: add the `Declared tier` column to the disclosure (the row's `declared` through `tierLabel`, `no tier` when
  null), head the stack column `Stack` as the mockup does; keep Status/Evidence/Age only if the pm records them as
  additions the mockup's caption implies (the mockup puts status in the caption because its example rows share
  one). Update R14/AC14 to drop "Declared tier column ... not shipped" and "Declared and ceiling are drawn
  nowhere" (say instead: declared per ledger row in the disclosure, ceiling nowhere), and add a test that pins the
  disclosure headers and a declared value. Alternatively the pm records a decision row that names this mockup
  element and why it is not shipped; without one, the user rule recorded in the decision row decides for the mockup.

### B2 (blocking): the show-all Unanswered meta does not follow the wording the mockup draws for that state

- Brief fix 2 item 2: "match the mockup if it shows this state". The mockup does: its script sets the meta to
  `"<n> recent, 31 older counted below"` when the old filter is on (`docs/design/r3-1-final.html:783`, beside
  `:431`), and lists the older rows separately (`#old-messages`, `:782`).
- Build: `ui/src/inbox-view.ts:255` prints `"<n> shown, all ages"`. The developer record states "The mockup draws
  only the filtered state (line 431)" (`.devrun/r3-1/progress.md`, Task 13 fix 2, finding 3), which is not true,
  so the wording was chosen against an incorrect reading of the contract. The test at `ui/test/inbox.test.ts:235`
  pins the non-mockup string.
- Spec R11 still constrains the figure: a capped show-all read must not infer the older population. The mockup's
  shape is honest when its numbers are the returned rows split by the 7 d age against the payload `now`
  (`inbox.now`, as the page already computes ages).
- Fix: in show-all, print `"<r> recent, <o> older counted below"` where `r` and `o` split the returned
  `unanswered.items` by the 7-day age against `inbox.now` (an unknown age counted as recent, or a named rule the
  pm picks), followed by the existing cap line when `more` is non-zero; pin the whole string for both states and
  for a capped show-all read; correct the progress record.

### m1 (minor): an invalid slice taken from the URL is dropped silently

- Brief fix 2 item 3: "The same rule applies to a slice taken from the URL." `readView` drops it
  (`view-state.ts:64-71`) and the input starts from `view.slice` (`App.tsx:81`), so `?slice=R3.1` opens the
  no-slice read with an empty input and no note; the operator is not told why the link's slice vanished. Nothing
  invalid is sent, and AC15 "invalid keys use defaults" supports the default read, so this is minor.
- Fix: start `sliceText` from the raw URL value (trimmed) so `sliceNote` shows the "invalid slice … nothing was
  sent" line on first render while the view keeps the empty slice; add a test.

### m2 (minor): R14's head-summary sentence miscounts when unconfigured actors are drawn

- R14 (`spec:108`): "`N of M actors`, counting the drawn (evidenced) actors out of every configured actor".
  `headMeta` (`competence-view.ts:177-180`) counts `evidencedActors(data)`, the configured actors with a row only;
  drawn unconfigured actors are not in `N` (the disclosure summary, by contrast, uses all drawn actors,
  `:271`). The test name AC14 cites says so correctly ("counts the configured actors that have evidence").
- Fix: R14 "counting the configured actors with evidence out of every configured actor (drawn unconfigured
  actors are named in their own note)".

## Other checks, no finding

- `emptyBlocker` order (error before missing data) keeps a cached-but-failed inbox `full` with the annotation, as
  for the Floor.
- `runResult` move is byte-for-byte the old rule with a structural `ResultRow`; strip precedence unchanged except
  the `none` verdict.
- Slice typing: an invalid keystroke leaves the view and the last Runs answer; `Clear slice` clears the typed text;
  no request carries an invalid slice (`runsSliceKey`).
- R6 sentence and the three change-log rows cite the decision row, mockup lines and code/test lines; header is
  Revision 2; no other section changed.

blocking: the build departs from the approved mockup in two places Task 13 touched: the Competence ledger disclosure omits the mockup's Declared tier column and fix 3's R14 lists it as "not shipped"; the show-all Unanswered meta ignores the show-all wording the mockup draws
