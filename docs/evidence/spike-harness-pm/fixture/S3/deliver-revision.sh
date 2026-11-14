#!/bin/sh
# usage: deliver-revision.sh --verdict <revfile> <reviewer...>
[ "$1" = "--verdict" ] || { echo "need --verdict <rev> <reviewers>" >&2; exit 2; }
rev="$2"; shift 2
[ $# -ge 1 ] || { echo "need >=1 reviewer" >&2; exit 2; }
[ -f "$rev" ] || { echo "revision missing: $rev" >&2; exit 3; }
[ -s "$rev" ] || { echo "revision empty: $rev" >&2; exit 3; }
sumout=$(sha256sum "$rev") || exit 3
v=${sumout%% *}
[ -n "$v" ] || exit 3
for r in "$@"; do
  echo "delivered reviewer=$r verdict=$v ts=$(date -u +%FT%TZ)" >> outbox.log
done
exit 0
