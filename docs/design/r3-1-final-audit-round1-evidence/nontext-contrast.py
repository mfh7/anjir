"""Non-text pairs of r3-1-final.html through Anti Slop's contrast-check.py.
Hex values were read from the rendered page in Chromium (canvas readback of each
resolved token, ?scheme=light / ?scheme=dark), not converted by hand.
Usage: python3 -I nontext-contrast.py"""
import re
import subprocess
import sys

CHECK = "/Users/user/.claude/plugins/marketplaces/anti-slop/skills/antislop-human/contrast-check.py"
T = {
    "light": dict(background="#F5F3EF", card="#FCFAF7", secondary="#ECE9E4", foreground="#17130F",
                  input="#75716A", ring="#945000", primary="#F0B135", primary_fg="#1C0E00",
                  warning_soft="#F7E6C3", info="#0365AF", info_soft="#D8EBFB", destructive_soft="#FFE0DC",
                  border="#D7D4CE", border_strong="#A8A49E"),
    "dark": dict(background="#0D1013", card="#15191C", secondary="#06080B", foreground="#ECEFF2",
                 input="#7B8187", ring="#F7B83D", primary="#F7B83D", primary_fg="#1C0E00",
                 warning_soft="#38280A", info="#6EBCFC", info_soft="#142E43", destructive_soft="#2F1A18",
                 border="#2D3135", border_strong="#484E54"),
}
PAIRS = [
    ("input", "card", "control edge on panel"),
    ("input", "background", "control edge on page"),
    ("input", "secondary", "control edge on hover / input ground"),
    ("ring", "card", "focus ring on panel"),
    ("ring", "background", "focus ring on page (skip link, study summary)"),
    ("ring", "secondary", "focus ring on hovered cell"),
    ("ring", "warning_soft", "focus ring inside waiting cell"),
    ("primary", "card", "pressed fill vs panel"),
    ("primary_fg", "card", "pressed edge vs panel"),
    ("primary_fg", "primary", "check mark on pressed fill"),
    ("foreground", "card", "selected scheme segment fill vs panel"),
    ("info", "secondary", "meter fill vs track"),
    ("secondary", "card", "meter track / hover fill vs panel"),
    ("border", "card", "seam"),
    ("border_strong", "card", "trail spine, archive dash"),
]


def ratio(a, b):
    out = subprocess.run([sys.executable, "-I", CHECK, a, b], capture_output=True, text=True).stdout
    return float(re.search(r"ratio:\s*([\d.]+)", out).group(1))


print("| Pair | Role | Light | Dark |\n| --- | --- | --- | --- |")
for fg, bg, role in PAIRS:
    cells = []
    for s in ("light", "dark"):
        r = ratio(T[s][fg], T[s][bg])
        cells.append(f"{r:.2f}" + ("" if r >= 3 else " (<3)"))
    print(f"| {fg} on {bg} | {role} | {cells[0]} | {cells[1]} |")
