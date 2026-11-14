"""FU: the uv wrapper (spec AD9)."""
from support import *
import anjirlib.core.db as core_db

WRAPPER = os.path.join(os.path.dirname(os.path.abspath(anjir.__file__)), "scripts", "anjir-wrapper.sh")
REPO = os.path.dirname(os.path.abspath(anjir.__file__))


class TestWrapper(Base):
    def render(self, repo=REPO, venv=None, bootstrap_python=None):
        """SO2a §3.1: render the wrapper with a bootstrap Python path (the only token besides @REPO@).
        `venv` names the managed venv the bootstrap bridge resolves; `bootstrap_python` overrides the
        interpreter the wrapper queries (defaults to a stub that prints the venv and state paths)."""
        venv = venv or os.path.join(self.tmp.name, "venv")
        if bootstrap_python is None:
            bootstrap_python = self.bootstrap_python(venv)
        with open(WRAPPER) as f:
            text = (f.read().replace("@REPO@", shlex.quote(repo))
                    .replace("@BOOTSTRAP_PYTHON@", shlex.quote(bootstrap_python)))
        path = os.path.join(self.tmp.name, "anjir")
        with open(path, "w") as f:
            f.write(text)
        os.chmod(path, 0o755)
        return path, venv

    def bootstrap_python(self, venv, state=None):
        """A fake bootstrap Python: `paths.py venv` prints the managed venv and `paths.py state` prints
        `$ANJIR_DB` when set (else the fixture default), mirroring the real bridge's env precedence."""
        state = state or self.db
        path = os.path.join(self.tmp.name, "bootstrap-python")
        with open(path, "w") as f:
            f.write("#!/bin/sh\n"
                    'case "$2" in\n'
                    f'  venv) echo "{venv}" ;;\n'
                    f'  state) echo "${{ANJIR_DB:-{state}}}" ;;\n'
                    "esac\n")
        os.chmod(path, 0o755)
        return path

    def good_venv(self, venv):
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(sys.executable, os.path.join(venv, "bin", "python"))

    def run_w(self, path, *args):
        env = {**os.environ, "ANJIR_DB": self.db, "HOME": self.tmp.name}
        env.pop("ANJIR_VENV", None)
        return subprocess.run([path, *args], env=env, capture_output=True, text=True, timeout=30)

    def marker(self):
        return os.path.join(os.path.dirname(self.db), "venv_was_broken")

    def test_runs_anjir_with_the_venv_python(self):
        path, venv = self.render()
        self.good_venv(venv)
        r = self.run_w(path, "--help")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("usage: anjir", r.stdout)
        self.assertFalse(os.path.exists(self.marker()))

    def test_broken_venv_hook_commands_pass(self):
        path, _ = self.render()  # no venv at all
        r = self.run_w(path, "gate")
        self.assertEqual((r.returncode, r.stderr.strip()), (0, "anjir gate: venv broken (run uv sync); NOT gating"))
        for cmd in ("session-start", "codex-stop"):
            r = self.run_w(path, cmd, "claude")
            self.assertEqual(r.returncode, 0)
            self.assertIn("install.sh", r.stderr)  # FU review 2: fix hint is the installer
        self.assertTrue(os.path.exists(self.marker()))

    def test_broken_venv_other_commands_exit_2(self):
        path, venv = self.render()
        r = self.run_w(path, "status")
        self.assertEqual(r.returncode, 2)
        self.assertEqual(len(r.stderr.strip().splitlines()), 1)
        self.assertIn("install.sh", r.stderr)  # FU review 2
        self.assertIn(venv, r.stderr)

    def test_gate_with_extra_args_does_not_fail_open(self):  # FU review 5
        path, _ = self.render()
        r = self.run_w(path, "gate", "--install-hooks")
        self.assertEqual(r.returncode, 2)
        self.assertIn("install.sh", r.stderr)

    def test_dangling_python_symlink_is_broken(self):  # review focus 1
        path, venv = self.render()
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(os.path.join(self.tmp.name, "gone-python"), os.path.join(venv, "bin", "python"))
        self.assertEqual(self.run_w(path, "status").returncode, 2)

    def test_missing_repo_is_broken(self):  # review focus 2
        path, venv = self.render(repo=os.path.join(self.tmp.name, "moved"))
        self.good_venv(venv)
        r = self.run_w(path, "status")
        self.assertEqual(r.returncode, 2)
        self.assertIn("moved", r.stderr)

    def test_marker_parent_is_created(self):  # Luna Maya rev 2: fresh machine, no ~/.anjir yet
        path, _ = self.render()
        db = os.path.join(self.tmp.name, "fresh", "sub", "state.db")
        env = {**os.environ, "ANJIR_DB": db, "HOME": self.tmp.name}
        env.pop("ANJIR_VENV", None)
        r = subprocess.run([path, "gate"], env=env, capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0)
        self.assertTrue(os.path.exists(os.path.join(os.path.dirname(db), "venv_was_broken")))

    def test_unwritable_marker_dir_still_passes(self):  # review focus 4
        path, _ = self.render()
        ro = os.path.join(self.tmp.name, "ro")
        os.makedirs(ro)
        os.chmod(ro, 0o555)  # empty, so Base's tmp cleanup removes it without a chmod back (dry run rev 4)
        env = {**os.environ, "ANJIR_DB": os.path.join(ro, "state.db"), "HOME": self.tmp.name}
        env.pop("ANJIR_VENV", None)  # FU review 8: must hit the wrapper's own broken-venv branch
        r = subprocess.run([path, "gate"], env=env, capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0)
        self.assertEqual(r.stderr.strip(), "anjir gate: venv broken (run uv sync); NOT gating")  # spec wording, exact

    def test_exports_anjir_venv_for_the_python_it_runs(self):  # FU review 3
        path, venv = self.render()
        os.makedirs(os.path.join(venv, "bin"))
        py = os.path.join(venv, "bin", "python")
        with open(py, "w") as f:
            f.write('#!/bin/sh\necho "$ANJIR_VENV"\n')
        os.chmod(py, 0o755)
        r = self.run_w(path, "status")  # run_w already pops ANJIR_VENV from the environment
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(r.stdout.strip(), venv)


class TestVenvHealth(Base):
    def setUp(self):
        super().setUp()
        self._env = mock.patch.dict(os.environ, {"ANJIR_DB": self.db,
                                                 "ANJIR_VENV": os.path.join(self.tmp.name, "venv")})
        self._env.start()
        self.addCleanup(self._env.stop)

    def test_marker_becomes_event_once(self):
        open(anjir.venv_marker(), "w").close()
        anjir.note_venv_was_broken()
        rows = self.conn.execute("SELECT kind FROM events WHERE kind='venv_was_broken'").fetchall()
        self.assertEqual(len(rows), 1)
        self.assertFalse(os.path.exists(anjir.venv_marker()))
        anjir.note_venv_was_broken()  # no marker: no second event
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='venv_was_broken'").fetchone()[0], 1)

    def test_marker_kept_when_db_unwritable(self):  # review focus 4
        open(anjir.venv_marker(), "w").close()
        with mock.patch.object(core_db, "connect", side_effect=sqlite3.OperationalError("readonly")):
            anjir.note_venv_was_broken()  # must not raise
        self.assertTrue(os.path.exists(anjir.venv_marker()))

    def test_no_marker_records_nothing(self):  # FU review 4: atomic claim, nothing to claim
        self.assertFalse(os.path.exists(anjir.venv_marker()))
        anjir.note_venv_was_broken()
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='venv_was_broken'").fetchone()[0], 0)
        # SO2a §3.1: a memory (or otherwise unresolvable) state has no marker path and no cwd guess.
        with mock.patch.dict(os.environ, {"ANJIR_DB": ":memory:"}):
            self.assertIsNone(anjir.venv_marker())
            anjir.note_venv_was_broken()  # no-op on None: never guesses a directory
            self.assertFalse(os.path.exists("venv_was_broken"))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='venv_was_broken'").fetchone()[0], 0)

    def doctor_venv_line(self):
        lines, _ = anjir.doctor(self.conn, self.tmp.name, adapters={}, which=lambda _: None)
        return next(l for l in lines if l.split()[1].rstrip(":") == "venv")  # "venv: reason" (dry run rev 4)

    def test_doctor_fail_when_venv_missing(self):
        self.assertTrue(self.doctor_venv_line().startswith("fail  venv"))

    def test_doctor_warn_when_not_running_from_venv(self):  # review focus 5
        venv = os.environ["ANJIR_VENV"]
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(sys.executable, os.path.join(venv, "bin", "python"))
        self.assertTrue(self.doctor_venv_line().startswith("warn  venv"))

    def test_doctor_ok_when_running_from_venv(self):
        with mock.patch.object(anjir.sys, "prefix", os.environ["ANJIR_VENV"]):
            os.makedirs(os.path.join(os.environ["ANJIR_VENV"], "bin"))
            os.symlink(sys.executable, os.path.join(os.environ["ANJIR_VENV"], "bin", "python"))
            self.assertTrue(self.doctor_venv_line().startswith("ok    venv"))

    def test_standup_shows_the_gap(self):
        anjir.event(self.conn, "venv_was_broken", marker_mtime=time.time())
        text = anjir.standup_text(self.conn, since="1h", all_projects=True, adapters={})
        self.assertIn("venv was broken", text)
        self.assertIn("hooks and gate skipped", text)  # FU review 11


class TestHooksWithWrapper(Base):
    def repo(self):
        repo = os.path.join(self.tmp.name, "r")
        subprocess.run(["git", "init", "-q", repo], check=True)
        return repo

    def wrapper(self, body):
        path = os.path.join(self.tmp.name, "anjir")
        with open(path, "w") as f:
            f.write("#!/bin/sh\n" + body)
        os.chmod(path, 0o755)
        return path

    def test_non_py_entry_is_executed_directly(self):
        repo = self.repo()
        anjir.install_hooks(repo, anjir_bin=self.wrapper("exit 10\n"))
        with open(os.path.join(repo, ".git", "hooks", "pre-commit")) as f:
            text = f.read()
        self.assertIn('"$A" gate', text)
        self.assertNotIn('"$PY" "$A"', text)
        env = {**os.environ, "CLAUDE_CODE_SESSION_ID": "sid", "PATH": "/usr/bin:/bin"}
        r = subprocess.run([os.path.join(repo, ".git", "hooks", "pre-commit")], env=env,
                           capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 1)  # exit 10 from anjir gate is a refusal

    def test_old_marked_hook_is_updated(self):  # review focus 3
        repo = self.repo()
        anjir.install_hooks(repo, anjir_bin=os.path.abspath(anjir.__file__), python=sys.executable)
        out = anjir.install_hooks(repo, anjir_bin=self.wrapper("exit 0\n"))
        self.assertEqual(out[0], "pre-commit: updated")
        self.assertFalse(os.path.exists(os.path.join(repo, ".git", "hooks", "pre-commit.local")))
        self.assertEqual(anjir.install_hooks(repo, anjir_bin=self.wrapper("exit 0\n"))[0],
                         "pre-commit: already installed")

    def test_missing_entry_is_not_found_not_gating(self):  # FU review 9
        repo = self.repo()
        missing = os.path.join(self.tmp.name, "no-such-wrapper")
        anjir.install_hooks(repo, anjir_bin=missing)
        env = {**os.environ, "CLAUDE_CODE_SESSION_ID": "sid", "PATH": "/usr/bin:/bin"}
        r = subprocess.run([os.path.join(repo, ".git", "hooks", "pre-commit")], env=env,
                           capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0)
        self.assertIn("not found; not gating", r.stderr)

    def test_wrapper_exit_2_is_failed_not_gating(self):  # FU review 9
        repo = self.repo()
        anjir.install_hooks(repo, anjir_bin=self.wrapper("exit 2\n"))
        env = {**os.environ, "CLAUDE_CODE_SESSION_ID": "sid", "PATH": "/usr/bin:/bin"}
        r = subprocess.run([os.path.join(repo, ".git", "hooks", "pre-commit")], env=env,
                           capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0)
        self.assertIn("failed (exit 2); not gating", r.stderr)


class TestInstallScript(Base):
    def test_render_only(self):
        script = os.path.join(REPO, "scripts", "install.sh")
        home = os.path.join(self.tmp.name, "home")
        env = {**os.environ, "HOME": home}
        env.pop("ANJIR_VENV", None)
        env.pop("ANJIR_HOME", None)  # the installer writes to paths.home(); keep the fixture HOME authoritative
        r = subprocess.run(["sh", script, "--render-only"], env=env, capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0, r.stderr)
        with open(os.path.join(home, ".anjir", "bin", "anjir")) as f:
            text = f.read()
        self.assertIn(f"REPO='{REPO}'", text)
        self.assertNotIn("@REPO@", text)
        self.assertNotIn("@BOOTSTRAP_PYTHON@", text)
        self.assertTrue(os.access(os.path.join(home, ".anjir", "bin", "anjir"), os.X_OK))
        # SO2a §3.1: the wrapper carries the resolved bootstrap Python, not a fixed managed-venv token.
        self.assertNotIn("@VENV@", text)
        self.assertIn("BOOTSTRAP_PY", text)

    def test_refuses_path_sed_cannot_carry(self):  # Luna Maya rev 1, blocking 1
        script = os.path.join(REPO, "scripts", "install.sh")
        home = os.path.join(self.tmp.name, "home")
        for bad in ("a|b", "a&b", "a\\b", "a'b"):
            env = {**os.environ, "HOME": home, "ANJIR_VENV": os.path.join(self.tmp.name, bad, "venv")}
            env.pop("ANJIR_HOME", None)
            r = subprocess.run(["sh", script, "--render-only"], env=env, capture_output=True, text=True, timeout=30)
            self.assertEqual(r.returncode, 2, bad)
            self.assertIn("unsupported character", r.stderr)
            self.assertFalse(os.path.exists(os.path.join(home, ".anjir")), bad)  # nothing written

    def test_archive_carries_shipped_defaults(self):  # SO2a Fix 3 (early first pass finding 4)
        """The archive-based delivery carries the immutable shipped defaults. `git archive` is the tracked
        tree the delivery surfaces (`scripts/install.sh`, the release records) ship; `--worktree-attributes`
        makes a working-tree `.gitattributes` `export-ignore` count, so a dropped default file fails here."""
        import tarfile
        env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull,
               "GIT_CONFIG_NOSYSTEM": "1"}
        archive = subprocess.run(["git", "-C", REPO, "archive", "--worktree-attributes", "--format=tar", "HEAD"],
                                 env=env, stdin=subprocess.DEVNULL, capture_output=True, timeout=10)
        self.assertEqual(archive.returncode, 0, archive.stderr)
        with tarfile.open(fileobj=io.BytesIO(archive.stdout), mode="r:") as tar:
            members = tar.getnames()
        for name in ("anjirlib/defaults/manifest.toml", "anjirlib/defaults/seats.toml",
                     "anjirlib/defaults/settings.toml"):
            self.assertIn(name, members)


class TestVersion(unittest.TestCase):
    def test_version_flag_matches_pyproject_from_any_cwd(self):  # review focus 1
        import tomllib
        with open(os.path.join(REPO, "pyproject.toml"), "rb") as f:
            want = tomllib.load(f)["project"]["version"]
        with tempfile.TemporaryDirectory() as cwd:
            r = subprocess.run([sys.executable, os.path.join(REPO, "anjir.py"), "--version"], cwd=cwd,
                               capture_output=True, text=True, timeout=30)
        self.assertEqual((r.returncode, r.stdout.strip()), (0, f"anjir {want}"))

    def test_changelog_top_entry_is_the_version(self):  # review focus 2
        import tomllib
        with open(os.path.join(REPO, "pyproject.toml"), "rb") as f:
            want = tomllib.load(f)["project"]["version"]
        with open(os.path.join(REPO, "CHANGELOG.md")) as f:
            # An `## [Unreleased]` section above the latest release is allowed (fixes wait for the release commit).
            top = next(l for l in f if l.startswith("## [") and not l.startswith("## [Unreleased]"))
        self.assertTrue(top.startswith(f"## [{want}]"), top)

    def test_uv_lock_records_the_version(self):  # Fabian rev 1, 1
        import tomllib
        with open(os.path.join(REPO, "pyproject.toml"), "rb") as f:
            want = tomllib.load(f)["project"]["version"]
        with open(os.path.join(REPO, "uv.lock"), "rb") as f:
            pkg = next(p for p in tomllib.load(f)["package"] if p["name"] == "anjir")
        self.assertEqual(pkg["version"], want)
