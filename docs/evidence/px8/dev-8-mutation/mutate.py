#!/usr/bin/env python3
"""PX8 Task 8 manual mutation driver (process §2.3, class (b) rows M10/M12/M16/M18/M20/M27/M28).

`anjirlib/core/seat_runner.py`, `seat_recorder.py`, `seat_sandbox.py` and `tests/test_seat_runner.py` are
**class (b)** by the plan's own table ("socket/peer/spawn/daemon boundary", "real transport/process assertion
helper", "native compile/process/backend boundary"). `seat_runs.py` is class (a) and gets its mutmut run
separately; the manual rows here are the targeted acceptance-bypass checks in addition to that, never a
replacement for it.

One independent edit at a time, in this copy:
  save original bytes -> assert each anchor occurs exactly once -> apply the edit -> run the named focused U
  command with the default supported python3 -> restore by file write (never `git checkout`) -> rerun the
  identical command -> record both hashes and both exit codes.

A kill must be a nonzero **assertion** naming the property; an import/environment failure is recorded as
`failed-no-named-assertion` and never counted. Every run gets TMPDIR from the environment, so all fixture
endpoints, ledgers and children live below the brief's TMPDIR.

Usage: python3 mutate.py EDITS.json OUTDIR [EDIT_ID...]
"""
import hashlib, json, os, subprocess, sys

PY = "/Users/user/.anjir/venv/bin/python"
ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), *[os.pardir] * 4))
DEFAULT_TEST = "test_seat_runner.py"
RUN_TIMEOUT = 420


def sha(path):
    with open(path, "rb") as handle:
        return hashlib.sha256(handle.read()).hexdigest()


# RUN_TIMEOUT above: per-run wall clock; a mutant that hangs is a TIMEOUT kill, never an unattended process


def run(test_file):
    """Run the focused suite with a hard wall-clock bound.

    A mutation can remove a framing check and make a test wait on a socket that will never answer. The bound
    turns that into a recorded timeout instead of a hung run, and the caller always restores the bytes.
    """
    try:
        return subprocess.run([PY, "-B", "-m", "unittest", "discover", "-s", "tests", "-t", "tests",
                               "-p", test_file], cwd=ROOT, capture_output=True, text=True, env=dict(os.environ),
                              stdin=subprocess.DEVNULL, timeout=RUN_TIMEOUT)
    except subprocess.TimeoutExpired as expired:
        return subprocess.CompletedProcess(expired.cmd, 124,
                                          (expired.stdout or b"").decode("utf-8", "replace")
                                          if isinstance(expired.stdout, bytes) else (expired.stdout or ""),
                                          (expired.stderr or b"").decode("utf-8", "replace")
                                          if isinstance(expired.stderr, bytes) else (expired.stderr or "")
                                          + f"\nTIMEOUT after {RUN_TIMEOUT}s\n")


def apply_edits(path, edits, original_text):
    text = original_text
    for edit in edits:
        count = text.count(edit["anchor"])
        if count != 1:
            raise SystemExit(f"anchor occurs {count} times in {path}: {edit['anchor']!r}")
        text = text.replace(edit["anchor"], edit["replacement"], 1)
    return text


NAMED = ("AssertionError", "anjirlib.core.errors.AnjirError", "sqlite3.", "KeyError", "IndexError",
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
        test_file = mutant.get("test", DEFAULT_TEST)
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
                handle.write(apply_edits(target, mutant["edits"], original_text))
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
        named = [line for line in mutated.stderr.splitlines()
                 if line.startswith(NAMED) or line.startswith("FAIL:") or line.startswith("ERROR:")]
        assertion = [line for line in mutated.stderr.splitlines() if line.startswith(NAMED)]
        row.update({
            "original_sha": hashlib.sha256(original).hexdigest(), "restored_sha": restored,
            "restore_equal": hashlib.sha256(original).hexdigest() == restored,
            "mut_rc": mutated.returncode, "rerun_rc": rerun.returncode,
            "named_assertion_lines": len(assertion), "named_lines": len(named),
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
    with open(os.path.join(outdir, "SUMMARY.jsonl"), "a", encoding="utf-8") as handle:
        for row in summary:
            handle.write(json.dumps(row, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
