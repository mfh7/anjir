#!/usr/bin/env python3
"""PX8 Task 12 manual mutation driver (process §2.3, class (b) rows M23 and M27).

`anjirlib/core/pm_launcher.py` is class (b) by the plan's own table (`docs/plans/2026-10-18-anjir-px8.md:392`:
"core/pm_launcher.py | direct exec/tty boundary; M21, M23"), `core/seat_runner.py` and `cli/main.py` likewise
(`:391,393`). Task 12 changes no class-(a) module, so there is no mutmut run and the manual table is the whole
mutation evidence. The M27 rows are the plan's production-wiring rows (`:395`), carried here for the PM edges
Task 12 introduces: register_database, recovery before readiness, and the per-platform PM ingester before
`ended_at`.

One independent edit at a time, in this copy:
  save original bytes -> assert every anchor occurs exactly once -> apply the edit -> run each named focused U
  command under a wall-clock bound -> restore by file write (never `git checkout`) -> verify SHA-256 byte
  equality -> rerun the identical commands -> record both hashes and every exit code.

A kill must be a nonzero **assertion** naming the property; an import/environment failure is recorded as
`failed-no-named-assertion` and never counted. Every run inherits TMPDIR, so all fixture ledgers, homes and
children live below the brief's TMPDIR.

Usage: python3 mutate.py EDITS.json OUTDIR [EDIT_ID...]
"""
import hashlib, json, os, subprocess, sys

PY = sys.executable
ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), *[os.pardir] * 4))
RUN_TIMEOUT = 600


def sha(path):
    with open(path, "rb") as handle:
        return hashlib.sha256(handle.read()).hexdigest()


def run(test_file):
    """Run one focused suite with a hard wall-clock bound (a removed guard can make a hook wait forever)."""
    try:
        return subprocess.run([PY, "-B", "-m", "unittest", "discover", "-s", "tests", "-t", "tests",
                               "-p", test_file], cwd=ROOT, capture_output=True, text=True,
                              env=dict(os.environ), stdin=subprocess.DEVNULL, timeout=RUN_TIMEOUT)
    except subprocess.TimeoutExpired as expired:
        def text(value):
            if isinstance(value, bytes):
                return value.decode("utf-8", "replace")
            return value or ""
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


# A kill must be a named assertion. `sqlite3.*`/`OSError` are listed because a row that stops ingesting can make
# a later ledger read fail loudly; those are only accepted when the failing test also names its property (the
# `FAIL:`/`ERROR:` line is recorded either way and the DISPOSITIONS table is read by hand).
NAMED = ("AssertionError", "anjirlib.core.errors.AnjirError", "KeyError", "IndexError",
         "subprocess.TimeoutExpired")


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
        with open(base + ".saved", "wb") as handle:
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
                with open(f"{base}.{test_file}.mut.cmd", "w", encoding="utf-8") as handle:
                    handle.write("U " + test_file + "\n")
                with open(f"{base}.{test_file}.mut.err", "w", encoding="utf-8") as handle:
                    handle.write(mutated[test_file].stderr)
                with open(f"{base}.{test_file}.mut.out", "w", encoding="utf-8") as handle:
                    handle.write(mutated[test_file].stdout)
        finally:
            with open(target, "wb") as handle:
                handle.write(original)
        restored = sha(target)
        per_test = {}
        rerun = {}
        for test_file in tests:
            rerun[test_file] = run(test_file)
            with open(f"{base}.{test_file}.rerun.err", "w", encoding="utf-8") as handle:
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
