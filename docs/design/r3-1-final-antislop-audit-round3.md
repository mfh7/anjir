# R3.1 final mockup: Anti Slop audit, round 3

antislop active: after (session override: the request names Anti Slop's audit mode; the settings file
`~/.config/antislop/settings.json` was not consulted because the explicit instruction wins).

Audit of `docs/design/r3-1-final.html`, `DESIGN.md`, `docs/design/r3-1-final-notes.md` and
`docs/design/r3-1-final-evidence/` against Anti Slop v3.2.25, skills read and applied as written: `antislop` (core,
Delivery Gate), `antislop-ui`, `antislop-human` (with `contrast-check.py`), `antislop-layoutmobile`,
`antislop-copywriting`. Nothing under audit was edited. Earlier rounds: `r3-1-final-antislop-audit-round1.md`,
`r3-1-final-antislop-audit-round2.md`. Evidence: `docs/design/r3-1-final-audit-evidence/` (log:
`click-through.md`).

## Verdict

**Delivery Gate: FAIL**, on one Hard Gate item: R-17 / R-38 (finding 1). The Competence footer states that "the other
6 actors this install ships have no evidence in the ledger yet". The owner's brief in this directory says the ledger
has evidence for 5 of the 10 actors, so the page's 6 is contradicted by the only source (`LABEL-BRIEF.md`, item 2).
The fix is one sentence. Blocks 2 (Purpose-Gate) and 3 (Liveliness) pass; Block 4 has LOW items (findings 2 to 5).

Everything else the notes claim held up under my own run. All 13 round-1 and all 11 round-2 findings are fixed and I
reproduced each (table below). The Tab order, ring and link failures of round 2 are gone in every data and connection
state I walked: 184 walks and 2,656 stops at 1280 and 360 px, plus 64 walks at 768, 1024, 1151, 1152 px, 0 breaks.
Text contrast, control edges, layout at 100% and 200% text, no-CDN render, cursors, hover and active cues, counts,
URL state, scheme switch, token readback against `DESIGN.md` and the seat / actor / model labels all pass. I found no
new HIGH in behaviour, focus, contrast or layout.

## How the audit was run

- **Mode.** Mode 2 (After): numbered findings citing R-XX, nothing fixed. Severity follows the core: Hard Gate = HIGH,
  Purpose-Gate = MEDIUM, Quality Lock / Craftsmanship = LOW. *Advisory* rows do not fail a gate. The path in the request
  replaces the default `anti-slop/audit-001-YYYY-MM-DD.md`.
- **Render and click-through (R-35).** Playwright Chromium (MCP), page served from `127.0.0.1:8811`. My own scripts
  (not the designer's, not round 2's), all in `r3-1-final-audit-evidence/`: `audit-1-matrix.js` (Tab walk, 46 data and
  connection states x 1280 and 360 x 2 schemes), `audit-2-behaviour.js` (Retry, links, top line, filters, scheme,
  slice, message rows, study controls), `audit-3-contrast.js` (rendered contrast), `audit-4-layout.js` (overflow,
  clipping, 200% text, targets, cursor, hover and active, reduced motion), `audit-5-cdn-shots.js` (no-CDN, screenshots),
  `audit-6-names-tokens.js` (names, tokens, semantics, no-JS), `audit-7-widths-focus.js` (in-between widths, focus
  shots), `audit-8-misc.js`, `audit-9-repro.js`, `audit-10-gaps.js`. Results: `click-through.md`. A first comparison of
  the no-CDN render was invalid (a route I had set earlier still blocked the CDN on the reference page); I removed the
  route and reran it (`audit-5`): 0 of 613 boxes differ.
- **Contrast, both schemes.** Canvas readback of every visible text node and its nearest opaque ground (8 states x 2
  schemes, all details open); the lowest pairs then through the skill's `contrast-check.py`
  (`contrast-check-output.txt`).
- **Sloplint.** From the Hallmark directory: `0 FAIL, 0 WARN, 4 DISMISSED` (`sloplint.txt`), as the notes say.
  Render tier not run: no `puppeteer-core`, nothing installed.
- **Data.** Every figure checked against `r3-1-mockup.html`, `competence-example.txt` and `LABEL-BRIEF.md`.
  The ten competence rows match the ledger file row by row (stack, tier, score, status, `declared`; `ceiling` equals
  `declared` in all ten). The runs' actor and model match `LABEL-BRIEF.md` item 1.

## Findings

| # | Severity | Rule | Location | Finding and evidence | Fix |
| --- | --- | --- | --- | --- | --- |
| 1 | HIGH | R-17 (numbers need a real source), R-38 (no fabricated content), C-5 | `r3-1-final.html:475`; `DESIGN.md:194-195`; `r3-1-final-notes.md:66`, `:79-81`, `:348` | The Competence footer reads "The other **6** actors this install ships have no evidence in the ledger yet." The 6 is 10 minus the 4 actors in `competence-example.txt` (`code-writer-budget`, `-high`, `-low`, `opus`). `LABEL-BRIEF.md` says "the install ships 10 actors; the ledger has evidence for **5** of them", so by the owner's own note 5 actors lack evidence, not 6. The notes know the file holds 4 (`:79-81`) and still print the derived 6 as a fact, and R-17's gate line calls it counted arithmetic (`:348`). The meta "4 of 10 actors, 10 ledger rows" is true of what is shown; the sentence about the other actors is not supported. Read from the render: `1280-light-full.png` (foot of the left rail). | Say only what the sources support, for example "This example shows 4 of the 10 actors this install ships; the other 6 are not in the ledger output it uses." Change `DESIGN.md:194-195` and the notes the same way, or get the fifth actor's rows. |
| 2 | LOW | C-5 / R-35 (claims in the delivery are evidence) | `r3-1-final-notes.md:102`, `:175-176`, `:6`, `:113`, `:448` | Four claims about files that are not in this delivery. (a) "`ui/src/api-types.ts`, which is in this directory under `ui/`": there is no `ui/` directory (`ls ui`: no such file). The `events`, `neutral`, `age_days` fields and the session `actor` field (`:448`) rest on it. (b) The helper "moved out to `docs/design/.r3-1-helpers/design_fix.py`, not deleted": there is no `.r3-1-helpers` and no `design_fix.py` anywhere under the directory (`find`). So the helper's whereabouts cannot be checked, and "moved, not deleted" cannot be confirmed. (c) The notes name the first audit `r3-1-final-antislop-audit.md` (`:6`, `:113`); that file is now `r3-1-final-antislop-audit-round1.md`, and the old name is where this audit lives. (d) 55 file names are cited; besides (b) and (c), only `contrast-check.py` (the skill's own) and `frontend-design-SKILL.md` (secondary guidance, not in this delivery) are absent, the rest are in `r3-1-final-evidence/`. | Correct or remove (a) to (c). |
| 3 | LOW | C-1 (DESIGN.md and the page disagree) | `DESIGN.md:60`; `r3-1-final.html:146`, `:226`, `:245`, `:231` | `DESIGN.md`: "mono figures also slashed-zero". Computed `font-variant-numeric`: `.m`, `.score`, `.reading` are `tabular-nums slashed-zero`; `.id` (session and run ids, event number), `.hash` (project hashes) are `normal`; the strip figures `.cell dd` are `tabular-nums` only (`audit-6`). Ids such as `claude-0c0eb058` carry zeros and sit next to models that are slashed. I measured the property, not the glyph shape. | Add `slashed-zero` to `.id`, `.hash` and `.cell dd`, or narrow the sentence. |
| 4 | LOW | Block 3 (whitespace is structure, not leftover), C-3 | `r3-1-final.html:166` (`.col > :last-child { flex: 1 }`), `:438` (Competence in the rail) | With ten Competence rows the rail is 1,764 px tall at 1280 and the main column's content 1,394 px. The runs panel stretches and leaves **371 px** of empty card under the last run row (391 px at 1440 and 1920; 1 px at 1152). Seen in `1280-light-full.png` and `1280-dark-full.png`. The blank area belongs to no content. | Let the rail scroll inside its own height, cap the Competence list ("Show all 10 rows"), or put something real in the gap. Accepting it is a design choice the owner can make. |
| 5 | LOW | C-1, C-4 (copy says something the state does not support) | `r3-1-final.html:779`; `DESIGN.md:184-186` | With the connection live and every region failing, the top line reads "Live at event 7821, read 12 s ago; 6 of 6 panels failed to read" (`?state=error`, `1280-light-error-all.png`). "Read 12 s ago" then describes a read that no panel completed. Timeout, no-token and wrong-token say "Nothing read yet" instead. | When all six fail, use "Live at event 7821; 6 of 6 panels failed to read". |
| 6 | advisory | R-38 / owner decision on names | `r3-1-final.html:408`, `:422`, `:427`; notes "Still open" 6 | Needs you and Unanswered label a name "Seat" or "Session" from its shape (`project-manager`, `spec-reviewer` are seats, `claude-…` are sessions). The source mockup gives no kind (`r3-1-mockup.html:249-253`). If an inbox address is a session alias that happens to read like a seat, the page would name the wrong kind, which is the confusion the owner asked to remove. Notes and `DESIGN.md:108-109` say so; the seat list the notes cite (`anjirlib/core/seat_names.py`) is not here, so I could not check it. | Take the kind from the inbox record in the build. |
| 7 | advisory | C-1 / copy | `r3-1-final.html:447-473` | A row reads "python, mid tier ... unproven ... declared high" or "python, high tier ... declared mid". "Tier" there is the task tier and "declared" is a different tier (the actor's declared level), but the word does not say what is declared. A reader can take the two as a contradiction. The owner's brief asks for `declared` beside the status, which the page does. | "declared tier high" or a title on the word. |
| 8 | advisory | layoutmobile (order against length) | `DESIGN.md:77-81`; `r3-1-final.html:438` | The owner's Tab-order decision puts Competence before the strip below 72rem. Competence is 1,106 to 1,172 px tall at 360, 768 and 1024 px, so the project strip starts 1,802 to 2,123 px down the page (`768-light-full.png`, `360-light-full.png`). Recorded in `DESIGN.md`; nothing to fix unless the owner wants Competence collapsed on narrow screens. | Optional: `details` for Competence below 72rem. |
| 9 | advisory | R-40, Web Baseline | `r3-1-final.html:19-22`, `:370` | Google Fonts and the Tailwind CDN remain third-party loads. Both non-blocking; the page does not need the CDN (0 of 613 boxes differ without it). Scoped to the mockup by `DESIGN.md:54-55`. | None for the mockup. |

## Round-1 findings, reproduced in my run

| # | Round-1 finding | Now |
| --- | --- | --- |
| 1 | Scheme labels arrow cursor | Fixed: System, Light, Dark labels and radios compute `pointer`; disabled Clear slice `not-allowed`. |
| 2 | Retry Projects focused a 1px heading | Fixed: focus on the `nav`, solid 2px ring at -3px during load and after, both schemes. |
| 3 | Toggles clipped at 200% text | Fixed: no clipped content at 200% text, 320 to 1920 px, 6 states; 0 px overflow. |
| 4 | Select and input hover by colour alone | Fixed: 2px inset bottom edge on `#st-state`, `#st-target`, `#st-conn`, `#slice`. |
| 5 | Tab order against visual order from 72rem | Fixed in every state (matrix, 0 breaks). |
| 6a/b/c | "not seen"; 6 dead placed in "5 more projects"; invented loss time | Fixed: "anjir, 6 d ago"; 5 + 1 + 2 + 6 = 14 with the 6 counted once at Floor level; banner has no time. |
| 7 | Timeout, one Retry set Live | Fixed: "1 of 6 ... 5 of 6 panels read", banner kept, Live only after the sixth. |
| 8a-d | Amber caret and selection; mono in footer; −3px overstated; hexes 1 unit off | Fixed: caret = ink, selection `--foreground` / `--card`, no mono in the footer, offsets −3px (nav, cells, summaries) and 2px (heads, buttons), 40 of 40 token reads equal `DESIGN.md`. |
| 9 | No-CDN layout broke | Fixed: 0 of 613 boxes differ at 1280 and 360. |
| 10 | Third-party loads | Unchanged, advisory (finding 9). |
| 11 | `role="alert"` plus polite region | Fixed: banner has no role or `aria-live`; one live region. |
| 12, 13 | Scores from bar widths; message `details` without a body | Superseded by the ledger rows; message rows are buttons with `aria-expanded`, 44 px closed, 71 / 92 px open. |

## Round-2 findings, reproduced in my run

| # | Round-2 finding | Now |
| --- | --- | --- |
| 1 | Competence after the main column in the source | Fixed: Competence is the rail's last panel; Tab order clean in Competence error and Timeout (matrix); no `comp` grid area. |
| 2 | Needs you head and `main` drew the default dark ring | Fixed: Retry Needs you leaves focus on `h-need`, solid 2px `oklch(0.82 0.15 80)` dark, `oklch(0.5 0.14 70)` light; skip link lands on `main`, ring at -3px. |
| 3 | Needs you link with the Floor not full did nothing | Fixed: focus `h-floor`, scroll 0 to 298 (337.5 in error), in loading, empty and error. |
| 4 | Top line said "Live" with a region failing | Fixed for one failing region ("; 1 of 6 panels failed to read"); the all-fail wording is finding 5. |
| 5 | Inbox names bare, session ids with two looks | Fixed: 43 names, 43 with their word, one look per kind. The kind itself is inferred (finding 6). |
| 6 | Message rows were dead buttons without scripting | Fixed: no JS = 0 buttons, 2 `p.msg` in full, no ARIA state. |
| 7 | Notes claims did not hold | Mostly fixed; four new unverifiable claims (finding 2). The HTML comment now says the rail is the left column. |
| 8 | Desk seat weight 600 | Fixed: every seat name computes weight 500. |
| 9 | DESIGN.md promised a ring after a mouse click | Fixed ("visible ring for keyboard users"); mouse click on Retry: focus on `h-msg`, no ring. |
| 10 | `aria-controls` into the same button | Fixed: only the two toggles keep it, both resolve. |
| 11 | Third-party loads | Unchanged, advisory. |

## Notes' Delivery Gate, item by item

| Item | Notes say | Measured |
| --- | --- | --- |
| R-02 | PASS | PASS: no U+2014, U+2013 or ` -- ` in the page or `DESIGN.md` (grep). The one hit in the notes (`:346`) names the characters. |
| R-03 | PASS | PASS: 0 px overflow, nothing clipped at 100% and 200% text, targets ≥44 px at 360, layout states at 360, 768, 1024, 1152, 1280. |
| R-17 | PASS | **FAIL**: finding 1. Every other figure traces to the mockup, the ledger file, the brief or arithmetic on them (11 live = 4+0+2+1+4; 14 dead = 5+1+2+6; 4 of 10 actors). |
| R-18, R-23, R-24, R-28 | PASS | PASS: no testimonials, wordmark is text, every `#` link resolves, no FAQ. |
| R-25 | PASS | PASS: 26 text pairs per scheme, 0 under the bar; lowest 4.94 light, 5.44 dark (`contrast-check.py` agrees). |
| R-26 | PASS | PASS: 12 of 12 Floor-link activations do something; Retry, filters, slice, scheme, message rows, study controls all change state. |
| R-27 | PASS | PASS: six regions x four states, plus disconnected, no token, wrong token, timeout, each with cause and next step (screenshots). |
| R-32 | PASS | PASS: Tab follows the visual order in all 47 states at 1280 and 360 and in 8 states at 768, 1024, 1151, 1152; every stop and every focus target draws a solid ≥2px ring. |
| R-33 | PASS | PASS for the page. The helper script the notes mention is not here (finding 2b); it is not part of the page. |
| R-34 | PASS | PASS: both schemes rendered, contrast and rings measured in both, System follows the OS, a pinned choice persists. |
| R-35 | PASS | PASS for this audit's run; the notes' click-through is a log I could not rerun (their scripts need a server and my own runs agree with every number I could compare). |
| R-36, R-40 | PASS | PASS: no claims, no performance number, no media; CDN script `defer`, fonts non-blocking. |
| R-37 | PASS | PASS: direction is choice 8b, `DESIGN.md`, Design Read and the owner's two decisions. |
| R-38 | PASS | **FAIL** with R-17 (finding 1); other absent values say so ("no actor recorded", "no score", "no run id"). |
| R-39 | PASS | PASS: pointer on every enabled control, non-colour hover and active cues, native controls, names, labels, `lang`, title, landmarks, one `h1`, zoom allowed, reduced motion stops every transition. |

### Block 2, Purpose-Gate: PASS
No gradient, glow, glass, shadow, background grid, arrows, illustration or icon library (grep and render). Chips mark
real state only. The one large mono figure (the reading) has its reason in `DESIGN.md`. The rooms span two tracks only by
desk count. MOTION 1 holds (0 transitions under reduced motion).

### Block 3, Liveliness: PASS
Dials ENERGY 2 / RHYTHM 2 / MOTION 1 declared (stamp, `DESIGN.md:12-13`) and held. One focal point: the amber "39 days" at
the head of the rail, neutral when nothing waits (measured). One accent. Motif: the seam-cut console with the amber /
cool split. Whitespace is structural except the 371 px gap of finding 4 (LOW).

### Block 4, Craftsmanship and Quality Locks: FAIL (LOW)
C-1 fails on findings 3, 5 (and advisory 7), C-3 on finding 4, C-5 on findings 1 and 2. C-2 passes: no dead control. C-4
passes in every state, theme and width I ran. R-05, R-11, R-15, R-16, R-20, R-21, R-29, R-30 and R-31 pass: no dashboard
template, radii 10 / 6 / 4 / 3 (plus the 5px inner radius of the scheme segment), specific CTAs, no buzzwords, holds
under the swap test, System default with working Light and Dark, neutral plus amber, cool and result colours, no clone.

### Supplements
- **UI checklist:** pass.
- **Human checklist:** pass. Non-text pairs: control edges ≥4.38 light and ≥4.49 dark; ring ≥4.17 on every ground I
  measured (the 3.24 and 1.00 rows are artefacts of measuring the skip link's ring against its own fill, see
  `click-through.md`).
- **Layoutmobile:** pass (finding 8 is advisory).
- **Copywriting:** pass. No em dashes, buzzwords, chatbot copy, "X, not Y" or staccato runs; operator-log voice. Findings 5 and 7 are precision, not tone.

## DESIGN.md and the page

They agree on: all 20 tokens in both schemes (canvas readback), the type scale, faces and mono use, radii, spacing,
gutter and rail, layout by width, the component map, state copy, URL keys, the no-role banner, the Names section (43 of
43 names labelled, one look per kind), focus offsets and motion. Where they disagree or claim more than the data:

- "mono figures also slashed-zero" (`DESIGN.md:60`): not true of `.id`, `.hash`, strip figures (finding 3).
- "the panel says the rest have no evidence yet" (`DESIGN.md:194-195`): finding 1.
- Radius list (`DESIGN.md:66`) omits the 5px inner radius of the scheme segment and the 3px meter track (trivial).

## What I could not check

- **The owner's note itself** beyond `LABEL-BRIEF.md`. The actor, model and "10 actors" are taken from it; I cannot see the
  ledger, so whether a fifth actor has evidence is the owner's to say (finding 1).
- **`ui/src/api-types.ts`, `anjirlib/core/seat_names.py`, any inbox or run record.** Not in this directory. The
  session / seat reading of inbox names, the fields `events`, `neutral`, `age_days` and the session `actor` field are unverified.
- **Whose verdict "Needs you" waits on.** The page says "your verdict" over "Session claude-2cf7db84 asked seat
  spec-reviewer"; the source mockup gives no more, so I could not check who is asked.
- **Whether the owner can now tell seat, actor and model apart.** That needs a reading test with the owner. I checked that
  every name has its word and one look; I did not test comprehension.
- **Screen readers** (VoiceOver, NVDA): the single live region, the `dl` in a table cell, the inline Session / Seat words
  and the message buttons are read from the DOM, not heard.
- **Firefox and Safari.** Only Chromium; `:has()`, container queries and the default focus colour were not checked elsewhere.
- **Real browser zoom, a physical phone, the on-screen keyboard.** 200% text was tested as root `font-size: 200%`.
- **The `:active` state of a native `select`** (headless Chromium does not report it; the rule exists at `:363`) and the
  `noscript` note on screen (Chromium hides it when scripting is off by emulation).
- **Forced-colours mode, Lighthouse, field Web Vitals.** Not run, no number claimed.
- **Hallmark's render tier and finish review** (needs `puppeteer-core`, not installed by rule).
- **The claude.ai artifact named in r3-1 choice 8**, which I cannot reach. Data checked against `r3-1-mockup.html`.
- **The designer's own scripts and logs** (`round2-matrix.js` and the others in `r3-1-final-evidence/`). I did not rerun
  them; my results match their reported numbers where they overlap (613 boxes, 4.94 / 5.44, 2,732 stops).
- **The glyph shape of the zero** in finding 3: I measured `font-variant-numeric`, not pixels.
