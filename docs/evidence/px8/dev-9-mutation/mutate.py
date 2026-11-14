#!/usr/bin/env python3
"""PX8 Task 9 manual mutation driver (process §2.3, class (b) rows M18/M19/M20).

`anjirlib/core/seat_runner.py`, `anjirlib/core/seat_recorder.py`, `anjirlib/cli/main.py` and the migrated
`tests/test_seat_{runner,runs_process,actor,occupancy}.py` are class (b) by the plan's own table (socket,
peer, spawn, daemon, CLI and process-assertion boundaries). No class-(a) module changes in Task 9, so there is
no mutmut run.

One independent edit at a time, in this copy:
  save original bytes -> assert each anchor occurs exactly once -> apply the edit -> run the named focused U
  command under a wall-clock bound -> restore by file write (never `git checkout`) -> verify byte equality ->
  rerun the identical command -> record both hashes and both exit codes.

A kill must be a nonzero **assertion** naming the property; an import/environment failure is recorded as
`failed-no-named-assertion` and never counted. Every run inherits TMPDIR, so all fixture endpoints, ledgers,
homes and children live below the brief's TMPDIR.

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
    """Run the focused suite with a hard wall-clock bound (a removed check can make a test wait forever)."""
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


NAMED = ("AssertionError", "anjirlib.core.errors.AnjirError", "sqlite3.", "KeyError", "IndexError",
         "subprocess.TimeoutExpired", "OSError")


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
        test_file = mutant.get("test", "test_seat_runs_process.py")
        original = open(target, "rb").read()
        original_text = original.decode("utf-8")
        base = os.path.join(outdir, mutant["id"])
        with open(base + ".saved", "wb") as handle:
            handle.write(original)
        row = {"id": mutant["id"], "row": mutant.get("row", ""), "target": mutant["target"],
               "property": mutant.get("property", ""), "command": "U " + test_file,
               "edits": len(mutant["edits"])}
        try:
            with open(target, "w", encoding="utf-8") as handle:
                handle.write(apply_edits(mutant["edits"], original_text))
            mutated = run(test_file)
            with open(base + ".mut.cmd", "w", encoding="utf-8") as handle:
                handle.write("U " + test_file + "\n")
            with open(base + ".mut.err", "w", encoding="utf-8") as handle:
                handle.write(mutated.stderr)
            with open(base + ".mut.out", "w", encoding="utf-8") as handle:
                handle.write(mutated.stdout)
        finally:
            with open(target, "wb") as handle:
                handle.write(original)
        restored = sha(target)
        rerun = run(test_file)
        with open(base + ".rerun.err", "w", encoding="utf-8") as handle:
            handle.write(rerun.stderr)
        assertion = [line for line in mutated.stderr.splitlines() if line.startswith(NAMED)]
        row.update({
            "original_sha": hashlib.sha256(original).hexdigest(), "restored_sha": restored,
            "restore_equal": hashlib.sha256(original).hexdigest() == restored,
            "mut_rc": mutated.returncode, "rerun_rc": rerun.returncode,
            "named_assertion_lines": len(assertion),
            "first_failure": next((line for line in mutated.stderr.splitlines()
                                   if line.startswith(("AssertionError", "FAIL:", "ERROR:"))), ""),
            "timed_out": mutated.returncode == 124,
            "status": "killed-timeout" if mutated.returncode == 124 else (
                "killed" if mutated.returncode != 0 and assertion else (
                    "failed-no-named-assertion" if mutated.returncode != 0 else "SURVIVED")),
        })
        summary.append(row)
        print(f"{mutant['id']}: mut_rc={mutated.returncode} rerun_rc={rerun.returncode} "
              f"assert={len(assertion)} restore_equal={row['restore_equal']} -> {row['status']}", flush=True)
    with open(os.path.join(outdir, "SUMMARY-manual.jsonl"), "a", encoding="utf-8") as handle:
        for row in summary:
            handle.write(json.dumps(row, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
