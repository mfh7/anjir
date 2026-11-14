#!/bin/sh
# Mutate the new final-segment condition back to the pre-fix behaviour, run the focused verifiers, then
# restore the file byte-for-byte from a backup taken before the edit (also on any exit).
set -u
PY=/Users/user/.anjir/venv/bin/python
FILE=anjirlib/core/preflight.py
BAK="$TMPDIR/fix3-preflight.py.bak"
cp "$FILE" "$BAK"
restore() {
  cp "$BAK" "$FILE"
  echo "restored from $BAK"
}
trap 'restore' EXIT HUP INT TERM
echo "# sha256 before: $(shasum -a 256 "$FILE" | cut -d' ' -f1)"
# The mutation: drop the new "consumed LF followed it" condition, so a final segment loses its CR again.
"$PY" - "$FILE" <<'PY'
import sys
path = sys.argv[1]
with open(path, encoding="utf-8") as handle:
    text = handle.read()
old = "        if number < len(segments) and line.endswith(\"\\r\"):"
new = "        if line.endswith(\"\\r\"):"
assert text.count(old) == 1, "mutation site not found exactly once"
with open(path, "w", encoding="utf-8") as handle:
    handle.write(text.replace(old, new))
PY
echo "# sha256 mutated: $(shasum -a 256 "$FILE" | cut -d' ' -f1)"
echo "# --- focused mutant: test_preflight.py ---"
perl -e 'alarm shift; exec @ARGV' 300 env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p test_preflight.py < /dev/null 2>&1 | tail -25
echo "mutant_preflight_rc=$?"
echo "# --- focused mutant: test_pf_recorder.py ---"
perl -e 'alarm shift; exec @ARGV' 600 env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p test_pf_recorder.py < /dev/null 2>&1 | tail -25
echo "mutant_recorder_rc=$?"
restore
trap - EXIT HUP INT TERM
echo "# sha256 after restore: $(shasum -a 256 "$FILE" | cut -d' ' -f1)"
cmp "$BAK" "$FILE" && echo "cmp: byte-equal"
echo "# --- restored rerun: test_preflight.py ---"
perl -e 'alarm shift; exec @ARGV' 300 env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p test_preflight.py < /dev/null 2>&1 | tail -4
echo "# --- restored rerun: test_pf_recorder.py ---"
perl -e 'alarm shift; exec @ARGV' 600 env -u CLAUDE_CONFIG_DIR "$PY" -B -m unittest discover -s tests -p test_pf_recorder.py < /dev/null 2>&1 | tail -4
