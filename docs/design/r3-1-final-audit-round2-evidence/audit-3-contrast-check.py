"""Round-2 audit: run Anti Slop's contrast-check.py on the lowest rendered text pairs and on every
non-text pair (control edge, focus ring, meter, pressed filter, seams). Hexes are the canvas readback
from audit-2-contrast.js. Writes contrast-check-output.txt next to this file."""
import pathlib, subprocess, sys

C = "/Users/user/.claude/plugins/marketplaces/anti-slop/skills/antislop-human/contrast-check.py"
PAIRS = """
0365AF D8EBFB text-light-id-on-seated-desk
0365AF ECE9E4 text-light-id-on-desk
B02A2D FFE0DC text-light-refused-chip
A15C00 FCFAF7 text-light-reading-72px
9DA2A8 142E43 text-dark-model-label-on-seated-desk
9DA2A8 38280A text-dark-hash-on-waiting-cell
F66D67 2F1A18 text-dark-refused-chip
75716A FCFAF7 nt-light-input-edge-on-card
75716A F5F3EF nt-light-input-edge-on-background
75716A ECE9E4 nt-light-input-edge-on-secondary(hover)
75716A F7E6C3 nt-light-input-edge-on-warning-soft
7B8187 15191C nt-dark-input-edge-on-card
7B8187 0D1013 nt-dark-input-edge-on-background
7B8187 06080B nt-dark-input-edge-on-secondary(hover)
7B8187 38280A nt-dark-input-edge-on-warning-soft
945000 FCFAF7 nt-light-ring-on-card
945000 ECE9E4 nt-light-ring-on-secondary
945000 F7E6C3 nt-light-ring-on-warning-soft
945000 D8EBFB nt-light-ring-on-info-soft
945000 FFE0DC nt-light-ring-on-destructive-soft
F7B83D 15191C nt-dark-ring-on-card
F7B83D 38280A nt-dark-ring-on-warning-soft
F7B83D 142E43 nt-dark-ring-on-info-soft
0365AF ECE9E4 nt-light-meter-on-track
6EBCFC 06080B nt-dark-meter-on-track
F0B135 FCFAF7 nt-light-pressed-fill-vs-panel
1C0E00 FCFAF7 nt-light-pressed-edge-vs-panel
F7B83D 15191C nt-dark-pressed-fill-vs-panel
101010 FCFAF7 nt-light-UA-focus-ring-on-Needs-you-head
101010 15191C nt-dark-UA-focus-ring-on-Needs-you-head
D7D4CE FCFAF7 nt-light-seam-structural
2D3135 15191C nt-dark-seam-structural
"""
lines = []
for row in PAIRS.split("\n"):
    if not row.strip():
        continue
    fg, bg, name = row.split()
    r = subprocess.run([sys.executable, "-I", C, "#" + fg, "#" + bg], capture_output=True, text=True)
    lines.append(f"== {name}: #{fg} on #{bg}\n{r.stdout.strip()}{r.stderr.strip()}")
text = "\n".join(lines) + "\n"
pathlib.Path(__file__).with_name("contrast-check-output.txt").write_text(text)
print(text)
