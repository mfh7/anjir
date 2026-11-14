#!/bin/sh
# PX8 spec §12: `sh scripts/containment.sh ROOT SLICE STAMP` -- exactly three arguments.
#
# A pure delegation to the installed `anjir containment` wrapper on PATH. It performs no path or brief scan and
# needs no scratch directory, brief store, temp root or owner override: the ledger query is the whole check.
# stdout, stderr and the exit code are the query's own (0 pass, 1 fail, 2 bad/unreadable input or an active row).
set -u

if [ "$#" -ne 3 ]; then
    echo "usage: sh containment.sh ROOT SLICE STAMP" >&2
    exit 2
fi

exec anjir containment --root "$1" --slice "$2" --stamp "$3"
