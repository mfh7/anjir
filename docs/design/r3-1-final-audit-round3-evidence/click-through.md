# Round-3 audit: click-through and measurement log

Playwright Chromium (MCP), page served from `127.0.0.1:8811` (`python3 -m http.server`, `docs/design`). Scripts in this
folder; each result below is what the script returned. `r3-1-final.html` md5 not recorded; the page was not edited.
Fonts and CDN: blocked in `audit-1` (speed), loaded in every other script. Anti Slop v3.2.25.

## audit-1-matrix.js: Tab walk, every data and connection state
46 states (full; loading, empty, error x {all, each of 6 regions} x {live, disconnected}; no-token, wrong-token,
timeout) x 1280 and 360 px x light and dark = 4 runs, 184 walks, 2,656 stops. Bar: stops run skip, top panel,
rail top to bottom, main top to bottom, footer (one column at 360: never up the page); every stop `:focus-visible`,
solid outline >= 2px. Result: 0 order breaks, 0 ring failures in all four runs.
`audit-10-gaps.js` adds the 47th state (disconnected, full) at 1280 and 360, both schemes: 19 stops each, 0 breaks.
`audit-7-widths-focus.js`: 768, 1024, 1151, 1152 px x 2 schemes x 8 states = 64 walks, 768 stops, 0 breaks (the radio
inputs are 1px and absolutely placed, so their label is measured).

## audit-2-behaviour.js
- Retry by keyboard (Enter), each of 6 regions, light and dark: focus on the region head (the `nav` for Projects),
  `:focus-visible` true, solid 2px ring during the load and after; offsets 2px (heads), -3px (nav). 24/24.
  After a mouse click on Retry Unanswered: focus on `h-msg`, `:focus-visible` false, no ring (browser behaviour).
- Links into the Floor (Needs you link, strip cells "agent-orchestrator" and "5 more projects"), Floor full / loading /
  empty / error: full = scrolls 0 to 659 and opens the room; the other three = focus `h-floor`, scroll 0 to 298 / 337.5.
  12/12 do something.
- Top line: full "Live at event 7821, read 12 s ago"; Floor error "...; 1 of 6 panels failed to read"; all error
  "...; 6 of 6 panels failed to read"; Floor loading no suffix; disconnected "Last snapshot at event 7821" (+ suffix when
  a panel failed) with banner "Event stream lost. Values below are the last snapshot, event 7821; reconnecting every 5 s.";
  timeout / no-token / wrong-token "Nothing read yet" with their banners. Timeout, Retry one by one: "1 of 6 ... 5 of 6
  panels read", banner kept, Retry buttons 5,4,3,2,1; after the sixth: Live, banner hidden, 0 Retry buttons.
- Filters: off "Hidden by the 7-day cutoff: 14 dead sessions, 31 unanswered messages."; both on "0 ..., 0 ...", room notes "5 / 1 / 2 dead
  listed below", unplaced line, URL `dead=1&old=1`; dead off again restores 14; with the Floor in error the dead toggle is
  disabled with "…"; with everything empty both toggles are disabled with 0. 14 = 5 + 1 + 2 + 6.
- Scheme: Dark sets `data-theme`, localStorage and `?scheme=dark`; System clears all three. Slice "zz": empty result,
  echo `"zz"`, URL `?slice=zz`; Clear slice: 5 rows, focus on the input, button disabled, URL clean. Slice "r3": 5 rows.
  Message rows: 44 px closed; Enter expands (71 and 92 px), Space collapses. "5 more projects" cell opens its room.
  Study controls change URL and regions. Console: no errors.

## audit-3-contrast.js: rendered text and non-text contrast
8 states x 2 schemes, everything open, canvas readback (the browser's own OKLCH conversion).
- Text: 26 distinct pairs per scheme, 0 below 4.5:1 (0 below 3:1 for the 48 to 72 px reading). Lowest light 4.94
  (#0365AF on #D8EBFB, the id on the seated desk), then 4.98, 4.98, 5.27; lowest dark 5.44 (#9DA2A8 on #142E43), 5.53, 5.70.
- Anti Slop `contrast-check.py`, same pairs: 4.94, 4.98, 5.44, 5.27 all PASS (see `contrast-check-output.txt`).
- Control edges: light lowest 4.38 (select on page ground), 4.66; dark lowest 4.49. Focus ring: lowest 3.24 is the skip
  link's ring measured against the link's own amber fill (the ring is drawn outside the link, so this is a measuring
  artefact), then 4.17 (`main` on the seam colour), 5.01 on the amber strip cell. Dark ring 7.41 and up.
  The two "below 3:1" rows the script printed in dark are the same skip-link artefact and the pressed toggle's dark-ink
  edge on its own amber fill (the boundary there is the amber fill against the panel, 10.00:1 per the designer's table).

## audit-4-layout.js, audit-10-gaps.js
- Document overflow with `overflow-x: clip` removed and everything open: 0 px at 320, 360, 390, 768, 1024, 1151,
  1152, 1280, 1920 x 2 schemes x 3 states; 0 px at 200% text (320, 360, 768, 1280, 1920 x 2 schemes x 6 states).
- Clipped content (every text or control element against its clipping ancestor): none at 100% or 200% text.
- Targets at 360 px (including the `::after` extension): none under 44 x 44.
- Cursor: pointer on every enabled link, button, summary, select, label, radio; `not-allowed` on the disabled Clear slice
  (dashed edge). The text input keeps the text cursor.
- Hover / active, light: `#t-dead`, `#slice-clear`, Needs you link: fill + underline, 1px press and inset top edge on
  active; strip cell, room summary, message row: fill + underline on the name, inset top edge on active; `#slice`, the
  three selects: 2px inset bottom edge on hover; study summary: underline. Hover on an unchecked scheme segment: fill +
  underline (the checked segment shows no hover change by design).
- Reduced motion: no element computes a transition or animation (0 elements).
- Below 72rem Competence is 1,106 to 1,172 px tall and the project strip starts 1,802 to 2,123 px down the page.
- At 1280 the rail is 1,764 px tall, the main column's content 1,394: 371 px of empty card under the last run row
  (391 px at 1440 and 1920; 1 px at 1152).

## audit-5-cdn-shots.js, audit-6-names-tokens.js, audit-8-misc.js, audit-9-repro.js
- No-CDN: `window.tailwind` "object" with the CDN, "undefined" without; 0 of 613 element boxes differ at 1280 and 360.
  Plex Sans 400/500/600 and Plex Mono 400 loaded.
- Tokens: all 20 tokens x 2 schemes read back through a canvas equal the hex in `DESIGN.md` (0 differences).
- Names: 43 session / seat / actor / model names in `main`, 43 with their word (Session, Seat or seat, Actor, Model),
  0 without. One look per kind: session `IBM Plex Mono 400` `oklch(0.5 0.14 250)` (9); seat `IBM Plex Sans 500` ink (10);
  actor `IBM Plex Sans 500` ink (8); model `IBM Plex Mono 400` ink (16).
- Mono text by class: `.id`, `.hash`, `.m`, `.score`, `.reading`, strip figures. None in the footer.
  `font-variant-numeric`: `.m`, `.score`, `.reading` "tabular-nums slashed-zero"; `.id`, `.hash` "normal"; `.cell dd`
  "tabular-nums" (DESIGN.md says mono figures also slashed-zero).
- Document: `lang="en"`, unique title, viewport without zoom limits, 1 `h1`, `h2` below it, header / nav / main / footer,
  every `#hash` link resolves, `aria-controls` only on the two toggles (both resolve), one live region (`#announce`),
  banner has no role or aria-live, 0 images / media.
- Scripting off: `no-js` class stays, 0 message buttons, 2 `p.msg` shown in full, controls and filter note hidden,
  tab stops are the skip link, the Needs you link, strip cells and room summaries.
- System scheme follows the OS (emulated light and dark); a pinned Dark survives a reload (localStorage).
- Reading colour: amber (`oklch(0.54 0.14 70)`) only in the full state; empty, loading, error show no amber reading and
  no pending chip. Skip link lands on `main` with a solid 2px ring at -3px. Caret `oklch(0.19 0.01 60)` = ink.
- Scheme radios: ArrowRight moves Light to Dark and applies it.
- Console errors on a real load (CDN and fonts reachable): none; one Tailwind CDN "should not be used in production" warning.

## sloplint
`node scripts/sloplint.mjs docs/design/r3-1-final.html --scope app --genre modern-minimal` from the Hallmark directory:
`0 FAIL, 0 WARN, 4 DISMISSED` (output in `sloplint.txt`). Render tier not run (no `puppeteer-core`).

## Screenshots (real fonts and CDN)
`1280-light-full.png`, `1280-dark-full.png`, `360-light-full.png`, `360-dark-full.png`, `768-light-full.png`,
`1280-light-error-all.png`, `360-light-error-all.png`, `1280-dark-timeout.png`, `1280-light-loading-all.png`,
`1280-dark-empty-all.png`, `1280-light-filters-on.png`, `1280-dark-disconnected-comp-error.png`, `360-no-js-light.png`,
`focus-dark-top.png`, `focus-dark-strip-cell.png`, `focus-light-needs-head-after-retry.png`.
