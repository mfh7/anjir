"""MP2 Task 9 (R5, R12; AC15, AC7): private wrapper publication.

The installer renders the main and both PM wrappers into their own private staging file in the wrapper's
destination directory, finishes the render, closes the write descriptor, sets mode 0755 and renames the
staging file over the final name. This module exercises the historical shared-open-before-rename race with
two renderers and two checkouts, the destination-filesystem rename and closed write descriptor, and the
own-only cleanup on render failure and interruption. It also proves that interleaved B/C wrappers carry
their own rendered ``REPO`` tuple instead of a global selector, including a relocated home.

Nothing here installs, compiles, reaches the network or starts a service: the installer runs as ``sh`` with
a fake ``HOME``, a fake venv and a closed, curated PATH. A recording ``sed`` double blocks only the chosen
renderer and invocation, so the interleaving is deterministic rather than timing-dependent.
"""
import signal
import stat

from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
INSTALL = os.path.join(REPO, "scripts", "install.sh")
TEMPLATES = ("anjir-wrapper.sh", "anjir-pm-wrapper.sh")
WRAPPERS = ("anjir", "anjir-pm-claude", "anjir-pm-pi")
PM_WRAPPERS = WRAPPERS[1:]
GATED = b"#!/bin/sh\n# fu gated renderer\nexit 0\n"
TOOL_NAMES = ("sh", "sed", "mkdir", "mv", "rm", "chmod", "cat", "dirname", "basename",
              "uname", "id", "cmp", "true", "false", "mktemp", "ln")
FORBIDDEN = ("cc", "uv", "sandbox-exec", "log", "bwrap", "strace", "curl", "wget", "sudo",
             "launchctl", "systemctl", "killall", "pkill", "git", "pip", "npm", "apt-get")


class FuFixture(Base):
    """A closed fake installation: one HOME, a curated PATH and a gating `sed` double."""

    def race(self, name, tag):
        """Two checkouts render interleaved: A blocks after opening its stage, B publishes, A finishes."""
        home = self.new_home(tag)
        co_a, co_b = self.checkout("a-" + tag), self.checkout("b-" + tag)
        relocated_a = os.path.join(home, "relocated-a") if name in PM_WRAPPERS else None
        relocated_b = os.path.join(home, "relocated-b") if name in PM_WRAPPERS else None
        self.seed(home)
        target = self.dest(home, name, relocated_a)
        old = self.read_bytes(target)
        expected_b = self.reference(co_b, name, relocated_b)
        expected_a = GATED if name in WRAPPERS else b""
        for path in (self.counter, self.ready, self.release):
            if os.path.exists(path):
                os.remove(path)
        gate_at = WRAPPERS.index(name) + 1
        extra = {"FU_SED_MODE": "block", "FU_SED_AT": str(gate_at), "FU_SED_COUNTER": self.counter,
                 "FU_SED_READY": self.ready, "FU_SED_RELEASE": self.release}
        writer_a = self.start(co_a, home, "--render-only", relocated=relocated_a, extra=extra)
        try:
            self.wait_for(self.ready)
            self.assertEqual(self.read_bytes(target), old, "a seeded wrapper stays complete while A renders")
            stages = self.stages(target)
            self.assertEqual(len(stages), 1, f"A has exactly one private stage beside {target}: {stages}")
            stage = os.path.join(os.path.dirname(target), stages[0])
            self.assertEqual(os.stat(stage).st_dev, os.stat(target).st_dev,
                             "the stage is on the destination filesystem")
            self.assertNotEqual(os.stat(stage).st_ino, os.stat(target).st_ino,
                                "A never writes the published wrapper's inode")
            code, out, err = self.install(co_b, home, "--render-only", relocated=relocated_b)
            self.assertEqual(code, 0, err)
            self.assertEqual(self.read_bytes(target), expected_b,
                             "B publishes complete wrapper bytes, never a partial render")
            self.assertEqual(stat.S_IMODE(os.stat(target).st_mode) & 0o777, 0o755)
            self.assertEqual(self.read_bytes(target), expected_b,
                             "the published wrapper does not change while A is still writing")
            with open(self.release, "w", encoding="utf-8") as handle:
                handle.write("go\n")
            out, err = writer_a.communicate(timeout=120)
        finally:
            if writer_a.poll() is None:
                os.killpg(writer_a.pid, signal.SIGKILL)
                writer_a.communicate(timeout=60)
        self.assertEqual(writer_a.returncode, 0, err)
        final = self.read_bytes(target)
        self.assertEqual(final, expected_a, "A's own complete render is published by its own rename")
        self.assertEqual(stat.S_IMODE(os.stat(target).st_mode) & 0o777, 0o755)
        self.assertEqual(self.stages(target), [], "no unpublished staging file is left behind")

    def test_mp2_wrapper_publication_interleaving(self):
        """AC15/AC7: old-or-complete destination, own inode per renderer and per-wrapper exported tuple."""
        for name in WRAPPERS:
            with self.subTest(wrapper=name):
                self.race(name, "race-" + name)

        with self.subTest(aspect="interleaved B/C wrappers export their own tuple, with relocation"):
            home_b, home_c = self.new_home("tuple-b"), self.new_home("tuple-c")
            co_b, co_c = self.checkout("tuple-b"), self.checkout("tuple-c")
            rel_b = os.path.join(home_b, "relocated")
            rel_c = os.path.join(home_c, "relocated")
            for path in (self.counter, self.ready, self.release):
                if os.path.exists(path):
                    os.remove(path)
            extra = {"FU_SED_MODE": "block", "FU_SED_AT": "1", "FU_SED_COUNTER": self.counter,
                     "FU_SED_READY": self.ready, "FU_SED_RELEASE": self.release}
            writer_b = self.start(co_b, home_b, "--render-only", relocated=rel_b, extra=extra)
            try:
                self.wait_for(self.ready)
                code, out, err = self.install(co_c, home_c, "--render-only", relocated=rel_c)
                self.assertEqual(code, 0, err)
                with open(self.release, "w", encoding="utf-8") as handle:
                    handle.write("go\n")
                out, err = writer_b.communicate(timeout=120)
            finally:
                if writer_b.poll() is None:
                    os.killpg(writer_b.pid, signal.SIGKILL)
                    writer_b.communicate(timeout=60)
            self.assertEqual(writer_b.returncode, 0, err)
            seen = []
            for checkout_root, home, relocated in ((co_b, home_b, rel_b), (co_c, home_c, rel_c)):
                expected = self.rendered_repo(checkout_root, relocated)
                text = self.read_bytes(self.dest(home, "anjir", relocated))
                self.assertIn(b"REPO='" + os.fsencode(expected) + b"'", text)
                other = co_c if checkout_root == co_b else co_b
                self.assertNotIn(os.fsencode(os.path.realpath(other)), text,
                                 "no global selector from another checkout")
                self.assertIn(os.fsencode(os.path.join(relocated, "bin", "anjir")),
                              self.read_bytes(self.dest(home, "anjir-pm-claude")),
                              "each PM wrapper names its own relocated anjir wrapper")
                log = os.path.join(home, "exec.log")
                recorder = os.path.join(home, "venv", "bin", "python")
                with open(recorder, "w", encoding="utf-8") as handle:
                    handle.write("#!/bin/sh\nprintf '%s|%s\\n' \"$REPO\" \"$*\" >> "
                                 + shlex.quote(log) + "\n")
                os.chmod(recorder, 0o755)
                run_env = self.env(home, relocated=relocated)
                run_env["PATH"] = self.toolbin
                proc = subprocess.run([self.dest(home, "anjir", relocated), "--version"], text=True,
                                      capture_output=True, stdin=subprocess.DEVNULL, cwd=self.root,
                                      env=run_env, timeout=60)
                self.assertEqual(proc.returncode, 0, proc.stderr)
                with open(log, encoding="utf-8") as handle:
                    repo, argv = handle.read().strip().split("|", 1)
                self.assertEqual(repo, expected)
                self.assertIn(os.path.join(expected, "anjir.py"), argv)
                seen.append(repo)
            self.assertEqual(seen, [self.rendered_repo(co_b, rel_b), self.rendered_repo(co_c, rel_c)])
            self.assertNotEqual(self.read_bytes(self.dest(home_b, "anjir", rel_b)),
                                self.read_bytes(self.dest(home_c, "anjir", rel_c)))

    def test_mp2_wrapper_publication_failure_cleanup(self):
        """AC15/I2: normal, failed and interrupted renders clean only their own unpublished stage."""
        with self.subTest(aspect="render-only publishes complete 0755 wrappers and no debris"):
            home = self.new_home("ok")
            co = self.checkout("ok")
            code, out, err = self.install(co, home, "--render-only")
            self.assertEqual(code, 0, err)
            self.assertEqual(out.strip(), "")
            for name in WRAPPERS:
                path = self.dest(home, name)
                if name == "anjir":
                    self.assertEqual(self.read_bytes(path), self.reference(co, name))
                self.assertEqual(stat.S_IMODE(os.stat(path).st_mode) & 0o777, 0o755)
                self.assertEqual(self.stages(path), [], "a published wrapper leaves no stage")
            self.assertIn(b"ANJIR=" + os.fsencode(os.path.join(home, ".anjir", "bin", "anjir")),
                          self.read_bytes(self.dest(home, "anjir-pm-pi")))
            self.assertFalse(os.path.exists(os.path.join(home, "bin")))
            self.assertEqual(sorted(os.listdir(os.path.join(home, ".anjir", "bin"))),
                             sorted(WRAPPERS))
            self.assert_forbidden_unused()
            self.assertFalse(os.path.exists(os.path.join(home, ".anjir", "lib")))
            self.assertFalse(os.path.exists(os.path.join(home, ".local")))

        with self.subTest(aspect="a render failure keeps every old wrapper and removes its own stage"):
            home = self.new_home("fail")
            co = self.checkout("fail")
            self.seed(home)
            old = {name: self.read_bytes(self.dest(home, name)) for name in WRAPPERS}
            for path in (self.counter, self.ready, self.release):
                if os.path.exists(path):
                    os.remove(path)
            extra = {"FU_SED_MODE": "fail", "FU_SED_AT": "1", "FU_SED_COUNTER": self.counter}
            code, out, err = self.install(co, home, "--render-only", extra=extra)
            self.assertNotEqual(code, 0, "a failed render must not report success")
            for name in WRAPPERS:
                self.assertEqual(self.read_bytes(self.dest(home, name)), old[name])
                self.assertEqual(self.stages(self.dest(home, name)), [])
            self.assert_forbidden_unused()

        with self.subTest(aspect="an interrupt cleans only its own stage and keeps the old wrapper"):
            home = self.new_home("interrupt")
            co = self.checkout("interrupt")
            self.seed(home)
            old = {name: self.read_bytes(self.dest(home, name)) for name in WRAPPERS}
            foreign = os.path.join(home, ".anjir", "bin", ".anjir-render.foreign")
            with open(foreign, "wb") as handle:
                handle.write(b"another renderer's unpublished stage\n")
            writer, err = self.interrupt(co, home)
            self.assertNotEqual(writer.returncode, 0, "an interrupted install does not report success")
            for name in WRAPPERS:
                self.assertEqual(self.read_bytes(self.dest(home, name)), old[name],
                                 "an interrupted render never leaves a partial wrapper")
                self.assertEqual(stat.S_IMODE(os.stat(self.dest(home, name)).st_mode) & 0o777, 0o755)
            self.assertEqual(self.stages(self.dest(home, "anjir")), [".anjir-render.foreign"],
                             "cleanup removes its own stage, never a foreign one")
            self.assertEqual(self.read_bytes(foreign), b"another renderer's unpublished stage\n")

        with self.subTest(aspect="a PM render failure keeps the published main and the old PM wrappers"):
            home = self.new_home("pmfail")
            co = self.checkout("pmfail")
            self.seed(home)
            old = {name: self.read_bytes(self.dest(home, name)) for name in PM_WRAPPERS}
            for path in (self.counter, self.ready, self.release):
                if os.path.exists(path):
                    os.remove(path)
            extra = {"FU_SED_MODE": "fail", "FU_SED_AT": "2", "FU_SED_COUNTER": self.counter}
            code, out, err = self.install(co, home, "--render-only", extra=extra)
            self.assertNotEqual(code, 0)
            self.assertEqual(self.read_bytes(self.dest(home, "anjir")), self.reference(co, "anjir"))
            for name in PM_WRAPPERS:
                self.assertEqual(self.read_bytes(self.dest(home, name)), old[name])
                self.assertEqual(self.stages(self.dest(home, name)), [])

    def interrupt(self, checkout, home, *, relocated=None, gate_at=1):
        """Start a gated render, wait until its stage is open, then terminate only that install group."""
        for path in (self.counter, self.ready, self.release):
            if os.path.exists(path):
                os.remove(path)
        extra = {"FU_SED_MODE": "block", "FU_SED_AT": str(gate_at), "FU_SED_COUNTER": self.counter,
                 "FU_SED_READY": self.ready, "FU_SED_RELEASE": self.release}
        writer = self.start(checkout, home, "--render-only", relocated=relocated, extra=extra)
        self.wait_for(self.ready)
        os.killpg(writer.pid, signal.SIGTERM)
        out, err = writer.communicate(timeout=60)
        return writer, err

    def rendered_repo(self, checkout, relocated=None):
        """The literal REPO value the installer rendered for a checkout."""
        reference = self.reference(checkout, "anjir", relocated)
        line = [row for row in reference.splitlines() if row.startswith(b"REPO=")][0]
        return line[len(b"REPO="):].strip(b"'").decode()

    def assert_forbidden_unused(self):
        self.assertFalse(os.path.exists(self.forbidden_log),
                         "render-only ran a compile/network/service/selector tool")

    def setUp(self):
        super().setUp()
        self.root = os.path.join(self.tmp.name, "fu")
        self.toolbin = os.path.join(self.root, "tools")
        self.gatebin = os.path.join(self.root, "gate")
        for path in (self.root, self.toolbin, self.gatebin):
            os.makedirs(path, mode=0o700, exist_ok=True)
        self.real = {}
        for name in TOOL_NAMES:
            found = shutil.which(name, path="/usr/bin:/bin:/usr/sbin:/sbin")
            self.assertIsNotNone(found, f"the test host has no {name} for the curated PATH")
            self.real[name] = found
            os.symlink(found, os.path.join(self.toolbin, name))
        os.symlink(sys.executable, os.path.join(self.toolbin, "python3"))
        self.real["python3"] = sys.executable
        self.forbidden_log = os.path.join(self.root, "forbidden.log")
        self.counter = os.path.join(self.root, "sed.count")
        self.ready = os.path.join(self.root, "sed.ready")
        self.release = os.path.join(self.root, "sed.release")
        self.write_sed()
        self.forbidden_tools()

    def write_sed(self):
        """A `sed` double: pass through, or gate/fail exactly one invocation of the gated renderer."""
        script = f"""#!/bin/sh
if [ -z "${{FU_SED_MODE:-}}" ]; then exec {shlex.quote(self.real['sed'])} "$@"; fi
n=0
if [ -f "$FU_SED_COUNTER" ]; then n=$(cat "$FU_SED_COUNTER"); fi
n=$((n + 1))
printf '%s\\n' "$n" > "$FU_SED_COUNTER"
if [ "$n" -eq "${{FU_SED_AT:-1}}" ]; then
  if [ "$FU_SED_MODE" = fail ]; then printf 'broken render\\n'; exit 1; fi
  printf '%s\\n' '#!/bin/sh' '# fu gated renderer'
  : > "$FU_SED_READY"
  while [ ! -f "$FU_SED_RELEASE" ]; do :; done
  printf '%s\\n' 'exit 0'
  exit 0
fi
exec {shlex.quote(self.real['sed'])} "$@"
"""
        path = os.path.join(self.gatebin, "sed")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(script)
        os.chmod(path, 0o755)

    def forbidden_tools(self):
        """Recording doubles for tools a render must never run; reaching one leaves a marker."""
        for name in FORBIDDEN:
            path = os.path.join(self.gatebin, name)
            with open(path, "w", encoding="utf-8") as handle:
                handle.write("#!/bin/sh\nprintf '%s\\n' " + shlex.quote(name) + " >> "
                             + shlex.quote(self.forbidden_log) + "\nexit 9\n")
            os.chmod(path, 0o755)

    # -- fixture plumbing -------------------------------------------------------------------------------
    def checkout(self, tag):
        """A minimal checkout copy with its own REPO path (the rendered wrapper's exported tuple)."""
        root = os.path.join(self.root, "co", tag)
        os.makedirs(os.path.join(root, "scripts"), mode=0o700, exist_ok=True)
        os.makedirs(os.path.join(root, "anjirlib", "core"), mode=0o700, exist_ok=True)
        for name in ("install.sh", *TEMPLATES):
            shutil.copy2(os.path.join(REPO, "scripts", name), os.path.join(root, "scripts", name))
        shutil.copy2(os.path.join(REPO, "anjirlib", "core", "paths.py"),
                     os.path.join(root, "anjirlib", "core", "paths.py"))
        with open(os.path.join(root, "anjir.py"), "w", encoding="utf-8") as handle:
            handle.write("# fixture entrypoint\n")
        return root

    def new_home(self, tag):
        home = tempfile.mkdtemp(prefix=f"h-{tag}-", dir=self.root)
        os.makedirs(os.path.join(home, "venv", "bin"), mode=0o700, exist_ok=True)
        return home

    def env(self, home, *, relocated=None, extra=None):
        base = {"HOME": home, "ANJIR_VENV": os.path.join(home, "venv"),
                "PATH": self.gatebin + os.pathsep + self.toolbin, "TMPDIR": self.root, "LANG": "C"}
        if relocated is not None:
            base["ANJIR_HOME"] = relocated
        base.update(extra or {})
        return base

    def start(self, checkout, home, *args, relocated=None, extra=None):
        return subprocess.Popen(["sh", os.path.join(checkout, "scripts", "install.sh"), *args],
                                text=True, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, cwd=self.root,
                                env=self.env(home, relocated=relocated, extra=extra),
                                start_new_session=True)

    def install(self, checkout, home, *args, relocated=None, extra=None):
        proc = self.start(checkout, home, *args, relocated=relocated, extra=extra)
        out, err = proc.communicate(timeout=120)
        return proc.returncode, out, err

    def dest(self, home, name, relocated=None):
        base = relocated if relocated is not None else os.path.join(home, ".anjir")
        return (os.path.join(base, "bin", "anjir") if name == "anjir"
                else os.path.join(home, ".anjir", "bin", name))

    def read_bytes(self, path):
        with open(path, "rb") as handle:
            return handle.read()

    def seed(self, home):
        """An old, complete, executable wrapper at each destination."""
        for name in WRAPPERS:
            path = self.dest(home, name)
            os.makedirs(os.path.dirname(path), mode=0o700, exist_ok=True)
            with open(path, "wb") as handle:
                handle.write(b"#!/bin/sh\n# old wrapper\n")
            os.chmod(path, 0o755)

    def stages(self, path):
        directory = os.path.dirname(path)
        return sorted(name for name in os.listdir(directory) if name.startswith(".anjir-render."))

    def wait_for(self, path, timeout=20):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            if os.path.exists(path):
                return
            time.sleep(0.01)
        self.fail(f"the gated renderer never reached {path}")

    def reference(self, checkout, name, relocated=None):
        """The exact bytes `checkout` renders into a throwaway home under the same relocation."""
        home = self.new_home("ref")
        code, out, err = self.install(checkout, home, "--render-only", relocated=relocated)
        self.assertEqual(code, 0, err)
        return self.read_bytes(self.dest(home, name, relocated))
