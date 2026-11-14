#!/bin/sh
# Red capture: the new subTests are present while the verifier still has the pre-fix CR strip. The product file
# is reverted to that behaviour for the run and restored byte-for-byte afterwards (also on any exit).
set -u
PY=/Users/user/.anjir/venv/bin/python
FILE=anjirlib/core/preflight.py
BAK="$TMPDIR/fix3-red-preflight.py.bak"
cp "$FILE" "$BAK"
restore() { cp "$BAK" "$FILE"; echo "restored from $BAK"; }
trap 'restore' EXIT HUP INT TERM
echo "# sha256 fixed:   $(shasum -a 256 "$FILE" | cut -d' ' -f1)"
"$PY" - "$FILE" <<'PY'
import sys
path = sys.argv[1]
with open(path, encoding="utf-8") as handle:
    text = handle.read()
old = "        if number < len(segments) and line.endswith(\"\\r\"):"
new = "        if line.endswith(\"\\r\"):"
assert text.count(old) == 1, "revert site not found exactly once"
with open(path, "w", encoding="utf-8") as handle:
    handle.write(text.replace(old, new))
PY
echo "# sha256 reverted to pre-fix behaviour: $(shasum -a 256 "$FILE" | cut -d' ' -f1)"
echo "# --- red: test_preflight.py ---"
perl -e 'alarm shift; exec @ARGV' 300 env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p test_preflight.py < /dev/null 2>&1 | tail -18
echo "# --- red: test_pf_recorder.py ---"
perl -e 'alarm shift; exec @ARGV' 600 env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p test_pf_recorder.py < /dev/null 2>&1 | tail -20
restore
trap - EXIT HUP INT TERM
cmp "$BAK" "$FILE" && echo "cmp: byte-equal"
echo "# sha256 after restore: $(shasum -a 256 "$FILE" | cut -d' ' -f1)"
