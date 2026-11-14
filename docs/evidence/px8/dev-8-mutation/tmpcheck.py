#!/usr/bin/env python3
"""List direct children of the host temp roots born at/after this run's start (Task 7's recorder check).

Read-only: it stats directory entries and prints them. Every path it is given is inspected, never created,
moved or removed; no redirect target is ever outside this seat's TMPDIR or the copy's `.devrun/`.
"""
import os, sys, time

START = float(sys.argv[1]) if len(sys.argv) > 1 else None
ROOTS = ["/private/tmp", "/private/tmp/anjir", "/private/tmp/anjir-ctl"]


def birth(path):
    info = os.lstat(path)
    return getattr(info, "st_birthtime", info.st_ctime)


for root in ROOTS:
    print(f"== {root}")
    if not os.path.isdir(root):
        print("   (absent)")
        continue
    entries = sorted(os.listdir(root))
    print(f"   entries={len(entries)}")
    for name in entries:
        path = os.path.join(root, name)
        try:
            when = birth(path)
        except OSError:
            continue
        if START is None or when >= START:
            print(f"   NEW {time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime(when))} {name}")
