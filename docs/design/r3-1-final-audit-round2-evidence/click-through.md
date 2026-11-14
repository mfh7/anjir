# Round-2 audit: recorded results

Playwright Chromium (MCP), page served by `python3 -m http.server 8793 --bind 127.0.0.1 --directory docs/design`,
Tailwind CDN and Google Fonts reachable unless noted. Scripts in this folder, run with `browser_run_code_unsafe`
(filename = the script). Values below are copied from the returned JSON.

## audit-1-tab-focus.js

Tab path at 1280 px, full state (column, element, position):
skip @16,8 · TOP scheme radio @681,58 · TOP filters @772,37 and @978,37 · RAIL floor link @57,383 · RAIL message rows
@66,540 and @66,640 · MAIN strip cells @442..1068,123 · MAIN room summaries @442..963,371..681 · MAIN slice @496,1010 ·
MAIN Clear slice @664,1012 · FOOT study summary @40,1946. Left column, then right column: holds.

Competence in error (`?state=error&target=competence`): same path, then **COMP(left) "Retry Competence" @57,860 after
MAIN "Clear slice" @664,1012**, then FOOT.

Timeout (`?connection=timeout`): skip · scheme · RAIL Retry Needs you @57,295 · RAIL Retry Unanswered @57,495 · MAIN
Retry Projects @458,235 · MAIN Retry Floor @458,414 · MAIN Retry Recent seat runs @458,593 · **COMP(left) Retry
Competence @57,695** · FOOT.

Focus after keyboard Enter on each region's Retry (during load / after restore, light):

| Region | Focused | Outline |
| --- | --- | --- |
| projects | `nav[data-region]`, `:focus-visible` true | solid 2px `--ring`, offset −3px |
| floor, messages, runs, competence | their `h2` | solid 2px `--ring`, offset 2px |
| **needs** | `h2#h-need` | **`auto 1px rgb(16, 16, 16)`: the browser default, not `--ring`** |

Same in dark (audit-5): `h-need auto 1px rgb(16, 16, 16)`; ratio 1.08:1 on the dark card
(`contrast-check-output.txt`); `retry-needs-after-focus-dark.png`, `needs-head-focus-dark-crop.png`. Skip link target
`main`: also `auto 1px rgb(16, 16, 16)`.

Mouse click on Retry Floor: focus `h-floor`, `:focus-visible` false, no ring.

"Show agent-orchestrator on the floor" with the Floor in error (`?state=error&target=floor`): hash becomes `#p-ao`,
scroll 0 → 0, focus on `BODY`, target `#p-ao` not visible. The same click on the strip cell `#p-ao` focuses
`h-floor` (the designed fallback).

Console: no errors; one warning, Tailwind's "cdn.tailwindcss.com should not be used in production".

## audit-2-contrast.js, audit-3-contrast-check.py

Rendered walk of every visible text node, 9 states × 2 schemes, every disclosure and message open, plus hover on 12
control types. 0 pairs under their bar. Lowest light: 4.94 (`#0365AF` on `#D8EBFB`, id on the seated desk), 4.98 (id
on desk), 5.27 (refused chip), reading 4.98 at 72 px. Lowest dark: 5.44 (`#9DA2A8` on `#142E43`), 5.53, 5.70.
Token readback (both schemes) equals every hex in `DESIGN.md` Tokens. Non-text pairs and the lowest text pairs rerun
through Anti Slop's `contrast-check.py`: `contrast-check-output.txt`.

## audit-4-layout.js

- Document overflow with `overflow-x: clip` removed, all open, both filters on, 320/360/414/600/768/1024/1152/1280/
  1440/1920 px, both schemes: 0 px everywhere.
- Clipped content (element leaving the padding box of a clipping ancestor), 100% and 200% root text, 320/360/768/
  1280/1920 px, states full/error/timeout/loading: only the visually hidden `thead` of the restacked runs table
  (intended). `360-text200-light.png`, `1280-text200-light.png`.
- Targets under 44 px at 360 (with `::after` hit boxes): none.
- Cursor: every enabled `a`, `button`, `summary`, `select`, `label`, radio = pointer; disabled filter = not-allowed;
  text input = text.
- Hover cue besides colour: underline or inset edge on all 11 control types; the checked scheme segment does not
  change (it is the current choice); unchecked segment: underline.
- Active: inset edge or 1px press on all types; select `:active` not observable in headless Chromium (rule present in
  CSS, `r3-1-final.html:356`).
- CDN blocked: `window.tailwind` undefined, 0 of 566 element boxes differ. `1280-no-tailwind-light.png`.
- Plex Mono only on ids, hashes, strip counts, the reading, model names and scores. Loaded faces: Plex Mono 400,
  Plex Sans 400/500/600.
- Reduced motion: every transition 0 s.

## audit-5-click-through.js

| Control | Result |
| --- | --- |
| Scheme Dark | `data-theme=dark`, localStorage `dark`, URL `?scheme=dark`; kept after reload |
| Scheme System | `data-theme` removed, localStorage cleared, URL clean; follows emulated OS dark (body `oklch(0.17 0.008 250)`) |
| Show dead | pressed, label fixed "Show dead over 7 d 14", rooms "5 dead listed below", 3 archive notes, unplaced line "Also over 7 days: 6 dead sessions …", note "0 dead sessions", URL `dead=1`, announced; off reverses |
| Show messages | "31 older counted below", archive row shown, URL `old=1` |
| Message row | Enter: expanded, 71 px; Space: collapsed, 44 px |
| Strip "5 more projects" | opens `#p-more`, hash set |
| Room summary | toggles |
| Floor link | `#p-ao`, room at top 24 px |
| Slice "zz" / Clear | table hidden, "No runs in slice "zz".", URL `slice=zz`; Clear: 5 rows, focus `#slice`, URL cleared |
| Data state loading / empty / error | six regions each say what they load, what fills them, or which operation failed after 10 s; `aria-busy` on load; filters disabled with "…" (load/error) or 0 (empty); Needs you empty `data-waiting=false`, reading in `--foreground-2` |
| Disconnected | line "Last snapshot at event 7821", banner text, announced through `#announce`; banner has no role or live attribute |
| No token / Wrong token | "Nothing read yet", reason banner, 0 Retry buttons |
| Timeout | 6 Retry; one Retry: "1 of 6 panels read; the rest wait for the ledger", banner kept, 5 errors; all six: Live, banner hidden, 0 errors, filters enabled, URL clean |
| Floor error, connection live | top line "Live at event 7821, read 12 s ago" while the Floor says "GET /v1/status did not answer within 10 s" |
| Scripting off (new context) | message rows still `button`s, visible, `pointer-events: none`, `aria-expanded="false"`; scheme, filters, slice, study controls hidden; `360-no-js-light.png` |
