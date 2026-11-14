OK

# R3.1 Task 9 review 2 (code-reviewer, strict, typescript, high)

Clone of `r3-1` at `4e3a69d`. Task 9 is `fdd59ac`, and fix 1 is `7d99663..4e3a69d` (`6ce6f40` code, `4e3a69d` PM gate).
I read the round 1 report, the decisions row "Task 9 review 1", the fix 1 brief, the PM "Fix 1 gate", and the
plan-ambiguities sections "Task 9" and "Task 9 fix 1". I also read `git diff 7d99663..6ce6f40 -- ui/src ui/test` and the
current `ui/src/components/inbox.tsx`, `ui/src/inbox-view.ts`, `ui/src/region-state.ts` and `ui/src/readability.ts`.

## Commands and output

- `pnpm --dir ui test`: `# tests 171`, `# pass 171`, `# fail 0`.
- `pnpm --dir ui build`: `✓ built in 245ms` (index-DKVfLxMs.css 14.26 kB, rolldown-runtime-WkwZ5CU-.js 0.59 kB,
  index-DVYKsHv0.js 41.63 kB, vendor-Dg8cCk_F.js 242.65 kB).
  Static sha256 check. I started the build before I captured the pre-build list, so the baseline is the committed
  tree at HEAD. That is the same baseline, because the tree was clean at the start. A Python script hashed every file
  under `anjirlib/ui/static/` on disk after the build and compared each one with `git show HEAD:<path>`. Result:
  all 10 files `same-as-HEAD`, `file sets equal: True 10`, and `git status --short --untracked-files=all` was empty
  (no stale or untracked asset):

  ```
  08949f72…  assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
  01d28544…  assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
  3b646991…  assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
  0717336f…  assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
  8960851d…  assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
  89109369…  assets/index-DKVfLxMs.css
  09a5c0b5…  assets/index-DVYKsHv0.js
  2629f2ad…  assets/rolldown-runtime-WkwZ5CU-.js
  f3af18c0…  assets/vendor-Dg8cCk_F.js
  267a3e70…  index.html
  ```
- `python3 scripts/ui_checks.py --root .`: `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: `Ran 95 tests in 8.877s`, `OK`.
- Mutations. Each edit was one exact-string replacement (count asserted to be 1), made by a script under TMPDIR. It
  ran `node --test --test-timeout=120000 'test/*.test.ts'` in `ui/` under `subprocess.run(..., timeout=600)`, then
  wrote the original bytes back and asserted the sha256 matched. Every row printed `restored ok`.

| # | Edit | Result |
|---|---|---|
| X1 | `App.tsx`: `waitingFigure(states.needs.kind, states.needs.stale, …)` → `waitingFigure("full", false, …)` | killed (`not ok 56` Needs you shows both verdict kinds…) |
| X2 | `region-state.ts` `annotationsForKind`: add `\|\| kind === "loading"` | killed (`not ok 112` Floor annotates actor names only when it draws desks… (B3)) |
| X3 | same: add `\|\| kind === "error"` | killed (`not ok 112`) |
| X4 | same: `full \|\| cached` → `full` | killed (`not ok 112`) |
| X5 | `inbox.tsx`: blocks guard `rows(props.kind) && …` → `false && …` | killed (`not ok 56`) |
| X6 | `inbox-view.ts`: block age `i.created_at` → `i.updated_at` | killed (`not ok 50` every returned pending verdict and block is kept…) |
| Y1 | `inbox.tsx`: `{notMigrated ? <p className="annotation">…` → `{false ? <p className="annotation">…` | **survived** (`# fail 0`) |
| Y2 | `region-state.ts`: drop `if (verdictsUnread(panels)) return false;` | killed (`not ok 111` (B1)) |
| Y3 | `inbox-view.ts`: drop the `not_migrated` → `UNKNOWN_WAIT` line | killed (`not ok 48`, `not ok 111`) |
| Y4 | `region-state.ts`: drop `needs: { status: [...] }` | killed (`not ok 87`, `not ok 113` (m3)) |
| Y5 | same for `unanswered` | killed (`not ok 87`, `not ok 113`) |
| Y6 | `inbox.tsx`: drop the visually hidden "Waiting for your verdict: " span | killed (`not ok 57`) |

## Round 1 findings

- **B1: closed.** `waitingReading` returns `UNKNOWN_WAIT` when `open_verdicts.not_migrated` is true
  (`ui/src/inbox-view.ts:98`). A `full` or `empty` kind therefore cannot print "0 waiting", and the figure is never
  amber. `isEmpty("needs")` is false for that read (`ui/src/region-state.ts:224-232`), so the Region wrapper does not
  print "Nothing waits on your verdict.". `NeedsYouPanel` prints `Verdicts: not read (ledger not migrated)`
  (`ui/src/components/inbox.tsx:97,108,112`). Any partial blocks are still listed. Y2 and Y3 are killed. The
  developer chose `isEmpty` false plus a body line over an annotation and recorded that under plan-ambiguities
  "Task 9 fix 1" item 1. The reasoning holds: an annotation is keyed by a source panel, while `not_migrated` describes
  the region's own read. The render gate of the line is not pinned (n1 below).
- **B2: closed.** The assertion now sits on its own line (`ui/test/inbox.test.ts:362`), and X1 is killed.
- **B3: closed.** The new case at `ui/test/panel.test.ts:383-420` covers all four kinds: loading, error with no data,
  cached, and full. X2, X3 and X4 are each killed.
- **m1: closed.** The source pins now match both render guards and the `messageRows` gate
  (`ui/test/inbox.test.ts:345-350`). X5 is killed.
- **m2: closed.** The block fixture has `created_at: NOW - 3600, updated_at: undefined`, and the test asserts
  `ageText(NOW, NOW - 3600)`. X6 is killed.
- **m3: closed as the PM disposed.** Both regions carry `project labels: not read` from the status read
  (`ui/src/region-state.ts:112-113`). There are matrix cases for full, empty, status loading (none, which keeps the
  n1 rule) and status success (none), and `failedRegions` stays `["floor"]`. Y4 and Y5 are killed. The rule follows
  Projects and is not gated by kind (n2 below).
- **m4: closed.** The comment now says "never amber" (`ui/src/inbox-view.ts:109-110`).
- **m5: closed.** The line now holds a visually hidden span "Waiting for your verdict: " in front of the figure. No
  `aria-label` remains in the inbox markup. `.visually-hidden` exists (`ui/src/app.css:302`). Y6 is killed. The AT
  check of how the line is read out stays in Task 12.
- **m6: closed.** The n1 test's comment is on its own line, and every import in `panel.test.ts` is now at the top
  (lines 1-20). A grep found no other `{  //` or `;  // assert` patterns in the two test files.

## New findings

### n1 (minor): the not-migrated line's render gate is pinned only by its pieces

Evidence: mutant Y1 (`{notMigrated ? <p …>` → `{false ? <p …>`) survived all 171 tests. The pins at
`ui/test/inbox.test.ts:366-367` match the flag expression `props.state.data?.open_verdicts.not_migrated === true` and the
element `<p className="annotation">{NOT_MIGRATED_COPY}</p>`. They do not match the gate that joins the two, so this is
the same pattern round 1 m1 found on the lists. No test asserts the text of `NOT_MIGRATED_COPY` either. With Y1 applied,
the page still makes no false claim: the region is not empty, the figure is "…", and no empty copy is printed. The only
loss is the explanation line. The brief also assigns "the not-migrated line" to the Task 12 browser rows. This is
therefore minor, not blocking.
Fix: pin the whole gate, `/\{notMigrated \? <p className="annotation">\{NOT_MIGRATED_COPY\}<\/p> : null\}/`, and assert
`NOT_MIGRATED_COPY === "Verdicts: not read (ledger not migrated)"`. This can go into Task 10 or the Task 13 mutation pass.

### n2 (minor): the inbox regions' label annotation also appears over a loading or failed body

Evidence: `annotationsForKind` gates by kind only for the Floor (`ui/src/region-state.ts:183-187`). Take a page where
both inbox and status failed. Needs you and Unanswered are then `error` with no rows, yet they carry
`project labels: not read`, a note about a label the body does not draw. The same applies while the inbox loads and
status has failed. This is the Task 8 review 2 n2 situation in another region. The developer chose this deliberately
("the Projects rule", plan-ambiguities "Task 9 fix 1" item 2), and the PM disposition says "the same rule Projects
has", which Projects implements without a kind gate. So the code matches the disposition, and this is a note, not a
defect. Fix (optional, PM's call): gate `needs`/`unanswered` like the Floor (`full`/`cached`/`empty`), or record that
an ungated note is accepted.

### n3 (minor, outside Task 9's diff): Projects counts a not-migrated verdict read as zero pending

Evidence: `buildProjects` counts pending and blocks from `inbox.open_verdicts.items` and never reads `not_migrated`
(`ui/src/readability.ts:170-173`). On an unmigrated ledger, every project cell shows a pending count of 0 that was
never read, with no annotation. B1 fixed this for Needs you but not for the strip. This is Task 8 code, and the plan
puts strip figures under Projects, so it does not block Task 9. Fix: in Task 10, or as a recorded carry, add a
`not_migrated` → pending `null` rule (render "…"), or a Projects annotation "pending: not read (ledger not migrated)",
with a matrix case.

## Checked and found right

- Fix 1 changes only `ui/src/inbox-view.ts`, `ui/src/region-state.ts`, `ui/src/components/inbox.tsx`,
  `ui/test/inbox.test.ts`, `ui/test/panel.test.ts` and the rebuilt static files. All are inside the brief's list.
  `App.tsx`, `app.css`, `api*.ts`, the package files and the Python files are unchanged.
- No `dangerouslySetInnerHTML`, `innerHTML` or `DOMParser` was introduced. The new copy is a React text node.
- The PM's gate figures match my re-run (T 171, B reproducible, G ok, U 95 OK).

Browser rows for Task 9 (the not-migrated line on screen, the named reading under AT, and the rest listed in the brief)
stay with Task 12 and were not run here.
