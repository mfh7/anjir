# Contrast, r3-1-final.html (final pass, 2026-11-04)

Two measurements, both after the final-audit fixes.

1. **Tokens.** `python3 -I contrast.py` resolves every token from the page's `:root` blocks (OKLCH to sRGB by hand) and
   runs each pair through Anti Slop's `contrast-check.py`. Output below, unchanged from the run.
2. **Rendered.** `render-check.js` (Playwright, Chromium) walks every visible text node in 8 page states x 2 schemes,
   plus hover on 8 control types, and reads each colour and its nearest opaque ground back through a canvas, so the
   browser's own OKLCH conversion is used. Result: 25 distinct text pairs per scheme, **none under its bar**.
   Lowest light: 4.94 (`#0365AF` on `#D8EBFB`, the id on the seated desk, 14px); then 4.98 (the reading, 72px, large)
   and 4.98 (ids on desks). Lowest dark: 5.44 (`#9DA2A8` on `#142E43`, notes on the seated desk); then 5.53 and 5.70.

The browser renders two light tokens one unit away from the hand conversion: `--info` #0365AF (script #0465AF) and
`--destructive-soft` #FFE0DC (script #FFDFDC). `DESIGN.md` now gives the rendered values; the ratios move by at most
0.01 (info on info-soft 4.93 script, 4.94 rendered).

Pairs added by the final fixes, from the table below: the select and input hover edge is `--input` on `--secondary`
(4.01 light, 5.09 dark, non-text bar 3:1); text selection is `--card` on `--foreground` (17.74 light, 15.32 dark);
the Projects focus ring is `--ring` on `--card` (5.92 / 10.00).

## Token pairs (`contrast.py`)

| Token | Light | Dark |
| --- | --- | --- |
| background | #F5F3EF | #0D1013 |
| border | #D7D4CE | #2D3135 |
| border-strong | #A8A49E | #484E54 |
| card | #FCFAF7 | #15191C |
| destructive | #B02A2D | #F66D67 |
| destructive-soft | #FFDFDC (rendered #FFE0DC) | #2F1A18 |
| foreground | #17130F | #ECEFF2 |
| foreground-2 | #322D29 | #C3C8CC |
| info | #0465AF (rendered #0365AF) | #6EBCFC |
| info-soft | #D8EBFB | #142E43 |
| input | #75716A | #7B8187 |
| muted-foreground | #5A544F | #9DA2A8 |
| primary | #F0B135 | #F7B83D |
| primary-foreground | #1C0E00 | #1C0E00 |
| ring | #945000 | #F7B83D |
| secondary | #ECE9E4 | #06080B |
| success | #0F6A31 | #61CB7C |
| success-soft | #D8EFDC | #162519 |
| warning | #A15C00 | #F7B83D |
| warning-soft | #F7E6C3 | #38280A |

### Text, bar 4.5:1 (the reading is large text, bar 3:1)

| Pair | Light | Dark |
| --- | --- | --- |
| foreground on background | 16.67 | 16.53 |
| foreground on card | 17.74 | 15.32 |
| foreground on secondary | 15.26 | 17.37 |
| foreground-2 on card | 13.06 | 10.49 |
| foreground-2 on secondary | 11.24 | 11.89 |
| muted-foreground on background | 6.73 | 7.42 |
| muted-foreground on card | 7.16 | 6.88 |
| muted-foreground on secondary | 6.16 | 7.80 |
| muted-foreground on warning-soft | 6.06 | 5.53 |
| muted-foreground on info-soft | 6.11 | 5.44 |
| muted-foreground on destructive-soft | 5.98 | 6.37 |
| info on card | 5.78 | 8.64 |
| info on secondary | 4.98 | 9.80 |
| info on info-soft | 4.93 | 6.83 |
| foreground on warning-soft | 15.01 | 12.33 |
| foreground on info-soft | 15.13 | 12.12 |
| foreground on destructive-soft | 14.82 | 14.19 |
| foreground on success-soft | 15.22 | 13.86 |
| success on success-soft | 5.53 | 7.88 |
| destructive on destructive-soft | 5.24 | 5.70 |
| destructive on card | 6.27 | 6.15 |
| primary-foreground on primary | 9.93 | 10.68 |
| warning on card | 4.98 | 10.00 |

### Non-text, bar 3:1

| Pair | Light | Dark |
| --- | --- | --- |
| input on card | 4.66 | 4.49 |
| input on background | 4.38 | 4.84 |
| input on secondary | 4.01 | 5.09 |
| input on warning-soft | 3.94 | 3.61 |
| ring on card | 5.92 | 10.00 |
| ring on background | 5.56 | 10.79 |
| ring on secondary | 5.09 | 11.34 |
| ring on warning-soft | 5.01 | 8.05 |
| ring on info-soft | 5.05 | 7.91 |
| ring on destructive-soft | 4.94 | 9.27 |
| info on secondary | 4.98 | 9.80 |
| primary on card | 1.82 (fill only; edge and check mark carry the state) | 10.00 |
| primary-foreground on card | 18.12 | 1.07 (edge only; here the fill carries the state) |
| primary-foreground on primary | 9.93 | 10.68 |
| border-strong on card | 2.38 (structural) | 2.10 (structural) |
| border on card | 1.42 (structural) | 1.35 (structural) |

## Rerun after the seat, actor and model labels (2026-11-04)

Tokens unchanged; `contrast.py` output is identical to the table above. Rendered walk rerun (`render-check.js`, same 8
states x 2 schemes plus hovers): still 25 distinct text pairs per scheme, none under its bar, lowest 4.94 light and
5.44 dark (the dark lowest is now sampled on the desk's "Model:" label, the same `--muted-foreground` on `--info-soft`
pair). The new text sits on pairs already measured: the Seat, Actor and Model labels are `--muted-foreground` (6.02
light / 6.37 dark on the refused row's `--destructive-soft`, higher elsewhere), "no actor recorded" is
`--foreground-2`, scores are `--foreground`, the score meter is `--info` on `--secondary` (4.98 / 9.80). The rule
beside each actor's ledger rows is `--border-strong`, structural like the trail spine (2.38 / 2.10), never a control
boundary.
