"""PI-N1 Tasks 1-2: the five identity-bound core writes opened to a registered Pi session, and the
one-request JSON CLI edge that carries them (`anjir operation --request -`).

Seat fixtures come from the shipped defaults plus `support.seed_config`; no `roster.toml` is written. Two Pi
sessions are registered in the fixture project `p`: `pi-aaaa1111` (native `aaaa1111-pi`) holds seat `project-manager@p`,
and `pi-bbbbbbbb` (native `bbbb2222-pi`) is a ready receiver holding no seat. A Claude session
(`claude-cccc3333`) keeps the existing Claude behavior covered. `TestOperationCLI` drives the CLI edge
in-process, except its one dispatch case, which runs the checkout `anjir.py` as a child.
"""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes
import hashlib
import anjirlib.api.http  # noqa: F401  registers every operation, exactly as the HTTP/schema edge does
import anjirlib.api.ops_handoffs  # noqa: F401  the two changed operation modules
import anjirlib.api.ops_handover  # noqa: F401
import anjirlib.api.registry as registry
import anjirlib.cli.operation as operation  # PI-N1 Task 2: the JSON edge under test
import anjirlib.core.handover as core_handover
import anjirlib.core.occupancy as occupancy
from anjirlib.core import identity

ENTRY = os.path.abspath(anjir.__file__)  # the checkout `anjir.py` the child CLI must run

ACCEPT_FILE_TAIL = "then read {file} and continue as project-manager."
ACCEPT_FILELESS_TAIL = "then continue as project-manager from the handoff it prints."


class PiWorld(Base):
    """Task 1/2 fixture (no test methods of its own): two registered Pi sessions in project `p`, the pm seat
    held by `pi-aaaa1111`, a ready receiver `pi-bbbbbbbb`, a Claude session, a Codex row and fake adapters."""

    def setUp(self):
        super().setUp()
        p0 = in_project_p()  # binds resolve to the fixture project p
        p0.start()
        self.addCleanup(p0.stop)
        seed_config(self.conn)  # a valid user layer; the shipped defaults supply the seats
        self.fake = HFake(started=time.time() - 60)
        self.ad = {"claude": self.fake, "codex": self.fake, "pi": self.fake}
        self.pm_nid, self.rx_nid, self.cc_nid = "aaaa1111-pi", "bbbb2222-pi", "cccc3333-rx"
        for name, harness, nid in (("pi-aaaa1111", "pi", self.pm_nid),
                                   ("pi-bbbbbbbb", "pi", self.rx_nid),
                                   ("claude-cccc3333", "claude", self.cc_nid),
                                   ("terra", "codex", "t1")):
            anjir.upsert_session(self.conn, name, harness, nid, None, "/w", "prov/mid", "extension",
                                 adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        with anjir.tx(self.conn):  # the pm seat is an active occupancy of the Pi holder, not a session name
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "pi-aaaa1111"), "project-manager", None,
                             "register")
        self.file = os.path.join(self.tmp.name, "remember.md")
        with open(self.file, "w") as f:
            f.write("notes\n")

    # -- helpers -----------------------------------------------------------------------------------
    def pi(self):
        return identity.from_env(self.conn, {"PI_SESSION_ID": self.pm_nid})

    def rx(self):
        return identity.from_env(self.conn, {"PI_SESSION_ID": self.rx_nid})

    def cc(self):
        return identity.from_env(self.conn, {"CLAUDE_CODE_SESSION_ID": self.cc_nid})

    def _adapters(self):
        return mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad)

    def offer(self, **kw):
        kw.setdefault("seat", "project-manager")
        kw.setdefault("file", self.file)
        return registry.call("handover_offer", self.conn, self.pi(), kw)

    def _ledger(self):
        return (self.conn.execute("SELECT COUNT(*) FROM handovers").fetchone()[0],
                self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0],
                self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0])

    def _schema_ok(self, op, out):
        self.assertEqual(registry.check(registry.get(op).output, out), [])
        self.assertEqual(list(out.keys()), registry.get(op).output["required"])

class TestPiWrites(PiWorld):
    """R2/R11 (AC1, AC2): `wrap`, `claim`, `handover_offer`, `handover_accept` and `handover_cancel`
    accept a registered, string-named Pi session with the same rules as Claude, while the Codex
    direct-operation refusal and every existing core refusal stay in place."""

    def test_opened_writes(self):
        """A registered Pi session performs all five writes through the existing helpers.

        Each operation output matches its registry schema, the rows land in the existing ledgers, and the
        accept transfers exactly one occupancy to the receiver. Mutation: a Claude-only guard, a bypassed
        registered native/name check, a permission tail on the Pi launch, or an accept that does not move
        occupancy -> this must fail.
        """
        with self._adapters():
            with self.subTest(op="wrap"):
                out = registry.call("wrap", self.conn, self.pi(),
                                    {"cwd": "/w", "title": "pm state", "body": "PM-HANDOFF"})
                self._schema_ok("wrap", out)
                self.assertEqual(out["state"], "open")
                row = self.conn.execute("SELECT * FROM handoffs WHERE id=?", (out["id"],)).fetchone()
                self.assertEqual((row["author_harness"], row["author_native"], row["author_name"],
                                  row["title"], row["body"]),
                                 ("pi", self.pm_nid, "project-manager@p", "pm state", "PM-HANDOFF"))
                self.assertEqual(len(self.conn.execute(
                    "SELECT 1 FROM events WHERE kind='handoff_written'").fetchall()), 1)
                hid = out["id"]

            with self.subTest(op="claim"):
                out = registry.call("claim", self.conn, self.rx(), {"id": hid})
                self._schema_ok("claim", out)
                self.assertEqual((out["state"], out["claimed"]), ("claimed", True))
                self.assertIn("PM-HANDOFF", out["text"])
                row = self.conn.execute("SELECT * FROM handoffs WHERE id=?", (hid,)).fetchone()
                self.assertEqual((row["state"], row["claimed_harness"], row["claimed_native"]),
                                 ("claimed", "pi", self.rx_nid))
                again = registry.call("claim", self.conn, self.pi(), {"id": hid})
                self.assertEqual((again["state"], again["claimed"]), ("claimed_by_other", False))

            with self.subTest(op="handover_offer"):
                out = self.offer(model="provider/id")
                self._schema_ok("handover_offer", out)
                self.assertEqual((out["seat"], out["state"], out["file"]), ("project-manager", "open", self.file))
                self.assertTrue(out["launch"].startswith("pi --model provider/id "))
                self.assertNotIn("--permission-mode", out["launch"])
                row = self.conn.execute("SELECT * FROM handovers WHERE id=?", (out["id"],)).fetchone()
                self.assertEqual((row["seat"], row["from_name"], row["from_harness"], row["from_native"],
                                  row["state"], row["permission_mode"]),
                                 ("project-manager@p", "pi-aaaa1111", "pi", self.pm_nid, "open", "auto"))
                self.assertEqual(len(self.conn.execute(
                    "SELECT 1 FROM events WHERE kind='handover_offered'").fetchall()), 1)

            with self.subTest(op="handover_cancel"):
                out = registry.call("handover_cancel", self.conn, self.pi(), {"seat": "project-manager"})
                self._schema_ok("handover_cancel", out)
                self.assertEqual(out["state"], "cancelled")
                row = self.conn.execute("SELECT * FROM handovers WHERE id=?", (out["id"],)).fetchone()
                self.assertEqual((row["state"], row["reason"]), ("cancelled", "cancelled by sender"))

            with self.subTest(op="handover_accept"):
                offered = self.offer()
                out = registry.call("handover_accept", self.conn, self.rx(), {"seat": "project-manager"})
                self._schema_ok("handover_accept", out)
                self.assertEqual((out["id"], out["seat"], out["state"]),
                                 (offered["id"], "project-manager", "accepted"))
                self.assertTrue(out["text"].startswith("you now hold seat project-manager (from "), out["text"])
                active = self.conn.execute(
                    "SELECT harness, native_id FROM occupancies WHERE seat='project-manager' AND state='active'").fetchall()
                self.assertEqual([(r["harness"], r["native_id"]) for r in active], [("pi", self.rx_nid)])
                self.assertEqual(len(self.conn.execute(
                    "SELECT 1 FROM events WHERE kind='handover_accepted'").fetchall()), 1)

    def test_identity_refusals(self):
        """Missing/name/native mismatch, terminal, agent and Codex identities are refused before any write.

        Every one of the five operations raises the guard's own ValueError with the ledger unchanged, while
        a registered Claude session keeps its existing success path (including its permission-mode tail).
        """
        args = {"wrap": {"cwd": "/w", "title": "t", "body": "b"},
                "claim": {"id": "w-missing"},
                "handover_offer": {"seat": "project-manager", "file": self.file},
                "handover_accept": {"seat": "project-manager"},
                "handover_cancel": {"seat": "project-manager"}}
        cases = (
            ({"principal": "terminal"}, "only a session principal"),
            ({"principal": "agent_http"}, "only a session principal"),
            ({"principal": "session", "harness": "codex", "native_id": "t1"}, "Codex sessions"),
            ({"principal": "session", "harness": "codex", "native_id": "t1", "name": "terra"},
             "Codex sessions"),
            ({"principal": "session", "harness": "pi", "native_id": self.pm_nid}, "registered session name"),
            ({"principal": "session", "harness": "pi", "native_id": self.pm_nid, "name": "nope"},
             "not registered for this native id"),
            ({"principal": "session", "harness": "pi", "native_id": self.rx_nid, "name": "pi-aaaa1111"},
             "not registered for this native id"),
            ({"principal": "session", "harness": "pi", "native_id": self.cc_nid, "name": "claude-cccc3333"},
             "not registered for this native id"),
            ({"principal": "session", "harness": "pi", "native_id": "", "name": "pi-aaaa1111"},
             "string native_id"),
            ({"principal": "session", "harness": "pi", "native_id": 7, "name": "pi-aaaa1111"},
             "string native_id"),
            ({"principal": "session", "harness": "pi", "native_id": self.pm_nid, "name": 7},
             "registered session name"),
        )
        before = self._ledger()
        for op, body in args.items():
            for ident, needle in cases:
                with self.subTest(op=op, identity=ident):
                    with self.assertRaises(ValueError) as cm:
                        registry.call(op, self.conn, ident, dict(body))
                    self.assertIn(needle, str(cm.exception))
                    self.assertEqual(self._ledger(), before)
        # the Claude success path is unchanged: a wrap and a seat offer with the Claude permission tail.
        with self._adapters():
            out = registry.call("wrap", self.conn, self.cc(), {"cwd": "/w", "title": "t", "body": "b"})
            self._schema_ok("wrap", out)
            self.assertEqual(self.conn.execute("SELECT author_harness FROM handoffs WHERE id=?",
                                               (out["id"],)).fetchone()[0], "claude")
            with anjir.tx(self.conn):
                occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-cccc3333"), "behavior-verifier", None,
                                 "register")
            cc_offer = registry.call("handover_offer", self.conn, self.cc(),
                                     {"seat": "behavior-verifier", "file": self.file})
            self.assertTrue(cc_offer["launch"].startswith("claude "), cc_offer["launch"])
            self.assertIn("--permission-mode auto", cc_offer["launch"])
            registry.call("handover_cancel", self.conn, self.cc(), {"seat": "behavior-verifier"})

    def test_offer_launch(self):
        """The Pi offer launch is the shipped shape without the Claude-only permission tail.

        File and fileless prompts are exactly spec §3's accept prompt, the provider/id model is quoted, a
        null `to` is allowed, a Pi receiver is allowed, and a non-null non-Pi receiver is refused before
        the insert.
        """
        prompt = ("Run anjir whoami, then run anjir handover accept --seat project-manager, "
                  + ACCEPT_FILE_TAIL.format(file=self.file))
        with self._adapters():
            with self.subTest(case="file"):
                out = self.offer(model="provider/id")
                self.assertEqual(out["launch"], f"pi --model provider/id {shlex.quote(prompt)}")
                self.assertNotIn("--permission-mode", out["launch"])
                self.conn.execute("DELETE FROM handovers")

            with self.subTest(case="quoted-model"):
                out = self.offer(model="prov ider/id x")
                self.assertEqual(out["launch"], f"pi --model 'prov ider/id x' {shlex.quote(prompt)}")
                self.conn.execute("DELETE FROM handovers")

            with self.subTest(case="no-model"):
                out = self.offer()
                self.assertEqual(out["launch"], f"pi {shlex.quote(prompt)}")
                self.conn.execute("DELETE FROM handovers")

            with self.subTest(case="fileless"):
                hid = anjir.write_handoff(self.conn, "pi", self.pm_nid, "project-manager@p", "/w", "pm state",
                                          "PM-HANDOFF")[0]
                out = self.offer(file=None)
                fileless = ("Run anjir whoami, then run anjir handover accept --seat project-manager, "
                            + ACCEPT_FILELESS_TAIL)
                self.assertEqual(out["file"], f"handoff:{hid}")
                self.assertEqual(out["launch"], f"pi {shlex.quote(fileless)}")
                self.assertNotIn("--permission-mode", out["launch"])
                self.conn.execute("DELETE FROM handovers")

            with self.subTest(case="null-to"):
                out = self.offer(to=None)
                self.assertEqual(out["launch"], f"pi {shlex.quote(prompt)}")
                row = self.conn.execute("SELECT to_name FROM handovers WHERE id=?", (out["id"],)).fetchone()
                self.assertIsNone(row["to_name"])
                self.conn.execute("DELETE FROM handovers")

            with self.subTest(case="pi-receiver"):
                out = self.offer(to="pi-bbbbbbbb")
                self.assertEqual(out["launch"], f"pi {shlex.quote(prompt)}")
                row = self.conn.execute("SELECT to_name FROM handovers WHERE id=?", (out["id"],)).fetchone()
                self.assertEqual(row["to_name"], "pi-bbbbbbbb")
                self.conn.execute("DELETE FROM handovers")

            with self.subTest(case="non-pi-receiver"):
                before = self._ledger()
                with self.assertRaises(anjir.AnjirError) as cm:
                    self.offer(to="claude-cccc3333")
                self.assertEqual(cm.exception.code, 2)
                self.assertIn("Pi", str(cm.exception))
                self.assertEqual(self._ledger(), before)

    def test_core_refusals(self):
        """The existing core domain/occupancy refusals survive for a Pi caller.

        A no-seat caller, a seat outside the effective configuration, an already-open offer, a `--to`
        receiver that holds a seat, an occupied accept receiver and a cancel by a non-sender all keep their
        exit-2 `AnjirError` and write nothing.
        """
        with self._adapters():
            with self.subTest(refusal="no-seat"):
                before = self._ledger()
                with self.assertRaises(anjir.AnjirError) as cm:
                    registry.call("handover_offer", self.conn, self.rx(), {"seat": "project-manager", "file": self.file})
                self.assertEqual(cm.exception.code, 2)
                self.assertIn("handover: you do not hold seat project-manager in this project", str(cm.exception))
                self.assertEqual(self._ledger(), before)

            with self.subTest(refusal="not-effective-seat"):
                self.conn.execute(
                    "INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model, state,"
                    " started_at, started_by) VALUES('o-ghost','ghost','p',NULL,'pi',?,NULL,'active',1.0,'test')",
                    (self.rx_nid,))
                before = self._ledger()
                with self.assertRaises(anjir.AnjirError) as cm:
                    registry.call("handover_offer", self.conn, self.rx(), {"seat": "ghost", "file": self.file})
                self.assertEqual(cm.exception.code, 2)
                self.assertIn("handover: ghost is not in the effective configuration of this project; add it "
                              "with `anjir config export DIR; edit DIR; anjir config import DIR`",
                              str(cm.exception))
                self.assertEqual(self._ledger(), before)
                self.conn.execute("DELETE FROM occupancies WHERE id='o-ghost'")

            with self.subTest(refusal="open-offer"):
                offered = self.offer()
                before = self._ledger()
                with self.assertRaises(anjir.AnjirError) as cm:
                    self.offer()
                self.assertEqual(cm.exception.code, 2)
                self.assertIn("handover: seat project-manager already has an open offer"
                              " (anjir handover cancel --seat project-manager)", str(cm.exception))
                self.assertEqual(self._ledger(), before)

            with self.subTest(refusal="occupied-receiver"):
                before = self._ledger()
                with self.assertRaises(anjir.AnjirError) as cm:
                    self.offer(to="pi-aaaa1111")
                self.assertEqual(cm.exception.code, 2)
                self.assertIn("holds seat project-manager@p; a session holds one seat", str(cm.exception))
                self.assertEqual(self._ledger(), before)

            with self.subTest(refusal="occupied-accept-receiver"):
                with anjir.tx(self.conn):
                    occupancy.occupy(self.conn, anjir.get_session(self.conn, "pi-bbbbbbbb"), "behavior-verifier", None,
                                     "register")
                before = self._ledger()
                with self.assertRaises(anjir.AnjirError) as cm:
                    registry.call("handover_accept", self.conn, self.rx(), {"seat": "project-manager"})
                self.assertEqual(cm.exception.code, 2)
                self.assertIn("you hold seat behavior-verifier@p; a session holds one seat", str(cm.exception))
                self.assertEqual(self.conn.execute(
                    "SELECT state FROM handovers WHERE id=?", (offered["id"],)).fetchone()[0], "open")
                self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='released'"
                                  " WHERE seat='behavior-verifier' AND state='active'")

            with self.subTest(refusal="cancel-not-sender"):
                before = self._ledger()
                with self.assertRaises(anjir.AnjirError) as cm:
                    registry.call("handover_cancel", self.conn, self.rx(), {"seat": "project-manager"})
                self.assertEqual(cm.exception.code, 2)
                self.assertIn("handover cancel: only the sender of the project-manager offer, or the user with --by-user, "
                              "may cancel it", str(cm.exception))
                self.assertEqual(self._ledger(), before)
                self.assertEqual(self.conn.execute(
                    "SELECT state FROM handovers WHERE id=?", (offered["id"],)).fetchone()[0], "open")


class TestOperationCLI(PiWorld):
    """R2/R3 (AC1, AC2): `anjir operation --request -` — exactly one JSON request in, one JSON response out.

    Every case drives the in-process edge `operation.main(stdin, stdout, stderr, env)`, except the dispatch
    case, which runs the checkout `anjir.py` as a child. Mutation: a bypassed envelope/version/schema/
    unknown-operation/cwd check, an environment-derived identity, a missing allow-list or paired/Pi-only
    guard, a wrong closed code, a leaked exception text, a creating or migrating connection, a missing
    readiness check, or one extra/missing stdout byte -> these must fail.
    """

    # -- helpers -----------------------------------------------------------------------------------
    def request(self, name, args=None):
        return {"api_version": 1, "operation": name, "args": {} if args is None else args}

    def call(self, request, env=None):
        raw = request if isinstance(request, str) else json.dumps(request)
        out, err = io.StringIO(), io.StringIO()
        rc = operation.main(io.StringIO(raw), out, err, env if env is not None else dict(os.environ))
        return rc, out.getvalue(), err.getvalue()

    def pi_env(self, nid=None):
        return {"PI_SESSION_ID": nid or self.pm_nid}

    def assert_ok(self, text, rc, required):
        """One success envelope plus LF, exactly the canonical serialization, closed result keys."""
        self.assertEqual(rc, 0, text)
        self.assertEqual(text.count("\n"), 1, text)
        self.assertTrue(text.endswith("\n"), text)
        self.assertEqual(json.dumps(json.loads(text), ensure_ascii=False) + "\n", text)
        document = json.loads(text)
        self.assertEqual(list(document), ["api_version", "ok", "result"])
        self.assertEqual(document["api_version"], 1)
        self.assertIs(document["ok"], True)
        self.assertEqual(list(document["result"]), required)
        return document["result"]

    def assert_failure(self, text, rc, code, exit_code):
        """One closed failure envelope plus LF, exactly the canonical serialization."""
        self.assertEqual(rc, exit_code, text)
        self.assertEqual(text.count("\n"), 1, text)
        self.assertTrue(text.endswith("\n"), text)
        self.assertEqual(json.dumps(json.loads(text), ensure_ascii=False) + "\n", text)
        document = json.loads(text)
        self.assertEqual(list(document), ["api_version", "ok", "error"])
        self.assertEqual(document["api_version"], 1)
        self.assertIs(document["ok"], False)
        error = document["error"]
        self.assertEqual(list(error), ["code", "message", "details"])
        self.assertEqual(error["code"], code)
        self.assertIsInstance(error["message"], str)
        self.assertTrue(error["message"])
        self.assertIsInstance(error["details"], dict)
        return error

    def digest(self, path):
        with open(path, "rb") as handle:
            return hashlib.sha256(handle.read()).hexdigest()

    # -- tests -------------------------------------------------------------------------------------
    def test_request_matrix(self):
        """Malformed/extra input, a wrong closed envelope or version, an unknown operation, a bad schema and a
        realpath cwd mismatch are INVALID_REQUEST/2 and call no operation; a canonical cwd alias is accepted
        and the body sees the original args, cwd and environment identity.
        """
        good = self.request("health")
        cwd = os.getcwd()
        cases = (
            ("malformed-json", "{not json"),
            ("empty-request", ""),
            ("extra-input", json.dumps(good) + " {}"),
            ("not-an-object", "[]"),
            ("missing-args", {"api_version": 1, "operation": "health"}),
            ("extra-envelope-key", {"api_version": 1, "operation": "health", "args": {}, "extra": 1}),
            ("args-not-object", {"api_version": 1, "operation": "health", "args": []}),
            ("operation-not-string", {"api_version": 1, "operation": 7, "args": {}}),
            ("version-2", {"api_version": 2, "operation": "health", "args": {}}),
            ("version-bool", {"api_version": True, "operation": "health", "args": {}}),
            ("version-string", {"api_version": "1", "operation": "health", "args": {}}),
            ("unknown-operation", {"api_version": 1, "operation": "no_such_operation", "args": {}}),
            ("bad-schema", {"api_version": 1, "operation": "health", "args": {"extra": 1}}),
            ("missing-required", {"api_version": 1, "operation": "wrap", "args": {"cwd": cwd, "title": "t"}}),
            ("cwd-mismatch", {"api_version": 1, "operation": "handoffs_list",
                              "args": {"cwd": os.path.join(cwd, "elsewhere")}}),
        )
        for label, body in cases:
            with self.subTest(case=label):
                with mock.patch.object(operation.registry, "call", wraps=registry.call) as call:
                    rc, out, err = self.call(body, self.pi_env())
                self.assert_failure(out, rc, "INVALID_REQUEST", 2)
                self.assertEqual(call.call_count, 0, out)
                self.assertNotIn("Traceback", out + err)
        for label, constant in (("nan", "NaN"), ("infinity", "Infinity"),
                                ("negative-infinity", "-Infinity")):
            with self.subTest(case=f"non-finite-constant-{label}"):
                # Python's decoder accepts these nonstandard constants by default; the JSON boundary must not.
                raw = ('{"api_version":1,"operation":"handoffs_list","args":{"cwd":%s,"days":%s}}'
                       % (json.dumps(cwd), constant))
                with mock.patch.object(operation.registry, "call", wraps=registry.call) as call, \
                        mock.patch.object(operation.sqlite3, "connect", wraps=sqlite3.connect) as connecting:
                    rc, out, err = self.call(raw, self.pi_env())
                failure = self.assert_failure(out, rc, "INVALID_REQUEST", 2)
                self.assertIn(constant, failure["message"])  # refused at the JSON boundary, not by a body
                self.assertEqual((call.call_count, connecting.call_count), (0, 0), out)  # no call, no state open
                self.assertNotIn("Traceback", out + err)
        with self.subTest(case="canonical-cwd-alias"):
            alias = os.path.join(cwd, "..", os.path.basename(cwd))
            self.assertNotEqual(alias, cwd)
            self.assertEqual(os.path.realpath(alias), os.path.realpath(cwd))
            with mock.patch.object(operation.registry, "call", wraps=registry.call) as call:
                rc, out, err = self.call({"api_version": 1, "operation": "handoffs_list",
                                          "args": {"cwd": alias}}, self.pi_env())
            self.assert_ok(out, rc, ["handoffs"])
            self.assertEqual(call.call_count, 1)
            name, conn, ident, args = call.call_args[0]
            self.assertEqual(name, "handoffs_list")
            self.assertEqual(args, {"cwd": alias})  # the body sees the original alias, not a normalized path
            self.assertIsInstance(conn, sqlite3.Connection)
            self.assertEqual((ident["harness"], ident["native_id"]), ("pi", self.pm_nid))

    def test_caller_matrix(self):
        """All five caller kinds may read; the five writes succeed only for a paired Pi identity; known but
        non-allow-listed operations are DOMAIN_REFUSED/3; identity comes from the inherited environment.
        """
        with self._adapters():
            for label, env in (("registered-pi", self.pi_env()), ("unregistered-pi", self.pi_env("ffff9999-pi")),
                               ("terminal", {}), ("claude", {"CLAUDE_CODE_SESSION_ID": self.cc_nid}),
                               ("codex", {"CODEX_THREAD_ID": "t1"})):
                with self.subTest(read=label):
                    rc, out, err = self.call(self.request("health"), env)
                    self.assert_ok(out, rc, ["ok", "api_version", "events_max_id"])
            for name, args in (("health", {}), ("roster", {}), ("sessions", {}), ("whoami", {}),
                               ("handoffs_list", {"cwd": os.getcwd()})):
                with self.subTest(read=name):
                    rc, out, err = self.call(self.request(name, args), self.pi_env())
                    self.assertEqual(rc, 0, out + err)
                    self.assertIs(json.loads(out)["ok"], True)
            cwd = os.getcwd()
            rc, out, _ = self.call(self.request("wrap", {"cwd": cwd, "title": "cli", "body": "BODY"}),
                                   self.pi_env())
            self.assert_ok(out, rc, ["id", "key", "state"])
            hid = json.loads(out)["result"]["id"]
            rc, out, _ = self.call(self.request("claim", {"id": hid}), self.pi_env(self.rx_nid))
            self.assert_ok(out, rc, ["id", "state", "text", "claimed"])
            rc, out, _ = self.call(self.request("handover_offer", {"seat": "project-manager", "file": self.file}),
                                   self.pi_env())
            self.assert_ok(out, rc, ["id", "seat", "state", "file", "launch"])
            rc, out, _ = self.call(self.request("handover_cancel", {"seat": "project-manager"}), self.pi_env())
            self.assert_ok(out, rc, ["id", "seat", "state"])
            rc, out, _ = self.call(self.request("handover_offer", {"seat": "project-manager", "file": self.file}),
                                   self.pi_env())
            self.assert_ok(out, rc, ["id", "seat", "state", "file", "launch"])
            rc, out, _ = self.call(self.request("handover_accept", {"seat": "project-manager"}), self.pi_env(self.rx_nid))
            self.assert_ok(out, rc, ["id", "seat", "state", "text"])
            active = self.conn.execute(
                "SELECT harness, native_id FROM occupancies WHERE seat='project-manager' AND state='active'").fetchall()
            self.assertEqual([(r["harness"], r["native_id"]) for r in active], [("pi", self.rx_nid)])
            before = self._ledger()
            writes = (("wrap", {"cwd": cwd, "title": "t", "body": "b"}),
                      ("claim", {"id": hid}),
                      ("handover_offer", {"seat": "project-manager", "file": self.file}),
                      ("handover_accept", {"seat": "project-manager"}),
                      ("handover_cancel", {"seat": "project-manager"}))
            for label, env in (("terminal", {}), ("unregistered-pi", self.pi_env("ffff9999-pi")),
                               ("claude", {"CLAUDE_CODE_SESSION_ID": self.cc_nid}),
                               ("codex", {"CODEX_THREAD_ID": "t1"})):
                for name, args in writes:
                    with self.subTest(write=name, caller=label):
                        rc, out, err = self.call(self.request(name, args), env)
                        self.assert_failure(out, rc, "DOMAIN_REFUSED", 3)
                        self.assertEqual(self._ledger(), before)
            for name in ("send", "register", "config_show"):
                with self.subTest(not_allow_listed=name):
                    self.assertIn(name, registry.schema()["operations"])  # known to the live registry
                    rc, out, err = self.call(self.request(name, {}), self.pi_env())
                    self.assert_failure(out, rc, "DOMAIN_REFUSED", 3)
                    self.assertEqual(self._ledger(), before)
            with self.subTest(case="identity-from-inherited-env"):
                env = self.pi_env()
                with mock.patch.object(operation.identity, "from_env", wraps=identity.from_env) as spy, \
                        mock.patch.object(operation.registry, "call", wraps=registry.call) as call:
                    rc, out, err = self.call(self.request("health"), env)
                self.assertEqual(rc, 0, out + err)
                self.assertEqual(spy.call_count, 1)
                spy_args, spy_kwargs = spy.call_args
                self.assertEqual(spy_kwargs, {})
                self.assertIs(spy_args[1], env)  # the inherited environment object itself
                self.assertIsInstance(spy_args[0], sqlite3.Connection)
                ident = call.call_args[0][2]
                self.assertEqual(ident, {"principal": "session", "harness": "pi", "native_id": self.pm_nid,
                                         "name": "pi-aaaa1111"})

    def test_error_matrix(self):
        """Operation-body ValueError/AnjirError/RosterError are DOMAIN_REFUSED/3; connect and unexpected
        failures are CORE_UNAVAILABLE/4 with a details object that carries no secret and no traceback.
        """
        with self._adapters():
            for label, error in (("value-error", ValueError("body refused")),
                                 ("anjir-error", anjir.AnjirError("core refused", 2)),
                                 ("roster-error", core_roster.RosterError("roster refused"))):
                with self.subTest(body=label):
                    with mock.patch.object(registry.get("health"), "fn", side_effect=error):
                        rc, out, err = self.call(self.request("health"), self.pi_env())
                    failure = self.assert_failure(out, rc, "DOMAIN_REFUSED", 3)
                    self.assertIn(str(error), failure["message"])
            with self.subTest(case="connect-failure"):
                with mock.patch.object(operation.sqlite3, "connect",
                                       side_effect=sqlite3.OperationalError("cannot open")):
                    rc, out, err = self.call(self.request("health"), self.pi_env())
                self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
            with self.subTest(case="unexpected-exception"):
                secret = "SECRET-token-9f3a"
                with mock.patch.object(registry.get("health"), "fn", side_effect=RuntimeError(secret)):
                    rc, out, err = self.call(self.request("health"), self.pi_env())
                failure = self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
                for text in (out, err, json.dumps(failure)):
                    self.assertNotIn(secret, text)
                    self.assertNotIn("Traceback", text)

    def test_unavailable_db(self):
        """A missing/unreadable path, an unresolvable path, `:memory:`, an old state version, and a missing or
        unmigrated sibling `config.db` are CORE_UNAVAILABLE/4 with their own reason, create nothing, call no
        creating `db.connect` and never retry; an initialized database is opened with the exact `mode=rw`
        keywords and the config reader is closed before dispatch.
        """
        request = self.request("health")

        def run(state, env=None):
            """One request against the served path STATE (the process environment is what db.db_path reads)."""
            with mock.patch.dict(os.environ, {"ANJIR_DB": state}), \
                    mock.patch.object(operation.db, "connect",
                                      side_effect=AssertionError("creating connect")) as creating, \
                    mock.patch.object(operation.sqlite3, "connect", wraps=sqlite3.connect) as connecting:
                rc, out, err = self.call(request, self.pi_env() if env is None else env)
            return rc, out, err, creating, connecting

        missing = os.path.join(self.tmp.name, "absent", "state.db")
        with self.subTest(case="missing-db"):
            rc, out, err, creating, connecting = run(missing)
            failure = self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
            self.assertIn("state database missing", failure["details"]["reason"])
            self.assertEqual((creating.call_count, connecting.call_count), (0, 0))
            self.assertFalse(os.path.exists(os.path.dirname(missing)))
            self.assertFalse(os.path.exists(missing))
            self.assertFalse(os.path.exists(os.path.join(os.path.dirname(missing), "venv_was_broken")))
        unreadable = os.path.join(self.tmp.name, "locked.db")
        with open(unreadable, "w") as handle:
            handle.write("not a database\n")
        os.chmod(unreadable, 0)
        try:
            with self.subTest(case="unreadable-db"):
                rc, out, err, creating, connecting = run(unreadable)
                failure = self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
                self.assertIn("state database unreadable", failure["details"]["reason"])
                self.assertEqual((creating.call_count, connecting.call_count), (0, 0))
        finally:
            os.chmod(unreadable, 0o600)
        with self.subTest(case="unresolvable-path"):
            rc, out, err, creating, connecting = run(os.path.join("relative", "state.db"))
            failure = self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
            self.assertIn("absolute path", failure["details"]["reason"])
            self.assertEqual((creating.call_count, connecting.call_count), (0, 0))
        with self.subTest(case="memory-db"):
            rc, out, err, creating, connecting = run(":memory:")
            failure = self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
            self.assertEqual(failure["details"]["reason"], ":memory:")  # refused as no served file, never opened
            self.assertEqual((creating.call_count, connecting.call_count), (0, 0))
            self.assertFalse(os.path.exists(os.path.join(os.getcwd(), ":memory:")))
        old_dir = os.path.join(self.tmp.name, "old")
        os.makedirs(old_dir)
        old = os.path.join(old_dir, "state.db")
        legacy = sqlite3.connect(old)
        try:
            legacy.execute("CREATE TABLE sessions(name TEXT)")
            legacy.execute("PRAGMA user_version=1")
            legacy.commit()
        finally:
            legacy.close()
        old_digest = self.digest(old)
        with self.subTest(case="old-state-version"):
            rc, out, err, creating, connecting = run(old)
            failure = self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
            self.assertIn("state database schema version 1 is older than 2", failure["details"]["reason"])
            self.assertEqual((creating.call_count, connecting.call_count), (0, 1))
            self.assertEqual(self.digest(old), old_digest)
            self.assertFalse(os.path.exists(os.path.join(old_dir, "config.db")))
            self.assertFalse(os.path.exists(os.path.join(old_dir, "venv_was_broken")))
            check = sqlite3.connect(old)
            try:
                self.assertEqual(check.execute("PRAGMA user_version").fetchone()[0], 1)
                self.assertEqual([r[0] for r in check.execute(
                    "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")], ["sessions"])
            finally:
                check.close()
        fresh = os.path.join(self.tmp.name, "fresh", "state.db")
        os.makedirs(os.path.dirname(fresh))
        anjir.connect(fresh).close()
        config_path = os.path.join(os.path.dirname(fresh), "config.db")
        self.assertTrue(os.path.exists(config_path))
        os.remove(config_path)
        fresh_digest = self.digest(fresh)
        with self.subTest(case="missing-config-db"):
            rc, out, err, creating, connecting = run(fresh)
            failure = self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
            self.assertIn("config.db missing", failure["details"]["reason"])
            self.assertEqual((creating.call_count, connecting.call_count), (0, 1))
            self.assertFalse(os.path.exists(config_path))
            self.assertEqual(self.digest(fresh), fresh_digest)
        zero = os.path.join(self.tmp.name, "zero", "state.db")
        os.makedirs(os.path.dirname(zero))
        anjir.connect(zero).close()
        zero_config = os.path.join(os.path.dirname(zero), "config.db")
        legacy = sqlite3.connect(zero_config)
        try:
            legacy.execute("PRAGMA user_version=0")
            legacy.commit()
        finally:
            legacy.close()
        with self.subTest(case="unmigrated-config-db"):
            rc, out, err, creating, connecting = run(zero)
            failure = self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
            self.assertIn("config.db unmigrated: schema version 0", failure["details"]["reason"])
            self.assertEqual((creating.call_count, connecting.call_count), (0, 2))
            check = sqlite3.connect(zero_config)
            try:
                self.assertEqual(check.execute("PRAGMA user_version").fetchone()[0], 0)
            finally:
                check.close()
        with self.subTest(case="connect-keywords"):
            recorded, real_connect, real_call = [], sqlite3.connect, registry.call

            def recording(*args, **kwargs):
                conn = real_connect(*args, **kwargs)
                recorded.append((args, dict(kwargs), conn))
                return conn

            def dispatch(name, conn, ident, args=None):
                usable = []
                for _args, _kwargs, candidate in recorded:
                    try:
                        candidate.execute("SELECT 1")
                        usable.append(candidate)
                    except sqlite3.ProgrammingError:
                        pass
                self.assertEqual(usable, [conn])  # the config reader is closed before dispatch
                return real_call(name, conn, ident, args)

            with mock.patch.object(operation.sqlite3, "connect", recording), \
                    mock.patch.object(operation.registry, "call", dispatch):
                rc, out, err = self.call(request, self.pi_env())
            self.assertEqual(rc, 0, out + err)
            state_calls = [(args, kwargs) for args, kwargs, _conn in recorded
                           if os.path.basename(self.db) in args[0]]
            self.assertEqual(len(state_calls), 1, recorded)
            (state_args, state_kwargs), = state_calls
            self.assertTrue(state_args[0].startswith("file:"), state_args)
            self.assertIn("mode=rw", state_args[0])
            self.assertEqual(state_kwargs, {"uri": True, "timeout": 10, "isolation_level": None})
            config_calls = [(args, kwargs) for args, kwargs, _conn in recorded if "config.db" in args[0]]
            self.assertEqual(len(config_calls), 1, recorded)
            self.assertIn("mode=ro", config_calls[0][0][0])
            self.assertEqual(config_calls[0][1], {"uri": True, "timeout": 10, "isolation_level": None})

    def test_wire(self):
        """Exactly one response object plus a single LF on stdout, UTF-8 unescaped, diagnostics never on
        stdout, and exactly one operation invocation per request.
        """
        with self._adapters():
            with self.subTest(case="success"):
                with mock.patch.object(operation.registry, "call", wraps=registry.call) as call:
                    rc, out, err = self.call(self.request("health"), self.pi_env())
                self.assert_ok(out, rc, ["ok", "api_version", "events_max_id"])
                self.assertEqual(err, "")
                self.assertEqual(call.call_count, 1)
                self.assertEqual(out.count("\r"), 0)
                self.assertNotIn("api_version", err)
            with self.subTest(case="utf-8"):
                rc, out, err = self.call(self.request("wrap", {"cwd": os.getcwd(), "title": "état — naïve",
                                                               "body": "corps ✓"}), self.pi_env())
                self.assert_ok(out, rc, ["id", "key", "state"])
                rc, out, err = self.call(self.request("handoffs_list", {"cwd": os.getcwd()}), self.pi_env())
                self.assert_ok(out, rc, ["handoffs"])
                self.assertIn("état — naïve", out)
                self.assertNotIn("\\u", out)
                self.assertEqual(out.encode("utf-8").decode("utf-8"), out)
                self.assertEqual(out.count("\n"), 1)
            with self.subTest(case="escaped-surrogate"):
                # A JSON escape can put a lone surrogate in a parsed string; the response must still encode.
                raw = json.dumps({"api_version": 1, "operation": "health", "args": {"\ud800": 1}})
                self.assertIn("\\ud800", raw)
                with mock.patch.object(operation.registry, "call", wraps=registry.call) as call:
                    rc, out, err = self.call(raw, self.pi_env())
                failure = self.assert_failure(out, rc, "INVALID_REQUEST", 2)
                self.assertEqual(call.call_count, 0)
                self.assertEqual(failure["message"], "operation: the request contains an unpaired surrogate")
                self.assertEqual(out.encode("utf-8").decode("utf-8"), out)
                self.assertNotIn("Traceback", err)
            with self.subTest(case="unencodable-response"):
                # R2-1: a dispatched operation whose result (or domain error) carries a lone surrogate makes
                # the response unencodable. The serialization guard refuses it before any byte is written: one
                # closed CORE_UNAVAILABLE/4 line, the diagnostic on stderr, no ok/partial response on stdout.
                for label, kwargs in (("result", {"return_value": {"text": "\ud800"}}),
                                      ("domain-error", {"side_effect": ValueError("refused \ud800")})):
                    with self.subTest(source=label):
                        with mock.patch.object(operation.registry, "call", **kwargs) as call:
                            rc, out, err = self.call(self.request("health"), self.pi_env())
                        self.assertEqual(call.call_count, 1)
                        self.assert_failure(out, rc, "CORE_UNAVAILABLE", 4)
                        self.assertEqual(out.encode("utf-8").decode("utf-8"), out)  # strictly UTF-8
                        self.assertNotIn('"ok": true', out)  # no success or partial response
                        self.assertNotIn('"result"', out)
                        self.assertEqual(err, "anjir operation: the response cannot be encoded\n")
                        self.assertNotIn("Traceback", err)
            with self.subTest(case="error"):
                rc, out, err = self.call(self.request("wrap", {"cwd": os.getcwd(), "title": "t", "body": "b"}),
                                         {})
                self.assert_failure(out, rc, "DOMAIN_REFUSED", 3)
                self.assertNotIn("api_version", err)
            with self.subTest(case="one-invocation"):
                with mock.patch.object(operation.registry, "call", wraps=registry.call) as call:
                    self.call("{not json", self.pi_env())
                    self.call(self.request("no_such_operation"), self.pi_env())
                self.assertEqual(call.call_count, 0)

    def test_cli_dispatch(self):
        """The child CLI (this Python + the checkout `anjir.py`) runs the operation arm before the venv-marker
        note and answers an old database with CORE_UNAVAILABLE/4 and its version reason, leaving the file,
        its version and its schema unchanged; a healthy call proves the child's inherited identity and cwd.
        """
        old_dir = os.path.join(self.tmp.name, "oldstate")
        os.makedirs(old_dir)
        old = os.path.join(old_dir, "state.db")
        legacy = sqlite3.connect(old)
        try:
            legacy.execute("CREATE TABLE sessions(name TEXT)")
            legacy.execute("PRAGMA user_version=1")
            legacy.commit()
        finally:
            legacy.close()
        marker = os.path.join(old_dir, "venv_was_broken")
        with open(marker, "w") as handle:
            handle.write("broken\n")
        before = self.digest(old)
        home = os.path.join(self.tmp.name, "home")
        os.makedirs(home)
        env = {k: v for k, v in os.environ.items()
               if k not in ("PI_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID")}
        env.update({"HOME": home, "ANJIR_DB": old})
        proc = subprocess.run([sys.executable, ENTRY, "operation", "--request", "-"],
                              input=json.dumps(self.request("health")), capture_output=True, text=True,
                              timeout=120, env=env, cwd=os.getcwd())
        self.assertEqual(proc.returncode, 4, proc.stdout + proc.stderr)
        failure = self.assert_failure(proc.stdout, proc.returncode, "CORE_UNAVAILABLE", 4)
        self.assertIn("state database schema version 1 is older than 2", failure["details"]["reason"])
        self.assertTrue(os.path.exists(marker))  # the arm runs before note_venv_was_broken
        self.assertEqual(self.digest(old), before)
        check = sqlite3.connect(old)
        try:
            self.assertEqual(check.execute("PRAGMA user_version").fetchone()[0], 1)
            self.assertEqual([r[0] for r in check.execute(
                "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")], ["sessions"])
        finally:
            check.close()
        with self.subTest(case="inherited-identity-and-cwd"):
            healthy = dict(env, ANJIR_DB=self.db, PI_SESSION_ID=self.pm_nid)
            proc = subprocess.run([sys.executable, ENTRY, "operation", "--request", "-"],
                                  input=json.dumps(self.request("whoami")), capture_output=True, text=True,
                                  timeout=120, env=healthy, cwd=os.getcwd())
            result = self.assert_ok(proc.stdout, proc.returncode, ["principal", "name", "harness",
                                                                   "last_model", "seat"])
            self.assertEqual((result["principal"], result["harness"], result["name"]),
                             ("session", "pi", "pi-aaaa1111"))  # identity from the inherited environment
            proc = subprocess.run([sys.executable, ENTRY, "operation", "--request", "-"],
                                  input=json.dumps(self.request("handoffs_list", {"cwd": os.getcwd()})),
                                  capture_output=True, text=True, timeout=120, env=healthy, cwd=os.getcwd())
            self.assert_ok(proc.stdout, proc.returncode, ["handoffs"])  # the inherited cwd is accepted
        # F1: the request bytes on a real stdin, never a text stream, must produce exactly one strict-UTF-8
        # closed response and no state, marker or parent directory.
        for label, payload, needle in (
                ("raw-invalid-utf-8-key", b'{"api_version":1,"operation":"health","args":{"\xff":1}}',
                 "operation: the request is not UTF-8"),
                ("escaped-surrogate-key", b'{"api_version":1,"operation":"health","args":{"\\ud800":1}}',
                 "operation: the request contains an unpaired surrogate")):
            with self.subTest(case=label):
                absent = os.path.join(self.tmp.name, "f1-" + label, "state.db")
                proc = subprocess.run([sys.executable, ENTRY, "operation", "--request", "-"],
                                      input=payload, capture_output=True, timeout=120,
                                      env=dict(env, ANJIR_DB=absent), cwd=os.getcwd())
                self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
                text = proc.stdout.decode("utf-8")  # strict: the response itself must be UTF-8
                failure = self.assert_failure(text, proc.returncode, "INVALID_REQUEST", 2)
                self.assertEqual(failure["message"], needle)
                self.assertNotIn(b"Traceback", proc.stderr)
                self.assertEqual(proc.stderr.count(b"Traceback"), 0)
                self.assertFalse(os.path.exists(os.path.dirname(absent)))
                self.assertFalse(os.path.exists(os.path.join(os.path.dirname(absent), "venv_was_broken")))
