# Click-through log, r3-1-final.html

## Round 3 (after the third Anti Slop audit and the owner's decisions, 2026-11-04)

Server: `docs/design` on `127.0.0.1:8762`, every response `Cache-Control: no-store` (Python `http.server`, started
inline, no file). Scripts in this folder, run with Playwright MCP `browser_run_code_unsafe` (filename = the script).

### round3-matrix.js (Tab order, focus, every control does something)

Job from the tab's hash. 47 states each run (full; loading, empty, error × all and each of 6 regions, under Live and
Disconnected; No token, Wrong token, Timeout). Fonts and CDN blocked for speed.

| Job | Walks | Stops | Order breaks | Ring fails | Prog. checks / fails | Activations / no effect |
| --- | --- | --- | --- | --- | --- | --- |
| light, live, 1280+360, 100% (rerun after the last edit) | 44 | 732 | 0 | 0 | 284 / 0 | 546 / 0 |
| dark, all conns, 1280+360, 100% | 94 | 1,494 | 0 | 0 | 598 / 0 | 1,125 / 0 |
| light, other conns, 1280+360, 100% | 50 | 762 | 0 | 0 | 314 / 0 | 579 / 0 |
| light, all conns, 768+1024+1440, 100% | 141 | 2,241 | 0 | 0 | 897 / 0 | not run |
| dark, all conns, 768+1024+1440, 100% | 141 | 2,241 | 0 | 0 | 897 / 0 | not run |
| light, all conns, 1280+360, 200% text | 94 | 1,494 | 0 | 0 | 598 / 0 | not run |

Total 564 walks, 8,964 stops, 3,588 programmatic focus checks, 2,250 activations, 0 failures. Activations include the
three weighting radios (each changes URL, weights line and, for Urgent and Thrifty, the scores) and the ledger
summary. All runs but the first came before the last CSS-only edits (score cells wrap, restacked captions are blocks,
table cap, line measure) and the ledger-column removal; none of those adds, removes or moves a control.
Sample, 1280 full: skip, Light, two filters, Needs you link, two message rows, five strip cells, five room summaries,
slice, Balanced, ledger summary, Study controls. Timeout at 1280: Retry Needs you @57,295, Unanswered @57,495, then
Projects @458,235, Floor @458,414, runs @458,593, Competence @458,772.

### round3-checks.js (real fonts and Tailwind, asserted loaded)

Final run after the last edit of the page:

- realAssets: Tailwind object, Plex Mono and Plex Sans loaded.
- Layout: 208 runs, 0 bad (overflow, clipping, scroll overflow in clipping boxes).
- Targets under 44 px at 360: none.
- Rail: 1280 × 900 and 1440 × 900 scrolled 1,200: sticky, top 0 (615 px tall; 717 with old messages); 1280 × 600:
  static (taller than the window); 1024: static (one column). Runs panel: 0 px under the table.
- Competence values per weighting as in the notes; click on Urgent: URL `?scheme=light&profile=urgent`, live region
  "Competence scores, Urgent weighting: time 0.4, cost 0.1."; restacked at 360.
- Top line in six states as in the notes; all error: "Live at event 7821; 6 of 6 panels failed to read".
- Zero: 0 mono elements with a 0 lacking `slashed-zero`; glyph pixels equal with and without (dotted zero).
- No CDN: 0 of 613 boxes differ.
- Contrast: 25 pairs per scheme, 0 below the bar; lowest 4.94 light, 5.44 dark.
- Reduced motion: 0 elements with a transition.

Earlier runs of this script in the same round found, and led to fixes of: "not yet competent" not wrapping at 200%
(surface scroll width 99 px over at 320), collapsed captions in restacked tables, and a 2 px chip overflow in the
ledger rows at 320 / 200% that only showed with the real fonts. The very first run measured with the matrix's font
and CDN block still on the tab (routes outlive a script); its numbers were discarded and the script now clears the
routes and asserts the assets.

Scripting off (separate context, 360): weighting control hidden, "Balanced weighting: time 0.25, cost 0.25", Balanced
scores, ledger disclosure present, 0 message buttons, rail not sticky. Console with the real assets: 0 errors.

## Round 2 (after the second Anti Slop audit, 2026-11-04)

Server: `docs/design` on `127.0.0.1:8761`, every response `Cache-Control: no-store`. All runs below are after the
last edit of the page. Scripts in this folder, run with Playwright MCP `browser_run_code_unsafe`.

### `round2-matrix.js`, every data and connection state

Four runs (job read from the tab's hash): Light and Dark × {Live} and {Disconnected, No token, Wrong token, Timeout}.
States: full; loading, empty, error × {all regions, projects, floor, needs, messages, runs, competence}, under Live and
Disconnected (22 each); No token, Wrong token, Timeout (1 each, every region fails). Tab and focus at 1280 and 360 px;
activations at 1280 px. Fonts and CDN blocked in this script only.

| Run | States | Tab walks | Stops | Out of order | Ring failures | Programmatic checks | Failures | Activations | No effect |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| light, live | 22 | 44 | 668 | 0 | 0 | 284 | 0 | 466 | 0 |
| dark, live | 22 | 44 | 668 | 0 | 0 | 284 | 0 | 466 | 0 |
| light, disconnected + blocked | 25 | 50 | 698 | 0 | 0 | 314 | 0 | 499 | 0 |
| dark, disconnected + blocked | 25 | 50 | 698 | 0 | 0 | 314 | 0 | 499 | 0 |
| **total** | **94** | **188** | **2,732** | **0** | **0** | **1,196** | **0** | **1,930** | **0** |

Sample Tab paths (name @x,y, ring contrast on its ground), light:

- Timeout, 1280: skip @16,8 5.56; Light @664,38; Retry Needs you @57,295; Retry Unanswered @57,495; Retry Competence
  @57,695; Retry Projects @458,235; Retry Floor @458,414; Retry Recent seat runs @458,593; Study controls @40,831;
  all rings 5.92 except skip and study 5.56. Left column, then right column (the audit's path went right, then back
  to Competence @57,695).
- Competence error, 1280: … message rows @66,580 / @66,702; Retry Competence @57,922; strip @442..1068,163; rooms;
  slice @497,1053; Study controls @40,1640.
- Full, 360: skip; Light @107,111; filters @33,158 / @33,206; floor link @33,550; messages @42,752 / @42,874; strip
  @2124..2462; rooms @2668..3843; slice @72,4112; Study controls @16,5456. Every stop at or below the previous (two strip cells share a row, left first).
- Dark: same paths; rings 10.00 on panels, 8.05 on the amber strip cell, 10.79 skip and study.

### `round2-shots.js`, round-2 findings with the real fonts

| Finding | Result |
| --- | --- |
| 2 | Retry Needs you by keyboard → `H2#h-need`, `:focus-visible` true, `solid 2px oklch(0.5 0.14 70) 2px` light, `oklch(0.82 0.15 80)` dark. Skip link → `MAIN#main`, same ring at −3px, both schemes. `r2-needs-head-focus-*.png`, `r2-skip-target-focus-*.png` |
| 3 | Floor error / loading / empty (dark): Needs you link by keyboard → `H2#h-floor` with the ring, scroll 0 → 298, hash unchanged. `r2-needs-link-floor-error-dark.png` |
| 4 | floor error: "Live at event 7821, read 12 s ago; 1 of 6 panels failed to read"; all error: "… 6 of 6 …"; disconnected + floor error: "Last snapshot at event 7821; 1 of 6 panels failed to read"; floor loading: no suffix; after Retry Floor: "Live at event 7821, read 12 s ago". `r2-top-line-floor-error-light.png` |
| 5, 8 | "Session claude-2cf7db84 asked seat spec-reviewer in agent-orchestrator."; "Seat project-manager to seat spec-reviewer"; "Session claude-f5529923 to seat project-manager stale"; desks "Seat project-manager / Session claude-1c882dd6 / Model claude-opus-5-5 / Seen 10 h ago". Session ids: one style, `.id`, IBM Plex Mono, `oklch(0.5 0.14 250)`. Seat names weight 500 ("none" 400). Names with no word before them: none. `r2-inbox-labels-360-*.png`, `r2-desk-labels-1280-light.png` |
| 6 | Scripting off: both message rows `P`, no `aria-expanded`, `tabIndex` −1, `white-space: normal`; 0 buttons in the trail. `r2-360-no-js-messages-light.png`, `360-no-js-light.png` |
| 1 | `r2-1280-comp-error-light.png` (Competence error in the rail), `r2-1280-timeout-light.png` |

### The earlier scripts, rerun

- `layout-check.js`: 0 px overflow and no clipped content at 320 to 1920 px, 100% and 200% text, both schemes, and at
  200% in the error, empty, loading, timeout and disconnected states; no target under 44 px at 360.
- `render-check.js`: CDN blocked, 0 of 613 boxes differ; text contrast 25 pairs per scheme, none under its bar, lowest
  4.94 light, 5.44 dark; screenshots retaken.
- `click-through.js`: every result in the tables below holds, with the new markup. Its "outline offset" row lists
  `button.btn` as 0px because the last `.btn` it focuses is the disabled Clear slice, which takes no focus; enabled
  buttons compute 2px (the matrix checked every focused one).
- Reduced motion (emulated, dark): no element computes a transition longer than 0 s.
- `sloplint.txt`: 0 FAIL, 0 WARN, 4 DISMISSED.

## Final pass after the Anti Slop final audit (round 1), 2026-11-04

Playwright Chromium (MCP `playwright`), page served by `python3 -m http.server 8761 --bind 127.0.0.1 --directory
docs/design`, Tailwind CDN reachable unless noted. Scripts in this folder, run with `browser_run_code_unsafe`:
`click-through.js` (controls, states, audit reproductions), `layout-check.js` (Tab path at 360, overflow, clipped
content at 100% and 200% text, targets), `render-check.js` (screenshots, no-CDN comparison, rendered text contrast).
Results below are condensed from what the scripts returned; quoted strings are verbatim.

## Each final-audit finding, reproduced

| # | Reproduction | Before (audit) | Now |
| --- | --- | --- | --- |
| 1 | computed `cursor` of the three scheme labels | `default` x3 | `System:pointer`, `Light:pointer`, `Dark:pointer` |
| 2 | `?state=error`, focus "Retry Projects", Enter | focus on `#h-proj` (1x1 px, `.sr-only`), no ring | focus on `nav[data-region=projects]`, 797x197 px, `:focus-visible` true, outline `solid 2px` ring colour, offset −3px, during load (`aria-busy` true) and after (`aria-busy` false); `retry-projects-loading-focus-light.png`, `retry-projects-after-light.png` show the ring |
| 3 | 200% text (root `font-size: 200%`), 360 px, clipped-content check | toggles end at x=373 / 437, surface edge 329, clipped | no element leaves the padding box of any clipping ancestor at 320, 360, 768, 1280, 1920 px in both schemes, nor in the error, empty, loading, timeout and disconnected states at 360; `360-text200-light.png` |
| 4 | hover each study select and the slice input | colour only | `box-shadow: inset 0 -2px 0` in `--input` on all four, plus the fill; `select-hover-light.png` |
| 5 | Tab from the top at 1280 px | rail (x=840) before strip (x=41) | skip @16,8; scheme @681,58; filters @772 and @978,37; **rail first, left column**: floor link @57,383, messages @66,540 and @66,640; then strip @442..1068,123; rooms @442..963,371..681; slice @496,1010; Clear slice @664,1012; study controls @40,1478 and three selects @1555. Left column top to bottom, then right column top to bottom |
| 5 | Tab at 360 px | same DOM order | 20 stops, every stop at or below the previous one (`tab_360_monotonic_y: true`): skip, scheme, two filters, floor link, two messages, five strip cells, five rooms, slice, Clear slice, study controls |
| 6a | second message meta | "6 d ago, not seen" | "anjir, 6 d ago" (source gives only the stale tag) |
| 6b | dead filter on | "6 dead sessions across these projects" inside "5 more projects" | room notes "5 / 1 / 2 dead listed below"; Floor foot "Also over 7 days: 6 dead sessions the example does not place in a project; their ids are not in this example."; off: "Also hidden: 6 dead sessions the example does not place in a project."; the "5 more projects" room carries no dead count; 5 + 1 + 2 + 6 = 14 |
| 6c | Connection Disconnected | "lost at 01:14:07" | "Event stream lost. Values below are the last snapshot, event 7821; reconnecting every 5 s." |
| 7 | `?connection=timeout`, Retry Floor only | connection back to Live, banner gone, five regions still failing | connection stays `timeout`, banner stays, line "1 of 6 panels read; the rest wait for the ledger", five errors still read "The ledger did not answer within 10 s"; `timeout-one-retry-light.png`. After the other five Retry: connection Live, banner hidden, line "Live at event 7821, read 12 s ago", 0 errors, URL `?scheme=light` |
| 8a | `caret-color`, `::selection` | amber | caret computes to the ink (`oklch(0.19 0.01 60)`); selection is `--card` on `--foreground` |
| 8b | elements in the footer whose font is Plex Mono | parameter names and file name | none |
| 8c | outline offset of every focusable inside the surface | notes said −3px for everything | `a.cell`, `summary`, the Projects `nav`: −3px; `button.btn`, `a.btn`, `button.msg`, `input`: +2px (they sit inside panel padding, nothing paints over them) |
| 8d | rendered token hexes (canvas readback, both schemes) | `DESIGN.md` #0465AF, #FFDFDC | rendered #0365AF, #FFE0DC; `DESIGN.md` now gives these; every other token matches |
| 9 | CDN blocked by route, element boxes compared | rows lost `flex`, margins and gaps | `window.tailwind` undefined, **0 of 413 element boxes differ** from the CDN render; `1280-no-tailwind-light.png`; no Tailwind utility class is left in the markup (count 0) |
| 10 | third-party loads | Fonts + CDN | unchanged by design (the brief asks for the CDN); both non-blocking, and the page no longer depends on the CDN for layout (row 9) |
| 11 | live regions after Disconnected | `role="alert"` banner + polite `#announce` | one live region (`#announce`); it reads "Disconnected. Event stream lost. Values below are the last snapshot, event 7821; reconnecting every 5 s. All panels current."; back to Live: "All panels current." |
| 12 | competence scores | derived silently | footer: "The competence scores 91, 82 and 0 are the bar widths of that example, which shows no numbers." |
| 13 | message rows | `details` with no body | `button` with `aria-expanded` and `aria-controls` on its text: 44 px closed, Enter → `true`, 92 px, wrapped; Space → `false`, 44 px; `lang="id"` kept. No JS: full text shown, caret hidden, no pointer events |

## Every other control

| Control | Result |
| --- | --- |
| Scheme Dark / Light / System | `data-theme` dark / light / removed; URL `?scheme=dark` / `?scheme=light` / cleared; localStorage `dark` / `light` / removed |
| Show messages over 7 d | archive note shown, "31 older counted below", note "… 14 dead sessions, 0 unanswered messages."; off reverses |
| Strip "5 more projects" | `#p-more` opens, hash `#p-more` |
| Strip link with the Floor in error | default prevented, focus `#h-floor`, hash unchanged |
| Slice "zz" / Clear slice | table hidden, "No runs in slice "zz". The five runs in this example are all in slice r3. Clear the slice to see them.", URL `?slice=zz`; Clear: 5 rows, focus `#slice`, URL cleared |
| Data state Loading | 6 regions `aria-busy="true"`, six "Loading … from the ledger." lines, Needs you `data-waiting="false"`, dead count "…", filters disabled |
| Data state Empty | six empty texts, Needs you "0 waiting" neutral, dead count 0, filters disabled |
| Data state Error | six "Could not read …" with operation and 10 s, six named Retry buttons |
| No token / Wrong token | banner, line "Nothing read yet", no Retry, "Not loaded: the link has no access token." / "… rejected (401)." |
| Reduced motion | `transition-duration: 0s` on `.btn`, `.cell`, `.msg`, `.caret` |
| Scripting off | `no-js` class kept, scheme, filters and study controls hidden, message text wrapped in full, `noscript` note present; `360-no-js-light.png` |
| Console | 0 errors; Tailwind's own "should not be used in production" warning. The one `ERR_FAILED` is this run's own CDN block; the canvas readback warning is the contrast script's |

## Layout

- Document overflow with `overflow-x: clip` removed, every `details` open, both filters on, messages expanded: 0 px at
  320, 360, 600, 768, 1024, 1152, 1280, 1440, 1920 in light and dark.
- Clipped content (the check the audit asked for): every element whose box leaves the padding box of its nearest
  clipping ancestor, plus `scrollWidth > clientWidth` on clipping elements. Exempt by name: `.sr-only`, the scheme
  `legend`, meters, skeletons, the hidden table head below 40rem, and a collapsed message line (its ellipsis is the
  design; the row expands). Result: none at 100% text at all nine widths, none at 200% text at 320, 360, 768, 1280 and
  1920 in both schemes.
- Two clips this check found on the way and fixed: at 200% text and 320 px the scheme segment was wider than the
  surface (it now wraps); at 200% text and 768 px the runs table was 5 px wider than the surface, and at 1280 and 1920
  px the wide room spanned two tracks where one fit. The table now restacks and the wide room spans by the region's
  own width in rem (container queries), so larger text triggers both.
- Targets at 360 px (every `a[href]`, `button`, `summary`, `select`, `input`, scheme label, `::after` counted): none
  under 44 px.

## Seat, actor and model labels (rerun 2026-11-04, after the owner's labelling note)

All three scripts rerun unchanged after the label edit, page served as above. Every result in the tables above held:
the same values came back for findings 1 to 13 and every other control, with two shifts that follow from the taller
Competence block in the left rail: the study controls now sit at y 1946 (1280 px) and 5427 (360 px), and the no-CDN
comparison covers 566 element boxes (was 413), **0 of 566 differ**. Tab at 360 px: 20 stops, `tab_360_monotonic_y:
true` (`layout-check.js`; the 360 px pass inside `click-through.js` returned no stops after the viewport switch, the
same script gap as before, so the 360 px Tab path is taken from `layout-check.js`). Layout sweep: 0 px overflow and no
clipped content at 100% (nine widths) and 200% text (five widths), both schemes, and in five states at 360 px; no
target under 44 px.

What the new labels read, rendered text (`innerText`, lines joined with " | "):

| Where | Result |
| --- | --- |
| Runs, four r3 develop rows | "Seat \| code-writer \| Actor \| code-writer-budget \| Model \| kenari/deepseek-v4-1-flash" |
| Runs, refused row | "Seat \| code-writer \| Actor \| no actor recorded \| Model \| gpt-5.6-terra"; Result "refused \| no actor for model" |
| Runs at 360 px | the cell spans the record's full width under the run and slice; its own Seat, Actor, Model labels replace the restacked column label (`labels-runs-row-360-light.png`, `labels-runs-refused-360-light.png`) |
| Competence meta | "4 of 10 actors, 10 ledger rows" |
| Competence blocks | code-writer-budget / kenari/deepseek-v4-1-flash (4 rows), code-writer-high / claude-sonnet-5-5 (2), code-writer-low / claude-haiku-5-5 (2), opus / claude-opus-5-5 (2); each block opens "Actor \| name \| Model \| model"; each row "stack, tier tier \| score or no score \| status \| declared x" |
| Competence foot | "The other 6 actors this install ships have no evidence in the ledger yet. Events synced 1 d ago with vps-dev:.anjir-hub." |
| Desks | seated: "Seat: project-manager \| claude-1c882dd6 \| Model: claude-opus-5-5 \| Seen 10 h ago"; the six others "No seat \| id \| Model: name \| Seen …" |
| States | Competence loading, empty and error hide the blocks, the meta and the foot (`data-full`); texts unchanged |

Screenshots added: `labels-runs-1280-light.png`, `labels-runs-1280-dark.png`, `labels-competence-1280-light.png`,
`labels-competence-1280-dark.png`, `labels-desks-1280-light.png`, `labels-runs-row-360-light.png`,
`labels-runs-refused-360-light.png`. The full-page and state screenshots listed above were retaken.
