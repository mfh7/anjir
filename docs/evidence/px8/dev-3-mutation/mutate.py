#!/usr/bin/env python3
"""PX8 Task 3 manual mutation driver (process §2.3 class (b) rows M10, M11, M12).

Class (b): `anjirlib/core/seat_sandbox.py`, `anjirlib/core/native/seat_sandbox_check.c` and
`tests/test_seat_sandbox.py` sit on the backend/compile/process boundary, so the plan assigns them the manual
table, not mutmut.

One mutant at a time, in this copy:
  save bytes -> apply each edit (each anchor must occur exactly once) -> run the named focused U command ->
  restore by file write (never `git checkout`) -> rerun the identical command -> record both hashes.

A mutant may carry several edits. That is required by the binding runtime-roots rule: a mutant that bypasses
the provider writes to a production root, so the copy first gets an inert redirect constant pointing at this
run's TMPDIR and the mutant then uses that constant. `pre_edits` are applied and proved green on their own
before the mutant edit, so a kill is never attributed to the redirect.

Usage: python3 mutate.py EDITS.json OUTDIR
EDITS.json: [{"id","target","edits":[{"anchor","replacement"}...],"pre_edits":[...],"expect"}...]
"""
import hashlib, json, os, subprocess, sys

PY = "/Users/user/.anjir/venv/bin/python"
ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                    *[os.pardir] * 5))
TEST_FILE = "test_seat_sandbox.py"


def sha(path):
    with open(path, "rb") as handle:
        return hashlib.sha256(handle.read()).hexdigest()


def run():
    return subprocess.run([PY, "-B", "-m", "unittest", "discover", "-s", "tests", "-t", "tests",
                           "-p", TEST_FILE], cwd=ROOT, capture_output=True, text=True,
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
        pre = mutant.get("pre_edits") or []
        row = {"id": mutant["id"], "target": mutant["target"], "expect": mutant.get("expect", ""),
               "command": "U " + TEST_FILE, "pre_edits": len(pre), "edits": len(mutant["edits"])}
        try:
            if pre:
                with open(target, "w", encoding="utf-8") as handle:
                    handle.write(apply_edits(target, pre, original_text))
                pre_run = run()
                with open(base + ".pre.err", "w", encoding="utf-8") as handle:
                    handle.write(pre_run.stderr)
                row["pre_rc"] = pre_run.returncode
                if pre_run.returncode != 0:
                    row["status"] = "PRE-STEP-NOT-INERT"
                    summary.append(row)
                    print(f"{mutant['id']}: pre-step is not inert (rc={pre_run.returncode})", flush=True)
                    continue
                base_text = apply_edits(target, pre, original_text)
            else:
                row["pre_rc"] = None
                base_text = original_text
            with open(target, "w", encoding="utf-8") as handle:
                handle.write(apply_edits(target, mutant["edits"], base_text))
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
                 if line.startswith(("AssertionError", "anjirlib.core.errors.AnjirError"))
                 or line.startswith("FAILED (") or line.startswith("ERROR: ")]
        row.update({
            "saved_sha": sha(base + ".saved"), "restored_sha": restored,
            "restore_equal": sha(base + ".saved") == restored,
            "mut_rc": mutated.returncode, "rerun_rc": rerun.returncode,
            "named_assertion_lines": len(named),
            "first_failure": next((line for line in mutated.stderr.splitlines()
                                   if line.startswith(("AssertionError",
                                                       "anjirlib.core.errors.AnjirError"))), ""),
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
