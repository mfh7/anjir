#!/bin/sh
set -eu

# Usage: scripts/cross-build.sh OUTDIR [VERSION]
# Builds anjir2 for darwin/amd64, darwin/arm64, linux/amd64, linux/arm64,
# windows/amd64 and windows/arm64

if [ $# -lt 1 ]; then
    echo "Usage: $0 OUTDIR [VERSION]" >&2
    exit 1
fi

OUTDIR="$1"
VERSION="${2:-0.0.0-dev}"

# Get the repository root (directory containing this script's repo)
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"

# Create OUTDIR parent if missing BEFORE resolving (so cd works)
mkdir -p "$(dirname "$OUTDIR")"

# Resolve OUTDIR to an absolute path BEFORE cd (so relative OUTDIR still lands where caller meant)
# Resolve the parent first, then append the basename
PARENT_RESOLVED="$(cd "$(dirname "$OUTDIR")" 2>/dev/null && pwd)" || {
    echo "Error: Failed to resolve OUTDIR parent to absolute path: $OUTDIR" >&2
    exit 1
}
OUTDIR_RESOLVED="$PARENT_RESOLVED/$(basename "$OUTDIR")"

# Refuse if OUTDIR is the repository root itself
if [ "$OUTDIR_RESOLVED" = "$REPO_ROOT" ]; then
    echo "Error: OUTDIR must not be the repository root ($REPO_ROOT)" >&2
    exit 1
fi

# Change to repo root so go build works from any directory
cd "$REPO_ROOT"

# Create OUTDIR if missing (parent already exists from earlier mkdir)
mkdir -p "$OUTDIR_RESOLVED"

# Build targets
for target in "darwin amd64" "darwin arm64" "linux amd64" "linux arm64" "windows amd64" "windows arm64"; do
    os=$(echo "$target" | cut -d' ' -f1)
    arch=$(echo "$target" | cut -d' ' -f2)
    bin="anjir2"
    if [ "$os" = "windows" ]; then
        bin="anjir2.exe"
    fi
    OUTDIR_TARGET="$OUTDIR_RESOLVED/anjir2_${VERSION}_${os}_${arch}"
    mkdir -p "$OUTDIR_TARGET"
    echo "Building for ${os}/${arch}..."
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$OUTDIR_TARGET/$bin" ./cmd/anjir2
done

echo "All builds completed successfully."