"""PI1 tests: the Pi adapter (facts, liveness, delivery-state parser, offset/rotation, record contract)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from anjirlib.core import adapters
from anjirlib.core import envelope as core_envelope
from anjirlib.core import views
from anjirlib.core.adapters import Pi, PiUnknownLiveness, pi_delivery_state


class _Injector:
    """The finding-2 fix shape: a delivery succeeds, is_alive is True and log_path is the real derived path,
    so `send.send` records the offset; reply_state/unanswered_data are then evaluated with the real `Pi`."""

    @staticmethod
    def log_path(s):
        return Pi.log_path(s)

    @staticmethod
    def current_model(s):
        return "prov/mid"

    @staticmethod
    def is_alive(s):
        return True

    @staticmethod
    def deliver(s, text):
        return None


class _PiInjector:
    """AC4: a fake injector-side reader (plain Python, no extension code). It accepts in a loop
    (pr-2 finding 4: `send.send` calls `Pi.is_alive` first, and that probe connect uses one accept),
    ignores connections that close without sending a line (the liveness probe does exactly that),
    counts delivery lines and acks each one with `{"ok": true, "id": <id>}` unless `ack=False`."""

    def __init__(self, path, ack=True, raw_ack=None, ack_id=None, hold_open=False, no_ack_close=False,
                 split_ack=False, trickle=False):
        self.path, self.ack, self.raw_ack, self.ack_id = path, ack, raw_ack, ack_id
        self.hold_open, self.no_ack_close, self.split_ack = hold_open, no_ack_close, split_ack
        self.trickle = trickle
        self.lines = []
        self.raw_lines = []
        self._lock = threading.Lock()
        self._release = threading.Event()
        self._hold = threading.Event()
        self._stop = threading.Event()
        self._srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        # PX8 §14/AC14: a fixture bind failure is a test failure, never a platform exemption; the caller has
        # already byte-checked this endpoint against the AF_UNIX budget before it gets here.
        self._srv.bind(fixture_socket(path))
        self._srv.listen(16)
        self._thread = threading.Thread(target=self._loop, daemon=True)
        self._thread.start()

    def _loop(self):
        self._srv.settimeout(0.2)
        while not self._stop.is_set():
            try:
                conn, _ = self._srv.accept()
            except (socket.timeout, OSError):
                continue
            threading.Thread(target=self._handle, args=(conn,), daemon=True).start()

    def _handle(self, conn):
        conn.settimeout(30)
        try:
            line = conn.makefile().readline()
            if not line:
                return  # a connection that closes without a line (the liveness probe): ignored
            obj = json.loads(line)
            with self._lock:
                self.lines.append(obj)
                self.raw_lines.append(line if isinstance(line, bytes) else line.encode("utf-8"))
            if self.no_ack_close:
                return  # read the line, then close without an ack
            if self.trickle:
                # M3: a peer that trickles bytes without a newline must hit the one total deadline,
                # not hold the call open past it
                while not self._stop.is_set():
                    conn.sendall(b"x")
                    time.sleep(0.3)
                return
            if self.raw_ack is not None:
                conn.sendall(self.raw_ack)
            elif self.ack:
                ack_id = obj["id"] if self.ack_id is None else self.ack_id
                payload = (json.dumps({"ok": True, "id": ack_id}) + "\n").encode()
                if self.split_ack:  # the ack split across two writes (the recv loop must re-join it)
                    conn.sendall(payload[:len(payload) // 2])
                    time.sleep(0.05)
                    conn.sendall(payload[len(payload) // 2:])
                else:
                    conn.sendall(payload)
            else:
                self._release.wait(30)  # read the line, never ack: the adapter must time out
            if self.hold_open:
                self._hold.wait(30)  # ack but keep the connection open (the newline ends the read)
        except (OSError, ValueError):
            return
        finally:
            try:
                conn.close()
            except OSError:
                pass

    def received(self):
        with self._lock:
            return list(self.lines)

    def raw_received(self):
        with self._lock:
            return list(self.raw_lines)

    def wait_for(self, n, timeout=5):
        """Block until at least n delivery lines are recorded (bounded)."""
        end = time.time() + timeout
        while time.time() < end and len(self.received()) < n:
            time.sleep(0.02)
        return self.received()

    def close(self):
        self._release.set()
        self._hold.set()
        self._stop.set()
        self._thread.join(2)
        self._srv.close()
        try:
            os.unlink(self.path)
        except OSError:
            pass


class PiBase(Base):
    def setUp(self):
        super().setUp()
        # PX8 §14/AC14: the short root is the seat's run area inside a seat and a byte-checked
        # `mkdtemp(prefix='', dir=$TMPDIR)` outside one -- never a hard-coded /tmp path. The old /tmp layout was
        # short enough to bind but wrote outside the run's TMPDIR; `support.fixture_root` keeps the AF_UNIX
        # budget (103 bytes, 9-byte component, 51-byte suffix) without touching the area it does not own.
        self.root = fixture_root(self, "pi-adapter")
        os.environ["ANJIR_PI_HOME"] = self.root
        self.addCleanup(os.environ.pop, "ANJIR_PI_HOME", None)
        # A fixture-specific native id keeps each Pi fixture's owned `pi/<nid>` subtree distinct inside one
        # shared run area; `fixture_child` cleans only that subtree, never the area (spec §14).
        self.nid = "01a13de1-0b13-7326-8174-d64fcd10179d"
        self.dir = fixture_child(self, self.root, "pi", self.nid)
        os.makedirs(self.dir)
        # publish the endpoint length: the derived socket path must stay under the AF_UNIX limit.
        self.assertLess(len(os.path.join(self.dir, "anjir.sock")), 104)
        self._socket_index = 0

    def s(self):
        return {"native_id": self.nid, "harness": "pi"}

    def _socket_path(self, path):
        # Scenario labels are test-only. Keep their endpoint under the AF_UNIX bound at the 43-byte TMPDIR cap.
        if isinstance(path, str) and len(os.fsencode(path)) > SUN_PATH_MAX:
            self._socket_index += 1
            return os.path.join(self.dir, f"s{self._socket_index}.sock")
        return path

    def facts(self, **over):
        d = {"schema": 1, "session_id": self.nid, "pid": os.getpid(),
             "model": "prov/mid", "idle": True, "endpoint": os.path.join(self.dir, "anjir.sock")}
        if "endpoint" in over:
            over["endpoint"] = self._socket_path(over["endpoint"])
        d.update(over)
        with open(os.path.join(self.dir, "facts.json"), "w") as f:
            json.dump(d, f)

    def events(self, *objs):
        with open(os.path.join(self.dir, "events.jsonl"), "a") as f:
            for o in objs:
                f.write(json.dumps(o) + "\n")

    def server(self, path):
        """A real accepting Unix socket on this fixture's owned root (spec §14/AC14: a bind failure fails)."""
        path = self._socket_path(path)
        srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        srv.bind(fixture_socket(path))
        srv.listen(1)
        stop = threading.Event()

        def run():
            srv.settimeout(0.2)
            while not stop.is_set():
                try:
                    c, _ = srv.accept()
                except (socket.timeout, OSError):
                    continue
                c.close()

        t = threading.Thread(target=run, daemon=True)
        t.start()

        def cleanup():
            stop.set()
            t.join(2)
            srv.close()
            try:
                os.unlink(path)
            except OSError:
                pass

        self.addCleanup(cleanup)
        return path

    def injector(self, path, ack=True, raw_ack=None, ack_id=None, hold_open=False, no_ack_close=False,
                 split_ack=False, trickle=False):
        """A real fake-injector reader on this fixture's owned root; a bind failure is a test failure."""
        inj = _PiInjector(fixture_socket(self._socket_path(path)), ack=ack, raw_ack=raw_ack, ack_id=ack_id, hold_open=hold_open,
                          no_ack_close=no_ack_close, split_ack=split_ack, trickle=trickle)
        self.addCleanup(inj.close)
        return inj


class TestPiAdapter(PiBase):
    H = "[anjir conv=c1 msg_id=m-1 "

    def test_p01_log_path_and_facts(self):
        self.facts()
        expected = os.path.join(self.dir, "events.jsonl")
        self.assertEqual(Pi.log_path(self.s()), expected)
        # log_path reads no facts: with facts.json deleted it still returns the derived path
        os.unlink(os.path.join(self.dir, "facts.json"))
        self.assertEqual(Pi.log_path(self.s()), expected)
        # a missing directory: the derived path and _log_size 0
        other = {"native_id": "ffffffff-0000-0000-0000-000000000000", "harness": "pi"}
        self.assertEqual(Pi.log_path(other), os.path.join(self.root, "pi", other["native_id"], "events.jsonl"))
        self.assertEqual(adapters._log_size(Pi, other), 0)
        # the one derivation rule's default root when ANJIR_PI_HOME is unset (no directory read)
        saved = os.environ.pop("ANJIR_PI_HOME", None)
        try:
            self.assertEqual(adapters._pi_dir("x"), os.path.join(os.path.expanduser("~/.anjir"), "pi", "x"))
        finally:
            if saved is not None:
                os.environ["ANJIR_PI_HOME"] = saved
        # unparsable facts: current_model/is_mid_turn are None (never a raise); is_alive raises (AC1/AC3)
        with open(os.path.join(self.dir, "facts.json"), "wb") as f:
            f.write(b"\x00\x01 not json")
        self.assertIsNone(Pi.current_model(self.s()))
        self.assertIsNone(Pi.is_mid_turn(self.s()))
        with self.assertRaises(PiUnknownLiveness):
            Pi.is_alive(self.s())
        # the facts file name is exactly facts.json (the deployment FS is case-sensitive)
        self.facts()
        real_open, seen = open, []

        def spy(path, *a, **k):
            seen.append(os.path.basename(path))
            return real_open(path, *a, **k)

        with mock.patch("builtins.open", spy):
            self.assertEqual(Pi.current_model(self.s()), "prov/mid")
        self.assertIn("facts.json", seen)
        # readable facts: a live pid with a missing endpoint is definite False; a dead pid is False;
        # a foreign pid slot and a broken pid value are unknown (R3/invariant 5), all in-process
        self.facts(pid=os.getpid(), endpoint=os.path.join(self.dir, "gone.sock"))
        self.assertIs(Pi.is_alive(self.s()), False)
        with mock.patch.object(adapters.os, "kill", side_effect=ProcessLookupError("gone")):
            self.assertIs(Pi.is_alive(self.s()), False)
        with mock.patch.object(adapters.os, "kill", side_effect=PermissionError("foreign")):
            with self.assertRaises(PiUnknownLiveness):
                Pi.is_alive(self.s())
        with mock.patch.object(adapters.os, "kill", side_effect=TypeError("bad pid")):
            with self.assertRaises(PiUnknownLiveness):
                Pi.is_alive(self.s())
        # a missing, null or non-string endpoint in readable facts is unknown, not a TypeError escape
        for bad in (None, 123, ""):
            with self.subTest(endpoint=bad):
                self.facts(pid=os.getpid(), endpoint=bad)
                with self.assertRaises(PiUnknownLiveness):
                    Pi.is_alive(self.s())

    def test_p02_model_and_idle(self):
        self.facts()
        self.assertEqual(Pi.current_model(self.s()), "prov/mid")
        self.assertIs(Pi.is_mid_turn(self.s()), False)
        self.facts(model=None)
        self.assertIsNone(Pi.current_model(self.s()))
        self.facts(model=123)  # m3: a non-string model is no model, never a DB value
        self.assertIsNone(Pi.current_model(self.s()))
        self.facts(idle=False)
        self.assertIs(Pi.is_mid_turn(self.s()), True)
        os.unlink(os.path.join(self.dir, "facts.json"))
        self.assertIsNone(Pi.current_model(self.s()))
        self.assertIsNone(Pi.is_mid_turn(self.s()))
        # FP8: parsable facts without an `idle` key are unknown, not busy
        with open(os.path.join(self.dir, "facts.json"), "w") as f:
            json.dump({"schema": 1, "session_id": self.nid, "pid": os.getpid(), "model": "prov/mid",
                       "endpoint": os.path.join(self.dir, "anjir.sock")}, f)
        self.assertIsNone(Pi.is_mid_turn(self.s()))
        # no stale guard: a long turn stays busy
        self.facts(idle=False)
        t = time.time()
        os.utime(os.path.join(self.dir, "facts.json"), (t - 700, t - 700))
        self.assertIs(Pi.is_mid_turn(self.s()), True)

    def test_p03_liveness(self):
        # (a) live child + accepting socket -> True
        sock = self.server(os.path.join(self.dir, "anjir.sock"))
        child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)"])
        self.addCleanup(lambda: (child.terminate(), child.wait(timeout=10)))
        self.facts(pid=child.pid, endpoint=sock)
        self.assertIs(Pi.is_alive(self.s()), True)
        # (b) reaped pid, no socket -> False (a pid proven dead right before the call; ambiguity 6)
        dead = subprocess.Popen([sys.executable, "-c", "pass"])
        dead.wait(timeout=10)
        try:
            os.kill(dead.pid, 0)
        except ProcessLookupError:
            pass
        else:
            self.skipTest("pid reused before the dead-pid subtest")
        self.facts(pid=dead.pid, endpoint=os.path.join(self.dir, "anjir.sock"))
        self.assertIs(Pi.is_alive(self.s()), False)
        # (c) live pid + missing socket file -> False
        self.facts(pid=os.getpid(), endpoint=os.path.join(self.dir, "nope.sock"))
        self.assertIs(Pi.is_alive(self.s()), False)
        # (d) unreadable facts / missing / non-string endpoint -> PiUnknownLiveness
        os.unlink(os.path.join(self.dir, "facts.json"))
        with self.assertRaises(PiUnknownLiveness):
            Pi.is_alive(self.s())
        with open(os.path.join(self.dir, "facts.json"), "wb") as f:
            f.write(b"\x00 not json")
        with self.assertRaises(PiUnknownLiveness):
            Pi.is_alive(self.s())
        self.facts(endpoint=None)
        with self.assertRaises(PiUnknownLiveness):
            Pi.is_alive(self.s())
        self.facts(endpoint=123)
        with self.assertRaises(PiUnknownLiveness):
            Pi.is_alive(self.s())
        with open(os.path.join(self.dir, "facts.json"), "w") as f:
            json.dump({"schema": 1, "session_id": self.nid, "pid": os.getpid(), "model": "prov/mid",
                       "idle": True}, f)
        with self.assertRaises(PiUnknownLiveness):
            Pi.is_alive(self.s())
        # (e) timeout / permission from connect -> PiUnknownLiveness
        def boom(exc):
            class B:
                def __init__(self, *a, **k):
                    pass

                def __enter__(self):
                    return self

                def __exit__(self, *a):
                    return False

                def settimeout(self, t):
                    pass

                def connect(self, p):
                    raise exc
            return B

        self.facts(pid=os.getpid(), endpoint=os.path.join(self.dir, "x.sock"))
        with mock.patch.object(adapters.socket, "socket", boom(socket.timeout("t"))):
            with self.assertRaises(PiUnknownLiveness):
                Pi.is_alive(self.s())
        with mock.patch.object(adapters.socket, "socket", boom(PermissionError("p"))):
            with self.assertRaises(PiUnknownLiveness):
                Pi.is_alive(self.s())
        # (f) a foreign process holds the pid slot -> PiUnknownLiveness. The precondition is a pid that
        # exists and that this process cannot signal, probed rather than assumed: root, and a PID
        # namespace init (pid 1 owned by the same uid and signalable, e.g. the VPS seat sandbox's
        # --unshare-pid), make the classification under test unobservable (F17f).
        with self.subTest(part="f"):
            try:
                os.kill(1, 0)
            except PermissionError:
                pass  # pid 1 exists and is foreign: the precondition holds
            except OSError as e:
                self.skipTest(f"no pid 1 to hold the slot: os.kill(1, 0) raised {e!r}")
            else:
                cause = ("root can signal pid 1" if os.geteuid() == 0
                         else "pid 1 is signalable, as in a PID namespace")
                self.skipTest(f"{cause}; the foreign-pid subtest needs a pid this process cannot signal")
            self.facts(pid=1)
            with self.assertRaises(PiUnknownLiveness):
                Pi.is_alive(self.s())

    def test_p05_delivery_state_queued(self):
        self.assertEqual(pi_delivery_state([{"event": "accepted", "header": self.H, "msg_id": "m-1", "at": "t"}],
                                           self.H), "queued")
        self.assertIsNone(pi_delivery_state(
            [{"event": "accepted", "header": "[anjir conv=c2 msg_id=m-1 ", "msg_id": "m-1", "at": "t"}], self.H))
        self.assertIsNone(pi_delivery_state([{"event": "accepted", "msg_id": "m-1", "at": "t"}], self.H))
        # a non-matching header record before a matching one does not stop the scan
        self.assertEqual(pi_delivery_state(
            [{"event": "accepted", "header": "[anjir conv=c9 msg_id=m-9 ", "msg_id": "m-9"},
             {"event": "accepted", "header": self.H, "msg_id": "m-1", "at": "t"}], self.H), "queued")
        # a turn_done with no injected before it is ignored: the accepted still reads queued
        self.assertEqual(pi_delivery_state(
            [{"event": "accepted", "header": self.H, "msg_id": "m-1", "at": "t"},
             {"event": "turn_done", "header": self.H, "msg_id": "m-1", "at": "t"}], self.H), "queued")

    def test_p06_delivery_state_busy(self):
        injected = {"event": "injected", "header": self.H, "msg_id": "m-1", "at": "t"}
        accepted = {"event": "accepted", "header": self.H, "msg_id": "m-1", "at": "t"}
        self.assertEqual(pi_delivery_state([injected], self.H), "busy")
        self.assertEqual(pi_delivery_state([accepted, injected, accepted], self.H), "busy")

    def test_p07_delivery_state_seen(self):
        injected = {"event": "injected", "header": self.H, "msg_id": "m-1", "at": "t"}
        done = {"event": "turn_done", "header": self.H, "msg_id": "m-1", "at": "t"}
        self.assertEqual(pi_delivery_state([injected, done], self.H), "seen")
        self.assertIsNone(pi_delivery_state([done], self.H))
        # a partial final line is skipped by _read_from
        path = os.path.join(self.dir, "events.jsonl")
        with open(path, "w") as f:
            f.write(json.dumps(injected) + "\n")
            f.write(json.dumps(done)[:-5])
        objs = adapters._read_from(path, 0)
        self.assertEqual(len(objs), 1)
        self.assertEqual(pi_delivery_state(objs, self.H), "busy")

    def test_p08_offset_and_rotation(self):
        path = os.path.join(self.dir, "events.jsonl")
        objs = [{"event": "accepted", "header": self.H, "msg_id": "m-1", "at": "t"},
                {"event": "injected", "header": self.H, "msg_id": "m-1", "at": "t"},
                {"event": "turn_done", "header": self.H, "msg_id": "m-1", "at": "t"}]
        with open(path, "w") as f:
            f.write(json.dumps(objs[0]) + "\n")
            f.write(json.dumps(objs[1]) + "\n")
        off = os.path.getsize(path)
        with open(path, "a") as f:
            f.write(json.dumps(objs[2]) + "\n")
        # records before the offset are invisible: the injected is before it -> None
        self.assertIsNone(pi_delivery_state(adapters._read_from(path, off), self.H))
        # a log now smaller than the recorded offset scans from 0
        size = os.path.getsize(path)
        with open(path, "w") as f:
            f.write(json.dumps(objs[0]) + "\n")
            f.write(json.dumps(objs[1]) + "\n")
        got = adapters._read_from(path, size)
        self.assertEqual([o["event"] for o in got], ["accepted", "injected"])

    def test_p14_record_contract(self):
        injected = {"event": "injected", "header": self.H, "msg_id": "m-1", "at": "t"}
        accepted = {"event": "accepted", "header": self.H, "msg_id": "m-1", "at": "t"}
        done = {"event": "turn_done", "header": self.H, "msg_id": "m-1", "at": "t"}
        # idle-simulated: injected with no accepted -> busy immediately, never queued
        self.assertEqual(pi_delivery_state([injected], self.H), "busy")
        # not-idle-simulated: accepted then injected -> busy; accepted alone -> queued
        self.assertEqual(pi_delivery_state([accepted, injected], self.H), "busy")
        self.assertEqual(pi_delivery_state([accepted], self.H), "queued")
        self.assertEqual(pi_delivery_state([accepted, injected, done], self.H), "seen")
        # the header is matched exactly; a bare matching msg_id is ignored
        wrong = {"event": "injected", "header": "[anjir conv=c1 msg_id=m-2 ", "msg_id": "m-1", "at": "t"}
        self.assertIsNone(pi_delivery_state([wrong], self.H))

    def test_p04_deliver(self):
        text = "[anjir conv=c1 msg_id=m-1 from=a tier=x hop=1/6 reply_to=-]\nhow\n\nbody text"
        # (1) the one JSON line, whole, to a real reader that acks; the ack lets deliver return
        inj = self.injector(os.path.join(self.dir, "anjir.sock"))
        self.facts(endpoint=inj.path)
        Pi.deliver(self.s(), text)
        got = inj.wait_for(1)
        self.assertEqual(len(got), 1)
        self.assertEqual(got[0]["id"], "m-1")
        self.assertEqual(got[0]["header"], "[anjir conv=c1 msg_id=m-1 ")
        self.assertEqual(got[0]["text"], text)  # the multi-line body survives the one-line framing
        # (1b) M3: the text is sent with ensure_ascii=False (the wire bytes carry the UTF-8, never
        # the \uXXXX escapes) -- the spec's "text escaped" framing (kills an ensure_ascii mutation)
        uni = "[anjir conv=c1 msg_id=m-1 from=a tier=x hop=1/6 reply_to=-]\narrow → dash —"
        uni_inj = self.injector(os.path.join(self.dir, "uni.sock"))
        self.facts(endpoint=uni_inj.path)
        Pi.deliver(self.s(), uni)
        uni_inj.wait_for(1)
        self.assertIn("→".encode("utf-8"), uni_inj.raw_received()[0])
        self.assertIn("—".encode("utf-8"), uni_inj.raw_received()[0])
        self.assertNotIn(b"\\u", uni_inj.raw_received()[0])
        uni_inj.close()
        inj.close()
        # (2) a text without an envelope head raises AnjirError (send.send never retries it)
        with self.assertRaises(anjir.AnjirError) as cm_head:
            Pi.deliver(self.s(), "no envelope head here")
        self.assertEqual(str(cm_head.exception), "pi deliver needs an anjir envelope head")
        # (2b) M3/m2: a non-string, empty or missing endpoint is AnjirError, never a TypeError escape
        self.facts(endpoint=123)
        with self.assertRaises(anjir.AnjirError) as cm_ep:
            Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_ep.exception), "pi session has no endpoint")
        self.facts(endpoint="")
        with self.assertRaises(anjir.AnjirError) as cm_ep2:
            Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_ep2.exception), "pi session has no endpoint")
        with open(os.path.join(self.dir, "facts.json"), "w") as f:
            json.dump({"schema": 1, "session_id": self.nid, "pid": os.getpid(),
                       "model": "prov/mid", "idle": True}, f)
        with self.assertRaises(anjir.AnjirError) as cm_ep3:
            Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_ep3.exception), "pi session has no endpoint")
        # (2c) unreadable facts (not a dict) is AnjirError too, never an AttributeError escape
        with open(os.path.join(self.dir, "facts.json"), "wb") as f:
            f.write(b"\x00 not json")
        with self.assertRaises(anjir.AnjirError) as cm_ep4:
            Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_ep4.exception), "pi session has no endpoint")
        # (3) no server listening: the refused connect propagates as OSError
        self.facts(endpoint=os.path.join(self.dir, "gone.sock"))
        with self.assertRaises(OSError):
            Pi.deliver(self.s(), text)
        # (4) a reader that reads the line but never acks: the deadline timeout propagates as OSError
        silent = self.injector(os.path.join(self.dir, "silent.sock"), ack=False)
        self.facts(endpoint=silent.path)
        t0 = time.time()
        with self.assertRaises(OSError) as cm_to:
            Pi.deliver(self.s(), text)
        elapsed = time.time() - t0
        self.assertEqual(str(cm_to.exception), "pi ack deadline exceeded")
        self.assertLess(elapsed, 10.9)  # the one total 10s deadline, not a longer block
        self.assertEqual(len(silent.wait_for(1)), 1)
        silent.close()
        # (4b) M3: a peer that trickles bytes without a newline still hits the one total deadline
        trickle = self.injector(os.path.join(self.dir, "trickle.sock"), trickle=True)
        self.facts(endpoint=trickle.path)
        t1 = time.time()
        with self.assertRaises(OSError) as cm_trickle:
            Pi.deliver(self.s(), text)
        elapsed1 = time.time() - t1
        self.assertEqual(str(cm_trickle.exception), "pi ack deadline exceeded")
        self.assertGreater(elapsed1, 9.5)  # the deadline is ~10s, not raised early
        self.assertLess(elapsed1, 12)
        self.assertEqual(len(trickle.wait_for(1)), 1)
        trickle.close()
        # (4c) M3: the guard is reached when the clock is already at/past the deadline -- the
        # message and the `<= 0` condition are pinned with a patched clock (kills the guard
        # message/condition mutants the socket tests cannot reach)
        guard = self.injector(os.path.join(self.dir, "guard.sock"))
        self.facts(endpoint=guard.path)
        fake = mock.Mock()
        fake.time = fake.monotonic = mock.Mock(side_effect=[1000.0, 1010.0])  # deadline 1010, remaining 0
        with mock.patch.object(adapters, "time", fake):
            with self.assertRaises(OSError) as cm_guard:
                Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_guard.exception), "pi ack deadline exceeded")
        # (4d) M3: with a positive remaining under 1s the call proceeds to the socket and succeeds
        # when the ack arrives (kills a `<= 0` -> `<= 1` condition mutant)
        fast = self.injector(os.path.join(self.dir, "fast.sock"))
        self.facts(endpoint=fast.path)
        ticks2 = iter([1000.0, 1009.05])
        fake2 = mock.Mock()
        fake2.time = fake2.monotonic = mock.Mock(side_effect=lambda *a: next(ticks2, 1009.05))  # remaining 0.95
        with mock.patch.object(adapters, "time", fake2):
            Pi.deliver(self.s(), text)
        self.assertEqual([o["id"] for o in fast.wait_for(1)], ["m-1"])
        fast.close()
        guard.close()
        # (4e) M3: the connect timeout and the recv size are pinned with a fake socket (kills the
        # connect-timeout and recv-size mutants the real-socket tests cannot distinguish)
        timeouts, recvs = [], []

        class FakeSock:
            def __init__(self, *a, **k):
                pass

            def __enter__(self):
                return self

            def __exit__(self, *a):
                return False

            def settimeout(self, t):
                timeouts.append(t)

            def connect(self, p):
                pass

            def sendall(self, b):
                pass

            def recv(self, n):
                recvs.append(n)
                return b"x" * 10 if len(recvs) == 1 else b"\n"  # no newline first, then one

        self.facts(endpoint=os.path.join(self.dir, "fake.sock"))
        fake_clock = mock.Mock()
        fake_clock.time = fake_clock.monotonic = mock.Mock(return_value=1000.0)
        with mock.patch.object(adapters, "time", fake_clock), mock.patch.object(adapters.socket, "socket", FakeSock):
            with self.assertRaises(OSError):
                Pi.deliver(self.s(), text)
        self.assertEqual(timeouts[0], 10)  # the connect timeout, not None/11
        self.assertEqual(recvs, [65536, 65526])  # the 65536 cap minus what is already read
        # (4f) M3: a first chunk exactly at the 65536 cap with no newline ends the read (kills the
        # `<` -> `<=`/`< 65537` boundary mutants)
        recvs2 = []

        class FakeSock2(FakeSock):
            def recv(self, n):
                recvs2.append(n)
                return b"x" * 65536 if len(recvs2) == 1 else b"\n"

        self.facts(endpoint=os.path.join(self.dir, "fake2.sock"))
        fake_clock2 = mock.Mock()
        fake_clock2.time = fake_clock2.monotonic = mock.Mock(return_value=1000.0)
        with mock.patch.object(adapters, "time", fake_clock2), mock.patch.object(adapters.socket, "socket", FakeSock2):
            with self.assertRaises(OSError):
                Pi.deliver(self.s(), text)
        self.assertEqual(recvs2, [65536])
        # (4g) R2-2: one monotonic deadline bounds the send phase too -- a connect that consumes
        # most of the budget leaves the send only the remainder (kills a send phase that gets a
        # fresh 10s, or no timeout at all)
        clock_g = [1000.0]
        send_budget = []

        class BudgetSock:
            def __init__(self, *a, **k):
                self.timeout = None

            def __enter__(self):
                return self

            def __exit__(self, *a):
                return False

            def settimeout(self, t):
                self.timeout = t

            def connect(self, p):
                clock_g[0] += 9.0  # the connect consumes 9s of the 10s budget

            def sendall(self, b):
                send_budget.append(self.timeout)

            def recv(self, n):
                return b'{"ok": true, "id": "m-1"}\n'

        fake_g = mock.Mock()
        fake_g.time = mock.Mock(side_effect=lambda: clock_g[0])
        fake_g.monotonic = mock.Mock(side_effect=lambda: clock_g[0])
        self.facts(endpoint=os.path.join(self.dir, "budget.sock"))
        with mock.patch.object(adapters, "time", fake_g), mock.patch.object(adapters.socket, "socket", BudgetSock):
            Pi.deliver(self.s(), text)
        self.assertEqual(send_budget, [1.0])  # the send gets the remaining budget, not a fresh 10s
        # (4h) R2-2: a connect that consumes the whole budget raises before the send, so no bytes
        # are written (the deadline is checked before sendall too)
        clock_h = [1000.0]
        sends_h = []

        class SpentSock(BudgetSock):
            def connect(self, p):
                clock_h[0] += 10.5

            def sendall(self, b):
                sends_h.append(b)

        fake_h = mock.Mock()
        fake_h.time = mock.Mock(side_effect=lambda: clock_h[0])
        fake_h.monotonic = mock.Mock(side_effect=lambda: clock_h[0])
        self.facts(endpoint=os.path.join(self.dir, "spent.sock"))
        with mock.patch.object(adapters, "time", fake_h), mock.patch.object(adapters.socket, "socket", SpentSock):
            with self.assertRaises(OSError) as cm_spent:
                Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_spent.exception), "pi ack deadline exceeded")
        self.assertEqual(sends_h, [])
        # (5) duplicate delivery: the same id is written again and acked again (the adapter side)
        dup = self.injector(os.path.join(self.dir, "dup.sock"))
        self.facts(endpoint=dup.path)
        Pi.deliver(self.s(), text)
        Pi.deliver(self.s(), text)
        self.assertEqual([o["id"] for o in dup.wait_for(2)], ["m-1", "m-1"])
        dup.close()
        # (5b) M3/m2: a mismatched ack id is an OSError
        mismatch = self.injector(os.path.join(self.dir, "mismatch.sock"), ack_id="other-id")
        self.facts(endpoint=mismatch.path)
        with self.assertRaises(OSError):
            Pi.deliver(self.s(), text)
        mismatch.close()
        # (5c) M3/m2: a non-UTF-8 ack decodes inside the try and is an OSError
        raw = self.injector(os.path.join(self.dir, "rawutf.sock"), raw_ack=b"\xff\xfe\x00\n")
        self.facts(endpoint=raw.path)
        with self.assertRaises(OSError) as cm_utf:
            Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_utf.exception), "pi ack missing or mismatched")
        raw.close()
        # (5d) M3/m2: a non-JSON ack is an OSError
        bad = self.injector(os.path.join(self.dir, "badjson.sock"), raw_ack=b"not json\n")
        self.facts(endpoint=bad.path)
        with self.assertRaises(OSError) as cm_json:
            Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_json.exception), "pi ack missing or mismatched")
        bad.close()
        # (5e) M3: a peer that acks but keeps the connection open is fine -- the newline ends the
        # read, not the close (kills a `data += chunk`/break/length-condition mutation)
        held = self.injector(os.path.join(self.dir, "held.sock"), hold_open=True)
        self.facts(endpoint=held.path)
        t_held = time.time()
        Pi.deliver(self.s(), text)
        self.assertLess(time.time() - t_held, 5)  # the newline ends the read, not the peer's close
        self.assertEqual([o["id"] for o in held.wait_for(1)], ["m-1"])
        held.close()
        # (5f) M3: the ack split across two writes is re-joined by the recv loop
        split = self.injector(os.path.join(self.dir, "split.sock"), split_ack=True)
        self.facts(endpoint=split.path)
        Pi.deliver(self.s(), text)
        self.assertEqual([o["id"] for o in split.wait_for(1)], ["m-1"])
        split.close()
        # (5g) M3: a peer that reads the line then closes without an ack is an OSError, never a
        # silent success (kills a `break`->`return` mutation)
        closed = self.injector(os.path.join(self.dir, "closed.sock"), no_ack_close=True)
        self.facts(endpoint=closed.path)
        with self.assertRaises(OSError) as cm_closed:
            Pi.deliver(self.s(), text)
        self.assertEqual(str(cm_closed.exception), "pi ack missing or mismatched")
        self.assertEqual([o["id"] for o in closed.wait_for(1)], ["m-1"])
        closed.close()
        # --- the send path with the real Pi (pr-1 finding 5) ---
        ad = {"pi": Pi, "claude": _Injector}
        p = in_project_p()
        p.start()
        self.addCleanup(p.stop)
        anjir.upsert_session(self.conn, "piseat", "pi", self.nid, None, "/w", None, "test", adapters=ad)
        anjir.upsert_session(self.conn, "pm", "claude", "pm-sid", None, "/w", None, "test", adapters=ad)
        self.conn.execute("UPDATE sessions SET project_id='p'")
        anjir.open_conversation(self.conn, "c1", "p", max_hops=12)
        # (6) with an ack: sent is recorded only on the ack
        acked = self.injector(os.path.join(self.dir, "acked.sock"))
        self.facts(endpoint=acked.path)
        mid, results = anjir.send(self.conn, "c1", "pm", ["piseat"], "q", adapters=ad)
        self.assertEqual(results, {"piseat": "sent"})
        self.assertEqual([o["id"] for o in acked.wait_for(1)], [mid])
        acked.close()
        # (7) no ack: failed, and the adapter's OSError drives exactly one retry (two delivery lines)
        silent2 = self.injector(os.path.join(self.dir, "silent2.sock"), ack=False)
        self.facts(endpoint=silent2.path)
        mid2, results2 = anjir.send(self.conn, "c1", "pm", ["piseat"], "q2", adapters=ad)
        self.assertEqual(results2, {"piseat": "failed"})
        self.assertEqual([o["id"] for o in silent2.wait_for(2)], [mid2, mid2])
        silent2.close()
        # (8) no listener: is_alive refuses, the send fails with no silent success
        self.facts(endpoint=os.path.join(self.dir, "nolisten.sock"))
        mid3, results3 = anjir.send(self.conn, "c1", "pm", ["piseat"], "q3", adapters=ad)
        self.assertEqual(results3, {"piseat": "failed"})
        row = self.conn.execute("SELECT error FROM messages WHERE msg_id=?", (mid3,)).fetchone()
        self.assertEqual(row["error"], "not_alive")

    def test_p15_unmatched_mapping(self):
        self.facts(idle=True)
        ad = {"pi": _Injector, "claude": _Injector}
        p = in_project_p()
        p.start()
        self.addCleanup(p.stop)
        anjir.upsert_session(self.conn, "piseat", "pi", self.nid, None, "/w", None, "test", adapters=ad)
        anjir.upsert_session(self.conn, "pm", "claude", "pm-sid", None, "/w", None, "test", adapters=ad)
        self.conn.execute("UPDATE sessions SET project_id='p'")
        anjir.open_conversation(self.conn, "c1", "p", max_hops=12)
        mid, results = anjir.send(self.conn, "c1", "pm", ["piseat"], "q", adapters=ad)
        self.assertEqual(results, {"piseat": "sent"})
        row = self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (mid,)).fetchone()
        self.assertIsNotNone(row["recipient_log_offset"])
        h = core_envelope.envelope_header("c1", mid)
        self.events({"event": "accepted", "header": h, "msg_id": mid, "at": "t"},
                    {"event": "unmatched", "header": h, "msg_id": mid, "at": "t"})
        path = Pi.log_path(self.s())
        self.assertIsNone(pi_delivery_state(adapters._read_from(path, row["recipient_log_offset"]), h))
        # an unmatched whose header matches no message changes nothing
        other = [{"event": "accepted", "header": h, "msg_id": mid, "at": "t"},
                 {"event": "unmatched", "header": "[anjir conv=c1 msg_id=m-other ", "msg_id": "m-other"}]
        self.assertEqual(pi_delivery_state(other, h), "queued")
        # FP8/§3.1.3 exception: an unmatched then a later matching injected reads busy
        self.assertEqual(pi_delivery_state(
            [{"event": "accepted", "header": h, "msg_id": mid, "at": "t"},
             {"event": "unmatched", "header": h, "msg_id": mid, "at": "t"},
             {"event": "injected", "header": h, "msg_id": mid, "at": "t"}], h), "busy")
        # R2-1: records are read in file order. A header-matched `unmatched` cancels an earlier
        # `injected` (the idle send failed and was rolled back): the header reads no delivery.
        inj_rec = {"event": "injected", "header": h, "msg_id": mid, "at": "t"}
        unm_rec = {"event": "unmatched", "header": h, "msg_id": mid, "at": "t"}
        self.assertIsNone(pi_delivery_state([inj_rec, unm_rec], h))
        # ... and a later matching `injected` makes it busy again
        self.assertEqual(pi_delivery_state([inj_rec, unm_rec, inj_rec], h), "busy")
        # ... and a `turn_done` after that later `injected` reads seen
        self.assertEqual(pi_delivery_state(
            [inj_rec, unm_rec, inj_rec, {"event": "turn_done", "header": h, "msg_id": mid, "at": "t"}],
            h), "seen")
        # reply_state: unacked before STALE_AFTER, stale after it, with idle:true facts
        self.assertEqual(views.reply_state(self.conn, row, time.time(), {"pi": Pi}, {}), "unacked")
        old = time.time() + adapters.STALE_AFTER + 5
        self.assertEqual(views.reply_state(self.conn, row, old, {"pi": Pi}, {}), "stale")
        # unparsable facts: still unacked fresh (no adapter consulted), stale past STALE_AFTER
        with open(os.path.join(self.dir, "facts.json"), "wb") as f:
            f.write(b"\x00 not json")
        self.assertEqual(views.reply_state(self.conn, row, time.time(), {"pi": Pi}, {}), "unacked")
        self.assertEqual(views.reply_state(self.conn, row, old, {"pi": Pi}, {}), "stale")
        # the message appears in unanswered_data only after STALE_AFTER
        out = views.unanswered_data(self.conn, None, True, "p", {"pi": Pi}, old)
        self.assertEqual([i["msg_id"] for i in out["items"]], [mid])


    def test_n01_system_heads_to_pi_deliver(self):
        inj = self.injector(os.path.join(self.dir, "sys.sock"))
        self.facts(endpoint=inj.path)
        # the captured release notice m-af90476b64ac: the id is the notice's own msg_id
        notice = ("[anjir notice msg_id=m-af90476b64ac to=pi-01a143a6]\n"
                  "anjir: information only; do not reply.\n\n"
                  "m-5c9b381b0b3a rel024 vps-claude: seen, no reply")
        Pi.deliver(self.s(), notice)
        got = inj.wait_for(1)
        self.assertEqual(len(got), 1)
        self.assertEqual(got[0]["id"], "m-af90476b64ac")
        self.assertEqual(got[0]["header"], "[anjir notice msg_id=m-af90476b64ac to=pi-01a143a6] ")
        self.assertEqual(got[0]["text"], notice)
        # the waive-shaped notice: the same head, its own id
        waive = ("[anjir notice msg_id=m-w to=rv]\n"
                 "anjir: information only; do not reply.\n\n"
                 "the user waived your verdict on m-xyz: done")
        Pi.deliver(self.s(), waive)
        got = inj.wait_for(2)
        self.assertEqual(got[1]["id"], "m-w")
        self.assertEqual(got[1]["header"], "[anjir notice msg_id=m-w to=rv] ")
        self.assertEqual(got[1]["text"], waive)
        # a profile: fresh per-call head id, the seat in the header
        prof = "[anjir profile seat=pm]\nYour seat in this team.\n\nposition: x"
        Pi.deliver(self.s(), prof)
        got = inj.wait_for(3)
        self.assertEqual(got[2]["header"], "[anjir profile seat=pm] ")
        self.assertTrue(got[2]["id"].startswith("head:pm#m-"))
        self.assertEqual(got[2]["text"], prof)
        # a handoff: fresh per-call head id, the seat address in the header
        hand = "[anjir handoff seat=x@p]\n<inject>\nHANDOFF-BODY"
        Pi.deliver(self.s(), hand)
        got = inj.wait_for(4)
        self.assertEqual(got[3]["header"], "[anjir handoff seat=x@p] ")
        self.assertTrue(got[3]["id"].startswith("head:x@p#m-"))
        self.assertEqual(got[3]["text"], hand)
        # repeated identical id-less text: two deliveries, distinct fresh ids
        Pi.deliver(self.s(), prof)
        Pi.deliver(self.s(), prof)
        got = inj.wait_for(6)
        self.assertEqual(len(got), 6)
        self.assertEqual([g["header"] for g in got[4:]], ["[anjir profile seat=pm] "] * 2)
        self.assertTrue(all(g["id"].startswith("head:pm#m-") for g in got[4:]))
        self.assertNotEqual(got[4]["id"], got[5]["id"])
        # a system delivery without an ack still hits the existing absolute deadline
        silent = self.injector(os.path.join(self.dir, "sys-noack.sock"), ack=False)
        self.facts(endpoint=silent.path)
        with self.assertRaises(OSError) as cm:
            Pi.deliver(self.s(), notice)
        self.assertEqual(str(cm.exception), "pi ack deadline exceeded")
        self.assertEqual(len(silent.wait_for(1)), 1)

    def test_n02_head_classes(self):
        # publish an accepting endpoint first, so a refusal-bypass mutant fails on the pin, not on a
        # missing endpoint
        inj = self.injector(os.path.join(self.dir, "classes.sock"))
        self.facts(endpoint=inj.path)
        for bad in ("no envelope head here", "", None):
            with self.subTest(bad=bad):
                with self.assertRaises(anjir.AnjirError) as cm:
                    Pi.deliver(self.s(), bad)
                self.assertEqual(str(cm.exception), "pi deliver needs an anjir envelope head")
        # the conv head still parses: id and header unchanged
        text = "[anjir conv=c1 msg_id=m-1 from=a tier=x hop=1/6 reply_to=-]\nbody"
        Pi.deliver(self.s(), text)
        got = inj.wait_for(1)
        self.assertEqual(len(got), 1)
        self.assertEqual(got[0]["id"], "m-1")
        self.assertEqual(got[0]["header"], "[anjir conv=c1 msg_id=m-1 ")
        self.assertEqual(got[0]["text"], text)

    def test_pi3_head_grammar_boundaries(self):
        """PI3 R2/AC2: the one head grammar refuses malformed side and normal tokens (ids and seats
        carry neither whitespace nor `]`), requires the exact notice shape, and ends the head at its
        first terminator even when the body carries a later `]`."""
        inj = self.injector(os.path.join(self.dir, "grammar.sock"))
        self.facts(endpoint=inj.path)
        bad = [
            "no envelope head here", "", None,
            # notice shape: to= is required, no extra field, fixed order, one closing bracket
            "[anjir notice msg_id=m-1]\nbody]",
            "[anjir notice msg_id=m-1 to=pib extra=x]\nbody]",
            "[anjir notice to=pib msg_id=m-1]\nbody]",
            "[anjir notice msg_id=m-1 to=pib\nbody]",
            "[anjir notice msg_id=m-1 to=]\nbody]",
            "[anjir notice msg_id=m]bad to=pib]",
            # profile/handoff shape: no extra field, one closing bracket
            "[anjir profile seat=pm extra=1]\nbody]",
            "[anjir profile seat=pm\nbody]",
            "[anjir handoff seat=pm@p extra=1]\nbody]",
            "[anjir handoff seat=pm@p\nbody]",
            # a head must end at its first terminator: a later `]` never joins the token
            "[anjir notice msg_id=m-1 to=pi]body]",
        ]
        for ch in (" ", "\t", "\n", "\r", "\u00a0", "]"):
            bad += [f"[anjir notice msg_id=m{ch}1 to=pib]\nbody]",
                    f"[anjir notice msg_id=m-1 to=pib{ch}x]\nbody]",
                    f"[anjir profile seat=pm{ch}x]\nbody]",
                    f"[anjir handoff seat=pm{ch}p@p]\nbody]"]
        # an internal `]` followed by more token text and a second closing bracket
        bad += ["[anjir profile seat=p]m]\nbody]",
                "[anjir handoff seat=p]m@p]\nbody]",
                "[anjir notice msg_id=m]1 to=pib]\nbody]",
                "[anjir notice msg_id=m-1 to=p]ib]\nbody]",
                "[anjir handoff seat=a\tb]"]
        # the normal head keeps its own strict tokens for conv and msg_id
        for ch in ("\t", "\n", "\r", "\u00a0", "]"):
            bad.append(f"[anjir conv=c{ch}1 msg_id=m-1 from=a tier=x hop=1/6 reply_to=-]\nbody]")
            bad.append(f"[anjir conv=c1 msg_id=m{ch}1 from=a tier=x hop=1/6 reply_to=-]\nbody]")
        for text in bad:
            with self.subTest(bad=text):
                # a refusal is decided before any endpoint access: the sentinel proves it
                with mock.patch.object(Pi, "_facts", side_effect=AssertionError("endpoint accessed")):
                    with self.assertRaises(anjir.AnjirError) as cm:
                        Pi.deliver(self.s(), text)
                self.assertEqual(str(cm.exception), "pi deliver needs an anjir envelope head")
        self.assertEqual(inj.received(), [])  # nothing reached the endpoint
        # valid side heads: the exact wire text, header = first line + space, id per class
        notice = "[anjir notice msg_id=m-1 to=pib]\nbody]"
        prof = "[anjir profile seat=pm]\nbody]"
        hand = "[anjir handoff seat=pm@p]\nbody]"
        Pi.deliver(self.s(), notice)
        Pi.deliver(self.s(), prof)
        Pi.deliver(self.s(), hand)
        got = inj.wait_for(3)
        self.assertEqual([g["text"] for g in got], [notice, prof, hand])
        self.assertEqual([g["header"] for g in got], ["[anjir notice msg_id=m-1 to=pib] ",
                                                       "[anjir profile seat=pm] ",
                                                       "[anjir handoff seat=pm@p] "])
        self.assertEqual(got[0]["id"], "m-1")
        self.assertRegex(got[1]["id"], r"^head:pm#m-[0-9a-f]{12}$")
        self.assertRegex(got[2]["id"], r"^head:pm@p#m-[0-9a-f]{12}$")
        # an id-less head repeated gets a fresh id each time
        Pi.deliver(self.s(), prof)
        Pi.deliver(self.s(), hand)
        got = inj.wait_for(5)
        self.assertEqual([g["header"] for g in got[3:]], ["[anjir profile seat=pm] ",
                                                          "[anjir handoff seat=pm@p] "])
        self.assertNotEqual(got[3]["id"], got[1]["id"])
        self.assertNotEqual(got[4]["id"], got[2]["id"])
        self.assertTrue(all(g["id"].startswith("head:pm#m-") for g in (got[1], got[3])))
        self.assertTrue(all(g["id"].startswith("head:pm@p#m-") for g in (got[2], got[4])))
        # a head with no body at all is still a valid head (the terminator is newline or end)
        for head in ("[anjir notice msg_id=m-2 to=pib]", "[anjir profile seat=pm]",
                     "[anjir handoff seat=pm@p]"):
            with self.subTest(head=head):
                side = Pi._side_head(head)
                self.assertIsNotNone(side)
                self.assertEqual(side[0], head + " ")
        # the normal head is unchanged: id and header from the same first line
        conv = "[anjir conv=c1 msg_id=m-1 from=a tier=x hop=1/6 reply_to=-]\nbody]"
        Pi.deliver(self.s(), conv)
        got = inj.wait_for(6)
        self.assertEqual(got[5]["id"], "m-1")
        self.assertEqual(got[5]["header"], "[anjir conv=c1 msg_id=m-1 ")
        self.assertEqual(got[5]["text"], conv)

    def test_pi3_side_head_builder(self):
        """PI3 R2/AC2: one builder formats the three side heads from shared templates; it validates
        only the argument shape, while Pi alone applies the strict grammar to the token contents."""
        notice = adapters._side_head_text("notice", msg_id="m-1", target="pib")
        prof = adapters._side_head_text("profile", seat="pm")
        hand = adapters._side_head_text("handoff", seat="pm@p")
        self.assertEqual(notice, "[anjir notice msg_id=m-1 to=pib]")
        self.assertEqual(prof, "[anjir profile seat=pm]")
        self.assertEqual(hand, "[anjir handoff seat=pm@p]")
        self.assertNotIn("\n", notice + prof + hand)  # the builder returns the head only
        self.assertFalse(notice.endswith(" "))
        self.assertEqual(Pi._side_head(notice + "\nbody]"), (notice + " ", "m-1"))
        self.assertEqual(Pi._side_head(prof + "\nbody]")[0], prof + " ")
        self.assertRegex(Pi._side_head(prof + "\nbody]")[1], r"^head:pm#m-[0-9a-f]{12}$")
        self.assertEqual(Pi._side_head(hand + "\nbody]")[0], hand + " ")
        self.assertRegex(Pi._side_head(hand + "\nbody]")[1], r"^head:pm@p#m-[0-9a-f]{12}$")
        # argument-shape mistakes are programming errors: an AnjirError, never a KeyError/TypeError
        wrong = [
            ("nope", {"seat": "pm"}),
            ("notice", {"msg_id": "m-1"}),
            ("notice", {"target": "pib"}),
            ("profile", {}),
            ("handoff", {}),
            ("notice", {"msg_id": None, "target": "pib"}),
            ("notice", {"msg_id": "", "target": "pib"}),
            ("notice", {"msg_id": 1, "target": "pib"}),
            ("profile", {"seat": None}),
            ("profile", {"seat": ""}),
            ("profile", {"seat": ["pm"]}),
            ("notice", {"msg_id": "m-1", "target": "pib", "seat": "pm"}),
            ("profile", {"seat": "pm", "msg_id": "m-extra"}),
            ("handoff", {"seat": "pm@p", "target": "pib"}),
        ]
        for kind, fields in wrong:
            with self.subTest(kind=kind, fields=fields):
                with self.assertRaises(anjir.AnjirError) as cm:
                    adapters._side_head_text(kind, **fields)
                self.assertEqual(str(cm.exception), "invalid anjir side head")
        # forbidden characters are emitted verbatim by the formatter (legacy Claude/Codex text is not
        # rewritten) and refused by the one Pi grammar
        legacy = {
            ("notice", "msg_id", "target"): "[anjir notice msg_id={} to=pib]",
            ("notice", "target", "msg_id"): "[anjir notice msg_id=m-1 to={}]",
            ("profile", "seat", None): "[anjir profile seat={}]",
            ("handoff", "seat", None): "[anjir handoff seat={}]",
        }
        for (kind, field, other), template in legacy.items():
            for ch in (" ", "\t", "\n", "\r", "\u00a0", "]"):
                value = "p]m" if ch == "]" else f"p{ch}m"  # an internal ] gets more token text after it
                if other is not None:
                    fields = {field: value, other: "pib" if other == "target" else "m-1"}
                else:
                    fields = {field: value}
                with self.subTest(kind=kind, field=field, ch=ch):
                    head = adapters._side_head_text(kind, **fields)
                    self.assertEqual(head, template.format(value))
                    self.assertIsNone(Pi._side_head(head + "\nbody]"))


if __name__ == "__main__":
    unittest.main()
