# R3.1 office page: Anti Slop audit of the three directions

Audit of `r3-1-direction-a.html`, `r3-1-direction-b.html` and `r3-1-direction-c.html` (branch `claude/r31-design-hm`)
against Anti Slop v3.2.25 (`miqdadbadjuber/anti-slop`, commit `941b153`, `skills/antislop/VERSION` = 3.2.25). Skills
applied as written: `antislop` (core, Delivery Gate), `antislop-ui`, `antislop-human` (with `contrast-check.py`),
`antislop-layoutmobile`, `antislop-copywriting`. The direction files were not edited.

## How the audit was run

- **Mode.** No `~/.config/antislop/settings.json` exists and nobody picked `during` or `after` in the conversation. The
  core says to ask, but this audit ran as a delegated agent with no way to ask the user. It follows the Mode 2 (After)
  format: numbered findings citing R-XX, priority by tier, nothing fixed. The file path named in the request replaces the
  default `anti-slop/audit-001-YYYY-MM-DD.md`.
- **Severity.** It follows the core's mapping: Hard Gate rule = HIGH, Purpose-Gate rule = MEDIUM, Quality Lock or
  Craftsmanship item = LOW. Findings from the companion skill checklists take the tier of the R-XX they cite. A finding
  marked *advisory* is a note and does not fail a gate.
- **Run (R-35).** Each page was loaded from disk in Playwright Chromium, with the Tailwind CDN reachable, under
  `prefers-color-scheme` light and dark at 360, 600, 900 and 1280 px. Each check ran with `overflow-x: clip` removed
  from `html, body`, so any real leak would show.
- **Click-through, all three pages.** Every control was clicked:
  - **Scheme key:** switches `data-theme` and its label (Dark to Light).
  - **Dead over 7 d:** sets `aria-pressed`, changes the label to "14 shown", reveals 2 desks.
  - **Messages over 7 d:** the same, reveals 2 items.
  - **Preview a state:** Loading shows 6 skeleton regions; Panel error shows 2 error regions; Disconnected shows the
    banner; Live restores.
  - **Strip anchors:** all 6 `href="#..."` targets exist, and `#p-more` opens on click.
  - **Message line:** expands on click.
  - **Retry (2 per page):** does nothing; the state stays `error`.
  - **Keyboard:** Tab reaches every control in visual order, each with a 2px solid outline.
  - **Cursor:** `cursor: pointer` on `summary`, `a[href]` and `button`.
  - **Console:** no errors, only the Tailwind CDN "should not be used in production" warning.
- **Contrast.** Every `oklch()` token was converted to sRGB hex (OKLab to linear sRGB, clipped, gamma-encoded). Each
  pair then went through the skill's `contrast-check.py`, in both schemes. Full tables are in the appendix.

## Findings shared by all three directions

The three files share one skeleton: the same data, controls, script, state machine and stack. These findings recur in
each direction with the same fix. Each direction section lists them again by its own line numbers.

| # | Rule | Severity | Finding |
| --- | --- | --- | --- |
| S1 | R-26 | HIGH | Both Retry buttons have no handler: clicking leaves the panel in its error state. |
| S2 | R-27 | HIGH | Some data views lack required states. Needs you has no empty state ("nothing waits on you") and no error state. Unanswered has no empty state and no error state. The floor and the strip have no error state. Recent runs has no empty state. The full page-level failure is covered only by the Disconnected banner. |
| S3 | R-27, antislop-human Missing UI States | HIGH | The loading skeletons carry no text and no `aria-busy`, so a screen reader announces nothing while data loads. |
| S4 | R-03, layoutmobile Under-Sized Targets | HIGH | The one-line message bodies (`.msg > summary`) are 21 px tall at every width, under the 44 px minimum. They are the only controls under 44 px; every key, button and card meets it through padding or a `::after` hit box. |
| S5 | R-40 | HIGH | `<script src="https://cdn.tailwindcss.com/3.4.17">` is a render-blocking third-party script in `<head>`. The build replaces it (directions.md: Tailwind v4, self-hosted fonts), so this applies to the mockups only. |
| S6 | R-39 | HIGH | Strip cards, room summaries and message summaries have a hover style but no distinct `:active` style. Keys and buttons have one. |
| S7 | Block 3 (dials), R-37 | HIGH | No ENERGY / RHYTHM / MOTION dials and no Design Read line. Hallmark states its axes and posture, but the Anti Slop Block 3 items "dials set and explicit" and "Design Read declared" are unanswered. Direction exists (Hallmark plus choices 3 to 8a), so this is a missing declaration, not a missing direction. |
| S8 | antislop-human Non-Text Contrast (WCAG 1.4.11) | MEDIUM | Key and button borders are under 3:1 against the page: A 1.28 / 1.56, B 1.80 / 2.09, C 2.38 / 2.10 (light / dark). Every control has a text label, so WCAG 1.4.11 itself is met. The skill checklist asks for 3:1 on every component boundary. |
| S9 | C-2, C-4 | LOW | The example counts do not agree with what the filters reveal. "14 hidden" reveals 2 desks. The anjir room's "5 dead hidden" reveals 2. The agent-orchestrator note "2 dead sessions are hidden" is static and stays when the filter is on. |
| S10 | advisory, R-19 / R-39 | none | The skeleton pulse loops with no pause control. It stops under `prefers-reduced-motion`, and it is a loading indicator, so WCAG 2.2.2 lists it as an exception. |
| S11 | advisory, layoutmobile Overflow Hidden Clipping | none | `html, body { overflow-x: clip }` would hide a future leak. With it removed there is no horizontal overflow at 360, 600, 900 or 1280 in either scheme, so it hides nothing today. |
| S12 | advisory, R-04 | none | The icons are Lucide paths: `wifi-off` in the banner, `chevron-right` in A and C, `plus` in B. Each is relevant to what it marks, and none is a generic AI glyph. No reason is written for the library. |

Shared passes, all three:

- **No slop markers:** no em dashes (R-02), no buzzwords (R-16), no generic CTAs (R-15), no glow (R-13), no glass
  (R-10), no eyebrow pill (R-09), no decorative dots.
- **Navigation:** every anchor has a real destination (R-24).
- **Example data:** footer-labelled as "Example data shaped after the live page of 2026-11-04", which passes R-17 and
  R-38.
- **Scheme:** follows the system, with a working switch (R-21, R-34).
- **Mobile:** no horizontal overflow from 360 px (R-03).
- **Text contrast:** every measured text pair is at or above 4.5:1 in both schemes (R-25).
- **Semantics (R-39):** `lang`, a unique `<title>`, one `h1`, no skipped levels, `header`/`nav`/`main`/`aside`/`footer`
  landmarks, no zoom block, and `prefers-reduced-motion` handled.

---

## Direction A: Furrow, floor plan

| # | File:line | Rule | Severity | Finding | Fix |
| --- | --- | --- | --- | --- | --- |
| A1 | `r3-1-direction-a.html:345`, `:412` | R-26 (S1) | HIGH | Retry buttons in the runs and competence error states do nothing. | Wire Retry to re-request (in the mockup: set `data-state="full"`), or show a visible "Retry not wired in mockup" label. |
| A2 | `:362-378`, `:380-404`, `:246-334`, `:194-233`, `:338-356` | R-27 (S2) | HIGH | Missing states: Needs you (empty, error), Unanswered (empty, error), floor and strip (error), runs (empty). | Add one line each, naming cause and next action, e.g. "Nothing waits on you. Verdict requests appear here." and "Floor did not load: GET /v1/sessions answered 503. Retry". Add them to the state preview. |
| A3 | `:195`, `:244`, `:344`, `:367`, `:385`, `:411` | R-27 (S3) | HIGH | Skeletons have no text or `aria-busy`. | Put `aria-busy="true"` on the region and a visually hidden "Loading sessions" (per region) inside it. |
| A4 | `:390`, `:395`, `:400` (CSS `:118`) | R-03 (S4) | HIGH | Message summaries are 21 px tall. | Pad `.msg > summary` to `min-height: 44px` with `display: flex; align-items: center`, or extend the hit box with `::after`. |
| A5 | `:153` | R-40 (S5) | HIGH | Tailwind CDN script blocks render in `<head>`. | Mockup only; the build compiles Tailwind. No action unless the mockup itself ships. |
| A6 | `:97`, `:121`, strip links `:197-225` | R-39 (S6) | HIGH | No `:active` state on room summaries, message summaries or strip cards. | Add `:active` (e.g. `background: var(--color-paper-3)`) to `.room > summary`, `.msg > summary` and the strip card link. |
| A7 | `:12-19`, `r3-1-directions.md:57-89` | Block 3 (S7) | HIGH | No dials or Design Read. | Add one line, e.g. "Reading this as: ops app screen for one operator, notebook-plan language, dial ENERGY 2 / RHYTHM 2 / MOTION 1." |
| A8 | `:82`, footer `:437-440` | antislop-human Color-Only Feedback; Non-Text Contrast | MEDIUM | The footer preview keys show "pressed" only by the tangerine fill: 2.84:1 against the unpressed face (`#FC6B33` on `#FFFDFA`) in light, under 3:1. Dark is 6.32:1. The filter keys also change their text ("hidden" to "shown"), so they are not color-only. | Add a non-color cue to `[aria-pressed="true"]`, such as a check glyph, an inset border in ink, or bold text. |
| A9 | `:77`, `:102` | Non-Text Contrast (S8) | MEDIUM | Key border `--color-rule` against the page: 1.28:1 light, 1.56:1 dark. | Use `--color-muted` or a darker rule for key and desk borders, or accept it under WCAG 1.4.11 with the reason written down. |
| A10 | `:182`, `:253`, `:297` | C-2, C-4 (S9) | LOW | The counts do not agree, and the static note does not update. | Drive every hidden count from one data source; hide the agent-orchestrator note with `data-hide-note="dead"`. |
| A11 | `:332` | C-2 | LOW | "Open a project card to see its desks." There are no cards for brain-poc, ship, lobby-tools, quota-probe or pi-notes, so the instruction leads nowhere. | List the five as links to their own rooms, or drop the sentence. |
| A12 | `:92`, `:111` | R-07 | advisory | The graph-paper grid behind rooms and cells is a background grid. Its purpose is written (the "surveyor's plan on notebook paper", `r3-1-directions.md:61`, signature `:13`), so it passes the Purpose-Gate. Text over grid lines stays above AA: muted on a grid line is 5.96 (light) and 7.07 (dark). | Keep. If the plan reads as busy at room density in the build, drop the grid inside desks first. |

**A contrast (both schemes):** every text pair passes. The lowest are muted on a grid line, 5.96 (light), and red
error text on the error wash, 5.34 (light). Focus ring on the page and on cards: 4.67 / 5.18 (light), 8.00 / 7.24
(dark), all over 3:1. The fails are non-text only: the borders (A9) and the pressed fill in light (A8).

**A gate result: FAIL.** Hard Gate fails on R-26 (A1), R-27 (A2, A3), R-03 (A4), R-40 (A5, mockup only) and R-39 (A6).
Block 3 fails on the undeclared dials (A7). Purpose-Gate: PASS (grid, shadow and tracking reasons are written).
Block 4: C-2 and C-4 fail on A10 and A11 (LOW).

---

## Direction B: Cobalt, the index

| # | File:line | Rule | Severity | Finding | Fix |
| --- | --- | --- | --- | --- | --- |
| B1 | `r3-1-direction-b.html:374`, `:399` | R-26 (S1) | HIGH | Retry buttons do nothing. | As A1. |
| B2 | `:327-340`, `:342-366`, `:255-322`, `:210-244`, `:393-410` | R-27 (S2) | HIGH | Missing states: Needs you (empty, error), Unanswered (empty, error), index and strip (error), runs (empty). | As A2. In this direction the Needs you empty state goes inside the graphite panel. |
| B3 | `:211`, `:253`, `:332`, `:347`, `:373`, `:398` | R-27 (S3) | HIGH | Skeletons have no text or `aria-busy`. | As A3. |
| B4 | `:352`, `:357`, `:362` (CSS `:132`) | R-03 (S4) | HIGH | Message summaries are 21 px tall. | As A4. |
| B5 | `:168` | R-40 (S5) | HIGH | Tailwind CDN script in `<head>`. | Mockup only. |
| B6 | `:111`, `:135`, strip links `:213-237` | R-39 (S6) | HIGH | No `:active` on index lines, message summaries or strip cards. (Keys have one: `:98`.) | As A6. |
| B7 | `:12-17`, `r3-1-directions.md:92-123` | Block 3 (S7) | HIGH | No dials or Design Read. | E.g. "dial ENERGY 1 / RHYTHM 2 / MOTION 1" (the posture is "restrained"). |
| B8 | `:95`, `:86` | Non-Text Contrast (S8) | MEDIUM | Key border `--color-rule-2`: 1.80:1 light, 2.09:1 dark. The cut-card border is 1.30 / 1.41. The meter's off cells are 1.10:1 against their own border; the on cell against the off cell is 4.62 / 7.79, which passes. | Darken `--color-rule-2` to at least 3:1 against the paper, or write the WCAG 1.4.11 reason down. |
| B9 | `:261`, `:296`, `:310`, `:197` | C-2, C-4 (S9) | LOW | Two things break here. The counts disagree as in A. The abapreach line also says "1 dead hidden" (`:296`), but there is no hidden desk in that room and the text is not tied to the filter, so it never changes. | Tie each note to `data-hide-note` and to a real hidden desk, or remove it. |
| B10 | `:320` | C-2 | LOW | The "5 more projects" line says "each with its own line once opened". Opening it shows a sentence, not five lines. | Render the five lines, or say "brain-poc, ship, lobby-tools, quota-probe and pi-notes." |
| B11 | `:210-244` vs `:255-322` | C-3 | LOW (question, not a fix) | In an index-first layout, the strip repeats the index: the same projects, the same live counts. The floor's index already is the summary. The strip is binding choice 3 (r3-1), so this is raised as a question under R-37, not changed: keep the strip in B, or let B's index stand in for it? | Ask the owner. |
| B12 | `:88-91`, `:125` | C-4 | advisory | The cut corners need `corner-shape` (recent Chromium only); elsewhere they fall back to the plain radius. directions.md already records this as unresolved. | Accept the fallback as the design in non-Chromium browsers, or drop the bevel. |

**B contrast (both schemes):** every text pair passes. The lowest is the cobalt seat label on the seated desk's wash,
4.92:1 (light). Amber "stale" text is 5.45 (light) and 10.47 (dark); graphite labels are 7.15 / 8.02. Focus ring:
5.48:1 on the page (light). On the graphite panel it is 3.13:1 in light, which passes with little margin, and 9.20:1 in
dark. B's pressed keys change position and shadow as well as colour (`:98-99`), so B has no color-only state finding.

**B gate result: FAIL.** Hard Gate fails on R-26 (B1), R-27 (B2, B3), R-03 (B4), R-40 (B5, mockup only) and R-39 (B6).
Block 3 fails on the undeclared dials (B7). Purpose-Gate: PASS. Block 4: C-2 and C-4 fail on B9 and B10 (LOW); C-3 is an
open question (B11).

---

## Direction C: Console, bento

| # | File:line | Rule | Severity | Finding | Fix |
| --- | --- | --- | --- | --- | --- |
| C1 | `r3-1-direction-c.html:316`, `:379` | R-26 (S1) | HIGH | Retry buttons do nothing. | As A1. |
| C2 | `:332-345`, `:347-371`, `:240-307`, `:204-237`, `:310-327` | R-27 (S2) | HIGH | Missing states: Needs you (empty, error), Unanswered (empty, error), floor and strip (error), runs (empty). The empty Needs you state matters most here, because the 39-day reading is the signature: the page needs a designed "0 waiting" reading. | As A2, plus an empty reading (e.g. "Nothing waits on you" in place of the figure). |
| C3 | `:205`, `:245`, `:315`, `:337`, `:352`, `:378` | R-27 (S3) | HIGH | Skeletons have no text or `aria-busy`. | As A3. |
| C4 | `:357`, `:362`, `:367` (CSS `:125`) | R-03 (S4) | HIGH | Message summaries are 21 px tall. | As A4. |
| C5 | `:160` | R-40 (S5) | HIGH | Tailwind CDN script in `<head>`. | Mockup only. |
| C6 | `:111`, `:128`, strip links `:207-231` | R-39 (S6) | HIGH | No `:active` on room summaries, message summaries or strip cells. (`.btn:active` exists at `:88`.) | As A6. |
| C7 | `:12-18`, `r3-1-directions.md:127-162` | Block 3 (S7) | HIGH | No dials or Design Read. | E.g. "dial ENERGY 2 / RHYTHM 2 / MOTION 1". |
| C8 | `:77`, `:78`, `:207` | antislop-human Weak or Invisible Focus Indicator (R-32) | MEDIUM | The focus outline on a strip cell sits 2px outside the cell, but the cells abut with 1px seams. The neighbouring cells and `.surface { overflow: hidden }` paint over it. On the first cell (anjir) only the top edge of the ring shows; on the middle cells the bottom edge is lost. Checked by screenshot after Tab, light scheme, 1280 px. Every control still shows some ring, so R-32 is weakened, not failed. | Use `outline-offset: -3px` on strip links (as the room summaries already do, `:112`), or an inset `box-shadow` ring. |
| C9 | `:90`, footer `:405-408` | Color-Only Feedback; Non-Text Contrast | MEDIUM | The footer preview buttons show "pressed" only by the amber fill: 1.82:1 against the unpressed face in light (`#F0B135` on `#FCFAF7`) and 1.72:1 against the page. Dark is 10.0:1. The filter buttons also change their text, so they are not color-only. | Add a non-color cue to `[aria-pressed="true"]` (a check glyph, a 2px ink border, bold). |
| C10 | `:85`, `:77`, `:93` | Non-Text Contrast (S8) | MEDIUM | Button border `--color-rule-2`: 2.38:1 light, 2.10:1 dark. The seams and the chip border are 1.42 / 1.35 (structural, not controls). | As B8. |
| C11 | `:104-106`, `:298` | R-05 (Bento Grid) | LOW | The bento's written reason is "room cells sized by how many desks they hold" (`r3-1-directions.md:131-132`). `#p-more` is `room--big` (full width) with no desks: it is wide to avoid an empty cell, not because of its desk count. The rest of the bento follows the reason, and the content does vary in size. | Write the second reason down (the roll-up spans the row so the bento never leaves a hole), or put `#p-more` in a normal cell and let the grid end ragged. |
| C12 | `:253`, `:296`, `:190` | C-2, C-4 (S9) | LOW | The counts disagree as in A; the static note at `:296` does not update. | As A10. |
| C13 | `:74`, used at `:188`, `:211`, `:258-287`, `:320-324`, `:341`, `:356-366` | core Part 3 (one deliberate accent), R-29 | advisory | Cool blue appears on about 30 tokens: every id, age and run id. Amber is the single accent and is used sparingly. Cool's job (what the ledger measured) is written down, so this passes. Ages in blue next to ids in blue do flatten the "measured" signal. | Consider keeping cool for ids only and setting ages in `--color-muted`. |
| C14 | `:101`, `:340` | R-06 | advisory | Large monospace at display size is a Purpose-Gate technique. The reason is written: Plex Mono is "what the ledger wrote", the figure is a measured value (`:16`, `r3-1-directions.md:133`). Pass. | Keep. |
| C15 | `:373` | code hygiene | advisory | `class="fill"` has no rule. | Remove, or define it. |

**C contrast (both schemes):** every text pair passes. The 39-day amber reading is 4.98:1 in light (large text needs
3:1, and it also clears 4.5) and 10.0:1 in dark. The lowest text pair is cool blue on the seated desk's cool wash,
4.93:1 (light). Focus ring: 5.92 on panels and 5.56 on the page (light), 10.0 / 10.79 (dark). The fails are non-text
only: borders (C10), the pressed fill in light (C9), and the clipped ring (C8), which is a geometry problem, not a
colour one.

**C gate result: FAIL.** Hard Gate fails on R-26 (C1), R-27 (C2, C3), R-03 (C4), R-40 (C5, mockup only) and R-39 (C6).
Block 3 fails on the undeclared dials (C7). Purpose-Gate: PASS (bento, mono figure and cool colour have written
reasons; C11 is a LOW consistency gap). Block 4: R-05 (C11), C-2 and C-4 (C12) fail (LOW).

---

## Comparison

The gate does not separate the three. Every Hard Gate fail is in the shared skeleton:

- the dead Retry buttons;
- the missing empty and error states, and silent skeletons;
- the 21 px message lines;
- the CDN script;
- the missing `:active` styles;
- the undeclared dials.

Each one is fixed once, in the build, the same way for any direction. None of them is a reason to prefer one direction.

What differs is small and local:

| | A, floor plan | B, index | C, console |
| --- | --- | --- | --- |
| Direction-specific findings | Colour-only pressed key in light (2.84:1); dead "open a project card" copy; graph-paper grid (purpose written) | Copy that promises lines that do not render; a note never tied to the filter; strip repeats the index (owner question); `corner-shape` only in Chromium | Focus ring clipped on strip cells; colour-only pressed key in light (1.82:1); bento roll-up breaks the stated sizing rule; cool blue spread wide |
| Weakest non-text pair | Key border 1.28:1 | Meter off-cell border 1.10:1 | Seams 1.35:1 (structural) |
| Lowest text pair | 5.34:1 | 4.92:1 | 4.93:1 |
| antislop-ui "built around the decision" (app screens) | Partly: Needs you is pinned beside the plan and moves first on phones | Partly: Needs you heads the rail; the index leads | Most: the wait on the verdict is the focal point |

Under the filter, **B carries the fewest direction-specific issues**: no colour-only state, no focus defect, nothing
beyond copy fixes and one owner question. **C fits best** with antislop-ui's app-screen test (layout built around the
decision the user makes). It also has the only real keyboard defect (C8) and the weakest pressed-state contrast (C9).
Both are one-line CSS fixes. **A** sits between them. It has no defect the others lack except the dead copy line and a
colour-only pressed state that is less severe than C's.

**Does the audit change the pick?** No. None of the directions has a finding that cannot be fixed with a few lines of
CSS, copy or wiring, and the shared fails are the same work in every direction. The choice stays the one
`r3-1-directions.md` frames: what the eye should land on first (A the plan, B the index, C the 39 days). If the owner
weighs keyboard and contrast cleanliness of the mockup as it stands, B is ahead. If the owner weighs Anti Slop's
"built around the decision" test, C is ahead, provided C8 and C9 are fixed.

---

## Appendix: contrast measurements

Tokens were converted from `oklch()` to sRGB hex and checked with `skills/antislop-human/contrast-check.py`. "NT" marks
a non-text pair (3:1 bar).

### A

| Pair | Light | Dark |
| --- | --- | --- |
| ink on paper | 16.70 | 15.51 |
| muted on paper | 6.92 | 7.72 |
| muted on grid line | 5.96 | 7.07 |
| muted on paper-2 (cards, desks) | 7.67 | 7.00 |
| muted on paper-3 (hover) | 6.14 | 8.17 |
| ink-2 on paper-3 (chip) | 11.52 | 12.81 |
| green on green-soft (ok chip) | 5.64 | 6.98 |
| accent-ink on accent (warn chip, seat, pressed key) | 6.53 | 7.10 |
| error on error-soft (bad chip, banner) | 5.34 | 5.88 |
| error on sheet / paper | 6.51 / 5.89 | 7.06 / 7.53 |
| paper on ink (Needs you head) | 16.70 | 15.51 |
| muted on sheet (table head) | 7.66 | 7.24 |
| NT focus on paper / paper-2 | 4.67 / 5.18 | 8.00 / 7.24 |
| NT rule (key border) on paper / paper-2 | 1.28 / 1.41 | 1.56 / 1.42 |
| NT green meter on track | 5.54 | 9.55 |
| NT pressed fill vs unpressed face | 2.84 | 6.32 |

### B

| Pair | Light | Dark |
| --- | --- | --- |
| ink on paper | 17.12 | 15.51 |
| muted on paper / paper-2 / paper-3 | 6.31 / 5.88 / 5.32 | 7.76 / 7.10 / 8.17 |
| ink on key face | 17.47 | 13.07 |
| accent on paper-2 (pressed key label) | 5.10 | 6.78 |
| ok / bad / warn on paper | 5.89 / 5.85 / 5.45 | 9.74 / 7.52 / 10.47 |
| accent on paper (pending) | 5.48 | 7.41 |
| accent on accent-wash (seat label) | 4.92 | 6.08 |
| muted on accent-wash | 5.67 | 6.37 |
| graphite-ink / graphite-muted / accent-2 on graphite | 14.44 / 7.15 / 8.87 | 16.18 / 8.02 / 10.60 |
| NT focus on paper / graphite | 5.48 / 3.13 | 8.52 / 9.20 |
| NT rule-2 (key border) on paper | 1.80 | 2.09 |
| NT rule (card border) on paper | 1.30 | 1.41 |
| NT meter on-cell vs off-cell | 4.62 | 7.79 |

### C

| Pair | Light | Dark |
| --- | --- | --- |
| ink on paper-2 | 17.74 | 15.32 |
| muted on paper-2 / paper / paper-3 | 7.16 / 6.73 / 6.16 | 6.88 / 7.42 / 7.80 |
| cool on paper-2 / paper-3 / cool-soft | 5.78 / 4.98 / 4.93 | 8.64 / 9.80 / 6.83 |
| muted on cool-soft / accent-soft / bad-soft | 6.11 / 6.06 / 5.98 | 5.44 / 5.53 / 6.37 |
| ink on accent-soft (amber chip) / bad-soft (banner) | 15.01 / 14.82 | 12.33 / 14.19 |
| ok on ok-soft / bad on bad-soft | 5.53 / 5.24 | 7.88 / 5.70 |
| accent on paper-2 (39 days, large) | 4.98 | 10.00 |
| accent-ink on accent-fill (pressed) | 9.93 | 10.68 |
| bad on paper-2 (panel error) | 6.27 | 6.15 |
| NT focus on paper-2 / paper | 5.92 / 5.56 | 10.00 / 10.79 |
| NT rule-2 (button border) on paper-2 | 2.38 | 2.10 |
| NT cool meter on track | 4.98 | 9.80 |
| NT pressed fill vs unpressed face / page | 1.82 / 1.72 | 10.00 / 10.79 |
