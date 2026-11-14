blocking: the Competence ledger disclosure prints the tier words `Medium`/`High`/`Low` where the approved mockup prints the ledger's own keys `mid`/`high`/`low` in both tier columns, and fix 7 writes that departure into R14

# R3.1 Task 13 code review 2 (code-reviewer, strict)

Clone `/private/tmp/pm-t13r2/clone` at `b91955e` (branch `r3-1`). Reviewed: fix 4 `git diff dd59f49 8084c9d`, fix 5
`git diff 8084c9d 07de5da`, fix 6 `git diff 07de5da 2f4f955`, fix 7 `git diff 2f4f955 b91955e`, against their briefs
(`t13-fix-4.md`, `-4c`, `-5`, `-5c`, `-6`, `-7`), review 1, the last `docs/decisions.md` row, the developer records
("Task 13 fix 4" to "Task 13 fix 7" in `progress.md` and `plan-ambiguities.md`), the mutation table
`.devrun/r3-1/facts/task-13-mutations.md`, and the approved mockup `docs/design/r3-1-final.html` (`:428-448`,
`:584-625`, `:775-790`).

## Commands run

| Command | Result |
| --- | --- |
| `pnpm --dir ui test` | `# tests 282`, `# pass 282`, `# fail 0` |
| `pnpm --dir ui exec tsc --noEmit` | exit 0, no output |
| `pnpm --dir ui build` | exit 0; `index.html`, five woff2, `index-DKYDJY86.css`, `rolldown-runtime-WkwZ5CU-.js`, `index-DkbQiEIK.js`, `vendor-BGwpSZ2c.js` |
| `git status --porcelain --untracked-files=all` after the build | empty: rebuilt `anjirlib/ui/static/` byte-identical to the committed one, nothing to restore |
| `python3 scripts/ui_checks.py --root .` | `ok` |
| `python3 -B -m unittest discover -s tests -t tests -p 'test_ui.py' < /dev/null` | `Ran 95 tests`, `OK` |
| `python3 -B -m unittest discover -s tests -t tests -p 'test_office_api.py' < /dev/null` | `Ran 88 tests`, `OK` |
| `python3 scripts/traceability.py docs/specs/2026-11-04-anjir-r3-1-design.md` | `OK: 16 requirements, 16 criteria` |

Mutation run by this review (n1 below): `ui/src/inbox-view.ts` original sha256
`f1e8c80acae80712969048308e4a12aab0af40d6aad01eda87235ec4dffae440` saved to the environment temp dir;
`isOlder` `now - at > DEFAULT_OLD_DAYS * 86400` -> `>=`; `pnpm --dir ui test`: `# pass 282`, `# fail 0` (survives);
original bytes written back, sha256 `f1e8c80a...ffae440` matches, `git status --porcelain` empty.

## Review 1 items

| Item | Verdict | Evidence |
| --- | --- | --- |
| B1 columns | closed | `ui/src/components/competence.tsx:131-134` heads `Actor id \| Stack \| Task tier \| Declared tier`, matching mockup `:613`; `declared` carried per row (`competence-view.ts` `LedgerRow`), Evidence/Age gone; status in the caption with the mockup's `chip` (`competence.tsx` `StatusChip`, mockup `:612`). Tests `competence.test.ts:409,428,435,448`. |
| B1 caption | closed | the caption reads `Status: all <n> rows <chip>. Ledger events synced <age> ago with <hub>.` (`competence-view.ts` `ledgerCaptionText`/`syncSentence`; pinned `competence.test.ts:459,484`), the mockup's line `:612`. The sync line is real data now: fix 5's `sync` field (`anjirlib/core/sync.py` `read_sync_summary`, `ops_records.py` `_SYNC`), the CLI's three `age_line` cases and the >60 s skew note mirrored, half-even rounding as Python's `:+.0f`. |
| B1 tier words | **not closed**, see B1 below | |
| B2 | closed | show-all meta `<r> recent, <o> older counted below` (`inbox-view.ts` `unansweredMeta`), matching mockup `:783`; filtered stays `<n> recent, <m> older hidden` (`:431`); older rows drawn after the recent ones in `#old-messages` (`components/inbox.tsx`, mockup `:445`). Whole strings pinned for off / on uncapped / on capped / unread (`inbox.test.ts:238-290`), group order by render (`:292-312`). The split counts returned rows only, so no older population is inferred from a capped read (R11). Progress record for fix 2 corrected (`progress.md`, Task 13 fix 4 item 5). |
| m1 | closed | `view-state.ts` `rawSlice`; `App.tsx:82` starts `sliceText` from it; `readView("?slice=R3.1").slice === ""`; test `filters.test.ts:490`. |
| m2 | closed | R14 now "counting the configured actors with evidence out of every configured actor (drawn unconfigured actors are named in their own note)", as `headMeta` counts. |

Fix 5 (Python): `read_sync_summary` keeps `_sync_line`'s error rule (any `AnjirError` -> three nulls) and its hub-match
rule; `_sync_line` rebuilds the same `state` dict for `age_line`, so the CLI text is unchanged (only `test_office_api.py`
tests changed; the CLI sync tests are untouched). Schema closed (`additionalProperties: false`, required), five tests,
mutation table rows each killed. `ui/src/api-types.ts` changes by one generated line and `test_ui.py` (types check) is
green. Fix 7: the pm-reverted `docs/reference.md` / `ops_records.py` edits are absent (the diff `dd59f49..b91955e` holds
only fix 5's reference sentence and schema). Every test name quoted in R14/AC14 exists; traceability `OK`.

## Findings

### B1 (blocking): the disclosure's Task tier and Declared tier columns print `Medium`/`High`/`Low`; the mockup prints the ledger's own `mid`/`high`/`low`, and R14 now states the departure

- Mockup (the contract, decision row 2026-11-07): every disclosure row prints the raw ledger keys in both tier
  columns, lower case: `docs/design/r3-1-final.html:615` `docs | mid | mid`, `:616` `python | mid | high`, `:621`
  `python | high | low`. The disclosure is titled "Ledger rows" and draws the ledger's values verbatim.
- Build: `ui/src/components/competence.tsx:143-145` (Task tier and Declared tier cells) prints `tierLabel(row.tier)` and
  `tierLabel(row.declared)`, and `tierLabel` maps `low/mid/high` to `Low/Medium/High` (`ui/src/competence-view.ts:46,51-53`).
  So mockup row `:615` renders as `code-writer-budget | docs | Medium | Medium`, and `:621` as `... | High | Low`.
- Spec: fix 7's R14 (`docs/specs/2026-11-04-anjir-r3-1-design.md:108`) says "each tier prints the matrix's own tier
  word (`Medium` for `mid`, `no tier` when null)", and AC14 (`:133`) requires "the declared tier through the matrix's
  tier-word rule". That is spec text contradicting the approved mockup, the class review 1 B1 and first-pass F1 blocked
  on; the change-log row cites `mockup:615-624` as its source, but those lines show `mid`. The rule's only basis is the
  old R14 m6 ("never the raw key"), written for the Select/tier-column layout the decision row replaced; `DESIGN.md`
  holds no tier-word rule (`grep -n -i "medium\|raw key\|tier word" DESIGN.md`: no match). The tests pin the departure
  (`ui/test/competence.test.ts:427,429,442-445` regex-match `tierLabel(row.tier)` / `tierLabel(row.declared)` in the
  source), so a mockup-true build fails them. (Review 1 itself proposed `tierLabel` for the declared column; that
  proposal was wrong against `:615-624` and is corrected here.)
- Fix: in the disclosure print the ledger's tier value as it is, `row.tier ?? "no tier"` and `row.declared ?? "no tier"`
  (keep `no tier` for null; the mockup draws no null row). Keep `tierLabel` where the build has no mockup counterpart
  (the cell's `proven medium`, which the mockup's score cells do not constrain). Update R14 to "each tier prints the
  ledger's own value (`mid`, `high`, `low`; `no tier` when null), as the mockup's rows do (:615-624)" and AC14
  accordingly; replace the source-regex pins with a render assertion that a `mid`/`high` row shows `mid` and `high` in
  the Task tier and Declared tier cells and that `no tier` shows for null (`renderToStaticMarkup(CompetencePanel(...))`,
  as the caption render test already does), and adjust the `:137` comment ("`mid` is "Medium" in the disclosure").

### n1 (minor): the strict 7-day boundary R11 now names is not pinned

- R11 (`spec:100`) fixes "strict `>`"; `isOlder` (`ui/src/inbox-view.ts`) uses `>`. The mutant `>` -> `>=` survives
  the whole suite (`# pass 282`, `# fail 0`, run above): the tests use 8 and 9 days only (`inbox.test.ts:247-248,297`).
  Unobservable in practice except at the exact second, so minor.
- Fix: add `message({ updated_at: NOW - 7 * 86400 })` to the figures test and expect it in `recent`.

### n2 (minor): the sync age uses the browser page clock while the read carries its own `now`; R14 does not say which

- `syncSentence(data.sync, now)` takes the page clock passed from `App.tsx:393` (as fix 6's brief asked), not the
  `competence` read's `now`. `synced_at` is a server-clock value; R11 binds payload `now` for session/message/verdict
  ages only, so this is not a violation, but R14's "synced `<age>` ago" leaves the clock unnamed.
- Fix: one R14 clause naming the clock the build uses (the page clock, so the age keeps growing on a cached read), or
  switch to `data.now` if the pm prefers payload-time ages throughout.

## Other checks, no finding

- `#old-messages` is a separate `<ol class="trail old-messages">` where the mockup uses an `<li id="old-messages">`
  inside the same list; the visual order and grouping are the mockup's, and `UnansweredPanel` is rendered once
  (`App.tsx:328`), so the fixed id is unique. Expandable ids continue across both groups (`recent.length + i`).
- Mixed-status caption (`2 proven, 1 unproven, 1 stale evidence`) has no mockup counterpart; the build's form is the
  brief's, chips per status, `proven` green.
- `ledgerCaption` counts only the disclosure's shown rows; a null read has no caption sync (plan-ambiguities fix 6
  item 1) and no panel is drawn for it.
- Python schema `_NN`/`_SN` match `{hub: string|null, synced_at: number|null, skew: number|null}`.
