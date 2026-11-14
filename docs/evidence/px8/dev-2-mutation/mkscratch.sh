#!/bin/sh
# PX8 Task 2 class-(a) mutmut scratch-copy builder (process §2.3(a), plan §"Mutation classification").
# Copies the tree minus .git/.devrun/mutants/__pycache__/testdata into an outside-git TMPDIR copy and
# replaces only the scratch pyproject's [tool.mutmut] block with the plan's exact four-line block.
set -eu
module="$1"; tests_dir="$2"; dest="$3"
ROOT="/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-px8-2"
mkdir -p "$dest"
rsync -a --exclude='.git' --exclude='.devrun' --exclude='mutants' --exclude='__pycache__' \
      --exclude='testdata' --exclude='BRIEF.md' --exclude='DONE.md' "$ROOT/" "$dest/"
{
  echo
  echo '[tool.mutmut]'
  echo 'paths_to_mutate = ["."]'
  printf 'only_mutate = ["%s"]\n' "$module"
  printf 'tests_dir = [%s]\n' "$tests_dir"
} >> "$dest/pyproject.toml"
tail -6 "$dest/pyproject.toml"
