"""PX8 Task 7 (R2, R3; AC2): the private same-user runner transport and connection-owned cancellation.

Every endpoint, lock, runner record, ledger and fixture script lives below this test's owned short TMPDIR
(`tempfile.mkdtemp(prefix='', dir=os.environ['TMPDIR'])`, asserted against the spec's byte budgets before any
bind). No test binds, connects to, unlinks or creates the production endpoint, and no test starts the real
daemon, a backend or a seat: `serve` runs in a thread of this process (or in a fixture daemon script that only
imports `serve`), and every child is a fixture process whose pid/pgid this test records, terminates and asserts
gone.
"""
import io, json, os, shutil, signal, socket, sqlite3, stat, struct, subprocess, sys, tempfile, textwrap, threading, time, uuid
import fcntl
from unittest import mock

import anjirlib.core.db as db
import anjirlib.core.account_guard as account_guard
import anjirlib.core.seat_names as seat_names
import anjirlib.core.seat_runs as seat_runs
import anjirlib.core.seat_recorder as seat_recorder
import anjirlib.core.seat_reports as seat_reports
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_sandbox as seat_sandbox
import anjirlib.core.preflight as preflight
import anjirlib.core.runner_bootstrap as runner_bootstrap
import pf_helpers
from test_seat_runs_process import (FIXTURE_LABEL_ARGS, FIXTURE_LABELS, fixture_policy_text, seed_fixture_competence,
                                    seed_fixture_policy)
from support import Base, fixture_child, fixture_root, fixture_socket, seed_config
PF_MODEL = "openai/gpt-6.1-sol"  # PF R5: a model must resolve a quota lane
PF_CLAUDE_MODEL = "claude-opus-5-5"
# LANE-PRUNE AC10/R18: the PM launch guard reads a fresh profile; this is the recorded usable shape.
ACCOUNT_A = {"organization": {"subscription_status": "active", "billing_type": "stripe_subscription",
                             "organization_type": "claude_max"},
             "account": {"has_claude_max": True, "has_claude_pro": False}}

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PY = sys.executable
FD_DIR = "/dev/fd" if os.path.isdir("/dev/fd") else "/proc/self/fd"
CHILD_SIGNALS = """
import os, signal, sys, time
path, mode = sys.argv[1], sys.argv[2]
def record(num, frame):
    with open(path, "a", encoding="utf-8") as handle:
        handle.write("%d\\n" % num)
for name in ("SIGINT", "SIGTERM", "SIGHUP"):
    signal.signal(getattr(signal, name), record)
print("ready", flush=True)
if mode == "quick":
    sys.exit(7)
time.sleep(30)
"""


def open_fds():
    return sorted(int(name) for name in os.listdir(FD_DIR) if name.isdigit())


def wait_fds(expected, timeout=3.0):
    """Poll until the open descriptor set equals `expected` (a serve thread may still be closing), then return it."""
    deadline = time.time() + timeout
    while True:
        current = open_fds()
        if current == expected or time.time() > deadline:
            return current
        time.sleep(0.02)


def fd_open(fd):
    try:
        os.fstat(int(fd))
    except OSError:
        return False
    return True


PING_HANDLER = '''\
"""Fixture request handler for the reuse carrier: an `accepted`/`finished` answer, status 3 for `ping`."""

def handler(conn):
    payload = conn.request["payload"]
    run_id = "r-000000000001"
    conn.accept(run_id)
    status = 3 if payload.get("override") == "ping" else 0
    conn.finish({"run_id": run_id, "exit_code": status, "status": status, "verdict": "ok"})
'''

# The test-side wrapper (decision row F16o) runs the product's real `main()` entrypoint, so each fixture daemon
# takes its own startup lock, publishes readiness, and performs shutdown cleanup through the product path. Only
# the request handler and pre-readiness recovery are substituted. Its watchdog first requests that cooperative
# path, then enforces the fixture deadline even when the main thread is blocked in sleep or I/O.
FIXTURE_RUNNER = '''\
import _thread, os, sys, threading, time
sys.path.insert(0, __REPO__)
import anjirlib.core.seat_runner as seat_runner

args = sys.argv[1:]
endpoint = None
directory = os.path.dirname(os.path.abspath(__file__))
home = os.environ["PX8_FIXTURE_HOME"]
for index, value in enumerate(args):
    if value == "--serve" and index + 1 < len(args):
        endpoint = args[index + 1]
assert endpoint, args
with open(os.path.join(directory, "started-%d" % os.getpid()), "w", encoding="utf-8") as mark:
    mark.write("started")

def watchdog():
    deadline = time.time() + __DEADLINE__
    while time.time() < deadline:
        if os.path.exists(os.path.join(directory, "stop")):
            break
        time.sleep(0.05)
    _thread.interrupt_main()  # ordinary fixtures run main's cooperative shutdown path first
    time.sleep(0.2)  # bounded grace; interrupt_main cannot wake blocking sleep or native I/O
    with open(os.path.join(directory, "exited-%d" % os.getpid()), "w", encoding="utf-8") as mark:
        mark.write("exited")
    os._exit(1)

sys.path.insert(0, directory)
import handler as fixture_handler
seat_runner._served_databases = lambda: []
_slow = float(os.environ.get("PX8_FIXTURE_SLOW", "0") or 0)
seat_runner.recover_pm_sessions = (lambda anjir_home, **kw: time.sleep(_slow)) if _slow else \
    (lambda anjir_home, **kw: None)
seat_runner._serve_request = fixture_handler.handler
# Every argument is forwarded verbatim: the wrapper must not filter or add flags, or a test of an accepted or
# refused flag would observe the wrapper instead of the product's parser. Only the installation home comes from
# the environment, because the product's own spawn argv does not carry it.
argv = list(args)
if "--anjir-home" not in argv:
    argv += ["--anjir-home", home]
code = 1
try:
    threading.Thread(target=watchdog, daemon=True).start()
    code = seat_runner.main(argv)
except seat_runner.AnjirError as error:
    print(f"fixture runner refused: {error}", file=sys.stderr, flush=True)
    code = 2
finally:
    with open(os.path.join(directory, "exited-%d" % os.getpid()), "w", encoding="utf-8") as mark:
        mark.write("exited")
    os._exit(code)
'''


def run_frame(payload, request_id=None, verb="run"):
    return {"v": 1, "request_id": request_id or uuid.uuid4().hex, "verb": verb, "payload": payload}


def seat_payload(**over):
    payload = {"kind": "seat", "mode": "refuse", "refusal_reason": "preflight refusal", "slice": "px8", "phase": "develop", "seat": "developer",
               "model": "m1", "argv": ["claude"], "cwd": "/x", "project_id": "p" * 8, "db_path": "/x/db",
               "log": "/x/log", "brief_path": "/x/BRIEF.md", "brief_sha256": "0" * 64, "env": {},
               "env_names": [], "override": None, "harness_ref": None, "resume_run": None,
               "guard_rules": [], "actor": None, "seat_address": None, "gap_line": None}
    payload.update(over)
    if payload["mode"] == "execute":
        payload.pop("refusal_reason", None)  # execute mode has no refusal_reason field (spec §3)
    return payload


class RunnerTest(Base):
    """Owned short fixture root, one directory per fixture endpoint, tracked children and patched client."""

    def setUp(self):
        super().setUp()
        self.root = tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"])
        self.addCleanup(shutil.rmtree, self.root, True)
        self.endpoint = self.fixture_endpoint("main")
        self.home = os.path.join(self.root, "home")
        os.makedirs(self.home, mode=0o700, exist_ok=True)
        # A missed in-process seam cannot consult the installation runner state: all default-home lookups resolve
        # inside this test's owned root, and fixture subprocesses inherit the same HOME.
        home_env = mock.patch.dict(os.environ, {"HOME": self.home})
        home_env.start()
        self.addCleanup(home_env.stop)
        # Every in-process fixture path uses this test-owned empty ledger list rather than the default helper.
        # Therefore it cannot open the installation served-database list; child wrappers make the same replacement.
        served = mock.patch.object(seat_runner, "_served_databases", lambda: [])
        served.start()
        self.addCleanup(served.stop)
        self.procs = []
        self.fixtures = []  # owned fixture directories: registered before any spawn, stopped by teardown
        self.threads = []
        self.thread_errors = []
        self.addCleanup(self._reap)
        self.addCleanup(self.stop_fixtures)
        # The marker sets a fixture directory may legitimately grow during one test (a restarted daemon).
        self.FIXTURE_STOP_WAIT = 30.0

    def fixture_endpoint(self, name):
        """`<TMPDIR>/<short>/<name>/sock`, byte-checked against spec §14/§12 before any bind."""
        assert len(os.fsencode(name)) <= 9, name
        endpoint = os.path.join(self.root, name, "sock")
        assert len(os.fsencode(endpoint)) <= 103, endpoint
        suffix = os.fsencode(endpoint)[len(os.fsencode(os.path.realpath(os.environ["TMPDIR"]).rstrip("/"))):]
        assert len(suffix) <= 51, suffix
        return endpoint

    def start_thread(self, target, *, name="fixture", args=(), daemon=True, errors=None):
        """Start a thread whose cleanup sets its stop event and joins it with a bound.

        Every thread a test starts is registered here: a failing assertion must never leave a live thread that
        keeps the interpreter (and therefore the whole run) alive.
        """
        stop = threading.Event()

        def body():
            try:
                target(stop)
            except BaseException as error:  # noqa: BLE001 -- recorded, surfaced by the assertions
                (self.thread_errors if errors is None else errors).append(error)

        thread = threading.Thread(target=body, args=args, name=name, daemon=daemon)
        self.threads.append((thread, stop))
        thread.start()

        def finish():
            stop.set()
            thread.join(30)
            self.assertFalse(thread.is_alive(), f"thread {name} did not stop within 30 seconds")

        self.addCleanup(finish)
        return thread, stop

    def benign_signals(self, *signums):
        """A recording no-op handler for the given signals.

        A test that signals its own process must never race the recorder's own handler installation: a signal
        delivered after `request_run` restored the *default* handler would kill the whole suite. With a benign
        handler already installed, `request_run` replaces it for the call and restores it after, so a late
        signal is recorded here and nothing dies. `SIG_IGN` is left alone (it must stay ignored).
        """
        case = self
        previous, seen = {}, []

        def handler(num, frame):
            seen.append(num)

        for signum in signums:
            previous[signum] = signal.getsignal(signum)
            signal.signal(signum, handler)

        def restore():
            for signum, old in previous.items():
                signal.signal(signum, old)

        self.addCleanup(restore)
        return seen

    def recv_refuses(self, sock, needle, what):
        """Assert `recv_frame` refuses with a named error, on a bounded read.

        A missing length/ancillary check would otherwise block waiting for a body that never comes: the short
        timeout turns that into a named assertion instead of a hung test (this exact hang cost one run).
        """
        sock.settimeout(5.0)
        try:
            seat_runner.recv_frame(sock, descriptors=0)
        except seat_runner.AnjirError as error:
            self.assertIn(needle, str(error), what)
            return error
        except (socket.timeout, TimeoutError):
            self.fail(f"{what}: recv_frame blocked on a body it should have refused from the header")
        self.fail(f"{what}: recv_frame accepted the frame instead of refusing it")

    def sockpair(self):
        left, right = socket.socketpair()
        self.addCleanup(left.close)
        self.addCleanup(right.close)
        return left, right

    def track(self, proc):
        """Register a `Popen` handle this test holds: teardown may `wait`/`kill` through the handle itself."""
        self.procs.append(proc)
        return proc

    # -- fixture daemons: cooperative stop, fixture-directory ownership, enforced 120 s deadline ----------
    #
    # Shared invariant (decision row F16o, `docs/decisions.md`): every process a test starts stops on every
    # path (pass, failed assertion, error, killed test runner), and no test signals a process by a number it
    # cannot prove it owns at the moment of the signal. So a fixture daemon is never signalled by a stored pid:
    # it stops when a `stop` file appears in its fixture directory (through the runner's own stop path, so its
    # shutdown cleanup runs), or on its own 120 s deadline from start. Ownership is the fixture directory,
    # registered here before any spawn; teardown writes `stop` in every registered directory and waits, bounded,
    # for the `exited-<pid>` marker of every `started-<pid>`.
    FIXTURE_DEADLINE = 120.0

    def fixture_dir(self, name):
        """An owned fixture directory: the unit of daemon ownership, registered before any spawn."""
        directory = os.path.join(self.root, name)
        os.makedirs(directory, mode=0o700, exist_ok=True)
        if directory not in self.fixtures:
            self.fixtures.append(directory)
        return directory

    def fixture_daemon(self, directory, handler_source):
        """Write the test-side wrapper that runs the product entrypoint and records its lifecycle markers.

        The wrapper takes the endpoint from the argv the product builds, so the real `main`/`serve` paths stay
        under test. It writes `started-<pid>` before serving and `exited-<pid>` on ordinary or forced exit; its
        watchdog requests the runner's cooperative stop path, then calls `os._exit` after bounded grace.
        """
        with open(os.path.join(directory, "handler.py"), "w", encoding="utf-8") as handle:
            handle.write(handler_source)
        script = os.path.join(directory, "fixture-runner.py")
        with open(script, "w", encoding="utf-8") as handle:
            handle.write(FIXTURE_RUNNER.replace("__REPO__", repr(REPO))
                         .replace("__DEADLINE__", repr(self.FIXTURE_DEADLINE)))
        return script

    def daemon_python(self, directory, handler_source):
        """A `python` argument for `ensure_runner` that keeps the fixture daemon's pid and its markers.

        The product's spawn path takes the interpreter as an argument (`_daemon_argv(python, endpoint)`), so
        this shim observes the real spawn and the child-owned startup lock without patching product code. The
        shim `exec`s, so the pid the product sees is the daemon's own and the fixture directory stays the only
        ownership it needs.
        """
        script = self.fixture_daemon(directory, handler_source)
        path = os.path.join(directory, "python-shim")
        with open(path, "w", encoding="utf-8") as handle:
            # The product's argv is `python -B -m anjirlib.core.seat_runner ...`; this shim *is* that interpreter
            # and module, so it drops exactly that prefix and forwards every remaining argument verbatim.
            handle.write(f"#!/bin/sh\n"
                         f"[ \"$1\" = \"-B\" ] && shift\n"
                         f"[ \"$1\" = \"-m\" ] && [ \"$2\" = \"anjirlib.core.seat_runner\" ] && shift 2\n"
                         f"exec '{PY}' -B '{script}' \"$@\"\n")
        os.chmod(path, 0o755)
        return path

    def stop_fixtures(self):
        """Stop every owned fixture daemon cooperatively and wait, bounded, for each `exited-<pid>`.

        Every registered directory is attempted before anything is raised, so one stuck fixture never hides the
        others; all failures are collected and raised together after the last attempt.
        """
        failures = []
        for directory in list(self.fixtures):
            try:
                with open(os.path.join(directory, "stop"), "w", encoding="utf-8") as handle:
                    handle.write("stop")
            except OSError as error:
                failures.append(f"{directory}: cannot write the stop file: {error}")
        for directory in list(self.fixtures):
            try:
                started = {name.split("-", 1)[1] for name in os.listdir(directory)
                           if name.startswith("started-")}
            except OSError as error:
                failures.append(f"{directory}: cannot list the fixture directory: {error}")
                continue
            deadline = time.time() + self.FIXTURE_STOP_WAIT
            while time.time() < deadline:
                exited = {name.split("-", 1)[1] for name in os.listdir(directory)
                          if name.startswith("exited-")}
                if started <= exited:
                    break
                time.sleep(0.05)
            else:
                exited = {name.split("-", 1)[1] for name in os.listdir(directory)
                          if name.startswith("exited-")}
                missing = sorted(started - exited)
                if missing:
                    failures.append(f"{directory}: fixture daemon(s) {missing} did not exit within "
                                    f"{self.FIXTURE_STOP_WAIT:g} s of the stop file")
        if failures:
            raise AssertionError("fixture daemons did not stop cooperatively: " + "; ".join(failures))

    def stop_and_wait(self, directory):
        """Stop one owned fixture daemon now (a subtest that needs it gone before its next step)."""
        with open(os.path.join(directory, "stop"), "w", encoding="utf-8") as handle:
            handle.write("stop")
        deadline = time.time() + self.FIXTURE_STOP_WAIT
        while time.time() < deadline:
            names = os.listdir(directory)
            started = {name.split("-", 1)[1] for name in names if name.startswith("started-")}
            exited = {name.split("-", 1)[1] for name in names if name.startswith("exited-")}
            if started <= exited:
                return
            time.sleep(0.05)
        self.fail(f"fixture daemon in {directory} did not exit within {self.FIXTURE_STOP_WAIT:g} s")

    def fixture_markers(self, directory):
        """`(started, exited)` pid sets recorded in one owned fixture directory."""
        try:
            names = os.listdir(directory)
        except OSError:
            return set(), set()
        return ({name.split("-", 1)[1] for name in names if name.startswith("started-")},
                {name.split("-", 1)[1] for name in names if name.startswith("exited-")})


    def spawn(self, argv, **kwargs):
        kwargs.setdefault("stdin", subprocess.DEVNULL)
        return self.track(subprocess.Popen(argv, start_new_session=True, **kwargs))

    def wait_text(self, path, needle="ready", timeout=10):
        deadline = time.time() + timeout
        while time.time() < deadline:
            if os.path.exists(path):
                with open(path, encoding="utf-8", errors="replace") as handle:
                    if needle in handle.read():
                        return
            time.sleep(0.02)
        self.fail(f"fixture never wrote {needle!r} to {path}")

    @staticmethod
    def tail(path, limit=2000):
        """The last `limit` characters of a fixture log, for a named failure instead of a bare timeout."""
        try:
            with open(path, encoding="utf-8", errors="replace") as handle:
                return handle.read()[-limit:]
        except OSError as error:
            return f"<{path} unreadable: {error}>"

    def child_script(self):
        path = os.path.join(self.root, "child.py")
        if not os.path.exists(path):
            with open(path, "w", encoding="utf-8") as handle:
                handle.write(CHILD_SIGNALS)
        return path

    def _reap(self):
        """Stop the `Popen` handles this test holds, through the handles themselves (never a bare pid)."""
        for proc in self.procs:
            if proc.poll() is None:
                self._kill_group(proc.pid)
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self._kill_group(proc.pid)
                proc.wait(timeout=5)
        alive = [proc.pid for proc in self.procs if proc.poll() is None]
        assert not alive, f"fixture processes still alive: {alive}"

    @staticmethod
    def _kill_group(pid):
        try:
            os.killpg(os.getpgid(pid), signal.SIGKILL)
        except OSError:
            try:
                os.kill(pid, signal.SIGKILL)
            except OSError:
                pass

    def server(self, handler, endpoint=None):
        """A real serve() on its own owned endpoint (never the production endpoint, never a shared path)."""
        return FixtureServer(self, handler, endpoint)

    def client_factory(self, endpoint=None):
        """Patch the recorder's private client factory at a fixture endpoint (never the production one)."""
        return mock.patch.object(seat_recorder, "_runner_client",
                                 lambda: seat_runner.connect_runner(endpoint or self.endpoint))

    def recv_or_fail(self, sock, message):
        """Read one frame; a silent peer becomes a named assertion, never an unnamed socket timeout."""
        try:
            reply, fds = seat_runner.recv_frame(sock, descriptors=0)
        except (socket.timeout, TimeoutError, EOFError) as error:
            self.fail(f"{message} (got {error!r})")
        seat_runner.close_fds(fds)
        return reply

    def call_request(self, payload, *, stdin=None, stdout=None, stderr=None, endpoint=None):
        """Call the recorder client with owned default streams (closed here, so no descriptor leaks)."""
        owned = []
        if stdin is None:
            stdin = owned[owned.append(open(os.devnull, "rb")) or -1]
        if stdout is None:
            stdout = owned[owned.append(open(os.devnull, "wb")) or -1]
        if stderr is None:
            stderr = owned[owned.append(open(os.devnull, "wb")) or -1]
        try:
            with self.client_factory(endpoint):
                return seat_recorder.request_run(payload, stdin, stdout, stderr)
        finally:
            for handle in owned:
                handle.close()


class FixtureServer:
    """A real `serve()` on an owned endpoint: start, wait for readiness, stop and join."""

    def __init__(self, case, handler, endpoint=None):
        self.case = case
        self.handler = handler
        self.endpoint = endpoint or case.endpoint
        self.stop = threading.Event()
        self.error = None
        self.thread = threading.Thread(target=self._run, daemon=True)

    def _run(self):
        try:
            seat_runner.serve(self.endpoint, self.handler, self.stop)
        except BaseException as error:  # noqa: BLE001 -- surfaced by __exit__
            self.error = error

    def __enter__(self):
        self.thread.start()
        deadline = time.time() + 5
        while time.time() < deadline:
            if os.path.exists(seat_runner.runner_record_path(self.endpoint)):
                return self
            if not self.thread.is_alive():
                break
            time.sleep(0.02)
        self.stop.set()
        self.thread.join(5)
        raise AssertionError(f"fixture server never became ready: {self.error!r}")

    def __exit__(self, *exc):
        self.stop.set()
        self.thread.join(30)
        if self.thread.is_alive():
            raise AssertionError(f"the fixture server at {self.endpoint} did not stop within 30 seconds")
        if self.error is not None and exc[0] is None:
            raise self.error
        return False


class ProtocolFramesTest(RunnerTest):
    def test_protocol_frames(self):
        """Spec §3 framing: budgets, fragmentation, limits, duplicate keys, NUL, non-objects, descriptors."""
        with self.subTest(aspect="production endpoint is exactly §3 and inside the byte budget"):
            self.assertEqual(seat_runner.default_endpoint(uid=501, platform="darwin"),
                             "/private/tmp/anjir-runner-501/sock")
            self.assertEqual(seat_runner.default_endpoint(uid=501, platform="linux"),
                             "/tmp/anjir-runner-501/sock")
            self.assertEqual(seat_runner.endpoint_dir(uid=501, platform="darwin"), "/private/tmp/anjir-runner-501")
            for endpoint in ("/private/tmp/anjir-runner-501/sock", "/tmp/anjir-runner-501/sock"):
                self.assertLessEqual(len(os.fsencode(endpoint)), seat_runner.SUN_PATH_MAX)
                self.assertEqual(seat_runner.check_endpoint(endpoint), endpoint)
        with self.subTest(aspect="fixture endpoint fits the 43+9+51 budget before any bind"):
            self.assertLessEqual(len(os.fsencode(os.path.realpath(os.environ["TMPDIR"])) + b"/"), 43)
            self.assertLessEqual(len(os.fsencode(self.endpoint)), 103)
            self.assertNotEqual(seat_runner.default_endpoint(), self.endpoint)
        with self.subTest(aspect="over-budget fixture rejected before bind"):
            over = os.path.join(self.root, "y" * 90, "sock")
            self.assertGreater(len(os.fsencode(over)), seat_runner.SUN_PATH_MAX)
            called = []
            try:
                seat_runner.serve(over, lambda conn: called.append(conn), threading.Event())
            except BaseException as error:  # noqa: BLE001 -- the carrier asserts the exact type next
                self.assertIsInstance(error, seat_runner.AnjirError,
                                      f"an over-budget endpoint must refuse before bind, got {error!r}")
                self.assertIn("AF_UNIX", str(error))
            else:
                self.fail("serve accepted an over-budget AF_UNIX endpoint")
            self.assertFalse(os.path.exists(os.path.dirname(over)),
                             "serve created a directory for an over-budget endpoint before refusing")
            self.assertEqual(called, [])
        with self.subTest(aspect="roundtrip and length prefix"):
            left, right = self.sockpair()
            frame = run_frame(seat_payload())
            seat_runner.send_frame(left, frame)
            (length,) = struct.unpack(">I", right.recv(4))
            body = b""
            while len(body) < length:
                body += right.recv(length - len(body))
            self.assertEqual(json.loads(body.decode("utf-8")), frame)
            self.assertEqual(length, len(body))
            seat_runner.send_frame(left, frame)  # the second frame is read by the parser itself
            self.assertEqual(seat_runner.recv_frame(right, descriptors=0)[0], frame)
        with self.subTest(aspect="fragmented header and body"):
            left, right = self.sockpair()
            frame = run_frame(seat_payload(argv=["claude", "x" * 400]))
            blob = json.dumps(frame).encode("utf-8")
            wire = struct.pack(">I", len(blob)) + blob

            def drip():
                for index in range(len(wire)):
                    left.send(wire[index:index + 1])
                    if index % 97 == 0:
                        time.sleep(0.001)

            writer, _writer_stop = self.start_thread(lambda stop: drip(), name="drip")
            got, fds = seat_runner.recv_frame(right, descriptors=0)
            writer.join(10)
            self.assertEqual(fds, ())
            self.assertEqual(got, frame)
        with self.subTest(aspect="zero length rejected"):
            left, right = self.sockpair()
            left.send(b"\x00\x00\x00\x00")
            self.recv_refuses(right, "length", "a zero length must be refused")
        with self.subTest(aspect="oversize body rejected from the header alone"):
            left, right = self.sockpair()
            left.send(struct.pack(">I", seat_runner.MAX_FRAME + 1))
            self.recv_refuses(right, "8 MiB", "an over-8-MiB body must be refused from the header alone")
            left2, _ = self.sockpair()
            left2.settimeout(5.0)  # bounded: a missing size check must fail an assertion, not block the send
            try:
                seat_runner.send_frame(left2, run_frame(seat_payload(
                    mode="execute", env={"A": "b" * (seat_runner.MAX_FRAME + 1)})))
            except seat_runner.AnjirError as error:
                self.assertIn("8 MiB", str(error))
            except (socket.timeout, TimeoutError):
                self.fail("an over-budget frame must be refused before any byte is written")
            else:
                self.fail("send_frame accepted an over-budget frame")
        with self.subTest(aspect="duplicate JSON keys rejected"):
            left, right = self.sockpair()
            blob = b'{"v":1,"v":1,"request_id":"' + b"0" * 32 + b'","verb":"run","payload":{}}'
            left.send(struct.pack(">I", len(blob)) + blob)
            self.recv_refuses(right, "duplicate", "duplicate JSON keys must be refused")
        with self.subTest(aspect="unknown field, version and envelope shape rejected"):
            left, _ = self.sockpair()
            base = run_frame(seat_payload())
            for bad, needle in (
                    ({**base, "extra": 1}, "fields"),
                    ({**base, "v": 2}, "version"),
                    ({k: v for k, v in base.items() if k != "payload"}, "fields"),
                    ({**base, "verb": "spawn"}, "verb"),
                    ({**base, "request_id": "not-a-uuid"}, "request_id"),
                    ({**base, "response": "accepted"}, "fields")):
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.send_frame(left, bad)
                self.assertIn(needle, str(caught.exception), bad)
        with self.subTest(aspect="NUL in path, argv and env rejected"):
            for payload, needle in (
                    (seat_payload(cwd="/x\x00y"), "NUL"),
                    (seat_payload(argv=["claude", "a\x00b"]), "NUL"),
                    (seat_payload(env={"A": "b\x00c"}), "NUL"),
                    (seat_payload(log="/x\x00log"), "NUL")):
                left, right = self.sockpair()
                blob = json.dumps(run_frame(payload)).encode("utf-8")
                left.send(struct.pack(">I", len(blob)) + blob)
                self.recv_refuses(right, needle, f"NUL in {needle} must be refused")
            left, _ = self.sockpair()
            with self.assertRaises(seat_runner.AnjirError) as caught:
                seat_runner.send_frame(left, run_frame(seat_payload(argv=["claude\x00"])))
            self.assertIn("NUL", str(caught.exception))
        with self.subTest(aspect="non-object and non-JSON frames rejected"):
            for blob in (b"[]", b'"x"', b"1", b"{", b"\xff\xfe"):
                left, right = self.sockpair()
                left.send(struct.pack(">I", len(blob)) + blob)
                self.recv_refuses(right, "", f"a non-object frame must be refused: {blob!r}")
        with self.subTest(aspect="descriptors are attached to the first header byte"):
            left, right = self.sockpair()
            read_fd, write_fd = os.pipe()
            self.addCleanup(os.close, read_fd)
            self.addCleanup(os.close, write_fd)
            frame = run_frame(seat_payload(mode="execute"))
            seat_runner.send_frame(left, frame, (read_fd,))
            data, ancdata, flags, _ = right.recvmsg(4, socket.CMSG_SPACE(struct.calcsize("i")))
            self.assertEqual(len(data), 4, "the ancillary data must ride the first header byte")
            (length,) = struct.unpack(">I", data)
            body = b""
            while len(body) < length:
                body += right.recv(length - len(body))
            self.assertEqual(json.loads(body.decode("utf-8")), frame)
            received = [struct.unpack("i", value)[0] for level, kind, value in ancdata
                        if (level, kind) == (socket.SOL_SOCKET, socket.SCM_RIGHTS)]
            self.assertEqual(len(received), 1)
            os.close(received[0])
            left3, right3 = self.sockpair()
            frame3 = run_frame(seat_payload(mode="execute"))
            seat_runner.send_frame(left3, frame3, (read_fd,))
            got_frame, got = seat_runner.recv_frame(right3, descriptors=1)
            self.assertEqual(len(got), 1)
            self.assertFalse(os.get_inheritable(got[0]), "a received descriptor must be close-on-exec")
            self.assertEqual(got_frame, frame3)
            os.close(got[0])
        with self.subTest(aspect="the serve handler is mandatory, never a permissive default"):
            import inspect
            signature = inspect.signature(seat_runner.serve)
            self.assertIs(signature.parameters["handler"].default, inspect.Parameter.empty)
            with self.assertRaises(TypeError):
                seat_runner.serve(self.fixture_endpoint("nohandler"))
            self.assertFalse(os.path.exists(os.path.dirname(self.fixture_endpoint("nohandler"))),
                             "a handler-less serve created an endpoint directory")
            self.assertEqual(seat_runner.main([]), 2)
            self.assertEqual(seat_runner.main(["--serve"]), 2)
        with self.subTest(aspect="the backend module imports no CLI code"):
            with open(seat_runner.__file__, encoding="utf-8") as handle:
                source = handle.read()
            self.assertNotIn("anjirlib.cli", source)
            self.assertNotIn("\nimport anjir\n", source)
        with self.subTest(aspect="env values are never persisted or printed"):
            secret = "s3cr3t-" + uuid.uuid4().hex
            seen = {}

            def handler(conn):
                seen["env"] = dict(conn.request["payload"]["env"])
                conn.accept("r-000000000000")
                conn.diagnostic("env names only")
                conn.finish({"run_id": "r-000000000000", "exit_code": 0, "status": 0, "verdict": "ok"})

            out, err = os.path.join(self.root, "out.txt"), os.path.join(self.root, "err.txt")
            logged = []
            with mock.patch.object(seat_runner, "_log", logged.append):
                with self.server(handler):
                    with open(out, "wb") as stdout, open(err, "wb") as stderr:
                        status = self.call_request(seat_payload(env={"ANTHROPIC_API_KEY": secret}),
                                                   stdout=stdout, stderr=stderr)
            self.assertEqual(status, 0)
            self.assertFalse([text for text in logged if secret in text],
                             "the runner diagnostic log must never carry an env value")
            self.assertEqual(seen["env"], {"ANTHROPIC_API_KEY": secret})
            for name in os.listdir(self.root):
                path = os.path.join(self.root, name)
                if os.path.isfile(path):
                    with open(path, "rb") as handle:
                        self.assertNotIn(secret.encode(), handle.read(), f"{name} persisted an env value")


class DescriptorLifetimeTest(RunnerTest):
    def test_descriptor_lifetime(self):
        """Spec §3: exactly three SCM_RIGHTS descriptors, their identity, CLOEXEC and every error path."""
        log = os.path.join(self.root, "child.log")
        brief = b"writable-root: /x\n"
        seen = {}
        child_code = ("import os, sys\n"
                      "print('fds=' + ','.join(sorted(os.listdir('/dev/fd'))), flush=True)\n"
                      "sys.stdout.write('out\\n'); sys.stdout.flush()\n"
                      "sys.stderr.write('err\\n'); sys.stderr.flush()\n")

        def handler(conn):
            seen["fds"] = tuple(conn.fds)
            seen["stdin"] = conn.stdin.read()
            with open(log, "wb") as target:
                # close_fds=False on purpose: the child must see no runner descriptor *because the runner
                # marked them close-on-exec*, not because the spawner closed them for us.
                child = subprocess.Popen([PY, "-c", child_code], stdin=subprocess.DEVNULL, stdout=target,
                                         stderr=subprocess.STDOUT, close_fds=False)
                self.track(child)
                seen["child"] = child.pid
                child.wait(30)
            conn.accept("r-000000000000")
            conn.say("seat-run r-000000000000 start")
            conn.diagnostic("one diagnostic")
            conn.say("seat-run r-000000000000 end exit=0 verdict=ok minutes=0.0")
            conn.finish({"run_id": "r-000000000000", "exit_code": 0, "status": 0, "verdict": "ok"})

        stdout_path, stderr_path = os.path.join(self.root, "stdout"), os.path.join(self.root, "stderr")
        read_fd, write_fd = os.pipe()
        self.addCleanup(os.close, read_fd)
        os.write(write_fd, brief)
        os.close(write_fd)
        before = open_fds()
        with self.server(handler):
            with open(stdout_path, "wb") as stdout, open(stderr_path, "wb") as stderr:
                status = self.call_request(seat_payload(mode="execute"),
                                           stdin=os.fdopen(read_fd, "rb", closefd=False),
                                           stdout=stdout, stderr=stderr)
        self.assertEqual(status, 0)
        self.assertEqual(wait_fds(before), before, "the runner leaked or lost a descriptor")
        with open(log, encoding="utf-8") as handle:
            lines = handle.read().splitlines()
        child_fds = [int(value) for value in lines[0][len("fds="):].split(",")]
        with self.subTest(aspect="exactly three descriptors, stdin/stdout/stderr order"):
            self.assertEqual(len(seen["fds"]), 3)
            self.assertEqual(len(set(seen["fds"])), 3)
        with self.subTest(aspect="stdin byte identity"):
            self.assertEqual(seen["stdin"], brief)
        with self.subTest(aspect="the child sees none of the received descriptors"):
            self.assertFalse(set(seen["fds"]) & set(child_fds),
                             f"child inherited runner descriptors: {seen['fds']} vs {child_fds}")
        with self.subTest(aspect="the child log merges stdout and stderr"):
            self.assertEqual(lines[1:], ["out", "err"])
        with self.subTest(aspect="the runner writes start/end lines to caller stdout"):
            with open(stdout_path, encoding="utf-8") as handle:
                self.assertEqual(handle.read(), "seat-run r-000000000000 start\n"
                                                "seat-run r-000000000000 end exit=0 verdict=ok minutes=0.0\n")
        with self.subTest(aspect="diagnostics reach caller stderr"):
            with open(stderr_path, encoding="utf-8") as handle:
                self.assertIn("one diagnostic", handle.read())
        with self.subTest(aspect="wrong descriptor counts are refused and closed"):
            for payload, make, needle in (
                    (seat_payload(mode="execute"), lambda: (), "3 descriptors"),
                    (seat_payload(mode="execute"), lambda: tuple(os.open(os.devnull, os.O_RDONLY) for _ in range(4)),
                     "3 descriptors"),
                    (seat_payload(mode="refuse"), lambda: tuple(os.open(os.devnull, os.O_RDONLY) for _ in range(3)),
                     "0 descriptors")):
                # Descriptors are process-wide and the fixture server runs in this process, so the count is
                # taken before the server exists and after it has fully joined: only the client path is measured.
                before = open_fds()
                fds = make()
                calls = []
                with self.server(lambda conn: calls.append(conn)):
                    client = seat_runner.connect_runner(self.endpoint)
                    try:
                        seat_runner.send_frame(client, run_frame(payload), fds)
                        reply = self.recv_or_fail(client, f"a request with {len(fds)} descriptors got no "
                                                          "refusal reply")
                    finally:
                        client.close()
                    self.assertEqual(calls, [], "a handler ran for a rejected descriptor count")
                    self.assertEqual(reply["response"], "refused", reply)
                    self.assertIn(needle, reply["payload"]["reason"])
                    self.assertTrue(all(fd_open(fd) for fd in fds),
                                    "the caller's own descriptors must stay open")
                seat_runner.close_fds(fds)
                self.assertEqual(wait_fds(before), before,
                                 "a rejected descriptor count leaked a received descriptor")
        with self.subTest(aspect="truncated ancillary is rejected and closed"):
            left, right = self.sockpair()
            before = open_fds()
            fds = tuple(os.open(os.devnull, os.O_RDONLY) for _ in range(3))
            try:
                seat_runner.send_frame(left, run_frame(seat_payload(mode="execute")), fds)
                right.settimeout(5.0)
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.recv_frame(right, descriptors=2)
                self.assertIn("descriptor", str(caught.exception))
            finally:
                seat_runner.close_fds(fds)
            self.assertEqual(wait_fds(before), before,
                             "a rejected ancillary path leaked the received descriptors")


class PeerBoundaryTest(RunnerTest):
    def test_peer_boundary(self):
        """Spec §3: kernel peer credentials, uid/group/profile/namespace refusal and PM acceptance."""
        pid, uid = os.getpid(), os.getuid()
        start = seat_runner._start_epoch(pid)
        with self.subTest(aspect="kernel peer identity of a connected socket"):
            left, _ = self.sockpair()
            self.assertEqual(seat_runner.peer_identity(left), (pid, uid, start))
            self.assertEqual(seat_runner.peer_identity(left), seat_runner.peer_identity(left))
        with self.subTest(aspect="same effective uid accepted"):
            self.assertIsNone(seat_runner.validate_peer((pid, uid, start), []))
        with self.subTest(aspect="a different uid is refused"):
            with self.assertRaises(seat_runner.AnjirError) as caught:
                seat_runner.validate_peer((pid, uid + 1, start), [])
            self.assertIn("uid", str(caught.exception))
        with self.subTest(aspect="an active seat leader is refused, pid reuse is not"):
            active = [{"leader_pid": pid, "leader_started_at": start}]
            with self.assertRaises(seat_runner.AnjirError) as caught:
                seat_runner.validate_peer((pid, uid, start), active)
            self.assertIn("leader", str(caught.exception))
            self.assertIsNone(seat_runner.validate_peer((pid, uid, start + 30.0), active))
        with self.subTest(aspect="an active seat process group is refused"):
            active = [{"process_group": os.getpgid(0), "leader_pid": 1, "leader_started_at": 0.0}]
            with self.assertRaises(seat_runner.AnjirError) as caught:
                seat_runner.validate_peer((pid, uid, start), active)
            self.assertIn("group", str(caught.exception))
        with self.subTest(aspect="a discovered seat member or namespace pid is refused"):
            for key in ("members", "namespace"):
                active = [{key: [pid], "leader_pid": 1, "leader_started_at": 0.0}]
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.validate_peer((pid, uid, start), active)
                self.assertIn("seat", str(caught.exception))
        with self.subTest(aspect="a PM peer is accepted even on its own row"):
            active = [{"kind": "pm-session", "seat": "pm", "leader_pid": pid, "leader_started_at": start,
                       "process_group": os.getpgid(0)}]
            self.assertIsNone(seat_runner.validate_peer((pid, uid, start), active))
        with self.subTest(aspect="ROSTER: a PM row is recognized under either stored seat spelling"):
            for seat in ("pm", "project-manager"):
                active = [{"seat": seat, "leader_pid": pid, "leader_started_at": start,
                           "process_group": os.getpgid(0)}]
                self.assertIsNone(seat_runner.validate_peer((pid, uid, start), active), seat)
                self.assertTrue(seat_runner._is_pm({"seat": seat}))
            for seat in ("qa", "co-pm", "senior-advisor", "behavior-verifier", None):
                self.assertFalse(seat_runner._is_pm({"seat": seat}), seat)
            active = [{"seat": "co-pm", "leader_pid": 1, "leader_started_at": 0.0,
                       "process_group": os.getpgid(0)}]
            with self.assertRaises(seat_runner.AnjirError):
                seat_runner.validate_peer((pid, uid, start), active)
        with self.subTest(aspect="a caller-supplied pid is never trusted"):
            seen = {}

            def handler(conn):
                seen["peer"] = conn.peer
                seen["payload"] = dict(conn.request["payload"])
                conn.accept("r-000000000000")
                conn.finish({"run_id": "r-000000000000", "exit_code": 0, "status": 0, "verdict": "ok"})

            with self.server(handler):
                self.assertEqual(self.call_request(seat_payload()), 0)
            self.assertEqual(seen["peer"], (pid, uid, start))
            left, _ = self.sockpair()
            for field in ("pid", "peer_pid", "uid"):
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.send_frame(left, run_frame(seat_payload(**{field: 999999})))
                self.assertIn(field, str(caught.exception))
        with self.subTest(aspect="native credential getters fail closed"):
            with mock.patch.object(seat_runner, "_peer_pid_uid", side_effect=OSError("no peer")):
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.peer_identity(self.sockpair()[0])
                self.assertIn("unavailable", str(caught.exception))
            with mock.patch.object(seat_runner, "_start_epoch", side_effect=OSError("no start")):
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.peer_identity(self.sockpair()[0])
                self.assertIn("unavailable", str(caught.exception))
            calls = []
            with mock.patch.object(seat_runner, "_peer_pid_uid", side_effect=OSError("no peer")):
                with self.server(lambda conn: calls.append(conn)):
                    client = seat_runner.connect_runner(self.endpoint)
                    try:
                        # the refused peer's socket is closed immediately, so either write may see EPIPE:
                        # the assertion is that no handler ran, never that a write succeeded
                        try:
                            client.sendall(b"\x00\x00\x00\x02{}")
                        except OSError:
                            pass
                        try:
                            self.assertEqual(client.recv(16), b"")
                        except OSError:
                            pass
                    finally:
                        client.close()
            self.assertEqual(calls, [], "a handler ran for an unidentifiable peer")
        with self.subTest(aspect="a nested seat peer is rejected before its payload storage"):
            target = os.path.join(self.root, "payload-selected.db")
            calls, logged = [], []
            with mock.patch.object(seat_runner, "_active_rows",
                                   lambda: [{"leader_pid": pid, "leader_started_at": start}]):
                with mock.patch.object(seat_runner, "_log", logged.append):
                    with self.server(lambda conn: calls.append(conn)):
                        client = seat_runner.connect_runner(self.endpoint)
                        try:
                            seat_runner.send_frame(client, run_frame(seat_payload(db_path=target)))
                            # Linux closes a socket with unread request bytes using ECONNRESET;
                            # Darwin commonly reports the same refusal as EOF.  Both are an
                            # observable refusal, while the assertions below still prove it was
                            # before handler/storage selection.
                            with self.assertRaises((seat_runner.AnjirError, EOFError,
                                                   ConnectionResetError)):
                                seat_runner.recv_frame(client)
                        finally:
                            client.close()
            self.assertEqual(calls, [])
            self.assertFalse(os.path.exists(target), "a rejected peer selected storage")
            self.assertTrue(any("seat" in text for text in logged), logged)
        with self.subTest(aspect="concurrent connections are not globally serialized"):
            barrier = threading.Barrier(2, timeout=10)
            order = []

            def handler(conn):
                conn.accept("r-000000000000")
                order.append(("enter", conn.peer[0]))
                barrier.wait()
                order.append(("leave", conn.peer[0]))
                conn.finish({"run_id": "r-000000000000", "exit_code": 0, "status": 0, "verdict": "ok"})

            with self.server(handler):
                concurrent = []
                threads = [self.start_thread(lambda stop: self.call_request(seat_payload(mode="refuse")),
                                             name=f"call-{i}", errors=concurrent)[0] for i in range(2)]
                started = time.time()
                for thread in threads:
                    thread.join(20)
                elapsed = time.time() - started
            self.assertEqual(concurrent, [], "a concurrent client call raised")
            self.assertEqual([kind for kind, _ in order], ["enter", "enter", "leave", "leave"], order)
            self.assertLess(elapsed, 10)


class DarwinProcessIdentityTest(Base):
    """F16s-1: KERN_PROC identities work when the seatbelt refuses /bin/ps."""
    def test_kern_proc_identity_survives_ps_refusal(self):
        if sys.platform != "darwin":
            self.skipTest("KERN_PROC identity backend is Darwin-only")
        before_spawn = time.time()
        live = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(5)"])
        after_spawn = time.time()
        zombie = os.fork()
        if zombie == 0:
            os._exit(0)
        try:
            deadline = time.time() + 3
            while seat_reports._process_alive(zombie) and time.time() < deadline:
                time.sleep(0.01)
            self.assertFalse(seat_reports._process_alive(zombie), "fixture child did not become a zombie")
            pids = (os.getpid(), live.pid, zombie)
            expected = {}
            try:
                for pid in pids:
                    proc = subprocess.run(["/bin/ps", "-o", "lstart=", "-p", str(pid)], capture_output=True,
                                          text=True, env={**os.environ, "LC_ALL": "C"})
                    expected[pid] = " ".join(proc.stdout.split())
                    fields = subprocess.run(["/bin/ps", "-o", "uid=", "-o", "pgid=", "-p", str(pid)],
                                            capture_output=True, text=True)
                    expected[pid + 0.1] = tuple(map(int, fields.stdout.split()))
                    self.assertTrue(expected[pid], f"ps did not report fixture pid {pid}")
            except PermissionError:
                print("/bin/ps cross-check skipped: seatbelt refuses setuid ps", flush=True)
                expected = None
            with mock.patch("subprocess.run", side_effect=PermissionError(1, "Operation not permitted", "/bin/ps")):
                start = seat_runner._start_epoch(os.getpid())
                report_start = seat_reports._process_start(live.pid)
                self.assertTrue(seat_reports._process_alive(live.pid))
                self.assertFalse(seat_reports._process_alive(zombie))
                rows = {row["pid"]: row for row in seat_sandbox._process_table()}
            self.assertIsInstance(start, float)
            self.assertIsInstance(report_start, str)
            self.assertGreaterEqual(rows[live.pid]["start"], before_spawn - 1)
            self.assertLessEqual(rows[live.pid]["start"], after_spawn + 1)
            self.assertEqual(rows[live.pid]["pgid"], os.getpgid(live.pid))
            for pid in pids:
                self.assertIn(pid, rows)
                self.assertEqual(rows[pid]["uid"], os.getuid())
                if expected is not None:
                    self.assertEqual((rows[pid]["uid"], rows[pid]["pgid"]), expected[pid + 0.1])
                    self.assertEqual(rows[pid]["start"],
                                     time.mktime(time.strptime(expected[pid], "%a %b %d %H:%M:%S %Y")))
            if expected is not None:
                self.assertEqual(start, time.mktime(time.strptime(expected[os.getpid()], "%a %b %d %H:%M:%S %Y")))
                self.assertEqual(report_start, expected[live.pid])
        finally:
            if live.poll() is None:
                live.terminate()
            live.wait()
            os.waitpid(zombie, 0)

    def test_kern_proc_synthetic_values_and_failures(self):
        """F16s-4: decoding and missing/size errors are pinned without executable ps."""
        if sys.platform != "darwin":
            self.skipTest("KERN_PROC identity backend is Darwin-only")
        identity = seat_runner.process_identity
        raw = bytearray(identity.KINFO_PROC_SIZE)
        struct.pack_into("<q", raw, identity.START_OFFSET, 1700000001)
        raw[identity.STATUS_OFFSET] = identity.SZOMB
        struct.pack_into("<i", raw, identity.PID_OFFSET, 12345)
        struct.pack_into("<I", raw, identity.UID_OFFSET, 4321)
        struct.pack_into("<i", raw, identity.PGID_OFFSET, 6789)
        decoded = identity._record(bytes(raw))
        self.assertEqual({key: decoded[key] for key in ("start", "zombie", "pid", "uid", "pgid")},
                         {"start": 1700000001.0, "zombie": True, "pid": 12345, "uid": 4321, "pgid": 6789})
        self.assertEqual(decoded["lstart"], time.strftime("%a %b %e %H:%M:%S %Y", time.localtime(1700000001)))
        with mock.patch.object(identity, "_sysctl", return_value=(0, 0, 0)):
            self.assertIsNone(identity.process_info(12345))
        with mock.patch.object(identity, "_sysctl", return_value=(0, identity.KINFO_PROC_SIZE - 1, 0)):
            with self.assertRaises(OSError):
                identity.process_info(12345)
        with mock.patch.object(identity, "_sysctl", return_value=(-1, 0, 1)):
            with self.assertRaises(OSError):
                identity.process_info(12345)


class RunnerReuseTest(RunnerTest):
    def test_locked_identity_operations_are_bounded(self):
        """F16p/q: FIFO and a stalled ps refuse promptly and release the startup flock."""
        endpoint = self.fixture_endpoint("record")
        os.makedirs(os.path.dirname(endpoint), mode=0o700)
        os.mkfifo(seat_runner.runner_record_path(endpoint))
        child_code = """\
import sys
sys.path.insert(0, sys.argv[1])
from anjirlib.core import seat_runner
endpoint, home = sys.argv[2:]
seat_runner._ensure_recorder = lambda ignored: None
try:
    seat_runner.ensure_runner(python=sys.executable, anjir_home=home, endpoint=endpoint)
except seat_runner.AnjirError as error:
    print(error, flush=True)
else:
    raise SystemExit("FIFO identity unexpectedly started a runner")
"""
        child = self.spawn([PY, "-B", "-c", child_code, REPO, endpoint, self.home], stdout=subprocess.PIPE,
                           stderr=subprocess.STDOUT, text=True)
        try:
            try:
                child.wait(timeout=1.0)
            except subprocess.TimeoutExpired:
                self.fail("FIFO record read did not fail within one second")
            output = child.stdout.read() if child.stdout else ""
            self.assertEqual(child.returncode, 0, output)
            self.assertIn("regular file", output)
        finally:
            if child.poll() is None:
                child.terminate()  # retained Popen ownership handle; old blocking open must not leak
                child.wait(timeout=5)
        with open(seat_runner.lock_path(endpoint), "ab") as lock:
            seat_runner._acquire(lock, timeout=0.2)
            fcntl.flock(lock, fcntl.LOCK_UN)

        ps_endpoint = self.fixture_endpoint("pswait")
        os.makedirs(os.path.dirname(ps_endpoint), mode=0o700)
        with open(seat_runner.runner_record_path(ps_endpoint), "w", encoding="utf-8") as handle:
            json.dump({"pid": os.getpid(), "start": 0, "protocol": seat_runner.PROTOCOL_VERSION,
                       "endpoint": ps_endpoint}, handle)

        def stalled_ps(*args, **kwargs):
            self.assertEqual(kwargs.get("timeout"), seat_runner.READY_TIMEOUT,
                             "start-identity ps must receive the bounded timeout")
            raise subprocess.TimeoutExpired(args[0], kwargs["timeout"])

        if sys.platform == "darwin":
            # KERN_PROC is a fixed-size syscall; no subprocess timeout exists to exercise on Darwin.
            with mock.patch.object(seat_runner.subprocess, "run", side_effect=AssertionError("must not exec ps")):
                self.assertIsInstance(seat_runner._start_epoch(os.getpid()), float)
        else:
            with mock.patch.object(seat_runner, "_ensure_recorder", lambda home: None), \
                 mock.patch.object(seat_runner.subprocess, "run", side_effect=stalled_ps):
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.ensure_runner(python=PY, anjir_home=self.home, endpoint=ps_endpoint)
            self.assertIn("timed out", str(caught.exception))
        with open(seat_runner.lock_path(ps_endpoint), "ab") as lock:
            seat_runner._acquire(lock, timeout=0.2)
            fcntl.flock(lock, fcntl.LOCK_UN)

    def test_fixture_deadline_forces_blocked_main_to_exit(self):
        """F16o-2: the watchdog writes exited and hard-exits after grace when recovery is sleeping."""
        directory = self.fixture_dir("deadline")
        old_deadline = self.FIXTURE_DEADLINE
        self.FIXTURE_DEADLINE = 0.2
        try:
            script = self.fixture_daemon(directory, PING_HANDLER)
        finally:
            self.FIXTURE_DEADLINE = old_deadline
        env = {**os.environ, "PX8_FIXTURE_HOME": self.home, "PX8_FIXTURE_SLOW": "2.0"}
        proc = self.spawn([PY, "-B", script, "--serve", self.fixture_endpoint("deadline")], env=env,
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        started = time.time()
        marker = os.path.join(directory, f"exited-{proc.pid}")
        deadline = started + 1.5
        while time.time() < deadline and not os.path.exists(marker):
            time.sleep(0.02)
        self.assertTrue(os.path.exists(marker), "watchdog wrote no exited marker after its deadline")
        remaining = max(0.0, deadline - time.time())
        try:
            proc.wait(timeout=remaining)
        except subprocess.TimeoutExpired:
            self.fail("blocked fixture main survived past the enforced deadline")
        self.assertLessEqual(time.time(), deadline)

    def setUp(self):
        super().setUp()
        self.daemon_dir = self.fixture_dir("daemon")
        # `self.shim` is the interpreter `ensure_runner` spawns: the product builds the real argv and this shim
        # keeps the daemon's pid and writes the fixture markers, then runs the real `main()` entrypoint.
        self.shim = self.daemon_python(self.daemon_dir, PING_HANDLER)
        env = mock.patch.dict(os.environ, {"PX8_ENDPOINT": self.endpoint, "PX8_FIXTURE_HOME": self.home})
        env.start()
        self.addCleanup(env.stop)
        # The production spawn argv is preserved (captured before the fixture substitution) for the subtests that
        # run the *real* spawn and the real entrypoint: the QA16-F defect lives exactly in that entrypoint's
        # `serve(...)` call, so a fixture that passed `lock=False` itself could never show it.
        # The product's real spawn argv and the real `main()` entrypoint are used as they are: no `_daemon_argv`
        # substitution is needed, because `self.shim` *is* the interpreter the product is handed, and it strips
        # the `-B -m anjirlib.core.seat_runner` prefix to run the fixture wrapper in this daemon's place.
        self.real_daemon_argv = seat_runner._daemon_argv
        # The Mac recorder is a separate detached `log stream` process: every test patches it, so no unit test
        # starts it. The call is recorded so the "before start and before reuse" order is asserted, not assumed.
        self.recorder_calls = []
        self.real_ensure_recorder = seat_runner._ensure_recorder  # the unpatched seam body, for one subtest
        recorder = mock.patch.object(seat_runner, "_ensure_recorder",
                                     lambda home: self.recorder_calls.append(home) or {"pid": 1})
        recorder.start()
        self.addCleanup(recorder.stop)

    def ensure(self, **over):
        kwargs = dict(python=self.shim, anjir_home=self.home, endpoint=self.endpoint)
        kwargs.update(over)
        return seat_runner.ensure_runner(**kwargs)

    def start_pids(self):
        started, _exited = self.fixture_markers(self.daemon_dir)
        return [int(pid) for pid in started]

    def marker_ready(self, pid, timeout=10):
        """Wait, bounded, until the fixture daemon with `pid` has written its `started-<pid>` marker."""
        deadline = time.time() + timeout
        while time.time() < deadline:
            started, _exited = self.fixture_markers(self.daemon_dir)
            if str(pid) in started:
                return
            time.sleep(0.02)
        self.fail(f"fixture daemon {pid} wrote no started marker in {self.daemon_dir}")

    def ping(self, client):
        seat_runner.send_frame(client, run_frame(seat_payload(override="ping")))
        kinds = []
        while True:
            reply, fds = seat_runner.recv_frame(client)
            self.assertEqual(fds, ())
            kinds.append(reply["response"])
            if reply["response"] == "finished":
                return kinds, reply["payload"]

    def test_runner_reuse(self):
        """Spec §3: flock serialized startup, runner.json identity, 5-second readiness and reuse."""
        with self.subTest(aspect="first start writes §3 identity, modes and readiness within 5 seconds"):
            started = time.time()
            client = self.ensure()
            elapsed = time.time() - started
            try:
                self.assertLess(elapsed, 5.0)
                self.assertEqual(len(self.start_pids()), 1)
                pid = self.start_pids()[0]
                record = seat_runner.read_runner_record(self.endpoint)
                self.assertEqual(set(record), {"pid", "start", "protocol", "endpoint", "code_digest"})
                self.assertEqual(record["pid"], pid)
                self.assertEqual(record["protocol"], seat_runner.PROTOCOL_VERSION)
                self.assertEqual(record["endpoint"], self.endpoint)
                self.assertEqual(record["code_digest"], seat_runner.runner_code_digest(),
                                 "the record carries the digest of the loaded build, published before readiness")
                self.assertEqual(record["start"], seat_runner._start_epoch(pid))
                self.assertEqual(stat.S_IMODE(os.lstat(os.path.dirname(self.endpoint)).st_mode), 0o700)
                self.assertEqual(stat.S_IMODE(os.lstat(self.endpoint).st_mode), 0o600)
                self.assertTrue(os.path.isfile(os.path.join(os.path.dirname(self.endpoint), "runner.lock")))
                self.assertEqual(stat.S_IMODE(os.lstat(os.path.dirname(self.endpoint)).st_mode), 0o700)
                self.assertTrue(os.path.isfile(os.path.join(self.home, "runner", "runner.log")))
                self.assertEqual(self.ping(client), (["accepted", "finished"],
                                                     {"run_id": "r-000000000001", "exit_code": 3,
                                                      "status": 3, "verdict": "ok"}))
            finally:
                client.close()
        with self.subTest(aspect="a second ensure reuses the live daemon"):
            client = self.ensure()
            try:
                self.assertEqual(self.start_pids(), [self.record_pid()])
                self.assertEqual(self.record_pid(), pid)
                self.assertEqual(self.ping(client)[1]["status"], 3)
            finally:
                client.close()
        with self.subTest(aspect="ensure_mac_recorder runs before daemon start and before reuse"):
            # Two ensures: the first started the daemon, the second reused it. The recorder must have been
            # ensured before each one, i.e. twice by now, and always for this installation home.
            self.assertEqual(self.recorder_calls[:2], [self.home, self.home],
                             "ensure_runner must call ensure_mac_recorder on start and on reuse")
            calls_before = len(self.recorder_calls)
            client = self.ensure()
            try:
                self.assertEqual(len(self.recorder_calls), calls_before + 1,
                                 "a reuse must ensure the recorder again")
            finally:
                client.close()
        with self.subTest(aspect="concurrent ensures start exactly one daemon"):
            clients, errors = [], []

            def run():
                try:
                    clients.append(self.ensure())
                except BaseException as error:  # noqa: BLE001
                    errors.append(error)

            threads = [self.start_thread(lambda stop: run(), name=f"ensure-{i}", errors=errors)[0]
                       for i in range(3)]
            for thread in threads:
                thread.join(30)
            self.assertEqual(errors, [])
            self.assertEqual(len(self.start_pids()), 1)
            for client in clients:
                client.close()
        with self.subTest(aspect="startup is serialized by the flock"):
            lock = os.path.join(os.path.dirname(self.endpoint), "runner.lock")
            holder = self.spawn([PY, "-c", textwrap.dedent(f"""
                import fcntl, time
                handle = open({lock!r}, "ab")
                fcntl.flock(handle, fcntl.LOCK_EX)
                print("locked", flush=True)
                time.sleep(1.5)
                """)], stdout=subprocess.PIPE, text=True)
            self.assertEqual(holder.stdout.readline().strip(), "locked")
            result = {}

            def attempt(stop):
                result["client"] = self.ensure()

            thread, _stop = self.start_thread(attempt, name="ensure-waits")
            time.sleep(0.2)
            self.assertTrue(thread.is_alive(), "ensure_runner ignored the startup flock")
            thread.join(30)
            self.assertFalse(thread.is_alive(), "ensure_runner never acquired the released flock")
            result["client"].close()
            holder.wait(10)
        with self.subTest(aspect="a stale socket is replaced under the lock"):
            # A stale socket is a socket file with no listener: this test binds one and closes it, so no process
            # is involved and no pid is signalled to produce the state (decision row F16h: ownership is never a
            # stored pid). `ensure_runner` must replace it under the lock and start a real daemon.
            stale_endpoint = self.fixture_endpoint("stale")
            os.makedirs(os.path.dirname(stale_endpoint), mode=0o700)
            stale = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            stale.bind(stale_endpoint)
            stale.close()
            self.assertTrue(os.path.exists(stale_endpoint), "the stale socket must be on disk")
            client = self.ensure(endpoint=stale_endpoint)
            try:
                record = seat_runner.read_runner_record(stale_endpoint)
                self.assertIsNotNone(record, "a stale socket was not replaced")
                self.assertTrue(seat_runner._alive(record["pid"]))
                self.assertTrue(os.path.exists(stale_endpoint))
                self.assertEqual(self.ping(client)[1]["status"], 3)
            finally:
                client.close()
        with self.subTest(aspect="an existing socket directory is tightened to 0700, never widened"):
            endpoint = self.fixture_endpoint("loose")
            os.makedirs(os.path.dirname(endpoint), mode=0o755)
            os.chmod(os.path.dirname(endpoint), 0o755)
            thread, stop = self.start_thread(
                lambda stop: seat_runner.serve(endpoint, lambda conn: None, stop), name="loose-serve")
            deadline = time.time() + 5
            while time.time() < deadline and not os.path.exists(seat_runner.runner_record_path(endpoint)):
                time.sleep(0.02)
            self.assertEqual(stat.S_IMODE(os.lstat(os.path.dirname(endpoint)).st_mode), 0o700)
            self.assertEqual(stat.S_IMODE(os.lstat(endpoint).st_mode), 0o600)
            stop.set()
            thread.join(30)
        with self.subTest(aspect="concurrent serve startup is serialized by the flock, and only one binds"):
            # QA16-F: the startup flock is now released at readiness (spec §3: it serializes *startup*), so a
            # second serve no longer blocks behind a *ready* daemon. The invariant that must still hold is the
            # one this subtest asserted: two servers starting at the same time never race the claim, and a live
            # endpoint is never replaced. The lock is therefore held by this test while both servers start, so
            # both are provably waiting on the flock rather than racing `_claim_endpoint`.
            endpoint = self.fixture_endpoint("flock")
            handed = []
            errors = []

            def takeover(conn):
                handed.append("winner")
                conn.accept("r-000000000000")
                conn.finish({"run_id": "r-000000000000", "exit_code": 0, "status": 0, "verdict": "ok"})

            def body(stop):
                try:
                    seat_runner.serve(endpoint, takeover, stop)
                except BaseException as error:  # noqa: BLE001 -- asserted below
                    errors.append(error)

            seat_runner._prepare_dir(os.path.dirname(endpoint))
            holder = open(seat_runner.lock_path(endpoint), "ab")
            try:
                fcntl.flock(holder, fcntl.LOCK_EX)
                rivals = [self.start_thread(body, name=f"serve-{index}", errors=errors) for index in range(2)]
                for _thread, _stop in rivals:
                    _thread.join(0.5)
                self.assertTrue(all(thread.is_alive() for thread, _ in rivals),
                                "a concurrent serve raced the claim instead of waiting on the startup flock")
                self.assertEqual(errors, [], "a waiting serve raised instead of waiting")
                self.assertFalse(os.path.exists(endpoint), "a waiting serve bound the endpoint while the lock was "
                                                          "held")
                fcntl.flock(holder, fcntl.LOCK_UN)
            finally:
                holder.close()
            deadline = time.time() + 15
            while time.time() < deadline and not os.path.exists(endpoint):
                time.sleep(0.02)
            self.assertTrue(os.path.exists(endpoint), "no waiting serve bound after the flock was released")
            # The loser reaches `_claim_endpoint` only after the winner published readiness and released the
            # flock, so wait for it to end rather than sampling the list at an arbitrary instant.
            deadline = time.time() + 15
            while time.time() < deadline and not errors:
                time.sleep(0.02)
            self.assertEqual(len(errors), 1,
                             f"exactly one of two concurrent serves must lose the claim: {errors}")
            self.assertIsInstance(errors[0], seat_runner.AnjirError)
            self.assertIn("already serving", str(errors[0]))
            # The winner serves the connection and keeps its own identity record.
            client = seat_runner.connect_runner(endpoint)
            try:
                seat_runner.send_frame(client, run_frame(seat_payload(mode="refuse")))
                self.assertEqual(seat_runner.recv_frame(client)[0]["response"], "accepted")
                self.assertEqual(seat_runner.recv_frame(client)[0]["response"], "finished")
            finally:
                client.close()
            self.assertEqual(handed, ["winner"], "the winner did not serve the connection")
            for _thread, stop in rivals:
                stop.set()
        with self.subTest(aspect="a live endpoint is never replaced"):
            def ping_handler(conn):
                status = 3 if conn.request["payload"].get("override") == "ping" else 0
                conn.accept("r-000000000000")
                conn.finish({"run_id": "r-000000000000", "exit_code": status, "status": status,
                             "verdict": "ok"})

            live = self.fixture_endpoint("live")
            with self.server(ping_handler, live):
                second_stop = threading.Event()
                second = {}

                def race(stop):
                    try:
                        # lock=False isolates the claim rule itself: a live endpoint is refused, not replaced
                        seat_runner.serve(live, lambda conn: None, second_stop, lock=False)
                    except BaseException as error:  # noqa: BLE001
                        second["error"] = error

                thread, _race_stop = self.start_thread(race, name="second-serve")
                thread.join(15)
                self.assertFalse(thread.is_alive(), "a second serve replaced a live endpoint")
                self.assertIsInstance(second.get("error"), seat_runner.AnjirError,
                                      f"a live endpoint must refuse a second server: {second}")
                self.assertIn("already serving", str(second["error"]))
                self.assertTrue(os.path.exists(live), "a refused claim removed the live socket")
                client = seat_runner.connect_runner(live)
                try:
                    self.assertEqual(self.ping(client)[1]["status"], 3,
                                     "the live runner must keep serving after a refused replacement")
                finally:
                    client.close()
        with self.subTest(aspect="a symlink, a non-socket and a foreign owner are untouched"):
            for name, setup, needle in (
                    ("link", lambda path: os.symlink(os.path.join(self.root, "target"), path), "symlink"),
                    ("file", lambda path: open(path, "w").close(), "socket")):
                endpoint = self.fixture_endpoint(name)
                os.makedirs(os.path.dirname(endpoint), mode=0o700)
                setup(endpoint)
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.ensure_runner(python=PY, anjir_home=self.home, endpoint=endpoint)
                self.assertIn(needle, str(caught.exception))
                self.assertTrue(os.path.lexists(endpoint), f"{name} endpoint was removed")
                if name == "file":
                    self.assertTrue(os.path.isfile(endpoint) and not os.path.islink(endpoint))
                else:
                    self.assertTrue(os.path.islink(endpoint))
            with mock.patch.object(seat_runner, "_expected_uid", lambda: os.geteuid() + 1):
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.ensure_runner(python=PY, anjir_home=self.home, endpoint=self.endpoint)
                self.assertIn("owner", str(caught.exception))
            self.assertTrue(os.path.exists(self.endpoint), "a foreign-owner socket was removed")
        with self.subTest(aspect="a live pid with a different start identity is replaced"):
            # A record can name a live pid whose start identity is not the daemon's (pid reuse). With no socket
            # present, reuse would try to connect and fail; the start-identity guard must start a real daemon.
            forged_endpoint = self.fixture_endpoint("forged")
            os.makedirs(os.path.dirname(forged_endpoint), mode=0o700)
            holder = self.spawn([PY, "-c", "import time; time.sleep(60)"])
            with open(seat_runner.runner_record_path(forged_endpoint), "w", encoding="utf-8") as handle:
                json.dump({"pid": holder.pid, "start": 1000.0, "protocol": seat_runner.PROTOCOL_VERSION,
                           "endpoint": forged_endpoint}, handle)
            os.environ["PX8_ENDPOINT"] = forged_endpoint
            client = self.ensure(endpoint=forged_endpoint)
            try:
                fresh = seat_runner.read_runner_record(forged_endpoint)
                self.assertNotEqual(fresh["pid"], holder.pid,
                                    "a forged start identity must not be reused as the live runner")
                self.assertAlmostEqual(fresh["start"], seat_runner._start_epoch(fresh["pid"]), delta=1.0)
                self.assertEqual(self.ping(client)[1]["status"], 3)
            finally:
                client.close()
        with self.subTest(aspect="a daemon exit removes its own socket and record"):
            endpoint = self.fixture_endpoint("exit")
            thread, stop = self.start_thread(
                lambda stop: seat_runner.serve(endpoint, lambda conn: None, stop), name="exit-serve")
            deadline = time.time() + 5
            while time.time() < deadline and not os.path.exists(seat_runner.runner_record_path(endpoint)):
                time.sleep(0.02)
            self.assertTrue(os.path.exists(endpoint))
            stop.set()
            thread.join(30)
            self.assertFalse(os.path.exists(endpoint), "an ended daemon left its socket")
            self.assertFalse(os.path.exists(seat_runner.runner_record_path(endpoint)),
                             "an ended daemon left its identity record")
            os.environ["PX8_ENDPOINT"] = endpoint  # the fixture daemon serves the requested endpoint
            client = self.ensure(endpoint=endpoint)
            try:
                self.assertTrue(os.path.exists(endpoint), "a fresh ensure did not restart the daemon")
                self.assertIsNotNone(seat_runner.read_runner_record(endpoint))
            finally:
                client.close()
        with self.subTest(aspect="a stopping daemon's cleanup keeps a replacement's record and socket"):
            # A daemon A that is stopping closes its listener first and then drains its workers with the startup
            # lock free (spec §3: the lock serializes *startup* only). A replacement B can therefore start,
            # replace the socket and publish its own `runner.json` while A is still draining. A's shutdown
            # cleanup must not erase B's identity: it removes only the record and the socket it published, with
            # the ownership check and the unlink both under the startup lock.
            endpoint = self.fixture_endpoint("repl")
            entered, release = threading.Event(), threading.Event()

            def slow(conn):
                entered.set()
                release.wait(20)

            def serve_until_stopped(handler):
                return lambda stop: seat_runner.serve(endpoint, handler, stop)

            def connectable():
                probe = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
                try:
                    probe.settimeout(0.5)
                    probe.connect(endpoint)
                    return True
                except OSError:
                    return False
                finally:
                    probe.close()

            errors = []
            a_thread, a_stop = self.start_thread(serve_until_stopped(slow), name="stopping", errors=errors)
            deadline = time.time() + 10
            while time.time() < deadline and not os.path.exists(seat_runner.runner_record_path(endpoint)):
                time.sleep(0.02)
            client = seat_runner.connect_runner(endpoint)
            try:
                seat_runner.send_frame(client, run_frame(seat_payload()))
                self.assertTrue(entered.wait(10), "the old daemon never accepted the connection")
                a_stop.set()
                deadline = time.time() + 10
                while time.time() < deadline and connectable():
                    time.sleep(0.02)
                self.assertFalse(connectable(), "the stopping daemon kept its listener open")
                self.assertTrue(a_thread.is_alive(), "the old daemon must still be draining its worker")
                b_thread, b_stop = self.start_thread(serve_until_stopped(lambda conn: None),
                                                     name="replacement", errors=errors)
                deadline = time.time() + 10
                while time.time() < deadline and not connectable():
                    time.sleep(0.02)
                self.assertTrue(connectable(), "the replacement daemon never became ready")
                release.set()
                a_thread.join(30)
                self.assertFalse(a_thread.is_alive(), "the old daemon did not finish its shutdown")
                self.assertEqual(errors, [], f"a fixture server raised: {errors}")
                self.assertTrue(os.path.exists(endpoint),
                                "the stopping daemon removed the replacement's socket")
                self.assertTrue(os.path.exists(seat_runner.runner_record_path(endpoint)),
                                "the stopping daemon removed the replacement's identity record")
                self.assertEqual(seat_runner.read_runner_record(endpoint)["pid"], os.getpid(),
                                 "the surviving record is not the replacement's identity")
                self.assertTrue(connectable(), "the replacement daemon stopped serving")
                b_stop.set()
            finally:
                release.set()
                client.close()
        with self.subTest(aspect="each explicit rejected-option case has isolated endpoint state"):
            # Every case owns its endpoint and fixture directory. A red mutation that lets one obsolete option
            # serve cannot supply socket/record state to make a later parser case fail for the wrong reason.
            for index, (label, extra) in enumerate((("old bypass", ["--no-startup-lock"]),
                                                     ("absent", []),
                                                     ("foreign option", ["--startup-lock-fd", "9"]),
                                                     ("unlocked option", ["--startup-lock-fd", "10"]))):
                with self.subTest(option=label):
                    endpoint = self.fixture_endpoint(f"opt{index}")
                    home = os.path.join(self.root, f"opthome{index}")
                    os.makedirs(home, mode=0o700, exist_ok=True)
                    os.makedirs(os.path.dirname(endpoint), mode=0o700, exist_ok=True)
                    directory = self.fixture_dir(f"optfix{index}")
                    daemon = self.fixture_daemon(directory, PING_HANDLER)
                    env = {**os.environ, "PX8_FIXTURE_HOME": home}
                    holder = open(seat_runner.lock_path(endpoint), "ab")
                    try:
                        fcntl.flock(holder, fcntl.LOCK_EX)
                        log_path = os.path.join(self.root, f"option-{index}.log")
                        with open(log_path, "ab") as log:
                            proc = self.spawn([PY, "-B", daemon, "--serve", endpoint, *extra],
                                              stdout=log, stderr=subprocess.STDOUT, env=env)
                        proc.wait(timeout=seat_runner.READY_TIMEOUT + 10)
                        self.assertFalse(os.path.exists(seat_runner.runner_record_path(endpoint)),
                                         f"{label}: published readiness: {self.tail(log_path)}")
                        self.assertNotEqual(proc.returncode, 0, f"{label}: refused start exited 0")
                        self.assertFalse(os.path.exists(endpoint), f"{label}: refused start bound the endpoint")
                    finally:
                        fcntl.flock(holder, fcntl.LOCK_UN)
                        holder.close()
        with self.subTest(aspect="concurrent explicit and ensure_runner starts give one daemon"):
            # Both starts are real processes and both use the real entrypoint: the explicit one is the test-side
            # fixture wrapper (which runs `main()` with a fixture handler), the other is `ensure_runner`'s own
            # spawn with the fixture wrapper as its interpreter. Exactly one may serve.
            endpoint = self.fixture_endpoint("mixed")
            home = os.path.join(self.root, "mixedhome")
            os.makedirs(home, mode=0o700, exist_ok=True)
            os.makedirs(os.path.dirname(endpoint), mode=0o700, exist_ok=True)
            explicit_dir = self.fixture_dir("mixedexplicit")
            spawned_dir = self.fixture_dir("mixedspawn")
            log_path = os.path.join(self.root, "mixed.log")
            with open(log_path, "ab") as log:
                self.spawn([PY, "-B", self.fixture_daemon(explicit_dir, PING_HANDLER),
                            "--serve", endpoint], stdout=log, stderr=subprocess.STDOUT)
            client, race_error = None, None
            try:
                with mock.patch.object(seat_runner, "_daemon_argv", self.real_daemon_argv):
                    client = seat_runner.ensure_runner(
                        python=self.daemon_python(spawned_dir, PING_HANDLER), anjir_home=home,
                        endpoint=endpoint)
            except seat_runner.AnjirError as error:
                # Losing the lock race to the explicit starter is a legitimate outcome of two concurrent starts;
                # what must never happen is two serving daemons. The single-daemon assertions below still apply.
                race_error = error
            try:
                record = seat_runner.read_runner_record(endpoint)
                self.assertIsNotNone(record, f"neither starter became ready: {self.tail(log_path)} {race_error}")
                self.assertEqual(sorted(os.listdir(os.path.dirname(endpoint))),
                                 ["runner.json", "runner.lock", "sock"],
                                 "one endpoint directory holds exactly sock, runner.json and runner.lock")
                # Exactly one daemon serves: whichever starter lost the race either reused the winner's daemon or
                # refused because the winner is live, so the record names one live process and the endpoint is
                # reachable; no second daemon was bound anywhere else.
                self.assertTrue(seat_runner._alive(record["pid"]), "the recorded daemon is not alive")
                self.assertTrue(seat_runner._same_start(record["start"],
                                                        seat_runner._start_epoch(record["pid"])))
                live = seat_runner.connect_runner(endpoint)
                live.close()
                # A starter writes `started-<pid>` before it contends for the startup lock, so a loser may have
                # started as a process and then refused. Every non-winner must end: only the ready daemon keeps
                # running, and its identity is the one record on disk.
                started = set()
                for directory in (explicit_dir, spawned_dir):
                    started |= self.fixture_markers(directory)[0]
                self.assertIn(str(record["pid"]), started,
                              f"the ready daemon wrote no started marker: {started}")
                deadline = time.time() + 20
                while time.time() < deadline:
                    exited = set()
                    for directory in (explicit_dir, spawned_dir):
                        exited |= self.fixture_markers(directory)[1]
                    rivals = started - exited - {str(record["pid"])}
                    if not rivals:
                        break
                    time.sleep(0.05)
                self.assertEqual(rivals, set(),
                                 f"a second daemon kept running after the winner was ready: {rivals}")
            finally:
                if client is not None:
                    client.close()
            # Reuse is stable afterwards: a second ensure must keep the same daemon.
            with mock.patch.object(seat_runner, "_daemon_argv", self.real_daemon_argv):
                again = seat_runner.ensure_runner(python=PY, anjir_home=home, endpoint=endpoint)
            try:
                self.assertEqual(seat_runner.read_runner_record(endpoint)["pid"], record["pid"],
                                 "a concurrent explicit start left a second daemon behind")
            finally:
                again.close()
        with self.subTest(aspect="a stalled child does not retain its launcher's startup lock"):
            # `ensure_runner` releases its lock before spawning. The parent here is the product's real
            # `ensure_runner` with a short readiness bound; its child blocks in pre-readiness recovery. A later
            # starter must acquire the startup flock within its own bound instead of being wedged by that child.
            endpoint = self.fixture_endpoint("orphan")
            home = os.path.join(self.root, "orphanhome")
            os.makedirs(home, mode=0o700, exist_ok=True)
            os.makedirs(os.path.dirname(endpoint), mode=0o700, exist_ok=True)
            orphan_dir = self.fixture_dir("orphan")
            stop_path = os.path.join(orphan_dir, "stop")
            shim = self.daemon_python(orphan_dir, PING_HANDLER)
            parent_script = os.path.join(orphan_dir, "orphan-parent.py")
            with open(parent_script, "w", encoding="utf-8") as handle:
                handle.write(textwrap.dedent(f"""
                    import sys
                    sys.path.insert(0, {REPO!r})
                    from anjirlib.core import seat_runner
                    endpoint, shim, home = sys.argv[1:4]
                    seat_runner._ensure_recorder = lambda anjir_home: None
                    seat_runner.READY_TIMEOUT = 1.0  # time out before the slowed child is ready, then exit
                    try:
                        seat_runner.ensure_runner(python=shim, anjir_home=home, endpoint=endpoint)
                    except seat_runner.AnjirError as error:
                        print("timed-out", type(error).__name__, flush=True)
                    else:
                        print("ready", flush=True)
                    """))
            env = {**os.environ, "PX8_FIXTURE_HOME": home, "PX8_FIXTURE_SLOW": "3.0"}
            parent = self.spawn([PY, "-B", parent_script, endpoint, shim, home],
                                stdout=subprocess.PIPE, text=True, env=env)
            try:
                self.assertEqual(parent.stdout.readline().strip(), "timed-out AnjirError")
                parent.wait(timeout=30)
                # The parent has exited while the child is still pre-readiness. The child has not yet entered
                # `serve`, so it cannot retain the launcher's lock; a second starter gets the lock promptly.
                holder = open(seat_runner.lock_path(endpoint), "ab")
                try:
                    seat_runner._acquire(holder, timeout=0.5)
                    self.assertFalse(os.path.exists(seat_runner.runner_record_path(endpoint)),
                                     "the slowed child published readiness before this bounded probe")
                finally:
                    try:
                        fcntl.flock(holder, fcntl.LOCK_UN)
                    finally:
                        holder.close()
                deadline = time.time() + 20
                while time.time() < deadline and not os.path.exists(seat_runner.runner_record_path(endpoint)):
                    time.sleep(0.02)
                record = seat_runner.read_runner_record(endpoint)
                self.assertIsNotNone(record, "the orphaned child never published its identity")
                # Once ready, the child released the lock: the startup lock is free again for the next caller.
                holder = open(seat_runner.lock_path(endpoint), "ab")
                try:
                    seat_runner._acquire(holder, timeout=seat_runner.READY_TIMEOUT)
                finally:
                    try:
                        fcntl.flock(holder, fcntl.LOCK_UN)
                    finally:
                        holder.close()
                self.assertIn(str(record["pid"]), self.fixture_markers(orphan_dir)[0],
                              "the orphaned child wrote no started marker")
            finally:
                with open(stop_path, "w", encoding="utf-8") as handle:
                    handle.write("stop")
                deadline = time.time() + self.FIXTURE_STOP_WAIT
                while time.time() < deadline:
                    started, exited = self.fixture_markers(orphan_dir)
                    if started and started <= exited:
                        break
                    time.sleep(0.05)
                started, exited = self.fixture_markers(orphan_dir)
                self.assertEqual(started, started & exited,
                                 f"the orphaned fixture daemon did not exit after its stop file: {orphan_dir}")
        with self.subTest(aspect="a daemon started through the real main() releases the startup flock once ready"):
            # QA16-F: the production entrypoint `main()` called `serve(...)` with the default `lock=True`, so a
            # live daemon held `runner.lock` for its whole life and every `ensure_runner` (today: every
            # `pm-launch`) failed after the 5-second bound. The daemon is started here exactly as Task 16's plan
            # starts the test runner -- `python -B -m anjirlib.core.seat_runner --serve EP --anjir-home HOME` --
            # with the fixture endpoint and home under this test's own TMPDIR, and the flock is probed from this
            # process while the daemon is live and ready.
            endpoint = self.fixture_endpoint("maindm")
            home = os.path.join(self.root, "mainhome")
            os.makedirs(home, mode=0o700, exist_ok=True)
            maindm_dir = self.fixture_dir("maindm")
            # The literal plan argv shape (Task 16 line 252): `--serve ENDPOINT --anjir-home HOME`. A daemon
            # started this way takes its own startup lock. The wrapper runs the real `main()` entrypoint; only the
            # request handler and the
            # pre-readiness recovery are substituted.
            argv = [PY, "-B", self.fixture_daemon(maindm_dir, PING_HANDLER), "--serve", endpoint]
            log_path = os.path.join(self.root, "main-daemon.log")
            env = {**os.environ, "PX8_FIXTURE_HOME": home}
            with open(log_path, "ab") as log:
                proc = self.spawn(argv, stdout=log, stderr=subprocess.STDOUT, env=env)
            deadline = time.time() + seat_runner.READY_TIMEOUT
            while time.time() < deadline and not os.path.exists(seat_runner.runner_record_path(endpoint)):
                self.assertIsNone(proc.poll(), f"the real daemon entrypoint exited {proc.returncode} before "
                                                f"readiness: {self.tail(log_path)}")
                time.sleep(0.02)
            self.assertTrue(os.path.exists(seat_runner.runner_record_path(endpoint)),
                            f"the real daemon entrypoint wrote no runner.json within "
                            f"{seat_runner.READY_TIMEOUT:g} s: {self.tail(log_path)}")
            record = seat_runner.read_runner_record(endpoint)
            self.assertEqual(record["pid"], proc.pid, "the live daemon is not the process this test started")
            # The daemon is ready and serving: from here the startup lock must be free for the next caller.
            handle = open(seat_runner.lock_path(endpoint), "ab")
            try:
                seat_runner._acquire(handle, timeout=1.0)
            finally:
                try:
                    fcntl.flock(handle, fcntl.LOCK_UN)
                finally:
                    handle.close()
            self.assertIsNone(proc.poll(), "the real daemon entrypoint exited while it should be serving")
            # ... and `ensure_runner` must therefore *reuse* this daemon, not time out on its lock.
            client = seat_runner.connect_runner(endpoint)
            client.close()
            started = time.time()
            with mock.patch.object(seat_runner, "_ensure_recorder", lambda home: {"pid": 1}):
                client = seat_runner.ensure_runner(python=PY, anjir_home=home, endpoint=endpoint)
            try:
                self.assertLess(time.time() - started, seat_runner.READY_TIMEOUT,
                                "ensure_runner did not reuse the live daemon within the readiness bound")
                self.assertEqual(seat_runner.read_runner_record(endpoint)["pid"], proc.pid,
                                 "ensure_runner replaced a live daemon instead of reusing it")
                self.assertEqual(proc.poll(), None, "the reused daemon is not alive")
            finally:
                client.close()
            self.assertTrue(os.path.exists(endpoint), "the daemon removed its socket before the test ended")
        with self.subTest(aspect="ensure_runner's own spawn becomes ready with the real daemon entrypoint"):
            # The same defect made the production spawn path contend with its own parent: `ensure_runner` holds
            # the lock while it waits for readiness, so a daemon that took the lock itself could never bind.
            # `_daemon_argv` is restored to the product's real argv (the fixture daemon is not used here) and
            # only the Mac recorder seam stays doubled, so no unit test starts `log stream`.
            endpoint = self.fixture_endpoint("realspn")
            home = os.path.join(self.root, "realhome")
            os.makedirs(home, mode=0o700, exist_ok=True)
            realspn_dir = self.fixture_dir("realspn")
            started = time.time()
            with mock.patch.object(seat_runner, "_daemon_argv", self.real_daemon_argv):
                client = seat_runner.ensure_runner(
                    python=self.daemon_python(realspn_dir, PING_HANDLER), anjir_home=home, endpoint=endpoint)
            try:
                self.assertLess(time.time() - started, seat_runner.READY_TIMEOUT,
                                "ensure_runner's real spawn did not become ready within the readiness bound")
                record = seat_runner.read_runner_record(endpoint)
                self.assertIsNotNone(record, "the spawned daemon wrote no runner.json")
                self.assertEqual(record["endpoint"], endpoint)
                self.assertEqual(record["protocol"], seat_runner.PROTOCOL_VERSION)
            finally:
                client.close()
            # A second ensure must reuse that same real daemon (the startup lock is free again).
            with mock.patch.object(seat_runner, "_daemon_argv", self.real_daemon_argv):
                again = seat_runner.ensure_runner(python=self.daemon_python(realspn_dir, PING_HANDLER),
                                                  anjir_home=home, endpoint=endpoint)
            try:
                self.assertEqual(seat_runner.read_runner_record(endpoint)["pid"], record["pid"],
                                 "a second ensure started a second real daemon instead of reusing the live one")
            finally:
                again.close()
        with self.subTest(aspect="the PM launcher bootstraps the runner and the Mac recorder on both paths"):
            # Task 12 extends this carrier: `pm_launcher.launch` -> `ensure_runner` -> `_ensure_recorder` ->
            # `ensure_mac_recorder` before a *new* daemon start and before a *reused* one, and the injected VPS
            # path never starts the Mac recorder. The launcher is driven with only its exec and registration
            # seams doubled, so this asserts the caller edge (spec §13), not the callee in isolation.
            import anjirlib.core.pm_launcher as pm_launcher
            seen, recorder_calls = [], []
            real_ensure_recorder = self.real_ensure_recorder

            def recorder_double(home):
                # The captured product seam decides whether this dependency is called. This double observes that
                # edge without spawning a recorder, so an assertion failure cannot leak a detached process.
                seen.append("ensure_mac_recorder")
                recorder_calls.append(home)
                return {"status": "started", "home": home}

            def exec_then_record(executable, argv, env):
                seen.append(("execvpe", executable))
                return None

            def accepted_once(sock, *, descriptors=0):
                # The registration answer the runner sends for a PM: exactly the six §13 fields, no descriptors.
                return seat_runner.response_frame("accepted", {
                    "run_id": "r-" + "0" * 12, "area": os.path.join(self.root, "pm-area"),
                    "profile_path": os.path.join(self.root, "pm-area", "seat.sb"),
                    "sandbox_backend": seat_sandbox.MAC_BACKEND, "write_list_hash": "0" * 64,
                    "argv_prefix": [seat_sandbox.SANDBOX_EXEC, "-f", "p", "--"]}, "0" * 32), ()

            real_ensure = seat_runner.ensure_runner
            endpoint = self.endpoint

            def ensure_at_fixture(**kwargs):
                # The launcher bootstraps the runner at the production endpoint; this fixture redirects that
                # bootstrap to the test's own endpoint (never the production one) and records the call order.
                kwargs["endpoint"] = endpoint
                seen.append("ensure_runner")
                return real_ensure(**kwargs)

            patchers = [
                mock.patch.object(seat_runner, "ensure_runner", ensure_at_fixture),
                mock.patch.object(seat_runner, "_ensure_recorder", real_ensure_recorder),
                mock.patch.object(seat_reports, "ensure_mac_recorder", recorder_double),
                mock.patch.object(seat_runner, "recv_frame", accepted_once),
                mock.patch.object(os, "execvpe", exec_then_record),
                mock.patch.object(pm_launcher, "_check_project",
                                  lambda project_root, worktrees_root: ("p" * 40, project_root,
                                                                        worktrees_root)),
                mock.patch.object(pm_launcher, "_anjir_home", lambda: self.home),
                mock.patch.object(seat_sandbox, "validate_pm_harness", lambda argv, env: "claude"),
                mock.patch.object(account_guard, "profile_reader", lambda config_dir: ACCOUNT_A),
            ]
            for patcher in patchers:
                patcher.start()
            try:
                # These are the Mac launcher paths, not paths selected by the test host: pin the module seam so
                # their recorder assertions mean the same thing on Linux and Darwin.
                with mock.patch.object(seat_runner, "_platform", lambda: "darwin"):
                    for label in ("a new daemon", "a reused daemon"):
                        with self.subTest(path=label):
                            seen.clear()
                            before = len(recorder_calls)
                            self.assertEqual(pm_launcher.launch(["claude", "--permission-mode", "acceptEdits"],
                                                                project_root=self.root,
                                                                worktrees_root=self.root, model="m1",
                                                                env={}), 0)
                            self.assertEqual(seen, ["ensure_runner", "ensure_mac_recorder",
                                                    ("execvpe", seat_sandbox.SANDBOX_EXEC)],
                                             f"{label}: bootstrap -> recorder -> exec ({seen})")
                            self.assertIn("ensure_runner", seen, f"{label}: no runner bootstrap ({seen})")
                            self.assertLess(seen.index("ensure_runner"), seen.index("ensure_mac_recorder"),
                                            f"{label}: the runner is bootstrapped before the recorder is ensured")
                            self.assertEqual(len(recorder_calls), before + 1,
                                             f"{label}: the launcher bootstrap must ensure the recorder once")
                            self.assertEqual(recorder_calls[-1], self.home,
                                             f"{label}: recorder home must be the launcher's exact home")
                before = len(recorder_calls)
                with mock.patch.object(seat_runner, "_platform", lambda: "linux"):
                    self.assertIsNone(real_ensure_recorder(self.home))
                self.assertEqual(len(recorder_calls), before, "the VPS path must never start the Mac recorder")
            finally:
                for patcher in reversed(patchers):
                    patcher.stop()

    def pm_accept(self, sock, frame, fds=()):
        """Stand in for the runner's registration answer on the launcher's own socket."""
        self.assertEqual(fds, (), "a PM registration sends no descriptor")
        self.assertEqual(frame["payload"]["kind"], seat_runner.PM_KIND)
        reply = seat_runner.response_frame("accepted", {
            "run_id": "r-" + "0" * 12, "area": os.path.join(self.root, "pm-area"),
            "profile_path": os.path.join(self.root, "pm-area", "seat.sb"),
            "sandbox_backend": seat_sandbox.MAC_BACKEND, "write_list_hash": "0" * 64,
            "argv_prefix": [seat_sandbox.SANDBOX_EXEC, "-f", "p", "--"]}, frame["request_id"])
        blob = json.dumps(reply).encode("utf-8")
        sock.sendall(struct.pack(">I", len(blob)) + blob)

    def record_pid(self):
        return seat_runner.read_runner_record(self.endpoint)["pid"]


class CancelTest(RunnerTest):
    def cancel_handler(self, *, report_status="raw", child_path=None, timeout=10):
        """Fixture handler: connection-owned child group, forwarded cancel, TERM/1s/KILL escalation."""
        state = {"calls": [], "signals": [], "finished": None, "event_set": None, "cancel_frames": None,
                 "log": os.path.join(self.root, "child-" + uuid.uuid4().hex[:8] + ".log")}

        def handler(conn):
            state["calls"].append("accept")
            conn.accept("r-000000000000")
            path = child_path or os.path.join(self.root, "signals.txt")
            with open(state["log"], "wb") as target:
                child = subprocess.Popen([PY, self.child_script(), path, "record"], stdin=subprocess.DEVNULL,
                                         stdout=target, stderr=subprocess.STDOUT, start_new_session=True)
                self.track(child)
                self.wait_text(state["log"])
                signum = conn.cancel_wait(timeout)
                state["event_set"] = conn.cancel_event.is_set()
                state["cancel_frames"] = list(conn.cancel_frames)
                state["calls"].append(("cancel", signum))
                if signum is not None:
                    state["signals"].append(signum)
                    try:
                        os.killpg(child.pid, signum)
                    except OSError:
                        pass
                    if self.wait_gone(child, 1.0):
                        state["calls"].append("term-exit")
                    else:
                        try:
                            os.killpg(child.pid, signal.SIGKILL)
                        except OSError:
                            pass
                        state["calls"].append("kill")
                        child.wait(10)
                else:
                    try:
                        os.killpg(child.pid, signal.SIGKILL)
                    except OSError:
                        pass
                    state["calls"].append("drain")
                    child.wait(10)
            code = child.returncode
            status = (128 + signum) if report_status == "signal" and signum is not None else (
                code if code >= 0 else 128 - code)
            state["finished"] = status
            conn.finish({"run_id": "r-000000000000", "exit_code": code, "status": status, "verdict": "error"})

        return handler, state

    def wait_gone(self, proc, timeout):
        deadline = time.time() + timeout
        while time.time() < deadline:
            if proc.poll() is not None:
                return True
            time.sleep(0.02)
        return proc.poll() is not None

    def test_cancel(self):
        """Spec §3: connection-owned cancel, one forward per signal, first-signal status, bounded deadline."""
        with self.subTest(aspect="SIGINT, SIGTERM and SIGHUP are each forwarded once"):
            for signum in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
                path = os.path.join(self.root, f"sig-{signum}.txt")
                handler, state = self.cancel_handler(report_status="signal", child_path=path)
                self.benign_signals(signum)
                with self.server(handler):
                    result = {}

                    def send_soon():
                        self.wait_text(state["log"])
                        time.sleep(0.2)
                        os.kill(os.getpid(), signum)

                    thread, _stop = self.start_thread(lambda stop: send_soon(), name="send-soon")
                    try:
                        result["status"] = self.call_request(seat_payload(mode="execute"))
                    finally:
                        thread.join(30)
                with open(path, encoding="utf-8") as handle:
                    lines = [int(line) for line in handle.read().split()]
                self.assertEqual(lines, [signum], f"{signum} forwarded {lines}")
                self.assertEqual(state["signals"], [signum])
                self.assertEqual(state["cancel_frames"], [signum],
                                 f"{signum} produced {len(state['cancel_frames'])} cancel frames; exactly one "
                                 "forward per received signal")
                self.assertEqual(result["status"], 128 + signum)
                self.assertEqual(state["finished"], 128 + signum)
        with self.subTest(aspect="an ignored client signal stays ignored and is never forwarded"):
            path = os.path.join(self.root, "ignored.txt")
            handler, state = self.cancel_handler(timeout=2.0, child_path=path)
            old = signal.getsignal(signal.SIGINT)
            signal.signal(signal.SIGINT, signal.SIG_IGN)
            try:
                with self.server(handler):
                    def poke():
                        self.wait_text(state["log"])
                        time.sleep(0.2)
                        os.kill(os.getpid(), signal.SIGINT)

                    thread, _stop = self.start_thread(lambda stop: poke(), name="poke")
                    status = self.call_request(seat_payload(mode="execute"))
                    thread.join(30)
                self.assertIs(signal.getsignal(signal.SIGINT), signal.SIG_IGN)
            finally:
                signal.signal(signal.SIGINT, old)
            self.assertEqual(state["signals"], [])
            self.assertEqual(state["cancel_frames"], [], "an ignored signal produced a cancel frame")
            self.assertEqual(status, 137, "the drained child's status, not a forwarded signal")
            self.assertFalse(os.path.exists(path) and open(path).read().strip(),
                             "an ignored signal reached the child")
        with self.subTest(aspect="the production watcher retries after a timeout whose arrival races its next iteration"):
            class TimeoutThenArrival:
                """Make the old wait/is_set split lose a signal without a timing-dependent sleep."""
                def __init__(self):
                    self.timed_out = threading.Event()
                    self.arrived = threading.Event()
                    self.release = threading.Event()
                    self.pending = []

                def set(self, signum):
                    self.pending.append(signum)
                    self.arrived.set()

                def wait_next(self, timeout):
                    if not self.timed_out.is_set():
                        self.timed_out.set()
                        self.arrived.wait(5)
                        return False, None
                    if self.pending:
                        return True, self.pending.pop(0)
                    self.release.wait(5)
                    return False, None

                def wait(self, timeout):
                    received, signum = self.wait_next(timeout)
                    return signum if received else None

                def is_set(self):
                    return self.arrived.is_set()

            event = TimeoutThenArrival()
            stop = threading.Event()
            forwarded = threading.Event()
            requests, group_signals = [], []
            connection = mock.Mock(cancel_event=event)
            proc = mock.Mock(pid=321)

            def record_cancel(run_id):
                requests.append(run_id)

            def record_signal(pid, signum):
                group_signals.append((pid, signum))
                forwarded.set()

            with mock.patch.object(seat_sandbox, "request_cancel", record_cancel), \
                 mock.patch.object(seat_runner, "_signal_group", record_signal):
                watcher = seat_runner._cancel_watch(connection, "r-timeout", proc, stop)
                self.assertTrue(event.timed_out.wait(5), "watcher did not reach its bounded wait")
                event.set(signal.SIGTERM)
                self.assertTrue(forwarded.wait(5), "arrival after timeout was not forwarded")
                stop.set()
                event.release.set()
                watcher.join(5)
            self.assertFalse(watcher.is_alive(), "watcher did not stop")
            self.assertEqual(requests, ["r-timeout"])
            self.assertEqual(group_signals, [(321, signal.SIGTERM)])
        with self.subTest(aspect="the production watcher forwards queued signals then records disconnect"):
            # The queue retains the first signal for status, but every entry is a distinct watcher obligation.
            queued = seat_runner.CancelSignal()
            queued.set(signal.SIGTERM)
            queued.set(signal.SIGINT)
            queued.set(None)
            stop = threading.Event()
            disconnect_recorded = threading.Event()
            requests, group_signals = [], []
            connection = mock.Mock(cancel_event=queued)
            proc = mock.Mock(pid=654)

            def record_cancel(run_id):
                requests.append(run_id)
                if len(requests) == 3:
                    disconnect_recorded.set()

            def record_signal(pid, signum):
                group_signals.append((pid, signum))

            with mock.patch.object(seat_sandbox, "request_cancel", record_cancel), \
                 mock.patch.object(seat_runner, "_signal_group", record_signal):
                watcher = seat_runner._cancel_watch(connection, "r-queued", proc, stop)
                self.assertTrue(disconnect_recorded.wait(5), "disconnect was not recorded")
                stop.set()
                watcher.join(5)
            self.assertFalse(watcher.is_alive(), "watcher did not stop")
            self.assertEqual(queued.signal, signal.SIGTERM, "first signal still selects status")
            self.assertEqual(requests, ["r-queued", "r-queued", "r-queued"],
                             "both signals and the disconnect request cancellation")
            self.assertEqual(group_signals, [(654, signal.SIGTERM), (654, signal.SIGINT)],
                             "only the two queued signals reach the group, in FIFO order")
        with self.subTest(aspect="the first received signal sets the client status"):
            path = os.path.join(self.root, "first.txt")
            handler, state = self.cancel_handler(report_status="signal", child_path=path)
            self.benign_signals(signal.SIGINT, signal.SIGTERM)
            with self.server(handler):
                result = {}

                def send_two():
                    self.wait_text(state["log"])
                    time.sleep(0.2)
                    os.kill(os.getpid(), signal.SIGTERM)
                    time.sleep(0.05)
                    os.kill(os.getpid(), signal.SIGINT)

                thread, _stop = self.start_thread(lambda stop: send_two(), name="send-two")
                try:
                    result["status"] = self.call_request(seat_payload(mode="execute"))
                finally:
                    thread.join(30)
            self.assertEqual(result["status"], 128 + signal.SIGTERM)
            self.assertEqual(state["signals"], [signal.SIGTERM])
            self.assertEqual(state["cancel_frames"], [signal.SIGTERM],
                             f"two received signals produced {len(state['cancel_frames'])} cancel frames")
        with self.subTest(aspect="a TERM-ignoring child is killed inside the immediate deadline"):
            path = os.path.join(self.root, "deadline.txt")
            handler, state = self.cancel_handler(report_status="signal", child_path=path)
            self.benign_signals(signal.SIGTERM)
            with self.server(handler):
                result = {}

                def send_term():
                    self.wait_text(state["log"])
                    time.sleep(0.2)
                    result["sent"] = time.time()
                    os.kill(os.getpid(), signal.SIGTERM)

                thread, _stop = self.start_thread(lambda stop: send_term(), name="send-term")
                try:
                    result["status"] = self.call_request(seat_payload(mode="execute"))
                finally:
                    thread.join(30)
            elapsed = time.time() - result["sent"]
            self.assertEqual(result["status"], 128 + signal.SIGTERM)
            self.assertIn("kill", state["calls"], state["calls"])
            self.assertGreaterEqual(elapsed, 0.9)
            self.assertLess(elapsed, 5.0, "cancellation did not start its deadline immediately")
        with self.subTest(aspect="a foreign connection cannot cancel somebody else's run"):
            path = os.path.join(self.root, "foreign.txt")
            state = {"signals": []}
            child = {}

            def handler(conn):
                run_id = "r-00000000000%d" % (0 if "run" not in child else 1)
                conn.accept(run_id)
                if run_id != "r-000000000000":
                    time.sleep(0.5)
                    conn.finish({"run_id": run_id, "exit_code": 0, "status": 0, "verdict": "ok"})
                    return
                with open(os.path.join(self.root, "foreign.log"), "wb") as target:
                    proc = subprocess.Popen([PY, self.child_script(), path, "record"],
                                            stdin=subprocess.DEVNULL, stdout=target,
                                            stderr=subprocess.STDOUT, start_new_session=True)
                    self.track(proc)
                    child["proc"] = proc
                    child["run"] = True
                    self.wait_text(os.path.join(self.root, "foreign.log"))
                    state["signals"].append(conn.cancel_wait(2.0))
                    try:
                        os.killpg(proc.pid, signal.SIGKILL)
                    except OSError:
                        pass
                    proc.wait(10)
                conn.finish({"run_id": run_id, "exit_code": 137, "status": 137, "verdict": "error"})

            with self.server(handler):
                first = seat_runner.connect_runner(self.endpoint)
                fds = (os.open(os.devnull, os.O_RDONLY), os.open(os.devnull, os.O_WRONLY),
                       os.open(os.devnull, os.O_WRONLY))
                try:
                    seat_runner.send_frame(first, run_frame(seat_payload(mode="execute")), fds)
                    self.assertEqual(seat_runner.recv_frame(first)[0]["response"], "accepted")
                    self.wait_text(os.path.join(self.root, "foreign.log"))
                    foreign = seat_runner.connect_runner(self.endpoint)
                    try:
                        seat_runner.send_frame(foreign, run_frame(seat_payload(mode="refuse")))
                        self.assertEqual(seat_runner.recv_frame(foreign)[0]["response"], "accepted")
                        seat_runner.send_frame(foreign, {"v": 1, "request_id": uuid.uuid4().hex,
                                                         "verb": "cancel",
                                                         "payload": {"run_id": "r-000000000000",
                                                                     "signal": int(signal.SIGTERM)}})
                        reply = self.recv_or_fail(foreign, "a foreign cancel got no reply")
                    finally:
                        foreign.close()
                        seat_runner.close_fds(fds)
                    self.assertEqual(reply["response"], "refused")
                    self.assertIn("foreign", reply["payload"]["reason"])
                    while True:
                        reply, _ = seat_runner.recv_frame(first)
                        if reply["response"] == "finished":
                            break
                finally:
                    first.close()
            self.assertEqual(state["signals"], [None])
            self.assertFalse(os.path.exists(path) and open(path).read().strip())
        with self.subTest(aspect="only SIGINT, SIGTERM and SIGHUP are accepted as cancel signals"):
            calls = []

            def handler(conn):
                conn.accept("r-000000000000")
                calls.append(conn.cancel_wait(1.0))
                conn.finish({"run_id": "r-000000000000", "exit_code": 0, "status": 0, "verdict": "ok"})

            with self.server(handler):
                client = seat_runner.connect_runner(self.endpoint)
                try:
                    seat_runner.send_frame(client, run_frame(seat_payload(mode="refuse")))
                    self.assertEqual(seat_runner.recv_frame(client)[0]["response"], "accepted")
                    with self.assertRaises(seat_runner.AnjirError) as caught:
                        seat_runner.send_frame(client, {"v": 1, "request_id": uuid.uuid4().hex, "verb": "cancel",
                                                        "payload": {"run_id": "r-000000000000",
                                                                    "signal": int(signal.SIGQUIT)}})
                    self.assertIn("signal", str(caught.exception))
                    self.assertEqual(seat_runner.recv_frame(client)[0]["response"], "finished")
                finally:
                    client.close()
            self.assertEqual(calls, [None], "an unrestricted signal reached the run")
        with self.subTest(aspect="a cancel after the run ended is acknowledged"):
            calls = []
            reply_entered = threading.Event()
            release_reply = threading.Event()
            handler_woke = threading.Event()
            state = {}
            original_reply = seat_runner.Connection._reply

            def delay_cancel_reply(conn, response, payload):
                if response == "cancelled":
                    reply_entered.set()
                    release_reply.wait(5)
                return original_reply(conn, response, payload)

            def handler(conn):
                conn.accept("r-000000000000")
                conn.finish({"run_id": "r-000000000000", "exit_code": 0, "status": 0, "verdict": "ok"})
                calls.append(conn.cancel_wait(5.0))
                handler_woke.set()

            def release_after_observing_order(stop):
                self.assertTrue(reply_entered.wait(5), "the cancellation reader never attempted its reply")
                time.sleep(0.1)  # make the old set-event-before-reply ordering observable on every host
                state["handler_woke_before_ack"] = handler_woke.is_set()
                release_reply.set()

            with mock.patch.object(seat_runner.Connection, "_reply", delay_cancel_reply):
                with self.server(handler):
                    thread, _stop = self.start_thread(release_after_observing_order,
                                                      name="release-late-cancel-ack")
                    client = seat_runner.connect_runner(self.endpoint)
                    try:
                        seat_runner.send_frame(client, run_frame(seat_payload(mode="refuse")))
                        self.assertEqual(seat_runner.recv_frame(client)[0]["response"], "accepted")
                        self.assertEqual(seat_runner.recv_frame(client)[0]["response"], "finished")
                        seat_runner.send_frame(client, {"v": 1, "request_id": uuid.uuid4().hex, "verb": "cancel",
                                                        "payload": {"run_id": "r-000000000000",
                                                                    "signal": int(signal.SIGINT)}})
                        reply = self.recv_or_fail(client, "an accepted cancel was never acknowledged")
                    finally:
                        client.close()
                        thread.join(30)
            self.assertFalse(state.get("handler_woke_before_ack"),
                             "the handler returned before its accepted cancel was acknowledged")
            self.assertEqual(reply["response"], "cancelled")
            self.assertEqual(calls, [signal.SIGINT])


class DisconnectTest(RunnerTest):
    def test_disconnect(self):
        """Spec §3: a disconnect after acceptance cancels and drains; a broken caller stdout never decides."""
        with self.subTest(aspect="the client waits past readiness for the real finished status"):
            def handler(conn):
                conn.accept("r-000000000000")
                time.sleep(0.15)
                conn.finish({"run_id": "r-000000000000", "exit_code": 7, "status": 7, "verdict": "error"})

            with mock.patch.object(seat_runner, "READY_TIMEOUT", 0.05):
                with self.server(handler):
                    self.assertEqual(self.call_request(seat_payload(mode="execute")), 7)
        with self.subTest(aspect="disconnect after acceptance kills the run-owned group and drains"):
            path = os.path.join(self.root, "disc.txt")
            log = os.path.join(self.root, "disc.log")
            state = {"calls": [], "finish_error": None, "event_set": None}

            def handler(conn):
                conn.accept("r-000000000000")
                with open(log, "wb") as target:
                    child = subprocess.Popen([PY, self.child_script(), path, "record"],
                                             stdin=subprocess.DEVNULL, stdout=target,
                                             stderr=subprocess.STDOUT, start_new_session=True)
                    self.track(child)
                    self.wait_text(log)
                    state["calls"].append("running")
                    signum = conn.cancel_wait(10)
                    state["event_set"] = conn.cancel_event.is_set()
                    state["calls"].append(("cancel", signum))
                    try:
                        os.killpg(child.pid, signal.SIGKILL)
                    except OSError:
                        pass
                    child.wait(10)
                    state["calls"].append("drained")
                    try:
                        conn.finish({"run_id": "r-000000000000", "exit_code": 137, "status": 137,
                                     "verdict": "error"})
                    except OSError as error:
                        state["finish_error"] = error

            with self.server(handler):
                client = seat_runner.connect_runner(self.endpoint)
                fds = (os.open(os.devnull, os.O_RDONLY), os.open(os.devnull, os.O_WRONLY),
                       os.open(os.devnull, os.O_WRONLY))
                try:
                    seat_runner.send_frame(client, run_frame(seat_payload(mode="execute")), fds)
                    self.assertEqual(seat_runner.recv_frame(client)[0]["response"], "accepted")
                    self.wait_text(log)
                finally:
                    client.close()
                    seat_runner.close_fds(fds)
                deadline = time.time() + 10
                while time.time() < deadline and "drained" not in state["calls"]:
                    time.sleep(0.02)
            self.assertIn("drained", state["calls"])
            self.assertIn(("cancel", None), state["calls"], "disconnect must set cancellation, not a signal")
            self.assertTrue(state["event_set"], "connection loss must set the connection-bound cancel event")
            self.assertIsNotNone(state["finish_error"], "the drained run must observe the broken connection")
        with self.subTest(aspect="a server that drops the connection before finishing makes the client exit 2"):
            def handler(conn):
                conn.accept("r-000000000000")
                conn.diagnostic("about to drop")
                conn.sock.shutdown(socket.SHUT_RDWR)
                conn.sock.close()

            err = os.path.join(self.root, "dropped.err")
            with self.server(handler):
                with open(err, "wb") as stderr:
                    status = self.call_request(seat_payload(mode="execute"), stderr=stderr)
            self.assertEqual(status, 2, "a lost connection after acceptance must not look like success")
            with open(err, encoding="utf-8") as handle:
                self.assertIn("runner connection lost", handle.read())
        with self.subTest(aspect="a disconnect before acceptance never invokes the handler"):
            calls = []
            with self.server(lambda conn: calls.append(conn)):
                seat_runner.connect_runner(self.endpoint).close()
                time.sleep(0.5)
            self.assertEqual(calls, [])
        with self.subTest(aspect="a broken caller stdout does not change the command result"):
            state = {}

            def handler(conn):
                conn.accept("r-000000000000")
                conn.say("seat-run r-000000000000 start")
                state["broken_after_start"] = conn.stdout_broken
                with open(os.path.join(self.root, "broken.log"), "wb") as target:
                    child = subprocess.Popen([PY, "-c", "import sys; print('ran'); sys.exit(7)"],
                                             stdin=subprocess.DEVNULL, stdout=target, stderr=subprocess.STDOUT)
                    self.track(child)
                    child.wait(30)
                    state["child"] = child.returncode
                conn.say("seat-run r-000000000000 end exit=7")
                conn.finish({"run_id": "r-000000000000", "exit_code": 7, "status": 7, "verdict": "error"})

            read_fd, write_fd = os.pipe()
            os.close(read_fd)
            with self.server(handler):
                with open(os.devnull, "rb") as stdin, open(write_fd, "wb") as stdout:
                    status = self.call_request(seat_payload(mode="execute"), stdin=stdin, stdout=stdout)
            self.assertEqual(status, 7)
            self.assertEqual(state["child"], 7)
            self.assertTrue(state["broken_after_start"])
            with open(os.path.join(self.root, "broken.log"), encoding="utf-8") as handle:
                self.assertEqual(handle.read(), "ran\n")
        with self.subTest(aspect="one disconnect never stops a concurrent run"):
            results = {}

            def handler(conn):
                conn.accept("r-000000000000")
                if conn.request["payload"].get("override") == "slow":
                    time.sleep(0.5)
                    conn.finish({"run_id": "r-000000000000", "exit_code": 0, "status": 0, "verdict": "ok"})

            with self.server(handler):
                survivor, _stop = self.start_thread(
                    lambda stop: results.setdefault("status",
                                                    self.call_request(seat_payload(override="slow"))),
                    name="survivor")
                time.sleep(0.2)
                client = seat_runner.connect_runner(self.endpoint)
                fds = (os.open(os.devnull, os.O_RDONLY), os.open(os.devnull, os.O_WRONLY),
                       os.open(os.devnull, os.O_WRONLY))
                seat_runner.send_frame(client, run_frame(seat_payload(mode="execute")), fds)
                self.assertEqual(seat_runner.recv_frame(client)[0]["response"], "accepted")
                client.close()
                seat_runner.close_fds(fds)
                survivor.join(30)
            self.assertEqual(results.get("status"), 0)
        with self.subTest(aspect="EOF before acceptance is retained and finalizes a no-spawn row"):
            case = OrchestrationFixture("runTest")
            case.setUp()
            try:
                case.reset()
                case.state["run"] = False
                runner_log, active = [], []
                entered, proceed, done = threading.Event(), threading.Event(), threading.Event()
                case.patch(mock.patch.object(seat_runner, "_log", runner_log.append))

                def handler(conn):
                    active.append(conn)
                    entered.set()
                    try:
                        self.assertTrue(proceed.wait(10), "the client-close gate was not released")
                        seat_runner.handle_request(conn.request, conn.fds, conn.peer, conn)
                    finally:
                        done.set()

                with case.server(handler):
                    client = seat_runner.connect_runner(case.endpoint)
                    fds = (os.open(os.devnull, os.O_RDONLY), os.open(os.devnull, os.O_WRONLY),
                           os.open(os.devnull, os.O_WRONLY))
                    try:
                        seat_runner.send_frame(client, run_frame(case.payload()), fds)
                        self.assertTrue(entered.wait(10), "the server did not receive the execute request")
                    finally:
                        client.close()
                        seat_runner.close_fds(fds)
                    proceed.set()
                    self.assertTrue(done.wait(10), "the failed acceptance did not finalize")
                row = case.rows()[0]
                self.assertTrue(active[0].cancel_event.is_set(), "EOF before acceptance was lost")
                self.assertEqual((row["exit_code"], row["verdict"]), (125, "error"),
                                 "§3/§8 finalizes an accepted-write failure as no-spawn error")
                self.assertIsNotNone(row["ended_at"], "the committed row must be durably closed")
                self.assertNotIn("spawn", case.calls, "a lost client must not launch an unowned harness")
                self.assertFalse(any("handler failed" in line for line in runner_log), runner_log)
            finally:
                case.doCleanups()
                case.conn.close()
                case.tmp.cleanup()
        with self.subTest(aspect="EOF before acceptance is retained when the accepted frame is delivered"):
            case = OrchestrationFixture("runTest")
            case.setUp()
            try:
                case.reset()
                case.state["run"] = False
                runner_log = []
                reader_eof, release_reader = threading.Event(), threading.Event()
                watcher_cancelled, done = threading.Event(), threading.Event()
                case.patch(mock.patch.object(seat_runner, "_log", runner_log.append))
                real_recv_frame = seat_runner.recv_frame

                def recv_frame_observing_eof(*args, **kwargs):
                    try:
                        return real_recv_frame(*args, **kwargs)
                    except EOFError:
                        reader_eof.set()
                        release_reader.wait(10)
                        raise

                case.patch(mock.patch.object(seat_runner, "recv_frame", recv_frame_observing_eof))
                real_request_cancel = seat_sandbox.request_cancel

                def request_cancel(run_id):
                    real_request_cancel(run_id)
                    watcher_cancelled.set()

                case.patch(mock.patch.object(seat_sandbox, "request_cancel", request_cancel))

                def complete(*args):
                    self.assertTrue(watcher_cancelled.wait(10),
                                    "the normal cancellation watcher did not receive retained EOF")
                    return 0, True, []

                case.patch(mock.patch.object(seat_runner, "_complete", complete))

                def handler(conn):
                    try:
                        self.assertTrue(reader_eof.wait(10),
                                        "the reader did not observe EOF before acceptance")
                        release_reader.set()
                        deadline = time.time() + 10
                        while time.time() < deadline and not conn.cancel_event.is_set():
                            time.sleep(0.01)
                        self.assertTrue(conn.cancel_event.is_set(),
                                        "EOF observed before acceptance was not retained")
                        seat_runner.handle_request(conn.request, conn.fds, conn.peer, conn)
                    finally:
                        done.set()

                with case.server(handler):
                    client = seat_runner.connect_runner(case.endpoint)
                    fds = (os.open(os.devnull, os.O_RDONLY), os.open(os.devnull, os.O_WRONLY),
                           os.open(os.devnull, os.O_WRONLY))
                    try:
                        seat_runner.send_frame(client, run_frame(case.payload()), fds)
                        client.shutdown(socket.SHUT_WR)
                        accepted, received_fds = seat_runner.recv_frame(client)
                        seat_runner.close_fds(received_fds)
                        self.assertEqual(accepted["response"], "accepted")
                        while True:
                            finished, received_fds = seat_runner.recv_frame(client)
                            seat_runner.close_fds(received_fds)
                            if finished["response"] == "finished":
                                break
                            self.assertEqual(finished["response"], "diagnostic")
                        self.assertTrue(done.wait(10), "the accepted run did not complete")
                    finally:
                        client.close()
                        seat_runner.close_fds(fds)
                row = case.rows()[0]
                self.assertTrue(watcher_cancelled.is_set(), "the normal watcher did not request cancellation")
                self.assertIsNotNone(row["ended_at"], "the accepted run must end after completion")
                self.assertEqual(row["exit_code"], 0, "completion keeps the normal command status")
                self.assertIn("spawn", case.calls, "successful acceptance must follow the normal execution path")
                self.assertFalse(any("handler failed" in line for line in runner_log), runner_log)
            finally:
                release_reader.set()
                case.doCleanups()
                case.conn.close()
                case.tmp.cleanup()
        with self.subTest(aspect="a failed accepted-frame write leaves no active row or handler failure"):
            case = OrchestrationFixture("runTest")
            case.setUp()
            try:
                case.reset()
                case.state["run"] = False
                runner_log = []
                entered, proceed, done = threading.Event(), threading.Event(), threading.Event()
                case.patch(mock.patch.object(seat_runner, "_log", runner_log.append))

                def handler(conn):
                    entered.set()
                    try:
                        self.assertTrue(proceed.wait(10), "the acceptance gate was not released")
                        seat_runner.handle_request(conn.request, conn.fds, conn.peer, conn)
                    finally:
                        done.set()

                with case.server(handler):
                    client = seat_runner.connect_runner(case.endpoint)
                    fds = (os.open(os.devnull, os.O_RDONLY), os.open(os.devnull, os.O_WRONLY),
                           os.open(os.devnull, os.O_WRONLY))
                    try:
                        seat_runner.send_frame(client, run_frame(case.payload()), fds)
                        self.assertTrue(entered.wait(10), "the server did not receive the execute request")
                    finally:
                        client.close()
                        seat_runner.close_fds(fds)
                    proceed.set()
                    self.assertTrue(done.wait(10), "the accepted-frame failure did not return")
                row = case.rows()[0]
                self.assertEqual((row["exit_code"], row["verdict"]), (125, "error"))
                self.assertIsNotNone(row["ended_at"], "the failed accepted frame must close the row")
                self.assertNotIn("spawn", case.calls, "the failed acceptance must not spawn")
                self.assertFalse(any("handler failed" in line for line in runner_log), runner_log)
            finally:
                case.doCleanups()
                case.conn.close()
                case.tmp.cleanup()
        with self.subTest(aspect="a disconnected client cannot leave an accepted row open"):
            case = OrchestrationFixture("runTest")
            case.setUp()
            try:
                case.reset()
                case.state["ingest"] = ["reporting-warning"]
                runner_log = []
                active = []
                case.patch(mock.patch.object(seat_runner, "_log", runner_log.append))

                def complete_after_disconnect(**kwargs):
                    deadline = time.time() + 10
                    while time.time() < deadline and not active[0].cancel_event.is_set():
                        time.sleep(0.01)
                    self.assertTrue(active[0].cancel_event.is_set(), "disconnect did not cancel the active run")
                    return case.fake_complete_mac(**kwargs)

                case.patch(mock.patch.object(seat_sandbox, "complete_mac", complete_after_disconnect))

                def handler(conn):
                    active.append(conn)
                    seat_runner.handle_request(conn.request, conn.fds, conn.peer, conn)

                with self.server(handler):
                    client = seat_runner.connect_runner(self.endpoint)
                    fds = (os.open(os.devnull, os.O_RDONLY), os.open(os.devnull, os.O_WRONLY),
                           os.open(os.devnull, os.O_WRONLY))
                    try:
                        frame = run_frame(case.payload())
                        seat_runner.send_frame(client, frame, fds)
                        accepted, received_fds = seat_runner.recv_frame(client)
                        seat_runner.close_fds(received_fds)
                        self.assertEqual(accepted["response"], "accepted")
                        case.state["run_id"] = accepted["payload"]["run_id"]
                    finally:
                        client.close()
                        seat_runner.close_fds(fds)
                    deadline = time.time() + 10
                    while time.time() < deadline:
                        row = case.ledger_row(case.state.get("run_id"))
                        if row is not None and row["ended_at"] is not None:
                            break
                        time.sleep(0.02)
                row = case.ledger_row(case.state.get("run_id"))
                self.assertIsNotNone(row["ended_at"], "a disconnected accepted run must still close")
                self.assertEqual((row["exit_code"], row["verdict"]), (0, "ok"),
                                 "a signal-less disconnect preserves the command's raw status rule")
                self.assertFalse(any("handler failed" in line for line in runner_log), runner_log)
            finally:
                case.doCleanups()
                case.conn.close()
                case.tmp.cleanup()
        with self.subTest(aspect="disconnect during a run: ordered lifecycle, cancellation, no ended row"):
            # The connection-bound cancel is the only signal a disconnect may produce, and the run still
            # drains. The row's ended_at may only be written by the final close, after the drain, and the
            # cancellation timestamp must exist before completion is attempted (spec §8's bound).
            case = OrchestrationFixture("runTest")
            case.setUp()
            try:
                case.reset()
                case.state["run"] = True

                def complete_then_disconnect(**kwargs):
                    # The watcher records the cancellation timestamp as soon as the connection-bound event is
                    # set, so wait for that effect (bounded) instead of racing the scheduler.
                    case.calls.append("complete_mac")
                    deadline = time.time() + 10
                    while time.time() < deadline and seat_sandbox._cancel_requested(kwargs["run_id"]) is None:
                        time.sleep(0.01)
                    self.assertIsNotNone(seat_sandbox._cancel_requested(kwargs["run_id"]),
                                         "a disconnect must record the cancellation bound before completion")
                    kwargs["leader"].wait(30)
                    return True

                payload = case.payload()
                frame = {"v": 1, "request_id": uuid.uuid4().hex, "verb": "run", "payload": payload}
                with mock.patch.object(seat_sandbox, "complete_mac", complete_then_disconnect):
                    conn = FakeConnection(frame)

                    def run_request():
                        peer = (os.getpid(), os.getuid(), seat_runner._start_epoch(os.getpid()))
                        seat_runner.handle_request(frame, (), peer, conn)

                    worker, _w = self.start_thread(lambda stop: run_request(), name="request")
                    deadline = time.time() + 10
                    while time.time() < deadline and "spawn" not in case.calls:
                        time.sleep(0.02)
                    self.assertIn("spawn", case.calls, "the fixture run never started")
                    conn.cancel_event.set(None)  # exactly what a disconnect after acceptance does
                    worker.join(60)
                    self.assertFalse(worker.is_alive(), "the run did not drain after the disconnect")
                    self.assertTrue(conn.cancel_event.is_set(),
                                    "a disconnect must set the connection-bound cancel event")
                    self.assertEqual(list(dict.fromkeys(case.calls)),
                                     ["register_database", "provision_grants", "self_test", "spawn",
                                      "complete_mac", "marker_probe", "ingest_mac", "finish"],
                                     "a disconnect must not skip completion, marker, ingestion or the close")
                    row = case.ledger_row(conn.run_id)
                    self.assertIsNotNone(row["ended_at"], "a drained disconnect still closes its row")
                    self.assertEqual(row["kind"], "seat")
                    self.assertEqual(conn.frames[0][0], "accepted")
                    self.assertEqual(conn.frames[-1][0], "finished")
            finally:
                case.doCleanups()
                case.conn.close()
                case.tmp.cleanup()
        with self.subTest(aspect="an unreachable runner is an error, never a local spawn"):
            marker = os.path.join(self.root, "local-spawn")
            payload = seat_payload(mode="execute",
                                   argv=[PY, "-c", f"open({marker!r}, 'w').close()"])
            err = os.path.join(self.root, "unreachable.err")
            with open(err, "wb") as stderr:
                status = self.call_request(payload, stderr=stderr,
                                           endpoint=self.fixture_endpoint("norunner"))
            self.assertEqual(status, 2)
            with open(err, encoding="utf-8") as handle:
                self.assertIn("unreachable", handle.read())
            self.assertFalse(os.path.exists(marker), "the client spawned the command locally")
        with self.subTest(aspect="stopping the server removes its socket and record"):
            stop = threading.Event()
            endpoint = self.fixture_endpoint("stopsock")
            before = open_fds()
            thread, stop = self.start_thread(
                lambda stop: seat_runner.serve(endpoint, lambda conn: None, stop), name="stop-serve")
            deadline = time.time() + 5
            while time.time() < deadline and not os.path.exists(seat_runner.runner_record_path(endpoint)):
                time.sleep(0.02)
            self.assertTrue(os.path.exists(endpoint))
            stop.set()
            thread.join(30)
            self.assertFalse(os.path.exists(endpoint))
            self.assertFalse(os.path.exists(seat_runner.runner_record_path(endpoint)))
            self.assertEqual(wait_fds(before), before, "serve leaked a descriptor")



# =========================================================================================================
# PX8 Task 8 (R2, R3, R4, R8, R9, R10, R12, R16; AC2, AC3, AC7): validated launch and host orchestration.
# Every backend, completion, marker, ingestion and spawn edge below is a double; the only real processes are
# fixture git repos and a tracked fixture child that stands in for the harness inside the run's own process
# group. No test starts sandbox-exec, bwrap, strace, the real daemon or the production endpoint, and every
# area/profile/control/ledger/log path is below this test's owned TMPDIR.
# =========================================================================================================
GIT_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@t",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@t",
}
# The fixture child that stands in for the harness inside the run's process group. It is never the backend
# argv: no unit test starts a real sandbox backend or the real daemon.
FIXTURE_CHILD = """
import os, sys
with open(os.environ["PX8_SENTINEL"], "a", encoding="utf-8") as handle:
    handle.write("fixture harness ran\\n")
sys.stdout.write("OK\\n")
sys.stdout.flush()
sys.exit(0)
"""


class FakeProc:
    """A spawn double with the small Popen surface orchestration touches (no real process)."""

    def __init__(self, pid=424242, code=0):
        self.pid = pid
        self.returncode = code

    def poll(self):
        return self.returncode

    def wait(self, timeout=None):
        return self.returncode


class FakeConnection:
    """The `Connection` surface `handle_request` uses, recording every response frame in order."""

    def __init__(self, request):
        self.request = request
        self.frames = []
        self.said = []
        self.fds = ()
        self.stdin = None
        self.stdout = None
        self.stderr = None
        self.run_id = None
        self.accepted = False
        self.finished = False
        self.stdout_broken = False
        self.cancel_event = seat_runner.CancelSignal()
        self.cancel_frames = []

    def accept(self, run_id):
        self.run_id, self.accepted = run_id, True
        self.frames.append(("accepted", {"run_id": run_id}))

    def diagnostic(self, text):
        self.frames.append(("diagnostic", {"text": str(text)}))

    def refuse(self, reason, *, run_id=None, status=2, lines=None):
        self.finished = True
        payload = {"reason": str(reason), "status": int(status)}
        if run_id is not None:
            payload["run_id"] = run_id
        if lines is not None:
            payload["lines"] = list(lines)
        self.frames.append(("refused", payload))

    def finish(self, payload):
        self.finished = True
        self.frames.append(("finished", dict(payload)))

    def say(self, text):
        self.said.append(str(text))
        return True

    def cancel_wait(self, timeout=None):
        return self.cancel_event.wait(timeout)

    @property
    def kinds(self):
        return [kind for kind, _ in self.frames]


class OrchestrationFixture(RunnerTest):
    """A fixture git project, operator tree, brief store, custom ledger and a double for every named edge.

    It carries no test method of its own: the three Task-8 carriers subclass it, and `test_disconnect` builds one
    directly to assert the ordered lifecycle of a run that loses its connection.
    """

    def setUp(self):
        super().setUp()
        self.platform = "darwin"
        self.calls = []
        self.spawns = []
        self.backend_argv = []
        self.sentinel = os.path.join(self.root, "harness-sentinel")
        self.repo = os.path.join(self.root, "repo")
        os.makedirs(self.repo)
        self.git_env = {**os.environ, **GIT_ENV}
        self.git(self.repo, "init", "-q")
        self.write(os.path.join(self.repo, ".anjir", "project.toml"), 'schema=1\nid="px8proj"\n')
        self.git(self.repo, "add", "-A")
        self.git(self.repo, "commit", "-q", "-m", "root")
        self.project = "px8proj"
        self.slice = "px8"
        self.ops = os.path.join(self.repo, ".devrun", self.slice)
        self.briefs = os.path.join(self.ops, "briefs")
        os.makedirs(self.briefs)
        self.ledger_dir = os.path.join(self.root, "ledger")
        os.makedirs(self.ledger_dir)
        self.ledger = os.path.join(self.ledger_dir, "state.db")
        self.brief_bytes = ("# Task brief\n\n## Scope and writable root\n\n"
                            f"writable-root: {self.repo}\n").encode()
        self.brief = os.path.join(self.briefs, "seat.md")
        with open(self.brief, "wb") as handle:
            handle.write(self.brief_bytes)
        self.sha = __import__("hashlib").sha256(self.brief_bytes).hexdigest()
        self.roots = seat_sandbox.RuntimeRoots(
            area_root=os.path.join(self.root, "run", "anjir"),
            control_root=os.path.join(self.root, "run", "anjir-ctl"),
            profile_root=os.path.join(self.root, "run", "anjir"))
        self.home = os.path.join(self.root, "anjirhome")
        os.makedirs(self.home, mode=0o700, exist_ok=True)
        self.state = self.default_state()
        self._log_serial = 0
        seed_fixture_policy(self.ledger)  # ROSTER R7: the fixture seat `developer` is a selected, permitted seat
        # PF R5: the runner evaluates PF for every execute request, so the product `capacity.sh` is replaced by
        # the fixture reader (no network, no credentials).
        self.capacity = os.path.join(self.root, "capacity.sh")
        self.write(self.capacity, pf_helpers._CAPACITY_FIXTURE)
        os.chmod(self.capacity, 0o755)
        self.patch(mock.patch.object(preflight, "CAPACITY_SCRIPT", __import__("pathlib").Path(self.capacity)))
        self._patch_all()

    # -- fixture plumbing -------------------------------------------------------------------------------
    def default_state(self):
        return {"self_test": "pass", "complete": True, "marker": "marker-seen", "ingest": [],
                "leader": None, "run": True}

    def reset(self):
        """A clean ledger, a clean brief store and clean double state, so each subtest's rows are exact."""
        self.platform = "darwin"
        self.calls.clear()
        self.spawns.clear()
        self.backend_argv.clear()
        self.sleeps.clear()
        self._clock_value = [1000.0]
        self.state = self.default_state()
        shutil.rmtree(self.ledger_dir, ignore_errors=True)
        os.makedirs(self.ledger_dir, mode=0o700, exist_ok=True)
        seed_fixture_policy(self.ledger)  # ROSTER R7: the fixture seat `developer` is a selected, permitted seat
        for name in os.listdir(self.briefs):
            os.unlink(os.path.join(self.briefs, name))
        with open(self.brief, "wb") as handle:
            handle.write(self.brief_bytes)
        for name in (".devrun/px8/alias",):
            path = os.path.join(self.repo, name)
            if os.path.islink(path):
                os.unlink(path)
        try:
            os.unlink(self.sentinel)
        except FileNotFoundError:
            pass

    def git(self, path, *args):
        subprocess.run(["git", "-C", path, *args], check=True, capture_output=True, text=True,
                       timeout=20, env=self.git_env)

    @staticmethod
    def write(path, text):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(text)

    def patch(self, patcher):
        """Start one patcher and register its stop. Receivers and names stay literal at every call site."""
        patcher.start()
        self.addCleanup(patcher.stop)
        return patcher

    def _patch_all(self):
        """Every backend, completion, marker, ingestion, spawn, clock and home edge, as literal patch targets."""
        self._real_backend_argv = seat_runner._backend_argv
        self.patch(mock.patch.object(seat_sandbox, "runtime_roots", lambda platform: self.roots))
        self.patch(mock.patch.object(seat_sandbox, "provision_grants", self.fake_provision))
        self.patch(mock.patch.object(seat_sandbox, "self_test", self.fake_self_test))
        self.patch(mock.patch.object(seat_sandbox, "vps_capabilities", self.fake_capabilities))
        self.patch(mock.patch.object(seat_sandbox, "complete_mac", self.fake_complete_mac))
        self._real_complete_vps = seat_sandbox.complete_vps
        self.patch(mock.patch.object(seat_sandbox, "complete_vps", self.fake_complete_vps))
        self.patch(mock.patch.object(seat_sandbox, "marker_probe", self.fake_marker_probe))
        self.patch(mock.patch.object(seat_sandbox, "load_native_helper",
                                     lambda path: (lambda pid, allow, deny: 0)))
        self._real_status = seat_sandbox.claude_deployment_ready
        self.patch(mock.patch.object(seat_sandbox, "claude_deployment_ready", self.fake_status))
        self.patch(mock.patch.object(seat_reports, "register_database", self.fake_register))
        self.patch(mock.patch.object(seat_reports, "ingest_mac", self.fake_ingest_mac))
        self.patch(mock.patch.object(seat_reports, "ingest_trace", self.fake_ingest_trace))
        self.patch(mock.patch.object(seat_runner, "_backend_argv", self.fake_backend_argv))
        self.patch(mock.patch.object(seat_runner, "_spawn", self.fake_spawn))
        self.patch(mock.patch.object(seat_runner, "_platform", lambda: self.platform))
        self.patch(mock.patch.object(seat_runner, "_home", lambda: self.home))
        self.patch(mock.patch.object(seat_runner, "_anjir_home", lambda: self.home))
        self.patch(mock.patch.object(seat_runner, "_now", lambda: 1000.0))
        # An injected clock and sleep (spec §8's drain bound is a *bound*, not a wall-clock wait): the fixture
        # clock advances one second per read, so the 2 s / 10 s drain is asserted without a real 10 s pause.
        self._clock_value = [1000.0]
        self.patch(mock.patch.object(seat_runner, "_clock", self.fake_clock))
        self.sleeps = []
        self.patch(mock.patch.object(seat_runner, "_sleep", self.sleeps.append))
        self._real_close_run = seat_runner._close_run
        self.patch(mock.patch.object(seat_runner, "_close_run", self.fake_close_run))

    # -- doubles ----------------------------------------------------------------------------------------
    def fake_clock(self):
        self._clock_value[0] += 1.0
        return self._clock_value[0]

    def fake_provision(self, expanded):
        self.calls.append("provision_grants")
        return []

    def fake_status(self, anjir_home, policy=None):
        """Double the VPS Claude deployment status read, recording it so the pinned order is observable."""
        self.calls.append("claude_deployment_ready")
        return self._real_status(anjir_home, policy)

    def fake_capabilities(self):
        self.calls.append("vps_capabilities")
        return list(seat_sandbox.TRACE_SYSCALLS)

    def fake_register(self, anjir_home, db_path):
        self.calls.append("register_database")
        return [db_path]

    def fake_self_test(self, expanded, backend, run_id, python):
        """Double the self-test, creating the two control files the real one creates (spec §8)."""
        self.calls.append("self_test")
        if self.state["self_test"] == "pass":
            control = seat_sandbox.control_path(expanded, run_id)
            os.makedirs(expanded["control_dir"], mode=0o700, exist_ok=True)
            for path in (control, control + ".no"):
                with open(path, "w", encoding="utf-8") as handle:
                    handle.write("")
                os.chmod(path, 0o600)
        return {"result": self.state["self_test"], "detail": {"run_id": run_id}, "recorder_observed": None}

    def ledger_row(self, run_id, ledger=None):
        ledger = ledger or getattr(self, "active_ledger", None) or self.ledger
        if not os.path.exists(ledger) or run_id is None:
            return None
        conn = sqlite3.connect(f"file:{ledger}?mode=ro", uri=True, timeout=5)
        conn.row_factory = sqlite3.Row
        try:
            row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (run_id,)).fetchone()
            return None if row is None else dict(row)
        finally:
            conn.close()

    def fake_complete_mac(self, *, leader, run_id, started_at, group, allow, deny, member):
        self.calls.append("complete_mac")
        row = self.ledger_row(run_id)
        self.assertIsNotNone(row, "the row must exist before completion is attempted")
        self.assertIsNone(row["ended_at"], "ended_at must follow completion, not precede it")
        self.state["leader"] = getattr(leader, "pid", None)
        leader.wait(30)  # the fixture child group really ends before completion is claimed
        return self.state["complete"]

    def fake_complete_vps(self, *, backend, trace_path, argv, cancelled_at):
        self.calls.append("complete_vps")
        self.state["vps_argv"] = list(argv)
        row = self.ledger_row(self.state.get("run_id"))
        if row is not None:
            self.assertIsNone(row["ended_at"], "ended_at must follow completion, not precede it")
        backend.wait(30)
        return {"complete": self.state["complete"], "exit_code": 0, "leader_pid": 11, "diagnostics": []}

    def fake_marker_probe(self, expanded, backend, run_id, python, trace_path=None, observe=None):
        self.calls.append("marker_probe")
        self.state["current_run_id"] = run_id
        row = self.ledger_row(run_id)
        self.assertIsNotNone(row, "the row must exist before the marker probe")
        self.assertIsNone(row["ended_at"], "ended_at must follow the marker probe, not precede it")
        if observe is not None:
            self.state["observation"] = observe({"run_id": run_id, "control": "x", "trace_path": None,
                                                 "profile": None, "argv": []})
        return {"result": self.state["marker"], "marker_seen": self.state["marker"] == "marker-seen",
                "diagnostics": [], "target": "x", "trace_path": trace_path, "profile": None, "argv": []}

    def fake_ingest_mac(self, conn, source):
        """Double the Mac ingestion; a `marker-seen:` warning names the run under test, as the real one does."""
        self.calls.append("ingest_mac")
        return [text.replace("{run_id}", str(self.state.get("current_run_id")))
                for text in self.state["ingest"]]

    def fake_ingest_trace(self, conn, run):
        self.calls.append("ingest_trace")
        return list(self.state["ingest"])

    def fake_close_run(self, conn, run_id, ended, exit_code, verdict, line, marker):
        self.calls.append("finish")
        row = self.ledger_row(run_id)
        self.assertIsNotNone(row, "the row must exist before it can end")
        self.assertIsNone(row["ended_at"], "the row may end only once, in the final close")
        return self._real_close_run(conn, run_id, ended, exit_code, verdict, line, marker)

    def fake_backend_argv(self, expanded, backend, run_id, argv, project, capabilities=None):
        """Record the real backend shape, then return only the fixture harness argv for spawn."""
        compiled, profile = self._real_backend_argv(expanded, backend, run_id, argv, project, capabilities)
        self.backend_argv.append(compiled)
        return list(argv), profile

    def fake_spawn(self, argv, **kwargs):
        """Start only the fixture harness argv; backend shape is recorded by `fake_backend_argv`."""
        self.calls.append("spawn")
        self.spawns.append({"argv": list(argv), "kwargs": dict(kwargs)})
        if not self.state["run"]:
            return FakeProc()
        proc = subprocess.Popen([PY, "-c", FIXTURE_CHILD], stdin=kwargs.get("stdin"),
                                stdout=kwargs.get("stdout"), stderr=kwargs.get("stderr"),
                                env=kwargs.get("env"), cwd=kwargs.get("cwd"), start_new_session=True)
        self.track(proc)
        return proc

    # -- payloads and requests --------------------------------------------------------------------------
    def pf_inputs(self, model, phase="develop", repo=None, project=None):
        """PF R2's three raw inputs: the fixture root's HEAD, `0pct` and the basis PF requires for this launch
        (`first-of-kind`, or the first ended executed run of the same project/model/phase)."""
        # A cwd that is not a git root (the hard-refusal carriers) has no HEAD; the request is refused before PF.
        head = subprocess.run(["git", "-C", repo or self.repo, "rev-parse", "HEAD"],
                              capture_output=True, text=True, timeout=20, env=self.git_env).stdout.strip() \
            or "0" * 40
        basis = "first-of-kind"
        if os.path.exists(self.ledger):
            conn = sqlite3.connect(self.ledger)
            try:
                found = conn.execute(
                    "SELECT id FROM seat_runs WHERE (kind IS NULL OR kind='seat') AND ended_at IS NOT NULL "
                    "AND project_id=? AND model=? AND phase=? ORDER BY started_at, id LIMIT 1",
                    (project or self.project, model, phase)).fetchone()
            finally:
                conn.close()
            basis = found[0] if found else basis
        return {"head": [head], "estimate": ["0pct"], "basis": [basis]}

    def payload(self, **over):
        """An execute request. COMPETENCE R6: a `develop` request carries the fixture labels unless the test
        passes `unlabelled=True` (it then sends none, as a CLI without the flags would)."""
        self._log_serial += 1
        unlabelled = over.pop("unlabelled", False)
        model = over.get("model", PF_MODEL)
        payload = seat_payload(
            mode="execute", slice=self.slice, phase="develop", seat="developer", model=model,
            argv=["claude", "-p", "--model", model, "--permission-mode", "acceptEdits"], cwd=self.repo,
            project_id=self.project, db_path=self.ledger,
            log=os.path.join(self.ops, f"run-{self._log_serial}.log"), brief_path=self.brief,
            brief_sha256=self.sha, env={"PX8_SENTINEL": self.sentinel}, env_names=[],
            override=None, harness_ref=None, resume_run=None, guard_rules=[],
            pf_inputs=self.pf_inputs(model, over.get("phase", "develop"), over.get("cwd"), over.get("project_id")))
        if not unlabelled and over.get("phase", "develop") == "develop":
            payload["competence"] = dict(FIXTURE_LABELS)
        payload.update(over)
        if payload.get("mode") == "execute":
            payload.pop("refusal_reason", None)
        return payload

    def call(self, payload):
        self.active_ledger = payload.get("db_path")
        frame = {"v": 1, "request_id": uuid.uuid4().hex, "verb": "run", "payload": payload}
        conn = FakeConnection(frame)
        self.state["run_id"] = None
        peer = (os.getpid(), os.getuid(), seat_runner._start_epoch(os.getpid()))
        seat_runner.handle_request(frame, (), peer, conn)
        return conn

    def rows(self, ledger=None):
        """The fixture ledger's rows, or [] when that path is not a readable seat ledger."""
        ledger = ledger or self.ledger
        if not os.path.exists(ledger) or not os.path.isfile(ledger):
            return []
        try:
            conn = sqlite3.connect(f"file:{ledger}?mode=ro", uri=True, timeout=5)
        except sqlite3.Error:
            return []
        conn.row_factory = sqlite3.Row
        try:
            return [dict(row) for row in conn.execute("SELECT * FROM seat_runs ORDER BY started_at, id")]
        except sqlite3.Error:
            return []
        finally:
            conn.close()

    def sentinel_text(self):
        try:
            with open(self.sentinel, encoding="utf-8") as handle:
                return handle.read()
        except FileNotFoundError:
            return ""

    def refused(self, payload, needle, *, rows=1):
        """Call one request; assert a refused frame naming `needle`, no spawn and `rows` new refusal rows.

        A storage refusal cannot be recorded anywhere, so its row count is always compared against the
        fixture's own good ledger, never the rejected path.
        """
        before = len(self.rows())
        self.calls.clear()
        sentinel = self.sentinel_text()
        conn = self.call(payload)
        self.assertEqual(conn.frames[0][0], "refused", conn.frames)
        self.assertIn(needle, conn.frames[0][1]["reason"])
        self.assertNotIn("spawn", self.calls, "a refused request must never spawn the harness")
        self.assertEqual(self.sentinel_text(), sentinel, "a refused request ran the harness")
        after = self.rows()
        self.assertEqual(len(after), before + rows, [row["id"] for row in after])
        if rows:
            row = self.ledger_row(conn.frames[0][1].get("run_id"), self.ledger)
            self.assertIsNotNone(row, "the refusal frame must name the stored row")
            self.assertEqual(row["kind"], "refusal", row)
            self.assertIsNotNone(row["ended_at"], "a refusal row ends immediately")
            self.assertIn(needle, row["refusal_reason"])
        else:
            self.assertNotIn("run_id", conn.frames[0][1])
        return conn


class OrchestrationTest(OrchestrationFixture):
    """Base for the Task-8 carriers (no test method here, so discovery counts only the three named ones)."""


class PfInputsRequiredTest(OrchestrationTest):
    def test_execute_request_without_pf_inputs_is_refused(self):
        """PF decision point 3 (F-M1): an execute request without `pf_inputs` fails closed, never skips PF."""
        payload = self.payload()
        del payload["pf_inputs"]
        self.refused(payload, "pf_inputs is required for an execute request")
        self.assertEqual([row for row in self.rows() if row["kind"] in (None, "seat")], [],
                         "a request without pf_inputs left an executed row")
        self.assertEqual(self.spawns, [], "a request without pf_inputs spawned the harness")
        # The control: the same request with its PF inputs is authorized and runs.
        started = self.call(self.payload())
        self.assertEqual((started.frames[0][0], started.frames[-1][0]), ("accepted", "finished"), started.frames)
        self.assertEqual(len(self.spawns), 1)


class PfSkippedLaunchTest(OrchestrationTest):
    """F-M2: a launch whose PF was not evaluated never inserts an executed row. F-M4/PX8 §14: a refused
    launch keeps its run area, and a refusal row committed after `allocate_area` names it in `run_area`;
    a refusal before or at a failed allocation (a run-id collision) names no area and leaves the
    pre-existing directory and its contents as they were."""

    NEW_REASON = ("pf: not evaluated: a guard that fired at the PF precheck no longer fires; launch again")

    def inject_first_pass(self):
        """The race: a concurrent launch inserts an executed first-pass row while this launch's self-test runs."""
        def racing_self_test(expanded, backend, run_id, python):
            conn = db.connect(self.ledger)
            try:
                seat_runs.start(conn, self.slice, "first-pass", "developer", "other/first-pass-model",
                                self.project, "claude", self.repo, os.path.join(self.root, "race.log"),
                                999.0, run_id="r-racing-first")
            finally:
                conn.close()
            return self.fake_self_test(expanded, backend, run_id, python)
        return mock.patch.object(seat_sandbox, "self_test", racing_self_test)

    def area_of(self, run_id):
        return seat_sandbox.area_path(self.project, run_id, self.platform)

    def test_guard_gone_at_insertion_refuses_without_spawn(self):
        payload = self.payload(phase="qa")
        payload["pf_inputs"] = {"head": ["deadbeef"], "estimate": ["999pct"], "basis": ["r-000000000000"]}
        with self.inject_first_pass():
            conn = self.call(payload)
        self.assertEqual([frame[0] for frame in conn.frames], ["refused"], conn.frames)
        self.assertEqual(conn.frames[0][1]["reason"], self.NEW_REASON)
        self.assertEqual(conn.frames[0][1]["status"], 2)
        self.assertNotIn("spawn", self.calls)
        self.assertEqual(self.spawns, [])
        rows = [row for row in self.rows() if row["id"] != "r-racing-first"]
        self.assertEqual([row["kind"] for row in rows], ["refusal"], rows)
        self.assertEqual(rows[0]["id"], conn.frames[0][1]["run_id"])
        self.assertEqual(rows[0]["refusal_reason"], self.NEW_REASON)
        self.assertEqual([row for row in self.rows() if row["kind"] == "seat" and row["pf_json"] is None
                          and row["id"] != "r-racing-first"], [])
        self.assertEqual([row["id"] for row in self.rows() if row["kind"] in (None, "seat")
                          and row["id"] != "r-racing-first"], [], "an executed seat row was inserted")
        self.assertFalse(os.path.exists(payload["log"]), "the log is removed as on a guard refusal")
        # PX8 §14: the row names the area and the directory is kept for the PM's Trash move.
        self.assertEqual(rows[0]["run_area"], os.path.realpath(self.area_of(rows[0]["id"])))
        self.assertTrue(os.path.isdir(rows[0]["run_area"]))

    def test_guard_still_firing_at_insertion_keeps_its_refusal(self):
        payload = self.payload(phase="qa")
        conn = self.call(payload)
        self.assertEqual([frame[0] for frame in conn.frames], ["refused"], conn.frames)
        reason = conn.frames[0][1]["reason"]
        self.assertTrue(reason.startswith("no-first-pass: "), reason)
        self.assertNotIn("not evaluated", reason)
        self.assertNotIn("spawn", self.calls)
        rows = self.rows()
        self.assertEqual([(row["kind"], row["refusal_reason"]) for row in rows], [("refusal", reason)])
        self.assertEqual(rows[0]["run_area"], os.path.realpath(self.area_of(rows[0]["id"])))
        self.assertTrue(os.path.isdir(rows[0]["run_area"]), "the guard-refused launch's run area was removed")
        self.assertFalse(os.path.exists(payload["log"]))

    def assert_refusal_named_and_kept(self, conn, reason_part):
        self.assertEqual([frame[0] for frame in conn.frames], ["refused"], conn.frames)
        self.assertIn(reason_part, conn.frames[0][1]["reason"])
        self.assertEqual(self.spawns, [])
        rows = self.rows()
        self.assertEqual([row["kind"] for row in rows], ["refusal"], rows)
        self.assertEqual(rows[0]["id"], conn.frames[0][1]["run_id"])
        self.assertEqual(rows[0]["run_area"], os.path.realpath(self.area_of(rows[0]["id"])))
        self.assertTrue(os.path.isdir(rows[0]["run_area"]), "the refused launch's run area was removed")

    def test_insertion_connect_failure_leaves_no_log_or_descriptor(self):
        """F-S5 S2: the insertion `db.connect` comes before the O_EXCL log open, so a failure there is the
        same named refusal row and leaves neither a leaked descriptor nor an empty log file."""
        real_connect = seat_runner.db.connect

        def connect(path, *args, **kwargs):
            if sys._getframe(1).f_code.co_name == "_execute":
                raise seat_runner.AnjirError("insertion connect failed", 2)
            return real_connect(path, *args, **kwargs)

        payload = self.payload()
        before = set(os.listdir(FD_DIR))
        with mock.patch.object(seat_runner.db, "connect", connect):
            conn = self.call(payload)
        self.assert_refusal_named_and_kept(conn, "insertion connect failed")
        self.assertFalse(os.path.exists(payload["log"]), "an empty log file was left behind")
        self.assertEqual(set(os.listdir(FD_DIR)) - before, set(), "a descriptor leaked")

    def test_setup_refusals_after_the_allocation_name_and_keep_the_area(self):
        """F-M4: every `AnjirError`/`SandboxRefusal` raised after `allocate_area` is turned into a refusal row
        by `handle_request`; that row names the area and the area is kept (PX8 §14)."""
        with self.subTest(aspect="a failed self-test"):
            self.reset()
            self.state["self_test"] = "fail"
            self.assert_refusal_named_and_kept(self.call(self.payload()), "sandbox-unavailable")
            self.assertEqual(self.rows()[0]["self_test"], "fail")
        with self.subTest(aspect="provision_grants"):
            self.reset()
            def provision(expanded):
                raise seat_runner.AnjirError("grant /x is not a real directory", 2)
            with mock.patch.object(seat_sandbox, "provision_grants", provision):
                self.assert_refusal_named_and_kept(self.call(self.payload()), "grant /x")
        with self.subTest(aspect="vps_capabilities"):
            self.reset()
            self.platform = "linux"
            def capabilities():
                raise seat_runner.AnjirError("sandbox-unavailable: strace does not recognize the required native call", 2)
            with mock.patch.object(seat_sandbox, "vps_capabilities", capabilities):
                self.assert_refusal_named_and_kept(self.call(self.payload()), "strace does not recognize")
        with self.subTest(aspect="claude_deployment_ready"):
            self.reset()
            self.platform = "linux"
            self.assert_refusal_named_and_kept(self.call(self.payload()), "claude-vps-unavailable")
        with self.subTest(aspect="the log open"):
            self.reset()
            payload = self.payload()
            def self_test_then_log(expanded, backend, run_id, python):
                with open(payload["log"], "w", encoding="utf-8") as handle:
                    handle.write("appeared after validation\n")
                return self.fake_self_test(expanded, backend, run_id, python)
            with mock.patch.object(seat_sandbox, "self_test", self_test_then_log):
                self.assert_refusal_named_and_kept(self.call(payload), "exists; the runner opens a new log")

    def test_pf_refusal_at_precheck_keeps_the_area(self):
        payload = self.payload()
        payload["pf_inputs"] = {**payload["pf_inputs"], "head": ["deadbeef"]}
        conn = self.call(payload)
        self.assertEqual([frame[0] for frame in conn.frames][-1], "refused", conn.frames)
        self.assertEqual(self.spawns, [])
        rows = self.rows()
        self.assertEqual([row["kind"] for row in rows], ["refusal"], rows)
        self.assertIsNotNone(rows[0]["pf_json"])
        self.assertEqual(rows[0]["run_area"], os.path.realpath(self.area_of(rows[0]["id"])))
        self.assertTrue(os.path.isdir(rows[0]["run_area"]), "the refused launch's run area was removed")

    def test_pf_refusal_at_finalize_keeps_the_area(self):
        def hook():
            with open(self.brief, "wb") as handle:
                handle.write(b"changed by the hook\n")
        with mock.patch.object(seat_recorder, "pf_before_spawn_hook", hook):
            conn = self.call(self.payload())
        self.assertEqual([frame[0] for frame in conn.frames][-1], "refused", conn.frames)
        self.assertEqual(self.spawns, [])
        rows = self.rows()
        self.assertEqual([row["kind"] for row in rows], ["refusal"], rows)
        self.assertEqual(rows[0]["run_area"], os.path.realpath(self.area_of(rows[0]["id"])))
        self.assertTrue(os.path.isdir(rows[0]["run_area"]), "the refused launch's run area was removed")

    def test_run_id_collision_names_no_area_and_keeps_the_existing_one(self):
        """F-M4: a refused `allocate_area` collision names no `run_area`; the pre-existing directory and its
        contents are not this run's and stay as they were."""
        fixed = uuid.UUID("0123456789abcdef0123456789abcdef")
        run_id = "r-" + fixed.hex[:12]
        existing = self.area_of(run_id)
        os.makedirs(existing, mode=0o700)
        marker = os.path.join(existing, "marker.txt")
        with open(marker, "w", encoding="utf-8") as handle:
            handle.write("belongs to another run\n")
        before = (os.stat(existing).st_ino, os.stat(marker).st_ino, sorted(os.listdir(existing)))
        with mock.patch.object(seat_runner.uuid, "uuid4", return_value=fixed):
            conn = self.call(self.payload())
        self.assertEqual([frame[0] for frame in conn.frames], ["refused"], conn.frames)
        self.assertIn("already exists", conn.frames[0][1]["reason"])
        self.assertEqual(self.spawns, [])
        rows = self.rows()
        self.assertEqual([(row["kind"], row["id"]) for row in rows], [("refusal", run_id)])
        self.assertIsNone(rows[0]["run_area"])
        self.assertEqual((os.stat(existing).st_ino, os.stat(marker).st_ino, sorted(os.listdir(existing))), before)
        with open(marker, encoding="utf-8") as handle:
            self.assertEqual(handle.read(), "belongs to another run\n")


class RefusalRowsTest(OrchestrationTest):
    def test_refusal_rows(self):
        """Spec §3–§5: guarded insertion, refusal rows, VPS Claude status, ordered lifecycle and drain."""
        with self.subTest(aspect="the success path runs the named edges in the pinned order"):
            self.reset()
            started_at = time.time()
            conn = self.call(self.payload())
            elapsed = time.time() - started_at
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            # The Mac observer legitimately polls `ingest_mac` until its drain bound, so compare the first
            # occurrence of each edge rather than an exact call multiset.
            self.assertEqual(list(dict.fromkeys(self.calls)),
                             ["register_database", "provision_grants", "self_test", "spawn", "complete_mac",
                              "marker_probe", "ingest_mac", "finish"],
                             "the lifecycle order is spec §3/§8's pinned chain")
            # A finished run must not wait for a cancellation that will never come: the cancel watcher polls a
            # stop event, so the whole success path stays far below any wait bound (a plain join of an
            # open-ended waiter cost 5 s per run and is a defect, not a slow test).
            self.assertLess(elapsed, 5.0, "the success path waited for a cancellation that cannot arrive")
            rows = self.rows()
            self.assertEqual(len(rows), 1)
            row = rows[0]
            self.assertEqual((row["kind"], row["sandbox_backend"], row["host_platform"]),
                             ("seat", "mac-seatbelt", "darwin"))
            self.assertEqual(row["self_test"], "pass")
            self.assertEqual(row["recorder_marker"], "marker-seen")
            self.assertEqual(len(row["write_list_hash"]), 64)
            self.assertEqual(json.loads(row["write_list_json"])["area"], row["run_area"])
            self.assertEqual(row["runner_pid"], os.getpid())
            self.assertEqual(row["leader_pid"], self.state["leader"])
            self.assertEqual(row["process_group"], self.state["leader"])
            self.assertIsNotNone(row["ended_at"])
            self.assertEqual(self.sentinel_text(), "fixture harness ran\n")
        with self.subTest(aspect="row, area, profile, control and marker ids are one run id"):
            row = self.rows()[0]
            area = os.path.realpath(row["run_area"])
            self.assertEqual(os.path.basename(area), row["id"])
            profile = os.path.join(self.roots.profile_root, self.project[:8], row["id"], "seat.sb")
            self.assertTrue(os.path.isfile(profile), profile)
            self.assertEqual(stat.S_IMODE(os.lstat(profile).st_mode), 0o600)
            self.assertEqual(self.backend_argv[0][:3], [seat_sandbox.SANDBOX_EXEC, "-f", profile])
            self.assertEqual(self.backend_argv[0][3], "--")
            self.assertEqual(self.spawns[0]["argv"], ["claude", "-p", "--model", PF_MODEL, "--permission-mode",
                                                      "acceptEdits"])
            self.assertEqual(self.spawns[0]["kwargs"]["cwd"], os.path.realpath(self.repo))
            env = self.spawns[0]["kwargs"]["env"]
            self.assertEqual(env["ANJIR_SEAT_RUN"], row["id"])
            self.assertEqual(env["TMPDIR"], area + "/")
            self.assertEqual(env["PX8_SENTINEL"], self.sentinel)
            self.assertTrue(self.spawns[0]["kwargs"]["start_new_session"],
                            "the harness must start in its own process group")
            self.assertTrue(os.path.isfile(os.path.join(self.roots.control_root, row["id"])),
                            "the run's control literal must exist for the completion scan")
        with self.subTest(aspect="a guard rule without override writes an ended refusal row"):
            self.reset()
            conn = self.call(self.payload(phase="qa"))
            self.assertEqual(conn.frames[0][0], "refused", conn.frames)
            self.assertIn("no-first-pass", conn.frames[0][1]["reason"])
            self.assertNotIn("spawn", self.calls)
            rows = self.rows()
            self.assertEqual(len(rows), 1, [row["id"] for row in rows])
            self.assertEqual(rows[0]["kind"], "refusal")
            self.assertEqual(rows[0]["phase"], "qa")
            self.assertIsNotNone(rows[0]["ended_at"])
        with self.subTest(aspect="--override keeps its guard-only authority and starts the run"):
            self.reset()
            conn = self.call(self.payload(phase="qa", override="pm said so"))
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            self.assertIn("spawn", self.calls)
            row = self.ledger_row(conn.run_id)
            self.assertEqual(row["kind"], "seat")
            self.assertIn("pm said so", row["override_reason"])
            self.assertTrue(row["override_reason"].startswith("no-first-pass: "), row["override_reason"])
            self.assertTrue(any("overridden: no-first-pass" in frame[1].get("text", "")
                                for frame in conn.frames if frame[0] == "diagnostic"), conn.frames)
        with self.subTest(aspect="--override cannot bypass a hard check"):
            self.reset()
            plain_dir = os.path.join(self.root, "plain-dir")
            os.makedirs(plain_dir, exist_ok=True)
            for over, needle, rows in (({"cwd": plain_dir}, "git root", 1),
                                       ({"brief_path": os.path.join(self.root, "absent.md")}, "brief", 1),
                                       ({"db_path": self.repo}, "not a regular file", 0)):
                self.refused(self.payload(override="please", **over), needle, rows=rows)
        with self.subTest(aspect="a refusal row is never history: an executed run still starts"):
            self.reset()
            conn = self.call(self.payload(mode="refuse", refusal_reason="preflight",
                                          model=PF_CLAUDE_MODEL))
            self.assertEqual(conn.frames[0][0], "refused")
            self.assertEqual(self.ledger_row(conn.frames[0][1]["run_id"])["kind"], "refusal")
            started = self.call(self.payload(model=PF_CLAUDE_MODEL,
                                             env={"PX8_SENTINEL": self.sentinel, "HOME": self.home}))
            self.assertEqual((started.frames[0][0], started.frames[-1][0]), ("accepted", "finished"),
                             started.frames)
            self.assertEqual(self.ledger_row(started.run_id)["kind"], "seat")
        with self.subTest(aspect="concurrent guard and start are serialized in one transaction"):
            self.reset()
            original = seat_runner.seat_runs.guard_rules
            first_in, go = threading.Event(), threading.Event()
            order, errors, conns = [], [], []

            reads = {}

            def watched(*args):
                # PF's precheck (`_pf_guard_state`) reads the guards first; the read under test is the second
                # one, inside the insertion transaction.
                name = threading.current_thread().name
                reads[name] = reads.get(name, 0) + 1
                if reads[name] == 1:
                    return original(*args)
                order.append(name)
                if name == "first":
                    first_in.set()
                    go.wait(10)
                return original(*args)

            def body(payload):
                try:
                    conns.append(self.call(payload))
                except BaseException as error:  # noqa: BLE001
                    errors.append(error)

            with mock.patch.object(seat_runner.seat_runs, "guard_rules", side_effect=watched):
                first = threading.Thread(target=body, name="first",
                                         args=(self.payload(phase="first-pass", model=PF_MODEL),))
                first.start()
                self.assertTrue(first_in.wait(10), "the first request never entered its guard transaction")
                second = threading.Thread(target=body, name="second",
                                          args=(self.payload(phase="qa", model=PF_MODEL),))
                second.start()
                time.sleep(0.3)
                go.set()
                first.join(60)
                second.join(60)
            self.assertEqual(errors, [])
            self.assertEqual(order, ["first", "second"],
                             "the second guard ran before the first committed its insertion")
            kinds = sorted(row["kind"] for row in self.rows())
            self.assertEqual(kinds, ["refusal", "seat"], kinds)
            self.assertEqual(sorted(conn.frames[0][0] for conn in conns), ["accepted", "refused"])
        with self.subTest(aspect="the guard re-read and the insertion share one write transaction"):
            # Deterministic, not a timing race: the row insert must observe an open `in_transaction` connection,
            # and the guard read must have happened on the same connection inside it. An insertion outside the
            # transaction lets two simultaneous clients both pass a model-history exclusion (spec §3).
            self.reset()
            observed = {}
            real_start = seat_runner.seat_runs._start

            def watched_start(conn, *args, **kwargs):
                observed["in_transaction"] = conn.in_transaction
                observed["guard_seen"] = observed.get("guard_seen", 0)
                return real_start(conn, *args, **kwargs)

            def watched_guard(conn, *args, **kwargs):
                observed["guard_in_transaction"] = conn.in_transaction
                observed["guard_seen"] = observed.get("guard_seen", 0) + 1
                return seat_runner.seat_runs.guard_rules.__wrapped__(conn, *args, **kwargs) \
                    if hasattr(seat_runner.seat_runs.guard_rules, "__wrapped__") else []

            real_guard = seat_runner.seat_runs.guard_rules
            with mock.patch.object(seat_runner.seat_runs, "_start", side_effect=watched_start), \
                 mock.patch.object(seat_runner.seat_runs, "guard_rules",
                                   lambda conn, *a, **k: (observed.__setitem__(
                                       "guard_in_transaction", conn.in_transaction) or real_guard(conn, *a, **k))):
                conn = self.call(self.payload())
            self.assertEqual(conn.frames[0][0], "accepted", conn.frames)
            self.assertTrue(observed.get("guard_in_transaction"),
                            "the guard re-read must run inside the insertion transaction")
            self.assertTrue(observed.get("in_transaction"),
                            "the row insertion must run inside the guard transaction")
        with self.subTest(aspect="a self-test failure is an ended sandbox-unavailable refusal"):
            self.reset()
            self.state["self_test"] = "fail"
            conn = self.call(self.payload())
            self.assertEqual(conn.frames[0][0], "refused")
            self.assertIn("sandbox-unavailable", conn.frames[0][1]["reason"])
            self.assertNotIn("spawn", self.calls)
            self.assertNotIn("marker_probe", self.calls)
            row = self.ledger_row(conn.frames[0][1]["run_id"])
            self.assertEqual(row["kind"], "refusal")
            self.assertEqual(row["self_test"], "fail")
            self.assertEqual(self.sentinel_text(), "", "a failed self-test must not launch the harness")
        with self.subTest(aspect="an unproved completion leaves the row active and skips the marker"):
            self.reset()
            self.state["complete"] = False
            conn = self.call(self.payload())
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            self.assertIn("complete_mac", self.calls)
            self.assertNotIn("marker_probe", self.calls)
            self.assertNotIn("ingest_mac", self.calls)
            self.assertNotIn("finish", self.calls)
            self.assertIsNone(self.ledger_row(conn.run_id)["ended_at"],
                              "an unproved completion must leave the row active")
            self.assertTrue(any("completion was not proved" in frame[1].get("text", "")
                                for frame in conn.frames if frame[0] == "diagnostic"), conn.frames)
        with self.subTest(aspect="a missing marker still ends the row with marker-missing"):
            self.reset()
            self.state["marker"] = "marker-missing"
            conn = self.call(self.payload())
            self.assertEqual(self.ledger_row(conn.run_id)["recorder_marker"], "marker-missing")
            self.assertIsNotNone(self.ledger_row(conn.run_id)["ended_at"])
            self.assertIn("ingest_mac", self.calls)
        with self.subTest(aspect="the Mac marker drain is bounded at 2 s seen and 10 s unobserved"):
            self.reset()
            self.state["marker"] = "marker-missing"
            self.state["ingest"] = []
            self.call(self.payload())
            unobserved = len(self.calls)
            self.assertGreaterEqual(self.sleeps.count(seat_sandbox.COMPLETION_POLL), 9,
                                    "an unobserved marker must poll to the 10-second bound")
            self.assertLessEqual(self.sleeps.count(seat_sandbox.COMPLETION_POLL), 12,
                                 "an unobserved marker must not poll past the 10-second bound")
            self.reset()
            self.state["ingest"] = ["marker-seen: {run_id} control marker observed"]
            conn = self.call(self.payload())
            self.assertEqual(self.ledger_row(conn.run_id)["recorder_marker"], "marker-seen")
            drains = self.sleeps.count(seat_sandbox.COMPLETION_POLL)
            self.assertGreaterEqual(drains, 1, "an observed marker must still drain the stream")
            self.assertLessEqual(drains, 4, "the post-observation drain is 2 seconds, not the 10 s bound")
            self.assertGreater(unobserved, 0)
        with self.subTest(aspect="reporting failure is warning-only, never a skipped completion"):
            self.reset()
            self.state["ingest"] = ["malformed-events: 1 stream line was not decodable"]
            conn = self.call(self.payload())
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            self.assertTrue(any("malformed-events" in frame[1].get("text", "")
                                for frame in conn.frames if frame[0] == "diagnostic"), conn.frames)
            self.assertIsNotNone(self.ledger_row(conn.run_id)["ended_at"])
        with self.subTest(aspect="VPS Claude deployment status gates the launch"):
            policy = seat_sandbox.load_policy()
            current = seat_sandbox.deployment_policy_hash(policy)
            status_path = seat_sandbox.claude_status_path(self.home)
            os.makedirs(os.path.dirname(status_path), exist_ok=True)
            cases = [
                ("ready", {"ready": True, "reason": "ok", "write_list_hash": current}, None),
                ("false", {"ready": False, "reason": "not verified", "write_list_hash": current},
                 "claude-vps-unavailable"),
                ("absent", None, "claude-vps-unavailable"),
                ("malformed", "{not json", "claude-vps-unavailable"),
                ("stale-hash", {"ready": True, "reason": "ok", "write_list_hash": "0" * 64},
                 "claude-vps-unavailable"),
            ]
            for name, status, needle in cases:
                with self.subTest(status=name):
                    self.reset()
                    self.platform = "linux"
                    try:
                        os.unlink(status_path)
                    except FileNotFoundError:
                        pass
                    if isinstance(status, str):
                        with open(status_path, "w", encoding="utf-8") as handle:
                            handle.write(status)
                    elif status is not None:
                        with open(status_path, "w", encoding="utf-8") as handle:
                            json.dump(status, handle)
                    conn = self.call(self.payload())
                    if needle is None:
                        self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"),
                                         conn.frames)
                        self.assertIn("vps_capabilities", self.calls)
                        self.assertIn("claude_deployment_ready", self.calls)
                        self.assertLess(self.calls.index("vps_capabilities"),
                                        self.calls.index("claude_deployment_ready"),
                                        "the capability probe must precede the deployment-status check")
                        self.assertLess(self.calls.index("claude_deployment_ready"),
                                        self.calls.index("self_test"))
                        self.assertEqual(self.ledger_row(conn.run_id)["sandbox_backend"], "linux-bwrap")
                    else:
                        self.assertEqual(conn.frames[0][0], "refused", conn.frames)
                        self.assertIn(needle, conn.frames[0][1]["reason"])
                        self.assertNotIn("spawn", self.calls)
                        self.assertNotIn("self_test", self.calls)
                        self.assertIn("vps_capabilities", self.calls,
                                      "the capability probe precedes the status refusal")
                        row = self.ledger_row(conn.frames[0][1]["run_id"])
                        self.assertEqual(row["kind"], "refusal")
                        self.assertTrue(row["refusal_reason"].startswith("claude-vps-unavailable"),
                                        row["refusal_reason"])
                        self.assertEqual(self.sentinel_text(), "")
            try:
                os.unlink(status_path)
            except FileNotFoundError:
                pass
        with self.subTest(aspect="the VPS path runs complete_vps, marker, trace ingestion, then the close"):
            policy = seat_sandbox.load_policy()
            status_path = seat_sandbox.claude_status_path(self.home)
            os.makedirs(os.path.dirname(status_path), exist_ok=True)
            self.reset()
            self.platform = "linux"
            with open(status_path, "w", encoding="utf-8") as handle:
                json.dump({"ready": True, "reason": "ok",
                           "write_list_hash": seat_sandbox.deployment_policy_hash(policy)}, handle)
            payload = self.payload()
            conn = self.call(payload)
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            self.assertEqual(list(dict.fromkeys(self.calls)),
                             ["register_database", "provision_grants", "vps_capabilities",
                              "claude_deployment_ready", "self_test", "spawn", "complete_vps", "marker_probe",
                              "ingest_trace", "finish"],
                             "the VPS lifecycle order is spec §3/§7/§8's pinned chain")
            self.assertEqual(self.state.get("vps_argv"), payload["argv"],
                             "completion must learn the leader from the requested harness argv")
            row = self.ledger_row(conn.run_id)
            self.assertEqual(row["sandbox_backend"], "linux-bwrap")
            self.assertEqual(row["host_platform"], "linux")
            self.assertEqual(row["recorder_marker"], "marker-seen")
            self.assertIsNotNone(row["ended_at"])
            os.unlink(status_path)
        with self.subTest(aspect="an unproved VPS completion leaves the row active and skips the marker"):
            policy = seat_sandbox.load_policy()
            status_path = seat_sandbox.claude_status_path(self.home)
            self.reset()
            self.platform = "linux"
            with open(status_path, "w", encoding="utf-8") as handle:
                json.dump({"ready": True, "reason": "ok",
                           "write_list_hash": seat_sandbox.deployment_policy_hash(policy)}, handle)
            self.state["complete"] = False
            conn = self.call(self.payload())
            self.assertIn("complete_vps", self.calls)
            self.assertNotIn("marker_probe", self.calls)
            self.assertNotIn("ingest_trace", self.calls)
            self.assertNotIn("finish", self.calls)
            self.assertIsNone(self.ledger_row(conn.run_id)["ended_at"])
            os.unlink(status_path)
        with self.subTest(aspect="--override never bypasses the VPS Claude deployment status"):
            policy = seat_sandbox.load_policy()
            status_path = seat_sandbox.claude_status_path(self.home)
            os.makedirs(os.path.dirname(status_path), exist_ok=True)
            self.reset()
            self.platform = "linux"
            with open(status_path, "w", encoding="utf-8") as handle:
                json.dump({"ready": False, "reason": "not verified",
                           "write_list_hash": seat_sandbox.deployment_policy_hash(policy)}, handle)
            conn = self.call(self.payload(override="please"))
            self.assertEqual(conn.frames[0][0], "refused", conn.frames)
            self.assertIn("claude-vps-unavailable", conn.frames[0][1]["reason"])
            self.assertNotIn("spawn", self.calls)
            self.assertNotIn("self_test", self.calls)
            os.unlink(status_path)
        with self.subTest(aspect="the status hash is the deployment hash, not an expanded ledger hash"):
            # Spec §7 / pm answer 2: the operator status file's `write_list_hash` carries the run-independent
            # deployment hash. A status carrying the *expanded* ledger hash of some area must refuse, and the
            # deployment hash must pass -- the two values are never interchangeable.
            policy = seat_sandbox.load_policy()
            deployment = seat_sandbox.deployment_policy_hash(policy)
            expanded_hash = seat_sandbox.policy_hash(seat_sandbox.expand_policy(
                policy, harness="claude", platform="linux", home=self.home, uid=os.getuid(), cwd=self.repo,
                project_id=self.project, area=os.path.join(self.roots.area_root, self.project[:8], "other")))
            self.assertNotEqual(deployment, expanded_hash,
                                "the two hashes must differ for this fixture to prove anything")
            status_path = seat_sandbox.claude_status_path(self.home)
            os.makedirs(os.path.dirname(status_path), exist_ok=True)
            self.reset()
            self.platform = "linux"
            with open(status_path, "w", encoding="utf-8") as handle:
                json.dump({"ready": True, "reason": "ok", "write_list_hash": expanded_hash}, handle)
            conn = self.call(self.payload())
            self.assertEqual(conn.frames[0][0], "refused", conn.frames)
            self.assertIn("claude-vps-unavailable", conn.frames[0][1]["reason"])
            self.reset()
            self.platform = "linux"
            with open(status_path, "w", encoding="utf-8") as handle:
                json.dump({"ready": True, "reason": "ok", "write_list_hash": deployment}, handle)
            conn = self.call(self.payload())
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            os.unlink(status_path)
        with self.subTest(aspect="a refusal that cannot be recorded is reported, not faked"):
            self.reset()
            err = os.path.join(self.root, "unrecorded.err")
            missing = os.path.join(self.root, "no-such-dir")
            with self.server(seat_runner._serve_request):
                with open(err, "wb") as stderr:
                    status = self.call_request(
                        seat_payload(mode="refuse", refusal_reason="preflight refusal",
                                     db_path=os.path.join(missing, "state.db")), stderr=stderr)
            self.assertEqual(status, 2)
            with open(err, encoding="utf-8") as handle:
                self.assertEqual(handle.read(),
                                 f"anjir: seat-run: refusal not recorded: database directory {missing} "
                                 "does not exist\n")
            self.assertEqual(self.rows(), [], "an unrecordable refusal must not write a row")
        with self.subTest(aspect="a routable refusal is recorded and reported through the client"):
            self.reset()
            err = os.path.join(self.root, "recorded.err")
            with self.server(seat_runner._serve_request):
                with open(err, "wb") as stderr:
                    status = self.call_request(
                        seat_payload(mode="refuse", refusal_reason="model separation", slice=self.slice,
                                     db_path=self.ledger, project_id=self.project, cwd=self.repo,
                                     log=os.path.join(self.ops, "client.log"),
                                     argv=["claude", "--permission-mode", "acceptEdits"]), stderr=stderr)
            self.assertEqual(status, 2)
            with open(err, encoding="utf-8") as handle:
                self.assertEqual(handle.read(), "anjir: seat-run: model separation\n")
            rows = self.rows()
            self.assertEqual(len(rows), 1, rows)
            self.assertEqual(rows[0]["kind"], "refusal")
            self.assertEqual(rows[0]["refusal_reason"], "model separation")
            self.assertNotIn("spawn", self.calls)
            self.assertIn("register_database", self.calls,
                          "a refusal row's ledger must be registered too (spec §3/§9)")


class LeaderStartFallbackTest(OrchestrationTest):
    """Amendment 1 C8: a spawn whose start cannot be read stores NULL, never an invented start."""

    def test_spawn_start_failure_stores_null_and_close_refuses_the_live_leader(self):
        real = seat_runner._start_epoch

        def flaky(pid):
            if int(pid) == os.getpid():  # the peer check in `call` still reads this process
                return real(pid)
            raise OSError("no start identity")

        with mock.patch.object(seat_runner, "_start_epoch", flaky):
            conn = self.call(self.payload())
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        row = self.rows()[0]
        self.assertIsNotNone(row["leader_pid"])
        self.assertIsNone(row["leader_started_at"], "a failed start read invented a start")
        # Model the runner dying before its own close: the same open row, with NULL stored start.
        ledger = db.connect(self.ledger)
        self.addCleanup(ledger.close)
        ledger.execute("UPDATE seat_runs SET ended_at=NULL, exit_code=NULL, verdict=NULL, verdict_line=NULL "
                       "WHERE id=?", (row["id"],))
        ledger.commit()
        # The leader is gone now; report it live with a readable start, so only the NULL stored start decides.
        with mock.patch.object(seat_runner, "_alive", lambda pid: int(pid) == row["leader_pid"]), \
             mock.patch.object(seat_runner, "_start_epoch", lambda pid: 1.0):
            code, out, err = seat_runs.close_orphan(ledger, row["id"], "host crash", 9999.0)
        self.assertEqual(code, 2, err)
        self.assertIsNone(out)
        self.assertIn("seat-run-close: process-alive:", err)


class VpsCompletionIdentityTest(OrchestrationTest):
    def test_vps_completion_learns_the_leader_from_the_requested_argv(self):
        """F17b (spec §7/§8): the real VPS parser learns the leader from the requested harness argv.

        The trace's leader `execve` shows exactly the argv the runner executes inside bwrap. Completion must
        pass that requested argv, never an empty list, or no `execve` matches, the identity is never learned and
        the row stays active with exit `None` (containment 2).
        """
        policy = seat_sandbox.load_policy()
        status_path = seat_sandbox.claude_status_path(self.home)
        os.makedirs(os.path.dirname(status_path), exist_ok=True)
        self.reset()
        self.platform = "linux"
        with open(status_path, "w", encoding="utf-8") as handle:
            json.dump({"ready": True, "reason": "ok",
                       "write_list_hash": seat_sandbox.deployment_policy_hash(policy)}, handle)
        self.addCleanup(lambda: os.path.exists(status_path) and os.unlink(status_path))
        # The real completion parser, not the fixture double: this is the edge the defect hid behind a fake.
        self.patch(mock.patch.object(seat_sandbox, "complete_vps", self._real_complete_vps))
        real_spawn = self.fake_spawn
        traces = []

        def spawn_with_trace(argv, **kwargs):
            """Spawn the fixture harness, then write the trace strace would have written for it."""
            proc = real_spawn(argv, **kwargs)
            area = os.path.realpath(kwargs["env"]["TMPDIR"].rstrip("/"))
            trace = os.path.join(area, "st.txt")
            with open(trace, "w", encoding="utf-8") as handle:
                handle.write(f'{proc.pid} execve("/usr/local/bin/claude", ["claude", "--permission-mode", '
                             f'"acceptEdits"], 0x7ffd /* 42 vars */) = 0\n')
                handle.write(f"{proc.pid} +++ exited with 0 +++\n")
            traces.append(trace)
            return proc

        self.patch(mock.patch.object(seat_runner, "_spawn", spawn_with_trace))
        payload = self.payload()
        conn = self.call(payload)
        row = self.ledger_row(conn.run_id)
        self.assertEqual(traces, [os.path.join(os.path.realpath(row["run_area"]), "st.txt")],
                         "the trace fixture must land where completion reads it")
        self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
        self.assertIsNotNone(row["ended_at"],
                             "a traced terminal line for the requested argv proves completion")
        self.assertEqual(row["exit_code"], 0, "the command's own raw status is kept")
        self.assertEqual(conn.frames[-1][1]["exit_code"], 0, conn.frames[-1])
        self.assertIn("marker_probe", self.calls, "a proved completion runs the marker probe")
        self.assertFalse([frame for frame in conn.frames if frame[0] == "diagnostic"
                          and "completion was not proved" in frame[1].get("text", "")], conn.frames)


class PathValidationTest(OrchestrationTest):
    def test_path_validation(self):
        """Spec §4: git-root cwd/project, operator log and custom ledger; every hard check resists override."""
        with self.subTest(aspect="a valid custom ledger outside the grants is accepted"):
            self.reset()
            conn = self.call(self.payload())
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            self.assertEqual(self.ledger_row(conn.run_id)["kind"], "seat")
            self.assertEqual(self.ledger_row(conn.run_id)["project_id"], self.project)
        with self.subTest(aspect="cwd must be the git root"):
            self.reset()
            sub = os.path.join(self.repo, "sub")
            os.makedirs(sub, exist_ok=True)
            self.refused(self.payload(cwd=sub), "git root")
            plain = os.path.join(self.root, "plain-export")
            os.makedirs(plain, exist_ok=True)
            self.write(os.path.join(plain, ".anjir", "project.toml"), 'schema=1\nid="px8proj"\n')
            self.refused(self.payload(cwd=plain), "git root")
            self.refused(self.payload(cwd=os.path.join(self.root, "absent-dir")), "not a directory")
        with self.subTest(aspect="project identity mismatch is a hard refusal"):
            self.reset()
            other = os.path.join(self.root, "other")
            os.makedirs(other, exist_ok=True)
            self.write(os.path.join(other, ".anjir", "project.toml"), 'schema=1\nid="otherproj"\n')
            for args in (("init", "-q"), ("add", "-A"), ("commit", "-q", "-m", "root")):
                self.git(other, *args)
            self.refused(self.payload(cwd=other), "project")
            self.refused(self.payload(project_id="notpx8proj"), "project")
        with self.subTest(aspect="a ledger inside the seat's writable grants is refused"):
            self.reset()
            inside = os.path.join(self.repo, "ledger.db")
            open(inside, "w").close()
            self.refused(self.payload(db_path=inside), "writable", rows=0)
            area_db = os.path.join(self.roots.area_root, self.project[:8], "x.db")
            os.makedirs(os.path.dirname(area_db), exist_ok=True)
            open(area_db, "w").close()
            self.refused(self.payload(db_path=area_db), "writable", rows=0)
            self.refused(self.payload(db_path=os.path.join(self.roots.control_root, "x.db")), "writable",
                         rows=0)
        with self.subTest(aspect="a directory, symlink or special ledger is refused"):
            self.reset()
            directory = os.path.join(self.root, "dbdir")
            os.makedirs(directory)
            self.refused(self.payload(db_path=directory), "not a regular file", rows=0)
            target = os.path.join(self.root, "real.db")
            open(target, "w").close()
            link = os.path.join(self.root, "link.db")
            os.symlink(target, link)
            self.refused(self.payload(db_path=link), "symlink", rows=0)
            real_dir = os.path.join(self.root, "real-ledger-dir")
            os.makedirs(real_dir, exist_ok=True)
            alias_dir = os.path.join(self.root, "alias-ledger-dir")
            os.symlink(real_dir, alias_dir)
            self.refused(self.payload(db_path=os.path.join(alias_dir, "state.db")), "symlink", rows=0)
            fifo = os.path.join(self.root, "fifo.db")
            os.mkfifo(fifo)
            self.refused(self.payload(db_path=fifo), "not a regular file", rows=0)
            self.refused(self.payload(db_path="relative/state.db"), "absolute", rows=0)
        with self.subTest(aspect="an absent ledger needs a same-uid writable parent"):
            self.reset()
            absent = os.path.join(self.root, "fresh", "state.db")
            os.makedirs(os.path.dirname(absent), exist_ok=True)
            seed_fixture_policy(absent)  # the sibling config.db carries the fixture seat; the ledger stays absent
            for suffix in ("", "-wal", "-shm"):
                if os.path.exists(absent + suffix):
                    os.unlink(absent + suffix)
            # COMPETENCE R6: the declare events lived in the ledger deleted above, so a `develop` launch would be
            # refused for lack of a ceiling; this subtest is about the absent ledger, so it launches `first-pass`.
            conn = self.call(self.payload(db_path=absent, phase="first-pass"))
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            self.assertTrue(os.path.exists(absent))
            self.refused(self.payload(db_path=os.path.join(self.root, "no-such-dir", "state.db")),
                         "does not exist", rows=0)
            foreign = os.path.join(self.root, "foreign")
            os.makedirs(foreign)
            with mock.patch.object(seat_runner, "_owner_uid", lambda path: os.getuid() + 1):
                self.refused(self.payload(db_path=os.path.join(foreign, "state.db")), "owned by", rows=0)
        with self.subTest(aspect="the log lives under the operator tree's .devrun/<slice>"):
            self.reset()
            self.refused(self.payload(log=os.path.join(self.repo, "run.log")), ".devrun")
            self.refused(self.payload(log=os.path.join(self.ops, "nested", "deep", "run.log")),
                         "does not exist")
            self.refused(self.payload(log=os.path.join(self.root, "outside.log")), "git root")
            other_slice = os.path.join(self.repo, ".devrun", "other")
            os.makedirs(other_slice, exist_ok=True)
            self.refused(self.payload(log=os.path.join(other_slice, "run.log")), ".devrun")
            taken = os.path.join(self.ops, "taken.log")
            self.write(taken, "already here\n")
            self.refused(self.payload(log=taken), "exists")
            # A log path that appears *after* validation and before the O_EXCL open is the same routable
            # refusal: the guard is not a pre-check that a race can step past.
            raced = os.path.join(self.ops, "raced.log")
            real_open = os.open

            def open_after_race(path, flags, mode=0o777, *args, **kwargs):
                if path == raced and not os.path.exists(raced):
                    with open(raced, "w", encoding="utf-8") as handle:
                        handle.write("raced\n")
                return real_open(path, flags, mode, *args, **kwargs)

            with mock.patch.object(seat_runner.os, "open", open_after_race):
                self.refused(self.payload(log=raced), "exists")
        with self.subTest(aspect="an ancestor symlink alias in the log path is refused"):
            self.reset()
            real = os.path.join(self.ops, "real")
            os.makedirs(real, exist_ok=True)
            alias = os.path.join(self.ops, "alias")
            os.symlink(real, alias)
            self.refused(self.payload(log=os.path.join(alias, "run.log")), "symlink")
        with self.subTest(aspect="a foreign-owned log parent is refused"):
            self.reset()
            # A real ledger file first, so the ownership patch reaches the log check rather than the ledger's
            # absent-parent check (which refuses earlier and unrecordably).
            def foreign_operator_dir(path):
                """Only the operator log directory reports a foreign owner, so the check under test is reached."""
                if os.path.abspath(path) == os.path.abspath(self.ops):
                    return os.getuid() + 1
                return os.stat(path).st_uid

            with mock.patch.object(seat_runner, "_owner_uid", foreign_operator_dir):
                self.refused(self.payload(), "owned by")
        with self.subTest(aspect="every hard check resists --override"):
            self.reset()
            plain = os.path.join(self.root, "plain-export")
            os.makedirs(plain, exist_ok=True)
            for over, needle, rows in (({"cwd": plain}, "git root", 1),
                                       ({"db_path": self.repo}, "not a regular file", 0),
                                       ({"log": os.path.join(self.repo, "run.log")}, ".devrun", 1)):
                self.refused(self.payload(override="please", **over), needle, rows=rows)


class BriefValidationTest(OrchestrationTest):
    def test_brief_validation(self):
        """Spec §4: exactly one absolute writable-root equal to cwd, plus stored-byte and hash equality."""
        def rewrite(data):
            with open(self.brief, "wb") as handle:
                handle.write(data)
            return __import__("hashlib").sha256(data).hexdigest()

        with self.subTest(aspect="a stored byte-equal brief with the matching hash is accepted"):
            self.reset()
            conn = self.call(self.payload())
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            self.assertEqual(self.ledger_row(conn.run_id)["kind"], "seat")
        with self.subTest(aspect="missing, unreadable and invalid-UTF-8 briefs refuse"):
            self.reset()
            self.refused(self.payload(brief_path=os.path.join(self.root, "absent.md")), "brief")
            unreadable = os.path.join(self.briefs, "unreadable.md")
            with open(unreadable, "wb") as handle:
                handle.write(self.brief_bytes)
            os.chmod(unreadable, 0o000)
            try:
                self.refused(self.payload(brief_path=unreadable), "brief")
            finally:
                os.chmod(unreadable, 0o600)
            bad = os.path.join(self.briefs, "bad.md")
            data = b"writable-root: " + os.fsencode(self.repo) + b"\n\xff\xfe"
            with open(bad, "wb") as handle:
                handle.write(data)
            self.refused(self.payload(brief_path=bad, brief_sha256=__import__("hashlib")
                                      .sha256(data).hexdigest()), "UTF-8")
            self.refused(self.payload(brief_path="relative/BRIEF.md"), "absolute")
        with self.subTest(aspect="missing, duplicate, relative and free-text writable roots refuse"):
            self.reset()
            cases = {
                "missing": b"# no root here\n",
                "duplicate": (f"writable-root: {self.repo}\nwritable-root: {self.repo}\n").encode(),
                "relative": b"writable-root: repo\n",
                "free-text": f"the root is {self.repo}\n".encode(),
                "empty": b"writable-root:\n",
            }
            for name, data in cases.items():
                with self.subTest(case=name):
                    self.refused(self.payload(brief_sha256=rewrite(data)), "writable-root")
        with self.subTest(aspect="a writable root that is not the cwd refuses"):
            self.reset()
            other = os.path.join(self.root, "elsewhere")
            os.makedirs(other, exist_ok=True)
            data = f"writable-root: {other}\n".encode()
            self.refused(self.payload(brief_sha256=rewrite(data)), "writable-root")
        with self.subTest(aspect="a hash mismatch refuses"):
            self.reset()
            self.refused(self.payload(brief_sha256="0" * 64), "hash")
        with self.subTest(aspect="a brief with no stored byte-equal copy refuses"):
            self.reset()
            changed = f"# Task brief\n\nwritable-root: {self.repo}\n".encode()
            other = os.path.join(self.root, "changed.md")
            with open(other, "wb") as handle:
                handle.write(changed)
            self.refused(self.payload(brief_path=other,
                                      brief_sha256=__import__("hashlib").sha256(changed).hexdigest()),
                         "stored")
        with self.subTest(aspect="a byte-equal brief elsewhere on disk is accepted"):
            # Spec §4 makes the stored rule byte equality, not the caller's path: an identical brief outside
            # `briefs/` is accepted because a byte-equal stored copy exists.
            self.reset()
            stray = os.path.join(self.root, "stray.md")
            with open(stray, "wb") as handle:
                handle.write(self.brief_bytes)
            conn = self.call(self.payload(brief_path=stray))
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)


# =========================================================================================================
# PX8 Task 9 (R2, R3, R4, R12; AC2, AC3): the CLI through the validated host runner, and its guards.
# =========================================================================================================
class CliGuardsTest(RunnerTest):
    """`anjir seat-run` as the CLI client: guard-only overrides, the racing model-history insertion, the
    preserved env/actor/address/harness_ref/status behaviour, `--brief` and the unreachable-runner rule.

    Every case drives the **real CLI** (in this process, or as a subprocess for the dispatch path itself)
    against the shared fixture runner from `test_seat_runs_process`: production `serve`/`handle_request` and
    real transport, with the backend, self-test, completion, marker, ingestion, home and spawn seams doubled
    and a recognized-basename harness double under TMPDIR. No test starts sandbox-exec, bwrap, the real daemon
    or the production endpoint, and nothing spawns the command locally.
    """

    def setUp(self):
        super().setUp()
        from test_seat_runs_process import RunnerHarness
        self.harness = RunnerHarness(self, self.root, slice="px8", project="px8cli")
        self.repo = self.harness.repo
        self.ops = self.harness.ops
        self.ledger = self.harness.ledger
        self.brief = self.harness.brief
        conn = sqlite3.connect(self.ledger)  # the ledger exists before the first seeded row
        conn.close()
        import anjirlib.core.db as db_module
        db_module.connect(self.ledger).close()
        self.harness.start()

    # -- the CLI, in this process (the race and the preserved contracts) ----------------------------------
    def cli(self, cmd, *, phase="develop", seat="developer", model=None, log=None, brief=True, env=(),
            override=(), harness_ref=(), cwd=None, extra=(), pf=True, labels=True):
        """Call `anjir.main(["seat-run", ...])` in this process; returns `(rc, stdout, stderr, log)`.

        PF Task 6 (merged onto PX8): the launch carries PF's three further mandatory inputs (`--head`,
        `--estimate`, `--basis`) and a model that resolves a quota lane; the command's model slot is filled with
        the seat-run model.
        """
        from test_seat_runs_process import MODEL, MODEL_SLOT
        model = MODEL if model is None else model
        CliGuardsTest._serial = getattr(CliGuardsTest, "_serial", 0) + 1
        log = log or os.path.join(self.ops, f"cli-{CliGuardsTest._serial}.log")
        cmd = [model if part == MODEL_SLOT else part for part in cmd]
        argv = ["seat-run", "--slice=px8", f"--phase={phase}", f"--seat={seat}", f"--model={model}",
                f"--log={log}"]
        if labels and phase == "develop":  # COMPETENCE R6: a `develop` launch carries both labels
            argv += FIXTURE_LABEL_ARGS
        if brief is not False:
            argv.append(f"--brief={self.brief if brief is True else brief}")
        if pf:
            argv += [f"--head={self.harness.head()}", "--estimate=0pct",
                     f"--basis={self.harness.pf_basis(model, phase)}"]
        argv += [f"--env={value}" for value in env] + list(override)
        argv += [f"--harness-ref={ref}" for ref in harness_ref] + list(extra)
        argv += ["--", *cmd]
        rc, out, err = self._main(argv, cwd or self.repo)
        return rc, out, err, log

    def _main(self, argv, cwd, client=None):
        """Call `anjir.main` in this process with real text streams and the in-process fixture runner.

        Spec §3 sends the caller's three descriptors to the runner, which writes the ordinary start/end lines
        there, so `sys.stdout`/`sys.stderr` must be real text files (an `io.StringIO` has no descriptor, and a
        tee would hide the runner's own writes). The files are read back for the assertions.
        """
        import anjir
        from test_seat_runs_process import LocalRunner, clean_env
        out_path = os.path.join(self.root, f"cli-out-{uuid.uuid4().hex[:8]}.txt")
        err_path = os.path.join(self.root, f"cli-err-{uuid.uuid4().hex[:8]}.txt")
        # An explicit client seam replaces the in-process runner entirely: an unreachable endpoint must be
        # observed by the real client code, not shadowed by a second patch of the same attribute.
        stack = mock.patch("anjirlib.core.seat_recorder._runner_client", client) if client else _null()
        runner = _null() if client else LocalRunner(self, self.harness)
        with open(os.devnull, "r") as stdin, open(out_path, "w", encoding="utf-8") as out, \
             open(err_path, "w", encoding="utf-8") as err, \
             mock.patch.dict(os.environ, {**clean_env(), "ANJIR_DB": self.ledger}, clear=True), \
             mock.patch("os.getcwd", return_value=cwd), \
             mock.patch.object(sys, "stdin", stdin), \
             mock.patch.object(sys, "stdout", out), mock.patch.object(sys, "stderr", err), \
             stack, runner:
            rc = anjir.main(argv)
        with open(out_path, encoding="utf-8", errors="replace") as handle:
            stdout = handle.read()
        with open(err_path, encoding="utf-8", errors="replace") as handle:
            stderr = handle.read()
        return rc, stdout, stderr

    def row_for(self, log):
        """The single ledger row whose log is `log` (rows can share a patched clock, so never index by time)."""
        found = [row for row in self.harness.rows() if row["log"] == log]
        self.assertEqual(len(found), 1, found)
        return found[0]

    def test_roster_seat_operand(self):
        """ROSTER R2: an old seat name succeeds with a notice and is recorded canonical; `reviewer` exits 2."""
        from test_seat_runs_process import MODEL
        rc, out, err, log = self.cli(self.child("pass"), seat="fabian", phase="spec", model=MODEL)
        self.assertEqual(rc, 0, err)
        self.assertIn("anjir: seat fabian is renamed spec-reviewer; use spec-reviewer", err)
        self.assertEqual(self.row_for(log)["seat"], "spec-reviewer")
        before = len(self.harness.rows())
        rc, out, err, log = self.cli(self.child("pass"), seat="reviewer", model=MODEL)
        self.assertEqual(rc, 2, err)
        for choice in ("spec-reviewer", "plan-reviewer", "code-reviewer"):
            self.assertIn(choice, err)
        self.assertEqual(len(self.harness.rows()), before, "a retired seat name starts nothing and records no row")
        self.assertFalse(os.path.exists(log))

    def test_cli_guards(self):
        from test_seat_runs_process import MODEL
        """Spec §3/§4 + AC3: guard-only overrides, racing insertion, preserved contracts, no local spawn."""
        with self.subTest(aspect="a guard-only override starts the run and stores the rule on its row"):
            self.seed_first_pass(MODEL)
            rc, out, err, log = self.cli(self.child("pass"), phase="qa", model=MODEL)
            self.assertEqual(rc, 2, err)
            self.assertIn("anjir: seat-run: refused: model-separation", err)
            self.assertIn("not started; --override REASON starts it", err)
            self.assertFalse(os.path.exists(log), "a refused run must not open its log")
            self.assertEqual(self.row_for(log)["kind"], "refusal")
            rc, out, err, log = self.cli(self.child("pass"), phase="qa", model=MODEL,
                                         override=["--override=why"])
            self.assertEqual(rc, 0, err)
            row = self.row_for(log)
            self.assertEqual(row["kind"], "seat")
            self.assertEqual(row["override_reason"], "model-separation: why")
            self.assertEqual(row["phase"], "qa")
            self.assertIn("anjir: seat-run: overridden: model-separation", err)
            self.assertEqual(len(self.harness.refusals()), 1)

        with self.subTest(aspect="a hard refusal cannot be overridden"):
            outside = os.path.join(self.root, "plain")
            os.makedirs(outside, exist_ok=True)
            log = os.path.join(self.ops, "plain.log")
            rc, out, err, log = self.cli(self.child("pass"), cwd=outside, log=log,
                                         override=["--override=why"])
            self.assertEqual(rc, 2, err)
            self.assertIn("no-project", err)
            self.assertNotIn("not started; --override REASON starts it", err)
            self.assertFalse(os.path.exists(log))
            self.assertEqual(self.row_for(log)["kind"], "refusal")
            self.assertEqual(self.harness.spawns(), [], "a hard refusal never reached the runner's spawn")

        with self.subTest(aspect="a racing model-history insertion refuses the loser and keeps one row"):
            # Two real CLI subprocesses against the one started fixture runner, both with the same model: the
            # runner's insertion transaction is what serializes them, so exactly one row is executed and the
            # other client gets one recorded refusal (model-separation if first-pass inserted first,
            # no-first-pass if the qa request won the race).
            RACE_MODEL = "openai/gpt-6.1-race"  # a fresh model: the earlier subtests seeded MODEL's history
            procs = [self.harness.cli_popen(self.child("pass"), phase=phase, model=RACE_MODEL)[0]
                     for phase in ("first-pass", "qa")]
            got = [proc.communicate(timeout=120) for proc in procs]
            self.assertEqual(sorted(proc.returncode for proc in procs), [0, 2],
                             [err for _out, err in got])
            self.assertEqual(sum("anjir: seat-run: refused:" in err for _out, err in got), 1)
            executed = [row for row in self.harness.executed() if row["model"] == RACE_MODEL]
            refusals = [row for row in self.harness.refusals() if row["model"] == RACE_MODEL]
            self.assertEqual((len(executed), len(refusals)), (1, 1), (executed, refusals))
            self.assertTrue(any(name in refusals[0]["refusal_reason"]
                                for name in ("model-separation", "no-first-pass")), refusals[0])
            self.assertNotEqual(executed[0]["phase"], refusals[0]["phase"])

        with self.subTest(aspect="env, actor, address and harness_ref are preserved"):
            # SO2a §3.4/§3.5: the retired roster.toml is no longer a runtime source, so the seat and actor are
            # seeded into the served configuration user layer (`support.seed_config`) and removed afterwards.
            seeded = db.connect(self.ledger)
            try:
                seed_config(seeded, f'[actors.ana]\nname = "Ana"\nmodel = "{MODEL}"\n\n'
                                    '[seats.developer]\nnickname = "Dev"\nposition = "Developer"\n'
                                    'actors = ["ana"]\n')
                seed_fixture_competence(seeded, actors={"ana": MODEL})  # COMPETENCE R6: ana needs a ceiling
                try:
                    rc, out, err, log = self.cli(self.child("pass"), model=MODEL,
                                                 env=["ANTHROPIC_MODEL=explicit-value"],
                                                 harness_ref=["harness-session-1"])
                finally:
                    # the next subtest must not inherit this configuration's seats (the fixture seat stays)
                    seed_config(seeded, fixture_policy_text())
            finally:
                seeded.close()
            self.assertEqual(rc, 0, err)
            self.assertIn("actor=ana seat_address=developer@px8cli", out.splitlines()[0])
            self.assertIn("env=ANTHROPIC_MODEL", out.splitlines()[0])
            row = self.row_for(log)
            self.assertEqual((row["actor"], row["seat_address"], row["harness_ref"]),
                             ("ana", "developer@px8cli", "harness-session-1"))
            payloads = self.harness.seen_payloads()
            self.assertEqual(payloads[-1]["env_names"], ["ANTHROPIC_MODEL"])
            self.assertEqual(payloads[-1]["env"]["ANTHROPIC_MODEL"], "explicit-value")
            self.assertNotIn("explicit-value", repr({key: row[key] for key in
                                                     ("command", "cwd", "log", "refusal_reason")}))

        with self.subTest(aspect="the child's raw status and the log verdict are preserved"):
            rc, out, err, log = self.cli(self.child("import sys; print('OK'); sys.exit(7)"))
            self.assertEqual(rc, 7, err)
            row = self.row_for(log)
            self.assertEqual((row["exit_code"], row["verdict"], row["verdict_line"]), (7, "error", "OK"))

        with self.subTest(aspect="an unreachable runner exits 2 and never spawns locally"):
            marker = os.path.join(self.root, "local-spawn")
            log = os.path.join(self.ops, "unreachable.log")
            argv = ["seat-run", "--slice=px8", "--phase=develop", "--seat=developer", "--model=m1",
                    f"--log={log}", f"--brief={self.brief}", "--",
                    *self.child(f"open({marker!r}, 'w').close()")]
            before = len(self.harness.spawns())
            rc, out, err = self._main(argv, self.repo,
                                      client=lambda: seat_runner.connect_runner(
                                          self.fixture_endpoint("norunner")))
            self.assertEqual(rc, 2, err)
            self.assertIn("unreachable", err)
            self.assertFalse(os.path.exists(marker), "the CLI spawned the command locally")
            self.assertFalse(os.path.exists(log))
            self.assertEqual(len(self.harness.spawns()), before)

        with self.subTest(aspect="routable preflight refusals name an unrecorded runner failure only in refuse mode"):
            marker = os.path.join(self.root, "refusal-local-spawn")
            before_rows, before_spawns = len(self.harness.rows()), len(self.harness.spawns())

            def refusal_argv(log):
                return ["seat-run", "--slice=px8", "--phase=develop", "--seat=developer", "--model=m1",
                        f"--log={log}", f"--brief={self.brief}", "--"]

            def execute_argv(log):
                return [*refusal_argv(log), *self.child("pass")]

            def assert_unrecorded(log, rc, err, existing=None):
                self.assertEqual(rc, 2, err)
                self.assertTrue(err.startswith("anjir: seat-run: refusal not recorded: "), err)
                if existing is None:
                    self.assertFalse(os.path.exists(log))
                else:
                    before_bytes, before_mtime_ns = existing
                    with open(log, "rb") as f:
                        self.assertEqual(f.read(), before_bytes)
                    self.assertEqual(os.stat(log).st_mtime_ns, before_mtime_ns)
                self.assertFalse(os.path.exists(marker))
                self.assertEqual((len(self.harness.rows()), len(self.harness.spawns())),
                                 (before_rows, before_spawns))

            def existing_log(log):
                with open(log, "wb") as f:
                    f.write(b"existing log must remain untouched\n")
                with open(log, "rb") as f:
                    return f.read(), os.stat(log).st_mtime_ns

            missing_log = os.path.join(self.ops, "refusal-unreachable.log")
            rc, out, err = self._main(refusal_argv(missing_log), self.repo,
                                      client=lambda: seat_runner.connect_runner(
                                          self.fixture_endpoint("missing")))
            assert_unrecorded(missing_log, rc, err)

            # The send seam is patched only after the client has opened the fixture-owned socket.  This pins
            # the refuse-mode initial-send branch without depending on a peer-close scheduling race.
            send_log = os.path.join(self.ops, "refusal-send-failed.log")
            with mock.patch.object(seat_runner, "_log"), \
                 mock.patch.object(seat_runner, "send_frame", side_effect=OSError("initial send failed")):
                rc, out, err = self._main(refusal_argv(send_log), self.repo)
            assert_unrecorded(send_log, rc, err)

            send_existing_log = os.path.join(self.ops, "refusal-send-existing.log")
            send_existing = existing_log(send_existing_log)
            with mock.patch.object(seat_runner, "_log"), \
                 mock.patch.object(seat_runner, "send_frame", side_effect=OSError("initial send failed")):
                rc, out, err = self._main(refusal_argv(send_existing_log), self.repo)
            assert_unrecorded(send_existing_log, rc, err, existing=send_existing)

            dropped = self.fixture_endpoint("dropped")
            def drop_before_reply(conn):
                conn.sock.shutdown(socket.SHUT_RDWR)
                conn.sock.close()

            dropped_log = os.path.join(self.ops, "refusal-dropped.log")
            with mock.patch.object(seat_runner, "_log"), self.server(drop_before_reply, endpoint=dropped):
                rc, out, err = self._main(refusal_argv(dropped_log), self.repo,
                                          client=lambda: seat_runner.connect_runner(dropped))
            assert_unrecorded(dropped_log, rc, err)

            # `serve` has completely decoded the request before it calls this handler, so this closes only
            # after the whole refuse request was sent and deterministically exercises receive failure.
            after_request = self.fixture_endpoint("afterreq")
            def close_after_request(conn):
                conn.sock.shutdown(socket.SHUT_RDWR)
                conn.sock.close()

            receive_log = os.path.join(self.ops, "refusal-receive-failed.log")
            with mock.patch.object(seat_runner, "_log"), self.server(close_after_request, endpoint=after_request):
                rc, out, err = self._main(refusal_argv(receive_log), self.repo,
                                          client=lambda: seat_runner.connect_runner(after_request))
            assert_unrecorded(receive_log, rc, err)

            receive_existing_log = os.path.join(self.ops, "refusal-receive-existing.log")
            receive_existing = existing_log(receive_existing_log)
            with mock.patch.object(seat_runner, "_log"), self.server(close_after_request, endpoint=after_request):
                rc, out, err = self._main(refusal_argv(receive_existing_log), self.repo,
                                          client=lambda: seat_runner.connect_runner(after_request))
            assert_unrecorded(receive_existing_log, rc, err, existing=receive_existing)

            execute_log = os.path.join(self.ops, "execute-unreachable.log")
            rc, out, err = self._main(execute_argv(execute_log), self.repo,
                                      client=lambda: seat_runner.connect_runner(
                                          self.fixture_endpoint("execute")))
            self.assertEqual(rc, 2, err)
            self.assertIn("unreachable", err)
            self.assertNotIn("refusal not recorded", err)
            self.assertFalse(os.path.exists(execute_log))
            self.assertEqual((len(self.harness.rows()), len(self.harness.spawns())),
                             (before_rows, before_spawns))

            # Execute-mode initial-send failure is a transport diagnostic/status, never a traceback or
            # refuse-only diagnostic.
            execute_send_log = os.path.join(self.ops, "execute-send-failed.log")
            # The failed send must still close the connection and restore the caller's signal handlers.
            kept = []
            def keep_client():
                kept.append(seat_runner.connect_runner(after_request))
                return kept[0]
            watched = (signal.SIGINT, signal.SIGTERM, signal.SIGHUP)
            def sentinel(signum, frame):
                pass
            originals = {s: signal.signal(s, sentinel) for s in watched}
            self.addCleanup(lambda: [signal.signal(s, h) for s, h in originals.items()])
            # The fixture server is only a connect target; patched send_frame means no request reaches it.
            with mock.patch.object(seat_runner, "_log"), \
                 self.server(close_after_request, endpoint=after_request), \
                 mock.patch.object(seat_runner, "send_frame", side_effect=OSError("initial send failed")):
                rc, out, err = self._main(execute_argv(execute_send_log), self.repo, client=keep_client)
            for s in watched:
                self.assertIs(signal.getsignal(s), sentinel, s)
            self.assertEqual(len(kept), 1)
            self.assertEqual(kept[0].fileno(), -1)
            self.assertEqual(rc, 2, err)
            self.assertTrue(err.startswith("anjir: seat-run: runner connection lost: "), err)
            self.assertNotIn("refusal not recorded:", err)
            self.assertFalse(os.path.exists(execute_send_log))
            self.assertEqual((len(self.harness.rows()), len(self.harness.spawns())),
                             (before_rows, before_spawns))

            execute_receive_log = os.path.join(self.ops, "execute-receive-failed.log")
            with mock.patch.object(seat_runner, "_log"), self.server(close_after_request, endpoint=after_request):
                rc, out, err = self._main(execute_argv(execute_receive_log), self.repo,
                                          client=lambda: seat_runner.connect_runner(after_request))
            self.assertEqual(rc, 2, err)
            self.assertIn("anjir: seat-run: runner connection lost: ", err)
            self.assertNotIn("refusal not recorded", err)
            self.assertFalse(os.path.exists(execute_receive_log))
            self.assertEqual((len(self.harness.rows()), len(self.harness.spawns())),
                             (before_rows, before_spawns))

        with self.subTest(aspect="a malformed resume id keeps earlier preflight errors local"):
            calls = []
            def no_runner_request():
                calls.append("called")
                self.fail("a malformed --resume-run must not contact the runner")

            for name, command, extra, expected in (
                    ("no-command", [], (), "no command"),
                    ("bad-env", self.child("pass"), ("--env=NOT_ALLOWED=x",),
                     "--env name not allowed: NOT_ALLOWED")):
                with self.subTest(name=name):
                    log = os.path.join(self.ops, f"resume-{name}.log")
                    argv = ["seat-run", "--slice=px8", "--phase=develop", "--seat=developer", "--model=m1",
                            f"--log={log}", f"--brief={self.brief}", *extra,
                            "--resume-run=bad\nid", "--", *command]
                    before_rows = len(self.harness.rows())
                    rc, out, err = self._main(argv, self.repo, client=no_runner_request)
                    self.assertEqual(rc, 2, err)
                    self.assertEqual(err, f"anjir: seat-run: {expected}\n")
                    self.assertFalse(os.path.exists(log))
                    self.assertEqual(len(self.harness.rows()), before_rows)
            self.assertEqual(calls, [])

        with self.subTest(aspect="--brief is required and a single occurrence"):
            before = len(self.harness.spawns())
            rc, out, err, log = self.cli(self.child("pass"), brief=False)
            self.assertEqual(rc, 2)
            self.assertIn("--brief", err)
            rc, out, err, log = self.cli(self.child("pass"), log=os.path.join(self.ops, "twice.log"),
                                         extra=[f"--brief={self.brief}"])
            self.assertEqual(rc, 2)
            self.assertIn("--brief given twice", err)
            rc, out, err, log = self.cli(self.child("pass"), brief=os.path.join(self.root, "absent.md"))
            self.assertEqual(rc, 2)
            self.assertIn("brief", err)
            self.assertEqual(len(self.harness.spawns()), before)

        with self.subTest(aspect="the CLI subprocess reaches the fixture runner"):
            run, log = self.harness.run_cli(self.harness.command("print('OK')"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertTrue(run.stdout.startswith("seat-run r-"), run.stdout)
            self.assertEqual(self.harness.executed()[-1]["verdict"], "ok")
            self.assertEqual(self.harness.executed()[-1]["log"], log)

    def child(self, code):
        """A recognized-basename harness double that execs the real python child (no production bypass)."""
        return self.harness.command(code)

    def seed_first_pass(self, model, serial="000001"):
        """One ended executed `first-pass` row, so the `qa` phase guard has a real history to compare."""
        conn = sqlite3.connect(self.ledger)
        try:
            conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                         "started_at,ended_at,kind) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
                         (f"r-seeded{serial}", "px8", "first-pass", "reviewer", model, "px8cli", "claude",
                          self.repo, os.path.join(self.ops, f"seed-{serial}.log"), 1.0, 2.0, "seat"))
            conn.commit()
        finally:
            conn.close()

# =========================================================================================================
# PX8 Task 10 (R4, R16, R17; AC13, AC14): run areas, Pi continuation and the suite's own temp paths.
# Every area/control/profile/ledger/socket path is below this test's owned TMPDIR; no test binds, connects to
# or creates a production path, starts a real backend or the real daemon, and every fixture child is recorded,
# terminated and asserted gone.
# =========================================================================================================
class AreaLifecycleTest(OrchestrationTest):
    def test_area_lifecycle(self):
        """Spec §14/AC13: two project areas, unsafe prefixes, exclusive mkdir, owner/0700/ancestors, full ids."""
        with self.subTest(aspect="two projects get two canonical exclusive uid/0700 areas"):
            self.reset()
            first = seat_runner.allocate_area("alpha-0001" + "x" * 20, "r-" + "1" * 12, "darwin")
            second = seat_runner.allocate_area("beta-0002" + "y" * 20, "r-" + "2" * 12, "darwin")
            self.assertNotEqual(first, second)
            self.assertEqual(os.path.dirname(os.path.dirname(first)), self.roots.area_root)
            self.assertEqual(os.path.basename(os.path.dirname(first)), "alpha-00")
            self.assertEqual(os.path.basename(os.path.dirname(second)), "beta-000")
            self.assertEqual(os.path.basename(first), "r-" + "1" * 12)
            for path in (first, second):
                info = os.lstat(path)
                self.assertTrue(stat.S_ISDIR(info.st_mode), path)
                self.assertEqual(stat.S_IMODE(info.st_mode), 0o700, path)
                self.assertEqual(info.st_uid, os.getuid(), path)
                parent = os.path.dirname(path)
                self.assertEqual(stat.S_IMODE(os.lstat(parent).st_mode), 0o700, parent)
                self.assertEqual(os.lstat(parent).st_uid, os.getuid(), parent)
                self.assertEqual(os.path.realpath(path), os.path.abspath(path))

        with self.subTest(aspect="an unsafe project-id prefix is refused, never interpolated"):
            for bad in ("", "../x", "/abs/path", "a/b", "..", ".", "a\\b", "a\nb", "a b", "a\x00b", "-lead"):
                with self.subTest(prefix=bad):
                    error = self._refusal(lambda bad=bad: seat_runner.allocate_area(
                        bad, "r-" + "3" * 12, "darwin"))
                    self.assertIn("prefix", str(error))
            self.assertFalse(os.path.exists(os.path.join(self.roots.area_root, "..", "x")),
                             "an unsafe prefix must never create a path outside the area root")

        with self.subTest(aspect="an existing area is a collision and is never reused"):
            self.reset()
            run_id = "r-" + "4" * 12
            path = seat_runner.allocate_area(self.project, run_id, "darwin")
            marker = os.path.join(path, "first-run")
            with open(marker, "w", encoding="utf-8") as handle:
                handle.write("keep")
            error = self._refusal(lambda: seat_runner.allocate_area(self.project, run_id, "darwin"))
            self.assertIn("exists", str(error))
            self.assertTrue(os.path.isfile(marker), "the collision must not remove the existing run's area")
            # A different run id in the same project prefix still succeeds: a prefix collision never mixes runs.
            other = seat_runner.allocate_area(self.project, "r-" + "5" * 12, "darwin")
            self.assertEqual(os.path.dirname(other), os.path.dirname(path))
            self.assertNotEqual(other, path)

        with self.subTest(aspect="a symlinked or foreign-owned ancestor refuses"):
            self.reset()
            alias_root = os.path.join(self.root, "alias-root")
            os.makedirs(alias_root)
            os.symlink(alias_root, os.path.join(self.roots.area_root, "symlink-"))
            error = self._refusal(lambda: seat_runner.allocate_area(
                "symlink-" + "z" * 20, "r-" + "6" * 12, "darwin"))
            self.assertIn("symlink", str(error))
            real_owner = seat_runner._owner_uid
            try:
                seat_runner._owner_uid = lambda path: os.getuid() + 1
                error = self._refusal(lambda: seat_runner.allocate_area(
                    "foreign-" + "z" * 20, "r-" + "7" * 12, "darwin"))
            finally:
                seat_runner._owner_uid = real_owner
            self.assertIn("owned by uid", str(error))

        with self.subTest(aspect="the stored row keys are the full project id and this run's own id"):
            self.reset()
            conn = self.call(self.payload())
            self.assertEqual(conn.frames[0][0], "accepted", conn.frames)
            row = self.ledger_row(conn.run_id)
            self.assertEqual(row["id"], conn.run_id)
            self.assertEqual(row["project_id"], self.project, "the row keeps the full project id, not a prefix")
            self.assertEqual(os.path.basename(os.path.realpath(row["run_area"])), row["id"])
            self.assertEqual(os.path.dirname(os.path.dirname(os.path.realpath(row["run_area"]))),
                             self.roots.area_root)
            self.assertEqual(os.path.basename(os.path.dirname(os.path.realpath(row["run_area"]))),
                             self.project[:8])
            # Two runs of two projects never share an area, even under one runner and one ledger.
            other_repo = os.path.join(self.root, "repo2")
            os.makedirs(other_repo)
            self.git(other_repo, "init", "-q")
            self.write(os.path.join(other_repo, ".anjir", "project.toml"), 'schema=1\nid="otherproj"\n')
            self.git(other_repo, "add", "-A")
            self.git(other_repo, "commit", "-q", "-m", "root")
            other_ops = os.path.join(other_repo, ".devrun", self.slice)
            os.makedirs(os.path.join(other_ops, "briefs"))
            other_brief = os.path.join(other_ops, "briefs", "seat.md")
            data = ("# brief\n\n## Scope and writable root\n\n" f"writable-root: {other_repo}\n").encode()
            with open(other_brief, "wb") as handle:
                handle.write(data)
            other = self.call(self.payload(cwd=other_repo, project_id="otherproj",
                                           brief_path=other_brief,
                                           brief_sha256=__import__("hashlib").sha256(data).hexdigest(),
                                           log=os.path.join(other_ops, "run.log")))
            self.assertEqual(other.frames[0][0], "accepted", other.frames)
            first_area = os.path.realpath(self.ledger_row(conn.run_id)["run_area"])
            second_area = os.path.realpath(self.ledger_row(other.run_id)["run_area"])
            self.assertNotEqual(first_area, second_area)
            self.assertNotEqual(os.path.dirname(first_area), os.path.dirname(second_area),
                                "two projects never share a project-prefix directory")
            # Every ancestor of both areas is a real directory owned by this uid.
            for area in (first_area, second_area):
                probe = area
                while probe and probe != self.roots.area_root:
                    self.assertFalse(os.path.islink(probe), probe)
                    self.assertEqual(os.lstat(probe).st_uid, os.getuid(), probe)
                    probe = os.path.dirname(probe)

    def _refusal(self, fn):
        """Run one call and return the AnjirError it raised (a wrong exception becomes a named assertion)."""
        try:
            fn()
        except seat_runner.AnjirError as error:
            self.assertEqual(error.code, 2, error)
            return error
        except BaseException as error:  # noqa: BLE001 -- asserted next
            self.fail(f"expected AnjirError(2), got {error!r}")
        self.fail("the call was accepted instead of refused")


class HostPolicyTest(OrchestrationTest):
    """ROSTER R7/AC7: the host runner admits a launch only for a selected seat, an exact allowed model id and an
    effective matching actor; `--override` never reaches it and no child starts on a refusal."""

    def seed(self, text):
        conn = db.connect(self.ledger)
        try:
            seed_config(conn, text)
        finally:
            conn.close()

    def select(self, text):
        """A project selection pointer for the runner's `config.effective` read."""
        path = os.path.join(self.root, "selection.toml")
        self.write(path, text)
        conn = sqlite3.connect(self.ledger)
        try:
            conn.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at, origin) VALUES(?,?,?,NULL)",
                         (self.project, path, time.time()))
            conn.commit()
        finally:
            conn.close()

    def assert_policy_refusal(self, payload, *needles):
        before = len(self.spawns)
        sentinel = self.sentinel_text()
        conn = self.call(payload)
        self.assertEqual(conn.frames[-1][0], "refused", conn.frames)
        reason = conn.frames[-1][1]["reason"]
        self.assertEqual(conn.frames[-1][1]["status"], 2)
        self.assertTrue(reason.startswith("seat-policy: "), reason)
        for needle in needles:
            self.assertIn(needle, reason)
        self.assertNotIn("override", reason, "a policy refusal offers no override")
        self.assertEqual(len(self.spawns), before, "a refused launch starts no model child")
        self.assertEqual(self.sentinel_text(), sentinel)
        recorded = [row for row in self.rows() if row["id"] == conn.frames[-1][1]["run_id"]]
        self.assertEqual([(row["kind"], row["refusal_reason"]) for row in recorded], [("refusal", reason)])
        self.assertEqual([row for row in self.rows() if row["kind"] in (None, "seat")], [])
        return conn

    def test_permitted_independent_substitute_succeeds(self):
        for seat, phase in (("plan-reviewer", "plan"), ("spec-reviewer", "spec"), ("fabian", "spec")):
            self.reset()
            conn = self.call(self.payload(seat=seat, phase=phase))
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), (seat, conn.frames))
            row = self.ledger_row(conn.run_id)
            self.assertEqual((row["seat"], row["actor"]), (seat_names.canonical(seat), "sol"))
            self.assertEqual(row["seat_address"], f"{seat_names.canonical(seat)}@{self.project}")

    def test_disallowed_models_refuse_with_and_without_override(self):
        for model in ("evil/gpt-6.1-sol", "gpt-6.1-sol", "openai/gpt-6.1-sol-x", "OPENAI/GPT-6.1-SOL",
                      "openai/gpt-6.1-mini"):
            for override in (None, "why"):
                with self.subTest(model=model, override=override):
                    self.reset()
                    self.assert_policy_refusal(
                        self.payload(seat="plan-reviewer", phase="plan", model=model, override=override,
                                     argv=["claude", "-p", "--model", model, "--permission-mode", "acceptEdits"]),
                        f"seat plan-reviewer requested model {model} is not permitted",
                        "permitted models: claude-opus-5-5, openai/gpt-6.1-sol", "available actors: opus (claude-opus-5-5)")
        # the O policy (Opus only) refuses a model that other seats permit
        self.reset()
        self.assert_policy_refusal(self.payload(seat="senior-advisor", phase="plan"),
                                   "seat senior-advisor requested model openai/gpt-6.1-sol is not permitted",
                                   "permitted models: claude-opus-5-5")

    def test_unknown_excluded_and_filtered_seats_refuse(self):
        self.reset()
        self.assert_policy_refusal(self.payload(seat="ghost"), "seat ghost is not a selected seat of this project")
        self.assert_policy_refusal(self.payload(seat="reviewer", override="why"),
                                   "seat reviewer is not a selected seat of this project")
        # a seat excluded by the project selection
        self.select(f'schema=1\nid="{self.project}"\nseats=["spec-writer"]\n')
        self.assert_policy_refusal(self.payload(seat="plan-reviewer", phase="plan", override="why"),
                                   "seat plan-reviewer is not a selected seat of this project")
        # the matching actor filtered out by the selection: the model is permitted, no actor remains
        self.select(f'schema=1\nid="{self.project}"\nactors=["opus"]\n')
        self.assert_policy_refusal(self.payload(seat="plan-reviewer", phase="plan", override="why"),
                                   "seat plan-reviewer has no effective actor for requested model openai/gpt-6.1-sol",
                                   "available actors: opus (claude-opus-5-5)")

    def test_policy_changed_between_precheck_and_insertion_is_refused_and_keeps_the_area(self):
        self.reset()
        changed = []

        def hook():
            changed.append(True)
            self.select(f'schema=1\nid="{self.project}"\nseats=["spec-writer"]\n')

        with mock.patch.object(seat_recorder, "pf_before_spawn_hook", hook):
            conn = self.call(self.payload(seat="plan-reviewer", phase="plan"))
        self.assertEqual(changed, [True], "the first admission passed and the configuration then changed")
        self.assertEqual(conn.frames[-1][0], "refused", conn.frames)
        self.assertIn("seat-policy: seat plan-reviewer is not a selected seat of this project",
                      conn.frames[-1][1]["reason"])
        self.assertNotIn("override", conn.frames[-1][1]["reason"])
        self.assertEqual(self.spawns, [])
        rows = self.rows()
        self.assertEqual([row["kind"] for row in rows], ["refusal"], rows)
        self.assertEqual(rows[0]["run_area"],
                         os.path.realpath(seat_sandbox.area_path(self.project, rows[0]["id"], self.platform)))
        self.assertTrue(os.path.isdir(rows[0]["run_area"]), "the refused launch's run area was removed")


class PiContinuationTest(OrchestrationTest):
    def test_pi_continuation(self):
        """Spec §5/§14, AC13: A->B->C stay at A's stored effective directory; every bad resume refuses."""
        pi = ["pi", "-p", "--model", PF_MODEL]
        pi_continue = ["pi", "-p", "-c", "--model", PF_MODEL]

        with self.subTest(aspect="a new Pi run stores its own area's pi-session"):
            self.reset()
            conn = self.call(self.payload(argv=pi))
            self.assertEqual((conn.frames[0][0], conn.frames[-1][0]), ("accepted", "finished"), conn.frames)
            row = self.ledger_row(conn.run_id)
            self.assertEqual(row["command"], "pi")
            expected = os.path.join(os.path.realpath(row["run_area"]), "pi-session")
            self.assertEqual(row["pi_session_dir"], expected)
            # F16l: Pi 1.3.0 reads PI_CODING_AGENT_SESSION_DIR (dist/config.js:477), so that is the name the
            # child env must carry; the old PI_SESSION_DIR moved nothing and is not passed at all.
            self.assertEqual(self.spawns[0]["kwargs"]["env"]["PI_CODING_AGENT_SESSION_DIR"], expected)
            self.assertNotIn("PI_SESSION_DIR", self.spawns[0]["kwargs"]["env"])
            self.assertTrue(os.path.isdir(expected), "a new Pi run's session directory is created")
            # A new Pi run does not grant a resume directory (its own area already covers pi-session).
            self.assertNotIn("resume", {grant["id"] for grant in self._expanded(conn.run_id)})

        with self.subTest(aspect="A->B->C all continue at A's stored effective directory"):
            self.reset()
            first = self.call(self.payload(argv=pi))
            a_dir = self.ledger_row(first.run_id)["pi_session_dir"]
            with open(os.path.join(a_dir, "session.jsonl"), "w", encoding="utf-8") as handle:
                handle.write("{}\n")
            second = self.call(self.payload(argv=pi_continue, resume_run=first.run_id,
                                            log=os.path.join(self.ops, "b.log")))
            self.assertEqual(second.frames[0][0], "accepted", second.frames)
            b_row = self.ledger_row(second.run_id)
            self.assertEqual(b_row["pi_session_dir"], a_dir, "B follows A's stored directory")
            self.assertNotEqual(os.path.realpath(b_row["run_area"]), os.path.dirname(a_dir))
            self.assertEqual(self.spawns[-1]["kwargs"]["env"]["PI_CODING_AGENT_SESSION_DIR"], a_dir)
            # Only the stored directory is granted, not B's own area's pi-session.
            resume = {g["id"]: g for g in self._expanded(second.run_id)}["resume"]
            self.assertEqual(resume["path"], os.path.realpath(a_dir))
            third = self.call(self.payload(argv=pi_continue, resume_run=second.run_id,
                                           log=os.path.join(self.ops, "c.log")))
            self.assertEqual(third.frames[0][0], "accepted", third.frames)
            c_row = self.ledger_row(third.run_id)
            self.assertEqual(c_row["pi_session_dir"], a_dir, "C continues at A's directory through B")

        with self.subTest(aspect="missing, empty, foreign, active, non-Pi and moved resumes refuse"):
            self.reset()
            first = self.call(self.payload(argv=pi))
            a_dir = self.ledger_row(first.run_id)["pi_session_dir"]
            with open(os.path.join(a_dir, "session.jsonl"), "w", encoding="utf-8") as handle:
                handle.write("{}\n")

            def refused(payload, needle):
                before = len(self.spawns)
                sentinel = self.sentinel_text()
                try:
                    conn = self.call(payload)
                except BaseException as error:  # noqa: BLE001 -- asserted as a named failure next
                    # A resume refusal is a `refused` frame, never an exception escaping `handle_request`
                    # (a missing stored directory must not surface as FileNotFoundError from the check itself).
                    self.fail(f"the resume refusal for {needle!r} escaped as {error!r} instead of a refused "
                              "frame")
                self.assertEqual(conn.frames[0][0], "refused", conn.frames)
                self.assertIn(needle, conn.frames[0][1]["reason"])
                self.assertEqual(len(self.spawns), before, "a refused continuation never spawns")
                self.assertEqual(self.sentinel_text(), sentinel,
                                 "a refused continuation never ran the harness")
                return conn

            refused(self.payload(argv=pi_continue, resume_run="r-" + "f" * 12,
                                 log=os.path.join(self.ops, "missing.log")), "no run row")
            # empty stored directory
            self._seed(run_id="r-" + "e" * 12, command="pi", pi_session_dir="")
            refused(self.payload(argv=pi_continue, resume_run="r-" + "e" * 12,
                                 log=os.path.join(self.ops, "empty.log")), "no stored session directory")
            # foreign project/slice/seat
            self._seed(run_id="r-" + "d" * 12, command="pi", pi_session_dir=a_dir, project_id="otherproj")
            refused(self.payload(argv=pi_continue, resume_run="r-" + "d" * 12,
                                 log=os.path.join(self.ops, "foreign.log")), "same-project")
            self._seed(run_id="r-" + "c" * 12, command="pi", pi_session_dir=a_dir, seat="reviewer")
            refused(self.payload(argv=pi_continue, resume_run="r-" + "c" * 12,
                                 log=os.path.join(self.ops, "seat.log")), "same-project")
            # active (not ended)
            self._seed(run_id="r-" + "b" * 12, command="pi", pi_session_dir=a_dir, ended_at=None)
            refused(self.payload(argv=pi_continue, resume_run="r-" + "b" * 12,
                                 log=os.path.join(self.ops, "active.log")), "is not an ended")
            # non-Pi
            self._seed(run_id="r-" + "a" * 12, command="claude", pi_session_dir=a_dir)
            refused(self.payload(argv=pi_continue, resume_run="r-" + "a" * 12,
                                 log=os.path.join(self.ops, "nonpi.log")), "Pi seat")
            # moved directory: the stored path no longer exists (spec §14's Trash move)
            moved = os.path.join(self.root, "trash", "moved-session")
            os.makedirs(moved)
            with open(os.path.join(moved, "session.jsonl"), "w", encoding="utf-8") as handle:
                handle.write("{}\n")
            self._seed(run_id="r-" + "9" * 12, command="pi", pi_session_dir=moved)
            shutil.rmtree(moved)
            refused(self.payload(argv=pi_continue, resume_run="r-" + "9" * 12,
                                 log=os.path.join(self.ops, "moved.log")), "is gone")
            # a directory with no regular *.jsonl
            empty_dir = os.path.join(self.root, "no-jsonl")
            os.makedirs(empty_dir)
            self._seed(run_id="r-" + "8" * 12, command="pi", pi_session_dir=empty_dir)
            refused(self.payload(argv=pi_continue, resume_run="r-" + "8" * 12,
                                 log=os.path.join(self.ops, "nojsonl.log")), "no regular *.jsonl")

        with self.subTest(aspect="conflicting env and flag forms still refuse before any continuation"):
            self.reset()
            first = self.call(self.payload(argv=pi))
            with open(os.path.join(self.ledger_row(first.run_id)["pi_session_dir"], "session.jsonl"), "w",
                      encoding="utf-8") as handle:
                handle.write("{}\n")
            for argv, needle in ((["-r"], "pi"), (["--resume"], "pi"), (["--session-dir=/x"], "pi"),
                                 (["-rc"], "pi")):
                conn = self.call(self.payload(argv=["pi", *argv, "-p", "hi"],
                                              resume_run=first.run_id,
                                              log=os.path.join(self.ops, "flag.log")))
                self.assertEqual(conn.frames[0][0], "refused", conn.frames)
                self.assertIn(needle, conn.frames[0][1]["reason"])
            # `-c` without resume, and resume without `-c`, are the coupling refusals.
            for argv, resume, needle in ((["pi", "-c", "-p", "hi"], None, "--resume-run"),
                                         (["pi", "-p", "hi"], first.run_id, "-c")):
                conn = self.call(self.payload(argv=argv, resume_run=resume,
                                              log=os.path.join(self.ops, "couple.log")))
                self.assertEqual(conn.frames[0][0], "refused", conn.frames)
                self.assertIn(needle, conn.frames[0][1]["reason"])
            # An alternate Pi directory env redirect refuses (spec §5), resume or not, under the names Pi
            # 1.3.0 actually reads and under the older names a caller may still carry.
            for name in ("PI_CODING_AGENT_SESSION_DIR", "PI_CODING_AGENT_DIR", "PI_SESSION_DIR",
                         "PI_CONFIG_DIR"):
                with self.subTest(env=name):
                    conn = self.call(self.payload(argv=pi, env={name: "/elsewhere"},
                                                  log=os.path.join(self.ops, f"env-{name}.log")))
                    self.assertEqual(conn.frames[0][0], "refused", conn.frames)
                    self.assertIn("write list", conn.frames[0][1]["reason"])
                    self.assertIn(name, conn.frames[0][1]["reason"])

    def test_roster_old_name_resume(self):
        """ROSTER R3/AC5: an ended old-name Pi run resumes through its canonical seat at its stored directory;
        a removed `reviewer` row, a different seat and a new run's recorded seat stay as specified."""
        pi = ["pi", "-p", "--model", PF_MODEL]
        pi_continue = ["pi", "-p", "-c", "--model", PF_MODEL]
        self.reset()
        first = self.call(self.payload(argv=pi, seat="ba", phase="spec"))
        self.assertEqual(first.frames[0][0], "accepted", first.frames)
        self.assertEqual(self.ledger_row(first.run_id)["seat"], "spec-reviewer",
                         "a new run records the canonical seat whatever spelling the request carried")
        a_dir = self.ledger_row(first.run_id)["pi_session_dir"]
        with open(os.path.join(a_dir, "session.jsonl"), "w", encoding="utf-8") as handle:
            handle.write("{}\n")
        # the same ended executed run, as an installation that predates the rename stored it
        old = first.run_id
        raw = sqlite3.connect(self.ledger)
        try:
            raw.execute("UPDATE seat_runs SET seat='ba' WHERE id=?", (old,))
            raw.commit()
        finally:
            raw.close()
        for spelling in ("spec-reviewer", "fabian"):
            conn = self.call(self.payload(argv=pi_continue, resume_run=old, seat=spelling, phase="spec",
                                          log=os.path.join(self.ops, f"old-{spelling}.log")))
            self.assertEqual(conn.frames[0][0], "accepted", (spelling, conn.frames))
            self.assertEqual(self.ledger_row(conn.run_id)["pi_session_dir"], a_dir,
                             "the resume keeps the stored original session directory")
        self.assertEqual(self.ledger_row(old)["seat"], "ba", "the stored spelling is never rewritten")
        for stored, requested, run, needle in (("qa", "spec-reviewer", "6", "same-project"),
                                               ("reviewer", "reviewer", "5", "seat-policy"),
                                               ("reviewer", "code-reviewer", "4", "same-project")):
            self._seed(run_id="r-" + run * 12, command="pi", pi_session_dir=a_dir, seat=stored)
            before = len(self.spawns)
            conn = self.call(self.payload(argv=pi_continue, resume_run="r-" + run * 12, seat=requested,
                                          phase="spec", log=os.path.join(self.ops, f"no-{run}.log")))
            self.assertEqual(conn.frames[0][0], "refused", (stored, requested, conn.frames))
            self.assertIn(needle, conn.frames[0][1]["reason"])
            self.assertEqual(len(self.spawns), before)
        # a removed `reviewer` row is never an automatic resume target, even when asked for by that very name
        probe = db.connect(self.ledger)
        try:
            with self.assertRaises(seat_runner.AnjirError) as caught:
                seat_runner.resolve_pi_session(probe, self.payload(argv=pi_continue, seat="reviewer",
                                                                   resume_run="r-" + "5" * 12), "unused")
        finally:
            probe.close()
        self.assertIn("same-project/slice/seat", str(caught.exception))

    def _seed(self, *, run_id, command, pi_session_dir, project_id=None, seat=None, ended_at=1.0):
        """Seed one ended seat row directly, for the resume-refusal matrix (never an executed run)."""
        conn = sqlite3.connect(self.ledger)
        try:
            conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                         "started_at,ended_at,kind,pi_session_dir,run_area) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                         (run_id, self.slice, "develop", seat or "developer", "m1",
                          self.project if project_id is None else project_id, command, self.repo,
                          os.path.join(self.ops, run_id + ".log"), 1.0, ended_at, "seat", pi_session_dir,
                          os.path.join(self.roots.area_root, self.project[:8], run_id)))
            conn.commit()
        finally:
            conn.close()

    def _expanded(self, run_id):
        """The expanded grants the fixture recorded for one run (from its stored write_list_json)."""
        row = self.ledger_row(run_id)
        self.assertIsNotNone(row, f"no row {run_id}")
        return json.loads(row["write_list_json"])["grants"]


class SuiteTmpdirTest(Base):
    def test_suite_tmpdir(self):
        """Spec §14/AC14: an outside-git TMPDIR, the byte budgets, and the five migrated socket fixtures."""
        tmpdir = os.environ.get("TMPDIR")
        self.assertTrue(tmpdir, "the suite requires TMPDIR (spec §14/AC14)")
        real = os.path.realpath(tmpdir).rstrip("/") + "/"
        with self.subTest(aspect="TMPDIR is outside every git tree"):
            proc = subprocess.run(["git", "-C", tmpdir, "rev-parse", "--show-toplevel"],
                                  capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=20)
            self.assertNotEqual(proc.returncode, 0,
                                f"TMPDIR {tmpdir} is inside the git tree {proc.stdout.strip()}")
        if not getattr(self, "_skip_budget_checks", False):
            with self.subTest(aspect="the command convention's byte bounds"):
                # Production area `/private/tmp/anjir/<8>/<r-12hex>/` is 42 bytes; spec §14 prints 43 with the
                # trailing-slash convention. The fixture TMPDIR cap keeps fixtures at or under that budget.
                production = os.path.join("/private/tmp/anjir", "a" * 8, "r-" + "0" * 12)
                self.assertEqual(len(os.fsencode(production)), 42)
                self.assertEqual(len(os.fsencode(production + "/")), 43)
                self.assertLessEqual(len(os.fsencode(real)), 43, real)
                self.assertLessEqual(len(os.fsencode(real)) + 9 + 51, 103, real)
        with self.subTest(aspect="an outside-seat fixture component and suffix stay inside the budget"):
            root = tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"])
            self.addCleanup(shutil.rmtree, root, True)
            component = os.sep + os.path.basename(root)
            self.assertLessEqual(len(os.fsencode(component)), 9, component)
            suffix = os.fsencode(os.path.join(root, "child", "anjir.sock"))[
                len(os.fsencode(os.path.realpath(os.environ["TMPDIR"]).rstrip("/"))):]
            self.assertLessEqual(len(suffix), 51, suffix)
            self.assertLessEqual(len(os.fsencode(os.path.join(root, "child", "anjir.sock"))), 103)
            self.assertTrue(fixture_socket(os.path.join(root, "child", "anjir.sock")))
            over = os.path.join(root, "x" * 120)
            with self.assertRaises(AssertionError):
                fixture_socket(over)
            # The adapter's own bind seam re-checks the same budget, so no fixture can bind out of bounds even
            # if a call site forgets to; an over-budget path is refused before the socket exists.
            from test_pi_adapter import _PiInjector
            with self.assertRaises(AssertionError):
                _PiInjector(over)
            self.assertFalse(os.path.lexists(over), "an over-budget fixture path must never be bound")
        with self.subTest(aspect="the five named socket fixtures keep the area and remove only their children"):
            # The area belongs to the caller. Each simulated fixture acquires a collision-free child before
            # writing. The retained seed is exclusively created and its cleanup registered before its first write.
            area = os.path.realpath(os.environ["TMPDIR"])
            os.makedirs(area, mode=0o700, exist_ok=True)
            retained = os.path.join(area, "adapters.sock")
            try:
                seed_fd = os.open(retained, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            except FileExistsError:
                pass
            else:
                self.addCleanup(lambda: os.path.lexists(retained) and os.unlink(retained))
                try:
                    handle = os.fdopen(seed_fd, "wb")
                except BaseException:
                    os.close(seed_fd)
                    raise
                with handle:
                    handle.write(b"preexisting retained contents")
            with open(retained, "rb") as handle:
                retained_bytes = handle.read()
            before = sorted(os.listdir(area))
            case = _CleanupCase()
            self.addCleanup(case.run_cleanups)
            with mock.patch.dict(os.environ, {"ANJIR_SEAT_RUN": "r-" + "0" * 12, "TMPDIR": area}):
                for tag in ("pi-adapter", "pi-send", "pi-register", "adapters", "verdicts"):
                    self.assertEqual(fixture_root(case, tag), area, "no extra random parent inside the area")
                    owned = tempfile.mkdtemp(prefix="", dir=area)
                    case.addCleanup(shutil.rmtree, owned, True)
                    path = fixture_socket(os.path.join(owned, "anjir.sock"))
                    with open(path, "w", encoding="utf-8") as handle:
                        handle.write(tag)
            self.assertTrue(os.path.isdir(area), "the run area must exist before the cleanups run")
            case.run_cleanups()
            self.assertTrue(os.path.isdir(area), "the run area must be retained after every fixture cleanup")
            self.assertEqual(sorted(os.listdir(area)), before,
                             "only collision-free fixture children are removed, never caller names")
            with open(retained, "rb") as handle:
                self.assertEqual(handle.read(), retained_bytes, "a pre-existing fixed name keeps its bytes")
        with self.subTest(aspect="no hard-coded /tmp socket root or PermissionError skip remains"):
            tests_dir = os.path.dirname(os.path.abspath(__file__))
            source = {}
            for name in ("test_pi_adapter.py", "test_send.py", "test_pi_register.py",
                         "test_adapters.py", "test_verdicts.py"):
                with open(os.path.join(tests_dir, name), encoding="utf-8") as handle:
                    source[name] = handle.read()
            for name in ("test_pi_adapter.py", "test_send.py", "test_pi_register.py"):
                self.assertNotIn('mkdtemp(dir="/tmp"', source[name], name)
                self.assertNotIn("anjir-pi-", source[name], f"{name} still names the old /tmp fixture prefix")
                self.assertIn("fixture_root(self", source[name], name)
            for name in ("test_pi_adapter.py", "test_pi_register.py"):
                # The three named Pi fixture set-ups and the adapter/injector binds must not keep the incidental
                # skip branches (spec §14/AC14: a fixture bind failure is a test failure).
                self.assertNotIn("sandbox denies bind()", source[name], f"{name} keeps an incidental skip")
                self.assertIn("fixture_socket(", source[name], f"{name} has no byte-checked bind")
            for name, method in (("test_adapters.py", "test_claude_deliver_over_socket"),
                                 ("test_verdicts.py", "test_liveness_for_orphans")):
                body = self._method_source(source[name], method)
                self.assertNotIn('"/tmp"', body, f"{name}:{method} still binds under /tmp")
                self.assertNotIn("skipTest", body, f"{name}:{method} still has an incidental skip")
                self.assertIn("fixture_root(self", body, f"{name}:{method} has no TMPDIR-owned root")
                self.assertIn("fixture_socket(", body, f"{name}:{method} has no byte-checked bind")
                self.assertIn("addCleanup", body, f"{name}:{method} removes no owned socket file")

    def test_suite_tmpdir_seed_cleanup_on_write_failure(self):
        """The exclusively acquired retained seed is unlinked even when its first write cannot start."""
        import unittest
        area = tempfile.mkdtemp(dir=os.environ["TMPDIR"])
        self.addCleanup(shutil.rmtree, area, True)
        result = unittest.TestResult()
        inner = SuiteTmpdirTest("test_suite_tmpdir")
        inner._skip_budget_checks = True  # The owned inner child is longer than a caller's 43-byte seat area.
        with mock.patch.dict(os.environ, {"TMPDIR": area}), \
             mock.patch("test_seat_runner.os.fdopen", side_effect=OSError("injected seed write failure")):
            inner.run(result)
        self.assertIn("injected seed write failure", "\n".join(text for _, text in result.errors))
        self.assertFalse(os.path.lexists(os.path.join(area, "adapters.sock")))

    @staticmethod
    def _method_source(text, name):
        """The exact source segment of one top-level method in a test module (AST, not a text search)."""
        import ast
        tree = ast.parse(text)
        for node in ast.walk(tree):
            if isinstance(node, ast.FunctionDef) and node.name == name:
                return ast.get_source_segment(text, node)
        raise AssertionError(f"method {name} not found")


class BuildNoticeTest(RunnerTest):
    """MP2 revision 4 (R4, R5): an installed client notices a newer build and is served anyway.

    The client side is the production one: `installed_build` applies R5's rule (the wrapper-exported `REPO` equals
    this process's package root) and `build_notice` compares that with the digest the daemon published in
    `runner.json`. The daemon here is a real `serve` at this test's fixture endpoint, and the record it publishes
    is edited in place to stand for a runner that is still serving an older build. `REPO`, the endpoint and the
    ledger all stay inside the owned TMPDIR, so no test reads a real installation.
    """

    def checkout(self, tag, *, change=False):
        """A checkout-shaped root holding exactly the manifest inputs, optionally with changed bytes."""
        root = os.path.join(self.root, "co-" + tag)
        shutil.copytree(os.path.join(REPO, "anjirlib"), os.path.join(root, "anjirlib"))
        os.makedirs(os.path.join(root, "scripts"), exist_ok=True)
        for name in ("capacity.sh", "quota_lib.py"):
            shutil.copy2(os.path.join(REPO, "scripts", name), os.path.join(root, "scripts", name))
        if change:
            with open(os.path.join(root, "anjirlib", "core", "built_later.py"), "w", encoding="utf-8") as handle:
                handle.write("MARK = 'a newer build'\n")
        return root

    def republish(self, **fields):
        """Rewrite the fixture daemon's `runner.json`, as a runner that keeps serving its own build would not."""
        record = seat_runner.read_runner_record(self.endpoint)
        record.update(fields)
        seat_runner._write_record(self.endpoint, record)

    def as_installed(self, root):
        """Make this process look like an installed client of `root`: its marker and its package root."""
        return mock.patch.dict(os.environ, {"REPO": os.path.realpath(root)}), \
            mock.patch.object(seat_runner, "_source_root", lambda: os.path.realpath(root)), \
            mock.patch.object(seat_runner, "runner_code_digest",
                              lambda: runner_bootstrap.code_digest(os.path.realpath(root)))

    def serve_once(self):
        """One real client call (`seat_recorder.request_run`) over the real `serve`; returns status and stderr."""
        payload = seat_payload(db_path=os.path.join(self.root, "ledger", "state.db"))
        os.makedirs(os.path.dirname(payload["db_path"]), exist_ok=True)
        out, err = io.BytesIO(), io.BytesIO()
        with mock.patch.object(seat_recorder, "_runner_client",
                               lambda: seat_runner.connect_runner(self.endpoint)):
            status = seat_recorder.request_run(payload, io.BytesIO(b""), out, err)
        return status, err.getvalue().decode("utf-8")

    def test_mp2_build_notice(self):
        """The notice appears exactly when the builds differ, for installed clients only, and never refuses."""

        def answer(conn):
            conn.refuse("fixture refusal")

        # The uid-wide endpoint is a single production name; the fixture daemon stands in for it here.
        endpoint = mock.patch.object(seat_runner, "default_endpoint", lambda uid=None, platform=None: self.endpoint)
        endpoint.start()
        self.addCleanup(endpoint.stop)
        with self.server(answer) as server, mock.patch.object(seat_runner, "_log"):
            running = seat_runner.read_runner_record(self.endpoint)["code_digest"]

            with self.subTest(aspect="the daemon publishes the digest of the build it loaded"):
                self.assertEqual(running, seat_runner.runner_code_digest())

            with self.subTest(aspect="an installed client of the same build says nothing"):
                repo = os.path.realpath(REPO)
                marker, root, digest = self.as_installed(repo)
                with marker, root, digest:
                    self.assertIsNone(seat_runner.build_notice())
                    self.assertEqual(self.serve_once(), (2, "anjir: seat-run: fixture refusal\n"),
                                     "the same build prints the ordinary refusal and nothing else")

            with self.subTest(aspect="an installed client of another build is told once and still served"):
                later = self.checkout("later", change=True)
                self.republish(code_digest="0" * 64)  # this runner keeps serving the build it loaded
                marker, root, digest = self.as_installed(later)
                with marker, root, digest:
                    self.assertEqual(seat_runner.build_notice(), seat_runner.BUILD_NOTICE)
                    self.assertEqual(self.serve_once(),
                                     (2, seat_runner.BUILD_NOTICE + "\nanjir: seat-run: fixture refusal\n"),
                                     "exactly one notice line before the ordinary answer: no refusal, no retry")
                self.republish(code_digest=running)

            with self.subTest(aspect="a worktree, a third checkout and a bare script are not installed clients"):
                self.republish(code_digest="0" * 64)  # differs, so only R5's rule can suppress the line
                for repo in (os.path.join(self.root, "third"), "relative/checkout", ""):
                    with mock.patch.dict(os.environ, {"REPO": repo}):
                        self.assertIsNone(seat_runner.build_notice(), repo)
                self.assertIsNone(seat_runner.build_notice(), "no marker at all")
                self.assertEqual(self.serve_once(), (2, "anjir: seat-run: fixture refusal\n"))
                self.republish(code_digest=running)

            with self.subTest(aspect="an unknown runner identity prints nothing instead of guessing"):
                with mock.patch.object(seat_runner, "read_runner_record", return_value=None):
                    self.assertIsNone(seat_runner.build_notice())
                with mock.patch.object(seat_runner, "read_runner_record", return_value={"pid": 1}):
                    self.assertIsNone(seat_runner.build_notice())
                with mock.patch.object(seat_runner, "read_runner_record",
                                       side_effect=seat_runner.AnjirError("unreadable", 2)):
                    self.assertIsNone(seat_runner.build_notice())
                with mock.patch.object(seat_runner, "read_runner_record", side_effect=OSError("unreadable")):
                    self.assertIsNone(seat_runner.build_notice(),
                                      "an unreadable record never fails the command it was asked by")

            with self.subTest(aspect="`anjir status` shows the same fact, and only when it is true"):
                import anjirlib.cli.main as cli_main
                repo = os.path.realpath(REPO)
                self.republish(code_digest="0" * 64)
                marker, root, digest = self.as_installed(repo)
                with marker, root, digest:
                    differing = cli_main.status_text(self.conn, cwd=self.root, adapters={})
                self.republish(code_digest=running)
                with marker, root, digest:
                    equal = cli_main.status_text(self.conn, cwd=self.root, adapters={})
                self.assertIn("RUNNER  a newer build is installed; restart the runner when idle", differing)
                self.assertNotIn("RUNNER", equal)
            self.assertIsNone(server.error)


class _CleanupCase:
    """A minimal TestCase-shaped object that only collects `addCleanup` callables."""

    def __init__(self):
        self._cleanups = []

    def addCleanup(self, fn, *args, **kwargs):
        self._cleanups.append((fn, args, kwargs))

    def run_cleanups(self):
        while self._cleanups:
            fn, args, kwargs = self._cleanups.pop()
            fn(*args, **kwargs)

class _null:
    """A no-op context manager, so `_main`'s patch stack reads the same with or without a client override."""

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False
