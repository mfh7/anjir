"""Resolve the r3-1-final tokens (oklch) to sRGB hex and run every pair through
Anti Slop's contrast-check.py. Usage: python3 -I contrast.py"""
import math
import pathlib
import re
import subprocess
import sys

CHECK = "/Users/user/.claude/plugins/marketplaces/anti-slop/skills/antislop-human/contrast-check.py"
PAGE = pathlib.Path(__file__).resolve().parents[1] / "r3-1-final.html"


def oklch_hex(L, C, h):
    L = L / 100
    a, b = C * math.cos(math.radians(h)), C * math.sin(math.radians(h))
    l_ = L + 0.3963377774 * a + 0.2158037573 * b
    m_ = L - 0.1055613458 * a - 0.0638541728 * b
    s_ = L - 0.0894841775 * a - 1.2914855480 * b
    l, m, s = l_ ** 3, m_ ** 3, s_ ** 3
    r = 4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s
    g = -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s
    bb = -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s

    def enc(x):
        x = min(1, max(0, x))
        return 12.92 * x if x <= 0.0031308 else 1.055 * x ** (1 / 2.4) - 0.055

    return "#" + "".join(f"{round(enc(c) * 255):02X}" for c in (r, g, bb))


def block(css, selector):
    i = css.index(selector)
    j = css.index("{", i)
    k = css.index("}", j)
    return css[j + 1:k]


def tokens(text):
    return {n: v.strip() for n, v in re.findall(r"--([\w-]+):\s*([^;]+);", text)}


def resolve(tok, name):
    v = tok[name]
    m = re.fullmatch(r"var\(--([\w-]+)\)", v)
    if m:
        return resolve(tok, m.group(1))
    m = re.fullmatch(r"oklch\(([\d.]+)%\s+([\d.]+)\s+([\d.]+)\)", v)
    if not m:
        raise ValueError(f"{name}: {v}")
    return oklch_hex(float(m.group(1)), float(m.group(2)), float(m.group(3)))


css = PAGE.read_text()
light = tokens(block(css, ":root {"))
dark = dict(light)
dark.update(tokens(block(css, ':root[data-theme="dark"]')))

TEXT = [
    ("foreground", "background"), ("foreground", "card"), ("foreground", "secondary"),
    ("foreground-2", "card"), ("foreground-2", "secondary"),
    ("muted-foreground", "background"), ("muted-foreground", "card"), ("muted-foreground", "secondary"),
    ("muted-foreground", "warning-soft"), ("muted-foreground", "info-soft"),
    ("muted-foreground", "destructive-soft"),
    ("info", "card"), ("info", "secondary"), ("info", "info-soft"),
    ("foreground", "warning-soft"), ("foreground", "info-soft"), ("foreground", "destructive-soft"),
    ("foreground", "success-soft"),
    ("success", "success-soft"), ("destructive", "destructive-soft"), ("destructive", "card"),
    ("primary-foreground", "primary"), ("warning", "card"),
]
NONTEXT = [
    ("input", "card"), ("input", "background"), ("input", "secondary"), ("input", "warning-soft"),
    ("ring", "card"), ("ring", "background"), ("ring", "secondary"), ("ring", "warning-soft"),
    ("ring", "info-soft"), ("ring", "destructive-soft"),
    ("info", "secondary"), ("primary", "card"), ("primary-foreground", "card"),
    ("primary-foreground", "primary"),
    ("border-strong", "card"), ("border", "card"),
]


def ratio(fg, bg):
    out = subprocess.run([sys.executable, "-I", CHECK, fg, bg], capture_output=True, text=True).stdout
    return float(re.search(r"ratio:\s*([\d.]+)", out).group(1))


print("| Token | Light | Dark |\n| --- | --- | --- |")
for n in sorted({x for p in TEXT + NONTEXT for x in p}):
    print(f"| {n} | {resolve(light, n)} | {resolve(dark, n)} |")
for title, pairs, bar in (("Text, bar 4.5:1 (the reading is large text, bar 3:1)", TEXT, 4.5),
                          ("Non-text, bar 3:1", NONTEXT, 3.0)):
    print(f"\n### {title}\n\n| Pair | Light | Dark |\n| --- | --- | --- |")
    for fg, bg in pairs:
        cells = []
        for tok in (light, dark):
            r = ratio(resolve(tok, fg), resolve(tok, bg))
            limit = 3.0 if (fg, bg) == ("warning", "card") else bar
            structural = (fg, bg) in (("border", "card"), ("border-strong", "card"))
            fill_only = (fg, bg) == ("primary", "card")
            edge_only = (fg, bg) == ("primary-foreground", "card")
            flag = "" if r >= limit else (" (structural)" if structural else
                                          " (fill only; edge and check mark carry the state)" if fill_only
                                          else " (edge only; here the fill carries the state)" if edge_only
                                          else " FAIL")
            cells.append(f"{r:.2f}{flag}")
        print(f"| {fg} on {bg} | {cells[0]} | {cells[1]} |")
