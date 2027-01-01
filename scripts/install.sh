#!/bin/sh
set -eu

# install.sh - Install anjir2 binary from GitHub releases
# Usage: install.sh --version X.Y.Z [--dir DIR] [--dry-run]
#
# Environment variables:
#   ANJIR2_OS       - Override OS detection (for tests)
#   ANJIR2_ARCH     - Override CPU detection (for tests)
#   ANJIR2_BASE_URL - Override base URL (for tests; file:// works with curl)
#
# For private repositories: provide ANJIR2_BASE_URL or download manually.
# This script does not implement authentication.

VERSION=""
DIR="$HOME/.local/bin"
DRY_RUN=0

usage() {
    cat <<EOF
Usage: $0 --version X.Y.Z [--dir DIR] [--dry-run]

Install anjir2 binary from GitHub releases.

Options:
  --version X.Y.Z   Version to install (required; leading 'v' is accepted)
  --dir DIR         Installation directory (default: \$HOME/.local/bin)
  --dry-run         Print plan without downloading or installing

Environment variables:
  ANJIR2_OS         Override OS detection (for tests)
  ANJIR2_ARCH       Override CPU detection (for tests)
  ANJIR2_BASE_URL   Override base URL (for tests; file:// works with curl)

For private repositories: provide ANJIR2_BASE_URL or download manually.
This script does not implement authentication.
EOF
}

die() {
    echo "Error: $1" >&2
    exit 1
}

# Parse arguments
while [ $# -gt 0 ]; do
    case "$1" in
        --version)
            [ $# -ge 2 ] || die "--version requires an argument"
            VERSION="$2"
            shift 2
            ;;
        --dir)
            [ $# -ge 2 ] || die "--dir requires an argument"
            DIR="$2"
            shift 2
            ;;
        --dry-run)
            DRY_RUN=1
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            die "Unknown option: $1"
            ;;
    esac
done

# Version is required
[ -n "$VERSION" ] || die "--version is required"

# Strip leading 'v' from version
VERSION="${VERSION#v}"

# Determine OS
if [ -n "${ANJIR2_OS:-}" ]; then
    OS="$ANJIR2_OS"
else
    OS_RAW="$(uname -s)"
    case "$OS_RAW" in
        Darwin)  OS="darwin" ;;
        Linux)   OS="linux" ;;
        *)       die "Unsupported OS: $OS_RAW (only Darwin and Linux are supported; on Windows run scripts/install.ps1)" ;;
    esac
fi

# Validate OS (even for overrides - windows is not supported)
case "$OS" in
    darwin|linux) ;;
    *) die "Unsupported OS: $OS (only darwin and linux are supported; on Windows run scripts/install.ps1)" ;;
esac

# Determine CPU architecture
if [ -n "${ANJIR2_ARCH:-}" ]; then
    ARCH="$ANJIR2_ARCH"
else
    ARCH_RAW="$(uname -m)"
    case "$ARCH_RAW" in
        x86_64|amd64) ARCH="amd64" ;;
        arm64|aarch64) ARCH="arm64" ;;
        *)             die "Unsupported CPU: $ARCH_RAW (only x86_64/amd64 and arm64/aarch64 are supported)" ;;
    esac
fi

# Validate ARCH (even for overrides)
case "$ARCH" in
    amd64|arm64) ;;
    *) die "Unsupported CPU: $ARCH (only amd64 and arm64 are supported)" ;;
esac

# Base URL
BASE_URL="${ANJIR2_BASE_URL:-https://github.com/mfh7/anjir/releases/download/v$VERSION}"

# File names
ARCHIVE_NAME="anjir2_${VERSION}_${OS}_${ARCH}.tar.gz"
CHECKSUMS_NAME="checksums.txt"
ARCHIVE_URL="$BASE_URL/$ARCHIVE_NAME"
CHECKSUMS_URL="$BASE_URL/$CHECKSUMS_NAME"

# Target path
TARGET_PATH="$DIR/anjir2"

# Print plan for dry-run
if [ "$DRY_RUN" -eq 1 ]; then
    echo "Dry run mode"
    echo "============"
    echo "OS: $OS"
    echo "CPU: $ARCH"
    echo "Version: $VERSION"
    echo "Archive URL: $ARCHIVE_URL"
    echo "Checksums URL: $CHECKSUMS_URL"
    echo "Target directory: $DIR"
    echo "Target path: $TARGET_PATH"
    echo ""
    echo "Steps that would be taken:"
    echo "  1. Create directory: $DIR (if missing)"
    echo "  2. Download: $ARCHIVE_URL"
    echo "  3. Download: $CHECKSUMS_URL"
    echo "  4. Verify SHA256 checksum"
    echo "  5. Extract archive"
    echo "  6. Copy anjir2 binary to $TARGET_PATH"
    echo "  7. Set permissions: chmod 755 $TARGET_PATH"
    echo "  8. Run: $TARGET_PATH version (if OS/CPU matches this machine)"
    exit 0
fi

# Create a temp directory and ensure cleanup
WORKDIR="$(mktemp -d)"
trap 'rm -rf "$WORKDIR"' EXIT

# Create target directory if missing
mkdir -p "$DIR"

# Download files
echo "Downloading $ARCHIVE_URL..."
curl -fsSL "$ARCHIVE_URL" -o "$WORKDIR/$ARCHIVE_NAME" || die "Failed to download archive"

echo "Downloading $CHECKSUMS_URL..."
curl -fsSL "$CHECKSUMS_URL" -o "$WORKDIR/$CHECKSUMS_NAME" || die "Failed to download checksums"

# Find the checksum line for our archive
CHECKSUM_LINE="$(grep "  $ARCHIVE_NAME\$" "$WORKDIR/$CHECKSUMS_NAME" 2>/dev/null || true)"
if [ -z "$CHECKSUM_LINE" ]; then
    die "Checksum for $ARCHIVE_NAME not found in checksums.txt"
fi

EXPECTED_CHECKSUM="$(echo "$CHECKSUM_LINE" | awk '{print $1}')"

# Compute checksum (try sha256sum first, fall back to shasum -a 256)
if command -v sha256sum >/dev/null 2>&1; then
    ACTUAL_CHECKSUM="$(cd "$WORKDIR" && sha256sum "$ARCHIVE_NAME" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
    ACTUAL_CHECKSUM="$(cd "$WORKDIR" && shasum -a 256 "$ARCHIVE_NAME" | awk '{print $1}')"
else
    die "Neither sha256sum nor shasum found"
fi

# Verify checksum
if [ "$EXPECTED_CHECKSUM" != "$ACTUAL_CHECKSUM" ]; then
    echo "Expected:   $EXPECTED_CHECKSUM" >&2
    echo "Got:        $ACTUAL_CHECKSUM" >&2
    die "Checksum mismatch for $ARCHIVE_NAME"
fi

# Extract archive
echo "Extracting archive..."
tar -xzf "$WORKDIR/$ARCHIVE_NAME" -C "$WORKDIR"

# Find the extracted binary (it's in a subdirectory named anjir2_${VERSION}_${OS}_${ARCH})
EXTRACTED_DIR="$WORKDIR/anjir2_${VERSION}_${OS}_${ARCH}"
if [ ! -d "$EXTRACTED_DIR" ]; then
    die "Expected extracted directory $EXTRACTED_DIR not found"
fi

if [ ! -f "$EXTRACTED_DIR/anjir2" ]; then
    die "anjir2 binary not found in archive"
fi

# Copy binary to target atomically
# Copy to a temp file in the SAME directory, then mv -f onto TARGET_PATH (atomic rename)
# This avoids leaving a killed/cached old binary when overwriting in place
TARGET_DIR="$(dirname "$TARGET_PATH")"
TEMP_TARGET="$(mktemp "$TARGET_DIR/.anjir2.XXXXXX")"
trap 'rm -f "$TEMP_TARGET"; rm -rf "$WORKDIR"' EXIT
cp "$EXTRACTED_DIR/anjir2" "$TEMP_TARGET"
chmod 755 "$TEMP_TARGET"
mv -f "$TEMP_TARGET" "$TARGET_PATH"

# Print success message
echo "Installed: $TARGET_PATH"

# Check if DIR is on PATH
case ":$PATH:" in
    *:"$DIR":*) ;;
    *)
        echo "Note: $DIR is not on PATH. Add it with:"
        echo "  export PATH=\"$DIR:\$PATH\""
        ;;
esac

# Run version command only if OS/CPU matches this machine
if [ -z "${ANJIR2_OS:-}" ] && [ -z "${ANJIR2_ARCH:-}" ]; then
    echo "Running version check..."
    "$TARGET_PATH" version
fi