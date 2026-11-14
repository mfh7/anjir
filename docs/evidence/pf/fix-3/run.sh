#!/bin/sh
# run.sh NAME -- run one bounded command and record it with a UTC timestamp under .devrun/pf/dev/.
# Usage: .devrun/pf/dev/run.sh <name> <bound-seconds> <command...>
name=$1; bound=$2; shift 2
stamp=$(date -u +%Y%m%dT%H%M%SZ)
cmdlog=".devrun/pf/dev/$name.cmd"
outlog=".devrun/pf/dev/$name.out"
{
  echo "# name: $name"
  echo "# utc: $stamp"
  echo "# cwd: $(pwd)"
  echo "# bound: ${bound}s"
  printf '%s\n' "# command:" "$*"
} > "$cmdlog"
perl -e 'alarm shift; exec @ARGV' "$bound" "$@" > "$outlog.raw" 2>&1 < /dev/null
rc=$?
# Strip trailing whitespace only: unittest's verbose "... " line ends with a space, which would make
# `git diff --check` report the stored evidence. The text is otherwise byte-verbatim.
sed -e 's/[[:space:]]*$//' "$outlog.raw" > "$outlog"
rm -f "$outlog.raw"
{
  echo "# name: $name"
  echo "# utc: $(date -u +%Y%m%dT%H%M%SZ) (start $stamp)"
  echo "# exit: $rc"
  echo "# command:"
  echo "$*"
  echo "# output: $outlog"
} >> "$cmdlog"
echo "rc=$rc name=$name out=$outlog"
