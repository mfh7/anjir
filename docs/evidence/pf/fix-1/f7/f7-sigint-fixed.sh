#!/bin/sh
out=/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1/.devrun/pf/fix-1
perl -e '$SIG{INT}="IGNORE"; $SIG{QUIT}="IGNORE"; alarm shift; exec @ARGV' 400 \
  env -u CLAUDE_CONFIG_DIR /Users/user/.anjir/venv/bin/python -B -m unittest discover \
  -s tests -t tests -p test_pf_recorder.py > "$out/f7-sigint-fixed.out" 2> "$out/f7-sigint-fixed.err" < /dev/null
echo "rc=$?"
