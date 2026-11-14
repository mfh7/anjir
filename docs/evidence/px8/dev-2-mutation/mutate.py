#!/usr/bin/env python3
"""PX8 Task 2 manual mutation driver (process §2.3 class (b) rows M4-M9, M28).

One independent edit at a time: save bytes -> edit -> run the named focused U command -> restore by file
write (never `git checkout`) -> rerun the identical command -> record hashes and the decisive assertion.

Usage: python3 mutate.py EDITS.json OUTDIR
EDITS.json: [{"id","target","anchor","replacement","command","label","expect"}...]
`anchor` must occur exactly once in the target, so a stale anchor fails loudly instead of silently no-oping.
"""
import hashlib, json, os, subprocess, sys

PY = "/Users/user/.anjir/venv/bin/python"
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
U = {"M4": "test_context.py", "M4s": "test_seat_sandbox.py", "M5": "test_seat_sandbox.py",
     "M6": "test_seat_sandbox.py", "M7": "test_seat_sandbox.py", "M8": "test_seat_sandbox.py",
     "M9": "test_seat_sandbox.py", "M28": "test_seat_sandbox.py", "M4r": "test_refresh.py"}


def sha(path):
    with open(path, "rb") as f:
        return hashlib.sha256(f.read()).hexdigest()


def run(test_file):
    return subprocess.run([PY, "-B", "-m", "unittest", "discover", "-s", "tests", "-t", "tests",
                           "-p", test_file], cwd=ROOT, capture_output=True, text=True,
                          stdin=subprocess.DEVNULL, timeout=1800)


def main():
    edits_path, outdir = sys.argv[1], sys.argv[2]
    os.makedirs(outdir, exist_ok=True)
    with open(edits_path) as f:
        edits = json.load(f)
    summary = []
    for edit in edits:
        target = os.path.join(ROOT, edit["target"])
        original = open(target, "rb").read()
        text = original.decode("utf-8")
        anchor = edit["anchor"]
        count = text.count(anchor)
        if count != 1:
            summary.append({"id": edit["id"], "status": f"ANCHOR-COUNT-{count}"})
            print(f"{edit['id']}: anchor occurs {count} times -- refusing", flush=True)
            continue
        test_file = edit.get("command") or U[edit["label"]]
        base = os.path.join(outdir, edit["id"])
        with open(base + ".saved", "wb") as f:
            f.write(original)
        with open(base + ".anchor", "w") as f:
            f.write(anchor)
        try:
            with open(target, "w", encoding="utf-8") as f:
                f.write(text.replace(anchor, edit["replacement"], 1))
            mut = run(test_file)
            with open(base + ".mut.out", "w") as f:
                f.write(mut.stdout)
            with open(base + ".mut.err", "w") as f:
                f.write(mut.stderr)
        finally:
            with open(target, "wb") as f:
                f.write(original)
        restored = sha(target)
        rerun = run(test_file)
        with open(base + ".rerun.err", "w") as f:
            f.write(rerun.stderr)
        named = [ln for ln in mut.stderr.splitlines()
                 if ln.startswith("AssertionError") or ln.startswith("anjirlib.core.errors.AnjirError")
                 or "Error:" in ln and ln.startswith(("Assertion", "anjirlib"))]
        row = {
            "id": edit["id"], "target": edit["target"], "command": "U " + test_file,
            "original_sha": sha(base + ".saved"), "restored_sha": restored,
            "restore_equal": sha(base + ".saved") == restored,
            "mut_rc": mut.returncode, "rerun_rc": rerun.returncode,
            "named_assertion_lines": len(named),
            "first_failure": next((ln for ln in mut.stderr.splitlines()
                                   if ln.startswith(("AssertionError", "anjirlib.core.errors.AnjirError"))), ""),
            "status": "killed" if mut.returncode != 0 and named else (
                "failed-no-named-assertion" if mut.returncode != 0 else "SURVIVED"),
        }
        summary.append(row)
        print(f"{edit['id']}: mut_rc={mut.returncode} rerun_rc={rerun.returncode} "
              f"named={len(named)} restore_equal={row['restore_equal']} -> {row['status']}", flush=True)
    with open(os.path.join(outdir, "SUMMARY.jsonl"), "w") as f:
        for row in summary:
            f.write(json.dumps(row, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
