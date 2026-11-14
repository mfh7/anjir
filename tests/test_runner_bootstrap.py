"""MP2 Task 2 (R4, R5; AC4, AC6): deterministic manifest and installed-client identity helper.

Fixture roots live under this copy's `.devrun/mp2/t2/` and are removed at cleanup. No daemon, socket,
live installation or seat is involved: the helper is stdlib-only and its digest is pure content. The
only process seam is a fixture `git` on PATH, used to prove the manifest never consults Git.
"""
import os
import shutil
import sys
import tempfile
import unittest
from unittest import mock

import support  # noqa: F401  shared test isolation (the F9 scan in test_outbox.py requires it)
import anjirlib.core.runner_bootstrap as rb

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

BASE_FILES = {
    "anjirlib/__init__.py": b"# fixture package\n",
    "anjirlib/core/__init__.py": b"",
    "anjirlib/core/mod.py": b"VALUE = 1\n",
    "anjirlib/core/seat-write-list.json": b'{"paths": []}\n',
    "anjirlib/core/native/helper.c": b"int helper(void) { return 0; }\n",
    "anjirlib/defaults/manifest.toml": b"[manifest]\nversion = 1\n",
    "scripts/capacity.sh": b"#!/bin/sh\nexit 0\n",
    "scripts/quota_lib.py": b"print('quota')\n",
    "anjirlib/README.md": b"docs are not runtime input\n",
    "anjirlib/.DS_Store": b"\x00ds\n",
    "anjirlib/core/editor.lock": b"lock\n",
    "tests/test_mod.py": b"# not runtime input\n",
    "pyproject.toml": b"[project]\n",
}


def write_tree(root, files):
    for rel, data in files.items():
        path = os.path.join(root, rel)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as handle:
            handle.write(data)
    return root


class BootstrapCase(unittest.TestCase):
    def setUp(self):
        base = os.path.join(REPO, ".devrun", "mp2", "t2")
        os.makedirs(base, exist_ok=True)
        self.tmp = tempfile.mkdtemp(prefix="rb-", dir=base)
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)

    def root(self, name="root", extra=None):
        files = dict(BASE_FILES)
        files.update(extra or {})
        return write_tree(os.path.join(self.tmp, name), files)

    def write(self, root, rel, data):
        full = os.path.join(root, rel)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "wb") as handle:
            handle.write(data)

    def test_mp2_manifest_vector(self):
        entries = (("anjirlib/__init__.py", b"# fixture\n"),
                   ("anjirlib/core/mod.py", b"VALUE = 1\n"),
                   ("anjirlib/z\u00e9.py", b""))
        self.assertEqual(rb.MANIFEST_VERSION, b"anjir-code-v1\0")
        self.assertEqual(
            rb.manifest_digest(entries),
            "97ce721f4456a4e912f08996f6c18e3c22d382b7cac8d07c34828b5d181420b1")
        # Eight-byte big-endian lengths frame pathname and content; a naive concatenation would collide.
        self.assertNotEqual(rb.manifest_digest((("anjirlib/a.py", b"ab"),)),
                            rb.manifest_digest((("anjirlib/ab", b""),)))
        # Paths sort by UTF-8 bytes: "z.py" precedes "z\u00e9.py" and every non-ASCII path follows ASCII.
        root = self.root("sort", {"anjirlib/z.py": b"", "anjirlib/z\u00e9.py": b"",
                                  "anjirlib/\u00e9.py": b""})
        names = [path for path, _ in rb.manifest_entries(root)
                 if path.startswith("anjirlib/") and path.endswith(".py")]
        self.assertEqual(names, sorted(names, key=lambda path: path.encode("utf-8")))
        self.assertEqual(names[-3:], ["anjirlib/z.py", "anjirlib/z\u00e9.py", "anjirlib/\u00e9.py"])
        self.assertEqual(rb.manifest_digest(rb.manifest_entries(root)), rb.code_digest(root))

    def test_mp2_manifest_inputs(self):
        root = self.root("a")
        baseline = rb.code_digest(root)
        self.assertEqual(baseline, rb.code_digest(self.root("b")))  # same bytes, two roots
        alias = os.path.join(self.tmp, "alias")
        os.symlink(root, alias)
        self.assertEqual(baseline, rb.code_digest(alias))
        self.assertEqual(baseline, rb.code_digest(os.path.join(root, "..", "a")))
        # Every included runtime class is live: Python, write-list JSON, defaults TOML, native C, capacity.
        for rel, data in (("anjirlib/core/mod.py", b"VALUE = 2\n"),
                          ("anjirlib/core/seat-write-list.json", b'{"paths": ["x"]}\n'),
                          ("anjirlib/defaults/manifest.toml", b"[manifest]\nversion = 2\n"),
                          ("anjirlib/core/native/helper.c", b"int helper(void) { return 1; }\n"),
                          ("scripts/capacity.sh", b"#!/bin/sh\nexit 1\n"),
                          ("scripts/quota_lib.py", b"print('quota2')\n")):
            self.write(root, rel, data)
            self.assertNotEqual(baseline, rb.code_digest(root), rel)
            self.write(root, rel, BASE_FILES[rel])
        self.assertEqual(baseline, rb.code_digest(root))

        # Add, delete and rename of an included file all change the inventory.
        self.assertNotEqual(baseline, rb.code_digest(self.root("add", {"anjirlib/core/extra.py": b"X = 1\n"})))
        renamed = self.root("rename")
        os.rename(os.path.join(renamed, "anjirlib/core/mod.py"),
                  os.path.join(renamed, "anjirlib/core/mod2.py"))
        self.assertNotEqual(baseline, rb.code_digest(renamed))
        deleted = self.root("delete")
        os.unlink(os.path.join(deleted, "anjirlib/core/mod.py"))
        self.assertNotEqual(baseline, rb.code_digest(deleted))

        # Non-inputs: mtime, docs, tests, pyproject, bytecode, .DS_Store, editor locks, dot components and
        # the executable bit. Untracked runtime-class files were already covered by the add case.
        noise = self.root("noise")
        os.utime(os.path.join(noise, "anjirlib/core/mod.py"), (1, 1))
        self.write(noise, "anjirlib/README.md", b"changed docs\n")
        self.write(noise, "tests/test_mod.py", b"# changed\n")
        self.write(noise, "pyproject.toml", b"[project]\nname = 'x'\n")
        self.write(noise, "anjirlib/core/__pycache__/mod.cpython-312.pyc", b"\x00pyc2")
        self.write(noise, "anjirlib/notes.txt", b"ignored\n")
        self.write(noise, "anjirlib/core/.hidden.py", b"ignored dot component\n")
        self.write(noise, "anjirlib/core/editor.lock", b"lock2\n")
        self.write(noise, "anjirlib/.DS_Store", b"\x00ds2")
        self.assertEqual(baseline, rb.code_digest(noise))
        os.chmod(os.path.join(noise, "anjirlib/core/mod.py"), 0o755)
        self.assertEqual(baseline, rb.code_digest(noise))

    def test_mp2_manifest_failures(self):
        # A symlink on an included path or on a traversed package directory is refused, not followed.
        linked = self.root("symlink-file")
        os.unlink(os.path.join(linked, "anjirlib/core/mod.py"))
        os.symlink(os.path.join(linked, "anjirlib/core/seat-write-list.json"),
                   os.path.join(linked, "anjirlib/core/mod.py"))
        with self.assertRaises(rb.ManifestError):
            rb.code_digest(linked)
        traversed = self.root("symlink-dir")
        shutil.move(os.path.join(traversed, "anjirlib/core/native"),
                    os.path.join(traversed, "outside-native"))
        os.symlink(os.path.join(traversed, "outside-native"),
                   os.path.join(traversed, "anjirlib/core/native"))
        with self.assertRaises(rb.ManifestError):
            rb.code_digest(traversed)
        # An ignored editor-lock symlink is not an included input and cannot break identity.
        ignored = self.root("ignored-lock")
        os.unlink(os.path.join(ignored, "anjirlib/core/editor.lock"))
        os.symlink(os.path.join(ignored, "missing-target"),
                   os.path.join(ignored, "anjirlib/core/editor.lock"))
        self.assertEqual(rb.code_digest(self.root("ignored-twin")), rb.code_digest(ignored))
        # The two capacity inputs are required: a missing one fails explicitly.
        missing = self.root("missing-capacity")
        os.unlink(os.path.join(missing, "scripts/quota_lib.py"))
        with self.assertRaises(rb.ManifestError):
            rb.code_digest(missing)
        unreadable = self.root("unreadable")
        target = os.path.join(unreadable, "anjirlib/core/mod.py")
        os.chmod(target, 0o000)
        self.addCleanup(os.chmod, target, 0o644)
        if os.geteuid() != 0:
            with self.assertRaises(rb.ManifestError):
                rb.code_digest(unreadable)
        # Repeated inventories must agree; a second, different read is an explicit failure.
        stable = rb.manifest_entries(self.root("stable"))
        self.assertTrue(stable)
        with mock.patch.object(rb, "manifest_entries", side_effect=[stable, stable[:-1]]):
            with self.assertRaises(rb.ManifestError):
                rb.code_digest(self.root("stable"))
        # No Git lookup: a fixture git that records invocation must never run, even inside a checkout-
        # shaped tree. `REPO` itself is a real clone, so the digest is also produced here without Git.
        store = os.path.join(self.tmp, "bin")
        os.makedirs(store)
        marker = os.path.join(self.tmp, "git-called")
        git = os.path.join(store, "git")
        with open(git, "w", encoding="utf-8") as handle:
            handle.write("#!/bin/sh\necho \"$@\" >> " + marker + "\nexit 3\n")
        os.chmod(git, 0o755)
        with mock.patch.dict(os.environ, {"PATH": store + os.pathsep + os.environ.get("PATH", "")}):
            self.assertTrue(rb.code_digest(REPO))
        self.assertFalse(os.path.exists(marker), "manifest must not invoke Git")

    def test_mp2_installed_identity(self):
        root = self.root("pkg")
        expected = rb.code_digest(root)
        twin = self.root("twin")  # same bytes, different root: not a qualifying client
        alias = os.path.join(self.tmp, "pkg-alias")
        os.symlink(root, alias)
        venv_python = os.path.join(self.tmp, "venv", "bin", "python")
        os.makedirs(os.path.dirname(venv_python))
        os.symlink(sys.executable, venv_python)  # the normal venv executable symlink
        triple = rb.installed_identity(root, alias, venv_python)
        self.assertEqual(set(triple), {"code_digest", "source_root", "python"})
        self.assertEqual(triple["code_digest"], expected)
        self.assertEqual(triple["source_root"], os.path.realpath(root))
        self.assertEqual(triple["python"], venv_python)  # pathname retained, never realpath'd
        # Canonical equality: alias and `..` qualify; prefix, sibling, third checkout and subdir do not.
        self.assertEqual(rb.installed_identity(os.path.join(root, "..", "pkg"), root, venv_python), triple)
        for repo in (None, "", "relative/path", twin, root + "-prefix",
                     os.path.join(root, "anjirlib"), os.path.join(self.tmp, "missing")):
            self.assertEqual(rb.installed_identity(root, repo, venv_python), {}, repo)
        # The package root is the imported package's parent, never cwd.
        previous = os.getcwd()
        os.chdir(self.tmp)
        self.addCleanup(os.chdir, previous)
        self.assertEqual(rb.installed_identity(root, root, venv_python)["code_digest"], expected)
        # A qualifying client with a broken digest fails explicitly; it never pretends to be unmarked.
        broken = self.root("broken")
        os.unlink(os.path.join(broken, "anjirlib/core/mod.py"))
        os.symlink("nowhere", os.path.join(broken, "anjirlib/core/mod.py"))
        with self.assertRaises(rb.IdentityError):
            rb.installed_identity(broken, broken, venv_python)
        with self.assertRaises(rb.IdentityError):
            rb.installed_identity(os.path.join(self.tmp, "absent"), root, venv_python)
        for bad in ("", "python3", None):
            with self.assertRaises(rb.IdentityError):
                rb.installed_identity(root, root, bad)
        # A non-qualifying client with a strange interpreter still sends nothing.
        self.assertEqual(rb.installed_identity(root, twin, "python3"), {})
