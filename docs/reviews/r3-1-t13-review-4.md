OK

# R3.1 Task 13 code review 4 (code-reviewer, strict)

Clone `/private/tmp/pm-t13r4/clone` at `1bd0909` (branch `r3-1`). Reviewed: fix 9 `git diff 64a1e7a 1bd0909` (two files:
`ui/test/competence.test.ts` +6, `docs/specs/2026-11-04-anjir-r3-1-design.md` +1/−1), against review 3
(`docs/reviews/r3-1-t13-review-3.md`, blocking B1', minor n3), the last `docs/decisions.md` row (2026-11-07, the approved
mockup `docs/design/r3-1-final.html` wins over contradicting spec text), the developer records ("Task 13 fix 9" in
`.devrun/r3-1/progress.md` and `.devrun/r3-1/plan-ambiguities.md`), and the mutation table
`.devrun/r3-1/facts/task-13-mutations.md` ("Task 13 fix 9"). No product code changed in this fix; the build is untouched.

## Commands run

| Command | Result |
| --- | --- |
| `pnpm --dir ui test` | `# tests 282`, `# pass 282`, `# fail 0` |
| `pnpm --dir ui exec tsc --noEmit` | exit 0, no output |
| `pnpm --dir ui build` | exit 0, `✓ built in 209ms`; the rebuilt `anjirlib/ui/static/` is byte-identical to the committed one — `git status --porcelain anjirlib/ui/static` empty after the build, and the full ten-file sha256 set matches review 3's record exactly (`index.html` `0e2be8ab…`, `index-BJDDc-Fx.js` `bbc34e50…`, `index-DKYDJY86.css` `ef0ec4ae…`, `rolldown-runtime-WkwZ5CU-.js` `2629f2ad…`, `vendor-BGwpSZ2c.js` `f05ca4f8…`, five woff2); nothing to restore |
| `python3 scripts/ui_checks.py --root .` | `ok` |
| `python3 scripts/traceability.py docs/specs/2026-11-04-anjir-r3-1-design.md` | `OK: 16 requirements, 16 criteria` |

Mutation runs by this review (each: original bytes saved to the environment temp directory first, focused suite run,
original bytes written back, sha256 re-checked equal to the dev's recorded `4a47ec326791ac62e1cfb9454b18c99367c3377a90ed2263b2c77c7a8af9f409`,
`git status --porcelain` clean afterwards):

| Mutant | Test | Outcome |
| --- | --- | --- |
| B1' (review 3's surviving mutant): `CompetencePanel` replaces `<LedgerTable ledger={view.ledger} />` with an inline copy of the ledger table whose tier cells print `tierLabel(row.tier)` / `tierLabel(row.declared)` (`LedgerTable` kept exported) | `the ledger disclosure holds the actor id, stack, task tier and declared tier` | **FAILS (1)** — killed (`# pass 281`, `# fail 1`), where the same mutant survived the whole gate at review 3 (`# pass 282`) |
| B1' variant: the panel keeps `<LedgerTable ledger={view.ledger} />` and adds an inline ledger table beside it | same test | **FAILS (1)** — killed on the one-table count ("the panel draws no ledger table of its own") |

Both outcomes reproduce the dev's mutation-table rows for fix 9 exactly.

## Review 3 items

| Item | Verdict | Evidence |
| --- | --- | --- |
| B1' nothing pins that `CompetencePanel` renders `LedgerTable` | **closed** | The disclosure test (`ui/test/competence.test.ts:421-440`) now slices the stripped module source from `export function CompetencePanel` to its end and pins, in that slice: `<LedgerTable ledger={view.ledger} />` (`:437`), exactly one literal `<table` (`:438`, message "the panel draws no ledger table of its own"), and that the one table is the matrix `<table className="competence-table comp-tbl">` (`:439`). The slice is sound: `LedgerTable` is declared at `components/competence.tsx:71`, before `CompetencePanel` at `:121`, so the ledger table's own `<table` (`:74`) is outside the slice, and `CompetencePanel` is the module's last function, so the slice is exactly the panel body. On unmutated code the slice holds one literal `<table` (the matrix, `:127`) and the component reference at `:158`, so the pin passes. Review 3's surviving B1' regression mutant (the pre-fix-8 panel body restored, `LedgerTable` kept exported) now fails the test, and so does the keep-and-duplicate variant — both run above. The fix is the test-only pin review 3 proposed, plus the one-table count, which is stronger: it also kills a duplicate-table mutant the proposal alone would not. No product change was needed and none was made. |
| n3 AC14's stale `/Declared\|Ceiling\|nullTierCount/` citation | **closed** | The guard is now at `ui/test/competence.test.ts:362` (verified by grep) and AC14 (`docs/specs/2026-11-04-anjir-r3-1-design.md:133`) cites `competence.test.ts:362`. Review 3's caution holds: the B1' pin landed at `:434-439`, below the guard, so the guard's line did not move again. The change log gains one Revision 2 row for review 3 n3 (B1') quoting the disclosure test's name verbatim. |

## Findings

### minor: the new change-log row paraphrases the one-table pin as "holds no `<table` of its own", which is not literally what the test pins

- Severity: minor.
- Evidence: the Revision 2 change-log row (`docs/specs/2026-11-04-anjir-r3-1-design.md:164`) says the disclosure test
  "now also pins that the panel's own body draws `<LedgerTable ledger={view.ledger} />` and holds no `<table` of its own".
  The pin actually asserts the panel body holds **exactly one** literal `<table` and that it is the matrix
  (`competence.test.ts:438-439`); the panel body of course holds the matrix `<table` of its own
  (`components/competence.tsx:127`). The test's own assertion message says "no **ledger** table of its own", which is
  true; the change-log paraphrase drops the word "ledger" and so overstates the pin. The plan-ambiguities note (fix 9,
  item 1) records the true pin precisely, so the record as a whole is honest; this is drift in the spec's paraphrase, the
  same class as review 3's n3, and it does not make the build or the test wrong.
- Fix: in the change-log row, reword "and holds no `<table` of its own" to "and that its one literal `<table` is the
  matrix (`competence-table comp-tbl`)". No code change.

## Other checks, no finding

- The diff holds only the two files the dev record lists; `.devrun` records are gitignored; the working tree is clean at
  `1bd0909` apart from this report and review 3's already-untracked report.
- The test count stays 282 because the pin was added inside the existing disclosure test, exactly as the plan-ambiguities
  note (fix 9, item 2) predicts; review 3's whole-gate numbers were 282 there too.
- The spec's normative AC14 body changed only in the citation `:357` -> `:362`; no clause was added or weakened, and
  `traceability.py` stays `OK: 16 requirements, 16 criteria`.
- The pin cannot be satisfied by moving a rogue table after `CompetencePanel`: any function appended below the panel that
  holds a literal `<table` would land inside the slice and raise the count above one.
- The mutation table's fix-9 rows (both mutants FAILS (1), original sha `4a47ec32…`) match my own runs and the restored
  bytes; the dev's recorded checks (282/282, tsc 0, identical static set, `ui_checks` ok, traceability OK, all quoted
  test names verbatim) all reproduce.
