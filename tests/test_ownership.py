"""PX2 §3.1 ownership-report tests (plan Task 2).

`scripts/ownership.py` is a read-only AST report: one TSV row per requested name, nothing else. These tests
build and clean their own trees under `<repo-root>/.devrun/px2` (the parent is created in setUp), run the
report with an explicit `--root`, and assert structure only, never checkout line numbers. The default-root
smoke test is the only case that touches the real checkout.
"""
import os
import shutil
import subprocess
import sys
import tempfile
import unittest

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PARENT = os.path.join(REPO_ROOT, ".devrun", "px2")
REPORT = os.path.join(REPO_ROOT, "scripts", "ownership.py")
HEADER = "name\tdefinition_site\tcallers\tpatch_targets"


def run_report(*args):
    """Run the report as a subprocess; return (returncode, stdout, stderr)."""
    proc = subprocess.run(
        [sys.executable, REPORT, *args],
        stdin=subprocess.DEVNULL, capture_output=True, text=True, cwd=REPO_ROOT,
    )
    return proc.returncode, proc.stdout, proc.stderr


class OwnershipCase(unittest.TestCase):
    """Base: one temporary fixture tree per test beneath <repo-root>/.devrun/px2."""

    def setUp(self):
        os.makedirs(PARENT, exist_ok=True)
        self.root = tempfile.mkdtemp(dir=PARENT)
        self.addCleanup(shutil.rmtree, self.root, ignore_errors=True)
        for sub in ("anjirlib", "tests"):
            os.makedirs(os.path.join(self.root, sub))

    def write(self, relpath, text):
        path = os.path.join(self.root, relpath)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as f:
            f.write(text)
        return path

    def rows(self, *args):
        """Run the report with --root and return (returncode, list-of-rows-as-cell-lists, stdout)."""
        rc, out, err = run_report("--root", self.root, *args)
        lines = out.splitlines()
        parsed = [line.split("\t") for line in lines[1:]] if lines else []
        return rc, parsed, out, err


class TestOwnershipReport(OwnershipCase):

    def test_definitions_list_every_site(self):
        """A double definition is listed at both sites (definition_site is never collapsed to one)."""
        self.write("anjir.py", "def alpha():\n    return 1\n\n\ndef alpha():\n    return 2\n")
        rc, rows, out, err = self.rows("alpha")
        self.assertEqual((rc, err), (0, ""), out)
        self.assertEqual(len(rows), 1)
        name, defs, callers, targets = rows[0]
        self.assertEqual(name, "alpha")
        sites = defs.split(",")
        self.assertEqual(len(sites), 2, f"expected two definition sites, got {defs!r}")
        self.assertIn("anjir.py:", sites[0])
        self.assertIn("anjir.py:", sites[1])
        self.assertEqual(callers, "-")
        self.assertEqual(targets, "-")

    def test_bare_and_attribute_references(self):
        """Both a bare name load and an attribute reference resolve to the requested name."""
        self.write("anjir.py", "def alpha():\n    return 1\n")
        self.write("anjirlib/uses.py", "import anjir\n\n\ndef caller():\n    return alpha()\n")
        self.write("tests/test_uses.py", "import anjir\n\n\ndef t():\n    return anjir.alpha\n")
        rc, rows, out, err = self.rows("alpha")
        self.assertEqual((rc, err), (0, ""), out)
        _, _, callers, _ = rows[0]
        self.assertEqual(callers, "anjirlib/uses.py:5,tests/test_uses.py:5", out)

    def test_string_and_object_patch_targets(self):
        """String `mock.patch`, `patch.object`, `setattr` and `delattr` targets are all reported."""
        self.write("anjir.py", "def alpha():\n    return 1\n")
        self.write(
            "tests/test_targets.py",
            "import mock\n"
            "import anjir\n\n\n"
            "def t():\n"
            '    mock.patch("anjir.alpha")\n'
            '    mock.patch.object(anjir, "alpha")\n'
            "    setattr(anjir, 'alpha', None)\n"
            "    delattr(anjir, 'alpha')\n",
        )
        rc, rows, out, err = self.rows("alpha")
        self.assertEqual((rc, err), (0, ""), out)
        _, _, _, targets = rows[0]
        self.assertEqual(targets, "tests/test_targets.py:6,tests/test_targets.py:7,tests/test_targets.py:8,"
                                  "tests/test_targets.py:9", out)

    def test_patch_multiple_target(self):
        """A `patch.multiple(module, name=...)` keyword target is reported."""
        self.write("anjir.py", "def alpha():\n    return 1\n")
        self.write(
            "tests/test_multiple.py",
            "import mock\n"
            "import anjir\n\n\n"
            "def t():\n"
            "    mock.patch.multiple(anjir, alpha=None)\n",
        )
        rc, rows, out, err = self.rows("alpha")
        self.assertEqual((rc, err), (0, ""), out)
        _, _, _, targets = rows[0]
        self.assertEqual(targets, "tests/test_multiple.py:6", out)

    def test_multi_name_rows_follow_argument_order(self):
        """Rows are emitted in argument order, not sorted by name."""
        self.write("anjir.py", "def zeta():\n    return 1\n\n\ndef alpha():\n    return 2\n")
        rc, rows, out, err = self.rows("zeta", "alpha")
        self.assertEqual((rc, err), (0, ""), out)
        self.assertEqual([r[0] for r in rows], ["zeta", "alpha"])

    def test_lexical_cell_order(self):
        """A nonempty cell is lexically (not numerically) sorted, so line 10 precedes line 9."""
        self.write("anjir.py", "def alpha():\n    return 1\n")
        # source order puts the callers on line 99 then line 100, but lexical string order reverses them
        # (`...:100` sorts before `...:99`).
        body = "".join(f"# pad {i}\n" for i in range(98))
        self.write("tests/test_order.py", body + "alpha()\nalpha()\n")
        rc, rows, out, err = self.rows("alpha")
        self.assertEqual((rc, err), (0, ""), out)
        _, _, callers, _ = rows[0]
        # lexical string sort: `tests/test_order.py:100` sorts before `tests/test_order.py:99`.
        self.assertEqual(callers, "tests/test_order.py:100,tests/test_order.py:99", out)

    def test_empty_cells_are_dash(self):
        """A name with no callers and no patch targets shows `-`, never an empty string."""
        self.write("anjir.py", "def lonely():\n    return 1\n")
        rc, rows, out, err = self.rows("lonely")
        self.assertEqual((rc, err), (0, ""), out)
        self.assertEqual(rows, [["lonely", "anjir.py:1", "-", "-"]])

    def test_root_argument_scopes_the_scan(self):
        """`--root` confines the scan: a same-named definition elsewhere is not reported."""
        self.write("anjir.py", "def alpha():\n    return 1\n")
        other = tempfile.mkdtemp(dir=PARENT)
        self.addCleanup(shutil.rmtree, other, ignore_errors=True)
        for sub in ("anjirlib", "tests"):
            os.makedirs(os.path.join(other, sub))
        with open(os.path.join(other, "anjir.py"), "w") as f:
            f.write("def beta():\n    return 1\n")
        rc, rows, out, err = self.rows("beta")
        self.assertEqual(rc, 2, out)
        self.assertIn("beta", err)
        # and the same name resolves under its own root.
        rc2, out2, err2 = run_report("--root", other, "beta")
        self.assertEqual((rc2, err2), (0, ""), out2)
        self.assertIn("anjir.py:1", out2)

    def test_exit2_input_errors(self):
        """No names, an undefined name, an unreadable file and a syntax error each exit 2 with a diagnostic."""
        self.write("anjir.py", "def alpha():\n    return 1\n")
        # no names
        rc, out, err = run_report("--root", self.root)
        self.assertEqual(rc, 2, out)
        self.assertTrue(err.strip(), "no-names must print a diagnostic")
        # a name defined nowhere
        rc, out, err = run_report("--root", self.root, "ghost")
        self.assertEqual(rc, 2, out)
        self.assertIn("ghost", err)
        # unreadable source
        self.write("anjirlib/broken.py", "def beta():\n    return 1\n")
        os.chmod(os.path.join(self.root, "anjirlib", "broken.py"), 0o000)
        self.addCleanup(os.chmod, os.path.join(self.root, "anjirlib", "broken.py"), 0o644)
        rc, out, err = run_report("--root", self.root, "alpha")
        self.assertEqual(rc, 2, out)
        self.assertTrue(err.strip())
        os.chmod(os.path.join(self.root, "anjirlib", "broken.py"), 0o644)
        # AST failure
        self.write("anjirlib/broken.py", "def beta(:\n")
        rc, out, err = run_report("--root", self.root, "alpha")
        self.assertEqual(rc, 2, out)
        self.assertTrue(err.strip())

    def test_default_root_smoke_status_text(self):
        """The default root is the repository root; `status_text` prints header plus one well-formed row."""
        rc, out, err = run_report("status_text")
        self.assertEqual((rc, err), (0, ""), out)
        lines = out.splitlines()
        self.assertEqual(lines[0], HEADER)
        self.assertEqual(len(lines), 2, out)
        cells = lines[1].split("\t")
        self.assertEqual(len(cells), 4, out)
        name, defs, callers, targets = cells
        self.assertEqual(name, "status_text")
        self.assertTrue(defs.startswith("anjirlib/cli/main.py:"), defs)
        self.assertTrue(callers and callers != "-", "status_text has bare callers in anjirlib/cli/main.py")
        for ref in callers.split(","):
            self.assertIn(":", ref)


if __name__ == "__main__":
    unittest.main()
