#!/bin/sh
# mutation.sh -- one manual mutation of the cr-3 finding 8 guard in tests/test_pf_recorder.py.
# Mutation: `if expected:` -> `if expected is not None:` (a guard that always fires, since expected is a list).
# Restores the file by bytes from a backup in a trap, so a failure anywhere still leaves the tree intact.
set -u
file=tests/test_pf_recorder.py
dev=.devrun/pf/dev
backup="$TMPDIR/mut-backup.py"
stamp() { date -u +%Y%m%dT%H%M%SZ; }

cp "$file" "$backup"
echo "# mutation start $(stamp)" > "$dev/mutation.cmd"
echo "# backup: $backup" >> "$dev/mutation.cmd"
echo "# file sha256 before: $(shasum -a 256 "$file" | cut -d' ' -f1)" >> "$dev/mutation.cmd"

restore() {
  rc=$?
  cp "$backup" "$file"
  echo "# restored at $(stamp) (script exit $rc)" >> "$dev/mutation.cmd"
}
trap restore EXIT

/Users/user/.anjir/venv/bin/python - "$file" <<'PY'
import sys
path = sys.argv[1]
text = open(path, encoding="utf-8").read()
old = "                if expected:\n"
new = "                if expected is not None:\n"
assert text.count(old) == 1, text.count(old)
open(path, "w", encoding="utf-8").write(text.replace(old, new))
print("mutation applied: 'if expected:' -> 'if expected is not None:'")
PY
echo "# file sha256 mutated: $(shasum -a 256 "$file" | cut -d' ' -f1)" >> "$dev/mutation.cmd"
echo "# isolated mutation diff (intended -> mutated):" >> "$dev/mutation.cmd"
diff -u "$backup" "$file" >> "$dev/mutation.cmd"

echo "# mutant probe $(stamp)" >> "$dev/mutation.cmd"
env HOME="$TMPDIR/suite-home" CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg" PF_REPO="$(pwd)" \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/probe.py" > "$dev/mutant.out" 2>&1
mutant_rc=$?
echo "# mutant probe exit: $mutant_rc" >> "$dev/mutation.cmd"

# restore by bytes now, not only in the trap, so the green rerun below sees the original file
cp "$backup" "$file"
if cmp -s "$backup" "$file"; then cmp_result="cmp: byte-equal"; else cmp_result="cmp: DIFFERENT"; fi
echo "# $cmp_result" >> "$dev/mutation.cmd"
echo "# file sha256 after restore: $(shasum -a 256 "$file" | cut -d' ' -f1)" >> "$dev/mutation.cmd"

echo "# restored probe $(stamp)" >> "$dev/mutation.cmd"
env HOME="$TMPDIR/suite-home" CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg" PF_REPO="$(pwd)" \
  /Users/user/.anjir/venv/bin/python -B "$TMPDIR/probe.py" > "$dev/mutation-restored.out" 2>&1
restored_rc=$?
echo "# restored probe exit: $restored_rc" >> "$dev/mutation.cmd"

echo "mutant_rc=$mutant_rc restored_rc=$restored_rc $cmp_result"
[ "$mutant_rc" -ne 0 ] && [ "$restored_rc" -eq 0 ] && cmp -s "$backup" "$file"
