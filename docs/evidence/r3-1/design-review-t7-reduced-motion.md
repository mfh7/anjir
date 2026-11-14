# R3.1 PM design review: Task 7 after two blocking rounds (docs/process.md §2.2)

- Date: 2026-11-05 22:00 WIB. PM seat (session 6cdae384, `claude-opus-5-5`).
- Component: plan Task 7 (console shell, region states, navigation controls), commits `5ed0266` and `74f3432`.
- Blocking rounds on this component: two.
  1. Review 1 (`docs/reviews/r3-1-t7-review-1.md`, local Opus `r-516b2179abca`, on `5ed0266`): B1-B4 plus minors.
     Fixed in `74f3432` (fix 1, kenari DeepSeek `r-44f5963f6993`).
  2. Review 2 (`docs/reviews/r3-1-t7-review-2.md`, local Opus seat run pid 38986 on account a, transcript model
     `claude-opus-5-5` 73/73 lines, on `74f3432`): N1 blocking (review 1 m6 still open: the reduced-motion block has
     no effect), N2 minor (hidden-count `stale` needs `own.loading`), N3 minor (`Announcement.now` unused).
     B1, B2, B3, B4, m1, m4 (auto-count half), m7 closed; m5 partly closed (N2).

## Facts (PM check at `74f3432`)

- Source: `ui/src/app.css:389` `button { transition: background-color … }` (specificity 0,0,1) and `:406`
  `button:active:not(:disabled) { transform: translateY(1px) }` (0,2,1). The reset block `:709-719` uses `*`,
  `*::before`, `*::after` (0,0,0) and `*:active` (0,1,0) without `!important`. A media query adds no specificity, so
  the button rules win.
- Browser (PM, Playwright Chromium, built `anjirlib/ui/static/assets/index-BTycV1lK.css` on a probe page,
  `reducedMotion: 'reduce'`, `matchMedia` true): the button's computed `transition-property: background-color`,
  `transition-duration: 0.22s`. N1 is a product defect against DESIGN.md Motion, not a test gap.
- `ui/test/styles.test.ts:113` checks that the strings exist in the block; it cannot see the cascade, which is why
  fix 1 passed its own test.
- N2: `ui/src/region-state.ts:230` `const stale = own.loading === true && dated?.has(…)`, as the report says.

## Shared invariant

Both rounds hold one class for this component: a CSS property that DESIGN.md names (B3 gutter, m6/N1 motion) is
pinned by a string-presence test, while what matters is the computed result. Node tests read CSS text; they do not
resolve the cascade. B3 closed because its rule has no competing selector. N1 failed because its reset competes with
more specific rules.

## Alternatives

| Option | What | Effort | Pro | Con |
| --- | --- | --- | --- | --- |
| A. Patch and review again | Fix 2 adds `!important` and a test; Opus review 3 | 1 kenari run (~30 min, ~Rp 10k) + 1 Opus review (~45 min, ~15% of the 5-hour window) | Independent check of the delta | A third Claude round on a 4-line CSS change; a third block reaches the rule-49 path for a small defect |
| B. Patch, test by the cascade rule, PM verifies in a browser (selected) | Fix 2: the reset declarations carry `!important`; a node test asserts that every reset in the reduced-motion block is `!important` and that every rule outside it declaring `transition`, `animation` or a `transform` under `:active` is covered by such a reset; N2 and N3 in the same run. PM closes with the light gate, two mutants and a browser probe | 1 kenari run (~30 min, ~Rp 10k) + PM check (~10 min) | The test encodes the reason the reset failed (specificity), not the strings; the browser probe checks the computed result | No independent reviewer on the delta; the delta is small and its outcome is a computed style the PM measures directly |
| C. Change of direction | Close Task 7 now; fold N1, N2, N3 into the Task 8 run, which changes `app.css` and `region-state.ts` anyway | 0 extra runs | Fastest | A blocking finding rides in a feature run; Task 8's review grows; Task 7 closes with a known DESIGN.md violation in its commit |

## Selected approach and reason

Option B. The defect and its cause are measured, not inferred: a computed style in a real browser and a specificity
comparison in the source. The fix is a mechanical CSS change whose result the PM can check directly in the same
browser, so a third Opus round adds cost without adding evidence. Option C mixes a blocking fix into Task 8 and
leaves Task 7's closure dependent on a later feature run.

## Required change (fix 2)

1. N1: in the `prefers-reduced-motion: reduce` block, `transition: none !important`, `animation: none !important`
   on `*, *::before, *::after`, and `transform: none !important` on `*:active`. Keep the MOTION 1 comment and add
   one line saying why `!important` is needed (the reset must beat more specific rules).
2. N1 test (`ui/test/styles.test.ts`): replace the string-presence assertions of the m6 test with: every declaration
   in the block is `!important`; for every rule outside the block that declares `transition` or `animation`, the
   block resets that property on a selector that matches the same elements (`*`, `*::before`, `*::after`); for every
   rule outside the block whose selector contains `:active` and that declares `transform`, the block resets
   `transform` on `*:active`. The test must fail on the current `74f3432` CSS.
3. N2: `stale = dated?.has(regionOwner(region)) === true` (drop the `own.loading` condition); add the case: after
   a view change and before the refetch starts (`loading` false, owner dated), the hidden count shows `…`.
4. N3: remove the unused `Announcement.now` field.
5. Rebuild `anjirlib/ui/static/`.

## Verifier and mutation evidence (PM, after fix 2)

- Light gate: package files unchanged, T green, B twice identical, G ok, `-p test_ui.py` green, containment.
- Mutants (PM driver): M-a removes `!important` from the `transition` reset; M-b removes the `*:active` transform
  reset. Both must fail the node test.
- Browser probe (Playwright, built CSS, `reducedMotion: 'reduce'`): button `transition-duration` `0s`; with the
  button held down, computed `transform` is `none`. Without the emulation: `0.22s` and `matrix(1, 0, 0, 1, 0, 1)`.
- Any survivor or a failing probe: stop; the user decides (process rule 49). No review 3 runs.
