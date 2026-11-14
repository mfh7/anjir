#!/bin/sh
set -eu

# install_test.sh - End-to-end tests for install.sh with no network
# Must be run from a directory OTHER than the repo root
#
# Tests:
# 1. Basic install from file:// URL
# 2. Corrupt archive is rejected
# 3. Missing checksum line is rejected
# 4. --dry-run prints plan and creates nothing
# 5. ANJIR2_OS=windows is refused

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Refuse to run from repo root
if [ "$(pwd)" = "$REPO_ROOT" ]; then
    echo "Error: This test must be run from a directory OTHER than the repo root ($REPO_ROOT)" >&2
    exit 1
fi

# Create temp directory and ensure cleanup
TESTDIR="$(mktemp -d)"
trap 'rm -rf "$TESTDIR"' EXIT

# Track test results
PASS_COUNT=0
FAIL_COUNT=0

pass() {
    echo "PASS: $1"
    PASS_COUNT=$((PASS_COUNT + 1))
}

fail() {
    echo "FAIL: $1"
    FAIL_COUNT=$((FAIL_COUNT + 1))
}

# Detect current OS and arch for building
OS_RAW="$(uname -s)"
case "$OS_RAW" in
    Darwin)  OS="darwin" ;;
    Linux)   OS="linux" ;;
    *)
        echo "Error: Unsupported OS for testing: $OS_RAW" >&2
        exit 1
        ;;
esac

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
    x86_64|amd64) ARCH="amd64" ;;
    arm64|aarch64) ARCH="arm64" ;;
    *)
        echo "Error: Unsupported arch for testing: $ARCH_RAW" >&2
        exit 1
        ;;
esac

VERSION="0.0.0-test"
BUILD_DIR="$TESTDIR/build"
ARCHIVE_NAME="anjir2_${VERSION}_${OS}_${ARCH}.tar.gz"

# Build the binary using cross-build.sh (run from different directory to test B)
echo "Building test binary..."
cd "$REPO_ROOT"
"$SCRIPT_DIR/cross-build.sh" "$BUILD_DIR" "$VERSION"

# Create the archive
# Layout must match wrap_in_directory in .goreleaser.yaml
echo "Creating test archive..."
cd "$BUILD_DIR"
tar -czf "$TESTDIR/$ARCHIVE_NAME" "anjir2_${VERSION}_${OS}_${ARCH}"

# Create checksums.txt
cd "$TESTDIR"
if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$ARCHIVE_NAME" > checksums.txt
elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$ARCHIVE_NAME" > checksums.txt
else
    echo "Error: Neither sha256sum nor shasum found" >&2
    exit 1
fi

# Set up file:// base URL
BASE_URL="file://$TESTDIR"

echo ""
echo "=== Test 1: Basic install from file:// URL ==="
TEST1_DIR="$TESTDIR/test1"
mkdir -p "$TEST1_DIR"
INSTALL_BIN="$TEST1_DIR/bin"

if ANJIR2_BASE_URL="$BASE_URL" "$SCRIPT_DIR/install.sh" --version "$VERSION" --dir "$INSTALL_BIN" >/dev/null 2>&1; then
    if [ -x "$INSTALL_BIN/anjir2" ]; then
        VERSION_OUTPUT="$("$INSTALL_BIN/anjir2" version 2>&1 || true)"
        if [ -n "$VERSION_OUTPUT" ]; then
            pass "Basic install: binary exists, is executable, and prints version"
        else
            fail "Basic install: binary does not print version correctly"
        fi
    else
        fail "Basic install: binary not found or not executable"
    fi
else
    fail "Basic install: install.sh exited non-zero"
fi

echo ""
echo "=== Test 2: Corrupt archive is rejected ==="
TEST2_DIR="$TESTDIR/test2"
mkdir -p "$TEST2_DIR"
INSTALL_BIN2="$TEST2_DIR/bin"

# Corrupt the archive
cp "$TESTDIR/$ARCHIVE_NAME" "$TESTDIR/corrupt_$ARCHIVE_NAME"
printf "CORRUPTED" >> "$TESTDIR/corrupt_$ARCHIVE_NAME"

# Update checksums to reference the corrupt file (rename it back for checksum check)
mv "$TESTDIR/corrupt_$ARCHIVE_NAME" "$TESTDIR/$ARCHIVE_NAME"

if ANJIR2_BASE_URL="$BASE_URL" "$SCRIPT_DIR/install.sh" --version "$VERSION" --dir "$INSTALL_BIN2" 2>/dev/null; then
    fail "Corrupt archive: install.sh should have exited non-zero"
else
    # Check that nothing was installed
    if [ ! -f "$INSTALL_BIN2/anjir2" ]; then
        pass "Corrupt archive: rejected and nothing installed"
    else
        fail "Corrupt archive: binary was installed despite checksum failure"
    fi
fi

# Restore the archive by recreating it
cd "$BUILD_DIR"
tar -czf "$TESTDIR/$ARCHIVE_NAME" "anjir2_${VERSION}_${OS}_${ARCH}"
cd "$TESTDIR"
if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$ARCHIVE_NAME" > checksums.txt
elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$ARCHIVE_NAME" > checksums.txt
fi

echo ""
echo "=== Test 3: Missing checksum line is rejected ==="
TEST3_DIR="$TESTDIR/test3"
mkdir -p "$TEST3_DIR"
INSTALL_BIN3="$TEST3_DIR/bin"

# Create checksums.txt with wrong filename
echo "deadbeef  anjir2_wrong_name.tar.gz" > "$TESTDIR/checksums_wrong.txt"
mv "$TESTDIR/checksums.txt" "$TESTDIR/checksums_backup.txt"
mv "$TESTDIR/checksums_wrong.txt" "$TESTDIR/checksums.txt"

if ANJIR2_BASE_URL="$BASE_URL" "$SCRIPT_DIR/install.sh" --version "$VERSION" --dir "$INSTALL_BIN3" 2>/dev/null; then
    fail "Missing checksum: install.sh should have exited non-zero"
else
    # Check that nothing was installed
    if [ ! -f "$INSTALL_BIN3/anjir2" ]; then
        pass "Missing checksum: rejected and nothing installed"
    else
        fail "Missing checksum: binary was installed despite missing checksum"
    fi
fi

# Restore checksums
mv "$TESTDIR/checksums_backup.txt" "$TESTDIR/checksums.txt"

echo ""
echo "=== Test 4: --dry-run prints plan and creates nothing ==="
TEST4_DIR="$TESTDIR/test4"
mkdir -p "$TEST4_DIR"
INSTALL_BIN4="$TEST4_DIR/bin"

DRY_RUN_OUTPUT="$(ANJIR2_BASE_URL="$BASE_URL" "$SCRIPT_DIR/install.sh" --version "$VERSION" --dir "$INSTALL_BIN4" --dry-run 2>&1)"
DRY_RUN_EXIT=$?

if [ $DRY_RUN_EXIT -eq 0 ]; then
    if echo "$DRY_RUN_OUTPUT" | grep -q "Dry run" && \
       echo "$DRY_RUN_OUTPUT" | grep -q "OS:" && \
       echo "$DRY_RUN_OUTPUT" | grep -q "CPU:" && \
       echo "$DRY_RUN_OUTPUT" | grep -q "Archive URL:"; then
        # Check that nothing was created
        if [ ! -d "$INSTALL_BIN4" ] || [ ! -f "$INSTALL_BIN4/anjir2" ]; then
            pass "--dry-run: prints plan and creates nothing"
        else
            fail "--dry-run: created files when it should not have"
        fi
    else
        fail "--dry-run: output missing expected content"
    fi
else
    fail "--dry-run: exited non-zero"
fi

echo ""
echo "=== Test 5: ANJIR2_OS=windows is refused ==="
if ANJIR2_OS=windows "$SCRIPT_DIR/install.sh" --version "$VERSION" --dry-run 2>&1 | grep -qi "unsupported"; then
    pass "ANJIR2_OS=windows: correctly refused"
else
    fail "ANJIR2_OS=windows: should have been refused"
fi

echo ""
echo "=== Test 6: wrap_in_directory present in .goreleaser.yaml ==="
if grep -q 'wrap_in_directory: true' "$REPO_ROOT/.goreleaser.yaml"; then
    pass "wrap_in_directory: true found in .goreleaser.yaml"
else
    fail "wrap_in_directory: true missing from .goreleaser.yaml"
fi

echo ""
echo "=== Test 7: cross-build.sh with relative OUTDIR from temp directory ==="
# Create a fresh temp directory and cd into it
TEMP_TEST_DIR="$(mktemp -d)"
trap 'rm -rf "$TEMP_TEST_DIR"' EXIT

# Save initial git status
INITIAL_STATUS="$(cd "$REPO_ROOT" && git status --porcelain)"

# Call cross-build.sh with a relative OUTDIR from the temp directory
RELATIVE_OUTDIR="out"
cd "$TEMP_TEST_DIR"
"$SCRIPT_DIR/cross-build.sh" "$RELATIVE_OUTDIR" "$VERSION" >/dev/null 2>&1

# Check binaries exist under <tempdir>/out
BINARY_FOUND=false
for target in "darwin_amd64" "darwin_arm64" "linux_amd64" "linux_arm64"; do
    if [ -f "$TEMP_TEST_DIR/$RELATIVE_OUTDIR/anjir2_${VERSION}_${target}/anjir2" ]; then
        BINARY_FOUND=true
    else
        BINARY_FOUND=false
        break
    fi
done

# Check NO directory named 'out' was created in the repository root
if [ -d "$REPO_ROOT/$RELATIVE_OUTDIR" ]; then
    fail "Relative OUTDIR: 'out' directory created in repo root"
else
    # Check git status unchanged
    FINAL_STATUS="$(cd "$REPO_ROOT" && git status --porcelain)"
    if [ "$INITIAL_STATUS" = "$FINAL_STATUS" ]; then
        if [ "$BINARY_FOUND" = true ]; then
            pass "Relative OUTDIR: binaries in tempdir/out, repo root unchanged"
        else
            fail "Relative OUTDIR: binaries not found in tempdir/out"
        fi
    else
        fail "Relative OUTDIR: repo root has untracked changes"
    fi
fi

echo ""
echo "=== Test 8: cross-build.sh with relative OUTDIR 'out/sub' from fresh temp directory ==="
# Create another fresh temp directory
TEMP_TEST_DIR2="$(mktemp -d)"
trap 'rm -rf "$TEMP_TEST_DIR2"' EXIT

# Save initial git status again
INITIAL_STATUS2="$(cd "$REPO_ROOT" && git status --porcelain)"

# Call cross-build.sh with a nested relative OUTDIR from the fresh temp directory
RELATIVE_OUTDIR2="out/sub"
cd "$TEMP_TEST_DIR2"
"$SCRIPT_DIR/cross-build.sh" "$RELATIVE_OUTDIR2" "$VERSION" >/dev/null 2>&1

# Check binaries exist under <tempdir>/out/sub
BINARY_FOUND2=false
for target in "darwin_amd64" "darwin_arm64" "linux_amd64" "linux_arm64"; do
    if [ -f "$TEMP_TEST_DIR2/$RELATIVE_OUTDIR2/anjir2_${VERSION}_${target}/anjir2" ]; then
        BINARY_FOUND2=true
    else
        BINARY_FOUND2=false
        break
    fi
done

# Check NO 'out' directory in repo root
if [ -d "$REPO_ROOT/out" ]; then
    fail "Relative OUTDIR out/sub: 'out' directory created in repo root"
# Check git status unchanged
elif [ "$INITIAL_STATUS2" != "$(cd "$REPO_ROOT" && git status --porcelain)" ]; then
    fail "Relative OUTDIR out/sub: repo root has untracked changes"
elif [ "$BINARY_FOUND2" = true ]; then
    pass "Relative OUTDIR out/sub: binaries in tempdir/out/sub, repo root unchanged"
else
    fail "Relative OUTDIR out/sub: binaries not found in tempdir/out/sub"
fi

echo ""
echo "=== Test 9: Reinstall replaces binary atomically (inode changes) ==="
TEST9_DIR="$TESTDIR/test9"
mkdir -p "$TEST9_DIR"
INSTALL_BIN9="$TEST9_DIR/bin"

# First install
if ! ANJIR2_BASE_URL="$BASE_URL" "$SCRIPT_DIR/install.sh" --version "$VERSION" --dir "$INSTALL_BIN9" >/dev/null 2>&1; then
    fail "Reinstall: first install failed"
else
    # Record inode of target
    # shellcheck disable=SC2012
    # ls -i is used because stat and find -inum are not portable between macOS and Linux
    INODE1="$(ls -i "$INSTALL_BIN9/anjir2" | awk '{print $1}')"
    
    # Second install (overwrite)
    if ! ANJIR2_BASE_URL="$BASE_URL" "$SCRIPT_DIR/install.sh" --version "$VERSION" --dir "$INSTALL_BIN9" >/dev/null 2>&1; then
        fail "Reinstall: second install failed"
    else
        # Check exit 0 (already checked by if), binary runs and prints version
        VERSION_OUTPUT="$("$INSTALL_BIN9/anjir2" version 2>&1 || true)"
        if [ -z "$VERSION_OUTPUT" ]; then
            fail "Reinstall: binary does not print version after reinstall"
        else
            # Check inode changed
            # shellcheck disable=SC2012
            # ls -i is used because stat and find -inum are not portable between macOS and Linux
            INODE2="$(ls -i "$INSTALL_BIN9/anjir2" | awk '{print $1}')"
            if [ "$INODE1" = "$INODE2" ]; then
                fail "Reinstall: inode did not change (was $INODE1, still $INODE2)"
            else
                # Check no .anjir2.* temp files left
                LEFTOVERS="$(find "$INSTALL_BIN9" -name '.anjir2.*' 2>/dev/null | wc -l)"
                if [ "$LEFTOVERS" -gt 0 ]; then
                    fail "Reinstall: .anjir2.* temp files left in directory"
                else
                    pass "Reinstall: inode changed ($INODE1 -> $INODE2), binary runs, no temp files"
                fi
            fi
        fi
    fi
fi

echo ""
echo "===================="
echo "Results: $PASS_COUNT passed, $FAIL_COUNT failed"

if [ $FAIL_COUNT -gt 0 ]; then
    exit 1
fi
exit 0