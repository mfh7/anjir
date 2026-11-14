blocking: m6 is not closed: the reduced-motion block loses on specificity to `button:active:not(:disabled)` and `button { transition }`, so under `prefers-reduced-motion: reduce` the 1px press and the 220 ms background transition still run (DESIGN.md Motion), and `styles.test.ts` only matches text, so it passes this wrong source

# R3.1 Task 7 review 2 (code-reviewer, strict)

Reviewed fix 1 `d095394..74f3432` (and Task 7 `5ed0266` again) against plan Task 7, Global Constraints, "Baseline and
gates", RF3, spec R9/R11/R12/R15, `DESIGN.md`, the 2026-11-04/05 decision rows (light gate: no per-task mutation
rows), the "R3.1 Task 7 ... review 1" disposition row, the fix-1 developer brief, the PM "Fix 1 gate" and the "Task 7
fix 1" notes 1-8 in `.devrun/r3-1/plan-ambiguities.md`.

## Commands run

All from `/private/tmp/pm-t7r2/clone`.

1. sha256 of every file under `anjirlib/ui/static/` before the build (Python `hashlib`):
   ```
   08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7  assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
   01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22  assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
   3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e  assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
   0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203  assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
   8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f  assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
   e133058aa0c90cd24d8fdb546314b1039980926ae7460e508a87378ea0d05748  assets/index-BTycV1lK.css
   aaa946999525c0304b2de66a2dde0b2296aa81166094511f03f6f0ee1284d67d  assets/index-CY8uuvTc.js
   2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e  assets/rolldown-runtime-WkwZ5CU-.js
   f3af18c0549ff4b24153b7adfaf5a9d33d1cb0b58cd192696c07c7eef61f79e8  assets/vendor-Dg8cCk_F.js
   1c4949b01b407a1f1b3e5d8090bbdfa88d173a0e3473b22d08f7de0287966015  index.html
   ```
2. `pnpm --dir ui install --frozen-lockfile --offline`, twice: both runs ended `ERR_PNPM_NO_OFFLINE_TARBALL`
   (`@fontsource/ibm-plex-sans-5.3.0`, then `class-variance-authority-0.7.1`). As in review 1, the following
   `pnpm --dir ui test` / `build` ran with `ui/node_modules` populated. `.pnpm-store/` removed afterwards;
   `git status --short` was empty before this report was written.
3. `pnpm --dir ui test`: `# tests 126 # pass 126 # fail 0`.
4. `pnpm --dir ui build`: `✓ built in 178ms`, exit 0. sha256 of all ten files after the build: identical to the list
   above (same names, same hashes, no extra file).
5. `python3 scripts/ui_checks.py --root .`: `ok`.
6. `python3 -m unittest discover -s tests -t tests -p test_ui.py`: `Ran 95 tests in 8.705s OK`.
7. Built CSS check (`grep -o` on `anjirlib/ui/static/assets/index-BTycV1lK.css`):
   ```
   button{...;transition:background-color var(--dur-short) var(--ease-out);...}
   button:active:not(:disabled){transform:translateY(1px)}
   @media (prefers-reduced-motion:reduce){*,:before,:after{transition:none}:active{transform:none}}
   ```
   No mutation run (light gate). No product file edited.

## Round-1 findings

- **B1 closed.** `ui/src/source-marks.ts:67-71` `retryMarkDone` ends a mark only on a new `error`, a new
  `completedAt`, or a non-loading publication that is not the marked object; `App.tsx:117` feeds every `panels`
  publication through `dropLanded`. Traced against `api.ts`: `fetchPanel`'s `setPanel({loading:true})` (`api.ts:309`)
  keeps error/completedAt → mark kept; timeout (`:261`, new error object), HTTP error (`:258`), success (`:253`),
  network (`:279`, `loading:false`) → mark ends; an obsolete answer publishes nothing (`:246-249`) → mark kept;
  a Retry waiting out backoff (m3) leaves `panels[panel]` the marked object → mark kept. Lifecycle test
  `panel.test.ts` "Retry keeps its loading state until an outcome lands" and `source-marks.test.ts` pin it.
- **B2 closed.** `announcement` passes `readAt: null` (`region-state.ts:627`), so no age; the all-six-failed rule is
  in `topLine` (`:593-594`), shared by `App.tsx:158-166`. Test "the one polite announcement carries state only"
  compares two `now` values and the all-failed case.
- **B3 closed** (source and test). `body { padding: var(--gutter) }` (`app.css:104`), `--gutter` 16/24/40 at
  `:35/:669/:681`; `.console` `padding: 0`, `gap: 1px`, `background: var(--border)`, 1px border (`:183-195`); no
  media rule re-adds padding. `styles.test.ts` test 1 pins these. Painted result stays a Task 12 browser row.
- **B4 closed** (source and test). `watchRailFit` (`rail-fit.ts:408-425`) measures at once, on a `ResizeObserver`
  callback for `.rail-in` (always rendered, `App.tsx:185`) and on `resize`; `rail-fit.test.ts` drives all three
  triggers and cleanup. App's wiring (`App.tsx:56-61`) is not node-testable; rail growth after load is the named
  Task 12 browser row.
- **m1 closed.** `emptyBlocker` (`region-state.ts:476-480`): Projects is loading while status has no data, `full`
  with "labels: not read" when status failed, `empty` only after a successful status read; test "Projects is
  loading, not empty, until a status read succeeds".
- **m4 (auto half) closed.** `autoHiddenCopy` rendered in the Floor controls row (`App.tsx:222`), removed from
  `SessionsPanel`; "…" when unread; test "the Floor controls row always shows the auto-hidden count".
- **m5 partly closed (minor, see N2).** `…` while the dated refetch is in flight; not between the toggle and the
  refetch's start.
- **m6 open (blocking, see N1).**
- **m7 closed.** `noTokenCopy`/`haltCauseFor` (`region-state.ts:441-453`); `halt()` does not clear `token`
  (`api.ts:125-135`), so a 401 reads "rejected" and an absent/bad fragment "missing"; region and announcement
  carry the cause; test "a missing token and a rejected token get their own copy".

## New findings

### N1 (blocking) Reduced motion stops neither the press nor the button transition; the test only matches text

Evidence:
- `ui/src/app.css:709-719` sets `*, *::before, *::after { transition: none }` and `*:active { transform: none }`
  inside `@media (prefers-reduced-motion: reduce)`. A media query adds no specificity, so the cascade compares
  selectors: `*` is (0,0,0) against `button` (0,0,1) at `app.css:389` (`transition: background-color
  var(--dur-short) …`), and `*:active` is (0,1,0) against `button:active:not(:disabled)` (0,2,1) at `app.css:406-408`
  (`transform: translateY(1px)`). The more specific rules win regardless of order, so under reduced motion every
  button still animates its background over 220 ms and still moves 1px on press. Built CSS (command 7) keeps the
  same selectors. `button` is the only element with a transition, so the block has no effect at all on the
  page's motion. DESIGN.md Motion: "Background colour over `--dur-short` …, the 1px press. … Under
  `prefers-reduced-motion: reduce` all of it stops." (This also covers the transition half that round 1's m6 missed.)
- Test gap: `ui/test/styles.test.ts` "the reduced-motion block stops the press …" asserts only that the strings
  `*::before`, `*::after`, `transition: none`, `transform: none` occur in the block, so this wrong source passes.
  The brief excuses the Task 12 browser row only "if the source and its test are right"; here both are wrong.

Fix: inside the reduced-motion block, either use `!important` (`*, *::before, *::after { transition: none
!important; }` and `button:active:not(:disabled) { transform: none; }` or `*:active { transform: none !important; }`),
or repeat the exact selectors (`button, button::after { transition: none; }`, `button:active:not(:disabled) {
transform: none; }`). Test: for every rule outside the block that declares `transition` or a `transform` on
`:active`, assert the block holds a rule whose selector is the same (or whose declaration is `!important`), so a
new animated selector cannot slip past the reset.

### N2 (minor) m5: the previous selection's hidden count still shows between the toggle and the refetch's start

Evidence: `region-state.ts:516` `stale = own.loading === true && dated?.has(owner) === true`. `applyDated`
(`App.tsx:128-138`) marks the source and `setView` re-renders at once, but `applyView` → `markDirty` → `schedule`
starts the read in a later `setTimeout`, at `lastStart + MIN_SPACING_MS` (2 s, `scheduler.ts:11,102-104`) at the
earliest. Until `fetchPanel` publishes `loading: true` (`api.ts:309`) the toggle is already pressed while its count
is the old selection's number. The `own.loading` conjunct is not needed: `dropLanded` already removes the dated mark
when the answer lands (ambiguity note 5's reason, "a dated source whose answer already landed is current again",
is handled by the mark's removal). `panel.test.ts` "the hidden count is unavailable …" pins the gap as intended
("a dated source that is not loading has already landed its answer", with a hand-built `dated` set that the real
`dropLanded` would already have cleared).

Fix: `stale = dated?.has(regionOwner(region)) === true`; change that test assertion to build the landed case
through `dropLanded` (mark, then a success publication → mark gone → not stale) and add the pre-dispatch case
(mark present, `loading: false`, same object → `…`).

### N3 (minor) `Announcement.now` is an unread optional field

`region-state.ts:608` keeps `now?` "deliberately unused" (ambiguity note 4). Harmless; drop it when a later task
touches the callers, so no reader assumes the clock still feeds the announcement.
