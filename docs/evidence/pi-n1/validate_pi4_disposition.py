#!/usr/bin/env python3
"""Validate PI-N1's PI4 disposition matrix against its supplied PI4 source."""
import argparse
import hashlib
import json
import re
from collections import Counter
from pathlib import Path

ALLOWED = {"kept", "moved", "needs a decision"}
MANIFEST_NAME = "MANIFEST.md"
INPUTS = (
    "docs/specs/2026-10-22-anjir-pi4-design.md",
    "docs/evidence/pi4/rules.json",
    "docs/evidence/pi4/hooks-inventory.md",
)


def fail(message):
    raise SystemExit(message)


def cells(line):
    """Split the generator's four markdown cells, retaining escaped pipes."""
    out, current, escaped = [], [], False
    for char in line.strip().strip("|"):
        if escaped:
            current.extend(("\\", char))
            escaped = False
        elif char == "\\":
            escaped = True
        elif char == "|":
            out.append("".join(current).strip())
            current = []
        else:
            current.append(char)
    if escaped:
        current.append("\\")
    out.append("".join(current).strip())
    return out


def manifest_hashes(root):
    """Read the short, committed SHA-256/path manifest and verify its exact inputs."""
    manifest = root / MANIFEST_NAME
    try:
        text = manifest.read_text()
    except OSError as exc:
        fail(f"cannot read manifest {manifest}: {exc}")
    entries = {}
    for line in text.splitlines():
        match = re.fullmatch(r"\| `([0-9a-f]{64})` \| `([^`]+)` \|", line)
        if match:
            digest, recorded = match.groups()
            prefix = "docs/evidence/pi-n1/pi4-source/"
            if not recorded.startswith(prefix):
                fail(f"manifest path is outside pi4 source root: {recorded}")
            relative = recorded.removeprefix(prefix)
            if relative in entries:
                fail(f"manifest duplicates input: {relative}")
            entries[relative] = digest
    if set(entries) != set(INPUTS):
        fail(f"manifest inputs differ: expected {list(INPUTS)!r}, got {sorted(entries)!r}")
    for relative, expected in entries.items():
        path = root / relative
        try:
            actual = hashlib.sha256(path.read_bytes()).hexdigest()
        except OSError as exc:
            fail(f"manifest-listed input is missing/unreadable: {path}: {exc}")
        if actual != expected:
            fail(f"SHA-256 mismatch for {relative}: expected {expected}, got {actual}")


def once(rows, item, what):
    matches = [row for row in rows if row[0] == item]
    if len(matches) != 1:
        fail(f"{what} must appear exactly once: {item} ({len(matches)})")
    if matches[0][2] not in ALLOWED:
        fail(f"invalid disposition for {item}: {matches[0][2]!r}")
    return matches[0]


def read_input(path, description):
    try:
        return path.read_text()
    except OSError as exc:
        fail(f"cannot read {description} {path}: {exc}")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--pi4-root", type=Path, required=True)
    parser.add_argument("--matrix", type=Path,
                        default=Path("docs/evidence/pi-n1/pi4-disposition-matrix.md"))
    ns = parser.parse_args()
    manifest_hashes(ns.pi4_root)
    source = read_input(ns.pi4_root / INPUTS[0], "PI4 specification")
    try:
        rules = json.loads(read_input(ns.pi4_root / INPUTS[1], "PI4 rules"))
    except json.JSONDecodeError as exc:
        fail(f"invalid PI4 rules JSON: {exc}")
    hooks = read_input(ns.pi4_root / INPUTS[2], "PI4 hooks")
    parents = dict(re.findall(r"^- \*\*(R\d+)\*\* (.+)$", source, re.M))
    hook_ids = re.findall(r"^\| (H\d+) \|", hooks, re.M)
    rows = [cells(line) for line in read_input(ns.matrix, "matrix").splitlines()
            if line.startswith("| ") and not line.startswith("|---") and not line.startswith("| Item ")]
    if not rows:
        fail("no matrix rows")
    for row in rows:
        if len(row) != 4 or not row[1]:
            fail(f"empty/malformed title: {row!r}")
        if row[2] not in ALLOWED:
            fail(f"invalid disposition: {row[0]}={row[2]!r}")
        if row[2] == "moved":
            match = re.match(r"(R\d+)", row[0])
            if not match:
                fail(f"moved row has no PI4 requirement parent: {row[0]}")
            parent = parents.get(match.group(1))
            if not re.search(r"R\d+", row[3]):
                fail(f"moved row lacks PI-N1 R: {row[0]}")
            if not parent or row[1] not in parent:
                fail(f"moved title is not parent substring: {row[0]}")

    for requirement in parents:
        once(rows, requirement, "requirement")
        once(rows, f"{requirement}-implementation", "requirement implementation")
    for rule in rules:
        if not isinstance(rule, dict) or not isinstance(rule.get("id"), str):
            fail(f"invalid PI4 rule object: {rule!r}")
        once(rows, rule["id"], "rule")
    for hook in hook_ids:
        row = once(rows, hook, "hook")
        if "PM behavior=" not in row[1]:
            fail(f"missing PM behavior: {hook}")
        once(rows, f"{hook}-implementation", "hook implementation")
    once(rows, "H10-handoff-injection", "H10 injection")

    source_ids = set(parents) | {f"{r}-implementation" for r in parents} | {r["id"] for r in rules}
    source_ids |= set(hook_ids) | {f"{h}-implementation" for h in hook_ids} | {"H10-handoff-injection"}
    counts = Counter(row[0] for row in rows)
    if any(counts[item] != 1 for item in source_ids):
        fail("source coverage is not exactly once")
    print(f"OK: rows={len(rows)} requirements={len(parents)} rules={len(rules)} hooks={len(hook_ids)}")


if __name__ == "__main__":
    main()
