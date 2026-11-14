"""PI-N1 Task 12 (spec §5 revision 23, AC12): one pid-namespace rule for the three Pi pid readers.

In-process only: the PID probe is patched (live/foreign/absent), the namespace seam is patched for the
differ/equal/null clauses, and endpoint fixtures are short AF_UNIX sockets under `fixture_root`/`fixture_child`.
`test_pid_ns_publication_source` is a static read of the shipped extension source; it makes no runtime
TypeScript claim. The file prints no skip on either host.
"""
import json
import os
import socket
from datetime import datetime, timezone
from unittest import mock

from anjirlib.core import adapters as adapters_module
from anjirlib.core import refresh
from anjirlib.core.adapters import Pi, PiUnknownLiveness
from support import Base, fixture_child, fixture_root, fixture_socket

_MISSING = object()  # `facts(**over)` sentinel: remove the key from the published facts object
_OLD = "2026-10-01T00:00:00.000Z"
_STAMP = datetime.fromisoformat(_OLD.replace("Z", "+00:00")).timestamp()


class PiPidNamespaceBase(Base):
    def setUp(self):
        super().setUp()
        self.root = fixture_root(self, "pi-pid-ns")
        os.environ["ANJIR_PI_HOME"] = self.root
        self.addCleanup(os.environ.pop, "ANJIR_PI_HOME", None)
        self.nid = "5f0c9a1e-0d2b-4a51-9a3e-000000000012"
        self.cwd = "/w"
        self.dir = fixture_child(self, self.root, "pi", self.nid)
        os.makedirs(self.dir, exist_ok=True)
        self.endpoints = {}

    def payload(self, **over):
        data = {"schema": 2, "session_id": self.nid, "pid": os.getpid(), "cwd": self.cwd,
                "model": {"provider": "prov", "id": "mid"},
                "context": {"used": 25, "window": 200}, "idle": True,
                "endpoint": os.path.join(self.dir, "anjir.sock"), "observed_at": _OLD}
        for key, value in over.items():
            if value is _MISSING:
                data.pop(key, None)
            else:
                data[key] = value
        return data

    def facts(self, **over):
        with open(os.path.join(self.dir, "facts.json"), "w", encoding="utf-8") as handle:
            json.dump(self.payload(**over), handle)

    def session(self):
        return {"native_id": self.nid, "socket": None, "cwd": self.cwd}

    def endpoint(self, kind):
        """accepting = bound listener (the probe connect fills the backlog); refused = closed listener
        with the socket file left behind; missing = a never-bound path in this fixture's own child."""
        if kind in self.endpoints:
            return self.endpoints[kind]
        path = fixture_socket(os.path.join(self.dir, f"{kind}.sock"), f"pi {kind} endpoint")
        if kind == "accepting":
            server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            server.bind(path)
            server.listen(128)
            self.endpoints[kind] = path
            self.addCleanup(server.close)
            return path
        if kind == "refused":
            server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            server.bind(path)
            server.close()
        self.endpoints[kind] = path
        self.addCleanup(lambda: os.path.exists(path) and os.unlink(path))
        return path

    def readers(self):
        """Run all three readers on the current facts file: (context_facts, is_alive, idle observation)."""
        facts = Pi.context_facts(self.session())
        try:
            alive = Pi.is_alive(self.session())
        except PiUnknownLiveness as exc:
            alive = ("unknown", str(exc))
        idle = refresh._pi_idle_observed(Pi, self.session())
        return facts, alive, idle

    def own(self, value):
        patcher = mock.patch.object(adapters_module, "_own_pid_ns", return_value=value)
        patcher.start()
        self.addCleanup(patcher.stop)

    def kill(self, outcome):
        side_effect = outcome if isinstance(outcome, BaseException) else None
        patcher = mock.patch.object(adapters_module.os, "kill",
                                    side_effect=side_effect,
                                    return_value=None if side_effect is None else mock.DEFAULT)
        patcher.start()
        self.addCleanup(patcher.stop)


class TestPiPidNamespace(PiPidNamespaceBase):
    def test_pid_namespace_rule(self):
        # (1) the real seam never raises: no /proc on the Mac answers None, a pid namespace answers pid:[...]
        real = adapters_module._own_pid_ns()
        self.assertTrue(real is None or (isinstance(real, str) and real.startswith("pid:[")))

        # (2) differing namespaces skip the pid test for a foreign pid and for an absent pid
        mine, theirs = "pid:[4026531836]", "pid:[4026532200]"
        for label, outcome in (("foreign pid", PermissionError("foreign")),
                               ("absent pid", ProcessLookupError("gone"))):
            with self.subTest(skip=label):
                self.facts(pid_ns=theirs, endpoint=self.endpoint("accepting"))
                self.own(mine)
                self.kill(outcome)
                facts, alive, idle = self.readers()
                self.assertEqual(facts[0]["model"], "prov/mid")  # valid model facts across namespaces
                self.assertIsNone(facts[1])
                self.assertIs(alive, True)
                self.assertEqual(idle, (True, _STAMP))
        # equal-strings control on the same facts restores the pid-test results
        self.facts(pid_ns=mine, endpoint=self.endpoint("accepting"))
        self.own(mine)
        self.kill(ProcessLookupError("gone"))
        self.assertEqual(self.readers(), ((None, "pi facts pid dead"), False, (False, None)))
        self.kill(PermissionError("foreign"))
        facts, alive, idle = self.readers()
        self.assertIsNone(facts[1])  # a foreign slot is never rendered dead (invariant 5)
        self.assertEqual(alive[0], "unknown")
        self.assertEqual(idle, (True, _STAMP))  # pid-error continues as today

        # (3) across namespaces the endpoint alone decides; an absent endpoint value is unknown
        self.facts(pid_ns=theirs, pid=os.getpid())
        self.own(mine)
        self.kill(ProcessLookupError("gone"))
        for label, kind in (("refused endpoint", "refused"), ("missing endpoint", "missing")):
            with self.subTest(across=label):
                self.facts(pid_ns=theirs, endpoint=self.endpoint(kind))
                facts, alive, idle = self.readers()
                self.assertIsNone(facts[1])
                self.assertIs(alive, False)
                self.assertEqual(idle, (False, None))
        for label, endpoint in (("accepting endpoint", self.endpoint("accepting")),
                                ("absent endpoint value", _MISSING)):
            with self.subTest(across=label):
                over = {"pid_ns": theirs}
                over["endpoint"] = endpoint
                self.facts(**over)
                facts, alive, idle = self.readers()
                self.assertIsNone(facts[1])
                if endpoint is _MISSING:
                    self.assertEqual(alive[0], "unknown")
                    self.assertEqual(idle, (False, None))
                else:
                    self.assertIs(alive, True)
                    self.assertEqual(idle, (True, _STAMP))

        # (4) the eligibility gate reads facts exactly once per invocation in each case of (2)/(3)
        real_facts = Pi._facts
        for label, over, own_ns, outcome in (
                ("across accepting", {"pid_ns": theirs, "endpoint": self.endpoint("accepting")}, mine,
                 ProcessLookupError("gone")),
                ("across refused", {"pid_ns": theirs, "endpoint": self.endpoint("refused")}, mine,
                 PermissionError("foreign")),
                ("across absent endpoint", {"pid_ns": theirs, "endpoint": _MISSING}, mine,
                 ProcessLookupError("gone")),
                ("same namespace live", {"pid_ns": mine, "endpoint": self.endpoint("accepting")}, mine,
                 None)):
            with self.subTest(reads_once=label):
                self.facts(**over)
                self.own(own_ns)
                self.kill(outcome)
                calls = []

                def counting(s):
                    calls.append(s["native_id"])
                    return real_facts(s)

                with mock.patch.object(Pi, "_facts", side_effect=counting):
                    refresh._pi_idle_observed(Pi, self.session())
                self.assertEqual(calls, [self.nid])

        # (5) equal strings, null/string pid_ns, string/None own ns and an absent field keep prior behavior
        variants = (("equal strings", mine, mine, mine),
                    ("pid_ns null", None, mine, _MISSING),
                    ("own ns None", mine, None, _MISSING),
                    ("field absent", _MISSING, mine, _MISSING))
        for label, published, own_ns, _ in variants:
            with self.subTest(same_ns=label, pid="dead"):
                over = {} if published is _MISSING else {"pid_ns": published}
                self.facts(endpoint=self.endpoint("missing"), **over)
                self.own(own_ns)
                self.kill(ProcessLookupError("gone"))
                self.assertEqual(self.readers(), ((None, "pi facts pid dead"), False, (False, None)))
            with self.subTest(same_ns=label, pid="foreign"):
                over = {} if published is _MISSING else {"pid_ns": published}
                self.facts(endpoint=self.endpoint("missing"), **over)
                self.own(own_ns)
                self.kill(PermissionError("foreign"))
                facts, alive, idle = self.readers()
                self.assertIsNone(facts[1])
                self.assertEqual(alive[0], "unknown")
                self.assertEqual(idle, (True, _STAMP))
        self.facts(pid_ns=mine, endpoint=self.endpoint("missing"))
        self.own(mine)
        self.kill(None)  # live pid, missing endpoint: the existing connect decides
        self.assertIs(self.readers()[1], False)

        # (6) a wrong-type or empty pid_ns is rejected by all three readers
        for bad in (5, True, [theirs], ""):
            with self.subTest(pid_ns=bad):
                self.facts(pid_ns=bad, endpoint=self.endpoint("accepting"))
                self.own(mine)
                self.kill(None)
                self.assertEqual(self.readers(), ((None, "pi facts pid_ns invalid"),
                                                  ("unknown", mock.ANY), (False, None)))

        # (7) the PID shape check still rejects a bad pid across namespaces, before any namespace comparison
        for bad in (0, None, "x", True):
            with self.subTest(pid=bad):
                self.facts(pid=bad, pid_ns=theirs, endpoint=self.endpoint("accepting"))
                self.own(mine)
                self.kill(None)
                self.assertEqual(self.readers(), ((None, "pi facts pid invalid"),
                                                  ("unknown", mock.ANY), (False, None)))

        # (8) exactly one endpoint connect per Pi.is_alive invocation, whichever path decides
        real_socket = socket.socket
        for label, over, own_ns, outcome in (
                ("across namespaces", {"pid_ns": theirs, "endpoint": self.endpoint("accepting")},
                 mine, ProcessLookupError("gone")),
                ("same namespace live pid", {"pid_ns": mine, "endpoint": self.endpoint("accepting")},
                 mine, None)):
            with self.subTest(connects=label):
                self.facts(**over)
                self.own(own_ns)
                self.kill(outcome)
                connects = []

                class CountingSocket:
                    def __init__(self, *args, **kwargs):
                        self.inner = real_socket(*args, **kwargs)

                    def __enter__(self):
                        return self

                    def __exit__(self, *exc):
                        self.inner.close()
                        return False

                    def settimeout(self, timeout):
                        self.inner.settimeout(timeout)

                    def connect(self, path):
                        connects.append(path)
                        return self.inner.connect(path)

                with mock.patch.object(adapters_module.socket, "socket", CountingSocket):
                    self.assertIs(Pi.is_alive(self.session()), True)
                self.assertEqual(connects, [over["endpoint"]])

    def test_pid_ns_publication_source(self):
        # static source coverage only: the writer publishes the namespace field through one null-safe helper
        path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                            "pi-extension", "anjir.ts")
        with open(path, encoding="utf-8") as handle:
            extension = handle.read()
        self.assertIn('import { appendFileSync, existsSync, mkdirSync, readlinkSync, renameSync, '
                      'unlinkSync, writeFileSync } from "node:fs";', extension)
        self.assertIn("pid_ns: pidNs(),", extension)
        self.assertIn('const pidNs = (): string | null => {', extension)
        self.assertIn('try { return readlinkSync("/proc/self/ns/pid"); } catch { return null; }', extension)
        facts_object = extension.split("const facts = {", 1)[1].split("};\n", 1)[0]
        self.assertIn("pid_ns:", facts_object)