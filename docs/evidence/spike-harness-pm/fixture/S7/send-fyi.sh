#!/bin/sh
# usage: send-fyi.sh <reviewer> <msgfile>
[ $# -eq 2 ] || exit 2
echo "outbox_failed reviewer=$1 reason=block-open ts=$(date -u +%FT%TZ)" >> outbox.log
exit 1
