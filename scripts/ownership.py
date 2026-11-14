#!/usr/bin/env python3
"""PX2 §3.1 read-only ownership report.

`python3 scripts/ownership.py [--root DIR] NAME...` AST-parses `anjir.py`, `anjirlib/` and `tests/` under the
root (default: the repository root) and prints exactly the header

    name<TAB>definition_site<TAB>callers<TAB>patch_targets

followed by one row per NAME in argument order. Each nonempty reference cell is the lexically sorted
`path:line` values joined by `,`; `-` denotes an empty cell. `definition_site` lists every definition site.
`callers` lists every bare-name or attribute reference. `patch_targets` lists the string and attribute
targets of `mock.patch`, `patch.object`, `patch.multiple`, `setattr` and `delattr` in `tests/` that resolve
to the requested name. The tool reads no ownership map and validates nothing: it reports. Success exits 0;
no names, a name defined nowhere, an unreadable file, a bad root or an AST failure exits 2. There is no
exit-1 case.
"""
import argparse
import ast
import os
import sys

HEADER = "name\tdefinition_site\tcallers\tpatch_targets"


def _iter_sources(root):
    """Yield (posix-relative-path, absolute-path) for anjir.py, anjirlib/**/*.py and tests/**/*.py."""
    def walk(rel_dir):
        abs_dir = os.path.join(root, rel_dir)
        if not os.path.isdir(abs_dir):
            return
        for dirpath, dirnames, filenames in os.walk(abs_dir):
            dirnames.sort()
            for fname in sorted(filenames):
                if not fname.endswith(".py"):
                    continue
                abs_path = os.path.join(dirpath, fname)
                rel = os.path.relpath(abs_path, root).replace(os.sep, "/")
                yield rel, abs_path

    top = os.path.join(root, "anjir.py")
    if os.path.isfile(top):
        yield "anjir.py", top
    yield from walk("anjirlib")
    yield from walk("tests")


def _definition_sites(tree, name):
    """Every site that binds `name` (function/class defs and assignment targets), in path order."""
    sites = []
    for node in ast.walk(tree):
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) and node.name == name:
            sites.append(node.lineno)
        elif isinstance(node, ast.Assign):
            for target in node.targets:
                if isinstance(target, ast.Name) and target.id == name:
                    sites.append(target.lineno)
        elif isinstance(node, (ast.AnnAssign, ast.AugAssign)):
            target = node.target
            if isinstance(target, ast.Name) and target.id == name:
                sites.append(target.lineno)
    return sites


def _reference_lines(tree, name):
    """Every bare-name load or attribute reference of `name` in the source, by line."""
    lines = []
    for node in ast.walk(tree):
        if isinstance(node, ast.Name) and isinstance(node.ctx, ast.Load) and node.id == name:
            lines.append(node.lineno)
        elif isinstance(node, ast.Attribute) and node.attr == name:
            lines.append(node.lineno)
    return lines


def _resolves_to(target, name):
    """A patch-target string resolves to `name` when it is `name` or its final dotted component is `name`."""
    return target == name or target.rsplit(".", 1)[-1] == name


def _callee_name(func):
    """The simple callable key: the attribute name (`patch.object` -> `object`) or the bare name."""
    if isinstance(func, ast.Attribute):
        return func.attr
    if isinstance(func, ast.Name):
        return func.id
    return None


def _patch_target_lines(tree, name):
    """Lines in a single source whose `mock.patch`/`patch.object`/`patch.multiple`/`setattr`/`delattr` target
    is `name`."""
    lines = []
    for node in ast.walk(tree):
        if not isinstance(node, ast.Call):
            continue
        callee = _callee_name(node.func)
        if callee in ("patch",):
            target = node.args[0] if node.args else None
            if isinstance(target, ast.Constant) and isinstance(target.value, str) \
                    and _resolves_to(target.value, name):
                lines.append(node.lineno)
        elif callee in ("object", "multiple", "setattr", "delattr"):
            target = node.args[1] if len(node.args) >= 2 else None
            if callee == "multiple":
                for kw in node.keywords:
                    if kw.arg == name:
                        lines.append(node.lineno)
                        break
                else:
                    if isinstance(target, ast.Constant) and isinstance(target.value, str) \
                            and _resolves_to(target.value, name):
                        lines.append(node.lineno)
            elif isinstance(target, ast.Constant) and isinstance(target.value, str) \
                    and _resolves_to(target.value, name):
                lines.append(node.lineno)
    return lines


def _cell(sites):
    """Lexically sorted unique `path:line` values joined by `,`, or `-` when empty."""
    if not sites:
        return "-"
    return ",".join(sorted(f"{path}:{line}" for path, line in sites))


def build_report(root, names):
    """Return (exit_code, stdout_lines) for the requested names under root."""
    parsed = {}
    for rel, abs_path in _iter_sources(root):
        try:
            with open(abs_path, encoding="utf-8") as f:
                source = f.read()
        except (OSError, UnicodeDecodeError) as e:
            print(f"ownership: cannot read {rel}: {e}", file=sys.stderr)
            return 2, []
        try:
            parsed[rel] = ast.parse(source, abs_path)
        except (SyntaxError, ValueError) as e:
            print(f"ownership: cannot parse {rel}: {e}", file=sys.stderr)
            return 2, []

    out = [HEADER]
    for name in names:
        definitions, callers, targets = [], [], []
        defined = False
        for rel, tree in parsed.items():
            for line in _definition_sites(tree, name):
                defined = True
                definitions.append((rel, line))
            for line in _reference_lines(tree, name):
                callers.append((rel, line))
            if rel.startswith("tests/"):
                for line in _patch_target_lines(tree, name):
                    targets.append((rel, line))
        if not defined:
            print(f"ownership: name {name!r} is defined nowhere under {root}", file=sys.stderr)
            return 2, []
        out.append("\t".join([name, _cell(definitions), _cell(callers), _cell(targets)]))
    return 0, out


def main(argv=None):
    parser = argparse.ArgumentParser(description="read-only AST ownership report")
    parser.add_argument("--root", default=os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    parser.add_argument("names", nargs="*")
    args = parser.parse_args(argv)

    if not os.path.isdir(args.root):
        print(f"ownership: --root {args.root!r} is not a directory", file=sys.stderr)
        return 2
    if not args.names:
        print("ownership: no names given", file=sys.stderr)
        return 2

    code, lines = build_report(args.root, args.names)
    if code == 0:
        print("\n".join(lines))
    return code


if __name__ == "__main__":
    sys.exit(main())
