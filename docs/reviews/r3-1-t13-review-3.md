blocking: the fix-8 render test pins the exported `LedgerTable`, but nothing pins that `CompetencePanel` renders it, and review 2's B1 defect restored inside the panel (an inline tier-word table, `LedgerTable` kept exported) passes `tsc --noEmit` and all 282 tests

# R3.1 Task 13 code review 3 (code-reviewer, strict)

Clone `/private/tmp/pm-t13r3/clone` at `64a1e7a` (branch `r3-1`). Reviewed: fix 8 `git diff a868385 64a1e7a`, against review 2
(`docs/reviews/r3-1-t13-review-2.md`), the last `docs/decisions.md` row (2026-11-07, the approved mockup wins over contradicting
spec text), the developer records ("Task 13 fix 8" in `.devrun/r3-1/progress.md` and `.devrun/r3-1/plan-ambiguities.md`), the
mutation table `.devrun/r3-1/facts/task-13-mutations.md` ("Task 13 fix 8"), and the approved mockup
`docs/design/r3-1-final.html` (`:611-624`).

## Commands run

| Command | Result |
| --- | --- |
| `pnpm --dir ui test` | `# tests 282`, `# pass 282`, `# fail 0` |
| `pnpm --dir ui exec tsc --noEmit` | exit 0, no output |
| `pnpm --dir ui build` | exit 0, `✓ built in 451ms`; the ten-file static set rebuilt byte-identical to the committed one (per-file sha256 `index.html` `0e2be8ab…`, `index-BJDDc-Fx.js` `bbc34e50…`, `index-DKYDJY86.css` `ef0ec4ae…`, `rolldown-runtime-WkwZ5CU-.js` `2629f2ad…`, `vendor-BGwpSZ2c.js` `f05ca4f8…`, five woff2); `git status --porcelain --untracked-files=all` empty after the build, nothing to restore |
| `python3 scripts/ui_checks.py --root .` | `ok` |
| `python3 -B -m unittest discover -s tests -t tests -p 'test_ui.py' < /dev/null` | `Ran 95 tests`, `OK` |
| `python3 scripts/traceability.py docs/specs/2026-11-04-anjir-r3-1-design.md` | `OK: 16 requirements, 16 criteria` |

Mutation runs by this review (each: original sha256 saved first, focused test run, original bytes written back, sha256 re-checked
equal, `git status --porcelain` clean):

| Mutant | Test | Outcome |
| --- | --- | --- |
| B1: `LedgerTable`'s two tier cells print the matrix words again (`Medium`/`High`/`Low`) | `the disclosure prints the ledger's own tier value, and \`no tier\` for null` | FAILS (1) — killed |
| n1: `isOlder` strict `>` becomes `>=` (`ui/src/inbox-view.ts:219`) | `the hidden count sits beside the newer overflow, and a capped show-all read says so` | FAILS (1) — killed |
| n2: `buildCompetence` feeds `syncSentence` a fixed clock (`data.now` -> `0`) | `the sync age is measured against the read's own now, and the view never reads a clock of its own` | FAILS (1) — killed |
| n2: `readAge` drops the seconds scaling (`now * 1000` -> `now`) | `the sync sentence has the CLI's three cases: no hub, never synced, and a synced age` | FAILS (1) — killed |
| **B1 regression inside the panel**: `CompetencePanel` renders an inline copy of the table with `tierLabel(row.tier)` / `tierLabel(row.declared)`, `LedgerTable` kept exported (the pre-fix-8 panel body, i.e. a partial revert of fix 8's `components/competence.tsx` hunk) | whole gate: `pnpm --dir ui exec tsc --noEmit` **exit 0**, `pnpm --dir ui test` **`# pass 282`, `# fail 0`** | **SURVIVES** — see B1' below |

Restored shas after the runs: `components/competence.tsx` `4a47ec32…`, `inbox-view.ts` `f1e8c80a…` (matches review 2's record),
`competence-view.ts` `5f4d66db…`; working tree clean at `64a1e7a` afterwards.

## Review 2 items

| Item | Verdict | Evidence |
| --- | --- | --- |
| B1 tier words | closed in the code, the spec and the tests — but the pin does not reach the panel, see B1' | `ui/src/components/competence.tsx:107-108` prints `row.tier ?? "no tier"` and `row.declared ?? "no tier"`, the mockup's own keys (`docs/design/r3-1-final.html:615-624` shows `mid`/`high`/`low` in both tier columns); `tierLabel` survives only for the matrix cell (`competence-view.ts:112`, `proven medium`), as review 2's fix proposed. R14 (`docs/specs/2026-11-04-anjir-r3-1-design.md:108`) now reads "each tier prints the ledger's own value (`mid`, `high`, `low`; `no tier` when null), as the mockup's rows do", and AC14 (`:133`) follows; two change-log rows record the revision. The render test `the disclosure prints the ledger's own tier value, and \`no tier\` for null` (`ui/test/competence.test.ts:436-456`) asserts `mid`/`high`, `no tier` for null, and `/Medium|High|Low/` absent, and my B1 mutant in `LedgerTable` is killed by it. |
| n1 7-day edge | closed | `ui/test/inbox.test.ts:238-262` adds `message({ msg_id: "m4", updated_at: NOW - 7 * 86400 })` and expects `2 recent, 2 older counted below`; my `>` -> `>=` mutant is now killed by that test (FAILS 1), where it survived the whole suite at review 2. |
| n2 sync clock | closed per the pm's decision | `buildCompetence` drops its `now` parameter and feeds `syncSentence` the read's own `data.now` (`competence-view.ts:279,339`); `syncSentence` scales both seconds values to milliseconds for the page's one `readAge` (`:216`); `CompetencePanelProps` drops `now` (`components/competence.tsx:116-119`) and `App.tsx:393` passes state and kind only. The tests pass `NOW` (seconds) everywhere, and the new `the sync age is measured against the read's own now…` test (`competence.test.ts:552-557`) drives a later payload `now` and still forbids `Date.now`/`new Date` in the view. R14 names the clock ("the read's own `now`, the same server clock as `synced_at`"). My two n2 mutants are killed. |

## The build against the mockup

The disclosure now draws what the mockup draws: the summary `Ledger rows for these <n> actors (<rows>)` (mockup `:611`), the
caption `Status: all <n> rows <chip>. Ledger events synced <age> ago with <hub>.` (`:612`) with the chip and the three sync
cases plus the over-60 s skew note, and the four columns `Actor id | Stack | Task tier | Declared tier` (`:613`) with the raw
ledger keys in both tier columns (`:615-624`). `ui_checks.py` and `test_ui.py` stay green, and the rebuilt
`anjirlib/ui/static/` is byte-identical to the committed build (the diff's `index-BJDDc-Fx.js` replacing `index-DkbQiEIK.js`
is exactly the rebuild).

## Findings

### B1' (blocking): nothing pins that `CompetencePanel` renders `LedgerTable`, so the B1 closure is enforced only against a component the panel is not pinned to use

- Fix 8's answer to review 2's B1 fix proposal ("a render assertion … `renderToStaticMarkup`") is the exported `LedgerTable`
  (`components/competence.tsx:71`): the plan-ambiguities note (Task 13 fix 8, item 1) says Radix unmounts a closed
  `Collapsible.Content`, so the panel's static markup never holds the rows, and the render test drives `LedgerTable` directly
  (`ui/test/competence.test.ts:29,444`). That extraction is legitimate and the panel does render it today
  (`components/competence.tsx:158` `<LedgerTable ledger={view.ledger} />`). But no test pins that line: the source pins in
  `the ledger disclosure holds the actor id, stack, task tier and declared tier` (`competence.test.ts:421-434`) match the
  patterns anywhere in the module (`<td data-label="Actor id">…`, `<td data-label="Stack">{row.skill}</td>`,
  `ledger.rows.map((row, i) => (`, `<tr key={i}>`), and the caption test slices the module's *first* `<caption>`, which is
  `LedgerTable`'s. So the render test and every source pin stay satisfied by the orphaned `LedgerTable` even when the panel
  draws something else.
- Demonstrated: I replaced `<LedgerTable ledger={view.ledger} />` in `CompetencePanel` with an inline copy of the same table
  whose tier cells print `tierLabel(row.tier)` / `tierLabel(row.declared)` — precisely review 2's B1 defect, and precisely the
  pre-fix-8 panel body, i.e. what a partial revert of this fix's `components/competence.tsx` hunk produces — keeping
  `LedgerTable` exported. `pnpm --dir ui exec tsc --noEmit` exits 0 and `pnpm --dir ui test` prints `# pass 282`, `# fail 0`
  (run above). `scripts/ui_checks.py` holds only build/security/package guards, so no gate catches the divergence. The
  mutation table's B1 row ("both tier cells print the matrix word again … FAILS (1)") is therefore true only for a mutation
  inside `LedgerTable`; the same defect inside the panel — the code the user actually sees — passes every gate. That is a test
  gap that lets a wrong implementation pass, against the brief's blocking rule.
- Fix (one line, test-only): in `the ledger disclosure holds the actor id, stack, task tier and declared tier`
  (`ui/test/competence.test.ts:421`) add `assert.match(markup, /<LedgerTable ledger=\{view\.ledger\} \/>/);` so the panel's
  disclosure body is pinned to the rendered, tested table (my surviving mutant fails it: the line is gone). Optionally add a
  mutation-table row for it. No product change is needed; the shipped code is correct.

### n3 (minor): AC14's citation of the `/Declared|Ceiling|nullTierCount/` guard is stale

- AC14 (`docs/specs/2026-11-04-anjir-r3-1-design.md:133`) still says "the `/Declared|Ceiling|nullTierCount/` guard at
  `ui/test/competence.test.ts:357`", but fix 8's added import/register lines moved the guard to `competence.test.ts:362`
  (line 357 is now an `assert.match` in the actor-head test). The guard is uniquely findable by its regex, so this is drift,
  not a wrong claim about behaviour.
- Fix: update the citation to `competence.test.ts:362` in AC14 (and re-check the line after the B1' pin lands, since it adds
  a line above or below depending on placement).

## Other checks, no finding

- The exported `LedgerTable` is the panel's own table, not a parallel copy: `CompetencePanel` renders it
  (`components/competence.tsx:158`) and nothing else in `ui/src` imports it; its markup is the moved fix-6 body with only the
  two tier cells and the `view.ledger` -> `ledger` references changed. The `tsx-loader.mjs` helper it is rendered through is
  the Task 12 test loader, not new product code.
- Every test name quoted in R14/AC14 exists verbatim in `ui/test/competence.test.ts` (17 of 17, checked by script), and
  `traceability.py` is `OK: 16 requirements, 16 criteria`.
- The change-log rows' file:line citations check out (`competence-view.ts:42-53,104-105,206-218,279,339`;
  `components/competence.tsx:71-112,116-123`; `App.tsx:393`).
- The spec's sync clause ("the age measured against the read's own `now`, the same server clock as `synced_at`") is true:
  `ops_records.py:99` returns the server's `now` beside `read_sync_summary`'s stored `synced_at`, both seconds, and
  `syncSentence` scales both to milliseconds for the one `readAge` (`competence-view.ts:216`).
- `AC14`'s matrix-cell clause ("`Medium` for the `mid` key … `proven medium` in the cell") remains true: `tierLabel`'s only
  user is `matrixCell` (`competence-view.ts:112`), and the comments at `:42-53` and `:104-105` now say so.
- The 7-day test's comment and the `m4` row keep the capped-read case unchanged (`more: 62` still `1 recent, 2 older …`), so
  no older population is inferred from a capped read (R11).
- The commit holds only the nine files the dev record lists; `.devrun` records are gitignored, and the working tree is clean
  at `64a1e7a` with all mutated files restored to their committed bytes.
