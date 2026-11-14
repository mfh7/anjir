#!/bin/sh
# anjir wrapper (FU, spec AD9; SO2a §3.1): run anjir.py from the checkout with the uv-managed venv's Python.
# Rendered by scripts/install.sh into the resolved home/bin/anjir; do not edit the rendered copy.
REPO=@REPO@
export REPO  # MP2 R5: the installed marker every command started through this wrapper inherits
BOOTSTRAP_PY=@BOOTSTRAP_PYTHON@
# Ask the rendered bootstrap Python (stdlib-only bridge) for the resolved venv and state, so bootstrap.toml
# stays the single source of truth. A failed query or missing interpreter leaves both empty: no managed exec
# and no guessed marker path. A bridge answer is accepted only when it is exactly one line and an absolute
# path (plus the literal `:memory:` for the state), so a truncated or chatty bridge never guesses.
VENV=""
STATE=""
if [ -x "$BOOTSTRAP_PY" ]; then
  VENV=$("$BOOTSTRAP_PY" "$REPO/anjirlib/core/paths.py" venv 2>/dev/null) || VENV=""
  case "$VENV" in
    *'
'*) VENV="" ;;  # more than one line is never an answer
    /*) ;;  # exactly one absolute path line
    *) VENV="" ;;  # empty, relative or garbage
  esac
  STATE=$("$BOOTSTRAP_PY" "$REPO/anjirlib/core/paths.py" state 2>/dev/null) || STATE=""
  case "$STATE" in
    *'
'*) STATE="" ;;  # more than one line is never an answer
    :memory: | /*) ;;  # one absolute path line, or the literal in-memory state
    *) STATE="" ;;  # empty, relative or garbage
  esac
fi
PY="${VENV:+$VENV/bin/python}"
if [ -n "$PY" ] && [ -x "$PY" ] && [ -f "$REPO/anjir.py" ]; then
  export ANJIR_VENV="$VENV"  # FU review 3: so anjir.py's venv_dir() (doctor) checks the venv this wrapper used
  exec "$PY" "$REPO/anjir.py" "$@"
fi
# Broken: never block a session (hook rule), never stay silent (marker -> event venv_was_broken). Only a
# resolved file-backed state gets a best-effort marker beside it; :memory:/unresolvable state gets none.
if [ -n "$STATE" ] && [ "$STATE" != ":memory:" ]; then
  D=$(dirname "$STATE")
  { mkdir -p "$D" && touch "$D/venv_was_broken"; } 2>/dev/null  # read-only destination: skip
fi
FIX="sh '$REPO/scripts/install.sh'"  # FU review 2: point at the installer, not a raw uv command
if [ "$#" -eq 1 ] && [ "$1" = "gate" ]; then  # FU review 5: only the bare gate fails open
  echo "anjir gate: venv broken (run uv sync); NOT gating" >&2
  exit 0
fi
case "${1:-}" in
  session-start|codex-stop) echo "anjir: venv broken at $VENV, skipping $1 (run: $FIX)" >&2; exit 0 ;;
  *) echo "anjir: venv broken at $VENV or $REPO/anjir.py missing (checkout moved?); run: $FIX; anjir doctor cannot run until then" >&2; exit 2 ;;
esac
