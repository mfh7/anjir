"""PX2 §3.3 release automation tests (plan Task 4, revision 2.4).

`scripts/release.sh VERSION SLICE-CODE` validates a PM-selected version and applies the five declared
records only in a temporary Git fixture repository beneath `<repo-root>/.devrun/px2`; no test touches this
worktree. The first-real-release test builds a full tracked-tree fixture with `git -C <repo-root> archive
HEAD | tar -x`, tags it with the version in its own `pyproject.toml`, and uses SLICE `PX2` (whose roadmap
release cell contains `·`), so S1 holds. The three fixture mismatch forms and the fake-`uv` gate test come
from the `PX2 release-tool spec correction` and `PX2 spec approved at revision 3.3` decision rows; the
fourth mismatch form (CHANGELOG) lives only in the Mutations table.
"""
import os
import shlex
import shutil
import stat
import subprocess
import sys
import tempfile
import time
import unittest

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PARENT = os.path.join(REPO_ROOT, ".devrun", "px2")
SCRIPT = os.path.join(REPO_ROOT, "scripts", "release.sh")
SPEC = os.path.join(REPO_ROOT, "docs", "specs", "2026-09-30-anjir-px2-design.md")

BASE = "0.10.0"          # fixture tag version (also the fixture's pyproject/uv.lock version)
NEXT_PATCH = "0.10.1"    # exactly one patch step above BASE
SLICE = "PX2"            # the plan's slice; its fixture roadmap row exists with a `·` release cell

ROADMAP = """# roadmap / ledger

| Slice | Origin | Dates | Branch / commits | Release |
| --- | --- | --- | --- | --- |
| [x] OLD — an older slice | req 2026-01-01 00:00 · start 2026-01-01 00:00 · done 2026-01-02 00:00 | old · abc1234 | PR: #1 · 0.9.0 |
| [ ] PX2 — Test and tool infrastructure | req 2026-01-03 00:00 · start — · done — | — · — | PR: — · not yet released |
"""

CHANGELOG = """# Changelog

## [Unreleased]
### Added
- a new thing worth releasing

## [{base}] - 2026-01-02
### Added
- the previous release
""".format(base=BASE)

PYPROJECT = """[project]
name = "anjir"
version = "{base}"
description = "fixture"
requires-python = ">=3.12"
dependencies = []
""".format(base=BASE)

MANIFEST = """schema = 1
version = "{base}"
seats = ["dev"]
""".format(base=BASE)

UV_LOCK = """version = 1
revision = 3
requires-python = ">=3.12"

[[package]]
name = "anjir"
version = "{base}"
source = {{ virtual = "." }}
""".format(base=BASE)

# The minimal packaging test: it records each run in `gate_runs.log` (ignored by the fixture .gitignore),
# which lets the order and rerun tests observe that the gate actually executed.
PACKAGING = """import unittest


class TestPackagingFixture(unittest.TestCase):
    def test_gate_ran(self):
        with open("gate_runs.log", "a") as f:
            f.write("gate\\n")
        self.assertTrue(True)
"""

PACKAGING_WITH_FAILING_SENTINEL = PACKAGING + """

class TestPackagingSentinel(unittest.TestCase):
    def test_px2_injected_gate_failure(self):
        self.fail("PX2 injected packaging-gate failure")
"""


def run_git(*args, cwd):
    subprocess.run(["git", *args], cwd=cwd, check=True, stdin=subprocess.DEVNULL, capture_output=True)


def make_shim(path, body):
    with open(path, "w") as f:
        f.write(body)
    os.chmod(path, os.stat(path).st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    return path


class Fixture:
    """One temporary Git repository beneath <repo-root>/.devrun/px2 with the four release records."""

    def __init__(self, tag=True):
        os.makedirs(PARENT, exist_ok=True)
        self.root = tempfile.mkdtemp(dir=PARENT)
        self.docs = os.path.join(self.root, "docs")
        self.tests = os.path.join(self.root, "tests")
        os.makedirs(self.docs)
        os.makedirs(self.tests)
        os.makedirs(os.path.join(self.root, "anjirlib", "defaults"))
        self.write("pyproject.toml", PYPROJECT)
        self.write("uv.lock", UV_LOCK)
        self.write("anjirlib/defaults/manifest.toml", MANIFEST)
        self.write("CHANGELOG.md", CHANGELOG)
        self.write("docs/roadmap.md", ROADMAP)
        self.write("tests/test_packaging.py", PACKAGING)
        self.write(".gitignore", "gate_runs.log\ntests/__pycache__/\n")
        run_git("init", "-q", cwd=self.root)
        run_git("-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "add", "-A", cwd=self.root)
        run_git("-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "commit", "-qm", "base",
                cwd=self.root)
        if tag:
            run_git("tag", "v" + BASE, cwd=self.root)

    def path(self, rel):
        return os.path.join(self.root, rel)

    def write(self, rel, text):
        with open(self.path(rel), "w") as f:
            f.write(text)

    def read(self, rel):
        with open(self.path(rel)) as f:
            return f.read()

    def rm(self):
        shutil.rmtree(self.root, ignore_errors=True)


class ReleaseCase(unittest.TestCase):

    def setUp(self):
        os.makedirs(PARENT, exist_ok=True)

    def fixture(self, tag=True):
        fx = Fixture(tag=tag)
        self.addCleanup(fx.rm)
        return fx

    def run_release(self, fx, *args, env=None, raw=False):
        e = dict(os.environ)
        if env:
            e.update(env)
        if raw:
            argv = list(args)
        elif len(args) == 1:
            argv = [args[0], SLICE]
        else:
            argv = list(args)
        p = subprocess.run(["sh", SCRIPT, *argv], cwd=fx.root, env=e,
                           stdin=subprocess.DEVNULL, capture_output=True, text=True)
        return p.returncode, p.stdout, p.stderr

    def status_paths(self, fx):
        p = subprocess.run(["git", "status", "--porcelain"], cwd=fx.root, check=True,
                           stdin=subprocess.DEVNULL, capture_output=True, text=True)
        return sorted(line.split()[-1] for line in p.stdout.splitlines() if line.strip())

    def head(self, fx):
        p = subprocess.run(["git", "rev-parse", "HEAD"], cwd=fx.root, check=True,
                           stdin=subprocess.DEVNULL, capture_output=True, text=True)
        return p.stdout.strip()

    def tags(self, fx):
        p = subprocess.run(["git", "tag", "--list"], cwd=fx.root, check=True,
                           stdin=subprocess.DEVNULL, capture_output=True, text=True)
        return sorted(p.stdout.split())

    def gate_runs(self, fx):
        path = fx.path("gate_runs.log")
        return 0 if not os.path.exists(path) else len(self.read_text(path).splitlines())

    def read_text(self, path):
        if not os.path.exists(path):
            return ""
        with open(path) as f:
            return f.read()

    def changelog_top(self, fx):
        return next(line for line in fx.read("CHANGELOG.md").splitlines() if line.startswith("## ["))

    def release_cell(self, fx, slice_=SLICE):
        for line in fx.read("docs/roadmap.md").splitlines():
            stripped = line.strip()
            if stripped.startswith("| [") and f"] {slice_} " in line:
                cells = line.split("|")
                return cells[-2].strip()
        raise AssertionError(f"no roadmap row for {slice_}")


class TestArgumentsAndSteps(ReleaseCase):

    def test_missing_and_invalid_arguments_exit_2(self):
        fx = self.fixture()
        for args in ([], ["0.10.1"], ["v0.10.1", SLICE], ["0.10", SLICE], ["0.10.1.2", SLICE],
                     ["0.10.1-rc1", SLICE], ["0.10.1+build", SLICE], ["x.y.z", SLICE], ["", SLICE]):
            rc, out, err = self.run_release(fx, *args, raw=True)
            self.assertEqual(rc, 2, (args, out, err))
        # a valid invocation on the same fixture still works, proving the rejects were the arguments
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 0, (out, err))

    def test_leading_zero_version_exits_2(self):
        """Code-review round 1 finding 4: strict SemVer rejects a leading zero in any part."""
        fx = self.fixture()
        for version in ("0.10.01", "0.10.03", "01.10.1", "0.010.1"):
            self.assertNotEqual(version, NEXT_PATCH, "the control must not be the rejected form")
            rc, out, err = self.run_release(fx, version)
            self.assertEqual(rc, 2, (version, out, err))
        # the valid one-step next version still works, proving the rejects were the version form
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 0, (out, err))

    def test_no_local_release_tag_exits_2(self):
        fx = self.fixture(tag=False)
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 2, (out, err))

    def test_version_must_be_exactly_one_semver_step(self):
        for version, expected in [("0.10.1", 0), ("0.11.0", 0), ("1.0.0", 0),
                                  ("0.10.2", 1), ("0.12.0", 1), ("0.10.0", 1), ("0.9.9", 1)]:
            fx = self.fixture()
            rc, out, err = self.run_release(fx, version)
            self.assertEqual(rc, expected, (version, out, err))

    def test_slice_row_lookup_errors_exit_1(self):
        fx = self.fixture()
        rc, out, err = self.run_release(fx, NEXT_PATCH, "PX9")
        self.assertEqual(rc, 1, (out, err))
        rc, out, err = self.run_release(fx, NEXT_PATCH, "NOPE-CODE")
        self.assertEqual(rc, 1, (out, err))
        # ambiguous: two PX2 rows
        fx.write("docs/roadmap.md", ROADMAP + "| [ ] PX2 — a duplicate | req · start — · done — | — · — "
                                             "| PR: — · not yet released |\n")
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 1, (out, err))


class TestSuccessAndOrder(ReleaseCase):

    def test_four_record_success_stdout_and_only_four_files(self):
        fx = self.fixture()
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        # stdout is asserted as one tuple so a writer mutation shows the divergent file in the failure.
        self.assertEqual((rc, out), (0, "pyproject.toml\nuv.lock\nCHANGELOG.md\ndocs/roadmap.md\n"
                                        "anjirlib/defaults/manifest.toml\n"), err)
        self.assertEqual(self.status_paths(fx), ["CHANGELOG.md", "anjirlib/defaults/manifest.toml", "docs/roadmap.md",
                                                  "pyproject.toml", "uv.lock"])
        self.assertIn('version = "' + NEXT_PATCH + '"', fx.read("pyproject.toml"))
        self.assertIn('version = "' + NEXT_PATCH + '"', fx.read("uv.lock"))
        self.assertEqual(fx.read("anjirlib/defaults/manifest.toml"), MANIFEST.replace(BASE, NEXT_PATCH))
        self.assertTrue(self.changelog_top(fx).startswith("## [" + NEXT_PATCH + "] - "), fx.read("CHANGELOG.md"))
        self.assertNotIn("Unreleased", fx.read("CHANGELOG.md"))
        self.assertEqual(self.release_cell(fx), "PR: — · " + NEXT_PATCH)

    def test_write_then_reread_then_gate_order(self):
        # A divergent fixture exits 1 after writing, and neither the uv check nor the packaging gate runs.
        fx = self.fixture()
        fx.write("pyproject.toml", '[project]\nname = "anjir"\nversion="0.10.0"\n')
        fakebin = os.path.join(fx.root, "fakebin")
        os.makedirs(fakebin)
        marker = os.path.join(fx.root, "uv-ran.marker")
        make_shim(os.path.join(fakebin, "uv"), "#!/bin/sh\ntouch " + shlex.quote(marker) + "\nexit 0\n")
        rc, out, err = self.run_release(fx, NEXT_PATCH, env={"PATH": fakebin + os.pathsep + os.environ["PATH"]})
        self.assertEqual((rc, out), (1, "pyproject.toml\n"), err)
        self.assertFalse(os.path.exists(marker), "the gate/uv check must not run before a successful reread")
        self.assertEqual(self.gate_runs(fx), 0)
        self.assertIn('version = "' + NEXT_PATCH + '"', fx.read("uv.lock"))  # the other writes happened

    def test_gate_failure_keeps_content_without_rollback(self):
        fx = self.fixture()
        fx.write("tests/test_packaging.py", PACKAGING_WITH_FAILING_SENTINEL)
        run_git("-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "add", "-A", cwd=fx.root)
        run_git("-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "commit", "-qm", "sentinel",
                cwd=fx.root)
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 1, (out, err))
        self.assertIn("PX2 injected packaging-gate failure", out + err)
        # no rollback: the candidate content is kept (git shows the diff)
        self.assertIn('version = "' + NEXT_PATCH + '"', fx.read("pyproject.toml"))
        self.assertIn('version = "' + NEXT_PATCH + '"', fx.read("uv.lock"))
        self.assertTrue(self.changelog_top(fx).startswith("## [" + NEXT_PATCH + "] - "))
        self.assertEqual(self.release_cell(fx), "PR: — · " + NEXT_PATCH)


class TestSafety(ReleaseCase):

    def test_no_network_tag_commit_push_rebase_or_uv_lock(self):
        fx = self.fixture()
        before_head, before_tags = self.head(fx), self.tags(fx)
        fakebin = os.path.join(fx.root, "fakebin")
        os.makedirs(fakebin)
        log = os.path.join(fx.root, "git-calls.log")
        real_git = shutil.which("git")
        make_shim(os.path.join(fakebin, "git"), (
            "#!/bin/sh\n"
            "printf '%s\\n' \"$*\" >> " + shlex.quote(log) + "\n"
            "case \"$1\" in\n"
            "  tag) case \"$2\" in --list|-l) exec " + shlex.quote(real_git) + " \"$@\";; esac;;\n"
            "  commit|push|rebase|fetch|checkout|reset|stash|add|merge|pull)\n"
            "    echo \"release.sh must not run git $1\" >&2; exit 9;;\n"
            "esac\n"
            "exec " + shlex.quote(real_git) + " \"$@\"\n"))
        uv_log = os.path.join(fx.root, "uv-calls.log")
        make_shim(os.path.join(fakebin, "uv"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + shlex.quote(uv_log) + "\nexit 0\n")
        env = {"PATH": fakebin + os.pathsep + os.environ["PATH"]}
        rc, out, err = self.run_release(fx, NEXT_PATCH, env=env)
        self.assertEqual(rc, 0, (out, err))
        self.assertEqual(self.head(fx), before_head)
        self.assertEqual(self.tags(fx), before_tags)
        calls = self.read_text(log)
        for forbidden in ("commit", "push", "rebase", "fetch", "checkout", "reset", "stash"):
            self.assertNotIn(forbidden, calls, calls)
        self.assertNotIn("git tag -a", calls)
        self.assertNotIn("git tag v", calls)
        # `uv lock` (which would rewrite the lock) is never run; only `lock --check`.
        self.assertEqual(self.read_text(uv_log).splitlines(), ["lock --check"])


class TestS1Precedence(ReleaseCase):

    def test_first_run_replaces_not_yet_released(self):
        fx = self.fixture()
        before = fx.read("docs/roadmap.md")
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 0, (out, err))
        self.assertEqual(self.release_cell(fx), "PR: — · " + NEXT_PATCH)
        self.assertNotIn("not yet released", fx.read("docs/roadmap.md"))
        self.assertIn("req 2026-01-03 00:00 · start — · done —", fx.read("docs/roadmap.md"))  # other cells kept
        self.assertIn("PR: #1 · 0.9.0", fx.read("docs/roadmap.md"))  # the older row is untouched

    def test_top_heading_equal_to_latest_tag_exits_1(self):
        fx = self.fixture()
        fx.write("CHANGELOG.md", "# Changelog\n\n## [{0}] - 2026-01-02\n### Added\n- shipped\n".format(BASE))
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 1, (out, err))
        self.assertIn("write the CHANGELOG entry under ## [Unreleased] first", out + err)
        self.assertIn('version = "' + BASE + '"', fx.read("pyproject.toml"))  # nothing written

    def test_missing_or_empty_unreleased_entry_exits_1(self):
        fx = self.fixture()
        fx.write("CHANGELOG.md", "# Changelog\n\n## [Unreleased]\n\n## [{0}] - 2026-01-02\n- old\n".format(BASE))
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 1, (out, err))
        fx2 = self.fixture()
        fx2.write("CHANGELOG.md", "# Changelog\n\n## [0.9.0] - 2026-01-01\n- older still\n")
        rc, out, err = self.run_release(fx2, NEXT_PATCH)
        self.assertEqual(rc, 1, (out, err))

    def test_unreleased_with_unreleased_version_heading_exits_1(self):
        fx = self.fixture()
        fx.write("CHANGELOG.md",
                 "# Changelog\n\n## [Unreleased]\n- new\n\n## [0.10.1] - 2026-01-02\n- pending\n")
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 1, (out, err))
        self.assertIn("Unreleased", fx.read("CHANGELOG.md"))


class TestReruns(ReleaseCase):

    def test_same_version_rerun_repeats_reread_and_gates(self):
        fx = self.fixture()
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 0, (out, err))
        heading = self.changelog_top(fx)
        runs = self.gate_runs(fx)
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual((rc, out), (0, "no change\n"), err)
        self.assertEqual(self.changelog_top(fx), heading)  # date unchanged
        self.assertEqual(self.gate_runs(fx), runs + 1, "the packaging gate must run again")
        # the uv check runs again too, in `lock --check` form
        fakebin = os.path.join(fx.root, "fakebin")
        os.makedirs(fakebin)
        uv_log = os.path.join(fx.root, "uv-calls.log")
        make_shim(os.path.join(fakebin, "uv"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + shlex.quote(uv_log) + "\nexit 0\n")
        rc, out, err = self.run_release(fx, NEXT_PATCH, env={"PATH": fakebin + os.pathsep + os.environ["PATH"]})
        self.assertEqual((rc, out), (0, "no change\n"), err)
        self.assertEqual(self.read_text(uv_log).splitlines(), ["lock --check"])

    def test_rerun_after_gate_failure_then_fixed(self):
        fx = self.fixture()
        fakebin = os.path.join(fx.root, "fakebin")
        os.makedirs(fakebin)
        uv_shim = os.path.join(fakebin, "uv")
        make_shim(uv_shim, "#!/bin/sh\necho FAKE-UV-FAILURE-MARKER\nexit 1\n")
        env = {"PATH": fakebin + os.pathsep + os.environ["PATH"]}
        rc, out, err = self.run_release(fx, NEXT_PATCH, env=env)
        self.assertEqual(rc, 1, (out, err))
        self.assertIn("FAKE-UV-FAILURE-MARKER", out + err)
        # rerun while the gate still fails: exit 1 with the gate output, no `no change`
        rc, out, err = self.run_release(fx, NEXT_PATCH, env=env)
        self.assertEqual(rc, 1, (out, err))
        self.assertIn("FAKE-UV-FAILURE-MARKER", out + err)
        self.assertNotIn("no change", out)
        # fix the cause: the same-version rerun now reports no change and exits 0
        make_shim(uv_shim, "#!/bin/sh\nexit 0\n")
        rc, out, err = self.run_release(fx, NEXT_PATCH, env=env)
        self.assertEqual((rc, out), (0, "no change\n"), err)

    def test_different_unreleased_version_replaces_all_four_records(self):
        fx = self.fixture()
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual(rc, 0, (out, err))
        rc, out, err = self.run_release(fx, "0.11.0")
        self.assertEqual(rc, 0, (out, err))
        self.assertIn('version = "0.11.0"', fx.read("pyproject.toml"))
        self.assertIn('version = "0.11.0"', fx.read("uv.lock"))
        self.assertIn('version = "0.11.0"', fx.read("anjirlib/defaults/manifest.toml"))
        top = self.changelog_top(fx)
        self.assertTrue(top.startswith("## [0.11.0] - "), top)
        self.assertNotIn("0.10.1", top)
        cell = self.release_cell(fx)
        self.assertEqual(cell, "PR: — · 0.11.0")
        self.assertTrue(cell.startswith("PR:"), cell)  # the PR: text is retained


class TestGates(ReleaseCase):

    def test_fake_uv_lock_check_failure_exits_1_keeps_content(self):
        fx = self.fixture()
        fakebin = os.path.join(fx.root, "fakebin")
        os.makedirs(fakebin)
        uv_log = os.path.join(fx.root, "uv-calls.log")
        make_shim(os.path.join(fakebin, "uv"),
                  "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + shlex.quote(uv_log) + "\necho FAKE-UV-FAILURE-MARKER\nexit 1\n")
        rc, out, err = self.run_release(fx, NEXT_PATCH, env={"PATH": fakebin + os.pathsep + os.environ["PATH"]})
        self.assertEqual(rc, 1, (out, err))
        self.assertIn("FAKE-UV-FAILURE-MARKER", out + err)
        # the offline proof targets the check form specifically
        self.assertEqual(self.read_text(uv_log).splitlines(), ["lock --check"])
        # changed candidate content kept, no rollback
        self.assertIn('version = "' + NEXT_PATCH + '"', fx.read("pyproject.toml"))
        self.assertIn('version = "' + NEXT_PATCH + '"', fx.read("uv.lock"))

    def test_real_packaging_gate_command_is_used(self):
        fx = self.fixture()
        fakebin = os.path.join(fx.root, "fakebin")
        os.makedirs(fakebin)
        py_log = os.path.join(fx.root, "python-calls.log")
        make_shim(os.path.join(fakebin, "python3"),
                  "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + shlex.quote(py_log) + "\nexec " + shlex.quote(sys.executable) + " \"$@\"\n")
        env = {"PATH": fakebin + os.pathsep + os.environ["PATH"]}
        rc, out, err = self.run_release(fx, NEXT_PATCH, env=env)
        self.assertEqual(rc, 0, (out, err))
        calls = self.read_text(py_log).splitlines()
        self.assertTrue(any("-m unittest discover -s tests -t tests -p test_packaging.py" in c for c in calls),
                        calls)


class TestDivergentFixtures(ReleaseCase):
    """T1: the unmodified writer leaves the post-write reread divergent for three fixture forms."""

    def divergent(self, fx, divergent_file):
        rc, out, err = self.run_release(fx, NEXT_PATCH)
        self.assertEqual((rc, out), (1, divergent_file + "\n"), err)
        self.assertEqual(self.gate_runs(fx), 0, "the gate must not run after a divergent reread")
        # five writes happened: the other four records carry the candidate version
        records = {"pyproject.toml": 'version = "' + NEXT_PATCH + '"',
                   "uv.lock": 'version = "' + NEXT_PATCH + '"',
                   "CHANGELOG.md": "## [" + NEXT_PATCH + "] - ",
                   "docs/roadmap.md": "· " + NEXT_PATCH,
                   "anjirlib/defaults/manifest.toml": 'version = "' + NEXT_PATCH + '"'}
        for rel, marker in records.items():
            if rel == divergent_file:
                continue
            self.assertIn(marker, fx.read(rel), rel)

    def test_pyproject_divergent_format_mismatch(self):
        fx = self.fixture()
        fx.write("pyproject.toml", '[project]\nname = "anjir"\nversion="0.10.0"\n')
        self.divergent(fx, "pyproject.toml")

    def test_uv_lock_missing_anjir_block_mismatch(self):
        fx = self.fixture()
        fx.write("uv.lock", "version = 1\nrevision = 3\nrequires-python = \">=3.12\"\n")
        self.divergent(fx, "uv.lock")

    def test_roadmap_release_cell_without_version_part_mismatch(self):
        fx = self.fixture()
        fx.write("docs/roadmap.md", ROADMAP.replace("· not yet released", "not yet released"))
        self.divergent(fx, "docs/roadmap.md")


class TestFirstRealRelease(ReleaseCase):

    def test_first_real_release_full_tree(self):
        """U2: a full tracked-tree fixture, tagged with its own pyproject version, runs the real gate."""
        os.makedirs(PARENT, exist_ok=True)
        root = tempfile.mkdtemp(dir=PARENT)
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        # full tracked tree, archived from the repository root (plan revision 2.4 minor 3)
        probe = subprocess.run(["git", "-C", REPO_ROOT, "rev-parse", "--is-inside-work-tree"],
                               capture_output=True, text=True)
        if probe.returncode != 0 or probe.stdout.strip() != "true":
            self.skipTest(f"{REPO_ROOT} is not a Git work tree; `git archive HEAD` cannot build the fixture")
        archive = subprocess.run(["git", "-C", REPO_ROOT, "archive", "HEAD"], check=True, capture_output=True)
        subprocess.run(["tar", "-x", "-C", root], input=archive.stdout, check=True)
        # A project may deliberately track this otherwise ignored file. Model that source-tree input and force
        # it into the fixture index too, rather than letting the copied .gitignore silently change its meaning.
        project_file = os.path.join(root, ".anjir", "project.toml")
        os.makedirs(os.path.dirname(project_file), exist_ok=True)
        with open(project_file, "w") as f:
            f.write('schema = 1\nid = "release-fixture"\nname = "Release fixture"\n')
        run_git("init", "-q", cwd=root)
        run_git("-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "add", "-A", cwd=root)
        run_git("-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "add", "-f", ".anjir/project.toml", cwd=root)
        run_git("-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "commit", "-qm", "fixture",
                cwd=root)
        run_git("ls-files", "--error-unmatch", ".anjir/project.toml", cwd=root)
        # tag the fixture with the version in its own pyproject.toml
        import tomllib
        with open(os.path.join(root, "pyproject.toml"), "rb") as f:
            fixture_version = tomllib.load(f)["project"]["version"]
        run_git("tag", "v" + fixture_version, cwd=root)
        # write the `## [Unreleased]` entry
        with open(os.path.join(root, "CHANGELOG.md")) as f:
            text = f.read()
        with open(os.path.join(root, "CHANGELOG.md"), "w") as f:
            f.write(text.replace("## [" + fixture_version + "]",
                                 "## [Unreleased]\n### Added\n- the next thing\n\n## [" + fixture_version + "]",
                                 1))
        major, minor, patch = (int(x) for x in fixture_version.split("."))
        version = f"{major}.{minor}.{patch + 1}"  # exactly one patch step above the tag
        e = dict(os.environ)
        p = subprocess.run(["sh", SCRIPT, version, SLICE], cwd=root, env=e, stdin=subprocess.DEVNULL,
                           capture_output=True, text=True)
        self.assertEqual((p.returncode, p.stdout),
                         (0, "pyproject.toml\nuv.lock\nCHANGELOG.md\ndocs/roadmap.md\nanjirlib/defaults/manifest.toml\n"), p.stderr)
        with open(os.path.join(root, "pyproject.toml"), "rb") as f:
            self.assertEqual(tomllib.load(f)["project"]["version"], version)
        with open(os.path.join(root, "anjirlib", "defaults", "manifest.toml"), "rb") as f:
            self.assertEqual(tomllib.load(f)["version"], version)


if __name__ == "__main__":
    unittest.main()
