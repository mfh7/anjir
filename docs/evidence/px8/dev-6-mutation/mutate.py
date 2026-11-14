#!/usr/bin/env python3
"""PX8 Task 6 manual mutation driver (process §2.3, class (b) rows M2c/M16/M17).

`anjirlib/core/seat_reports.py` is class (b) by the plan's own table (line 339: "detached recorder child and
host trace boundary; M14–M17, M23–M26"), and `tests/test_seat_reports.py` is class (b) too (line 347). Task 6
changes no class-(a) module, so the manual table applies and no mutmut run is made here.

One mutant at a time, in this copy:
  save bytes -> apply each edit (each anchor must occur exactly once) -> run the named focused U command ->
  restore by file write (never `git checkout`) -> rerun the identical command -> record both hashes.

Every run gets its ledger, stream, recorder home and fixture directory below TMPDIR (the carriers use
`tempfile`, which honours TMPDIR; the recorder fixtures are spawned python scripts, never `/usr/bin/log`).

Usage: python3 mutate.py EDITS.json OUTDIR
"""
import hashlib, json, os, subprocess, sys

PY = "/Users/user/.anjir/venv/bin/python"
ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), *[os.pardir] * 4))
TEST_FILE = "test_seat_reports.py"


def sha(path):
    with open(path, "rb") as handle:
        return hashlib.sha256(handle.read()).hexdigest()


def run():
    env = dict(os.environ)
    return subprocess.run([PY, "-B", "-m", "unittest", "discover", "-s", "tests", "-t", "tests",
                           "-p", TEST_FILE], cwd=ROOT, capture_output=True, text=True, env=env,
                          stdin=subprocess.DEVNULL, timeout=1800)


def apply_edits(path, edits, original_text):
    """Apply every edit in memory; refuse an anchor that does not occur exactly once."""
    text = original_text
    for edit in edits:
        count = text.count(edit["anchor"])
        if count != 1:
            raise SystemExit(f"anchor occurs {count} times in {path}: {edit['anchor']!r}")
        text = text.replace(edit["anchor"], edit["replacement"], 1)
    return text


def main():
    edits_path, outdir = sys.argv[1], sys.argv[2]
    os.makedirs(outdir, exist_ok=True)
    with open(edits_path, encoding="utf-8") as handle:
        mutants = json.load(handle)
    summary = []
    for mutant in mutants:
        target = os.path.join(ROOT, mutant["target"])
        original = open(target, "rb").read()
        original_text = original.decode("utf-8")
        base = os.path.join(outdir, mutant["id"])
        with open(base + ".saved", "wb") as handle:
            handle.write(original)
        row = {"id": mutant["id"], "row": mutant.get("row", ""), "target": mutant["target"],
               "property": mutant.get("property", ""), "command": "U " + TEST_FILE,
               "edits": len(mutant["edits"])}
        try:
            with open(target, "w", encoding="utf-8") as handle:
                handle.write(apply_edits(target, mutant["edits"], original_text))
            mutated = run()
            with open(base + ".mut.err", "w", encoding="utf-8") as handle:
                handle.write(mutated.stderr)
            with open(base + ".mut.out", "w", encoding="utf-8") as handle:
                handle.write(mutated.stdout)
        finally:
            with open(target, "wb") as handle:
                handle.write(original)
        restored = sha(target)
        rerun = run()
        with open(base + ".rerun.err", "w", encoding="utf-8") as handle:
            handle.write(rerun.stderr)
        named = [line for line in mutated.stderr.splitlines()
                 if line.startswith(("AssertionError", "anjirlib.core.errors.AnjirError", "sqlite3."))]
        row.update({
            "original_sha": hashlib.sha256(original).hexdigest(), "restored_sha": restored,
            "restore_equal": hashlib.sha256(original).hexdigest() == restored,
            "mut_rc": mutated.returncode, "rerun_rc": rerun.returncode,
            "named_assertion_lines": len(named),
            "first_failure": next((line for line in mutated.stderr.splitlines()
                                   if line.startswith(("AssertionError", "sqlite3.", "FAIL:"))), ""),
            "status": "killed" if mutated.returncode != 0 and named else (
                "failed-no-named-assertion" if mutated.returncode != 0 else "SURVIVED"),
        })
        summary.append(row)
        print(f"{mutant['id']}: mut_rc={mutated.returncode} rerun_rc={rerun.returncode} "
              f"named={len(named)} restore_equal={row['restore_equal']} -> {row['status']}", flush=True)
    with open(os.path.join(outdir, "SUMMARY.jsonl"), "w", encoding="utf-8") as handle:
        for row in summary:
            handle.write(json.dumps(row, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
