# R3.1 final mockup: Anti Slop audit

Audit of `docs/design/r3-1-final.html` against Anti Slop v3.2.25 (`skills/antislop/VERSION` = 3.2.25, the copy under
`~/.claude/plugins/marketplaces/anti-slop/skills`, identical to the plugin cache copy). Skills read and applied as
written: `antislop` (core, Delivery Gate), `antislop-ui`, `antislop-human` (with `contrast-check.py`),
`antislop-layoutmobile`, `antislop-copywriting`. Also checked: `DESIGN.md` against the page, and every claim in
`docs/design/r3-1-final-notes.md`. Nothing under audit was edited.

## Verdict

**Delivery Gate: FAIL.** The designer's "Gate: PASS" (`r3-1-final-notes.md:234`) does not hold. Block 1 (Hard Gate)
fails on R-39 (findings 1, 4), R-32 (findings 2, 5) and R-03 (finding 3). Block 4 fails on LOW items (findings 6
to 9). Block 2 (Purpose-Gate) and Block 3 (Liveliness) pass.

Every failure is small and local: one cursor rule, one focus target, one wrap rule, two hover rules, and one source
order decision the owner has to make. Text contrast, the state machine, Retry, the filters, the counts, the URL
state, the scheme switch and the mobile layout all hold up under my own run. The previous audits' findings are fixed,
except where the table below says otherwise.

## How the audit was run

- **Mode.** The request selects Anti Slop's audit mode, so this follows Mode 2 (After): numbered findings citing
  R-XX, nothing fixed. Severity follows the core: Hard Gate rule = HIGH, Purpose-Gate = MEDIUM, Quality Lock or
  Craftsmanship = LOW. *Advisory* rows do not fail a gate. The file path named in the request replaces the default
  `anti-slop/audit-001-YYYY-MM-DD.md`.
- **Render and click-through (R-35).** Playwright Chromium, page served from `127.0.0.1:8742`, Tailwind CDN
  reachable. Every control was clicked or driven by keyboard in both schemes and in every study state; full log in
  `r3-1-final-audit-evidence/click-through.md`.
- **Contrast.** Not taken from `contrast.md`. (a) A DOM walk read every visible text node's colour and its nearest
  opaque ground back from the render (canvas readback, so the browser's own OKLCH-to-sRGB result), in 9 states x 2
  schemes, plus hover on 10 control types and the pressed filter. (b) Non-text pairs ran through the skill's
  `contrast-check.py`: `r3-1-final-audit-evidence/nontext-contrast.py`, output in `nontext-contrast.md`.
- **Layout.** Overflow measured with `overflow-x: clip` removed, every `details` open, both filters on, at 320 to
  1920 px in both schemes; 200% text at 360 px; tap targets at 360 px including `::after` hit boxes.
- **Sloplint.** Rerun from the Hallmark directory: `0 FAIL, 0 WARN, 3 DISMISSED`, the same as
  `r3-1-final-evidence/sloplint.txt`. Render tier not run (no `puppeteer-core`; nothing installed).
- **Data.** Every figure and string checked against `docs/design/r3-1-mockup.html`.

Screenshots made for this audit (all in `docs/design/r3-1-final-audit-evidence/`): `1280-light-full.png`,
`1280-dark-full.png`, `360-light-full.png`, `360-dark-full.png`, `360-text200-light.png`,
`retry-projects-before-light.png`, `retry-projects-loading-focus-light.png`, `retry-projects-after-light.png`,
`1280-no-tailwind-light.png`.

## Findings

| # | Severity | Rule | Location | Finding and evidence | Fix |
| --- | --- | --- | --- | --- | --- |
| 1 | HIGH | R-39 (pointer cursor) | `r3-1-final.html:150`, `:193`, markup `:341-343` | The three scheme segments (System, Light, Dark) show the arrow cursor. The base rule covers `label[for]` and `input[type="radio"]`, but these labels wrap their radio and have no `for`, and the radios are 1px and invisible. Computed: `System:default`, `Light:default`, `Dark:default` (`click-through.md`). R-39 names "a label wrapping its checkbox or radio" explicitly. The notes' cursor check (`r3-1-final-notes.md:117`) listed only `a[href]`, `button`, `summary`, `select`, so it missed them. | Add `.seg label` (or `label:has(input)`) to the base cursor rule at `:150`. Update `DESIGN.md:112` to name it too. |
| 2 | HIGH | R-32 (visible focus) | `r3-1-final.html:398`, `:662` | Retry on Projects moves focus to `#h-proj`, which is `.sr-only` (1x1 px, `clip-path: inset(50%)`). The heading matches `:focus-visible`, but the ring cannot be seen, so a keyboard user loses their place during the load and after the restore. Evidence: `retry-projects-loading-focus-light.png` and `retry-projects-after-light.png` show no ring anywhere; `activeElement` stays `h-proj`. The other five regions focus a visible `h2`. | Focus the first strip cell, or make the Projects heading visible, or move focus to the region's `nav` with `tabindex="-1"` and a visible ring. |
| 3 | HIGH | R-03 (text escaping container), antislop-human Text That Cannot Zoom | `r3-1-final.html:182` (`.btn { white-space: nowrap }`), `:159` (`.surface { overflow: hidden }`) | At 200% text and 360 px, the two filter toggles are wider than the surface: they end at x=373 and x=437, against a surface edge at x=329. "Show dead over 7 d" loses its count, and "Show messages over 7 d 31" is cut after "over" (`360-text200-light.png`). The document reports 0 px overflow because the surface clips its children. That is why the notes' "0 px horizontal overflow ... at 200% text at 360 px" (`r3-1-final-notes.md:122`, `:182`) measured clean while content was hidden. | Let `.btn` wrap inside the toolbar (`white-space: normal` with `min-width: 0`, or allow the label to break), then recheck the clipped area rather than `scrollWidth`. |
| 4 | HIGH | R-39 (hover never colour alone) | `r3-1-final.html:321` (`.field select:hover`), `:280` (`.run-filter input:hover`) | The three study selects hover only from `--card` to `--secondary`, which is 1.16:1 light and 1.13:1 dark (`nontext-contrast.md`), with no underline or other cue. The slice input hover only changes its border colour. The notes say "Every hover adds an underline in `--input` besides the fill" (`r3-1-final-notes.md:81`, Sol S3) and "distinct hover/active/disabled with non-colour cues" (`:198`). Both are true for buttons, cells, summaries and segments, but not for these four controls. | Give select and input hover a shape cue, for example a 2px inset bottom edge in `--input` (the same vocabulary `:active` already uses), and state it in `DESIGN.md:107`. |
| 5 | HIGH | R-32 (tab order follows visual order), R-37 (direction asks for it) | `r3-1-final.html:355-356`, `:166`; `DESIGN.md:71-72`; notes "Still open" 1 (`r3-1-final-notes.md:245-247`) | From 72rem the rail sits on the right but comes first in the source. Measured Tab path at 1280 px: filters at y=37, then **Needs you link (x=840, y=378) and the two message rows (x=849, y=536 and y=636), then back up and left to the strip at x=41, y=123**. R-32 and antislop-human Broken Tab Order require focus to follow the visual order. `DESIGN.md` prescribes this source order, so under R-37 it is a direction colliding with a named rule: the owner has to keep it or drop it, and the answer is recorded in one line. Until then, R-32 cannot be marked PASS. The notes mark it "judged acceptable" and still report R-32 PASS. | Keep source order = visual order at every width: put the rail on the **left** from 72rem (DOM order then matches visual order on phone and desktop). Or record the owner's override in `DESIGN.md` and the gate report. |
| 6 | LOW | C-5, R-38 | `r3-1-final.html:385`, `:481`, `:697` | Three example values have no source in `r3-1-mockup.html`. (a) The second message is "6 d ago, **not seen**", but the source has only the "stale" tag for it (source `r3-1-mockup.html:253`). (b) "6 dead sessions **across these projects**": the source gives 14 in total and 5 + 1 + 2 by room. Placing the other 6 in "5 more projects" is an assumption; they could equally sit in UI5, which shows no dead note in the source. (c) The disconnected banner's "lost at 01:14:07" time is invented. The footer labels the page as example data, and (b) says the split is unknown, so these are low. The notes' R-17 line (`:183`) calls the 6 "arithmetic", which is true of the number but not of where it is placed. | (a) Drop "not seen". (b) "6 more dead sessions the example does not place in a project." (c) Mark it as an example time, or use a time from the source. |
| 7 | LOW | C-4 | `r3-1-final.html:665` | Timeout, then one Retry: the connection returns to Live, the banner disappears and the top line reads "Live at event 7821, read 12 s ago". Meanwhile the other five regions are still in error, and their text switches from "The ledger did not answer" to "GET /v1/status did not answer within 10 s" (`click-through.md`). The page then says live and failing at the same time. The notes record this as passing (`:115`). | Return the connection to Live only after all regions recover, or keep the banner until then. |
| 8 | LOW | C-1, R-31 (DESIGN.md and page disagree) | `r3-1-final.html:129-130`, `:546`, `:554`; `r3-1-final-notes.md:68` | (a) `caret-color: var(--ring)` and `::selection` in `--primary` put amber on the text caret and on selected text. `DESIGN.md:79-81` lists every allowed amber use, and `:147` forbids "amber that marks nothing waiting". (b) The footer sets URL parameter names and the file name in Plex Mono, but `DESIGN.md:50-51` keeps mono "only for what the ledger wrote". (c) The notes say "Anything inside the seamed surface uses `outline-offset: -3px`" (`:68`). The page applies it to `.cell` and `summary` only (`:153`), which matches `DESIGN.md:108-109`. The notes overstate it, and buttons inside the surface still use +2px (no clipping seen). (d) Advisory: `DESIGN.md` hexes `--info` #0465AF and `--destructive-soft` #FFDFDC render as #0365AF and #FFE0DC (1-unit rounding). | Bring each pair into line, in the page or in `DESIGN.md`, and fix the notes' wording. |
| 9 | LOW | C-4 | `r3-1-final.html:328`, `:365-367`, `:526-537` | The notes say "Preflight off so the hand CSS carries the page without the CDN" (`:35`). With the CDN blocked, the competence rows lose `flex`: the name sits above the score and the chip drops below. The Needs you link loses its margin, and the filter group loses its gap (`1280-no-tailwind-light.png`). The page still reads, but it does not carry itself. Mockup only: the build compiles Tailwind. | Move the dozen utility classes into the hand CSS, or drop the claim. |
| 10 | advisory | R-40, antislop-ui Web Baseline | `:19-22`, `:328` | Google Fonts and the Tailwind CDN are third-party loads. Both are non-blocking (`media="print"` swap; `defer`, pinned 3.4.17), so R-40 passes. They are not allowed by the R6 CSP. `DESIGN.md:52` and the notes already scope them to the mockup. | None for the mockup; the build self-hosts. |
| 11 | advisory | R-27 / live regions | `:352`, `:332` | The banner is `role="alert"`, an assertive live region next to the polite `#announce`. Changing the connection announces twice. The notes' "one polite live region" (`:90`) is true of region boxes only. | Drop `role="alert"` and route the banner text through `#announce`, or accept two. |
| 12 | advisory | C-5 | `:526-538` | Competence scores 91 / 82 / 0 are read from the source's bar widths (source `r3-1-mockup.html:265-267` has bars, no numbers). The reading is fair, but the number is derived. | Note in the footer that the scores are the example's bar widths. |
| 13 | advisory | semantics | `:381`, `:386` | The message `details` have no body: expanding only re-wraps the summary through CSS. This works for mouse and keyboard, and screen readers already get the full text in the summary name, so they hear "expanded" with nothing new. | Accept for the mockup, or use a button with `aria-expanded` in the build. |

## Claimed fixes, checked

From `r3-1-final-notes.md:50-94`. "Holds" means I saw it work in the render or confirmed it in the code.

| Claim | Result |
| --- | --- |
| S1/C1 Retry reloads its region, focus to the region head | Holds for 5 regions; for Projects the head is invisible (finding 2). |
| S2/C2 every region has full, loading, empty, error; Needs you empty is "0 waiting" neutral | Holds (`data-waiting="false"`, reading in foreground-2). |
| S3/C3 `aria-busy` plus a visible loading line, skeleton `aria-hidden` | Holds (6 regions busy, 6 hidden skeletons). |
| S4/C4 message rows 44 px | Holds (44 px, 92 px open). |
| S5/C5 CDN `defer` and pinned, fonts non-blocking | Holds. |
| S6/C6 `:active` on every control with a shape cue | Holds for buttons, cells, summaries, segments; selects and input have none beyond native (part of finding 4). |
| S7/C7 dials and Design Read | Holds (`:31`, `DESIGN.md:12-13`). |
| S8/C10 `--input` control edge ≥3:1 | Holds: 4.01 to 4.84 on panel, page and hover ground (`nontext-contrast.md`). |
| S9/C12, Sol S7 counts agree, 5 + 1 + 2 + 6 = 14 | The numbers agree and update with the filter. The placement of the 6 is an assumption (finding 6b). |
| S10 skeletons still | Holds. |
| S11 / Sol S4 0 px overflow with clip removed | Holds at 100% text, 320 to 1920 px, both schemes; not at 200% text (finding 3). |
| S12 no Lucide | Holds (no SVG, no icon font; caret and check drawn in CSS). |
| C8 focus ring not under neighbouring cells | Holds by CSS (`:153`) and computed 2px solid ring on every strip stop. I did not screenshot it; `focus-strip-cell.png` is the designer's. |
| C9 pressed filter not colour-only | Holds: fill 1.82 plus edge 18.12 plus check 9.93 (light); fill 10.00 (dark). |
| C11 aggregate not full width | Holds (one track, grid ends ragged; `1280-dark-full.png`). |
| C13 cool only for ids, event number, meters | Holds; ages are muted. |
| C14 large mono reading, reason written | Holds (`DESIGN.md:14`, `:50-54`). |
| C15 `class="fill"` gone | Holds. |
| Sol S1 evidence ships with the page | Holds: `r3-1-final-evidence/` exists and its contrast table reproduces exactly. |
| Sol S2 toggles re-enable after Retry | Holds (14 / 31, Data state Full, URL cleared). |
| Sol S3 hover has a non-colour cue everywhere | Does not hold for selects and the slice input (finding 4). |
| Sol S5 `lang="id"` | Holds. |
| Sol S6 fixed labels with `aria-pressed` | Holds ("Show dead over 7 d 14" stays fixed when pressed). |
| Sol S9 no "X, not Y" | Holds (grep: none in page copy). |
| Sol S10 one polite live region | Holds for regions; banner adds an assertive one (finding 11). |
| A1/B2 verdict cell hover not fill-on-fill | Holds (`.cell--wait:hover` keeps ground, adds underline). |
| B1 room summaries hover | Holds (fill plus underline). |
| A8 identity under swap | Holds (amber reading, seam-cut surface, amber/cool split). |
| B6/C6 own title and description | Holds. |
| Sol C1 amber bound to data | Holds (`data-waiting` true only in full). |
| Sol C2 Needs you leads on phone | Holds (`360-light-full.png`); the cost is finding 5 on wide screens. |

## Delivery Gate, as measured

### Block 1, Hard Gate: FAIL

| Item | Result and evidence |
| --- | --- |
| R-02 | PASS: no U+2014, U+2013 or ` -- ` in the page (grep). |
| R-03 | **FAIL**: finding 3 (toggles clipped at 200% text). Otherwise 0 px overflow at 320 to 1920 in both schemes; every target ≥44 px at 360; three layout states. |
| R-17 | PASS with a LOW note (finding 6): every number traces to the source or to arithmetic on it. |
| R-18 | PASS: no testimonials. |
| R-23 | PASS: wordmark is text; no logo, avatar or invented asset. |
| R-24 | PASS: all `href`s (`#main`, `#p-anjir`, `#p-ao`, `#p-ui5`, `#p-abap`, `#p-more`) exist; clicked. |
| R-25 | PASS: 48 rendered text pairs, lowest 4.94 (cool id on the seated desk, light); reading 4.98 at 72 px; hover states ≥5.53. |
| R-26 | PASS: every control does what it says (`click-through.md`). |
| R-27 | PASS: 6 regions x full, loading, empty, error, plus 4 connection states, each with cause and next step. |
| R-28 | PASS: no FAQ. |
| R-32 | **FAIL**: finding 2 (invisible focus after Retry Projects), finding 5 (tab order against visual order from 72rem, pending an owner decision). |
| R-33 | PASS: behaviour is in the page; `contrast.py` only reads. |
| R-34 | PASS: both schemes complete; System matches the pinned scheme token for token; text contrast holds in both. |
| R-35 | PASS for this audit's run (rendered, every control clicked, console clean apart from the CDN warning). The designer's recorded click-through overstated the cursor, hover and 200% checks. |
| R-36 | PASS: no claims; no performance number. |
| R-37 | PASS for direction (`DESIGN.md`, Design Read, dials). One collision with R-32 is open (finding 5). |
| R-38 | PASS with a LOW note (finding 6); example provenance in the footer. |
| R-39 | **FAIL**: finding 1 (scheme labels, no pointer), finding 4 (select and input hover by colour alone). Semantics otherwise hold: `lang`, unique title, landmarks, one `h1`, `h2` only, named Retry buttons, visible field labels, no zoom block, reduced motion stops transitions. |
| R-40 | PASS: no media; CDN `defer`; fonts non-blocking; nothing measured is claimed. |

### Block 2, Purpose-Gate: PASS

No gradient, glow, glass, shadow (the seams are 1px `box-shadow` lines, not elevation), background grid, arrows,
illustration or icon library. Chips carry real state only. Large mono is the reading, with its reason written. The
bento is justified by room size, and the aggregate takes one track. MOTION 1 holds: transitions on state only, no
loop. Reasons for all of these are in `DESIGN.md`.

### Block 3, Liveliness: PASS

Dials 2 / 2 / 1 are declared and held. The focal point is the 39-day reading, which leads on a phone. There is one
accent (amber on what waits; finding 8a is a small leak). The motif is the seam-cut console with the amber/cool
split. The Design Read is written in the stamp.

### Block 4, Craftsmanship and Quality Locks: FAIL (LOW)

C-4 fails on findings 7 and 9, C-5 on finding 6, C-1 / R-31 on finding 8. R-05, R-11, R-15, R-16, R-20, R-21, R-29
and R-30 pass: not a dashboard template, radii 10 / 6 / 4 / 3, specific CTAs, no buzzwords, holds under the swap
test, System default with a working toggle, neutral plus amber, cool and result colours, no clone.

### Supplements

- **UI checklist:** pass.
- **Human checklist:** fails on 200% text (finding 3), cursor and hover (findings 1, 4) and focus (finding 2).
  Non-text boundaries pass: control edges ≥4.01, ring ≥5.01, meter 4.98 / 9.80.
- **Layoutmobile:** pass at 100% text.
- **Copywriting:** pass. No em dashes, buzzwords, forced triads or "X, not Y"; an operator-log voice.

## DESIGN.md and the page

They agree on tokens (every rendered hex matches the table, give or take 1-unit rounding), type scale, radii,
spacing, layout by width, component map, states, URL keys and motion. Where they disagree:

- amber on the caret and text selection (finding 8a);
- mono in the footer (finding 8b);
- `DESIGN.md:107` promises a non-colour hover on every control, which the selects and input lack (finding 4);
- `DESIGN.md:112` names `label[for]` for the cursor, which misses the wrapping labels the page uses (finding 1);
- `DESIGN.md:71-72` fixes a source order that conflicts with R-32 at 72rem and wider (finding 5).

## What I could not check

- Screen readers (VoiceOver, NVDA): the announcements, the live regions and the `details` reading are inferred from
  the DOM, not heard.
- Firefox and Safari: only Chromium was used. The `:has()` segment fill and the `.seg` radio behaviour were not
  checked elsewhere.
- Real browser zoom and a physical phone. 200% was tested as root `font-size: 200%` at 360 px, and the on-screen
  keyboard was not tested.
- Forced-colours / high-contrast mode.
- Lighthouse or field Web Vitals: not measured, and no number is claimed.
- Hallmark's render tier (needs `puppeteer-core`, not installed by rule).
- The claude.ai artifact named in r3-1 choice 8, which I cannot reach from here. Data was checked against
  `r3-1-mockup.html` only.
- Whether the real ledger matches the example (live sessions "seen 33 d ago" next to dead ones "last seen 12 to 33 d
  ago" mirrors the source; it is for the spec, as notes "Still open" 2 says).
