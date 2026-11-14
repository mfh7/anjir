blocking: B1 room summaries keep the generic +2px focus-ring offset; DESIGN.md requires -3px for room summaries (seam neighbours)

# R3.1 Task 8 review 1 (code-reviewer, strict)

Scope: `418edc0..52a92c2` (Task 8), clone at `30229ea` (adds only `docs/evidence/r3-1/t8-pm-gate.md`).
Read: developer brief `docs/evidence/r3-1/t8-developer-brief.md`, PM gate `t8-pm-gate.md`, `.devrun/r3-1/plan-ambiguities.md`
"Task 8", plan Task 8 / Global Constraints / Baseline and gates / RF5 / M8 row, spec R10-R13, R15, AC11-AC13, DESIGN.md
(Layout, Names, Components, Controls/States, Counts), `docs/decisions.md` 2026-11-04/05 rows (light gate, Task 7 review 1 m2),
server shapes (`anjirlib/core/views.py:395-452`, `anjirlib/api/ops_views.py:85-106`, `anjirlib/core/seat_runner.py:1096-1103`).

## Commands

`pnpm --dir ui test`

```
1..148
# tests 148
# pass 148
# fail 0
```

`pnpm --dir ui build` (sha256 of every file under `anjirlib/ui/static/` before and after: identical, 10 files, `git status --short` empty after the build)

```
✓ 47 modules transformed.
../anjirlib/ui/static/index.html                     0.52 kB
../anjirlib/ui/static/assets/index-bmaeDAr2.css     12.83 kB
../anjirlib/ui/static/assets/index-BP9blSqS.js      36.37 kB
../anjirlib/ui/static/assets/vendor-Dg8cCk_F.js    242.65 kB
(+ rolldown-runtime-WkwZ5CU-.js and the five Plex woff2)
✓ built in 195ms

before = after:
51d30e1f…aabca  index.html
08949f72…380f7  ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
01d28544…e8e22  ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
3b646991…dab0e  ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
07173369…62203  ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
8960851d…8ec2f  ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
86fc4d0b…c9cde  index-BP9blSqS.js
7b9e1a63…6daa   index-bmaeDAr2.css
2629f2ad…4527e  rolldown-runtime-WkwZ5CU-.js
f3af18c0…f79e8  vendor-Dg8cCk_F.js
```

`python3 scripts/ui_checks.py --root .` → `ok`

`python3 -m unittest discover -s tests -t tests -p test_ui.py` → `Ran 95 tests in 8.063s` / `OK`

Mutation (test-gap probe; original bytes saved, `node --test --test-timeout=120000 test/readability.test.ts test/panel.test.ts`
from `ui/` under `subprocess.run(..., timeout=600)`, bytes restored, sha256 of `ui/src/readability.ts` matches the original: `True`):

| id | mutation | result |
|---|---|---|
| X1 | `latestRun`: move the `ended_at === null → running` check above the `kind === "refusal"` check | survived (`# pass 58`, `# fail 0`) |

## What is right

- `projectKey`/`projectLabel`/`buildProjects`/room derivation are pure, in `ui/src/readability.ts` (spec m10); 12 chars only
  for lowercase 40-hex, explicit id whole, null → `No project`, no raw path, no name map (R10).
- Strip ids = map ∪ ids from successful status/inbox/newest-200 reads, null excluded; four independent figures, unread
  source → `null` → "…"; seated includes non-live seats with a separate "not live" note; latest = first newest-200 row,
  `no run in the latest 200` for absence; App feeds `panels.projectRuns`, never the sliced `panels.runs` (AC11).
- Rooms only for returned sessions or `hidden_dead_old` evidence, never a map-only id; null project one room, last;
  all-hidden rooms keep label and count; `totalHidden` is the per-room sum incl. No project and is what the toolbar shows
  (`ui/src/App.tsx:249`); `hidden_dead_auto` never allocated to a room (R11).
- Ages use `status.now`, null → "Seen unknown", future clamped (no negative age).
- Task 7 review 1 m2: `openRoomAndFocus` sets `open`, then `scrollIntoView`, then `focus` on the room's `summary`; missing
  room → Floor head (`ui/src/region-state.ts:499-529`), order pinned (`ui/test/readability.test.ts:337-393`).
- Native `details`/`summary`, `<nav>` of `<button>` cells, no new package/Radix, no `href`; `≥3` desks span two tracks only
  under `@container floor (min-width: 30.5rem)`; caret transition covered by the reduced-motion reset.
- Package files and `ui/src/api.ts` unchanged; Needs you, Unanswered, Runs, Competence keep interim bodies (plan finding 10).

## Findings

### B1 (blocking) Room summaries draw the focus ring at +2px, not the -3px DESIGN.md requires

Evidence: `ui/src/app.css:417-425` gives `summary:focus-visible` `outline-offset: 2px`; `.room > summary`
(`ui/src/app.css:562`) adds no focus rule. The strip cells got the inset rule (`ui/src/app.css:477-480`), the room summaries
did not. DESIGN.md Controls/States: "offset −3px for what sits edge to edge with a seam (strip cells, room summaries, …) so
no neighbour paints over it". The rooms are exactly such a seam grid (`.rooms { gap: 1px; background: var(--border) }`), and
the room summary is the focus target of every strip cell (R15, AC13 "visible rings not painted over", RF5). The source is
wrong against a rule that names this element, so this is not only a Task 12 geometry question.

Fix: add
```css
.room > summary:focus-visible {
  outline: 2px solid var(--ring);
  outline-offset: -3px;
}
```
and pin it with a source-text assertion in `ui/test/readability.test.ts` (same style as the existing CSS/markup pins), e.g.
read `ui/src/app.css` and assert a `.room > summary:focus-visible` block with `outline-offset: -3px`.

### m1 (minor) Refusal-over-running precedence is untested

Evidence: X1 above survived. The only refusal cases (`ui/test/readability.test.ts:151-163`) have `ended_at` set, so a
`latestRun` that checks `ended_at === null` first still passes. R10 says "refused takes precedence, unfinished reads
running". Not blocking: the server writes refusal rows with `ended_at` set (`anjirlib/core/seat_runner.py:1099`,
`anjirlib/core/seat_runs.py:246`), so the wrong order is unreachable from today's data.
Fix: add a case `run({ kind: "refusal", ended_at: null, verdict_line: "x" })` expecting `kind: "refused"`.

### m2 (minor) A failed or still-loading competence read silently turns every configured desk actor into a bare id

Evidence: `ui/src/App.tsx` `buildFloor(panels.status.data, panels.competence.data?.actors ?? null)`;
`ui/src/readability.ts:198-206`. This follows DESIGN.md Names ("configured name … when Competence configures that id, the
bare id when it does not"), but the Floor has no competence annotation (`ui/src/region-state.ts:112-115` annotates only
`runs ← competence`), so with competence failed a configured actor looks the same as an unconfigured one, with nothing
saying "not read". The status payload already carries the configured name (`views.py:446`, `actor`).
Fix (pick one, record it): add `floor: { competence: ["actor names: not read"] }` to the annotation table, or fall back to
the status `actor` name when competence is unread. Disposition 5 in plan-ambiguities should be updated either way.

### m3 (minor) Age units can wrap away from their number

Evidence: `ui/src/readability.ts:245-248` builds `Seen 10 s ago` with plain spaces. DESIGN.md Layout: "only units stay
together (`7&nbsp;d`)".
Fix: use ` ` between the number and the unit (`${s} s`), and update the `seenText` test strings.

### m4 (minor) The strip's `refused` chip has no chip shape

Evidence: `ui/src/app.css:525` styles `.cell .chip--bad` with colour/background only; the chip shape (padding, 1px border,
4px radius per DESIGN.md Spacing) exists only as `.room .chip` (`ui/src/app.css:591`).
Fix: make the base `.chip` rule unscoped (or add `.cell .chip`), keeping the room variant.

### m5 (minor) Room React key can collide

Evidence: `ui/src/components/floor.tsx:180` keys rooms by `r.projectId ?? "(none)"`; an explicit project id `(none)` is
legal (explicit ids are whole, arbitrary strings) and would collide with the null room.
Fix: key by `r.roomId`, or by `r.projectId === null ? "null:" : "id:" + r.projectId`.

### m6 (minor) An obfuscated expected value in a test

Evidence: `ui/test/readability.test.ts:191` builds the expected row as `[... , "running"].map((v, i) => (i === 5 ? "result" : v))`.
Fix: write `[SHA, SHA.slice(0, 12), SHA.slice(0, 12), null, 1, "result"]`.

### m7 (minor) The toolbar wiring to `floor.totalHidden` is not pinned

Evidence: `ui/src/App.tsx:249` is correct, and `ui/test/panel.test.ts` shows `totalHidden` equals the payload sum, but no
test reads the App wiring, unlike the `buildProjects` argument pin (`ui/test/readability.test.ts:399-412`).
Fix: add `assert.match(APP_SOURCE, /hiddenCount\(states\.floor\.kind, floor\.totalHidden/)` to the existing App source test.

Browser rows (seeded room focus/open/fallback, on-screen hidden counts, long desk ids, container-span geometry, focus-ring
painting) stay with Task 12 as the brief says. B1 is raised here because the source itself contradicts DESIGN.md.
