"""PX8 Task 11 (R15, AC12): the seat hooks are silent, state-free no-ops before any input or state access.

`test_hook_noop` covers Task 11's AC12 paths. `test_cli_capture_distinguishes_finalizers` protects the
later F16v stderr-capture isolation: garbage from an earlier test stays outside the capture, while garbage
created by the hook itself is finalized inside it. Task 12 later grows this file to `test_pm_exec`,
`test_pm_registration`, `test_pm_policy` and `test_pm_refresh`.

The five hook entry points AC12 names are covered as subtests:

  * CLI `anjir session-start claude` and `anjir session-start codex` (`anjirlib/cli/main.py:489-490`);
  * CLI `anjir codex-stop` (`anjirlib/cli/main.py:492-505`);
  * the direct caller `handoffs.session_start_main` (`anjirlib/core/handoffs.py:511`);
  * the direct caller `outbox.codex_stop` (`anjirlib/core/outbox.py:206`).

Every suppressed path runs with `ANJIR_SEAT_RUN` nonempty and with *poison* doubles in place of stdin,
`cli.main.note_venv_was_broken`, `db.connect`/bootstrap, the caller-owned connection's `execute`, the hook
registration/lineage/outbox collaborators, the adapters and the clock. A poison records the access and then
raises, so a swallowed exception cannot hide a touch: the recorded list is the assertion channel. The test
also pins the positive half — with the tag empty or unset, the normal existing path runs (stdin is read, the
connection is used) — so a guard that suppresses unconditionally is caught.

No real subprocess, harness, runner, sandbox or seat run is started: the CLI is driven through the package's
`anjir.main` entry with injected stdin/stdout and `mock.patch`, and the direct callers receive injected
`stdin`/`env`/`adapters`/`now`.
"""
import contextlib
import gc
import io
import json
import os
import re
import sqlite3
import urllib.error
import warnings

from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _PoisonAccess, _seat_tag  # noqa: F401  underscore names skip the star import
import anjirlib.cli.main as cli_main
import anjirlib.core.db as core_db
import anjirlib.core.handoffs as handoffs
import anjirlib.core.handover as core_handover
from anjirlib.core.errors import AnjirError
import anjirlib.core.outbox as core_outbox
import anjirlib.core.sessions as sessions


SEAT_TAG = "r-000000000000"  # a realistic nonempty run id; any nonempty value must suppress


class HookNoopTest(Base):
    """AC12: poison stdin/db/bootstrap/hook paths, nonempty seat tag -> exit 0, no output, no input, no state."""

    def setUp(self):
        super().setUp()
        # A caller-owned connection the direct hooks must never touch. It is a real SQLite connection so an
        # accidental `execute`/`close` would succeed silently, which is why it is wrapped in a recorder.
        self.caller_conn = sqlite3.connect(":memory:")
        self.addCleanup(self.caller_conn.close)
        self.work = os.path.join(self.tmp.name, "w")
        os.makedirs(self.work, exist_ok=True)

    # ---- doubles ---------------------------------------------------------------------------------------
    def poison(self, log, label):
        return _PoisonAccess(log, label)

    def _cli(self, argv, *, tag, body="{}", log=None):
        """Drive `anjir.main` with poisoned stdin, a poisoned marker write and poisoned db/bootstrap seams."""
        log = [] if log is None else log
        out, err = io.StringIO(), io.StringIO()
        stdin = self.poison(log, "stdin")
        patches = [mock.patch.object(sys, "stdin", stdin),
                   mock.patch.object(cli_main, "note_venv_was_broken",
                                     side_effect=lambda *a, **k: log.append("note_venv_was_broken") or
                                     (_ for _ in ()).throw(AssertionError("seat hook wrote the venv marker"))),
                   mock.patch.object(core_db, "connect",
                                     side_effect=lambda *a, **k: log.append("db.connect") or
                                     (_ for _ in ()).throw(AssertionError("seat hook opened the database"))),
                   mock.patch.object(core_db, "db_path", side_effect=lambda *a, **k: "/nonexistent/anjir/state.db"),
                   mock.patch.object(handoffs, "session_start_main",
                                     side_effect=lambda *a, **k: log.append("handoffs.session_start_main") or
                                     (_ for _ in ()).throw(AssertionError("seat hook ran session_start_main"))),
                   mock.patch.object(core_outbox, "codex_stop",
                                     side_effect=lambda *a, **k: log.append("outbox.codex_stop") or
                                     (_ for _ in ()).throw(AssertionError("seat hook ran codex_stop")))]
        for p in patches:
            p.start()
            self.addCleanup(p.stop)
        # Drain pre-existing garbage before capture. Keep automatic collection off while the hook runs,
        # then collect hook-created garbage inside capture while the poison patches are still active.
        gc.collect()
        collector_was_enabled = gc.isenabled()
        if collector_was_enabled:
            gc.disable()
        try:
            with _seat_tag(tag), contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                try:
                    rc = anjir.main(list(argv))
                finally:
                    gc.collect()
        finally:
            if collector_was_enabled:
                gc.enable()
            for p in reversed(patches):
                p.stop()
        return rc, out.getvalue(), err.getvalue(), log, body

    # ---- the methods -----------------------------------------------------------------------------------
    def test_cli_capture_distinguishes_finalizers(self):
        """Earlier cycles stay out of err; a cycle the real hook seam creates is captured in err."""
        class DeferredWarning:
            def __init__(self, label):
                self.label = label
                self.cycle = self

            def __del__(self):
                warnings.warn(self.label, ResourceWarning)

        collector_was_enabled = gc.isenabled()
        try:
            with warnings.catch_warnings():
                warnings.simplefilter("always", ResourceWarning)
                gc.disable()
                DeferredWarning("earlier finalizer")
                outside = io.StringIO()
                with contextlib.redirect_stderr(outside):
                    rc, out, err, log, _ = self._cli(["codex-stop"], tag=SEAT_TAG)
                self.assertEqual((rc, out, err, log), (0, "", "", []))
                self.assertIn("earlier finalizer", outside.getvalue())

                original_get = os.environ.get
                created = False

                def hook_get(key, *args):
                    nonlocal created
                    if key == "ANJIR_SEAT_RUN" and not created:
                        created = True
                        DeferredWarning("hook finalizer")
                    return original_get(key, *args)

                with mock.patch.object(os.environ, "get", side_effect=hook_get):
                    rc, out, err, log, _ = self._cli(["codex-stop"], tag=SEAT_TAG)
                self.assertEqual((rc, out, log), (0, "", []))
                self.assertIn("hook finalizer", err)
        finally:
            if collector_was_enabled:
                gc.enable()
            else:
                gc.disable()

    def test_hook_noop(self):
        """AC12: with a nonempty seat tag every hook path is silent and touches no input/state/clock/adapter."""
        # 1. CLI session-start (both harnesses) and codex-stop: exit 0, no output, no access at all.
        for argv in (["session-start", "claude"], ["session-start", "codex"], ["codex-stop"]):
            with self.subTest(hook="CLI " + " ".join(argv)):
                rc, out, err, log, _ = self._cli(argv, tag=SEAT_TAG)
                self.assertEqual((rc, out, err), (0, "", ""),
                                 f"{argv} must be a silent exit-0 no-op inside a seat")
                self.assertEqual(log, [], f"{argv} touched {log} inside a seat")

        # 2. The same CLI hooks stay no-ops for a nonempty tag whose value is not a run-id shape, because
        #    suppression keys on "nonempty", never on parsing the tag.
        with self.subTest(hook="CLI session-start with an arbitrary nonempty tag"):
            rc, out, err, log, _ = self._cli(["session-start", "claude"], tag="x")
            self.assertEqual((rc, out, err, log), (0, "", "", []))

        # 3. Direct caller `handoffs.session_start_main`: poisoned stdin, poisoned connect/bootstrap and a
        #    poisoned marker/clock; the caller-owned connection is never passed in (it opens none).
        with self.subTest(hook="handoffs.session_start_main direct"):
            log = []
            stdin = self.poison(log, "stdin")
            with _seat_tag(SEAT_TAG), \
                 mock.patch.object(core_db, "connect",
                                   side_effect=lambda *a, **k: log.append("db.connect") or
                                   (_ for _ in ()).throw(AssertionError("seat hook opened the database"))), \
                 mock.patch.object(core_db, "suppress_deferred_warning",
                                   side_effect=lambda *a, **k: log.append("suppress_deferred_warning")), \
                 mock.patch.object(handoffs, "session_start",
                                   side_effect=lambda *a, **k: log.append("handoffs.session_start") or
                                   (_ for _ in ()).throw(AssertionError("seat hook ran session_start"))), \
                 contextlib.redirect_stdout(io.StringIO()) as out:
                rc = handoffs.session_start_main("claude", stdin=stdin, env=dict(os.environ))
            self.assertEqual(rc, 0)
            self.assertEqual(out.getvalue(), "")
            self.assertEqual(log, [], f"direct session_start_main touched {log} inside a seat")

        # 4. Direct caller `outbox.codex_stop` with a caller-owned connection: no adapter/clock/payload/state
        #    access, and the connection is neither used nor closed.
        with self.subTest(hook="outbox.codex_stop direct"):
            log = []
            touched = []

            class RecordingConn:
                """Wraps the caller-owned connection: any attribute access or execute is recorded."""

                def __getattr__(self, name):
                    touched.append(name)
                    raise AssertionError(f"seat hook touched the caller-owned connection ({name})")

            payload = self.poison(log, "payload")
            adapters = self.poison(log, "adapters")
            now = self.poison(log, "now")
            with _seat_tag(SEAT_TAG):
                core_outbox.codex_stop(RecordingConn(), payload, adapters=adapters, now=now)
            self.assertEqual(log, [], f"direct codex_stop touched {log} inside a seat")
            self.assertEqual(touched, [], f"direct codex_stop used the caller-owned connection ({touched})")

        # 5. The positive half: without the tag (unset) and with it empty, the normal path runs. The CLI
        #    reads stdin and reaches the real collaborator; the direct hooks read their input too.
        for tag in (None, ""):
            with self.subTest(positive="CLI codex-stop with no/empty tag", tag=tag):
                log = []
                # SO2a: the codex-stop arm closes its own connection, so each call gets a fresh one.
                with mock.patch.object(core_outbox, "codex_stop", return_value=None) as stop, \
                     mock.patch.object(core_db, "connect", side_effect=lambda *a, **k: anjir.connect(self.db)), \
                     mock.patch.object(sys, "stdin", io.StringIO("{}")), \
                     mock.patch.object(cli_main, "note_venv_was_broken"), \
                     _seat_tag(tag), contextlib.redirect_stdout(io.StringIO()), \
                     contextlib.redirect_stderr(io.StringIO()):
                    self.assertEqual(anjir.main(["codex-stop"]), 0)
                stop.assert_called_once()
                self.assertEqual(log, [])
            with self.subTest(positive="direct session_start_main with no/empty tag", tag=tag):
                seen = []
                # SO2a Fix 9: the hook closes its own connection, so each call gets a fresh one.
                with mock.patch.object(core_db, "connect", side_effect=lambda *a, **k: anjir.connect(self.db)), \
                     mock.patch.object(handoffs, "session_start", side_effect=lambda *a, **k: seen.append(a) or None), \
                     mock.patch.object(handoffs, "_handover_checks_callback"), \
                     mock.patch.object(core_db, "_checkpoint"), \
                     mock.patch.object(core_db, "suppress_deferred_warning"), \
                     mock.patch.object(core_db, "release_deferred_warning"), \
                     _seat_tag(tag), contextlib.redirect_stdout(io.StringIO()):
                    rc = handoffs.session_start_main(
                        "claude", stdin=io.StringIO(json.dumps({"session_id": "s1", "cwd": self.work,
                                                                "source": "startup"})),
                        env=dict(os.environ))
                self.assertEqual(rc, 0)
                self.assertTrue(seen, "without the seat tag the normal session_start path must run")
            with self.subTest(positive="direct codex_stop with no/empty tag", tag=tag):
                # A real ledger and real adapter double (no subprocess): the normal path registers the Codex
                # session, which is state the suppressed path must never write. Each tag case starts from an
                # empty sessions table so the assertion cannot pass on a row an earlier case left behind.
                fake = FakeCodex(started=time.time() - 60, model="unused")
                ad = {"claude": fake, "codex": fake}
                thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
                self.conn.execute("DELETE FROM sessions WHERE harness='codex'")
                with _seat_tag(tag), mock.patch.object(sessions, "project_id", return_value="p"), \
                     mock.patch.object(core_handover, "_handover_checks_safely"):
                    core_outbox.codex_stop(self.conn, {"session_id": thread, "turn_id": "t1", "cwd": self.work,
                                                      "model": "m"}, adapters=ad)
                self.assertEqual(
                    self.conn.execute("SELECT COUNT(*) FROM sessions WHERE harness='codex'").fetchone()[0], 1,
                    "without the seat tag the normal codex_stop path must register the Codex session")

# ---------------------------------------------------------------------------------------------------------
# Task 12 (R14, AC11): register the PM lifetime, then exec the sandboxed harness without terminal proxying.
#
# Four methods — `test_pm_exec`, `test_pm_registration`, `test_pm_policy`, `test_pm_refresh` — because Task 12's
# count delta is exactly +4 (plan line 203: "Count +4 (`test_pm_exec`, `test_pm_registration`, `test_pm_policy`,
# `test_pm_refresh`); cumulative +39, **857**").
#
# Every test runs against an *isolated fixture runner*: a real `serve()` on an endpoint below this test's owned
# short TMPDIR whose handler calls the real `seat_runner.handle_request` / `seat_runner.register_pm`, with every
# backend, process, ingestion and exec edge doubled at a Python seam (`runtime_roots`, `provision_grants`,
# `vps_capabilities`, `ingest_mac`, `ingest_trace`, `register_database`, `os.execvpe`). No sandbox backend,
# harness, terminal, production endpoint or real daemon is touched, and no test sends a descriptor to the runner
# for a PM registration.
# ---------------------------------------------------------------------------------------------------------
import hashlib
import shlex
import shutil
import socket
import stat
import subprocess
import tempfile
import threading
import time
import uuid

import anjirlib.core.account_guard as account_guard
import anjirlib.core.handover as core_handover
from anjirlib.core.errors import AnjirError
import anjirlib.core.occupancy as core_occupancy
import anjirlib.core.pm_launcher as pm_launcher
import anjirlib.core.seat_reports as seat_reports
import anjirlib.core.runner_bootstrap as runner_bootstrap
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_sandbox as seat_sandbox

GIT_ENV = {
    # A fixture git must never read the operator's global ignore/config: the operator's
    # `~/.gitignore_global` ignores `.anjir/`, which would silently drop the project file (and the commit).
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@t",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@t",
}
# Spec §13's exact register payload: kind/mode plus these eight keys, nothing else.
PM_PAYLOAD_KEYS = {"kind", "mode", "argv", "model", "project_id", "cwd", "project_root", "worktrees_root",
                   "db_path", "env"}
# Spec §13's exact `accepted` payload for a PM registration.
PM_RESPONSE_KEYS = {"run_id", "area", "profile_path", "sandbox_backend", "write_list_hash", "argv_prefix"}
PROFILE_EXECUTABLE = "claude-profile"

# The two recorded `/api/oauth/profile` shapes (LANE-PRUNE AC1/AC10). `A` is usable, `B` is not.
A = {"organization": {"subscription_status": "active", "billing_type": "stripe_subscription",
                      "organization_type": "claude_max"},
     "account": {"has_claude_max": True, "has_claude_pro": False}}
B = {"organization": {"subscription_status": "canceled", "billing_type": "none",
                      "organization_type": "claude_team"},
     "account": {"has_claude_max": False, "has_claude_pro": False}}

# The unpatched home seams, captured at import time (before any fixture patch): the daemon `--anjir-home` test
# needs the real resolver under `main`, while `PmFixture` patches both seams to its own home.
REAL_HOME, REAL_ANJIR_HOME = seat_runner._home, seat_runner._anjir_home


PM_ENV_DROP = ("CLAUDE_HOME", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_SESSION_DIR",
               "PI_CODING_AGENT_DIR", "PI_CONFIG_DIR", "PI_SESSION_DIR",
               "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME")


def clean_pm_env(base=None):
    """A PM environment without the shared fixture's harness-home redirects (spec §5 refuses those).

    The shared `Base` fixture points `CLAUDE_HOME`/`CODEX_HOME` at disposable directories so no test reads the
    operator's transcripts; the write list correctly refuses such a redirect. A PM test is not testing that
    refusal, so it starts from an environment without those keys.
    """
    env = {key: value for key, value in (os.environ if base is None else base).items()
           if key not in PM_ENV_DROP}
    return env


def pm_payload(repo, worktrees, ledger, project, argv=("claude", "--permission-mode", "acceptEdits"),
               model="m1", env=None):
    """One §13 register payload: no pid, area, run id or descriptor, because the runner derives those."""
    return {"kind": "pm-session", "mode": "register", "argv": list(argv), "model": model,
            "project_id": project, "cwd": repo, "project_root": repo, "worktrees_root": worktrees,
            "db_path": ledger, "env": clean_pm_env(env)}


class PmFixture(Base):
    """Owned git project, worktrees root, anjir home, ledger, and a real fixture runner on an owned endpoint."""

    def setUp(self):
        super().setUp()
        self.root = os.path.realpath(tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"]))
        self.addCleanup(shutil.rmtree, self.root, True)
        self.assertLessEqual(len(os.fsencode(os.path.realpath(os.environ["TMPDIR"]).rstrip("/") + "/")), 43)
        self.assertLessEqual(len(os.fsencode(os.sep + os.path.basename(self.root))), 9, self.root)
        self.home = os.path.join(self.root, "home")
        self.repo = os.path.join(self.root, "repo")
        self.worktrees = os.path.join(self.root, "wt")
        self.ledger_dir = os.path.join(self.root, "ledger")
        for path in (self.home, self.repo, self.worktrees, self.ledger_dir):
            os.makedirs(path, mode=0o700, exist_ok=True)
        self.ledger = os.path.join(self.ledger_dir, "state.db")
        self.git_env = {**os.environ, **GIT_ENV}
        self.git(self.repo, "init", "-q")
        self.write(os.path.join(self.repo, ".anjir", "project.toml"), 'schema=1\nid="pmproj"\n')
        self.git(self.repo, "add", "-A")
        self.git(self.repo, "commit", "-q", "-m", "root")
        self.project = "pmproj"
        self.roots = seat_sandbox.RuntimeRoots(
            area_root=os.path.join(self.root, "run", "anjir"),
            control_root=os.path.join(self.root, "run", "anjir-ctl"),
            profile_root=os.path.join(self.root, "run", "anjir"))
        self.endpoint = os.path.join(self.root, "sock")
        self.calls = []             # every patched edge, in call order
        self.payloads = []          # every register payload the fixture runner received
        self.requests = []          # (frame, fds) for every client-side request frame
        self.responses = []         # every response frame the client received
        self.ingests = []           # ("ingest_mac"|"ingest_trace", argument)
        self.registered_dbs = []
        self.execs = []             # (executable, argv, env) for every patched os.execvpe
        self.children = []
        # A PM environment without the shared fixture's CLAUDE_HOME/CODEX_HOME redirects: those are harness-home
        # overrides the write list refuses (spec §5), and a PM test is not testing that refusal here.
        self.env = clean_pm_env()
        self.env.update({"ANJIR_DB": self.ledger, "PX8_PM_SENTINEL": "secret-value-1234"})
        self.platform = "darwin"
        self.stop = threading.Event()
        self.server_error = []
        self._patch_all()
        self.server = threading.Thread(target=self._serve, name="pm-fixture-runner", daemon=True)
        self.server.start()
        self.addCleanup(self._stop_server)
        deadline = time.time() + 10
        while time.time() < deadline and not os.path.exists(seat_runner.runner_record_path(self.endpoint)):
            time.sleep(0.02)
        self.assertTrue(os.path.exists(seat_runner.runner_record_path(self.endpoint)),
                        f"the fixture runner never became ready: {self.server_error}")

    # -- fixture plumbing -------------------------------------------------------------------------------
    def git(self, path, *args):
        subprocess.run(["git", "-C", path, *args], check=True, capture_output=True, text=True, timeout=20,
                       env=self.git_env)

    @staticmethod
    def write(path, text):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(text)

    def patch(self, patcher):
        patcher.start()
        self.addCleanup(patcher.stop)
        return patcher

    def _serve(self):
        try:
            seat_runner.serve(self.endpoint, self.handler, self.stop)
        except BaseException as error:  # noqa: BLE001 -- surfaced by readiness and cleanup
            self.server_error.append(error)

    def handler(self, conn):
        """Record the payload, then run the real request handler for this connection."""
        self.payloads.append(conn.request["payload"])
        seat_runner.handle_request(conn.request, conn.fds, conn.peer, conn)

    def _stop_server(self):
        self.stop.set()
        self.server.join(30)
        self.assertFalse(self.server.is_alive(), "the fixture runner did not stop within 30 seconds")
        seat_runner._stop_pm_monitors(10)
        left = [t.name for t in threading.enumerate() if t.name.startswith("pm-")]
        self.assertEqual(left, [], f"a PM monitor thread outlived the test: {left}")
        for child in self.children:
            if child.poll() is None:
                child.kill()
            child.wait(timeout=10)

    def child(self):
        """A fixture process standing in for the PM's live pid (never a harness, never a sandbox)."""
        proc = subprocess.Popen([sys.executable, "-c", "import time\ntime.sleep(60)"],
                                stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                                stderr=subprocess.DEVNULL, start_new_session=True)
        self.children.append(proc)
        return proc

    def peer(self, pid=None):
        pid = os.getpid() if pid is None else int(pid)
        return (pid, os.getuid(), seat_runner._start_epoch(pid))

    # -- doubles ----------------------------------------------------------------------------------------
    def fake_ensure(self, *, python, anjir_home, endpoint=None):
        """Stand in for the bootstrap: record it and hand back a real socket to the fixture runner."""
        self.calls.append("ensure_runner")
        self.assertEqual(anjir_home, self.home, "the launcher bootstraps the runner for this installation")
        sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        sock.settimeout(10)
        sock.connect(self.endpoint)
        return sock

    def fake_exec(self, executable, argv, env):
        """The patched `os.execvpe`: record the direct exec instead of replacing this process."""
        self.calls.append("execvpe")
        self.execs.append((executable, list(argv), dict(env)))
        return None

    def fake_provision(self, expanded):
        self.calls.append("provision_grants")
        return []

    def fake_ingest_mac(self, conn, source):
        self.calls.append("ingest_mac")
        self.ingests.append(("ingest_mac", source))
        return []

    def fake_ingest_trace(self, conn, run):
        self.calls.append("ingest_trace")
        self.ingests.append(("ingest_trace", dict(run)))
        return []

    def poison_self_test(self, *args, **kwargs):
        self.calls.append("self_test")
        raise AssertionError("a PM registration must not run a seat self-test")

    def record_send(self, sock, frame, fds=()):
        if "verb" in frame:  # client-side request frames only; a response frame carries no verb
            self.calls.append("send_frame")
            self.requests.append((frame, tuple(fds)))
        return self.real_send(sock, frame, fds)

    def record_recv(self, sock, *, descriptors=0):
        frame, fds = self.real_recv(sock, descriptors=descriptors)
        if "response" in frame:
            self.responses.append(frame)
        return frame, fds

    def fake_close_row(self, conn, run_id, ended):
        self.calls.append("close_pm_row")
        return self.real_close(conn, run_id, ended)

    def _patch_all(self):
        self.patch(mock.patch.object(seat_sandbox, "runtime_roots", lambda platform: self.roots))
        self.patch(mock.patch.object(seat_sandbox, "provision_grants", self.fake_provision))
        self.patch(mock.patch.object(seat_sandbox, "vps_capabilities",
                                     lambda: list(seat_sandbox.TRACE_SYSCALLS)))
        self.patch(mock.patch.object(seat_sandbox, "self_test", self.poison_self_test))
        self.patch(mock.patch.object(seat_reports, "ingest_mac", self.fake_ingest_mac))
        self.patch(mock.patch.object(seat_reports, "ingest_trace", self.fake_ingest_trace))
        self.patch(mock.patch.object(seat_reports, "ensure_mac_recorder",
                                     lambda home: self.calls.append("ensure_mac_recorder") or {"pid": 1}))
        self.real_register = seat_reports.register_database
        self.patch(mock.patch.object(seat_reports, "register_database", self.fake_register_db))
        self.patch(mock.patch.object(seat_runner, "_platform", lambda: self.platform))
        self.patch(mock.patch.object(seat_runner, "_home", lambda: self.home))
        self.patch(mock.patch.object(seat_runner, "_anjir_home", lambda: self.home))
        self.patch(mock.patch.object(seat_runner, "_now", lambda: 1000.0))
        self.patch(mock.patch.object(seat_runner, "PM_POLL", 0.02))
        self.patch(mock.patch.object(pm_launcher, "_home", lambda: self.home))
        self.patch(mock.patch.object(pm_launcher, "_anjir_home", lambda: self.home))
        self.patch(mock.patch.object(seat_runner, "ensure_runner", self.fake_ensure))
        self.patch(mock.patch.object(os, "execvpe", self.fake_exec))
        self.real_send, self.real_recv = seat_runner.send_frame, seat_runner.recv_frame
        self.patch(mock.patch.object(seat_runner, "send_frame", self.record_send))
        self.patch(mock.patch.object(seat_runner, "recv_frame", self.record_recv))
        self.real_close = seat_runner._close_pm_row
        self.patch(mock.patch.object(seat_runner, "_close_pm_row", self.fake_close_row))
        # LANE-PRUNE R18: the launch guard reads a fresh profile; the default fixture answer is usable.
        self.patch(mock.patch.object(account_guard, "profile_reader", lambda config_dir: A))

    def fake_register_db(self, anjir_home, db_path):
        self.calls.append("register_database")
        self.registered_dbs.append(db_path)
        return self.real_register(anjir_home, db_path)

    # -- reads ------------------------------------------------------------------------------------------
    def row(self, run_id, ledger=None):
        path = ledger or self.ledger
        if not os.path.exists(path):
            return None
        conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True, timeout=5)
        conn.row_factory = sqlite3.Row
        try:
            found = conn.execute("SELECT * FROM seat_runs WHERE id=?", (run_id,)).fetchone()
            return None if found is None else dict(found)
        finally:
            conn.close()

    def rows(self, ledger=None):
        path = ledger or self.ledger
        conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True, timeout=5)
        conn.row_factory = sqlite3.Row
        try:
            return [dict(r) for r in conn.execute("SELECT * FROM seat_runs ORDER BY started_at, id")]
        finally:
            conn.close()

    def wait_row_ended(self, run_id, timeout=10):
        deadline = time.time() + timeout
        while time.time() < deadline:
            row = self.row(run_id)
            if row is not None and row["ended_at"] is not None:
                return row
            time.sleep(0.02)
        self.fail(f"PM row {run_id} never ended; last row: {self.row(run_id)}")

    def launch(self, argv=("claude", "--permission-mode", "acceptEdits"), model="m1", env=None):
        return pm_launcher.launch(list(argv), project_root=self.repo, worktrees_root=self.worktrees,
                                  model=model, env=dict(self.env if env is None else env))

    def expand(self, platform="darwin", area=None):
        return seat_sandbox.expand_policy(
            seat_sandbox.load_policy(), harness="claude", platform=platform, home=self.home,
            uid=os.getuid(), cwd=self.repo, project_id=self.project,
            area=area or os.path.join(self.roots.area_root, self.project[:8], "r-" + "0" * 12),
            main_repo=self.repo, worktrees=self.worktrees, pm=True)

    def assert_order(self, first, second, what):
        """Assert `first` was recorded before `second`, naming both edges (never a bare ValueError)."""
        self.assertIn(first, self.calls, f"{what}: {first} never ran ({self.calls})")
        self.assertIn(second, self.calls, f"{what}: {second} never ran ({self.calls})")
        self.assertLess(self.calls.index(first), self.calls.index(second), what)

    def accepted(self, index=-1):
        """The `accepted` response frame the client received, or a named failure."""
        accepted = [f for f in self.responses if f["response"] == "accepted"]
        self.assertTrue(accepted, f"the launcher never received an accepted frame: {self.responses}")
        return accepted[index]["payload"]

    def restart_runner(self):
        """Simulate a runner restart: stop this daemon's PM monitors, keeping the persisted rows."""
        seat_runner._stop_pm_monitors(10)


class PmExecTest(PmFixture):
    def test_pm_exec(self):
        """Spec §13: runner first, no descriptors, kernel peer identity, and a direct exec that keeps the tty."""
        with self.subTest(aspect="the runner is bootstrapped before the sandbox is prepared or exec'ed"):
            self.calls.clear()
            argv = ["claude", "--permission-mode", "acceptEdits", "--append-system-prompt", "hi"]
            self.assertEqual(self.launch(argv=argv), 0)
            for edge in ("ensure_runner", "send_frame", "provision_grants", "execvpe"):
                self.assertIn(edge, self.calls, f"{edge} missing from {self.calls}")
            self.assert_order("ensure_runner", "provision_grants",
                              "the runner must be bootstrapped outside the sandbox, before the PM list applies")
            self.assert_order("ensure_runner", "execvpe", "the runner is bootstrapped before the exec")
            self.assertNotIn("self_test", self.calls, "a PM registration runs no seat self-test")
            self.assertEqual(len(self.execs), 1,
                             f"a PM launch execs exactly once (got {len(self.execs)}); "
                             "the exec arguments are asserted below without printing the environment")
            executable, exec_argv, exec_env = self.execs[0]
            self.assertNotIn(" ", os.path.basename(executable), "the exec'ed program is a plain path")
            row = self.rows()[0]
            self.assertEqual(executable, exec_argv[0])
            self.assertEqual(os.path.basename(executable), "sandbox-exec")
            self.assertEqual(exec_argv[:2], [seat_sandbox.SANDBOX_EXEC, "-f"])
            profile = exec_argv[2]
            self.assertEqual(profile, os.path.join(os.path.realpath(row["run_area"]), "seat.sb"))
            self.assertTrue(os.path.isfile(profile), f"the PM profile {profile} was never written")
            self.assertEqual(stat.S_IMODE(os.lstat(profile).st_mode), 0o600)
            self.assertEqual(exec_argv[3], "--")
            self.assertEqual(exec_argv[4:], argv, "every harness argument is forwarded byte-identically")
            self.assertEqual(exec_env.get("PX8_PM_SENTINEL"), "secret-value-1234",
                             "the PM keeps the caller's environment")
            self.assertFalse("ANJIR_SEAT_RUN" in exec_env,
                             "spec §13: a PM is never tagged as a seat (checked without printing the env)")
        with self.subTest(aspect="a PM registration sends no descriptor"):
            self.assertTrue(self.requests, "the launcher sent no request at all")
            for frame, fds in self.requests:
                self.assertEqual(frame["verb"], "run", frame)
                self.assertEqual(frame["payload"]["kind"], "pm-session")
                self.assertEqual(fds, (), f"a PM registration sent descriptors {fds}")
            sock = seat_runner.connect_runner(self.endpoint)
            try:
                handle = os.open(os.devnull, os.O_RDONLY)
                try:
                    seat_runner.send_frame(sock, seat_runner.request_frame("run", pm_payload(
                        self.repo, self.worktrees, self.ledger, self.project)), (handle,))
                finally:
                    os.close(handle)
                reply, got = seat_runner.recv_frame(sock, descriptors=0)
                seat_runner.close_fds(got)
                self.assertEqual(reply["response"], "refused", reply)
                self.assertIn("expected 0 descriptors", reply["payload"]["reason"])
            finally:
                sock.close()
        with self.subTest(aspect="the kernel peer pid and start identity are registered, never a supplied pid"):
            row = self.rows()[0]
            self.assertEqual(row["leader_pid"], os.getpid(),
                             "the runner registers the kernel peer pid, not a caller-supplied one")
            self.assertAlmostEqual(row["leader_started_at"],
                                   seat_runner._start_epoch(os.getpid()), delta=1.0)
            payload = pm_payload(self.repo, self.worktrees, self.ledger, self.project)
            self.assertEqual(set(payload), PM_PAYLOAD_KEYS)
            for extra in ("pid", "area", "run_id", "profile_path"):
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.validate_payload("run", {**payload, extra: "x"})
                self.assertIn("unknown", str(caught.exception))
        with self.subTest(aspect="the accepted response carries exactly the §13 fields"):
            self.assertEqual(len(self.payloads), 1)
            self.assertEqual(set(self.payloads[0]), PM_PAYLOAD_KEYS)
            row = self.rows()[0]
            reply = self.accepted()
            self.assertEqual(set(reply), PM_RESPONSE_KEYS)
            self.assertEqual(reply["run_id"], row["id"])
            self.assertEqual(reply["area"], os.path.realpath(row["run_area"]))
            self.assertEqual(reply["sandbox_backend"], "mac-seatbelt")
            self.assertEqual(reply["profile_path"], os.path.join(reply["area"], "seat.sb"))
            self.assertTrue(os.path.isfile(reply["profile_path"]),
                            "register_pm writes the immutable PM profile before the row")
            self.assertEqual(reply["write_list_hash"], row["write_list_hash"])
            self.assertEqual(len(reply["write_list_hash"]), 64)
            self.assertEqual(reply["argv_prefix"], self.execs[0][1][:self.execs[0][1].index("--") + 1])
        with self.subTest(aspect="the terminal is preserved by direct exec, never proxied"):
            # The launcher must not spawn the PM (a spawned interactive runner command), duplicate or replace a
            # terminal descriptor, or read the window size: all three belong to the exec'ed PM itself.
            self.patch(mock.patch.object(os, "dup2", self.refuse_terminal("dup2")))
            self.patch(mock.patch.object(shutil, "get_terminal_size",
                                        self.refuse_terminal("get_terminal_size")))
            self.patch(mock.patch.object(seat_runner, "_spawn", self.refuse_terminal("seat_runner._spawn")))
            with mock.patch.object(os, "get_terminal_size", create=True,
                                   side_effect=self.refuse_terminal("os.get_terminal_size")):
                self.assertEqual(self.launch(), 0)
            self.assertGreaterEqual(len(self.execs), 2, "the second launch must exec in place again")

    @staticmethod
    def refuse_terminal(name):
        def refuse(*args, **kwargs):
            raise AssertionError(f"a PM launch must not use {name}: the exec'ed PM owns the terminal")
        return refuse


class PmLedgerPathTest(PmFixture):
    """`pm-launch` sends the ledger `seat-run` and `containment` use: `db.db_path()` (= `paths.state_file()`).

    `paths` reads `ANJIR_DB`, `ANJIR_HOME` and `HOME` (for the fixed bootstrap file and `~`) from the launcher's
    environment mapping, the same mapping the PM is exec'ed with.
    """

    def launch_without_ledger_override(self, **extra):
        env = {key: value for key, value in self.env.items() if key not in ("ANJIR_DB", "ANJIR_HOME")}
        env.update(HOME=self.home, **extra)
        self.assertEqual(self.launch(env=env), 0)
        sent = self.payloads[-1]["db_path"]
        with mock.patch.dict(os.environ, env, clear=True):
            self.assertEqual(sent, core_db.db_path(), "pm-launch and seat-run/containment resolve different ledgers")
        return sent

    def test_anjir_db_wins(self):
        env = {**self.env, "HOME": self.home}
        self.assertEqual(self.launch(env=env), 0)
        self.assertEqual(self.payloads[-1]["db_path"], self.ledger)

    def test_bootstrap_stores_state(self):
        state = os.path.join(self.root, "st")
        os.makedirs(state, mode=0o700)
        self.write(os.path.join(self.home, ".config", "anjir", "bootstrap.toml"),
                   f'schema = 1\n[stores]\nstate = "{state}"\n')
        sent = self.launch_without_ledger_override()
        self.assertEqual(sent, os.path.join(state, "state.db"))
        self.assertIsNotNone(self.rows(sent))

    def test_relocated_anjir_home(self):
        relocated = os.path.join(self.root, "reloc")
        os.makedirs(relocated, mode=0o700)
        sent = self.launch_without_ledger_override(ANJIR_HOME=relocated)
        self.assertEqual(sent, os.path.join(relocated, "state.db"))
        self.assertIsNotNone(self.rows(sent))

    def test_malformed_bootstrap_refuses_before_ensure_runner(self):
        self.write(os.path.join(self.home, ".config", "anjir", "bootstrap.toml"), "schema = 1\nbogus = 1\n")
        env = {key: value for key, value in self.env.items() if key != "ANJIR_DB"}
        env.update(HOME=self.home)
        with self.assertRaises(AnjirError) as caught:
            self.launch(env=env)
        self.assertEqual(caught.exception.code, 2)
        self.assertNotIn("ensure_runner", self.calls, "the runner was ensured before the ledger path was resolved")


class PmBuildNoticeTest(PmFixture):
    """MP2 revision 4 (R4, R5): a PM launch says the same one line a seat run says, and launches regardless."""

    def test_mp2_pm_build_notice(self):
        """The notice goes to the launcher's stderr when the builds differ, and never blocks the exec."""
        import io
        import contextlib
        # `build_notice` reads the uid-wide endpoint; the fixture daemon stands in for it here, so no test reads
        # or writes the real `/private/tmp/anjir-runner-<uid>`.
        endpoint = mock.patch.object(seat_runner, "default_endpoint", lambda uid=None, platform=None: self.endpoint)
        endpoint.start()
        self.addCleanup(endpoint.stop)
        record = seat_runner.read_runner_record(self.endpoint)
        installed = runner_bootstrap.code_digest(os.path.realpath(REPO))
        with self.subTest(aspect="a differing installed build gets exactly one line before the exec"):
            seat_runner._write_record(self.endpoint, dict(record, code_digest="0" * 64))
            env = dict(self.env, REPO=os.path.realpath(REPO))
            err = io.StringIO()
            with mock.patch.dict(os.environ, {"REPO": os.path.realpath(REPO)}), \
                 mock.patch.object(seat_runner, "_source_root", lambda: os.path.realpath(REPO)), \
                 mock.patch.object(seat_runner, "runner_code_digest", lambda: installed), \
                 contextlib.redirect_stderr(err):
                self.launch(env=env)
            self.assertEqual(err.getvalue(), seat_runner.BUILD_NOTICE + "\n")
            self.assertEqual(len(self.execs), 1, "the notice never blocks the sandbox exec")
        with self.subTest(aspect="the same build says nothing"):
            seat_runner._write_record(self.endpoint, dict(record, code_digest=installed))
            err = io.StringIO()
            with mock.patch.object(seat_runner, "_source_root", lambda: os.path.realpath(REPO)), \
                 mock.patch.object(seat_runner, "runner_code_digest", lambda: installed), \
                 contextlib.redirect_stderr(err):
                self.launch(env=dict(self.env, REPO=os.path.realpath(REPO)))
            self.assertEqual(err.getvalue(), "")
            self.assertEqual(len(self.execs), 2)


class PmRegistrationTest(PmFixture):
    def test_pm_registration(self):
        """Spec §13: the row, ingestion before ended_at, recovery by start identity, closure on exit."""
        with self.subTest(aspect="register_pm registers the database after storage validation"):
            self.calls.clear()
            payload = pm_payload(self.repo, self.worktrees, self.ledger, self.project)
            info = seat_runner.register_pm(payload, self.peer())
            self.assertEqual(self.calls[:2], ["register_database", "provision_grants"],
                             f"storage validation -> register_database -> area/grants; got {self.calls}")
            self.assertEqual(self.registered_dbs, [os.path.realpath(self.ledger)])
            self.assertEqual(set(info), PM_RESPONSE_KEYS)
            row = self.row(info["run_id"])
            self.assertEqual((row["kind"], row["slice"], row["phase"], row["seat"]),
                             ("pm-session", "", "", "project-manager"))
            self.assertEqual(row["command"], "claude")
            self.assertEqual(row["log"], "", "spec §11: a PM row opens no seat log")
            self.assertEqual(row["model"], "m1")
            self.assertIsNone(row["ended_at"], "the PM row stays open while its pid lives")
            self.assertEqual(row["runner_pid"], os.getpid())
            self.assertEqual(row["leader_pid"], os.getpid())
            self.assertEqual(row["host_platform"], "darwin")
            self.assertEqual(row["sandbox_backend"], "mac-seatbelt")
            self.assertEqual(os.path.realpath(row["run_area"]), info["area"])
            # Spec §14: the area is created exclusively with every ancestor verified mode 0700. A plain
            # makedirs would leave the project prefix at the umask default, so the ancestor's mode is asserted.
            self.assertTrue(os.path.isdir(info["area"]), f"the PM run area {info['area']} was not created")
            self.assertEqual(stat.S_IMODE(os.lstat(info["area"]).st_mode), 0o700)
            prefix = os.path.dirname(info["area"])
            self.assertEqual(os.path.basename(prefix), self.project[:8])
            self.assertEqual(stat.S_IMODE(os.lstat(prefix).st_mode), 0o700,
                             "every area ancestor is created/verified mode 0700 (spec §14)")
            self.assertEqual(row["project_id"], self.project)
            self.assertEqual(row["cwd"], os.path.realpath(self.repo))
            self.assertEqual(row["self_test"], None, "a PM has no seat self-test")
            snapshot = json.loads(row["write_list_json"])
            self.assertNotIn("secret-value-1234", row["write_list_json"],
                             "the PM payload env is never persisted")
            self.assertEqual(row["write_list_hash"], seat_sandbox.policy_hash(snapshot))
            self.assertIn(os.path.join(self.home, ".anjir"), [g["path"] for g in snapshot["grants"]])
        with self.subTest(aspect="a PM row emits no run-log pointer and no run-log-missing warning"):
            conn = sqlite3.connect(self.ledger)
            conn.row_factory = sqlite3.Row
            try:
                pointers = core_occupancy.context_pointers(conn)
                self.assertEqual([p for p in pointers if p["kind"] == "run-log"], [],
                                 "spec §11: refusal/PM rows have no run log by design")
                self.assertEqual([w for w in core_occupancy.context_pointer_warnings(conn)
                                  if w["kind"] == "run-log"], [])
            finally:
                conn.close()
        with self.subTest(aspect="an unusable ledger is refused before register_database"):
            self.calls.clear()
            bad = os.path.join(self.root, "not-a-file")
            os.makedirs(bad, exist_ok=True)
            with self.assertRaises(seat_runner.AnjirError) as caught:
                seat_runner.register_pm(pm_payload(self.repo, self.worktrees, bad, self.project), self.peer())
            self.assertIn("not a regular file", str(caught.exception))
            self.assertEqual(self.calls, [], "storage validation must precede register_database")
            link = os.path.join(self.root, "link.db")
            os.symlink(self.ledger, link)
            with self.assertRaises(seat_runner.AnjirError) as caught:
                seat_runner.register_pm(pm_payload(self.repo, self.worktrees, link, self.project), self.peer())
            self.assertIn("symlink", str(caught.exception))
        with self.subTest(aspect="the VPS trace is <area>/st.txt, not a fabricated log pointer"):
            self.platform = "linux"
            self.calls.clear()
            info = seat_runner.register_pm(pm_payload(self.repo, self.worktrees, self.ledger, self.project,
                                                      argv=["pi", "-p", "hello"]), self.peer())
            row = self.row(info["run_id"])
            self.assertEqual((row["sandbox_backend"], row["host_platform"]), ("linux-bwrap", "linux"))
            self.assertEqual(row["command"], "pi")
            self.assertEqual(row["log"], "")
            self.assertEqual(info["profile_path"], None)
            self.assertEqual(info["argv_prefix"][0], seat_sandbox.BWRAP)
            self.assertEqual(info["argv_prefix"][-1], "--",
                             "the prefix ends at spec §7's separator; the launcher appends its own argv")
            self.assertIn(os.path.join(info["area"], "st.txt"), info["argv_prefix"])
            self.assertNotIn("hello", info["argv_prefix"],
                             "the prefix never carries a second copy of the harness argv")
            self.assertEqual(self.calls, ["register_database", "provision_grants"], self.calls)
            self.platform = "darwin"
        with self.subTest(aspect="register_pm starts the monitor that owns the row's lifetime"):
            child = self.child()
            info = seat_runner.register_pm(pm_payload(self.repo, self.worktrees, self.ledger, self.project),
                                           self.peer(child.pid))
            monitors = [t for t in threading.enumerate() if t.name == f"pm-{info['run_id']}"]
            self.assertEqual(len(monitors), 1,
                             "register_pm must start exactly one monitor for the row it created")
            self.assertIsNone(self.row(info["run_id"])["ended_at"])
            child.kill()
            child.wait(timeout=10)
            row = self.wait_row_ended(info["run_id"])
            self.assertIsNotNone(row["ended_at"], "the monitor closes the row when the registered pid ends")
        with self.subTest(aspect="a dead persisted PM row is ingested then closed by recovery"):
            child = self.child()
            info = seat_runner.register_pm(pm_payload(self.repo, self.worktrees, self.ledger, self.project),
                                           self.peer(child.pid))
            self.restart_runner()  # the daemon that watched it is gone: only recovery can close the row
            child.kill()
            child.wait(timeout=10)
            self.assertIsNone(self.row(info["run_id"])["ended_at"], "no monitor is left to close it")
            self.ingests.clear()
            self.calls.clear()
            seat_runner.recover_pm_sessions(self.home)
            row = self.wait_row_ended(info["run_id"])
            self.assertEqual([kind for kind, _ in self.ingests], ["ingest_mac"],
                             "spec §13: the Mac PM stream is ingested when the PM ends")
            self.assert_order("ingest_mac", "close_pm_row",
                              "spec §13: Mac PM ingestion precedes ended_at")
            self.assertIsNone(row["recorder_marker"], "a PM has no seat marker")
        with self.subTest(aspect="a live persisted PM row is recovered by start identity, once"):
            child = self.child()
            info = seat_runner.register_pm(pm_payload(self.repo, self.worktrees, self.ledger, self.project),
                                           self.peer(child.pid))
            self.restart_runner()
            self.assertEqual([t.name for t in threading.enumerate() if t.name == f"pm-{info['run_id']}"], [])
            seat_runner.recover_pm_sessions(self.home)
            self.assertEqual(len([t for t in threading.enumerate()
                                  if t.name == f"pm-{info['run_id']}"]), 1,
                             "recovery resumes exactly one monitor for a live PM row")
            seat_runner.recover_pm_sessions(self.home)
            self.assertEqual(len([t for t in threading.enumerate()
                                  if t.name == f"pm-{info['run_id']}"]), 1,
                             "a second recovery adds no second monitor")
            self.assertIsNone(self.row(info["run_id"])["ended_at"], "a live PM is never closed by recovery")
            self.calls.clear()
            child.kill()
            child.wait(timeout=10)
            row = self.wait_row_ended(info["run_id"])
            self.assertIsNotNone(row["ended_at"])
            self.assert_order("ingest_mac", "close_pm_row", "a live PM's ingestion precedes ended_at")
        with self.subTest(aspect="a VPS PM ingests its trace before ended_at"):
            self.platform = "linux"
            child = self.child()
            info = seat_runner.register_pm(pm_payload(self.repo, self.worktrees, self.ledger, self.project,
                                                      argv=["pi", "-p", "x"]), self.peer(child.pid))
            self.restart_runner()
            child.kill()
            child.wait(timeout=10)
            self.ingests.clear()
            self.calls.clear()
            seat_runner.recover_pm_sessions(self.home)
            self.wait_row_ended(info["run_id"])
            traces = [arg for kind, arg in self.ingests if kind == "ingest_trace"]
            self.assertEqual(len(traces), 1, self.ingests)
            trace = traces[0]
            self.assertEqual(trace["run_id"], info["run_id"])
            self.assertEqual(trace["trace_path"], os.path.join(info["area"], "st.txt"))
            self.assertEqual(trace["project_id"], self.project)
            self.assert_order("ingest_trace", "close_pm_row", "spec §13: VPS PM ingestion precedes ended_at")
            self.platform = "darwin"
        with self.subTest(aspect="daemon main loads the served databases then recovers, before readiness"):
            order = []
            with mock.patch.object(seat_runner, "_served_databases",
                                   lambda home=None: order.append("served_databases") or []), \
                 mock.patch.object(seat_runner, "recover_pm_sessions",
                                   lambda home, **kw: order.append("recover_pm_sessions")), \
                 mock.patch.object(seat_runner, "serve",
                                   lambda endpoint, handler, stop, **kw: order.append("serve") or 0):
                self.assertEqual(seat_runner.main(["--serve", self.endpoint,
                                                   "--anjir-home", self.home]), 0)
            self.assertEqual(order, ["served_databases", "recover_pm_sessions", "serve"],
                             "spec §13: recovery runs once, after loading the list, before readiness")
        with self.subTest(aspect="the strict envelope refuses a malformed PM registration"):
            good = pm_payload(self.repo, self.worktrees, self.ledger, self.project)
            for bad, needle in (({**good, "mode": "execute"}, "register"),
                                ({k: v for k, v in good.items() if k != "worktrees_root"}, "missing"),
                                ({**good, "argv": []}, "argv"),
                                ({**good, "argv": ["bash", "-c", "x"]}, "Claude or Pi"),
                                ({**good, "env": {"A": 1}}, "string-to-string")):
                with self.assertRaises(seat_runner.AnjirError) as caught:
                    seat_runner.validate_payload("run", bad)
                self.assertIn(needle, str(caught.exception), bad)

    def test_pm_monitor_ingests_the_mac_stream_from_the_anjir_home(self):
        """Spec §13: a PM ending under its live runner is ingested from `<anjir home>/runner/mac-stream.ndjson`.

        Beside the subtest that owns the row's lifetime: the fixture patches `_anjir_home` to `self.home`, i.e.
        equal to `_home()`, which would hide the bug. This test alone makes the installation's anjir home
        distinct, as it is in production, so the path the live monitor uses is observable.
        """
        anjir_home = os.path.join(self.home, ".anjir")
        with mock.patch.object(seat_runner, "_anjir_home", lambda: anjir_home):
            child = self.child()
            info = seat_runner.register_pm(pm_payload(self.repo, self.worktrees, self.ledger, self.project),
                                           self.peer(child.pid))
            self.ingests.clear()
            child.kill()
            child.wait(timeout=10)
            row = self.wait_row_ended(info["run_id"])
            self.assertIsNotNone(row["ended_at"], "the monitor closes the row when the registered pid ends")
        self.assertEqual([arg for kind, arg in self.ingests if kind == "ingest_mac"],
                         [os.path.join(anjir_home, "runner", "mac-stream.ndjson")],
                         "spec §13: the live monitor reads <anjir home>/runner/mac-stream.ndjson -- the home"
                         " the recovery path also uses -- not <user home>/runner/mac-stream.ndjson")

    def test_daemon_anjir_home_flag_names_the_user_home_for_both_spellings(self):
        """Spec §3/§13: the daemon's `--anjir-home USER_HOME` names the *user* home, so the anjir home it
        serves, recovers and monitors is `USER_HOME/.anjir`.

        `main` is the production entrypoint (the QA start shape is `--serve <endpoint> --anjir-home $QA_HOME`,
        docs/decisions.md:391) and accepts both spellings. The production spawn (`_daemon_argv`) passes no such
        flag, so this flag is the QA/test seam and must not move the anjir home: the served-ledger list,
        `recover_pm_sessions` and the live PM monitor all resolve `_anjir_home()` = `USER_HOME/.anjir`.
        Parsing and home resolution are real; `serve` (no listener), ledger discovery, recovery and the monitor
        start are doubled, as in the daemon `main` test above.
        """
        cases = (("--anjir-home H", lambda home: ["--anjir-home", home]),
                 ("--anjir-home=H", lambda home: ["--anjir-home=" + home]))
        for spelling, flag in cases:
            with self.subTest(spelling=spelling):
                label = spelling.replace(" ", "_").replace("=", "eq")
                user_home = os.path.join(self.root, "u-" + label)
                os.makedirs(user_home, mode=0o700, exist_ok=True)
                endpoint = os.path.join(self.root, "sock-" + label)
                recovered, served, monitored = [], [], []
                argv = ["--serve", endpoint] + flag(user_home)
                before_home, before_anjir_home = seat_runner._home, seat_runner._anjir_home
                self.assertNotEqual(os.path.realpath(user_home), os.path.realpath(os.path.expanduser("~")),
                                    "the flag's home must be distinct from the process HOME")
                with mock.patch.object(seat_runner, "_home", REAL_HOME), \
                     mock.patch.object(seat_runner, "_anjir_home", REAL_ANJIR_HOME), \
                     mock.patch.object(seat_runner, "_served_databases", lambda *a, **kw: []), \
                     mock.patch.object(seat_runner, "recover_pm_sessions",
                                       lambda anjir_home, **kw: recovered.append(anjir_home)), \
                     mock.patch.object(seat_runner, "serve",
                                       lambda ep, handler, stop, **kw: served.append(ep)), \
                     mock.patch.object(seat_runner, "_stop_pm_monitors", lambda *a, **kw: None), \
                     mock.patch.object(seat_runner, "_start_pm_monitor",
                                       lambda run_id, pid, start, anjir_home, **kw:
                                       monitored.append(anjir_home)):
                    self.assertEqual(seat_runner.main(argv), 0)
                    self.assertEqual(seat_runner._home(), user_home,
                                     "--anjir-home names the installation's user home")
                    self.assertEqual(seat_runner._anjir_home(), os.path.join(user_home, ".anjir"),
                                     "the daemon's anjir home is <user home>/.anjir, not the flag itself")
                    seat_runner.register_pm(pm_payload(self.repo, self.worktrees, self.ledger, self.project),
                                            self.peer(self.child().pid))
                    self.assertEqual(monitored, [os.path.join(user_home, ".anjir")],
                                     "register_pm hands the live monitor the anjir home")
                    self.assertEqual(os.path.join(monitored[0], "runner", "mac-stream.ndjson"),
                                     os.path.join(user_home, ".anjir", "runner", "mac-stream.ndjson"),
                                     "spec §13: the Mac PM row is ingested from <user home>/.anjir/runner")
                self.assertIs(seat_runner._home, before_home, "main's _home override leaked out of the test")
                self.assertIs(seat_runner._anjir_home, before_anjir_home, "_anjir_home leaked out of the test")
                self.assertEqual(recovered, [os.path.join(user_home, ".anjir")],
                                 "pre-readiness recovery resolves the anjir home")
                self.assertEqual(served, [endpoint], "the daemon serves the requested endpoint")

    def test_pm_vps_argv_prefix_has_no_seat_ro_binds(self):
        """AC7/R1: the prefix built by the real caller carries no seat read-only binds."""
        self.platform = "linux"
        try:
            info = seat_runner.register_pm(
                pm_payload(self.repo, self.worktrees, self.ledger, self.project), self.peer())
        finally:
            self.platform = "darwin"
        prefix = info["argv_prefix"]
        pairs = [(prefix[i], prefix[i + 1], prefix[i + 2]) for i in range(len(prefix) - 2)
                 if prefix[i] in ("--bind", "--ro-bind")]
        git = os.path.join(os.path.realpath(self.repo), ".git")
        anjir_home = os.path.join(self.home, ".anjir")
        self.assertNotIn(("--ro-bind", git, git), pairs,
                         "the registered PM prefix ro-binds the repository .git")
        self.assertNotIn(("--ro-bind", anjir_home, anjir_home), pairs,
                         "the registered PM prefix ro-binds the anjir home")
        self.assertIn(("--bind", anjir_home, anjir_home), pairs,
                      "the writable .anjir bind stays in the registered PM prefix")


class PmPolicyTest(PmFixture):
    def test_pm_policy(self):
        """Spec §13: the PM list per platform, no seat grants, the PM profile, quoting and forwarding."""
        darwin = {g["id"]: g for g in self.expand("darwin")["grants"]}
        linux = {g["id"]: g for g in self.expand("linux")["grants"]}
        with self.subTest(aspect="the PM list is the §13 list on each platform"):
            self.assertIn("pm-trash-mac", darwin)
            self.assertNotIn("pm-trash-vps", darwin)
            self.assertIn("pm-var-folders", darwin)
            self.assertIn("pm-library-caches", darwin)
            self.assertIn("pm-trash-vps", linux)
            self.assertNotIn("pm-trash-mac", linux)
            self.assertNotIn("pm-var-folders", linux)
            self.assertNotIn("pm-library-caches", linux)
            self.assertEqual(darwin["pm-trash-mac"]["path"], os.path.join(self.home, ".Trash"))
            self.assertEqual(linux["pm-trash-vps"]["path"],
                             os.path.join(self.home, ".local", "share", "Trash"))
            self.assertNotIn(os.path.join(self.home, ".Trash"), [g["path"] for g in linux.values()],
                             "the VPS PM list never binds a Mac-only directory")
        with self.subTest(aspect="null-file grants and the generated grants"):
            for platform, grants in (("darwin", darwin), ("linux", linux)):
                self.assertEqual(grants["pm-claude-config"]["vps_grant"], None, platform)
                self.assertEqual(grants["pm-claude-config"]["kind"], "file")
                self.assertEqual(grants["pm-claude-config-pattern"]["vps_grant"], None, platform)
                self.assertEqual(grants["pm-claude-config-pattern"]["kind"], "pattern")
                self.assertEqual(grants["cwd"]["path"], os.path.realpath(self.repo))
                self.assertEqual(grants["dev"]["path"], "/dev")
                tmp = os.path.dirname(self.roots.area_root)
                self.assertEqual(grants["pm-anjir-tmp"]["path"], os.path.join(tmp, "anjir"))
                self.assertEqual(grants["pm-claude-scratch"]["path"],
                                 os.path.join(tmp, f"claude-{os.getuid()}"))
                self.assertEqual(grants["pm-main-repo"]["path"], os.path.realpath(self.repo))
                self.assertEqual(grants["pm-worktrees"]["path"], os.path.realpath(self.worktrees))
                self.assertEqual(grants["pm-anjir-home"]["path"], os.path.join(self.home, ".anjir"))
        with self.subTest(aspect="the control directory is never a PM grant"):
            for platform, grants in (("darwin", darwin), ("linux", linux)):
                paths = [g["path"] for g in grants.values()]
                self.assertNotIn(self.roots.control_root, paths, platform)
                self.assertNotIn(os.path.join(os.path.dirname(self.roots.area_root), "anjir-ctl"), paths)
        with self.subTest(aspect="seat grants are not PM grants"):
            policy = seat_sandbox.load_policy()
            seat_ids = {e["id"] for entries in policy["harnesses"].values() for e in entries}
            for platform, grants in (("darwin", darwin), ("linux", linux)):
                self.assertEqual(seat_ids & set(grants), set(), platform)
                self.assertNotIn(os.path.join(self.home, ".claude", "projects"),
                                 [g["path"] for g in grants.values()])
                self.assertNotIn(os.path.join(self.home, ".pi", "agent"), [g["path"] for g in grants.values()],
                                 "the PM list grants all of ~/.pi, not the seat's ~/.pi/agent")
        with self.subTest(aspect="the PM profile denies the control directory and carries no seat report"):
            run_id = "r-" + "1" * 12
            expanded = self.expand("darwin", area=os.path.join(self.roots.area_root, self.project[:8], run_id))
            control = seat_sandbox.control_path(expanded, run_id)
            text = seat_sandbox.mac_profile(expanded, run_id, control, pm=True)
            self.assertIn(f'(deny file-write* (subpath "{self.roots.control_root}")', text)
            self.assertNotIn(f'(allow file-write* (literal "{control}"))', text,
                             "spec §13: a PM profile never re-allows the run control literal")
            self.assertNotIn("(with report)", text, "a PM profile carries no seat report tag")
            self.assertIn(f'(with message "anjir:{run_id}")', text)
            self.assertNotIn(f'(deny file-write* (subpath "{os.path.join(self.home, ".anjir")}")', text)
            self.assertNotIn(f'(deny file-write* (subpath "{os.path.join(os.path.realpath(self.repo), ".git")}")',
                             text)
        with self.subTest(aspect="the PM profile lets a PM run codex and opencode seats directly (SANDBOX-CODEX)"):
            run_id = "r-" + "2" * 12
            expanded = self.expand("darwin", area=os.path.join(self.roots.area_root, self.project[:8], run_id))
            control = seat_sandbox.control_path(expanded, run_id)
            text = seat_sandbox.mac_profile(expanded, run_id, control, pm=True)
            tmp = os.path.dirname(self.roots.area_root)
            for path in (os.path.join(self.home, ".codex"),
                         os.path.join(tmp, f"codex-daemon-{os.getuid()}"),
                         os.path.join(self.home, ".local", "share", "opencode"),
                         os.path.join(self.home, ".cache", "opencode"),
                         os.path.join(self.home, ".local", "state", "opencode"),
                         os.path.join(self.home, ".config", "opencode")):
                self.assertIn(f'(subpath "{path}")', text, path)
        with self.subTest(aspect="model/profile-specific quoting and argument forwarding"):
            argv = [os.path.join(self.root, "a dir", PROFILE_EXECUTABLE), "--permission-mode", "acceptEdits",
                    "--append-system-prompt", 'say "hi" it\'s me']
            os.makedirs(os.path.dirname(argv[0]), exist_ok=True)
            self.write(argv[0], "#!/bin/sh\n")
            self.assertEqual(self.launch(argv=argv, model="claude-sonnet-4"), 0)
            executable, exec_argv, exec_env = self.execs[-1]
            self.assertEqual(exec_argv[exec_argv.index("--") + 1:], argv,
                             "every harness argument is forwarded byte-identically")
            script = exec_env["ANJIR_CLAUDE_COMMAND"]
            self.assertTrue(os.path.isabs(script), script)
            self.assertEqual(stat.S_IMODE(os.lstat(script).st_mode), 0o700)
            with open(script, encoding="utf-8") as handle:
                lines = handle.read().splitlines()
            self.assertEqual(lines[0], "#!/bin/sh")
            exec_lines = [ln for ln in lines if ln.startswith("exec ")]
            self.assertEqual(len(exec_lines), 1, lines)
            self.assertTrue(exec_lines[0].endswith(' "$@"'), exec_lines[0])
            words = shlex.split(exec_lines[0][len("exec "):-len(' "$@"')])
            self.assertEqual(words[0], os.path.join(self.home, "bin", "anjir-pm-claude"),
                             "the per-session invocation calls the stateless PM wrapper")
            self.assertEqual(words[1:], ["--project-root", os.path.realpath(self.repo),
                                        "--worktrees-root", os.path.realpath(self.worktrees),
                                        "--model", "claude-sonnet-4", "--", argv[0]],
                             "the per-project values and the profile executable are carried by the invocation")
            self.assertIn(shlex.quote(argv[0]), exec_lines[0])
            self.assertNotIn("claude --model", exec_lines[0],
                             "a literal `claude` is never substituted for the profile executable")
        with self.subTest(aspect="a Pi PM gets the VPS prefix and drops an inherited Claude command"):
            self.platform = "linux"
            self.calls.clear()
            env = dict(self.env)
            env["ANJIR_CLAUDE_COMMAND"] = "/fake/inherited-claude"
            env["ANJIR_SEAT_RUN"] = "r-ffffffffffff"
            self.assertEqual(self.launch(argv=["pi", "-p", "hello"], env=env), 0)
            executable, exec_argv, exec_env = self.execs[-1]
            self.assertEqual(executable, seat_sandbox.BWRAP)
            self.assertEqual(exec_argv[exec_argv.index("--") + 1:], ["pi", "-p", "hello"])
            self.assertFalse("ANJIR_SEAT_RUN" in exec_env,
                             "a PM never inherits a seat tag (checked without printing the env)")
            self.assertFalse("ANJIR_CLAUDE_COMMAND" in exec_env,
                             "a Pi PM's configured launch/refresh command is not rewritten")
            rows = [r for r in self.rows() if r["command"] == "pi"]
            self.assertTrue(rows, [r["command"] for r in self.rows()])
            self.assertEqual(rows[-1]["sandbox_backend"], "linux-bwrap")
            self.platform = "darwin"
        with self.subTest(aspect="only Claude and Pi are accepted"):
            before = len(self.execs)
            for bad in ("bash", "codex", "opencode", "sh", "python3"):
                with self.assertRaises(AnjirError) as caught:
                    self.launch(argv=[bad])
                self.assertIn("Claude or Pi", str(caught.exception), bad)
            self.assertEqual(len(self.execs), before, "a refused PM never execs")
        with self.subTest(aspect="a launch outside a git-root project is refused"):
            plain = os.path.join(self.root, "plain")
            os.makedirs(plain, exist_ok=True)
            before = len(self.execs)
            with self.assertRaises(AnjirError) as caught:
                pm_launcher.launch(["claude", "--permission-mode", "acceptEdits"], project_root=plain,
                                   worktrees_root=self.worktrees, model="m1", env=dict(self.env))
            self.assertIn("git", str(caught.exception).lower())
            self.assertEqual(len(self.execs), before)


    def test_pi_pm_carrier_preserves_profile_executable(self):
        """Spec §5/AC6: a Pi PM carries a per-session carrier that preserves its profile executable.

        The Pi branch writes the same per-session quoted invocation the Claude branch writes, but names it
        `ANJIR_PI_REFRESH_COMMAND` and never substitutes a literal `pi` for the launched profile executable.
        The carrier keeps the launched model/roots, forwards appended argv unchanged and is a file per run,
        never the shared wrapper another project's launch could overwrite.
        """
        argv = [os.path.join(self.root, "a dir", "pi-suffix"), "-p", 'say "hi" it\'s me']
        os.makedirs(os.path.dirname(argv[0]), exist_ok=True)
        self.write(argv[0], "#!/bin/sh\n")
        self.assertEqual(self.launch(argv=argv, model="m1"), 0)
        info = self.accepted()
        executable, exec_argv, exec_env = self.execs[-1]
        self.assertIn("ANJIR_PI_REFRESH_COMMAND", exec_env.keys(),
                      "a Pi PM carries no per-session refresh carrier")
        script = exec_env["ANJIR_PI_REFRESH_COMMAND"]
        with self.subTest(aspect="the Pi environment names a per-session carrier file"):
            self.assertNotIn("ANJIR_CLAUDE_COMMAND", exec_env.keys(),
                             "a Pi PM writes no Claude refresh command")
            self.assertTrue(os.path.isabs(script), script)
            self.assertEqual(os.path.dirname(script), os.path.join(self.home, "bin"),
                             "the carrier lives beside the stateless PM wrappers")
            self.assertEqual(script, os.path.join(self.home, "bin", f"anjir-pm-pi-{info['run_id']}.sh"),
                             "the carrier is this session's own file, named by its run id")
            self.assertNotEqual(script, os.path.join(self.home, "bin", "anjir-pm-pi"),
                                "the shared wrapper is never the carrier")
            self.assertEqual(stat.S_IMODE(os.lstat(script).st_mode), 0o700)
        with self.subTest(aspect="the carrier exec line ends with the quoted profile executable"):
            with open(script, encoding="utf-8") as handle:
                lines = handle.read().splitlines()
            self.assertEqual(lines[0], "#!/bin/sh")
            exec_lines = [ln for ln in lines if ln.startswith("exec ")]
            self.assertEqual(len(exec_lines), 1, lines)
            self.assertTrue(exec_lines[0].endswith(' "$@"'), exec_lines[0])
            self.assertTrue(exec_lines[0].endswith("-- " + shlex.quote(argv[0]) + ' "$@"'), exec_lines[0])
            self.assertIn(shlex.quote(argv[0]), exec_lines[0])
            self.assertNotIn("pi --model", exec_lines[0],
                             "a literal `pi` is never substituted for the profile executable")
            words = shlex.split(exec_lines[0][len("exec "):-len(' "$@"')])
            self.assertEqual(words[0], os.path.join(self.home, "bin", "anjir-pm-pi"),
                             "the per-session invocation calls the stateless Pi PM wrapper")
            self.assertEqual(words[1:], ["--project-root", os.path.realpath(self.repo),
                                        "--worktrees-root", os.path.realpath(self.worktrees),
                                        "--model", "m1", "--", argv[0]],
                             "the roots, the launched model and the profile executable are carried")
        with self.subTest(aspect="the harness argv is forwarded unchanged after the prefix"):
            self.assertEqual(exec_argv[exec_argv.index("--") + 1:], argv,
                             "every harness argument is forwarded byte-identically")
        with self.subTest(aspect="each launch writes its own carrier file"):
            with open(script, encoding="utf-8") as handle:
                first_bytes = handle.read()
            self.assertEqual(self.launch(argv=argv, model="m1"), 0)
            second = self.execs[-1][2]["ANJIR_PI_REFRESH_COMMAND"]
            self.assertNotEqual(second, script, "a refresh carries its own per-session invocation")
            self.assertEqual(second,
                             os.path.join(self.home, "bin", f"anjir-pm-pi-{self.accepted()['run_id']}.sh"))
            with open(script, encoding="utf-8") as handle:
                self.assertEqual(handle.read(), first_bytes,
                                 "the earlier session's carrier is never rewritten")

class PmRefreshTest(PmFixture):
    def test_pm_refresh(self):
        """Spec §13: a refresh is a new launcher, a new pid, a new row and a new immutable profile."""
        with self.subTest(aspect="the refresh command is the session's own quoted invocation"):
            self.assertEqual(self.launch(model="claude-sonnet-4"), 0)
            first_row = self.rows()[0]
            refresh_command = self.execs[0][2]["ANJIR_CLAUDE_COMMAND"]
            with open(refresh_command, encoding="utf-8") as handle:
                first_script = handle.read()
            typed = core_handover._offer_launch("h-1", "pm", "handoff:x", "claude-sonnet-4", "auto", False,
                                                launch_command=refresh_command)
            self.assertTrue(typed.startswith(shlex.quote(refresh_command) + " "), typed)
            self.assertIn("--model claude-sonnet-4", typed)
            self.assertNotIn("claude --model", typed,
                             "refresh never substitutes a literal `claude` for the profile executable")
            self.assertIn(first_row["id"], refresh_command,
                          "the quoted invocation belongs to this session, not a shared wrapper")
        with self.subTest(aspect="a refresh is a new pid, a new row and a new immutable profile"):
            first = self.child()
            second = self.child()
            first_info = seat_runner.register_pm(
                pm_payload(self.repo, self.worktrees, self.ledger, self.project, model="claude-sonnet-4"),
                self.peer(first.pid))
            first_profile = os.path.join(first_info["area"], "seat.sb")
            with open(first_profile, "rb") as handle:
                first_bytes = handle.read()
            first_stat = os.lstat(first_profile)
            second_info = seat_runner.register_pm(
                pm_payload(self.repo, self.worktrees, self.ledger, self.project, model="claude-opus-5"),
                self.peer(second.pid))
            first_row, second_row = self.row(first_info["run_id"]), self.row(second_info["run_id"])
            self.assertNotEqual(first_row["id"], second_row["id"])
            self.assertNotEqual(first_row["run_area"], second_row["run_area"])
            self.assertEqual((first_row["leader_pid"], second_row["leader_pid"]), (first.pid, second.pid),
                             "a refresh registers a new pid, never the previous launcher's")
            self.assertEqual(second_row["model"], "claude-opus-5")
            self.assertIsNone(first_row["ended_at"], "a refresh leaves the previous PM row untouched")
            second_profile = os.path.join(second_info["area"], "seat.sb")
            self.assertNotEqual(first_profile, second_profile)
            with open(first_profile, "rb") as handle:
                self.assertEqual(handle.read(), first_bytes,
                                 "a live PM's profile is never edited in place")
            self.assertEqual(os.lstat(first_profile).st_mtime_ns, first_stat.st_mtime_ns)
            self.assertNotEqual(os.lstat(first_profile).st_ino, os.lstat(second_profile).st_ino)
            with open(refresh_command, encoding="utf-8") as handle:
                self.assertEqual(handle.read(), first_script,
                                 "the earlier session's quoted invocation is not rewritten")
            # A refresh from the launcher writes its own session invocation and its own row.
            before = len([r for r in self.rows() if r["kind"] == "pm-session"])
            self.assertEqual(self.launch(model="claude-opus-5"), 0)
            refreshed = self.execs[-1][2]["ANJIR_CLAUDE_COMMAND"]
            self.assertNotEqual(refreshed, refresh_command,
                                "each refresh carries its own quoted invocation")
            with open(refreshed, encoding="utf-8") as handle:
                self.assertIn("claude-opus-5", handle.read())
            self.assertEqual(len([r for r in self.rows() if r["kind"] == "pm-session"]), before + 1,
                             "each launcher refresh creates its own row")
        with self.subTest(aspect="the earlier PM ends and is closed without touching the new row"):
            self.restart_runner()
            first.kill()
            first.wait(timeout=10)
            seat_runner.recover_pm_sessions(self.home)
            self.wait_row_ended(first_info["run_id"])
            self.assertIsNone(self.row(second_info["run_id"])["ended_at"],
                              "the live refreshed PM row stays open")
        with self.subTest(aspect="a VPS PM refresh creates a new area and trace, never a profile"):
            self.platform = "linux"
            self.calls.clear()
            self.assertEqual(self.launch(argv=["pi", "-p", "one"]), 0)
            self.assertEqual(self.launch(argv=["pi", "-p", "two"]), 0)
            rows = [r for r in self.rows() if r["command"] == "pi"]
            self.assertEqual(len(rows), 2, [r["command"] for r in self.rows()])
            self.assertNotEqual(rows[0]["run_area"], rows[1]["run_area"])
            self.assertEqual([r["sandbox_backend"] for r in rows], ["linux-bwrap", "linux-bwrap"])
            for row in rows:
                self.assertEqual(row["log"], "", "a PM row never fabricates a log pointer")
                self.assertTrue(os.path.isdir(row["run_area"]))
            self.assertFalse("ANJIR_CLAUDE_COMMAND" in self.execs[-1][2],
                             "a Pi PM writes no Claude refresh command")
            self.platform = "darwin"

# ---------------------------------------------------------------------------------------------------------
# Task 13 (R14, R19, R20; AC18): the installer renders the two stateless PM wrappers and verifies the
# platform prerequisites; the wrappers forward the launcher arguments before `--` and the harness argv after
# it unchanged, with no per-project value baked in.
#
# One method only -- `test_install_contract` -- because Task 13's count delta is exactly +1 (plan line 215:
# "Count +1 (`test_install_contract`); cumulative +40, **858**"). Every case is a subTest.
#
# Nothing here installs for real, compiles for real or reaches the network. The installer runs as `sh` with a
# fake `HOME`, a fake `ANJIR_VENV` and a *closed* fake tool `PATH`: one directory of recording doubles plus a
# curated directory of symlinks to the few ordinary shell tools the script needs, and no `/usr/bin` or `/bin`
# at all. Every double appends its argv to one log, so "render-only executes no compiler/uv/prerequisite",
# "the compiler writes a temporary file and then an atomic rename installs it", "a failure prevents readiness",
# "no service is installed" and "no live recorder or run is killed" are assertions on recorded argv, never
# inferences -- and a tool that is meant to be missing is genuinely unresolvable.
# ---------------------------------------------------------------------------------------------------------
REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
INSTALL = os.path.join(REPO, "scripts", "install.sh")
WRAPPER_TEMPLATE = os.path.join(REPO, "scripts", "anjir-pm-wrapper.sh")
PM_WRAPPERS = ("anjir-pm-claude", "anjir-pm-pi")
NATIVE_SOURCE = os.path.join(REPO, "anjirlib", "core", "native", "seat_sandbox_check.c")
POLICY_SOURCE = os.path.join(REPO, "anjirlib", "core", "seat-write-list.json")
# Spec §16: the approved VPS bubblewrap version and the trace options the VPS backend requires (spec §7/§8).
BWRAP_VERSION = "0.12.0"
REQUIRED_STRACE_OPTIONS = ("-A", "-s", "--seccomp-bpf")
# Tools whose presence in the recorded argv would mean the installer started a service, killed a process,
# elevated privileges, installed a package or reached the network.
FORBIDDEN_TOOLS = ("launchctl", "systemctl", "service", "kill", "killall", "pkill", "sudo", "curl", "wget",
                   "pip", "pip3", "npm", "apt", "apt-get", "git")
# The ordinary shell utilities the installer's own file work needs, linked into the curated PATH directory.
# Nothing that could compile, install, elevate, reach the network or manage processes is here.
SHELL_TOOLS = ("sh", "sed", "mkdir", "mv", "rm", "chmod", "ln", "cat", "dirname", "basename", "uname",
               "id", "cmp", "true", "false")


def fake_tool(path, name, log, *, version="", exit_code=0, creates_output=False):
    """One recording tool double: append `<name> <argv>` to `log`, then print `version` and exit `exit_code`.

    `creates_output` makes the double touch the path after `-o` (what a real compiler does), so the installer's
    own "the compiler produced a helper" check is exercised rather than bypassed.
    """
    recorder = ("import json, sys; "
                "open(sys.argv[1], 'a').write(json.dumps([sys.argv[2], sys.argv[3:]]) + '\\n')")
    body = ["#!/bin/sh", f"{shlex.quote(sys.executable)} -c {shlex.quote(recorder)} "
                         f"{shlex.quote(log)} {shlex.quote(name)} \"$@\""]
    if creates_output:
        body += ['prev=""',
                 'for a in "$@"; do',
                 '  if [ "$prev" = "-o" ]; then : > "$a"; fi',
                 '  prev=$a',
                 'done']
    if version:
        body.append(f"printf '%s\\n' {shlex.quote(version)}")
    body.append(f"exit {int(exit_code)}")
    with open(path, "w", encoding="utf-8") as handle:
        handle.write("\n".join(body) + "\n")
    os.chmod(path, 0o755)


class InstallContractTest(Base):
    """AC18: render-only stays offline; a full install compiles atomically, checks prerequisites, no service."""

    def setUp(self):
        super().setUp()
        self.root = os.path.realpath(tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"]))
        self.addCleanup(shutil.rmtree, self.root, True)
        self.assertLessEqual(len(os.fsencode(os.path.realpath(os.environ["TMPDIR"]).rstrip("/") + "/")), 43)
        self.assertLessEqual(len(os.fsencode(os.sep + os.path.basename(self.root))), 9, self.root)
        self.bin = os.path.join(self.root, "bin")
        self.toolbin = os.path.join(self.root, "tools")
        for path in (self.bin, self.toolbin):
            os.makedirs(path, mode=0o700, exist_ok=True)
        for name in SHELL_TOOLS:  # the curated PATH: ordinary shell tools only, found on this host
            found = shutil.which(name, path="/usr/bin:/bin:/usr/sbin:/sbin")
            self.assertIsNotNone(found, f"the test host has no {name} to link into the curated PATH")
            os.symlink(found, os.path.join(self.toolbin, name))
        # SO2a §3.1: the installer resolves the home and venv through the stdlib path bridge, so the closed PATH
        # carries one system `python3` (this interpreter, which has tomllib).
        os.symlink(sys.executable, os.path.join(self.toolbin, "python3"))
        self.log = os.path.join(self.root, "tools.log")
        self.home = None
        self.new_installation()

    # -- fixture plumbing -------------------------------------------------------------------------------
    def new_installation(self):
        """A fresh fake installation: a new HOME, venv and interpreter, so no case sees an earlier one's files."""
        self.home = tempfile.mkdtemp(prefix="", dir=self.root)
        self.venv = os.path.join(self.home, "venv")
        os.makedirs(os.path.join(self.venv, "bin"), mode=0o700, exist_ok=True)
        self.python = os.path.join(self.venv, "bin", "python")
        # The rendered wrapper execs this interpreter; it is recorded if started and never does real work.
        fake_tool(self.python, "python", self.log)
        self.helper = os.path.join(self.home, ".anjir", "lib", "seat_sandbox_check.dylib")
        self.reset()
        return self

    def tool(self, name, **kwargs):
        """Install one recording double into the closed fake PATH."""
        path = os.path.join(self.bin, name)
        fake_tool(path, name, self.log, **kwargs)
        return path

    def remove_tool(self, name):
        path = os.path.join(self.bin, name)
        if os.path.exists(path):
            os.remove(path)

    def env(self, **extra):
        base = {"HOME": self.home, "ANJIR_VENV": self.venv,
                "PATH": self.bin + os.pathsep + self.toolbin, "TMPDIR": self.root, "LANG": "C"}
        base.update(extra)
        return {k: v for k, v in base.items() if v is not None}

    def calls(self):
        """Every recorded tool argv in call order, as (tool, argv-text) pairs."""
        with open(self.log, encoding="utf-8") as handle:
            rows = []
            for line in handle:
                if not line.strip():
                    continue
                if line.startswith("["):
                    name, argv = json.loads(line)
                    rows.append((name, " ".join(shlex.quote(arg) for arg in argv)))
                else:  # bespoke failing-tool doubles only need their name/order assertions.
                    rows.append(tuple(line.rstrip("\n").split(" ", 1)))
            return rows

    def called(self):
        return [name for name, _ in self.calls()]

    def reset(self):
        """Forget every recorded tool call, so each case asserts on its own install run only."""
        with open(self.log, "w", encoding="utf-8"):
            pass
        return self

    def install(self, *args, **kwargs):
        """One clean install run: reset the log, then run the installer."""
        self.reset()
        return subprocess.run(["sh", INSTALL, *args], capture_output=True, text=True, timeout=120,
                              stdin=subprocess.DEVNULL, env=kwargs.pop("env", None) or self.env(),
                              cwd=kwargs.pop("cwd", self.root), **kwargs)

    def read(self, *parts):
        with open(os.path.join(self.home, ".anjir", *parts), encoding="utf-8") as handle:
            return handle.read()

    def rendered(self, name):
        return os.path.join(self.home, ".anjir", "bin", name)

    def assert_executable(self, path):
        self.assertTrue(os.path.isfile(path), f"{path} was never rendered")
        mode = stat.S_IMODE(os.lstat(path).st_mode)
        self.assertEqual(mode & 0o111, 0o111, f"{path} is not executable (mode {oct(mode)})")

    def assert_no_forbidden(self, why):
        hits = [name for name in self.called() if name in FORBIDDEN_TOOLS]
        self.assertEqual(hits, [], f"{why}: the installer ran {hits} ({self.calls()})")

    def render(self):
        proc = self.install("--render-only")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        return proc

    def mac_tools(self, compiler_exit=0, compiler_version="Apple clang"):
        """The Mac full-install tool set: both prerequisites, a recording compiler and a fake `uv`."""
        self.forbidden_tools()
        self.platform("Darwin")
        self.tool("sandbox-exec", version="sandbox-exec: usage")
        self.tool("log", version="log: usage")
        self.tool("cc", version=compiler_version, exit_code=compiler_exit, creates_output=True)
        self.tool("uv", version="uv 0.5.0")
        self.tool("strace", version="strace -- version 6.8")

    def forbidden_tools(self):
        """A named refusal for every tool the installer must never run; reaching one records it and exits 9."""
        for name in FORBIDDEN_TOOLS:
            self.tool(name, exit_code=9)
        return self

    def platform(self, name):
        """Pin the installer's only platform seam: it reads `uname -s` to choose a backend."""
        self.tool("uname", version=name)
        return self

    def vps_tools(self, bwrap_version="bubblewrap 0.12.0"):
        self.forbidden_tools()
        self.platform("Linux")
        self.tool("bwrap", version=bwrap_version)
        self.tool("strace", version="strace -- version 6.8")
        self.tool("uv", version="uv 0.5.0")

    def real_strace(self):
        """A strace double that takes a value for `-s`, as real strace 6.8 does.

        `-s` is strsize: real strace consumes the next argument as that value, so a bare `-s` followed by
        `-o` is refused with an error on stderr and exit 1, while `-s <digits>` is accepted. The other
        required options (`-A`, `--seccomp-bpf`) take no value and are accepted as they are. Recording the
        argv keeps the order assertions of the other cases available here too.
        """
        path = os.path.join(self.bin, "strace")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write("#!/bin/sh\n"
                         f"printf '%s %s\\n' strace \"$*\" >> {shlex.quote(self.log)}\n"
                         "prev=\"\"\n"
                         "for a in \"$@\"; do\n"
                         "  if [ \"$prev\" = \"-s\" ]; then\n"
                         "    case $a in\n"
                         "      ''|*[!0-9]*)\n"
                         "        echo \"strace: invalid -s argument: $a\" >&2\n"
                         "        exit 1 ;;\n"
                         "    esac\n"
                         "  fi\n"
                         "  prev=$a\n"
                         "done\n"
                         "echo 'strace -- version 6.8'\nexit 0\n")
        os.chmod(path, 0o755)
        return self

    # -- the method -------------------------------------------------------------------------------------
    def test_install_contract(self):
        """Spec §16: render-only renders the wrappers and nothing else; a full install compiles through a
        temporary file plus atomic rename, verifies the host prerequisites and installs no service; both
        wrappers are stateless forwarders of `anjir pm-launch`."""
        with self.subTest(aspect="the template and the checkout-owned data files are in the distribution"):
            for path in (INSTALL, WRAPPER_TEMPLATE, NATIVE_SOURCE, POLICY_SOURCE):
                self.assertTrue(os.path.isfile(path), f"{path} is missing from the checkout distribution")
            with open(WRAPPER_TEMPLATE, encoding="utf-8") as handle:
                template = handle.read()
            self.assertIn("@ANJIR@", template, "the template names the installed anjir wrapper")
            self.assertNotIn("@VENV@", template, "a PM wrapper needs no venv spelling of its own")
            self.assertNotIn("@PROJECT", template, "the template carries no per-project placeholder")

        with self.subTest(aspect="--render-only renders anjir plus the two stateless wrappers only"):
            self.forbidden_tools()
            for name in ("cc", "uv", "sandbox-exec", "log", "bwrap", "strace"):
                self.tool(name, exit_code=9)  # a named refusal: reaching one fails the assertions below
            proc = self.render()
            self.assert_no_forbidden("--render-only must stay offline and must not manage processes")
            self.assertEqual(self.called(), [], f"--render-only ran a tool: {self.calls()}")
            self.assert_executable(self.rendered("anjir"))
            for name in PM_WRAPPERS:
                self.assert_executable(self.rendered(name))
            self.assertIn(f"REPO='{REPO}'", self.read("bin", "anjir"),
                          "the existing anjir wrapper is still rendered from the checkout root")
            self.assertIn("\nexport REPO", self.read("bin", "anjir"),
                          "MP2 R5: the marker every command started through the wrapper inherits")
            self.assertEqual(sorted(os.listdir(os.path.join(self.home, ".anjir", "bin"))),
                             sorted(["anjir", *PM_WRAPPERS]),
                             "render-only writes exactly the three wrappers")
            self.assertFalse(os.path.exists(os.path.join(self.home, ".anjir", "lib")),
                             "--render-only compiles and installs no helper")
            self.assertFalse(os.path.exists(os.path.join(self.home, ".local")),
                             "--render-only creates no ~/.local/bin symlink")
            self.assertEqual(proc.stdout.strip(), "", "render-only is quiet on stdout")

        with self.subTest(aspect="the wrappers are stateless: no project, worktrees or model value"):
            with open(WRAPPER_TEMPLATE, encoding="utf-8") as handle:
                template = handle.read()
            anjir_path = os.path.join(self.home, ".anjir", "bin", "anjir")
            for name in PM_WRAPPERS:
                text = self.read("bin", name)
                self.assertIn("pm-launch", text,
                              f"{name} invokes `anjir pm-launch`, not a second launcher spelling")
                self.assertIn('"$@"', text, f"{name} forwards its arguments unchanged")
                self.assertEqual(text, template.replace("@ANJIR@", anjir_path),
                                 f"{name} is the template with only the installation path substituted")
                for key in ("--project-root", "--worktrees-root", "--model"):
                    self.assertNotIn(f'{key} "/', text,
                                     f"{name} bakes no per-project value ({key})")
                self.assertNotIn(self.venv, text, f"{name} carries no per-installation venv path")
            # One template, two entrypoints: the bodies are identical on purpose, because the harness family
            # comes from the argv after `--` (which the wrapper forwards unchanged), not from the file name.
            for name in PM_WRAPPERS:
                path = self.rendered(name)
                self.assertTrue(os.path.isfile(path), f"{name} is a separate regular file, not a link")
                self.assertFalse(os.path.islink(path), f"{name} is its own file")

        with self.subTest(aspect="a rendered wrapper forwards argv byte-identically from an unrelated cwd"):
            capture = os.path.join(self.root, "capture.log")
            fakebin = os.path.join(self.root, "fakeanjir")
            os.makedirs(fakebin, mode=0o700, exist_ok=True)
            fake = os.path.join(fakebin, "anjir")
            with open(fake, "w", encoding="utf-8") as handle:
                handle.write("#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\" >> "
                             + shlex.quote(capture) + "; done\nexit 0\n")
            os.chmod(fake, 0o755)
            # The wrapper names the installation's anjir path; an owned copy substitutes the double, so the
            # rendered file itself is never edited.
            owned = os.path.join(self.root, "wrap.sh")
            with open(self.rendered("anjir-pm-claude"), encoding="utf-8") as handle:
                text = handle.read()
            with open(owned, "w", encoding="utf-8") as handle:
                handle.write(text.replace(os.path.join(self.home, ".anjir", "bin", "anjir"), fake))
            os.chmod(owned, 0o755)
            argv = ["--project-root", "/p", "--worktrees-root", "/w", "--model", "m", "--",
                    "claude-profile", "--permission-mode", "acceptEdits", 'say "hi" it\'s me']
            elsewhere = os.path.join(self.root, "elsewhere")
            os.makedirs(elsewhere, mode=0o700, exist_ok=True)
            proc = subprocess.run(["sh", owned, *argv], capture_output=True, text=True, timeout=60,
                                  stdin=subprocess.DEVNULL, cwd=elsewhere,
                                  env=self.env(PATH=fakebin + os.pathsep + self.toolbin))
            self.assertEqual(proc.returncode, 0, proc.stderr)
            with open(capture, encoding="utf-8") as handle:
                forwarded = handle.read().splitlines()
            self.assertEqual(forwarded, ["pm-launch", *argv],
                             "every launcher argument before -- and the harness argv after it are forwarded")

        with self.subTest(aspect="the unsupported path-character guard is retained"):
            bad_venv = os.path.join(self.root, "v|venv")
            proc = self.install("--render-only", env=self.env(ANJIR_VENV=bad_venv))
            self.assertEqual(proc.returncode, 2)
            self.assertIn("unsupported character", proc.stderr)
            self.assertEqual(self.called(), [], "the guard refuses before any tool runs")

        with self.subTest(aspect="a full Mac install compiles through a temporary file and atomic rename"):
            self.mac_tools()
            proc = self.install()
            self.assertEqual(proc.returncode, 0, proc.stderr)
            for name in ("anjir", *PM_WRAPPERS):
                self.assert_executable(self.rendered(name))
            self.assertTrue(os.path.isfile(self.helper),
                            f"the helper was never installed: {os.listdir(os.path.dirname(self.helper))}")
            self.assertFalse(os.path.exists(self.helper + ".new"),
                             "the temporary compile output is renamed away, never left beside the helper")
            compiles = [argv for name, argv in self.calls() if name == "cc"]
            self.assertEqual(len(compiles), 1, f"exactly one compile: {self.calls()}")
            words = shlex.split(compiles[0])
            self.assertIn("-dynamiclib", words)
            self.assertIn("-O2", words)
            self.assertIn(NATIVE_SOURCE, words, "the compile reads the checkout-owned C source")
            self.assertEqual(words[words.index("-o") + 1], self.helper + ".new",
                             "the compiler writes a temporary file, renamed onto the helper afterwards")
            self.assertIn("uv", self.called(), "a full install provisions the venv")
            self.assert_no_forbidden("a full install installs no service, kills no run and elevates never")
            self.assertTrue(os.path.islink(os.path.join(self.home, ".local", "bin", "anjir")),
                            "the full install links the wrapper into ~/.local/bin")
            self.assertIn("doctor", " ".join(argv for _, argv in self.calls()),
                          "the full install ends with the rendered wrapper's doctor run")
            # Spec §16: the policy JSON and native C source stay checkout-owned data alongside Python
            # (`pyproject.toml` sets package=false), so the rendered wrapper names this checkout and resolves
            # them from any cwd.
            self.assertIn(f"REPO='{REPO}'", self.read("bin", "anjir"))
            elsewhere = os.path.join(self.root, "elsewhere2")
            os.makedirs(elsewhere, mode=0o700, exist_ok=True)
            version = subprocess.run([sys.executable, os.path.join(REPO, "anjir.py"), "--version"],
                                     capture_output=True, text=True, timeout=60, stdin=subprocess.DEVNULL,
                                     cwd=elsewhere, env=self.env())
            self.assertEqual(version.returncode, 0, version.stderr)
            self.assertTrue(version.stdout.startswith("anjir "), version.stdout)

        with self.subTest(aspect="a relocated ANJIR_HOME moves only the anjir wrapper; PX8 artefacts stay at ~/.anjir"):
            # Finding 4 / D2: PX8 runtime reads the helper and the PM wrappers at the fixed $HOME/.anjir
            # (`pm-anjir-home` in the write list), so a relocated bridge home must not carry them along.
            relocated = os.path.join(self.root, "relocated")
            self.new_installation()
            self.mac_tools()
            env = self.env(ANJIR_HOME=relocated)
            proc = self.install("--render-only", env=env)
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertEqual(os.listdir(os.path.join(relocated, "bin")), ["anjir"],
                             "the anjir wrapper follows the bridge home and nothing else does")
            self.assert_executable(os.path.join(relocated, "bin", "anjir"))
            for name in PM_WRAPPERS:
                self.assert_executable(self.rendered(name))
                self.assertFalse(os.path.exists(os.path.join(relocated, "bin", name)),
                                 f"{name} must not follow the bridge home")
            self.assertFalse(os.path.exists(os.path.join(self.home, ".anjir", "bin", "anjir")))
            self.assertIn(os.path.join(relocated, "bin", "anjir"), self.read("bin", PM_WRAPPERS[0]),
                          "a PM wrapper still names the relocated anjir wrapper")
            proc = self.install(env=env)  # the full Mac install: the helper target is the compile output
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertEqual(self.helper, os.path.join(self.home, ".anjir", "lib", "seat_sandbox_check.dylib"))
            self.assertTrue(os.path.isfile(self.helper), "the helper lands at $HOME/.anjir/lib")
            compiles = [shlex.split(argv) for name, argv in self.calls() if name == "cc"]
            self.assertEqual([words[words.index("-o") + 1] for words in compiles], [self.helper + ".new"])
            self.assertFalse(os.path.exists(os.path.join(relocated, "lib")),
                             "no helper under the relocated bridge home")

        with self.subTest(aspect="the policy JSON and the native source must be in the checkout distribution"):
            # Spec §16: those two files stay checkout-owned data alongside Python (`package = false`). An
            # installer run from a checkout missing either one must refuse before any provisioning work, rather
            # than render wrappers that would only fail at launch. Each case removes exactly one file, so the
            # two availability checks are independently load-bearing.
            for missing in ("anjirlib/core/seat-write-list.json", "anjirlib/core/native/seat_sandbox_check.c"):
                with self.subTest(missing=missing):
                    self.new_installation()
                    self.mac_tools()
                    partial = os.path.join(self.root, "partial-" + os.path.basename(missing))
                    for keep in ("scripts", "anjirlib/core/native", "anjirlib/core"):
                        os.makedirs(os.path.join(partial, keep), mode=0o700, exist_ok=True)
                    shutil.copytree(os.path.join(REPO, "scripts"), os.path.join(partial, "scripts"),
                                    dirs_exist_ok=True)
                    shutil.copy2(POLICY_SOURCE, os.path.join(partial, "anjirlib", "core",
                                                             os.path.basename(POLICY_SOURCE)))
                    shutil.copy2(NATIVE_SOURCE, os.path.join(partial, "anjirlib", "core", "native",
                                                             os.path.basename(NATIVE_SOURCE)))
                    os.remove(os.path.join(partial, missing))
                    proc = subprocess.run(["sh", os.path.join(partial, "scripts", "install.sh")],
                                          capture_output=True, text=True, timeout=120,
                                          stdin=subprocess.DEVNULL, env=self.env(), cwd=self.root)
                    self.assertNotEqual(proc.returncode, 0,
                                        f"a checkout without {missing} must refuse the backend")
                    self.assertIn(os.path.basename(missing), proc.stderr)
                    self.assertNotIn("uv", self.called(),
                                     "the distribution check precedes venv provisioning")
                    self.assertNotIn("cc", self.called(), "no helper is compiled from an incomplete checkout")

        with self.subTest(aspect="a compiler failure prevents readiness and installs no helper"):
            self.new_installation()
            self.mac_tools(compiler_exit=1)
            proc = self.install()
            self.assertNotEqual(proc.returncode, 0, "a failed compile must not report a successful install")
            self.assertIn("cc", self.called(), "the compile was attempted")
            self.assertIn("compiling", proc.stderr, "the refusal names the failed compile")
            self.assertFalse(os.path.exists(self.helper),
                             "a failed compile leaves no helper, so the Mac backend is never ready")
            self.assertFalse(os.path.exists(self.helper + ".new"), "no temporary compile output is left behind")
            # The load check needs the provisioned interpreter, so provisioning runs first; the readiness steps
            # after the compile (the ~/.local/bin symlink and the doctor run) are what a failure must skip.
            self.assertIn("uv", self.called(), "the venv is provisioned before the helper is verified")
            self.assertLess(self.called().index("uv"), self.called().index("cc"),
                            "the helper is compiled after provisioning, so its load check is real")
            self.assertFalse(os.path.islink(os.path.join(self.home, ".local", "bin", "anjir")),
                             "a failed install does not finish its readiness steps")

        with self.subTest(aspect="a missing Mac prerequisite refuses the Mac backend"):
            for missing in ("sandbox-exec", "log", "cc"):
                with self.subTest(missing=missing):
                    self.new_installation()
                    self.mac_tools()
                    self.remove_tool(missing)
                    proc = self.install()
                    self.assertNotEqual(proc.returncode, 0, f"a missing {missing} must refuse the Mac backend")
                    self.assertIn(missing, proc.stderr)
                    self.assertFalse(os.path.exists(self.helper), "an unready backend installs no helper")
                    self.assertNotIn("uv", self.called(), "the prerequisite check precedes venv provisioning")

        with self.subTest(aspect="a VPS full install verifies the prerequisites instead of repairing them"):
            self.new_installation()
            self.vps_tools()
            proc = self.install()
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertIn("uv", self.called(), "the venv is still provisioned on the VPS")
            self.assertNotIn("cc", self.called(), "the VPS install compiles no Mac helper")
            self.assertFalse(os.path.exists(self.helper), "the VPS install installs no Mac helper")
            self.assert_no_forbidden("an ordinary VPS install elevates never and repairs no package")
            self.assertIn("bwrap", self.called(), "the bwrap version is read, not assumed")
            self.assertIn("strace", self.called(), "the strace options are probed, not assumed")
            for name in PM_WRAPPERS:
                self.assert_executable(self.rendered(name))
        with self.subTest(aspect="the VPS trace set is the §7 list the launcher traces"):
            self.new_installation()
            self.vps_tools()
            self.install()
            traced = [argv for name, argv in self.calls() if name == "strace" and "trace=" in argv]
            self.assertEqual(len(traced), 1, f"exactly one whole-set syscall probe: {self.calls()}")
            self.assertIn("trace=" + ",".join(seat_sandbox.TRACE_SYSCALLS), traced[0],
                          "the installer probes the same §7 set `vps_capabilities()` intersects at launch")
            self.assertIn("openat2", traced[0], "the required native openat2 call is in the probed set")
            for option in REQUIRED_STRACE_OPTIONS:
                self.assertIn(f" {option} ", " " + " ".join(a for n, a in self.calls() if n == "strace") + " ",
                              f"the installer probes {option} too")

        with self.subTest(aspect="the VPS install runs the backend self-test as this ordinary user"):
            self.new_installation()
            self.vps_tools()
            self.install()
            self_tests = [argv for name, argv in self.calls()
                          if name == "bwrap" and "--unshare-pid" in argv]
            self.assertEqual(len(self_tests), 1, f"exactly one backend self-test: {self.calls()}")
            words = shlex.split(self_tests[0])
            for flag in ("--ro-bind", "--dev", "--proc", "--unshare-pid", "--die-with-parent",
                         "--new-session"):
                self.assertIn(flag, words, f"the self-test uses the production bwrap shape ({flag})")
            self.assertNotIn("--unshare-user", words, "spec §7's shape carries no user namespace flag")
            self.assert_no_forbidden("the self-test runs as this user, never under sudo")

        with self.subTest(aspect="a failing VPS self-test refuses backend readiness"):
            self.new_installation()
            self.vps_tools()
            # A bwrap double whose self-test fails while `--version` still answers 0.12.0.
            path = os.path.join(self.bin, "bwrap")
            with open(path, "w", encoding="utf-8") as handle:
                handle.write("#!/bin/sh\n"
                             f"printf '%s %s\\n' bwrap \"$*\" >> {shlex.quote(self.log)}\n"
                             "for a in \"$@\"; do\n"
                             "  if [ \"$a\" = --version ]; then echo 'bubblewrap 0.12.0'; exit 0; fi\n"
                             "done\n"
                             "echo 'bwrap: setting up uid map: Permission denied' >&2\nexit 1\n")
            os.chmod(path, 0o755)
            proc = self.install()
            self.assertNotEqual(proc.returncode, 0, "a failed self-test must refuse the VPS backend")
            self.assertIn("self-test", proc.stderr)
            self.assertNotIn("cc", self.called())

        with self.subTest(aspect="the VPS prerequisite check refuses a wrong bwrap version"):
            self.new_installation()
            self.vps_tools(bwrap_version="bubblewrap 0.13.1")
            proc = self.install()
            self.assertNotEqual(proc.returncode, 0, "spec §16: the approved version is exactly 0.12.0")
            self.assertIn(BWRAP_VERSION, proc.stderr)
            self.assertIn("bwrap", self.called(), "the version is read, not assumed")
            self.assertNotIn("uv", self.called(), "a failed prerequisite check stops before provisioning")

        with self.subTest(aspect="the VPS prerequisite check refuses an unusable strace option"):
            for option in REQUIRED_STRACE_OPTIONS:
                with self.subTest(option=option):
                    self.new_installation()
                    self.vps_tools()
                    path = os.path.join(self.bin, "strace")
                    with open(path, "w", encoding="utf-8") as handle:
                        handle.write("#!/bin/sh\n"
                                     f"printf '%s %s\\n' strace \"$*\" >> {shlex.quote(self.log)}\n"
                                     "for a in \"$@\"; do\n"
                                     f"  if [ \"$a\" = {shlex.quote(option)} ]; then\n"
                                     f"    echo 'strace: invalid option {option}' >&2\n"
                                     "    exit 1\n"
                                     "  fi\n"
                                     "done\n"
                                     "echo 'strace -- version 6.8'\nexit 0\n")
                    os.chmod(path, 0o755)
                    proc = self.install()
                    self.assertNotEqual(proc.returncode, 0, f"a strace without {option} must refuse")
                    self.assertIn(option, proc.stderr)
                    self.assertNotIn("uv", self.called(), "a failed prerequisite check stops before provisioning")

        with self.subTest(aspect="the VPS strace probe passes a value to -s, as real strace requires"):
            # F17c: real strace reads the argument after `-s` as its strsize value, so `strace -s -o ...`
            # fails on every real VPS (strace 6.8: `-s -o` -> invalid -s argument, exit 1). This double has
            # that behaviour, so a bare `-s` probe refuses the backend here exactly as it did on the VPS.
            self.new_installation()
            self.vps_tools()
            self.real_strace()
            proc = self.install()
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertIn("uv", self.called(), "the prerequisite check passed, so provisioning is reached")
            self.assertNotIn("cc", self.called(), "the VPS install compiles no Mac helper")
            self.assert_no_forbidden("a real-strace VPS install elevates never and repairs no package")
            probes = [argv for name, argv in self.calls() if name == "strace"]
            self.assertTrue(any(" -s 4096 " in f" {argv} " for argv in probes),
                            f"the -s probe carries a value, the form `_probe_option` uses: {probes}")
            self.assertIn("trace=" + ",".join(seat_sandbox.TRACE_SYSCALLS), " ".join(probes),
                          "the whole-set syscall probe is still reached after the option probes")
            for name in PM_WRAPPERS:
                self.assert_executable(self.rendered(name))


# LANE-PRUNE Task 4 (R11, R13, AC10): the launch guard refuses a not-usable Claude account before any runner,
# registration or exec, and reaches the account through the executable or CLAUDE_CONFIG_DIR (R13). The reader
# is the same injected seam every other test of this file uses; a fresh answer falls back on the cached state
# (R2), and no refusal text carries a token.
class PmAccountGuardTest(PmFixture):
    """AC10: `launch` reads one fresh profile for the launch's account and refuses a not-usable one early."""

    REFUSAL = (r"^pm-launch: Claude account b is not usable: subscription_status=canceled "
               r"billing_type=none \(checked \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\); nothing was started$")

    def setUp(self):
        super().setUp()
        self.calls.clear()
        self.execs.clear()

    def _patch_reader(self, reader):
        self.patch(mock.patch.object(account_guard, "profile_reader", reader))

    @staticmethod
    def _liveness_path():
        return os.path.join(os.path.expanduser("~"), ".anjir", "lane-liveness.json")

    def _write_liveness(self, entry):
        self.write(self._liveness_path(), json.dumps({"claude:b": entry}))

    def _assert_no_runner(self):
        self.assertNotIn("ensure_runner", self.calls, f"a refusal started the runner ({self.calls})")
        self.assertNotIn("send_frame", self.calls, f"a refusal registered a PM ({self.calls})")
        self.assertNotIn("execvpe", self.calls, f"a refusal exec'ed ({self.calls})")
        self.assertEqual(self.execs, [])

    def test_claude_b_and_config_dir_b_refuse_before_runner(self):
        """R11/R13: a not-usable account refuses before `ensure_runner`, registration and exec."""
        self._patch_reader(lambda config_dir: B)
        with self.subTest(launcher="claude-b"):
            with self.assertRaises(AnjirError) as caught:
                self.launch(("claude-b", "--permission-mode", "acceptEdits"))
            self.assertEqual(caught.exception.code, 2)
            self.assertRegex(str(caught.exception), self.REFUSAL)
            self._assert_no_runner()
        with self.subTest(launcher="CLAUDE_CONFIG_DIR"):
            # Open point 2: production refuses the env under validate_pm_harness first; this case bypasses only
            # that harness-family refusal so the guard itself stays reachable.
            env = {**self.env, "CLAUDE_CONFIG_DIR": os.path.join(os.path.expanduser("~"), ".claude-b")}
            with mock.patch.object(seat_sandbox, "validate_pm_harness", lambda argv, environment: "claude"):
                with self.assertRaises(AnjirError) as caught:
                    self.launch(("claude", "--permission-mode", "acceptEdits"), env=env)
            self.assertEqual(caught.exception.code, 2)
            self.assertRegex(str(caught.exception), self.REFUSAL)
            self._assert_no_runner()

    def test_usable_answer_launches_as_today(self):
        """A usable account reaches the exec exactly as before the guard."""
        self._patch_reader(lambda config_dir: A)
        self.assertEqual(self.launch(("claude-b", "--permission-mode", "acceptEdits")), 0)
        self.assertEqual(len(self.execs), 1, "a usable launch execs exactly once")

    def test_no_answer_uses_the_cached_state(self):
        """R2: a fresh read with no definite answer falls back on the cache; no cache counts as usable."""
        def no_answer(config_dir):
            raise urllib.error.URLError("no answer")

        self._patch_reader(no_answer)
        self._write_liveness({"usable": False, "reason": "subscription_status=canceled", "checked_at": 1})
        with self.assertRaises(AnjirError) as caught:
            self.launch(("claude-b", "--permission-mode", "acceptEdits"))
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("subscription_status=canceled", str(caught.exception))
        self._assert_no_runner()
        self._write_liveness({"usable": True, "reason": "", "checked_at": 1})
        self.calls.clear()
        self.execs.clear()
        self.assertEqual(self.launch(("claude-b", "--permission-mode", "acceptEdits")), 0)
        self.assertEqual(len(self.execs), 1)
        os.unlink(self._liveness_path())
        self.calls.clear()
        self.execs.clear()
        self.assertEqual(self.launch(("claude-b", "--permission-mode", "acceptEdits")), 0)
        self.assertEqual(len(self.execs), 1)

    def test_claude_atria_and_pi_call_no_reader(self):
        """R13: `claude-atria` and Pi are not subscription-account launches, so the guard reads nothing."""
        seen = []
        self._patch_reader(lambda config_dir: seen.append(config_dir) or A)
        self.assertEqual(self.launch(("claude-atria", "--permission-mode", "acceptEdits")), 0)
        self.assertEqual(seen, [])
        self.calls.clear()
        self.execs.clear()
        self.assertEqual(self.launch(("pi", "-p", "hello")), 0)
        self.assertEqual(seen, [])

    def test_plain_claude_refuses_account_a(self):
        """R11/R13: a plain `claude` launch checks account a, not account b."""
        seen = []

        def reader(config_dir):
            seen.append(config_dir)
            return B if config_dir is None else A

        self._patch_reader(reader)
        with self.assertRaises(AnjirError) as caught:
            self.launch(("claude", "--permission-mode", "acceptEdits"))
        self.assertEqual(caught.exception.code, 2)
        self.assertTrue(str(caught.exception).startswith("pm-launch: Claude account a is not usable:"),
                        str(caught.exception))
        self.assertEqual(seen, [None])
        self._assert_no_runner()

    def test_reader_called_once_and_no_token_in_refusal(self):
        """One reader call per launch, and no fake token reaches the refusal text."""
        seen = []
        self._patch_reader(lambda config_dir: seen.append(config_dir) or A)
        self.assertEqual(self.launch(("claude-b", "--permission-mode", "acceptEdits")), 0)
        self.assertEqual(len(seen), 1, "a usable launch makes exactly one fresh profile read")
        self.assertEqual(seen, ["~/.claude-b"], "account b's launch reads account b's config dir")

        def boom(config_dir):
            raise RuntimeError("claude profile HTTP 500 fake-token-123")

        self.calls.clear()
        self.execs.clear()
        self._write_liveness({"usable": False, "reason": "subscription_status=canceled", "checked_at": 1})
        with mock.patch.object(account_guard, "profile_reader", boom):
            with self.assertRaises(AnjirError) as caught:
                self.launch(("claude-b", "--permission-mode", "acceptEdits"))
        self.assertEqual(caught.exception.code, 2)
        self.assertNotIn("fake-token-123", str(caught.exception))
        self._assert_no_runner()
