"""anjir tests: TestCli, TestDoctor (moved verbatim from test_anjir.py, FT)."""
import ast
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
import anjirlib.cli.main as cli_main
import anjirlib.core.config as config
import anjirlib.core.occupancy as occupancy
import anjirlib.core.views as views

class TestCli(Base):
    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", None, "t", adapters=self.ad)
        anjir.upsert_session(self.conn, "terra", "codex", "t1", None, "/w", None, "t", adapters=self.ad)

    def tearDown(self):
        os.environ.pop("ANJIR_DB")
        super().tearDown()

    def test_log_is_verbatim_and_ordered(self):
        # SO Task 6 D12: this send needs a project, so the fixture is project p.
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name IN ('cc','terra')")
        anjir.open_conversation(self.conn, "c1", "p")
        q, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "line one\nline two", adapters=self.ad)
        a, _ = anjir.send(self.conn, "c1", "terra", ["cc"], "answer", reply_to=[q], adapters=self.ad)
        out = anjir.log_text(self.conn, "c1")
        self.assertLess(out.index("line one\nline two"), out.index("\nanswer"))
        self.assertIn(f"from=cc to=terra model=fake-model status=sent answered_by={a} hop=1 reply_to=-", out)

    def test_status_marks_stale_reserved(self):
        anjir.open_conversation(self.conn, "c1", None)
        anjir.reserve(self.conn, "c1", "m-x", "cc", "terra", "b", None, None, None)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id='m-x'", (time.time() - 400,))
        ro = anjir.connect(self.db, readonly=True)
        ro.close()  # SO2a Fix 9 (finding 2): the first readonly probe is not left open
        anjir.open_conversation(self.conn, "c2", "zz")
        anjir.reserve(self.conn, "c2", "m-far", "cc", "terra", "far", None, None, None)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id='m-far'", (time.time() - 400,))
        with anjir.tx(self.conn):
            anjir.event(self.conn, "outbox_failed", "c1", text="lost words")
        ro = anjir.connect(self.db, readonly=True)
        out = anjir.status_text(ro, cwd=self.tmp.name, adapters=self.ad)  # not a repo: project None, like c1
        self.assertIn("unknown (stale)", out)
        self.assertIn("lost words", out)
        self.assertNotIn("m-far", out)
        self.assertIn("m-far", anjir.status_text(ro, all_projects=True, adapters=self.ad))
        ro.close()

    def test_status_shows_live_model_and_liveness(self):  # A2
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", "stored-model", "t", adapters=self.ad)
        out = anjir.status_text(self.conn, cwd=self.tmp.name, adapters=self.ad)
        line = [l for l in out.splitlines() if l.lstrip().startswith("cc ")][0]
        self.assertEqual(line, f"  {'cc':<20} {'claude':<6} {'alive':<5} model=fake-model (live) project=-")
        self.assertNotIn("stored-model", out)

    def test_status_degrades_when_adapter_raises(self):  # A2: a broken adapter must not break status
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", "stored-model", "t", adapters=self.ad)

        class Boom:
            @staticmethod
            def current_model(s):
                raise FileNotFoundError("no transcript")  # missing file, e.g. a pruned rollout

            @staticmethod
            def is_alive(s):
                raise PermissionError("lsof denied inside a sandbox")
        out = anjir.status_text(self.conn, cwd=self.tmp.name, adapters={"claude": Boom, "codex": Boom})
        line = [l for l in out.splitlines() if l.lstrip().startswith("cc ")][0]
        self.assertEqual(line, f"  {'cc':<20} {'claude':<6} {'?':<5} model=stored-model (t) project=-")
        self.assertIn("CONVERSATIONS", out)  # the rest of the report still rendered

    def test_status_unknown_harness_shows_unknown_liveness(self):  # M1
        self.conn.execute("UPDATE sessions SET harness='llama' WHERE name='cc'")
        out = anjir.status_text(self.conn, cwd=self.tmp.name, adapters=self.ad)
        line = [l for l in out.splitlines() if l.lstrip().startswith("cc ")][0]
        self.assertEqual(line, f"  {'cc':<20} {'llama':<6} {'?':<5} model=? (t) project=-")

    def test_status_dead_session_shows_stored_model(self):  # M2: (live) never appears on a dead session
        self.fake.dead.add("sid")
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", "stored-model", "t",
                             adapters=self.ad)
        out = anjir.status_text(self.conn, cwd=self.tmp.name, adapters=self.ad)
        line = [l for l in out.splitlines() if l.lstrip().startswith("cc ")][0]
        self.assertEqual(line, f"  {'cc':<20} {'claude':<6} {'dead':<5} model=stored-model (t) project=-")
        self.assertNotIn("fake-model", line)  # the adapter's model is not shown for a dead session

    def test_codex_stop_cli_always_exits_zero(self):
        r = subprocess.run([sys.executable, anjir.__file__, "codex-stop"], input="not json",
                           capture_output=True, text=True, env={**os.environ})
        self.assertEqual(r.returncode, 0)

    def run_cli(self, *args, env=None, input=None, cwd=None):
        return subprocess.run([sys.executable, anjir.__file__, *args], capture_output=True, text=True,
                              env=env or {**os.environ}, input=input, cwd=cwd,
                              stdin=None if input is not None else subprocess.DEVNULL)

    def test_by_user_refused_before_db(self):
        env = {**os.environ, "ANJIR_DB": "/nonexistent-anjir/state.db"}
        self.assertEqual(self.run_cli("extend", "--conv", "c", "--reason", "r", "--by-user", env=env).returncode, 4)

    def test_status_on_missing_db(self):
        env = {**os.environ, "ANJIR_DB": os.path.join(self.tmp.name, "new", "state.db")}
        r = self.run_cli("status", "--all-projects", env=env)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("NEEDS ATTENTION", r.stdout)

    def test_register_keeps_existing_name_and_reads_stdin(self):
        env = {k: v for k, v in os.environ.items() if not k.startswith("CLAUDE_CODE_")}
        self.assertEqual(self.run_cli("register", env={**env, "CLAUDE_CODE_SESSION_ID": "sid"}).stdout.strip(), "cc")
        r = self.run_cli("register", env=env, input=json.dumps({"session_id": "sid"}))
        self.assertEqual(r.stdout.strip(), "cc", r.stderr)

    def test_unregistered_caller(self):
        env = {k: v for k, v in os.environ.items() if k != "CLAUDE_CODE_SESSION_ID"}
        r = subprocess.run([sys.executable, anjir.__file__, "send", "--conv", "c", "--to", "terra", "x"],
                           capture_output=True, text=True, env=env)
        self.assertEqual(r.returncode, 2)

    def test_outbox_write_send_without_to_returns_2(self):  # I2
        r = self.run_cli("outbox-write", "--conv", "c1", "x")
        self.assertEqual(r.returncode, 2)
        self.assertIn("--to", r.stderr)

    def test_outbox_write_new_writes_flag_and_honours_cwd(self):  # M6
        elsewhere = os.path.join(self.tmp.name, "elsewhere")
        os.makedirs(elsewhere)
        r = self.run_cli("outbox-write", "--new", "--conv", "x", "--to", "cc", "t", cwd=elsewhere)
        self.assertEqual(r.returncode, 0, r.stderr)
        files = os.listdir(os.path.join(elsewhere, ".anjir", "outbox"))
        self.assertEqual(len(files), 1)
        with open(os.path.join(elsewhere, ".anjir", "outbox", files[0])) as f:
            rec = json.load(f)
        self.assertEqual(rec["new"], True)
        self.assertEqual(rec["conv"], "x")

    def test_outbox_write_new_rejected_with_kind_extend(self):  # A4
        r = self.run_cli("outbox-write", "--new", "--kind", "extend", "--conv", "x", "t")
        self.assertEqual(r.returncode, 2)
        self.assertIn("--new only works with --kind send", r.stderr)

    def test_register_after_clear_reuses_name_via_socket(self):  # I3
        env = {k: v for k, v in os.environ.items() if not k.startswith("CLAUDE_CODE_")}
        env["CLAUDE_CODE_SESSION_ID"] = "sid-old"
        env["CLAUDE_CODE_MESSAGING_SOCKET"] = "/tmp/anjir-i3.sock"
        r = self.run_cli("register", "--name", "cc2", env=env)
        self.assertEqual(r.stdout.strip(), "cc2", r.stderr)
        env2 = {**env, "CLAUDE_CODE_SESSION_ID": "sid-new"}  # /clear: new session id, same socket, no --name
        r2 = self.run_cli("register", env=env2)
        self.assertEqual(r2.stdout.strip(), "cc2", r2.stderr)

    def test_outbox_write_resend_needs_no_conv_or_to(self):
        r = self.run_cli("outbox-write", "--resend-of", "m-abc", cwd=self.tmp.name)
        self.assertEqual(r.returncode, 0, r.stderr)
        rec = json.load(open(r.stdout.strip()))
        self.assertEqual((rec["resend_of"], rec["conv"], rec["text"]), ("m-abc", None, None))

    def test_resend_of_rejects_new_and_extend(self):  # plan review M4
        for extra in (["--new"], ["--kind", "extend"]):
            r = self.run_cli("outbox-write", "--resend-of", "m-abc", *extra, cwd=self.tmp.name)
            self.assertEqual(r.returncode, 2, extra)
            self.assertIn("--resend-of cannot be combined", r.stderr)

    def test_resend_of_with_conv_is_refused(self):  # review M9
        r = self.run_cli("outbox-write", "--resend-of", "m-abc", "--conv", "x", cwd=self.tmp.name)
        self.assertEqual(r.returncode, 2)
        self.assertIn("--conv is taken from --resend-of", r.stderr)

    def test_max_hops_flag_validation(self):  # spec §4 rule 2
        r = self.run_cli("outbox-write", "--new", "--max-hops", "31", "--conv", "x", "--to", "cc", "t",
                         cwd=self.tmp.name)
        self.assertEqual(r.returncode, 2)
        self.assertIn("--max-hops must be 1-30", r.stderr)
        r = self.run_cli("outbox-write", "--max-hops", "5", "--conv", "x", "--to", "cc", "t", cwd=self.tmp.name)
        self.assertEqual(r.returncode, 2)
        self.assertIn("--max-hops only works with --new", r.stderr)


    def test_status_inbox_for_codex_caller(self):  # gap G-2
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name IN ('cc','terra')")
        anjir.open_conversation(self.conn, "c1", "p")
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "question?", adapters=self.ad)
        env = {k: v for k, v in os.environ.items() if not k.startswith("CLAUDE_CODE_")}
        env["CODEX_THREAD_ID"] = "t1"
        r = self.run_cli("status", "--inbox", env=env)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn(mid, r.stdout)

    def test_inbox_prefers_codex_thread_over_inherited_claude_id(self):  # review I2
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name IN ('cc','terra')")
        anjir.open_conversation(self.conn, "c1", "p")
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "for terra", adapters=self.ad)
        env = {**os.environ, "CLAUDE_CODE_SESSION_ID": "sid", "CODEX_THREAD_ID": "t1"}
        r = self.run_cli("status", "--inbox", env=env)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("INBOX terra", r.stdout)
        self.assertIn(mid, r.stdout)

    def test_inbox_rejects_conv(self):  # review M5
        env = {**os.environ, "CODEX_THREAD_ID": "t1"}
        r = self.run_cli("status", "--inbox", "--conv", "x", env=env)
        self.assertEqual(r.returncode, 2)


class TestDoctor(Base):
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for home, rel, ev, cmd in [("CODEX_HOME", "hooks.json", "Stop", "/x/anjir codex-stop"),
                                   ("CLAUDE_HOME", "settings.json", "SessionStart", "anjir register || true")]:
            os.makedirs(os.environ[home], exist_ok=True)
            with open(os.path.join(os.environ[home], rel), "w") as f:
                json.dump({"hooks": {ev: [{"hooks": [{"type": "command", "command": cmd}]}]}}, f)
        self.bin = os.path.join(self.tmp.name, "bin"); os.makedirs(self.bin)
        venv = os.path.join(self.tmp.name, "fu-venv")  # FU: never read the real ~/.anjir/venv; warn, not fail
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(sys.executable, os.path.join(venv, "bin", "python"))
        p = mock.patch.dict(os.environ, {"ANJIR_VENV": venv})
        p.start()
        self.addCleanup(p.stop)

    def host(self, body):
        codex = os.path.join(self.bin, "codex")
        open(codex, "w").write("#!/bin/sh\n"); os.chmod(codex, 0o755)
        h = os.path.join(self.bin, "codex-code-mode-host")
        open(h, "w").write(f"#!/bin/sh\n{body}\n"); os.chmod(h, 0o755)
        return lambda name: codex if name == "codex" else None

    def test_all_ok(self):
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 0, "\n".join(lines))
        self.assertTrue(any(l.startswith("ok") and "code-mode host" in l for l in lines))

    def test_hung_host_fails_and_is_killed(self):  # spec §8, Terra: kill the process group
        t0 = time.time()
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("sleep 60"))
        self.assertLess(time.time() - t0, 15)
        self.assertEqual(rc, 1)
        self.assertTrue(any(l.startswith("fail") and "run `anjir doctor` again" in l for l in lines))
        out = subprocess.run(["pgrep", "-f", os.path.join(self.bin, "codex-code-mode-host")],
                             capture_output=True, text=True)
        self.assertEqual(out.stdout.strip(), "")

    def test_doctor_host_missing_is_warn(self):  # review focus 5
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=lambda n: None)
        self.assertEqual(rc, 0)
        self.assertTrue(any(l.startswith("warn") and "code-mode host" in l for l in lines))

    def test_missing_hook_is_fail(self):
        os.remove(os.path.join(os.environ["CODEX_HOME"], "hooks.json"))
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 1)
        self.assertTrue(any(l.startswith("fail") and "codex Stop hook" in l for l in lines))

    def test_dead_and_unknown_sessions_are_warn(self):  # spec §10.6: the session checks
        anjir.upsert_session(self.conn, "gone", "codex", "t9", None, self.tmp.name, None, "t", adapters=self.ad)
        self.fake.dead.add("t9")
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 0)
        self.assertTrue(any(l.startswith("warn") and "session gone: dead" in l for l in lines))
        lines, _ = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, session="nope",
                                which=self.host("exit 0"))
        self.assertTrue(any("session nope: no such session" in l for l in lines))

    def test_socket_denied_by_sandbox_is_warn(self):  # hands-on 2026-09-24
        anjir.upsert_session(self.conn, "cl", "claude", "sidx", "/nonexistent.sock", self.tmp.name, None, "t",
                             adapters=self.ad)
        class Denied:
            def __init__(self, *a): pass
            def __enter__(self): return self
            def __exit__(self, *a): return False
            def settimeout(self, t): pass
            def connect(self, p): raise PermissionError(1, "Operation not permitted")
        with mock.patch.object(anjir.socket, "socket", Denied):
            lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 0, "\n".join(lines))
        self.assertTrue(any(l.startswith("warn") and "session cl: socket not checkable" in l for l in lines))

    def test_host_that_cannot_launch_is_fail(self):  # review M6
        which = self.host("exit 0")
        os.chmod(os.path.join(self.bin, "codex-code-mode-host"), 0o644)  # not executable
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=which)
        self.assertEqual(rc, 1)
        self.assertTrue(any(l.startswith("ok") and "codex Stop hook" in l for l in lines))

    def test_host_killed_by_signal_fails(self):  # plan review I4
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("kill -9 $$"))
        self.assertEqual(rc, 1)

    def test_old_outbox_file_is_warn(self):
        d = os.path.join(self.tmp.name, ".anjir", "outbox"); os.makedirs(d)
        p = os.path.join(d, "1-abc.json"); open(p, "w").write("{}")
        os.utime(p, (time.time() - 4000, time.time() - 4000))
        lines, _ = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertTrue(any(l.startswith("warn") and "outbox" in l for l in lines))

    def _repo(self):
        repo = os.path.join(self.tmp.name, "repo")
        subprocess.run(["git", "init", "-q", repo], check=True)
        return repo

    def test_old_form_gate_hook_is_warn(self):  # FU review 1b
        repo = self._repo()
        pyfile = os.path.join(self.tmp.name, "anjir.py")
        open(pyfile, "w").close()
        anjir.install_hooks(repo, anjir_bin=pyfile, python=sys.executable)  # old (python) form
        hook = os.path.join(repo, ".git", "hooks", "pre-commit")
        with open(hook) as f:
            text = f.read()
        non_py = os.path.join(self.tmp.name, "wrapper-not-py")
        text = "\n".join(l if not l.startswith("A=") else f"A={shlex.quote(non_py)}; PY={shlex.quote(sys.executable)}"
                         for l in text.splitlines())
        with open(hook, "w") as f:
            f.write(text)
        lines, _ = anjir.doctor(self.conn, repo, adapters=self.ad, which=self.host("exit 0"))
        self.assertTrue(any(l.startswith("warn") and "gate hooks" in l for l in lines), "\n".join(lines))

    def test_fresh_wrapper_form_gate_hook_is_not_warn(self):  # FU review 1b
        repo = self._repo()
        wrapper = os.path.join(self.tmp.name, "wrapper-not-py")
        open(wrapper, "w").close()
        anjir.install_hooks(repo, anjir_bin=wrapper)  # direct (wrapper) form
        lines, _ = anjir.doctor(self.conn, repo, adapters=self.ad, which=self.host("exit 0"))
        self.assertFalse(any("gate hooks" in l for l in lines), "\n".join(lines))


    def test_dead_auto_named_sessions_are_summarised(self):  # item 2
        for name, nid in (("codex-00000000000a", "01a0-00000000000a"), ("codex-00000000000b", "01a0-00000000000b")):
            anjir.upsert_session(self.conn, name, "codex", nid, None, self.tmp.name, None, "t", adapters=self.ad)
            self.fake.dead.add(nid)
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 0)
        self.assertTrue(any("dead auto-named sessions: 2 hidden" in l for l in lines))
        self.assertFalse(any("session codex-00000000000a" in l for l in lines))

    def test_api_server_not_running_is_warn(self):
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 0)
        self.assertTrue(any(l.startswith("warn") and "not running" in l for l in lines), "\n".join(lines))

    def test_session_start_hook_is_recognised(self):
        path = os.path.join(os.environ["CLAUDE_HOME"], "settings.json")
        with open(path, "w") as f:
            json.dump({"hooks": {"SessionStart": [{"hooks": [{"type": "command",
                       "command": "anjir session-start claude 2>/dev/null || true"}]}]}}, f)
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertTrue(any(l.startswith("ok") and "claude SessionStart hook" in l for l in lines), "\n".join(lines))

    def test_codex_session_start_missing_is_warn(self):
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertTrue(any(l.startswith("warn") and "codex SessionStart hook" in l for l in lines), "\n".join(lines))

R1_MOVED = ("main", "_max_hops_error", "_ids", "wrap_main", "_connect_any", "_caller_ident", "watch_lock", "version",
            "venv_marker", "note_venv_was_broken", "HOOK_NAMES", "HOOK_MARK", "install_hooks",
            "roster_text", "whoami", "status_text", "standup_text", "log_text", "inbox_text",
            "_needs_attention_lines", "_open_verdicts_lines", "_unanswered_lines", "_handover_status", "_team_lines",
            "_team_line", "_conversation_lines")
DOCTOR_GROUP = ("doctor", "_hook_commands", "_probe_host", "_old_form_gate_hook_warn", "venv_dir")
COLLABORATOR_OWNERS = {"ADAPTERS": "adapters_module", "connect": "db", "_checkpoint": "db", "load_roster": "core_roster"}
# R4: the only from-imports of anjirlib names in cli/main.py (http is a submodule object, imported lazily in `serve`).
MAIN_FROM_IMPORTS = {("anjirlib.core.errors", ("AnjirError",)), ("anjirlib.core.roster", ("RosterError",)),
                     ("anjirlib.api", ("http",))}


def _layering_violations(source, relpath):
    """Import-rule violations (R4, R6) of one anjirlib module; relpath is relative to the repository root."""
    tree, bad = ast.parse(source), []
    in_layer = relpath.startswith(("anjirlib/core/", "anjirlib/api/"))
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            mods, names = [a.name for a in node.names], None
        elif isinstance(node, ast.ImportFrom):
            module = node.module or ""
            if node.level:
                package = relpath.removesuffix(".py").split("/")[:-1]
                module = ".".join(package[:len(package) - node.level + 1] +
                                   (module.split(".") if module else []))
            mods, names = [module], tuple(a.name for a in node.names)
        else:
            continue
        for mod in mods:
            if mod == "anjir" or mod.startswith("anjir."):
                bad.append(f"{relpath}: imports {mod}")
            if in_layer and (mod.startswith("anjirlib.cli") or
                             (mod == "anjirlib" and names is not None and "cli" in names)):
                bad.append(f"{relpath}: core or api imports the cli package")
            if relpath == "anjirlib/cli/render.py" and (mod == "anjirlib" or mod.startswith("anjirlib.")):
                bad.append(f"{relpath}: render imports {mod}")
            if relpath == "anjirlib/cli/main.py" and names is not None and mod.startswith("anjirlib") \
                    and (mod, names) not in MAIN_FROM_IMPORTS:
                bad.append(f"{relpath}: from-import {mod} {names}")
    if relpath == "anjirlib/cli/main.py":
        collaborator_aliases = set(COLLABORATOR_OWNERS.values())

        def is_collaborator_attribute(value):
            return isinstance(value, ast.Attribute) and isinstance(value.value, ast.Name) \
                and value.value.id in collaborator_aliases

        bound = set()
        for node in tree.body:
            if isinstance(node, (ast.Import, ast.ImportFrom)):
                bound.update((a.asname or a.name).split(".")[0] for a in node.names)
            elif isinstance(node, (ast.FunctionDef, ast.ClassDef)):
                bound.add(node.name)
            elif isinstance(node, ast.Assign):
                bound.update(t.id for t in node.targets if isinstance(t, ast.Name))
            if isinstance(node, (ast.Assign, ast.AnnAssign)) and is_collaborator_attribute(node.value):
                bad.append(f"{relpath}: module-level collaborator capture")
        for node in ast.walk(tree):
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and any(
                    is_collaborator_attribute(value) for value in
                    (*node.args.defaults, *(value for value in node.args.kw_defaults if value is not None))):
                bad.append(f"{relpath}: default-argument collaborator capture")
        if "adapters" in bound:
            bad.append(f"{relpath}: module-level name adapters")
    return bad


class TestCliStructural(Base):
    FACADE_FUNCTIONS = {"_hook_exit_code", *DOCTOR_GROUP}

    @classmethod
    def _top_nodes(cls, body):
        """The module body plus the bodies of its top-level Try (body, handlers, else, finally) and If nodes."""
        for node in body:
            yield node
            if isinstance(node, ast.Try):
                subs = node.body + node.orelse + node.finalbody + [s for h in node.handlers for s in h.body]
                yield from cls._top_nodes(subs)
            elif isinstance(node, ast.If):
                yield from cls._top_nodes(node.body + node.orelse)

    def _facade_shape(self, tree):
        nodes = list(self._top_nodes(tree.body))
        return ({n.name for n in nodes if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef))},
                [n.name for n in nodes if isinstance(n, ast.ClassDef)],
                [n for n in nodes if isinstance(n, (ast.Assign, ast.AugAssign, ast.AnnAssign))])

    def test_f13_facade_defines_only_the_guard_and_doctor_group(self):
        with open(anjir.__file__) as f:
            tree = ast.parse(f.read(), anjir.__file__)
        funcs, classes, assigns = self._facade_shape(tree)
        self.assertEqual(funcs, self.FACADE_FUNCTIONS)
        self.assertEqual(classes, [])
        self.assertEqual(assigns, [])
        # mutation controls: an appended def, class or assignment is detected.
        tree.body.append(ast.parse("def extra():\n    pass\n").body[0])
        self.assertNotEqual(self._facade_shape(tree)[0], self.FACADE_FUNCTIONS)
        tree.body.append(ast.parse("X = 1\n").body[0])
        self.assertEqual(len(self._facade_shape(tree)[2]), 1)

    def test_f13_cli_imports_layering_and_bindings(self):
        # R1/R3: every moved name is mapped to cli_main and is the identical object on the facade.
        for name in R1_MOVED:
            with self.subTest(name=name):
                self.assertEqual(MOVED_NAME_OWNERS.get(name), "cli_main")
                self.assertIs(getattr(anjir, name), getattr(cli_main, name))
        # SO §3.10: `_send_profile` moved out of the CLI to occupancy; the facade keeps the identity.
        self.assertEqual(MOVED_NAME_OWNERS.get("_send_profile"), "occupancy")
        self.assertIs(getattr(anjir, "_send_profile"), occupancy.send_profile)
        for name in DOCTOR_GROUP:
            with self.subTest(doctor_group=name):
                self.assertNotEqual(MOVED_NAME_OWNERS.get(name), "cli_main")
        for name, owner in COLLABORATOR_OWNERS.items():
            with self.subTest(collaborator=name):
                self.assertEqual(MOVED_NAME_OWNERS.get(name), owner)
        # R4/R6: import rules over every anjirlib module, plus controls that the checker flags each form.
        root = os.path.dirname(os.path.abspath(anjir.__file__))
        for base, _dirs, files in os.walk(os.path.join(root, "anjirlib")):
            for fname in sorted(f for f in files if f.endswith(".py")):
                path = os.path.join(base, fname)
                rel = os.path.relpath(path, root)
                with open(path) as f:
                    self.assertEqual(_layering_violations(f.read(), rel), [], rel)
        for source, rel, want in (("import anjir\n", "anjirlib/cli/main.py",
                                  ["anjirlib/cli/main.py: imports anjir"]),
                                 ("import anjirlib.cli.main\n", "anjirlib/core/db.py",
                                  ["anjirlib/core/db.py: core or api imports the cli package"]),
                                 ("from anjirlib.core.adapters import ADAPTERS\n", "anjirlib/cli/main.py",
                                  ["anjirlib/cli/main.py: from-import anjirlib.core.adapters ('ADAPTERS',)"]),
                                 ("import anjirlib.core.db\n", "anjirlib/cli/render.py",
                                  ["anjirlib/cli/render.py: render imports anjirlib.core.db"]),
                                 ("import anjirlib.core.adapters as adapters\n", "anjirlib/cli/main.py",
                                  ["anjirlib/cli/main.py: module-level name adapters"]),
                                 ("from ..cli import main\n", "anjirlib/core/db.py",
                                  ["anjirlib/core/db.py: core or api imports the cli package"]),
                                 ("from anjirlib import cli, core\n", "anjirlib/core/db.py",
                                  ["anjirlib/core/db.py: core or api imports the cli package"]),
                                 ("X = adapters_module.ADAPTERS\n", "anjirlib/cli/main.py",
                                  ["anjirlib/cli/main.py: module-level collaborator capture"]),
                                 ("def f(x=db.connect):\n    pass\n", "anjirlib/cli/main.py",
                                  ["anjirlib/cli/main.py: default-argument collaborator capture"]),
                                 ("import anjirlib\n", "anjirlib/core/db.py", [])):
            self.assertEqual(_layering_violations(source, rel), want, (source, rel))
        # R5: the stored bindings, with their exact failure messages.
        self.assertEqual(cli_main._entry_file, os.path.abspath(anjir.__file__))
        self.assertIs(cli_main._doctor_callback, anjir.doctor)
        with mock.patch.object(cli_main, "_entry_file", None), self.assertRaises(RuntimeError) as cm:
            cli_main.version()
        self.assertEqual(str(cm.exception), "anjirlib.cli.main: entry file not bound; import anjir first")
        with mock.patch.object(cli_main, "_doctor_callback", None), self.assertRaises(RuntimeError) as cm:
            cli_main._doctor(None, "")
        self.assertEqual(str(cm.exception), "anjirlib.cli.main: doctor not bound; import anjir first")
        # R5: the doctor arm of main reaches the stored callback (no other test runs `main(["doctor"])`).
        spy = mock.Mock(return_value=(["ok spy"], 0))
        out = io.StringIO()
        with mock.patch.object(cli_main, "_doctor_callback", spy), contextlib.redirect_stdout(out):
            rc = anjir.main(["doctor", "--session", "zz"])
        self.assertEqual((rc, out.getvalue()), (0, "ok spy\n"))
        (_conn, cwd_arg), kwargs = spy.call_args
        self.assertEqual(cwd_arg, os.getcwd())
        self.assertEqual(kwargs, {"session": "zz", "readonly": False})
        # R1 body rule: the doctor group reads HOOK_MARK through cli_main.
        with open(anjir.__file__) as f:
            facade = ast.parse(f.read())
        warn = next(n for n in facade.body if isinstance(n, ast.FunctionDef) and n.name == "_old_form_gate_hook_warn")
        self.assertFalse([n for n in ast.walk(warn) if isinstance(n, ast.Name) and n.id == "HOOK_MARK"])
        self.assertTrue([n for n in ast.walk(warn) if isinstance(n, ast.Attribute) and n.attr == "HOOK_MARK"
                         and isinstance(n.value, ast.Name) and n.value.id == "cli_main"])


if __name__ == "__main__":
    unittest.main()


CLOCK = 1790000000.0


class TestCliAgeDefaults(Base):
    """R3.1 Task 2 (AC2, m2): the default `anjir status` text is unchanged by the new status fields. The CLI
    passes no age filter, renders no project map and no actor id, and keeps old dead rows and old messages."""

    T = CLOCK

    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.fake = Fake(model="live-model")
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, native, last_seen in (("keeper", "sid", 100.0), ("olddead", "od-1", 50.0)):
            self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                              " model_source, last_seen) VALUES(?,?,?,NULL,'/w','p',NULL,NULL,?)",
                              (name, "claude", native, last_seen))
        self.fake.dead.add("od-1")
        self.conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions,"
                          " created_at, hops_auto) VALUES('c1','p',0,6,1,?,0)", (CLOCK - 86400,))
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                          " updated_at, expects_reply) VALUES('m-old','keeper','c1','olddead','old body','sent',?,?,1)",
                          (CLOCK - 86400, CLOCK - 86400))
        patcher = mock.patch.object(sessions_module, "project_id", lambda cwd: "p")
        patcher.start()
        self.addCleanup(patcher.stop)

    def tearDown(self):
        os.environ.pop("ANJIR_DB", None)
        super().tearDown()

    def test_r31_cli_status_renders_no_new_fields_and_keeps_old_rows(self):
        with mock.patch.object(anjir.time, "time", return_value=CLOCK):
            text = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        self.assertIn("  olddead              claude dead  model=? (?) project=p", text)
        self.assertIn("m-old", text)
        for absent in ("actor_id", "projects=", "hidden_dead_old", "label="):
            self.assertNotIn(absent, text)
        line = [l for l in text.splitlines() if l.lstrip().startswith("keeper ")][0]
        self.assertEqual(line, "  keeper               claude alive model=live-model (live) project=p")

    def test_r31_cli_read_model_rows_carry_no_metadata_keys(self):
        """The CLI's own read model keeps the ten display keys: the new side maps stay out of the shared rows."""
        data = views.status_data(self.conn, proj="p", conv=None, all_projects=True, all_sessions=False,
                                 adapters=self.ad, roster=config.effective(self.conn, "p")["seats"],
                                 actors=config.effective(self.conn, "p")["actors"], roster_warning=None)
        self.assertEqual(set(data["sessions"][0]),
                         {"name", "seat", "actor", "nickname", "position", "harness", "alive", "model",
                          "model_source", "project_id"})
        self.assertEqual(set(data), {"roster_warning", "sessions", "hidden_dead_auto", "handover", "conversations",
                                     "now", "needs_attention", "open_verdicts", "unanswered", "undelivered_events"})

    def test_r31_cli_status_subprocess_still_shows_the_old_rows(self):
        """A real `anjir status` run renders neither `actor_id` nor the project map, and keeps both old rows."""
        env = {**os.environ, "ANJIR_DB": self.db}
        r = subprocess.run([sys.executable, anjir.__file__, "status", "--all-projects", "--all-sessions"],
                           capture_output=True, text=True, cwd=self.tmp.name, env=env,
                           stdin=subprocess.DEVNULL)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("olddead", r.stdout)
        self.assertIn("old body", r.stdout)
        self.assertIn("project=p", r.stdout)
        for absent in ("actor_id", "hidden_dead_old", "label="):
            self.assertNotIn(absent, r.stdout)


class TestCliInboxDefaults(Base):
    """R3.1 Task 3 (AC2/AC4, m2): the default CLI inbox and standup text is unchanged by the inbox age filter
    and the party kinds. The CLI passes no `older_than_days`, renders no `hidden_old` and no kind, and keeps
    old eligible messages and old pending verdict requests."""

    T = CLOCK

    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.fake = Fake(model="live-model")
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name in ("keeper", "olddead"):
            self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                              " model_source, last_seen) VALUES(?,? ,? ,NULL,'/w','p',NULL,NULL,?)",
                              (name, "claude", "n-" + name, CLOCK - 40 * 86400))
        self.conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions,"
                          " created_at, hops_auto) VALUES('c1','p',0,6,1,?,0)", (CLOCK - 40 * 86400,))
        for msg_id, body, asks in (("m-old", "old body", 0), ("m-verdict", "old verdict question", 1)):
            self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                              " updated_at, expects_reply, asks_verdict) VALUES(?,'keeper','c1','olddead',?,"
                              " 'sent',?,?,1,?)", (msg_id, body, CLOCK - 40 * 86400, CLOCK - 40 * 86400, asks))
        patcher = mock.patch.object(sessions_module, "project_id", lambda cwd: "p")
        patcher.start()
        self.addCleanup(patcher.stop)

    def tearDown(self):
        os.environ.pop("ANJIR_DB", None)
        super().tearDown()

    def test_r31_cli_status_renders_no_inbox_metadata_and_keeps_the_old_rows(self):
        with mock.patch.object(anjir.time, "time", return_value=CLOCK):
            text = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        self.assertIn("  c1 m-old olddead->keeper stale 57600m :: 'old body'", text)
        self.assertIn("  c1 m-verdict olddead->keeper verdict pending (stale) 57600m", text)
        for absent in ("hidden_old", "sender_kind", "recipient_kind", "seat=", "session="):
            self.assertNotIn(absent, text)

    def test_r31_cli_inbox_command_is_unchanged(self):
        env = {**os.environ, "ANJIR_DB": self.db, "CLAUDE_CODE_SESSION_ID": "n-keeper"}
        r = subprocess.run([sys.executable, anjir.__file__, "status", "--inbox"], capture_output=True, text=True,
                           cwd=self.tmp.name, env=env, stdin=subprocess.DEVNULL)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("INBOX keeper", r.stdout)
        self.assertIn("VERDICT REQUESTED", r.stdout)
        for absent in ("hidden_old", "sender_kind", "recipient_kind"):
            self.assertNotIn(absent, r.stdout)

    def test_r31_cli_standup_is_unchanged(self):
        with mock.patch.object(anjir.time, "time", return_value=CLOCK):
            text = anjir.standup_text(self.conn, since="90d", cwd="/w", adapters=self.ad, now=CLOCK)
        self.assertIn("m-old", text)
        self.assertIn("m-verdict", text)
        for absent in ("hidden_old", "sender_kind", "recipient_kind"):
            self.assertNotIn(absent, text)
