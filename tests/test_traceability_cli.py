"""PS §4.1 traceability check T11: the subprocess CLI and main() agree on stdout, stderr and exit code."""
import contextlib
import io
import os
import subprocess
import sys
import tempfile
import unittest

from scripts import traceability

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPT = os.path.join(REPO_ROOT, "scripts", "traceability.py")
SPEC = "# S\n\n- **R1** a\n\n- **AC1** (R1) x\n"
PLAN = "## Task 1 — a\nRequirements: R1\n"
GAP_SPEC = SPEC + "- **R2** b\n"


class TestTraceabilityCli(unittest.TestCase):
    def test_t11_subprocess_exit_codes_match_main(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        spec = os.path.join(d.name, "spec.md")
        gap = os.path.join(d.name, "gap.md")
        plan = os.path.join(d.name, "plan.md")
        missing = os.path.join(d.name, "nope.md")
        for name, content in ((spec, SPEC), (gap, GAP_SPEC), (plan, PLAN)):
            with open(name, "w", encoding="utf-8") as f:
                f.write(content)
        for args, want in (((spec, plan), 0), ((gap, plan), 1), ((missing,), 2), ((), 2),
                           ((spec, plan, plan), 2)):
            out, err = io.StringIO(), io.StringIO()
            with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                rc = traceability.main(list(args))
            with self.subTest(args=args):
                self.assertEqual(rc, want)
                proc = subprocess.run([sys.executable, SCRIPT, *args], cwd=REPO_ROOT,
                                      stdin=subprocess.DEVNULL, capture_output=True, text=True)
                self.assertEqual((proc.returncode, proc.stdout, proc.stderr),
                                 (want, out.getvalue(), err.getvalue()))
                if args == ():
                    self.assertEqual(proc.stderr, "usage: traceability.py SPEC [PLAN]\n")
