"""PI-N1 Task 11 (R1-R7, R9-R11) + AC3/AC5/AC6/AC10/AC11: the isolated live acceptance driver, offline.

Every test here is offline. `subprocess`, the PTY, the runner endpoint and tmux are doubles: no provider,
no sandbox, no runner, no tmux server, no Git and no harness process is started (`spawn` spies assert it).
The four methods are the plan's: `test_case_assertions` (synthetic evidence per case, one missing/mismatched
assertion is nonzero, a captured `OK` string alone never suffices), `test_isolation_preflight` (non-new
output/DB paths, operator home/socket/runner reuse, missing PX8 base/invocation, non-dev user, bad Pi build,
and a self-check that never spawns), `test_drill_cleanup` (private-socket proof, global HOME, per-key unset,
only named `kill-session`, the non-answering `ls` proof and the one-path unlink, and the recorded runner
pid/start TERM with an identity refusal), and `test_artifacts` (the executed `kind='seat'` row only, its
normalized verdict/structured result and retained JSONL/stderr/row/result-file artifacts, the four PF inputs,
no stderr-as-JSONL, and complete cost metadata).
"""
import contextlib, io, json, locale, os, pwd, shlex, shutil, signal, socket, sqlite3, subprocess, sys, tempfile, unittest, uuid
from pathlib import Path
from unittest import mock

import support  # noqa: F401  the whole-suite import rule: repo root plus the per-test environment wrapper
from support import Base

from anjirlib.core import db
from scripts import pi_n1_live_driver as d

REPO_ROOT = str(Path(__file__).resolve().parent.parent)  # the checkout this test belongs to
OPERATOR_HOME = "/nonexistent-pin1/home/dev"


def done(rc=0, out="", err=""):
    """A `subprocess.run` result double; no process is started."""
    return subprocess.CompletedProcess(args=["double"], returncode=rc, stdout=out, stderr=err)


class Run:
    """A `run` seam double: records every argv and returns queued results (or `default`)."""

    def __init__(self, *results, default=None):
        self.results = list(results)
        self.default = default
        self.calls = []

    def __call__(self, argv, **kwargs):
        self.calls.append({"argv": [str(part) for part in argv], "kwargs": kwargs})
        if self.results:
            return self.results.pop(0)
        if self.default is not None:
            return self.default
        return done()

    def argvs(self):
        return [call["argv"] for call in self.calls]

    def suffixed(self, suffix):
        """Whether some recorded argv ends with SUFFIX (every tmux argv carries the private server prefix)."""
        return any(argv[-len(suffix):] == list(suffix) for argv in self.argvs())


def records_for(case):
    return [{"id": ident, "ok": True, "detail": ""} for ident in d.REQUIRED_ASSERTIONS[case]]


def core_snapshot(offer_id="offer", state="open", holder="sender"):
    """The DB read shape used by branch validators, including unrelated rows."""
    target = {"id": offer_id, "seat": "pm@p", "state": state}
    unrelated = {"id": "unrelated-offer", "seat": "developer@q", "state": "open"}
    target_row = {"seat": "pm", "project_id": "p", "harness": "pi", "native_id": holder}
    other_row = {"seat": "developer", "project_id": "q", "harness": "claude", "native_id": "other"}
    holders = [["developer", "q", "claude", "other"], ["pm", "p", "pi", holder]]
    return {"offers": [target, unrelated], "occupancy_rows": [target_row, other_row],
            "occupancy": [1, 1], "holders": holders, "handoffs": 1, "sessions": []}


class DriverBase(Base):
    """One isolated drill layout plus a valid Setup; each test breaks one thing at a time."""

    def setUp(self):
        super().setUp()
        self.root = os.path.realpath(os.path.join(self.tmp.name, "drill"))
        self.paths = d.drill_paths(self.root)
        for name in ("home", "tmpdir", "agent_dir", "pi_home", "project"):
            os.makedirs(self.paths[name])
        bindir = os.path.join(self.tmp.name, "bin")
        os.makedirs(bindir)
        self.pi = self.executable(os.path.join(bindir, "pi"))
        self.tmux = self.executable(os.path.join(bindir, "tmux"))
        self.evidence = d.Evidence(os.path.join(self.tmp.name, "evidence"))
        self.setup = d.Setup(
            evidence=self.evidence, root=self.root, home=self.paths["home"], tmpdir=self.paths["tmpdir"],
            agent_dir=self.paths["agent_dir"], pi_home=self.paths["pi_home"], db=self.paths["db"],
            project=self.paths["project"], pi_bin=self.pi, tmux_bin=self.tmux,
            tmux_name=d.drill_name(self.root), user="dev", platform="linux", px8=True,
            revision="af4d5ef", pi_version="pi 1.4.0", model=d.MODEL, operator_home=OPERATOR_HOME)

    @staticmethod
    def executable(path):
        with open(path, "w", encoding="utf-8") as handle:
            handle.write("#!/bin/sh\nexit 0\n")
        os.chmod(path, 0o755)
        return path

    def replace(self, **over):
        values = dict(self.setup.__dict__)
        values.update(over)
        return d.Setup(**values)


    # -- doubles for the live case drivers ----------------------------------------------------------
    def live_evidence(self, tag):
        evidence = d.Evidence(os.path.join(self.tmp.name, "ev-" + tag))
        evidence.prepare()
        return evidence

    def tools_pty(self, evidence, *, schema_lines=1, notice_lines=1, register_one=False,
                  exposure="deferred", ruler_prefixed_copy=False):
        registered = [{"name": name, "exposure": exposure, "namespace": {"name": "anjir"},
                       "annotations": {"readOnlyHint": name in d.READ_TOOLS}} for name in d.ANJIR_TOOLS]
        declared = [{"type": "session", "version": 3, "id": "s1"},
                    {"type": "message", "message": {"role": "system", "toolsAdded": [
                        {"name": "read"}, {"name": "bash"}, {"name": "tool_search"}]}},
                    {"type": "tool_execution_end", "toolName": "tool_search",
                     "result": {"content": [{"type": "text", "text": "anjir_health"}]}},
                    {"type": "tool_execution_end", "toolName": "anjir_health",
                     "result": {"content": [{"type": "text", "text": json.dumps(
                         {"api_version": 1, "ok": True, "result": {"ok": True, "api_version": 1,
                                                                   "events_max_id": 0}})}]}},
                    {"type": "message", "message": {"role": "assistant",
                                                    "content": [{"type": "text", "text": "health ok"}],
                                                    "usage": {"input": 1, "output": 1, "cacheRead": 0,
                                                              "cacheWrite": 0, "totalTokens": 2}}}]
        notice = "anjir tools unavailable: the schema document has no version 1 operations\n"
        failure_transcript = notice * notice_lines
        if ruler_prefixed_copy:
            failure_transcript += "────" + notice
        fake = FakePty([("tool_search found anjir_health\nhealth ok\n", registered, declared),
                        (failure_transcript + "READY\n",
                         [registered[0]] if register_one else [], declared)])
        fake.shim_log = os.path.join(str(evidence.path), "shim", "invocations.log")
        fake.schema_lines = schema_lines
        return fake

    def context_pty(self, evidence, *, facts=True, line=None, switch=True):
        line = line or f"context: 12% (1200/10000) model={d.MODEL}"
        folder = os.path.join(self.setup.pi_home, "pi", "native-1")
        if not facts and os.path.exists(os.path.join(folder, "facts.json")):
            os.unlink(os.path.join(folder, "facts.json"))
        if facts:
            os.makedirs(folder, exist_ok=True)
            d.write_json(os.path.join(folder, "facts.json"),
                         {"schema": 2, "session_id": "native-1", "pid": os.getpid(),
                          "cwd": self.setup.project, "model": {"provider": "openai", "id": "gpt-5.6-terra"},
                          "context": {"used": 1200, "window": 10000},
                          "observed_at": "2026-10-30T00:00:00Z"})
        first = [{"type": "session", "version": 3, "id": "s1"},
                 {"type": "message", "message": {"role": "system", "toolsAdded": []}},
                 {"type": "tool_execution_end", "toolName": "bash",
                  "result": {"content": [{"type": "text", "text": line}]}},
                 {"type": "message", "message": {"role": "assistant",
                                                 "content": [{"type": "text", "text": line}]}}]
        second = [{"type": "session", "version": 3, "id": "s1"}]
        if switch:
            second.append({"type": "model_change", "provider": "openai", "modelId": "gpt-5.6-luna"})
            second.append({"type": "tool_execution_end", "toolName": "bash", "result": {"content": [
                {"type": "text", "text": "context: 12% (1200/10000) model=openai/gpt-5.6-luna"}]}})
        second.append({"type": "message", "message": {"role": "assistant",
                                                      "content": [{"type": "text", "text": "switched"}]}})
        fake = FakePty([(line + "\n", [], first), ("switched\n", [], second)])
        if facts and switch:
            fake.switched_facts = (os.path.join(folder, "facts.json"), {"schema": 2, "model": {
                "provider": "openai", "id": "gpt-5.6-luna"}})
        return fake

    def refresh_harness(self, evidence, *, refuse_keys=True, socket=None, still_answers=False,
                        relay_lines=("2026-10-30T00:00:01Z window",
                                     "2026-10-30T00:00:02Z accepted notice sent")):
        ensure_db(self.setup.db)
        poll = mock.patch.object(d, "wait_until", side_effect=lambda predicate, *args: predicate())
        poll.start()
        self.addCleanup(poll.stop)
        registration = mock.patch.object(d, "register_session_seat", return_value=done())
        registration.start()
        self.addCleanup(registration.stop)
        socket_path = socket or d.private_socket(self.setup)
        os.makedirs(os.path.dirname(socket_path), exist_ok=True)
        Path(socket_path).write_text("", encoding="utf-8")
        fake = FakeTmux(self.tmux, self.setup.tmux_name, socket=socket_path, home=self.setup.home)
        fake.keep_answering = still_answers
        log = os.path.join(str(evidence.path), "shim", "invocations.log")

        def on_refresh():
            os.makedirs(os.path.dirname(log), exist_ok=True)
            closing = sqlite3.connect(self.setup.db, timeout=10)
            try:  # the previous subcase's offer is resolved before this one runs
                closing.execute("UPDATE handovers SET state='accepted' WHERE state='open'")
                closing.commit()
            finally:
                closing.close()
            session = "\n".join(f"{name}={value}" for name, value in fake.session_env.items())
            glob = "\n".join(f"{name}={value}" for name, value in fake.global_env.items())
            hit = next((key for key in d.PI_HOME_KEYS
                        if d.key_set(session, key) or d.key_set(glob, key)), None)
            if hit and refuse_keys:
                with open(log, "a", encoding="utf-8") as handle:
                    handle.write(f"pi-refresh: refresh: {hit} is set in the tmux environment; unset it in "
                                 "this session and with tmux set-environment -g -u, then use anjir wrap and "
                                 "anjir handover\n")
                return
            offer = "o-" + uuid.uuid4().hex[:8]
            connection = sqlite3.connect(self.setup.db, timeout=10)
            try:
                connection.execute("INSERT INTO handoffs (id, key, project_id, cwd, author_harness,"
                                   " author_native, author_name, title, body, state, created_at, updated_at)"
                                   " VALUES (?,?,?,?,?,?,?,?,?,?,?,?)",
                                   ("h-" + uuid.uuid4().hex[:8], "developer@p", "p", self.setup.project,
                                    "pi", "n1", "developer@p", "drill", "drill body", "claimed", 1.0, 2.0))
                connection.execute("INSERT INTO handovers (id, seat, from_name, from_harness, from_native,"
                                   " file, model, state, created_at, updated_at)"
                                   " VALUES (?,?,?,?,?,?,?,?,?,?)",
                                   (offer, "developer@p", "developer@p", "pi", "n1", "handoff:h", d.MODEL,
                                    "open", 1.0, 2.0))
                connection.commit()
            finally:
                connection.close()
            Path(os.path.dirname(os.path.abspath(self.setup.db)),
                 f"pi-relay-{offer}.log").write_text("\n".join(relay_lines) + "\n", encoding="utf-8")
            with open(log, "a", encoding="utf-8") as handle:
                handle.write("pi-refresh --title drill --body drill body\n")
        fake.on_refresh = on_refresh
        return fake, socket_path

    def no_runner(self):
        return lambda: None

    def good_lane(self):
        return lambda: None


class TestPiN1Driver(DriverBase):
    # -------------------------------------------------------------------------------------------------
    # 1. Case assertions: synthetic evidence for every case; a missing or mismatched assertion is nonzero.
    # -------------------------------------------------------------------------------------------------
    def test_case_assertions(self):
        with self.subTest(check="F3 a prompt run quits only after the probe agent_end marker"):
            marker = Path(self.tmp.name) / "agent-end"
            marker.write_text(d.AGENT_END_MARKER + ' {"willRetry":true}\n', encoding="utf-8")
            self.assertFalse(d.agent_end_ready(marker))
            marker.write_text(d.AGENT_END_MARKER + ' {"willRetry":false}\n', encoding="utf-8")
            self.assertTrue(d.agent_end_ready(marker))
        with self.subTest(check="F6 PTY ignores a stale agent_end marker and quits once for its own marker"):
            marker = Path(self.tmp.name) / "agent-end-stale"
            marker.write_text(d.AGENT_END_MARKER + ' {"willRetry":false}\n', encoding="utf-8")
            writes, selects = [], []

            class Child:
                returncode = 0
                def poll(self):
                    return 0 if writes else None
                def wait(self, timeout=None):
                    return 0

            master, slave = os.pipe()
            def select(_read, _write, _error, _timeout):
                selects.append(True)
                if len(selects) == 1:
                    with marker.open("a", encoding="utf-8") as handle:
                        handle.write(d.AGENT_END_MARKER + ' {"willRetry":false}\n')
                return [], [], []
            with mock.patch.dict(sys.modules, {"pty": mock.Mock(openpty=lambda: (master, slave)),
                                               "select": mock.Mock(select=select)}):
                _text, code = d.run_pty(["pi"], env={}, cwd=self.tmp.name, deadline=2,
                                        agent_end=str(marker), write=lambda _fd, data: writes.append(data),
                                        spawn=lambda *_args, **_kwargs: Child())
            self.assertEqual(code, 0)
            self.assertEqual(len(selects), 1, "the old marker did not end the new run")
            self.assertEqual(writes, [b"/quit\r"])
        with self.subTest(check="B6 pure seat-result judge parses emitted bytes, never driver constants"):
            wrong = {"structured": {"ok": True, "api_version": 1}, "structured_bytes": b"OK"}
            self.assertIn("structured-result", d.judge_seat_result(wrong))
        with self.subTest(check="B7 pure judges reject every absent observable"):
            for case in ("tools", "context", "refresh", "verdict", "seat-result"):
                judge_case = getattr(d, "judge_" + case.replace("-", "_"))
                problems = judge_case({})
                self.assertEqual(set(problems), set(d.REQUIRED_ASSERTIONS[case]))
                self.assertTrue(all(problems.values()))
        with self.subTest(check="prewrite collectors derive relay and launch lines from raw evidence"):
            # The collector is deliberately exercised through offline seams: no CLI/tmux process is spawned.
            fixtures = {
                "no-seat": (done(2, "holds no seat; anjir wrap; anjir handover", "seat stderr"), "holds no seat"),
                "missing-carrier": (done(2, "no ANJIR_PI_REFRESH_COMMAND carrier; anjir wrap; anjir handover", "carrier stderr"), "no ANJIR_PI_REFRESH_COMMAND carrier"),
                "unknown-model": (done(2, "current model unknown; anjir wrap; anjir handover", "model stderr"), "current model unknown"),
                "outside-tmux": (done(2, "not inside tmux; anjir wrap; anjir handover", "tmux stderr"), "not inside tmux"),
            }
            for branch, (reply, reason) in fixtures.items():
                with self.subTest(collector=branch):
                    clock = mock.Mock(return_value=17.5)
                    snapshots = mock.Mock(side_effect=[{"handoffs": 3, "offers": [], "occupancy": [1]},
                                                        {"handoffs": 3, "offers": [], "occupancy": [1]}])
                    observed = d.collect_refresh_branch(branch, ["anjir", "pi-refresh", "--title", branch],
                        {"TMUX": "controlled"}, lambda _argv: reply, snapshots, clock)
                    self.assertEqual(observed["controlled_input"]["argv"], ["anjir", "pi-refresh", "--title", branch])
                    self.assertEqual(observed["controlled_input"]["environment_names"], ["TMUX"])
                    self.assertNotIn("environment", observed["controlled_input"])
                    self.assertEqual(observed["rc"], 2)
                    self.assertEqual(observed["stdout"], reply.stdout)
                    self.assertEqual(observed["stderr"], reply.stderr)
                    self.assertEqual(observed["core_before"], observed["core_after"])
                    self.assertIn(reason, observed["output"])
                    self.assertEqual((observed["handoffs"], observed["offers"]), (0, 0))
                    self.assertEqual((observed["relay_lines"], observed["launch_lines"]), (0, 0))
                    with_evidence = d.collect_refresh_branch(branch, ["anjir", "pi-refresh"],
                        {"TMUX": "controlled"}, lambda _argv: done(2, "launch: pi --model p/i", "relay: accepted"),
                        mock.Mock(side_effect=[{"handoffs": 3, "offers": [], "occupancy": [1]},
                                              {"handoffs": 3, "offers": [], "occupancy": [1]}]), clock)
                    self.assertEqual((with_evidence["relay_lines"], with_evidence["launch_lines"]), (1, 1))
                    self.assertEqual(observed["clock"], 17.5)
        with self.subTest(check="observe_refresh_session collects four direct refusal branches"):
            evidence = self.live_evidence("refresh-prewrite-branches")
            fake, _socket = self.refresh_harness(evidence)
            assets = Path(self.tmp.name) / "prewrite-assets"
            assets.mkdir()
            identity = {"pid": os.getpid(), "native": "registered-pi", "model": d.MODEL}
            d.write_json(assets / "sender-identity.json", identity)
            shim_log = str(evidence.path / "shim" / "invocations.log")
            # The observer's PTY/tmux lifecycle is doubled; direct CLI probes are separately doubled below.
            fake.pane = "%42"
            prewrite_run = Run(
                done(0, "pi-n1-unoccupied", ""),
                done(2, "holds no seat; anjir wrap; anjir handover", "seat stderr"),
                done(2, "no ANJIR_PI_REFRESH_COMMAND carrier; anjir wrap; anjir handover", "carrier stderr"),
                done(2, "current model unknown; anjir wrap; anjir handover", "model stderr"),
                done(2, "not inside tmux; anjir wrap; anjir handover", "tmux stderr"))
            launch_failures = {"command": ["tmux", "new-window"], "stderr": "", "rc": 1,
                "failures": [{"position": position, "command": ["tmux", position],
                "rc": 0 if position == "accept" else 1, "sender_alive": True,
                "sender_alive_before": True, "offer_state": "open", "offer": {"id": "offer", "seat": "pm@p"},
                "occupancy_before": core_snapshot()["holders"], "occupancy_after": core_snapshot()["holders"],
                "core_before": core_snapshot(), "core_after": core_snapshot(), "failing_command": {
                "selected": position, "rc": 0 if position == "accept" else 73},
                "relay_log": "manual_launch: pi --model p/i", "manual_launch": "pi --model p/i",
                "output": "pi --model p/i", **({"accept_refusal": {"rc": 2,
                "output": "this session is not registered", "offer_before": "open", "offer_after": "open",
                "occupancy_before": core_snapshot()["holders"], "occupancy_after": core_snapshot()["holders"]}}
                if position == "accept" else {})}
                for position in ("new-window", "send-keys-launch", "send-keys-command", "accept")]}
            with mock.patch.object(d, "wait_until", side_effect=lambda predicate, *_args: predicate() or identity), \
                    mock.patch.object(d.seat_runner, "_alive", return_value=True), \
                    mock.patch.object(d, "trigger_refresh", side_effect=lambda *_args: {"calls": ["pi-refresh --title drill"],
                        "rc": 2, "output": "", "handoffs": 0, "offers": 0, "relay": False,
                        "launch": False, "offer": None, "alive_before_accept": True}), \
                    mock.patch.object(d, "observe_launch_failure_branches", return_value={"launch-failure": launch_failures}) as launch_control, \
                    mock.patch.object(d, "Recorder", return_value=prewrite_run), \
                    mock.patch.object(d.time, "time", return_value=17.5):
                observed = d.observe_refresh_session(self.setup, evidence, fake, shim_log,
                                                     [self.pi, "--approve"], assets)
            launch_control.assert_called_once_with(self.setup, evidence, fake, identity, [self.pi, "--approve"], assets)
            self.assertEqual(set(observed["branches"]),
                             {"no-seat", "missing-carrier", "unknown-model", "outside-tmux", "launch-failure"})
            self.assertTrue(d.branch_valid("launch-failure", observed["branches"]["launch-failure"]))
            registration, *calls = prewrite_run.calls
            self.assertEqual(registration["argv"][-5:], ["register", "--harness", "pi", "--name"] + registration["argv"][-1:])
            for call in prewrite_run.calls:
                self.assertEqual(call["argv"][:2], [sys.executable, os.path.join(d._ROOT, "anjir.py")])
            self.assertNotEqual(registration["kwargs"]["env"]["PI_SESSION_ID"], identity["native"])
            self.assertEqual(len({tuple(call["kwargs"]["env"].items()) for call in calls}), 4)
            for name, branch in observed["branches"].items():
                if name == "launch-failure":
                    continue
                with self.subTest(prewrite_branch=name):
                    env = branch["controlled_input"]["environment_names"]
                    self.assertNotIn("environment", branch["controlled_input"])
                    self.assertTrue({"TMUX", "TMUX_PANE", "ANJIR_PI_REFRESH_COMMAND"} <= set(env)
                                    if name not in {"missing-carrier", "outside-tmux"} else True)
                    if name == "missing-carrier":
                        self.assertEqual(branch["controlled_input"]["environment_change"],
                                         {"removed": "ANJIR_PI_REFRESH_COMMAND"})
                        self.assertIn("TMUX", env)
                        self.assertIn("TMUX_PANE", env)
                    elif name == "outside-tmux":
                        self.assertEqual(branch["controlled_input"]["environment_change"],
                                         {"removed": "TMUX,TMUX_PANE"})
                        self.assertNotIn("TMUX", env)
                        self.assertNotIn("TMUX_PANE", env)
                        self.assertIn("ANJIR_PI_REFRESH_COMMAND", env)
                    elif name == "no-seat":
                        self.assertEqual(branch["controlled_input"]["environment_change"],
                                         {"changed": "PI_SESSION_ID"})
                        self.assertIn("PI_SESSION_ID", env)
                        self.assertNotIn("PI_N1_SEAT", env)
                    else:
                        self.assertEqual(branch["controlled_input"]["environment_change"],
                                         {"changed": "ANJIR_PI_HOME"})
                        self.assertIn("PI_SESSION_ID", env)
                    self.assertTrue(d.branch_valid(name, branch), branch)
                    self.assertEqual(branch["handoffs"], 0)
                    self.assertEqual(branch["offers"], 0)
                    self.assertEqual(branch["relay_lines"], 0)
                    self.assertEqual(branch["launch_lines"], 0)
            # Continue this existing observe_refresh_session subtest through the real collectors.
            evidence = self.live_evidence("refresh-retained")
            fake, _socket = self.refresh_harness(evidence)
            assets = Path(self.tmp.name) / "retained-assets"
            assets.mkdir()
            identity = {"pid": 4312, "native": "sender", "model": d.MODEL}
            state = {"handoffs": 0, "offers": [{"id": "unrelated-offer", "seat": "developer@q", "state": "open"}],
                     "occupancy_rows": [{"native_id": "other", "harness": "claude", "seat": "developer",
                                         "project_id": "q"}], "sessions": [{"native_id": "receiver", "harness": "pi"}]}
            commands, senders, call_details = [], [], []
            mode = [None]
            alive = [True]
            controls = {"resolver": True, "drop_position": None, "refresh_rc": 1, "scheduled": True,
                        "offer_seat": "pm@p", "accept_rows": None}

            def snapshot(_path):
                copied = json.loads(json.dumps(state))
                copied["holders"] = sorted([[row["seat"], row["project_id"], row["harness"], row["native_id"]]
                                            for row in copied["occupancy_rows"]])
                copied["occupancy"] = [sum(row["seat"] == seat and row["project_id"] == project
                                            for row in copied["occupancy_rows"])
                                       for seat, project in sorted({(row["seat"], row["project_id"])
                                                                    for row in copied["occupancy_rows"]})]
                return copied

            identities = {}
            def read_identity(path):
                return identities.get(str(path), identity)

            def invoke(argv, **kwargs):
                commands.append(list(argv))
                call_details.append((list(argv), kwargs))
                boundary = Path(self.setup.root) / "tmux-boundary"
                if argv[-1] == "--anjir-pi-n1-wrapper-check":
                    return done(out="pi-n1-tmux-boundary\n")
                if "-c" in argv and "resolve_tmux" in argv[-1]:
                    return done(out=str(boundary / "tmux") + "\n" if controls["resolver"] else "/opt/homebrew/bin/tmux\n")
                if "pi-refresh" in argv:
                    mode[0] = (boundary / "mode").read_text()
                    oid = "offer-" + str(len(state["offers"]))
                    state["offers"].append({"id": oid, "state": "open", "seat": controls["offer_seat"]})
                    state["handoffs"] += 1
                    (boundary / "commands.jsonl").write_text(
                        json.dumps({"selected": "relay-scheduling", "rc": 74}) + "\n" if controls["scheduled"] else "")
                    return done(controls["refresh_rc"], out="offer " + oid)
                if "pi-refresh-relay" in argv:
                    position = mode[0]
                    oid = argv[argv.index("--offer") + 1]
                    launch = "pi --model recorded/model"
                    text = "launch: " + launch + "\nmanual_launch: " + launch + "\nnot accepted after 120 s; " + launch
                    (Path(d.relay_log_dir(self.setup)) / ("pi-relay-" + oid + ".log")).write_text(text)
                    fault = {"argv": [str(boundary / "tmux"), "-S", fake.socket,
                              "new-window" if position == "new-window" else "send-keys", position],
                             "rc": 73 if position != "accept" else 0, "selected": position}
                    (boundary / "commands.jsonl").write_text(
                        json.dumps(fault) + "\n" if controls["drop_position"] != position else "")
                    return done(1, text, "recorded relay stderr")
                if "cancel" in argv:
                    if kwargs["env"].get("PI_SESSION_ID") == "receiver":
                        return done(2, err="only the sender may cancel")
                    state["offers"][-1]["state"] = "cancelled"
                    return done(out="cancelled")
                if "accept" in argv:
                    if kwargs["env"].get("PI_SESSION_ID") != "receiver":
                        return done(2, err="this session is not registered; run anjir register")
                    state["offers"][-1]["state"] = "accepted"
                    state["occupancy_rows"].extend(controls["accept_rows"] or [
                        {"native_id": "receiver", "harness": "pi", "state": "active",
                         "seat": "pm", "project_id": "p"}])
                    return done(out="accepted")
                return done()

            refusals = {name: {"command": ["recorded"], "stderr": "", "rc": 2,
                "core_before": {}, "core_after": {}, "handoffs": 0, "offers": 0,
                "relay_lines": 0, "launch_lines": 0, "output": reason + "; anjir wrap; anjir handover"}
                for name, reason in (("no-seat", "holds no seat"),
                    ("missing-carrier", "no ANJIR_PI_REFRESH_COMMAND carrier"),
                    ("unknown-model", "current model unknown"), ("outside-tmux", "not inside tmux"))}
            with mock.patch.object(d, "read_json", side_effect=read_identity), \
                    mock.patch.object(d, "refresh_db_snapshot", side_effect=snapshot), \
                    mock.patch.object(d, "observe_prewrite_refusal_branches", return_value=refusals), \
                    mock.patch.object(d, "trigger_refresh", side_effect=lambda *_a: {"calls": [], "offer": None}), \
                    mock.patch.object(d, "Recorder", return_value=invoke), \
                    mock.patch.object(d, "sender_alive", side_effect=lambda _setup, _sender: alive[0]), \
                    mock.patch.object(d.seat_runner, "_alive", side_effect=lambda _pid: alive[0]), \
                    mock.patch.object(d.seat_runner, "_start_epoch", return_value=22.0), \
                    mock.patch.object(d, "drill_pm_rows_closed", return_value=True), \
                    mock.patch.object(d.time, "time", return_value=17.5), \
                    mock.patch.object(d, "wait_until", side_effect=lambda predicate, *_a: predicate() or identity):
                original_call = fake.call
                def tmux_call(*args):
                    if args[0] == "kill-session" and args[-1] == d.DRILL_SESSION:
                        alive[0] = False
                    if args[0] == "new-session":
                        path = next((arg.split("=", 1)[1] for arg in args
                                     if arg.startswith("PI_N1_IDENTITY_OUT=")), "")
                        if path.endswith("branch-sender.json"):
                            item = {**identity, "native": "sender-" + str(len(senders))}
                            identities[path] = item
                            senders.append(item)
                            alive[0] = True
                        elif path.endswith("branch-receiver.json"):
                            identities[path] = {**identity, "native": "receiver"}
                    return original_call(*args)
                fake.call = tmux_call
                observed = d.observe_refresh_session(self.setup, evidence, fake, "unused", [self.pi], assets)
                self.assertIsNone(observed.get("open_conformance"))
                successful_senders = list(senders)
                for refresh_rc, scheduled, reason in ((0, True, "scheduled relay offer"),
                                                       (1, False, "scheduled relay offer")):
                    controls.update(refresh_rc=refresh_rc, scheduled=scheduled)
                    d.write_json(assets / "sender-identity.json", identity)
                    with self.subTest(refresh_rc=refresh_rc, scheduled=scheduled), \
                            self.assertRaisesRegex(d.Blocked, reason):
                        d.observe_refresh_session(self.setup, self.live_evidence(
                            "refresh-refusal-" + str(refresh_rc) + "-" + str(scheduled)), fake,
                                                  "unused", [self.pi], assets)
                controls.update(refresh_rc=1, scheduled=True)
                controls["resolver"] = False
                with self.assertRaisesRegex(d.Blocked, "resolve_tmux bypasses"):
                    d.observe_launch_failure_branches(self.setup, evidence, fake, identity, [self.pi], assets)
                controls["resolver"] = True
                for position in ("new-window", "send-keys-launch", "send-keys-command", "accept"):
                    controls["drop_position"] = position
                    with self.subTest(wrapper_bypassed=position), self.assertRaisesRegex(
                            d.Blocked, "selected fault never reached.*" + position):
                        d.observe_launch_failure_branches(self.setup, evidence, fake, identity, [self.pi], assets)
                # CR-1 finding 1: the offer is stored canonically (`project-manager@p`), the successor row
                # keeps the old `pm` spelling and a second holder uses the canonical one. The successor
                # counts once, the seat holds two rows (double occupancy across spellings), and
                # reverting the recovery `canonical_seat` hunk makes this subtest fail.
                controls.update(drop_position=None, offer_seat=d.PM_SEAT + "@p", accept_rows=[
                    {"native_id": "receiver", "harness": "pi", "state": "active", "seat": "pm", "project_id": "p"},
                    {"native_id": "second", "harness": "pi", "state": "active", "seat": d.PM_SEAT,
                     "project_id": "p"}])
                state["occupancy_rows"] = [row for row in state["occupancy_rows"] if row["native_id"] == "other"]
                with self.subTest(recovery_across_spellings=True):
                    spellings = d.observe_launch_failure_branches(
                        self.setup, evidence, fake, identity, [self.pi], assets)["recovery"]
                    self.assertEqual(spellings["offer"]["seat"], d.PM_SEAT + "@p")
                    self.assertEqual(spellings["successor_occupancy_before"], 0)
                    self.assertEqual(spellings["successor_occupancy_after"], 1)
                    self.assertEqual(spellings["occupancy_after"], 2)
                    self.assertFalse(d.branch_valid("recovery", spellings))
                controls.update(offer_seat="pm@p", accept_rows=None)
            for name in ("launch-failure", "recovery", "cancel"):
                branch = observed["branches"][name]
                self.assertTrue(d.branch_valid(name, branch), branch)
                self.assertIn(branch["command"], commands)
            wrapper_path = Path(self.setup.root) / "tmux-boundary" / "tmux"
            compile(wrapper_path.read_text(), str(wrapper_path), "exec")
            by_user = next(kwargs for argv, kwargs in call_details if "--by-user" in argv)
            self.assertIsInstance(by_user["stdin"], int)
            self.assertNotIn("PI_SESSION_ID", by_user["env"])
            self.assertEqual(len(successful_senders), 6)
            self.assertEqual(len({row["native"] for row in successful_senders}), 6)
            failures = observed["branches"]["launch-failure"]["failures"]
            for item in failures:
                self.assertEqual(item["stderr"], "recorded relay stderr")
                self.assertEqual(item["clock"], 17.5)
                self.assertIn(item["command"], commands)
                self.assertTrue(item["wrapper_commands"])
                self.assertEqual(item["occupancy_before"], item["core_before"]["holders"])
                self.assertEqual(item["occupancy_after"], item["core_after"]["holders"])
                if item["position"] == "accept":
                    self.assertEqual(item["accept_refusal"]["occupancy_before"],
                                     item["accept_refusal"]["core_before"]["holders"])
                    self.assertEqual(item["accept_refusal"]["occupancy_after"],
                                     item["accept_refusal"]["core_after"]["holders"])
                with self.subTest(missing_launch_position=item["position"]):
                    incomplete = {**observed["branches"]["launch-failure"],
                                  "failures": [other for other in failures if other is not item]}
                    self.assertFalse(d.branch_valid("launch-failure", incomplete))
            for item in observed["branches"]["cancel"]["subcases"]:
                with self.subTest(missing_cancel_kind=item["kind"]):
                    incomplete = {**observed["branches"]["cancel"], "subcases": [other for other in
                        observed["branches"]["cancel"]["subcases"] if other is not item]}
                    self.assertFalse(d.branch_valid("cancel", incomplete))
            recovery = observed["branches"]["recovery"]
            for field in ("offer_before", "offer_after", "receiver_registered", "successor_occupancy_after"):
                with self.subTest(missing_recovery=field):
                    self.assertFalse(d.branch_valid("recovery", {k: v for k, v in recovery.items() if k != field}))
            foreign = next(item for item in observed["branches"]["cancel"]["subcases"]
                           if item["kind"] == "foreign-refused")
            self.assertEqual(foreign["refusal"]["rc"], 2)
            self.assertEqual(foreign["refusal"]["offer_before"], foreign["refusal"]["offer_after"])
        with self.subTest(check="B7 false refresh observables cannot pass"):
            clean = {"rc": 0, "output": "offer", "handoffs": 1, "offers": 1, "relay": True, "launch": "pi"}
            keys = []
            for key in d.PI_HOME_KEYS:
                for value, glob, removed in (("1", False, False), ("", False, False), ("1", True, False),
                                             (None, False, False), (None, False, True), ("1", True, True)):
                    refused = value is not None
                    reply = {"rc": 2, "output": key + " anjir wrap then anjir handover", "handoffs": 0,
                             "offers": 0, "relay": False, "launch": False} if refused else clean
                    keys.append({"key": key, "value": value, "global": glob, "removal": removed,
                        "session_output": "-" + key if removed else "", "before": {"rc": 0,
                        "output": key + "=" + value if refused else ""},
                        "after": [{"rc": 0, "output": ""}] * 2, "result": reply, "expect_refusal": refused})
            branch_names = ("no-seat", "missing-carrier", "unknown-model", "outside-tmux", "launch-failure",
                            "recovery", "cancel")
            def prewrite(text):
                return {"command": ["anjir", "pi-refresh"], "stderr": "", "rc": 2, "core_before": [1, 1],
                        "core_after": [1, 1], "output": text + "; anjir wrap then anjir handover",
                        "handoffs": 0, "offers": 0, "relay_lines": 0, "launch_lines": 0}
            branches = {"no-seat": prewrite("holds no seat"),
                "missing-carrier": prewrite("no ANJIR_PI_REFRESH_COMMAND carrier"),
                "unknown-model": prewrite("current model unknown"), "outside-tmux": prewrite("not inside tmux"),
                "launch-failure": {"command": ["tmux", "new-window"], "stderr": "", "rc": 1,
                    "failures": [{"position": position, "command": ["tmux", position],
                    "rc": 0 if position == "accept" else 1, "sender_alive": True, "sender_alive_before": True,
                    "offer_state": "open", "offer": {"id": "offer", "seat": "pm@p"},
                    "occupancy_before": core_snapshot()["holders"], "occupancy_after": core_snapshot()["holders"],
                    "core_before": core_snapshot(), "core_after": core_snapshot(),
                    "failing_command": {"selected": position, "rc": 0 if position == "accept" else 73},
                    "relay_log": "manual_launch: pi --model p/i", "manual_launch": "pi --model p/i",
                    "output": "pi --model p/i", **({"accept_refusal": {"rc": 2,
                    "output": "this session is not registered", "offer_before": "open", "offer_after": "open",
                    "occupancy_before": core_snapshot()["holders"], "occupancy_after": core_snapshot()["holders"]}}
                    if position == "accept" else {})}
                    for position in ("new-window", "send-keys-launch", "send-keys-command", "accept")]},
                "recovery": {"command": ["anjir", "handover", "accept"], "stderr": "", "rc": 0,
                    "sender_alive": True, "receiver_registered": True, "offer": {"id": "offer", "seat": "pm@p"},
                    "core_before": core_snapshot(), "core_after": core_snapshot(state="accepted", holder="receiver"),
                    "offer_before": "open", "offer_after": "accepted", "successor_occupancy_before": 0,
                    "successor_occupancy_after": 1, "occupancy_after": 1},
                "cancel": {"command": ["anjir", "handover", "cancel"], "stderr": "", "rc": 0,
                    "subcases": [{"kind": kind, "command": ["anjir", "handover", "cancel"], "rc": 0,
                    "offer": {"id": "offer", "seat": "pm@p"}, "core_before": core_snapshot(),
                    "core_after": core_snapshot(state="cancelled"), "offer_before": "open", "offer_after": "cancelled",
                    "occupancy_before": core_snapshot()["holders"], "occupancy_after": core_snapshot()["holders"],
                    "sender_alive": kind == "sender-alive", **({"refusal": {"rc": 2, "offer_before": "open",
                    "offer_after": "open", "occupancy_before": core_snapshot()["holders"],
                    "occupancy_after": core_snapshot()["holders"]}} if kind == "foreign-refused" else {})}
                    for kind in ("sender-alive", "foreign-refused", "by-user-after-exit")]}}
            for name in branch_names:
                self.assertTrue(d.branch_valid(name, branches[name]), name)
                with self.subTest(branch_missing=name):
                    self.assertFalse(d.branch_valid(name, None))
                with self.subTest(branch_invalid=name):
                    self.assertFalse(d.branch_valid(name, {**branches[name], "command": []}))
            self.assertFalse(d.branch_valid("recovery", {**branches["recovery"], "offer_after": "open"}))
            self.assertFalse(d.branch_valid("cancel", {**branches["cancel"], "subcases": []}))
            for field, value in (("offer_after", "open"), ("occupancy_after", 1)):
                invalid = dict(branches["cancel"])
                invalid["subcases"] = [dict(item) for item in branches["cancel"]["subcases"]]
                invalid["subcases"][0][field] = value
                with self.subTest(invalid_cancel=field):
                    self.assertFalse(d.branch_valid("cancel", invalid))
            self.assertFalse(d.branch_valid("launch-failure", {**branches["launch-failure"], "failures": []}))
            # Each retained observation is mandatory: equal counts cannot hide a moved holder,
            # and target-only transitions cannot hide unrelated-row changes.
            for item in branches["launch-failure"]["failures"]:
                required = ["failing_command", "relay_log", "sender_alive_before"]
                if item["position"] == "accept":
                    required.append("accept_refusal")
                for field in required:
                    broken = json.loads(json.dumps(branches["launch-failure"]))
                    candidate = next(row for row in broken["failures"] if row["position"] == item["position"])
                    candidate.pop(field)
                    with self.subTest(missing_launch_field=(item["position"], field)):
                        self.assertFalse(d.branch_valid("launch-failure", broken))
                moved = json.loads(json.dumps(branches["launch-failure"]))
                candidate = next(row for row in moved["failures"] if row["position"] == item["position"])
                candidate["occupancy_after"][-1][-1] = "moved-holder"
                with self.subTest(moved_launch_holder=item["position"]):
                    self.assertFalse(d.branch_valid("launch-failure", moved))
            for field, value in (("offer_before", "accepted"), ("offer_after", "cancelled"),
                                 ("occupancy_before", "not-a-list")):
                broken = json.loads(json.dumps(branches["launch-failure"]))
                candidate = next(row for row in broken["failures"] if row["position"] == "accept")
                candidate["accept_refusal"][field] = value
                with self.subTest(invalid_accept_refusal=field):
                    self.assertFalse(d.branch_valid("launch-failure", broken))
            moved_refusal = json.loads(json.dumps(branches["launch-failure"]))
            candidate = next(row for row in moved_refusal["failures"] if row["position"] == "accept")
            candidate["accept_refusal"]["occupancy_after"][-1][-1] = "moved-holder"
            self.assertFalse(d.branch_valid("launch-failure", moved_refusal))
            foreign_index = next(index for index, item in enumerate(branches["cancel"]["subcases"])
                                 if item["kind"] == "foreign-refused")
            for field in ("refusal",):
                broken = json.loads(json.dumps(branches["cancel"]))
                broken["subcases"][foreign_index].pop(field)
                with self.subTest(missing_foreign_field=field):
                    self.assertFalse(d.branch_valid("cancel", broken))
            moved = json.loads(json.dumps(branches["cancel"]))
            moved["subcases"][foreign_index]["refusal"]["occupancy_after"][-1][-1] = "moved-holder"
            self.assertFalse(d.branch_valid("cancel", moved))
            with self.subTest(check="refresh snapshot counts seats and retains sorted active holders"):
                path = os.path.join(self.tmp.name, "snapshot.db")
                connection = sqlite3.connect(path)
                try:
                    connection.executescript(db.SCHEMA)
                    rows = [("one", "pm", "p", "pi", "native-pm", "active"),
                            ("two", "developer", "p", "claude", "native-dev", "active"),
                            ("ended", "pm", "p", "pi", "native-ended", "ended")]
                    connection.executemany("INSERT INTO occupancies "
                                           "(id, seat, project_id, harness, native_id, state, started_at, started_by) "
                                           "VALUES (?, ?, ?, ?, ?, ?, 1, 'test')", rows)
                    connection.commit()
                finally:
                    connection.close()
                snapshot = d.refresh_db_snapshot(path)
                self.assertEqual(snapshot["occupancy"], [1, 1])
                self.assertEqual(snapshot["holders"],
                                 [["developer", "p", "claude", "native-dev"], ["pm", "p", "pi", "native-pm"]])
                connection = sqlite3.connect(path)
                try:
                    connection.execute("UPDATE occupancies SET native_id='native-moved' WHERE id='two'")
                    connection.commit()
                finally:
                    connection.close()
                moved = d.refresh_db_snapshot(path)
                self.assertEqual(moved["occupancy"], [1, 1])
                self.assertEqual(moved["holders"],
                                 [["developer", "p", "claude", "native-moved"], ["pm", "p", "pi", "native-pm"]])
            for name, item in (("launch-failure", branches["launch-failure"]["failures"][0]),
                               ("recovery", branches["recovery"]),
                               ("cancel", branches["cancel"]["subcases"][0])):
                for rows in ("offers", "occupancy_rows"):
                    broken = json.loads(json.dumps(item))
                    broken["core_after"][rows][1]["state" if rows == "offers" else "native_id"] = "changed-unrelated"
                    with self.subTest(changed_unrelated=(name, rows)):
                        target = {**branches[name], **({"failures": [broken] + branches[name]["failures"][1:]}
                                  if name == "launch-failure" else {"subcases": [broken] + branches[name]["subcases"][1:]}
                                  if name == "cancel" else broken)}
                        self.assertFalse(d.branch_valid(name, target))
            good = {"socket": "/s", "expected_socket": "/s", "global_home": "/h", "home": "/h",
                    "key_cases": keys, "handler_calls": [["pi-refresh --title drill"]], "pm_launch": "carrier -- pi",
                    "expected_pm_launch": "carrier -- pi", "nonpm_launch": "pi --model p/i",
                    "expected_nonpm_launch": "pi --model p/i", "project": "/p", "db": "/d", "facts_home": "/f",
                    "agent": "/a", "pm_agent": "/h/.pi/agent", "receivers": [
                        {"seat": seat, "cwd": "/p", "db": "/d", "home": "/h", "facts_home": "/f",
                         "agent": "/a" if seat == d.NON_PM_SEAT else "/h/.pi/agent", "registered": True}
                        for seat in (d.PM_SEAT, d.NON_PM_SEAT)],
                    "gates": [{"accept": 1, "notice": 2, "idle": 3, "quit": 4, "gone": 5}],
                    "branches": branches,
                    "occupancy": [1], "sender_liveness": [{"alive_before_accept": True,
                        "success_reason": "sender gone", "reasons": []}], "resolver": "/tmux", "resolver_executable": True,
                    "cleanup_ls_rc": 1, "cleanup_message": "no server running on /s", "socket_absent": True,
                    "owned_runner": {"pid": 1, "start": 2}, "pm_rows_closed": True, "runner_stopped": True}
            self.assertEqual(d.judge_refresh(good), {})
            false_fields = {"private-socket": {"socket": "/other"}, "global-home": {"global_home": "/other"},
                "no-pi-home-keys": {"key_cases": []}, "keys-unset-after-each-case": {"key_cases": []},
                "prewrite-refusal-counts": {"key_cases": []}, "single-refresh-command": {
                    "handler_calls": [["wrap --title wrong", "pi-refresh --title drill"]]},
                "carrier-expansion": {"pm_launch": None}, "nonpm-line": {"nonpm_launch": None},
                "receiver-cwd-db-homes": {"receivers": []}, "session-start-registration": {"receivers": []},
                "ordered-gate-timestamps": {"gates": [{"accept": 3, "notice": 2}]},
                "failure-branches": {"branches": {}}, "no-double-occupancy": {"occupancy": [2]},
                "sender-alive-until-accept": {"sender_liveness": []}, "resolver-path": {"resolver": None}, "cleanup-ls-no-server": {"cleanup_ls_rc": 0},
                "cleanup-socket-absent": {"socket_absent": False}, "drill-runner-stopped": {"owned_runner": None}}
            for ident, changed in false_fields.items():
                with self.subTest(false_refresh_property=ident):
                    self.assertIn(ident, d.judge_refresh({**good, **changed}))
        with self.subTest(check="B7 healthy old session cannot prove usability after schema failure"):
            self.assertIn("pi-usable-after-schema-failure", d.judge_tools({
                "entries": [{"type": "message", "message": {"role": "assistant", "content": [
                    {"type": "text", "text": "old healthy response"}]}}], "failures": [
                    {"registered": None, "entries": [], "transcript": "anjir tools unavailable:"}]}))
        with self.subTest(check="B7 context switch must be republished and queried again"):
            facts = {"schema": 2, "model": {"provider": "openai", "id": "gpt-5.6-terra"}}
            result = d.judge_context({"model": d.MODEL, "facts": facts, "switched_facts": facts,
                                      "switch": "openai/gpt-5.6-luna", "after_outputs": []})
            self.assertIn("no-stale-fallback", result)
            self.assertIn("model-switch-recorded", result)
        with self.subTest(check="duplicate judging continues and falsey detail has exact fallback"):
            case = "verdict"
            records = records_for(case)
            first = records[0]
            self.assertEqual(d.judge(case, [first, first] + records[1:]),
                             (False, ["duplicate assertion " + first["id"]]))
            for detail in (None, "", False):
                broken = [dict(item) for item in records]
                broken[0].update(ok=False, detail=detail)
                self.assertEqual(d.judge(case, broken),
                                 (False, [f"assertion {first['id']} failed: no detail"]))
            evidence = self.live_evidence("wrong-case-exact")
            d.write_json(evidence.path / "assertions.json", {"case": "other", "assertions": records})
            with mock.patch.object(d, "read_json", wraps=d.read_json) as reader:
                self.assertEqual(d.verify_evidence(case, str(evidence.path)),
                                 (False, ["evidence names case 'other', not 'verdict'"]))
                reader.assert_called_once_with(os.path.join(str(evidence.path), "assertions.json"))
        for case, required in d.REQUIRED_ASSERTIONS.items():
            for ident in required:
                with self.subTest(case=case, rejected_observation=ident):
                    evidence = d.Evidence(os.path.join(self.tmp.name, "assertion-boundary"))
                    d.record_case(evidence, case, {ident: "bad offline observation"})
                    self.assertEqual(d.judge(case, evidence.records),
                                     (False, [f"assertion {ident} failed: bad offline observation"]))
            with self.subTest(case=case, state="complete"):
                self.assertTrue(required)
                self.assertEqual(len(required), len(set(required)), "assertion ids repeat")
                ok, problems = d.judge(case, records_for(case))
                self.assertTrue(ok, problems)
                self.assertEqual(problems, [])
            with self.subTest(case=case, state="missing"):
                ok, problems = d.judge(case, records_for(case)[1:])
                self.assertFalse(ok, "a missing assertion must be nonzero")
                self.assertIn(f"missing assertion {required[0]}", " ".join(problems))
            with self.subTest(case=case, state="mismatched"):
                broken = records_for(case)
                broken[-1] = {"id": required[-1], "ok": False, "detail": "synthetic mismatch"}
                ok, problems = d.judge(case, broken)
                self.assertFalse(ok, "a mismatched assertion must be nonzero")
                self.assertIn(required[-1], " ".join(problems))
                self.assertIn("synthetic mismatch", " ".join(problems))
            with self.subTest(case=case, state="duplicate"):
                ok, problems = d.judge(case, records_for(case) + records_for(case)[:1])
                self.assertFalse(ok)
                self.assertIn("duplicate assertion", " ".join(problems))
            with self.subTest(case=case, state="unknown-id"):
                extra = records_for(case) + [{"id": "not-a-plan-assertion", "ok": True, "detail": ""}]
                ok, problems = d.judge(case, extra)
                self.assertFalse(ok)
                self.assertIn("unexpected assertion not-a-plan-assertion", " ".join(problems))
        with self.subTest(case="unknown case"):
            ok, problems = d.judge("not-a-case", [])
            self.assertFalse(ok)
            self.assertIn("unknown case not-a-case", " ".join(problems))

        # A captured `result.md` saying OK is never evidence: only assertions.json decides.
        for case, required in d.REQUIRED_ASSERTIONS.items():
            folder = os.path.join(self.tmp.name, "synthetic-" + case)
            os.makedirs(folder)
            Path(folder, "result.md").write_text("# case\n\nOK\n", encoding="utf-8")
            Path(folder, "assertions.json").write_text(
                json.dumps({"case": case, "assertions": records_for(case)[1:]}), encoding="utf-8")
            ok, problems = d.verify_evidence(case, folder)
            self.assertFalse(ok, "a captured OK string alone must not suffice")
            self.assertIn(f"missing assertion {required[0]}", " ".join(problems))
            Path(folder, "assertions.json").write_text(
                json.dumps({"case": case, "assertions": records_for(case)}), encoding="utf-8")
            ok, problems = d.verify_evidence(case, folder)
            self.assertTrue(ok, problems)
        with self.subTest(state="case-name mismatch"):
            folder = os.path.join(self.tmp.name, "synthetic-mismatch")
            os.makedirs(folder)
            Path(folder, "assertions.json").write_text(
                json.dumps({"case": "tools", "assertions": records_for("tools")}), encoding="utf-8")
            ok, problems = d.verify_evidence("verdict", folder)
            self.assertFalse(ok)
            self.assertIn("names case", " ".join(problems))
        with self.subTest(state="unreadable evidence"):
            folder = os.path.join(self.tmp.name, "synthetic-garbage")
            os.makedirs(folder)
            Path(folder, "assertions.json").write_text("{not json", encoding="utf-8")
            ok, problems = d.verify_evidence("tools", folder)
            self.assertFalse(ok)
            self.assertIn("assertions.json", " ".join(problems))
            ok, problems = d.verify_evidence("tools", os.path.join(self.tmp.name, "absent"))
            self.assertFalse(ok)

        # Evidence: new/non-overwritten per invocation, the six named files, and a result that ends OK/blocked.
        with self.subTest(state="evidence round trip"):
            evidence = d.Evidence(os.path.join(self.tmp.name, "ev-round"))
            evidence.prepare()
            for ident in d.REQUIRED_ASSERTIONS["verdict"]:
                evidence.record(ident, True)
            rcode = evidence.finish("verdict", ok=True, problems=[])
            self.assertEqual(rcode, 0)
            names = sorted(os.listdir(evidence.path))
            self.assertEqual(names, sorted(d.Evidence.FILES))
            self.assertTrue((evidence.path / "result.md").read_text().rstrip().endswith("OK"))
            self.assertEqual((evidence.path / "stdout.log").read_text(), "")
            ok, problems = d.verify_evidence("verdict", evidence.path)
            self.assertTrue(ok, problems)
            ok, problems = d.judge("verdict", evidence.records)
            self.assertTrue(ok, problems)
        with self.subTest(state="refused reuse"):
            with self.assertRaises(d.SetupError):
                evidence.prepare()
            ok, problems = d.judge("tools", [{"id": "settings-tool-search", "ok": False, "detail": "x"}])
            self.assertFalse(ok)
        with self.subTest(state="blocked result"):
            evidence = d.Evidence(os.path.join(self.tmp.name, "ev-blocked"))
            evidence.prepare()
            rcode = evidence.finish("tools", ok=False, problems=["private socket is not the recorded one"])
            self.assertEqual(rcode, 1)
            text = (evidence.path / "result.md").read_text()
            self.assertTrue(text.rstrip().splitlines()[-1].startswith("blocked: "))
            self.assertIn("private socket", text)

        # record_case writes exactly the required ids, ok iff the problem map has no entry for it.
        with self.subTest(state="record_case"):
            evidence = d.Evidence(os.path.join(self.tmp.name, "ev-record"))
            evidence.prepare()
            d.record_case(evidence, "verdict", {"verdict-normalized": "not the final text's verdict"})
            self.assertEqual([item["id"] for item in evidence.records], list(d.REQUIRED_ASSERTIONS["verdict"]))
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["verdict-normalized"]["ok"])
            self.assertIn("not the final text's verdict", by_id["verdict-normalized"]["detail"])
            self.assertTrue(by_id["managed-exit-zero"]["ok"])

        # ---- the live case drivers themselves, driven offline with the doubles above -------------------
        with self.subTest(case="tools records every AC3 assertion"):
            evidence = self.live_evidence("tools")
            fake = self.tools_pty(evidence)
            with mock.patch.object(d, "run_pty", fake):
                rcode = d.case_tools(self.setup, evidence)
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            self.assertEqual([item["id"] for item in evidence.records], list(d.REQUIRED_ASSERTIONS["tools"]))
            self.assertTrue(all(item["ok"] for item in evidence.records), evidence.records)
            self.assertEqual(len(fake.calls), 2 + len(d.TRANSPORT_MODES))
            first = fake.calls[0]
            self.assertEqual(first["argv"][0], self.pi)
            self.assertIn("--approve", first["argv"])
            self.assertIn(os.path.join(REPO_ROOT, "pi-extension", "anjir.ts"), first["argv"])
            self.assertEqual(first["argv"][first["argv"].index("--model") + 1], d.MODEL)
            self.assertEqual(first["cwd"], self.setup.project)
            self.assertEqual(first["env"]["PI_CODING_AGENT_DIR"], self.setup.agent_dir)
            self.assertEqual(first["env"]["ANJIR_DB"], self.setup.db)
            self.assertEqual(first["deadline"], 600.0)
            self.assertEqual(fake.calls[1]["deadline"], 300.0)
            self.assertTrue((evidence.path / "result.md").read_text().rstrip().endswith("OK"))
            self.assertEqual((evidence.path / "shim" / "invocations.log").read_text().count("--schema"), 1)
        with self.subTest(case="tools accepts a ruler-prefixed copy of the same notice"):
            evidence = self.live_evidence("tools-ruler")
            fake = self.tools_pty(evidence, ruler_prefixed_copy=True)
            with mock.patch.object(d, "run_pty", fake):
                rcode = d.case_tools(self.setup, evidence)
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
        with self.subTest(case="tools accepts one notice despite terminal redraws but rejects distinct notices"):
            redraw = "\x1b[2Kanjir tools unavailable: unsupported schema\r\n" * 3
            self.assertNotIn("schema-start-failure-notice", d.judge_tools({"failures": [
                {"registered": [], "entries": [{"message": {"role": "assistant", "content": [
                    {"type": "text", "text": "still usable"}]}}], "transcript": redraw}]}))
            truncated = "anjir tools unavailable: the schema document has no version 1\r\n"
            longer = ("anjir tools unavailable: the schema document has no version 1 operations "
                      "\u2580\u2580\u2588 v1.4.0 \u2588\u2580\u2580\r\n")
            self.assertNotIn("schema-start-failure-notice", d.judge_tools({"failures": [
                {"registered": [], "entries": [{"message": {"role": "assistant", "content": [
                    {"type": "text", "text": "still usable"}]}}], "transcript": truncated + longer}]}))
            distinct = redraw + "\x1b[2Kanjir tools unavailable: registration failed\r\n"
            self.assertIn("schema-start-failure-notice", d.judge_tools({"failures": [
                {"registered": [], "entries": [{"message": {"role": "assistant", "content": [
                    {"type": "text", "text": "still usable"}]}}], "transcript": distinct}]}))
            shared_stem = ("anjir tools unavailable: schema version one missing\r\n"
                           "anjir tools unavailable: schema version two missing\r\n")
            self.assertIn("schema-start-failure-notice", d.judge_tools({"failures": [
                {"registered": [], "entries": [{"message": {"role": "assistant", "content": [
                    {"type": "text", "text": "still usable"}]}}], "transcript": shared_stem}]}))
        with self.subTest(case="tools blocks on a duplicate schema read and a missing notice"):
            evidence = self.live_evidence("tools-bad")
            fake = self.tools_pty(evidence, schema_lines=2, notice_lines=0, register_one=True)
            with mock.patch.object(d, "run_pty", fake):
                rcode = d.case_tools(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["schema-fetch-once"]["ok"])
            self.assertIn("2 times", by_id["schema-fetch-once"]["detail"])
            self.assertFalse(by_id["schema-start-failure-notice"]["ok"])
            self.assertIn("0 `anjir tools unavailable:` notices", by_id["schema-start-failure-notice"]["detail"])
            self.assertFalse(by_id["schema-start-failure-no-tools"]["ok"])
            self.assertIn("\nblocked: ", (evidence.path / "result.md").read_text())
        with self.subTest(case="tools blocks on a non-deferred registration"):
            evidence = self.live_evidence("tools-exposure")
            fake = self.tools_pty(evidence, exposure="direct")
            with mock.patch.object(d, "run_pty", fake):
                rcode = d.case_tools(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["annotations-and-namespace"]["ok"])
            self.assertIn("exposure", by_id["annotations-and-namespace"]["detail"])
        with self.subTest(case="context records the live model, the exact line and the switch"):
            evidence = self.live_evidence("context")
            fake = self.context_pty(evidence)
            with mock.patch.object(d, "run_pty", fake):
                rcode = d.case_context(self.setup, evidence)
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            self.assertEqual([item["id"] for item in evidence.records],
                             list(d.REQUIRED_ASSERTIONS["context"]))
            self.assertEqual(len(fake.calls), 2)
            self.assertEqual(fake.calls[1]["sends"], [(10.0, "/model openai/gpt-5.6-luna\r"),
                (20.0, "Run anjir context using bash and report its exact output.\r")])
            self.assertEqual(fake.calls[1]["deadline"], 180.0)
            self.assertEqual(fake.calls[0]["deadline"], 600.0)
        with self.subTest(case="context blocks without published facts"):
            evidence = self.live_evidence("context-bad")
            fake = self.context_pty(evidence, facts=False)
            with mock.patch.object(d, "run_pty", fake):
                with self.assertRaises(d.Blocked) as caught:
                    d.case_context(self.setup, evidence)
            self.assertIn("no schema-2 Pi facts", str(caught.exception))
        with self.subTest(case="context blocks on an unavailable line and a stale model"):
            evidence = self.live_evidence("context-stale")
            fake = self.context_pty(evidence, line="context: unavailable (pi facts pid dead) model=other/x")
            with mock.patch.object(d, "run_pty", fake):
                rcode = d.case_context(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["context-line-exact"]["ok"])
            self.assertFalse(by_id["no-stale-fallback"]["ok"])
        with self.subTest(case="context blocks when no model switch is persisted"):
            evidence = self.live_evidence("context-noswitch")
            fake = self.context_pty(evidence, switch=False)
            with mock.patch.object(d, "run_pty", fake):
                with self.assertRaises(d.Blocked) as caught:
                    d.case_context(self.setup, evidence)
            self.assertIn("no model_change entry", str(caught.exception))

    # -------------------------------------------------------------------------------------------------
    # 2. Isolation preflight and the non-spawning self-check.
    # -------------------------------------------------------------------------------------------------
    def test_isolation_preflight(self):
        # The driver dispatch, rather than an isolated helper call, owns these host-specific contracts.
        # A live runner detail represents a live uid-endpoint runner; None represents its absence.
        live_preflight_rows = (
            ("tools", True, "live runner", True, None),
            ("tools", False, "live runner", False, "no PX8 seat context (ANJIR_SEAT_RUN)"),
            ("context", True, "live runner", True, None),
            ("context", False, "live runner", False, "no PX8 seat context (ANJIR_SEAT_RUN)"),
            ("verdict", False, "live runner", True, None),
            ("verdict", True, "live runner", False, "ANJIR_SEAT_RUN must be absent"),
            ("verdict", False, None, False, "no live uid-endpoint runner"),
            ("seat-result", False, "live runner", True, None),
            ("seat-result", True, "live runner", False, "ANJIR_SEAT_RUN must be absent"),
            ("seat-result", False, None, False, "no live uid-endpoint runner"),
            ("refresh", False, None, True, None),
            ("refresh", True, None, False, "ANJIR_SEAT_RUN must be absent"),
            ("refresh", False, "live runner", False, "live runner:"),
        )
        for case, px8, runner_detail, accepted, reason in live_preflight_rows:
            with self.subTest(live_case_preflight=(case, px8, runner_detail)):
                evidence = mock.Mock()
                evidence.finish.return_value = 19
                handler = mock.Mock(return_value=23)
                with mock.patch.object(d, "live_setup", return_value=self.replace(px8=px8)), \
                        mock.patch.object(d, "retain_identity"), \
                        mock.patch.object(d, "runner_problem", return_value=runner_detail), \
                        mock.patch.object(d, "lane_problem", return_value=None), \
                        mock.patch.object(d, "agent_access_problem", return_value=None), \
                        mock.patch.dict(d.LIVE_CASES, {case: handler}):
                    self.assertEqual(d.live_case(case, evidence), 23 if accepted else 19)
                if accepted:
                    handler.assert_called_once_with(mock.ANY, evidence)
                    evidence.finish.assert_not_called()
                else:
                    evidence.finish.assert_called_once()
                    problems = evidence.finish.call_args.args[2]
                    self.assertTrue(any(reason in problem for problem in problems), problems)
        with self.subTest(check="default isolation lane uses operator HOME"):
            with mock.patch.object(d, "runner_problem", return_value=None), \
                    mock.patch.object(d, "lane_problem", return_value=None) as lane:
                self.assertEqual(d.isolation_problems(self.setup), [])
                lane.assert_called_once_with(self.setup, drill_home=False)
        with self.subTest(check="B5 cost has independent Mac authority and no runner or lane read"):
            setup = self.replace(platform="darwin", user="any-user", px8=False)
            with mock.patch.object(d, "runner_problem", side_effect=AssertionError("cost runner read")), \
                    mock.patch.object(d, "lane_problem", side_effect=AssertionError("cost lane read")):
                self.assertEqual(d.cost_isolation_problems(setup), [])
                self.assertTrue(d.cost_isolation_problems(self.replace(platform="linux")))
        with self.subTest(check="agent auth is optional input, no default credential copy"):
            self.assertIsNone(d.build_parser().parse_args(["--case", "tools", "--evidence", "new"]).agent_auth)
            self.assertIn("model access unavailable", d.agent_access_problem(self.setup))
            source = Path(self.tmp.name) / "authorized-auth.json"
            secret = b'{"openai":{"type":"api_key","key":"sentinel-secret"}}'
            source.write_bytes(secret)
            d.provision_agent_auth(self.setup, str(source))
            auth = Path(self.setup.agent_dir) / "auth.json"
            self.assertEqual(auth.read_bytes(), secret)
            self.assertEqual(auth.stat().st_mode & 0o777, 0o600)
            self.assertFalse(auth.is_symlink())
            self.assertIsNone(d.agent_access_problem(self.setup))
            self.assertFalse(self.evidence.path.exists())
        with self.subTest(check="a regular but non-executable binary is refused"):
            binary = os.path.join(self.tmp.name, "not-executable")
            Path(binary).write_text("not executable", encoding="utf-8")
            self.assertEqual(d.isolation_problems(self.replace(pi_bin=binary), runner=lambda: None,
                             lane=lambda: None), [f"the Pi binary {binary} is not an existing executable"])
        with self.subTest(check="F1 relative evidence is made absolute before probe installation"):
            captured = []
            with mock.patch.object(d, "Evidence", side_effect=lambda path: captured.append(path) or mock.Mock()), \
                    mock.patch.object(d, "self_check", return_value=0):
                self.assertEqual(d.main(["--self-check", "--evidence", "relative-evidence"]), 0)
            self.assertEqual(captured, [os.path.abspath("relative-evidence")])
        with self.subTest(check="F2 extension socket pathname limit is preflighted"):
            setup = self.replace(pi_home=os.path.join(self.root, "x" * 90))
            setup.created_root = True
            problems = d.isolation_problems(setup, runner=lambda: None, lane=lambda: None)
            self.assertTrue(any("extension socket path is" in problem and "108" in problem
                                and "at or over" in problem for problem in problems), problems)
        with self.subTest(check="missing mode has the exact argparse diagnostic"):
            stderr = io.StringIO()
            with contextlib.redirect_stderr(stderr), self.assertRaises(SystemExit) as caught:
                d.main(["--evidence", "/offline/evidence"])
            self.assertEqual(caught.exception.code, 2)
            self.assertEqual(stderr.getvalue().splitlines()[-1],
                             f"{os.path.basename(sys.argv[0])}: error: one of --case, --cost or --self-check is required")
        for changes, expected in (
            ({"tmux_name": "default"}, "the drill must use its own private tmux server name, never the operator 'default'"),
            ({"px8": False}, "no PX8 seat context (ANJIR_SEAT_RUN) is recorded for this run"),
            ({"tmux_bin": "tmux"}, "the tmux binary must be an absolute path, not 'tmux'"),
            ({"pi_bin": "pi"}, "the Pi binary must be an absolute path, not 'pi'"),
            ({"pi_version": "pi 1.3.9"}, "Pi build: Pi build is not 1.4.0: pi 1.3.9 (expected `pi 1.4.0`)"),
        ):
            with self.subTest(exact_isolation=changes):
                self.assertEqual(d.isolation_problems(self.replace(**changes), runner=lambda: None,
                                                     lane=lambda: None), [expected])
        with self.subTest(check="default runner and lane preflight details and HOME forwarding"):
            with mock.patch.object(d, "runner_problem", return_value="runner detail") as runner, \
                    mock.patch.object(d, "lane_problem", return_value="lane detail") as lane:
                self.assertEqual(d.isolation_problems(self.setup, drill_home=True),
                                 ["live runner: runner detail", "codex lane: lane detail"])
                runner.assert_called_once_with()
                lane.assert_called_once_with(self.setup, drill_home=True)
        for record, alive, epoch, same, expected in (
            (None, False, 2, False, None),
            ({"pid": 11, "start": 1}, False, 2, False, None),
            ({"pid": 11, "start": 1}, True, 2, False, None),
            ({"pid": 11, "start": 1}, True, 2, True,
             "a live runner already serves /offline/sock (pid 11, start 1)"),
            ({"pid": 11, "start": 1}, True, OSError("unreadable"), False,
             "a live runner already serves /offline/sock (pid 11) and its start identity is unreadable"),
        ):
            with self.subTest(exact_runner=(record, alive, epoch, same)):
                with mock.patch.object(d.seat_runner, "default_endpoint", return_value="/offline/sock"), \
                        mock.patch.object(d.seat_runner, "read_runner_record", return_value=record) as reader, \
                        mock.patch.object(d.seat_runner, "_alive", return_value=alive) as living, \
                        mock.patch.object(d.seat_runner, "_start_epoch", **(
                            {"side_effect": epoch} if isinstance(epoch, Exception) else {"return_value": epoch})) as start, \
                        mock.patch.object(d.seat_runner, "_same_start", return_value=same) as identity:
                    self.assertEqual(d.runner_problem(), expected)
                    reader.assert_called_once_with("/offline/sock")
                    if record is not None:
                        living.assert_called_once_with(11)
                        if alive:
                            start.assert_called_once_with(11)
                            if not isinstance(epoch, Exception):
                                identity.assert_called_once_with(1, epoch)
        with self.subTest(check="lane exact reader arguments, clock, estimate and multiple reasons"):
            reasons = (d.preflight.Reason("one", "first"), d.preflight.Reason("two", "second"))
            for state, why, expected in (("pass", (), None), ("fail", reasons,
                    "the codex lane is not decision-grade under the drill HOME: first; second"),
                    ("unknown", (), "the codex lane is not decision-grade under the drill HOME: no reason given")):
                child_env = {"HOME": "/offline/home"}
                estimate = object()
                with mock.patch.object(d.preflight, "resolve_lane_account",
                                       return_value=("lane", "account", child_env, ())) as resolve, \
                        mock.patch.object(d.preflight, "read_capacity", return_value="raw") as read, \
                        mock.patch.object(d.preflight, "parse_estimate", return_value=estimate) as parse, \
                        mock.patch.object(d.preflight, "capacity_check", return_value=(
                            mock.Mock(state=state, reasons=why), {})) as check, \
                        mock.patch.object(d.time, "time", return_value=123):
                    self.assertEqual(d.lane_problem(self.setup), expected)
                    resolve.assert_called_once_with(d.MODEL, d.build_child_env(self.setup), self.setup.project)
                    read.assert_called_once_with("lane", "account", child_env)
                    parse.assert_called_once_with("0pct")
                    check.assert_called_once_with("raw", now=123, lane="lane", account="account", estimate=estimate)
            with mock.patch.object(d.preflight, "resolve_lane_account", return_value=(None, None, {}, reasons)):
                self.assertEqual(d.lane_problem(self.setup), "the codex lane is unusable: first; second")
        for name in (*d.CASES, *d.COSTS):
            for problems in ([], ["refused"]):
                with self.subTest(exact_dispatch=name, problems=problems):
                    evidence = mock.Mock()
                    evidence.finish.return_value = 19
                    handler = mock.Mock(return_value=23)
                    with mock.patch.object(d, "live_setup", return_value=self.setup) as setup, \
                            mock.patch.object(d, "isolation_problems", return_value=problems) as isolate, \
                            mock.patch.object(d, "cost_isolation_problems", return_value=problems) as cost_isolate, \
                            mock.patch.object(d, "retain_identity"), \
                            mock.patch.object(d, "agent_access_problem", return_value=None), \
                            mock.patch.object(d, "cost_run", return_value=29) as cost, \
                            mock.patch.dict(d.LIVE_CASES, {name: handler}):
                        self.assertEqual(d.live_case(name, evidence), 19 if problems else 29 if name in d.COSTS else 23)
                        setup.assert_called_once_with(evidence, d.MODEL)
                        if name in d.COSTS:
                            cost_isolate.assert_called_once_with(self.setup)
                            isolate.assert_not_called()
                        else:
                            seat_context, runner_state = {
                                "tools": ("required", "unchecked"),
                                "context": ("required", "unchecked"),
                                "verdict": ("absent", "required"),
                                "seat-result": ("absent", "required"),
                                "refresh": ("absent", "absent"),
                            }[name]
                            isolate.assert_called_once_with(self.setup, drill_home=False,
                                check_lane=name in ("verdict", "seat-result"),
                                seat_context=seat_context, runner_state=runner_state)
                            cost_isolate.assert_not_called()
                        evidence.environment.assert_called_once_with(
                            d.build_child_env(self.setup, drill_home=name == "refresh" or name in d.COSTS))
                        if problems:
                            evidence.finish.assert_called_once_with(name, False, problems)
                            handler.assert_not_called()
                            cost.assert_not_called()
                        elif name in d.COSTS:
                            cost.assert_called_once_with(self.setup, evidence, name)
                        else:
                            handler.assert_called_once_with(self.setup, evidence)
        for error, expected in ((d.Blocked("bad observation"), "bad observation"),
                                (ValueError("bad\n observation"), "ValueError: bad observation")):
            with self.subTest(exact_cli_error=type(error).__name__):
                evidence = mock.Mock()
                evidence.finish.return_value = 1
                with mock.patch.object(d, "Evidence", return_value=evidence), \
                        mock.patch.object(d, "live_case", side_effect=error) as live:
                    self.assertEqual(d.main(["--case", "tools", "--evidence", "/offline/evidence"]), 1)
                    live.assert_called_once_with("tools", evidence)
                    evidence.finish.assert_called_once_with("tools", False, [expected])
        with self.subTest(check="CLI preparation refusal is exactly stderr and rc 2"):
            evidence = mock.Mock()
            evidence.prepare.side_effect = d.SetupError("already exists")
            stderr = io.StringIO()
            with mock.patch.object(d, "Evidence", return_value=evidence), contextlib.redirect_stderr(stderr):
                self.assertEqual(d.main(["--case", "tools", "--evidence", "/offline/evidence"]), 2)
            self.assertEqual(stderr.getvalue(), "already exists\n")
        with self.subTest(check="non-pm HOME preserves the operator auth reader; pm HOME is isolated"):
            with mock.patch.object(d.shutil, "which", return_value=None):
                self.assertEqual(d.build_child_env(self.setup), {
                    "HOME": self.setup.operator_home, "TMPDIR": self.setup.tmpdir, "ANJIR_DB": self.setup.db,
                    "ANJIR_PI_HOME": self.setup.pi_home, "PI_CODING_AGENT_DIR": self.setup.agent_dir,
                    "LANG": "C.UTF-8", "LC_ALL": "C.UTF-8",
                    "PATH": os.path.dirname(self.pi) + os.pathsep + "/usr/local/bin:/usr/bin:/bin"})
            self.assertEqual(d.build_child_env(self.setup)["HOME"], self.setup.operator_home)
            self.assertEqual(d.build_child_env(self.setup, drill_home=True)["HOME"], self.setup.home)
            for drill_home, home in ((False, self.setup.operator_home), (True, self.setup.home)):
                with mock.patch.object(d.preflight, "resolve_lane_account", return_value=(
                        None, None, {}, (d.preflight.Reason("lane", "offline refusal"),))) as resolve:
                    self.assertEqual(d.lane_problem(self.setup, drill_home=drill_home),
                                     "the codex lane is unusable: offline refusal")
                self.assertEqual(resolve.call_args.args[1]["HOME"], home)
                for key, value in (("ANJIR_DB", self.setup.db),
                                   ("ANJIR_PI_HOME", self.setup.pi_home),
                                   ("PI_CODING_AGENT_DIR", self.setup.agent_dir)):
                    self.assertEqual(resolve.call_args.args[1][key], value)
        self.assertEqual(d.isolation_problems(self.setup, runner=self.no_runner(), lane=self.good_lane()), [])

        with self.subTest(check="auth refresh writes back atomically without retaining credential bytes"):
            source = Path(self.tmp.name) / "authorized-auth.json"
            original = b'{"openai":{"refresh":"old"}}'
            rotated = b'{"openai":{"refresh":"new"}}'
            source.write_bytes(original)
            evidence = self.live_evidence("auth-writeback")
            with mock.patch.object(d.shutil, "which", return_value=None), \
                    mock.patch.object(d, "git_head", return_value="test-revision"):
                setup = d.live_setup(evidence, d.MODEL)

            def rotate_auth(*_args):
                Path(setup.agent_dir, "auth.json").write_bytes(rotated)
                return 0

            with mock.patch.object(d, "live_setup", return_value=setup), \
                    mock.patch.object(d, "retain_identity"), \
                    mock.patch.object(d, "isolation_problems", return_value=[]), \
                    mock.patch.object(d, "prove_model_access"), \
                    mock.patch.dict(d.LIVE_CASES, {"tools": rotate_auth}):
                self.assertEqual(d.live_case("tools", evidence, str(source)), 0)
            self.assertEqual(source.read_bytes(), rotated)
            self.assertEqual(source.stat().st_mode & 0o777, 0o600)
            self.assertFalse(Path(setup.root).exists())
            self.assertNotIn(rotated.decode(), (evidence.path / "result.md").read_text())
        with self.subTest(check="auth write-back failure names no credential and still removes the drill"):
            source = Path(self.tmp.name) / "authorized-auth-failure.json"
            source.write_bytes(b'{"openai":{"refresh":"old"}}')
            evidence = self.live_evidence("auth-writeback-failure")
            with mock.patch.object(d.shutil, "which", return_value=None), \
                    mock.patch.object(d, "git_head", return_value="test-revision"):
                setup = d.live_setup(evidence, d.MODEL)

            def rotate_auth(*_args):
                Path(setup.agent_dir, "auth.json").write_bytes(b'{"openai":{"refresh":"new"}}')
                return 0

            with mock.patch.object(d, "live_setup", return_value=setup), \
                    mock.patch.object(d, "retain_identity"), \
                    mock.patch.object(d, "isolation_problems", return_value=[]), \
                    mock.patch.object(d.os, "replace", side_effect=OSError("secret write failure")), \
                    mock.patch.object(d, "prove_model_access"), \
                    mock.patch.dict(d.LIVE_CASES, {"tools": rotate_auth}):
                with self.assertRaisesRegex(d.SetupError, "agent auth write-back failed") as caught:
                    d.live_case("tools", evidence, str(source))
            self.assertNotIn("secret write failure", str(caught.exception))
            self.assertFalse(Path(setup.root).exists())
        with self.subTest(check="F4 signal interruption retains then removes the drill and names the failure"):
            with mock.patch.object(d.shutil, "which", return_value=None), \
                    mock.patch.object(d, "git_head", return_value="test-revision"):
                setup = d.live_setup(self.evidence, d.MODEL)
            evidence = self.live_evidence("signal-cleanup")
            source = Path(self.tmp.name) / "signal-auth.json"
            source.write_bytes(b'{"openai":{"refresh":"old"}}')

            def rotate_then_interrupt(*_args):
                Path(setup.agent_dir, "auth.json").write_bytes(b'{"openai":{"refresh":"new"}}')
                raise d.CaseInterrupted("received SIGTERM")

            with mock.patch.object(d, "live_setup", return_value=setup), \
                    mock.patch.object(d, "retain_identity"), \
                    mock.patch.object(d, "isolation_problems", return_value=[]), \
                    mock.patch.object(d, "agent_access_problem", return_value=None), \
                    mock.patch.object(d, "retain_drill_artifacts") as retain, \
                    mock.patch.object(d, "prove_model_access"), \
                    mock.patch.dict(d.LIVE_CASES, {"tools": rotate_then_interrupt}):
                with self.assertRaisesRegex(d.CaseInterrupted, "SIGTERM"):
                    d.live_case("tools", evidence, str(source))
            retain.assert_called_once_with(setup, evidence)
            self.assertEqual(source.read_bytes(), b'{"openai":{"refresh":"new"}}')
            self.assertFalse(os.path.exists(setup.root))
        with self.subTest(check="m1 auth and drill root removed even if artifact retention raises"):
            with mock.patch.object(d.shutil, "which", return_value=None), \
                    mock.patch.object(d, "git_head", return_value="test-revision"):
                setup = d.live_setup(self.evidence, d.MODEL)
            self.addCleanup(lambda: shutil.rmtree(setup.root, ignore_errors=True))
            Path(setup.agent_dir, "auth.json").write_text('{"test":"not-a-credential"}')
            with mock.patch.object(d, "live_setup", return_value=setup), \
                    mock.patch.object(d, "retain_identity"), \
                    mock.patch.object(d, "isolation_problems", return_value=["offline setup block"]), \
                    mock.patch.object(d, "retain_drill_artifacts", side_effect=OSError("retention fault")):
                with self.assertRaisesRegex(OSError, "retention fault"):
                    d.live_case("context", mock.Mock())
            self.assertFalse(os.path.exists(setup.root))
        with self.subTest(check="B1 prepared evidence is valid; only Evidence.prepare refuses reuse"):
            self.evidence.prepare()
            problems = d.isolation_problems(self.setup, runner=self.no_runner(), lane=self.good_lane())
            self.assertEqual(problems, [])
            with self.assertRaises(d.SetupError):
                self.evidence.prepare()
            evidence = d.Evidence(os.path.join(self.tmp.name, "ev-db"))
            self.setup = self.replace(evidence=evidence)
            Path(self.paths["db"]).write_text("", encoding="utf-8")
            problems = d.isolation_problems(self.setup, runner=self.no_runner(), lane=self.good_lane())
            self.assertTrue(any(self.paths["db"] in problem for problem in problems), problems)
            os.unlink(self.paths["db"])
        with self.subTest(check="every drill path is under the drill root"):
            outside = os.path.join(self.tmp.name, "outside.db")
            problems = d.isolation_problems(self.replace(db=outside), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("outside the drill root" in problem for problem in problems), problems)
            problems = d.isolation_problems(self.replace(project="/"), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("outside the drill root" in problem for problem in problems), problems)
        with self.subTest(check="operator home reuse is refused"):
            problems = d.isolation_problems(self.replace(home=OPERATOR_HOME), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("operator home" in problem for problem in problems), problems)
            operator = os.path.join(self.tmp.name, "operator-home")
            inside = os.path.join(operator, "drill")
            os.makedirs(inside)
            problems = d.isolation_problems(self.replace(root=inside, home=inside, operator_home=operator),
                                            runner=self.no_runner(), lane=self.good_lane())
            self.assertTrue(any("operator home" in problem for problem in problems), problems)
        with self.subTest(check="operator tmux server is never addressed"):
            problems = d.isolation_problems(self.replace(tmux_name="default"), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("tmux" in problem for problem in problems), problems)
            problems = d.isolation_problems(self.replace(tmux_bin="tmux"), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("absolute" in problem for problem in problems), problems)
            problems = d.isolation_problems(self.replace(tmux_bin=os.path.join(self.tmp.name, "no-tmux")),
                                            runner=self.no_runner(), lane=self.good_lane())
            self.assertTrue(any("executable" in problem for problem in problems), problems)
        with self.subTest(check="a live uid endpoint runner is refused"):
            problems = d.isolation_problems(
                self.setup, runner=lambda: "a live runner already serves /tmp/anjir-runner-501/sock",
                lane=self.good_lane())
            self.assertTrue(any("live runner" in problem for problem in problems), problems)
            with mock.patch.object(d.seat_runner, "default_endpoint", return_value="/tmp/x/sock"), \
                    mock.patch.object(d.seat_runner, "read_runner_record",
                                      return_value={"pid": 11, "start": 1.0, "protocol": 1}), \
                    mock.patch.object(d.seat_runner, "_alive", return_value=True), \
                    mock.patch.object(d.seat_runner, "_start_epoch", return_value=1.0), \
                    mock.patch.object(d.seat_runner, "_same_start", return_value=True):
                problem = d.runner_problem()
                self.assertIn("live runner", problem)
            with mock.patch.object(d.seat_runner, "default_endpoint", return_value="/tmp/x/sock"), \
                    mock.patch.object(d.seat_runner, "read_runner_record", return_value=None):
                self.assertIsNone(d.runner_problem())
            with mock.patch.object(d.seat_runner, "default_endpoint", return_value="/tmp/x/sock"), \
                    mock.patch.object(d.seat_runner, "read_runner_record",
                                      return_value={"pid": 11, "start": 1.0, "protocol": 1}), \
                    mock.patch.object(d.seat_runner, "_alive", return_value=False):
                self.assertIsNone(d.runner_problem())
            with mock.patch.object(d.seat_runner, "default_endpoint", return_value="/tmp/x/sock"), \
                    mock.patch.object(d.seat_runner, "read_runner_record",
                                      return_value={"pid": 11, "start": 1.0, "protocol": 1}), \
                    mock.patch.object(d.seat_runner, "_alive", return_value=True), \
                    mock.patch.object(d.seat_runner, "_start_epoch", return_value=9.0), \
                    mock.patch.object(d.seat_runner, "_same_start", return_value=False):
                self.assertIsNone(d.runner_problem(), "a recycled pid is not a live pre-existing runner")
        with self.subTest(check="missing PX8 base/invocation, host and user"):
            problems = d.isolation_problems(self.replace(px8=False), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("PX8" in problem for problem in problems), problems)
            problems = d.isolation_problems(self.replace(platform="darwin"), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("VPS" in problem for problem in problems), problems)
            problems = d.isolation_problems(self.replace(user="user"), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("dev" in problem for problem in problems), problems)
        with self.subTest(check="Pi build"):
            self.assertIsNone(d.pi_version_problem("pi 1.4.0"))
            self.assertIsNone(d.pi_version_problem("pi 1.4.0 (bundle)"))
            self.assertIn("1.4.0", d.pi_version_problem("pi 1.3.9"))
            self.assertIn("1.4.0", d.pi_version_problem(""))
            problems = d.isolation_problems(self.replace(pi_version="pi 1.3.9"), runner=self.no_runner(),
                                            lane=self.good_lane())
            self.assertTrue(any("Pi build" in problem for problem in problems), problems)
            problems = d.isolation_problems(self.replace(pi_bin=os.path.join(self.tmp.name, "no-pi")),
                                            runner=self.no_runner(), lane=self.good_lane())
            self.assertTrue(any("executable" in problem for problem in problems), problems)
        with self.subTest(check="the codex lane reader is decision-grade under the drill HOME"):
            good = mock.Mock(state="pass", id="P2", reasons=())
            with mock.patch.object(d.preflight, "read_capacity", return_value="raw") as reader, \
                    mock.patch.object(d.preflight, "capacity_check", return_value=(good, [])) as check:
                self.assertIsNone(d.lane_problem(self.setup))
            check.assert_called_once()
            self.assertEqual(check.call_args.kwargs["lane"], "codex")
            self.assertEqual(check.call_args.kwargs["account"], "-")
            self.assertEqual(check.call_args.kwargs["now"], mock.ANY)
            self.assertTrue(check.call_args.kwargs["estimate"].text.endswith("pct"))
            self.assertIn("codex", reader.call_args.args[0])
            bad = mock.Mock(state="fail", id="P2", reasons=(d.preflight.Reason("reading", "P2: codex/-/5h is not "
                                                                                "decision-grade: state=unknown"),))
            with mock.patch.object(d.preflight, "read_capacity", return_value="raw"), \
                    mock.patch.object(d.preflight, "capacity_check", return_value=(bad, [])):
                problem = d.lane_problem(self.setup)
            self.assertIn("decision-grade", problem)
            with mock.patch.object(d.preflight, "resolve_lane_account",
                                   return_value=(None, None, {}, (d.preflight.Reason("lane", "no quota lane"),))):
                problem = d.lane_problem(self.setup)
            self.assertIn("no quota lane", problem)
            problems = d.isolation_problems(
                self.setup, runner=self.no_runner(), lane=lambda: "the codex lane is not decision-grade")
            self.assertTrue(any("codex lane" in problem for problem in problems), problems)

        with self.subTest(check="m3 self-check exercises live isolation on its materialized fixture"):
            evidence = d.Evidence(os.path.join(self.tmp.name, "self-check-isolation"))
            with mock.patch.object(d, "isolation_problems", wraps=d.isolation_problems) as isolate:
                self.assertEqual(d.self_check(evidence), 0)
            isolate.assert_called_once()
            layout = isolate.call_args.args[0]
            self.assertTrue(os.path.isdir(layout.root))
            self.assertTrue(os.path.isdir(layout.project))
            self.assertEqual(layout.evidence.path, evidence.path)
            self.assertFalse(os.path.exists(layout.db))

        with self.subTest(check="B1 main dispatch with real live_setup evidence and isolation"):
            try:
                short_tmp = tempfile.TemporaryDirectory(prefix="p", dir="/tmp")
            except PermissionError:  # the seat sandbox grants only its assigned TMPDIR
                short_tmp = tempfile.TemporaryDirectory(prefix="p")
            self.addCleanup(short_tmp.cleanup)
            evidence_path = os.path.join(short_tmp.name, "main-dispatch-regression")
            handler = mock.Mock(return_value=37)
            # Host-only seams: executable discovery/version, uid name, OS and the plain-shell runner.
            # No live_setup, Evidence, isolation, or live_case mock is used.
            with mock.patch.object(d.shutil, "which", side_effect=lambda name, **_kwargs: {
                    "pi": self.pi, "tmux": self.tmux}.get(name)), \
                    mock.patch.object(d.subprocess, "run", return_value=done(out="pi 1.4.0")), \
                    mock.patch.object(d.pwd, "getpwuid", return_value=mock.Mock(pw_name="dev")), \
                    mock.patch.object(d.sys, "platform", "linux"), \
                    mock.patch.dict(d.SOCKET_PATH_LIMITS, {"linux": 4096, "darwin": 4096}), \
                    mock.patch.dict(os.environ, {"ANJIR_SEAT_RUN": "", "TMPDIR": short_tmp.name}), \
                    mock.patch.object(d, "runner_problem", return_value="offline live runner"), \
                    mock.patch.object(d, "lane_problem", return_value=None), \
                    mock.patch.dict(d.LIVE_CASES, verdict=handler):
                self.assertEqual(d.main(["--case", "verdict", "--evidence", evidence_path]), 37)
            handler.assert_called_once()
            self.assertEqual(handler.call_args.args[0].user, "dev")
            self.assertEqual(handler.call_args.args[1].path, Path(evidence_path))
            self.assertFalse(Path(handler.call_args.args[0].root).exists())

        with self.subTest(check="self-check never spawns a harness"):
            calls = []

            def spawn(*args, **kwargs):
                calls.append((args, kwargs))
                raise AssertionError("self-check must not spawn")

            evidence = d.Evidence(os.path.join(self.tmp.name, "self-check"))
            rcode = d.self_check(evidence, spawn=spawn)
            self.assertEqual(rcode, 0)
            self.assertEqual(calls, [])
            text = (evidence.path / "result.md").read_text()
            self.assertTrue(text.rstrip().splitlines()[-1] == "OK", text)
            ok, problems = d.verify_evidence("self-check", evidence.path)
            self.assertTrue(ok, problems)
            commands = (evidence.path / "commands.jsonl").read_text().splitlines()
            self.assertEqual(len(commands), len(d.planned_commands()))
            for line in commands:
                self.assertIn("argv", json.loads(line))
            names = json.loads((evidence.path / "environment-names.json").read_text())
            self.assertEqual(names["names"], sorted(names["names"]))
            self.assertIn("ANJIR_DB", names["names"])
            self.assertTrue(all(isinstance(name, str) for name in names["names"]))
            self.assertNotIn("CORE_UNAVAILABLE", (evidence.path / "environment-names.json").read_text())
        with self.subTest(check="main --self-check and the mutually exclusive CLI"):
            folder = os.path.join(self.tmp.name, "main-self-check")
            self.assertEqual(d.main(["--self-check", "--evidence", folder]), 0)
            self.assertTrue((Path(folder) / "result.md").read_text().rstrip().endswith("OK"))
            for argv in (["--case", "tools", "--cost", "pi-first", "--evidence", folder],
                         ["--evidence", folder],
                         ["--case", "not-a-case", "--evidence", folder]):
                with self.assertRaises(SystemExit) as caught, \
                        contextlib.redirect_stderr(io.StringIO()):
                    d.main(argv)
                self.assertEqual(caught.exception.code, 2, argv)

        with self.subTest(check="m2 uid identity ignores absent or forged USER"):
            for user in (None, "not-the-uid-owner"):
                environment = dict(os.environ)
                if user is None:
                    environment.pop("USER", None)
                else:
                    environment["USER"] = user
                with mock.patch.dict(os.environ, environment, clear=True), \
                        mock.patch.object(d.shutil, "which", return_value=None), \
                        mock.patch.object(d, "git_head", return_value="offline-head"):
                    setup = d.live_setup(self.evidence, d.MODEL)
                self.addCleanup(shutil.rmtree, setup.root)
                self.assertEqual(setup.user, pwd.getpwuid(os.getuid()).pw_name)

        # ---- the live entry points: layout derivation, setup blocking and the CLI --------------------
        with self.subTest(check="live_setup derives one fresh isolated layout"):
            evidence = d.Evidence(os.path.join(self.tmp.name, "live-setup"))
            evidence.prepare()
            with mock.patch.object(d.shutil, "which", side_effect=lambda name: {"pi": self.pi,
                                                                                "tmux": self.tmux}.get(name)), \
                    mock.patch.object(d.subprocess, "run", return_value=done(out="pi 1.4.0\n")), \
                    mock.patch.object(d, "git_head", return_value="af4d5ef"):
                setup = d.live_setup(evidence, d.MODEL)
            self.assertTrue(setup.root.startswith(os.path.realpath(os.environ["TMPDIR"])))
            self.assertEqual(setup.tmux_name, d.drill_name(setup.root))
            self.assertEqual(setup.pi_version, "pi 1.4.0")
            self.assertEqual(setup.pi_bin, self.pi)
            self.assertEqual(setup.tmux_bin, self.tmux)
            self.assertEqual(setup.model, d.MODEL)
            self.assertEqual(setup.revision, "af4d5ef")
            self.assertEqual(setup.platform, sys.platform)
            self.addCleanup(shutil.rmtree, setup.root)
            self.assertEqual(setup.user, pwd.getpwuid(os.getuid()).pw_name)
            self.assertFalse(setup.px8)
            for name in ("home", "tmpdir", "agent_dir", "pi_home", "project", "briefs", "logs", "results"):
                self.assertTrue(os.path.isdir(d.drill_paths(setup.root)[name]), name)
            self.assertFalse(os.path.exists(setup.db))
        with self.subTest(check="live_case blocks on setup and dispatches on a clean setup"):
            evidence = self.live_evidence("live-case")
            with mock.patch.object(d, "live_setup", return_value=self.setup), \
                    mock.patch.object(d, "isolation_problems", return_value=["the drill is not isolated"]):
                self.assertEqual(d.live_case("tools", evidence), 1)
            self.assertIn("not isolated", (evidence.path / "result.md").read_text())
            evidence = self.live_evidence("live-case-ok")
            calls = []

            def fake_case(setup, folder):
                calls.append((setup, folder))
                return 0

            with mock.patch.object(d, "live_setup", return_value=self.setup), \
                    mock.patch.object(d, "isolation_problems", return_value=[]), \
                    mock.patch.dict(d.LIVE_CASES, {"tools": fake_case}):
                self.assertEqual(d.live_case("tools", evidence), 0)
            self.assertEqual(calls, [(self.setup, evidence)])
            self.assertEqual(json.loads((evidence.path / "environment-names.json").read_text())["names"],
                             sorted(d.build_child_env(self.setup)))
        with self.subTest(check="main refuses a reused evidence directory and dispatches a case"):
            folder = os.path.join(self.tmp.name, "reused")
            os.makedirs(folder)
            with contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(d.main(["--case", "tools", "--evidence", folder]), 2)
            fresh = os.path.join(self.tmp.name, "main-case")
            with mock.patch.object(d, "live_case", return_value=0) as live:
                self.assertEqual(d.main(["--case", "verdict", "--evidence", fresh]), 0)
            live.assert_called_once_with("verdict", mock.ANY)
            fresh = os.path.join(self.tmp.name, "main-cost")
            with mock.patch.object(d, "live_case", return_value=1) as live:
                self.assertEqual(d.main(["--cost", "pi-first", "--evidence", fresh]), 1)
            live.assert_called_once_with("pi-first", mock.ANY)
        with self.subTest(check="main turns an unexpected error into a blocked result"):
            fresh = os.path.join(self.tmp.name, "main-error")
            with mock.patch.object(d, "live_case", side_effect=ValueError("bad drill")):
                self.assertEqual(d.main(["--case", "tools", "--evidence", fresh]), 1)
            text = (Path(fresh) / "result.md").read_text()
            self.assertIn("ValueError: bad drill", text)
            self.assertIn("\nblocked: ", text)

    # -------------------------------------------------------------------------------------------------
    # 3. Refresh drill cleanup: private socket, HOME, per-key unset, named kill-session, one-path unlink,
    #    and the recorded runner's identity-checked TERM.
    # -------------------------------------------------------------------------------------------------
    def test_drill_cleanup(self):
        with self.subTest(check="B7 refresh key proof cannot pass on failed show-environment"):
            result = d.judge_refresh_key_case({"key": d.PI_HOME_KEYS[0], "value": "1",
                "before": {"rc": 1, "output": ""}, "after": [{"rc": 1, "output": ""}],
                "expect_refusal": True, "result": {"rc": 2, "output": "manual path"}})
            self.assertTrue(result)
        with self.subTest(check="B9 a newly observed operator runner is not our first-launch runner"):
            current = {"pid": 42, "start": 1, "protocol": 1}
            row = {"kind": "pm-session", "runner_pid": 42, "cwd": self.setup.project,
                   "write_list_json": json.dumps({"grants": [{"id": "pm-anjir-home", "path": "/operator/.anjir"}]})}
            self.assertFalse(d.runner_start_proof(None, current, [row], self.setup.home, self.setup.project))
            row["write_list_json"] = json.dumps({"grants": [{"id": "pm-anjir-home",
                "path": os.path.join(self.setup.home, ".anjir")}]})
            self.assertTrue(d.runner_start_proof(None, current, [row], self.setup.home, self.setup.project))
            self.assertFalse(d.runner_start_proof(current, current, [row], self.setup.home, self.setup.project))
        with self.subTest(check="B9 unknown runner ownership never signals"):
            kill = mock.Mock(side_effect=AssertionError("must not signal an unowned runner"))
            self.assertTrue(d.stop_owned_runner(None, {"pid": 42, "start": 1}, True, kill=kill))
            self.assertTrue(d.stop_owned_runner({"pid": 42, "start": 1}, {"pid": 42, "start": 1},
                                                False, kill=kill))
            kill.assert_not_called()
        with self.subTest(check="Tmux call and ls exact process contract"):
            result = done(out="sessions")
            run = mock.Mock(return_value=result)
            tmux = d.Tmux(self.tmux, "private", run=run)
            self.assertIs(tmux.call("display", 17), result)
            run.assert_called_once_with([self.tmux, "-L", "private", "-f", os.devnull, "display", "17"],
                                       stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=30)
            run.reset_mock()
            self.assertIs(tmux.ls(), result)
            run.assert_called_once_with([self.tmux, "-L", "private", "-f", os.devnull, "ls"],
                                       stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=30)
        for shown, environment, expected in (
            (done(rc=1, err=" bad\n socket "), done(out="HOME=/drill\n"),
             ["cannot read the tmux server's socket path: bad socket"]),
            (done(out=""), done(out="HOME=/drill\n"),
             ["private socket is '', not the recorded drill socket '/socket'"]),
            (done(out="/other\n"), done(out="HOME=/drill\n"),
             ["private socket is '/other', not the recorded drill socket '/socket'"]),
            (done(out="/socket\n"), done(rc=1, err=" bad\n env "),
             ["cannot read the tmux global environment: bad env"]),
            (done(out="/socket\n"), done(out="HOME=/operator\n"),
             ["tmux global HOME is '/operator', not the drill HOME '/drill'"]),
        ):
            with self.subTest(exact_private=expected):
                tmux = mock.Mock()
                tmux.call.side_effect = [shown, environment]
                self.assertEqual(d.verify_private(tmux, "/socket", "/drill"), expected)
                self.assertEqual(tmux.call.call_args_list, [
                    mock.call("display-message", "-p", "#{socket_path}"), mock.call("show-environment", "-g")])
        for listed, expected in (
            (done(), ["the private tmux server still answers after its sessions were killed"]),
            (done(rc=1, err="bad stderr"), ["tmux did not report `no server running on /socket`: bad stderr"]),
            (done(rc=1, out="bad stdout"), ["tmux did not report `no server running on /socket`: bad stdout"]),
            (done(rc=1, err="error connecting to /socket (No such file or directory)"),
             ["tmux did not report `no server running on /socket`: error connecting to /socket "
              "(No such file or directory)"]),
            (done(rc=1, out="no server running on /socket"), []),
        ):
            with self.subTest(exact_cleanup=expected):
                tmux = mock.Mock()
                tmux.call.return_value = done(rc=1, err=" denied\n session ")
                tmux.ls.return_value = listed
                unlink = mock.Mock()
                self.assertEqual(d.tmux_cleanup(tmux, "/socket", ["drill"], exists=lambda p: False,
                                               unlink=unlink)[0], ["kill-session drill failed: denied session"] + expected)
                tmux.call.assert_called_once_with("kill-session", "-t", "drill")
                tmux.ls.assert_called_once()
                unlink.assert_not_called()
        with self.subTest(check="empty stdout cannot complete a truncated socket diagnostic"):
            tmux = mock.Mock()
            tmux.ls.return_value = done(rc=1, err="no server running on /socket")
            self.assertEqual(d.tmux_cleanup(tmux, "/socketXXXX", [], exists=lambda p: False)[0],
                             ["tmux did not report `no server running on /socketXXXX`: no server running on /socket"])
        with self.subTest(check="M11 wrong nonanswer proof never licenses unlink"):
            tmux = mock.Mock()
            tmux.ls.return_value = done(rc=1, err="no server running on /someone-else")
            unlink = mock.Mock(side_effect=AssertionError("must not unlink without proof"))
            self.assertTrue(d.tmux_cleanup(tmux, "/socket", [], exists=lambda path: True, unlink=unlink)[0])
            unlink.assert_not_called()
        with self.subTest(check="socket remains after one exact unlink"):
            tmux = mock.Mock()
            tmux.ls.return_value = done(rc=1, err="no server running on /socket")
            exists, unlink = mock.Mock(return_value=True), mock.Mock()
            self.assertEqual(d.tmux_cleanup(tmux, "/socket", [], exists=exists, unlink=unlink)[0],
                             ["the recorded private socket /socket still exists after unlink"])
            unlink.assert_called_once_with("/socket")
            self.assertEqual(exists.call_args_list, [mock.call("/socket"), mock.call("/socket")])
        for record in (None, [], "record", {"pid": True, "start": 1}, {"pid": "11", "start": 1},
                       {"pid": 11}, {"pid": False, "start": "x" * 150}):
            with self.subTest(exact_stop_invalid=record):
                kill = mock.Mock()
                expected = ("no recorded drill runner identity to stop" if not isinstance(record, dict) else
                            "the recorded drill runner identity is incomplete: " + str(record)[:120])
                self.assertEqual(d.stop_runner(record, kill=kill), [expected])
                kill.assert_not_called()
        with self.subTest(check="runner start error retains exact reason and never signals"):
            start, kill = mock.Mock(side_effect=OSError("unreadable")), mock.Mock()
            alive = mock.Mock(return_value=True)
            self.assertEqual(d.stop_runner({"pid": 11, "start": 1}, alive=alive, start=start, kill=kill),
                             ["cannot read the recorded drill runner's start identity: unreadable"])
            alive.assert_called_once_with(11)
            start.assert_called_once_with(11)
            kill.assert_not_called()
        for boundary in (False, True):
            with self.subTest(exact_stop_clock_boundary=boundary):
                alive = mock.Mock(side_effect=[True, True, True] if boundary else [True, True, True, False, False])
                start = mock.Mock(return_value=2)
                same = mock.Mock(return_value=True)
                kill, sleep = mock.Mock(), mock.Mock()
                clock = mock.Mock(side_effect=[0, 10] if boundary else [0, 0, 1])
                self.assertEqual(d.stop_runner({"pid": 11, "start": 1}, alive=alive, start=start,
                    same=same, kill=kill, sleep=sleep, clock=clock),
                    ["the recorded drill runner (pid 11) did not exit within 10s of TERM"] if boundary else [])
                self.assertTrue(all(c == mock.call(11) for c in alive.call_args_list))
                start.assert_called_once_with(11)
                same.assert_called_once_with(1, 2)
                kill.assert_called_once_with(11, signal.SIGTERM)
                self.assertEqual(sleep.call_args_list, [] if boundary else [mock.call(0.1), mock.call(0.1)])
        socket_path = os.path.join(self.paths["home"], "tmux.sock")

        with self.subTest(check="every tmux argv names the private server"):
            run = Run(default=done())
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            tmux.call("display-message", "-p", "#{socket_path}")
            tmux.call("show-environment", "-g")
            tmux.unset_key("XDG_CONFIG_HOME")
            tmux.unset_key("XDG_CONFIG_HOME", global_=True)
            tmux.ls()
            for argv in run.argvs():
                self.assertEqual(argv[0], self.tmux)
                self.assertEqual(argv[1:6], ["-L", "pi-n1-drill", "-f", "/dev/null", argv[5]])
                self.assertNotIn("-S", argv, "the drill never addresses a socket path directly")

        with self.subTest(check="private socket and global HOME proof"):
            run = Run(done(out=socket_path + "\n"), done(out="HOME=" + self.paths["home"] + "\nLANG=C\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            self.assertEqual(d.verify_private(tmux, socket_path=socket_path, home=self.paths["home"]), [])
            run = Run(done(out="/tmp/tmux-501/default\n"), done(out="HOME=" + self.paths["home"] + "\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            problems = d.verify_private(tmux, socket_path=socket_path, home=self.paths["home"])
            self.assertTrue(any("private socket" in problem for problem in problems), problems)
            run = Run(done(out=socket_path + "\n"), done(out="HOME=" + OPERATOR_HOME + "\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            problems = d.verify_private(tmux, socket_path=socket_path, home=self.paths["home"])
            self.assertTrue(any("HOME" in problem for problem in problems), problems)
            run = Run(done(rc=1, err="no server running"), done(rc=0, out=""))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            problems = d.verify_private(tmux, socket_path=socket_path, home=self.paths["home"])
            self.assertTrue(problems, "an unreadable server is never a proof")

        with self.subTest(check="SHOW/dict parsing"):
            self.assertTrue(d.key_set("HOME=/x\nKEY=\n", "KEY"), "an empty value still counts as set")
            self.assertFalse(d.key_set("HOME=/x\n-KEY\n", "KEY"), "a removal marker is not set")
            self.assertFalse(d.key_set("HOME=/x\nKEY\n", "KEY"))
            self.assertEqual(d.environment_value("HOME=/x\nA=1=2\n", "A"), "1=2")
            self.assertIsNone(d.environment_value("HOME=/x\n", "A"))

        with self.subTest(check="each key case refuses, then is unset in both environments"):
            for key in d.PI_HOME_KEYS:
                for state, value, global_, refusal in (("session", "1", False, True),
                                                       ("empty", "", False, True),
                                                       ("global", "1", True, True),
                                                       ("clean", None, False, False)):
                    run = Run(done(), done(out=(key + "=" + value + "\n") if value is not None else ""),
                              default=done())
                    tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
                    calls = []

                    def sender():
                        calls.append(1)
                        if refusal:
                            return {"rc": 2, "output": f"refresh: {key} is set in the tmux environment; use "
                                                       "anjir wrap and anjir handover", "handoffs": 0,
                                    "offers": 0, "relay": False, "launch": ""}
                        return {"rc": 0, "output": "offer open", "handoffs": 1, "offers": 1, "relay": True,
                                "launch": "pi --model p/i "}
                    problems = d.refresh_key_case(tmux, key=key, value=value, global_=global_, sender=sender,
                                                  expect_refusal=refusal)
                    self.assertEqual(problems, [], (key, state, problems))
                    self.assertEqual(len(calls), 1)
                    argvs = run.argvs()
                    if global_:
                        self.assertTrue(run.suffixed(["show-environment", "-g"]), argvs)
                    # Both places are unset after every case, and the unset is recorded.
                    self.assertTrue(run.suffixed(["set-environment", "-t", d.DRILL_SESSION, "-u", key]), argvs)
                    self.assertTrue(run.suffixed(["set-environment", "-g", "-u", key]), argvs)
                    self.assertTrue(run.suffixed(["show-environment", "-t", d.DRILL_SESSION]), argvs)
                    self.assertTrue(run.suffixed(["show-environment", "-g"]), argvs)
                    self.assertEqual(len([argv for argv in argvs if argv[-2:] == ["-u", key]]), 2)
                    # Every mutation addressed the private server through -L, never -S.
                    self.assertTrue(all("-S" not in argv for argv in argvs))
            # A silent sender is a failed subcase, a non-refusing one is a failed refusal, and an unset that
            # still reports the key is a problem even when the refusal was right.
            run = Run(done(out=""), done(out="HOME=/d\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            problems = d.refresh_key_case(tmux, key=d.PI_HOME_KEYS[0], value="1", global_=False,
                                          sender=lambda: {"rc": 0, "output": "", "handoffs": 0, "offers": 0,
                                                          "relay": False, "launch": ""}, expect_refusal=True)
            self.assertTrue(any("refuse" in problem for problem in problems), problems)
            run = Run(done(out=d.PI_HOME_KEYS[0] + "=1\n"),
                      default=done(out=d.PI_HOME_KEYS[0] + "=1\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            problems = d.refresh_key_case(tmux, key=d.PI_HOME_KEYS[0], value="1", global_=False,
                                          sender=lambda: {"rc": 2, "output": d.PI_HOME_KEYS[0] + " anjir wrap "
                                                                  "anjir handover", "handoffs": 0, "offers": 0,
                                                          "relay": False, "launch": ""}, expect_refusal=True)
            self.assertTrue(any("still set" in problem for problem in problems), problems)

        with self.subTest(check="cleanup kills only named sessions and proves the socket absent"):
            run = Run(done(), done(), done(rc=1, err=f"no server running on {socket_path}\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            existing = {socket_path}
            unlinked = []

            def unlink(path):
                unlinked.append(path)
                existing.discard(path)

            problems, listed = d.tmux_cleanup(tmux, recorded_socket=socket_path, sessions=["pi-n1-a", "pi-n1-b"],
                                              exists=lambda path: path in existing, unlink=unlink)
            self.assertEqual(problems, [])
            self.assertEqual(listed.returncode, 1)
            self.assertIn(d.NO_SERVER + socket_path, listed.stderr)
            argvs = run.argvs()
            self.assertTrue(run.suffixed(["kill-session", "-t", "pi-n1-a"]), argvs)
            self.assertTrue(run.suffixed(["kill-session", "-t", "pi-n1-b"]), argvs)
            self.assertFalse(any("kill-server" in argv for argv in argvs), "kill-server is never used")
            self.assertEqual(unlinked, [socket_path])
            self.assertFalse(existing & {socket_path})
            with self.assertRaises(d.Blocked):
                d.safe_unlink_socket("/operator.sock", socket_path, socket_path)
            # A server that still answers blocks and nothing is unlinked.
            run = Run(done(), done(rc=0, out="pi-n1-a: 1 windows\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            problems, _listed = d.tmux_cleanup(tmux, recorded_socket=socket_path, sessions=["pi-n1-a"],
                                              exists=lambda path: True, unlink=unlinked.append)
            self.assertTrue(any("still answers" in problem for problem in problems), problems)
            # A missing socket file is recorded as absent and nothing is unlinked.
            run = Run(done(), done(rc=1, err=f"no server running on {socket_path}\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            unlinked = []
            problems, _listed = d.tmux_cleanup(tmux, recorded_socket=socket_path, sessions=["pi-n1-a"],
                                              exists=lambda path: False, unlink=unlinked.append)
            self.assertEqual(problems, [])
            self.assertEqual(unlinked, [])
            # The wrong non-answering message is not the recorded-socket proof.
            run = Run(done(), done(rc=1, err="no server running on /tmp/tmux-501/default\n"))
            tmux = d.Tmux(self.tmux, "pi-n1-drill", run=run)
            problems, _listed = d.tmux_cleanup(tmux, recorded_socket=socket_path, sessions=["pi-n1-a"],
                                              exists=lambda path: False, unlink=unlinked.append)
            self.assertTrue(any("no server running" in problem for problem in problems), problems)

        with self.subTest(check="the recorded drill runner is identity-checked before TERM"):
            killed = []
            times = iter([100.0, 100.0])
            states = iter([True, True, False, False])
            problems = d.stop_runner({"pid": 4321, "start": 10.0, "protocol": 1},
                                     alive=lambda pid: next(states), start=lambda pid: 10.2,
                                     same=lambda stored, live: abs(stored - live) <= 1.0,
                                     kill=lambda pid, sig: killed.append((pid, sig)),
                                     clock=lambda: next(times), sleep=lambda seconds: None)
            self.assertEqual(problems, [])
            self.assertEqual(killed, [(4321, signal.SIGTERM)])
            killed = []
            problems = d.stop_runner({"pid": 4321, "start": 10.0, "protocol": 1},
                                     alive=lambda pid: True, start=lambda pid: 99.0,
                                     same=lambda stored, live: False,
                                     kill=mock.Mock(side_effect=AssertionError("identity mismatch signalled")),
                                     clock=lambda: 100.0, sleep=lambda seconds: None)
            self.assertEqual(killed, [], "an identity mismatch never signals")
            self.assertTrue(any("identity" in problem or "refus" in problem for problem in problems), problems)
            killed = []
            tick = [100.0]

            def clock():
                return tick[0]

            def sleep(seconds):
                tick[0] += seconds

            problems = d.stop_runner({"pid": 7, "start": 1.0, "protocol": 1},
                                     alive=lambda pid: True, start=lambda pid: 1.0,
                                     same=lambda stored, live: True,
                                     kill=lambda pid, sig: killed.append((pid, sig)), clock=clock, sleep=sleep,
                                     limit=0.5)
            self.assertEqual(killed, [(7, signal.SIGTERM)])
            self.assertTrue(any("did not exit" in problem for problem in problems), problems)
            self.assertGreaterEqual(tick[0], 100.5)
            problems = d.stop_runner(None, alive=lambda pid: True)
            self.assertTrue(problems)

        # ---- the refresh case driver against a private-server double -------------------------------
        with self.subTest(case="B7 incomplete refresh harness cannot pass without PM ownership or gates"):
            evidence = self.live_evidence("refresh")
            fake, socket_path = self.refresh_harness(evidence)
            with mock.patch.object(d, "Tmux", lambda binary, name, **kwargs: fake), \
                    mock.patch.object(d, "observe_refresh_session", return_value={}), \
                    mock.patch.object(d, "seat_runner") as runner:
                runner.read_runner_record.return_value = None
                runner.default_endpoint.return_value = "/nonexistent/sock"
                rcode = d.case_refresh(self.setup, evidence)
            self.assertEqual(rcode, 1, (evidence.path / "result.md").read_text())
            self.assertEqual([item["id"] for item in evidence.records], list(d.REQUIRED_ASSERTIONS["refresh"]))
            self.assertFalse(next(item for item in evidence.records if item["id"] == "drill-runner-stopped")["ok"])
            # Every mutation addressed the private server and never the operator one.
            self.assertTrue(all(call[0] in {"display-message", "show-environment", "set-environment",
                                            "new-session", "send-keys", "kill-session", "ls", "capture-pane"}
                                for call in fake.calls))
            self.assertFalse(any("kill-server" in call for call in fake.calls))
            self.assertEqual(len([call for call in fake.calls if call[0] == "kill-session"]), 1)
        with self.subTest(case="refresh blocks when a set key is not refused"):
            evidence = self.live_evidence("refresh-bad")
            fake, _socket = self.refresh_harness(evidence, refuse_keys=False)
            with mock.patch.object(d, "Tmux", lambda binary, name, **kwargs: fake), \
                    mock.patch.object(d, "observe_refresh_session", return_value={}), \
                    mock.patch.object(d, "seat_runner") as runner:
                runner.read_runner_record.return_value = None
                runner.default_endpoint.return_value = "/nonexistent/sock"
                rcode = d.case_refresh(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["no-pi-home-keys"]["ok"])
            self.assertIn("missing observation", by_id["no-pi-home-keys"]["detail"])
        with self.subTest(case="refresh blocks when the private socket proof is wrong"):
            evidence = self.live_evidence("refresh-socket")
            fake, _socket = self.refresh_harness(evidence,
                                                socket=os.path.join(self.tmp.name, "operator.sock"))
            with mock.patch.object(d, "Tmux", lambda binary, name, **kwargs: fake), \
                    mock.patch.object(d, "observe_refresh_session", return_value={}), \
                    mock.patch.object(d, "seat_runner") as runner:
                runner.read_runner_record.return_value = None
                runner.default_endpoint.return_value = "/nonexistent/sock"
                rcode = d.case_refresh(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["private-socket"]["ok"])
            self.assertIn("private socket is", by_id["private-socket"]["detail"])
        with self.subTest(case="refresh blocks when the server still answers after cleanup"):
            evidence = self.live_evidence("refresh-answer")
            fake, _socket = self.refresh_harness(evidence, still_answers=True)
            with mock.patch.object(d, "Tmux", lambda binary, name, **kwargs: fake), \
                    mock.patch.object(d, "observe_refresh_session", return_value={}), \
                    mock.patch.object(d, "seat_runner") as runner:
                runner.read_runner_record.return_value = None
                runner.default_endpoint.return_value = "/nonexistent/sock"
                rcode = d.case_refresh(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["cleanup-ls-no-server"]["ok"])
        with self.subTest(case="refresh blocks when the relay log has no notice outcome"):
            evidence = self.live_evidence("refresh-notice")
            fake, _socket = self.refresh_harness(evidence, relay_lines=("2026-10-30T00:00:00Z window",))
            with mock.patch.object(d, "Tmux", lambda binary, name, **kwargs: fake), \
                    mock.patch.object(d, "observe_refresh_session", return_value={}), \
                    mock.patch.object(d, "seat_runner") as runner:
                runner.read_runner_record.return_value = None
                runner.default_endpoint.return_value = "/nonexistent/sock"
                rcode = d.case_refresh(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["ordered-gate-timestamps"]["ok"])

    # -------------------------------------------------------------------------------------------------
    # 4. Artifacts: executed seat row, normalized verdict/structured result, retained JSONL/stderr/row/result
    #    file, the four PF inputs, no stderr-as-JSONL, and complete cost metadata.
    # -------------------------------------------------------------------------------------------------
    def test_artifacts(self):
        with self.subTest(check="M10c missing or malformed transport observables cannot pass"):
            self.assertTrue(d.judge_transport({}))
            for mode in d.TRANSPORT_MODES:
                self.assertIn("transport-" + mode, d.judge_transport({mode: {"events": [], "requests": []}}))
        with self.subTest(check="B4 documented session toolResult is parsed"):
            entries = [{"type": "message", "message": {"role": "toolResult", "toolName": "anjir_health",
                "content": [{"type": "text", "text": "health"}], "isError": False}}]
            self.assertEqual(d.tool_events(entries), [{"toolName": "anjir_health", "result": entries[0]["message"]}])
        with self.subTest(check="B2 managed brief carries stored writable-root and invocation drops Pi home"):
            path = d.brief(self.setup, "stored-check", "Only test output.")
            self.assertEqual(Path(path).parent, Path(self.setup.project) / ".devrun/pi-n1/briefs")
            self.assertIn("writable-root: " + self.setup.project, Path(path).read_text())
            self.assertNotIn("PI_CODING_AGENT_DIR", d.managed_env(self.setup))
        with self.subTest(check="B2 real isolated git root has project identity and a HEAD"):
            from anjirlib.core import sessions, seat_sandbox
            evidence = self.live_evidence("git-project")
            d.prepare_managed_project(self.setup, evidence)
            self.assertEqual(seat_sandbox.git_root(self.setup.project), self.setup.project)
            self.assertTrue(sessions.project_id(self.setup.project))
            self.assertTrue(d.git_head(self.setup.project))
        with self.subTest(check="B8 observed verdict artifacts and row copies survive drill deletion"):
            evidence = self.live_evidence("retained-copies")
            ensure_db(self.setup.db)
            with mock.patch.object(d, "Recorder", lambda evidence=None, **kw: FakeManaged(self.setup.db,
                                    evidence=evidence)), mock.patch.object(d, "prepare_managed_project"), \
                    mock.patch.object(d, "git_head", return_value="af4d5ef"):
                observed = d.observe_managed_case(self.setup, evidence, "verdict", "End with OK")
            self.assertTrue(observed["row_retained"])
            self.assertTrue(Path(observed["retained_log"]).is_relative_to(evidence.path))
            self.assertEqual(Path(observed["retained_log"]).read_bytes(), MANAGED_LOG)
            self.assertTrue(Path(observed["row_path"]).is_file())
            self.assertEqual(d.judge_managed_case(observed, "verdict"), {})
            with self.subTest(check="M11 missing retained row copy fails independently of live row"):
                self.assertIn("verdict-row", d.judge_managed_case({**observed, "row_retained": False}, "verdict"))
        with self.subTest(check="Recorder forwards defaults, explicit overrides, argv and result exactly"):
            for attached in (False, True):
                for overrides in ({}, {"stdin": None, "capture_output": False, "text": False,
                                      "cwd": "/offline", "env": {"NAME": "value"}, "timeout": 7}):
                    evidence = mock.Mock() if attached else None
                    returned = object()
                    run = mock.Mock(return_value=returned)
                    recorder = d.Recorder(evidence, run=run)
                    self.assertIs(recorder([Path("/offline/program"), 17], **overrides), returned)
                    expected = {"stdin": subprocess.DEVNULL, "capture_output": True, "text": True}
                    expected.update(overrides)
                    run.assert_called_once_with(["/offline/program", "17"], **expected)
                    if attached:
                        evidence.command.assert_called_once_with({"argv": ["/offline/program", "17"]})

        with self.subTest(check="Evidence exact new files, append bytes, records and success/failure reports"):
            evidence = d.Evidence(os.path.join(self.tmp.name, "nested", "evidence"))
            self.assertIsNone(evidence.case)
            self.assertEqual(evidence.records, [])
            with mock.patch.object(d, "write_json", wraps=d.write_json) as writer, \
                    mock.patch.object(Path, "write_text", autospec=True, side_effect=Path.write_text) as text_writer:
                evidence.prepare()
                self.assertEqual(writer.call_args_list, [
                    mock.call(evidence.path / "assertions.json", {"case": None, "assertions": []}),
                    mock.call(evidence.path / "environment-names.json", {"names": []})])
                self.assertTrue(all(call.kwargs.get("encoding") == "utf-8" for call in text_writer.call_args_list))
            with mock.patch.object(d, "write_json", wraps=d.write_json) as writer:
                evidence.environment({"Z": "secret", "A": "secret"})
                writer.assert_called_once_with(evidence.path / "environment-names.json", {"names": ["A", "Z"]})
            d.write_json(evidence.path / "environment-names.json", {"names": []})
            self.assertEqual(sorted(p.name for p in evidence.path.iterdir()), sorted(d.Evidence.FILES))
            self.assertEqual((evidence.path / "assertions.json").read_bytes(),
                             b'{\n  "assertions": [],\n  "case": null\n}\n')
            self.assertEqual((evidence.path / "environment-names.json").read_bytes(),
                             b'{\n  "names": []\n}\n')
            with self.assertRaises(d.SetupError) as caught:
                evidence.prepare()
            self.assertEqual(str(caught.exception), f"evidence directory {evidence.path} already exists; "
                             "every invocation needs a new one")
            for filename in ("stdout.log", "stderr.log", "commands.jsonl"):
                (evidence.path / filename).unlink()
            with mock.patch("builtins.open", wraps=open) as opened:
                evidence.stdout("héllo\n")
                evidence.stdout("second\n")
                evidence.stderr("échec\n")
                evidence.stderr("diagnostic\n")
                evidence.command({"z": 1, "a": "x"})
                evidence.command({"argv": ["/offline"]})
                self.assertEqual(opened.call_args_list, [mock.call(evidence.path / name, "a", encoding="utf-8")
                    for name in ("stdout.log", "stdout.log", "stderr.log", "stderr.log", "commands.jsonl", "commands.jsonl")])
            self.assertEqual((evidence.path / "stdout.log").read_bytes(), "héllo\nsecond\n".encode())
            self.assertEqual((evidence.path / "stderr.log").read_bytes(), "échec\ndiagnostic\n".encode())
            self.assertEqual((evidence.path / "commands.jsonl").read_bytes(),
                             b'{"a": "x", "z": 1}\n{"argv": ["/offline"]}\n')
            evidence.record("pass", 1)
            evidence.record("fail", 0, "  first\n second  ")
            evidence.record("falsey", False, None)
            evidence.record("long", True, "x" * 401)
            self.assertEqual(evidence.records, [
                {"id": "pass", "ok": True, "detail": ""},
                {"id": "fail", "ok": False, "detail": "first second"},
                {"id": "falsey", "ok": False, "detail": ""},
                {"id": "long", "ok": True, "detail": "x" * 400}])
            for ok, problems, ending in ((True, [], "\nOK\n"),
                    (False, [" bad\n observation ", "second"],
                     "\n## problems\n\n- bad observation\n- second\n\nblocked: bad observation ; second\n")):
                for name in ("assertions.json", "result.md"):
                    (evidence.path / name).unlink()
                with mock.patch.object(Path, "write_text", autospec=True, side_effect=Path.write_text) as writer:
                    self.assertEqual(evidence.finish("offline", ok, problems), 0 if ok else 1)
                    self.assertTrue(all(call.kwargs.get("encoding") == "utf-8" for call in writer.call_args_list))
                self.assertEqual(evidence.case, "offline")
                self.assertEqual(json.loads((evidence.path / "assertions.json").read_text()),
                                 {"case": "offline", "assertions": evidence.records})
                expected = ("# PI-N1 live driver: offline\n\n- ok `pass`\n- FAILED `fail` first second\n"
                            "- FAILED `falsey`\n- ok `long` " + "x" * 400 + "\n" + ending)
                self.assertEqual((evidence.path / "result.md").read_text(), expected)
            self.assertEqual(sorted(p.name for p in evidence.path.iterdir()), sorted(d.Evidence.FILES))
        log = os.path.join(self.paths["project"], "run.log")
        raw = ('{"type": "message_end", "message": {"role": "assistant", "stopReason": "stop", '
               '"content": [{"type": "text", "text": "done\\n\\nOK"}]}}\n'
               '{"type": "agent_settled", "aborted": false}\n').encode("utf-8")
        command = ["/usr/bin/anjir", "seat-run", "--slice=pi-n1", "--phase=develop", "--seat=developer",
                   "--model=" + d.MODEL, "--brief=/d/brief.md", "--head=af4d5ef", "--estimate=0pct",
                   "--basis=first-of-kind", "--", "/opt/pi/bin/pi", "-p", "--mode", "json", "--model", d.MODEL]
        row = {"id": "r-1", "kind": "seat", "verdict": "ok", "verdict_line": "OK", "exit_code": 0,
               "ended_at": 1.0, "command": command, "log": log}

        def observation(**over):
            base = {"exit": 0, "row": dict(row), "expected_verdict": "ok", "structured": None,
                    "log_path": log, "log_bytes": raw, "raw_stdout": raw, "log_retained": True,
                    "stderr_path": log + ".stderr", "stderr_bytes": b"note\n", "stderr_retained": True,
                    "result_path": os.path.join(self.paths["project"], "result.json"),
                    "result_supplied": False, "result_retained": False, "command": list(command)}
            base.update(over)
            return base

        # Exact diagnostics matter: record_case treats a falsey diagnostic as a pass.
        for case in ("verdict", "seat-result"):
            prefix = "verdict" if case == "verdict" else "result"
            valid = observation(structured={"ok": True, "api_version": 1})
            bad_rows = [
                ({"exit": 3}, {"managed-exit-zero": "the managed child exited 3, not 0"}),
                ({"row": None}, {prefix + "-row": "no executed seat_runs row was stored for this run"}),
                ({"row": dict(row, kind="refusal")}, {prefix + "-row":
                    "the stored row kind is 'refusal'; only an executed 'seat' row is a managed run "
                    "(a PF 'refusal' row never counts)"}),
                ({"command": []}, {prefix + "-row":
                    "the recorded command is missing PF input " + ", ".join(d.PF_FLAGS)}),
                ({"row": None, "command": None}, {prefix + "-row":
                    "no executed seat_runs row was stored for this run; the recorded command is missing PF input "
                    + ", ".join(d.PF_FLAGS)}),
                ({"log_retained": False}, {prefix + "-jsonl":
                    f"the evaluated JSONL log {log!r} was not retained"}),
                ({"log_bytes": b"different"}, {prefix + "-jsonl":
                    "the retained log is not the child's raw stdout bytes (stderr must never be merged)"}),
                ({"log_bytes": b"bad\n", "raw_stdout": b"bad\n"}, {prefix + "-jsonl":
                    "the retained log is not LF-framed JSON objects"}),
                ({"row": dict(row, log="other")}, {prefix + "-jsonl":
                    f"the retained log {log!r} is not the row's log 'other'"}),
                ({"stderr_retained": False}, {prefix + "-stderr":
                    f"the separate stderr artifact {log + '.stderr'!r} was not retained"}),
                ({"stderr_path": "other"}, {prefix + "-stderr":
                    "stderr is not its own `<log>.stderr` artifact"}),
                ({"log_path": None, "row": dict(row, log=None), "stderr_path": ".stderr"}, {}),
                ({"log_bytes": b"", "raw_stdout": b""}, {}),
            ]
            if case == "verdict":
                bad_rows += [
                    ({"row": dict(row, verdict="invalid")}, {"verdict-normalized":
                        "stored verdict 'invalid' is outside the closed verdict set"}),
                    ({"row": dict(row, verdict="blocking")}, {"verdict-normalized":
                        "stored verdict 'blocking' is not what the final text 'ok' dictates"}),
                ]
            else:
                bad_rows += [
                    ({"row": dict(row, verdict="none")}, {"result-row":
                        "stored verdict 'none' is not settled ok/blocking/blocked"}),
                    ({"structured": None}, {"structured-result": "the child emitted no structured JSON result"}),
                    ({"result_supplied": True, "result_retained": False}, {"result-file":
                        "the supplied result file was not retained in the evidence"}),
                    ({"result_supplied": True, "result_retained": True, "result_path": ""}, {"result-file":
                        "the supplied result file was not retained in the evidence"}),
                    ({"result_supplied": True, "result_retained": True}, {}),
                ]
                for envelope in ({"ok": False, "api_version": 1}, {"ok": 1, "api_version": 1},
                                 {"ok": True, "api_version": 2}, {"detail": "x" * 150}):
                    bad_rows.append(({"structured": envelope}, {"structured-result":
                        "the structured result is not a success envelope: " + str(envelope)[:120]}))
            for changes, expected in bad_rows:
                with self.subTest(case=case, exact_managed=changes):
                    self.assertEqual(d.managed_problems(dict(valid, **changes), case), expected)
                    if expected:
                        evidence = d.Evidence(os.path.join(self.tmp.name, "unused"))
                        d.record_case(evidence, case, expected)
                        self.assertFalse(d.judge(case, evidence.records)[0])

        with self.subTest(case="verdict passes only with the executed row and the retained artifacts"):
            problems = d.managed_problems(observation(), case="verdict")
            self.assertEqual(problems, {})
        with self.subTest(case="a refusal row is never a managed run"):
            problems = d.managed_problems(observation(row=dict(row, kind="refusal", verdict="blocked")),
                                          case="verdict")
            self.assertIn("verdict-row", problems)
            self.assertIn("refusal", problems["verdict-row"])
        with self.subTest(case="missing row, nonzero exit, unnormalized or unexpected verdict"):
            problems = d.managed_problems(observation(row=None), case="verdict")
            self.assertIn("verdict-row", problems)
            problems = d.managed_problems(observation(exit=3), case="verdict")
            self.assertIn("managed-exit-zero", problems)
            problems = d.managed_problems(observation(row=dict(row, verdict="OK")), case="verdict")
            self.assertIn("verdict-normalized", problems)
            problems = d.managed_problems(observation(row=dict(row, verdict="fine")), case="verdict")
            self.assertIn("verdict-normalized", problems)
            problems = d.managed_problems(observation(row=dict(row, verdict="blocking"),
                                                      expected_verdict="ok"), case="verdict")
            self.assertIn("verdict-normalized", problems)
        with self.subTest(case="the retained log is the child's raw stdout JSONL"):
            problems = d.managed_problems(observation(log_retained=False), case="verdict")
            self.assertIn("verdict-jsonl", problems)
            problems = d.managed_problems(observation(log_bytes=b"not json\n"), case="verdict")
            self.assertIn("verdict-jsonl", problems)
            problems = d.managed_problems(observation(log_bytes=raw + b"note: a diagnostic\n"), case="verdict")
            self.assertIn("verdict-jsonl", problems,
                          "stderr merged into the evaluated log is not the child's raw stdout")
            problems = d.managed_problems(observation(raw_stdout=raw + b"x"), case="verdict")
            self.assertIn("verdict-jsonl", problems)
        with self.subTest(case="stderr is its own artifact"):
            problems = d.managed_problems(observation(stderr_retained=False), case="verdict")
            self.assertIn("verdict-stderr", problems)
            problems = d.managed_problems(observation(stderr_path=log), case="verdict")
            self.assertIn("verdict-stderr", problems)
            problems = d.managed_problems(observation(stderr_path=log + ".txt"), case="verdict")
            self.assertIn("verdict-stderr", problems)
        with self.subTest(case="the four PF inputs are in the recorded command"):
            for flag in d.PF_FLAGS:
                shortened = [part for part in command if not str(part).startswith(flag)]
                problems = d.managed_problems(observation(command=shortened), case="verdict")
                self.assertIn("verdict-row", problems)
                self.assertIn(flag, problems["verdict-row"])
        with self.subTest(case="seat-result needs the structured result and its artifacts"):
            problems = d.managed_problems(observation(structured={"ok": True, "api_version": 1}),
                                          case="seat-result")
            self.assertEqual(problems, {})
            problems = d.managed_problems(observation(structured=None), case="seat-result")
            self.assertIn("structured-result", problems)
            problems = d.managed_problems(observation(structured={"ok": True}), case="seat-result")
            self.assertIn("structured-result", problems)
            problems = d.managed_problems(observation(row=dict(row, verdict="none"), structured={"ok": True}),
                                          case="seat-result")
            self.assertIn("result-row", problems)
            problems = d.managed_problems(observation(structured={"ok": True}, result_supplied=True,
                                                      result_retained=False), case="seat-result")
            self.assertIn("result-file", problems)
            problems = d.managed_problems(observation(structured={"ok": True}, result_supplied=True,
                                                      result_retained=True, result_path=None),
                                          case="seat-result")
            self.assertIn("result-file", problems)
        with self.subTest(case="cost metadata is complete, or measurement is blocked"):
            usage = {"input": 10, "output": 2, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 12,
                     "cost": {"total": 0.01}}
            roots = [self.paths["home"], self.paths["project"]]
            good = {"harness": "pi", "build": "1.4.0", "account": "A", "model": d.COST_PI_MODEL,
                    "provider": "openai", "prompt": "Reply with the single word READY. Do not call tools.",
                    "cwd": self.paths["project"], "revision": "af4d5ef", "loadout": "deferred tools",
                    "context_policy": "same prompt", "command": ["/opt/pi/bin/pi"], "requests": 1,
                    "wall_s": 1.5, "activations": [], "raw_paths": [log], "roots": roots,
                    "usage_total": dict(usage), "evidence_root": str(self.evidence.path), "flags_verified": True,
                    "operator_home": OPERATOR_HOME}
            self.assertEqual(d.cost_problems(good), {})
            for value in (True, False, 0, -1, 1.5, "1", None):
                with self.subTest(cost_requests=value):
                    self.assertEqual(d.cost_problems(dict(good, requests=value)), {
                        "cost-metadata": "cost metadata is incomplete: requests"})
            for field in d.COST_FIELDS:
                with self.subTest(cost_missing_exact=field):
                    self.assertEqual(d.cost_problems(dict(good, **{field: None}))["cost-metadata"],
                                     "cost metadata is incomplete: " + field)
            for changes, expected in (
                ({"prompt": "", "build": ""}, {"cost-metadata": "cost metadata is incomplete: build, prompt"}),
                ({"usage_total": None}, {"cost-usage": "no raw provider usage was retained"}),
                ({"usage": dict(usage), "usage_total": None},
                 {"cost-usage": "no raw provider usage was retained"}),
                ({"usage_total": {}}, {"cost-usage": "raw provider usage lacks " + ", ".join(d.REQUIRED_USAGE_FIELDS["pi"])}),
                ({"roots": []}, {"cost-metadata": "cost metadata is incomplete: roots",
                                  "cost-roots": "no driver-created HOME/agent/project roots were recorded"}),
                ({"roots": [good["operator_home"]]}, {"cost-roots": "a recorded cost root is inside the operator home"}),
                ({"roots": ["relative"]}, {"cost-roots": "a recorded cost root is inside the operator home"}),
                ({"flags_verified": False}, {"cost-metadata":
                    "cost metadata is incomplete: flags_verified; the documented output flags were not verified before measurement"}),
                ({"requests": 0, "flags_verified": False}, {"cost-metadata":
                    "cost metadata is incomplete: requests, flags_verified; the documented output flags were not verified before measurement"}),
                ({"requests": 2, "activations": ["tool"]}, {}),
                ({"prompt": d.COST_PI_WORKFLOW, "activations": ["anjir_health", "tool_search"]},
                 {"cost-activations": "the pi workflow did not activate tool_search then anjir_health in that order"}),
                ({"prompt": d.COST_PI_WORKFLOW, "activations": ["tool_search", "anjir_health"]}, {}),
                ({"harness": "claude", "prompt": d.COST_CLAUDE_WORKFLOW,
                  "usage_total": {"input_tokens": 5, "output_tokens": 1, "cache_read_input_tokens": 0,
                                  "cache_creation_input_tokens": 0}, "tool_commands": ["echo hi"]},
                 {"cost-activations": "the claude workflow made no Bash call containing `anjir operation`"}),
            ):
                with self.subTest(cost_exact=changes):
                    self.assertEqual(d.cost_problems(dict(good, **changes)), expected)
            for field in d.COST_FIELDS:
                broken = dict(good)
                broken[field] = "" if field != "requests" else 0
                problems = d.cost_problems(broken)
                self.assertIn("cost-metadata", problems, field)
            for missing in ("usage", "input", "output", "cacheRead", "cacheWrite"):
                broken = dict(good)
                if missing == "usage":
                    broken["usage_total"] = None
                else:
                    broken["usage_total"] = {key: value for key, value in usage.items() if key != missing}
                problems = d.cost_problems(broken)
                self.assertIn("cost-usage", problems, missing)
            self.assertNotIn("cost-usage", d.cost_problems(dict(good, usage_total={
                "input": 1, "output": 1, "cacheRead": 0, "cacheWrite": 0})))
            self.assertIn("cost-usage", d.cost_problems(dict(good, usage_total={
                "input": 1, "output": 1, "cacheRead": 0, "cacheWrite": 0, "totalTokens": "12"})))
            problems = d.cost_problems(dict(good, roots=[], operator_home=self.tmp.name))
            self.assertIn("cost-roots", problems)
            problems = d.cost_problems(dict(good, roots=[OPERATOR_HOME + "/.pi/agent"], operator_home=OPERATOR_HOME))
            self.assertIn("cost-roots", problems)
            problems = d.cost_problems(dict(good, harness="claude", model=d.COST_CLAUDE_MODEL,
                                            flags_verified=False))
            self.assertIn("cost-metadata", problems)
        with self.subTest(case="environment-names.json holds names, never values"):
            evidence = d.Evidence(os.path.join(self.tmp.name, "ev-env"))
            evidence.prepare()
            env = d.build_child_env(self.setup, extra={"SECRET_TOKEN": "super-secret"})
            evidence.environment(env)
            text = (evidence.path / "environment-names.json").read_text()
            self.assertNotIn("super-secret", text)
            self.assertIn("SECRET_TOKEN", text)
            names = json.loads(text)["names"]
            self.assertEqual(names, sorted(env))

        # ---- managed and cost cases driven offline -------------------------------------------------
        with self.subTest(case="verdict drives one managed run per ending"):
            evidence = self.live_evidence("verdict")
            ensure_db(self.setup.db)
            seen, outcomes = [], iter(("ok", "blocking", "blocked"))

            def recorder_factory(_evidence, **_kwargs):
                verdict = next(outcomes)
                seen.append(verdict)
                return FakeManaged(self.setup.db, verdict=verdict, evidence=evidence)

            with mock.patch.object(d, "Recorder", recorder_factory), \
                    mock.patch.object(d, "git_head", return_value="af4d5ef"):
                rcode = d.case_verdict(self.setup, evidence)
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            self.assertEqual(seen, ["ok", "blocking", "blocked"])
            commands = [json.loads(line)["argv"] for line in
                        (evidence.path / "commands.jsonl").read_text().splitlines() if line.strip()]
            self.assertEqual(len(commands), 3)
            self.assertTrue(all("--head=af4d5ef" in argv for argv in commands))
            self.assertTrue(all("--exclude-tools" in argv and "--estimate=0pct" in argv
                                and any(part.startswith("--brief=") for part in argv) for argv in commands))
            self.assertIn("--basis=first-of-kind", commands[0])
            self.assertTrue(any(part.startswith("--basis=r-") for part in commands[1]))
            self.assertTrue(any(part.startswith("--basis=r-") for part in commands[2]))
            self.assertEqual(commands[0][commands[0].index("--") + 1:], [
                self.pi, "-p", "--mode", "json", "--model", d.MODEL, "--exclude-tools", "mcp__*"])
        with self.subTest(case="verdict blocks when the stored verdict is not the text's"):
            evidence = self.live_evidence("verdict-bad")
            ensure_db(self.setup.db)
            with mock.patch.object(d, "Recorder", lambda _evidence, **kwargs: FakeManaged(self.setup.db, verdict="none", evidence=evidence)), \
                    mock.patch.object(d, "git_head", return_value="af4d5ef"):
                rcode = d.case_verdict(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["verdict-normalized"]["ok"])
            self.assertIn("is not what the final text", by_id["verdict-normalized"]["detail"])
        with self.subTest(case="verdict blocks on a PF refusal row"):
            evidence = self.live_evidence("verdict-refusal")
            ensure_db(self.setup.db)
            with mock.patch.object(d, "Recorder",
                                   lambda _evidence, **kwargs: FakeManaged(self.setup.db, kind="refusal",
                                                                         verdict="blocked")), \
                    mock.patch.object(d, "git_head", return_value="af4d5ef"):
                with self.assertRaises(d.Blocked) as caught:
                    d.case_verdict(self.setup, evidence)
            self.assertIn("kind='refusal'", str(caught.exception))
        with self.subTest(case="verdict blocks when no row is stored"):
            evidence = self.live_evidence("verdict-norow")
            ensure_db(self.setup.db)

            def no_row(argv, **kwargs):
                log = next(part.split("=", 1)[1] for part in argv if str(part).startswith("--log="))
                Path(log).parent.mkdir(parents=True, exist_ok=True)
                Path(log).write_bytes(MANAGED_LOG)
                Path(log + ".stderr").write_bytes(b"")
                return done()

            with mock.patch.object(d, "Recorder", lambda evidence=None, run=None: no_row), \
                    mock.patch.object(d, "git_head", return_value="af4d5ef"):
                rcode = d.case_verdict(self.setup, evidence)
            self.assertEqual(rcode, 1)
            self.assertIn("no executed seat_runs row", (evidence.path / "result.md").read_text())
        with self.subTest(case="seat-result needs the structured result and the result file"):
            evidence = self.live_evidence("seat-result")
            ensure_db(self.setup.db)
            with mock.patch.object(d, "Recorder", lambda _evidence, **kwargs: FakeManaged(self.setup.db, evidence=evidence)), \
                    mock.patch.object(d, "git_head", return_value="af4d5ef"):
                rcode = d.case_seat_result(self.setup, evidence)
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            self.assertTrue(os.path.exists(os.path.join(self.setup.project, "results", "result.json")))
            command = json.loads((evidence.path / "commands.jsonl").read_text().splitlines()[0])["argv"]
            self.assertEqual(command[command.index("--result-root") + 1], os.path.join(self.setup.project, "results"))
        with self.subTest(case="seat-result blocks without the result file"):
            evidence = self.live_evidence("seat-result-bad")
            ensure_db(self.setup.db)
            leftover = os.path.join(self.setup.project, "results", "result.json")
            if os.path.exists(leftover):
                os.unlink(leftover)
            with mock.patch.object(d, "Recorder",
                                   lambda _evidence, **kwargs: FakeManaged(self.setup.db, write_result=False,
                                                          evidence=evidence)), \
                    mock.patch.object(d, "git_head", return_value="af4d5ef"):
                rcode = d.case_seat_result(self.setup, evidence)
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["result-file"]["ok"])
        for mode in d.COSTS:
            with self.subTest(cost_home_isolation=mode):
                evidence = self.live_evidence("cost-home-" + mode)
                # An isolated, credential-free child refuses auth and emits no usage.
                # Never inspect operator credentials or launch a real provider.
                pty = mock.Mock(return_value=("authentication unavailable\n", 1))
                recorder = mock.Mock(return_value=done(rc=1, err="authentication unavailable\n"))
                with mock.patch.object(d, "run_pty", pty), \
                        mock.patch.object(d, "Recorder", return_value=recorder) as factory, \
                        mock.patch.object(d.shutil, "which", side_effect=lambda name, **_kwargs: {
                            "claude": "/opt/claude/bin/claude", "node": "/opt/node/bin/node"}.get(name)), \
                        mock.patch.object(d, "session_files", return_value=[]), \
                        mock.patch.object(evidence, "environment", wraps=evidence.environment) as environment:
                    expected_environment = d.build_child_env(self.setup, drill_home=True)
                    self.assertEqual(d.cost_run(self.setup, evidence, mode), 1)
                launch = pty if mode.startswith("pi") else recorder
                other = recorder if mode.startswith("pi") else pty
                launch.assert_called_once()
                other.assert_not_called()
                prompt = (d.COST_FIRST_PROMPT if mode.endswith("first") else
                          d.COST_PI_WORKFLOW if mode.startswith("pi") else d.COST_CLAUDE_WORKFLOW)
                expected_env = dict(expected_environment)
                expected_env["PATH"] = str(evidence.path / "shim") + os.pathsep + expected_env["PATH"]
                if mode.startswith("pi"):
                    expected_env["PI_N1_PROBE_OUT"] = str(evidence.path / "registered-tools.json")
                    expected_env["PI_N1_PROBE_EVENTS"] = str(evidence.path / "probe-events.jsonl")
                    self.assertEqual(launch.call_args.args[0], d.pi_argv(self.setup,
                        str(evidence.path / "probe.ts"), prompt=prompt, model=d.COST_PI_MODEL))
                    self.assertEqual(launch.call_args.kwargs,
                                     {"env": expected_env, "cwd": self.setup.project, "deadline": 900.0,
                                      "agent_end": str(evidence.path / "probe-events.jsonl")})
                    factory.assert_not_called()
                else:
                    factory.assert_called_once_with(evidence)
                    launch.assert_called_once_with(["/opt/claude/bin/claude", "-p", "--model", d.COST_CLAUDE_MODEL,
                        "--output-format", "stream-json", "--verbose", "--no-session-persistence",
                        "--strict-mcp-config", "--setting-sources", "project",
                        "--allowedTools", "Bash(anjir operation:*)", "--", prompt], cwd=self.setup.project,
                        env=mock.ANY, timeout=1200)
                child_env = launch.call_args.kwargs["env"]
                if mode.startswith("pi"):
                    self.assertEqual(child_env["HOME"], self.setup.home)
                    self.assertNotEqual(child_env["HOME"], self.setup.operator_home)
                    for key, value in (("ANJIR_DB", self.setup.db), ("ANJIR_PI_HOME", self.setup.pi_home),
                                       ("PI_CODING_AGENT_DIR", self.setup.agent_dir)):
                        self.assertEqual(child_env[key], value)
                else:
                    self.assertEqual(child_env["HOME"], self.setup.operator_home)
                    shim, _, rest = child_env["PATH"].partition(os.pathsep)
                    self.assertTrue(shim.startswith(str(evidence.path)), shim)  # branch anjir first
                    self.assertEqual(rest, os.environ.get("PATH", ""))
                environment.assert_called_once_with(expected_environment)
                metadata = json.loads((evidence.path / "cost.json").read_text())
                self.assertIsNone(metadata["usage_total"])
                self.assertEqual(metadata["requests"], 0)
                self.assertEqual(metadata["roots"], [self.setup.home, self.setup.project])
                self.assertEqual(metadata["home"], self.setup.home if mode.startswith("pi")
                                 else self.setup.operator_home)
                self.assertEqual(evidence.case, "cost-" + mode)
                self.assertTrue((evidence.path / "result.md").read_text().splitlines()[-1].startswith("blocked: "))
                self.assertIn("cost-usage", {item["id"] for item in evidence.records if not item["ok"]})
        with self.subTest(case="cost pi retains raw usage and the isolated roots"):
            evidence = self.live_evidence("cost-pi")
            fake = FakePty([("READY", [{"name": "anjir_health", "exposure": "deferred"}],
                             [measured_model_change(d.COST_PI_MODEL),
                              measured_assistant(d.COST_PI_MODEL, 10, 2, 0, "toolUse"),
                              measured_tool_result("tool_search")])])
            with mock.patch.object(d, "run_pty", fake):
                rcode = d.cost_run(self.setup, evidence, "pi-first")
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            metadata = json.loads((evidence.path / "cost.json").read_text())
            self.assertEqual(metadata["model"], d.COST_PI_MODEL)
            self.assertEqual(metadata["requests"], 1)
            self.assertEqual(metadata["activations"], ["tool_search"])
            self.assertEqual(metadata["usage_total"]["totalTokens"], 12)
            self.assertEqual(metadata["usage_last_request"]["totalTokens"], 12)
            self.assertEqual(len(metadata["usage_per_request"]), 1)
            self.assertEqual(metadata["usage_source"], d.USAGE_SOURCE["pi"])
            self.assertNotIn("usage", metadata)
            self.assertEqual(fake.calls[0]["env"]["PI_N1_PROBE_EVENTS"],
                             str(evidence.path / "probe-events.jsonl"))
            self.assertEqual(metadata["prompt"], d.COST_FIRST_PROMPT)
            self.assertEqual(fake.calls[0]["argv"][fake.calls[0]["argv"].index("--model") + 1],
                             d.COST_PI_MODEL)
            self.assertNotIn(d.MODEL, fake.calls[0]["argv"])
            self.assertEqual(fake.calls[0]["deadline"], 900.0)
        with self.subTest(case="cost pi sums every request and judges only the fresh session files"):
            evidence = self.live_evidence("cost-pi-fresh")
            # The model proof turn (terra) already left a session in the same agent dir.
            proof = write_session(self.setup.agent_dir, [
                measured_model_change(d.MODEL), measured_assistant(d.MODEL, 1383, 5, 0, "stop")])
            fake = FakePty([("done", [{"name": "anjir_health", "exposure": "deferred"}], [
                measured_model_change(d.COST_PI_MODEL),
                measured_assistant(d.COST_PI_MODEL, 1518, 27, 0, "toolUse"),
                measured_tool_result("tool_search"),
                measured_assistant(d.COST_PI_MODEL, 1787, 16, 0, "toolUse"),
                measured_tool_result("anjir_health"),
                measured_assistant(d.COST_PI_MODEL, 424, 39, 1408, "stop")])])
            with mock.patch.object(d, "run_pty", fake):
                rcode = d.cost_run(self.setup, evidence, "pi-workflow")
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            metadata = json.loads((evidence.path / "cost.json").read_text())
            self.assertEqual(metadata["model"], d.COST_PI_MODEL)
            self.assertEqual(metadata["requests"], 3)
            self.assertEqual(metadata["activations"], ["tool_search", "anjir_health"])
            self.assertEqual(len(metadata["raw_paths"]), 1)
            self.assertNotIn(proof, metadata["raw_paths"])
            self.assertNotIn(d.MODEL.split("/", 1)[1], Path(metadata["raw_paths"][0]).read_text())
            self.assertEqual([item["totalTokens"] for item in metadata["usage_per_request"]],
                             [1545, 1803, 1871])
            self.assertEqual(metadata["usage_last_request"]["totalTokens"], 1871)
            total = metadata["usage_total"]
            self.assertEqual((total["input"], total["output"], total["cacheRead"], total["cacheWrite"],
                              total["totalTokens"]), (3729, 82, 1408, 0, 5219))
            self.assertAlmostEqual(total["cost"]["total"],
                                   sum(item["cost"]["total"] for item in metadata["usage_per_request"]))
        with self.subTest(case="cost pi reads the model from the session, never the constant"):
            evidence = self.live_evidence("cost-pi-model")
            fake = FakePty([("READY", [{"name": "anjir_health", "exposure": "deferred"}],
                             [measured_model_change(d.MODEL), measured_assistant(d.MODEL, 10, 2, 0, "stop")])])
            with mock.patch.object(d, "run_pty", fake):
                d.cost_run(self.setup, evidence, "pi-first")
            self.assertEqual(json.loads((evidence.path / "cost.json").read_text())["model"], d.MODEL)
            evidence = self.live_evidence("cost-pi-no-model")
            fake = FakePty([("READY", [{"name": "anjir_health", "exposure": "deferred"}],
                             [{"type": "message", "message": {"role": "assistant", "usage": {
                                 "input": 1, "output": 1, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 2}}}])])
            with mock.patch.object(d, "run_pty", fake):
                self.assertEqual(d.cost_run(self.setup, evidence, "pi-first"), 1)
            self.assertIsNone(json.loads((evidence.path / "cost.json").read_text())["model"])
            self.assertIn("cost-metadata", {item["id"] for item in evidence.records if not item["ok"]})
        with self.subTest(case="cost claude blocks when the documented flags are unsupported"):
            evidence = self.live_evidence("cost-claude")
            with mock.patch.object(d, "Recorder", lambda evidence=None, run=None:
                                   (lambda argv, **kwargs: done(rc=1, out="", err="unknown flag"))), \
                    mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"):
                rcode = d.cost_run(self.setup, evidence, "claude-first")
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["cost-metadata"]["ok"])
            self.assertIn("output flags", by_id["cost-metadata"]["detail"])
            self.assertFalse(by_id["cost-usage"]["ok"])
        with self.subTest(case="cost claude needs the operator PATH to find its executable"):
            evidence = self.live_evidence("cost-claude-missing")
            with mock.patch.object(d.shutil, "which", return_value=None):
                with self.assertRaises(d.Blocked):
                    d.cost_run(self.setup, evidence, "claude-first")
        with self.subTest(case="cost claude keeps the raw stream usage"):
            evidence = self.live_evidence("cost-claude-ok")
            stream = "\n".join(json.dumps(row) for row in (
                {"type": "assistant", "message": {"id": "msg_1", "role": "assistant", "content": [],
                                                     "usage": {"input_tokens": 4, "output_tokens": 0}}},
                {"type": "result", "usage": {"input_tokens": 5, "output_tokens": 1,
                                              "cache_read_input_tokens": 0,
                                              "cache_creation_input_tokens": 0}}))
            with mock.patch.object(d, "Recorder", lambda evidence=None, run=None:
                                   (lambda argv, **kwargs: done(out=stream + "\n"))), \
                    mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"):
                rcode = d.cost_run(self.setup, evidence, "claude-first")
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            metadata = json.loads((evidence.path / "cost.json").read_text())
            self.assertEqual(metadata["requests"], 1)
            self.assertEqual(metadata["usage_total"]["input_tokens"], 5)
            self.assertNotIn("usage_last_request", metadata)
            self.assertEqual(metadata["usage_source"], d.USAGE_SOURCE["claude"])
            self.assertEqual(metadata["prompt"], d.COST_FIRST_PROMPT)
            self.assertEqual(metadata["model"], d.COST_CLAUDE_MODEL)
        with self.subTest(case="cost claude workflow fails with no Bash call containing anjir operation"):
            evidence = self.live_evidence("cost-claude-workflow-no-call")
            stream = json.dumps({"type": "result", "usage": {"input_tokens": 5, "output_tokens": 1,
                                                                 "cache_read_input_tokens": 0,
                                                                 "cache_creation_input_tokens": 0}})
            with mock.patch.object(d, "Recorder", lambda evidence=None, run=None:
                                   (lambda argv, **kwargs: done(out=stream + "\n"))), \
                    mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"):
                rcode = d.cost_run(self.setup, evidence, "claude-workflow")
            self.assertEqual(rcode, 1)
            by_id = {item["id"]: item for item in evidence.records}
            self.assertFalse(by_id["cost-activations"]["ok"])
        with self.subTest(case="cost claude workflow records the Bash activation"):
            evidence = self.live_evidence("cost-claude-workflow-ok")
            stream = "\n".join(json.dumps(row) for row in (
                {"type": "assistant", "message": {"id": "msg_1", "role": "assistant", "content": [
                    {"type": "tool_use", "id": "toolu_1", "name": "Bash", "input": {
                        "command": "printf '{}' | anjir operation --request -"}}]}},
                {"type": "user", "message": {"role": "user", "content": [
                    {"type": "tool_result", "tool_use_id": "toolu_1", "is_error": False}]}},
                {"type": "result", "usage": {"input_tokens": 5, "output_tokens": 1,
                                              "cache_read_input_tokens": 0,
                                              "cache_creation_input_tokens": 0}}))
            with mock.patch.object(d, "Recorder", lambda evidence=None, run=None:
                                   (lambda argv, **kwargs: done(out=stream + "\n"))), \
                    mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"):
                rcode = d.cost_run(self.setup, evidence, "claude-workflow")
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            metadata = json.loads((evidence.path / "cost.json").read_text())
            self.assertEqual(metadata["activations"], ["Bash"])
            self.assertIn("anjir operation", metadata["tool_commands"][0])
        with self.subTest(case="cost claude workflow counts requests by assistant message id, not result lines"):
            evidence = self.live_evidence("cost-claude-workflow-ids")
            stream = "\n".join(json.dumps(row) for row in (
                {"type": "assistant", "message": {"id": "msg_1", "role": "assistant", "content": []}},
                {"type": "assistant", "message": {"id": "msg_1", "role": "assistant", "content": []}},
                {"type": "assistant", "message": {"id": "msg_2", "role": "assistant", "content": []}},
                {"type": "result", "usage": {"input_tokens": 5, "output_tokens": 1,
                                              "cache_read_input_tokens": 0,
                                              "cache_creation_input_tokens": 0}}))
            with mock.patch.object(d, "Recorder", lambda evidence=None, run=None:
                                   (lambda argv, **kwargs: done(out=stream + "\n"))), \
                    mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"):
                rcode = d.cost_run(self.setup, evidence, "claude-first")
            self.assertEqual(rcode, 0, (evidence.path / "result.md").read_text())
            self.assertEqual(json.loads((evidence.path / "cost.json").read_text())["requests"], 2)
        with self.subTest(case="cost claude workflow does not activate a Bash call whose result is an error"):
            evidence = self.live_evidence("cost-claude-workflow-tool-error")
            stream = "\n".join(json.dumps(row) for row in (
                {"type": "assistant", "message": {"id": "msg_1", "role": "assistant", "content": [
                    {"type": "tool_use", "id": "toolu_1", "name": "Bash", "input": {
                        "command": "printf '{}' | anjir operation --request -"}}]}},
                {"type": "user", "message": {"role": "user", "content": [
                    {"type": "tool_result", "tool_use_id": "toolu_1", "is_error": True}]}},
                {"type": "result", "usage": {"input_tokens": 5, "output_tokens": 1,
                                              "cache_read_input_tokens": 0,
                                              "cache_creation_input_tokens": 0}}))
            with mock.patch.object(d, "Recorder", lambda evidence=None, run=None:
                                   (lambda argv, **kwargs: done(out=stream + "\n"))), \
                    mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"):
                rcode = d.cost_run(self.setup, evidence, "claude-workflow")
            self.assertEqual(rcode, 1)
            metadata = json.loads((evidence.path / "cost.json").read_text())
            self.assertEqual(metadata["activations"], [])
            self.assertEqual(metadata["tool_commands"], [])


class TestCostRunLiveMutationVectors(DriverBase):
    """J record: the metadata, raw copies, stream parsing and PATH handling `cost_run` reports."""

    @staticmethod
    def clock(*values):
        queue = list(values)
        return lambda: queue.pop(0) if queue else values[-1]

    def test_pi_run_keeps_every_fresh_session_and_the_full_metadata(self):
        evidence = self.live_evidence("cost-pi-metadata")
        fake = FakePty([("done", [{"name": "anjir_health", "exposure": "deferred"}],
                         [measured_model_change(d.COST_PI_MODEL),
                          measured_assistant(d.COST_PI_MODEL, 10, 2, 0, "stop")])])

        def two_sessions(*args, **kwargs):
            result = fake(*args, **kwargs)
            write_session(kwargs["env"]["PI_CODING_AGENT_DIR"],
                          [measured_model_change(d.COST_PI_MODEL),
                           measured_assistant(d.COST_PI_MODEL, 5, 1, 0, "stop")])
            return result

        with mock.patch.object(d, "run_pty", two_sessions), \
                mock.patch.object(d.time, "time", self.clock(100.0, 107.5)):
            d.cost_run(self.setup, evidence, "pi-first")
        metadata = json.loads((evidence.path / "cost.json").read_text())
        self.assertEqual(metadata["wall_s"], 7.5)
        self.assertEqual(metadata["harness"], "pi")
        self.assertEqual(metadata["build"], d.PI_BUILD)
        self.assertEqual(metadata["account"], d.COST_ACCOUNT)
        self.assertEqual(metadata["provider"], "openai")
        self.assertEqual(metadata["loadout"], "extension, deferred tools, trusted +tool_search")
        self.assertEqual(metadata["command"], [self.setup.pi_bin, "--model", d.COST_PI_MODEL])
        self.assertEqual(metadata["evidence_root"], str(evidence.path))
        self.assertEqual(metadata["cwd"], self.setup.project)
        self.assertEqual(metadata["revision"], self.setup.revision)
        self.assertEqual(metadata["raw_paths"], [str(evidence.path / "raw-sessions" / "0.jsonl"),
                                                 str(evidence.path / "raw-sessions" / "1.jsonl")])
        for path in metadata["raw_paths"]:
            self.assertTrue(os.path.isfile(path), path)

    def stream(self):
        rows = [
            {"type": "assistant", "message": None},
            {"type": "assistant", "message": {"id": "msg_1", "role": "assistant", "content": [
                "junk",
                {"type": "tool_use", "id": "t_err", "name": "Bash", "input": {"command": "anjir operation err"}},
                {"type": "tool_use", "id": "t_ok", "name": "Bash", "input": {"command": "anjir operation ok"}},
                {"type": "tool_use", "id": "t_str", "name": "Bash", "input": "plain"}]}},
            {"type": "user", "message": {"role": "user", "content": [
                {"type": "tool_result", "tool_use_id": "t_err", "is_error": True},
                {"type": "tool_result", "tool_use_id": "t_ok", "is_error": False}]}},
            {"type": "result", "usage": {"input_tokens": 5, "output_tokens": 1,
                                         "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}}]
        return "not json\n" + "\n".join(json.dumps(row) for row in rows) + "\n"

    def test_claude_run_parses_past_junk_and_keeps_the_raw_streams(self):
        evidence = self.live_evidence("cost-claude-stream")
        stream = self.stream()
        with mock.patch.object(d, "Recorder", lambda evidence=None, run=None:
                               (lambda argv, **kwargs: done(out=stream, err="a warning\n"))), \
                mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"), \
                mock.patch.object(d.time, "time", self.clock(100.0, 104.0)):
            d.cost_run(self.setup, evidence, "claude-first")
        metadata = json.loads((evidence.path / "cost.json").read_text())
        self.assertEqual(metadata["activations"], ["Bash", "Bash"])
        self.assertEqual(metadata["tool_commands"], ["anjir operation ok"])
        self.assertEqual(metadata["requests"], 1)
        self.assertEqual(metadata["wall_s"], 4.0)
        self.assertEqual(metadata["harness"], "claude")
        self.assertEqual(metadata["build"], "claude-code")
        self.assertEqual(metadata["provider"], "anthropic")
        self.assertEqual(metadata["loadout"], "no MCP, Bash only")
        self.assertEqual(metadata["raw_paths"], [str(evidence.path / "stdout.log")])
        self.assertEqual(metadata["evidence_root"], str(evidence.path))
        self.assertEqual((evidence.path / "stdout.log").read_text(), stream)
        self.assertEqual((evidence.path / "stderr.log").read_text(), "a warning\n")

    def test_claude_run_with_no_output_records_empty_logs(self):
        evidence = self.live_evidence("cost-claude-silent")
        silent = subprocess.CompletedProcess(args=["double"], returncode=1, stdout=None, stderr=None)
        with mock.patch.object(d, "Recorder", lambda evidence=None, run=None: (lambda argv, **kwargs: silent)), \
                mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"):
            d.cost_run(self.setup, evidence, "claude-first")
        self.assertEqual((evidence.path / "stdout.log").read_text(), "")
        self.assertEqual((evidence.path / "stderr.log").read_text(), "")

    def test_claude_lookup_uses_the_operator_path_and_names_the_failure(self):
        evidence = self.live_evidence("cost-claude-path")
        seen = {}

        def recorder(evidence=None, run=None):
            def run_it(argv, **kwargs):
                seen["env"] = kwargs["env"]
                return done()
            return run_it

        with mock.patch.dict(os.environ, {"PATH": "/operator/bin"}), \
                mock.patch.object(d, "Recorder", recorder), \
                mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude") as which:
            d.cost_run(self.setup, evidence, "claude-first")
        which.assert_any_call("claude", path="/operator/bin")
        shim = str(evidence.path / "shim")
        self.assertEqual(seen["env"]["PATH"], shim + os.pathsep + "/operator/bin")
        evidence = self.live_evidence("cost-claude-no-path")
        environment = {key: value for key, value in os.environ.items() if key != "PATH"}
        with mock.patch.dict(os.environ, environment, clear=True), \
                mock.patch.object(d, "Recorder", recorder), \
                mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude") as which:
            d.cost_run(self.setup, evidence, "claude-first")
        which.assert_any_call("claude", path="")
        self.assertEqual(seen["env"]["PATH"], str(evidence.path / "shim") + os.pathsep)
        with mock.patch.object(d.shutil, "which", return_value=None):
            with self.assertRaises(d.Blocked) as caught:
                d.cost_run(self.setup, self.live_evidence("cost-claude-missing-2"), "claude-first")
        self.assertEqual(str(caught.exception), "claude executable not found on the operator PATH for the cost run")

    def test_every_cost_problem_is_recorded_as_a_failed_assertion(self):
        evidence = self.live_evidence("cost-problem-record")
        with mock.patch.object(d, "Recorder", lambda evidence=None, run=None:
                               (lambda argv, **kwargs: done(rc=1, err="unknown flag"))), \
                mock.patch.object(d.shutil, "which", return_value="/opt/claude/bin/claude"):
            d.cost_run(self.setup, evidence, "claude-first")
        self.assertTrue(evidence.records)
        for record in evidence.records:
            self.assertIs(record["ok"], False)


class TestLiveSetupTmpdir(DriverBase):
    def test_the_drill_root_is_made_under_tmpdir_else_the_system_temp(self):
        elsewhere = os.path.join(self.tmp.name, "elsewhere")
        wanted = os.path.join(self.tmp.name, "wanted")
        os.makedirs(elsewhere)
        os.makedirs(wanted)
        with mock.patch.object(d.shutil, "which", return_value=None), \
                mock.patch.object(d, "git_head", return_value="rev"), \
                mock.patch.object(d.tempfile, "gettempdir", return_value=elsewhere):
            with mock.patch.dict(os.environ, {"TMPDIR": wanted}):
                setup = d.live_setup(self.live_evidence("tmpdir-set"), d.MODEL)
            self.assertEqual(os.path.dirname(setup.root), os.path.realpath(wanted))
            environment = {key: value for key, value in os.environ.items() if key != "TMPDIR"}
            with mock.patch.dict(os.environ, environment, clear=True):
                setup = d.live_setup(self.live_evidence("tmpdir-unset"), d.MODEL)
            self.assertEqual(os.path.dirname(setup.root), os.path.realpath(elsewhere))


class FakeDrillTmux:
    """`Tmux` double for `observe_refresh`: records construction, every call and every unset."""

    instances = []
    replies = {}

    def __init__(self, binary, name, run=None, env=None):
        self.binary, self.name, self.env = binary, name, env
        self.calls, self.unset = [], []
        FakeDrillTmux.instances.append(self)

    def call(self, *args):
        self.calls.append(args)
        reply = FakeDrillTmux.replies.get(args[0], {})
        return subprocess.CompletedProcess(args=list(args), returncode=reply.get("rc", 0),
                                           stdout=reply.get("out", ""), stderr=reply.get("err", ""))

    def unset_key(self, key, global_=False):
        self.unset.append((key, global_))


class TestObserveRefreshBody(DriverBase):
    """J record: everything `observe_refresh` does between the socket check and the final retention."""

    def drive(self, *, replies=None, verify=(), proven=None, rows_closed=True, cleanup=None,
              stopped=(), resolver="tool", make_db=False, prebuilt=False, sock=False, auth=False,
              expect=None):
        FakeDrillTmux.instances, FakeDrillTmux.replies = [], dict(replies or {})
        setup, evidence = self.setup, self.live_evidence("body-" + uuid.uuid4().hex[:6])
        if resolver == "tool":
            resolver = self.tmux
        if make_db:
            ensure_db(setup.db)
            insert_row(setup.db, "/pm.log", ["pm"], kind="pm-session")
            insert_row(setup.db, "/seat.log", ["seat"], kind="seat")
        if auth:
            Path(setup.agent_dir, "auth.json").write_text("{}", encoding="utf-8")
        assets = Path(setup.project) / ".devrun/pi-n1/driver"
        pm_agent = Path(setup.home) / ".pi" / "agent"
        if prebuilt:
            for folder in (assets, pm_agent / "extensions", Path(setup.agent_dir) / "extensions",
                           Path(setup.home) / ".anjir/bin", Path(setup.root) / "worktrees"):
                folder.mkdir(parents=True, exist_ok=True)
        if sock:
            assets.mkdir(parents=True, exist_ok=True)
            here, listener = os.getcwd(), socket.socket(socket.AF_UNIX)
            os.chdir(assets)
            try:
                listener.bind("s.sock")
            finally:
                os.chdir(here)
            self.addCleanup(listener.close)
        if prebuilt:
            (evidence.path / "refresh-assets").mkdir(parents=True, exist_ok=True)
        if not hasattr(self, "_home_cwd"):
            self._home_cwd = os.getcwd()
            self.addCleanup(os.chdir, self._home_cwd)
        os.chdir(self.tmp.name)  # nothing may be found relative to the caller's directory
        waits, mocks = [], {}
        listed = subprocess.CompletedProcess(args=[], returncode=2, stdout="  out text \n", stderr="")
        if cleanup is not None:
            listed = cleanup[1]
        mocks["verify"] = mock.Mock(return_value=list(verify))
        mocks["prepare"] = mock.Mock()
        mocks["link"] = mock.Mock()
        mocks["first"] = mock.Mock(return_value=proven)
        mocks["session"] = mock.Mock(return_value={"from_session": 1})
        def cleanup_call(*_args, unlink):
            unlink("some-path")
            return (cleanup[0] if cleanup else ["c-err"], listed)

        mocks["cleanup"] = mock.Mock(side_effect=cleanup_call)
        mocks["unlink"] = mock.Mock()
        mocks["stop"] = mock.Mock(return_value=list(stopped))
        mocks["closed"] = mock.Mock(return_value=rows_closed)
        mocks["read"] = mock.Mock(side_effect=[{"rec": "before"}, {"rec": "now"}, {"rec": "now"}])

        def wait(predicate, seconds, *_rest):
            waits.append(seconds)
            return predicate()

        with mock.patch.object(d, "Tmux", FakeDrillTmux), \
                mock.patch.object(d, "verify_private", mocks["verify"]), \
                mock.patch.object(d, "prepare_managed_project", mocks["prepare"]), \
                mock.patch.object(d, "link_agent_auth", mocks["link"]), \
                mock.patch.object(d, "first_launch_runner", mocks["first"]), \
                mock.patch.object(d, "observe_refresh_session", mocks["session"]), \
                mock.patch.object(d, "tmux_cleanup", mocks["cleanup"]), \
                mock.patch.object(d, "safe_unlink_socket", mocks["unlink"]), \
                mock.patch.object(d, "stop_owned_runner", mocks["stop"]), \
                mock.patch.object(d, "drill_pm_rows_closed", mocks["closed"]), \
                mock.patch.object(d, "wait_until", wait), \
                mock.patch.object(d.seat_runner, "default_endpoint", return_value="ENDPOINT"), \
                mock.patch.object(d.seat_runner, "read_runner_record", mocks["read"]), \
                mock.patch("anjirlib.core.refresh.resolve_tmux", return_value=resolver):
            if expect:
                with self.assertRaises(d.Blocked) as caught:
                    d.observe_refresh(setup, evidence)
                observed = str(caught.exception)
            else:
                observed = d.observe_refresh(setup, evidence)
        return observed, evidence, mocks, waits, assets, pm_agent

    def expected_env(self, evidence_assets):
        env = d.build_child_env(self.setup, drill_home=True)
        for key in d.PI_HOME_KEYS:
            env.pop(key, None)
        env["PATH"] = str(evidence_assets / "shim") + os.pathsep + env["PATH"]
        return d.tmux_env(self.setup, env)

    def test_a_full_observation_builds_the_session_and_retains_everything(self):
        setup = self.setup
        owned = {"pid": 77, "start": "t"}
        observed, evidence, m, waits, assets, pm_agent = self.drive(
            replies={"display-message": {"out": " /the/socket \n"}, "show-environment": {"out": "A=1\nHOME=/g/home\n"}},
            proven=owned, make_db=True, auth=True, sock=True, prebuilt=True, stopped=())
        tmux = FakeDrillTmux.instances[0]
        env = self.expected_env(assets)
        self.assertEqual((tmux.binary, tmux.name, tmux.env), (setup.tmux_bin, setup.tmux_name, env))
        for key in d.PI_HOME_KEYS:
            self.assertNotIn(key, tmux.env)
        socket_path = d.private_socket(setup)
        self.assertEqual(tmux.calls[0], (
            "new-session", "-d", "-s", d.DRILL_SESSION, "-c", setup.project,
            "-e", "PATH=" + env["PATH"], "-e", "HOME=" + setup.home, "-e", "ANJIR_DB=" + setup.db,
            "-e", "ANJIR_PI_HOME=" + setup.pi_home, "-e", d.TMUX_SOCKET_VARIABLE + "=" + setup.tmpdir,
            "-e", "PI_N1_SEAT=" + d.PM_SEAT, "-e", "PI_N1_PROBE_OUT=" + str(assets / "tools.json"),
            "-e", "PI_N1_IDENTITY_OUT=" + str(assets / "sender-identity.json")))
        self.assertEqual(tmux.calls[1], ("display-message", "-p", "#{socket_path}"))
        self.assertEqual(tmux.calls[2], ("show-environment", "-g"))
        m["verify"].assert_called_once_with(tmux, socket_path, setup.home)
        worktrees = os.path.join(setup.root, "worktrees")
        launch = [sys.executable, os.path.join(d._ROOT, "anjir.py"), "pm-launch", "--project-root",
                  setup.project, "--worktrees-root", worktrees, "--model", setup.model, "--",
                  setup.pi_bin, "--approve", "--model", setup.model]
        self.assertEqual(tmux.calls[3], ("send-keys", "-t", d.DRILL_SESSION, shlex.join(launch), "Enter"))
        self.assertEqual(len(tmux.calls), 4)
        commands = [json.loads(line) for line in (evidence.path / "commands.jsonl").read_text().splitlines()]
        self.assertEqual(commands, [{"argv": launch}])
        m["prepare"].assert_called_once_with(setup, evidence)
        m["link"].assert_called_once_with(Path(setup.agent_dir) / "auth.json", pm_agent / "auth.json")
        probe = assets / "probe.ts"
        for agent in (pm_agent, Path(setup.agent_dir)):
            self.assertEqual((agent / "extensions/anjir.ts").read_bytes(),
                             Path(d._ROOT, "pi-extension/anjir.ts").read_bytes())
            self.assertEqual((agent / "extensions/acceptance-probe.ts").read_bytes(), probe.read_bytes())
        carrier = Path(setup.home) / ".anjir/bin/anjir-pm-pi"
        self.assertEqual(carrier.read_text(), "#!/bin/sh\nexec " + shlex.join(
            [sys.executable, os.path.join(d._ROOT, "anjir.py"), "pm-launch"]) + ' "$@"\n')
        self.assertEqual(carrier.stat().st_mode & 0o777, 0o700)
        self.assertTrue(os.path.isdir(worktrees))
        m["first"].assert_called_once_with(setup, "ENDPOINT", {"rec": "before"})
        self.assertEqual(waits, [30, 30])
        m["session"].assert_called_once_with(setup, evidence, tmux, str(assets / "shim/invocations.log"),
                                             launch, assets)
        self.assertEqual(observed["from_session"], 1)
        self.assertEqual(observed["owned_runner"], owned)
        self.assertEqual(observed["expected_socket"], socket_path)
        self.assertEqual(observed["socket"], "/the/socket")
        self.assertEqual(observed["global_home"], "/g/home")
        for key, value in (("home", setup.home), ("project", setup.project), ("db", setup.db),
                           ("facts_home", setup.pi_home), ("agent", setup.agent_dir),
                           ("pm_agent", str(pm_agent)), ("resolver", self.tmux)):
            self.assertEqual(observed[key], value)
        self.assertEqual((observed["key_cases"], observed["handler_calls"]), ([], []))
        self.assertIs(observed["resolver_executable"], True)
        self.assertEqual(tmux.unset, [item for key in d.PI_HOME_KEYS for item in ((key, False), (key, True))])
        cleanup_args = m["cleanup"].call_args
        self.assertEqual(cleanup_args.args, (tmux, socket_path, [d.DRILL_SESSION]))
        m["unlink"].assert_called_once_with("some-path", "/the/socket", socket_path)
        self.assertEqual(observed["cleanup_ls_rc"], 2)
        self.assertEqual(observed["cleanup_message"], "out text")
        self.assertEqual(observed["cleanup_errors"], ["c-err"])
        self.assertIs(observed["socket_absent"], True)
        m["closed"].assert_called_once_with(setup.db)
        self.assertIs(observed["pm_rows_closed"], True)
        m["stop"].assert_called_once_with(owned, {"rec": "now"}, True)
        self.assertEqual(m["read"].call_args_list, [mock.call("ENDPOINT"), mock.call("ENDPOINT")])
        self.assertIs(observed["runner_stopped"], True)
        start = json.loads((evidence.path / "drill-runner-start.json").read_text())
        self.assertEqual(start["identity"], owned)
        self.assertEqual([row["kind"] for row in start["pm_rows"]], ["pm-session"])
        self.assertEqual(json.loads((evidence.path / "refresh-observations.json").read_text())["socket"],
                         "/the/socket")
        self.assertEqual(json.loads((evidence.path / "drill-runner-stop.json").read_text()),
                         {"problems": [], "rows_closed": True})
        self.assertTrue((evidence.path / "refresh-assets/shim/anjir").is_file())
        self.assertFalse((evidence.path / "refresh-assets/s.sock").exists())

    def test_a_cold_layout_is_created_and_an_unreadable_db_reads_as_no_rows(self):
        observed, evidence, m, waits, assets, pm_agent = self.drive(
            replies={"display-message": {"rc": 1, "err": "no"}, "show-environment": {"rc": 1}},
            proven=None, rows_closed=False, stopped=["still alive"],
            resolver="/nonexistent/tmux", cleanup=(["x"], subprocess.CompletedProcess(
                args=[], returncode=0, stdout="ignored", stderr=" err text\n")))
        self.assertFalse(os.path.exists(self.setup.db), "the read-only open created a database")
        self.assertIsNone(observed["socket"])
        self.assertIsNone(observed["global_home"])
        self.assertIsNone(observed["owned_runner"])
        self.assertIs(observed["resolver_executable"], False)
        self.assertEqual(observed["cleanup_message"], "err text")
        self.assertIs(observed["pm_rows_closed"], False)
        self.assertIs(observed["runner_stopped"], False)
        self.assertEqual(waits, [30])
        m["link"].assert_not_called()
        start = json.loads((evidence.path / "drill-runner-start.json").read_text())
        self.assertEqual(start, {"identity": None, "pm_rows": []})
        self.assertEqual(json.loads((evidence.path / "drill-runner-stop.json").read_text()),
                         {"problems": ["no runner identity from our first pm-launch; not signalled"],
                          "rows_closed": False})
        m["stop"].assert_not_called()
        m["closed"].assert_not_called()

    def test_a_resolver_that_is_not_executable_is_reported_so(self):
        plain = os.path.join(self.tmp.name, "plain-file")
        Path(plain).write_text("x", encoding="utf-8")
        observed = self.drive(resolver=plain)[0]
        self.assertIs(observed["resolver_executable"], False)
        observed = self.drive(resolver=None, proven={"pid": 1})[0]
        self.assertFalse(observed["resolver_executable"])

    def test_a_failed_session_start_blocks_and_signals_nothing(self):
        message, evidence, m, waits, _assets, _pm = self.drive(
            replies={"new-session": {"rc": 1, "err": "no   server\nhere"}}, expect=True)
        self.assertEqual(message, "the private drill session did not start: no server here")
        self.assertEqual(len(FakeDrillTmux.instances[0].calls), 1)
        m["verify"].assert_not_called()
        m["stop"].assert_not_called()
        self.assertEqual(m["cleanup"].call_args.args[2], [])
        self.assertEqual(waits, [])
        stop = json.loads((evidence.path / "drill-runner-stop.json").read_text())
        self.assertEqual(stop, {"problems": ["no runner identity from our first pm-launch; not signalled"],
                                "rows_closed": False})
        observations = json.loads((evidence.path / "refresh-observations.json").read_text())
        self.assertIs(observations["runner_stopped"], False)
        self.assertIs(observations["pm_rows_closed"], False)

    def test_an_unproved_private_socket_stops_before_any_mutation(self):
        observed, evidence, m, waits, assets, pm_agent = self.drive(verify=["not private"])
        tmux = FakeDrillTmux.instances[0]
        self.assertEqual([call[0] for call in tmux.calls], ["new-session", "display-message", "show-environment"])
        m["prepare"].assert_not_called()
        m["session"].assert_not_called()
        self.assertNotIn("owned_runner", observed)
        self.assertEqual(m["cleanup"].call_args.args[2], [d.DRILL_SESSION])
        self.assertFalse(pm_agent.exists())
        self.assertIs(observed["runner_stopped"], False)

    def test_a_launch_that_cannot_be_typed_blocks(self):
        message = self.drive(replies={"send-keys": {"rc": 1}}, expect=True)[0]
        self.assertEqual(message, "the first drill pm-launch could not be typed")


    def test_empty_answers_stay_empty_and_a_failed_environment_read_is_no_home(self):
        observed = self.drive(
            replies={"display-message": {"out": ""}, "show-environment": {"rc": 1, "out": "HOME=/x\n"}},
            cleanup=([], subprocess.CompletedProcess(args=[], returncode=0, stdout="", stderr="")))[0]
        self.assertEqual(observed["socket"], "")
        self.assertIsNone(observed["global_home"])
        self.assertEqual(observed["cleanup_message"], "")

    def test_the_launcher_script_is_written_as_utf8(self):
        written = []
        original = Path.write_text

        def spy(path, data, *args, **kwargs):
            written.append((path.name, kwargs.get("encoding")))
            return original(path, data, *args, **kwargs)

        with mock.patch.object(Path, "write_text", spy):
            self.drive()
        self.assertIn(("anjir-pm-pi", "utf-8"), written)

    def test_the_socket_limit_follows_the_platform_and_the_block_names_the_server(self):
        base = len(os.path.join("", f"tmux-{os.getuid()}", self.setup.tmux_name)) + 1
        pad = os.path.join(self.root, "d" * (105 - base - len(self.root) - 1))
        setup = self.replace(platform="darwin", tmpdir=pad)
        self.assertEqual(len(d.private_socket(setup)), 105)
        with mock.patch.object(d, "Tmux"), mock.patch.object(d, "install_shim", return_value=("", "", "")):
            with self.assertRaises(d.Blocked) as caught:
                d.observe_refresh(setup, self.live_evidence("darwin-limit"))
        self.assertTrue(str(caught.exception).startswith("tmux socket path is 105 bytes"), str(caught.exception))
        linux = self.replace(platform="linux", tmpdir=pad)
        FakeDrillTmux.instances, FakeDrillTmux.replies = [], {}
        with mock.patch.object(d, "Tmux", FakeDrillTmux), \
                mock.patch.object(d, "install_shim", return_value=("", "", "")), \
                mock.patch.object(d, "verify_private", return_value=["stop here"]), \
                mock.patch.object(d, "tmux_cleanup", return_value=([], done())), \
                mock.patch("anjirlib.core.refresh.resolve_tmux", return_value=None):
            os.makedirs(pad, exist_ok=True)
            d.observe_refresh(linux, self.live_evidence("linux-limit"))
        self.assertEqual(FakeDrillTmux.instances[0].calls[0][0], "new-session")


    def test_the_pm_rows_are_read_through_a_read_only_uri_with_a_timeout(self):
        seen = []
        original = sqlite3.connect

        def spy(*args, **kwargs):
            seen.append((args, kwargs))
            return original(*args, **kwargs)

        with mock.patch.object(d.sqlite3, "connect", spy):
            self.drive(make_db=True, proven={"pid": 1})
        self.assertTrue(seen)
        self.assertIn((("file:" + self.setup.db + "?mode=ro",), {"uri": True, "timeout": 10}), seen)

class TestPureJudgeMutationVectors(DriverBase):
    """Plain-data PASS/FAIL vectors for the pure acceptance judges."""

    def transport(self):
        runs = {}
        for mode in d.TRANSPORT_MODES:
            structured = ({"ok": True} if mode == "success-proxy" else
                          {"error": {"code": "DOMAIN_REFUSED", "message": "refusé 🌿" if mode == "unicode" else "x"}}
                          if mode in ("exit-3", "unicode") else None)
            call = {"kind": "call", "toolName": "anjir_wrap", "cwd": "/p", "environment_names": ["HOME"]}
            event = {"toolName": "anjir_wrap", "isError": mode != "success-proxy", "structuredContent": structured}
            requests = [] if mode == "spawn-fail" else [{"argv": ["operation"], "cwd": "/p", "environment_names": ["HOME"], "request": "{}\n"}]
            runs[mode] = {"events": [call, event], "requests": requests}
        return runs

    def test_transport_and_tools_reject_independent_bad_observables(self):
        transport = self.transport()
        self.assertEqual(d.judge_transport(transport), {})
        mutations = [
            ("success-proxy", "events", [{"kind": "call", "toolName": "other"}, transport["success-proxy"]["events"][1]]),
            ("success-proxy", "requests", [{"argv": ["operation"], "cwd": "/wrong", "environment_names": ["HOME"], "request": "{}\n"}]),
            ("exit-3", "events", [transport["exit-3"]["events"][0], {"toolName": "anjir_wrap", "isError": True, "structuredContent": {"error": {"code": "wrong"}}}]),
            ("unicode", "events", [transport["unicode"]["events"][0], {"toolName": "anjir_wrap", "isError": True, "structuredContent": {"error": {"code": "DOMAIN_REFUSED", "message": "wrong"}}}]),
            ("malformed", "events", [transport["malformed"]["events"][0], {"toolName": "anjir_wrap", "isError": False, "structuredContent": None}]),
        ]
        for mode, field, value in mutations:
            with self.subTest(mode=mode, field=field):
                broken = {name: dict(run) for name, run in transport.items()}
                broken[mode][field] = value
                self.assertIn("transport-" + mode, d.judge_transport(broken))
        registered = [{"name": name, "exposure": "deferred", "namespace": {"name": "anjir"},
                       "annotations": {"readOnlyHint": name in d.READ_TOOLS}} for name in d.ANJIR_TOOLS]
        entries = [{"message": {"role": "system", "toolsAdded": [{"name": "read"}]}},
                   {"type": "message", "message": {"role": "toolResult", "toolName": "tool_search"}},
                   {"type": "message", "message": {"role": "toolResult", "toolName": "anjir_health"}}]
        health = {"structuredContent": {"ok": True}, "content": [{"type": "text", "text": '{"ok": true}'}], "isError": False}
        failures = [{"transcript": "anjir tools unavailable: schema failed\nassistant still works", "registered": [] ,
                     "entries": [{"message": {"role": "assistant", "content": [{"type": "text", "text": "works"}]}}]}]
        good = {"settings": {"defaultTools": ["+tool_search"]}, "calls": ["serve --schema"], "registered": registered,
                "entries": entries, "health": health, "failures": failures, "transport": transport}
        self.assertEqual(d.judge_tools(good), {})
        for change, ident in (({"calls": []}, "schema-fetch-once"),
                              ({"registered": registered[:-1]}, "deferred-allow-list"),
                              ({"entries": entries[:1] + entries[2:]}, "tool-search-discovery"),
                              ({"health": dict(health, isError=True)}, "typed-health-result"),
                              ({"failures": [dict(failures[0], registered=[{"exposure": "deferred"}])]}, "schema-start-failure-no-tools")):
            with self.subTest(tools=ident):
                self.assertIn(ident, d.judge_tools(dict(good, **change)))

    def test_tools_and_refresh_reject_each_independent_field(self):
        registered = [{"name": name, "exposure": "deferred", "namespace": {"name": "anjir"},
                       "annotations": {"readOnlyHint": name in d.READ_TOOLS}} for name in d.ANJIR_TOOLS]
        entries = [{"message": {"role": "system", "toolsAdded": [{"name": "read"}]}},
                   {"type": "message", "message": {"role": "toolResult", "toolName": "tool_search"}},
                   {"type": "message", "message": {"role": "toolResult", "toolName": "anjir_health"}}]
        health = {"structuredContent": {"ok": True}, "content": [{"type": "text", "text": '{"ok": true}'}],
                  "isError": False}
        failures = [{"transcript": "anjir tools unavailable: schema failed\\nassistant still works", "registered": [],
                     "entries": [{"message": {"role": "assistant", "content": [{"type": "text", "text": "works"}]}}]}]
        good = {"settings": {"defaultTools": ["+tool_search"]}, "calls": ["serve --schema"],
                "registered": registered, "entries": entries, "health": health, "failures": failures,
                "transport": self.transport()}
        self.assertEqual(d.judge_tools(good), {})
        self.assertIn("settings-tool-search", d.judge_tools(dict(good, settings={})))
        broken_transport = self.transport()
        broken_transport["unicode"] = dict(broken_transport["unicode"], events=[
            broken_transport["unicode"]["events"][0], {"toolName": "anjir_wrap", "isError": True,
            "structuredContent": {"error": {"code": "wrong", "message": "refusé 🌿"}}}])
        self.assertTrue(d.judge_tools(dict(good, transport=broken_transport)).get("transport-unicode"))
        hidden_failure = dict(good, failures=[dict(failures[0], registered=[{"exposure": "hidden"}])])
        self.assertNotIn("schema-start-failure-no-tools", d.judge_tools(hidden_failure))
        vectors = [
            ("settings-tool-search", {"settings": {"defaultTools": []}}),
            ("annotations-and-namespace", {"registered": [dict(registered[0], namespace={"name": "wrong"})] + registered[1:]}),
            # A system declaration that exposes an anjir tool must fail the absent-schema check.
            ("first-request-absent-deferred-schemas", {"entries": [dict(entries[0], message={"role": "system", "toolsAdded": [{"name": "anjir_health"}]})] + entries[1:]}),
            ("tool-search-discovery", {"entries": [entries[0], entries[2], entries[1]]}),
            ("typed-health-result", {"health": dict(health, structuredContent={"ok": False})}),
            ("schema-start-failure-notice", {"failures": []}),
            ("schema-start-failure-no-tools", {"failures": [dict(failures[0], registered=[{"exposure": "deferred"}])]}),
            ("pi-usable-after-schema-failure", {"failures": [dict(failures[0], entries=[])]}),
        ]
        for ident, change in vectors:
            with self.subTest(tools=ident):
                self.assertIn(ident, d.judge_tools(dict(good, **change)))

        receiver = {"seat": d.NON_PM_SEAT, "cwd": "/project", "db": "/db", "home": "/home",
                    "facts_home": "/facts", "agent": "/agent", "registered": True}
        refresh = {"handler_calls": [["pi-refresh --title drill"]], "project": "/project", "db": "/db",
                   "home": "/home", "facts_home": "/facts", "agent": "/agent", "pm_agent": "/pm-agent",
                   "receivers": [dict(receiver, seat=d.PM_SEAT, agent="/pm-agent"), receiver],
                   "sender_liveness": [{"alive_before_accept": True, "success_reason": "sender gone", "reasons": []}],
                   "cleanup_errors": [], "cleanup_ls_rc": 1, "cleanup_message": d.NO_SERVER + "/socket",
                   "expected_socket": "/socket", "open_conformance": "blocked branch evidence"}
        self.assertNotIn("single-refresh-command", d.judge_refresh(refresh))
        self.assertNotIn("receiver-cwd-db-homes", d.judge_refresh(refresh))
        self.assertNotIn("session-start-registration", d.judge_refresh(refresh))
        self.assertNotIn("sender-alive-until-accept", d.judge_refresh(refresh))
        self.assertNotIn("cleanup-ls-no-server", d.judge_refresh(refresh))
        key_cases = []
        for key in d.PI_HOME_KEYS:
            for value, glob, removal in (("1", False, False), ("", False, False), ("1", True, False),
                                         (None, False, False), (None, False, True), ("1", True, True)):
                refusing = value is not None
                key_cases.append({"key": key, "value": value, "global": glob, "removal": removal,
                                  "session_output": "-" + key if removal else "", "before": {"rc": 0,
                                  "output": key + "=" + value if refusing else ""}, "after": [{"rc": 0,
                                  "output": ""}, {"rc": 0, "output": ""}], "expect_refusal": refusing,
                                  "result": ({"rc": 2, "output": key + ": anjir wrap then anjir handover",
                                  "handoffs": 0, "offers": 0, "relay": False, "launch": False} if refusing else
                                  {"rc": 0, "output": "", "handoffs": 1, "offers": 1, "relay": True, "launch": "pi"})})
        self.assertNotIn("no-pi-home-keys", d.judge_refresh(dict(refresh, key_cases=key_cases)))
        bad_keys = [dict(item) for item in key_cases]
        bad_keys[3] = dict(bad_keys[3], result=dict(bad_keys[3]["result"], handoffs=0))
        self.assertIn("no-pi-home-keys", d.judge_refresh(dict(refresh, key_cases=bad_keys)))
        missing_marker = [dict(item) for item in key_cases]
        marker_index = next(index for index, item in enumerate(missing_marker) if item["removal"])
        missing_marker[marker_index] = dict(missing_marker[marker_index], session_output="")
        self.assertIn("keys-unset-after-each-case", d.judge_refresh(dict(refresh, key_cases=missing_marker)))
        no_reasons = {"sender_liveness": [{"alive_before_accept": True, "success_reason": "sender gone"}]}
        self.assertNotIn("sender-alive-until-accept", d.judge_refresh(dict(refresh, **no_reasons)))
        refresh_vectors = [
            ("single-refresh-command", {"handler_calls": [["pi-refresh --title drill", "extra"]]}),
            ("receiver-cwd-db-homes", {"receivers": [dict(refresh["receivers"][0], cwd="/wrong"), receiver]}),
            ("receiver-cwd-db-homes", {"receivers": [dict(refresh["receivers"][0], db="/wrong"), receiver]}),
            ("receiver-cwd-db-homes", {"receivers": [dict(refresh["receivers"][0], home="/wrong"), receiver]}),
            ("receiver-cwd-db-homes", {"receivers": [dict(refresh["receivers"][0], facts_home="/wrong"), receiver]}),
            ("receiver-cwd-db-homes", {"receivers": [dict(refresh["receivers"][0], agent="/wrong"), receiver]}),
            ("session-start-registration", {"receivers": [dict(refresh["receivers"][0], registered=False), receiver]}),
            ("failure-branches", {"open_conformance": "blocked branch evidence"}),
            ("sender-alive-until-accept", {"sender_liveness": [{"alive_before_accept": False, "success_reason": "sender gone", "reasons": []}]}),
            ("sender-alive-until-accept", {"sender_liveness": [{"alive_before_accept": True, "success_reason": "wrong", "reasons": []}]}),
            ("sender-alive-until-accept", {"sender_liveness": [{"alive_before_accept": True, "success_reason": "sender gone", "reasons": ["sender_dead"]}]}),
            ("sender-alive-until-accept", {"sender_liveness": [{"alive_before_accept": True, "success_reason": "sender gone", "reasons": ["handover_unowned"]}]}),
            ("cleanup-ls-no-server", {"cleanup_errors": ["cleanup failed"]}),
        ]
        for ident, change in refresh_vectors:
            with self.subTest(refresh=ident, change=change):
                self.assertIn(ident, d.judge_refresh(dict(refresh, **change)))

    def test_context_gate_and_refresh_key_boundaries(self):
        for line, model, expected in (("context: 12% (1200/10000) model=p/m", "p/m", True),
                                      ("context: unavailable (Pi did not supply context usage) model=p/m", "p/m", True),
                                      ("context: 12% (1200/10000) model=p/other", "p/m", False),
                                      (None, "p/m", False), ("anything", "", False)):
            self.assertIs(d.context_matches(line, model), expected)
        context = {"model": "p/old", "facts": {"schema": 2, "model": {"provider": "p", "id": "old"}},
                   "outputs": ["context: 12% (1/2) model=p/old"], "switch": "p/new",
                   "switched_facts": {"schema": 2, "model": {"provider": "p", "id": "new"}},
                   "after_outputs": ["context: unavailable (Pi did not supply context usage) model=p/new"]}
        self.assertEqual(d.judge_context(context), {})
        self.assertIn("model-switch-recorded", d.judge_context(dict(context, switch="p/old")))
        self.assertIn("no-stale-fallback", d.judge_context(dict(context, after_outputs=["context: 1% (1/2) model=p/old"])))
        good_gate = {"accept": 0, "notice": 120, "idle": 240, "quit": 240, "gone": 300}
        self.assertTrue(d.gate_order_valid(good_gate))
        for change in ({"notice": 0}, {"idle": 119}, {"accept": True}, {"notice": 121}, {"idle": 241}, {"gone": 301}):
            self.assertFalse(d.gate_order_valid(dict(good_gate, **change)))
        clean = {"key": "PI_HOME", "value": None, "before": {"rc": 0, "output": ""},
                 "after": [{"rc": 0, "output": ""}, {"rc": 0, "output": ""}], "expect_refusal": False,
                 "result": {"rc": 0, "handoffs": 1, "offers": 1, "relay": True, "launch": "pi"}}
        self.assertEqual(d.judge_refresh_key_case(clean), [])
        for change in ({"handoffs": 0}, {"offers": 0}, {"relay": False}, {"launch": False}):
            broken = dict(clean, result=dict(clean["result"], **change))
            self.assertTrue(d.judge_refresh_key_case(broken))
        refused = dict(clean, value="1", expect_refusal=True,
                       before={"rc": 0, "output": "PI_HOME=1"},
                       result={"rc": 2, "output": "PI_HOME: anjir wrap then anjir handover", "handoffs": 0, "offers": 0, "relay": False, "launch": False})
        self.assertEqual(d.judge_refresh_key_case(refused), [])
        for change in ({"handoffs": 1}, {"offers": 1}, {"relay": True}, {"launch": "pi"}):
            self.assertTrue(d.judge_refresh_key_case(dict(refused, result=dict(refused["result"], **change))))

    def test_row_branch_managed_and_database_judges(self):
        before = core_snapshot()
        after = core_snapshot(state="accepted", holder="receiver")
        observation = {"offer": {"id": "offer", "seat": "pm@p"}, "core_before": before, "core_after": after}
        self.assertTrue(d.preserves_unrelated_rows(observation))
        for change in ({"offer": {"id": "offer", "seat": "pm"}}, {"core_before": None},
                       {"core_after": dict(after, offers=[after["offers"][0], dict(after["offers"][1], state="closed")])}):
            self.assertFalse(d.preserves_unrelated_rows(dict(observation, **change)))
        prewrite = {"command": ["anjir"], "stderr": "", "core_before": [1], "core_after": [1], "rc": 2,
                    "output": "holds no seat; anjir wrap; anjir handover", "handoffs": 0, "offers": 0,
                    "relay_lines": 0, "launch_lines": 0}
        self.assertTrue(d.branch_valid("no-seat", prewrite))
        for change in ({"rc": 0}, {"handoffs": 1}, {"output": "holds no seat; anjir wrap"}):
            self.assertFalse(d.branch_valid("no-seat", dict(prewrite, **change)))
        base = {"exit": 0, "row": {"kind": "seat", "verdict": "ok", "log": "/l"}, "row_retained": True,
                "expected_verdict": "ok", "command": [flag + "=x" for flag in d.PF_FLAGS], "log_path": "/l",
                "log_bytes": b'{"x": 1}\n', "raw_stdout": b'{"x": 1}\n', "log_retained": True,
                "stderr_path": "/l.stderr", "stderr_retained": True, "structured": {"api_version": 1, "ok": True},
                "structured_bytes": b'{"api_version": 1, "ok": true}', "result_retained": True}
        self.assertEqual(d.judge_managed_case(base, "verdict"), {})
        self.assertEqual(d.judge_managed_case(base, "seat-result"), {})
        self.assertIn("verdict-jsonl", d.judge_managed_case(dict(base, log_path=None), "verdict"))
        self.assertIn("structured-result", d.judge_managed_case(dict(base, structured_bytes=b'{"api_version": 1, "ok": false}'), "seat-result"))
        verdict_runs = [dict(base, row=dict(base["row"], verdict=verdict)) for verdict in d.MANAGED_VERDICTS]
        self.assertEqual(d.judge_verdict({"runs": verdict_runs}), {})
        self.assertIn("verdict-normalized", d.judge_verdict({"runs": [dict(item) for item in verdict_runs[:2]] + [dict(base)]}))
        missing = os.path.join(self.tmp.name, "missing.db")
        self.assertFalse(d.drill_pm_rows_closed(missing))
        ensure_db(self.setup.db)
        self.assertTrue(d.drill_pm_rows_closed(self.setup.db))
        connection = sqlite3.connect(self.setup.db)
        try:
            insert_row(self.setup.db, "/pm-open.log", ["pm"], kind="pm-session")
            connection.execute("UPDATE seat_runs SET ended_at=NULL WHERE kind='pm-session'")
            connection.commit()
        finally:
            connection.close()
        self.assertFalse(d.drill_pm_rows_closed(self.setup.db))


    def test_transport_boundary_vectors(self):
        """One changed raw field per vector; problem ids, rather than prose, are the contract."""
        good = self.transport()
        vectors = [
            ("x_judge_transport__mutmut_113", "exit-3", "events", [], "transport-exit-3"),
            ("x_judge_transport__mutmut_126", "success-proxy", "events", [
                good["success-proxy"]["events"][0], {"toolName": "anjir_wrap", "isError": True,
                "structuredContent": {}}], "transport-success-proxy"),
            ("x_judge_transport__mutmut_64", "success-proxy", "events", [
                {"toolName": "anjir_wrap", "isError": False, "structuredContent": {}}], "transport-success-proxy"),
            ("x_judge_transport__mutmut_65", "success-proxy", "events", [
                good["success-proxy"]["events"][0]], "transport-success-proxy"),
            ("x_judge_transport__mutmut_74", "success-proxy", "requests", [{"argv": ["operation"], "cwd": "/p",
                "environment_names": ["OTHER"], "request": "{}\n"}], "transport-success-proxy"),
            ("x_judge_transport__mutmut_75", "success-proxy", "events", [
                {"kind": "call", "toolName": "anjir_wrap", "cwd": "/p", "environment_names": []},
                good["success-proxy"]["events"][1]], "transport-success-proxy"),
        ]
        for mutant, mode, field, value, ident in vectors:
            with self.subTest(mutant=mutant):
                observed = {name: dict(run) for name, run in good.items()}
                observed[mode][field] = value
                self.assertTrue(d.judge_transport(observed).get(ident))
        for mutant, mode, field, value in (
            ("x_judge_transport__mutmut_19", "success-proxy", "events", [
             good["success-proxy"]["events"][0], {"toolName": "unrelated", "isError": False, "structuredContent": {}}]),
            ("x_judge_transport__mutmut_140", "exit-3", "events", [good["exit-3"]["events"][0],
             {"toolName": "anjir_wrap", "isError": True, "structuredContent": "not-a-dict"}]),
            ("x_judge_transport__mutmut_142", "exit-3", "events", [good["exit-3"]["events"][0],
             {"toolName": "anjir_wrap", "isError": True, "structuredContent": {}}]),
            ("x_judge_transport__mutmut_144", "exit-3", "events", [good["exit-3"]["events"][0],
             {"toolName": "anjir_wrap", "isError": True, "structuredContent": {}}]),
        ):
            with self.subTest(mutant=mutant):
                observed = {name: dict(run) for name, run in good.items()}
                observed[mode][field] = value
                self.assertIn("transport-" + mode, d.judge_transport(observed))

    def test_pure_predicate_boundary_vectors(self):
        good_gate = {"accept": 0, "notice": 1, "idle": 2, "quit": 2, "gone": 3}
        for mutant, change, expected in (("x_gate_order_valid__mutmut_21", {"accept": 1}, True),
                                         ("x_gate_order_valid__mutmut_22", {"idle": 1}, False),
                                         ("x_gate_order_valid__mutmut_24", {"gone": 2}, True),
                                         ("x_gate_order_valid__mutmut_25", {"accept": 121, "notice": 1}, False),
                                         ("x_gate_order_valid__mutmut_30", {"idle": 121, "notice": 0}, False)):
            with self.subTest(mutant=mutant):
                self.assertIs(d.gate_order_valid(dict(good_gate, **change)), expected)
        before, after = core_snapshot(), core_snapshot(state="accepted", holder="receiver")
        good = {"offer": {"id": "offer", "seat": "pm@p"}, "core_before": before, "core_after": after}
        self.assertTrue(d.preserves_unrelated_rows(good))
        for mutant, change in (
            ("x_preserves_unrelated_rows__mutmut_2", {"core_before": None}),
            ("x_preserves_unrelated_rows__mutmut_13", {"core_before": [], "core_after": after}),
            ("x_preserves_unrelated_rows__mutmut_27", {"offer": {"id": "", "seat": "pm@p"}}),
            ("x_preserves_unrelated_rows__mutmut_28", {"offer": {"id": 7, "seat": "pm@p"}}),
            ("x_preserves_unrelated_rows__mutmut_39", {"offer": {"id": "offer", "seat": "pm@a@p"}}),
            ("x_preserves_unrelated_rows__mutmut_40", {"offer": {"id": "offer", "seat": "pm@a@p"}}),
            ("x_preserves_unrelated_rows__mutmut_42", {"offer": {"id": "offer", "seat": "pm@a@p"}}),
            ("x_preserves_unrelated_rows__mutmut_43", {"core_after": dict(after, offers=None)}),
            ("x_preserves_unrelated_rows__mutmut_46", {"core_before": None}),
        ):
            with self.subTest(mutant=mutant):
                self.assertFalse(d.preserves_unrelated_rows(dict(good, **change)))

    def test_context_refresh_and_managed_boundary_vectors(self):
        context = {"model": "p/old", "facts": {"schema": 2, "model": {"provider": "p", "id": "old"}},
                   "outputs": ["context: 1% (1/2) model=p/old"], "switch": "p/new",
                   "switched_facts": {"schema": 2, "model": {"provider": "p", "id": "new"}},
                   "after_outputs": ["context: 1% (1/2) model=p/new"]}
        for mutant, change, ident in (
            ("x_judge_context__mutmut_57", {"switch": "p/old"}, "model-switch-recorded"),
            ("x_judge_context__mutmut_58", {"switch": "p/old"}, "model-switch-recorded"),
            ("x_judge_context__mutmut_60", {"switch": "p/old"}, "model-switch-recorded"),
            ("x_judge_context__mutmut_61", {"switch": "p/old"}, "model-switch-recorded"),
            ("x_judge_context__mutmut_62", {"switch": "p/old"}, "model-switch-recorded"),
        ):
            with self.subTest(mutant=mutant):
                self.assertIn(ident, d.judge_context(dict(context, **change)))
        clean = {"key": "PI_HOME", "value": None, "before": {"rc": 0, "output": ""},
                 "after": [{"rc": 0, "output": ""}] * 2, "expect_refusal": False,
                 "result": {"rc": 0, "output": "", "handoffs": 1, "offers": 1, "relay": True, "launch": "pi"}}
        for mutant, change in (("x_judge_refresh_key_case__mutmut_23", {"before": {"rc": 1, "output": ""}}),
                               ("x_judge_refresh_key_case__mutmut_117", {"result": dict(clean["result"], handoffs=0)}),
                               ("x_judge_refresh_key_case__mutmut_129", {"result": dict(clean["result"], relay=False)})):
            with self.subTest(mutant=mutant):
                self.assertTrue(d.judge_refresh_key_case(dict(clean, **change)))
        refused = dict(clean, value="1", expect_refusal=True, before={"rc": 0, "output": "PI_HOME=1"},
                       result={"rc": 2, "output": "PI_HOME", "handoffs": 0, "offers": 0, "relay": False, "launch": False})
        for mutant, change in (("x_judge_refresh_key_case__mutmut_56", {"result": dict(refused["result"], output="anjir wrap then anjir handover")} ),
                               ("x_judge_refresh_key_case__mutmut_63", {"result": dict(refused["result"], output="PI_HOME")} ),
                               ("x_judge_refresh_key_case__mutmut_66", {"result": dict(refused["result"], output="PI_HOME")} ),
                               ("x_judge_refresh_key_case__mutmut_77", {"result": dict(refused["result"], handoffs=1)} ),
                               ("x_judge_refresh_key_case__mutmut_92", {"result": dict(refused["result"], relay=True)} )):
            with self.subTest(mutant=mutant):
                self.assertTrue(d.judge_refresh_key_case(dict(refused, **change)))
        managed = {"exit": 0, "row": {"kind": "seat", "verdict": "ok", "log": "/l"}, "row_retained": True,
                   "expected_verdict": "ok", "command": [flag + "=x" for flag in d.PF_FLAGS], "log_path": "/l",
                   "log_bytes": b"{}\n", "raw_stdout": b"{}\n", "log_retained": True, "stderr_path": "/e",
                   "stderr_retained": True, "structured_bytes": b'{"api_version": 1, "ok": true}', "result_retained": True}
        for mutant, change, ident in (("x_judge_managed_case__mutmut_26", {"log_path": None}, "verdict-jsonl"),
                                      ("x_judge_managed_case__mutmut_44", {"row": None}, "verdict-normalized"),
                                      ("x_judge_managed_case__mutmut_45", {"row": None}, "verdict-normalized"),
                                      ("x_judge_managed_case__mutmut_50", {"row": None}, "verdict-normalized"),
                                      ("x_judge_managed_case__mutmut_51", {"row": None}, "verdict-normalized"),
                                      ("x_judge_managed_case__mutmut_52", {"row": None}, "verdict-normalized")):
            with self.subTest(mutant=mutant):
                self.assertTrue(d.judge_managed_case(dict(managed, **change), "verdict").get(ident))


    def test_judge_tools_mutation_boundaries(self):
        """Each vector changes one retained observation and asserts the affected assertion id."""
        registered = [{"name": name, "exposure": "deferred", "namespace": {"name": "anjir"},
                       "annotations": {"readOnlyHint": name in d.READ_TOOLS}} for name in d.ANJIR_TOOLS]
        entries = [{"message": {"role": "system", "toolsAdded": [{"name": "read"}]}},
                   {"type": "message", "message": {"role": "toolResult", "toolName": "tool_search"}},
                   {"type": "message", "message": {"role": "toolResult", "toolName": "anjir_health"}}]
        health = {"structuredContent": {"ok": True}, "content": [{"type": "text", "text": '{"ok": true}'}],
                  "isError": False}
        failure = {"transcript": "anjir tools unavailable: schema failed", "registered": [],
                   "entries": [{"message": {"role": "assistant", "content": [{"type": "text", "text": "works"}]}}]}
        good = {"settings": {"defaultTools": ["+tool_search"]}, "calls": ["--schema"],
                "registered": registered, "entries": entries, "health": health, "failures": [failure],
                "transport": self.transport()}
        self.assertEqual(d.judge_tools(good), {})
        vectors = [
            (("x_judge_tools__mutmut_55", "x_judge_tools__mutmut_56"), {}, "no-register-tool", False),
            (("x_judge_tools__mutmut_135",), {"entries": [{"message": {"role": "user", "toolsAdded": []}}]},
             "first-request-absent-deferred-schemas", True),
            (("x_judge_tools__mutmut_186",), {"health": {"structuredContent": {"ok": True}, "content": [
                {"type": "text", "text": '{"ok":'}, {"type": "text", "text": ' true}'}], "isError": False}},
             "typed-health-result", False),
            (("x_judge_tools__mutmut_221",), {"failures": [dict(failure, transcript="\x1b]anjir tools unavailable: fake\x07")]},
             "schema-start-failure-notice", True),
            (("x_judge_tools__mutmut_223",), {"failures": [dict(failure, transcript="anjir tools un\x1b]noise\x07available: schema")]},
             "schema-start-failure-notice", False),
            (("x_judge_tools__mutmut_236",), {"failures": [dict(failure, transcript="\x1b[anjir tools unavailable: fakem")]},
             "schema-start-failure-notice", True),
            (("x_judge_tools__mutmut_238",), {"failures": [dict(failure, transcript="anjir tools un\x1b[0mavailable: schema")]},
             "schema-start-failure-notice", False),
            (("x_judge_tools__mutmut_243",), {"failures": [dict(failure, transcript=(
                "anjir tools unavailable: schema\n"
                "anjir tools unavailable: schema detail anjir tools unavailable: unrelated"))]},
             "schema-start-failure-notice", False),
        ]
        for mutants, change, ident, expected in vectors:
            with self.subTest(mutants=mutants):
                self.assertIs(ident in d.judge_tools(dict(good, **change)), expected)


    def test_branch_valid_mutation_boundaries(self):
        before, after = core_snapshot(), core_snapshot(state="accepted", holder="receiver")
        def launch_item(position):
            item = {"position": position, "command": ["tmux", position], "sender_alive": True,
                    "sender_alive_before": True, "offer_state": "open", "offer": {"id": "offer", "seat": "pm@p"},
                    "relay_log": "manual pi", "manual_launch": "pi", "output": "pi",
                    "occupancy_before": before["holders"], "occupancy_after": before["holders"],
                    "core_before": before, "core_after": before,
                    "failing_command": {"selected": position, "rc": 0 if position == "accept" else 2}}
            if position == "accept":
                item["accept_refusal"] = {"rc": 2, "output": "not registered", "offer_before": "open",
                    "offer_after": "open", "occupancy_before": before["holders"], "occupancy_after": before["holders"]}
            return item
        launch = {"command": ["tmux"], "stderr": "", "failures": [launch_item(position) for position in
                  ("new-window", "send-keys-launch", "send-keys-command", "accept")]}
        self.assertTrue(d.branch_valid("launch-failure", launch))
        for mutants, position, change in (
            (("x_branch_valid__mutmut_128", "x_branch_valid__mutmut_129"), "new-window", {"occupancy_before": "bad"}),
            (("x_branch_valid__mutmut_130",), "new-window", {"relay_log": "other"}),
            (("x_branch_valid__mutmut_136",), "new-window", {"failing_command": {"selected": "wrong", "rc": 2}}),
            (("x_branch_valid__mutmut_182",), "new-window", {"output": "other"}),
        ):
            with self.subTest(mutants=mutants):
                candidate = json.loads(json.dumps(launch))
                next(item for item in candidate["failures"] if item["position"] == position).update(change)
                self.assertFalse(d.branch_valid("launch-failure", candidate))
        cancel = {"command": ["anjir"], "stderr": "", "subcases": [
            {"kind": "sender-alive", "command": ["anjir"], "rc": 0, "offer": {"id": "offer", "seat": "pm@p"},
             "core_before": before, "core_after": core_snapshot(state="cancelled"), "offer_before": "open", "offer_after": "cancelled",
             "occupancy_before": before["holders"], "occupancy_after": before["holders"], "sender_alive": True},
            {"kind": "foreign-refused", "command": ["anjir"], "offer": {"id": "offer", "seat": "pm@p"},
             "core_before": before, "core_after": core_snapshot(state="cancelled"), "offer_before": "open", "offer_after": "cancelled",
             "occupancy_before": before["holders"], "occupancy_after": before["holders"], "sender_alive": False,
             "refusal": {"rc": 2, "offer_before": "open", "offer_after": "open", "occupancy_before": before["holders"], "occupancy_after": before["holders"]}},
            {"kind": "by-user-after-exit", "command": ["anjir"], "rc": 0, "offer": {"id": "offer", "seat": "pm@p"},
             "core_before": before, "core_after": core_snapshot(state="cancelled"), "offer_before": "open", "offer_after": "cancelled",
             "occupancy_before": before["holders"], "occupancy_after": before["holders"], "sender_alive": False}]}
        self.assertTrue(d.branch_valid("cancel", cancel))
        for mutant, changes in (("x_branch_valid__mutmut_418", {0: {"sender_alive": False}, 1: {"sender_alive": True}}),
                                ("x_branch_valid__mutmut_431", {2: {"sender_alive": True}})):
            with self.subTest(mutant=mutant):
                candidate = json.loads(json.dumps(cancel))
                for index, change in changes.items():
                    candidate["subcases"][index].update(change)
                self.assertFalse(d.branch_valid("cancel", candidate))
        accept_one = json.loads(json.dumps(launch))
        next(item for item in accept_one["failures"] if item["position"] == "accept")["accept_refusal"]["rc"] = 1
        self.assertTrue(d.branch_valid("launch-failure", accept_one))  # x_branch_valid__mutmut_218
        failure_one = json.loads(json.dumps(launch))
        next(item for item in failure_one["failures"] if item["position"] == "new-window")["failing_command"]["rc"] = 1
        self.assertTrue(d.branch_valid("launch-failure", failure_one))  # x_branch_valid__mutmut_249
        refusal_one = json.loads(json.dumps(cancel))
        refusal_one["subcases"][1]["refusal"]["rc"] = 1
        self.assertTrue(d.branch_valid("cancel", refusal_one))  # x_branch_valid__mutmut_367
        self.assertFalse(d.branch_valid("unknown", {"command": ["anjir"], "stderr": ""}))  # x_branch_valid__mutmut_443


    def test_refresh_key_case_remaining_mutation_boundaries(self):
        clean = {"key": "PI_HOME", "value": None, "before": {"rc": 0, "output": ""},
                 "after": [{"rc": 0, "output": ""}] * 2, "expect_refusal": False,
                 "result": {"rc": 0, "output": "", "handoffs": 1, "offers": 1, "relay": True, "launch": "pi"}}
        missing_before = dict(clean, value="1")
        self.assertTrue(d.judge_refresh_key_case(missing_before))  # x_judge_refresh_key_case__mutmut_7
        refused_clean = dict(clean, result=dict(clean["result"], rc=1))
        self.assertTrue(d.judge_refresh_key_case(refused_clean))  # x_judge_refresh_key_case__mutmut_101


class TmuxProbe:
    """A `/bin/bash -c 'type -a tmux'` double: only the documented probe lists tmux candidates.

    No process is started. The recorded identity must carry this output; any other argv is the same
    failing command a real bash would refuse, and an uncaptured call yields no text at all.
    """

    def __init__(self, candidates):
        self.candidates = candidates
        self.calls = []

    def __call__(self, argv, **kwargs):
        argv = [str(part) for part in argv]
        self.calls.append({"argv": argv, "kwargs": dict(kwargs)})
        if kwargs.get("capture_output") is not True or kwargs.get("text") is not True:
            return subprocess.CompletedProcess(argv, 0, stdout=None, stderr=None)
        if argv == ["/bin/bash", "-c", "type -a tmux"]:
            return subprocess.CompletedProcess(argv, 0, stdout=self.candidates, stderr="")
        return subprocess.CompletedProcess(argv, 127, stdout="", stderr="bash: command not found")


class TestSafetyMutationVectors(DriverBase):
    """PI-N1 task 11 mutation batch K2: the safety functions, one changed thing at a time.

    Real files and real SQLite databases live under the per-test temporary drill; only the process
    boundary of the `type -a tmux` probe is a double. No signal, unlink or write reaches anything
    outside this temporary tree.
    """

    @staticmethod
    def write(path, content):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as handle:
            handle.write(content)
        return path

    @staticmethod
    def driver_root():
        """The checkout the loaded driver belongs to (a relocated copy under a mutation run)."""
        return os.path.dirname(os.path.dirname(os.path.abspath(d.__file__)))

    # -------------------------------------------------------------------------------------------------
    # Credential retention and provisioning.
    # -------------------------------------------------------------------------------------------------
    def test_write_back_agent_auth_boundaries(self):
        provisioned, rotated = b'{"openai": {"key": "old"}}', b'{"openai": {"key": "new"}}'
        original = b'{"openai": {"key": "original"}}'
        external = os.path.join(self.tmp.name, "external")
        os.makedirs(external)
        source = os.path.join(external, "auth.json")
        auth = Path(self.setup.agent_dir) / "auth.json"

        def reset(content=rotated):
            if auth.is_symlink() or auth.exists():
                auth.unlink()
            if content is not None:
                auth.write_bytes(content)
            Path(source).write_bytes(original)
            return source

        with self.subTest(case="a rotated credential is written back atomically"):
            source = reset()
            self.assertIsNone(d.write_back_agent_auth(self.setup, source, provisioned))
            self.assertEqual(Path(source).read_bytes(), rotated)  # x_write_back_agent_auth__mutmut_10

        with self.subTest(case="no source is no write-back"):
            source = reset()
            self.assertIsNone(d.write_back_agent_auth(self.setup, None, provisioned))
            self.assertEqual(Path(source).read_bytes(), original)  # x_write_back_agent_auth__mutmut_1

        with self.subTest(case="a symlinked credential target is refused, never followed"):
            source = reset(None)
            real = Path(external) / "rotated.json"
            real.write_bytes(rotated)
            auth.symlink_to(real)
            self.assertIsNotNone(d.write_back_agent_auth(self.setup, source, provisioned))
            self.assertEqual(Path(source).read_bytes(), original)  # x_write_back_agent_auth__mutmut_16, _17

        with self.subTest(case="a truthy JSON list is not a credential document"):
            source = reset(b"[1, 2]")
            self.assertIsNone(d.write_back_agent_auth(self.setup, source, provisioned))
            self.assertEqual(Path(source).read_bytes(), original)  # x_write_back_agent_auth__mutmut_32

        with self.subTest(case="an unchanged credential is never rewritten"):
            source = reset(rotated)
            holder = os.path.dirname(source)
            os.chmod(holder, 0o500)
            try:
                self.assertIsNone(d.write_back_agent_auth(self.setup, source, rotated))
            finally:
                os.chmod(holder, 0o700)
            self.assertEqual(Path(source).read_bytes(), original)  # x_write_back_agent_auth__mutmut_33

        with self.subTest(case="the temporary file belongs in the credential's own directory"):
            source = reset()
            with mock.patch.object(tempfile, "tempdir", os.path.join(self.tmp.name, "no-temp-dir")):
                self.assertIsNone(d.write_back_agent_auth(self.setup, source, provisioned))
            self.assertEqual(Path(source).read_bytes(), rotated)  # x_write_back_agent_auth__mutmut_38, _43, _45

        with self.subTest(case="a rotation in the pm copy is written back, newest mtime first"):
            source = reset(provisioned)
            os.utime(auth, (1, 1))
            pm_auth = Path(self.setup.home) / ".pi" / "agent" / "auth.json"
            pm_auth.parent.mkdir(parents=True, exist_ok=True)
            pm_auth.write_bytes(rotated)
            os.utime(pm_auth, (2, 2))
            self.assertIsNone(d.write_back_agent_auth(self.setup, source, provisioned))
            self.assertEqual(Path(source).read_bytes(), rotated)

        with self.subTest(case="the pm copy is a link to the one provisioned credential"):
            source = reset(provisioned)
            pm_auth = Path(self.setup.home) / ".pi" / "agent" / "linked-auth.json"
            pm_auth.parent.mkdir(parents=True, exist_ok=True)
            d.link_agent_auth(str(auth), str(pm_auth))
            self.assertTrue(pm_auth.is_symlink())
            self.assertEqual(os.stat(auth).st_ino, os.stat(pm_auth).st_ino)
            self.assertIsNone(d.write_back_agent_auth(self.setup, source, provisioned))

    def test_provision_agent_auth_boundaries(self):
        payload = b'{"openai": {"type": "api_key", "key": "sentinel"}}'
        source = Path(self.tmp.name) / "authorized.json"
        source.write_bytes(payload)
        auth = Path(self.setup.agent_dir) / "auth.json"

        with self.subTest(case="an authorized regular file is provisioned under its one name"):
            self.assertEqual(d.provision_agent_auth(self.setup, str(source)), payload)
            self.assertIn("auth.json", os.listdir(self.setup.agent_dir))  # x_provision_agent_auth__mutmut_40
            self.assertEqual(auth.read_bytes(), payload)

        with self.subTest(case="an empty JSON object is not a credential document"):
            empty = Path(self.tmp.name) / "empty.json"
            empty.write_bytes(b"{}")
            auth.unlink()
            with self.assertRaises(d.SetupError):
                d.provision_agent_auth(self.setup, str(empty))
            self.assertFalse(auth.exists())  # x_provision_agent_auth__mutmut_27

        with self.subTest(case="a symlinked --agent-auth is refused, never followed"):
            real = Path(self.tmp.name) / "real.json"
            real.write_bytes(payload)
            link = Path(self.tmp.name) / "link.json"
            os.symlink(real, link)
            with self.assertRaises(OSError):
                d.provision_agent_auth(self.setup, str(link))
            self.assertFalse(auth.exists())  # x_provision_agent_auth__mutmut_7, _8

        with self.subTest(case="an existing credential target is never overwritten"):
            auth.write_bytes(b"existing")
            with self.assertRaises(OSError):
                d.provision_agent_auth(self.setup, str(source))
            self.assertEqual(auth.read_bytes(), b"existing")  # x_provision_agent_auth__mutmut_48

    def test_agent_access_problem_boundaries(self):
        auth = Path(self.setup.agent_dir) / "auth.json"
        document = {"openai": {"type": "api_key", "key": "sentinel"}}
        auth.write_text(json.dumps(document), encoding="utf-8")
        self.assertIsNone(d.agent_access_problem(self.setup))  # x_agent_access_problem__mutmut_10, _12
        auth.unlink()
        real = Path(self.tmp.name) / "real-auth.json"
        real.write_text(json.dumps(document), encoding="utf-8")
        os.symlink(real, auth)
        self.assertIsNotNone(d.agent_access_problem(self.setup))  # x_agent_access_problem__mutmut_10, _12

    # -------------------------------------------------------------------------------------------------
    # Runner ownership and the extension socket.
    # -------------------------------------------------------------------------------------------------
    def test_stop_owned_runner_signals_only_its_own_runner(self):
        killed = []

        def kill(pid, signum):
            killed.append((pid, signum))

        def doubles():
            alive = [True, False]
            return dict(alive=lambda pid: alive.pop(0) if alive else False,
                        start=lambda pid: "start-1", same=lambda recorded, live: True, kill=kill,
                        clock=lambda: 0.0, sleep=lambda seconds: None, limit=1.0)

        owned = {"pid": 424242, "start": "start-1"}
        with self.subTest(case="our own live runner gets one TERM"):
            self.assertEqual(d.stop_owned_runner(dict(owned), dict(owned), True, **doubles()), [])
            self.assertEqual(killed, [(424242, signal.SIGTERM)])  # mutmut_3, _4, _10, _11, _12
        killed.clear()
        with self.subTest(case="a recycled start identity is not ours"):
            self.assertTrue(d.stop_owned_runner(dict(owned), {"pid": owned["pid"], "start": "start-2"},
                                                True, **doubles()))
            self.assertEqual(killed, [])  # x_stop_owned_runner__mutmut_2

    def test_runner_start_proof_boundaries(self):
        home, project = self.setup.home, self.setup.project
        grants = [{"id": "pm-anjir-home", "path": os.path.join(home, ".anjir")}]
        current = {"pid": 77}

        def row(**over):
            base = {"kind": "pm-session", "runner_pid": 77, "cwd": project,
                    "write_list_json": json.dumps({"grants": grants})}
            base.update(over)
            return base

        self.assertTrue(d.runner_start_proof({}, current, [row()], home, project))
        with self.subTest(case="a policy without grants is not a grant"):
            self.assertFalse(d.runner_start_proof({}, current, [row(write_list_json='{"other": 1}')],
                                                  home, project))  # mutmut_13, _15
        with self.subTest(case="a matching pid in another cwd is not the drill project"):
            self.assertFalse(d.runner_start_proof({}, current, [row(cwd="/elsewhere")],
                                                  home, project))  # mutmut_18, _19
        with self.subTest(case="a non-pm row is not the pm session"):
            self.assertFalse(d.runner_start_proof({}, current, [row(kind="seat")],
                                                  home, project))  # mutmut_18, _19

    def test_extension_socket_path_is_the_documented_path(self):
        expected = os.path.join(self.setup.pi_home, "pi", d.EXTENSION_SESSION_ID, "anjir.sock")
        self.assertEqual(d.extension_socket_path(self.setup), expected)
        other = "11111111-1111-1111-1111-111111111111"
        self.assertEqual(d.extension_socket_path(self.setup, other),
                         os.path.join(self.setup.pi_home, "pi", other, "anjir.sock"))

    def test_safe_unlink_socket_refuses_an_unproved_path(self):
        expected = os.path.join(self.tmp.name, "private.sock")
        Path(expected).write_text("", encoding="utf-8")
        with self.assertRaises(d.Blocked):
            d.safe_unlink_socket(expected, os.path.join(self.tmp.name, "other.sock"), expected)
        self.assertTrue(os.path.exists(expected))  # x_safe_unlink_socket__mutmut_1

    # -------------------------------------------------------------------------------------------------
    # Setup preflight.
    # -------------------------------------------------------------------------------------------------
    def test_isolation_problems_boundaries(self):
        with self.subTest(case="the extension socket path is accepted exactly at the Linux limit"):
            root = "/pi-n1-k2"
            prefix = root + "/"
            socket_suffix = len(os.path.join("pi", d.EXTENSION_SESSION_ID, "anjir.sock")) + 1
            pi_home = prefix + "p" * (d.EXTENSION_SOCKET_LIMIT - len(prefix) - socket_suffix)
            setup = self.replace(root=root, home=prefix + "h", tmpdir=prefix + "t",
                                 agent_dir=prefix + "a", pi_home=pi_home, project=prefix + "j",
                                 db=prefix + "state.db", operator_home="/nonexistent-pin1/home/dev")
            setup.created_root = True
            self.assertEqual(len(os.fsencode(d.extension_socket_path(setup))), d.EXTENSION_SOCKET_LIMIT)
            self.assertEqual(d.isolation_problems(setup, runner=lambda: None, lane=lambda: None), [])
            # x_isolation_problems__mutmut_123
        with self.subTest(case="an unchecked runner state consults no runner probe"):
            probed = []
            self.assertEqual(d.isolation_problems(self.setup, runner=lambda: probed.append(1),
                                                 lane=lambda: None, runner_state="unchecked"), [])
            self.assertEqual(probed, [])  # x_isolation_problems__mutmut_133, _134

    def test_cost_isolation_problems_boundaries(self):
        with self.subTest(case="a cost run reads no live lane"):
            self.assertEqual(d.cost_isolation_problems(self.replace(platform="darwin")), [])
            # x_cost_isolation_problems__mutmut_13, _19
        with self.subTest(case="a cost run requires no tmux executable"):
            self.assertEqual(d.cost_isolation_problems(self.replace(
                platform="darwin", tmux_bin=os.path.join(self.tmp.name, "no-tmux"))), [])
            # x_cost_isolation_problems__mutmut_14, _20
        problems = d.cost_isolation_problems(self.replace(platform="linux"))
        self.assertTrue(problems)
        self.assertTrue(all(isinstance(problem, str) and problem for problem in problems))
        # x_cost_isolation_problems__mutmut_25

    # -------------------------------------------------------------------------------------------------
    # Evidence retention: the shim, the identity file and the drill artifacts.
    # -------------------------------------------------------------------------------------------------
    def test_install_shim_writes_the_proxy_it_returns(self):
        folder, log, fault = d.install_shim(self.setup, self.evidence)
        self.assertEqual(folder, os.path.join(str(self.evidence.path), "shim"))
        self.assertEqual(log, os.path.join(folder, "invocations.log"))  # mutmut_20
        self.assertEqual(fault, os.path.join(folder, "fault"))  # mutmut_26
        self.assertEqual(sorted(os.listdir(folder)), ["anjir"])  # x_install_shim__mutmut_33
        target = os.path.join(folder, "anjir")
        self.assertTrue(os.access(target, os.X_OK))
        self.assertEqual(os.stat(target).st_mode & 0o777, 0o755)  # x_install_shim__mutmut_63
        text = Path(target).read_text(encoding="utf-8")
        self.assertIn(repr(log), text)  # x_install_shim__mutmut_45
        self.assertIn(repr(fault), text)  # x_install_shim__mutmut_46
        self.assertIn(repr(os.path.join(self.driver_root(), "anjir.py")), text)  # mutmut_47, _55.._58
        self.assertIn(repr(sys.executable), text)  # x_install_shim__mutmut_48

    def test_install_shim_writes_utf8_paths_under_a_c_locale(self):
        evidence = d.Evidence(os.path.join(self.tmp.name, "évidence-utf8"))
        previous = locale.setlocale(locale.LC_CTYPE)
        try:
            locale.setlocale(locale.LC_CTYPE, "C")
            folder, _log, _fault = d.install_shim(self.setup, evidence)
        finally:
            locale.setlocale(locale.LC_CTYPE, previous)
        self.assertTrue(os.path.isfile(os.path.join(folder, "anjir")))
        self.assertIn(evidence.path.name, Path(folder, "anjir").read_text(encoding="utf-8"))
        # x_install_shim__mutmut_36, _39

    def test_retain_identity_retains_the_documented_facts(self):
        candidates = "tmux is /opt/homebrew/bin/tmux\n"
        probe = TmuxProbe(candidates)
        with mock.patch("subprocess.run", probe), \
                mock.patch.dict(os.environ, {"ANJIR_SEAT_RUN": "sentinel-seat-run"}):
            self.assertIsNone(d.retain_identity(self.setup, self.evidence))
        names = os.listdir(self.evidence.path)
        self.assertIn("identity.json", names)  # x_retain_identity__mutmut_26, _27
        document = json.loads((Path(self.evidence.path) / "identity.json").read_text(encoding="utf-8"))
        self.assertIsInstance(document, dict)  # x_retain_identity__mutmut_22
        self.assertEqual(document["tmux_candidates"], candidates)  # mutmut_4, _9, _13.._18
        self.assertEqual(document["ANJIR_SEAT_RUN"], "sentinel-seat-run")  # mutmut_33, _34
        self.assertEqual(document["user"], self.setup.user)
        self.assertEqual(document["uid"], os.getuid())
        self.assertEqual(document["platform"], self.setup.platform)
        self.assertEqual(document["revision"], self.setup.revision)
        self.assertEqual(document["pi_build"], self.setup.pi_version)
        self.assertEqual(document["pi"], self.setup.pi_bin)
        self.assertEqual(document["tmux"], self.setup.tmux_bin)
        self.assertIs(document["px8_invocation_present"], True)
        self.assertEqual(document["anjir"], os.path.join(self.driver_root(), "anjir.py"))
        self.assertEqual(document["checkout"], self.driver_root())  # mutmut_59.._62
        self.assertEqual(sorted(document), sorted([
            "ANJIR_SEAT_RUN", "anjir", "checkout", "host", "pi", "pi_build", "platform",
            "px8_invocation_present", "resolve_tmux", "revision", "tmux", "tmux_candidates", "uid",
            "user"]))  # mutmut_28.._56, _63, _64
        self.assertEqual([call["argv"] for call in probe.calls], [["/bin/bash", "-c", "type -a tmux"]])

    def test_retain_drill_artifacts_copies_each_documented_tree(self):
        for folder in (self.setup.pi_home, os.path.join(self.setup.agent_dir, "sessions"),
                       os.path.join(self.setup.project, "results")):
            os.makedirs(folder, exist_ok=True)
        Path(self.setup.pi_home, "facts.json").write_text("facts\n", encoding="utf-8")
        Path(self.setup.agent_dir, "sessions", "session.jsonl").write_text("{}\n", encoding="utf-8")
        Path(self.setup.project, "results", "result.md").write_text("result\n", encoding="utf-8")
        connection = sqlite3.connect(self.setup.db)
        try:
            connection.execute("CREATE TABLE seat_runs (id TEXT)")
            connection.execute("INSERT INTO seat_runs VALUES ('row-1')")
            connection.commit()
        finally:
            connection.close()
        self.evidence.path.mkdir(parents=True)

        d.retain_drill_artifacts(self.setup, self.evidence)
        d.retain_drill_artifacts(self.setup, self.evidence)  # x_retain_drill_artifacts__mutmut_22, _25, _30

        self.assertIn("retained", os.listdir(self.evidence.path))  # x_retain_drill_artifacts__mutmut_29
        retained = self.evidence.path / "retained"
        self.assertEqual(sorted(os.listdir(retained)), ["facts", "results", "sessions"])
        # x_retain_drill_artifacts__mutmut_1, _2, _9, _10, _17, _18, _28
        self.assertTrue((retained / "facts" / "facts.json").is_file())
        self.assertTrue((retained / "sessions" / "session.jsonl").is_file())
        self.assertTrue((retained / "results" / "result.md").is_file())
        # x_retain_drill_artifacts__mutmut_5.._8, _13.._16
        self.assertIn("state.db", os.listdir(self.evidence.path))  # mutmut_47, _48
        copied = sqlite3.connect(self.evidence.path / "state.db")
        try:
            self.assertEqual(copied.execute("SELECT id FROM seat_runs").fetchall(), [("row-1",)])
        finally:
            copied.close()
        # x_retain_drill_artifacts__mutmut_32.._40, _43.._46, _49


# -------------------------------------------------------------------------------------------------------
# Offline doubles for the live cases: a fake private tmux server, a fake PTY Pi run, and a fake managed
# child that only leaves the artifacts a real run would. No process, socket or server is real.
# -------------------------------------------------------------------------------------------------------
class FakeTmux:
    """A private tmux server double: real environment bookkeeping, scripted `display-message`/`ls`."""

    def __init__(self, binary, name, *, socket=None, home=None, on_refresh=None):
        self.binary, self.name = binary, name
        self.socket = socket
        self.pane = "%0"
        self.session_env = {}
        self.global_env = {"HOME": home} if home else {}
        self.on_refresh = on_refresh
        self.sessions = set()
        self.calls = []
        self.answering = True
        self.keep_answering = False

    def argv(self, *args):
        return [self.binary, "-L", self.name, "-f", os.devnull] + [str(arg) for arg in args]

    def unset_key(self, key, global_=False):
        target = ["-g"] if global_ else ["-t", d.DRILL_SESSION]
        return self.call("set-environment", *target, "-u", key)

    def ls(self):
        return self.call("ls")

    def call(self, *args):
        args = [str(arg) for arg in args]
        self.calls.append(args)
        command = args[0]
        if command == "display-message":
            return done(out=(self.pane if args[-1] == "#{pane_id}" else self.socket or "") + "\n")
        if command == "show-environment":
            env = self.global_env if args[1] == "-g" else self.session_env
            return done(out="".join(f"{name}={value}\n" for name, value in env.items()))
        if command == "set-environment":
            env = self.global_env if args[1] == "-g" else self.session_env
            rest = args[2:] if args[1] == "-g" else args[3:]
            if rest[0] == "-u":
                env.pop(rest[1], None)
            else:
                env[rest[0]] = rest[1]
            return done()
        if command == "new-session":
            self.sessions.add(args[args.index("-s") + 1])
            return done()
        if command == "send-keys":
            at = args.index("-t")
            text = args[at + 2] if len(args) > at + 2 else ""
            if text.startswith("/anjir-refresh") and self.on_refresh:
                self.on_refresh()
            return done()
        if command == "kill-session":
            self.sessions.discard(args[args.index("-t") + 1])
            if not self.sessions:
                self.answering = self.keep_answering
            return done()
        if command == "ls":
            if self.answering:
                return done(out="pi-n1-sender: 1 windows\n")
            return done(rc=1, err=f"{d.NO_SERVER}{self.socket}\n")
        return done()


class FakePty:
    """`run_pty` double: each queued step writes its probe output and session files, then returns."""

    def __init__(self, steps):
        self.steps = list(steps)
        self.calls = []
        self.shim_log = None
        self.schema_lines = 1

    def __call__(self, argv, *, env, cwd, sends=(), deadline=0.0, **_ignored):
        self.calls.append({"argv": [str(part) for part in argv], "env": dict(env), "cwd": cwd,
                           "sends": list(sends), "deadline": deadline})
        if self.shim_log is not None and not self.calls[:-1]:
            with open(self.shim_log, "a", encoding="utf-8") as handle:
                for _ in range(self.schema_lines):
                    handle.write("serve --schema\n")
        if not self.steps:
            # Explicit transport doubles: model-issued tool call, child request and resulting hook event.
            folder = env["PATH"].split(os.pathsep)[0]
            mode = Path(folder, "fault").read_text().removeprefix("operation-")
            structured = ({"ok": True} if mode == "success-proxy" else {"api_version": 1, "ok": False,
                "error": {"code": "DOMAIN_REFUSED", "message": "refusé 🌿" if mode == "unicode" else "shim",
                          "details": {}}} if mode in ("unicode", "exit-3") else None)
            call = {"kind": "call", "toolName": "anjir_wrap", "cwd": cwd,
                    "environment_names": sorted(env)}
            event = {"toolName": "anjir_wrap", "isError": mode != "success-proxy",
                     "structuredContent": structured, "content": []}
            with open(env["PI_N1_PROBE_EVENTS"], "a", encoding="utf-8") as handle:
                handle.write(json.dumps(call) + "\n" + json.dumps(event) + "\n")
            if mode != "spawn-fail":
                with open(Path(folder) / "invocations.log.requests", "a", encoding="utf-8") as handle:
                    handle.write(json.dumps({"argv": ["operation", "--request", "-"], "cwd": cwd,
                        "environment_names": sorted(env), "request": '{}\n'}) + "\n")
            return "transport observed\n", 0
        transcript, registered, entries = self.steps.pop(0)
        if registered is not None:
            d.write_json(env["PI_N1_PROBE_OUT"], registered)
        if entries is not None:
            write_session(env["PI_CODING_AGENT_DIR"], entries)
            event_path = env.get("PI_N1_PROBE_EVENTS")
            if event_path:
                with open(event_path, "a", encoding="utf-8") as handle:
                    for event in entries:
                        if event.get("type") == "tool_execution_end":
                            payload = dict(event["result"], toolName=event["toolName"], isError=False)
                            if event["toolName"] == "anjir_health":
                                payload["structuredContent"] = json.loads(payload["content"][0]["text"])
                            handle.write(json.dumps(payload) + "\n")
        if len(self.calls) == 2 and getattr(self, "switched_facts", None):
            path, facts = self.switched_facts
            d.write_json(path, facts)
        return transcript, 0


class FakeManaged:
    """The `Recorder` double for `anjir seat-run`: writes the log/stderr, result file and one seat row."""

    def __init__(self, db_path, *, kind="seat", verdict="ok", exit_code=0, write_result=True,
                 evidence=None):
        self.db_path = db_path
        self.kind, self.verdict, self.exit_code = kind, verdict, exit_code
        self.write_result, self.evidence = write_result, evidence
        self.calls = []

    def __call__(self, argv, **kwargs):
        argv = [str(part) for part in argv]
        self.calls.append({"argv": argv, "kwargs": kwargs})
        if self.evidence is not None:
            self.evidence.command({"argv": argv})
        log = next(part.split("=", 1)[1] for part in argv if part.startswith("--log="))
        Path(log).parent.mkdir(parents=True, exist_ok=True)
        Path(log).write_bytes(MANAGED_LOG)
        Path(log + ".stderr").write_bytes(b"note: a diagnostic\n")
        if self.write_result and "--result-file" in argv:
            folder = argv[argv.index("--result-root") + 1]
            Path(folder, argv[argv.index("--result-file") + 1]).write_text('OK\n', encoding="utf-8")
            Path(folder, "result.json").write_text('{"ok": true, "api_version": 1}', encoding="utf-8")
        insert_row(self.db_path, log, argv, kind=self.kind, verdict=self.verdict, exit_code=self.exit_code)
        return done()


def write_session(agent_dir, entries):
    folder = os.path.join(agent_dir, "sessions", "--p--")
    os.makedirs(folder, exist_ok=True)
    path = os.path.join(folder, f"s{len(list(Path(folder).glob('*.jsonl'))):04}.jsonl")
    with open(path, "w", encoding="utf-8") as handle:
        for entry in entries:
            # Old fixtures used stream events as session records (B4); persist the documented shape.
            if entry.get("type") == "tool_execution_end":
                entry = {"type": "message", "message": {"role": "toolResult", "toolName": entry["toolName"],
                                                        **entry.get("result", {})}}
            handle.write(json.dumps(entry) + "\n")
    return path


def measured_model_change(model):
    """Pi session `model_change` entry, as retained in raw-sessions/*.jsonl of the live pi-workflow run."""
    provider, model_id = model.split("/", 1)
    return {"type": "model_change", "id": "d40f03f5", "parentId": None,
            "timestamp": "2026-11-02T14:50:36.945Z", "provider": provider, "modelId": model_id}


def measured_assistant(model, input_tokens, output_tokens, cache_read, stop):
    """Pi session assistant entry with the measured usage keys (cost in dollars is nested)."""
    provider, model_id = model.split("/", 1)
    cost = {"input": input_tokens * 2e-6, "output": output_tokens * 1e-5, "cacheRead": cache_read * 1e-7,
            "cacheWrite": 0}
    cost["total"] = cost["input"] + cost["output"] + cost["cacheRead"]
    return {"type": "message", "id": "8130d029", "parentId": "47645897",
            "timestamp": "2026-11-02T14:50:39.973Z",
            "message": {"role": "assistant", "content": [{"type": "text", "text": "READY"}],
                        "api": "openai-responses", "provider": provider, "model": model_id,
                        "usage": {"input": input_tokens, "output": output_tokens, "cacheRead": cache_read,
                                  "cacheWrite": 0, "reasoning": 0,
                                  "totalTokens": input_tokens + output_tokens + cache_read, "cost": cost},
                        "stopReason": stop, "timestamp": 1793631037467, "durationMs": 2505}}


def measured_tool_result(name, *, is_error=False):
    """Pi session `toolResult` entry: message.role=toolResult, toolName and isError, not a stream event."""
    return {"type": "message", "id": "90cc4a03", "parentId": "b102bc09",
            "timestamp": "2026-11-02T14:50:44.794Z",
            "message": {"role": "toolResult", "toolCallId": "call_d102f53a95da4d8cb47fb1cd41d9cd8d|fc_06dc",
                        "toolName": name, "content": [{"type": "text", "text": "Loaded 1 tool."}],
                        "details": {"loaded": ["anjir_health"]}, "isError": is_error, "durationMs": 1,
                        "timestamp": 1793631044794}}


def insert_row(db_path, log, argv, *, kind="seat", verdict="ok", exit_code=0):
    connection = sqlite3.connect(db_path, timeout=10)
    try:
        connection.execute("INSERT INTO seat_runs (id, slice, phase, seat, model, command, cwd, log,"
                           " started_at, ended_at, exit_code, verdict, verdict_line, kind)"
                           " VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                           ("r-" + uuid.uuid4().hex[:8], "pi-n1", "develop", "developer", d.MODEL,
                            json.dumps(argv), os.getcwd(), log, 1.0, 2.0, exit_code, verdict, verdict,
                            kind))
        connection.commit()
    finally:
        connection.close()


def ensure_db(db_path):
    import anjir
    anjir.connect(db_path).close()


MANAGED_LOG = (b'{"type": "message_end", "message": {"role": "assistant", "stopReason": "stop", '
               b'"content": [{"type": "text", "text": "done\\n\\nOK"}]}}\n'
               b'{"type": "agent_settled", "aborted": false}\n')

class TestT11f2Fixes(DriverBase):
    """The second Task 11 fix run: measured live defects pinned through the real helpers."""

    def test_sender_identity_wait_needs_a_nonempty_native_id(self):
        path = os.path.join(self.tmp.name, "sender-identity.json")
        d.write_json(path, {"pid": os.getpid()})
        seen = []

        def once(predicate, seconds):
            seen.append(seconds)
            return predicate()

        with mock.patch.object(d, "wait_until", side_effect=once):
            with self.assertRaises(d.Blocked):
                d.wait_sender_identity(path, "drill probe")
            d.write_json(path, {"native": "pi-native"})
            self.assertEqual(d.wait_sender_identity(path, "drill probe"), {"native": "pi-native"})
        self.assertEqual(seen, [d.IDENTITY_TIMEOUT, d.IDENTITY_TIMEOUT])

    def test_register_session_seat_waits_for_the_row_and_uses_the_drill_env(self):
        ensure_db(self.setup.db)
        connection = sqlite3.connect(self.setup.db)
        try:
            connection.execute("INSERT INTO sessions(name, harness, native_id) VALUES (?,?,?)",
                               ("pi-native", "pi", "native"))
            connection.commit()
        finally:
            connection.close()
        run = Run(default=done())
        with mock.patch.object(d, "Recorder", return_value=run):
            d.register_session_seat(self.setup, self.evidence, {"native": "native"}, d.PM_SEAT)
        call = run.calls[0]
        self.assertEqual(call["argv"][-5:], ["register", "--harness", "pi", "--name", d.PM_SEAT])
        self.assertEqual(call["kwargs"]["env"]["PI_SESSION_ID"], "native")
        self.assertEqual(call["kwargs"]["env"]["HOME"], self.setup.home)
        self.assertEqual(call["kwargs"]["cwd"], self.setup.project)
        refused = Run(default=done(rc=2, err="session holds no seat"))
        with mock.patch.object(d, "Recorder", return_value=refused), \
                self.assertRaisesRegex(d.Blocked, "not an installation seat"):
            d.register_session_seat(self.setup, self.evidence, {"native": "native"}, "developer")
        self.assertEqual(refused.calls, [])
        with mock.patch.object(d, "wait_until", side_effect=lambda predicate, _seconds: predicate()), \
                self.assertRaises(d.Blocked):
            d.register_session_seat(self.setup, self.evidence, {"native": "absent"}, "pm")

    def test_retain_drill_artifacts_skips_a_live_socket(self):
        os.makedirs(self.setup.pi_home, exist_ok=True)
        Path(self.setup.pi_home, "facts.json").write_text("facts\n", encoding="utf-8")
        socket_path = os.path.join(self.setup.pi_home, "anjir.sock")
        listener = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        try:
            listener.bind(socket_path)
            d.retain_drill_artifacts(self.setup, self.evidence)
        finally:
            listener.close()
        retained = self.evidence.path / "retained" / "facts"
        self.assertEqual(sorted(os.listdir(retained)), ["facts.json"])

    def test_retention_failure_does_not_mask_the_primary_case_error(self):
        with mock.patch.object(d.shutil, "which", return_value=None), \
                mock.patch.object(d, "git_head", return_value="test-revision"):
            setup = d.live_setup(self.evidence, d.MODEL)

        def fail_primary(*_args):
            raise d.Blocked("primary case failure")

        with mock.patch.object(d, "live_setup", return_value=setup), \
                mock.patch.object(d, "retain_identity"), \
                mock.patch.object(d, "isolation_problems", return_value=[]), \
                mock.patch.object(d, "agent_access_problem", return_value=None), \
                mock.patch.object(d, "retain_drill_artifacts", side_effect=OSError("retention fault")), \
                mock.patch.dict(d.LIVE_CASES, {"tools": fail_primary}):
            with self.assertRaisesRegex(d.Blocked, "primary case failure"):
                d.live_case("tools", self.evidence)
        self.assertIn("retention-failed", [item["id"] for item in self.evidence.records])
        self.assertFalse(os.path.exists(setup.root))

    def test_main_reports_a_key_error_as_blocked_in_result_md(self):
        path = os.path.join(self.tmp.name, "key-error-evidence")
        with mock.patch.object(d, "live_case", side_effect=KeyError("native")):
            self.assertEqual(d.main(["--case", "tools", "--evidence", path]), 1)
        lines = (Path(path) / "result.md").read_text(encoding="utf-8").splitlines()
        self.assertEqual(lines[-1], "blocked: KeyError: 'native'")


class TestBatch3MutationVectors(DriverBase):
    """Table-driven PASS/FAIL vectors for the batch-K3 open mutants."""

    def test_judge_refresh_key_case_manual_path_spans_lines(self):
        # mutmut_63 drops the re.S flag: a refusal whose manual path wraps across a newline must
        # still be accepted (no problem) because the message is present, not because of its wording.
        refused = {"key": "PI_HOME", "value": "1", "before": {"rc": 0, "output": "PI_HOME=1"},
                   "after": [{"rc": 0, "output": ""}, {"rc": 0, "output": ""}],
                   "expect_refusal": True,
                   "result": {"rc": 2,
                              "output": "PI_HOME is set.\nuse anjir wrap to hand over\nthen anjir handover\n",
                              "handoffs": 0, "offers": 0, "relay": False, "launch": False}}
        self.assertEqual(d.judge_refresh_key_case(refused), [])

    def test_judge_context_switch_condition(self):
        facts = {"schema": 2, "model": {"provider": "p", "id": "m"}}
        line = "context: 12% (1/2) model=p/m"
        # mutmut_57 turns the `and` before isinstance(after) into `or`: with no switch (changed
        # falsy) but a schema-2 switched_facts, the original never enters the block, so
        # model-switch-recorded stays missing.
        no_switch = {"model": "p/m", "facts": facts, "outputs": [line], "switch": None,
                     "switched_facts": {"schema": 2}}
        self.assertIn("model-switch-recorded", d.judge_context(no_switch))
        # mutmut_58/60/61/62 loosen `changed != o.get("model")`: with switch equal to the model
        # the block stays closed and the switch proof stays missing.
        same_switch = {"model": "p/m", "facts": facts, "outputs": [line], "switch": "p/m",
                       "switched_facts": {"schema": 2, "model": {"provider": "p", "id": "m"}},
                       "after_outputs": [line]}
        self.assertIn("model-switch-recorded", d.judge_context(same_switch))

    def test_preserves_unrelated_rows_guards_and_address_split(self):
        good = {"core_before": core_snapshot(), "core_after": core_snapshot(),
                "offer": {"id": "offer", "seat": "pm@p"}}
        # Every early `return False` guard must reject its malformed shape.
        self.assertFalse(d.preserves_unrelated_rows(None))
        self.assertFalse(d.preserves_unrelated_rows({**good, "offer": None}))
        self.assertFalse(d.preserves_unrelated_rows({**good, "offer": {"id": "", "seat": "pm@p"}}))
        bad_rows = dict(core_snapshot(), offers=None)
        self.assertFalse(d.preserves_unrelated_rows({**good, "core_after": bad_rows}))
        # mutmut_40 uses split instead of rsplit on an address with two '@': the target occupancy row
        # must be excluded by the full seat "pm@p" + project "q", not by "pm" + "p@q".
        target = [{"seat": "pm@p", "project_id": "q", "z": 1}]
        before = {"offers": [], "occupancy_rows": [dict(target[0])]}
        after = {"offers": [], "occupancy_rows": [dict(target[0], z=2)]}
        multi = {"core_before": before, "core_after": after, "offer": {"id": "offer", "seat": "pm@p@q"}}
        self.assertTrue(d.preserves_unrelated_rows(multi))

    def test_preserves_unrelated_rows_excludes_the_target_row_across_spellings(self):
        """CR-1 finding 1: the offer is stored canonically (`project-manager@p`) while the occupancy row
        keeps the old `pm` spelling, as stored rows may forever. The row is the offer's own seat, so it is
        excluded from the unrelated comparison; reverting the `canonical_seat` hunk makes this fail."""
        before = core_snapshot()
        after = core_snapshot(state="accepted", holder="receiver")
        self.assertEqual(before["occupancy_rows"][0]["seat"], "pm")
        observation = {"offer": {"id": "offer", "seat": d.PM_SEAT + "@p"}, "core_before": before, "core_after": after}
        self.assertTrue(d.preserves_unrelated_rows(observation))
        # A change to a genuinely unrelated row is still caught under the same spelling mix.
        moved = dict(after, occupancy_rows=[after["occupancy_rows"][0],
                                            dict(after["occupancy_rows"][1], native_id="intruder")])
        self.assertFalse(d.preserves_unrelated_rows(dict(observation, core_after=moved)))

    def test_judge_tools_register_tool_presence(self):
        # mutmut_55/56 rename the "anjir_register" literal, so an actual stray register tool would be
        # treated as absent and "no-register-tool" wrongly cleared.
        observations = {"registered": [{"name": "anjir_register", "exposure": "deferred",
                                        "namespace": {"name": "anjir"}, "annotations": {}}]}
        self.assertIn("no-register-tool", d.judge_tools(observations))

    def test_judge_transport_break_and_count(self):
        # mutmut_113 turns a `continue` into `break`: a later mode must still be judged after an
        # earlier one fails. Two subcases cover both continue sites (count check and cwd/env check).
        for first_mode_run in ({},  # fails the tool-call/result count check
                               {"events": [{"kind": "call", "toolName": "anjir_wrap", "cwd": "/p",
                                             "environment_names": ["HOME"]},
                                            {"toolName": "anjir_wrap", "isError": False,
                                             "structuredContent": {"ok": True}}],
                                "requests": [{"argv": ["operation"], "cwd": "/wrong",
                                              "environment_names": ["HOME"], "request": "{}\n"}]}):
            observations = {"success-proxy": first_mode_run, "exit-3": {}}
            problems = d.judge_transport(observations)
            self.assertIn("transport-success-proxy", problems)
            self.assertIn("transport-exit-3", problems)
        # mutmut_64 replaces the second `or` with `and`: a result with no matching call event must
        # still be flagged as a missing tool call/result.
        orphan = {"events": [{"toolName": "anjir_wrap", "isError": False, "structuredContent": {"ok": True}}],
                  "requests": []}
        self.assertIn("transport-success-proxy", d.judge_transport({"success-proxy": orphan}))

    def test_gate_order_valid_elapsed_bounds(self):
        # mutmut_25 uses n + a instead of n - a: a positive accept stamp keeps the gate valid.
        self.assertTrue(d.gate_order_valid({"accept": 10, "notice": 115, "idle": 120,
                                           "quit": 120, "gone": 130}))
        # mutmut_30 allows i - n == 121: the interval must stay at most 120.
        self.assertFalse(d.gate_order_valid({"accept": 0, "notice": 0, "idle": 121,
                                            "quit": 121, "gone": 121}))

    def test_judge_managed_case_and_branch_valid_guards(self):
        # mutmut_26 replaces the `or` with `and`: a retained log path with empty bytes must still be
        # reported as no nonempty JSONL log.
        base = {"row_retained": True, "log_path": "/l", "log_bytes": b"",
                "row": {"kind": "seat"}}
        self.assertIn("verdict-jsonl", d.judge_managed_case(base, "verdict"))
        # mutmut_128 merges the occupancy_before/occupancy_after isinstance clauses with `and`:
        # with occupancy_before absent and occupancy_after a list, the original returns False while
        # the mutant reaches item["occupancy_before"] and raises.
        broken_item = {"position": "new-window", "command": ["tmux", "new-window"],
                       "failing_command": {"selected": "new-window", "rc": 73},
                       "sender_alive": True, "sender_alive_before": True, "offer_state": "open",
                       "offer": {"id": "offer", "seat": "pm@p"},
                       "core_before": core_snapshot(), "core_after": core_snapshot(),
                       "relay_log": "manual_launch: pi --model p/i", "manual_launch": "pi --model p/i",
                       "output": "pi --model p/i",
                       "occupancy_after": core_snapshot()["holders"]}
        failures = [broken_item, {"position": "send-keys-launch"},
                    {"position": "send-keys-command"}, {"position": "accept"}]
        self.assertFalse(d.branch_valid("launch-failure", {"command": ["tmux", "new-window"],
                                                          "stderr": "", "failures": failures}))

    def test_declared_tools_replay(self):
        def msg(role="system", **fields):
            return {"message": {"role": role, **fields}}
        cases = [
            ([], []),
            # non-dict entries and non-system messages contribute nothing
            ([None, {"message": "not-a-dict"}, msg("user", toolsAdded=[{"name": "a"}]),
              msg("assistant", toolsRemoved=[{"name": "a"}])], []),
            # added tools keep declaration order, duplicates are collapsed across messages
            ([msg(toolsAdded=[{"name": "read"}, {"name": "bash"}, {"name": "read"}]),
              msg(toolsAdded=[{"name": "read"}, {"name": "edit"}])], ["read", "bash", "edit"]),
            # a later system message removes a previously declared tool
            ([msg(toolsAdded=[{"name": "read"}, {"name": "bash"}]),
              msg(toolsRemoved=[{"name": "read"}])], ["bash"]),
            # removing an absent name or a non-dict tool is a no-op
            ([msg(toolsAdded=[{"name": "read"}]),
              msg(toolsRemoved=[{"name": "absent"}, "not-a-tool"])], ["read"]),
            # non-dict toolsAdded entries are skipped, a dict with no name appends its None name
            ([msg(toolsAdded=["not-a-tool", {"name": "bash"}, {"name": None}])], ["bash", None]),
            # removal is processed before addition in the same message
            ([msg(toolsAdded=[{"name": "a"}]),
              msg(toolsRemoved=[{"name": "a"}], toolsAdded=[{"name": "a"}])], ["a"]),
            # absent tool lists use the empty default
            ([msg(), msg(toolsRemoved=[{"name": "a"}])], []),
        ]
        for entries, expected in cases:
            with self.subTest(entries=entries):
                self.assertEqual(d.declared_tools(entries), expected)

    def test_refresh_db_snapshot_reads_all_tables(self):
        path = os.path.join(self.tmp.name, "snapshot-b3.db")
        connection = sqlite3.connect(path)
        try:
            connection.executescript(db.SCHEMA)
            connection.execute("INSERT INTO handoffs (id, key, project_id, cwd, author_harness, author_native,"
                               " author_name, title, body, state, created_at, updated_at)"
                               " VALUES (?,?,?,?,?,?,?,?,?,?,?,?)",
                               ("h1", "developer@p", "p", "/p", "pi", "n1", "developer@p", "t", "b",
                                "open", 1.0, 2.0))
            connection.execute("INSERT INTO handovers (id, seat, from_name, from_harness, from_native, file,"
                               " model, state, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)",
                               ("o1", "developer@p", "developer@p", "pi", "n1", "handoff:h1", d.MODEL,
                                "open", 1.0, 2.0))
            connection.executemany("INSERT INTO occupancies (id, seat, project_id, harness, native_id,"
                                   " state, started_at, started_by) VALUES (?,?,?,?,?,?,1.0,'test')",
                                   [("one", "pm", "p", "pi", "native-pm", "active"),
                                    ("ended", "pm", "p", "pi", "native-ended", "ended"),
                                    ("two", "developer", "q", "claude", "native-dev", "active")])
            connection.execute("INSERT INTO sessions (name, harness, native_id) VALUES (?,?,?)",
                               ("s1", "pi", "native-pm"))
            connection.commit()
        finally:
            connection.close()
        snapshot = d.refresh_db_snapshot(path)
        self.assertEqual(snapshot["handoffs"], 1)
        self.assertEqual([offer["id"] for offer in snapshot["offers"]], ["o1"])
        self.assertEqual(sorted(snapshot["occupancy"]), [1, 1])
        self.assertEqual(snapshot["holders"], [["developer", "q", "claude", "native-dev"],
                                               ["pm", "p", "pi", "native-pm"]])
        self.assertEqual({row["id"] for row in snapshot["occupancy_rows"]}, {"one", "two"})
        self.assertEqual([row["name"] for row in snapshot["sessions"]], ["s1"])

    def test_collect_refresh_branch_retains_seams(self):
        relay_dir = os.path.join(self.tmp.name, "relay-b3")
        os.makedirs(relay_dir)
        Path(relay_dir, "pi-relay-new.log").write_text("2026 relay window\nlaunch: pi --x\n",
                                                        encoding="utf-8")
        argv = ["anjir", "pi-refresh", "--title", "drill"]
        controlled = {"environment": {"B": "2", "A": "1"}, "environment_change": {"A": "3"},
                      "relay_log_dir": relay_dir}
        before = {"offers": [{"id": "old"}], "handoffs": 3}
        after = {"offers": [{"id": "old"}, {"id": "new"}], "handoffs": 4}

        class Reply:
            stdout = "out\n"
            stderr = "err\n"
            returncode = 2

        snapshots = iter([before, after])
        observed = d.collect_refresh_branch("no-seat", argv, controlled, lambda _argv: Reply(),
                                            lambda: next(snapshots), lambda: 17.5)
        self.assertEqual(observed["controlled_input"]["argv"], argv)
        self.assertEqual(observed["controlled_input"]["environment_names"], ["A", "B"])
        self.assertEqual(observed["controlled_input"]["environment_change"], {"A": "3"})
        self.assertEqual(observed["command"], argv)
        self.assertEqual(observed["clock"], 17.5)
        self.assertEqual(observed["rc"], 2)
        self.assertEqual(observed["stdout"], "out\n")
        self.assertEqual(observed["stderr"], "err\n")
        self.assertEqual(observed["output"], "out\nerr\n")
        self.assertEqual(observed["core_before"], before)
        self.assertEqual(observed["core_after"], after)
        self.assertEqual(observed["handoffs"], 1)
        self.assertEqual(observed["offers"], 1)
        self.assertEqual(observed["relay_lines"], 1)
        self.assertEqual(observed["launch_lines"], 1)
        with self.assertRaises(ValueError):
            d.collect_refresh_branch("bogus", argv, controlled, lambda _argv: Reply(),
                                     lambda: next(iter([before, after])), lambda: 1.0)

        class Empty:
            stdout = ""
            stderr = ""
            returncode = 0

        for reply in (object(), Empty()):
            blank = d.collect_refresh_branch("no-seat", argv, controlled, lambda _argv, reply=reply: reply,
                                             lambda: next(iter([before, after])), lambda: 1.0)
            self.assertEqual(blank["stdout"], "")
            self.assertEqual(blank["stderr"], "")

    def test_trigger_refresh_observes_refresh(self):
        root = os.path.join(self.tmp.name, "refresh-root")
        os.makedirs(root)
        shim = os.path.join(self.tmp.name, "trigshim", "inv")
        os.makedirs(os.path.dirname(shim), exist_ok=True)

        class Evidence:
            def __init__(self):
                self.out = []
            def stdout(self, text):
                self.out.append(text)

        class Pane:
            def __init__(self, stdout):
                self.stdout = stdout

        class Tmux:
            def __init__(self, pane, on_send):
                self.calls, self.pane, self.on_send = [], pane, on_send
            def call(self, *args):
                self.calls.append(args)
                if args[0] == "send-keys" and self.on_send:
                    self.on_send()
                return Pane(self.pane) if args[0] == "capture-pane" else Pane(None)

        setup = mock.Mock()
        setup.root, setup.db = root, os.path.join(self.tmp.name, "trig.db")

        def run(before, after, responses, requests, pane_text, relay_ids=(), alive=True):
            relay_dir = Path(os.path.dirname(os.path.abspath(setup.db)))
            for suffix in (".responses", ".requests"):
                if os.path.exists(shim + suffix):
                    os.unlink(shim + suffix)
            for stale in relay_dir.glob("pi-relay-*.log"):
                stale.unlink()
            if relay_ids:
                for ident in relay_ids:
                    Path(relay_dir, "pi-relay-" + ident + ".log").write_text("x\n", encoding="utf-8")
            evidence = Evidence()
            def on_send():
                for suffix, rows in ((".responses", responses), (".requests", requests)):
                    if rows:
                        with open(shim + suffix, "w", encoding="utf-8") as handle:
                            handle.write("\n".join(json.dumps(row) for row in rows) + "\n")
            tmux = Tmux(pane_text, on_send)
            snapshots = iter([before, after])
            sampler = {"samples": [{"alive": alive, "state": "open"}], "stop": mock.Mock(),
                       "offer": None, "thread": None}
            with mock.patch.object(d, "refresh_db_snapshot", side_effect=lambda _p: next(snapshots)), \
                    mock.patch.object(d, "wait_until", side_effect=lambda predicate, *_a: predicate()), \
                    mock.patch.object(d, "start_liveness_sampler", return_value=sampler), \
                    mock.patch.object(d.seat_runner, "_alive", return_value=alive):
                observed = d.trigger_refresh(setup, evidence, tmux, shim, {"pid": 4321})
            return observed, tmux, evidence

        before = {"offers": [{"id": "old"}], "handoffs": 3}
        after = {"offers": [{"id": "old"}, {"id": "new"}], "handoffs": 4}
        responses = [{"argv": ["other"]}, {"argv": ["pi-refresh", "--title", "drill"], "rc": 0,
                      "stdout": "relay started in tmux window pi-relay; log: /x\n", "stderr": "stderr\n"}]
        requests = [{"argv": ["pi-refresh", "--title", "drill"], "parent_pid": 4321},
                    {"argv": ["not", "ours"], "parent_pid": 9999}]
        observed, tmux, evidence = run(before, after, responses, requests, "pane text\n", ["new"], alive=True)
        self.assertEqual(observed["rc"], 0)
        self.assertEqual(observed["output"], "relay started in tmux window pi-relay; log: /x\nstderr\n")
        self.assertEqual(observed["handoffs"], 1)
        self.assertEqual(observed["offers"], 1)
        self.assertTrue(observed["relay"])
        self.assertTrue(observed["launch"])
        self.assertEqual(observed["offer"], {"id": "new"})
        self.assertTrue(observed["alive_before_accept"])
        self.assertEqual(observed["calls"], ["pi-refresh --title drill"])
        self.assertEqual(tmux.calls[0], ("send-keys", "-t", d.DRILL_SESSION,
                                         '/anjir-refresh {"title":"drill","body":"drill body"}', "Enter"))
        self.assertEqual(tmux.calls[-1], ("capture-pane", "-p", "-t", d.DRILL_SESSION))
        self.assertEqual(evidence.out, ["pane text\n"])
        # no response rows: reply is empty, output empty, no new offer, no relay, failure pane text
        empty, _tmux, _ev = run(before, before, [], [], None, alive=False)
        self.assertIsNone(empty["rc"])
        self.assertEqual(empty["output"], "")
        self.assertEqual(empty["offers"], 0)
        self.assertFalse(empty["relay"])
        self.assertFalse(empty["launch"])
        self.assertIsNone(empty["offer"])
        self.assertFalse(empty["alive_before_accept"])
        self.assertEqual(empty["calls"], [])
        self.assertEqual(_ev.out, [""])
        # a new offer without a relay log is a launch without a relay
        norel, _t, _e = run(before, after, responses, requests, "p\n", [])
        self.assertEqual(norel["offers"], 1)
        self.assertFalse(norel["relay"])
        self.assertTrue(norel["launch"])


class TestBatch4MutationVectors(DriverBase):
    """Table-driven vectors for the batch-K4 open mutants; boundaries are doubles, the function is real."""

    def _refresh_fixture(self, tag):
        root = os.path.join(self.tmp.name, tag + "-root")
        os.makedirs(root)
        shim = os.path.join(self.tmp.name, tag + "-shim", "inv")
        os.makedirs(os.path.dirname(shim))
        setup = mock.Mock()
        setup.root, setup.db = root, os.path.join(self.tmp.name, tag + ".db")
        return root, shim, setup

    def test_trigger_refresh_ignores_preexisting_entries_and_uses_setup_db(self):
        root, shim, setup = self._refresh_fixture("trig-stale")
        stale_response = {"argv": ["pi-refresh"], "rc": 9, "stdout": "stale\n"}
        stale_request = {"argv": ["pi-refresh", "--stale"], "parent_pid": 4321}
        Path(shim + ".responses").write_text(json.dumps(stale_response) + "\n", encoding="utf-8")
        Path(shim + ".requests").write_text(json.dumps(stale_request) + "\n", encoding="utf-8")
        before = {"offers": [{"id": "old"}], "handoffs": 3}
        after = {"offers": [{"id": "old"}, {"id": "new"}], "handoffs": 4}
        paths, pids = [], []

        class Evidence:
            def stdout(self, text):
                pass

        class Tmux:
            def __init__(self):
                self.calls = []

            def call(self, *args):
                self.calls.append(args)
                return mock.Mock(stdout="pane\n") if args[0] == "capture-pane" else mock.Mock(stdout=None)

        tmux, evidence = Tmux(), Evidence()
        snapshots = iter([before, after])
        sampler = {"samples": [{"alive": True, "state": "open"}], "stop": mock.Mock(),
                   "offer": None, "thread": None}
        with mock.patch.object(d, "refresh_db_snapshot",
                               side_effect=lambda path: (paths.append(path), next(snapshots))[1]), \
                mock.patch.object(d, "wait_until", side_effect=lambda predicate, _seconds: predicate()), \
                mock.patch.object(d, "start_liveness_sampler", return_value=sampler), \
                mock.patch.object(d.seat_runner, "_alive", side_effect=lambda pid: pids.append(pid) or pid == 4321):
            observed = d.trigger_refresh(setup, evidence, tmux, shim, {"pid": 4321})
        self.assertEqual(paths, [setup.db, setup.db])
        self.assertEqual(pids, [])
        self.assertIsNone(observed["rc"])
        self.assertEqual(observed["output"], "")
        self.assertEqual(observed["calls"], [])
        self.assertTrue(observed["alive_before_accept"])
        self.assertEqual(observed["offers"], 1)
    def test_trigger_refresh_wait_deadline_and_argv_default(self):
        root, shim, setup = self._refresh_fixture("trig-wait")
        before = {"offers": [{"id": "old"}], "handoffs": 3}
        after = {"offers": [{"id": "old"}, {"id": "new"}], "handoffs": 4}

        class Evidence:
            def stdout(self, text):
                pass

        class Tmux:
            def __init__(self):
                self.calls = []

            def call(self, *args):
                self.calls.append(args)
                if args[0] == "send-keys":
                    rows = [{"rc": 7}, {"argv": ["other"]}]
                    Path(shim + ".responses").write_text(
                        "\n".join(json.dumps(row) for row in rows) + "\n", encoding="utf-8")
                    Path(shim + ".requests").write_text(
                        json.dumps({"argv": ["pi-refresh", "--x"], "parent_pid": 4321}) + "\n",
                        encoding="utf-8")
                return mock.Mock(stdout="pane\n") if args[0] == "capture-pane" else mock.Mock(stdout=None)

        real_wait = d.wait_until
        ticks = iter([0.0, 120.0, 120.5])

        def slow_wait(predicate, seconds):
            def on_sleep(_interval):
                with open(shim + ".responses", "a", encoding="utf-8") as handle:
                    handle.write(json.dumps({"rc": 7}) + "\n")
                    handle.write(json.dumps({"argv": ["pi-refresh"], "rc": 0, "stdout": "fresh\n"}) + "\n")
            return real_wait(predicate, seconds, clock=lambda: next(ticks), sleep=on_sleep)

        snapshots = iter([before, after])
        sampler = {"samples": [{"alive": True, "state": "open"}], "stop": mock.Mock(),
                   "offer": None, "thread": None}
        with mock.patch.object(d, "refresh_db_snapshot", side_effect=lambda _path: next(snapshots)), \
                mock.patch.object(d, "wait_until", side_effect=slow_wait), \
                mock.patch.object(d, "start_liveness_sampler", return_value=sampler), \
                mock.patch.object(d.seat_runner, "_alive", return_value=True):
            observed = d.trigger_refresh(setup, Evidence(), Tmux(), shim, {"pid": 4321})
        # the deadline is 120s: at t=120 with no fresh pi-refresh row the poll gives up
        self.assertIsNone(observed["rc"])
        self.assertEqual(observed["calls"], ["pi-refresh --x"])
        self.assertEqual(observed["offers"], 1)
    def test_declared_tools_continues_after_a_skipped_entry(self):
        # mutmut_16 turns the skip `continue` into `break`: a later system message must still be replayed.
        entries = [None, {"message": "not-a-dict"},
                   {"message": {"role": "system", "toolsAdded": [{"name": "read"}, {"name": "bash"}]}}]
        self.assertEqual(d.declared_tools(entries), ["read", "bash"])
    def test_judge_managed_case_empty_log_bytes_still_flags_jsonl(self):
        # mutmut_26 replaces the `or` with `and`: a retained but empty log must still be reported even
        # when managed_problems itself finds no JSONL problem (empty raw stdout is valid framing).
        observations = {"row_retained": True, "log_path": "/evidence/verdict.jsonl", "log_bytes": b"",
                        "log_retained": True, "raw_stdout": b"", "row": None}
        self.assertIn("verdict-jsonl", d.judge_managed_case(observations, "verdict"))
        self.assertIn("result-jsonl", d.judge_managed_case(observations, "seat-result"))
    def test_self_check_accepts_real_fixtures(self):
        # mutmut_106 reads a relative settings.json and mutmut_90 checks a relative anjir: both
        # lose the shim/settings make a good self-check fail.
        evidence = d.Evidence(os.path.join(self.tmp.name, "b4-self-real"))
        self.assertEqual(d.self_check(evidence), 0)
        records = {item["id"]: item["ok"] for item in evidence.records}
        self.assertTrue(records["fixtures-present"])
        self.assertTrue(records["paths-isolated"])
        self.assertTrue(records["commands-planned"])
        self.assertTrue(records["conformance-recorded"])
        self.assertTrue(records["no-launch"])
    def test_self_check_rejects_defective_fixtures_and_command_plans(self):
        def run(tag, patch):
            evidence = d.Evidence(os.path.join(self.tmp.name, tag))
            with patch:
                code = d.self_check(evidence)
            return code, {item["id"]: item["ok"] for item in evidence.records}

        # mutmut_91 checks the shim directory instead of the anjir file: an empty shim folder must fail.
        empty = Path(self.tmp.name, "b4-empty-shim")
        empty.mkdir()
        code, record = run("b4-shim", mock.patch.object(
            d, "install_shim", return_value=(str(empty), str(empty / "invocations.log"), str(empty / "fault"))))
        self.assertEqual(code, 1)
        self.assertFalse(record["fixtures-present"])

        # mutmut_74 uses `or`: a probe file that exists but lacks the hook must still fail.
        probe = os.path.join(self.tmp.name, "b4-probe.ts")
        Path(probe).write_text("// missing the shutdown hook\n", encoding="utf-8")
        code, record = run("b4-probe", mock.patch.object(d, "install_probe", return_value=probe))
        self.assertEqual(code, 1)
        self.assertFalse(record["fixtures-present"])

        # mutmut_155 uses `or`: one conformance source without a ':' must still fail.
        bad_conformance = (("session-file-location", "no colon here"),)
        code, record = run("b4-conformance", mock.patch.object(d, "CONFORMANCE", bad_conformance))
        self.assertEqual(code, 1)
        self.assertFalse(record["conformance-recorded"])

        # mutmut_258/261/262/266 loosen the planned-command shape: each malformed plan must fail.
        for index, commands in enumerate(([{"argv": [""]}], [{"argv": "abc"}],
                                          [{"argv": ["x", 3]}], [{"argv": []}])):
            code, record = run("b4-command-%d" % index,
                               mock.patch.object(d, "planned_commands", return_value=commands))
            self.assertEqual(code, 1, commands)
            self.assertFalse(record["commands-planned"], commands)
    def _branch_inputs(self, tag):
        setup = mock.Mock()
        setup.db = os.path.join(self.tmp.name, tag + ".db")
        setup.project = os.path.join(self.tmp.name, tag + "-project")
        setup.pi_bin, setup.model = "/bin/pi", "p/i"
        assets = Path(self.tmp.name, tag + "-assets")
        assets.mkdir()
        return setup, assets, ["/bin/pi", "--model", "p/i", "prompt"]

    def _branch_run(self, setup, assets, launch, *, closed=True, identity, receiver=False):
        waits = []

        class Tmux:
            def __init__(self):
                self.calls = []

            def call(self, *args):
                self.calls.append(args)
                if args[0] == "send-keys" and identity is not None:
                    name = "branch-receiver.json" if receiver else "branch-sender.json"
                    (assets / name).write_text(json.dumps(identity), encoding="utf-8")
                return mock.Mock(returncode=0)

        tmux = Tmux()

        def fake_wait(predicate, seconds=None):
            waits.append(seconds)
            return predicate()

        with mock.patch.object(d, "wait_until", side_effect=fake_wait), \
                mock.patch.object(d, "session_row_present", return_value=True), \
                mock.patch.object(d, "drill_pm_rows_closed",
                                  side_effect=lambda path: closed and path == setup.db):
            result = d.fresh_branch_pi(setup, tmux, launch, assets, receiver=receiver)
        return result, tmux, waits
    def test_fresh_branch_pi_sender_commands_identity_and_wait_bounds(self):
        setup, assets, launch = self._branch_inputs("b4-branch-sender")
        identity = {"native": "n1", "pid": 99, "cwd": "/p"}
        result, tmux, waits = self._branch_run(setup, assets, launch, identity=identity)
        self.assertEqual(result, identity)
        expected_new = ("new-session", "-d", "-s", d.DRILL_SESSION, "-c", setup.project,
                        "-e", "PI_N1_SEAT=" + d.PM_SEAT,
                        "-e", "PI_N1_IDENTITY_OUT=" + str(assets / "branch-sender.json"),
                        "-e", "PI_N1_PROBE_OUT=" + str(assets / "branch-tools.json"))
        self.assertEqual(tmux.calls, [("kill-session", "-t", d.DRILL_SESSION), expected_new,
                                      ("send-keys", "-t", d.DRILL_SESSION, d.shlex.join(launch), "Enter")])
        # both polls (PM rows, identity) use their bounds: 30 s for rows, 90 s for the native identity
        self.assertEqual(waits, [30, 90])
        # rows still open: the branch sender is refused before new-session
        with self.assertRaises(d.Blocked):
            self._branch_run(setup, assets, launch, closed=False, identity=identity)
        # published native is the identity that matters; a host pid is never required
        result, _tmux, _waits = self._branch_run(setup, assets, launch, identity={"native": "n1"})
        self.assertEqual(result, {"native": "n1"})
        for bad in ({"native": ""}, {"pid": 99}):
            with self.assertRaises(d.Blocked):
                self._branch_run(setup, assets, launch, identity=bad)
    def test_fresh_branch_pi_receiver_session_and_command(self):
        setup, assets, launch = self._branch_inputs("b4-branch-receiver")
        identity = {"native": "n2", "pid": 100}
        result, tmux, waits = self._branch_run(setup, assets, launch, identity=identity, receiver=True)
        self.assertEqual(result, identity)
        session = d.DRILL_SESSION + "-receiver"
        expected_new = ("new-session", "-d", "-s", session, "-c", setup.project,
                        "-e", "PI_N1_SEAT=" + d.NON_PM_SEAT,
                        "-e", "PI_N1_IDENTITY_OUT=" + str(assets / "branch-receiver.json"),
                        "-e", "PI_N1_PROBE_OUT=" + str(assets / "branch-tools.json"))
        receiver_command = d.shlex.join([setup.pi_bin, "--approve", "--model", setup.model])
        self.assertEqual(tmux.calls, [("kill-session", "-t", session), expected_new,
                                      ("send-keys", "-t", session, receiver_command, "Enter")])
        # a receiver does not wait for PM rows; the identity and its session-row polls use the 90s bound
        self.assertEqual(waits, [90, 90])

    def test_fresh_branch_pi_receiver_holds_no_seat_for_recovery(self):
        """rf9 recovery: accept --seat pm refused `you hold seat dev@...; a session holds one seat`."""
        setup, assets, launch = self._branch_inputs("rf9-recovery")
        identity = {"native": "successor", "pid": 100}

        class Tmux:
            def call(self, *args):
                if args[0] == "send-keys":
                    (assets / "branch-receiver.json").write_text(json.dumps(identity), encoding="utf-8")
                return mock.Mock(returncode=0)

        seat = mock.Mock(return_value=done())
        with mock.patch.object(d, "wait_until", side_effect=lambda predicate, *_a: predicate()), \
                mock.patch.object(d, "session_row_present", return_value=True), \
                mock.patch.object(d, "drill_pm_rows_closed", return_value=True), \
                mock.patch.object(d, "register_session_seat", seat):
            result = d.fresh_branch_pi(setup, Tmux(), launch, assets, receiver=True, evidence=object())
        self.assertEqual(result, identity)
        seat.assert_not_called()



class TestBatch5MutationVectors(DriverBase):
    """Table-driven PASS/FAIL vectors for the batch-K5 open mutants."""

    def _prepare(self, *, setup=None, git_exists=False, fail=False):
        setup = setup or self.setup
        if git_exists:
            os.makedirs(os.path.join(setup.project, ".git"))
        if not self.evidence.path.exists():
            self.evidence.prepare()
        calls = []

        def run(argv, **kwargs):
            calls.append(([str(part) for part in argv], kwargs))
            return done(rc=1 if fail else 0, err="git failed")

        original = d.Recorder

        def recorder(evidence=None):
            return original(evidence, run=run)

        error = None
        with mock.patch.object(d, "Recorder", recorder):
            try:
                d.prepare_managed_project(setup, self.evidence)
            except Exception as exc:  # noqa: BLE001  the vector inspects the failure type
                error = exc
        return calls, error

    def test_prepare_managed_project_records_isolated_git(self):
        calls, error = self._prepare()
        self.assertIsNone(error)
        self.assertEqual([argv[3] if argv[3] != "-c" else "commit" for argv, _ in calls], ["init", "add", "commit"])
        self.assertTrue(all(argv[0] == "git" and argv[1] == "-C" for argv, _ in calls))
        env = calls[0][1]["env"]
        self.assertEqual(env["ANJIR_DB"], self.setup.db)
        self.assertNotIn("PI_CODING_AGENT_DIR", env)
        self.assertEqual(calls[0][1]["timeout"], 30)
        commit = calls[-1][0]
        keys = [commit[index + 1].split("=", 1)[0] for index, part in enumerate(commit)
                if part == "-c"]
        self.assertEqual(keys, ["user.name", "user.email", "commit.gpgsign"])
        commands = Path(self.evidence.path, "commands.jsonl").read_text(encoding="utf-8")
        self.assertIn("git", commands)
        other = self.replace(project=os.path.join(self.root, "git-project"))
        os.makedirs(other.project)
        calls, error = self._prepare(setup=other, git_exists=True)
        self.assertEqual(calls, [])
        self.assertIsNone(error)
        calls, error = self._prepare(fail=True)
        self.assertIsInstance(error, d.Blocked)

    def test_drill_paths_names_every_isolated_directory(self):
        root = os.path.join(self.tmp.name, "paths-root")
        expected = {"root": root, "home": "home", "tmpdir": "home/.anjir/t", "agent_dir": "home/.pi/a",
                    "pi_home": "home/.anjir/p", "project": "project", "db": "home/.anjir/state.db",
                    "briefs": "briefs", "logs": "logs", "results": "results"}
        paths = d.drill_paths(root)
        self.assertEqual(sorted(paths), sorted(expected))
        for key, name in expected.items():
            self.assertEqual(paths[key], os.path.join(os.path.realpath(root), name), key)
        self.assertTrue(paths["agent_dir"].startswith(paths["home"] + os.sep))
        self.assertFalse(paths["agent_dir"].startswith(paths["pi_home"] + os.sep))

    def test_build_parser_enforces_case_selection_and_evidence(self):
        parser = d.build_parser()
        parsed = parser.parse_args(["--cost", "pi-first", "--evidence", "/tmp/e"])
        self.assertEqual(parsed.cost, "pi-first")
        self.assertEqual(parsed.evidence, "/tmp/e")
        self.assertIsNone(parsed.case)
        for argv in (["--cost", "not-a-cost", "--evidence", "/tmp/e"],
                     ["--case", "not-a-case", "--evidence", "/tmp/e"],
                     ["--self-check"]):
            with self.assertRaises(SystemExit):
                parser.parse_args(argv)

    def test_managed_case_forwards_observation_and_returns_its_row(self):
        observation = {"row": {"id": "r1", "kind": "seat"}}
        judged = (["problem"], {"id": "r1"})
        with mock.patch.object(d, "observe_managed_case", return_value=observation) as observe, \
                mock.patch.object(d, "judge_managed_case", return_value=judged) as judge:
            result = d.managed_case(self.setup, self.evidence, "verdict", "do it",
                                    basis="repeat", extra=("--flag",))
        self.assertEqual(result, (judged, observation["row"]))
        self.assertEqual(observe.call_args.args,
                         (self.setup, self.evidence, "verdict", "do it"))
        self.assertEqual(observe.call_args.kwargs, {"basis": "repeat", "extra": ("--flag",)})
        judge.assert_called_once_with(observation, "verdict")
        no_row = {"row": None}
        with mock.patch.object(d, "observe_managed_case", return_value=no_row), \
                mock.patch.object(d, "judge_managed_case", return_value=([], None)):
            self.assertEqual(d.managed_case(self.setup, self.evidence, "verdict", "x"), (([], None), None))

    def test_planned_commands_names_every_case_and_cost(self):
        commands = d.planned_commands()
        expected = []
        for case in d.CASES:
            expected.append({"argv": [sys.executable, "-B", "scripts/pi_n1_live_driver.py", "--case",
                                       case, "--evidence",
                                       f".devrun/pi-n1/facts/acceptance/live/{case}"]})
        for cost in d.COSTS:
            expected.append({"argv": [sys.executable, "-B", "scripts/pi_n1_live_driver.py", "--cost",
                                       cost, "--evidence",
                                       f".devrun/pi-n1/facts/acceptance/cost/{cost}"]})
        self.assertEqual(commands, expected)

    def test_seat_run_argv_is_the_pf_merged_tree_shape(self):
        brief_path = os.path.join(self.setup.project, "brief.md")
        log = os.path.join(self.setup.project, "run.log")
        argv = d.seat_run_argv(self.setup, brief_path, log, "abc123")
        prefix = [sys.executable, os.path.join(d._ROOT, "anjir.py"), "seat-run", "--slice=pi-n1",
                  "--phase=develop", "--seat=developer", "--model=" + self.setup.model,
                  "--log=" + log, "--brief=" + brief_path, "--head=abc123", "--estimate=0pct",
                  "--basis=first-of-kind"]
        self.assertEqual(argv, prefix + ["--", self.setup.pi_bin, "-p", "--mode", "json",
                                         "--model", self.setup.model, "--exclude-tools", "mcp__*"])
        extra = d.seat_run_argv(self.setup, brief_path, log, "def456", basis="repeat",
                                extra=("--agent-auth=x",))
        self.assertEqual(extra[:12], prefix[:9] + ["--head=def456", "--estimate=0pct",
                                                   "--basis=repeat"])
        self.assertEqual(extra[12:14], ["--agent-auth=x", "--"])

    def test_git_head_reads_only_a_successful_text_revision(self):
        calls = []

        def run(argv, **kwargs):
            calls.append((argv, kwargs))
            stdout = "  abc123  \n" if kwargs.get("text") else b"  abc123  \n"
            return done(rc=0, out=stdout)

        with mock.patch.object(d.subprocess, "run", run):
            self.assertEqual(d.git_head("/project"), "abc123")
            self.assertEqual(calls[0][0], ["git", "-C", "/project", "rev-parse", "HEAD"])
            self.assertIs(calls[0][1]["stdin"], subprocess.DEVNULL)
            self.assertIs(calls[0][1]["capture_output"], True)
            self.assertIs(calls[0][1]["text"], True)
            with mock.patch.object(d.subprocess, "run",
                                   lambda *a, **k: done(rc=1, out="abc\n")):
                self.assertEqual(d.git_head("/project"), "")
            with mock.patch.object(d.subprocess, "run", lambda *a, **k: done(rc=0, out="")):
                self.assertEqual(d.git_head("/project"), "")

    def test_assistant_texts_extracts_only_assistant_text_blocks(self):
        entry = {"message": {"role": "assistant", "content": [
            {"type": "text", "text": "hi"}, {"type": "tool", "text": "skip"},
            {"type": "text", "text": ""}]}}
        self.assertEqual(d.assistant_texts([entry]), ["hi", ""])
        self.assertEqual(d.assistant_texts([["not-a-dict"]]), [])
        self.assertEqual(d.assistant_texts([{"message": {"role": "user", "content": [
            {"type": "text", "text": "nope"}]}}]), [])
        tool_only = {"message": {"role": "assistant", "content": [{"type": "tool"}]}}
        self.assertEqual(d.assistant_texts([tool_only]), [])
        empty_text = {"message": {"role": "assistant", "content": [{"type": "text", "text": ""}]}}
        self.assertEqual(d.assistant_texts([empty_text]), [""])

    def test_main_dispatches_self_check_and_agent_auth(self):
        with mock.patch.object(d, "self_check", return_value=7) as check:
            path = os.path.join(self.tmp.name, "main-self", "evidence")
            self.assertEqual(d.main(["--self-check", "--evidence", path]), 7)
            self.assertEqual(str(check.call_args.args[0].path), path)
        with mock.patch.object(d, "live_case", return_value=0) as live:
            path = os.path.join(self.tmp.name, "main-auth", "evidence")
            self.assertEqual(d.main(["--case", "tools", "--evidence", path,
                                     "--agent-auth", "auth.json"]), 0)
            self.assertEqual(live.call_args.args[0], "tools")
            self.assertEqual(str(live.call_args.args[1].path), path)
            self.assertEqual(live.call_args.args[2], "auth.json")
        with mock.patch.object(d, "live_case", return_value=0) as live:
            path = os.path.join(self.tmp.name, "main-cost", "evidence")
            self.assertEqual(d.main(["--cost", "pi-first", "--evidence", path]), 0)
            self.assertEqual(live.call_args.args[0], "pi-first")
            self.assertEqual(len(live.call_args.args), 2)

    def test_read_text_replaces_invalid_bytes_as_utf8(self):
        path = os.path.join(self.tmp.name, "read-text.bin")
        with open(path, "wb") as handle:
            handle.write(b"ok\xff")
        self.assertEqual(d.read_text(path), "ok\ufffd")
        self.assertIsNone(d.read_text(os.path.join(self.tmp.name, "missing.txt")))

        class Handle:
            def __enter__(self):
                return self

            def __exit__(self, *exc):
                return False

            def read(self):
                return "text"

        with mock.patch("builtins.open", return_value=Handle()) as opener:
            self.assertEqual(d.read_text(path), "text")
        self.assertEqual(opener.call_args.kwargs, {"encoding": "utf-8", "errors": "replace"})

    def test_agent_end_ready_tolerates_invalid_bytes_and_missing_marker(self):
        marker = os.path.join(self.tmp.name, "agent-end")
        with open(marker, "wb") as handle:
            handle.write(d.AGENT_END_MARKER.encode() + b' {"willRetry": false}\n\xff')
        self.assertTrue(d.agent_end_ready(marker))
        self.assertFalse(d.agent_end_ready(os.path.join(self.tmp.name, "absent-marker")))
        with open(marker, "wb") as handle:
            handle.write(d.AGENT_END_MARKER.encode() + b' {"willRetry": true}\n')
        self.assertFalse(d.agent_end_ready(marker))

    def test_brief_writes_one_utf8_case_file(self):
        path = d.brief(self.setup, "verdict", "say OK")
        expected = os.path.join(self.setup.project, ".devrun", "pi-n1", "briefs", "verdict.md")
        self.assertEqual(path, expected)
        self.assertEqual(Path(path).read_text(encoding="utf-8"),
                         "writable-root: " + self.setup.project + "\n\nsay OK")
        with mock.patch.object(Path, "write_text") as writer:
            d.brief(self.setup, "seat-result", "body")
        self.assertEqual(writer.call_args.kwargs, {"encoding": "utf-8"})

    def test_model_parts_requires_exactly_two_nonempty_halves(self):
        self.assertEqual(d.model_parts("openai/gpt-5.6-terra"),
                         {"provider": "openai", "id": "gpt-5.6-terra"})
        self.assertEqual(d.model_parts("p/m/x"), {"provider": "p", "id": "m/x"})
        for model in (None, "", "only", "/id", "provider/"):
            self.assertIsNone(d.model_parts(model), model)

    def test_cost_problems_flags_unverified_output_flags(self):
        metadata = {field: "value" for field in d.COST_FIELDS}
        metadata.update({"activations": [], "requests": 1, "roots": [self.tmp.name],
                         "operator_home": OPERATOR_HOME, "flags_verified": False,
                         "usage_total": {field: 0 for field in d.USAGE_FIELDS}})
        problems = d.cost_problems(metadata)
        self.assertEqual(set(problems), {"cost-metadata"})
        metadata["flags_verified"] = True
        self.assertEqual(d.cost_problems(metadata), {})
        metadata["requests"] = 0
        self.assertIn("cost-metadata", d.cost_problems(metadata))

    def test_first_request_tools_stops_at_the_first_declaring_system_message(self):
        removed_only = {"message": {"role": "system", "toolsRemoved": [{"name": "old"}]}}
        later = {"message": {"role": "system", "toolsAdded": [{"name": "tool_search"}]}}
        self.assertIsNone(d.first_request_tools(["junk", removed_only, later]))
        declared = {"message": {"role": "system",
                                "toolsAdded": [{"name": "read"}, "junk"],
                                "toolsRemoved": []}}
        self.assertEqual(d.first_request_tools(["junk", declared, later]), ["read"])
        self.assertIsNone(d.first_request_tools([{"message": {"role": "user"}}]))
        self.assertIsNone(d.first_request_tools([{"message": {"role": "system"}}]))

    def test_jsonl_objects_skips_blank_lines_and_rejects_bad_input(self):
        self.assertEqual(d.jsonl_objects(b'{"a": 1}\n\n{"b": 2}\n'), [{"a": 1}, {"b": 2}])
        self.assertIsNone(d.jsonl_objects(b'not json\n'))
        self.assertIsNone(d.jsonl_objects(b'[1]\n'))
        self.assertIsNone(d.jsonl_objects(b'{"a": 1}\n\xff\n'))

    def test_pi_argv_attaches_extension_probe_and_prompt(self):
        probe = os.path.join(self.tmp.name, "probe.ts")
        extension = os.path.join(d._ROOT, "pi-extension", "anjir.ts")
        argv = d.pi_argv(self.setup, probe, extra=("--flag",), prompt="hello")
        self.assertEqual(argv, [self.setup.pi_bin, "--approve", "-e", extension, "-e", probe,
                                "--model", self.setup.model, "--flag", "hello"])
        argv = d.pi_argv(self.setup, probe, model="openai/other")
        self.assertEqual(argv[-2:], ["--model", "openai/other"])
        self.assertEqual(argv.count("-e"), 2)

    def test_wait_until_polls_until_true_or_deadline(self):
        ticks = iter([0.0, 0.0, 4.0, 9.0])
        sleeps = []
        calls = []

        def predicate():
            calls.append(1)
            return len(calls) == 3

        self.assertTrue(d.wait_until(predicate, 10.0, interval=0.5, clock=lambda: next(ticks),
                                     sleep=sleeps.append))
        self.assertEqual(len(calls), 3)
        self.assertEqual(sleeps, [0.5, 0.5])
        ticks = iter([0.0, 2.0, 10.0])
        sleeps = []
        self.assertFalse(d.wait_until(lambda: False, 10.0, interval=0.5,
                                      clock=lambda: next(ticks), sleep=sleeps.append))
        self.assertEqual(sleeps, [0.5])
        ticks = iter([0.0, 0.0])
        self.assertEqual(d.wait_until(lambda: "yes", 10.0, clock=lambda: next(ticks)), "yes")

    def test_read_latest_facts_picks_the_newest_facts_file(self):
        for name in ("a", "b"):
            os.makedirs(os.path.join(self.setup.pi_home, "pi", name))

        def facts(name, stamp):
            path = os.path.join(self.setup.pi_home, "pi", name, "facts.json")
            d.write_json(path, {"name": name})
            os.utime(path, ns=(stamp, stamp))

        facts("a", 2000)
        facts("b", 1000)
        self.assertEqual(d.read_latest_facts(self.setup.pi_home), {"name": "a"})
        facts("a", 1000)
        facts("b", 3000)
        self.assertEqual(d.read_latest_facts(self.setup.pi_home), {"name": "b"})
        empty = os.path.join(self.tmp.name, "no-facts")
        os.makedirs(empty)
        self.assertIsNone(d.read_latest_facts(empty))

    def test_read_row_returns_the_last_stored_row_for_its_log(self):
        ensure_db(self.setup.db)
        log = os.path.join(self.setup.project, "run.log")
        insert_row(self.setup.db, log, ["first"], verdict="first")
        insert_row(self.setup.db, log, ["second"], verdict="second")
        insert_row(self.setup.db, log + ".other", ["other"], verdict="other")
        calls = []
        connect = sqlite3.connect

        def recording_connect(path, **kwargs):
            calls.append(kwargs)
            return connect(path, **kwargs)

        with mock.patch.object(d.sqlite3, "connect", recording_connect):
            row = d.read_row(self.setup.db, log)
        self.assertEqual(row["verdict"], "second")
        self.assertEqual(calls[0]["timeout"], 10)
        self.assertIsNone(d.read_row(self.setup.db, log + ".absent"))

    def test_require_pty_exit_blocks_only_a_missing_exit(self):
        with self.assertRaises(d.Blocked):
            d.require_pty_exit(None)
        self.assertIsNone(d.require_pty_exit(0))
        self.assertIsNone(d.require_pty_exit(1))

    def test_session_files_lists_only_jsonl_under_sessions(self):
        sessions = os.path.join(self.setup.agent_dir, "sessions", "--p--")
        os.makedirs(sessions)
        jsonl = os.path.join(sessions, "s1.jsonl")
        Path(jsonl).write_text("{}\n", encoding="utf-8")
        Path(sessions, "notes.txt").write_text("text", encoding="utf-8")
        outside = os.path.join(self.setup.agent_dir, "outside.jsonl")
        Path(outside).write_text("{}\n", encoding="utf-8")
        os.symlink(jsonl, os.path.join(sessions, "link.jsonl"))
        self.assertEqual(d.session_files(self.setup.agent_dir), [jsonl])

    def test_tmux_call_uses_the_private_server_and_carries_env(self):
        calls = []

        def run(argv, **kwargs):
            calls.append((argv, kwargs))
            return done()

        env = {"HOME": "/drill"}
        tmux = d.Tmux(self.tmux, "drill-name", run=run, env=env)
        self.assertIs(tmux.env, env)
        tmux.call("ls", 3)
        self.assertEqual(calls[0][0], [self.tmux, "-L", "drill-name", "-f", os.devnull, "ls", "3"])
        kwargs = calls[0][1]
        self.assertIs(kwargs["stdin"], subprocess.DEVNULL)
        self.assertIs(kwargs["capture_output"], True)
        self.assertIs(kwargs["text"], True)
        self.assertEqual(kwargs["timeout"], 30)
        self.assertEqual(kwargs["env"], env)

    def test_drill_name_is_the_realpath_hash(self):
        root = os.path.join(self.tmp.name, "drill-name-root")
        expected = "pi-n1-" + __import__("hashlib").sha256(os.fsencode(os.path.realpath(root))).hexdigest()[:12]
        self.assertEqual(d.drill_name(root), expected)
        self.assertEqual(len(d.drill_name(root)), len("pi-n1-") + 12)
        self.assertNotEqual(d.drill_name(root), d.drill_name(root + "-other"))

    def test_fresh_session_records_returns_every_entry_for_a_new_file(self):
        path = write_session(self.setup.agent_dir, [{"type": "session", "id": "s1"},
                                                    {"type": "message", "id": "m1"}])
        records = d.fresh_session_records(self.setup.agent_dir, {})
        self.assertEqual([entry.get("id") for entry in records], ["s1", "m1"])
        later = d.fresh_session_records(self.setup.agent_dir, {path: 1})
        self.assertEqual([entry.get("id") for entry in later], ["m1"])

    def test_install_probe_writes_the_probe_as_utf8(self):
        class Handle:
            def __enter__(self):
                return self

            def __exit__(self, *exc):
                return False

            def write(self, text):
                self.written = text

        with mock.patch("builtins.open", return_value=Handle()) as opener:
            path = d.install_probe(self.evidence)
        self.assertEqual(path, os.path.abspath(os.path.join(str(self.evidence.path), "probe.ts")))
        self.assertEqual(opener.call_args.args, (path, "w"))
        self.assertEqual(opener.call_args.kwargs, {"encoding": "utf-8"})
        self.assertEqual(opener.return_value.written, d.PROBE)
        self.assertNotIn("register", d.PROBE)
        self.assertNotIn("pi.exec", d.PROBE)

    def test_pi_version_problem_requires_the_exact_build(self):
        self.assertIsNone(d.pi_version_problem("pi " + d.PI_BUILD))
        self.assertIsNotNone(d.pi_version_problem("pi 1.4.1"))
        self.assertIsNotNone(d.pi_version_problem(""))
        self.assertIsNotNone(d.pi_version_problem(None))

    def test_private_socket_is_inside_the_drill_tmpdir(self):
        expected = os.path.join(self.setup.tmpdir, f"tmux-{os.getuid()}", self.setup.tmux_name)
        self.assertEqual(d.private_socket(self.setup), expected)
        env = d.tmux_env(self.setup, {"HOME": "/drill", d.TMUX_SOCKET_VARIABLE: "/wrong"})
        self.assertEqual(env[d.TMUX_SOCKET_VARIABLE], self.setup.tmpdir)
        self.assertEqual(env["HOME"], "/drill")
        run = Run(default=done())
        d.Tmux(self.tmux, self.setup.tmux_name, run=run, env=env).ls()
        self.assertEqual(run.calls[0]["kwargs"]["env"][d.TMUX_SOCKET_VARIABLE], self.setup.tmpdir)
        self.assertIsNone(d.socket_path_problem("/" + "p" * 106, "linux", "tmux"))
        self.assertIsNotNone(d.socket_path_problem("/" + "p" * 107, "linux", "tmux"))
        self.assertIsNotNone(d.socket_path_problem("/" + "p" * 103, "darwin", "tmux"))

    def test_read_json_reads_utf8_and_hides_broken_files(self):
        path = os.path.join(self.tmp.name, "read-json.json")
        d.write_json(path, {"a": 1})
        self.assertEqual(d.read_json(path), {"a": 1})
        Path(path).write_text("{broken", encoding="utf-8")
        self.assertIsNone(d.read_json(path))
        self.assertIsNone(d.read_json(os.path.join(self.tmp.name, "missing.json")))

        class Handle:
            def __enter__(self):
                return self

            def __exit__(self, *exc):
                return False

            def read(self):
                return '{"b": 2}'

        with mock.patch("builtins.open", return_value=Handle()) as opener:
            self.assertEqual(d.read_json(path), {"b": 2})
        self.assertEqual(opener.call_args.kwargs, {"encoding": "utf-8"})

    def test_tui_env_uses_the_drill_home(self):
        env = d.tui_env(self.setup, {"EXTRA": "x"})
        self.assertEqual(env["HOME"], self.setup.home)
        self.assertEqual(env["TMPDIR"], self.setup.tmpdir)
        self.assertEqual(env["ANJIR_DB"], self.setup.db)
        self.assertEqual(env["EXTRA"], "x")

    def test_write_json_creates_missing_parent_directories(self):
        path = os.path.join(self.tmp.name, "new", "nested", "payload.json")
        d.write_json(path, {"b": 1, "a": 2})
        self.assertEqual(json.loads(Path(path).read_text(encoding="utf-8")), {"a": 2, "b": 1})
        self.assertTrue(Path(path).read_text(encoding="utf-8").endswith("\n"))

    def test_refresh_key_case_forwards_every_observation_argument(self):
        sender = lambda: None
        with mock.patch.object(d, "observe_refresh_key_case", return_value={"key": "K"}) as observe, \
                mock.patch.object(d, "judge_refresh_key_case", return_value=["p"]) as judge:
            result = d.refresh_key_case("tmux-double", "K", "V", True, sender, True)
        self.assertEqual(result, ["p"])
        observe.assert_called_once_with("tmux-double", "K", "V", True, sender, True)
        judge.assert_called_once_with(observe.return_value)

    def test_session_entries_skips_blank_and_invalid_lines(self):
        path = os.path.join(self.tmp.name, "entries.jsonl")
        Path(path).write_text('\n{"id": 1}\nnot-json\n[1]\n{"id": 2}\n', encoding="utf-8")
        self.assertEqual(d.session_entries(path), [{"id": 1}, {"id": 2}])
        self.assertEqual(d.session_entries(os.path.join(self.tmp.name, "absent.jsonl")), [])

    def test_within_handles_a_root_with_a_trailing_separator(self):
        self.assertTrue(d._within("/a/b", "/a/"))
        self.assertTrue(d._within("/a", "/a"))
        self.assertFalse(d._within("/ab", "/a"))
        self.assertFalse(d._within("/a-b", "/a"))

    def test_assistant_usage_requires_both_role_and_usage(self):
        usage = {"input": 1}
        self.assertEqual(d.assistant_usage([
            {"message": {"role": "user", "usage": usage}},
            {"message": {"role": "assistant"}},
            {"message": {"role": "assistant", "usage": usage}}]), [usage])

    def test_sum_usage_adds_every_field_and_never_guesses_a_missing_one(self):
        self.assertIsNone(d.sum_usage([]))
        self.assertIsNone(d.sum_usage([None, "x"]))
        self.assertEqual(d.sum_usage([{"input": 1, "output": 2, "cost": {"total": 0.5}},
                                      {"input": 4, "output": 3, "cost": {"total": 0.25}}]),
                         {"input": 5, "output": 5, "cost": {"total": 0.75}})
        # A field absent from one request is left out of the sum, so the total never understates silently.
        self.assertEqual(d.sum_usage([{"input": 1, "cacheRead": 2}, {"input": 4}]), {"input": 5})
        self.assertEqual(d.sum_usage([{"input": True}, {"input": 1}]), {})

    def test_session_model_prefers_the_answering_model_over_the_selection(self):
        self.assertIsNone(d.session_model([]))
        select = measured_model_change("openai/gpt-6.1-sol")
        answer = measured_assistant("openai/gpt-5.6-terra", 1, 1, 0, "stop")
        self.assertEqual(d.session_model([select]), "openai/gpt-6.1-sol")
        self.assertEqual(d.session_model([select, answer]), "openai/gpt-5.6-terra")
        self.assertIsNone(d.session_model([{"type": "message", "message": {"role": "assistant"}}]))

    def test_finish_observed_finishes_with_the_case_name(self):
        evidence = mock.Mock()
        with mock.patch.object(d, "record_case") as record, \
                mock.patch.object(d, "judge", return_value=(True, ["detail"])):
            result = d.finish_observed(evidence, "verdict", {"a": "problem"})
        self.assertEqual(result, evidence.finish.return_value)
        record.assert_called_once_with(evidence, "verdict", {"a": "problem"})
        evidence.finish.assert_called_once_with("verdict", True, ["detail"])

    def test_self_check_reads_settings_under_the_materialized_project(self):
        decoy = os.path.join(self.tmp.name, "decoy-cwd")
        os.makedirs(decoy)
        Path(decoy, "settings.json").write_text('{"defaultTools": []}', encoding="utf-8")
        evidence = d.Evidence(os.path.join(self.tmp.name, "b5-self-real"))
        previous = os.getcwd()
        try:
            os.chdir(decoy)
            self.assertEqual(d.self_check(evidence), 0)
        finally:
            os.chdir(previous)
        records = {item["id"]: item["ok"] for item in evidence.records}
        self.assertTrue(records["fixtures-present"])

    def test_result_blocks_keeps_empty_text_blocks_empty(self):
        entry = {"result": {"content": [{"type": "text", "text": ""}, {"type": "text",
                                                                      "text": "body"}, "junk"]}}
        self.assertEqual(d.result_blocks(entry), ["", "body"])
        self.assertEqual(d.result_blocks(None), [])

    def test_stop_runner_does_not_sleep_after_an_immediate_exit(self):
        sleeps = []
        killed = []
        alive = [True]
        ticks = iter([0.0, 0.0, 2.0])
        problems = d.stop_runner({"pid": 4242, "start": "s1"},
                                 alive=lambda pid: alive.pop(0) if alive else False,
                                 start=lambda pid: "s1", same=lambda a, b: True,
                                 kill=lambda pid, signum: killed.append((pid, signum)),
                                 clock=lambda: next(ticks), sleep=sleeps.append, limit=1.0)
        self.assertEqual(problems, [])
        self.assertEqual(killed, [(4242, signal.SIGTERM)])
        self.assertEqual(sleeps, [])

    def test_write_project_uses_the_dot_pi_settings_directory(self):
        settings = d.write_project(self.setup)
        self.assertEqual(settings, os.path.join(self.setup.project, ".pi"))
        self.assertEqual(d.read_json(os.path.join(settings, "settings.json")),
                         {"defaultTools": ["+tool_search"]})

    def test_managed_env_removes_the_agent_dir_override(self):
        env = d.managed_env(self.setup)
        self.assertNotIn("PI_CODING_AGENT_DIR", env)
        self.assertEqual(env["ANJIR_DB"], self.setup.db)

    def test_probe_events_reads_the_lowercase_artifact(self):
        os.makedirs(self.evidence.path)
        Path(self.evidence.path, "probe-events.jsonl").write_text('{"kind": "call"}\n', encoding="utf-8")
        self.assertEqual(d.probe_events(self.evidence), [{"kind": "call"}])


class TestBatch6MutationVectors(DriverBase):
    """Vectors for the batch-K6 open mutants; doubles sit only at a process boundary."""

    def test_cost_problems_defaults_the_flags_note_without_an_earlier_problem(self):
        class LateFalse(dict):
            """True during the completeness loop, False at the flags check that follows it."""

            def get(self, key, default=None):
                if key == "flags_verified":
                    self.seen = getattr(self, "seen", 0) + 1
                    return self.seen == 1
                return super().get(key, default)

        metadata = LateFalse({field: "value" for field in d.COST_FIELDS})
        metadata.update({"activations": [], "requests": 1, "roots": [self.tmp.name],
                         "operator_home": OPERATOR_HOME,
                         "usage_total": {field: 0 for field in d.USAGE_FIELDS}})
        self.assertEqual(d.cost_problems(metadata), {"cost-metadata":
                         "the documented output flags were not verified before measurement"})

    def test_managed_env_tolerates_a_child_env_without_the_agent_dir(self):
        child = {"ANJIR_DB": self.setup.db}
        with mock.patch.object(d, "build_child_env", return_value=child):
            self.assertEqual(d.managed_env(self.setup), child)
            self.assertNotIn("PI_CODING_AGENT_DIR", d.managed_env(self.setup))

    def test_wait_until_default_interval_is_one_fifth_of_a_second(self):
        ticks = iter([0.0, 0.0, 0.0, 10.0])
        sleeps, calls = [], []

        def predicate():
            calls.append(1)
            return len(calls) == 2

        self.assertTrue(d.wait_until(predicate, 5.0, clock=lambda: next(ticks),
                                     sleep=sleeps.append))
        self.assertEqual(sleeps, [0.2])


class TestBatch7MutationVectors(DriverBase):
    """Vectors for the batch-K7 open mutants; doubles sit only at process, PTY and clock edges."""

    class Child:
        def __init__(self, pid=4242, polls=(0,), code=7, timeout_on_first_wait=False):
            self.pid, self.returncode = pid, code
            self.polls, self.waits = list(polls), []
            self.timeout_on_first_wait = timeout_on_first_wait

        def poll(self):
            return self.polls.pop(0) if len(self.polls) > 1 else self.polls[0]

        def wait(self, timeout=None):
            self.waits.append(timeout)
            if self.timeout_on_first_wait and len(self.waits) == 1:
                raise subprocess.TimeoutExpired("child", timeout)
            return self.returncode

    @staticmethod
    def _clock(values, last):
        values = list(values)
        return lambda: values.pop(0) if values else last


    def _pty(self, *, child=None, sends=(), deadline=60.0, agent_end=None, spawn=None,
             popen=None, read=None, select=None, clock=None, getsize=None):
        child = child or self.Child()
        calls, writes = {"kill": [], "close": [], "spawn": [], "select": []}, []
        read = read or (lambda *_args: b"")
        select_fn = select or (lambda *_args: ([], [], []))
        clock = clock or (lambda: 0.0)

        def select_call(*args):
            calls["select"].append(args)
            return select_fn(*args)

        if spawn is None and popen is None:
            def spawn(*args, **kwargs):
                calls["spawn"].append((args, kwargs))
                return child

        patches = [
            mock.patch.dict(sys.modules, {"pty": mock.Mock(openpty=lambda: (101, 102)),
                                           "select": mock.Mock(select=select_call)}),
            mock.patch.object(d.os, "close", side_effect=calls["close"].append),
            mock.patch.object(d.os, "killpg", side_effect=lambda *args: calls["kill"].append(args)),
            mock.patch.object(d.time, "monotonic", side_effect=clock),
        ]
        if getsize is not None:
            patches.append(mock.patch.object(d.os.path, "getsize", side_effect=getsize))
        if popen is not None:
            patches.append(mock.patch.object(d.subprocess, "Popen", popen))
        with contextlib.ExitStack() as stack:
            for patcher in patches:
                stack.enter_context(patcher)
            result = d.run_pty(["pi"], env={"E": "1"}, cwd="/drill", sends=sends,
                               deadline=deadline, agent_end=agent_end,
                               write=lambda *args: writes.append(args), read=read, spawn=spawn)
        return result, calls, writes, child


    def test_run_pty_records_the_spawn_arguments(self):
        result, calls, writes, _child = self._pty()
        self.assertEqual(result, ("", 7))
        self.assertEqual(calls["spawn"], [((["pi"],), {
            "stdin": 102, "stdout": 102, "stderr": 102, "cwd": "/drill",
            "env": {"E": "1"}, "start_new_session": True})])
        self.assertEqual(writes, [])

    def test_run_pty_default_spawn_forwards_argv_and_keywords(self):
        recorded = []
        child = self.Child()

        def popen(*args, **kwargs):
            recorded.append((args, kwargs))
            return child

        result, _calls, _writes, _child = self._pty(child=child, spawn=None, popen=popen)
        self.assertEqual(result, ("", 7))
        self.assertEqual(recorded, [((["pi"],), {
            "stdin": 102, "stdout": 102, "stderr": 102, "cwd": "/drill",
            "env": {"E": "1"}, "start_new_session": True})])

    def test_run_pty_marker_offset_without_a_marker_never_reads_its_size(self):
        getsize = mock.Mock(side_effect=AssertionError("no marker: no size read"))
        result, _calls, _writes, _child = self._pty(getsize=getsize)
        self.assertEqual(result, ("", 7))
        getsize.assert_not_called()

    def test_run_pty_marker_size_failure_starts_at_byte_zero(self):
        marker = Path(self.tmp.name) / "agent-end-k7"
        marker.write_text(d.AGENT_END_MARKER + ' {"willRetry": false}\n', encoding="utf-8")
        getsize = mock.Mock(side_effect=OSError("marker vanished"))
        result, _calls, writes, _child = self._pty(agent_end=str(marker), getsize=getsize)
        self.assertEqual(result, ("", 7))
        self.assertEqual(writes, [(101, b"/quit\r")])


    def test_run_pty_send_timing_and_order(self):
        cases = (
            ("started-clock-offset", [(1.0, "a")], [10.0, 10.0], []),
            ("delay-equality", [(5.0, "x")], [0.0, 5.0], [(101, b"x")]),
            ("second-send-delay", [(5.0, "a"), (0.0, "b")], [0.0, 0.0], []),
        )
        for label, sends, ticks, expected in cases:
            with self.subTest(send_timing=label):
                _result, _calls, writes, _child = self._pty(
                    sends=sends, clock=self._clock(ticks, ticks[-1]))
                self.assertEqual(writes, expected)

    def test_run_pty_sends_one_utf8_payload_only_to_the_master(self):
        result, _calls, writes, _child = self._pty(sends=[(0.0, "p")])
        self.assertEqual(result, ("", 7))
        self.assertEqual(writes, [(101, b"p")])

    def test_run_pty_deadline_terminates_the_owned_group_then_waits(self):
        child = self.Child(polls=(None,))
        result, calls, _writes, _child = self._pty(
            child=child, deadline=5.0, clock=self._clock([0.0, 5.0, 6.0], 6.0))
        self.assertEqual(result, ("", None))
        self.assertEqual(calls["kill"], [(4242, signal.SIGTERM)])
        self.assertEqual(child.waits, [30])
        self.assertEqual(calls["select"], [])

    def test_run_pty_escalates_to_sigkill_only_after_a_wait_timeout(self):
        child = self.Child(polls=(None,), timeout_on_first_wait=True)
        result, calls, _writes, _child = self._pty(
            child=child, deadline=5.0, clock=self._clock([0.0, 5.0, 6.0], 6.0))
        self.assertEqual(result, ("", None))
        self.assertEqual(calls["kill"], [(4242, signal.SIGTERM), (4242, signal.SIGKILL)])
        self.assertEqual(child.waits, [30, None])


    def test_run_pty_select_arguments_are_the_master_and_a_tenth_of_a_second(self):
        select = mock.Mock(return_value=([101], [], []))
        result, _calls, _writes, _child = self._pty(
            child=self.Child(polls=(None, 0)), read=lambda *_args: b"abc", select=select)
        self.assertEqual(result, ("abc", 7))
        self.assertEqual(select.call_args.args, ([101], [], [], 0.1))

    def test_run_pty_select_reads_only_when_the_first_list_is_nonempty(self):
        read = mock.Mock(return_value=b"abc")
        result, _calls, _writes, _child = self._pty(
            child=self.Child(polls=(None, 0)), read=read,
            select=lambda *_args: ([], ["writable"], []))
        self.assertEqual(result, ("", 7))
        read.assert_not_called()

    def test_run_pty_reads_one_bounded_chunk_from_the_master(self):
        read = mock.Mock(return_value=b"abc")
        result, _calls, _writes, _child = self._pty(
            child=self.Child(polls=(None, 0)), read=read,
            select=lambda *_args: ([101], [], []))
        self.assertEqual(result, ("abc", 7))
        self.assertEqual(read.call_args.args, (101, 65536))

    def test_run_pty_joins_every_chunk_without_a_separator(self):
        result, _calls, _writes, _child = self._pty(
            child=self.Child(polls=(None, None, 0)), read=mock.Mock(side_effect=[b"a", b"b"]),
            select=lambda *_args: ([101], [], []))
        self.assertEqual(result, ("ab", 7))

    def test_run_pty_replaces_invalid_utf8_bytes(self):
        result, _calls, _writes, _child = self._pty(
            child=self.Child(polls=(None, 0)), read=lambda *_args: b"\xff",
            select=lambda *_args: ([101], [], []))
        self.assertEqual(result, ("\ufffd", 7))


    def test_run_pty_break_paths_return_the_transcript_tuple(self):
        def oserror(*_args):
            raise OSError("master closed")

        cases = (
            ("child-exited", self.Child(), None, None, ("", 7)),
            ("empty-read", self.Child(polls=(None, 0)), lambda *_args: b"",
             lambda *_args: ([101], [], []), ("", 7)),
            ("read-error", self.Child(polls=(None, 0)), oserror,
             lambda *_args: ([101], [], []), ("", 7)),
        )
        for label, child, read, select, expected in cases:
            with self.subTest(break_path=label):
                result, _calls, _writes, _child = self._pty(
                    child=child, read=read, select=select)
                self.assertEqual(result, expected)


    def test_live_case_agent_access_failure_finishes_before_the_case(self):
        evidence = mock.Mock()
        evidence.finish.return_value = 19
        handler = mock.Mock(return_value=23)
        problem = "model access unavailable: no authorized auth"
        with mock.patch.object(d, "live_setup", return_value=self.setup), \
                mock.patch.object(d, "retain_identity"), \
                mock.patch.object(d, "isolation_problems", return_value=[]), \
                mock.patch.object(d, "agent_access_problem", return_value=problem), \
                mock.patch.dict(d.LIVE_CASES, {"tools": handler}):
            self.assertEqual(d.live_case("tools", evidence), 19)
        evidence.finish.assert_called_once_with("tools", False, [problem])
        handler.assert_not_called()

    def test_live_case_keeps_an_unprovisioned_auth_as_none(self):
        setup = self.replace()
        setup.created_root = True
        handler = mock.Mock(return_value=23)
        with mock.patch.object(d, "live_setup", return_value=setup), \
                mock.patch.object(d, "retain_identity"), \
                mock.patch.object(d, "isolation_problems", return_value=[]), \
                mock.patch.object(d, "agent_access_problem", return_value=None), \
                mock.patch.object(d, "retain_drill_artifacts"), \
                mock.patch.object(d, "write_back_agent_auth", return_value=None) as write_back, \
                mock.patch.object(d.shutil, "rmtree"), \
                mock.patch.dict(d.LIVE_CASES, {"verdict": handler}):
            self.assertEqual(d.live_case("verdict", mock.Mock(), "auth-source"), 23)
        write_back.assert_called_once_with(setup, "auth-source", None)


    def test_live_case_signal_handler_raises_case_interrupted(self):
        handlers = {}

        def register(signum, handler):
            handlers[signum] = handler
            return signal.SIG_DFL

        def interrupted_case(_setup, _evidence):
            handlers[signal.SIGTERM](signal.SIGTERM, None)

        with mock.patch.object(d, "live_setup", return_value=self.setup), \
                mock.patch.object(d, "retain_identity"), \
                mock.patch.object(d, "isolation_problems", return_value=[]), \
                mock.patch.object(d, "agent_access_problem", return_value=None), \
                mock.patch.object(d.signal, "signal", side_effect=register), \
                mock.patch.dict(d.LIVE_CASES, {"tools": interrupted_case}):
            with self.assertRaises(d.CaseInterrupted):
                d.live_case("tools", mock.Mock())

    def test_live_case_provisions_auth_for_each_live_name(self):
        for name in ("tools", "context", "refresh", "pi-first", "pi-workflow"):
            with self.subTest(provisioning=name):
                handler = mock.Mock(return_value=23)
                cost = mock.Mock(return_value=29)
                with mock.patch.object(d, "live_setup", return_value=self.setup), \
                        mock.patch.object(d, "retain_identity"), \
                        mock.patch.object(d, "isolation_problems", return_value=[]), \
                        mock.patch.object(d, "cost_isolation_problems", return_value=[]), \
                        mock.patch.object(d, "agent_access_problem", return_value=None), \
                        mock.patch.object(d, "provision_agent_auth", return_value=b"{}") as provision, \
                        mock.patch.object(d, "prove_model_access") as prove, \
                        mock.patch.object(d, "cost_run", cost), \
                        mock.patch.dict(d.LIVE_CASES, {name: handler}):
                    self.assertEqual(d.live_case(name, mock.Mock(), "auth-source"),
                                     29 if name in d.COSTS else 23)
                provision.assert_called_once_with(self.setup, "auth-source")
                prove.assert_called_once_with(self.setup, mock.ANY)


if __name__ == "__main__":
    unittest.main()



class TestReviewRound2Vectors(DriverBase):
    """Round-2 findings, each pinned through the real function with only host boundaries doubled."""

    def test_sender_alive_uses_the_extension_socket(self):
        connect = mock.Mock()
        sender = {"native": "native-1", "namespace_pid": 7}
        self.assertFalse(d.sender_alive(self.setup, sender, connect=connect, exists=lambda path: False))
        connect.assert_not_called()
        connect.side_effect = ConnectionRefusedError()
        self.assertFalse(d.sender_alive(self.setup, sender, connect=connect, exists=lambda path: True))
        connect.assert_called_once_with(d.extension_socket_path(self.setup, "native-1"))
        connect.side_effect = FileNotFoundError()
        self.assertFalse(d.sender_alive(self.setup, sender, connect=connect, exists=lambda path: True))
        connect.side_effect = OSError("boom")
        with self.assertRaises(d.Blocked):
            d.sender_alive(self.setup, sender, connect=connect, exists=lambda path: True)
        connect.side_effect = None
        self.assertTrue(d.sender_alive(self.setup, sender, connect=connect, exists=lambda path: True))
        self.assertFalse(d.sender_alive(self.setup, {"namespace_pid": 7}, connect=connect,
                                        exists=lambda path: True))

    def test_first_launch_runner_polls_the_proof_not_the_stale_record(self):
        ensure_db(self.setup.db)
        insert_row(self.setup.db, "/log", ["x"])
        connection = sqlite3.connect(self.setup.db, timeout=10)
        try:
            connection.execute("UPDATE seat_runs SET kind='pm-session', runner_pid=9, cwd=?, write_list_json=?",
                               (self.setup.project, json.dumps({"grants": [
                                   {"id": "pm-anjir-home",
                                    "path": os.path.join(self.setup.home, ".anjir")}]})))
            connection.commit()
        finally:
            connection.close()
        current = {"pid": 9, "start": 1}
        read = mock.Mock(return_value=current)
        self.assertEqual(d.first_launch_runner(self.setup, "/endpoint", {}, read=read), current)
        self.assertIsNone(d.first_launch_runner(self.setup, "/endpoint", current, read=read))
        read.side_effect = sqlite3.Error("locked")
        self.assertIsNone(d.first_launch_runner(self.setup, "/endpoint", {}, read=read))
        read.side_effect = None
        missing = self.replace(db=os.path.join(self.tmp.name, "no-such.db"))
        self.assertIsNone(d.first_launch_runner(missing, "/endpoint", {}, read=read))
        with mock.patch.object(d.sqlite3, "connect", side_effect=sqlite3.Error("locked")):
            self.assertIsNone(d.first_launch_runner(self.setup, "/endpoint", {}, read=read))

    def test_refresh_relay_logs_live_under_the_drill_home(self):
        self.assertEqual(d.relay_log_dir(self.setup), os.path.join(self.setup.home, ".anjir"))
        self.assertTrue(d._within(d.relay_log_dir(self.setup), self.setup.home))

    def test_observe_relay_proofs_judges_core_notices_and_registration(self):
        ensure_db(self.setup.db)
        evidence = self.live_evidence("relay-round2")
        assets = Path(self.tmp.name) / "relay-assets"
        assets.mkdir()
        d.write_json(assets / "sender-identity.json", {"native": "receiver", "namespace_pid": 7})
        connection = sqlite3.connect(self.setup.db, timeout=10)
        try:
            connection.execute("INSERT INTO sessions(name, harness, native_id) VALUES(?,?,?)",
                               ("pi-receiver", "pi", "receiver"))
            connection.commit()
        finally:
            connection.close()
        relay = Path(d.relay_log_dir(self.setup))
        relay.mkdir(parents=True, exist_ok=True)
        (relay / "pi-relay-offer1.log").write_text(
            "sender gone sender_dead handover_unowned\n", encoding="utf-8")
        identity = {"native": "sender", "alive_before_accept": True}
        proofs = d.observe_relay_proofs(self.setup, evidence, {"id": "offer1"}, identity, assets)
        self.assertEqual(proofs["sender_liveness"][0]["reasons"], [],
                         "relay-log words are never the notice or event proof")
        self.assertEqual(proofs["receivers"][0]["registered"], True)
        connection = sqlite3.connect(self.setup.db, timeout=10)
        try:
            connection.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                               " VALUES(?, 'sender_dead', NULL, 'sent', 1.0)", ("offer2",))
            connection.execute("INSERT INTO events(at, kind, conv_id, msg_id, detail) VALUES(?,?,?,?,?)",
                               (1.0, "handover_unowned", None, None,
                                json.dumps({"offer": "offer2", "seat": "pm@p"})))
            connection.commit()
        finally:
            connection.close()
        (relay / "pi-relay-offer2.log").write_text("sender gone\n", encoding="utf-8")
        proofs = d.observe_relay_proofs(self.setup, evidence, {"id": "offer2"}, identity, assets)
        self.assertEqual(proofs["sender_liveness"][0]["reasons"], ["sender_dead", "handover_unowned"])
        connection = sqlite3.connect(self.setup.db, timeout=10)
        try:
            connection.execute("DELETE FROM sessions WHERE harness='pi' AND native_id='receiver'")
            connection.commit()
        finally:
            connection.close()
        (relay / "pi-relay-offer3.log").write_text("sender gone\n", encoding="utf-8")
        proofs = d.observe_relay_proofs(self.setup, evidence, {"id": "offer3"}, identity, assets)
        self.assertEqual(proofs["receivers"][0]["registered"], False)

    def test_liveness_sampler_reports_the_last_open_sample(self):
        open_sample = {"samples": [{"alive": True, "state": "open"},
                                   {"alive": False, "state": "open"},
                                   {"alive": False, "state": "accepted"}],
                       "stop": mock.Mock(), "thread": None}
        self.assertIs(d.finish_liveness_sampler(open_sample), False)
        no_open = {"samples": [{"alive": True, "state": None},
                               {"alive": False, "state": "accepted"}],
                   "stop": mock.Mock(), "thread": None}
        self.assertIsNone(d.finish_liveness_sampler(no_open))
        self.assertIsNone(d.finish_liveness_sampler(None))

    def test_trigger_refresh_waits_for_the_detached_relay_log(self):
        """rf9: pi-refresh printed `relay started ... log: ...`, but an immediate stat lost that race."""
        root = os.path.join(self.tmp.name, "rf9-relay-root")
        os.makedirs(root)
        shim = os.path.join(self.tmp.name, "rf9-relay-shim", "inv")
        os.makedirs(os.path.dirname(shim))
        setup = mock.Mock()
        setup.root, setup.db = root, os.path.join(self.tmp.name, "rf9-relay.db")
        before = {"offers": [{"id": "old"}], "handoffs": 3}
        after = {"offers": [{"id": "old"}, {"id": "new"}], "handoffs": 4}
        relay_log = Path(os.path.dirname(os.path.abspath(setup.db)), "pi-relay-new.log")

        class Evidence:
            def stdout(self, text):
                pass

        class Tmux:
            def call(self, *args):
                if args[0] == "send-keys":
                    Path(shim + ".responses").write_text(json.dumps({
                        "argv": ["pi-refresh"], "rc": 0,
                        "stdout": "relay started in tmux window pi-relay; log: " + str(relay_log) + "\n"}) + "\n",
                        encoding="utf-8")
                    Path(shim + ".requests").write_text("", encoding="utf-8")
                return mock.Mock(stdout="pane\n" if args[0] == "capture-pane" else None)

        def delayed(predicate, *_args):
            value = predicate()
            if value:
                return value
            relay_log.write_text("launch: pi\n", encoding="utf-8")  # the detached relay creates it now
            return predicate()

        snapshots = iter([before, after])
        sampler = {"samples": [{"alive": True, "state": "open"}], "stop": mock.Mock(),
                   "offer": None, "thread": None}
        with mock.patch.object(d, "refresh_db_snapshot", side_effect=lambda _p: next(snapshots)), \
                mock.patch.object(d, "wait_until", side_effect=delayed), \
                mock.patch.object(d, "start_liveness_sampler", return_value=sampler), \
                mock.patch.object(d.seat_runner, "_alive", return_value=True):
            observed = d.trigger_refresh(setup, Evidence(), Tmux(), shim, {"pid": 1})
        self.assertTrue(observed["relay"])

    def test_observe_relay_proofs_uses_the_successor_not_a_stale_branch_receiver(self):
        """rf9, legacy-spelling vector: the stored receiver seat is the old `pm`, which `judge_refresh`
        must read through `seat_names.canonical` (reverting that hunk makes this test fail)."""
        self._relay_proofs_use_the_successor("pm")

    def test_observe_relay_proofs_uses_the_successor_with_the_canonical_pm_seat(self):
        """rf9, canonical-spelling twin: the receiver seat already is `project-manager`."""
        self._relay_proofs_use_the_successor(d.PM_SEAT)

    def _relay_proofs_use_the_successor(self, pm_spelling):
        """rf9: 11 rows, and only the stale branch receiver's `agent` differed from the pm agent."""
        ensure_db(self.setup.db)
        evidence = self.live_evidence("rf9-receivers")
        assets = Path(self.tmp.name) / "rf9-assets"
        assets.mkdir()
        shared = {"namespace_pid": 7, "seat": d.NON_PM_SEAT, "cwd": self.setup.project,
                  "db": self.setup.db, "home": self.setup.home, "facts_home": self.setup.pi_home}
        d.write_json(assets / "branch-receiver.json", {**shared, "native": "branch", "agent": os.path.join(
            self.setup.home, ".pi", "agent")})
        successor = {**shared, "native": "successor", "agent": self.setup.agent_dir}
        d.write_json(assets / "sender-identity.json", successor)
        connection = sqlite3.connect(self.setup.db, timeout=10)
        try:
            connection.execute("INSERT INTO sessions(name, harness, native_id) VALUES(?,?,?)",
                               ("pi-successor", "pi", "successor"))
            connection.commit()
        finally:
            connection.close()
        relay = Path(d.relay_log_dir(self.setup))
        relay.mkdir(parents=True, exist_ok=True)
        (relay / "pi-relay-offer-rf9.log").write_text("sender gone\n", encoding="utf-8")
        proofs = d.observe_relay_proofs(self.setup, evidence, {"id": "offer-rf9"},
                                        {"native": "sender", "alive_before_accept": True}, assets)
        self.assertEqual([row["native"] for row in proofs["receivers"]], ["successor"])
        receiver = proofs["receivers"][0]
        self.assertEqual(receiver["agent"], self.setup.agent_dir)
        self.assertTrue(receiver["registered"])
        pm_agent = os.path.join(self.setup.home, ".pi", "agent")
        refresh = {"project": self.setup.project, "db": self.setup.db, "home": self.setup.home,
                   "facts_home": self.setup.pi_home, "agent": self.setup.agent_dir, "pm_agent": pm_agent,
                   "receivers": [dict(receiver, seat=pm_spelling, agent=pm_agent), receiver]}
        self.assertNotIn("receiver-cwd-db-homes", d.judge_refresh(refresh))
        self.assertNotIn("session-start-registration", d.judge_refresh(refresh))

    def test_trigger_refresh_records_a_json_only_liveness_view(self):
        """rf5: the sampler's Event and Thread never reach a written document (2146, 2182, 2635)."""
        root = os.path.join(self.tmp.name, "liveness-json")
        os.makedirs(root)
        shim = os.path.join(self.tmp.name, "liveness-shim", "inv")
        os.makedirs(os.path.dirname(shim), exist_ok=True)
        setup = self.replace(db=os.path.join(root, "core.db"))
        connection = sqlite3.connect(setup.db)
        try:
            connection.executescript(db.SCHEMA)
            connection.commit()
        finally:
            connection.close()

        class Evidence:
            def stdout(self, text):
                pass

        class Pane:
            def __init__(self, stdout):
                self.stdout = stdout

        class Tmux:
            def __init__(self):
                self.calls = []

            def call(self, *args):
                self.calls.append(args)
                if args[0] == "send-keys":
                    Path(shim + ".responses").write_text(json.dumps(
                        {"argv": ["pi-refresh"], "rc": 0, "stdout": "ok\n"}) + "\n", encoding="utf-8")
                    Path(shim + ".requests").write_text(json.dumps(
                        {"argv": ["pi-refresh"], "parent_pid": 4321}) + "\n", encoding="utf-8")
                    core = sqlite3.connect(setup.db)
                    try:
                        core.execute(
                            "INSERT INTO handovers (id, seat, from_name, from_harness, from_native, file,"
                            " model, state, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)",
                            ("live-offer", "pm@p", "pm@p", "pi", "n1", "handoff:h1", d.MODEL,
                             "open", 1.0, 2.0))
                        core.commit()
                    finally:
                        core.close()
                return Pane("pane\n") if args[0] == "capture-pane" else Pane(None)

        tmux = Tmux()
        with mock.patch.object(d, "wait_until", side_effect=lambda predicate, *_a: predicate()):
            observed = d.trigger_refresh(setup, Evidence(), tmux, shim, {"pid": 4321})
        self.assertEqual(observed["offer"]["id"], "live-offer")
        liveness = observed["liveness"]
        self.assertTrue(d.wait_until(lambda: any(s.get("state") == "open" for s in liveness["samples"]),
                                     10.0), "the live sampler recorded no open sample")
        # The record shape line 2182 builds and line 2635 finishes, then the shapes lines 2146 and
        # 2182 write: a real sampler, started and finished, must leave no non-JSON value behind.
        identity = {"pid": 4321, "alive_before_accept": observed["alive_before_accept"],
                    "liveness": liveness}
        alive_before_accept = d.finish_liveness_sampler(identity["liveness"])
        self.assertIs(alive_before_accept, False)
        document = {"key_cases": [{"result": observed}],
                    "sender_liveness": [{"alive_before_accept": alive_before_accept,
                                         "success_reason": "sender gone", "reasons": []}]}
        path = Path(root) / "refresh-row-query.json"
        d.write_json(path, document)
        written = d.read_json(path)
        self.assertEqual(written["key_cases"][0]["result"]["liveness"]["offer"], "live-offer")
        self.assertEqual(written["key_cases"][0]["result"]["liveness"]["samples"], liveness["samples"])
        self.assertEqual(written["sender_liveness"][0]["alive_before_accept"], False)
        self.assertIsNotNone(getattr(liveness, "sampler", None), "the live sampler is still finishable")
        self.assertFalse(liveness.sampler["thread"].is_alive(), "finish stopped the real sampler")

    def test_observe_refresh_blocks_a_private_socket_over_the_limit(self):
        setup = self.replace(tmpdir=os.path.join(self.root, "t" * 200))
        with mock.patch.object(d, "Tmux") as tmux, \
                mock.patch.object(d, "install_shim", return_value=("", "", "")):
            with self.assertRaises(d.Blocked):
                d.observe_refresh(setup, self.live_evidence("long-private-socket"))
        tmux.return_value.call.assert_not_called()


class TestT12cRegression(DriverBase):
    """rf6 defects: prove model access first, stop on a 120 s relay, and give the non-PM seat a real seat."""

    def test_model_access_is_proved_before_a_live_case_spends_time(self):
        evidence = self.live_evidence("model-proof")

        def failing(*_args, **_kwargs):
            return ("OAuth refresh failed for openai: {\"error\": \"invalid_grant\"}\n", 0)

        with self.assertRaisesRegex(d.Blocked, "model access unavailable: OAuth refresh failed"):
            d.prove_model_access(self.setup, evidence, run=failing)
        handler = mock.Mock(return_value=23)
        finish = mock.Mock()
        finish.finish.return_value = 19
        with mock.patch.object(d, "live_setup", return_value=self.setup), \
                mock.patch.object(d, "retain_identity"), \
                mock.patch.object(d, "isolation_problems", return_value=[]), \
                mock.patch.object(d, "provision_agent_auth", return_value=b"{}"), \
                mock.patch.object(d, "agent_access_problem", return_value=None), \
                mock.patch.object(d, "prove_model_access",
                                  side_effect=d.Blocked("model access unavailable: invalid_grant")), \
                mock.patch.dict(d.LIVE_CASES, {"refresh": handler}):
            self.assertEqual(d.live_case("refresh", finish, "auth-source"), 19)
        handler.assert_not_called()
        finish.finish.assert_called_once_with("refresh", False,
                                              ["model access unavailable: invalid_grant"])

    def test_relay_timeout_blocks_the_key_case_at_once(self):
        ensure_db(self.setup.db)
        evidence = self.live_evidence("relay-timeout")
        assets = Path(self.tmp.name) / "timeout-assets"
        assets.mkdir()
        relay = Path(d.relay_log_dir(self.setup))
        relay.mkdir(parents=True, exist_ok=True)
        line = "2026-10-30T00:00:00Z offer offer-timeout not accepted after 120 s; pi --model p/i"
        (relay / "pi-relay-offer-timeout.log").write_text(line + "\n", encoding="utf-8")
        with mock.patch.object(d, "wait_until", side_effect=lambda predicate, *_args: predicate()):
            with self.assertRaisesRegex(d.Blocked,
                                        "offer offer-timeout relay logged: .*not accepted after 120 s"):
                d.observe_relay_proofs(self.setup, evidence, {"id": "offer-timeout"},
                                       {"native": "sender"}, assets)

    def test_non_pm_registration_uses_an_installation_seat(self):
        import anjir
        from anjirlib.core import occupancy
        ensure_db(self.setup.db)
        connection = anjir.connect(self.setup.db)
        try:
            self.assertTrue(occupancy.is_installation_seat(connection, d.NON_PM_SEAT))
            self.assertFalse(occupancy.is_installation_seat(connection, "developer"))
        finally:
            connection.close()
        connection = sqlite3.connect(self.setup.db)
        try:
            connection.execute("INSERT INTO sessions(name, harness, native_id) VALUES (?,?,?)",
                               ("pi-native", "pi", "native"))
            connection.commit()
        finally:
            connection.close()
        run = Run(default=done())
        with mock.patch.object(d, "Recorder", return_value=run):
            d.register_session_seat(self.setup, self.evidence, {"native": "native"}, d.NON_PM_SEAT)
        self.assertEqual(run.calls[0]["argv"][-5:], ["register", "--harness", "pi", "--name",
                                                      d.NON_PM_SEAT])
        refused = Run(default=done())
        with mock.patch.object(d, "Recorder", return_value=refused), \
                self.assertRaisesRegex(d.Blocked, "not an installation seat"):
            d.register_session_seat(self.setup, self.evidence, {"native": "native"}, "developer")
        self.assertEqual(refused.calls, [])


class TestT12eRegression(DriverBase):
    """rf7: a 120 s relay timeout retains the panes of the drill tmux server before it raises."""

    def test_relay_timeout_writes_every_drill_pane_before_it_blocks(self):
        import inspect
        ensure_db(self.setup.db)
        evidence = self.live_evidence("relay-timeout-panes")
        assets = Path(self.tmp.name) / "relay-pane-assets"
        assets.mkdir()
        relay = Path(d.relay_log_dir(self.setup))
        relay.mkdir(parents=True, exist_ok=True)
        (relay / "pi-relay-offer-panes.log").write_text(
            "offer offer-panes not accepted after 120 s\n", encoding="utf-8")
        calls = []

        class Tmux:
            def call(self, *args):
                calls.append(args)
                if args[0] == "list-panes":
                    return done(out="%1\t@1\tbash\n%2\t@1\tpi\n")
                if args[-1] == "%2":
                    return done(out="receiver pane: relay not accepted\n")
                return done(out="sender pane: waiting\n")

        tmux = Tmux()
        with mock.patch.object(d, "wait_until", side_effect=lambda predicate, *_args: predicate()):
            with self.assertRaisesRegex(d.Blocked, "offer offer-panes relay logged: .*after 120 s"):
                if "tmux" in inspect.signature(d.observe_relay_proofs).parameters:
                    d.observe_relay_proofs(self.setup, evidence, {"id": "offer-panes"},
                                           {"native": "sender"}, assets, tmux=tmux)
                else:
                    d.observe_relay_proofs(self.setup, evidence, {"id": "offer-panes"},
                                           {"native": "sender"}, assets)
        target = evidence.path / "relay-timeout-panes.txt"
        self.assertTrue(target.is_file(), "the timeout retained no tmux pane view")
        text = target.read_text(encoding="utf-8")
        self.assertIn("pane %1 window @1 command bash", text)
        self.assertIn("sender pane: waiting", text)
        self.assertIn("pane %2 window @1 command pi", text)
        self.assertIn("receiver pane: relay not accepted", text)
        self.assertEqual([call[0] for call in calls], ["list-panes", "capture-pane", "capture-pane"])


class TestT12fRegression(DriverBase):
    """rf8: the relay wait answers Pi's trust dialog on the receiver pane once per pane."""

    def _relay(self, capture):
        ensure_db(self.setup.db)
        evidence = self.live_evidence("relay-trust")
        assets = Path(self.tmp.name) / "trust-assets"
        assets.mkdir()
        relay = Path(d.relay_log_dir(self.setup))
        relay.mkdir(parents=True, exist_ok=True)
        (relay / "pi-relay-offer-trust.log").write_text(
            "2026-11-01T00:00:00Z window receiver window opened in /p on pane %2\n"
            "2026-11-01T00:00:01Z gone sender gone\n", encoding="utf-8")
        calls = []

        class Tmux:
            def call(self, *args):
                calls.append(args)
                if args[0] == "capture-pane":
                    return done(out=capture)
                return done()

        tmux = Tmux()
        with mock.patch.object(d, "wait_until",
                               side_effect=lambda predicate, *_a: [predicate() for _ in range(3)]):
            proofs = d.observe_relay_proofs(
                self.setup, evidence, {"id": "offer-trust"},
                {"native": "sender", "alive_before_accept": True}, assets, tmux=tmux)
        return evidence, calls, proofs

    def test_trust_dialog_is_answered_once_per_receiver_pane(self):
        dialog = ("Trust project folder?\n→ Trust\n  Trust parent folder\n"
                  "  Trust (this session only)\n  Do not trust\n  Do not trust (this session only)\n")
        evidence, calls, _proofs = self._relay(dialog)
        sends = [call for call in calls if call[0] == "send-keys"]
        self.assertEqual(sends, [("send-keys", "-t", "%2", "Down"),
                                 ("send-keys", "-t", "%2", "Down"),
                                 ("send-keys", "-t", "%2", "Enter")])
        self.assertEqual([call[0] for call in calls].count("capture-pane"), 1)
        rows = [json.loads(line) for line in
                (evidence.path / "trust-answers.jsonl").read_text(encoding="utf-8").splitlines()]
        self.assertEqual([(row["pane"], row["offer"]) for row in rows], [("%2", "offer-trust")])
        self.assertEqual(rows[0]["result"], "answered")
        self.assertIsInstance(rows[0]["at"], float)

    def test_a_capture_without_the_dialog_gets_no_keys(self):
        evidence, calls, _proofs = self._relay("receiver pane: relay not accepted\n")
        self.assertEqual([call for call in calls if call[0] == "send-keys"], [])
        self.assertFalse((evidence.path / "trust-answers.jsonl").exists())


class TestT12hRegression(DriverBase):
    """rf10: the foreign-cancel receiver is seated `dev`; the recovery receiver waits unseated."""

    def _receiver(self, assets, *, seated):
        identity = {"native": "branch-native"}

        class Tmux:
            def call(self, *args):
                if args[0] == "send-keys":
                    (assets / "branch-receiver.json").write_text(json.dumps(identity), encoding="utf-8")
                return done()

        seen = []

        def fake_wait(predicate, seconds=None):
            seen.append(seconds)
            return predicate()

        seat = mock.Mock(return_value=done())
        with mock.patch.object(d, "wait_until", side_effect=fake_wait), \
                mock.patch.object(d, "session_row_present", return_value=True) as row, \
                mock.patch.object(d, "register_session_seat", seat):
            evidence = object()
            extra = {} if seated is None else {"seated": seated}
            result = d.fresh_branch_pi(self.setup, Tmux(), ["/bin/pi"], assets,
                                       receiver=True, evidence=evidence, **extra)
        return result, identity, evidence, seat, row, seen

    def test_foreign_cancel_receiver_is_seated_while_recovery_receiver_waits_unseated(self):
        assets = Path(self.tmp.name, "t12h-assets")
        assets.mkdir()
        # The recovery receiver stays unseated, but still waits for its own session_start row.
        result, identity, _evidence, seat, row, seen = self._receiver(assets, seated=None)
        self.assertEqual(result, identity)
        seat.assert_not_called()
        self.assertTrue(row.called, "the recovery receiver did not wait for its session row")
        self.assertEqual(row.call_args.args[:2], (self.setup.db, "branch-native"))
        self.assertEqual(seen, [d.IDENTITY_TIMEOUT, d.IDENTITY_TIMEOUT])
        # The foreign-cancel receiver is seated NON_PM_SEAT, as in rf9, after that same wait.
        result, identity, evidence, seat, row, seen = self._receiver(assets, seated=d.NON_PM_SEAT)
        self.assertEqual(result, identity)
        seat.assert_called_once_with(self.setup, evidence, identity, d.NON_PM_SEAT)
        self.assertTrue(row.called)
        self.assertEqual(seen, [d.IDENTITY_TIMEOUT, d.IDENTITY_TIMEOUT])


class TestT13aCleanupSignal(unittest.TestCase):
    """macOS keeps a zombie leader's process group, so a cleanup signal can be refused with EPERM.

    Measured on this host: a never-reaped leader gives ``killpg -> PermissionError(EPERM)``, an already
    reaped one gives ``ProcessLookupError(ESRCH)``, and a group with a live member accepts the signal.
    Both refusals mean the group already ended; a refusal for a live child stays a real error.
    """

    class Child:
        def __init__(self, pid=4242):
            self.pid = pid

        def poll(self):
            return 0

    def test_a_refused_signal_to_an_ended_group_is_not_a_failure(self):
        for label, outcome in (("zombie leader (macOS EPERM)", PermissionError(1, "Operation not permitted")),
                               ("reaped group (ESRCH)", ProcessLookupError(3, "No such process"))):
            with self.subTest(group=label):
                killpg = mock.Mock(side_effect=outcome)
                self.assertFalse(d.cleanup_signal(self.Child(), signal.SIGTERM, killpg=killpg))
                killpg.assert_called_once_with(4242, signal.SIGTERM)
        with self.subTest(group="the SIGKILL escalation takes the same path"):
            killpg = mock.Mock(side_effect=PermissionError(1, "Operation not permitted"))
            self.assertFalse(d.cleanup_signal(self.Child(), signal.SIGKILL, killpg=killpg))
            killpg.assert_called_once_with(4242, signal.SIGKILL)

    def test_a_live_group_is_still_signalled_and_its_refusal_stays_an_error(self):
        killpg = mock.Mock()
        self.assertTrue(d.cleanup_signal(mock.Mock(pid=4242, poll=lambda: None), signal.SIGTERM,
                                         killpg=killpg))
        killpg.assert_called_once_with(4242, signal.SIGTERM)
        with self.subTest(group="an EPERM for a child that is still live is a real failure"):
            with self.assertRaises(PermissionError):
                d.cleanup_signal(mock.Mock(pid=4242, poll=lambda: None), signal.SIGTERM,
                                 killpg=mock.Mock(side_effect=PermissionError(1, "Operation not permitted")))

    def _run_pty(self, *, polls, waits=(), outcome=None):
        """The real `run_pty` over a pipe pair; only the child, the signal and the clock are doubles.

        `polls` is the child's poll sequence (the last value repeats). An empty read ends the loop, so the
        cleanup block runs while `poll` still reports the child alive: the measured macOS race.
        """
        master, slave = os.pipe()
        child = mock.Mock(pid=4242, returncode=7)
        child.poll.side_effect = list(polls) + [polls[-1]] * 32
        seen = {"wait": [], "kill": []}
        flags = list(waits)

        def wait(timeout=None):
            seen["wait"].append(timeout)
            if flags and flags.pop(0):
                raise subprocess.TimeoutExpired("child", timeout)
            return child.returncode

        def killpg(*args):
            seen["kill"].append(args)
            if outcome is not None:
                raise outcome
            return None

        child.wait.side_effect = wait
        try:
            with mock.patch.dict(sys.modules, {"pty": mock.Mock(openpty=lambda: (master, slave)),
                                               "select": mock.Mock(select=lambda *a: ([101], [], []))}), \
                    mock.patch.object(d.os, "killpg", side_effect=killpg), \
                    mock.patch.object(d.time, "monotonic", return_value=0.0):
                result = d.run_pty(["pi"], env={}, cwd="/drill", deadline=5.0, write=lambda *a: None,
                                   read=lambda *a: b"", spawn=lambda *a, **k: child)
        finally:
            try:
                os.close(master)
            except OSError:
                pass
        return result, seen

    def test_run_pty_never_fails_on_a_group_that_died_after_its_poll(self):
        refused = PermissionError(1, "Operation not permitted")
        # poll() sees the child alive, the child exits before the TERM, and the zombie group refuses it.
        result, seen = self._run_pty(polls=[None, None, 7], outcome=refused)
        self.assertEqual(result, ("", 7), "the refusal replaced the run's own result")
        self.assertEqual(seen["kill"], [(4242, signal.SIGTERM)])
        self.assertEqual(seen["wait"], [30])

    def test_run_pty_never_fails_on_a_refused_sigkill_escalation(self):
        refused = PermissionError(1, "Operation not permitted")
        result, seen = self._run_pty(polls=[None, None, 7], waits=[True], outcome=refused)
        self.assertEqual(result, ("", 7))
        self.assertEqual(seen["kill"], [(4242, signal.SIGTERM), (4242, signal.SIGKILL)])
        self.assertEqual(seen["wait"], [30, None])

    def test_run_pty_still_fails_when_a_live_child_cannot_be_ended(self):
        with self.assertRaises(PermissionError):
            self._run_pty(polls=[None], outcome=PermissionError(1, "Operation not permitted"))

    def test_run_pty_keeps_its_own_result_when_the_group_is_already_gone(self):
        result, seen = self._run_pty(polls=[None, None, 7], outcome=ProcessLookupError(3, "No such process"))
        self.assertEqual(result, ("", 7))
        self.assertEqual(seen["kill"], [(4242, signal.SIGTERM)])


class TestT13bChildNodePath(DriverBase):
    """The pnpm `pi` shim needs `node` on the child PATH; a Mac keeps node outside the fixed tail.

    The driver's child PATH was `<pi dir>:/usr/local/bin:/usr/bin:/bin`, so the shim died with
    `exec: node: not found` on a host whose node lives in e.g. `/opt/homebrew/opt/node@22/bin`. The
    operator's own `node` directory is now added once, after the pi directory, and only when it is not
    already on the PATH; with no `node` the PATH is the one from before.
    """

    NODE = "/opt/homebrew/opt/node@22/bin/node"

    def test_the_operator_node_directory_is_added_once_after_the_pi_directory(self):
        with mock.patch.object(d.shutil, "which", return_value=self.NODE) as which:
            env = d.build_child_env(self.setup)
        which.assert_called_once_with("node")
        self.assertEqual(env["PATH"], os.path.dirname(self.pi) + os.pathsep
                         + "/opt/homebrew/opt/node@22/bin" + os.pathsep + d.CHILD_PATH_TAIL)
        self.assertEqual(env["PATH"].split(os.pathsep),
                         [os.path.dirname(self.pi), "/opt/homebrew/opt/node@22/bin",
                          "/usr/local/bin", "/usr/bin", "/bin"])
        self.assertEqual(os.path.dirname(self.pi), env["PATH"].split(os.pathsep)[0])

    def test_a_missing_node_keeps_todays_path(self):
        with mock.patch.object(d.shutil, "which", return_value=None):
            self.assertEqual(d.build_child_env(self.setup)["PATH"],
                             os.path.dirname(self.pi) + os.pathsep + "/usr/local/bin:/usr/bin:/bin")

    def test_a_node_directory_already_on_the_path_is_never_repeated(self):
        for node in ("/usr/bin/node", "/usr/local/bin/node",
                     os.path.join(os.path.dirname(self.pi), "node")):
            with self.subTest(node=node), mock.patch.object(d.shutil, "which", return_value=node):
                path = d.build_child_env(self.setup)["PATH"]
                self.assertEqual(path.split(os.pathsep),
                                 [os.path.dirname(self.pi), "/usr/local/bin", "/usr/bin", "/bin"])

    def test_the_node_directory_is_one_stable_addition_for_every_child_env(self):
        with mock.patch.object(d.shutil, "which", return_value=self.NODE):
            for drill_home in (False, True):
                for extra in (None, {"SECRET_TOKEN": "x"}):
                    env = d.build_child_env(self.setup, extra, drill_home=drill_home)
                    self.assertEqual(env["PATH"], d.child_path(self.setup))
                    self.assertEqual(env["PATH"].count("/opt/homebrew/opt/node@22/bin"), 1)
                    self.assertTrue(env["PATH"].endswith(d.CHILD_PATH_TAIL))
            self.assertEqual(d.child_path(self.setup), d.child_path(self.setup))

    def test_an_explicit_extra_path_still_prepends_to_the_node_path(self):
        with mock.patch.object(d.shutil, "which", return_value=self.NODE):
            base = d.child_path(self.setup)
            env = d.build_child_env(self.setup, extra={"PATH": "/shim" + os.pathsep + base})
        self.assertEqual(env["PATH"], "/shim" + os.pathsep + base)
        self.assertIn("/opt/homebrew/opt/node@22/bin", env["PATH"])
