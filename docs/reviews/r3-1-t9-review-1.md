blocking: B1 a not-migrated inbox read now renders "0 waiting" / "Nothing waits on your verdict." (Task 9 dropped the `not_migrated` notice); B2 the App wait-figure wiring assertion is commented out (`inbox.test.ts:327`), so a cached/dated amber wait passes; B3 Task 8 review 2 n2 is pinned only for `full` and `empty`, and loading/error/cached mutants survive

# R3.1 Task 9 review 1 (code-reviewer, strict, typescript, high)

Clone of `r3-1` at `8690c3d`; Task 9 is `dd697aa..fdd59ac`. Read: developer brief, PM gate, plan-ambiguities "Task 9",
plan Task 9 / Global Constraints / Baseline and gates / RF3, RF5, spec R9-R13, R15, AC10-AC13, DESIGN.md, and the
2026-11-04..06 rows in `docs/decisions.md`.

## Commands and output

`find anjirlib/ui/static -type f | sort | xargs shasum -a 256`, before the build:

```
08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7  assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22  assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e  assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203  assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f  assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
584663b6f512d9be13740019193d052be05785707302f0bd8754b9ab0d82838d  assets/index-CXTxzFnA.js
891093692554ef927aa2375e8d233bfcb43711705f0139cc9d16d3091594990f  assets/index-DKVfLxMs.css
2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e  assets/rolldown-runtime-WkwZ5CU-.js
f3af18c0549ff4b24153b7adfaf5a9d33d1cb0b58cd192696c07c7eef61f79e8  assets/vendor-Dg8cCk_F.js
0282d93dfc87e16b3aedf1825f5ab723107e0e486c2cf9961b159d0985ab82e4  index.html
```

- `pnpm --dir ui test`: `# tests 166`, `# pass 166`, `# fail 0`.
- `pnpm --dir ui build`: `✓ built in 215ms` (index-DKVfLxMs.css 14.26 kB, index-CXTxzFnA.js 41.21 kB,
  vendor-Dg8cCk_F.js 242.65 kB, rolldown-runtime 0.59 kB). After the build the same 10 files exist with all 10
  sha256 identical to the list above. `git status --short` printed nothing (no stale or untracked asset).
- `python3 scripts/ui_checks.py --root .`: `ok`.
- `python3 -m unittest discover -s tests -t tests -p test_ui.py`: `Ran 95 tests in 8.628s`, `OK`.
- Reviewer mutations. Each one was a single edit made from `python3 -c` with saved original bytes. Each ran
  `node --test --test-timeout=120000 'test/*.test.ts'` in `ui/` under `subprocess.run(..., timeout=600)`. The
  original bytes were written back and their sha256 checked equal (`restored ok`; `git status --short` was clean
  afterwards):

| # | Edit | Result |
|---|---|---|
| X1 | `App.tsx`: `waitingFigure(states.needs.kind, states.needs.stale, …)` → `waitingFigure("full", false, …)` | survived (`# fail 0`) |
| X2 | `region-state.ts` `annotationsForKind`: add `|| kind === "loading"` | survived |
| X3 | same: add `|| kind === "error"` | survived |
| X4 | same: `full || cached` → `full` only | survived |
| X5 | `inbox.tsx`: blocks list guard `rows(props.kind) && …` → `false && …` | survived |
| X6 | `inbox-view.ts`: block age `i.created_at` → `i.updated_at` | survived |

## Findings

### B1 (blocking): a not-migrated verdict read claims an empty queue

Evidence: the interim `InboxPanel` that Task 9 removed rendered `{d.open_verdicts.not_migrated ? <p>not migrated</p> : null}`
(`git diff dd697aa..fdd59ac -- ui/src/panels.tsx`). No code under `ui/src` reads `not_migrated` any more
(`grep -rn not_migrated ui/src` finds only `api-types.ts:27`). The server sets it when the verdict query raises
`sqlite3.OperationalError` on a read-only reader of an unmigrated database. When that happens the pending rows
were not read, and any blocks gathered before the failure are partial (`anjirlib/core/views.py:190-207`;
`tests/test_office_api.py:629`). On such a read, `isEmpty("needs")` is true (`region-state.ts`, `case "needs"`).
`waitingReading` returns `NO_WAIT` (`inbox-view.ts:90-92`). The page then prints a neutral "0 waiting" and the
empty copy "Nothing waits on your verdict." This is a claim about pending verdicts the page never read. It breaks
R9 (truthful empty treatment), R11/DESIGN.md Signature ("0 waiting" only "with nothing pending"), and the
developer's own disposition 2 ("the neutral '0 waiting' therefore never appears on a page that has not answered").
It is also a regression of an existing honest R3 notice, which Global Constraints "No refactoring unrelated"
does not allow.

Fix: in `inbox-view.ts`, `waitingReading`/`waitingFigure` return the unknown figure (`"…"`, `waiting: false`,
`known: false`, or a "not migrated" figure) when `open_verdicts.not_migrated` is true. Needs you renders a visible
line such as "Verdicts: not read (ledger not migrated)" in place of the empty claim, either through `isEmpty("needs")`
returning false or an annotation. Pin it with an `inbox.test.ts` case (`not_migrated: true` → no "0 waiting") and a
`panel.test.ts` case (Needs you is not `empty` with the empty copy).

### B2 (blocking): the App wait-figure wiring assertion never runs

Evidence: `ui/test/inbox.test.ts:327` reads
`// the page reads the wait and the figures from the pure helpers, and only Unanswered gets showAll  assert.match(APP_SOURCE, /waitingFigure\(states\.needs\.kind, states\.needs\.stale, panels\.inbox\.data\)/);`.
A newline is missing, so the `assert.match` sits inside the `//` comment and is dead. Mutant X1 survived: App
passes `"full", false` and every test stays green. With that wrong wiring, a `cached` Needs you (failed inbox
with a last good read) or a dated selection after an age-toggle change prints the old wait in amber as a current
figure. `NeedsYouPanel` draws `Reading` for `cached` (`inbox.tsx:32-34, 95-99`). That breaks R9 ("with cached data,
show it as last read … never as current success"; counts "…" while loading/error) and DESIGN.md Colour use (amber
only while waiting). This is the named requirement the pure `waitingFigure` test exists for. Without the wiring pin,
a wrong implementation passes.

Fix: put the `assert.match(APP_SOURCE, /waitingFigure\(states\.needs\.kind, …/)` on its own line. Re-run X1 and
confirm it is killed.

### B3 (blocking): binding addition n2 is pinned for two of its five kinds

Evidence: the brief's binding addition (Task 8 review 2 n2) says: "shows only when the Floor kind is `full` or
`cached` … not under loading, failed-without-data or empty. Adjust the existing matrix cases". The new cases are
`panel.test.ts` "withDesk" (`full`, annotated) and "emptyFloor" (`empty`, none). The existing case at
`panel.test.ts:985-1010` is `full` only. No case puts the Floor in `loading` (status unread), `error` (status failed
with no data) or `cached` (status failed with data) while competence is unread. Mutants X2, X3 and X4 all survived.
`Region` renders `<Annotations items={state.annotations} />` in every kind (`components/region.tsx`, after the body
switch), so X2 or X3 would put "actor names: not read" on a loading or failed Floor that draws no desk, and X4 would
drop it from a cached Floor that does draw desks.

Fix: add three `regionState("floor", …)` cases with competence `data: null` (loading or failed): status
`data: null, error: null` → `kind "loading"`, `annotations []`; status `data: null, error: HTTP_ERROR("status")`
→ `kind "error"`, `annotations []`; status with a session plus `error` → `kind "cached"`, annotation present.
Confirm X2, X3 and X4 are killed.

### m1 (minor): blocks and pending render gates are pinned only by the presence of `.map(`

Evidence: `inbox.test.ts:309-314` checks that `pending.map(` and `blocks.map(` occur in the source. Mutant X5
(blocks guard `false && …`) survived. The pure `verdictRows` split is pinned, and the on-screen check is the
Task 12 browser row "blocks vs pending on screen", so this is not blocking. Fix: match the guard text
`rows\(props\.kind\) && r\.blocks\.length > 0` (and the same for pending) in the source pin.

### m2 (minor): block age source (disposition 4) is unpinned

Evidence: mutant X6 (`created_at` → `updated_at` for blocks) survived, because the fixture `verdict()` sets both
times to `NOW - 100` (`inbox.test.ts:27-28`). With the mutant, a real block (server sends no `updated_at`) reads
"age unknown". Fix: in the split test, give the block `created_at: NOW - 3600, updated_at: undefined` and assert
`rows.blocks[0].age === ageText(NOW, NOW - 3600)`.

### m3 (minor): Needs you / Unanswered show fallback project labels without "labels: not read"

Evidence: with status failed, `projectLabel(i.project_id, null)` silently gives the key fallback in
`inbox-view.ts:139,147,161`. Neither region has a status annotation (`ANNOTATION_TEXTS` in `region-state.ts` lists
only `projects`, `runs`, `floor`). R10 says "label the map as not read when failed", and R8's table names "project
labels" as a status consumer. The table and the Task 7 matrix attach that only to Projects, so this is minor. Fix
(Task 10 can share it with Runs): add `needs: { status: ["project labels: not read"] }` and the same for
`unanswered`, with matrix cases, or record the scope decision.

### m4 (minor): comment contradicts the code

Evidence: `inbox-view.ts:100-101`: "A loading, failed, cached or halted region … is '…' and amber". The code
returns `waiting: false` (never amber), and the test asserts that. Fix: "… is '…' and never amber".

### m5 (minor): `aria-label` on a generic span

Evidence: `inbox.tsx:56` puts `aria-label="Waiting for your verdict"` on a role-less `<span>`. ARIA 1.2 prohibits
naming the generic role, and screen readers usually ignore it, so the reading has no accessible label. Fix: add a
visually hidden text prefix ("Waiting for your verdict:") inside the `<p>`, or give the line `role="group"` with
the label. Check the result in the Task 12 AT walk.

### m6 (minor): two test-format nits

Evidence: `panel.test.ts` puts the n1 test's opening comment on the same line as `() => {`
(`…while loading", () => {  // Task 8 review 2 n1: …`). That comment is harmless, but it is the same pattern that
hid B2. `panel.test.ts` also puts a mid-file `import { unansweredFigures, … } from "../src/inbox-view.ts";` before
the Task 9 block. Fix: put line breaks back and move the import to the top of the file.

## Checked and found right

- Binding additions: m4 Unanswered half (`panel.test.ts` "Unanswered shows its rows…" covers rows with no verdict,
  hidden-only `empty` with count "31" and the toggle enabled, overflow-only `full`, failed → `cached` with "…").
  n1 test present and correct. n3 `border-color: var(--destructive)` present and pinned (`styles.test.ts`). No new
  `@radix-ui/*`. Helpers are in `.ts`. No `dangerouslySetInnerHTML`/`innerHTML`/`DOMParser`. Bodies and ids are
  React text nodes. `package.json`/lock untouched.
- R11: the reading is the oldest available pending `updated_at` against `inbox.now`; no pending gives a neutral
  "0 waiting"; an all-null pending set reads "unknown" and is not fabricated; a future time reads 0. Verdicts take
  no `showAll`. `hidden_old` and `more` are separate figures and never summed, and the show-all copy names the
  20-row cap and no older total.
- R13/DESIGN.md Names: the kind word comes only from `sender_kind`/`recipient_kind`, an unknown kind gets no word,
  a block shows its sender only, and the sentence follows the DESIGN.md form ("Session … asked Seat … in …").
  `ExpandableText`: button with `aria-expanded`, `aria-controls` pointing at an always-present `hidden` content
  element, ids from scope plus index (never from the message id), 44px `min-height`, line-clamp preview (no
  `nowrap`), `pre-wrap`/`overflow-wrap: anywhere` body.
- DESIGN.md type: reading 48px / 72px at ≥72rem, mono 400, −0.04em, line-height 1, unit Sans 23px; amber gated on
  `data-waiting="true"`.
- Build reproducible; G and U test_ui.py green.

Browser rows the plan names for Task 9 (hidden-only toggle to actual rows, stale response counts, blocks vs pending
on screen, null/future timestamps, unknown/cross-project parties, long malicious bodies with ARIA/focus, rail fit
and no clipping) stay with Task 12 and were not run here.
