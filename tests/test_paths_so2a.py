"""SO2a Task 1: the isolated bootstrap path service (R1/R10/R12; AC1, AC3).

Every fixture root is a temporary directory under the shared per-method `.devrun/so2/` isolation
(`tests/support.py`); no path here reads the user's live home, served database or Pi root.
"""
import ast
import hashlib
import inspect
import json
import os
import shlex
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from anjirlib.core import adapters
from anjirlib.core import config
from anjirlib.core import config_codec
from anjirlib.core import config_store
from anjirlib.core import context
from anjirlib.core import db as core_db
from anjirlib.core import handoffs
from anjirlib.core import protocol
from anjirlib.core import sessions
from anjirlib.core.errors import AnjirError

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
EXTENSION = os.path.join(REPO_ROOT, "pi-extension", "anjir.ts")
INSTALL_SH = os.path.join(REPO_ROOT, "scripts", "install.sh")
WRAPPER_SH = os.path.join(REPO_ROOT, "scripts", "anjir-wrapper.sh")
PATHS_PY = os.path.join(REPO_ROOT, "anjirlib", "core", "paths.py")


def _installation_literal_fallbacks():
    """AC5 source scan: non-docstring string constants under the repo that name an installation root
    literal (``~/.anjir``/``~/.claude``/``~/.codex``). The sanctioned Python Pi fallback lives only in
    ``paths.pi_home``; every other runtime consumer must resolve through ``paths``. Project-relative
    ``.anjir/outbox``/``project.toml`` literals are separate constants and are not installation roots."""
    hits = []
    targets = [os.path.join(REPO_ROOT, "anjir.py")]
    for base, _dirs, files in os.walk(os.path.join(REPO_ROOT, "anjirlib")):
        targets += [os.path.join(base, f) for f in files if f.endswith(".py")]
    for path in targets:
        with open(path, encoding="utf-8") as handle:
            tree = ast.parse(handle.read(), path)
        docstrings = set()
        for node in ast.walk(tree):
            if isinstance(node, (ast.Module, ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                body = getattr(node, "body", [])
                if body and isinstance(body[0], ast.Expr) and isinstance(body[0].value, ast.Constant) \
                        and isinstance(body[0].value.value, str):
                    docstrings.add(id(body[0].value))
        for node in ast.walk(tree):
            if isinstance(node, ast.Constant) and isinstance(node.value, str) and id(node) not in docstrings:
                if node.value.startswith(("~/.anjir", "~/.claude", "~/.codex")):
                    hits.append((os.path.relpath(path, REPO_ROOT), node.value))
    return hits


def _paths():
    """Import the new module at call time: the RED run must discover one method and fail for the
    missing module, never zero tests from an import-isolation accident."""
    from anjirlib.core import paths
    return paths


def _inside_work_tree(path):
    """SO2a Fix 5: True when `path` sits inside a git work tree, proved by a bounded `git rev-parse
    --show-toplevel` that succeeds there. The probe never reads the user's global git configuration and
    a missing git is not a work tree (the product's own discovery would find none either)."""
    try:
        probe = subprocess.run(["git", "rev-parse", "--show-toplevel"], cwd=path, timeout=10,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    except OSError:
        return False
    return probe.returncode == 0


def _system_temp_root():
    """`tempfile.gettempdir()` as if TMPDIR/TEMP/TMP were unset: the OS default temporary root."""
    saved = tempfile.tempdir
    saved_env = {name: os.environ.pop(name, None) for name in ("TMPDIR", "TEMP", "TMP")}
    try:
        tempfile.tempdir = None
        return os.path.realpath(tempfile.gettempdir())
    finally:
        tempfile.tempdir = saved
        for name, value in saved_env.items():
            if value is not None:
                os.environ[name] = value


def _non_git_root(preferred, prefix="anjir-project-"):
    """SO2a Fix 5: a fresh temporary root proved to sit outside every git work tree.

    §3.4 enforces the git-index rule only for a project file inside a work tree, so a project fixture
    created under a work tree is refused by the product (`... is not in the git index`) whenever TMPDIR
    points inside a checkout. Each candidate is accepted only when `git rev-parse --show-toplevel`
    (`timeout=10`) fails in it: the test temp root first, then the OS default temporary root (TMPDIR,
    TEMP and TMP ignored) when the test temp root is itself inside a work tree. A run with no
    non-git temporary root available fails here as a fixture error, never as a product outcome.
    """
    for base in (os.path.realpath(preferred), _system_temp_root()):
        if base and not _inside_work_tree(base):
            return tempfile.mkdtemp(dir=base, prefix=prefix)
    raise AssertionError(f"no temporary root outside a git work tree (tried {preferred!r})")


class TestPathsSO2a(unittest.TestCase):
    def setUp(self):
        self.root = tempfile.mkdtemp()  # under the suite's own TMPDIR
        self.addCleanup(shutil.rmtree, self.root, ignore_errors=True)
        self.home = os.path.join(self.root, "home")
        os.makedirs(self.home)
        self.bootstrap_path = os.path.join(self.home, ".config", "anjir", "bootstrap.toml")

    def _write_bootstrap(self, text, home=None):
        path = os.path.join(home or self.home, ".config", "anjir", "bootstrap.toml")
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as handle:
            handle.write(text)

    def _env(self, **over):
        env = {"HOME": self.home}
        env.update(over)
        return env

    def test_q01_precedence(self):
        paths = _paths()
        # (a) no bootstrap and no ANJIR_HOME: every default derives from the expanded ~/.anjir
        env = self._env()
        home = os.path.join(self.home, ".anjir")
        self.assertEqual(paths.home(env=env), home)
        self.assertEqual(paths.store_dir("state", env=env), home)
        self.assertEqual(paths.store_dir("cache", env=env), home)
        self.assertEqual(paths.store_dir("memory", env=env), os.path.join(home, "memory"))
        self.assertEqual(paths.store_dir("backups", env=env), os.path.join(home, "backups"))
        self.assertEqual(paths.state_file(env=env), os.path.join(home, "state.db"))
        self.assertEqual(paths.store_dir("config", env=env), home)
        self.assertEqual(paths.integration("venv", env=env), os.path.join(home, "venv"))
        self.assertEqual(paths.integration("claude_home", env=env), os.path.join(self.home, ".claude"))
        self.assertEqual(paths.integration("codex_home", env=env), os.path.join(self.home, ".codex"))
        # empty Claude/Codex retain unset semantics; empty ANJIR_VENV is invalid
        self.assertEqual(paths.integration("claude_home", env=self._env(CLAUDE_HOME="")),
                         os.path.join(self.home, ".claude"))
        self.assertEqual(paths.integration("codex_home", env=self._env(CODEX_HOME="")),
                         os.path.join(self.home, ".codex"))
        with self.assertRaises(AnjirError) as cm_venv:
            paths.integration("venv", env=self._env(ANJIR_VENV=""))
        self.assertEqual(cm_venv.exception.code, 2)

        # (b) a present bootstrap supplies home and every store/integration key
        boot_home = os.path.join(self.root, "boot-home")
        self._write_bootstrap(
            "schema = 1\n"
            f'home = "{boot_home}"\n'
            "[stores]\n"
            f'state = "{self.root}/served"\n'
            f'memory = "{self.root}/mem"\n'
            f'backups = "{self.root}/bak"\n'
            f'cache = "{self.root}/cache"\n'
            "[integrations]\n"
            f'venv = "{self.root}/venv"\n'
            f'claude_home = "{self.root}/claude"\n'
            f'codex_home = "{self.root}/codex"\n')
        self.assertEqual(paths.home(env=env), boot_home)
        self.assertEqual(paths.store_dir("state", env=env), os.path.join(self.root, "served"))
        self.assertEqual(paths.store_dir("memory", env=env), os.path.join(self.root, "mem"))
        self.assertEqual(paths.store_dir("backups", env=env), os.path.join(self.root, "bak"))
        self.assertEqual(paths.store_dir("cache", env=env), os.path.join(self.root, "cache"))
        self.assertEqual(paths.state_file(env=env), os.path.join(self.root, "served", "state.db"))
        self.assertEqual(paths.store_dir("config", env=env), os.path.join(self.root, "served"))
        self.assertEqual(paths.integration("venv", env=env), os.path.join(self.root, "venv"))
        self.assertEqual(paths.integration("claude_home", env=env), os.path.join(self.root, "claude"))
        self.assertEqual(paths.integration("codex_home", env=env), os.path.join(self.root, "codex"))
        # env wins over the bootstrap; empty Claude/Codex fall back to the bootstrap value
        self.assertEqual(paths.home(env=self._env(ANJIR_HOME=os.path.join(self.root, "env-home"))),
                         os.path.join(self.root, "env-home"))
        self.assertEqual(paths.integration("venv", env=self._env(ANJIR_VENV=os.path.join(self.root, "v2"))),
                         os.path.join(self.root, "v2"))
        self.assertEqual(paths.integration("claude_home", env=self._env(CLAUDE_HOME="")),
                         os.path.join(self.root, "claude"))
        self.assertEqual(paths.integration("codex_home", env=self._env(CODEX_HOME="")),
                         os.path.join(self.root, "codex"))
        # ANJIR_DB overrides the state filename and therefore the config sibling
        db = os.path.join(self.root, "custom", "state.db")
        env_db = self._env(ANJIR_DB=db)
        self.assertEqual(paths.state_file(env=env_db), db)
        self.assertEqual(paths.store_dir("config", env=env_db), os.path.dirname(db))

        # (c) read_bootstrap returns {path, sha256, data} from one bytes read; absent is None
        boot = paths.read_bootstrap(env=env)
        self.assertEqual(set(boot), {"path", "sha256", "data"})
        self.assertEqual(boot["path"], self.bootstrap_path)
        with open(boot["path"], "rb") as handle:
            self.assertEqual(boot["sha256"], hashlib.sha256(handle.read()).hexdigest())
        self.assertEqual(boot["data"]["home"], boot_home)
        os.unlink(boot["path"])
        self.assertIsNone(paths.read_bootstrap(env=env))

        # (d) the explicit served filename wins for its config despite a misleading ANJIR_DB
        custom = os.path.join(self.root, "elsewhere", "custom.db")
        os.makedirs(os.path.dirname(custom))
        conn = sqlite3.connect(custom)
        self.addCleanup(conn.close)
        with mock.patch.dict(os.environ, {"ANJIR_DB": os.path.join(self.root, "misleading", "other.db")}):
            self.assertEqual(paths.config_file(conn),
                             os.path.join(os.path.realpath(os.path.dirname(custom)), "config.db"))

        # (e) in-memory state has no config sibling; ANJIR_DB=:memory: is preserved
        memory = sqlite3.connect(":memory:")
        self.addCleanup(memory.close)
        self.assertIsNone(paths.config_file(memory))
        self.assertEqual(paths.state_file(env=self._env(ANJIR_DB=":memory:")), ":memory:")
        with self.assertRaises(AnjirError) as cm_mem:
            paths.store_dir("config", env=self._env(ANJIR_DB=":memory:"))
        self.assertEqual(cm_mem.exception.code, 2)

        # (f) normalization is abspath, not filesystem resolve: a symlinked env path stays as given
        real_dir = os.path.join(self.root, "real")
        link_dir = os.path.join(self.root, "link")
        os.makedirs(real_dir)
        os.symlink(real_dir, link_dir)
        self.assertEqual(paths.home(env=self._env(ANJIR_HOME=link_dir)), link_dir)
        self.assertEqual(paths.integration("venv", env=self._env(ANJIR_VENV=link_dir)), link_dir)

        # (g) path resolution never creates a directory or file
        before = set(os.listdir(self.root))
        paths.home(env=env)
        paths.store_dir("state", env=env)
        paths.store_dir("config", env=env)
        paths.state_file(env=env)
        paths.integration("venv", env=env)
        paths.integration("claude_home", env=env)
        paths.config_file(conn)
        self.assertEqual(set(os.listdir(self.root)), before)
        self.assertFalse(os.path.exists(os.path.join(home, "memory")))
        self.assertFalse(os.path.exists(os.path.join(self.home, ".claude")))

        # (h) the complete file is validated even when ANJIR_HOME overrides home
        env_win = self._env(ANJIR_HOME=os.path.join(self.root, "env-home"))
        bad_files = {
            "unknown top key": 'schema = 1\nnope = "/x"\n',
            "stores.config": 'schema = 1\n[stores]\nconfig = "/x"\n',
            "bool schema": "schema = true\n",
            "missing schema": 'home = "/x"\n',
            "schema 2": "schema = 2\n",
            "relative home": 'schema = 1\nhome = "rel"\n',
            "empty home": 'schema = 1\nhome = ""\n',
            "NUL home": 'schema = 1\nhome = "/x\\u0000y"\n',
            "CR home": 'schema = 1\nhome = "/x\\ry"\n',
            "LF home": 'schema = 1\nhome = "/x\\ny"\n',
            "unknown integration": 'schema = 1\n[integrations]\npi = "/x"\n',
        }
        for label, text in bad_files.items():
            with self.subTest(invalid=label):
                self._write_bootstrap(text)
                with self.assertRaises(AnjirError) as cm_bad:
                    paths.home(env=env_win)
                self.assertEqual(cm_bad.exception.code, 2)
        self._write_bootstrap("this is not = toml\n")
        with self.assertRaises(AnjirError) as cm_parse:
            paths.home(env=env_win)
        self.assertEqual(cm_parse.exception.code, 2)
        # invalid env overrides are rejected too (no bootstrap present, so the variable is the cause)
        os.unlink(self.bootstrap_path)
        with self.assertRaises(AnjirError) as cm_home_env:
            paths.home(env=self._env(ANJIR_HOME="rel"))
        self.assertEqual(cm_home_env.exception.code, 2)
        with self.assertRaises(AnjirError) as cm_home_empty:
            paths.home(env=self._env(ANJIR_HOME=""))
        self.assertEqual(cm_home_empty.exception.code, 2)
        self.assertIn("nonempty", str(cm_home_empty.exception))
        self.assertIn("ANJIR_HOME", str(cm_home_empty.exception))
        with self.assertRaises(AnjirError) as cm_venv_env:
            paths.integration("venv", env=self._env(ANJIR_VENV="rel"))
        self.assertEqual(cm_venv_env.exception.code, 2)
        with self.assertRaises(AnjirError) as cm_db_env:
            paths.state_file(env=self._env(ANJIR_DB="rel"))
        self.assertEqual(cm_db_env.exception.code, 2)

    def test_q02_validation(self):
        """AC2: validation names key/file/variable; a hidden invalid bootstrap still fails; the writable
        startup records one bootstrap_read per (path, byte hash), never content, and never on readonly."""
        paths = _paths()
        from anjirlib.core import config_store

        # (a) a bootstrap hidden by an environment override must still fail whole
        self._write_bootstrap("this is not = toml\n")
        env_win = self._env(ANJIR_HOME=os.path.join(self.root, "env-home"))
        with self.assertRaises(AnjirError) as cm_hidden:
            paths.home(env=env_win)
        self.assertEqual(cm_hidden.exception.code, 2)
        self.assertIn("bootstrap.toml", str(cm_hidden.exception))
        # the invalid file is named for each dotted key/type branch too
        for text, needle in [
                ('schema = 1\n[stores]\nconfig = "/x"\n', "stores.config"),
                ("schema = true\n", "schema"),
                ('schema = 1\nhome = "rel"\n', "home"),
                ('schema = 1\nhome = ""\n', "home"),
                ('schema = 1\nhome = "/x\\u0000y"\n', "home")]:
            with self.subTest(bad=needle):
                self._write_bootstrap(text)
                with self.assertRaises(AnjirError) as cm_bad:
                    paths.home(env=env_win)
                self.assertIn(needle, str(cm_bad.exception))
        os.unlink(self.bootstrap_path)
        # an invalid env override names the variable
        with self.assertRaises(AnjirError) as cm_var:
            paths.home(env=self._env(ANJIR_HOME="relative"))
        self.assertIn("ANJIR_HOME", str(cm_var.exception))

        # (a2) SO2a Fix 4 (early first pass findings 5 and 7a): the public `read_bootstrap` is the
        # plan-pinned interface `read_bootstrap(*, env=None)` -- a positional `env` is a TypeError and
        # `env=None` reads the process environment -- and an existing but unreadable bootstrap file raises
        # the named unreadable line (still through the `_package` conversion) and creates nothing.
        self._write_bootstrap('schema = 1\nhome = "%s"\n' % os.path.join(self.root, "boot-home-kw"))
        with self.assertRaises(TypeError):
            paths.read_bootstrap(self._env())
        with mock.patch.dict(os.environ, {"HOME": self.home}):
            self.assertEqual(paths.read_bootstrap()["data"]["home"],
                             os.path.join(self.root, "boot-home-kw"))
        self.assertEqual(paths.read_bootstrap(env=self._env())["data"]["home"],
                         os.path.join(self.root, "boot-home-kw"))

        def _restore_mode(path=self.bootstrap_path):
            if os.path.exists(path):
                os.chmod(path, 0o600)

        if os.geteuid() == 0:
            # recorded reason, not skipTest: as root the mode cannot block the read, so this subcase
            # cannot hold; the rest of the method still runs
            print("q02 (a2): unreadable-bootstrap subcase skipped: euid 0 can read a mode-000 file",
                  file=sys.stderr)
        else:
            os.chmod(self.bootstrap_path, 0o000)
            self.addCleanup(_restore_mode)
            before_listing = set(os.listdir(self.root))
            with self.assertRaises(AnjirError) as cm_unreadable:
                paths.read_bootstrap(env=self._env())
            self.assertEqual(cm_unreadable.exception.code, 2)
            self.assertIn("bootstrap.toml", str(cm_unreadable.exception))
            self.assertIn("unreadable", str(cm_unreadable.exception))
            self.assertEqual(set(os.listdir(self.root)), before_listing)
            self.assertFalse(os.path.exists(os.path.join(self.home, ".anjir")))
            os.chmod(self.bootstrap_path, 0o600)
        os.unlink(self.bootstrap_path)

        # (b) writable startup audits one event per valid (path, byte hash); repeat adds none
        os.environ["HOME"] = self.home
        self.addCleanup(os.environ.pop, "HOME", None)
        served = os.path.join(self.root, "served-q02")
        os.makedirs(served)
        self._write_bootstrap('schema = 1\nhome = "%s"\n' % os.path.join(self.root, "boot-home"))
        with open(os.path.join(served, "roster.toml"), "w") as handle:
            handle.write('''[seats.dev]\nposition = "Developer"\nnickname = "Dev"\n''')
        state = os.path.join(served, "state.db")

        def fresh_conn():
            conn = sqlite3.connect(state, isolation_level=None)
            conn.execute("CREATE TABLE IF NOT EXISTS events(id INTEGER PRIMARY KEY, at REAL, kind TEXT,"
                         " conv_id TEXT, msg_id TEXT, detail TEXT)")
            return conn

        def audit_events(conn):
            return [json.loads(row[0]) for row in
                    conn.execute("SELECT detail FROM events WHERE kind='bootstrap_read' ORDER BY id")]

        conn = fresh_conn()
        config_store.ensure(conn)
        events = audit_events(conn)
        self.assertEqual(len(events), 1)
        with open(self.bootstrap_path, "rb") as handle:
            digest = hashlib.sha256(handle.read()).hexdigest()
        self.assertEqual(events[0], {"path": self.bootstrap_path, "sha256": digest})
        # never the content or an env value in the detail
        raw_detail = conn.execute("SELECT detail FROM events WHERE kind='bootstrap_read'").fetchone()[0]
        self.assertNotIn("schema", raw_detail)
        self.assertNotIn("boot-home", raw_detail)
        # a repeat writable ensure with the same bytes adds no event
        config_store.ensure(conn)
        self.assertEqual(len(audit_events(conn)), 1)
        conn.close()
        # editing the file makes the new value visible and audits the new hash once; a readonly ensure
        # of the new bytes adds nothing
        self._write_bootstrap('schema = 1\nhome = "%s"\n' % os.path.join(self.root, "boot-home-2"))
        self.assertEqual(paths.home(env={"HOME": self.home}), os.path.join(self.root, "boot-home-2"))
        conn = fresh_conn()
        config_store.ensure(conn, readonly=True)
        self.assertEqual(len(audit_events(conn)), 1)
        config_store.ensure(conn)
        events = audit_events(conn)
        self.assertEqual(len(events), 2)
        self.assertNotEqual(events[0]["sha256"], events[1]["sha256"])
        conn.close()
        # a missing bootstrap emits no event
        os.unlink(self.bootstrap_path)
        conn = fresh_conn()
        config_store.ensure(conn)
        self.assertEqual(len(audit_events(conn)), 2)
        conn.close()

        # SO2a Task 5 (AC2 automatic startup extension): a real writable `db.connect` audits the bootstrap
        # through the automatic startup path, exactly once per (path, byte hash); a readonly connect records
        # nothing. The audit never stores content or env values.
        from anjirlib.core import db as core_db
        self._write_bootstrap('schema = 1\nhome = "%s"\n' % os.path.join(self.root, "boot-home-3"))
        served2 = os.path.join(self.root, "served-q02-auto")
        os.makedirs(served2)
        state2 = os.path.join(served2, "state.db")
        os.environ["ANJIR_DB"] = state2
        self.addCleanup(os.environ.pop, "ANJIR_DB", None)
        conn = core_db.connect(state2)
        auto_events = audit_events(conn)
        self.assertEqual(len(auto_events), 1)
        self.assertEqual(auto_events[0]["path"], self.bootstrap_path)
        with open(self.bootstrap_path, "rb") as handle:
            self.assertEqual(auto_events[0]["sha256"], hashlib.sha256(handle.read()).hexdigest())
        conn.close()
        # a readonly connect never audits
        conn = core_db.connect(state2, readonly=True)
        self.assertEqual(len(audit_events(conn)), 1)
        conn.close()
        # a second writable connect with the same bytes adds none
        conn = core_db.connect(state2)
        self.assertEqual(len(audit_events(conn)), 1)
        conn.close()

        # (c) SO2a Fix 6 (finding 1): marker/path resolution and the marker note run inside a startup
        # error boundary. A malformed bootstrap and an invalid location override each give an ordinary
        # command exactly one `anjir: <error>` diagnostic and exit 2 with no traceback and no marker or
        # store touched; `gate` keeps its fail-open result; session-start and codex-stop keep their hook
        # skip/guard behaviour and never derive a guessed marker path. Every arm is entered through the
        # real CLI entry (`anjir.main`), not only the shell wrapper.
        import contextlib as _ctx
        import io as _io
        import anjir as _anjir

        def _markers():
            return sorted(os.path.join(base, name) for base, _dirs, files in os.walk(self.root)
                          for name in files if name == "venv_was_broken")

        @_ctx.contextmanager
        def _cli_env(**values):
            names = ("ANJIR_HOME", "ANJIR_DB", "ANJIR_VENV", "CLAUDE_HOME", "CODEX_HOME", "HOME")
            saved = {name: os.environ.get(name) for name in names}
            for name in names:
                os.environ.pop(name, None)
            os.environ.update(values)
            try:
                yield
            finally:
                for name, value in saved.items():
                    if value is None:
                        os.environ.pop(name, None)
                    else:
                        os.environ[name] = value

        def _run_cli(argv):
            err, out = _io.StringIO(), _io.StringIO()
            with mock.patch.object(sys, "stdin", _io.StringIO("{}")), \
                    _ctx.redirect_stderr(err), _ctx.redirect_stdout(out):
                rc = _anjir.main(list(argv))
            return rc, out.getvalue(), err.getvalue()

        boundary_cases = {}
        bad_home = os.path.join(self.root, "boundary-bad-bootstrap")
        os.makedirs(os.path.join(bad_home, ".config", "anjir"))
        self._write_bootstrap("schema = 2\n", home=bad_home)
        boundary_cases["malformed bootstrap"] = {"HOME": bad_home}
        clean_home = os.path.join(self.root, "boundary-bad-override")
        os.makedirs(clean_home)
        boundary_cases["invalid location override"] = {"HOME": clean_home, "ANJIR_HOME": "relative"}

        for label, env_values in boundary_cases.items():
            with self.subTest(startup=label):
                with _cli_env(**env_values):
                    before_markers = _markers()
                    before_tree = sorted(os.listdir(env_values["HOME"]))
                    # an ordinary command: one named diagnostic, exit 2, no traceback, empty stdout
                    rc, out, err = _run_cli(["status"])
                    self.assertEqual((rc, out), (2, ""), err)
                    self.assertNotIn("Traceback", err)
                    lines = err.splitlines()
                    self.assertEqual(len(lines), 1, lines)
                    self.assertTrue(lines[0].startswith("anjir: "), lines)
                    self.assertIn("schema" if label == "malformed bootstrap" else "ANJIR_HOME", lines[0])
                    # gate: the specified fail-open result, one diagnostic, no traceback
                    rc, out, err = _run_cli(["gate"])
                    self.assertEqual((rc, out), (0, ""), err)
                    self.assertNotIn("Traceback", err)
                    lines = err.splitlines()
                    self.assertEqual(len(lines), 1, lines)
                    self.assertTrue(lines[0].startswith("anjir gate: could not check ("), lines)
                    self.assertTrue(lines[0].endswith("; not gating"), lines)
                    # both hook arms: their own skip/guard result, no traceback, no failure
                    for argv in (["session-start", "claude"], ["codex-stop"]):
                        with self.subTest(startup=label, hook=argv[0]):
                            rc, out, err = _run_cli(argv)
                            self.assertEqual(rc, 0, err)
                            self.assertNotIn("Traceback", err)
                            self.assertNotIn("venv_was_broken", err)
                    # nothing was created: no marker anywhere, no guessed store, no state directory
                    self.assertEqual(_markers(), before_markers)
                    self.assertEqual(sorted(os.listdir(env_values["HOME"])), before_tree)
                    self.assertFalse(os.path.exists(os.path.join(env_values["HOME"], ".anjir")))

        # (d) SO2a Fix 8 (finding 1): `restore` resolves the served path inside the same expected-error
        # boundary. A malformed bootstrap and an invalid location override each give exactly one
        # `anjir: <error>` line and exit 2 with no traceback, and neither a marker nor a store is
        # written; restore still runs before the marker note and keeps its terminal-first authority rule.
        for label, env_values in boundary_cases.items():
            with self.subTest(restore=label):
                with _cli_env(**env_values):
                    before_markers = _markers()
                    before_tree = sorted(os.listdir(env_values["HOME"]))
                    source = os.path.join(self.root, "restore-source-%s.db" % label.replace(" ", "-"))
                    rc, out, err = _run_cli(["restore", source])
                    self.assertEqual((rc, out), (2, ""), err)
                    self.assertNotIn("Traceback", err)
                    lines = err.splitlines()
                    self.assertEqual(len(lines), 1, lines)
                    self.assertTrue(lines[0].startswith("anjir: "), lines)
                    self.assertIn("schema" if label == "malformed bootstrap" else "ANJIR_HOME", lines[0])
                    self.assertEqual(_markers(), before_markers)
                    self.assertEqual(sorted(os.listdir(env_values["HOME"])), before_tree)
                    self.assertFalse(os.path.exists(os.path.join(env_values["HOME"], ".anjir")))
        # with a resolvable bootstrap the authority rule still precedes every database access: no user
        # terminal means the AD8 line, exit 2, and nothing written
        with _cli_env(HOME=clean_home):
            before_markers = _markers()
            before_tree = sorted(os.listdir(clean_home))
            rc, out, err = _run_cli(["restore", os.path.join(self.root, "restore-source-authority.db")])
            self.assertEqual((rc, out), (2, ""))
            self.assertEqual(err, "restore needs the user's terminal (AD8)\n")
            self.assertEqual(_markers(), before_markers)
            self.assertEqual(sorted(os.listdir(clean_home)), before_tree)
            self.assertFalse(os.path.exists(os.path.join(clean_home, ".anjir")))

    def test_q02_bootstrap_path_labels(self):
        """F-S7 (spec §3.1): every bootstrap path diagnostic names bootstrap.toml and the dotted key, exit 2;
        environment-variable diagnostics keep their own label."""
        paths = _paths()
        env = self._env()
        keys = [("home", "home", ""), ("stores.state", "stores", "state"),
                ("integrations.venv", "integrations", "venv")]
        values = {"empty": '""', "relative": '"rel"', "non-string": "5", "newline": '"/x\\ny"'}
        for dotted, table, key in keys:
            for label, literal in values.items():
                with self.subTest(key=dotted, value=label):
                    if table == "home":
                        text = f"schema = 1\nhome = {literal}\n"
                    else:
                        text = f"schema = 1\n[{table}]\n{key} = {literal}\n"
                    self._write_bootstrap(text)
                    with self.assertRaises(AnjirError) as cm:
                        paths.home(env=env)
                    self.assertEqual(cm.exception.code, 2)
                    self.assertIn(f"bootstrap.toml: {dotted} ", str(cm.exception))
        os.unlink(self.bootstrap_path)
        with self.assertRaises(AnjirError) as cm_env:
            paths.home(env=self._env(ANJIR_HOME="rel"))
        self.assertEqual(str(cm_env.exception), "ANJIR_HOME must be an absolute path")

    def test_q03_pi_root(self):
        paths = _paths()
        # (a) ANJIR_HOME and the bootstrap home point elsewhere; pi_home follows neither
        root_a = os.path.join(self.root, "anjir-home-a")
        root_b = os.path.join(self.root, "bootstrap-home-b")
        self._write_bootstrap(f'schema = 1\nhome = "{root_b}"\n')
        env = self._env(ANJIR_HOME=root_a)
        self.assertEqual(paths.home(env=env), root_a)
        self.assertEqual(paths.pi_home(env=env), os.path.join(self.home, ".anjir"))
        # (b) PI1's explicit override is used verbatim, including a relative value
        self.assertEqual(paths.pi_home(env=self._env(ANJIR_PI_HOME=os.path.join(self.root, "pi-root"))),
                         os.path.join(self.root, "pi-root"))
        self.assertEqual(paths.pi_home(env=self._env(ANJIR_PI_HOME="relative/pi")), "relative/pi")
        # (c) empty ANJIR_PI_HOME means unset, exactly as PI1 implements
        self.assertEqual(paths.pi_home(env=self._env(ANJIR_PI_HOME="")), os.path.join(self.home, ".anjir"))
        # (d) a malformed bootstrap is ignored: pi_home never reads it
        with open(self.bootstrap_path, "w") as handle:
            handle.write("this is not = toml\n")
        self.assertEqual(paths.pi_home(env=env), os.path.join(self.home, ".anjir"))
        with mock.patch.object(paths, "_read_bootstrap",
                               side_effect=AssertionError("pi_home read the bootstrap")):
            self.assertEqual(paths.pi_home(env=self._env()), os.path.join(self.home, ".anjir"))
        # (e) the unchanged PI1 adapter default: HOME/.anjir/pi/<native_id>
        nid = "01a13de1-0b13-7326-8174-d64fcd10179d"
        saved = os.environ.pop("ANJIR_PI_HOME", None)
        try:
            with mock.patch.dict(os.environ, {"HOME": self.home}):
                self.assertEqual(adapters._pi_dir(nid), os.path.join(self.home, ".anjir", "pi", nid))
        finally:
            if saved is not None:
                os.environ["ANJIR_PI_HOME"] = saved
        # (f) Task 2 AC3: the adapter delegates to paths.pi_home and derives facts/log from the native ID alone
        pi_root = os.path.join(self.root, "pi-root")
        os.environ["ANJIR_PI_HOME"] = pi_root
        self.addCleanup(os.environ.pop, "ANJIR_PI_HOME", None)
        native = "01a13de1-0b13-7326-8174-d64fcd10179d"
        self.assertEqual(adapters._pi_dir(native), os.path.join(pi_root, "pi", native))
        self.assertEqual(adapters._pi_dir(native), os.path.join(paths.pi_home(), "pi", native))
        # a fact file under the derived directory is what the adapter reads, keyed only by the native ID
        derived = os.path.join(pi_root, "pi", native)
        os.makedirs(derived)
        with open(os.path.join(derived, "facts.json"), "w") as handle:
            handle.write('{"pid": 1, "idle": true}')
        session = {"native_id": native, "harness": "pi"}
        self.assertEqual(adapters.Pi._facts(session), {"pid": 1, "idle": True})
        self.assertEqual(adapters.Pi.log_path(session), os.path.join(derived, "events.jsonl"))
        # _pi_dir itself carries no independent literal fallback: it reads paths.pi_home
        with mock.patch.object(paths, "pi_home", return_value=os.path.join(self.root, "other")) as pi_home:
            self.assertEqual(adapters._pi_dir(native), os.path.join(self.root, "other", "pi", native))
        pi_home.assert_called_once_with()
        # (g) the extension source keeps its same root expression
        with open(EXTENSION) as handle:
            source = handle.read()
        self.assertIn('const root = (): string => process.env.ANJIR_PI_HOME || join(homedir(), ".anjir");',
                      source)

    def test_q04_install_wrapper(self):
        """AC4: the stdlib bridge contract and the render-only installer/wrapper under a temporary HOME."""
        # (a) the bridge prints exactly one path plus a newline, exit 0, for each of its three queries
        env = self._env()
        for arg, want in (("home", os.path.join(self.home, ".anjir")),
                          ("state", os.path.join(self.home, ".anjir", "state.db")),
                          ("venv", os.path.join(self.home, ".anjir", "venv"))):
            with self.subTest(query=arg):
                r = subprocess.run([sys.executable, PATHS_PY, arg], env=env,
                                   capture_output=True, text=True, timeout=10)
                self.assertEqual((r.returncode, r.stdout, r.stderr), (0, want + "\n", ""), r.stderr)
        # the bridge works by file path with stdlib only, from an unrelated cwd and with no package import
        with tempfile.TemporaryDirectory() as cwd:
            r = subprocess.run([sys.executable, PATHS_PY, "home"], env=env, cwd=cwd,
                               capture_output=True, text=True, timeout=10)
            self.assertEqual((r.returncode, r.stdout), (0, os.path.join(self.home, ".anjir") + "\n"))
        # (b) invalid argv: usage on stderr, exit 2, empty stdout
        for argv in ([], ["bogus"], ["home", "extra"], ["state", "venv"]):
            with self.subTest(argv=argv):
                r = subprocess.run([sys.executable, PATHS_PY, *argv], env=env,
                                   capture_output=True, text=True, timeout=10)
                self.assertEqual(r.returncode, 2)
                self.assertEqual(r.stdout, "")
                self.assertEqual(len(r.stderr.strip().splitlines()), 1)
                self.assertIn("usage:", r.stderr)
        # (c) an invalid bootstrap: one stderr diagnostic, exit 2, empty stdout
        self._write_bootstrap("this is not = toml\n")
        r = subprocess.run([sys.executable, PATHS_PY, "home"], env=env, capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 2)
        self.assertEqual(r.stdout, "")
        self.assertEqual(len(r.stderr.strip().splitlines()), 1)
        self.assertIn("bootstrap.toml", r.stderr)
        os.unlink(self.bootstrap_path)
        # (d) an invalid env override names the variable, exit 2
        r = subprocess.run([sys.executable, PATHS_PY, "state"], env=self._env(ANJIR_DB="rel"),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 2)
        self.assertIn("ANJIR_DB", r.stderr)

        # (e) the installer renders the wrapper with the resolved home/bin and the bootstrap Python, no
        #     fixed managed-venv token, and spaces in the checkout/home survive.
        spaced_home = os.path.join(self.root, "home with spaces")
        os.makedirs(spaced_home)
        pybin = os.path.join(self.root, "pybin")
        os.makedirs(pybin)
        os.symlink(sys.executable, os.path.join(pybin, "python3"))
        install_env = {**env, "HOME": spaced_home, "ANJIR_HOME": os.path.join(spaced_home, "inst dir"),
                       "PATH": pybin + os.pathsep + "/usr/bin:/bin"}
        r = subprocess.run(["sh", INSTALL_SH, "--render-only"], env=install_env,
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 0, r.stderr)
        rendered = os.path.join(spaced_home, "inst dir", "bin", "anjir")
        self.assertTrue(os.access(rendered, os.X_OK))
        with open(rendered) as handle:
            text = handle.read()
        self.assertNotIn("@BOOTSTRAP_PYTHON@", text)
        self.assertNotIn("@REPO@", text)
        self.assertNotIn("@VENV@", text)
        self.assertIn(f"BOOTSTRAP_PY='{pybin}/python3'", text)
        # PX8's artefacts stay at the fixed $HOME/.anjir (install.sh header): only the two PM wrappers, no `anjir`
        self.assertEqual(sorted(os.listdir(os.path.join(spaced_home, ".anjir"))), ["bin"],
                         "installer wrote beyond the bridge home and PX8's fixed bin")
        self.assertEqual(sorted(os.listdir(os.path.join(spaced_home, ".anjir", "bin"))),
                         ["anjir-pm-claude", "anjir-pm-pi"])
        self.assertEqual(sorted(os.listdir(os.path.join(spaced_home, "inst dir", "bin"))), ["anjir"])
        # (f) the tomllib prerequisite is checked before any write: a pre-3.11 python3 on PATH refuses
        old_py = os.path.join(self.root, "old-python3")
        with open(old_py, "w") as handle:
            handle.write("#!/bin/sh\nexit 1\n")
        os.chmod(old_py, 0o755)
        fresh = os.path.join(self.root, "fresh-home")
        os.makedirs(fresh)
        bindir = os.path.join(self.root, "old-bin")
        os.makedirs(bindir)
        os.symlink(old_py, os.path.join(bindir, "python3"))
        r = subprocess.run(["sh", INSTALL_SH, "--render-only"],
                           env={**env, "HOME": fresh, "ANJIR_HOME": os.path.join(fresh, "h"),
                                "PATH": bindir + os.pathsep + "/usr/bin:/bin"},
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 2)
        self.assertIn("tomllib", r.stderr)
        self.assertFalse(os.path.exists(os.path.join(fresh, "h")), "write before the python3 prerequisite")

        # (g) a rendered wrapper whose bootstrap Python resolves a venv: it runs the managed python and
        #     exports the actual resolved ANJIR_VENV.
        venv = os.path.join(self.root, "venv")
        os.makedirs(os.path.join(venv, "bin"))
        py = os.path.join(venv, "bin", "python")
        with open(py, "w") as handle:
            handle.write('#!/bin/sh\necho "$ANJIR_VENV"\n')
        os.chmod(py, 0o755)
        wrapper = self._render_wrapper(venv)
        r = subprocess.run([wrapper, "status"], env=self._wrapper_env(venv),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(r.stdout.strip(), venv)

        # (h) a missing bootstrap Python: no managed exec, no guessed marker, ordinary exit 2; bare gate
        #     and hook commands keep their fail-open/skip dispositions.
        wrapper = self._render_wrapper(venv, bootstrap_python=os.path.join(self.root, "no-such-python"))
        state = os.path.join(self.root, "served", "state.db")
        os.makedirs(os.path.dirname(state))
        r = subprocess.run([wrapper, "status"], env=self._wrapper_env(venv, ANJIR_DB=state),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 2)
        self.assertEqual(len(r.stderr.strip().splitlines()), 1)
        self.assertFalse(os.path.exists(os.path.join(os.path.dirname(state), "venv_was_broken")),
                         "a missing bootstrap interpreter must not derive a marker path")
        self.assertFalse(os.path.exists(os.path.join(os.getcwd(), "venv_was_broken")))
        r = subprocess.run([wrapper, "gate"], env=self._wrapper_env(venv, ANJIR_DB=state),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual((r.returncode, r.stderr.strip()),
                         (0, "anjir gate: venv broken (run uv sync); NOT gating"))
        for cmd in ("session-start", "codex-stop"):
            r = subprocess.run([wrapper, cmd, "claude"], env=self._wrapper_env(venv, ANJIR_DB=state),
                               capture_output=True, text=True, timeout=10)
            self.assertEqual(r.returncode, 0)
            self.assertIn("install.sh", r.stderr)
        # a bare gate with extra args is not fail-open; a bare call with no args is safe
        r = subprocess.run([wrapper, "gate", "--install-hooks"], env=self._wrapper_env(venv, ANJIR_DB=state),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 2)
        r = subprocess.run([wrapper], env=self._wrapper_env(venv, ANJIR_DB=state),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 2)

        # (i) a broken managed venv with a resolvable file state: best-effort marker beside it
        state2 = os.path.join(self.root, "served2", "state.db")
        os.makedirs(os.path.dirname(state2))
        wrapper = self._render_wrapper(os.path.join(self.root, "empty-venv"))
        r = subprocess.run([wrapper, "gate"], env=self._wrapper_env(venv, ANJIR_DB=state2),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 0)
        self.assertTrue(os.path.exists(os.path.join(os.path.dirname(state2), "venv_was_broken")))
        # a read-only destination: the marker write fails silently, the gate still fails open
        ro = os.path.join(self.root, "ro")
        os.makedirs(ro)
        os.chmod(ro, 0o555)
        self.addCleanup(os.chmod, ro, 0o755)
        r = subprocess.run([wrapper, "gate"], env=self._wrapper_env(venv, ANJIR_DB=os.path.join(ro, "state.db")),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 0)
        self.assertFalse(os.path.exists(os.path.join(ro, "venv_was_broken")))

        # (j) ANJIR_DB=:memory: (or an unresolvable state) writes no marker at any guessed path
        memory_cwd = os.path.join(self.root, "memory-cwd")
        os.makedirs(memory_cwd)
        r = subprocess.run([wrapper, "gate"], env=self._wrapper_env(venv, ANJIR_DB=":memory:"), cwd=memory_cwd,
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 0)
        self.assertFalse(os.path.exists(os.path.join(memory_cwd, "venv_was_broken")))
        self.assertFalse(os.path.exists(os.path.join(self.home, "venv_was_broken")))
        self.assertFalse(os.path.exists(os.path.join(self.home, ".anjir", "venv_was_broken")))

        # (k) a bootstrap Python whose bridge query fails (e.g. paths.py unreadable): both VENV and STATE
        #     stay empty, so there is no managed exec and no marker at a guessed path.
        failing = os.path.join(self.root, "failing-python")
        with open(failing, "w") as handle:
            handle.write("#!/bin/sh\nexit 2\n")
        os.chmod(failing, 0o755)
        wrapper = self._render_wrapper(venv, bootstrap_python=failing)
        state3 = os.path.join(self.root, "served3", "state.db")
        os.makedirs(os.path.dirname(state3))
        r = subprocess.run([wrapper, "status"], env=self._wrapper_env(venv, ANJIR_DB=state3),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 2)
        self.assertFalse(os.path.exists(os.path.join(os.path.dirname(state3), "venv_was_broken")))
        r = subprocess.run([wrapper, "gate"], env=self._wrapper_env(venv, ANJIR_DB=state3),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 0)

        # (l) a missing bridge script (no anjirlib/core/paths.py in the rendered repo): the real bootstrap
        #     Python query fails, VENV/STATE stay empty and no marker is guessed.
        fake_repo = os.path.join(self.root, "fake-repo")
        os.makedirs(fake_repo)
        with open(os.path.join(fake_repo, "anjir.py"), "w") as handle:
            handle.write("# stub\n")
        wrapper = self._render_wrapper(venv, repo=fake_repo, bootstrap_python=sys.executable)
        state4 = os.path.join(self.root, "served4", "state.db")
        os.makedirs(os.path.dirname(state4))
        r = subprocess.run([wrapper, "status"], env=self._wrapper_env(venv, ANJIR_DB=state4),
                           capture_output=True, text=True, timeout=10)
        self.assertEqual(r.returncode, 2)
        self.assertFalse(os.path.exists(os.path.join(os.path.dirname(state4), "venv_was_broken")))

        # (m) SO2a Fix 4 (early first pass finding 6): the wrapper accepts a bridge answer only when it is
        #     exactly one line and an absolute path (plus the literal `:memory:` for STATE only). Two lines,
        #     a relative path and garbage text each leave that variable empty: no managed exec of a guessed
        #     Python and no marker file anywhere in the fixture; the broken-venv dispositions are unchanged.
        bad_answers = {
            "two lines": lambda case: (os.path.join(case, "venv-a") + "\n" + os.path.join(case, "venv-b"),
                                       os.path.join(case, "served-a", "state.db") + "\n"
                                       + os.path.join(case, "served-b", "state.db")),
            "relative path": lambda case: ("relvenv", os.path.join("served-rel", "state.db")),
            "garbage text": lambda case: ("venv is fine, honest", "no idea where the state is"),
        }
        for label, answers in bad_answers.items():
            with self.subTest(bridge=label):
                case = os.path.join(self.root, "bad-bridge", label.replace(" ", "-"))
                os.makedirs(case)
                def _markers():
                    return sorted(os.path.join(base, name) for base, _dirs, files in os.walk(self.root)
                                  for name in files if name == "venv_was_broken")
                markers_before = _markers()
                # a relative venv that *would* be executable from the case cwd: a removed VENV check execs it
                os.makedirs(os.path.join(case, "relvenv", "bin"))
                sentinel = os.path.join(case, "exec-sentinel")
                guessed = os.path.join(case, "relvenv", "bin", "python")
                with open(guessed, "w") as handle:
                    handle.write(f"#!/bin/sh\n: > '{sentinel}'\nexit 0\n")
                os.chmod(guessed, 0o755)
                venv_answer, state_answer = answers(case)
                fake = os.path.join(case, "bad-bridge-python")
                with open(fake, "w") as handle:
                    handle.write("#!/bin/sh\n"
                                 'case "$2" in\n'
                                 f"  venv) printf '%s\\n' '{venv_answer}' ;;\n"
                                 f"  state) printf '%s\\n' '{state_answer}' ;;\n"
                                 "esac\n")
                os.chmod(fake, 0o755)
                wrapper = self._render_wrapper(venv, bootstrap_python=fake)
                for argv, want_rc in ((["status"], 2), (["gate"], 0), (["session-start", "claude"], 0)):
                    r = subprocess.run([wrapper, *argv], env=self._wrapper_env(venv), cwd=case,
                                       capture_output=True, text=True, timeout=10)
                    self.assertEqual(r.returncode, want_rc, (label, argv, r.stderr))
                    self.assertEqual(len(r.stderr.strip().splitlines()), 1, (label, argv, r.stderr))
                    if argv != ["gate"]:
                        self.assertIn("install.sh", r.stderr)
                    self.assertFalse(os.path.exists(sentinel), (label, argv, "exec of a guessed Python"))
                r = subprocess.run([wrapper, "gate"], env=self._wrapper_env(venv), cwd=case,
                                   capture_output=True, text=True, timeout=10)
                self.assertEqual(r.stderr.strip(), "anjir gate: venv broken (run uv sync); NOT gating")
                self.assertEqual(_markers(), markers_before,
                                 (label, "marker for an unaccepted bridge answer"))
                self.assertFalse(os.path.exists(sentinel), (label, "exec of a guessed Python"))

    def _render_wrapper(self, venv, bootstrap_python=None, repo=REPO_ROOT):
        """Render `scripts/anjir-wrapper.sh` with @REPO@/@BOOTSTRAP_PYTHON@ and a stub bridge that prints
        `venv` and the state value of the child's ANJIR_DB (or the fixture default)."""
        if bootstrap_python is None:
            bootstrap_python = os.path.join(self.root, "bootstrap-python")
            with open(bootstrap_python, "w") as handle:
                handle.write("#!/bin/sh\n"
                             'case "$2" in\n'
                             f'  venv) echo "{venv}" ;;\n'
                             '  state) echo "${ANJIR_DB:-' + os.path.join(self.root, "state.db") + '}" ;;\n'
                             "esac\n")
            os.chmod(bootstrap_python, 0o755)
        with open(WRAPPER_SH) as handle:
            text = (handle.read().replace("@REPO@", shlex.quote(repo))
                    .replace("@BOOTSTRAP_PYTHON@", shlex.quote(bootstrap_python)))
        path = os.path.join(self.root, "anjir")
        with open(path, "w") as handle:
            handle.write(text)
        os.chmod(path, 0o755)
        return path

    def _wrapper_env(self, venv, **over):
        env = {k: v for k, v in os.environ.items()
               if k not in ("ANJIR_VENV", "ANJIR_HOME", "ANJIR_DB")}
        env.update({"HOME": self.home, "ANJIR_HOME": os.path.join(self.home, ".anjir")})
        env.update(over)
        return env

    def test_q05_consumers(self):
        """AC5: supplied-env/bootstrap roots reach every consumer; project artifacts stay project-relative;
        and the source scan allows the sanctioned Pi fallback only in paths.pi_home."""
        paths = _paths()
        boot_home = os.path.join(self.root, "boot-home")
        claude_root = os.path.join(self.root, "boot-claude")
        codex_root = os.path.join(self.root, "boot-codex")
        venv_root = os.path.join(self.root, "boot-venv")
        self._write_bootstrap(
            "schema = 1\n"
            f'[stores]\nstate = "{os.path.join(self.root, "served")}"\n'
            "[integrations]\n"
            f'venv = "{venv_root}"\n'
            f'claude_home = "{claude_root}"\n'
            f'codex_home = "{codex_root}"\n', home=boot_home)
        env = {"HOME": boot_home}

        # (a) context supplied-env default_home resolves the bootstrap Claude root when env omits it
        with mock.patch.dict(os.environ, {"HOME": boot_home}, clear=False):
            os.environ.pop("CLAUDE_HOME", None)
            self.assertEqual(context.default_home({}), claude_root)
        # supplied env still wins, exactly as before
        self.assertEqual(context.default_home({"CLAUDE_HOME": "/supplied"}), "/supplied")

        # (b) adapters Claude/Codex resolve the bootstrap roots; env overrides win
        with mock.patch.dict(os.environ, {"HOME": boot_home}, clear=False):
            for var in ("CLAUDE_HOME", "CODEX_HOME"):
                os.environ.pop(var, None)
            claude_project = os.path.join(claude_root, "projects", "-x", "sid.jsonl")
            os.makedirs(os.path.dirname(claude_project))
            with open(claude_project, "w") as handle:
                handle.write('{"type":"assistant","message":{"model":"m"}}\n')
            self.assertEqual(adapters.Claude.transcript("sid"), claude_project)
            codex_rollout = os.path.join(codex_root, "sessions", "2026", "rollout-x-t1.jsonl")
            os.makedirs(os.path.dirname(codex_rollout))
            with open(codex_rollout, "w") as handle:
                handle.write('{"type":"turn_context","payload":{"model":"cx"}}\n')
            self.assertEqual(adapters.Codex.rollout("t1"), codex_rollout)
        with mock.patch.dict(os.environ, {"CLAUDE_HOME": "/env-claude"}):
            self.assertEqual(paths.integration("claude_home"), "/env-claude")

        # (c) handoffs.pred_tail uses the same resolved roots for its containment check
        with mock.patch.dict(os.environ, {"HOME": boot_home}, clear=False):
            os.environ.pop("CLAUDE_HOME", None)
            transcript = os.path.join(claude_root, "projects", "p", "s1.jsonl")
            os.makedirs(os.path.dirname(transcript))
            with open(transcript, "w") as handle:
                handle.write(json.dumps({"type": "user", "uuid": "u", "parentUuid": None,
                                         "origin": {"kind": "human"},
                                         "message": {"role": "user", "content": "hi"}}) + "\n")
            self.assertIsNotNone(handoffs.pred_tail({"harness": "claude", "native_id": "s1",
                                                     "transcript": transcript}))

        # (d) refresh._start_relay forwards the resolved bootstrap CLAUDE_HOME (always)
        entry = os.path.join(self.root, "anjir.py")
        with mock.patch.dict(os.environ, {"HOME": boot_home}, clear=False):
            os.environ.pop("CLAUDE_HOME", None)
            runs = []
            import anjirlib.core.refresh as refresh
            relay_env = {"TMUX": "/tmp/tmux-1/default,1,0", "TMUX_PANE": "%1"}
            # PI-N1 R7 (Task 7): the resolver is patched to one fixed absolute path here, never a host tmux
            with mock.patch.object(refresh, "resolve_tmux", return_value="/test/pi-n1/tmux"):
                refresh._start_relay(relay_env, entry, "h-1", "",
                                     lambda argv, **kw: runs.append(argv) or types.SimpleNamespace(returncode=0))
        self.assertEqual(runs[0][0], "/test/pi-n1/tmux")
        self.assertIn(f"CLAUDE_HOME={claude_root}", runs[0], runs[0])

        # (e) project-relative artifacts are untouched: outbox/delivery/project.toml literals remain
        import anjirlib.core.outbox as outbox
        with mock.patch.dict(os.environ, {"HOME": boot_home}, clear=False):
            outbox.outbox_write(self.root, "c1", ["cc"], "hello", thread="t")
        self.assertTrue(os.path.isdir(os.path.join(self.root, ".anjir", "outbox")))

        # (f) the source scan: only paths.pi_home may name an installation fallback literal
        fallbacks = _installation_literal_fallbacks()
        for rel, literal in fallbacks:
            with self.subTest(file=rel, literal=literal):
                self.assertEqual(rel, os.path.join("anjirlib", "core", "paths.py"),
                                 f"unsanctioned installation literal {literal!r} in {rel}")
        # the sanctioned fallback is inside paths.pi_home (and paths.integration/home)
        with open(PATHS_PY, encoding="utf-8") as handle:
            paths_source = handle.read()
        pi_fn = paths_source.split("def pi_home(", 1)[1].split("\n\n\n", 1)[0]
        self.assertIn('_expanduser("~/.anjir", env)', pi_fn)
        # and _pi_dir delegates with no independent literal
        with open(os.path.join(REPO_ROOT, "anjirlib", "core", "adapters.py"), encoding="utf-8") as handle:
            adapter_source = handle.read()
        pi_dir_src = inspect.getsource(adapters._pi_dir)
        self.assertIn("paths.pi_home()", pi_dir_src)
        self.assertNotIn("~/.anjir", pi_dir_src)

    # ------------------------------------------------------------------ q06
    def _host_env(self, home):
        """A context manager for one second-host root: HOME is the host's own, and the installation
        overrides that would leak the first host (ANJIR_HOME/ANJIR_DB/ANJIR_PI_HOME) are absent."""
        class _Host:
            def __enter__(inner):
                inner.saved = {name: os.environ.pop(name, None)
                               for name in ("ANJIR_HOME", "ANJIR_DB", "ANJIR_PI_HOME")}
                inner.home_patch = mock.patch.dict(os.environ, {"HOME": home})
                inner.home_patch.start()
                return inner

            def __exit__(inner, *exc):
                inner.home_patch.stop()
                for name, value in inner.saved.items():
                    if value is not None:
                        os.environ[name] = value
                return False

        return _Host()

    def _bootstrap(self, home, served):
        path = os.path.join(home, ".config", "anjir", "bootstrap.toml")
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as handle:
            handle.write('schema = 1\nhome = "%s"\n[stores]\nstate = "%s"\n'
                         % (os.path.join(home, "install"), served))
        return path

    def test_q06_second_host(self):
        """AC6: two temporary HOME roots with different bootstrap/state paths. Exporting the user layer
        from the first host and importing it into the second (same shipped defaults, same explicit project
        selection) gives the same effective hash and seats/actors, and the exported bytes carry no
        first-host path. Each state file reads its own sibling store even under a misleading ANJIR_DB."""
        paths = _paths()
        root = os.path.realpath(self.root)
        hosts = {}
        for label in ("first", "second"):
            base = os.path.join(root, label)
            home = os.path.join(base, "home")
            served = os.path.join(base, "served")
            os.makedirs(home)
            os.makedirs(served)
            hosts[label] = {"home": home, "served": served,
                            "state": os.path.join(served, "state.db"),
                            "bootstrap": self._bootstrap(home, served),
                            "config": os.path.join(served, "config.db")}
        first, second = hosts["first"], hosts["second"]
        # the two hosts really are different installations (bootstrap home, state dir and file)
        self.assertNotEqual(first["bootstrap"], second["bootstrap"])
        self.assertNotEqual(first["served"], second["served"])
        with self._host_env(first["home"]):
            self.assertEqual(paths.state_file(), first["state"])
        with self._host_env(second["home"]):
            self.assertEqual(paths.state_file(), second["state"])

        # a project file outside any git work tree, so the project id is the file's id (no root-commit sha)
        # and §3.4's git-index rule never applies to the fixture
        if _inside_work_tree(root):
            project_root = _non_git_root(root)
            self.addCleanup(shutil.rmtree, project_root, ignore_errors=True)
        else:
            project_root = root
        project_dir = os.path.join(project_root, "project")
        os.makedirs(os.path.join(project_dir, ".anjir"))
        with open(os.path.join(project_dir, ".anjir", "project.toml"), "w") as handle:
            handle.write('schema = 1\nid = "q06proj"\nseats = ["q06seat"]\nactors = ["q06actor"]\n')

        def _record(kind, entity_id, body):
            return {"kind": kind, "id": entity_id, "body": body, "base": None, "legacy_seat": None}

        user_layer = [
            _record("seat", "q06seat", {"position": "Second Host Seat", "nickname": "Q6",
                                         "character": None, "duties": None, "profile": None,
                                         "expertise": [], "actors": ["q06actor"]}),
            _record("actor", "q06actor", {"name": "Q6 Actor", "model": "prov/model-9",
                                           "persona": "persona\n"}),
            _record("setting", "team.name", {"value": "Second Host Team"}),
        ]

        # (a) first host: a real writable startup creates its own sibling store, then the user layer is
        #     seeded through the guarded engine (test-only terminal authority; the guards are product
        #     behavior asserted by q21/q22, not by this fixture).
        with self._host_env(first["home"]):
            conn1 = core_db.connect(first["state"])
        self.addCleanup(conn1.close)
        self.assertEqual(paths.config_file(conn1), first["config"])
        self.assertTrue(os.path.exists(first["config"]))
        self.assertEqual(sessions.resolve_project(conn1, project_dir), "q06proj")
        with mock.patch.object(protocol, "by_user_allowed", return_value=True):
            config_store.apply(conn1, user_layer, event="config_import", detail={"path": "q06-seed"})
        first_effective = config.effective(conn1, "q06proj")
        self.assertEqual(list(first_effective["seats"]), ["q06seat"])
        self.assertEqual(first_effective["team"], "Second Host Team")
        self.assertEqual(first_effective["selection"]["id"], "q06proj")

        # export is the user layer only (portable fields), written by the shipped codec
        export_dir = os.path.join(root, "export")
        portable = [{key: record[key] for key in ("kind", "id", "body", "base", "legacy_seat")}
                    for record in config_store.read(conn1)["entities"]]
        config_codec.write_dir(export_dir, portable)
        self.assertEqual(config_codec.load_dir(export_dir), portable)

        # (b) second host: a different HOME/bootstrap/state path, the same shipped defaults, the same
        #     explicit project selection; import the portable directory and compare effective values.
        with self._host_env(second["home"]):
            conn2 = core_db.connect(second["state"])
        self.addCleanup(conn2.close)
        self.assertEqual(paths.config_file(conn2), second["config"])
        self.assertEqual(sessions.resolve_project(conn2, project_dir), "q06proj")
        with mock.patch.object(protocol, "by_user_allowed", return_value=True):
            config.import_dir(conn2, export_dir)
        second_effective = config.effective(conn2, "q06proj")
        self.assertEqual((second_effective["seats"], second_effective["actors"]),
                         (first_effective["seats"], first_effective["actors"]))
        self.assertEqual(second_effective["hash"], first_effective["hash"])
        self.assertEqual(second_effective["team"], first_effective["team"])
        self.assertEqual(second_effective["sources"]["seat"],
                         {"q06seat": {"layer": "user", "base": None}})

        # no first-host path leaks into the exported bytes, and the export holds no host metadata
        first_paths = {first["home"], first["served"], first["state"], first["bootstrap"], project_dir}
        for base, _dirs, files in os.walk(export_dir):
            for name in files:
                full = os.path.join(base, name)
                with open(full, "rb") as handle:
                    text = handle.read().decode("utf-8")
                for leaked in first_paths:
                    with self.subTest(file=os.path.relpath(full, export_dir), leaked=leaked):
                        self.assertNotIn(leaked, text)
                for forbidden in ("updated_at", "updated_by", "config_events", "bootstrap"):
                    with self.subTest(file=os.path.relpath(full, export_dir), forbidden=forbidden):
                        self.assertNotIn(forbidden, text)

        # (c) a misleading ANJIR_DB: each connection still reads its own sibling store, so a user row
        #     written on the first host is invisible to the second host's effective read.
        self.assertNotEqual(paths.config_file(conn1), paths.config_file(conn2))
        with mock.patch.dict(os.environ, {"ANJIR_DB": first["state"]}):
            self.assertEqual(paths.config_file(conn1), first["config"])
            self.assertEqual(paths.config_file(conn2), second["config"])
            with mock.patch.object(protocol, "by_user_allowed", return_value=True):
                config_store.apply(conn1, [_record("seat", "q06only", {
                    "position": "First Host Only", "nickname": None, "character": None, "duties": None,
                    "profile": None, "expertise": [], "actors": []})],
                    event="config_import", detail={"path": "q06-only"})
            self.assertIn("q06only", config.effective(conn1, None)["seats"])
            self.assertNotIn("q06only", config.effective(conn2, None)["seats"])
            # the second host's own installation view still carries its imported seat and its own team
            self.assertIn("q06seat", config.effective(conn2, None)["seats"])
            self.assertEqual(config.effective(conn2, None)["team"], "Second Host Team")


if __name__ == "__main__":
    unittest.main()
