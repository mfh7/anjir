OK

# R3.1 Task 11 review 2 (code-reviewer, strict)

Reviewed fix 1 `bacd72f..70cf965` (`01a332a` source, tests and rebuilt static; `70cf965` PM "Fix 1 gate") and
Task 11 `8d8162b` again, against plan "Task 11", Global Constraints, Baseline and gates; spec R4, R12-R15, AC13,
AC14; DESIGN.md Names; the "Task 11 review 1" decisions row (m4 settled as no change); the fix 1 brief; the
"Task 11" and "Task 11 fix 1" notes in `.devrun/r3-1/plan-ambiguities.md`. Working directory: clone at `70cf965`.

## Commands run

1. `pnpm --dir ui test`
   ```
   1..217
   # tests 217
   # pass 217
   # fail 0
   ```
2. `pnpm --dir ui build`: `✓ built in 222ms` (emits `index-D357RRZz.js`, `index-hAYtnaAh.css`, vendor unchanged).
   The sandbox refused the shell form of the pre-build hash listing, so the before set is the committed blobs at
   `HEAD` (the clone was clean before the build). After the build, a Python script compared every file on disk
   under `anjirlib/ui/static/` with `git show HEAD:<file>`:
   ```
   tracked == on disk: True 10
   08949f72…f7 same-as-HEAD assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
   01d28544…22 same-as-HEAD assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
   3b646991…3e same-as-HEAD assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
   0717336f…62 same-as-HEAD assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
   8960851d…2f same-as-HEAD assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
   8ca1e58d273ea2a285b2205431b06ab22506e66c33bcf10cc06504709b96a9e3 same-as-HEAD assets/index-D357RRZz.js
   53f9886ae1704c0017d308bf727da95af5c43b95953ee913949ad39ac05903b7 same-as-HEAD assets/index-hAYtnaAh.css
   2629f2ad…1e same-as-HEAD assets/rolldown-runtime-WkwZ5CU-.js
   e4bf20f8…7e same-as-HEAD assets/vendor-CXg17poi.js
   a86239eff04190e2ac9077dc8cf4fbde07ec927c30014c38260249891ab0c18e same-as-HEAD index.html
   git status clean
   ```
   No stale or new asset; the committed static set is the build of the committed source.
3. `python3 scripts/ui_checks.py --root .`: `ok`
4. `python3 -m unittest discover -s tests -t tests -p test_ui.py`: `Ran 95 tests in 8.274s` / `OK`
5. Mutants. Each one was run by a script that saved the original bytes, applied one textual change, ran
   `node --test --test-timeout=120000 'test/*.test.ts'` from `ui/` under `subprocess.run(..., timeout=600)`,
   wrote the original bytes back, and checked the sha256 (`restored sha256 match: True` for all seven; `git status`
   clean afterwards).

   | Id | Change | Result |
   |---|---|---|
   | X1 (round-1 B1 swap) | `competence.tsx`: `actor-id mono` → `sub` on the id line | killed: 216/1, `not ok 18 - the actor row head draws …` |
   | X2 | `competence.tsx`: `actor-id mono` → `actor-id` (drop Plex Mono) | killed: `not ok 18` |
   | X3 (m1 revert) | `competence.tsx`: `a.name === null ? null :` → `false ? null :` (id printed twice) | killed: `not ok 18` |
   | X4 (m2) | `competence-view.ts`: `tierLabel` returns the raw value | killed: `not ok 4 - the five ledger statuses …` |
   | X5 (m2) | `competence.tsx`: disclosure `tierLabel(row.tier)` → `row.tier` | killed: `not ok 20 - the ledger disclosure …` |
   | X6 (B1 CSS) | `app.css`: add `font-family: var(--font-sans)` to `.competence-table .actor-head .actor-id` | killed: `not ok 217 - competence names and models keep one look per kind` |
   | X7 (B1 CSS) | `app.css`: new rule `.competence-table th span.actor-id { font-family: var(--font-sans); }` | killed: `not ok 217` |

## Round-1 findings

- **B1: closed.** `ui/src/components/competence.tsx:65` renders `<span className="actor-id mono">{`actor id ${a.id}`}</span>`,
  the same markup as `floor.tsx:125` and `runs.tsx:47`. The only new Competence rule,
  `.competence-table .actor-head .actor-id` (`app.css:1335-1337`), sets `display: block` and nothing else; `.sub`
  now carries only the declared/ceiling/null-tier lines (`app.css:1321-1329`). `competence.test.ts:449-453` pins the
  markup and `styles.test.ts:433-446` pins that no rule other than `.actor-id` itself redeclares font, size, colour or
  weight for the id. The round-1 swap mutant (X1) and the CSS variants (X2, X6, X7) all fail.
- **m1: closed.** The id line is gated on `a.name === null ? null : …` (`competence.tsx:65`), so an unconfigured
  actor shows its bare id once in the `nm mono` position, as `runs.tsx:52` does. Both branches are pinned
  (`competence.test.ts:445` for the id-only name, `:452-453` for the gated id line); X3 fails. A configured actor
  always has a string name (`api-types.ts:8`), so DESIGN.md's "a configured actor with no name falls back to its id"
  case cannot reach the null branch from this API.
- **m2: closed.** `tierLabel` (`competence-view.ts:51-53`) maps through `TIER_LABELS` with the raw key as fallback,
  pinned as data (`competence.test.ts:96-99`, including `tierLabel("extreme") === "extreme"`). The head says
  `Declared tier …` / `Ceiling …` and the disclosure's Task tier cell uses `tierLabel` (`competence.tsx:68-69,162`),
  pinned at `competence.test.ts:455-458,496-497`; X4 and X5 fail. Putting the helper in the `.ts` module (ambiguity
  note 1) follows spec m10 and is right.
- **m3: closed.** `competence.test.ts:248` passes `"python"`, a real stack of the fixture.
- **m4:** settled as no change by the decisions row; `ui/src/panels.tsx` and `ui/test/inbox.test.ts` are untouched.

## Open review of the fix and Task 11

Containment matches the brief: only `competence-view.ts`, `competence.tsx`, `app.css`, `competence.test.ts`,
`styles.test.ts` and the rebuilt static set changed in `01a332a`; `runs.tsx`, `floor.tsx`, `api.ts`, package files,
`scripts/` and `tests/` are unchanged. The Task 11 points checked clean in review 1 (option order and fallback,
configuration order without a sort, tier keys and labels, status looks, null-tier counting, selected-stack counts,
no score/baseline/URL key, text-only values, the Radix imports only, 44px controls, container restack, Competence
last) are unaffected by the fix. "Declared tier" now appears in the row head only, never as a disclosure column, so
DESIGN.md Names ("Task tier" and "Declared tier" said in full, `declared`/`ceiling` once per actor) holds.

### n1 (minor): the disclosure-scoped negative assertion has a guard that can never fail

Evidence: `ui/test/competence.test.ts:490-491`:
`const ledgerTable = markup.slice(markup.indexOf('<table className="ledger-table">'));` then
`assert.ok(ledgerTable.length > 0, …)`. If the marker is missing, `indexOf` returns -1 and `slice(-1)` is the last
character of the file, so the guard passes and the `Declared|Ceiling` check then runs over one character. The class
name is not pinned anywhere else (`grep ledger-table ui/` finds only `competence.tsx:145` and this line). A change
that renames the table class *and* adds a `Declared tier` column to the disclosure would pass. This needs two
changes at once and the column-head loop at `:485-487` still pins the six heads, so it is not blocking.
Fix: `const at = markup.indexOf('<table className="ledger-table">'); assert.ok(at >= 0, "…");` and slice from `at`.

## Browser rows for Task 12 (not blocking here)

Add to round 1's list: the Competence actor id paints Plex Mono 12px muted 400 on its own line, the same as on a
desk and a run (as in the PM gate); an unconfigured actor shows its id once; the head reads `Declared tier Medium` /
`Ceiling High`, and the disclosure's Task tier reads Low/Medium/High.
