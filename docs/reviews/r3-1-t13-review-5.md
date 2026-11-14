blocking: fix 12's edge-to-edge runs table leaves the runs caption flush at the region card's edge (0 px inline inset), against the approved mockup's 16 px caption rule, and no test pins the caption's box (a 40 px caption-padding mutant passes 289/289)

# R3.1 Task 13 code review 5 (code-reviewer, strict)

Clone `/private/tmp/pm-t13r5/clone` at `5ab929c` (branch `r3-1`). Reviewed: `git diff 1bd0909 5ab929c` (commits `a8cde6d` fix 10, `7925c8e` fix 11, `bc9a948` fix 12, `5ab929c` fix 13; files: `ui/src/app.css`, `ui/src/components/competence.tsx`, `ui/test/competence.test.ts`, `ui/test/styles.test.ts`, `docs/specs/2026-11-04-anjir-r3-1-design.md`, the two committed review records, and the rebuilt `anjirlib/ui/static/`), against code review 4 (`docs/reviews/r3-1-t13-review-4.md`, OK at `1bd0909`), the last `docs/decisions.md` row (2026-11-07: the approved mockup `docs/design/r3-1-final.html` wins over contradicting spec text), the developer records ("Task 13 fixes 10-13" in `.devrun/r3-1/progress.md` and `.devrun/r3-1/plan-ambiguities.md`), the mutation table `.devrun/r3-1/facts/task-13-mutations.md` (fixes 11-13), the approved mockup, the spec's R14/AC14 and `DESIGN.md`.

## Commands run

| Command | Result |
| --- | --- |
| `pnpm --dir ui test` | `# tests 289`, `# pass 289`, `# fail 0` |
| `pnpm --dir ui exec tsc --noEmit` | exit 0, no output |
| `pnpm --dir ui build` | exit 0, `✓ built in 225ms`; the rebuilt `anjirlib/ui/static/` is byte-identical to the committed one — the full ten-file sha256 set before and after the build is identical (`index.html` `3c13381b…`, `index-BmqYLrRH.js` `a6c89d66…`, `index-asVjfCYg.css` `885b97c9…`, `rolldown-runtime-WkwZ5CU-.js` `2629f2ad…`, `vendor-BGwpSZ2c.js` `f05ca4f8…`, the five woff2 faces), `git status --porcelain anjirlib/ui/static` empty; nothing to restore |
| `python3 scripts/ui_checks.py --root .` | `ok` |
| `python3 scripts/traceability.py docs/specs/2026-11-04-anjir-r3-1-design.md` | `OK: 16 requirements, 16 criteria` |

Mutation runs by this review (each: original bytes saved under the environment temp directory first, focused or full suite run, original bytes written back, sha256 re-checked equal to the committed `122129e59bfcdab36c0a9c1f222b80e40906b093cb0e97d57f67e578fb6ee27c`, `git status --porcelain` clean afterwards; the working tree still hashes to it):

| Mutant | Test | Outcome |
| --- | --- | --- |
| caption gap probe: `.runs-table caption` `padding: 0 0 4px` -> `0 0 44px` | whole gate `pnpm --dir ui test` | **PASSES** — `# pass 289`, `# fail 0`; the runs caption's box is pinned by nothing (see the blocking finding) |
| fix 13 N1 re-run: the runs table's two selectors (`.runs-table th, .runs-table td`) deleted from the shared padding rule | `the runs table spans the region edge to edge and pads every cell 8px 16px` | **FAILS (1)** — killed, reproducing the dev's row |
| fix 12 M3 re-run: the `.region .ledger-table` edge-to-edge rule deleted | `the competence ledger and its summary row span the region edge to edge, with the first column at 16px` | **FAILS (1)** — killed, reproducing the dev's row |

## Review 4 items and the fix 10-13 records

- Fix 10 (review 4's minor): the change-log row now reads "and that its one literal `<table` is the matrix (`competence-table comp-tbl`)" — the old words occur 0 times, the new words exactly 1 (`docs/specs/2026-11-04-anjir-r3-1-design.md:164`), and the AC14 guard citation stays at `competence.test.ts:362`. Closed.
- Fix 11 (G1-G6): the ledger table fills the panel with no cap (`.ledger-body table { max-width: 42rem }` is gone; `.ledger-table { width: 100% }`), the caption sits left at `--text-xs` with the mockup's `var(--space-2) var(--space-4) 0` padding, heads/cells take the mockup's `--space-2 --space-4` padding with the hairline rule under every row but the last, the caret is the mockup's drawn 8px chevron (-45deg closed, 45deg open), and the actor id cell is the mockup's `.nm` (`components/competence.tsx:107`, Sans 500, not the mono span) — each measured against `docs/design/r3-1-final.html:149,255-256,320-335,615-624`. The five `--space-*`/`--text-*` tokens carry the mockup's own values (`app.css:37-42` vs mockup `:68,70`). The ledger table joins the competence restack (R12), as the plan-ambiguities note disposes. All match the records.
- Fix 12: `.region .runs-table`, `.region .competence-table`, `.region .ledger-table` and `.ledger-trigger` take back `.region-main`'s literal 16px inline padding (`app.css:384`) as `margin-inline: -16px; width: calc(100% + 32px)`, outranking the shared `.region table { width: 100% }` (`app.css:1334`); both `@container` blocks reset `margin-inline: 0; width: 100%` so the restacked records keep their inset. Correct in the file, and the source-order reasoning is sound (the shared `.region th, .region td` rule at `app.css:1340-1347` precedes the fix 13 rule at `:1602`).
- Fix 13: one rule at `app.css:1602-1606` pads every `th`/`td` of the runs and matrix tables `var(--space-2) var(--space-4)` (8px 16px, mockup `:333-334`), placed before both `@container` blocks whose own `2px 8px` cell rules win at the same specificity by source order; fix 12's redundant runs first/last padding rules are deleted and the restack `padding-inline: 8px` resets kept, exactly as the plan-ambiguities note disposes. The `.expand-trigger` keeps `padding: 0` (higher specificity, `app.css:1476-1486`), so the Result cell's reason line is unaffected.
- The dev's mutation-table rows for fixes 11-13 are honest: my re-runs of fix 13 N1 and fix 12 M3 both kill their named tests, and the recorded original shas (`122129e5…` for `app.css`, `dea70404…` for `competence.tsx`) match the committed bytes. The committed static build reproduces byte for byte.
- The full suite, `tsc`, `ui_checks.py` and `traceability.py` all reproduce the dev's records (289/289, exit 0, `ok`, `OK: 16 requirements, 16 criteria`).

## Findings

### blocking: the runs table's caption lost its 16 px inline inset when fix 12 moved the table edge to edge, and it now draws flush at the region card's edge, against the approved mockup's caption rule

- Severity: blocking.
- Evidence: fix 12 makes `.region .runs-table` span the region edge to edge (`ui/src/app.css:1590-1593`: `margin-inline: -16px; width: calc(100% + 32px`), so the table wrapper's left edge sits at the region card's own edge (`.region` has `padding: 0`, `app.css:221-224`; the 16 px the table "takes back" is `.region-main`'s). The caption is a block inside that wrapper, and `.runs-table caption` (`app.css:1449-1454`) still reads `padding: 0 0 4px` — no inline padding — so in the wide form the caption text "Newest first" (`ui/src/components/runs.tsx:128`) now starts 0 px from the region card's left edge. Before this diff the caption inherited its 16 px inset from `.region-main`'s padding and sat on the same line as the region head's text (`.region-head-row` pads `12px 16px`, `app.css:335-343`) and the cells' text (fix 13's 16 px inline padding); after it, the caption is the only text on the card off that line. The approved mockup — the binding contract per the last `docs/decisions.md` row — pads the caption on the same rule it pads the cells: `.tbl caption { text-align: left; padding: var(--space-2) var(--space-4) 0; … }` (`docs/design/r3-1-final.html:332`), i.e. 16 px inline, and the mockup's runs caption "Newest first" (`:559`) sits on that line. Fix 11 gave the ledger caption exactly this inline padding (`.ledger-table caption`, `app.css:1860-1866`); the runs caption was missed. The restack is unaffected (the container block resets the table to the region's content width), so only the wide form regressed — which is the form the pm's mockup comparison measures.
- Test gap (both prongs of the blocking rule): a mutant changing `.runs-table caption` to `padding: 0 0 44px` — an absurd, clearly visible change — passes the whole gate (`pnpm --dir ui test` → `# pass 289`, `# fail 0`), and no test names the caption's box at all: `ui/test/runs.test.ts:362` pins only the caption's text (`<caption>Newest first</caption>`), and neither `styles.test.ts` nor `competence.test.ts` reaches it. So neither the defect nor its fix is enforceable today.
- Fix: give `.runs-table caption` its own 16 px inline inset — the mockup's literal `padding: var(--space-2) var(--space-4) 0`, or minimally `padding: 0 var(--space-4) 4px` — and pin the caption's inline padding in the fix 12/13 styles tests alongside the cell rules (a `wideCellPadding`-style assertion for `.runs-table caption`, plus the restack reset if the padding is scoped to the wide form). No markup change.

### minor: the `.ledger` hairline above the disclosure trigger stops 16 px short of each region edge, where the mockup spans the card

- Severity: minor.
- Evidence: `.ledger { border-top: 1px solid var(--border) }` (`app.css:1794-1796`) sits inside `.region-main`'s 16 px inline padding, so the hairline spans only the content width, while the trigger below it (`.ledger-trigger`, fix 12's `margin-inline: -16px`, `app.css:1917-1920`) and the trigger's hover ground (`--secondary`) span edge to edge. In the mockup the `.ledger` is a direct child of the unpadded `data-full` block, so its `border-top` spans the card edge to edge (`docs/design/r3-1-final.html:319`). A residual of the same fix 12 scope; the trigger and the table were moved, the wrapper's rule was not.
- Fix: either move the rule to the trigger (e.g. `border-top` on `.ledger-trigger`, which is already edge to edge) or give `.ledger` the same `margin-inline: -16px` treatment, and mention it in the fix 12 styles test.

### minor: fix 11's trigger hover/active rules and the G5 `.nm` weight are unpinned

- Severity: minor.
- Evidence: `.ledger-trigger:hover:not(:disabled)` (secondary ground plus the `--input` underline) and `.ledger-trigger:active:not(:disabled)` (the inset `--input` rule, `transform: none`) at `app.css:1819-1829`, and `.ledger-table .nm { font-weight: 500 }` at `app.css:1890-1892`, are defined by the mockup (`:322-323`, `:149`) but pinned by no test: the fix 11 tests pin the caret, the trigger's padding/min-height and the cells, and the G5 mutant in the mutation table reverts the markup, not the CSS. A mutant deleting any of these rules passes the suite. This follows the file's existing convention (no `:hover` rule is pinned anywhere in `ui/test/`), so it is a gap, not a regression.
- Fix: when the ledger look is next touched, add the hover/active declarations and the `.nm` weight to the fix 11 CSS pins in `competence.test.ts`/`styles.test.ts`.

### minor: `DESIGN.md`'s ledger-disclosure sentence is stale (predates this diff)

- Severity: minor.
- Evidence: `DESIGN.md:177-179` still says the disclosure rows "hold the actor id, the skill, the task tier, the status and its counts and age where the ledger gives them". Since Task 13 fix 4 the disclosure holds exactly Actor id, Stack, Task tier and Declared tier, with the status (and its counts) in the caption and no age column; fix 11's G5 additionally gives the disclosure's actor id the Sans 500 `.nm` look, which the Names passage does not record. Not caused by the reviewed diff (the sentence went stale at fix 4, and the mockup wins over `DESIGN.md` text per the decisions row), but the record should say what ships.
- Fix: reword the sentence to the four columns, the caption status and the `.nm` id look in the next docs pass.

## Other checks, no finding

- The diff holds only the files the dev records list; the working tree is clean at `5ab929c` apart from this report; no package file, `ui/src/api.ts` or Python file changed.
- The fix 13 source-order construction is verified in the file: the wide rule (`:1602`) precedes both `@container` blocks, the restacks' `2px 8px` cell rules follow at the same specificity, and the runs restack hides `thead` so its `th` needs no cell rule — the plan-ambiguities note's items 1-3 are all true as stated.
- The reduced-motion `!important` block still covers the new caret transition and the trigger's `transform: none` press rule (`app.css:2089-2102`), and the new `.ledger-table th` nowrap joined the styles test's allow-list with its comment (`ui/test/styles.test.ts:303-315`).
- The nowrap allow-list, the runs/ledger restack pins and the edge-to-edge helpers in `ui/test/styles.test.ts` all fail under their mutants (fix 13 N1 and fix 12 M3 re-run above; fix 11's G1/G2/G5 rows recorded by the dev match the committed shas).
- `styles.test.ts:584` still pins the base `.ledger-trigger` rule's `width: 100%`, which fix 12's later rule now always overrides in the wide form and matches in the restack; harmless, no finding.
