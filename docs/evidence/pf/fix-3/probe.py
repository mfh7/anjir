"""Direct P1 brief-text probe: the exemption sentence with each line ending, printed as (code, message)."""
import sys
sys.path.insert(0, ".")
from anjirlib.core import preflight

EXEMPT = preflight.EXEMPT_TMPDIR_LINE.encode()
cases = [
    ("exact + LF", EXEMPT + b"\n"),
    ("exact, no ending", EXEMPT),
    ("exact + CRLF", EXEMPT + b"\r\n"),
    ("exact + standalone CR at EOF", EXEMPT + b"\r"),
    ("exact + CR + x + LF (non-final segment)", EXEMPT + b"\rx\n"),
    ("exact + CR + CRLF", EXEMPT + b"\r\r\n"),
    ("exact + trailing space", EXEMPT + b" \n"),
]
for name, data in cases:
    print(f"{name:42s} -> {[(r.code, r.message) for r in preflight.lint_brief(data)]}")
