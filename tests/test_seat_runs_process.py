"""PX3 (spec §4 S9-S14) + PX8 Task 9: `anjir seat-run` end to end through the validated host runner.

Every case runs the real CLI in a separate process against one explicitly started **fixture runner**: a test
Python script below TMPDIR that imports `serve`/`handle_request` and doubles the backend, self-test, completion,
marker, ingestion and spawn seams at Python call seams. The transport, framing, kernel peer check, launch
validation, guard transaction and row writes are the production ones. The client subprocess runs the real parser
and dispatch and only redirects the recorder's private socket factory to the fixture endpoint -- the same seam
the in-process tests patch.

No test starts sandbox-exec, bwrap, strace, the real daemon or the production endpoint, and every endpoint,
home, ledger, area, control root, profile root, log and brief lives below the brief's TMPDIR. A fixture harness
is a test script, not a production bypass flag: the production daemon entrypoint never loads it.

PF Task 6 (merged onto PX8): every CLI launch carries the four mandatory PF inputs, a PF-valid model (one that
resolves a quota lane), a direct-name harness double in PF's closed argv form (`<harness> -p --model M ...`, code
supplied through a fixture-owned file, never through argv) and a fixture `capacity.sh` reader the fixture runner
points `preflight.CAPACITY_SCRIPT` at. The runner-level payload helpers carry `pf_inputs` too (the runner refuses an
execute request without it), so they are PF-evaluated.

This module also owns the shared fixture (`RunnerHarness`, `make_harness`, `payload`, `patch_doubles`,
`LocalRunner`) that the migrated `test_seat_runner.py`, `test_seat_actor.py` and `test_occupancy.py` carriers
import, exactly as `test_handoffs.py` imports `_PiInjector` from `test_pi_adapter.py`.
"""
import hashlib, json, os, shutil, signal, sqlite3, subprocess, sys, tempfile, threading, time, uuid
from contextlib import ExitStack, contextmanager
from unittest import mock

import pf_helpers
import anjirlib.core.preflight as preflight
import anjirlib.core.seat_reports as seat_reports
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_sandbox as seat_sandbox
import anjirlib.core.sessions as sessions
from support import Base

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ANJIR = os.path.join(ROOT, "anjir.py")
PY = sys.executable
# PF R5: a model must resolve a quota lane, and a non-`claude-` one keeps the PX7 `claude-after-ok` rule's scope.
MODEL = "openai/gpt-6.1-sol"
OTHER_MODEL = "openai/gpt-6.1-mini"
CLAUDE_MODEL = "claude-opus-5-5"
MODEL_SLOT = "@MODEL@"  # `command()` leaves the seat-run model to `cli_argv`, which knows it

# ROSTER R7: the host runner admits a launch only for a selected seat, a model in that seat's exact allow-list
# and an effective actor of that model. The runner fixtures launch the historical custom seat `developer`; this
# seeds it (a custom seat derives its allow-list from its concrete actors) with one actor per fixture model.
FIXTURE_SEAT = "developer"
FIXTURE_MODELS = (MODEL, OTHER_MODEL, CLAUDE_MODEL, "m1", "kenari/deepseek-v4-1-flash", "zai/glm-5",
                  "openai/gpt-6.1-race")


def fixture_policy_text(seat=FIXTURE_SEAT, models=FIXTURE_MODELS):
    """First-cut roster text: one actor per model and one custom seat listing them in order."""
    actors = "".join(f'[actors.fx{index}]\nname = "Fixture {index}"\nmodel = "{model}"\n\n'
                     for index, model in enumerate(models))
    names = ", ".join(f'"fx{index}"' for index in range(len(models)))
    return actors + f'[seats.{seat}]\nnickname = "Dev"\nposition = "Developer"\nactors = [{names}]\n'


# COMPETENCE R6: a `develop` launch carries labels and its actor needs a ceiling. The fixture actors are not
# shipped actors (no baseline row), so the seed gives each a stack `declare` of `high` for the fixture stack.
FIXTURE_STACK = "fixture"
FIXTURE_TIER = "mid"
FIXTURE_LABELS = {"stack": FIXTURE_STACK, "tier": FIXTURE_TIER}
FIXTURE_LABEL_ARGS = (f"--stack={FIXTURE_STACK}", f"--tier={FIXTURE_TIER}")


def seed_fixture_competence(conn, models=FIXTURE_MODELS, stack=FIXTURE_STACK, actors=None):
    """Per actor, a stack `declare` of `high` and a proven record at the fixture tier (15 `ok` run events), so a
    labelled fixture `develop` launch is admitted silently (several tests compare stderr exactly, and an
    `unproven` cell would add the admit notice). ACTORS is `{actor id: model}`; the default is the fixture
    actors `fx<index>`. Plain INSERTs into the append-only table."""
    import time as time_module
    import anjirlib.core.competence as competence_module
    import anjirlib.core.db as db_module
    if actors is None:
        actors = {f"fx{index}": model for index, model in enumerate(models)}
    machine = "f" * 32  # a fixed id: seeding must not create the ledger's own `machine-id` file
    base = time_module.time() - 86400.0
    with db_module.tx(conn):
        for actor, model in actors.items():
            competence_module.write_event(conn, machine, base, "declare", actor, model, stack=stack,
                                          tier="high", by="test")
            for index in range(competence_module.THRESHOLDS.proven_n):
                competence_module.insert_event(conn, competence_module.new_event(
                    machine=machine, at=base + index, kind="run", actor=actor, model=model, stack=stack,
                    tier=FIXTURE_TIER, source="real-task", result="ok", by="test"), ignore=False)


def seed_fixture_policy(ledger, seat=FIXTURE_SEAT, models=FIXTURE_MODELS):
    """Seed the served `config.db` user layer next to LEDGER with the fixture seat (see FIXTURE_SEAT), and the
    stack `declare` events its actors need to be admitted for a labelled `develop` run."""
    from support import seed_config
    import anjirlib.core.db as db_module
    conn = db_module.connect(ledger)
    try:
        seed_config(conn, fixture_policy_text(seat, models), replace=False)  # merge: never drop the test's own layer
        seed_fixture_competence(conn, models)
    finally:
        conn.close()

GIT_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@t",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@t",
}

# The fixture runner. `serve` and `handle_request` are the production ones; only the backend, completion,
# marker, ingestion, home and spawn edges are doubles. The spawn double starts the argv it is given (the final
# harness argv, including PF's fixed prompt for Pi/Codex), so the fixture harness double below is what actually
# runs inside the run's own process group.
DAEMON = '''\
import json, os, subprocess, sys, threading, time
sys.path.insert(0, __REPO__)
import anjirlib.core.preflight as preflight
import anjirlib.core.seat_reports as seat_reports
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_sandbox as seat_sandbox

preflight.CAPACITY_SCRIPT = __import__("pathlib").Path(os.environ["PX8T_CAPACITY"])
endpoint = os.environ["PX8T_ENDPOINT"]
roots = seat_sandbox.RuntimeRoots(area_root=os.environ["PX8T_AREA"],
                                  control_root=os.environ["PX8T_CTL"],
                                  profile_root=os.environ["PX8T_AREA"])
home = os.environ["PX8T_HOME"]
state = {"payload": None}


def note(text):
    with open(os.environ["PX8T_CALLS"], "a", encoding="utf-8") as handle:
        handle.write(text + "\\n")


def complete_mac(*, leader, run_id, started_at, group, allow, deny, member):
    note("complete_mac")
    leader.wait(30)
    return True


def backend_argv(expanded, backend, run_id, argv, project, capabilities=None):
    compiled, profile = real_backend_argv(expanded, backend, run_id, argv, project, capabilities)
    with open(os.environ["PX8T_BACKENDS"], "a", encoding="utf-8") as handle:
        handle.write(json.dumps(compiled) + "\\n")
    return list(argv), profile


def spawn(argv, **kwargs):
    note("spawn")
    with open(os.environ["PX8T_PAYLOADS"], "a", encoding="utf-8") as handle:
        handle.write(json.dumps(state["payload"], sort_keys=True) + "\\n")
    return subprocess.Popen(argv, stdin=kwargs.get("stdin"),
                            stdout=kwargs.get("stdout"), stderr=kwargs.get("stderr"),
                            env=kwargs.get("env"), cwd=kwargs.get("cwd"), start_new_session=True)


seat_sandbox.runtime_roots = lambda platform: roots


def provision_grants(expanded):
    note("provision_grants")
    return []


def self_test(expanded, backend, run_id, python):
    note("self_test")
    return {"result": "pass", "detail": {"run_id": run_id}}


seat_sandbox.provision_grants = provision_grants
seat_sandbox.self_test = self_test
seat_sandbox.complete_mac = complete_mac
seat_sandbox.marker_probe = lambda expanded, backend, run_id, python, trace_path=None, observe=None: {
    "result": "marker-seen", "marker_seen": True, "diagnostics": []}
seat_sandbox.load_native_helper = lambda path: (lambda pid, allow, deny: 0)
seat_reports.register_database = lambda home_, db_path: []
seat_reports.ingest_mac = lambda conn, source: []
seat_runner._platform = lambda: "darwin"
seat_runner._home = lambda: home
seat_runner._anjir_home = lambda: home
real_backend_argv = seat_runner._backend_argv
seat_runner._backend_argv = backend_argv
seat_runner._spawn = spawn


class CancelFrames(list):
    """Fixture seam: wait on the reader's append, never on a timing sleep."""
    def __init__(self):
        super().__init__()
        self.changed = threading.Condition()

    def append(self, value):
        with self.changed:
            super().append(value)
            self.changed.notify_all()

    def wait_for_count(self, count, timeout):
        with self.changed:
            return self.changed.wait_for(lambda: len(self) >= count, timeout)


def _trace(path, text):
    if path:
        with open(path, "a", encoding="utf-8") as handle:
            handle.write(f"{time.monotonic_ns()} daemon {text}\\n")


def handler(conn):
    state["payload"] = conn.request["payload"]
    marker = conn.request["payload"].get("env", {}).get("ANJIR_CLAUDE_COMMAND", "")
    expected_text, _, trace = marker.partition(":")
    # `handle_request` can return when its child exits while the per-connection
    # reader is still receiving the client's queued signal.  Preserve that
    # reader until its fixture-observable append, rather than snapshotting the
    # list on a scheduler-dependent race.
    conn.cancel_frames = CancelFrames()
    seat_runner.handle_request(conn.request, conn.fds, conn.peer, conn)
    _trace(trace, f"handle-returned cancels={list(conn.cancel_frames)}")
    expected = int(expected_text or "0")
    if expected and not conn.cancel_frames.wait_for_count(expected, 5):
        raise RuntimeError(f"reader received {len(conn.cancel_frames)} of {expected} expected cancels")
    _trace(trace, f"reader-observed cancels={list(conn.cancel_frames)}")
    if conn.cancel_frames:
        with open(os.environ["PX8T_CANCELS"], "w", encoding="utf-8") as handle:
            handle.write(json.dumps(conn.cancel_frames))


class Stop:
    def is_set(self):
        return os.path.exists(os.environ["PX8T_STOP"]) or os.getppid() != int(os.environ["PX8T_PARENT"])


seat_runner.serve(endpoint, handler, Stop(), lock=False)
'''

# The CLI subprocess: the real parser and dispatch, with only the recorder's private socket factory pointed at
# the fixture endpoint. No production endpoint knob and no production test flag.
CLIENT = '''\
import os, signal, sys, time
sys.path.insert(0, __REPO__)
def _trace(text):
    path = os.environ.get("PX8T_TRACE")
    if path:
        with open(path, "a", encoding="utf-8") as handle:
            handle.write(f"{time.monotonic_ns()} client {text}\\n")
import anjirlib.core.seat_recorder as seat_recorder
import anjirlib.core.seat_runner as seat_runner
seat_recorder._runner_client = lambda: seat_runner.connect_runner(__ENDPOINT__)
_real_recv_frame = seat_runner.recv_frame
def _delayed_accept(*args, **kwargs):
    reply, fds = _real_recv_frame(*args, **kwargs)
    if reply.get("response") == "accepted" and os.environ.get("PX8T_DELAY_ACCEPTED"):
        time.sleep(float(os.environ["PX8T_DELAY_ACCEPTED"]))
    return reply, fds
seat_runner.recv_frame = _delayed_accept
_real_send_frame = seat_runner.send_frame
_sent_second = False
def _second_signal_during_cancel(sock, frame, *args, **kwargs):
    global _sent_second
    if (not _sent_second and os.environ.get("PX8T_SECOND_SIGNAL_DURING_CANCEL")
            and frame.get("verb") == "cancel"):
        _sent_second = True
        _trace("injecting SIGINT during SIGTERM cancel send")
        os.kill(os.getpid(), signal.SIGINT)
    _trace(f"writing {frame.get('verb')} signal={frame.get('payload', {}).get('signal')}")
    result = _real_send_frame(sock, frame, *args, **kwargs)
    _trace(f"wrote {frame.get('verb')} signal={frame.get('payload', {}).get('signal')}")
    return result
seat_runner.send_frame = _second_signal_during_cancel
import anjir
sys.exit(anjir.main(sys.argv[1:]))
'''


class FakeProc:
    """A spawn double with the small Popen surface orchestration touches (no real process)."""

    def __init__(self, pid=424242, code=0):
        self.pid = pid
        self.returncode = code

    def poll(self):
        return self.returncode

    def wait(self, timeout=None):
        return self.returncode


class FakeConn:
    """The `Connection` surface `handle_request` uses, recording every response frame in order."""

    def __init__(self, frame):
        self.request = frame
        self.frames = []
        self.run_id = None
        self.accepted = False
        self.finished = False
        self.stdin = None
        self.stdout = None
        self.stderr = None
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
        return True

    def cancel_wait(self, timeout=None):
        return self.cancel_event.wait(timeout)


class RunnerHarness:
    """One explicitly started fixture runner plus its fixture git root, operator brief store and home.

    `start()` records the daemon pid and its stop file; `stop()` ends the process group with a bounded wait and
    asserts it is gone. Every path is below the caller's owned TMPDIR directory.
    """

    def __init__(self, case, root, *, slice="px3", ledger=None, project="px3proj", repo=None, slice_dir=None):
        self.case = case
        self.root = root
        self.slice = slice
        self.repo = os.path.realpath(repo or os.path.join(root, "repo"))
        if not os.path.isdir(self.repo):
            os.makedirs(self.repo)
            self.git("init", "-q")
            self.write(os.path.join(self.repo, ".anjir", "project.toml"), f'schema=1\nid="{project}"\n')
            self.git("add", "-A")
            self.git("commit", "-q", "-m", "root")
        self.project = project
        self.ops = os.path.join(self.repo, ".devrun", slice_dir or slice)
        self.briefs = os.path.join(self.ops, "briefs")
        os.makedirs(self.briefs, exist_ok=True)
        self.brief = os.path.join(self.briefs, "seat.md")
        self.brief_bytes = ("# Task brief\n\n## Scope and writable root\n\n"
                            f"writable-root: {self.repo}\n").encode()
        self.write_brief()
        self.ledger = ledger or os.path.join(root, "state.db")
        self.home = os.path.join(root, "home")
        os.makedirs(self.home, mode=0o700, exist_ok=True)
        self.roots = seat_sandbox.RuntimeRoots(area_root=os.path.join(root, "run", "anjir"),
                                              control_root=os.path.join(root, "run", "anjir-ctl"),
                                              profile_root=os.path.join(root, "run", "anjir"))
        self.bin = os.path.join(root, "bin")
        os.makedirs(self.bin, exist_ok=True)
        self.endpoint = os.path.join(root, "sock")
        assert len(os.fsencode(self.endpoint)) <= seat_runner.SUN_PATH_MAX, self.endpoint
        self.calls = os.path.join(root, "calls.txt")
        self.cancels = os.path.join(root, "cancels.json")
        self.payloads = os.path.join(root, "payloads.jsonl")
        self.backends = os.path.join(root, "backends.jsonl")
        self.backend_argv = []
        self.stop_path = os.path.join(root, "stop")
        self.daemon = os.path.join(root, "daemon.py")
        self.client = os.path.join(root, "cli.py")
        self.proc = None
        self.log = os.path.join(root, "daemon.log")
        # PF R5: the product-relative `capacity.sh` is replaced by a fixture reader the daemon points
        # `preflight.CAPACITY_SCRIPT` at (no network, no credentials); the marker file proves it was (not) run.
        self.capacity = os.path.join(root, "capacity.sh")
        self.capacity_marker = os.path.join(root, "capacity-ran")
        self.write(self.capacity, pf_helpers._CAPACITY_FIXTURE)
        os.chmod(self.capacity, 0o755)
        self.codes = os.path.join(root, "codes")

    # -- filesystem -------------------------------------------------------------------------------------
    def git(self, *args):
        subprocess.run(["git", "-C", self.repo, *args], check=True, capture_output=True, text=True,
                       timeout=20, env={**os.environ, **GIT_ENV})

    @staticmethod
    def write(path, text):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(text)

    def head(self):
        """The fixture git root's actual HEAD, the value PF's `--head` is checked against."""
        return subprocess.run(["git", "-C", self.repo, "rev-parse", "HEAD"], check=True, capture_output=True,
                              text=True, timeout=20, env={**os.environ, **GIT_ENV}).stdout.strip()

    def write_brief(self, data=None):
        with open(self.brief, "wb") as handle:
            handle.write(self.brief_bytes if data is None else data)

    def sha(self):
        return hashlib.sha256(self.brief_bytes).hexdigest()

    # -- lifecycle --------------------------------------------------------------------------------------
    def start(self):
        seed_fixture_policy(self.ledger)
        self.write(self.daemon, DAEMON.replace("__REPO__", repr(ROOT)))
        self.write(self.client, CLIENT.replace("__REPO__", repr(ROOT)).replace("__ENDPOINT__",
                                                                              repr(self.endpoint)))
        env = {**os.environ, "PX8T_ENDPOINT": self.endpoint, "PX8T_AREA": self.roots.area_root,
               "PX8T_CTL": self.roots.control_root, "PX8T_HOME": self.home, "PX8T_CALLS": self.calls,
               "PX8T_PAYLOADS": self.payloads, "PX8T_BACKENDS": self.backends,
               "PX8T_STOP": self.stop_path, "PX8T_PARENT": str(os.getpid()),
               "PX8T_CANCELS": self.cancels, "PX8T_CAPACITY": self.capacity,
               "PF_CAPACITY_MARKER": self.capacity_marker}
        target = open(self.log, "ab")
        try:
            self.proc = subprocess.Popen([PY, self.daemon], stdin=subprocess.DEVNULL, stdout=target,
                                         stderr=subprocess.STDOUT, env=env, start_new_session=True)
        finally:
            target.close()
        self.case.addCleanup(self.stop)
        deadline = time.time() + 10
        while time.time() < deadline:
            if os.path.exists(seat_runner.runner_record_path(self.endpoint)):
                return self
            if self.proc.poll() is not None:
                break
            time.sleep(0.02)
        self.stop()
        raise AssertionError(f"fixture runner never became ready: {self.log_text()[-2000:]}")

    def log_text(self):
        try:
            with open(self.log, encoding="utf-8", errors="replace") as handle:
                return handle.read()
        except FileNotFoundError:
            return ""

    def stop(self):
        if self.proc is None:
            return
        try:
            with open(self.stop_path, "w", encoding="utf-8") as handle:
                handle.write("stop")
        except OSError:
            pass
        deadline = time.time() + 10
        while time.time() < deadline and self.proc.poll() is None:
            time.sleep(0.02)
        if self.proc.poll() is None:
            try:
                os.killpg(os.getpgid(self.proc.pid), signal.SIGKILL)
            except OSError:
                pass
        self.proc.wait(timeout=10)
        assert self.proc.poll() is not None, f"fixture runner {self.proc.pid} is still alive"

    # -- observations ------------------------------------------------------------------------------------
    def calls_of(self, name):
        try:
            with open(self.calls, encoding="utf-8") as handle:
                return [line for line in handle.read().splitlines() if line == name]
        except FileNotFoundError:
            return []

    def spawns(self):
        return self.calls_of("spawn")

    def edges(self):
        """Every named edge the fixture runner recorded, in call order."""
        try:
            with open(self.calls, encoding="utf-8") as handle:
                return handle.read().splitlines()
        except FileNotFoundError:
            return []

    def seen_backend_argv(self):
        """Backend argv compiled by the real implementation before this fixture replaces it with the harness."""
        try:
            with open(self.backends, encoding="utf-8") as handle:
                from_file = [json.loads(line) for line in handle.read().splitlines() if line.strip()]
        except FileNotFoundError:
            from_file = []
        return from_file + list(self.backend_argv)

    def seen_payloads(self):
        """Every payload the fixture spawn edge saw: the daemon's file plus any in-process runner's record."""
        try:
            with open(self.payloads, encoding="utf-8") as handle:
                from_file = [json.loads(line) for line in handle.read().splitlines() if line.strip()]
        except FileNotFoundError:
            from_file = []
        return from_file + list(getattr(self, "in_process_payloads", []))

    def cancel_signals(self):
        try:
            with open(self.cancels, encoding="utf-8") as handle:
                return json.load(handle)
        except FileNotFoundError:
            return []

    def rows(self):
        return ledger_rows(self.ledger)

    def executed(self):
        return ledger_rows(self.ledger, "executed")

    def refusals(self):
        return ledger_rows(self.ledger, "refusal")

    # -- the recognized-basename executable double and the real CLI --------------------------------------
    def double(self, name="claude", code=None):
        """A direct-name harness double in its own directory: it ignores the harness's own options and prompt and
        runs the fixture-owned code file (PF R7 forbids code in argv), passing the harness arguments on as the
        child's `sys.argv[1:]` so a test can still observe them."""
        directory = os.path.join(self.bin, uuid.uuid4().hex[:8])
        os.makedirs(directory)
        path = os.path.join(directory, name)
        script = os.path.join(directory, "code.py")
        with open(script, "w", encoding="utf-8") as handle:
            handle.write(code if code is not None else "pass\n")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(f'#!/bin/sh\nexec {PY} {script} "$@"\n')
        os.chmod(path, 0o755)
        return path

    def command(self, code, *, harness="claude", model=MODEL_SLOT):
        """`<harness double> <PF's closed headless form>`: a real child with a recognized basename.

        The model slot is filled by `cli_argv` (the seat-run model), so a test names the model once.
        """
        if harness == "claude":
            options = ["-p", "--model", model, "--permission-mode", "acceptEdits"]
        elif harness == "codex":
            options = ["exec", "-m", model, "-s", "danger-full-access"]
        else:
            options = ["-p", "--model", model]
        return [self.double(harness, code)] + options

    def cli_env(self, extra=None):
        """The CLI subprocess environment: no alternate harness home and `ANJIR_DB` at this fixture ledger.

        `ANJIR_DB` is set explicitly because the CLI snapshots the absolute served ledger from its own bootstrap
        resolution; without it the default would be the real installation's `~/.anjir/state.db`, which no test
        may read or write.
        """
        env = clean_env()
        env["ANJIR_DB"] = self.ledger
        env.update(extra or {})
        return env

    def pf_basis(self, model, phase):
        """`first-of-kind` is per project/model/phase, so a later launch names the first ended executed run."""
        for row in self.executed():
            if row["model"] == model and row["phase"] == phase and row["ended_at"] is not None \
                    and row["project_id"] == self.project:
                return row["id"]
        return "first-of-kind"

    def cli_argv(self, cmd, log=None, *, slice=None, phase="develop", seat="developer", model=MODEL,
                 brief=True, env=(), override=(), harness_ref=(), serial=0, head=True, estimate="0pct",
                 basis=None, resume_run=None, pf=True, labels=True):
        slice = self.slice if slice is None else slice
        if log is None:
            log = os.path.join(self.ops, f"run{serial}-{uuid.uuid4().hex[:6]}.log")
        opts = [f"--slice={slice}", f"--phase={phase}", f"--seat={seat}", f"--model={model}", f"--log={log}"]
        if labels and phase == "develop":  # COMPETENCE R6: a `develop` launch carries both labels
            opts += FIXTURE_LABEL_ARGS
        brief_path = self.brief if brief is True else brief
        brief_opts = [] if brief is False else [f"--brief={brief_path}"]
        resume_opts = [] if resume_run is None else [f"--resume-run={resume_run}"]
        pf_opts = []
        if pf:  # PF R2: the four mandatory inputs; `None` omits a flag, any other value is the given text
            head_value = self.head() if head is True else head
            basis_value = self.pf_basis(model, phase) if basis is None else basis
            pf_opts = [f"--head={head_value}"] if head_value is not None else []
            pf_opts += [f"--estimate={estimate}"] if estimate is not None else []
            pf_opts += [f"--basis={basis_value}"] if basis_value is not False else []
        cmd = [model if part == MODEL_SLOT else part for part in cmd]
        return [PY, self.client, "seat-run", *opts, *brief_opts, *pf_opts, *resume_opts,
                *[f"--env={x}" for x in env], *override, *[f"--harness-ref={ref}" for ref in harness_ref],
                "--", *cmd], log

    def run_cli(self, cmd, log=None, *, input="", cwd=None, child_env=None, **over):
        argv, log = self.cli_argv(cmd, log, **over)
        return subprocess.run(argv, input=input, capture_output=True, text=True, cwd=cwd or self.repo,
                              env=self.cli_env(child_env), timeout=60), log

    def cli_popen(self, cmd, log=None, **over):
        """A CLI process left running, for the concurrency and signal carriers."""
        argv, log = self.cli_argv(cmd, log, **over)
        proc = subprocess.Popen(argv, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, text=True, cwd=self.repo, env=self.cli_env())
        self.case.addCleanup(proc.kill)
        return proc, log


HARNESS_HOMES = ("CLAUDE_HOME", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME",
                 "XDG_STATE_HOME", "PI_CODING_AGENT_SESSION_DIR", "PI_CODING_AGENT_DIR", "PI_SESSION_DIR",
                 "PI_CONFIG_DIR")


def clean_env():
    """The test process's environment without every alternate harness home.

    `support.Base` exports CLAUDE_HOME/CODEX_HOME under its own temp root for transcript isolation; spec §5
    refuses an alternate harness home as a redirect outside the write list, so a seat-run child must not inherit
    one. Nothing else is filtered: the eleven launcher names stay set on purpose (their removal is asserted).
    """
    return {key: value for key, value in os.environ.items() if key not in HARNESS_HOMES}


def ledger_rows(path, kind=None):
    """The ledger's rows (oldest first), optionally filtered by kind; [] for a missing/unreadable file."""
    if not os.path.exists(path) or not os.path.isfile(path):
        return []
    conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True, timeout=10)
    conn.row_factory = sqlite3.Row
    try:
        found = [dict(row) for row in conn.execute("SELECT * FROM seat_runs ORDER BY started_at, id")]
    except sqlite3.Error:
        return []
    finally:
        conn.close()
    if kind == "executed":
        return [row for row in found if row["kind"] in (None, "seat")]
    if kind == "refusal":
        return [row for row in found if row["kind"] == "refusal"]
    return found


def make_harness(case, *, start=True, **over):
    """A TMPDIR-owned fixture root plus (by default) one started fixture runner registered for cleanup."""
    root = tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"])
    case.addCleanup(shutil.rmtree, root, True)
    harness = RunnerHarness(case, root, **over)
    return harness.start() if start else harness


def payload(harness, ledger, **fields):
    """One execute-mode request body with every §3 field and PF's three raw inputs, for the in-process carriers.

    The runner refuses an execute request without `pf_inputs`, so the body carries a PF-valid model, PF's closed
    argv form and the HEAD/estimate/basis the fixture launch needs.
    """
    model = fields.get("model", MODEL)
    phase = fields.get("phase", "develop")
    body = {"kind": "seat", "mode": "execute", "slice": harness.slice, "phase": phase,
            "seat": "developer", "model": model,
            "argv": ["claude", "-p", "--model", model, "--permission-mode", "acceptEdits"],
            "cwd": harness.repo, "project_id": harness.project, "db_path": ledger,
            "log": os.path.join(harness.ops, f"ip-{uuid.uuid4().hex[:8]}.log"),
            "brief_path": harness.brief, "brief_sha256": harness.sha(), "env": {}, "env_names": [],
            "override": None, "harness_ref": None, "resume_run": None, "guard_rules": [], "actor": None,
            "seat_address": None, "gap_line": None,
            "pf_inputs": {"head": [harness.head()], "estimate": ["0pct"],
                          "basis": [harness.pf_basis(model, phase)]}}
    if body["mode"] == "execute" and phase == "develop":  # COMPETENCE R6: a `develop` launch carries both labels
        body["competence"] = dict(FIXTURE_LABELS)
    body.update(fields)
    if body["mode"] == "execute":
        body.pop("refusal_reason", None)
    else:
        body.setdefault("refusal_reason", "preflight refusal")
    return body


def patch_doubles(stack, harness, *, spawn=None):
    """Every backend/completion/marker/ingestion/spawn/home seam, patched at its literal Python target."""
    real_backend_argv = seat_runner._backend_argv

    def direct_harness_argv(expanded, backend, run_id, argv, project, capabilities=None):
        compiled, profile = real_backend_argv(expanded, backend, run_id, argv, project, capabilities)
        harness.backend_argv.append(compiled)
        return list(argv), profile

    stack.enter_context(mock.patch.object(seat_sandbox, "runtime_roots", lambda platform: harness.roots))
    stack.enter_context(mock.patch.object(seat_sandbox, "provision_grants", lambda expanded: []))
    stack.enter_context(mock.patch.object(
        seat_sandbox, "self_test",
        lambda expanded, backend, run_id, python: {"result": "pass", "detail": {"run_id": run_id}}))
    stack.enter_context(mock.patch.object(
        seat_sandbox, "complete_mac",
        lambda *, leader, run_id, started_at, group, allow, deny, member: (leader.wait(30), True)[-1]))
    stack.enter_context(mock.patch.object(
        seat_sandbox, "marker_probe",
        lambda expanded, backend, run_id, python, trace_path=None, observe=None: {
            "result": "marker-seen", "marker_seen": True, "diagnostics": []}))
    stack.enter_context(mock.patch.object(seat_sandbox, "load_native_helper",
                                         lambda path: (lambda pid, allow, deny: 0)))
    stack.enter_context(mock.patch.object(seat_reports, "register_database", lambda home, db_path: []))
    stack.enter_context(mock.patch.object(seat_reports, "ingest_mac", lambda conn, source: []))
    stack.enter_context(mock.patch.object(seat_runner, "_backend_argv", direct_harness_argv))
    stack.enter_context(mock.patch.object(seat_runner, "_spawn", spawn or (lambda argv, **kw: FakeProc())))
    stack.enter_context(mock.patch.object(seat_runner, "_platform", lambda: "darwin"))
    stack.enter_context(mock.patch.object(seat_runner, "_home", lambda: harness.home))
    stack.enter_context(mock.patch.object(seat_runner, "_anjir_home", lambda: harness.home))
    stack.enter_context(mock.patch.object(seat_runner, "_now", lambda: 1000.0))


class LocalRunner:
    """An in-process `serve` thread with the same doubles, for an in-process CLI or `run_seat` call.

    The patched client factory is the recorder's private seam, so no production endpoint is touched. Used by the
    carriers that must drive the CLI or `run_seat` in this process (they cannot spawn a nested CLI).
    """

    def __init__(self, case, harness, spawn=None):
        self.case = case
        self.harness = harness
        self.endpoint = os.path.join(os.path.dirname(harness.endpoint), "inproc-sock")
        self.stack = ExitStack()
        self.stop = None
        self.thread = None
        self.spawn = spawn

    def __enter__(self):
        import anjirlib.core.seat_recorder as seat_recorder
        self.stack.__enter__()
        patch_doubles(self.stack, self.harness, spawn=self.spawn or self.real_spawn)
        self.stack.enter_context(mock.patch.object(preflight, "CAPACITY_SCRIPT",
                                                   __import__("pathlib").Path(self.harness.capacity)))
        self.stack.enter_context(mock.patch.dict(os.environ, {"PF_CAPACITY_MARKER": self.harness.capacity_marker}))
        self.stack.enter_context(mock.patch.object(
            seat_recorder, "_runner_client",
            lambda: seat_runner.connect_runner(self.endpoint)))

        def handler(conn):
            self.harness.in_process_payloads = getattr(self.harness, "in_process_payloads", [])
            self.harness.in_process_payloads.append(conn.request["payload"])
            seat_runner.handle_request(conn.request, conn.fds, conn.peer, conn)

        self.stop = threading.Event()
        self.thread = threading.Thread(
            target=lambda: seat_runner.serve(self.endpoint, handler, self.stop), daemon=True)
        self.thread.start()
        deadline = time.time() + 5
        while time.time() < deadline:
            if os.path.exists(seat_runner.runner_record_path(self.endpoint)):
                return self
            if not self.thread.is_alive():
                break
            time.sleep(0.02)
        self.__exit__(None, None, None)
        raise AssertionError("the in-process fixture runner never became ready")

    def real_spawn(self, argv, **kwargs):
        """Start the payload's own argv (a recognized-basename harness double), in a new process group."""
        proc = subprocess.Popen(argv, stdin=kwargs.get("stdin"), stdout=kwargs.get("stdout"),
                                stderr=kwargs.get("stderr"), env=kwargs.get("env"), cwd=kwargs.get("cwd"),
                                start_new_session=True)
        self.case.addCleanup(_reap, proc)
        return proc

    def __exit__(self, *exc):
        if self.stop is not None:
            self.stop.set()
        if self.thread is not None:
            self.thread.join(30)
            assert not self.thread.is_alive(), "the in-process fixture runner did not stop"
        return self.stack.__exit__(*exc)


def _reap(proc):
    """Stop and join one fixture child this process started, with a bounded wait."""
    if proc.poll() is None:
        try:
            os.killpg(os.getpgid(proc.pid), signal.SIGKILL)
        except OSError:
            try:
                proc.kill()
            except OSError:
                pass
    try:
        proc.wait(timeout=10)
    except subprocess.TimeoutExpired:
        pass
    assert proc.poll() is not None, f"fixture child {proc.pid} is still alive"


class ProcBase(Base):
    n = 0

    def setUp(self):
        super().setUp()
        self.harness = make_harness(self, ledger=self.db)

    def child(self, code, **over):
        return self.harness.command(code, **over)

    def argv(self, cmd, log=None, **over):
        ProcBase.n += 1
        return self.harness.cli_argv(cmd, log, serial=ProcBase.n, **over)

    def seat(self, cmd, log=None, **over):
        ProcBase.n += 1
        return self.harness.run_cli(cmd, log, serial=ProcBase.n, **over)

    def rows(self):
        return self.harness.rows()

    def executed(self):
        return self.harness.executed()

    def refusals(self):
        return self.harness.refusals()

    @staticmethod
    def read(path):
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read()

    def test_s09_success_row_and_lines(self):
        cmd = self.child("print('working'); print('OK')")
        r, log = self.seat(cmd)
        self.assertEqual(r.returncode, 0, r.stderr)
        start, end = r.stdout.splitlines()
        rid = start.split()[1]
        self.assertEqual(start, f"seat-run {rid} start slice=px3 phase=develop seat=developer model={MODEL} actor=fx0 seat_address=developer@px3proj log={log}")
        self.assertRegex(end, r"^seat-run r-[0-9a-f]{12} end exit=0 verdict=ok minutes=\d+\.\d$")
        self.assertEqual(self.read(log), "working\nOK\n")
        (backend_argv,) = self.harness.seen_backend_argv()
        self.assertEqual(backend_argv[:2], [seat_sandbox.SANDBOX_EXEC, "-f"])
        self.assertEqual(backend_argv[3:5], ["--", cmd[0]])
        (row,) = self.executed()
        self.assertEqual((row["id"], row["exit_code"], row["verdict"], row["verdict_line"]), (rid, 0, "ok", "OK"))
        self.assertEqual(row["command"], "claude")
        self.assertEqual(os.path.realpath(row["cwd"]), self.harness.repo)
        self.assertEqual(row["log"], log)
        self.assertEqual(row["project_id"], sessions.project_id(self.harness.repo))
        self.assertEqual(row["kind"], "seat")
        self.assertIsNotNone(row["ended_at"])
        # Review Focus 4: two recorders at once on one database both finish. The runner serializes only the
        # guard/insertion transaction, never the whole run lifetime.
        procs = []
        for i in range(2):
            procs.append(self.harness.cli_popen(self.child("import time; time.sleep(1); print('OK')"))[0])
        for p in procs:
            out, err = p.communicate(timeout=60)
            self.assertEqual(p.returncode, 0, (out, err))
        rows = self.executed()
        self.assertEqual(len(rows), 3)
        self.assertTrue(all(x["ended_at"] is not None and x["exit_code"] == 0 for x in rows))
        # cr-1 finding 2 + spec 1.2 S9: with the caller's stdout closed by its reader before the start line,
        # a child that exits 3 still runs, the client exits 3 and the row is finished with exit 3.
        argv, log = self.argv(self.child("import sys; print('working'); print('OK'); sys.exit(3)"))
        rd, wr = os.pipe()
        os.close(rd)  # no reader: the runner's start line gets EPIPE
        try:
            rec = subprocess.Popen(argv, stdout=wr, stderr=subprocess.PIPE, text=True, cwd=self.harness.repo,
                                   env=clean_env())
        finally:
            os.close(wr)
        _, err = rec.communicate(timeout=60)
        self.assertEqual(rec.returncode, 3, err)
        row = self.executed()[-1]
        self.assertEqual((row["exit_code"], row["verdict"], row["verdict_line"]), (3, "error", "OK"))
        self.assertIsNotNone(row["ended_at"])
        self.assertEqual(self.read(log), "working\nOK\n")  # the child ran and its output reached the log
        # R3 step 7 (cr-1 finding 5): the ledger is never inside the run's writable grants, so a deliberate
        # child write is a denied write under a real backend. Here the fixture double has no backend, so the
        # child's DROP succeeds; what remains load-bearing is that a reporting failure at close time is a
        # diagnostic and never changes the client's raw status.
        code = ("import os, sqlite3, sys\n"
                "conn = sqlite3.connect(os.environ['ANJIR_DB'])\n"
                "conn.execute('DROP TABLE seat_runs')\n"
                "conn.commit(); conn.close()\n"
                "print('OK')\n"
                "sys.exit(3)\n")
        with self.subTest(kind="reporting-failure-is-warning-only"):
            expanded = seat_sandbox.expand_policy(
                seat_sandbox.load_policy(), harness="claude", platform="darwin", home=self.harness.home,
                uid=os.getuid(), cwd=self.harness.repo, project_id=self.harness.project,
                area=os.path.join(self.harness.roots.area_root, self.harness.project[:8], "r-000000000000"))
            self.assertNotIn(os.path.realpath(self.db),
                             [os.path.realpath(grant["path"]) for grant in expanded["grants"]],
                             "the served ledger must never be a grant of the run it records")
            r, log = self.seat(self.child(code))
            self.assertEqual(r.returncode, 3, r.stderr)
            self.assertIn("not finished in database", r.stderr)
            self.assertIn("OK", self.read(log))

    def test_s10_verdicts_and_exit_codes(self):
        cases = [
            ("print('blocking: finding 1')", 0, "blocking", "blocking: finding 1"),
            ("print('blocked: missing input')", 0, "blocked", "blocked: missing input"),
            ("import sys; print('OK'); sys.exit(3)", 3, "error", "OK"),
            ("import sys; sys.stdout.buffer.write(b'\\xff\\xfe\\nOK\\n')", 0, "ok", "OK"),  # Review Focus 1
            ("pass", 0, "none", None),  # Review Focus 3
        ]
        for code, exit_code, verdict, line in cases:
            with self.subTest(code=code):
                r, log = self.seat(self.child(code))
                self.assertEqual(r.returncode, exit_code, r.stderr)
                row = self.executed()[-1]
                self.assertEqual((row["exit_code"], row["verdict"], row["verdict_line"]), (exit_code, verdict, line))
        self.assertEqual(self.read(log), "")
        # Review Focus 5 (pr-2 finding 2): the child's stderr is merged into the log (M18)
        r, elog = self.seat(self.child("import sys; sys.stderr.write('E\\n'); print('OK')"))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("E\n", self.read(elog))
        self.assertEqual(self.executed()[-1]["verdict"], "ok")

    def test_s11_spawn_errors(self):
        # The harness basename stays recognized (an unknown one is a routable refusal); the executable itself
        # cannot execute, so spec §8's 126/127 contract applies and the row still ends.
        missing = os.path.join(self.harness.bin, "claude")
        r, log = self.seat([missing, "-p", "--model", MODEL, "--permission-mode", "acceptEdits"])
        self.assertEqual(r.returncode, 127, r.stderr)
        row = self.executed()[-1]
        self.assertEqual((row["exit_code"], row["verdict"]), (127, "error"))
        self.assertIn("claude", self.read(log))
        self.assertEqual(row["command"], "claude")
        self.assertEqual(json.loads(row["pf_json"])["checks"][3]["state"], "pass",
                         "an authorized launch that then fails to spawn stays an executed attempt")
        plain = os.path.join(self.harness.bin, "claude")
        with open(plain, "w", encoding="utf-8") as handle:
            handle.write("#!/bin/sh\n")
        os.chmod(plain, 0o644)
        r, log = self.seat([plain, "-p", "--model", MODEL, "--permission-mode", "acceptEdits"])
        self.assertEqual(r.returncode, 126, r.stderr)
        self.assertEqual(self.executed()[-1]["exit_code"], 126)
        # cr-1 finding 1: an executable file with no shebang gives OSError `Exec format error`: 126, log line
        junk = os.path.join(self.harness.bin, "codex")
        with open(junk, "wb") as handle:
            handle.write(b"\x7fELF not really\n")
        os.chmod(junk, 0o755)
        r, log = self.seat([junk, "exec", "-m", MODEL, "-s", "danger-full-access"])
        self.assertEqual(r.returncode, 126, r.stderr)
        self.assertIn("seat-run:", self.read(log))
        row = self.executed()[-1]
        self.assertEqual((row["exit_code"], row["verdict"]), (126, "error"))
        self.assertIsNotNone(row["ended_at"])

    def test_s12_input_errors(self):
        sent = os.path.join(self.harness.root, "sentinel")
        child = self.child(f"open({sent!r}, 'w').close()")
        existing = os.path.join(self.harness.ops, "exists.log")
        with open(existing, "w", encoding="utf-8") as handle:
            handle.write("keep")
        nodir = os.path.join(self.harness.ops, "nodir", "x.log")
        unreadable = os.path.join(self.harness.root, "unreadable-brief")
        os.mkdir(unreadable)
        cases = [
            (child, dict(slice="Bad"), "invalid slice Bad", False),
            (child, dict(phase="review"), "unknown phase review", False),
            (child, dict(seat="-x"), "invalid seat -x", False),
            (child, dict(model="a b"), "invalid model a b", False),
            ([], {}, "no command", True),
            (child, dict(log=nodir), "log directory missing", True),
            (child, dict(log=existing), "log exists", True),
            (child, dict(brief=False), "--brief", True),
            (child, dict(brief=unreadable), "brief:", True),
            (child, dict(env=("NOT_ALLOWED=x",)), "--env name not allowed: NOT_ALLOWED", True),
        ]
        for cmd, over, msg, recorded in cases:
            with self.subTest(msg=msg):
                before = len(self.refusals())
                r, _ = self.seat(cmd, **over)
                self.assertEqual(r.returncode, 2, r.stderr)
                self.assertTrue(r.stderr.startswith("anjir: seat-run: "), r.stderr)
                self.assertIn(msg, r.stderr)
                self.assertEqual(len(self.refusals()), before + int(recorded))
                if recorded:
                    refusal = self.refusals()[-1]
                    self.assertEqual((refusal["kind"], refusal["refusal_reason"]), ("refusal", r.stderr.removeprefix("anjir: seat-run: ").strip()))
                    self.assertIsNotNone(refusal["ended_at"])
                self.assertFalse(os.path.exists(sent), "an argument error ran the harness")
                self.assertEqual(self.executed(), [], "no argument error may execute a seat")
                self.assertEqual(self.harness.spawns(), [], "no argument error may reach the runner's spawn")
        self.assertEqual(self.read(existing), "keep")
        # an unusable ledger cannot record the refusal: the explicit "refusal not recorded" error, exit 2
        r, log = self.seat(child, child_env={"ANJIR_DB": self.harness.root})
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("refusal not recorded:", r.stderr)
        self.assertFalse(os.path.exists(log))
        self.assertFalse(os.path.exists(sent))
        # the client closed its connection: the fixture runner still serves the next request
        r, log = self.seat(child)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertTrue(os.path.exists(sent))

    def test_s13_args_stdin_passthrough(self):
        # PF R7 replaces the old caller-passthrough contract (the PF branch changed this same test): the runner
        # owns the harness input, so a caller prompt is a P3 refusal (no child, the refusal log is kept), Claude
        # receives exactly the checked brief bytes then EOF, and a supported Pi/Codex launch gets exactly one
        # fixed prompt and EOF. The caller's stdin is never read or passed on.
        code = "import sys; print(sys.argv[1:]); print(sys.stdin.read())"
        r, log = self.seat(self.child(code) + ["a b", "--x", "-- y"], input="hello")
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("P3: harness argv already carries a positional prompt", r.stderr)
        self.assertEqual(self.harness.spawns(), [], "a refused handoff never reaches the spawn edge")
        self.assertTrue(os.path.exists(log), "a PF refusal keeps its log")
        self.assertIn("harness argv already carries a positional prompt", self.read(log))
        r, log = self.seat(self.child(code), input="hello")
        self.assertEqual(r.returncode, 0, r.stderr)
        record = self.read(log)
        self.assertIn(self.harness.brief_bytes.decode(), record, "Claude receives the checked brief bytes")
        self.assertNotIn("hello", record, "the caller's stdin is never passed on")
        cmd = self.child(code, harness="codex")
        r, log = self.seat(cmd, input="hello")
        self.assertEqual(r.returncode, 0, r.stderr)
        record = self.read(log)
        self.assertIn(f"Read {self.harness.brief} and do exactly what it says. Work only in {self.harness.repo}.",
                      record)
        self.assertTrue(record.endswith("\n\n"), "Pi/Codex receive EOF on stdin, never the caller's content")
        self.assertNotIn("hello", record)
        # Review Focus 2: the obsolete log-directory project fallback is gone, so a relative log path is refused
        # unless it still resolves under the git-root operator tree's `.devrun/<slice>/`.
        before = len(self.executed())
        r, _ = self.seat(self.child("print('OK')"), log="rel.log")
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("log", r.stderr)
        self.assertFalse(os.path.exists(os.path.join(self.harness.repo, "rel.log")))
        self.assertEqual(len(self.executed()), before)
        r, log = self.seat(self.child("print('OK')"), log=os.path.join(".devrun", "px3", "rel.log"))
        self.assertEqual(r.returncode, 0, r.stderr)
        row = self.executed()[-1]
        self.assertEqual(os.path.realpath(row["log"]), os.path.join(self.harness.ops, "rel.log"))
        self.assertEqual(row["project_id"], sessions.project_id(self.harness.repo))

    def _signal_run(self, child_code, sig=signal.SIGTERM, ignored=(), child_env=None, env=()):
        ProcBase.n += 1
        argv, log = self.harness.cli_argv(self.child(child_code), serial=ProcBase.n, env=env)

        def set_starting_dispositions():  # runs in the client before exec, independently of its launcher
            forwarded = (signal.SIGTERM, signal.SIGINT, signal.SIGHUP)
            for s in forwarded:
                signal.signal(s, signal.SIG_IGN if s in ignored else signal.SIG_DFL)

        rec = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
                               cwd=self.harness.repo, env=self.harness.cli_env(child_env),
                               preexec_fn=set_starting_dispositions)
        self.addCleanup(rec.kill)
        self.assertTrue(rec.stdout.readline().startswith("seat-run r-"))  # the runner's start line
        deadline = time.time() + 10
        while time.time() < deadline:  # the child must have installed its handler before the signal
            if os.path.exists(log) and "ready" in self.read(log):
                break
            time.sleep(0.05)
        else:
            self.fail("child never printed ready")
        rec.send_signal(sig)
        rec.communicate(timeout=15)
        return rec, log

    def test_s14_signal_forwarding(self):
        marker = os.path.join(self.harness.root, "marker")
        code = ("import os, signal, time\n"
                f"MARK = {marker!r}\n"
                "def h(s, f):\n"
                "    open(MARK, 'w').write('term')\n"
                "    signal.signal(signal.SIGTERM, signal.SIG_DFL)\n"
                "    os.kill(os.getpid(), signal.SIGTERM)\n"
                "signal.signal(signal.SIGTERM, h)\n"
                "print('ready', flush=True)\n"
                "time.sleep(20)\n")
        # The runner writes the start line after its accepted frame; delay the client after it reads that frame
        # so this signal is received before request_run stores run_id. This was the Task-9 deadlock ordering.
        rec, _ = self._signal_run(code, child_env={"PX8T_DELAY_ACCEPTED": "1"})
        self.assertEqual(rec.returncode, 143)
        self.assertTrue(os.path.exists(marker))
        row = self.executed()[-1]
        self.assertEqual((row["exit_code"], row["verdict"]), (-15, "error"))
        # A second signal interrupted while the first cancel frame is being written must queue rather than
        # re-enter the socket write (or block on the interrupted write's state).  The child holds its first
        # SIGTERM briefly so the runner stays connected long enough to receive the queued SIGINT too.
        two_signal_code = ("import os, signal, time\n"
                           "def h(s, f):\n"
                           "    time.sleep(1)\n"
                           "    signal.signal(signal.SIGTERM, signal.SIG_DFL)\n"
                           "    os.kill(os.getpid(), signal.SIGTERM)\n"
                           "signal.signal(signal.SIGTERM, h)\n"
                           "signal.signal(signal.SIGINT, lambda s, f: None)\n"
                           "print('ready', flush=True)\n"
                           "time.sleep(20)\n")
        trace = os.path.join(self.harness.root, "s14-two-signal.trace")
        rec, _ = self._signal_run(two_signal_code, child_env={"PX8T_DELAY_ACCEPTED": "1",
                                                                "PX8T_SECOND_SIGNAL_DURING_CANCEL": "1",
                                                                "PX8T_EXPECT_CANCELS": "2",
                                                                "PX8T_TRACE": trace},
                                  env=[f"ANJIR_CLAUDE_COMMAND=2:{trace}"])
        trace_text = self.read(trace)
        self.assertIn("client wrote cancel signal=2", trace_text)
        self.assertIn("daemon reader-observed cancels=[15, 2]", trace_text)
        print(trace_text, end="")  # retained in the developer command log as the fixture seam evidence
        self.assertEqual(rec.returncode, 143)
        self.assertEqual(self.harness.cancel_signals(), [int(signal.SIGTERM), int(signal.SIGINT)])
        row = self.executed()[-1]
        self.assertEqual((row["exit_code"], row["verdict"]), (-15, "error"))
        # N3: the client was signalled but the child ignores the signal and exits 0
        code = ("import signal, time\n"
                "signal.signal(signal.SIGTERM, lambda s, f: None)\n"
                "print('ready', flush=True)\n"
                "time.sleep(1.5)\n")
        rec, _ = self._signal_run(code)
        self.assertEqual(rec.returncode, 143)
        row = self.executed()[-1]
        self.assertEqual((row["exit_code"], row["verdict"]), (0, "error"),
                         "a cancelled run keeps its raw exit code and an error verdict")
        # PR9: the client starts with SIGHUP ignored (nohup); the signal is not received and the child is not killed
        code = ("import time\n"
                "print('ready', flush=True)\n"
                "time.sleep(1.5)\n"
                "print('OK')\n")
        rec, _ = self._signal_run(code, sig=signal.SIGHUP, ignored=(signal.SIGHUP,))
        self.assertEqual(rec.returncode, 0)
        row = self.executed()[-1]
        self.assertEqual((row["exit_code"], row["verdict"]), (0, "ok"))

    def test_s15_no_project_and_guards(self):
        # Task 9: the obsolete log-directory project fallback is gone and a projectless cwd is a hard refusal
        # (spec §4), so --override no longer starts it. The refusal is recorded as one ended refusal row.
        outside = os.path.join(self.harness.root, "outside")
        os.makedirs(outside, exist_ok=True)
        no_repo = {"GIT_CEILING_DIRECTORIES": self.harness.root}
        log = os.path.join(self.harness.ops, "x.log")
        sent = os.path.join(self.harness.root, "np-sentinel")
        r, _ = self.seat(self.child(f"open({sent!r}, 'w').close()"), log=log, cwd=outside, child_env=no_repo)
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("no-project", r.stderr)
        self.assertNotIn("not started; --override REASON starts it", r.stderr,
                         "a hard refusal must not suggest an override")
        self.assertFalse(os.path.exists(log))
        self.assertFalse(os.path.exists(sent))
        self.assertEqual(self.executed(), [])
        (refusal,) = self.refusals()
        self.assertIn("no-project", refusal["refusal_reason"])
        r, _ = self.seat(self.child("print('OK')"), log=log, cwd=outside, child_env=no_repo,
                         override=["--override=why"])
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("no-project", r.stderr)
        self.assertNotIn("not started; --override REASON starts it", r.stderr)
        self.assertEqual(self.executed(), [], "a hard refusal cannot be overridden")
        self.assertFalse(os.path.exists(log))
        self.assertEqual(len(self.refusals()), 2)
        # guard-only override: a seeded first-pass row refuses the same model in phase qa, and --override starts
        # it with the rule stored on the executed row.
        self.seat(self.child("print('OK')"), phase="first-pass", model=MODEL)
        first = self.executed()[-1]
        before = len(self.harness.edges())
        r, qa_log = self.seat(self.child("print('OK')"), phase="qa", model=MODEL)
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("refused: model-separation", r.stderr)
        self.assertIn("not started; --override REASON starts it", r.stderr)
        self.assertFalse(os.path.exists(qa_log))
        # Spec §3: the CLI sends an already-detected refusal in refuse mode, so the runner never allocates an
        # area, provisions grants or runs a self-test for it -- only the refusal row is written.
        self.assertEqual(self.harness.edges()[before:], [],
                         "a CLI-detected refusal must reach the runner in refuse mode, not as an execution")
        self.assertEqual(len(self.refusals()), 3)
        r, _ = self.seat(self.child("print('OK')"), phase="qa", model=MODEL, override=["--override=why"])
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("overridden: model-separation", r.stderr)
        row = self.executed()[-1]
        self.assertEqual(row["override_reason"], f"model-separation: why")
        self.assertEqual(row["phase"], "qa")
        self.assertEqual(self.executed()[-2]["id"], first["id"])

    def test_s16_env(self):
        names = ["ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_MODEL", "CLAUDE_CODE_SUBAGENT_MODEL", "CLAUDE_CODE_MAX_CONTEXT_TOKENS", "DISABLE_AUTO_COMPACT", "ANJIR_CLAUDE_COMMAND"]
        identity = ["CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_SESSION_ID", "TMUX", "TMUX_PANE"]
        code = "import os; print('|'.join(k+'='+str(os.getenv(k)) for k in " + repr(names + identity) + "))"
        r, log = self.seat(self.child(code), child_env={**{k: "secret" for k in names}, **{k: "keep" for k in identity}}, env=["ANTHROPIC_API_KEY=", "ANTHROPIC_MODEL=distinct=a=b"])
        self.assertEqual(r.returncode, 0, r.stderr)
        rid = r.stdout.split()[1]
        self.assertEqual(r.stdout.splitlines()[0], f"seat-run {rid} start slice=px3 phase=develop seat=developer model={MODEL} actor=fx0 seat_address=developer@px3proj env=ANTHROPIC_API_KEY,ANTHROPIC_MODEL log={log}")
        row = self.executed()[-1]
        self.assertNotIn("secret", r.stdout + r.stderr + str(row))
        self.assertNotIn("distinct=a=b", r.stdout + r.stderr + str(row))
        self.assertIn("ANTHROPIC_API_KEY=|", self.read(log))
        self.assertIn("ANTHROPIC_MODEL=distinct=a=b|", self.read(log))
        self.assertTrue(all(k + "=keep" in self.read(log) for k in identity))
        self.assertTrue(all(k + "=None" in self.read(log) for k in names if k not in {"ANTHROPIC_API_KEY", "ANTHROPIC_MODEL"}))
        r2, log2 = self.seat(self.child("print('OK')"), env=["ANTHROPIC_MODEL=first-value", "ANTHROPIC_API_KEY=second-value"])
        self.assertEqual(r2.returncode, 0, r2.stderr)
        rid2 = r2.stdout.split()[1]
        self.assertEqual(r2.stdout.splitlines()[0], f"seat-run {rid2} start slice=px3 phase=develop seat=developer model={MODEL} actor=fx0 seat_address=developer@px3proj env=ANTHROPIC_MODEL,ANTHROPIC_API_KEY log={log2}")
        r3, log3 = self.seat(self.child("import os; print(os.getenv('ANTHROPIC_MODEL')); print('OK')"), override=["--env", "ANTHROPIC_MODEL=spaceform"])
        self.assertEqual(r3.returncode, 0, r3.stderr)
        rid3 = r3.stdout.split()[1]
        self.assertEqual(r3.stdout.splitlines()[0], f"seat-run {rid3} start slice=px3 phase=develop seat=developer model={MODEL} actor=fx0 seat_address=developer@px3proj env=ANTHROPIC_MODEL log={log3}")
        self.assertIn("spaceform", self.read(log3))
        before = len(self.executed())
        for value, message in [("BAD", "--env needs NAME=VALUE"), ("=x", "--env needs NAME=VALUE"), ("9X=x", "--env needs NAME=VALUE"), ("PATH=x", "--env name not allowed: PATH"), ("MY-VAR=x", "--env needs NAME=VALUE"), ("A B=x", "--env needs NAME=VALUE"), ("A\nB=x", "--env needs NAME=VALUE")]:
            with self.subTest(value=value):
                r, badlog = self.seat(self.child("print('bad')"), env=[value])
                self.assertEqual(r.returncode, 2)
                self.assertEqual(r.stderr, f"anjir: seat-run: {message}\n")
                self.assertFalse(os.path.exists(badlog))
                self.assertEqual(len(self.executed()), before)
        r, _ = self.seat(self.child("pass"), env=["ANTHROPIC_MODEL=x", "ANTHROPIC_MODEL=y"])
        self.assertEqual(r.stderr, "anjir: seat-run: --env name given twice: ANTHROPIC_MODEL\n")
        self.assertEqual(len(self.executed()), before)
        r, badlog = self.seat(self.child("pass"), env=["BAD"], override=["--override= "])
        self.assertEqual(r.stderr, "anjir: seat-run: --env needs NAME=VALUE\n")
        self.assertFalse(os.path.exists(badlog))
        r, badlog = self.seat(self.child("pass"), env=["BAD", "PATH=x"])
        self.assertEqual(r.stderr, "anjir: seat-run: --env needs NAME=VALUE\n")
        self.assertFalse(os.path.exists(badlog))
        r, badlog = self.seat(self.child("pass"), env=["PATH=x", "BAD"])
        self.assertEqual(r.stderr, "anjir: seat-run: --env name not allowed: PATH\n")
        self.assertFalse(os.path.exists(badlog))
        r, badlog = self.seat(self.child("pass"), log=os.path.join(self.harness.ops, "missing", "bad.log"), env=["BAD"])
        self.assertEqual(r.stderr, f"anjir: seat-run: log directory missing: {os.path.dirname(badlog)}\n")
        self.assertFalse(os.path.exists(badlog))
        self.assertEqual(len(self.executed()), before)

    def test_s17_override(self):
        self.seat(self.child("print('OK')"), phase="first-pass", model=MODEL)
        first = self.executed()[-1]
        r, log = self.seat(self.child("print('bad')"), phase="qa", model=MODEL)
        self.assertEqual(r.returncode, 2)
        self.assertIn("refused: model-separation", r.stderr)
        self.assertFalse(os.path.exists(log))
        r, _ = self.seat(self.child("print('OK')"), phase="qa", model=MODEL, override=["--override=why"])
        self.assertEqual(r.stderr, f"anjir: seat-run: overridden: model-separation: model {MODEL} also ran first-pass ({first['id']})\n"
                         "anjir: seat-run: pf: P4 inactive; manual containment check required\n")
        self.assertEqual(self.executed()[-1]["override_reason"], "model-separation: why")
        r, _ = self.seat(self.child("print('OK')"), override=["--override=unused"])
        self.assertEqual(r.stderr, "anjir: seat-run: --override not needed: no rule fired\n"
                         "anjir: seat-run: pf: P4 inactive; manual containment check required\n")
        self.assertIsNone(self.executed()[-1]["override_reason"])
        for opt in ["--override= ", "--override=a\nb", "--override=" + "x" * 201]:
            with self.subTest(opt=opt[:16]):
                r, _ = self.seat(self.child("pass"), override=[opt])
                self.assertEqual(r.returncode, 2)
                self.assertEqual(r.stderr, "anjir: seat-run: --override needs a one-line reason of at most 200 characters\n")
        r, _ = self.seat(self.child("print('OK')"), override=["--override=" + "x" * 200])
        self.assertEqual(r.returncode, 0, r.stderr)
        r, _ = self.seat(self.child("pass"), override=["--override=a\rb"])
        self.assertEqual(r.stderr, "anjir: seat-run: --override needs a one-line reason of at most 200 characters\n")
        r, _ = self.seat(self.child("print('OK')"), phase="qa", model=MODEL, override=["--override=one", "--override=two"])
        self.assertEqual(self.executed()[-1]["override_reason"], "model-separation: two")
        r, _ = self.seat(self.child("print('OK')"), phase="qa", model=MODEL, override=["--override=-why"])
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(self.executed()[-1]["override_reason"], "model-separation: -why")
        r, _ = self.seat(self.child("print('OK')"), phase="qa", model=MODEL, override=["--override= why "])
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(self.executed()[-1]["override_reason"], "model-separation:  why ")
        r, _ = self.seat(self.child("print('OK')"), phase="qa", model=MODEL, override=["--override=" + "é" * 200])
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(self.executed()[-1]["override_reason"], "model-separation: " + "é" * 200)
        r, _ = self.seat(self.child("print('OK')"), phase="qa", model=MODEL, override=["--override=" + "é" * 201])
        self.assertEqual(r.returncode, 2)
        self.assertEqual(r.stderr, "anjir: seat-run: --override needs a one-line reason of at most 200 characters\n")
        r, _ = self.seat(self.child("print('OK')"), phase="qa", model=MODEL, override=["--override", "spaceform"])
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(self.executed()[-1]["override_reason"], "model-separation: spaceform")

    def test_s18_guard_transaction(self):
        self.seat(self.child("print('OK')"), phase="first-pass", model=OTHER_MODEL)
        calls = [self.argv(self.child("print('child')"), phase=p, model=MODEL) for p in ("first-pass", "qa")]
        ps = [subprocess.Popen(a, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
                               cwd=self.harness.repo, env=clean_env()) for a, _ in calls]
        got = [p.communicate(timeout=60) for p in ps]
        self.assertEqual(sorted(p.returncode for p in ps), [0, 2])
        self.assertEqual(sum("refused: model-separation" in e for _, e in got), 1)
        new = [r for r in self.executed() if r["model"] == MODEL]
        self.assertEqual(len(new), 1)
        self.assertTrue(os.path.exists(new[0]["log"]))
        self.assertEqual(sum(os.path.exists(log) for _, log in calls), 1)
        self.assertEqual(len([r for r in self.refusals() if r["model"] == MODEL]), 1,
                         "the losing client's routable refusal is one ended refusal row")

    def test_s19_guard_transaction_in_process(self):
        # Task 9 retargets the in-process race patches from the recorder to the runner and preserves the race
        # assertion: B must not read the guards while A still holds the insertion transaction.
        first = threading.Event()
        release = threading.Event()
        b_entered = threading.Event()
        original = seat_runner.seat_runs.guard_rules
        original_start = seat_runner.seat_runs._start

        def watched(*args):
            if first.is_set():
                b_entered.set()
            return original(*args)

        def paused_start(*args):
            first.set()  # A has read the rules and still owns the transaction, before its insert.
            release.wait(5)
            return original_start(*args)

        outputs = []

        def run(phase):
            frame = {"v": 1, "request_id": uuid.uuid4().hex, "verb": "run",
                     "payload": payload(self.harness, self.db, phase=phase, seat="developer", model=MODEL)}
            conn = FakeConn(frame)
            seat_runner.handle_request(frame, (), (os.getpid(), os.getuid(), 1.0), conn)
            outputs.append(conn)

        with ExitStack() as stack:
            patch_doubles(stack, self.harness)
            # PF R5: the runner evaluates the launch, so the capacity reader is the fixture one.
            stack.enter_context(mock.patch.object(preflight, "CAPACITY_SCRIPT",
                                                  __import__("pathlib").Path(self.harness.capacity)))
            stack.enter_context(mock.patch.object(seat_runner.seat_runs, "guard_rules", side_effect=watched))
            stack.enter_context(mock.patch.object(seat_runner.seat_runs, "_start", side_effect=paused_start))
            a = threading.Thread(target=run, args=("first-pass",))
            a.start()
            self.assertTrue(first.wait(10))
            b = threading.Thread(target=run, args=("qa",))
            b.start()
            self.assertFalse(b_entered.wait(0.5), "run B entered guard_rules while A held its transaction")
            release.set()
            a.join(30)
            b.join(30)
        self.assertFalse(a.is_alive())
        self.assertFalse(b.is_alive())
        # A seat without a roster actor sends one `diagnostic` frame first, so the outcome is the last frame.
        self.assertEqual(sorted(conn.frames[-1][0] for conn in outputs), ["finished", "refused"])
        self.assertTrue(any(frame[0] == "accepted" for conn in outputs for frame in conn.frames))
        refused = [conn for conn in outputs if conn.frames[-1][0] == "refused"][0]
        self.assertIn("model-separation", refused.frames[-1][1]["reason"],
                      "the losing client's refusal names the guard rule it lost")
        self.assertEqual(len([r for r in self.executed() if r["model"] == MODEL]), 1)
        # the row's started_at is the clock read inside the insertion transaction, never a pre-transaction one
        inside = {"now": False}
        original_tx = seat_runner.db.tx

        @contextmanager
        def paused_tx(conn):
            with original_tx(conn):
                inside["now"] = True
                yield

        frame = {"v": 1, "request_id": uuid.uuid4().hex, "verb": "run",
                 "payload": payload(self.harness, self.db, model=OTHER_MODEL)}
        conn = FakeConn(frame)
        with ExitStack() as stack:
            patch_doubles(stack, self.harness)
            stack.enter_context(mock.patch.object(preflight, "CAPACITY_SCRIPT",
                                                  __import__("pathlib").Path(self.harness.capacity)))
            stack.enter_context(mock.patch.object(seat_runner.db, "tx", paused_tx))
            stack.enter_context(mock.patch.object(seat_runner, "_now", lambda: 200 if inside["now"] else 100))
            seat_runner.handle_request(frame, (), (os.getpid(), os.getuid(), 1.0), conn)
        row = next(row for row in self.executed() if row["model"] == OTHER_MODEL)
        self.assertEqual(row["started_at"], 200)

    def test_s20_refusal_removal_is_best_effort_and_closes_connection(self):
        # Task 9: the recorder no longer opens the log or the database itself, so the old "log removal after a
        # database error" premise is gone. What remains load-bearing is the explicit unrecordable-refusal error
        # (never a successful refusal record, never a local spawn) and a closed connection afterwards.
        sent = os.path.join(self.harness.root, "s20-sentinel")
        child = self.child(f"open({sent!r}, 'w').close()")
        r, log = self.seat(child, child_env={"ANJIR_DB": self.harness.root})
        self.assertEqual(r.returncode, 2)
        self.assertEqual(r.stderr,
                         f"anjir: seat-run: refusal not recorded: ledger {self.harness.root} is not a "
                         "regular file\n")
        self.assertFalse(os.path.exists(sent), "an unrecordable refusal spawned the command locally")
        self.assertFalse(os.path.exists(log))
        self.assertEqual(self.executed(), [])
        self.assertEqual(self.refusals(), [])
        # the connection was closed: the runner serves the very next request
        r, log = self.seat(child)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertTrue(os.path.exists(sent))
