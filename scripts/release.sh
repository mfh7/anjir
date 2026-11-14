#!/bin/sh
# PX2 §3.3 release automation: validate a PM-selected version and apply the five declared records.
#
#   sh scripts/release.sh VERSION SLICE-CODE
#
# The release root is the current working directory. VERSION is strict MAJOR.MINOR.PATCH without a `v`,
# prerelease or build suffix; it must be exactly one patch/minor/major step above the highest local
# `vX.Y.Z` Git tag (lower parts reset). The PM writes the entry body under `## [Unreleased]` first.
# The script writes, re-reads the five records for mismatch, then runs `uv lock --check` and the real
# packaging test. A mismatch or a gate failure exits 1 with no rollback (Git shows the diff). It never
# does network work and never tags, commits, pushes, rebases, or runs `uv lock`.
LC_ALL=C
export LC_ALL

usage() { echo "usage: release.sh VERSION SLICE-CODE" >&2; }

if [ "$#" -ne 2 ]; then
    usage
    exit 2
fi
version=$1
slice=$2
case "$version" in
    *[!0-9.]*|.*|*.) usage; exit 2 ;;
esac
if ! printf '%s' "$version" | awk '/^[0-9]+\.[0-9]+\.[0-9]+$/ { ok=1 } END { exit !ok }'; then
    usage
    exit 2
fi
# Strict SemVer: no part may carry a leading zero (`0.10.01`, `01.10.1` are rejected).
if printf '%s' "$version" | awk -F. '{ for (i = 1; i <= 3; i++) if ($i ~ /^0[0-9]/) bad = 1 } END { exit bad ? 1 : 0 }'; then
    :
else
    usage
    exit 2
fi
[ -n "$slice" ] || { usage; exit 2; }

# Highest local `vX.Y.Z` tag; no such tag is a bad-input exit 2.
tags=$(git tag --list 'v*' 2>/dev/null)
[ -n "$tags" ] || { echo "no vX.Y.Z release tag found" >&2; exit 2; }
latest=$(printf '%s\n' "$tags" | awk '
    {
        v = $0
        sub(/^v/, "", v)
        if (v !~ /^[0-9]+\.[0-9]+\.[0-9]+$/) next
        split(v, a, ".")
        if (best == "") { best = v; b1 = a[1] + 0; b2 = a[2] + 0; b3 = a[3] + 0; next }
        if (a[1] + 0 > b1 || (a[1] + 0 == b1 && (a[2] + 0 > b2 ||
            (a[2] + 0 == b2 && a[3] + 0 > b3)))) { best = v; b1 = a[1] + 0; b2 = a[2] + 0; b3 = a[3] + 0 }
    }
    END { print best }')
[ -n "$latest" ] || { echo "no vX.Y.Z release tag found" >&2; exit 2; }

step=$(awk -v l="$latest" -v v="$version" 'BEGIN {
    split(l, a, "."); split(v, b, ".")
    if (b[1] + 0 == a[1] + 0 + 1 && b[2] + 0 == 0 && b[3] + 0 == 0) print "major"
    else if (b[1] + 0 == a[1] + 0 && b[2] + 0 == a[2] + 0 + 1 && b[3] + 0 == 0) print "minor"
    else if (b[1] + 0 == a[1] + 0 && b[2] + 0 == a[2] + 0 && b[3] + 0 == a[3] + 0 + 1) print "patch"
    else print "invalid"
}')
[ "$step" != "invalid" ] || { echo "VERSION $version is not exactly one SemVer step above $latest" >&2; exit 1; }

# The SLICE-CODE must identify exactly one roadmap row.
rows=$(awk -v s="$slice" '
    function row_code(line, rest, sp) {
        if (line !~ /^\| \[[ x]\] /) return ""
        rest = substr(line, 7)
        sp = index(rest, " ")
        return sp ? substr(rest, 1, sp - 1) : rest
    }
    { if (row_code($0) == s) n++ }
    END { print n + 0 }' docs/roadmap.md)
[ "$rows" = "1" ] || { echo "SLICE-CODE $slice matches $rows roadmap rows" >&2; exit 1; }

# S1 precedence for the CHANGELOG top heading.
decision=$(awk -v latest="$latest" -v version="$version" '
    function isver(x) { return x ~ /^[0-9]+\.[0-9]+\.[0-9]+$/ }
    function gt(a, b, x, y, i, n) {
        n = split(a, x, "."); split(b, y, ".")
        for (i = 1; i <= 3; i++) { if (x[i] + 0 > y[i] + 0) return 1; if (x[i] + 0 < y[i] + 0) return 0 }
        return 0
    }
    {
        if ($0 ~ /^## \[/) {
            h = $0; sub(/^## \[/, "", h); sub(/\].*/, "", h)
            cnt++
            if (cnt == 1) top = h; else nxt[cnt] = h
            next
        }
        if (cnt == 1 && $0 ~ /[^ \t\r]/) body = 1
    }
    END {
        if (cnt == 0) { print "missing"; exit }
        if (top == "Unreleased") {
            if (!body) { print "empty"; exit }
            for (i = 2; i <= cnt; i++) if (isver(nxt[i]) && gt(nxt[i], latest)) { print "unreleased_beside_unreleased"; exit }
            print "firstrun"; exit
        }
        if (top == latest) { print "top_is_released_tag"; exit }
        if (top == version) { print "rerun"; exit }
        if (isver(top) && gt(top, latest)) { print "unreleased_version_heading"; exit }
        print "missing"
    }' CHANGELOG.md)
case "$decision" in
    firstrun|unreleased_version_heading) changed=1 ;;
    rerun) changed=0 ;;
    top_is_released_tag) echo "write the CHANGELOG entry under ## [Unreleased] first" >&2; exit 1 ;;
    empty) echo "the ## [Unreleased] CHANGELOG entry has no body" >&2; exit 1 ;;
    *) echo "no ## [Unreleased] CHANGELOG entry found" >&2; exit 1 ;;
esac

today=$(date +%F)

write_pyproject() {
    awk -v v="$version" '
        !done && /^version = "[0-9]+\.[0-9]+\.[0-9]+"$/ { print "version = \"" v "\""; done = 1; next }
        { print }' pyproject.toml > pyproject.toml.release-tmp &&
        mv pyproject.toml.release-tmp pyproject.toml
}

write_uvlock() {
    awk -v v="$version" '
        /^\[\[package\]\]/ { inblk = 1; name = ""; print; next }
        inblk && /^name = "/ { t = $0; sub(/^name = "/, "", t); sub(/"$/, "", t); name = t }
        inblk && name == "anjir" && /^version = "/ { print "version = \"" v "\""; next }
        { print }' uv.lock > uv.lock.release-tmp &&
        mv uv.lock.release-tmp uv.lock
}

write_changelog() {
    awk -v v="$version" -v d="$today" '
        !done && /^## \[/ { print "## [" v "] - " d; done = 1; next }
        { print }' CHANGELOG.md > CHANGELOG.md.release-tmp &&
        mv CHANGELOG.md.release-tmp CHANGELOG.md
}

write_manifest() {
    awk -v v="$version" '
        !done && /^version = "[0-9]+\.[0-9]+\.[0-9]+"$/ { print "version = \"" v "\""; done = 1; next }
        { print }' anjirlib/defaults/manifest.toml > anjirlib/defaults/manifest.toml.release-tmp &&
        mv anjirlib/defaults/manifest.toml.release-tmp anjirlib/defaults/manifest.toml
}

write_roadmap() {
    awk -v s="$slice" -v v="$version" '
        function row_code(line, rest, sp) {
            if (line !~ /^\| \[[ x]\] /) return ""
            rest = substr(line, 7)
            sp = index(rest, " ")
            return sp ? substr(rest, 1, sp - 1) : rest
        }
        {
            if (row_code($0) == s) {
                n = split($0, parts, "|")
                cell = parts[n - 1]
                d = 0
                for (i = 1; i <= length(cell); i++) if (substr(cell, i, 2) == "·") d = i
                if (d > 0) parts[n - 1] = substr(cell, 1, d + 1) " " v " "
                out = parts[1]
                for (i = 2; i <= n; i++) out = out "|" parts[i]
                print out
            } else print
        }' docs/roadmap.md > docs/roadmap.md.release-tmp &&
        mv docs/roadmap.md.release-tmp docs/roadmap.md
}

get_pyproject() {
    awk '/^version = "[0-9]+\.[0-9]+\.[0-9]+"$/ { s = $0; sub(/^version = "/, "", s); sub(/"$/, "", s); print s; exit }' pyproject.toml
}

get_uvlock() {
    awk '
        /^\[\[package\]\]/ { inblk = 1; name = ""; next }
        inblk && /^name = "/ { t = $0; sub(/^name = "/, "", t); sub(/"$/, "", t); name = t; next }
        inblk && name == "anjir" && /^version = "/ { s = $0; sub(/^version = "/, "", s); sub(/"$/, "", s); print s; exit }' uv.lock
}

get_changelog() {
    awk '/^## \[/ { s = $0; sub(/^## \[/, "", s); sub(/\].*/, "", s); print s; exit }' CHANGELOG.md
}

get_manifest() {
    awk '/^version = "[0-9]+\.[0-9]+\.[0-9]+"$/ { s = $0; sub(/^version = "/, "", s); sub(/"$/, "", s); print s; exit }' \
        anjirlib/defaults/manifest.toml
}

get_roadmap() {
    awk -v s="$slice" '
        function row_code(line, rest, sp) {
            if (line !~ /^\| \[[ x]\] /) return ""
            rest = substr(line, 7)
            sp = index(rest, " ")
            return sp ? substr(rest, 1, sp - 1) : rest
        }
        {
            if (row_code($0) == s && !done) {
                done = 1
                n = split($0, parts, "|")
                cell = parts[n - 1]
                d = 0
                for (i = 1; i <= length(cell); i++) if (substr(cell, i, 2) == "·") d = i
                if (d > 0) { t = substr(cell, d + 2); gsub(/^[ \t]+|[ \t]+$/, "", t); print t }
                else print ""
            }
        }' docs/roadmap.md
}

# No gate runs before the candidate content is written.
if [ "$changed" = "1" ]; then
    write_pyproject || { echo "could not write pyproject.toml" >&2; exit 1; }
    write_uvlock || { echo "could not write uv.lock" >&2; exit 1; }
    write_changelog || { echo "could not write CHANGELOG.md" >&2; exit 1; }
    write_roadmap || { echo "could not write docs/roadmap.md" >&2; exit 1; }
    write_manifest || { echo "could not write anjirlib/defaults/manifest.toml" >&2; exit 1; }
fi

# Post-write re-read of all five records: list every divergent file, exit 1, no rollback.
divergent=""
[ "$(get_pyproject)" = "$version" ] || divergent="$divergent pyproject.toml"
[ "$(get_uvlock)" = "$version" ] || divergent="$divergent uv.lock"
[ "$(get_changelog)" = "$version" ] || divergent="$divergent CHANGELOG.md"
[ "$(get_roadmap)" = "$version" ] || divergent="$divergent docs/roadmap.md"
[ "$(get_manifest)" = "$version" ] || divergent="$divergent anjirlib/defaults/manifest.toml"
if [ -n "$divergent" ]; then
    for f in $divergent; do echo "$f"; done
    exit 1
fi

# Gate 1: the lock file must be in sync (`uv lock` would rewrite it; `--check` never does).
uv_out=$(uv lock --check 2>&1)
uv_rc=$?
if [ "$uv_rc" -ne 0 ]; then
    printf '%s\n' "$uv_out" >&2
    exit 1
fi

# Gate 2: the real packaging tests, discovered so `tests/` is on the import path.
gate_out=$(python3 -m unittest discover -s tests -t tests -p 'test_packaging.py' < /dev/null 2>&1)
gate_rc=$?
if [ "$gate_rc" -ne 0 ]; then
    printf '%s\n' "$gate_out" >&2
    exit 1
fi

if [ "$changed" = "1" ]; then
    echo pyproject.toml
    echo uv.lock
    echo CHANGELOG.md
    echo docs/roadmap.md
    echo anjirlib/defaults/manifest.toml
else
    echo "no change"
fi
