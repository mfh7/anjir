"""PM gate, Task 6 fix 3: run review 3's mutants X1-X4, X6, X8 against the fix-3 tests."""
import hashlib
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(sys.argv[1])
ROWS = [
    ("X1", "ui/src/api.ts", "for (const fn of haltHooks) fn();", ""),
    ("X2", "ui/src/live.ts", "onHalt(stopLive);", ""),
    ("X3", "ui/src/api.ts", 'if (h.kind === "unauthorized") return halt();', ""),
    ("X4", "ui/src/api.ts", "slice.trim()", "slice"),
    ("X6", "ui/src/api.ts", "h.startsWith(prefix) && h.length > prefix.length", "h.startsWith(prefix)"),
    ("X8", "ui/src/live.ts", "ctl?.abort();", ""),
]


def run_tests():
    try:
        p = subprocess.run(
            ["node", "--test", "--test-timeout=120000", "test/*.test.ts"],
            cwd=ROOT / "ui", capture_output=True, text=True, timeout=600, stdin=subprocess.DEVNULL,
        )
    except subprocess.TimeoutExpired:
        return "timeout", ""
    tail = [l for l in p.stdout.splitlines() if l.startswith(("# tests", "# pass", "# fail"))]
    return p.returncode, " ".join(tail)


rc, s = run_tests()
print("baseline", rc, s, flush=True)
assert rc == 0
bad = []
for name, rel, old, new in ROWS:
    f = ROOT / rel
    orig = f.read_bytes()
    sha = hashlib.sha256(orig).hexdigest()
    text = orig.decode()
    assert text.count(old) == 1, (name, "anchor count")
    f.write_text(text.replace(old, new, 1))
    try:
        rc, s = run_tests()
    finally:
        f.write_bytes(orig)
    ok = hashlib.sha256(f.read_bytes()).hexdigest() == sha
    killed = rc != 0
    print(name, "KILLED" if killed else "SURVIVED", rc, s, "restored" if ok else "RESTORE-FAIL", flush=True)
    if not killed or not ok:
        bad.append(name)
rc, s = run_tests()
print("final", rc, s, flush=True)
print("RESULT bad=", bad)
