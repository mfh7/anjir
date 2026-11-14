#!/usr/bin/env python3
"""PX8 Task 14 manual mutation driver (process §2.3, class (b) rows M25 and M17).

`anjirlib/core/seat_reports.py`, `anjirlib/cli/main.py` and `tests/test_containment.py` are class (b) in the
plan's own table (`docs/plans/2026-10-18-anjir-px8.md:382` "core/seat_reports.py | detached recorder child and
host trace boundary; M14-M17, M23-M26", `:387` "cli/main.py | CLI/hooks/spawn boundary; M19, M22-M24",
`:392` M25 "query/containment shell", `:384` M17 "Mac decoder ... fail gate on marker/rate/loss/late",
`:390` "tests/test_containment.py, test_gate.py | CLI delegation/Git fixtures; M25-M26"). Task 14 changes no
class-(a) module, so there is no mutmut run: the manual table is the whole mutation evidence.

One independent edit at a time, in this copy:
  save original bytes -> assert every anchor occurs exactly once -> apply the edit -> run each named focused
  U command under a wall-clock bound -> restore by file write (never `git checkout`) -> verify SHA-256 byte
  equality -> rerun the identical commands -> record both hashes and every exit code.

A kill must be a nonzero **assertion** naming the property; an import/environment failure is recorded as
`failed-no-named-assertion` and never counted as a kill. Every run inherits TMPDIR, so all fixture homes,
fake PATHs and logs live below the brief's TMPDIR.

Usage: python3 mutate.py EDITS.json OUTDIR [EDIT_ID...]
"""
import hashlib
import json
import os
import subprocess
import sys

PY = sys.executable
ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), *[os.pardir] * 4))
RUN_TIMEOUT = 180


def sha(path):
    with open(path, "rb") as handle:
        return hashlib.sha256(handle.read()).hexdigest()


def run(test_file):
    """Run one focused suite with a hard wall-clock bound (a mutant can hang the installer)."""
    try:
        return subprocess.run([PY, "-B", "-m", "unittest", "discover", "-s", "tests", "-t", "tests",
                               "-p", test_file], cwd=ROOT, capture_output=True, text=True,
                              env=dict(os.environ), stdin=subprocess.DEVNULL, timeout=RUN_TIMEOUT)
    except subprocess.TimeoutExpired as expired:
        def text(value):
            return value.decode("utf-8", "replace") if isinstance(value, bytes) else (value or "")
        return subprocess.CompletedProcess(expired.cmd, 124, text(expired.stdout),
                                           text(expired.stderr) + f"\nTIMEOUT after {RUN_TIMEOUT}s\n")


def apply_edits(edits, original_text):
    text = original_text
    for edit in edits:
        count = text.count(edit["anchor"])
        if count != 1:
            raise SystemExit(f"anchor occurs {count} times: {edit['anchor']!r}")
        text = text.replace(edit["anchor"], edit["replacement"], 1)
    return text


# A kill must be a named assertion. The recorded FAIL/ERROR line is kept either way and the DISPOSITIONS table
# is read by hand.
NAMED = ("AssertionError", "anjirlib.core.errors.AnjirError")


def main():
    edits_path, outdir = sys.argv[1], sys.argv[2]
    only = set(sys.argv[3:])
    os.makedirs(outdir, exist_ok=True)
    with open(edits_path, encoding="utf-8") as handle:
        mutants = json.load(handle)
    summary = []
    for mutant in mutants:
        if only and mutant["id"] not in only:
            continue
        target = os.path.join(ROOT, mutant["target"])
        tests = mutant["tests"]
        original = open(target, "rb").read()
        original_text = original.decode("utf-8")
        base = os.path.join(outdir, mutant["id"])
        # The saved original bytes live under TMPDIR, never in the committed evidence tree (the brief forbids
        # committing copies of whole source files); only raw run output is retained here.
        saved_dir = os.path.join(os.environ.get("TMPDIR", outdir), "px8-t14-saved")
        os.makedirs(saved_dir, exist_ok=True)
        with open(os.path.join(saved_dir, mutant["id"] + ".saved"), "wb") as handle:
            handle.write(original)
        row = {"id": mutant["id"], "row": mutant.get("row", ""), "target": mutant["target"],
               "property": mutant.get("property", ""), "commands": ["U " + t for t in tests],
               "edits": len(mutant["edits"])}
        mutated = {}
        try:
            with open(target, "w", encoding="utf-8") as handle:
                handle.write(apply_edits(mutant["edits"], original_text))
            for test_file in tests:
                mutated[test_file] = run(test_file)
                stem = f"{base}.{test_file.replace('/', '_')}"
                with open(f"{stem}.mut.cmd", "w", encoding="utf-8") as handle:
                    handle.write("U " + test_file + "\n")
                with open(f"{stem}.mut.err", "w", encoding="utf-8") as handle:
                    handle.write(mutated[test_file].stderr)
                with open(f"{stem}.mut.out", "w", encoding="utf-8") as handle:
                    handle.write(mutated[test_file].stdout)
        finally:
            with open(target, "wb") as handle:
                handle.write(original)
        restored = sha(target)
        per_test, rerun = {}, {}
        for test_file in tests:
            rerun[test_file] = run(test_file)
            with open(f"{base}.{test_file.replace('/', '_')}.rerun.err", "w", encoding="utf-8") as handle:
                handle.write(rerun[test_file].stderr)
            result = mutated[test_file]
            assertion = [line for line in result.stderr.splitlines() if line.startswith(NAMED)]
            per_test[test_file] = {
                "mut_rc": result.returncode, "rerun_rc": rerun[test_file].returncode,
                "named_assertion_lines": len(assertion),
                "first_failure": next((line for line in result.stderr.splitlines()
                                       if line.startswith(("AssertionError", "FAIL:", "ERROR:"))), ""),
                "status": "killed-timeout" if result.returncode == 124 else (
                    "killed" if result.returncode != 0 and assertion else (
                        "failed-no-named-assertion" if result.returncode != 0 else "SURVIVED")),
            }
        statuses = [v["status"] for v in per_test.values()]
        killed = any(s in ("killed", "killed-timeout") for s in statuses)
        row.update({
            "original_sha": hashlib.sha256(original).hexdigest(), "restored_sha": restored,
            "restore_equal": hashlib.sha256(original).hexdigest() == restored,
            "per_test": per_test,
            "status": "killed" if killed else statuses[0],
        })
        summary.append(row)
        print(f"{mutant['id']}: {row['status']} restore_equal={row['restore_equal']} "
              + " ".join(f"{t}:rc={v['mut_rc']}/rerun={v['rerun_rc']}/assert={v['named_assertion_lines']}"
                         for t, v in per_test.items()), flush=True)
    with open(os.path.join(outdir, "SUMMARY-manual.jsonl"), "a", encoding="utf-8") as handle:
        for row in summary:
            handle.write(json.dumps(row, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
