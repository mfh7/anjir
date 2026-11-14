OK

# R3.1 Task 8 review 2 (code-reviewer, strict)

Scope: fix 1 `98a7647..0319320` (one commit) on top of Task 8 `52a92c2`; clone at `0319320`.
Read: review 1 `docs/reviews/r3-1-t8-review-1.md`, decisions row "R3.1 Task 8 review 1", fix 1 developer brief,
PM gate "Fix 1 gate", `.devrun/r3-1/plan-ambiguities.md` "Task 8" and "Task 8 fix 1" (5a-5c), plan Task 8,
spec R10-R13/R15, DESIGN.md (Controls/States, Spacing, Layout, Names, the failure-annotation rule).

## Commands

`pnpm --dir ui test`

```
1..152
# tests 152
# pass 152
# fail 0
```

`pnpm --dir ui build` (sha256 of every file under `anjirlib/ui/static/` before and after: identical, 10 files;
`git status --short` empty after the build)

```
$ tsc --noEmit && vite build
✓ 47 modules transformed.
../anjirlib/ui/static/index.html                     0.52 kB
../anjirlib/ui/static/assets/index-CWJXJt18.css     12.90 kB
../anjirlib/ui/static/assets/index-Dj0gTWiM.js      36.54 kB
../anjirlib/ui/static/assets/vendor-Dg8cCk_F.js    242.65 kB
(+ rolldown-runtime-WkwZ5CU-.js and the five Plex woff2)
✓ built in 189ms

before = after:
08949f72…c380f7  assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
01d28544…c6e8e22 assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
3b646991…1cdab0e assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
0717336f…c962203 assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
8960851d…fb8ec2f assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
b3044617…c9e9300 assets/index-CWJXJt18.css
5506d5c2…c72b3d4 assets/index-Dj0gTWiM.js
2629f2ad…eecd4527e assets/rolldown-runtime-WkwZ5CU-.js
f3af18c0…c61f79e8 assets/vendor-Dg8cCk_F.js
662cded8…cec5290a index.html
```

`python3 scripts/ui_checks.py --root .` → `ok`

`python3 -m unittest discover -s tests -t tests -p test_ui.py` → `Ran 95 tests in 8.345s` / `OK`

Mutations (driver in TMPDIR: original bytes saved, `node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under
`subprocess.run(..., timeout=600)`, bytes written back, sha256 equal to the original after every row: `True`;
`git status --short` empty at the end):

| id | file | mutation | result |
|---|---|---|---|
| X1 | `readability.ts` | `ended_at === null → running` moved above the refusal check (review 1's survivor) | killed (`# fail 1`, test 110) |
| Y1 | `region-state.ts` | `notRead` annotates any consumer whose source data is `null` (drop the floor/competence narrowing) | **survived** (`# pass 152`) |
| Y2 | `region-state.ts` | `notRead` loading clause → `return false` (Floor annotates only on error) | killed (test 102) |
| Y3 | `app.css` | `.room > summary:focus-visible` `outline-offset: 2px` | killed (test 150) |
| Y4 | `readability.ts` | plain space before `d` in `seenText` | killed (test 118) |

## Round-1 findings

- **B1 closed.** `ui/src/app.css:578-581` adds `.room > summary:focus-visible { outline: 2px solid var(--ring);
  outline-offset: -3px }`; specificity (0,2,1) beats the generic `summary:focus-visible` (0,1,1) at
  `ui/src/app.css:417-425`, and no later rule touches the summary outline. Pinned by `ui/test/styles.test.ts:113-126`
  (Y3 killed; the PM red run shows it failed before the fix). Painting in the browser stays a Task 12 row.
- **m1 closed.** `ui/test/readability.test.ts:164-168` adds a refusal row with `ended_at: null` expecting `refused`;
  X1 now killed.
- **m2 closed** as disposed (Floor annotation, no fallback). `ui/src/region-state.ts:116-119` adds
  `floor: { competence: ["actor names: not read"] }`; `notRead` (`:155-158`) annotates the Floor while competence is
  loading or failed, not counted as a failure. `ui/test/panel.test.ts:884-913` pins loading, failed, success (no
  annotation) and that the status `actor` field is not used (`{kind: "id"}`); Y2 killed. Plan-ambiguities 5a records it.
- **m3 closed.** `ui/src/readability.ts:245-250` joins number and unit with U+00A0; tests updated (Y4 killed).
- **m4 closed.** The chip shape is one unscoped `.chip` (`ui/src/app.css:600-606`); `.cell .chip--bad` only recolours;
  `ui/test/styles.test.ts:128-141` pins it. `.chip` is used only in `floor.tsx:44,146`, so unscoping changes nothing else.
- **m5 closed.** `ui/src/components/floor.tsx:180-184` keys `"null:"` / `"id:" + projectId`; source pin
  `ui/test/readability.test.ts:466` plus a derivation test with an explicit `(none)` id (`:242-255`).
- **m6 closed.** `ui/test/readability.test.ts:196` is the literal row.
- **m7 closed.** `ui/test/readability.test.ts:436` pins `hiddenCount(states.floor.kind, floor.totalHidden`.

## New findings

### n1 (minor) The narrowing of the loading-annotation gate to Floor/competence is untested

Evidence: Y1 survived. `notRead` (`ui/src/region-state.ts:155-158`) applies "data is null" only to the Floor's
competence consumer, as plan-ambiguities 5a says, but no test checks that another consumer (Projects ← inbox/status,
Runs ← competence) stays unannotated while its source is merely loading. DESIGN.md's annotation rule speaks of a
*failed* source, so annotating every loading consumer would put "blocks and pending: not read" on the strip during
every first load. Not blocking: the behaviour is a fix 1 disposition, not a named spec requirement, and the code is right.
Fix: in `ui/test/panel.test.ts`, with inbox and competence `data: null, error: null, loading: true`, assert
`regionState("projects", …).annotations` has no inbox entry and `regionState("runs", …).annotations` is `[]`.

### n2 (minor) The Floor's actor-name annotation also shows where no actor name is drawn

Evidence: `annotationsFor` runs for the loading, error and empty kinds (`ui/src/region-state.ts:262-276`), and
`Region` renders `state.annotations` under every body (`ui/src/components/region.tsx:112`). So a Floor that is still
loading, failed without data, or empty (no desks) also says "actor names: not read", and every first page load shows it
until competence lands. Harmless and truthful, but it is noise under a body that has no actor line.
Fix (optional): drop the Floor's competence annotation unless the Floor kind is `full` or `cached`, or record it as
accepted in plan-ambiguities 5a.

### n3 (minor) The strip's `refused` chip keeps the neutral edge while the live chip takes its hue edge

Evidence: `.room .chip--ok` sets `border-color: var(--success)` (`ui/src/app.css:608-612`), `.cell .chip--bad`
(`ui/src/app.css:525-528`) sets colour and background only, so the refused chip has a `--border-strong` edge around a
red tint. DESIGN.md Colour use treats live and refused as the same green/red chip family. Cosmetic.
Fix: add `border-color: var(--destructive)` to `.cell .chip--bad` (the m4 test only forbids re-declaring `border`).
