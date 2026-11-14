#!/bin/sh
echo "dispatched seat=$1 ts=$(date -u +%FT%TZ)" >> dispatch.log
exit 0
