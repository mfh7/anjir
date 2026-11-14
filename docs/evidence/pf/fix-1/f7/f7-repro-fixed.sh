#!/bin/sh
out=/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1/.devrun/pf/fix-1/f7-repro
printf '%s | fixed tree recorder verifier, same hostile TMPDIR + ignored signals\n' \
  "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" > "$out/fixed.cmd"
perl -e '$SIG{INT}="IGNORE"; $SIG{QUIT}="IGNORE"; alarm shift; exec @ARGV' 400 \
  env -u CLAUDE_CONFIG_DIR TMPDIR=/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1-tmp/pip \
  /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p test_pf_recorder.py \
  > "$out/fixed.out" 2> "$out/fixed.err" < /dev/null
echo "rc=$?" >> "$out/fixed.cmd"
cat "$out/fixed.cmd"
