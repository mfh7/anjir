"""PS §4.1 traceability check: cases T1-T10, T12, T13, in-process (T11 is tests/test_traceability_cli.py)."""
import contextlib
import io
import os
import tempfile
import unittest
from unittest import mock

from scripts import traceability

FENCE = "`" * 3
SPEC = ("# Spec\n\n## Requirements\n\n- **R1** first\n- **R2** second\n\n## Acceptance criteria\n\n"
        "- **AC1** (R1) one\n- **AC2** (R2) two\n")
PLAN = "# Plan\n\n## Task 1 — a\nRequirements: R1\n\n## Task 2 — b\nRequirements: R2\n"


class TestTraceability(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.dir = d.name

    def write(self, name, content):
        path = os.path.join(self.dir, name)
        with open(path, "wb") as f:
            f.write(content if isinstance(content, bytes) else content.encode("utf-8"))
        return path

    def run_main(self, *argv):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = traceability.main(list(argv))
        return rc, out.getvalue(), err.getvalue()

    def check(self, spec, plan=None):
        args = [self.write("spec.md", spec)]
        if plan is not None:
            args.append(self.write("plan.md", plan))
        return self.run_main(*args)

    def test_t1_clean(self):
        self.assertEqual(self.check(SPEC, PLAN),
                         (0, "OK: 2 requirements, 2 criteria, 2 tasks\n", ""))

    def test_t2_requirement_without_criterion(self):
        rc, out, err = self.check(SPEC + "- **R3** third\n")
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertEqual(lines, ["R3: no acceptance criterion"])

    def test_t3_requirement_without_task(self):
        rc, out, err = self.check(SPEC, "## Task 1 — a\nRequirements: R1\n")
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertEqual(lines, ["R2: no task"])
        self.assertEqual(self.check(SPEC), (0, "OK: 2 requirements, 2 criteria\n", ""))

    def test_t4_criterion_unknown_requirement(self):
        rc, out, err = self.check(SPEC + "- **AC3** (R9) x\n- **AC4** (R1, x) y\n- **AC5** () z\n", PLAN)
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertEqual(lines, ["AC3: unknown requirement R9", "AC4: unknown requirement x",
                                 "AC5: unknown requirement "])

    def test_t5_task_unknown_requirement(self):
        rc, out, err = self.check(SPEC, PLAN + "\n## Task 3 — c\nRequirements: R7\n")
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertEqual(lines, ["Task 3: unknown requirement R7"])

    def test_t6_task_without_requirements_line(self):
        plan = ("## Task 1 — a\nRequirements: R1\n\n## Notes\n\n## Task 2 — b\nno line here\n\n"
                "## Task 3 — c\n## Notes\nRequirements: R2\n")
        rc, out, err = self.check(SPEC, plan)
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertEqual(lines, ["R2: no task", "Task 2: no Requirements line",
                                 "Task 3: no Requirements line"])

    def test_t7_duplicates(self):
        spec = "- **R1** a\n- **R1** b\n- **AC1** (R1) x\n- **AC1** (R1) y\n"
        plan = "## Task 1 — a\nRequirements: R1\n\n## Task 1 — b\nRequirements: R1\n\n## Task 2 — c\nno line\n"
        rc, out, err = self.check(spec, plan)
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertEqual(lines, ["R1: defined twice", "AC1: defined twice", "Task 1: defined twice",
                                 "Task 2: no Requirements line"])

    def test_t8_fenced_lines_ignored(self):
        self.assertEqual(
            self.check(SPEC + f"\n{FENCE}text\n- **R9** x\n- **AC9** (R9) x\n{FENCE}\n",
                       PLAN + f"\n{FENCE}text\n## Task 9 — x\nRequirements: R9\n{FENCE}\n"),
            (0, "OK: 2 requirements, 2 criteria, 2 tasks\n", ""))
        self.assertEqual(self.check(SPEC + f"\n{FENCE}text\n- **R3** hidden\n"),
                         (0, "OK: 2 requirements, 2 criteria\n", ""))

    def test_t9_input_errors(self):
        missing = os.path.join(self.dir, "nope.md")
        binary = self.write("binary.md", b"\xff\xfe\x00")
        spec = self.write("spec.md", SPEC)
        missing_plan = os.path.join(self.dir, "noplan.md")
        for args, bad in (((missing,), missing), ((binary,), binary),
                          ((spec, missing_plan), missing_plan), ((self.dir,), self.dir)):
            rc, out, err = self.run_main(*args)
            self.assertEqual(rc, 2)
            self.assertEqual(out, "")
            self.assertIn(bad, err)
        self.assertEqual(self.run_main(missing)[2], f"traceability: {missing}: {os.strerror(2)}\n")
        with mock.patch("builtins.open", wraps=open) as m:
            self.run_main(spec)
        self.assertEqual(m.call_args.kwargs.get("encoding"), "utf-8")
        self.assertEqual(self.run_main(), (2, "", "usage: traceability.py SPEC [PLAN]\n"))
        self.assertEqual(self.run_main("a", "b", "c"), (2, "", "usage: traceability.py SPEC [PLAN]\n"))

    def test_t10_zero_requirements_or_tasks(self):
        for spec in ("# x\n", ""):
            rc, out, err = self.check(spec)
            self.assertEqual(rc, 2)
            self.assertEqual(out, "")
            self.assertIn("no requirements", err)
        for plan in ("# Plan\n", ""):
            rc, out, err = self.check(SPEC, plan)
            self.assertEqual(rc, 2)
            self.assertEqual(out, "")
            self.assertIn("no tasks", err)

    def test_t12_gaps_sorted(self):
        spec = ("- **R2** a\n- **R10** b\n- **AC3** (R2) x\n- **AC1** (R99) y\n- **AC2** (R2) z\n")
        plan = "## Task 1 — a\nRequirements: R5\n\n## Task 2 — b\n"
        rc, out, err = self.check(spec, plan)
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertEqual(lines, ["R2: no task", "R10: no acceptance criterion", "R10: no task",
                                 "AC1: unknown requirement R99", "Task 1: unknown requirement R5",
                                 "Task 2: no Requirements line"])

    def test_t13_malformed(self):
        rc, out, err = self.check("- **R1** ok\n- **R3**: text\n- **AC5** text\n- **AC1** (R1) ok\n")
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertEqual(lines, ["R3: malformed", "AC5: malformed"])
