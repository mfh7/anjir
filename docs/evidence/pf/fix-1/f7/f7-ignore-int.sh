#!/bin/sh
# Probe: SIGINT ignored in the parent (as a non-interactive shell's background job does) is inherited across
# exec; run the focused recorder module and record the result.
tree=/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1-tmp/tree6022
out=/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1/.devrun/pf/fix-1
perl -e '$SIG{INT}="IGNORE"; $SIG{QUIT}="IGNORE"; alarm shift; exec @ARGV' 400 \
  env -u CLAUDE_CONFIG_DIR /Users/user/.anjir/venv/bin/python -B -m unittest discover \
  -s "$tree/tests" -t "$tree/tests" -p test_pf_recorder.py \
  > "$out/f7-sigint-ignored.out" 2> "$out/f7-sigint-ignored.err" < /dev/null
echo "rc=$?"
