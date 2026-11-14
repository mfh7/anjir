# R3.1 office page: Anti Slop audit of the three "sol" directions

Audit of `docs/design/r3-1-sol-direction-a.html` (A, Project register), `-b.html` (B, Room roster) and `-c.html`
(C, Handoff watch) against Anti Slop v3.2.25 (`skills/antislop/VERSION` = 3.2.25). Skills applied as written:
`antislop` (core, Delivery Gate), `antislop-ui`, `antislop-human` (with `contrast-check.py`), `antislop-layoutmobile`,
`antislop-copywriting`. The direction files were not edited. The designer's own gate report
(`docs/design/r3-1-sol-directions.md:223-299`, "PASS" for all three) was treated as a claim to check, not as evidence.

## How the audit was run

- **Mode.** The user asked for antislop's *after* (audit) mode in this session. It follows the Mode 2 format:
  numbered findings citing R-XX, priority by tier, nothing fixed. The file path named in the request replaces the
  default `anti-slop/audit-001-YYYY-MM-DD.md`.
- **Severity.** Hard Gate rule = HIGH, Purpose-Gate rule = MEDIUM, Quality Lock or Craftsmanship item = LOW. Findings
  from the companion skill checklists take the tier of the R-XX they cite. *Advisory* rows do not fail a gate.
- **Run (R-35), and its limit.** Browser automation was denied in this session (both Playwright servers refused
  permission), so no page was rendered or clicked by this audit. As R-35 allows for that case, every control was
  verified by **code inspection** of the markup, CSS cascade and inline script. Overflow, rendered target sizes and the
  200% text check could not be measured; they are judged from the CSS only and marked as such.
- **Designer's evidence.** `r3-1-sol-directions.md:192-198` cites `.hallmark/verification.json`, `verify.mjs`, the
  six `contrast-*.json` files and the screenshot folders. None of them exists in this directory (glob for `.hallmark`
  returns nothing), so the recorded click-through and contrast claims could not be checked against their artifacts.
- **Contrast.** Each file's `:root` and `:root[data-mode="dark"]` token blocks were parsed, `var()` references
  resolved per scheme, every `oklch()` converted to sRGB hex (OKLab to linear sRGB, clipped, gamma-encoded) and each
  pair passed to the skill's `contrast-check.py`. Script: `/tmp/r31-audit/contrast.py`. The text ratios reproduce
  the designer's published table to two decimals (e.g. A muted/desk 5.56 / 7.08), so the conversion agrees with theirs.
  Full tables are in the appendix.

## Findings shared by all three directions

The three files share one skeleton: identical markup, copy, data, script and base stylesheet. Only the token block
and 15 to 20 override lines (B `:193-211`, C `:193-212`) differ. These findings recur with the same fix; each
direction section lists them again by its own line numbers.

| # | Rule | Severity | Finding |
| --- | --- | --- | --- |
| S1 | R-35 | HIGH | The delivered PASS rests on artifacts that are not in the delivery (`.hallmark/*`, `r3-1-sol-directions.md:194-198`), and one recorded result is contradicted by the code: "all six retries also work from all-error" (`:214`). The panels come back, but the page stays half-broken (S2). |
| S2 | C-2, C-4 | LOW | Retry leaves the age filters locked. With Data state = Error on All panels, `render()` disables both age toggles and sets "Hidden counts unavailable". Each Retry restores its panel; after the last one the handler sets `state = 'full'` but never calls `render()` or `syncFilters()`, so both toggles stay `disabled` and the note keeps saying counts are unavailable. Clearing it needs the Data state select. Study path only, but it is the path the designer recorded as passing. |
| S3 | antislop-human Non-Text Contrast (WCAG 1.4.11) | MEDIUM | Interactive surfaces are told apart from the page by under 3:1. Hover feedback (`summary:hover`, `.project:hover`, `button:hover` = `--secondary` on the page) is 1.13 to 1.18:1 in every direction and scheme. Project-link boundaries: A rule 1.78 / 2.54, B card fill 1.13 / 1.18, C card fill 1.08 / 1.07. Every control carries a text label, so WCAG 1.4.11 itself is met; the skill checklist asks for 3:1 on every component boundary and state. The designer measured only field edge and focus (`r3-1-sol-directions.md:198`). |
| S4 | R-03 (layoutmobile Overflow Hidden Clipping) | advisory | `html, body { overflow-x: clip }` (`:54`) would hide any horizontal leak. Not measured here (no browser). By CSS reading no fixed width exceeds 320 px: `* { min-width: 0 }`, `overflow-wrap: anywhere` on ids, tables reflow to labelled records below 45rem, the widest fixed control is the 11rem slice input. |
| S5 | antislop-human, WCAG 3.1.2 Language of Parts | LOW | The second unanswered message quotes Indonesian ("Tidak dulu. PR #11 tetap tanpa anjir quota; ...") inside `<html lang="en">` with no `lang="id"`, so a screen reader reads it with English phonetics. Outside R-39's literal list, so it does not fail the gate. |
| S6 | R-39 / WCAG 4.1.2 (antislop-human state attributes) | LOW | The age filters use `aria-pressed` *and* swap their label between "Show" and "Hide", so assistive tech announces "Hide old sessions, toggle button, pressed": two signals that disagree. The designer removed this pattern from the theme button for the same reason (`r3-1-sol-directions.md:70`) but kept it here. Not "ARIA contradicting the native role", so not a gate fail. |
| S7 | C-4, R-38 | LOW | The hidden-session counts do not add up. The toolbar says 14 dead sessions hidden; the rooms account for 5 + 1 + 2 = 8, and the "5 more projects" room mentions none. The 6 left over appear nowhere. |
| S8 | R-40, antislop-ui Web Baseline | advisory | R-40 passes as written: the Tailwind CDN script is `defer`, there is no media. Two notes. The Google Fonts stylesheet (`:10`) is render-blocking third-party CSS (R-40 names scripts only). The CDN URL is unpinned, and the page uses Tailwind only for four body classes the hand CSS already sets (`:196`), so the script adds a third-party dependency for nothing. Directions.md already scopes the CDN to the mockup. |
| S9 | antislop-copywriting (negative parallelism) | advisory | Three "X, not Y" lines: "Actor evidence, not availability", "“Live” is ledger state, not a recency estimate", "not a live connection". Each one rules out a real misreading of ledger data, so they stay; listed only because the checklist names the shape. |
| S10 | R-27 (live regions) | advisory | Each of the six region-state boxes is `role="status"`. With All panels in Error, six announcements queue at once. |

Shared passes, all three (checked in source):

- **No slop markers:** no em or en dash and no ` -- ` (grep over all three files: 0 hits; `'−'` at `:104` is U+2212
  minus), no buzzwords (R-16), no generic CTAs (R-15), no glow, glass, gradient, background grid, icon library,
  emoji or decorative dot (R-01, R-04, R-07, R-10, R-13), no capsule or eyebrow badge (R-09), no shadows (R-12).
- **Navigation:** every `href` targets an existing id (`#main`, `#p-anjir`, `#p-ao`, `#p-ui5`, `#p-abap`, `#p-more`);
  a project click while Floor is in a non-full state scrolls to the Floor instead of a hidden room (R-24, R-26).
- **Controls with behaviour (R-26):** scheme button, four study selects, both age toggles, slice input, Clear filter,
  Retry, every disclosure. Retry is wired (unlike the earlier set).
- **States (R-27):** every one of the six regions has loading ("Loading sessions…", `aria-busy`, skeleton
  `aria-hidden`), empty (cause + next step, e.g. "Nothing needs your verdict. Pending verdict requests and open blocks
  appear here."), and error (cause + Retry, or a named token error). Slice filter has its own empty result. The
  skeleton is static, with no loop.
- **Example data:** header "Read-only example ledger" and footer provenance label it (R-17, R-38). The source mockup
  is not in this directory, so the values were not traced to it.
- **Scheme (R-21, R-34):** System default, working explicit switch, both palettes complete (no token undefined in dark).
- **Text contrast (R-25):** every text pair passes in both schemes. The lowest is **5.04:1** (B, muted label on the
  hovered project card) and **5.07:1** (A, muted metadata on the seated desk), lower than the "smallest tested
  5.56:1" the designer reports (`r3-1-sol-directions.md:198`), because that pair was not tested. Still over 4.5.
- **Keyboard and focus (R-32):** native controls only, logical source order, skip link, 3px `:focus-visible` ring at
  5.92 to 11.95:1 against every surface it sits on (C's queue ring 8.78 / 9.36).
- **Semantics (R-39):** `lang`, unique `<title>`, one `h1`, `h2` only, `header`/`nav`/`main`/`aside`/`footer`, no
  zoom block, `cursor: pointer` base layer (`:63`), `not-allowed` on disabled, a 1px `:active` press on every
  control, `prefers-reduced-motion` handled, visible labels on every field.
- **Targets (R-03):** `summary`, `button`, `input`, `select` and `.skip` all set `min-height: 44px`; project links
  are full cells. (CSS reading, not measured.)
- **Dials (Block 3):** declared with a Design Read line per direction (`r3-1-sol-directions.md:47`, `:95`, `:143`).
  MOTION 1 holds: the only motion is the 1px press.

---

## Direction A: Project register

| # | File:line | Rule | Severity | Finding | Fix |
| --- | --- | --- | --- | --- | --- |
| A1 | `r3-1-sol-direction-a.html:258`, CSS `:74`, `:122` | R-39 | HIGH | The pending-verdict disclosure has no hover state. Its hover colour (`summary:hover` = `--secondary`) equals the queue's own fill (`--warning-surface` = `var(--secondary)`), so nothing changes under the pointer. It is the one control that marks the page's only open request. | Give `.queue summary:hover` a non-colour cue, as C does (`text-decoration: underline`), or a fill other than `--secondary`. |
| A2 | `r3-1-sol-directions.md:194-198`, `:214` | R-35 (S1) | HIGH | Evidence artifacts absent; the Retry result is overstated. | Ship the verification output with the study, and re-record Retry after fixing A3. |
| A3 | `:364`, `:366-367`, `:382-387` | C-2, C-4 (S2) | LOW | Age toggles stay disabled after all panels are retried. | Call `render()` at the end of the Retry handler (it already recomputes `blocked` and the note). |
| A4 | `:85-86`, `:74` | Non-Text Contrast (S3) | MEDIUM | Project-cell rule 1.78 / 2.54; hover fill 1.14 / 1.17. The seated desk differs from a normal desk by 1.10 / 1.20 (`:109-110`). It also carries a "Seated:" label, so that one is not colour-only. | Darken `--border` to at least 3:1 on the page, or add an underline on hover for links and summaries. |
| A5 | `:267` | WCAG 3.1.2 (S5) | LOW | Indonesian quote without `lang`. | Wrap the quoted words in `<span lang="id">`. |
| A6 | `:217-218`, `:376-377` | WCAG 4.1.2 (S6) | LOW | `aria-pressed` plus a changing label. | Keep `aria-pressed` and a fixed label ("Old sessions (14)"), or drop `aria-pressed` and keep Show/Hide. |
| A7 | `:217`, `:232`, `:243`, `:246` | C-4, R-38 (S7) | LOW | 14 hidden in the toolbar, 8 accounted for in the rooms. | Put the other 6 in "5 more projects" (`:248`), or say they have no project. |
| A8 | `:22-33`, `:100-110`; `r3-1-sol-directions.md:62` | R-20 (swap test), antislop-ui Sterile Default | LOW | With the logo swapped, A reads as a generic admin ledger: near-white sheet, thin grey-blue rules, square corners, one blue, no surface that is A's own. Its stated motif, the assigned-seat entry, is a desk tinted 1.10:1 away from its neighbours plus a label. ENERGY 1 is a declared choice, and the designer admits the cost ("lowest visual ceremony", `:62`), so this is a liveliness gap, not a mistake. | Make the seat entry visibly A's: e.g. an ink rule or a square seat marker in `--primary` at 3:1+, used again on the seated count in the strip. |
| A9 | `:54`, `:10`, `:14`, `:344`, `:249` | S4, S8, S9, S10 | advisory | Shared notes. | See the shared table. |

**A contrast (both schemes):** every text pair passes. Lowest: muted metadata on the seated desk, 5.07 (light) and
5.89 (dark). Focus ring 7.50 to 11.95 on every surface. The fails are non-text only: rules, hover fill, desk tint
(A4).

**A gate result: FAIL.**

- **Hard Gate:** FAIL on R-39 (A1, direction-specific) and R-35 (A2, shared evidence). Every other item passes.
- **Purpose-Gate:** PASS. Nothing in the technique list is used.
- **Liveliness:** PASS. Dials 1/1/1 are declared and held, the focal point and accent are present, and the identity
  motif is present but weak (A8).
- **Craftsmanship & Quality Locks:** FAIL on C-2/C-4 (A3, A7) and R-20 (A8), all LOW.
- **Supplements:** Human checklist fails non-text contrast (A4). UI, Layoutmobile and Copywriting pass by inspection.

---

## Direction B: Room roster

| # | File:line | Rule | Severity | Finding | Fix |
| --- | --- | --- | --- | --- | --- |
| B1 | `r3-1-sol-direction-b.html:244`, `:254`, `:260`, `:264`, `:267`; CSS `:74`, `:197` | R-39 | HIGH | None of the five room summaries has a hover state. B fills each room with `--secondary` (`:197`), and the base `summary:hover` paints the same `--secondary`, so the pointer changes nothing on the page's main control. The designer's R-39 PASS ("hover/active/disabled states", `r3-1-sol-directions.md:248`) does not hold here. | Use a non-colour cue on `.room > summary:hover .room-name` (underline), or hover to `--accent` *plus* the underline, since `--accent` on `--secondary` is only 1.20:1. |
| B2 | `:277`, CSS `:122`, `:205` | R-39 | HIGH | Same defect on the verdict disclosure: the queue fill is `--warning-surface` = `--secondary`, the same as the hover fill. | As A1. |
| B3 | `r3-1-sol-directions.md:194-198`, `:214` | R-35 (S1) | HIGH | Evidence absent; the Retry result is overstated. | As A2. |
| B4 | `:383`, `:385-386`, `:401-406` | C-2, C-4 (S2) | LOW | Toggles stay disabled after all panels are retried. | As A3. |
| B5 | `:194-195`, `:197` | Non-Text Contrast (S3) | MEDIUM | Project cards and rooms are fills of `--secondary` on the page at 1.13 / 1.18; card hover (`--accent` on `--secondary`) is 1.20 / 1.22. The room is a link-free group, so it is structural; the cards are links. | Add a 3:1 edge to the cards (e.g. `--input` at 5.52 / 6.88) or an underline on hover. |
| B6 | `:6` | C-1, R-38 | LOW | The meta description still says "Project register", which is A's name. Search previews and shared links would mislabel B. | "Room roster, a read-only anjir ledger study ...". |
| B7 | `:286` | WCAG 3.1.2 (S5) | LOW | Indonesian quote without `lang`. | As A5. |
| B8 | `:236-237`, `:395-396` | WCAG 4.1.2 (S6) | LOW | `aria-pressed` plus a changing label. | As A6. |
| B9 | `:236`, `:251`, `:262`, `:265` | C-4, R-38 (S7) | LOW | 14 vs 8 hidden. | As A7. |
| B10 | `:54`, `:10`, `:14`, `:363`, `:268` | S4, S8, S9, S10 | advisory | Shared notes. | See the shared table. |

**B contrast (both schemes):** every text pair passes. Lowest: muted label on the hovered project card, 5.04 (light),
6.09 (dark). Seat signal on the selected ground 5.98 / 7.65; focus ring 5.98 to 11.10. The fails are non-text only
(B5); B's hover failure (B1, B2) is a zero difference, not a low one.

**B gate result: FAIL.**

- **Hard Gate:** FAIL on R-39 (B1, B2, direction-specific: six controls) and R-35 (B3, shared).
- **Purpose-Gate:** PASS. The 14 px rounded room surfaces have a written grouping reason
  (`r3-1-sol-directions.md:112`).
- **Liveliness:** PASS. Dials 2/2/1 are held, and the seat-to-session roster is a real motif.
- **Craftsmanship & Quality Locks:** FAIL on C-2/C-4 (B4, B9) and C-1 (B6), all LOW.
- **Supplements:** Human checklist fails non-text contrast (B5).

---

## Direction C: Handoff watch

| # | File:line | Rule | Severity | Finding | Fix |
| --- | --- | --- | --- | --- | --- |
| C1 | `r3-1-sol-direction-c.html:198-199`, `:357`; `r3-1-sol-directions.md:159` | R-01, R-31 | MEDIUM | The apricot treatment is bound to the *first rail section*, not to the waiting state. In the Needs you empty state, "Nothing needs your verdict." sits on the apricot alarm surface; loading and error look the same. The written reason, "Apricot belongs only to waiting/disconnected states", does not hold, so in those states the colour is a default without purpose. | Bind the surface to content: e.g. `section[data-region="needs"]:has(.queue:not([hidden]))`, or toggle a `data-waiting` attribute from `render()`. |
| C2 | `:96`, `:209-210` | R-05 / antislop-ui "built around the decision", layoutmobile reflow order | LOW | Below 72rem the layout is one column in source order, so C's focal point (Needs you) lands after the toolbar and all five rooms of the Floor, on phones and on tablets alike. A and B lead with the seat, which sits in the Floor, so their order is fine. C's lead is the handoff, so its order is not. | Below 72rem, order the rail's first section ahead of the Floor (`order: -1` on `.rail` within `.layout`, or a grid area), keeping DOM order for desktop. Check tab order still follows the visual order (R-32) if CSS reorders. |
| C3 | `r3-1-sol-directions.md:194-198`, `:214` | R-35 (S1) | HIGH | Evidence absent; the Retry result is overstated. | As A2. |
| C4 | `:384`, `:386-387`, `:402-407` | C-2, C-4 (S2) | LOW | Toggles stay disabled after all panels are retried. | As A3. |
| C5 | `:194`, `:74` | Non-Text Contrast (S3) | MEDIUM | Project cards: `--card` on page 1.08 / 1.07; hover 1.24 / 1.10. Floor summaries hover 1.15 / 1.18. | As B5. |
| C6 | `:6` | C-1, R-38 | LOW | The meta description says "Project register" (A's name). | "Handoff watch, ...". |
| C7 | `:287` | WCAG 3.1.2 (S5) | LOW | Indonesian quote without `lang`. | As A5. |
| C8 | `:237-238`, `:396-397` | WCAG 4.1.2 (S6) | LOW | `aria-pressed` plus a changing label. | As A6. |
| C9 | `:237`, `:252`, `:263`, `:266` | C-4, R-38 (S7) | LOW | 14 vs 8 hidden. | As A7. |
| C10 | `:54`, `:10`, `:14`, `:364`, `:269` | S4, S8, S9, S10 | advisory | Shared notes. | See the shared table. |

C is the only direction whose verdict disclosure passes R-39 hover: `.queue summary:hover` adds an underline (`:202`),
and its focus ring switches to `--warning` (8.78 / 9.36 on the apricot surface, `:203`).

**C contrast (both schemes):** every text pair passes. Lowest: muted on the seated desk's accent, 5.52 (light).
Apricot text: waiting ink on the waiting ground 8.78 / 9.36; the "Stale" badge on the page 10.06 / 11.06. The fails
are non-text only (C5).

**C gate result: FAIL.**

- **Hard Gate:** FAIL on R-35 only (C3, shared). No direction-specific Hard Gate failure.
- **Purpose-Gate:** FAIL on R-01 (C1, MEDIUM).
- **Liveliness:** PASS. Dials 2/2/1 are held, and the unresolved handoff is a clear focal point and accent at desktop.
- **Craftsmanship & Quality Locks:** FAIL on C-2/C-4 (C4, C9), C-1 (C6) and R-05 (C2), all LOW.
- **Supplements:** Human checklist fails non-text contrast (C5). The UI checklist item "built around the decision"
  fails below 72rem (C2).

---

## Comparison

All three fail the gate. The designer's "Anti Slop Delivery Gate: PASS" for each (`r3-1-sol-directions.md:68`,
`:118`, `:165`) does not hold. The shared failures fall the same way on every direction, so they cannot decide the pick:

- the missing evidence, plus the overstated Retry result (R-35);
- the toggle lock after Retry;
- the 14-vs-8 count;
- the under-3:1 hover and boundary fills;
- the unmarked Indonesian quote.

| | A, Project register | B, Room roster | C, Handoff watch |
| --- | --- | --- | --- |
| Direction-specific Hard Gate fails | 1 control without hover (verdict) | 6 controls without hover (5 rooms + verdict) | none |
| Purpose-Gate | PASS | PASS | FAIL: apricot shows in empty/loading/error |
| Other direction-specific | weak identity (swap test) | copied meta description | copied meta description; focal handoff falls below the Floor under 72rem |
| Lowest text pair | 5.07 | 5.04 | 5.52 |
| Weakest control boundary | 1.10 (seated desk tint) | 1.13 (card fill) | 1.07 (card fill, dark) |

On the gate as it stands, **C is the cleanest**: it is the only direction with no Hard Gate defect of its own. Its
two real problems (C1, C2) are about *when* and *where* the handoff shows, not whether it works. **B carries the
most Hard Gate items**, but they are one defect: the hover fill equals the room fill. A one-line CSS change fixes all
six. **A** has the fewest fixes but the weakest identity; that is a design gap, not a code fix.

**Does the audit change the pick?** No. The designer picks B because it answers the reported problem: the page read
like a database dump and did not show who works where (`r3-1-sol-directions.md:314`). Nothing found here weakens that
argument. B's Hard Gate failure is a cascade collision fixed with one line, and B's colour, contrast and structure
otherwise hold. The findings do two things. They remove "B passed the gate" as a reason: no direction passed. And
they make C the safer choice *if* the owner weighs mockup cleanliness over the room/desk reading, provided C1 and C2
are fixed, because C's handoff-first idea only works if the apricot means "something is waiting" and appears first
on a phone. A stays third: its defects are few, but under the swap test it is the closest to a generic ledger.

---

## Appendix: contrast measurements

Tokens resolved per scheme from each file's token blocks, converted from `oklch()` to sRGB hex, and checked with
`skills/antislop-human/contrast-check.py`. Text bar 4.5:1; "NT" rows are non-text, bar 3:1. Rows marked † are below
their bar.

### Resolved tokens

| Token | A light / dark | B light / dark | C light / dark |
| --- | --- | --- | --- |
| background | #F3F7FA / #0C1F39 | #FAF7EF / #0D1311 | #F3EFEA / #0E1017 |
| foreground | #17273C / #EBF3F9 | #13231D / #ECF4EF | #1E212A / #F4F1ED |
| card | #F3F7FA / #0C1F39 | #FAF7EF / #0D1311 | #FAF8F5 / #151820 |
| primary (= ring) | #194276 / #CADEED | #005734 / #9DD3B5 | #3E4999 / #A0B0F4 |
| primary-foreground | #F5F9FC / #112743 | #F5FAF7 / #0D211B | #FBF8F4 / #0F1223 |
| secondary | #E0E9F1 / #162C49 | #DAEEE2 / #19251E | #E5E0DA / #1E212A |
| muted-foreground | #4C5C71 / #A2BBD0 | #495A52 / #A4B6AD | #51555E / #A8AEB8 |
| accent | #D1E0EE / #203959 | #BCDECA / #20362A | #D8DDEF / #272C44 |
| border | #AEBDCA / #486079 | #A7B9AF / #4F5F56 | #B8B3AE / #51555E |
| input | #5A6A80 / #8DA1B3 | #576860 / #8EA197 | #5F636D / #9398A3 |
| warning | = foreground | = foreground | #523212 / #F4BA87 |
| warning-surface | = secondary | = secondary | #F3DDCA / #2A1F15 |

### Ratios

| Pair | A light | A dark | B light | B dark | C light | C dark |
| --- | --- | --- | --- | --- | --- | --- |
| foreground on background | 14.01 | 14.73 | 15.25 | 16.77 | 14.05 | 16.88 |
| foreground on secondary | 12.28 | 12.56 | 13.46 | 14.16 | 12.25 | 14.28 |
| foreground on accent | 11.21 | 10.45 | 11.23 | 11.56 | 11.87 | 12.19 |
| muted on background | 6.34 | 8.31 | 6.84 | 8.83 | 6.53 | 8.52 |
| muted on card | 6.34 | 8.31 | 6.84 | 8.83 | 7.05 | 7.95 |
| muted on secondary | 5.56 | 7.08 | 6.04 | 7.45 | 5.69 | 7.21 |
| muted on accent (seated desk; B card hover) | 5.07 | 5.89 | 5.04 | 6.09 | 5.52 | 6.15 |
| muted on warning-surface (Needs you states) | 5.56 | 7.08 | 6.04 | 7.45 | 5.69 | 7.21 |
| primary on background (Live, Seen, Proven) | 9.36 | 11.95 | 8.13 | 11.10 | 7.01 | 9.06 |
| primary on secondary | 8.21 | 10.19 | 7.17 | 9.37 | 6.11 | 7.66 |
| primary on accent (seat label) | 7.50 | 8.48 | 5.98 | 7.65 | 5.92 | 6.54 |
| primary-foreground on primary (pressed, skip) | 9.53 | 10.88 | 8.25 | 9.93 | 7.58 | 8.85 |
| warning on warning-surface (queue, banner) | 12.28 | 12.56 | 13.46 | 14.16 | 8.78 | 9.36 |
| warning on background ("Stale") | 14.01 | 14.73 | 15.25 | 16.77 | 10.06 | 11.06 |
| NT input edge on card / page | 5.12 | 6.20 | 5.52 | 6.88 | 5.67 / 5.25 | 6.14 / 6.57 |
| NT ring on background | 9.36 | 11.95 | 8.13 | 11.10 | 7.01 | 9.06 |
| NT ring on secondary | 8.21 | 10.19 | 7.17 | 9.37 | 6.11 | 7.66 |
| NT ring on accent | 7.50 | 8.48 | 5.98 | 7.65 | 5.92 | 6.54 |
| NT queue ring on warning-surface | n/a | n/a | n/a | n/a | 8.78 | 9.36 |
| NT primary (pressed) vs card (unpressed) | 9.36 | 11.95 | 8.13 | 11.10 | 7.57 | 8.46 |
| NT border on background † | 1.78 | 2.54 | 1.92 | 2.78 | 1.82 | 2.54 |
| NT secondary vs background (hover, B cards/rooms) † | 1.14 | 1.17 | 1.13 | 1.18 | 1.15 | 1.18 |
| NT accent vs secondary (A seated desk, B card hover) † | 1.10 | 1.20 | 1.20 | 1.22 | 1.03 | 1.17 |
| NT accent vs background (C seated desk) † | 1.25 | 1.41 | 1.36 | 1.45 | 1.18 | 1.38 |
| NT card vs background (C cards) † | 1.00 | 1.00 | 1.00 | 1.00 | 1.08 | 1.07 |
| NT card vs secondary (C card hover) † | 1.14 | 1.17 | 1.13 | 1.18 | 1.24 | 1.10 |
