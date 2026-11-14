#!/bin/sh
# The final suites ran on the working tree; prove its code equals HEAD's code.
echo "# HEAD: $(git rev-parse --short HEAD)"
echo "# uncommitted changes under code paths (empty means the measured code is the committed code):"
git status --porcelain -- anjirlib tests anjir.py scripts
echo "# uncommitted paths outside docs/evidence/pf/fix-3/ (BRIEF.md and DONE.md only are expected):"
git status --porcelain | grep -v ' docs/evidence/pf/fix-3/' || true
