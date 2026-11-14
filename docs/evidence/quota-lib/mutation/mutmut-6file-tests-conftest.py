"""Pytest conftest for the mutmut harness: the mutants/ tree lacks nested docs/ files
that test_capacity_human replays as committed golden evidence. Copy them from the
origin repository (REPO_ORIGIN env) into the mutants tree at collection time."""
import os
import shutil

origin = os.environ.get("REPO_ORIGIN")
if origin:
    golden = os.path.join(origin, "docs", "evidence", "quota-lib", "t6-golden-numbers.txt")
    dest = os.path.join("docs", "evidence", "quota-lib", "t6-golden-numbers.txt")
    if os.path.isfile(golden) and not os.path.isfile(dest):
        os.makedirs(os.path.dirname(dest), exist_ok=True)
        shutil.copy(golden, dest)
