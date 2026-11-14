#!/bin/sh
# Reproduce the two recorded failing reruns (M28-a, M29-b) deterministically on the 6022dd8 tree.
# Both used the same recorder verifier; the recorded tails were `Ran 6 tests ... FAILED (failures=3)`.
tree=/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1-tmp/tree6022
out=/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1/.devrun/pf/fix-1/f7-repro
mkdir -p "$out" /private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1-tmp/pip
printf '%s | 6022dd8 recorder verifier with TMPDIR containing "pi" and SIGINT/SIGQUIT ignored\n' \
  "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" > "$out/repro.cmd"
perl -e '$SIG{INT}="IGNORE"; $SIG{QUIT}="IGNORE"; alarm shift; exec @ARGV' 400 \
  env -u CLAUDE_CONFIG_DIR TMPDIR=/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1-tmp/pip \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover -s "$tree/tests" -t "$tree/tests" \
  -p test_pf_recorder.py > "$out/repro.out" 2> "$out/repro.err" < /dev/null
echo "rc=$?" >> "$out/repro.cmd"
cat "$out/repro.cmd"
