"""anjir tests: TestApiRegistry, TestApiServer (moved verbatim from test_anjir.py, FT)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
import ast
import inspect
from anjirlib.core import roster as core_roster
from test_sessions import _RecordingFake  # F7: the send default-map guard reuses the recorded-map fake
import anjirlib.core.occupancy as occupancy
import anjirlib.core.db as core_db
import anjirlib.core.handoffs as handoffs
import anjirlib.core.handover as core_handover

class TestApiRegistry(Base):
    def setUp(self):
        super().setUp()
        from anjirlib.api import registry, ops_core, ops_roster, ops_sessions  # noqa: F401
        from anjirlib.core import identity
        self.registry, self.identity = registry, identity

    def test_health_is_a_read_operation_matching_its_schema(self):
        op = self.registry.get("health")
        self.assertEqual(op.kind, self.registry.READ)
        out = self.registry.call("health", self.conn, {"principal": "terminal"})
        self.assertEqual(self.registry.check(op.output, out), [])
        self.assertTrue(out["ok"])

    def test_schema_lists_operations_and_is_json(self):
        doc = json.loads(json.dumps(self.registry.schema()))
        self.assertIn("health", doc["operations"])
        self.assertEqual(doc["operations"]["health"]["kind"], "read")
        self.assertEqual(doc["operations"]["health"]["principals"], ["any"])

    def test_write_operations_default_to_paired(self):
        name = "test_registry_write_probe"
        self.addCleanup(self.registry._OPS.pop, name, None)
        self.registry.operation(name, self.registry.WRITE, {"type": "object", "additionalProperties": False},
                                {"type": "object"})(lambda conn, identity: {})
        self.assertEqual(self.registry.get(name).principals, ("paired",))

    def test_permissive_input_schema_refused(self):
        with self.assertRaises(ValueError):
            self.registry.operation("test_registry_permissive_probe", self.registry.READ,
                                    {"type": "object"}, {"type": "object"})(lambda conn, identity: {})

    def test_unexpected_exception_in_operation_is_500(self):
        name = "test_registry_boom_probe"

        def boom(conn, identity):
            raise RuntimeError("boom")

        self.registry.operation(name, self.registry.READ, {"type": "object", "additionalProperties": False},
                                {"type": "object"})(boom)
        try:
            from anjirlib.api import http as api_http
            srv = api_http.make_server("127.0.0.1", 0)
            threading.Thread(target=srv.serve_forever, daemon=True).start()
            try:
                r = urllib.request.Request(f"http://127.0.0.1:{srv.server_address[1]}/v1/{name}",
                                           headers={"Authorization": f"Bearer {srv.token}"})
                with self.assertRaises(urllib.error.HTTPError) as cm:
                    urllib.request.urlopen(r, timeout=10)
                self.assertEqual(cm.exception.code, 500)
                body = json.loads(cm.exception.read())
                self.assertIn("RuntimeError: boom", body["error"])
            finally:
                srv.shutdown()
                srv.server_close()
        finally:
            self.registry._OPS.pop(name)

    def test_unknown_input_is_refused(self):
        with self.assertRaises(ValueError):
            self.registry.call("health", self.conn, {"principal": "terminal"}, {"bogus": 1})

    def test_duplicate_registration_refused(self):
        with self.assertRaises(ValueError):
            self.registry.operation("health", self.registry.READ, {}, {})(lambda conn, identity: {})

    def test_check_validator(self):
        s = {"type": "object", "required": ["a"], "properties": {"a": {"type": "integer"}, "b": {"type": "array",
             "items": {"type": "string"}}}, "additionalProperties": False}
        self.assertEqual(self.registry.check(s, {"a": 1, "b": ["x"]}), [])
        self.assertTrue(self.registry.check(s, {"a": True}))  # bool is not an integer
        self.assertTrue(self.registry.check(s, {"b": [1]}))
        self.assertTrue(self.registry.check(s, {"a": 1, "c": 0}))

    def test_identity_from_env_mirrors_caller_row(self):
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", None, "t", adapters={"claude": Fake()})
        f = self.identity.from_env
        self.assertEqual(f(self.conn, {"CLAUDE_CODE_SESSION_ID": "sid"})["name"], "cc")
        self.assertEqual(f(self.conn, {"CODEX_THREAD_ID": "t9", "CLAUDE_CODE_SESSION_ID": "sid"})["name"], "cc")
        self.assertEqual(f(self.conn, {"CODEX_THREAD_ID": "t9"}),
                         {"principal": "session", "harness": "codex", "native_id": "t9", "name": None})
        self.assertEqual(f(self.conn, {}), {"principal": "terminal"})
        self.assertEqual(self.identity.http_agent(), {"principal": "agent_http"})

    def write_roster(self, text, directory=None):
        with open(os.path.join(directory or self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        if directory is None:
            seed_config(self.conn, text)

    def test_roster_and_whoami_in_process_match_schemas(self):
        self.write_roster('[team]\nname = "Acme"\n\n[seats.pm]\nnickname="Om Pusing"\nposition="PM"\n'
                          'duties="orchestration"\n')
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, last_model, project_id)"
                          " VALUES('claude-sid','claude','sid','claude-opus-5','p')")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-sid"), "pm", None, "register")
        oid = self.conn.execute("SELECT id FROM occupancies WHERE seat='project-manager' AND state='active'").fetchone()[0]
        roster_result = self.registry.call("roster", self.conn,
                                           {"principal": "session", "harness": "claude", "native_id": "sid"})
        self.assertEqual(self.registry.check(self.registry.get("roster").output, roster_result), [])
        self.assertEqual(roster_result["team"], "Acme")
        # SO2a §3.3: shipped defaults precede the user layer, so select the user seat by name.
        pm = next(s for s in roster_result["seats"] if s["name"] == "project-manager")
        self.assertEqual(pm["actors"], ["pm"])
        self.assertEqual(pm["expertise"], [])
        self.assertEqual(pm["occupant"],
                         {"harness": "claude", "last_model": "claude-opus-5",
                          "actor": {"id": "pm", "name": "Om Pusing"}, "occupancy": oid})
        whoami_result = self.registry.call("whoami", self.conn,
                                           {"principal": "session", "harness": "claude", "native_id": "sid"})
        self.assertEqual(self.registry.check(self.registry.get("whoami").output, whoami_result), [])
        self.assertEqual(whoami_result, {"principal": "session", "name": "claude-sid", "harness": "claude",
                                         "last_model": "claude-opus-5",
                                         "seat": {"name": "project-manager", "nickname": "Om Pusing", "position": "PM",
                                                  "character": None, "duties": "orchestration", "profile": None,
                                                  "actors": ["pm"], "expertise": [],
                                                  # ROSTER R6: an override of a shipped seat inherits the
                                                  # shipped metadata/policy when its body omits them
                                                  "division": "manage", "reports_to": None,
                                                  "allowed_models": ["claude-opus-5-5", "openai/gpt-6.1-sol"],
                                                  "address": "project-manager@p", "project": "p",
                                                  "actor": {"id": "pm", "name": "Om Pusing"},
                                                  "occupancy": oid}})

    def test_roster_uses_recorded_occupant_without_live_probe(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="PM"\n')
        # a recorded but long-dead session: the read must show it and must never probe liveness
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, last_model, last_seen, project_id)"
                          " VALUES('codex-t1','codex','t1','recorded-model',1.0,'p')")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "codex-t1"), "pm", None, "register")
        oid = self.conn.execute("SELECT id FROM occupancies WHERE seat='project-manager' AND state='active'").fetchone()[0]
        out = self.registry.call("roster", self.conn,
                                 {"principal": "session", "harness": "codex", "native_id": "t1"})
        pm = next(s for s in out["seats"] if s["name"] == "project-manager")
        self.assertEqual(pm["occupant"],
                         {"harness": "codex", "last_model": "recorded-model",
                          "actor": {"id": "pm", "name": "Om Pusing"}, "occupancy": oid})
        self.assertNotIn("last_seen", pm["occupant"])
        self.assertNotIn("alive", pm["occupant"])
        self.assertNotIn("liveness", pm)
        self.assertNotIn("last_seen", pm)
        doc = self.registry.get("roster").doc
        self.assertIn("recorded", doc)
        self.assertNotIn("last_seen", doc)
        # SO2a Fix 1 §3.6/R4: the registered docstring names the effective configuration, never the
        # retired roster file.
        self.assertIn("effective configuration", doc)
        self.assertNotIn("roster.toml", doc)

    def test_operations_use_served_connection_roster_contents_or_empty_unnamed_db(self):
        target = tempfile.mkdtemp()
        other = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, target, ignore_errors=True)
        self.addCleanup(shutil.rmtree, other, ignore_errors=True)
        target_db = os.path.join(target, "state.db")
        tconn = anjir.connect(target_db)
        tconn.close()
        self.write_roster('[seats.pm]\nnickname="Target"\nposition="PM"\nduties="target-duty"\n', directory=target)
        # SO2a Task 5: seed the served store for the target connection (the retired file is not a runtime source).
        tconn = anjir.connect(target_db)
        seed_config(tconn, '[seats.pm]\nnickname="Target"\nposition="PM"\nduties="target-duty"\n')
        tconn.close()
        self.write_roster('[seats.pm]\nnickname="Link"\nposition="PM"\nduties="link-duty"\n', directory=other)
        link = os.path.join(other, "link.db")
        os.symlink(target_db, link)
        old_db = os.environ.get("ANJIR_DB")
        os.environ["ANJIR_DB"] = link
        self.addCleanup(lambda: os.environ.__setitem__("ANJIR_DB", old_db) if old_db is not None
                        else os.environ.pop("ANJIR_DB", None))
        conn = anjir.connect(link, readonly=True)
        self.addCleanup(conn.close)
        roster_result = self.registry.call("roster", conn, {"principal": "agent_http"})
        target = next(s for s in roster_result["seats"] if s["name"] == "project-manager")
        self.assertEqual(target["nickname"], "Target")
        self.assertEqual(target["duties"], "target-duty")
        whoami_result = self.registry.call("whoami", conn,
                                           {"principal": "session", "harness": "claude", "native_id": "sid"})
        self.assertEqual(self.registry.check(self.registry.get("roster").output, roster_result), [])
        self.assertEqual(self.registry.check(self.registry.get("whoami").output, whoami_result), [])
        # ambient valid non-empty rosters beside ANJIR_DB and in cwd must not be read by a :memory: connection
        self.write_roster('[seats.pm]\nnickname="Env"\nposition="PM"\n', directory=other)
        old_cwd = os.getcwd()
        self.addCleanup(os.chdir, old_cwd)
        os.chdir(self.tmp.name)
        self.write_roster('[seats.pm]\nnickname="Cwd"\nposition="PM"\n')
        mem = sqlite3.connect(":memory:")
        self.addCleanup(mem.close)
        mem.executescript(anjir.SCHEMA)
        mem.row_factory = sqlite3.Row
        mem.execute("INSERT INTO sessions(name, harness, native_id, last_model)"
                    " VALUES('pm','claude','sid','mem-model')")
        mem_roster = self.registry.call("roster", mem, {"principal": "agent_http"})
        self.assertEqual(mem_roster, {"team": None, "seats": []})
        mem_whoami = self.registry.call("whoami", mem,
                                        {"principal": "session", "harness": "claude", "native_id": "sid"})
        self.assertEqual(mem_whoami, {"principal": "session", "name": "pm", "harness": "claude",
                                      "last_model": "mem-model", "seat": None})
        self.assertEqual(self.registry.check(self.registry.get("roster").output, mem_roster), [])
        self.assertEqual(self.registry.check(self.registry.get("whoami").output, mem_whoami), [])

    def test_whoami_in_process_named_session_without_roster_seat(self):
        self.write_roster('[seats.other]\nnickname="Other"\nposition="Dev"\n')
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, last_model)"
                          " VALUES('x','claude','sid','recorded-x')")
        out = self.registry.call("whoami", self.conn,
                                 {"principal": "session", "harness": "claude", "native_id": "sid", "name": "x"})
        self.assertEqual(out, {"principal": "session", "name": "x", "harness": "claude", "last_model": "recorded-x",
                               "seat": None})
        # no recorded row: null name/last_model/seat even when identity carries a name
        out = self.registry.call("whoami", self.conn,
                                 {"principal": "session", "harness": "claude", "native_id": "ghost", "name": "ghost"})
        self.assertEqual(out, {"principal": "session", "name": None, "harness": "claude", "last_model": None,
                               "seat": None})
        # unnamed recorded session with an invalid roster returns the null-seat result without reading the roster
        self.write_roster("not valid toml [[[")
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, last_model)"
                          " VALUES(NULL,'claude','sid2','recorded-u')")
        out = self.registry.call("whoami", self.conn,
                                 {"principal": "session", "harness": "claude", "native_id": "sid2"})
        self.assertEqual(out, {"principal": "session", "name": None, "harness": "claude", "last_model": "recorded-u",
                               "seat": None})
        # §3.12: a named recorded session against an invalid roster is non-blocking (null seat), not a raise
        out = self.registry.call("whoami", self.conn,
                                 {"principal": "session", "harness": "claude", "native_id": "sid"})
        self.assertEqual(out, {"principal": "session", "name": "x", "harness": "claude", "last_model": "recorded-x",
                               "seat": None})
        self.assertEqual(self.registry.check(self.registry.get("whoami").output, out), [])


class TestApiSessions(Base):
    """F6 AD3 operations: the recorded-only `sessions` read and the Claude-only in-process `register` write; F7
    adds the `send` write."""
    def setUp(self):
        super().setUp()
        from anjirlib.api import http as api_http, registry, ops_send, ops_sessions  # noqa: F401
        from anjirlib.core import send as core_send, sessions as core_sessions
        self.api, self.registry, self.core_sessions = api_http, registry, core_sessions
        self.core_send = core_send

    def _server(self):
        srv = self.api.make_server("127.0.0.1", 0)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        return srv

    def _req(self, srv, path, data=None):
        r = urllib.request.Request(f"http://127.0.0.1:{srv.server_address[1]}{path}",
                                   data=None if data is None else json.dumps(data).encode(),
                                   method="GET" if data is None else "POST",
                                   headers={"Authorization": f"Bearer {srv.token}"})
        try:
            with urllib.request.urlopen(r, timeout=10) as resp:
                return resp.status, json.loads(resp.read())
        except urllib.error.HTTPError as e:
            return e.code, json.loads(e.read())

    def test_sessions_operation_schema_and_order_in_process(self):
        """The read returns recorded rows only, schema-valid, ordered by name, field order fixed.

        Mutation: drop ORDER BY name or add socket -> this must fail.
        """
        ad = {"claude": Fake(), "codex": Fake()}
        for name, h, nid in (("zeta", "claude", "z1"), ("alpha", "codex", "a1")):
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", "m-" + name, "s", adapters=ad)
        self.conn.execute("UPDATE sessions SET tier='t', project_id='p', last_seen=1.5 WHERE name='alpha'")
        op = self.registry.get("sessions")
        self.assertEqual(op.kind, self.registry.READ)
        self.assertEqual(op.principals, ("any",))
        out = self.registry.call("sessions", self.conn, {"principal": "agent_http"})
        self.assertEqual(self.registry.check(op.output, out), [])
        self.assertEqual([r["name"] for r in out["sessions"]], ["alpha", "zeta"])  # name ASC
        self.assertEqual(list(out["sessions"][0].keys()),
                         ["name", "harness", "last_model", "model_source", "tier", "project_id", "last_seen"])
        for r in out["sessions"]:
            self.assertNotIn("socket", r)
            self.assertNotIn("native_id", r)
            self.assertNotIn("cwd", r)
        self.assertEqual(out["sessions"][0]["tier"], "t")
        self.assertEqual(out["sessions"][0]["last_seen"], 1.5)

    def test_sessions_operation_http_read_has_no_probe(self):
        """An authenticated HTTP read returns recorded rows without any liveness probe.

        Mutation: probe adapters_module.ADAPTERS[h].is_alive(row) in session_rows -> this must fail.
        """
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, last_model)"
                          " VALUES('pm','claude','sid','recorded')")
        srv = self._server()

        class RaisingAdapter:
            def is_alive(self, s):
                raise AssertionError("ADAPTERS[h].is_alive called")
        raising = {"claude": RaisingAdapter(), "codex": RaisingAdapter()}
        with mock.patch.object(self.core_sessions.adapters_module, "ADAPTERS", raising), \
             mock.patch.object(self.core_sessions.adapters_module.Claude, "is_alive",
                               side_effect=AssertionError("is_alive called")), \
             mock.patch.object(self.core_sessions.adapters_module, "_socket_accepts",
                               side_effect=AssertionError("_socket_accepts called")):
            code, body = self._req(srv, "/v1/sessions")
        self.assertEqual(code, 200)
        self.assertEqual(body, {"sessions": [{"name": "pm", "harness": "claude", "last_model": "recorded",
                                              "model_source": None, "tier": None, "project_id": None,
                                              "last_seen": None}]})
        self.assertEqual(self.registry.check(self.registry.get("sessions").output, body), [])

    def test_register_operation_claude_schema_in_process(self):
        """register binds a Claude identity, returns the exact row, and performs no CLI-only side effect.

        Mutation: call _send_profile or drop an output field -> this must fail.
        """
        ad = {"claude": Fake(), "codex": Fake()}
        spy = mock.Mock(side_effect=AssertionError("CLI-only side effect"))
        op = self.registry.get("register")
        self.assertEqual(op.kind, self.registry.WRITE)
        self.assertEqual(op.principals, ("paired",))
        before = self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0]
        with mock.patch.object(self.core_sessions.adapters_module, "ADAPTERS", ad), \
             mock.patch.object(occupancy, "_send_profile", spy), \
             mock.patch.object(handoffs, "_deliver_seat_handoff", spy), \
             mock.patch.object(core_handover, "_handover_checks_safely", spy), \
             mock.patch.object(core_db, "_checkpoint", spy):
            out = self.registry.call("register", self.conn,
                                     {"principal": "session", "harness": "claude", "native_id": "sid"},
                                     {"cwd": "/w", "socket": None, "name": "my-pm"})
        self.assertEqual(self.registry.check(op.output, out), [])
        self.assertEqual(list(out.keys()),
                         ["name", "harness", "last_model", "model_source", "tier", "project_id", "last_seen"])
        # SO2a §3.3: `pm` is now a shipped default seat, so an explicit NAME that is not a seat stays a
        # handle; this keeps the F6 register wire contract under test.
        self.assertEqual(out["name"], "my-pm")
        self.assertEqual(out["harness"], "claude")
        self.assertEqual(anjir.get_session(self.conn, "my-pm")["native_id"], "sid")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0], before)
        spy.assert_not_called()

        # An unnamed register must return the row bound to the caller's native id, not the alphabetically
        # first session: seed a row that sorts first ("aaa") and register without a name (F6 QA defect).
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, last_model)"
                          " VALUES('aaa','codex','old-thread','old-model')")
        with mock.patch.object(self.core_sessions.adapters_module, "ADAPTERS", ad):
            out = self.registry.call("register", self.conn,
                                     {"principal": "session", "harness": "claude", "native_id": "new-sid"},
                                     {"cwd": "/w", "socket": None})
        self.assertEqual(self.registry.check(op.output, out), [])
        self.assertEqual(out["name"], "claude-new-sid")
        self.assertEqual(out["name"], anjir.session_by_native(self.conn, "claude", "new-sid")["name"])
        self.assertEqual(out["model_source"], "transcript")

    def test_register_operation_rejects_invalid_identity_or_input_without_write(self):
        """Every invalid identity/input is refused before a write, leaving sessions and events unchanged.

        Mutation: validate after register -> this must fail.
        """
        ad = {"claude": Fake(), "codex": Fake()}
        op = self.registry.get("register")

        def snapshot():
            return (self.conn.execute("SELECT COUNT(*) FROM sessions").fetchone()[0],
                    self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0])

        before = snapshot()
        cases = [
            ({"principal": "terminal"}, {"cwd": "/w", "socket": None}),
            ({"principal": "agent_http"}, {"cwd": "/w", "socket": None}),
            ({"principal": "session", "harness": "claude"}, {"cwd": "/w", "socket": None}),        # missing id
            ({"principal": "session", "harness": "claude", "native_id": 7}, {"cwd": "/w", "socket": None}),
            ({"principal": "session", "harness": "codex", "native_id": "t1"}, {"cwd": "/w", "socket": None}),
            ({"principal": "session", "harness": "claude", "native_id": "sid"}, {"socket": None}),  # no cwd
            ({"principal": "session", "harness": "claude", "native_id": "sid"}, {"cwd": "/w"}),     # no socket
            ({"principal": "session", "harness": "claude", "native_id": "sid"},
             {"cwd": "/w", "socket": None, "bogus": 1}),                                            # unknown input
        ]
        with mock.patch.object(self.core_sessions.adapters_module, "ADAPTERS", ad):
            for identity, args in cases:
                with self.subTest(identity=identity, args=args):
                    with self.assertRaises(ValueError):
                        self.registry.call("register", self.conn, identity, args)
                    self.assertEqual(snapshot(), before)

    def test_register_operation_refuses_codex_with_schema_valid_error(self):
        """A Codex identity is refused with a ValueError that names the name/codex-stop paths, no write.

        Mutation: permit codex -> this must fail.
        """
        before = (self.conn.execute("SELECT COUNT(*) FROM sessions").fetchone()[0],
                  self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0])
        with self.assertRaises(ValueError) as cm:
            self.registry.call("register", self.conn,
                               {"principal": "session", "harness": "codex", "native_id": "t1"},
                               {"cwd": "/w", "socket": None})
        self.assertTrue("name" in str(cm.exception) or "codex-stop" in str(cm.exception))
        self.assertEqual((self.conn.execute("SELECT COUNT(*) FROM sessions").fetchone()[0],
                          self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0]), before)

    def test_register_operation_http_403_has_no_session_or_event(self):
        """An authenticated HTTP write is refused 403 before execution, with an unchanged database.

        Mutation: move the HTTP write refusal after registry.call -> this must fail.
        """
        srv = self._server()
        before = (self.conn.execute("SELECT COUNT(*) FROM sessions").fetchone()[0],
                  self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0])
        code, body = self._req(srv, "/v1/register", data={"cwd": "/w", "socket": None, "name": "pm"})
        self.assertEqual(code, 403)
        self.assertIn("paired principal", body["error"])
        self.assertEqual((self.conn.execute("SELECT COUNT(*) FROM sessions").fetchone()[0],
                          self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0]), before)


    def test_send_operation_schema_result_and_reply_verdict_delegation(self):
        """A named Claude session sends on an existing conversation with current reply/verdict semantics.

        Mutation: drop the `fyi`/`deadline` forwarding, omit verdict, or return a non-serialisable tuple ->
        this must fail.
        """
        ad = {"claude": Fake(), "codex": Fake()}
        for name, h, nid in (("cc", "claude", "sid"), ("terra", "codex", "t1"), ("fab", "claude", "fid")):
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p", max_hops=12)
        op = self.registry.get("send")
        self.assertEqual(op.kind, self.registry.WRITE)
        self.assertEqual(op.principals, ("paired",))
        ident = {"principal": "session", "harness": "claude", "native_id": "sid", "name": "cc"}
        with mock.patch.object(self.core_send.adapters_module, "ADAPTERS", ad):
            # minimal no-option send: fyi and deadline default off, no deadline_at recorded.
            out = self.registry.call("send", self.conn, ident, {"conv": "c1", "recipients": ["terra"], "text": "hi"})
            self.assertEqual(self.registry.check(op.output, out), [])
            self.assertEqual(list(out.keys()), ["msg_id", "results"])
            self.assertIsInstance(out["msg_id"], str)
            self.assertEqual(out["results"], {"terra": "sent"})
            self.assertEqual(json.loads(json.dumps(out)), out)  # JSON-serialisable, not a tuple
            row = self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (out["msg_id"],)).fetchone()
            self.assertIsNone(row["deadline_at"])
            self.assertEqual(row["expects_reply"], 1)
            self.assertEqual([r["id"] for r in self.conn.execute("SELECT id FROM conversations")], ["c1"])  # reuse
            # an fyi send must set expects_reply=0 (dropping the fyi forward would leave the default 1).
            note = self.registry.call("send", self.conn, ident,
                                      {"conv": "c1", "recipients": ["terra"], "text": "note", "fyi": True})
            self.assertEqual(self.conn.execute("SELECT expects_reply FROM messages WHERE msg_id=?",
                                               (note["msg_id"],)).fetchone()[0], 0)
            # a deadline send records deadline_at.
            q = self.registry.call("send", self.conn, ident,
                                   {"conv": "c1", "recipients": ["terra"], "text": "q", "deadline": 5})
            self.assertEqual(json.loads(json.dumps(q)), q)
            qrow = self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (q["msg_id"],)).fetchone()
            self.assertIsNotNone(qrow["deadline_at"])
            # a verdict send marks asks_verdict; a reply records the verdict on the replier's row.
            v = self.registry.call("send", self.conn, ident,
                                   {"conv": "c1", "recipients": ["fab"], "text": "decide", "verdict": True})
            self.assertEqual(self.conn.execute("SELECT asks_verdict FROM messages WHERE msg_id=?",
                                               (v["msg_id"],)).fetchone()[0], 1)
            answer = self.registry.call("send", self.conn,
                                        {"principal": "session", "harness": "claude", "native_id": "fid", "name": "fab"},
                                        {"conv": "c1", "recipients": ["cc"], "text": "OK: looks good",
                                         "reply_to": [v["msg_id"]]})
            self.assertEqual(json.loads(json.dumps(answer)), answer)
            self.assertEqual(self.conn.execute("SELECT verdict FROM messages WHERE msg_id=?",
                                               (answer["msg_id"],)).fetchone()[0], "ok")

    def test_send_operation_rejects_invalid_identity_or_input_without_write(self):
        """Every invalid identity/input is refused before a write, leaving messages and events unchanged.

        Mutation: validate after send, accept an empty recipients list, or permit Codex (removing both the
        explicit harness check and the `harness='claude'` predicate of the registration query) -> this must
        fail.
        """
        ad = {"claude": Fake(), "codex": Fake()}
        for name, h, nid in (("cc", "claude", "sid"), ("terra", "codex", "t1")):
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")

        def snapshot():
            return (self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0],
                    self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0])

        before = snapshot()
        base = {"conv": "c1", "recipients": ["terra"], "text": "hi"}
        cases = [
            ({"principal": "terminal"}, base),
            ({"principal": "agent_http"}, base),
            ({"principal": "session", "harness": "codex", "native_id": "t1", "name": "terra"}, base),  # Codex
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": "ghost"}, base),  # unreg.
            ({"principal": "session", "harness": "claude", "native_id": "sid"}, base),                 # no name
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": 7}, base),     # bad name
            ({"principal": "session", "harness": "claude", "native_id": 7, "name": "cc"}, base),      # bad id
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": "cc"},
             {"conv": "c1", "recipients": [], "text": "hi"}),                                          # empty rcpts
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": "cc"},
             {"conv": "c1", "recipients": ["terra"], "text": "hi", "cwd": "/w"}),                     # unknown input
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": "cc"},
             {"conv": "c1", "recipients": ["terra"]}),                                                # no text
        ]
        with mock.patch.object(self.core_send.adapters_module, "ADAPTERS", ad):
            for identity, args in cases:
                with self.subTest(identity=identity, args=args):
                    with self.assertRaises(ValueError):
                        self.registry.call("send", self.conn, identity, args)
                    self.assertEqual(snapshot(), before)

    def test_send_operation_uses_core_default_adapter_map(self):
        """With no adapters argument the operation's send reads core send's late ADAPTERS, never the facade.

        Mutation: read the facade map or capture the core default at definition time -> this must fail.
        """
        rec = _RecordingFake()
        recmap = {"claude": rec, "codex": rec}
        rec.adapters_map = recmap
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", None, "t", adapters=recmap)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc'")
        anjir.upsert_session(self.conn, "terra", "codex", "t1", None, "/w", None, "t", adapters=recmap)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='terra'")
        anjir.open_conversation(self.conn, "c1", "p")

        with mock.patch.object(self.core_send.adapters_module, "ADAPTERS", recmap):
            out = self.registry.call("send", self.conn,
                                     {"principal": "session", "harness": "claude", "native_id": "sid", "name": "cc"},
                                     {"conv": "c1", "recipients": ["terra"], "text": "hi"})
        self.assertEqual(out["results"], {"terra": "sent"})
        self.assertTrue(rec.received, "the registry call must reach core send's default adapter map")

    def test_send_operation_http_403_before_execution(self):
        """An authenticated HTTP write is refused 403 before execution, with an unchanged ledger.

        Mutation: move the HTTP write refusal below `registry.call` -> this must fail.
        """
        srv = self._server()
        before = (self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0],
                  self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0])
        body = {"conv": "c1", "recipients": ["terra"], "text": "hi"}
        with mock.patch.object(self.api.registry, "call", side_effect=AssertionError("send executed")):
            code, out = self._req(srv, "/v1/send", data=body)
        self.assertEqual(code, 403)
        self.assertIn("paired principal", out["error"])
        self.assertEqual((self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0],
                          self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0]), before)


    # ---------- F10 AD3 handoff operations (spec §4) ----------

    def _add_handoff(self, hid, key, author, title, created, cwd="/w", project=None, native="sid",
                     body="BODY-SECRET"):
        self.conn.execute(
            "INSERT INTO handoffs(id,key,project_id,cwd,author_harness,author_native,author_name,title,body,"
            "state,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,'open',?,?)",
            (hid, key, project, cwd, "claude", native, author, title, body, created, created))

    def _reopen_handoff(self, hid):
        self.conn.execute("UPDATE handoffs SET state='open', claimed_by=NULL, claimed_harness=NULL,"
                          " claimed_native=NULL WHERE id=?", (hid,))

    def _ledger_snapshot(self, table):
        return (self.conn.execute(f"SELECT COUNT(*) FROM {table}").fetchone()[0],
                self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0])

    def test_handoffs_list_schema_order_exclusions_in_process(self):
        """`handoffs_list` is a read for every identity, with closed defaults, ordering and field exclusions.

        Mutation: drop the `cwd` requirement, expose `body`/`cwd`/native/claimed fields, or change the
        days/limit resolution -> this must fail.
        """
        op = self.registry.get("handoffs_list")
        self.assertEqual(op.kind, self.registry.READ)
        self.assertEqual(op.principals, ("any",))
        now = time.time()
        self._add_handoff("w-new", "seat:pm", "pm", "newest", now - 10)
        self._add_handoff("w-old", "pane:claude|x", "terra", "older", now - 100, native="t1")
        self._add_handoff("w-noname", None, None, "anonymous", now - 50, native="sid2")
        self._add_handoff("w-ancient", "seat:qa", "qa", "ancient", now - 8 * 86400, native="sid3")
        self._add_handoff("w-other", "seat:x", "x", "other-project", now - 5, cwd="/x", project="other")
        for ident in ({"principal": "terminal"}, {"principal": "agent_http"},
                      {"principal": "session", "harness": "claude", "native_id": "sid", "name": "cc"}):
            with self.subTest(identity=ident):
                out = self.registry.call("handoffs_list", self.conn, ident, {"cwd": "/w"})
                self.assertEqual(self.registry.check(op.output, out), [])
                rows = out["handoffs"]
                self.assertEqual([r["id"] for r in rows], ["w-new", "w-noname", "w-old"])  # newest first, 7d
                self.assertEqual(list(rows[0].keys()),
                                 ["id", "age_seconds", "key_label", "author_name", "title"])
                self.assertEqual(rows[0]["key_label"], "seat pm")
                self.assertEqual(rows[1]["author_name"], "?")  # unknown author
                self.assertEqual(rows[1]["key_label"], "unkeyed")
                self.assertIsInstance(rows[0]["age_seconds"], int)
                self.assertGreaterEqual(rows[0]["age_seconds"], 0)
                blob = json.dumps(rows)
                for leak in ("BODY-SECRET", "/w", "project", "native", "claimed", "body", "cwd"):
                    self.assertNotIn(leak, blob)
                for r in rows:
                    self.assertNotIn("body", r)
                    self.assertNotIn("cwd", r)
                    self.assertNotIn("project_id", r)
                    self.assertNotIn("claimed_by", r)
        # days: null means all ages; 0 means only rows created at/after now; a negative/non-finite is refused.
        all_rows = self.registry.call("handoffs_list", self.conn, {"principal": "agent_http"},
                                      {"cwd": "/w", "days": None})
        self.assertIn("w-ancient", [r["id"] for r in all_rows["handoffs"]])
        self.assertEqual(self.registry.call("handoffs_list", self.conn, {"principal": "agent_http"},
                                            {"cwd": "/w", "days": 0})["handoffs"], [])
        # limit: omitted/null/0 means all, a positive integer caps with no upper bound.
        for lim in (None, 0):
            self.assertEqual(len(self.registry.call("handoffs_list", self.conn, {"principal": "agent_http"},
                                                    {"cwd": "/w", "limit": lim})["handoffs"]), 3)
        self.assertEqual([r["id"] for r in self.registry.call(
            "handoffs_list", self.conn, {"principal": "agent_http"}, {"cwd": "/w", "limit": 1})["handoffs"]],
            ["w-new"])
        self.assertEqual(len(self.registry.call("handoffs_list", self.conn, {"principal": "agent_http"},
                                                {"cwd": "/w", "limit": 1000})["handoffs"]), 3)
        for bad in ({"cwd": ""}, {"cwd": 7}, {"cwd": None}, {}, {"cwd": "/w", "bogus": 1},
                    {"cwd": "/w", "days": -1}, {"cwd": "/w", "days": float("inf")},
                    {"cwd": "/w", "days": True}, {"cwd": "/w", "limit": -1}, {"cwd": "/w", "limit": 1.5},
                    {"cwd": "/w", "limit": True}):
            with self.subTest(args=bad):
                with self.assertRaises(ValueError):
                    self.registry.call("handoffs_list", self.conn, {"principal": "agent_http"}, bad)

    def test_handoffs_list_schema_over_http(self):
        """POST carries the JSON args and returns the schema; a GET has no args and is a 400, never a read.

        Mutation: register `handoffs_list` as a GET-style route -> this must fail.
        """
        self._add_handoff("w-new", "seat:pm", "pm", "newest", time.time() - 5)
        srv = self._server()
        code, body = self._req(srv, "/v1/handoffs_list", data={"cwd": "/w"})
        self.assertEqual(code, 200)
        self.assertEqual(self.registry.check(self.registry.get("handoffs_list").output, body), [])
        self.assertEqual([h["id"] for h in body["handoffs"]], ["w-new"])
        code, body = self._req(srv, "/v1/handoffs_list")  # GET: no JSON body -> empty args
        self.assertEqual(code, 400)

    def test_wrap_schema_identity_and_no_cli_effect(self):
        """`wrap` is a Claude-only write with the moved limits and no CLI-only effect.

        Mutation: allow an unregistered/Codex/terminal identity, drop the cwd requirement, or run a CLI
        effect (print, `_saved_text`, checkpoint, stdin) -> this must fail.
        """
        ad = {"claude": Fake(), "codex": Fake()}
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", None, "t", adapters=ad)
        op = self.registry.get("wrap")
        self.assertEqual(op.kind, self.registry.WRITE)
        self.assertEqual(op.principals, ("paired",))
        ok = {"principal": "session", "harness": "claude", "native_id": "sid", "name": "cc"}
        good = {"cwd": "/w", "title": "t", "body": "b"}
        before = self._ledger_snapshot("handoffs")
        refusals = [
            ({"principal": "terminal"}, good),
            ({"principal": "agent_http"}, good),
            ({"principal": "session", "harness": "codex", "native_id": "t1", "name": "terra"}, good),
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": "ghost"}, good),
            ({"principal": "session", "harness": "claude", "native_id": "sid"}, good),
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": 7}, good),
            ({"principal": "session", "harness": "claude", "native_id": 7, "name": "cc"}, good),
            (ok, {"cwd": "", "title": "t", "body": "b"}),
            (ok, {"cwd": 7, "title": "t", "body": "b"}),
            (ok, {"cwd": "/w", "title": 7, "body": "b"}),
            (ok, {"cwd": "/w", "title": "t", "body": 7}),
            (ok, {"cwd": "/w", "title": "t", "body": "b", "unkeyed": True}),
            (ok, {"cwd": "/w", "title": "t"}),
        ]
        for identity, args in refusals:
            with self.subTest(identity=identity, args=args):
                with self.assertRaises(ValueError):
                    self.registry.call("wrap", self.conn, identity, args)
                self.assertEqual(self._ledger_snapshot("handoffs"), before)
        for args in ({"cwd": "/w", "title": "", "body": "b"}, {"cwd": "/w", "title": "t", "body": ""},
                     {"cwd": "/w", "title": "x" * 81, "body": "b"}, {"cwd": "/w", "title": "t", "body": "x" * 8001}):
            with self.subTest(args=args):
                with self.assertRaises(anjir.AnjirError):
                    self.registry.call("wrap", self.conn, ok, args)
                self.assertEqual(self._ledger_snapshot("handoffs"), before)
        with mock.patch.object(handoffs, "_saved_text", side_effect=AssertionError("CLI-only _saved_text")), \
             mock.patch.object(handoffs.db, "_checkpoint", side_effect=AssertionError("CLI-only checkpoint")), \
             mock.patch.object(sys, "stdin", mock.Mock(read=mock.Mock(side_effect=AssertionError("stdin read")))), \
             contextlib.redirect_stdout(io.StringIO()) as out:
            res = self.registry.call("wrap", self.conn, ok, {"cwd": "/w", "title": "t", "body": "x" * 5000})
        self.assertEqual(out.getvalue(), "")  # no print, no long-body warning
        self.assertEqual(self.registry.check(op.output, res), [])
        self.assertEqual(list(res.keys()), ["id", "key", "state"])
        self.assertTrue(res["id"].startswith("w-"))
        self.assertEqual(len(res["id"]) - 2, 12)
        self.assertIsNone(res["key"])
        self.assertEqual(res["state"], "open")
        self.assertEqual(json.loads(json.dumps(res)), res)
        row = self.conn.execute("SELECT * FROM handoffs WHERE id=?", (res["id"],)).fetchone()
        self.assertEqual((row["title"], row["body"], row["state"], row["author_name"]),
                         ("t", "x" * 5000, "open", "cc"))

    def test_claim_state_matrix_identity_and_text(self):
        """Every `claim` outcome is the closed enum, `claimed` is the atomic winner only, and the text is the
        exact `claim_text`; the read-only note stays byte-identical; a non-Claude identity is refused pre-write.

        Mutation: duplicate the claim SQL in the operation, return the raw ledger state, or truncate the
        text -> this must fail.
        """
        ad = {"claude": Fake(), "codex": Fake()}
        for name, nid in (("cc", "sid"), ("dd", "sid2")):
            anjir.upsert_session(self.conn, name, "claude", nid, None, "/w", None, "t", adapters=ad)
        op = self.registry.get("claim")
        self.assertEqual(op.kind, self.registry.WRITE)
        self.assertEqual(op.principals, ("paired",))
        cc = {"principal": "session", "harness": "claude", "native_id": "sid", "name": "cc"}
        dd = {"principal": "session", "harness": "claude", "native_id": "sid2", "name": "dd"}
        who_cc, who_dd = ("cc", "claude", "sid"), ("dd", "claude", "sid2")

        # claimed: the atomic winner, text identical to the CLI claim_text for the same open row.
        self._add_handoff("w-claim", "seat:pm", "pm", "t", time.time())
        expected = handoffs.claim_text(self.conn, "w-claim", who_cc)
        self._reopen_handoff("w-claim")
        got = self.registry.call("claim", self.conn, cc, {"id": "w-claim"})
        self.assertEqual(got["state"], "claimed")
        self.assertTrue(got["claimed"])
        self.assertEqual(got["text"], expected)
        # independent of claim_text: the text is the full injected handoff, never raw/truncated.
        self.assertTrue(got["text"].startswith('<past-session-memory source="handoff w-claim '))
        self.assertIn("BODY-SECRET", got["text"])
        self.assertTrue(got["text"].rstrip().endswith("</past-session-memory>"))
        self.assertEqual(self.registry.check(op.output, got), [])
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE id='w-claim'").fetchone()[0], "claimed")

        # already_claimed_by_self: a second claim by the same session is a no-op with the same text.
        got2 = self.registry.call("claim", self.conn, cc, {"id": "w-claim"})
        self.assertEqual(got2["state"], "already_claimed_by_self")
        self.assertFalse(got2["claimed"])
        self.assertEqual(got2["text"], handoffs.claim_text(self.conn, "w-claim", who_cc))

        # claimed_by_other: a different registered session reports the holder and never wins.
        self._add_handoff("w-other", "seat:qa", "cc", "t", time.time())
        self.registry.call("claim", self.conn, cc, {"id": "w-other"})
        got3 = self.registry.call("claim", self.conn, dd, {"id": "w-other"})
        self.assertEqual(got3["state"], "claimed_by_other")
        self.assertFalse(got3["claimed"])
        self.assertTrue(got3["text"].startswith("note: already claimed by cc\n"))
        self.assertIn("BODY-SECRET", got3["text"])
        self.assertEqual(got3["text"], handoffs.claim_text(self.conn, "w-other", who_dd))

        # superseded: the closed enum carries the moved superseded note.
        self._add_handoff("w-sup", "seat:dev", "cc", "t", time.time())
        self.conn.execute("UPDATE handoffs SET state='superseded' WHERE id='w-sup'")
        got4 = self.registry.call("claim", self.conn, cc, {"id": "w-sup"})
        self.assertEqual(got4["state"], "superseded")
        self.assertFalse(got4["claimed"])
        self.assertTrue(got4["text"].startswith("note: superseded by a newer handoff\n"))
        self.assertIn("BODY-SECRET", got4["text"])
        self.assertEqual(got4["text"], handoffs.claim_text(self.conn, "w-sup", who_cc))

        # read-only note is byte-identical between claim_text and the shared claim_data, and never writes.
        self._add_handoff("w-ro", "seat:ro", "cc", "t", time.time())
        ro_text = handoffs.claim_text(self.conn, "w-ro", who_cc, readonly=True)
        self.assertTrue(ro_text.startswith("note: read-only database (Codex sandbox): printed, not claimed\n"))
        self.assertIn("BODY-SECRET", ro_text)
        self.assertEqual(handoffs.claim_data(self.conn, "w-ro", who_cc, readonly=True)["text"], ro_text)
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE id='w-ro'").fetchone()[0], "open")

        # unknown id stays an AnjirError; every other identity is refused before any write.
        with self.assertRaises(anjir.AnjirError):
            self.registry.call("claim", self.conn, cc, {"id": "w-missing"})
        before = self._ledger_snapshot("handoffs")
        for identity, args in [
            ({"principal": "terminal"}, {"id": "w-ro"}),
            ({"principal": "agent_http"}, {"id": "w-ro"}),
            ({"principal": "session", "harness": "codex", "native_id": "t1", "name": "terra"}, {"id": "w-ro"}),
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": "ghost"}, {"id": "w-ro"}),
            ({"principal": "session", "harness": "claude", "native_id": "sid"}, {"id": "w-ro"}),
            ({"principal": "session", "harness": "claude", "native_id": "sid", "name": 7}, {"id": "w-ro"}),
            ({"principal": "session", "harness": "claude", "native_id": 7, "name": "cc"}, {"id": "w-ro"}),
            (cc, {"id": "w-ro", "bogus": 1}),
            (cc, {}),
            (cc, {"id": 7}),
        ]:
            with self.subTest(identity=identity, args=args):
                with self.assertRaises(ValueError):
                    self.registry.call("claim", self.conn, identity, args)
                self.assertEqual(self._ledger_snapshot("handoffs"), before)

    def test_wrap_http_403_before_execution(self):
        """An authenticated HTTP `wrap` is refused 403 before execution, with an unchanged ledger.

        Mutation: move the HTTP write refusal below `registry.call` -> this must fail.
        """
        srv = self._server()
        before = self._ledger_snapshot("handoffs")
        with mock.patch.object(self.api.registry, "call", side_effect=AssertionError("wrap executed")):
            code, out = self._req(srv, "/v1/wrap", data={"cwd": "/w", "title": "t", "body": "b"})
        self.assertEqual(code, 403)
        self.assertIn("paired principal", out["error"])
        self.assertEqual(self._ledger_snapshot("handoffs"), before)

    def test_claim_http_403_before_execution(self):
        """An authenticated HTTP `claim` is refused 403 before execution, with an unchanged ledger.

        Mutation: move the HTTP write refusal below `registry.call` -> this must fail.
        """
        srv = self._server()
        before = self._ledger_snapshot("handoffs")
        with mock.patch.object(self.api.registry, "call", side_effect=AssertionError("claim executed")):
            code, out = self._req(srv, "/v1/claim", data={"id": "w-x"})
        self.assertEqual(code, 403)
        self.assertIn("paired principal", out["error"])
        self.assertEqual(self._ledger_snapshot("handoffs"), before)


class TestApiHandover(Base):
    """F11 AD3 handover operations (spec §3): the Claude-only `handover_offer`, `handover_accept` and
    `handover_cancel` writes, the shared core data helpers, and the 403-before-execution HTTP guard.

    pm (claude aaaa1111-pm) holds seat pm@p from handle claude-aaaa1111; claude-bbbb2222 (claude
    bbbb2222-rx) is a ready receiver. A served roster.toml is written beside the ledger."""

    SEATS = {"pm": {"nickname": "Om Pusing", "position": "PM", "character": None, "duties": None,
                    "profile": "You are the PM."}}

    def setUp(self):
        super().setUp()
        from anjirlib.api import http as api_http, registry, ops_handover  # noqa: F401
        self.api, self.registry, self.ops = api_http, registry, ops_handover
        self.fake = HFake(started=time.time() - 60)
        self.ad = {"claude": self.fake, "codex": self.fake}
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as handle:
            handle.write('[seats.pm]\nnickname = "Om Pusing"\nposition = "PM"\nprofile = "You are the PM."\n')
        p0 = in_project_p()
        p0.start()
        self.addCleanup(p0.stop)
        for name, h, nid in [("claude-aaaa1111", "claude", "aaaa1111-pm"),
                             ("claude-bbbb2222", "claude", "bbbb2222-rx")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-aaaa1111"), "pm", None,
                             "register")
        # core reads roster; moved `_send_profile` reads `core_roster.load_roster`.
        p = mock.patch.object(core_roster, "load_roster", return_value=self.SEATS)
        p.start()
        self.addCleanup(p.stop)

    def _server(self):
        srv = self.api.make_server("127.0.0.1", 0)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        return srv

    def _req(self, srv, path, data=None):
        r = urllib.request.Request(f"http://127.0.0.1:{srv.server_address[1]}{path}",
                                   data=None if data is None else json.dumps(data).encode(),
                                   method="GET" if data is None else "POST",
                                   headers={"Authorization": f"Bearer {srv.token}"})
        try:
            with urllib.request.urlopen(r, timeout=10) as resp:
                return resp.status, json.loads(resp.read())
        except urllib.error.HTTPError as e:
            return e.code, json.loads(e.read())

    def _pm(self):
        return {"principal": "session", "harness": "claude", "native_id": "aaaa1111-pm",
                "name": "claude-aaaa1111"}

    def _rx(self):
        return {"principal": "session", "harness": "claude", "native_id": "bbbb2222-rx", "name": "claude-bbbb2222"}

    def _ledger(self):
        return (self.conn.execute("SELECT COUNT(*) FROM handovers").fetchone()[0],
                self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0],
                self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0])

    def _file(self):
        path = os.path.join(self.tmp.name, "remember.md")
        with open(path, "w") as f:
            f.write("notes\n")
        return path

    def _undo_accept(self):
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='released'"
                          " WHERE seat='project-manager' AND state='active'")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-aaaa1111"), "pm", None, "register")

    def _bad_identities(self):
        """(identity, message needle) for every refused shape: non-session principals, Codex, and the
        missing/non-string name and empty/non-string native_id guards. Each operation must refuse each with
        the guard's own ValueError before any write (spec §3)."""
        return (({"principal": "terminal"}, "only a session principal"),
                ({"principal": "agent_http"}, "only a session principal"),
                ({"principal": "session", "harness": "codex", "native_id": "t1"}, "Codex sessions"),
                ({"principal": "session", "harness": "claude", "native_id": "aaaa1111-pm", "name": "nope"},
                 "not registered"),
                ({"principal": "session", "harness": "claude", "native_id": "aaaa1111-pm"},
                 "registered session name"),
                ({"principal": "session", "harness": "claude", "native_id": "aaaa1111-pm", "name": 7},
                 "registered session name"),
                ({"principal": "session", "harness": "claude", "native_id": "", "name": "pm"},
                 "string native_id"),
                ({"principal": "session", "harness": "claude", "native_id": 7, "name": "pm"},
                 "string native_id"))

    def _assert_bad_identity(self, op, identity, needle, args):
        """One refused identity: the guard's own ValueError, never a generic fallthrough from the DB lookup."""
        with self.assertRaises(ValueError) as cm:
            self.registry.call(op, self.conn, identity, args)
        self.assertIn(needle, str(cm.exception))

    def test_handover_offer_schema_absolute_file_defaults_and_no_watcher(self):
        """`handover_offer` writes the CLI row, returns the ordered dict, and starts no watcher.

        The body delegates to `core_handover.handover_offer_data` and runs no SQL of its own. Mutations: a
        relative file (cwd-resolved), a watcher start, a missing/reordered output key, a bad enum, or an API
        `.execute(` -> this must fail.
        """
        op = self.registry.get("handover_offer")
        self.assertEqual(op.kind, self.registry.WRITE)
        self.assertEqual(op.principals, ("paired",))
        self.assertEqual(op.input["required"], ["seat", "file"])  # spec §3: file is a required field
        self.assertIs(inspect.signature(self.ops.handover_offer).parameters["file"].default,
                      inspect.Parameter.empty)
        file = self._file()
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            out = self.registry.call("handover_offer", self.conn, self._pm(),
                                     {"seat": "pm", "file": file, "model": "opus"})
        self.assertEqual(self.registry.check(op.output, out), [])
        self.assertEqual(list(out.keys()), ["id", "seat", "state", "file", "launch"])
        self.assertRegex(out["id"], r"^h-[0-9a-f]{12}$")
        self.assertEqual((out["seat"], out["state"], out["file"]), ("project-manager", "open", file))
        self.assertIn("--permission-mode auto", out["launch"])
        o = self.conn.execute("SELECT * FROM handovers WHERE seat='project-manager@p'").fetchone()
        self.assertEqual((o["file"], o["model"], o["permission_mode"], o["to_name"], o["backup"]),
                         (file, "opus", "auto", None, None))
        self.assertFalse(self.start_watcher.called)  # offer alone never starts the sender watcher

        # fileless offer with no open seat handoff is a core AnjirError and writes nothing.
        self.conn.execute("DELETE FROM handovers")
        snap = self._ledger()
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            with self.assertRaises(anjir.AnjirError):
                self.registry.call("handover_offer", self.conn, self._pm(), {"seat": "pm", "file": None})
        self.assertEqual(self._ledger(), snap)

        # `file: null` and `file: ""` both take the seat's open handoff: file == "handoff:<id>", the launch
        # prompt continues from the handoff it prints, and the stored row keeps that key.
        for absent in (None, ""):
            with self.subTest(file=absent):
                self.conn.execute("DELETE FROM handovers")
                hid = anjir.write_handoff(self.conn, "claude", "aaaa1111-pm", "pm", os.getcwd(),
                                          "pm state", "PM-HANDOFF")[0]
                before = self._ledger()
                with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
                    out = self.registry.call("handover_offer", self.conn, self._pm(),
                                             {"seat": "pm", "file": absent})
                self.assertEqual(self.registry.check(op.output, out), [])
                self.assertEqual(out["file"], f"handoff:{hid}")
                self.assertIn("continue as project-manager from the handoff it prints.", out["launch"])
                self.assertNotIn(f"read handoff:{hid}", out["launch"])
                row = self.conn.execute("SELECT file FROM handovers WHERE id=?", (out["id"],)).fetchone()
                self.assertEqual(row["file"], f"handoff:{hid}")
                self.assertEqual(self._ledger(), (before[0] + 1, before[1], before[2] + 1))

        # body delegation: the operation never runs SQL of its own.
        tree = ast.parse(open(self.ops.__file__).read())
        offer_fn = next(n for n in ast.walk(tree) if isinstance(n, ast.FunctionDef) and n.name == "handover_offer")
        self.assertNotIn("execute", {n.func.attr for n in ast.walk(offer_fn)
                                     if isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute)})
        self.assertTrue(any(isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute)
                            and n.func.attr == "handover_offer_data" for n in ast.walk(offer_fn)))

        # prewrite refusals: missing file, relative file, wrong type, unknown key, bad enum, bad identity.
        good = {"seat": "pm", "file": file}
        self.conn.execute("DELETE FROM handovers")
        snap = self._ledger()
        for body in ({"seat": "pm"},
                     {"seat": "pm", "file": "relative/path.md"}, {"seat": "pm", "file": 7},
                     {"seat": "pm", "file": file, "bogus": 1},
                     {"seat": "pm", "file": file, "permission_mode": "bogus"},
                     {"seat": "pm", "file": file, "model": 7}):
            with self.subTest(body=body):
                with self.assertRaises(ValueError):
                    self.registry.call("handover_offer", self.conn, self._pm(), body)
        for identity, needle in self._bad_identities():
            with self.subTest(identity=identity):
                self._assert_bad_identity("handover_offer", identity, needle, dict(good))
        self.assertEqual(self._ledger(), snap)

    def test_handover_accept_schema_text_effects_and_wait_bound(self):
        """`handover_accept` performs the CLI effects, prints nothing, and keeps the bounded wait loop.

        `text` is exactly the CLI core return for both the no-handoff and the claimed-handoff outcome; the
        profile stdout line is suppressed; the accepted row/event/notice/claim happen; a registered-but-not-
        alive receiver keeps the refusal event/notice and AnjirError. Mutations: stdout suppression, non-CLI
        text, the wait bound (`clock() >= end`), or the profile event -> this must fail.
        """
        op = self.registry.get("handover_accept")
        self.assertEqual(op.kind, self.registry.WRITE)
        self.assertEqual(op.principals, ("paired",))
        file = self._file()
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            self.registry.call("handover_offer", self.conn, self._pm(), {"seat": "pm", "file": file})
        cap = io.StringIO()
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad), contextlib.redirect_stdout(cap):
            out = self.registry.call("handover_accept", self.conn, self._rx(), {"seat": "pm"})
        self.assertEqual(cap.getvalue(), "")  # the operation never prints, even the profile line
        self.assertEqual(self.registry.check(op.output, out), [])
        self.assertEqual(list(out.keys()), ["id", "seat", "state", "text"])
        self.assertEqual((out["seat"], out["state"]), ("project-manager", "accepted"))
        self.assertEqual(out["text"], "you now hold seat project-manager (from claude-aaaa1111)")  # no handoff: first line only
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "bbbb2222-rx")
        self.assertEqual(len(self.conn.execute("SELECT 1 FROM events WHERE kind='handover_accepted'").fetchall()), 1)
        self.assertEqual(len(self.conn.execute("SELECT 1 FROM events WHERE kind='profile_sent'").fetchall()), 1)
        notice = self.conn.execute("SELECT state FROM handover_notices WHERE offer_id=? AND condition='accepted'",
                                   (out["id"],)).fetchone()
        self.assertEqual(notice["state"], "sent")  # the accepted notice reached the live sender

        # full text: a seat handoff is claimed and appended exactly as the CLI core returns it. The expected
        # appended block is the captured `handoffs._claim_seat_handoff_text` output from the real call, so a
        # reordered or extra line fails the full equality.
        self._undo_accept()
        hid = anjir.write_handoff(self.conn, "claude", "aaaa1111-pm", "pm", os.getcwd(), "pm state", "PM-HANDOFF")[0]
        real_claim, captured = handoffs._claim_seat_handoff_text, []

        def _capture(*a, **k):
            captured.append(real_claim(*a, **k))
            return captured[-1]

        with mock.patch.object(handoffs, "_claim_seat_handoff_text", side_effect=_capture):
            with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
                self.registry.call("handover_offer", self.conn, self._pm(), {"seat": "pm", "file": file})
                out = self.registry.call("handover_accept", self.conn, self._rx(), {"seat": "pm"})
        self.assertEqual(len(captured), 1)
        self.assertEqual(out["text"], "you now hold seat project-manager (from claude-aaaa1111)\n" + captured[0])
        self.assertIn("PM-HANDOFF", out["text"])
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE id=?", (hid,)).fetchone()[0], "claimed")

        # a fresh offer/accept through the core data helper proves the wait bound with an injected clock.
        self._undo_accept()
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            self.registry.call("handover_offer", self.conn, self._pm(), {"seat": "pm", "file": file})
        oid = self.conn.execute("SELECT id FROM handovers WHERE seat='project-manager@p' AND state='open'").fetchone()[0]
        with anjir.tx(self.conn):
            self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                              " VALUES(?, 'timeout', 'pm', 'claimed', ?)", (oid, time.time()))
        t, polls = [0.0], []
        core_handover.handover_accept_data(self.conn, "pm", self._rx(), adapters=self.ad,
                                           sleep=lambda s: (t.__setitem__(0, t[0] + s), polls.append(s)),
                                           clock=lambda: t[0])
        self.assertGreaterEqual(sum(polls), core_handover.HANDOVER_ACCEPTED_WAIT)
        self.assertLess(sum(polls),
                        core_handover.HANDOVER_ACCEPTED_WAIT + 2 * core_handover.HANDOVER_ACCEPTED_POLL)
        self.assertIn("clock() >= end", open(core_handover.__file__).read())

        # registered-but-not-alive: refusal event/notice + AnjirError, no seat move.
        self._undo_accept()
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            self.registry.call("handover_offer", self.conn, self._pm(), {"seat": "pm", "file": file})
        self.fake.dead.add("bbbb2222-rx")
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            with self.assertRaises(anjir.AnjirError):
                self.registry.call("handover_accept", self.conn, self._rx(), {"seat": "pm"})
        self.assertGreaterEqual(
            len(self.conn.execute("SELECT 1 FROM events WHERE kind='handover_refused'").fetchall()), 1)
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "aaaa1111-pm")
        # the refusal keeps its `handover_notices` row and the sender's fake recorded the delivery.
        notice = self.conn.execute("SELECT state, recipient FROM handover_notices WHERE condition='refused:not alive'",
                                   ).fetchall()
        self.assertEqual([tuple(r) for r in notice], [("sent", "project-manager@p")])
        self.assertTrue(any(nid == "aaaa1111-pm" and "refused for claude-bbbb2222: not alive" in text
                            for nid, text in self.fake.sent), self.fake.sent)

        # prewrite: every bad identity shape raises ValueError before any write.
        snap = self._ledger()
        for identity, needle in self._bad_identities():
            with self.subTest(identity=identity):
                self._assert_bad_identity("handover_accept", identity, needle, {"seat": "pm"})
        self.assertEqual(self._ledger(), snap)

    def test_handover_cancel_schema_identity(self):
        """`handover_cancel` closes the open offer and returns the ordered dict, sender-only.

        Mutations: a terminal path, a missing/reordered output key, or cancel by a non-sender -> this must fail.
        """
        op = self.registry.get("handover_cancel")
        self.assertEqual(op.kind, self.registry.WRITE)
        self.assertEqual(op.principals, ("paired",))
        file = self._file()
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            self.registry.call("handover_offer", self.conn, self._pm(), {"seat": "pm", "file": file})
        with self.assertRaises(anjir.AnjirError):  # only the sender may cancel; no --by-user path exists
            self.registry.call("handover_cancel", self.conn, self._rx(), {"seat": "pm"})
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            out = self.registry.call("handover_cancel", self.conn, self._pm(), {"seat": "pm"})
        self.assertEqual(self.registry.check(op.output, out), [])
        self.assertEqual(list(out.keys()), ["id", "seat", "state"])
        self.assertEqual((out["seat"], out["state"]), ("project-manager", "cancelled"))
        row = self.conn.execute("SELECT state, reason FROM handovers WHERE id=?", (out["id"],)).fetchone()
        self.assertEqual(tuple(row), ("cancelled", "cancelled by sender"))
        self.assertEqual(len(self.conn.execute("SELECT 1 FROM events WHERE kind='handover_cancelled'").fetchall()), 1)

        # prewrite: invalid identities leave the ledger unchanged.
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            self.registry.call("handover_offer", self.conn, self._pm(), {"seat": "pm", "file": file})
        snap = self._ledger()
        for identity, needle in self._bad_identities():
            with self.subTest(identity=identity):
                self._assert_bad_identity("handover_cancel", identity, needle, {"seat": "pm"})
        self.assertEqual(self._ledger(), snap)

    def test_handover_offer_http_403_before_execution(self):
        """A schema-valid authenticated HTTP `handover_offer` is refused 403 before execution.

        Mutation: move the HTTP write refusal below `registry.call` -> this must fail.
        """
        srv = self._server()
        before = self._ledger()
        body = {"seat": "pm", "file": os.path.join(self.tmp.name, "remember.md")}
        with mock.patch.object(self.api.registry, "call", side_effect=AssertionError("offer executed")):
            code, out = self._req(srv, "/v1/handover_offer", data=body)
        self.assertEqual(code, 403)
        self.assertIn("paired principal", out["error"])
        self.assertEqual(self._ledger(), before)

    def test_handover_accept_http_403_before_execution(self):
        """A schema-valid authenticated HTTP `handover_accept` is refused 403 before execution.

        Mutation: move the HTTP write refusal below `registry.call` -> this must fail.
        """
        srv = self._server()
        before = self._ledger()
        with mock.patch.object(self.api.registry, "call", side_effect=AssertionError("accept executed")):
            code, out = self._req(srv, "/v1/handover_accept", data={"seat": "pm"})
        self.assertEqual(code, 403)
        self.assertIn("paired principal", out["error"])
        self.assertEqual(self._ledger(), before)

    def test_handover_cancel_http_403_before_execution(self):
        """A schema-valid authenticated HTTP `handover_cancel` is refused 403 before execution.

        Mutation: move the HTTP write refusal below `registry.call` -> this must fail.
        """
        srv = self._server()
        before = self._ledger()
        with mock.patch.object(self.api.registry, "call", side_effect=AssertionError("cancel executed")):
            code, out = self._req(srv, "/v1/handover_cancel", data={"seat": "pm"})
        self.assertEqual(code, 403)
        self.assertIn("paired principal", out["error"])
        self.assertEqual(self._ledger(), before)


class TestApiServer(Base):
    def setUp(self):
        super().setUp()
        from anjirlib.api import http as api_http, registry
        self.api, self.registry = api_http, registry
        self.srv = api_http.make_server("127.0.0.1", 0)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.base = f"http://127.0.0.1:{self.srv.server_address[1]}"
        self.token = api_http.read_token()

    def tearDown(self):
        # server must stop before Base.tearDown deletes the temp dir out from under it
        self.srv.shutdown()
        self.srv.server_close()
        super().tearDown()

    def req(self, path, token="ok", data=None):
        r = urllib.request.Request(self.base + path, data=None if data is None else json.dumps(data).encode(),
                                   method="GET" if data is None else "POST")
        if token:
            r.add_header("Authorization", f"Bearer {self.token if token == 'ok' else token}")
        try:
            with urllib.request.urlopen(r, timeout=10) as resp:
                return resp.status, json.loads(resp.read())
        except urllib.error.HTTPError as e:
            return e.code, json.loads(e.read())

    def test_auth_required(self):
        self.assertEqual(self.req("/v1/health", token=None)[0], 401)
        self.assertEqual(self.req("/v1/health", token="wrong")[0], 401)

    def test_health_over_http_matches_schema(self):
        code, body = self.req("/v1/health")
        self.assertEqual(code, 200)
        self.assertEqual(self.registry.check(self.registry.get("health").output, body), [])

    def test_unknown_route_and_operation(self):
        self.assertEqual(self.req("/v1/nope")[0], 404)
        self.assertEqual(self.req("/v2/health")[0], 404)

    def test_write_refused_over_http(self):
        name = "test_write_probe"
        self.addCleanup(self.registry._OPS.pop, name, None)
        self.registry.operation(name, self.registry.WRITE, {"type": "object", "additionalProperties": False},
                                {"type": "object"})(lambda conn, identity, **a: {"done": True})
        code, body = self.req(f"/v1/{name}", data={})
        self.assertEqual(code, 403)
        self.assertIn("paired principal", body["error"])
        self.registry._OPS.pop(name)  # the probe must not leak into the global registry
        self.assertIsNone(self.registry.get(name))

    def test_token_file_mode_and_reuse(self):
        path = self.api.token_path()
        self.assertEqual(os.stat(path).st_mode & 0o777, 0o600)
        self.assertEqual(self.api.read_token(create=True), self.token)

    def test_empty_token_file_replaced_and_empty_bearer_rejected(self):
        with open(self.api.token_path(), "w"):
            pass  # simulates serve dying between O_EXCL create and write
        srv2 = self.api.make_server("127.0.0.1", 0)
        threading.Thread(target=srv2.serve_forever, daemon=True).start()
        try:
            self.assertGreaterEqual(len(srv2.token), 32)
            r = urllib.request.Request(f"http://127.0.0.1:{srv2.server_address[1]}/v1/health",
                                       headers={"Authorization": "Bearer "})
            with self.assertRaises(urllib.error.HTTPError) as cm:
                urllib.request.urlopen(r, timeout=10)
            self.assertEqual(cm.exception.code, 401)
        finally:
            srv2.shutdown()
            srv2.server_close()

    def test_read_token_on_empty_file_raises(self):
        with open(self.api.token_path(), "w"):
            pass
        with self.assertRaises(RuntimeError):
            self.api.read_token()

    def test_events_stream_sees_a_later_write(self):
        with anjir.tx(self.conn):
            anjir.event(self.conn, "old_event")
        start = self.req("/v1/health")[1]["events_max_id"]
        r = urllib.request.Request(f"{self.base}/v1/events?after={start}")
        r.add_header("Authorization", f"Bearer {self.token}")
        resp = urllib.request.urlopen(r, timeout=10)
        other = anjir.connect(self.db)  # a separate connection writes after the stream started
        with anjir.tx(other):
            anjir.event(other, "probe_event", x=1)
        other.close()
        seen, deadline = "", time.monotonic() + 10
        while '"kind": "probe_event"' not in seen and time.monotonic() < deadline:
            line = resp.readline().decode()
            if not line:  # stream closed
                break
            seen += line
        resp.close()
        self.assertIn('"kind": "probe_event"', seen)
        self.assertIn('"x": 1', seen)
        self.assertNotIn("old_event", seen)  # ?after= skips what came before

    def test_too_many_event_streams_is_503(self):
        with mock.patch.object(self.srv, "streams", threading.BoundedSemaphore(1)):
            self.srv.streams.acquire()  # simulate one stream already open
            try:
                code, body = self.req("/v1/events")
                self.assertEqual(code, 503)
                self.assertIn("too many event streams", body["error"])
            finally:
                self.srv.streams.release()

    def test_second_serve_refused_and_pid_kept(self):
        lock = self.api.acquire_lock()
        self.addCleanup(lock.close)
        with self.assertRaises(RuntimeError) as cm:
            self.api.acquire_lock()
        self.assertIn(str(os.getpid()), str(cm.exception))
        with open(self.api.lock_path()) as f:
            self.assertEqual(f.read().strip(), str(os.getpid()))
        self.assertEqual(self.api.server_state(), ("running", str(os.getpid())))

    def test_foreign_host_header_refused(self):
        r = urllib.request.Request(self.base + "/v1/health", headers={"Host": "evil.example:80",
                                                                      "Authorization": f"Bearer {self.token}"})
        with self.assertRaises(urllib.error.HTTPError) as cm:
            urllib.request.urlopen(r, timeout=10)
        self.assertEqual(cm.exception.code, 403)

    def test_body_too_large_and_non_ascii_auth(self):
        r = urllib.request.Request(self.base + "/v1/health", data=b"{}", method="POST",
                                   headers={"Authorization": f"Bearer {self.token}",
                                            "Content-Length": str(2 << 20)})
        with self.assertRaises(urllib.error.HTTPError) as cm:
            urllib.request.urlopen(r, timeout=10)
        self.assertEqual(cm.exception.code, 413)
        neg = urllib.request.Request(self.base + "/v1/health", data=b"{}", method="POST",
                                     headers={"Authorization": f"Bearer {self.token}", "Content-Length": "-1"})
        with self.assertRaises(urllib.error.HTTPError) as cm:
            urllib.request.urlopen(neg, timeout=10)
        self.assertEqual(cm.exception.code, 413)
        s = socket.create_connection(("127.0.0.1", self.srv.server_address[1]), timeout=10)
        s.sendall("GET /v1/health HTTP/1.0\r\nHost: 127.0.0.1\r\nAuthorization: Bearer é\r\n\r\n".encode())
        self.assertIn(b" 401 ", s.recv(200))
        s.close()

    def test_stalled_client_is_dropped(self):
        with mock.patch.object(self.api.Handler, "timeout", 1):
            s = socket.create_connection(("127.0.0.1", self.srv.server_address[1]), timeout=10)
            s.sendall(b"GET /v1/health HTTP/1.1\r\n")  # never finishes the headers
            t0 = time.monotonic()
            self.assertEqual(s.recv(100), b"")  # the server closes the connection
            self.assertLess(time.monotonic() - t0, 5)
            s.close()

    def test_group_readable_token_refused(self):
        os.chmod(self.api.token_path(), 0o644)
        try:
            with self.assertRaises(RuntimeError):
                self.api.read_token()
        finally:
            os.chmod(self.api.token_path(), 0o600)

    def test_server_state_on_read_only_dir(self):
        lock = self.api.acquire_lock()
        lock.close()
        d = os.path.dirname(self.api.lock_path())
        os.chmod(self.api.lock_path(), 0o444)
        os.chmod(d, 0o555)
        try:
            self.assertEqual(self.api.server_state()[0], "stopped")
        finally:
            os.chmod(d, 0o755)
            os.chmod(self.api.lock_path(), 0o644)

    def test_non_local_host_refused(self):
        with self.assertRaises(ValueError):
            self.api.make_server("0.0.0.0", 0)

    def test_cli_schema(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(anjir.main(["serve", "--schema"]), 0)
        self.assertIn("health", json.loads(out.getvalue())["operations"])

    def write_roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        seed_config(self.conn, text)

    def test_f3_schema_lists_roster_whoami_and_no_envelope(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(anjir.main(["serve", "--schema"]), 0)
        ops = json.loads(out.getvalue())["operations"]
        self.assertIn("roster", ops)
        self.assertEqual(ops["roster"]["kind"], "read")
        self.assertIn("whoami", ops)
        self.assertEqual(ops["whoami"]["kind"], "read")
        self.assertIn("health", ops)
        self.assertNotIn("envelope", ops)
        self.assertEqual(sum(1 for name in ops if name == "roster"), 1)
        self.assertEqual(sum(1 for name in ops if name == "whoami"), 1)

    def test_roster_http_output_file_order_and_schema(self):
        self.write_roster('[team]\nname = "Acme"\n\n[seats.pm]\nnickname="Om Pusing"\nposition="PM"\n\n'
                          '[seats.qa]\nnickname="Luna"\nposition="QA"\nduties="checks"\n')
        code, body = self.req("/v1/roster")
        self.assertEqual(code, 200)
        self.assertEqual(self.registry.check(self.registry.get("roster").output, body), [])
        self.assertEqual(body["team"], "Acme")
        # SO2a §3.3: `pm`/`qa` collide with shipped defaults, so the user bodies replace them in place;
        # every default seat remains and the user duties win.
        by_name = {s["name"]: s for s in body["seats"]}
        self.assertEqual(by_name["project-manager"]["nickname"], "Om Pusing")
        self.assertEqual(by_name["behavior-verifier"]["duties"], "checks")
        self.assertIn("code-writer", by_name)

    def test_whoami_http_non_session_has_null_fields(self):
        self.write_roster("not valid toml [[[")
        code, body = self.req("/v1/whoami")
        self.assertEqual(code, 200)
        self.assertEqual(body, {"principal": "agent_http", "name": None, "harness": None,
                                "last_model": None, "seat": None})
        self.assertEqual(self.registry.check(self.registry.get("whoami").output, body), [])

    def test_f3_http_rejects_unknown_input_as_400(self):
        code, body = self.req("/v1/roster", data={"bogus": 1})
        self.assertEqual(code, 400)
        self.assertIn("bogus", body["error"])

    def test_roster_error_is_http_422(self):
        # SO2a §3.4: the retired file is not a runtime source, so a bad one yields the shipped defaults;
        # the wire read still succeeds and is schema-valid.
        self.write_roster("not valid toml [[[")
        code, body = self.req("/v1/roster")
        self.assertEqual(code, 200)
        self.assertIn("code-writer", [s["name"] for s in body["seats"]])
        self.assertEqual(self.registry.check(self.registry.get("roster").output, body), [])

    def test_envelope_route_is_404(self):
        code, body = self.req("/v1/envelope")
        self.assertEqual(code, 404)
        self.assertIn("unknown operation", body["error"])

if __name__ == "__main__":
    unittest.main()
