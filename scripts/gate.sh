#!/bin/sh
# PX8 spec §12 PM gate: containment, then the suite and the frozen-item check on a clone of the committed tree
# at REF.
#   sh scripts/gate.sh SLICE SCRATCH REF EXPECTED_TESTS
# Exactly four arguments. There is no owner override: a fifth argument exits 2.
LC_ALL=C
export LC_ALL

die() { echo "gate: $1" >&2; exit 2; }

[ "$#" -eq 4 ] || die "usage: gate.sh SLICE SCRATCH REF EXPECTED_TESTS"
slice=$1 scratch=$2 ref=$3 expected=$4
case $slice in ''|[!a-z0-9]*|*[!a-z0-9-]*) die "bad SLICE" ;; esac
case $expected in ''|0*|*[!0-9]*) die "bad EXPECTED_TESTS" ;; esac
here=$(cd "$(dirname "$0")" && pwd -P) || die "cannot resolve the script directory"
root=$(pwd -P)
top=$(git rev-parse --show-toplevel 2>/dev/null) || die "not in a git worktree"
[ "$root" = "$(cd "$top" && pwd -P)" ] || die "run from the worktree root"
devrun=$root/.devrun/$slice
[ -d "$devrun" ] || die "no .devrun/$slice"
# Spec §12: SCRATCH stays a required existing directory for a compatible operator invocation, but it determines
# neither grants nor query selection.
[ -d "$scratch" ] || die "SCRATCH $scratch is not an existing directory"
sha=$(git rev-parse --verify --quiet "$ref^{commit}") || die "unknown REF $ref"
sha12=$(printf '%s' "$sha" | cut -c1-12)
n=1
while [ -e "$devrun/gate/$sha12-$n" ] || [ -e "$devrun/facts/gate-$sha12-$n.txt" ]; do n=$((n + 1)); done

mkdir -p "$devrun/facts" || die "cannot create the facts directory"
report=$devrun/facts/gate-$sha12-$n.txt
printf 'gate SLICE=%s REF=%s SHA=%s EXPECTED=%s DATE=%s\n' "$slice" "$ref" "$sha" "$expected" \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$report" || die "cannot write the report"

log() { printf '== %s: %s\n%s\n== exit %s\n' "$1" "$2" "$3" "$4" >> "$report"; }
finish() {
    echo "RESULT: $1" >> "$report"
    echo "report: $report"
    echo "RESULT: $1"
    exit "$2"
}
fails=0 errors=0

# Spec §12 case 2: the platform temp root. Case 2's fallback directory is created below it, so the platform
# seam is one small block that the tests patch in a copy (never the host's real /private/tmp or /tmp).
case $(uname -s) in
    Darwin) tmp_root=/private/tmp ;;
    *) tmp_root=/tmp ;;
esac
# TMPDIR-GATE: the longest caller TMPDIR the suite can use. A socket path may be 103 bytes (sun_path) and the
# suite places up to 60 bytes below TMPDIR (a 9-byte mkdtemp component and a 51-byte suffix, spec §14), so the bound
# is 103 - 60 = 43. A caller TMPDIR that is longer, or that passes through a symlink (the ledger guard refuses a
# symlinked path), is replaced by the fallback.
tmp_max=43

# Step 3: containment. Pass ROOT, SLICE and the run-start stamp; save the entire report before branching.
stamp=$devrun/run-start
cout=$(sh "$here/containment.sh" "$root" "$slice" "$stamp" < /dev/null 2>&1); crc=$?
log containment "sh $here/containment.sh $root $slice $stamp" "$cout" "$crc"
case $crc in
0) echo "containment: pass" ;;
1) printf '%s\n' "$cout"; echo "containment: fail"; finish fail 1 ;;
*) echo "containment: error (exit $crc)"; finish error 2 ;;
esac

# Spec §12's three TMPDIR cases. A failed containment stops the gate above, so the report is always present
# here and its first line always carries the project field case 2 needs.
project=
for word in $(printf '%s\n' "$cout" | sed -n '1s/^containment //p'); do
    case $word in
    project=*) project=${word#project=} ;;
    esac
done
[ -n "$project" ] || die "the containment report has no project field"

case ${TMPDIR-} in
'') ;;
*)
    # Cases 1 and 3: an absolute caller path. Strip trailing separators, walk to the nearest existing ancestor,
    # resolve that part, then ask git whether it is inside a work tree. The operand is never a nonexistent
    # $TMPDIR itself: `git -C` on a missing path fails with rc 128 before any repository lookup and would
    # misclassify a not-yet-created in-tree directory as "outside every git tree" (spec §12 case 3).
    case $TMPDIR in
    /*) ;;
    *) die "TMPDIR $TMPDIR is not an absolute path" ;;
    esac
    want=$TMPDIR
    while [ "${want%/}" != "$want" ] && [ "$want" != "/" ]; do want=${want%/}; done
    lexical=$want
    while [ ! -e "$lexical" ]; do
        [ "$lexical" = "/" ] && break
        lexical=$(dirname "$lexical")
    done
    probe=$(cd "$lexical" 2>/dev/null && pwd -P) || die "cannot resolve the existing ancestor of TMPDIR $TMPDIR"
    if inside=$(git -C "$probe" rev-parse --show-toplevel 2>/dev/null); then
        die "TMPDIR $TMPDIR is inside the git work tree $inside; set TMPDIR to an absolute path outside every git tree"
    fi
    echo "tmpdir: caller $TMPDIR ancestor=$probe" | tee -a "$report" >/dev/null
    # TMPDIR-GATE: a caller TMPDIR is kept only when the suite can use it. Its physical path must equal its
    # logical path (the default macOS /var/folders is a symlink to /private/var, which the ledger guard in
    # seat_runner._validate_storage refuses) and it must fit the socket budget. Otherwise the caller path is
    # dropped and case 2's fallback below applies. The ledger guard is not relaxed.
    if [ "$lexical" = "/" ]; then physical=$want; else physical=$probe${want#"$lexical"}; fi
    unsafe=
    if [ "$physical" != "$want" ]; then
        unsafe="it resolves through a symlink to $physical"
    elif [ "${#want}" -gt "$tmp_max" ]; then
        unsafe="it is ${#want} bytes and the socket budget allows $tmp_max"
    fi
    if [ -n "$unsafe" ]; then
        echo "tmpdir: caller $TMPDIR is not usable ($unsafe); using the fallback" | tee -a "$report" >/dev/null
        TMPDIR=
    fi
    ;;
esac

case ${TMPDIR-} in
'')
    # Case 2: unset (or an unusable caller path, above). Fall back below the platform temp root, outside every
    # git tree. <p> is the report's own
    # project field (the same sessions.project_id(ROOT) the runner stored), never a shell recomputation.
    p8=$(printf '%s' "$project" | cut -c1-8)
    case $p8 in ''|[!A-Za-z0-9]*|*[!A-Za-z0-9_-]*) die "unsafe project prefix '$p8' in the containment report" ;; esac
    # TMPDIR-GATE arithmetic: the fallback `/private/tmp/anjir/<p8>/g-<slice>/` is 31 + len(SLICE) bytes with its
    # trailing slash and must stay within the 43-byte TMPDIR bound above, so len(SLICE) <= 12.
    [ "${#slice}" -le 12 ] || die "SLICE '$slice' is ${#slice} characters; the unset-TMPDIR fallback allows at most 12. Set TMPDIR to an absolute path of at most 43 bytes, outside every git tree and without a symlink, to use a longer slice"
    TMPDIR=$tmp_root/anjir/$p8/g-$slice
    # `umask 077` makes every component this creates 0700, matching the fallback directory's own mode.
    if [ ! -d "$TMPDIR" ]; then
        (umask 077 && mkdir -p "$TMPDIR") || die "cannot create the fallback TMPDIR $TMPDIR"
    fi
    chmod 700 "$TMPDIR" || die "cannot set mode 0700 on the fallback TMPDIR $TMPDIR"
    echo "tmpdir: fallback $TMPDIR" | tee -a "$report" >/dev/null
    ;;
esac
export TMPDIR

# Step 4: clone of the committed tree at SHA.
clone=$devrun/gate/$sha12-$n
mkdir -p "$devrun/gate" || { echo "clone: error"; finish error 2; }
common=$(git rev-parse --path-format=absolute --git-common-dir)
clout=$(git clone --quiet --no-local --no-checkout "$common" "$clone" 2>&1); clrc=$?
log clone "git clone --quiet --no-local --no-checkout $common $clone" "$clout" "$clrc"
if [ "$clrc" -eq 0 ]; then
    clout=$(git -C "$clone" checkout --quiet --detach "$sha" 2>&1); clrc=$?
    log checkout "git -C $clone checkout --quiet --detach $sha" "$clout" "$clrc"
fi
[ "$clrc" -eq 0 ] || { echo "clone: error"; finish error 2; }

# Step 5: suite in the clone. Both env-i calls receive the validated absolute TMPDIR (spec §12).
sout=$(cd "$clone" && env -i HOME="$HOME" PATH="$PATH" TMPDIR="$TMPDIR" python3 -m unittest discover -s tests -t tests < /dev/null 2>&1); src=$?
log suite 'env -i HOME="$HOME" PATH="$PATH" TMPDIR="$TMPDIR" python3 -m unittest discover -s tests -t tests' "$sout" "$src"
ran=$(printf '%s\n' "$sout" | sed -n 's/^Ran \([0-9][0-9]*\) tests\{0,1\} in .*/\1/p' | tail -n 1)
if [ "$src" -ne 0 ]; then
    echo "suite: fail (exit $src)"; fails=1
elif printf '%s\n' "$sout" | grep -Eq "^Ran $expected tests? in " && printf '%s\n' "$sout" | grep -Eq '^OK( \(.*\))?$'; then
    echo "suite: pass (Ran $ran)"
else
    echo "suite: fail (Ran ${ran:-0}, expected $expected)"; fails=1
fi

# Step 6: frozen items in the clone; runs even when the suite failed.
frout=$(cd "$clone" && env -i HOME="$HOME" PATH="$PATH" TMPDIR="$TMPDIR" python3 scripts/verify_frozen_items.py < /dev/null 2>&1); frrc=$?
log frozen 'env -i HOME="$HOME" PATH="$PATH" TMPDIR="$TMPDIR" python3 scripts/verify_frozen_items.py' "$frout" "$frrc"
case $frrc in
0) echo "frozen: pass" ;;
1) echo "frozen: fail"; fails=1 ;;
*) echo "frozen: error (exit $frrc)"; errors=1 ;;
esac

# Step 7: result.
if [ "$errors" -ne 0 ]; then finish error 2
elif [ "$fails" -ne 0 ]; then finish fail 1
else finish pass 0
fi
