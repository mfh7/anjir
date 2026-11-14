#!/bin/sh
# The pre-fix fixture bound its socket under /tmp; prove no such path exists now and name where it does.
echo "# /tmp/anjir-test-*.sock:"
ls -la /tmp/anjir-test-*.sock 2>&1 | head
echo "# /private/tmp/anjir-test-*.sock:"
ls -la /private/tmp/anjir-test-*.sock 2>&1 | head
echo "# sockets under this TMPDIR:"
find "$TMPDIR" -maxdepth 1 -name "*.sock" -print 2>/dev/null
