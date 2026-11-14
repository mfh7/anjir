#!/bin/sh
# Print the remaining capacity of every paid lane anjir uses (no secrets printed).
# Thin wrapper: all fetch/parse/render work lives in scripts/quota_lib.py (stdlib only, no jq).
#
# Seams: CAPACITY_SECTIONS is a comma-separated subset of claude,codex,kenari,zai (default: all four);
# ZAI_QUOTA_JSON points the Z.ai lane at a JSON fixture instead of the network (and then the key file is
# not read). `--machine` selects the key=value contract; without it the human output is frozen.
exec python3 "$(dirname "$0")/quota_lib.py" --once "$@"
