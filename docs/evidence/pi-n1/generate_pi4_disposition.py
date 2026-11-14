#!/usr/bin/env python3
"""Generate PI-N1's auditable PI4 disposition matrix.

Usage: python3 docs/evidence/pi-n1/generate_pi4_disposition.py --pi4-root PATH
The supplied root is the retained PI4 evidence tree containing docs/specs/ and
 docs/evidence/pi4/. PI-N1 commits exactly those three inputs under
`docs/evidence/pi-n1/pi4-source/`, so generation is reproducible on both hosts.
"""
import argparse
import json
import re
from pathlib import Path


def cell(value):
    return str(value).replace("|", "\\|").replace("\n", " ").strip()


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--pi4-root", type=Path, required=True)
    p.add_argument("--output", type=Path,
                   default=Path("docs/evidence/pi-n1/pi4-disposition-matrix.md"))
    ns = p.parse_args()
    root = ns.pi4_root
    spec = (root / "docs/specs/2026-10-22-anjir-pi4-design.md").read_text()
    rules = json.loads((root / "docs/evidence/pi4/rules.json").read_text())
    hooks_text = (root / "docs/evidence/pi4/hooks-inventory.md").read_text()
    reqs = re.findall(r"^- \*\*(R\d+)\*\* (.+)$", spec, re.M)
    hooks = re.findall(r"^\| (H\d+) \| ([^|]+) \| ([^|]+) \| ([^|]+) \| ([^|]+) \| ([^|]+) \|", hooks_text, re.M)
    lines = ["# PI4 disposition matrix", "",
             "Generated from PI4 rev 9 evidence. `moved` means only the named subset is PI-N1 work; the parent item remains retained evidence (`kept`) and its other work is not silently authorized.", "",
             "| Item | Source title / command / PM behavior | Disposition | PI-N1 requirement or destination |",
             "|---|---|---|---|"]
    # Parent requirements are retained history; every held implementation gets its own disposition.
    for key, title in reqs:
        lines.append(f"| {key} | {cell(title)} | kept | Retained PI4 requirement/history. |")
        lines.append(f"| {key}-implementation | Held implementation of PI4 {key} | needs a decision | PM/user scope and authority decision required before implementation. |")
    subsets = {
        "R2a": ("Pi PM context measurement and foreground refresh", "R6, R7"),
        "R11a": ("backwards compatibility", "R11"),
        "R12a": ("isolated verifiers", "R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11"),
    }
    for key, (title, reqs_) in subsets.items():
        lines.append(f"| {key} | {title} | moved | {reqs_}; all parent behavior not named here remains needs a decision. |")
    for row in rules:
        lines.append(f"| {row['id']} | {cell(row['rule'])} | needs a decision | PI4 policy/guard delivery is held; PM/user decide later scope and authority. |")
    for key, config, event, matcher, command, pm_behavior in hooks:
        title = f"{config}; event={event.strip()}; matcher={matcher.strip()}; command={command.strip()}; PM behavior={pm_behavior.strip()}"
        lines.append(f"| {key} | {cell(title)} | kept | Retained hook inventory/history. |")
        lines.append(f"| {key}-implementation | Held implementation of {key}: {cell(pm_behavior)} | needs a decision | Parity/activation needs later PM/user scope and authority decision. |")
        if key == "H10":
            lines.append("| H10-handoff-injection | Inject predecessor handoff/tail/open list | needs a decision | PI-N1 does not authorize this H10 behaviour; PM/user decide its scope and authority later. |")
    ns.output.parent.mkdir(parents=True, exist_ok=True)
    ns.output.write_text("\n".join(lines) + "\n")
    total_rows = len(reqs) * 2 + len(subsets) + len(rules) + len(hooks) * 2 + 1  # H10 injection
    print(f"requirements={len(reqs)} rules={len(rules)} hooks={len(hooks)} audited={len(reqs)+len(rules)+len(hooks)} total_rows={total_rows}")

if __name__ == "__main__":
    main()
