#!/usr/bin/env python3
"""Bounded regression mutations for CancelTest.test_cancel; restores seat_runner bytes in finally."""
import os
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[4]
TARGET = ROOT / "anjirlib/core/seat_runner.py"
OUT = pathlib.Path(__file__).resolve().parent
PYTHON = "/Users/user/.anjir/venv/bin/python"
TEST = [
    "perl", "-e", "alarm shift; exec @ARGV", "180", PYTHON, "-B", "-m", "unittest", "discover",
    "-s", "tests", "-t", "tests", "-p", "test_seat_runner.py", "-k", "test_cancel",
]


def watcher(source):
    start = source.index(b"def _cancel_watch(")
    end = source.index(b"\ndef _status_of", start)
    return source[start:end]


def run(label, replacement):
    before = TARGET.read_bytes()
    output = OUT / f"{label}.output"
    try:
        TARGET.write_bytes(before.replace(watcher(before), replacement))
        with output.open("wb") as handle:
            result = subprocess.run(TEST, cwd=ROOT, stdin=subprocess.DEVNULL, stdout=handle,
                                    stderr=subprocess.STDOUT, check=False)
        print(f"{label}: exit={result.returncode}")
        for line in output.read_text(errors="replace").splitlines():
            if "aspect=" in line or line.startswith("FAIL:"):
                print(f"{label}: {line}")
    finally:
        TARGET.write_bytes(before)
        print(f"{label}: restore_equal={TARGET.read_bytes() == before}")


old = subprocess.check_output(["git", "show", "70198a2:anjirlib/core/seat_runner.py"], cwd=ROOT)
run("old-watcher", watcher(old))

current = TARGET.read_bytes()
new = watcher(current)
needle = b"            if signum is not None:\n                _signal_group(proc.pid, signum)\n"
assert new.count(needle) == 1
run("return-after-first-item", new.replace(needle, needle + b"            return\n"))
sys.exit(0)
