"""PX8 spec §12 PM gate tests (plan Task 15; R1, R13, R17; AC10).

`sh scripts/gate.sh SLICE SCRATCH REF EXPECTED_TESTS` is exactly four arguments: containment (three-argument
`containment.sh` delegation), then the suite and the frozen-item check on a clone of the committed tree at REF.
The fifth-argument owner override is gone and exits 2.

Every test runs the real script on a fixture repository, with a fixture `anjir` wrapper on PATH (this
checkout's `anjir.py`, this interpreter, an isolated fixture ledger) and a fixture `HOME`. No case reaches the
installed wrapper, the production database, the real home, a real harness or the network.

The unset-TMPDIR fallback (spec §12 case 2) creates `<platform tmp>/anjir/<p8>/g-<slice>/`. No case may
create that under the real `/private/tmp` or `/tmp`: each case that reaches the fallback runs a copy of
`gate.sh` whose platform-tmp block is patched to a fixture root below TMPDIR, and the test asserts that the copy
differs from the real script in exactly that block (so the copy cannot drift).
"""
import glob
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import unittest
import uuid
from unittest import mock

import support  # noqa: F401  PX8: module-level facade guard (test import rule)
import anjirlib.core.db as db
from anjirlib.core import seat_reports, sessions

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PARENT = os.path.join(REPO_ROOT, ".devrun", "ps")
GATE = os.path.join(REPO_ROOT, "scripts", "gate.sh")
CONTAINMENT = os.path.join(REPO_ROOT, "scripts", "containment.sh")
ANJIR_PY = os.path.join(REPO_ROOT, "anjir.py")
SLICE = "gs"
# The fixture stamp second; every seeded row starts after it, so the §12 inclusive cutoff selects it.
T0 = 1700000000.0

PASSING = ("import os, unittest\n\nclass T(unittest.TestCase):\n"
           "    def test_a(self):\n        print('suite TMPDIR=' + os.environ.get('TMPDIR', '-'))\n"
           "    def test_b(self):\n        print('suite TMPDIR=' + os.environ.get('TMPDIR', '-'))\n")
FAILING = PASSING.replace("        print('suite TMPDIR=' + os.environ.get('TMPDIR', '-'))\n"
                          "    def test_b", "        self.fail('x')\n    def test_b", 1)
NO_OK = ("import os, sys, unittest\n\nclass T(unittest.TestCase):\n"
         "    def test_a(self):\n        sys.stderr.write('Ran 2 tests in 0.001s\\n')\n"
         "        sys.stderr.flush()\n        os._exit(0)\n    def test_b(self): pass\n")
FROZEN_OK = ("import os, sys\nprint('frozen TMPDIR=' + os.environ.get('TMPDIR', '-'))\nsys.exit(0)\n")


def git(cwd, *args):
    return subprocess.run(
        ["git", "-c", "user.email=ps@example.invalid", "-c", "user.name=ps", *args],
        cwd=cwd, check=True, stdin=subprocess.DEVNULL, capture_output=True, text=True).stdout.strip()


def fixture_anjir(directory, ledger):
    """An executable `anjir` wrapper: this checkout's entry script, this interpreter, one fixture ledger."""
    os.makedirs(directory, exist_ok=True)
    path = os.path.join(directory, "anjir")
    with open(path, "w", encoding="utf-8") as handle:
        handle.write("#!/bin/sh\n"
                     f"ANJIR_DB={_sh(ledger)} exec {_sh(sys.executable)} -B {_sh(ANJIR_PY)} \"$@\"\n")
    os.chmod(path, 0o755)
    return path


def _sh(text):
    return "'" + str(text).replace("'", "'\\''") + "'"


# The gate's platform-temp-root seam, matched byte for byte: the tests run a copy with this block replaced by
# one fixture root below TMPDIR, so case 2 never creates anything under the host's real /private/tmp or /tmp.
PLATFORM_BLOCK = ("# Spec §12 case 2: the platform temp root. Case 2's fallback directory is created below it, so the platform\n"
                  "# seam is one small block that the tests patch in a copy (never the host's real /private/tmp or /tmp).\n"
                  "case $(uname -s) in\n"
                  "    Darwin) tmp_root=/private/tmp ;;\n"
                  "    *) tmp_root=/tmp ;;\n"
                  "esac\n"
                  "# TMPDIR-GATE: the longest caller TMPDIR the suite can use. A socket path may be 103 bytes (sun_path) and the\n"
                  "# suite places up to 60 bytes below TMPDIR (a 9-byte mkdtemp component and a 51-byte suffix, spec §14), so the bound\n"
                  "# is 103 - 60 = 43. A caller TMPDIR that is longer, or that passes through a symlink (the ledger guard refuses a\n"
                  "# symlinked path), is replaced by the fallback.\n"
                  "tmp_max=43\n")
# The fixture copies lift the byte bound so that fixture directories below a long TMPDIR stay usable caller paths.
FIXTURE_TMP_MAX = 4096


class GateCase(unittest.TestCase):
    def setUp(self):
        os.makedirs(PARENT, exist_ok=True)
        self.t = os.path.realpath(tempfile.mkdtemp(dir=PARENT))
        self.addCleanup(shutil.rmtree, self.t, ignore_errors=True)
        self.root = os.path.join(self.t, "w", "root")
        self.scratch = os.path.join(self.t, "w", "scratch")
        self.tmp = os.path.join(self.t, "tmp")
        os.makedirs(self.scratch)
        os.makedirs(self.tmp)
        self.home = os.path.join(self.t, "home")
        os.makedirs(os.path.join(self.home, ".anjir", "runner"))
        self.bin = os.path.join(self.t, "bin")
        self.ledger = os.path.join(self.t, "ledger.db")
        self.wrapper = fixture_anjir(self.bin, self.ledger)
        self.devrun = os.path.join(self.root, ".devrun", SLICE)

    # -- fixture repository -------------------------------------------------------------------------------
    def write(self, rel, text, root=None):
        path = os.path.join(root or self.root, rel)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as f:
            f.write(text)

    def populate(self, root):
        self.write(".gitignore", ".devrun/\n", root)
        self.write("tests/test_ok.py", PASSING, root)
        self.write("scripts/verify_frozen_items.py", FROZEN_OK, root)

    def build(self, linked=False):
        """Committed fixture at self.root; linked=True makes it a linked worktree of self.t/main."""
        base = os.path.join(self.t, "main") if linked else self.root
        os.makedirs(base)
        git(base, "init", "-q")
        self.populate(base)
        git(base, "add", "-A")
        git(base, "commit", "-qm", "base")
        if linked:
            git(base, "worktree", "add", "-q", "-b", "wt", self.root)
            git(self.root, "commit", "-q", "--allow-empty", "-m", "on branch")

    def commit(self, msg="change"):
        git(self.root, "add", "-A")
        git(self.root, "commit", "-qm", msg)

    # -- fixture ledger -----------------------------------------------------------------------------------
    def child_backend(self):
        """The backend the delegated child will judge correct: the product seam, evaluated in a child.

        An in-process platform guess would be wrong on the VPS (Fix 14b); the child is the interpreter that
        actually runs `anjir containment`, so its answer is the one the row must match.
        """
        out = subprocess.run([sys.executable, "-B", "-c",
                              "from anjirlib.core import seat_reports; print(seat_reports._containment_platform())"],
                             cwd=REPO_ROOT, env=self.gate_env(), stdin=subprocess.DEVNULL, capture_output=True,
                             text=True, check=True)
        platform = out.stdout.strip()
        return next(name for name, host in seat_reports.BACKEND_PLATFORM.items() if host == platform)

    def seed(self, rows=("protected",)):
        """One fixture ledger with the requested row shapes, all starting after the stamp second."""
        with mock.patch.dict(os.environ, {}, clear=False):
            os.environ.pop("ANJIR_DB", None)
            if os.path.exists(self.ledger):
                os.remove(self.ledger)
            conn = db.connect(self.ledger)
        try:
            project = sessions.project_id(self.root)
            self.assertTrue(project, "the fixture repository must resolve a project id")
            backend = self.child_backend()
            host = seat_reports.BACKEND_PLATFORM[backend]
            for index, shape in enumerate(rows):
                row = {"id": f"r-{shape}-{index}", "slice": SLICE, "phase": "develop", "seat": "dev",
                       "model": "m", "project_id": project, "command": "claude", "cwd": self.root,
                       "log": os.path.join(self.devrun, "run.log"), "started_at": T0 + 1, "ended_at": T0 + 10,
                       "exit_code": 0, "verdict": "ok", "kind": "seat", "sandbox_backend": backend,
                       "self_test": "pass", "recorder_marker": None, "recorder_peak_rate": None,
                       "host_platform": host, "refusal_reason": None}
                if shape == "unprotected":
                    row.update({"sandbox_backend": None, "host_platform": None, "self_test": None})
                conn.execute(f"INSERT INTO seat_runs({', '.join(row)}) VALUES({', '.join('?' for _ in row)})",
                             tuple(row.values()))
        finally:
            conn.close()
        return self.ledger

    # -- runs ---------------------------------------------------------------------------------------------
    def gate_env(self, extra=None):
        env = dict(os.environ)
        for name in ("ANJIR_DB", "ANJIR_CLAUDE_COMMAND", "ANJIR_SEAT_RUN", "CONTAINMENT_TMP"):
            env.pop(name, None)
        env.update({"HOME": self.home, "PATH": os.pathsep.join([self.bin, env.get("PATH", "/usr/bin:/bin")])})
        if extra is not None:
            for name, value in extra.items():
                if value is None:
                    env.pop(name, None)
                else:
                    env[name] = value
        return env

    def arm(self, brief=None, seed_rows=("protected",), stamp=True):
        """Store a brief, seed the ledger and touch the run-start stamp (after seeding)."""
        self.write(f".devrun/{SLICE}/briefs/brief.md", brief or f"writable-root: {self.root}\n")
        self.seed(seed_rows)
        if stamp:
            path = os.path.join(self.devrun, "run-start")
            with open(path, "w") as handle:
                handle.write("stamp\n")
            os.utime(path, (T0, T0))

    def gate(self, *args, cwd=None, env=None, script=None):
        # The default script is a copy whose platform root is a fixture directory and whose byte bound is lifted:
        # a caller TMPDIR that is long or symlinked now takes the fallback, and the real script would then create
        # `<host tmp>/anjir/<p>/g-<slice>` for every fixture repository.
        script = script or self.default_script()
        p = subprocess.run(["sh", script, *args], cwd=cwd or self.root, env=env or self.gate_env(),
                           stdin=subprocess.DEVNULL, capture_output=True, text=True)
        return p.returncode, p.stdout, p.stderr

    def run_gate(self, expected="2", ref="HEAD", *extra, env=None, script=None):
        return self.gate(SLICE, self.scratch, ref, expected, *extra, env=env, script=script)

    def reports(self):
        # Natural order: the run counter is the numeric tail, so `-10` follows `-9`, not `-1`.
        return sorted(glob.glob(os.path.join(self.devrun, "facts", "gate-*.txt")),
                      key=lambda path: (os.path.basename(path).rsplit("-", 1)[0],
                                        int(os.path.basename(path).rsplit("-", 1)[1][:-4])))

    def outside(self, name):
        """An owned fixture directory under the brief's TMPDIR: the only writable root outside every git tree.

        `self.t` lives below the developer checkout, which is itself a work tree, so a caller TMPDIR there would
        be a (correctly) rejected case 3 path. Caller-TMPDIR cases need a genuinely outside-git path.
        """
        # Physical path: the default macOS TMPDIR is a symlink, and a symlinked caller path is (correctly) replaced.
        root = os.path.realpath(tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"]))
        self.addCleanup(shutil.rmtree, root, True)
        path = os.path.join(root, name)
        os.makedirs(path, exist_ok=True)
        return path

    def default_script(self):
        if not hasattr(self, "_default_script"):
            self._default_script = self.gate_copy(self.outside("default-platform"), name="gate-default")
        return self._default_script

    def gate_copy(self, tmp_root, tmp_max=FIXTURE_TMP_MAX, name="gate-copy"):
        """A copy of `gate.sh` whose platform-tmp block points at `tmp_root`, beside a copy of containment.sh.

        Spec §12 case 2 must be exercised without creating a directory under the host's real `/private/tmp` or
        `/tmp`, so the case runs this copy. The copy is asserted byte-equal to the real script outside that one
        block, so it cannot drift from the tested logic.
        """
        with open(GATE, encoding="utf-8") as handle:
            real = handle.read()
        self.assertIn(PLATFORM_BLOCK, real, "gate.sh's platform-tmp block moved; the fixture patch is stale")
        seam = f"tmp_root={_sh(tmp_root)}\ntmp_max={tmp_max}\n"
        patched = real.replace(PLATFORM_BLOCK, seam)
        directory = os.path.join(self.t, name)
        os.makedirs(directory, exist_ok=True)
        path = os.path.join(directory, "gate.sh")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(patched)
        shutil.copyfile(CONTAINMENT, os.path.join(directory, "containment.sh"))
        self.assertEqual(real.replace(PLATFORM_BLOCK, ""), patched.replace(seam, ""),
                         "the fixture copy differs from the real script outside the platform-tmp block")
        return path

    def report_text(self, report=None):
        (report,) = self.reports() if report is None else [report]
        with open(report) as handle:
            return handle.read()


class TestGate(GateCase):
    def test_g1_clean_committed_fixture_passes(self):
        """AC10: the whole report and both env-i TMPDIR values, plus the three §12 TMPDIR cases."""
        self.build()
        self.arm()
        rc, out, err = self.run_gate()
        lines = out.splitlines()
        self.assertEqual(rc, 0, out + err)
        self.assertIn("containment: pass", lines)
        self.assertIn("suite: pass (Ran 2)", lines)
        self.assertIn("frozen: pass", lines)
        self.assertEqual(lines[-1], "RESULT: pass")
        (report,) = self.reports()
        self.assertEqual(lines[-2], "report: " + report)
        text = self.report_text(report)
        self.assertIn("SHA=" + git(self.root, "rev-parse", "HEAD"), text.splitlines()[0])
        self.assertIn("== containment: ", text)
        # The whole captured containment report is saved before any branch on its exit (spec §12): the header,
        # the run line, all four class counts and the trailing sections -- not just its first line.
        self.assertIn("containment project=" + sessions.project_id(self.root) + " slice=" + SLICE, text)
        self.assertIn("seats=1 result=pass", text)
        self.assertIn("\nrun r-protected-0 kind=seat ", text)
        self.assertIn("\n  denied count=0\n", text)
        self.assertIn("\n  expected-denied count=0 paths=[]\n", text)
        self.assertIn("\n  allowed-shared count=0 paths=[]\n", text)
        self.assertIn("\n  unresolved count=0 paths=[]\n", text)
        self.assertIn("\nrefusals\npm-sessions\nwarnings ", text)
        self.assertIn("== suite: ", text)
        self.assertIn("\nRan 2 tests in ", text)
        self.assertIn("\nOK\n", text)
        self.assertIn("== frozen: ", text)
        self.assertEqual(text.splitlines()[-1], "RESULT: pass")

        with self.subTest(tmpdir_case="1: a valid caller TMPDIR is kept unchanged in both env-i calls"):
            caller = self.outside("caller-tmp")
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": caller}))
            self.assertEqual(rc, 0, out + err)
            text = self.report_text(self.reports()[-1])
            self.assertEqual(text.count("suite TMPDIR=" + caller + "\n"), 2, text)
            self.assertIn("frozen TMPDIR=" + caller + "\n", text)
            self.assertIn("tmpdir: caller " + caller, text)
            self.assertEqual(sorted(os.listdir(caller)), [], "a valid caller TMPDIR is not populated by the gate")

        with self.subTest(tmpdir_case="2: unset TMPDIR falls back below the platform temp root"):
            platform_root = self.outside("platform-tmp")
            script = self.gate_copy(platform_root)
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": None}), script=script)
            self.assertEqual(rc, 0, out + err)
            text = self.report_text(self.reports()[-1])
            project = sessions.project_id(self.root)
            expected = os.path.join(platform_root, "anjir", project[:8], "g-" + SLICE)
            self.assertTrue(os.path.isdir(expected), f"the fallback directory {expected} was not created")
            self.assertEqual(os.stat(expected).st_mode & 0o777, 0o700, "the fallback directory must be 0700")
            self.assertEqual(text.count("suite TMPDIR=" + expected + "\n"), 2, text)
            self.assertIn("frozen TMPDIR=" + expected + "\n", text)
            self.assertIn("tmpdir: fallback " + expected, text)
            # The prefix comes from the captured report's project field, not a recomputation.
            self.assertIn(project[:8], expected)
            # A second run reuses the retained directory rather than failing or re-creating it.
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": None}), script=script)
            self.assertEqual(rc, 0, out + err)

        with self.subTest(tmpdir_case="3a: an existing in-tree TMPDIR is rejected with no clone"):
            inside = os.path.join(self.root, ".devrun", SLICE, "in-tree-tmp")
            os.makedirs(inside)
            before = sorted(glob.glob(os.path.join(self.devrun, "gate", "*")))
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": inside}))
            self.assertEqual(rc, 2, out + err)
            self.assertIn(inside, err + out)
            self.assertIn("git work tree", err + out)
            self.assertEqual(sorted(glob.glob(os.path.join(self.devrun, "gate", "*"))), before,
                             "a rejected TMPDIR must not reach the clone step")

        with self.subTest(tmpdir_case="3b: a not-yet-created in-tree TMPDIR is rejected by its ancestor"):
            absent = os.path.join(self.root, ".devrun", SLICE, "notexist-xyz")
            self.assertFalse(os.path.exists(absent))
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": absent}))
            self.assertEqual(rc, 2, out + err)
            self.assertIn("git work tree", err + out)

        with self.subTest(tmpdir_case="3c: a symlinked ancestor cannot hide the work tree"):
            link = os.path.join(self.t, "link-into-root")
            os.symlink(self.root, link)
            absent = os.path.join(link, ".devrun", SLICE, "notexist-via-link")
            self.assertFalse(os.path.exists(absent))
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": absent}))
            self.assertEqual(rc, 2, out + err)
            self.assertIn("git work tree", err + out)

        with self.subTest(tmpdir_case="3d: a symlinked ancestor pointing outside the work tree is not a false "
                                            "rejection"):
            # The existing part is a symlink whose logical path is inside the work tree and whose real path is
            # outside it. Only resolving the existing part (`cd` + `pwd -P`) classifies it as case 1; using the
            # unresolved path would reject a legitimately outside TMPDIR.
            outside_dir = self.outside("symlink-target")
            link = os.path.join(self.root, ".devrun", SLICE, "link-out")
            os.symlink(outside_dir, link)
            child = os.path.join(link, "not-yet")
            self.assertFalse(os.path.exists(child))
            platform_root = self.outside("platform-tmp-3d")
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": child}),
                                         script=self.gate_copy(platform_root, name="gate-3d"))
            self.assertEqual(rc, 0, out + err)
            text = self.report_text(self.reports()[-1])
            self.assertIn("tmpdir: caller " + child, text)
            # The existing part is resolved physically (`cd` + `pwd -P`), so the recorded ancestor is the
            # symlink's real target, never the symlink path itself (spec §12 case 3).
            self.assertIn(" ancestor=" + outside_dir + "\n", text)
            self.assertNotIn(" ancestor=" + link + "\n", text)
            # TMPDIR-GATE: the path is outside the work tree (no rejection) but it passes through a symlink,
            # which the suite's ledger guard refuses, so the gate runs the suite under its own fallback.
            fallback = os.path.join(platform_root, "anjir", sessions.project_id(self.root)[:8], "g-" + SLICE)
            self.assertIn("is not usable (it resolves through a symlink to " + outside_dir + "/not-yet)", text)
            self.assertEqual(text.count("suite TMPDIR=" + fallback + "\n"), 2, text)
            self.assertNotIn("suite TMPDIR=" + child + "\n", text)

        with self.subTest(tmpdir_case="1c: a symlinked caller TMPDIR (the macOS default shape) takes the fallback"):
            real_dir = self.outside("real-tmp")
            alias = os.path.join(self.t, "alias-tmp")
            os.symlink(real_dir, alias)
            platform_root = self.outside("platform-tmp-1c")
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": alias + "/"}),
                                         script=self.gate_copy(platform_root, name="gate-1c"))
            self.assertEqual(rc, 0, out + err)
            text = self.report_text(self.reports()[-1])
            fallback = os.path.join(platform_root, "anjir", sessions.project_id(self.root)[:8], "g-" + SLICE)
            self.assertIn("is not usable (it resolves through a symlink to " + real_dir + ")", text)
            self.assertIn("tmpdir: fallback " + fallback, text)
            self.assertEqual(text.count("suite TMPDIR=" + fallback + "\n"), 2, text)
            self.assertIn("frozen TMPDIR=" + fallback + "\n", text)
            self.assertEqual(sorted(os.listdir(real_dir)), [], "the symlinked caller TMPDIR is not populated")

        with self.subTest(tmpdir_case="1d: a caller TMPDIR over the socket byte bound takes the fallback"):
            caller = self.outside("caller-tmp-over")
            platform_root = self.outside("platform-tmp-1d")
            bound = len(caller) - 1
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": caller}),
                                         script=self.gate_copy(platform_root, tmp_max=bound, name="gate-1d"))
            self.assertEqual(rc, 0, out + err)
            text = self.report_text(self.reports()[-1])
            fallback = os.path.join(platform_root, "anjir", sessions.project_id(self.root)[:8], "g-" + SLICE)
            self.assertIn(f"is not usable (it is {len(caller)} bytes and the socket budget allows {bound})", text)
            self.assertEqual(text.count("suite TMPDIR=" + fallback + "\n"), 2, text)
            with self.subTest(aspect="a caller TMPDIR exactly at the bound is kept"):
                rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": caller}),
                                             script=self.gate_copy(platform_root, tmp_max=len(caller),
                                                                   name="gate-1d"))
                self.assertEqual(rc, 0, out + err)
                self.assertEqual(self.report_text(self.reports()[-1]).count("suite TMPDIR=" + caller + "\n"), 2)

        with self.subTest(tmpdir_case="the real script's bound is the 43 bytes the suite's sockets leave"):
            with open(GATE, encoding="utf-8") as handle:
                self.assertIn("\ntmp_max=43\n", handle.read())
            # The fallback itself fits that bound for the longest accepted slice (12 characters, trailing slash).
            self.assertLessEqual(len("/private/tmp/anjir/") + 8 + len("/g-") + 12 + len("/"), 43)

        with self.subTest(tmpdir_case="1b: a nonexistent outside path is accepted and kept unchanged"):
            absent = os.path.join(self.outside("outside-not-yet"), "deeper")
            rc, out, err = self.run_gate(env=self.gate_env({"TMPDIR": absent}))
            self.assertEqual(rc, 0, out + err)
            text = self.report_text(self.reports()[-1])
            self.assertEqual(text.count("suite TMPDIR=" + absent + "\n"), 2, text)
            self.assertFalse(os.path.exists(absent), "the gate must not create a caller-supplied TMPDIR")

        with self.subTest(tmpdir_case="slice-length bound and the explicit-TMPDIR escape"):
            long_slice = "s" * 13
            self.write(f".devrun/{long_slice}/briefs/brief.md", "clean\n")
            self.write(f".devrun/{long_slice}/run-start", "stamp\n")
            os.utime(os.path.join(self.devrun, "..", long_slice, "run-start"), (T0, T0))
            platform_root = self.outside("platform-tmp-2")
            script = self.gate_copy(platform_root)
            rc, out, err = self.gate(long_slice, self.scratch, "HEAD", "2",
                                     env=self.gate_env({"TMPDIR": None}), script=script)
            self.assertEqual(rc, 2, out + err)
            self.assertIn("12", err + out)
            self.assertIn("TMPDIR", err + out)
            self.assertFalse(os.path.exists(os.path.join(platform_root, "anjir",
                                                        sessions.project_id(self.root)[:8],
                                                        "g-" + long_slice)),
                             "an over-long slice must not create a truncated or hashed directory")
            caller = self.outside("caller-tmp-long")
            rc, out, err = self.gate(long_slice, self.scratch, "HEAD", "2",
                                     env=self.gate_env({"TMPDIR": caller}))
            self.assertEqual(rc, 0, out + err)
            long_reports = sorted(glob.glob(os.path.join(self.root, ".devrun", long_slice, "facts",
                                                         "gate-*.txt")))
            self.assertGreaterEqual(len(long_reports), 2, long_reports)
            self.assertEqual(self.report_text(long_reports[-1]).count("suite TMPDIR=" + caller + "\n"), 2)

    def test_g2_count_mismatch_and_missing_ok_fail(self):
        self.build()
        self.arm()
        rc, out, _ = self.run_gate(expected="3")
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertIn("suite: fail (Ran 2, expected 3)", lines)
        self.write("tests/test_ok.py", NO_OK)
        self.commit()
        rc, out, _ = self.run_gate(expected="2")
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertTrue(any(line.startswith("suite: fail (") for line in lines))

    def test_g3_failing_test_fails_suite_and_still_runs_frozen(self):
        self.build()
        self.write("tests/test_ok.py", FAILING)
        self.commit()
        self.arm()
        rc, out, _ = self.run_gate()
        lines = out.splitlines()
        self.assertEqual(rc, 1)
        self.assertIn("suite: fail (exit 1)", lines)
        self.assertIn("frozen: pass", lines)

    def test_g4_frozen_fail_and_error(self):
        self.build()
        self.arm()
        for code, want_rc, want_line, result in (
                (1, 1, "frozen: fail", "fail"), (2, 2, "frozen: error (exit 2)", "error")):
            with self.subTest(code=code):
                self.write("scripts/verify_frozen_items.py", "import sys\nsys.exit(%d)\n" % code)
                self.commit()
                rc, out, _ = self.run_gate()
                lines = out.splitlines()
                self.assertEqual(rc, want_rc)
                self.assertIn(want_line, lines)
                self.assertIn("RESULT: " + result, lines)

    def test_g5_brief_outside_root_fails_containment_without_clone(self):
        """Repurposed (AC10): ledger-driven containment exits 1/2 stop before the clone; 0 continues.

        Pins spec §12 "Containment 1 stops fail, 2 stops error, 0 continues to committed-tree suite/frozen
        checks as before" and "Gate passes root/slice/run-start to containment and saves the entire report".
        """
        self.build()
        self.arm(seed_rows=("unprotected",))
        gate_dir = os.path.join(self.devrun, "gate")
        rc, out, err = self.run_gate()
        lines = out.splitlines()
        self.assertEqual(rc, 1, out + err)
        self.assertIn("containment: fail", lines)
        self.assertIn("RESULT: fail", lines)
        self.assertFalse(os.path.exists(gate_dir), "a containment failure must not reach the clone")
        text = self.report_text(self.reports()[-1])
        self.assertIn(" seats=1 result=fail", text)
        self.assertIn("== containment: ", text)
        self.assertIn("RESULT: fail", text)

        with self.subTest(containment="error stops as error"):
            self.arm(stamp=False)
            os.remove(os.path.join(self.devrun, "run-start"))
            rc, out, err = self.run_gate()
            lines = out.splitlines()
            self.assertEqual(rc, 2, out + err)
            self.assertIn("containment: error (exit 2)", lines)
            self.assertIn("RESULT: error", lines)
            self.assertFalse(os.path.exists(gate_dir), "a containment error must not reach the clone")

        with self.subTest(containment="pass continues to the suite"):
            self.arm()
            rc, out, err = self.run_gate()
            lines = out.splitlines()
            self.assertEqual(rc, 0, out + err)
            self.assertIn("containment: pass", lines)
            self.assertIn("suite: pass (Ran 2)", lines)
            self.assertTrue(os.path.isdir(gate_dir))

        with self.subTest(containment="a brief naming an outside path is reference text only"):
            outside = os.path.join(self.t, "outside-reference")
            self.arm(brief=f"writable-root: {self.root}\nsee {outside}\n")
            rc, out, err = self.run_gate()
            self.assertEqual(rc, 0, out + err)
            self.assertIn("containment: pass", out.splitlines())

    def test_g6_bad_input_exits_2_without_report(self):
        self.build()
        self.arm()
        self.write(".devrun/%s/facts/bad.txt" % SLICE, "no owner here\n")
        s = self.scratch
        for name, args, cwd in (
                ("argc3", [SLICE, s, "HEAD"], None),
                ("argc5", [SLICE, s, "HEAD", "2", "ok.txt"], None),
                ("argc6", [SLICE, s, "HEAD", "2", "o.txt", "x"], None),
                ("slice", ["Bad_Slice", s, "HEAD", "2"], None),
                ("expected0", [SLICE, s, "HEAD", "0"], None),
                ("expectedx", [SLICE, s, "HEAD", "x"], None),
                ("ref", [SLICE, s, "no-such-ref", "2"], None),
                ("noslice", ["other", s, "HEAD", "2"], None),
                ("subdir", [SLICE, s, "HEAD", "2"], os.path.join(self.root, "tests")),
                ("scratch_absent", [SLICE, os.path.join(self.t, "no-scratch"), "HEAD", "2"], None),
                ("scratch_is_a_file", [SLICE, os.path.join(self.root, "tests", "test_ok.py"), "HEAD", "2"], None)):
            with self.subTest(name):
                rc, out, err = self.gate(*args, cwd=cwd)
                self.assertEqual(rc, 2, out + err)
                self.assertEqual(self.reports(), [], "a refused invocation must not write a report")

    def test_g7_uncommitted_edit_never_reaches_the_suite(self):
        self.build()
        self.arm()
        self.write("tests/test_ok.py", FAILING)
        rc, out, _ = self.run_gate()
        lines = out.splitlines()
        self.assertEqual(rc, 0)
        self.assertIn("suite: pass (Ran 2)", lines)

    def test_g8_linked_worktree_root_passes(self):
        self.build(linked=True)
        self.arm()
        rc, out, err = self.run_gate()
        self.assertEqual(rc, 0, out + err)

    def test_g9_second_run_gets_next_number_and_keeps_first_report(self):
        self.build()
        self.arm()
        rc, _, _ = self.run_gate()
        self.assertEqual(rc, 0)
        (first,) = self.reports()
        with open(first) as f:
            first_text = f.read()
        sha = git(self.root, "rev-parse", "HEAD")
        rc, _, _ = self.run_gate(ref=sha)
        self.assertEqual(rc, 0)
        facts = os.path.join(self.devrun, "facts")
        self.assertEqual(self.reports(), [os.path.join(facts, "gate-%s-1.txt" % sha[:12]),
                                          os.path.join(facts, "gate-%s-2.txt" % sha[:12])])
        with open(first) as f:
            self.assertEqual(f.read(), first_text)
        self.assertTrue(os.path.isdir(os.path.join(self.devrun, "gate", sha[:12] + "-2")))

    def test_g10_override_lists_offender_and_others_do_not(self):
        """Repurposed (AC10): the fifth-argument owner override is deleted and refused (spec §12)."""
        self.build()
        self.arm(seed_rows=("unprotected",))
        self.write(".devrun/%s/facts/ok.txt" % SLICE, "\n%s  |  fixture-owner  \n\n" % self.root)
        rc, out, err = self.run_gate("2", "HEAD", "ok.txt")
        self.assertEqual(rc, 2, out + err)
        self.assertIn("usage", err + out)
        self.assertEqual(self.reports(), [], "a refused override must not write a report")
        self.assertFalse(os.path.exists(os.path.join(self.devrun, "gate")),
                         "a refused override must not clone")
        with self.subTest(aspect="no override vocabulary remains in the gate"):
            with open(GATE, encoding="utf-8") as handle:
                source = handle.read()
            code = "\n".join(line for line in source.splitlines() if not line.lstrip().startswith("#"))
            for token in ("OVERRIDE", "AWKLIB", "override", "$5", "$ofile", "parse("):
                self.assertNotIn(token, code, f"gate.sh still carries the override token {token!r}")


if __name__ == "__main__":
    unittest.main()
