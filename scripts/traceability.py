"""Requirement traceability: python3 scripts/traceability.py SPEC [PLAN] (PS spec §4.1)."""
import re
import sys

FENCE = "`" * 3
REQ = re.compile(r"^- \*\*R([0-9]+)\*\*(\s|$)")
CRIT = re.compile(r"^- \*\*AC([0-9]+)\*\* \(([^)]*)\)")
NEAR = re.compile(r"^- \*\*(R|AC)([0-9]+)")
TASK = re.compile(r"^## Task ([0-9]+)\b")
REQLINE = re.compile(r"^Requirements: (.*)$")
ITEM = re.compile(r"^R[0-9]+$")
KIND = {"R": 0, "AC": 1, "Task": 2}


class InputError(Exception):
    pass


def read_lines(path):
    """Lines outside fenced code blocks; a line whose stripped text starts with FENCE toggles the fence."""
    try:
        with open(path, encoding="utf-8") as f:
            text = f.read()
    except OSError as e:
        raise InputError(f"traceability: {path}: {e.strerror or e}")
    except UnicodeDecodeError as e:
        raise InputError(f"traceability: {path}: {e.reason}")
    lines, fenced = [], False
    for line in text.split("\n"):
        if line.strip().startswith(FENCE):
            fenced = not fenced
        elif not fenced:
            lines.append(line)
    return lines


def scan_spec(lines):
    """-> (defined R numbers, defined AC numbers, [(AC number, item text)], gap set)."""
    defined_r, defined_ac, criteria, gaps = set(), set(), [], set()
    for line in lines:
        m = REQ.match(line)
        if m:
            n = int(m.group(1))
            if n in defined_r:
                gaps.add(("R", n, "defined twice"))
            defined_r.add(n)
            continue
        m = CRIT.match(line)
        if m:
            n = int(m.group(1))
            if n in defined_ac:
                gaps.add(("AC", n, "defined twice"))
            defined_ac.add(n)
            criteria.append((n, m.group(2)))
            continue
        m = NEAR.match(line)
        if m:
            gaps.add((m.group(1), int(m.group(2)), "malformed"))
    return defined_r, defined_ac, criteria, gaps


def scan_plan(lines):
    """-> [(task number, Requirements value or None)] in file order, one entry per `## Task <n>` heading."""
    entries, current = [], None
    for line in lines:
        m = TASK.match(line)
        if m:
            current = [int(m.group(1)), None]
            entries.append(current)
            continue
        if line.startswith("## "):
            current = None
            continue
        if current is not None and current[1] is None:
            m = REQLINE.match(line)
            if m:
                current[1] = m.group(1)
    return [(n, v) for n, v in entries]


def check_items(value, defined):
    """Split value on commas, strip each item -> (set of named numbers, list of unknown items).
    An item is named only when ITEM matches and int(item[1:]) is in defined; an empty item is unknown."""
    named, unknown = set(), []
    for raw in value.split(","):
        item = raw.strip()
        if ITEM.match(item) and int(item[1:]) in defined:
            named.add(int(item[1:]))
        else:
            unknown.append(item)
    return named, unknown


def main(argv):
    """Exit codes and messages exactly as spec §4.1."""
    if len(argv) not in (1, 2):
        sys.stderr.write("usage: traceability.py SPEC [PLAN]\n")
        return 2
    spec_path = argv[0]
    plan_path = argv[1] if len(argv) == 2 else None
    try:
        spec_lines = read_lines(spec_path)
        plan_lines = read_lines(plan_path) if plan_path is not None else None
        defined_r, defined_ac, criteria, gaps = scan_spec(spec_lines)
        if not defined_r:
            raise InputError(f"traceability: {spec_path}: no requirements")
        entries = None
        if plan_lines is not None:
            entries = scan_plan(plan_lines)
            if not entries:
                raise InputError(f"traceability: {plan_path}: no tasks")
    except InputError as e:
        sys.stderr.write(f"{e}\n")
        return 2

    named_r = set()
    for n, value in criteria:
        named, unknown = check_items(value, defined_r)
        named_r |= named
        for item in unknown:
            gaps.add(("AC", n, f"unknown requirement {item}"))
    for r in defined_r:
        if r not in named_r:
            gaps.add(("R", r, "no acceptance criterion"))

    if entries is not None:
        seen, named_tasks = set(), set()
        for n, value in entries:
            if n in seen:
                gaps.add(("Task", n, "defined twice"))
            seen.add(n)
            if value is None:
                gaps.add(("Task", n, "no Requirements line"))
            else:
                named, unknown = check_items(value, defined_r)
                named_tasks |= named
                for item in unknown:
                    gaps.add(("Task", n, f"unknown requirement {item}"))
        for r in defined_r:
            if r not in named_tasks:
                gaps.add(("R", r, "no task"))

    if gaps:
        for kind, n, msg in sorted(gaps, key=lambda g: (KIND[g[0]], g[1], g[2])):
            prefix = "Task " if kind == "Task" else kind
            sys.stdout.write(f"{prefix}{n}: {msg}\n")
        return 1

    if entries is None:
        sys.stdout.write(f"OK: {len(defined_r)} requirements, {len(defined_ac)} criteria\n")
    else:
        sys.stdout.write(
            f"OK: {len(defined_r)} requirements, {len(defined_ac)} criteria, {len(entries)} tasks\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
