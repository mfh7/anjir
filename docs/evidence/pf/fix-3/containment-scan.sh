#!/bin/sh
# Manual between-runs containment listing for Fix 3 (process evidence only; PF never reads it).
echo "# /private/tmp top-level entries newer than this run start (2026-10-20 01:43 UTC):"
find /private/tmp -maxdepth 1 -newermt "2026-10-20 01:43:00" -print 2>/dev/null | sort
echo "# entries directly under this TMPDIR:"
find "$TMPDIR" -maxdepth 1 -print 2>/dev/null | sort
echo "# copy worktree status:"
git status --short
