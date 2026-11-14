"""PI-N1 Task 5 (spec §5, AC5): schema-2 Pi facts, the validated reader and the Pi context line.

In-process only: the current PID (or a patched liveness result), fake adapters and the patched project
lookup. Facts files live under `fixture_child(self, fixture_root(self, ...), ...)`, never
`so2_short_root`. `test_lifecycle_source` reads the shipped extension source as a static check; it
claims no runtime TypeScript execution.
"""
import json
import os
from unittest import mock

import anjir
import anjirlib.core.sessions as sessions
from anjirlib.core import adapters as adapters_module
from anjirlib.core import context
from anjirlib.core.adapters import Pi
from support import Base, Fake, fixture_child, fixture_root, in_project_p

_MISSING = object()  # `facts(**over)` sentinel: remove the key from the published facts object


class PiContextBase(Base):
    def setUp(self):
        super().setUp()
        # PX8 §14/AC14: the seat's run area inside a seat, a byte-checked short mkdtemp outside one.
        self.root = fixture_root(self, "pi-context")
        os.environ["ANJIR_PI_HOME"] = self.root
        self.addCleanup(os.environ.pop, "ANJIR_PI_HOME", None)
        self.nid = "5f0c9a1e-0d2b-4a51-9a3e-000000000005"
        self.cwd = "/w"
        self.dir = self.owned_dir(self.nid)
        # Task 5 fixture rule: patched liveness. The probe is recorded (so the signal number is asserted)
        # and the pid counts as live; a real signal is never delivered to this process, and a dead pid is
        # produced by the explicit ProcessLookupError side_effect in the invalid-fact cases.
        self.kill_calls = []

        def probe(pid, sig):
            self.kill_calls.append((pid, sig))

        self.kill = mock.patch.object(adapters_module.os, "kill", probe)
        self.kill.start()
        self.addCleanup(self.kill.stop)
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake, "pi": self.fake}

    def owned_dir(self, nid):
        """This fixture's own `pi/<nid>` subtree, created and cleaned per owned child (never the area)."""
        path = fixture_child(self, self.root, "pi", nid)
        os.makedirs(path, exist_ok=True)
        return path

    def payload(self, **over):
        """The extension's schema-2 facts object; `over` replaces or (`_MISSING`) removes one field."""
        data = {"schema": 2, "session_id": self.nid, "pid": os.getpid(), "cwd": self.cwd,
                "model": {"provider": "prov", "id": "mid"},
                "context": {"used": 25, "window": 200}, "idle": True,
                "endpoint": os.path.join(self.dir, "anjir.sock"),
                "observed_at": "2026-10-01T00:00:00.000Z"}  # deliberately old: no time-based expiry
        for key, value in over.items():
            if value is _MISSING:
                data.pop(key, None)
            else:
                data[key] = value
        return data

    def write_facts(self, directory, data):
        with open(os.path.join(directory, "facts.json"), "w") as f:
            json.dump(data, f)

    def facts(self, directory=None, **over):
        self.write_facts(directory or self.dir, self.payload(**over))

    def raw_facts(self, payload):
        with open(os.path.join(self.dir, "facts.json"), "wb") as f:
            f.write(payload if isinstance(payload, bytes) else payload.encode())

    def session(self, **over):
        s = {"native_id": self.nid, "socket": None, "cwd": self.cwd}
        s.update(over)
        return s

    def real_conversion_reason(self, pid):
        """The reason the reader must give for `pid` under this host's real signal-0 conversion (CR5-2):
        `pi facts pid invalid` when the platform PID type cannot represent the value, `pi facts pid dead`
        when it can and no such process exists. Only called with the recording probe stopped."""
        try:
            os.kill(pid, 0)
        except OverflowError:
            return "pi facts pid invalid"
        except OSError:
            return "pi facts pid dead"
        raise AssertionError(f"pid {pid} was signalable; the case needs an unrepresentable pid")

    def register(self, native_id=None, cwd=None):
        with in_project_p():
            return sessions.register_pi(self.conn, native_id or self.nid, cwd or self.cwd, adapters=self.ad)


class TestPiContext(PiContextBase):
    def test_schemas(self):
        # schema 1: the shipped string model and no cwd field; readable and still provider/id
        self.facts(schema=1, model="prov/mid", cwd=_MISSING, context=_MISSING, observed_at=_MISSING)
        self.assertEqual(Pi.current_model(self.session()), "prov/mid")
        facts, reason = Pi.context_facts(self.session())
        self.assertIsNone(reason)
        self.assertEqual((facts["model"], facts["context"]), ("prov/mid", None))
        # schema 1 skips the cwd-binding check entirely (its writer publishes no cwd)
        self.assertEqual(Pi.current_model(self.session(cwd="/elsewhere")), "prov/mid")
        self.assertEqual(Pi.context_facts(self.session(cwd="/elsewhere"))[0]["model"], "prov/mid")
        # schema 2: the object model produces provider/id and the validated context
        self.facts()
        self.kill_calls.clear()
        self.assertEqual(Pi.current_model(self.session()), "prov/mid")
        self.assertEqual(self.kill_calls, [(os.getpid(), 0)])  # signal 0: a probe, never a delivered signal
        facts, reason = Pi.context_facts(self.session())
        self.assertIsNone(reason)
        self.assertEqual((facts["model"], facts["context"]), ("prov/mid", {"used": 25, "window": 200}))
        self.assertEqual(facts["observed_at"], "2026-10-01T00:00:00.000Z")  # old, still accepted
        # observed_at is normalized to a string or None; a non-string value is never passed through
        self.facts(observed_at=123)
        facts, reason = Pi.context_facts(self.session())
        self.assertIsNone(reason)
        self.assertEqual((facts["model"], facts["observed_at"]), ("prov/mid", None))
        # schema 2 requires the canonical cwd binding: an equivalent realpath passes, another cwd fails
        self.assertEqual(Pi.current_model(self.session(cwd="/w/../w")), "prov/mid")
        self.assertEqual(Pi.context_facts(self.session(cwd="/other")), (None, "pi facts cwd mismatch"))
        self.assertIsNone(Pi.current_model(self.session(cwd="/other")))
        # real register_pi: the supplied cwd/native id validate schema-2 facts before the row exists
        nid = "5f0c9a1e-0d2b-4a51-9a3e-000000000006"
        self.facts(self.owned_dir(nid), session_id=nid)
        real = Pi.current_model
        rows_at_read = []

        def spy(s):
            rows_at_read.append(self.conn.execute(
                "SELECT COUNT(*) FROM sessions WHERE native_id=?", (nid,)).fetchone()[0])
            return real(s)

        with mock.patch.object(sessions.adapters_module.Pi, "current_model", spy):
            got = self.register(native_id=nid)
        self.assertEqual(got, "pi-" + nid[:8])
        self.assertEqual(rows_at_read, [0])  # no row existed while the facts were validated
        row = self.conn.execute("SELECT * FROM sessions WHERE name=?", (got,)).fetchone()
        self.assertEqual((row["harness"], row["native_id"], row["socket"]), ("pi", nid, None))
        self.assertEqual((row["model_source"], row["last_model"], row["cwd"]), ("extension", "prov/mid", "/w"))

    def test_invalid_facts(self):
        cases = [
            ("missing file", lambda: (self.facts(), os.unlink(os.path.join(self.dir, "facts.json"))),
             "pi facts unreadable"),
            ("unreadable json", lambda: self.raw_facts(b"\x00\x01 not json"), "pi facts unreadable"),
            ("non-object json", lambda: self.raw_facts("[]"), "pi facts unreadable"),
            ("json null", lambda: self.raw_facts("null"), "pi facts unreadable"),
            ("schema missing", lambda: self.facts(schema=_MISSING), "pi facts schema invalid"),
            ("schema 3", lambda: self.facts(schema=3), "pi facts schema invalid"),
            ("schema string", lambda: self.facts(schema="2"), "pi facts schema invalid"),
            ("schema bool", lambda: self.facts(schema=True), "pi facts schema invalid"),
            ("session id missing", lambda: self.facts(session_id=_MISSING), "pi facts session mismatch"),
            ("session id mismatch", lambda: self.facts(session_id="ffffffff-0000"), "pi facts session mismatch"),
            ("session id non-string", lambda: self.facts(session_id=5), "pi facts session mismatch"),
            ("pid missing", lambda: self.facts(pid=_MISSING), "pi facts pid invalid"),
            ("pid string", lambda: self.facts(pid=str(os.getpid())), "pi facts pid invalid"),
            ("pid zero", lambda: self.facts(pid=0), "pi facts pid invalid"),
            ("pid negative", lambda: self.facts(pid=-1), "pi facts pid invalid"),
            ("pid bool", lambda: self.facts(pid=True), "pi facts pid invalid"),
            ("pid float", lambda: self.facts(pid=1.5), "pi facts pid invalid"),
            ("cwd missing", lambda: self.facts(cwd=_MISSING), "pi facts cwd mismatch"),
            ("cwd non-string", lambda: self.facts(cwd=5), "pi facts cwd mismatch"),
            ("cwd mismatch", lambda: self.facts(cwd="/other"), "pi facts cwd mismatch"),
            ("model missing", lambda: self.facts(model=_MISSING), "pi facts model invalid"),
            ("model null", lambda: self.facts(model=None), "pi facts model invalid"),
            ("model empty", lambda: self.facts(model=""), "pi facts model invalid"),
            ("model number", lambda: self.facts(model=123), "pi facts model invalid"),
            ("model provider empty", lambda: self.facts(model={"provider": "", "id": "mid"}),
             "pi facts model invalid"),
            ("model id missing", lambda: self.facts(model={"provider": "prov"}), "pi facts model invalid"),
            ("model id number", lambda: self.facts(model={"provider": "prov", "id": 7}),
             "pi facts model invalid"),
            ("context non-object", lambda: self.facts(context="25/200"), "pi facts context invalid"),
            ("context used negative", lambda: self.facts(context={"used": -1, "window": 200}),
             "pi facts context invalid"),
            ("context used string", lambda: self.facts(context={"used": "25", "window": 200}),
             "pi facts context invalid"),
            ("context used bool", lambda: self.facts(context={"used": True, "window": 200}),
             "pi facts context invalid"),
            ("context window zero", lambda: self.facts(context={"used": 25, "window": 0}),
             "pi facts context invalid"),
            ("context window missing", lambda: self.facts(context={"used": 25}), "pi facts context invalid"),
        ]
        for label, prepare, reason in cases:
            with self.subTest(case=label):
                prepare()
                self.assertEqual(Pi.context_facts(self.session()), (None, reason))
                self.assertIsNone(Pi.current_model(self.session()))

        # a live-looking but dead pid, for schema 2 and for a schema-1 string model
        for label, over in (("schema 2 dead pid", {}), ("schema 1 string model dead pid",
                                                        {"schema": 1, "model": "prov/mid"})):
            with self.subTest(case=label):
                self.facts(**over)
                with mock.patch.object(adapters_module.os, "kill", side_effect=ProcessLookupError("gone")):
                    self.assertEqual(Pi.context_facts(self.session()), (None, "pi facts pid dead"))
                    self.assertIsNone(Pi.current_model(self.session()))
        # CR5-2: a positive JSON pid the platform PID type cannot represent is invalid facts, never an
        # escaping OverflowError and never a live/foreign pid. The recording probe is stopped so this
        # exercises the real `os.kill` conversion; `10**100` is the value no supported host can convert.
        self.kill.stop()
        try:
            with self.assertRaises(OverflowError):
                os.kill(10 ** 100, 0)  # premise on this host: the conversion itself refuses the value
            for label, pid in (("pid 2147483648", 2 ** 31), ("pid 10**100", 10 ** 100)):
                with self.subTest(case=label):
                    expected = self.real_conversion_reason(pid)
                    self.facts(pid=pid)
                    self.assertEqual(Pi.context_facts(self.session()), (None, expected))
                    self.assertIsNone(Pi.current_model(self.session()))
            # ... and a probe that raises OverflowError for an in-range positive pid takes that same reason
            self.facts(pid=12345)
            with mock.patch.object(adapters_module.os, "kill", side_effect=OverflowError("overflow")):
                self.assertEqual(Pi.context_facts(self.session()), (None, "pi facts pid invalid"))
                self.assertIsNone(Pi.current_model(self.session()))
        finally:
            self.kill.start()
        # ... and a schema-1 string model whose published id is not this session's
        self.facts(schema=1, model="prov/mid", session_id="ffffffff-0000")
        self.assertEqual(Pi.context_facts(self.session()), (None, "pi facts session mismatch"))
        self.assertIsNone(Pi.current_model(self.session()))
        # a session binding that simply lacks a field is a mismatch, never a raise (the reader accepts
        # both a dict and a sqlite3.Row; `_facts` needs native_id, so the absent-field case is cwd)
        self.facts()
        self.assertEqual(Pi.context_facts({"native_id": self.nid}), (None, "pi facts cwd mismatch"))
        # no stale fallback: an invalid fact set yields no model even when the caller offers last_model
        self.facts(pid=0)
        self.assertIsNone(Pi.current_model(self.session(last_model="stale/model")))

    def test_context_lines(self):
        self.facts()
        name = self.register()
        self.assertEqual(name, "pi-" + self.nid[:8])
        env = {"PI_SESSION_ID": self.nid}
        self.assertEqual(context.context_line(self.conn, env),
                         (0, "context: 12% (25/200) model=prov/mid"))
        # the displayed percentage is the integer floor of 100*used//window (not Pi's `percent`)
        self.facts(context={"used": 50, "window": 101})
        self.assertEqual(context.context_line(self.conn, env),
                         (0, "context: 49% (50/101) model=prov/mid"))
        self.facts()
        # a stale sessions.last_model is never rendered: the line carries the facts model
        self.conn.execute("UPDATE sessions SET last_model='stale/model' WHERE name=?", (name,))
        self.assertEqual(context.context_line(self.conn, env),
                         (0, "context: 12% (25/200) model=prov/mid"))
        # Pi supplied no context usage: the specified unavailable line with exit 0, never a refusal
        self.facts(context=_MISSING)
        self.assertEqual(context.context_line(self.conn, env),
                         (0, "context: unavailable (Pi did not supply context usage) model=prov/mid"))
        self.facts(context=None)
        self.assertEqual(context.context_line(self.conn, env),
                         (0, "context: unavailable (Pi did not supply context usage) model=prov/mid"))
        # invalid facts: the exact reason and exit 2, never the stale row model
        self.facts(pid=0)
        self.assertEqual(context.context_line(self.conn, env),
                         (2, "context: unavailable (pi facts pid invalid)"))
        self.facts()
        with mock.patch.object(adapters_module.os, "kill", side_effect=ProcessLookupError("gone")):
            self.assertEqual(context.context_line(self.conn, env),
                             (2, "context: unavailable (pi facts pid dead)"))
        # CR5-2: an unrepresentable pid renders the exact invalid-facts line with exit 2 -- never a live
        # or foreign pid and never an escaping OverflowError. Real conversion, recording probe stopped.
        self.kill.stop()
        try:
            with self.assertRaises(OverflowError):
                os.kill(10 ** 100, 0)  # premise on this host: the conversion itself refuses the value
            for pid in (2 ** 31, 10 ** 100):
                with self.subTest(pid=pid):
                    self.facts(pid=pid)
                    self.assertEqual(context.context_line(self.conn, env),
                                     (2, f"context: unavailable ({self.real_conversion_reason(pid)})"))
                    self.assertIsNone(Pi.current_model(self.session()))
            self.facts(pid=10 ** 100)
            self.assertEqual(context.context_line(self.conn, env),
                             (2, "context: unavailable (pi facts pid invalid)"))
        finally:
            self.kill.start()
        # a caller with no registered session keeps the existing reason and exit code
        self.assertEqual(context.context_line(self.conn, {"PI_SESSION_ID": "nope"}),
                         (2, "context: unavailable (no registered session for this caller)"))
        # a schema-1 model renders through the same Pi line (no transcript lookup for Pi)
        self.facts(schema=1, model="prov/mid", context=_MISSING)
        self.assertEqual(context.context_line(self.conn, env),
                         (0, "context: unavailable (Pi did not supply context usage) model=prov/mid"))

    def test_lifecycle_source(self):
        source_path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                                   "pi-extension", "anjir.ts")
        with open(source_path, encoding="utf-8") as f:
            source = f.read()
        # the atomic schema-2 fact object: every field the Python reader validates
        for field in ("schema: 2", "session_id:", "pid:", "cwd:", "model:", "context:", "idle",
                      "endpoint:", "observed_at:"):
            with self.subTest(field=field):
                self.assertIn(field, source)
        # CR5-1: under `schema: 2` the published model is an object `{provider, id}` built from two nonempty
        # strings -- never the schema-1 `provider/id` string. A writer that serializes the model as a string
        # while publishing schema 2 must fail this static check (still no runtime TypeScript claim).
        publish = source[source.index("const publishFacts"):source.index("const refreshFactsBeforeSpawn")]
        model_lines = [line.strip() for line in publish.splitlines() if line.strip().startswith("model:")]
        self.assertEqual(len(model_lines), 1, model_lines)  # one published model expression
        expression = model_lines[0]
        self.assertNotIn("`", expression)  # no template string at the fact site
        if "{" in expression:  # inline object literal: it is its own shape
            body = expression
        else:  # the one named helper the published expression calls carries the shape
            name = expression[len("model:"):].strip().split("(")[0].strip()
            self.assertTrue(name, expression)
            start = source.index(f"const {name} =")
            body = source[start:source.index("\n  };", start)]
        self.assertIn("provider:", body)  # an object with these two keys ...
        self.assertIn("id:", body)
        self.assertIn("typeof", body)  # ... both strings ...
        self.assertIn('"string"', body)
        self.assertIn("!m.provider", body)  # ... and both nonempty, else the fact is `null`
        self.assertIn("!m.id", body)
        self.assertIn("null", body)
        self.assertIn("{ provider: m.provider, id: m.id }", body)  # a fresh object, not the Pi model
        # no template-string `provider/id` serialization of the model anywhere in the shipped writer
        self.assertNotRegex(source, r"`\$\{[^}`]*provider[^}`]*\}/\$\{[^}`]*id[^}`]*\}`")
        # the model_select event's model takes that same object path (no separate string branch)
        select = source[source.index('pi.on("model_select"'):]
        select = select[:select.index('pi.on("', 1)]
        self.assertIn("publishFacts(", select)
        self.assertIn("event.model", select)
        # the context mapping reads Pi's documented usage API (no synthesized row value)
        self.assertIn("getContextUsage", source)
        # atomic publication: one writer, temp file then rename, never a partial facts.json
        self.assertEqual(source.count("writeFileSync("), 1)
        self.assertEqual(source.count("renameSync("), 1)
        self.assertIn('"facts.json.tmp"', source)
        self.assertIn('join(dir, "facts.json")', source)
        # lifecycle republish: each lifecycle handler publishes facts in its own block, and the one
        # before-spawn entry point publishes too (session_shutdown only releases resources, as shipped)
        for handler in ("session_start", "model_select", "turn_start", "agent_settled"):
            with self.subTest(handler=handler):
                start = source.index(f'pi.on("{handler}"')
                end = source.find('pi.on("', start + 1)
                self.assertIn("publishFacts(", source[start:] if end < 0 else source[start:end])
        self.assertIn('pi.on("session_shutdown"', source)
        self.assertEqual(source.count("const refreshFactsBeforeSpawn"), 1)
        spawn = source.index("const refreshFactsBeforeSpawn")
        self.assertIn("publishFacts(", source[spawn:spawn + 200])
        # no independent domain truth: no session-row model cache, no SQL, no seat/verdict store
        for forbidden in ("last_model", "SELECT ", "sqlite", "occupancy", "verdict", "SQL"):
            with self.subTest(forbidden=forbidden):
                self.assertNotIn(forbidden, source)
