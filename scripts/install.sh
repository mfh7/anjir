#!/bin/sh
# FU (spec AD9); SO2a §3.1: install anjir with a uv-managed Python 3.12 venv. Run from anywhere; idempotent.
#   sh scripts/install.sh               python + venv + wrappers + helper + ~/.local/bin/anjir symlink
#   sh scripts/install.sh --render-only wrappers only: no compile, no network (tests)
# The home and managed-venv locations come from the stdlib-only path bridge, so bootstrap.toml stays the
# single source of truth and no TOML is parsed in shell.
#
# Which artefacts follow the home and which stay fixed: the `anjir` wrapper (<home>/bin) and the managed venv
# follow the bridge home (ANJIR_HOME or bootstrap `home`, SO2a §3.1). PX8's artefacts stay at the fixed
# $HOME/.anjir whatever the bridge home is: the Mac Seatbelt helper ($HOME/.anjir/lib) and the `anjir-pm-*`
# PM wrappers ($HOME/.anjir/bin). PX8's runtime reads exactly those paths (seat_sandbox, pm_launcher), and
# its released write list grants the fixed {home}/.anjir (`seat-write-list.json` `pm-anjir-home`), which the
# operator repairs and a slice never widens. With a relocated home the two sets live in two directories.
# With a relocated home or a bootstrap `stores.state`, a sandboxed PM cannot write the served ledger until the
# operator repairs the PX8 write list (`seat-write-list.json` `pm-anjir-home`); a slice never widens it.
#
# PX8 §16 (R19): a full install also renders the two stateless PM wrappers, verifies this host's platform
# prerequisites and, on Mac, compiles the fixed-signature Seatbelt shim into $HOME/.anjir/lib through a
# temporary file plus atomic rename. It installs no service, never kills a running recorder or seat run, and never
# elevates: the approved system-wide VPS prerequisites are a separate operator step (spec §16).
# The policy JSON and the native C source stay checkout-owned data alongside Python (`pyproject.toml` sets
# `package = false`), so the rendered wrappers name this checkout and resolve them from any cwd.
set -eu
REPO=$(cd "$(dirname "$0")/.." && pwd)
PYTHON3=$(command -v python3) || {
  echo "anjir install: no system python3 on PATH; install Python 3.11+ first" >&2; exit 2; }
# The bridge needs tomllib (3.11+); check the prerequisite before any mkdir/write.
if ! "$PYTHON3" -c 'import tomllib' 2>/dev/null; then
  echo "anjir install: system python3 ($PYTHON3) needs tomllib (Python 3.11+)" >&2; exit 2
fi
HOME_VAL=$("$PYTHON3" "$REPO/anjirlib/core/paths.py" home) || {
  echo "anjir install: cannot resolve the installation home" >&2; exit 2; }
VENV=$("$PYTHON3" "$REPO/anjirlib/core/paths.py" venv) || {
  echo "anjir install: cannot resolve the managed venv" >&2; exit 2; }
BIN=$HOME_VAL/bin
PX8_HOME=$HOME/.anjir
PX8_BIN=$PX8_HOME/bin
LIB=$PX8_HOME/lib
ANJIR_WRAPPER=$BIN/anjir
POLICY=$REPO/anjirlib/core/seat-write-list.json
NATIVE=$REPO/anjirlib/core/native/seat_sandbox_check.c
HELPER=$LIB/seat_sandbox_check.dylib
# Spec §16: the approved VPS bubblewrap version, and the strace options the VPS trace needs (spec §7/§8).
BWRAP_VERSION=0.12.0
STRACE_OPTIONS='-A -s --seccomp-bpf'
# Spec §7's trace set, verbatim. The install contract test pins this against `seat_sandbox.TRACE_SYSCALLS`.
TRACE_SYSCALLS='open,openat,openat2,creat,mkdir,mkdirat,mknodat,unlink,unlinkat,rmdir,rename,renameat,renameat2,link,linkat,symlink,symlinkat,truncate,ftruncate,chmod,fchmod,fchmodat,fchmodat2,chown,fchown,fchownat,lchown,utimensat,utimes,futimesat,setxattr,lsetxattr,fsetxattr,removexattr,lremovexattr,fremovexattr,exit_group,chdir,fchdir,clone,clone3,fork,vfork,execve'
NL='
'
die() { echo "anjir install: $*" >&2; exit 2; }
case "$REPO$HOME_VAL$HOME$VENV$PYTHON3" in  # sed replacement specials and the single quotes the wrapper wraps paths in
  *"|"*|*"&"*|*"\\"*|*"'"*|*"$NL"*)
    echo "anjir install: unsupported character (| & \\ ' or newline) in the checkout, home, venv or python path; move it first" >&2; exit 2 ;;
esac
# MP2 R12: each wrapper is rendered into its own private staging file in that wrapper's destination
# directory, the render's write descriptor closes with `sed`, mode 0755 is set and the stage is renamed
# over the final name. The traps remove only this install's unpublished stages on failure/interruption.
STAGE_MAIN=""
STAGE_PM=""
cleanup_stages() {
  for stage in "$STAGE_MAIN" "$STAGE_PM"; do
    if [ -n "$stage" ]; then rm -f "$stage"; fi
  done
}
on_exit() {
  status=$?
  trap - EXIT HUP INT TERM
  cleanup_stages
  exit "$status"
}
trap on_exit EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
stage_file() {
  dir=$1
  if command -v mktemp >/dev/null 2>&1; then
    mktemp "$dir/.anjir-render.XXXXXX"
    return
  fi
  n=0
  while [ "$n" -lt 100 ]; do
    candidate=$dir/.anjir-render.$$.$n
    if (umask 077; set -C; : > "$candidate") 2>/dev/null; then
      printf '%s\n' "$candidate"
      return 0
    fi
    n=$((n + 1))
  done
  return 1
}
mkdir -p "$BIN"
STAGE_MAIN=$(stage_file "$BIN") || die "cannot stage the anjir wrapper in $BIN"
sed -e "s|@REPO@|'$REPO'|" -e "s|@BOOTSTRAP_PYTHON@|'$PYTHON3'|" \
    "$REPO/scripts/anjir-wrapper.sh" > "$STAGE_MAIN"
chmod 755 "$STAGE_MAIN"
mv "$STAGE_MAIN" "$ANJIR_WRAPPER"
STAGE_MAIN=""
# Spec §13/§16: the two stateless PM entrypoints. No per-project value is rendered into them: the launcher
# arguments before `--` and the harness argv after it arrive from the caller, and per-project values live in
# the quoted invocation a session carries.
mkdir -p "$PX8_BIN"
for name in anjir-pm-claude anjir-pm-pi; do
  STAGE_PM=$(stage_file "$PX8_BIN") || die "cannot stage $name in $PX8_BIN"
  sed -e "s|@ANJIR@|$ANJIR_WRAPPER|" "$REPO/scripts/anjir-pm-wrapper.sh" > "$STAGE_PM"
  chmod 755 "$STAGE_PM"
  mv "$STAGE_PM" "$PX8_BIN/$name"
  STAGE_PM=""
done
[ "${1:-}" = "--render-only" ] && exit 0
# Spec §16: the policy JSON and the native source must be in this checkout's distribution before anything is
# declared ready; a missing file refuses the platform backend instead of failing later at launch.
[ -f "$POLICY" ] || die "write policy $POLICY is missing from this checkout"
[ -f "$NATIVE" ] || die "native helper source $NATIVE is missing from this checkout"
have() { command -v "$1" >/dev/null 2>&1; }
# Spec §7/§16: probe one strace option by running the tracer with it. `-s` takes a value (strsize), so its
# probe passes one, the same form `seat_sandbox._probe_option` uses: a bare `-s` makes real strace read `-o`
# as its value and fail on every real host (strace 6.8: `strace -s -o /dev/null true` exits 1).
probe_strace_option() {
  if [ "$1" = "-s" ]; then
    strace -s 4096 -o /dev/null true >/dev/null 2>&1
  else
    strace "$1" -o /dev/null true >/dev/null 2>&1
  fi
}
case "$(uname -s)" in
  Darwin) PLATFORM=darwin ;;
  Linux) PLATFORM=linux ;;
  *) die "unsupported platform $(uname -s): this installer supports darwin and linux" ;;
esac
# Spec §16: refuse a host whose backend prerequisites are absent *before* any provisioning work, so a broken
# host never leaves a half-installed tree and no host ever falls back to an unsandboxed backend.
if [ "$PLATFORM" = darwin ]; then
  for tool in sandbox-exec log cc; do
    have "$tool" || die "Mac backend unavailable: $tool is not on PATH"
  done
else
  # The privileged installation of bubblewrap/AppArmor is a separately authorized operator step: this ordinary
  # install only verifies, never repairs and never elevates (no sudo, no package manager).
  have bwrap || die "VPS backend unavailable: /usr/bin/bwrap is not on PATH"
  bwrap_version=$(bwrap --version 2>/dev/null | sed -n 's/.* \([0-9][0-9.]*\).*/\1/p')
  [ "$bwrap_version" = "$BWRAP_VERSION" ] \
    || die "VPS backend unavailable: bwrap version $BWRAP_VERSION is required, found ${bwrap_version:-unknown}"
  have strace || die "VPS backend unavailable: strace is not on PATH"
  for option in $STRACE_OPTIONS; do
    probe_strace_option "$option" \
      || die "VPS backend unavailable: strace does not accept the required option $option"
  done
fi
uv python install 3.12
UV_PROJECT_ENVIRONMENT="$VENV" uv sync --project "$REPO" --managed-python --python 3.12
if [ "$PLATFORM" = darwin ]; then
  # The compile reads the checkout-owned C source and writes a temporary file. Only a helper that loads is
  # renamed into place, so a failed or interrupted compile never replaces a working helper, and a compiler
  # failure refuses Mac backend readiness (the symlink and doctor steps below are not reached).
  mkdir -p "$LIB"
  rm -f "$HELPER.new"
  if ! cc -O2 -dynamiclib "$NATIVE" -o "$HELPER.new" < /dev/null; then
    rm -f "$HELPER.new"
    die "Mac backend unavailable: compiling $NATIVE failed, so the seat helper is not installed"
  fi
  [ -f "$HELPER.new" ] || die "Mac backend unavailable: the compiler produced no helper"
  "$VENV/bin/python" -c 'import ctypes, sys
lib = ctypes.CDLL(sys.argv[1])
member = lib.anjir_seat_member
member.argtypes = (ctypes.c_int, ctypes.c_char_p, ctypes.c_char_p)
member.restype = ctypes.c_int' "$HELPER.new" < /dev/null \
    || { rm -f "$HELPER.new"; die "Mac backend unavailable: the compiled helper does not load"; }
  mv "$HELPER.new" "$HELPER"
else
  # Spec §7/§16: the required trace syscalls, as one whole-set probe. The list is the spec §7 literal; the
  # install contract test pins it byte-equal against `seat_sandbox.TRACE_SYSCALLS`, so the installer and the
  # launcher cannot drift. Per-family diagnosis and the "unsupported legacy name" diagnostics belong to
  # `seat_sandbox.vps_capabilities()` at launch, not to the installer.
  strace -f -q -o /dev/null -e "trace=$TRACE_SYSCALLS" true >/dev/null 2>&1 \
    || die "VPS backend unavailable: strace does not recognize the required syscall set (openat2 and the metadata families)"
  # Spec §16: the AppArmor unprivileged-userns permission and the backend self-test, run as this ordinary user.
  # The privileged installation of bubblewrap/the AppArmor profile is a separately authorized operator step:
  # this install verifies, never repairs and never elevates (no sudo, no package manager).
  userns=""
  if [ -r /proc/sys/kernel/apparmor_restrict_unprivileged_userns ]; then
    userns=$(cat /proc/sys/kernel/apparmor_restrict_unprivileged_userns 2>/dev/null) || userns=""
  fi
  if ! bwrap --ro-bind / / --dev /dev --proc /proc --unshare-pid --die-with-parent --new-session true \
      >/dev/null 2>&1; then
    die "VPS backend unavailable: the bwrap self-test failed as $(id -un)${userns:+ (apparmor_restrict_unprivileged_userns=$userns; load /etc/apparmor.d/bwrap-userns-restrict)}"
  fi
fi
mkdir -p "$HOME/.local/bin"
ln -sfn "$ANJIR_WRAPPER" "$HOME/.local/bin/anjir"
"$HOME/.local/bin/anjir" doctor || true
echo "anjir: installed. Reinstall gate hooks in each gated repo: (cd <repo> && anjir gate --install-hooks)"
