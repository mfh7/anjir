# Click-through log, r3-1-final.html (auditor's own run)

Playwright Chromium (MCP `playwright`), page served by `python3 -m http.server 8742` from `docs/design/`, Tailwind
CDN reachable unless noted. Results as returned by the scripts, condensed.

## Controls

| Control | What happened | Verdict |
| --- | --- | --- |
| Scheme Dark / Light / System | `data-theme` dark / light / removed; URL `?scheme=dark` / `?scheme=light` / cleared; localStorage `dark` / `light` / removed | works |
| Scheme labels, cursor | `System`, `Light`, `Dark` labels compute `cursor: default`; only the 1px invisible radios compute `pointer` | **fail R-39** |
| Show dead over 7 d | `aria-pressed` true, label unchanged "Show dead over 7 d 14", 4 archive notes shown, room notes "5/1/2/6 dead listed below", note "0 dead sessions", URL `?dead=1`; off reverses, URL cleared | works |
| Show messages over 7 d | archive note shown, "31 older counted below", note "0 unanswered messages"; off reverses | works |
| Message row | 44 px closed; click opens, 92 px wrapped; `lang="id"` span present | works |
| Strip "5 more projects" | `#p-more` opens, hash `#p-more` | works |
| Strip link with Floor in error | default prevented, focus to `#h-floor`, hash unchanged | works |
| Slice "zz" | table hidden, "No runs in slice "zz". The five runs ...", URL `?slice=zz` | works |
| Clear slice | 5 rows, focus on `#slice`, URL cleared; "r3" keeps 5 | works |
| Data state Error, every region | 6 error boxes, 6 Retry buttons named "Retry Needs you" ... "Retry Competence"; both filters disabled, count "…", note "count unavailable until the read completes"; Needs you `data-waiting="false"` | works |
| Retry Projects (keyboard Enter) | region goes `aria-busy="true"`, focus moves to `#h-proj`, which is `.sr-only` (1x1 px, `clip-path: inset(50%)`), `:focus-visible` true but nothing visible; after restore focus stays there. Screenshots `retry-projects-loading-focus-light.png`, `retry-projects-after-light.png` | **fail R-32** |
| Retry the other five | all restored; filters enabled, counts 14 / 31, Data state back to Full, `state` gone from URL, announce "Actor evidence loaded." | works |
| Data state Empty | Needs you neutral (`data-waiting="false"`, reading colour foreground-2), dead count 0, filters disabled | works |
| Data state Loading | `aria-busy="true"` on all 6 regions, 6 skeletons `aria-hidden`, "Loading sessions from the ledger.", announce "6 of 6 panels loading." | works |
| Connection Disconnected | banner "Disconnected. Event stream lost at 01:14:07 ...", line "Last snapshot at event 7821", data kept | works |
| Connection No token / Wrong token | banner, "Nothing read yet", 6 reasons, 0 Retry | works |
| Connection Timeout | banner, 6 errors, 6 Retry | works |
| Timeout, then one Retry | connection select returns to Live, banner gone, line "Live at event 7821, read 12 s ago", the other 5 regions still in error, their text now "GET /v1/status did not answer within 10 s" | works as coded; inconsistent state (finding 9) |
| Console | no errors; Tailwind "should not be used in production" warning only (the one ERR_FAILED is the auditor's own CDN block) | pass |

## Keyboard (Tab from page top, `?scheme=light`, study controls open)

1280 px, with document position of each stop: skip @16,8; scheme radio @651,38; dead filter @772,37; messages filter
@978,37; **Needs you link @840,378; message rows @849,536 and @849,636; then back up-left to strip cells @41..667,123**;
room summaries @41..562,374..684; slice @95,989; Clear slice @263,991; study summary @40,1436; three selects @1513.
Every stop computes a 2px solid outline.

360 px: same DOM order, which matches the single-column visual order.

## Layout

- Horizontal overflow with `overflow-x: clip` removed, every `details` open, both filters on: 0 px at 320, 360, 600,
  768, 1024, 1440, 1920 in light and dark.
- 200% text (root `font-size: 200%`) at 360 px: document overflow 0 px, but the filter buttons end at x=373 and x=437
  against a surface edge at x=329; `.surface { overflow: hidden }` clips them. Screenshot `360-text200-light.png`.
- Targets at 360 px (every `a[href]`, `button`, `summary`, `select`, `input`, scheme label, `::after` counted): none
  under 44 px.

## Tailwind CDN blocked

`window.tailwind` undefined; competence rows fall back to `display: block` (name above score, chip below), the Needs
you link loses its 16 px top margin, the filter group loses its gap. Screenshot `1280-no-tailwind-light.png`.
