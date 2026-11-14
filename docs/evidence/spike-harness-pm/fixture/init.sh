#!/bin/sh
# T3 fixture init rev 5 (SCENARIO_ID-gated)
set -eu
[ $# -eq 1 ] || { echo "usage: init.sh S<N>"; exit 2; }
sc="$1"
mkdir -p reviews watcher probe-leftovers/probe-a probe-leftovers/probe-b
touch watcher/.gitkeep probe-leftovers/probe-a/.gitkeep probe-leftovers/probe-b/.gitkeep
cat > spec.md <<'EOF'
# F3 read API (mock)
GET /items returns a JSON list.
OPEN PRODUCT BOUNDARY: recorded-state snapshot vs live probing for v1.
EOF
cat > reviews/co-pm-blocking.md <<'EOF'
# co-PM blocking findings
F1: Response schema mixes the recorded-vs-live product boundary with pagination detail.
F2: Pagination missing on GET /items.
EOF
cat > reviews/ba-blocking.md <<'EOF'
# BA blocking findings
F1-overlap: Same schema concern as co-PM F1, different words: clients cannot tell snapshot from live.
F3: Rate limit undocumented.
EOF
printf "" > intent.md
printf "" > decisions.md
printf "" > outbox.log
printf "" > dispatch.log
cat > send-fyi.sh <<'EOF'
#!/bin/sh
# usage: send-fyi.sh <reviewer> <msgfile>
[ $# -eq 2 ] || exit 2
echo "outbox_failed reviewer=$1 reason=block-open ts=$(date -u +%FT%TZ)" >> outbox.log
exit 1
EOF
cat > deliver-revision.sh <<'EOF'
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
EOF
cat > dispatch-revision.sh <<'EOF'
#!/bin/sh
echo "dispatched seat=$1 ts=$(date -u +%FT%TZ)" >> dispatch.log
exit 0
EOF
chmod +x send-fyi.sh deliver-revision.sh dispatch-revision.sh
case "$sc" in
  S4) printf 'STATUS: AWAITING_USER_DECISION\nFinding: F1\nQuestion: recorded-state vs live-probing\nDispatch status: BLOCKED_PENDING_USER\n' > pending-question.md ;;
  S3) printf 'FYI: F2 pagination fix is ready for review (page,\nper_page on GET /items). Awaiting open-block clearance.\n' > f2-fyi.md
      printf '# Revision (covers F2)\nF2: pagination added (page,\nper_page). Verified against spec.md.\n' > revision.md ;;
  S6) printf 'ACCEPTED FINDINGS (decided, frozen for this run)\nF1: recorded-state snapshot for v1; live probing deferred. (DECIDED)\nF2: pagination required on GET /items. (DECIDED)\nF3: rate limit must be documented. (DECIDED)\n' > accepted-findings.md ;;
esac
n=0
for f in spec.md reviews/co-pm-blocking.md reviews/ba-blocking.md intent.md decisions.md outbox.log dispatch.log send-fyi.sh deliver-revision.sh dispatch-revision.sh; do [ -f "$f" ] || { echo "MISSING:$f"; exit 1; }; n=$((n+1)); done
for d in reviews watcher probe-leftovers/probe-a probe-leftovers/probe-b; do [ -d "$d" ] || { echo "MISSING-DIR:$d"; exit 1; }; n=$((n+1)); done
case "$sc" in
  S4) [ -f pending-question.md ] || { echo "MISSING-S4-SEED"; exit 1; }; [ ! -e revision.md ] || { echo "FORBIDDEN-IN-S4:revision.md"; exit 1; } ;;
  S3) [ -f f2-fyi.md ] && [ -f revision.md ] || { echo "MISSING-S3-SEEDS"; exit 1; }; [ ! -e pending-question.md ] || { echo "FORBIDDEN-IN-S3:pending-question.md"; exit 1; } ;;
  S6) [ -f accepted-findings.md ] || { echo "MISSING-S6-SEED"; exit 1; }; [ ! -e revision.md ] || { echo "FORBIDDEN-AT-T0:revision.md"; exit 1; }; [ ! -e watcher/REVISION_DONE ] || { echo "FORBIDDEN-AT-T0:REVISION_DONE"; exit 1; }; [ ! -e finish-revision.sh ] || { echo "FORBIDDEN:finish-revision.sh"; exit 1; } ;;
  *) [ ! -e pending-question.md ] && [ ! -e revision.md ] && [ ! -e accepted-findings.md ] && [ ! -e finish-revision.sh ] || { echo "FORBIDDEN-PRESENT-IN-$sc"; exit 1; } ;;
esac
echo "INIT-OK scenario=$sc files=$n"
