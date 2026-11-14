"""PI1 tests: Pi registration, the CLI `--harness pi` arm, caller_session, register_operation_data."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
import anjirlib.cli.main as cli_main
import anjirlib.core.sessions as sessions
import anjirlib.core.occupancy as occupancy
import anjirlib.core.db as db
import anjirlib.core.protocol as protocol
from anjirlib.core import adapters
from anjirlib.core import envelope as core_envelope
from anjirlib.core import identity
from anjirlib.core import views
from test_pi_adapter import _PiInjector  # Task 1's acking socket reader (test_p04/test_p15 shape)


class _FakePi(Fake):
    """The `Fake` double plus the adapter duty a Pi session row needs (`log_path`)."""

    @staticmethod
    def log_path(s):
        return os.path.join(os.environ["ANJIR_PI_HOME"], "pi", s["native_id"], "events.jsonl")


class PiRegBase(Base):
    def setUp(self):
        super().setUp()
        # PX8 §14/AC14: the run area inside a seat, a byte-checked TMPDIR fixture outside one; never /tmp. The
        # root is still short enough for `test_p13_views`'s socket, and cleanup removes only this fixture's child.
        self.root = fixture_root(self, "pi-register")
        os.environ["ANJIR_PI_HOME"] = self.root
        self.addCleanup(os.environ.pop, "ANJIR_PI_HOME", None)
        # `PI_SESSION_ID` is not yet in `protocol.HARNESS_ENV_MARKERS` (Task 4 appends it), so the
        # shared isolation wrapper does not clear it; clear it here so a Pi-hosted test run cannot
        # leak its own identity into these subtests (recorded in `.devrun/pi1/plan-ambiguities.md`).
        saved_pid = os.environ.pop("PI_SESSION_ID", None)
        if saved_pid is not None:
            self.addCleanup(os.environ.__setitem__, "PI_SESSION_ID", saved_pid)
        self.fake = _FakePi()
        self.ad = {"claude": self.fake, "codex": self.fake, "pi": self.fake}
        # A fixture-specific native id keeps this fixture's owned `pi/<nid>` subtree distinct inside one shared
        # run area (spec §14); the derived handle prefix `pi-01a13de1` is unchanged.
        self.nid = "01a13de1-0b13-7326-8174-d64fcd10179f"
        self._owned = set()

    def owned_dir(self, nid=None):
        """This fixture's own `pi/<nid>` subtree, cleaned up per owned child only (never the run area)."""
        nid = nid or self.nid
        if nid not in self._owned:
            self._owned.add(nid)
            fixture_child(self, self.root, "pi", nid)
        return os.path.join(self.root, "pi", nid)

    def roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        seed_config(self.conn, text)

    def facts(self, nid=None, model="prov/mid", **over):
        """The extension-published facts the real `Pi.current_model` reads. `**over` lets a liveness
        subtest publish a live child's pid, an idle state or a bound endpoint (Task 5)."""
        d = self.owned_dir(nid)
        os.makedirs(d, exist_ok=True)
        data = {"schema": 1, "session_id": nid or self.nid, "pid": os.getpid(),
                "model": model, "idle": True, "endpoint": os.path.join(d, "anjir.sock")}
        data.update(over)
        with open(os.path.join(d, "facts.json"), "w") as f:
            json.dump(data, f)

    def events(self, *objs):
        """Append extension records to this session's `events.jsonl` (the Task 1 `PiBase.events` shape)."""
        with open(os.path.join(self.owned_dir(), "events.jsonl"), "a") as f:
            for o in objs:
                f.write(json.dumps(o) + "\n")

    def run_main(self, argv, body="", env=None):
        """The `run_main` shape: in-process `anjir.main` with a patched StringIO stdin and captured
        stdout/stderr; the fixture project `p` is pinned like the other CLI fixtures. All three harness
        identity markers are cleared from the inherited environment (the plan's `support.py` shape
        clears only the two the code read before PI1; `PI_SESSION_ID` must not leak from a Pi-hosted
        test run — recorded in `.devrun/pi1/plan-ambiguities.md`), then `env` sets the ones the subtest
        wants."""
        e = {k: v for k, v in os.environ.items()
             if k not in ("CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID", "PI_SESSION_ID")}
        e.update(env or {})
        out, err = io.StringIO(), io.StringIO()
        stdin = io.StringIO(body)
        with mock.patch.dict(os.environ, e, clear=True), \
             mock.patch.object(sys, "stdin", stdin), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err), in_project_p():
            rc = anjir.main(argv)
        return rc, out.getvalue(), err.getvalue(), stdin


class TestPiRegister(PiRegBase):
    def test_p09_register_binding(self):
        s = self.nid
        self.facts()  # the extension's model the real `Pi.current_model` reads
        # no name: pi-<id8>, the row fields, and never a seat
        with in_project_p():
            got = sessions.register_pi(self.conn, s, "/w", adapters=self.ad)
        self.assertEqual(got, "pi-01a13de1")
        row = self.conn.execute("SELECT * FROM sessions WHERE name=?", (got,)).fetchone()
        self.assertEqual((row["harness"], row["native_id"], row["socket"], row["model_source"]),
                         ("pi", s, None, "extension"))
        self.assertEqual(row["last_model"], "prov/mid")  # the model comes from the facts, source extension
        self.assertEqual(row["cwd"], "/w")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM occupancies WHERE harness='pi'").fetchone()[0], 0)
        # re-registration reuses the bound handle (same name, no -2 suffix)
        with in_project_p():
            again = sessions.register_pi(self.conn, s, "/w", adapters=self.ad)
        self.assertEqual(again, got)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM sessions WHERE harness='pi'").fetchone()[0], 1)
        # collision: a second id sharing the first 8 hex chars gains the -2 suffix
        s2 = "01a13de1-ffff-0000-0000-000000000000"
        with in_project_p():
            got2 = sessions.register_pi(self.conn, s2, "/w", adapters=self.ad)
        self.assertEqual(got2, "pi-01a13de1-2")
        # a live-name collision refuses through the fake adapters (the bind's liveness check)
        anjir.upsert_session(self.conn, "taken", "claude", "oldclaude", None, "/w", None, "t", adapters=self.ad)
        with in_project_p():
            with self.assertRaises(anjir.AnjirError) as cmc:
                sessions.register_pi(self.conn, "99999999-0000-0000-0000-000000000000", "/w",
                                     name="taken", adapters=self.ad)
        self.assertIn("bound to a live session", str(cmc.exception))
        # a non-seat name with no actor is the handle itself (validate_new_handle passes)
        s7 = "77777777-0000-0000-0000-000000000000"
        with in_project_p():
            got7 = sessions.register_pi(self.conn, s7, "/w", name="freshname", adapters=self.ad)
        self.assertEqual(got7, "freshname")
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id=?", (s7,)).fetchone()[0],
                         "freshname")
        # with a seat name: keep the handle and start the occupancy in the same transaction
        self.roster('[seats.pm]\nnickname="PM"\nposition="PM"\nactors=["a1"]\n\n'
                    '[actors.a1]\nname="A One"\nmodel="gpt-6-luna"\n')
        s3 = "bbbbbbbb-1111-2222-3333-444444444444"
        with in_project_p():
            got3 = sessions.register_pi(self.conn, s3, "/w", name="pm", actor="a1", adapters=self.ad)
        self.assertEqual(got3, "pi-bbbbbbbb")
        occ = self.conn.execute("SELECT * FROM occupancies WHERE harness='pi' AND native_id=? AND state='active'",
                                (s3,)).fetchone()
        self.assertIsNotNone(occ)
        self.assertEqual((occ["seat"], occ["project_id"], occ["started_by"]), ("project-manager", "p", "register"))
        # a later non-seat NAME releases that occupancy (release=True) and becomes the handle
        with in_project_p():
            moved = sessions.register_pi(self.conn, s3, "/w", name="moved", adapters=self.ad)
        self.assertEqual(moved, "moved")
        self.assertEqual(self.conn.execute("SELECT state FROM occupancies WHERE native_id=?", (s3,)).fetchone()[0],
                         "ended")
        # a no-name re-registration keeps the runtime's occupancy (release stays False)
        s6 = "66666666-0000-0000-0000-000000000000"
        with in_project_p():
            sessions.register_pi(self.conn, s6, "/w", name="pm", actor="a1", adapters=self.ad)
        with in_project_p():
            sessions.register_pi(self.conn, s6, "/w", adapters=self.ad)
        self.assertEqual(self.conn.execute("SELECT state FROM occupancies WHERE native_id=?", (s6,)).fetchone()[0],
                         "active")
        # a refused actor rolls the whole bind back (bind + occupy are one transaction)
        s4 = "cccccccc-1111-2222-3333-444444444444"
        with in_project_p():
            with self.assertRaises(anjir.AnjirError) as cm:
                sessions.register_pi(self.conn, s4, "/w", name="pm", actor="ghost", adapters=self.ad)
        self.assertEqual(cm.exception.code, 2)
        self.assertIsNone(sessions.session_by_native(self.conn, "pi", s4))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM occupancies WHERE native_id=?",
                                           (s4,)).fetchone()[0], 0)
        # --actor on a non-seat name is exit 2 `--actor needs a seat` (exact message)
        with in_project_p():
            with self.assertRaises(anjir.AnjirError) as cm2:
                sessions.register_pi(self.conn, "dddddddd-0000-0000-0000-000000000000", "/w",
                                     name="notaseat", actor="x", adapters=self.ad)
        self.assertEqual(cm2.exception.code, 2)
        self.assertEqual(str(cm2.exception), "--actor needs a seat")
        # the CLI row shape: `anjir register --harness pi` with PI_SESSION_ID
        rc, out, err, stdin = self.run_main(["register", "--harness", "pi"], env={"PI_SESSION_ID": self.nid})
        self.assertEqual(rc, 0, err)
        self.assertEqual(out.strip(), "pi-01a13de1")
        self.assertEqual(stdin.tell(), 0)
        cli_row = self.conn.execute("SELECT * FROM sessions WHERE harness='pi' AND native_id=?",
                                    (self.nid,)).fetchone()
        self.assertEqual((cli_row["socket"], cli_row["model_source"]), (None, "extension"))
        # handle_for's three base forms, called directly (the changed base line)
        self.assertEqual(sessions.handle_for(self.conn, "claude", "aaaa1111-2222-3333"),
                         "claude-aaaa1111")
        self.assertEqual(sessions.handle_for(self.conn, "codex", "0123456789abcdef"),
                         "codex-456789abcdef")
        # the socket-bound /clear reuse still returns the bound name
        anjir.upsert_session(self.conn, "claude-socks", "claude", "socks", "/s", "/w", None, "t",
                             adapters=self.ad)
        self.assertEqual(sessions.handle_for(self.conn, "claude", "newsid", "/s"), "claude-socks")
        # register_operation_data's Pi arm: the seven-field projection asserts harness only
        s5 = "eeeeeeee-0000-0000-0000-000000000000"
        with in_project_p():
            proj = sessions.register_operation_data(self.conn, {"principal": "session", "harness": "pi",
                                                                "native_id": s5}, "/w")
        self.assertEqual(set(proj), set(sessions.SESSION_ROW_FIELDS))
        self.assertEqual(proj["harness"], "pi")
        self.assertEqual(proj["project_id"], "p")
        self.assertIsNone(sessions.session_by_native(self.conn, "pi", s5)["socket"])
        # a named Pi register operation keeps the name and its cwd project
        with in_project_p():
            named = sessions.register_operation_data(self.conn, {"principal": "session", "harness": "pi",
                                                                 "native_id": "12341234-0000-0000-0000-000000000000"},
                                                     "/w", name="opname")
        self.assertEqual(named["name"], "opname")
        self.assertEqual(named["project_id"], "p")
        # the Claude arm still works (a named register keeps the socket it was given)
        with in_project_p():
            cproj = sessions.register_operation_data(self.conn, {"principal": "session", "harness": "claude",
                                                                 "native_id": "csid"}, "/w", socket="/sock")
        self.assertEqual(cproj["name"], "claude-csid")
        self.assertEqual(cproj["project_id"], "p")
        self.assertEqual(self.conn.execute("SELECT socket FROM sessions WHERE name='claude-csid'").fetchone()[0],
                         "/sock")
        # a named Claude register keeps the explicit name and cwd
        with in_project_p():
            cnamed = sessions.register_operation_data(self.conn, {"principal": "session", "harness": "claude",
                                                                  "native_id": "csid3"}, "/w",
                                                      name="opname2")
        self.assertEqual(cnamed["name"], "opname2")
        self.assertEqual(cnamed["project_id"], "p")
        # a Codex identity still raises the existing Codex ValueError (exact message)
        with self.assertRaises(ValueError) as cm3:
            sessions.register_operation_data(self.conn, {"principal": "session", "harness": "codex",
                                                         "native_id": "t1"}, "/w")
        self.assertEqual(str(cm3.exception),
                         "register: Codex sessions register with `anjir name` or the codex-stop hook")
        # an unsupported harness still raises (exact message); a Claude identity is accepted
        with self.assertRaises(ValueError) as cm4:
            sessions.register_operation_data(self.conn, {"principal": "session", "harness": "x",
                                                         "native_id": "n"}, "/w")
        self.assertEqual(str(cm4.exception), "register: unsupported harness 'x'")
        with self.assertRaises(ValueError) as cm5:
            sessions.register_operation_data(self.conn, {"principal": "user", "harness": "pi",
                                                         "native_id": "n"}, "/w")
        self.assertEqual(str(cm5.exception), "register: only a session principal can register")
        with self.assertRaises(ValueError) as cm6:
            sessions.register_operation_data(self.conn, {"principal": "session", "harness": "pi",
                                                         "native_id": ""}, "/w")
        self.assertEqual(str(cm6.exception), "register: a string native_id is required")
        # the defensive post-check: a register that records no row raises with the name named
        with mock.patch.object(sessions, "session_rows", return_value=[]), in_project_p():
            with self.assertRaises(ValueError) as cm7:
                sessions.register_operation_data(self.conn, {"principal": "session", "harness": "pi",
                                                             "native_id": "defensive-id"}, "/w")
        self.assertEqual(str(cm7.exception),
                         "register: session 'pi-defensiv' was not recorded")
        # the model is read through the real `Pi.current_model` with exactly this dict
        with mock.patch.object(sessions.adapters_module.Pi, "current_model",
                               return_value="spy-model") as model_spy, in_project_p():
            s8 = "88888888-0000-0000-0000-000000000000"
            sessions.register_pi(self.conn, s8, "/w", adapters=self.ad)
        model_spy.assert_called_once_with({"native_id": s8, "socket": None, "cwd": "/w"})

    def test_p10_bind_flows_through_on_bind(self):
        calls = []
        real = occupancy.on_bind

        def spy(conn, replaced, new_row):
            calls.append((conn.in_transaction,
                          new_row["harness"] if new_row is not None else None,
                          [r["harness"] for r in (replaced or [])]))
            return real(conn, replaced, new_row)

        with mock.patch.object(occupancy, "on_bind", spy), in_project_p():
            sessions.register_pi(self.conn, self.nid, "/w", adapters=self.ad)
        self.assertEqual(len(calls), 1)
        self.assertTrue(calls[0][0])  # inside the bind transaction
        self.assertEqual(calls[0][1], "pi")
        self.roster('[seats.pm]\nnickname="PM"\nposition="PM"\nactors=["a1"]\n\n'
                    '[actors.a1]\nname="A One"\nmodel="gpt-6-luna"\n')
        with mock.patch.object(occupancy, "on_bind", spy), in_project_p():
            sessions.register_pi(self.conn, "bbbbbbbb-0000-0000-0000-000000000000", "/w",
                                 name="pm", actor="a1", adapters=self.ad)
        self.assertEqual(len(calls), 2)
        self.assertTrue(calls[1][0])
        self.assertEqual(calls[1][1], "pi")
        # caller_session's Pi arm
        with mock.patch.dict(os.environ, {"PI_SESSION_ID": self.nid}):
            row = sessions.caller_session(self.conn)
        self.assertEqual(row["harness"], "pi")
        with mock.patch.dict(os.environ, {"PI_SESSION_ID": "nope"}):
            with self.assertRaises(anjir.AnjirError) as cm:
                sessions.caller_session(self.conn)
        self.assertEqual(cm.exception.code, 2)
        self.assertEqual(str(cm.exception),
                         "calling session is not registered; run `anjir register --name NAME`")
        # a registered Claude session still wins over an inherited PI_SESSION_ID
        anjir.upsert_session(self.conn, "claude-zz", "claude", "csid", None, "/w", None, "t", adapters=self.ad)
        with mock.patch.dict(os.environ, {"PI_SESSION_ID": self.nid, "CLAUDE_CODE_SESSION_ID": "csid"}):
            row2 = sessions.caller_session(self.conn)
        self.assertEqual(row2["harness"], "claude")
        # the marker guards: with a Pi id only, the Claude lookup is skipped entirely (never
        # `session_by_native(conn, "claude", None)`), and with a Claude id only the Pi arm is skipped
        calls = []
        real_sbn = sessions.session_by_native

        def sbn_spy(conn, harness, native):
            calls.append((harness, native))
            return real_sbn(conn, harness, native)

        with mock.patch.object(sessions, "session_by_native", sbn_spy), \
             mock.patch.dict(os.environ, {"PI_SESSION_ID": self.nid}):
            sessions.caller_session(self.conn)
        # the Claude lookup is guarded: only the Pi lookup ran
        self.assertEqual([c for c in calls if c[0] == "pi"], [("pi", self.nid)])
        self.assertEqual([c for c in calls if c[0] == "claude" and c[1] is None], [])
        calls.clear()
        with mock.patch.object(sessions, "session_by_native", sbn_spy), \
             mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "csid"}):
            sessions.caller_session(self.conn)
        self.assertEqual([c for c in calls if c[0] == "pi" and c[1] is None], [])
        # with an unregistered Claude id and no PI_SESSION_ID, the Pi arm is guarded off
        # (never `session_by_native(conn, "pi", None)`)
        calls.clear()
        with mock.patch.object(sessions, "session_by_native", sbn_spy), \
             mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "unregistered"}):
            with self.assertRaises(anjir.AnjirError):
                sessions.caller_session(self.conn)
        self.assertEqual([c for c in calls if c[0] == "pi"], [])

    def test_p11_identity_paths(self):
        # registration precedence: --harness pi is decided first, before any Claude env or stdin read
        rc, out, err, stdin = self.run_main(
            ["register", "--harness", "pi"],
            env={"PI_SESSION_ID": "pi-cli-1", "CLAUDE_CODE_SESSION_ID": "claude-cli-1"})
        self.assertEqual(rc, 0, err)
        self.assertIsNotNone(sessions.session_by_native(self.conn, "pi", "pi-cli-1"))
        self.assertIsNone(sessions.session_by_native(self.conn, "claude", "claude-cli-1"))
        self.assertEqual(stdin.tell(), 0)  # no stdin read with the flag
        # without the flag, CLAUDE_CODE_SESSION_ID wins over PI_SESSION_ID
        rc, out, err, _ = self.run_main(
            ["register"], env={"CLAUDE_CODE_SESSION_ID": "claude-cli-2", "PI_SESSION_ID": "pi-cli-2"})
        self.assertEqual(rc, 0, err)
        self.assertIsNotNone(sessions.session_by_native(self.conn, "claude", "claude-cli-2"))
        self.assertIsNone(sessions.session_by_native(self.conn, "pi", "pi-cli-2"))
        # without the flag, no Claude marker and PI_SESSION_ID set -> a Pi row
        rc, out, err, _ = self.run_main(["register"], env={"PI_SESSION_ID": "pi-cli-3"})
        self.assertEqual(rc, 0, err)
        self.assertIsNotNone(sessions.session_by_native(self.conn, "pi", "pi-cli-3"))
        # no Codex register path: only CODEX_THREAD_ID -> the Claude-arm AnjirError, returned not raised
        rc, out, err, _ = self.run_main(["register"], env={"CODEX_THREAD_ID": "t1"})
        self.assertEqual(rc, 2)
        # the stdin case: the flag is decided before any stdin read; the payload stays unread
        stdin = io.StringIO('{"session_id": "c1"}')
        out, err = io.StringIO(), io.StringIO()
        env = {k: v for k, v in os.environ.items()
               if k not in ("CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID", "PI_SESSION_ID")}
        env["PI_SESSION_ID"] = "pi-cli-5"
        with mock.patch.dict(os.environ, env, clear=True), mock.patch.object(sys, "stdin", stdin), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err), in_project_p():
            rc = anjir.main(["register", "--harness", "pi"])
            self.assertEqual(stdin.tell(), 0)
            self.assertEqual(stdin.read(), '{"session_id": "c1"}')
        self.assertEqual(rc, 0, err.getvalue())
        self.assertIsNotNone(sessions.session_by_native(self.conn, "pi", "pi-cli-5"))

        # --- Task 4: the identity subtests (AC12) ---
        # a registered Pi session resolves from PI_SESSION_ID in every identity path
        self.facts()  # the extension-published model the real `Pi.current_model` reads
        with in_project_p():
            handle = sessions.register_pi(self.conn, self.nid, "/w", adapters=self.ad)
        env = {"PI_SESSION_ID": self.nid}
        self.assertEqual(identity.from_env(self.conn, env),
                         {"principal": "session", "harness": "pi", "native_id": self.nid, "name": handle})
        with mock.patch.dict(os.environ, env):
            row = sessions.caller_session(self.conn)
        self.assertEqual((row["harness"], row["name"]), ("pi", handle))
        self.assertEqual(sessions._caller_row(self.conn, env)["harness"], "pi")
        with mock.patch.dict(os.environ, env):
            self.assertEqual(sessions._caller_name(self.conn), handle)
        # an unregistered Pi id: the explicit Pi arm (name None) and the same not-registered error
        self.assertEqual(identity.from_env(self.conn, {"PI_SESSION_ID": "unregistered-pi"}),
                         {"principal": "session", "harness": "pi", "native_id": "unregistered-pi", "name": None})
        # the other unregistered fallback arms and the plain-terminal result (the from_env arms Task 4 changed)
        self.assertEqual(identity.from_env(self.conn, {"CODEX_THREAD_ID": "t-x"}),
                         {"principal": "session", "harness": "codex", "native_id": "t-x", "name": None})
        self.assertEqual(identity.from_env(self.conn, {"CLAUDE_CODE_SESSION_ID": "c-x"}),
                         {"principal": "session", "harness": "claude", "native_id": "c-x", "name": None})
        self.assertEqual(identity.from_env(self.conn, {}), {"principal": "terminal"})
        with mock.patch.dict(os.environ, {"PI_SESSION_ID": "unregistered-pi"}):
            with self.assertRaises(anjir.AnjirError) as cmun:
                sessions._caller_name(self.conn)
        self.assertEqual(cmun.exception.code, 2)
        self.assertIn("not registered", str(cmun.exception))
        # whoami prints the Pi session; the seat/address/actor lines keep SO's whoami_data shape
        out = cli_main.whoami(self.conn, env)
        self.assertEqual(out.splitlines()[0], f"{handle} pi model=prov/mid")
        self.assertIn(f"no seat: name {handle} is not in the effective configuration", out)
        # the identity order is Codex, then Claude, then Pi in every path
        with in_project_p():
            anjir.upsert_session(self.conn, "cx", "codex", "t1", None, "/w", None, "t", adapters=self.ad)
            anjir.upsert_session(self.conn, "cl", "claude", "csid", None, "/w", None, "t", adapters=self.ad)
        both = {"CODEX_THREAD_ID": "t1", "CLAUDE_CODE_SESSION_ID": "csid", "PI_SESSION_ID": self.nid}
        self.assertEqual(identity.from_env(self.conn, both)["harness"], "codex")
        self.assertEqual(sessions._caller_row(self.conn, both)["harness"], "codex")
        with mock.patch.dict(os.environ, both):
            self.assertEqual(sessions._caller_name(self.conn), "cx")
        self.assertTrue(cli_main.whoami(self.conn, both).splitlines()[0].startswith("cx codex "))
        cp = {"CLAUDE_CODE_SESSION_ID": "csid", "PI_SESSION_ID": self.nid}
        self.assertEqual(identity.from_env(self.conn, cp)["harness"], "claude")
        self.assertEqual(sessions._caller_row(self.conn, cp)["harness"], "claude")
        with mock.patch.dict(os.environ, cp):
            self.assertEqual(sessions._caller_name(self.conn), "cl")
        self.assertTrue(cli_main.whoami(self.conn, cp).splitlines()[0].startswith("cl claude "))
        # Pi alone still resolves Pi in each path
        self.assertEqual(identity.from_env(self.conn, env)["harness"], "pi")
        self.assertEqual(sessions._caller_row(self.conn, env)["harness"], "pi")
        with mock.patch.dict(os.environ, env):
            self.assertEqual(sessions._caller_name(self.conn), handle)
        self.assertTrue(cli_main.whoami(self.conn, env).splitlines()[0].startswith(f"{handle} pi "))
        # FP5: the `_caller_ident` fallback gains the Pi arm (an unregistered Pi session), so `anjir wrap`
        # attributes it natively instead of the no-session error; the guard message names Pi too
        self.assertEqual(cli_main._caller_ident(self.conn, {"PI_SESSION_ID": "unregistered-pi"}),
                         ("unregistered-pi", "pi", "unregistered-pi"))
        rc, out, err, _ = self.run_main(["wrap", "--title", "t"], body="b", env={"PI_SESSION_ID": "unregistered-pi"})
        self.assertEqual(rc, 0, err)
        self.assertNotIn("wrap runs inside", err)
        rc, out, err, _ = self.run_main(["wrap", "--title", "t"], body="b", env={})
        self.assertEqual(rc, 2)
        self.assertIn("wrap runs inside a Claude Code or Codex session", err)
        self.assertIn("Pi session", err)

    def test_p13_views(self):
        """AC14: a Pi session renders through the real adapter in status/roster/log; unreadable facts render
        `alive=?` (never `dead`); an unknown harness still renders `?` with no crash."""
        # (a) a live Pi session: a real child process + an accepting socket, real facts on disk
        child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)"])
        self.addCleanup(lambda: (child.terminate(), child.wait(timeout=10)))
        endpoint = os.path.join(self.owned_dir(), "anjir.sock")
        os.makedirs(os.path.dirname(endpoint), exist_ok=True)
        # PX8 §14/AC14: a fixture bind failure is a test failure, never a platform exemption.
        inj = _PiInjector(fixture_socket(endpoint))
        self.addCleanup(inj.close)
        self.facts(pid=child.pid, endpoint=inj.path, model="prov/mid", idle=False)
        ad = {**self.ad, "pi": adapters.Pi}  # pr-1 finding 12: the real adapter reads facts and liveness
        with in_project_p():
            handle = sessions.register_pi(self.conn, self.nid, "/w", adapters=ad)
        proj_patch = mock.patch.object(sessions, "project_id", return_value="p")
        proj_patch.start()
        self.addCleanup(proj_patch.stop)
        # status renders the Pi line with its model and alive state
        out = cli_main.status_text(self.conn, cwd="/w", adapters=ad)
        line = next(l for l in out.splitlines() if l.strip().startswith(handle))
        self.assertEqual(line.split()[1], "pi")
        self.assertEqual(line.split()[2], "alive")  # the render.status alive column
        self.assertIn("model=prov/mid", line)
        # (b) log shows the delivery states: send through the real adapter, then record the transitions
        with in_project_p():
            anjir.upsert_session(self.conn, "sender", "claude", "sender-sid", None, "/w", None, "t", adapters=ad)
            self.conn.execute("UPDATE sessions SET project_id='p'")
            anjir.open_conversation(self.conn, "c1", "p", max_hops=12)
            mid, results = anjir.send(self.conn, "c1", "sender", [handle], "question", adapters=ad)
        self.assertEqual(results, {handle: "sent"})
        self.assertEqual([o["id"] for o in inj.wait_for(1)], [mid])
        h = core_envelope.envelope_header("c1", mid)
        self.events({"event": "accepted", "header": h, "msg_id": mid, "at": "t"},
                    {"event": "injected", "header": h, "msg_id": mid, "at": "t"})
        log_out = cli_main.log_text(self.conn, "c1", adapters=ad)
        self.assertIn("busy", log_out)
        # (c) AC14: unreadable facts -> the Pi row renders the unknown `?` liveness (the views.py except
        # fallback), never `dead`
        with open(os.path.join(self.owned_dir(), "facts.json"), "wb") as f:
            f.write(b"\x00 not json")
        out = cli_main.status_text(self.conn, cwd="/w", adapters=ad)
        line = next(l for l in out.splitlines() if l.strip().startswith(handle))
        self.assertEqual(line.split()[2], "?")  # the alive column shows unknown, not dead
        self.assertNotIn("dead", line)
        # (d) an unknown-harness row still renders ? and does not crash (the existing guard, unchanged)
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id,"
                          " last_model, model_source, last_seen) VALUES('mystery','gemini','g-1',NULL,"
                          " '/w','p',NULL,NULL,0)")
        out = cli_main.status_text(self.conn, cwd="/w", adapters=ad)
        mystery = next(l for l in out.splitlines() if l.strip().startswith("mystery"))
        self.assertIn("gemini", mystery)
        self.assertIn("?", mystery)
        # (e) roster renders it through the seat view when the session holds a seat
        self.roster('[seats.pm]\nnickname="PM"\nposition="PM"\n')
        self.facts(pid=child.pid, endpoint=inj.path, model="prov/mid", idle=False)  # restore readable facts
        with in_project_p():
            sessions.register_pi(self.conn, self.nid, "/w", name="pm", adapters=ad)
        roster_out = cli_main.roster_text(self.conn, adapters=ad)
        pm_line = next(l for l in roster_out.splitlines() if l.split() and l.split()[0] == "project-manager")
        self.assertEqual(pm_line.split()[3], "pi")
        self.assertEqual(pm_line.split()[4], "alive")
        self.assertIn("prov/mid", pm_line)

    def test_p12_marker_and_default_name(self):
        # AC13 (Task 4 content): the Pi marker is in the tuple and a tty with it is not a plain user
        self.assertIn("PI_SESSION_ID", protocol.HARNESS_ENV_MARKERS)
        self.assertFalse(protocol.by_user_allowed(True, {"PI_SESSION_ID": "x"}))
        self.assertTrue(protocol.by_user_allowed(True, {}))
        # AC13 (Task 5): `_is_default_name` recognises the derived `pi-<id8>` form, not a look-alike user name
        nid = "01a13de1-0b13-7326-8174-d64fcd10179d"
        self.assertTrue(views._is_default_name({"name": "pi-01a13de1", "native_id": nid, "harness": "pi"}))
        # a user name that merely looks like the derived form (different native id) is refused
        self.assertFalse(views._is_default_name({"name": "pi-01a13dea", "native_id": nid, "harness": "pi"}))
        # the derived rule still holds for the existing harnesses
        self.assertTrue(views._is_default_name({"name": "claude-01a13de1", "native_id": nid, "harness": "claude"}))
        self.assertFalse(views._is_default_name({"name": "pi-deadbeef", "native_id": "zz", "harness": "pi"}))
        # AC13: `scripts/verify_frozen_items.py` still prints OK (the SO Task 13 t33 precedent)
        script = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                              "scripts", "verify_frozen_items.py")
        proc = subprocess.run([sys.executable, "-B", script], capture_output=True, text=True,
                              cwd=os.path.dirname(os.path.dirname(script)), timeout=10)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("OK", proc.stdout)


if __name__ == "__main__":
    unittest.main()
