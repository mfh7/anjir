#!/usr/bin/env python3
"""PX2 frozen-item gate (plan revision 2.4, §"Baseline and gates").

Compares function/constant-level AST source segments of the seven frozen F6-F11/F9 scanner functions and
the eight frozen inventory constants against baseline commit `e0129c1`. It never compares whole files, so
unrelated edits in the same files are allowed. This is the function/constant-level zero-diff proof against
baseline `e0129c1`, including F5 `MOVED_NAMES` and the PX2 second design review on the release tool
boundary.

Literal check: `python3 scripts/verify_frozen_items.py < /dev/null`.
  exit 0 and `OK`  -> every frozen item is byte-identical to the baseline.
  exit 1           -> one or more frozen items differ (the diff is printed).
  exit 2           -> a clear missing-`e0129c1` diagnostic; the operator needs a full clone.
"""
import ast
import subprocess
import sys

BASELINE = "e0129c1"

# name -> defining file. Functions are compared by their full source segment; constants by the source
# segment of their top-level assignment.
FROZEN_FUNCTIONS = {
    "test_f6_patch_targets_and_mutation_controls": "tests/test_sessions.py",
    "test_send_import_graph_and_patch_targets": "tests/test_sessions.py",
    "test_no_protocol_definition_or_facade_patch_target": "tests/test_protocol.py",
    "test_notices_patch_targets_and_assignment_scanner": "tests/test_notices.py",
    "test_f9_whole_suite_patch_target_scan": "tests/test_outbox.py",
    "test_f10_patch_target_scan": "tests/test_handoffs.py",
    "test_f11_loop_and_cli_stub_patch_scan": "tests/test_handover.py",
}
FROZEN_CONSTANTS = {
    "MOVED_NAMES": "tests/test_protocol.py",
    "SESSION_NAMES": "tests/test_sessions.py",
    "PROTOCOL_NAMES": "tests/test_sessions.py",
    "SEND_NAMES": "tests/test_sessions.py",
    "NOTICE_NAMES": "tests/test_notices.py",
    "F9_NAMES": "tests/support.py",
    "F10_NAMES": "tests/test_handoffs.py",
    "F11_NAMES": "tests/test_handover.py",
}


def _baseline_source(path):
    proc = subprocess.run(["git", "show", f"{BASELINE}:{path}"], capture_output=True, text=True)
    if proc.returncode != 0:
        print(f"frozen-item gate: cannot read {BASELINE}:{path} -- is this a full clone? "
              f"(git said: {proc.stderr.strip()})", file=sys.stderr)
        sys.exit(2)
    return proc.stdout


def _segment(source, name, kind):
    tree = ast.parse(source)
    for node in ast.walk(tree):
        if kind == "function" and isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and node.name == name:
            return ast.get_source_segment(source, node)
        if kind == "constant" and isinstance(node, ast.Assign) and any(
                isinstance(t, ast.Name) and t.id == name for t in node.targets):
            return ast.get_source_segment(source, node)
    return None


def main():
    failures = []
    items = [(name, path, "function") for name, path in FROZEN_FUNCTIONS.items()]
    items += [(name, path, "constant") for name, path in FROZEN_CONSTANTS.items()]
    # cache baseline reads per file
    baseline_cache = {}
    for name, path, kind in items:
        if path not in baseline_cache:
            baseline_cache[path] = _baseline_source(path)
        baseline_seg = _segment(baseline_cache[path], name, kind)
        if baseline_seg is None:
            failures.append(f"{name}: not found in baseline {path}")
            continue
        try:
            with open(path) as f:
                current_source = f.read()
        except OSError as e:
            failures.append(f"{name}: cannot read {path}: {e}")
            continue
        current_seg = _segment(current_source, name, kind)
        if current_seg is None:
            failures.append(f"{name}: missing from {path}")
        elif current_seg != baseline_seg:
            failures.append(f"{name}: differs from {BASELINE} in {path}")
    if failures:
        for f in failures:
            print(f"FROZEN-ITEM FAILURE: {f}")
        print(f"frozen-item gate: {len(failures)} of {len(items)} items changed")
        return 1
    print(f"OK: {len(items)} frozen items byte-identical to {BASELINE}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
