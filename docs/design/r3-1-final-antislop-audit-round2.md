# R3.1 final mockup: Anti Slop audit, round 2

antislop active: after (session override: the request names Anti Slop's audit mode; no settings file exists at
`~/.config/antislop/settings.json`).

Audit of `docs/design/r3-1-final.html`, `DESIGN.md`, `docs/design/r3-1-final-notes.md` and
`docs/design/r3-1-final-evidence/` against Anti Slop v3.2.25 (`skills/antislop/VERSION`), skills read and applied as
written: `antislop` (core, Delivery Gate), `antislop-ui`, `antislop-human` (with `contrast-check.py`),
`antislop-layoutmobile`, `antislop-copywriting`. Nothing under audit was edited. Round 1 is
`docs/design/r3-1-final-antislop-audit-round1.md`.

## Verdict

**Delivery Gate: FAIL.** The notes' "Gate: PASS" (`r3-1-final-notes.md:318`) does not hold. Block 1 (Hard Gate)
fails on R-32 (findings 1, 2) and R-26 (finding 3). Block 4 fails on LOW items (findings 4 to 7). Block 2
(Purpose-Gate) and Block 3 (Liveliness) pass.

All thirteen round-1 findings are fixed, and I reproduced each fix in the render (table below). The three new HIGH
findings occur only in error states, which the designer's checks never ran in combination: Tab order, focus and links
were checked in the full state only. Text contrast, the control edges, layout at 100% and 200% text, the no-CDN
render, cursors, hover and active cues, the counts, the URL state and the scheme switch all hold up under my own run.

## How the audit was run

- **Mode.** Mode 2 (After): numbered findings citing R-XX, nothing fixed. Severity follows the core: Hard Gate =
  HIGH, Purpose-Gate = MEDIUM, Quality Lock / Craftsmanship = LOW. *Advisory* rows do not fail a gate. The path in the
  request replaces the default `anti-slop/audit-001-YYYY-MM-DD.md`.
- **Render and click-through (R-35).** Playwright Chromium (MCP), page served from `127.0.0.1:8793`. I wrote my own
  scripts instead of rerunning the designer's: `r3-1-final-audit-evidence/audit-1-tab-focus.js` (Tab paths in full,
  error and timeout states, focus after Retry, links in error states, skip link, console),
  `audit-2-contrast.js` (rendered text-contrast walk), `audit-4-layout.js` (overflow, clipping, 200% text, targets,
  cursor, hover/active, no CDN, mono, reduced motion), `audit-5-click-through.js` (every control, every state and
  connection, scheme, scripting off). Results: `r3-1-final-audit-evidence/click-through.md`.
- **Contrast, both schemes.** A canvas readback of every visible text node and its nearest opaque ground (9 states x
  2 schemes, everything open, hover on 12 control types). The lowest pairs and every non-text pair then went through
  the skill's `contrast-check.py` (`audit-3-contrast-check.py`, output `contrast-check-output.txt`).
- **Sloplint.** Run from the Hallmark directory: `0 FAIL, 0 WARN, 6 DISMISSED`, identical to the designer's
  (`r3-1-final-audit-evidence/sloplint.txt`). Render tier not run: no `puppeteer-core`, and nothing was installed.
- **Data.** Every figure checked against `r3-1-mockup.html` and `competence-example.txt`.

Screenshots (all in `docs/design/r3-1-final-audit-evidence/`): `1280-light-full.png`, `1280-dark-full.png`,
`360-light-full.png`, `360-dark-full.png`, `1280-comp-error-light.png`, `1280-timeout-light.png`,
`retry-needs-loading-focus-light.png`, `retry-needs-after-focus-light.png`, `retry-needs-after-focus-dark.png`,
`needs-head-focus-light-crop.png`, `needs-head-focus-dark-crop.png`, `1280-filters-light.png`,
`360-text200-light.png`, `1280-text200-light.png`, `1280-no-tailwind-light.png`, `labels-runs-360-light.png`,
`names-rail-360-light.png`, `360-no-js-light.png`.

## Findings

| # | Severity | Rule | Location | Finding and evidence | Fix |
| --- | --- | --- | --- | --- | --- |
| 1 | HIGH | R-32 (Tab follows visual order), antislop-human Broken Tab Order | `r3-1-final.html:556` (Competence after `.maincol` in the source), `:167-170` (grid area `comp` in the left column); `DESIGN.md:77-79` | From 72rem Competence sits in the **left** column under Unanswered but comes after the right column in the source. `DESIGN.md` accepts this because "Competence holds no tab stop". That holds only in the full state. With Competence in error, Tab goes from "Clear slice" (right, @664,1012) back to "Retry Competence" (left, @57,860). In Timeout the path is: Retry Needs you @57,295, Retry Unanswered @57,495, Retry Projects @458,235, Retry Floor @458,414, Retry runs @458,593, then **Retry Competence @57,695** (`click-through.md`, `1280-comp-error-light.png`, `1280-timeout-light.png`). That breaks the order `DESIGN.md:75-77` itself defines (top panel, rail, then right column). The designer's Tab check ran in the full state only (`r3-1-final-evidence/click-through.md:17`). | Put Competence inside the rail's `aside` so its source order matches its column. On a phone it then comes before the strip, so the owner has to accept that or record an override. Or keep the source order and record the error-state exception as an owner decision in `DESIGN.md`. |
| 2 | HIGH | R-32 (visible focus), R-34 (every theme), antislop-human Weak or Invisible Focus Indicator | `r3-1-final.html:394` (`#h-need` sits in `.need-head`, not `.panel-head`), `:174-175` (the `--ring` rule targets `.panel-head h2` only), `:154`; also `main` `:389` | Retry on Needs you moves focus to `#h-need`. No page rule styles that head, so it gets Chromium's default `auto 1px rgb(16, 16, 16)` in both schemes (measured, `click-through.md`). Light: 18.26:1, visible. **Dark: 1.08:1 on the card** (`contrast-check-output.txt`), and the ring cannot be seen in `retry-needs-after-focus-dark.png` or `needs-head-focus-dark-crop.png`. The skip link's target `main` gets the same default ring. The notes claim "every stop … shows a 2px ring" (`r3-1-final-notes.md:271`) and `DESIGN.md:144-146` specifies 2px `--ring`. The other five regions do get it. | Widen the selector to every region head (`[data-region] h2:focus-visible`, `[data-region] h2:focus { outline: none }`), and give `main:focus-visible` the `--ring` outline or a −3px offset. |
| 3 | HIGH | R-26 (no link that does nothing), C-2 | `r3-1-final.html:402`, `:835-837` | With the Floor in error (or loading or empty) while Needs you is full, "Show agent-orchestrator on the floor" sets `#p-ao`, but the room is hidden. Nothing scrolls (scrollY 0 → 0) and focus falls to `BODY` (`click-through.md`). The strip cells handle exactly this case (`:831`: focus the Floor head and scroll). This link does not. | Give the link the same fallback as the cells (`regionState.floor !== 'full'` → prevent default, focus `#h-floor`, scroll). |
| 4 | LOW | C-4, C-1 (DESIGN.md and page disagree) | `r3-1-final.html:768`; `DESIGN.md:166-167` | `DESIGN.md` says "The page never says live while a region is still failing". With one region in error and the connection live (`?state=error&target=floor`), the top line reads "Live at event 7821, read 12 s ago" while the Floor says "GET /v1/status did not answer within 10 s". The Projects strip, which comes from that same operation, shows full data. Round-1 finding 7 was fixed for Timeout only. | Either qualify the line ("Live at event 7821; 1 panel failed"), or narrow the sentence in `DESIGN.md` to the timeout case. |
| 5 | LOW | C-1 / R-20 against the owner's decision "seat, actor and model names must never be confusable"; owner decision needed | `r3-1-final.html:400`, `:414`, `:419`; `DESIGN.md:105-109`; notes Still open 6 | Runs, Competence and desks follow the new rule (labels "Seat", "Actor", "Model" read from the render; `labels-runs-360-light.png`). The rail does not: `project-manager` and `spec-reviewer` sit bare in Sans 500, which is exactly how seat and actor names are set elsewhere, and `project-manager` is also "Seat: project-manager" on the Floor (`names-rail-360-light.png`). The same kind of value is also set two ways: `claude-2cf7db84` in Needs you is a cool mono `.id`, while `claude-f5529923` in Unanswered is Sans 500 like a seat name. `DESIGN.md` leaves this open. The owner's rule says "never", so it cannot stay open on a page marked PASS. | Owner decides what the inbox names are. Until then, use one treatment for every inbox name (all `.id`, or all Sans) and a word that says what it is ("Session", "Address"), or say on the page that these are inbox addresses. |
| 6 | LOW | C-2, R-39 (ARIA state matches what is shown) | `r3-1-final.html:280`, `:416`, `:421` | With scripting off, the message rows stay `button`s with `aria-expanded="false"`. Their text shows in full and `pointer-events: none` is set, but they are still Tab stops. A keyboard or screen-reader user lands on two "collapsed" buttons that do nothing, while the text is already expanded (audit-5, `360-no-js-light.png`). The notes' C-2 line (`:306-307`) covers pointer use only. | Render the rows as plain text in the markup and let the script upgrade them to buttons, or add `tabindex="-1"` and drop `aria-expanded` under `.no-js`. |
| 7 | LOW | R-35 / C-5 (claims in the delivery are evidence) | `r3-1-final-notes.md:111`, `:271`, `:36` and `:120`; `r3-1-final.html:390` | Notes claims that do not hold: (a) "`DESIGN.md` Layout and the HTML comment updated" (`:111`): the comment still reads "placed right from 72rem" (`html:390`). (b) R-32 PASS "every stop … shows a 2px ring" and "Tab follows the visual order" (`:271`, `:188`): false in the states of findings 1 and 2. (c) "0 of 413 element boxes" (`:36`, `:120`) disagrees with the rerun figure "0 of 566" (`:95`, my run: 0 of 566). | Correct the comment and the notes once findings 1 and 2 are fixed. |
| 8 | advisory | C-1 (DESIGN.md and page) | `r3-1-final.html:251`; `DESIGN.md:99` | The desk's "Seat: project-manager" renders at weight 600, but `DESIGN.md` says seat and actor names are Sans 500. | Match one to the other. |
| 9 | advisory | DESIGN.md States | `r3-1-final.html:156`, `:174`; `DESIGN.md:160-162` | After a **mouse** click on Retry, focus moves to the head with `:focus-visible` false, so no ring shows. That is correct browser behaviour and fine for R-32, but `DESIGN.md` promises "a visible ring" without that limit. | Say "a visible ring for keyboard users". |
| 10 | advisory | semantics (round-1 #13, partly) | `r3-1-final.html:416` | `aria-controls` on each message button points at a span inside the same button, and the button's name already holds the full text. Expanding adds nothing for a screen reader. In the build, `DESIGN.md` makes the body separate content, which fixes this. | None for the mockup. |
| 11 | advisory | R-40, Web Baseline (round-1 #10) | `r3-1-final.html:19-22`, `:363` | Google Fonts and the Tailwind CDN are still third-party loads. Both are non-blocking, and the page no longer needs the CDN (0 of 566 boxes move without it). Scoped to the mockup by `DESIGN.md:54-55`. | None for the mockup. |

## Round-1 findings, reproduced

| # | Round-1 finding | Now |
| --- | --- | --- |
| 1 | Scheme labels arrow cursor | Fixed: System, Light, Dark labels and radios compute `pointer` (`:152`). |
| 2 | Retry Projects focused a 1px heading | Fixed: focus on the `nav`, `:focus-visible`, solid 2px `--ring` at −3px during load and after. The same class of bug remains on Needs you (finding 2). |
| 3 | Toggles clipped at 200% text | Fixed: no clipped content at 100% or 200% text, 320 to 1920 px, in full, error, timeout and loading (only the hidden `thead`); 0 px overflow at ten widths, both schemes. |
| 4 | Select / input hover by colour alone | Fixed: hover adds `inset 0 -2px 0 --input` on the three selects and the slice input (4.01 light, 5.09 dark on the hover ground). |
| 5 | Tab order against visual order from 72rem | Fixed for the full state (rail left; path left column, then right column). Not in error and timeout states (finding 1). |
| 6a | "not seen" | Fixed: "anjir, 6 d ago". |
| 6b | 6 dead placed in "5 more projects" | Fixed: Floor foot "Also hidden: 6 dead sessions the example does not place in a project."; the aggregate room has no dead figure; 5 + 1 + 2 + 6 = 14. |
| 6c | Invented loss time | Fixed: "Event stream lost. Values below are the last snapshot, event 7821; reconnecting every 5 s." |
| 7 | Timeout, one Retry set Live | Fixed: "1 of 6 panels read; the rest wait for the ledger", banner kept, 5 errors with the timeout text; all six → Live, banner hidden. The wider sentence in `DESIGN.md` is finding 4. |
| 8a | Amber caret and selection | Fixed by code: no `caret-color`; `::selection` `--foreground` / `--card` (`:131`). |
| 8b | Mono in the footer | Fixed: no footer element in Plex Mono (mono list in `click-through.md`). |
| 8c | −3px offset overstated | Fixed: −3px on `.cell`, `summary` and the Projects `nav`; 2px on heads and buttons (measured). |
| 8d | Two hexes 1 unit off | Fixed: all 20 tokens read back equal `DESIGN.md` in both schemes. |
| 9 | No-CDN layout broke | Fixed: `window.tailwind` undefined, 0 of 566 boxes differ. |
| 10 | Third-party loads | Unchanged, advisory (finding 11). |
| 11 | `role="alert"` plus polite region | Fixed: banner has no role or live attribute; its text goes through `#announce` ("Disconnected. Event stream lost. …"). |
| 12 | Competence scores derived from bars | Superseded: rows are the 10 lines of `competence-example.txt`, checked row by row (stack, tier, score, status, declared; `ceiling` equals `declared` in all ten, so leaving it out loses nothing). |
| 13 | Message `details` had no body | Fixed to a `button` with `aria-expanded` (Enter / Space work, 44 → 71 px); remainder advisory (finding 10). |

## Notes' Delivery Gate, item by item

| Item | Notes say | Measured |
| --- | --- | --- |
| R-02 | PASS | PASS: no U+2014, U+2013 or ` -- ` in the page or `DESIGN.md` (grep). |
| R-03 | PASS | PASS: 0 px overflow, no clipped content, all targets ≥44 px at 360, three layout states. |
| R-17 | PASS | PASS: every figure traces to `r3-1-mockup.html`, `competence-example.txt`, or arithmetic on them (11 live = 4+0+2+1+4; 14 dead = 5+1+2+6). The actor and `kenari/` model of each run and "10 actors" come from an owner's note I cannot see (see below). |
| R-18, R-23, R-24, R-28 | PASS | PASS: no testimonials, wordmark is text, every `href` target exists, no FAQ. |
| R-25 | PASS | PASS: 0 text pairs under their bar; lowest 4.94 light, 5.44 dark (`contrast-check.py` agrees). |
| R-26 | PASS | **FAIL**: finding 3. |
| R-27 | PASS | PASS: six regions x four states and four connection states, each with cause and next step. |
| R-32 | PASS | **FAIL**: findings 1 and 2. |
| R-33 | PASS | PASS. |
| R-34 | PASS | PASS for rendering and text contrast in both schemes; the dark focus failure is counted under R-32 (finding 2). |
| R-35 | PASS | PASS for this audit's run. The designer's run did not exercise Tab and focus in error states, which is how findings 1 to 3 got through. |
| R-36, R-40 | PASS | PASS: no claims, no performance number, no media, CDN `defer`, fonts non-blocking. |
| R-37 | PASS | PASS for direction and the rail decision. The naming rule is only half applied (finding 5). |
| R-38 | PASS | PASS: footer names the sources; absent values say so. |
| R-39 | PASS | PASS with a LOW note (finding 6): pointer on every enabled control, non-colour hover and active cues, native controls, names, labels, `lang`, title, landmarks, one `h1`, zoom allowed, reduced motion stops all transitions. |

### Block 2, Purpose-Gate: PASS

No gradient, glow, glass, elevation shadow, background grid, arrows, illustration or icon library (caret and check
are CSS). Chips mark real state only. Large mono only for the reading, with its reason in `DESIGN.md`. The rooms
bento spans only by room size, and the aggregate takes one track. MOTION 1 holds: state transitions only, 0 s under
reduced motion.

### Block 3, Liveliness: PASS

Dials ENERGY 2 / RHYTHM 2 / MOTION 1 are declared (stamp `:32`, `DESIGN.md:12-13`) and held. One focal point: the
39-day reading at the head of the rail, first on a phone. One accent: amber only on what waits (the reading goes
neutral when empty, as measured). The motif is the seam-cut console with the amber/cool split.

### Block 4, Craftsmanship and Quality Locks: FAIL (LOW)

C-2 fails on findings 3 and 6, C-4 on finding 4, C-1 on findings 4 and 5, C-5 / R-35 on finding 7. R-05, R-11,
R-15, R-16, R-20, R-21, R-29, R-30 and R-31 pass: no dashboard template, radii 10 / 6 / 4 / 3, specific CTAs, no
buzzwords, holds under the swap test, System default with a working Light / Dark choice, neutral plus amber, cool and
result colours, no clone.

### Supplements

- **UI checklist:** pass, except "every interactive element has a real behavior" (finding 3).
- **Human checklist:** fails on focus (findings 1, 2). Non-text pairs pass: control edges ≥3.61, ring ≥4.97 on
  every ground, meter 4.98 / 9.80, pressed filter edge 18.12 light / fill 10.00 dark.
- **Layoutmobile:** pass.
- **Copywriting:** pass. No em dashes, buzzwords, "X, not Y" or chatbot copy. An operator-log voice.

## DESIGN.md and the page

They agree on tokens (all 20 rendered hexes, both schemes), the type scale, the faces and where mono is used,
radii, spacing, the gutter and rail, layout by width (rail left from 72rem), the component map, the state copy, URL
keys, the no-role banner and motion. Where they disagree:

- "Competence holds no tab stop" (`DESIGN.md:77-78`): false in error and timeout states (finding 1).
- focus "2px `--ring`" (`DESIGN.md:144`): the Needs you head and `main` get the browser default (finding 2).
- "never says live while a region is still failing" (`DESIGN.md:166-167`): finding 4.
- names "never bare" (`DESIGN.md:92-96`) against the rail names it leaves open (finding 5).
- seat name weight 500 (`DESIGN.md:99`) against 600 on the desk (finding 8).
- the HTML comment at `:390` still describes the old right-hand rail (finding 7).

## What I could not check

- **The owner's note of 2026-11-04.** It is not in this directory. The runs' actor `code-writer-budget`, the model
  prefix `kenari/`, the refused row's "no actor recorded" and "10 actors this install ships" come from it, so I could
  not verify them. `r3-1-mockup.html` shows `deepseek-v4-1-flash` with no actor and "9 actors". The intent
  (`docs/intent/r3-1.md`, choice 8c) and `competence-example.txt` make the attribution plausible, but they do not
  prove it. The notes mention "evidence for 5 of the 10 actors"; the file holds 4, and the page says 4.
- `ui/src/api-types.ts` (cited in the notes) is not in this directory.
- Screen readers (VoiceOver, NVDA): announcements, the `dl` in a table cell and the region focus were inferred from
  the DOM, not heard.
- Firefox and Safari. Only Chromium was used, so `:has()`, container queries and the default focus ring colour were
  not checked elsewhere. Finding 2's ring colour is Chromium's, and another browser may draw a different default.
- Real browser zoom, a physical phone and the on-screen keyboard. 200% was tested as root `font-size: 200%`.
- The `:active` state of a native `select`, which headless Chromium does not report (the rule exists at `:356`).
- Forced-colours / high-contrast mode. Lighthouse or field Web Vitals were not measured, and no number is claimed.
- Hallmark's render tier (needs `puppeteer-core`, not installed by rule).
- The claude.ai artifact named in r3-1 choice 8, which I cannot reach from here.
- Whether the owner can now tell seat, actor and model names apart: that needs a reading test with the owner.
