blocking: the Competence row head draws the actor id with a new `.sub` look (Plex Sans) instead of the shared `.actor-id mono` rule that desks and runs use, which breaks the brief's binding "Names" addition ("reuse them, do not add a second look") and DESIGN.md Names; the tests pin the wrong markup

# R3.1 Task 11 review 1 (code-reviewer, strict)

Reviewed `08ba141..8d8162b` (Task 11) against plan "Task 11", Global Constraints, Baseline and gates; spec R4, R12,
R13, R14, R15, AC13, AC14; DESIGN.md; the developer brief's binding additions; the PM gate; the Task 11 notes in
`.devrun/r3-1/plan-ambiguities.md`; and the 2026-11-04/05/06 rows in `docs/decisions.md` (light gate: M11 is not run
per task). Working directory: clone at `c49ebe4`.

## Commands run

1. `pnpm --dir ui test`
   ```
   1..217
   # tests 217
   # pass 217
   # fail 0
   ```
2. sha256 of every file under `anjirlib/ui/static/` before `pnpm --dir ui build`:
   ```
   08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7  assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
   01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22  assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
   3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e  assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
   0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203  assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
   8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f  assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
   3d2cb9b67c4896d952214df54f70256fda9b184657296d4544fa55d5a4f46202  assets/index-BHNjN4rS.js
   c6656ea249d511feffe9b7af4c5249cec3125a7621866162d6156541077a5f55  assets/index-D99VU-f_.css
   2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e  assets/rolldown-runtime-WkwZ5CU-.js
   e4bf20f8ccade7dddea97feeae0b2a02e85cf763594d10bd801204fcbcb1f67e  assets/vendor-CXg17poi.js
   73a146ca9d8d1a1ac50787e3def07b0174bd14994ffd90347aa30e669708c4b0  index.html
   ```
3. `pnpm --dir ui build`: `✓ built in 487ms`, emitting the same ten files. sha256 after the build: all ten digests
   identical to step 2; `git status --short` empty (no stale or new asset).
4. `python3 scripts/ui_checks.py --root .`: `ok`
5. `python3 -m unittest discover -s tests -t tests -p test_ui.py`: `Ran 95 tests in 9.054s` / `OK`

No mutation was run. The blocking finding is a source defect that needs no mutation to show it, and the brief's
light gate leaves M11 to Task 13.

## What is right (checked, no finding)

- `buildCompetence(data, selectedStack)` sits in the `.ts` module (m10). Skill options follow first row appearance,
  with null shown as `no stack` and distinct keys (the `stack:` prefix also keeps an empty-string stack addressable
  by Radix Select). The default is the first option, an empty read gives none, and a stale choice falls back to the
  first option (R14).
- Actor order is configuration order, then unconfigured actors in first row order, with no sort
  (`competence-view.ts:207-223`). Tier keys are `low`/`mid`/`high` and labelled Low/Medium/High. `proven` is the
  chip, `unproven`/`probation`/`retired` are neutral, `stale` reads `stale evidence` (neutral) and an absent row reads
  `no evidence` (`competence-view.ts:57-62`). Null-tier rows are counted in the head and placed in no column. The
  configured with/without counts use selected-stack rows and the unconfigured count is separate. The summary,
  cells and disclosure all use the selected stack only. Declared/ceiling are taken once, and the ceiling is dropped
  when it equals declared. The backend emits one row per (actor, stack, tier) with declared/ceiling per
  (actor, stack) (`anjirlib/core/competence.py:704-717`), so `rows.find(r => r.tier === tier)` and "take the first
  row's declared" are both sound.
- No score, baseline, weighting, group, URL key or simulation (the view-key test, the markup regex and
  `JSON.stringify` checks). There is no `dangerouslySetInnerHTML`/`innerHTML`, and every value is a text node.
- Only `@radix-ui/react-select` and `@radix-ui/react-collapsible` are imported. The disclosure starts closed and the
  trigger and items are 44px real (`app.css` `.select-trigger`, `.select-item`, `.ledger-trigger`). Both triggers are
  `button`s, so they get the shared hover/active/focus cues; the select drops the underline as DESIGN.md Controls
  says. The restack is `@container competence (max-width: 39.99rem)` with the 42rem cap on the tables. Competence is
  still the last Region in `App.tsx:297-299`.
- Task 10 review 2 n1/n2 carries: the seat `dd className="nm"` is pinned (`ui/test/runs.test.ts:325-333`),
  `.actor-id` `font-weight: 400` is pinned (`ui/test/styles.test.ts:345-347`), and executed rows with
  `verdict_line: null` plus an `override_reason` give `reason === null` (`ui/test/runs.test.ts:161-168`). Each
  assertion directly kills the named mutant (N-5, N-4, N-6). `runs-view.ts` is unchanged.
- Package files, `api.ts`, `api-types.ts`, `runs-view.ts`, scripts and tests are unchanged (`git diff --stat`). The
  build is reproducible.

## Findings

### B1 (blocking): the actor id in the Competence row head has a second look

Evidence:
- `ui/src/components/competence.tsx:62`: `<span className="sub">{`actor id ${a.id}`}</span>`, styled by the new
  `ui/src/app.css` rule `.competence-table .actor-head .sub` (12px, muted, 400, **Plex Sans**: no `.mono`).
- The same line elsewhere: `ui/src/components/floor.tsx:125` and `ui/src/components/runs.tsx:47` both render
  `<span className="actor-id mono">{`actor id …`}</span>`, using the one unscoped `.actor-id` rule
  (`app.css:686-691`, commented "One unscoped rule, so a desk and a run show the same id in the same look and the
  two cannot drift") plus `.mono` (Plex Mono, tabular/slashed zero; `app.css:148-153` "Mono is for … ids").
- The brief's binding addition: "actor names and ids follow DESIGN.md 'Names' with the shared rules Task 10 fix 1
  added (… the small actor id 12px muted 400 …); reuse them, do not add a second look." DESIGN.md Names
  (`DESIGN.md:143-144`) makes this the same secondary line ("actor id code-writer-budget", xs, muted) *so the actor
  in a run can be found in Competence*. Right now it is Mono on desks and runs but Sans in Competence: the same id in
  two typefaces, which is exactly the drift the shared rule exists to stop.
- The tests lock in the defect rather than catching it: `ui/test/competence.test.ts:441` matches
  `<span className="sub">{`actor id ${a.id}`}</span>`, and `ui/test/styles.test.ts` ("competence names and models
  keep one look per kind") pins the new `.sub` rule as the id's look. A mutant that swaps `actor-id mono` for `sub`
  in Competence passes, which is the mirror image of the n1 gap Task 10 review 2 closed for runs.

Fix: render the id line as `<span className="actor-id mono">{`actor id ${a.id}`}</span>` (it needs
`display: block` in the head: add a scoped `.competence-table .actor-head .actor-id { display: block; }` that only
sets layout, or wrap it in the existing `.sub` block, but never redeclare font, size, colour or weight). Keep `.sub`
for the declared/ceiling/null-tier lines only. Update `competence.test.ts:441` to pin the `actor-id mono` markup, and
add to `styles.test.ts` that no `.competence…` rule redeclares `font-family`/`font-size`/`color`/`font-weight` for
the actor id (or that `.actor-id` stays the one rule), so the swap mutant fails.

### m1 (minor): an unconfigured actor's id is printed twice in its row head

Evidence: `competence.tsx:59` prints the id as the name (`<span className="nm mono">{a.id}</span>`) when
`a.name === null`, and `competence.tsx:62` then prints `actor id {a.id}` under it. Runs prints the bare id once for
the same case (`runs.tsx:52`), and DESIGN.md Names says "an actor id outside the list shows the id with no name".
Fix: when `a.name === null`, omit the secondary `actor id` line (or omit the id in `.who` and keep only the
secondary line). Pin both branches in `competence.test.ts`.

### m2 (minor): tier values print as raw keys in the head and the disclosure, not as the column words

Evidence: `competence.tsx:63-64` print `declared mid` / `ceiling high`, and `competence.tsx:157` prints the Task tier
as `mid`, while the columns read Low/Medium/High (`TIER_LABELS`). DESIGN.md Names (`DESIGN.md:146-148`) also wants
"Task tier" and "Declared tier" said in full so the two never read as one word "tier", but the head says only
"declared". Neither R14 nor DESIGN.md pins the value wording, so this is not blocking.
Fix: print `Declared tier Medium` / `Ceiling High` and the disclosure tier through `TIER_LABELS` (with the raw value
as a fallback for an unknown key), and pin the text.

### m3 (minor): one summary test chooses a non-existent stack and passes only through the fallback

Evidence: `ui/test/competence.test.ts:242` calls `buildCompetence(d, "high")`. "high" is a tier, not a stack; the
test passes only because the choice falls back to the first option (`python`). The assertions hold, but the case
does not test what it describes. Fix: pass `"python"`.

### m4 (minor): `ui/src/panels.tsx` is now an empty module

Evidence: `panels.tsx` is a comment plus `export {};`. It stays because `ui/test/inbox.test.ts` reads it
(ambiguity note 5). That is acceptable for now; delete it in a later task that is allowed to touch
`inbox.test.ts`. No change is needed in Task 11.

## Browser rows for Task 12 (not blocking here)

Select keyboard open/choose/close and focus ring; Collapsible keyboard toggle and `aria-expanded`/`aria-controls`;
painted 44px heights of the trigger, items and ledger trigger; restack geometry at 360/640/768/1152/1440px and 200%
text; long hostile ids and models wrapping without clipping; rendered weights (name 500, model and id 400, and after
B1 the id in Plex Mono matching desks and runs); proven chip vs neutral vs absent colours; Select popover z-order
above the clipped surface; Competence last in the main column.
