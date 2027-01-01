#!/bin/sh
set -eu

# Usage: scripts/notices.sh [--check]
#
# Writes THIRD-PARTY-NOTICES at the repository root: the license texts of the
# Go standard library and of every third-party module linked into the release
# binaries (the six builds of .goreleaser.yaml and scripts/cross-build.sh).
# The texts are copied verbatim from the module cache; nothing is downloaded.
#
# --check writes nothing. It exits 0 when THIRD-PARTY-NOTICES is exactly what
# this script would write, and 1 (naming the first differing lines) otherwise.

if [ $# -gt 1 ] || { [ $# -eq 1 ] && [ "$1" != "--check" ]; }; then
    echo "Usage: $0 [--check]" >&2
    exit 1
fi
CHECK=0
if [ $# -eq 1 ]; then
    CHECK=1
fi

# Get the repository root (directory containing this script's repo)
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NOTICES="$REPO_ROOT/THIRD-PARTY-NOTICES"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

die() {
    echo "Error: $*" >&2
    exit 1
}

cd "$REPO_ROOT"

# Module set: the union of the module lines of go list -deps over the six
# release builds. Module lines are "path version"; standard library and main
# module packages print nothing.
FMT='{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}'
: > "$WORK/deps"
for target in "darwin amd64" "darwin arm64" "linux amd64" "linux arm64" "windows amd64" "windows arm64"; do
    os=$(echo "$target" | cut -d' ' -f1)
    arch=$(echo "$target" | cut -d' ' -f2)
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" GOPROXY=off GOFLAGS=-mod=readonly \
        go list -deps -f "$FMT" ./cmd/anjir2 >> "$WORK/deps" \
        || die "go list failed for $os/$arch"
done
LC_ALL=C sort -u "$WORK/deps" | awk 'NF == 2' > "$WORK/mods"
if [ ! -s "$WORK/mods" ]; then
    die "go list found no linked third-party modules"
fi

# License-like file names at a module root (files only), in byte order.
names_for_dir() {
    for f in "$1"/LICENSE* "$1"/LICENCE* "$1"/COPYING* "$1"/NOTICE* "$1"/PATENTS; do
        if [ -f "$f" ]; then
            basename "$f"
        fi
    done | LC_ALL=C sort -u
}

# Writes "File: NAME", then the file text verbatim in a four-backtick fence.
emit_file() {
    if grep -q '````' "$1/$2"; then
        die "$2 contains a four-backtick line; the fence would break"
    fi
    printf 'File: %s\n````\n' "$2"
    cat "$1/$2"
    if [ -n "$(tail -c 1 "$1/$2")" ]; then
        printf '\n'
    fi
    printf '````\n\n'
}

# First block: the Go standard library, with no version (the text is the
# same across Go patch releases). LICENSE and PATENTS always come from
# golang.org/x/sys at the version pinned by go.mod, so the file does not
# depend on the Go install of the machine.
stdlib_block() {
    XSYS_DIR="$(GOPROXY=off GOFLAGS=-mod=readonly go list -m -f '{{.Dir}}' golang.org/x/sys </dev/null)" \
        || die "golang.org/x/sys is not in the module cache"
    if [ ! -f "$XSYS_DIR/LICENSE" ]; then
        die "module golang.org/x/sys has no LICENSE file in its module root ($XSYS_DIR)"
    fi
    if [ ! -f "$XSYS_DIR/PATENTS" ]; then
        die "module golang.org/x/sys has no PATENTS file in its module root ($XSYS_DIR)"
    fi
    printf '## Go standard library\n\n'
    printf '%s\n\n' "Source: golang.org/x/sys (the Go Authors' license text and patent grant, the same text as the Go distribution's LICENSE and PATENTS)"
    emit_file "$XSYS_DIR" LICENSE
    emit_file "$XSYS_DIR" PATENTS
}

# Header, then the standard library block, then one block per module.
generate() {
    printf 'This file holds the license texts of the Go standard library and of the third-party\n'
    printf 'modules linked into the anjir2 release binaries (darwin, linux and windows, amd64 and arm64).\n'
    printf 'It is written by scripts/notices.sh and checked by scripts/notices.sh --check; edit nothing by hand.\n'
    printf 'anjir2 itself is under the MIT License, in the file LICENSE.\n\n'
    stdlib_block
    while read -r path version; do
        DIR="$(GOPROXY=off GOFLAGS=-mod=readonly go list -m -f '{{.Dir}}' "$path@$version" </dev/null)" \
            || die "module $path $version is not in the module cache"
        if [ ! -d "$DIR" ]; then
            die "module $path $version: directory $DIR not found"
        fi
        names_for_dir "$DIR" > "$WORK/names"
        if ! grep -q -E '^(LICENSE|LICENCE|COPYING)' "$WORK/names"; then
            die "module $path $version has no LICENSE, LICENCE or COPYING file in its module root"
        fi
        printf '## %s %s\n\n' "$path" "$version"
        while read -r name; do
            emit_file "$DIR" "$name"
        done < "$WORK/names"
    done < "$WORK/mods"
}

generate > "$WORK/expected"

if [ "$CHECK" -eq 0 ]; then
    cat "$WORK/expected" > "$NOTICES"
    echo "Wrote $NOTICES"
    exit 0
fi

if [ ! -f "$NOTICES" ]; then
    die "THIRD-PARTY-NOTICES is missing; run scripts/notices.sh"
fi
if cmp -s "$WORK/expected" "$NOTICES"; then
    echo "THIRD-PARTY-NOTICES is up to date"
    exit 0
fi
echo "THIRD-PARTY-NOTICES differs from what scripts/notices.sh writes (lines with < are expected, lines with > are in the file):" >&2
diff "$WORK/expected" "$NOTICES" | head -n 20 >&2 || true
exit 1
