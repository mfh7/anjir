"""PR1 tests (spec §4.6, cases C1-C12): `anjir refresh` and its relay, in-process with a temporary database, a
temporary CLAUDE_HOME transcript and injected `run`, `sleep` and `clock` (no real tmux, no real Claude)."""
import contextlib
import datetime
import io
import itertools
import json
import os
import re
import shlex
import sqlite3
import subprocess
import sys
import re
import time
import types
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))  # the repo root, as support.py does

import anjir
from anjirlib.core import (adapters, context, db, handoffs, handover, occupancy, paths, protocol, refresh,
                           seat_names, seat_sandbox, sessions)
import anjirlib.core.account_guard as account_guard
import anjirlib.core.pm_launcher as pm_launcher
from anjirlib.core.errors import AnjirError
from support import Base, Fake, in_project_p, jl, seed_config

MODEL = "claude-opus-5-5"
LAUNCHER = "/opt/anjir launcher/claude-atria"  # PX5 R5: a launcher path containing a space
# The two recorded `/api/oauth/profile` shapes (LANE-PRUNE AC1/AC11). `A` is usable, `B` is not.
A = {"organization": {"subscription_status": "active", "billing_type": "stripe_subscription",
                      "organization_type": "claude_max"},
     "account": {"has_claude_max": True, "has_claude_pro": False}}
B = {"organization": {"subscription_status": "canceled", "billing_type": "none",
                      "organization_type": "claude_team"},
     "account": {"has_claude_max": False, "has_claude_pro": False}}
# PI-N1 R7 (Task 7): every fake-run injection patches the refresh-only resolver to this one fixed absolute path
# and compares argv with it, so no refresh unit test depends on a host tmux binary (spec §5).
TMUX = "/test/pi-n1/tmux"
NATIVE = "pm-native-1"
CWD = "/work/pm"
TS = "2026-10-01T00:00:00.000Z"
PM_ROSTER = '[seats.pm]\nnickname = "Om Pusing"\nposition = "PM"\n'
RESUME_IDS = ["new"]  # spike S1 variant A (jobs killed by /exit); variant B: ["old", "new"]


def bash_text(log, tail="."):
    return f"Command running in background with ID: b. Output is being written to: {log}{tail}"


def _user(result, content):
    return {"type": "user", "timestamp": TS, "toolUseResult": result, "message": {"role": "user", "content": content}}


def bash_start(job_id, text, ts=TS):
    return {**_user({"backgroundTaskId": job_id}, [{"type": "tool_result", "tool_use_id": "t", "content": text}]),
            "timestamp": ts}


def monitor_start(job_id, ts=TS):
    return {**_user({"taskId": job_id, "timeoutMs": 300000}, [{"type": "tool_result", "content": "Monitor started"}]),
            "timestamp": ts}


def agent_start(job_id, log, ts=TS):
    return {**_user({"isAsync": True, "status": "async_launched", "agentId": job_id, "outputFile": log},
                    [{"type": "tool_result", "content": "Async agent launched"}]), "timestamp": ts}


def notice(job_id, status=None, event=None):
    parts = [f"<task-id>{job_id}</task-id>"]
    if status is not None:
        parts.append(f"<status>{status}</status>")
    if event is not None:
        parts.append(f"<event>{event}</event>")
    return "<task-notification>" + "".join(parts) + "</task-notification>"


def queue_op(text, operation="enqueue"):
    return {"type": "queue-operation", "operation": operation, "content": text}


def queued_cmd(text):
    return {"type": "attachment", "attachment": {"type": "queued_command", "prompt": text}}


def stop_result(job_id, message=None):
    return _user({"message": message or f"Successfully stopped task: {job_id} (sleep 600)", "task_id": job_id,
                  "task_type": "local_bash"}, [])


def session_start(hook_name):
    return {"type": "attachment", "attachment": {"type": "hook_success", "hookEvent": "SessionStart",
                                                 "hookName": hook_name}}


def assistant(model=MODEL):
    return {"type": "assistant", "message": {"model": model, "stop_reason": "end_turn", "usage": {"input_tokens": 1}}}


def _raise(exc):
    def run(argv, **kwargs):
        raise exc
    return run


class RBase(Base):
    def setUp(self):
        super().setUp()
        self.home = os.environ["CLAUDE_HOME"]
        self.env = {"CLAUDE_CODE_SESSION_ID": NATIVE, "CLAUDE_HOME": self.home,
                    "TMUX": "/tmp/tmux-1/default,123,0", "TMUX_PANE": "%1"}
        self.roster(PM_ROSTER)
        self.runs, self.run_kwargs = [], []
        # LANE-PRUNE R18: the refresh guard reads a fresh profile; the default suite answer is usable.
        guard = mock.patch.object(account_guard, "profile_reader", lambda config_dir: A)
        guard.start()
        self.addCleanup(guard.stop)

    def roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        seed_config(self.conn, text)

    def sock_path(self, native):
        """A real file `msg-<native>.sock`: the row reads as a live messaging socket. One path per session, because
        `upsert_session` deletes every other Claude row that has the same socket (`sessions.py:74-76`, P14)."""
        path = os.path.join(self.tmp.name, f"msg-{native}.sock")
        open(path, "w").close()
        return path

    def register(self, name="pm", native=NATIVE, cwd=CWD, model=None, harness="claude", seat=None):
        sessions.upsert_session(self.conn, name, harness, native, self.sock_path(native), cwd, model, "t",
                                adapters={"claude": Fake(), "codex": Fake()})
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        if seat:  # §3.6/§3.8: the refresh caller's active occupancy at `seat@p`
            with anjir.tx(self.conn):
                occupancy.occupy(self.conn, anjir.get_session(self.conn, name), seat, None, "register")

    def transcript(self, *records, native=NATIVE, cwd=CWD, raw=None):
        path = context.transcript_path({"cwd": cwd, "native_id": native}, self.env)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as f:
            f.write(raw if raw is not None else jl(*records).encode("utf-8"))
        return path

    def call(self, env=None, **kw):
        """Call `refresh_main` with defaults; the fake `run` records every tmux argv in `self.runs`."""
        def run(argv, **kwargs):
            self.runs.append(argv)
            self.run_kwargs.append(kwargs)
            return types.SimpleNamespace(returncode=0, stdout="", stderr="")
        args = {"title": "refresh pm", "file": None, "model": None, "permission_mode": "auto", "wait": None,
                "entry": "/repo/anjir.py", "stdin": io.StringIO("State: done\n"), "run": run}
        args.update(kw)
        with mock.patch.object(refresh, "resolve_tmux", return_value=TMUX):
            return refresh.refresh_main(self.conn, self.env if env is None else env, **args)

    def state(self):
        count = lambda table: self.conn.execute(f"SELECT COUNT(*) FROM {table}").fetchone()[0]
        return tuple(count(table) for table in ("events", "handoffs", "handovers"))

    def reset_offers(self):
        self.conn.execute("UPDATE handovers SET state='cancelled' WHERE state='open'")

    def cli(self, *argv):
        """`anjir.main(argv)` with the environment cleared to the test's identity and database.

        LANE-PRUNE R18: the cleared environment keeps the suite's temporary `HOME` (read before the patch),
        unless `self.env` sets `HOME` itself, so `os.path.expanduser("~")` never falls back to the password
        database: `account_guard.refuse_unusable` -> `quota_lib.claude_liveness` writes the liveness cache
        under the test's temporary home, never the real one.
        """
        out, err = io.StringIO(), io.StringIO()
        env = {"HOME": os.environ["HOME"], "ANJIR_DB": self.db, **self.env}
        with mock.patch.dict(os.environ, env, clear=True), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(list(argv))
        return rc, out.getvalue(), err.getvalue()


class TestBackgroundJobs(RBase):
    def jobs(self, *records, raw=None):
        return refresh.background_jobs(self.transcript(*records, raw=raw), NATIVE, CWD)

    def test_c1_starts_of_all_three_kinds_with_no_end(self):
        no_ts = bash_start("b2", "no log line here")
        del no_ts["timestamp"]
        mixed = bash_start("b5", bash_text("/p/b5.output"))
        mixed["message"]["content"].insert(0, "plain")  # a non-dict item before the tool_result
        path = self.transcript(
            bash_start("b1", bash_text("/p/b1.output"), ts="2026-10-01T00:00:01.000Z"),
            monitor_start("m1", ts="2026-10-01T00:00:02.000Z"),
            agent_start("a1", "/p/a1.output", ts="2026-10-01T00:00:03.000Z"),
            no_ts,
            bash_start("b3", bash_text("/p/b3.output", tail="\nRead it with TaskOutput."),
                       ts="2026-10-01T00:00:04.000Z"),
            bash_start("b1", bash_text("/p/other.output"), ts="2026-10-01T00:00:05.000Z"),
            _user({"isAsync": True, "status": "async_launched", "agentId": "a2", "outputFile": 7}, []),
            bash_start("b4", ["plain", {"type": "image"}, {"type": "text", "text": bash_text("/p/b4.output")}]),
            mixed,
            {"type": "user", "timestamp": TS, "toolUseResult": {"backgroundTaskId": "b6"}})  # no `message` at all
        jobs, reason = refresh.background_jobs(path, NATIVE, "/work/a.b")
        derived = lambda job_id: f"/private/tmp/claude-{os.getuid()}/-work-a-b/{NATIVE}/tasks/{job_id}.output"
        self.assertIsNone(reason)
        with self.subTest(px8_derived_log_symlink_realpath=True):
            # PX8 §5 (AC4): `_derived_log` encodes `os.path.realpath(cwd)` through the shared public
            # encoder, so a symlinked cwd yields the real directory's key, not the link's.
            real = os.path.join(os.path.realpath(self.tmp.name), "re.al_ dir")
            os.makedirs(real, exist_ok=True)
            link = os.path.join(os.path.realpath(self.tmp.name), "link-cwd")
            if not os.path.lexists(link):
                os.symlink(real, link)
            self.assertNotEqual(link, os.path.realpath(link))
            self.assertEqual(refresh._derived_log(NATIVE, link, "j1"),
                             f"/private/tmp/claude-{os.getuid()}/"
                             f"{context.encode_cwd(os.path.realpath(link))}/{NATIVE}/tasks/j1.output")
            self.assertNotEqual(refresh._derived_log(NATIVE, link, "j1"),
                                f"/private/tmp/claude-{os.getuid()}/"
                                f"{context.encode_cwd(link)}/{NATIVE}/tasks/j1.output")
            self.assertFalse(hasattr(context, "_encode_cwd"),
                             "the private encoder name is replaced by the public encode_cwd")
        self.assertEqual([(j["id"], j["kind"], j["started"], j["log"], j["end"]) for j in jobs], [
            ("b1", "bash", "2026-10-01T00:00:01.000Z", "/p/b1.output", None),
            ("m1", "monitor", "2026-10-01T00:00:02.000Z", derived("m1"), None),
            ("a1", "agent", "2026-10-01T00:00:03.000Z", "/p/a1.output", None),
            ("b2", "bash", "-", derived("b2"), None),
            ("b3", "bash", "2026-10-01T00:00:04.000Z", "/p/b3.output", None),
            ("a2", "agent", TS, derived("a2"), None), ("b4", "bash", TS, "/p/b4.output", None),
            ("b5", "bash", TS, "/p/b5.output", None), ("b6", "bash", TS, derived("b6"), None)])

    def test_c2_ends(self):
        path = self.transcript(
            bash_start("b1", bash_text("/p/b1")), bash_start("b2", bash_text("/p/b2")),
            bash_start("b3", bash_text("/p/b3")), monitor_start("m1"), monitor_start("m2"), monitor_start("m3"),
            monitor_start("m4"), agent_start("a1", "/p/a1"), monitor_start("m5"), bash_start("b6", bash_text("/p/b6")),
            queue_op(notice("b1", status="completed")),
            queued_cmd(notice("b2", status="failed")),
            stop_result("b3"),
            stop_result("m1"),
            queue_op(notice("m2", event="[Monitor expired after 30m with no events delivered.]"), operation="remove"),
            queue_op(notice("m3", event="one line of output")),
            stop_result("m4", message="Error: could not stop task m4"),
            queue_op(notice("a1", status="killed")),
            queue_op(notice("m5", event="[Monitor expired after 30m\nwith no events delivered.]")),
            queue_op("<task-notification><status>completed</status></task-notification>"
                     + notice("b6", status="completed")))  # a block without a task id does not stop the next block
        jobs, reason = refresh.background_jobs(path, NATIVE, CWD)
        self.assertIsNone(reason)
        self.assertEqual({j["id"]: j["end"] for j in jobs}, {
            "b1": "completed", "b2": "failed", "b3": "stopped", "m1": "stopped", "m2": "expired", "m3": None,
            "m4": None, "a1": "killed", "m5": "expired", "b6": "completed"})

    def test_c3_session_boundary(self):
        old, new = bash_start("old", bash_text("/p/old")), bash_start("new", bash_text("/p/new"))
        ids = lambda *records: [j["id"] for j in self.jobs(*records)[0]]
        self.assertEqual(ids(old, new), ["old", "new"])
        self.assertEqual(ids(old, session_start("SessionStart:startup"), new), ["new"])
        self.assertEqual(ids(old, session_start("SessionStart:startup"), new, session_start("SessionStart:startup"),
                             bash_start("last", bash_text("/p/last"))), ["last"])
        self.assertEqual(ids(old, session_start("SessionStart:resume"), new), RESUME_IDS)
        self.assertEqual(ids(old, session_start("SessionStart:compact"), new), ["old", "new"])
        self.assertEqual(ids(old, {"type": "attachment", "attachment": {"hookEvent": "SessionStart",
                                                                        "hookName": ["x"]}}, new), ["old", "new"])
        self.assertEqual(ids(old, {"type": "attachment", "attachment": {"hookEvent": "PreToolUse",
                                                                        "hookName": "SessionStart:startup"}}, new),
                         ["old", "new"])

    def test_c4_ignored_records_and_reader_rules(self):
        start, stop = bash_start("b1", bash_text("/p/b1")), stop_result("b1")
        with self.subTest("sidechain records"):
            jobs, _ = self.jobs({**bash_start("s1", bash_text("/p/s1")), "isSidechain": True}, start,
                                {**stop, "isSidechain": True})
            self.assertEqual([(j["id"], j["end"]) for j in jobs], [("b1", None)])
        with self.subTest("notice text outside a carrier ends nothing"):
            text = notice("b1", status="completed")
            in_result = {"type": "user", "message": {"role": "user", "content": [
                {"type": "tool_result", "content": text}]}}
            in_assistant = {"type": "assistant", "message": {"content": [{"type": "text", "text": text}]}}
            in_user_text = {"type": "user", "message": {"role": "user", "content": text}}
            jobs, _ = self.jobs(start, in_result, in_assistant, in_user_text)
            self.assertEqual([j["end"] for j in jobs], [None])
        with self.subTest("end for an unknown id"):
            self.assertEqual(self.jobs(queue_op(notice("zz", status="completed")), stop_result("zz")), ([], None))
        with self.subTest("non-dict toolUseResult and string content"):
            jobs, reason = self.jobs(
                {"type": "user", "toolUseResult": "Error: x", "message": {"role": "user", "content": "plain"}},
                {"type": "user", "toolUseResult": ["a"], "message": {"role": "user", "content": "plain"}}, start)
            self.assertEqual(([j["id"] for j in jobs], reason), (["b1"], None))
        with self.subTest("partial last line"):
            jobs, reason = self.jobs(raw=jl(start).encode() + b'{"type": "user", "toolUseR')
            self.assertEqual((len(jobs), reason), (1, None))
        with self.subTest("non-UTF-8 byte"):
            jobs, reason = self.jobs(raw=b'{"type": "user", "note": "\xff"}\n' + jl(start).encode())
            self.assertEqual((len(jobs), reason), (1, None))
        with self.subTest("non-object JSON lines and blank lines"):
            jobs, reason = self.jobs(raw=b'[1, 2]\n\n"text"\nnull\n' + jl(start).encode())
            self.assertEqual((len(jobs), reason), (1, None))
        with self.subTest("invalid line with a newline"):
            self.assertEqual(self.jobs(raw=b'{"type": "user"\n' + jl(start).encode()), (None, "transcript unreadable"))
        with self.subTest("file problems"):
            self.assertEqual(refresh.background_jobs(os.path.join(self.tmp.name, "none.jsonl"), NATIVE, CWD),
                             (None, "transcript not found"))
            self.assertEqual(refresh.background_jobs(os.path.dirname(self.transcript()), NATIVE, CWD),
                             (None, "transcript unreadable"))
        with self.subTest("records that only look like a start or an end"):
            lookalike = [_user(result, []) for result in (
                {"taskId": "t9"}, {"timeoutMs": 5}, {"isAsync": True}, {"isAsync": True, "agentId": "a9"},
                {"status": "async_launched", "agentId": "a8"})]
            assistant_typed = {**bash_start("t1", bash_text("/p/t1")), "type": "assistant"}
            stop_typed = {**stop_result("b1"), "type": "assistant"}
            attached = [{"type": "attachment"}, {"type": "attachment", "attachment": "x"},
                        {"type": "user", "attachment": {"type": "queued_command",
                                                        "prompt": notice("b1", status="completed")}}]
            jobs, reason = self.jobs(start, *lookalike, assistant_typed, stop_typed, *attached)
            self.assertEqual(([(j["id"], j["end"]) for j in jobs], reason), ([("b1", None)], None))


class FakeTime:
    """Injected `clock`/`sleep`: sleeping advances the clock; `on_sleep(n)` runs after the nth sleep."""
    def __init__(self, on_sleep=None):
        self.now, self.sleeps, self.on_sleep = 0.0, [], on_sleep

    def clock(self):
        return self.now

    def sleep(self, seconds):
        self.sleeps.append(seconds)
        self.now += seconds
        if self.on_sleep:
            self.on_sleep(len(self.sleeps))


class FakeClaude:
    """`busy` / `alive`: how many polls still answer mid-turn / alive (float("inf") never stops)."""
    def __init__(self, busy=0, alive=0):
        self.busy, self.alive, self.sessions = busy, alive, []  # native id of every polled session

    def is_mid_turn(self, session):
        self.sessions.append(session["native_id"])
        if self.busy > 0:
            self.busy -= 1
            return True
        return False

    def is_alive(self, session):
        self.sessions.append(session["native_id"])
        if self.alive > 0:
            self.alive -= 1
            return True
        return False


class TestRelay(RBase):
    STEPS = ["start", "offer", "idle", "exit", "gone", "launch", "accept"]

    def setUp(self):
        super().setUp()
        self.log = os.path.join(self.tmp.name, "relay.log")
        self.reset()

    def reset(self):
        for table in ("handovers", "sessions", "events", "occupancies"):
            self.conn.execute(f"DELETE FROM {table}")
        self.register(seat="pm")
        self.conn.execute("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file, model,"
                          " permission_mode, created_at, updated_at) VALUES('h-r1','pm','pm','claude',?,"
                          "'handoff:w-1',?,'auto',1,1)", (NATIVE, MODEL))
        if os.path.exists(self.log):
            os.remove(self.log)
        self.keys, self.kwargs, self.ft = [], [], FakeTime()

    def relay(self, claude, after_launch=None, fail_at=None, run_error=None, log_path=None, launch_command="claude"):
        """Run the relay with a fake tmux. The fake records each send-keys call; when the launch text is typed it
        sets the offer state to `after_launch` (the successor accepting or the user cancelling). PX5 R5: the
        launcher command is threaded through to `_offer_launch`, defaulting to literal `claude`."""
        def run(argv, **kwargs):
            self.assertEqual(argv[:6], [TMUX, "-S", "/tmp/s", "send-keys", "-t", "%1"])
            self.keys.append(argv[6:])
            self.kwargs.append(kwargs)
            if run_error:
                raise run_error
            if argv[6] == "-l" and argv[7].startswith(("claude ", "'")) and after_launch:
                self.conn.execute("UPDATE handovers SET state=?, accepted_by='succ' WHERE id='h-r1'", (after_launch,))
            return types.SimpleNamespace(returncode=1 if fail_at == len(self.keys) - 1 else 0, stdout="", stderr="")
        with mock.patch.object(refresh, "resolve_tmux", return_value=TMUX):
            return refresh.relay_main(self.conn, "h-r1", "%1", "/tmp/s", adapters={"claude": claude}, run=run,
                                      sleep=self.ft.sleep, clock=self.ft.clock, log_path=log_path or self.log,
                                      launch_command=launch_command)

    def lines(self):
        with open(self.log) as f:
            return f.read().splitlines()

    def open_state(self):
        return self.conn.execute("SELECT state FROM handovers WHERE id='h-r1'").fetchone()[0]

    def last_event(self):
        """(step, result) of the newest `refresh_relay` event."""
        row = self.conn.execute("SELECT detail FROM events WHERE kind='refresh_relay' ORDER BY id DESC LIMIT 1").fetchone()
        detail = json.loads(row[0])
        return detail["step"], detail["result"]

    def test_c10_relay_happy_path_and_early_stops(self):
        launch = handover._offer_launch("h-r1", "project-manager", "handoff:w-1", MODEL, "auto", False, launch_command=LAUNCHER)
        literal = handover._offer_launch("h-r1", "project-manager", "handoff:w-1", MODEL, "auto", False)
        # PX5 R5: a launcher path containing a space is shell-quoted, while the literal fallback is bare `claude`
        self.assertTrue(launch.startswith(f"'{LAUNCHER}' --model {MODEL} --permission-mode auto "))
        self.assertTrue(literal.startswith(f"claude --model {MODEL} --permission-mode auto "))
        with self.subTest("happy path"):
            claude = FakeClaude(busy=2, alive=3)
            self.assertEqual(self.relay(claude, after_launch="accepted", launch_command=LAUNCHER), 0)
            self.assertEqual(claude.sessions, [NATIVE] * 7)  # 3 mid-turn polls and 4 alive polls, all of the sender
            self.assertEqual(self.kwargs, [{"capture_output": True, "text": True, "timeout": 5}] * 4)
            self.assertEqual(self.keys, [["-l", "/exit"], ["Enter"], ["-l", launch], ["Enter"]])
            lines = self.lines()
            self.assertEqual([l.split(" ", 2)[1] for l in lines], self.STEPS)
            self.assertEqual([l.split(" ", 1)[1] for l in lines], [
                "start relay for offer h-r1 on pane %1", "offer offer h-r1 open; sender project-manager@p", "idle sender turn ended",
                "exit /exit sent", "gone sender gone", "launch successor launch command typed",
                "accept handover accepted by succ"])
            self.assertRegex(lines[0], r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ start relay for offer h-r1 on pane %1$")
            self.assertTrue(lines[-1].endswith(" accept handover accepted by succ"))
            events = [json.loads(r[0]) for r in self.conn.execute(
                "SELECT detail FROM events WHERE kind='refresh_relay' ORDER BY id")]
            self.assertEqual([(e["offer"], e["step"], e["result"]) for e in events],
                             [("h-r1", step, "ok") for step in self.STEPS])
            self.assertEqual(self.ft.sleeps, [1, 1, 1, 1, 1, 2])
        with self.subTest("log write fails"):
            self.reset()
            log = os.path.join(self.tmp.name, "no-such-dir", "relay.log")
            self.assertEqual(self.relay(FakeClaude(), after_launch="accepted", log_path=log, launch_command=LAUNCHER), 0)
            self.assertEqual(self.keys, [["-l", "/exit"], ["Enter"], ["-l", launch], ["Enter"]])
            events = [json.loads(r[0]) for r in self.conn.execute(
                "SELECT detail FROM events WHERE kind='refresh_relay' ORDER BY id")]
            self.assertEqual([(e["step"], e["result"]) for e in events],
                             [(step, "ok") for step in self.STEPS])
        with self.subTest("event write fails"):
            self.reset()
            real_event = refresh.db.event

            def failing_event(conn, kind, *a, **kw):
                if kind == "refresh_relay":
                    raise sqlite3.OperationalError("database is locked")
                return real_event(conn, kind, *a, **kw)
            with mock.patch.object(refresh.db, "event", failing_event):
                self.assertEqual(self.relay(FakeClaude(), after_launch="accepted", launch_command=LAUNCHER), 0)
            self.assertEqual(self.keys, [["-l", "/exit"], ["Enter"], ["-l", launch], ["Enter"]])
            self.assertEqual([l.split(" ", 2)[1] for l in self.lines()], self.STEPS)
        with self.subTest("offer not open"):
            self.reset()
            self.conn.execute("UPDATE handovers SET state='cancelled' WHERE id='h-r1'")
            self.assertEqual(self.relay(FakeClaude()), 1)
            self.assertEqual(self.keys, [])
            self.assertTrue(self.lines()[-1].endswith(" offer offer h-r1 is cancelled; nothing to do"))
            self.assertEqual(self.last_event(), ("offer", "failed"))
        with self.subTest("offer missing"):
            self.reset()
            self.conn.execute("DELETE FROM handovers")
            self.assertEqual(self.relay(FakeClaude()), 1)
            self.assertEqual(self.keys, [])
            self.assertTrue(self.lines()[-1].endswith(" offer offer h-r1 is missing; nothing to do"))
        with self.subTest("sender session missing"):
            self.reset()
            self.conn.execute("DELETE FROM sessions")
            self.assertEqual(self.relay(FakeClaude()), 1)
            self.assertEqual(self.keys, [])
            self.assertTrue(self.lines()[-1].endswith(
                " offer sender session of offer h-r1 not found; /exit not sent; offer h-r1 left open"))
        with self.subTest("facade arm passes the launcher through"):
            self.reset()
            with mock.patch.object(refresh, "relay_main", autospec=True, return_value=0) as stub:
                rc, out, err = self.cli("refresh-relay", "--offer", "h-r1", "--pane", "%9",
                                        "--tmux-socket", "/tmp/s", "--launch-command", LAUNCHER)
            self.assertEqual(rc, 0)
            self.assertEqual(stub.call_args.args[1:4], ("h-r1", "%9", "/tmp/s"))
            self.assertEqual(stub.call_args.kwargs["launch_command"], LAUNCHER)
        with self.subTest("facade arm real CLI path"):
            # PX5 fix 1 (code review 1): drive the parser and the dispatch into the real `relay_main` (no stub).
            # A cancelled offer stops it before any tmux or relay side effect, as before PX5.
            self.reset()
            self.conn.execute("UPDATE handovers SET state='cancelled' WHERE id='h-r1'")
            rc, out, err = self.cli("refresh-relay", "--offer", "h-r1", "--pane", "%9", "--tmux-socket", "/tmp/s",
                                    "--launch-command", LAUNCHER)
            self.assertEqual(rc, 1)
            with open(os.path.join(self.tmp.name, "relay-h-r1.log")) as f:
                text = f.read()
            self.assertIn(" start relay for offer h-r1 on pane %9\n", text)
            self.assertIn(" offer offer h-r1 is cancelled; nothing to do\n", text)
        with self.subTest("absent launcher types literal claude"):
            self.reset()
            self.assertEqual(self.relay(FakeClaude(), after_launch="accepted", launch_command=None), 0)
            self.assertEqual(self.keys, [["-l", "/exit"], ["Enter"], ["-l", literal], ["Enter"]])
        with self.subTest("log stamp is UTC"):
            self.reset()
            self.conn.execute("UPDATE handovers SET state='cancelled' WHERE id='h-r1'")
            real = datetime.datetime

            class Clock:
                @staticmethod
                def now(tz=None):  # 12:00 UTC, 19:00 local
                    return real(2026, 10, 1, 12, 0, 0, tzinfo=tz) if tz else real(2026, 10, 1, 19, 0, 0)
            with mock.patch.object(refresh, "datetime", Clock):
                self.relay(FakeClaude())
            self.assertTrue(self.lines()[0].startswith("2026-10-01T12:00:00Z start "), self.lines()[0])

    def test_roster_old_stored_offer_emits_the_canonical_prompt(self):
        """ROSTER R2/AC6: an offer an older build stored under `pm` or `pm@<project>` is relayed with a
        canonical typed launch command, and the stored offer stays findable under either spelling."""
        for stored in ("pm", "pm@p", "project-manager@p"):
            with self.subTest(stored=stored):
                self.reset()
                self.conn.execute("UPDATE handovers SET seat=? WHERE id='h-r1'", (stored,))
                self.assertEqual(self.relay(FakeClaude(busy=0, alive=1), after_launch="accepted"), 0)
                typed = self.keys[2][1]
                self.assertIn("handover accept --seat project-manager,", typed)
                self.assertIn("continue as project-manager", typed)
                self.assertNotIn("--seat pm", typed)
        self.reset()
        self.conn.execute("UPDATE handovers SET seat='pm@p' WHERE id='h-r1'")
        self.assertEqual(handover._open_offer(self.conn, "project-manager@p")["id"], "h-r1")
        self.assertEqual(handover._open_offer(self.conn, "pm@p")["id"], "h-r1")

    def test_c11_relay_stops_before_exit_at_exit_and_at_gone(self):
        launch = handover._offer_launch("h-r1", "project-manager", "handoff:w-1", MODEL, "auto", False)
        with self.subTest("busy past 120 s"):
            self.assertEqual(self.relay(FakeClaude(busy=float("inf"))), 1)
            self.assertEqual(self.keys, [])
            self.assertEqual(self.ft.now, 120)
            self.assertTrue(self.lines()[-1].endswith(
                " idle sender still busy after 120 s; /exit not sent; offer h-r1 left open"))
            self.assertEqual(self.open_state(), "open")
        with self.subTest("offer cancelled while the sender is still mid-turn"):
            self.reset()
            self.ft.on_sleep = lambda n: self.conn.execute(
                "UPDATE handovers SET state='cancelled' WHERE id='h-r1'")
            self.assertEqual(self.relay(FakeClaude(busy=1)), 1)
            self.assertEqual(self.keys, [])
            self.assertTrue(self.lines()[-1].endswith(" idle offer h-r1 is cancelled; /exit not sent"))
            self.assertEqual(self.open_state(), "cancelled")
            self.assertEqual(self.last_event(), ("idle", "failed"))
        with self.subTest("offer deleted while the sender is still mid-turn"):
            self.reset()
            self.ft.on_sleep = lambda n: self.conn.execute("DELETE FROM handovers WHERE id='h-r1'")
            self.assertEqual(self.relay(FakeClaude(busy=1)), 1)
            self.assertEqual(self.keys, [])
            self.assertTrue(self.lines()[-1].endswith(" idle offer h-r1 is missing; /exit not sent"))
            self.assertEqual(self.last_event(), ("idle", "failed"))
        with self.subTest("send-keys fails on /exit"):
            self.reset()
            self.assertEqual(self.relay(FakeClaude(), fail_at=0), 1)
            self.assertEqual(self.keys, [["-l", "/exit"]])
            self.assertTrue(self.lines()[-1].endswith(" exit send-keys failed (1); offer h-r1 left open"))
            self.assertEqual(self.open_state(), "open")
        with self.subTest("send-keys fails on Enter after /exit"):
            self.reset()
            self.assertEqual(self.relay(FakeClaude(), fail_at=1), 1)
            self.assertEqual(self.keys, [["-l", "/exit"], ["Enter"]])
        with self.subTest("tmux cannot run"):
            self.reset()
            self.assertEqual(self.relay(FakeClaude(), run_error=OSError("no tmux")), 1)
            self.assertTrue(self.lines()[-1].endswith(" exit send-keys failed (-1); offer h-r1 left open"))
        with self.subTest("sender alive 60 s after /exit"):
            self.reset()
            self.assertEqual(self.relay(FakeClaude(alive=float("inf"))), 1)
            self.assertEqual(self.keys, [["-l", "/exit"], ["Enter"]])
            self.assertEqual(self.ft.now, 60)
            self.assertTrue(self.lines()[-1].endswith(
                " gone sender still alive 60 s after /exit; successor not started; offer h-r1 left open; "
                f"if the session exits later, type in pane %1: {launch}"))
            self.assertEqual(self.open_state(), "open")
        with self.subTest("send-keys fails on the launch text"):
            self.reset()
            self.assertEqual(self.relay(FakeClaude(), fail_at=2), 1)
            self.assertEqual(self.keys, [["-l", "/exit"], ["Enter"], ["-l", launch]])
            self.assertTrue(self.lines()[-1].endswith(" launch send-keys failed (1); offer h-r1 left open"))

    def test_c12_relay_accept_timeout_and_cancel(self):
        with self.subTest("not accepted after 300 s"):
            self.assertEqual(self.relay(FakeClaude()), 1)
            self.assertEqual(self.open_state(), "open")
            self.assertEqual(self.ft.now, 302)  # 2 s settle once the sender is gone, then the 300 s wait
            self.assertTrue(self.lines()[-1].endswith(" accept not accepted after 300 s; offer h-r1 left open"))
        with self.subTest("cancelled while waiting"):
            self.reset()
            self.assertEqual(self.relay(FakeClaude(), after_launch="cancelled"), 1)
            self.assertEqual(self.open_state(), "cancelled")
            self.assertTrue(self.lines()[-1].endswith(" accept offer h-r1 cancelled"))


MANUAL = "manual path: anjir wrap, anjir handover --seat project-manager, then pm-relay by hand"


class TestRefreshMain(RBase):
    def refuse(self, text, code=2, prefix=False, env=None, **kw):
        before = self.state()
        with self.assertRaises(AnjirError) as cm:
            self.call(env=env, **kw)
        message = str(cm.exception)
        self.assertEqual(cm.exception.code, code, message)
        self.assertTrue(message.startswith(text) if prefix else message == text, message)
        self.assertEqual(self.state(), before)
        self.assertEqual(self.runs, [])

    def test_c5_refusal_lists_active_jobs_and_changes_nothing(self):
        self.register(seat="pm")
        self.transcript(assistant(), bash_start("b1", bash_text("/p/b1.output")), monitor_start("m1"),
                        bash_start("b2", bash_text("/p/b2.output")), queue_op(notice("b2", status="completed")))
        before = self.state()
        rc, lines = self.call()
        derived = f"/private/tmp/claude-{os.getuid()}/-work-pm/{NATIVE}/tasks/m1.output"
        self.assertEqual(rc, 3)
        self.assertEqual(lines, [
            "refresh: refused: 2 background job(s) still running; wait for them or rerun with --wait",
            f"job b1 kind=bash started={TS} log=/p/b1.output",
            f"job m1 kind=monitor started={TS} log={derived}",
            f"refresh: if a listed job has already ended, use the {MANUAL}"])
        self.assertEqual(self.state(), before)
        self.assertEqual(self.runs, [])
        with self.subTest("facade"):
            body = os.path.join(self.tmp.name, "body.md")
            with open(body, "w") as f:
                f.write("State: done\n")
            rc, out, err = self.cli("refresh", "--file", body)
            self.assertEqual(rc, 3)
            self.assertEqual(out.splitlines(), lines)
            rc, out, err = self.cli("refresh", "--wait", "0", "--file", body)
            self.assertEqual((rc, out), (2, ""))
            self.assertIn("anjir: refresh: --wait must be 1-540 seconds\n", err)
        with self.subTest("facade defaults"):
            with mock.patch.object(refresh, "refresh_main", return_value=(0, ["stub"])) as stub:
                rc, out, err = self.cli("refresh", "--wait")
                self.assertEqual((rc, out), (0, "stub\n"))
                kwargs = stub.call_args.kwargs
                self.assertEqual((kwargs["wait"], kwargs["title"], kwargs["permission_mode"]),
                                 (540, "refresh pm", "auto"))
                self.assertEqual((kwargs["file"], kwargs["model"]), (None, None))
                self.assertEqual(kwargs["entry"], os.path.abspath(anjir.__file__))
                self.assertIs(kwargs["stdin"], sys.stdin)
                self.cli("refresh")
                self.assertIsNone(stub.call_args.kwargs["wait"])
                self.cli("refresh", "--wait", "7", "--title", "t", "--permission-mode", "plan", "--model", "m",
                         "--file", "f")
                kwargs = stub.call_args.kwargs
                self.assertEqual((kwargs["wait"], kwargs["title"], kwargs["permission_mode"], kwargs["model"],
                                  kwargs["file"]), (7, "t", "plan", "m", "f"))

    def test_c7_success_writes_handoff_offer_and_starts_relay(self):
        self.register(seat="pm")
        self.transcript(assistant())
        rc, lines = self.call()
        self.assertEqual(rc, 0)
        handoff = self.conn.execute("SELECT * FROM handoffs WHERE state='open'").fetchall()
        self.assertEqual(len(handoff), 1)
        handoff = handoff[0]
        self.assertEqual((handoff["key"], handoff["title"], handoff["body"], handoff["author_native"],
                          handoff["author_harness"], handoff["cwd"]),
                         ("seat:project-manager@p", "refresh pm", "State: done", NATIVE, "claude", os.getcwd()))
        offers = self.conn.execute("SELECT * FROM handovers").fetchall()
        self.assertEqual(len(offers), 1)
        offer = offers[0]
        self.assertEqual((offer["seat"], offer["state"], offer["model"], offer["permission_mode"], offer["file"],
                          offer["from_native"]),
                         ("project-manager@p", "open", MODEL, "auto", f"handoff:{handoff['id']}", NATIVE))
        log = os.path.join(self.tmp.name, f"relay-{offer['id']}.log")
        self.assertEqual(lines, [
            f"handoff {handoff['id']} saved for seat project-manager",
            f"offer {offer['id']} for seat project-manager: open until accepted (model {MODEL})",
            f"relay started in tmux window pm-relay; log: {log}",
            "end this turn now: the relay exits this session when the turn ends and starts the successor in this pane",
            "if the log has no start line within 10 s, the relay did not run: anjir handover cancel --seat project-manager"])
        self.assertEqual(self.runs, [[
            TMUX, "-S", "/tmp/tmux-1/default", "new-window", "-d", "-n", "pm-relay",
            "-e", f"ANJIR_DB={self.db}", "-e", f"CLAUDE_HOME={self.home}", sys.executable, "/repo/anjir.py",
            "refresh-relay", "--offer", offer["id"], "--pane", "%1", "--tmux-socket", "/tmp/tmux-1/default"]])
        self.assertEqual(self.run_kwargs, [{"capture_output": True, "text": True, "timeout": 5}])
        events = self.conn.execute("SELECT detail FROM events WHERE kind='refresh_started'").fetchall()
        self.assertEqual([json.loads(e[0]) for e in events],
                         [{"seat": "project-manager", "handoff": handoff["id"], "offer": offer["id"], "model": MODEL}])
        with self.subTest("--model wins"):
            self.reset_offers()
            self.call(model="claude-sonnet-x")
            self.assertEqual(self.conn.execute("SELECT model FROM handovers WHERE state='open'").fetchone()[0],
                             "claude-sonnet-x")
        with self.subTest("permission mode"):
            self.reset_offers()
            self.call(permission_mode="plan")
            self.assertEqual(self.conn.execute(
                "SELECT permission_mode FROM handovers WHERE state='open'").fetchone()[0], "plan")
        with self.subTest("row model when the transcript has none"):
            self.reset_offers()
            self.transcript({"type": "user", "message": {"role": "user", "content": "hi"}})
            self.conn.execute("UPDATE sessions SET last_model='claude-row-model' WHERE name='pm'")
            self.call()
            self.assertEqual(self.conn.execute("SELECT model FROM handovers WHERE state='open'").fetchone()[0],
                             "claude-row-model")
        unknown = ("refresh: current model unknown while ANJIR_CLAUDE_COMMAND is set; "
                   "use anjir wrap and anjir handover")
        with self.subTest("declared launcher reaches the relay argv"):
            self.reset_offers()
            self.transcript(assistant())
            self.conn.execute("UPDATE sessions SET last_model=NULL WHERE name='pm'")
            self.runs.clear()
            rc, lines = self.call(env={**self.env, "ANJIR_CLAUDE_COMMAND": LAUNCHER})
            self.assertEqual(rc, 0)
            self.assertEqual(self.runs[0][-2:], ["--launch-command", LAUNCHER])
            self.assertEqual(self.conn.execute("SELECT model FROM handovers WHERE state='open'").fetchone()[0],
                             MODEL)
            self.reset_offers()
            self.runs.clear()
            rc, lines = self.call(env={**self.env, "ANJIR_CLAUDE_COMMAND": LAUNCHER}, model=MODEL)
            self.assertEqual(rc, 0)
            self.assertEqual(self.runs[0][-2:], ["--launch-command", LAUNCHER])
            self.assertEqual(self.conn.execute("SELECT model FROM handovers WHERE state='open'").fetchone()[0],
                             MODEL)
        with self.subTest("empty launcher is absent from the relay argv"):
            self.reset_offers()
            self.transcript(assistant())
            self.runs.clear()
            rc, lines = self.call(env={**self.env, "ANJIR_CLAUDE_COMMAND": ""})
            self.assertEqual(rc, 0)
            self.assertNotIn("--launch-command", self.runs[0])
        with self.subTest("declared launcher with an unknown current model refuses"):
            for kw in ({}, {"model": "claude-sonnet-x"}):
                self.reset_offers()
                self.transcript({"type": "user", "message": {"role": "user", "content": "hi"}})
                self.conn.execute("UPDATE sessions SET last_model=NULL WHERE name='pm'")
                self.runs.clear()
                self.refuse(unknown, env={**self.env, "ANJIR_CLAUDE_COMMAND": LAUNCHER}, **kw)
        with self.subTest("declared launcher refuses a mismatching --model"):
            self.reset_offers()
            self.transcript(assistant())
            self.runs.clear()
            self.refuse("refresh: --model claude-sonnet-x does not match current model "
                        f"{MODEL} while ANJIR_CLAUDE_COMMAND is set; use anjir wrap and anjir handover",
                        env={**self.env, "ANJIR_CLAUDE_COMMAND": LAUNCHER}, model="claude-sonnet-x")
        with self.subTest("undeclared launcher keeps the unknown-current text"):
            self.reset_offers()
            self.transcript({"type": "user", "message": {"role": "user", "content": "hi"}})
            self.conn.execute("UPDATE sessions SET last_model=NULL WHERE name='pm'")
            self.runs.clear()
            self.refuse("refresh: current model unknown; pass --model")
        with self.subTest("CLAUDE_HOME unset forwards the resolved root"):
            self.reset_offers()
            self.transcript(assistant())
            self.runs.clear()
            env = {k: v for k, v in self.env.items() if k != "CLAUDE_HOME"}
            # SO2a §3.1: refresh now always forwards the resolved (bootstrap-aware) Claude home.
            with mock.patch.object(refresh.paths, "integration", return_value=self.home) as integ:
                self.call(env=env)
            self.assertIn(mock.call("claude_home", env=env), integ.call_args_list, integ.call_args_list)
            self.assertIn(f"CLAUDE_HOME={self.home}", self.runs[0], self.runs[0])
        with self.subTest("refresh_started event write fails"):
            self.reset_offers()
            self.runs.clear()
            real_event = refresh.db.event

            def failing_event(conn, kind, *a, **kw):
                if kind == "refresh_started":
                    raise sqlite3.OperationalError("database is locked")
                return real_event(conn, kind, *a, **kw)
            with mock.patch.object(refresh.db, "event", failing_event):
                rc, lines = self.call()
            self.assertEqual(rc, 0)
            self.assertEqual(len(lines), 5)
            self.assertEqual(lines[3], "end this turn now: the relay exits this session when the turn ends and "
                                       "starts the successor in this pane")
            self.assertEqual(len(self.runs), 1)
            offer = self.conn.execute("SELECT id FROM handovers WHERE state='open'").fetchone()
            self.assertIsNotNone(offer)
        for wait in (1, 540):  # both ends of the range are accepted
            with self.subTest(wait=wait):
                self.reset_offers()
                self.transcript(assistant())
                self.assertEqual(self.call(wait=wait)[0], 0)

    def test_c8_each_precondition_failure_changes_nothing(self):
        self.refuse("refresh: this session is not registered; run anjir register")
        self.register("cx", native="t1", harness="codex")
        self.refuse("refresh: only Claude Code sessions can refresh; use anjir wrap and anjir handover",
                    env={**self.env, "CODEX_THREAD_ID": "t1"})
        self.register(seat="pm")
        # SO2a §3.4: the retired file is not a runtime source, so a bad one no longer refuses; the seeded
        # user seat still resolves. Reach the no-seat precondition by ending the caller's occupancy.
        self.roster("this is not toml = = =\n")
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='test'"
                          " WHERE harness='claude' AND native_id=? AND state='active'", (NATIVE,))
        self.refuse("refresh: session pm holds no seat")
        self.roster(PM_ROSTER)
        # restore the pm occupancy for the later precondition checks
        self.conn.execute("UPDATE occupancies SET state='active', ended_reason=NULL"
                          " WHERE harness='claude' AND native_id=?", (NATIVE,))
        self.roster(PM_ROSTER + '[seats.dev]\nnickname = "Dev"\nposition = "Developer"\n')
        self.register("dev", native="dev-native", seat="dev")
        self.refuse("refresh: only the project-manager seat can refresh (this session holds seat code-writer); "
                    "use anjir wrap and anjir handover", code=4, env={**self.env, "CLAUDE_CODE_SESSION_ID": "dev-native"})
        self.roster(PM_ROSTER)
        no_socket = ("refresh: session project-manager has no messaging socket; liveness unknown; nothing was sent; "
                     "use anjir wrap and anjir handover")
        for empty in (None, ""):
            with self.subTest(socket=empty):
                self.conn.execute("UPDATE sessions SET socket=? WHERE name='pm'", (empty,))
                self.refuse(no_socket)
                self.refuse(no_socket, env={k: v for k, v in self.env.items() if k != "TMUX"})  # before the tmux check
        self.conn.execute("UPDATE sessions SET socket=? WHERE name='pm'", (self.sock_path(NATIVE),))
        for missing in ("TMUX", "TMUX_PANE"):
            self.refuse("refresh: not inside tmux; use anjir wrap and anjir handover",
                        env={k: v for k, v in self.env.items() if k != missing})
        self.conn.execute("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file, model,"
                          " permission_mode, created_at, updated_at) VALUES('h-open','pm@p','claude-aaaa1111',"
                          "'claude',?,'handoff:w-0',NULL,'auto',1,1)", (NATIVE,))
        self.refuse("refresh: seat project-manager@p already has an open offer (anjir handover cancel --seat project-manager@p)")
        self.reset_offers()
        for bad in (0, 541):
            self.refuse("refresh: --wait must be 1-540 seconds", wait=bad)
        gone = os.path.join(self.tmp.name, "gone.md")
        self.refuse(f"refresh: {gone} cannot be read", file=gone)
        binary = os.path.join(self.tmp.name, "binary.md")
        with open(binary, "wb") as f:
            f.write(b"\xff\xfe")
        self.refuse(f"refresh: {binary} cannot be read", file=binary)
        self.transcript()
        self.refuse("refresh: current model unknown; pass --model")
        self.transcript(assistant())
        class Tty(io.StringIO):
            def isatty(self):
                return True
        self.refuse("wrap: body must be 1-8000 characters (got 0)", stdin=Tty("ignored\n"))  # a tty is never read
        self.refuse("wrap: body must be 1-8000 characters (got 0)", stdin=io.StringIO("  \n"))
        with self.subTest("undecodable standard input"):
            class Undecodable(io.StringIO):
                def read(self, *a, **kw):
                    raise UnicodeDecodeError("utf-8", b"\xff", 0, 1, "invalid start byte")
            self.refuse("refresh: standard input cannot be read", stdin=Undecodable())
        with self.subTest("unreadable standard input"):
            class Unreadable(io.StringIO):
                def read(self, *a, **kw):
                    raise OSError("boom")
            self.refuse("refresh: standard input cannot be read", stdin=Unreadable())
        self.refuse("wrap: title must be one line of 1-80 characters", title="")
        os.remove(context.transcript_path({"cwd": CWD, "native_id": NATIVE}, self.env))
        self.refuse(f"refresh: cannot check background jobs: transcript not found; {MANUAL}", model=MODEL)

    def test_c9_relay_start_failure_cancels_offer_and_keeps_handoff(self):
        self.register(seat="pm")
        self.transcript(assistant())
        failing = (("rc 1", lambda argv, **kw: types.SimpleNamespace(returncode=1, stdout="", stderr="no server"),
                    "tmux exit 1"),
                   ("OSError", _raise(OSError("boom")), "OSError: boom"),
                   ("timeout", _raise(subprocess.TimeoutExpired("tmux", 5)),
                    "TimeoutExpired: Command 'tmux' timed out after 5 seconds"))
        for label, run, reason in failing:
            with self.subTest(label):
                with self.assertRaises(AnjirError) as cm:
                    self.call(run=run)
                offer = self.conn.execute("SELECT id, state FROM handovers ORDER BY rowid DESC LIMIT 1").fetchone()
                handoff = self.conn.execute("SELECT id, state FROM handoffs ORDER BY rowid DESC LIMIT 1").fetchone()
                message = str(cm.exception)
                self.assertEqual(cm.exception.code, 2)
                self.assertTrue(message.startswith("refresh: relay window did not start ("), message)
                self.assertIn(reason, message)
                self.assertTrue(message.endswith(f"); offer {offer['id']} cancelled; handoff {handoff['id']} stays open"),
                                message)
                self.assertEqual((offer["state"], handoff["state"]), ("cancelled", "open"))

    def test_c6_wait_continues_when_jobs_end_and_times_out_otherwise(self):
        self.register(seat="pm")
        derived = f"/private/tmp/claude-{os.getuid()}/-work-pm/{NATIVE}/tasks/m1.output"
        start = (assistant(), bash_start("b1", bash_text("/p/b1.output")), monitor_start("m1"))
        path = self.transcript(*start)

        def on_sleep(n):
            if n == 2:
                with open(path, "a") as f:
                    f.write(jl(queue_op(notice("b1", status="completed")), stop_result("m1")))
        ft = FakeTime(on_sleep)
        rc, lines = self.call(wait=60, sleep=ft.sleep, clock=ft.clock)
        self.assertEqual((rc, ft.sleeps), (0, [2, 2]))
        self.assertEqual(self.conn.execute("SELECT body FROM handoffs WHERE state='open'").fetchone()[0],
                         "State: done\n\nBackground jobs waited for by anjir refresh --wait:\n"
                         "- job b1 kind=bash end=completed log=/p/b1.output\n"
                         f"- job m1 kind=monitor end=stopped log={derived}")
        with self.subTest("times out"):
            self.reset_offers()
            self.transcript(*start)
            before, ft = self.state(), FakeTime()
            rc, lines = self.call(wait=4, sleep=ft.sleep, clock=ft.clock)
            self.assertEqual(rc, 3)
            self.assertEqual(lines[0], "refresh: refused: 2 background job(s) still running after --wait 4 s")
            self.assertEqual(ft.sleeps, [2, 2])
            self.assertEqual(self.state(), before)
        with self.subTest("transcript unreadable during the wait"):
            self.transcript(*start)
            ft = FakeTime(lambda n: self.transcript(raw=b"{bad\n{bad\n"))
            with self.assertRaises(AnjirError) as cm:
                self.call(wait=60, sleep=ft.sleep, clock=ft.clock)
            self.assertEqual(str(cm.exception), f"refresh: cannot check background jobs: transcript unreadable; {MANUAL}")
        with self.subTest("body over 8000 characters after the waited section"):
            self.transcript(*start)
            ft = FakeTime(lambda n: self.transcript(*start, queue_op(notice("b1", status="completed")),
                                                    stop_result("m1")))
            before = self.state()
            with self.assertRaises(AnjirError) as cm:
                self.call(wait=60, sleep=ft.sleep, clock=ft.clock, stdin=io.StringIO("x" * 7990))
            self.assertTrue(str(cm.exception).startswith("wrap: body must be 1-8000 characters (got "))
            self.assertEqual(self.state(), before)


class TestPiRefreshTmuxResolver(RBase):
    """PI-N1 R7/AC6 (Task 7): `refresh.resolve_tmux`, the refresh-only, call-time, never-raising tmux resolver.

    This is the single named exception of spec §5: it runs the REAL resolver — against the host's files in
    clause (1), against candidates patched absent in clause (2) — and never patches the resolver to a fixed
    absolute path. Every other fake-run injection in this file patches it to `TMUX` instead. One discovered
    method, subtests only, so the suite delta stays +1; Task 9 extends this same method with the pi-refresh
    no-write refusal.
    """

    CANDIDATES = (handoffs.TMUX_BIN, "/usr/local/bin/tmux", "/usr/bin/tmux")

    def candidate_files(self, present=(), executable=None, extra=()):
        """Patch the resolver's existence/executable probes only: the candidate paths answer from `present` and
        `executable` (default: present), and EVERY other path calls the real function saved before patching, so
        nothing else in the process sees a stubbed `os`. Returns the two patch context managers, never a patch of
        the resolver itself."""
        real_isfile, real_access = os.path.isfile, os.access
        here, runs = set(present), set(present if executable is None else executable)
        known = set(self.CANDIDATES) | set(extra)

        def isfile(path, *args, **kwargs):
            path = os.fspath(path)
            return path in here if path in known else real_isfile(path, *args, **kwargs)

        def access(path, *args, **kwargs):
            path = os.fspath(path)
            return path in runs if path in known else real_access(path, *args, **kwargs)

        return (mock.patch.object(refresh.os.path, "isfile", side_effect=isfile),
                mock.patch.object(refresh.os, "access", side_effect=access))

    def test_pi_refresh_tmux_resolver(self):
        with self.subTest("clause 1: the real host lookup returns an absolute existing executable"):
            found = refresh.resolve_tmux()
            self.assertIsNotNone(found, "no tmux resolved on this host; the acceptance host must have tmux")
            self.assertTrue(os.path.isabs(found), found)
            self.assertTrue(os.path.isfile(found), found)
            self.assertTrue(os.access(found, os.X_OK), found)
            if sys.platform == "darwin":  # R7: the literal C4 path, regardless of PATH
                self.assertEqual(found, "/opt/homebrew/bin/tmux")
        with self.subTest("clause 2: every candidate absent -> None and no tmux call"):
            fake = mock.Mock()
            env = {"TMUX": "/tmp/tmux-1/default,1,0", "TMUX_PANE": "%1"}
            isfile, access = self.candidate_files()
            with mock.patch.object(refresh.shutil, "which", return_value=None) as which, isfile, access:
                self.assertIsNone(refresh.resolve_tmux())
                # the bare name, not a path: `which` is the PATH lookup the resolver owns
                self.assertEqual(which.call_args_list, [mock.call("tmux")])
                self.assertEqual(refresh._keys(fake, "/tmp/s", "%1", "text"), -1)
                self.assertEqual(fake.call_count, 0)
                self.assertEqual(refresh._start_relay(env, "/repo/anjir.py", "h-1", "", fake), "tmux not found")
                self.assertEqual(fake.call_count, 0)
                # PI-N1 Task 9: the same absent-candidate state refuses `pi-refresh` before any write, with
                # no tmux call and no launch line (the real resolver is never patched here).
                sessions.upsert_session(self.conn, "pi-pm", "pi", PI_NATIVE, None, CWD, None, "t",
                                        adapters={"claude": Fake(), "codex": Fake()})
                self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='pi-pm'")
                with anjir.tx(self.conn):
                    occupancy.occupy(self.conn, anjir.get_session(self.conn, "pi-pm"), "pm", None, "register")
                before = (self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0],
                          self.conn.execute("SELECT COUNT(*) FROM handovers").fetchone()[0])
                with self.assertRaises(AnjirError) as caught:
                    refresh.pi_refresh_main(self.conn, {"PI_SESSION_ID": PI_NATIVE,
                                                       "TMUX": "/tmp/tmux-1/default,1,0", "TMUX_PANE": "%1",
                                                       "ANJIR_PI_REFRESH_COMMAND": "/anjir/bin/anjir-pm-pi-r.sh"},
                                            title="refresh", body="State: done", file=None, entry="/repo/anjir.py",
                                            run=fake)
                self.assertEqual(str(caught.exception), "refresh: tmux not found; use anjir wrap and anjir handover")
                self.assertEqual(fake.call_count, 0)
                self.assertEqual(before, (self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0],
                                          self.conn.execute("SELECT COUNT(*) FROM handovers").fetchone()[0]))
        with self.subTest("clause 3: the C4 lineage keeps the literal path"):
            self.assertEqual(handoffs.TMUX_BIN, "/opt/homebrew/bin/tmux")
            self.assertIsNone(handoffs.pane_key("pi", CWD, {}))
        with self.subTest("the literal candidate wins over PATH"):
            isfile, access = self.candidate_files(present=[handoffs.TMUX_BIN, "/from/path/tmux"],
                                                  extra=["/from/path/tmux"])
            with mock.patch.object(refresh.shutil, "which", return_value="/from/path/tmux"), isfile, access:
                self.assertEqual(refresh.resolve_tmux(), handoffs.TMUX_BIN)
        with self.subTest("an absolute PATH result is used when the literal is absent"):
            isfile, access = self.candidate_files(present=["/from/path/tmux"], extra=["/from/path/tmux"])
            with mock.patch.object(refresh.shutil, "which", return_value="/from/path/tmux"), isfile, access:
                self.assertEqual(refresh.resolve_tmux(), "/from/path/tmux")
        with self.subTest("a relative PATH result is skipped"):
            isfile, access = self.candidate_files(present=["/usr/local/bin/tmux"], extra=["bin/tmux"])
            with mock.patch.object(refresh.shutil, "which", return_value="bin/tmux"), isfile, access:
                self.assertEqual(refresh.resolve_tmux(), "/usr/local/bin/tmux")
        with self.subTest("the absolute fallbacks, in order"):
            isfile, access = self.candidate_files(present=["/usr/local/bin/tmux", "/usr/bin/tmux"])
            with mock.patch.object(refresh.shutil, "which", return_value=None), isfile, access:
                self.assertEqual(refresh.resolve_tmux(), "/usr/local/bin/tmux")
            isfile, access = self.candidate_files(present=["/usr/bin/tmux"])
            with mock.patch.object(refresh.shutil, "which", return_value=None), isfile, access:
                self.assertEqual(refresh.resolve_tmux(), "/usr/bin/tmux")
        with self.subTest("a non-executable candidate is skipped"):
            isfile, access = self.candidate_files(present=[handoffs.TMUX_BIN, "/usr/local/bin/tmux"],
                                                  executable=["/usr/local/bin/tmux"])
            with mock.patch.object(refresh.shutil, "which", return_value=None), isfile, access:
                self.assertEqual(refresh.resolve_tmux(), "/usr/local/bin/tmux")
        with self.subTest("a raising lookup returns None, never raises"):
            isfile, access = self.candidate_files()
            with mock.patch.object(refresh.shutil, "which", side_effect=OSError("boom")), isfile, access:
                self.assertIsNone(refresh.resolve_tmux())
        with self.subTest("a raising filesystem probe is skipped, never raises"):
            real_isfile, real_access = os.path.isfile, os.access

            def isfile(path, *args, **kwargs):
                if os.fspath(path) == handoffs.TMUX_BIN:
                    raise OSError("boom")  # the literal's probe fails; the next candidate must still be tried
                if os.fspath(path) == "/usr/local/bin/tmux":
                    return True
                return False if os.fspath(path) in self.CANDIDATES else real_isfile(path, *args, **kwargs)

            def access(path, *args, **kwargs):
                return os.fspath(path) == "/usr/local/bin/tmux"

            with mock.patch.object(refresh.shutil, "which", return_value=None), \
                    mock.patch.object(refresh.os.path, "isfile", side_effect=isfile), \
                    mock.patch.object(refresh.os, "access", side_effect=access):
                self.assertEqual(refresh.resolve_tmux(), "/usr/local/bin/tmux")


PI_NATIVE = "pi-native-1"
PI_MODEL = "kenari/deepseek-v4-1-flash"
PI_CARRIER = "/anjir home/bin/anjir-pm-pi-r-1.sh"  # a carrier path containing a space: quoted in the launch line
PI_SEATS = PM_ROSTER + '[seats.dev]\nnickname = "Dev"\nposition = "Developer"\n'

def expected_launch(seat, path, model, carrier):
    """The exact launch line for SEAT/FILE/MODEL/LAUNCHER, built here so the assertion never reuses the code
    under test (a `_pi_launch_line` mutant must not be able to move both sides)."""
    fileless = not path or path.startswith("handoff:")
    prompt = (f"Run anjir whoami, then run anjir handover accept --seat {seat}, then "
              + (f"continue as {seat} from the handoff it prints." if fileless
                 else f"read {path} and continue as {seat}."))
    return f"{shlex.quote(carrier)} --model {shlex.quote(model)} {shlex.quote(prompt)}"

class FakePi(Fake):
    """support.Fake plus the one Pi facts reader the relay's idle gate uses: `context_facts` answers with the
    configured `(normalized, reason)` for a native id, and `_facts` publishes that same fact as one schema-2
    snapshot (identity/cwd of the session row, `idle` from `busy`, `observed_at` from the configured fact), so
    the ordering subcases drive idle and time from the test while the schema-2 gate itself stays exercised."""

    def __init__(self, facts=None, **kw):
        super().__init__(**kw)
        self.facts = {} if facts is None else facts
        self.raise_alive = False

    def context_facts(self, s):
        return self.facts.get(s["native_id"], (None, "pi facts unreadable"))

    def _facts(self, s):
        normalized, _reason = self.facts.get(s["native_id"], (None, "pi facts unreadable"))
        if normalized is None:
            return None
        provider, _, ident = (normalized.get("model") or "fake/model").partition("/")
        return {"schema": 2, "session_id": s["native_id"], "pid": os.getpid(), "cwd": s["cwd"],
                "model": {"provider": provider, "id": ident},
                "idle": s["native_id"] not in self.busy, "observed_at": normalized.get("observed_at")}

    def is_alive(self, s):
        if self.raise_alive:
            raise RuntimeError("liveness unknown")
        return super().is_alive(s)

class TestPiRefresh(RBase):
    """PI-N1 §5/AC6/AC9 (Task 9): the Python Pi prechecks, the wrap/offer path and the separate detached
    accept-first Pi relay.

    In-process only: a fake tmux `run`, a fake clock and fake Pi adapters (no real tmux, no child process).
    Every fake-run case patches `refresh.resolve_tmux` to the one fixed absolute path `TMUX`, as spec §5
    requires of every refresh test except `TestPiRefreshTmuxResolver.test_pi_refresh_tmux_resolver`.
    """

    def setUp(self):
        super().setUp()
        self.roster(PI_SEATS)
        project = in_project_p()  # §3.4: the fixture project is `p`, as the party-view fixtures pin it
        project.start()
        self.addCleanup(project.stop)
        self.pienv = {"PI_SESSION_ID": PI_NATIVE, "TMUX": "/tmp/tmux-1/default,123,0", "TMUX_PANE": "%1",
                      "ANJIR_PI_REFRESH_COMMAND": PI_CARRIER,
                      "ANJIR_PI_HOME": os.environ["ANJIR_PI_HOME"], "HOME": os.environ["HOME"]}
        self.pi = FakePi(model=PI_MODEL)
        self.ad = {"pi": self.pi, "claude": Fake(), "codex": Fake()}
        self.log = os.path.join(self.tmp.name, "pi-relay.log")
        self.runs, self.run_kwargs, self.keys = [], [], []

    # ---- fixtures -------------------------------------------------------------------------------------
    def register_pi(self, name="pm", native=PI_NATIVE, cwd=CWD, seat=None, facts=True):
        sessions.upsert_session(self.conn, name, "pi", native, None, cwd, None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        if seat:
            with anjir.tx(self.conn):
                occupancy.occupy(self.conn, anjir.get_session(self.conn, name), seat, None, "register")
        if facts:
            self.write_facts(native, cwd=cwd)
        return native

    def write_facts(self, native=PI_NATIVE, *, cwd=CWD, model=PI_MODEL, idle=False, observed_at=TS, **over):
        root = os.path.join(paths.pi_home(), "pi", native)
        os.makedirs(root, exist_ok=True)
        provider, ident = model.split("/", 1)
        doc = {"schema": 2, "session_id": native, "pid": os.getpid(), "cwd": cwd,
               "model": {"provider": provider, "id": ident}, "context": None, "idle": idle, "endpoint": None,
               "observed_at": observed_at}
        doc.update(over)
        with open(os.path.join(root, "facts.json"), "w", encoding="utf-8") as handle:
            json.dump(doc, handle)
        return doc

    @contextlib.contextmanager
    def published_facts(self):
        """The real `adapters.Pi` facts readers on the published `facts.json` of this test's Pi home, so the quit
        gate's schema/identity/pid/cwd/idle/time evidence comes from the adapter and the file, not from
        FakePi's independently assigned flags. All three readers are patched because the split-read shape this
        guards against uses `context_facts` and `is_mid_turn` rather than one `_facts` snapshot."""
        with mock.patch.multiple(self.pi, _facts=adapters.Pi._facts, context_facts=adapters.Pi.context_facts,
                                 is_mid_turn=adapters.Pi.is_mid_turn):
            yield

    def tmux(self, session_env="", global_env="", window=("%7", 0), key_fails=(), show_rc=0, error=None,
             window_error=None, on_key=None):
        """A fake `run`: answers `show-environment`, `new-window` and `send-keys` from the fixtures, records every
        argv in `self.runs` and every send-keys call as `(pane, args)` in `self.keys`."""
        self.runs, self.run_kwargs, self.keys = [], [], []

        def run(argv, **kwargs):
            self.runs.append(argv)
            self.run_kwargs.append(kwargs)
            if error:
                raise error
            if argv[3] == "show-environment":
                return types.SimpleNamespace(returncode=show_rc,
                                             stdout=global_env if "-g" in argv else session_env, stderr="")
            if argv[3] == "new-window":
                if window_error:
                    raise window_error
                return types.SimpleNamespace(returncode=window[1], stdout=window[0], stderr="")
            if argv[3] == "send-keys":
                self.keys.append((argv[5], argv[6:]))
                if on_key:
                    on_key(len(self.keys))
                return types.SimpleNamespace(returncode=1 if len(self.keys) in key_fails else 0,
                                             stdout="", stderr="")
            raise AssertionError(f"unexpected tmux command {argv}")
        return run

    def windows(self):
        return [argv for argv in self.runs if len(argv) > 3 and argv[3] == "new-window"]

    def shows(self):
        return [argv for argv in self.runs if len(argv) > 3 and argv[3] == "show-environment"]

    def assert_tmux_kwargs(self, socket="/tmp/s"):
        """Every tmux call is one bounded, captured, text-mode call on the sender's own socket."""
        self.assertEqual(self.run_kwargs, [{"capture_output": True, "text": True, "timeout": 5}]
                         * len(self.run_kwargs))
        for argv in self.runs:
            self.assertEqual(argv[1:3], ["-S", socket], argv)

    def assert_shown(self, expected):
        """A failure is both logged and shown: the relay's stdout carries the same line."""
        self.assertEqual(self.relay_stdout, expected + "\n")
        self.assertEqual(self.last_text(), expected)

    def pi_call(self, env=None, *, run=None, resolver=TMUX, **kw):
        args = {"title": "pi refresh", "body": "State: done\n", "file": None, "entry": "/repo/anjir.py"}
        args.update(kw)
        with mock.patch.object(refresh, "resolve_tmux", return_value=resolver):
            return refresh.pi_refresh_main(self.conn, self.pienv if env is None else env,
                                           run=run if run is not None else self.tmux(), **args)

    def refuse(self, text, *, env=None, run=None, resolver=TMUX, **kw):
        before = self.state()
        with self.assertRaises(AnjirError) as caught:
            self.pi_call(env=env, run=run, resolver=resolver, **kw)
        message = str(caught.exception)
        self.assertEqual(caught.exception.code, 2, message)
        self.assertEqual(message, text)
        self.assertEqual(self.state(), before)
        self.assertEqual(self.windows() + self.keys, [])
        return caught.exception

    def offer_row(self, oid):
        return self.conn.execute("SELECT * FROM handovers WHERE id=?", (oid,)).fetchone()

    def core_offer(self, seat="pm", *, path=None, native=None):
        """An open offer created by the ordinary core path; the fileless case writes the seat handoff first."""
        native = native or ("pi-dev" if seat == "dev" else PI_NATIVE)
        if path is None:
            handoffs.write_handoff(self.conn, "pi", native, f"{seat}@p", CWD, "refresh", "body")
        return handover.handover_offer_data(self.conn, seat, path, PI_MODEL, "auto", None, None,
                                            {"harness": "pi", "native_id": native})

    def accept(self, seat, native):
        with mock.patch.object(handover, "_send_profile_safely", return_value=None):
            return handover.handover_accept_data(self.conn, seat, {"harness": "pi", "native_id": native},
                                                 adapters=self.ad)

    def relay(self, oid, run, *, ft=None, launch_command=PI_CARRIER, log_path=None):
        """Run the relay with the fixed resolver patch spec §5 requires of every fake-run injection (the relay's
        `_keys` resolves at its own call time)."""
        ft = ft if ft is not None else FakeTime()
        out = io.StringIO()
        with mock.patch.object(refresh, "resolve_tmux", return_value=TMUX), contextlib.redirect_stdout(out):
            rc = refresh.pi_relay_main(self.conn, oid, "%1", "/tmp/s", tmux_bin=TMUX, adapters=self.ad, run=run,
                                       sleep=ft.sleep, clock=ft.clock,
                                       log_path=self.log if log_path is None else log_path,
                                       launch_command=launch_command)
        self.relay_stdout = out.getvalue()
        return rc, ft

    def log_records(self):
        with open(self.log, encoding="utf-8") as handle:
            return [line.split(" ", 2) for line in handle.read().splitlines()]

    def steps(self):
        return [record[1] for record in self.log_records()]

    def last_text(self):
        return self.log_records()[-1][2]

    def last_event(self):
        row = self.conn.execute("SELECT detail FROM events WHERE kind='pi_refresh_relay'"
                                " ORDER BY id DESC LIMIT 1").fetchone()
        detail = json.loads(row[0])
        return detail["step"], detail["result"]

    def reset(self):
        self.conn.execute("UPDATE handovers SET state='cancelled', reason='test reset' WHERE state='open'")
        self.conn.execute("DELETE FROM handover_notices")
        # an accept moved the seat; put the sender back on it for the next subcase
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='test reset' WHERE state='active'")
        if sessions.session_by_native(self.conn, "pi", PI_NATIVE) is None:
            self.register_pi(seat="pm")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "pm"), "project-manager", None, "register")
        self.pi.sent.clear()
        self.pi.dead.clear()
        self.pi.busy = frozenset()
        self.pi.raise_alive = False
        self.pi.facts.clear()
        if os.path.exists(self.log):
            os.remove(self.log)

    def happy_keys(self, native=PI_NATIVE, seat="pm"):
        """The fake `on_key` of a relay run whose successor accepts on the launch line and whose sender exits
        when `/quit` is typed."""
        def on_key(n):
            if n == 1:
                self.accept(seat, "pi-succ")
            if n == 3:
                self.pi.dead.add(native)
        return on_key

    # ---- test_pi_prechecks ----------------------------------------------------------------------------
    def test_pi_prechecks(self):
        keys = seat_sandbox.HARNESS_HOME_ENV["pi"]
        self.assertEqual(keys, ("PI_CODING_AGENT_SESSION_DIR", "PI_CODING_AGENT_DIR", "PI_SESSION_DIR",
                                "PI_CONFIG_DIR", "XDG_CONFIG_HOME"))
        with self.subTest("not registered"):
            self.refuse("pi-refresh: this session is not registered; run anjir register",
                        env={k: v for k, v in self.pienv.items() if k != "PI_SESSION_ID"})
        self.register_pi(seat="pm")
        with self.subTest("a Claude caller is refused"):
            self.register("claude-pm", native="claude-native-1")
            self.refuse("pi-refresh: only Pi sessions can refresh; use anjir wrap and anjir handover",
                        env={"CLAUDE_CODE_SESSION_ID": "claude-native-1", "TMUX": "/tmp/t", "TMUX_PANE": "%1"})
        with self.subTest("no held seat"):
            self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='test' WHERE seat='project-manager'")
            self.refuse("pi-refresh: session pm holds no seat; use anjir wrap and anjir handover")
            self.conn.execute("UPDATE occupancies SET state='active', ended_reason=NULL WHERE seat='project-manager'")
        with self.subTest("a seat outside the effective configuration refuses"):
            self.conn.execute("INSERT INTO occupancies(id, seat, project_id, harness, native_id, state, started_at,"
                              " started_by) VALUES('o-ghost','ghost','p','pi',?,'active',?, 'test')",
                              (PI_NATIVE, time.time() + 1000))  # newest, so the view reports seat `ghost`
            self.refuse("pi-refresh: session pm holds no seat; use anjir wrap and anjir handover")
            self.conn.execute("DELETE FROM occupancies WHERE id='o-ghost'")
        with self.subTest("the seat check reads the caller project's effective configuration"):
            # the precheck's own read is the FIRST effective() call and names the caller project, not None
            real_effective, calls = refresh.config.effective, []
            def effective(conn, project_id=None):
                calls.append(project_id)
                return real_effective(conn, project_id)
            before = self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0]
            with mock.patch.object(refresh.config, "effective", side_effect=effective):
                rc, lines = self.pi_call()
            self.assertEqual(rc, 0, lines)
            self.assertEqual(calls[0], "p")
            self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0], before + 1)
            self.reset_offers()
        with self.subTest("an open offer refuses"):
            self.conn.execute("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file, model,"
                              " permission_mode, created_at, updated_at) VALUES('h-open','project-manager@p','pm','pi',?,"
                              "'handoff:w-0',NULL,'auto',1,1)", (PI_NATIVE,))
            self.refuse("pi-refresh: seat project-manager@p already has an open offer (anjir handover cancel --seat project-manager@p); "
                        "use anjir wrap and anjir handover")
            self.reset_offers()
        with self.subTest("outside tmux"):
            for missing in ("TMUX", "TMUX_PANE"):
                self.refuse("refresh: not inside tmux; use anjir wrap and anjir handover",
                            env={k: v for k, v in self.pienv.items() if k != missing})
        with self.subTest("no tmux resolves"):
            self.refuse("refresh: tmux not found; use anjir wrap and anjir handover", resolver=None)
        for key in keys:
            message = (f"refresh: {key} is set in the tmux environment; unset it in this session and with "
                       "tmux set-environment -g -u, then use anjir wrap and anjir handover")
            with self.subTest("the session environment sets the key", key=key):
                self.refuse(message, run=self.tmux(session_env=f"{key}=value\n"))
            with self.subTest("an empty session value still counts as set", key=key):
                self.refuse(message, run=self.tmux(session_env=f"{key}=\n"))
            with self.subTest("the global environment sets the key", key=key):
                self.refuse(message, run=self.tmux(global_env=f"{key}=value\n"))
            with self.subTest("a session -KEY with no global key proceeds", key=key):
                self.reset_offers()
                rc, lines = self.pi_call(run=self.tmux(session_env=f"-{key}\n", global_env="HOME=/h\n"))
                self.assertEqual(rc, 0, lines)
                self.assertEqual(len(self.windows()), 1)
                self.reset_offers()
            with self.subTest("a session -KEY does not override a global key", key=key):
                self.refuse(message, run=self.tmux(session_env=f"-{key}\n", global_env=f"{key}=value\n"))
        with self.subTest("the pm reads are one session and one global show-environment on the sender socket"):
            self.reset_offers()
            rc, lines = self.pi_call(run=self.tmux())
            self.assertEqual(rc, 0, lines)
            self.assertEqual(self.shows(), [[TMUX, "-S", "/tmp/tmux-1/default", "show-environment", "-t", "%1"],
                                            [TMUX, "-S", "/tmp/tmux-1/default", "show-environment", "-g"]])
            self.assert_tmux_kwargs("/tmp/tmux-1/default")
            self.reset_offers()
        with self.subTest("a failed show-environment refuses before any write"):
            self.refuse("refresh: cannot read the tmux environment (tmux exit 1); use anjir wrap and anjir "
                        "handover", run=self.tmux(show_rc=1))
            self.refuse("refresh: cannot read the tmux environment (boom); use anjir wrap and anjir handover",
                        run=self.tmux(error=OSError("boom")))
        with self.subTest("the pm carrier is required"):
            for carrier in (None, ""):
                env = {k: v for k, v in self.pienv.items() if k != "ANJIR_PI_REFRESH_COMMAND"}
                if carrier is not None:
                    env["ANJIR_PI_REFRESH_COMMAND"] = carrier
                self.refuse("refresh: the pm seat has no ANJIR_PI_REFRESH_COMMAND carrier; use anjir wrap and "
                            "anjir handover", env=env)
        with self.subTest("the current model is required"):
            os.remove(os.path.join(paths.pi_home(), "pi", PI_NATIVE, "facts.json"))
            self.refuse("refresh: current model unknown; use anjir wrap and anjir handover")
            self.write_facts()
        with self.subTest("title and body are required without a file"):
            self.refuse("wrap: title must be one line of 1-80 characters", title=None)
            self.refuse("wrap: title must be one line of 1-80 characters", title="")
            self.refuse("wrap: body must be 1-8000 characters (got 0)", body="  \n")
        with self.subTest("a non-pm seat needs no carrier but still needs the current model"):
            self.register_pi("dev", native="pi-dev", seat="dev")
            env = {k: v for k, v in self.pienv.items() if k != "ANJIR_PI_REFRESH_COMMAND"}
            env["PI_SESSION_ID"] = "pi-dev"
            rc, lines = self.pi_call(env=env)
            self.assertEqual(rc, 0, lines)
            self.assertEqual(self.conn.execute("SELECT seat FROM handovers WHERE state='open'").fetchone()[0],
                             "code-writer@p")
            self.assertEqual(self.windows()[0][-2:], ["--launch-command", "pi"])
            self.assertEqual(self.shows(), [])

    # ---- merge review finding 1: a stored legacy seat spelling ----------------------------------------
    def test_pi_refresh_accepts_a_stored_legacy_seat_spelling(self):
        """ROSTER never rewrites stored occupancy spellings: a Pi session whose active row still says `pm` or
        `dev` refreshes exactly like the canonical spelling and prints no rename notice."""
        for legacy, canonical, native in (("pm", "project-manager", PI_NATIVE), ("dev", "code-writer", "pi-dev")):
            with self.subTest(legacy=legacy):
                self.reset_offers()
                self.register_pi(legacy, native=native, seat=canonical)
                self.conn.execute("UPDATE occupancies SET seat=? WHERE state='active' AND native_id=?",
                                  (legacy, native))
                self.assertEqual(sessions._caller_row(self.conn, {"PI_SESSION_ID": native})["seat"], legacy)
                env = dict(self.pienv, PI_SESSION_ID=native)
                if legacy != "pm":
                    env.pop("ANJIR_PI_REFRESH_COMMAND")
                err = io.StringIO()
                with contextlib.redirect_stderr(err):
                    rc, lines = self.pi_call(env=env)
                self.assertEqual(rc, 0, lines)
                self.assertNotIn("is renamed", err.getvalue())
                self.assertEqual(err.getvalue(), "")
                # the offer keeps the holder's own party key (a stored spelling); it still means the canonical seat
                stored = self.conn.execute("SELECT seat FROM handovers WHERE state='open'").fetchone()[0]
                self.assertEqual(seat_names.canonical_address(stored), f"{canonical}@p")
                self.assertEqual(lines[1].split(" for seat ")[1].split(":")[0], canonical)
                self.assertEqual(len(self.windows()), 1)
                # the line typed into the successor (and the recovery line) names the canonical seat only
                row = self.conn.execute("SELECT * FROM handovers WHERE state='open'").fetchone()
                launch = refresh._pi_launch_line(row, "pi")
                self.assertIn(f"--seat {canonical},", launch)
                self.assertIn(f"continue as {canonical} ", launch)
                self.assertNotIn(f"--seat {legacy},", launch)
                self.reset_offers()

    # ---- test_pi_offer_and_start ----------------------------------------------------------------------
    def test_pi_offer_and_start(self):
        self.register_pi(seat="pm")
        self.conn.execute("UPDATE sessions SET last_model='launched-model' WHERE name='pm'")
        run = self.tmux()
        rc, lines = self.pi_call(run=run)
        self.assertEqual(rc, 0, lines)
        self.assert_tmux_kwargs("/tmp/tmux-1/default")
        handoff = self.conn.execute("SELECT * FROM handoffs WHERE state='open'").fetchone()
        self.assertEqual((handoff["key"], handoff["title"], handoff["body"], handoff["author_harness"],
                          handoff["author_native"], handoff["cwd"]),
                         ("seat:project-manager@p", "pi refresh", "State: done", "pi", PI_NATIVE, os.getcwd()))
        offer = self.conn.execute("SELECT * FROM handovers WHERE state='open'").fetchone()
        self.assertEqual((offer["seat"], offer["state"], offer["model"], offer["permission_mode"], offer["file"],
                          offer["from_harness"], offer["from_native"]),
                         ("project-manager@p", "open", PI_MODEL, "auto", f"handoff:{handoff['id']}", "pi", PI_NATIVE))
        self.assertEqual(self.conn.execute("SELECT seat FROM occupancies WHERE state='active'").fetchone()[0], "project-manager")
        self.assertEqual(lines[:2], [f"handoff {handoff['id']} saved for seat project-manager",
                                     f"offer {offer['id']} for seat project-manager: open until accepted (model {PI_MODEL})"])
        log_path = os.path.join(self.tmp.name, "pi-relay-" + offer["id"] + ".log")
        self.assertEqual(lines[2], f"relay started in tmux window pi-relay; log: {log_path}")
        self.assertEqual(lines[3], "the relay starts the successor and quits this session only after the seat is "
                                   "accepted and this session is idle")
        launch = expected_launch("project-manager", offer["file"], PI_MODEL, PI_CARRIER)
        self.assertTrue(launch.startswith(shlex.quote(PI_CARRIER)), launch)
        self.assertIn("accept --seat project-manager, then continue as project-manager from the handoff it prints.", launch)
        self.assertNotIn("--permission-mode", launch)
        self.assertEqual(self.windows(), [[TMUX, "-S", "/tmp/tmux-1/default", "new-window", "-d", "-n", "pi-relay",
                                           "-c", CWD, "-e", f"ANJIR_DB={self.db}",
                                           "-e", f"ANJIR_PI_HOME={os.path.abspath(paths.pi_home())}",
                                           sys.executable, "/repo/anjir.py", "pi-refresh-relay",
                                           "--offer", offer["id"], "--pane", "%1", "--tmux-socket",
                                           "/tmp/tmux-1/default", "--tmux-bin", TMUX,
                                           "--launch-command", PI_CARRIER]])
        started = [json.loads(e[0]) for e in self.conn.execute(
            "SELECT detail FROM events WHERE kind='refresh_started'")]
        self.assertEqual(started, [{"seat": "project-manager", "handoff": handoff["id"], "offer": offer["id"],
                                    "model": PI_MODEL, "harness": "pi"}])
        with self.subTest("the facts home is the sender env's, made absolute"):
            self.reset_offers()
            home = os.path.join(self.tmp.name, "sender-pi-home")
            rc, lines = self.pi_call(env={**self.pienv, "ANJIR_PI_HOME": home})
            self.assertEqual(rc, 0, lines)
            self.assertIn(f"ANJIR_PI_HOME={home}", self.windows()[0])
            self.reset_offers()
            rc, lines = self.pi_call(env={**self.pienv, "ANJIR_PI_HOME": "relative-facts"})
            self.assertEqual(rc, 0, lines)
            self.assertIn(f"ANJIR_PI_HOME={os.path.abspath(os.path.join(CWD, 'relative-facts'))}",
                          self.windows()[0])
        with self.subTest("pi-refresh argv"):
            with mock.patch.object(refresh, "pi_refresh_main", return_value=(0, ["stub"])) as stub:
                self.assertEqual(self.cli("pi-refresh", "--title", "T", "--body", "B"), (0, "stub\n", ""))
            self.assertEqual((stub.call_args.kwargs["title"], stub.call_args.kwargs["body"],
                              stub.call_args.kwargs["file"]), ("T", "B", None))
            self.assertEqual(stub.call_args.kwargs["entry"], os.path.abspath(anjir.__file__))
            self.assertIs(stub.call_args.args[1], os.environ)
            with mock.patch.object(refresh, "pi_refresh_main", return_value=(0, ["stub"])) as stub:
                self.assertEqual(self.cli("pi-refresh", "--file", "/tmp/handoff.md"), (0, "stub\n", ""))
            self.assertEqual((stub.call_args.kwargs["title"], stub.call_args.kwargs["body"],
                              stub.call_args.kwargs["file"]), (None, None, "/tmp/handoff.md"))
        with self.subTest("the emitted pi-refresh-relay argv parses and dispatches"):
            tail = self.windows()[0][self.windows()[0].index("/repo/anjir.py") + 1:]
            self.assertEqual(tail[0], "pi-refresh-relay")
            with mock.patch.object(refresh, "pi_relay_main", return_value=0) as stub:
                self.assertEqual(self.cli(*tail), (0, "", ""))
            self.assertEqual(stub.call_args.args[1:4],
                             (tail[tail.index("--offer") + 1], "%1", "/tmp/tmux-1/default"))
            self.assertEqual(stub.call_args.kwargs, {"tmux_bin": TMUX, "launch_command": PI_CARRIER})
        with self.subTest("a specified file skips the wrap"):
            self.reset_offers()
            before = self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0]
            path = os.path.join(self.tmp.name, "handoff.md")
            with open(path, "w", encoding="utf-8") as handle:
                handle.write("notes\n")
            rc, lines = self.pi_call(file=path)
            self.assertEqual(rc, 0, lines)
            self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0], before)
            offer = self.conn.execute("SELECT * FROM handovers WHERE state='open'").fetchone()
            self.assertEqual(offer["file"], os.path.abspath(path))
            self.reset_offers()
            rc, lines = self.pi_call(file=path, title=None, body=None)  # no content refusal for a named file
            self.assertEqual(rc, 0, lines)
            second = self.conn.execute("SELECT id, file FROM handovers WHERE state='open'").fetchone()
            self.assertEqual(second["file"], os.path.abspath(path))
            self.assertEqual(lines[0], f"offer {second['id']} for seat project-manager: open until accepted (model {PI_MODEL})")
        for label, extra in (("set", {"CLAUDE_HOME": "/claude/home"}), ("unset", {})):
            with self.subTest(f"the Pi relay never forwards CLAUDE_HOME ({label})"):
                self.reset_offers()
                rc, lines = self.pi_call(env={**self.pienv, **extra})
                self.assertEqual(rc, 0, lines)
                self.assertFalse([element for element in self.windows()[0] if element.startswith("CLAUDE_HOME=")],
                                 self.windows()[0])
        with self.subTest("the Pi starter never calls paths.integration"):
            self.reset_offers()
            with mock.patch.object(refresh.paths, "integration", side_effect=AnjirError("boom")) as integ:
                rc, lines = self.pi_call()
            self.assertEqual(rc, 0, lines)
            self.assertEqual(integ.call_count, 0)
            self.assertEqual(len(self.windows()), 1)
        with self.subTest("the conditional non-pm agent dir"):
            self.register_pi("dev", native="pi-dev", seat="dev")
            env = {k: v for k, v in self.pienv.items() if k != "ANJIR_PI_REFRESH_COMMAND"}
            env.update({"PI_SESSION_ID": "pi-dev", "PI_CODING_AGENT_DIR": "/pi/agent"})
            self.reset_offers()
            rc, lines = self.pi_call(env=env)
            self.assertEqual(rc, 0, lines)
            self.assertIn("PI_CODING_AGENT_DIR=/pi/agent", self.windows()[0])
            self.reset_offers()
            env.pop("PI_CODING_AGENT_DIR")
            rc, lines = self.pi_call(env=env)
            self.assertEqual(rc, 0, lines)
            self.assertFalse([element for element in self.windows()[0] if element.startswith("PI_CODING_AGENT_DIR=")])
            self.reset_offers()
            rc, lines = self.pi_call(env={**self.pienv, "PI_CODING_AGENT_DIR": "/pi/agent"})
            self.assertEqual(rc, 0, lines)
            self.assertFalse([element for element in self.windows()[0] if element.startswith("PI_CODING_AGENT_DIR=")])

    # ---- test_pi_relay_order --------------------------------------------------------------------------
    def test_pi_relay_order(self):
        self.register_pi(seat="pm")
        self.register_pi("succ", native="pi-succ", seat=None)
        later = (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(seconds=60)).isoformat()
        old = (datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(seconds=60)).isoformat()
        self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
        with self.subTest("a pm fileless offer: window, launch, accept, notice, idle, /quit, gone"):
            offer = self.core_offer("project-manager")
            launch = expected_launch("project-manager", self.offer_row(offer["id"])["file"], PI_MODEL, PI_CARRIER)
            self.assertTrue(launch.startswith(shlex.quote(PI_CARRIER)), launch)
            self.assertIn("--model " + PI_MODEL, launch)
            self.assertIn("accept --seat project-manager, then continue as project-manager from the handoff it prints.", launch)
            ft = FakeTime(lambda n: n == 2 and self.accept("project-manager", "pi-succ"))
            rc, ft = self.relay(offer["id"], self.tmux(on_key=lambda n: n == 3 and self.pi.dead.add(PI_NATIVE)),
                                ft=ft)
            self.assertEqual(rc, 0)
            self.assertEqual(len(ft.sleeps), 2)  # the accept gate waited for the commit, it was not skipped
            self.assert_tmux_kwargs()
            self.assertEqual(self.windows(), [[TMUX, "-S", "/tmp/s", "new-window", "-P", "-F", "#{pane_id}",
                                               "-c", CWD, "-e", f"ANJIR_DB={self.db}",
                                               "-e", f"ANJIR_PI_HOME={os.path.abspath(paths.pi_home())}"]])
            self.assertEqual(self.keys, [("%7", ["-l", launch]), ("%7", ["Enter"]),
                                         ("%1", ["-l", "/quit"]), ("%1", ["Enter"])])
            records = self.log_records()
            self.assertEqual([record[1] for record in records],
                             ["start", "offer", "window", "launch", "accept", "notice", "idle", "quit", "gone"])
            self.assertTrue(all(re.fullmatch(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ", record[0]) for record in records),
                            records)
            now = datetime.datetime.now(datetime.timezone.utc)
            for record in records:  # the stamp is UTC, not the host's local time
                stamp = datetime.datetime.strptime(record[0], "%Y-%m-%dT%H:%M:%SZ").replace(
                    tzinfo=datetime.timezone.utc)
                self.assertLess(abs((now - stamp).total_seconds()), 300, record[0])
            self.assertEqual([record[2] for record in records[:4]] + [record[2] for record in records[6:]],
                             [f"relay for offer {offer['id']} on pane %1",
                              f"offer {offer['id']} open; sender project-manager@p; launch: {launch}",
                              f"receiver window opened in {CWD} on pane %7",
                              "successor launch typed in pane %7",
                              "sender published idle after the accepted notice",
                              "/quit sent to the sender pane", "sender gone"])
            self.assertRegex(records[5][2], r"^accepted notice outcome recorded at \d+\.\d{3}$")
            self.assertEqual(records[4][2], "handover accepted by pi-succ")
            events = [json.loads(e[0]) for e in self.conn.execute(
                "SELECT detail FROM events WHERE kind='pi_refresh_relay' ORDER BY id")]
            self.assertEqual([(e["offer"], e["step"], e["result"]) for e in events],
                             [(offer["id"], step, "ok") for step in records and [r[1] for r in records]])
            row = self.offer_row(offer["id"])
            self.assertEqual((row["state"], row["accepted_by"]), ("accepted", "pi-succ"))
            active = self.conn.execute("SELECT seat, native_id FROM occupancies WHERE state='active'").fetchall()
            self.assertEqual([tuple(a) for a in active], [("project-manager", "pi-succ")])
            sent = [t for n, t in self.pi.sent if n == PI_NATIVE]
            self.assertTrue(sent and sent[-1].endswith(
                "handover of project-manager accepted by pi-succ; you no longer hold project-manager." + handover.HANDOVER_TAIL), sent)
            self.assertFalse([json.loads(e[0]) for e in self.conn.execute(
                "SELECT detail FROM events WHERE kind='handover_notice'") if json.loads(e[0])["condition"] == "sender_dead"])
            self.assertEqual(self.conn.execute(
                "SELECT COUNT(*) FROM events WHERE kind='handover_unowned'").fetchone()[0], 0)
        with self.subTest("the relay's default log is beside the ledger"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            default_log = os.path.join(self.tmp.name, f"pi-relay-{offer['id']}.log")
            ft = FakeTime()
            with mock.patch.object(refresh, "resolve_tmux", return_value=TMUX):
                rc = refresh.pi_relay_main(self.conn, offer["id"], "%1", "/tmp/s", tmux_bin=TMUX, adapters=self.ad,
                                           run=self.tmux(on_key=self.happy_keys()), sleep=ft.sleep,
                                           clock=ft.clock, launch_command=PI_CARRIER)
            self.assertEqual(rc, 0)
            self.assertTrue(os.path.exists(default_log))
            with open(default_log, encoding="utf-8") as handle:
                self.assertEqual([line.split(" ", 2)[1] for line in handle.read().splitlines()][-1], "gone")
        with self.subTest("an idle fact older than the notice outcome cannot quit; a newer one can"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": old}, None)
            offer = self.core_offer("project-manager")
            ft = FakeTime(lambda n: n == 5 and self.pi.facts.__setitem__(
                PI_NATIVE, ({"model": PI_MODEL, "context": None, "observed_at": later}, None)))
            rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()), ft=ft)
            self.assertEqual(rc, 0)
            self.assertEqual(len(ft.sleeps), 5)  # five idle polls saw the stale fact: no /quit before the new one
            self.assertEqual([k for k in self.keys if k[1] == ["-l", "/quit"]], [("%1", ["-l", "/quit"])])
        with self.subTest("a busy sender then a newer idle fact permits quit"):
            self.reset()
            self.pi.busy = frozenset({PI_NATIVE})
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            ft = FakeTime(lambda n: n == 2 and setattr(self.pi, "busy", frozenset()))
            rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()), ft=ft)
            self.assertEqual(rc, 0)
            self.assertEqual(len(ft.sleeps), 2)
            self.assertIn(("%1", ["-l", "/quit"]), self.keys)
        with self.subTest("a schema-1 idle fact with a newer time cannot quit"):
            self.reset()
            # the reviewer's shape: a valid session id and live pid, schema 1's shipped string model, idle true
            # and a newer time, but no schema-2 fact, so the required idle observation was never published
            self.write_facts(schema=1, idle=True, observed_at=later)
            path = os.path.join(paths.pi_home(), "pi", PI_NATIVE, "facts.json")
            with open(path, encoding="utf-8") as handle:
                doc = json.load(handle)
            doc["model"] = PI_MODEL
            with open(path, "w", encoding="utf-8") as handle:
                json.dump(doc, handle)
            offer = self.core_offer("project-manager")
            with self.published_facts():
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
            self.assertEqual(self.last_text(),
                             f"sender not idle after 120 s; /quit not sent; offer {offer['id']} stays accepted")
            self.assertEqual(self.last_event(), ("idle", "failed"))
        dead = None
        for candidate in range(900000, 900400):
            try:
                os.kill(candidate, 0)
            except ProcessLookupError:
                dead = candidate
                break
            except OSError:  # a foreign process holds the slot; try the next candidate
                continue
        self.assertIsNotNone(dead)
        for label, over in (("a wrong session id", {"session_id": "pi-other"}),
                            ("a dead pid", {"pid": dead}),
                            ("a zero pid", {"pid": 0}),
                            ("a malformed pid", {"pid": "1"}),
                            ("a wrong cwd", {"cwd": os.path.join(CWD, "elsewhere")}),
                            ("a non-string cwd", {"cwd": None})):
            with self.subTest(f"schema 2 with {label} cannot quit"):
                self.reset()
                self.write_facts(idle=True, observed_at=later, **over)
                offer = self.core_offer("project-manager")
                with self.published_facts():
                    rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
                self.assertEqual(rc, 1)
                self.assertEqual(ft.now, 120)
                self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
                self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
                self.assertEqual(self.last_event(), ("idle", "failed"))
        with self.subTest("a live pid 1 fact permits quit"):
            self.reset()
            self.write_facts(pid=1, idle=True, observed_at=later)
            offer = self.core_offer("project-manager")
            with self.published_facts():
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 0)
            self.assertIn(("%1", ["-l", "/quit"]), self.keys)
        with self.subTest("a valid schema-2 idle fact permits quit"):
            self.reset()
            self.write_facts(idle=True, observed_at=later)
            offer = self.core_offer("project-manager")
            with self.published_facts():
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 0)
            self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
            self.assertIn(("%1", ["-l", "/quit"]), self.keys)
        with self.subTest("idle and time from different snapshots cannot satisfy the gate"):
            self.reset()
            # the two adjacent snapshots each carry one half of the evidence; a split read (a time from one
            # snapshot, idle from another) would accept them, one snapshot never can
            snapshots = itertools.cycle([
                {"schema": 2, "session_id": PI_NATIVE, "pid": os.getpid(), "cwd": CWD, "idle": False,
                 "observed_at": later},
                {"schema": 2, "session_id": PI_NATIVE, "pid": os.getpid(), "cwd": CWD, "idle": True,
                 "observed_at": old}])
            offer = self.core_offer("project-manager")
            with mock.patch.object(self.pi, "_facts", lambda s: next(snapshots)), \
                    mock.patch.object(self.pi, "context_facts", lambda s: ({"observed_at": later}, None)), \
                    mock.patch.object(self.pi, "is_mid_turn", lambda s: False):
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
            self.assertEqual(self.last_event(), ("idle", "failed"))
        with self.subTest("unreadable facts wait to the idle timeout"):
            self.reset()
            offer = self.core_offer("project-manager")
            self.pi.facts.pop(PI_NATIVE, None)
            rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
        future = datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(seconds=60)
        for label, observed in (("missing", None), ("invalid", "not-a-time"), ("non-newer", old),
                                ("lowercase-z", future.strftime("%Y-%m-%dT%H:%M:%Sz"))):
            with self.subTest(f"a {label} observed_at waits to the idle timeout"):
                self.reset()
                self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": observed}, None)
                offer = self.core_offer("project-manager")
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
                self.assertEqual(rc, 1)
                self.assertEqual(ft.now, 120)
                self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
                self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
                self.assertEqual(self.steps()[-1], "idle")
                self.assertEqual(self.last_text(),
                                 f"sender not idle after 120 s; /quit not sent; offer {offer['id']} stays accepted")
                self.assertEqual(self.last_event(), ("idle", "failed"))
                self.assertEqual(self.pi.dead, set())
        with self.subTest("an offset-carrying observed_at keeps its instant"):
            self.reset()
            offer = self.core_offer("project-manager")
            self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                              " VALUES(?, 'accepted', 'project-manager@p', 'sent', ?)", (offer["id"], 1.0))
            self.conn.execute("INSERT INTO events(at, kind, detail) VALUES(?, 'handover_notice', ?)",
                              (1000.0, json.dumps({"offer": offer["id"], "condition": "accepted", "ok": True})))
            # instant 500 s (< the 1000 s outcome), but 02:08:20 on the +02:00 wall clock: reading the wall
            # clock as UTC would make it 7700 s and permit /quit
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None,
                                         "observed_at": "1970-01-01T02:08:20+02:00"}, None)
            def accept_now(n):
                if n == 1:
                    with mock.patch.object(handover, "_handover_notice", return_value=False):
                        self.accept("project-manager", "pi-succ")
            rc, ft = self.relay(offer["id"], self.tmux(on_key=accept_now))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
        with self.subTest("an observed_at equal to the notice outcome is not later"):
            self.reset()
            offer = self.core_offer("project-manager")
            # a controlled post-delivery outcome time, so the fact's observed_at is exactly equal to it
            self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                              " VALUES(?, 'accepted', 'project-manager@p', 'sent', ?)", (offer["id"], 1.0))
            self.conn.execute("INSERT INTO events(at, kind, detail) VALUES(?, 'handover_notice', ?)",
                              (1000.0, json.dumps({"offer": offer["id"], "condition": "accepted", "ok": True})))
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None,
                                         "observed_at": "1970-01-01T00:16:40+00:00"}, None)
            def accept_now(n):
                if n == 1:
                    with mock.patch.object(handover, "_handover_notice", return_value=False):
                        self.accept("project-manager", "pi-succ")
            rc, ft = self.relay(offer["id"], self.tmux(on_key=accept_now))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
        for label, stamp in (("a Z-suffixed", (datetime.datetime.now(datetime.timezone.utc)
                                               + datetime.timedelta(seconds=60)).strftime("%Y-%m-%dT%H:%M:%SZ")),
                             ("a naive", (datetime.datetime.now(datetime.timezone.utc)
                                          + datetime.timedelta(seconds=60)).replace(tzinfo=None).isoformat())):
            with self.subTest(f"{label} observed_at is parsed and permits quit"):
                self.reset()
                self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": stamp}, None)
                offer = self.core_offer("project-manager")
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
                self.assertEqual(rc, 0)
                self.assertIn(("%1", ["-l", "/quit"]), self.keys)
        with self.subTest("a claimed accepted-notice row is pending, not an outcome"):
            self.reset()
            offer = self.core_offer("project-manager")
            self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                              " VALUES(?, 'accepted', 'project-manager@p', 'claimed', ?)", (offer["id"], 1.0))
            db.event(self.conn, "handover_notice", offer=offer["id"], condition="accepted",
                     recipient="project-manager@p", ok=True)
            self.assertIsNone(refresh._pi_notice_outcome(self.conn, offer["id"]))
            self.conn.execute("UPDATE handover_notices SET state='sent' WHERE offer_id=?", (offer["id"],))
            self.assertIsNotNone(refresh._pi_notice_outcome(self.conn, offer["id"]))
        with self.subTest("an unrelated or malformed event before ours does not stop the search"):
            self.reset()
            db.event(self.conn, "handover_notice", offer="h-other", condition="accepted", ok=True)
            self.conn.execute("INSERT INTO events(at, kind, detail) VALUES(?, 'handover_notice', 'not json')",
                              (2.0,))
            offer = self.core_offer("project-manager")
            db.event(self.conn, "handover_notice", offer=offer["id"], condition="accepted", ok=True)
            self.assertIsNotNone(refresh._pi_notice_outcome(self.conn, offer["id"]))  # no notice row: a failed
            self.assertIsNone(refresh._pi_notice_outcome(self.conn, "h-absent"))     # delivery is an outcome
        with self.subTest("a file offer names the offered absolute path"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            path = os.path.join(self.tmp.name, "handoff.md")
            with open(path, "w", encoding="utf-8") as handle:
                handle.write("notes\n")
            offer = self.core_offer("project-manager", path=path)
            launch = expected_launch("project-manager", os.path.abspath(path), PI_MODEL, PI_CARRIER)
            self.assertIn(f"read {os.path.abspath(path)} and continue as project-manager.", launch)
            rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 0)
            self.assertEqual(self.keys[0], ("%7", ["-l", launch]))
        with self.subTest("an absent --launch-command means the plain pi launcher"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            launch = expected_launch("project-manager", self.offer_row(offer["id"])["file"], PI_MODEL, "pi")
            rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()), launch_command=None)
            self.assertEqual(rc, 0)
            self.assertEqual(self.keys[0], ("%7", ["-l", launch]))
        with self.subTest("the relay resolves a relative ANJIR_PI_HOME against the sender cwd"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            with mock.patch.dict(os.environ, {"ANJIR_PI_HOME": "rel-facts"}):
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 0)
            self.assertIn(f"ANJIR_PI_HOME={os.path.abspath(os.path.join(CWD, 'rel-facts'))}", self.windows()[0])
        with self.subTest("a pm relay never forwards an inherited agent dir"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            with mock.patch.dict(os.environ, {"PI_CODING_AGENT_DIR": "/pi/agent"}):
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 0)
            self.assertFalse([element for element in self.windows()[0]
                              if element.startswith("PI_CODING_AGENT_DIR=")])
        with self.subTest("a non-pm relay forwards the sender's agent dir, and only a non-pm one"):
            self.reset()
            self.register_pi("dev", native="pi-dev", seat="dev")
            self.pi.facts["pi-dev"] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("dev")
            with mock.patch.dict(os.environ, {"PI_CODING_AGENT_DIR": "/pi/agent"}):
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys(native="pi-dev", seat="dev")),
                                    launch_command="pi")
            self.assertEqual(rc, 0)
            self.assertEqual(self.windows()[0][-8:], ["-c", CWD, "-e", f"ANJIR_DB={self.db}", "-e",
                                                      f"ANJIR_PI_HOME={os.path.abspath(paths.pi_home())}",
                                                      "-e", "PI_CODING_AGENT_DIR=/pi/agent"])
            self.reset()
            self.register_pi(seat="pm")
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            with mock.patch.dict(os.environ, {"PI_CODING_AGENT_DIR": "/pi/agent"}):
                rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 0)
            self.assertFalse([element for element in self.windows()[0]
                              if element.startswith("PI_CODING_AGENT_DIR=")])
        with self.subTest("a non-pm seat: plain pi, its own seat id in the prompt"):
            self.reset()
            self.register_pi("dev", native="pi-dev", seat="dev")
            self.pi.facts["pi-dev"] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("dev")
            launch = expected_launch("code-writer", self.offer_row(offer["id"])["file"], PI_MODEL, "pi")
            self.assertTrue(launch.startswith("pi --model " + PI_MODEL + " "), launch)
            self.assertIn("accept --seat code-writer, then continue as code-writer from the handoff it prints.", launch)
            rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys(native="pi-dev", seat="dev")),
                                launch_command="pi")
            self.assertEqual(rc, 0)
            self.assertEqual(self.keys[0], ("%7", ["-l", launch]))
            self.assertEqual(self.conn.execute("SELECT native_id FROM occupancies WHERE state='active'"
                                               " AND seat='code-writer'").fetchone()[0], "pi-succ")
            self.assertFalse([element for element in self.windows()[0]
                              if element.startswith("PI_CODING_AGENT_DIR=")])

    # ---- test_pi_relay_failures -----------------------------------------------------------------------
    def test_pi_relay_failures(self):
        self.register_pi(seat="pm")
        self.register_pi("succ", native="pi-succ", seat=None)
        later = (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(seconds=60)).isoformat()
        old = (datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(seconds=60)).isoformat()
        self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
        with self.subTest("a starter failure leaves the offer open and prints the carrier line"):
            rc, lines = self.pi_call(run=self.tmux(window=("%7", 1)))
            self.assertEqual(rc, 1, lines)
            row = self.conn.execute("SELECT * FROM handovers WHERE state='open'").fetchone()
            self.assertIsNotNone(row)
            self.assertEqual(self.pi.dead, set())
            launch = expected_launch("project-manager", row["file"], PI_MODEL, PI_CARRIER)
            self.assertEqual(lines, [f"refresh: relay window did not start (tmux exit 1); offer {row['id']} stays "
                                     "open; start it by hand in a new window of this tmux session:",
                                     launch,
                                     "or cancel it while this session lives: anjir handover cancel --seat project-manager"])
        with self.subTest("a starter failure that raises prints the same recovery block"):
            self.reset_offers()
            rc, lines = self.pi_call(run=self.tmux(window_error=OSError("boom")))
            self.assertEqual(rc, 1, lines)
            row = self.conn.execute("SELECT * FROM handovers WHERE state='open'").fetchone()
            self.assertTrue(lines[0].startswith("refresh: relay window did not start (OSError: boom); offer "),
                            lines[0])
            self.assertEqual(lines[1], expected_launch("project-manager", row["file"], PI_MODEL, PI_CARRIER))
        with self.subTest("a non-open offer does nothing"):
            self.reset()
            offer = self.core_offer("project-manager")
            self.reset_offers()
            rc, ft = self.relay(offer["id"], self.tmux())
            self.assertEqual(rc, 1)
            self.assertEqual(self.last_text(), f"offer {offer['id']} is cancelled; nothing to do")
            self.assertEqual(self.last_event(), ("offer", "failed"))
        with self.subTest("an offer that is gone before the relay starts is reported as missing"):
            self.reset()
            offer = self.core_offer("project-manager")
            self.conn.execute("DELETE FROM handovers WHERE id=?", (offer["id"],))
            rc, ft = self.relay(offer["id"], self.tmux())
            self.assertEqual(rc, 1)
            self.assertEqual(self.last_text(), f"offer {offer['id']} is missing; nothing to do")
            self.assertEqual(self.last_event(), ("offer", "failed"))
        with self.subTest("a missing sender leaves the offer open"):
            self.reset()
            offer = self.core_offer("project-manager")
            self.conn.execute("DELETE FROM sessions WHERE native_id=?", (PI_NATIVE,))
            rc, ft = self.relay(offer["id"], self.tmux())
            self.assertEqual(rc, 1)
            self.assertEqual(self.offer_row(offer["id"])["state"], "open")
            self.assertEqual(self.last_text(), f"sender session of offer {offer['id']} not found; offer "
                                               f"{offer['id']} left open")
            self.assertEqual(self.last_event(), ("offer", "failed"))
        with self.subTest("an offer that disappears while waiting is reported"):
            self.reset()
            offer = self.core_offer("project-manager")
            def vanish(n):
                if n == 1:
                    self.conn.execute("DELETE FROM handovers WHERE id=?", (offer["id"],))
            rc, ft = self.relay(offer["id"], self.tmux(on_key=vanish))
            self.assertEqual(rc, 1)
            self.assertEqual(self.last_text(), f"offer {offer['id']} disappeared; nothing was sent to pane %1")
            self.assertEqual(self.last_event(), ("accept", "failed"))
        with self.subTest("the CLI --by-user recovery cancels the open offer after the sender exits"):
            self.reset_offers()
            rc, lines = self.pi_call(run=self.tmux(window=("%7", 1)))  # a starter failure leaves an open offer
            self.assertEqual(rc, 1, lines)
            self.assertIsNotNone(self.conn.execute("SELECT 1 FROM handovers WHERE state='open'").fetchone())
            self.pi.dead.add(PI_NATIVE)
            rc, out, err = self.cli("handover", "cancel", "--seat", "project-manager")  # a foreign caller cannot cancel
            self.assertEqual((rc, out), (2, ""))
            self.assertIn("only the sender of the project-manager offer, or the user with --by-user, may cancel it", err)
            self.assertIsNotNone(self.conn.execute("SELECT 1 FROM handovers WHERE state='open'").fetchone())
            with mock.patch.object(protocol, "by_user_allowed", return_value=True):
                rc, out, err = self.cli("handover", "cancel", "--seat", "project-manager", "--by-user")
            self.assertEqual((rc, err), (0, ""))
            self.assertRegex(out, r"^offer h-[0-9a-f]+ for seat project-manager cancelled\n$")
            self.assertEqual(self.conn.execute("SELECT state FROM handovers").fetchone()[0], "cancelled")
        with self.subTest("a later eligible receiver accepts the offer left open"):
            self.reset()
            offer = self.core_offer("project-manager")
            self.accept("project-manager", "pi-succ")
            self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
            self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM occupancies WHERE state='active'").fetchone()[0], 1)
        with self.subTest("a failed new-window leaves the offer open and shows the launch line"):
            self.reset()
            offer = self.core_offer("project-manager")
            launch = expected_launch("project-manager", self.offer_row(offer["id"])["file"], PI_MODEL, PI_CARRIER)
            rc, ft = self.relay(offer["id"], self.tmux(window=("%7", 1)))
            self.assertEqual(rc, 1)
            self.assertEqual(self.offer_row(offer["id"])["state"], "open")
            self.assertEqual(self.pi.dead, set())
            self.assert_shown(f"tmux new-window failed (tmux exit 1); offer {offer['id']} left "
                              f"open; type in pane %1: {launch}")
            self.assertEqual(self.last_event(), ("window", "failed"))
        with self.subTest("a failed new-window exception leaves the offer open"):
            self.reset()
            offer = self.core_offer("project-manager")
            launch = expected_launch("project-manager", self.offer_row(offer["id"])["file"], PI_MODEL, PI_CARRIER)
            rc, ft = self.relay(offer["id"], self.tmux(error=OSError("no tmux")))
            self.assertEqual(rc, 1)
            self.assertEqual(self.offer_row(offer["id"])["state"], "open")
            self.assertEqual(self.last_text(), f"tmux new-window failed (no tmux); offer {offer['id']} left open; "
                                               f"type in pane %1: {launch}")
            self.assertEqual(self.last_event(), ("window", "failed"))
        with self.subTest("a new-window that names no pane leaves the offer open"):
            self.reset()
            offer = self.core_offer("project-manager")
            launch = expected_launch("project-manager", self.offer_row(offer["id"])["file"], PI_MODEL, PI_CARRIER)
            rc, ft = self.relay(offer["id"], self.tmux(window=("", 0)))
            self.assertEqual(rc, 1)
            self.assertEqual(self.offer_row(offer["id"])["state"], "open")
            self.assertEqual(self.last_text(), f"tmux new-window named no pane; offer {offer['id']} left open; "
                                               f"type in pane %1: {launch}")
            self.assertEqual(self.last_event(), ("window", "failed"))
            self.assertEqual(self.keys, [])
        for fail_at in (1, 2):
            with self.subTest(f"a failed launch send-keys ({fail_at}) leaves the offer open"):
                self.reset()
                offer = self.core_offer("project-manager")
                launch = expected_launch("project-manager", self.offer_row(offer["id"])["file"], PI_MODEL, PI_CARRIER)
                rc, ft = self.relay(offer["id"], self.tmux(key_fails=(fail_at,)))
                self.assertEqual(rc, 1)
                self.assertEqual(self.offer_row(offer["id"])["state"], "open")
                self.assertEqual(self.last_text(), f"send-keys failed (1); offer {offer['id']} left open; type in "
                                                   f"pane %7: {launch}")
                self.assertEqual(self.last_event(), ("launch", "failed"))
        with self.subTest("an accept timeout leaves the offer open"):
            self.reset()
            offer = self.core_offer("project-manager")
            launch = expected_launch("project-manager", self.offer_row(offer["id"])["file"], PI_MODEL, PI_CARRIER)
            rc, ft = self.relay(offer["id"], self.tmux())
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertEqual(self.offer_row(offer["id"])["state"], "open")
            self.assertEqual(self.last_text(), f"not accepted after 120 s; offer {offer['id']} left open; type in "
                                               f"pane %7: {launch}")
            self.assertEqual(self.last_event(), ("accept", "failed"))
        with self.subTest("a sender cancel while alive stops the relay"):
            self.reset()
            offer = self.core_offer("project-manager")
            def cancel(n):
                if n == 1:
                    handover.handover_cancel(self.conn, "pm", env={"PI_SESSION_ID": PI_NATIVE})
            rc, ft = self.relay(offer["id"], self.tmux(on_key=cancel))
            self.assertEqual(rc, 1)
            self.assertEqual(self.offer_row(offer["id"])["state"], "cancelled")
            self.assertEqual(self.last_text(), f"offer {offer['id']} is cancelled; nothing was sent to pane %1")
            self.assertEqual(self.last_event(), ("accept", "failed"))
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
        with self.subTest("a sender cancel during new-window sends no launch keys"):
            self.reset()
            offer = self.core_offer("project-manager")
            fake = self.tmux()
            def cancelled_window(argv, **kw):
                result = fake(argv, **kw)
                if argv[3] == "new-window":  # the ordinary sender cancel lands while the window is created
                    handover.handover_cancel(self.conn, "pm", env={"PI_SESSION_ID": PI_NATIVE})
                return result
            rc, ft = self.relay(offer["id"], cancelled_window)
            self.assertEqual(rc, 1)
            self.assertEqual(self.offer_row(offer["id"])["state"], "cancelled")
            self.assertEqual(self.keys, [])  # not merely no /quit: the receiver launch line is never typed
            self.assertEqual(self.last_text(),
                             f"offer {offer['id']} is cancelled; nothing was sent to pane %7")
            self.assertEqual(self.last_event(), ("launch", "failed"))
        with self.subTest("a state change before /quit sends no /quit"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": old}, None)
            offer = self.core_offer("project-manager")
            def commit_other_state(n):
                if n == 1:  # committed between the eligible idle read and the /quit send
                    self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
                    self.conn.execute("UPDATE handovers SET state='cancelled', reason='test reset' WHERE id=?",
                                      (offer["id"],))
            ft = FakeTime(commit_other_state)
            rc, ft = self.relay(offer["id"], self.tmux(on_key=lambda n: n == 1 and self.accept("project-manager", "pi-succ")),
                                ft=ft)
            self.assertEqual(rc, 1)
            self.assertEqual(self.offer_row(offer["id"])["state"], "cancelled")
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
            self.assertEqual(self.last_text(),
                             f"offer {offer['id']} is cancelled; /quit not sent; nothing was sent to pane %1")
            self.assertEqual(self.last_event(), ("quit", "failed"))
        with self.subTest("an offer deleted during new-window sends no launch keys"):
            self.reset()
            offer = self.core_offer("project-manager")
            fake = self.tmux()
            def deleted_window(argv, **kw):
                result = fake(argv, **kw)
                if argv[3] == "new-window":  # the row disappears while the window is created
                    self.conn.execute("DELETE FROM handovers WHERE id=?", (offer["id"],))
                return result
            rc, ft = self.relay(offer["id"], deleted_window)
            self.assertEqual(rc, 1)
            self.assertEqual(self.keys, [])
            self.assertEqual(self.last_text(),
                             f"offer {offer['id']} is missing; nothing was sent to pane %7")
            self.assertEqual(self.last_event(), ("launch", "failed"))
        with self.subTest("an offer deleted before /quit sends no /quit"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": old}, None)
            offer = self.core_offer("project-manager")
            def commit_delete(n):
                if n == 1:  # committed between the eligible idle read and the /quit send
                    self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
                    self.conn.execute("DELETE FROM handovers WHERE id=?", (offer["id"],))
            ft = FakeTime(commit_delete)
            rc, ft = self.relay(offer["id"], self.tmux(on_key=lambda n: n == 1 and self.accept("project-manager", "pi-succ")),
                                ft=ft)
            self.assertEqual(rc, 1)
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
            self.assertEqual(self.last_text(),
                             f"offer {offer['id']} is missing; /quit not sent; nothing was sent to pane %1")
            self.assertEqual(self.last_event(), ("quit", "failed"))
        with self.subTest("a refused receiver registration leaves the offer open"):
            self.reset()
            offer = self.core_offer("project-manager")
            errors = []
            def refused(n):
                if n == 1:
                    try:
                        self.accept("pm", "pi-ghost")
                    except AnjirError as error:
                        errors.append(str(error))
            rc, ft = self.relay(offer["id"], self.tmux(on_key=refused))
            self.assertEqual(errors, ["handover accept: this session is not registered; run anjir register"])
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertEqual(self.offer_row(offer["id"])["state"], "open")
        with self.subTest("the relay waits for a notice outcome that arrives after the accept state"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            def late_notice(n):
                if n == 1:  # the accept state is visible, the notice has not been delivered yet
                    self.conn.execute("UPDATE handovers SET state='accepted', accepted_by='pi-succ' WHERE id=?",
                                      (offer["id"],))
                if n == 3:  # the notice is delivered two polls later
                    self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state,"
                                      " claimed_at) VALUES(?, 'accepted', 'project-manager@p', 'sent', ?)", (offer["id"], 1.0))
                    db.event(self.conn, "handover_notice", offer=offer["id"], condition="accepted", ok=True)
            ft = FakeTime(late_notice)
            rc, ft = self.relay(offer["id"], self.tmux(on_key=lambda n: n == 3 and self.pi.dead.add(PI_NATIVE)),
                                ft=ft)
            self.assertEqual(rc, 0, self.relay_stdout)
            self.assertEqual(self.steps(), ["start", "offer", "window", "launch", "accept", "notice", "idle",
                                            "quit", "gone"])
            self.assertEqual(len(ft.sleeps), 3)  # two notice polls before the outcome, then the /quit wait
        with self.subTest("a notice timeout leaves the accepted state unchanged"):
            self.reset()
            offer = self.core_offer("project-manager")
            def commit(n):
                if n == 1:
                    self.conn.execute("UPDATE handovers SET state='accepted', accepted_by='pi-succ', updated_at=?"
                                      " WHERE id=?", (1.0, offer["id"]))
            rc, ft = self.relay(offer["id"], self.tmux(on_key=commit))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
            self.assertEqual(self.pi.dead, set())
            self.assert_shown(f"no accepted-notice outcome after 120 s; offer {offer['id']} stays accepted; "
                              "the sender is left alive")
            self.assertEqual(self.last_event(), ("notice", "failed"))
        with self.subTest("an idle timeout leaves the accepted state unchanged"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": old}, None)
            offer = self.core_offer("project-manager")
            rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 120)
            self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
            self.assertNotIn(("%1", ["-l", "/quit"]), self.keys)
            self.assertEqual(self.pi.dead, set())
            self.assert_shown(f"sender not idle after 120 s; /quit not sent; offer {offer['id']} stays accepted")
            self.assertEqual(self.last_event(), ("idle", "failed"))
        for fail_at in (3, 4):
            with self.subTest(f"a failed /quit send-keys ({fail_at}) leaves the accepted state unchanged"):
                self.reset()
                self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
                offer = self.core_offer("project-manager")
                rc, ft = self.relay(offer["id"], self.tmux(on_key=lambda n: n == 1 and self.accept("project-manager", "pi-succ"),
                                                           key_fails=(fail_at,)))
                self.assertEqual(rc, 1)
                self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
                self.assertEqual(self.pi.dead, set())
                self.assert_shown(f"send-keys failed (1); offer {offer['id']} stays accepted; the sender is still alive")
                self.assertEqual(self.last_event(), ("quit", "failed"))
        with self.subTest("a sender alive after the 60 s post-quit wait leaves the accepted state unchanged"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            def accept_only(n):
                if n == 1:
                    self.accept("project-manager", "pi-succ")
            rc, ft = self.relay(offer["id"], self.tmux(on_key=accept_only))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 60)
            self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
            self.assertIn(("%1", ["-l", "/quit"]), self.keys)
            self.assert_shown(f"sender still alive 60 s after /quit; offer {offer['id']} stays accepted")
            self.assertEqual(self.last_event(), ("gone", "failed"))
        with self.subTest("unknown sender liveness is never proof of exit"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            def accept_then_unknown(n):
                if n == 1:
                    self.accept("project-manager", "pi-succ")
                if n == 3:
                    self.pi.raise_alive = True
            rc, ft = self.relay(offer["id"], self.tmux(on_key=accept_then_unknown))
            self.assertEqual(rc, 1)
            self.assertEqual(ft.now, 60)
            self.assertEqual(self.offer_row(offer["id"])["state"], "accepted")
        with self.subTest("the successful path records no sender_dead or handover_unowned"):
            self.reset()
            self.pi.facts[PI_NATIVE] = ({"model": PI_MODEL, "context": None, "observed_at": later}, None)
            offer = self.core_offer("project-manager")
            rc, ft = self.relay(offer["id"], self.tmux(on_key=self.happy_keys()))
            self.assertEqual(rc, 0)
            handover.handover_checks(self.conn, self.ad)
            self.assertEqual(self.conn.execute(
                "SELECT COUNT(*) FROM events WHERE kind='handover_unowned'").fetchone()[0], 0)
            conditions = [json.loads(e[0])["condition"] for e in self.conn.execute(
                "SELECT detail FROM events WHERE kind='handover_notice'")]
            self.assertNotIn("sender_dead", conditions)


class TestSeatLiteralInventory(unittest.TestCase):
    """ROSTER AC6: every quoted old-seat token in production code is classified; a new one fails here."""

    OLD = ("pm", "co-pm", "spec-author", "ba", "fabian", "plan-author", "plan-review", "dry-run", "dev", "arya",
           "developer-routine", "developer-standard", "code-review", "qa", "luna-maya", "helper")
    # (file, token) -> classification. `compatible`: kept on purpose; `non-seat`: not a seat name at all.
    CLASSIFIED = {
        ("anjirlib/core/seat_runs.py", "code-review"): "non-seat: phase id",
        ("anjirlib/core/seat_runs.py", "qa"): "non-seat: phase id",
        ("anjirlib/core/seat_sandbox.py", "pm"): "non-seat: sandbox policy group / boolean",
        ("anjirlib/cli/main.py", "pm"): "non-seat: the `anjir pm start` subcommand name",
        ("anjirlib/core/seat_sandbox.py", "dev"): "non-seat: the /dev device grant id",
        **{("anjirlib/core/config_store.py", token): "compatible: frozen legacy-body fingerprint (R4)"
           for token in ("arya", "luna-maya", "fabian", "co-pm", "pm", "spec-author", "plan-author", "plan-review",
                         "code-review", "developer-routine", "developer-standard", "helper")},
    }

    def test_every_production_literal_is_classified_and_no_command_text_names_an_old_seat(self):
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        pattern = re.compile(r"[\"'](" + "|".join(re.escape(t) for t in self.OLD) + r")[\"']")
        seen = set()
        stale = []
        for base, _dirs, files in os.walk(os.path.join(root, "anjirlib")):
            for name in files:
                if not name.endswith(".py") or name == "seat_names.py":  # the alias table itself
                    continue
                path = os.path.join(base, name)
                rel = os.path.relpath(path, root)
                with open(path, encoding="utf-8") as handle:
                    text = handle.read()
                seen |= {(rel, m.group(1)) for m in pattern.finditer(text)}
                # generated commands and prompts name the canonical seat (R2)
                stale += [(rel, m.group(0)) for m in re.finditer(r"(?:--seat|seat) (?:pm|co-pm|ba|fabian|dev|qa)\b"
                                                                r"(?! input)", text)
                          if "ROSTER" not in text[max(0, m.start() - 160):m.end() + 160]
                          and "already-issued" not in text[max(0, m.start() - 160):m.end() + 160]]
        self.assertEqual(sorted(seen - set(self.CLASSIFIED)), [], "an unclassified old-seat literal")
        self.assertEqual(sorted(set(self.CLASSIFIED) - seen), [], "a classification names a literal that is gone")
        self.assertEqual(stale, [])


# LANE-PRUNE Task 4 (R12, R13, AC11): `refresh_main` resolves the successor's account (R13) and refuses a
# not-usable one (R12) before any handoff, offer, event or relay, so nothing is written or started.
class TestRefreshAccountGuard(RBase):
    """AC11: the refresh guard's account resolution and its refusal, with a fake profile reader."""

    def setUp(self):
        super().setUp()
        self.register(seat="pm")
        self.transcript(assistant())

    def test_not_usable_claude_b_launcher_refuses_and_writes_nothing(self):
        before = self.state()
        liveness = os.path.join(os.path.expanduser("~"), ".anjir", "lane-liveness.json")
        os.makedirs(os.path.dirname(liveness), exist_ok=True)
        # A young, cached usable entry must not stand in for a fresh answer (R11): the guard reads first.
        with open(liveness, "w") as handle:
            json.dump({"claude:b": {"usable": True, "reason": "", "checked_at": int(time.time())}}, handle)
        pattern = (r"^refresh: Claude account b is not usable: subscription_status=canceled "
                   r"billing_type=none \(checked \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\); nothing was sent; "
                   r"start the successor on a usable account$")
        with mock.patch.object(account_guard, "profile_reader", lambda config_dir: B):
            with self.assertRaises(AnjirError) as caught:
                self.call(env={**self.env, "ANJIR_CLAUDE_COMMAND": "/x/claude-b"})
        self.assertEqual(caught.exception.code, 2)
        self.assertRegex(str(caught.exception), pattern)
        with open(liveness) as handle:
            entry = json.load(handle)["claude:b"]
        self.assertIs(entry["usable"], False, "the fresh answer is stored under the account's own key (R2)")
        self.assertEqual(self.state(), before)
        self.assertEqual(self.conn.execute(
            "SELECT COUNT(*) FROM events WHERE kind='refresh_started'").fetchone()[0], 0)
        self.assertEqual(self.runs, [])
        with self.subTest(launcher="CLAUDE_CONFIG_DIR"):
            before = self.state()
            seen = []
            env = {**self.env, "CLAUDE_CONFIG_DIR": os.path.join(os.path.expanduser("~"), ".claude-b")}
            with mock.patch.object(account_guard, "profile_reader",
                                   lambda config_dir: seen.append(config_dir) or B):
                with self.assertRaises(AnjirError) as caught:
                    self.call(env=env)
            self.assertEqual(caught.exception.code, 2)
            self.assertRegex(str(caught.exception), pattern)
            self.assertEqual(seen, ["~/.claude-b"], "the config dir resolves to account b and reads account b")
            self.assertEqual(self.state(), before)
            self.assertEqual(self.runs, [])

    def test_session_script_exec_word_selects_the_account(self):
        bindir = os.path.join(self.tmp.name, "bin")
        os.makedirs(bindir)
        b_script = os.path.join(bindir, "anjir-pm-claude-r-1.sh")
        with open(b_script, "w") as handle:
            handle.write('#!/bin/sh\nexec /h/bin/anjir-pm-claude --project-root /r --worktrees-root /w '
                         '--model m -- /x/claude-b "$@"\n')
        a_script = os.path.join(bindir, "anjir-pm-claude-r-2.sh")
        with open(a_script, "w") as handle:
            handle.write('#!/bin/sh\nexec /h/bin/anjir-pm-claude -- claude\n')
        self.assertEqual(account_guard.refresh_executable(b_script), "/x/claude-b")
        self.assertEqual(account_guard.account_of(account_guard.refresh_executable(b_script), {}), "b")
        self.assertEqual(account_guard.refresh_executable(a_script), "claude")
        self.assertEqual(account_guard.account_of(account_guard.refresh_executable(a_script), {}), "a")
        no_word = os.path.join(bindir, "anjir-pm-claude-r-3.sh")
        with open(no_word, "w") as handle:
            handle.write('#!/bin/sh\nexec /h/bin/anjir-pm-claude --\n')
        with self.assertRaises(AnjirError) as caught:
            account_guard.refresh_executable(no_word)
        self.assertEqual(caught.exception.code, 2)
        with mock.patch.object(pm_launcher, "_anjir_home", lambda: os.path.join(self.tmp.name, "ahome")):
            written = pm_launcher._session_script(pm_launcher.PM_WRAPPER_CLAUDE, "r-9", "/r", "/w", "m",
                                                  "/x/claude-b")
        self.assertEqual(account_guard.refresh_executable(written), "/x/claude-b")
        self.assertEqual(account_guard.account_of(account_guard.refresh_executable(written), {}), "b")

    def test_config_dir_uses_the_process_home(self):
        """n2/R13: `<HOME>/.claude-b` is the process HOME, the HOME the profile reader and cache use."""
        other = os.path.join(self.tmp.name, "other-home")
        os.makedirs(other)
        process_b = os.path.join(os.path.expanduser("~"), ".claude-b")
        self.assertEqual(
            account_guard.account_of("claude-atria", {"HOME": other, "CLAUDE_CONFIG_DIR": process_b}),
            "b", "the process HOME's .claude-b is account b when the environment HOME differs")
        self.assertIsNone(
            account_guard.account_of("claude-atria", {"HOME": other,
                                                      "CLAUDE_CONFIG_DIR": os.path.join(other, ".claude-b")}),
            "another HOME's .claude-b does not change the answer")

    def test_unreadable_session_script_refuses_code_2(self):
        seen = []
        missing = os.path.join(self.tmp.name, "anjir-pm-claude-r-2.sh")
        no_exec = os.path.join(self.tmp.name, "anjir-pm-claude-r-3.sh")
        with open(no_exec, "w") as handle:
            handle.write("#!/bin/sh\necho hello\n")
        for launcher in (missing, no_exec):
            with self.subTest(launcher=launcher):
                before = self.state()
                with mock.patch.object(account_guard, "profile_reader",
                                       lambda config_dir: seen.append(config_dir) or A):
                    with self.assertRaises(AnjirError) as caught:
                        self.call(env={**self.env, "ANJIR_CLAUDE_COMMAND": launcher})
                self.assertEqual(caught.exception.code, 2)
                self.assertIn("cannot be read or parsed", str(caught.exception))
                self.assertEqual(self.state(), before)
                self.assertEqual(self.runs, [])
        self.assertEqual(seen, [], "an unreadable session script reads no profile")

    def test_no_launcher_follows_config_dir_else_a_and_claude_atria_is_unguarded(self):
        seen = []

        def reader(config_dir):
            seen.append(config_dir)
            return A

        with mock.patch.object(account_guard, "profile_reader", reader):
            self.assertEqual(self.call(env=dict(self.env))[0], 0)
            self.assertEqual(seen, [None], "no launcher and no config dir resolves to account a")
            seen.clear()
            self.reset_offers()
            env = {**self.env, "CLAUDE_CONFIG_DIR": os.path.join(os.path.expanduser("~"), ".claude-b")}
            self.assertEqual(self.call(env=env)[0], 0)
            self.assertEqual(seen, ["~/.claude-b"])
            seen.clear()
            self.reset_offers()
            self.assertEqual(self.call(env={**self.env, "ANJIR_CLAUDE_COMMAND": "/x/claude-atria"})[0], 0)
            self.assertEqual(seen, [], "claude-atria is not a subscription-account launch")

    def test_cli_keeps_the_test_home_for_the_liveness_cache(self):
        """R18: `RBase.cli`'s cleared environment keeps the suite's temporary HOME, so the guard's cache write
        lands under that home and every `~` the run expands resolves to it, never to the password database."""
        home = os.environ["HOME"]
        cache = os.path.join(home, ".anjir", "lane-liveness.json")
        self.assertFalse(os.path.exists(cache), "the test home starts without a liveness cache")
        before = self.state()
        body = os.path.join(self.tmp.name, "body.md")
        with open(body, "w") as handle:
            handle.write("State: done\n")
        expansions = []
        real_expanduser = os.path.expanduser

        def expanduser(path):
            answer = real_expanduser(path)
            expansions.append((path, answer))
            return answer

        # A definite not-usable answer: the guard refuses after storing the fresh verdict, so no tmux runs.
        reader = mock.Mock(return_value=B)
        with mock.patch.object(account_guard, "profile_reader", reader), \
             mock.patch.object(os.path, "expanduser", side_effect=expanduser):
            rc, out, err = self.cli("refresh", "--file", body)
        reader.assert_called_once_with(None)
        self.assertEqual((rc, out), (2, ""), err)
        self.assertIn("anjir: refresh: Claude account a is not usable:", err)
        self.assertTrue(os.path.isfile(cache), f"no liveness cache under the test HOME {home}")
        with open(cache) as handle:
            self.assertIs(json.load(handle)["claude:a"]["usable"], False)
        self.assertEqual({answer for path, answer in expansions if path == "~"}, {home},
                         "every `~` expansion in the run resolved to the test's temporary HOME")
        self.assertEqual(self.state(), before)
