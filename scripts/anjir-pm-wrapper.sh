#!/bin/sh
# PX8 §13/§16 (R14, R19): stateless PM entrypoint, rendered by scripts/install.sh into
# ~/.anjir/bin/anjir-pm-claude and ~/.anjir/bin/anjir-pm-pi; do not edit the rendered copy.
#
#   anjir-pm-claude --project-root ROOT --worktrees-root DIR --model MODEL -- <claude argv...>
#
# The wrapper carries no project state: the launcher arguments before `--` and the harness argv after it are
# forwarded to `anjir pm-launch` unchanged, in the order they arrived. Per-project values live in the quoted
# invocation a session carries (ANJIR_CLAUDE_COMMAND), never in this shared file, so two projects can launch
# concurrently without overwriting each other. The harness argv's own executable is preserved (spec §13: never
# substitute a literal `claude` for a profile-specific executable).
ANJIR=@ANJIR@
exec "$ANJIR" pm-launch "$@"
