Output of `python3 -I nontext-contrast.py` (hex read back from the rendered page in Chromium, then each pair run
through Anti Slop's `contrast-check.py`):

| Pair | Role | Light | Dark |
| --- | --- | --- | --- |
| input on card | control edge on panel | 4.66 | 4.49 |
| input on background | control edge on page | 4.38 | 4.84 |
| input on secondary | control edge on hover / input ground | 4.01 | 5.09 |
| ring on card | focus ring on panel | 5.92 | 10.00 |
| ring on background | focus ring on page (skip link, study summary) | 5.56 | 10.79 |
| ring on secondary | focus ring on hovered cell | 5.09 | 11.34 |
| ring on warning_soft | focus ring inside waiting cell | 5.01 | 8.05 |
| primary on card | pressed fill vs panel | 1.82 (<3) | 10.00 |
| primary_fg on card | pressed edge vs panel | 18.12 | 1.07 (<3) |
| primary_fg on primary | check mark on pressed fill | 9.93 | 10.68 |
| foreground on card | selected scheme segment fill vs panel | 17.74 | 15.32 |
| info on secondary | meter fill vs track | 4.98 | 9.80 |
| secondary on card | meter track / hover fill vs panel | 1.16 (<3) | 1.13 (<3) |
| border on card | seam | 1.42 (<3) | 1.35 (<3) |
| border_strong on card | trail spine, archive dash | 2.38 (<3) | 2.10 (<3) |

Rendered token hex (canvas readback), light / dark: background #F5F3EF / #0D1013, card #FCFAF7 / #15191C,
secondary #ECE9E4 / #06080B, foreground #17130F / #ECEFF2, foreground-2 #322D29 / #C3C8CC, muted-foreground
#5A544F / #9DA2A8, border #D7D4CE / #2D3135, border-strong #A8A49E / #484E54, input #75716A / #7B8187, ring
#945000 / #F7B83D, primary #F0B135 / #F7B83D, primary-foreground #1C0E00 / #1C0E00, warning #A15C00 / #F7B83D,
warning-soft #F7E6C3 / #38280A, info #0365AF / #6EBCFC, info-soft #D8EBFB / #142E43, success #0F6A31 / #61CB7C,
success-soft #D8EFDC / #162519, destructive #B02A2D / #F66D67, destructive-soft #FFE0DC / #2F1A18.
System-dark (emulated `prefers-color-scheme: dark`, nothing pinned) resolves every token identically to `?scheme=dark`;
System-light identically to `?scheme=light`.

Text (DOM walk, every visible text node, colour and nearest opaque ground read back from the render, 9 states x 2
schemes plus hover on 10 control types and the pressed filter): 48 distinct pairs, 0 below bar. Lowest: cool id on
the seated desk 4.94 (light), the amber reading 4.98 (light, 72 px), cool id on a desk 4.98 (light), refused chip 5.27
(light), muted on the seated desk 5.44 (dark).
